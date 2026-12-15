package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// Claude Desktop (the Windows app) reads MCP servers from
// claude_desktop_config.json. ForgeSites' entry runs `forgesites mcp` in WSL.

const desktopServer = "forgesites"

// oldDesktopServer is SiteMan's entry from before the rename; setDesktop
// replaces it.
const oldDesktopServer = "siteman"

// desktopConfigs are the config files of the Claude Desktop installs found:
// the regular one and the Microsoft Store one, whose files live in its
// package folder.
func desktopConfigs() []string {
	var dirs []string
	if runtime.GOOS == "windows" {
		if a := os.Getenv("APPDATA"); a != "" {
			dirs = append(dirs, filepath.Join(a, "Claude"))
		}
		if l := os.Getenv("LOCALAPPDATA"); l != "" {
			m, _ := filepath.Glob(filepath.Join(l, "Packages", "Claude_*", "LocalCache", "Roaming", "Claude"))
			dirs = append(dirs, m...)
		}
	} else {
		home, _ := os.UserHomeDir()
		dirs = append(dirs, filepath.Join(home, ".config", "Claude"))
	}
	var out []string
	for _, d := range dirs {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			out = append(out, filepath.Join(d, "claude_desktop_config.json"))
		}
	}
	return out
}

func desktopEntry() map[string]any {
	if runtime.GOOS == "windows" {
		return map[string]any{"command": "wsl.exe", "args": []string{"-e", "/usr/local/bin/forgesites", "mcp"}}
	}
	return map[string]any{"command": "/usr/local/bin/forgesites", "args": []string{"mcp"}}
}

func readDesktop(file string) (map[string]any, error) {
	cfg := map[string]any{}
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) || len(data) == 0 {
		return cfg, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, errors.New(file + " isn't valid JSON, so ForgeSites won't change it")
	}
	return cfg, nil
}

// desktopInstalled reports whether Claude Desktop was found, and whether
// ForgeSites is in its config.
func desktopState() (found, connected bool) {
	files := desktopConfigs()
	for _, f := range files {
		cfg, err := readDesktop(f)
		if err != nil {
			continue
		}
		if servers, ok := cfg["mcpServers"].(map[string]any); ok && (servers[desktopServer] != nil || servers[oldDesktopServer] != nil) {
			return true, true
		}
	}
	return len(files) > 0, false
}

// setDesktop adds or removes ForgeSites in every Claude Desktop config found,
// keeping everything else in the file.
func setDesktop(on bool) error {
	files := desktopConfigs()
	if len(files) == 0 {
		return errors.New("Claude Desktop isn't installed on this computer")
	}
	for _, f := range files {
		cfg, err := readDesktop(f)
		if err != nil {
			return err
		}
		servers, _ := cfg["mcpServers"].(map[string]any)
		if servers == nil {
			servers = map[string]any{}
		}
		delete(servers, oldDesktopServer)
		if on {
			servers[desktopServer] = desktopEntry()
		} else {
			delete(servers, desktopServer)
		}
		cfg["mcpServers"] = servers
		data, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(f, append(data, '\n'), 0o644); err != nil {
			return err
		}
	}
	return nil
}
