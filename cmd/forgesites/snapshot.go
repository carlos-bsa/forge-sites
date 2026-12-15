package main

import (
	"encoding/json"
	"errors"
	"fmt"

	"forgesites/internal/snapshot"
)

const snapshotUsage = `usage:
  forgesites snapshot list <site> [--json]
  forgesites snapshot take <site> [label]
  forgesites snapshot restore <site> <file>
  forgesites snapshot delete <site> <file>`

func snapshotCmd(root string, args []string) error {
	if len(args) < 2 {
		return errors.New(snapshotUsage)
	}
	verb, site := args[0], args[1]
	switch verb {
	case "list":
		list, err := snapshot.List(root, site)
		if err != nil {
			return err
		}
		if len(args) > 2 && args[2] == "--json" {
			out, _ := json.MarshalIndent(list, "", "  ")
			fmt.Println(string(out))
			return nil
		}
		for _, s := range list {
			fmt.Printf("%s\t%s\t%d KB\n", s.File, s.Time.Format("2006-01-02 15:04"), s.Size/1024)
		}
		return nil
	case "take", "restore":
		l, _, err := siteInfo(root, site)
		if err != nil {
			return err
		}
		if verb == "take" {
			label := ""
			if len(args) > 2 {
				label = args[2]
			}
			s, err := snapshot.Take(root, site, l.SnapshotDB(), label, false)
			if err != nil {
				return err
			}
			fmt.Printf("Saved %s (%d KB)\n", s.File, s.Size/1024)
			return nil
		}
		if len(args) != 3 {
			return errors.New(snapshotUsage)
		}
		if err := snapshot.Restore(root, site, l.SnapshotDB(), args[2]); err != nil {
			return err
		}
		fmt.Printf("Restored %s into %s's database\n", args[2], site)
		return nil
	case "delete":
		if len(args) != 3 {
			return errors.New(snapshotUsage)
		}
		return snapshot.Delete(root, site, args[2])
	}
	return errors.New(snapshotUsage)
}
