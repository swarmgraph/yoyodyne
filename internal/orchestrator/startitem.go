package orchestrator

// Starting an item directly: the development manager's decision to start one
// ready item that has never had a run, carried out by the harness when the
// scheduler's pull of ready work fails (docs/designs/starting-an-item-directly.md).
//
// The item is read on its own, with the tracker's single-item read and the run
// store's runs of that one item, never through the listing of ready work. That
// is what lets this work while the listing fails. The same refusals are asked
// where she records the decision and again here, where it is carried out,
// because the item can change in between (StartCheck).
//
// The decision is the record that a start is owed: it stands on the item's
// triage record until it is settled (runstate.StartDecision). It is claimed
// just before the run starts, so one decision never starts two runs, and given
// back where the pipeline refused or paused the run before it reserved a slot.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// StartItems is the tracker's single-item read, which is all a start decision
// asks of the tracker.
type StartItems interface {
	Show(ctx context.Context, id string) (beads.WorkItem, error)
}

// StartRuns is the run store as a start decision reads it: the runs in flight,
// and the runs of one item. It is satisfied by *runstate.Store.
type StartRuns interface {
	Incomplete() ([]runstate.State, error)
	Runs(workItemID string) ([]runstate.State, error)
}

// StartCheck asks whether one item may be started directly, and says why not in
// plain words. Recording the decision and carrying it out ask it alike.
type StartCheck struct {
	Items StartItems
	Runs  StartRuns
	// Docket and Decisions are what say a stop of the item waits for her
	// decision, or that a decision about one of its stopped runs holds it. Either
	// may be nil, and then that half is not asked.
	Docket    CarryOutDocket
	Decisions interface {
		Counters(workItemID string) (runstate.TriageCounters, error)
	}
}

// StartRefusal is why an item may not be started directly now.
type StartRefusal struct {
	// Says is the reason, in plain words.
	Says string
	// Lasting is a refusal that will not pass by itself: the item does not
	// exist, is closed, parked, carried in a role's conversation, or labelled
	// needs-design. A standing decision refused this way is settled.
	Lasting bool
	// StartedBy is the run another route started the item with since the
	// decision was recorded. A standing decision it answers is settled.
	StartedBy string
}

func (r StartRefusal) Error() string { return r.Says }

// Refuse is why the item may not be started directly, or nil where it may.
// since is when the decision was recorded, and zero while it is being recorded:
// a run of the item started at or after it is another route having started the
// item first. An error is a reading that could not be made, which refuses
// nothing and decides nothing.
func (c StartCheck) Refuse(ctx context.Context, workItemID string, since time.Time) (*StartRefusal, error) {
	id := strings.TrimSpace(workItemID)
	item, err := c.Items.Show(ctx, id)
	if errors.Is(err, beads.ErrNoSuchWorkItem) {
		return &StartRefusal{Lasting: true, Says: fmt.Sprintf("%s does not exist in the tracker", id)}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read work item %s: %w", id, err)
	}
	switch {
	case item.Status == closedStatus:
		return &StartRefusal{Lasting: true, Says: fmt.Sprintf("%s is closed, so there is nothing to start", id)}, nil
	case !item.Executor.DeveloperRun():
		return &StartRefusal{Lasting: true, Says: fmt.Sprintf("%s is carried in a role's conversation (%s) rather than by a developer run, so no run is started for it", id, item.Executor)}, nil
	case item.Parking.Parked():
		return &StartRefusal{Lasting: true, Says: fmt.Sprintf("%s is parked, so nothing starts it until it is unparked: %s", id, item.Parking.Reason())}, nil
	case domain.NeedsDesign(item.Labels):
		return &StartRefusal{Lasting: true, Says: fmt.Sprintf("%s carries the %s label, which holds it from every start until its design lands", id, domain.NeedsDesignLabel)}, nil
	}
	runs, err := c.Runs.Runs(id)
	if err != nil {
		return nil, fmt.Errorf("read the runs of %s: %w", id, err)
	}
	for _, run := range runs {
		if !since.IsZero() && !run.StartedAt.Before(since) {
			return &StartRefusal{StartedBy: run.RunID, Says: fmt.Sprintf("run %s started %s after the decision was recorded, so the item has been started already", run.RunID, id)}, nil
		}
	}
	for _, run := range runs {
		if !run.Status.Terminal() {
			return &StartRefusal{Says: fmt.Sprintf("run %s of %s is in flight, and an item is never given two runs at once", run.RunID, id)}, nil
		}
	}
	if refusal, err := c.heldByAStop(id, runs); refusal != nil || err != nil {
		return refusal, err
	}
	if waiting := item.WaitingOn(nil); len(waiting) > 0 {
		return &StartRefusal{Says: fmt.Sprintf("%s waits on unfinished work it is linked to: %s", id, strings.Join(waiting, ", "))}, nil
	}
	return nil, nil
}

