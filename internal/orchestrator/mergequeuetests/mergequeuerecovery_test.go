package mergequeuetests

// The merge queue's withdrawal and failure recovery: a queued merge is taken
// back and confirmed before the change is handed anywhere, a merge that lands
// first is completed once and never replayed, a process stopped around any
// request or record is finished from what the record and the forge show, a
// failed candidate keeps its evidence and is read for what it says, and only a
// defect of the change spends anything — out of the run's own budget, which no
// restart refills.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestADelayedOrAmbiguousWithdrawalIsObservedAndNeverAssumed(t *testing.T) {
	t.Parallel()

	for _, answer := range []string{"no answer", "answered and unreadable"} {
		t.Run(answer, func(t *testing.T) {
			t.Parallel()
			f, withdrawer, _ := testharness.QueuedMergeFixture(t)
			withdrawer.Answer = func(call int) error {
				if call == 1 && answer == "no answer" {
					return orchestratortest.ConnectionReset("disable auto-merge")
				}
				if call == 1 {
					// The forge withdraws, and then cannot be read to confirm it.
					f.Forge.DropQueuedMerge()
					f.Forge.StateErr = errors.New("the forge did not answer")
				}
				return nil
			}
			// GitHub not answering at all is waited out (mergequeuegithubwait.go)
			// and is not one of its answers; an answer that does not say is kept
			// and left standing as unresolved.
			answers := 1
			if answer == "no answer" {
				answers = 0
			}
			uncertain, err := f.Withdraw()
			if answer == "no answer" && (err != nil || uncertain.Withdrawn || uncertain.GitHubWait == nil || uncertain.Unresolved != "") {
				t.Fatalf("Withdraw() = %#v, %v; want it waiting for GitHub with the withdrawal standing", uncertain, err)
			}
			if answer != "no answer" && (err != nil || uncertain.Withdrawn || uncertain.Unresolved == "") {
				t.Fatalf("Withdraw() = %#v, %v; want it left standing as unresolved", uncertain, err)
			}
			attempt, _ := f.Landing().Current()
			if attempt.Withdrawal == nil || attempt.Withdrawal.Settled != nil || len(attempt.Withdrawal.Answers) != answers || (answers > 0 && attempt.Withdrawal.Answers[0].Rejected) {
				t.Fatalf("withdrawal = %#v, want it unsettled with %d answers that did not say", attempt.Withdrawal, answers)
			}
			f.AssertStillArmed()
			if recovered, err := f.Recover(); err != nil || recovered.Handback != nil {
				t.Fatalf("Recover() while the withdrawal stands = %#v, %v; want nothing handed back", recovered, err)
			}
			// The forge answers later, and the next call confirms it.
			f.Forge.StateErr = nil
			confirmed, err := f.Withdraw()
			if err != nil || !confirmed.Withdrawn {
				t.Fatalf("Withdraw() once the forge answers = %#v, %v; want it confirmed", confirmed, err)
			}
			if attempt, _ := f.Landing().Current(); attempt.Withdrawal.Settled == nil || len(attempt.Withdrawal.Answers) != answers {
				t.Fatalf("withdrawal = %#v, want the earlier answer kept and the withdrawal settled", attempt.Withdrawal)
			}
		})
	}
}

func TestARejectedWithdrawalKeepsTheMergeArmedAndHandsNothingBack(t *testing.T) {
	t.Parallel()

	f, withdrawer, _ := testharness.QueuedMergeFixture(t)
	withdrawer.Answer = func(int) error {
		return fmt.Errorf("withdraw the queued merge of pull request 1: %w", publish.ErrForgeAccessRefused)
	}
	for range 2 {
		refused, err := f.Withdraw()
		if err != nil || refused.Withdrawn || !strings.Contains(refused.Unresolved, "refused") {
			t.Fatalf("Withdraw() = %#v, %v; want the refusal reported", refused, err)
		}
	}
	attempt, _ := f.Landing().Current()
	if w := attempt.Withdrawal; w == nil || w.Settled != nil || len(w.Answers) != 2 || !w.Answers[0].Rejected || !w.Answers[1].Rejected {
		t.Fatalf("withdrawal = %#v, want two rejections kept and nothing settled", w)
	}
	if !f.Forge.Queued {
		t.Fatal("the merge stopped being queued though the forge refused to withdraw it")
	}
	f.AssertStillArmed()
}

