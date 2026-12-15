package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"forgesites/internal/api"
	"forgesites/internal/client"
	"forgesites/internal/search"
	"forgesites/internal/setup"
)

// redisCmd: forgesites redis [install].
func redisCmd(root string, args []string) error {
	if len(args) == 1 && args[0] == "install" {
		if err := setup.InstallRedis(); err != nil {
			return err
		}
		_ = call(root, "POST", "/v1/sync", nil, "")
		return nil
	}
	if len(args) != 0 {
		return errors.New("usage: forgesites redis [install]")
	}
	return serviceStatus(root, func(st api.Status) (string, api.Service) { return "Redis", st.Redis })
}

// searchCmd: forgesites search [install 8|7].
func searchCmd(root string, args []string) error {
	if len(args) == 2 && args[0] == "install" {
		v, err := search.Install(&http.Client{Timeout: 60 * time.Minute}, root, args[1], os.Stdout)
		if err != nil {
			return err
		}
		return call(root, "POST", "/v1/search/version", map[string]string{"version": v}, "ForgeSites uses Elasticsearch "+v)
	}
	if len(args) == 2 && args[0] == "use" {
		return call(root, "POST", "/v1/search/version", map[string]string{"version": args[1]}, "ForgeSites uses Elasticsearch "+args[1])
	}
	if len(args) != 0 {
		return errors.New("usage: forgesites search [install 8|7] [use <version>]")
	}
	return serviceStatus(root, func(st api.Status) (string, api.Service) { return "Elasticsearch", st.Search })
}

func serviceStatus(root string, pick func(api.Status) (string, api.Service)) error {
	c, err := client.Local(root)
	if err != nil {
		return err
	}
	var st api.Status
	if err := c.Do("GET", "/v1/status", nil, &st); err != nil {
		return err
	}
	name, s := pick(st)
	if !s.Installed {
		fmt.Println(name, "is not installed")
		return nil
	}
	state := "off"
	switch {
	case s.Ready:
		state = "running"
	case s.Running:
		state = "starting"
	}
	fmt.Printf("%s %s: %s\nHost: %s\nPort: %d\n", name, s.Version, state, s.Host, s.Port)
	if s.URL != "" {
		fmt.Println("URL: ", s.URL)
	}
	if s.Error != "" {
		fmt.Println(s.Error)
	}
	return nil
}
