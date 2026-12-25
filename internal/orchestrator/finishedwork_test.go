package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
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
	judged, problems := trigger.recordFinished(context.Background(), "pass-1", domain.RoleDevelopmentManager, account, delivered)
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
	judged, problems = Trigger{}.recordFinished(context.Background(), "pass-1", domain.RoleDevelopmentManager, account, fresh)
	if judged[0].Taken || len(problems) != 1 {
		t.Fatalf("unwired: judged = %+v, problems = %v", judged, problems)
	}
}
