package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// palette holds the design tokens of the native UI. They are the tokens of
// the OpenDesign prototype (NATIVE_UI_SPEC.md) turned into Go values: a cold
// ink-blue neutral, one accent for selection and focus, and four colors that
// only ever mean one thing each.
type palette struct {
	dark bool

	stage    s.Color // the picture stage, behind the grid
	chrome   s.Color // title bar, sidebar, inspector
	elevated s.Color // popovers, fields, cards over the stage
	hover    s.Color
	selected s.Color

	borderSubtle s.Color
	borderStrong s.Color

	textPrimary   s.Color
	textSecondary s.Color
	textDisabled  s.Color

	accent         s.Color
	accentHover    s.Color
	accentContrast s.Color
	rating         s.Color
	favorite       s.Color
	success        s.Color
	danger         s.Color

	imageMat s.Color

	viewerBG     s.Color
	viewerChrome s.Color
	viewerLine   s.Color

	railBorder s.Color
	railTrack  s.Color
	railTick   s.Color
	railThumb  s.Color

	tints [6]s.Color
}

// albumTintNames are the six album tints, in the order new albums take them.
var albumTintNames = [6]string{"lake", "sage", "clay", "amber", "rose", "slate"}

// tok holds adaptive LightDark tokens that follow the window's theme at paint
// time without requiring reactive bindings on every styled element.
var tok = makeTokens()

func makeTokens() *palette {
	l := paletteFor(false)
	d := paletteFor(true)
	ld := s.LightDark
	var tints [6]s.Color
	for i := range tints {
		tints[i] = ld(l.tints[i], d.tints[i])
	}
	return &palette{
		stage:          ld(l.stage, d.stage),
		chrome:         ld(l.chrome, d.chrome),
		elevated:       ld(l.elevated, d.elevated),
		hover:          ld(l.hover, d.hover),
		selected:       ld(l.selected, d.selected),
		borderSubtle:   ld(l.borderSubtle, d.borderSubtle),
		borderStrong:   ld(l.borderStrong, d.borderStrong),
		textPrimary:    ld(l.textPrimary, d.textPrimary),
		textSecondary:  ld(l.textSecondary, d.textSecondary),
		textDisabled:   ld(l.textDisabled, d.textDisabled),
		accent:         ld(l.accent, d.accent),
		accentHover:    ld(l.accentHover, d.accentHover),
		accentContrast: ld(l.accentContrast, d.accentContrast),
		rating:         ld(l.rating, d.rating),
		favorite:       ld(l.favorite, d.favorite),
		success:        ld(l.success, d.success),
		danger:         ld(l.danger, d.danger),
		imageMat:       ld(l.imageMat, d.imageMat),
		viewerBG:       d.viewerBG,
		viewerChrome:   d.viewerChrome,
		viewerLine:     d.viewerLine,
		railBorder:     ld(l.railBorder, d.railBorder),
		railTrack:      ld(l.railTrack, d.railTrack),
		railTick:       ld(l.railTick, d.railTick),
		railThumb:      ld(l.railThumb, d.railThumb),
		tints:          tints,
	}
}

