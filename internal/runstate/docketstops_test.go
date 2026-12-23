package runstate

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// listedRun is a run with a record in the same state root as the docket, so the
// docket's one listing function can work its stops out from it.
type listedRun struct {
	root   string
	runs   *Store
	docket *DocketStore
	state  State
}

const listedRunTitle = "Stopped runs are listed from their records"

func newListedRun(t *testing.T) *listedRun {
	t.Helper()
	root := t.TempDir()
	runs, err := NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	running := testState(t, StatusRunning)
	running.WorkItemTitle = listedRunTitle
	running.Phase = PhaseChecking
	running.Branch = "yoyodyne/task/listed"
	running.WorktreePath = "/state/worktrees/listed"
	running.BaseCommit = strings.Repeat("a", 40)
	running.HarnessCommit = strings.Repeat("c", 40)
	if err := runs.Create(running); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	return &listedRun{root: root, runs: runs, docket: newTestDocketStore(t, root), state: reload(t, runs, running.RunID)}
}

// stop stops the run at a moment, as the pipeline does.
func (r *listedRun) stop(t *testing.T, at time.Time, class StopClass) {
	t.Helper()
	if err := r.runs.Save(stopAt(r.state, at, class)); err != nil {
		t.Fatalf("Save() of the stop error = %v", err)
	}
	r.state = reload(t, r.runs, r.state.RunID)
}

// resume takes the stopped run up again, as a repair or the harness's own
// continuation does.
func (r *listedRun) resume(t *testing.T) {
	t.Helper()
	resumed := r.state
	resumed.StopClass, resumed.CompletedAt, resumed.Blocker, resumed.CheckFailure = "", nil, "", nil
	resumed.Status = StatusRunning
	if err := r.runs.ReserveLive(context.Background(), resumed, 4); err != nil {
		t.Fatalf("ReserveLive() error = %v", err)
	}
	r.state = reload(t, r.runs, r.state.RunID)
}

// line docketes the run's current stop as the harness does today, a moment
// after it stopped.
func (r *listedRun) line(t *testing.T, at time.Time) triage.Entry {
	t.Helper()
	entry := testDocketEntry(r.state.RunID, r.state.WorkItemID)
	entry.WorkItemTitle = listedRunTitle
	entry.RecordedAt = at
	if _, err := r.docket.RecordOnce(entry); err != nil {
		t.Fatalf("RecordOnce() error = %v", err)
	}
	return entry
}

func (r *listedRun) decide(t *testing.T, decision string, at time.Time, by string, adjust func(*triage.Closure)) {
	t.Helper()
	closure := testDocketClosure(testDocketEntry(r.state.RunID, r.state.WorkItemID), decision)
	closure.ClosedAt, closure.DecidedBy = at, by
	if adjust != nil {
		adjust(&closure)
	}
	if _, err := r.docket.Decide(closure); err != nil {
		t.Fatalf("Decide(%s) error = %v", decision, err)
	}
}

func (r *listedRun) list(t *testing.T, now time.Time) []triage.Entry {
	t.Helper()
	listed, err := r.docket.WithClock(func() time.Time { return now }).List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	return listed
}

func stopsOf(listed []triage.Entry, runID string) []triage.Entry {
	var stops []triage.Entry
	for _, entry := range listed {
		if entry.RunID == runID && entry.Class == triage.ClassStoppedRun {
			stops = append(stops, entry)
		}
	}
	return stops
}

