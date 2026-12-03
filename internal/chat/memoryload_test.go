package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func loadBlock(names ...string) string {
	entries := make([]string, 0, len(names))
	for _, name := range names {
		entries = append(entries, `{"action":"load","memory":"`+name+`"}`)
	}
	return memoryBlock(`{"memories":[` + strings.Join(entries, ",") + `]}`)
}

// memoryLoadEvents is every memory.loaded event the conversation recorded.
func memoryLoadEvents(t *testing.T, root string, session *Session) []map[string]any {
	t.Helper()

	var loads []map[string]any
	for _, event := range loadTestEvents(t, root, session) {
		if event.Type != execution.EventMemoryLoaded {
			continue
		}
		var payload map[string]any
		if err := json.Unmarshal(event.Payload, &payload); err != nil {
			t.Fatal(err)
		}
		loads = append(loads, payload)
	}
	return loads
}

// A memory the reply asks to load is handed back in full before the message
// ends, a name the role holds no memory by is told to it, each load is recorded
// by name, revision and size without its text, and what was loaded is not
// carried into the next message.
func TestALoadedMemoryIsHandedBackInTheSameMessageAndAnUnknownOneIsTold(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	memories, err := runstate.NewMemoryStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	const text = "The deploy of the dashboard needs two approvals before it goes out."
	rememberAbout(t, memories, "deploy-notes", "", text, false, time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC))
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: "Let me look at my notes.\n\n" + loadBlock("deploy-notes", "no-such-note")},
		{SessionID: "session-1", FinalText: "It needs two approvals."},
		{SessionID: "session-1", FinalText: "Nothing else."},
	}}
	options := testOptions(t, provider)
	options.Store = newTestStore(t, root)
	options.Memories = memories
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "What does the deploy need?")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(provider.requests) != 2 {
		t.Fatalf("provider turns = %d, want 2: the load is answered in the same message", len(provider.requests))
	}
	if strings.Contains(provider.requests[0].Prompt, text) {
		t.Fatalf("the first turn was given the unmarked memory in full:\n%s", provider.requests[0].Prompt)
	}
	handedBack := provider.requests[1].Prompt
	for _, want := range []string{
		"# Memories you loaded",
		"## deploy-notes (revision 1, 2026-12-03)\n\n" + text,
		`- "no-such-note" was not loaded: you hold no memory by this name`,
		"given for this message only",
	} {
		if !strings.Contains(handedBack, want) {
			t.Errorf("the second turn does not carry %q:\n%s", want, handedBack)
		}
	}
	if len(reply.MemoryLoads) != 1 || len(reply.MemoryLoads[0].Loads) != 2 {
		t.Fatalf("reply.MemoryLoads = %+v, want one round of two", reply.MemoryLoads)
	}
	loaded, unknown := reply.MemoryLoads[0].Loads[0], reply.MemoryLoads[0].Loads[1]
	if !loaded.Loaded || loaded.Revision != 1 || loaded.Bytes != len(text) {
		t.Errorf("the load of deploy-notes = %+v, want revision 1 and %d bytes", loaded, len(text))
	}
	if unknown.Loaded || !strings.Contains(unknown.Failure, "no memory by this name") {
		t.Errorf("the load of an unknown name = %+v, want a refusal naming it", unknown)
	}

	events := memoryLoadEvents(t, root, session)
	if len(events) != 2 {
		t.Fatalf("memory.loaded events = %d, want 2", len(events))
	}
	if events[0]["memory"] != "deploy-notes" || events[0]["loaded"] != true || events[0]["bytes"] != float64(len(text)) || events[0]["revision"] != float64(1) {
		t.Errorf("the record of the load = %v", events[0])
	}
	if events[1]["memory"] != "no-such-note" || events[1]["loaded"] != false || events[1]["failure"] == nil {
		t.Errorf("the record of the unknown load = %v", events[1])
	}
	recorded, _ := json.Marshal(events)
	if strings.Contains(string(recorded), "two approvals") {
		t.Errorf("the conversation's record copies the memory's text: %s", recorded)
	}

	var screen strings.Builder
	session.reportMemoryLoads(&screen, reply)
	for _, want := range []string{
		fmt.Sprintf(`loaded memory "deploy-notes" (revision 1, %d bytes)`, len(text)),
		`could not load memory "no-such-note"`,
	} {
		if !strings.Contains(screen.String(), want) {
			t.Errorf("the operator is not told %q:\n%s", want, screen.String())
		}
	}

	if _, err := session.Send(context.Background(), "Anything else?"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if strings.Contains(provider.requests[2].Prompt, text) {
		t.Errorf("the next message was given what the last one loaded:\n%s", provider.requests[2].Prompt)
	}
}

