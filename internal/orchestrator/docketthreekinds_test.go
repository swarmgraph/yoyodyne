package orchestrator

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// A re-run started from her decision names the stopped run it answers in the
// selection written with its record, and keeps it once the selection is dated.
func TestADecidedRerunNamesTheStoppedRunItAnswers(t *testing.T) {
	t.Parallel()
	prior := stoppedState()
	selection := rerunSelection(prior, runstate.PreservedArtifacts{}, "her re-run", docketedNow)
	if selection.RerunOf != prior.RunID {
		t.Fatalf("selection = %+v, want it to name the stopped run %s", selection, prior.RunID)
	}
	stamped, stated := selection.Stamped(docketedNow)
	if !stated || stamped.RerunOf != prior.RunID || stamped.Validate() != nil {
		t.Fatalf("stamped = %+v, %t; want the stopped run kept", stamped, stated)
	}
}

// A decided re-run that ended failed with no blocker and no line is listed from
// its record, its counters unread, and the docket's build joins the item's
// triage record onto it, so what she reads says what the item has spent.
func TestTheBuildJoinsTheCountersOfADecidedRerunListedWithNoLine(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := runstate.NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	docket, err := runstate.NewDocketStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewDocketStore() error = %v", err)
	}
	rerun := stoppedState()
	claimed := rerun.StartedAt
	rerun.Blocker, rerun.CheckFailure, rerun.ReviewFindingDetails, rerun.ReviewFindings = "", nil, nil, 0
	rerun.Status, rerun.StopClass, rerun.Failure, rerun.WorkItemClaimedAt = runstate.StatusTimedOut, runstate.StopProviderBudget, "the developer ran out of time", &claimed
	rerun.Branch, rerun.WorktreePath, rerun.BaseCommit = "", "", ""
	rerun.Selection = &runstate.Selection{By: runstate.SelectedByDevelopmentManager, Reason: "her re-run", At: rerun.StartedAt,
		RerunOf: "run-0123456789abcdef0123456789abcdef"}
	if err := store.Create(rerun); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	listed, err := docket.List()
	if err != nil || len(listed) != 1 || listed[0].CountersProblem == "" {
		t.Fatalf("List() = %+v, %v; want the re-run listed with its counters unread", listed, err)
	}
	if lines, err := docket.Lines(); err != nil || len(lines) != 0 {
		t.Fatalf("Lines() = %+v, %v; want none", lines, err)
	}
	docketer := docketerOverStore(docket, store, config.Config{})
	docketer.Clock = docketClockAt{at: docketedNow}
	built, err := docketer.Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if len(built.Entries) != 1 || built.Entries[0].RunID != rerun.RunID || built.Entries[0].CountersProblem != "" ||
		built.Entries[0].Class != triage.ClassStoppedRun {
		t.Fatalf("built = %+v, want the re-run with the item's counters joined", built.Entries)
	}
}

// A handed-over document run is listed from its record and given no docket
// line: the build writes nothing to either log for it, and the entry it hands
// over still names the document and its pull request. A handed-over run whose
// pull request a later landing superseded is not listed at all.
func TestTheBuildListsAHandedOverDocumentRunFromItsRecordWithNoLine(t *testing.T) {
	t.Parallel()
	_, docketer, _, _, handedOver := stoppedPublication(t)
	docketer.Clock = docketClockAt{at: docketedNow}
	built, err := docketer.Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if built.Added != 0 {
		t.Fatalf("Build() added %d lines, want none", built.Added)
	}
	if len(built.Entries) != 1 || built.Entries[0].RunID != handedOver.RunID || built.Entries[0].Class != triage.ClassStoppedRun ||
		built.Entries[0].Document == nil || built.Entries[0].Document.PullRequest != 1173 {
		t.Fatalf("built = %+v, want the handed-over run listed naming its document and pull request", built.Entries)
	}
	assertNeitherDocketLog(t, docketer.Docket.(*storeDocket).Store())

	superseded := handedOver
	published := *superseded.PullRequest
	published.Superseded = "run run-later"
	superseded.PullRequest = &published
	if runstate.DocumentMayBeListed(superseded) {
		t.Fatal("a document run whose pull request a later landing superseded must not be listable")
	}
}

// A line written for a document run before the build stopped writing them is
// still read: the run is listed once, from that line, and nothing is added.
func TestAnOldLineForAHandedOverDocumentRunIsStillRead(t *testing.T) {
	t.Parallel()
	_, docketer, _, _, handedOver := stoppedPublication(t)
	docketer.Clock = docketClockAt{at: docketedNow}
	docket := docketer.Docket.(*storeDocket).Store()
	line := runstate.StoppedRunEntry(handedOver, docketedNow.Add(-time.Hour), "")
	artifact := handedOver.Document.Candidate.Artifact
	line.Document = &triage.Document{ID: artifact.ID, Title: artifact.Title, Path: artifact.Path, PullRequest: 1173}
	if _, err := docket.RecordOnce(line); err != nil {
		t.Fatalf("RecordOnce() error = %v", err)
	}
	built, err := docketer.Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if built.Added != 0 || len(built.Entries) != 1 || built.Entries[0].RunID != handedOver.RunID || !built.Entries[0].RecordedAt.Equal(line.RecordedAt) {
		t.Fatalf("built = %d added, %+v; want the run listed once from its old line", built.Added, built.Entries)
	}
	if lines, err := docket.Lines(); err != nil || len(lines) != 1 {
		t.Fatalf("Lines() = %+v, %v; want the old line kept and nothing added", lines, err)
	}
}

// assertNeitherDocketLog fails where the docket holds a line or a closure.
func assertNeitherDocketLog(t *testing.T, docket *runstate.DocketStore) {
	t.Helper()
	if lines, err := docket.Lines(); err != nil || len(lines) != 0 {
		t.Fatalf("Lines() = %+v, %v; want none", lines, err)
	}
	if closures, err := docket.Closures(); err != nil || len(closures) != 0 {
		t.Fatalf("Closures() = %+v, %v; want none", closures, err)
	}
}
