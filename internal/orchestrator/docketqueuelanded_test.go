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
