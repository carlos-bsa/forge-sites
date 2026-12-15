// Package versions decides which PHP and Node version a site uses.
//
// Order, first match wins:
//  1. a machine override in config.json ("isolated"),
//  2. the project's own files (pantheon.yml / pantheon.upstream.yml for PHP,
//     .forgesites, .nvmrc, .node-version),
//  3. the global default.
package versions

import (
	"forgesites/internal/config"
	"forgesites/internal/project"
)

// Choice is a resolved version and where it came from.
type Choice struct {
	Version string `json:"version"`
	Source  string `json:"source"` // "isolated", a file name, or "default"
}

// PHP resolves a site's PHP version.
func PHP(cfg config.Config, site config.Site, info project.Info) Choice {
	switch {
	case site.PHP != "":
		return Choice{site.PHP, "isolated"}
	case info.PHP != "":
		return Choice{info.PHP, info.PHPSource}
	default:
		return Choice{cfg.DefaultPHP, "default"}
	}
}

// Node resolves a site's Node major. An empty Version means no Node is configured.
func Node(cfg config.Config, site config.Site, info project.Info) Choice {
	switch {
	case site.Node != "":
		return Choice{site.Node, "isolated"}
	case info.Node != "":
		return Choice{info.Node, info.NodeSource}
	case cfg.DefaultNode != "":
		return Choice{cfg.DefaultNode, "default"}
	default:
		return Choice{}
	}
}

// MariaDB resolves the MariaDB version a site uses: the one every site
// shares, unless the site was moved to another version in ForgeSites.
// pantheon.yml's database version is only shown, never followed.
func MariaDB(cfg config.Config, site config.Site) Choice {
	if site.MariaDB != "" && site.MariaDB != cfg.MariaDB {
		return Choice{site.MariaDB, "isolated"}
	}
	return Choice{cfg.MariaDB, "default"}
}
