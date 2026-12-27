package ui

import "github.com/egoist/mygo/ui"

// One immutable palette per appearance. Different native windows and tests
// can render concurrently without changing each other's theme.
type palette struct {
	theme                                                                 *ui.Theme
	ink, muted, line, surface, canvas, well                               ui.Color
	accent, tint, solid, green, mint, red, blush, amber, cream, cyan, sky ui.Color
}

var (
	white = ui.Hex("#FFFFFF")
	light = appearance(false)
	night = appearance(true)
)

func appearance(dark bool) *palette {
	h := ui.Hex
	p := &palette{
		theme: ui.LightTheme(), ink: h("#242239"), muted: h("#73768D"), line: h("#E7E7F0"), surface: white, canvas: h("#F5F6FB"), well: h("#F3F4FA"),
		accent: h("#6645D7"), tint: h("#EEEAFE"), solid: h("#6B4AE2"), green: h("#098663"), mint: h("#DBF7EE"), red: h("#C43C57"), blush: h("#FFEBF0"), amber: h("#AB6211"), cream: h("#FFF2D9"), cyan: h("#1977C8"), sky: h("#E3F2FF"),
	}
	if dark {
		p = &palette{theme: ui.DarkTheme(), ink: h("#F1F0FC"), muted: h("#A3A6BE"), line: h("#343448"), surface: h("#222233"), canvas: h("#151521"), well: h("#2B2B41"),
			accent: h("#BAA9FF"), tint: h("#3A305E"), solid: h("#7350DD"), green: h("#69DDB5"), mint: h("#193C39"), red: h("#FF859D"), blush: h("#482737"), amber: h("#FFC16D"), cream: h("#463421"), cyan: h("#7CC4FA"), sky: h("#233954")}
	}
	t := p.theme.WithAccent(p.solid)
	p.theme = t
	t.Background, t.Surface, t.SurfaceHover, t.SurfacePressed = p.canvas, p.surface, p.well, p.tint
	t.Text, t.TextMuted, t.Border, t.Focus = p.ink, p.muted, p.line, p.accent
	t.Radius, t.FontSize, t.Danger, t.InactiveAccent = 9, 14, p.red, p.solid
	return p
}

func colors(c *ui.Context) *palette {
	if c.Theme().Dark {
		return night
	}
	return light
}

func card(c *ui.Context) ui.Element {
	p := colors(c)
	return ui.Column(c).Background(p.surface).Border(1, p.line).Radius(16).Shadow(0, 3, 11, 0, ui.RGBA(27, 24, 66, .032))
}
func label(c *ui.Context, text string) ui.Element {
	return ui.Text(c, text).FontSize(13).TextColor(colors(c).muted)
}
func badge(c *ui.Context, text string, fg, bg ui.Color) {
	ui.Text(c, text).SingleLine().FontSize(12).FontWeight(600).TextColor(fg).Background(bg).Radius(7).Padding(4, 8).Shrink(0)
}
func dot(c *ui.Context, color ui.Color) { ui.Box(c).Size(7, 7).Radius(4).Background(color).Shrink(0) }
func button(c *ui.Context, title string, icon *ui.SVG, primary bool) ui.Element {
	p := colors(c)
	b := ui.ButtonBase(c).Label(title).Radius(10).Gap(6).PaddingX(13).Height(36).FontWeight(600).FontSize(13).Cursor(ui.CursorPointer)
	if primary {
		b.Background(p.solid).TextColor(white)
		if b.Hovered() {
			b.Background(ui.Hex("#5935C8"))
		}
		if b.Pressed() {
			b.Background(ui.Hex("#4B2BAA"))
		}
	} else {
		b.Background(p.surface).Border(1, p.line).TextColor(p.ink)
		if b.Hovered() {
			b.Background(p.well).TextColor(p.accent)
		}
		if b.Pressed() {
			b.Background(p.tint)
		}
	}
	return b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(17)
		}
		ui.Text(c, title).SingleLine()
	})
}
func symbol(c *ui.Context, title string, icon *ui.SVG) ui.Element {
	p := colors(c)
	b := ui.ButtonBase(c).Label(title).Tooltip(title).Size(35, 35).Radius(10).Cursor(ui.CursorPointer).TextColor(p.muted)
	if b.Hovered() {
		b.Background(p.tint).TextColor(p.accent)
	}
	return b.Children(func() { ui.Icon(c, icon).FontSize(19) })
}
func textAction(c *ui.Context, title string, action func()) ui.Element {
	p := colors(c)
	b := ui.ButtonBase(c).Label(title).Height(32).Gap(3).Radius(8).TextColor(p.accent).Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Background(p.tint)
	}
	return b.OnClick(action).Children(func() { ui.Text(c, title).FontSize(13).FontWeight(600); ui.Icon(c, forwardIcon).FontSize(15) })
}
func heading(c *ui.Context, title string, icon *ui.SVG) {
	if icon != nil {
		ui.Icon(c, icon).FontSize(18).TextColor(colors(c).accent)
	}
	ui.Text(c, title).FontSize(16).FontWeight(680).SingleLine()
}
func segments(c *ui.Context, titles []string, value int, stretch bool, pick func(int)) {
	p := colors(c)
	tab := ui.Row(c).Gap(2).Radius(11).Background(p.well).Padding(3)
	if stretch {
		tab.FillWidth()
	}
	tab.Children(func() {
		for i, title := range titles {
			b := ui.ButtonBase(c).Label(title).Height(32).Radius(8).TextColor(p.muted).PaddingX(14).Cursor(ui.CursorPointer)
			if stretch {
				b.Grow(1).PaddingX(3)
			}
			if value == i {
				b.Background(p.surface).TextColor(p.accent).Shadow(0, 1, 4, 0, ui.RGBA(20, 20, 60, .10))
			} else if b.Hovered() {
				b.TextColor(p.ink)
			}
			b.OnClick(func() { pick(i) }).Children(func() { ui.Text(c, title).FontSize(13).FontWeight(600).SingleLine() })
		}
	})
}
func track(c *ui.Context, pct float32, fg, bg ui.Color) {
	ui.Box(c).Height(5).Radius(3).Background(bg).Children(func() {
		if pct > 0 {
			ui.Box(c).WidthPercent(min(pct, 100)).Height(5).Radius(3).Background(fg)
		}
	})
}
