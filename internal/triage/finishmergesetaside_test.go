package triage

import (
	"strings"
	"testing"
	"time"
)

// Once the development manager's request to finish an approved change's merge
// is set aside, the entry's next-step lines agree with the set-aside line under
// the counters: they give the harness's reason and no longer send her to resume
// the run. An entry whose request was not set aside reads exactly as before.
func TestAFinishMergeSetAsideIsWhatTheNextStepLinesSay(t *testing.T) {
	t.Parallel()
	const reason = "you asked for it as request dm-1017-finish, and it was not carried out: it was set aside for the replacement yoyodyne-task.1, which carries the work now"
	for _, cause := range []string{"dirty-primary", CauseMergeQueueReleased} {
		t.Run(cause, func(t *testing.T) {
			t.Parallel()
			entry := Entry{
				Class: ClassStoppedRun, RunID: "run-1", WorkItemID: "yoyodyne-task",
				IntegrationStop: &IntegrationStop{Cause: cause, Phase: "integrating", Title: "the primary checkout carried state the harness does not own"},
			}
			before := entry.renderIntegrationStop() + entry.renderNextMover()
			if !strings.Contains(before, "yoyo triage resume") {
				t.Fatalf("with no request set aside the entry renders %q; want the resume named as before", before)
			}
			other := entry
			other.CarryOut = &CarryOut{Decision: FinishMergeRequest, Waiting: true, Refusal: "every slot is busy", RefusedAt: time.Now()}
			if got := other.renderIntegrationStop() + other.renderNextMover(); got != before {
				t.Fatalf("a request not set aside renders %q; want it exactly as %q", got, before)
			}

			entry.CarryOut = &CarryOut{
				Cause: CarryOutNoLongerApplies, Decision: FinishMergeRequest, Gate: "work-item",
				Refusal: reason, Clears: "Nothing needs to be done about it", RefusedAt: time.Date(2026, 8, 19, 15, 0, 0, 0, time.UTC),
			}
			mover := entry.renderNextMover()
			if !strings.Contains(mover, "Next mover: nobody") || !strings.Contains(mover, "set aside") || !strings.Contains(mover, reason) {
				t.Fatalf("next mover %q; want it to say the request was set aside, and why", mover)
			}
			stop := entry.renderIntegrationStop()
			if !strings.Contains(stop, "your request to finish its merge was set aside") {
				t.Fatalf("integration stop %q; want it to say the request was set aside", stop)
			}
			for _, line := range []string{mover, stop} {
				if strings.Contains(line, "yoyo triage resume") || strings.Contains(line, "what it needs is") {
					t.Fatalf("rendered %q; want no line telling the reader to resume a run whose request was set aside", line)
				}
			}
			if setAside := entry.renderCarryOut(); !strings.Contains(setAside, "Your request to finish the merge of run run-1 no longer applies") || !strings.Contains(setAside, reason) {
				t.Fatalf("carry-out %q; want the set-aside line the next mover agrees with", setAside)
			}
		})
	}
}
