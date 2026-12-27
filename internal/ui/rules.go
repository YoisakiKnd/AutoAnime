package ui

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

var seasonSuffix = regexp.MustCompile(`(?i)(?:第\s*([一二三四五六七八九十0-9]{1,3})\s*[季期]|(?:\bseason\s*|\bs)(\d{1,2})\b)`)

func guessSeason(name string) int {
	m := seasonSuffix.FindStringSubmatch(name)
	if m == nil {
		return 1
	}
	raw := m[1] + m[2]
	if n, err := strconv.Atoi(raw); err == nil && n > 0 {
		return n
	}
	digit := func(s string) int {
		if s == "" {
			return 0
		}
		return slices.Index([]string{"一", "二", "三", "四", "五", "六", "七", "八", "九"}, s) + 1
	}
	if tens, ones, ok := strings.Cut(raw, "十"); ok {
		return 10*max(1, digit(tens)) + digit(ones)
	}
	if n := digit(raw); n > 0 {
		return n
	}
	return 1
}

type ruleFields struct {
	smart, library                   bool
	season, offset, from, to, series string
}

func fieldsFor(sub model.Subscription) ruleFields {
	r := sub.Rule
	text := func(n int) string {
		if n == 0 {
			return ""
		}
		return strconv.Itoa(n)
	}
	f := ruleFields{smart: r.Season > 0, season: text(max(1, r.Season)), from: text(r.From), to: text(r.To), offset: text(r.Offset), library: r.Series != "", series: r.Series}
	if f.series == "" {
		name, _, _ := strings.Cut(sub.Name, " · ")
		f.series = strings.TrimSpace(seasonSuffix.ReplaceAllString(name, ""))
	}
	return f
}

