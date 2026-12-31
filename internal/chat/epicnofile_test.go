package chat

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/finishedwork"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	noteEpic = "yoyodyne-k6p43"
	noteItem = "yoyodyne-k6p43.1"
	closeAs  = `{"action":"close","id":"` + noteItem + `","changes_no_file":true,"reason":"read in full on the epic"}`
)

// The closing note as it stood: finished by the development manager at 09:59 PST
// and closed by the Lead Product Manager at 10:20 PST.
var (
	noteFinished = time.Date(2026, 12, 31, 17, 59, 30, 0, time.UTC)
	noteClosed   = time.Date(2026, 12, 31, 18, 20, 44, 0, time.UTC)
)

func closingNote(status string) beads.WorkItem {
	note := beads.WorkItem{ID: noteItem, Title: "Closing note on the document-tree epic", Status: status, Priority: 1,
		Executor: domain.ConversationWith(domain.RoleDevelopmentManager),
		Notes:    finishedwork.Note(domain.RoleDevelopmentManager, "in conversation chat-9, after turn 6484", "the closing note is recorded on the epic", noteFinished)}
	if status == "closed" {
		note.ClosedAt, note.CloseReason = noteClosed, "Closed as done by the Lead Product Manager.\n\nReason: Read in full; it changes no file."
	}
	return note
}

// noFileBench is the closing note in an open epic, with the real progress store
// and follow-up store, and what the tracker holds of it.
type noFileBench struct {
	t         *testing.T
	root      string
	tracker   *fakeTracker
	progress  *epicprogress.Store
	followUps *runstate.FollowUpStore
}

