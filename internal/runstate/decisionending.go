package runstate

// Decisions the harness carries out that ended none of the three ways.
//
// Step 4 of docs/designs/stopped-runs-design.md (section 7, "Three results"):
// every decision the harness carries out ends carried out and checked, refused
// with a reason, or unknown with a wait on the run, and "a decision skipped
// without one of these is a defect the next health observation reports". The
// carry-out writes each ending down (internal/runrecover's carry.go on the
// run's record, internal/orchestrator's carryout.go on the item's triage
// record, unknownwait.go as a follow-up), so a decision with none of them on
// any record, well after it was made, is one nothing reached. This is the one
// reading of that; the health observation reports what it finds.

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// DecisionEndingGrace is how long a decision the harness carries out may stand
// with nothing on any record about it before it counts as skipped. The work
// session reads the docket every poll interval and either carries out each
// decision it can, records why it could not, or records that no slot reached it
// (orchestrator's RecordUnattempted) once it has stood a poll interval, so a
// quarter of an hour is several passes past the latest any of those is written.
const DecisionEndingGrace = 15 * time.Minute

// CarriedSince is the latest carry-out of action the harness recorded on the
// run at or after decidedAt, whatever it came to, and whether there is one. A
// carry-out recorded is the decision having been reached: carried out and
// checked where it is applied, refused where it is refused, and still being
// carried out, or settled from the run's records by the next carry-out, where
// it is carrying.
func (s State) CarriedSince(action RecoveryAction, decidedAt time.Time) (RecoveryRequest, bool) {
	for index := len(s.RecoveryRequests) - 1; index >= 0; index-- {
		request := s.RecoveryRequests[index]
		if request.Carried && request.Action == action && !request.RequestedAt.Before(decidedAt) {
			return request, true
		}
	}
	return RecoveryRequest{}, false
}

// CarriedAction is the recovery action a triage decision is carried out
// through, for the two the harness carries out and checks: a repair and a
// re-run.
func CarriedAction(decision string) (RecoveryAction, bool) {
	switch strings.TrimSpace(decision) {
	case TriageDecisionRepair:
		return RecoverRepair, true
	case TriageDecisionRerun:
		return RecoverRerun, true
	}
	return "", false
}

// UnendedDecision is one decision the harness carries out that ended none of
// the three ways.
type UnendedDecision struct {
	RunID         string
	WorkItemID    string
	WorkItemTitle string
	Decision      string
	DecidedBy     string
	DecidedAt     time.Time
	// StoppedAt is when the stop it answers was recorded.
	StoppedAt time.Time
}

// Says is the decision in a sentence, in plain words.
func (u UnendedDecision) Says(now time.Time) string {
	return fmt.Sprintf("the %s of run %s of %s, decided at %s, has not been carried out, refused or left waiting with a reason: no record says anything was done about it in the %s since",
		u.Decision, u.RunID, u.WorkItemID, u.DecidedAt.Local().Format("2006-01-02 15:04 MST"), triage.SpanInWords(now.Sub(u.DecidedAt)))
}

