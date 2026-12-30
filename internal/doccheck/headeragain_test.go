package doccheck

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// noLongerMerges is a landing's run as the merge queue leaves it where its
// change no longer merges onto the target at commit.
func noLongerMerges(commit string) runstate.State {
	return runstate.State{Status: runstate.StatusFailed, StopClass: runstate.StopIntegration, Failure: "the merge queue handed the change back: it does not merge onto main",
		ReplayConflict: &runstate.ReplayConflict{TargetBranch: "main", TargetCommit: commit, Paths: []string{"docs/designs/queue.md"}, Phase: runstate.PhaseIntegrating}}
}

func landedHeaders() runstate.State {
	return runstate.State{Status: runstate.StatusSucceeded, Integration: &runstate.Integration{TargetBranch: "main"}}
}

// A landing handed back because it no longer merges is made again the same
// day without the daily pass, retired first and worked out from the target as
// it then stands; the third hand-back in a day is followed by a try the next
// day; and once one merges none is made for the rest of the week.
func TestALandingThatNoLongerMergesIsMadeAgainThreeTimesADayUntilOneMerges(t *testing.T) {
	t.Parallel()

	repo, documents, _, second, record := headerFixture(t)
	monday := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	start := time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC)
	land := &lander{ending: noLongerMerges(second), now: start}
	if _, err := headerPass(t, repo, documents, record, monday, land, start).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	look := func(now time.Time) HeaderResult {
		t.Helper()
		land.now = now
		result, err := headerPass(t, repo, documents, record, monday, land, now).LandHeadersAgain(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	head := repo.commit(map[string]string{"internal/slots/slots.go": "three\n"})
	for try := 1; try < runstate.HeaderTriesPerDay; try++ {
		look(start.Add(time.Duration(try) * 5 * time.Minute))
		if len(land.asked) != try+1 {
			t.Fatalf("landings = %d five minutes after hand-back %d, want %d", len(land.asked), try, try+1)
		}
		before, made := land.asked[try-1], land.asked[try]
		if made.Try != try || made.RunID() == before.RunID() || made.TargetCommit != head {
			t.Fatalf("try %d = %+v, want a run of its own worked out from %s", try, made, head)
		}
		if want := []string{"retire " + before.RunID(), "land " + made.RunID()}; !slices.Equal(land.calls[len(land.calls)-2:], want) {
			t.Fatalf("calls = %v, want %v", land.calls, want)
		}
	}
	look(start.Add(time.Hour))
	look(time.Date(2026, 12, 2, 23, 59, 0, 0, time.UTC))
	if len(land.asked) != runstate.HeaderTriesPerDay {
		t.Fatalf("landings = %d the day of the third hand-back, want %d", len(land.asked), runstate.HeaderTriesPerDay)
	}

	land.ending = landedHeaders()
	if result := look(time.Date(2026, 12, 3, 0, 1, 0, 0, time.UTC)); !result.Started || len(land.asked) != runstate.HeaderTriesPerDay+1 {
		t.Fatalf("the next day = %+v, landings %d; want the fourth try", result, len(land.asked))
	}
	for _, later := range []time.Duration{24 * time.Hour, 48 * time.Hour} {
		look(start.Add(later))
		if _, err := headerPass(t, repo, documents, record, monday, land, start.Add(later)).Run(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(land.asked) != runstate.HeaderTriesPerDay+1 {
		t.Fatalf("landings = %d after one merged, want none more that week", len(land.asked))
	}
	lines, err := record.Headers()
	if err != nil {
		t.Fatal(err)
	}
	outcomes := map[string]int{}
	for _, line := range lines {
		outcomes[line.Outcome]++
	}
	if outcomes[HeaderStarted] != 4 || outcomes[HeaderHandedBack] != 3 || outcomes[HeaderLanded] != 1 {
		t.Fatalf("record = %v, want four started, three handed back and one landed", outcomes)
	}
}

// A landing stopped by a failed check, or refused by its review, is not made
// again that week, by the look between passes or by a later pass.
func TestALandingItsChecksOrReviewStoppedIsNotMadeAgainThatWeek(t *testing.T) {
	t.Parallel()

	monday := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	for name, ending := range map[string]runstate.State{
		"failed check":   {Status: runstate.StatusFailed, StopClass: runstate.StopChecks, CheckFailure: &runstate.CheckFailure{Command: "make doccheck", ExitCode: 1}},
		"refused review": {Status: runstate.StatusFailed, StopClass: runstate.StopReview, Failure: "the reviewer refused it"},
	} {
		repo, documents, _, _, record := headerFixture(t)
		land := &lander{ending: ending, now: at}
		if _, err := headerPass(t, repo, documents, record, monday, land, at).Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		for _, later := range []time.Duration{10 * time.Minute, 24 * time.Hour} {
			pass := headerPass(t, repo, documents, record, monday, land, at.Add(later))
			if _, err := pass.LandHeadersAgain(context.Background()); err != nil {
				t.Fatal(err)
			}
			if _, err := pass.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
		if len(land.asked) != 1 {
			t.Errorf("%s: landings = %d, want no other that week", name, len(land.asked))
		}
	}
}

// The daily pass makes its checks and its writing turns with this week's
// landing handed back, whether its next try is not due yet or is refused.
func TestThePassMakesItsChecksAndWritingTurnsWithTheLandingHandedBack(t *testing.T) {
	t.Parallel()

	for name, refused := range map[string]error{"not due until tomorrow": nil, "refused": errors.New("the pull request could not be closed")} {
		repo, documents, _, second, record := headerFixture(t)
		monday := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
		land := &keptOpenLander{lander: lander{ending: noLongerMerges(second), now: at}, refuse: refused}
		tries := runstate.HeaderTriesPerDay
		if refused != nil {
			tries = 1
		}
		for try := range tries {
			landing := runstate.HeaderLanding{Week: monday, Try: try, TargetCommit: second, Moves: []runstate.HeaderMove{{DocumentID: "queue", Path: "docs/designs/queue.md", From: documents[0].CheckedAt, To: second}}}
			if _, _, err := land.LandDocumentHeaders(context.Background(), landing); err != nil {
				t.Fatal(err)
			}
			if err := record.AppendHeader(HeaderRecord{Week: monday, At: at, RunID: landing.RunID(), Outcome: HeaderStarted, Moves: landing.Moves}); err != nil {
				t.Fatal(err)
			}
		}
		repo.commit(map[string]string{"internal/queue/order.go": "three\n", "internal/slots/slots.go": "three\n"})
		pass := headerPass(t, repo, documents, record, monday, &land.lander, at.Add(time.Hour))
		ask := &asker{reply: `{"answer": "untrue", "why": "the queue is ordered differently"}`}
		wrote := &writer{free: 5, answer: wroteRevision()}
		pass.Headers, pass.Asker, pass.Writer = land, ask, wrote
		result, err := pass.Run(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(ask.asked) == 0 || len(wrote.asked) == 0 || len(land.asked) != tries {
			t.Fatalf("%s: checks %d, writing turns %d, landings %d; want the day's checks and writing turns made and no other landing", name, len(ask.asked), len(wrote.asked), len(land.asked))
		}
		if (result.Headers.Refused != nil) != (refused != nil) {
			t.Fatalf("%s: refused = %v", name, result.Headers.Refused)
		}
	}
}

// keptOpenLander refuses to retire a landing where refuse is set.
type keptOpenLander struct {
	lander
	refuse error
}

func (l *keptOpenLander) RetireHeaderLanding(ctx context.Context, runID string, week time.Time) (string, error) {
	if l.refuse != nil {
		return "", l.refuse
	}
	return l.lander.RetireHeaderLanding(ctx, runID, week)
}

// A last-checked commit is not moved where the document was revised on the
// target after the check, even by a revision written before it: nobody checked
// that text at that commit. A change to nothing but the header fields the
// landing itself writes is no revision.
func TestNoCheckedCommitMovesPastARevisionNobodyChecked(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	text := func(checkedAt, body string) string {
		return "---\nid: queue\nkind: design\ncovers:\n    - internal/queue\nchecked_at: " + checkedAt + "\n---\n# The queue\n\n" + body + "\n"
	}
	first := repo.commit(map[string]string{"internal/queue/order.go": "one\n"})
	repo.commit(map[string]string{"docs/designs/queue.md": text(first, "Old words.")})
	checked := repo.commit(map[string]string{"internal/queue/order.go": "two\n"})
	document := doccoverage.Document{ID: "queue", Kind: "design", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: first, Built: "built", Revised: at.Add(-2 * time.Hour)}
	latest := Latest([]Check{{DocumentID: "queue", Path: document.Path, Commit: checked, At: at.Add(-time.Hour), Answer: doccoverage.AnswerStillTrue}})
	moves := func(head string) []runstate.HeaderMove {
		t.Helper()
		got, err := HeaderMoves(context.Background(), repo.reader(), []doccoverage.Document{document}, []doccoverage.Document{document}, head, latest)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	header := repo.commit(map[string]string{"docs/designs/queue.md": strings.Replace(text(first, "Old words."), "\n---\n# ", "\nbuilt: built\n---\n# ", 1)})
	if got := moves(header); len(got) != 1 || got[0].To != checked {
		t.Fatalf("moves = %+v with only the header written since, want checked_at moved to %s", got, checked)
	}
	revised := repo.commit(map[string]string{"docs/designs/queue.md": text(first, "New words nobody checked.")})
	if got := moves(revised); len(got) != 0 {
		t.Fatalf("moves = %+v, want nothing moved past the revision", got)
	}
}

// The watch makes the landing again within ten minutes of its hand-back, on
// its own look and with no daily pass due.
func TestTheWatchMakesAHandedBackLandingAgainBetweenPasses(t *testing.T) {
	t.Parallel()

	repo, documents, _, second, record := headerFixture(t)
	monday := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	land := &lander{ending: noLongerMerges(second), now: at}
	if _, err := headerPass(t, repo, documents, record, monday, land, at).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	land.ending = landedHeaders()
	ended := make(chan struct{}, 4)
	var now time.Time
	watch := &PassWatch{Record: record,
		Runs: func(runID string) (runstate.State, error) { return land.HeaderRun(context.Background(), runID) },
		Pass: func() (UpkeepPass, error) { return headerPass(t, repo, documents, record, monday, land, now), nil },
		Log: func(format string, args ...any) {
			if strings.Contains(format, "the weekly header landing of run") && args[1] == HeaderLanded {
				ended <- struct{}{}
			}
		},
		// The day's pass has been made.
		last: at, read: true,
	}
	now = at.Add(HeaderLookEvery)
	watch.Look(context.Background(), now)
	select {
	case <-ended:
	case <-time.After(30 * time.Second):
		t.Fatal("the landing was not made again")
	}
	if len(land.asked) != 2 || land.asked[1].Try != 1 {
		t.Fatalf("landings = %+v, want the second try", land.asked)
	}
}
