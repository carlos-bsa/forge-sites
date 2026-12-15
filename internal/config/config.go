// Package config reads and writes config.json, the daemon's record of sites,
// default versions and ports.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Site is one served project.
type Site struct {
	Name     string   `json:"name"`               // single label, e.g. "acme"
	Path     string   `json:"path"`               // project folder
	Docroot  string   `json:"docroot,omitempty"`  // relative to Path; "" means auto-detect
	Domains  []string `json:"domains,omitempty"`  // extra domains or subdomains
	PHP      string   `json:"php,omitempty"`      // machine override ("isolated"); "" follows the project
	Node     string   `json:"node,omitempty"`     // machine override
	DB       string   `json:"db,omitempty"`       // database name; "" means none
	MariaDB  string   `json:"mariadb,omitempty"`  // another MariaDB version for this site only; "" = the shared one
	Secure   bool     `json:"secure"`             // HTTPS with a redirect from HTTP
	Pantheon string   `json:"pantheon,omitempty"` // Pantheon site it pulls from and pushes to
	Debug    bool     `json:"debug,omitempty"`    // WordPress debug mode
	// PantheonEnv gives the site Pantheon's environment variables, the way
	// Lando does, so a committed Pantheon wp-config.php works as it is.
	PantheonEnv bool `json:"pantheon_env,omitempty"`
	// WPEngine are the WP Engine installs it pulls from (pull only).
	WPEngine []string `json:"wpengine,omitempty"`
	// MediaProxy fetches uploads missing here from the live site; MediaFrom
	// is its address, "" = the linked WP Engine install or Pantheon live.
	MediaProxy bool   `json:"media_proxy,omitempty"`
	MediaFrom  string `json:"media_from,omitempty"`
}

// Ports ForgeSites listens on.
type Ports struct {
	HTTP    int `json:"http"`
	HTTPS   int `json:"https"`
	DNS     int `json:"dns"`
	API     int `json:"api"`
	MariaDB int `json:"mariadb"`
	SMTP    int `json:"smtp"`
	MailUI  int `json:"mail_ui"`
	Redis   int `json:"redis"`
	Search  int `json:"search"` // Elasticsearch's HTTP port
}

// Config is the whole of config.json.
type Config struct {
	TLD         string   `json:"tld"`
	ScanFolders []string `json:"scan_folders"`
	DefaultPHP  string   `json:"default_php"`
	DefaultNode string   `json:"default_node,omitempty"`
	MariaDB     string   `json:"mariadb,omitempty"` // the MariaDB every site uses
	// MariaDBSource is "system" (Ubuntu's server), "forgesites" (a version
	// ForgeSites downloaded and runs) or "" (the system one when installed).
	MariaDBSource string `json:"mariadb_source,omitempty"`
	// MariaDBOff is set by Stop MariaDB: ForgeSites runs no MariaDB until Start.
	MariaDBOff bool `json:"mariadb_off,omitempty"`
	// The parts switched off on Home. ForgeSites itself (the agent: API, sites,
	// logs, snapshots, Pantheon) always runs; these hold ports and memory.
	WebOff  bool `json:"web_off,omitempty"`  // Caddy, ports 80/443
	DNSOff  bool `json:"dns_off,omitempty"`  // .test names inside WSL
	PHPOff  bool `json:"php_off,omitempty"`  // PHP-FPM pools
	MailOff bool `json:"mail_off,omitempty"` // Mailpit
	// Redis and Elasticsearch are off until switched on (they're only
	// needed by some sites, and Elasticsearch takes a lot of memory).
	RedisOn  bool `json:"redis_on,omitempty"`
	SearchOn bool `json:"search_on,omitempty"`
	// Search is the Elasticsearch version ForgeSites runs ("" = the newest
	// one installed).
	Search string `json:"search,omitempty"`
	// RedisDBs gives each site its own Redis database number, kept so a
	// site keeps its number when others come and go.
	RedisDBs map[string]int `json:"redis_dbs,omitempty"`
	Ports    Ports          `json:"ports"`
	Sites    []Site         `json:"sites"`
}

// Default is the config a fresh install starts with.
func Default() Config {
	return Config{
		TLD:         "test",
		ScanFolders: []string{"/var/www/websites"},
		DefaultPHP:  "8.3",
		Ports: Ports{
			HTTP: 80, HTTPS: 443, DNS: 53535, API: 53581,
			MariaDB: 3306, SMTP: 1025, MailUI: 8025,
			Redis: 6379, Search: 9200,
		},
	}
}

