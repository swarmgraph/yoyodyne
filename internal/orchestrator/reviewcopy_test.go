package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// withReviewerPersona is the pipeline with its reviewer given persona, which the
// reviewer's copy carries beside its contract.
func withReviewerPersona(t *testing.T, pipeline Pipeline, persona string) Pipeline {
	t.Helper()
	reviewer, ok := pipeline.Reviewer.(review.Reviewer)
	if !ok {
		t.Fatalf("reviewer = %T, want review.Reviewer", pipeline.Reviewer)
	}
	reviewer.Persona = persona
	pipeline.Reviewer = reviewer
	return pipeline
}

// The change is one small file, and the item and the reviewer's own text are
// what make the copy too large. No smaller change would make it fit, so the
// run is not handed back: it stops for the development manager before any
// check, naming the largest parts and their sizes, and spends no repair
// attempt.
func TestACopyTooLargeForWhatIsNotTheChangeStopsForTheDevelopmentManager(t *testing.T) {
	t.Parallel()

	tracker := newOutcomeTracker()
	tracker.Item.Description = strings.Repeat("The item says a great deal about what it wants.\n", (200<<10)/49)
	provider := orchestratortest.RoleBackend(writeFeature, approveVerdict)
	marker := filepath.Join(t.TempDir(), "checked")
	pipeline, store := newAutomaticPipeline(t, pipelineRepository(t), tracker, provider, []string{"touch '" + marker + "'"})
	pipeline = withReviewerPersona(t, pipeline, strings.Repeat("persona\n", (520<<10)/8))
	docket := newStoreDocket(t)
	pipeline.Docket = docketerOverStore(docket, store, pipeline.Config)

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err == nil || !strings.Contains(err.Error(), "does not come from the change") {
		t.Fatalf("Run() error = %v, want the run stopped for what does not come from the change", err)
	}
	if _, statErr := os.Stat(marker); !os.IsNotExist(statErr) {
		t.Fatalf("a check ran on a change whose copy could not be sent (stat error = %v)", statErr)
	}
	if developers, reviewers := len(provider.RequestsForRole(domain.RoleDeveloper)), len(provider.RequestsForRole(domain.RoleReviewer)); developers != 1 || reviewers != 0 {
		t.Fatalf("developer invocations = %d, reviewer invocations = %d; want the one attempt and no hand-back or review", developers, reviewers)
	}
	assertSavedStopClass(t, store, outcome.RunID, runstate.StopReviewBound)
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if state.RepairAttempts != 0 || state.ReviewBoundReturned || state.ChecksPassed != nil {
		t.Fatalf("repairs %d, returned %v, checks %+v; want nothing spent and nothing handed back", state.RepairAttempts, state.ReviewBoundReturned, state.ChecksPassed)
	}
	for _, part := range []string{"the reviewer's contract and persona, ", "the work item context, ", "No repair attempt was spent"} {
		if !strings.Contains(tracker.BlockReason, part) {
			t.Errorf("item blocker = %q, want it to name %q", tracker.BlockReason, part)
		}
	}
	if len(docket.Entries()) != 1 || !strings.Contains(docket.Entries()[0].Blocker, "does not come from the change") {
		t.Fatalf("docket = %+v, want one entry for the development manager naming the cause", docket.Entries())
	}
}

// A copy too large because of the change is handed back to the developer as a
// change over the review bound is, and the hand-back names the size of the
// copy and the largest files of the change.
func TestACopyTooLargeBecauseOfTheChangeIsHandedBackWithItsSizes(t *testing.T) {
	t.Parallel()

	size := review.CopySize{Bytes: 750 << 10, ChangeBytes: 400 << 10}
	refused := reviewBoundRefusal{copy: &size, largest: []string{"internal/big/big.go, 200000 bytes"}}
	recorded := recordedReviewBoundRefusal(refused)
	if err := recorded.Validate(); err != nil {
		t.Fatalf("recorded refusal %+v does not validate: %v", recorded, err)
	}
	prompt := reviewBoundRepairPrompt("", "/scratch", nil, pipelineReviewLimitsForTest(), shippedDeveloperTools(), recorded, 1, 2)
	for _, want := range []string{
		"# Too large to review: repair required",
		"the whole copy: the reviewer's copy would be 768000 bytes before its checks run, against the 720896 bytes allowed",
		"smaller by at least 47104 bytes",
		"among the largest files in the change: internal/big/big.go, 200000 bytes",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("hand-back prompt does not carry %q:\n%s", want, prompt)
		}
	}
	if !strings.Contains(refused.Error(), "the largest files in the change: internal/big/big.go") {
		t.Errorf("refusal = %q, want it to name the largest files", refused.Error())
	}
}

// A document whose reviewer's copy would be too large fails its run before any
// check or review, and goes back to the role that owns it, as any document run
// that did not land does.
func TestADocumentTooLargeForItsReviewerGoesBackToItsOwner(t *testing.T) {
	t.Parallel()

	_, _, provider, pipeline, _ := automaticFixture(t)
	pipeline = withReviewerPersona(t, pipeline, strings.Repeat("persona\n", (720<<10)/8))
	original := provider.Respond
	reviews := 0
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role == domain.RoleArchitect {
			return backend.RunResult{SessionID: "author", FinalText: submittedDesign("large-design", "# Large")}, nil
		}
		if request.Role == domain.RoleReviewer {
			reviews++
		}
		return original(request)
	}
	options, store := publicationConversation(t, pipeline, provider)
	session, err := chat.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Send(context.Background(), "Write it."); err != nil {
		t.Fatal(err)
	}
	saved, err := store.Load(runstate.ConversationIdentity{Role: domain.RoleArchitect, Agent: "architect"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(saved.PendingTrackerResults, "too large for the reviewer's copy") || !strings.Contains(saved.PendingTrackerResults, "architect must revise") {
		t.Fatalf("return = %s, want the document handed back to its owner for its size", saved.PendingTrackerResults)
	}
	if reviews != 0 {
		t.Fatalf("reviewer invocations = %d, want none for a copy that could not be sent", reviews)
	}
}

func pipelineReviewLimitsForTest() gitworktree.DiffLimits { return gitworktree.DiffLimits{} }