func TestALandingThatRacesTheWithdrawalIsCompletedOnceAndNeverReplayed(t *testing.T) {
	t.Parallel()

	for _, when := range []string{"before the withdrawal", "while it stood unconfirmed"} {
		t.Run(when, func(t *testing.T) {
			t.Parallel()
			f, withdrawer, generation := testharness.QueuedMergeFixture(t)
			withdrawer.Answer = func(call int) error {
				if call == 1 && when == "before the withdrawal" {
					// The forge merged it, and says nothing was armed to withdraw.
					f.Forge.PerformQueuedMerge(t)
				}
				if call == 1 && when == "while it stood unconfirmed" {
					return orchestratortest.ConnectionReset("disable auto-merge")
				}
				return nil
			}
			first, err := f.Withdraw()
			if when == "while it stood unconfirmed" {
				if err != nil || first.GitHubWait == nil || first.Unresolved != "" {
					t.Fatalf("Withdraw() = %#v, %v; want the withdrawal left standing, waiting for GitHub", first, err)
				}
				f.Forge.PerformQueuedMerge(t)
				calls := withdrawer.Count()
				first, err = f.Withdraw()
				if withdrawer.Count() != calls {
					t.Fatal("the forge was asked to withdraw a merge the pull request already showed landed")
				}
			}
			if err != nil || !first.Landed || !first.Completed || first.Withdrawn {
				t.Fatalf("Withdraw() = %#v, %v; want the landing completed", first, err)
			}
			attempt, _ := f.Landing().Current()
			if attempt.Withdrawal.Settled == nil || attempt.Withdrawal.Settled.Result != runstate.MergeQueueWithdrawalLanded {
				t.Fatalf("withdrawal = %#v, want it settled as landed", attempt.Withdrawal)
			}
			f.AssertLandedOnce(generation)
			if again, err := f.Withdraw(); err != nil || !again.Completed || f.Run.SaveCount() != 1 {
				t.Fatalf("Withdraw() after the landing = %#v, %v; want nothing done twice", again, err)
			}
			if recovered, err := f.Recover(); err != nil || recovered.Entry.EntryID != "" {
				t.Fatalf("Recover() after the landing = %#v, %v; want nothing left to recover", recovered, err)
			}
		})
	}
}

func TestAWithdrawalStoppedAroundAnyRequestOrRecordIsFinishedFromWhatItShows(t *testing.T) {
	t.Parallel()

	// Each moment is a record write the process stops at instead of making,
	// and whether the forge had been asked by then.
	moments := map[string]struct {
		stopsAt   func(runstate.MergeQueueWithdrawal, runstate.MergeQueuePromotionAttempt) bool
		forgeDown bool
		asks      int
	}{
		"before the intent is saved": {
			stopsAt: func(w runstate.MergeQueueWithdrawal, _ runstate.MergeQueuePromotionAttempt) bool {
				return w.Settled == nil && len(w.Answers) == 0
			},
			asks: 1,
		},
		"after the intent, before the forge withdrew": {
			stopsAt: func(w runstate.MergeQueueWithdrawal, _ runstate.MergeQueuePromotionAttempt) bool {
				return len(w.Answers) > 0
			},
			forgeDown: true, asks: 2,
		},
		"after the forge withdrew, before its answer is saved": {
			stopsAt: func(w runstate.MergeQueueWithdrawal, a runstate.MergeQueuePromotionAttempt) bool {
				return w.Settled != nil && a.SetAside == nil
			},
			asks: 2,
		},
		"after the settlement, before the attempt is set aside": {
			stopsAt: func(w runstate.MergeQueueWithdrawal, a runstate.MergeQueuePromotionAttempt) bool {
				return a.SetAside != nil
			},
			asks: 1,
		},
	}
	for moment, at := range moments {
		t.Run(moment, func(t *testing.T) {
			t.Parallel()
			f, withdrawer, _ := testharness.QueuedMergeFixture(t)
			stopped := false
			f.Landings.Fail = func(landing runstate.MergeQueueLanding) (bool, error) {
				attempt, _ := landing.Current()
				if stopped || attempt.Withdrawal == nil || !at.stopsAt(*attempt.Withdrawal, attempt) {
					return false, nil
				}
				stopped = true
				return false, testharness.ErrStopped
			}
			if at.forgeDown {
				// An answer that does not say whether the forge withdrew is kept;
				// GitHub not answering at all is waited out and keeps none.
				withdrawer.Answer = func(call int) error {
					if call == 1 {
						return errors.New("the forge did not say whether it withdrew the merge")
					}
					return nil
				}
			}
			if _, err := f.Withdraw(); !errors.Is(err, testharness.ErrStopped) {
				t.Fatalf("Withdraw() error = %v, want the stop", err)
			}
			if moment == "before the intent is saved" && withdrawer.Count() != 0 {
				t.Fatal("the forge was asked to withdraw before the withdrawal was written down")
			}
			f.AssertStillArmed()
			// The next call settles it from the record, the pull request, and the
			// forge, asking the forge again only where the record does not say it
			// answered.
			finished, err := f.Withdraw()
			if err != nil || !finished.Withdrawn {
				t.Fatalf("Withdraw() after the stop = %#v, %v; want it confirmed", finished, err)
			}
			landing := f.Landing()
			attempt, _ := landing.Current()
			if len(landing.Attempts) != 1 || !attempt.Withdrawn() || attempt.SetAside == nil || f.Forge.Queued {
				t.Fatalf("landing = %#v, want the one attempt confirmed withdrawn and set aside", landing)
			}
			if withdrawer.Count() != at.asks {
				t.Fatalf("the forge was asked to withdraw %d times, want %d", withdrawer.Count(), at.asks)
			}
			if len(f.Forge.MergeRequests()) != 1 || f.Run.SaveCount() != 0 {
				t.Fatal("finishing the withdrawal asked for a merge or wrote to the run")
			}
		})
	}
}

