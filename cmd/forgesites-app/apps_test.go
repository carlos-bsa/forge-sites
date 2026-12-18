package main

import "testing"

func TestCommandProgram(t *testing.T) {
	for in, want := range map[string]string{
		`"C:\Users\c\AppData\Local\ForgeDB\forgedb.exe" "%1"`: `C:\Users\c\AppData\Local\ForgeDB\forgedb.exe`,
		`C:\ForgeDB\forgedb.exe "%1"`:                         `C:\ForgeDB\forgedb.exe`,
		`C:\ForgeDB\forgedb.exe`:                              `C:\ForgeDB\forgedb.exe`,
		`"unterminated`:                                       ``,
		``:                                                    ``,
	} {
		if got := commandProgram(in); got != want {
			t.Errorf("commandProgram(%q) = %q, want %q", in, got, want)
		}
	}
}
