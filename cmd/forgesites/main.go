// Command forgesites is ForgeSites' CLI. `forgesites daemon` runs the daemon itself;
// every other command talks to it over the local API.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"forgesites/internal/api"
	"forgesites/internal/client"
	"forgesites/internal/daemon"
	"forgesites/internal/doctor"
	"forgesites/internal/mailpit"
	"forgesites/internal/mariadb"
	"forgesites/internal/paths"
	"forgesites/internal/php"
	"forgesites/internal/sendmail"
	"forgesites/internal/setup"
	"forgesites/internal/shim"
)

const usage = `ForgeSites: local WordPress and PHP sites in WSL, without Lando.

Usage:
  forgesites sites                         list every site
  forgesites add [path] [--name n] [--php 8.3] [--secure]
                                        serve a folder as <name>.test
  forgesites clone <repo> [--ssh|--https] [--folder f] [--name n] [--php 8.3] [--secure]
                                        clone a repository into the sites folder and add it
  forgesites ssh-key [--create]            your SSH public key (to add to Bitbucket)
  forgesites remove <name>                 stop serving a site you added
  forgesites php list                      PHP versions installed from the ondrej PPA
  forgesites php use <version> [site]      pin a site to a PHP version ("project" to follow its files)
  forgesites php install <version>         install a PHP version with apt (asks for sudo)
  forgesites php which                     the PHP that "php" runs in this folder
  forgesites php ext <version>             extensions installed and available for a version
  forgesites php ext install <version> <ext...>
                                        install extensions (redis, xdebug...) with apt
  forgesites db list                       MariaDB versions ForgeSites can use
  forgesites db install <version>          download a MariaDB release from mariadb.org (no sudo)
  forgesites db use <version>              use that MariaDB for every site
  forgesites db use <version> <site>       move one site to another version ("default" to undo)
  forgesites db stop | start               stop MariaDB (it stays off) or start it again
  forgesites wpconfig <site> [--replace]   write the site's wp-config-local.php now
  forgesites parts [web=on|off dns=... php=... mail=... redis=... search=...] [--config]
                                        show or switch ForgeSites' parts (--config: only
                                        write the choice, for the next start)
  forgesites mail                          Mailpit's state and inbox address
  forgesites mail install                  download Mailpit, which catches the sites' email
  forgesites redis [install]               Redis's state; install installs it with apt (as root)
  forgesites search [install 8|7] [use <version>]
                                        Elasticsearch's state; install downloads Elastic's build
  forgesites ai status|install|update|connect|disconnect
                                        Claude Code, and ForgeSites' tools in it
  forgesites mcp                           ForgeSites' MCP server for AI tools (stdio)
  forgesites snapshot list|take|restore|delete <site> ...
                                        save and restore a site's database
  forgesites node ...                      Node versions with nvm: status, install, uninstall, default
  forgesites video ...                     compress a video with ffmpeg (forgesites video help)
  forgesites pantheon ...                  Terminus login, and pull/push a site's database and files
                                        (forgesites pantheon help for the details)
  forgesites wpengine ...                  link WP Engine installs and pull from them (pull only)
  forgesites media <site> on [addr] | off  load uploads missing here from the live site
  forgesites terminus <args...>            run Terminus (installed by ForgeSites)
  forgesites wp <args...>                  run wp-cli with the site's PHP
  forgesites secure <site> / unsecure <site>
  forgesites status                        daemon, processes and last error
  forgesites doctor                        check ports, PHP, DNS and the daemon
  forgesites setup                         install the systemd unit and DNS drop-in (asks for sudo)
  forgesites start | stop | restart        control the daemon's systemd unit
  forgesites uninstall --for <user> [--delete-data]
                                        remove ForgeSites' service and files (as root)
  forgesites daemon                        run the daemon in this terminal
`