func TestADefectiveCandidateIsHandedBackToTheSameRunWithItsEvidenceKept(t *testing.T) {
	t.Parallel()

	f, repair := testharness.FailingFixture(t, 2, 1)
	failed := f.Generations()[0]
	recovered, err := f.Recover()
	if err != nil || recovered.Failure.Class != runstate.MergeQueueCandidateDefect || recovered.Failure.Check != "! grep -q implemented feature.txt" || !recovered.Failure.Attributed {
		t.Fatalf("Recover() = %#v, %v; want the failing check read as the change's defect", recovered, err)
	}
	handback := f.Landing().Handback
	if handback == nil || handback.Continuation != runstate.MergeQueueContinueRepair || handback.HandedBackAt == nil ||
		handback.Mover == ownership.MoverOperator || handback.RepairAttempts != 1 || handback.RepairBudget != 2 {
		t.Fatalf("handback = %#v, want a repair given to the run with its own budget", handback)
	}
	if handback.Generation != failed.Number || handback.Binding != failed.Binding() || handback.TargetBase != failed.TargetBase ||
		handback.Candidate != failed.Candidate || handback.Heads[0] != f.Head || handback.ApprovedHead != f.Head || handback.Branch != "change" {
		t.Fatalf("handback = %#v, want it to name the failed generation and the run's saved change", handback)
	}
	if repair.Count() != 1 || repair.Entity != f.Entry.RunID {
		t.Fatalf("repair given %d times to %s, want once to run %s", repair.Count(), repair.Entity, f.Entry.RunID)
	}
	// The evidence stays where it was earned, and the run is charged nothing
	// here: its repair loop records its own attempt.
	kept := f.Generations()[0]
	if kept.CheckRun == nil || len(kept.CheckRun.Results) != len(failed.CheckRun.Results) || kept.Binding() != failed.Binding() {
		t.Fatalf("generation = %#v, want its checks kept", kept)
	}
	if f.Run.SaveCount() != 0 || f.Run.LatestSaved().RepairAttempts != 1 {
		t.Fatal("recovery wrote to the run or changed its repair count")
	}
	// The entry's turn is over: nothing builds, promotes, or hands it back again.
	if verification, err := f.Work(); err != nil || verification.Entry.EntryID != "" {
		t.Fatalf("Work() after the handback = %#v, %v; want nothing waiting", verification, err)
	}
	if promoted, err := f.Promote(); err != nil || promoted.Entry.EntryID != "" {
		t.Fatalf("Promote() after the handback = %#v, %v; want nothing left", promoted, err)
	}
	if again, err := f.Recover(); err != nil || again.Entry.EntryID != "" || repair.Count() != 1 {
		t.Fatalf("Recover() again = %#v, %v; want nothing done twice", again, err)
	}
}

