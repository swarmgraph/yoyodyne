package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// These exercise the decision that a start failure's cause has cleared over the
// real run records, list of stopped work and closer the conversation is wired
// with (docs/designs/stopped-runs-design.md, section 5, yoyodyne-ifd.428.99.3.5).

const causeClearedItem = "yoyodyne-task"

// unstartedRunOf is a run of the item that died before it took it: failed, with
// no claim, no worktree and no blocker, and the failure it gave.
func unstartedRunOf(runID string, died time.Time) runstate.State {
	return runstate.State{
		SchemaVersion: runstate.StateSchemaVersion,
		RunID:         runID,
		ProductID:     "yoyodyne",
		RepositoryID:  "yoyodyne",
		WorkItemID:    causeClearedItem,
		Backend:       domain.BackendClaudeCode,
		Status:        runstate.StatusFailed,
		Phase:         runstate.PhaseDeveloping,
		StartedAt:     died.Add(-time.Minute),
		UpdatedAt:     died,
		CompletedAt:   &died,
		Failure:       "the tracker did not answer the claim in time",
	}
}

// docketUnstartedRun writes the run's record and the line its death writes on
// the list of stopped work.
func docketUnstartedRun(t *testing.T, runs *runstate.Store, docket *runstate.DocketStore, state runstate.State) {
	t.Helper()
	if err := runs.Create(state); err != nil {
		t.Fatalf("Create(%s) error = %v", state.RunID, err)
	}
	if _, err := docket.RecordOnce(runstate.UnstartedRunEntry(state, *state.CompletedAt)); err != nil {
		t.Fatalf("RecordOnce(%s) error = %v", state.RunID, err)
	}
}

// listedKeys is every entry the list holds that names the key, undecided or
// waiting, at one reading.
func listedKeys(t *testing.T, docketer *orchestrator.Docketer, at time.Time, key string) int {
	t.Helper()
	docketer.Clock = stoppedClock{at: at}
	built, err := docketer.Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	listed := 0
	for _, entry := range append(built.Entries, built.Waiting...) {
		if entry.Key == key {
			listed++
		}
	}
	return listed
}

func causeClearedClosure(runID, workItemID string, classes ...triage.Class) chat.DocketClosure {
	return chat.DocketClosure{
		RunID: runID, WorkItemID: workItemID, Classes: classes,
		Decision:  runstate.TriageDecisionCauseCleared,
		Reason:    "the tracker answers again; the failure was its outage",
		DecidedBy: "the development manager in conversation chat-0123456789abcdef",
	}
}

func TestCauseClearedSettlesARunThatDiedBeforeTakingItsItemForGood(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	runs := stoppedRunState(t)
	docket, err := runstate.NewDocketStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("NewDocketStore() error = %v", err)
	}
	docketer := docketerOverDocket(runs, docket)
	died := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	first := unstartedRunOf("run-1111111111111111aaaaaaaaaaaaaaaa", died)
	docketUnstartedRun(t, runs, docket, first)
	key := triage.Key(triage.ClassUnstartedRun, first.RunID)
	if listed := listedKeys(t, docketer, died.Add(time.Minute), key); listed != 1 {
		t.Fatalf("the run that died before taking its item is listed %d time(s), want once before the decision", listed)
	}
	before, err := runs.Triage().Counters(causeClearedItem)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}

	stoppages := conversationStoppedRuns{store: runs}
	if refusal, err := stoppages.CauseClearedRefusal(ctx, first.RunID); err != nil || refusal != "" {
		t.Fatalf("CauseClearedRefusal() = %q, %v, want the run accepted", refusal, err)
	}
	decided := died.Add(2 * time.Minute)
	closer := conversationDocketLog{store: docket, clock: stoppedClock{at: decided}, revisitAfter: 2 * time.Hour}
	if closed, err := closer.Close(ctx, causeClearedClosure(first.RunID, "", triage.ClassUnstartedRun)); err != nil || closed != 1 {
		t.Fatalf("Close() = %d, %v, want the run's entry settled", closed, err)
	}

	// The next reading and the one after, the second well past the window a
	// wait would have taken it off the list for.
	for _, at := range []time.Time{decided.Add(time.Minute), decided.Add(24 * time.Hour)} {
		if listed := listedKeys(t, docketer, at, key); listed != 0 {
			t.Fatalf("at %s the settled run is listed %d time(s), want none", at, listed)
		}
	}
	after, err := runs.Triage().Counters(causeClearedItem)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	if after.RepairGrants != before.RepairGrants || after.Reruns != before.Reruns || after.MergeRearms != before.MergeRearms || len(after.Decisions) != len(before.Decisions) {
		t.Fatalf("triage record after = %#v, want it unchanged from %#v", after, before)
	}

	// A later run of the same item that dies before taking it is a new entry.
	later := unstartedRunOf("run-2222222222222222bbbbbbbbbbbbbbbb", decided.Add(48*time.Hour))
	docketUnstartedRun(t, runs, docket, later)
	if listed := listedKeys(t, docketer, decided.Add(49*time.Hour), triage.Key(triage.ClassUnstartedRun, later.RunID)); listed != 1 {
		t.Fatalf("the later run that died before taking the item is listed %d time(s), want once", listed)
	}
}

