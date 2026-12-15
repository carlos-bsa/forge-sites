package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"forgesites/internal/node"
)

const nodeUsage = `usage:
  forgesites node status [--json]          nvm, the installed Node versions and the default
  forgesites node available [--all] [--json]   versions nvm can install (LTS lines unless --all)
  forgesites node install <version>        e.g. 22, lts/iron, v20.11.1
  forgesites node uninstall <version>      an installed version, e.g. v20.11.1
  forgesites node default <version>        make it nvm's default
  forgesites node install-nvm              install nvm itself`

func nodeCmd(args []string) error {
	if len(args) == 0 {
		return errors.New(nodeUsage)
	}
	asJSON, all := false, false
	var rest []string
	for _, a := range args[1:] {
		switch a {
		case "--json":
			asJSON = true
		case "--all":
			all = true
		default:
			rest = append(rest, a)
		}
	}
	printJSON := func(v any) error {
		out, _ := json.MarshalIndent(v, "", "  ")
		fmt.Println(string(out))
		return nil
	}
	one := func() (string, error) {
		if len(rest) != 1 {
			return "", errors.New(nodeUsage)
		}
		return rest[0], nil
	}
	switch args[0] {
	case "status":
		st := node.GetStatus()
		if asJSON {
			return printJSON(st)
		}
		if !st.NVM {
			fmt.Println("nvm isn't installed (forgesites node install-nvm)")
			return nil
		}
		fmt.Printf("nvm %s in %s\n", st.Version, st.NVMDir)
		for _, v := range st.Installed {
			mark := ""
			if v == st.Default {
				mark = "  (default)"
			}
			fmt.Println(v + mark)
		}
		return nil
	case "available":
		list, err := node.Available(all)
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(list)
		}
		fmt.Println(strings.Join(list, "\n"))
		return nil
	case "install":
		v, err := one()
		if err != nil {
			return err
		}
		return node.Install(os.Stdout, v)
	case "uninstall":
		v, err := one()
		if err != nil {
			return err
		}
		return node.Uninstall(os.Stdout, v)
	case "default":
		v, err := one()
		if err != nil {
			return err
		}
		return node.SetDefault(os.Stdout, v)
	case "install-nvm":
		return node.InstallNVM(os.Stdout)
	}
	return errors.New(nodeUsage)
}
