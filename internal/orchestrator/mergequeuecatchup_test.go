package orchestrator

// A change the harness's merge queue hands back only because the target moved
// under it gets one of its run's attempts to catch up, end to end through a real
// run, a real queue, and a real run store: the run is put back live rather
// than stopped, a new developer session reconciles the conflict on top of the target,
// the change is checked and reviewed again and rejoins the queue by itself,
// and no repair attempt or fresh run is spent. A fourth conflict, or a
// catch-up whose result fails its checks with no repair attempts left, stops
// the run for the development manager as before, saying why.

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
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const conflictFree = "test -f feature.txt && ! grep -q '<<<<<<<' feature.txt"

// newCatchUpRun is a queue run whose developer writes feature.txt on its
// first attempt and, on every later one, does what resolve says to the
// worktree it is handed. Its checks refuse a feature.txt still holding
// conflict markers.
func newCatchUpRun(t *testing.T, resolve func(dir string) error) (*queueRun, *orchestratortest.Backend) {
	t.Helper()
	return newCatchUpRunWithVerdicts(t, resolve, approveVerdict)
}

// newCatchUpRunWithVerdicts is newCatchUpRun with the reviews' verdicts given,
// in the order the reviews are asked, the last repeating.
func newCatchUpRunWithVerdicts(t *testing.T, resolve func(dir string) error, verdicts ...string) (*queueRun, *orchestratortest.Backend) {
	t.Helper()
	return newCatchUpRunWriting(t, func(dir string) error {
		return os.WriteFile(filepath.Join(dir, "feature.txt"), []byte("implemented\n"), 0o600)
	}, resolve, verdicts...)
}

// newCatchUpRunWriting is newCatchUpRunWithVerdicts with the first attempt's
// work given too.
func newCatchUpRunWriting(t *testing.T, first, resolve func(dir string) error, verdicts ...string) (*queueRun, *orchestratortest.Backend) {
	t.Helper()
	repository := pipelineRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Add the feature", Status: "open"}}
	attempts := 0
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		attempts++
		if attempts == 1 {
			return first(request.WorkingDirectory)
		}
		return resolve(request.WorkingDirectory)
	}, verdicts...)
	pipeline, runs := newAutomaticPipeline(t, repository, tracker, provider, []string{conflictFree})
	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	pipeline.MergeQueue = queue
	pipeline.Config.Execution.MergeQueue = true
	return &queueRun{repository: repository, tracker: tracker, pipeline: pipeline, runs: runs, queue: queue}, provider
}

// catchUpDriver is the queue's driver with the hand-back wired as the product
// wires it: able to give a run its catch-up.
func (r *queueRun) catchUpDriver() MergeQueueDriver {
	driver := r.driver()
	checkouts, _ := r.pipeline.Worktrees.(MergeQueueCatchUpCheckouts)
	driver.Promoter.Repair = MergeQueueRunHandback{
		Store: r.runs, Tracker: r.tracker,
		CatchUp: r.runs, Capacity: r.pipeline.Config.Execution.MaxConcurrentDevelopers,
		Checkouts: checkouts,
	}
	return driver
}

func (r *queueRun) catchUpPass(t *testing.T, key runstate.MergeQueueKey) runstate.MergeQueuePass {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return r.catchUpDriver().Pass(ctx, key)
}

// conflictOnTarget lands on the target its own feature.txt, which the queued
// change also adds, so the queued head no longer merges onto it.
func conflictOnTarget(t *testing.T, repository, content string) {
	t.Helper()
	writeQueueFile(t, repository, "feature.txt", content)
	runPipelineGit(t, repository, "add", "feature.txt")
	runPipelineGit(t, repository, "commit", "-m", "the target's own feature.txt")
}

// resolveBothSides is a developer that keeps both answers.
func resolveBothSides(dir string) error {
	return os.WriteFile(filepath.Join(dir, "feature.txt"), []byte("implemented\nsomething else\n"), 0o600)
}

