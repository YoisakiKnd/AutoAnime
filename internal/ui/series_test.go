package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

func TestCalendarEditAndSelection(t *testing.T) {
	show := model.MikanOption{Day: 1, Name: "星海 第二季", ID: 3, URL: "https://example.org/rss"}
	sub := model.Subscription{ID: 4, Name: show.Name, URL: show.URL, Enabled: true, Rule: model.Rule{Season: 2}}
	saved := make(chan model.SaveRequest, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/state":
			json.NewEncoder(w).Encode(model.State{Subscriptions: []model.Subscription{sub}})
		case "/api/mikan/calendar":
			json.NewEncoder(w).Encode([]model.MikanOption{show})
		case "/api/mikan/groups/3":
			json.NewEncoder(w).Encode([]model.MikanOption{{ID: 2, Name: "青空", URL: show.URL + "?fansub=2"}})
		case "/api/preview":
			json.NewEncoder(w).Encode([]model.Item{{Title: "星海 01", Episode: 1, Quality: "1080p", Key: "a"}, {Title: "星海 02", Episode: 2, Quality: "1080p", Key: "hd"}, {Title: "星海 02", Episode: 2, Quality: "720p", Key: "b"}})
		case "/api/subscriptions/4/edit":
			var req model.SaveRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			saved <- req
			json.NewEncoder(w).Encode(sub)
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	t.Setenv("AUTOANIME_SERVER", srv.URL)
	a := New()
	defer a.Close()
	a.web = true
	updates := make(chan func(), 8)
	a.Start(func(fn func()) { updates <- fn })
	tt := ui.NewTester(a.View, 1120, 1140)
	wait := func() {
		t.Helper()
		select {
		case next := <-updates:
			next()
			tt.Frame()
		case <-time.After(3 * time.Second):
			t.Fatal(tt.Texts())
		}
	}
	wait()
	click(t, tt, "新番日历")
	wait()
	click(t, tt, "周一")
	click(t, tt, "选择版本")
	wait()
	click(t, tt, "查看发布")
	wait()
	if !a.options.smart || a.options.season != "2" || a.options.series != "星海" || a.backfill || a.options.library {
		t.Fatal(a.options)
	}
	click(t, tt, "我的订阅")
	click(t, tt, "选集 / 编辑")
	click(t, tt, "1080p")
	click(t, tt, "预览匹配")
	wait()
	click(t, tt, "E02")
	if tt.HasText("星海 01") || !tt.HasText("星海 02") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "选这条")
	click(t, tt, "720p")
	tt.Frame()
	if len(a.selected) > 0 || !a.previewed || len(a.preview) != 1 || a.preview[0].Key != "b" {
		t.Fatal("stale selection survived a rule change")
	}
	click(t, tt, "E02")
	click(t, tt, "选这条")
	click(t, tt, "保存并补 1 条")
	wait()
	req := <-saved
	if req.Backfill || req.Subscription.ID != 4 || req.Subscription.Rule.Quality != "720p" || len(req.Selected) != 1 || req.Selected[0] != "b" {
		t.Fatal(req)
	}
	wait()
	click(t, tt, "新建订阅")
	if a.draft.ID != 0 || a.options.smart || len(a.selected) != 0 {
		t.Fatal("edit leaked into new subscription")
	}
}

func TestSeriesFormAndGaps(t *testing.T) {
	if guessSeason("星海 第十七季") != 17 || guessSeason("星海 S02") != 2 {
		t.Fatal("season")
	}
	f := ruleFields{smart: true, season: "2", offset: "-28", from: "1", to: "12", library: true, series: "星海"}
	var r model.Rule
	if err := f.apply(&r); err != nil || r.Offset != -28 || r.Series != "星海" {
		t.Fatal(r, err)
	}
	f.from = "?"
	if f.apply(&r) == nil {
		t.Fatal("bad range")
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Children(func() {
			seriesProgress(c, r, []model.Task{{Season: 2, Episode: 1, Status: "completed"}, {Season: 2, Episode: 3}, {Season: 1, Episode: 2}})
		})
	}, 320, 720)
	if !tt.HasText("未添加：E02") {
		t.Fatal(tt.Texts())
	}
}
