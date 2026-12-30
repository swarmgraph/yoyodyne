package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// The Lead Product Manager's pass opens with the list where there is one, says
// nothing where there is none, and records a reading that failed.
func TestTheLeadProductManagersPassIsHandedTheItemsNotYetSettled(t *testing.T) {
	t.Parallel()

	const section = "## Items that do not say whether they build the document they name (1)\n"
	for name, test := range map[string]struct {
		section string
		err     error
	}{"one to settle": {section: section}, "none": {}, "not read": {err: errors.New("the tracker is away")}} {
		store, role := sweepStore(t), &wokenRole{answers: []scriptedTurn{{result: complete("looked")}}}
		trigger := Trigger{Tasks: productManagerSweep(), Claims: store, Reports: store, Roles: role, Clock: recurringClock{},
			UnansweredBuilds: func(context.Context) (string, error) { return test.section, test.err }}
		if _, err := trigger.Fire(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(role.messages[0], "whether they build"); got != (test.section != "") {
			t.Errorf("%s: the pass was handed the list = %t", name, got)
		}
		recorded, _, err := store.List()
		if err != nil || len(recorded) != 1 {
			t.Fatalf("recorded %+v, %v", recorded, err)
		}
		if got := strings.Contains(recorded[0].Problem, "the tracker is away"); got != (test.err != nil) {
			t.Errorf("%s: problem = %q", name, recorded[0].Problem)
		}
	}
}
