package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// busyStoreBD stands in for bd over a store so busy that a listing of every
// work item runs past its limit. It answers a `bd show` of any number of the
// items it holds, a `bd list` narrowed to named items (how beads.Client.ShowMany
// reads several, which holds the store about as long as a read of one), and a
// note appended to one, and keeps every command it was
// given so a test can say which reads a sweep made. It also closes an item, the
// one write settling a merge makes besides notes.
type busyStoreBD struct {
	mu       sync.Mutex
	items    map[string]beads.WorkItem
	commands [][]string
}

func (b *busyStoreBD) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.commands = append(b.commands, append([]string(nil), command.Args...))
	if named := readAheadIDs(command.Args); named != nil {
		result, err := b.answer(named)
		if result.Status != execution.ProcessSucceeded {
			result = execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "[]"}
		}
		return result, err
	}
	switch command.Args[0] {
	case "list", "ready", "export":
		return execution.ProcessResult{Status: execution.ProcessTimedOut, ExitCode: -1, Stderr: "stopped at its limit"}, nil
	case "update":
		item, held := b.items[command.Args[1]]
		note, appends := strings.CutPrefix(command.Args[2], "--append-notes=")
		if !held || !appends {
			break
		}
		item.Notes = strings.TrimPrefix(item.Notes+"\n\n"+note, "\n\n")
		b.items[item.ID] = item
		return b.answer([]string{item.ID})
	case "close":
		item, held := b.items[command.Args[1]]
		if !held {
			break
		}
		item.Status = "closed"
		b.items[item.ID] = item
		return b.answer([]string{item.ID})
	case "show":
		return b.answer(command.Args[1:])
	}
	return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "this stand-in answers reads, notes and closes only"}, nil
}

func (b *busyStoreBD) answer(ids []string) (execution.ProcessResult, error) {
	{
		var rows []map[string]any
		for _, id := range ids {
			if item, held := b.items[id]; held {
				rows = append(rows, map[string]any{"id": item.ID, "title": item.Title, "status": item.Status, "notes": item.Notes, "priority": 1, "issue_type": "task"})
			}
		}
		if len(rows) == 0 {
			return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "Error fetching: no issue found matching"}, nil
		}
		data, err := json.Marshal(rows)
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: string(data)}, err
	}
}

// readAhead is the one call beads.Client.ShowMany makes to read the items
// named together.
func readAhead(ids ...string) []string {
	return []string{"list", "--json", "--limit=0", "--all", "--id=" + strings.Join(ids, ",")}
}

// readAheadIDs is the items a `bd list` narrowed to named items reads, and nil
// for any other command.
func readAheadIDs(args []string) []string {
	if len(args) == 0 || args[0] != "list" {
		return nil
	}
	for _, arg := range args[1:] {
		if named, narrowed := strings.CutPrefix(arg, "--id="); narrowed {
			return strings.Split(named, ",")
		}
	}
	return nil
}

// forget drops the commands kept so far.
func (b *busyStoreBD) forget() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.commands = nil
}

// item is the stand-in's current copy of one work item.
func (b *busyStoreBD) item(id string) beads.WorkItem {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.items[id]
}

// assertOneReadAheadAndNoListing holds a sweep over the stand-in to what the
// read ahead promises: its first tracker call reads the outstanding runs'
// items together, and nothing it does lists the tracker.
func assertOneReadAheadAndNoListing(t *testing.T, bd *busyStoreBD, ids ...string) {
	t.Helper()
	asked := bd.asked()
	want := readAhead(ids...)
	if len(asked) == 0 || !slices.Equal(asked[0], want) {
		t.Fatalf("the sweep asked bd %v, want it to begin with %v", asked, want)
	}
	for _, command := range asked {
		if readAheadIDs(command) != nil {
			continue
		}
		switch command[0] {
		case "list", "ready", "export":
			t.Fatalf("the sweep listed the tracker (%v) among %v", command, asked)
		}
	}
}

func (b *busyStoreBD) asked() [][]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.commands)
}

