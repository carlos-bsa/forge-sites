package mariadb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// One MariaDB for every site: the server installed in Ubuntu (apt, from
// Ubuntu or mariadb.org's repository) when there is one. ForgeSites doesn't run
// it; systemd does. ForgeSites only logs in with its own user to create each
// site's database, and writes that user into the sites' wp-config-local.php.
//
// Ubuntu's root user logs in through the unix socket as the OS root only, so
// `forgesites setup` (which runs as root) creates the ForgeSites user. Its password
// lives in <root>/mariadb-login.json, which the daemon reads.

// SystemSockets are where the apt packages put the server's socket.
var SystemSockets = []string{"/run/mysqld/mysqld.sock", "/var/run/mysqld/mysqld.sock", "/tmp/mysql.sock"}

// SystemSocket is the running system server's socket, "" if it isn't running.
func SystemSocket() string {
	for _, s := range SystemSockets {
		if st, err := os.Stat(s); err == nil && st.Mode()&os.ModeSocket != 0 {
			return s
		}
	}
	return ""
}

// Login is the MariaDB user ForgeSites and the sites use.
type Login struct {
	User     string `json:"user"`
	Password string `json:"password"`
}

// LoginFile holds the login, readable by the user only.
func LoginFile(root string) string { return filepath.Join(root, "mariadb-login.json") }

var safeWord = regexp.MustCompile(`^[A-Za-z0-9_]{1,32}$`)

// EnsureLogin reads the login, creating it (user "forgesites", a random
// password) the first time.
func EnsureLogin(root string) (Login, error) {
	var l Login
	if data, err := os.ReadFile(LoginFile(root)); err == nil {
		if json.Unmarshal(data, &l) == nil && safeWord.MatchString(l.User) && safeWord.MatchString(l.Password) {
			return l, nil
		}
	}
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return Login{}, err
	}
	l = Login{User: "forgesites", Password: hex.EncodeToString(buf)}
	data, _ := json.MarshalIndent(l, "", "  ")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return Login{}, err
	}
	if err := os.WriteFile(LoginFile(root), append(data, '\n'), 0o600); err != nil {
		return Login{}, err
	}
	return l, nil
}

// ValidPassword reports whether a password can be ForgeSites' MariaDB
// password: letters, digits and _, up to 32.
func ValidPassword(p string) bool { return safeWord.MatchString(p) }

// SaveLogin replaces the login file.
func SaveLogin(root string, l Login) error {
	if !safeWord.MatchString(l.User) || !safeWord.MatchString(l.Password) {
		return errors.New("the password can only have letters, digits and _ (up to 32)")
	}
	data, _ := json.MarshalIndent(l, "", "  ")
	return os.WriteFile(LoginFile(root), append(data, '\n'), 0o600)
}

// PasswordSQL changes the login's password on every host it was created
// for. Unlike UserSQL it needs no GRANT OPTION, so the login can run it.
func PasswordSQL(l Login) (string, error) {
	if !safeWord.MatchString(l.User) || !safeWord.MatchString(l.Password) {
		return "", errors.New("invalid MariaDB login")
	}
	var b strings.Builder
	for _, host := range []string{"localhost", "127.0.0.1", "::1"} {
		fmt.Fprintf(&b, "ALTER USER IF EXISTS '%s'@'%s' IDENTIFIED BY '%s';", l.User, host, l.Password)
	}
	return b.String(), nil
}

// UserSQL creates (or resets) the login with every privilege, for TCP from
// 127.0.0.1 and ::1 and for the socket. Safe to run again.
func UserSQL(l Login) (string, error) {
	if !safeWord.MatchString(l.User) || !safeWord.MatchString(l.Password) {
		return "", errors.New("invalid MariaDB login")
	}
	var b strings.Builder
	for _, host := range []string{"localhost", "127.0.0.1", "::1"} {
		fmt.Fprintf(&b, "CREATE USER IF NOT EXISTS '%s'@'%s' IDENTIFIED BY '%s';", l.User, host, l.Password)
		fmt.Fprintf(&b, "ALTER USER '%s'@'%s' IDENTIFIED BY '%s';", l.User, host, l.Password)
		fmt.Fprintf(&b, "GRANT ALL PRIVILEGES ON *.* TO '%s'@'%s';", l.User, host)
	}
	return b.String(), nil
}

// SystemClient logs in to the system server with the ForgeSites login.
func SystemClient(l Login) Client {
	return Client{Bin: systemClientBin(), Socket: SystemSocket(), User: l.User, Password: l.Password}
}

func systemClientBin() string {
	for _, c := range []string{filepath.Join(SystemBase, "bin", "mariadb"), filepath.Join(SystemBase, "bin", "mysql")} {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return "mariadb"
}

// GrantSystem runs as root (from `forgesites setup`): it starts the system
// server if it is installed but stopped, then creates the ForgeSites login.
// It does nothing when there is no system MariaDB.
func GrantSystem(root string, uid, gid int) (string, error) {
	r, err := FindSystem()
	if err != nil {
		return "", nil
	}
	if SystemSocket() == "" {
		for _, unit := range []string{"mariadb", "mysql"} {
			if exec.Command("systemctl", "enable", "--now", unit).Run() == nil {
				break
			}
		}
	}
	if SystemSocket() == "" {
		return "", fmt.Errorf("MariaDB %s is installed but isn't running; start it with `sudo systemctl start mariadb`", r.Version)
	}
	l, err := EnsureLogin(root)
	if err != nil {
		return "", err
	}
	_ = os.Chown(root, uid, gid)
	_ = os.Chown(LoginFile(root), uid, gid)
	sql, err := UserSQL(l)
	if err != nil {
		return "", err
	}
	// As the OS root, root logs in through the socket with no password.
	c := Client{Bin: systemClientBin(), Socket: SystemSocket(), User: "root"}
	if _, err := c.Exec(context.Background(), sql); err != nil {
		return "", fmt.Errorf("create the ForgeSites user in MariaDB %s: %w", r.Version, err)
	}
	return r.Version, nil
}

// ServerPort asks a running server which TCP port it listens on.
func (c Client) ServerPort(ctx context.Context) (int, error) {
	out, err := c.Exec(ctx, "SELECT @@port")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(out))
}
