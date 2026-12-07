package doccoverage

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/invariant"
)

// The map reads a short header's changed line: when it was made, and the work
// item the first word of its reason names. It carries built and parent through.
func TestTheMapReadsAShortHeadersChangedLine(t *testing.T) {
	t.Parallel()

	changed := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	set := artifact.Set{Artifacts: []artifact.Artifact{{
		ID: "queue", Title: "The queue", Kind: artifact.KindDesign, Status: artifact.StatusActive, Path: "docs/designs/queue.md",
		Built: artifact.BuiltPartly, Parent: "merge-queue",
		Base: &artifact.Summary{Revision: 7, Changed: artifact.Revision{Action: artifact.ActionAmended, By: "architect", At: changed, Reason: "yoyodyne-qrsk: shortened"}},
	}}}
	documents := Documents(set, invariant.Set{})
	if len(documents) != 1 {
		t.Fatalf("documents = %#v", documents)
	}
	queue := documents[0]
	if !queue.Revised.Equal(changed) || strings.Join(queue.Answers, ",") != "yoyodyne-qrsk" || queue.Built != "partly built" || queue.Parent != "merge-queue" {
		t.Fatalf("queue = %#v", queue)
	}
	if queue.BuiltLabel() != "partly built" || queue.BuiltMissing() {
		t.Fatalf("label %q, missing %v", queue.BuiltLabel(), queue.BuiltMissing())
	}
}

// A document whose kind says whether it is built and whose header does not is
// listed as built not stated and due as needs review, whether or not it covers
// code; one of a kind that carries no built value is not.
func TestADocumentMissingBuiltIsDueAsNeedsReview(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	head := repo.commit(day, map[string]string{"internal/queue/order.go": "one\n"})
	revised := day.Add(-time.Hour)
	documents := []Document{
		{ID: "unstated", Kind: "design", Revised: revised},
		{ID: "stated", Kind: "design", Built: "built"},
		{ID: "covering", Kind: "part", Covers: []string{"internal/queue"}, CheckedAt: head},
		{ID: "goals", Kind: "goals"},
	}
	standings, err := Stand(context.Background(), repo.reader(), documents, head, nil)
	if err != nil {
		t.Fatalf("Stand() error = %v", err)
	}
	got := map[string]Standing{}
	for _, standing := range standings {
		got[standing.Document.ID] = standing
	}
	if len(standings) != 2 {
		t.Fatalf("standings = %#v; only the two missing built are listed", standings)
	}
	unstated := got["unstated"]
	if unstated.State != StateNeedsReview || !strings.HasPrefix(unstated.Finding, BuiltNotStated) || !unstated.DueSince.Equal(revised) {
		t.Fatalf("unstated = %#v", unstated)
	}
	// A part current against its code is still due for its missing value.
	if covering := got["covering"]; covering.State != StateNeedsReview || !strings.Contains(covering.Finding, BuiltNotStated) || covering.Document.BuiltLabel() != BuiltNotStated {
		t.Fatalf("covering = %#v", covering)
	}
}
