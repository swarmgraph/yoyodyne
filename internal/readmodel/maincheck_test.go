package readmodel

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type mainCheckRecord struct {
	runs []runstate.MainCheckRun
	err  error
}

func (r mainCheckRecord) List() ([]runstate.MainCheckRun, error) { return r.runs, r.err }

func mainRun(at time.Time, commit string, outcome runstate.MainCheckOutcome, failing ...string) runstate.MainCheckRun {
	check := runstate.MainCheckResult{Command: "make race", Outcome: outcome, FailingTests: failing}
	return runstate.MainCheckRun{Branch: "main", Commit: commit, StartedAt: at, EndedAt: at, Outcome: outcome, Checks: []runstate.MainCheckResult{check}}
}

func TestStatusSaysWhenMainLastPassedItsChecks(t *testing.T) {
	at := time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC)
	passed := mainRun(at, strings.Repeat("a", 40), runstate.MainCheckPassed)

	checks, _, problem := ReadMainChecks(mainCheckRecord{runs: []runstate.MainCheckRun{passed}})
	said := Standing{MainChecks: checks, MainChecksProblem: problem}.RenderMainChecks()
	if !strings.Contains(said, "Checks on main, on this machine: last passed on main at aaaaaaaaaaaa, in the run started at "+runstate.LocalStamp(at)) {
		t.Fatalf("status says:\n%s", said)
	}
	if strings.Contains(said, "LATEST RUN") {
		t.Fatalf("a passing latest run is said twice:\n%s", said)
	}

	failed := mainRun(at.Add(4*time.Hour), strings.Repeat("b", 40), runstate.MainCheckFailed, "TestQueue")
	checks, _, problem = ReadMainChecks(mainCheckRecord{runs: []runstate.MainCheckRun{passed, failed}})
	said = Standing{MainChecks: checks, MainChecksProblem: problem}.RenderMainChecks()
	for _, want := range []string{"last passed on main at aaaaaaaaaaaa", "LATEST RUN FAILED on bbbbbbbbbbbb", "make race (TestQueue)"} {
		if !strings.Contains(said, want) {
			t.Fatalf("status does not say %q:\n%s", want, said)
		}
	}
}

func TestStatusSaysNothingAboutMainChecksThatNeverRan(t *testing.T) {
	checks, _, problem := ReadMainChecks(mainCheckRecord{})
	if said := (Standing{MainChecks: checks, MainChecksProblem: problem}).RenderMainChecks(); said != "" {
		t.Fatalf("status says %q for a product that never ran its checks on main", said)
	}
	checks, _, problem = ReadMainChecks(mainCheckRecord{err: errors.New("disk on fire")})
	if said := (Standing{MainChecks: checks, MainChecksProblem: problem}).RenderMainChecks(); !strings.Contains(said, "could not be read") {
		t.Fatalf("an unreadable record reads as %q", said)
	}
}

func TestStatusSaysWhichTestsPassedOnlyWhenRunOnceMore(t *testing.T) {
	at := time.Date(2026, 11, 19, 12, 42, 0, 0, time.UTC)
	clean := mainRun(at.Add(-4*time.Hour), strings.Repeat("a", 40), runstate.MainCheckPassed)
	passed := mainRun(at, strings.Repeat("c", 40), runstate.MainCheckPassed)
	passed.Checks[0].FirstRun = &runstate.MainCheckFirstRun{Took: 20 * time.Minute, FailingTests: []string{"TestQueue"}}
	checks, _, problem := ReadMainChecks(mainCheckRecord{runs: []runstate.MainCheckRun{clean, passed}})
	said := Standing{MainChecks: checks, MainChecksProblem: problem}.RenderMainChecks()
	for _, want := range []string{"last passed on main at aaaaaaaaaaaa", "on cccccccccccc at", "not counted as a clean run", "fail under load: make race (TestQueue)"} {
		if !strings.Contains(said, want) {
			t.Fatalf("status does not say %q:\n%s", want, said)
		}
	}

	// With no run that passed first time, nothing reads as clean.
	checks, _, problem = ReadMainChecks(mainCheckRecord{runs: []runstate.MainCheckRun{passed}})
	said = Standing{MainChecks: checks, MainChecksProblem: problem}.RenderMainChecks()
	if !strings.Contains(said, "no run has passed on its first try yet") || strings.Contains(said, "last passed on main at cccccccccccc") {
		t.Fatalf("a second-try pass alone reads as a clean run:\n%s", said)
	}
}

// Each source in use has its own line naming it, and a later run that could
// not run does not hide the failure before it.
func TestStatusSaysEachSourceAndKeepsAFailureALaterRunCouldNotCover(t *testing.T) {
	at := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	here := mainRun(at, strings.Repeat("a", 40), runstate.MainCheckPassed)
	forgePassed := mainRun(at.Add(time.Hour), strings.Repeat("b", 40), runstate.MainCheckPassed)
	forgePassed.From = runstate.MainCheckFromForge
	forgeFailed := mainRun(at.Add(2*time.Hour), strings.Repeat("c", 40), runstate.MainCheckFailed, "TestQueue")
	forgeFailed.From = runstate.MainCheckFromForge
	forgeFailed.Checks[0].Command, forgeFailed.Checks[0].URL = "race", "https://github.com/o/r/actions/runs/1/job/2"
	forgeLate := mainRun(at.Add(3*time.Hour), strings.Repeat("d", 40), runstate.MainCheckCouldNotRun)
	forgeLate.From, forgeLate.Detail = runstate.MainCheckFromForge, "race was not reported within 2h0m0s"

	local, forge, problem := ReadMainChecks(mainCheckRecord{runs: []runstate.MainCheckRun{here, forgePassed, forgeFailed, forgeLate}})
	said := Standing{MainChecks: local, MainForgeChecks: forge, MainChecksProblem: problem}.RenderMainChecks()
	for _, want := range []string{
		"Checks on main, from the forge: last passed on main at bbbbbbbbbbbb",
		"LATEST RUN COULD NOT RUN on dddddddddddd",
		"LATEST RESULT FAILED on cccccccccccc",
		"race (TestQueue) https://github.com/o/r/actions/runs/1/job/2",
		"Checks on main, on this machine: last passed on main at aaaaaaaaaaaa",
	} {
		if !strings.Contains(said, want) {
			t.Fatalf("status does not say %q:\n%s", want, said)
		}
	}
	if forge.LastPassed.Commit != strings.Repeat("b", 40) || local.LastPassed.Commit != strings.Repeat("a", 40) {
		t.Fatalf("the sources' standings mixed: here %+v, forge %+v", local.LastPassed, forge.LastPassed)
	}
}
