package ui

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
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

func metric(c *ui.Context, narrow bool, icon *ui.SVG, fg, bg ui.Color, title, value, unit string) {
	panel := card(c).Grow(1).Padding(18).Gap(13).Row()
	if narrow {
		panel.Column().Padding(11, 4).Center().Gap(4)
	} else {
		panel.AlignItems(ui.Center)
	}
	panel.Children(func() {
		if w, _ := c.Size(); !narrow && (w >= 910 || w >= 700 && w < 760) {
			ui.Box(c).Size(42, 42).Radius(13).Background(bg).Center().Children(func() { ui.Icon(c, icon).TextColor(fg).FontSize(23) })
		}
		ui.Column(c).Gap(4).Children(func() {
			label(c, title).FontSize(12).FontWeight(500)
			row := ui.Row(c).Gap(5).AlignItems(ui.Baseline)
			if narrow {
				row.Column().Gap(2).AlignItems(ui.Center)
			}
			row.Children(func() {
				size := float32(24)
				if narrow {
					size = 19
				}
				ui.Text(c, value).FontSize(size).FontWeight(700).FontFeatures("tnum").SingleLine()
				label(c, unit).FontSize(12)
			})
		})
	})
}

func (a *App) downloads(c *ui.Context, narrow bool) {
	var active, done int
	var rate int64
	tasks := a.state.Tasks
	var visible []model.Task
	for _, t := range tasks {
		if t.Status == "downloading" {
			active++
			rate += max(0, t.Speed)
		}
		if t.Status == "completed" {
			done++
		}
		if a.filter == 0 || a.filter == 1 && t.Status != "completed" || a.filter == 2 && t.Status == "completed" || a.filter == 3 && (t.Status == "error" || t.LibraryError != "") {
			visible = append(visible, t)
		}
	}
	gap := float32(14)
	if narrow {
		gap = 7
	}
	ui.Row(c).Gap(gap).AlignItems(ui.Stretch).Children(func() {
		value, unit, _ := strings.Cut(bytesText(rate), " ")
		metric(c, narrow, down, blue, ice, "下载中", strconv.Itoa(active), "个任务")
		metric(c, narrow, speed, ui.Hex("#8E53D4"), ui.Hex("#F3E9FF"), "下载速度", value, unit+"/s")
		metric(c, narrow, check, green, mint, "已完成", strconv.Itoa(done), "个任务")
	})
	ui.Row(c).MarginTop(6).Children(func() {
		if !narrow {
			ui.Text(c, "下载列表").FontSize(18).FontWeight(650)
			ui.Spacer(c)
		}
		tabs := ui.Row(c).Padding(3).Radius(10).Background(ui.Hex("#E9EDF6"))
		if narrow {
			tabs.Grow(1)
		}
		tabs.Children(func() {
			for i, title := range []string{"全部", "未完成", "已完成", "异常"} {
				b := ui.ButtonBase(c).Label(title).Height(29).PaddingX(12).Radius(8).Cursor(ui.CursorPointer).TextColor(muted)
				if narrow {
					b.Grow(1).PaddingX(4)
				}
				if a.filter == i {
					b.Background(paper).TextColor(blue).Shadow(0, 1, 2, 0, ui.RGBA(32, 40, 88, 0.08))
				} else if b.Hovered() {
					b.TextColor(ink)
				}
				b.OnClick(func() { a.filter, a.index = i, 0 }).Children(func() { ui.Text(c, title).FontSize(13).FontWeight(550) })
			}
		})
	})
	if len(visible) == 0 {
		switch {
		case a.filter != 0:
			a.empty(c, "没有符合条件的任务", "切换到「全部」查看其他下载", false)
		case len(a.state.Subscriptions) == 0:
			a.empty(c, "还没有下载任务", "添加蜜柑或 ACG.RIP 的 RSS 订阅，新番更新后会自动下载。", true)
		default:
			a.empty(c, "等待新番更新", "匹配的新内容会自动出现在这里，也可以在「我的订阅」中手动同步。", false)
		}
		return
	}
	names := make(map[int64]string, len(a.state.Subscriptions))
	for _, s := range a.state.Subscriptions {
		names[s.ID] = s.Name
	}
	for _, t := range chunk(visible, &a.index) {
		a.taskCard(c.Key(t.Hash), t, names[t.SubscriptionID], narrow)
	}
	pager(c, &a.index, len(visible))
}

