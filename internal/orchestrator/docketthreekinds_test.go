package orchestrator

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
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

// The docket's build asks the one rule the run index names document runs by
// before it dockets one, so a handed-over run whose pull request was superseded
// by a later landing is not docketed again.
func TestTheBuildDocketsOnlyADocumentRunTheIndexWouldName(t *testing.T) {
	t.Parallel()
	handedOver := stoppedState()
	handedOver.Document = &runstate.DocumentPublication{ConversationID: "chat-architect", WriteID: "document-4.1",
		Candidate: artifact.ConfirmedDocument{Artifact: artifact.Artifact{ID: "stopped-runs-list"}}}
	handedOver.RunID = handedOver.Document.RunIDFor(0)
	handedOver.PullRequest = &runstate.PullRequest{Number: 41, State: "OPEN"}
	handedOver.DocumentRetry = &runstate.DocumentRetry{HandedOver: true}
	if !runstate.DocumentMayBeListed(handedOver) || !(documentCopies{}).docketable(handedOver, docketedNow, time.Hour) {
		t.Fatal("a handed-over document run must be listable and docketable")
	}
	superseded := handedOver
	published := *superseded.PullRequest
	published.Superseded = "run run-later"
	superseded.PullRequest = &published
	if runstate.DocumentMayBeListed(superseded) || (documentCopies{}).docketable(superseded, docketedNow, time.Hour) {
		t.Fatal("a document run whose pull request a later landing superseded must be neither listable nor docketable")
	}
}
