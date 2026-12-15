package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"forgesites/internal/pantheon"
)

const wpengineUsage = `usage (WP Engine is pull only; nothing is ever sent to it):
  forgesites wpengine keys                       SSH keys ForgeSites tries
  forgesites wpengine link <site> <install>      link an install (finds the key that gets in)
  forgesites wpengine unlink <site> <install>
  forgesites wpengine pull <site> --from <install> [--db] [--uploads] [--code]
  forgesites media <site> on [address] | off     load missing uploads from live`

func wpengineCmd(root string, args []string) error {
	if len(args) == 0 {
		return errors.New(wpengineUsage)
	}
	switch args[0] {
	case "keys":
		for _, k := range pantheon.SSHKeys() {
			fmt.Println(k + ".pub")
		}
		return nil
	case "link":
		if len(args) != 3 {
			return errors.New("usage: forgesites wpengine link <site> <install>")
		}
		return call(root, "POST", "/v1/sites/"+args[1]+"/wpengine", map[string]string{"install": args[2]},
			args[1]+" linked to WP Engine install "+args[2])
	case "unlink":
		if len(args) != 3 {
			return errors.New("usage: forgesites wpengine unlink <site> <install>")
		}
		return call(root, "DELETE", "/v1/sites/"+args[1]+"/wpengine/"+args[2], nil, args[2]+" unlinked from "+args[1])
	case "pull":
		return wpenginePull(root, args[1:])
	default:
		return errors.New(wpengineUsage)
	}
}

func wpenginePull(root string, args []string) error {
	if len(args) == 0 || args[0] == "" || args[0][0] == '-' {
		return errors.New(wpengineUsage)
	}
	site := args[0]
	fs := flag.NewFlagSet("pull", flag.ContinueOnError)
	from := fs.String("from", "", "WP Engine install")
	db := fs.Bool("db", false, "the database")
	uploads := fs.Bool("uploads", false, "wp-content/uploads")
	code := fs.Bool("code", false, "plugins, themes and mu-plugins")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *from == "" {
		return errors.New("say which install with --from")
	}
	l, _, err := siteInfo(root, site)
	if err != nil {
		return err
	}
	return pantheon.PullWPE(os.Stdout, root, l, pantheon.WPEOptions{Install: *from, DB: *db, Uploads: *uploads, Code: *code})
}

func mediaCmd(root string, args []string) error {
	if len(args) < 2 || len(args) > 3 || (args[1] != "on" && args[1] != "off") || (args[1] == "off" && len(args) == 3) {
		return errors.New("usage: forgesites media <site> on [address] | off")
	}
	body := map[string]any{"on": args[1] == "on", "from": ""}
	if len(args) == 3 {
		body["from"] = args[2]
	}
	return call(root, "POST", "/v1/sites/"+args[0]+"/media", body, "media from live "+args[1]+" for "+args[0])
}
