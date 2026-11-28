package runstate

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// A wait nobody can read costs the wait and never the run's record.
func TestAWaitThatCannotBeReadLeavesTheRunReadable(t *testing.T) {
	t.Parallel()

	state := testState(t, StatusRunning)
	at := time.Date(2026, 11, 25, 18, 0, 0, 0, time.UTC)
	entry := "mqe-" + strings.Repeat("a", 32)
	state.ConflictWait = &ConflictWait{EntryID: entry, Since: at, Until: at.Add(MaxConflictWait), Ahead: []ConflictWaitEntry{{
		EntryID: "mqe-" + strings.Repeat("b", 32), Order: 4, WorkItemID: "yoyodyne-1", Title: "Another change", Paths: []string{"a.go"},
	}}}
	if err := state.Validate(); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	var kept State
	if err := json.Unmarshal(encoded, &kept); err != nil || kept.ConflictWait.Says() != state.ConflictWait.Says() {
		t.Fatalf("read back %#v, %v", kept.ConflictWait, err)
	}
	for _, broken := range []string{`"until":7`, `"until":"2026-01-01T00:00:00Z"`} {
		var read State
		changed := strings.Replace(string(encoded), `"until":"2026-11-25T20:00:00Z"`, broken, 1)
		if err := json.Unmarshal([]byte(changed), &read); err != nil || read.ConflictWait.Unreadable == "" || read.Validate() != nil {
			t.Fatalf("%s: wait %#v, %v; want it unreadable and the run valid", broken, read.ConflictWait, err)
		}
		if wait, recorded := read.ConflictWaitFor(entry); !recorded || wait.Says() != "" {
			t.Fatalf("%s: ConflictWaitFor() = %#v, %t", broken, wait, recorded)
		}
		again, err := json.Marshal(read)
		if err != nil || json.Unmarshal(again, &read) != nil || read.ConflictWait.Unreadable == "" {
			t.Fatalf("%s: an unreadable wait saved again reads as %#v, %v", broken, read.ConflictWait, err)
		}
	}
}

// A hold is counted only while it holds, and a wait written over it keeps it.
func TestAHoldIsCountedOnlyWhileItHolds(t *testing.T) {
	t.Parallel()

	state := testState(t, StatusSucceeded)
	state.MergeQueue = &MergeQueueAdmissionRecord{EntryID: "mqe-" + strings.Repeat("c", 32)}
	entry := "mqe-" + strings.Repeat("a", 32)
	at := time.Date(2026, 11, 25, 18, 0, 0, 0, time.UTC)
	apply := func(update RunUpdate) {
		t.Helper()
		next, _, err := ApplyUpdate(state, update)
		if err != nil {
			t.Fatal(err)
		}
		state = next
	}
	apply(ConflictHoldRecorded{EntryID: entry, Since: at, Holding: true, At: at.Add(10 * time.Minute)})
	if wait := state.ConflictWait; wait.HoldingSince == nil || !wait.Until.Equal(at.Add(130*time.Minute)) {
		t.Fatalf("wait = %#v, want a spell begun ten minutes after the hand-back, ending two hours later", wait)
	}
	apply(ConflictHoldRecorded{EntryID: entry, Since: at, Holding: false, At: at.Add(40 * time.Minute)})
	if wait := state.ConflictWait; wait.HoldingSince != nil || wait.HoldUsed != 30*time.Minute || wait.HoldLeft(at.Add(5*time.Hour)) != 90*time.Minute {
		t.Fatalf("wait = %#v, want half an hour used and an hour and a half left however long it waits", wait)
	}
	apply(ConflictHoldRecorded{EntryID: entry, Since: at, Holding: true, At: at.Add(time.Hour)})
	// What the attempt waits for is written over the record, and the hold stays.
	apply(ConflictWaitRecorded{Wait: ConflictWait{EntryID: entry, Since: at, Until: at.Add(MaxConflictWait), Ahead: []ConflictWaitEntry{{
		EntryID: "mqe-" + strings.Repeat("b", 32), WorkItemID: "yoyodyne-1", Title: "Another change", Paths: []string{"a.go"},
	}}}, At: at.Add(time.Hour)})
	if wait := state.ConflictWait; wait.HoldingSince == nil || wait.HoldUsed != 30*time.Minute || !wait.Until.Equal(at.Add(150*time.Minute)) || len(wait.Ahead) != 1 {
		t.Fatalf("wait = %#v, want the hold kept beside what the attempt waits for", wait)
	}
	if wait := state.ConflictWait; wait.HoldLeft(at.Add(150*time.Minute)) != 0 {
		t.Fatalf("left = %s at the latest end, want none", wait.HoldLeft(at.Add(150*time.Minute)))
	}
	// A live run's record is not written.
	state.Status = StatusRunning
	if _, _, err := ApplyUpdate(state, ConflictHoldRecorded{EntryID: entry, Since: at, At: at.Add(2 * time.Hour)}); err == nil {
		t.Fatal("a hold was written on a live run")
	}
}
