package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The change requests an earlier build judged outside are read from the epics'
// progress with whether the Lead Product Manager handled the question about each.
// One given to its repair is named no more, and her question is then over.
func TestEarlierChangeRequestsAreAnsweredOnlyByHerHandling(t *testing.T) {
	t.Parallel()
	cfg := answeringConfig()
	product, root, at := cfg.Product.ID, t.TempDir(), time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	const member, answeredQuestion, openQuestion = "yoyodyne-ep.1", "report-0123456789abcdef0123456789abcdef", "report-0123456789abcdef0123456789abcde0"
	operator, err := epicscope.ForOperator(root, product)
	if err != nil {
		t.Fatal(err)
	}
	started, err := operator.Start(epicscope.Naming{Epic: "yoyodyne-ep", From: "terminal", Description: "Do it.", Members: []string{member}}, at)
	if err != nil {
		t.Fatal(err)
	}
	reports, err := runstate.NewReportStore(root, product)
	if err != nil {
		t.Fatal(err)
	}
	parts := components{config: cfg, stateRoot: root, reports: reports}
	requests := epicChangeRequestsFrom(parts)
	if answered, unanswered, err := requests.Asked(t.Context(), member, 7); err != nil || len(answered)+len(unanswered) != 0 {
		t.Fatalf("with nothing kept: %v, %v, %v", answered, unanswered, err)
	}
	store, err := parts.epicProgress()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Begin(epicprogress.Of(started.Epic)); err != nil {
		t.Fatal(err)
	}
	judged := func(id string, answer epicprogress.Answer, question string, pullRequest int) epicprogress.Comment {
		return epicprogress.Comment{ID: id, Became: "judged", At: at, Member: member, PullRequest: pullRequest, Judgment: "judgment-" + id, Question: question,
			Outcome: &epicprogress.Outcome{At: at, Answer: answer, Why: "because of the text", Session: "session-1"}}
	}
	path := filepath.Join(home.ProductDirectory(root, string(product)), "epic-progress.json")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var progress epicprogress.Progress
	if err := json.Unmarshal(content, &progress); err != nil {
		t.Fatal(err)
	}
	progress.Entries[0].Comments = []epicprogress.Comment{
		judged("review-1", epicprogress.AnswerOutside, answeredQuestion, 7), judged("review-2", epicprogress.AnswerCannotTell, openQuestion, 7),
		judged("review-3", epicprogress.AnswerOutside, "", 7), judged("review-4", epicprogress.AnswerInside, "", 7), judged("review-5", epicprogress.AnswerOutside, "", 8),
		{ID: "review-6", Became: "read", At: at, Member: member, PullRequest: 7, Judgment: "judgment-6"},
	}
	if content, err = json.Marshal(progress); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{answeredQuestion, openQuestion} {
		if err := reports.Append(report.Report{SchemaVersion: report.SchemaVersion, ID: id, Role: report.HarnessReporter, RunID: "epic-comment:judgment", WorkItemID: member, ProductID: product,
			RepositoryID: "yoyodyne", Severity: report.SeverityWarning, For: domain.RoleProductManager, Message: "A question about scope", RecordedAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	if err := reports.Handle(report.Handling{SchemaVersion: report.HandlingSchemaVersion, ReportID: answeredQuestion, Role: domain.RoleProductManager, RunID: "chat-1", ProductID: product,
		RepositoryID: "yoyodyne", Reason: "the epic is delivered without it", RecordedAt: at}); err != nil {
		t.Fatal(err)
	}

	wants := func(unanswered ...string) {
		t.Helper()
		answered, still, err := requests.Asked(t.Context(), member, 7)
		if err != nil || !slices.Equal(answered, []string{"review-1"}) || !slices.Equal(still, unanswered) {
			t.Fatalf("answered %v, unanswered %v, %v; want review-1 and %v", answered, still, err, unanswered)
		}
	}
	wants("review-2", "review-3")
	if over, err := store.AnsweredByRereading(); err != nil || len(over) != 0 {
		t.Fatalf("questions over = %v, %v; want none before a repair", over, err)
	}
	// What was left unrepaired stays so with epic mode off.
	if _, err := operator.TurnOff(); err != nil {
		t.Fatal(err)
	}
	wants("review-2", "review-3")
	for range 2 {
		if err := requests.ToRepair(t.Context(), member, 7, []string{"review-2", "review-3"}); err != nil {
			t.Fatal(err)
		}
		wants()
	}
	if over, err := store.AnsweredByRereading(); err != nil || len(over) != 1 || !strings.Contains(over[openQuestion], "went to the ordinary repair") {
		t.Fatalf("questions over = %v, %v; want the one she had not answered", over, err)
	}
	// With epic mode off, a file that cannot be read holds no repair up.
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if answered, unanswered, err := requests.Asked(t.Context(), member, 7); err != nil || len(answered)+len(unanswered) != 0 {
		t.Fatalf("unreadable with epic mode off: %v, %v, %v", answered, unanswered, err)
	}
}
