package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// siteTheme is a dark theme with a teal accent.
type siteTheme struct{}

var (
	colBackground = color.NRGBA{0x12, 0x18, 0x24, 0xff}
	colPanel      = color.NRGBA{0x1a, 0x21, 0x30, 0xff}
	colBorder     = color.NRGBA{0x2c, 0x35, 0x48, 0xff}
	colAccent     = color.NRGBA{0x17, 0x8f, 0x9e, 0xff}
	colMuted      = color.NRGBA{0x9a, 0xa4, 0xb5, 0xff}
	colGood       = color.NRGBA{0x22, 0xc5, 0x7e, 0xff}
	colBad        = color.NRGBA{0xef, 0x5b, 0x5b, 0xff}
)

func (siteTheme) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	switch n {
	case theme.ColorNameBackground:
		return colBackground
	case theme.ColorNamePrimary, theme.ColorNameFocus, theme.ColorNameHyperlink:
		return colAccent
	case theme.ColorNameInputBackground, theme.ColorNameButton, theme.ColorNameMenuBackground, theme.ColorNameOverlayBackground:
		return colPanel
	case theme.ColorNameSeparator, theme.ColorNameInputBorder:
		return colBorder
	case theme.ColorNameDisabled, theme.ColorNamePlaceHolder:
		return colMuted
	case theme.ColorNameSelection:
		return color.NRGBA{0x17, 0x8f, 0x9e, 0x55}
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
	return container.NewBorder(nil, nil, left, container.NewHBox(right...))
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
	bg := canvas.NewRectangle(color.NRGBA{0x17, 0x8f, 0x9e, 0x33})
	if c == colBad {
		bg.FillColor = color.NRGBA{0xef, 0x5b, 0x5b, 0x33}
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
	return container.NewGridWrap(fyne.NewSize(10, 10), c)
}

// code is a monospace block with a Copy button.
func (u *ui) code(text string) fyne.CanvasObject {
	t := widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
	cp := widget.NewButtonWithIcon("Copy", theme.ContentCopyIcon(), func() { u.app.Clipboard().SetContent(text) })
	bg := canvas.NewRectangle(color.NRGBA{0x0b, 0x10, 0x1a, 0xff})
	bg.CornerRadius = 6
	return container.NewStack(bg, container.NewPadded(container.NewBorder(nil, nil, nil, container.NewVBox(cp), t)))
}

// notConnected is shown on pages that need the daemon.
func (u *ui) notConnected(title string) fyne.CanvasObject {
	msg := u.connErr
	if msg == "" {
		msg = "Connecting to SiteMan in WSL..."
	}
	setup := widget.NewButton("Open Setup", func() { u.nav.Select(u.pageIndex("Setup")) })
	setup.Importance = widget.HighImportance
	return pageLayout(title, "", nil, group(container.NewVBox(widget.NewLabel(msg), container.NewHBox(setup))))
}
