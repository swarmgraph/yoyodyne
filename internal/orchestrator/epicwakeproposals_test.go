package orchestrator

// A pass an event of a named epic started is handed the changes proposed to the
// role's own documents that wait on its decision, as its recurring pass is, or
// told in one line that none wait.

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
)

// architectEventPass wakes the architect once for an event, over the amendment
// log given, and answers what she was sent.
func architectEventPass(t *testing.T, log RecurringAmendments) string {
	t.Helper()
	b := newWakeBench(t)
	b.trigger.Amendments = log
	b.owe(event("the design the architect owes", domain.RoleArchitect))
	b.pull(recurringNow)
	if woken := b.pull(recurringNow.Add(epicwake.Gather)); !slices.Equal(woken, []domain.AgentRole{domain.RoleArchitect}) {
		t.Fatalf("woke %v, want the architect once", woken)
	}
	return b.role.messages[len(b.role.messages)-1]
}

// The architect's pass an event started is put the oldest undecided proposals
// against her documents, in the words her recurring pass is put them, with how
// to decide each one herself; a proposal against another role's document is not
// put to her.
func TestAnEventPassIsPutTheProposalsWaitingOnItsRole(t *testing.T) {
	t.Parallel()
	older := proposedToTheArchitect(1, 20*24*time.Hour)
	newer := proposedToTheArchitect(2, 2*24*time.Hour)
	others := proposedToTheProductManager(3, time.Hour)
	message := architectEventPass(t, recurringAmendments{records: []amendment.Record{{Proposal: &newer}, {Proposal: &older}, {Proposal: &others}}})
	for _, want := range []string{
		"the design the architect owes", "not by the clock",
		"# Changes proposed to documents you own",
		"puts 2 of them to you here, oldest first",
		older.ID, newer.ID,
		"decided by the architect, whose document it is",
		`record "amendment"`,
		"the events below and the changes proposed to your own documents",
	} {
		if !strings.Contains(message, want) {
			t.Errorf("the event's pass was not sent %q:\n%s", want, message)
		}
	}
	if strings.Contains(message, others.ID) {
		t.Errorf("the architect was put a proposal against the Lead Product Manager's document:\n%s", message)
	}
	if strings.Index(message, older.ID) > strings.Index(message, newer.ID) {
		t.Errorf("the newer proposal comes ahead of the older one:\n%s", message)
	}
	if strings.Contains(message, "No change proposed to a document you own is waiting") {
		t.Errorf("a pass put two proposals was also told none wait:\n%s", message)
	}
}

// A pass with none waiting is told so in one line, and one whose log could not
// be read is told that instead of being told there are none.
func TestAnEventPassWithNoProposalsWaitingIsToldSoInOneLine(t *testing.T) {
	t.Parallel()
	const none = "No change proposed to a document you own is waiting on your decision."
	decidedElsewhere := proposedToTheProductManager(1, time.Hour)
	message := architectEventPass(t, recurringAmendments{records: []amendment.Record{{Proposal: &decidedElsewhere}}})
	if strings.Count(message, none) != 1 || strings.Contains(message, "# Changes proposed to documents you own") {
		t.Errorf("the pass with nothing waiting was not told so once:\n%s", message)
	}

	unread := architectEventPass(t, recurringAmendments{fail: errors.New("the log is locked")})
	if strings.Contains(unread, none) || !strings.Contains(unread, "could not be read, so this pass does not say whether any wait on your decision") {
		t.Errorf("the pass whose log could not be read was not told so:\n%s", unread)
	}

	unwired := architectEventPass(t, nil)
	if strings.Contains(unwired, none) {
		t.Errorf("a pass with no log to read was told none wait:\n%s", unwired)
	}
}
