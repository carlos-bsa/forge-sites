package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"forgesites/internal/api"
	"forgesites/internal/client"
	"forgesites/internal/mariadb"
	"forgesites/internal/pantheon"
	"forgesites/internal/project"
	"forgesites/internal/setup"
	"forgesites/internal/shim"
)

const pantheonUsage = `usage:
  forgesites pantheon status [--json]      Terminus, its login and the SSH key
  forgesites pantheon install              download Terminus and wp-cli
  forgesites pantheon login                log in with a machine token read from stdin
  forgesites pantheon login --email=<e>    log in with a token Terminus already saved
  forgesites pantheon logout               log out of every account (Terminus forgets all tokens)
  forgesites pantheon forget <email>       log one account out (forget its token)
  forgesites pantheon key                  add the logged-in account's SSH key to Pantheon (creates one if needed)
  forgesites pantheon keys [--json]        public keys in ~/.ssh
  forgesites pantheon use-key <email> <file.pub|new>   pick an account's SSH key (new = create one)
  forgesites pantheon sites [--json]       Pantheon sites your account can reach
  forgesites pantheon envs <site> [--json] a Pantheon site's environments
  forgesites pantheon link <site> <pantheon-site>   ("" unlinks)
  forgesites pantheon pull <site> --from <env> [--db] [--files] [--no-backup]
  forgesites pantheon push <site> --to <env> [--db] [--files] [--no-backup]
  forgesites pantheon prepare              (as root) install rsync, ssh and PHP extensions Terminus needs
  forgesites terminus <args...>            run Terminus itself`

func pantheonCmd(root string, args []string) error {
	if len(args) == 0 {
		return errors.New(pantheonUsage)
	}
	asJSON := len(args) > 1 && args[len(args)-1] == "--json"
	if asJSON {
		args = args[:len(args)-1]
	}
	printJSON := func(v any) error {
		out, _ := json.MarshalIndent(v, "", "  ")
		fmt.Println(string(out))
		return nil
	}
	switch args[0] {
	case "status":
		st := pantheon.GetStatus(root)
		if asJSON {
			return printJSON(st)
		}
		switch {
		case !st.Installed:
			fmt.Println("Terminus isn't installed (forgesites pantheon install)")
		case st.LoggedIn:
			fmt.Printf("Terminus %s (PHP %s), logged in as %s\n", st.Version, st.PHP, st.Email)
		default:
			fmt.Printf("Terminus %s (PHP %s), not logged in\n", st.Version, st.PHP)
		}
		if st.SSHKey != "" {
			fmt.Printf("SSH key %s (added to Pantheon by ForgeSites: %v)\n", st.SSHKey, st.KeyAdded)
		}
		if len(st.Missing) > 0 {
			fmt.Println("Missing:", strings.Join(st.Missing, ", "))
		}
		if st.Error != "" {
			fmt.Println("!", st.Error)
		}
		return nil
	case "install":
		return pantheon.Install(&http.Client{Timeout: 5 * time.Minute}, root, os.Stdout)
	case "prepare":
		return pantheonPrepare()
	case "login":
		if len(args) == 2 && strings.HasPrefix(args[1], "--email=") {
			email, err := pantheon.LoginSaved(root, strings.TrimPrefix(args[1], "--email="))
			if err != nil {
				return err
			}
			fmt.Println("Logged in to Pantheon as", email)
			return nil
		}
		token, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		email, err := pantheon.Login(root, token)
		if err != nil {
			return err
		}
		fmt.Println("Logged in to Pantheon as", email)
		return nil
	case "logout":
		if err := pantheon.Logout(root); err != nil {
			return err
		}
		fmt.Println("Logged out of Pantheon")
		return nil
	case "key":
		return pantheon.EnsureKey(os.Stdout, root, true)
	case "keys":
		keys := pantheon.PublicKeys()
		if asJSON {
			if keys == nil {
				keys = []string{}
			}
			return printJSON(keys)
		}
		fmt.Println(strings.Join(keys, "\n"))
		return nil
	case "use-key":
		if len(args) != 3 {
			return errors.New("usage: forgesites pantheon use-key <email> <file.pub|new>")
		}
		pub, err := pantheon.UseKey(os.Stdout, root, args[1], args[2])
		if err != nil {
			return err
		}
		fmt.Println(args[1], "uses", pub)
		return nil
	case "forget":
		if len(args) != 2 {
			return errors.New("usage: forgesites pantheon forget <email>")
		}
		if err := pantheon.Forget(root, args[1]); err != nil {
			return err
		}
		fmt.Println("Logged", args[1], "out of Pantheon")
		return nil
	case "sites":
		sites, err := pantheon.Sites(root)
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(sites)
		}
		for _, s := range sites {
			fmt.Printf("%s\t%s\n", s.Name, s.Framework)
		}
		return nil
	case "envs":
		if len(args) != 2 {
			return errors.New("usage: forgesites pantheon envs <pantheon-site>")
		}
		envs, err := pantheon.Envs(root, args[1])
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(envs)
		}
		fmt.Println(strings.Join(envs, "\n"))
		return nil
	case "link":
		if len(args) != 3 {
			return errors.New("usage: forgesites pantheon link <site> <pantheon-site>")
		}
		return call(root, "POST", "/v1/sites/"+args[1]+"/pantheon", map[string]string{"site": args[2]},
			args[1]+" linked to Pantheon site "+dash(args[2]))
	case "pull", "push":
		return pantheonSync(root, args[0], args[1:])
	default:
		return errors.New(pantheonUsage)
	}
}