func TestAChangeHandedBackOnlyBecauseTheTargetMovedCatchesUpAndRejoinsTheQueue(t *testing.T) {
	t.Parallel()

	r, provider := newCatchUpRun(t, resolveBothSides)
	admitted := r.run(t)
	if admitted.MergeQueue == nil {
		t.Fatalf("Run() = %#v, want the approved change admitted to the queue", admitted)
	}
	key := admitted.MergeQueue.Key()
	conflictOnTarget(t, r.repository, "something else\n")

	pass := r.catchUpPass(t, key)
	if pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the conflicting change handed back", pass)
	}
	put, err := r.runs.Load(admitted.RunID)
	if err != nil {
		t.Fatal(err)
	}
	// Put back live for its catch-up, not stopped: nothing for the development
	// manager to decide, the item still in progress, and nothing charged.
	if put.Status != runstate.StatusRunning || put.Phase != runstate.PhaseDeveloping || strings.TrimSpace(put.Blocker) != "" {
		t.Fatalf("run = status %q, phase %q, blocker %q; want it live at its developer attempt", put.Status, put.Phase, put.Blocker)
	}
	if put.Reconciliation == nil || put.ReplayConflict == nil || !put.ReplayConflict.Reconciliation || put.RepairAttempts != 0 {
		t.Fatalf("run = reconciliation %#v, conflict %#v, repair attempts %d; want the conflict recorded as its one free attempt", put.Reconciliation, put.ReplayConflict, put.RepairAttempts)
	}
	if !catchUpNotTakenUp(put) || !owedUpdateContinuation(put) || !put.CatchingUpWithMergeQueueTarget() {
		t.Fatal("the run put back is not one the reconciling sweep hosts")
	}
	if record := r.tracker.Record(); record.Blocked || !strings.Contains(record.Notes, "gets one of its 3 attempts to bring the change up to date") || !strings.Contains(record.Notes, "not a repair attempt and not a fresh run") {
		t.Fatalf("blocked = %t, notes:\n%s\nwant the item told, not blocked", record.Blocked, record.Notes)
	}
	// Giving the same hand-back again (a later pass, after a note that failed)
	// changes nothing and writes the note once.
	landing, _, err := r.queue.Landing(key, admitted.MergeQueue.EntryID)
	if err != nil || landing.Handback == nil {
		t.Fatalf("landing = %#v, %v", landing, err)
	}
	entry, _, err := r.catchUpDriver().Promoter.entry(key, admitted.MergeQueue.EntryID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.catchUpDriver().Promoter.Repair.HandBack(context.Background(), entry, *landing.Handback); err != nil {
		t.Fatalf("HandBack() again error = %v", err)
	}
	if notes := r.tracker.Record().Notes; strings.Count(notes, "gets one of its 3 attempts to bring the change up to date") != 1 {
		t.Fatalf("notes:\n%s\nwant the catch-up said once", notes)
	}

	// What the sweep's ContinueUpdates does for it.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rejoined, err := r.pipeline.Continue(ctx, "yoyodyne-task", admitted.RunID)
	if err != nil {
		t.Fatalf("Continue() error = %v", err)
	}
	if rejoined.Status != runstate.StatusSucceeded || rejoined.MergeQueue == nil || rejoined.MergeQueue.EntryID == admitted.MergeQueue.EntryID {
		t.Fatalf("Continue() = %#v, want the reconciled change admitted to the queue again", rejoined)
	}
	if provider.DeveloperAttempts != 2 || rejoined.RepairAttempts != 0 {
		t.Fatalf("developer attempts = %d, repair attempts = %d; want one catch-up attempt charged to nothing", provider.DeveloperAttempts, rejoined.RepairAttempts)
	}
	runs, err := r.runs.Recorded()
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %d, %v; want the same run, no fresh one", len(runs), err)
	}

	// And the queue lands it, on the target as it now stands.
	if pass := r.catchUpPass(t, key); pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want the reconciled change landed", pass)
	}
	if got := readQueueFile(t, r.repository, "feature.txt"); got != "implemented\nsomething else\n" {
		t.Fatalf("feature.txt on the target = %q, want the reconciled change", got)
	}
	if !r.tracker.Closed {
		t.Fatal("the item was not closed when the reconciled change landed")
	}
}

