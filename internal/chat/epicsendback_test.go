package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
)

// sendingBack stands in for the record of epic events the command line wires:
// it keeps what it was asked and answers as it is told.
type sendingBack struct {
	item, reason string
	sent         []epicwake.Kept
	err          error
}

func (s *sendingBack) SendBack(item, reason string) ([]epicwake.Kept, error) {
	s.item, s.reason = item, reason
	return s.sent, s.err
}

func sendBackReply(t *testing.T, record *sendingBack, role domain.AgentRole) (Reply, *fakeTracker) {
	t.Helper()
	tracker := crossingTracker()
	options := triageOptions(t, tracker, nil, trackerReply("Giving it back.",
		`{"action":"send-back","id":"`+crossedItem+`","reason":"each of her passes publishes a document"}`))
	options.Role = role
	options.Agent = string(role)
	options.Reports = &fakeReports{}
	options.EpicSendBack = record
	return triageSend(t, options), tracker
}

// The Lead Product Manager sends work that moved up to her back from her pass:
// the record of epic events is given the item and her reason, and the item is
// noted with who it went back to and why.
func TestTheLeadProductManagerSendsWorkThatMovedUpBack(t *testing.T) {
	t.Parallel()
	record := &sendingBack{sent: []epicwake.Kept{{Event: epicwake.Event{Key: "parts", Role: domain.RoleArchitect, Items: []string{crossedItem}}}}}
	reply, tracker := sendBackReply(t, record, domain.RoleProductManager)
	if len(reply.Actions) != 1 || !reply.Actions[0].Applied {
		t.Fatalf("actions = %#v", reply.Actions)
	}
	if record.item != crossedItem || record.reason != "each of her passes publishes a document" {
		t.Fatalf("the record was asked to send back %q for %q", record.item, record.reason)
	}
	if summary := reply.Actions[0].Summary; !strings.Contains(summary, "back to the architect, which is woken for it about 10 minutes after") {
		t.Fatalf("the send-back is reported as %q", summary)
	}
	if len(tracker.updates) != 1 || !strings.Contains(tracker.updates[0].change.AppendNotes, "Sent back to the architect, which carried it before it moved up") ||
		!strings.Contains(tracker.updates[0].change.AppendNotes, "Reason: each of her passes publishes a document") {
		t.Fatalf("updates = %#v, want a note naming the role and her reason", tracker.updates)
	}
}

// A refusal from the record, such as a role with no recurring task to wake it,
// is handed back whole and writes nothing on the item.
func TestASendBackTheRecordRefusesWritesNothing(t *testing.T) {
	t.Parallel()
	record := &sendingBack{err: errors.New("the architect has no conversation a pass for " + crossedItem + " could be taken in, because no enabled recurring task wakes that role")}
	reply, tracker := sendBackReply(t, record, domain.RoleProductManager)
	if len(reply.Actions) != 1 || reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Failure, "no enabled recurring task wakes that role") {
		t.Fatalf("actions = %#v, want the refusal handed back", reply.Actions)
	}
	if len(tracker.updates) != 0 {
		t.Fatalf("updates = %#v, want none", tracker.updates)
	}
}

// Sending back is the Lead Product Manager's alone.
func TestOnlyTheLeadProductManagerSendsWorkBack(t *testing.T) {
	t.Parallel()
	for _, role := range ConversationalRoles() {
		authority, _ := AuthorityFor(role)
		if may := authority.MayAct(actionSendBack); may != (role == domain.RoleProductManager) {
			t.Errorf("the %s may send work back = %v", role, may)
		}
	}
	record := &sendingBack{}
	options := triageOptions(t, crossingTracker(), nil, trackerReply("Giving it back.",
		`{"action":"send-back","id":"`+crossedItem+`","reason":"hers"}`))
	options.EpicSendBack = record
	if _, err := openTestSession(t, options).Send(context.Background(), "Work the docket."); err == nil ||
		!strings.Contains(err.Error(), `asked for the "send-back" tracker action, which that role has no authority for`) {
		t.Fatalf("Send() error = %v, want the development manager refused", err)
	}
	if record.item != "" {
		t.Fatalf("the development manager's send-back reached the record for %q", record.item)
	}
}
