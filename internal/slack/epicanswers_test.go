package slack

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/notify"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// recordedEpics is a record of named epics holding what a test put in it.
type recordedEpics struct{ record epicscope.Record }

func (r *recordedEpics) Named() (epicscope.Record, error) { return r.record, nil }

func (h *testHarness) fileQuestion(t *testing.T, id, runID, item string, at time.Time) {
	t.Helper()
	if err := h.reports.Append(report.Report{
		SchemaVersion: report.SchemaVersion, ID: id, Role: report.HarnessReporter, RunID: runID,
		WorkItemID: item, DuringEpic: "yoyodyne-ep", ProductID: "yoyodyne", RepositoryID: "yoyodyne",
		Severity: report.SeverityWarning, For: domain.RoleProductManager,
		Message: "A question for the operator about the scope of epic yoyodyne-ep", RecordedAt: at,
	}); err != nil {
		t.Fatal(err)
	}
}

// A question that starts nothing and holds nothing up is kept out of the
// operator's direct messages, and one a step waits on his answer to still
// reaches him.
func TestOnlyAnEpicQuestionAStepWaitsOnIsSaidToTheOperatorDirectly(t *testing.T) {
	t.Parallel()

	harness := newTestHarness(t, time.Time{})
	harness.feed.Epics = &recordedEpics{record: epicscope.Record{Mode: epicscope.ModeEpic}}
	finding, blocker, piece := "report-0123456789abcdef0123456789abcd01", "report-0123456789abcdef0123456789abcd02", "report-0123456789abcdef0123456789abcd03"
	harness.fileQuestion(t, finding, report.FindingOperatorQuestionRun+"yoyodyne-ep", "yoyodyne-qde68", moment)
	harness.fileQuestion(t, blocker, report.OutsideEpicBlockerRun+"yoyodyne-ep", "yoyodyne-outside", moment)
	harness.fileQuestion(t, piece, report.ScopeOperatorQuestionRun+"yoyodyne-ep", "yoyodyne-ep.1", moment)
	harness.fileQuestion(t, "report-0123456789abcdef0123456789abcd04", report.RoomOperatorQuestionRun+"yoyodyne-ep", "yoyodyne-ep", moment)

	batch, err := harness.feed.Poll(context.Background(), harness.start())
	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	direct := map[string]bool{}
	for _, delivery := range batch.Deliveries {
		if delivery.Posts() && delivery.Notification.Event.Kind == notify.KindReportFiled {
			direct[delivery.Notification.Event.Refs.WorkItemID] = delivery.Direct
		}
	}
	want := map[string]bool{"yoyodyne-qde68": false, "yoyodyne-outside": false, "yoyodyne-ep.1": true, "yoyodyne-ep": true}
	if len(direct) != len(want) {
		t.Fatalf("said = %v, want each question in its thread: %v", direct, want)
	}
	for item, said := range want {
		if direct[item] != said {
			t.Fatalf("the question about %s said directly = %v, want %v (all: %v)", item, direct[item], said, direct)
		}
	}
}