// settleRunsAround puts one stopped run older than the given one in the store,
// and a full tail of stopped runs newer than both, each with a real checkout.
func (r *queueRun) settleRunsAround(t *testing.T, queued runstate.State) (*gitworktree.Manager, runstate.State) {
	t.Helper()
	worktrees, ok := r.pipeline.Worktrees.(*gitworktree.Manager)
	if !ok {
		t.Fatalf("worktrees = %T, want the real manager", r.pipeline.Worktrees)
	}
	settle := func(index int, at time.Time) runstate.State {
		state := settledRunWithCheckout(t, worktrees, r.runs, index)
		state.StartedAt, state.UpdatedAt, state.CompletedAt = at, at, &at
		if err := r.runs.Save(state); err != nil {
			t.Fatalf("Save() run %d error = %v", index, err)
		}
		return state
	}
	older := settle(1, queued.CompletedAt.Add(-time.Hour))
	for index := 2; index < settledWorktreeTail+2; index++ {
		settle(index, queued.CompletedAt.Add(time.Duration(index)*time.Minute))
	}
	return worktrees, older
}

// A change handed back after its work item closed leaves its run's record
// reading as still waiting on the queue. The queue has finished with it, so its
// checkout is swept past the tail like any other finished run's.
func TestTheSweepTakesTheCheckoutOfARunHandedBackOntoAClosedItem(t *testing.T) {
	t.Parallel()

	r, admitted := handBackWithItemReading(t, "closed")
	handed := loadRun(t, r.runs, admitted.RunID)
	if !handed.AwaitingMergeQueue() {
		t.Fatalf("run = status %q; want its record still reading as waiting on the queue", handed.Status)
	}
	worktrees, older := r.settleRunsAround(t, handed)
	convergence, err := (Reconciler{Tracker: r.tracker, Worktrees: worktrees, Store: r.runs, MergeQueues: r.queue}).Converge(context.Background())
	if err != nil {
		t.Fatalf("Converge() error = %v", err)
	}
	removed := map[string]bool{}
	for _, sweep := range convergence.Worktrees {
		removed[sweep.RunID] = sweep.Removed
	}
	if len(removed) != 2 || !removed[admitted.RunID] || !removed[older.RunID] {
		t.Fatalf("worktree sweeps = %#v, want the handed-back run and the older stopped run retired", convergence.Worktrees)
	}
	if swept := loadRun(t, r.runs, admitted.RunID); !swept.WorktreeRemoved || swept.BranchRemoved {
		t.Fatalf("handed-back run = worktree removed %t, branch removed %t; want the checkout gone and the unlanded branch kept", swept.WorktreeRemoved, swept.BranchRemoved)
	}
	branchSwept := false
	for _, sweep := range convergence.Branches {
		branchSwept = branchSwept || sweep.RunID == admitted.RunID && sweep.Kept != ""
	}
	if !branchSwept {
		t.Fatalf("branch sweeps = %#v, want the handed-back run's branch judged like any other", convergence.Branches)
	}
}

// queueLandings answers every landing with one record or one error.
type queueLandings struct {
	ReconcileMergeQueues
	landing runstate.MergeQueueLanding
	found   bool
	err     error
}

func (q queueLandings) Landing(runstate.MergeQueueKey, string) (runstate.MergeQueueLanding, bool, error) {
	return q.landing, q.found, q.err
}

