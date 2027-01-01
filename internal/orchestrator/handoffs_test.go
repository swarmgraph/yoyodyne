package orchestrator

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs/crossing"
)

// The two ends of a handoff as this package's tests read them: from the
// requests a provider was made, and from the records a run and an item keep.

var landingGives = handoffs.By(handoffs.Landing)

// asked is the role a request was made of.
func asked(request backend.RunRequest) handoffs.Party { return handoffs.Role(request.Role) }

// decisionGives is the development manager's decision as the giver of what it starts.
func decisionGives[Decision ~string](decision Decision) handoffs.Giver {
	return handoffs.Giver{Act: handoffs.Triage, Decision: string(decision)}
}

// stoppedWith is who a stopped run waits with.
func stoppedWith(t *testing.T, store *runstate.Store, runID string) handoffs.Party {
	t.Helper()
	run, err := store.Load(runID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	return handoffs.Of(readmodel.StoppageMover(run, nil, false))
}

// publishedWith is who the run's pull request waits with.
func publishedWith(run runstate.State) handoffs.Party {
	return handoffs.Of(ownership.Resolve(ownership.KindPublication, ownership.Record{
		PullRequest: run.PullRequest != nil, WaitingForPerson: run.WaitingForPersonMerge(), MergeDropped: run.MergeDropped(),
		UpdateRefused: run.PersonMerge != nil && run.PersonMerge.UpdateRefused != "",
	}).Owner)
}

// heldWith is who an item left open and not started waits with.
func heldWith(item beads.WorkItem) handoffs.Party {
	return handoffs.Of(ownership.Resolve(ownership.KindHeldWork, ownership.Record{
		NeedsDesign: domain.NeedsDesign(item.Labels), Parked: item.Parking.Parked(),
	}).Owner)
}

// proposedTo is who decides a proposed change to a document.
func proposedTo(owner domain.AgentRole, reserved bool) handoffs.Party {
	return handoffs.Of(ownership.Resolve(ownership.KindAmendment, ownership.Record{Role: owner, FundamentalIntent: reserved}).Owner)
}

// reportedTo is who a report addressed to a role waits with.
func reportedTo(role domain.AgentRole) handoffs.Party {
	return handoffs.Of(ownership.Resolve(ownership.KindAddressedReport, ownership.Record{Role: role}).Owner)
}

// What becomes of an approved change is the merge setting's: the harness lands
// it, or its branch is kept for a person.
func TestAnApprovedChangeGoesToHowItLands(t *testing.T) {
	t.Parallel()
	for name, make := range map[string]func(*testing.T, string, *orchestratortest.Tracker, *orchestratortest.Backend, []string) (Pipeline, *runstate.Store){
		"the harness lands it": func(t *testing.T, repository string, tracker *orchestratortest.Tracker, provider *orchestratortest.Backend, checks []string) (Pipeline, *runstate.Store) {
			return newAutomaticPipeline(t, repository, tracker, provider, checks)
		},
		"a person merges the branch": func(t *testing.T, repository string, tracker *orchestratortest.Tracker, provider *orchestratortest.Backend, checks []string) (Pipeline, *runstate.Store) {
			return newPipeline(t, repository, tracker, provider, checks)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
			provider := orchestratortest.RoleBackend(baselineImplements, approveVerdict)
			pipeline, store := make(t, pipelineRepository(t), tracker, provider, []string{"exit 0"})
			outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
			if err != nil || outcome.ReviewDecision != review.DecisionApprove {
				t.Fatalf("Run() = %#v, %v, want the change approved", outcome, err)
			}
			requests := provider.RequestsMade()
			gave := handoffs.By(asked(requests[len(requests)-1]))
			if outcome.Integration != nil {
				crossing.Crossed(t, handoffs.ApprovedToLand, gave, handoffs.Landing)
				return
			}
			crossing.Crossed(t, handoffs.ApprovedForPerson, gave, handoffs.Landing)
			state, err := store.Load(outcome.RunID)
			if err != nil || state.Branch == "" || state.BranchRemoved || state.PullRequest != nil || tracker.Closed {
				t.Fatalf("run = %#v, %v, want its branch kept for a person and nothing landed", state, err)
			}
			crossing.Crossed(t, handoffs.BranchToMerge, landingGives, handoffs.Operator)
		})
	}
}

// Who the daily review of unmet goals and a landed design that names pieces go
// to is the list's to say, so the files that start those passes look a task up
// by no role they name themselves.
func TestTheReviewAndALandedDesignTakeTheirRoleFromTheList(t *testing.T) {
	t.Parallel()
	for file, asks := range map[string]string{
		"goalreview.go":        "t.taskForRole(handoffs.TakerRole(handoffs.GoalsReviewed))",
		"designlandingwake.go": "t.taskForRole(handoffs.TakerRole(handoffs.DesignNamesPieces))",
	} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(source), asks) || strings.Contains(string(source), "taskForRole(domain.") {
			t.Errorf("%s does not take the role from the list of handoffs", file)
		}
	}
}
