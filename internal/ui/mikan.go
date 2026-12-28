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
	if a.page != discover {
		a.navigate(discover)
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

// Open the selected group's own RSS, not the all-groups feed. No torrent
// metadata is fetched until the user explicitly requests a file listing.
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
	if show.ID != 0 {
		a.submit(true)
	}
}

func (a *App) searchBar(c *ui.Context) {
	p, m := colors(c), &a.mikan
	locked := a.busy != "" || a.api == nil
	ui.Row(c).Gap(7).Children(func() {
		ui.TextInput(c.Key("query"), &m.query).Placeholder("在蜜柑搜索番剧…").Label("番剧搜索词").Height(38).PaddingX(12).Radius(11).Background(p.well).Border(1, p.line).Grow(1).FontSize(14).ReadOnly(locked).OnSubmit(a.searchMikan)
		button(c, "搜索", searchIcon, false).Background(p.tint).TextColor(p.accent).Border(0, p.tint).Height(38).PaddingX(11).Disabled(locked).OnClick(a.searchMikan)
	})
	if m.searched != "" && m.searched != m.query && a.page == discover {
		*m = mikanView{query: m.query}
		a.notice = ""
		a.index = 0
	}
}

func (a *App) mikanPage(c *ui.Context, mobile bool) {
	p := colors(c)
	m := &a.mikan
	l := viewport(c)
	locked := a.busy != "" || a.api == nil
	if a.page != calendar && mobile {
		a.searchBar(c)
	}
	if m.show.ID != 0 {
		show := m.show
		card(c).Padding(16).Gap(12).Children(func() {
			ui.Row(c).Gap(10).Children(func() {
				symbol(c, "返回番剧列表", backIcon).Background(p.well).Disabled(locked).OnClick(func() { m.show = model.MikanOption{}; a.index = 0; a.notice = "" })
				heading(c, "选择字幕组", nil)
				ui.Spacer(c)
				button(c, "全部字幕组", nil, true).PaddingX(10).Disabled(locked).OnClick(func() { a.chooseMikan(show, model.MikanOption{}) })
			})
			ui.Row(c).Gap(14).Children(func() {
				a.poster(c, show.Cover, show.Name, 66, 92)
				ui.Column(c).Grow(1).Gap(7).Children(func() {
					ui.Text(c, show.Name).FontSize(17).FontWeight(690).MaxLines(3).Tooltip(show.Name)
					label(c, "查看各组发布、文件和字幕类型。只预览，不订阅、不下载正片。").LineHeight(1.5)
				})
			})
		})
		if !locked && len(m.groups) == 0 {
			label(c, "暂时无法列出字幕组，可以选择全部字幕组后按标题筛选。").LineHeight(1.5)
		}
		if len(m.groups) > 0 {
			label(c, fmt.Sprintf("可选字幕组 · %d", len(m.groups))).FontWeight(600)
		}
		subscribed := map[string]bool{}
		for _, s := range a.state.Subscriptions {
			subscribed[s.URL] = true
		}
		ui.Grid(c).Columns(max(1, min(3, int(l.width/322)))).Gap(11).Children(func() {
			for _, group := range chunk(m.groups, &a.index) {
				card(c.Key(group.ID)).Row().AlignItems(ui.Center).Padding(13).Gap(9).Children(func() {
					ui.Icon(c, feed).FontSize(18).TextColor(p.accent)
					ui.Text(c, group.Name).Grow(1).FontWeight(600).MaxLines(3).Tooltip(group.Name)
					if subscribed[group.URL] {
						badge(c, "已订阅", p.green, p.mint)
					}
					button(c, "查看发布", nil, false).TextColor(p.accent).PaddingX(10).Height(33).Disabled(locked).OnClick(func() { a.chooseMikan(show, group) })
				})
			}
		})
		pager(c, &a.index, len(m.groups))
		return
	}
	if m.result.KeywordURL == "" {
		card(c).Padding(28, 18).Gap(12).Center().Children(func() {
			ui.Image(c, television).Size(185, 111)
			ui.Text(c, "输入番名，找到想追的那一季").FontSize(17).FontWeight(650).TextAlign(ui.Center)
			label(c, "在上方搜索番名，选择字幕组后再筛选清晰度和字幕。也可以用关键词追踪多部番剧。").MaxWidth(400).TextAlign(ui.Center).LineHeight(1.6)
			button(c, "浏览新番日历", calendarIcon, false).Disabled(locked).OnClick(func() { a.openTab(calendar) })
		})
		return
	}
	ui.Row(c).Gap(7).Children(func() {
		ui.Text(c, fmt.Sprintf("相关番剧 · %d", len(m.result.Shows))).Grow(1).FontSize(16).FontWeight(660)
		button(c, "按关键词订阅", feed, false).Disabled(locked).OnClick(func() {
			a.chooseMikan(model.MikanOption{Name: m.searched, URL: m.result.KeywordURL}, model.MikanOption{})
		})
	})
	if len(m.result.Shows) == 0 {
		label(c, "未找到对应番剧，试试更短的番名，或按关键词订阅发布内容。").LineHeight(1.6)
		return
	}
	followed := a.followed()
	ui.Grid(c).Columns(max(1, min(3, int(l.width/384)))).Gap(14).Children(func() {
		for _, show := range chunk(m.result.Shows, &a.index) {
			card(c.Key(show.ID)).Padding(13).Row().Gap(13).AlignItems(ui.Center).Children(func() {
				width := float32(93)
				if l.width < 390 {
					width = 63
				}
				a.poster(c, show.Cover, show.Name, width, width*1.4)
				ui.Column(c).Grow(1).Gap(10).Children(func() {
					ui.Text(c, show.Name).FontSize(16).FontWeight(660).MaxLines(3).Tooltip(show.Name)
					if followed[show.Cover] {
						ui.Row(c).Children(func() { badge(c, "已订阅", p.green, p.mint) })
					}
					ui.Row(c).Gap(6).Children(func() {
						button(c, "选字幕组", nil, true).PaddingX(9).Disabled(locked).OnClick(func() { a.loadMikanGroups(show) })
						button(c, "全部字幕组", nil, false).PaddingX(8).Disabled(locked).OnClick(func() { a.chooseMikan(show, model.MikanOption{}) })
					})
				})
			})
		}
	})
	pager(c, &a.index, len(m.result.Shows))
}
