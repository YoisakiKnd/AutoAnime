package ui

import (
	"strconv"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

var (
	ink    = ui.Hex("#202941")
	muted  = ui.Hex("#67748D")
	faint  = ui.Hex("#E3E8F2")
	paper  = ui.Hex("#FFFFFF")
	canvas = ui.Hex("#F5F7FC")
	blue   = ui.Hex("#4C5ADD")
	ice    = ui.Hex("#EBEEFF")
	green  = ui.Hex("#087D67")
	mint   = ui.Hex("#E1F7F0")
	red    = ui.Hex("#C33B52")
	blush  = ui.Hex("#FFEEF0")
	amber  = ui.Hex("#A65D0A")
	cream  = ui.Hex("#FFF5DF")
	light  = func() *ui.Theme {
		t := ui.LightTheme().WithAccent(blue)
		t.Background, t.Surface, t.Border, t.Text, t.TextMuted = canvas, paper, faint, ink, muted
		t.Radius, t.FontSize, t.Danger, t.InactiveAccent = 8, 14, red, blue
		return t
	}()
)

func card(c *ui.Context) ui.Element {
	return ui.Column(c).Background(paper).Border(1, faint).Radius(16).Shadow(0, 2, 5, 0, ui.RGBA(43, 53, 114, 0.035))
}

func label(c *ui.Context, text string) ui.Element {
	return ui.Text(c, text).FontSize(13).TextColor(muted)
}

func badge(c *ui.Context, text string, fg, bg ui.Color) {
	ui.Text(c, text).SingleLine().FontSize(12).FontWeight(600).TextColor(fg).Background(bg).Radius(7).Padding(4, 8).Shrink(0)
}

func button(c *ui.Context, title string, icon *ui.SVG, primary bool) ui.Element {
	b := ui.ButtonBase(c).Label(title).Radius(9).Gap(6).PaddingX(13).Height(36).FontWeight(600).FontSize(13).Cursor(ui.CursorPointer)
	if primary {
		b.Background(blue).TextColor(paper)
		if b.Hovered() {
			b.Background(ui.Hex("#3E49C8"))
		}
		if b.Pressed() {
			b.Background(ui.Hex("#343EA8"))
		}
	} else {
		b.Background(paper).Border(1, faint)
		if b.Hovered() {
			b.Background(canvas)
		}
		if b.Pressed() {
			b.Background(ice)
		}
	}
	return b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(17)
		}
		ui.Text(c, title).SingleLine()
	})
}

func symbol(c *ui.Context, title string, icon *ui.SVG) ui.Element {
	b := ui.ButtonBase(c).Label(title).Tooltip(title).Size(34, 34).Radius(9).Cursor(ui.CursorPointer).TextColor(muted)
	if b.Hovered() {
		b.Background(ice).TextColor(blue)
	}
	return b.Children(func() { ui.Icon(c, icon).FontSize(18) })
}

func (a *App) View(c *ui.Context) {
	c.SetTheme(light)
	a.tick(c)
	w, _ := c.Size()
	compact := w < 760
	pad := float32(32)
	if w < 900 {
		pad = 20
	}
	if w < 560 {
		pad = 14
	}
	root := ui.Row(c).AlignItems(ui.Stretch)
	if compact {
		root.Column()
	}
	root.Fill().Children(func() {
		a.navigation(c, compact)
		ui.Scroll(c.Key([2]int{int(a.page), a.index})).Grow(1).Padding(pad).AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(1152).Gap(18).Children(func() {
				a.header(c, w < 560)
				if a.offline != "" && a.page != connection {
					message := a.offline
					if !a.lastUpdate.IsZero() {
						message += "，显示上次获取的状态"
					}
					a.banner(c, message, true, false)
				}
				if a.busy != "" {
					a.banner(c, a.busy+"…", false, false)
				} else if a.notice != "" {
					a.banner(c, a.notice, a.failed, true)
				}
				switch a.page {
				case calendar:
					a.calendarPage(c)
				case discover:
					a.mikanPage(c, w < 640)
				case create:
					a.editor(c, w >= 1020)
				case connection:
					a.settings(c)
				default:
					if a.lastUpdate.IsZero() {
						a.waiting(c)
						return
					}
					if a.page == downloads {
						a.downloads(c, w < 580)
					} else {
						a.subscriptions(c)
					}
				}
			})
		})
	})
	if ui.AlertDialogWith(c, &a.confirm, "删除订阅？", "将停止追踪「"+a.removing.Name+"」，已有下载和文件会保留。", ui.AlertButton{Label: "取消"}, ui.AlertButton{Label: "确认删除", Destructive: true}) == 1 {
		a.subscription(a.removing.ID, "delete")
	}
}

