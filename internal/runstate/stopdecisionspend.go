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
// Both writes are made under the item's triage lock, and a refusal by either
// leaves both as they were. The re-run carry-out takes the same lock while it
// confirms its decision still stands and claims the stop (orchestrator
// Rerunner.claimStanding), so a replacing decision and a re-run claim of the
// same stop never interleave: whichever comes second reads what the first
// wrote.
//
// A repair or a re-run takes from the budget first and is written to the run's
// record after, as section 4.2 of the decisions design says. The decision's
// identifier is made before either write, and the budget's record names it
// (TriageCounters.DecisionSpends), so a process that dies between the two
// leaves the budget spent for a decision the run's record does not yet keep.
// The same decision recorded again finds that spend, takes nothing more, and
// writes the decision under the identifier the budget names. Any other
// decision on the stop is refused or spent as it would have been. Every other
// decision kept on the run's record spends nothing: it is written to the run's
// record first and the item's record after, and a process that dies between
// the two leaves the decision recorded with what it releases still held.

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
//
// A run of the harness's own recorded under its own run identifier
// (State.NamesItselfAsItem) has no item's record to keep anything on, so a
// decision about it that names no stop is refused here, before anything is
// spent, and one that does is kept on the run's record alone
// (TriageStore.recordDecisionBeside).
func (s *TriageStore) placeOf(workItemID string, decision TriageDecision) (*decisionPlace, error) {
	if decision.Answer == nil {
		if err := s.refuseUnboundOwnItem(workItemID, decision); err != nil {
			return nil, err
		}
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

// refuseUnboundOwnItem refuses a decision naming no stop about a run recorded
// under its own run identifier, which would otherwise be kept, and spent, on
// an item's record named after the run. A run whose record cannot be read is
// left to the checks the decision already goes through.
func (s *TriageStore) refuseUnboundOwnItem(workItemID string, decision TriageDecision) error {
	run := strings.TrimSpace(decision.RunID)
	if s.runs == nil || run == "" || strings.TrimSpace(workItemID) != run {
		return nil
	}
	state, err := s.runs.Load(run)
	if err != nil || !state.NamesItselfAsItem() {
		return nil
	}
	return fmt.Errorf("run %s is the harness's own, recorded under its own run identifier rather than a work item, so a decision about it is kept on its own record and names the stop it answers; this one names none, so nothing was recorded and nothing was spent", run)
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
	return s.writeOnRun(ctx, place, counters, decision, place.recordOf(counters.WorkItemID, decision, standingCarriedOut))
}

// putSpent is put for a repair or a re-run, which has taken from the budget:
// it records on the item's record what the decision replaces and the spend,
// naming the decision's identifier, and returns the write of the decision to
// the run's record, which the caller makes once the item's record is durable
// (TriageStore.updateThen). A decision the run's record would not keep is
// refused here, before anything is saved. A decision kept on the item's
// record is recorded there and returns no write.
func (s *TriageStore) putSpent(ctx context.Context, place *decisionPlace, counters *TriageCounters, standing TriageDecision, found bool, decision TriageDecision, budget string, requested int) (func() error, error) {
	if place == nil {
		return nil, counters.recordDecision(decision)
	}
	if found {
		counters.replaceStanding(standing, &decision)
	}
	id, err := NewStopDecisionID()
	if err != nil {
		return nil, err
	}
	record := place.recordOf(counters.WorkItemID, decision, false)
	record.ID = id
	held, stands, err := place.run.wouldStand(record)
	if err != nil {
		return nil, err
	}
	if !stands {
		return nil, standsAgainst(held, decision)
	}
	counters.recordSpend(TriageDecisionSpend{
		DecisionID: id,
		RunID:      place.run.RunID,
		Stop:       place.answer.Binding,
		Budget:     budget,
		Requested:  requested,
		Decision:   decision,
	})
	return func() error { return s.writeOnRun(ctx, place, counters, decision, record) }, nil
}

// writeSpent is the write of a decision whose spend the item's record already
// names and the run's record does not yet keep: the same decision recorded
// again after a process died between the two writes. It takes nothing from the
// budget and writes the decision as it was spent for, under the identifier the
// budget names.
func (s *TriageStore) writeSpent(ctx context.Context, place *decisionPlace, counters *TriageCounters, spent TriageDecisionSpend) func() error {
	record := place.recordOf(counters.WorkItemID, spent.Decision, false)
	record.ID = spent.DecisionID
	return func() error { return s.writeOnRun(ctx, place, counters, spent.Decision, record) }
}

// recordOf is what recording the decision onto the run's record asks.
func (p *decisionPlace) recordOf(workItemID string, decision TriageDecision, standingCarriedOut bool) StopDecisionRecord {
	return StopDecisionRecord{
		StopDecisionRequest: StopDecisionRequest{
			WorkItemID: workItemID,
			RunID:      decision.RunID,
			Decision:   decision.Decision,
			Binding:    &p.answer.Binding,
			Decider:    p.answer.Decider,
			ItemOpen:   p.answer.ItemOpen,
		},
		Reason:             decision.Reason,
		Conversation:       decision.Conversation,
		Turn:               decision.Turn,
		At:                 decision.DecidedAt,
		Attempts:           decision.Rounds,
		WaitsOn:            decision.WaitsOn,
		RevisitAfter:       p.answer.RevisitAfter,
		EscalatedTo:        decision.EscalatedTo,
		OperatorReason:     decision.OperatorReason,
		Credential:         decision.Credential,
		Hand:               decision.Hand,
		Replaces:           decision.Replaces,
		StandingCarriedOut: standingCarriedOut,
	}
}

// writeOnRun records the decision onto the run's record and says on the item's
// record, for the caller, that it stands.
func (s *TriageStore) writeOnRun(ctx context.Context, place *decisionPlace, counters *TriageCounters, decision TriageDecision, record StopDecisionRecord) error {
	recorded, wrote, err := place.runs.RecordStopDecision(ctx, record)
	if err != nil {
		return err
	}
	if !wrote {
		return standsAgainst(recorded, decision)
	}
	kept := decision
	counters.StandingOnRun = &kept
	return nil
}

// standsAgainst refuses a decision the one standing for the stop on the run's
// record is not replaced by.
func standsAgainst(standing RecordedStopDecision, decision TriageDecision) error {
	return fmt.Errorf("the %q standing on run %s's own record since %s stands against this %q, so nothing was recorded and nothing was spent",
		standing.Decision, decision.RunID, standing.DecidedAt.UTC().Format(time.RFC3339), decision.Decision)
}

// TriageDecisionSpend is what one repair or re-run kept on a run's own record
// took from the item's budget, named by the decision's identifier, and the
// decision as it was spent for, so the same decision recorded again writes
// exactly that (section 4.2 of the decisions design).
type TriageDecisionSpend struct {
	// DecisionID is the identifier the decision carries on the run's record.
	DecisionID string `json:"decision_id"`
	// RunID and Stop are the stop the decision answers, as she saw it.
	RunID string      `json:"run_id"`
	Stop  StopBinding `json:"stop"`
	// Budget is TriageRepairGrantBudget or TriageRerunBudget.
	Budget string `json:"budget"`
	// Requested is the attempts a repair asked for, which Decision.Rounds may
	// differ from where it carries a replaced repair's rounds.
	Requested int `json:"requested,omitempty"`
	// Decision is the decision written to the run's record for the spend.
	Decision TriageDecision `json:"decision"`
}

// RecordKey is the decision the spend was taken for (recordjson.Keyed).
func (spend TriageDecisionSpend) RecordKey() string { return spend.DecisionID }

// sameDecision reports a decision asked for again that is this spend's: the
// same word, reason, work waited on and conversation, about the same stop as
// she saw it, asking the same attempts. Only the development manager records a
// decision on a stop, so who decided is the same.
func (spend TriageDecisionSpend) sameDecision(decision TriageDecision, binding StopBinding, budget string, requested int) bool {
	return spend.Budget == budget &&
		spend.RunID == strings.TrimSpace(decision.RunID) &&
		spend.Stop.Attempt == binding.Attempt &&
		spend.Stop.StoppedAt.Equal(binding.StoppedAt) &&
		spend.Stop.Status == binding.Status &&
		BoundStep(spend.Stop.Step) == BoundStep(binding.Step) &&
		spend.Requested == requested &&
		spend.Decision.Decision == strings.TrimSpace(decision.Decision) &&
		spend.Decision.Reason == strings.TrimSpace(decision.Reason) &&
		strings.TrimSpace(spend.Decision.WaitsOn) == strings.TrimSpace(decision.WaitsOn) &&
		spend.Decision.Conversation == strings.TrimSpace(decision.Conversation)
}

// unrecordedSpend is the spend the item's record names for this same decision
// about this stop where the run's record does not keep the decision it names:
// what a process that died between the two writes leaves.
func (p *decisionPlace) unrecordedSpend(counters TriageCounters, decision TriageDecision, budget string, requested int) (TriageDecisionSpend, bool) {
	spend, found := counters.DecisionSpendOf(p.run.RunID)
	if !found || !spend.sameDecision(decision, p.answer.Binding, budget, requested) {
		return TriageDecisionSpend{}, false
	}
	for _, kept := range p.run.StopDecisions {
		if kept.ID == spend.DecisionID {
			return TriageDecisionSpend{}, false
		}
	}
	return spend, true
}

// DecisionSpendOf is the latest spend the item's record names for a decision
// about the run.
func (c TriageCounters) DecisionSpendOf(runID string) (TriageDecisionSpend, bool) {
	runID = strings.TrimSpace(runID)
	for index := len(c.DecisionSpends) - 1; index >= 0; index-- {
		if c.DecisionSpends[index].RunID == runID {
			return c.DecisionSpends[index], true
		}
	}
	return TriageDecisionSpend{}, false
}

// recordSpend names a spend on the item's record in place of the run's earlier
// one, keeping at most MaxTriageDecisions, the oldest going first. Only the
// latest spend about a run can be waiting for its decision to be written,
// because every decision about the run is recorded under the item's lock.
func (c *TriageCounters) recordSpend(spend TriageDecisionSpend) {
	kept := make([]TriageDecisionSpend, 0, len(c.DecisionSpends)+1)
	for _, earlier := range c.DecisionSpends {
		if earlier.RunID != spend.RunID {
			kept = append(kept, earlier)
		}
	}
	kept = append(kept, spend)
	if len(kept) > MaxTriageDecisions {
		kept = kept[len(kept)-MaxTriageDecisions:]
	}
	c.DecisionSpends = kept
}

// validateDecisionSpends refuses spends the only thing that writes them could
// not have written.
func validateDecisionSpends(spends []TriageDecisionSpend) []error {
	var problems []error
	if len(spends) > MaxTriageDecisions {
		problems = append(problems, fmt.Errorf("%d decision spends are recorded, limit is %d", len(spends), MaxTriageDecisions))
	}
	runs := make(map[string]bool, len(spends))
	for index, spend := range spends {
		if !stopDecisionIDPattern.MatchString(spend.DecisionID) {
			problems = append(problems, fmt.Errorf("decision spend %d: %q is not a decision identifier", index, spend.DecisionID))
		}
		if !ValidRunID(spend.RunID) {
			problems = append(problems, fmt.Errorf("decision spend %d: %q is not a run identifier", index, spend.RunID))
		} else if runs[spend.RunID] {
			problems = append(problems, fmt.Errorf("decision spend %d: run %s already has a spend recorded", index, spend.RunID))
		}
		runs[spend.RunID] = true
		switch {
		case spend.Budget == TriageRepairGrantBudget && spend.Decision.Decision == TriageDecisionRepair:
		case spend.Budget == TriageRerunBudget && spend.Decision.Decision == TriageDecisionRerun:
		default:
			problems = append(problems, fmt.Errorf("decision spend %d: a %q decision does not spend the %q budget", index, spend.Decision.Decision, spend.Budget))
		}
		if spend.Decision.RunID != spend.RunID {
			problems = append(problems, fmt.Errorf("decision spend %d: its decision is about run %q, not %q", index, spend.Decision.RunID, spend.RunID))
		}
	}
	return problems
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