func TestCauseClearedSettlesAnAttemptUntilTheSameAttemptFailsAgain(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	runs := stoppedRunState(t)
	docket, err := runstate.NewDocketStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("NewDocketStore() error = %v", err)
	}
	docketer := docketerOverDocket(runs, docket)
	refused := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	const failure = "repository is not ready for an isolated run: the primary checkout has uncommitted changes"
	attemptAt := func(at time.Time) triage.Entry {
		return triage.Entry{
			SchemaVersion: triage.SchemaVersion, Key: triage.AttemptKey(causeClearedItem, failure), Class: triage.ClassUnstartedAttempt,
			ProductID: "yoyodyne", WorkItemID: causeClearedItem, RecordedAt: at, Failure: failure,
			Attempt: &triage.Attempt{SelectedBecause: "first in the order"},
		}
	}
	if _, err := docket.RecordOnce(attemptAt(refused)); err != nil {
		t.Fatalf("RecordOnce() error = %v", err)
	}
	key := triage.AttemptKey(causeClearedItem, failure)
	if listed := listedKeys(t, docketer, refused.Add(time.Minute), key); listed != 1 {
		t.Fatalf("the attempt is listed %d time(s), want once before the decision", listed)
	}

	decided := refused.Add(2 * time.Minute)
	closer := conversationDocketLog{store: docket, clock: stoppedClock{at: decided}, revisitAfter: 2 * time.Hour}
	if closed, err := closer.Close(ctx, causeClearedClosure("", causeClearedItem, triage.ClassUnstartedAttempt)); err != nil || closed != 1 {
		t.Fatalf("Close() = %d, %v, want the attempt settled", closed, err)
	}
	for _, at := range []time.Time{decided.Add(time.Minute), decided.Add(24 * time.Hour)} {
		if listed := listedKeys(t, docketer, at, key); listed != 0 {
			t.Fatalf("at %s the settled attempt is listed %d time(s), want none", at, listed)
		}
	}

	// The same attempt failing the same way after the decision carries the same
	// key and is listed again.
	again := decided.Add(25 * time.Hour)
	if recorded, err := docket.RecordOnce(attemptAt(again)); err != nil || !recorded {
		t.Fatalf("RecordOnce(again) = %v, %v, want the recurrence recorded", recorded, err)
	}
	if listed := listedKeys(t, docketer, again.Add(time.Minute), key); listed != 1 {
		t.Fatalf("the attempt failing again is listed %d time(s), want once", listed)
	}
}

// The decision answers only a run that died before taking its item or an
// attempt that never became a run, and a run that holds nothing.
func TestCauseClearedIsRefusedOnEveryOtherKindOfEntry(t *testing.T) {
	t.Parallel()

	died := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	claimed := died.Add(-30 * time.Second)
	stopped := stoppedRunOf(causeClearedItem)
	escalated := stoppedRunOf(causeClearedItem)
	escalated.Blocker = ""
	escalated.LandingOutcome = runstate.LandingEscalate
	published := stoppedRunOf(causeClearedItem)
	published.Status = runstate.StatusSucceeded
	published.Blocker = ""
	kept := unstartedRunOf("run-3333333333333333cccccccccccccccc", died)
	kept.WorktreePath = "/state/worktrees/kept"
	inFlight := unstartedRunOf("run-4444444444444444dddddddddddddddd", died)
	inFlight.Status = runstate.StatusRunning
	inFlight.CompletedAt = nil
	inFlight.WorkItemClaimedAt = &claimed
	for _, refused := range []struct {
		name  string
		state runstate.State
		says  string
	}{
		{name: "stopped run", state: stopped, says: "took its item and stopped on it"},
		{name: "escalation", state: escalated, says: "cannot be met"},
		{name: "publication", state: published, says: "ended succeeded"},
		{name: "kept change", state: kept, says: "its worktree /state/worktrees/kept"},
		{name: "in flight", state: inFlight, says: "the item's claim and a developer slot"},
	} {
		t.Run(refused.name, func(t *testing.T) {
			t.Parallel()
			says := runstate.CauseClearedRefusal(refused.state)
			if !strings.Contains(says, refused.says) {
				t.Fatalf("refusal = %q, want it to say %q", says, refused.says)
			}
			if refused.name != "kept change" && !strings.Contains(says, runstate.CauseClearedAnswers) {
				t.Fatalf("refusal = %q, want it to name the two kinds it answers", says)
			}
		})
	}

	// An item the target branch is not ready for names no run, and has no
	// attempt for the decision to settle.
	docket, err := runstate.NewDocketStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("NewDocketStore() error = %v", err)
	}
	if _, err := docket.RecordOnce(triage.Entry{
		SchemaVersion: triage.SchemaVersion, Key: triage.UnreadyKey(causeClearedItem, []string{"file"}), Class: triage.ClassUnreadyItem,
		ProductID: "yoyodyne", WorkItemID: causeClearedItem, RecordedAt: died,
		Unready: &triage.Unready{ReadAt: died, Prerequisites: []triage.Prerequisite{
			{Kind: "file", Missing: "the schema file is not on the target branch", Evidence: "read of the target branch"},
		}},
	}); err != nil {
		t.Fatalf("RecordOnce(unready) error = %v", err)
	}
	closer := conversationDocketLog{store: docket, clock: stoppedClock{at: died.Add(time.Minute)}, revisitAfter: 2 * time.Hour}
	if closed, err := closer.Close(context.Background(), causeClearedClosure("", causeClearedItem, triage.ClassUnstartedAttempt)); err != nil || closed != 0 {
		t.Fatalf("Close() = %d, %v, want nothing settled on an item the target branch is not ready for", closed, err)
	}
}
