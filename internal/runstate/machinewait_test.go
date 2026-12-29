package runstate

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// The waits grow, are never within the same second, and stop at the bound.
func TestTheWaitsForTheMachineGrowAndStopAtFifteenMinutes(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	var wait MachineWait
	var waits []int
	for wait.BeginWait(now) {
		waits = append(waits, int(wait.NextLookAt.Sub(now)/time.Second))
		wait.Looks++
	}
	total := 0
	for _, seconds := range waits {
		total += seconds
	}
	if !slices.Equal(waits[:8], []int{5, 8, 13, 21, 34, 55, 60, 60}) || slices.Min(waits) < 5 || total != 900 {
		t.Fatalf("waits = %v (%d seconds), want 5, 8, 13, 21, 34, 55, then a minute each, 900 seconds in all", waits, total)
	}
}

func TestARunWaitingForTheMachineSaysSoUntilItsCheckRunsAgain(t *testing.T) {
	t.Parallel()

	const commit = "0123456789abcdef0123456789abcdef01234567"
	next := time.Now().Add(time.Minute)
	state := State{Phase: PhaseChecking, HarnessCommit: commit, MachineWaits: []MachineWait{{Commit: commit, Command: "make test", NextLookAt: &next}}}
	waiting := state.MachineWaitingOn()
	if waiting == nil || !strings.Contains(waiting.Describe(), "the machine could not start programs, so this check will run again: make test") {
		t.Fatalf("waiting = %#v, want it said in ordinary words", waiting)
	}
	state.HarnessCommit = strings.Repeat("a", 40)
	if state.MachineWaitingOn() != nil {
		t.Fatal("a wait for an earlier commit is still said to be going")
	}
}
