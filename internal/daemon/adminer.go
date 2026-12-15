package daemon

import (
	"slices"

	"forgesites/internal/adminer"
	"forgesites/internal/config"
	"forgesites/internal/mariadb"
	"forgesites/internal/php"
	"forgesites/internal/web"
)

// adminerPHP is the PHP version that runs Adminer at db.<tld>: the default
// one, or else any installed. "" when PHP is off, none is installed or a
// site already answers on db.<tld>.
func (d *Daemon) adminerPHP(cfg config.Config, views []SiteView, installed []string) string {
	if cfg.PHPOff || len(installed) == 0 {
		return ""
	}
	host := adminer.Host + "." + cfg.TLD
	for _, v := range views {
		if slices.Contains(v.Domains, host) {
			return "" // the site wins
		}
	}
	if slices.Contains(installed, cfg.DefaultPHP) {
		return cfg.DefaultPHP
	}
	return installed[len(installed)-1]
}

// adminerRoute writes Adminer's files and returns its web route, nil when
// it isn't served.
func (d *Daemon) adminerRoute(cfg config.Config, version string, login mariadb.Login) *web.Adminer {
	if version == "" || login.User == "" {
		return nil
	}
	l := adminer.Login{Host: "127.0.0.1", Port: cfg.Ports.MariaDB, User: login.User, Password: login.Password}
	if err := adminer.Write(d.Root, l); err != nil {
		d.Log.Printf("adminer: %v", err)
		return nil
	}
	return &web.Adminer{Host: adminer.Host + "." + cfg.TLD, Root: adminer.Dir(d.Root), Socket: php.Socket(d.Root, version)}
}