// heldByAStop is a stop of the item still waiting for the development
// manager's decision, a decision about one of its stopped runs that holds it,
// or a decided re-run or repair of one still to be carried out.
//
// The decisions are read through the one reading of decisions
// (runstate.StandingAboutItemIn). A run whose own record keeps decisions is
// read with that record; every other run is asked about with no record of its
// own, so a decision held only on the item's triage record is weighed exactly
// as that record alone weighs it.
func (c StartCheck) heldByAStop(id string, runs []runstate.State) (*StartRefusal, error) {
	if c.Docket != nil {
		entries, err := c.Docket.List()
		if err != nil {
			return nil, fmt.Errorf("read the development manager's list of stopped work: %w", err)
		}
		now := time.Now()
		for _, entry := range entries {
			// An attempt that never became a run names no run to decide: the
			// harness settles it once the item is started again.
			if entry.WorkItemID != id || strings.TrimSpace(entry.RunID) == "" || entry.Class == triage.ClassUnstartedAttempt {
				continue
			}
			if entry.Closed == nil {
				return &StartRefusal{Says: fmt.Sprintf("the stop of run %s of %s is on the development manager's list still waiting for her decision; decide that stop instead, with a rerun", entry.RunID, id)}, nil
			}
			if decision := strings.TrimSpace(entry.Closed.Decision); (decision == runstate.TriageDecisionWait || decision == runstate.TriageDecisionEscalate) && entry.Closed.Holds(now) {
				return &StartRefusal{Says: fmt.Sprintf("%s is held after the stop of run %s, by the %q decided about it", id, entry.RunID, decision)}, nil
			}
		}
	}
	if c.Decisions != nil {
		counters, err := c.Decisions.Counters(id)
		if err != nil {
			return nil, fmt.Errorf("read what triage has recorded about %s: %w", id, err)
		}
		var deciding []runstate.State
		for _, run := range runs {
			if len(run.StopDecisions) > 0 {
				deciding = append(deciding, run)
			}
		}
		for _, standing := range runstate.StandingAboutItemIn(id, deciding, counters, time.Now()) {
			decision := standing.TriageDecision()
			if (decision.Decision == runstate.TriageDecisionRerun || decision.Decision == runstate.TriageDecisionRepair) && triage.AwaitingCarryOut(standing.Rule) {
				return &StartRefusal{Says: fmt.Sprintf("%s is held after the stop of run %s: the %q decided about it has still to be carried out, and that is what starts it", id, decision.RunID, decision.Decision)}, nil
			}
		}
	}
	return nil, nil
}

// StartRecords is the item's triage record as a start decision is carried out
// against it. It is satisfied by *runstate.TriageStore.
type StartRecords interface {
	Counters(workItemID string) (runstate.TriageCounters, error)
	StandingStarts() ([]runstate.StandingStart, error)
	ClaimStart(ctx context.Context, workItemID string, decidedAt, at time.Time) (runstate.StartDecision, error)
	ReleaseStart(ctx context.Context, workItemID string, decidedAt, at time.Time) error
	SettleStart(ctx context.Context, workItemID string, decidedAt time.Time, settlement runstate.StartSettlement) (runstate.StartDecision, error)
	RecordStartRun(ctx context.Context, workItemID string, decidedAt time.Time, runID string, at time.Time) error
}

// ItemStarter carries out the development manager's start decisions.
type ItemStarter struct {
	Check    StartCheck
	Records  StartRecords
	Intake   IntakeHolds
	MayStart StartDecision
	// Capacity is execution.max_concurrent_developers, the same number the
	// reservation enforces.
	Capacity int
	// Notes writes onto the item what became of the decision.
	Notes interface {
		RecordOutcome(ctx context.Context, id, notes string) (beads.WorkItem, error)
	}
	// Run starts the item's run through the pipeline with the selection given.
	Run   Starter
	Clock execution.Clock
}

// StartRequest is one start decision to carry out, named by its item. The
// reasoning is read from the decision she recorded and cannot be given.
type StartRequest struct {
	WorkItemID string
	AheadOf    string
}

