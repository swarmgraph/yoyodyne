package orchestrator

// A restart that cuts off the reading of the target's protection rules while
// an approved change is being admitted to the merge queue. The reading did not
// fail, it was not let finish, so nothing is held: the run is paused at its
// promotion with its item untouched, and the next reading, when the run is
// taken up, admits the change. A run an older build left with its item blocked
// by that hold is continued all the same, on a continuation the development
// manager recorded, because the blocker on its item is its own.
//
// Admission is the run's promotion step, so the stop is recorded at the
// integrating phase: the run taken up goes straight back to the queue, with no
// check or review run again, and finishing its merge is accepted.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// cutOffForgeQueue answers the protection of a protected target that needs no
// forge merge queue, after asking read whether this reading comes back.
type cutOffForgeQueue struct {
	*orchestratortest.Forge
	read func() error
}

func (f cutOffForgeQueue) QueueCapabilities(_ context.Context, branch string) (publish.QueueCapabilities, error) {
	if err := f.read(); err != nil {
		return publish.QueueCapabilities{}, err
	}
	return publish.QueueCapabilities{Forge: "github", TargetBranch: branch, ObservedAt: time.Now(), Protected: true, ProtectedBy: "a ruleset"}, nil
}

// cutOffReadingRun is a published run with the merge queue on whose first
// reading of main's protection is cut off by a restart: stop is called with a
// restart's cause, and the reading returns the error the killed command would.
type cutOffReadingRun struct {
	tracker  *orchestratortest.Tracker
	pipeline Pipeline
	runs     *runstate.Store
	queue    *runstate.MergeQueueStore
	reports  *fakeReports
	provider *orchestratortest.Backend
	// checked counts the runs of the configured check, one line each.
	checked string
	reads   int
}

func newCutOffReadingRun(t *testing.T, stop context.CancelCauseFunc) *cutOffReadingRun {
	t.Helper()
	repository, remote := publishedRepository(t)
	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	r := &cutOffReadingRun{
		tracker: &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}},
		queue:   queue, reports: &fakeReports{},
	}
	forge := cutOffForgeQueue{Forge: &orchestratortest.Forge{Remote: remote}, read: func() error {
		r.reads++
		if r.reads > 1 {
			return nil
		}
		stop(RedeployDrain{At: time.Date(2026, 12, 23, 20, 6, 0, 0, time.UTC), Bound: 15 * time.Minute, SessionID: "watch-before"})
		return errors.New("gh api repos/o/r/rules/branches/main: signal: killed")
	}}
	r.provider = orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, approveVerdict, approveVerdict)
	r.checked = filepath.Join(t.TempDir(), "checked")
	r.pipeline, r.runs = newPublishingPipeline(t, repository, r.tracker, r.provider, forge, []string{"test -f feature.txt && echo ran >> '" + r.checked + "'"})
	r.pipeline.MergeQueue = queue
	r.pipeline.Reports = r.reports
	r.pipeline.Config.Execution.MergeQueue = true
	return r
}

