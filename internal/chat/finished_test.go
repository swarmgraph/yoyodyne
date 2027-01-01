package chat

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/finishedwork"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs/crossing"
)

const finishedItem = "yoyodyne-9j7"

func finishedTracker(executor domain.WorkItemExecutor, status string) *fakeTracker {
	return &fakeTracker{items: map[string]beads.WorkItem{
		finishedItem: {ID: finishedItem, Title: "Recover the redeploy-stopped run", Status: status, Priority: 0, Executor: executor},
	}}
}

func finishedStore(t *testing.T) *runstate.FollowUpStore {
	t.Helper()
	store, err := runstate.NewFollowUpStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	return store
}

// The development manager records an item carried in her own conversation as
// finished: one note naming her conversation and her reason, and one follow-up
// owned by the Lead Product Manager whose check is the item being closed.
func TestTheDevelopmentManagerRecordsHerConversationWorkFinished(t *testing.T) {
	t.Parallel()
	tracker := finishedTracker(domain.ConversationWith(domain.RoleDevelopmentManager), "open")
	store := finishedStore(t)
	options := triageOptions(t, tracker, nil, trackerReply("It is done.",
		`{"action":"finished","id":"`+finishedItem+`","reason":"the stopped run is recovered and its change landed"}`))
	options.FinishedWork = store
	reply := triageSend(t, options)
	if len(reply.Actions) != 1 || !reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Summary, "the Lead Product Manager is handed it") {
		t.Fatalf("actions = %#v", reply.Actions)
	}
	if len(tracker.updates) != 1 || !strings.Contains(tracker.updates[0].change.AppendNotes, "Finished by the development manager, in conversation ") ||
		!strings.Contains(tracker.updates[0].change.AppendNotes, "Reason: the stopped run is recovered and its change landed") {
		t.Fatalf("updates = %#v, want one note", tracker.updates)
	}
	kept, _ := store.List()
	open := finishedwork.Open(kept)
	if len(open) != 1 || open[0].Owner != ownership.MoverProductManager || open[0].Waits != ownership.MoverDevelopmentManager || open[0].Check.Name != followup.CheckItemClosed {
		t.Fatalf("follow-ups = %+v", kept)
	}
	crossing.Crossed(t, handoffs.WorkFinished, actionGives(t, reply, domain.RoleDevelopmentManager), handoffs.Of(open[0].Owner))
}

// An item another role carries is refused with nothing written, so a role
// cannot record another role's item as finished.
func TestARoleCannotRecordAnotherRolesItemFinished(t *testing.T) {
	t.Parallel()
	tracker := finishedTracker(domain.ConversationWith(domain.RoleArchitect), "open")
	store := finishedStore(t)
	options := triageOptions(t, tracker, nil, trackerReply("It is done.",
		`{"action":"finished","id":"`+finishedItem+`","reason":"done"}`))
	options.FinishedWork = store
	reply := triageSend(t, options)
	if len(reply.Actions) != 1 || reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Failure, "architect's conversation") {
		t.Fatalf("actions = %#v, want the act refused", reply.Actions)
	}
	if kept, _ := store.List(); len(kept) != 0 || len(tracker.updates) != 0 {
		t.Fatalf("a refusal wrote %d follow-ups and %d updates", len(kept), len(tracker.updates))
	}
}

// Recording finished work is the architect's and the development manager's;
// the Lead Product Manager closes work instead, so she is not offered it.
func TestOnlyTheRolesThatCarryConversationWorkRecordItFinished(t *testing.T) {
	t.Parallel()
	for _, role := range ConversationalRoles() {
		authority, _ := AuthorityFor(role)
		want := role == domain.RoleArchitect || role == domain.RoleDevelopmentManager
		if may := authority.MayAct(actionFinished); may != want {
			t.Errorf("the %s may record work finished = %v, want %v", role, may, want)
		}
	}
	for _, contract := range []string{architectContract, developmentManagerContract} {
		if !strings.Contains(contract, `"action":"finished"`) || !strings.Contains(contract, finishedClause) {
			t.Error("a contract of a role holding the action does not offer it")
		}
	}
}

