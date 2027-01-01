package orchestrator

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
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

// recordedDecisionGives is the decision the item's triage record keeps about a
// run as the giver of what it starts.
func recordedDecisionGives(t *testing.T, store *runstate.Store, workItemID, runID string) handoffs.Giver {
	t.Helper()
	counters, err := store.Triage().Counters(workItemID)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	decision, found := counters.DecisionOf(runID)
	if !found {
		t.Fatalf("no decision about run %s is recorded", runID)
	}
	return decisionGives(decision.Decision)
}

// landedBy is how a change lands, where the run's record says it went there:
// its change is on the target, or its branch is kept because the project's
// settings leave the merge to a person.
func landedBy(run runstate.State) handoffs.Party {
	if run.Integration != nil || keptForPerson(run) != "" {
		return handoffs.Landing
	}
	return ""
}

// keptForPerson is who a branch that nothing published waits with. The run's
// record says only that the settings kept the harness from landing it, which
// leaves the merge to the operator.
func keptForPerson(run runstate.State) handoffs.Party {
	if run.StopClass == runstate.StopIntegrationPolicy && run.Integration == nil && run.PullRequest == nil && run.Branch != "" && !run.BranchRemoved {
		return handoffs.Operator
	}
	return ""
}

// askedOfForge is how a change lands, where the forge was asked to merge it.
func askedOfForge(requested []publish.MergeRequest) handoffs.Party {
	if len(requested) == 1 {
		return handoffs.Landing
	}
	return ""
}

// decidesIn is the one role whose conversation may take an act.
func decidesIn(t *testing.T, act string) domain.AgentRole {
	t.Helper()
	var may []domain.AgentRole
	for _, role := range domain.Roles() {
		if authority, converses := chat.AuthorityFor(role); converses && authority.MayAct(act) {
			may = append(may, role)
		}
	}
	if len(may) != 1 {
		t.Fatalf("%q may be taken by %v, want one role", act, may)
	}
	return may[0]
}

// decideAs is a turn of a role's own conversation once it has been opened: the
// first thing the role asked the harness to do, and the request the turn was.
func decideAs(t *testing.T, role domain.AgentRole, says string, wire func(*chat.Options)) (chat.TrackerOutcome, backend.RunRequest) {
	t.Helper()
	store, err := runstate.NewConversationStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	reports, err := runstate.NewReportStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	replies := []string{"Ready.", says}
	provider := &orchestratortest.Backend{Respond: func(backend.RunRequest) (backend.RunResult, error) {
		said := "Done."
		if len(replies) > 0 {
			said, replies = replies[0], replies[1:]
		}
		return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "deciding-session", FinalText: said}, nil
	}}
	options := chat.Options{Role: role, Agent: string(role), Backend: provider, Store: store, Reports: reports, Model: "opus", Provider: domain.BackendClaudeCode,
		AccountAlias: config.DefaultAccountAlias, Repository: t.TempDir(), ProductID: "yoyodyne", RepositoryID: "yoyodyne", Briefing: chat.Briefing{Text: "# Product context\n", GatheredAt: time.Now()}}
	wire(&options)
	session, err := chat.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Send(context.Background(), "Good morning."); err != nil {
		t.Fatal(err)
	}
	opened := len(provider.RequestsMade())
	reply, err := session.Send(context.Background(), "What waits for you?")
	if err != nil {
		t.Fatal(err)
	}
	var first chat.TrackerOutcome
	if len(reply.Actions) > 0 {
		first = reply.Actions[0]
	}
	return first, provider.RequestsMade()[opened]
}

// conversationItem is the one item of a fixture as a conversation reads and
// notes it.
type conversationItem struct {
	chat.Tracker
	item *orchestratortest.Tracker
}

func (c conversationItem) Show(ctx context.Context, id string) (beads.WorkItem, error) {
	return c.item.Show(ctx, id)
}

func (c conversationItem) Update(ctx context.Context, id string, _ beads.WorkItemChange) (beads.WorkItem, error) {
	return c.item.Show(ctx, id)
}

// decidesFeedback records a conversation's decision as the command line wires it.
type decidesFeedback struct{ repairer TeamFeedbackRepairer }

func (d decidesFeedback) Decide(ctx context.Context, request chat.FeedbackRepairRequest) (chat.FeedbackRepairDecided, error) {
	decided, err := d.repairer.Decide(ctx, TeamFeedbackRepairRequest{PullRequest: request.PullRequest, FeedbackID: request.FeedbackID, WorkItemID: request.WorkItemID,
		Reason: request.Reason, DecidedBy: request.DecidedBy, Conversation: request.Conversation, Turn: request.Turn})
	return chat.FeedbackRepairDecided{RunID: decided.RunID}, err
}

