package epicwake

import (
	"fmt"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// passing is one event owed the architect for eight hours, pulled every minute
// through the store, with each pass it wakes taking twenty minutes and ending as
// end says. It answers when each pass started, by role, and the record at the
// end.
func passing(t *testing.T, end func(pass int) Ended) (map[domain.AgentRole][]time.Time, Record) {
	t.Helper()
	now := start
	store, err := Open(t.TempDir(), "yoyodyne", func() time.Time { return now })
	must(t, err)
	events := []Event{owed("headers", domain.RoleArchitect, one)}
	started := map[domain.AgentRole][]time.Time{}
	running, passes := "", 0
	var ends time.Time
	for ; now.Before(start.Add(8 * time.Hour)); now = now.Add(time.Minute) {
		if running != "" && !now.Before(ends) {
			must(t, store.EndedWith(running, end(passes)))
			running = ""
		}
		due, err := store.Owed(events)
		must(t, err)
		if running != "" {
			continue
		}
		for role, owes := range due {
			passes++
			running, ends = fmt.Sprintf("pass-%d", passes), now.Add(20*time.Minute)
			must(t, store.Woken(role, running, owes.Events))
			started[role] = append(started[role], now)
		}
	}
	record, err := Read(store.stateRoot, "yoyodyne")
	must(t, err)
	return started, record
}

// A pass that recorded a document moved its work forward, whether it spent all
// its turns or finished with some left, as a part description written in five
// of eight turns does: the next starts minutes after it ends, and no number of
// such passes moves the work to another role or puts it on status as a problem.
func TestAPassThatRecordedADocumentIsFollowedSoonAndNotCounted(t *testing.T) {
	t.Parallel()
	for name, ended := range map[string]Ended{
		"out of turns, a document": {OutOfTurns: true, Turns: 8, Documents: 1},
		"a document, turns left":   {Turns: 5, Documents: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			started, record := passing(t, func(int) Ended { return ended })
			architect := started[domain.RoleArchitect]
			if len(started) != 1 || len(architect) < 15 {
				t.Fatalf("passes started %v; want only the architect's, more than fifteen of them in eight hours", started)
			}
			for i := 1; i < len(architect); i++ {
				if gap := architect[i].Sub(architect[i-1]); gap > 20*time.Minute+Soon {
					t.Fatalf("pass %d started %v after the one before, which moved the work forward; want at most %v", i+1, gap, 20*time.Minute+Soon)
				}
			}
			if len(record.Raised()) != 0 || len(record.Events) != 1 || record.Events[0].Role != domain.RoleArchitect || record.Events[0].From != "" {
				t.Fatalf("events = %+v; want the event still the architect's and never raised", record.Events)
			}
			// The pass still running when the eight hours end is the only one counted.
			if event := record.Events[0]; len(event.Woken) > 1 || event.Forward == nil {
				t.Fatalf("event = %+v; want no ended pass counted and the latest that moved it forward kept", event)
			}
		})
	}
}

// A pass that records nothing keeps the rule as it was, whether it spent all its
// turns or not: the next an hour later, and after two the work moves up, and after two
// of the Lead Product Manager's it is on status as a problem.
func TestAPassThatDidNotMoveTheWorkForwardKeepsTheHourAndCounts(t *testing.T) {
	t.Parallel()
	for name, ended := range map[string]Ended{
		"out of turns, no document":  {OutOfTurns: true, Turns: 8},
		"finished, nothing recorded": {Turns: 5},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			started, record := passing(t, func(int) Ended { return ended })
			if architect := started[domain.RoleArchitect]; len(architect) != 2 || architect[1].Sub(architect[0]) != Again {
				t.Fatalf("the architect's passes started %v; want two, an hour apart", architect)
			}
			if lead := started[domain.RoleProductManager]; len(lead) != 2 {
				t.Fatalf("the Lead Product Manager's passes started %v; want two", lead)
			}
			if raised := record.Raised(); len(raised) != 1 || raised[0].From != domain.RoleArchitect {
				t.Fatalf("raised = %+v; want the event on status after the Lead Product Manager's two passes", raised)
			}
		})
	}
}

// Only the passes that did not move the work forward count: one that did, between
// two that did not, leaves the work with its role until the second of those two
// has had its hour.
func TestOnlyThePassesThatDidNotMoveTheWorkCount(t *testing.T) {
	t.Parallel()
	started, record := passing(t, func(pass int) Ended {
		return Ended{OutOfTurns: true, Documents: map[bool]int{true: 1}[pass == 2]}
	})
	architect := started[domain.RoleArchitect]
	if len(architect) != 3 {
		t.Fatalf("the architect's passes started %v; want three", architect)
	}
	if gap := architect[2].Sub(architect[1]); gap > 20*time.Minute+Soon {
		t.Fatalf("the pass after the one that moved the work started %v later; want at most %v", gap, 20*time.Minute+Soon)
	}
	if lead := started[domain.RoleProductManager]; len(lead) == 0 || lead[0].Sub(architect[2]) < Again {
		t.Fatalf("the work moved up at %v, before an hour after the architect's third pass at %v", lead, architect[2])
	}
	if raised := record.Raised(); len(raised) != 1 {
		t.Fatalf("raised = %+v", raised)
	}
}