func (f ruleFields) apply(r *model.Rule) error {
	r.Season, r.Offset, r.From, r.To, r.Series = 0, 0, 0, 0, ""
	if !f.smart {
		return nil
	}
	for _, field := range []struct {
		name, raw string
		dest      *int
		min, max  int
	}{
		{"季数", f.season, &r.Season, 1, 99}, {"偏移", f.offset, &r.Offset, -9999, 9999}, {"起始集", f.from, &r.From, 1, 9999}, {"结束集", f.to, &r.To, 1, 9999},
	} {
		raw := strings.TrimSpace(field.raw)
		if raw == "" && field.dest != &r.Season {
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n < field.min || n > field.max {
			return fmt.Errorf("%s请填 %d 到 %d 之间的整数", field.name, field.min, field.max)
		}
		*field.dest = n
	}
	if f.library {
		r.Series = strings.TrimSpace(f.series)
		if r.Series == "" {
			return errors.New("请填写媒体库番名")
		}
	}
	return nil
}

func preference(c *ui.Context, title string, choices []string, value *string, locked bool) {
	ui.Text(c, title).FontSize(13).FontWeight(600).MarginTop(4)
	ui.Grid(c.Key(title)).Columns(len(choices)).Gap(5).Children(func() {
		for _, choice := range choices {
			name := choice
			if name == "" {
				name = "不限"
			}
			b := button(c, name, nil, false).PaddingX(2).Height(34).Disabled(locked).OnClick(func() { *value = choice })
			if choice == *value {
				p := colors(c)
				b.TextColor(p.accent).Background(p.tint).Border(1, p.accent)
			}
		}
	})
}

func (a *App) ruleEditor(c *ui.Context, locked bool) {
	r, f := &a.draft.Rule, &a.options
	preference(c, "分辨率", []string{"", "720p", "1080p", "2160p"}, &r.Quality, locked)
	preference(c, "字幕版本", []string{"", "简", "繁", "简繁"}, &r.Subtitle, locked)
	ui.Divider(c).MarginY(5)
	ui.Checkbox(c, &f.smart, "单番追踪 · 同集只下一个版本").Disabled(locked)
	if !f.smart {
		label(c, "普通 RSS 适合多番、合集和特典，仅按 GUID 和种子去重。").LineHeight(1.5)
		return
	}
	label(c, "忽略合集和未识别的集号。同集默认选首条，可在预览里改选。").LineHeight(1.5)
	n := 4
	if w, _ := c.Size(); w < 440 {
		n = 2
	}
	ui.Grid(c).Columns(n).Gap(8).Children(func() {
		for _, item := range []struct {
			name, hint string
			v          *string
		}{{"季数", "1", &f.season}, {"偏移", "0", &f.offset}, {"起始集", "不限", &f.from}, {"结束集", "不限", &f.to}} {
			ui.Column(c).Gap(5).Children(func() { field(c, item.name, item.hint, item.v, locked) })
		}
	})
	label(c, "先偏移再筛选。例：-28 代表将第 29 集记为 E01。").LineHeight(1.5)
	ui.Checkbox(c, &f.library, "下载后复制到媒体库").Disabled(locked)
	if f.library {
		field(c, "媒体库番名", "不含季号和字幕组", &f.series, locked)
		label(c, "整理为 番名 / Season 01 / 番名 - S01E01，保留原件，额外占一份空间。").TextColor(colors(c).amber).LineHeight(1.5)
	}
}

func (a *App) clearPreview() {
	a.preview = nil
	a.episodeFilter, a.episodePage, a.previewPage = 0, 0, 0
	a.previewed = false
	a.showPreview = false
	a.selected = make(map[string]bool)
}

func (a *App) pick(it model.Item) {
	if a.selected[it.Key] {
		delete(a.selected, it.Key)
		return
	}
	if it.Episode > 0 {
		for _, prior := range a.preview {
			if prior.Episode == it.Episode {
				delete(a.selected, prior.Key)
			}
		}
	}
	a.selected[it.Key] = true
	a.backfill = false
}

// The episode strip filters visible versions, never the selection. Choices
// survive navigation through both the episode and the release pagers.
func (a *App) episodePicker(c *ui.Context, locked bool) []model.Item {
	if !a.options.smart {
		return a.preview
	}
	var episodes []int
	var visible []model.Item
	taken, chosen := map[int]bool{}, map[int]bool{}
	for _, item := range a.preview {
		n := item.Episode
		if _, ok := taken[n]; !ok {
			episodes = append(episodes, n)
		}
		taken[n] = taken[n] || item.Taken
		chosen[n] = chosen[n] || a.selected[item.Key]
		if n == a.episodeFilter || a.episodeFilter == 0 {
			visible = append(visible, item)
		}
	}
	slices.Sort(episodes)
	ui.Row(c).Gap(8).Children(func() {
		ui.Text(c, fmt.Sprintf("选集 · %d 集", len(episodes))).FontWeight(600).FontSize(14)
		ui.Spacer(c)
		button(c, "全部版本", nil, a.episodeFilter == 0).Height(29).PaddingX(8).Disabled(locked).OnClick(func() { a.episodeFilter, a.previewPage = 0, 0 })
	})
	cols := 5
	if w, _ := c.Size(); w < 380 {
		cols = 4
	}
	ui.Grid(c).Columns(cols).Gap(5).Children(func() {
		for _, n := range chunk(episodes, &a.episodePage) {
			name := fmt.Sprintf("E%02d", n)
			if chosen[n] {
				name += " ✓"
			}
			b := button(c, name, nil, a.episodeFilter == n).PaddingX(2).Height(30).Disabled(locked)
			if a.episodeFilter != n {
				if chosen[n] {
					b.Background(colors(c).tint).TextColor(colors(c).accent)
				} else if taken[n] {
					b.Background(colors(c).mint).TextColor(colors(c).green)
				}
			}
			b.OnClick(func() { a.episodeFilter, a.previewPage = n, 0 })
		}
	})
	pager(c, &a.episodePage, len(episodes))
	return visible
}

func (a *App) releaseRow(c *ui.Context, it model.Item, locked bool) {
	ui.Divider(c)
	ui.Row(c).Gap(5).Children(func() {
		if it.Episode > 0 {
			badge(c, fmt.Sprintf("E%02d", it.Episode), colors(c).accent, colors(c).tint)
		}
		if it.Quality != "" {
			badge(c, it.Quality, colors(c).muted, colors(c).canvas)
		}
		if it.Subtitle != "" {
			badge(c, it.Subtitle, colors(c).green, colors(c).mint)
		}
		ui.Spacer(c)
		if it.Taken {
			badge(c, "已收录", colors(c).muted, colors(c).canvas)
		} else if it.Key != "" {
			title := "选这条"
			if a.selected[it.Key] {
				title = "已选择"
			}
			button(c, title, nil, a.selected[it.Key]).Height(29).PaddingX(8).Disabled(locked).OnClick(func() { a.pick(it) })
		}
	})
	ui.Text(c, it.Title).FontSize(13).LineHeight(1.5).MaxLines(3).Tooltip(it.Title)
}

func (a *App) saveButton(c *ui.Context, locked bool) {
	title := "创建订阅"
	if a.draft.ID != 0 {
		title = "保存修改"
	}
	if len(a.selected) > 0 {
		title = fmt.Sprintf("保存并补 %d 条", len(a.selected))
	}
	button(c, title, nil, true).Grow(1).PaddingX(7).Height(40).Disabled(locked).OnClick(func() { a.submit(false) })
}
