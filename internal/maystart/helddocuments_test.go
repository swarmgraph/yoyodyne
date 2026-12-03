package maystart

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The wake and the question are kept on the document's entry, so a later read
// of the record, as after a restart, finds them; a refusal of the same write
// again keeps them, and a new write of the document starts afresh. The question
// kept first is the one every later ask answers.
func TestTheWakeAndTheQuestionAreKeptOnceOnTheDocument(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	on(t, root)
	document := Document{ID: "a-design", Title: "A design", WriteID: "document-1.1", ConfirmedAt: at, Owner: domain.RoleArchitect}
	key := DocumentKey{DocumentID: "a-design", WriteID: "document-1.1"}
	record := noted(t, root, DocumentRun(PublishDocument).Of(document), at)
	if len(record.Documents) != 1 || record.Documents[0].Owner != domain.RoleArchitect || record.Documents[0].Woken != nil {
		t.Fatalf("Documents = %+v, want the document with its writer and no wake", record.Documents)
	}

	if err := DocumentsWoken(root, product, "pass-1", []DocumentKey{key}, at); err != nil {
		t.Fatal(err)
	}
	if err := DocumentsWoken(root, product, "pass-2", []DocumentKey{key}, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := DocumentPassEnded(root, product, "pass-1", at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	first, err := DocumentAsked(root, product, key, "report-1", at.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	again, err := DocumentAsked(root, product, key, "report-2", at.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if first != "report-1" || again != "report-1" {
		t.Fatalf("the questions kept are %q and %q, want the first both times", first, again)
	}

	// Refused again, past the time that moves its entry, the same write keeps both.
	record = noted(t, root, DocumentRun(PublishDocument).Of(document), at.Add(time.Hour))
	entry := record.Documents[0]
	if entry.Woken == nil || entry.Woken.Pass != "pass-1" || entry.Woken.Ended == nil || entry.Asked == nil || entry.Asked.Report != "report-1" {
		t.Fatalf("after a second refusal the entry is %+v, want the first wake, its end and the first question", entry)
	}

	// A new write of the document is told about afresh.
	document.WriteID, document.ConfirmedAt = "document-2.1", at.Add(time.Hour)
	record = noted(t, root, DocumentRun(PublishDocument).Of(document), at.Add(2*time.Hour))
	if entry = record.Documents[0]; entry.WriteID != "document-2.1" || entry.Woken != nil || entry.Asked != nil {
		t.Fatalf("a new write keeps %+v, want no wake and no question", entry)
	}
	if kept, err := DocumentAsked(root, product, key, "report-3", at); err != nil || kept != "" {
		t.Fatalf("asking about a write no longer refused kept %q (%v), want nothing", kept, err)
	}
}
