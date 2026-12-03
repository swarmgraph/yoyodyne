package chat

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// readingProvider is a provider whose session reads with its tools: before it
// answers, its stream reports each call starting, naming what it read, and
// completing with the size of what came back, as both adapters report them.
type readingProvider struct {
	*fakeBackend
	reads     []string
	resultLen int
}

func (r *readingProvider) Run(ctx context.Context, request backendapi.RunRequest) (backendapi.RunResult, error) {
	sequence := request.LastSequence
	emit := func(eventType execution.EventType, payload map[string]any) error {
		sequence++
		event, err := execution.NewEvent(request.RunID, sequence, fixedClock{}.Now(), eventType, "provider.claude-code", payload)
		if err != nil {
			return err
		}
		return request.EventSink(event)
	}
	for index, read := range r.reads {
		id := "call-" + string(rune('a'+index))
		if err := emit(execution.EventCommandStarted, map[string]any{"tool_use_id": id, "tool": "Read", backendapi.ReadTargetKey: read}); err != nil {
			return backendapi.RunResult{}, err
		}
		if err := emit(execution.EventCommandCompleted, map[string]any{"tool_use_id": id, "is_error": false, "content_bytes": r.resultLen}); err != nil {
			return backendapi.RunResult{}, err
		}
	}
	// A call made inside another returned its result to that call, not to the
	// session, and is not counted.
	if err := emit(execution.EventCommandCompleted, map[string]any{"tool_use_id": "inner", "parent_tool_use_id": "call-a", "content_bytes": 1 << 20}); err != nil {
		return backendapi.RunResult{}, err
	}
	request.LastSequence = sequence
	return r.fakeBackend.Run(ctx, request)
}

// The architect's turn runs in the checkout its message holds and asks the
// adapter for that checkout's reads; every path read and search made is
// recorded on the turn with the commit, and what the reads returned is counted
// in the session's size, so compaction accounts for it.
func TestAnArchitectTurnReadsItsCheckoutAndRecordsWhatItRead(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	checkout := ReadCheckout{Path: "/state/worktrees/architect-main", Branch: "main", Commit: "cccc"}
	reads := []string{"file /state/worktrees/architect-main/internal/chat/chat.go", "search for takeTurn in /state/worktrees/architect-main"}
	provider := &readingProvider{fakeBackend: &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "Checked."}}}, reads: reads, resultLen: 40_000}
	options := architectOptions(t, root, provider)
	options.ReadCheckouts = &fakeReadCheckouts{checkouts: []ReadCheckout{checkout}}
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "Check the design against the code.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	request := provider.requests[0]
	if request.ReadCheckout != checkout.Path || request.WorkingDirectory != options.Repository {
		t.Fatalf("turn named checkout %q in %q, want the checkout %q named for the adapter to move into", request.ReadCheckout, request.WorkingDirectory, checkout.Path)
	}
	if reply.Checkout == nil || !reflect.DeepEqual(reply.Checkout.Reads, reads) {
		t.Fatalf("reply.Checkout = %#v, want the reads %q", reply.Checkout, reads)
	}
	events := eventsOfType(t, root, session, execution.EventCheckoutRead)
	if len(events) != 1 {
		t.Fatalf("read records = %d, want one for the turn", len(events))
	}
	var recorded struct {
		Commit          string   `json:"commit"`
		Reads           []string `json:"reads"`
		ToolResultBytes int      `json:"tool_result_bytes"`
	}
	if err := json.Unmarshal(events[0].Payload, &recorded); err != nil {
		t.Fatal(err)
	}
	if recorded.Commit != "cccc" || !reflect.DeepEqual(recorded.Reads, reads) || recorded.ToolResultBytes != 80_000 {
		t.Fatalf("read record = %+v, want commit cccc, the reads, and 80000 bytes returned", recorded)
	}
	if session.state.ProviderSessionBytes < 80_000 {
		t.Fatalf("session measured %d bytes, want what the reads returned counted in it", session.state.ProviderSessionBytes)
	}
	if session.state.ProviderSessionCheckout != checkout.Path {
		t.Fatalf("session checkout = %q, want the checkout it was opened in", session.state.ProviderSessionCheckout)
	}
}

// What a tool call returns is counted toward compaction for every
// conversation, so a session grown by reads is compacted on the same budget as
// one grown by delivered evidence.
func TestToolResultsCountTowardCompaction(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	provider := &readingProvider{fakeBackend: &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: "Read a lot."},
		// The session is saved from before it is compacted.
		{SessionID: "session-1", FinalText: "Nothing to save."},
		{SessionID: "session-2", FinalText: "Compacted."},
	}}, reads: []string{"file a.go"}, resultLen: 1_200_000}
	options := architectOptions(t, root, provider)
	options.SessionBudgetBytes = 1_000_000
	session := openTestSession(t, options)

	for _, message := range []string{"Read the code.", "And now?"} {
		if _, err := session.Send(context.Background(), message); err != nil {
			t.Fatalf("Send(%q) error = %v", message, err)
		}
	}
	if last := provider.requests[len(provider.requests)-1]; len(provider.requests) != 3 || last.SessionID != "" {
		t.Fatalf("second message took %d invocations and resumed %q, want the session the reads grew past its budget saved and compacted", len(provider.requests)-1, last.SessionID)
	}
	if compacted := eventsOfType(t, root, session, execution.EventSessionCompacted); len(compacted) != 1 {
		t.Fatalf("compactions = %d, want one", len(compacted))
	}
}

