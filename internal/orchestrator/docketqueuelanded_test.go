package orchestrator

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// queuedPublication is a run admitted to the harness's merge queue: it ended
// succeeded and approved with its own pull request open, and the queue, not
// that request, is how its change reaches the target.
func queuedPublication(runID, workItemID string, number int, approvedAgo time.Duration) runstate.State {
	state := publishedState(approvedAgo)
	state.RunID = runID
	state.WorkItemID = workItemID
	state.Branch = "yoyodyne/" + workItemID + "/" + runID[len(runID)-8:]
	state.ReviewSessionID = "review-session-1"
	state.TargetBranch = "main"
	state.PullRequest.Number = number
	state.PullRequest.Branch = state.Branch
	state.MergeQueue = &runstate.MergeQueueAdmissionRecord{
		EntryID: "mqe-" + strings.TrimPrefix(runID, "run-"), Order: 354, Repository: "yoyodyne", TargetBranch: "main",
		Mode: runstate.MergeQueueHarness, ApprovedHead: state.PullRequest.HeadCommit, AdmittedAt: *state.CompletedAt,
	}
	return state
}

// landedByTheQueue is that run once the queue landed its change: the landing is
// written onto it as a settled integration, as MergeQueueRunCompletion.RecordRun
// writes it, and the run's own request reads as the forge last said.
func landedByTheQueue(state runstate.State, requestState string) runstate.State {
	state.Integration = &runstate.Integration{
		TargetBranch:         "main",
		SourceCommit:         strings.Repeat("c", 40),
		TargetCommit:         strings.Repeat("c", 40),
		PreviousTargetCommit: strings.Repeat("a", 40),
	}
	// A landed run's worktree and branch are cleaned up, as a completed run's are.
	state.WorktreeRemoved, state.BranchRemoved = true, true
	published := *state.PullRequest
	published.State = requestState
	published.Merged = requestState == "MERGED"
	state.PullRequest = &published
	return state
}

