package runstate

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// A re-run replaced before the harness started it gives its re-run allowance
// back, and the item's record says which re-run that was and where its allowance
// went. With the item's one re-run back, the re-run is decided again without a
// cap crossing.
func TestAReRunReplacedBeforeItStartedGivesItsAllowanceBack(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := newTestStore(t)
	run := testState(t, StatusFailed)
	run.Blocker = "Yoyodyne stopped this item: its target branch moved."
	if err := store.Create(run); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	decided := time.Date(2026, 11, 21, 10, 30, 0, 0, time.UTC)
	caps := TriageCaps{ReviewRounds: 8, RepairGrants: 2, Reruns: 1, MergeRearms: 1}
	rerun := triageDecided(TriageDecisionRerun, run.RunID)
	if counters, err := store.Triage().RecordRerun(ctx, run.WorkItemID, rerun, decided, caps); err != nil || counters.Reruns != 1 {
		t.Fatalf("RecordRerun() = %d re-run(s), %v; want the one re-run spent", counters.Reruns, err)
	}

	waited := triageDecided(TriageDecisionWait, run.RunID)
	waited.WaitsOn = "yoyodyne-ifd.428.99.31"
	counters, err := store.RecordTriageDecision(ctx, run.WorkItemID, waited, decided.Add(time.Hour))
	if err != nil {
		t.Fatalf("RecordTriageDecision() error = %v", err)
	}
	if counters.Reruns != 0 {
		t.Fatalf("re-runs = %d, want the replaced re-run's allowance given back", counters.Reruns)
	}
	standing, _ := counters.DecisionOf(run.RunID)
	if standing.Replaces == nil || standing.Replaces.Decision != TriageDecisionRerun ||
		!standing.Replaces.DecidedAt.Equal(decided) || standing.Replaces.Allowance != RerunAllowanceGivenBack {
		t.Fatalf("replaces = %#v, want the re-run decided at %s named with its allowance given back", standing.Replaces, decided)
	}
	reread, err := store.Triage().Counters(run.WorkItemID)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	if again, _ := reread.DecisionOf(run.RunID); again.Replaces == nil || reread.Reruns != 0 {
		t.Fatalf("saved record = %d re-run(s), replaces %#v; want the give-back and its record kept", reread.Reruns, again.Replaces)
	}

	if counters, err := store.Triage().RecordRerun(ctx, run.WorkItemID, rerun, decided.Add(2*time.Hour), caps); err != nil || counters.Reruns != 1 {
		t.Fatalf("RecordRerun() = %d re-run(s), %v; want the re-run decided again within the cap of one", counters.Reruns, err)
	}
}

// A re-run decided again in place of one nothing started is the same re-run, so
// it spends nothing more and is not refused by a cap the first one already met.
func TestAReRunDecidedAgainBeforeItStartedSpendsNothingMore(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := newTestStore(t)
	run := testState(t, StatusFailed)
	run.Blocker = "Yoyodyne stopped this item: its target branch moved."
	if err := store.Create(run); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	decided := time.Date(2026, 11, 21, 10, 30, 0, 0, time.UTC)
	caps := TriageCaps{ReviewRounds: 8, RepairGrants: 2, Reruns: 1, MergeRearms: 1}
	rerun := triageDecided(TriageDecisionRerun, run.RunID)
	if _, err := store.Triage().RecordRerun(ctx, run.WorkItemID, rerun, decided, caps); err != nil {
		t.Fatalf("RecordRerun() error = %v", err)
	}
	counters, err := store.Triage().RecordRerun(ctx, run.WorkItemID, rerun, decided.Add(time.Hour), caps)
	if err != nil {
		t.Fatalf("RecordRerun() error = %v, want the re-run decided again without a cap crossing", err)
	}
	standing, _ := counters.DecisionOf(run.RunID)
	if counters.Reruns != 1 || !standing.DecidedAt.Equal(decided.Add(time.Hour)) ||
		standing.Replaces == nil || standing.Replaces.Allowance != RerunAllowanceCarriedOver {
		t.Fatalf("re-runs = %d, decision = %#v; want one re-run spent and the later decision carrying the first one's allowance", counters.Reruns, standing)
	}
}

