package runstate

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// A document run handed over, a re-run she decided that ended with no blocker,
// and a run stopped on her request are found from their run records with no
// line on the docket (docs/designs/stopped-runs-list.md, three more kinds the
// docket build still writes lines for).

// documentRuns is a state root holding document runs and the docket beside them.
type documentRuns struct {
	runs   *Store
	docket *DocketStore
}

func newDocumentRuns(t *testing.T) documentRuns {
	t.Helper()
	root := t.TempDir()
	runs, err := NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	return documentRuns{runs: runs, docket: newTestDocketStore(t, root)}
}

// start records one attempt of one write of the design, in flight.
func (d documentRuns) start(t *testing.T, writeID string, attempt int, started time.Time) State {
	t.Helper()
	publication := DocumentPublication{Candidate: confirmedRuling(t, "the ruling"),
		ConversationID: "chat-architect", WriteID: writeID, Turn: 1, Owner: domain.RoleArchitect,
		AuthorBackend: string(domain.BackendClaudeCode), AuthorModel: "opus"}
	state := testState(t, StatusRunning)
	state.RunID = publication.RunIDFor(attempt)
	state.WorkItemID, state.Document = state.RunID, &publication
	state.StartedAt, state.UpdatedAt = started, started
	if err := d.runs.Create(state); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	return reload(t, d.runs, state.RunID)
}

func (d documentRuns) save(t *testing.T, state State) State {
	t.Helper()
	if err := d.runs.Save(state); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	return reload(t, d.runs, state.RunID)
}

// stopHandedOver ends the run on its checks' time limit with its pull request
// open, and then, in a later write, hands it to the development manager.
func (d documentRuns) stopHandedOver(t *testing.T, state State, at time.Time) State {
	t.Helper()
	state.Status, state.StopClass, state.Phase = StatusFailed, StopChecks, PhaseChecking
	state.Failure = "the checks ran past their time limit"
	state.UpdatedAt, state.CompletedAt = at, &at
	state.PullRequest = &PullRequest{Remote: "origin", Branch: "yoyodyne/document/stopped", Number: 41,
		URL: "https://github.example/pull/41", HeadCommit: strings.Repeat("d", 40), State: "OPEN"}
	state = d.save(t, state)
	if stop, stopped := state.LatestStop(); !stopped || stop.Listed {
		t.Fatalf("stops = %+v, want one unmarked stop: the handover is written after it", state.Stops)
	}
	state.DocumentRetry = &DocumentRetry{HandedOver: true}
	state.Blocker = "Yoyodyne handed this document to the development manager"
	return d.save(t, state)
}

// A document run handed over is named by the index's field for document runs,
// listed with no line as the docket's build builds it, and leaves the field and
// the list once a later attempt of its document lands and its own pull request
// is recorded as superseded.
func TestAHandedOverDocumentRunIsListedWithNoLineUntilALaterAttemptLands(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	stopped := started.Add(time.Hour)
	d := newDocumentRuns(t)
	first := d.stopHandedOver(t, d.start(t, "document-4.1", 0, started), stopped)
	entry, _ := indexEntryOf(t, d.runs, first.RunID)
	if !entry.DocumentListed || entry.ListedStops || entry.DocumentWrite == nil || entry.DocumentWrite.Write != "document-4.1" {
		t.Fatalf("index entry = %+v, want it named as a document run the list shows, with its write", entry)
	}
	listed, err := d.docket.WithClock(func() time.Time { return stopped.Add(time.Minute) }).List()
	if err != nil || len(listed) != 1 {
		t.Fatalf("List() = %+v, %v; want the handed-over run", listed, err)
	}
	if got := listed[0]; got.Class != triage.ClassStoppedRun || got.Key != triage.Key(triage.ClassStoppedRun, first.RunID) ||
		got.Document == nil || got.Document.ID != "blocked-list-groups" || got.Document.PullRequest != 41 ||
		!got.RecordedAt.Equal(stopped) || got.CountersProblem != stopCountersUnread || got.Validate() != nil {
		t.Fatalf("entry = %+v (valid: %v), want a stopped run naming its document, dated when it stopped", got, got.Validate())
	}

	later := d.start(t, "document-5.1", 0, stopped.Add(time.Hour))
	landedAt := stopped.Add(2 * time.Hour)
	later.Status, later.Phase, later.UpdatedAt, later.CompletedAt = StatusSucceeded, PhaseIntegrating, landedAt, &landedAt
	later.Branch, later.WorktreePath, later.BaseCommit = "yoyodyne/document/later", "/state/worktrees/later", strings.Repeat("a", 40)
	later.ProviderSessionID, later.ProviderModel = "session-developer", "opus"
	later.ReviewSessionID, later.ReviewModel = "session-reviewer", "opus"
	later.ReviewDecision, later.ReviewSummary = ReviewApprove, "the document says what was confirmed"
	later.Integration = &Integration{TargetBranch: "main", SourceCommit: strings.Repeat("e", 40), TargetCommit: strings.Repeat("e", 40),
		PreviousTargetCommit: strings.Repeat("a", 40)}
	later = d.save(t, later)
	if entry, _ := indexEntryOf(t, d.runs, later.RunID); entry.DocumentListed || entry.DocumentWrite == nil || !entry.DocumentWrite.Landed {
		t.Fatalf("index entry of the landing = %+v, want it named as landed and not listed", entry)
	}
	first.PullRequest.State, first.PullRequest.Superseded = "CLOSED", "run "+later.RunID
	first = d.save(t, first)
	if entry, _ := indexEntryOf(t, d.runs, first.RunID); entry.DocumentListed {
		t.Fatalf("index entry = %+v, want the field cleared once its publication was superseded", entry)
	}
	if listed, err := d.docket.WithClock(func() time.Time { return landedAt.Add(time.Minute) }).List(); err != nil || len(listed) != 0 {
		t.Fatalf("List() after the later attempt landed = %+v, %v; want nothing", listed, err)
	}
	named, cleared := runIndexEntry{DocumentListed: true}, runIndexEntry{}
	if !named.covers(cleared) || cleared.covers(named) || !cleared.widened(named).DocumentListed {
		t.Fatal("the field is kept as Publication is: wider during a write, so an entry naming it covers one that does not")
	}
}