func main() {
	log.SetFlags(0)
	// Linked as /usr/local/bin/php: run the PHP of the site we are in.
	if filepath.Base(os.Args[0]) == "php" {
		if err := shim.Exec(paths.Root(), os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "forgesites php:", err)
			os.Exit(1)
		}
		return
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "forgesites:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(usage)
		return nil
	}
	root := paths.Root()
	switch args[0] {
	case "daemon":
		return runDaemon(root)
	case "sites":
		return sites(root)
	case "add":
		return add(root, args[1:])
	case "remove":
		if len(args) != 2 {
			return errors.New("usage: forgesites remove <name>")
		}
		return call(root, "DELETE", "/v1/sites/"+args[1], nil, "removed "+args[1])
	case "php":
		return phpCmd(root, args[1:])
	case "db":
		return dbCmd(root, args[1:])
	case "mail":
		return mailCmd(root, args[1:])
	case "parts":
		return partsCmd(root, args[1:])
	case "redis":
		return redisCmd(root, args[1:])
	case "clone":
		return cloneCmd(root, args[1:])
	case "ssh-key":
		return sshKeyCmd(args[1:])
	case "search":
		return searchCmd(root, args[1:])
	case "mcp":
		return mcpCmd(root)
	case "ai":
		return aiCmd(args[1:])
	case "snapshot":
		return snapshotCmd(root, args[1:])
	case "node":
		return nodeCmd(args[1:])
	case "video":
		return videoCmd(root, args[1:])
	case "pantheon":
		return pantheonCmd(root, args[1:])
	case "wpengine":
		return wpengineCmd(root, args[1:])
	case "media":
		return mediaCmd(root, args[1:])
	case "terminus":
		return terminusCmd(root, args[1:])
	case "wp":
		return wpCmd(root, args[1:])
	case "sendmail":
		return sendmailCmd(args[1:])
	case "wpconfig":
		if len(args) < 2 || len(args) > 3 || (len(args) == 3 && args[2] != "--replace") {
			return errors.New("usage: forgesites wpconfig <site> [--replace]")
		}
		return call(root, "POST", "/v1/sites/"+args[1]+"/wpconfig",
			map[string]bool{"replace": len(args) == 3}, "local config written for "+args[1])
	case "secure", "unsecure":
		if len(args) != 2 {
			return fmt.Errorf("usage: forgesites %s <site>", args[0])
		}
		return call(root, "POST", "/v1/sites/"+args[1]+"/secure",
			map[string]bool{"secure": args[0] == "secure"}, args[0]+"d "+args[1])
	case "status":
		return status(root)
	case "doctor":
		return doctor.Run(os.Stdout, root)
	case "setup":
		switch {
		case len(args) == 3 && args[1] == "--for":
			return setup.RunFor(args[2])
		case len(args) == 2 && args[1] == "--enable-systemd":
			return setup.EnableSystemd()
		case len(args) == 1:
			return setup.Run(root)
		}
		return errors.New("usage: forgesites setup | setup --for <user> (as root) | setup --enable-systemd (as root)")
	case "uninstall":
		user, del := "", false
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--for" && i+1 < len(args):
				user = args[i+1]
				i++
			case args[i] == "--delete-data":
				del = true
			default:
				return errors.New("usage: forgesites uninstall --for <user> [--delete-data] (as root)")
			}
		}
		if user == "" {
			return errors.New("usage: forgesites uninstall --for <user> [--delete-data] (as root)")
		}
		return setup.Uninstall(user, del)
	case "version":
		fmt.Println("forgesites", api.Version)
		return nil
	case "start", "stop", "restart":
		return setup.Systemctl(args[0])
	default:
		return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
	}
}

func runDaemon(root string) error {
	logger := log.New(os.Stderr, "forgesitesd: ", log.LstdFlags)
	d, err := daemon.New(root, logger)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger.Printf("data in %s", root)
	return d.Run(ctx, 10*time.Second)
}

func sites(root string) error {
	c, err := client.Local(root)
	if err != nil {
		return err
	}
	var views []api.SiteView
	if err := c.Do("GET", "/v1/sites", nil, &views); err != nil {
		return err
	}
	if len(views) == 0 {
		fmt.Println("No sites yet. Put a project in a scan folder, or run `forgesites add <folder>`.")
		return nil
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "SITE\tURL\tKIND\tPHP\tDB\tHOST\tPATH")
	for _, v := range views {
		phpCol := v.PHP.Version + " (" + v.PHP.Source + ")"
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", v.Name, v.URL, v.Kind, phpCol, v.DB, dash(string(v.Host)), v.Path)
	}
	tw.Flush()
	for _, v := range views {
		for _, p := range v.Problems {
			fmt.Printf("! %s: %s\n", v.Name, p)
		}
	}
	return nil
}

