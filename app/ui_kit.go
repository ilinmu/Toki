package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The geometry of the shell, in DIPs, as the prototype lays it out.
const (
	titlebarHeight  float32 = 48
	sidebarWidth    float32 = 240
	inspectorWidth  float32 = 272
	statusbarHeight float32 = 28
	controlCompact  float32 = 28
	controlRegular  float32 = 32
)

// glyph draws one icon of the set in a color and at a size.
func glyph(ic *ui.SVG, size float32, col s.Color) ui.Element {
	if ic == nil {
		return ui.Box()
	}
	return ui.Icon(ic).Style(s.FontSize(size), s.TextColor(col))
}

// glyphDyn draws an icon whose SVG and color follow reactive functions.
func glyphDyn(ic func() *ui.SVG, size float32, col func() s.Color) ui.Element {
	return ui.Icon(ic).Style(s.FontSize(size), s.TextColor(col))
}

// iconButton is a 28px square holding one icon: transparent until the pointer
// rests on it, then it takes the hover fill and the stronger text. on keeps it
// filled, as a toggle that is on does.
func (a *app) iconButton(ic *ui.SVG, tip string, on func() bool) ui.Element {
	return a.iconButtonPill(ic, tip, on, nil)
}

func (a *app) iconButtonPill(ic *ui.SVG, tip string, on, pillCovered func() bool) ui.Element {
	isOn := func() bool { return on != nil && on() }
	isCovered := func() bool { return pillCovered != nil && pillCovered() }
	b := ui.ButtonBase().Group().Style(
		s.Width(controlCompact), s.Height(controlCompact), s.Radius(6), s.Padding(0),
		s.Background(func() s.Color {
			if isOn() && !isCovered() {
				return tok.selected
			}
			return s.Transparent
		}),
		s.Hover(s.Background(tok.hover)),
		s.FocusVisible(s.Background(tok.hover)),
	).Label(tip).Tooltip(tip)
	return b.Children(func() {
		ui.Icon(ic).Style(
			s.FontSize(16),
			s.TextColor(func() s.Color {
				if isOn() {
					return tok.textPrimary
				}
				return tok.textSecondary
			}),
			s.GroupHover(s.TextColor(tok.textPrimary)),
			s.GroupFocusWithin(s.TextColor(tok.textPrimary)),
		)
	})
}

// iconButtonTint is an icon button whose icon is filled with a color, as a
// favorite or a rating is.
func (a *app) iconButtonTint(ic func() *ui.SVG, tip func() string, col func() s.Color) ui.Element {
	b := ui.ButtonBase().Style(
		s.Width(controlCompact), s.Height(controlCompact), s.Radius(6), s.Padding(0),
		s.Background(s.Transparent),
		s.Hover(s.Background(tok.hover)),
		s.FocusVisible(s.Background(tok.hover)),
	).Label(tip).Tooltip(tip)
	return b.Children(func() {
		ui.Icon(ic).Style(s.FontSize(16), s.TextColor(col))
	})
}

// actionButton is a regular control with an icon and a label: the secondary
// button of the prototype.
func (a *app) actionButton(label string, ic *ui.SVG) ui.Element {
	b := ui.ButtonBase().Style(
		s.Height(controlRegular), s.Padding(0, 10), s.Gap(6), s.Radius(6),
		s.BorderWidth(1), s.BorderColor(tok.borderStrong),
		s.Background(tok.elevated),
		s.Hover(s.Background(tok.hover)),
		s.FocusVisible(s.Background(tok.hover)),
	).Label(label)
	return b.Children(func() {
		if ic != nil {
			glyph(ic, 15, tok.textSecondary)
		}
		ui.Text(label).Style(s.FontSize(13), s.TextColor(tok.textPrimary))
	})
}

// actionButtonDyn is an actionButton whose label follows a reactive function.
func (a *app) actionButtonDyn(label func() string, ic *ui.SVG) ui.Element {
	b := ui.ButtonBase().Style(
		s.Height(controlRegular), s.Padding(0, 10), s.Gap(6), s.Radius(6),
		s.BorderWidth(1), s.BorderColor(tok.borderStrong),
		s.Background(tok.elevated),
		s.Hover(s.Background(tok.hover)),
		s.FocusVisible(s.Background(tok.hover)),
	).Label(label)
	return b.Children(func() {
		if ic != nil {
			glyph(ic, 15, tok.textSecondary)
		}
		ui.Text(label).Style(s.FontSize(13), s.TextColor(tok.textPrimary))
	})
}