// The live case the sweep kept timing out on: finished runs whose clean-up is
// refused pass after pass, each read on its own and each waiting its turn for
// the store. On a store where listing every work item would run past its limit,
// the sweep still finishes; it reads the outstanding runs' items in one call,
// lists nothing, and keeps every run whose clean-up was refused exactly as a
// sweep that read them one by one does, with its worktree and its failure on
// the record.
func TestReconcileReadsItsRunsItemsInOneCallAndListsNothing(t *testing.T) {
	t.Parallel()

	repository, worktreeRoot, store := restartableFixture(t)
	finished := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, approveVerdict)
	halting := &haltingStore{StateStore: store, at: runstate.PhaseCleaningUp}
	pipeline := automatic(newSharedPipeline(t, repository, worktreeRoot, halting, finished, provider, []string{"exit 0"}), provider)
	if _, err := pipeline.Run(context.Background(), finished.Item.ID); err == nil {
		t.Fatal("interrupted Run() error = nil")
	}
	if !finished.Closed {
		t.Fatal("the run this test needs did not close its item before its clean-up")
	}

	// A second finished run of another item, stopped at its clean-up the same
	// way. It runs against a store of its own, because the suite's pipeline
	// takes one developer at a time, and its record is then kept beside the
	// first.
	const secondRunID = "run-fedcba9876543210fedcba9876543210"
	secondStore, err := runstate.NewStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("runstate.NewStore() error = %v", err)
	}
	secondItem := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-other", Title: "Other", Status: "open"}}
	otherProvider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "other.txt"), []byte("implemented\n"), 0o600)
	}, approveVerdict)
	second := automatic(newSharedPipeline(t, repository, worktreeRoot, &haltingStore{StateStore: secondStore, at: runstate.PhaseCleaningUp}, secondItem, otherProvider, []string{"exit 0"}), otherProvider)
	second.NewRunID = func() (string, error) { return secondRunID, nil }
	if _, err := second.Run(context.Background(), secondItem.Item.ID); err == nil {
		t.Fatal("second interrupted Run() error = nil")
	}
	secondRecord, err := secondStore.Load(secondRunID)
	if err != nil {
		t.Fatalf("Load() of the second run error = %v", err)
	}
	secondRecord.Revision = 0
	if err := store.Create(secondRecord); err != nil {
		t.Fatalf("Create() of the second run error = %v", err)
	}
	recorded, err := store.Load(pipelineRunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	bd := &busyStoreBD{items: map[string]beads.WorkItem{
		finished.Item.ID: {ID: finished.Item.ID, Title: finished.Item.Title, Status: "closed"},
		"yoyodyne-other": {ID: "yoyodyne-other", Title: "Other", Status: "closed"},
	}}
	tracker := beads.Client{Runner: bd, Reads: &beads.ItemReads{}}
	sweep := func() []Reconciliation {
		t.Helper()
		worktrees := &refusingCleanup{ReconcileWorktrees: newObserver(t, repository, worktreeRoot), refusals: 100}
		results, err := Reconciler{Tracker: tracker, Worktrees: worktrees, Store: store}.Reconcile(context.Background())
		if err != nil {
			t.Fatalf("Reconcile() error = %v", err)
		}
		return results
	}
	// The first sweep finds the clean-up refused and writes that onto the item
	// once; every sweep after it finds the same, as the live ones did.
	sweep()
	if !strings.Contains(bd.items[finished.Item.ID].Notes, "Settlement finding") {
		t.Fatalf("the first sweep did not write its finding onto the item: %q", bd.items[finished.Item.ID].Notes)
	}
	bd.forget()

	results := sweep()
	if len(results) != 2 {
		t.Fatalf("reconciliation = %#v, want both runs", results)
	}
	for index, result := range results {
		if result.Action != ActionUnsettled || !strings.Contains(result.Failure, "worktree is busy") {
			t.Fatalf("reconciliation %d = %#v, want the run kept with its clean-up refused", index, result)
		}
		kept, err := store.Load(result.RunID)
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if !kept.Outstanding() || kept.CleanupFailure == "" {
			t.Fatalf("kept state = %#v, want an outstanding run carrying its clean-up failure", kept)
		}
	}
	if _, err := os.Stat(filepath.Join(recorded.WorktreePath, "feature.txt")); err != nil {
		t.Fatalf("the refused clean-up lost the run's worktree: %v", err)
	}
	ids := []string{finished.Item.ID, "yoyodyne-other"}
	if results[0].RunID != pipelineRunID {
		ids[0], ids[1] = ids[1], ids[0]
	}
	want := [][]string{readAhead(ids[0], ids[1])}
	if asked := bd.asked(); !slices.EqualFunc(asked, want, slices.Equal) {
		t.Fatalf("the sweep asked bd %v, want only the one read of its runs' items", asked)
	}
	if tracker.Reads.Held() != 0 {
		t.Fatalf("the sweep left %d items held after it ended", tracker.Reads.Held())
	}

	// Without the read ahead, the same sweep reads each item on its own, waiting
	// its turn for the store once for each.
	bd.forget()
	sweepWithout := Reconciler{Tracker: beads.Client{Runner: bd},
		Worktrees: &refusingCleanup{ReconcileWorktrees: newObserver(t, repository, worktreeRoot), refusals: 100}, Store: store}
	if _, err := sweepWithout.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile() without the read ahead error = %v", err)
	}
	alone := [][]string{{"show", ids[0], "--json"}, {"show", ids[1], "--json"}}
	if asked := bd.asked(); !slices.EqualFunc(asked, alone, slices.Equal) {
		t.Fatalf("the sweep without the read ahead asked bd %v, want the reads of one item each it makes on its own, %v", asked, alone)
	}
}

