package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

// All, skipped and matched refer to one server snapshot. Only the matched
// slice can contribute selection keys to a save.
type releaseReview struct {
	all, skipped []model.Item
	batch        map[string]bool
	tab          int
	fileKey      string
	files        []model.TorrentFile
	filePage     int
}

func (a *App) checkSnapshot() {
	if !a.previewed {
		return
	}
	s, p := a.draft, a.previewDraft
	f, g := a.options, a.previewOptions
	if s.URL != p.URL || s.Include != p.Include || s.Exclude != p.Exclude || f.smart != g.smart || f.season != g.season || f.offset != g.offset || f.from != g.from || f.to != g.to {
		a.clearPreview()
	} else if s.Rule != p.Rule {
		a.refine()
	}
}

func (a *App) versionRule() model.Rule {
	r := a.draft.Rule
	r.Season = 0
	if a.options.smart {
		r.Season, _ = strconv.Atoi(strings.TrimSpace(a.options.season))
	}
	return r
}

func (a *App) versionSummary() string {
	r := a.draft.Rule
	parts := []string{r.SubtitleType}
	if parts[0] == "" {
		parts[0] = "类型不限"
	}
	if r.Subtitle != "" {
		parts = append(parts, r.Subtitle)
	}
	if r.Quality != "" {
		parts = append(parts, r.Quality)
	}
	return strings.Join(parts, " · ")
}

func (a *App) refine() {
	a.previewDraft, a.previewOptions = a.draft, a.options
	a.selected, a.backfill, a.confirmBatch = map[string]bool{}, false, false
	a.episodePage, a.episodeFilter, a.previewPage = 0, 0, 0
	a.preview = nil
	a.review = releaseReview{all: a.review.all, batch: make(map[string]bool)}
	seen := map[int]bool{}
	r := a.versionRule()
	for _, it := range a.review.all {
		if r.Rejection(it) != "" {
			a.review.skipped = append(a.review.skipped, it)
		} else {
			a.preview = append(a.preview, it)
			if !it.Taken && it.Key != "" && !seen[it.Episode] {
				a.review.batch[it.Key] = true
				if it.Episode > 0 {
					seen[it.Episode] = true
				}
			}
		}
	}
}

func (a *App) followVersion(it model.Item) {
	r := &a.draft.Rule
	if it.Quality != "" {
		r.Quality = it.Quality
	}
	if it.Subtitle != "" {
		r.Subtitle = it.Subtitle
	}
	if it.SubtitleType != "" {
		r.SubtitleType = it.SubtitleType
	}
	a.refine()
}

func (a *App) planned() map[string]bool {
	if a.backfill {
		return a.review.batch
	}
	return a.selected
}

func (a *App) selectionKeys() []string {
	var keys []string
	selected := a.planned()
	for _, it := range a.preview {
		if selected[it.Key] {
			keys = append(keys, it.Key)
		}
	}
	return keys
}

func (a *App) batchMessage() string {
	selected := a.planned()
	var size int64
	for _, it := range a.preview {
		if selected[it.Key] {
			if it.Size == 0 {
				size = 0
				break
			}
			size += it.Size
		}
	}
	hint := ""
	if size > 0 {
		hint = "，RSS 估算约 " + bytesText(size)
	}
	return fmt.Sprintf("%s。将补下预览中的 %d 条发布%s，未选和被过滤的发布不会补下。", a.versionSummary(), len(selected), hint)
}

func (a *App) showFiles(it model.Item) {
	if a.review.fileKey == it.Key {
		a.review.fileKey = ""
		return
	}
	api, req := a.api, model.FileRequest{URL: a.draft.URL, Key: it.Key}
	var files []model.TorrentFile
	a.run("只读取种子文件清单，不下载正片", func(ctx context.Context) error {
		var err error
		files, err = api.Files(ctx, req)
		return err
	}, func() { a.review.fileKey, a.review.files, a.review.filePage = it.Key, files, 0 })
}

func (a *App) releaseRow(c *ui.Context, it model.Item, locked bool) {
	p := colors(c)
	ui.Divider(c)
	reason := a.versionRule().Rejection(it)
	ui.Row(c).Wrap().Gap(5).Children(func() {
		if it.Episode > 0 {
			badge(c, fmt.Sprintf("E%02d", it.Episode), p.accent, p.tint)
		}
		if it.Quality != "" {
			badge(c, it.Quality, p.cyan, p.sky)
		}
		if it.Subtitle != "" {
			badge(c, it.Subtitle, p.green, p.mint)
		}
		if it.SubtitleType != "" {
			badge(c, it.SubtitleType, p.accent, p.tint)
		} else {
			badge(c, "类型未明", p.muted, p.well)
		}
		if reason != "" {
			badge(c, reason, p.amber, p.cream)
		} else if a.backfill && a.review.batch[it.Key] {
			badge(c, "将补下", p.green, p.mint)
		} else if it.LanguageConflict {
			badge(c, "语言标记冲突", p.amber, p.cream)
		} else if it.Taken {
			badge(c, "已收录", p.green, p.mint)
		}
	})
	ui.Text(c, it.Title).FontSize(13).LineHeight(1.55).Tooltip(it.Title)
	var meta []string
	if it.Size > 0 {
		meta = append(meta, "RSS 约 "+bytesText(it.Size))
	}
	if it.Published != "" {
		meta = append(meta, it.Published)
	}
	if len(meta) > 0 {
		label(c, strings.Join(meta, "   ·   ")).FontSize(12)
	}
	if it.Key == "" {
		return
	}
	opened := a.review.fileKey == it.Key
	ui.Row(c).Gap(6).Wrap().Children(func() {
		name := "查看文件"
		if opened {
			name = "收起文件"
		}
		button(c, name, nil, false).Height(30).PaddingX(7).Disabled(locked).OnClick(func() { a.showFiles(it) })
		r := a.versionRule()
		missing := r.SubtitleType != "" && it.SubtitleType == "" || r.Quality != "" && it.Quality == "" || r.Subtitle != "" && it.Subtitle == ""
		if !missing && !it.LanguageConflict && !it.Excluded && (r.Season == 0 || it.Episode != 0) && (it.SubtitleType != "" || it.Quality != "" || it.Subtitle != "") {
			button(c, "按此版本", nil, false).Height(30).PaddingX(7).TextColor(p.accent).Disabled(locked).Tooltip("套用已识别的分辨率、字幕语言和类型，不选择补番").OnClick(func() { a.followVersion(it) })
		}
		if reason == "" && !it.Taken && !a.backfill {
			name := "选这条"
			if a.selected[it.Key] {
				name = "已选择"
			}
			button(c, name, nil, a.selected[it.Key]).Height(30).PaddingX(7).Disabled(locked).OnClick(func() { a.pick(it) })
		}
	})
	if opened {
		ui.Column(c).Gap(8).Radius(10).Padding(10).Background(p.well).Children(func() {
			label(c, fmt.Sprintf("种子内文件 · %d 个", len(a.review.files))).FontWeight(630)
			for _, file := range chunk(a.review.files, &a.review.filePage) {
				ui.Text(c, file.Name).FontSize(13).LineHeight(1.4)
				label(c, bytesText(file.Size)).FontSize(12)
			}
			pager(c, &a.review.filePage, len(a.review.files))
		})
	}
}