// A run that stops, is repaired and stops again is two entries: the second is
// worked out from its record alone, says what the item is, why it stopped in
// plain words, how long it has waited, whether the change is kept and the
// budget beside it, and a decision made after it is its own.
func TestASecondStopOfOneRunIsASecondEntry(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	first := run.state.StartedAt.Add(time.Hour)
	run.stop(t, first, StopChecks)
	run.line(t, first.Add(time.Minute))
	run.decide(t, TriageDecisionRepair, first.Add(2*time.Minute), "the development manager in conversation chat-1", nil)
	run.resume(t)
	second := first.Add(2 * time.Hour)
	run.stop(t, second, StopReviewBudget)

	now := second.Add(90 * time.Minute)
	stops := stopsOf(run.list(t, now), run.state.RunID)
	if len(stops) != 2 {
		t.Fatalf("listed %d stops of the run, want two: %+v", len(stops), stops)
	}
	latest, earlier := stops[0], stops[1]
	if latest.Stop == nil || !latest.Stop.StoppedAt.Equal(second) || latest.Closed != nil || !latest.Undecided(now) {
		t.Fatalf("latest = %+v, want the second stop, listed first and undecided", latest)
	}
	if earlier.Stop == nil || !earlier.Stop.StoppedAt.Equal(first) || earlier.Closed == nil || earlier.Closed.Decision != TriageDecisionRepair {
		t.Fatalf("earlier = %+v, want the first stop carrying its repair", earlier)
	}
	// The stop the run is stopped on now is built from the record as it stands,
	// so its blocker is what says why it stopped.
	if !strings.Contains(latest.Blocker+latest.Failure, string(StopReviewBudget)) || latest.WorkItemTitle != listedRunTitle {
		t.Fatalf("latest = %+v, want what the record says of the second stop", latest)
	}
	rendered := latest.Render()
	for _, want := range []string{listedRunTitle, run.state.WorkItemID, "outside the work", "has waited 1 hour 30 minutes", "the change is kept", "the item's triage record is joined only where the docket is built"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("the entry does not say %q:\n%s", want, rendered)
		}
	}
	// The bare listing does not read the item's triage record, so it says so
	// rather than showing zeros as the item's budget; the docket's build joins
	// the real figures (orchestrator's TestASecondStopListedFromItsRecordCarriesTheItemsBudget).
	if latest.CountersProblem == "" || latest.Counters.RepairGrantsCap != 0 {
		t.Fatalf("latest counters = %+v, problem %q, want them marked unread", latest.Counters, latest.CountersProblem)
	}
	if folded := triage.Fold(stops); len(folded) != 2 {
		t.Fatalf("folding the two stops left %d entries, want two stops kept apart", len(folded))
	}

	// A decision made now is about the second stop, not the first.
	run.decide(t, TriageDecisionRerun, now, "the development manager in conversation chat-2", nil)
	stops = stopsOf(run.list(t, now), run.state.RunID)
	if stops[0].Closed == nil || stops[0].Closed.Decision != TriageDecisionRerun || stops[1].Closed.Decision != TriageDecisionRepair {
		t.Fatalf("stops = %+v, want the re-run on the second stop and the repair still on the first", stops)
	}
}

// A wait on the first stop takes nothing off a stop the run made after it.
func TestAWaitOnTheFirstStopLeavesTheSecondListed(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	first := run.state.StartedAt.Add(time.Hour)
	run.stop(t, first, StopChecks)
	run.line(t, first.Add(time.Minute))
	run.decide(t, TriageDecisionWait, first.Add(2*time.Minute), "the development manager in conversation chat-1", func(wait *triage.Closure) {
		wait.RevisitAfter = first.Add(72 * time.Hour)
	})
	run.resume(t)
	second := first.Add(3 * time.Hour)
	run.stop(t, second, StopChecks)

	now := second.Add(time.Minute)
	stops := stopsOf(run.list(t, now), run.state.RunID)
	if len(stops) != 2 || !stops[0].Undecided(now) || stops[0].Closed != nil || !stops[1].WaitStands(now) {
		t.Fatalf("stops = %+v, want the second undecided and the wait standing on the first only", stops)
	}
}

