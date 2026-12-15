package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"forgesites/internal/api"
	"forgesites/internal/config"
	"forgesites/internal/gitclone"
	"forgesites/internal/paths"
	"forgesites/internal/php"
)

// cloneCmd: forgesites clone <address> [--https|--ssh] [--folder f] [--name n]
// [--php v] [--secure]. It clones into the first sites folder and adds the
// site.
func cloneCmd(root string, args []string) error {
	fs := flag.NewFlagSet("clone", flag.ContinueOnError)
	useHTTPS := fs.Bool("https", false, "clone over HTTPS")
	useSSH := fs.Bool("ssh", false, "clone over SSH (the default)")
	folder := fs.String("folder", "", "folder name (default: the repository's name)")
	name := fs.String("name", "", "site name (default: the folder name)")
	phpV := fs.String("php", "", "PHP version (default: from the project)")
	secure := fs.Bool("secure", false, "serve over HTTPS")
	address := ""
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		address, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if address == "" && fs.NArg() == 1 {
		address = fs.Arg(0)
	}
	if address == "" || (*useHTTPS && *useSSH) {
		return errors.New("usage: forgesites clone <repository address> [--ssh|--https] [--folder f] [--name n] [--php 8.3] [--secure]")
	}
	repo, err := gitclone.Parse(address)
	if err != nil {
		return err
	}
	if *phpV != "" && !php.ValidVersion(*phpV) {
		return fmt.Errorf("invalid PHP version %q", *phpV)
	}
	dir := *folder
	if dir == "" {
		dir = repo.Name()
	}
	if dir != filepath.Base(dir) || dir == "." || dir == ".." || dir[0] == '.' || dir[0] == '-' {
		return fmt.Errorf("invalid folder name %q", dir)
	}
	store, err := config.Open(paths.Config(root))
	if err != nil {
		return err
	}
	cfg := store.Get()
	if len(cfg.ScanFolders) == 0 {
		return errors.New("no sites folder is set (General page)")
	}
	dest := filepath.Join(cfg.ScanFolders[0], dir)
	src := repo.SSH()
	if *useHTTPS {
		src = repo.HTTPS()
	}
	fmt.Printf("== Cloning %s into %s\n", src, dest)
	if err := gitclone.Clone(src, dest, os.Stdout); err != nil {
		return err
	}
	fmt.Println("== Adding the site")
	if *name != "" || *phpV != "" || *secure {
		if err := call(root, "POST", "/v1/sites", api.AddRequest{Path: dest, Name: *name, PHP: *phpV, Secure: *secure}, ""); err != nil {
			return err
		}
	} else if err := call(root, "POST", "/v1/sync", nil, ""); err != nil {
		return err
	}
	site := *name
	if site == "" {
		site = config.Slug(dir)
	}
	fmt.Printf("Done: %s is the site %s.%s\n", dest, site, cfg.TLD)
	return nil
}

// sshKeyCmd prints the user's SSH public key; --create makes one if none.
func sshKeyCmd(args []string) error {
	create := len(args) == 1 && args[0] == "--create"
	if len(args) > 0 && !create {
		return errors.New("usage: forgesites ssh-key [--create]")
	}
	key, err := gitclone.PublicKey(create)
	if err != nil {
		return err
	}
	fmt.Println(key)
	return nil
}
