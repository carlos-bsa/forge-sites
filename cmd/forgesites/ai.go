package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"forgesites/internal/claude"
)

const aiUsage = `usage:
  forgesites ai status [--json]   Claude Code and whether ForgeSites is connected to it
  forgesites ai install           install Claude Code (official installer)
  forgesites ai update            update Claude Code
  forgesites ai connect           add ForgeSites' tools to Claude Code (all projects)
  forgesites ai disconnect
  forgesites mcp                  ForgeSites' MCP server (stdio), what Claude Code runs`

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
			fmt.Println("Claude Code isn't installed (forgesites ai install)")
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
		// /usr/local/bin/forgesites survives ForgeSites updates; prefer it.
		if p, err := filepath.EvalSymlinks("/usr/local/bin/forgesites"); err == nil && p != "" {
			self = "/usr/local/bin/forgesites"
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