func pantheonSync(root, verb string, args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return errors.New(pantheonUsage)
	}
	site := args[0]
	fs := flag.NewFlagSet(verb, flag.ContinueOnError)
	envFlag := map[string]string{"pull": "from", "push": "to"}[verb]
	env := fs.String(envFlag, "", "Pantheon environment")
	db := fs.Bool("db", false, "the database")
	files := fs.Bool("files", false, "the uploaded files")
	noBackup := fs.Bool("no-backup", false, "skip the backup")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *env == "" {
		return fmt.Errorf("say which environment with --%s", envFlag)
	}
	l, panSite, err := localSite(root, site)
	if err != nil {
		return err
	}
	o := pantheon.Options{Site: panSite, Env: *env, DB: *db, Files: *files, Backup: !*noBackup}
	if verb == "pull" {
		return pantheon.Pull(os.Stdout, root, l, o)
	}
	return pantheon.Push(os.Stdout, root, l, o)
}

// localSite gathers what a pull or push needs about a ForgeSites site.
func localSite(root, name string) (pantheon.Local, string, error) {
	l, pan, err := siteInfo(root, name)
	if err == nil && pan == "" {
		err = fmt.Errorf("%s isn't linked to a Pantheon site (forgesites pantheon link %s <pantheon-site>)", name, name)
	}
	return l, pan, err
}

// siteInfo describes a ForgeSites site and the Pantheon site it is linked to.
func siteInfo(root, name string) (pantheon.Local, string, error) {
	c, err := client.Local(root)
	if err != nil {
		return pantheon.Local{}, "", err
	}
	var views []api.SiteView
	if err := c.Do("GET", "/v1/sites", nil, &views); err != nil {
		return pantheon.Local{}, "", err
	}
	var st api.Status
	if err := c.Do("GET", "/v1/status", nil, &st); err != nil {
		return pantheon.Local{}, "", err
	}
	for _, v := range views {
		if v.Name != name {
			continue
		}
		if st.DBUser == "" {
			return pantheon.Local{}, "", errors.New("ForgeSites has no MariaDB login yet; set up MariaDB first")
		}
		info := project.Inspect(v.Path)
		_, phpBin := shim.Resolve(root, v.Path)
		return pantheon.Local{
			Name: v.Name, Dir: joinDir(v.Path, info.Docroot), WordPress: v.Kind == project.WordPress,
			Domain: siteHost(v), Secure: v.Secure, DB: v.DB, DBHost: v.DBHost,
			DBUser: st.DBUser, DBPass: st.DBPassword,
			DBClient: mariadb.SystemClient(mariadb.Login{}).Bin, PHP: phpBin,
		}, v.Pantheon, nil
	}
	return pantheon.Local{}, "", fmt.Errorf("no site called %s", name)
}

func joinDir(path, docroot string) string {
	if docroot == "" {
		return path
	}
	return path + "/" + strings.Trim(docroot, "/")
}

