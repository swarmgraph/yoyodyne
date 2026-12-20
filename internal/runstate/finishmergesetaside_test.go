package runstate

import (
	"testing"
	"time"
)

// A request to finish a merge reads as set aside only where the work session
// wrote it so, and only for the integration stop it was asked about: one refused
// for another reason, one still outstanding, and one set aside before the run's
// current stop say nothing about that stop.
func TestAFinishMergeSetAsideIsReadOnlyForTheStopItWasAbout(t *testing.T) {
	t.Parallel()
	stoppedAt := time.Date(2026, 8, 19, 11, 0, 0, 0, time.UTC)
	refusedAt := stoppedAt.Add(4 * time.Hour)
	request := func(refused string, at *time.Time) *RecoveryContinuation {
		return &RecoveryContinuation{RequestID: "dm-1", Action: RecoverFinishMerge, Reason: "finish it", RequestedAt: stoppedAt, Refused: refused, RefusedAt: at}
	}
	state := State{IntegrationStop: &IntegrationStop{Cause: CauseDirtyPrimary, RecordedAt: stoppedAt}}

	state.RecoveryContinuation = request(FinishMergeSetAsidePrefix+"another item carries the work", &refusedAt)
	if why, setAside := state.FinishMergeSetAside(); !setAside || why != "another item carries the work" {
		t.Fatalf("FinishMergeSetAside() = %q, %t; want the reason without its opening", why, setAside)
	}
	earlier := stoppedAt.Add(-time.Hour)
	for name, asked := range map[string]*RecoveryContinuation{
		"no request":                    nil,
		"outstanding":                   request("", nil),
		"refused for another reason":    request("the branch is gone", &refusedAt),
		"set aside before this stop":    request(FinishMergeSetAsidePrefix+"another item carries the work", &earlier),
		"a continuation, not the merge": {RequestID: "dm-2", Action: RecoverContinue, RequestedAt: stoppedAt, Refused: FinishMergeSetAsidePrefix + "x", RefusedAt: &refusedAt},
	} {
		state.RecoveryContinuation = asked
		if why, setAside := state.FinishMergeSetAside(); setAside {
			t.Errorf("%s: FinishMergeSetAside() = %q, true; want false", name, why)
		}
	}
}
