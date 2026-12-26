package readmodel

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	unreliableTest = "TestTheWatcherSeesTheWrite"
	unreliableFile = "internal/watch/watch_test.go"
)

// rerunRun is one run whose record holds one rerun of the unreliable test,
// ended at the given moment with the given outcome.
func rerunRun(runID string, endedAt time.Time, outcome runstate.UntouchedRerunOutcome) runstate.State {
	ended := endedAt
	return runstate.State{RunID: runID, UntouchedReruns: []runstate.UntouchedRerun{{
		Stage: runstate.UntouchedRerunBeforeReview, Commit: strings.Repeat("a", 40), Command: "make test",
		Tests:     []checks.FailingTest{{Name: unreliableTest, File: unreliableFile}},
		StartedAt: endedAt.Add(-time.Minute), Outcome: outcome, EndedAt: &ended,
	}}}
}

// rerunStanding reads the standing over the given runs at the given moment.
func rerunStanding(states []runstate.State, now time.Time) Standing {
	sources := quietSources()
	sources.Now = func() time.Time { return now }
	sources.Runs = fakeRuns{recorded: states, prices: map[string]runstate.ItemPrice{}}
	return ReadStanding(context.Background(), sources)
}

func rerunProblem(standing Standing) *Problem {
	for index, problem := range standing.Problems {
		if problem.Entry.Kind == AttentionRerunPassedTest {
			return &standing.Problems[index]
		}
	}
	return nil
}

// Every rerun that passed counts once for each test it names, by name and file
// together, at the moment it ended; a rerun that failed again, or that never
// finished, does not count.
func TestEachTestIsCountedByEveryRerunThatPassed(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	states := []runstate.State{
		rerunRun("run-1", at, runstate.UntouchedRerunPassed),
		rerunRun("run-2", at.Add(time.Hour), runstate.UntouchedRerunFailed),
		rerunRun("run-3", at.Add(2*time.Hour), runstate.UntouchedRerunPassed),
		{RunID: "run-unfinished", UntouchedReruns: []runstate.UntouchedRerun{{
			Stage: runstate.UntouchedRerunBeforeReview, Commit: strings.Repeat("b", 40), Command: "make test",
			Tests: []checks.FailingTest{{Name: unreliableTest, File: unreliableFile}}, StartedAt: at.Add(3 * time.Hour),
		}}},
	}
	// The same name in another file is another test.
	other := rerunRun("run-4", at.Add(4*time.Hour), runstate.UntouchedRerunPassed)
	other.UntouchedReruns[0].Tests[0].File = "internal/other/other_test.go"
	states = append(states, other)

	tests := RerunPassedTestsOf(states, at.Add(5*time.Hour))
	if len(tests) != 2 {
		t.Fatalf("tests = %+v, want two: the name in each file", tests)
	}
	got := tests[1]
	if got.Name != unreliableTest || got.File != unreliableFile || got.Times != 2 || !got.LastAt.Equal(at.Add(2*time.Hour)) || got.LastRunID != "run-3" {
		t.Fatalf("test = %+v, want two times, the last on run-3", got)
	}
	if got.Recurring || tests[0].Recurring {
		t.Fatalf("tests = %+v, want neither recurring", tests)
	}
}

// Two times within seven days are counted on the standing and said nowhere
// else: the test is not on the attention line and not among the problems.
func TestTwoTimesAreCountedButNotShown(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	standing := rerunStanding([]runstate.State{
		rerunRun("run-1", at, runstate.UntouchedRerunPassed),
		rerunRun("run-2", at.Add(24*time.Hour), runstate.UntouchedRerunPassed),
	}, at.Add(48*time.Hour))
	if len(standing.RerunPassedTests) != 1 || standing.RerunPassedTests[0].Times != 2 || standing.RerunPassedTests[0].Recurring {
		t.Fatalf("RerunPassedTests = %+v, want the test counted twice and not recurring", standing.RerunPassedTests)
	}
	if problem := rerunProblem(standing); problem != nil {
		t.Fatalf("problems carry %+v at two times, want nothing", problem)
	}
	for _, entry := range standing.NeedsHuman {
		if entry.Kind == AttentionRerunPassedTest {
			t.Fatalf("NeedsHuman carries %+v at two times", entry)
		}
	}
}