// A decision to start an item starts a run, and the first thing that run asks
// for is a developer.
func TestAStartDecisionPutsTheItemInFrontOfTheDeveloper(t *testing.T) {
	t.Parallel()
	tracker := &orchestratortest.Tracker{Item: readyOpenItem(startedItem)}
	provider := orchestratortest.RoleBackend(baselineImplements, approveVerdict)
	pipeline, store := newAutomaticPipeline(t, pipelineRepository(t), tracker, provider, []string{"exit 0"})
	docket := newStoreDocket(t).Over(store)
	check := StartCheck{Items: tracker, Runs: store, Docket: docket, Decisions: store.Triage()}
	if err := recordStartChecked(check, store.Triage(), startedItem, time.Now().Add(-time.Minute), 2); err != nil {
		t.Fatalf("recording the start decision: %v", err)
	}
	carrying := &CarryOut{Docket: docket, Decisions: store.Triage(), Notes: tracker, Reruns: store.Reruns(), Runs: store,
		Starts: ItemStarter{Check: check, Records: store.Triage(), Capacity: 2, Notes: tracker,
			Run: func(ctx context.Context, workItemID string, selection runstate.Selection) (Outcome, error) {
				started := pipeline
				started.Selection = selection
				return started.Run(ctx, workItemID)
			}}}
	task := theOneOutstanding(t, *carrying)
	if carried, _, err := carrying.Carry(context.Background(), task); err != nil || !carried.Carried {
		t.Fatalf("Carry() = %#v, %v, want the item started", carried, err)
	}
	crossing.Crossed(t, handoffs.StartDecided, decisionGives(task.Decision), asked(provider.RequestsMade()[0]))
}

// A claim given back lets the re-run decided before be carried out, and the
// first thing the run it starts asks for is a developer.
func TestAClaimGivenBackPutsTheItemInFrontOfTheDeveloper(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	p := newPipelinedRerun(t, nil)
	starts := p.rerunner.Start
	fresh := freshRunThatDiedPreparing()
	p.rerunner.Start = func(context.Context, string, runstate.Selection) (Outcome, error) {
		return Outcome{RunID: fresh.RunID, WorkItemID: docketedItem, Status: runstate.StatusFailed}, errors.New(fresh.Failure)
	}
	if _, err := p.rerunner.Rerun(ctx, RerunRequest{Run: priorRunID}); err == nil {
		t.Fatal("Rerun() reported no failure for a fresh run that died")
	}
	if err := p.runs.Create(fresh); err != nil {
		t.Fatal(err)
	}
	if _, err := p.reruns.DecideClaim(ctx, triage.Key(triage.ClassStoppedRun, priorRunID), runstate.RerunClaimDecision{Decision: runstate.RerunClaimGiveBack,
		Reason: "the fresh run bought nothing", DecidedBy: "development manager", Conversation: decidedIn, Turn: decidedOnTurn}); err != nil {
		t.Fatal(err)
	}
	carrying := CarryOut{Docket: p.rerunner.Docket, Decisions: p.runs.Triage(), Reruns: p.reruns, Runs: p.runs, Notes: p.tracker,
		ClaimGiver: &ClaimGiver{Claims: p.reruns, Runs: p.runs, Notes: p.tracker}}
	carried, err := carrying.CarryClaimGiveBacks(ctx)
	if err != nil || len(carried) != 1 || !carried[0].Carried {
		t.Fatalf("CarryClaimGiveBacks() = %#v, %v, want the claim given back", carried, err)
	}
	if made := p.provider.RequestsMade(); len(made) != 0 {
		t.Fatalf("%d requests were made before the claim was given back, want none", len(made))
	}
	p.rerunner.Start = starts
	if _, err := p.rerunner.Rerun(ctx, RerunRequest{Run: priorRunID}); err != nil {
		t.Fatalf("Rerun() after the give-back error = %v", err)
	}
	crossing.Crossed(t, handoffs.ClaimGivenBack, decisionGives(carried[0].Decision), asked(p.provider.RequestsMade()[0]))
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
			state, err := store.Load(outcome.RunID)
			if err != nil {
				t.Fatal(err)
			}
			if state.Integration != nil {
				crossing.Crossed(t, handoffs.ApprovedToLand, gave, landedBy(state))
				return
			}
			if tracker.Closed {
				t.Fatal("the item was closed with its change on no target branch")
			}
			crossing.Crossed(t, handoffs.ApprovedForPerson, gave, landedBy(state))
			crossing.Crossed(t, handoffs.BranchToMerge, landingGives, keptForPerson(state))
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
