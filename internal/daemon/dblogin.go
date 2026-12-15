package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"forgesites/internal/mariadb"
)

// handleDBPassword sets the password of ForgeSites' MariaDB user (the one
// every site uses), on every server ForgeSites uses, then rewrites the sites'
// local config and environment files with it.
func (d *Daemon) handleDBPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	if err := d.setDBPassword(req.Password); err != nil {
		reply(w, nil, err)
		return
	}
	reply(w, d.Status(), d.Sync())
}

func (d *Daemon) setDBPassword(pw string) error {
	if !mariadb.ValidPassword(pw) {
		return badRequest(errors.New("use only letters, digits and _ (1 to 32 of them)"))
	}
	old, err := mariadb.EnsureLogin(d.Root)
	if err != nil {
		return err
	}
	l := mariadb.Login{User: old.User, Password: pw}
	sql, err := mariadb.PasswordSQL(l)
	if err != nil {
		return badRequest(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg := d.Store.Get()
	d.dbMu.Lock()
	source := d.dbSource
	d.dbMu.Unlock()
	for _, version := range MariaDBVersionsInUse(cfg, d.Views()) {
		var c mariadb.Client
		if version == cfg.MariaDB && source == "system" {
			c = mariadb.SystemClient(old)
			if c.Socket == "" {
				return fmt.Errorf("MariaDB %s isn't running; start it first", version)
			}
		} else {
			rel, err := mariadb.Find(d.Root, version)
			if err != nil {
				continue // not installed: it gets the new password when it first starts
			}
			c = mariadb.NewClient(d.Root, rel)
			if c.WaitReady(2*time.Second) != nil {
				continue // stopped: Bootstrap sets the new password when it starts
			}
		}
		if _, err := c.Exec(ctx, sql); err != nil {
			return fmt.Errorf("change the password on MariaDB %s: %w", version, err)
		}
	}
	if err := mariadb.SaveLogin(d.Root, l); err != nil {
		return err
	}
	// Servers that start later run Bootstrap again with the new login.
	d.dbMu.Lock()
	for v, st := range d.dbs {
		if !(v == cfg.MariaDB && source == "system") {
			st.booted = false
		}
	}
	d.dbMu.Unlock()
	d.Log.Printf("MariaDB password for %s changed", l.User)
	return nil
}