// The cause of the thirteen entries that came back on November 22, 2026: a run
// waiting in the merge queue is listed as an unfinished publication once its
// request has waited past the stuck-merge age, the development manager waits on
// it, the queue lands the change, and when her wait ran out the entry came back
// undecided, every time. Now the next build settles it as landed and it never
// comes back. A run the queue had already landed when the docket first saw it
// is never listed at all, and a promotion through a pull request the forge has
// not merged is still listed, because its change is not on the target.
func TestAPublicationTheMergeQueueLandedIsSettledAndDoesNotComeBack(t *testing.T) {
	t.Parallel()

	// The docket lists publications from the runs' own records, so the runs are
	// kept in a run store beside it, as the harness keeps them.
	store := newStoreDocket(t).At(docketClock{}.Now)
	const (
		queuedItem  = "yoyodyne-ifd.428.126.4.24"
		landedItem  = "yoyodyne-ifd.435.81"
		forgeItem   = "yoyodyne-ifd.701"
		queuedRun   = "run-d95b6ebf14d791d6768c7ff0ff726886"
		landedRun   = "run-a05c632f2b2e21e7667b8d2b9fb64ac9"
		unmergedRun = "run-f1111111111111111111111111111111"
	)
	queued := queuedPublication(queuedRun, queuedItem, 2193, 3*time.Hour)
	// The queue had already landed this one when the docket first read it, and
	// its own request is still open: it reads as a merge nobody asked for.
	alreadyLanded := landedByTheQueue(queuedPublication(landedRun, landedItem, 2248, time.Hour), "OPEN")
	// A promotion through its own pull request that nothing asked the forge to
	// merge, and no merge queue: its change is not on the target.
	unmerged := laterThroughPullRequest(unmergedRun, forgeItem, docketedNow.Add(-5*time.Hour), 2703, false)
	unmerged.Status = runstate.StatusSucceeded
	unmerged.Phase = runstate.PhaseComplete
	unmerged.ProviderSessionID, unmerged.ReviewSessionID = "developer-session", "review-session-1"
	unmerged.ProviderModel, unmerged.ReviewModel = "opus", "opus"
	unmerged.Integration.TargetCommit = unmerged.Integration.SourceCommit
	unmerged.PullRequest.URL = "https://forge.invalid/pull/2703"
	unmerged.Branch = unmerged.PullRequest.Branch
	unmerged.WorktreeRemoved, unmerged.BranchRemoved = true, true

	store.Record(queued, alreadyLanded, unmerged)
	recorded := &recordedDecisions{}
	docketer := Docketer{
		Docket:    store,
		Runs:      store.Runs(),
		Decisions: recorded,
		Reruns:    recorded,
		Caps:      docketedCaps,
		Triage:    docketedTriage,
		Clock:     docketClock{},
	}
	// The queued run's publication has a line an earlier build wrote, before
	// publications were listed from their runs' records alone. That line is still
	// read, and it is what the harness settles once the queue lands the change.
	line, err := docketer.publicationEntry(queued, docketedNow)
	if err != nil {
		t.Fatalf("publicationEntry() error = %v", err)
	}
	store.RecordLine(line)
	first, err := docketer.Build()
	if err != nil {
		t.Fatalf("first Build() error = %v", err)
	}
	// Nothing writes a line for the other publications: the unmerged promotion is
	// listed from its record.
	if lines := publicationLines(t, store); len(lines) != 1 || lines[0].RunID != queuedRun {
		t.Fatalf("publication lines = %#v, want only the earlier build's line for run %s", lines, queuedRun)
	}
	listed := map[string]bool{}
	for _, entry := range first.Listed() {
		listed[entry.RunID] = true
	}
	if !listed[queuedRun] || !listed[unmergedRun] {
		t.Fatalf("first build listed %v, want the queued run's request past its age and the unmerged promotion listed", listed)
	}
	if listed[landedRun] {
		t.Errorf("run %s is listed as an unfinished publication, want a change the merge queue landed never listed", landedRun)
	}

	// The development manager waits two hours on the queued run, as she did.
	queuedKey := triage.PublicationKey(queuedRun, 2193)
	if took, err := store.Close(triage.Closure{
		SchemaVersion: triage.ClosureSchemaVersion,
		Key:           queuedKey,
		ProductID:     "yoyodyne",
		RunID:         queuedRun,
		WorkItemID:    queuedItem,
		Decision:      "wait",
		Reason:        "it waits in the merge queue; nothing is owed",
		DecidedBy:     "the development manager in conversation chat-0123456789abcdef",
		ClosedAt:      docketedNow,
		RevisitAfter:  docketedNow.Add(2 * time.Hour),
	}); err != nil || !took {
		t.Fatalf("Close(wait) = %v, %v, want the wait recorded", took, err)
	}

	// The queue lands the change and the forge reads the run's request as merged.
	recordRuns(store, landedByTheQueue(queued, "MERGED"))
	docketer.Clock = docketClockAt{at: docketedNow.Add(30 * time.Minute)}
	store.At(docketer.Clock.Now)
	if _, err := docketer.Build(); err != nil {
		t.Fatalf("Build() after the landing error = %v", err)
	}
	entries, err := store.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	for _, entry := range entries {
		switch entry.RunID {
		case queuedRun:
			closed := entry.Closed
			if closed == nil || closed.Decision != triage.SettledDecision {
				t.Fatalf("closure of run %s = %#v, want it settled by the harness", queuedRun, closed)
			}
			for _, want := range []string{"merge queue landed", queuedRun, strings.Repeat("c", 40), "mqe-d95b6ebf14d791d6768c7ff0ff726886", "#2193"} {
				if !strings.Contains(closed.Reason, want) {
					t.Errorf("reason = %q, want it to say %q", closed.Reason, want)
				}
			}
			if !strings.Contains(closed.DecidedBy, "the harness") {
				t.Errorf("decided by %q, want the harness named", closed.DecidedBy)
			}
		case unmergedRun:
			if entry.Closed != nil {
				t.Errorf("run %s was closed with %#v, want a request the forge has not merged left for her", unmergedRun, entry.Closed)
			}
		}
	}

	// Past the two hours her wait named, nothing about the landed changes comes
	// back, and nothing is listed again.
	docketer.Clock = docketClockAt{at: docketedNow.Add(3 * time.Hour)}
	store.At(docketer.Clock.Now)
	later, err := docketer.Build()
	if err != nil {
		t.Fatalf("Build() after the wait error = %v", err)
	}
	if later.Added != 0 {
		t.Errorf("build after the wait added %d entries, want none", later.Added)
	}
	listed = map[string]bool{}
	for _, entry := range later.Listed() {
		listed[entry.RunID] = true
	}
	for _, runID := range []string{queuedRun, landedRun} {
		if listed[runID] {
			t.Errorf("run %s came back on the development manager's list after its change landed", runID)
		}
	}
	if !listed[unmergedRun] {
		t.Errorf("run %s is off the list, want an unmerged promotion still hers to decide", unmergedRun)
	}
}