// Once a question is answered its thread says so, with the answer and who gave
// it, once.
func TestAnAnsweredEpicQuestionSaysSoInItsThread(t *testing.T) {
	t.Parallel()

	harness := newTestHarness(t, time.Time{})
	epics := &recordedEpics{record: epicscope.Record{Mode: epicscope.ModeEpic}}
	harness.feed.Epics = epics
	finding, blocker := "report-0123456789abcdef0123456789abcd11", "report-0123456789abcdef0123456789abcd12"
	harness.fileQuestion(t, finding, report.FindingOperatorQuestionRun+"yoyodyne-ep", "yoyodyne-qde68", moment)
	harness.fileQuestion(t, blocker, report.OutsideEpicBlockerRun+"yoyodyne-ep", "yoyodyne-outside", moment)

	cursors := harness.start()
	first, err := harness.feed.Poll(context.Background(), cursors)
	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if said := answersSaid(first); len(said) != 0 {
		t.Fatalf("answers said before any was given: %v", said)
	}
	cursors = advanceAll(cursors, first)

	epics.record.Epics = []epicscope.Epic{{
		WorkItemID: "yoyodyne-ep", NamedAt: moment.Add(-time.Hour), Description: "stopped-run recovery",
		Removed: []epicscope.Removal{{WorkItemID: "yoyodyne-qde68", RemovedAt: moment.Add(time.Minute), Words: "a separate piece of work", KeptOut: true}},
	}}
	harness.handleFor(t, blocker, "asked the development manager to rewrite the member so it no longer needs it", false, "", moment.Add(2*time.Minute))

	second, err := harness.feed.Poll(context.Background(), cursors)
	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	said := answersSaid(second)
	if len(said) != 2 {
		t.Fatalf("answers said = %v, want one for each question", said)
	}
	kept := said["yoyodyne-qde68"]
	for _, want := range []string{"keep it out of the epic", `"a separate piece of work"`, "by the operator", "his assistant"} {
		if !strings.Contains(kept.Notification.Event.Text, want) {
			t.Fatalf("the answer about the finding says %q, want %q in it", kept.Notification.Event.Text, want)
		}
	}
	handled := said["yoyodyne-outside"]
	for _, want := range []string{"by the Lead Product Manager", "rewrite the member"} {
		if !strings.Contains(handled.Notification.Event.Text, want) {
			t.Fatalf("the answer about the item outside says %q, want %q in it", handled.Notification.Event.Text, want)
		}
	}
	for item, delivery := range said {
		if delivery.Direct || delivery.Tag {
			t.Fatalf("the answer about %s is said to the operator directly", item)
		}
		if delivery.Notification.Reach() != notify.ReachThread || delivery.Notification.Topic.Kind != notify.TopicWorkItem {
			t.Fatalf("the answer about %s reaches %s on %v, want the item's thread", item, delivery.Notification.Reach(), delivery.Notification.Topic)
		}
	}

	third, err := harness.feed.Poll(context.Background(), advanceAll(cursors, second))
	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if again := answersSaid(third); len(again) != 0 {
		t.Fatalf("answers said again: %v", again)
	}
}

// epicsOnDisk is the named epics as their files hold them, with a progress that can
// be made unreadable.
type epicsOnDisk struct {
	readmodel.EpicRecords
	err error
}

func (e *epicsOnDisk) Progress(record epicscope.Record) (epicprogress.View, string, error) {
	view, files, err := e.EpicRecords.Progress(record)
	return view, files, errors.Join(err, e.err)
}

// askedBench is an epic with a finding and a split piece the operator was asked
// about by an earlier build, both the Lead Product Manager's to decide now. closed
// and unread are what the tracker answers about them.
type askedBench struct {
	t        *testing.T
	harness  *testHarness
	cursors  Cursors
	operator *epicscope.Operator
	store    *epicprogress.Store
	naming   epicprogress.Naming
	epics    *epicsOnDisk
	closed   map[string]bool
	unread   error
}

func (b *askedBench) must(err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatal(err)
	}
}

// poll is one poll, and the answers it says by the work item.
func (b *askedBench) poll() map[string]Delivery {
	b.t.Helper()
	batch, err := b.harness.feed.Poll(context.Background(), b.cursors)
	b.must(err)
	b.cursors = advanceAll(b.cursors, batch)
	return answersSaid(batch)
}

