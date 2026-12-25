package runstate

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Each keeping becomes the latest; writes and failures are kept as the latest
// of each; writes older than a day are dropped from the count; a decline is
// kept across every keeping; and the file sits in the supervision folder.
func TestLaunchAgentRecordKeepsWritesFailuresAndADecline(t *testing.T) {
	root := t.TempDir()
	store, err := NewLaunchAgentStore(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	empty, err := store.Read()
	if err != nil || empty.Latest != nil || len(empty.Writes) != 0 {
		t.Fatalf("Read() before any keeping = %+v, %v", empty, err)
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	supervision, err := NewSupervisionStore(resolved, "example")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(supervision.Root(), "launch-agent.json"); store.Path() != want {
		t.Fatalf("Path() = %s, want %s in the supervision folder", store.Path(), want)
	}

	at := time.Date(2026, 12, 25, 9, 14, 0, 0, time.UTC)
	// A decline written by setup, which every keeping keeps.
	record := LaunchAgentRecord{Decline: &LaunchAgentDecline{At: at.Add(-time.Hour), By: "yoyo setup"}}
	if err := store.write(record); err != nil {
		t.Fatal(err)
	}
	for _, keeping := range []LaunchAgentKeeping{
		{At: at.Add(-25 * time.Hour), Outcome: LaunchAgentWrote, Reason: "missing", Says: "an old write"},
		{At: at, Outcome: LaunchAgentWrote, Reason: "missing-program", Says: "wrote it", Previous: "the program /gone/yoyo"},
		{At: at.Add(time.Minute), Outcome: LaunchAgentFailed, Reason: "write-failed", Says: "could not write it"},
		{At: at.Add(2 * time.Minute), Outcome: "skipped", Reason: "write-limit", Says: "held back"},
	} {
		if _, err := store.Record(keeping); err != nil {
			t.Fatal(err)
		}
	}
	read, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if read.Latest == nil || read.Latest.Reason != "write-limit" {
		t.Fatalf("Latest = %+v, want the skip", read.Latest)
	}
	if read.LatestWrite == nil || read.LatestWrite.Reason != "missing-program" || read.LatestWrite.Previous != "the program /gone/yoyo" {
		t.Fatalf("LatestWrite = %+v", read.LatestWrite)
	}
	if read.LatestFailure == nil || read.LatestFailure.Reason != "write-failed" {
		t.Fatalf("LatestFailure = %+v", read.LatestFailure)
	}
	if len(read.Writes) != 1 || !read.Writes[0].Equal(at) {
		t.Fatalf("Writes = %v, want only the write within the day", read.Writes)
	}
	if count, first := read.WritesSince(at.Add(time.Hour)); count != 1 || !first.Equal(at) {
		t.Fatalf("WritesSince() = %d, %s", count, first)
	}
	if count, _ := read.WritesSince(at.Add(LaunchAgentWindow)); count != 0 {
		t.Fatalf("a write a full day old still counts: %d", count)
	}
	if read.Decline == nil || read.Decline.By != "yoyo setup" {
		t.Fatalf("Decline = %+v, want it kept across keepings", read.Decline)
	}
}

// A record that cannot be read is not written over, so a decline in it is
// never lost.
func TestLaunchAgentRecordThatCannotBeReadIsNotReplaced(t *testing.T) {
	store, err := NewLaunchAgentStore(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(store.Path()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.Path(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Record(LaunchAgentKeeping{At: time.Now(), Outcome: LaunchAgentWrote}); err == nil {
		t.Fatal("Record() over an unreadable record succeeded")
	}
	if content, _ := os.ReadFile(store.Path()); string(content) != "{not json" {
		t.Fatalf("the unreadable record was replaced with %q", content)
	}
}

// A decline `yoyo setup` records is read back, kept across a keeping, and
// cleared by `yoyo setup --launch-agent`, which says whether there was one; the
// keepings already in the record survive both.
func TestLaunchAgentDeclineRoundTrip(t *testing.T) {
	store, err := NewLaunchAgentStore(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 25, 9, 14, 0, 0, time.UTC)
	if cleared, err := store.ClearDecline(); err != nil || cleared {
		t.Fatalf("ClearDecline() with no record = %t, %v; want nothing cleared", cleared, err)
	}
	if _, err := store.Record(LaunchAgentKeeping{At: at, Outcome: LaunchAgentWrote, Reason: "missing"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Decline(at.Add(time.Hour), "yoyo setup"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Record(LaunchAgentKeeping{At: at.Add(2 * time.Hour), Outcome: "skipped", Reason: "declined"}); err != nil {
		t.Fatal(err)
	}
	read, err := store.Read()
	if err != nil || read.Decline == nil || !read.Decline.At.Equal(at.Add(time.Hour)) || read.Decline.By != "yoyo setup" {
		t.Fatalf("Read() after the decline = %+v, %v", read.Decline, err)
	}
	if read.LatestWrite == nil || len(read.Writes) != 1 {
		t.Fatalf("the decline dropped the keepings: %+v", read)
	}
	if cleared, err := store.ClearDecline(); err != nil || !cleared {
		t.Fatalf("ClearDecline() = %t, %v; want the decline cleared", cleared, err)
	}
	read, err = store.Read()
	if err != nil || read.Decline != nil || read.LatestWrite == nil {
		t.Fatalf("Read() after clearing = %+v, %v; want no decline and the write kept", read, err)
	}
}
