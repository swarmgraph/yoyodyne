package epicjoin

import (
	"fmt"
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

func TestAFindingThatDoesNotJoinAsksTheOperatorOnceAndIsJudgedNoMore(t *testing.T) {
	t.Parallel()
	for _, answer := range []epicprogress.Answer{epicprogress.AnswerOutside, epicprogress.AnswerCannotTell} {
		t.Run(string(answer), func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			from := b.admit(finding)
			b.says(string(answer))
			b.round()
			b.wants(finding, answer, false)
			questions := b.findingQuestions()
			if len(questions) != 1 || len(b.questions()) != 0 {
				t.Fatalf("filed %+v to the operator and %+v to the Lead Product Manager", questions, b.questions())
			}
			asked := questions[0]
			for _, want := range []string{"`yoyo epic add " + epic + " " + finding + "` puts it in", "`yoyo epic remove " + epic + " " + finding + " --words \"<why>\"` keeps it out",
				from, "because of the text", "own-hold", "carries on"} {
				if !strings.Contains(asked.Message, want) {
					t.Errorf("the question does not say %q: %s", want, asked.Message)
				}
			}
			if asked.For != domain.RoleProductManager || asked.Role != report.HarnessReporter || b.entry().Pieces[0].Question != asked.ID {
				t.Errorf("the question is %+v, kept as %+v", asked, b.entry().Pieces[0])
			}
			// A restart, her handling of the question, and an edit make no second call
			// and send no second question.
			b.handles(asked.ID, false)
			b.edit(finding, func(item *beads.WorkItem) { item.Description = "wider now" })
			b.round()
			b.round()
			if len(b.requests) != 1 || len(b.findingQuestions()) != 1 || b.owed() || b.starts(finding) {
				t.Errorf("made %d calls and filed %d questions; owed: %t", len(b.requests), len(b.findingQuestions()), b.owed())
			}
		})
	}
}

// The operator's no to a finding's question keeps it out with his words: it stays
// outside, starts nothing, and no second question is filed.
func TestAFindingKeptOutByTheOperatorsNoStaysOutAndIsAskedNoMore(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.admit(finding)
	b.says(string(epicprogress.AnswerOutside))
	b.round()
	if len(b.findingQuestions()) != 1 {
		t.Fatalf("filed %d questions", len(b.findingQuestions()))
	}
	_, err := b.operator().Remove(epic, finding, "leave it out", b.now)
	b.must(err)
	named := b.recordEpic()
	if !named.TakenOut(finding) || !named.Removed[len(named.Removed)-1].KeptOut || named.Removed[len(named.Removed)-1].Words != "leave it out" {
		t.Fatalf("his answer is kept as %+v", named.Removed)
	}
	b.round()
	if b.starts(finding) || len(b.findingQuestions()) != 1 || len(b.requests) != 1 {
		t.Errorf("after his no it starts (%t), with %d questions and %d calls", b.starts(finding), len(b.findingQuestions()), len(b.requests))
	}
}

// A stop between keeping the question's identifier and filing it files that same
// question at the next round.
func TestAQuestionKeptButNotFiledIsFiledOnceAfterARestart(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.admit(finding)
	b.says("outside")
	joiner := b.joiner()
	joiner.Evidence.Reports = &fakeReports{}
	b.must(joiner.Round(t.Context()))
	kept := b.entry().Pieces[0].Question
	if kept == "" || len(b.findingQuestions()) != 0 {
		t.Fatalf("kept %q and filed %d", kept, len(b.findingQuestions()))
	}
	b.round()
	b.round()
	if questions := b.findingQuestions(); len(questions) != 1 || questions[0].ID != kept || len(b.requests) != 1 {
		t.Errorf("filed %+v after %d calls, want the kept %s once", questions, len(b.requests), kept)
	}
}

func TestAFindingOverTheLimitAsksTheOperatorWithoutACall(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	for at := range epicprogress.LeastMayJoin {
		b.split(fmt.Sprintf("yoyodyne-ep.1.%d", at+1), member)
	}
	b.round()
	calls := len(b.requests)
	b.admit(finding)
	b.round()
	b.wants(finding, epicprogress.AnswerLimit, false)
	if len(b.requests) != calls || len(b.findingQuestions()) != 1 || !strings.Contains(b.findingQuestions()[0].Message, "12 pieces have joined the epic without the operator, and 12 is the most that may") {
		t.Errorf("made %d calls past the limit and asked %+v", len(b.requests)-calls, b.findingQuestions())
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
	if questions := b.findingQuestions(); len(questions) != 1 || !strings.Contains(questions[0].Message, "`yoyo epic add "+epic+" "+finding+" yoyodyne-outside`") {
		t.Errorf("asked %+v", questions)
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
