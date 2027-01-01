package orchestrator

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Everything a run decides by how its change lands follows the one function
// that says so, for each way there is, and for a run in the separate intent
// repository whether its pipeline or only its own record says it is there.
func TestARunTakesHowItsChangeLandsFromTheOneFunction(t *testing.T) {
	t.Parallel()

	reached := map[config.ChangeLanding]bool{}
	for _, integration := range []domain.ApprovalMode{domain.ApprovalAutomatic, domain.ApprovalHuman} {
		for _, publishing := range []domain.ApprovalMode{domain.ApprovalAutomatic, domain.ApprovalHuman} {
			for _, queue := range []bool{true, false} {
				for _, where := range []string{"project", "intent pipeline", "intent record"} {
					var cfg config.Config
					cfg.Approvals.Integration, cfg.Approvals.Publishing, cfg.Execution.MergeQueue = integration, publishing, queue
					intent := where != "project"
					pipeline := Pipeline{Config: cfg, Publisher: &runPullRequestForge{}, MergeQueue: &runstate.MergeQueueStore{}, intentLanding: where == "intent pipeline"}
					run := &activeRun{pipeline: pipeline}
					run.state.PullRequest = &runstate.PullRequest{Number: 7}
					if where == "intent record" {
						run.state.Repository = runstate.RepositoryIntent
					}
					want := cfg.ChangeLands(intent)
					reached[want] = true
					says := fmt.Sprintf("integration %s, publishing %s, queue %v, %s (%s)", integration, publishing, queue, where, want)
					if got := run.landing(); got != want {
						t.Errorf("%s: landing() = %s", says, got)
					}
					if got := run.admitsToMergeQueue(); got != (want == config.MergeQueueLands) {
						t.Errorf("%s: admitsToMergeQueue() = %v", says, got)
					}
					byPerson := want == config.PersonMergesPullRequest || want == config.PersonMergesBranch
					if got := run.awaitsPersonMerge(); got != byPerson {
						t.Errorf("%s: awaitsPersonMerge() = %v", says, got)
					}
					if got := pipeline.automatic(); got == byPerson {
						t.Errorf("%s: automatic() = %v", says, got)
					}
					if where == "intent record" {
						continue
					}
					if got := pipeline.publishes(); byPerson && got != (want == config.PersonMergesPullRequest) {
						t.Errorf("%s: publishes() = %v", says, got)
					}
				}
			}
		}
	}
	if len(reached) != 4 {
		t.Errorf("ways reached = %v, want all four", reached)
	}
}

// The role that writes a needs-design item's design is the one the ownership
// registry names, wherever the harness acts on it: the start of its pass, the
// claim, and the pass's place among those that can come due.
func TestTheNeedsDesignPassAsksTheRegistryWhoseItIs(t *testing.T) {
	t.Parallel()

	if got := ownership.Mover(needsDesignRole()); got != ownership.ResolveNeedsDesign() || needsDesignRole() != domain.RoleArchitect {
		t.Fatalf("needsDesignRole() = %q, want the registry's %q", got, ownership.ResolveNeedsDesign())
	}
	for _, file := range []string{"needsdesignwake.go", "recurringfirings.go"} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(source), "domain.RoleArchitect") {
			t.Errorf("%s names the architect by hand rather than asking the registry", file)
		}
	}
}
