package mergequeuetests

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// countingCheck is a check that appends a line to a file each time it runs, and
// the file.
func countingCheck(t *testing.T) (string, string) {
	t.Helper()
	counted := filepath.Join(t.TempDir(), "counted.txt")
	return "echo ran >> " + counted, counted
}

func lines(t *testing.T, path string) int {
	t.Helper()
	read, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(strings.Fields(string(read)))
}

// declaredQueue is a queue run whose project configures three checks: one told
// what the change touches, one that counts its runs, and the race check, told
// the same way. Its queue declares only the first two, or only the first.
func declaredQueue(t *testing.T) (r *testharness.QueueRun, wholeTold, counted, raceTold string) {
	t.Helper()
	r, wholeTold = testharness.NewGoQueueRun(t)
	count, counted := countingCheck(t)
	race, raceTold := testharness.ToldCheck(t)
	r.Pipeline.Config.Checks = []string{r.Pipeline.Config.Checks[0], count, race}
	r.Pipeline.Config.Execution.MergeQueue = true
	return r, wholeTold, counted, raceTold
}

func landOne(t *testing.T, r *testharness.QueueRun) (runstate.MergeQueueGeneration, runstate.State) {
	t.Helper()
	outcome := r.Run(t)
	if outcome.Status != runstate.StatusSucceeded || outcome.MergeQueue == nil {
		t.Fatalf("Run() = %#v, want the approved change admitted to the queue", outcome)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if pass := r.Driver().Pass(ctx, outcome.MergeQueue.Key()); pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want the candidate landed", pass)
	}
	generations, err := r.Queue.Generations(outcome.MergeQueue.Key(), outcome.MergeQueue.EntryID)
	if err != nil || len(generations) == 0 {
		t.Fatalf("generations = %#v, %v", generations, err)
	}
	state, err := r.Runs.Load(outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	return generations[len(generations)-1], state
}

// A project that declares no list has every configured check run whole on the
// candidate.
func TestWithNoDeclaredListTheQueueRunsEveryConfiguredCheckWhole(t *testing.T) {
	t.Parallel()

	r, wholeTold, counted, raceTold := declaredQueue(t)
	r.Pipeline.Config.MergeQueueRaceCheck = "" // nothing declared, so nothing is added either
	generation, _ := landOne(t, r)
	if !slices.Equal(generation.Checks.Commands, r.Pipeline.Config.Checks) || generation.Checks.Declared != nil {
		t.Fatalf("the queue checked the candidate by %#v, want every configured check and no declaration", generation.Checks)
	}
	if got := testharness.ReadTold(t, wholeTold); !slices.Equal(got, []string{"./internal/checks", "./..."}) {
		t.Fatalf("the first check was told %q, want the run's narrowed pass and the queue's whole one", got)
	}
	if got := testharness.ReadTold(t, raceTold); !slices.Equal(got, []string{"./internal/checks", "./..."}) {
		t.Fatalf("the race check was told %q, want it run whole by the queue", got)
	}
	if lines(t, counted) != 2 {
		t.Fatalf("the counting check ran %d times, want the run's and the queue's", lines(t, counted))
	}
}

// A project that declares a list has exactly those checks run whole on the
// candidate, and the list and its digest are on the candidate's evidence.
func TestADeclaredListIsExactlyWhatTheQueueRunsAndIsRecordedWithTheCandidate(t *testing.T) {
	t.Parallel()

	r, wholeTold, counted, raceTold := declaredQueue(t)
	declared := []string{r.Pipeline.Config.Checks[0]}
	r.Pipeline.Config.MergeQueueChecks = declared
	generation, _ := landOne(t, r)
	if !slices.Equal(generation.Checks.Commands, declared) {
		t.Fatalf("the queue checked the candidate by %q, want exactly the declared %q", generation.Checks.Commands, declared)
	}
	want := runstate.NewMergeQueueCheckConfiguration(declared).Digest
	if generation.Checks.Declared == nil || !slices.Equal(generation.Checks.Declared.Commands, declared) || generation.Checks.Declared.Digest != want || generation.Checks.Digest != want {
		t.Fatalf("recorded declaration = %#v (digest %q), want the list %q with digest %q", generation.Checks.Declared, generation.Checks.Digest, declared, want)
	}
	if got := testharness.ReadTold(t, wholeTold); !slices.Equal(got, []string{"./internal/checks", "./..."}) {
		t.Fatalf("the declared check was told %q, want it run whole over the candidate", got)
	}
	if lines(t, counted) != 1 || len(testharness.ReadTold(t, raceTold)) != 1 {
		t.Fatalf("the checks left off the list ran %d and %d times, want only the run's own before review", lines(t, counted), len(testharness.ReadTold(t, raceTold)))
	}
	if got := generation.CheckRun; got == nil || len(got.Results) != 1 || got.Results[0].Command != declared[0] || !got.Results[0].Passed {
		t.Fatalf("check run = %#v, want one passing result of the declared check", got)
	}
}

// A change whose approved head has a passing race result is not checked by the
// race check again at the queue, and one whose head has none is, told only the
// packages the change touches.
func TestTheQueueAddsTheNarrowedRaceCheckWhereTheApprovedHeadHasNoPassingResult(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name      string
		forget    bool
		wantTold  []string
		wantAdded bool
	}{
		{name: "the head passed the race check", wantTold: []string{"./internal/checks"}},
		{name: "the head has no passing race result", forget: true, wantTold: []string{"./internal/checks", "./internal/checks"}, wantAdded: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			r, _, _, raceTold := declaredQueue(t)
			race := r.Pipeline.Config.Checks[2]
			declared := r.Pipeline.Config.Checks[:2:2]
			r.Pipeline.Config.MergeQueueChecks, r.Pipeline.Config.MergeQueueRaceCheck = declared, race
			outcome := r.Run(t)
			if outcome.MergeQueue == nil {
				t.Fatalf("Run() = %#v, want the change admitted", outcome)
			}
			if test.forget {
				state, err := r.Runs.Load(outcome.RunID)
				if err != nil {
					t.Fatal(err)
				}
				state.ChecksPassed.Commands = slices.DeleteFunc(slices.Clone(state.ChecksPassed.Commands), func(command string) bool { return command == race })
				if err := r.Runs.Save(state); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			if pass := r.Driver().Pass(ctx, outcome.MergeQueue.Key()); pass.Outcome != runstate.MergeQueuePassLanded {
				t.Fatalf("Pass() = %#v, want the candidate landed", pass)
			}
			generations, err := r.Queue.Generations(outcome.MergeQueue.Key(), outcome.MergeQueue.EntryID)
			if err != nil || len(generations) == 0 {
				t.Fatalf("generations = %#v, %v", generations, err)
			}
			generation := generations[len(generations)-1]
			if got := slices.Contains(generation.Checks.Commands, race); got != test.wantAdded {
				t.Fatalf("the queue checked the candidate by %q; race check among them = %v, want %v", generation.Checks.Commands, got, test.wantAdded)
			}
			if generation.Checks.Declared == nil || !slices.Equal(generation.Checks.Declared.Commands, declared) {
				t.Fatalf("recorded declaration = %#v, want the declared list %q without the added check", generation.Checks.Declared, declared)
			}
			if got := testharness.ReadTold(t, raceTold); !slices.Equal(got, test.wantTold) {
				t.Fatalf("the race check was told %q, want %q", got, test.wantTold)
			}
		})
	}
}
