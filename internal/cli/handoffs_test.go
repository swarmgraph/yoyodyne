package cli

import (
	"context"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs/crossing"
)

// parkedItemTracker is openItemTracker with its item parked until it is released.
type parkedItemTracker struct {
	*openItemTracker
	parking domain.WorkItemParking
}

func (t *parkedItemTracker) Show(ctx context.Context, id string) (beads.WorkItem, error) {
	item, err := t.openItemTracker.Show(ctx, id)
	item.Parking = t.parking
	return item, err
}

func (t *parkedItemTracker) Update(ctx context.Context, id string, change beads.WorkItemChange) (beads.WorkItem, error) {
	if change.Parking != nil {
		t.parking = *change.Parking
	}
	return t.openItemTracker.Update(ctx, id, change)
}

// stopWaitsWith is who the one entry for a stopped run waits with, read from
// the docket and the item's triage record: whoever it was escalated to until the
// entry is a question again, and then whoever a stopped run is for.
func stopWaitsWith(t *testing.T, parts components, run runstate.State) handoffs.Party {
	t.Helper()
	entries, err := parts.docket.List()
	if err != nil || len(entries) != 1 || entries[0].RunID != run.RunID {
		t.Fatalf("docket = %#v, %v, want the one stopped run", entries, err)
	}
	if entries[0].Undecided(time.Now()) {
		stopped, err := parts.store.Load(entries[0].RunID)
		if err != nil {
			t.Fatal(err)
		}
		return handoffs.Of(readmodel.StoppageMover(stopped, nil, false))
	}
	counters, err := parts.store.Triage().Counters(run.WorkItemID)
	if err != nil {
		t.Fatal(err)
	}
	decision, _ := counters.DecisionOf(run.RunID)
	return handoffs.Role(decision.EscalatedTo)
}

// A stop the development manager escalates is with the Lead Product Manager
// until she acts on its item, and each of her acts, taken in her conversation
// and carried out by the command line's own wiring, puts it back on the
// development manager's list.
func TestAnAnswerToAnEscalationPutsTheStopBackOnItsList(t *testing.T) {
	// Not parallel: the state root the components read is set here.
	const item = "yoyodyne-ifd.77"
	// The role whose conversation alone is wired to hand a stop back.
	const answeredBy = domain.RoleProductManager
	for action, crossed := range map[string]func(*testing.T, handoffs.Giver, handoffs.Party){
		`{"action":"update","id":"` + item + `","note":"the label rules stand as written","reason":"it answers the question"}`: func(t *testing.T, gave handoffs.Giver, took handoffs.Party) {
			crossing.Crossed(t, handoffs.AnsweredByUpdate, gave, took)
		},
		`{"action":"unpark","id":"` + item + `","reason":"the label rules are settled"}`: func(t *testing.T, gave handoffs.Giver, took handoffs.Party) {
			crossing.Crossed(t, handoffs.AnsweredByRelease, gave, took)
		},
		`{"action":"grant","id":"` + item + `","budget":"` + runstate.TriageReviewRoundBudget + `","reason":"it is worth another round"}`: func(t *testing.T, gave handoffs.Giver, took handoffs.Party) {
			crossing.Crossed(t, handoffs.AnsweredByGrant, gave, took)
		},
	} {
		t.Run(action, func(t *testing.T) {
			t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
			parts, err := buildComponents(writeConfig(t, validConfig))
			if err != nil {
				t.Fatalf("buildComponents() error = %v", err)
			}
			run := stoppedRunOf(item)
			if err := parts.store.Create(run); err != nil {
				t.Fatal(err)
			}
			if _, err := docketerFrom(parts).RecordStoppedRun(run); err != nil {
				t.Fatal(err)
			}
			// A grant is hers only once the development manager's own raises are spent.
			for range runstate.MaxDelegatedCapCrossings {
				if _, err := parts.store.Triage().CrossCap(context.Background(), item, domain.RoleDevelopmentManager, runstate.TriageReviewRoundBudget, "narrow findings", time.Now(), triageCapsOf(parts)); err != nil {
					t.Fatal(err)
				}
			}
			tracker := &parkedItemTracker{openItemTracker: &openItemTracker{id: item, title: "the label rules"}, parking: domain.WorkItemParking("the label rules are in question")}
			manager := developmentManagerSessionDeciding(t, parts, &scriptedChatBackend{replies: []string{"It is hers.\n\n```yoyodyne-tracker\n{\"actions\":[" +
				`{"action":"triage","id":"` + item + `","run":"` + run.RunID + `","decision":"escalate","to":"product-manager","reason":"which labels are wanted is a question of intent"}` + "]}\n```\n\n```yoyodyne-report\n" +
				`{"reports":[{"severity":"warning","for":"product-manager","message":"` + item + ` waits on which labels are wanted."}]}` + "\n```\n"}}, tracker)
			if escalated := sendTriageTurn(t, manager, "Work the docket."); !escalated.Applied {
				t.Fatalf("the escalation was not recorded: %#v", escalated)
			}
			if with := stopWaitsWith(t, parts, run); with != handoffs.Role(domain.RoleProductManager) {
				t.Fatalf("the stop waits with %q once escalated, want the Lead Product Manager", with)
			}

			lead := productManagerSession(t, parts, &scriptedChatBackend{replies: []string{"Answered.\n\n```yoyodyne-tracker\n{\"actions\":[" + action + "]}\n```\n"}}, tracker)
			answered := sendTriageTurn(t, lead, "What of the label rules?")
			if !answered.Applied {
				t.Fatalf("the act was not carried out: %#v", answered)
			}
			crossed(t, handoffs.Giver{Act: handoffs.Act(answered.Action.Action), Only: answeredBy}, stopWaitsWith(t, parts, run))
		})
	}
}
