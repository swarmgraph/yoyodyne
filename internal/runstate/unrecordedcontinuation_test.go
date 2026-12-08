package runstate

import (
	"strings"
	"testing"
	"time"
)

// Endings with nothing else written to the run between them are one row; a
// later write to the run starts the next ending on a row of its own.
func TestUnrecordedContinuationsCountOnlyEndingsInARow(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 7, 16, 40, 0, 0, time.UTC)
	state := State{UpdatedAt: start.Add(-time.Hour)}
	if _, current := state.CurrentUnrecordedContinuations(); current || state.UnrecordedContinuationsSays() != "" {
		t.Fatal("a run no continuation reached reads as having a row")
	}
	for ending := 1; ending <= 2; ending++ {
		row := state.RecordUnrecordedContinuation("the item now waits on yoyodyne-b", start.Add(time.Duration(ending)*10*time.Minute))
		if row.Count != ending || !row.Since.Equal(start.Add(10*time.Minute)) {
			t.Fatalf("ending %d: row = %#v", ending, row)
		}
	}
	said := state.UnrecordedContinuationsSays()
	if !strings.Contains(said, "2 of the sweep's continuations in a row") || !strings.Contains(said, "yoyodyne-b") || !strings.Contains(said, "development manager") {
		t.Errorf("says %q, want the count, the latest ending and the hand-back named", said)
	}
	if err := state.UnrecordedContinuations.Validate(); err != nil {
		t.Errorf("Validate() = %v", err)
	}

	// Something else wrote to the run: the row no longer stands.
	state.UpdatedAt = start.Add(25 * time.Minute)
	if _, current := state.CurrentUnrecordedContinuations(); current {
		t.Fatal("a row broken by a later write still reads as standing")
	}
	if row := state.RecordUnrecordedContinuation("again", start.Add(30*time.Minute)); row.Count != 1 {
		t.Errorf("row after a later write = %#v, want a fresh row of one", row)
	}
}

func TestUnrecordedContinuationsRefuseARowTheSweepCouldNotWrite(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 7, 16, 40, 0, 0, time.UTC)
	for name, row := range map[string]UnrecordedContinuations{
		"no count":       {Since: at, Last: at},
		"no times":       {Count: 1},
		"last too early": {Count: 2, Since: at, Last: at.Add(-time.Minute)},
	} {
		if err := row.Validate(); err == nil {
			t.Errorf("%s: Validate() accepted %#v", name, row)
		}
	}
}
