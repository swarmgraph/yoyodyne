package doccheck

// The operator's pause and the paid document checks, as they join the
// order-of-events suite (internal/runstate's orderofevents_test.go). Two stores
// over one state folder stand for two processes: one places and lifts the pause,
// the other's calls ask the budget as they start, as a provider adapter's do. The
// calls that started are the outside act counted, and the same acts are taken
// again by a watch and a record opened afresh, as after a restart.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// pauseSwitch is the operator's pause over one state folder.
type pauseSwitch struct {
	t    *testing.T
	root string
}

func (p pauseSwitch) store() *runstate.OperatorHoldStore {
	p.t.Helper()
	store, err := runstate.NewOperatorHoldStore(p.root)
	if err != nil {
		p.t.Fatal(err)
	}
	return store
}

func (p pauseSwitch) place() {
	p.t.Helper()
	if _, err := p.store().Hold(at); err != nil {
		p.t.Fatal(err)
	}
}

// tear leaves the pause's file as nobody can read it.
func (p pauseSwitch) tear() {
	p.t.Helper()
	if err := os.WriteFile(filepath.Join(p.root, "operator-hold.json"), []byte("{torn"), 0o600); err != nil {
		p.t.Fatal(err)
	}
}

func (p pauseSwitch) lift() {
	p.t.Helper()
	if err := os.RemoveAll(filepath.Join(p.root, "operator-hold.json")); err != nil {
		p.t.Fatal(err)
	}
}

// startingAsker asks the budget as each call starts. The asker it holds is
// reached only by a call that started; after runs once that call has.
type startingAsker struct {
	*asker
	pause budget.PauseReader
	after func(started int)
}

func (a startingAsker) Ask(ctx context.Context, permit budget.Permission, request Request) (Reply, error) {
	if paused := budget.AskFor(nil, a.pause)("default").Paused(); paused != nil {
		return Reply{}, fmt.Errorf("start the check: %w", *paused)
	}
	reply, err := a.asker.Ask(ctx, permit, request)
	if a.after != nil {
		a.after(len(a.asked))
	}
	return reply, err
}

// startingWriter is the same for writing turns.
type startingWriter struct {
	*limitWriter
	pause budget.PauseReader
	after func(started int)
}

func (w startingWriter) Write(ctx context.Context, permit budget.Permission, request WriteRequest) (Written, error) {
	if paused := budget.AskFor(nil, w.pause)("default").Paused(); paused != nil {
		return Written{Model: "sonnet", CostKnown: true}, errors.Join(errors.New("the turn was not taken"), *paused)
	}
	written, err := w.limitWriter.Write(ctx, permit, request)
	if w.after != nil {
		w.after(len(w.asked))
	}
	return written, err
}

