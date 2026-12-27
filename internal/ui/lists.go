package ui

import (
	"fmt"
	"time"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

func bytesText(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", max(0, n))
	}
	value := float64(n)
	for _, unit := range []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"} {
		value /= 1024
		if value < 1024 {
			return fmt.Sprintf("%.1f %s", value, unit)
		}
	}
	return "—"
}

func progress(t model.Task) (float32, string) {
	if t.Status == "completed" {
		return 100, "100%"
	}
	if t.Size <= 0 {
		return 0, "—"
	}
	p := min(100, max(0, 100*float64(t.Downloaded)/float64(t.Size)))
	return float32(p), fmt.Sprintf("%.1f%%", p)
}

func checkedAt(value string) string {
	if value == "" {
		return "暂未检查"
	}
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t.Local().Format("01-02 15:04")
	}
	return value
}

func (a *App) downloads(c *ui.Context, narrow bool) {
	a.metrics(c, viewport(c))
	var visible []model.Task
	for _, t := range a.state.Tasks {
		if a.filter == 0 || a.filter == 1 && t.Status != "completed" || a.filter == 2 && t.Status == "completed" || a.filter == 3 && faulty(t) {
			visible = append(visible, t)
		}
	}
	ui.Row(c).Children(func() {
		if !narrow {
			heading(c, "传输列表", nil)
			ui.Spacer(c)
		}
		segments(c, []string{"全部", "未完成", "已完成", "异常"}, a.filter, narrow, func(i int) { a.filter, a.index = i, 0 })
	})
	if len(visible) == 0 {
		switch {
		case a.filter != 0:
			a.empty(c, "没有符合条件的任务", "切换到「全部」查看其他下载", false)
		case len(a.state.Subscriptions) == 0:
			a.empty(c, "还没有下载任务", "从新番日历或蜜柑搜索中选番，也可以手动粘贴 RSS。", true)
		default:
			a.empty(c, "等待新番更新", "有新发布时会自动开始下载。补旧集请到「我的订阅」选集。", false)
		}
		return
	}
	a.queue(c, chunk(visible, &a.index), narrow)
	pager(c, &a.index, len(visible))
}
func faulty(t model.Task) bool { return t.Status == "error" || t.LibraryError != "" }

func (a *App) queue(c *ui.Context, tasks []model.Task, narrow bool) {
	subs := make(map[int64]model.Subscription, len(a.state.Subscriptions))
	for _, s := range a.state.Subscriptions {
		subs[s.ID] = s
	}
	card(c).Padding(0, 16).Children(func() {
		for i, t := range tasks {
			if i != 0 {
				ui.Divider(c)
			}
			a.taskRow(c.Key(t.Hash), t, subs[t.SubscriptionID], narrow)
		}
	})
}

type taskStyle struct {
	status, action, title string
	fg, bg                ui.Color
}

func taskAppearance(p *palette, status string) taskStyle {
	switch status {
	case "downloading":
		return taskStyle{"下载中", "pause", "暂停", p.cyan, p.sky}
	case "queued":
		return taskStyle{"排队中", "pause", "暂停", p.muted, p.well}
	case "paused":
		return taskStyle{"已暂停", "resume", "继续", p.amber, p.cream}
	case "error":
		return taskStyle{"异常", "retry", "重试", p.red, p.blush}
	case "completed":
		return taskStyle{"已完成", "", "", p.green, p.mint}
	}
	return taskStyle{"未知", "", "", p.muted, p.well}
}
func (a *App) taskRow(c *ui.Context, t model.Task, sub model.Subscription, narrow bool) {
	p := colors(c)
	style := taskAppearance(p, t.Status)
	pct, percent := progress(t)
	size := "未知大小"
	if t.Size > 0 {
		size = bytesText(t.Size)
	}
	ui.Column(c).PaddingY(15).Gap(9).Children(func() {
		ui.Row(c).Gap(12).Children(func() {
			if !narrow {
				a.poster(c, sub.Rule.Cover, sub.Name, 46, 61)
			}
			ui.Column(c).Grow(1).Gap(8).Children(func() {
				ui.Row(c).Gap(7).Children(func() {
					if t.Episode > 0 {
						badge(c, fmt.Sprintf("S%02dE%02d", t.Season, t.Episode), p.accent, p.tint)
					}
					name := sub.Name
					if name == "" {
						name = t.Title
					}
					ui.Text(c, name).Grow(1).FontSize(15).FontWeight(630).SingleLine().Tooltip(name)
					badge(c, style.status, style.fg, style.bg)
				})
				if sub.Name != "" {
					label(c, t.Title).MaxLines(2).Tooltip(t.Title).FontSize(12)
				}
				track(c, pct, style.fg, p.line)
				ui.Row(c).Gap(8).Children(func() {
					ui.Text(c, percent).FontFeatures("tnum").TextColor(style.fg).FontWeight(650).FontSize(12)
					label(c, bytesText(t.Downloaded)+" / "+size).Grow(1).SingleLine().FontSize(12)
					if t.Status == "downloading" {
						label(c, bytesText(t.Speed)+"/s").TextColor(p.cyan).FontSize(12)
					}
					if narrow && style.action != "" {
						button(c, style.title, nil, false).Height(29).PaddingX(7).Disabled(a.busy != "").OnClick(func() { a.task(t.Hash, style.action) })
					}
				})
			})
			if !narrow && style.action != "" {
				button(c, style.title, nil, false).Disabled(a.busy != "").OnClick(func() { a.task(t.Hash, style.action) })
			}
		})
		if t.Error != "" {
			label(c, t.Error).TextColor(p.red).MaxLines(4).Tooltip(t.Error)
		}
		if t.LibraryPath != "" {
			label(c, "已入库  ·  "+t.LibraryPath).TextColor(p.green).MaxLines(3).Tooltip(t.LibraryPath)
		} else if t.LibraryError != "" {
			ui.Row(c).Gap(8).Children(func() {
				label(c, t.LibraryError).Grow(1).TextColor(p.red).LineHeight(1.5)
				button(c, "重试整理", nil, false).Disabled(a.busy != "").OnClick(func() { a.task(t.Hash, "organize") })
			})
		} else if t.Status == "completed" && t.Series != "" {
			label(c, "等待整理到媒体库…").TextColor(p.accent)
		}
	})
}

// Bound the number of controls built per frame, including large feed previews.
const pageSize = 15

func chunk[T any](entries []T, page *int) []T {
	*page = min(*page, (len(entries)-1)/pageSize)
	start := *page * pageSize
	return entries[start:min(start+pageSize, len(entries))]
}
func pager(c *ui.Context, page *int, n int) {
	if n <= pageSize {
		return
	}
	pages := (n + pageSize - 1) / pageSize
	ui.Row(c).Center().Gap(14).Children(func() {
		button(c, "上一页", nil, false).Disabled(*page == 0).OnClick(func() { *page-- })
		label(c, fmt.Sprintf("%d / %d", *page+1, pages))
		button(c, "下一页", nil, false).Disabled(*page+1 >= pages).OnClick(func() { *page++ })
	})
}
