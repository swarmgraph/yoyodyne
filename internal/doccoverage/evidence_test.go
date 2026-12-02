package doccoverage

import (
	"context"
	"strings"
	"testing"
	"time"
)

func byID(standings []Standing) map[string]Standing {
	found := make(map[string]Standing, len(standings))
	for _, standing := range standings {
		found[standing.Document.ID] = standing
	}
	return found
}

func TestAQuickCheckPutsADocumentOnTheListUntilALaterCheckOrRevision(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	header := repo.commit(day, map[string]string{"internal/queue/order.go": "one\n"})
	landed := repo.commit(day.Add(time.Hour), map[string]string{"internal/queue/order.go": "two\n"})
	head := repo.commit(day.Add(2*time.Hour), map[string]string{"README.md": "unrelated\n"})
	checkedAt := day.Add(90 * time.Minute)

	documents := []Document{
		{ID: "untrue", Covers: []string{"internal/queue"}, CheckedAt: header},
		{ID: "unsure", Covers: []string{"internal/queue"}, CheckedAt: header},
		{ID: "true", Covers: []string{"internal/queue"}, CheckedAt: header},
		{ID: "revised", Covers: []string{"internal/queue"}, CheckedAt: header, Revised: checkedAt.Add(time.Minute)},
		{ID: "off-branch", Covers: []string{"internal/queue"}, CheckedAt: header},
	}
	checks := map[string]CheckResult{
		"untrue":     {Commit: landed, At: checkedAt, Answer: AnswerUntrue, Reason: "the order is now by age"},
		"unsure":     {Commit: landed, At: checkedAt, Answer: AnswerCannotTell, Reason: "the patch is ambiguous"},
		"true":       {Commit: landed, At: checkedAt, Answer: AnswerStillTrue, Reason: "only a comment changed"},
		"revised":    {Commit: landed, At: checkedAt, Answer: AnswerUntrue, Reason: "stale"},
		"off-branch": {Commit: strings.Repeat("d", 40), At: checkedAt, Answer: AnswerUntrue, Reason: "nowhere"},
	}
	standings, err := Stand(context.Background(), repo.reader(), documents, head, checks)
	if err != nil {
		t.Fatalf("Stand() error = %v", err)
	}
	got := byID(standings)
	if s := got["untrue"]; s.State != StateNeedsUpdate || !strings.Contains(s.Finding, "found it untrue: the order is now by age") || !s.DueSince.Equal(checkedAt) || s.CheckedAt != landed {
		t.Fatalf("untrue = %#v", s)
	}
	if s := got["unsure"]; s.State != StateNeedsReview || !strings.Contains(s.Finding, "could not tell") {
		t.Fatalf("unsure = %#v", s)
	}
	// Still true at the landing moves the last check past the header, so the
	// change it was checked against no longer counts as behind.
	if s := got["true"]; s.State != StateCurrent || s.Behind() || s.CheckedAt != landed {
		t.Fatalf("true = %#v", s)
	}
	// A check older than the document's revision, or of a landing not on the
	// branch, says nothing; the header's own check stands, which the landing
	// left behind.
	for _, id := range []string{"revised", "off-branch"} {
		if s := got[id]; s.State != StateNeedsReview || len(s.Changes) != 1 || s.CheckedAt != header {
			t.Fatalf("%s = %#v", id, s)
		}
	}
	// The document behind since the landing at 13:00 has waited longer than
	// the one the check found untrue at 13:30.
	oldest, found := Oldest(standings)
	if !found || oldest.Document.ID != "revised" {
		t.Fatalf("oldest = %#v, %v", oldest, found)
	}
}

const reviewSummary = `# the review

## Verdict for each document

| Group | Document | Verdict |
|---|---|---|
| Core | queue-order | partly stale |
| | lease-rules | mostly a plan (its packages do not exist) |
| | fresh-design | current |
| | README (the index) | current |

## The mismatches that matter most

| a | b | c |
| x | stray-row | partly stale |
`

func TestTheDesignReviewSeedsTheFirstList(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	head := repo.commit(day, map[string]string{ReviewSummaryPath: reviewSummary, "internal/queue/order.go": "one\n"})
	before := reviewReadBy.Add(-48 * time.Hour)
	documents := []Document{
		{ID: "queue-order", Kind: kindDesign, Path: "docs/designs/queue-order.md", Revised: before},
		{ID: "lease-rules", Kind: kindDesign, Path: "docs/designs/lease-rules.md", Revised: before},
		{ID: "fresh-design", Kind: kindDesign, Path: "docs/designs/fresh-design.md", Revised: before},
		{ID: "unread", Kind: kindDesign, Path: "docs/designs/unread.md", Revised: before},
		{ID: "since", Kind: kindDesign, Path: "docs/designs/since.md", Revised: reviewReadBy.Add(time.Hour)},
		{ID: "stray-row", Kind: kindDesign, Path: "docs/designs/stray-row.md", Revised: before},
		{ID: "a-decision", Kind: "decision", Path: "docs/decisions/a-decision.md", Revised: before},
	}
	standings, err := Stand(context.Background(), repo.reader(), documents, head, nil)
	if err != nil {
		t.Fatalf("Stand() error = %v", err)
	}
	got := byID(standings)
	for _, id := range []string{"queue-order", "lease-rules"} {
		if s := got[id]; s.State != StateNeedsUpdate || !strings.Contains(s.Finding, "yoyodyne-ifd.437.84") {
			t.Fatalf("%s = %#v", id, s)
		}
	}
	if !strings.Contains(got["lease-rules"].Finding, "mostly a plan") {
		t.Fatalf("lease-rules finding = %q", got["lease-rules"].Finding)
	}
	// A design the review found current is current; one it did not read is
	// needs review, because nothing records a check of it.
	if s := got["fresh-design"]; s.State != StateCurrent || !strings.Contains(s.Finding, "found it current") || !s.DueSince.IsZero() {
		t.Fatalf("fresh-design = %#v", got["fresh-design"])
	}
	for _, id := range []string{"unread", "stray-row"} {
		if s := got[id]; s.State != StateNeedsReview || !strings.Contains(s.Finding, "has no findings") {
			t.Fatalf("%s = %#v", id, s)
		}
	}
	// A design revised since the review, and anything that is not a design,
	// describing no code, is not on the list.
	for _, id := range []string{"since", "a-decision"} {
		if _, listed := got[id]; listed {
			t.Fatalf("%s is listed: %#v", id, got[id])
		}
	}

	// A repository with no review summary seeds nothing.
	bare := newRepository(t)
	bareHead := bare.commit(day, map[string]string{"x.go": "x\n"})
	none, err := Stand(context.Background(), bare.reader(), documents, bareHead, nil)
	if err != nil || len(none) != 0 {
		t.Fatalf("with no summary: %#v, %v", none, err)
	}
}
