package runstate

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// A run that died before it took its item, and an escalation, are listed from
// the run's record through the one listing function, as a stopped run is
// (docs/designs/stopped-runs-design.md, step 2).

const (
	escalationReason = "the acceptance criteria contradict the design the item cites"
	unstartedFailure = "claim the work item: the tracker refused the claim"
)

// escalate ends the run as a developer's escalation ends it: succeeded with
// nothing integrated, the item raised as unmeetable in the developer's words.
func (r *listedRun) escalate(t *testing.T, at time.Time) {
	t.Helper()
	escalated := r.state
	escalated.Status = StatusSucceeded
	escalated.Phase = PhaseComplete
	escalated.StopClass = StopEscalated
	escalated.LandingOutcome = LandingEscalate
	escalated.LandingReason = escalationReason
	escalated.Blocker, escalated.CheckFailure = "", nil
	escalated.UpdatedAt = at
	escalated.CompletedAt = &at
	if err := r.runs.Save(escalated); err != nil {
		t.Fatalf("Save() of the escalation error = %v", err)
	}
	r.state = reload(t, r.runs, r.state.RunID)
}

// newUnstartedRun is a run that died before it took its item: reserved, never
// claimed, no worktree cut, failed with its own account of why.
func newUnstartedRun(t *testing.T, at time.Time) *listedRun {
	t.Helper()
	root := t.TempDir()
	runs, err := NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	reserved := testState(t, StatusRunning)
	reserved.WorkItemTitle = listedRunTitle
	if err := runs.Create(reserved); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	died := reload(t, runs, reserved.RunID)
	died.Status = StatusFailed
	died.Failure = unstartedFailure
	died.UpdatedAt = at
	died.CompletedAt = &at
	if err := runs.Save(died); err != nil {
		t.Fatalf("Save() of the death error = %v", err)
	}
	run := &listedRun{root: root, runs: runs, docket: newTestDocketStore(t, root), state: reload(t, runs, reserved.RunID)}
	if !run.state.DiedBeforeClaiming() || len(run.state.Stops) != 1 {
		t.Fatalf("state = %+v, want a run that died before claiming with its one stop recorded", run.state)
	}
	return run
}

// record writes a line on the docket as the harness writes it today.
func (r *listedRun) record(t *testing.T, entry triage.Entry) {
	t.Helper()
	if created, err := r.docket.RecordOnce(entry); err != nil || !created {
		t.Fatalf("RecordOnce(%s) = %t, %v", entry.Class, created, err)
	}
}

func (r *listedRun) decideOn(t *testing.T, key, decision string, at time.Time, adjust func(*triage.Closure)) {
	t.Helper()
	closure := triage.Closure{
		SchemaVersion: triage.ClosureSchemaVersion,
		Key:           key,
		ProductID:     "yoyodyne",
		RunID:         r.state.RunID,
		WorkItemID:    r.state.WorkItemID,
		Decision:      decision,
		Reason:        "decided from what the entry says",
		DecidedBy:     "the development manager in conversation chat-1",
		ClosedAt:      at,
	}
	if adjust != nil {
		adjust(&closure)
	}
	if _, err := r.docket.Decide(closure); err != nil {
		t.Fatalf("Decide(%s on %s) error = %v", decision, key, err)
	}
}

func entriesOf(listed []triage.Entry, runID string, class triage.Class) []triage.Entry {
	var found []triage.Entry
	for _, entry := range listed {
		if entry.RunID == runID && entry.Class == class {
			found = append(found, entry)
		}
	}
	return found
}

// An escalation no line was written for is listed from the run's record alone:
// who raised it, in their words, the stop and how long it has waited.
func TestAnEscalationIsListedFromItsRecordAlone(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	first := run.state.StartedAt.Add(time.Hour)
	run.stop(t, first, StopChecks)
	run.line(t, first.Add(time.Minute))
	run.decide(t, TriageDecisionRepair, first.Add(2*time.Minute), "the development manager in conversation chat-1", nil)
	run.resume(t)
	raised := first.Add(2 * time.Hour)
	run.escalate(t, raised)

	if lines, err := run.docket.Lines(); err != nil || len(entriesOf(lines, run.state.RunID, triage.ClassEscalation)) != 0 {
		t.Fatalf("Lines() = %+v, %v, want no escalation line", lines, err)
	}
	now := raised.Add(45 * time.Minute)
	escalations := entriesOf(run.list(t, now), run.state.RunID, triage.ClassEscalation)
	if len(escalations) != 1 {
		t.Fatalf("listed %d escalations, want one from the record", len(escalations))
	}
	escalation := escalations[0]
	if escalation.Key != triage.Key(triage.ClassEscalation, run.state.RunID) || escalation.Escalation == nil ||
		escalation.Escalation.RaisedBy != domain.RoleDeveloper || escalation.Escalation.Reason != escalationReason ||
		escalation.Stop == nil || !escalation.Stop.StoppedAt.Equal(raised) || !escalation.RecordedAt.Equal(raised) ||
		escalation.WorkItemTitle != listedRunTitle || escalation.CountersProblem == "" || !escalation.Undecided(now) {
		t.Fatalf("escalation = %+v, want the record's escalation, undecided, with its counters marked unread", escalation)
	}
	for _, want := range []string{listedRunTitle, escalationReason, "has waited 45 minutes"} {
		if rendered := escalation.Render(); !strings.Contains(rendered, want) {
			t.Fatalf("the entry does not say %q:\n%s", want, rendered)
		}
	}
	// The record says the stop is an escalation and nothing else: no stopped-run
	// entry is made up for it beside the first stop's.
	if stops := stopsOf(run.list(t, now), run.state.RunID); len(stops) != 1 || !stops[0].Stop.StoppedAt.Equal(first) {
		t.Fatalf("stopped-run entries = %+v, want only the first stop's", stops)
	}
	// A decision made against the entry the record gives is joined to it.
	run.decideOn(t, escalation.Key, TriageDecisionRescope, now, nil)
	if escalations = entriesOf(run.list(t, now), run.state.RunID, triage.ClassEscalation); len(escalations) != 1 ||
		escalations[0].Closed == nil || escalations[0].Closed.Decision != TriageDecisionRescope {
		t.Fatalf("escalations = %+v, want the one entry carrying the decision", escalations)
	}
}

