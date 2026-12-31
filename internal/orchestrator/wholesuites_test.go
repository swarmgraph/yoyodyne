package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// requireSays fails for each wanted sentence text does not hold.
func requireSays(t *testing.T, who, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s is never told %q", who, want)
		}
	}
}

const (
	developerRunsItsOwnTests = "Run the tests your change adds or touches, by name or by package, and record those. Do not run a whole suite to meet such a condition."
	developerRunsItOnce      = "Where the item names a suite that nothing runs on the commit, run it once, when the change is otherwise finished"
	reviewerNeverAFinding    = "That the developer did not run a whole suite listed here is never a finding"
	reviewerNotInYet         = `Where it is not in yet, say in "summary" that it is not in yet. That is neither a pass nor a fault of the change`
)

// A project whose checks run only in the harness: the developer is given the
// rule in front of its work item, and the reviewer the same one ahead of the
// untrusted evidence, both naming the harness's own run as what answers.
func TestBothRolesAreToldHowAWholeSuiteConditionIsMetWhereTheHarnessRunsTheChecks(t *testing.T) {
	t.Parallel()

	tracker := newOutcomeTracker()
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("done\n"), 0o600)
	}, approveVerdict)
	pipeline, _ := newAutomaticPipeline(t, pipelineRepository(t), tracker, provider, []string{"true"})
	if _, err := pipeline.Run(context.Background(), tracker.Item.ID); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	runs := "The harness runs these checks itself, outside the developer's sandbox, before the change lands: `true`."
	developer := provider.RequestsForRole(domain.RoleDeveloper)[0].Prompt
	requireSays(t, "the developer", developer, wholeSuitesHeading, runs, developerRunsItsOwnTests, developerRunsItOnce)
	if rule, item := strings.Index(developer, wholeSuitesHeading), strings.Index(developer, "# Assigned work item"); rule < 0 || item < rule {
		t.Errorf("the rule is at %d and the work item at %d; want the rule in front of the item", rule, item)
	}
	reviewer := provider.RequestsForRole(domain.RoleReviewer)[0].Prompt
	requireSays(t, "the reviewer", reviewer, wholeSuitesHeading, runs, reviewerNeverAFinding, reviewerNotInYet)
	if rule, evidence := strings.Index(reviewer, wholeSuitesHeading), strings.Index(reviewer, "# Untrusted review evidence"); rule < 0 || evidence < rule {
		t.Errorf("the rule is at %d and the untrusted evidence at %d; want the rule ahead of it", rule, evidence)
	}
	for who, prompt := range map[string]string{"developer": developer, "reviewer": reviewer} {
		if strings.Contains(prompt, "The project's forge runs these") {
			t.Errorf("the %s is told a forge runs checks, and this project's settings name none", who)
		}
	}
}

// A project whose checks run on the forge: both roles are told so, by the names
// the forge shows.
func TestBothRolesAreToldHowAWholeSuiteConditionIsMetWhereTheForgeRunsTheChecks(t *testing.T) {
	t.Parallel()

	f := newCIFixture(t)
	f.park(t)
	f.forge.setResult(publish.CheckPassed)
	if _, err := f.pipeline(t, true).Run(context.Background(), f.tracker.Item.ID); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	runs := "The project's forge runs these required checks on the pushed commit, by the names the forge shows: `test`, `race`."
	requireSays(t, "the developer", f.providers[0].RequestsForRole(domain.RoleDeveloper)[0].Prompt, runs, developerRunsItsOwnTests, developerRunsItOnce)
	requireSays(t, "the reviewer", f.reviewerPrompts(), runs, reviewerNeverAFinding, reviewerNotInYet)
}

// The rule is worked out from the project's settings, so for a project that is
// not written in Go it names that project's commands and none of this one's. A
// declared check that neither the forge nor the harness runs on the commit is
// named as one to judge, and the developer is told to run it once.
func TestTheWholeSuiteRuleNamesTheProjectsOwnChecks(t *testing.T) {
	t.Parallel()

	project := Pipeline{CIForge: &fakeCIForge{}, Publisher: &runPullRequestForge{}, MergeQueue: &runstate.MergeQueueStore{}}
	project.Config.Checks = []string{"npm run lint", "npm test", "pytest", "npm run stress"}
	project.Config.MergeQueueRaceCheck = "npm run stress"
	project.Config.PathChecks = []config.PathCheck{{Command: "npm run e2e", Paths: "ci/e2e.paths"}}
	project.Config.Environments = []config.Environment{{Name: "phone", Test: "npm run phone"}}
	project.Config.Approvals.Publishing, project.Config.Approvals.Integration = domain.ApprovalAutomatic, domain.ApprovalAutomatic
	project.Config.Execution.MergeQueue = true
	project.Config.Execution.CIChecks = config.CIChecks{Enabled: true, Local: []string{"npm run lint"}, Required: []string{"test"}}

	unnamed := "No forge check above is named after these declared checks: `pytest`."
	developer, reviewer := project.suiteRuns().forDeveloper(), project.suiteRuns().forReviewer()
	for who, text := range map[string]string{"the developer": developer, "the reviewer": reviewer} {
		requireSays(t, who, text,
			"by the names the forge shows: `test`.",
			"before the change lands: `npm run lint`, `npm run stress`.",
			"The harness runs `npm run e2e` itself, outside the developer's sandbox, for a change that touches a path `ci/e2e.paths` lists, and nothing runs it for any other change.",
			"The harness runs the test the project's configuration gives the environment \"phone\", for an item whose Environments: line names it.",
			unnamed, "otherwise nothing runs them on the commit")
		if strings.Contains(text, "npm run phone") {
			t.Errorf("%s is given the command of an environment's test, which a developer is not shown", who)
		}
		for _, ours := range []string{"make ", "go test", "dashboard", "Go package"} {
			if strings.Contains(text, ours) {
				t.Errorf("%s of a project not written in Go is told about %q", who, ours)
			}
		}
	}
	requireSays(t, "the developer", developer, developerRunsItOnce)
	requireSays(t, "the reviewer", reviewer, "the developer was told to run it once and say so, and that one run is the result that meets the condition")

	// With the merge queue off, the approved change meets every declared check on
	// this machine before it lands, so none is left for the developer.
	project.Config.Execution.MergeQueue = false
	if text := project.suiteRuns().forDeveloper(); strings.Contains(text, "No forge check above") || !strings.Contains(text, "`npm run lint`, `npm test`, `pytest`, `npm run stress`") {
		t.Errorf("with the merge queue off, the rule does not name every declared check as the harness's:\n%s", text)
	}
}

// Where the settings name nothing at all, the developer's one run is what there
// is.
func TestTheWholeSuiteRuleWhereNothingRunsOnTheCommit(t *testing.T) {
	t.Parallel()

	requireSays(t, "the developer", Pipeline{}.suiteRuns().forDeveloper(),
		"Nothing: this project's settings name no check.", "A suite not covered here is one nothing runs on the commit.", developerRunsItOnce)
}
