package ui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

func click(t *testing.T, tt *ui.Tester, title string) {
	t.Helper()
	if err := tt.Click(title); err != nil {
		t.Fatalf("click %q: %v; texts %q", title, err, tt.Texts())
	}
}

func TestCreateFromEmptyDashboard(t *testing.T) {
	created := make(chan model.Subscription, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/state":
			fmt.Fprint(w, `{"tasks":[],"subscriptions":[]}`)
		case "/api/mikan/calendar":
			fmt.Fprintf(w, `[{"day":%d,"id":7,"name":"星海新篇"}]`, todayIndex())
		case "/api/preview":
			fmt.Fprint(w, `[{"title":"第 1 集"}]`)
		case "/api/subscriptions":
			var data struct {
				Subscription model.Subscription
				Backfill     *bool
			}
			if err := json.NewDecoder(r.Body).Decode(&data); err != nil || data.Backfill == nil || *data.Backfill {
				t.Errorf("backfill must be explicitly off: %+v, %v", data, err)
			}
			created <- data.Subscription
			w.WriteHeader(201)
			fmt.Fprint(w, `{"id":1}`)
		default:
			t.Errorf("unexpected request: %v", r.URL)
		}
	}))
	defer srv.Close()
	t.Setenv("AUTOANIME_SERVER", srv.URL)
	t.Setenv("AUTOANIME_PASSWORD", "")
	a := New()
	defer a.Close()
	updates := make(chan func(), 4)
	a.Start(func(f func()) { updates <- f })
	tt := ui.NewTester(a.View, 1120, 780)
	wait := func() {
		t.Helper()
		select {
		case fn := <-updates:
			fn()
			tt.Frame()
		case <-time.After(3 * time.Second):
			t.Fatal("no update")
		}
	}
	wait()
	wait() // The first-run home loads the public schedule independently.
	if !tt.HasText("星海新篇") || len(created) != 0 {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "添加第一个订阅")
	if a.backfill || a.page != create {
		t.Fatal("expected an empty opt-in form")
	}
	for _, field := range []struct{ title, value string }{{"订阅名称", "星海"}, {"RSS 地址", "https://example.org/rss"}, {"包含正则（可选）", "1080p"}, {"排除正则（可选）", "合集"}} {
		r, ok := tt.Find(field.title)
		if !ok {
			t.Fatal(field.title)
		}
		tt.ClickAt(r.X+32, r.Y+r.H+25)
		tt.Type(field.value)
	}
	click(t, tt, "预览匹配")
	wait()
	if !tt.HasText("第 1 集") || len(created) != 0 {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "创建订阅")
	wait()
	if a.page != subscriptions || a.backfill || a.previewed {
		t.Fatal("form not reset")
	}
	if got := <-created; got.Name != "星海" || got.URL != "https://example.org/rss" || got.Include != "1080p" || got.Exclude != "合集" {
		t.Error(got)
	}
	wait()
}

func TestNarrowControlsAndDeleteGuard(t *testing.T) {
	t.Setenv("AUTOANIME_SERVER", "")
	a := New()
	defer a.Close()
	a.web = true
	a.lastUpdate = time.Now()
	a.state = model.State{
		Subscriptions: []model.Subscription{{ID: 1, Name: "测试订阅", URL: "https://example.org/rss?token=secret", Enabled: true}},
		Tasks:         []model.Task{{Hash: "a", Status: "downloading", Title: "第一集", Size: 1024, Downloaded: 256, Speed: 3072}, {Hash: "b", Status: "error", Title: "第二集", Error: "传输失败"}},
	}
	tt := ui.NewTester(a.View, 320, 800)
	if !tt.HasText("25.0%") || !tt.HasText("3.0 KiB/s") || !tt.HasText("暂停") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "异常")
	if tt.HasText("第一集") || !tt.HasText("重试") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "我的订阅")
	if strings.Contains(strings.Join(tt.Texts(), ""), "secret") {
		t.Error("leaked subscription token")
	}
	click(t, tt, "删除")
	if !a.confirm {
		t.Fatal("deletion should require confirmation")
	}
	click(t, tt, "取消")
	if a.confirm || a.busy != "" {
		t.Fatal("cancel should keep the subscription")
	}
	click(t, tt, "新建订阅")
	if a.backfill {
		t.Fatal("unexpected backfill")
	}
	a.previewed = true
	a.review.all = []model.Item{{Key: "abc"}}
	a.refine()
	tt.Frame()
	click(t, tt, "补下已有匹配项")
	if !a.backfill {
		t.Fatal("backfill not enabled")
	}
	click(t, tt, "返回")
	click(t, tt, "新建订阅")
	if a.backfill {
		t.Fatal("backfill should not carry over to a new visit")
	}
}

func TestProgressBounds(t *testing.T) {
	for _, tc := range []struct {
		task model.Task
		want float32
	}{{model.Task{Size: 0}, 0}, {model.Task{Size: 10, Downloaded: -1}, 0}, {model.Task{Size: 2, Downloaded: 3}, 100}, {model.Task{Status: "completed"}, 100}} {
		if got, _ := progress(tc.task); got != tc.want {
			t.Errorf("%+v: got %v", tc, got)
		}
	}
}
