package runstate

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// crashBeforeRunWrite makes what a process that died between taking a
// decision's budget and writing the decision to the run's record leaves: the
// item's record as the spend wrote it, and the run's record as it was before.
// The run's record is read before record runs and put back after it.
func crashBeforeRunWrite(t *testing.T, run *listedRun, record func()) {
	t.Helper()
	path, err := run.runs.statePath(run.state.RunID)
	if err != nil {
		t.Fatalf("statePath() error = %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the run record: %v", err)
	}
	record()
	if err := os.WriteFile(path, before, 0o600); err != nil {
		t.Fatalf("put the run record back: %v", err)
	}
	if _, found := standingOnRecord(t, run); found {
		t.Fatal("the run record still keeps the decision after the simulated crash")
	}
}

// The budget's record names the identifier of the repair or re-run that spent
// it, which is the identifier the decision carries on the run's record.
func TestTheBudgetNamesTheDecisionThatSpentIt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, decision := range []string{TriageDecisionRepair, TriageDecisionRerun} {
		t.Run(decision, func(t *testing.T) {
			t.Parallel()
			run, stoppedAt := stoppedListedRun(t)
			var err error
			if decision == TriageDecisionRepair {
				_, err = run.runs.Triage().GrantRepairExactly(ctx, run.state.WorkItemID, onRun(t, run, decision), 2, stoppedAt.Add(time.Minute), spendCaps)
			} else {
				_, err = run.runs.Triage().RecordRerun(ctx, run.state.WorkItemID, onRun(t, run, decision), stoppedAt.Add(time.Minute), spendCaps)
			}
			if err != nil {
				t.Fatalf("recording the %s: %v", decision, err)
			}
			recorded, found := standingOnRecord(t, run)
			if !found {
				t.Fatalf("the run record keeps no %s", decision)
			}
			spend, named := itemRecord(t, run).DecisionSpendOf(run.state.RunID)
			if !named || spend.DecisionID != recorded.ID || spend.Decision.Decision != decision {
				t.Fatalf("budget names %+v (%v), want the %s %s", spend, named, decision, recorded.ID)
			}
		})
	}
}

// A repair recorded again after a crash between the budget write and the
// decision write takes nothing more from the budget, and the run's record then
// keeps the decision under the identifier the budget names, with the attempts
// first granted.
func TestARepairRecordedAgainAfterACrashTakesNothingMore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	run, stoppedAt := stoppedListedRun(t)
	crashBeforeRunWrite(t, run, func() {
		if _, err := run.runs.Triage().GrantRepairExactly(ctx, run.state.WorkItemID, onRun(t, run, TriageDecisionRepair), 2, stoppedAt.Add(time.Minute), spendCaps); err != nil {
			t.Fatalf("GrantRepairExactly() error = %v", err)
		}
	})
	spent := itemRecord(t, run)
	if spent.RepairGrants != 1 || spent.CommittedRounds != 2 {
		t.Fatalf("item record after the crash = %+v, want the grant taken", spent)
	}
	spend, named := spent.DecisionSpendOf(run.state.RunID)
	if !named {
		t.Fatal("the budget names no decision after the crash")
	}

	granted, err := run.runs.Triage().GrantRepairExactly(ctx, run.state.WorkItemID, onRun(t, run, TriageDecisionRepair), 2, stoppedAt.Add(2*time.Minute), spendCaps)
	if err != nil {
		t.Fatalf("GrantRepairExactly() again error = %v", err)
	}
	if granted.Rounds != 2 || granted.Counters.RepairGrants != 1 || granted.Counters.CommittedRounds != 2 || granted.Counters.GrantedRounds != 2 {
		t.Fatalf("grant again = %+v, want two attempts and nothing more taken", granted)
	}
	if again := itemRecord(t, run); again.RepairGrants != 1 || again.CommittedRounds != 2 || again.GrantedRounds != 2 {
		t.Fatalf("item record = %+v, want nothing more taken", again)
	}
	recorded, found := standingOnRecord(t, run)
	if !found || recorded.ID != spend.DecisionID || recorded.Decision != TriageDecisionRepair || recorded.Attempts != 2 {
		t.Fatalf("run record keeps %+v (%v), want the repair of two attempts as %s", recorded, found, spend.DecisionID)
	}

	// Recorded a third time, now that the run's record keeps it, it says
	// nothing new and is refused as before, spending nothing.
	if _, err := run.runs.Triage().GrantRepairExactly(ctx, run.state.WorkItemID, onRun(t, run, TriageDecisionRepair), 2, stoppedAt.Add(3*time.Minute), spendCaps); err == nil {
		t.Fatal("the same repair recorded once more was accepted")
	}
	if again := itemRecord(t, run); again.RepairGrants != 1 || again.CommittedRounds != 2 {
		t.Fatalf("item record = %+v, want the refusal to spend nothing", again)
	}
}

// A re-run recorded again after the same crash takes no second re-run.
func TestAReRunRecordedAgainAfterACrashTakesNothingMore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	run, stoppedAt := stoppedListedRun(t)
	crashBeforeRunWrite(t, run, func() {
		if _, err := run.runs.Triage().RecordRerun(ctx, run.state.WorkItemID, onRun(t, run, TriageDecisionRerun), stoppedAt.Add(time.Minute), spendCaps); err != nil {
			t.Fatalf("RecordRerun() error = %v", err)
		}
	})
	spend, named := itemRecord(t, run).DecisionSpendOf(run.state.RunID)
	if !named {
		t.Fatal("the budget names no decision after the crash")
	}
	counters, err := run.runs.Triage().RecordRerun(ctx, run.state.WorkItemID, onRun(t, run, TriageDecisionRerun), stoppedAt.Add(2*time.Minute), spendCaps)
	if err != nil || counters.Reruns != 1 {
		t.Fatalf("RecordRerun() again = %d re-run(s), %v; want nothing more taken", counters.Reruns, err)
	}
	if recorded, found := standingOnRecord(t, run); !found || recorded.ID != spend.DecisionID || recorded.Decision != TriageDecisionRerun {
		t.Fatalf("run record keeps %+v (%v), want the re-run as %s", recorded, found, spend.DecisionID)
	}
}