// While the pause stands, or cannot be read, landings start no paid check and
// ask no paid question; each round says why on the record, and the last landing
// finished with stays where it was, across a restart too. The first round once
// it lifts takes every landing made meanwhile, once.
func TestOrderLandingsWhilePausedAreCheckedOnceWhenThePauseLifts(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		stop func(pauseSwitch)
		says string
	}{
		"paused":     {pauseSwitch.place, "the operator paused all harness activity"},
		"unreadable": {pauseSwitch.tear, "could not be read"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pause := pauseSwitch{t, t.TempDir()}
			repo := newRepository(t)
			base := repo.commit(map[string]string{"internal/a.go": "one\n", "docs/above.md": "# Above\n", "docs/below.md": "# Below\n", "docs/a.md": "# A\n"})
			documents := []doccoverage.Document{
				{ID: "above", Path: "docs/above.md"}, {ID: "below", Path: "docs/below.md", Parent: "above"},
				{ID: "a", Path: "docs/a.md", Covers: []string{"internal"}, CheckedAt: base},
			}
			ask := &asker{reply: `{"answer": "still true", "why": "fine", "contradictions": []}`}
			c := checker(t, repo, ask, documents)
			c.Asker = startingAsker{asker: ask, pause: runstate.PauseOf(pause.store())}
			root := t.TempDir()
			record, err := NewRecord(root, "yoyodyne")
			if err != nil {
				t.Fatal(err)
			}
			c.Record = record
			if err := c.Record.KeepLanding(base, at); err != nil {
				t.Fatal(err)
			}
			// open is a process started afresh over the same record and pause.
			open := func() *Watch {
				record, err := NewRecord(root, "yoyodyne")
				if err != nil {
					t.Fatal(err)
				}
				return &Watch{Git: repo.reader(), Every: time.Nanosecond, Kept: record, Pause: runstate.PauseOf(pause.store()),
					Checker: func() (Checker, error) { again := c; again.Record = record; return again, nil }}
			}
			now := at
			look := func(watch *Watch) {
				t.Helper()
				now = now.Add(time.Minute)
				watch.Look(context.Background(), now)
				waitForChecks(t, watch)
			}
			expect := func(started, rounds int, kept string) {
				t.Helper()
				made, err := c.Record.Rounds()
				if err != nil {
					t.Fatal(err)
				}
				landing, _, err := c.Record.LastLanding()
				if err != nil || len(ask.asked) != started || len(made) != rounds || landing != kept {
					t.Fatalf("%d call(s) started in %d round(s) and %s kept, %v; want %d in %d and %s", len(ask.asked), len(made), landing, err, started, rounds, kept)
				}
			}

			test.stop(pause)
			watch := open()
			repo.commit(map[string]string{"internal/a.go": "two\n"})
			look(watch)
			expect(0, 1, base)
			if round := latestRound(t, c); round.Behind != 1 || round.Checked != 0 || round.Left(LeftPaused) != 1 || !strings.Contains(round.Paused, test.says) {
				t.Fatalf("round = %+v; want the document left for the pause and why", round)
			}
			if checks, err := c.Record.List(); err != nil || len(checks) != 0 {
				t.Fatalf("checks = %+v, %v; want none recorded as made", checks, err)
			}
			// Nothing new landed, so no further round is made while it stands.
			look(watch)
			expect(0, 1, base)
			head := repo.commit(map[string]string{"docs/below.md": "# Below\n\nChanged.\n"})
			look(watch)
			expect(0, 2, base)
			// A restart, with the pause still standing.
			watch = open()
			look(watch)
			expect(0, 3, base)
			rounds, err := c.Record.Rounds()
			if err != nil {
				t.Fatal(err)
			}
			if line := MissedChecksOf(nil, rounds, at.Add(time.Hour), time.Time{}).Line(); !strings.Contains(line, "not checked because of the operator's pause") || !strings.Contains(line, test.says) {
				t.Fatalf("line = %q", line)
			}

			pause.lift()
			look(watch)
			expect(2, 4, head)
			if prompt := ask.asked[1].Prompt; !strings.Contains(prompt, "+two") {
				t.Fatalf("prompt = %q; want the change that landed while paused", prompt)
			}
			look(watch)
			look(open())
			expect(2, 5, head)
			if round := latestRound(t, c); round.Paused != "" {
				t.Fatalf("round = %+v; want nothing said of a pause", round)
			}
		})
	}
}

// A pause that comes on between two questions about one landing's documents
// leaves the landing to the next round, which asks only the question left.
func TestOrderAPausePartwayThroughALandingsQuestionsAsksEachOnce(t *testing.T) {
	t.Parallel()
	pause := pauseSwitch{t, t.TempDir()}
	repo := newRepository(t)
	repo.commit(map[string]string{"docs/above.md": "# Above\n"})
	landing := repo.commit(map[string]string{"docs/b.md": "# B\n", "docs/c.md": "# C\n"})
	documents := []doccoverage.Document{{ID: "above", Path: "docs/above.md"}, {ID: "b", Path: "docs/b.md", Parent: "above"}, {ID: "c", Path: "docs/c.md", Parent: "above"}}
	ask := &asker{reply: `{"contradictions": []}`}
	c := checker(t, repo, ask, documents)
	c.Asker = startingAsker{asker: ask, pause: runstate.PauseOf(pause.store()), after: func(started int) {
		if started == 1 {
			pause.place()
		}
	}}
	if checks, err := c.CheckLanding(context.Background(), landing); budget.PausedBy(err) == nil || len(checks) != 1 || len(ask.asked) != 1 {
		t.Fatalf("CheckLanding() = %+v, %v, asked %d; want one question and then the pause", checks, err, len(ask.asked))
	}
	pause.lift()
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 || checks[0].DocumentID != "c" || len(ask.asked) != 2 {
		t.Fatalf("CheckLanding() once lifted = %+v, %v, asked %d; want only the question left", checks, err, len(ask.asked))
	}
}