func add(root string, args []string) error {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	name := fs.String("name", "", "site name (default: the folder name)")
	phpV := fs.String("php", "", "PHP version for this site (default: from the project, or the default)")
	secure := fs.Bool("secure", false, "serve over HTTPS")
	path := "."
	// Allow the path before or after the flags.
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		path, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		path = fs.Arg(0)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	req := api.AddRequest{Path: abs, Name: *name, PHP: *phpV, Secure: *secure}
	return call(root, "POST", "/v1/sites", req, "added "+abs)
}

func phpCmd(root string, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: forgesites php list | use <version> [site] | install <version>")
	}
	switch args[0] {
	case "list":
		inst := php.Installed()
		if len(inst) == 0 {
			fmt.Println("No PHP-FPM versions installed. Try `forgesites php install 8.3`.")
			return nil
		}
		for _, v := range inst {
			fmt.Printf("%s\t%s\n", v, php.FPM(v))
		}
		return nil
	case "which":
		dir, _ := os.Getwd()
		choice, bin := shim.Resolve(root, dir)
		fmt.Printf("PHP %s (%s): %s\n", choice.Version, choice.Source, bin)
		return nil
	case "install":
		if len(args) != 2 || !php.ValidVersion(args[1]) {
			return errors.New("usage: forgesites php install <version>, e.g. 8.3")
		}
		return setup.InstallPHP(args[1])
	case "ext":
		// forgesites php ext <version> | ext install <version> <name...>
		if len(args) == 2 && php.ValidVersion(args[1]) {
			exts, err := php.Extensions(args[1])
			if err != nil {
				return err
			}
			for _, e := range exts {
				fmt.Printf("%s\t%s\n", e.Name, map[bool]string{true: "installed", false: "available"}[e.Installed])
			}
			return nil
		}
		if len(args) >= 4 && args[1] == "install" {
			if err := setup.InstallExtensions(args[2], args[3:]); err != nil {
				return err
			}
			if os.Geteuid() != 0 { // as root (from the app) the app restarts PHP itself
				return call(root, "POST", "/v1/php/"+args[2]+"/reload", nil, "PHP "+args[2]+" restarted")
			}
			return nil
		}
		return errors.New("usage: forgesites php ext <version> | php ext install <version> <extension...>")
	case "reload":
		if len(args) != 2 || !php.ValidVersion(args[1]) {
			return errors.New("usage: forgesites php reload <version>")
		}
		return call(root, "POST", "/v1/php/"+args[1]+"/reload", nil, "PHP "+args[1]+" restarted")
	case "use":
		if len(args) < 2 {
			return errors.New("usage: forgesites php use <version|project> [site]")
		}
		version := args[1]
		if version == "project" || version == "default" {
			version = ""
		} else if !php.ValidVersion(version) {
			return fmt.Errorf("invalid PHP version %q", version)
		}
		site := ""
		if len(args) > 2 {
			site = args[2]
		} else {
			wd, _ := os.Getwd()
			site = siteFor(root, wd)
			if site == "" {
				return errors.New("not inside a site's folder: name the site, e.g. `forgesites php use 8.2 acme`")
			}
		}
		return call(root, "POST", "/v1/sites/"+site+"/php", map[string]string{"version": version},
			fmt.Sprintf("%s now uses PHP %s", site, dash(version)))
	default:
		return fmt.Errorf("unknown php command %q", args[0])
	}
}

// siteFor finds the site whose folder contains dir.
func siteFor(root, dir string) string {
	c, err := client.Local(root)
	if err != nil {
		return ""
	}
	var views []api.SiteView
	if c.Do("GET", "/v1/sites", nil, &views) != nil {
		return ""
	}
	best := ""
	bestLen := 0
	for _, v := range views {
		if (dir == v.Path || strings.HasPrefix(dir, v.Path+string(filepath.Separator))) && len(v.Path) > bestLen {
			best, bestLen = v.Name, len(v.Path)
		}
	}
	return best
}

func status(root string) error {
	c, err := client.Local(root)
	if err != nil {
		return err
	}
	var st api.Status
	if err := c.Do("GET", "/v1/status", nil, &st); err != nil {
		return err
	}
	out, _ := json.MarshalIndent(st, "", "  ")
	fmt.Println(string(out))
	return nil
}