// Store guards config.json for concurrent use inside the daemon.
type Store struct {
	path string
	mu   sync.Mutex
	cfg  Config
}

// Open loads path, or starts from Default when the file does not exist yet.
func Open(path string) (*Store, error) {
	s := &Store{path: path, cfg: Default()}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return s, nil
	case err != nil:
		return nil, err
	}
	if err := json.Unmarshal(data, &s.cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if s.cfg.MariaDBSource == "siteman" { // its value before the rename
		s.cfg.MariaDBSource = "forgesites"
	}
	return s, nil
}

// Get returns a copy of the current config.
func (s *Store) Get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.cfg)
}

// Update applies fn to the config and saves it atomically. If fn returns an
// error nothing is saved.
func (s *Store) Update(fn func(*Config) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := clone(s.cfg)
	if err := fn(&next); err != nil {
		return err
	}
	if err := next.Validate(); err != nil {
		return err
	}
	if err := write(s.path, next); err != nil {
		return err
	}
	s.cfg = next
	return nil
}

func write(path string, cfg Config) error {
	sort.Slice(cfg.Sites, func(i, j int) bool { return cfg.Sites[i].Name < cfg.Sites[j].Name })
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func clone(c Config) Config {
	out := c
	out.ScanFolders = append([]string(nil), c.ScanFolders...)
	out.Sites = make([]Site, len(c.Sites))
	for i, s := range c.Sites {
		s.Domains = append([]string(nil), s.Domains...)
		s.WPEngine = append([]string(nil), s.WPEngine...)
		out.Sites[i] = s
	}
	if c.RedisDBs != nil {
		out.RedisDBs = make(map[string]int, len(c.RedisDBs))
		for k, v := range c.RedisDBs {
			out.RedisDBs[k] = v
		}
	}
	return out
}

// Site returns the site called name.
func (c Config) Site(name string) (Site, bool) {
	for _, s := range c.Sites {
		if s.Name == name {
			return s, true
		}
	}
	return Site{}, false
}

// Validate checks names are unique labels and domains don't collide.
func (c Config) Validate() error {
	if !ValidLabel(c.TLD) {
		return fmt.Errorf("invalid TLD %q", c.TLD)
	}
	seen := map[string]string{}
	for _, s := range c.Sites {
		if !ValidLabel(s.Name) {
			return fmt.Errorf("invalid site name %q: use lowercase letters, digits and dashes", s.Name)
		}
		for _, d := range append([]string{s.Name + "." + c.TLD}, s.Domains...) {
			if other, ok := seen[d]; ok {
				return fmt.Errorf("domain %s is used by both %s and %s", d, other, s.Name)
			}
			seen[d] = s.Name
		}
	}
	return nil
}

// ValidLabel reports whether s is a DNS label ForgeSites accepts as a site name.
func ValidLabel(s string) bool {
	if s == "" || len(s) > 63 || strings.HasPrefix(s, "-") || strings.HasSuffix(s, "-") {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// Slug turns a folder name into a site name: "My_Site.com" becomes "my-site-com".
func Slug(folder string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(folder) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.TrimSuffix(b.String(), "-")
	if len(out) > 63 {
		out = strings.TrimSuffix(out[:63], "-")
	}
	return out
}

// SetPart switches one of ForgeSites' parts ("web", "dns", "php", "mail",
// "redis", "search") on or off.
func (c *Config) SetPart(name string, on bool) error {
	switch name {
	case "web":
		c.WebOff = !on
	case "dns":
		c.DNSOff = !on
	case "php":
		c.PHPOff = !on
	case "mail":
		c.MailOff = !on
	case "redis":
		c.RedisOn = on
	case "search":
		c.SearchOn = on
	default:
		return fmt.Errorf("unknown part %q (want web, dns, php, mail, redis or search)", name)
	}
	return nil
}

// RedisDB returns site's Redis database number, giving it the lowest free
// one (from 1; 0 is left for your own use) when it has none. Numbers stay
// below max. It reports whether the config changed.
func (c *Config) RedisDB(site string, max int) (int, bool) {
	if n, ok := c.RedisDBs[site]; ok {
		return n, false
	}
	used := map[int]bool{}
	for _, n := range c.RedisDBs {
		used[n] = true
	}
	for n := 1; n < max; n++ {
		if !used[n] {
			if c.RedisDBs == nil {
				c.RedisDBs = map[string]int{}
			}
			c.RedisDBs[site] = n
			return n, true
		}
	}
	return 0, false
}
