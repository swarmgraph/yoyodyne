package runstate

// A stop the run record keeps is listed from the record, and its old line is
// read only for what the record cannot say
// (docs/designs/stopped-runs-decisions.md, section 7).

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// disagreeingLine is a line for the run's current stop whose account of it
// differs from the record's in every part the record keeps.
func disagreeingLine(t *testing.T, run *listedRun, at time.Time) triage.Entry {
	t.Helper()
	entry := testDocketEntry(run.state.RunID, run.state.WorkItemID)
	entry.WorkItemTitle = listedRunTitle
	entry.RecordedAt = at
	entry.Blocker = "the line's blocker, which the record does not say"
	entry.Summary = "the line's review summary"
	entry.Check = &triage.Check{Command: "make line-only", ExitCode: 9, Output: "the line's output"}
	entry.Findings = []triage.Finding{{Severity: "blocking", Message: "the line's finding"}}
	if _, err := run.docket.RecordOnce(entry); err != nil {
		t.Fatalf("RecordOnce() error = %v", err)
	}
	return entry
}

func carriesTheLinesAccount(entry triage.Entry) bool {
	if strings.Contains(entry.Blocker+entry.Failure+entry.Summary, "the line's") {
		return true
	}
	if entry.Check != nil && entry.Check.Command == "make line-only" {
		return true
	}
	for _, finding := range entry.Findings {
		if finding.Message == "the line's finding" {
			return true
		}
	}
	return false
}

// A stop whose line says something else of its failure, check and findings
// than the record does is listed with the record's, at the line's time and with
// the line's counters, whether it is the stop the run is stopped on now or an
// earlier one.
func TestAStopWhoseLineDisagreesWithItsRecordIsListedFromTheRecord(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	first := run.state.StartedAt.Add(time.Hour)
	stopped := stopAt(run.state, first, StopChecks)
	stopped.CheckFailure = &CheckFailure{Command: "make test", ExitCode: 2, Output: "FAIL the record's test"}
	if err := run.runs.Save(stopped); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	run.state = reload(t, run.runs, run.state.RunID)
	line := disagreeingLine(t, run, first.Add(time.Minute))

	stops := stopsOf(run.list(t, first.Add(time.Hour)), run.state.RunID)
	if len(stops) != 1 {
		t.Fatalf("listed %d stops, want one: %+v", len(stops), stops)
	}
	current := stops[0]
	if carriesTheLinesAccount(current) || current.Blocker != run.state.Blocker ||
		current.Check == nil || current.Check.Command != "make test" {
		t.Fatalf("current = %+v, want the record's blocker and check, and nothing of the line's account", current)
	}
	if !current.RecordedAt.Equal(line.RecordedAt) || current.Counters != line.Counters || current.CountersProblem != "" {
		t.Fatalf("current = %+v, want the line's time and counters", current)
	}

	run.resume(t)
	second := first.Add(3 * time.Hour)
	run.stop(t, second, StopReviewBudget)
	stops = stopsOf(run.list(t, second.Add(time.Minute)), run.state.RunID)
	if len(stops) != 2 {
		t.Fatalf("listed %d stops, want two: %+v", len(stops), stops)
	}
	earlier := stops[1]
	if earlier.Stop == nil || !earlier.Stop.StoppedAt.Equal(first) || carriesTheLinesAccount(earlier) ||
		earlier.Check == nil || earlier.Check.Command != "make test" || !earlier.RecordedAt.Equal(line.RecordedAt) {
		t.Fatalf("earlier = %+v, want the first stop with what it kept and the line's time", earlier)
	}
}

// A decision in the docket's decision log settles a stop whose run record
// carries none, and is not read once the record carries one for that stop.
func TestAnOldDecisionSettlesAStopOnlyWhereTheRecordHasNone(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	stopped := run.state.StartedAt.Add(time.Hour)
	run.stop(t, stopped, StopChecks)
	run.line(t, stopped.Add(time.Minute))
	run.decide(t, TriageDecisionRescope, stopped.Add(2*time.Minute), "the development manager in conversation chat-1", nil)

	now := stopped.Add(time.Hour)
	stops := stopsOf(run.list(t, now), run.state.RunID)
	if len(stops) != 1 || stops[0].Closed == nil || stops[0].Closed.Decision != TriageDecisionRescope {
		t.Fatalf("stops = %+v, want the stop settled by the log's decision", stops)
	}

	closeByHarness(t, run, triage.ResumedDecision, stopped.Add(10*time.Minute))
	stops = stopsOf(run.list(t, now), run.state.RunID)
	if len(stops) != 1 || stops[0].Closed == nil || stops[0].Closed.Decision != triage.ResumedDecision {
		t.Fatalf("stops = %+v, want the record's closure standing over the log's decision", stops)
	}
}

// Listing reads the two old logs and changes neither of them.
func TestListingLeavesBothOldLogsAsTheyWere(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	stopped := run.state.StartedAt.Add(time.Hour)
	run.stop(t, stopped, StopChecks)
	disagreeingLine(t, run, stopped.Add(time.Minute))
	run.decide(t, TriageDecisionWait, stopped.Add(2*time.Minute), "the development manager in conversation chat-1", func(wait *triage.Closure) {
		wait.RevisitAfter = stopped.Add(72 * time.Hour)
	})
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile(%s) error = %v", path, err)
		}
		return data
	}
	lines, decisions := read(run.docket.Path()), read(run.docket.ClosurePath())
	for range 2 {
		run.list(t, stopped.Add(time.Hour))
	}
	if !bytes.Equal(lines, read(run.docket.Path())) || !bytes.Equal(decisions, read(run.docket.ClosurePath())) {
		t.Fatal("listing changed the bytes of an old log")
	}
}
