package orchestrator

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// droppedDocumentRun records a run that published a copy of the recovery
// design, written at written for the revision reason given, promoted it
// through pull request number, and whose merge the forge dropped. Its record
// holds its own run identifier where a work item belongs, as every document
// run's does.
func (f queuedFixture) droppedDocumentRun(t *testing.T, runID string, number int, reason string, written time.Time) runstate.State {
	t.Helper()
	product := config.Product{Specifications: config.DefaultSpecifications, Designs: config.DefaultDesigns, Decisions: config.DefaultDecisions, Invariants: config.DefaultInvariants}
	candidate, automatic, err := artifact.StoreFor(f.repository, product).PrepareConfirmation(domain.RoleArchitect,
		artifact.Write{Action: artifact.WriteCreate, ID: "recovery-design", Kind: artifact.KindDesign, Title: "Recovery design", Directory: "docs/designs", Body: "# Recovery\n\nWritten for run " + runID + ".", Reason: reason},
		artifact.Policy{Designs: domain.ApprovalAutomatic}, "confirmed by harness", written)
	if err != nil || !automatic {
		t.Fatalf("PrepareConfirmation() = %v, %v", automatic, err)
	}
	state := promotedAndDropped(f.publishedRun(t, "recovery-design", runID, number, "recovery-"+runID[len("run-"):][:8]+".md"))
	state.WorkItemID, state.WorkItemTitle = runID, "Publishing Recovery design"
	state.Document = &runstate.DocumentPublication{ConversationID: "chat-architect", WriteID: "document-1.1", Turn: 1, Owner: domain.RoleArchitect,
		AuthorBackend: string(domain.BackendClaudeCode), AuthorModel: "opus", AuthorSession: "author-session", Candidate: candidate}
	if err := f.store.Save(state); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if !state.AwaitingForge() || !keptChangeCandidate(state) {
		t.Fatal("the fixture is not a document publication on the development manager's list")
	}
	return state
}

// landedDocumentRun is a later run of the same document whose pull request the
// forge merged.
func (f queuedFixture) landedDocumentRun(t *testing.T, runID string, number int, written time.Time) runstate.State {
	t.Helper()
	state := f.droppedDocumentRun(t, runID, number, "written by the architect", written)
	state.MergeDrop = nil
	state.PullRequest.Merged, state.PullRequest.State = true, "MERGED"
	landed := time.Now().UTC().Add(-time.Minute)
	state.CompletedAt, state.UpdatedAt = &landed, landed
	if err := f.store.Save(state); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	return state
}

// Where a document run's request belongs: the item its revision names, and
// none where it names none; a code run's is its own item.
func TestAPublicationsItemIsTheOneItsRunRecords(t *testing.T) {
	t.Parallel()
	if got := publicationItem(earlierRun(5)); got != "yoyodyne-task" {
		t.Errorf("code run's item = %q, want yoyodyne-task", got)
	}
	named := documentNoteRun("yoyodyne-ifd.900")
	if got := publicationItem(named); got != "yoyodyne-ifd.900" {
		t.Errorf("document run naming its item = %q, want yoyodyne-ifd.900", got)
	}
	if got := publicationItem(documentNoteRun("")); got != "" {
		t.Errorf("document run naming no item = %q, want none rather than its own run identifier", got)
	}
	filed := documentNoteRun("")
	filed.DocumentItem = "yoyodyne-filed"
	if got := publicationItem(filed); got != "yoyodyne-filed" {
		t.Errorf("document run with a filed item = %q, want yoyodyne-filed", got)
	}
}

// The shape of pull request 1254: a document run whose merge the forge dropped,
// whose revision names an item closed more than a week ago. It is read as that
// item's kept change and cleared, and the item is told.
func TestConvergeClearsADocumentPublicationReadAsItsRevisionsItem(t *testing.T) {
	t.Parallel()

	fixture := newQueuedFixture(t)
	earlier := fixture.droppedDocumentRun(t, "run-11112222333344445555666677778888", 1254, "yoyodyne-task: the usage and cost section", time.Now().UTC().Add(-10*24*time.Hour))

	if recent := fixture.convergeWithClosed(t, closedWork{closedFor(2*24*time.Hour, "done")}); len(recent.ClosedItems) != 0 {
		t.Fatalf("pass two days after closing = %#v, want nothing cleared", recent.ClosedItems)
	}
	result := onlyClosedItem(t, fixture.convergeWithClosed(t, closedWork{closedFor(8*24*time.Hour, "done")}))
	clearedAndKept(t, fixture, earlier, result, "more than a week")
	if result.WorkItemID != "yoyodyne-task" {
		t.Errorf("result names item %q, want the item the revision names", result.WorkItemID)
	}
	if comment := fixture.forge.ClosedRequests()[0].Comment; !strings.Contains(comment, "`yoyodyne-task`") {
		t.Errorf("comment = %q, want it to name the item", comment)
	}
}

