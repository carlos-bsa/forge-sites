package main

import (
	"strings"
	"testing"
)

func TestReadLines(t *testing.T) {
	in := "$ rsync\n\r  10%\r  50%\r 100%\nDone.\nA 1%\rA 2%\n"
	var lines []string
	readLines(strings.NewReader(in), func(l string, replace bool) {
		if replace {
			lines[len(lines)-1] = l
		} else {
			lines = append(lines, l)
		}
	})
	want := "$ rsync| 100%|Done.|A 2%"
	if got := strings.Join(lines, "|"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