func TestAReviewersRepairVerdictIsADefectOfTheChange(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally, testharness.RepairVerdict)
	f.Run.AdmittedRun.State.Branch = "change"
	f.Worker.Pipeline.Config.Execution.RepairAttemptsBeforeReplan = 2
	if verification, err := f.Work(); err != nil || verification.Verified {
		t.Fatalf("Work() = %#v, %v; want the repair verdict refused", verification, err)
	}
	recovered, err := f.Recover()
	if err != nil || recovered.Failure.Class != runstate.MergeQueueCandidateDefect || !strings.Contains(recovered.Failure.Reason, `"repair"`) {
		t.Fatalf("Recover() = %#v, %v; want the reviewer's verdict read as the change's defect", recovered, err)
	}
	if handback := f.Landing().Handback; handback == nil || handback.Continuation != runstate.MergeQueueContinueRepair {
		t.Fatalf("handback = %#v, want a repair", handback)
	}
}

func TestAnExhaustedBudgetStaysExhaustedAcrossRestarts(t *testing.T) {
	t.Parallel()

	f, repair := testharness.FailingFixture(t, 2, 2)
	recovered, err := f.Recover()
	if err != nil || recovered.Handback == nil {
		t.Fatalf("Recover() = %#v, %v; want a handback", recovered, err)
	}
	handback := f.Landing().Handback
	if handback.Continuation != runstate.MergeQueueBudgetExhausted || handback.Mover != ownership.MoverDevelopmentManager ||
		handback.RepairAttempts != 2 || handback.RepairBudget != 2 || handback.HandedBackAt == nil || handback.Branch != "change" {
		t.Fatalf("handback = %#v, want the budget recorded exhausted and the run handed to the development manager with its work", handback)
	}
	if repair.Count() != 1 || repair.Given[0].Continuation != runstate.MergeQueueBudgetExhausted || f.Run.SaveCount() != 0 {
		t.Fatal("an exhausted run was not handed back once as exhausted, or recovery wrote to the run itself")
	}
	// A restarted harness reads the same record: nothing refills the budget,
	// and the decision is not made again on whatever the run says later.
	restarted := f.Promoter
	restarted.Repair = &testharness.RecordingRepair{}
	f.Run.AdmittedRun.State.RepairAttempts = 0
	again, err := restarted.Recover(context.Background(), testharness.QueueKey)
	if err != nil || again.Entry.EntryID != "" {
		t.Fatalf("Recover() after a restart = %#v, %v; want nothing decided again", again, err)
	}
	if after := f.Landing().Handback; after.Continuation != runstate.MergeQueueBudgetExhausted || after.RepairAttempts != 2 {
		t.Fatalf("handback after a restart = %#v, want it still exhausted", after)
	}
	if verification, err := f.Work(); err != nil || verification.Entry.EntryID != "" {
		t.Fatalf("Work() after exhaustion = %#v, %v; want the entry not built again", verification, err)
	}
}

func TestAHandbackStoppedBeforeTheRunIsGivenItIsGivenOnce(t *testing.T) {
	t.Parallel()

	f, repair := testharness.FailingFixture(t, 2, 0)
	repair.Fail = 1
	if _, err := f.Recover(); err == nil {
		t.Fatal("Recover() = nil, want the unreachable repair loop reported")
	}
	decided := f.Landing().Handback
	if decided == nil || decided.HandedBackAt != nil {
		t.Fatalf("handback = %#v, want the decision recorded and not yet given", decided)
	}
	recovered, err := f.Recover()
	if err != nil || recovered.Handback == nil {
		t.Fatalf("Recover() after the stop = %#v, %v", recovered, err)
	}
	given := f.Landing().Handback
	if given.HandedBackAt == nil || repair.Count() != 1 || !given.At.Equal(decided.At) || given.Reason != decided.Reason {
		t.Fatalf("handback = %#v after %d hand-backs, want the same decision given once", given, repair.Count())
	}
}

