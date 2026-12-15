package main

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

// A row with a left-out (nil) action crashed the site's Overview when the
// last pull came from a Pantheon site that isn't the linked one.
func TestRowSkipsNil(t *testing.T) {
	test.NewTempApp(t)
	var none fyne.CanvasObject
	var nilButton *widget.Button
	r := row("Last pull", "database from x.dev", none, nilButton)
	_ = r.MinSize()
	w := test.NewTempWindow(t, r)
	w.Resize(fyne.NewSize(400, 100))
}
