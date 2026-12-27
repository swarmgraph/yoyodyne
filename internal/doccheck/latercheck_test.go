package doccheck

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// filesOfLines is count files under internal/queue, each of lines lines of
// one letter, so each is 2*lines bytes and its patch as added or deleted
// about 3*lines.
func filesOfLines(count, lines int) map[string]string {
	files := map[string]string{}
	for index := 0; index < count; index++ {
		files[fmt.Sprintf("internal/queue/f%02d.go", index)] = strings.Repeat("x\n", lines)
	}
	return files
}

// queueDocument is one small design covering internal/queue, last checked at
// base.
func queueDocument(base string) []doccoverage.Document {
	return []doccoverage.Document{{ID: "queue", Kind: "design", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: base, Built: "built"}}
}

// latestRound is the line the latest round added.
func latestRound(t *testing.T, c Checker) RoundRecord {
	t.Helper()
	rounds, err := c.Record.Rounds()
	if err != nil || len(rounds) == 0 {
		t.Fatalf("Rounds() = %+v, %v", rounds, err)
	}
	return rounds[len(rounds)-1]
}

// A document whose change over 64 KiB was too large for an ordinary check is
// not checked again by the ordinary checks of the next round, but by its later
// check, from its starting point, in parts, and a still true answer clears it
// (docs/designs/checking-documents-too-large-to-check.md, point 3).
func TestADocumentWhoseChangeIsOver64KiBIsCheckedInPartsByALaterCheckAndCleared(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	base := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\nIt orders by age.\n", "internal/queue/keep.go": "keep\n"})
	large := repo.commit(fiveFiles())
	documents := queueDocument(base)
	ask := &asker{reply: stillTrue}
	c := checker(t, repo, ask, documents)

	checks, err := c.CheckLanding(context.Background(), large)
	if err != nil || len(checks) != 1 || !checks[0].TooLarge || checks[0].Later || len(ask.asked) != 0 {
		t.Fatalf("first round = %+v, %v, asked %d; want the ordinary check to record it as too large", checks, err, len(ask.asked))
	}
	if round := latestRound(t, c); round.Left(LeftTooLarge) != 1 || round.LaterChecked != 0 {
		t.Fatalf("first round line = %+v; want one too large to send", round)
	}

	small := repo.commit(map[string]string{"internal/queue/keep.go": "kept\n"})
	checks, err = c.CheckLanding(context.Background(), small)
	if err != nil || len(checks) != 1 {
		t.Fatalf("second round = %+v, %v; want one check", checks, err)
	}
	later := checks[0]
	if !later.Later || later.TooLarge || later.From != base || later.Whole || later.Calls != 5 || len(ask.asked) != 5 || later.Answer != doccoverage.AnswerStillTrue {
		t.Fatalf("later check = %+v, asked %d; want 5 calls on the change from %s, still true", later, len(ask.asked), base)
	}
	if prompt := ask.asked[0].Prompt; !strings.Contains(prompt, "part 1 of 5 of the change") || !strings.Contains(prompt, "from "+short(base)) {
		t.Fatalf("prompt = %q; want part 1 of 5 of the change from the starting point", prompt)
	}
	if round := latestRound(t, c); round.LaterChecked != 1 || round.Checked != 1 || len(round.LeftOver) != 0 {
		t.Fatalf("second round line = %+v; want one earlier too large document checked", round)
	}
	if standing := standOf(t, c, small, documents); standing.State != doccoverage.StateCurrent || standing.CheckedAt != small {
		t.Fatalf("after the later check it stands %+v; want current at %s", standing, small)
	}
}