// UnendedDecisions is every repair or re-run the development manager decided
// about the latest stop of a run the docket lists from its record that has ended
// none of the three ways at least DecisionEndingGrace after it was decided. A
// run, an item's triage record, its re-run claims or the follow-ups that cannot
// be read are named in the error, beside what could be read; nothing that could
// not be read is reported as skipped.
func (s *Store) UnendedDecisions(now time.Time) ([]UnendedDecision, error) {
	runs, unreadable, err := s.runsForTheDocket()
	if err != nil {
		return nil, fmt.Errorf("read the runs the docket lists: %w", err)
	}
	var problems []string
	for _, left := range unreadable {
		problems = append(problems, fmt.Sprintf("run %s could not be read", left.RunID))
	}
	waits, waitsErr := s.unknownWaitsByRun()
	if waitsErr != nil {
		problems = append(problems, fmt.Sprintf("the follow-ups could not be read, so no decision is reported as skipped: %v", waitsErr))
		return nil, fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	counters := map[string]TriageCounters{}
	claims := map[string][]Rerun{}
	unread := map[string]bool{}
	var found []UnendedDecision
	for _, run := range runs {
		item := strings.TrimSpace(run.WorkItemID)
		if item == "" || unread[item] {
			continue
		}
		record, read := counters[item]
		if !read {
			record, err = s.Triage().Counters(item)
			if err != nil {
				unread[item] = true
				problems = append(problems, fmt.Sprintf("the triage record of %s could not be read: %v", item, err))
				continue
			}
			counters[item] = record
			claimed, err := s.Reruns().Claimed(item)
			if err != nil {
				unread[item] = true
				problems = append(problems, fmt.Sprintf("the re-run claims of %s could not be read: %v", item, err))
				continue
			}
			claims[item] = claimed
		}
		if unended, ok := unendedDecisionOf(run, record, claims[item], waits[run.RunID], now); ok {
			found = append(found, unended)
		}
	}
	sort.Slice(found, func(i, j int) bool {
		if !found[i].DecidedAt.Equal(found[j].DecidedAt) {
			return found[i].DecidedAt.Before(found[j].DecidedAt)
		}
		return found[i].RunID < found[j].RunID
	})
	if len(problems) > 0 {
		return found, fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return found, nil
}

// unendedDecisionOf is the decision standing about the run's latest stop where
// it is a repair or re-run the development manager decided, at least
// DecisionEndingGrace ago, that no record says anything about since: no
// carry-out on the run's record, no repair continued, no re-run claimed, no
// finding on the item's record, and no wait an unknown result left.
func unendedDecisionOf(run State, counters TriageCounters, claims []Rerun, unknownWait bool, now time.Time) (UnendedDecision, bool) {
	standing, decided := StandingAboutRunIn(run, counters, now)
	if !decided || !standing.Holds || standing.Decision.Harness || standing.RepairContinued {
		return UnendedDecision{}, false
	}
	decision := standing.Decision
	action, carried := CarriedAction(decision.Decision)
	if !carried || decision.DecidedAt.IsZero() || now.Sub(decision.DecidedAt) < DecisionEndingGrace {
		return UnendedDecision{}, false
	}
	if _, reached := run.CarriedSince(action, decision.DecidedAt); reached || unknownWait {
		return UnendedDecision{}, false
	}
	if finding, any := counters.CarryOutOf(run.RunID); any && finding.AboutDecision(strings.TrimSpace(decision.Decision), decision.DecidedAt) {
		return UnendedDecision{}, false
	}
	if action == RecoverRerun {
		for _, claim := range claims {
			if claim.PriorRunID == run.RunID && !claim.ClaimedAt.Before(decision.DecidedAt) {
				return UnendedDecision{}, false
			}
		}
	}
	unended := UnendedDecision{RunID: run.RunID, WorkItemID: run.WorkItemID, WorkItemTitle: run.WorkItemTitle,
		Decision: strings.TrimSpace(decision.Decision), DecidedBy: decision.DecidedBy, DecidedAt: decision.DecidedAt}
	if stop, stopped := run.LatestStop(); stopped {
		unended.StoppedAt = stop.StoppedAt
	}
	return unended, true
}

// unknownWaitsByRun is each run an open wait left by an unknown result names
// (internal/runrecover's unknownwait.go): such a decision has ended unknown.
func (s *Store) unknownWaitsByRun() (map[string]bool, error) {
	store, err := s.FollowUps()
	if err != nil {
		return nil, err
	}
	kept, err := store.List()
	if err != nil {
		return nil, err
	}
	waits := map[string]bool{}
	for _, wait := range kept {
		if wait.State == followup.StateOpen && wait.Check.Name == followup.CheckRunReloaded {
			waits[wait.Check.Arguments[followup.ArgRun]] = true
		}
	}
	return waits, nil
}
