package epicjoin

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// A finding admitted while epic mode is on: docs/designs/epic-mode-design.md,
// section 5, "A finding admitted while epic mode is on".

const finding = "yoyodyne-found"

// admit is the Lead Product Manager admitting a finding from a report a developer
// filed, naming the epic, as the creating action records it.
func (b *bench) admit(id string) string {
	b.t.Helper()
	reportID, err := report.NewID()
	b.must(err)
	b.must(b.reports().Append(report.Report{SchemaVersion: report.SchemaVersion, ID: reportID, Role: domain.RoleDeveloper, RunID: "run-found",
		ProductID: product, RepositoryID: "yoyodyne", Severity: report.SeverityWarning, Message: "the member's retry loop never gives up", RecordedAt: b.now}))
	b.item(id, "Admitted to the backlog by the Lead Product Manager in conversation chat-0a1b, after turn 7.")
	store, err := b.store()
	b.must(err)
	b.must(store.AdmitFinding(epic, id, reportID, epicprogress.TextDigest(b.read(id))))
	return reportID
}

// recordEpic is the epic as the operator's record holds it.
func (b *bench) recordEpic() epicscope.Epic {
	b.t.Helper()
	record, err := epicscope.Read(b.root, product)
	b.must(err)
	named, _ := record.Named(epic)
	return named
}

// findingQuestions is each question the harness put to the operator about a
// finding.
func (b *bench) findingQuestions() []report.Report {
	b.t.Helper()
	listed, err := b.reports().List()
	b.must(err)
	var questions []report.Report
	for _, reported := range listed {
		if strings.HasPrefix(reported.RunID, report.FindingOperatorQuestionRun) {
			questions = append(questions, reported)
		}
	}
	return questions
}

// Only the item the admitting act creates is recorded, only while epic mode is on
// and the epic it names is open, and never one already in an epic.
func TestAFindingIsRecordedOnlyForAnOpenEpicWhileEpicModeIsOn(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	store, err := b.store()
	b.must(err)
	reportID, err := report.NewID()
	b.must(err)
	if err := store.MayAdmitFinding("yoyodyne-other"); err == nil {
		t.Error("an epic never named may be named by a finding")
	}
	if err := store.AdmitFinding(epic, member, reportID, "digest"); err == nil {
		t.Error("a member was recorded as a finding")
	}
	b.must(store.MayAdmitFinding(epic))
	_, err = b.operator().End(epic, "done with it", b.now)
	b.must(err)
	if err := store.MayAdmitFinding(epic); err == nil {
		t.Error("an ended epic may be named by a finding")
	}
	b.now = b.now.Add(time.Hour)
	_, err = b.operator().TurnOff()
	b.must(err)
	if err := store.AdmitFinding(epic, finding, reportID, "digest"); err == nil {
		t.Error("a finding was recorded with epic mode off")
	}
}