func TestAFailureIsNotAttributedToAHeadAnAnnotationNames(t *testing.T) {
	t.Parallel()

	head, other := strings.Repeat("a", 40), strings.Repeat("b", 40)
	configured := runstate.NewMergeQueueCheckConfiguration([]string{"make test"})
	finished := time.Date(2026, 10, 8, 9, 0, 0, 0, time.UTC)
	generation := runstate.MergeQueueGeneration{
		Number: 1, EntryID: "mqe-" + strings.Repeat("c", 32), EntryOrder: 1, TargetBranch: "main",
		TargetBase: strings.Repeat("d", 40), Heads: []string{head, other}, Candidate: strings.Repeat("e", 40),
		Content: strings.Repeat("f", 40), Checks: configured, AuthorSession: "developer-session", CreatedAt: finished,
	}
	generation.CheckRun = &runstate.MergeQueueCheckEvidence{
		Binding: generation.Binding(), StartedAt: finished, FinishedAt: &finished,
		Results: []runstate.MergeQueueCheckResult{{Command: "make test", ExitCode: 2, Status: "exited"}},
	}
	// The target passes the check at the base, so the failure is the
	// candidate's.
	generation.BaseCheck = &runstate.MergeQueueBaseEvidence{
		Binding: generation.Binding(), Base: generation.TargetBase, Command: "make test", StartedAt: finished, FinishedAt: &finished, Passed: true,
	}
	failure, failed, err := orchestrator.ClassifyMergeQueueFailure(orchestrator.MergeQueueFailureEvidence{
		Generations: []runstate.MergeQueueGeneration{generation}, Configured: configured, SuspectedHeads: []string{other},
	})
	if err != nil || !failed || failure.Class != runstate.MergeQueueCandidateDefect {
		t.Fatalf("ClassifyMergeQueueFailure() = %#v, %v, %v; want a defect of the candidate", failure, failed, err)
	}
	if failure.Attributed || failure.Mover != ownership.MoverDevelopmentManager || !strings.Contains(failure.Reason, "not proof") {
		t.Fatalf("failure = %#v, want it attributed to no head and the annotation recorded as evidence only", failure)
	}

	// The same failure with a check stopped on time judged nothing.
	stopped := generation
	stopped.CheckRun = &runstate.MergeQueueCheckEvidence{
		Binding: generation.Binding(), StartedAt: finished, FinishedAt: &finished, Problem: "make test was timed-out and judged nothing",
		Results: []runstate.MergeQueueCheckResult{{Command: "make test", ExitCode: -1, Status: "timed-out"}},
	}
	if failure, _, _ := orchestrator.ClassifyMergeQueueFailure(orchestrator.MergeQueueFailureEvidence{Generations: []runstate.MergeQueueGeneration{stopped}, Configured: configured}); failure.Class != runstate.MergeQueueInfrastructureFailure {
		t.Fatalf("a check stopped on time classified %s, want infrastructure", failure.Class)
	}
	// Evidence recorded against another candidate says nothing.
	foreign := generation
	foreign.CheckRun = &runstate.MergeQueueCheckEvidence{Binding: strings.Repeat("0", 64), StartedAt: finished, FinishedAt: &finished,
		Results: []runstate.MergeQueueCheckResult{{Command: "make test", ExitCode: 2, Status: "exited"}}}
	if failure, _, _ := orchestrator.ClassifyMergeQueueFailure(orchestrator.MergeQueueFailureEvidence{Generations: []runstate.MergeQueueGeneration{foreign}, Configured: configured}); failure.Class != runstate.MergeQueueUnreadableEvidence {
		t.Fatalf("checks of another candidate classified %s, want unreadable evidence", failure.Class)
	}
}

func TestARunWithoutItsSavedChangeIsKeptForTheDevelopmentManager(t *testing.T) {
	t.Parallel()

	f, repair := testharness.FailingFixture(t, 2, 0)
	f.Run.AdmittedRun.State.Branch = ""
	if _, err := f.Recover(); err != nil {
		t.Fatalf("Recover() error = %v", err)
	}
	handback := f.Landing().Handback
	if handback == nil || handback.Continuation != runstate.MergeQueueMissingPrerequisite || handback.Mover != ownership.MoverDevelopmentManager || repair.Count() != 0 {
		t.Fatalf("handback = %#v, want the missing branch recorded for the development manager", handback)
	}
}

