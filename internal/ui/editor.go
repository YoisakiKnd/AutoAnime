package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func field(c *ui.Context, title, hint string, value *string, locked bool) ui.Element {
	ui.Text(c, title).FontSize(13).FontWeight(600).MarginTop(4)
	return ui.TextInput(c.Key(title), value).Placeholder(hint).Label(title).Height(40).PaddingX(11).FontSize(14).ReadOnly(locked)
}

// The form and the release list scroll independently. On narrow screens
// these become two tabs sharing one always-visible opt-in and save bar.
func (a *App) editor(c *ui.Context, l layout) {
	locked := a.busy != ""
	split := l.width >= 850
	p := colors(c)
	pad := l.pad
	if pad > 18 {
		pad = 18
	}
	ui.Column(c).Grow(1).Padding(pad).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(1240).Gap(12).Grow(1).Children(func() {
			if !l.mobile {
				a.header(c, l)
			}
			if !split {
				selected := 0
				if a.showPreview {
					selected = 1
				}
				segments(c, []string{"订阅设置", "选集预览"}, selected, true, func(i int) { a.showPreview = i == 1 })
			}
			ui.Row(c).Grow(1).Gap(15).AlignItems(ui.Stretch).Children(func() {
				if split || !a.showPreview {
					card(c.Key("options")).Grow(1).Clip().Children(func() {
						ui.Scroll(c.Key("form-scroll")).Grow(1).Children(func() { ui.Column(c).FillWidth().Padding(16).Gap(8).Children(func() { a.sourceForm(c, locked) }) })
					})
				}
				if split || a.showPreview {
					card(c.Key("matches")).Grow(1.07).Clip().Children(func() {
						ui.Scroll(c.Key([3]int{a.episodePage, a.episodeFilter, a.previewPage})).Grow(1).Children(func() { ui.Column(c).FillWidth().Padding(16).Gap(11).Children(func() { a.previewPanel(c, locked) }) })
					})
				}
			})
			tray := card(c).Padding(12).Gap(10)
			if l.width >= 670 {
				tray.Row().AlignItems(ui.Center)
			}
			tray.Children(func() {
				note := ui.Column(c).Gap(4)
				if l.width >= 670 {
					note.Grow(1)
				}
				note.Children(func() {
					if len(a.selected) > 0 {
						ui.Row(c).Gap(7).Children(func() {
							badge(c, fmt.Sprintf("已选 %d 条", len(a.selected)), p.accent, p.tint)
							ui.Spacer(c)
							button(c, "清空选择", nil, false).Height(28).Disabled(locked).OnClick(func() { clear(a.selected) })
						})
					} else {
						ui.Row(c).Gap(9).Children(func() {
							ui.Checkbox(c, &a.backfill, "补下已有匹配项").Disabled(locked)
							if !a.backfill {
								badge(c, "只追新", p.green, p.mint)
							}
						})
						if a.backfill {
							label(c, "将补下当前源所有匹配项，可能占用大量空间。").TextColor(p.amber).LineHeight(1.4)
						}
					}
				})
				actions := ui.Row(c).Gap(8)
				if l.width >= 670 {
					actions.Width(300)
				}
				actions.Children(func() {
					if len(a.selected) > 0 && !split {
						title := "返回选集"
						if a.showPreview {
							title = "修改设置"
						}
						button(c, title, nil, false).PaddingX(8).Height(40).Grow(1).Disabled(locked).OnClick(func() { a.showPreview = !a.showPreview })
					} else {
						button(c, "预览匹配", nil, false).PaddingX(8).Height(40).Grow(1).Disabled(locked || len(a.selected) > 0).OnClick(func() { a.submit(true) })
					}
					a.saveButton(c, locked)
				})
			})
		})
	})
}