// Several outstanding runs are read in one call, each item once, and a run that
// publishes a document is not read through the tracker at all.
func TestReconcilePrefetchesEachOutstandingItemOnce(t *testing.T) {
	t.Parallel()

	prefetcher := &recordingPrefetcher{}
	outstanding := []runstate.State{
		{WorkItemID: "yoyodyne-a"},
		{WorkItemID: "yoyodyne-b"},
		{WorkItemID: "yoyodyne-a"},
		{WorkItemID: "yoyodyne-doc", Document: &runstate.DocumentPublication{}},
		{WorkItemID: ""},
	}
	release := Reconciler{Tracker: prefetcher}.prefetchItems(context.Background(), outstanding)
	if !slices.Equal(prefetcher.asked, []string{"yoyodyne-a", "yoyodyne-b"}) {
		t.Fatalf("prefetched %v, want each tracker item once", prefetcher.asked)
	}
	release()
	if !prefetcher.released {
		t.Fatal("the hold was not ended")
	}
	Reconciler{Tracker: &orchestratortest.Tracker{}}.prefetchItems(context.Background(), outstanding)()
}

type recordingPrefetcher struct {
	orchestratortest.Tracker
	asked    []string
	released bool
}

func (p *recordingPrefetcher) PrefetchItems(_ context.Context, ids []string) func() {
	p.asked = append(p.asked, ids...)
	return func() { p.released = true }
}

