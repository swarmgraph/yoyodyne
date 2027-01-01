package orchestrator

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/workflow/drawing"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
)

// landedAs is how a run's change landed, read from the record the run left and
// from nothing that was configured.
func landedAs(state runstate.State) config.ChangeLanding {
	switch {
	case state.MergeQueue != nil:
		return config.MergeQueueLands
	case state.Integration != nil:
		return config.HarnessLands
	case state.PullRequest != nil:
		return config.PersonMergesPullRequest
	case keptForPerson(state) != "":
		return config.PersonMergesBranch
	}
	return ""
}

// A run is carried to its end under every combination of the settings for
// landing, and the picture of the same settings says what the run did.
func TestThePictureLandsAChangeAsARunDoes(t *testing.T) {
	t.Parallel()
	words := map[config.ChangeLanding]string{
		config.HarnessLands:            "The harness puts an approved change on the target branch.",
		config.MergeQueueLands:         "An approved change joins the merge queue, which lands it.",
		config.PersonMergesPullRequest: "The harness opens a pull request for an approved change, and a person merges it.",
		config.PersonMergesBranch:      "An approved change stays on its own branch, for a person to merge. No pull request is opened.",
	}
	for _, integration := range []domain.ApprovalMode{domain.ApprovalAutomatic, domain.ApprovalHuman} {
		for _, publishing := range []domain.ApprovalMode{domain.ApprovalAutomatic, domain.ApprovalHuman} {
			for _, queue := range []bool{true, false} {
				t.Run(fmt.Sprintf("integration %s, publishing %s, queue %v", integration, publishing, queue), func(t *testing.T) {
					t.Parallel()
					repository, remote := publishedRepository(t)
					tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
					pipeline, store := newAutomaticPipeline(t, repository, tracker, orchestratortest.RoleBackend(baselineImplements, approveVerdict), []string{"exit 0"})
					queued, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
					if err != nil {
						t.Fatal(err)
					}
					pipeline.MergeQueue, pipeline.Publisher = queued, &orchestratortest.Forge{Remote: remote}
					pipeline.Config.Approvals.Integration, pipeline.Config.Approvals.Publishing = integration, publishing
					pipeline.Config.Execution.MergeQueue = queue
					// What the landing hands back goes to the development manager,
					// so the project drawn has to have one.
					pipeline.Config.Agents["development-manager"] = config.AgentConfig{Role: domain.RoleDevelopmentManager, Backend: domain.BackendClaudeCode, Model: testReviewerModel, Instances: 1}
					outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
					if err != nil {
						t.Fatalf("Run() error = %v", err)
					}
					state, err := store.Load(outcome.RunID)
					if err != nil {
						t.Fatal(err)
					}
					did := landedAs(state)
					if words[did] == "" {
						t.Fatalf("the run's record does not say how its change landed: %#v", state)
					}

					picture := readmodel.ReadWorkflowPicture(pipeline.Config, config.Unread{}, chat.MayGive)
					text := drawing.Text(picture)
					for way, says := range words {
						if strings.Contains(text, says) != (way == did) {
							t.Errorf("the run landed its change by %q, and the picture is wrong about %q:\n%s", did, says, text)
						}
					}
					if strings.Contains(strings.ToLower(text), "queue") != (state.MergeQueue != nil) {
						t.Error("the picture and the run differ on whether there is a merge queue")
					}
					drawn := map[handoffs.ID]bool{}
					for _, handoff := range picture.Handoffs {
						drawn[handoff.Entry] = true
					}
					for entry, happened := range map[handoffs.ID]bool{
						handoffs.ApprovedToLand:     did == config.HarnessLands || did == config.MergeQueueLands,
						handoffs.ApprovedForPerson:  did == config.PersonMergesPullRequest || did == config.PersonMergesBranch,
						handoffs.PullRequestToMerge: did == config.PersonMergesPullRequest,
						handoffs.BranchToMerge:      did == config.PersonMergesBranch,
						handoffs.QueueAsksReview:    did == config.MergeQueueLands,
						handoffs.LandingConflict:    did == config.HarnessLands,
						handoffs.MergeDropped:       did == config.HarnessLands && state.PullRequest != nil,
					} {
						if drawn[entry] != happened {
							t.Errorf("the run landed its change by %q, and the arrow %q is drawn: %v", did, entry, drawn[entry])
						}
					}
				})
			}
		}
	}
}

// What the picture says of the separate intent repository and of a team's
// branch turns on the same settings a run reads.
func TestThePictureSaysWhereElseAChangeGoes(t *testing.T) {
	t.Parallel()
	for _, way := range []struct {
		integration, publishing domain.ApprovalMode
		queue                   bool
	}{{domain.ApprovalAutomatic, domain.ApprovalAutomatic, true}, {domain.ApprovalAutomatic, domain.ApprovalHuman, false},
		{domain.ApprovalHuman, domain.ApprovalAutomatic, true}, {domain.ApprovalHuman, domain.ApprovalHuman, false}} {
		var cfg config.Config
		cfg.Approvals.Integration, cfg.Approvals.Publishing, cfg.Execution.MergeQueue = way.integration, way.publishing, way.queue
		cfg.Intent.Repository, cfg.Execution.UpstreamBranch = "intent", "trunk"
		own, apart := &activeRun{pipeline: Pipeline{Config: cfg}}, &activeRun{pipeline: Pipeline{Config: cfg, intentLanding: true}}
		text := drawing.Text(readmodel.ReadWorkflowPicture(cfg, config.Unread{}, chat.MayGive))
		if got := strings.Contains(text, "separate repository"); got != (own.landing() != apart.landing()) {
			t.Errorf("%+v: a change lands by %s and one to the intent repository by %s, and the picture tells them apart: %v", way, own.landing(), apart.landing(), got)
		}
		if got := strings.Contains(text, "The team then merges it into its own branch."); got != (own.landing() != config.PersonMergesBranch) {
			t.Errorf("%+v: the picture follows the change to the team's branch: %v", way, got)
		}
	}
}