// An escalation is one stop of its run: once the run is taken up again and
// stops again, the escalation about the earlier stop stands on its own beside
// the later stop rather than being folded beneath it.
func TestAnEscalationAboutAnEarlierStopIsNotFoldedBeneathALaterOne(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	raised := run.state.StartedAt.Add(time.Hour)
	run.escalate(t, raised)
	run.record(t, EscalationEntry(run.state, raised.Add(time.Minute)))
	run.decideOn(t, triage.Key(triage.ClassEscalation, run.state.RunID), TriageDecisionRepair, raised.Add(2*time.Minute), nil)
	taken := run.state
	taken.LandingOutcome, taken.LandingReason = "", ""
	run.state = taken
	run.resume(t)
	again := raised.Add(3 * time.Hour)
	run.stop(t, again, StopChecks)

	later := again.Add(time.Minute)
	listed := run.list(t, later)
	escalations, stops := entriesOf(listed, run.state.RunID, triage.ClassEscalation), stopsOf(listed, run.state.RunID)
	if len(escalations) != 1 || escalations[0].Closed == nil || escalations[0].Closed.Decision != TriageDecisionRepair ||
		escalations[0].Stop == nil || !escalations[0].Stop.StoppedAt.Equal(raised) ||
		len(stops) != 1 || !stops[0].Stop.StoppedAt.Equal(again) || !stops[0].Undecided(later) {
		t.Fatalf("escalations = %+v, stops = %+v, want the escalation decided and the later stop undecided", escalations, stops)
	}
	if folded := triage.Fold([]triage.Entry{stops[0], escalations[0]}); len(folded) != 2 {
		t.Fatalf("folding the later stop and the earlier escalation left %d entries, want both kept apart", len(folded))
	}
}

// A run that died before it took its item is listed as that from its record
// alone where the only line naming it was written for another kind: a re-run
// whose own docket write failed and that the docket's build then listed as a
// stopped run, say.
func TestARunThatDiedBeforeTakingItsItemIsListedFromItsRecordAlone(t *testing.T) {
	t.Parallel()
	died := time.Date(2026, 8, 14, 13, 0, 0, 0, time.UTC)
	run := newUnstartedRun(t, died)
	stopped := testDocketEntry(run.state.RunID, run.state.WorkItemID)
	stopped.RecordedAt = died.Add(time.Minute)
	run.record(t, stopped)

	now := died.Add(2 * time.Hour)
	listed := run.list(t, now)
	unstarted := entriesOf(listed, run.state.RunID, triage.ClassUnstartedRun)
	if len(unstarted) != 1 {
		t.Fatalf("listed = %+v, want one entry for the death from the record", listed)
	}
	entry := unstarted[0]
	if entry.Key != triage.Key(triage.ClassUnstartedRun, run.state.RunID) || entry.Failure != unstartedFailure ||
		entry.WorkItemTitle != listedRunTitle || entry.Blocker != "" || entry.Stop == nil || !entry.Stop.StoppedAt.Equal(died) ||
		!entry.RecordedAt.Equal(died) || !entry.Undecided(now) {
		t.Fatalf("entry = %+v, want the record's account of the death, undecided", entry)
	}
	if rendered := entry.Render(); !strings.Contains(rendered, unstartedFailure) || !strings.Contains(rendered, "has waited 2 hours") {
		t.Fatalf("the entry does not say why the run died or how long it has waited:\n%s", rendered)
	}
	// The two are one stop of one run, so the docket's build folds them into one.
	if folded := triage.Fold(entriesOf(listed, run.state.RunID, triage.ClassStoppedRun)); len(folded) != 1 {
		t.Fatalf("folded = %+v", folded)
	}
	if folded := triage.Fold(append(entriesOf(listed, run.state.RunID, triage.ClassStoppedRun), entry)); len(folded) != 1 {
		t.Fatalf("folding the two entries of one stop left %d, want one", len(folded))
	}
}

