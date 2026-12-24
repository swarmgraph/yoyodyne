package runstate

// The same act on the same failure: a continue, repair or rerun is refused
// where that act has already been carried out twice on the same failure of the
// same item (docs/designs/stopped-runs-design.md, section 6, "The same act on
// the same failure"). Two stops are the same failure exactly when SameFailure
// says so.
//
// What counts as carried out is read from the records each act already leaves,
// and from nothing written for this:
//
//   - a rerun is a claim on the stopped run (Rerun) that has not been given
//     back, since a claim given back bought nothing;
//   - a repair is a decided repair continuation on the run
//     (RepairContinuation, not ByHarness), and a continue by the harness is one
//     the harness made itself (ByHarness); one still waiting for the pipeline
//     to accept it (DispatchPending) has not been carried out yet;
//   - a continue through run.recover is a request on the run whose outcome is
//     applied, the harness's own where the request says so (Harness). One left
//     pending, which is the recovery tool's unknown, does not count, and a
//     refused one is never recorded.
//
// None of these says which stop it answered, so each is taken to answer the
// run's latest stop recorded at or before the act. A decision refused before it
// was carried out leaves none of these records, so it never counts.

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// MaxSameActOnFailure is how many times one act may be carried out on the
// same failure of one item. A third is refused.
const MaxSameActOnFailure = 2

// ActOnStop is one continue, repair or rerun carried out on one stop.
type ActOnStop struct {
	Action RecoveryAction
	// RunID and StoppedAt name the stop the act answered.
	RunID     string
	StoppedAt time.Time
	// Stop is that stop as the run's record keeps it.
	Stop RunStop
	// ActedAt is when the act was carried out, and ByHarness says the harness
	// took it on its own rather than on the development manager's decision.
	ActedAt   time.Time
	ByHarness bool
}

// Says is the act and its stop in the words a refusal names them in, the
// stop time in local time with its zone.
func (a ActOnStop) Says() string {
	by := "on the development manager's decision"
	if a.ByHarness {
		by = "by the harness on its own"
	}
	return fmt.Sprintf("the stop of run %s at %s, %s at %s", a.RunID,
		a.StoppedAt.Local().Format("Jan 2, 2006 15:04 MST"), by, a.ActedAt.Local().Format("Jan 2, 2006 15:04 MST"))
}

// SameActTwiceError refuses a continue, repair or rerun already carried out
// MaxSameActOnFailure times on the same failure of the item, naming the stops
// it was carried out on.
type SameActTwiceError struct {
	WorkItemID string
	Action     RecoveryAction
	Earlier    []ActOnStop
}

func (e SameActTwiceError) Error() string {
	named := make([]string, 0, len(e.Earlier))
	for _, act := range e.Earlier {
		named = append(named, act.Says())
	}
	return fmt.Sprintf("a %s has been carried out twice already on this failure of %s, which failed the same way each time (the same stop reason, step, failing check, tests or provider error, and item): on %s; another kind of decision is needed",
		e.Action, e.WorkItemID, strings.Join(named, ", and on "))
}

// sameActBounded reports an act the rule bounds.
func sameActBounded(action RecoveryAction) bool {
	return action == RecoverContinue || action == RecoverRepair || action == RecoverRerun
}

// stopAnsweredAt is the run's latest stop recorded at or before an act.
func stopAnsweredAt(run State, at time.Time) (RunStop, bool) {
	for index := len(run.Stops) - 1; index >= 0; index-- {
		if !run.Stops[index].StoppedAt.After(at) {
			return run.Stops[index], true
		}
	}
	return RunStop{}, false
}

// ActsOnStops is every continue, repair and rerun carried out on a stop of
// these runs, oldest act first, read from the runs' own records and the item's
// rerun claims.
func ActsOnStops(runs []State, claims []Rerun) []ActOnStop {
	byID := make(map[string]State, len(runs))
	for _, run := range runs {
		byID[run.RunID] = run
	}
	var acts []ActOnStop
	add := func(run State, action RecoveryAction, at time.Time, byHarness bool) {
		if stop, found := stopAnsweredAt(run, at); found {
			acts = append(acts, ActOnStop{Action: action, RunID: run.RunID, StoppedAt: stop.StoppedAt, Stop: stop, ActedAt: at, ByHarness: byHarness})
		}
	}
	for _, run := range runs {
		for _, continuation := range run.RepairContinuations {
			if continuation.DispatchPending || continuation.RecoveryRequest != "" {
				continue
			}
			if continuation.ByHarness {
				add(run, RecoverContinue, continuation.ContinuedAt, true)
			} else {
				add(run, RecoverRepair, continuation.ContinuedAt, false)
			}
		}
		for _, request := range run.RecoveryRequests {
			if request.Action == RecoverContinue && request.Outcome == RecoveryApplied {
				add(run, RecoverContinue, request.RequestedAt, request.Harness != nil)
			}
		}
	}
	for _, claim := range claims {
		if claim.GivenBack != nil {
			continue
		}
		if run, found := byID[claim.PriorRunID]; found {
			add(run, RecoverRerun, claim.ClaimedAt, false)
		}
	}
	slices.SortStableFunc(acts, func(a, b ActOnStop) int { return a.ActedAt.Compare(b.ActedAt) })
	return acts
}

// SameActRefusal refuses the act on this stop where it has already been
// carried out MaxSameActOnFailure times on stops that are the same failure,
// across every run of the item. A stop that records no failure is the same
// failure as no other, so nothing is refused on it.
func SameActRefusal(workItemID string, runs []State, claims []Rerun, action RecoveryAction, stop RunStop) error {
	if !sameActBounded(action) || stop.WhatFailed == nil {
		return nil
	}
	var earlier []ActOnStop
	for _, act := range ActsOnStops(runs, claims) {
		if act.Action == action && SameFailure(act.Stop, stop) {
			earlier = append(earlier, act)
		}
	}
	if len(earlier) < MaxSameActOnFailure {
		return nil
	}
	return SameActTwiceError{WorkItemID: workItemID, Action: action, Earlier: earlier[len(earlier)-MaxSameActOnFailure:]}
}

// SameActRefusal is SameActRefusal for the act on this run's latest stop, with
// the item's runs and rerun claims read from the store. A run with no stop, or
// whose item's runs cannot be read, is refused nothing here: the other checks
// on the decision still apply, and a claim list that cannot be read is read as
// no claim, as rerunOfStopIn reads it.
func (s *Store) SameActRefusal(state State, action RecoveryAction) error {
	return s.sameActRefusalWith(state, action, itemRecords{})
}

// sameActRefusalWith is SameActRefusal with the item's runs and re-run claims
// read through records.
func (s *Store) sameActRefusalWith(state State, action RecoveryAction, records itemRecords) error {
	records = records.from(s)
	stop, stopped := state.LatestStop()
	item := strings.TrimSpace(state.WorkItemID)
	if !stopped || stop.WhatFailed == nil || item == "" || !sameActBounded(action) {
		return nil
	}
	runs, err := records.runs(item)
	if err != nil {
		return nil
	}
	claims, err := records.claims(item)
	if err != nil {
		claims = nil
	}
	return SameActRefusal(item, runs, claims, action, stop)
}
