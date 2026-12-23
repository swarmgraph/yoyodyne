package runstate

// A decision about a stopped document publication is bound to that
// publication's date and settles every entry of it on the development
// manager's list (docs/designs/stopped-runs-decisions.md, section 6, point 3).

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// retiredPublication is one of the document publications the development
// manager retired and was then handed again as undecided, as its records stood:
// a review that escalated the document, the stop it made, the docket line an
// earlier build wrote for it some time after, and her retirement, recorded on
// the run before decisions named their publication's date and in the decision
// log a moment later.
type retiredPublication struct {
	name                      string
	stopped, lined            time.Time
	decided, logged, relisted time.Time
}

func at(t *testing.T, moment string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339Nano, moment)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// retiredPublications are runs c2059fd7, 7fe97bab and 0a205689, at the moments
// their records carry. c2059fd7 was retired at 15:27 PST on December 18 and
// listed again on December 20; the other two were retired in November.
func retiredPublications(t *testing.T) []retiredPublication {
	return []retiredPublication{
		{name: "c2059fd7", stopped: at(t, "2026-12-03T15:30:09.687296Z"), lined: at(t, "2026-12-03T17:30:20.896835Z"),
			decided: at(t, "2026-12-18T23:27:30.009987Z"), logged: at(t, "2026-12-18T23:27:30.11673Z"), relisted: at(t, "2026-12-20T11:10:00Z")},
		{name: "7fe97bab", stopped: at(t, "2026-11-22T03:35:42.07112Z"), lined: at(t, "2026-11-22T04:47:05.700704Z"),
			decided: at(t, "2026-11-22T04:55:57.725294Z"), logged: at(t, "2026-11-22T04:56:09.899032Z"), relisted: at(t, "2026-12-20T11:10:00Z")},
		{name: "0a205689", stopped: at(t, "2026-11-22T04:25:06.931139Z"), lined: at(t, "2026-11-22T06:39:52.697921Z"),
			decided: at(t, "2026-11-22T06:44:19.5Z"), logged: at(t, "2026-11-22T06:44:19.988722Z"), relisted: at(t, "2026-12-20T11:10:00Z")},
	}
}

// stopEscalated ends a document run as the reviewer ended these: it refused
// the document and escalated, with the run's pull request open.
func (d documentRuns) stopEscalated(t *testing.T, state State, stopped time.Time) State {
	t.Helper()
	state.Status, state.StopClass, state.Phase = StatusFailed, StopReview, PhaseReviewing
	state.Failure = "review: the independent reviewer refused the document: no repair round can fix it"
	state.Branch, state.WorktreePath, state.BaseCommit = "yoyodyne/document/retired", "/state/worktrees/retired", strings.Repeat("a", 40)
	state.ProviderSessionID, state.ProviderModel = "session-developer", "opus"
	state.ReviewSessionID, state.ReviewModel = "session-reviewer", "opus"
	state.ReviewDecision, state.ReviewSummary = ReviewEscalate, "no repair round can fix it"
	state.UpdatedAt, state.CompletedAt = stopped, &stopped
	state.PullRequest = &PullRequest{Remote: "origin", Branch: state.Branch, Number: 3581,
		URL: "https://github.example/pull/3581", HeadCommit: strings.Repeat("d", 40), State: "OPEN"}
	return d.save(t, state)
}

// retire records her retirement on the run as the build before this one did,
// naming no publication date, with its pull request closed.
func (d documentRuns) retire(t *testing.T, state State, decided time.Time) State {
	t.Helper()
	state.PullRequest.State = "CLOSED"
	state.DocumentDecision = &DocumentDecision{Decision: DocumentDecisionRetire, Reason: "a retry would land the same refused text",
		DecidedBy: "the development manager in conversation chat-9d5975d3dea491428cf7f5882ab19202 at turn 5627", DecidedAt: decided, PullRequestClosed: true}
	state.UpdatedAt = decided
	return d.save(t, state)
}

