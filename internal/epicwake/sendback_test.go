package epicwake

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

// pulling pulls the store every minute from *now until until, starting each pass
// that falls due and ending it twenty minutes later having recorded nothing. It
// answers when each pass started, by role, and leaves *now at until.
func pulling(t *testing.T, store *Store, events []Event, now *time.Time, until time.Time) map[domain.AgentRole][]time.Time {
	t.Helper()
	started := map[domain.AgentRole][]time.Time{}
	running := ""
	var ends time.Time
	for ; now.Before(until); *now = now.Add(time.Minute) {
		if running != "" && !now.Before(ends) {
			must(t, store.EndedWith(running, Ended{}))
			running = ""
		}
		due, err := store.Owed(events)
		must(t, err)
		if running != "" {
			continue
		}
		for role, owes := range due {
			running, ends = fmt.Sprintf("pass-%s-%d", role, now.Unix()), now.Add(20*time.Minute)
			must(t, store.Woken(role, running, owes.Events))
			started[role] = append(started[role], *now)
		}
	}
	return started
}

func anyRole(domain.AgentRole) bool { return true }

// Work put on status as a problem, sent back by the operator, goes back to the
// architect it moved up from with no passes counted: she is woken for it again,
// and it moves up only after two more passes of hers leave it as it is.
func TestRaisedWorkSentBackWakesItsRoleWithAFreshCount(t *testing.T) {
	t.Parallel()
	now := start
	store, err := Open(t.TempDir(), "yoyodyne", func() time.Time { return now })
	must(t, err)
	events := []Event{owed("headers", domain.RoleArchitect, one)}
	pulling(t, store, events, &now, start.Add(8*time.Hour))
	record, err := Read(store.stateRoot, "yoyodyne")
	must(t, err)
	if raised := record.Raised(); len(raised) != 1 || raised[0].From != domain.RoleArchitect || raised[0].Item() != one.WorkItemID {
		t.Fatalf("raised = %+v; want the architect's work on status, about %s", raised, one.WorkItemID)
	}

	sent, err := store.SendBack(one.WorkItemID, "  each of her passes publishes headers; the count was the wrong measure  ", SentByOperator, anyRole)
	must(t, err)
	if len(sent) != 1 || sent[0].Role != domain.RoleArchitect || sent[0].From != "" || sent[0].Raised != nil || len(sent[0].Woken) != 0 {
		t.Fatalf("sent = %+v; want the event the architect's again, not raised, with no passes counted", sent)
	}
	if back := sent[0].SentBack; back == nil || !back.At.Equal(now.UTC()) || back.By != SentByOperator || back.Reason != "each of her passes publishes headers; the count was the wrong measure" {
		t.Fatalf("sent back = %+v; want when, by the operator, and the reason trimmed", back)
	}
	if due := mustOwe(t, store, events, now.Add(Gather)); len(due[domain.RoleArchitect].Events) != 1 {
		t.Fatalf("due %v after sending back = %+v; want the architect's pass", Gather, due)
	}

	started := pulling(t, store, events, &now, now.Add(8*time.Hour))
	if architect := started[domain.RoleArchitect]; len(architect) != 2 {
		t.Fatalf("the architect's passes after sending back started %v; want two before it moves up again", architect)
	}
	if lead := started[domain.RoleProductManager]; len(lead) != 2 {
		t.Fatalf("the Lead Product Manager's passes started %v; want two once it moved up again", lead)
	}
	record, err = Read(store.stateRoot, "yoyodyne")
	must(t, err)
	if raised := record.Raised(); len(raised) != 1 || raised[0].SentBack == nil {
		t.Fatalf("raised = %+v; want it on status again, still saying it was sent back once", raised)
	}
}

// mustOwe pulls once, at a moment of the caller's choosing, without moving the
// store's clock for anything else.
func mustOwe(t *testing.T, store *Store, events []Event, at time.Time) map[domain.AgentRole]Due {
	t.Helper()
	record, err := Read(store.stateRoot, "yoyodyne")
	must(t, err)
	record.settle(events, at)
	return record.Due(at)
}

