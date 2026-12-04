package runstate

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// A run that stops to wait on the reading guard hold gives its developer slot
// back and says what it waits on, and a take-up refused before the run got
// under way puts the wait back, giving the slot back again.
func TestAWaitOnTheReadingGuardHoldGivesTheSlotBack(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 3, 21, 0, 0, 0, time.UTC)
	running := State{RunID: "run-a", Status: StatusRunning, WorktreePath: "/worktrees/a", Branch: "yoyodyne/a", BaseCommit: "abc123"}
	if !running.HoldsDeveloperSlot() {
		t.Fatal("the running run holds no slot, so the test proves nothing")
	}
	waiting, changed, err := ApplyUpdate(running, ReadingGuardWaitStarted{Provider: domain.BackendClaudeCode, SessionID: "session-1", At: at})
	if err != nil || !changed {
		t.Fatalf("ApplyUpdate() changed = %t, error = %v; want the wait recorded", changed, err)
	}
	if waiting.HoldsDeveloperSlot() || !waiting.AwaitsContinuation() || !waiting.ReadingGuardWait.Waiting() || waiting.ProviderSessionID != "session-1" {
		t.Fatalf("after the wait: %+v holds a slot %t; want it waiting with its slot given back", waiting.ReadingGuardWait, waiting.HoldsDeveloperSlot())
	}
	if err := waiting.ReadingGuardWait.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	if says := DeadRunRemedy(waiting, time.Hour); !strings.Contains(says, "review waits on the hold on reviews on claude-code") {
		t.Fatalf("DeadRunRemedy() = %q, want it to name the hold", says)
	}
	if _, changed, err := ApplyUpdate(waiting, ReadingGuardWaitStarted{Provider: domain.BackendClaudeCode, At: at.Add(time.Minute)}); err != nil || changed {
		t.Fatalf("recording the wait twice: changed = %t, error = %v; want nothing changed", changed, err)
	}

	given, changed, err := ApplyUpdate(running, SlotGivenBack{ReadingGuardWait: waiting.ReadingGuardWait, At: at.Add(time.Hour)})
	if err != nil || !changed || given.HoldsDeveloperSlot() || !given.ReadingGuardWait.Waiting() {
		t.Fatalf("giving the slot back: changed = %t, error = %v, wait %+v; want it waiting again", changed, err, given.ReadingGuardWait)
	}

	ended := waiting
	ended.Status = StatusFailed
	if err := ended.Validate(); err == nil || !strings.Contains(err.Error(), "reading_guard_wait requires a run that is still in flight") {
		t.Fatalf("Validate() of an ended run still waiting = %v, want it refused", err)
	}
	if _, _, err := ApplyUpdate(running, ReadingGuardWaitStarted{At: at}); err == nil {
		t.Fatal("a wait naming no provider was accepted")
	}
}
