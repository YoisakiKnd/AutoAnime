// Package ui draws the same native MyGo views on desktop and WebAssembly.
package ui

import (
	"context"
	"errors"
	"os"
	"runtime"
	"strings"
	"time"

	"autoanime/internal/client"
	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

type page int

const (
	downloads page = iota
	subscriptions
	create
	connection
	discover
	calendar
	home
)

type App struct {
	ctx                            context.Context
	cancel                         context.CancelFunc
	update                         func(func())
	web                            bool
	api                            *client.Client
	address, serverInput, password string
	state                          model.State
	lastUpdate, nextPoll           time.Time
	polling                        bool
	revision                       int
	offline                        string

	page, previous             page
	index                      int
	filter                     int
	dark                       bool
	config                     settingsForm
	collection                 collectionView
	detailID                   int64
	shelfPage                  int
	weekLoading                bool
	weekError                  string
	advanced                   bool
	draft                      model.Subscription
	mikan                      mikanView
	week                       []model.MikanOption
	day                        int
	posters                    posterCache
	options                    ruleFields
	selected                   map[string]bool
	backfill                   bool
	preview                    []model.Item
	review                     releaseReview
	confirmBatch               bool
	previewed                  bool
	showPreview                bool
	previewPage                int
	episodePage, episodeFilter int
	previewDraft               model.Subscription
	previewOptions             ruleFields
	confirm                    bool
	removing                   model.Subscription
	busy, notice               string
	failed                     bool
	until                      time.Time
}

func New() *App {
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{ctx: ctx, cancel: cancel, web: runtime.GOOS == "js", page: home, dark: readDark()}
	if a.web {
		a.api = client.SameOrigin()
	} else {
		a.address = strings.TrimSpace(os.Getenv("AUTOANIME_SERVER"))
		if a.address == "" {
			a.address = "http://127.0.0.1:7890"
		}
		var err error
		a.api, err = client.New(a.address, os.Getenv("AUTOANIME_PASSWORD"))
		if err != nil {
			a.address = ""
			a.offline = err.Error()
			a.navigate(connection)
		}
	}
	return a
}

func (a *App) Start(update func(func())) {
	a.update = update
	a.refresh()
}

func (a *App) Close() { a.cancel() }

// Only the UI thread reads and mutates App. At most one poll is scheduled
// between updates. Discard an old response after switching NAS or a write.
func (a *App) refresh() {
	if a.api == nil || a.polling || a.ctx.Err() != nil {
		return
	}
	a.polling = true
	api, revision := a.api, a.revision
	go func() {
		state, err := api.State(a.ctx)
		a.update(func() {
			if revision != a.revision || a.ctx.Err() != nil {
				return
			}
			a.polling = false
			a.nextPoll = time.Now().Add(2 * time.Second)
			if err != nil {
				a.offline = err.Error()
				return
			}
			if a.page == connection && a.lastUpdate.IsZero() {
				a.config = newSettingsForm(state.Settings)
			}
			a.state, a.lastUpdate, a.offline = state, time.Now(), ""
			a.offerCalendar()
		})
	}()
}

func (a *App) tick(c *ui.Context) {
	if a.update != nil && a.api != nil && !a.polling && a.ctx.Err() == nil {
		if d := time.Until(a.nextPoll); d > 0 {
			c.After(d)
		} else {
			a.refresh()
		}
	}
	if a.notice != "" && !a.failed {
		if d := time.Until(a.until); d > 0 {
			c.After(d)
		} else {
			a.notice = ""
		}
	}
}

func (a *App) navigate(to page) {
	if (to == create || to == connection) && a.page != create && a.page != connection {
		a.previous = a.page
	}
	if to == connection {
		a.config = newSettingsForm(a.state.Settings)
		a.serverInput = a.address
		a.password = ""
	}
	if a.page == connection {
		a.password = ""
	}
	// Never carry an edit target or an opted-in backfill to a new visit.
	if a.page == create && to != create {
		a.draft = model.Subscription{}
		a.clearPreview()
	}
	if to == create {
		if a.draft.ID == 0 {
			a.state.Settings.Apply(&a.draft)
		}
		a.options = fieldsFor(a.draft)
		a.advanced = !a.options.smart || a.draft.Include != "" || a.draft.Exclude != ""
		a.clearPreview()
	}
	a.detailID = 0
	a.page = to
	a.index = 0
	a.notice = ""
}

func (a *App) fail(err error) { a.notice, a.failed = err.Error(), true }

// run serializes user actions without blocking the view or state polling.
// work runs off-thread using snapshots only; done runs via Window.Update.
func (a *App) run(label string, work func(context.Context) error, done func()) {
	if a.busy != "" {
		return
	}
	a.busy, a.notice = label, ""
	go func() {
		err := work(a.ctx)
		a.update(func() {
			if a.ctx.Err() != nil {
				return
			}
			a.busy = ""
			if err != nil {
				a.fail(err)
				return
			}
			done()
		})
	}()
}

func (a *App) changed(message string) {
	a.notice, a.failed, a.until = message, false, time.Now().Add(4*time.Second)
	a.revision++
	a.polling = false
	a.refresh()
}

func (a *App) connect() {
	address := strings.TrimSpace(a.serverInput)
	api, err := client.New(address, a.password)
	if err != nil {
		a.fail(err)
		return
	}
	var state model.State
	a.run("正在连接", func(ctx context.Context) error {
		state, err = api.State(ctx)
		return err
	}, func() {
		a.api, a.address, a.state = api, address, state
		a.offline, a.lastUpdate = "", time.Now()
		a.draft, a.preview, a.previewed, a.backfill = model.Subscription{}, nil, false, false
		a.mikan = mikanView{}
		a.week = nil
		a.weekLoading, a.weekError = false, ""
		a.collection = collectionView{}
		a.shelfPage = 0
		a.posters = posterCache{}
		a.filter = 0
		a.navigate(home)
		a.changed("已连接到 NAS")
	})
}

func (a *App) submit(preview bool) {
	if a.api == nil || a.busy != "" {
		return
	}
	a.checkSnapshot()
	api, sub, backfill := a.api, a.draft, a.backfill
	if err := a.options.apply(&sub.Rule); err != nil {
		a.fail(err)
		return
	}
	sub.Name, sub.URL = strings.TrimSpace(sub.Name), strings.TrimSpace(sub.URL)
	if sub.URL == "" || (!preview && sub.Name == "") {
		a.fail(errors.New("请填写订阅名称和 RSS 地址"))
		return
	}
	if preview {
		a.clearPreview()
		var items []model.Item
		a.run("正在预览", func(ctx context.Context) error {
			var err error
			items, err = api.Releases(ctx, sub)
			return err
		}, func() {
			a.review.all, a.previewed = items, true
			a.refine()
			a.showPreview = true
		})
		return
	}
	if !a.previewed {
		a.fail(errors.New("请先预览匹配结果"))
		return
	}
	// Never send an open-ended backfill: a refreshed feed may include releases
	// the user did not see. The server validates these exact keys again.
	req := model.SaveRequest{Subscription: sub, Selected: a.selectionKeys()}
	if len(req.Selected) > 512 || backfill && len(req.Selected) == 0 {
		a.fail(errors.New("请选 1–512 条发布进行补番"))
		return
	}
	a.run("正在保存订阅", func(ctx context.Context) error { return api.Save(ctx, req) }, func() {
		a.backfill = false
		a.collection.query, a.collection.filter = "", 0
		a.navigate(subscriptions)
		if len(req.Selected) > 0 || backfill {
			if sub.ID != 0 && !sub.Enabled {
				a.changed("已保存，启用并同步后补番")
			} else {
				a.changed("已保存，正在处理补番请求")
			}
		} else if sub.ID != 0 {
			a.changed("订阅已更新，已有下载不受影响")
		} else {
			a.changed("订阅已创建，仅下载之后的新内容")
		}
	})
}

func (a *App) subscription(id int64, action string) {
	api := a.api
	a.run("正在更新订阅", func(ctx context.Context) error { return api.Subscription(ctx, id, action) }, func() {
		a.changed(map[string]string{"sync": "已同步订阅", "disable": "已停用，已有下载不受影响", "enable": "订阅已启用", "delete": "订阅已删除，已有下载已保留"}[action])
	})
}

func (a *App) task(hash, action string) {
	api := a.api
	a.run("正在更新任务", func(ctx context.Context) error { return api.Task(ctx, hash, action) }, func() {
		a.changed(map[string]string{"pause": "任务已暂停", "resume": "任务已继续", "retry": "已提交重试", "organize": "已提交整理重试"}[action])
	})
}
