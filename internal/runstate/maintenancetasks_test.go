package runstate

import (
	"testing"
	"time"
)

// Two failures that differ only in a number or an identifier are the same kind
// of error; different words are not.
func TestAMaintenanceFailureKindIgnoresNumbersAndIdentifiers(t *testing.T) {
	t.Parallel()
	first := MaintenanceFailureKind("developer attempt att-01b2a2170f70 may still be running: pid 61855")
	second := MaintenanceFailureKind("developer attempt att-9f3c0d11aa02 may still be running:  pid 70210")
	if first != second {
		t.Fatalf("the same refusal reads as two kinds: %q and %q", first, second)
	}
	if other := MaintenanceFailureKind("bd show failed with status timed_out"); other == first {
		t.Fatalf("a different refusal reads as the same kind %q", other)
	}
}

// The count goes up one a pass while the kind holds, a different kind starts it
// again and ends the hand-off, a success removes the clean-up, and the record
// reads back as it was written.
func TestTheMaintenanceTaskCountKeepsOnlyFailuresInARowTheSameWay(t *testing.T) {
	t.Parallel()
	store, err := NewMaintenanceTaskStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC)
	var tasks MaintenanceTasks
	for pass := 1; pass <= MaintenanceTaskPassesBeforeHandOff; pass++ {
		due := tasks.Failed("run-a", "yoyodyne-1", ReconcileEscalation, "bd show failed with status timed_out", MaintenanceTaskSeen{}, at)
		if due != (pass == MaintenanceTaskPassesBeforeHandOff) {
			t.Fatalf("pass %d reports a hand-off due = %t", pass, due)
		}
	}
	tasks.HandOff("run-a", ReconcileEscalation, "report-1", at)
	if tasks.Failed("run-a", "yoyodyne-1", ReconcileEscalation, "bd show failed with status timed_out", MaintenanceTaskSeen{}, at) {
		t.Fatal("a clean-up already handed on is due a second hand-off")
	}
	if err := store.Write(tasks); err != nil {
		t.Fatal(err)
	}
	read, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	task, found := read.Find("run-a", ReconcileEscalation)
	if !found || !task.HandedOn() || task.Passes != 4 || task.ReportID != "report-1" || len(read.HandedOn()) != 1 {
		t.Fatalf("read back %+v, want the handed-on clean-up with its four passes", read)
	}
	read.Failed("run-a", "yoyodyne-1", ReconcileEscalation, "the worktree is not registered", MaintenanceTaskSeen{}, at)
	if task, _ := read.Find("run-a", ReconcileEscalation); task.Passes != 1 || task.HandedOn() {
		t.Fatalf("another kind of error left %+v, want the count started again and the hand-off ended", task)
	}
	if _, removed := read.Succeeded("run-a", ReconcileEscalation); !removed || len(read.Tasks) != 0 {
		t.Fatalf("a success left %+v", read.Tasks)
	}
}

// A clean-up that was handed on is due once a day, or at once when its run or
// item changes or the build does, and an unread reading is never a change.
func TestAHandedOnCleanUpIsDueDailyOrWhenWhatItDependsOnChanges(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC)
	open := false
	seen := MaintenanceTaskSeen{RunStatus: StatusFailed, RunPhase: PhaseComplete, ItemClosed: &open, Build: "abc"}
	task := MaintenanceTask{LatestAt: at, Seen: seen, HandedOnAt: &at}
	closed := true
	for name, check := range map[string]struct {
		now  time.Time
		seen MaintenanceTaskSeen
		due  bool
	}{
		"within the day":     {at.Add(time.Hour), seen, false},
		"nothing read":       {at.Add(time.Hour), MaintenanceTaskSeen{}, false},
		"a day later":        {at.Add(MaintenanceTaskRetryEvery), seen, true},
		"run changed":        {at.Add(time.Hour), MaintenanceTaskSeen{RunStatus: StatusCancelled}, true},
		"item closed":        {at.Add(time.Hour), MaintenanceTaskSeen{ItemClosed: &closed}, true},
		"new build taken up": {at.Add(time.Hour), MaintenanceTaskSeen{Build: "def"}, true},
	} {
		if due := task.Due(check.now, check.seen); due != check.due {
			t.Errorf("%s: due = %t, want %t", name, due, check.due)
		}
	}
	if !(MaintenanceTask{}).Due(at, seen) {
		t.Error("a clean-up not handed on is not due on every pass")
	}
}