// A wait recorded on a stop holds on every read until the moment it names, and
// the stop is a question again once that moment has come.
func TestAWaitOnAStopIsHonouredOnEveryReadUntilItEnds(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	stopped := run.state.StartedAt.Add(time.Hour)
	run.stop(t, stopped, StopChecks)
	run.line(t, stopped.Add(time.Minute))
	revisit := stopped.Add(24 * time.Hour)
	run.decide(t, TriageDecisionWait, stopped.Add(2*time.Minute), "the development manager in conversation chat-1", func(wait *triage.Closure) {
		wait.RevisitAfter = revisit
	})
	for _, now := range []time.Time{stopped.Add(time.Hour), stopped.Add(12 * time.Hour)} {
		for read := range 2 {
			stops := stopsOf(run.list(t, now), run.state.RunID)
			if len(stops) != 1 || !stops[0].WaitStands(now) || stops[0].Undecided(now) {
				t.Fatalf("read %d at %s: stops = %+v, want the wait still holding", read, now, stops)
			}
		}
	}
	after := revisit.Add(time.Minute)
	if stops := stopsOf(run.list(t, after), run.state.RunID); len(stops) != 1 || !stops[0].Undecided(after) {
		t.Fatalf("stops = %+v, want the stop a question again once the wait ended", stops)
	}
}

// A wait the harness then carried out a continuation over is never shown as
// waiting: the latest closure is the harness taking the run on.
func TestADecisionCarriedOutIsNeverShownAsWaiting(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	stopped := run.state.StartedAt.Add(time.Hour)
	run.stop(t, stopped, StopChecks)
	entry := run.line(t, stopped.Add(time.Minute))
	run.decide(t, TriageDecisionWait, stopped.Add(2*time.Minute), "the development manager in conversation chat-1", func(wait *triage.Closure) {
		wait.RevisitAfter = stopped.Add(72 * time.Hour)
	})
	taken := testDocketClosure(entry, triage.ResumedDecision)
	taken.ClosedAt, taken.DecidedBy = stopped.Add(time.Hour), "the harness"
	if closed, err := run.docket.Close(taken); err != nil || !closed {
		t.Fatalf("Close() = %t, %v", closed, err)
	}
	now := stopped.Add(2 * time.Hour)
	stops := stopsOf(run.list(t, now), run.state.RunID)
	if len(stops) != 1 || stops[0].Closed == nil || stops[0].Closed.Decision != triage.ResumedDecision || stops[0].WaitStands(now) {
		t.Fatalf("stops = %+v, want the carried out decision shown, not the wait", stops)
	}
}

// A later decision or wait on the same stop replaces the earlier one, as when
// the development manager is answered in two Slack threads about one stop.
func TestALaterDecisionOnTheSameStopReplacesTheEarlierOne(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	stopped := run.state.StartedAt.Add(time.Hour)
	run.stop(t, stopped, StopChecks)
	run.line(t, stopped.Add(time.Minute))
	run.decide(t, TriageDecisionWait, stopped.Add(2*time.Minute), "the development manager in Slack thread 1700000000.000100", func(wait *triage.Closure) {
		wait.RevisitAfter = stopped.Add(72 * time.Hour)
		wait.Reason = "waiting on the tracker fix"
	})
	run.decide(t, TriageDecisionWait, stopped.Add(3*time.Minute), "the development manager in Slack thread 1700000000.000200", func(wait *triage.Closure) {
		wait.RevisitAfter = stopped.Add(24 * time.Hour)
		wait.Reason = "waiting for the provider to come back"
	})
	now := stopped.Add(4 * time.Minute)
	stops := stopsOf(run.list(t, now), run.state.RunID)
	if len(stops) != 1 || stops[0].Closed == nil || !strings.Contains(stops[0].Closed.DecidedBy, "000200") || !stops[0].Closed.RevisitAfter.Equal(stopped.Add(24*time.Hour)) {
		t.Fatalf("stops = %+v, want the second thread's wait standing", stops)
	}
	run.decide(t, TriageDecisionRepair, stopped.Add(5*time.Minute), "the development manager in Slack thread 1700000000.000100", nil)
	if stops = stopsOf(run.list(t, now.Add(2*time.Minute)), run.state.RunID); len(stops) != 1 || stops[0].Closed.Decision != TriageDecisionRepair {
		t.Fatalf("stops = %+v, want the repair that replaced the wait", stops)
	}
}

