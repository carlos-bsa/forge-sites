//go:build windows

// Command siteman-helper is the Windows side of SiteMan's .test names.
//
// It is installed once, from an elevated prompt (the SiteMan app asks for it):
//
//	siteman-helper install     copy to Program Files, add the service and the NRPT rule
//	siteman-helper uninstall   remove all of that and the hosts block
//	siteman-helper status      show what is in place
//
// The service answers .test lookups on 127.0.0.1:53; the NRPT rule sends only
// .test names there, so nothing else about Windows DNS changes. WSL forwards
// localhost, so 127.0.0.1 reaches the sites in WSL.
//
// If port 53 is taken, the service falls back to the hosts file: it reads site
// names from %ProgramData%\SiteMan\sites.txt (written by the app, as the user)
// and keeps a managed block of "127.0.0.1 <name>.test" lines. Only .test names
// are accepted, so that file can't point any other name anywhere.
//
// Trusting the local HTTPS certificate authority is done by the app, as the
// user, into the user's own certificate store; it needs no admin rights.
package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
	"golang.org/x/sys/windows/svc/mgr"

	"siteman/internal/dnsserver"
	"siteman/internal/hostsfile"
)

const (
	serviceName = "SiteManHelper"
	displayName = "SiteMan helper (.test names)"
	tld         = "test"
	nrptComment = "SiteMan"
)

func programFiles() string { return filepath.Join(os.Getenv("ProgramFiles"), "SiteMan") }
func dataDir() string      { return filepath.Join(os.Getenv("ProgramData"), "SiteMan") }
func sitesFile() string    { return filepath.Join(dataDir(), "sites.txt") }
func hostsPath() string {
	return filepath.Join(os.Getenv("SystemRoot"), "System32", "drivers", "etc", "hosts")
}

func main() {
	isService, err := svc.IsWindowsService()
	if err != nil {
		log.Fatal(err)
	}
	if isService {
		runService()
		return
	}
	cmd := "status"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "install":
		err = install()
	case "uninstall":
		err = uninstall()
	case "status":
		err = status(os.Stdout)
	case "run": // in the foreground, for debugging
		err = serve(make(chan struct{}), log.New(os.Stderr, "", log.LstdFlags))
	default:
		err = fmt.Errorf("unknown command %q (install, uninstall, status)", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "siteman-helper:", err)
		os.Exit(1)
	}
}

// ---- service ----

type handler struct{}

func runService() {
	_ = svc.Run(serviceName, handler{})
}

func (handler) Execute(_ []string, req <-chan svc.ChangeRequest, st chan<- svc.Status) (bool, uint32) {
	st <- svc.Status{State: svc.StartPending}
	var logger *log.Logger
	if el, err := eventlog.Open(serviceName); err == nil {
		defer el.Close()
		logger = log.New(eventWriter{el}, "", 0)
	} else {
		logger = log.New(io.Discard, "", 0)
	}
	stop := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- serve(stop, logger) }()
	st <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				st <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				st <- svc.Status{State: svc.StopPending}
				close(stop)
				<-done
				return false, 0
			}
		case err := <-done:
			if err != nil {
				logger.Print(err)
				return false, 1
			}
			return false, 0
		}
	}
}

type eventWriter struct{ el *eventlog.Log }

func (w eventWriter) Write(p []byte) (int, error) {
	return len(p), w.el.Info(1, strings.TrimSpace(string(p)))
}

// serve runs the DNS server, or keeps the hosts block when it can't bind.
func serve(stop <-chan struct{}, logger *log.Logger) error {
	dns := dnsserver.New(tld)
	if err := dns.Start("127.0.0.1:53"); err == nil {
		logger.Printf("answering .%s on 127.0.0.1:53", tld)
		_ = writeHosts(nil) // the hosts fallback isn't needed while DNS works
		<-stop
		dns.Stop()
		return nil
	} else {
		logger.Printf("port 53 unavailable (%v); using the hosts file instead", err)
	}
	last := ""
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		data, _ := os.ReadFile(sitesFile())
		if string(data) != last {
			if err := writeHosts(hostsfile.Names(string(data), tld)); err != nil {
				logger.Printf("hosts: %v", err)
			} else {
				last = string(data)
			}
		}
		select {
		case <-stop:
			return nil
		case <-t.C:
		}
	}
}

func writeHosts(names []string) error {
	data, err := os.ReadFile(hostsPath())
	if err != nil {
		return err
	}
	updated := hostsfile.Apply(string(data), names)
	if updated == string(data) {
		return nil
	}
	return os.WriteFile(hostsPath(), []byte(updated), 0o644)
}

// ---- install / uninstall ----

