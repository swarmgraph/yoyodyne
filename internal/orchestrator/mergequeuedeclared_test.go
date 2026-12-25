package orchestrator

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestARaceResultOwedIsReadFromTheApprovedHeadsRecord(t *testing.T) {
	t.Parallel()

	const race, head = "make race", "abc"
	passed := func(mutate func(*runstate.ChecksPassed)) runstate.State {
		evidence := &runstate.ChecksPassed{Commit: head, Commands: []string{"make test", race}, Narrowed: "./a"}
		mutate(evidence)
		return runstate.State{ChecksPassed: evidence}
	}
	for _, test := range []struct {
		name string
		run  runstate.State
		want bool
	}{
		{name: "passed over the approved head", run: passed(func(*runstate.ChecksPassed) {}), want: false},
		{name: "passed whole over the approved head", run: passed(func(c *runstate.ChecksPassed) { c.Narrowed = "" }), want: false},
		{name: "no record of the change", run: runstate.State{}, want: true},
		{name: "passed over another commit", run: passed(func(c *runstate.ChecksPassed) { c.Commit = "other" }), want: true},
		{name: "could not run", run: passed(func(c *runstate.ChecksPassed) { c.Commands = []string{"make test"} }), want: true},
		{name: "the change touches no Go package", run: passed(func(c *runstate.ChecksPassed) {
			c.Commands, c.Narrowed = []string{"make test"}, "no Go package (the change touches none)"
		}), want: false},
	} {
		if got := raceOwed(test.run, head, race); got != test.want {
			t.Errorf("%s: raceOwed() = %v, want %v", test.name, got, test.want)
		}
	}
}

// With the queue on, the run's own whole check is left to the queue only where
// the queue ran its declared list whole on the landing commit, every check on it
// passed, and the approved head carries a passing race result or the queue ran
// the narrowed race check.
func TestTheQueueStandsInForADeclaredListOnlyWhereItsRaceCheckIsCovered(t *testing.T) {
	t.Parallel()

	finished := time.Now()
	generation := func(results ...runstate.MergeQueueCheckResult) runstate.MergeQueueGeneration {
		g := runstate.MergeQueueGeneration{Number: 3, EntryID: "entry", TargetBranch: "main", TargetBase: "base", Candidate: "candidate"}
		g.CheckRun = &runstate.MergeQueueCheckEvidence{Binding: g.Binding(), FinishedAt: &finished, Results: results}
		return g
	}
	pass := func(command string) runstate.MergeQueueCheckResult {
		return runstate.MergeQueueCheckResult{Command: command, Passed: true}
	}
	run := func(raceOnHead bool) runstate.State {
		commands := []string{"make test", "make vet", "make race"}
		if !raceOnHead {
			commands = commands[:2]
		}
		return runstate.State{RunID: "run-1", ChecksPassed: &runstate.ChecksPassed{Commit: "head", Commands: commands, Narrowed: "./a", WholeLeftToQueue: true}}
	}
	declaration := queueDeclaration{Checks: []string{"make test", "make vet"}, Race: "make race", Head: "head"}
	for _, test := range []struct {
		name       string
		run        runstate.State
		generation runstate.MergeQueueGeneration
		want       string
	}{
		{name: "the head passed the race check and the queue ran its list", run: run(true), generation: generation(pass("make test"), pass("make vet"))},
		{name: "the queue ran the narrowed race check the head lacked", run: run(false), generation: generation(pass("make test"), pass("make vet"), pass("make race"))},
		{name: "the head lacks the race check and the queue did not run it", run: run(false), generation: generation(pass("make test"), pass("make vet")), want: "make race is not among the queue's checks"},
		{name: "a declared check did not pass", run: run(true), generation: generation(pass("make test"), runstate.MergeQueueCheckResult{Command: "make vet"}), want: "make vet did not pass"},
		{name: "a declared check was not run", run: run(true), generation: generation(pass("make test")), want: "make vet is not among the queue's checks"},
	} {
		got := mergeQueueStandsIn(test.run, runstate.MergeQueueHarness, test.generation, nil, declaration, nil)
		if test.want == "" && got != "" || test.want != "" && !strings.Contains(got, test.want) {
			t.Errorf("%s: mergeQueueStandsIn() = %q, want %q", test.name, got, test.want)
		}
	}
}
