package cli

// Work a role finishes in its own conversation, through the real reading and
// the real trigger (docs/designs/finished-conversation-work.md).

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/finishedwork"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

// finishedListing is the tracker as finished work reads and writes it, over
// the listing a pass reads.
type finishedListing struct{ *passWorkListing }

func (l finishedListing) Show(_ context.Context, id string) (beads.WorkItem, error) {
	for _, item := range l.items {
		if item.ID == id {
			return item, nil
		}
	}
	return beads.WorkItem{}, errors.New("no such item")
}

func (l finishedListing) Update(_ context.Context, id string, change beads.WorkItemChange) (beads.WorkItem, error) {
	for i, item := range l.items {
		if item.ID == id {
			l.items[i].Notes = strings.TrimSpace(item.Notes + "\n\n" + change.AppendNotes)
			return l.items[i], nil
		}
	}
	return beads.WorkItem{}, errors.New("no such item")
}

const recoveredRun = "ex-recover"

// A development manager's pass that says, in a "left" entry, that it finished
// an item carried in its conversation records it: one note and one follow-up,
// the item judged taken and no passed-over note. Its next pass lists the item
// apart from its work to take and writes no such note; the Lead Product
// Manager's pass is handed it under its own heading with the role's reason;
// and once she sends it back, the item is back in the work to take with her
// reason said under it.
func TestFinishedConversationWorkReachesTheLeadProductManagerAndIsSentBack(t *testing.T) {
	t.Parallel()
	listing := &passWorkListing{items: []beads.WorkItem{
		{ID: recoveredRun, Title: "Recover the redeploy-stopped run", Status: "open", Priority: 0, Executor: domain.ConversationWith(domain.RoleDevelopmentManager)},
	}}
	root := t.TempDir()
	followUps, err := runstate.NewFollowUpStore(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	sweeps, err := runstate.NewSweepStore(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 13, 8, 50, 0, 0, time.UTC)
	tracker := finishedListing{listing}
	finished := finishedWork{tracker: tracker, followUps: func() (*runstate.FollowUpStore, error) { return followUps, nil }, now: func() time.Time { return at }}
	role := &scriptedPasses{accounts: []sweep.Result{
		leaves(sweep.Left{Item: recoveredRun, Reason: "the run is recovered and its change landed", WaitsOn: sweep.LeftWaitsOnClose}),
	}}
	notes := notesByItem{}
	trigger := orchestrator.Trigger{
		Tasks: map[string]config.RecurringTask{
			"dm-pass": {Role: domain.RoleDevelopmentManager, Every: config.Duration(45 * time.Minute), Enabled: true, Prompt: "Move the work.", MaxTurns: 1},
		},
		Claims: sweeps, Reports: sweeps, Roles: role, ItemNotes: notes, Clock: settableClock{at: &at},
		ConversationWork: sweepConversationWork{items: listing, followUps: followUps},
		FinishedWork:     finished,
	}
	fire := func() {
		t.Helper()
		if fired, err := trigger.Fire(context.Background()); err != nil || len(fired.Fired) != 1 {
			t.Fatalf("Fire() = %+v, %v", fired, err)
		}
		at = at.Add(time.Hour)
	}
	fire()
	fire()

	kept, _ := followUps.List()
	if open := finishedwork.Open(kept); len(open) != 1 || finishedwork.Item(open[0]) != recoveredRun {
		t.Fatalf("open finished follow-ups = %+v, want one for %s", open, recoveredRun)
	}
	if reason, found := finishedwork.ReasonIn(listing.items[0].Notes); !found || reason != "the run is recovered and its change landed" {
		t.Fatalf("the item's notes = %q, want the finished note with the role's reason", listing.items[0].Notes)
	}
	if len(notes[recoveredRun]) != 0 {
		t.Fatalf("a pass wrote a passed-over note on the finished item: %q", notes[recoveredRun])
	}
	recorded, _, err := sweeps.List()
	if err != nil || len(recorded) != 2 {
		t.Fatalf("passes = %d, %v", len(recorded), err)
	}
	if first := entryFor(t, recorded[0], recoveredRun); !first.Taken {
		t.Fatalf("the pass that finished it recorded %+v, want it taken", first)
	}
	if second := entryFor(t, recorded[1], recoveredRun); !second.Apart || !strings.Contains(second.HeldOutside, "waits for the Lead Product Manager to close it") {
		t.Fatalf("the next pass recorded %+v, want it listed apart as waiting to be closed", second)
	}
	if !strings.Contains(role.messages[1], apartHeading) || !strings.Contains(role.messages[1], "you recorded it finished at") {
		t.Fatalf("the next pass was not shown the item apart:\n%s", role.messages[1])
	}

	// The Lead Product Manager's pass is handed it under its own heading.
	lead := &scriptedPasses{}
	leadTrigger := orchestrator.Trigger{
		Tasks: map[string]config.RecurringTask{
			"pm-sweep": {Role: domain.RoleProductManager, Every: config.Duration(45 * time.Minute), Enabled: true, Prompt: "Sweep.", MaxTurns: 1},
		},
		Claims: sweeps, Reports: sweeps, Roles: lead, ItemNotes: notes, Clock: settableClock{at: &at},
		ConversationWork: sweepConversationWork{items: listing, followUps: followUps},
		FinishedWork:     finished,
	}
	if fired, err := leadTrigger.Fire(context.Background()); err != nil || len(fired.Fired) != 1 {
		t.Fatalf("Fire() = %+v, %v", fired, err)
	}
	for _, want := range []string{"## " + finishedwork.HeadingTitle + " (1)", "Recover the redeploy-stopped run (" + recoveredRun + ")", "finished by the development manager", "reason: the run is recovered and its change landed"} {
		if !strings.Contains(lead.messages[0], want) {
			t.Fatalf("the Lead Product Manager's pass does not say %q:\n%s", want, lead.messages[0])
		}
	}

	// She sends it back; the role's next pass has it as work again, with her
	// reason.
	if _, found, err := finishedwork.SendBack(followUps, recoveredRun, "its merge has not landed on main yet", at); err != nil || !found {
		t.Fatalf("SendBack = %v, %v", found, err)
	}
	fire()
	recorded, _, _ = sweeps.List()
	if back := entryFor(t, recorded[len(recorded)-1], recoveredRun); back.Apart {
		t.Fatalf("the item sent back is still listed apart: %+v", back)
	}
	if said := role.messages[len(role.messages)-1]; !strings.Contains(said, "the Lead Product Manager sent it back") || !strings.Contains(said, "its merge has not landed on main yet") {
		t.Fatalf("the pass after the send-back was not told her reason:\n%s", said)
	}
}