func call(root, method, path string, body any, done string) error {
	c, err := client.Local(root)
	if err != nil {
		return err
	}
	if err := c.Do(method, path, body, nil); err != nil {
		return err
	}
	if done != "" {
		fmt.Println(done)
	}
	return nil
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func dbCmd(root string, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: forgesites db list | install <version> | use <version>")
	}
	switch args[0] {
	case "list":
		if r, err := mariadb.FindSystem(); err == nil {
			fmt.Printf("%s\tsystem\t%s\n", r.Version, r.Server)
		}
		for _, v := range mariadb.Installed(root) {
			fmt.Printf("%s\tdownloaded\t%s\n", v, paths.MariaDB(root, v))
		}
		return nil
	case "stop", "start":
		// Ubuntu's server is systemd's: switch it (and keep it that way), then tell the daemon.
		on := args[0] == "start"
		if _, err := mariadb.FindSystem(); err == nil {
			verb := []string{"systemctl", "disable", "--now", "mariadb"}
			if on {
				verb = []string{"systemctl", "enable", "--now", "mariadb"}
			}
			if os.Geteuid() != 0 {
				verb = append([]string{"sudo"}, verb...)
			}
			cmd := exec.Command(verb[0], verb[1:]...)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				return err
			}
		}
		if os.Geteuid() == 0 {
			return nil // as root (from the app) the app tells the daemon itself
		}
		return call(root, "POST", "/v1/mariadb/power", map[string]bool{"on": on}, map[bool]string{true: "MariaDB started", false: "MariaDB stopped (it stays off until you start it)"}[on])
	case "grant":
		// As root, from setup: create ForgeSites' user in the system MariaDB.
		if len(args) != 3 || args[1] != "--for" {
			return errors.New("usage: forgesites db grant --for <user> (as root)")
		}
		v, err := setup.GrantMariaDB(args[2])
		if err == nil && v != "" {
			fmt.Printf("MariaDB %s (system): ForgeSites' user is ready\n", v)
		}
		return err
	case "import":
		return dbImport(root, args[1:])
	case "install":
		if len(args) != 2 || !php.ValidVersion(args[1]) {
			return errors.New("usage: forgesites db install <version>, e.g. 10.6")
		}
		return mariadb.Install(&http.Client{Timeout: 30 * time.Minute}, root, args[1], os.Stdout)
	case "use":
		if len(args) == 3 {
			v := args[1]
			if v == "default" {
				v = ""
			} else if !php.ValidVersion(v) {
				return errors.New("usage: forgesites db use <version|default> <site>")
			}
			return call(root, "POST", "/v1/sites/"+args[2]+"/mariadb", map[string]string{"version": v},
				args[2]+" now uses MariaDB "+args[1])
		}
		if len(args) != 2 || !php.ValidVersion(args[1]) {
			return errors.New("usage: forgesites db use <version> [site], e.g. 10.6")
		}
		return call(root, "POST", "/v1/mariadb", map[string]string{"version": args[1]},
			"every site now uses MariaDB "+args[1]+" (each version keeps its own data)")
	}
	return fmt.Errorf("unknown db command %q", args[0])
}

func mailCmd(root string, args []string) error {
	if len(args) == 1 && args[0] == "install" {
		if err := mailpit.Install(&http.Client{Timeout: 10 * time.Minute}, root, os.Stdout); err != nil {
			return err
		}
		_ = call(root, "POST", "/v1/sync", nil, "")
		return nil
	}
	if len(args) != 0 {
		return errors.New("usage: forgesites mail [install]")
	}
	c, err := client.Local(root)
	if err != nil {
		return err
	}
	var st api.Status
	if err := c.Do("GET", "/v1/status", nil, &st); err != nil {
		return err
	}
	if !st.Mail.Installed {
		fmt.Println("Mailpit is not installed: forgesites mail install")
		return nil
	}
	fmt.Printf("Mailpit running: %v\nInbox: %s\nSMTP:  %s\n", st.Mail.Running, st.Mail.URL, st.Mail.SMTP)
	return nil
}

// sendmailCmd is PHP's sendmail_path: `forgesites sendmail --smtp host:port -t -i`.
func sendmailCmd(args []string) error {
	addr := "127.0.0.1:1025"
	if len(args) >= 2 && args[0] == "--smtp" {
		addr, args = args[1], args[2:]
	}
	return sendmail.Run(addr, args, os.Stdin)
}