// sequencedCheckouts readies the checkout or fails, message by message.
type sequencedCheckouts struct {
	checkout ReadCheckout
	fails    []bool
	prepared int
}

func (s *sequencedCheckouts) Prepare(context.Context) (ReadCheckout, func(), error) {
	index := s.prepared
	s.prepared++
	if index < len(s.fails) && s.fails[index] {
		return ReadCheckout{}, nil, errors.New("the checkout could not be readied")
	}
	return s.checkout, func() {}, nil
}

// A session opened in the repository is not resumed by a turn running in the
// checkout, because the provider keeps a session under the directory it ran in:
// the turn is rebuilt from the record instead, and the session it starts is
// resumed by the next turn in the same checkout.
func TestASessionIsNotResumedFromAnotherDirectory(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	checkouts := &sequencedCheckouts{checkout: ReadCheckout{Path: "/state/worktrees/architect-main", Branch: "main", Commit: "dddd"}, fails: []bool{true}}
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "in-repository", FinalText: "First."},
		{SessionID: "in-checkout", FinalText: "Second."},
		{SessionID: "in-checkout", FinalText: "Third."},
	}}
	options := architectOptions(t, root, provider)
	options.ReadCheckouts = checkouts
	session := openTestSession(t, options)

	for _, message := range []string{"First question.", "Second question.", "Third question."} {
		if _, err := session.Send(context.Background(), message); err != nil {
			t.Fatalf("Send(%q) error = %v", message, err)
		}
	}
	first, second, third := provider.requests[0], provider.requests[1], provider.requests[2]
	if first.WorkingDirectory != options.Repository || first.ReadCheckout != "" {
		t.Fatalf("first turn ran in %q reading %q, want the repository and no checkout", first.WorkingDirectory, first.ReadCheckout)
	}
	if second.SessionID != "" || !strings.Contains(second.Prompt, rebuiltContextHeader) {
		t.Fatalf("second turn resumed %q, want the repository's session left and the conversation rebuilt", second.SessionID)
	}
	if third.SessionID != "in-checkout" {
		t.Fatalf("third turn resumed %q, want the session the checkout's turn started", third.SessionID)
	}
}

// checkoutReadingProvider is a provider whose adapter gives the architect's
// turn reads of its checkout, as Claude Code's does.
type checkoutReadingProvider struct {
	*fakeBackend
}

func (checkoutReadingProvider) GivesCheckoutReads() bool { return true }

// Every architect message holding the checkout tells her, in its own prompt,
// that the checkout exists, at which commit, and what she may do in it, and that
// the repository read block remains the way to cite exact evidence. The commit
// is the one each message holds, so a checkout moved between messages is named
// afresh, and a provider that gives no reads is not offered them.
func TestAnArchitectBriefingNamesItsCheckoutAndKeepsTheReadBlock(t *testing.T) {
	t.Parallel()

	const readBlockLine = "The repository read block, described under \"Reading the repository\" in your instructions, remains the way to cite exact evidence at a recorded commit"
	const toolsLine = "In it you may read files, search file names and contents, and run the Git commands that only read"
	const noToolsLine = "This turn is given no tools to read it"
	tests := []struct {
		name      string
		reads     bool
		wantLine  string
		otherLine string
	}{
		{name: "an adapter that gives reads", reads: true, wantLine: toolsLine, otherLine: noToolsLine},
		{name: "an adapter that gives none", reads: false, wantLine: noToolsLine, otherLine: toolsLine},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			fake := &fakeBackend{results: []backendapi.RunResult{
				{SessionID: "session-1", FinalText: "First."},
				{SessionID: "session-1", FinalText: "Second."},
				{SessionID: "session-1", FinalText: "Third."},
			}}
			var provider Backend = fake
			if test.reads {
				provider = checkoutReadingProvider{fakeBackend: fake}
			}
			options := architectOptions(t, root, provider)
			options.ReadCheckouts = &fakeReadCheckouts{checkouts: []ReadCheckout{
				{Path: "/state/worktrees/architect-main", Branch: "main", Commit: "aaaa1111"},
				{Path: "/state/worktrees/architect-main", Branch: "main", Commit: "bbbb2222"},
			}}
			session := openTestSession(t, options)

			for _, message := range []string{"First question.", "Second question."} {
				if _, err := session.Send(context.Background(), message); err != nil {
					t.Fatalf("Send(%q) error = %v", message, err)
				}
			}
			for index, commit := range []string{"aaaa1111", "bbbb2222"} {
				prompt := fake.requests[index].Prompt
				named := "This message holds a clean checkout of main at commit " + commit + ", kept by the harness at /state/worktrees/architect-main."
				for _, want := range []string{named, test.wantLine, readBlockLine} {
					if !strings.Contains(prompt, want) {
						t.Fatalf("message %d prompt lacks %q:\n%s", index+1, want, prompt)
					}
				}
				if strings.Contains(prompt, test.otherLine) {
					t.Fatalf("message %d prompt carries %q, which does not hold for this adapter", index+1, test.otherLine)
				}
			}
		})
	}
}

// A message holding no checkout is told nothing about one.
func TestAMessageHoldingNoCheckoutIsNotToldOfOne(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "First."}}}
	options := architectOptions(t, root, provider)
	options.ReadCheckouts = &sequencedCheckouts{fails: []bool{true}}
	session := openTestSession(t, options)

	if _, err := session.Send(context.Background(), "A question."); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if prompt := provider.requests[0].Prompt; strings.Contains(prompt, "# Your checkout of the code") {
		t.Fatalf("prompt names a checkout the message does not hold:\n%s", prompt)
	}
}
