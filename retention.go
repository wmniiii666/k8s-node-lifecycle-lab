package main

import (
	"fmt"
	"sort"
	"strings"
)

// Backup uses Unix seconds. A candidate is only a proposal for manual review.
type Backup struct {
	Disk, ID string
	Created  int64
	Pinned   bool
}

func Candidates(backups []Backup, keep int, before int64) ([]string, error) {
	if keep < 1 {
		return nil, fmt.Errorf("keep at least one per disk")
	}
	items := append([]Backup(nil), backups...)
	sort.Slice(items, func(i, j int) bool {
		if items[i].Created == items[j].Created {
			return items[i].ID < items[j].ID
		}
		return items[i].Created > items[j].Created
	})
	seen := map[string]bool{}
	count := map[string]int{}
	var result []string
	for _, s := range items {
		if seen[s.ID] || strings.TrimSpace(s.ID) == "" || strings.TrimSpace(s.Disk) == "" || s.Created < 0 {
			return nil, fmt.Errorf("ambiguous backup")
		}
		seen[s.ID] = true
		count[s.Disk]++
		if count[s.Disk] > keep && !s.Pinned && s.Created < before {
			result = append(result, s.ID)
		}
	}
	return result, nil
}
