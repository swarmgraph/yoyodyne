package doccoverage

import (
	"context"
	"testing"
	"time"
)

// A document's landings are the target branch's own line: a change made on
// another branch counts once, as the merge that landed it, when it landed.
func TestLandingsAreTheChangesAsTheyLanded(t *testing.T) {
	t.Parallel()

	r := newRepository(t)
	const path = "docs/lending.md"
	first := r.commit(day, map[string]string{path: "one"})
	r.git("checkout", "-q", "-b", "aside")
	r.commit(day.Add(time.Hour), map[string]string{path: "two"})
	aside := r.commit(day.Add(2*time.Hour), map[string]string{path: "three"})
	r.git("checkout", "-q", "main")
	r.commit(day.Add(3*time.Hour), map[string]string{"other.md": "other"})
	r.git("merge", "-q", "--no-ff", "-m", "land", aside)
	head := r.git("rev-parse", "HEAD")

	landings, err := r.reader().Landings(context.Background(), head, path, 10)
	if err != nil || len(landings) != 2 || landings[0].ID != head || landings[1].ID != first || !landings[1].At.Equal(day) {
		t.Fatalf("Landings() = %v, %v, want the merge %s and then %s", landings, err, head, first)
	}
	if landings, err = r.reader().Landings(context.Background(), head, path, 1); err != nil || len(landings) != 1 || landings[0].ID != head {
		t.Fatalf("Landings() of one = %v, %v", landings, err)
	}
}
