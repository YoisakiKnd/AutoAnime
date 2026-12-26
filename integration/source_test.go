package integration_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
)

const filename = "小样-02.bin"

// The RSS, tracker and sole peer all live on loopback. Keep the peer out of
// tracker responses until after the paused service has been shut down.
type source struct {
	url, hash                     string
	payload                       []byte
	seed                          *torrent.Torrent
	published, online             atomic.Bool
	fetched, mirrored, unexpected atomic.Int32
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newSource(t *testing.T) *source {
	t.Helper()
	s := &source{payload: bytes.Repeat([]byte("AutoAnime local test data."), 4097)}
	cfg := torrent.NewDefaultClientConfig()
	cfg.DataDir = t.TempDir()
	cfg.SetListenAddr("127.0.0.1:0")
	cfg.DisableIPv6, cfg.DisableUTP, cfg.NoDHT = true, true, true
	cfg.DisableTrackers, cfg.NoDefaultPortForwarding, cfg.DisablePEX = true, true, true
	cfg.DisableWebseeds, cfg.DisableWebtorrent = true, true
	cfg.DialForPeerConns = false
	cfg.Seed = true
	path := filepath.Join(cfg.DataDir, filename)
	check(t, os.WriteFile(path, s.payload, 0600))
	info := metainfo.Info{PieceLength: 16 << 10}
	check(t, info.BuildFromFilePath(path))
	raw, err := bencode.Marshal(info)
	check(t, err)
	mi := metainfo.MetaInfo{InfoBytes: raw}
	hash := mi.HashInfoBytes()
	s.hash = hash.HexString()
	peer, err := torrent.NewClient(cfg)
	check(t, err)
	t.Cleanup(func() {
		if errs := peer.Close(); len(errs) > 0 {
			t.Error(errs)
		}
	})
	s.seed, err = peer.AddTorrent(&mi)
	check(t, err)
	select {
	case <-s.seed.Complete().On():
	case <-time.After(10 * time.Second):
		t.Fatal("local seeder did not verify its own data")
	}

	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	s.url = srv.URL
	compact := binary.BigEndian.AppendUint16([]byte{127, 0, 0, 1}, uint16(peer.LocalPort()))
	mux.HandleFunc("/announce", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("info_hash") != string(hash[:]) {
			http.Error(w, "unknown infohash", http.StatusBadRequest)
			return
		}
		var peers []byte
		if s.online.Load() {
			peers = compact
		}
		_ = bencode.NewEncoder(w).Encode(map[string]any{"interval": 1, "peers": string(peers)})
	})
	mux.HandleFunc("/rss/{feed}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, `<rss version="2.0"><channel><title>QA</title>`)
		item := func(id, title string) {
			fmt.Fprintf(w, `<item><guid isPermaLink="false">%s</guid><title>%s</title><enclosure type="application/x-bittorrent" url="%s/%s.torrent"/></item>`, id, title, s.url, id)
		}
		if r.PathValue("feed") == "mirror" {
			if s.published.Load() {
				item("mirror", "小样 02 镜像")
			}
		} else {
			item("old", "小样 01")
			item("extra", "小样 SP")
			item("other", "非目标 01")
			if s.published.Load() {
				item("new", "小样 02")
			}
		}
		fmt.Fprint(w, "</channel></rss>")
	})
	mux.HandleFunc("/{file}", func(w http.ResponseWriter, r *http.Request) {
		switch r.PathValue("file") {
		case "new.torrent":
			s.fetched.Add(1)
		case "mirror.torrent":
			s.mirrored.Add(1)
		default:
			s.unexpected.Add(1)
			http.NotFound(w, r)
			return
		}
		// Different URLs, GUIDs, titles and metainfo bytes; same v1 infohash.
		meta := metainfo.MetaInfo{InfoBytes: raw, Announce: s.url + "/announce", Comment: r.URL.Path}
		w.Header().Set("Content-Type", "application/x-bittorrent")
		_ = meta.Write(w)
	})
	return s
}
