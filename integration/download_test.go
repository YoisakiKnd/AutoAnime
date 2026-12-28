package integration_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"autoanime/internal/api"
	"autoanime/internal/engine"
	"autoanime/internal/feed"
	"autoanime/internal/model"
	"autoanime/internal/service"
)

const password = "qa-local-only"

type app struct {
	t      *testing.T
	server *httptest.Server
}

func withServer(t *testing.T, data, downloads string, run func(app)) {
	t.Helper()
	e, err := engine.NewLoopbackForTest(downloads, 1)
	check(t, err)
	defer func() { check(t, e.Close()) }()
	svc, err := service.Open(t.Context(), service.Config{DataDir: data, Interval: time.Hour}, e, feed.New(true))
	check(t, err)
	defer func() { check(t, svc.Close()) }()
	server := httptest.NewServer(api.New(svc, password))
	defer server.Close()
	server.Client().Timeout = 5 * time.Second
	server.Client().CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	run(app{t, server})
}

// A remote-looking Host exercises NAS auth without opening a LAN listener.
func (a app) request(method, path, pass string, in any, want int, out any) {
	t := a.t
	t.Helper()
	var body bytes.Buffer
	if in != nil {
		check(t, json.NewEncoder(&body).Encode(in))
	}
	req, err := http.NewRequest(method, a.server.URL+"/api/"+path, &body)
	check(t, err)
	req.Host = "nas.invalid:7890"
	if pass != "" {
		req.SetBasicAuth("admin", pass)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.server.Client().Do(req)
	check(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	check(t, err)
	if resp.StatusCode != want {
		t.Fatalf("%s %s: want %d, got %d: %s", method, path, want, resp.StatusCode, raw)
	}
	if want == 401 && !strings.HasPrefix(resp.Header.Get("WWW-Authenticate"), "Basic ") {
		t.Fatal("missing Basic challenge")
	}
	if want >= 400 {
		var problem struct{ Error string }
		check(t, json.Unmarshal(raw, &problem))
		if problem.Error == "" || strings.Contains(problem.Error, password) {
			t.Fatalf("invalid API error: %s", raw)
		}
	}
	if out != nil {
		check(t, json.Unmarshal(raw, out))
	}
}

func (a app) state() model.State {
	a.t.Helper()
	var state model.State
	a.request("GET", "state", password, nil, 200, &state)
	return state
}

func (a app) subscribe(sub model.Subscription) string {
	a.t.Helper()
	var created model.Subscription
	// Deliberately omit backfill: the default must not download history.
	a.request("POST", "subscriptions", password, map[string]any{"subscription": sub}, 201, &created)
	if !created.Enabled || created.ID <= 0 {
		a.t.Fatalf("subscription not active: %+v", created)
	}
	return fmt.Sprintf("subscriptions/%d/sync", created.ID)
}

func (a app) command(path string) {
	a.t.Helper()
	a.request("POST", path, password, nil, 204, nil)
}

func (a app) onlyTask(hash string) model.Task {
	a.t.Helper()
	state := a.state()
	if len(state.Subscriptions) != 2 || len(state.Tasks) != 1 || state.Tasks[0].Hash != hash || state.Tasks[0].Error != "" {
		a.t.Fatalf("expected one healthy task %s: %+v", hash, state)
	}
	return state.Tasks[0]
}

func (a app) waitCompleted(src *source) {
	a.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		task := a.onlyTask(src.hash)
		if task.Status == "completed" && task.Downloaded == task.Size && task.Size == int64(len(src.payload)) {
			return
		}
		if time.Now().After(deadline) {
			a.t.Fatalf("download did not complete: %+v", task)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestFilePreviewDoesNotEnqueue(t *testing.T) {
	src := newSource(t)
	src.published.Store(true)
	downloads := t.TempDir()
	withServer(t, t.TempDir(), downloads, func(a app) {
		sub := model.Subscription{URL: src.url + "/rss/mirror", Rule: model.Rule{SubtitleType: "内嵌"}}
		var items []model.Item
		a.request("POST", "preview", password, sub, 200, &items)
		if len(items) != 0 {
			t.Fatal(items)
		}
		a.request("POST", "preview?all=1", password, sub, 200, &items)
		if len(items) != 1 || src.mirrored.Load() != 0 {
			t.Fatal("preview must only read RSS", items)
		}
		req := model.FileRequest{URL: sub.URL, Key: strings.Repeat("0", 32)}
		a.request("POST", "preview/files", password, req, 400, nil)
		req.Key = items[0].Key
		a.request("POST", "preview/files", "", req, 401, nil)
		var files []model.TorrentFile
		a.request("POST", "preview/files", password, req, 200, &files)
		if len(files) != 1 || files[0].Name != filename || files[0].Size != int64(len(src.payload)) || src.mirrored.Load() != 1 {
			t.Fatal(files)
		}
		if st := a.state(); len(st.Tasks)+len(st.Subscriptions) != 0 {
			t.Fatal(st)
		}
	})
	if list, err := os.ReadDir(downloads); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
}

func TestSubscriptionDownload(t *testing.T) {
	src := newSource(t)
	data, downloads := t.TempDir(), t.TempDir()
	action := "tasks/" + src.hash + "/"
	var primary, mirror string
	// Each phase stops HTTP, closes SQLite and tears down all BT state. Only
	// the data and downloads directories are shared between service instances.
	withServer(t, data, downloads, func(a app) {
		sub := model.Subscription{Name: "本地测试", URL: src.url + "/rss/main", Include: "^小样", Exclude: "sp"}
		sub.Rule = model.Rule{Season: 2, Series: "星海"}
		a.request("GET", "state", "", nil, 401, nil)
		a.request("POST", "preview", "incorrect", sub, 401, nil)
		invalid := sub
		invalid.Include = "["
		a.request("POST", "preview", password, invalid, 400, nil)
		var items []model.Item
		a.request("POST", "preview", password, sub, 200, &items)
		if len(items) != 1 || items[0].Title != "小样 01" || items[0].URL != src.url+"/old.torrent" {
			t.Fatalf("preview: %+v", items)
		}
		if got := a.state(); len(got.Subscriptions)+len(got.Tasks) != 0 {
			t.Fatalf("preview wrote state: %+v", got)
		}
		primary = a.subscribe(sub)
		mirror = a.subscribe(model.Subscription{Name: "镜像", URL: src.url + "/rss/mirror"})
		a.command(primary)
		if got := a.state(); len(got.Tasks) != 0 || src.unexpected.Load() != 0 {
			t.Fatalf("downloaded history or filtered items: %+v", got)
		}
		src.published.Store(true)
		a.command(primary)
		if task := a.onlyTask(src.hash); task.Title != "小样 02" || (task.Status != "downloading" && task.Status != "queued") {
			t.Fatalf("new item: %+v", task)
		}
		a.command(action + "pause")
		a.command(mirror)
		if task := a.onlyTask(src.hash); task.Status != "paused" || src.mirrored.Load() != 1 {
			t.Fatalf("mirror failed to deduplicate paused task: %+v", task)
		}
	})

	src.online.Store(true)
	withServer(t, data, downloads, func(a app) {
		if task := a.onlyTask(src.hash); task.Status != "paused" || task.Downloaded != 0 {
			t.Fatalf("pause lost on restart: %+v", task)
		}
		a.command(action + "resume")
		a.waitCompleted(src)
		deadline := time.Now().Add(10 * time.Second)
		for {
			task := a.onlyTask(src.hash)
			if task.LibraryPath == "星海/Season 02/星海 - S02E02.mkv" {
				break
			}
			if task.LibraryError != "" || time.Now().After(deadline) {
				t.Fatalf("library export: %+v", task)
			}
			time.Sleep(100 * time.Millisecond)
		}
		stats := src.seed.Stats()
		sent := stats.BytesWrittenData.Int64()
		if sent < int64(len(src.payload)) {
			t.Fatalf("seed sent only %d bytes", sent)
		}
		t.Logf("loopback seed sent %d bytes for %s", sent, src.hash)
	})

	src.online.Store(false)
	withServer(t, data, downloads, func(a app) {
		a.command(primary)
		a.command(mirror)
		a.waitCompleted(src)
		if src.fetched.Load() != 1 || src.mirrored.Load() != 1 || src.unexpected.Load() != 0 {
			t.Fatalf("torrent fetch counts: main=%d mirror=%d other=%d", src.fetched.Load(), src.mirrored.Load(), src.unexpected.Load())
		}
	})

	// There should be exactly one regular payload under its own infohash.
	onlyChild := func(dir, name string, typ os.FileMode) string {
		t.Helper()
		entries, err := os.ReadDir(dir)
		check(t, err)
		if len(entries) != 1 || entries[0].Name() != name || entries[0].Type() != typ {
			t.Fatalf("unexpected files in %s: %v", dir, entries)
		}
		return filepath.Join(dir, name)
	}
	dir := filepath.Join(downloads, src.hash)
	library := onlyChild(filepath.Join(downloads, "媒体库", "星海", "Season 02"), "星海 - S02E02.mkv", 0)
	copyData, err := os.ReadFile(library)
	check(t, err)
	if !bytes.Equal(copyData, src.payload) {
		t.Fatal("media copy differs from seed")
	}
	if entries, err := os.ReadDir(downloads); err != nil || len(entries) != 2 {
		t.Fatal(entries, err)
	}
	got, err := os.ReadFile(onlyChild(dir, filename, 0))
	check(t, err)
	if !bytes.Equal(src.payload, got) {
		t.Fatal("downloaded payload differs from seed")
	}
	t.Logf("verified %d bytes in %s/%s after restart", len(got), src.hash, filename)
}
