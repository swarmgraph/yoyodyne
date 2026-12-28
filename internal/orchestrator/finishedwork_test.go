package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/finishedwork"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

type finishedRecords struct {
	recorded []string
	refuse   map[string]error
}

func (f *finishedRecords) Record(_ context.Context, _ domain.AgentRole, item, reason, _ string) error {
	if err := f.refuse[item]; err != nil {
		return err
	}
	f.recorded = append(f.recorded, item+": "+reason)
	return nil
}

func (f *finishedRecords) Section(context.Context) (string, error) { return "", nil }

// An item the account says is finished is recorded and judged taken; one the
// record refuses stays left with its reason, and the refusal is said as a
// problem of the pass; an ordinary left entry is not recorded at all.
func TestAPassRecordsTheItemsItsAccountSaysAreFinished(t *testing.T) {
	t.Parallel()
	records := &finishedRecords{refuse: map[string]error{"ex-2": errors.New("refused: ex-2 is already closed")}}
	trigger := Trigger{FinishedWork: records}
	account := &sweep.Result{Left: []sweep.Left{
		{Item: "ex-1", Reason: "recovered", WaitsOn: sweep.LeftWaitsOnClose},
		{Item: "ex-2", Reason: "done too", WaitsOn: sweep.LeftWaitsOnClose},
		{Item: "ex-3", Reason: "not reached"},
	}}
	delivered := []runstate.DeliveredWork{{ID: "ex-1", Reason: "recovered"}, {ID: "ex-2", Reason: "done too"}, {ID: "ex-3", Reason: "not reached"}}
	judged, problems := trigger.recordFinished(context.Background(), "pass-1", domain.RoleDevelopmentManager, account, delivered, &passFinishes{})
	if len(records.recorded) != 1 || records.recorded[0] != "ex-1: recovered" {
		t.Fatalf("recorded = %v, want ex-1 alone", records.recorded)
	}
	if !judged[0].Taken || judged[0].Reason != "" || judged[1].Taken || judged[2].Taken {
		t.Fatalf("judged = %+v", judged)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "ex-2 was not recorded finished") {
		t.Fatalf("problems = %v", problems)
	}
	// Without anything wired, nothing is taken and the pass says so.
	fresh := []runstate.DeliveredWork{{ID: "ex-1", Reason: "recovered"}}
	judged, problems = Trigger{}.recordFinished(context.Background(), "pass-1", domain.RoleDevelopmentManager, account, fresh, &passFinishes{})
	if judged[0].Taken || len(problems) != 1 {
		t.Fatalf("unwired: judged = %+v, problems = %v", judged, problems)
	}
}

func saysFinished(reason string) *sweep.Result {
	result := complete("Finished the capacity design.")
	result.Left = []sweep.Left{{Item: capacityDesign, Reason: reason, WaitsOn: sweep.LeftWaitsOnClose}}
	return result
}

// firePassesRecordingFinishes fires three passes over the capacity design, the
// first two of which leave it.
func firePassesRecordingFinishes(t *testing.T, records *finishedRecords, notes *itemNotes, third ...scriptedTurn) (*wokenRole, runstate.Sweep) {
	t.Helper()
	role := &wokenRole{answers: append([]scriptedTurn{leftAgainTurn("Took nothing."), leftAgainTurn("Took nothing.")}, third...)}
	store, clock := sweepStore(t), &movingRecurringClock{now: recurringNow}
	trigger := Trigger{Tasks: architectPass(), Claims: store, Reports: store, Roles: role,
		ConversationWork: capacityQueue(""), ItemNotes: notes, FinishedWork: records, Clock: clock}
	for range 3 {
		if _, err := trigger.Fire(context.Background()); err != nil {
			t.Fatalf("Fire() error = %v", err)
		}
		clock.now = clock.now.Add(time.Hour)
	}
	recorded, _, err := store.List()
	if err != nil || len(recorded) != 3 {
		t.Fatalf("recorded = %+v (%v), want 3 passes", recorded, err)
	}
	return role, recorded[2]
}

// A pass told to stop leaving an item, whose account says it is finished, has
// not left it: it takes no further turn, and nothing says it left it again.
func TestAnItemLeftTwiceAndThenFinishedIsNotSentBack(t *testing.T) {
	t.Parallel()
	records, notes := &finishedRecords{}, &itemNotes{}
	role, third := firePassesRecordingFinishes(t, records, notes, scriptedTurn{result: saysFinished("the design landed")})
	if len(role.messages) != 3 {
		t.Fatalf("turns = %d, want 3: a pass that finished the item is not sent back", len(role.messages))
	}
	if !strings.Contains(role.messages[2], "This pass does not leave it again") || !strings.Contains(role.messages[2], `"waits_on":"close"`) {
		t.Errorf("the third pass was not told finishing the item is an answer:\n%s", role.messages[2])
	}
	if len(records.recorded) != 1 || records.recorded[0] != capacityDesign+": the design landed" {
		t.Errorf("recorded = %v, want the finish recorded once", records.recorded)
	}
	if first := third.Delivered[0]; !first.Taken || first.SentBack || first.LeftInARow != 0 {
		t.Errorf("first = %+v, want it taken", first)
	}
	if strings.Contains(third.Problem, capacityDesign) {
		t.Errorf("problem = %q, want nothing about the finished item", third.Problem)
	}
	if written := notes.notes[capacityDesign]; len(written) != 2 {
		t.Errorf("notes = %v, want only the two earlier passes' notes", written)
	}
}

