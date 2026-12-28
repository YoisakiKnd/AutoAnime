package engine

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"golang.org/x/time/rate"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func encode(t *testing.T, v any) []byte {
	t.Helper()
	b, err := bencode.Marshal(v)
	check(t, err)
	return b
}
func engineFor(t *testing.T, dir string) *Engine {
	t.Helper()
	e, err := NewLoopbackForTest(dir, 1)
	check(t, err)
	t.Cleanup(func() { check(t, e.Close()) })
	return e
}
func single(t *testing.T, name string) ([]byte, string) {
	t.Helper()
	info := metainfo.Info{Name: name, Length: 32, PieceLength: 32, Pieces: make([]byte, 20)}
	mi := metainfo.MetaInfo{InfoBytes: encode(t, info)}
	return encode(t, mi), mi.HashInfoBytes().HexString()
}
func waitCompleted(t *testing.T, e *Engine, hash string) {
	t.Helper()
	for end := time.Now().Add(12 * time.Second); time.Now().Before(end); {
		p := e.Progress(hash)
		if p.Status == "error" {
			t.Fatalf("download failed: %+v", p)
		}
		if p.Status == "completed" && p.Downloaded == p.Size && p.Speed == 0 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("did not complete: %+v", e.Progress(hash))
}

// Uses two actual BT clients and compact tracker announces, not a web seed or
// a pre-populated destination. Neither client can discover external peers.
func TestLoopbackTransfer(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	root := filepath.Join(src, "本地测试")
	check(t, os.MkdirAll(filepath.Join(root, "sub"), 0755))
	payload := map[string][]byte{
		"a.bin":     bytes.Repeat([]byte("fixture"), 131073),
		"empty":     nil,
		"sub/b.bin": bytes.Repeat([]byte{0x80, 0, 0xfa}, 71685),
	}
	for name, b := range payload {
		check(t, os.WriteFile(filepath.Join(root, name), b, 0644))
	}
	info := metainfo.Info{PieceLength: 32 << 10}
	check(t, info.BuildFromFilePath(root))
	mi := metainfo.MetaInfo{InfoBytes: encode(t, info)}
	hash := mi.HashInfoBytes().HexString()
	cfg := newPolicy(true).config()
	cfg.Seed = true
	cfg.DisableTrackers = true
	cfg.DisableAggressiveUpload = false
	cfg.DataDir = src
	cfg.UploadRateLimiter = rate.NewLimiter(384<<10, 32<<10)
	seed, err := torrent.NewClient(cfg)
	check(t, err)
	defer seed.Close()
	_, err = seed.AddTorrent(&mi)
	check(t, err)
	port := seed.LocalPort()
	body := encode(t, map[string]any{"interval": 60, "peers": []byte{127, 0, 0, 1, byte(port >> 8), byte(port)}})
	tracker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
	defer tracker.Close()
	mi.Announce = tracker.URL + "/announce"
	data := encode(t, mi)
	gotHash, err := Inspect(data)
	check(t, err)
	if hash != gotHash {
		t.Fatalf("wrong hash: %q", gotHash)
	}
	e := engineFor(t, dst)
	check(t, e.Add(data, false))
	next, nextHash := single(t, "next")
	check(t, e.Add(next, false))
	if e.Progress(nextHash).Status != "queued" {
		t.Fatal("slot not reserved")
	}
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end); {
		p := e.Progress(hash)
		if p.Downloaded > 0 && p.Speed > 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if p := e.Progress(hash); p.Speed <= 0 || p.Downloaded <= 0 {
		t.Fatalf("missing transfer speed: %+v", p)
	}
	// The original tracker may not answer again until its next interval.
	// Resume must be able to reconnect to the known seeder on its own.
	tracker.Close()
	check(t, e.Pause(hash))
	if p := e.Progress(hash); p.Status != "paused" || p.Downloaded == 0 || p.Speed != 0 {
		t.Fatalf("bad pause snapshot: %+v", p)
	}
	check(t, e.Resume(hash))
	check(t, e.Pause(nextHash))
	check(t, e.Resume(nextHash))
	waitCompleted(t, e, hash)
	if e.Progress(nextHash).Status != "downloading" || len(e.client.Torrents()) != 1 {
		t.Fatal("completion did not release slot")
	}
	check(t, e.Close())
	for name, want := range payload {
		got, err := os.ReadFile(filepath.Join(dst, hash, info.Name, name))
		check(t, err)
		if !bytes.Equal(got, want) {
			t.Fatalf("content changed for %s: got %d bytes", name, len(got))
		}
	}
	t.Logf("verified %d bytes, %d files; v1 %s", info.TotalLength(), len(payload), hash)
	// Recovery rehashes existing files offline, with no tracker or peer.
	mi.Announce = ""
	recovered := engineFor(t, dst)
	check(t, recovered.Add(encode(t, mi), false))
	waitCompleted(t, recovered, hash)
	if len(recovered.client.Torrents()) != 0 {
		t.Fatal("completed job still seeding")
	}
}

func TestChangeActiveLimit(t *testing.T) {
	e := engineFor(t, t.TempDir())
	a, ha := single(t, "a")
	b, hb := single(t, "b")
	c, hc := single(t, "c")
	for _, data := range [][]byte{a, b, c} {
		check(t, e.Add(data, false))
	}
	e.SetLimit(2)
	if e.Limit() != 2 || e.Progress(hb).Status != "downloading" || e.Progress(hc).Status != "queued" {
		t.Fatal("failed to promote second download")
	}
	e.SetLimit(1)
	if e.Progress(ha).Status != "downloading" || e.Progress(hb).Status != "downloading" {
		t.Fatal("interrupted active transfers")
	}
	check(t, e.Pause(ha))
	if e.Progress(hc).Status != "queued" {
		t.Fatal("ignored reduced cap")
	}
	check(t, e.Pause(hb))
	if e.Progress(hc).Status != "downloading" {
		t.Fatal("didn't release slot")
	}
}

func TestQueue(t *testing.T) {
	dir := t.TempDir()
	e := engineFor(t, dir)
	a, ha := single(t, "a")
	b, hb := single(t, "b")
	c, hc := single(t, "c")
	check(t, e.Add(a, true))
	check(t, e.Add(a, false))
	check(t, e.Add(b, false))
	check(t, e.Add(c, false))
	if e.Progress(ha).Status != "paused" || e.Progress(hb).Status != "downloading" || e.Progress(hc).Status != "queued" {
		t.Fatal("bad initial states")
	}
	check(t, e.Resume(ha))
	check(t, e.Pause(hc))
	check(t, e.Resume(hc))
	check(t, e.Pause(hb))
	if e.Progress(ha).Status != "downloading" || e.Progress(hc).Status != "queued" {
		t.Fatal("queue not FIFO")
	}
	// An invalid path on a queued job must not consume a slot or poison retry.
	bad := filepath.Join(dir, hc)
	check(t, os.Symlink(t.TempDir(), bad))
	check(t, e.Resume(hb))
	check(t, e.Pause(ha))
	if p := e.Progress(hc); p.Status != "error" || p.Error == "" || e.Progress(hb).Status != "downloading" {
		t.Fatalf("did not skip blocked job: %+v", p)
	}
	check(t, os.Remove(bad))
	check(t, e.Resume(hc))
	check(t, e.Pause(hb))
	if p := e.Progress(hc); p.Status != "downloading" || p.Error != "" {
		t.Fatalf("retry: %+v", p)
	}
	if e.Pause("unknown") == nil || e.Resume("unknown") == nil {
		t.Error("accepted unknown hash")
	}
	check(t, e.Close())
	if !errors.Is(e.Add(a, false), errClosed) || !errors.Is(e.Resume(ha), errClosed) {
		t.Fatal("accepted after close")
	}
}

func TestRejectLinks(t *testing.T) {
	dir := t.TempDir()
	e := engineFor(t, dir)
	data, hash := single(t, "a")
	check(t, os.Mkdir(filepath.Join(dir, hash), 0755))
	target := filepath.Join(t.TempDir(), "target")
	check(t, os.WriteFile(target, []byte("outside"), 0644))
	alias := filepath.Join(dir, hash, "a")
	for _, link := range []func(string, string) error{os.Symlink, os.Link} {
		check(t, link(target, alias))
		if e.Add(data, false) == nil {
			t.Fatal("accepted linked file")
		}
		check(t, os.Remove(alias))
	}
	check(t, e.Add(data, false))
	// Late path replacement cannot redirect writes through the new symlink.
	err := os.Remove(alias)
	if runtime.GOOS == "windows" && (errors.Is(err, syscall.Errno(32)) || errors.Is(err, os.ErrPermission)) {
		// Windows can deny deletion while the download handle is open.
		return
	}
	check(t, err)
	check(t, os.Symlink(target, alias))
	e.mu.Lock()
	p := e.jobs[hash].handle.Piece(0).Storage()
	e.mu.Unlock()
	_, err = p.WriteAt([]byte("inside"), 0)
	check(t, err)
	got, err := os.ReadFile(target)
	check(t, err)
	if string(got) != "outside" {
		t.Fatal("wrote through symlink")
	}
}
