package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func field(c *ui.Context, title, hint string, value *string, locked bool) ui.Element {
	ui.Text(c, title).FontSize(13).FontWeight(600).MarginTop(4)
	return ui.TextInput(c.Key(title), value).Placeholder(hint).Label(title).Height(40).PaddingX(11).FontSize(14).ReadOnly(locked)
}

func (a *App) editor(c *ui.Context, wide bool) {
	locked := a.busy != ""
	group := ui.Column(c.Key("editor")).Gap(16)
	if wide {
		group.Row().AlignItems(ui.Start)
	}
	group.Children(func() {
		form := card(c).Gap(9).Padding(18)
		if wide {
			form.Grow(1.2)
		}
		form.Children(func() {
			sub := &a.draft
			old := *sub
			oldOptions := a.options
			field(c, "订阅名称", "例如：周五更新", &sub.Name, locked)
			field(c, "RSS 地址", "粘贴蜜柑或 ACG.RIP 订阅链接", &sub.URL, locked)
			a.ruleEditor(c, locked)
			field(c, "包含正则（可选）", "例如：1080p|2160p", &sub.Include, locked)
			field(c, "排除正则（可选）", "例如：合集|繁体", &sub.Exclude, locked)
			label(c, "按标题匹配 Go 正则，忽略大小写。留空不限制。").LineHeight(1.5)
			if old != *sub || oldOptions != a.options || a.previewed && (a.previewDraft != *sub || a.previewOptions != a.options) {
				a.clearPreview()
				a.notice = ""
			}
			ui.Divider(c).MarginY(5)
			ui.Checkbox(c, &a.backfill, "补下已有匹配项").Disabled(locked || len(a.selected) > 0)
			if len(a.selected) > 0 {
				label(c, "仅补预览中手动选中的发布，其他条目只追新。").TextColor(blue).LineHeight(1.5)
			} else if a.backfill {
				label(c, "将下载当前源中所有匹配项，可能占用大量空间。建议先预览。").TextColor(amber).LineHeight(1.5)
			} else {
				label(c, "默认只追新：保存时仅记录已有条目，不下载旧集。").LineHeight(1.5)
			}
			ui.Row(c).Gap(10).MarginTop(10).Children(func() {
				button(c, "预览匹配", nil, false).Grow(1).Height(40).Disabled(locked).OnClick(func() { a.submit(true) })
				a.saveButton(c, locked)
			})
		})
		results := card(c).Padding(18).Gap(12)
		if wide {
			results.Grow(1)
		}
		results.Children(func() {
			heading := ui.Row(c).Gap(8)
			if a.showPreview {
				heading.ScrollIntoView()
				a.showPreview = false
			}
			heading.Children(func() {
				ui.Icon(c, feed).FontSize(18).TextColor(blue)
				ui.Text(c, "匹配预览").FontSize(16).FontWeight(650)
				ui.Spacer(c)
				if a.previewed {
					badge(c, fmt.Sprintf("%d 条", len(a.preview)), blue, ice)
				}
			})
			if !a.previewed {
				if a.draft.Rule.Cover != "" {
					ui.Row(c).Gap(12).Children(func() {
						a.poster(c, a.draft.Rule.Cover, 72, 102)
						ui.Text(c, a.draft.Name).Grow(1).MaxLines(4).FontWeight(600)
					})
				}
				label(c, "预览只读取 RSS，不创建订阅或下载任务。").LineHeight(1.6)
				label(c, "想补某一集？预览后点「选这条」，保存时只补选中的发布。").LineHeight(1.6)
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
				ui.Row(c).Gap(6).Children(func() {
					button(c, "清空选择", nil, false).PaddingX(6).Disabled(locked).OnClick(func() { clear(a.selected) })
					a.saveButton(c, locked)
				})
			} else {
				label(c, "选中发布后保存即可补番；同一集重新选择会替换旧选择。").LineHeight(1.5)
			}
			for _, item := range chunk(visible, &a.previewPage) {
				a.releaseRow(c.Key(item.Key), item, locked)
			}
			pager(c, &a.previewPage, len(visible))
		})
	})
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