// primaryAction is the one button of a view that is filled with the accent.
func (a *app) primaryAction(label string, ic *ui.SVG) ui.Element {
	b := ui.ButtonBase().Style(
		s.Height(controlRegular), s.Padding(0, 12), s.Gap(6), s.Radius(6),
		s.Background(tok.accent),
		s.Hover(s.Background(tok.accentHover)),
	).Label(label)
	return b.Children(func() {
		if ic != nil {
			glyph(ic, 15, tok.accentContrast)
		}
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(tok.accentContrast))
	})
}

// quietButton is a borderless button, for a row of actions in a panel.
func (a *app) quietButton(label string, ic *ui.SVG) ui.Element {
	b := ui.ButtonBase().Style(
		s.Height(controlCompact), s.Padding(0, 8), s.Gap(6), s.Radius(6),
		s.Background(s.Transparent),
		s.Hover(s.Background(tok.hover)),
		s.FocusVisible(s.Background(tok.hover)),
	).Label(label)
	return b.Children(func() {
		if ic != nil {
			glyph(ic, 14, tok.textSecondary)
		}
		ui.Text(label).Style(s.FontSize(12), s.TextColor(tok.textSecondary))
	})
}

// chip is a filter of the toolbar: transparent until chosen, then outlined
// with the accent and filled as a selection is.
func (a *app) chip(label string, on func() bool) ui.Element {
	return a.chipPill(label, on, nil)
}

func (a *app) chipPill(label string, on, pillCovered func() bool) ui.Element {
	isOn := func() bool { return on != nil && on() }
	isCovered := func() bool { return pillCovered != nil && pillCovered() }
	b := ui.ButtonBase().Group().Style(
		s.Height(controlCompact), s.Padding(0, 8), s.Radius(6),
		s.BorderWidth(1),
		s.BorderColor(func() s.Color {
			if isOn() {
				if isCovered() {
					return s.Transparent
				}
				return tok.accent
			}
			return tok.borderSubtle
		}),
		s.Background(func() s.Color {
			if isOn() && !isCovered() {
				return tok.selected
			}
			return s.Transparent
		}),
		s.When(func() bool { return !isOn() }, s.Hover(s.Background(tok.hover))),
	).Label(label)
	return b.Children(func() {
		ui.Text(label).Style(
			s.FontSize(13),
			s.TextColor(func() s.Color {
				if isOn() {
					return tok.textPrimary
				}
				return tok.textSecondary
			}),
			s.GroupHover(s.TextColor(tok.textPrimary)),
		)
	})
}

// navButtonPill is a row of the sidebar: icon, name and count.
func (a *app) navButtonPill(label string, ic *ui.SVG, count func() int, on, pillCovered func() bool) ui.Element {
	isOn := func() bool { return on != nil && on() }
	isCovered := func() bool { return pillCovered != nil && pillCovered() }
	b := ui.ButtonBase().Group().Style(
		s.Height(controlRegular), s.Padding(0, 8), s.Gap(8), s.Radius(6),
		s.Background(func() s.Color {
			if isOn() && !isCovered() {
				return tok.selected
			}
			return s.Transparent
		}),
		s.When(func() bool { return !isOn() }, s.Hover(s.Background(tok.hover))),
	).Label(label)
	return b.Children(func() {
		ui.Icon(ic).Style(
			s.FontSize(16),
			s.TextColor(func() s.Color {
				if isOn() {
					return tok.textPrimary
				}
				return tok.textSecondary
			}),
			s.GroupHover(s.TextColor(tok.textPrimary)),
		)
		ui.Text(label).Style(
			s.FontSize(13), s.Grow(1), s.SingleLine(true),
			s.TextColor(func() s.Color {
				if isOn() {
					return tok.textPrimary
				}
				return tok.textSecondary
			}),
			s.GroupHover(s.TextColor(tok.textPrimary)),
		)
		if count != nil {
			ui.Show(func() bool { return count() >= 0 }, func() {
				ui.Text(func() string { return itoa(count()) }).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
			})
		}
	})
}

