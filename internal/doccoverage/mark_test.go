package doccoverage

import (
	"context"
	"testing"
)

// The owner's latest statement is the newest landed change of the value itself,
// through a move of the file, and past later revisions that leave it alone and
// the weekly header landing's own change of it.
func TestTheOwnersStatementIsReadFromTheFilesHistory(t *testing.T) {
	t.Parallel()

	r := newRepository(t)
	text := func(built, says string) string {
		return "---\nid: queue\nbuilt: " + built + "\n---\n" + says + "\n"
	}
	r.commit(day, map[string]string{"docs/queue.md": text("proposed", "one")})
	stated := r.commit(day, map[string]string{"docs/queue.md": text("partly built", "two")})
	r.git("rm", "-q", "docs/queue.md")
	r.commit(day, map[string]string{"docs/designs/queue.md": text("partly built", "two")})
	for _, says := range []string{"three", "four", "five", "six", "seven", "eight"} {
		r.commit(day, map[string]string{"docs/designs/queue.md": text("partly built", says)})
	}
	head := r.commit(day, map[string]string{"docs/designs/queue.md": text("built", "eight")})

	found, err := r.reader().markStatements(context.Background(), head, []Document{{ID: "queue", Kind: "design", Path: "docs/designs/queue.md", Built: "built"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := found["queue"]; got.commit != stated || got.built != "partly built" {
		t.Fatalf("statement = %+v, want partly built at %s", got, stated)
	}
}
