package doccheck

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// refusingLander is the pipeline refusing to start the weekly header landing
// until it is let.
type refusingLander struct {
	lander
	refused error
}

func (l *refusingLander) LandDocumentHeaders(ctx context.Context, landing runstate.HeaderLanding) (runstate.State, bool, error) {
	if l.refused != nil {
		return runstate.State{}, false, l.refused
	}
	return l.lander.LandDocumentHeaders(ctx, landing)
}

// lookToTheEnd is one look of a supervisor just started, waited for until the
// pass it started has ended.
func lookToTheEnd(t *testing.T, ctx context.Context, record *Record, now time.Time, pass func() (UpkeepPass, error)) {
	t.Helper()
	watch := &PassWatch{Record: record, Pass: pass}
	watch.Look(ctx, now)
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		watch.mu.Lock()
		running := watch.running
		watch.mu.Unlock()
		if !running {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the pass did not end")
		}
	}
}

func standingRefusals(t *testing.T, record *Record) (starts, landings []PassStart) {
	t.Helper()
	starts, err := record.RefusedStarts()
	if err != nil {
		t.Fatal(err)
	}
	if landings, err = record.RefusedLandings(); err != nil {
		t.Fatal(err)
	}
	return starts, landings
}

// Each try the scheduled pass is refused is kept across restarts of the
// supervisor, and the first pass that starts ends the count. A pass that is
// never refused writes nothing.
func TestTriesToStartThePassAreCountedUntilOneStarts(t *testing.T) {
	t.Parallel()
	repo, documents, _, _, record := headerFixture(t)
	monday := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	land := &lander{ending: runstate.State{Status: runstate.StatusSucceeded, Integration: &runstate.Integration{TargetBranch: "main"}}}
	unread := errors.New("the documents could not be read:\nno such folder")
	look := func(ctx context.Context, now time.Time, refused error) {
		t.Helper()
		lookToTheEnd(t, ctx, record, now, func() (UpkeepPass, error) {
			pass := headerPass(t, repo, documents, record, monday, land, now)
			if refused != nil {
				pass.Documents = func() ([]doccoverage.Document, error) { return nil, refused }
			}
			return pass, nil
		})
	}

	stopping, cancel := context.WithCancel(context.Background())
	cancel()
	look(stopping, at, unread)
	if got, _ := standingRefusals(t, record); len(got) != 0 {
		t.Fatalf("a supervisor stopping recorded %+v", got)
	}
	look(context.Background(), at, unread)
	look(context.Background(), at.Add(time.Hour), unread)
	got, landings := standingRefusals(t, record)
	if len(got) != 2 || !got[0].At.Equal(at) || !strings.Contains(got[1].Refused, "could not be read: no such folder") || len(landings) != 0 {
		t.Fatalf("refused = %+v and landings %+v, want both tries, the first at %s, and no landing", got, landings, at)
	}
	if checks, err := record.List(); err != nil || len(checks) != 3 {
		t.Fatalf("checks = %d, %v; want the lines about starts left out", len(checks), err)
	}
	look(context.Background(), at.Add(2*time.Hour), nil)
	if got, _ := standingRefusals(t, record); len(got) != 0 {
		t.Fatalf("after a pass that started, refused = %+v", got)
	}
}

