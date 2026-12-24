package orchestrator

// A restart that cuts off the reading of the target's protection rules while
// an approved change is being admitted to the merge queue. The reading did not
// fail, it was not let finish, so nothing is held: the run is paused at its
// promotion with its item untouched, and the next reading, when the run is
// taken up, admits the change. A run an older build left with its item blocked
// by that hold is continued all the same, on a continuation the development
// manager recorded, because the blocker on its item is its own.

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
	reads    int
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
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, approveVerdict, approveVerdict)
	r.pipeline, r.runs = newPublishingPipeline(t, repository, r.tracker, provider, forge, []string{"test -f feature.txt"})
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
	// Admission is made before the run's record moves to its integrating phase,
	// so the stop is recorded at the phase the record is at, which a take-up
	// continues from.
	if !paused.Paused || paused.RedeployStop == nil || paused.MergeQueue != nil {
		t.Fatalf("Run() = %#v, want the run paused for the restart with nothing admitted", paused)
	}
	return paused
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

	// The session that comes back takes the run up and reads again.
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
