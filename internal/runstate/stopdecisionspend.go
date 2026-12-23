package runstate

// Where the development manager's decision on the stop of a run that has a run
// record is kept when it is recorded through the item's triage record, and what
// recording it does to that record (docs/designs/stopped-runs-decisions.md,
// sections 3 and 4).
//
// The decision itself goes onto the run's record, through RecordStopDecision.
// What it spends, and what replacing the decision standing about the stop does
// to the item's budget, stay on the item's triage record: a repair it replaces
// gives back the rounds it reserved, the harness's findings about the replaced
// decision are dropped, and a re-run the harness had not started gives back its
// allowance. The decision replaced is read through the one reading of decisions
// (StandingStopDecision), so one kept on the run's record is found as surely as
// one kept on the item's record before decisions moved.
//
// Both writes are made under the item's triage lock, the run's record first and
// the item's record after it, and a refusal by either leaves both as they were.
// The re-run carry-out takes the same lock while it confirms its decision still
// stands and claims the stop (orchestrator Rerunner.claimStanding), so a
// replacing decision and a re-run claim of the same stop never interleave:
// whichever comes second reads what the first wrote. A process that dies
// between the two writes leaves the decision on the run's record with nothing
// spent for it; recording it again spends it.

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// StopAnswer is what puts a decision onto the stopped run's own record rather
// than onto the item's triage record: the stop it answers as the entry showed
// it, who decides, and what the recording function asks beside them. It is
// supplied by the caller on TriageDecision.Answer, and only for a run that has
// a run record keeping a stop.
type StopAnswer struct {
	Binding StopBinding
	Decider StopDecider
	// ItemOpen is whether the item was open when the tracker was last read, as
	// StopDecisionRequest.ItemOpen.
	ItemOpen *bool
	// RevisitAfter is when a wait naming no work item lapses and the stop is put
	// to her again. The caller sets it, from the configured age; it is zero on
	// every other decision.
	RevisitAfter time.Time
}

// decisionPlace is the run record one decision is being recorded onto, as it
// was read under the item's triage lock, and the stop the decision answers.
type decisionPlace struct {
	runs   *Store
	run    State
	stop   RunStop
	answer StopAnswer
}

// placeOf is where a decision is kept: nil for the item's triage record, which
// keeps every decision with no Answer, and otherwise the run's own record, once
// the decision has passed the one check on decisions about a stop. It is asked
// under the item's triage lock.
func (s *TriageStore) placeOf(workItemID string, decision TriageDecision) (*decisionPlace, error) {
	if decision.Answer == nil {
		return nil, nil
	}
	if s.runs == nil {
		return nil, fmt.Errorf("the decision on run %s's stop belongs on the run's own record, and this triage record was opened without the run store, so nothing was recorded and nothing was spent", decision.RunID)
	}
	answer := *decision.Answer
	state, err := s.runs.CheckStopDecision(StopDecisionRequest{
		WorkItemID: workItemID,
		RunID:      decision.RunID,
		Decision:   decision.Decision,
		Binding:    &answer.Binding,
		Decider:    answer.Decider,
		ItemOpen:   answer.ItemOpen,
	})
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(state.RunID) == "" {
		return nil, fmt.Errorf("%w: run %s; nothing was recorded and nothing was spent", ErrNoRunRecord, decision.RunID)
	}
	stop, _ := state.stopOfBinding(answer.Binding)
	return &decisionPlace{runs: s.runs, run: state, stop: stop, answer: answer}, nil
}

// standingAbout is the decision standing about the run a decision is about,
// which recording it replaces: the item's record's own latest decision about
// the run where the decision is kept there, and the one reading of decisions
// for the stop it answers where it is kept on the run's record. toCarryOut is
// whether it is a repair or re-run the harness has still to carry out, where
// the one reading says; on the item's record the caller asks it as before.
func (s *TriageStore) standingAbout(place *decisionPlace, counters TriageCounters, decision TriageDecision, at time.Time) (standing TriageDecision, found, toCarryOut bool, err error) {
	if place == nil {
		standing, found = counters.DecisionOf(decision.RunID)
		return standing, found, false, nil
	}
	read, found, err := place.runs.StandingStopDecision(place.run, place.stop, at)
	if err != nil || !found {
		return TriageDecision{}, false, false, err
	}
	standing = read.TriageDecision()
	standing.RunID = place.run.RunID
	return standing, true, read.ToCarryOut, nil
}

// put records the decision where it belongs: on the item's record in place of
// what stood about the run (recordDecision), or on the run's record, with what
// replacing the standing decision does to the item's record done here. The
// run's record is written before the item's record is saved, so a refusal by
// the run's record leaves the item's record unsaved.
func (s *TriageStore) put(ctx context.Context, place *decisionPlace, counters *TriageCounters, standing TriageDecision, found bool, decision TriageDecision, standingCarriedOut bool) error {
	if place == nil {
		return counters.recordDecision(decision)
	}
	if decision.Decision == TriageDecisionStart {
		return fmt.Errorf("a %q decision is keyed by its item rather than by a stop", TriageDecisionStart)
	}
	if found {
		counters.replaceStanding(standing, &decision)
	}
	recorded, wrote, err := place.runs.RecordStopDecision(ctx, StopDecisionRecord{
		StopDecisionRequest: StopDecisionRequest{
			WorkItemID: counters.WorkItemID,
			RunID:      decision.RunID,
			Decision:   decision.Decision,
			Binding:    &place.answer.Binding,
			Decider:    place.answer.Decider,
			ItemOpen:   place.answer.ItemOpen,
		},
		Reason:             decision.Reason,
		Conversation:       decision.Conversation,
		Turn:               decision.Turn,
		At:                 decision.DecidedAt,
		Attempts:           decision.Rounds,
		WaitsOn:            decision.WaitsOn,
		RevisitAfter:       place.answer.RevisitAfter,
		EscalatedTo:        decision.EscalatedTo,
		OperatorReason:     decision.OperatorReason,
		Credential:         decision.Credential,
		Hand:               decision.Hand,
		Replaces:           decision.Replaces,
		StandingCarriedOut: standingCarriedOut,
	})
	if err != nil {
		return err
	}
	if !wrote {
		return fmt.Errorf("the %q standing on run %s's own record since %s stands against this %q, so nothing was recorded and nothing was spent",
			recorded.Decision, decision.RunID, recorded.DecidedAt.UTC().Format(time.RFC3339), decision.Decision)
	}
	kept := decision
	counters.StandingOnRun = &kept
	return nil
}

// replaceStanding is what a decision does to the item's record when it takes
// the place of the decision standing about the same run (recordDecision says
// why): the harness's findings about the replaced decision go, and a repair it
// replaces gives back the rounds it reserved, or, replaced by another repair,
// passes them on to it.
func (c *TriageCounters) replaceStanding(existing TriageDecision, decision *TriageDecision) {
	c.dropCarryOutsAbout(existing)
	if existing.Decision != TriageDecisionRepair {
		return
	}
	if decision.Decision == TriageDecisionRepair {
		decision.Rounds += existing.Rounds
		return
	}
	c.releaseReservedRounds(existing.Rounds)
}