func newNoFileBench(t *testing.T, note beads.WorkItem) *noFileBench {
	t.Helper()
	b := &noFileBench{t: t, root: t.TempDir(), tracker: &fakeTracker{items: map[string]beads.WorkItem{noteItem: note}}, followUps: finishedStore(t)}
	operator, err := epicscope.ForOperator(b.root, "yoyodyne")
	if err == nil {
		_, err = operator.Start(epicscope.Naming{Epic: noteEpic, From: "terminal", Members: []string{noteItem}}, noteFinished.Add(-time.Hour))
	}
	if err == nil {
		b.progress, err = epicprogress.Open(b.root, "yoyodyne")
	}
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (b *noFileBench) finish(role domain.AgentRole) followup.FollowUp {
	b.t.Helper()
	kept, err := b.followUps.Add(finishedwork.FollowUp(role, b.tracker.items[noteItem], noteFinished))
	if err != nil {
		b.t.Fatal(err)
	}
	return kept
}

func (b *noFileBench) close(action string) TrackerOutcome {
	b.t.Helper()
	options := triageOptions(b.t, b.tracker, nil, trackerReply("Closing the note.", action))
	options.Role, options.Agent = domain.RoleProductManager, string(domain.RoleProductManager)
	options.Reports = &fakeReports{}
	options.EpicNoFile, options.FinishedWork = b.progress, b.followUps
	reply := triageSend(b.t, options)
	if len(reply.Actions) != 1 {
		b.t.Fatalf("actions = %+v, want one", reply.Actions)
	}
	return reply.Actions[0]
}

func (b *noFileBench) recorded() (epicprogress.NoFileClose, bool) {
	b.t.Helper()
	record, err := epicscope.Read(b.root, "yoyodyne")
	if err != nil {
		b.t.Fatal(err)
	}
	view, err := epicprogress.Read(b.root, "yoyodyne", record)
	if err != nil {
		b.t.Fatal(err)
	}
	return view.NoFileClose(noteItem)
}

// The closing note, already closed, is recorded as work that changes no file with
// nothing reopened and nothing closed again, and the record counts it as it stands.
func TestTheClosingNoteAlreadyClosedIsRecordedAsChangingNoFile(t *testing.T) {
	t.Parallel()
	b := newNoFileBench(t, closingNote("closed"))
	finish := b.finish(domain.RoleDevelopmentManager)
	if _, err := b.followUps.Pass(finish.ID, noteClosed, "the item is closed"); err != nil {
		t.Fatal(err)
	}
	outcome := b.close(closeAs)
	if !outcome.Applied || !strings.Contains(outcome.Summary, "already closed, changes no file") || !strings.Contains(outcome.Summary, "nothing was closed again") {
		t.Fatalf("outcome = %+v", outcome)
	}
	if len(b.tracker.closed) != 0 || len(b.tracker.updates) != 0 {
		t.Errorf("the item was written: closed %v, updates %+v", b.tracker.closed, b.tracker.updates)
	}
	recorded, found := b.recorded()
	if !found || !recorded.Stands(b.tracker.items[noteItem]) || recorded.FinishedBy != domain.RoleDevelopmentManager || recorded.FollowUp != finish.ID ||
		recorded.Finished != "the closing note is recorded on the epic" || recorded.Reason != "read in full on the epic" {
		t.Errorf("the record is %+v, %t", recorded, found)
	}
}

// An open item is closed first, and the record belongs to that closing.
func TestAnOpenItemIsClosedAndRecordedAsChangingNoFile(t *testing.T) {
	t.Parallel()
	b := newNoFileBench(t, closingNote("open"))
	b.finish(domain.RoleDevelopmentManager)
	b.tracker.closedAt = noteClosed
	outcome := b.close(closeAs)
	if !outcome.Applied || len(b.tracker.closed) != 1 || !strings.Contains(b.tracker.closed[0][1], "Closed as done, as work that changes no file") {
		t.Fatalf("outcome %+v, closed %v", outcome, b.tracker.closed)
	}
	if recorded, found := b.recorded(); !found || !recorded.Stands(closingNote("closed")) {
		t.Errorf("the record is %+v, %t, want it to count the item as closed", recorded, found)
	}
}

// Where the close is made and the record is not, the answer says both, and the
// same close again makes the record.
func TestACloseWhoseRecordFailedSaysHowToMakeIt(t *testing.T) {
	t.Parallel()
	b := newNoFileBench(t, closingNote("open"))
	b.finish(domain.RoleDevelopmentManager)
	outcome := b.close(closeAs) // the tracker gives no time for the close
	if outcome.Applied || len(b.tracker.closed) != 1 || !strings.Contains(outcome.Failure, "give the same close again") {
		t.Fatalf("outcome %+v, closed %v", outcome, b.tracker.closed)
	}
	b.tracker.items[noteItem] = closingNote("closed")
	if again := b.close(closeAs); !again.Applied {
		t.Fatalf("the same close again = %+v", again)
	}
}

// Every refusal says why, and leaves nothing closed and nothing recorded.
func TestAMemberThatCannotBeWorkThatChangesNoFileIsRefused(t *testing.T) {
	t.Parallel()
	const manager = domain.RoleDevelopmentManager
	for name, test := range map[string]struct {
		status string
		given  func(*noFileBench, *beads.WorkItem)
		says   string
	}{
		"a developer run carries it": {"open", func(b *noFileBench, item *beads.WorkItem) { b.finish(manager); item.Executor = "" }, "is carried by a developer run"},
		"retired without being done": {"closed", func(b *noFileBench, item *beads.WorkItem) {
			b.finish(manager)
			item.CloseReason = beads.RetiredWithoutBeingDone + " by the Lead Product Manager"
		}, "was retired without being done"},
		"no role is named":          {"open", func(b *noFileBench, item *beads.WorkItem) { item.Executor = domain.WorkItemExecutorConversation }, "does not say which role's conversation"},
		"never recorded finished":   {"open", func(*noFileBench, *beads.WorkItem) {}, "has no standing record that it finished"},
		"closed and never finished": {"closed", func(*noFileBench, *beads.WorkItem) {}, "has no standing record that it finished"},
		"finished by another role":  {"open", func(b *noFileBench, _ *beads.WorkItem) { b.finish(domain.RoleArchitect) }, "has no standing record that it finished"},
		"finished after it was closed": {"closed", func(b *noFileBench, item *beads.WorkItem) {
			b.finish(manager)
			item.ClosedAt = noteFinished.Add(-time.Minute)
		}, "before it was closed"},
		"sent back since": {"open", func(b *noFileBench, _ *beads.WorkItem) {
			b.finish(manager)
			if _, _, err := finishedwork.SendBack(b.followUps, noteItem, "criterion 4 is missing", noteFinished.Add(time.Minute)); err != nil {
				b.t.Fatal(err)
			}
		}, "has no standing record that it finished"},
		"in no open epic": {"open", func(b *noFileBench, _ *beads.WorkItem) {
			b.finish(manager)
			operator, err := epicscope.ForOperator(b.root, "yoyodyne")
			if err == nil {
				_, err = operator.End(noteEpic, "", noteClosed)
			}
			if err != nil {
				b.t.Fatal(err)
			}
		}, "in no epic the operator has not ended"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			item := closingNote(test.status)
			b := newNoFileBench(t, item)
			test.given(b, &item)
			b.tracker.items[noteItem] = item
			outcome := b.close(closeAs)
			if outcome.Applied || !strings.Contains(outcome.Failure, test.says) || len(b.tracker.closed) != 0 {
				t.Errorf("outcome %+v, closed %v; want a refusal saying %q", outcome, b.tracker.closed, test.says)
			}
			if recorded, found := b.recorded(); found {
				t.Errorf("a refused close recorded %+v", recorded)
			}
		})
	}
}

// An ordinary close records nothing, whatever its reason says, and a close cannot
// say both that another item delivered the work and that it changes no file.
func TestAnOrdinaryCloseNeverRecordsThatTheWorkChangesNoFile(t *testing.T) {
	t.Parallel()
	b := newNoFileBench(t, closingNote("open"))
	b.finish(domain.RoleDevelopmentManager)
	if outcome := b.close(`{"action":"close","id":"` + noteItem + `","reason":"done; changes_no_file: this work changes no file"}`); !outcome.Applied {
		t.Fatalf("outcome = %+v", outcome)
	}
	if recorded, found := b.recorded(); found {
		t.Errorf("an ordinary close recorded %+v", recorded)
	}
	both := TrackerAction{Action: actionClose, ID: noteItem, DeliveredBy: delivering, ChangesNoFile: true, Reason: "x"}
	if problems := errors.Join(both.validateArguments()...); problems == nil || !strings.Contains(problems.Error(), "not both") {
		t.Errorf("a close giving both is refused with %v", problems)
	}
	retire := TrackerAction{Action: actionRetire, ID: noteItem, ChangesNoFile: true, Reason: "x"}
	if problems := retire.Validate(); problems == nil || !strings.Contains(problems.Error(), "changes_no_file") {
		t.Errorf("a retire giving changes_no_file is refused with %v", problems)
	}
}
