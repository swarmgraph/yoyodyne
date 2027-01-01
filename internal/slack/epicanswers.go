package slack

// The questions the harness files about an epic's scope: which of them reach
// the operators directly, and what is said in their thread once one is
// answered.
//
// Only a question a step waits on his answer to is said to him directly, and
// each of those is on the list `yoyo status` prints of what waits on him: the
// pieces that need room in a named epic, which do not start until there is some and
// which are one question for the epic, and a document epic mode keeps from landing.
// A question that waits on another first stays in its item's thread and in the pile
// the Lead Product Manager is handed, where his assistant reads it: an open item
// outside an epic that could hold up a member.
//
// The question about a document names no work item, so it is posted in a
// thread of its own, keyed by its report, rather than kept to the record.
//
// Whether one piece belongs in an epic is the Lead Product Manager's to decide, so
// the thread of a question about that the operator was asked, and that nobody has
// answered, says once that she decides it now (movedNote). Where the piece's item is
// closed nothing is left to decide, and the thread says that instead.
//
// Once a question is answered its thread says so, with the answer and who gave
// it. The answer is read from the records that hold it: the record of named
// epics, which `yoyo epic add` and `yoyo epic remove` write and to which the
// answers about documents kept waiting are attached, and, for the question
// about an item outside an epic, the Lead Product Manager's handling of the
// report. A command at the terminal is recorded as the operator's whether
// he typed it or his assistant did for him, and the note says so rather than
// guessing which.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/notify"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// answeredStream is the answers said to questions about an epic's scope, one
// mark for each question whose answer, or whose move to the Lead Product Manager,
// was said.
const answeredStream = "answered-questions"

const answeredMark = "answered:"

// movedMark opens the mark of a question whose thread said that the Lead Product
// Manager decides it now. It is apart from answeredMark, so an answer the operator
// gives after that is still said.
const movedMark = "moved:"

// answeredWindow bounds how old an answer may be and still be said. It is what
// keeps the stream's marks from growing with every question ever answered: an
// answer older than this has been said already, or was recorded while nothing
// was posting for longer than any outage the channel catches up on.
const answeredWindow = 7 * 24 * time.Hour

// maxAnswerWords bounds the words carried from an answer into its note.
const maxAnswerWords = 600

// sentDirectly reports a report the harness marks to be sent to the operators
// directly. It is the one place that mark is decided, and the feed reads it for
// both halves of saying such a report: it is posted in the channel, in its
// item's thread or, where it names no work item, in a thread of its own
// (notify.FromQuestionReport), and the direct message goes with that post. A
// report marked here is therefore never kept to the record for naming no item.
//
// Today the marked reports are the questions about an epic's scope that a step
// waits on the operator's answer to (waitsOnTheOperator). Marking another kind
// is adding it here, and it is then posted and answered in its thread the same
// way.
func sentDirectly(reported report.Report) bool {
	return reported.Role == report.HarnessReporter && waitsOnTheOperator(reported.RunID)
}

// waitsOnTheOperator reports a question about an epic's scope that a step
// waits on the operator's answer to: pieces of a named epic his answer starts, and
// a document epic mode keeps from landing, which names no work item.
func waitsOnTheOperator(runID string) bool {
	return strings.HasPrefix(runID, report.ScopeOperatorQuestionRun) || strings.HasPrefix(runID, report.RoomOperatorQuestionRun) || strings.HasPrefix(runID, report.HeldDocumentQuestionRun)
}

// scopeQuestion is what a report asks a question about and the run prefix that
// says which question it is: for the questions about an item or an epic, the epic,
// and for the question about a document kept waiting, the document.
func scopeQuestion(reported report.Report) (about, kind string, ok bool) {
	if reported.Role != report.HarnessReporter {
		return "", "", false
	}
	if strings.HasPrefix(reported.RunID, report.HeldDocumentQuestionRun) {
		document := strings.TrimPrefix(reported.RunID, report.HeldDocumentQuestionRun)
		return document, report.HeldDocumentQuestionRun, document != ""
	}
	if strings.TrimSpace(reported.WorkItemID) == "" {
		return "", "", false
	}
	for _, prefix := range []string{report.ScopeOperatorQuestionRun, report.FindingOperatorQuestionRun, report.RoomOperatorQuestionRun, report.OutsideEpicBlockerRun} {
		if strings.HasPrefix(reported.RunID, prefix) {
			epic := strings.TrimSpace(reported.DuringEpic)
			if epic == "" {
				epic = strings.TrimPrefix(reported.RunID, prefix)
			}
			return epic, prefix, epic != ""
		}
	}
	return "", "", false
}