// Each kind with a line written for it, as the harness writes one today, is
// listed once, built from the record: the line keeps only when it was written,
// which the decisions are joined by. A second line raced in for the same stop
// changes nothing.
func TestEachKindWithAnOlderLineIsListedOnce(t *testing.T) {
	t.Parallel()
	died := time.Date(2026, 8, 14, 13, 0, 0, 0, time.UTC)
	unstarted := newUnstartedRun(t, died)
	escalated := newListedRun(t)
	raised := escalated.state.StartedAt.Add(time.Hour)
	escalated.escalate(t, raised)

	for _, tc := range []struct {
		name  string
		run   *listedRun
		line  triage.Entry
		check func(triage.Entry) bool
	}{
		{"died before taking its item", unstarted, func() triage.Entry {
			line := UnstartedRunEntry(unstarted.state, died.Add(time.Minute))
			// What an older build wrote: no title, and the failure in its own words.
			line.WorkItemTitle, line.Failure = "", "the run died before it claimed its item"
			return line
		}(), func(entry triage.Entry) bool {
			return entry.Failure == unstartedFailure && entry.WorkItemTitle == listedRunTitle
		}},
		{"escalation", escalated, func() triage.Entry {
			line := EscalationEntry(escalated.state, raised.Add(time.Minute))
			line.WorkItemTitle = ""
			line.Escalation.Reason = "the item cannot be met"
			return line
		}(), func(entry triage.Entry) bool {
			return entry.Escalation != nil && entry.Escalation.Reason == escalationReason && entry.WorkItemTitle == listedRunTitle
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := tc.run
			run.record(t, tc.line)
			raced := tc.line
			raced.RecordedAt = tc.line.RecordedAt.Add(time.Minute)
			encoded, err := encodeDocketEntry(raced)
			if err != nil {
				t.Fatal(err)
			}
			if err := run.docket.append(run.docket.Path(), "docket entry", encoded); err != nil {
				t.Fatal(err)
			}
			now := tc.line.RecordedAt.Add(time.Hour)
			listed := run.list(t, now)
			found := entriesOf(listed, run.state.RunID, tc.line.Class)
			if len(found) != 1 || len(listed) != 1 {
				t.Fatalf("listed = %+v, want the one %s entry", listed, tc.line.Class)
			}
			entry := found[0]
			if !tc.check(entry) || entry.Stop == nil || !entry.RecordedAt.Equal(tc.line.RecordedAt) || !entry.Undecided(now) {
				t.Fatalf("entry = %+v, want it built from the record, dated by its first line", entry)
			}
			// A decision made against the listing is joined to the one entry.
			run.decideOn(t, entry.Key, TriageDecisionRescope, now, nil)
			if found = entriesOf(run.list(t, now), run.state.RunID, tc.line.Class); len(found) != 1 || found[0].Closed == nil ||
				found[0].Closed.Decision != TriageDecisionRescope {
				t.Fatalf("after the decision: %+v, want the one entry carrying it", found)
			}
		})
	}
}

// A wait recorded on either kind keeps it off the list of open questions on
// every later read until the moment the wait names, and it is a question again
// once that moment has come.
func TestAWaitOnEitherKindHoldsOnEveryReadUntilItEnds(t *testing.T) {
	t.Parallel()
	died := time.Date(2026, 8, 14, 13, 0, 0, 0, time.UTC)
	unstarted := newUnstartedRun(t, died)
	unstarted.record(t, UnstartedRunEntry(unstarted.state, died.Add(time.Minute)))
	escalated := newListedRun(t)
	raised := escalated.state.StartedAt.Add(time.Hour)
	escalated.escalate(t, raised)
	escalated.record(t, EscalationEntry(escalated.state, raised.Add(time.Minute)))

	for _, tc := range []struct {
		name    string
		run     *listedRun
		class   triage.Class
		stopped time.Time
	}{
		{"died before taking its item", unstarted, triage.ClassUnstartedRun, died},
		{"escalation", escalated, triage.ClassEscalation, raised},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := tc.run
			key := triage.Key(tc.class, run.state.RunID)
			revisit := tc.stopped.Add(24 * time.Hour)
			run.decideOn(t, key, TriageDecisionWait, tc.stopped.Add(2*time.Minute), func(wait *triage.Closure) {
				wait.RevisitAfter = revisit
			})
			for _, now := range []time.Time{tc.stopped.Add(time.Hour), tc.stopped.Add(12 * time.Hour), revisit.Add(-time.Minute)} {
				for read := range 2 {
					found := entriesOf(run.list(t, now), run.state.RunID, tc.class)
					if len(found) != 1 || !found[0].WaitStands(now) || found[0].Undecided(now) {
						t.Fatalf("read %d at %s: %+v, want the wait still holding", read, now, found)
					}
				}
			}
			after := revisit.Add(time.Minute)
			if found := entriesOf(run.list(t, after), run.state.RunID, tc.class); len(found) != 1 || !found[0].Undecided(after) {
				t.Fatalf("%+v, want the entry a question again once the wait ended", found)
			}
		})
	}
}