// A document whose change from its starting point needs more than 24 calls,
// while the code it covers fits whole, is checked against that code, told so,
// and the check counts as having seen everything.
func TestADocumentWhoseChangeNeedsOver24CallsIsCheckedAgainstTheCoveredFiles(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	// Twenty-five files of 32 KiB, deleted: the patch is 25 parts of about
	// 48 KiB, and what is left under internal/queue is one small file.
	start := filesOfLines(MaxCallsPerLaterCheck+1, 16<<10)
	start["docs/designs/queue.md"] = "# The queue\nIt orders by age.\n"
	start["internal/queue/keep.go"] = "keep\n"
	base := repo.commit(start)
	for name := range filesOfLines(MaxCallsPerLaterCheck+1, 1) {
		repo.git("rm", "-q", name)
	}
	repo.git("commit", "-q", "-m", "delete")
	head := repo.git("rev-parse", "HEAD")
	documents := queueDocument(base)
	ask := &asker{reply: stillTrue}
	c := checker(t, repo, ask, documents)

	if checks, err := c.CheckLanding(context.Background(), head); err != nil || len(checks) != 1 || !checks[0].TooLarge {
		t.Fatalf("first round = %+v, %v; want it recorded as too large", checks, err)
	}
	// The hourly round, with nothing landed since, makes the later check.
	checks, err := c.CheckRound(context.Background(), head, nil)
	if err != nil || len(checks) != 1 {
		t.Fatalf("hourly round = %+v, %v; want one check", checks, err)
	}
	later := checks[0]
	if !later.Later || !later.Whole || later.From != "" || later.Calls != 1 || later.Answer != doccoverage.AnswerStillTrue {
		t.Fatalf("later check = %+v; want one call on the covered files whole", later)
	}
	prompt := ask.asked[0].Prompt
	if !strings.Contains(prompt, "whole as commit "+head) || !strings.Contains(prompt, "## internal/queue/keep.go") || strings.Contains(prompt, "diff --git") {
		t.Fatalf("prompt = %q; want the covered files whole and no patch", prompt)
	}
	if system := ask.asked[0].System; !strings.Contains(system, "holds the code the document covers whole rather than a change") {
		t.Fatalf("system prompt = %q; want the sentence on the covered files whole", system)
	}
	if standing := standOf(t, c, head, documents); standing.State != doccoverage.StateCurrent || standing.CheckedAt != head {
		t.Fatalf("after the check of the files it stands %+v; want current at %s", standing, head)
	}
}

// A document too large for both is recorded once as too large to check even
// in parts, naming both sizes, is not tried again by later rounds, and is
// tried again once its covered code changes.
func TestADocumentTooLargeForBothIsRecordedOnceAndTriedAgainOnlyWhenItsCodeChanges(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	base := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\nIt orders by age.\n", "internal/queue/keep.go": "keep\n"})
	// Twenty-five files of 32 KiB added: 25 parts of the change, and 25 parts
	// of the covered files whole, each more than 24 calls.
	head := repo.commit(filesOfLines(MaxCallsPerLaterCheck+1, 16<<10))
	documents := queueDocument(base)
	ask := &asker{reply: stillTrue}
	c := checker(t, repo, ask, documents)

	if _, err := c.CheckLanding(context.Background(), head); err != nil {
		t.Fatal(err)
	}
	checks, err := c.CheckRound(context.Background(), head, nil)
	if err != nil || len(checks) != 1 {
		t.Fatalf("second round = %+v, %v; want one check", checks, err)
	}
	recorded := checks[0]
	if !recorded.TooLargeEvenInParts || !recorded.TooLarge || recorded.Spent || len(ask.asked) != 0 || recorded.From != base ||
		!strings.Contains(recorded.Reason, "needs 25 calls") || !strings.Contains(recorded.Reason, "KiB whole") ||
		!strings.Contains(recorded.Reason, "should cover less code or be split") {
		t.Fatalf("second round check = %+v, asked %d; want one record too large even in parts naming both sizes", recorded, len(ask.asked))
	}
	if round := latestRound(t, c); round.TooLargeEvenInParts != 1 || round.Checked != 0 || round.LaterChecked != 0 {
		t.Fatalf("second round line = %+v; want one too large even in parts", round)
	}
	standing := standOf(t, c, head, documents)
	if standing.State != doccoverage.StateNeedsReview || !standing.TooLargeEvenInParts || standing.CheckedAt != base || !strings.Contains(standing.Finding, "even in parts") {
		t.Fatalf("it stands %+v; want needs review from %s, too large even in parts", standing, base)
	}

	// Later rounds with nothing changed do not try it again.
	for range 2 {
		if checks, err := c.CheckRound(context.Background(), head, nil); err != nil || len(checks) != 0 {
			t.Fatalf("a later round = %+v, %v; want no check", checks, err)
		}
	}
	// A change to a file it does not cover changes nothing.
	other := repo.commit(map[string]string{"internal/other/a.go": "a\n"})
	if checks, err := c.CheckRound(context.Background(), other, []string{other}); err != nil || len(checks) != 0 {
		t.Fatalf("a round after an unrelated landing = %+v, %v; want no check", checks, err)
	}
	// A change to its covered code makes a round try it again.
	changed := repo.commit(map[string]string{"internal/queue/keep.go": "kept\n"})
	checks, err = c.CheckRound(context.Background(), changed, []string{changed})
	if err != nil || len(checks) != 1 || !checks[0].Later || checks[0].From != base {
		t.Fatalf("a round after its code changed = %+v, %v; want it tried again from %s", checks, err, base)
	}
}