func (a *App) status() (string, ui.Color) {
	if a.offline != "" {
		return "连接中断", red
	}
	if a.lastUpdate.IsZero() {
		return "连接中", muted
	}
	return "服务在线", green
}

func (a *App) navigation(c *ui.Context, compact bool) {
	bar := ui.Column(c).Background(paper).BorderColor(faint)
	if compact {
		bar.Padding(10, 14).Gap(9).BorderWidth(0, 0, 1, 0)
	} else {
		bar.Width(204).Padding(26, 16).Gap(7).BorderWidth(0, 1, 0, 0)
	}
	locked := a.busy != "" && (a.page == create || a.page == connection || a.page == discover || a.page == calendar)
	w, _ := c.Size()
	status, color := a.status()
	bar.Children(func() {
		ui.Row(c).Gap(10).Children(func() {
			ui.Box(c).Size(36, 36).Radius(11).Gradient(ui.Hex("#7C88FF"), blue, 125).Center().Children(func() { ui.Image(c, logo).Size(33, 33) })
			ui.Text(c, "AutoAnime").FontSize(19).FontWeight(750).LetterSpacing(-0.6)
			if compact {
				ui.Spacer(c)
				ui.Box(c).Size(7, 7).Radius(4).Background(color)
				ui.Text(c, status).FontSize(12).TextColor(color)
				if !a.web {
					symbol(c, "连接设置", tune).Disabled(a.busy != "" || a.page == connection).OnClick(func() { a.navigate(connection) })
				}
			}
		})
		if !compact {
			label(c, "工作区").Padding(32, 12, 6, 12).FontSize(12).FontWeight(600)
		}
		nav := ui.Column(c).Gap(6)
		if compact {
			nav.Row()
		}
		nav.Children(func() {
			for _, item := range []struct {
				page  page
				title string
				icon  *ui.SVG
				count int
			}{
				{downloads, "下载任务", down, len(a.state.Tasks)},
				{subscriptions, "我的订阅", feed, len(a.state.Subscriptions)},
				{calendar, "新番日历", calendarIcon, -1},
				{discover, "蜜柑搜索", searchIcon, -1},
			} {
				b := ui.ButtonBase(c).Height(42).PaddingX(12).Gap(10).Radius(10).Label(item.title).TextColor(muted).Cursor(ui.CursorPointer)
				if compact {
					b.Grow(1).Height(36).PaddingX(2).Gap(4)
				} else {
					b.Justify(ui.Start)
				}
				if a.page == item.page {
					b.Background(ice).TextColor(blue)
				} else if b.Hovered() {
					b.Background(canvas)
				}
				b.Disabled(locked).OnClick(func() {
					if item.page == calendar || item.page == discover {
						a.mikan.show = model.MikanOption{}
					}
					a.navigate(item.page)
					if item.page == calendar && a.week == nil {
						a.loadCalendar()
					}
				}).Children(func() {
					if w >= 430 {
						ui.Icon(c, item.icon).FontSize(18)
					}
					ui.Text(c, item.title).FontSize(14).FontWeight(600)
					if !compact && item.count >= 0 && !a.lastUpdate.IsZero() {
						ui.Spacer(c)
						ui.Text(c, strconv.Itoa(item.count)).FontSize(13).FontWeight(600)
					}
				})
			}
		})
		if !compact {
			ui.Spacer(c)
			if !a.web {
				button(c, "连接设置", tune, false).Disabled(a.busy != "" || a.page == connection).OnClick(func() { a.navigate(connection) })
			}
			ui.Column(c).Background(canvas).Radius(12).Gap(8).Padding(14).Children(func() {
				ui.Row(c).Gap(8).Children(func() {
					ui.Icon(c, serverIcon).FontSize(17).TextColor(muted)
					ui.Text(c, status).FontSize(13).FontWeight(600)
					ui.Spacer(c)
					ui.Box(c).Size(8, 8).Radius(4).Background(color)
				})
				if !a.lastUpdate.IsZero() {
					label(c, "上次更新  "+a.lastUpdate.Format("15:04:05")).FontSize(12)
				}
			})
		}
	})
}

