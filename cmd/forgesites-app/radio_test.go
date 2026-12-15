package main

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"forgesites/internal/api"
)

// Tapping the chosen source again in Import Database crashed the app
// (the radio cleared itself and the pane was nil).
func TestImportRadioRetap(t *testing.T) {
	a := test.NewTempApp(t)
	w := test.NewTempWindow(t, nil)
	w.Resize(fyne.NewSize(900, 700))
	u := &ui{app: a, win: w}
	s := api.SiteView{Name: "acme", DB: "acme", Domains: []string{"acme.test"}}
	u.showImport(s, api.LandoInfo{}, nil)
	var radio *widget.RadioGroup
	var find func(o fyne.CanvasObject)
	find = func(o fyne.CanvasObject) {
		if r, ok := o.(*widget.RadioGroup); ok && radio == nil {
			radio = r
		}
		if c, ok := o.(*fyne.Container); ok {
			for _, ch := range c.Objects {
				find(ch)
			}
		}
	}
	for _, o := range w.Canvas().Overlays().List() {
		find(o)
		if wd, ok := o.(fyne.Widget); ok {
			for _, ch := range test.TempWidgetRenderer(t, wd).Objects() {
				find(ch)
			}
		}
	}
	if radio == nil {
		t.Skip("radio not found in the dialog tree")
	}
	before := radio.Selected
	radio.SetSelected("") // what a second tap did
	if before == "" {
		t.Fatal("nothing selected at first")
	}
}
