package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"siteman/internal/claude"
)

const aiUsage = `usage:
  siteman ai status [--json]   Claude Code and whether ForgeSites is connected to it
  siteman ai install           install Claude Code (official installer)
  siteman ai update            update Claude Code
  siteman ai connect           add ForgeSites' tools to Claude Code (all projects)
  siteman ai disconnect
  siteman mcp                  ForgeSites' MCP server (stdio), what Claude Code runs`

func aiCmd(args []string) error {
	if len(args) == 0 {
		return errors.New(aiUsage)
	}
	switch args[0] {
	case "status":
		st := claude.GetStatus()
		if len(args) > 1 && args[1] == "--json" {
			out, _ := json.MarshalIndent(st, "", "  ")
			fmt.Println(string(out))
			return nil
		}
		if !st.Installed {
			fmt.Println("Claude Code isn't installed (siteman ai install)")
			return nil
		}
		fmt.Printf("Claude Code %s (%s), ForgeSites connected: %v\n", st.Version, st.Path, st.Connected)
		return nil
	case "install":
		return claude.Install(os.Stdout)
	case "update":
		return claude.Update(os.Stdout)
	case "connect":
		self, err := os.Executable()
		if err != nil {
			return err
		}
		// /usr/local/bin/siteman survives ForgeSites updates; prefer it.
		if p, err := filepath.EvalSymlinks("/usr/local/bin/siteman"); err == nil && p != "" {
			self = "/usr/local/bin/siteman"
		}
		if err := claude.Connect(os.Stdout, self); err != nil {
			return err
		}
		fmt.Println("ForgeSites is connected to Claude Code. Start claude in any folder and ask about your sites.")
		return nil
	case "disconnect":
		return claude.Disconnect(os.Stdout)
	}
	return errors.New(aiUsage)
}
