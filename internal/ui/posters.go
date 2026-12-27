package ui

import (
	"bytes"
	"image/jpeg"
	"unicode/utf8"

	"autoanime/internal/model"
	"github.com/egoist/mygo/ui"
)

// Thumbnails travel through the same authenticated client as the catalog,
// not through a third-party URL carrying NAS credentials. Bound both the
// resident set and in-flight work, including on WASM.
type posterCache struct {
	images map[string]ui.ImageSource
	order  []string
	active int
}

func (a *App) cover(key string) ui.ImageSource {
	cache := &a.posters
	if cache.images == nil {
		cache.images = make(map[string]ui.ImageSource)
	}
	src, exists := cache.images[key]
	if exists || key == "" || a.api == nil || a.update == nil || cache.active >= 4 {
		return src
	}
	api := a.api
	cache.images[key] = nil
	cache.active++
	go func() {
		data, err := api.Cover(a.ctx, key)
		var image ui.ImageSource
		if err == nil {
			if cfg, err := jpeg.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width <= 640 && cfg.Height <= 960 {
				image, _ = ui.DecodeImage(data)
			}
		}
		a.update(func() {
			if a.ctx.Err() != nil || api != a.api {
				return
			}
			cache.active--
			cache.images[key] = image
			cache.order = append(cache.order, key)
			if len(cache.order) > 60 {
				delete(cache.images, cache.order[0])
				cache.order = cache.order[1:]
			}
		})
	}()
	return nil
}

// Blank or unavailable art gets a stable, locally generated cover instead
// of a broken thumbnail. The poster wall and small queue icons share it.
func (a *App) poster(c *ui.Context, key, name string, w, h float32) {
	var el ui.Element
	if src := a.cover(key); src != nil {
		el = ui.Image(c, src).Fit(ui.Cover)
	} else {
		seed, _ := utf8.DecodeRuneInString(name)
		pairs := [...][2]string{{"#ADC4FC", "#6764BA"}, {"#FFCA9E", "#BE6F95"}, {"#8DD8D9", "#415C9B"}, {"#DCC1FF", "#835CBD"}, {"#F4A6C0", "#A04C79"}}
		pair := pairs[int(seed)%len(pairs)]
		el = ui.Box(c).Gradient(ui.Hex(pair[0]), ui.Hex(pair[1]), 145).Center().Children(func() {
			ui.Icon(c, filmIcon).FontSize(min(42, h*.38)).TextColor(ui.RGBA(255, 255, 255, .72))
		})
	}
	el.Height(h)
	if w > 0 {
		el.Width(w).Shrink(0).Radius(min(w*.2, 10))
	} else {
		el.FillWidth()
	}
}

type coverInfo struct {
	title, subtitle, key, tag, action string
	color                             ui.Color
	progress                          float32
}

func (a *App) coverTile(c *ui.Context, info coverInfo, h float32, onPick func()) {
	b := ui.ButtonBase(c).Column().AlignItems(ui.Stretch).Height(h).Radius(13).Clip().Label(info.action).Tooltip(info.title).Cursor(ui.CursorPointer).Disabled(a.busy != "")
	hover := b.Hovered()
	b.OnClick(onPick).Children(func() {
		a.poster(c, info.key, info.title, 0, h)
		ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(h*.58).Gradient(ui.RGBA(12, 10, 30, 0), ui.RGBA(10, 9, 28, .96), 180)
		if info.tag != "" {
			ui.Row(c).Absolute().Top(9).Left(9).Gap(5).Padding(4, 8).Background(ui.RGBA(19, 17, 37, .79)).Radius(7).Children(func() {
				if info.color != (ui.Color{}) {
					dot(c, info.color)
				}
				ui.Text(c, info.tag).TextColor(white).FontSize(11).FontWeight(620).SingleLine()
			})
		}
		ui.Column(c).Absolute().Bottom(11).Left(11).Right(10).Gap(5).Children(func() {
			ui.Text(c, info.title).TextColor(white).FontWeight(670).FontSize(14).LineHeight(1.35).MaxLines(2)
			if info.subtitle != "" {
				ui.Text(c, info.subtitle).TextColor(ui.RGBA(255, 255, 255, .87)).SingleLine().FontSize(11).FontWeight(530)
			}
		})
		if info.progress > 0 {
			ui.Box(c).Absolute().Bottom(0).Left(0).Right(0).Height(4).Background(ui.RGBA(255, 255, 255, .18)).Children(func() { ui.Box(c).WidthPercent(min(info.progress, 100)).Height(4).Background(ui.Hex("#9F86FF")) })
		}
		if hover {
			ui.Box(c).Absolute().Top(0).Bottom(0).Left(0).Right(0).Background(ui.RGBA(16, 14, 38, .21)).Center().Children(func() {
				ui.Box(c).Size(38, 38).Radius(19).Background(colors(c).solid).Center().Children(func() { ui.Icon(c, forwardIcon).FontSize(21).TextColor(white) })
			})
		}
	})
}

func gridSize(width float32) (int, float32) {
	columns := max(2, min(8, int((width+12)/169)))
	return columns, min(290, (width-float32(columns-1)*14)/float32(columns)*1.42)
}

func (a *App) catalogTile(c *ui.Context, show model.MikanOption, h float32, following bool) {
	info := coverInfo{title: show.Name, key: show.Cover, action: "选择版本"}
	if following {
		info.tag = "已订阅"
		info.color = ui.Hex("#65E5B6")
	}
	a.coverTile(c, info, h, func() {
		if a.page == home {
			a.navigate(calendar)
			a.day = show.Day
		}
		a.loadMikanGroups(show)
	})
}

func (a *App) followed() map[string]bool {
	keys := map[string]bool{}
	for _, s := range a.state.Subscriptions {
		if s.Rule.Cover != "" {
			keys[s.Rule.Cover] = true
		}
	}
	return keys
}