// A different decision on the same stop after the crash is not the decision
// the budget was taken for: it is spent, or refused, as it would be with no
// crash before it.
func TestADifferentDecisionAfterACrashIsSpentOrRefusedAsBefore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("spent", func(t *testing.T) {
		t.Parallel()
		run, stoppedAt := stoppedListedRun(t)
		crashBeforeRunWrite(t, run, func() {
			if _, err := run.runs.Triage().GrantRepairExactly(ctx, run.state.WorkItemID, onRun(t, run, TriageDecisionRepair), 2, stoppedAt.Add(time.Minute), spendCaps); err != nil {
				t.Fatalf("GrantRepairExactly() error = %v", err)
			}
		})
		first, _ := itemRecord(t, run).DecisionSpendOf(run.state.RunID)
		other := onRun(t, run, TriageDecisionRepair)
		other.Reason = "a different reason, so a different decision"
		granted, err := run.runs.Triage().GrantRepairExactly(ctx, run.state.WorkItemID, other, 1, stoppedAt.Add(2*time.Minute), spendCaps)
		if err != nil {
			t.Fatalf("GrantRepairExactly() of a different repair error = %v", err)
		}
		if granted.Counters.RepairGrants != 2 || granted.Counters.CommittedRounds != 3 {
			t.Fatalf("item record = %+v, want the different repair spent beside the first", granted.Counters)
		}
		recorded, _ := standingOnRecord(t, run)
		second, _ := itemRecord(t, run).DecisionSpendOf(run.state.RunID)
		if recorded.ID == first.DecisionID || recorded.ID != second.DecisionID || recorded.Reason != other.Reason {
			t.Fatalf("run record keeps %+v, want the different repair under its own identifier %s", recorded, second.DecisionID)
		}

		rerun := onRun(t, run, TriageDecisionRerun)
		counters, err := run.runs.Triage().RecordRerun(ctx, run.state.WorkItemID, rerun, stoppedAt.Add(3*time.Minute), spendCaps)
		if err != nil || counters.Reruns != 1 {
			t.Fatalf("RecordRerun() over the repair = %d re-run(s), %v; want it spent", counters.Reruns, err)
		}
	})

	t.Run("refused", func(t *testing.T) {
		t.Parallel()
		run, stoppedAt := stoppedListedRun(t)
		caps := spendCaps
		caps.RepairGrants = 1
		crashBeforeRunWrite(t, run, func() {
			if _, err := run.runs.Triage().GrantRepairExactly(ctx, run.state.WorkItemID, onRun(t, run, TriageDecisionRepair), 2, stoppedAt.Add(time.Minute), caps); err != nil {
				t.Fatalf("GrantRepairExactly() error = %v", err)
			}
		})
		other := onRun(t, run, TriageDecisionRepair)
		other.Reason = "a different reason, so a different decision"
		_, err := run.runs.Triage().GrantRepairExactly(ctx, run.state.WorkItemID, other, 1, stoppedAt.Add(2*time.Minute), caps)
		var capped TriageCapError
		if !errors.As(err, &capped) {
			t.Fatalf("GrantRepairExactly() of a different repair error = %v, want the cap refusing it", err)
		}
		if again := itemRecord(t, run); again.RepairGrants != 1 || again.CommittedRounds != 2 {
			t.Fatalf("item record = %+v, want the refusal to spend nothing", again)
		}
		if _, found := standingOnRecord(t, run); found {
			t.Fatal("the refused repair reached the run record")
		}
		// The decision the budget was taken for is still the one recording again
		// mends, cap or no cap.
		if _, err := run.runs.Triage().GrantRepairExactly(ctx, run.state.WorkItemID, onRun(t, run, TriageDecisionRepair), 2, stoppedAt.Add(3*time.Minute), caps); err != nil {
			t.Fatalf("GrantRepairExactly() of the first repair again error = %v", err)
		}
		if recorded, found := standingOnRecord(t, run); !found || recorded.Attempts != 2 {
			t.Fatalf("run record keeps %+v (%v), want the first repair", recorded, found)
		}
	})
}

// A decision the run's record refuses once the budget has been written puts
// the budget back as it was, so the refusal spends nothing.
func TestARunRecordRefusalAfterTheBudgetWritePutsTheBudgetBack(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	run, stoppedAt := stoppedListedRun(t)
	decided := onRun(t, run, TriageDecisionRepair)
	store := run.runs.Triage()
	_, err := store.updateThen(ctx, run.state.WorkItemID, stoppedAt.Add(time.Minute), func(counters *TriageCounters) (func() error, error) {
		counters.RepairGrants++
		counters.CommittedRounds = 2
		counters.GrantedRounds = 2
		return func() error { return errors.New("the run's record refused it") }, nil
	})
	if err == nil {
		t.Fatal("updateThen() accepted a write the run's record refused")
	}
	if counters := itemRecord(t, run); counters.RepairGrants != 0 || counters.CommittedRounds != 0 {
		t.Fatalf("item record = %+v, want it put back", counters)
	}
	if _, err := store.GrantRepairExactly(ctx, run.state.WorkItemID, decided, 2, stoppedAt.Add(2*time.Minute), spendCaps); err != nil {
		t.Fatalf("GrantRepairExactly() after the refusal error = %v", err)
	}
}
