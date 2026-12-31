package orchestrator

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// How a work item's condition asking for a whole test suite to pass is read.
// Every change is held to its project's checks already, so such a condition is
// met by the result the harness has for the commit it makes of the change, and
// a developer running the suite as well only spends hours on what is run again.
// The developer and the reviewer are told the same reading beside the item, and
// it is worked out here, once, from the project's own settings.

// wholeSuitesHeading opens the section in both roles' instructions.
const wholeSuitesHeading = "# Conditions that ask for a whole test suite to pass"

// suiteRuns is what a project's settings say runs on the commit the harness
// makes of a change, without the developer running it.
type suiteRuns struct {
	// forge is the required checks the project's forge runs, by the names the
	// forge shows. Empty where the project's checks run only in the harness.
	forge []string
	// harness is the declared checks the harness runs itself.
	harness []string
	// byPath is the checks the harness runs only for a change that touches what
	// they vouch for.
	byPath []config.PathCheck
	// environments is the declared environments, whose tests the harness runs
	// for an item that names them.
	environments []config.Environment
	// unnamed is the declared checks the harness leaves to the forge that no
	// required check is named after, so nothing in the settings says they run.
	unnamed []string
}

// suiteRuns reads what runs on the commit from the project's settings, on the
// same questions the checks themselves are chosen by: ciFlow for a run's own
// checks, and quickQueueChecks for a merge queue candidate's.
func (p Pipeline) suiteRuns() suiteRuns {
	runs := suiteRuns{harness: p.Config.Checks, byPath: p.Config.PathChecks, environments: p.Config.Environments}
	ci := p.Config.Execution.CIChecks
	if !ci.Enabled || p.CIForge == nil {
		return runs
	}
	runs.forge = ci.Required
	if p.landing() != config.MergeQueueLands || p.MergeQueue == nil || !p.forgeChecksStandIn() {
		// The approved change still meets every declared check on this machine
		// before it lands (checkCandidateWhole).
		return runs
	}
	runs.harness = shortLocalChecks(p.Config.Checks, ci.Local)
	for _, check := range p.Config.Checks {
		// requiresRaceCheck is the one link the settings have between a forge's
		// check and a local command: the name is a word of the command.
		switch {
		case slices.Contains(runs.harness, check) || requiresRaceCheck(ci.Required, check):
		case check == p.Config.MergeQueueRaceCheck:
			runs.harness = append(runs.harness, check)
		default:
			runs.unnamed = append(runs.unnamed, check)
		}
	}
	return runs
}

// describe is what runs on the commit, one line for each kind.
func (r suiteRuns) describe() string {
	var lines []string
	if len(r.forge) > 0 {
		lines = append(lines, "- The project's forge runs these required checks on the pushed commit, by the names the forge shows: "+codeList(r.forge)+".")
	}
	if len(r.harness) > 0 {
		lines = append(lines, "- The harness runs these checks itself, outside the developer's sandbox, before the change lands: "+codeList(r.harness)+".")
	}
	for _, check := range r.byPath {
		lines = append(lines, fmt.Sprintf("- The harness runs `%s` itself, outside the developer's sandbox, for a change that touches a path `%s` lists, and nothing runs it for any other change.", check.Command, check.Paths))
	}
	for _, environment := range r.environments {
		// The environment is named and its command is not: a developer is told
		// which environments are tested, never what the test runs or looks for
		// (environmenttests.go).
		lines = append(lines, fmt.Sprintf("- The harness runs the test the project's configuration gives the environment %q, for an item whose Environments: line names it.", environment.Name))
	}
	if len(r.unnamed) > 0 {
		lines = append(lines, "- No forge check above is named after these declared checks: "+codeList(r.unnamed)+". Where one of the forge's checks is the same suite under another name, its result counts; otherwise nothing runs them on the commit.")
	}
	if len(lines) == 0 {
		lines = append(lines, "- Nothing: this project's settings name no check.")
	}
	return "What runs on that commit, from this project's settings:\n\n" + strings.Join(lines, "\n") + "\n\nA command that only runs suites listed here is covered by them. A suite not covered here is one nothing runs on the commit.\n\n"
}

// codeList is the names in code formatting, separated by commas.
func codeList(names []string) string {
	quoted := make([]string, len(names))
	for index, name := range names {
		quoted[index] = "`" + strings.TrimSpace(name) + "`"
	}
	return strings.Join(quoted, ", ")
}

// forDeveloper is the section a developer is given beside its work item.
func (r suiteRuns) forDeveloper() string {
	return wholeSuitesHeading + `

A condition of the work item may ask for a whole test suite, or a whole check, to pass. Every change is held to that already, so the result that meets it is the one the harness has for the commit it makes of your change, from the forge or from its own run, and not a run of yours. Where other guidance on testing differs from this section, this section decides.

` + r.describe() + `- Run the tests your change adds or touches, by name or by package, and record those. Do not run a whole suite to meet such a condition.
- Where the item names a suite that nothing runs on the commit, run it once, when the change is otherwise finished, and say in your summary that you ran it, that nothing else does, and how it ended.
- Where the item says in plain words that it needs a whole suite run for a measurement, run it.
- In your summary, answer such a condition by saying which run of the forge's or the harness's meets it. That result is not in when you hand the change over, so report it neither as passed nor as failed.

`
}

// forReviewer is the same reading as the change's reviewer is given it.
func (r suiteRuns) forReviewer() string {
	return wholeSuitesHeading + `

A condition of the work item may ask for a whole test suite, or a whole check, to pass. Every change is held to that already, so the result that meets it is the one the harness has for the commit it makes of the change, from the forge or from its own run, and not a run of the developer's. The developer was told to run only the tests the change adds or touches, and to record those.

` + r.describe() + `- That the developer did not run a whole suite listed here is never a finding, and never a reason to call a condition unmet.
- Read the result from the check results in the evidence. Where it is not in yet, say in "summary" that it is not in yet. That is neither a pass nor a fault of the change: do not report the suite as passed, give no finding for it, and neither withhold an approval nor approve as evidence on account of it. The harness lands nothing without it.
- Where nothing runs a suite the item names on the commit, the developer was told to run it once and say so, and that one run is the result that meets the condition. If the developer's record and summary show no such run and no reason for its absence, the condition has no result at all, and that is a finding.
- Where the item says in plain words that it needs a whole suite run for a measurement, the developer runs it, and a missing measurement is a finding like any other missing work.

`
}

// itemForDeveloper is the work item as a developer session is given it, after
// how its conditions on whole suites are read.
func (a *activeRun) itemForDeveloper() string {
	return a.pipeline.suiteRuns().forDeveloper() + a.context
}

// wholeSuitesForReview is what a change's reviewer is told, and empty for a
// change no developer wrote, which has no such condition to answer.
func (p Pipeline) wholeSuitesForReview(state runstate.State) string {
	if state.HarnessAuthored() {
		return ""
	}
	return p.suiteRuns().forReviewer()
}
