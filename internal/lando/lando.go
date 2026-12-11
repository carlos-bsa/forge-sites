// Package lando finds Lando apps through Docker (as root, so Lando itself,
// which refuses root, isn't needed): which apps are running, each app's
// database container, and powering Lando off (stopping its containers, as
// `lando poweroff` does).
package lando

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Container is one Lando container.
type Container struct {
	Name, State, Src, Project, Service, Image string
}

// Running reports whether the container is up.
func (c Container) Running() bool { return c.State == "running" }

// Available reports whether Docker can be asked at all.
func Available() bool {
	_, err := exec.LookPath("docker")
	return err == nil
}

func docker(timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return "", errors.New("docker: " + msg)
	}
	return string(out), nil
}

// Containers lists Lando's containers (running and stopped).
func Containers() ([]Container, error) {
	if !Available() {
		return nil, errors.New("Docker isn't installed in WSL, so there's no Lando here")
	}
	out, err := docker(20*time.Second, "ps", "-a", "--filter", "label=io.lando.container=TRUE", "--format",
		`{{.Names}}	{{.State}}	{{.Label "io.lando.src"}}	{{.Label "com.docker.compose.project"}}	{{.Label "com.docker.compose.service"}}	{{.Image}}`)
	if err != nil {
		return nil, err
	}
	return parse(out), nil
}

func parse(out string) []Container {
	var list []Container
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		f := strings.Split(sc.Text(), "\t")
		if len(f) < 6 || f[0] == "" {
			continue
		}
		list = append(list, Container{Name: f[0], State: f[1], Src: f[2], Project: f[3], Service: f[4], Image: f[5]})
	}
	return list
}

// RunningApps names the Lando apps with a running container ("_lando_" is
// Lando's own proxy).
func RunningApps(list []Container) []string {
	seen := map[string]bool{}
	var apps []string
	for _, c := range list {
		if c.Running() && c.Project != "" && !seen[c.Project] {
			seen[c.Project] = true
			apps = append(apps, c.Project)
		}
	}
	sort.Strings(apps)
	return apps
}

// PowerOff stops every running Lando container, like `lando poweroff`.
func PowerOff() error {
	out, err := docker(20*time.Second, "ps", "-q", "--filter", "label=io.lando.container=TRUE")
	if err != nil {
		return err
	}
	ids := strings.Fields(out)
	if len(ids) == 0 {
		return nil
	}
	_, err = docker(3*time.Minute, append([]string{"stop"}, ids...)...)
	return err
}

// Project is Lando's project name for an app name ("My-Site" -> "mysite").
func Project(name string) string {
	return nonAlnum.ReplaceAllString(strings.ToLower(name), "")
}

var (
	nonAlnum = regexp.MustCompile(`[^a-z0-9]`)
	nameRe   = regexp.MustCompile(`(?m)^name:\s*['"]?([^'"\s#]+)`)
)

// AppDir finds the folder with .lando.yml: dir or one of its two parents
// (a site's web root can be a subfolder). "" when there is none.
func AppDir(dir string) string {
	for i := 0; i < 3; i++ {
		if _, err := os.Stat(filepath.Join(dir, ".lando.yml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

// AppName is the name in dir's .lando.yml.
func AppName(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, ".lando.yml"))
	if err != nil {
		return ""
	}
	if m := nameRe.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}

// DBContainer is the database container of the Lando app in dir.
func DBContainer(list []Container, dir string) (Container, error) {
	app := AppDir(dir)
	if app == "" {
		return Container{}, errors.New("this site's folder has no .lando.yml")
	}
	project := Project(AppName(app))
	var mine []Container
	for _, c := range list {
		if (c.Src != "" && filepath.Clean(c.Src) == filepath.Clean(app)) || (project != "" && c.Project == project) {
			mine = append(mine, c)
		}
	}
	if len(mine) == 0 {
		return Container{}, fmt.Errorf("Lando has no containers for %s; start it once with Lando (lando start) so its database exists", filepath.Base(app))
	}
	for _, c := range mine {
		if c.Service == "database" {
			return c, nil
		}
	}
	for _, c := range mine {
		if img := strings.ToLower(c.Image); strings.Contains(img, "mariadb") || strings.Contains(img, "mysql") {
			return c, nil
		}
	}
	return Container{}, fmt.Errorf("the Lando app %s has no database service", project)
}

// Start starts a stopped container; Stop stops it again.
func Start(name string) error { _, err := docker(2*time.Minute, "start", name); return err }
func Stop(name string) error  { _, err := docker(2*time.Minute, "stop", name); return err }

// WaitDB waits up to a minute for the database in a just-started container
// to answer.
func WaitDB(name string) error {
	// mysqladmin ping succeeds once the server is up, even when the login
	// is refused, so no password is needed.
	const ping = `PATH="$PATH:/opt/bitnami/mariadb/bin:/opt/bitnami/mysql/bin"
"$(command -v mariadb-admin || command -v mysqladmin)" ping`
	var err error
	for i := 0; i < 30; i++ {
		if _, err = docker(10*time.Second, "exec", name, "sh", "-c", ping); err == nil {
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("Lando's database didn't start: %v", err)
}
