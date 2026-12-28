package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"autoanime/internal/model"
)

type fake struct {
	id           int64
	action, hash string
	backfill     bool
	err          error
}

func (f *fake) State(context.Context) (model.State, error)             { return model.State{}, f.err }
func (f *fake) SaveSettings(_ context.Context, v model.Settings) error { return f.err }
func (f *fake) Files(_ context.Context, req model.FileRequest) ([]model.TorrentFile, error) {
	return []model.TorrentFile{{Name: "episode.mkv", Size: 100}}, f.err
}
func (f *fake) Releases(_ context.Context, s model.Subscription, all bool) ([]model.Item, error) {
	return []model.Item{{GUID: "1", Title: s.Name, URL: s.URL}}, f.err
}
func (f *fake) Save(_ context.Context, id int64, req model.SaveRequest) (model.Subscription, error) {
	f.id, f.backfill = id, req.Backfill
	s := req.Subscription
	s.ID = 7
	return s, f.err
}
func (f *fake) Subscription(_ context.Context, id int64, action string) error {
	f.id, f.action = id, action
	return f.err
}
func (f *fake) Task(_ context.Context, h, action string) error {
	f.hash, f.action = h, action
	return f.err
}

func request(method, path, body string) *http.Request {
	r := httptest.NewRequest(method, "http://127.0.0.1:7890"+path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	return r
}
func check(t *testing.T, h http.Handler, r *http.Request, status int) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s status %d want %d: %s", r.Method, r.URL.Path, w.Code, status, w.Body.String())
	}
	if status >= 400 {
		var problem struct{ Error string }
		if json.Unmarshal(w.Body.Bytes(), &problem) != nil || problem.Error == "" {
			t.Fatal("missing error message:", w.Body.String())
		}
	}
	return w
}

func TestAccess(t *testing.T) {
	h := New(&fake{}, "密:码")
	for _, path := range []string{"/", "/app.wasm", "/wasm_exec.js", "/api/state"} {
		w := check(t, h, request("GET", path, ""), 401)
		if !strings.HasPrefix(w.Header().Get("WWW-Authenticate"), "Basic ") {
			t.Fatal("missing challenge")
		}
		r := request("GET", path, "")
		r.SetBasicAuth("admin", "wrong")
		check(t, h, r, 401)
		r.SetBasicAuth("someone", "密:码")
		check(t, h, r, 401)
	}
	for _, path := range []string{"/", "/api/state"} {
		r := request("GET", path, "")
		r.SetBasicAuth("admin", "密:码")
		w := check(t, h, r, 200)
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Frame-Options") != "DENY" {
			t.Fatal(w.Header())
		}
	}
	public := New(&fake{}, "")
	for _, host := range []string{"localhost:7890", "[::1]", "127.0.0.2"} {
		r := request("GET", "/", "")
		r.Host = host
		check(t, public, r, 200)
	}
	r := request("GET", "/api/state", "")
	r.Host = "dns.invalid:7890"
	check(t, public, r, 403)
	r = request("POST", "/api/subscriptions/1/disable", "")
	r.Header.Set("Origin", "https://other.invalid")
	check(t, public, r, 403)
	r.SetBasicAuth("admin", "密:码")
	check(t, h, r, 403)
	r.Header.Set("Origin", "http://"+r.Host)
	check(t, h, r, 204)
	r.Header.Set("Sec-Fetch-Site", "same-site")
	check(t, h, r, 403)
}

func TestRoutes(t *testing.T) {
	f := &fake{}
	h := New(f, "")
	w := check(t, h, request("GET", "/api/state", ""), 200)
	var state model.State
	if json.Unmarshal(w.Body.Bytes(), &state) != nil || state.Subscriptions == nil || state.Tasks == nil || !strings.Contains(w.Body.String(), `"settings":`) {
		t.Fatal(w.Body.String())
	}
	check(t, h, request("POST", "/api/settings", `{"max_active":2,"subtitle_type":"内嵌"}`), 204)
	check(t, h, request("POST", "/api/settings", `{"downloads":"/tmp"}`), 400)
	check(t, h, request("POST", "/api/preview/files", `{"url":"https://example.org","key":"key"}`), 200)
	w = check(t, h, request("POST", "/api/preview", `{"name":"动画","url":"https://example.org"}`), 200)
	if !strings.Contains(w.Body.String(), `"title":"动画"`) {
		t.Fatal(w.Body.String())
	}
	w = check(t, h, request("POST", "/api/subscriptions", `{"subscription":{"name":"番剧"},"backfill":true}`), 201)
	if !strings.Contains(w.Body.String(), `"id":7`) || !f.backfill {
		t.Fatal(w.Body.String())
	}
	check(t, h, request("POST", "/api/subscriptions", `{"subscription":{"name":"番剧"}}`), 201)
	if f.backfill {
		t.Fatal("backfill should default to false")
	}
	check(t, h, request("POST", "/api/subscriptions/5/edit", `{"subscription":{"name":"番剧"},"selected":["one"]}`), 200)
	if f.id != 5 || f.backfill {
		t.Fatal(f)
	}
	for _, op := range []string{"enable", "disable", "sync"} {
		check(t, h, request("POST", "/api/subscriptions/3/"+op, ""), 204)
		if f.id != 3 || f.action != op {
			t.Fatal(f)
		}
	}
	check(t, h, request("DELETE", "/api/subscriptions/4", ""), 204)
	if f.id != 4 || f.action != "delete" {
		t.Fatal(f)
	}
	hash := strings.Repeat("AB", 20)
	for _, op := range []string{"pause", "resume", "retry", "organize"} {
		check(t, h, request("POST", "/api/tasks/"+hash+"/"+op, ""), 204)
		if f.hash != strings.ToLower(hash) || f.action != op {
			t.Fatal(f)
		}
	}
	f.err = errors.New("订阅不存在")
	w = check(t, h, request("DELETE", "/api/subscriptions/3", ""), 400)
	if !strings.Contains(w.Body.String(), f.err.Error()) {
		t.Fatal(w.Body.String())
	}
	f.err = errors.New("private database detail")
	w = check(t, h, request("GET", "/api/state", ""), 500)
	if strings.Contains(w.Body.String(), f.err.Error()) {
		t.Fatal(w.Body.String())
	}
}

func TestInvalidInput(t *testing.T) {
	h := New(nil, "") // No rejected request should reach the service.
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", "/api/preview", "null", 400},
		{"POST", "/api/preview", "{} {}", 400},
		{"POST", "/api/preview", `{"extra":1}`, 400},
		{"POST", "/api/preview", `{"url":"` + strings.Repeat("x", bodyLimit) + `"}`, 413},
		{"POST", "/api/subscriptions", "{", 400},
		{"POST", "/api/subscriptions/0/enable", "", 400},
		{"POST", "/api/subscriptions/1/delete", "", 404},
		{"POST", "/api/tasks/" + strings.Repeat("x", 40) + "/pause", "", 400},
		{"POST", "/api/tasks/" + strings.Repeat("a", 40) + "/delete", "", 404},
		{"GET", "/api/subscriptions/1/enable", "", 405},
		{"GET", "/dist/.keep", "", 404},
	} {
		check(t, h, request(tc.method, tc.path, tc.body), tc.status)
	}
	r := request("POST", "/api/preview", "{}")
	r.Header.Set("Content-Type", "text/plain")
	check(t, h, r, 415)
}
