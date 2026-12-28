package runstate

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

func testSandboxReading() SandboxReading {
	return SandboxReading{
		Provider: domain.BackendClaudeCode, Version: "2.1.358 (Claude Code)", Build: "aaaaaaaaaaaa",
		TakenAt: time.Date(2026, 9, 29, 17, 0, 0, 0, time.UTC),
		Checks: []backend.SandboxCheck{
			{Name: "a developer session starts", Passed: true, Line: "it answered"},
			{Name: "a developer cannot write the install cache", Line: "the write was let through"},
		},
	}
}

// What a pass recorded of the checks is read back whole: the version, the time
// and each check's outcome and line.
func TestASandboxReadingIsReadBackFromThePassThatTookIt(t *testing.T) {
	t.Parallel()
	store, err := NewSweepStore(t.TempDir(), "calc")
	if err != nil {
		t.Fatal(err)
	}
	reading := testSandboxReading()
	if _, err := store.Claim(context.Background(), "maintenance", time.Minute, reading.TakenAt); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(Sweep{Task: "maintenance", StartedAt: reading.TakenAt, EndedAt: reading.TakenAt, Problem: "a check failed",
		Steps: []SweepStep{{Name: "sandbox", Outcome: StepRan, SandboxReading: &reading}}}); err != nil {
		t.Fatal(err)
	}
	recorded, unreadable, err := store.List()
	if err != nil || len(unreadable) != 0 || len(recorded) != 1 || recorded[0].Steps[0].SandboxReading == nil {
		t.Fatalf("List() = %+v, %+v, %v", recorded, unreadable, err)
	}
	got := *recorded[0].Steps[0].SandboxReading
	if got.Version != reading.Version || !got.TakenAt.Equal(reading.TakenAt) || len(got.Checks) != 2 || got.Checks[1] != reading.Checks[1] {
		t.Fatalf("read back %+v, want %+v", got, reading)
	}
	if said := got.Says(); !strings.Contains(said, "claude-code 2.1.358") || !strings.Contains(said, "1 of 2 passed") {
		t.Fatalf("Says() = %q", said)
	}
}

func TestASandboxReadingSaysWhatWasCheckedWhenAndOnWhat(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*SandboxReading){
		"no provider":          func(r *SandboxReading) { r.Provider = "" },
		"no version":           func(r *SandboxReading) { r.Version = " " },
		"no time":              func(r *SandboxReading) { r.TakenAt = time.Time{} },
		"no checks":            func(r *SandboxReading) { r.Checks = nil },
		"a check with no line": func(r *SandboxReading) { r.Checks[0].Line = "" },
	} {
		reading := testSandboxReading()
		change(&reading)
		if err := (SweepStep{Name: "sandbox", Outcome: StepRan, SandboxReading: &reading}).Validate(); err == nil {
			t.Errorf("a reading with %s was accepted", name)
		}
	}
}

// A session of the checks belongs to no run: its line names the round alone,
// under its own kind, and a total of the log counts it.
func TestASandboxCheckIsSpentUnderItsOwnKind(t *testing.T) {
	t.Parallel()
	line := testSpend(SpendPhaseSandboxCheck, 0.001)
	line.RunID, line.WorkItemID = "", ""
	line.SandboxCheckID = "run-0123456789abcdef0123456789abcdef"
	if err := line.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	if line.StreamKind() != StreamSandboxCheck || StreamSandboxCheck.Followable() {
		t.Fatalf("kind = %q", line.StreamKind())
	}
	if !(SpendQuery{}).Covers(line) || !(SpendQuery{Match: line.SandboxCheckID}).Covers(line) || (SpendQuery{Kinds: []StreamKind{StreamRun}}).Covers(line) {
		t.Fatal("the line is not counted by the total and its own name alone")
	}
	line.Phase = SpendPhaseReview
	if line.Validate() == nil {
		t.Fatal("a sandbox check spent as a review was accepted")
	}
}
