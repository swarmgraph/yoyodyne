package config

import (
	"fmt"
	"strings"
	"time"
)

// Main's checks from the forge: main_forge_checks and
// execution.main_forge_wait_limit (section 2 of
// docs/designs/checks-design.md).
//
// main_forge_checks names checks as the forge shows them on commits of the
// target branch; the check of main reads their result for the branch's head in
// place of running anything here for them (internal/maincheck). It never pairs
// a forge check with a local command: whatever stays in main_checks still runs
// here. Empty, the default, reads nothing from the forge.
//
// It chooses where a result is read from and grants nothing.

const (
	// DefaultMainForgeWaitLimit is how long, from the head commit's own commit
	// time, the harness waits for every named forge check to finish on it.
	DefaultMainForgeWaitLimit = Duration(2 * time.Hour)
	// MinMainForgeWaitLimit is the shortest a project may set: a whole suite on
	// the forge takes longer than a few minutes to start and finish.
	MinMainForgeWaitLimit = Duration(30 * time.Minute)
)

// MainForgeWaitLimitInForce is execution.main_forge_wait_limit, with zero read
// as the default.
func (e Execution) MainForgeWaitLimitInForce() time.Duration {
	if e.MainForgeWaitLimit <= 0 {
		return DefaultMainForgeWaitLimit.Duration()
	}
	return e.MainForgeWaitLimit.Duration()
}

// mainForgeCheckProblems is what is refused when the setting is read: a blank
// name, a name given twice, a wait limit under the shortest allowed, and a
// non-empty list where the project's forge adapter cannot read check results
// for a named commit.
func mainForgeCheckProblems(c Config) []string {
	var problems []string
	seen := map[string]bool{}
	for index, name := range c.MainForgeChecks {
		key := strings.TrimSpace(name)
		switch {
		case key == "":
			problems = append(problems, fmt.Sprintf("main forge check %d cannot be empty", index))
		case seen[key]:
			problems = append(problems, fmt.Sprintf("main_forge_checks names %q more than once", name))
		}
		seen[key] = true
	}
	if limit := c.Execution.MainForgeWaitLimit; limit != 0 && limit < MinMainForgeWaitLimit {
		problems = append(problems, fmt.Sprintf("execution.main_forge_wait_limit must be at least %s", time.Duration(MinMainForgeWaitLimit)))
	}
	if len(c.MainForgeChecks) > 0 && !ForgeAdapterCan(c.ProjectForgeAdapter(), ForgeReadCheckResults) {
		problems = append(problems, fmt.Sprintf("main_forge_checks names checks, but this project's forge adapter (%s) cannot %s", c.ProjectForgeAdapter(), ForgeReadCheckResults))
	}
	return problems
}