func (a *App) header(c *ui.Context, narrow bool) {
	title := []string{"追番工作台", "我的订阅", "新建订阅", "连接设置", "蜜柑搜索", "新番日历"}[a.page]
	if a.page == create && a.draft.ID != 0 {
		title = "选集与编辑"
	}
	ui.Row(c).Gap(10).Children(func() {
		if a.page == create || a.page == connection {
			symbol(c, "返回", backIcon).Disabled(a.busy != "").OnClick(func() { a.navigate(a.previous) })
		}
		size := float32(27)
		if narrow {
			size = 22
		}
		ui.Text(c, title).FontSize(size).FontWeight(700).Grow(1).SingleLine()
		if a.page == calendar {
			symbol(c, "刷新日历", refreshIcon).Disabled(a.busy != "" || a.api == nil).OnClick(a.loadCalendar)
		}
		if a.page == create && a.draft.ID == 0 {
			button(c, "按番名搜索", searchIcon, false).Disabled(a.busy != "" || a.api == nil).OnClick(func() { a.navigate(discover) })
		}
		if a.page == downloads || a.page == subscriptions {
			symbol(c, "刷新状态", refreshIcon).Disabled(a.polling || a.api == nil).OnClick(a.refresh)
			button(c, "新建订阅", plus, true).Height(39).Disabled(a.busy != "" || a.api == nil).OnClick(func() { a.navigate(create) })
		}
	})
}

func (a *App) banner(c *ui.Context, msg string, err, dismiss bool) {
	fg, bg := blue, ice
	if err {
		fg, bg = red, blush
	}
	ui.Row(c).Sticky().Top(0).Background(bg).Radius(10).Padding(8, 12).Gap(8).Children(func() {
		if !err && !dismiss {
			ui.Spinner(c)
		}
		ui.Text(c, msg).TextColor(fg).Grow(1).FontSize(13).LineHeight(1.5)
		if dismiss {
			symbol(c, "关闭提示", closeIcon).OnClick(func() { a.notice = "" })
		}
	})
}

func (a *App) waiting(c *ui.Context) {
	card(c).Padding(30).Gap(14).Center().MinHeight(230).Children(func() {
		if a.offline == "" {
			ui.Spinner(c)
			label(c, "正在读取 NAS 状态…")
			return
		}
		ui.Icon(c, serverIcon).FontSize(32).TextColor(muted)
		ui.Text(c, "暂时无法获取状态").FontSize(18).Bold()
		if a.web {
			label(c, "将自动重连，认证失败时请重新载入页面").TextAlign(ui.Center)
		} else {
			button(c, "设置 NAS 地址", tune, true).OnClick(func() { a.navigate(connection) })
		}
	})
}

func (a *App) empty(c *ui.Context, title, description string, add bool) {
	card(c).Center().Gap(10).Padding(20, 16, 34, 16).Children(func() {
		ui.Image(c, television).Size(206, 124).MarginBottom(4)
		ui.Text(c, title).FontSize(19).FontWeight(650)
		label(c, description).LineHeight(1.6).TextAlign(ui.Center)
		if add {
			button(c, "添加第一个订阅", plus, true).MarginTop(10).Disabled(a.busy != "").OnClick(func() { a.navigate(create) })
		}
	})
}