// The first duty condition 3 of the reconcile fix names: a run whose publication
// is unsettled still has the forge asked about it and the answer recorded as
// before, on a store where every listing would run past its limit. Here the
// forge has performed the merge the run left queued, and the sweep reads the
// item in its one read ahead, asks the forge, settles the run, and closes the
// item, exactly as TestReconcileSettlesAQueuedMergeAndCatchesTheTargetUpItself
// shows the same sweep doing over the in-memory tracker.
func TestReconcileStillAsksTheForgeAboutAQueuedMergeWhenListingsTimeOut(t *testing.T) {
	t.Parallel()

	fixture := newQueuedFixture(t)
	outcome := fixture.run(t)
	fixture.forge.PerformQueuedMerge(t)
	recorded := fixture.tracker.Record().Item
	bd := &busyStoreBD{items: map[string]beads.WorkItem{recorded.ID: {ID: recorded.ID, Title: recorded.Title, Status: recorded.Status}}}
	reconciler := fixture.reconciler(t)
	tracker := beads.Client{Runner: bd, Reads: &beads.ItemReads{}}
	reconciler.Tracker = tracker
	askedBefore := fixture.forge.StateCalls

	results, err := reconciler.Reconcile(context.Background())
	if err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}
	if len(results) != 1 || results[0].Action != ActionCompleted || results[0].Failure != "" {
		t.Fatalf("reconciliation = %#v, want the queued merge settled", results)
	}
	if fixture.forge.StateCalls <= askedBefore {
		t.Fatal("the sweep did not ask the forge what became of the queued merge")
	}
	settled, err := fixture.store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if settled.PullRequest == nil || !settled.PullRequest.Merged || settled.Phase != runstate.PhaseComplete {
		t.Fatalf("settled run = %#v, want the forge's merge recorded and the run complete", settled)
	}
	if item := bd.item(recorded.ID); item.Status != "closed" {
		t.Fatalf("work item = %#v, want it closed on the confirmed merge", item)
	}
	assertOneReadAheadAndNoListing(t, bd, recorded.ID)
	if tracker.Reads.Held() != 0 {
		t.Fatalf("the sweep left %d items held after it ended", tracker.Reads.Held())
	}
}

// The second duty condition 3 names: a run the development manager answered
// with a recorded decision, here her unresolved hold, is kept with its branch
// and worktree however long its record has sat still, on a store where every
// listing would run past its limit, and its item is read in the one read ahead.
func TestReconcileStillKeepsARunHeldByADecisionWhenListingsTimeOut(t *testing.T) {
	t.Parallel()

	repository, recordedTracker, _, pipeline, store := automaticFixture(t)
	holds := newOperatorHoldStore(t)
	pipeline.Holds = holds
	pipeline.Backend = orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		if _, err := holds.Hold(time.Now()); err != nil {
			return err
		}
		return writeFeature(request)
	}, approveVerdict)
	outcome, err := pipeline.Run(context.Background(), recordedTracker.Item.ID)
	if err != nil || !outcome.Paused {
		t.Fatalf("Run() = %+v, error = %v; want the spending hold to park the run", outcome, err)
	}
	if _, _, err := holds.Release(); err != nil {
		t.Fatal(err)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	state.RecoveryHold = &runstate.RecoveryHold{RequestID: "dm-1", Owner: domain.RoleDevelopmentManager, NextAction: "ask the architect", FollowUp: "at the next pass", At: state.UpdatedAt}
	if err := store.Save(state); err != nil {
		t.Fatal(err)
	}

	bd := &busyStoreBD{items: map[string]beads.WorkItem{state.WorkItemID: {ID: state.WorkItemID, Title: "Task", Status: "in_progress"}}}
	tracker := beads.Client{Runner: bd, Reads: &beads.ItemReads{}}
	reconciler := Reconciler{
		Tracker: tracker, Store: store, Holds: holds,
		Worktrees: newObserver(t, repository, filepath.Dir(state.WorktreePath)),
		Clock:     fixedClock{at: state.UpdatedAt.Add(DefaultVanishedGrace + time.Hour)},
	}
	results, err := reconciler.Reconcile(context.Background())
	if err != nil || len(results) != 1 || results[0].Action != ActionResumable {
		t.Fatalf("Reconcile() = %+v, error = %v; want the held run left resumable", results, err)
	}
	after, err := store.Load(outcome.RunID)
	if err != nil || !after.Status.InFlight() || after.RecoveryHold == nil {
		t.Fatalf("after reconcile the run is %+v (%v), want it still in flight under her hold", after, err)
	}
	if _, err := os.Stat(after.WorktreePath); err != nil {
		t.Fatalf("the held run's worktree is gone: %v", err)
	}
	if branches := gitOutput(t, repository, "branch", "--list", after.Branch); strings.TrimSpace(branches) == "" {
		t.Fatalf("the held run's branch %q is gone", after.Branch)
	}
	assertOneReadAheadAndNoListing(t, bd, state.WorkItemID)
}

// refusingCleanup refuses the first cleanup attempts and then delegates, which
// is how a sweep that could not finish is exercised end to end.
type refusingCleanup struct {
	ReconcileWorktrees
	refusals int
}