func newAskedBench(t *testing.T) *askedBench {
	t.Helper()
	harness := newTestHarness(t, time.Time{})
	finding, asked, scope := "report-0123456789abcdef0123456789abcd31", "report-0123456789abcdef0123456789abcd32", "report-0123456789abcdef0123456789abcd33"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	operator, err := epicscope.ForOperator(root, "yoyodyne")
	must(err)
	operator = operator.Knowing(epicprogress.Holding(root, "yoyodyne"))
	started, err := operator.Start(epicscope.Naming{Epic: "yoyodyne-ep", From: "terminal", Description: "stopped-run recovery", Members: []string{"yoyodyne-ep.1"}}, moment.Add(-time.Hour))
	must(err)
	store, err := epicprogress.Open(root, "yoyodyne")
	must(err)
	store, naming := store.WithClock(func() time.Time { return moment }), epicprogress.Of(started.Epic)
	outside := epicprogress.Outcome{Answer: epicprogress.AnswerOutside, Why: "it adds a page", Session: "session-1"}
	must(store.AdmitFinding("yoyodyne-ep", "yoyodyne-found", "report-3f2ac1904e6b48d0b5e7c2a10d9f4a77", "digest"))
	must(store.Judged(naming, "yoyodyne-found", outside))
	admitted, err := epicprogress.Read(root, "yoyodyne", started.Record)
	must(err)
	entry, _ := admitted.Entry(naming)
	_, err = store.Questioned(naming, "yoyodyne-found", entry.Pieces[0].Judgment, finding)
	must(err)
	must(store.Ask(naming, epicprogress.Piece{WorkItemID: "yoyodyne-ep.1.1", From: "yoyodyne-ep.1", Judgment: "review-2", Digest: "digest", WithSource: true}))
	must(store.Judged(naming, "yoyodyne-ep.1.1", outside))
	_, err = store.Questioned(naming, "yoyodyne-ep.1.1", "review-2", scope)
	must(err)
	// Only an earlier build wrote her answer and the question it put to him.
	path := filepath.Join(home.ProductDirectory(root, "yoyodyne"), "epic-progress.json")
	encoded, err := os.ReadFile(path)
	must(err)
	var progress epicprogress.Progress
	must(json.Unmarshal(encoded, &progress))
	progress.Entries[0].Pieces[1].Answered = &epicprogress.ScopeAnswer{At: moment, Operator: ownership.OperatorOwnHold, Says: "needed", Asked: &epicprogress.OperatorQuestion{Report: asked, At: moment}}
	encoded, err = json.Marshal(progress)
	must(err)
	must(os.WriteFile(path, encoded, 0o600))
	epics := &epicsOnDisk{EpicRecords: readmodel.NewEpicRecords(root, "yoyodyne")}
	harness.feed.Epics = epics
	harness.fileQuestion(t, finding, report.FindingOperatorQuestionRun+"yoyodyne-ep", "yoyodyne-found", moment)
	harness.fileQuestion(t, asked, report.ScopeOperatorQuestionRun+"yoyodyne-ep", "yoyodyne-ep.1.1", moment)

	bench := &askedBench{t: t, harness: harness, cursors: harness.start(), operator: operator, store: store, naming: naming, epics: epics, closed: map[string]bool{}}
	harness.feed.Ended = func(_ context.Context, id string) (bool, error) { return bench.closed[id], bench.unread }
	return bench
}

// A question the operator was asked about one piece, and has not answered, is the
// Lead Product Manager's now: its thread says so once, to nobody directly, and an
// answer he gives after that is still said.
func TestAQuestionAboutOnePieceSaysTheLeadProductManagerDecidesItNow(t *testing.T) {
	t.Parallel()

	bench := newAskedBench(t)
	said := bench.poll()
	for _, item := range []string{"yoyodyne-found", "yoyodyne-ep.1.1"} {
		note, found := said[item]
		if !found || note.Direct || note.Notification.Reach() != notify.ReachThread || !strings.Contains(note.Notification.Event.Text, "The Lead Product Manager now decides whether this item belongs in the epic") {
			t.Fatalf("the thread of %s says %+v", item, note.Notification.Event)
		}
	}
	if again := bench.poll(); len(again) != 0 {
		t.Fatalf("it was said again: %v", again)
	}
	// A progress file that cannot be read for a while loses nothing already said.
	bench.epics.err = errors.New("cut short")
	bench.poll()
	bench.epics.err = nil
	if again := bench.poll(); len(again) != 0 {
		t.Fatalf("it was said again once the progress reads: %v", again)
	}
	_, err := bench.operator.Remove("yoyodyne-ep", "yoyodyne-found", "not this", moment.Add(time.Minute))
	bench.must(err)
	if answer := bench.poll(); len(answer) != 1 || !strings.Contains(answer["yoyodyne-found"].Notification.Event.Text, "keep it out of the epic") {
		t.Fatalf("his answer is said as %v", answer)
	}
}