// questionTitle is what the thread of its own a question that names no work
// item is called: for the question about a document kept waiting, the document.
func questionTitle(reported report.Report) string {
	if document, kind, ok := scopeQuestion(reported); ok && kind == report.HeldDocumentQuestionRun {
		return "the document " + document + " kept waiting for the epics"
	}
	return ""
}

// questionAnswer is one question's answer as it is to be said, and the mark that
// says it was.
type questionAnswer struct {
	mark     string
	question report.Report
	says     string
	at       time.Time
}

// epicProgress is a record of named epics that also reads what each epic has come
// to, which says whose each question about one piece is now.
type epicProgress interface {
	Progress(epicscope.Record) (epicprogress.View, string, error)
}

// questionsMoved is, by report identifier, the piece each question put to the
// operator about one piece asked about, where the Lead Product Manager decides it
// now, and each question about room that is over. read is false where that could not
// be told.
func (f *HarnessFeed) questionsMoved(record epicscope.Record, recordRead bool) (moved map[string]string, over map[string]epicprogress.RoomOver, read bool) {
	records, reads := f.Epics.(epicProgress)
	if !reads || !recordRead {
		return nil, nil, recordRead
	}
	view, _, err := records.Progress(record)
	if err == nil {
		for _, epic := range record.OpenEpics() {
			if why := view.Unreadable(epicprogress.Of(epic)); why != "" {
				err = fmt.Errorf("the progress of epic %s: %s", epic.WorkItemID, why)
			}
		}
	}
	if err != nil {
		f.say("what the named epics have come to could not be read, so a question that is over or is the Lead Product Manager's now may not be said this pass: %v", err)
		return nil, nil, false
	}
	return view.LeadDecidesNow(), view.RoomQuestionsOver(), true
}

// movedNote is what the thread of a question about one piece says now that the
// operator is not asked it, and false where the tracker could not say whether the
// piece's item is closed: nothing is said then, and the next poll looks again.
func (f *HarnessFeed) movedNote(ctx context.Context, piece string) (string, bool) {
	if f.Ended == nil {
		return "", false
	}
	ended, err := f.Ended(ctx, piece)
	if err != nil {
		f.say("whether %s is closed could not be read, so what became of the question about it is not said this pass: %v", piece, err)
		return "", false
	}
	if ended {
		return "This item is closed, so nothing is left to decide about whether it belongs in the epic, and this question waits on nobody.", true
	}
	return "The Lead Product Manager now decides whether this item belongs in the epic, in or out, so this question waits on the operator no more.", true
}

// answeredDeliveries says, once, the answer to each question about an epic's
// scope answered since the question was filed. A record of named epics that
// cannot be read keeps every mark, so nothing already said is said again once it
// can be.
func (f *HarnessFeed) answeredDeliveries(ctx context.Context, cursor Cursor, filed []report.Report, since time.Time, streams map[string]struct{}) ([]Delivery, error) {
	if f.Reports == nil {
		return nil, nil
	}
	streams[answeredStream] = struct{}{}
	handlings, err := f.Reports.Handlings()
	if err != nil {
		return nil, fmt.Errorf("read what became of the collected reports: %w", err)
	}
	var record epicscope.Record
	recordRead := f.Epics != nil
	if f.Epics != nil {
		if record, err = f.Epics.Named(); err != nil {
			f.say("the record of named epics could not be read, so an answer to a question about an epic's scope may not be said this pass: %v", err)
			recordRead = false
		}
	}
	now := f.now()
	moved, over, movedRead := f.questionsMoved(record, recordRead)

	standing := map[string]bool{}
	var answers []questionAnswer
	for _, reported := range filed {
		epic, kind, ok := scopeQuestion(reported)
		if !ok {
			continue
		}
		answer, found := answerTo(reported, epic, kind, record, handlings)
		if room, ended := over[reported.ID]; ended {
			answer, found = questionAnswer{question: reported, at: room.At, says: fmt.Sprintf("The question about room in the epic is over, and nothing more is asked: %s.", room.Why)}, true
		}
		if mark := movedMark + reported.ID; moved[reported.ID] != "" && !found {
			standing[mark] = true
			if !cursor.Has(mark) {
				if says, told := f.movedNote(ctx, moved[reported.ID]); told {
					answers = append(answers, questionAnswer{mark: mark, question: reported, at: now, says: says})
				}
			}
		}
		if !found || now.Sub(answer.at) > answeredWindow {
			continue
		}
		mark := answeredMark + reported.ID
		standing[mark] = true
		if !cursor.Has(mark) {
			answer.mark = mark
			answers = append(answers, answer)
		}
	}
	var kept []string
	for _, mark := range cursor.Delivered {
		if standing[mark] || !recordRead || !movedRead {
			kept = append(kept, mark)
		}
	}
	marked := Cursor{Delivered: kept}
	slices.SortStableFunc(answers, func(a, b questionAnswer) int { return a.at.Compare(b.at) })

	var deliveries []Delivery
	for _, answer := range answers {
		marked.Delivered = append(marked.Delivered, answer.mark)
		delivery := Delivery{Stream: answeredStream, Cursor: Cursor{Delivered: append([]string(nil), marked.Delivered...)}}
		// A question filed before the channel was reporting was never said in
		// its thread, so its answer is not said there either.
		if predates(since, answer.question.RecordedAt) || predates(since, answer.at) {
			deliveries = append(deliveries, delivery)
			continue
		}
		notification, err := notify.FromQuestionAnswered(notify.QuestionAnswer{Question: answer.question, Title: questionTitle(answer.question), Says: answer.says, At: answer.at})
		if err != nil {
			f.say("the answer to a question about an epic's scope could not be addressed and was not said: %v", err)
			deliveries = append(deliveries, delivery)
			continue
		}
		delivery.Notification = notification
		deliveries = append(deliveries, delivery)
	}
	if len(deliveries) == 0 && strings.Join(kept, "\n") != strings.Join(cursor.Delivered, "\n") {
		return []Delivery{{Stream: answeredStream, Cursor: marked}}, nil
	}
	return deliveries, nil
}

