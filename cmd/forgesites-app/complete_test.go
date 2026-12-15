package main

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
)

func TestTerminusSuggest(t *testing.T) {
	sites := []string{"acme", "acme-blog", "zeta"}
	got := terminusSuggest("env:i", sites)
	if len(got) == 0 || got[0] != "env:info SITE.ENV" {
		t.Fatalf("env:i -> %v", got)
	}
	got = terminusSuggest("env:info SITE.ENV", sites)
	if len(got) != 3 || got[1] != "env:info acme-blog.ENV" {
		t.Fatalf("SITE -> %v", got)
	}
	got = terminusSuggest("env:info acme.ENV", sites)
	if len(got) != 3 || got[2] != "env:info acme.live" {
		t.Fatalf("ENV -> %v", got)
	}
	got = terminusSuggest("backup:list acm", sites)
	if len(got) != 2 || got[0] != "backup:list acme" {
		t.Fatalf("typed site -> %v", got)
	}
	got = terminusSuggest("backup:list acme.t", sites)
	if len(got) != 1 || got[0] != "backup:list acme.test" {
		t.Fatalf("typed env -> %v", got)
	}
	if got := terminusSuggest("cache", sites); len(got) == 0 {
		t.Fatal("no match anywhere in the command")
	}
}

func TestCompleteEntryKeys(t *testing.T) {
	test.NewTempApp(t)
	w := test.NewTempWindow(t, nil)
	var ran string
	e := newCompleteEntry(func(s string) []string { return terminusSuggest(s, []string{"acme", "zeta"}) })
	e.onRun = func(s string) { ran = s }
	w.SetContent(container.NewVBox(e, e.Box()))
	w.Resize(fyne.NewSize(500, 400))
	w.Canvas().Focus(e)
	test.Type(e, "env:inf")
	if !e.open() || e.items[0] != "env:info SITE.ENV" {
		t.Fatalf("not open: %v", e.items)
	}
	if w.Canvas().Focused() != e || len(e.Box().Objects) == 0 {
		t.Fatal("the list took the keyboard or isn't shown")
	}
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyTab})
	if e.Text != "env:info SITE.ENV" || !e.open() || e.items[0] != "env:info acme.ENV" {
		t.Fatalf("after Tab: %q %v", e.Text, e.items)
	}
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
	if e.Text != "env:info SITE.ENV" {
		t.Fatalf("Down took a row: %q", e.Text)
	}
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if e.Text != "env:info zeta.ENV" {
		t.Fatalf("Enter: %q", e.Text)
	}
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyTab}) // first env: dev
	if e.Text != "env:info zeta.dev" || e.open() {
		t.Fatalf("env: %q open=%v", e.Text, e.open())
	}
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if ran != "env:info zeta.dev" {
		t.Fatalf("ran %q", ran)
	}
}