type taskStyle struct {
	status, action, title string
	fg, bg                ui.Color
}

var styles = map[string]taskStyle{
	"downloading": {"下载中", "pause", "暂停", blue, ice},
	"queued":      {"排队中", "pause", "暂停", muted, canvas},
	"paused":      {"已暂停", "resume", "继续", amber, cream},
	"error":       {"异常", "retry", "重试", red, blush},
	"completed":   {"已完成", "", "", green, mint},
}

func (a *App) taskCard(c *ui.Context, t model.Task, name string, narrow bool) {
	style, ok := styles[t.Status]
	if !ok {
		style = taskStyle{status: "未知", fg: muted, bg: canvas}
	}
	p, percent := progress(t)
	size := "未知大小"
	if t.Size > 0 {
		size = bytesText(t.Size)
	}
	card(c).Padding(16).Gap(10).Children(func() {
		ui.Row(c).Gap(10).Children(func() {
			ui.Text(c, t.Title).Grow(1).FontSize(15).FontWeight(600).MaxLines(2).Tooltip(t.Title)
			badge(c, style.status, style.fg, style.bg)
		})
		if t.Episode > 0 {
			name = strings.TrimSpace(fmt.Sprintf("S%02dE%02d   %s", t.Season, t.Episode, name))
		}
		if name != "" {
			label(c, name).SingleLine()
		}
		ui.Box(c).Height(6).Radius(3).Background(faint).Children(func() {
			if p > 0 {
				ui.Box(c).WidthPercent(p).Height(6).Radius(3).Background(style.fg)
			}
		})
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, percent).FontFeatures("tnum").TextColor(style.fg).FontWeight(600).FontSize(13)
			stats := bytesText(t.Downloaded) + " / " + size
			rate := bytesText(t.Speed) + "/s"
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				label(c, stats).FontSize(12).SingleLine()
				if narrow && t.Status == "downloading" {
					label(c, rate).FontSize(12)
				}
			})
			if !narrow && t.Status == "downloading" {
				label(c, rate).MarginRight(6)
			}
			if style.action != "" {
				button(c, style.title, nil, false).Disabled(a.busy != "").OnClick(func() { a.task(t.Hash, style.action) })
			}
		})
		if t.Error != "" {
			label(c, t.Error).TextColor(red).MaxLines(4).Tooltip(t.Error)
		}
		if t.LibraryPath != "" {
			label(c, "已入库  ·  "+t.LibraryPath).TextColor(green).MaxLines(3).Tooltip(t.LibraryPath)
		} else if t.LibraryError != "" {
			ui.Row(c).Gap(8).Children(func() {
				label(c, t.LibraryError).Grow(1).TextColor(red).LineHeight(1.5)
				button(c, "重试整理", nil, false).Disabled(a.busy != "").OnClick(func() { a.task(t.Hash, "organize") })
			})
		} else if t.Status == "completed" && t.Series != "" {
			label(c, "等待整理到媒体库…").TextColor(blue)
		}
	})
}

