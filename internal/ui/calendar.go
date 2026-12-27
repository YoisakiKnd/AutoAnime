package ui

import (
	"bytes"
	"context"
	"fmt"
	"image/jpeg"
	"time"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

// Thumbnails travel through the same authenticated client as the catalog,
// not through a third-party URL carrying NAS credentials. Bound both the
// resident set and in-flight work, including on WASM.
type posterCache struct {
	images map[string]ui.ImageSource
	order  []string
	active int
}

func (a *App) poster(c *ui.Context, key string, w, h float32) {
	cache := &a.posters
	if cache.images == nil {
		cache.images = make(map[string]ui.ImageSource)
	}
	src, exists := cache.images[key]
	if src != nil {
		pic := ui.Image(c, src).Fit(ui.Cover).Height(h).Radius(10)
		if w > 0 {
			pic.Width(w).Shrink(0)
		} else {
			pic.FillWidth()
		}
		return
	}
	bg := ui.Box(c).Height(h).Radius(10).Gradient(ice, ui.Hex("#D5DBFC"), 130).Center()
	if w > 0 {
		bg.Width(w).Shrink(0)
	} else {
		bg.FillWidth()
	}
	bg.Children(func() { ui.Icon(c, feed).TextColor(blue).FontSize(20) })
	if exists || key == "" || a.api == nil || a.update == nil || cache.active >= 4 {
		return
	}
	api := a.api
	cache.images[key] = nil
	cache.active++
	go func() {
		data, err := api.Cover(a.ctx, key)
		var image ui.ImageSource
		if err == nil {
			if cfg, err := jpeg.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width <= 640 && cfg.Height <= 960 {
				image, _ = ui.DecodeImage(data)
			}
		}
		a.update(func() {
			if a.ctx.Err() != nil || api != a.api {
				return
			}
			cache.active--
			cache.images[key] = image
			cache.order = append(cache.order, key)
			if len(cache.order) > 60 {
				delete(cache.images, cache.order[0])
				cache.order = cache.order[1:]
			}
		})
	}()
}

func (a *App) loadCalendar() {
	api := a.api
	if api == nil || a.busy != "" {
		return
	}
	var week []model.MikanOption
	a.run("正在获取蜜柑放送表", func(ctx context.Context) error {
		var err error
		week, err = api.Calendar(ctx)
		return err
	}, func() {
		if a.week == nil {
			a.day = int(time.Now().In(time.FixedZone("UTC+8", 8*3600)).Weekday())
		}
		a.week = week
		a.index = 0
		a.mikan.show = model.MikanOption{}
	})
}

var days = []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六", "剧场版", "OVA"}

func (a *App) calendarPage(c *ui.Context) {
	w, _ := c.Size()
	if a.mikan.show.ID != 0 {
		a.mikanPage(c, w < 640)
		return
	}
	if a.week == nil {
		if a.busy == "" {
			button(c, "重新加载日历", refreshIcon, false).Disabled(a.api == nil).OnClick(a.loadCalendar)
		}
		return
	}
	columns := 9
	if w < 600 || w >= 760 && w < 900 {
		columns = 5
	}
	ui.Grid(c).Columns(columns).Gap(6).Children(func() {
		for _, d := range []int{1, 2, 3, 4, 5, 6, 0, 7, 8} {
			button(c, days[d], nil, a.day == d).PaddingX(2).Height(34).OnClick(func() { a.day = d; a.index = 0 })
		}
	})
	var shows []model.MikanOption
	for _, show := range a.week {
		if show.Day == a.day {
			shows = append(shows, show)
		}
	}
	ui.Row(c).Gap(8).Children(func() {
		ui.Text(c, fmt.Sprintf("%s  ·  %d 部", days[a.day], len(shows))).FontSize(17).FontWeight(650)
		ui.Spacer(c)
		label(c, "蜜柑计划 · 放送表").FontSize(12)
	})
	if len(shows) == 0 {
		label(c, "暂无排期，可通过蜜柑搜索或手动添加 RSS。")
		return
	}
	if w >= 760 {
		w -= 204
	}
	count := max(2, min(6, int((w-30)/167)))
	height := min(float32(244), (w-48)/float32(count)*1.25)
	ui.Grid(c.Key(a.day)).Columns(count).Gap(12).Children(func() {
		for _, show := range chunk(shows, &a.index) {
			card(c.Key(show.ID)).Padding(9).Gap(9).Radius(13).Children(func() {
				a.poster(c, show.Cover, 0, height)
				ui.Text(c, show.Name).FontSize(14).FontWeight(650).LineHeight(1.4).Height(41).MaxLines(2).Tooltip(show.Name)
				button(c, "选择版本", nil, false).TextColor(blue).PaddingX(4).Height(32).Disabled(a.busy != "").OnClick(func() { a.loadMikanGroups(show) })
			})
		}
	})
	pager(c, &a.index, len(shows))
}