// Work that moved up and is still with the Lead Product Manager is sent back from
// her pass the same way, before it reaches status.
func TestWorkWithTheLeadProductManagerIsSentBackFromHerPass(t *testing.T) {
	t.Parallel()
	var record Record
	events := []Event{{Key: "stop", Role: domain.RoleDevelopmentManager, Namings: []epicprogress.Naming{one}, Items: []string{"yoyodyne-one.2"}, Says: "stop"}}
	record.settle(events, start)
	must(t, record.woken(domain.RoleDevelopmentManager, "p1", []string{"stop"}, start.Add(Gather)))
	must(t, record.woken(domain.RoleDevelopmentManager, "p2", []string{"stop"}, start.Add(Gather+Again)))
	record.settle(events, start.Add(Gather+2*Again))
	if event := record.Events[0]; event.Role != domain.RoleProductManager || event.From != domain.RoleDevelopmentManager {
		t.Fatalf("event = %+v; want it moved up to the Lead Product Manager", event)
	}
	must(t, record.woken(domain.RoleProductManager, "p3", []string{"stop"}, start.Add(3*Again)))

	at := start.Add(3*Again + 30*time.Minute)
	sent, err := record.sendBack("yoyodyne-one.2", "her stop decision is the one that settles it", SentByLeadProductManager, anyRole, at)
	must(t, err)
	if len(sent) != 1 || record.Events[0].Role != domain.RoleDevelopmentManager || len(record.Events[0].Woken) != 0 || record.Events[0].SentBack.By != SentByLeadProductManager {
		t.Fatalf("events = %+v; want it the development manager's again with a fresh count", record.Events)
	}
	if due := record.Due(at.Add(Gather)); len(due[domain.RoleDevelopmentManager].Events) != 1 || len(due[domain.RoleProductManager].Events) != 0 {
		t.Fatalf("due = %+v; want the development manager woken for it and not the Lead Product Manager", due)
	}
}

// Sending back is refused, and nothing is written, where there is no reason,
// nothing waits about the item, the work never moved up, or the role it would go
// back to has no conversation a pass could be taken in.
func TestSendingBackIsRefusedWithTheReason(t *testing.T) {
	t.Parallel()
	now := start
	store, err := Open(t.TempDir(), "yoyodyne", func() time.Time { return now })
	must(t, err)
	raisedEvents := []Event{owed("headers", domain.RoleArchitect, one)}
	pulling(t, store, raisedEvents, &now, start.Add(8*time.Hour))
	// An architect's event about the second epic that has not moved up.
	events := append(raisedEvents, owed("own", domain.RoleArchitect, two))
	_, err = store.Owed(events)
	must(t, err)
	before, err := Read(store.stateRoot, "yoyodyne")
	must(t, err)

	for name, tc := range map[string]struct {
		item, reason string
		carries      func(domain.AgentRole) bool
		says         string
	}{
		"no reason":       {item: one.WorkItemID, carries: anyRole, says: "needs a reason"},
		"nothing waits":   {item: "yoyodyne-none", reason: "why", carries: anyRole, says: "nothing to send back"},
		"never moved up":  {item: two.WorkItemID, reason: "why", carries: anyRole, says: "did not move up from another role"},
		"no conversation": {item: one.WorkItemID, reason: "why", carries: func(domain.AgentRole) bool { return false }, says: "the architect has no conversation a pass for yoyodyne-one could be taken in"},
		"reason too long": {item: one.WorkItemID, reason: strings.Repeat("x", MaxSendBackReasonBytes+1), carries: anyRole, says: "at most"},
	} {
		if _, err := store.SendBack(tc.item, tc.reason, SentByOperator, tc.carries); err == nil || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%s: err = %v; want a refusal saying %q", name, err, tc.says)
		}
	}
	after, err := Read(store.stateRoot, "yoyodyne")
	must(t, err)
	if fmt.Sprint(after.Events) != fmt.Sprint(before.Events) {
		t.Fatalf("a refused send-back changed the record:\nbefore %+v\nafter  %+v", before.Events, after.Events)
	}
}
