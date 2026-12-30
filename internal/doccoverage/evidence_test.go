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
		{ID: "queue-order", Kind: kindDesign, Built: "built", Path: "docs/designs/queue-order.md", Revised: before},
		{ID: "lease-rules", Kind: kindDesign, Built: "built", Path: "docs/designs/lease-rules.md", Revised: before},
		{ID: "fresh-design", Kind: kindDesign, Built: "built", Path: "docs/designs/fresh-design.md", Revised: before},
		{ID: "unread", Kind: kindDesign, Built: "built", Path: "docs/designs/unread.md", Revised: before},
		{ID: "since", Kind: kindDesign, Built: "built", Path: "docs/designs/since.md", Revised: reviewReadBy.Add(time.Hour)},
		{ID: "stray-row", Kind: kindDesign, Built: "built", Path: "docs/designs/stray-row.md", Revised: before},
		{ID: "a-decision", Kind: "decision", Built: "built", Path: "docs/decisions/a-decision.md", Revised: before},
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
	// The review's reading of a design that covers code was a check of it, and
	// one it did not read was never checked.
	covering := []Document{documents[0], documents[3]}
	for i := range covering {
		covering[i].Covers = []string{"internal/queue"}
	}
	reviewed, err := Stand(context.Background(), repo.reader(), covering, head, nil)
	if err != nil || len(reviewed) != 2 || reviewed[0].NeverChecked || !reviewed[1].NeverChecked {
		t.Fatalf("designs covering code = %#v, %v", reviewed, err)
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

// A writing turn of the upkeep conversation records its check when the turn
// ends, after the revision it wrote was recorded, and the revision moves the
// header's checked_at to the commit the turn read. Once that revision lands,
// the document must not still be listed as one whose revision waits to land.
func TestALandedRevisionNoLongerWaitsToLand(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	files := map[string]string{"internal/queue/order.go": "one\n", "internal/lease/lease.go": "one\n"}
	for _, id := range []string{"quiet", "moved-on", "between", "header-later", "revised-later", "waiting"} {
		files["docs/"+id+".md"] = "first\n"
	}
	read := repo.commit(day, files)
	revisedAt := day.Add(10 * time.Minute)
	turnEnded := day.Add(12 * time.Minute)
	written := func(reason string) CheckResult {
		return CheckResult{Commit: read, At: turnEnded, Answer: AnswerUntrue, Scheduled: true, Written: "document-1.1",
			Reason: "revision document-1.1 was written in the architect's document upkeep conversation chat-upkeep and waits to land: " + reason}
	}

	// The revisions land, in their own commits, as the queue lands them; the
	// header names the commit the turn read, as the upkeep writer leaves it.
	repo.commit(day.Add(20*time.Minute), map[string]string{"docs/quiet.md": "revised\n", "docs/moved-on.md": "revised\n"})
	repo.commit(day.Add(25*time.Minute), map[string]string{"internal/queue/order.go": "two\n"})
	repo.commit(day.Add(30*time.Minute), map[string]string{"docs/between.md": "revised\n"})
	later := repo.commit(day.Add(35*time.Minute), map[string]string{"docs/header-later.md": "revised\n", "docs/revised-later.md": "revised\n"})
	head := repo.commit(day.Add(40*time.Minute), map[string]string{"README.md": "unrelated\n"})

	covers := []string{"internal/queue"}
	documents := []Document{
		// Landed; the code it covers has not changed since the turn read it.
		{ID: "quiet", Path: "docs/quiet.md", Covers: []string{"internal/lease"}, CheckedAt: read, Revised: revisedAt},
		// Landed, and the code it covers changed after the turn read it.
		{ID: "moved-on", Path: "docs/moved-on.md", Covers: covers, CheckedAt: read, Revised: revisedAt},
		// Landed after another landing came between.
		{ID: "between", Path: "docs/between.md", Covers: covers, CheckedAt: read, Revised: revisedAt},
		// The two that already left the list: a header moved past the turn's
		// commit, and a revision recorded after the turn ended.
		{ID: "header-later", Path: "docs/header-later.md", Covers: covers, CheckedAt: later, Revised: revisedAt},
		{ID: "revised-later", Path: "docs/revised-later.md", Covers: covers, CheckedAt: read, Revised: turnEnded.Add(time.Minute)},
		// Not landed: the document's file is as the turn read it.
		{ID: "waiting", Path: "docs/waiting.md", Covers: covers, CheckedAt: read, Revised: revisedAt},
	}
	checks := map[string]CheckResult{}
	for _, document := range documents {
		checks[document.ID] = written("the order is now by age")
	}
	standings, err := Stand(context.Background(), repo.reader(), documents, head, checks)
	if err != nil {
		t.Fatalf("Stand() error = %v", err)
	}
	got := byID(standings)
	for _, id := range []string{"quiet", "moved-on", "between", "header-later", "revised-later"} {
		if s := got[id]; strings.Contains(s.Finding, "waits to land") || s.State == StateNeedsUpdate {
			t.Fatalf("%s is still listed as waiting to land: %#v", id, s)
		}
	}
	if s := got["quiet"]; s.State != StateCurrent || s.CheckedAt != read {
		t.Fatalf("quiet = %#v; a landed revision with nothing it covers changed since is current", s)
	}
	// Where the document is still due, it says the reason it is: the change
	// to its code since the commit its revision was written against.
	for _, id := range []string{"moved-on", "between", "revised-later"} {
		if s := got[id]; s.State != StateNeedsReview || len(s.Changes) != 1 || !strings.Contains(s.Finding, "1 commit to the code it covers since it was last checked at "+read[:12]) {
			t.Fatalf("%s = %#v", id, s)
		}
	}
	if s := got["header-later"]; s.State != StateCurrent || s.CheckedAt != later {
		t.Fatalf("header-later = %#v", s)
	}
	if s := got["waiting"]; s.State != StateNeedsUpdate || !strings.Contains(s.Finding, "waits to land") {
		t.Fatalf("waiting = %#v; a revision not yet landed still waits to land", s)
	}
}
