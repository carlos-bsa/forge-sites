package main

import "testing"

func TestTerminusPlan(t *testing.T) {
	cases := []struct {
		name           string
		st             panStatus
		todo, download bool
	}{
		{"ready", panStatus{Installed: true}, false, false},
		{"not installed", panStatus{Missing: []string{"wp-cli", "rsync"}}, true, true},
		{"only wp-cli missing", panStatus{Installed: true, Missing: []string{"wp-cli"}}, true, true},
		{"only root parts missing", panStatus{Installed: true, Missing: []string{"php8.3-xml", "rsync"}}, true, false},
	}
	for _, c := range cases {
		todo, download := terminusPlan(c.st)
		if todo != c.todo || download != c.download {
			t.Errorf("%s: got todo=%v download=%v, want %v %v", c.name, todo, download, c.todo, c.download)
		}
	}
}

func TestSetupStepsIncludeTools(t *testing.T) {
	u := &ui{}
	steps := u.setupSteps()
	n := len(steps)
	if n < 3 {
		t.Fatalf("only %d steps", n)
	}
	want := []string{"Terminus and wp-cli (Pantheon)", "Claude Code", "nvm (Node versions)"}
	for i, w := range want {
		if got := steps[n-3+i].name; got != w {
			t.Errorf("step %d = %q, want %q", n-3+i, got, w)
		}
	}
}
