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

// Merges are read with the first line of each, and the older ones are counted.
func TestMergesAreReadUpToALimitAndTheRestCounted(t *testing.T) {
	t.Parallel()

	r := newRepository(t)
	r.commit(day, map[string]string{"one.md": "one"})
	for i, subject := range []string{"yoyodyne: ex-1 First", "yoyodyne: ex-2 Second"} {
		r.git("checkout", "-q", "-b", "aside"+subject[len(subject)-3:])
		aside := r.commit(day.Add(time.Duration(i+1)*time.Hour), map[string]string{"two.md": subject})
		r.git("checkout", "-q", "main")
		r.git("merge", "-q", "--no-ff", "-m", subject, "-m", "a body", aside)
	}
	head := r.git("rev-parse", "HEAD")
	merges, older, err := r.reader().Merges(context.Background(), head, 1)
	if err != nil || len(merges) != 1 || older != 1 || merges[0].ID != head || merges[0].Subject != "yoyodyne: ex-2 Second" || merges[0].At.IsZero() {
		t.Fatalf("Merges() of one = %v, %d, %v", merges, older, err)
	}
	if merges, older, err = r.reader().Merges(context.Background(), head, 10); err != nil || len(merges) != 2 || older != 0 {
		t.Fatalf("Merges() = %v, %d, %v", merges, older, err)
	}
}