// A document run whose pull request is open and that is not handed over is
// listed with no line where a later attempt of the same write replaced it, read
// from the index entries of the document's runs, and not while it is still the
// latest attempt and younger than the stuck-merge age.
func TestAnOpenDocumentPublicationIsListedOnceALaterAttemptReplacesIt(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	stopped := started.Add(time.Hour)
	d := newDocumentRuns(t)
	first := d.start(t, "document-4.1", 0, started)
	first.Status, first.StopClass, first.Phase = StatusFailed, StopChecks, PhaseChecking
	first.Failure = "the forge did not answer"
	first.UpdatedAt, first.CompletedAt = stopped, &stopped
	first.PullRequest = &PullRequest{Remote: "origin", Branch: "yoyodyne/document/open", Number: 42,
		URL: "https://github.example/pull/42", HeadCommit: strings.Repeat("d", 40)}
	first = d.save(t, first)
	docket := d.docket.WithStuckMergeAge(24 * time.Hour).WithClock(func() time.Time { return stopped.Add(time.Hour) })
	if listed, err := docket.List(); err != nil || len(listed) != 0 {
		t.Fatalf("List() of the latest attempt = %+v, %v; want nothing before its age passes", listed, err)
	}
	d.start(t, "document-4.1", 1, stopped.Add(time.Minute))
	listed, err := docket.List()
	if err != nil || len(listed) != 1 || listed[0].RunID != first.RunID || listed[0].Document == nil {
		t.Fatalf("List() once a later attempt started = %+v, %v; want the replaced attempt", listed, err)
	}
}

// A re-run the harness started from her decision names the stopped run it
// answers on its record; one that ends failed with no blocker and nothing
// integrated is marked whatever was kept and listed with no line, while one
// started before runs named it carries no mark.
func TestADecidedRerunEndingWithNoBlockerIsMarkedAndListed(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	for _, named := range []bool{true, false} {
		run := newListedRun(t)
		rerun := run.state
		rerun.Selection = &Selection{By: SelectedByDevelopmentManager, Reason: "her re-run", At: rerun.StartedAt}
		if named {
			rerun.Selection.RerunOf = "run-0123456789abcdef0123456789abcdef"
		}
		rerun.Status, rerun.StopClass, rerun.WorkItemClaimedAt = StatusFailed, StopChecks, &rerun.StartedAt
		rerun.Failure, rerun.Blocker = "the checks ran past their limit", ""
		rerun.UpdatedAt, rerun.CompletedAt = at, &at
		nothingMade(&rerun)
		if err := run.runs.Save(rerun); err != nil {
			t.Fatalf("named %t: Save() error = %v", named, err)
		}
		run.state = reload(t, run.runs, run.state.RunID)
		if run.state.Selection == nil || (run.state.Selection.RerunOf != "") != named {
			t.Fatalf("named %t: selection = %+v, want the stopped run it answers kept on the record", named, run.state.Selection)
		}
		stop, _ := run.state.LatestStop()
		if stop.Listed != named || stop.Kept {
			t.Fatalf("named %t: stop = %+v, want it marked only where the run names the stop it answers", named, stop)
		}
		listed := run.list(t, at.Add(time.Hour))
		if !named {
			if len(listed) != 0 {
				t.Fatalf("a re-run from before runs named their stop was listed with no line: %+v", listed)
			}
			// It is listed through the line the docket's build writes for it.
			run.line(t, at.Add(time.Minute))
			listed = run.list(t, at.Add(time.Hour))
		}
		if stops := stopsOf(listed, run.state.RunID); len(stops) != 1 || stops[0].Validate() != nil {
			t.Fatalf("named %t: listed = %+v, want the re-run's stop", named, listed)
		}
	}
}