// pantheonPrepare (as root) installs what Terminus and the file sync need,
// and puts `terminus` and `wp` on PATH when nothing else is there.
func pantheonPrepare() error {
	if os.Geteuid() != 0 {
		return errors.New("run this as root")
	}
	var pkgs []string
	if _, err := exec.LookPath("rsync"); err != nil {
		pkgs = append(pkgs, "rsync")
	}
	if _, err := exec.LookPath("ssh"); err != nil {
		pkgs = append(pkgs, "openssh-client")
	}
	bin, v, err := pantheon.PHP()
	if err != nil {
		return err
	}
	exts := pantheon.MissingExtensions(bin)
	if len(pkgs) > 0 {
		fmt.Println("Installing", strings.Join(pkgs, ", "))
		if err := setup.AptInstall(pkgs); err != nil {
			return err
		}
	}
	if len(exts) > 0 {
		if err := setup.InstallExtensions(v, exts); err != nil {
			return err
		}
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	for name, sub := range map[string]string{"terminus": "terminus", "wp": "wp"} {
		p := "/usr/local/bin/" + name
		if _, err := exec.LookPath(name); err == nil {
			// Ours, or SiteMan's from before the rename (rewritten here).
			if data, _ := os.ReadFile(p); !strings.Contains(string(data), "forgesites") && !strings.Contains(string(data), "siteman") {
				continue // someone else's terminus or wp
			}
		}
		script := fmt.Sprintf("#!/bin/sh\n# Added by ForgeSites\nexec %s %s \"$@\"\n", self, sub)
		if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
			return err
		}
	}
	return nil
}

// terminusCmd runs Terminus as typed, in this terminal.
func terminusCmd(root string, args []string) error {
	cmd, err := pantheon.Command(context.Background(), root, args...)
	if err != nil {
		return err
	}
	return passthrough(cmd)
}

// wpCmd runs wp-cli with the PHP of the site this folder belongs to.
func wpCmd(root string, args []string) error {
	dir, _ := os.Getwd()
	_, bin := shim.Resolve(root, dir)
	wp, own := pantheon.WPBin(root)
	if wp == "" {
		return errors.New("wp-cli isn't installed; install it from ForgeSites' Pantheon page")
	}
	cmd := exec.Command(wp, args...)
	if own {
		cmd = exec.Command(bin, append(append(shim.EnvArgs(root, dir), wp), args...)...)
	}
	return passthrough(cmd)
}

func passthrough(cmd *exec.Cmd) error {
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			os.Exit(ee.ExitCode())
		}
		return err
	}
	return nil
}

// siteHost is the site's address as its links use it: the domain, plus the
// port when ForgeSites serves on one other than 80/443.
func siteHost(v api.SiteView) string {
	if u, err := url.Parse(v.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return v.Domains[0]
}

const importUsage = `usage: forgesites db import <site> --lando
       forgesites db import <site> --local-db <database>        (as root)
       forgesites db import <site> --server host:port --user U --database D
                                (password in FORGESITES_IMPORT_PASSWORD)
       forgesites db import <site> --file dump.sql[.gz]
Replaces the site's database (after a snapshot) and, for WordPress, moves
its URLs to the site's .test address.`

func dbImport(root string, args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return errors.New(importUsage)
	}
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	var src pantheon.Source
	fs.BoolVar(&src.Lando, "lando", false, "the Lando app in the site's folder")
	fs.StringVar(&src.LocalDB, "local-db", "", "a database on this computer's MariaDB")
	fs.StringVar(&src.Server, "server", "", "host:port of another server")
	fs.StringVar(&src.User, "user", "", "login on --server")
	fs.StringVar(&src.DB, "database", "", "database on --server")
	fs.StringVar(&src.File, "file", "", ".sql or .sql.gz file")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	src.Pass = os.Getenv("FORGESITES_IMPORT_PASSWORD")
	n := 0
	for _, set := range []bool{src.Lando, src.LocalDB != "", src.Server != "", src.File != ""} {
		if set {
			n++
		}
	}
	if n != 1 {
		return errors.New(importUsage)
	}
	l, _, err := siteInfo(root, args[0])
	if err != nil {
		return err
	}
	fmt.Printf("== Importing %s into %s\n", src, l.Name)
	return pantheon.Import(os.Stdout, root, l, src)
}
