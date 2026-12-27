package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

func TestMikanToEditor(t *testing.T) {
	const showURL = "https://mikanani.me/RSS/Bangumi?bangumiId=123"
	const groupURL = showURL + "&subgroupid=4"
	const keywordURL = "https://mikanani.me/RSS/Search?searchstr=star"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/state":
			json.NewEncoder(w).Encode(model.State{})
		case "/api/mikan/calendar":
			json.NewEncoder(w).Encode([]model.MikanOption{})
		case "/api/mikan/search":
			if r.URL.Query().Get("q") != "星海" {
				t.Errorf("query: %q", r.URL.RawQuery)
			}
			json.NewEncoder(w).Encode(model.MikanSearch{KeywordURL: keywordURL, Shows: []model.MikanOption{{ID: 123, Name: "星海 第二季", URL: showURL}}})
		case "/api/mikan/groups/123":
			json.NewEncoder(w).Encode([]model.MikanOption{{ID: 4, Name: "青空", URL: groupURL}})
		default:
			t.Errorf("unexpected request before confirmation: %s", r.URL.Path)
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	t.Setenv("AUTOANIME_SERVER", srv.URL)
	t.Setenv("AUTOANIME_PASSWORD", "")
	for _, width := range []int{320, 1120} {
		a := New()
		a.web = true
		updates := make(chan func(), 8)
		a.Start(func(f func()) { updates <- f })
		tt := ui.NewTester(a.View, width, 800)
		wait := func() {
			t.Helper()
			select {
			case fn := <-updates:
				fn()
				tt.Frame()
			case <-time.After(3 * time.Second):
				t.Fatal("timeout", tt.Texts())
			}
		}
		wait()
		wait() // independent first-run schedule
		click(t, tt, "蜜柑搜索")
		input, ok := tt.Find("番剧搜索词")
		if !ok {
			t.Fatal(tt.Texts())
		}
		tt.ClickAt(input.X+14, input.Y+18)
		tt.Type("星海")
		click(t, tt, "搜索")
		wait()
		if !tt.HasText("星海 第二季") {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "选字幕组")
		wait()
		if !tt.HasText("青空") {
			t.Fatal(tt.Texts())
		}
		a.previewed, a.backfill = true, true
		click(t, tt, "选用")
		if a.page != create || a.draft.URL != groupURL || !strings.Contains(a.draft.Name, "青空") || a.previewed || a.backfill {
			t.Fatal(a.draft, tt.Texts())
		}
		click(t, tt, "返回")
		click(t, tt, "返回番剧列表")
		click(t, tt, "全部字幕组")
		if a.draft.URL != showURL || a.draft.Name != "星海 第二季" {
			t.Fatal(a.draft)
		}
		click(t, tt, "按番名搜索")
		click(t, tt, "按关键词订阅")
		if a.draft.URL != keywordURL || a.draft.Name != "星海" || a.page != create {
			t.Fatal(a.draft)
		}
		a.Close()
	}
}
