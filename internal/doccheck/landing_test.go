package doccheck

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// waitForChecks waits until the watch's checks begun at its last look end.
func waitForChecks(t *testing.T, watch *Watch) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		watch.mu.Lock()
		checking := watch.checking
		watch.mu.Unlock()
		if !checking {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the watch's checks did not end")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestARestartBetweenALandingAndItsCheckChecksThatLanding(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"internal/a.go": "one\n", "docs/designs/a.md": "# A\n"})
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	c := checker(t, repo, ask, []doccoverage.Document{{ID: "a", Path: "docs/designs/a.md", Covers: []string{"internal"}}})
	ctx := context.Background()

	// The supervisor before the restart learns where the branch stands and
	// keeps it, then stops before the landing that follows is checked.
	before := &Watch{Git: repo.reader(), Every: time.Nanosecond, Checker: func() (Checker, error) { return c, nil }, Kept: c.Record}
	before.Look(ctx, at)
	waitForChecks(t, before)
	repo.commit(map[string]string{"internal/a.go": "two\n"})
	second := repo.commit(map[string]string{"internal/a.go": "three\n"})

	// The new build's supervisor carries on from the landing kept: one round
	// at the newest commit checks the document once, against the change from
	// both landings since.
	after := &Watch{Git: repo.reader(), Every: time.Nanosecond, Checker: func() (Checker, error) { return c, nil }, Kept: c.Record}
	after.Look(ctx, at.Add(time.Minute))
	waitForChecks(t, after)
	checks, err := c.Record.List()
	if err != nil || len(checks) != 1 || checks[0].Commit != second || len(ask.asked) != 1 {
		t.Fatalf("record = %+v, %v, asked %d; want one check at the newest commit", checks, err, len(ask.asked))
	}
	if prompt := ask.asked[0].Prompt; !strings.Contains(prompt, "+three") || !strings.Contains(prompt, "-one") {
		t.Fatalf("prompt = %q; want the change from both landings", prompt)
	}
	if kept, found, err := c.Record.LastLanding(); err != nil || !found || kept != second {
		t.Fatalf("LastLanding() = %q, %v, %v; want %s", kept, found, err, second)
	}

	// A third start with nothing landed since checks nothing again.
	again := &Watch{Git: repo.reader(), Every: time.Nanosecond, Checker: func() (Checker, error) { return c, nil }, Kept: c.Record}
	again.Look(ctx, at.Add(2*time.Minute))
	waitForChecks(t, again)
	if checks, err := c.Record.List(); err != nil || len(checks) != 1 {
		t.Fatalf("record = %+v, %v; nothing landed after the restart", checks, err)
	}
}

func TestAFirstStartWithNothingKeptStartsFromWhereTheBranchStands(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"internal/a.go": "one\n", "docs/designs/a.md": "# A\n"})
	repo.commit(map[string]string{"internal/a.go": "two\n"})
	head := repo.git("rev-parse", "HEAD")
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	c := checker(t, repo, ask, []doccoverage.Document{{ID: "a", Path: "docs/designs/a.md", Covers: []string{"internal"}}})
	if _, found, err := c.Record.LastLanding(); err != nil || found {
		t.Fatalf("LastLanding() found = %v, %v; the record is new", found, err)
	}

	watch := &Watch{Git: repo.reader(), Every: time.Nanosecond, Checker: func() (Checker, error) { return c, nil }, Kept: c.Record}
	watch.Look(context.Background(), at)
	waitForChecks(t, watch)
	if checks, err := c.Record.List(); err != nil || len(checks) != 0 || len(ask.asked) != 0 {
		t.Fatalf("record = %+v, %v; what landed before the first start is not made up", checks, err)
	}
	// Where it started is kept, so a restart before the next landing is
	// checked carries on from there.
	if kept, found, err := c.Record.LastLanding(); err != nil || !found || kept != head {
		t.Fatalf("LastLanding() = %q, %v, %v; want %s", kept, found, err, head)
	}
}

func TestALineSayingALandingWasCheckedIsNotACheck(t *testing.T) {
	t.Parallel()

	record, err := NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if err := record.KeepLanding("aaaa", at); err != nil {
		t.Fatal(err)
	}
	if err := record.KeepLanding("bbbb", at.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if checks, err := record.List(); err != nil || len(checks) != 0 {
		t.Fatalf("List() = %+v, %v; a kept landing is not a check", checks, err)
	}
	if headers, err := record.Headers(); err != nil || len(headers) != 0 {
		t.Fatalf("Headers() = %+v, %v", headers, err)
	}
	if kept, found, err := record.LastLanding(); err != nil || !found || kept != "bbbb" {
		t.Fatalf("LastLanding() = %q, %v, %v; want the later line", kept, found, err)
	}
}

// What else a round does is done at the commit it was made at, after its
// checks, and also where no check could be made.
func TestARoundDoesItsOtherWorkWhetherOrNotChecksCouldBeMade(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	head := repo.commit(map[string]string{"internal/a.go": "one\n", "docs/designs/a.md": "# A\n"})
	c := checker(t, repo, &asker{reply: `{"answer": "still true", "why": "fine"}`}, []doccoverage.Document{{ID: "a", Path: "docs/designs/a.md", Covers: []string{"internal"}}})
	for _, refused := range []error{nil, errors.New("no lightest model")} {
		var done []string
		watch := &Watch{Git: repo.reader(), Every: time.Nanosecond, Checker: func() (Checker, error) { return c, refused },
			After: func(_ context.Context, commit string) { done = append(done, commit) }}
		watch.Look(context.Background(), at)
		waitForChecks(t, watch)
		watch.Look(context.Background(), at.Add(time.Minute))
		waitForChecks(t, watch)
		watch.Look(context.Background(), at.Add(2*time.Hour))
		waitForChecks(t, watch)
		if len(done) != 2 || done[0] != head || done[1] != head {
			t.Errorf("with %v it was done at %q; want once for each of the two rounds, at %s", refused, done, head)
		}
	}
}