// A run stopped on her request carries the request on its stop, is listed with
// no line showing who asked and why, and once the closure written for it alone
// settles it for good, leaves the list.
func TestARunStoppedOnHerRequestCarriesItOnItsStopAndIsListedWithNoLine(t *testing.T) {
	t.Parallel()
	asked := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	at := asked.Add(5 * time.Minute)
	run := newListedRun(t)
	request := StopRequest{SchemaVersion: StopSchemaVersion, ProductID: "yoyodyne", RunID: run.state.RunID, WorkItemID: run.state.WorkItemID,
		RequestedAt: asked, Reason: "superseded by yoyodyne-next", RequestedBy: "the development manager", Decision: TriageDecisionStop}
	stopped := run.state
	decided := AskedStopOf(request, "yoyodyne-next")
	stopped.DecidedStop = &decided
	stopped.Status, stopped.StopClass, stopped.Blocker = StatusCancelled, StopManager, ""
	stopped.Failure = "the development manager asked this run to stop"
	stopped.UpdatedAt, stopped.CompletedAt = at, &at
	nothingMade(&stopped)
	if err := run.runs.Save(stopped); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	run.state = reload(t, run.runs, run.state.RunID)
	stop, _ := run.state.LatestStop()
	if !stop.Listed || stop.Requested == nil || stop.Requested.By != "the development manager" || stop.Requested.SupersededBy != "yoyodyne-next" {
		t.Fatalf("stop = %+v, want it marked and carrying her request", stop)
	}
	listed := run.list(t, at.Add(time.Minute))
	entries := stopsOf(listed, run.state.RunID)
	if len(entries) != 1 || entries[0].StopRequested == nil || !entries[0].StopRequested.Landed ||
		entries[0].StopRequested.Decision != TriageDecisionStop || entries[0].StopRequested.SupersededBy != "yoyodyne-next" || entries[0].Closed != nil {
		t.Fatalf("listed = %+v, want one undecided stop carrying her request", listed)
	}
	closure := testDocketClosure(testDocketEntry(run.state.RunID, run.state.WorkItemID), TriageDecisionStop)
	closure.ClosedAt, closure.DecidedBy = at.Add(time.Second), "the development manager"
	if closed, err := run.docket.Close(closure); err != nil || !closed {
		t.Fatalf("Close() = %t, %v; want the closure joined to the entry worked out from the record", closed, err)
	}
	if lines, err := run.docket.Lines(); err != nil || len(lines) != 0 {
		t.Fatalf("Lines() = %+v, %v; want no line written", lines, err)
	}
	// The closure settles the stop for good, so it is on the run's record and the
	// run leaves what the listing reads.
	settled := reload(t, run.runs, run.state.RunID)
	if decided, found := settled.StopDecisionOf(stop); !found || decided.Decision != TriageDecisionStop || !decided.Harness {
		t.Fatalf("decision on the stop = %+v (found %t), want the closure on the run's record", decided, found)
	}
	if entries = stopsOf(run.list(t, at.Add(time.Hour)), run.state.RunID); len(entries) != 0 {
		t.Fatalf("listed = %+v, want a stop settled for good off the list", entries)
	}
}

// An entry listed with no line says its counters were not read: the docket's
// build joins them.
func TestAnEntryWithNoLineShowsItsCountersUnread(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	run := newListedRun(t)
	run.stop(t, at, StopChecks)
	for _, entry := range run.list(t, at.Add(time.Hour)) {
		if entry.CountersProblem != stopCountersUnread {
			t.Fatalf("entry = %+v, want its counters marked unread", entry)
		}
	}
}

// An index in the format before the document field is rebuilt with the field
// and the document's write set, and the handed-over run is listed.
func TestAnIndexFromBeforeTheDocumentFieldIsRebuiltWithIt(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	d := newDocumentRuns(t)
	first := d.stopHandedOver(t, d.start(t, "document-4.1", 0, started), started.Add(time.Hour))
	old, err := json.Marshal(map[string]any{
		"version": runIndexVersion - 1,
		"runs":    map[string]any{first.RunID: map[string]any{"item": first.WorkItemID, "status": string(first.Status)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(d.runs.runIndexPath(), old, 0o600); err != nil {
		t.Fatal(err)
	}
	listed, err := d.docket.WithClock(func() time.Time { return started.Add(2 * time.Hour) }).List()
	if err != nil || len(listed) != 1 || listed[0].Document == nil {
		t.Fatalf("List() = %+v, %v; want the handed-over run", listed, err)
	}
	if entry, _ := indexEntryOf(t, d.runs, first.RunID); !entry.DocumentListed || entry.DocumentWrite == nil {
		t.Fatalf("the rebuilt index entry = %+v, want the document field and write set", entry)
	}
}
