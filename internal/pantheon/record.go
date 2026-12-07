package pantheon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// PullRecord is the last pull into a local site, shown on its page.
type PullRecord struct {
	Site  string    `json:"site"` // the Pantheon site
	Env   string    `json:"env"`
	Time  time.Time `json:"time"`
	DB    bool      `json:"db"`
	Files bool      `json:"files"`
}

func pullFile(root, local string) string {
	return filepath.Join(root, "pulls", local+".json")
}

func recordPull(root, local string, o Options) {
	rec := PullRecord{Site: o.Site, Env: o.Env, Time: time.Now().UTC(), DB: o.DB, Files: o.Files}
	data, _ := json.Marshal(rec)
	file := pullFile(root, local)
	if os.MkdirAll(filepath.Dir(file), 0o700) == nil {
		_ = os.WriteFile(file, data, 0o600)
	}
}

// LastPull reads a site's last pull, or nil.
func LastPull(root, local string) *PullRecord {
	data, err := os.ReadFile(pullFile(root, local))
	if err != nil {
		return nil
	}
	var rec PullRecord
	if json.Unmarshal(data, &rec) != nil {
		return nil
	}
	return &rec
}
