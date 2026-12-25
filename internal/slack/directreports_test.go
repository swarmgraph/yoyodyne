package slack

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/notify"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// A report the harness marks to be sent to the operators directly that names no
// work item is posted in the channel, in a thread of its own shown at the top of
// the channel, and said to each operator directly once with that post. A restart
// says neither again, and once he answers, the answer and who gave it are said
// in the same thread and to nobody directly.
func TestAMarkedReportNamingNoItemIsPostedAndSentOnceAcrossARestart(t *testing.T) {
	t.Parallel()

	harness := newTestHarness(t, time.Time{})
	epics := &recordedEpics{record: epicscope.Record{Mode: epicscope.ModeEpic}}
	harness.feed.Epics = epics
	question := "report-0123456789abcdef0123456789abcd31"
	if err := harness.reports.Append(report.Report{
		SchemaVersion: report.SchemaVersion, ID: question, Role: report.HarnessReporter, RunID: report.HeldDocumentQuestionRun + "slack-channel",
		ProductID: "yoyodyne", RepositoryID: "yoyodyne", Severity: report.SeverityWarning, For: domain.RoleProductManager,
		Message: "Should the document slack-channel land now or wait until epic mode ends?", RecordedAt: moment,
	}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	operators := []string{"U0FIRST", "U0SECOND"}

	posts := &recordedPosts{}
	sink := newTestSinkAt(t, root, harness.feed, posts, moment.Add(-time.Hour))
	sink.operators = operators
	if err := sink.pass(context.Background()); err != nil {
		t.Fatalf("pass() error = %v", err)
	}
	if len(posts.requests) != 4 {
		t.Fatalf("posts = %#v, want the thread opened, the question in it, and one direct message to each operator", posts.requests)
	}
	opener, asked := posts.requests[0], posts.requests[1]
	if opener.Channel != "C1" || opener.ThreadTS != "" || !strings.Contains(opener.Text, "A question for the operator") {
		t.Fatalf("first post = %#v, want a thread of its own opened in the channel, headed in words", opener)
	}
	thread := posts.timestamps[0]
	if asked.Channel != "C1" || asked.ThreadTS != thread || !asked.ReplyBroadcast {
		t.Fatalf("second post = %#v, want the question in its own thread and shown at the top of the channel", asked)
	}
	if !strings.Contains(asked.Text, "land now or wait") {
		t.Fatalf("the question says %q, want the report itself", asked.Text)
	}
	if !slices.Equal(posts.opened, operators) {
		t.Fatalf("opened %#v, want one direct conversation with each operator", posts.opened)
	}
	for index, member := range operators {
		said := posts.requests[index+2]
		if said.Channel != "D"+member || said.ThreadTS != "" || !strings.Contains(said.Text, "land now or wait") {
			t.Fatalf("post %d = %#v, want the question said to %s directly", index+2, said, member)
		}
	}

	// The sink starts again over the same state: nothing it already said is
	// posted or sent again.
	again := &recordedPosts{}
	restarted := newTestSinkAt(t, root, harness.feed, again, moment.Add(-time.Hour))
	restarted.operators = operators
	if err := restarted.pass(context.Background()); err != nil {
		t.Fatalf("pass() after a restart error = %v", err)
	}
	if len(again.requests) != 0 || len(again.opened) != 0 {
		t.Fatalf("after a restart posted %#v and opened %#v, want nothing said twice", again.requests, again.opened)
	}

	epics.record.Documents = []epicscope.DocumentAnswer{{
		DocumentID: "slack-channel", WriteID: "document-1.1", Choice: epicscope.DocumentKeep,
		By: epicscope.AnsweredBy, From: "the command line", At: moment.Add(time.Minute), Words: "wait for the epic",
	}}
	if err := restarted.pass(context.Background()); err != nil {
		t.Fatalf("pass() after the answer error = %v", err)
	}
	if len(again.requests) != 1 || len(again.opened) != 0 {
		t.Fatalf("after the answer posted %#v and opened %#v, want the answer alone, in the channel", again.requests, again.opened)
	}
	answer := again.requests[0]
	if answer.Channel != "C1" || answer.ThreadTS != thread || answer.ReplyBroadcast {
		t.Fatalf("the answer = %#v, want it in the question's own thread and nowhere else", answer)
	}
	for _, want := range []string{"by the operator", "from the command line", `"wait for the epic"`} {
		if !strings.Contains(answer.Text, want) {
			t.Fatalf("the answer says %q, want %q in it", answer.Text, want)
		}
	}
}

// A marked report that names a work item is unchanged: it is said in that
// item's thread, shown at the top of the channel as before, and marked to be
// sent to the operators directly.
func TestAMarkedReportNamingAnItemIsSaidInItsThreadAndDirectly(t *testing.T) {
	t.Parallel()

	harness := newTestHarness(t, time.Time{})
	harness.feed.Epics = &recordedEpics{record: epicscope.Record{Mode: epicscope.ModeEpic}}
	harness.fileQuestion(t, "report-0123456789abcdef0123456789abcd32", report.ScopeOperatorQuestionRun+"yoyodyne-ep", "yoyodyne-ep.1", moment)

	batch, err := harness.feed.Poll(context.Background(), harness.start())
	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	var asked []Delivery
	for _, delivery := range batch.Deliveries {
		if delivery.Notification.Event.Kind == notify.KindReportFiled {
			asked = append(asked, delivery)
		}
	}
	if len(asked) != 1 {
		t.Fatalf("reports said = %d, want the one question", len(asked))
	}
	said := asked[0]
	if !said.Posts() || !said.Direct {
		t.Fatalf("the question = %+v, want it posted and marked to be sent directly", said)
	}
	if topic := said.Notification.Topic; topic.Kind != notify.TopicWorkItem || topic.ID != "yoyodyne-ep.1" {
		t.Fatalf("the question is said on %+v, want the item's own thread", topic)
	}
}

// Being marked to be sent directly is decided by the harness alone: a report an
// agent filed is never marked, whatever its run says, and every report that is
// marked posts somewhere a person reads.
func TestOnlyTheHarnessMarksAReportToBeSentDirectly(t *testing.T) {
	t.Parallel()

	harnessFiled := report.Report{Role: report.HarnessReporter, RunID: report.HeldDocumentQuestionRun + "slack-channel"}
	if !sentDirectly(harnessFiled) {
		t.Fatalf("sentDirectly(%+v) = false, want the harness's question marked", harnessFiled)
	}
	agentFiled := harnessFiled
	agentFiled.Role = domain.RoleDeveloper
	if sentDirectly(agentFiled) {
		t.Fatalf("sentDirectly(%+v) = true, want an agent's report never marked", agentFiled)
	}
	notification, err := notify.FromQuestionReport(report.Report{
		SchemaVersion: report.SchemaVersion, ID: "report-0123456789abcdef0123456789abcd33", Role: report.HarnessReporter,
		RunID: harnessFiled.RunID, Severity: report.SeverityNote, Message: "a question", RecordedAt: moment,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !notification.Posts() || notification.Reach() != notify.ReachChannel {
		t.Fatalf("a marked note naming no item reaches %s, want it posted at the channel level", notification.Reach())
	}
}