func install() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	dest := filepath.Join(programFiles(), "siteman-helper.exe")
	m, err := mgr.Connect()
	if err != nil {
		return errors.New("run this from an administrator prompt (the SiteMan app asks for it)")
	}
	defer m.Disconnect()

	// Stop an older copy before replacing its file.
	if s, err := m.OpenService(serviceName); err == nil {
		_, _ = s.Control(svc.Stop)
		waitStopped(s)
		s.Close()
	}
	if err := os.MkdirAll(programFiles(), 0o755); err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Clean(self), filepath.Clean(dest)) {
		if err := copyFile(self, dest); err != nil {
			return err
		}
	}

	// The app writes site names here as the user; only .test names are used.
	if err := os.MkdirAll(dataDir(), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(sitesFile()); errors.Is(err, os.ErrNotExist) {
		_ = os.WriteFile(sitesFile(), []byte("# Site names for the hosts fallback, written by SiteMan.\n"), 0o644)
	}
	// BUILTIN\Users may modify sites.txt (not the folder or the binary).
	if out, err := exec.Command("icacls", sitesFile(), "/grant", "*S-1-5-32-545:M").CombinedOutput(); err != nil {
		return fmt.Errorf("icacls: %v: %s", err, out)
	}

	s, err := m.OpenService(serviceName)
	if err != nil {
		s, err = m.CreateService(serviceName, dest, mgr.Config{
			DisplayName: displayName,
			Description: "Answers .test names for SiteMan sites running in WSL.",
			StartType:   mgr.StartAutomatic,
		})
		if err != nil {
			return err
		}
		_ = eventlog.InstallAsEventCreate(serviceName, eventlog.Error|eventlog.Warning|eventlog.Info)
	}
	defer s.Close()
	_ = s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
	}, 86400)
	if err := s.Start(); err != nil && !strings.Contains(err.Error(), "already running") {
		return fmt.Errorf("start service: %w", err)
	}

	if err := powershell(fmt.Sprintf(
		`if (-not (Get-DnsClientNrptRule | Where-Object { $_.Comment -eq '%s' })) { Add-DnsClientNrptRule -Namespace '.%s' -NameServers '127.0.0.1' -Comment '%s' }; Clear-DnsClientCache`,
		nrptComment, tld, nrptComment)); err != nil {
		return fmt.Errorf("NRPT rule: %w", err)
	}
	fmt.Printf("SiteMan helper installed: .%s names now go to SiteMan.\n", tld)
	return nil
}

func uninstall() error {
	m, err := mgr.Connect()
	if err != nil {
		return errors.New("run this from an administrator prompt")
	}
	defer m.Disconnect()
	if s, err := m.OpenService(serviceName); err == nil {
		_, _ = s.Control(svc.Stop)
		waitStopped(s)
		_ = s.Delete()
		s.Close()
		_ = eventlog.Remove(serviceName)
	}
	_ = powershell(fmt.Sprintf(
		`Get-DnsClientNrptRule | Where-Object { $_.Comment -eq '%s' } | Remove-DnsClientNrptRule -Force; Clear-DnsClientCache`, nrptComment))
	if err := writeHosts(nil); err != nil {
		return err
	}
	fmt.Println("SiteMan helper removed. You can delete", programFiles())
	return nil
}

func status(w io.Writer) error {
	state := "not installed"
	if m, err := mgr.Connect(); err == nil {
		if s, err := m.OpenService(serviceName); err == nil {
			if q, err := s.Query(); err == nil {
				state = map[svc.State]string{svc.Running: "running", svc.Stopped: "stopped"}[q.State]
				if state == "" {
					state = fmt.Sprint(q.State)
				}
			}
			s.Close()
		}
		m.Disconnect()
	}
	fmt.Fprintf(w, "service: %s\n", state)
	out, _ := exec.Command("powershell", "-NoProfile", "-Command",
		fmt.Sprintf(`(Get-DnsClientNrptRule | Where-Object { $_.Comment -eq '%s' }).Namespace`, nrptComment)).Output()
	fmt.Fprintf(w, "NRPT rule: %s\n", orNone(strings.TrimSpace(string(out))))
	out, _ = exec.Command("powershell", "-NoProfile", "-Command",
		fmt.Sprintf(`(Resolve-DnsName -Type A siteman-check.%s -ErrorAction SilentlyContinue).IPAddress`, tld)).Output()
	fmt.Fprintf(w, "siteman-check.%s resolves to: %s\n", tld, orNone(strings.TrimSpace(string(out))))
	return nil
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func powershell(script string) error {
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func waitStopped(s *mgr.Service) {
	for i := 0; i < 20; i++ {
		if q, err := s.Query(); err != nil || q.State == svc.Stopped {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