// paletteFor returns the design tokens of one appearance.
func paletteFor(dark bool) *palette {
	if dark {
		return &palette{
			dark:           true,
			stage:          s.Hex("#141a23"),
			chrome:         s.Hex("#1a212b"),
			elevated:       s.Hex("#222a36"),
			hover:          s.Hex("#29323f"),
			selected:       s.Hex("#303b4d"),
			borderSubtle:   s.Hex("#28313d"),
			borderStrong:   s.Hex("#414e60"),
			textPrimary:    s.Hex("#eef1f6"),
			textSecondary:  s.Hex("#a8b2c0"),
			textDisabled:   s.Hex("#6d7888"),
			accent:         s.Hex("#5b9bff"),
			accentHover:    s.Hex("#7cb0ff"),
			accentContrast: s.Hex("#0a1220"),
			rating:         s.Hex("#f1b24a"),
			favorite:       s.Hex("#f27a9b"),
			success:        s.Hex("#46c08a"),
			danger:         s.Hex("#ef5f67"),
			imageMat:       s.Hex("#10151c"),
			viewerBG:       s.Hex("#0c0c0c"),
			viewerChrome:   s.Hex("#171717"),
			viewerLine:     s.Hex("#2a2a2a"),
			railBorder:     s.RGBA(255, 255, 255, 0.18),
			railTrack:      s.RGBA(238, 241, 246, 0.27),
			railTick:       s.RGBA(238, 241, 246, 0.42),
			railThumb:      s.Hex("#eef1f6"),
			tints: [6]s.Color{
				s.Hex("#6fa8dc"), s.Hex("#7fb08a"), s.Hex("#d08a6a"),
				s.Hex("#d9b36a"), s.Hex("#c98a9a"), s.Hex("#8fa3b8"),
			},
		}
	}
	return &palette{
		dark:           false,
		stage:          s.Hex("#edf2f8"),
		chrome:         s.Hex("#ffffff"),
		elevated:       s.Hex("#ffffff"),
		hover:          s.Hex("#e5ecf4"),
		selected:       s.Hex("#d5e2f2"),
		borderSubtle:   s.Hex("#dde5ee"),
		borderStrong:   s.Hex("#bfcbda"),
		textPrimary:    s.Hex("#141a23"),
		textSecondary:  s.Hex("#55606e"),
		textDisabled:   s.Hex("#929eac"),
		accent:         s.Hex("#2f6fe4"),
		accentHover:    s.Hex("#235fc9"),
		accentContrast: s.Hex("#ffffff"),
		rating:         s.Hex("#b37418"),
		favorite:       s.Hex("#c33f63"),
		success:        s.Hex("#1b7f4f"),
		danger:         s.Hex("#d93a3f"),
		imageMat:       s.Hex("#e4eaf2"),
		viewerBG:       s.Hex("#0c0c0c"),
		viewerChrome:   s.Hex("#171717"),
		viewerLine:     s.Hex("#2a2a2a"),
		railBorder:     s.RGBA(20, 26, 35, 0.14),
		railTrack:      s.RGBA(20, 26, 35, 0.18),
		railTick:       s.RGBA(20, 26, 35, 0.32),
		railThumb:      s.Hex("#141a23"),
		tints: [6]s.Color{
			s.Hex("#3a78a8"), s.Hex("#4e7d58"), s.Hex("#a85f42"),
			s.Hex("#96702e"), s.Hex("#9c5568"), s.Hex("#5a7189"),
		},
	}
}

// theme turns the tokens into the theme the widgets draw with: the same
// colors, the prototype's 6px controls, 4px half-step spacing and 13px text.
func (p *palette) theme() *ui.Theme {
	var t *ui.Theme
	if p.dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	t.Dark = p.dark
	t.Background = p.stage
	t.Surface = p.chrome
	t.SurfaceHover = p.hover
	t.SurfacePressed = p.selected
	t.Border = p.borderSubtle
	t.Text = p.textPrimary
	t.TextMuted = p.textSecondary
	t.Accent = p.accent
	t.AccentHover = p.accentHover
	t.AccentPressed = p.accentHover
	t.AccentText = p.accentContrast
	// The accent keeps its place when the window is not the active one: the
	// prototype has no grayed-out look for a background window.
	t.InactiveAccent = p.accent
	t.Danger = p.danger
	t.Warning = p.rating
	t.Success = p.success
	t.Selection = p.selected
	t.Focus = p.accent
	t.FocusRingWidth = 2
	t.FocusRingOffset = 0
	t.Inverse = p.elevated
	t.InverseText = p.textPrimary
	t.Scrollbar = p.borderStrong
	t.ScrollbarWidth = 8
	t.Radius = 6
	t.Spacing = 4
	t.FontSize = 13
	t.TooltipDelay = 500 * time.Millisecond
	return t
}

// tint returns the color of a named album tint, or the first for a name the
// library does not know.
func (p *palette) tint(name string) s.Color {
	for i, n := range albumTintNames {
		if n == name {
			return p.tints[i]
		}
	}
	return p.tints[0]
}

// applyTheme registers the app's light and dark themes on the window and keeps
// explicit theme overrides synchronized with a.themeChoice.
func (a *app) applyTheme() {
	c := ui.Current()
	lightT := paletteFor(false).theme()
	darkT := paletteFor(true).theme()
	c.SetThemes(lightT, darkT)
	ui.Effect(func() {
		switch a.themeChoice.Get() {
		case "dark":
			c.SetTheme(darkT)
		case "light":
			c.SetTheme(lightT)
		default:
			c.SetTheme(nil)
		}
	})
}

// isDarkNow reports whether the window is currently dark, without subscribing.
func (a *app) isDarkNow() bool {
	switch a.themeChoice.Peek() {
	case "dark":
		return true
	case "light":
		return false
	}
	if a.ctx != nil {
		return ui.Untrack(func() bool { return a.ctx.Theme().Dark })
	}
	return a.systemDark
}

// toggleTheme switches between the dark and the light appearance, and
// remembers the choice.
func (a *app) toggleTheme() {
	if a.isDarkNow() {
		a.set.Theme = "light"
	} else {
		a.set.Theme = "dark"
	}
	a.themeChoice.Set(a.set.Theme)
	a.saveSettings()
}
