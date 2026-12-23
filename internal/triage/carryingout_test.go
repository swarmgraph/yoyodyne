package triage

import (
	"testing"
	"time"
)

// A decision being carried out stays on the live docket, decided and marked as
// being carried out, after every stoppage nobody has decided; the same decision
// without the mark is settled and off it, and one whose carry-out was since
// refused is a question again rather than being carried out.
func TestADecisionBeingCarriedOutStaysListedAfterTheUndecided(t *testing.T) {
	t.Parallel()

	carrying := windowEntry(ClassStoppedRun, "run-carrying", "item-carrying", 5)
	carrying.Closed = &Closure{Decision: "rerun", ClosedAt: windowNow.Add(-30 * time.Minute)}
	carrying.CarryingOut = true
	undecided := windowEntry(ClassStoppedRun, "run-undecided", "item-undecided", 1)
	settled := carrying
	settled.Key, settled.RunID, settled.CarryingOut = Key(ClassStoppedRun, "run-settled"), "run-settled", false

	live := Live([]Entry{carrying, undecided, settled}, nil, windowNow)
	if live.Settled != 1 || len(live.Stoppages) != 2 {
		t.Fatalf("live = %+v, want the decision being carried out and the undecided stoppage listed, and the other settled", live)
	}
	window := Walk(live.Stoppages, WindowPosition{})
	if len(window.Next) != 1 || window.Next[0].Entry.RunID != "run-undecided" {
		t.Fatalf("next = %v, want the undecided stoppage first", stoppageKeys(window.Next))
	}
	if len(window.Decided) != 1 || !window.Decided[0].CarryingOut || !window.Decided[0].Decided || window.Decided[0].Entry.RunID != "run-carrying" {
		t.Fatalf("decided = %+v, want the decision shown as being carried out", window.Decided)
	}

	refused := carrying
	refused.CarryOut = &CarryOut{Decision: "rerun", Gate: "worktree", RefusedAt: windowNow.Add(-time.Minute)}
	if refused.BeingCarriedOut(windowNow) || !refused.Undecided(windowNow) {
		t.Fatal("a decision whose carry-out was refused since still read as being carried out")
	}
}