// StartResult is what one attempt came to: a run started, the decision settled
// without one, or a wait that leaves it standing.
type StartResult struct {
	WorkItemID string `json:"work_item_id"`
	Key        string `json:"key"`
	Reason     string `json:"reason,omitempty"`
	Started    bool   `json:"started"`
	// Settled is why the decision was settled without starting a run.
	Settled string `json:"settled,omitempty"`
	// Gate, Waits and Says are a wait that leaves the decision standing, in the
	// triage record's own vocabulary, and Clears what ends it.
	Gate          string  `json:"gate,omitempty"`
	Waits         bool    `json:"waits,omitempty"`
	Says          string  `json:"says,omitempty"`
	Clears        string  `json:"clears,omitempty"`
	RecordProblem string  `json:"record_problem,omitempty"`
	Outcome       Outcome `json:"-"`
}

// Standing is every standing start decision, oldest first.
func (s ItemStarter) Standing() ([]runstate.StandingStart, error) {
	return s.Records.StandingStarts()
}

// Start carries out the standing start decision on one item.
func (s ItemStarter) Start(ctx context.Context, request StartRequest) (StartResult, error) {
	id := strings.TrimSpace(request.WorkItemID)
	result := StartResult{WorkItemID: id, Key: runstate.StartDecisionKey(id)}
	if s.Run == nil || s.Records == nil {
		return result, errors.New("nothing is wired to start an item directly")
	}
	counters, err := s.Records.Counters(id)
	if err != nil {
		return s.wait(result, runstate.TriageGateHarness, fmt.Sprintf("the item's triage record could not be read: %v", err), "the record becoming readable again"), nil
	}
	if counters.Start == nil || !counters.Start.Standing() {
		result.Settled = "no start decision stands on the item"
		return result, nil
	}
	decision := *counters.Start
	refusal, err := s.Check.Refuse(ctx, id, decision.DecidedAt)
	if err != nil {
		return s.wait(result, runstate.TriageGateHarness, err.Error(), "the reading succeeding at a later pass; the decision stands"), nil
	}
	if refusal != nil {
		if refusal.StartedBy == "" && !refusal.Lasting {
			return s.wait(result, runstate.TriageGateWorkItem, refusal.Says, "what holds the item clearing; the decision stands and the next pass tries it again"), nil
		}
		how := runstate.StartSettledRefused
		if refusal.StartedBy != "" {
			how = runstate.StartSettledStartedElsewhere
		}
		s.settle(ctx, &result, decision, runstate.StartSettlement{How: how, RunID: refusal.StartedBy, Reason: refusal.Says, SettledAt: s.now()})
		return result, nil
	}
	if s.Intake != nil {
		hold, held, err := s.Intake.Held()
		if err != nil {
			return s.wait(result, runstate.TriageGateHarness, fmt.Sprintf("whether intake is held could not be read: %v", err), "the hold becoming readable again"), nil
		}
		if held {
			return s.wait(result, runstate.TriageGateIntakeHold, fmt.Sprintf("the operator has held what the harness chooses, since %s", hold.HeldAt.UTC().Format(time.RFC3339)),
				"`yoyo release` lifting the hold; nothing was claimed, so the decision stands"), nil
		}
	}
	if refused := s.MayStart.refuseRun(maystart.DecidedStart, id); refused != nil {
		return s.wait(result, runstate.TriageGateNamedEpics, refused.Error(), refused.Clears()+namedEpicsKeepDecision), nil
	}
	if full, free, err := s.slotIsFree(); err != nil {
		return s.wait(result, runstate.TriageGateHarness, err.Error(), "the runs in flight becoming readable again"), nil
	} else if !free {
		return s.wait(result, runstate.TriageGateCapacity, capacityWaitSays(full), "a developer slot freeing, which needs nobody; nothing was claimed, so the decision stands"), nil
	}
	if _, err := s.Records.ClaimStart(ctx, id, decision.DecidedAt, s.now()); err != nil {
		if errors.Is(err, runstate.ErrStartNotStanding) {
			result.Settled = "another pass carried the decision out first"
			return result, nil
		}
		return result, fmt.Errorf("claim the start decision on %s: %w", id, err)
	}
	result.Reason = withAheadOf(startReason(id, decision), request.AheadOf)
	selection := runstate.Selection{
		By:            runstate.SelectedByDevelopmentManager,
		Reason:        result.Reason,
		At:            s.now(),
		StartDecision: result.Key,
	}
	begun := withCarryOutBegun(ctx, func() {
		carryOutBegun(ctx)
		s.noteRunStarted(ctx, &result, decision)
	})
	outcome, runErr := s.Run(begun, id, selection)
	// Nothing was reserved where the pipeline refused or paused the run before
	// its reservation, so the claim goes back and the decision stands.
	if _, refused := capacityRefused(outcome, runErr); refused || pausedBeforeStarting(outcome) || refusedBeforeStarting(outcome, runErr) {
		if err := s.Records.ReleaseStart(ctx, id, decision.DecidedAt, s.now()); err != nil {
			result.RecordProblem = fmt.Sprintf("the start claimed for a run that never began could not be given back, so the decision reads as carried out: %v", err)
		}
		says := "the run was refused before it reserved a developer slot"
		if runErr != nil {
			says += ": " + refusalText(runErr)
		} else if outcome.Paused {
			says = "the run met " + pauseMet(outcome) + " where it would have started"
		}
		return s.wait(result, runstate.TriageGateWorkItem, says, "the next pass trying again; nothing was reserved, so the decision stands"), nil
	}
	result.Started = true
	result.Outcome = outcome
	return result, runErr
}

