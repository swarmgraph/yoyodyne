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
		EntryID: "mqe-" + runID[len(runID)-8:], Order: 354, Repository: "yoyodyne", TargetBranch: "main",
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

	store, err := runstate.NewDocketStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("NewDocketStore() error = %v", err)
	}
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

	recorded := &recordedDecisions{}
	docketer := Docketer{
		Docket:    store,
		Runs:      recordedRuns{states: []runstate.State{queued, alreadyLanded, unmerged}},
		Decisions: recorded,
		Reruns:    recorded,
		Caps:      docketedCaps,
		Triage:    docketedTriage,
		Clock:     docketClock{},
	}
	first, err := docketer.Build()
	if err != nil {
		t.Fatalf("first Build() error = %v", err)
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
	docketer.Runs = recordedRuns{states: []runstate.State{landedByTheQueue(queued, "MERGED"), alreadyLanded, unmerged}}
	docketer.Clock = docketClockAt{at: docketedNow.Add(30 * time.Minute)}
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
			for _, want := range []string{"merge queue landed", queuedRun, strings.Repeat("c", 40), "mqe-ff726886", "#2193"} {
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