func (a *App) sourceForm(c *ui.Context, locked bool) {
	p := colors(c)
	sub := &a.draft
	old, options := *sub, a.options
	ui.Row(c).Gap(8).Children(func() {
		heading(c, "订阅来源", feed)
		ui.Spacer(c)
		if sub.Rule.Cover != "" {
			badge(c, "蜜柑计划", p.accent, p.tint)
		}
	})
	field(c, "订阅名称", "例如：星海 第二季", &sub.Name, locked)
	field(c, "RSS 地址", "粘贴蜜柑或 ACG.RIP 订阅链接", &sub.URL, locked)
	title := "展开正则筛选"
	if a.advanced {
		title = "收起正则筛选"
	}
	textAction(c, title, func() { a.advanced = !a.advanced }).Disabled(locked).Justify(ui.Start)
	if a.advanced {
		field(c, "包含正则（可选）", "例如：1080p|2160p", &sub.Include, locked)
		field(c, "排除正则（可选）", "例如：合集|繁体", &sub.Exclude, locked)
		label(c, "按标题匹配 Go 正则，忽略大小写。留空不限制。").LineHeight(1.5)
	} else if sub.Include != "" || sub.Exclude != "" {
		label(c, "已有正则筛选生效").TextColor(p.amber)
	}
	ui.Divider(c).MarginY(5)
	ui.Row(c).Gap(8).Children(func() { heading(c, "版本与追踪", tune) })
	a.ruleEditor(c, locked)

	if old != *sub || options != a.options || a.previewed && (a.previewDraft != *sub || a.previewOptions != a.options) {
		a.clearPreview()
		a.notice = ""
	}
}

func (a *App) previewPanel(c *ui.Context, locked bool) {
	p := colors(c)
	ui.Row(c).Gap(8).Children(func() {
		heading(c, "匹配预览", filmIcon)
		ui.Spacer(c)
		if a.previewed {
			badge(c, fmt.Sprintf("%d 条", len(a.preview)), p.accent, p.tint)
		}
	})
	if !a.previewed {
		ui.Column(c).Gap(15).PaddingY(21).Center().Children(func() {
			if a.draft.Rule.Cover != "" {
				a.poster(c, a.draft.Rule.Cover, a.draft.Name, 112, 157)
			} else {
				ui.Image(c, television).Size(155, 93)
			}
			title := a.draft.Name
			if title == "" {
				title = "先预览，再决定追哪一版"
			}
			ui.Text(c, title).FontSize(17).FontWeight(650).MaxLines(3).TextAlign(ui.Center)
			label(c, "点击「预览匹配」读取 RSS。预览不会创建任务，选中的集数会在保存后加入下载。").MaxWidth(320).LineHeight(1.65).TextAlign(ui.Center)
		})
		return
	}
	if len(a.preview) == 0 {
		label(c, "没有匹配条目，试试放宽筛选条件。")
		if a.options.smart {
			label(c, "合集、剧场版或集号不明确的发布，请关闭单番追踪后再预览。").LineHeight(1.5)
		}
		return
	}
	visible := a.episodePicker(c, locked)
	if len(a.selected) > 0 {
		label(c, "只补选中的发布，其他条目仍然只追新。").TextColor(p.accent)
	} else {
		label(c, "点「选这条」补番，同集重新选择会替换旧选择。").LineHeight(1.5)
	}
	for _, item := range chunk(visible, &a.previewPage) {
		a.releaseRow(c.Key(item.Key), item, locked)
	}
	pager(c, &a.previewPage, len(visible))
}

func (a *App) settings(c *ui.Context) {
	locked := a.busy != ""
	card(c.Key("settings")).MaxWidth(570).Padding(20).Gap(10).Children(func() {
		field(c, "NAS 服务地址", "http://192.168.1.10:7890", &a.serverInput, locked)
		field(c, "admin 密码", "仅本机免密服务可留空", &a.password, locked).Password().OnSubmit(a.connect)
		label(c, "密码仅在本次运行中使用。HTTP 不加密，请在可信网络内连接，或使用 HTTPS。").LineHeight(1.6)
		button(c, "测试并连接", serverIcon, true).Disabled(locked).MarginTop(10).OnClick(a.connect)
	})
}
