package ui

import (
	"fmt"
	"strconv"
	"strings"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewTasks(filter int) { a.filter = filter; a.navigate(downloads) }

func (a *App) metrics(c *ui.Context, l layout) {
	p := colors(c)
	var active, done int
	var rate int64
	for _, t := range a.state.Tasks {
		switch t.Status {
		case "completed":
			done++
		case "downloading":
			active++
			rate += max(0, t.Speed)
		}
	}
	value, unit, _ := strings.Cut(bytesText(rate), " ")
	data := []struct {
		title, value, unit string
		icon               *ui.SVG
		fg, bg             ui.Color
		open               func()
	}{
		{"订阅总数", strconv.Itoa(len(a.state.Subscriptions)), "", libraryIcon, p.accent, p.tint, func() { a.collection.filter, a.collection.query = 0, ""; a.navigate(subscriptions) }},
		{"下载中", strconv.Itoa(active), "", down, p.cyan, p.sky, func() { a.viewTasks(1) }},
		{"下载速度", value, unit + "/s", speed, p.amber, p.cream, func() { a.viewTasks(1) }},
		{"已完成", strconv.Itoa(done), "", check, p.green, p.mint, func() { a.viewTasks(2) }},
	}
	cols := 4
	gap := float32(14)
	if l.width < 625 {
		cols = 2
		gap = 9
	}
	small := l.width/float32(cols) < 210
	ui.Grid(c).Columns(cols).Gap(gap).Children(func() {
		for _, item := range data {
			b := ui.ButtonBase(c).Label("查看"+item.title).Justify(ui.Start).Gap(13).Padding(17).Radius(15).Border(1, p.line).Background(p.surface).Cursor(ui.CursorPointer)
			iconSize, number := float32(42), float32(23)
			if small {
				iconSize, number = 31, 19
				b.Padding(10).Gap(8)
			}
			if b.Hovered() {
				b.BorderColor(item.fg)
			}
			b.OnClick(item.open).Children(func() {
				ui.Box(c).Size(iconSize, iconSize).Radius(11).Background(item.bg).Center().Children(func() { ui.Icon(c, item.icon).FontSize(iconSize * .55).TextColor(item.fg) })
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					title := item.title
					if item.unit != "" && small {
						title = "速度 · " + item.unit
					}
					label(c, title).FontSize(12).FontWeight(530).SingleLine()
					ui.Row(c).Gap(4).AlignItems(ui.Baseline).Children(func() {
						ui.Text(c, item.value).FontWeight(730).FontSize(number).FontFeatures("tnum").SingleLine()
						if item.unit != "" && !small {
							label(c, item.unit).FontSize(12)
						}
					})
				})
			})
		}
	})
}
func (a *App) dashboard(c *ui.Context, l layout) {
	empty := len(a.state.Subscriptions) == 0 && len(a.state.Tasks) == 0
	if empty {
		a.welcome(c, l)
		a.today(c, l)
		return
	}
	a.metrics(c, l)
	bySub := a.groupedTasks()
	if len(a.state.Subscriptions) > 0 {
		a.shelf(c, l, bySub)
	}
	var recent []model.Task
	var failures int
	for _, t := range a.state.Tasks {
		if faulty(t) {
			failures++
		}
		if t.Status != "completed" && len(recent) < 4 {
			recent = append(recent, t)
		}
	}
	if len(recent) == 0 {
		recent = a.state.Tasks[:min(3, len(a.state.Tasks))]
	}
	split := l.width >= 875
	panels := ui.Column(c).Gap(15)
	if split {
		panels.Row().AlignItems(ui.Start)
	}
	panels.Children(func() {
		q := ui.Column(c).Gap(10)
		if split {
			q.Grow(1.6)
		}
		q.Children(func() {
			ui.Row(c).Gap(7).Children(func() {
				heading(c, "近期下载", down)
				ui.Spacer(c)
				if failures != 0 {
					p := colors(c)
					button(c, "异常", nil, false).TextColor(p.red).Background(p.blush).Height(27).PaddingX(9).OnClick(func() { a.viewTasks(3) })
				}
				textAction(c, "全部任务", func() { a.viewTasks(0) })
			})
			if len(recent) == 0 {
				card(c).Center().MinHeight(135).Gap(8).Padding(18).Children(func() {
					ui.Icon(c, clockIcon).TextColor(colors(c).accent).FontSize(24)
					label(c, "等待匹配的新发布")
				})
			} else {
				a.queue(c, recent, split || l.width < 630)
			}
		})
		if len(a.state.Subscriptions) > 0 {
			a.attention(c, bySub, split)
		}
	})
}