// pauseOnCutReading runs the item until the restart cuts its reading off.
func (r *cutOffReadingRun) pauseOnCutReading(t *testing.T, ctx context.Context) Outcome {
	t.Helper()
	paused, err := r.pipeline.Run(ctx, r.tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v, want the cut-off reading to pause the run for the restart", err)
	}
	if !paused.Paused || paused.RedeployStop == nil || paused.MergeQueue != nil {
		t.Fatalf("Run() = %#v, want the run paused for the restart with nothing admitted", paused)
	}
	// Admission moves the run's record to its integrating phase before it reads
	// the protection, so the stop is recorded there, at the promotion.
	stopped, err := r.runs.Load(paused.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Phase != runstate.PhaseIntegrating || stopped.RedeployStop == nil || stopped.RedeployStop.Phase != runstate.PhaseIntegrating {
		t.Fatalf("run phase = %q, stop = %#v; want the run stopped at its integrating phase", stopped.Phase, stopped.RedeployStop)
	}
	if !redeployStoppedAtPromotion(stopped) {
		t.Fatalf("run = %#v, want it read as stopped at its promotion", stopped)
	}
	if step, ok := resumeFrom(stopped); !ok || step != ResumeAtPromotion {
		t.Fatalf("resumeFrom() = %q, %t; want the run taken up at its promotion", step, ok)
	}
	return paused
}

// invocations is how many provider sessions and check runs the run has had.
func (r *cutOffReadingRun) invocations(t *testing.T) (int, int) {
	t.Helper()
	checked, err := os.ReadFile(r.checked)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return len(r.provider.RequestsMade()), strings.Count(string(checked), "ran")
}

// takenUpWithoutRepeating fails unless the run went on from its promotion with
// no provider session and no check run since the counts given.
func (r *cutOffReadingRun) takenUpWithoutRepeating(t *testing.T, sessions, checks int) {
	t.Helper()
	nowSessions, nowChecks := r.invocations(t)
	if nowSessions != sessions || nowChecks != checks {
		t.Fatalf("after the take-up: %d provider sessions and %d check runs, want %d and %d; the run went back through its checks or review rather than straight to the queue",
			nowSessions, nowChecks, sessions, checks)
	}
}

func TestAReadingOfTheProtectionCutOffByARestartHoldsNothingAndTheNextReadingAdmitsTheChange(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	r := newCutOffReadingRun(t, stop)
	paused := r.pauseOnCutReading(t, ctx)

	if r.tracker.Blocked || r.tracker.Item.Status != "in_progress" {
		t.Fatalf("item blocked = %t, status = %q; want the item left claimed, because a reading the restart cut off is no hold", r.tracker.Blocked, r.tracker.Item.Status)
	}
	if len(r.reports.appended) != 0 {
		t.Fatalf("reports = %#v, want none: nothing is held", r.reports.appended)
	}
	if _, found, err := r.queue.Refusal(mainQueueKey); err != nil || found {
		t.Fatalf("Refusal() found = %t, %v; want no refusal recorded beside the queue", found, err)
	}
	stopped, err := r.runs.Load(paused.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Blocker != "" || stopped.IntegrationStop != nil || stopped.BlockedBeforeRestart() || !stoppedForRedeployIsResumable(stopped) {
		t.Fatalf("run = blocker %q, integration stop %#v; want it stopped for the restart, resumable, with nothing blocking it", stopped.Blocker, stopped.IntegrationStop)
	}

	// The session that comes back takes the run up at its promotion and reads
	// again, with nothing checked or reviewed again.
	sessions, checks := r.invocations(t)
	if sessions != 2 || checks != 1 {
		t.Fatalf("before the restart: %d provider sessions and %d check runs, want a developer and a reviewer session and one check run", sessions, checks)
	}
	admitted, err := r.pipeline.Run(context.Background(), r.tracker.Item.ID)
	if err != nil {
		t.Fatalf("taken up Run() error = %v", err)
	}
	if admitted.RunID != paused.RunID || admitted.MergeQueue == nil || r.reads != 2 {
		t.Fatalf("taken up Run() = %#v after %d readings; want run %s admitted to the queue at the second reading", admitted, r.reads, paused.RunID)
	}
	if entries, err := r.queue.Entries(mainQueueKey); err != nil || len(entries) != 1 || entries[0].RunID != paused.RunID {
		t.Fatalf("entries = %#v, %v; want the change admitted", entries, err)
	}
	r.takenUpWithoutRepeating(t, sessions, checks)
}

// The development manager asks for the merge of a run stopped during its
// admission to be finished. The request is accepted on the run's record, and
// the take-up after the restart answers it: the change is admitted to the queue
// at the next reading, with nothing checked or reviewed again, and the request
// is marked taken up.
func TestFinishingTheMergeIsAcceptedForARunARestartStoppedDuringAdmission(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	r := newCutOffReadingRun(t, stop)
	paused := r.pauseOnCutReading(t, ctx)

	stopped, err := r.runs.Load(paused.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if err := RecoveryFinishable(stopped); err != nil {
		t.Fatalf("RecoveryFinishable() = %v, want finishing the merge accepted for a run stopped at its promotion", err)
	}
	stopped.RecoveryContinuation = &runstate.RecoveryContinuation{RequestID: "dm-1621-0001", Action: runstate.RecoverFinishMerge, Reason: "finish the approved change's merge", RequestedAt: time.Now()}
	if err := r.runs.Save(stopped); err != nil {
		t.Fatal(err)
	}
	sessions, checks := r.invocations(t)

	admitted, err := r.pipeline.Run(context.Background(), r.tracker.Item.ID)
	if err != nil {
		t.Fatalf("taken up Run() error = %v", err)
	}
	if admitted.RunID != paused.RunID || admitted.MergeQueue == nil {
		t.Fatalf("taken up Run() = %#v, want run %s admitted to the queue", admitted, paused.RunID)
	}
	r.takenUpWithoutRepeating(t, sessions, checks)
	settled, err := r.runs.Load(paused.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if asked := settled.RecoveryContinuation; asked == nil || asked.TakenUpAt == nil || asked.Refused != "" {
		t.Fatalf("request = %#v, want the development manager's request to finish the merge taken up", asked)
	}
}

// Finishing the merge of a run still in flight is accepted only where a
// restart stopped it at its promotion: a run a restart stopped at its review
// still has its checks and review to earn, and is continued instead.
func TestFinishingTheMergeIsRefusedForARunARestartStoppedAtItsReview(t *testing.T) {
	t.Parallel()
	state := runstate.State{
		RunID: "run-review", WorkItemID: "yoyodyne-task", Status: runstate.StatusRunning, Phase: runstate.PhaseReviewing,
		ReviewDecision: runstate.ReviewApprove, ReviewSessionID: "reviewer-session", ProviderSessionID: "developer-session",
		TargetBranch: "main", WorktreePath: "/tmp/worktree", Branch: "yoyodyne/task", BaseCommit: "abc",
		RedeployStop: &runstate.RedeployStop{Phase: runstate.PhaseReviewing, At: time.Now()},
	}
	if err := RecoveryFinishable(state); err == nil {
		t.Fatal("RecoveryFinishable() = nil, want a run stopped at its review refused")
	}
	state.Phase, state.RedeployStop.Phase = runstate.PhaseIntegrating, runstate.PhaseIntegrating
	if err := RecoveryFinishable(state); err != nil {
		t.Fatalf("RecoveryFinishable() = %v, want the same run stopped at its promotion accepted", err)
	}
}

// A run left stopped by a restart, with its item blocked by its own hold, as a
// build before this one left run-21769202: the continuation the development
// manager recorded takes it up, and so does `yoyo run` on the item with no
// request recorded, which is Pipeline.Run; either claims the item again and
// admits the change at that reading.
func TestARecordedContinueTakesUpARunWhoseOwnHoldBlockedItsItemBeforeARestart(t *testing.T) {
	t.Parallel()
	takeUpHeldRun(t, true)
}

func TestYoyoRunTakesUpARunWhoseOwnHoldBlockedItsItemBeforeARestart(t *testing.T) {
	t.Parallel()
	takeUpHeldRun(t, false)
}

func takeUpHeldRun(t *testing.T, asked bool) {
	t.Helper()
	ctx, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	r := newCutOffReadingRun(t, stop)
	paused := r.pauseOnCutReading(t, ctx)

	held, err := r.runs.Load(paused.RunID)
	if err != nil {
		t.Fatal(err)
	}
	says := "The merge queue is switched on (execution.merge_queue), and this approved change is held rather than admitted to the queue for main: The protection of main could not be read."
	held.Blocker = runstate.RecordBlocker(says)
	if asked {
		held.RecoveryContinuation = &runstate.RecoveryContinuation{RequestID: "dm-1220-0001", Action: runstate.RecoverContinue, Reason: "continue the approved change", RequestedAt: time.Now()}
	}
	if err := r.runs.Save(held); err != nil {
		t.Fatal(err)
	}
	if _, err := r.tracker.Block(context.Background(), held.WorkItemID, says); err != nil {
		t.Fatal(err)
	}
	r.tracker.Item.Status = "blocked"
	if stored, err := r.runs.Load(paused.RunID); err != nil || !stored.BlockedBeforeRestart() || recoveryContinuationDue(stored) != asked {
		t.Fatalf("run = %#v, %v; want it blocked before the restart, with a continuation due only where one was asked for", stored, err)
	}

	admitted, err := r.pipeline.Run(context.Background(), r.tracker.Item.ID)
	if err != nil {
		t.Fatalf("continued Run() error = %v, want the run's own hold no reason to refuse it", err)
	}
	if admitted.RunID != paused.RunID || admitted.MergeQueue == nil {
		t.Fatalf("continued Run() = %#v, want run %s admitted to the queue", admitted, paused.RunID)
	}
	if !strings.Contains(r.tracker.Notes, "blocked this item as it was ending") {
		t.Fatalf("notes = %q, want the item told why it was claimed again", r.tracker.Notes)
	}
	settled, err := r.runs.Load(paused.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if settled.Blocker != "" {
		t.Fatalf("run blocker = %q, want it gone once the run went on", settled.Blocker)
	}
	if asked && (settled.RecoveryContinuation == nil || settled.RecoveryContinuation.TakenUpAt == nil) {
		t.Fatalf("continuation = %#v, want the development manager's request taken up", settled.RecoveryContinuation)
	}
}