// A load is written after the writes in the same block, so a memory written and
// loaded together is given as just written.
func TestALoadInTheSameBlockAsAWriteReadsTheWrite(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	memories, err := runstate.NewMemoryStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	block := memoryBlock(`{"memories":[{"action":"remember","memory":"fresh","summary":"What fresh holds","text":"Just concluded this."},{"action":"load","memory":"fresh"}]}`)
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: "Recording and reading back.\n\n" + block},
		{SessionID: "session-1", FinalText: "Done."},
	}}
	options := testOptions(t, provider)
	options.Store = newTestStore(t, root)
	options.Memories = memories
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "Note it.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(provider.requests) != 2 {
		t.Fatalf("provider turns = %d, want 2", len(provider.requests))
	}
	second := provider.requests[1].Prompt
	if !strings.Contains(second, `"fresh": recorded as revision 1`) || !strings.Contains(second, "## fresh (revision 1") || !strings.Contains(second, "Just concluded this.") {
		t.Errorf("the write's result and the loaded memory are not handed back together:\n%s", second)
	}
	if len(reply.Memories) != 1 || !reply.Memories[0].Recorded || len(reply.MemoryLoads) != 1 || !reply.MemoryLoads[0].Loads[0].Loaded {
		t.Errorf("reply = memories %+v, loads %+v", reply.Memories, reply.MemoryLoads)
	}
}

// One round loads at most maxMemoryLoadRoundBytes: memories are loaded in the
// order named, and the first that would pass the bound, and every one after it,
// is not loaded and is said to be.
func TestARoundOfLoadingIsHeldToItsBytes(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	memories, err := runstate.NewMemoryStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	perMemory := runstate.MaxMemoryTextBytes
	fit := maxMemoryLoadRoundBytes / perMemory
	var names []string
	for index := range fit + 1 {
		name := fmt.Sprintf("large-%d", index)
		names = append(names, name)
		rememberAbout(t, memories, name, "", strings.Repeat(string(rune('a'+index)), perMemory), false, at.Add(time.Duration(index)*time.Minute))
	}
	rememberAbout(t, memories, "small", "", "A small one.", false, at)
	names = append(names, "small")

	options := testOptions(t, &fakeBackend{})
	options.Store = newTestStore(t, root)
	options.Memories = memories
	session := openTestSession(t, options)
	rounds := 0
	round := session.performMemoryLoads(names, &rounds)
	if round.Problem != "" || len(round.Loads) != len(names) {
		t.Fatalf("round = %+v", round)
	}
	used := 0
	for index, load := range round.Loads {
		if want := index < fit; load.Loaded != want {
			t.Errorf("%s loaded = %v, want %v (%s)", load.Memory, load.Loaded, want, load.Failure)
		}
		if load.Loaded {
			used += load.Bytes
		} else if !strings.Contains(load.Failure, fmt.Sprintf("at most %d bytes", maxMemoryLoadRoundBytes)) {
			t.Errorf("%s was refused for %q, want the round's bound", load.Memory, load.Failure)
		}
	}
	if used > maxMemoryLoadRoundBytes {
		t.Errorf("the round loaded %d bytes, bound is %d", used, maxMemoryLoadRoundBytes)
	}
}

// One message loads at most maxMemoryLoadRounds times. A load asked for after
// that is refused, recorded on the reply, and not handed back, and the message
// ends on the closing turn the budget allows.
func TestAMessageLoadsAtMostTwice(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	memories, err := runstate.NewMemoryStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	rememberAbout(t, memories, "notes", "", "Some notes.", false, time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC))
	again := "Again.\n\n" + loadBlock("notes")
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: again},
		{SessionID: "session-1", FinalText: again},
		{SessionID: "session-1", FinalText: again},
		{SessionID: "session-1", FinalText: "Unreached."},
	}}
	options := testOptions(t, provider)
	options.Store = newTestStore(t, root)
	options.Memories = memories
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "Read your notes.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(provider.requests) != 3 {
		t.Fatalf("provider turns = %d, want 3: two loads and the closing turn", len(provider.requests))
	}
	if len(reply.MemoryLoads) != 3 {
		t.Fatalf("reply.MemoryLoads = %+v, want three rounds", reply.MemoryLoads)
	}
	if problem := reply.MemoryLoads[2].Problem; !strings.Contains(problem, fmt.Sprintf("at most %d times", maxMemoryLoadRounds)) {
		t.Errorf("the third load's problem = %q, want the message's bound", problem)
	}
	if !strings.Contains(provider.requests[2].Prompt, "This is the last turn this message may take") {
		t.Errorf("the turn after the second load is not the closing turn:\n%s", provider.requests[2].Prompt)
	}
}