func (w *refusingCleanup) CleanupIntegrated(ctx context.Context, request gitworktree.CleanupRequest) (gitworktree.Cleanup, error) {
	if w.refusals > 0 {
		w.refusals--
		return gitworktree.Cleanup{}, errors.New("worktree is busy")
	}
	return w.ReconcileWorktrees.CleanupIntegrated(ctx, request)
}

// keptCleanup answers every clean-up with a checkout that holds a file nothing
// else has.
type keptCleanup struct {
	ReconcileWorktrees
	calls int
}

func (w *keptCleanup) CleanupIntegrated(_ context.Context, request gitworktree.CleanupRequest) (gitworktree.Cleanup, error) {
	w.calls++
	return gitworktree.Cleanup{}, &gitworktree.KeptCheckoutError{Path: request.Worktree.Path, Files: []string{"unsaved.txt"}}
}

// A merged run whose checkout holds a file nothing else has is kept, said once
// on its record and in the sweep's result, and is not tried or failed again by
// the sweeps after it.
func TestReconcileReportsAKeptCheckoutOnceAndStopsFailing(t *testing.T) {
	t.Parallel()

	repository, worktreeRoot, store := restartableFixture(t)
	finished := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, approveVerdict)
	halting := &haltingStore{StateStore: store, at: runstate.PhaseCleaningUp}
	pipeline := automatic(newSharedPipeline(t, repository, worktreeRoot, halting, finished, provider, []string{"exit 0"}), provider)
	if _, err := pipeline.Run(context.Background(), finished.Item.ID); err == nil {
		t.Fatal("interrupted Run() error = nil")
	}
	bd := &busyStoreBD{items: map[string]beads.WorkItem{
		finished.Item.ID: {ID: finished.Item.ID, Title: finished.Item.Title, Status: "closed"},
	}}
	tracker := beads.Client{Runner: bd, Reads: &beads.ItemReads{}}
	worktrees := &keptCleanup{ReconcileWorktrees: newObserver(t, repository, worktreeRoot)}
	sweep := func() []Reconciliation {
		t.Helper()
		results, err := Reconciler{Tracker: tracker, Worktrees: worktrees, Store: store}.Reconcile(context.Background())
		if err != nil {
			t.Fatalf("Reconcile() error = %v", err)
		}
		return results
	}

	results := sweep()
	if len(results) != 1 || results[0].Action != ActionCompleted || results[0].Failure != "" ||
		!strings.Contains(results[0].Detail, "unsaved.txt") {
		t.Fatalf("first sweep = %#v, want the run completed with the kept file named and no failure", results)
	}
	kept, err := store.Load(results[0].RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if kept.Outstanding() || kept.CleanupFailure != "" || kept.Phase != runstate.PhaseComplete || !strings.Contains(kept.KeptCheckout, "unsaved.txt") {
		t.Fatalf("kept state = %#v, want a complete run that says which checkout it kept and why", kept)
	}
	if again := sweep(); len(again) != 0 || worktrees.calls != 1 {
		t.Fatalf("second sweep = %#v after %d clean-up attempts, want no work and no second attempt", again, worktrees.calls)
	}
}

