package publish

import (
	"context"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

func settingsRunner() *scriptedRunner {
	ok := func(stdout string) execution.ProcessResult {
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: stdout}
	}
	runner := &scriptedRunner{}
	runner.reply("remote get-url", ok("https://example.invalid/acme/thing\n"))
	runner.reply("{repo} --jq", ok(`{"default_branch":"main","allow_merge_commit":true,"allow_squash_merge":true,"allow_rebase_merge":false,"allow_auto_merge":true,"delete_branch_on_merge":true}`))
	runner.reply("{repo}/branches/main", ok(`{"name":"main","protected":true,"protection":{"required_status_checks":{"contexts":["build"]}}}`))
	runner.reply("rules/branches/main", ok(`[{"type":"merge_queue","ruleset_id":7},{"type":"pull_request","ruleset_id":7}]`))
	runner.reply("rulesets/7", ok(`{"id":7,"name":"main merge queue","enforcement":"active"}`))
	return runner
}

// The reading the operator's assistant made by hand on October 21, 2026: the
// "main merge queue" ruleset is active on the default branch with the
// merge_queue rule, and classic protection requires the "build" check.
func TestRepositorySettingsReadsProtectionRulesetsAndMergeSettings(t *testing.T) {
	t.Parallel()
	settings, err := (GitHub{Runner: settingsRunner()}).RepositorySettings(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if settings.Branch != "main" || !settings.BranchProtection || len(settings.RequiredChecks) != 1 || settings.RequiredChecks[0] != "build" {
		t.Fatalf("settings = %#v", settings)
	}
	if len(settings.Rulesets) != 1 || settings.Rulesets[0].Name != "main merge queue" || !settings.MergeQueueRequired() {
		t.Fatalf("rulesets = %#v", settings.Rulesets)
	}
	says := settings.Says()
	for _, want := range []string{
		`branch protection on main (the default branch): on, requiring the checks "build"`,
		`ruleset "main merge queue" (active) applies to main with the rules merge_queue, pull_request`,
		"the forge's merge queue is required on main",
		"the repository allows merge commits, squash merging, auto-merge, deleting a branch once merged",
		"the repository does not allow rebase merging",
		"did not show the harness's account whether it allows updating a pull request's branch",
	} {
		if !strings.Contains(says, want) {
			t.Errorf("Says() = %q, want it to contain %q", says, want)
		}
	}
}

func TestRepositorySettingsUnansweredIsAnError(t *testing.T) {
	t.Parallel()
	runner := settingsRunner()
	runner.reply("rules/branches/main", execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "gh: Server Error (HTTP 502)\n"})
	if got, err := (GitHub{Runner: runner}).RepositorySettings(context.Background(), "main"); err == nil {
		t.Fatalf("RepositorySettings() = %#v, want an error", got)
	}
	// A ruleset whose name is not given is still read, by its number.
	runner = settingsRunner()
	runner.reply("rulesets/7", execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "gh: Not Found (HTTP 404)\n"})
	settings, err := (GitHub{Runner: runner}).RepositorySettings(context.Background(), "main")
	if err != nil || !strings.Contains(settings.Says(), "ruleset 7 applies to main") || !settings.MergeQueueRequired() {
		t.Fatalf("RepositorySettings() = %q, %v", settings.Says(), err)
	}
	if _, err := (GitHub{Runner: settingsRunner()}).RepositorySettings(context.Background(), "--main"); err == nil {
		t.Fatal("RepositorySettings() accepted a branch that reads as an option")
	}
}