func TestOnlyAFinishedHandBackEndsTheKeepingOfAQueuedRunsCheckout(t *testing.T) {
	t.Parallel()

	at := baseTime
	handback := func(h runstate.MergeQueueHandback) ReconcileMergeQueues {
		return queueLandings{found: true, landing: runstate.MergeQueueLanding{Handback: &h}}
	}
	waiting := runstate.State{Status: runstate.StatusSucceeded, MergeQueue: &runstate.MergeQueueAdmissionRecord{EntryID: "entry"}}
	for name, test := range map[string]struct {
		queues ReconcileMergeQueues
		kept   bool
	}{
		"no queue to read":             {nil, true},
		"queue cannot be read":         {queueLandings{err: errors.New("unreadable")}, true},
		"nothing recorded yet":         {queueLandings{}, true},
		"landing under way":            {queueLandings{found: true}, true},
		"hand-back still owed":         {handback(runstate.MergeQueueHandback{}), true},
		"set aside":                    {handback(runstate.MergeQueueHandback{SetAside: "kept", SetAsideAt: &at}), true},
		"passed over":                  {queueLandings{found: true, landing: runstate.MergeQueueLanding{PassedOver: &runstate.MergeQueuePassedOver{}}}, true},
		"released to the other mode":   {handback(runstate.MergeQueueHandback{HandedBackAt: &at, TransferTo: "forge"}), true},
		"hand-back given and finished": {handback(runstate.MergeQueueHandback{HandedBackAt: &at}), false},
	} {
		if kept := (Reconciler{MergeQueues: test.queues}).awaitsItsArtifacts(waiting); kept != test.kept {
			t.Errorf("%s: kept = %t, want %t", name, kept, test.kept)
		}
	}
}

// The maintenance sweep keeps the checkout and branch of a run whose approved
// change waits in the merge queue, however many newer runs have ended since, so
// a change handed back over a conflict is brought up to date in the checkout it
// always had. Once the change has landed, both are removed.
func TestTheSweepKeepsAQueuedRunsCheckoutUntilItsChangeLands(t *testing.T) {
	t.Parallel()

	r, provider := newCatchUpRun(t, resolveBothSides)
	admitted := r.run(t)
	if admitted.MergeQueue == nil {
		t.Fatalf("Run() = %#v, want the approved change admitted to the queue", admitted)
	}
	key := admitted.MergeQueue.Key()
	queued := loadRun(t, r.runs, admitted.RunID)
	worktrees, older := r.settleRunsAround(t, queued)

	// Two runs sit past the tail and only the stopped one is swept.
	reconciler := Reconciler{Tracker: r.tracker, Worktrees: worktrees, Store: r.runs, MergeQueues: r.queue}
	convergence, err := reconciler.Converge(context.Background())
	if err != nil {
		t.Fatalf("Converge() error = %v", err)
	}
	if len(convergence.Worktrees) != 1 || convergence.Worktrees[0].RunID != older.RunID || !convergence.Worktrees[0].Removed {
		t.Fatalf("worktree sweeps = %#v, want only the older stopped run %s retired", convergence.Worktrees, older.RunID)
	}
	for _, sweep := range convergence.Branches {
		if sweep.RunID == admitted.RunID {
			t.Fatalf("branch sweep = %#v, want the queued run's branch left alone", sweep)
		}
	}
	// A run admitted after the sweep listed it is kept on its record as read
	// again under its lease.
	listed := queued
	listed.MergeQueue = nil
	if sweep, swept := reconciler.sweepWorktree(context.Background(), listed); swept {
		t.Fatalf("worktree sweep from an old listing = %#v, want the queued run left alone", sweep)
	}
	if kept := loadRun(t, r.runs, admitted.RunID); kept.WorktreeRemoved || kept.BranchRemoved {
		t.Fatalf("queued run = worktree removed %t, branch removed %t; want both kept", kept.WorktreeRemoved, kept.BranchRemoved)
	}
	if _, err := os.Stat(queued.WorktreePath); err != nil {
		t.Fatalf("queued run's checkout: %v, want it standing", err)
	}

	// The target moves, and the run gets its catch-up in that checkout. Nothing
	// here can rebuild a missing one, so the attempt rests on the sweep alone.
	conflictOnTarget(t, r.repository, "something else\n")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	driver := r.catchUpDriver()
	repair := driver.Promoter.Repair.(MergeQueueRunHandback)
	repair.Checkouts = nil
	driver.Promoter.Repair = repair
	if pass := driver.Pass(ctx, key); pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the conflicting change handed back", pass)
	}
	if put := loadRun(t, r.runs, admitted.RunID); !catchUpNotTakenUp(put) || put.Blocker != "" || put.RepairAttempts != 0 {
		t.Fatalf("run = status %q, phase %q, blocker %q, repair attempts %d; want it live for its catch-up", put.Status, put.Phase, put.Blocker, put.RepairAttempts)
	}
	rejoined, err := r.pipeline.Continue(ctx, "yoyodyne-task", admitted.RunID)
	if err != nil {
		t.Fatalf("Continue() error = %v", err)
	}
	if rejoined.MergeQueue == nil || rejoined.MergeQueue.EntryID == admitted.MergeQueue.EntryID || provider.DeveloperAttempts != 2 {
		t.Fatalf("Continue() = %#v after %d developer attempts, want the reconciled change admitted again", rejoined, provider.DeveloperAttempts)
	}

	// Landed, it is cleaned up as any landed run is.
	if pass := r.catchUpPass(t, key); pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want the reconciled change landed", pass)
	}
	if _, err := reconciler.Reconcile(ctx); err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}
	if _, err := reconciler.Converge(ctx); err != nil {
		t.Fatalf("Converge() after the landing error = %v", err)
	}
	if landed := loadRun(t, r.runs, admitted.RunID); !landed.WorktreeRemoved || !landed.BranchRemoved {
		t.Fatalf("landed run = worktree removed %t, branch removed %t; want both removed", landed.WorktreeRemoved, landed.BranchRemoved)
	}
	if _, err := os.Stat(queued.WorktreePath); !os.IsNotExist(err) {
		t.Fatalf("landed run's checkout: %v, want it gone", err)
	}
}

