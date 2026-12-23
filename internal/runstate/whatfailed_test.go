package runstate

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
)

// stopsWithAFailingCheck is an update that stops the run on a failing check,
// the narrow-update path of writing a stop.
type stopsWithAFailingCheck struct{ at time.Time }

func (u stopsWithAFailingCheck) apply(state *State) (bool, error) {
	*state = stopAt(*state, u.at, StopChecks)
	state.CheckFailure = &CheckFailure{Command: "make test", ExitCode: 1, Output: "FAIL by update"}
	return true, nil
}

// requireWhatFailed fails on a stop written without all four parts.
func requireWhatFailed(t *testing.T, path string, stop RunStop, want StopFailure) {
	t.Helper()
	if stop.WhatFailed == nil {
		t.Fatalf("%s: stop = %#v, written without what failed", path, stop)
	}
	got := *stop.WhatFailed
	if got.Cause == "" || got.Item == "" || !got.Kind.Valid() {
		t.Fatalf("%s: what failed = %#v, want every part recorded", path, got)
	}
	if got.Cause != want.Cause || got.Step != want.Step || got.Item != want.Item || got.Kind != want.Kind || got.Check != want.Check || got.Provider != want.Provider {
		t.Fatalf("%s: what failed = %#v, want %#v", path, got, want)
	}
	if err := stop.Validate(); err != nil {
		t.Fatalf("%s: Validate() error = %v", path, err)
	}
}

