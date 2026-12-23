package readmodel

import (
	"slices"
	"sync"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// epicLogEvents is every type of event the epic lines read from the
// conversations' logs: the documents landed with no run (epicdocuments.go) and
// the questions put to the operator (epicstate.go).
var epicLogEvents = []execution.EventType{
	execution.EventDocumentDrafted, execution.EventDocumentTied, execution.EventDocumentLanded,
	execution.EventConcernRaised, execution.EventConcernAnswered,
}

// epicConversations is the conversations as one reading of the epic lines
// reads them: each conversation's log is scanned once for every type the
// lines read, and each asker is handed the events of the types it asked for,
// in the log's order. The two readers used to scan every log once each, and
// on a product whose logs run to a gigabyte that was a second whole reading.
type epicConversations struct {
	Conversations
	events ConcernEvents
	mu     sync.Mutex
	logs   map[string]scannedLog
	// first scans every logged conversation's log at once, a few at a time,
	// the first time any is asked for: both readers walk every log, and the
	// logs are separate files.
	first sync.Once
	// scans counts the logs read from disk, for the test that holds this to
	// one each.
	scans int
}

type scannedLog struct {
	events []execution.Event
	err    error
}

// scanningEpicLogsEarly is the sources with the conversations' logs scanned
// for the epic lines from now, beside the rest of the reading, while epic mode
// is on: the lines read every log, and waiting to start until the reading
// reached them put the whole scan on the reading's time. With epic mode off
// the lines read no log, so none is scanned.
func (s Sources) scanningEpicLogsEarly() Sources {
	records, ok := s.Epics.(epicRecords)
	if !ok || s.epicLogs != nil {
		return s
	}
	if named, err := records.Named(); err != nil || !named.On() {
		return s
	}
	if logs, ok := oneScanOfEachLog(s.Conversations).(*epicConversations); ok {
		s.epicLogs = logs
		go logs.first.Do(logs.scanAll)
	}
	return s
}

// epicConversationsOf is the conversations the epic lines read: the scan the
// reading began, where it began one.
func epicConversationsOf(sources Sources) Conversations {
	if sources.epicLogs != nil {
		return sources.epicLogs
	}
	return oneScanOfEachLog(sources.Conversations)
}

// oneScanOfEachLog is conversations reading each log once for the epic lines,
// where it can read logs at all.
func oneScanOfEachLog(conversations Conversations) Conversations {
	if already, scanning := conversations.(*epicConversations); scanning {
		return already
	}
	events, can := conversations.(ConcernEvents)
	if !can {
		return conversations
	}
	return &epicConversations{Conversations: conversations, events: events, logs: map[string]scannedLog{}}
}

func (c *epicConversations) LoggedConversations() ([]string, error) {
	return c.events.LoggedConversations()
}

// logScansAtOnce is how many conversation logs are scanned at once.
const logScansAtOnce = 4

// scanAll scans every logged conversation's log, logScansAtOnce at a time. A
// listing that fails scans nothing here, and each log is scanned when asked.
func (c *epicConversations) scanAll() {
	logged, err := c.events.LoggedConversations()
	if err != nil {
		return
	}
	next := make(chan string)
	var scanning sync.WaitGroup
	for range min(logScansAtOnce, len(logged)) {
		scanning.Add(1)
		go func() {
			defer scanning.Done()
			for conversationID := range next {
				var scanned scannedLog
				scanned.events, _, scanned.err = c.events.EventsOfType(conversationID, epicLogEvents...)
				c.mu.Lock()
				c.scans++
				c.logs[conversationID] = scanned
				c.mu.Unlock()
			}
		}()
	}
	for _, conversationID := range logged {
		next <- conversationID
	}
	close(next)
	scanning.Wait()
}

// EventsOfType answers from the one scan where every type asked for is one it
// reads, and asks the log itself otherwise. What it skipped is not handed on:
// the epic lines read past it.
func (c *epicConversations) EventsOfType(conversationID string, types ...execution.EventType) ([]execution.Event, []runstate.SkippedLine, error) {
	for _, eventType := range types {
		if !slices.Contains(epicLogEvents, eventType) {
			return c.events.EventsOfType(conversationID, types...)
		}
	}
	c.first.Do(c.scanAll)
	c.mu.Lock()
	scanned, read := c.logs[conversationID]
	if !read {
		c.scans++
		scanned.events, _, scanned.err = c.events.EventsOfType(conversationID, epicLogEvents...)
		c.logs[conversationID] = scanned
	}
	c.mu.Unlock()
	if scanned.err != nil {
		return nil, nil, scanned.err
	}
	var asked []execution.Event
	for _, event := range scanned.events {
		if slices.Contains(types, event.Type) {
			asked = append(asked, event)
		}
	}
	return asked, nil, nil
}
