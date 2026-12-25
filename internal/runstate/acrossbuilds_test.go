package runstate

// The amendment log and the item's triage record are shared by every build of
// the harness running at once, so a field a newer build added is neither a
// reason to refuse them nor something an older build's save may drop
// (docs/decisions/records-shared-across-builds.md).

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
)

// addFields rewrites one JSON object with extra fields set on it and, through
// at, on objects inside it, as a newer build would have written it.
func addFields(t *testing.T, encoded []byte, at func(map[string]any)) []byte {
	t.Helper()
	var record map[string]any
	if err := json.Unmarshal(encoded, &record); err != nil {
		t.Fatalf("decode the record: %v", err)
	}
	at(record)
	rewritten, err := json.Marshal(record)
	if err != nil {
		t.Fatalf("encode the record: %v", err)
	}
	return rewritten
}

func TestTheTriageRecordKeepsAFieldANewerBuildAddedThroughAnOlderBuildsSave(t *testing.T) {
	t.Parallel()
	store := newTriageStore(t)
	ctx := context.Background()
	const item = "yoyodyne-ifd.346"
	if _, err := store.RecordCarryOutRefusal(ctx, item, carryOutRefused(decidedRunID, TriageGatePreservedWork), time.Now()); err != nil {
		t.Fatalf("RecordCarryOutRefusal() error = %v", err)
	}
	path := store.path(item)
	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	newer := addFields(t, written, func(record map[string]any) {
		record["newer_summary"] = "a newer build's summary"
		carryOut := record["carry_outs"].([]any)[0].(map[string]any)
		carryOut["newer_detail"] = map[string]any{"kept": true}
	})
	if err := os.WriteFile(path, newer, 0o600); err != nil {
		t.Fatal(err)
	}

	// A read that only decides takes the record as this build knows it.
	read, err := store.Counters(item)
	if err != nil {
		t.Fatalf("Counters() refused a record carrying a newer build's fields: %v", err)
	}
	if len(read.CarryOuts) != 1 || read.CarryOuts[0].RunID != decidedRunID {
		t.Fatalf("Counters() = %+v, want the one finding as written", read)
	}

	// A save that adds a second finding, so the list changes its length, still
	// writes each field back where it was.
	if _, err := store.RecordCarryOutRefusal(ctx, item, carryOutRefused(otherStoppageRunID, TriageGatePreservedWork), time.Now()); err != nil {
		t.Fatalf("RecordCarryOutRefusal() over a newer build's record error = %v", err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]any
	if err := json.Unmarshal(saved, &record); err != nil {
		t.Fatalf("the saved record does not decode: %v", err)
	}
	if record["newer_summary"] != "a newer build's summary" {
		t.Fatalf("the save dropped the top-level field a newer build wrote:\n%s", saved)
	}
	carryOuts := record["carry_outs"].([]any)
	if len(carryOuts) != 2 {
		t.Fatalf("saved carry_outs = %v, want both findings", carryOuts)
	}
	for _, each := range carryOuts {
		finding := each.(map[string]any)
		_, kept := finding["newer_detail"]
		if want := finding["run_id"] == decidedRunID; kept != want {
			t.Fatalf("finding about %v carries newer_detail = %t, want %t:\n%s", finding["run_id"], kept, want, saved)
		}
	}
}

func TestTheTriageRecordIsRefusedAtAVersionThisBuildDoesNotKnow(t *testing.T) {
	t.Parallel()
	store := newTriageStore(t)
	const item = "yoyodyne-ifd.346"
	if _, err := store.RecordCarryOutRefusal(context.Background(), item, carryOutRefused(decidedRunID, TriageGatePreservedWork), time.Now()); err != nil {
		t.Fatalf("RecordCarryOutRefusal() error = %v", err)
	}
	path := store.path(item)
	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	newer := addFields(t, written, func(record map[string]any) {
		record["record_version"] = 2
		record["record_build"] = "abc123"
	})
	if err := os.WriteFile(path, newer, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Counters(item); err == nil || !strings.Contains(err.Error(), "record version 2") || !strings.Contains(err.Error(), "abc123") {
		t.Fatalf("Counters() error = %v, want a refusal naming the version and the build that wrote it", err)
	}
}

func TestTheAmendmentLogKeepsAFieldANewerBuildAddedThroughAnOlderBuildsSave(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store := newTestAmendmentStore(t, root)
	proposal := testProposal("amendment-0123456789abcdef0123456789abcdef")
	if err := store.Append(proposal); err != nil {
		t.Fatalf("Append() error = %v", err)
	}
	written, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	newerLine := addFields(t, bytes.TrimSpace(written), func(record map[string]any) {
		record["newer_envelope"] = "a newer build's field"
		record["proposal"].(map[string]any)["newer_detail"] = []any{"kept"}
	})
	newerLine = append(newerLine, '\n')
	if err := os.WriteFile(store.Path(), newerLine, 0o600); err != nil {
		t.Fatal(err)
	}

	// A read that only decides takes the proposal as this build knows it.
	records, err := store.List()
	if err != nil {
		t.Fatalf("List() refused a log carrying a newer build's fields: %v", err)
	}
	pending := amendment.Pending(records)
	if len(pending) != 1 || pending[0].ID != proposal.ID {
		t.Fatalf("Pending() = %#v, want the proposal as written", pending)
	}

	// A save appends a decision and leaves the newer build's line as it was.
	decision, err := proposal.Decide(amendment.VerdictApproved, amendment.DeciderOperator, "the ordering was never settled", time.Now())
	if err != nil {
		t.Fatalf("Decide() error = %v", err)
	}
	if err := store.Decide(decision); err != nil {
		t.Fatalf("Decide() over a newer build's log error = %v", err)
	}
	saved, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(saved, newerLine) {
		t.Fatalf("the save changed the line a newer build wrote:\n%s", saved)
	}
	lines := strings.Split(strings.TrimSuffix(string(saved), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("the log holds %d lines, want the proposal and the decision on one line each:\n%s", len(lines), saved)
	}
	records, err = store.List()
	if err != nil {
		t.Fatalf("List() after the decision error = %v", err)
	}
	if settled, decided := amendment.DecisionOn(records, proposal.ID); !decided || settled.Verdict != amendment.VerdictApproved {
		t.Fatalf("DecisionOn() = %+v, %t, want the approval just recorded", settled, decided)
	}
}
