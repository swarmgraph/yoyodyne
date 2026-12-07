package runstate

import (
	"strings"
	"testing"
	"time"
)

// A move may leave checked_at where it is when it writes built or rewrites
// the Part of line; one that changes nothing, or writes a built value that is
// not one of the three, is refused.
func TestAHeaderMoveMustChangeSomethingAndWriteOnlyAKnownBuiltValue(t *testing.T) {
	t.Parallel()

	commit := strings.Repeat("1", 40)
	landing := func(move HeaderMove) HeaderLanding {
		move.DocumentID, move.Path = "queue", "docs/designs/queue.md"
		return HeaderLanding{Week: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), TargetCommit: commit, Moves: []HeaderMove{move}}
	}
	for name, move := range map[string]HeaderMove{
		"built alone":              {From: commit, To: commit, Built: "partly built"},
		"built with no checked_at": {Built: "proposed"},
		"Part of alone":            {From: commit, To: commit, RewritePartOf: true, PartOf: []string{"overview"}},
	} {
		if err := landing(move).Validate(); err != nil {
			t.Errorf("%s: refused: %v", name, err)
		}
	}
	for name, move := range map[string]HeaderMove{
		"nothing":                 {From: commit, To: commit},
		"an unknown built value":  {From: commit, To: commit, Built: "mostly"},
		"a chain with no rewrite": {From: commit, To: commit, Built: "built", PartOf: []string{"overview"}},
		"a short commit":          {From: "abc", To: "abc", Built: "built"},
		"an empty parent":         {From: commit, To: commit, RewritePartOf: true, PartOf: []string{"overview", " "}},
	} {
		if err := landing(move).Validate(); err == nil {
			t.Errorf("%s: not refused", name)
		}
	}
}
