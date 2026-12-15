package runstate

import (
	"encoding/json"
	"testing"
)

// The digest of a waiting document is the same after the record is saved and
// read back, is not moved by what the harness changes about a write while it
// waits, and is moved by any change to the text the operator is shown.
func TestTheShownDigestFollowsTheTextShownAndNothingElse(t *testing.T) {
	t.Parallel()
	covers := []string{}
	write := PendingWrite{
		ID: "document-1.1", Turn: 1, Action: "create", Artifact: "v2-goals", Kind: "goals",
		Title: "What v2 is for", Directory: "docs/product", Body: "# Goals\n\nRun development nearly autonomously.",
		Reason: "drafted with the operator", Supports: []string{}, Covers: &covers,
	}
	digest := write.ShownDigest()

	encoded, err := json.Marshal(write)
	if err != nil {
		t.Fatal(err)
	}
	var read PendingWrite
	if err := json.Unmarshal(encoded, &read); err != nil {
		t.Fatal(err)
	}
	if got := read.WithRelations().ShownDigest(); got != digest {
		t.Fatalf("the digest read back = %s, want %s", got, digest)
	}

	waiting := write
	waiting.ID, waiting.Turn, waiting.Unanswered, waiting.WaitsBehind, waiting.WaitsForRoom = "document-7.2", 7, true, "run-1", true
	if waiting.ShownDigest() != digest {
		t.Fatal("the digest moved with the write's number or with what the harness changed while it waited")
	}

	for name, change := range map[string]func(*PendingWrite){
		"body":     func(w *PendingWrite) { w.Body += " Unreviewed." },
		"reason":   func(w *PendingWrite) { w.Reason = "another draft" },
		"document": func(w *PendingWrite) { w.Artifact = "v3-goals" },
		"action":   func(w *PendingWrite) { w.Action = "revise" },
		"section":  func(w *PendingWrite) { w.Section = "Goals" },
		"title":    func(w *PendingWrite) { w.Title = "What v3 is for" },
	} {
		changed := write
		change(&changed)
		if changed.ShownDigest() == digest {
			t.Fatalf("a change to the %s left the digest as it was", name)
		}
	}
}
