package epicjoin

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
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

func TestAFindingJudgedInsideJoinsAndMayStart(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.items = append(b.items, beads.WorkItem{ID: member, Title: "Make retries bounded", Description: "Every retry loop stops.", Status: "open"})
	from := b.admit(finding)
	if b.starts(finding) {
		t.Fatal("the finding starts before it is judged")
	}
	b.round()
	b.wants(finding, epicprogress.AnswerInside, true)
	joined := b.entry().Joined[0]
	if joined.From != epicprogress.FromFinding(from) || joined.Reason() != "because of the text" || joined.Session != "session-1" {
		t.Errorf("it joined as %+v", joined)
	}
	request := b.requests[0]
	// The session judging it is given the epic, each member's text and the report,
	// and is a fresh one: it is neither the finder's nor the Lead Product Manager's.
	for _, want := range []string{"as it read when named", "Every retry loop stops.", "the member's retry loop never gives up", from, "Text of " + finding} {
		if !strings.Contains(request.Prompt, want) {
			t.Errorf("the judging session is not given %q:\n%s", want, request.Prompt)
		}
	}
	if request.System != findingSystem || !strings.Contains(request.System, "You did not find the finding, you did not write it") {
		t.Errorf("the judging session is told %q", request.System)
	}
	if len(b.findingQuestions()) != 0 || len(b.questions()) != 0 {
		t.Errorf("a finding that joined asks somebody: %+v %+v", b.findingQuestions(), b.questions())
	}
	if _, late, found := b.entry().MemberText(b.recordEpic(), member); !found || !late {
		t.Error("the member's text was not copied, late, for the judgment")
	}
}

func TestAFindingThatWaitsOnOpenWorkOutsideDoesNotJoin(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.admit(finding)
	b.edit(finding, func(item *beads.WorkItem) {
		item.Dependencies = []beads.Dependency{{ID: "yoyodyne-outside", Type: beads.BlocksDependency}, {ID: "yoyodyne-finished", Type: beads.BlocksDependency}}
	})
	b.items = append(b.items, beads.WorkItem{ID: "yoyodyne-outside", Status: "open"}, beads.WorkItem{ID: "yoyodyne-finished", Status: "closed"})
	b.round()
	asked := b.wants(finding, epicprogress.AnswerOutside, false)
	if len(b.requests) != 0 || strings.Join(asked.Outcome.Blocking, " ") != "yoyodyne-outside" {
		t.Fatalf("made %d calls and kept it as %+v", len(b.requests), asked.Outcome)
	}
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
