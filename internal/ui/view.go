package ui

import (
	"fmt"
	"time"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

const (
	mobileWidth = 740
	railWidth   = 96
	maxContent  = 1440
)

type layout struct {
	mobile     bool
	pad, width float32
}

func viewport(c *ui.Context) layout {
	w, _ := c.Size()
	mobile := w < mobileWidth
	pad := float32(26)
	if !mobile {
		w -= railWidth
		if w < 850 {
			pad = 18
		}
	} else {
		pad = 14
	}
	return layout{mobile, pad, min(w-2*pad, maxContent)}
}

func (a *App) View(c *ui.Context) {
	if a.dark {
		c.SetTheme(night.theme)
	} else {
		c.SetTheme(light.theme)
	}
	a.tick(c)
	l := viewport(c)
	p := colors(c)
	ui.Column(c).Fill().Background(p.canvas).Children(func() {
		a.topbar(c, l)
		ui.Row(c).AlignItems(ui.Stretch).Grow(1).Children(func() {
			if !l.mobile {
				a.navigation(c, false)
			}
			ui.Column(c).Grow(1).Children(func() {
				if a.detailID == 0 {
					a.notifications(c)
				}
				if a.page == create {
					a.editor(c, l)
					return
				}
				// A new result set or calendar day must start at the top, not at the
				// previous page's scroll offset.
				key := [4]int64{int64(a.page), int64(a.index), int64(a.day), a.mikan.show.ID}
				ui.Scroll(c.Key(key)).Grow(1).Padding(l.pad).AlignItems(ui.Center).Children(func() {
					ui.Column(c).FillWidth().MaxWidth(maxContent).Gap(17).Children(func() {
						a.header(c, l)
						switch a.page {
						case calendar:
							a.calendarPage(c)
						case discover:
							a.mikanPage(c, l.mobile)
						case connection:
							a.settings(c)
						default:
							if a.lastUpdate.IsZero() {
								a.waiting(c)
								return
							}
							switch a.page {
							case downloads:
								a.downloads(c, l.width < 600)
							case subscriptions:
								a.subscriptions(c)
							case home:
								a.dashboard(c, l)
							}
						}
					})
				})
			})
		})
		if l.mobile && a.page != create && a.page != connection {
			a.navigation(c, true)
		}
	})
	if a.detailID != 0 {
		a.details(c)
	}
	if a.confirmBatch {
		if ui.AlertDialogWith(c, &a.confirmBatch, "确认补番？", a.batchMessage(), ui.AlertButton{Label: "取消"}, ui.AlertButton{Label: "确认补番", Destructive: true}) == 1 {
			a.submit(false)
		} else if !a.confirmBatch {
			a.backfill = false
		}
	}
	if ui.AlertDialogWith(c, &a.confirm, "删除订阅？", "将停止追踪「"+a.removing.Name+"」，已有下载和文件会保留。", ui.AlertButton{Label: "取消"}, ui.AlertButton{Label: "确认删除", Destructive: true}) == 1 {
		a.detailID = 0
		a.subscription(a.removing.ID, "delete")
	}
}

func (a *App) status(c *ui.Context) (string, ui.Color) {
	p := colors(c)
	if a.offline != "" {
		return "连接中断", p.red
	}
	if a.lastUpdate.IsZero() {
		return "连接中", p.muted
	}
	return "服务在线", p.green
}

func (a *App) locked() bool {
	return a.busy != "" && (a.page == create || a.page == connection || a.page == discover || a.page == calendar)
}
func (a *App) topbar(c *ui.Context, l layout) {
	p := colors(c)
	w, _ := c.Size()
	locked := a.busy != ""
	row := ui.Row(c).Background(p.surface).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Height(68).PaddingX(23).Gap(12).Shrink(0)
	if l.mobile {
		row.Height(56).PaddingX(13).Gap(5)
	}
	row.Children(func() {
		if l.mobile && (a.page == create || a.page == connection) {
			symbol(c, "返回", backIcon).Disabled(locked).OnClick(func() { a.navigate(a.previous) })
			ui.Text(c, a.title()).FontSize(18).FontWeight(700).SingleLine().Grow(1)
			if a.page == create && a.draft.ID == 0 {
				button(c, "按番名搜索", searchIcon, false).PaddingX(9).Disabled(locked || a.api == nil).OnClick(func() { a.navigate(discover) })
			}
			return
		}
		mark := float32(36)
		if l.mobile {
			mark = 31
		}
		ui.Row(c).Gap(9).Children(func() {
			ui.Box(c).Size(mark, mark).Radius(11).Gradient(ui.Hex("#A977F9"), ui.Hex("#6042DB"), 145).Center().Children(func() { ui.Image(c, logo).Size(mark-2, mark-2) })
			ui.Row(c).FontSize(20).FontWeight(780).LetterSpacing(-.6).Children(func() { ui.Text(c, "Auto"); ui.Text(c, "Anime").TextColor(p.accent) })
		})
		if !l.mobile && a.page != create && a.page != connection {
			ui.Box(c).Width(1).Height(22).Background(p.line).MarginX(5)
			ui.Column(c).Width(min(390, w*.33)).Children(func() { a.searchBar(c) })
		}
		ui.Spacer(c)
		if w >= 920 || l.mobile && w >= 510 {
			s, col := a.status(c)
			dot(c, col)
			label(c, s).FontSize(12).MarginRight(4)
		}
		if l.mobile {
			symbol(c, "系统设置", tune).Disabled(locked).OnClick(func() { a.navigate(connection) })
		}
		if !l.mobile || w >= 370 || a.web {
			name, icon := "深色模式", moonIcon
			if a.dark {
				name, icon = "浅色模式", sunIcon
			}
			symbol(c, name, icon).OnClick(func() { a.dark = !a.dark; rememberDark(a.dark) })
		}
		if a.page == create {
			if a.draft.ID == 0 {
				button(c, "按番名搜索", searchIcon, false).Disabled(locked || a.api == nil).OnClick(func() { a.navigate(discover) })
			}
		} else if a.page != connection {
			add := func() { a.navigate(create) }
			if l.mobile && w < 385 {
				symbol(c, "新建订阅", plus).Background(p.solid).TextColor(white).Disabled(locked || a.api == nil).OnClick(add)
			} else {
				button(c, "新建订阅", plus, true).Height(37).PaddingX(12).Disabled(locked || a.api == nil).OnClick(add)
			}
		}
	})
}

var routes = []struct {
	to           page
	title, short string
	icon         *ui.SVG
}{
	{home, "追番首页", "首页", homeIcon}, {subscriptions, "我的订阅", "订阅", libraryIcon}, {calendar, "新番日历", "日历", calendarIcon}, {downloads, "下载任务", "下载", down}, {discover, "蜜柑搜索", "搜索", searchIcon},
}

func (a *App) openTab(to page) {
	if to == calendar || to == discover {
		a.mikan.show = model.MikanOption{}
	}
	a.navigate(to)
	if to == calendar && a.week == nil {
		a.loadCalendar()
	}
	if to == home {
		a.offerCalendar()
	}
}
func (a *App) navigation(c *ui.Context, mobile bool) {
	p := colors(c)
	_, h := c.Size()
	bar := ui.Column(c).Background(p.surface).BorderColor(p.line).Shrink(0)
	if mobile {
		bar.Row().Height(62).BorderWidth(1, 0, 0, 0).Padding(5, 6)
	} else {
		bar.Width(railWidth).Padding(18, 11).Gap(6).BorderWidth(0, 1, 0, 0)
	}
	bar.Children(func() {
		for _, item := range routes {
			current := a.page == item.to
			title := item.title
			b := ui.ButtonBase(c.Key(item.to)).Label(title).Column().Gap(6).Height(65).Radius(14).TextColor(p.muted).Cursor(ui.CursorPointer).Disabled(a.locked())
			if mobile {
				title = item.short
				b.Grow(1).Height(51).Gap(3)
			} else if h < 550 {
				b.Height(51).Gap(3)
			}
			if current {
				b.TextColor(p.accent)
				if !mobile {
					b.Background(p.tint)
				}
			} else if b.Hovered() {
				b.Background(p.well).TextColor(p.ink)
			}
			b.OnClick(func() { a.openTab(item.to) }).Children(func() {
				ui.Icon(c, item.icon).FontSize(21)
				ui.Text(c, title).FontSize(12).FontWeight(600).SingleLine()
			})
		}
		if mobile {
			return
		}
		ui.Spacer(c)
		b := ui.ButtonBase(c).Label("系统设置").Height(52).Radius(12).Column().Gap(4).TextColor(p.muted).Cursor(ui.CursorPointer).Disabled(a.busy != "").OnClick(func() {
			if a.page != connection {
				a.navigate(connection)
			}
		})
		if a.page == connection || b.Hovered() {
			b.Background(p.tint).TextColor(p.accent)
		}
		b.Children(func() { ui.Icon(c, tune).FontSize(21); ui.Text(c, "设置").FontSize(12).FontWeight(600) })
		if h >= 550 {
			s, col := a.status(c)
			ui.Row(c).Center().Gap(5).Tooltip(s).Children(func() { dot(c, col); label(c, "NAS").FontSize(12).FontWeight(600) })
		}
	})
}
func (a *App) title() string {
	if a.page == create {
		if a.draft.ID != 0 {
			return "选集与编辑"
		}
		return "新建订阅"
	}
	if a.page == connection {
		return "系统设置"
	}
	for _, item := range routes {
		if item.to == a.page {
			return item.title
		}
	}
	return "AutoAnime"
}
func (a *App) header(c *ui.Context, l layout) {
	if l.mobile && (a.page == create || a.page == connection) {
		return
	}
	p := colors(c)
	ui.Row(c).Gap(9).Children(func() {
		if a.page == create || a.page == connection {
			symbol(c, "返回", backIcon).Disabled(a.busy != "").OnClick(func() { a.navigate(a.previous) })
		}
		size := float32(24)
		if l.mobile {
			size = 21
		}
		ui.Text(c, a.title()).FontSize(size).FontWeight(740).SingleLine()
		switch a.page {
		case subscriptions:
			badge(c, fmt.Sprint(len(a.state.Subscriptions)), p.accent, p.tint)
		case downloads:
			badge(c, fmt.Sprint(len(a.state.Tasks)), p.accent, p.tint)
		case home:
			today := time.Now()
			label(c, fmt.Sprintf("%d月%d日 · %s", today.Month(), today.Day(), days[today.Weekday()])).FontSize(12).MarginLeft(3)
		}
		ui.Spacer(c)
		switch a.page {
		case home, downloads, subscriptions:
			if !l.mobile && !a.lastUpdate.IsZero() {
				label(c, "更新于 "+a.lastUpdate.Format("15:04:05")).FontSize(12)
			}
			symbol(c, "刷新状态", refreshIcon).Background(p.surface).Border(1, p.line).Disabled(a.polling || a.api == nil).OnClick(a.refresh)
		case calendar:
			symbol(c, "刷新日历", refreshIcon).Background(p.surface).Border(1, p.line).Disabled(a.weekLoading || a.api == nil || a.busy != "").OnClick(a.loadCalendar)
		case discover:
			if !l.mobile {
				label(c, "来源  ·  蜜柑计划").FontSize(12)
			}
		}
	})
}
func (a *App) notifications(c *ui.Context) {
	if a.offline != "" && a.page != connection {
		msg := a.offline
		if !a.lastUpdate.IsZero() {
			msg += "，显示上次获取的状态"
		}
		a.banner(c, msg, true, false)
	}
	if a.busy != "" {
		a.banner(c, a.busy+"…", false, false)
	} else if a.notice != "" {
		a.banner(c, a.notice, a.failed, true)
	}
}
func (a *App) banner(c *ui.Context, msg string, failed, dismiss bool) {
	p := colors(c)
	fg, bg := p.accent, p.tint
	if failed {
		fg, bg = p.red, p.blush
	}
	ui.Row(c).Background(bg).Padding(6, 16).Gap(9).Children(func() {
		if !failed && !dismiss {
			ui.Spinner(c)
		}
		ui.Text(c, msg).TextColor(fg).Grow(1).FontSize(13).MaxLines(3).Tooltip(msg)
		if dismiss {
			symbol(c, "关闭提示", closeIcon).OnClick(func() { a.notice = "" })
		}
	})
}
func (a *App) waiting(c *ui.Context) {
	card(c).Padding(36).Gap(12).Center().Children(func() {
		if a.offline == "" {
			ui.Spinner(c)
			label(c, "正在读取 NAS 状态…")
			return
		}
		ui.Icon(c, serverIcon).FontSize(32).TextColor(colors(c).muted)
		ui.Text(c, "暂时无法获取状态").FontSize(18).Bold()
		if a.web {
			label(c, "将自动重连，认证失败时请重新载入页面").TextAlign(ui.Center)
		} else {
			button(c, "设置 NAS 地址", tune, true).OnClick(func() { a.navigate(connection) })
		}
	})
}
func (a *App) empty(c *ui.Context, title, description string, add bool) {
	card(c).Center().Gap(10).Padding(26, 18).Children(func() {
		ui.Image(c, television).Size(145, 87)
		ui.Text(c, title).FontSize(17).FontWeight(650)
		label(c, description).LineHeight(1.6).TextAlign(ui.Center)
		if add {
			button(c, "添加第一个订阅", plus, true).MarginTop(8).Disabled(a.busy != "" || a.api == nil).OnClick(func() { a.navigate(create) })
		}
	})
}
