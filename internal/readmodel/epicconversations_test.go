package readmodel

import (
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// countedLog is a conversation's log that counts its scans and answers only
// the types asked for, as the store does.
type countedLog struct {
	fakeConversations
	events []execution.Event
	scans  int
}

func (l *countedLog) LoggedConversations() ([]string, error) { return []string{"chat-1"}, nil }

func (l *countedLog) EventsOfType(_ string, types ...execution.EventType) ([]execution.Event, []runstate.SkippedLine, error) {
	l.scans++
	var found []execution.Event
	for _, event := range l.events {
		for _, eventType := range types {
			if event.Type == eventType {
				found = append(found, event)
			}
		}
	}
	return found, nil, nil
}

// The documents landed with no run and the questions put to the operator are
// read from one scan of each conversation's log, and each reader is handed
// only the events of the types it asked for, in the log's order.
func TestTheEpicLinesScanEachConversationLogOnce(t *testing.T) {
	t.Parallel()
	log := &countedLog{events: []execution.Event{
		{Type: execution.EventConcernRaised, Sequence: 1},
		{Type: execution.EventDocumentLanded, Sequence: 2},
		{Type: execution.EventConcernAnswered, Sequence: 3},
		{Type: execution.EventDocumentDrafted, Sequence: 4},
	}}
	events := oneScanOfEachLog(log).(ConcernEvents)
	documents, _, _ := events.EventsOfType("chat-1", execution.EventDocumentDrafted, execution.EventDocumentTied, execution.EventDocumentLanded)
	questions, _, _ := events.EventsOfType("chat-1", execution.EventConcernRaised, execution.EventConcernAnswered)
	if len(documents) != 2 || documents[0].Sequence != 2 || documents[1].Sequence != 4 {
		t.Fatalf("the documents' events are %+v", documents)
	}
	if len(questions) != 2 || questions[0].Sequence != 1 || questions[1].Sequence != 3 {
		t.Fatalf("the questions' events are %+v", questions)
	}
	if log.scans != 1 {
		t.Fatalf("the log was scanned %d times for the two readers, want once", log.scans)
	}
}