func (a *App) welcome(c *ui.Context, l layout) {
	p := colors(c)
	compact := l.width < 600
	hero := ui.Column(c).Radius(19).Clip().Padding(26, 28).Gap(10).Gradient(ui.Hex("#ECE6FF"), ui.Hex("#DBE8FF"), 103)
	if p.theme.Dark {
		hero.Gradient(ui.Hex("#342956"), ui.Hex("#282D52"), 103)
	}
	if compact {
		hero.Padding(18, 16, 80, 16).Gap(9)
	}
	hero.Children(func() {
		h := min(float32(200), (l.width-266)/2.6)
		if compact {
			h = 100
		}
		art := ui.Image(c, coast).Absolute().Bottom(0).Right(0).Size(h*2.6, h).ZIndex(-1).PassThrough()
		if p.theme.Dark {
			art.Opacity(.72)
		}
		title := float32(27)
		if compact {
			title = 21
		}
		ui.Column(c).Gap(9).Children(func() {
			ui.Text(c, "今天想追哪部番？").FontWeight(760).FontSize(title)
			label(c, "选好字幕组和清晰度，更新后自动下载到 NAS。").FontSize(14).TextColor(p.ink).LineHeight(1.5)
			ui.Row(c).MarginTop(8).Gap(8).Children(func() {
				button(c, "添加第一个订阅", plus, true).PaddingX(10).Height(38).Disabled(a.busy != "" || a.api == nil).OnClick(func() { a.navigate(create) })
				button(c, "按番名搜索", nil, false).Height(38).PaddingX(10).Disabled(a.busy != "").OnClick(func() { a.openTab(discover) })
			})
		})
	})
}
func (a *App) today(c *ui.Context, l layout) {
	list := a.airing(todayIndex())
	p := colors(c)
	ui.Row(c).Gap(7).Children(func() {
		heading(c, "今日放送", calendarIcon)
		if len(list) > 0 {
			badge(c, fmt.Sprint(len(list)), p.accent, p.tint)
		}
		ui.Spacer(c)
		textAction(c, "完整日历", func() { a.openTab(calendar) })
	})
	a.calendarStatus(c)
	if len(list) == 0 {
		if !a.weekLoading && a.weekError == "" {
			label(c, "今天暂无新番排期，试试蜜柑搜索。")
		}
		return
	}
	count, h := gridSize(l.width)
	ui.Grid(c).Columns(count).Gap(14).Children(func() {
		for _, show := range list[:min(len(list), 2*count)] {
			a.catalogTile(c.Key(show.ID), show, h, false)
		}
	})
}
func (a *App) shelf(c *ui.Context, l layout, bySub map[int64][]model.Task) {
	p := colors(c)
	subs := a.state.Subscriptions
	cols, h := gridSize(l.width)
	pages := (len(subs) + cols - 1) / cols
	a.shelfPage = min(a.shelfPage, pages-1)
	ui.Row(c).Gap(6).Children(func() {
		heading(c, "在追番剧", libraryIcon)
		badge(c, fmt.Sprint(len(subs)), p.accent, p.tint)
		ui.Spacer(c)
		if pages > 1 {
			symbol(c, "上一组", prevIcon).Size(29, 29).Background(p.surface).Disabled(a.shelfPage == 0).OnClick(func() { a.shelfPage-- })
			symbol(c, "下一组", forwardIcon).Size(29, 29).Background(p.surface).Disabled(a.shelfPage >= pages-1).OnClick(func() { a.shelfPage++ })
		}
		textAction(c, "全部订阅", func() { a.collection.filter, a.collection.query = 0, ""; a.navigate(subscriptions) })
	})
	// A small collection has room for episode information beside the art.
	if len(subs) <= 2 && l.width >= float32(len(subs))*435 {
		ui.Grid(c).Columns(len(subs)).Gap(14).Children(func() {
			for _, s := range subs {
				b := ui.ButtonBase(c.Key(s.ID)).Label("查看订阅："+s.Name).Cursor(ui.CursorPointer).Padding(14).Gap(16).Radius(16).Background(p.surface).Border(1, p.line)
				if b.Hovered() {
					b.BorderColor(p.accent)
				}
				b.OnClick(func() { a.detailID = s.ID }).Children(func() {
					a.poster(c, s.Rule.Cover, s.Name, 100, 142)
					ui.Column(c).Grow(1).Gap(10).Children(func() {
						ui.Row(c).Gap(6).Children(func() {
							ui.Text(c, s.Name).Grow(1).FontSize(16).FontWeight(650).SingleLine().Tooltip(s.Name)
							statusBadge(c, s)
						})
						seriesProgress(c, s.Rule, bySub[s.ID])
						label(c, hostName(s)+"   ·   "+checkedAt(s.LastCheck)).SingleLine().FontSize(12)
					})
					ui.Icon(c, forwardIcon).FontSize(18).TextColor(p.muted)
				})
			}
		})
		return
	}
	start := a.shelfPage * cols
	ui.Grid(c).Columns(cols).Gap(14).Children(func() {
		for _, s := range subs[start:min(start+cols, len(subs))] {
			a.subTile(c.Key(s.ID), s, bySub[s.ID], h)
		}
		if len(subs)-start < cols {
			ui.ButtonBase(c).Label("继续添加").Column().Height(h).Gap(10).Background(p.surface).Border(1, p.line).Radius(13).Cursor(ui.CursorPointer).OnClick(func() { a.openTab(discover) }).Children(func() { ui.Icon(c, plus).TextColor(p.accent).FontSize(24); label(c, "继续添加") })
		}
	})
}
func (a *App) attention(c *ui.Context, bySub map[int64][]model.Task, split bool) {
	p := colors(c)
	panel := ui.Column(c).Gap(10)
	if split {
		panel.Grow(1)
	}
	panel.Children(func() {
		ui.Row(c).Height(32).Gap(7).Children(func() { heading(c, "需要关注", alertIcon) })
		card(c).Padding(15).Gap(10).MinHeight(135).Children(func() {
			n := 0
			for _, s := range a.state.Subscriptions {
				if !s.Enabled {
					continue
				}
				msg, fg := s.LastError, p.red
				if msg == "" {
					msg, fg = summarize(s.Rule, bySub[s.ID]).gaps, p.amber
				}
				if msg == "" {
					continue
				}
				if n > 0 {
					ui.Divider(c)
				}
				n++
				ui.ButtonBase(c.Key(s.ID)).Label("处理：" + s.Name).Cursor(ui.CursorPointer).Gap(8).OnClick(func() { a.detailID = s.ID }).Children(func() {
					a.poster(c, s.Rule.Cover, s.Name, 34, 47)
					ui.Column(c).Grow(1).Gap(4).Children(func() {
						ui.Text(c, s.Name).SingleLine().FontSize(14).FontWeight(620)
						label(c, msg).TextColor(fg).SingleLine().FontSize(12).Tooltip(msg)
					})
					ui.Icon(c, forwardIcon).TextColor(p.muted).FontSize(16)
				})
				if n == 5 {
					break
				}
			}
			if n == 0 {
				ui.Column(c).Center().Gap(8).Grow(1).Children(func() { ui.Icon(c, check).TextColor(p.green).FontSize(25); label(c, "暂无同步异常或缺集") })
			}
		})
	})
}