// A stop the docket has a line for and the run record keeps is one entry, with
// the record's account of it, the line's time, and the stop as the record keeps
// it, however many processes wrote the line.
func TestAStopOnALineAndOnTheRunRecordIsListedOnce(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	stopped := run.state.StartedAt.Add(time.Hour)
	run.stop(t, stopped, StopChecks)
	written := run.line(t, stopped.Add(time.Minute))
	// A second process racing the first writes the same stop again.
	raced := written
	raced.RecordedAt = stopped.Add(2 * time.Minute)
	encoded, err := encodeDocketEntry(raced)
	if err != nil {
		t.Fatal(err)
	}
	if err := run.docket.append(run.docket.Path(), "docket entry", encoded); err != nil {
		t.Fatal(err)
	}
	stops := stopsOf(run.list(t, stopped.Add(time.Hour)), run.state.RunID)
	if len(stops) != 1 || stops[0].Blocker != run.state.Blocker || !stops[0].RecordedAt.Equal(written.RecordedAt) ||
		stops[0].Stop == nil || !stops[0].Stop.StoppedAt.Equal(stopped) || stops[0].Stop.Cause != StopCauseWork.Name() {
		t.Fatalf("stops = %+v, want the one stop with its record's account, its line's time and its record's stop", stops)
	}
}

