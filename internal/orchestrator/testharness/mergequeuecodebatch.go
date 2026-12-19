package testharness

import (
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func EntryIDs(entries []runstate.MergeQueueCandidateEntry) []string {
	var ids []string
	for _, entry := range entries {
		ids = append(ids, entry.EntryID)
	}
	return ids
}
