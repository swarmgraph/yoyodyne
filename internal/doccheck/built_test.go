package doccheck

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Within needs review, a document due only because its header does not say
// whether it is built comes after every document due for any other reason,
// and those go oldest last change first; every other reason keeps its order,
// a document due since no known moment first among them.
func TestDocumentsDueOnlyForAMissingBuiltValueGoLast(t *testing.T) {
	t.Parallel()

	day := func(n int) time.Time { return at.AddDate(0, 0, n) }
	standings := []doccoverage.Standing{
		{Document: doccoverage.Document{ID: "built-newer", Revised: day(-1)}, State: doccoverage.StateNeedsReview, DueSince: day(-1), BuiltOnly: true},
		{Document: doccoverage.Document{ID: "behind"}, State: doccoverage.StateNeedsReview, DueSince: day(-2)},
		{Document: doccoverage.Document{ID: "built-older", Revised: day(-30)}, State: doccoverage.StateNeedsReview, DueSince: day(-30), BuiltOnly: true},
		{Document: doccoverage.Document{ID: "untrue"}, State: doccoverage.StateNeedsUpdate, DueSince: day(-1)},
		{Document: doccoverage.Document{ID: "never-checked"}, State: doccoverage.StateNeedsReview},
		{Document: doccoverage.Document{ID: "current"}, State: doccoverage.StateCurrent},
	}
	var got []string
	for _, standing := range DueInOrder(standings) {
		got = append(got, standing.Document.ID)
	}
	want := []string{"untrue", "never-checked", "behind", "built-older", "built-newer"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

// builtMissing is a repository whose one design is otherwise current and
// whose header does not say whether it is built, so it is due only for that.
func builtMissing(t *testing.T) (repository, string, []doccoverage.Document) {
	t.Helper()
	repo := newRepository(t)
	repo.commit(map[string]string{"README.md": "readme\n"})
	head := repo.commit(map[string]string{"internal/queue/order.go": "one\n", "docs/designs/queue.md": "# The queue\nIt orders by one.\n"})
	return repo, head, []doccoverage.Document{{ID: "queue", Title: "The queue", Kind: "design", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: head, Revised: at.Add(-48 * time.Hour)}}
}

// When the upkeep turn on such a document finds nothing to change but the
// missing value, the value is recorded with the check and no revision is
// written; the weekly header landing then writes it into the header, with
// checked_at left where it is.
func TestABuiltValueFoundWithNothingElseToChangeIsRecordedWithTheCheck(t *testing.T) {
	t.Parallel()

	repo, head, documents := builtMissing(t)
	ask := &asker{reply: `{"answer": "still true", "why": "It says what the code does.", "built": "Partly built"}`}
	pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
	write := &writer{free: 5, answer: wroteRevision()}
	pass.Writer = write

	standings, err := doccoverage.Stand(context.Background(), repo.reader(), documents, head, nil)
	if err != nil || len(standings) != 1 || !standings[0].BuiltOnly {
		t.Fatalf("standings = %+v, %v, want the design due only for built", standings, err)
	}
	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Settled) != 1 || result.Settled[0].Built != "partly built" || result.Settled[0].Answer != doccoverage.AnswerStillTrue {
		t.Fatalf("settled = %+v, want the check found still true carrying the built value", result.Settled)
	}
	if len(write.asked) != 0 || len(result.Written) != 0 {
		t.Fatalf("a revision was written for a document with nothing to change but built: %+v", write.asked)
	}
	if prompt := ask.asked[0].Prompt; !strings.Contains(prompt, passBuiltNote) {
		t.Fatalf("the session was not asked for built: %q", prompt)
	}

	latest, err := pass.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	moves, err := HeaderMoves(context.Background(), repo.reader(), documents, documents, head, latest)
	if err != nil {
		t.Fatal(err)
	}
	want := []runstate.HeaderMove{{DocumentID: "queue", Path: "docs/designs/queue.md", From: head, To: head, Built: "partly built"}}
	if !reflect.DeepEqual(moves, want) {
		t.Fatalf("moves = %+v, want %+v", moves, want)
	}
	if err := (runstate.HeaderLanding{Week: at, TargetCommit: head, Moves: moves}).Validate(); err != nil {
		t.Fatalf("a landing writing built alone is refused: %v", err)
	}
}

// Where the upkeep turn finds anything else to change, the document goes to a
// writing turn, which is told to carry built in the revision it writes; the
// check records no value of its own.
func TestABuiltValueMissingFromAnUntrueDocumentGoesInItsRevision(t *testing.T) {
	t.Parallel()

	repo, _, documents := builtMissing(t)
	ask := &asker{reply: `{"answer": "untrue", "why": "It orders by two now.", "built": "built"}`}
	pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
	write := &writer{free: 5, answer: wroteRevision()}
	pass.Writer = write

	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Settled) != 1 || result.Settled[0].Built != "" || len(write.asked) != 1 || !write.asked[0].Document.BuiltMissing() {
		t.Fatalf("result = %+v, asked %+v, want a writing turn for a document missing built and no value on the check", result, write.asked)
	}
	if len(result.Written) != 1 || result.Written[0].Built != "" {
		t.Fatalf("written = %+v, want the revision and no value recorded beside it", result.Written)
	}
}

