package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A run whose continuations keep coming back without taking it up is said to
// be not worked on, and to be headed for the development manager, rather than
// read off the phase the last process wrote as being developed.
func TestARunWhoseContinuationsTakeNothingUpIsNotSaidToBeDeveloped(t *testing.T) {
	t.Parallel()
	run := RunningRun{
		RunID:      "run-a",
		WorkItemID: "yoyodyne-a",
		Phase:      runstate.PhaseDeveloping,
		Stage:      StageOf(runstate.PhaseDeveloping),
		NoProcess:  "no live worker holds it",
		Unrecorded: "2 of the sweep's continuations in a row ended without taking the run up or writing anything to it",
	}
	if said := phaseOf(run); !strings.HasPrefix(said, "not being worked on: 2 of the sweep's continuations") {
		t.Errorf("phaseOf() = %q, want the run said to be not worked on", said)
	}
	moving := summarizeMoving(SummaryInputs{Standing: &Standing{Running: []RunningRun{run}}}, time.Now(), summaryNames{})
	if len(moving.Entries) != 1 {
		t.Fatalf("entries = %#v, want the one run", moving.Entries)
	}
	says := moving.Entries[0].Says
	if strings.Contains(says, "being developed") || !strings.Contains(says, "not being worked on") || !strings.Contains(says, "development manager") {
		t.Errorf("says %q, want it not worked on and headed for the development manager, never being developed", says)
	}
}

// A run with no process behind it and no count of continuations standing is
// still said to have nothing running it, with what ends such a run, rather
// than read off its phase as work under way.
func TestARunWithNoProcessAndNoCountStillSaysNothingIsRunningIt(t *testing.T) {
	t.Parallel()
	run := RunningRun{
		RunID:           "run-b",
		WorkItemID:      "yoyodyne-b",
		Phase:           runstate.PhaseDeveloping,
		Stage:           StageOf(runstate.PhaseDeveloping),
		NoProcess:       "no live worker holds it",
		NoProcessRemedy: "the sweep ends it after thirty minutes",
	}
	moving := summarizeMoving(SummaryInputs{Standing: &Standing{Running: []RunningRun{run}}}, time.Now(), summaryNames{})
	if len(moving.Entries) != 1 {
		t.Fatalf("entries = %#v, want the one run", moving.Entries)
	}
	entry := moving.Entries[0]
	if !strings.HasSuffix(entry.Says, "; nothing is running it any more") || strings.Contains(entry.Says, "not being worked on") {
		t.Errorf("says %q, want it said that nothing is running it", entry.Says)
	}
	detail := strings.Join(entry.Detail, "\n")
	if !strings.Contains(detail, run.NoProcess) || !strings.Contains(detail, run.NoProcessRemedy) {
		t.Errorf("detail = %q, want what was found and what ends such a run", detail)
	}
}