// A load names only the memory, and a block names at most ten; neither counts
// against the four writes, and the save turn before a compaction reads the
// writes and leaves the loads.
func TestALoadIsReadStrictly(t *testing.T) {
	t.Parallel()

	for name, payload := range map[string]string{
		"load with text":  `{"memories":[{"action":"load","memory":"a","text":"b"}]}`,
		"load with mark":  `{"memories":[{"action":"load","memory":"a","every_turn":true}]}`,
		"load bad name":   `{"memories":[{"action":"load","memory":"Not A Name"}]}`,
		"too many loads":  `{"memories":[` + strings.Repeat(`{"action":"load","memory":"a"},`, MaxMemoryLoadsPerBlock) + `{"action":"load","memory":"a"}]}`,
		"unknown actions": `{"memories":[{"action":"read","memory":"a"}]}`,
	} {
		if _, _, _, err := extractMemoryBlock("prose\n\n" + memoryBlock(payload)); err == nil {
			t.Errorf("%s: extractMemoryBlock() accepted %s", name, payload)
		}
	}
	writes := strings.Repeat(`{"action":"remember","memory":"a","summary":"What a holds","text":"b"},`, MaxMemoryWritesPerTurn)
	loads := strings.Repeat(`{"action":"load","memory":"c"},`, MaxMemoryLoadsPerBlock)
	payload := `{"memories":[` + strings.TrimSuffix(writes+loads, ",") + `]}`
	prose, gotWrites, gotLoads, err := extractMemoryBlock("prose\n\n" + memoryBlock(payload))
	if err != nil || prose != "prose" || len(gotWrites) != MaxMemoryWritesPerTurn || len(gotLoads) != MaxMemoryLoadsPerBlock {
		t.Fatalf("extractMemoryBlock() = %q, %d writes, %d loads, %v", prose, len(gotWrites), len(gotLoads), err)
	}
	_, saved, err := extractMemoryWrites("prose\n\n" + memoryBlock(payload))
	if err != nil || len(saved) != MaxMemoryWritesPerTurn {
		t.Fatalf("extractMemoryWrites() = %d writes, %v; want the writes alone", len(saved), err)
	}
}

// The contract tells every role that keeps a memory how to load one, in the
// bounds the harness holds.
func TestTheMemoryContractSaysHowToLoadAMemory(t *testing.T) {
	t.Parallel()

	for _, want := range []string{
		"listed by its summary only",
		`{"action":"load","memory":"short-lowercase-name"}`,
		"Memories you loaded",
		"is not carried into your next turn",
	} {
		if !strings.Contains(memoryContract, want) {
			t.Errorf("the contract does not say %q", want)
		}
	}
	if MaxMemoryLoadsPerBlock != 10 || !strings.Contains(memoryContract, "at most ten memories in one block") {
		t.Errorf("the contract's load bound does not match MaxMemoryLoadsPerBlock = %d", MaxMemoryLoadsPerBlock)
	}
	if maxMemoryLoadRounds != 2 || !strings.Contains(memoryContract, "one message loads at most twice") {
		t.Errorf("the contract's round bound does not match maxMemoryLoadRounds = %d", maxMemoryLoadRounds)
	}
	if maxMemoryLoadRoundBytes != 32<<10 || !strings.Contains(memoryContract, "at most 32 KiB in one load") {
		t.Errorf("the contract's round size does not match maxMemoryLoadRoundBytes = %d", maxMemoryLoadRoundBytes)
	}
	for _, role := range ConversationalRoles() {
		authority, _ := AuthorityFor(role)
		if authority.Memory && !strings.Contains(authority.Contract, `{"action":"load","memory":"short-lowercase-name"}`) {
			t.Errorf("the %s keeps a memory and is not told how to load one", role)
		}
	}
}
