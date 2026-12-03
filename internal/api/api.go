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
	DBHost   string          `json:"db_host,omitempty"` // "127.0.0.1:3104", for wp-config's DB_HOST
	Secure   bool            `json:"secure"`
	Linked   bool            `json:"linked"` // added explicitly, not only found in a scan folder
	Problems []string        `json:"problems,omitempty"`
}

// Version is SiteMan's version, shared by the daemon, CLI and app.
const Version = "0.2.0"

// Settings is the part of config.json the app edits (POST /v1/settings sets
// the fields that are not empty).
type Settings struct {
	DefaultPHP  string   `json:"default_php,omitempty"`
	MariaDB     string   `json:"mariadb,omitempty"`
	ScanFolders []string `json:"scan_folders,omitempty"`
	TLD         string   `json:"tld,omitempty"`
	HTTPPort    int      `json:"http_port,omitempty"`
	HTTPSPort   int      `json:"https_port,omitempty"`
	DNSPort     int      `json:"dns_port,omitempty"`
}

// Status is GET /v1/status.
type Status struct {
	Version  string      `json:"version"`
	Settings Settings    `json:"settings"`
	Root     string      `json:"root"`
	LastSync time.Time   `json:"last_sync"`
	LastErr  string      `json:"last_error,omitempty"`
	PHP      []string    `json:"php_installed"`
	Procs    []ProcState `json:"processes"`
	Sites    int         `json:"sites"`
	MariaDB  []DBStatus  `json:"mariadb"`
	// MariaDBInstalled lists the versions that can run (downloaded or apt).
	MariaDBInstalled []string `json:"mariadb_installed"`
}

// DBStatus is the database server's state.
type DBStatus struct {
	Version     string `json:"version"`
	Port        int    `json:"port"`
	Default     bool   `json:"default"`
	Ready       bool   `json:"ready"`
	Downloading bool   `json:"downloading,omitempty"`
	Error       string `json:"error,omitempty"`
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
