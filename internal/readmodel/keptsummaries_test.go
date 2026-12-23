package readmodel

import (
	"errors"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type keptSummariesCalls struct{ asked int }

func (c *keptSummariesCalls) Read() (runstate.SpendLog, error) {
	c.asked++
	return runstate.SpendLog{}, nil
}

type keptSummariesLedger struct{ queries []runstate.SpendQuery }

func (l *keptSummariesLedger) Spend(query runstate.SpendQuery) (runstate.SpendReport, error) {
	l.queries = append(l.queries, query)
	return runstate.SpendReport{}, nil
}

type keptSummariesLogs struct {
	mu    sync.Mutex
	asked map[string][]execution.EventType
}

func (l *keptSummariesLogs) LoggedConversations() ([]string, error) {
	return []string{"chat-a", "chat-b"}, nil
}

func (l *keptSummariesLogs) EventsOfType(conversationID string, types ...execution.EventType) ([]execution.Event, []runstate.SkippedLine, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked[conversationID] = types
	if conversationID == "chat-b" {
		return nil, nil, errors.New("unreadable")
	}
	return nil, nil, nil
}

// The summaries made as a build starts are the ones a status reading reads on
// from: the cost log, the stream spend asked exactly as a status reading asks
// it, and every conversation's log for the types the epic lines read. What
// could not be read is said rather than stopping the rest.
func TestKeepSummariesMakesWhatAStatusReadingReadsOnFrom(t *testing.T) {
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	calls, ledger := &keptSummariesCalls{}, &keptSummariesLedger{}
	logs := &keptSummariesLogs{asked: map[string][]execution.EventType{}}
	failures := KeepSummaries(calls, ledger, logs, now)
	if calls.asked != 1 || len(ledger.queries) != 1 || !reflect.DeepEqual(ledger.queries[0], spendQuery(now)) {
		t.Fatalf("cost log asked %d times, stream spend asked %+v", calls.asked, ledger.queries)
	}
	var asked []string
	for conversationID, types := range logs.asked {
		asked = append(asked, conversationID)
		if len(types) != len(epicLogEvents) {
			t.Fatalf("%s was asked for %v, want %v", conversationID, types, epicLogEvents)
		}
	}
	sort.Strings(asked)
	if len(asked) != 2 || asked[0] != "chat-a" || len(failures) != 1 {
		t.Fatalf("asked %v, failures %v", asked, failures)
	}
	if KeepSummaries(nil, nil, nil, now) != nil {
		t.Fatal("no sources should make nothing and fail nothing")
	}
}
