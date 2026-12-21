package orchestrator

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// A stuck publication of a run that has a record is listed from that record,
// and building the docket writes it to neither the docket's lines nor its
// decisions.
func TestAStuckPublicationIsListedFromItsRecordAndWrittenToNeitherLog(t *testing.T) {
	t.Parallel()

	docket := newStoreDocket(t)
	docketer := docketerOver([]runstate.State{publishedState(3 * time.Hour)}, docket)
	for build := 1; build <= 2; build++ {
		built, err := docketer.Build()
		if err != nil {
			t.Fatalf("build %d: Build() error = %v", build, err)
		}
		if built.Added != 0 || len(built.Entries) != 1 {
			t.Fatalf("build %d = %#v, want the publication listed and nothing written", build, built)
		}
		entry := built.Entries[0]
		if entry.Class != triage.ClassPublication || entry.Key != triage.PublicationKey(docketedRunID, 42) {
			t.Fatalf("build %d listed %#v, want the run's publication", build, entry)
		}
	}
	assertNeitherLogWritten(t, docket)
}

// A merge disagreement the sweep finds is listed from the run's record once the
// sweep writes it there, the sweep reports it as listed, and neither the sweep
// nor a build of the docket writes it to either log.
func TestAMergeDisagreementIsListedFromItsRecordAndWrittenToNeitherLog(t *testing.T) {
	t.Parallel()

	fixture := newDisagreementFixture(t)
	fixture.forgetMerge(t)
	findings := fixture.sweep(t)
	if len(findings) != 1 || !findings[0].Recorded || !findings[0].Docketed || findings[0].Failure != "" {
		t.Fatalf("findings = %#v, want the disagreement recorded and reported as listed", findings)
	}
	if _, err := fixture.docketer.Build(); err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	entries := fixture.entries(t)
	if len(entries) != 1 || entries[0].Key != triage.DisagreementKey(pipelineRunID, findings[0].Number) ||
		entries[0].Publication == nil || entries[0].Publication.Disagreement == nil {
		t.Fatalf("docket = %#v, want the disagreement listed from the run's record", entries)
	}
	lines, err := fixture.docket.Lines()
	if err != nil || len(lines) != 0 {
		t.Fatalf("docket lines = %#v, error = %v; want none written", lines, err)
	}
	decisions, err := fixture.docket.Closures()
	if err != nil || len(decisions) != 0 {
		t.Fatalf("docket decisions = %#v, error = %v; want none written", decisions, err)
	}
}

// Lines an earlier build wrote for a stuck publication and for a merge
// disagreement are still read where no run record carries them, and nothing
// rewrites or deletes either log.
func TestPublicationLinesWrittenBeforeAreStillRead(t *testing.T) {
	t.Parallel()

	docket := newStoreDocket(t)
	docketer := docketerOver(nil, docket)
	// The runs the lines are about have no record in the store.
	stuck := publishedState(3 * time.Hour)
	stuck.RunID = "run-11111111111111111111111111111111"
	stuckLine, err := docketer.publicationEntry(stuck, docketedNow)
	if err != nil {
		t.Fatalf("publicationEntry() error = %v", err)
	}
	disagreed := publishedState(3 * time.Hour)
	disagreed.RunID = "run-22222222222222222222222222222222"
	disagreed.MergeDisagreement = &runstate.MergeDisagreement{
		FoundAt: docketedNow.Add(-time.Hour), TargetBranch: "main", Commit: disagreed.PullRequest.HeadCommit,
		Cause: runstate.MergeCauseUncertain, Detail: "main does not carry the run's commit", PullRequest: 42,
	}
	disagreedLine, err := docketer.disagreementEntry(disagreed, docketedNow)
	if err != nil {
		t.Fatalf("disagreementEntry() error = %v", err)
	}
	docket.RecordLine(stuckLine)
	docket.RecordLine(disagreedLine)

	built, err := docketer.Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	listed := map[string]bool{}
	for _, entry := range built.Entries {
		listed[entry.Key] = true
	}
	if !listed[stuckLine.Key] || !listed[disagreedLine.Key] || built.Added != 0 {
		t.Fatalf("build = %#v, want both earlier lines listed and nothing added", built)
	}
	if lines := publicationLines(t, docket); len(lines) != 2 {
		t.Fatalf("publication lines = %#v, want the two earlier lines kept", lines)
	}
}

// assertNeitherLogWritten fails the test where the docket holds any line or any
// decision.
func assertNeitherLogWritten(t *testing.T, docket *storeDocket) {
	t.Helper()
	lines, err := docket.Lines()
	if err != nil || len(lines) != 0 {
		t.Fatalf("docket lines = %#v, error = %v; want none written", lines, err)
	}
	if decisions := docket.Decisions(); len(decisions) != 0 {
		t.Fatalf("docket decisions = %#v, want none written", decisions)
	}
}
