package daemon

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"forgesites/internal/api"
	"forgesites/internal/config"
	"forgesites/internal/paths"
	"forgesites/internal/project"
	"forgesites/internal/redis"
	"forgesites/internal/search"
)

// syncServices starts or stops Redis and Elasticsearch as switched on Home,
// and tells each PHP site what it gets from them while they run: its own
// Redis database number and key prefix, its own index prefix.
func (d *Daemon) syncServices(cfg *config.Config, views []SiteView) []string {
	var errs []string
	redisOn := false
	if cfg.RedisOn {
		if bin, err := redis.Find(); err == nil {
			_ = os.MkdirAll(redis.Dir(d.Root), 0o700)
			d.Sup.Ensure(redis.Spec(d.Root, bin, cfg.Ports.Redis))
			redisOn = true
		}
	}
	if !redisOn {
		d.Sup.Stop(redis.SpecName)
	}

	searchOn := false
	if v := search.Pick(d.Root, cfg.Search); cfg.SearchOn && v != "" {
		spec, err := search.Prepare(d.Root, v, cfg.Ports.Search)
		if err != nil {
			errs = append(errs, "Elasticsearch: "+err.Error())
		} else {
			d.Sup.Ensure(spec)
			searchOn = true
		}
	}
	if !searchOn {
		d.Sup.Stop(search.SpecName)
	}

	if redisOn {
		// Give new sites a database number, once.
		var missing []string
		for _, v := range views {
			if v.Kind != project.Node {
				if _, ok := cfg.RedisDBs[v.Name]; !ok {
					missing = append(missing, v.Name)
				}
			}
		}
		if len(missing) > 0 {
			err := d.Store.Update(func(c *config.Config) error {
				for _, name := range missing {
					c.RedisDB(name, redis.Databases)
				}
				return nil
			})
			if err != nil {
				errs = append(errs, err.Error())
			}
			*cfg = d.Store.Get()
		}
	}
	for i, v := range views {
		if v.Kind == project.Node {
			continue
		}
		var s api.SiteServices
		if n, ok := cfg.RedisDBs[v.Name]; redisOn && ok {
			s.RedisDB, s.RedisPrefix = n, redis.Prefix(v.Name)
		}
		if searchOn {
			s.IndexPrefix = search.Prefix(v.Name)
		}
		if s != (api.SiteServices{}) {
			views[i].Services = &s
		}
	}
	return errs
}

// serviceStatus is Redis's and Elasticsearch's state for Status.
func (d *Daemon) serviceStatus(cfg config.Config, procs []api.ProcState) (api.Service, api.Service) {
	proc := func(name string) (api.ProcState, bool) {
		for _, p := range procs {
			if p.Name == name {
				return p, true
			}
		}
		return api.ProcState{}, false
	}
	why := func(p api.ProcState, log string) string {
		return strings.TrimSpace(p.LastErr + "\n" + logTail(filepath.Join(paths.Logs(d.Root), log), 6))
	}

	rs := api.Service{Host: "127.0.0.1", Port: cfg.Ports.Redis}
	if bin, err := redis.Find(); err == nil {
		rs.Installed, rs.Version = true, redis.Version(bin)
	}
	if p, ok := proc(redis.SpecName); ok {
		rs.Running = p.Running
		if !p.Running {
			rs.Error = why(p, "redis.log")
			if strings.Contains(rs.Error, "Address already in use") {
				rs.Error = fmt.Sprintf("Port %d is taken by another Redis (Ubuntu's redis-server service?).\n", cfg.Ports.Redis) + rs.Error
			}
		} else if err := redis.Ping(cfg.Ports.Redis, 300*time.Millisecond); err == nil {
			rs.Ready = true
		}
	}

	ss := api.Service{Host: "127.0.0.1", Port: cfg.Ports.Search, Versions: search.Installed(d.Root)}
	ss.URL = fmt.Sprintf("http://127.0.0.1:%d", cfg.Ports.Search)
	if v := search.Pick(d.Root, cfg.Search); v != "" {
		ss.Installed, ss.Version = true, v
	}
	if p, ok := proc(search.SpecName); ok {
		ss.Running = p.Running
		if !p.Running {
			ss.Error = why(p, "elasticsearch.log")
		} else if _, err := search.Ping(cfg.Ports.Search, 300*time.Millisecond); err == nil {
			ss.Ready = true // it takes 20-60 seconds to start
		}
	} else if cfg.SearchOn && ss.Installed && d.lastErr != "" && strings.Contains(d.lastErr, "Elasticsearch") {
		ss.Error = d.lastErr
	}
	return rs, ss
}

// handleSearchVersion picks the installed Elasticsearch version to run:
// {"version": "8.17.0"}.
func (d *Daemon) handleSearchVersion(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	if !slices.Contains(search.Installed(d.Root), req.Version) {
		reply(w, nil, badRequest(fmt.Errorf("Elasticsearch %s is not installed", req.Version)))
		return
	}
	err := d.Store.Update(func(c *config.Config) error { c.Search = req.Version; return nil })
	if err == nil {
		err = d.Sync()
	}
	reply(w, d.Status(), err)
}

// handleRedisFlush empties a site's Redis database (its object cache).
func (d *Daemon) handleRedisFlush(w http.ResponseWriter, r *http.Request) {
	cfg := d.Store.Get()
	n, ok := cfg.RedisDBs[r.PathValue("name")]
	if !cfg.RedisOn || !ok {
		reply(w, nil, badRequest(fmt.Errorf("Redis isn't on for %s", r.PathValue("name"))))
		return
	}
	reply(w, nil, redis.Flush(cfg.Ports.Redis, n, 3*time.Second))
}
