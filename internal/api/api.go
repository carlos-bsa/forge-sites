// Package api holds the types the daemon's local API sends and receives, so
// clients (the CLI and the Windows app) don't link the daemon itself.
package api

import (
	"forgesites/internal/jobs"
	"time"

	"forgesites/internal/project"
	"forgesites/internal/versions"
)

// SiteView is a site as the CLI and the app show it.
type SiteView struct {
	Name    string          `json:"name"`
	Path    string          `json:"path"`
	URL     string          `json:"url"`
	Domains []string        `json:"domains"`
	Kind    project.Kind    `json:"kind"`
	Host    project.Host    `json:"host,omitempty"`
	PHP     versions.Choice `json:"php"`
	Node    versions.Choice `json:"node"`
	MariaDB versions.Choice `json:"mariadb"`
	DB      string          `json:"db,omitempty"`
	DBHost  string          `json:"db_host,omitempty"` // "127.0.0.1:3306", for wp-config's DB_HOST
	// Multisite is a WordPress multisite network (subsites on *.<domain>).
	Multisite bool `json:"multisite,omitempty"`
	// WantsMariaDB is pantheon.yml's database version, shown but not followed.
	WantsMariaDB string         `json:"wants_mariadb,omitempty"`
	WPConfig     *WPConfig      `json:"wp_config,omitempty"`
	Pantheon     string         `json:"pantheon,omitempty"`     // linked Pantheon site
	Debug        bool           `json:"debug,omitempty"`        // WordPress debug mode
	PantheonEnv  bool           `json:"pantheon_env,omitempty"` // Pantheon-style environment variables (like Lando)
	Services     *SiteServices  `json:"services,omitempty"`     // Redis/Elasticsearch settings, while they run
	WPEngine     []WPEngineLink `json:"wpengine,omitempty"`     // linked WP Engine installs (pull only)
	// Media: uploads missing here are fetched from MediaOrigin (when
	// MediaProxy is on). MediaFrom is the address the user typed, "" = auto.
	MediaProxy  bool     `json:"media_proxy,omitempty"`
	MediaFrom   string   `json:"media_from,omitempty"`
	MediaOrigin string   `json:"media_origin,omitempty"`
	EnvFile     string   `json:"env_file,omitempty"` // the PHP file that sets the site's environment variables
	Secure      bool     `json:"secure"`
	Linked      bool     `json:"linked"` // added explicitly, not only found in a scan folder
	Problems    []string `json:"problems,omitempty"`
	// RecentErrors counts PHP errors and warnings in the site's log over the
	// last 24 hours (notices and deprecations left out).
	RecentErrors int `json:"recent_errors,omitempty"`
	// LastPull is the last pull from Pantheon into this site.
	LastPull *Pull `json:"last_pull,omitempty"`
	// Git is the site folder's git state; nil when it isn't a repository.
	Git *GitStatus `json:"git,omitempty"`
}

// WPEngineLink is a WP Engine install a site pulls from.
type WPEngineLink struct {
	Install string `json:"install"`
	Home    string `json:"home,omitempty"` // its WordPress address
	Key     string `json:"key,omitempty"`  // the SSH key that gets in
}

// GitBranches is a site's branches, most recently committed first.
type GitBranches struct {
	Current string   `json:"current"`
	Local   []string `json:"local"`
	Remote  []string `json:"remote"` // e.g. origin/develop
}

// GitStatus is a site folder's git state.
type GitStatus struct {
	Branch   string `json:"branch,omitempty"`
	Detached bool   `json:"detached,omitempty"` // no branch checked out
	Commit   string `json:"commit,omitempty"`   // short hash
	Upstream string `json:"upstream,omitempty"` // e.g. origin/main
	Ahead    int    `json:"ahead,omitempty"`    // commits not pushed
	Behind   int    `json:"behind,omitempty"`   // commits not pulled (as of the last fetch)
	Changed  int    `json:"changed,omitempty"`  // uncommitted and untracked files
	Error    string `json:"error,omitempty"`
}

// Pull is one pull from Pantheon.
type Pull struct {
	Site  string    `json:"site"`
	Env   string    `json:"env"`
	Time  time.Time `json:"time"`
	DB    bool      `json:"db"`
	Files bool      `json:"files"`
}

// WPConfig is what ForgeSites did with a WordPress site's local config file.
type WPConfig struct {
	State string `json:"state"` // written, theirs, no-local, none
	File  string `json:"file,omitempty"`
	Note  string `json:"note,omitempty"`
}

// Version is ForgeSites' version, shared by the daemon, CLI and app.
const Version = "0.22.6"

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
	// MariaDBSource is "system" (Ubuntu's server), "forgesites" (one ForgeSites
	// runs) or "" (none yet: Setup asks which version to install).
	MariaDBSource string  `json:"mariadb_source"`
	MariaDBSystem string  `json:"mariadb_system,omitempty"` // Ubuntu's version, if installed
	MariaDBOff    bool    `json:"mariadb_off,omitempty"`    // stopped with Stop MariaDB
	DBUser        string  `json:"db_user,omitempty"`
	DBPassword    string  `json:"db_password,omitempty"`
	Mail          Mail    `json:"mail"`
	Redis         Service `json:"redis"`
	Search        Service `json:"search"` // Elasticsearch
	// Leftovers are removed sites' databases and snapshots.
	Leftovers []Leftover `json:"leftovers,omitempty"`
	// OtherWeb lists Apache, nginx and friends installed in WSL, which
	// can hold the ports ForgeSites wants.
	OtherWeb []WebService `json:"other_web,omitempty"`
	// Parts says which of ForgeSites' parts are switched on.
	Parts Parts `json:"parts"`
	// Jobs are the Pantheon pulls and pushes, running and recent, newest first.
	Jobs []Job `json:"jobs,omitempty"`
	// Adminer is the database tool's address ("http://db.test"), "" when
	// it isn't served. Add ?db=<name> (and &port=<port> for a site on its
	// own MariaDB version) to open one database.
	Adminer string `json:"adminer,omitempty"`
	// Lando names the Lando apps with running containers (Lando's own proxy
	// shows as "landoproxyhyperion5000gandalfedition").
	Lando []string `json:"lando,omitempty"`
	// Shares are the sites shared on the internet right now.
	Shares []Share `json:"shares,omitempty"`
}

