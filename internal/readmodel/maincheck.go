package readmodel

// The checks of the head of the target branch (internal/maincheck), as every
// surface reads them, for each source in use: when the branch last passed
// them, and what the latest run came to where that is anything else.

import (
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// MainCheckRecord is the record of runs on the branch. It is satisfied by
// *runstate.MainCheckStore.
type MainCheckRecord interface {
	List() ([]runstate.MainCheckRun, error)
}

// MainChecks is where the branch stands with the checks of one source: this
// machine's run of main_checks, or the forge's results for main_forge_checks
// (docs/designs/main-checks-from-the-forge.md). Each source is read on its
// own, so neither covers a failure of the other.
type MainChecks struct {
	// From is the source.
	From runstate.MainCheckSource `json:"from,omitempty"`
	// LastPassed is the latest run that passed on its first run, and nil where
	// none has: a run that passed only when its failing tests were run once
	// more is not a clean run (runstate.MainCheckStanding).
	LastPassed *runstate.MainCheckRun `json:"last_passed,omitempty"`
	// Latest is the latest run, whatever it came to.
	Latest runstate.MainCheckRun `json:"latest"`
	// LatestResult is the latest run that passed or failed, where it is not
	// Latest: a failure stays the standing until a later commit passes, so a
	// later run that could not run does not hide it.
	LatestResult *runstate.MainCheckRun `json:"latest_result,omitempty"`
}

// ReadMainChecks reads the record, for this machine and for the forge. A
// product with no record wired, or one whose source has never recorded a run,
// reads nil for it and says nothing; a record that cannot be read says so
// rather than reading as no runs.
func ReadMainChecks(record MainCheckRecord) (here, forge *MainChecks, problem string) {
	if record == nil {
		return nil, nil, ""
	}
	runs, err := record.List()
	if err != nil {
		return nil, nil, fmt.Sprintf("the record of checks on the branch could not be read: %v", err)
	}
	return readMainChecksFrom(runs, runstate.MainCheckFromHere), readMainChecksFrom(runs, runstate.MainCheckFromForge), ""
}

func readMainChecksFrom(runs []runstate.MainCheckRun, from runstate.MainCheckSource) *MainChecks {
	standing := runstate.ReadMainCheckStanding(runs, from)
	if standing.Latest == nil {
		return nil
	}
	checks := &MainChecks{From: from, LastPassed: standing.LatestPassed, Latest: *standing.Latest}
	if result := standing.LatestResult; result != nil && !result.StartedAt.Equal(standing.Latest.StartedAt) {
		checks.LatestResult = result
	}
	return checks
}

// RenderMainChecks is the checks on the branch as `yoyo status` prints them
// under the four lines: for each source in use, when the branch last passed
// its checks, and the latest run where it did not pass.
func (s Standing) RenderMainChecks() string {
	if s.MainChecksProblem != "" {
		return "\nChecks on main: could not be read: " + s.MainChecksProblem + "\n"
	}
	var text strings.Builder
	for _, checks := range []*MainChecks{s.MainForgeChecks, s.MainChecks} {
		if checks != nil {
			checks.render(&text)
		}
	}
	return text.String()
}

func (checks MainChecks) render(text *strings.Builder) {
	source := checks.From.Words()
	if passed := checks.LastPassed; passed != nil {
		fmt.Fprintf(text, "\nChecks on main, %s: last passed on %s at %s, in the run started at %s\n", source, passed.Branch, shortCommit(passed.Commit), runstate.LocalStamp(passed.StartedAt))
	} else {
		fmt.Fprintf(text, "\nChecks on main, %s: no run has passed on its first try yet\n", source)
	}
	latest := checks.Latest
	if latest.Outcome == runstate.MainCheckPassed {
		var underLoad []string
		for _, check := range latest.Checks {
			if check.FirstRun != nil {
				underLoad = append(underLoad, check.Command+" ("+strings.Join(check.FirstRun.FailingTests, ", ")+")")
			}
		}
		if len(underLoad) > 0 {
			fmt.Fprintf(text, "  Latest run, on %s at %s, passed only when its failing tests were run once more, so it is not counted as a clean run and they fail under load: %s\n",
				shortCommit(latest.Commit), runstate.LocalStamp(latest.StartedAt), strings.Join(underLoad, "; "))
		}
		return
	}
	renderRun(text, "LATEST RUN", latest)
	if result := checks.LatestResult; result != nil && result.Outcome == runstate.MainCheckFailed {
		renderRun(text, "LATEST RESULT", *result)
	}
}

// renderRun is one line for a run that did not pass: its outcome, its commit,
// and its failing checks with their tests and links, or what it said.
func renderRun(text *strings.Builder, label string, run runstate.MainCheckRun) {
	on := ""
	if run.Commit != "" {
		on = " on " + shortCommit(run.Commit)
	}
	fmt.Fprintf(text, "  %s %s%s, started at %s", label, strings.ToUpper(run.Outcome.Words()), on, runstate.LocalStamp(run.StartedAt))
	var failing []string
	for _, check := range run.Checks {
		if check.Outcome == runstate.MainCheckFailed {
			named := check.Command
			if len(check.FailingTests) > 0 {
				named += " (" + strings.Join(check.FailingTests, ", ") + ")"
			}
			if check.URL != "" {
				named += " " + check.URL
			}
			failing = append(failing, named)
		}
	}
	if len(failing) > 0 {
		fmt.Fprintf(text, ": %s", strings.Join(failing, "; "))
	} else if run.Detail != "" {
		fmt.Fprintf(text, ": %s", run.Detail)
	}
	text.WriteString("\n")
}

func shortCommit(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}