// albumButtonPill is a row of the sidebar's album list: a tint dot, the name and
// how many photos it holds.
func (a *app) albumButtonPill(name string, tint string, count func() int, on, pillCovered func() bool) ui.Element {
	isOn := func() bool { return on != nil && on() }
	isCovered := func() bool { return pillCovered != nil && pillCovered() }
	b := ui.ButtonBase().Group().Style(
		s.Height(controlRegular), s.Padding(0, 8), s.Gap(8), s.Radius(6),
		s.Background(func() s.Color {
			if isOn() && !isCovered() {
				return tok.selected
			}
			return s.Transparent
		}),
		s.When(func() bool { return !isOn() }, s.Hover(s.Background(tok.hover))),
	).Label(name)
	b.Children(func() {
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(tok.tint(tint)), s.NoShrink(true))
		ui.Text(name).Style(
			s.FontSize(13), s.Grow(1), s.SingleLine(true),
			s.TextColor(func() s.Color {
				if isOn() {
					return tok.textPrimary
				}
				return tok.textSecondary
			}),
			s.GroupHover(s.TextColor(tok.textPrimary)),
		)
		ui.Text(func() string { return itoa(count()) }).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
	})
	return b
}

// sectionLabel is the small heading over a group of sidebar rows.
func (a *app) sectionLabel(label string) {
	ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(tok.textSecondary), s.Padding(0, 8))
}

// ratingRow draws the five stars that rate a photo; a second click on the star
// that is set clears the rating.
func (a *app) ratingRow(ph *Photo, size float32) {
	if size <= 0 {
		size = 16
	}
	ui.Row().Style(s.Gap(0), s.Align(s.Center)).Children(func() {
		for n := 1; n <= 5; n++ {
			n := n
			isOn := func() bool {
				_ = a.libRev.Get()
				return ph.Stars >= n
			}
			b := ui.ButtonBase().Group().Style(
				s.Width(controlCompact), s.Height(controlCompact), s.Padding(0), s.Radius(4),
				s.Background(s.Transparent),
				s.Hover(s.Background(tok.hover)),
			).Label(itoa(n) + " 星").Tooltip(itoa(n) + " 星")
			b.Children(func() {
				ui.Icon(func() *ui.SVG {
					if isOn() {
						return icons.starFilled
					}
					return icons.star
				}).Style(
					s.FontSize(size),
					s.TextColor(func() s.Color {
						if isOn() {
							return tok.rating
						}
						return tok.textDisabled
					}),
					s.When(func() bool { return !isOn() }, s.GroupHover(s.TextColor(tok.textSecondary))),
				)
			})
			b.OnClick(func() {
				if ph.Stars == n {
					ph.Stars = 0
				} else {
					ph.Stars = n
				}
				a.save()
			})
		}
	})
}

// infoRow is one line of the inspector's metadata grid: a label and its value
// over a hairline.
func (a *app) infoRow(label string, value func() string) {
	ui.Row().Style(s.Gap(8), s.Padding(6, 0), s.Align(s.Start)).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(tok.textSecondary), s.Width(64), s.NoShrink(true))
		ui.Text(value).Style(s.FontSize(12), s.TextColor(tok.textPrimary), s.Grow(1))
	})
	ui.Box().Style(s.Height(1), s.Background(tok.borderSubtle))
}

// infoRowStatic is an infoRow whose value does not change for the mounted photo.
func (a *app) infoRowStatic(label, value string) {
	ui.Row().Style(s.Gap(8), s.Padding(6, 0), s.Align(s.Start)).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(tok.textSecondary), s.Width(64), s.NoShrink(true))
		ui.Text(value).Style(s.FontSize(12), s.TextColor(tok.textPrimary), s.Grow(1))
	})
	ui.Box().Style(s.Height(1), s.Background(tok.borderSubtle))
}

// inspectorHeading is the title of a section of the inspector.
func (a *app) inspectorHeading(label string) {
	ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(tok.textSecondary))
}

// cardChip is a tag in a list of tags, removable when a photo is chosen.
func (a *app) cardChip(label string, removable bool) ui.Element {
	b := ui.ButtonBase().Style(
		s.Height(24), s.Padding(0, 8), s.Gap(4), s.Radius(4),
		s.BorderWidth(1), s.BorderColor(tok.borderSubtle),
		s.Background(tok.elevated),
		s.Hover(s.BorderColor(tok.borderStrong), s.Background(tok.hover)),
	).Label(label)
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(tok.textPrimary))
		if removable {
			glyph(icons.x, 11, tok.textDisabled)
		}
	})
	return b
}

// hairline is the 1px rule the panels are separated with.
func (a *app) hairline(vertical bool) {
	if vertical {
		ui.Box().Style(s.Width(1), s.Background(tok.borderSubtle), s.NoShrink(true))
		return
	}
	ui.Box().Style(s.Height(1), s.Background(tok.borderSubtle))
}