// A weekly header landing refused for any reason never stops the pass: the
// checks and the writing turns due that day are made. The refusal is recorded
// and counted, the next pass tries the landing again, and the first pass whose
// landing is not refused ends the count.
func TestARefusedHeaderLandingLeavesTheDaysChecksAndWritingTurnsMade(t *testing.T) {
	t.Parallel()
	repo, documents, _, _, record := headerFixture(t)
	repo.commit(map[string]string{"internal/queue/order.go": "three\n", "docs/designs/queue.md": "# The queue\n", "docs/designs/slots.md": "# Slots\n", "docs/designs/never.md": "# Never\n"})
	monday := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	land := &refusingLander{lander: lander{ending: runstate.State{Status: runstate.StatusSucceeded, Integration: &runstate.Integration{TargetBranch: "main"}}},
		refused: errors.New("the primary checkout has uncommitted changes")}
	write := &writer{free: 8, answer: wroteRevision()}
	look := func(now time.Time) {
		t.Helper()
		lookToTheEnd(t, context.Background(), record, now, func() (UpkeepPass, error) {
			pass := headerPass(t, repo, documents, record, monday, &land.lander, now)
			pass.Headers, pass.Writer = land, write
			return pass, nil
		})
	}

	look(at)
	checked := map[string]bool{}
	checks, err := record.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range checks {
		if check.Scheduled && !check.Writing {
			checked[check.DocumentID] = true
		}
	}
	if !checked["queue"] || !checked["never"] {
		t.Fatalf("checked %v, want both documents whose code changed", checked)
	}
	if len(write.asked) != 1 || write.asked[0].Document.ID != "slots" {
		t.Fatalf("writing turns = %+v, want one on the document found untrue", write.asked)
	}
	starts, landings := standingRefusals(t, record)
	if len(starts) != 0 || len(landings) != 1 || !strings.Contains(landings[0].LandingRefused, "uncommitted changes") {
		t.Fatalf("starts %+v and landings %+v, want the landing alone refused, with why", starts, landings)
	}

	look(at.Add(PassEvery))
	if starts, landings := standingRefusals(t, record); len(starts) != 0 || len(landings) != 2 || !landings[0].At.Equal(at) {
		t.Fatalf("starts %+v and landings %+v, want two landings refused in a row", starts, landings)
	}
	// A try refused before it reaches its landing says nothing about it.
	if err := record.AppendPassStart(at.Add(PassEvery+time.Hour), errors.New("the documents could not be read"), nil); err != nil {
		t.Fatal(err)
	}
	if starts, landings := standingRefusals(t, record); len(starts) != 1 || len(landings) != 2 {
		t.Fatalf("starts %+v and landings %+v, want each counted apart", starts, landings)
	}

	land.refused = nil
	look(at.Add(2 * PassEvery))
	if len(land.asked) != 1 {
		t.Fatalf("landings made = %d, want the next pass to make it", len(land.asked))
	}
	if starts, landings := standingRefusals(t, record); len(starts) != 0 || len(landings) != 0 {
		t.Fatalf("after a landing, starts %+v and landings %+v", starts, landings)
	}
}

// Where the project's settings mean no landing is made, the pass says so once
// for the week, with why, and a run left in flight from before is not
// continued. A landing is made that same week once the settings change.
func TestALandingTheSettingsLeaveOutIsRecordedAsNotMade(t *testing.T) {
	t.Parallel()
	repo, documents, _, _, record := headerFixture(t)
	monday := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	before := runstate.HeaderLanding{Week: monday.AddDate(0, 0, -7)}
	land := &lander{notMade: "the project does not integrate automatically",
		ending: runstate.State{Status: runstate.StatusSucceeded, Integration: &runstate.Integration{TargetBranch: "main"}},
		runs:   map[string]runstate.State{before.RunID(): {RunID: before.RunID(), Status: runstate.StatusRunning, Headers: &before}}}
	if err := record.AppendHeader(HeaderRecord{Week: before.Week, At: at.AddDate(0, 0, -7), RunID: before.RunID(), Outcome: HeaderStarted}); err != nil {
		t.Fatal(err)
	}
	for day := range 2 {
		result, err := headerPass(t, repo, documents, record, monday, land, at.Add(time.Duration(day)*PassEvery)).Run(context.Background())
		if err != nil || result.Headers.Refused != nil || result.Headers.NotMade != land.notMade {
			t.Fatalf("headers = %+v, %v; want a landing not made and no refusal", result.Headers, err)
		}
	}
	lines, err := record.Headers()
	if err != nil || len(lines) != 2 || lines[1].Outcome != HeaderNotMade || lines[1].Reason != land.notMade || len(land.asked) != 0 {
		t.Fatalf("lines = %+v, %v, asked %d; want one line saying it was not made", lines, err, len(land.asked))
	}
	land.notMade = ""
	land.runs[before.RunID()] = runstate.State{RunID: before.RunID(), Status: runstate.StatusSucceeded, Headers: &before, Integration: &runstate.Integration{TargetBranch: "main"}}
	result, err := headerPass(t, repo, documents, record, monday, land, at.Add(2*PassEvery)).Run(context.Background())
	if err != nil || !result.Headers.Started {
		t.Fatalf("headers = %+v, %v; want the landing made once the settings allow it", result.Headers, err)
	}
}