// Three times within seven days put the test among the problems, as a slowed
// one, the development manager's, naming the test, its file, how many times,
// and the last time in local time with the zone named; and it stays there while
// each time is within seven days of the one before, past the first seven days.
func TestThreeTimesInSevenDaysAreShownAsTheDevelopmentManagers(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	states := []runstate.State{
		rerunRun("run-1", at, runstate.UntouchedRerunPassed),
		rerunRun("run-2", at.Add(2*24*time.Hour), runstate.UntouchedRerunPassed),
		rerunRun("run-3", at.Add(6*24*time.Hour), runstate.UntouchedRerunPassed),
	}
	standing := rerunStanding(states, at.Add(6*24*time.Hour+time.Hour))
	problem := rerunProblem(standing)
	if problem == nil {
		t.Fatalf("problems = %+v, want the test among them", standing.Problems)
	}
	if problem.Kind != ProblemDegraded || problem.Entry.Mover != MoverDevelopmentManager || problem.Count != 3 ||
		problem.Since == nil || !problem.Since.Equal(at) || problem.Latest == nil || !problem.Latest.Equal(at.Add(6*24*time.Hour)) {
		t.Fatalf("problem = %+v, want a slowed problem of the development manager's, three times since the first", problem)
	}
	if problem.Entry.ID != unreliableTest+" ("+unreliableFile+")" {
		t.Fatalf("id = %q, want the test and its file", problem.Entry.ID)
	}
	last := localMoment(at.Add(6 * 24 * time.Hour))
	if zone, _ := at.Add(6 * 24 * time.Hour).Local().Zone(); !strings.HasSuffix(last, zone) {
		t.Fatalf("last time %q does not name the zone %s", last, zone)
	}
	want := "the test " + unreliableTest + " in " + unreliableFile + " failed and then passed only when run again 3 times since " + localMoment(at) + ", the last at " + last
	if got := problem.Entry.What(); got != want {
		t.Fatalf("what = %q, want %q", got, want)
	}
	// A rerun that passed changes nothing for the hold on new work: no hold is
	// on the line and nothing is said to be paused.
	if standing.Paused != "" {
		t.Fatalf("Paused = %q, want nothing held by a test that passed on its rerun", standing.Paused)
	}
	for _, entry := range standing.NeedsHuman {
		if entry.Kind == AttentionHold {
			t.Fatalf("NeedsHuman carries the hold %+v beside a test that passed on its rerun", entry)
		}
	}
	rendered := standing.Render()
	for _, words := range []string{"Waiting on the development manager", want} {
		if !strings.Contains(rendered, words) {
			t.Fatalf("Render() is missing %q:\n%s", words, rendered)
		}
	}

	// A fourth time five days after the third keeps it shown past the first
	// seven days, because the spell is still going.
	states = append(states, rerunRun("run-4", at.Add(11*24*time.Hour), runstate.UntouchedRerunPassed))
	if kept := rerunProblem(rerunStanding(states, at.Add(12*24*time.Hour))); kept == nil || kept.Count != 4 {
		t.Fatalf("problem = %+v, want it kept with four times", kept)
	}
}

// Seven days without the test failing this way end the entry. A time after
// that starts a new spell, and is not shown on the strength of the old one.
func TestSevenQuietDaysEndTheEntry(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	states := []runstate.State{
		rerunRun("run-1", at, runstate.UntouchedRerunPassed),
		rerunRun("run-2", at.Add(time.Hour), runstate.UntouchedRerunPassed),
		rerunRun("run-3", at.Add(2*time.Hour), runstate.UntouchedRerunPassed),
	}
	last := at.Add(2 * time.Hour)
	if shown := rerunProblem(rerunStanding(states, last.Add(7*24*time.Hour-time.Minute))); shown == nil {
		t.Fatal("the test is not shown a minute before seven quiet days have passed")
	}
	quiet := rerunStanding(states, last.Add(7*24*time.Hour))
	if ended := rerunProblem(quiet); ended != nil {
		t.Fatalf("problem = %+v after seven quiet days, want it ended", ended)
	}
	if len(quiet.RerunPassedTests) != 1 || quiet.RerunPassedTests[0].Times != 3 || quiet.RerunPassedTests[0].Spell != 0 || quiet.RerunPassedTests[0].SpellSince != nil {
		t.Fatalf("RerunPassedTests = %+v, want the three times still counted and no spell going", quiet.RerunPassedTests)
	}

	again := append(states, rerunRun("run-4", last.Add(8*24*time.Hour), runstate.UntouchedRerunPassed))
	standing := rerunStanding(again, last.Add(8*24*time.Hour+time.Hour))
	if shown := rerunProblem(standing); shown != nil {
		t.Fatalf("problem = %+v on one time after a quiet week, want it not shown", shown)
	}
	if got := standing.RerunPassedTests[0]; got.Times != 4 || got.Spell != 1 || got.Recurring {
		t.Fatalf("test = %+v, want four times in all and a new spell of one", got)
	}
}