// The Lead Product Manager sending back an item recorded finished closes its
// follow-up as hers with her reason and notes it on the item; the epic record
// is not asked.
func TestTheLeadProductManagerSendsBackFinishedWork(t *testing.T) {
	t.Parallel()
	tracker := finishedTracker(domain.ConversationWith(domain.RoleDevelopmentManager), "open")
	store := finishedStore(t)
	if _, err := store.Add(finishedwork.FollowUp(domain.RoleDevelopmentManager, tracker.items[finishedItem], fixedClock{}.Now())); err != nil {
		t.Fatal(err)
	}
	record := &sendingBack{}
	options := triageOptions(t, tracker, nil, trackerReply("Not yet.",
		`{"action":"send-back","id":"`+finishedItem+`","reason":"its change has not landed on main"}`))
	options.Role, options.Agent = domain.RoleProductManager, string(domain.RoleProductManager)
	options.Reports = &fakeReports{}
	options.EpicSendBack = record
	options.FinishedWork = store
	reply := triageSend(t, options)
	if len(reply.Actions) != 1 || !reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Summary, "back to the development manager as not finished") {
		t.Fatalf("actions = %#v", reply.Actions)
	}
	if record.item != "" {
		t.Fatalf("the epic record was asked to send back %q", record.item)
	}
	kept, _ := store.List()
	if len(kept) != 1 || kept[0].State != followup.StateClosed || kept[0].Closed.By != followup.ClosedByOwner || kept[0].Closed.Reason != "its change has not landed on main" {
		t.Fatalf("follow-ups = %+v, want the one closed by its owner with her reason", kept)
	}
	if len(tracker.updates) != 1 || !strings.Contains(tracker.updates[0].change.AppendNotes, "Sent back to the development manager, which recorded it finished") {
		t.Fatalf("updates = %#v", tracker.updates)
	}
}

// A finish in a record that cannot be read is said as the reason nothing was
// sent back, beside the epic work's own refusal; where the epic work takes the
// send-back, it stands.
func TestASendBackSaysWhenAFollowUpCouldNotBeRead(t *testing.T) {
	t.Parallel()
	for name, refusal := range map[string]error{"the epic work refuses": errors.New("nothing waits about it"), "the epic work takes it": nil} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tracker := finishedTracker(domain.ConversationWith(domain.RoleDevelopmentManager), "open")
			root := t.TempDir()
			store, err := runstate.NewFollowUpStore(root, "yoyodyne")
			if err != nil {
				t.Fatal(err)
			}
			// One record reads and the finish of the item she means does not.
			if _, err := store.Add(finishedwork.FollowUp(domain.RoleArchitect, beads.WorkItem{ID: "yoyodyne-other"}, fixedClock{}.Now())); err != nil {
				t.Fatal(err)
			}
			finish, err := store.Add(finishedwork.FollowUp(domain.RoleDevelopmentManager, tracker.items[finishedItem], fixedClock{}.Now()))
			if err != nil {
				t.Fatal(err)
			}
			if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
				if err != nil || entry.Name() != finish.ID+".json" {
					return err
				}
				return os.WriteFile(path, []byte("{"), 0o600)
			}); err != nil {
				t.Fatal(err)
			}
			options := triageOptions(t, tracker, nil, trackerReply("Not yet.",
				`{"action":"send-back","id":"`+finishedItem+`","reason":"not landed"}`))
			options.Role, options.Agent = domain.RoleProductManager, string(domain.RoleProductManager)
			options.Reports = &fakeReports{}
			options.EpicSendBack = &sendingBack{err: refusal}
			options.FinishedWork = store
			reply := triageSend(t, options)
			if len(reply.Actions) != 1 || reply.Actions[0].Applied != (refusal == nil) {
				t.Fatalf("actions = %#v", reply.Actions)
			}
			if refusal == nil {
				return
			}
			for _, want := range []string{"the follow-ups could not be read", finish.ID, "not sent back as epic work either", refusal.Error()} {
				if !strings.Contains(reply.Actions[0].Failure, want) {
					t.Errorf("failure = %q, want it to say %q", reply.Actions[0].Failure, want)
				}
			}
		})
	}
}
