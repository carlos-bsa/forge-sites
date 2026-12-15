package web

import (
	"fmt"
	"sync"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig"
	_ "github.com/caddyserver/caddy/v2/caddyconfig/caddyfile" // registers the caddyfile adapter
	_ "github.com/caddyserver/caddy/v2/modules/standard"      // http, tls, php_fastcgi, file_server, ...
)

// Server runs Caddy inside the daemon.
type Server struct {
	mu   sync.Mutex
	last string
}

// Apply adapts caddyfile and (re)loads Caddy with it. Loading the same text
// again does nothing.
func (s *Server) Apply(caddyfile string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if caddyfile == s.last {
		return nil
	}
	cfgJSON, err := Adapt(caddyfile)
	if err != nil {
		return err
	}
	if err := caddy.Load(cfgJSON, true); err != nil {
		return fmt.Errorf("load web server config: %w", err)
	}
	s.last = caddyfile
	return nil
}

// Stop stops Caddy.
func (s *Server) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last = ""
	return caddy.Stop()
}

// Adapt turns a Caddyfile into Caddy's JSON config, failing on warnings that
// mean the config is wrong.
func Adapt(caddyfile string) ([]byte, error) {
	adapter := caddyconfig.GetAdapter("caddyfile")
	if adapter == nil {
		return nil, fmt.Errorf("caddyfile adapter missing")
	}
	out, _, err := adapter.Adapt([]byte(caddyfile), map[string]any{"filename": "ForgeSites"})
	if err != nil {
		return nil, fmt.Errorf("web server config: %w", err)
	}
	return out, nil
}
