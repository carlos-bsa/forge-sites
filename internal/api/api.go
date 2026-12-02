// Package api holds the types the daemon's local API sends and receives, so
// clients (the CLI and the Windows app) don't link the daemon itself.
package api

import (
	"time"

	"siteman/internal/project"
	"siteman/internal/versions"
)

// SiteView is a site as the CLI and the app show it.
type SiteView struct {
	Name     string          `json:"name"`
	Path     string          `json:"path"`
	URL      string          `json:"url"`
	Domains  []string        `json:"domains"`
	Kind     project.Kind    `json:"kind"`
	Host     project.Host    `json:"host,omitempty"`
	PHP      versions.Choice `json:"php"`
	Node     versions.Choice `json:"node"`
	MariaDB  versions.Choice `json:"mariadb"`
	DB       string          `json:"db,omitempty"`
	Secure   bool            `json:"secure"`
	Linked   bool            `json:"linked"` // added explicitly, not only found in a scan folder
	Problems []string        `json:"problems,omitempty"`
}

// Status is GET /v1/status.
type Status struct {
	Root     string      `json:"root"`
	LastSync time.Time   `json:"last_sync"`
	LastErr  string      `json:"last_error,omitempty"`
	PHP      []string    `json:"php_installed"`
	Procs    []ProcState `json:"processes"`
	Sites    int         `json:"sites"`
	MariaDB  DBStatus    `json:"mariadb"`
}

// DBStatus is the database server's state.
type DBStatus struct {
	Version string `json:"version"`
	Port    int    `json:"port"`
	Ready   bool   `json:"ready"`
	Error   string `json:"error,omitempty"`
}

// AddRequest links a folder as a site.
type AddRequest struct {
	Path   string   `json:"path"`
	Name   string   `json:"name,omitempty"` // default: the folder name as a slug
	PHP    string   `json:"php,omitempty"`
	Secure bool     `json:"secure"`
	Extra  []string `json:"domains,omitempty"`
}

// ProcState is one supervised process, for status output.
type ProcState struct {
	Name     string    `json:"name"`
	Running  bool      `json:"running"`
	PID      int       `json:"pid,omitempty"`
	Restarts int       `json:"restarts"`
	Since    time.Time `json:"since"`
	LastErr  string    `json:"last_error,omitempty"`
}