// The retired stuck publications of runs c2059fd7, 7fe97bab and 0a205689 are
// never listed again: the escalation their stop makes on the record, under a
// key of its own that no decision in the log names, is settled by the
// retirement as the stopped run's entry is, and stays settled however late the
// list is read.
func TestARetiredStuckPublicationIsNeverListedAgain(t *testing.T) {
	t.Parallel()
	for _, retired := range retiredPublications(t) {
		t.Run(retired.name, func(t *testing.T) {
			t.Parallel()
			d := newDocumentRuns(t)
			state := d.stopEscalated(t, d.start(t, "document-"+retired.name, 0, retired.stopped.Add(-time.Hour)), retired.stopped)
			line, made := documentEntryOf(state)
			if !made {
				t.Fatalf("the stopped publication makes no entry: %+v", state)
			}
			line.RecordedAt = retired.lined
			if _, err := d.docket.RecordOnce(line); err != nil {
				t.Fatalf("RecordOnce() error = %v", err)
			}
			state = d.retire(t, state, retired.decided)
			logged := testDocketClosure(line, DocumentDecisionRetire)
			logged.ClosedAt, logged.DecidedBy = retired.logged, state.DocumentDecision.DecidedBy
			if _, err := d.docket.Decide(logged); err != nil {
				t.Fatalf("Decide() error = %v", err)
			}
			for _, now := range []time.Time{retired.logged.Add(time.Minute), retired.relisted, retired.relisted.AddDate(1, 0, 0)} {
				listed, err := d.docket.WithStuckMergeAge(24 * time.Hour).WithClock(func() time.Time { return now }).List()
				if err != nil {
					t.Fatalf("List() error = %v", err)
				}
				escalated := false
				for _, entry := range listed {
					if entry.RunID != state.RunID {
						continue
					}
					escalated = escalated || entry.Class == triage.ClassEscalation
					if entry.Closed == nil || !entry.Closed.Holds(now) {
						t.Fatalf("at %s the %s entry %s is open (closed by %+v), want her retirement standing over it", now, entry.Class, entry.Key, entry.Closed)
					}
				}
				if !escalated {
					t.Fatalf("at %s listed = %+v, want the escalation the record makes listed and settled", now, listed)
				}
			}
			if entry, _ := indexEntryOf(t, d.runs, state.RunID); entry.DocumentListed {
				t.Fatalf("index entry = %+v, want a retired publication not named as a document run the list shows", entry)
			}
		})
	}
}

// A decision about a document publication is bound to that publication's date:
// it settles entries dated no later, and none dated after. One recorded before
// decisions named the date is bound to the latest stop made by the time it was
// decided.
func TestADocumentDecisionSettlesItsPublicationAndNoLaterOne(t *testing.T) {
	t.Parallel()
	stopped := time.Date(2026, 12, 3, 15, 30, 0, 0, time.UTC)
	decided := stopped.Add(15 * 24 * time.Hour)
	later := decided.Add(time.Hour)
	state := State{Document: &DocumentPublication{}, CompletedAt: &stopped, UpdatedAt: decided,
		Stops:            []RunStop{{Attempt: 1, StoppedAt: stopped}},
		DocumentDecision: &DocumentDecision{Decision: DocumentDecisionRetire, DecidedAt: decided}}
	if !state.DocumentDecisionSettles(stopped) || !state.DocumentDecisionSettles(stopped.Add(-time.Hour)) || state.DocumentDecisionSettles(stopped.Add(time.Second)) {
		t.Fatal("a decision recorded before decisions named their date must settle the stop it was decided on and nothing after it")
	}
	// A stop made after the decision is a later publication.
	state.Stops = append(state.Stops, RunStop{Attempt: 2, StoppedAt: later})
	state.CompletedAt, state.UpdatedAt = &later, later
	if state.DocumentDecisionSettles(later) || !state.DocumentDecisionSettles(stopped) {
		t.Fatal("a decision about one publication must not settle a later one")
	}
	// A decision naming its publication is bound to that date, whatever the run
	// is dated by when the list is read again.
	state.DocumentDecision.PublicationAt = stopped
	if !state.DocumentDecisionSettles(stopped) || state.DocumentDecisionSettles(later) {
		t.Fatal("a decision naming its publication's date must settle that publication and no later one")
	}
	if (State{DocumentDecision: state.DocumentDecision}).DocumentDecisionSettles(stopped) {
		t.Fatal("a run that publishes no document is settled by no document decision")
	}
}