// Where the piece is closed its thread is told that nothing is left to decide, and
// never that the Lead Product Manager decides it. While the tracker cannot be read
// nothing is said, and the next poll looks again.
func TestAQuestionAboutAClosedPieceSaysNothingIsLeftToDecide(t *testing.T) {
	t.Parallel()

	bench := newAskedBench(t)
	bench.closed["yoyodyne-found"] = true
	bench.unread = errors.New("the tracker is locked")
	if said := bench.poll(); len(said) != 0 {
		t.Fatalf("with the tracker unread the threads say %v", said)
	}
	bench.unread = nil
	said := bench.poll()
	closed, open := said["yoyodyne-found"].Notification.Event.Text, said["yoyodyne-ep.1.1"].Notification.Event.Text
	if !strings.Contains(closed, "This item is closed, so nothing is left to decide") || strings.Contains(closed, "Lead Product Manager") {
		t.Errorf("the closed piece's thread says %q", closed)
	}
	if !strings.Contains(open, "The Lead Product Manager now decides whether this item belongs in the epic") {
		t.Errorf("the open piece's thread says %q", open)
	}
	if again := bench.poll(); len(again) != 0 {
		t.Errorf("it was said again: %v", again)
	}
}

// The question about room says in its thread that it is over, once, and a progress
// that cannot be read meanwhile does not have it said again.
func TestTheQuestionAboutRoomSaysInItsThreadThatItIsOver(t *testing.T) {
	t.Parallel()

	bench := newAskedBench(t)
	question := "report-0123456789abcdef0123456789abcd34"
	_, err := bench.store.RoomQuestioned(bench.naming, question)
	bench.must(err)
	bench.harness.fileQuestion(t, question, report.RoomOperatorQuestionRun+"yoyodyne-ep", "yoyodyne-ep", moment)
	if said := bench.poll(); said["yoyodyne-ep"].Notification.Event.Text != "" {
		t.Fatalf("while it stands its thread says %v", said)
	}
	bench.must(bench.store.RoomEnded(bench.naming))
	if said := bench.poll(); len(said) != 1 || said["yoyodyne-ep"].Direct || !strings.Contains(said["yoyodyne-ep"].Notification.Event.Text, "no piece needs room in the epic any more") {
		t.Fatalf("once it is over its thread says %v", said)
	}
	bench.epics.err = errors.New("cut short")
	bench.poll()
	bench.epics.err = nil
	if again := bench.poll(); len(again) != 0 {
		t.Errorf("it was said again: %v", again)
	}
}

func answersSaid(batch Batch) map[string]Delivery {
	said := map[string]Delivery{}
	for _, delivery := range batch.Deliveries {
		if delivery.Posts() && delivery.Notification.Event.Kind == notify.KindQuestionAnswered {
			said[delivery.Notification.Event.Refs.WorkItemID] = delivery
		}
	}
	return said
}

func advanceAll(cursors Cursors, batch Batch) Cursors {
	next := Cursors{SchemaVersion: cursors.SchemaVersion, Since: cursors.Since, Streams: map[string]Cursor{}}
	for stream, cursor := range cursors.Streams {
		next.Streams[stream] = cursor
	}
	for _, delivery := range batch.Deliveries {
		next.Streams[delivery.Stream] = delivery.Cursor
	}
	return next
}

