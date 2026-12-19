package main

import (
	"encoding/json"
	"fmt"
)

// The developer tools first-run setup installs too: Terminus with wp-cli
// (Pantheon), Claude Code and nvm. Redis, Elasticsearch and Node versions stay
// on demand (their own pages). Each step asks the tool's own status first and
// does nothing when it's already there, so Setup stays safe to run again.

// terminusPlan says whether the Terminus step has anything to do (as root,
// `forgesites pantheon prepare`: rsync, ssh, PHP extensions) and whether it
// also downloads (`forgesites pantheon install` as the user: Terminus and
// wp-cli).
func terminusPlan(st panStatus) (todo, download bool) {
	download = !st.Installed
	for _, m := range st.Missing {
		if m == "wp-cli" {
			download = true
		} else {
			todo = true
		}
	}
	return todo || download, download
}

// toolStatus runs a `forgesites ... status --json` command as the user and
// reads its answer into v.
func toolStatus(cmd string, v any) error {
	out, err := wsl(cmd)
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(out), v); err != nil {
		return fmt.Errorf("%s: %v", cmd, err)
	}
	return nil
}

func (u *ui) toolSteps() []step {
	return []step{
		{"Terminus and wp-cli (Pantheon)", func(log func(string)) error {
			var st panStatus
			if err := toolStatus("forgesites pantheon status --json", &st); err != nil {
				return err
			}
			todo, download := terminusPlan(st)
			if !todo {
				log("Terminus and wp-cli are ready")
				return nil
			}
			user, err := wslUser()
			if err != nil {
				return err
			}
			script := "forgesites pantheon prepare"
			if download {
				script += " && runuser -l " + shq(user) + " -c " + shq("forgesites pantheon install")
			}
			out, err := wslRun(true, script)
			log(tail(out, 4))
			return err
		}},
		{"Claude Code", func(log func(string)) error {
			var st aiStatus
			if err := toolStatus("forgesites ai status --json", &st); err != nil {
				return err
			}
			if st.Installed {
				log("Claude Code is ready")
				return nil
			}
			out, err := wslRun(false, "forgesites ai install")
			log(tail(out, 4))
			if err != nil {
				return err
			}
			// A fresh install also gets ForgeSites' tools, as the AI page's
			// Connect would; an install the user already had is left as it is.
			out, err = wslRun(false, "forgesites ai connect")
			log(tail(out, 2))
			return err
		}},
		{"nvm (Node versions)", func(log func(string)) error {
			var st nodeStatus
			if err := toolStatus("forgesites node status --json", &st); err != nil {
				return err
			}
			if st.NVM {
				log("nvm is ready")
				return nil
			}
			out, err := wslRun(false, "forgesites node install-nvm")
			log(tail(out, 3))
			return err
		}},
	}
}
