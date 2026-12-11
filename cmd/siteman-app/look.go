package main

import (
	_ "embed"
	"image/color"
	"reflect"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// siteTheme is Blacksmith's dark look: near-black panels with the brand
// gold as the one accent. Fyne's own font is already Inter, the brand font.
type siteTheme struct{}

//go:embed bsa-logo.svg
var logoSVG []byte

//go:embed icons/php.svg
var phpSVG []byte

//go:embed icons/sliders.svg
var slidersSVG []byte

// Menu icons drawn for SiteMan; themed, so they take the menu's text color.
var (
	phpIcon     = fyne.NewStaticResource("php.svg", phpSVG) // drawn white: Fyne only recolors fills
	slidersIcon = theme.NewThemedResource(fyne.NewStaticResource("sliders.svg", slidersSVG))
)

//go:embed icon.png
var iconPNG []byte

// appIcon is SiteMan's window/taskbar icon. The .exe carries the same icon as resource GLFW_ICON
// (rsrc_windows_amd64.syso), which GLFW also uses as the window class icon.
var appIcon = fyne.NewStaticResource("icon.png", iconPNG)

// logo is the white Blacksmith wordmark for the sidebar.
var logo = fyne.NewStaticResource("bsa-logo.svg", logoSVG)

var (
	colBackground = color.NRGBA{0x12, 0x13, 0x14, 0xff}
	colPanel      = color.NRGBA{0x1b, 0x1d, 0x1e, 0xff} // brand near-black
	colBorder     = color.NRGBA{0x2e, 0x31, 0x33, 0xff}
	colGold       = color.NRGBA{0xa6, 0x82, 0x54, 0xff} // brand gold, for filled buttons
	colAccent     = color.NRGBA{0xc9, 0xa4, 0x6e, 0xff} // brand gold on dark, for text and focus
	colMuted      = color.NRGBA{0xa0, 0xa2, 0xa4, 0xff}
	colGood       = color.NRGBA{0x48, 0xca, 0xb6, 0xff} // brand teal on dark
	colBad        = color.NRGBA{0xdd, 0x54, 0x86, 0xff} // brand rose on dark
)

// tint is c at the given alpha, for badge and selection backgrounds.
func tint(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

func (siteTheme) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	switch n {
	case theme.ColorNameBackground:
		return colBackground
	case theme.ColorNamePrimary:
		return colGold
	case theme.ColorNameFocus, theme.ColorNameHyperlink:
		return colAccent
	case theme.ColorNameInputBackground, theme.ColorNameButton, theme.ColorNameMenuBackground, theme.ColorNameOverlayBackground:
		return colPanel
	case theme.ColorNameInputBorder:
		return color.NRGBA{0x9a, 0x9a, 0xa2, 0xff} // check boxes and fields: visible on the dark panels
	case theme.ColorNameSeparator:
		return colBorder
	case theme.ColorNameDisabled, theme.ColorNamePlaceHolder:
		return colMuted
	case theme.ColorNameSelection:
		return tint(colGold, 0x66)
	}
	return theme.DefaultTheme().Color(n, theme.VariantDark)
}

func (siteTheme) Font(s fyne.TextStyle) fyne.Resource     { return theme.DefaultTheme().Font(s) }
func (siteTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return theme.DefaultTheme().Icon(n) }
func (siteTheme) Size(n fyne.ThemeSizeName) float32 {
	if n == theme.SizeNameHeadingText {
		return 22
	}
	return theme.DefaultTheme().Size(n)
}

// pageLayout is a page: a big title, a muted subtitle, then sections, with
// an optional control at the top right.
func pageLayout(title, subtitle string, topRight fyne.CanvasObject, body ...fyne.CanvasObject) fyne.CanvasObject {
	head := widget.NewRichText(&widget.TextSegment{Text: title, Style: widget.RichTextStyleHeading})
	var top fyne.CanvasObject = head
	if topRight != nil {
		top = container.NewBorder(nil, nil, nil, container.NewVBox(topRight), head)
	}
	items := []fyne.CanvasObject{top}
	if subtitle != "" {
		items = append(items, muted(subtitle))
	}
	items = append(items, body...)
	return container.NewVScroll(container.NewPadded(container.NewVBox(items...)))
}

// section is a heading over a group.
func section(title string, objs ...fyne.CanvasObject) fyne.CanvasObject {
	h := widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	return container.NewVBox(h, group(objs...))
}

// group draws rows in a rounded panel with separators.
func group(rows ...fyne.CanvasObject) fyne.CanvasObject {
	var items []fyne.CanvasObject
	for i, r := range rows {
		if i > 0 {
			items = append(items, widget.NewSeparator())
		}
		items = append(items, r)
	}
	bg := canvas.NewRectangle(colPanel)
	bg.StrokeColor = colBorder
	bg.StrokeWidth = 1
	bg.CornerRadius = 8
	return container.NewStack(bg, container.NewPadded(container.NewVBox(items...)))
}

// panel draws one object filling a rounded panel (for splits).
func panel(o fyne.CanvasObject) fyne.CanvasObject {
	bg := canvas.NewRectangle(colPanel)
	bg.StrokeColor = colBorder
	bg.StrokeWidth = 1
	bg.CornerRadius = 8
	return container.NewStack(bg, container.NewPadded(o))
}

// row is a label (and optional detail line) with controls on the right.
func row(title, detail string, right ...fyne.CanvasObject) fyne.CanvasObject {
	left := container.NewVBox(widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
	if detail != "" {
		left.Add(note(detail))
	}
	// A nil button (an optional action left out) would crash the layout.
	var objs []fyne.CanvasObject
	for _, r := range right {
		if r != nil && !isNilObject(r) {
			objs = append(objs, r)
		}
	}
	return container.NewBorder(nil, nil, left, container.NewHBox(objs...))
}

// isNilObject catches a typed nil (a nil *widget.Button in an interface).
func isNilObject(o fyne.CanvasObject) bool {
	v := reflect.ValueOf(o)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// kv is a plain "label    value" row.
func kv(label string, value fyne.CanvasObject) fyne.CanvasObject {
	return container.NewBorder(nil, nil, widget.NewLabel(label), nil, container.NewHBox(layout.NewSpacer(), value))
}

// note is a one-line muted label (no wrapping, so it keeps its width in rows).
func note(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Importance = widget.LowImportance
	return l
}

func muted(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	l.Importance = widget.LowImportance
	return l
}

// badge is a small coloured tag such as "Default".
func badge(text string, c color.Color) fyne.CanvasObject {
	t := canvas.NewText(text, c)
	t.TextSize = 11
	t.TextStyle = fyne.TextStyle{Bold: true}
	bg := canvas.NewRectangle(tint(colAccent, 0x2e))
	if c == colBad {
		bg.FillColor = tint(colBad, 0x2e)
	}
	bg.CornerRadius = 4
	return container.NewStack(bg, container.NewPadded(t))
}

// dot is a status light.
func dot(ok bool) fyne.CanvasObject {
	c := canvas.NewCircle(colMuted)
	if ok {
		c.FillColor = colGood
	}
	// Centred in its row, so it lines up with the label next to it.
	return container.NewCenter(container.NewGridWrap(fyne.NewSize(10, 10), c))
}

// code is a monospace block with a Copy button.
func (u *ui) code(text string) fyne.CanvasObject {
	t := widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
	cp := widget.NewButtonWithIcon("Copy", theme.ContentCopyIcon(), func() { u.app.Clipboard().SetContent(text) })
	bg := canvas.NewRectangle(colBackground)
	bg.CornerRadius = 6
	return container.NewStack(bg, container.NewPadded(container.NewBorder(nil, nil, nil, container.NewVBox(cp), t)))
}

// notConnected is shown on pages that need the daemon.
func (u *ui) notConnected(title string) fyne.CanvasObject {
	msg := u.connErr
	if msg == "" {
		msg = "Connecting to SiteMan in WSL..."
	}
	var action fyne.CanvasObject
	if u.stopped {
		action = u.onOffButton()
	} else {
		setup := widget.NewButton("Open Setup", func() { u.nav.Select(u.pageIndex("Setup")) })
		setup.Importance = widget.HighImportance
		action = setup
	}
	l := widget.NewLabel(msg)
	l.Wrapping = fyne.TextWrapWord
	return pageLayout(title, "", nil, group(container.NewVBox(l, container.NewHBox(action))))
}

// brandHeader is the top of the sidebar: the Blacksmith wordmark, the app's
// name under it and a short gold rule, aligned with the menu below.
func brandHeader() fyne.CanvasObject {
	mark := canvas.NewImageFromResource(logo)
	mark.FillMode = canvas.ImageFillContain
	markBox := container.NewGridWrap(fyne.NewSize(118, 13), mark) // the wordmark is 9.5:1

	name := canvas.NewText("SiteMan", theme.Color(theme.ColorNameForeground))
	name.TextSize = 24
	name.TextStyle = fyne.TextStyle{Bold: true}

	tag := canvas.NewText("Local sites in WSL", colMuted)
	tag.TextSize = 11

	rule := canvas.NewRectangle(colAccent)
	ruleBox := container.NewGridWrap(fyne.NewSize(28, 2), rule)

	gap := func(h float32) fyne.CanvasObject {
		r := canvas.NewRectangle(color.Transparent)
		r.SetMinSize(fyne.NewSize(1, h))
		return r
	}
	stack := container.NewVBox(gap(8), container.NewHBox(markBox), gap(2), name, tag, gap(6), container.NewHBox(ruleBox), gap(10))
	inset := canvas.NewRectangle(color.Transparent)
	inset.SetMinSize(fyne.NewSize(10, 1))
	return container.NewBorder(nil, widget.NewSeparator(), inset, nil, stack)
}

// dotSpace takes a dot's width, to indent a line under a dotted title.
func dotSpace() fyne.CanvasObject {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(10, 1))
	return r
}

// shorten cuts s to n characters with an ellipsis, for one-line details
// that would otherwise widen the window.
func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