// answerTo is the first answer recorded to one question after it was filed:
// the operator putting the item in the epic or taking it out, and, for the
// question about an item outside the epic, the Lead Product Manager's handling
// of it. The Lead Product Manager's handling of a question put to the operator
// is her account beside it rather than his answer, so it is not one.
func answerTo(question report.Report, epic, kind string, record epicscope.Record, handlings []report.Handling) (questionAnswer, bool) {
	item := question.WorkItemID
	asked := question.RecordedAt
	var best questionAnswer
	found := false
	consider := func(at time.Time, says string) {
		if at.Before(asked) || found && !at.Before(best.at) {
			return
		}
		best, found = questionAnswer{question: question, says: says, at: at}, true
	}
	if kind == report.HeldDocumentQuestionRun {
		for _, given := range record.Documents {
			if given.DocumentID != epic {
				continue
			}
			said := fmt.Sprintf("The question about whether this document should land now or wait until epic mode ends was answered at %s by %s, from %s, whether he gave it himself or his assistant did for him: %s",
				localMoment(given.At), given.By, given.From, given.Says())
			if words := oneline.Fold(strings.Join(strings.Fields(given.Words), " "), maxAnswerWords); words != "" {
				said += fmt.Sprintf(", with the words %q", words)
			}
			consider(given.At, said+".")
		}
		return best, found
	}
	about := "whether this item belongs in the epic"
	if kind == report.OutsideEpicBlockerRun {
		about = "this item, which is outside the epic and could hold up one of its members,"
	}
	for _, named := range record.Epics {
		if named.WorkItemID != epic {
			continue
		}
		for _, member := range named.Members {
			if member.WorkItemID == item {
				consider(member.AddedAt, operatorAnswer(about, member.AddedAt, "put it in the epic, so it is the epic's work", ""))
			}
		}
		for _, removal := range named.Removed {
			if removal.WorkItemID != item {
				continue
			}
			choice := "take it out of the epic, so the epic is delivered without it"
			if removal.KeptOut {
				choice = "keep it out of the epic"
			}
			consider(removal.RemovedAt, operatorAnswer(about, removal.RemovedAt, choice, removal.Words))
		}
	}
	if kind == report.OutsideEpicBlockerRun {
		for _, handling := range handlings {
			if handling.ReportID != question.ID || handling.Role == report.HarnessReporter {
				continue
			}
			reason := oneline.Fold(strings.Join(strings.Fields(handling.Reason), " "), maxAnswerWords)
			consider(handling.RecordedAt, fmt.Sprintf("The question about %s was answered at %s by the %s: %s",
				about, localMoment(handling.RecordedAt), handling.Role.Title(), reason))
		}
	}
	return best, found
}

// operatorAnswer is the note for an answer given with `yoyo epic add` or
// `yoyo epic remove`.
func operatorAnswer(about string, at time.Time, choice, words string) string {
	said := fmt.Sprintf("The question about %s was answered at %s by the operator, at a terminal, whether he typed it or his assistant did for him: %s",
		about, localMoment(at), choice)
	if words = oneline.Fold(strings.Join(strings.Fields(words), " "), maxAnswerWords); words != "" {
		said += fmt.Sprintf(", with the words %q", words)
	}
	return said + "."
}

// localMoment is a moment in this machine's zone, named.
func localMoment(at time.Time) string {
	return at.Local().Format("2006-01-02 15:04 MST")
}