// Share is a site shared with people outside the team through a Cloudflare
// quick tunnel.
type Share struct {
	Site     string    `json:"site"`
	URL      string    `json:"url"`                // https://<words>.trycloudflare.com
	Password string    `json:"password,omitempty"` // "" = anyone with the link
	Started  time.Time `json:"started"`
	Until    time.Time `json:"until,omitempty"` // stops by itself then; zero = until stopped
}

// ShareRequest starts sharing a site.
type ShareRequest struct {
	Password string `json:"password,omitempty"`
	Hours    int    `json:"hours,omitempty"` // stop after this many hours; 0 = until stopped
}

// LandoInfo is the Lando app in a site's folder, for importing its database.
type LandoInfo struct {
	Found     bool   `json:"found"`               // the folder has a .lando.yml
	App       string `json:"app,omitempty"`       // its name
	Container string `json:"container,omitempty"` // its database container
	Running   bool   `json:"running,omitempty"`
	Error     string `json:"error,omitempty"`
}

// ImportRequest says where a site's imported database comes from: one of
// Lando, LocalDB, Server (with User, Password, DB) or File (a WSL path).
type ImportRequest struct {
	Lando    bool   `json:"lando,omitempty"`
	LocalDB  string `json:"local_db,omitempty"`
	Server   string `json:"server,omitempty"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
	DB       string `json:"db,omitempty"`
	File     string `json:"file,omitempty"`
}

// Job is a background pull or push (see internal/jobs).
type Job = jobs.Job

// Parts are the pieces ForgeSites runs besides the agent, each switched on and
// off by itself (POST /v1/parts with {"web": false}, say).
type Parts struct {
	Web  bool `json:"web"`
	DNS  bool `json:"dns"`
	PHP  bool `json:"php"`
	Mail bool `json:"mail"`
	// Redis and Search (Elasticsearch) are off until switched on.
	Redis  bool `json:"redis"`
	Search bool `json:"search"`
}

// PartNames are the keys POST /v1/parts takes.
var PartNames = []string{"web", "dns", "php", "mail", "redis", "search"}

// WebService is another web server installed in WSL.
type WebService struct {
	Name    string `json:"name"`  // the systemd unit, e.g. apache2
	Label   string `json:"label"` // Apache
	Running bool   `json:"running"`
	Enabled bool   `json:"enabled"` // starts with WSL
}

// Service is the state of Redis or Elasticsearch: one server each, shared by
// every site, off until switched on. Host and Port are what an outside tool
// (Navicat, RedisInsight, Elasticvue...) connects to from Windows too: WSL
// passes localhost through.
type Service struct {
	Installed bool     `json:"installed"`
	Version   string   `json:"version,omitempty"`
	Versions  []string `json:"versions,omitempty"` // Elasticsearch: every version installed
	Running   bool     `json:"running"`
	Ready     bool     `json:"ready"` // answers on its port
	Host      string   `json:"host"`
	Port      int      `json:"port"`
	URL       string   `json:"url,omitempty"`   // Elasticsearch: http://127.0.0.1:9200
	Error     string   `json:"error,omitempty"` // why it isn't running
}

// SiteServices is what a site gets from Redis and Elasticsearch while they
// run: its own Redis database and key prefix, its own index prefix.
type SiteServices struct {
	RedisDB     int    `json:"redis_db,omitempty"`
	RedisPrefix string `json:"redis_prefix,omitempty"`
	IndexPrefix string `json:"index_prefix,omitempty"`
}

// Leftover is what ForgeSites keeps of a site whose folder is gone: its
// database and snapshots, deleted a day after the folder went (or sooner,
// with Delete Now). Its logs, env file, jobs, Redis keys and search
// indexes go after an hour.
type Leftover struct {
	Site      string    `json:"site"`
	DB        string    `json:"db,omitempty"`      // "" when there's no database left
	MariaDB   string    `json:"mariadb,omitempty"` // the version it is on
	Snapshots int       `json:"snapshots"`
	Since     time.Time `json:"since"`     // when the folder was last seen
	DeleteAt  time.Time `json:"delete_at"` // when ForgeSites deletes them by itself
}

// Mail is Mailpit's state.
type Mail struct {
	Installed bool   `json:"installed"`
	Running   bool   `json:"running"`
	URL       string `json:"url,omitempty"`   // the inbox, http://mailpit.test
	SMTP      string `json:"smtp"`            // 127.0.0.1:1025
	UIPort    int    `json:"ui_port"`         // Mailpit's own web port (8025), reachable from Windows as localhost
	Error     string `json:"error,omitempty"` // why it isn't running: last exit and log lines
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