// A writing turn that finds the document still true after all records the
// built value it gave, where the header does not say; a header that says is
// left to its own value.
func TestAWritingTurnFoundStillTrueRecordsTheBuiltValueItGave(t *testing.T) {
	t.Parallel()

	missing := doccoverage.Document{ID: "queue", Kind: "design", Path: "docs/designs/queue.md"}
	said := Written{StillTrue: true, Reason: "fine", Built: "proposed"}
	if check := WritingCheck("check-1", missing, "abc", at, true, said, nil); check.Built != "proposed" {
		t.Fatalf("built = %q, want proposed", check.Built)
	}
	stated := missing
	stated.Built = "built"
	if check := WritingCheck("check-2", stated, "abc", at, true, said, nil); check.Built != "" {
		t.Fatalf("built = %q recorded for a header that says", check.Built)
	}
	said.Built = "mostly"
	if check := WritingCheck("check-3", missing, "abc", at, true, said, nil); check.Built != "" {
		t.Fatalf("built = %q recorded, which is not one of the three values", check.Built)
	}
}

// The weekly header landing rewrites a Part of line that no longer matches
// the chain of parents, and leaves one that matches.
func TestTheWeeklyMovesRewriteAPartOfLineThatNoLongerMatches(t *testing.T) {
	t.Parallel()

	file := func(id, title, partOf string) string {
		return "---\nid: " + id + "\nkind: design\n---\n# " + title + "\n\nPart of: " + partOf + "\n\nText.\n"
	}
	repo := newRepository(t)
	head := repo.commit(map[string]string{
		"docs/designs/queue-part.md": file("queue-part", "The queue part", "overview"),
		"docs/designs/queue.md":      file("queue", "The queue", "queue-part"),
	})
	documents := []doccoverage.Document{
		{ID: "overview", Kind: "overview", Path: "docs/overview.md"},
		{ID: "queue-part", Kind: "design", Path: "docs/designs/queue-part.md", Parent: "overview", Built: "built"},
		{ID: "queue", Kind: "design", Path: "docs/designs/queue.md", Parent: "queue-part", Built: "built"},
	}
	moves, err := HeaderMoves(context.Background(), repo.reader(), documents, documents, head, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []runstate.HeaderMove{{DocumentID: "queue", Path: "docs/designs/queue.md", RewritePartOf: true, PartOf: []string{"overview", "queue-part"}}}
	if !reflect.DeepEqual(moves, want) {
		t.Fatalf("moves = %+v, want %+v", moves, want)
	}
}
