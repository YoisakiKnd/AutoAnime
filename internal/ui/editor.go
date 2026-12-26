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
			field(c, "订阅名称", "例如：周五更新", &sub.Name, locked)
			field(c, "RSS 地址", "粘贴蜜柑或 ACG.RIP 订阅链接", &sub.URL, locked)
			field(c, "包含正则（可选）", "例如：1080p|2160p", &sub.Include, locked)
			field(c, "排除正则（可选）", "例如：合集|繁体", &sub.Exclude, locked)
			label(c, "按标题匹配 Go 正则，忽略大小写。留空不限制。").LineHeight(1.5)
			if old != *sub {
				a.previewed, a.preview = false, nil
				a.notice = ""
			}
			ui.Divider(c).MarginY(5)
			ui.Checkbox(c, &a.backfill, "补下已有匹配项").Disabled(locked)
			if a.backfill {
				label(c, "将下载当前源中所有匹配项，可能占用大量空间。建议先预览。").TextColor(amber).LineHeight(1.5)
			} else {
				label(c, "默认只追新：首次仅记录已有条目，不下载旧集。").LineHeight(1.5)
			}
			ui.Row(c).Gap(10).MarginTop(10).Children(func() {
				button(c, "预览匹配", nil, false).Grow(1).Height(40).Disabled(locked).OnClick(func() { a.submit(true) })
				button(c, "创建订阅", nil, true).Grow(1).Height(40).Disabled(locked).OnClick(func() { a.submit(false) })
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
				label(c, "预览只读取 RSS，不创建订阅或下载任务。").LineHeight(1.6)
				return
			}
			if len(a.preview) == 0 {
				label(c, "没有匹配条目，试试放宽筛选条件。")
				return
			}
			for _, item := range chunk(a.preview, &a.previewPage) {
				ui.Divider(c)
				ui.Text(c, item.Title).FontSize(13).LineHeight(1.5).MaxLines(3).Tooltip(item.Title)
			}
			pager(c, &a.previewPage, len(a.preview))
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