// A pause placed, or its file torn, partway through the daily pass's checks or
// its writing turns stops the pass at its next call. Nothing is recorded for the
// call refused, the pass is still owed on the record, and once the pause lifts a
// process started afresh makes it that day, each document once.
func TestOrderAPausePartwayThroughTheDailyPassLeavesItOwedThatDay(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		writing bool
		stop    func(pauseSwitch)
		says    string
	}{
		"checks":                 {false, pauseSwitch.place, "the operator paused all harness activity"},
		"writing turns":          {true, pauseSwitch.place, "the operator paused all harness activity"},
		"checks, unreadable":     {false, pauseSwitch.tear, "could not be read"},
		"writing turns, unknown": {true, pauseSwitch.tear, "could not be read"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pause := pauseSwitch{t, t.TempDir()}
			repo, head, documents := manyBehind(t, 4)
			root := t.TempDir()
			open := func() *Record {
				record, err := NewRecord(root, "yoyodyne")
				if err != nil {
					t.Fatal(err)
				}
				return record
			}
			if test.writing {
				untrueAtHead(t, open(), head, documents)
			}
			ask, write := &asker{reply: `{"answer": "still true", "why": "fine"}`}, &limitWriter{free: 8, open: true}
			after := func(started int) {
				if started == 2 {
					test.stop(pause)
				}
			}
			process := func() *PassWatch {
				record, reads := open(), runstate.PauseOf(pause.store())
				return &PassWatch{Record: record, Pause: reads, Pass: func() (UpkeepPass, error) {
					pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
					pass.Asker, pass.Writer = startingAsker{ask, reads, after}, startingWriter{write, reads, after}
					pass.Record, pass.Pause = record, reads
					return pass, nil
				}}
			}
			started := func() int { return len(ask.asked) + len(write.asked) }

			watch := process()
			watch.Look(context.Background(), at)
			waitIdle(t, watch)
			if started() != 2 {
				t.Fatalf("%d call(s) started; want none after the pause came on", started())
			}
			owed, err := open().PausedPass()
			if err != nil || owed == nil || owed.Due != 2 || owed.Taken.Checks+owed.Taken.Turns != 2 || !strings.Contains(owed.Paused, test.says) {
				t.Fatalf("PausedPass() = %+v, %v; want two documents still due and why", owed, err)
			}
			watch.Look(context.Background(), at.Add(time.Hour))
			watch = process()
			watch.Look(context.Background(), at.Add(2*time.Hour))
			waitIdle(t, watch)
			if started() != 2 {
				t.Fatalf("%d call(s) started while the pause stood", started())
			}

			pause.lift()
			watch.Look(context.Background(), at.Add(3*time.Hour))
			waitIdle(t, watch)
			if started() != 4 {
				t.Fatalf("%d call(s) started; want the two documents left taken once the pause lifted", started())
			}
			if owed, err := open().PausedPass(); err != nil || owed != nil {
				t.Fatalf("PausedPass() = %+v, %v; want nothing owed", owed, err)
			}
			watch.mu.Lock()
			taken := watch.taken
			watch.mu.Unlock()
			if taken.Checks+taken.Turns != 2 {
				t.Fatalf("the pass made again counted %+v already taken; want the two the day had taken", taken)
			}
			again := process()
			again.Look(context.Background(), at.Add(4*time.Hour))
			waitIdle(t, again)
			if started() != 4 {
				t.Fatalf("%d call(s) started; want no second pass that day", started())
			}
		})
	}
}

// A person's own check that the pause refused is not made and leaves nothing on
// the record.
func TestAPersonsCheckRefusedForThePauseRecordsNothing(t *testing.T) {
	t.Parallel()
	pause := pauseSwitch{t, t.TempDir()}
	repo, _, documents := manyBehind(t, 1)
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	c := checker(t, repo, ask, documents)
	c.Asker = startingAsker{asker: ask, pause: runstate.PauseOf(pause.store())}
	pause.place()
	if _, err := c.CheckOne(context.Background(), "d00"); budget.PausedBy(err) == nil {
		t.Fatalf("CheckOne() error = %v, want the pause", err)
	}
	if checks, err := c.Record.List(); err != nil || len(checks) != 0 {
		t.Fatalf("checks = %+v, %v; want none", checks, err)
	}
	pause.lift()
	if _, err := c.CheckOne(context.Background(), "d00"); err != nil || len(ask.asked) != 1 {
		t.Fatalf("CheckOne() once lifted = %v, asked %d", err, len(ask.asked))
	}
}