// startReason is what the run records as why it exists: the development
// manager's decision, cited to the record she wrote it on.
func startReason(id string, decision runstate.StartDecision) string {
	return fmt.Sprintf("Started directly on the development manager's start decision on %s, %s: %s",
		id, decision.Cite(), strings.TrimSpace(decision.Reason))
}

// noteRunStarted names, on the decision and on the item, the run the decision
// started, once that run has reserved its slot and so is on record.
func (s ItemStarter) noteRunStarted(ctx context.Context, result *StartResult, decision runstate.StartDecision) {
	runs, err := s.Check.Runs.Runs(result.WorkItemID)
	if err != nil {
		result.RecordProblem = fmt.Sprintf("the run the start decision began could not be found to name it: %v", err)
		return
	}
	for _, run := range runs {
		if run.Selection == nil || run.Selection.StartDecision != result.Key || run.StartedAt.Before(decision.DecidedAt) {
			continue
		}
		if err := s.Records.RecordStartRun(ctx, result.WorkItemID, decision.DecidedAt, run.RunID, s.now()); err != nil {
			result.RecordProblem = fmt.Sprintf("run %s could not be named on the start decision: %v", run.RunID, err)
		}
		s.note(ctx, result, fmt.Sprintf("Run %s started on the development manager's decision to start this item directly (%s, %s).",
			run.RunID, result.Key, decision.Cite()))
		return
	}
}

func (s ItemStarter) settle(ctx context.Context, result *StartResult, decision runstate.StartDecision, settlement runstate.StartSettlement) {
	result.Settled = settlement.Reason
	if _, err := s.Records.SettleStart(ctx, result.WorkItemID, decision.DecidedAt, settlement); err != nil {
		if !errors.Is(err, runstate.ErrStartNotStanding) {
			result.RecordProblem = fmt.Sprintf("the start decision could not be settled: %v", err)
		}
		return
	}
	s.note(ctx, result, fmt.Sprintf("The development manager's decision to start this item directly (%s, %s) was settled without the harness starting a run: %s.",
		result.Key, decision.Cite(), settlement.Reason))
}

func (s ItemStarter) note(ctx context.Context, result *StartResult, note string) {
	if s.Notes == nil {
		return
	}
	if _, err := s.Notes.RecordOutcome(ctx, result.WorkItemID, note); err != nil && result.RecordProblem == "" {
		result.RecordProblem = fmt.Sprintf("the note could not be written onto %s: %v", result.WorkItemID, err)
	}
}

func (s ItemStarter) wait(result StartResult, gate, says, clears string) StartResult {
	result.Gate, result.Waits, result.Says, result.Clears = gate, true, says, clears
	return result
}

// slotIsFree counts the runs in flight against the configured limit, the way
// the reservation counts them.
func (s ItemStarter) slotIsFree() (runstate.CapacityError, bool, error) {
	incomplete, err := s.Check.Runs.Incomplete()
	if err != nil {
		return runstate.CapacityError{}, false, fmt.Errorf("read what is already in flight: %w", err)
	}
	if holding := holdingDeveloperSlots(s.Check.Runs, incomplete, s.now()); holding >= s.Capacity {
		return runstate.CapacityError{Limit: s.Capacity, Active: holding}, false, nil
	}
	return runstate.CapacityError{}, true, nil
}

func (s ItemStarter) now() time.Time {
	if s.Clock != nil {
		return s.Clock.Now()
	}
	return time.Now()
}