// clearCheckout does to a queued run what a removal by hand, or by a build whose
// sweep did not keep it, does: its checkout is removed and its record
// says so. With deleteBranch the branch goes too, and the record says that.
func (r *queueRun) clearCheckout(t *testing.T, runID string, deleteBranch bool) runstate.State {
	t.Helper()
	state, err := r.runs.Load(runID)
	if err != nil {
		t.Fatal(err)
	}
	runPipelineGit(t, r.repository, "worktree", "remove", "--force", state.WorktreePath)
	swept := time.Now().UTC()
	state.WorktreeRemoved = true
	state.WorktreeSweptAt = &swept
	if deleteBranch {
		runPipelineGit(t, r.repository, "branch", "-D", state.Branch)
		state.BranchRemoved = true
		state.BranchSweptAt = &swept
	}
	if err := r.runs.Save(state); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(state.WorktreePath); !os.IsNotExist(err) {
		t.Fatalf("checkout %s still there after clearing: %v", state.WorktreePath, err)
	}
	return state
}

func TestAHandedBackChangeWhoseCheckoutWasClearedCatchesUpFromItsKeptBranch(t *testing.T) {
	t.Parallel()

	r, provider := newCatchUpRun(t, resolveBothSides)
	admitted := r.run(t)
	if admitted.MergeQueue == nil {
		t.Fatalf("Run() = %#v, want the approved change admitted to the queue", admitted)
	}
	key := admitted.MergeQueue.Key()
	cleared := r.clearCheckout(t, admitted.RunID, false)
	conflictOnTarget(t, r.repository, "something else\n")

	if pass := r.catchUpPass(t, key); pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the conflicting change handed back", pass)
	}
	put, err := r.runs.Load(admitted.RunID)
	if err != nil {
		t.Fatal(err)
	}
	// The checkout is rebuilt at the path the run records, on its branch at the
	// approved head, and the record says it is there again.
	if put.WorktreeRemoved || put.WorktreeSweptAt != nil {
		t.Fatalf("worktree removed = %t, swept at %v; want the record to say the checkout is back", put.WorktreeRemoved, put.WorktreeSweptAt)
	}
	head, err := attemptPipelineGit(cleared.WorktreePath, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("read the rebuilt checkout's head: %v: %s", err, head)
	}
	if got := strings.TrimSpace(head); got != cleared.HarnessCommit {
		t.Fatalf("rebuilt checkout is at %s, want the approved head %s", got, cleared.HarnessCommit)
	}
	// And the catch-up is given exactly as for a run whose checkout was there.
	if put.Status != runstate.StatusRunning || put.Phase != runstate.PhaseDeveloping || strings.TrimSpace(put.Blocker) != "" {
		t.Fatalf("run = status %q, phase %q, blocker %q; want it live at its developer attempt", put.Status, put.Phase, put.Blocker)
	}
	if put.Reconciliation == nil || put.RepairAttempts != 0 || !catchUpNotTakenUp(put) || !owedUpdateContinuation(put) {
		t.Fatalf("run = reconciliation %#v, repair attempts %d; want its one free catch-up, owed to the sweep", put.Reconciliation, put.RepairAttempts)
	}
	if record := r.tracker.Record(); record.Blocked || !strings.Contains(record.Notes, "gets one of its 3 attempts to bring the change up to date") {
		t.Fatalf("blocked = %t, notes:\n%s\nwant the item told, not blocked", record.Blocked, record.Notes)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rejoined, err := r.pipeline.Continue(ctx, "yoyodyne-task", admitted.RunID)
	if err != nil {
		t.Fatalf("Continue() error = %v", err)
	}
	if rejoined.Status != runstate.StatusSucceeded || rejoined.MergeQueue == nil || rejoined.MergeQueue.EntryID == admitted.MergeQueue.EntryID {
		t.Fatalf("Continue() = %#v, want the reconciled change admitted to the queue again", rejoined)
	}
	if provider.DeveloperAttempts != 2 || rejoined.RepairAttempts != 0 {
		t.Fatalf("developer attempts = %d, repair attempts = %d; want one catch-up attempt charged to nothing", provider.DeveloperAttempts, rejoined.RepairAttempts)
	}
	if runs, err := r.runs.Recorded(); err != nil || len(runs) != 1 {
		t.Fatalf("runs = %d, %v; want the same run, no fresh one", len(runs), err)
	}
	if pass := r.catchUpPass(t, key); pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want the reconciled change landed", pass)
	}
	if got := readQueueFile(t, r.repository, "feature.txt"); got != "implemented\nsomething else\n" {
		t.Fatalf("feature.txt on the target = %q, want the reconciled change", got)
	}
}