// A re-run the harness started keeps what it spent, whatever is decided about
// the same run afterwards; so does any re-run a triage store made without a run
// store records, because nothing there says whether it started.
func TestAReRunThatStartedKeepsItsAllowanceWhenReplaced(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := newTestStore(t)
	run := testState(t, StatusFailed)
	run.Blocker = "Yoyodyne stopped this item: its target branch moved."
	if err := store.Create(run); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	decided := time.Date(2026, 11, 21, 10, 30, 0, 0, time.UTC)
	caps := TriageCaps{ReviewRounds: 8, RepairGrants: 2, Reruns: 1, MergeRearms: 1}
	rerun := triageDecided(TriageDecisionRerun, run.RunID)
	if _, err := store.Triage().RecordRerun(ctx, run.WorkItemID, rerun, decided, caps); err != nil {
		t.Fatalf("RecordRerun() error = %v", err)
	}
	if _, err := store.Reruns().Claim(ctx, Rerun{
		DocketKey:  triage.Key(triage.ClassStoppedRun, run.RunID),
		PriorRunID: run.RunID,
		WorkItemID: run.WorkItemID,
		Reason:     rerun.Reason,
		ClaimedAt:  decided.Add(time.Minute),
	}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	escalated := triageDecided(TriageDecisionEscalate, run.RunID)
	escalated.EscalatedTo = "architect"
	counters, err := store.RecordTriageDecision(ctx, run.WorkItemID, escalated, decided.Add(time.Hour))
	if err != nil {
		t.Fatalf("RecordTriageDecision() error = %v", err)
	}
	if standing, _ := counters.DecisionOf(run.RunID); counters.Reruns != 1 || standing.Replaces != nil {
		t.Fatalf("re-runs = %d, replaces = %#v; want the started re-run's allowance kept", counters.Reruns, standing.Replaces)
	}
	if _, err := store.Triage().RecordRerun(ctx, run.WorkItemID, rerun, decided.Add(2*time.Hour), caps); !errors.As(err, new(TriageCapError)) {
		t.Fatalf("RecordRerun() error = %v, want a second re-run refused at the cap of one", err)
	}

	ledgerOnly := newTriageStore(t)
	if _, err := ledgerOnly.RecordRerun(ctx, run.WorkItemID, rerun, decided, caps); err != nil {
		t.Fatalf("RecordRerun() error = %v", err)
	}
	if counters, err := ledgerOnly.RecordDecision(ctx, run.WorkItemID, escalated, decided.Add(time.Hour)); err != nil || counters.Reruns != 1 {
		t.Fatalf("RecordDecision() = %d re-run(s), %v; want a store that cannot read claims to leave the allowance spent", counters.Reruns, err)
	}
}

// The capacity refusal recorded against a re-run is cleared from the item's
// record when a later decision replaces that re-run, so nothing reads it as
// what the item waits on. A refusal about the decision that stands is kept.
func TestAReplacedDecisionsRefusalIsClearedFromTheRecord(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := newTestStore(t)
	run := testState(t, StatusFailed)
	run.Blocker = "Yoyodyne stopped this item: its target branch moved."
	if err := store.Create(run); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	decided := time.Date(2026, 11, 21, 10, 30, 0, 0, time.UTC)
	caps := TriageCaps{ReviewRounds: 8, RepairGrants: 2, Reruns: 2, MergeRearms: 1}
	rerun := triageDecided(TriageDecisionRerun, run.RunID)
	if _, err := store.Triage().RecordRerun(ctx, run.WorkItemID, rerun, decided, caps); err != nil {
		t.Fatalf("RecordRerun() error = %v", err)
	}
	capacity := TriageCarryOut{
		RunID:     run.RunID,
		Decision:  TriageDecisionRerun,
		DecidedAt: decided,
		Gate:      TriageGateCapacity,
		Refusal:   "every developer slot is occupied: 4 active, limit 3",
		Clears:    "a developer slot freeing, which needs nobody; nothing was claimed, so the stoppage keeps its re-run",
		Waiting:   true,
	}
	if _, err := store.Triage().RecordCarryOutRefusal(ctx, run.WorkItemID, capacity, decided.Add(14*time.Minute)); err != nil {
		t.Fatalf("RecordCarryOutRefusal() error = %v", err)
	}

	waited := triageDecided(TriageDecisionWait, run.RunID)
	waited.WaitsOn = "yoyodyne-ifd.428.99.31"
	counters, err := store.RecordTriageDecision(ctx, run.WorkItemID, waited, decided.Add(time.Hour))
	if err != nil {
		t.Fatalf("RecordTriageDecision() error = %v", err)
	}
	if finding, found := counters.CarryOutOf(run.RunID); found {
		t.Fatalf("carry-out = %#v, want the replaced re-run's capacity refusal cleared", finding)
	}

	// Decided again and refused again: that refusal is about the decision that
	// stands, and stays.
	if _, err := store.Triage().RecordRerun(ctx, run.WorkItemID, rerun, decided.Add(2*time.Hour), caps); err != nil {
		t.Fatalf("RecordRerun() error = %v", err)
	}
	counters, err = store.Triage().Counters(run.WorkItemID)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	standing, _ := counters.DecisionOf(run.RunID)
	capacity.DecidedAt = standing.DecidedAt
	if _, err := store.Triage().RecordCarryOutRefusal(ctx, run.WorkItemID, capacity, decided.Add(2*time.Hour+time.Minute)); err != nil {
		t.Fatalf("RecordCarryOutRefusal() error = %v", err)
	}
	counters, err = store.Triage().Counters(run.WorkItemID)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	if finding, found := counters.CarryOutOf(run.RunID); !found || !finding.AboutDecision(standing.Decision, standing.DecidedAt) {
		t.Fatalf("carry-out = %#v, %t; want the refusal of the standing re-run kept", finding, found)
	}
}
