package chat

// What the development manager decides about a clean-up handed to her.
//
// The maintenance pass hands her a clean-up of a finished run that has failed
// the same way on three passes in a row, in a report naming the run, and then
// tries it once a day (docs/designs/clearing-leftovers-of-finished-work.md,
// section 2). Two decisions answer it, each a triage action naming that run
// and no item, with a reason. "retry-cleanup" has the next pass try it whatever
// the day's wait; "stop-cleanup" has the harness never try it again, and takes
// the run off the leftovers of finished work. Both are recorded with the
// failing count under the product's state (runstate, maintenancetasks.go), on
// every clean-up of the run that was handed to her.

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	decisionRetryCleanup = runstate.MaintenanceDecisionRetry
	decisionStopCleanup  = runstate.MaintenanceDecisionStop
)

// HandedOnCleanups is where the development manager's decision about a
// clean-up handed to her is recorded. It is satisfied by
// *runstate.MaintenanceTaskStore, and refuses a run with no clean-up handed on.
type HandedOnCleanups interface {
	Decide(runID string, decision runstate.MaintenanceTaskDecision) ([]runstate.MaintenanceTask, error)
}

// decidesCleanup reports a triage action deciding a clean-up handed on.
func (a TrackerAction) decidesCleanup() bool {
	if a.Action != actionTriage {
		return false
	}
	decision := strings.TrimSpace(a.Decision)
	return decision == decisionRetryCleanup || decision == decisionStopCleanup
}

// carryOutCleanupDecision records a retry or a stop on every clean-up of the run
// that was handed to the development manager.
func (s *Session) carryOutCleanupDecision(outcome *TrackerOutcome, decision, runID string) {
	if s.options.Cleanups == nil {
		outcome.fail(errors.New("nothing that records a decision about a clean-up handed on is wired to this conversation, so nothing was recorded"))
		return
	}
	decided, err := s.options.Cleanups.Decide(runID, runstate.MaintenanceTaskDecision{
		Decision: decision,
		Reason:   strings.TrimSpace(outcome.Action.Reason),
		// Who decided it and where are the conversation's own facts, as on every
		// other decision, rather than anything the reply asserted.
		DecidedBy: fmt.Sprintf("the %s in conversation %s at turn %d", RoleTitle(s.state.Role), s.state.ConversationID, s.state.Turns),
		At:        time.Now(),
	})
	if err != nil {
		outcome.fail(err)
		return
	}
	purposes := make([]string, 0, len(decided))
	var left []string
	for _, task := range decided {
		purposes = append(purposes, runstate.MaintenanceTaskPurpose(task.Step))
		if task.Decision != nil && task.Decision.LeftInPlace != "" {
			left = append(left, task.Decision.LeftInPlace)
		}
	}
	said := "the next maintenance pass tries it again"
	if decision == decisionStopCleanup {
		said = "the harness never tries it again, and the run is no longer listed among the leftovers of finished work"
		if len(left) > 0 {
			said += "; left in place: " + strings.Join(left, "; and ")
		}
	}
	outcome.applied("recorded %q on run %s's clean-up to %s: %s", decision, runID, strings.Join(purposes, ", and to "), said)
}