func TestAWithdrawalConfirmedByAPromotionIsReleasedByTheNextRecovery(t *testing.T) {
	t.Parallel()

	f, withdrawer, _ := testharness.QueuedMergeFixture(t)
	withdrawer.Answer = func(call int) error {
		if call == 1 {
			return orchestratortest.ConnectionReset("disable auto-merge")
		}
		return nil
	}
	if standing, err := f.Withdraw(); err != nil || standing.GitHubWait == nil || standing.Unresolved != "" {
		t.Fatalf("Withdraw() = %#v, %v; want the withdrawal left standing, waiting for GitHub", standing, err)
	}
	// The promotion finishes the standing withdrawal, and cannot tell what it
	// was for, so it records nothing past the confirmation.
	confirmed, err := f.Promote()
	if err != nil || !confirmed.Withdrawn || f.Landing().Handback != nil {
		t.Fatalf("Promote() = %#v, %v; want the withdrawal confirmed and nothing decided", confirmed, err)
	}
	// The verified candidate has not failed, so recovery releases the entry
	// rather than leaving it at the head of the queue.
	recovered, err := f.Recover()
	released := f.Landing().Handback
	if err != nil || recovered.Handback == nil || released == nil || released.Continuation != runstate.MergeQueueReleased || released.Mover != ownership.MoverHarness {
		t.Fatalf("Recover() = %#v, %v, handback %#v; want the entry released to the harness", recovered, err, released)
	}
	if after, err := f.Promote(); err != nil || after.Entry.EntryID != "" || len(f.Forge.MergeRequests()) != 1 {
		t.Fatalf("Promote() after the release = %#v, %v; want nothing left and nothing asked again", after, err)
	}
}

func TestAReleasedCodeRunWithPassedChecksIsHandedBackAsFailedWithoutThem(t *testing.T) {
	t.Parallel()

	f, runs, handback := testharness.ReleasedRunHandback(t)
	f.Tracker.Item.Status = "in_progress"
	if err := (orchestrator.MergeQueueRunHandback{Store: runs, Tracker: f.Tracker}).HandBack(context.Background(), f.Entry, handback); err != nil {
		t.Fatalf("HandBack() error = %v, want the hand-back saved", err)
	}
	saved := f.Run.LatestSaved()
	if saved.Status != runstate.StatusFailed || saved.CheckFailure == nil || saved.ChecksPassed != nil || strings.TrimSpace(saved.Blocker) == "" {
		t.Fatalf("run = %s, check failure %#v, checks passed %#v; want a failed run with the failure recorded and no passed checks",
			saved.Status, saved.CheckFailure, saved.ChecksPassed)
	}
	if f.Run.SaveCount() != 1 {
		t.Fatalf("run saved %d times, want once", f.Run.SaveCount())
	}
	if f.Tracker.Item.Status != "blocked" || !f.Tracker.Blocked || !strings.Contains(f.Tracker.BlockReason, handback.Reason) {
		t.Fatalf("item status %q, block reason %q; want it blocked with the hand-back's note", f.Tracker.Item.Status, f.Tracker.BlockReason)
	}
}

func TestAHandbackItsRunsRecordRefusesIsSetAsideAndTheQueueGoesOn(t *testing.T) {
	t.Parallel()

	f, _ := testharness.FailingFixture(t, 2, 1)
	f.Run.AdmittedRun.State.Status = runstate.StatusSucceeded
	f.PassedDeveloperRun()
	f.Promoter.Repair = orchestrator.MergeQueueRunHandback{Store: testharness.ValidatingRun{RecordingRun: f.Run, RefuseAll: true}, Tracker: f.Tracker}
	recovered, err := f.Recover()
	if err != nil || recovered.Handback == nil {
		t.Fatalf("Recover() = %#v, %v; want the refused hand-back set aside without stopping the queue", recovered, err)
	}
	handback := f.Landing().Handback
	if handback == nil || !handback.IsSetAside() || handback.HandedBackAt != nil ||
		!strings.Contains(handback.SetAside, "could not hand this change back to run "+f.Entry.RunID) || !strings.Contains(handback.SetAside, "development manager") {
		t.Fatalf("handback = %#v, want it set aside for the development manager saying why", handback)
	}
	if f.Run.SaveCount() != 0 {
		t.Fatal("a refused hand-back wrote to the run")
	}
	// The item is not blocked on a hand-back that never reached its run; it is
	// told once that the change was set aside.
	if strings.Contains(strings.Join(f.Tracker.Calls, " "), "block") || len(f.Tracker.NoteRecords) != 1 ||
		!strings.Contains(f.Tracker.NoteRecords[0], "set this change aside") {
		t.Fatalf("tracker calls %v, notes %q; want one note saying the change was set aside", f.Tracker.Calls, f.Tracker.NoteRecords)
	}
	// Nothing is owed any longer, so the next recovery goes on past the entry and
	// writes nothing again.
	if again, err := f.Recover(); err != nil || again.Entry.EntryID != "" || len(f.Tracker.Calls) != 1 {
		t.Fatalf("Recover() again = %#v, %v, tracker calls %v; want the entry passed over", again, err, f.Tracker.Calls)
	}
}