// A run whose record will not read keeps its entry, marked as unreadable.
func TestARunWhoseRecordCannotBeReadStaysListedMarkedUnreadable(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	stopped := run.state.StartedAt.Add(time.Hour)
	run.stop(t, stopped, StopChecks)
	run.line(t, stopped.Add(time.Minute))
	path, err := run.runs.statePath(run.state.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	stops := stopsOf(run.list(t, stopped.Add(time.Hour)), run.state.RunID)
	if len(stops) != 1 || !strings.Contains(stops[0].RunUnreadable, run.state.RunID) ||
		!strings.Contains(stops[0].Render(), "The run's record could not be read") {
		t.Fatalf("stops = %+v, want the line listed and marked unreadable", stops)
	}
}

// An entry whose run's other files were cleaned up is still listed: from its
// record where only the record is left, and from its lines where the record has
// gone too. Both stops have their lines, as the harness writes them: the first
// as the run stopped, and the second once a decision settled the first and the
// run stopped again. So with the record gone the latest stop is still listed,
// undecided, rather than the run reading as settled by the first stop's repair.
// (The harness writing that second line is the orchestrator's
// TestASecondStopKeepsItsLineSoAnUnreadableRecordLeavesItListed.)
func TestAnEntryWhoseRunsOtherFilesWereCleanedUpIsStillListed(t *testing.T) {
	t.Parallel()
	stopped := time.Date(2026, 8, 14, 13, 0, 0, 0, time.UTC)
	for _, recordGone := range []bool{false, true} {
		run := newListedRun(t)
		run.stop(t, stopped, StopChecks)
		run.line(t, stopped.Add(time.Minute))
		run.decide(t, TriageDecisionRepair, stopped.Add(2*time.Minute), "the development manager in conversation chat-1", nil)
		run.resume(t)
		run.stop(t, stopped.Add(time.Hour), StopChecks)
		if created, err := run.docket.RecordOnce(func() triage.Entry {
			second := testDocketEntry(run.state.RunID, run.state.WorkItemID)
			second.RecordedAt = stopped.Add(time.Hour + time.Minute)
			return second
		}()); err != nil || !created {
			t.Fatalf("RecordOnce() of the second stop = %t, %v, want its line written after the decision on the first", created, err)
		}
		removing := []func(string) (string, error){run.runs.eventPath}
		if recordGone {
			removing = append(removing, run.runs.statePath)
		}
		for _, path := range removing {
			file, err := path(run.state.RunID)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
		now := stopped.Add(2 * time.Hour)
		stops := stopsOf(run.list(t, now), run.state.RunID)
		if len(stops) == 0 || stops[0].RunUnreadable != "" || !stops[0].Undecided(now) ||
			!stops[0].RecordedAt.After(stopped.Add(time.Hour)) {
			t.Fatalf("record gone %t: stops = %+v, want the latest stop listed first and undecided", recordGone, stops)
		}
		// With the record there, both stops are listed, the first carrying its
		// repair. With it gone, the lines alone list one entry per key, the
		// latest stop, as they always have; the settled first stop asks nothing.
		want := 2
		if recordGone {
			want = 1
		}
		if len(stops) != want || (!recordGone && (stops[1].Closed == nil || stops[1].Closed.Decision != TriageDecisionRepair)) {
			t.Fatalf("record gone %t: stops = %+v, want %d listed", recordGone, stops, want)
		}
	}
}

// The three kinds that keep their lines are listed through the one function,
// and listing the Lead Product Manager's decision about a run in progress
// writes nothing on that run's record.
func TestTheKindsKeptOnTheirLinesAreListedThroughTheOneFunction(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	at := run.state.StartedAt.Add(time.Hour)
	unready := triage.Entry{
		SchemaVersion: triage.SchemaVersion,
		Key:           triage.UnreadyKey("yoyodyne-unready", []string{"forbidden-by-ruling"}),
		Class:         triage.ClassUnreadyItem,
		ProductID:     "yoyodyne",
		WorkItemID:    "yoyodyne-unready",
		RecordedAt:    at,
		Unready: &triage.Unready{ReadAt: at, Prerequisites: []triage.Prerequisite{{
			Kind: "forbidden-by-ruling", Missing: "a design that has not landed", Evidence: "the item says so", Decides: "the development manager",
		}}},
	}
	failure := "repository is not ready for an isolated run: the primary checkout has uncommitted changes"
	attempt := triage.Entry{
		SchemaVersion: triage.SchemaVersion,
		Key:           triage.AttemptKey("yoyodyne-attempt", failure),
		Class:         triage.ClassUnstartedAttempt,
		ProductID:     "yoyodyne",
		WorkItemID:    "yoyodyne-attempt",
		RecordedAt:    at,
		Failure:       failure,
		Attempt:       &triage.Attempt{SelectedBecause: "first in the order"},
	}
	decision := triage.Entry{
		SchemaVersion: triage.SchemaVersion,
		Key:           triage.ProductDecisionKey(run.state.RunID, triage.ProductSuperseded),
		Class:         triage.ClassProductDecision,
		ProductID:     "yoyodyne",
		RunID:         run.state.RunID,
		WorkItemID:    run.state.WorkItemID,
		RecordedAt:    at,
		ProductDecision: &triage.ProductDecision{
			Decision: triage.ProductSuperseded, Reason: "another item does this work", SupersededBy: "yoyodyne-other",
			DecidedBy: "the Lead Product Manager", RunStatus: string(StatusRunning), RunReadAt: at, RunInFlight: true,
		},
	}
	for _, entry := range []triage.Entry{unready, attempt, decision} {
		if _, err := run.docket.RecordOnce(entry); err != nil {
			t.Fatalf("RecordOnce(%s) error = %v", entry.Class, err)
		}
	}
	path, err := run.runs.statePath(run.state.RunID)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	listed := run.list(t, at.Add(time.Hour))
	found := map[triage.Class]bool{}
	for _, entry := range listed {
		found[entry.Class] = true
	}
	for _, class := range []triage.Class{triage.ClassUnreadyItem, triage.ClassUnstartedAttempt, triage.ClassProductDecision} {
		if !found[class] {
			t.Fatalf("listed = %+v, want an entry of class %s", listed, class)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("listing the docket wrote on the run's record")
	}
}
