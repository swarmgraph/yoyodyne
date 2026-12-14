package readmodel

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// storedConversations is the saved conversations as the fake holds them, with
// their logs read from a real store, as the dashboard reads them.
type storedConversations struct {
	fakeConversations
	*runstate.ConversationStore
}

func (s storedConversations) Recorded() ([]runstate.Conversation, error) {
	return s.fakeConversations.Recorded()
}

func (s storedConversations) InFlight(identity runstate.ConversationIdentity) (bool, error) {
	return s.fakeConversations.InFlight(identity)
}

// The standing reads a conversation log as large as the busiest one the
// harness has written, 280 MB in 117,000 lines with lines of 134 KB among them,
// inside the deadline the dashboard gives it, and reads it again with one more
// line appended inside it too.
func TestTheStandingReadsAConversationLogAsLargeAsTheBusiestInsideItsDeadline(t *testing.T) {
	t.Parallel()
	const conversationID = "chat-9d5975d3dea491428cf7f5882ab19202"
	lines, longEvery := 117_000, 6_000
	if underRace {
		// The race detector makes every byte read several times dearer; a
		// tenth of the log still holds the same mixture of lines.
		lines, longEvery = 11_700, 600
	}
	store, err := runstate.NewConversationStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.Root(), conversationID+".events.jsonl")
	if err := os.MkdirAll(store.Root(), 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := bufio.NewWriterSize(file, 1<<20)
	sequence := uint64(0)
	write := func(eventType execution.EventType, at time.Time, payload any) {
		t.Helper()
		sequence++
		event, err := execution.NewEvent(conversationID, sequence, at, eventType, "test", payload)
		if err != nil {
			t.Fatal(err)
		}
		encoder := json.NewEncoder(writer)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(event); err != nil {
			t.Fatal(err)
		}
	}
	output := map[string]string{"stream": "stdout", "text": strings.Repeat("provider output ", 144)}
	long := map[string]string{"stream": "stdout", "text": strings.Repeat("a tool result as long as the longest one recorded ", 2_680)}
	reply := map[string]string{"text": "Nothing here asks for an epic add."}
	for line := range lines {
		switch {
		case line == lines/2:
			write(execution.EventDocumentDrafted, hours(1), map[string]any{"id": rulingWrite, "write": map[string]any{"action": "create", "answers": []string{stateTwo}, "reason": "the ruling"}})
		case line%longEvery == 0:
			write(execution.EventProcessOutput, hours(1), long)
		case line%20 == 0:
			write(execution.EventAgentMessage, hours(1), reply)
		default:
			write(execution.EventProcessOutput, hours(1), output)
		}
	}
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || !underRace && info.Size() < 275_000_000 {
		t.Fatalf("the log written is %v bytes (%v), smaller than the one it stands for", info.Size(), err)
	}

	b := newStateBench(t)
	b.sources.Remains = targetBranch{}
	b.landed(stateOne)
	b.status(stateTwo, "closed")
	b.check(epicprogress.FoundAllMet, hours(2))
	b.sources.Conversations = storedConversations{
		fakeConversations: fakeConversations{recorded: []runstate.Conversation{{ConversationID: conversationID, Agent: "product-manager", Role: domain.RoleProductManager}}},
		ConversationStore: store,
	}
	member := "Title " + stateTwo + " (" + stateTwo + ")"
	notLanded := "Waiting on the Lead Product Manager: " + member + " was closed without its change having landed"
	started := time.Now()
	b.wants(EpicWorking, notLanded)
	if took := time.Since(started); took > StandingDeadline {
		t.Fatalf("the standing took %s over the log, past its deadline of %s", took, StandingDeadline)
	}

	// The ruling lands, as the conversation records it with no run. The next
	// reading finds it.
	landed, err := execution.NewEvent(conversationID, sequence+1, hours(1), execution.EventDocumentLanded, "test",
		map[string]any{"write_id": rulingWrite, "artifact": rulingDocument, "branch": "main", "commit": mergeCommit, "by": "harness"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.AppendEvent(landed); err != nil {
		t.Fatal(err)
	}
	started = time.Now()
	b.wants(EpicIntegrated, member+" is done: its document "+rulingDocument+" landed on main as commit "+shortCommit(mergeCommit)+", as conversation "+conversationID+" recorded it")
	if took := time.Since(started); took > StandingDeadline {
		t.Fatalf("the standing took %s over the log with one line appended, past its deadline of %s", took, StandingDeadline)
	}
}
