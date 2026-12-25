package runstate

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

// stoppedHeaderRun is a weekly header landing that stopped at its checks,
// recorded under its own run identifier as the harness records it, with its
// stop on its record.
func stoppedHeaderRun(t *testing.T) *listedRun {
	t.Helper()
	root := t.TempDir()
	runs, err := NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	commit := strings.Repeat("1", 40)
	landing := HeaderLanding{Week: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), TargetCommit: commit,
		Moves: []HeaderMove{{DocumentID: "queue", Path: "docs/designs/queue.md", From: commit, To: strings.Repeat("2", 40)}}}
	running := testState(t, StatusRunning)
	running.RunID = landing.RunID()
	running.WorkItemID = landing.WorkItemID()
	running.WorkItemTitle = "Bringing 1 document header(s) up to date for the week of December 21, 2026"
	running.Headers = &landing
	running.Phase = PhaseChecking
	running.TargetBranch = "main"
	running.Branch = "yoyodyne/headers/2026-12-21"
	running.WorktreePath = "/state/worktrees/headers"
	running.BaseCommit = commit
	running.HarnessCommit = strings.Repeat("c", 40)
	running.ReviewSessionID, running.ReviewModel = "review-1", "opus"
	if err := runs.Create(running); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	run := &listedRun{root: root, runs: runs, docket: newTestDocketStore(t, root), state: reload(t, runs, running.RunID)}
	run.state.CheckFailure = &CheckFailure{Command: "make test", ExitCode: 2, Output: "FAIL"}
	run.stop(t, run.state.StartedAt.Add(time.Hour), StopChecks)
	return run
}

// A run recorded under its own run identifier names itself as its item; a
// document publication, recorded the same way, has its own two decisions, and
// a run of a work item does not.
func TestARunRecordedUnderItselfNamesItselfAsItsItem(t *testing.T) {
	t.Parallel()
	headers := stoppedHeaderRun(t).state
	if !headers.NamesItselfAsItem() {
		t.Fatalf("the weekly header landing %s (item %s) does not name itself as its item", headers.RunID, headers.WorkItemID)
	}
	item := testState(t, StatusFailed)
	if item.NamesItselfAsItem() {
		t.Fatalf("a run of work item %s names itself as its item", item.WorkItemID)
	}
	document := headers
	document.Headers, document.Document = nil, &DocumentPublication{}
	if document.NamesItselfAsItem() {
		t.Fatal("a document publication is answered as a run naming itself, not by its own decisions")
	}
}

// The list offers a stopped run recorded under itself exactly the decisions
// that ask nothing of a work item, a wait and an escalation, and the one check
// on a decision refuses every other one saying why, before anything is
// recorded.
func TestAStoppedHeaderLandingIsOfferedOnlyAWaitOrAnEscalation(t *testing.T) {
	t.Parallel()
	run := stoppedHeaderRun(t)
	accepted, refused := run.runs.DecisionsAccepted(run.state)
	if !slices.Equal(accepted, []string{TriageDecisionWait, TriageDecisionEscalate}) {
		t.Fatalf("accepted = %v, want only a wait and an escalation", accepted)
	}
	for _, decision := range []string{TriageDecisionRepair, TriageDecisionRerun, TriageDecisionRescope, TriageDecisionRetireKeptChange} {
		if why := refused[decision]; !strings.Contains(why, "recorded under its own run identifier rather than a work item") || !strings.Contains(why, "next week's header landing") {
			t.Fatalf("%s refused for %q, want it to say the run has no work item and next week's landing redoes it", decision, why)
		}
	}
	for _, decision := range []string{TriageDecisionWait, TriageDecisionEscalate} {
		if err := checkDecision(run, decision, bound(t, run.state), developmentManager); err != nil {
			t.Fatalf("%s on the stopped header landing was refused: %v", decision, err)
		}
	}
	err := checkDecision(run, TriageDecisionRerun, bound(t, run.state), developmentManager)
	if err == nil || !strings.Contains(err.Error(), "nothing was recorded") || !strings.Contains(err.Error(), "wait, escalate") {
		t.Fatalf("a re-run of the stopped header landing = %v, want it refused naming the two that are accepted", err)
	}
}

// A wait or an escalation on a stopped run recorded under itself is kept on
// the run's own record, and the list reads it there: the run's entry is shown
// closed by that decision, with her reason.
func TestADecisionOnAStoppedHeaderLandingIsKeptOnItsRecordAndSettlesItsEntry(t *testing.T) {
	t.Parallel()
	for _, decision := range []string{TriageDecisionWait, TriageDecisionEscalate} {
		t.Run(decision, func(t *testing.T) {
			t.Parallel()
			run := stoppedHeaderRun(t)
			decided := onRun(t, run, decision)
			decidedAt := run.state.StartedAt.Add(2 * time.Hour)
			if decision == TriageDecisionWait {
				answer := *decided.Answer
				answer.RevisitAfter = decidedAt.Add(24 * time.Hour)
				decided.Answer = &answer
			}
			if _, err := run.runs.RecordTriageDecision(context.Background(), run.state.WorkItemID, decided, decidedAt); err != nil {
				t.Fatalf("RecordTriageDecision() error = %v", err)
			}
			recorded, found := standingOnRecord(t, run)
			if !found || recorded.Decision != decision || recorded.Reason != decided.Reason {
				t.Fatalf("run record keeps %+v (%v), want the %s with her reason", recorded, found, decision)
			}
			listed := run.list(t, decidedAt.Add(time.Minute))
			seen := false
			for _, entry := range listed {
				if entry.RunID != run.state.RunID {
					continue
				}
				seen = true
				if entry.Closed == nil || entry.Closed.Decision != decision || entry.Closed.Reason != decided.Reason {
					t.Fatalf("entry %s closed by %+v, want the %s kept on the run's record", entry.Key, entry.Closed, decision)
				}
			}
			if !seen {
				t.Fatalf("the stopped header landing is not on the list: %+v", listed)
			}
		})
	}
}
