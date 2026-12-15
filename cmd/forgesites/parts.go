package main

import (
	"errors"
	"fmt"
	"strings"

	"forgesites/internal/api"
	"forgesites/internal/client"
	"forgesites/internal/config"
	"forgesites/internal/paths"
)

// partsCmd shows ForgeSites' parts or switches them: forgesites parts web=off.
// With --config it only writes config.json, which the app does before it
// starts ForgeSites, so parts you didn't ask for never start at all.
func partsCmd(root string, args []string) error {
	want := map[string]bool{}
	onlyConfig := false
	for _, a := range args {
		if a == "--config" {
			onlyConfig = true
			continue
		}
		name, val, ok := strings.Cut(a, "=")
		if !ok || (val != "on" && val != "off") {
			return errors.New("usage: forgesites parts [web=on|off] [dns=on|off] [php=on|off] [mail=on|off] [redis=on|off] [search=on|off] [--config]")
		}
		want[name] = val == "on"
	}
	if onlyConfig {
		store, err := config.Open(paths.Config(root))
		if err != nil {
			return err
		}
		return store.Update(func(c *config.Config) error {
			for name, on := range want {
				if err := c.SetPart(name, on); err != nil {
					return err
				}
			}
			return nil
		})
	}
	c, err := client.Local(root)
	if err != nil {
		return err
	}
	var st api.Status
	if len(want) > 0 {
		err = c.Do("POST", "/v1/parts", want, &st)
	} else {
		err = c.Do("GET", "/v1/status", nil, &st)
	}
	if err != nil {
		return err
	}
	onOff := map[bool]string{true: "on", false: "off"}
	fmt.Printf("web     %s\ndns     %s\nphp     %s\nmail    %s\nredis   %s\nsearch  %s\n", onOff[st.Parts.Web], onOff[st.Parts.DNS],
		onOff[st.Parts.PHP], onOff[st.Parts.Mail], onOff[st.Parts.Redis], onOff[st.Parts.Search])
	return nil
}
