package chat

// What the development manager decides about a stopped run of the harness's
// own that is recorded under its own run identifier in place of a work item,
// such as the weekly header landing (runstate.State.NamesItselfAsItem).
//
// The list shows such a run with the run's identifier where an item's belongs,
// and no item the tracker holds can carry a run identifier, so nothing about a
// decision on it is read from or written to the tracker: the decision is kept
// on the run's own record, which is where the run's entries on the list read
// it, and her reply says that no item was noted or blocked. Which decisions
// answer such a stop is the one check on a decision about a stop
// (runstate.DecisionsAccepted): a wait or an escalation. A document
// publication is recorded the same way and answered on its own path first
// (documentdecision.go).

import (
	"fmt"
	"strings"
)

// decidesOwnItemRun reports a triage decision that names a run as its own
// item. Whether the run's record really names itself is asked where the record
// is read (refuseTransposedStoppage), which refuses a run that is recorded
// under another item or not recorded at all.
func (a TrackerAction) decidesOwnItemRun() bool {
	if a.Action != actionTriage || a.decidesDocument() || a.decidesCleanup() {
		return false
	}
	run := strings.TrimSpace(a.Run)
	return run != "" && strings.TrimSpace(a.ID) == run
}

// recordedOnOwnItemRun says what a decision about a run recorded under itself
// did once it is recorded.
func recordedOnOwnItemRun(outcome *TrackerOutcome, decision, runID, waitsOn, spent, settled string) {
	done := fmt.Sprintf("triaged run %s as %q%s", runID, decision, waitsOnClause(waitsOn))
	if decision == decisionEscalate {
		done = fmt.Sprintf("escalated the stop of run %s to %s", runID, outcome.Action.escalationTarget())
	}
	outcome.applied("%s; run %s is the harness's own, recorded under its own run identifier rather than a work item, so no item was noted or blocked%s%s",
		done, runID, spent, settled)
}

// runNotRecordedError refuses a decision naming a run the harness has no record
// of. It is a refusal rather than a failure: nothing was attempted, and the
// remedy is to name the run the entry names.
type runNotRecordedError struct {
	runID string
}

func (e runNotRecordedError) Error() string {
	return fmt.Sprintf("no run %s is recorded, so the decision names a run that does not exist; nothing was recorded and nothing was spent. Name the run the entry you are deciding names", e.runID)
}
