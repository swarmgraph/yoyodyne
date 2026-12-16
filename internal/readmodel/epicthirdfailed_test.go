package readmodel

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
)

// The step a third failed check owes the Lead Product Manager names that check,
// the commit it read and what it found missing, in status and in the event that
// wakes her, and says where every check's findings are read. The event keeps its
// key while the check stands, so a pass of hers is counted against it.
func TestAThirdFailedCheckNamesWhatItFoundMissingAndItsCommit(t *testing.T) {
	t.Parallel()
	b := newStateBench(t)
	b.landed(stateOne, stateTwo)
	for round := 1; round <= 3; round++ {
		b.entry.Checks = append(b.entry.Checks, epicprogress.Check{
			ID: fmt.Sprintf("check-%d", round), Commit: fmt.Sprintf("commit%d", round), Found: epicprogress.FoundNotMet, At: hours(round + 1),
			Findings: []epicprogress.Finding{
				{Asks: "the guide is written", Answer: epicprogress.Met, Says: "docs/guide.md"},
				{Asks: fmt.Sprintf("thing %d", round), Answer: epicprogress.NotMet, Says: fmt.Sprintf("missing piece %d", round)},
			},
		})
	}
	events, standing := b.events()
	at := slices.IndexFunc(events, func(event epicwake.Event) bool {
		return event.Role == domain.RoleProductManager && strings.Contains(event.Says, "a third time")
	})
	if at < 0 {
		t.Fatalf("no event wakes the Lead Product Manager for the third failed check; events = %+v", events)
	}
	for _, want := range []string{"check-3", "read commit commit3", "found missing: thing 3: missing piece 3", "given with a read of " + stateEpic} {
		if !strings.Contains(events[at].Says, want) {
			t.Errorf("the event says %q, want it to carry %q", events[at].Says, want)
		}
		if !strings.Contains(standing.render(), want) {
			t.Errorf("status does not carry %q:\n%s", want, standing.render())
		}
	}
	if strings.Contains(events[at].Says, "the guide is written") {
		t.Errorf("the event says %q, which names a thing the check found met as missing", events[at].Says)
	}
	if !strings.HasSuffix(events[at].Key, digest(string(domain.RoleProductManager), "", "third-failed:check-3")) {
		t.Errorf("the event's key %q is not the third failed check's step", events[at].Key)
	}
}