func (a *App) subscriptions(c *ui.Context) {
	subs := a.state.Subscriptions
	if len(subs) == 0 {
		a.empty(c, "还没有订阅", "粘贴 RSS 地址，预览匹配结果，再开始追番。", true)
		return
	}
	bySub := map[int64][]model.Task{}
	for _, t := range a.state.Tasks {
		bySub[t.SubscriptionID] = append(bySub[t.SubscriptionID], t)
	}
	for _, s := range chunk(subs, &a.index) {
		card(c.Key(s.ID)).Padding(17).Gap(10).Children(func() {
			ui.Row(c).Gap(10).Children(func() {
				if s.Rule.Cover != "" {
					a.poster(c, s.Rule.Cover, 49, 68)
				} else {
					ui.Icon(c, feed).FontSize(18).TextColor(blue)
				}
				ui.Text(c, s.Name).Grow(1).FontSize(16).FontWeight(650).MaxLines(3).Tooltip(s.Name)
				if !s.Enabled {
					badge(c, "已停用", muted, canvas)
				} else if s.LastError != "" {
					badge(c, "同步异常", red, blush)
				} else {
					badge(c, "追番中", green, mint)
				}
			})
			host := "RSS"
			if u, err := url.Parse(s.URL); err == nil && u.Hostname() != "" {
				host = u.Hostname()
			}
			label(c, host+"   ·   检查："+checkedAt(s.LastCheck)).SingleLine()
			if s.Rule.Season > 0 {
				seriesProgress(c, s.Rule, bySub[s.ID])
			}
			if s.Include != "" {
				label(c, "包含    "+s.Include).MaxLines(2).Tooltip(s.Include)
			}
			if s.Exclude != "" {
				label(c, "排除    "+s.Exclude).MaxLines(2).Tooltip(s.Exclude)
			}
			if s.LastError != "" {
				label(c, s.LastError).TextColor(red).MaxLines(4).Tooltip(s.LastError)
			}
			ui.Row(c).Gap(5).MarginTop(2).Children(func() {
				title, action := "启用", "enable"
				if s.Enabled {
					title, action = "停用", "disable"
				}
				button(c, "选集 / 编辑", nil, true).PaddingX(7).Disabled(a.busy != "" || a.api == nil).OnClick(func() { a.draft = s; a.navigate(create) })
				button(c, "同步", nil, false).PaddingX(7).Disabled(!s.Enabled || a.busy != "").OnClick(func() { a.subscription(s.ID, "sync") })
				button(c, title, nil, false).PaddingX(7).Disabled(a.busy != "").OnClick(func() { a.subscription(s.ID, action) })
				ui.Spacer(c)
				button(c, "删除", nil, false).PaddingX(7).TextColor(red).Disabled(a.busy != "").OnClick(func() { a.removing = s; a.confirm = true })
			})
		})
	}
	pager(c, &a.index, len(subs))
}

func seriesProgress(c *ui.Context, r model.Rule, tasks []model.Task) {
	seen := map[int]bool{}
	first, last, done := max(r.From, 1), 0, 0
	for _, t := range tasks {
		if t.Season != r.Season || t.Episode < first || r.To > 0 && t.Episode > r.To {
			continue
		}
		seen[t.Episode] = true
		last = max(last, t.Episode)
		if t.Status == "completed" {
			done++
		}
	}
	ui.Row(c).Gap(5).Children(func() {
		badge(c, fmt.Sprintf("S%02d", r.Season), blue, ice)
		if r.Quality != "" {
			badge(c, r.Quality, muted, canvas)
		}
		if r.Subtitle != "" {
			badge(c, r.Subtitle, muted, canvas)
		}
		if r.Series != "" {
			badge(c, "自动入库", green, mint)
		}
	})
	if last == 0 {
		label(c, "等待首集 · 可在「选集 / 编辑」中补番").LineHeight(1.5)
		return
	}
	count := max(last, r.To) - first + 1
	label(c, fmt.Sprintf("追至 E%02d   ·   已完成 %d 集   ·   队列 %d 集", last, done, len(seen)-done)).LineHeight(1.4)
	ui.Box(c).Height(5).Radius(3).Background(faint).Children(func() {
		if done > 0 {
			ui.Box(c).Height(5).Radius(3).Background(green).WidthPercent(float32(done) * 100 / float32(count))
		}
	})
	var missing []string
	for n := first; n < last && len(missing) < 6; n++ {
		if !seen[n] {
			missing = append(missing, fmt.Sprintf("E%02d", n))
		}
	}
	if len(missing) > 0 {
		msg := "未添加：" + strings.Join(missing, "、")
		if total := last - first + 1 - len(seen); total > len(missing) {
			msg += fmt.Sprintf(" 等 %d 集", total)
		}
		label(c, msg).TextColor(amber).LineHeight(1.5)
	}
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