// The shape of pull request 1413: a document run whose merge the forge dropped,
// whose revision names an item still open, and a later run of the same document
// that landed. The later landing replaced it, so it is cleared naming that run.
// Without that landing it stays.
func TestConvergeClearsADocumentPublicationALaterCopyReplaced(t *testing.T) {
	t.Parallel()

	written := time.Now().UTC().Add(-10 * 24 * time.Hour)
	for name, reason := range map[string]string{
		"an open item": "yoyodyne-task: gives each goal an identifier",
		"no item":      "written by the architect",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fixture := newQueuedFixture(t)
			earlier := fixture.droppedDocumentRun(t, "run-11112222333344445555666677778888", 1413, reason, written)
			if alone := fixture.convergeWithClosed(t, closedWork{}); len(alone.ClosedItems) != 0 {
				t.Fatalf("pass with no later copy = %#v, want nothing cleared", alone.ClosedItems)
			}
			later := fixture.landedDocumentRun(t, "run-99998888777766665555444433332222", 1474, written.Add(24*time.Hour))

			result := onlyClosedItem(t, fixture.convergeWithClosed(t, closedWork{}))
			if !strings.Contains(result.ReplacedBy, "#1474") || !strings.Contains(result.Why, later.RunID) {
				t.Errorf("result = %#v, want it replaced by the later copy's pull request", result)
			}
			if name == "an open item" {
				clearedAndKept(t, fixture, earlier, result, later.RunID)
				return
			}
			if !result.Closed || result.Failure != "" || result.ItemProblem != "" || result.KeptOn != earlier.Branch || result.BranchDeleted {
				t.Fatalf("result = %#v, want the request closed and its branch kept", result)
			}
			if closed := fixture.forge.ClosedRequests(); len(closed) != 1 || !strings.Contains(closed[0].Comment, "names no work item") {
				t.Errorf("closed = %#v, want #1413 closed saying its publication names no item", closed)
			}
			if recorded, err := fixture.store.Load(earlier.RunID); err != nil || recorded.AwaitingForge() {
				t.Errorf("record = %#v (%v), want it no longer waiting on the forge", recorded.PullRequest, err)
			}
			if notes := fixture.tracker.Record().Notes; strings.Contains(notes, "#1413") {
				t.Errorf("an item was told about a publication that names none: %q", notes)
			}
		})
	}
}

// A later run of the document whose text is older, or whose own merge the forge
// has not made, replaced nothing.
func TestADocumentIsReplacedOnlyByANewerCopyThatLanded(t *testing.T) {
	t.Parallel()
	written := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	copyOf := func(runID string, at time.Time) runstate.State {
		state := documentNoteRun("")
		state.RunID, state.TargetBranch, state.StartedAt = runID, "main", at
		state.Document.Candidate.Artifact = artifact.Artifact{ID: "recovery-design", Kind: artifact.KindDesign, Revisions: []artifact.Revision{{At: at}}}
		return state
	}
	earlier := copyOf("run-earlier", written)
	landed := func(at time.Time, merged bool) runstate.State {
		state := copyOf("run-later", at)
		done := at.Add(time.Hour)
		state.CompletedAt = &done
		state.Integration = &runstate.Integration{TargetBranch: "main", SourceCommit: strings.Repeat("b", 40), ThroughPullRequest: true}
		state.PullRequest = &runstate.PullRequest{Number: 1474, Merged: merged}
		return state
	}
	if got := documentReplacement(earlier, []runstate.State{earlier, landed(written.Add(time.Hour), true)}); !strings.Contains(got, "#1474") {
		t.Errorf("a newer copy that landed replaced nothing: %q", got)
	}
	if got := documentReplacement(earlier, []runstate.State{earlier, landed(written.Add(-time.Hour), true)}); got != "" {
		t.Errorf("an older copy replaced it: %q", got)
	}
	if got := documentReplacement(earlier, []runstate.State{earlier, landed(written.Add(time.Hour), false)}); got != "" {
		t.Errorf("a copy the forge has not merged replaced it: %q", got)
	}
	other := landed(written.Add(time.Hour), true)
	other.Document.Candidate.Artifact.ID = "another-design"
	if got := documentReplacement(earlier, []runstate.State{earlier, other}); got != "" {
		t.Errorf("another document replaced it: %q", got)
	}
}
