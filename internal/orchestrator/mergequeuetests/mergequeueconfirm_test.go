package mergequeuetests

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A pull request a run made is checked against the base and change the run's
// review recorded; one with no run behind it is listed as not checked.
func TestAMergeAuditChecksARunsPullRequestAgainstItsRecordedReview(t *testing.T) {
	t.Parallel()
	const recordedBase, recordedHead, landedOn = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222", "9999999999999999999999999999999999999999"
	reports := &testharness.KeptMergeReports{}
	auditor := testharness.FakeAuditor{
		AnsweringConfirmer: testharness.AnsweringConfirmer{Check: gitworktree.MergeCheck{FirstParent: landedOn}},
		Landings: []gitworktree.LandedPullRequest{
			{Merge: "3333333333333333333333333333333333333333", Subject: "Merge pull request #11 from a/run-branch"},
			{Merge: "4444444444444444444444444444444444444444", Subject: "Merge pull request #12 from a/operator-branch"},
		},
	}
	states := []runstate.State{{PullRequest: &runstate.PullRequest{Number: 11}, ReviewBaseCommit: recordedBase, ReviewHeadCommit: recordedHead}}
	pipeline := orchestrator.Pipeline{Reports: reports, Config: config.Config{Product: config.Product{ID: "example", RepositoryID: "example"}}}
	entries, err := pipeline.AuditLandedMerges(context.Background(), auditor, orchestrator.RunLandings(states), "origin/main", time.Time{})
	if err != nil || len(entries) != 2 {
		t.Fatalf("AuditLandedMerges() = %#v, %v", entries, err)
	}
	if entries[0].Matches || entries[0].Unchecked != "" || entries[0].Check.RecordedBase != recordedBase || entries[0].Candidate != recordedHead {
		t.Errorf("first entry = %#v, want the run's recorded base and head compared and the difference found", entries[0])
	}
	if entries[1].Unchecked == "" {
		t.Errorf("second entry = %q, want it listed as not checked", entries[1].Says())
	}
	if len(reports.Kept) != 1 || reports.Kept[0].Severity != report.SeverityCritical || !strings.Contains(reports.Kept[0].Message, "pull request 11") {
		t.Errorf("reports = %#v, want one critical report naming pull request 11", reports.Kept)
	}
}

// After a run's own pull request lands, ConfirmRun files the same report.
func TestAnAfterTheFactRunLandingFilesOneCriticalReportWhenItDiffers(t *testing.T) {
	t.Parallel()
	state := runstate.State{WorkItemID: "item-1", ReviewBaseCommit: "1111111111111111111111111111111111111111", ReviewHeadCommit: "2222222222222222222222222222222222222222"}
	for _, landedOn := range []string{state.ReviewBaseCommit, "9999999999999999999999999999999999999999"} {
		reports := &testharness.KeptMergeReports{}
		reporter := orchestrator.LandingReporter{Reports: reports, ProductID: "example", RepositoryID: "example"}
		reporter.ConfirmRun(context.Background(), testharness.AnsweringConfirmer{Check: gitworktree.MergeCheck{FirstParent: landedOn}}, state, 5, "3333333333333333333333333333333333333333")
		wantReports := 0
		if landedOn != state.ReviewBaseCommit {
			wantReports = 1
		}
		if len(reports.Kept) != wantReports {
			t.Errorf("landed on %s: %d reports, want %d", landedOn, len(reports.Kept), wantReports)
		}
	}
	// Worktrees that cannot check a merge, or a run with no recorded review,
	// leave the landing alone.
	reports := &testharness.KeptMergeReports{}
	orchestrator.LandingReporter{Reports: reports}.ConfirmRun(context.Background(), struct{}{}, state, 5, "3333333333333333333333333333333333333333")
	orchestrator.LandingReporter{Reports: reports}.ConfirmRun(context.Background(), testharness.AnsweringConfirmer{}, runstate.State{}, 5, "3333333333333333333333333333333333333333")
	if len(reports.Kept) != 0 {
		t.Errorf("reports = %#v, want none", reports.Kept)
	}
}
