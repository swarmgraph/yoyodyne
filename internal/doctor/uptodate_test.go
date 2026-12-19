package doctor

import (
	"strings"
	"testing"
)

// mergeQueueSection turns the harness's merge queue on, appended to a
// configuration that has no execution section.
const mergeQueueSection = `execution:
  merge_queue: true
`

// githubAnswers has the world's GitHub answer about main's protection: its
// rulesets, its branch, and its required status checks.
func githubAnswers(w *world, rules, branch, required string) {
	w.runner.reply("remote get-url", succeeded("https://github.com/acme/thing.git\n"))
	w.runner.reply("symbolic-ref", succeeded("main\n"))
	w.runner.reply("{repo}/branches/main", succeeded(branch))
	w.runner.reply("rules/branches/main", succeeded(rules))
	// Registered last so it is matched before the branch's own endpoint, whose
	// path it extends.
	w.runner.reply("protection/required_status_checks", succeeded(required))
}

// A target whose protection does not require branches to be up to date is
// reported, with the step a person takes, whether the merge queue is on or
// off, and the harness asks GitHub to change nothing.
func TestDoctorReportsAMissingUpToDateRequirementWhateverTheMergeQueueSwitch(t *testing.T) {
	t.Parallel()

	for name, configuration := range map[string]string{
		"merge queue off": publishingConfig,
		"merge queue on":  publishingConfig + mergeQueueSection,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			world := newWorld(t)
			world.configuration = configuration
			githubAnswers(world, `[]`, `{"name":"main","protected":true}`, `{"strict":false,"contexts":["test"]}`)
			report := world.diagnose()
			finding, found := findingFor(report, upToDateCheck)
			if !found || finding.Status != StatusWarning {
				t.Fatalf("%s = %#v, want a warning: %s", upToDateCheck, finding, render(report))
			}
			if !strings.Contains(finding.Summary, "does not require branches to be up to date with main") ||
				!strings.Contains(finding.Remedy, "Require branches to be up to date before merging") ||
				!strings.Contains(finding.Remedy, "never changes repository settings") {
				t.Fatalf("finding = %#v, want it naming the setting and that a person turns it on", finding)
			}
			for _, command := range world.runner.commands {
				joined := strings.Join(command, " ")
				if strings.Contains(joined, "api") && !strings.Contains(joined, "--method GET") {
					t.Fatalf("doctor asked GitHub for something other than a reading: %s", joined)
				}
			}
		})
	}
}

func TestDoctorSaysSoWhenTheTargetRequiresBranchesToBeUpToDate(t *testing.T) {
	t.Parallel()

	for name, configuration := range map[string]string{
		"merge queue off": publishingConfig,
		"merge queue on":  publishingConfig + mergeQueueSection,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			world := newWorld(t)
			world.configuration = configuration
			githubAnswers(world, `[{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":true}}]`, `{"name":"main","protected":false}`, `{}`)
			finding, found := findingFor(world.diagnose(), upToDateCheck)
			if !found || finding.Status != StatusOK || !strings.Contains(finding.Detail, "ruleset") {
				t.Fatalf("%s = %#v, want it found required by the ruleset", upToDateCheck, finding)
			}
		})
	}
}

// A project the harness publishes nothing for lands nothing through GitHub,
// so GitHub is not asked about the branch.
func TestDoctorDoesNotAskAboutUpToDateWhereTheHarnessPublishesNothing(t *testing.T) {
	t.Parallel()

	world := newWorld(t)
	report := world.diagnose()
	finding, found := findingFor(report, upToDateCheck)
	if !found || finding.Status != StatusOK {
		t.Fatalf("%s = %#v, want ok", upToDateCheck, finding)
	}
	for _, command := range world.runner.commands {
		if strings.Contains(strings.Join(command, " "), "rules/branches") {
			t.Fatalf("GitHub was asked about the branch: %v", command)
		}
	}
}
