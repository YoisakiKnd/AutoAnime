package ui

import (
	"fmt"
	"time"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

var days = []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六", "剧场版", "OVA"}

func todayIndex() int { return int(time.Now().In(time.FixedZone("UTC+8", 8*3600)).Weekday()) }

// Only an empty home needs the public airing list. Fetch it independently
// of mutations so a slow Mikan connection cannot block manual RSS entry.
func (a *App) offerCalendar() {
	if a.page == home && len(a.state.Subscriptions) == 0 && len(a.state.Tasks) == 0 && a.week == nil && a.weekError == "" {
		a.loadCalendar()
	}
}
func (a *App) loadCalendar() {
	if a.api == nil || a.update == nil || a.weekLoading {
		return
	}
	a.weekLoading, a.weekError = true, ""
	api := a.api
	go func() {
		week, err := api.Calendar(a.ctx)
		a.update(func() {
			if a.ctx.Err() != nil || api != a.api {
				return
			}
			a.weekLoading = false
			if err != nil {
				a.weekError = err.Error()
				return
			}
			if a.week == nil {
				a.day = todayIndex()
			}
			a.week = week
			if a.page == calendar && a.mikan.show.ID == 0 {
				a.index = 0
			}
		})
	}()
}
func (a *App) airing(day int) []model.MikanOption {
	var list []model.MikanOption
	for _, s := range a.week {
		if s.Day == day {
			list = append(list, s)
		}
	}
	return list
}
func (a *App) calendarStatus(c *ui.Context) {
	p := colors(c)
	if a.weekLoading {
		ui.Row(c).Center().Gap(10).Padding(22).Children(func() { ui.Spinner(c); label(c, "正在读取蜜柑放送表…") })
	} else if a.weekError != "" {
		ui.Row(c).Gap(8).Padding(13).Radius(11).Background(p.cream).Children(func() {
			label(c, "放送表暂时不可用 · "+a.weekError).TextColor(p.amber).MaxLines(3).Grow(1)
			button(c, "重试", nil, false).OnClick(a.loadCalendar)
		})
	}
}
func (a *App) calendarPage(c *ui.Context) {
	l, p := viewport(c), colors(c)
	if a.mikan.show.ID != 0 {
		a.mikanPage(c, l.mobile)
		return
	}
	a.calendarStatus(c)
	if a.week == nil {
		return
	}
	var counts [9]int
	for _, show := range a.week {
		if show.Day >= 0 && show.Day < len(counts) {
			counts[show.Day]++
		}
	}
	today := todayIndex()
	cols := 9
	if l.width < 610 {
		cols = 7
	}
	ui.Grid(c).Columns(cols).Gap(5).Children(func() {
		for _, d := range []int{1, 2, 3, 4, 5, 6, 0, 7, 8} {
			if d > 6 && cols == 7 {
				break
			}
			b := ui.ButtonBase(c).Column().Label(days[d]).Height(62).Radius(12).Gap(4).Cursor(ui.CursorPointer)
			if d == a.day {
				b.Background(p.solid).TextColor(white)
			} else {
				b.Background(p.surface).Border(1, p.line).TextColor(p.muted)
				if b.Hovered() {
					b.TextColor(p.accent).Background(p.tint)
				}
			}
			b.OnClick(func() { a.day = d; a.index = 0 }).Children(func() {
				ui.Text(c, days[d]).FontSize(13).FontWeight(630).SingleLine()
				summary := fmt.Sprint(counts[d])
				if d == today {
					summary = "今天"
				} else if cols == 9 {
					summary += " 部"
				}
				ui.Text(c, summary).FontSize(11).SingleLine()
			})
		}
	})
	shows := a.airing(a.day)
	ui.Row(c).Gap(8).Children(func() {
		heading(c, fmt.Sprintf("%s · %d 部", days[a.day], len(shows)), nil)
		ui.Spacer(c)
		if cols == 7 {
			for _, d := range []int{7, 8} {
				button(c, days[d], nil, d == a.day).PaddingX(8).Height(31).OnClick(func() { a.day = d; a.index = 0 })
			}
		} else {
			label(c, "蜜柑计划 · 放送表")
		}
	})
	if len(shows) == 0 {
		label(c, "暂无排期，可以按番名搜索或手动添加 RSS。")
		return
	}
	count, h := gridSize(l.width)
	following := a.followed()
	ui.Grid(c.Key(a.day)).Columns(count).Gap(14).Children(func() {
		for _, show := range chunk(shows, &a.index) {
			a.catalogTile(c.Key(show.ID), show, h, following[show.Cover])
		}
	})
	pager(c, &a.index, len(shows))
}
