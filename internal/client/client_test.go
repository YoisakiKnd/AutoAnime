package client

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"autoanime/internal/model"
)

func TestAPI(t *testing.T) {
	sub := model.Subscription{Name: "新番", URL: "https://example.org/rss", Include: "1080p", Exclude: "合集"}
	hash := strings.Repeat("a", 40)
	calls := make(chan string, 12)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls <- r.Method + " " + r.URL.Path
		if u, p, ok := r.BasicAuth(); !ok || u != "admin" || p != "密 码" {
			t.Error("expected admin credentials")
		}
		if r.Method != "GET" && r.Header.Get("Content-Type") != "application/json" {
			t.Error("missing JSON content type")
		}
		switch r.URL.Path {
		case "/api/state":
			fmt.Fprint(w, `{"tasks":[{"status":"downloading","downloaded":32,"subscription_id":7}]}`)
		case "/api/preview":
			var got model.Subscription
			if json.NewDecoder(r.Body).Decode(&got) != nil || got != sub {
				t.Errorf("preview: %+v", got)
			}
			fmt.Fprint(w, `[{"title":"第一集"}]`)
		case "/api/subscriptions":
			var got struct {
				Subscription model.Subscription
				Backfill     bool
			}
			if json.NewDecoder(r.Body).Decode(&got) != nil || got.Subscription != sub || !got.Backfill {
				t.Errorf("create: %+v", got)
			}
			w.WriteHeader(201)
			fmt.Fprint(w, `{"id":7}`)
		default:
			w.WriteHeader(204)
		}
	}))
	defer srv.Close()
	c, err := New(srv.URL+"/", "密 码")
	if err != nil {
		t.Fatal(err)
	}
	check := func(err error, route string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if got := <-calls; got != route {
			t.Errorf("got %q, want %q", got, route)
		}
	}
	ctx := t.Context()
	s, err := c.State(ctx)
	check(err, "GET /api/state")
	if len(s.Tasks) != 1 || s.Tasks[0].SubscriptionID != 7 || s.Tasks[0].Downloaded != 32 {
		t.Fatal(s)
	}
	items, err := c.Preview(ctx, sub)
	check(err, "POST /api/preview")
	if len(items) != 1 || items[0].Title != "第一集" {
		t.Fatal(items)
	}
	check(c.Create(ctx, sub, true), "POST /api/subscriptions")
	for _, op := range []string{"enable", "disable", "sync"} {
		check(c.Subscription(ctx, 7, op), "POST /api/subscriptions/7/"+op)
	}
	check(c.Subscription(ctx, 7, "delete"), "DELETE /api/subscriptions/7")
	for _, op := range []string{"pause", "resume", "retry"} {
		check(c.Task(ctx, hash, op), "POST /api/tasks/"+hash+"/"+op)
	}
}

func TestRejectsInvalidAddressAndRedirect(t *testing.T) {
	for _, s := range []string{"", "nas:7890", "file:///tmp/", "http://user:secret@localhost", "http://host/path", "https://host/?token=secret"} {
		if _, err := New(s, "secret"); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("unsafe address %q: %v", s, err)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/state":
			http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
		case "/api/preview":
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":"包含正则无效"}`)
		default:
			t.Error("redirect followed")
		}
	}))
	defer srv.Close()
	c, _ := New(srv.URL, "secret")
	if _, err := c.State(t.Context()); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatal(err)
	}
	if _, err := c.Preview(t.Context(), model.Subscription{}); err == nil || err.Error() != "包含正则无效" {
		t.Fatal(err)
	}
}