// An item the role already recorded finished, with the "finished" action on
// this pass, and also named in "left", is finished: the pass's record says
// nothing went wrong and the item is taken. One an earlier pass finished is
// listed apart, and is not taken by this one.
func TestAnItemAlreadyRecordedFinishedIsNotSaidToHaveFailed(t *testing.T) {
	t.Parallel()
	records := &finishedRecords{refuse: map[string]error{"ex-1": fmt.Errorf("refused: %w", finishedwork.ErrAlreadyRecorded), "ex-2": finishedwork.ErrAlreadyRecorded}}
	account := &sweep.Result{Left: []sweep.Left{
		{Item: "ex-1", Reason: "done", WaitsOn: sweep.LeftWaitsOnClose},
		{Item: "ex-2", Reason: "done", WaitsOn: sweep.LeftWaitsOnClose},
	}}
	judged, problems := Trigger{FinishedWork: records}.recordFinished(context.Background(), "pass-1", domain.RoleArchitect, account,
		[]runstate.DeliveredWork{{ID: "ex-1", Reason: "done"}, {ID: "ex-2", Apart: true}}, &passFinishes{})
	if len(problems) != 0 || !judged[0].Taken || judged[1].Taken {
		t.Fatalf("judged = %+v, problems = %v", judged, problems)
	}
}

// A role that may not record its work finished is not offered it by its pass.
func TestOnlyARoleThatMayRecordWorkFinishedIsOfferedIt(t *testing.T) {
	t.Parallel()
	for role, offered := range map[domain.AgentRole]bool{
		domain.RoleArchitect: true, domain.RoleDevelopmentManager: true, domain.RoleProductManager: false, domain.RoleProgramManager: false,
	} {
		streak := &leaveStreak{item: "ex-1", earlier: 2, pressed: true}
		account := &sweep.Result{Left: []sweep.Left{{Item: "ex-1", Reason: "not reached"}}}
		for name, text := range map[string]string{
			"start of the pass": streak.message(role),
			"further turn":      closingContract(firing{task: config.RecurringTask{Role: role}}, true),
			"sent back":         Trigger{}.sendBackLeft(context.Background(), "pass-1", role, streak, &passFinishes{}, nil, nil, account),
		} {
			if got := strings.Contains(text, `"waits_on":"close"`); text == "" || got != offered {
				t.Errorf("%s, %s: offered = %v, want %v:\n%s", role, name, got, offered, text)
			}
		}
	}
}

// A finish that is refused leaves the item left: the pass is sent back once,
// told why, and the item counts as left again where the pass does no more.
func TestAFinishThatIsRefusedStillCountsAsLeft(t *testing.T) {
	t.Parallel()
	refusal := map[string]error{capacityDesign: errors.New("refused: it is carried by another role")}
	records, notes := &finishedRecords{refuse: refusal}, &itemNotes{}
	role, third := firePassesRecordingFinishes(t, records, notes,
		scriptedTurn{result: saysFinished("done")}, scriptedTurn{result: saysFinished("done")})
	if len(role.messages) != 4 || !strings.Contains(role.messages[3], "it is carried by another role") {
		t.Fatalf("messages = %q, want the pass sent back once and told why", role.messages[2:])
	}
	if first := third.Delivered[0]; first.Taken || !first.SentBack || first.LeftInARow != 3 {
		t.Errorf("first = %+v, want it left a 3rd time after being sent back", first)
	}
	if len(notes.notes[capacityDesign]) != 3 {
		t.Errorf("notes = %v, want the third leave noted", notes.notes[capacityDesign])
	}

	// Sent back, a pass that decides the item instead has taken it, and the
	// refused finish is not tried again or said as a problem.
	decided := settledBy(sweep.Settled{Item: capacityDesign, Decision: "two at once", Assumptions: []string{"eight cores"}})
	_, third = firePassesRecordingFinishes(t, &finishedRecords{refuse: refusal}, &itemNotes{},
		scriptedTurn{result: saysFinished("done")}, scriptedTurn{result: decided})
	if first := third.Delivered[0]; !first.Taken || first.Settled != runstate.SettledDecided {
		t.Errorf("first = %+v, want it decided", first)
	}
	if strings.Contains(third.Problem, "not recorded finished") {
		t.Errorf("problem = %q, want no word of the refused finish", third.Problem)
	}
}

// The check before a scheduled pass reads the finished work for the Lead
// Product Manager only, and only where the trigger hands it to her.
func TestOnlyTheLeadProductManagersScheduledPassComparesFinishedWork(t *testing.T) {
	t.Parallel()
	wired := Trigger{FinishedWork: &finishedRecords{}}
	for _, role := range []domain.AgentRole{domain.RoleProductManager, domain.RoleArchitect, domain.RoleDevelopmentManager, domain.RoleProgramManager} {
		if got := slicesHas(wired.passKinds(PassScope{Role: role}), ChangeFinishedWork); got != (role == domain.RoleProductManager) {
			t.Errorf("%s compares the finished work = %v", role, got)
		}
	}
	if slicesHas(Trigger{}.passKinds(PassScope{Role: domain.RoleProductManager}), ChangeFinishedWork) {
		t.Error("an unwired trigger compares the finished work")
	}
}