// A later check needs room in the round like any other, and none is made once
// only the quarter of the week's budget kept for the daily pass is left; a
// document left for that reason is counted as left for the budget.
func TestALaterCheckIsHeldToTheReserveKeptForTheDailyPass(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	base := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\n", "internal/queue/keep.go": "keep\n"})
	head := repo.commit(fiveFiles())
	documents := queueDocument(base)
	ask := &asker{reply: stillTrue}
	c := checker(t, repo, ask, documents)
	if _, err := c.CheckLanding(context.Background(), head); err != nil {
		t.Fatal(err)
	}
	week := Budget{LimitUSD: 10, SpentUSD: 8}
	c.Budget = func() (Budget, error) { return week, nil }
	if checks, err := c.CheckRound(context.Background(), head, nil); err != nil || len(checks) != 0 || len(ask.asked) != 0 {
		t.Fatalf("round within the reserve = %+v, %v, asked %d; want nothing", checks, err, len(ask.asked))
	}
	if round := latestRound(t, c); round.Left(LeftReserve) != 1 || round.Behind != 1 {
		t.Fatalf("round line = %+v; want one left for the reserve", round)
	}
}

// Status and the list of documents due say how many documents wait for a
// later check because they or their change were too large, and which has
// waited longest, and the rounds' counts of later checks.
func TestTheLineOnChecksMissedSaysWhatWaitsForALaterCheck(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC)
	longest := now.Add(-5 * time.Hour)
	covers := []string{"internal/a"}
	standings := []doccoverage.Standing{
		{Document: doccoverage.Document{ID: "a", Covers: covers}, TooLarge: true, DueSince: now.Add(-time.Hour)},
		{Document: doccoverage.Document{ID: "b", Covers: covers}, TooLarge: true, DueSince: longest},
		{Document: doccoverage.Document{ID: "c", Covers: covers}, TooLarge: true, TooLargeEvenInParts: true, DueSince: now.Add(-50 * time.Hour)},
	}
	rounds := []RoundRecord{{Commit: "one", At: now.Add(-time.Hour), Behind: 4, Checked: 3, LaterChecked: 2, TooLargeEvenInParts: 1}}

	missed := MissedChecksOf(standings, rounds, now, time.Time{})
	if missed.WaitingTooLarge != 2 || missed.LongestWaiting != "b" || !missed.WaitingSince.Equal(longest) || missed.LaterChecked != 2 || missed.TooLargeEvenInParts != 1 {
		t.Fatalf("missed = %+v", missed)
	}
	want := "document checks: no document is behind the code with no check since its code changed; in the last 24 hours, 3 checks were made in 1 round, " +
		"nothing was left over, 2 documents recorded earlier as too large were checked, and 1 document was recorded as too large to check even in parts, and should cover less code or be split" +
		"; 2 documents are left for a later check because they or the changes to their code were too large to send, the longest left b, since " + longest.Local().Format("Jan 2 15:04 MST")
	if line := missed.Line(); line != want {
		t.Fatalf("line =\n%s\nwant\n%s", line, want)
	}
}
