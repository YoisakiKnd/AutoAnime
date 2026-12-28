package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

func TestSettingsToStrictDraftAndBoundedBackfill(t *testing.T) {
	for _, width := range []int{320, 1180} {
		saved := make(chan model.SaveRequest, 1)
		settings := make(chan model.Settings, 1)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/settings":
				var v model.Settings
				if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
					t.Error(err)
				}
				settings <- v
				w.WriteHeader(204)
			case "/api/preview":
				json.NewEncoder(w).Encode([]model.Item{
					{Key: "skip", Episode: 1, SubtitleType: "内封"},
					{Key: "a", Episode: 1, Quality: "1080p", Subtitle: "简", SubtitleType: "内嵌"},
					{Key: "b", Episode: 1, Quality: "1080p", Subtitle: "简", SubtitleType: "内嵌"},
					{Key: "c", Episode: 2, Quality: "1080p", Subtitle: "简", SubtitleType: "内嵌"},
					{Key: "taken", Episode: 3, Taken: true, Quality: "1080p", Subtitle: "简", SubtitleType: "内嵌"},
				})
			case "/api/subscriptions":
				var req model.SaveRequest
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
				}
				saved <- req
				w.WriteHeader(201)
			case "/api/state":
				json.NewEncoder(w).Encode(model.State{Settings: model.Settings{SubtitleType: "内嵌"}, Subscriptions: []model.Subscription{{ID: 1, Name: "原订阅"}}})
			default:
				t.Errorf("unexpected %s", r.URL)
			}
		}))
		defer srv.Close()
		t.Setenv("AUTOANIME_SERVER", srv.URL)
		a := New()
		defer a.Close()
		a.web = true
		updates := make(chan func(), 8)
		a.Start(func(f func()) { updates <- f })
		tt := ui.NewTester(a.View, width, 1250)
		wait := func() {
			t.Helper()
			select {
			case f := <-updates:
				f()
				tt.Frame()
			case <-time.After(3 * time.Second):
				t.Fatal(tt.Texts())
			}
		}
		wait()
		click(t, tt, "系统设置")
		click(t, tt, "外挂")
		click(t, tt, "恢复默认")
		click(t, tt, "内嵌")
		click(t, tt, "保存设置")
		wait()
		wait()
		if (<-settings).SubtitleType != "内嵌" || a.state.Subscriptions[0].Rule.SubtitleType != "" {
			t.Fatal("default rewrote old rules")
		}
		click(t, tt, "返回")
		a.chooseMikan(model.MikanOption{ID: 1, Name: "星海", URL: "https://example.org/all"}, model.MikanOption{ID: 2, Name: "青空", URL: "https://example.org/group"})
		wait()
		if a.draft.Rule.SubtitleType != "内嵌" || len(a.preview) != 4 || a.backfill {
			t.Fatal(a.draft, tt.Texts())
		}
		click(t, tt, "按此版本")
		if a.draft.Rule.Quality != "1080p" || a.draft.Rule.Subtitle != "简" || len(a.selected) != 0 {
			t.Fatal(a.draft)
		}
		click(t, tt, "补下已有匹配项")
		tt.Frame()
		if !tt.HasText("将补下") || a.review.batch["b"] || a.review.batch["taken"] {
			t.Fatal(a.review.batch, tt.Texts())
		}
		click(t, tt, "保存并补 2 条")
		if !a.confirmBatch || len(saved) != 0 {
			t.Fatal("skipped confirmation")
		}
		click(t, tt, "取消")
		if a.backfill {
			t.Fatal("cancel left bulk download armed")
		}
		click(t, tt, "补下已有匹配项")
		click(t, tt, "内封")
		tt.Frame()
		if a.backfill || a.confirmBatch || len(saved) != 0 || len(a.preview) > 0 {
			t.Fatal("unsafe fallback after filter change")
		}
		click(t, tt, "内嵌")
		tt.Frame()
		click(t, tt, "补下已有匹配项")
		click(t, tt, "保存并补 2 条")
		click(t, tt, "确认补番")
		wait()
		req := <-saved
		if req.Backfill || req.Subscription.URL != "https://example.org/group" || req.Subscription.Rule.SubtitleType != "内嵌" || !slices.Equal(req.Selected, []string{"a", "c"}) {
			t.Fatal(req)
		}
		wait()
	}
}
