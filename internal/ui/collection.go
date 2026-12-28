package ui

import (
	"fmt"
	"net/url"
	"strings"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

type collectionView struct {
	query  string
	filter int
	mode   int // 0: choose based on cover availability, 1: wall, 2: list
}

func (a *App) groupedTasks() map[int64][]model.Task {
	out := map[int64][]model.Task{}
	for _, t := range a.state.Tasks {
		out[t.SubscriptionID] = append(out[t.SubscriptionID], t)
	}
	return out
}

type tracking struct {
	done, last, queued, total int
	gaps                      string
}

func (s tracking) percent() float32 {
	if s.total <= 0 {
		return 0
	}
	return float32(s.done) * 100 / float32(s.total)
}

// The same season/range and gap semantics drive the poster, detail drawer
// and attention list. Do not count episodes from a previous season.
func summarize(r model.Rule, tasks []model.Task) tracking {
	var s tracking
	if r.Season == 0 {
		for _, t := range tasks {
			if t.Status == "completed" {
				s.done++
			} else {
				s.queued++
			}
		}
		s.total = len(tasks)
		return s
	}
	first := max(1, r.From)
	seen := map[int]bool{}
	for _, t := range tasks {
		if t.Season != r.Season || t.Episode < first || r.To > 0 && t.Episode > r.To || seen[t.Episode] {
			continue
		}
		seen[t.Episode] = true
		s.last = max(s.last, t.Episode)
		if t.Status == "completed" {
			s.done++
		}
	}
	s.queued = len(seen) - s.done
	s.total = max(0, max(s.last, r.To)-first+1)
	if missing := s.last - first + 1 - len(seen); missing > 0 {
		var names []string
		for n := first; n < s.last && len(names) < 6; n++ {
			if !seen[n] {
				names = append(names, fmt.Sprintf("E%02d", n))
			}
		}
		s.gaps = "未添加：" + strings.Join(names, "、")
		if missing > len(names) {
			s.gaps += fmt.Sprintf(" 等 %d 集", missing)
		}
	}
	return s
}
func seriesProgress(c *ui.Context, r model.Rule, tasks []model.Task) {
	p := colors(c)
	s := summarize(r, tasks)
	ui.Row(c).Gap(5).Wrap().Children(func() {
		if r.Season > 0 {
			badge(c, fmt.Sprintf("S%02d", r.Season), p.accent, p.tint)
		} else {
			badge(c, "RSS", p.accent, p.tint)
		}
		if r.Quality != "" {
			badge(c, r.Quality, p.cyan, p.sky)
		}
		if r.Subtitle != "" {
			badge(c, r.Subtitle, p.green, p.mint)
		}
		if r.SubtitleType != "" {
			badge(c, r.SubtitleType, p.accent, p.tint)
		}
		if r.Series != "" {
			badge(c, "自动入库", p.amber, p.cream)
		}
	})
	if s.queued+s.done == 0 {
		label(c, "只追新 · 暂无下载记录")
		return
	}
	summary := fmt.Sprintf("已完成 %d  ·  队列 %d", s.done, s.queued)
	if s.last > 0 {
		summary = fmt.Sprintf("追至 E%02d  ·  %s", s.last, summary)
	}
	label(c, summary).LineHeight(1.4)
	track(c, s.percent(), p.green, p.line)
	if s.gaps != "" {
		label(c, s.gaps).TextColor(p.amber).LineHeight(1.5)
	}
}
func subStatus(s model.Subscription) string {
	if !s.Enabled {
		return "已停用"
	}
	if s.LastError != "" {
		return "同步异常"
	}
	return "追番中"
}
func statusBadge(c *ui.Context, s model.Subscription) {
	p := colors(c)
	fg, bg := p.green, p.mint
	if !s.Enabled {
		fg, bg = p.muted, p.well
	} else if s.LastError != "" {
		fg, bg = p.red, p.blush
	}
	badge(c, subStatus(s), fg, bg)
}
func hostName(s model.Subscription) string {
	if u, err := url.Parse(s.URL); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return "RSS"
}
func (a *App) subTile(c *ui.Context, s model.Subscription, tasks []model.Task, h float32) {
	stats := summarize(s.Rule, tasks)
	title, group, _ := strings.Cut(s.Name, " · ")
	hint := group
	if hint == "" {
		hint = hostName(s)
	}
	if stats.last > 0 {
		hint = fmt.Sprintf("E%02d · 已完成 %d 集", stats.last, stats.done)
	} else if s.Rule.Season > 0 {
		hint = fmt.Sprintf("S%02d · %s", s.Rule.Season, hint)
	}
	info := coverInfo{title: title, key: s.Rule.Cover, subtitle: hint, action: "查看订阅：" + s.Name, progress: stats.percent(), tag: subStatus(s), color: ui.Hex("#63EDB0")}
	switch {
	case !s.Enabled:
		info.color = ui.Hex("#CED0E1")
	case s.LastError != "":
		info.color = ui.Hex("#FF8199")
	case stats.queued > 0:
		info.tag = fmt.Sprintf("%d 个任务", stats.queued)
		info.color = ui.Hex("#82C8FF")
	case stats.gaps != "":
		info.tag = "有缺集"
		info.color = ui.Hex("#FFCE7B")
	}
	a.coverTile(c, info, h, func() { a.detailID = s.ID })
}
func (v collectionView) matches(s model.Subscription) bool {
	if !strings.Contains(strings.ToLower(s.Name), strings.ToLower(strings.TrimSpace(v.query))) {
		return false
	}
	switch v.filter {
	case 1:
		return s.Enabled && s.LastError == ""
	case 2:
		return !s.Enabled
	case 3:
		return s.Enabled && s.LastError != ""
	}
	return true
}
func (a *App) subscriptions(c *ui.Context) {
	l, p := viewport(c), colors(c)
	subs := a.state.Subscriptions
	if len(subs) == 0 {
		a.empty(c, "还没有订阅", "从新番日历选番，或直接粘贴已有的 RSS 地址。", true)
		return
	}
	v := &a.collection
	var filtered []model.Subscription
	hasArt := false
	for _, s := range subs {
		if s.Rule.Cover != "" {
			hasArt = true
		}
	}
	grid := v.mode == 1 || v.mode == 0 && hasArt
	controls := ui.Row(c).Gap(10)
	if l.width < 650 {
		controls.Column().AlignItems(ui.Stretch)
	}
	controls.Children(func() {
		segments(c, []string{"全部", "追番中", "已停用", "异常"}, v.filter, l.width < 650, func(i int) { v.filter, a.index = i, 0 })
		if l.width >= 650 {
			ui.Spacer(c)
		}
		ui.Row(c).Gap(5).Children(func() {
			old := v.query
			q := ui.TextInput(c.Key("library-filter"), &v.query).Label("筛选订阅").Placeholder("番名或字幕组").Height(36).PaddingX(11).FontSize(13)
			if l.width < 650 {
				q.Grow(1)
			} else {
				q.Width(188)
			}
			if v.query != old {
				a.index = 0
			}
			for i, icon := range []*ui.SVG{gridIcon, listIcon} {
				b := symbol(c, []string{"海报墙", "列表视图"}[i], icon).OnClick(func() { v.mode = i + 1; a.index = 0 })
				if grid == (i == 0) {
					b.Background(p.tint).TextColor(p.accent)
				}
			}
		})
	})
	for _, s := range subs {
		if v.matches(s) {
			filtered = append(filtered, s)
		}
	}
	if len(filtered) == 0 {
		a.empty(c, "未找到匹配的订阅", "试试其他关键词或状态。", false)
		button(c, "清除筛选", nil, false).OnClick(func() { v.query, v.filter, a.index = "", 0, 0 })
		return
	}
	bySub := a.groupedTasks()
	items := chunk(filtered, &a.index)
	if grid {
		cols, h := gridSize(l.width)
		ui.Grid(c).Columns(cols).Gap(14).Children(func() {
			for _, s := range items {
				a.subTile(c.Key(s.ID), s, bySub[s.ID], h)
			}
		})
	} else {
		for _, s := range items {
			card(c.Key(s.ID)).Padding(16).Gap(11).Children(func() { a.subInfo(c, s, bySub[s.ID]); a.subActions(c, s) })
		}
	}
	pager(c, &a.index, len(filtered))
}
func (a *App) subInfo(c *ui.Context, s model.Subscription, tasks []model.Task) {
	p := colors(c)
	ui.Row(c).Gap(12).Children(func() {
		a.poster(c, s.Rule.Cover, s.Name, 55, 76)
		ui.Column(c).Grow(1).Gap(6).Children(func() {
			ui.Text(c, s.Name).FontSize(16).FontWeight(660).MaxLines(3).Tooltip(s.Name)
			label(c, hostName(s)).SingleLine()
		})
		statusBadge(c, s)
	})
	seriesProgress(c, s.Rule, tasks)
	label(c, "上次检查  ·  "+checkedAt(s.LastCheck)).FontSize(12)
	if s.Include != "" {
		label(c, "包含    "+s.Include).MaxLines(2).Tooltip(s.Include)
	}
	if s.Exclude != "" {
		label(c, "排除    "+s.Exclude).MaxLines(2).Tooltip(s.Exclude)
	}
	if s.LastError != "" {
		label(c, s.LastError).TextColor(p.red).MaxLines(4).Tooltip(s.LastError)
	}
}
func (a *App) subActions(c *ui.Context, s model.Subscription) {
	locked := a.busy != ""
	p := colors(c)
	ui.Row(c).Gap(5).Children(func() {
		title, action := "启用", "enable"
		if s.Enabled {
			title, action = "停用", "disable"
		}
		button(c, "选集 / 编辑", nil, true).PaddingX(9).Disabled(locked || a.api == nil).OnClick(func() { a.draft = s; a.navigate(create) })
		button(c, "同步", nil, false).PaddingX(8).Disabled(!s.Enabled || locked).OnClick(func() { a.detailID = 0; a.subscription(s.ID, "sync") })
		button(c, title, nil, false).PaddingX(8).Disabled(locked).OnClick(func() { a.detailID = 0; a.subscription(s.ID, action) })
		ui.Spacer(c)
		button(c, "删除", nil, false).PaddingX(7).TextColor(p.red).Disabled(locked).OnClick(func() { a.removing = s; a.confirm = true })
	})
}

// Resolve by ID on every frame so a two-second state refresh can never
// leave an open panel pointing at the wrong row or stale download status.
func (a *App) details(c *ui.Context) {
	var current model.Subscription
	for _, s := range a.state.Subscriptions {
		if s.ID == a.detailID {
			current = s
			break
		}
	}
	if current.ID == 0 {
		a.detailID = 0
		return
	}
	p := colors(c)
	tasks := a.groupedTasks()[current.ID]
	w, _ := c.Size()
	ui.Overlay(c, func() {
		back := ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Justify(ui.End).Background(ui.RGBA(13, 14, 39, .37)).Modal()
		back.Children(func() {
			panel := ui.Column(c).Width(min(w, 434)).FillHeight().Background(p.surface).Role(ui.RoleDialog).Label("订阅详情")
			panel.Children(func() {
				ui.Row(c).Gap(8).Padding(14, 18).Children(func() {
					heading(c, "订阅详情", libraryIcon)
					ui.Spacer(c)
					symbol(c, "关闭详情", closeIcon).OnClick(func() { a.detailID = 0 })
				})
				a.notifications(c)
				ui.Divider(c)
				ui.Scroll(c).Grow(1).Children(func() {
					ui.Column(c).Padding(18).Gap(11).Children(func() {
						a.subInfo(c, current, tasks)
						if len(tasks) > 0 {
							ui.Divider(c).MarginY(5)
							heading(c, "最近任务", nil)
							for i, t := range tasks[:min(6, len(tasks))] {
								if i != 0 {
									ui.Divider(c)
								}
								a.taskRow(c.Key(t.Hash), t, current, true)
							}
						}
					})
				})
				ui.Divider(c)
				ui.Column(c).Padding(16).Children(func() { a.subActions(c, current) })
			})
			if !a.confirm && (panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape)) {
				a.detailID = 0
			}
		})
	})
}