// Every way the store writes a stop — creating a record already stopped, a
// save, and a narrow update — writes what failed in all four parts, and a
// stop's later settling writes do not change them.
func TestEveryPathThatWritesAStopWritesWhatFailed(t *testing.T) {
	t.Parallel()

	// A save that stops the run.
	store, running := stoppingStore(t)
	at := running.StartedAt.Add(time.Hour)
	stopped := stopAt(running, at, StopChecks)
	stopped.CheckFailure = &CheckFailure{Command: " make test ", ExitCode: 2, Output: "FAIL"}
	if err := store.Save(stopped); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	want := StopFailure{Cause: StopChecks, Step: PhaseChecking, Kind: FailedCheck, Check: "make test", Item: running.WorkItemID}
	saved := reload(t, store, running.RunID)
	stop, _ := saved.CurrentStop()
	requireWhatFailed(t, "save", stop, want)

	// A settling write that changes the check leaves the recorded parts alone.
	settled := saved
	settled.CheckFailure = &CheckFailure{Command: "make other", ExitCode: 1}
	settled.UpdatedAt = at.Add(time.Minute)
	if err := store.Save(settled); err != nil {
		t.Fatalf("Save() of the settling write error = %v", err)
	}
	again, _ := reload(t, store, running.RunID).CurrentStop()
	requireWhatFailed(t, "save after settling", again, want)

	// A narrow update that stops the run.
	updated, running := stoppingStore(t)
	if _, err := updated.Update(context.Background(), running.RunID, stopsWithAFailingCheck{at: running.StartedAt.Add(time.Hour)}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	stop, _ = reload(t, updated, running.RunID).CurrentStop()
	requireWhatFailed(t, "update", stop, want)

	// A record created already stopped.
	created, err := NewStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	fresh := testState(t, StatusRunning)
	fresh.Phase = PhaseDeveloping
	spawn := CauseSandboxSpawnFailure.StopClass()
	stoppedAtCreate := stopAt(fresh, fresh.StartedAt.Add(time.Minute), spawn)
	stoppedAtCreate.Environmental = &EnvironmentalRefusal{Cause: CauseSandboxSpawnFailure, Detail: "spawn refused", RecordedAt: fresh.StartedAt, NothingRan: true}
	if err := created.Create(stoppedAtCreate); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	stop, _ = reload(t, created, fresh.RunID).CurrentStop()
	requireWhatFailed(t, "create", stop, StopFailure{
		Cause: spawn, Step: PhaseDeveloping, Kind: FailedProvider, Provider: "refused by the environment: " + string(CauseSandboxSpawnFailure), Item: fresh.WorkItemID,
	})
}

// The third part takes the failing tests with their files where they were
// named, the failing check where they were not, the kind of provider error where
// no check failed, and says nothing was named otherwise.
func TestWhatFailedNamesTheTestsTheCheckOrTheProviderError(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	base := testState(t, StatusRunning)
	base.Phase = PhaseChecking

	tests := stopAt(base, at, StopRepairBudget)
	tests.CheckFailure = &CheckFailure{Command: "make test", ExitCode: 1, FailingTests: &checks.FailingTests{Tests: []checks.FailingTest{
		{Name: "TestB", File: "b_test.go"}, {Name: "TestA", File: "a_test.go"},
	}}}
	got := stopFailureOf(tests, StopRepairBudget)
	if got.Kind != FailedTests || got.Check != "make test" || len(got.Tests) != 2 || got.Tests[0].File != "a_test.go" {
		t.Fatalf("what failed = %#v, want the failing tests ordered by file", got)
	}

	unread := stopAt(base, at, StopRepairBudget)
	unread.CheckFailure = &CheckFailure{Command: "make test", ExitCode: 1, FailingTests: &checks.FailingTests{Unread: "a build failed"}}
	if got := stopFailureOf(unread, StopRepairBudget); got.Kind != FailedCheck || got.Check != "make test" || len(got.Tests) != 0 {
		t.Fatalf("what failed = %#v, want the check where its tests were not named", got)
	}

	environment := stopAt(base, at, CauseSandboxSpawnFailure.StopClass())
	environment.Environmental = &EnvironmentalRefusal{Cause: CauseSandboxSpawnFailure, Detail: "spawn refused at 10:00", RecordedAt: at}
	if got := stopFailureOf(environment, CauseSandboxSpawnFailure.StopClass()); got.Kind != FailedProvider || got.Provider != "refused by the environment: "+string(CauseSandboxSpawnFailure) {
		t.Fatalf("what failed = %#v, want the environment's refusal without its detail", got)
	}

	operator := stopAt(base, at, StopOperator)
	if got := stopFailureOf(operator, StopOperator); got.Kind != FailedNothingNamed || got.Check != "" || got.Provider != "" || got.Item != base.WorkItemID {
		t.Fatalf("what failed = %#v, want nothing named beside the cause, step and item", got)
	}
	for _, failure := range []StopFailure{got, stopFailureOf(operator, StopOperator)} {
		if err := failure.Validate(); err != nil {
			t.Fatalf("Validate() error = %v", err)
		}
	}
	if err := (StopFailure{Cause: StopChecks, Item: "x", Kind: FailedCheck}).Validate(); err == nil {
		t.Fatal("Validate() of a failed check naming no check = nil, want refused")
	}
}

// Two stops are the same failure exactly when all four parts match: output,
// time, run, attempt and evidence are not compared, and a difference in any one
// part makes them different failures.
func TestTwoStopsAreTheSameFailureExactlyWhenAllFourPartsMatch(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	stopFor := func(mutate func(*State), output string, when time.Time) RunStop {
		state := testState(t, StatusRunning)
		state.Phase = PhaseChecking
		state = stopAt(state, when, StopRepairBudget)
		state.CheckFailure = &CheckFailure{Command: "make test", ExitCode: 1, Output: output, FailingTests: &checks.FailingTests{Tests: []checks.FailingTest{{Name: "TestA", File: "a_test.go"}}}}
		if mutate != nil {
			mutate(&state)
		}
		return stopOf(state)
	}
	first := stopFor(nil, "FAIL: total = 3, want 4", at)
	second := stopFor(func(s *State) { s.RunID = "run-another"; s.Worker = &WorkerIdentity{Attempt: 4} }, "FAIL: total = 5, want 4\nmore output", at.Add(time.Hour))
	if first.Evidence.CheckOutput == second.Evidence.CheckOutput {
		t.Fatal("the two stops carry the same output, want different output for this test")
	}
	if !SameFailure(first, second) || !SameFailure(second, first) {
		t.Fatalf("SameFailure() = false for %#v and %#v, want the same failure with different output", first.WhatFailed, second.WhatFailed)
	}

	for name, mutate := range map[string]func(*State){
		"cause": func(s *State) { s.StopClass = StopChecks },
		"step":  func(s *State) { s.Phase = PhaseReviewing },
		"check": func(s *State) { s.CheckFailure.Command = "make race"; s.CheckFailure.FailingTests = nil },
		"tests": func(s *State) {
			s.CheckFailure.FailingTests = &checks.FailingTests{Tests: []checks.FailingTest{{Name: "TestA", File: "other_test.go"}}}
		},
		"provider error": func(s *State) { s.CheckFailure = nil; s.ProviderStop = ProviderStopStalled },
		"item":           func(s *State) { s.WorkItemID = "yoyodyne-another" },
	} {
		if other := stopFor(mutate, "FAIL: total = 3, want 4", at); SameFailure(first, other) {
			t.Errorf("SameFailure() = true for stops differing in the %s, want different failures: %#v and %#v", name, first.WhatFailed, other.WhatFailed)
		}
	}
	// Two provider errors of different kinds differ too.
	stalled := stopFor(func(s *State) { s.CheckFailure = nil; s.ProviderStop = ProviderStopStalled }, "", at)
	spent := stopFor(func(s *State) { s.CheckFailure = nil; s.ProviderStop = ProviderStopBudgetExhausted }, "", at)
	if SameFailure(stalled, spent) {
		t.Fatal("SameFailure() = true for two kinds of provider error, want different failures")
	}
}

// A run record written before what failed was recorded still loads, and its
// stops are the same failure as no other stop, not even one exactly like them.
func TestAStopWrittenBeforeWhatFailedWasRecordedLoadsAndMatchesNothing(t *testing.T) {
	t.Parallel()

	store, running := stoppingStore(t)
	stopped := stopAt(running, running.StartedAt.Add(time.Hour), StopChecks)
	stopped.CheckFailure = &CheckFailure{Command: "make test", ExitCode: 2, Output: "FAIL"}
	if err := store.Save(stopped); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	// Take the parts off the stored record, as an earlier build wrote it.
	path, err := store.statePath(running.RunID)
	if err != nil {
		t.Fatalf("statePath() error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	for _, stop := range raw["stops"].([]any) {
		delete(stop.(map[string]any), "what_failed")
	}
	older, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	if strings.Contains(string(older), "what_failed") {
		t.Fatal("the older record still carries what failed")
	}
	if err := os.WriteFile(path, older, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	loaded := reload(t, store, running.RunID)
	stop, ok := loaded.CurrentStop()
	if !ok || stop.WhatFailed != nil || stop.Reason != StopChecks {
		t.Fatalf("stop = %#v, %t, want the older stop loaded without what failed", stop, ok)
	}
	if SameFailure(stop, stop) {
		t.Fatal("SameFailure() = true for an older stop and itself, want it the same failure as no other stop")
	}
	if current := stopOf(stopped); SameFailure(stop, current) || SameFailure(current, stop) {
		t.Fatal("SameFailure() = true between an older stop and one recording what failed, want false")
	}
}
