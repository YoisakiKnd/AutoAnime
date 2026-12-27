package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

type mikanView struct {
	query    string
	searched string
	result   model.MikanSearch
	show     model.MikanOption
	groups   []model.MikanOption
}

func (a *App) searchMikan() {
	api, query := a.api, strings.TrimSpace(a.mikan.query)
	if api == nil || a.busy != "" {
		return
	}
	if query == "" {
		a.fail(errors.New("请输入番剧名称或关键词"))
		return
	}
	var result model.MikanSearch
	a.run("正在搜索蜜柑计划", func(ctx context.Context) error {
		var err error
		result, err = api.SearchMikan(ctx, query)
		return err
	}, func() {
		a.mikan = mikanView{query: query, searched: query, result: result}
		a.index = 0
	})
}

func (a *App) loadMikanGroups(show model.MikanOption) {
	api := a.api
	a.mikan.show, a.mikan.groups = show, nil
	a.index = 0
	var groups []model.MikanOption
	a.run("正在读取字幕组", func(ctx context.Context) error {
		var err error
		groups, err = api.MikanGroups(ctx, show.ID)
		return err
	}, func() {
		a.mikan.show, a.mikan.groups = show, groups
		a.index = 0
	})
}

// Picking a feed only fills in the editor. Preview and creation are explicit.
func (a *App) chooseMikan(show model.MikanOption, group model.MikanOption) {
	a.draft = model.Subscription{Name: show.Name, URL: show.URL}
	if show.ID != 0 {
		a.draft.Rule.Cover = show.Cover
		if show.Day < 7 && !strings.Contains(show.Name, "剧场版") && !strings.Contains(show.Name, "劇場版") && !strings.Contains(strings.ToUpper(show.Name), "OVA") {
			a.draft.Rule.Season = guessSeason(show.Name)
		}
	}
	if group.ID != 0 {
		a.draft.Name += " · " + group.Name
		a.draft.URL = group.URL
	}
	a.navigate(create)
}

func (a *App) mikanPage(c *ui.Context, narrow bool) {
	m := &a.mikan
	locked := a.busy != "" || a.api == nil
	if a.page != calendar {
		card(c).Padding(16).Gap(10).Children(func() {
			ui.Row(c).Gap(8).Children(func() {
				ui.TextInput(c.Key("query"), &m.query).Placeholder("输入番名或关键词").Label("番剧搜索词").Height(40).PaddingX(10).Grow(1).ReadOnly(locked).OnSubmit(a.searchMikan)
				button(c, "搜索", searchIcon, true).Height(40).Disabled(locked).OnClick(a.searchMikan)
			})
			if m.searched != "" && m.searched != m.query {
				*m = mikanView{query: m.query}
				a.notice = ""
				a.index = 0
			}
			label(c, "选择番剧或字幕组后，可在新建订阅里预览和筛选，不会立即下载。").LineHeight(1.5)
		})
		if m.result.KeywordURL == "" {
			return
		}
	}
	if m.show.ID != 0 {
		ui.Row(c).Gap(8).Children(func() {
			symbol(c, "返回番剧列表", backIcon).Disabled(locked).OnClick(func() { m.show = model.MikanOption{}; a.index = 0 })
			ui.Text(c, m.show.Name).Grow(1).FontSize(17).FontWeight(650).MaxLines(2).Tooltip(m.show.Name)
			button(c, "全部字幕组", nil, false).Disabled(locked).OnClick(func() { a.chooseMikan(m.show, model.MikanOption{}) })
		})
		if !locked && len(m.groups) == 0 {
			label(c, "暂未找到可单选的字幕组，仍可选择全部字幕组。")
		}
		for _, group := range chunk(m.groups, &a.index) {
			card(c.Key(group.ID)).Row().Padding(12, 16).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, group.Name).Grow(1).MaxLines(3).Tooltip(group.Name)
				button(c, "选用", nil, true).Disabled(locked).OnClick(func() { a.chooseMikan(m.show, group) })
			})
		}
		pager(c, &a.index, len(m.groups))
		return
	}
	ui.Row(c).Gap(6).Children(func() {
		ui.Text(c, fmt.Sprintf("相关番剧 · %d", len(m.result.Shows))).Grow(1).FontSize(16).FontWeight(650)
		button(c, "按关键词订阅", nil, false).Disabled(locked).OnClick(func() {
			a.chooseMikan(model.MikanOption{Name: m.searched, URL: m.result.KeywordURL}, model.MikanOption{})
		})
	})
	if len(m.result.Shows) == 0 {
		label(c, "未找到对应番剧，试试更短的番名，或按关键词订阅发布内容。").LineHeight(1.6)
	}
	for _, show := range chunk(m.result.Shows, &a.index) {
		row := card(c.Key(show.ID)).Padding(16).Gap(12)
		if !narrow {
			row.Row().AlignItems(ui.Center)
		}
		row.Children(func() {
			if !narrow && show.Cover != "" {
				a.poster(c, show.Cover, 54, 76)
			}
			title := ui.Text(c, show.Name).FontSize(16).FontWeight(600).MaxLines(3).Tooltip(show.Name)
			if !narrow {
				title.Grow(1)
			}
			ui.Row(c).Gap(8).Children(func() {
				button(c, "选字幕组", nil, false).Disabled(locked).OnClick(func() { a.loadMikanGroups(show) })
				button(c, "全部字幕组", nil, true).Disabled(locked).OnClick(func() { a.chooseMikan(show, model.MikanOption{}) })
			})
		})
	}
	pager(c, &a.index, len(m.result.Shows))
}
