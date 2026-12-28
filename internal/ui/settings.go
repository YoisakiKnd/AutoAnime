package ui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

type settingsForm struct {
	values           model.Settings
	interval, active string
}

func newSettingsForm(v model.Settings) settingsForm {
	f := settingsForm{values: v}
	if v.IntervalMinutes != 0 {
		f.interval = strconv.Itoa(v.IntervalMinutes)
	}
	if v.MaxActive != 0 {
		f.active = strconv.Itoa(v.MaxActive)
	}
	return f
}

func (a *App) saveSettings() {
	v, api := a.config.values, a.api
	for _, field := range []struct {
		raw  string
		dest *int
		max  int
	}{{a.config.interval, &v.IntervalMinutes, 1440}, {a.config.active, &v.MaxActive, 32}} {
		raw := strings.TrimSpace(field.raw)
		if raw == "" {
			*field.dest = 0
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > field.max {
			a.fail(errors.New("检查间隔请填 1–1440 分钟，并发下载请填 1–32，或留空跟随启动参数"))
			return
		}
		*field.dest = n
	}
	a.run("正在保存设置", func(ctx context.Context) error { return api.SaveSettings(ctx, v) }, func() {
		a.state.Settings = v
		a.config = newSettingsForm(v)
		a.changed("设置已保存到 NAS，已有订阅的筛选条件不变")
	})
}

func (a *App) settings(c *ui.Context) {
	locked := a.busy != ""
	disabled := locked || a.api == nil || a.lastUpdate.IsZero() || a.offline != ""
	p, f, cfg := colors(c), &a.config, a.state.Runtime
	if d, err := time.ParseDuration(cfg.Interval); err == nil && d%time.Minute == 0 {
		cfg.Interval = fmt.Sprint(d / time.Minute)
	}
	two := viewport(c).width >= 830
	grid := ui.Column(c).Gap(16).FillWidth().MaxWidth(1170)
	if two {
		grid.Row().AlignItems(ui.Start)
	}
	grid.Children(func() {
		block := func(body func()) {
			col := ui.Column(c).Gap(16)
			if two {
				col.Grow(1)
			}
			col.Children(body)
		}
		block(func() {
			card(c).Padding(18).Gap(9).Children(func() {
				ui.Row(c).Gap(7).Children(func() { heading(c, "订阅默认值", tune); ui.Spacer(c); badge(c, "仅新订阅", p.accent, p.tint) })
				label(c, "新建时自动填入，单部番剧可以改。默认只追新，首次保存不下载历史发布。").LineHeight(1.55)
				v := &f.values
				versionChoices(c, &v.Quality, &v.Subtitle, &v.SubtitleType, disabled)
				ui.Divider(c).MarginY(4)
				field(c, "默认包含正则", "例如：HEVC|x265", &v.Include, disabled)
				field(c, "默认排除正则", "例如：合集|预告|先行版", &v.Exclude, disabled)
				label(c, "正则只匹配发布标题，不区分大小写。留空不限。").LineHeight(1.5)
			})
		})
		block(func() {
			card(c).Padding(18).Gap(10).Children(func() {
				ui.Row(c).Gap(7).Children(func() { heading(c, "同步与下载", down); ui.Spacer(c); badge(c, "内置 BT", p.green, p.mint) })
				ui.Grid(c).Columns(2).Gap(9).Children(func() {
					ui.Column(c).Gap(5).Children(func() { field(c, "检查间隔（分钟）", cfg.Interval, &f.interval, disabled) })
					ui.Column(c).Gap(5).Children(func() { field(c, "并发下载数", fmt.Sprint(cfg.MaxActive), &f.active, disabled) })
				})
				label(c, "留空跟随服务启动参数。调低并发不会中断已开始的任务。").LineHeight(1.5)
				ui.Row(c).Gap(10).MarginTop(6).Children(func() {
					button(c, "恢复默认", nil, false).Disabled(disabled).OnClick(func() { a.config = settingsForm{} })
					button(c, "保存设置", check, true).Disabled(disabled).Grow(1).OnClick(a.saveSettings)
				})
			})
			card(c).Padding(18).Gap(9).Children(func() {
				ui.Row(c).Gap(7).Children(func() { heading(c, "存储与外观", libraryIcon) })
				for _, item := range []struct{ title, path string }{{"下载目录", cfg.Downloads}, {"整理目录", cfg.Library}} {
					if item.path == "" {
						continue
					}
					label(c, item.title)
					ui.Text(c, item.path).FontSize(13).LineHeight(1.45).Background(p.well).Radius(8).Padding(10)
				}
				label(c, "路径由服务端指定。飞牛版使用应用共享目录，整理按单番开启。").LineHeight(1.55)
				ui.Divider(c).MarginY(4)
				old := a.dark
				ui.Checkbox(c, &a.dark, "深色模式 · 仅此设备")
				if old != a.dark {
					rememberDark(a.dark)
				}
			})
			if !a.web {
				card(c).Padding(18).Gap(9).Children(func() {
					ui.Row(c).Gap(7).Children(func() { heading(c, "连接设置", serverIcon) })
					field(c, "NAS 服务地址", "http://192.168.1.10:7890", &a.serverInput, locked)
					field(c, "admin 密码", "仅本机免密服务可留空", &a.password, locked).Password().OnSubmit(a.connect)
					label(c, "密码仅在本次运行中使用。HTTP 不加密，请在可信网络内连接，或使用 HTTPS。").LineHeight(1.6)
					button(c, "测试并连接", serverIcon, true).Disabled(locked).OnClick(a.connect)
				})
			}
		})
	})
}
