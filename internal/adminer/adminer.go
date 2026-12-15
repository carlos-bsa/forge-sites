// Package adminer serves Adminer (https://www.adminer.org, one PHP file,
// Apache 2.0 / GPL 2) at db.<tld> with ForgeSites' MariaDB login, so nobody
// types a password. The file is embedded in forgesites: no download.
//
// <data>/adminer/ holds adminer.php (Adminer itself), index.php (ForgeSites'
// wrapper: logs in on the first visit, ?db=acme opens that database, ?port=
// picks a site's own MariaDB version) and login.json (the login it uses).
package adminer

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
)

//go:embed adminer.php
var adminerPHP []byte

// Version of the embedded Adminer.
const Version = "6.3.2"

// Host is the name Adminer answers on, before the TLD.
const Host = "db"

// Login is what Adminer logs in with.
type Login struct {
	Host     string `json:"host"` // "127.0.0.1"
	Port     int    `json:"port"` // the shared server's port
	User     string `json:"user"`
	Password string `json:"password"`
}

// Dir is Adminer's document root.
func Dir(root string) string { return filepath.Join(root, "adminer") }

// Write puts Adminer, its wrapper and the login in Dir(root), rewriting only
// what changed.
func Write(root string, l Login) error {
	dir := Dir(root)
	dirMode, mode := os.FileMode(0o700), os.FileMode(0o600)
	if os.Geteuid() == 0 {
		// PHP-FPM runs as nobody when ForgeSites runs as root (containers).
		dirMode, mode = 0o755, 0o644
	}
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	_ = os.Chmod(dir, dirMode)
	login, _ := json.Marshal(l)
	for name, data := range map[string][]byte{"adminer.php": adminerPHP, "index.php": []byte(wrapper), "login.json": login} {
		file := filepath.Join(dir, name)
		if old, err := os.ReadFile(file); err == nil && bytes.Equal(old, data) {
			_ = os.Chmod(file, mode)
			continue
		}
		if err := os.WriteFile(file+".tmp", data, mode); err != nil {
			return err
		}
		if err := os.Rename(file+".tmp", file); err != nil {
			return err
		}
	}
	return nil
}

// wrapper logs in with login.json. Adminer is only reachable from this
// computer (the web server refuses other addresses).
const wrapper = `<?php
// Managed by ForgeSites: Adminer with ForgeSites' database login.
$forgesites = json_decode((string) @file_get_contents(__DIR__ . '/login.json'), true) ?: [];
$forgesites_port = isset($_GET['port']) && ctype_digit((string) $_GET['port']) ? (int) $_GET['port'] : (int) ($forgesites['port'] ?? 3306);
$forgesites_server = ($forgesites['host'] ?? '127.0.0.1') . ':' . $forgesites_port;
if (!isset($_GET['username']) && !isset($_GET['file']) && empty($_POST)) {
	// First visit (or a site's Database button): log straight in.
	$_POST['auth'] = [
		'driver' => 'server',
		'server' => $forgesites_server,
		'username' => $forgesites['user'] ?? 'forgesites',
		'password' => $forgesites['password'] ?? '',
		'db' => isset($_GET['db']) ? (string) $_GET['db'] : '',
		'permanent' => 0,
	];
}

function adminer_object() {
	class ForgeSitesAdminer extends Adminer\Adminer {
		function name() {
			return 'ForgeSites';
		}
		function credentials() {
			global $forgesites;
			$server = defined('Adminer\SERVER') && Adminer\SERVER !== '' ? Adminer\SERVER : '127.0.0.1:' . ($forgesites['port'] ?? 3306);
			return [$server, $forgesites['user'] ?? 'forgesites', $forgesites['password'] ?? ''];
		}
		function login($login, $password) {
			return true;
		}
		function verifyLoginToken() {
			return false; // the login above has no form token
		}
		function loginForm() {
			// Adminer asks to log in when its session expired or the password
			// changed: log in again once by ourselves before showing the form.
			if (!isset($_GET['forgesites_retry'])) {
				$q = ['forgesites_retry' => 1];
				if (isset($_GET['db']) && $_GET['db'] !== '') {
					$q['db'] = (string) $_GET['db'];
				}
				if (isset($_GET['server']) && preg_match('~:(\d+)$~', (string) $_GET['server'], $m)) {
					$q['port'] = $m[1];
				}
				$to = Adminer\h('?' . http_build_query($q));
				echo "<meta http-equiv='refresh' content='0;url=$to'><p>Logging in again... <a href='$to'>continue</a></p>";
			}
			parent::loginForm();
		}
	}
	return new ForgeSitesAdminer;
}

include __DIR__ . '/adminer.php';
`