// The question about a document kept waiting names no work item, and still
// waits on the operator: it is posted in a thread of its own, shown at the top
// of the channel, said to him directly, and its answer is said in that thread.
func TestTheQuestionAboutAKeptDocumentIsPostedInItsOwnThreadWithItsAnswer(t *testing.T) {
	t.Parallel()

	harness := newTestHarness(t, time.Time{})
	epics := &recordedEpics{record: epicscope.Record{Mode: epicscope.ModeEpic}}
	harness.feed.Epics = epics
	question := "report-0123456789abcdef0123456789abcd21"
	if err := harness.reports.Append(report.Report{
		SchemaVersion: report.SchemaVersion, ID: question, Role: report.HarnessReporter, RunID: report.HeldDocumentQuestionRun + "slack-channel",
		ProductID: "yoyodyne", RepositoryID: "yoyodyne", Severity: report.SeverityWarning, For: domain.RoleProductManager,
		Message: "A question for the operator about a document kept waiting for the epics", RecordedAt: moment,
	}); err != nil {
		t.Fatal(err)
	}

	cursors := harness.start()
	first, err := harness.feed.Poll(context.Background(), cursors)
	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	var asked *Delivery
	for at, delivery := range first.Deliveries {
		if delivery.Notification.Event.Kind == notify.KindReportFiled {
			asked = &first.Deliveries[at]
		}
	}
	if asked == nil || !asked.Posts() || !asked.Direct {
		t.Fatalf("the question about the document = %+v, want it posted and said to the operator directly", asked)
	}
	topic := asked.Notification.Topic
	if topic.Kind != notify.TopicQuestion || topic.ID != question || !strings.Contains(topic.Title, "slack-channel") {
		t.Fatalf("the question about the document is said on %+v, want a thread of its own named for the document", topic)
	}
	if asked.Notification.Reach() != notify.ReachChannel {
		t.Fatalf("the question about the document reaches %s, want the channel", asked.Notification.Reach())
	}
	cursors = advanceAll(cursors, first)

	epics.record.Documents = []epicscope.DocumentAnswer{{
		DocumentID: "slack-channel", WriteID: "document-1.1", Choice: epicscope.DocumentLand,
		By: epicscope.AnsweredBy, From: "the command line", At: moment.Add(time.Minute), Words: "it only fixes a link",
	}}
	second, err := harness.feed.Poll(context.Background(), cursors)
	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	var answered []Delivery
	for _, delivery := range second.Deliveries {
		if delivery.Posts() && delivery.Notification.Event.Kind == notify.KindQuestionAnswered {
			answered = append(answered, delivery)
		}
	}
	if len(answered) != 1 {
		t.Fatalf("answers said = %d, want one", len(answered))
	}
	note := answered[0]
	if note.Notification.Topic.Key() != topic.Key() || note.Notification.Reach() != notify.ReachThread || note.Direct {
		t.Fatalf("the answer is said on %s reaching %s (direct %v), want the question's own thread", note.Notification.Topic.Key(), note.Notification.Reach(), note.Direct)
	}
	for _, want := range []string{"let it land now", `"it only fixes a link"`, "by the operator", "from the command line"} {
		if !strings.Contains(note.Notification.Event.Text, want) {
			t.Fatalf("the answer says %q, want %q in it", note.Notification.Event.Text, want)
		}
	}
}

// A question's own thread is headed in words, with what it is about.
func TestAQuestionsOwnThreadIsHeadedInWords(t *testing.T) {
	t.Parallel()

	topic, err := notify.Question("report-0123456789abcdef0123456789abcd21")
	if err != nil {
		t.Fatal(err)
	}
	got := header(topic.WithTitle("the document slack-channel kept waiting for the epics"))
	if want := "A question for the operator — the document slack-channel kept waiting for the epics"; got != want {
		t.Fatalf("header = %q, want %q", got, want)
	}
	parsed, err := notify.ParseTopic(topic.Key())
	if err != nil || parsed.Kind != notify.TopicQuestion || parsed.ID != topic.ID {
		t.Fatalf("ParseTopic(%q) = %+v, %v, want the same question", topic.Key(), parsed, err)
	}
}