// queuesHolding is the merge queues as the docket reads them: one queue's
// entries, and the landing record of each entry that has one.
type queuesHolding struct {
	entries  []runstate.MergeQueueEntry
	landings map[string]runstate.MergeQueueLanding
}

func (q *queuesHolding) Entries(runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error) {
	return q.entries, nil
}

func (q *queuesHolding) Landing(_ runstate.MergeQueueKey, entryID string) (runstate.MergeQueueLanding, bool, error) {
	landing, found := q.landings[entryID]
	return landing, found, nil
}

// The cause of nine of the eleven entries that came back in the November 22,
// 2026 diagnosis: a run whose change only waits its turn in the merge queue was
// listed for its own pull request once that request had waited past the
// stuck-merge age. While the queue entry stands, however long, the run is left
// off the development manager's list; once the queue hands the change back it
// is listed again, as it would have been.
func TestARunWaitingInTheMergeQueueIsNotListedForItsOwnPullRequest(t *testing.T) {
	t.Parallel()

	store := newStoreDocket(t).At(docketClock{}.Now)
	const (
		item  = "yoyodyne-8zudp"
		runID = "run-b8cc8ad3bc71b5faeff29b95ea7c5c71"
	)
	// Past the two-hour stuck-merge age, and well past it.
	queued := queuedPublication(runID, item, 5800, 9*time.Hour)
	store.Record(queued)
	entry := runstate.MergeQueueEntry{
		EntryID: queued.MergeQueue.EntryID, Order: queued.MergeQueue.Order, ProductID: "yoyodyne",
		Repository: "yoyodyne", TargetBranch: "main", WorkItemID: item, RunID: runID,
		ApprovedHead: queued.MergeQueue.ApprovedHead, Mode: runstate.MergeQueueHarness, AdmittedAt: queued.MergeQueue.AdmittedAt,
	}
	queues := &queuesHolding{
		entries: []runstate.MergeQueueEntry{entry},
		// The queue has a landing record for it and has not finished with it:
		// nothing completed, handed back, or passed over.
		landings: map[string]runstate.MergeQueueLanding{entry.EntryID: runstate.NewMergeQueueLanding(entry)},
	}
	recorded := &recordedDecisions{}
	docketer := Docketer{
		Docket:      store,
		Runs:        store.Runs(),
		Decisions:   recorded,
		Reruns:      recorded,
		Caps:        docketedCaps,
		Triage:      docketedTriage,
		Clock:       docketClock{},
		MergeQueues: queues,
	}
	listedRun := func(build DocketBuild) bool {
		for _, listed := range build.Listed() {
			if listed.RunID == runID {
				return true
			}
		}
		return false
	}

	standing, err := docketer.Build()
	if err != nil {
		t.Fatalf("Build() with the entry standing error = %v", err)
	}
	if listedRun(standing) {
		t.Fatalf("run %s is listed for its pull request while its merge queue entry stands, want it left off", runID)
	}
	// An entry the queue has no landing record for yet waits too.
	queues.landings = nil
	if fresh, err := docketer.Build(); err != nil || listedRun(fresh) {
		t.Fatalf("Build() with no landing record = listed %v, %v, want the run left off", fresh.Listed(), err)
	}

	// The queue hands the change back: the entry has left the queue without
	// landing, so the run is listed again, with the publication's account.
	handedBack := runstate.NewMergeQueueLanding(entry)
	handedBack.Handback = &runstate.MergeQueueHandback{}
	queues.landings = map[string]runstate.MergeQueueLanding{entry.EntryID: handedBack}
	back, err := docketer.Build()
	if err != nil {
		t.Fatalf("Build() after the hand-back error = %v", err)
	}
	if !listedRun(back) {
		t.Fatalf("run %s is off the list after its entry was handed back, want it listed again", runID)
	}
	for _, listed := range back.Listed() {
		if listed.RunID == runID && (listed.Class != triage.ClassPublication || listed.Publication == nil || listed.Publication.Number != 5800) {
			t.Errorf("entry = %#v, want the publication of pull request #5800 listed as before", listed)
		}
	}

	// So is a run whose entry the development manager set aside.
	setAside := runstate.NewMergeQueueLanding(entry)
	setAside.PassedOver = &runstate.MergeQueuePassedOver{At: docketedNow, By: "the development manager", Reason: "set aside"}
	queues.landings = map[string]runstate.MergeQueueLanding{entry.EntryID: setAside}
	if aside, err := docketer.Build(); err != nil || !listedRun(aside) {
		t.Fatalf("Build() after a set-aside = listed %v, %v, want the run listed again", aside.Listed(), err)
	}
}
