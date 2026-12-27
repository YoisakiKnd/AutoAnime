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

func TestWallDetailAndFilters(t *testing.T) {
	t.Setenv("AUTOANIME_SERVER", "")
	for _, width := range []int{320, 768, 1280} {
		a := New()
		a.web = true
		a.lastUpdate = time.Now()
		a.page = subscriptions
		s := model.Subscription{ID: 2, Name: "星海 · 青空", Enabled: true, URL: "https://example.org/rss?token=private", Rule: model.Rule{Season: 2, Cover: "202610/abcd.jpg"}}
		a.state = model.State{Subscriptions: []model.Subscription{s, {ID: 3, Name: "冬日", Enabled: false}}, Tasks: []model.Task{{Hash: "h", SubscriptionID: s.ID, Episode: 2, Season: 2, Status: "completed", Title: "星海 02"}}}
		tt := ui.NewTester(a.View, width, 830)
		click(t, tt, "查看订阅：星海 · 青空")
		if a.detailID != s.ID || !tt.HasText("未添加：E01") || !tt.HasText("星海 02") || strings.Contains(strings.Join(tt.Texts(), ""), "private") {
			t.Fatal(width, tt.Texts())
		}
		click(t, tt, "删除")
		click(t, tt, "取消")
		if a.detailID != s.ID || a.confirm || a.busy != "" {
			t.Fatal("cancel did not preserve drawer")
		}
		click(t, tt, "选集 / 编辑")
		if a.draft.ID != s.ID || a.detailID != 0 {
			t.Fatal(a.draft)
		}
		click(t, tt, "返回")
		click(t, tt, "列表视图")
		click(t, tt, "已停用")
		if !tt.HasText("冬日") || tt.HasText(s.Name) {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "全部")
		click(t, tt, "筛选订阅")
		tt.Type("青空")
		if tt.HasText("冬日") || !tt.HasText(s.Name) {
			t.Fatal(tt.Texts())
		}
		click(t, tt, "海报墙")
		click(t, tt, "查看订阅：星海 · 青空")
		a.state.Subscriptions = nil
		tt.Frame()
		if a.detailID != 0 {
			t.Fatal("drawer kept deleted subscription")
		}
		a.Close()
	}
}

func TestDashboardToQueueAndAppearance(t *testing.T) {
	dir := t.TempDir()
	for _, env := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(env, dir)
	}
	t.Setenv("AUTOANIME_SERVER", "")
	a := New()
	defer a.Close()
	a.web = true
	a.lastUpdate = time.Now()
	a.state.Tasks = []model.Task{{Hash: "done", Status: "completed", Title: "第一集"}, {Hash: "active", Status: "downloading", Title: "第二集", Size: 100, Downloaded: 30}}
	tt := ui.NewTester(a.View, 1200, 840)
	click(t, tt, "深色模式")
	if !a.dark || !readDark() {
		t.Fatal("theme was not remembered")
	}
	click(t, tt, "查看已完成")
	if a.page != downloads || !tt.HasText("第一集") || tt.HasText("第二集") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "浅色模式")
	if readDark() {
		t.Fatal("theme reset")
	}
	click(t, tt, "追番首页")
	click(t, tt, "查看下载中")
	if !tt.HasText("第二集") || tt.HasText("第一集") {
		t.Fatal(tt.Texts())
	}
}

func TestSlowCalendarDoesNotBlockNewSubscription(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/state":
			json.NewEncoder(w).Encode(model.State{})
		case "/api/mikan/calendar":
			close(started)
			select {
			case <-r.Context().Done():
				return
			case <-release:
			}
			json.NewEncoder(w).Encode([]model.MikanOption{})
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer srv.Close()
	t.Setenv("AUTOANIME_SERVER", srv.URL)
	a := New()
	defer a.Close()
	updates := make(chan func(), 4)
	a.Start(func(f func()) { updates <- f })
	tt := ui.NewTester(a.View, 375, 820)
	wait := func() {
		t.Helper()
		select {
		case f := <-updates:
			f()
			tt.Frame()
		case <-time.After(3 * time.Second):
			t.Fatal("missing update")
		}
	}
	wait()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("no schedule request")
	}
	click(t, tt, "添加第一个订阅")
	a.draft.Name = "测试"
	close(release)
	wait()
	if a.page != create || a.draft.Name != "测试" || a.busy != "" || a.weekLoading {
		t.Fatal("calendar disturbed the editor")
	}
	click(t, tt, "选集预览")
	if !a.showPreview || !tt.HasText("匹配预览") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "订阅设置")
	if a.showPreview || a.draft.Name != "测试" {
		t.Fatal("tab lost form state")
	}
}
