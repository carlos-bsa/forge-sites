package main

import (
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

// completeEntry is an Entry that lists matching suggestions right under it
// while you type (in the page, not a popup, so the keyboard stays in the
// box): Up/Down move, Enter or Tab takes one, Escape closes the list, a
// click takes one too. Put Box() under the entry in the layout.
type completeEntry struct {
	widget.Entry
	suggest func(text string) []string
	onRun   func(text string)

	box     *fyne.Container
	items   []string
	sel     int
	picking bool // SetText from a pick: don't reopen
}

func newCompleteEntry(suggest func(string) []string) *completeEntry {
	e := &completeEntry{suggest: suggest, sel: -1, box: container.NewVBox()}
	e.ExtendBaseWidget(e)
	e.OnChanged = func(string) { e.refreshList() }
	return e
}

// Box holds the suggestions; empty (no height) when there are none.
func (e *completeEntry) Box() *fyne.Container { return e.box }

func (e *completeEntry) refreshList() {
	if e.picking {
		return
	}
	e.items = e.suggest(e.Text)
	if len(e.items) > 8 {
		e.items = e.items[:8]
	}
	if len(e.items) == 1 && e.items[0] == e.Text {
		e.items = nil
	}
	e.sel = -1
	e.render()
}

func (e *completeEntry) render() {
	e.box.Objects = nil
	for i, it := range e.items {
		it := it
		b := widget.NewButton(it, func() { e.pick(it) })
		b.Alignment = widget.ButtonAlignLeading
		b.Importance = widget.LowImportance
		if i == e.sel {
			b.Importance = widget.HighImportance
		}
		e.box.Objects = append(e.box.Objects, b)
	}
	e.box.Refresh()
	// The page around grows or shrinks with the list.
	if c := fyne.CurrentApp().Driver().CanvasForObject(e); c != nil && c.Content() != nil {
		c.Content().Refresh()
	}
}

func (e *completeEntry) hide() {
	e.items, e.sel = nil, -1
	e.render()
}

func (e *completeEntry) pick(s string) {
	e.picking = true
	e.SetText(s)
	e.picking = false
	e.CursorColumn = len([]rune(s))
	e.Refresh()
	e.hide()
	if c := fyne.CurrentApp().Driver().CanvasForObject(e); c != nil {
		c.Focus(e)
	}
	// A pick that still has a placeholder (SITE, ENV) offers what goes there.
	if strings.Contains(s, "SITE") || strings.Contains(s, ".ENV") {
		e.refreshList()
	}
}

func (e *completeEntry) open() bool { return len(e.items) > 0 }

// TypedKey moves through the list while it's open.
func (e *completeEntry) TypedKey(k *fyne.KeyEvent) {
	if e.open() {
		switch k.Name {
		case fyne.KeyDown:
			e.sel = (e.sel + 1) % len(e.items)
			e.render()
			return
		case fyne.KeyUp:
			if e.sel <= 0 {
				e.sel = len(e.items)
			}
			e.sel--
			e.render()
			return
		case fyne.KeyEscape:
			e.hide()
			return
		case fyne.KeyTab:
			i := e.sel
			if i < 0 {
				i = 0
			}
			e.pick(e.items[i])
			return
		case fyne.KeyReturn, fyne.KeyEnter:
			if e.sel >= 0 {
				e.pick(e.items[e.sel])
				return
			}
		}
	}
	if k.Name == fyne.KeyReturn || k.Name == fyne.KeyEnter {
		e.hide()
		if e.onRun != nil {
			e.onRun(e.Text)
		}
		return
	}
	e.Entry.TypedKey(k)
}

// AcceptsTab keeps Tab in the entry (it takes a suggestion).
func (e *completeEntry) AcceptsTab() bool { return true }

var _ desktop.Keyable = (*completeEntry)(nil)

// terminusCommands are the Terminus commands offered as you type.
var terminusCommands = []string{
	"site:list", "site:info SITE", "org:list", "auth:whoami",
	"env:list SITE", "env:info SITE.ENV", "env:clear-cache SITE.ENV", "env:wake SITE.ENV",
	"env:deploy SITE.ENV", "env:commit SITE.ENV", "env:diffstat SITE.ENV", "env:code-log SITE.ENV",
	"connection:info SITE.ENV", "connection:set SITE.ENV git",
	"backup:list SITE.ENV", "backup:create SITE.ENV", "backup:get SITE.ENV --element=db",
	"domain:list SITE.ENV", "multidev:list SITE", "multidev:create SITE.ENV",
	"remote:wp SITE.ENV -- plugin list", "remote:wp SITE.ENV -- cache flush", "remote:wp SITE.ENV -- user list",
	"remote:wp SITE.ENV -- option get home", "remote:drush SITE.ENV -- status", "remote:drush SITE.ENV -- cr",
	"upstream:updates:list SITE", "upstream:updates:apply SITE.dev", "workflow:list SITE", "workflow:wait SITE.ENV",
	"lock:info SITE.ENV", "redis:enable SITE", "new-relic:info SITE", "plan:info SITE", "ssh-key:list", "self:info",
}

// terminusSuggest offers commands matching what's typed (prefix first,
// then anywhere), and once a command is chosen, fills SITE and ENV with the
// account's sites and dev/test/live.
func terminusSuggest(text string, sites []string) []string {
	t := strings.TrimSpace(text)
	if i := strings.Index(text, "SITE"); i >= 0 {
		var out []string
		for _, s := range sites {
			out = append(out, text[:i]+s+text[i+4:])
		}
		return out
	}
	if i := strings.Index(text, ".ENV"); i >= 0 {
		var out []string
		for _, env := range []string{"dev", "test", "live"} {
			out = append(out, text[:i]+"."+env+text[i+4:])
		}
		return out
	}
	if t == "" {
		return nil
	}
	var pre, any []string
	for _, c := range terminusCommands {
		switch {
		case strings.HasPrefix(c, t):
			pre = append(pre, c)
		case strings.Contains(c, t):
			any = append(any, c)
		}
	}
	if len(pre)+len(any) > 0 {
		return append(pre, any...)
	}
	// "env:info acm" -> sites starting with what follows the command.
	if cmd, rest, ok := strings.Cut(t, " "); ok && !strings.Contains(rest, " ") {
		var out []string
		siteName, env, hasEnv := strings.Cut(rest, ".")
		for _, s := range sites {
			if hasEnv {
				if s == siteName {
					for _, e := range []string{"dev", "test", "live"} {
						if strings.HasPrefix(e, env) {
							out = append(out, cmd+" "+s+"."+e)
						}
					}
				}
			} else if strings.HasPrefix(s, siteName) {
				out = append(out, cmd+" "+s)
			}
		}
		sort.Strings(out)
		return out
	}
	return nil
}