func TestACatchUpRefusalForAClearedCheckoutNamesWhatIsMissing(t *testing.T) {
	t.Parallel()

	ready := runstate.State{
		Status: runstate.StatusSucceeded, Branch: "yoyodyne/item/run", WorktreePath: "/worktrees/item",
		WorktreeRemoved: true, HarnessCommit: strings.Repeat("a", 40), BaseCommit: strings.Repeat("b", 40),
		TargetBranch: "main", ProviderSessionID: "session",
	}
	handback := runstate.MergeQueueHandback{Conflict: &runstate.MergeQueueConflict{}, ApprovedHead: ready.HarnessCommit}
	for _, test := range []struct {
		name        string
		change      func(*runstate.State, *runstate.MergeQueueHandback)
		rebuildable bool
		want        string
	}{
		{name: "rebuildable", rebuildable: true},
		{name: "nothing to rebuild with", want: "the run's worktree is gone"},
		{name: "no branch", rebuildable: true, change: func(s *runstate.State, _ *runstate.MergeQueueHandback) { s.BranchRemoved = true }, want: "and so is the branch it would be rebuilt from"},
		{name: "no head", rebuildable: true, change: func(s *runstate.State, h *runstate.MergeQueueHandback) { s.HarnessCommit = ""; h.ApprovedHead = "" }, want: "records no approved head"},
		{name: "another head", rebuildable: true, change: func(_ *runstate.State, h *runstate.MergeQueueHandback) { h.ApprovedHead = strings.Repeat("c", 40) }, want: "is not the approved head the queue held"},
		{name: "captured work", rebuildable: true, change: func(s *runstate.State, _ *runstate.MergeQueueHandback) {
			s.PreservedWorkRef = "refs/yoyodyne/preserved/run"
		}, want: "kept uncommitted work on refs/yoyodyne/preserved/run"},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, back := ready, handback
			if test.change != nil {
				test.change(&state, &back)
			}
			got := catchUpRefusal(state, back, test.rebuildable)
			if test.want == "" && got != "" || !strings.Contains(got, test.want) {
				t.Fatalf("catchUpRefusal() = %q, want %q", got, test.want)
			}
		})
	}
}
