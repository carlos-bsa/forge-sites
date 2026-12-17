package main

import "strings"

// commandProgram is the program of a registered shell command such as
// `"C:\Program Files\ForgeDB\forgedb.exe" "%1"`.
func commandProgram(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if strings.HasPrefix(cmd, `"`) {
		if end := strings.Index(cmd[1:], `"`); end >= 0 {
			return cmd[1 : end+1]
		}
		return ""
	}
	if exe, _, ok := strings.Cut(cmd, " "); ok {
		return exe
	}
	return cmd
}