// A merged run whose checkout was moved on to a commit the target lacks, as
// bringing a pull request up to date can leave it, is kept by the real clean-up
// with that commit named once, and the sweeps after it neither try again nor
// fail. The commit is still there afterwards.
func TestReconcileKeepsACheckoutHoldingACommitTheTargetLacksAndSaysSoOnce(t *testing.T) {
	t.Parallel()

	repository, worktreeRoot, store := restartableFixture(t)
	finished := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, approveVerdict)
	halting := &haltingStore{StateStore: store, at: runstate.PhaseCleaningUp}
	pipeline := automatic(newSharedPipeline(t, repository, worktreeRoot, halting, finished, provider, []string{"exit 0"}), provider)
	if _, err := pipeline.Run(context.Background(), finished.Item.ID); err == nil {
		t.Fatal("interrupted Run() error = nil")
	}
	checkout := runCheckout(t, repository)
	if err := os.WriteFile(filepath.Join(checkout, "later.txt"), []byte("not merged\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, checkout, "add", "later.txt")
	gitOutput(t, checkout, "-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "--no-verify", "-m", "a change the target lacks")

	bd := &busyStoreBD{items: map[string]beads.WorkItem{
		finished.Item.ID: {ID: finished.Item.ID, Title: finished.Item.Title, Status: "closed"},
	}}
	tracker := beads.Client{Runner: bd, Reads: &beads.ItemReads{}}
	worktrees := &countedCleanup{ReconcileWorktrees: newObserver(t, repository, worktreeRoot)}
	sweep := func() []Reconciliation {
		t.Helper()
		results, err := Reconciler{Tracker: tracker, Worktrees: worktrees, Store: store}.Reconcile(context.Background())
		if err != nil {
			t.Fatalf("Reconcile() error = %v", err)
		}
		return results
	}

	results := sweep()
	if len(results) != 1 || results[0].Action != ActionCompleted || results[0].Failure != "" ||
		!strings.Contains(results[0].Detail, "a change the target lacks") {
		t.Fatalf("first sweep = %#v, want the run completed with the kept commit named and no failure", results)
	}
	kept, err := store.Load(results[0].RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if kept.Outstanding() || kept.CleanupFailure != "" || kept.Phase != runstate.PhaseComplete ||
		!strings.Contains(kept.KeptCheckout, "a change the target lacks") || !strings.Contains(kept.KeptCheckout, kept.RunID) {
		t.Fatalf("kept state = %#v, want a complete run naming itself and the commit its checkout holds", kept)
	}
	if again := sweep(); len(again) != 0 || worktrees.calls != 1 {
		t.Fatalf("second sweep = %#v after %d clean-up attempts, want no work and no second attempt", again, worktrees.calls)
	}
	if subject := strings.TrimSpace(gitOutput(t, checkout, "log", "-1", "--format=%s")); subject != "a change the target lacks" {
		t.Fatalf("the checkout's head is %q, want the commit the target lacks kept", subject)
	}
}

// countedCleanup counts the clean-ups it passes to the real manager.
type countedCleanup struct {
	ReconcileWorktrees
	calls int
}

func (w *countedCleanup) CleanupIntegrated(ctx context.Context, request gitworktree.CleanupRequest) (gitworktree.Cleanup, error) {
	w.calls++
	return w.ReconcileWorktrees.CleanupIntegrated(ctx, request)
}

// runCheckout is the one checkout registered beside the repository's own.
func runCheckout(t *testing.T, repository string) string {
	t.Helper()
	primary, err := filepath.EvalSymlinks(repository)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, line := range strings.Split(gitOutput(t, repository, "worktree", "list", "--porcelain"), "\n") {
		path, ok := strings.CutPrefix(line, "worktree ")
		if !ok {
			continue
		}
		if resolved, err := filepath.EvalSymlinks(path); err == nil && resolved != primary {
			found = append(found, path)
		}
	}
	if len(found) != 1 {
		t.Fatalf("checkouts beside the repository = %v, want exactly one", found)
	}
	return found[0]
}

// The recorded account names what keeps the checkout: files, commits, or both,
// and never an empty list.
func TestKeptCheckoutAccountNamesWhatKeepsTheCheckout(t *testing.T) {
	t.Parallel()

	commitsOnly := keptCheckoutAccount("run-a", &gitworktree.KeptCheckoutError{Path: "/w/a", Commits: []string{"abc123 a later change"}})
	if !strings.Contains(commitsOnly, "abc123 a later change") || strings.Contains(commitsOnly, "files that are in no commit") {
		t.Fatalf("account = %q, want the commit named and no empty file list", commitsOnly)
	}
	both := keptCheckoutAccount("run-b", &gitworktree.KeptCheckoutError{Path: "/w/b", Files: []string{"x.txt"}, Commits: []string{"def456 other"}})
	if !strings.Contains(both, "x.txt") || !strings.Contains(both, "def456 other") {
		t.Fatalf("account = %q, want the file and the commit named", both)
	}
}
