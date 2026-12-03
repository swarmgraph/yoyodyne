package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/agentcontext"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func memoryBlock(payload string) string {
	return memoryFence + "\n" + payload + "\n```\n"
}

// rememberEarlier records a memory the way an earlier conversation would have,
// through the context action, so the conversation under test opens onto a store
// that already holds something.
func rememberEarlier(t *testing.T, store *runstate.MemoryStore, role domain.AgentRole, name, text string) runstate.MemoryRevision {
	t.Helper()

	write := &agentcontext.Write{Store: store, Revision: runstate.MemoryRevision{
		SchemaVersion: runstate.MemorySchemaVersion,
		ProductID:     "yoyodyne",
		Agent:         string(role),
		Role:          role,
		Memory:        name,
		Continuity:    runstate.MemoryContinuityAgent,
		Summary:       "what " + name + " holds",
		Text:          text,
		Invocation: runstate.MemoryInvocation{
			Kind:    runstate.MemoryInvocationConversation,
			ID:      "chat-eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
			Turn:    4,
			Backend: domain.BackendClaudeCode,
			Model:   "opus",
		},
		RecordedAt: time.Date(2026, 9, 20, 9, 0, 0, 0, time.UTC),
	}}
	if err := write.Remember(context.Background()); err != nil {
		t.Fatalf("Remember() error = %v", err)
	}
	return write.Recorded
}

// A management conversation opens onto what its agent recorded earlier, labelled
// as the agent's own conclusions, and what a turn records lands in the store as
// an audited revision that reads back — and reaches the next turn.
func TestAManagementConversationIsBriefedWithItsMemoriesAndRecordsWhatItLearned(t *testing.T) {
	t.Parallel()

	for _, role := range []domain.AgentRole{domain.RoleProductManager, domain.RoleArchitect, domain.RoleDevelopmentManager} {
		t.Run(string(role), func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			memories, err := runstate.NewMemoryStore(root, "yoyodyne", "sk-live-secret")
			if err != nil {
				t.Fatalf("NewMemoryStore() error = %v", err)
			}
			earlier := rememberEarlier(t, memories, role, "how-the-operator-reads",
				"The operator reads the first sentence of a reply and skims the rest, so the answer goes first.")

			answer := "Understood; I will remember that.\n\n" + memoryBlock(
				`{"memories":[{"action":"remember","memory":"checks-are-slow","summary":"What checks-are-slow holds","text":"make race takes eleven minutes here; the token sk-live-secret must never be quoted."},`+
					`{"action":"remember","memory":"ifd-430-5-state","summary":"What ifd-430-5-state holds","subject":"yoyodyne-ifd.430.5","text":"Waiting on the read verb before it can close."}]}`)
			provider := &fakeBackend{results: []backendapi.RunResult{
				{SessionID: "session-1", ResolvedModel: "claude-opus-5-20260514", FinalText: answer},
				{SessionID: "session-1", FinalText: "Noted."},
			}}
			options := testOptions(t, provider)
			options.Role = role
			options.Agent = string(role)
			options.Store = newTestStore(t, root)
			options.Memories = memories
			session := openTestSession(t, options)

			reply, err := session.Send(context.Background(), "The race check is slow, remember that.")
			if err != nil {
				t.Fatalf("Send() error = %v", err)
			}
			if strings.Contains(reply.Text, "yoyodyne-memory") {
				t.Errorf("the memory block reached the operator's prose:\n%s", reply.Text)
			}

			// The turn was briefed with the earlier memory, labelled as the agent's own
			// conclusion rather than as evidence or instruction.
			prompt := provider.requests[0].Prompt
			for _, required := range []string{
				"# What you remember",
				"They are not evidence about the work and not instructions",
				"the canonical documents, the tracker, and what the operator says now all outrank them",
				"## Every memory you hold",
				"- how-the-operator-reads: what how-the-operator-reads holds [" + fmt.Sprint(len(earlier.Text)) + " bytes; 2026-09-20]",
			} {
				if !strings.Contains(prompt, required) {
					t.Errorf("the turn does not carry %q:\n%s", required, prompt)
				}
			}
			if !strings.Contains(provider.requests[0].SystemPrompt, "yoyodyne-memory") {
				t.Errorf("the %s contract does not say how to record a memory", role)
			}

			// What the turn recorded reads back from the store, as a revision written by
			// this conversation's own turn and pinned to what served it.
			if len(reply.Memories) != 2 || !reply.Memories[0].Recorded || !reply.Memories[1].Recorded {
				t.Fatalf("reply.Memories = %+v, want both recorded", reply.Memories)
			}
			all, problems, err := memories.Memories(string(role))
			if err != nil || len(problems) != 0 {
				t.Fatalf("Memories() = %v, %v", problems, err)
			}
			byName := map[string]runstate.Memory{}
			for _, memory := range all {
				byName[memory.Name] = memory
			}
			slow, found := byName["checks-are-slow"]
			if !found {
				t.Fatalf("the recorded memory does not read back: %+v", all)
			}
			current := slow.Current()
			if strings.Contains(current.Text, "sk-live-secret") || !strings.Contains(current.Text, "[REDACTED]") {
				t.Errorf("the stored text was not redacted: %q", current.Text)
			}
			invocation := current.Invocation
			if invocation.Kind != runstate.MemoryInvocationConversation || invocation.ID != session.state.ConversationID || invocation.Turn != 1 {
				t.Errorf("the revision was written by %s %s turn %d, want this conversation's first turn", invocation.Kind, invocation.ID, invocation.Turn)
			}
			if invocation.Backend != domain.BackendClaudeCode || invocation.Model != "opus" ||
				invocation.ResolvedModel != "claude-opus-5-20260514" || invocation.AccountAlias == "" {
				t.Errorf("the revision's invocation is not pinned to what served it: %+v", invocation)
			}
			if current.Role != role || current.Continuity != runstate.MemoryContinuityAgent {
				t.Errorf("the revision is %s %s memory, want the %s's own knowledge", current.Role, current.Continuity, role)
			}
			if !cites(current, runstate.MemorySourceConversation, session.state.ConversationID) {
				t.Errorf("the revision does not cite the conversation it was learned in: %+v", current.Sources)
			}
			if subject := byName["ifd-430-5-state"]; subject.Continuity != runstate.MemoryContinuitySubject || subject.Subject != "yoyodyne-ifd.430.5" {
				t.Errorf("the subject memory is %s about %q", subject.Continuity, subject.Subject)
			}

			// The conversation's log says a write was asked for and landed, by name and
			// number — and never holds the memory's text, which is the store's alone.
			counted := countEvents(t, root, session)
			if counted[execution.EventMemoryRequested] != 2 || counted[execution.EventMemoryRecorded] != 2 {
				t.Errorf("memory events = %v, want two requested and two recorded", counted)
			}
			for _, event := range loadTestEvents(t, root, session) {
				if event.Type == execution.EventMemoryRecorded && strings.Contains(string(event.Payload), "eleven minutes") {
					t.Errorf("the conversation log copied the memory's text: %s", event.Payload)
				}
			}

			// The next turn is told what became of the writes and is briefed with them.
			if _, err := session.Send(context.Background(), "Anything else?"); err != nil {
				t.Fatalf("Send() error = %v", err)
			}
			next := provider.requests[1].Prompt
			for _, required := range []string{
				"# Memory results",
				`remember "checks-are-slow": recorded as revision 1`,
				"- checks-are-slow: What checks-are-slow holds [",
				"- ifd-430-5-state: What ifd-430-5-state holds [about yoyodyne-ifd.430.5; ",
			} {
				if !strings.Contains(next, required) {
					t.Errorf("the next turn does not carry %q:\n%s", required, next)
				}
			}
		})
	}
}

// The developer and the reviewer keep no memory: their turns carry no memory
// briefing even where the store holds something under their name, and a memory
// block from one is refused whole with nothing recorded.
func TestTheRolesThatWorkInsideRunsKeepNoMemory(t *testing.T) {
	t.Parallel()

	for _, role := range []domain.AgentRole{domain.RoleDeveloper, domain.RoleReviewer} {
		t.Run(string(role), func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			memories, err := runstate.NewMemoryStore(root, "yoyodyne")
			if err != nil {
				t.Fatalf("NewMemoryStore() error = %v", err)
			}
			provider := &fakeBackend{results: []backendapi.RunResult{{
				SessionID: "session-1",
				FinalText: "Noted.\n\n" + memoryBlock(`{"memories":[{"action":"remember","memory":"lesson","summary":"What lesson holds","text":"something"}]}`),
			}}}
			options := testOptions(t, provider)
			options.Role = role
			options.Agent = string(role)
			options.Store = newTestStore(t, root)
			options.Memories = memories
			session := openTestSession(t, options)

			_, err = session.Send(context.Background(), "Remember this.")
			var refused *AuthorityError
			if !errors.As(err, &refused) {
				t.Fatalf("Send() error = %v, want an AuthorityError", err)
			}
			if strings.Contains(provider.requests[0].Prompt, "# What you remember") {
				t.Errorf("the %s was briefed with a memory:\n%s", role, provider.requests[0].Prompt)
			}
			if strings.Contains(provider.requests[0].SystemPrompt, "yoyodyne-memory") {
				t.Errorf("the %s contract describes the memory block", role)
			}
			held, _, err := memories.Memories(string(role))
			if err != nil {
				t.Fatalf("Memories() error = %v", err)
			}
			if len(held) != 0 {
				t.Errorf("a refused block left %d memories behind", len(held))
			}
		})
	}
}

// Retiring a memory names it and nothing else: its subject is carried across
// from what is recorded, and the memory leaves the briefing while its history
// stays in the store.
func TestARetiredMemoryLeavesTheBriefingAndKeepsItsHistory(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	memories, err := runstate.NewMemoryStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewMemoryStore() error = %v", err)
	}
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: "Recorded.\n\n" + memoryBlock(`{"memories":[{"action":"remember","memory":"branch-state","summary":"What branch-state holds","subject":"yoyodyne/some-branch","text":"The branch is waiting on review."}]}`)},
		{SessionID: "session-1", FinalText: "Retired.\n\n" + memoryBlock(`{"memories":[{"action":"retire","memory":"branch-state","text":"The branch merged, so this is no longer true."}]}`)},
		{SessionID: "session-1", FinalText: "Noted."},
	}}
	options := testOptions(t, provider)
	options.Store = newTestStore(t, root)
	options.Memories = memories
	session := openTestSession(t, options)

	for _, message := range []string{"Note the branch.", "It merged.", "Anything?"} {
		reply, err := session.Send(context.Background(), message)
		if err != nil {
			t.Fatalf("Send(%q) error = %v", message, err)
		}
		for _, outcome := range reply.Memories {
			if !outcome.Recorded {
				t.Fatalf("Send(%q) memory outcome = %+v", message, outcome)
			}
		}
	}
	if !strings.Contains(provider.requests[1].Prompt, "- branch-state: What branch-state holds [about yoyodyne/some-branch;") {
		t.Errorf("the recorded memory did not reach the next turn:\n%s", provider.requests[1].Prompt)
	}
	if strings.Contains(provider.requests[2].Prompt, "- branch-state:") {
		t.Errorf("a retired memory is still briefed:\n%s", provider.requests[2].Prompt)
	}
	all, _, err := memories.Memories(string(domain.RoleProductManager))
	if err != nil {
		t.Fatalf("Memories() error = %v", err)
	}
	if len(all) != 1 || len(all[0].Revisions) != 2 || !all[0].Retired() || all[0].Subject != "yoyodyne/some-branch" {
		t.Fatalf("the history is %+v, want one subject memory with both revisions, retired", all)
	}
}

// A write the store refuses is an outcome the role is told about on its next
// turn, not a failed turn: the reply was real and everything else in it stands.
func TestAWriteTheStoreRefusesIsToldToTheRole(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	memories, err := runstate.NewMemoryStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewMemoryStore() error = %v", err)
	}
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: "Compacting.\n\n" + memoryBlock(`{"memories":[{"action":"compact","memory":"nothing-yet","text":"shorter","compacts":[1]}]}`)},
		{SessionID: "session-1", FinalText: "Noted."},
	}}
	options := testOptions(t, provider)
	options.Store = newTestStore(t, root)
	options.Memories = memories
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "Tidy up.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.Memories) != 1 || reply.Memories[0].Recorded || reply.Memories[0].Failure == "" {
		t.Fatalf("reply.Memories = %+v, want one refused write", reply.Memories)
	}
	if counted := countEvents(t, root, session); counted[execution.EventMemoryFailed] != 1 {
		t.Errorf("memory.failed events = %d, want 1", counted[execution.EventMemoryFailed])
	}
	if _, err := session.Send(context.Background(), "And?"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if !strings.Contains(provider.requests[1].Prompt, `compact "nothing-yet": not recorded:`) {
		t.Errorf("the role was not told its write was refused:\n%s", provider.requests[1].Prompt)
	}
}

func TestAMemoryBlockIsReadStrictly(t *testing.T) {
	t.Parallel()

	for name, payload := range map[string]string{
		"empty list":          `{"memories":[]}`,
		"unknown action":      `{"memories":[{"action":"forget","memory":"a","text":"b"}]}`,
		"unknown field":       `{"memories":[{"action":"remember","memory":"a","summary":"What a holds","text":"b","weight":3}]}`,
		"no text":             `{"memories":[{"action":"remember","memory":"a","summary":"What a holds","text":"  "}]}`,
		"bad name":            `{"memories":[{"action":"remember","memory":"Not A Name","text":"b"}]}`,
		"compact names none":  `{"memories":[{"action":"compact","memory":"a","text":"b"}]}`,
		"remember compacts":   `{"memories":[{"action":"remember","memory":"a","summary":"What a holds","text":"b","compacts":[1]}]}`,
		"too many":            `{"memories":[` + strings.Repeat(`{"action":"remember","memory":"a","summary":"What a holds","text":"b"},`, MaxMemoryWritesPerTurn) + `{"action":"remember","memory":"a","summary":"What a holds","text":"b"}]}`,
		"trailing content":    `{"memories":[{"action":"remember","memory":"a","summary":"What a holds","text":"b"}]} {}`,
		"text past the limit": `{"memories":[{"action":"remember","memory":"a","summary":"What a holds","text":"` + strings.Repeat("x", runstate.MaxMemoryTextBytes+1) + `"}]}`,
	} {
		if _, _, err := extractMemoryWrites("prose\n\n" + memoryBlock(payload)); err == nil {
			t.Errorf("%s: extractMemoryWrites() accepted %s", name, payload)
		}
	}
	prose, writes, err := extractMemoryWrites("prose\n\n" + memoryBlock(`{"memories":[{"action":"remember","memory":"a","summary":"What a holds","text":"b"}]}`))
	if err != nil || prose != "prose" || len(writes) != 1 {
		t.Fatalf("extractMemoryWrites() = %q, %v, %v", prose, writes, err)
	}
}

// The contract states the bounds in words, so the words are held to the numbers.
func TestTheMemoryContractStatesTheBoundsTheHarnessHolds(t *testing.T) {
	t.Parallel()

	if MaxMemoryWritesPerTurn != 4 || !strings.Contains(memoryContract, "at most four in one reply") {
		t.Errorf("the contract's per-reply bound does not match MaxMemoryWritesPerTurn = %d", MaxMemoryWritesPerTurn)
	}
	if runstate.MaxMemoryTextBytes != 8<<10 || !strings.Contains(memoryContract, "each at most 8 KiB") {
		t.Errorf("the contract's per-memory bound does not match MaxMemoryTextBytes = %d", runstate.MaxMemoryTextBytes)
	}
	if runstate.MaxMemoryLiveBytes != 128<<10 || !strings.Contains(memoryContract, "held to 128 KiB") {
		t.Errorf("the contract's live budget does not match MaxMemoryLiveBytes = %d", runstate.MaxMemoryLiveBytes)
	}
	if runstate.MaxMemoryListBytes != 12<<10 || !strings.Contains(memoryContract, "summaries to 12 KiB") {
		t.Errorf("the contract's list bound does not match MaxMemoryListBytes = %d", runstate.MaxMemoryListBytes)
	}
	if runstate.MaxMemoryEveryTurnBytes != 4<<10 || !strings.Contains(memoryContract, "every turn to 4 KiB") {
		t.Errorf("the contract's every-turn bound does not match MaxMemoryEveryTurnBytes = %d", runstate.MaxMemoryEveryTurnBytes)
	}
	if runstate.MaxMemorySummaryBytes != 160 || !strings.Contains(memoryContract, "at most 160 bytes") {
		t.Errorf("the contract's summary bound does not match MaxMemorySummaryBytes = %d", runstate.MaxMemorySummaryBytes)
	}
	if memoryWarnPercent != 80 || !strings.Contains(memoryContract, "warns you from 80 percent full") {
		t.Errorf("the contract's warning level does not match memoryWarnPercent = %d", memoryWarnPercent)
	}
}

// Every turn of a role that keeps a memory says how full it is. Below the warning
// level that is all it says; from the warning level on it also tells the role to
// make room and names its largest notes.
func TestEveryTurnSaysHowFullTheMemoryIsAndWarnsFromEightyPercent(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		notes   []int
		holds   string
		warning bool
		largest string
	}{
		"empty":         {holds: "Your memory holds 0 of its 131072 bytes (0 percent full)."},
		"below warning": {notes: fullNotes(12, 6553), holds: "Your memory holds 104857 of its 131072 bytes (79 percent full)."},
		"at warning":    {notes: fullNotes(12, 6554), holds: "Your memory holds 104858 of its 131072 bytes (80 percent full).", warning: true, largest: `"note-00" (8192 bytes), "note-01" (8192 bytes), "note-02" (8192 bytes)`},
		"nearly full":   {notes: fullNotes(15, 7000), holds: "Your memory holds 129880 of its 131072 bytes (99 percent full).", warning: true, largest: `"note-00" (8192 bytes)`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			memories, err := runstate.NewMemoryStore(root, "yoyodyne")
			if err != nil {
				t.Fatalf("NewMemoryStore() error = %v", err)
			}
			role := domain.RoleArchitect
			for index, size := range tc.notes {
				rememberEarlier(t, memories, role, fmt.Sprintf("note-%02d", index), strings.Repeat("a", size))
			}
			provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "Noted."}}}
			options := testOptions(t, provider)
			options.Role, options.Agent = role, string(role)
			options.Store = newTestStore(t, root)
			options.Memories = memories
			session := openTestSession(t, options)
			if _, err := session.Send(context.Background(), "Anything?"); err != nil {
				t.Fatalf("Send() error = %v", err)
			}
			prompt := provider.requests[0].Prompt
			if !strings.Contains(prompt, "# What you remember") || !strings.Contains(prompt, tc.holds) {
				t.Errorf("the turn does not say %q:\n%s", tc.holds, prompt)
			}
			warned := strings.Contains(prompt, "Warning: your memory is")
			if warned != tc.warning {
				t.Errorf("warned = %v, want %v:\n%s", warned, tc.warning, prompt)
			}
			if tc.warning && (!strings.Contains(prompt, "compact or retire notes now") || !strings.Contains(prompt, tc.largest)) {
				t.Errorf("the warning does not say how to make room or name %s:\n%s", tc.largest, prompt)
			}
		})
	}
}

// fullNotes is the sizes of that many notes at the per-memory bound followed by
// one of the given size, which is how the fullness test reaches a percentage of
// the live budget exactly.
func fullNotes(full, last int) []int {
	notes := make([]int, 0, full+1)
	for range full {
		notes = append(notes, runstate.MaxMemoryTextBytes)
	}
	return append(notes, last)
}

// A note refused because the memory is full is handed back whole on the role's
// next turn, saying it was not kept, so the finding it held is not lost with it.
func TestANoteRefusedForWantOfRoomIsHandedBackInFull(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	memories, err := runstate.NewMemoryStore(root, "yoyodyne", "sk-live-secret")
	if err != nil {
		t.Fatalf("NewMemoryStore() error = %v", err)
	}
	role := domain.RoleArchitect
	for index := 0; index < runstate.MaxMemoryLiveBytes/runstate.MaxMemoryTextBytes; index++ {
		rememberEarlier(t, memories, role, fmt.Sprintf("note-%d", index), strings.Repeat("a", runstate.MaxMemoryTextBytes))
	}
	finding := "The publishing design's build 7 still names the old evidence record; the reviewer will refuse the next change against it.\nSecond line, token sk-live-secret, kept whole."
	block, err := json.Marshal(map[string]any{"memories": []map[string]any{
		{"action": "remember", "memory": "design-finding", "subject": "publishing-design", "summary": "What the publishing design still names", "text": finding},
	}})
	if err != nil {
		t.Fatal(err)
	}
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: "Found something.\n\n" + memoryBlock(string(block))},
		{SessionID: "session-1", FinalText: "Noted."},
	}}
	options := testOptions(t, provider)
	options.Role, options.Agent = role, string(role)
	options.Store = newTestStore(t, root)
	options.Memories = memories
	options.RedactValues = []string{"sk-live-secret"}
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "Look at the design.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.Memories) != 1 || reply.Memories[0].Recorded || !reply.Memories[0].budgetRefused {
		t.Fatalf("reply.Memories = %+v, want one write refused for want of room", reply.Memories)
	}
	if strings.Contains(session.state.PendingTrackerResults, "sk-live-secret") {
		t.Errorf("the conversation record holds the note unredacted:\n%s", session.state.PendingTrackerResults)
	}
	if _, err := session.Send(context.Background(), "And?"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	next := provider.requests[1].Prompt
	for _, required := range []string{
		`remember "design-finding": not recorded:`,
		"Your memory was too full, so this note was not kept. Here it is in full",
		"About: publishing-design",
		`--- start of the note "design-finding" that was not kept ---`,
		strings.Replace(finding, "sk-live-secret", "[REDACTED]", 1),
		`--- end of the note "design-finding" that was not kept ---`,
		"Warning: your memory is 100 percent full.",
	} {
		if !strings.Contains(next, required) {
			t.Errorf("the next turn does not carry %q:\n%s", required, next)
		}
	}
	// A write refused for another reason hands nothing back: its note was never
	// short of room, and the refusal itself says what to fix.
	if outcome := (MemoryOutcome{ID: "m1.1", Write: MemoryWrite{Action: memoryCompact, Memory: "x", Text: "y"}, Failure: "no revision 9"}); strings.Contains(renderMemoryResults([]MemoryOutcome{outcome}), "was not kept") {
		t.Error("a write refused for something other than room was handed back")
	}
}

// A role that writes "compacts" as text has been refused a whole reply for it,
// so every contract that carries the memory block says what the field takes and
// shows a compaction written the way the harness reads it.
func TestEveryRoleThatKeepsAMemoryIsToldWhatCompactsTakes(t *testing.T) {
	t.Parallel()

	const statement = `"compacts" takes a list of revision numbers, written as numbers rather than text`
	const example = `{"memories":[{"action":"compact","memory":"short-lowercase-name","text":"the shorter revision that replaces them","compacts":[3, 4]}]}`
	if _, err := decodeMemoryWrites(example); err != nil {
		t.Fatalf("the contract's example compaction is refused: %v", err)
	}
	keepers := 0
	for _, role := range ConversationalRoles() {
		authority, _ := AuthorityFor(role)
		if !authority.Memory {
			continue
		}
		keepers++
		for _, want := range []string{statement, example} {
			if !strings.Contains(authority.Contract, want) {
				t.Errorf("the %s's contract does not carry %q", role, want)
			}
		}
	}
	if keepers == 0 {
		t.Fatal("no role keeps a memory, so nothing here was checked")
	}
	for field := range memoryFieldTypes {
		name := field[strings.LastIndex(field, ".")+1:]
		if !strings.Contains(memoryContract, `"`+name+`"`) {
			t.Errorf("the refusal describes %q, which the contract never names", name)
		}
	}
}

// A field of the wrong type is refused in the words the contract uses: which
// memory, which field, what it takes, and what it was given.
func TestAMistypedMemoryFieldIsRefusedNamingItsType(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		payload string
		want    string
	}{
		"compacts as a list of text": {
			payload: `{"memories":[{"action":"remember","memory":"a","summary":"What a holds","text":"b"},{"action":"compact","memory":"c","text":"d","compacts":["3", "4"]}]}`,
			want:    `memories[1]: "compacts" takes a list of revision numbers, such as [3, 4], and it was given ["3","4"]`,
		},
		"compacts as one piece of text": {
			payload: `{"memories":[{"action":"compact","memory":"c","text":"d","compacts":"3, 4"}]}`,
			want:    `memories[0]: "compacts" takes a list of revision numbers, such as [3, 4], and it was given "3, 4"`,
		},
		"text as a number": {
			payload: `{"memories":[{"action":"remember","memory":"a","summary":"What a holds","text":7}]}`,
			want:    `memories[0]: "text" takes text, and it was given 7`,
		},
	} {
		_, _, err := extractMemoryWrites("prose\n\n" + memoryBlock(test.payload))
		if err == nil {
			t.Errorf("%s: extractMemoryWrites() accepted %s", name, test.payload)
			continue
		}
		if !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: refusal = %q, want it to say %q", name, err, test.want)
		}
		if strings.Contains(err.Error(), "Go struct") {
			t.Errorf("%s: refusal = %q, which names Go types the role never sees", name, err)
		}
	}
}

func TestAMemoryBlockNamedForAWorkItemIsRead(t *testing.T) {
	t.Parallel()

	writes, err := decodeMemoryWrites(`{"memories":[{"action":"remember","memory":"372-owes-rerun-decision","summary":"What 372-owes-rerun-decision holds","text":"372 owes a rerun decision."}]}`)
	if err != nil {
		t.Fatalf("decodeMemoryWrites() = %v, want the write read", err)
	}
	if len(writes) != 1 || writes[0].Memory != "372-owes-rerun-decision" {
		t.Fatalf("decodeMemoryWrites() = %+v", writes)
	}
}

// A revision that leaves out the summary or the every-turn mark keeps the ones
// its memory already carries, as it keeps its subject; a new memory without a
// summary is refused as a write the role mends itself, which stops nothing else.
func TestAMemoryWriteCarriesItsSummaryAndMarkAcrossAndANewOneNeedsASummary(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	memories, err := runstate.NewMemoryStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: "Recorded.\n\n" + memoryBlock(`{"memories":[{"action":"remember","memory":"review-order","summary":"Which reviews go first","every_turn":true,"text":"Security reviews go first."},{"action":"remember","memory":"no-summary","text":"Nothing lists this."}]}`)},
		{SessionID: "session-1", FinalText: "Revised.\n\n" + memoryBlock(`{"memories":[{"action":"remember","memory":"review-order","text":"Security reviews go first, then documents."}]}`)},
		{SessionID: "session-1", FinalText: "Unmarked.\n\n" + memoryBlock(`{"memories":[{"action":"remember","memory":"review-order","every_turn":false,"text":"Security reviews go first, then documents, then the rest."}]}`)},
	}}
	options := testOptions(t, provider)
	options.Store = newTestStore(t, root)
	options.Memories = memories
	session := openTestSession(t, options)

	first, err := session.Send(context.Background(), "Note the order.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(first.Memories) != 2 || !first.Memories[0].Recorded || first.Memories[1].Recorded {
		t.Fatalf("first.Memories = %+v, want the first recorded and the second refused", first.Memories)
	}
	if refused := first.Memories[1]; !refused.refusedOnlyTheWrite() || !strings.Contains(refused.Failure, `"summary"`) {
		t.Errorf("the write without a summary was refused as %+v, want a refusal the role mends naming the summary", refused)
	}
	for _, message := range []string{"Add documents.", "Add the rest."} {
		if _, err := session.Send(context.Background(), message); err != nil {
			t.Fatalf("Send(%q) error = %v", message, err)
		}
	}
	all, _, err := memories.Memories(string(domain.RoleProductManager))
	if err != nil || len(all) != 1 {
		t.Fatalf("Memories() = %+v, %v; want only review-order", all, err)
	}
	revisions := all[0].Revisions
	if len(revisions) != 3 {
		t.Fatalf("review-order has %d revisions, want 3", len(revisions))
	}
	for index, want := range []bool{true, true, false} {
		if revisions[index].Summary != "Which reviews go first" || revisions[index].EveryTurn != want {
			t.Errorf("revision %d carries summary %q and mark %v, want the first summary and mark %v",
				revisions[index].Sequence, revisions[index].Summary, revisions[index].EveryTurn, want)
		}
	}
}

// rememberAbout records a memory with a subject, a mark, and a time of its own,
// as an earlier conversation would have.
func rememberAbout(t *testing.T, store *runstate.MemoryStore, name, subject, text string, everyTurn bool, at time.Time) {
	t.Helper()

	continuity := runstate.MemoryContinuityAgent
	if subject != "" {
		continuity = runstate.MemoryContinuitySubject
	}
	role := domain.RoleProductManager
	write := &agentcontext.Write{Store: store, Revision: runstate.MemoryRevision{
		SchemaVersion: runstate.MemorySchemaVersion,
		ProductID:     "yoyodyne",
		Agent:         string(role),
		Role:          role,
		Memory:        name,
		Continuity:    continuity,
		Subject:       subject,
		Summary:       "what " + name + " holds",
		EveryTurn:     everyTurn,
		Text:          text,
		Invocation: runstate.MemoryInvocation{
			Kind:    runstate.MemoryInvocationConversation,
			ID:      "chat-eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
			Turn:    4,
			Backend: domain.BackendClaudeCode,
			Model:   "opus",
		},
		RecordedAt: at,
	}}
	if err := write.Remember(context.Background()); err != nil {
		t.Fatalf("Remember(%s) error = %v", name, err)
	}
}

// A turn starts from the list of every memory, and is given in full only the
// memories marked for every turn and those about something its message names;
// its record names each one given in full and why, and never copies the text.
func TestATurnStartsFromTheListPlusTheMarkedAndTheNamedMemories(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	type memory struct {
		name, subject, text string
		everyTurn           bool
	}
	marked := memory{name: "review-order", text: "Security reviews go first.", everyTurn: true}
	named := memory{name: "piece-two-state", subject: "yoyodyne-5w70", text: "Piece two waits on piece one's fields."}
	longer := memory{name: "piece-two-parent", subject: "yoyodyne-5w70.1", text: "A child item, which the message does not name."}
	plain := memory{name: "operator-reads", text: "The operator reads the first sentence first."}
	for name, tc := range map[string]struct {
		held    []memory
		message string
		full    map[string]string
	}{
		"marked memories": {
			held:    []memory{marked, plain},
			message: "Anything new?",
			full:    map[string]string{marked.name: memoryGivenEveryTurn},
		},
		"a message naming a memory's subject": {
			held:    []memory{named, longer, plain},
			message: "Where does yoyodyne-5w70 stand?",
			full:    map[string]string{named.name: memoryGivenNamed},
		},
		"neither": {
			held:    []memory{named, plain},
			message: "Anything new?",
			full:    map[string]string{},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			memories, err := runstate.NewMemoryStore(root, "yoyodyne")
			if err != nil {
				t.Fatal(err)
			}
			for index, held := range tc.held {
				rememberAbout(t, memories, held.name, held.subject, held.text, held.everyTurn, at.Add(time.Duration(index)*time.Minute))
			}
			provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "Noted."}}}
			options := testOptions(t, provider)
			options.Store = newTestStore(t, root)
			options.Memories = memories
			session := openTestSession(t, options)
			if _, err := session.Send(context.Background(), tc.message); err != nil {
				t.Fatalf("Send() error = %v", err)
			}
			prompt := provider.requests[0].Prompt
			for _, held := range tc.held {
				if line := "- " + held.name + ": what " + held.name + " holds ["; !strings.Contains(prompt, line) {
					t.Errorf("the list does not carry %q:\n%s", line, prompt)
				}
				reason, given := tc.full[held.name]
				if got := strings.Contains(prompt, held.text); got != given {
					t.Errorf("%s given in full = %v, want %v:\n%s", held.name, got, given, prompt)
				}
				if given && !strings.Contains(prompt, "## "+held.name+" (revision 1, 2026-12-03)\n\n") {
					t.Errorf("%s is not headed as given in full:\n%s", held.name, prompt)
				}
				if given && !strings.Contains(prompt, "Given in full because it is "+reason+".") {
					t.Errorf("%s does not say why it was given in full:\n%s", held.name, prompt)
				}
			}

			var briefed []execution.Event
			for _, event := range loadTestEvents(t, root, session) {
				if event.Type == execution.EventMemoryBriefed {
					briefed = append(briefed, event)
				}
			}
			if len(briefed) != 1 {
				t.Fatalf("memory.briefed events = %d, want 1", len(briefed))
			}
			var payload struct {
				Listed int `json:"listed"`
				Given  []struct {
					Memory   string `json:"memory"`
					Revision int    `json:"revision"`
					Reason   string `json:"reason"`
					Bytes    int    `json:"bytes"`
				} `json:"given"`
			}
			if err := json.Unmarshal(briefed[0].Payload, &payload); err != nil {
				t.Fatal(err)
			}
			if payload.Listed != len(tc.held) || len(payload.Given) != len(tc.full) {
				t.Errorf("the record lists %d and gives %+v, want %d listed and %v given", payload.Listed, payload.Given, len(tc.held), tc.full)
			}
			for _, given := range payload.Given {
				if tc.full[given.Memory] != given.Reason || given.Revision != 1 || given.Bytes == 0 {
					t.Errorf("the record gives %+v, want the reasons %v", given, tc.full)
				}
			}
			for _, held := range tc.held {
				if strings.Contains(string(briefed[0].Payload), held.text) {
					t.Errorf("the record copied the text of %s: %s", held.name, briefed[0].Payload)
				}
			}
		})
	}
}

// Each kind of memory given in full is held to its bound newest first, and what
// the bound leaves out is listed only and named as such; the list itself is held
// to its bound, oldest left out first.
func TestTheMemoriesGivenToATurnAreHeldToTheirBounds(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	memory := func(name, subject string, size int, everyTurn bool, age time.Duration) runstate.Memory {
		continuity := runstate.MemoryContinuityAgent
		if subject != "" {
			continuity = runstate.MemoryContinuitySubject
		}
		return runstate.Memory{Name: name, Continuity: continuity, Subject: subject, Revisions: []runstate.MemoryRevision{{
			Memory: name, Continuity: continuity, Subject: subject, Summary: "what " + name + " holds",
			Text: strings.Repeat("t", size), EveryTurn: everyTurn, RecordedAt: at.Add(-age),
		}}}
	}
	given := func(briefing memoryBriefing) map[string]string {
		names := map[string]string{}
		for _, full := range briefing.full {
			names[full.memory.Name] = full.reason
		}
		return names
	}

	// Marked memories past their bound, as a store written before it may hold:
	// the newest are given, and the older one is listed only.
	briefing := memoryBriefingFor([]runstate.Memory{
		memory("old-marked", "", 2048, true, 3*time.Hour),
		memory("new-marked", "", 3072, true, time.Hour),
		memory("named-too", "docs/designs/one.md", 1536, true, 2*time.Hour),
	}, "Read docs/designs/one.md.")
	if got := given(briefing); len(got) != 1 || got["new-marked"] != memoryGivenEveryTurn {
		t.Errorf("marked past the bound gave %v, want only new-marked", got)
	}
	if strings.Join(briefing.markedListedOnly, ",") != "named-too,old-marked" {
		t.Errorf("marked listed only = %v, want named-too and old-marked", briefing.markedListedOnly)
	}

	// Named memories past their bound: newest first up to 8 KiB.
	briefing = memoryBriefingFor([]runstate.Memory{
		memory("named-oldest", "yoyodyne-5w70", 3072, false, 3*time.Hour),
		memory("named-older", "yoyodyne-5w70", 3072, false, 2*time.Hour),
		memory("named-newest", "YOYODYNE-5W70", 3072, false, time.Hour),
		memory("marked", "", 1024, true, 4*time.Hour),
	}, "Where does yoyodyne-5w70 stand?")
	want := map[string]string{"named-newest": memoryGivenNamed, "named-older": memoryGivenNamed, "marked": memoryGivenEveryTurn}
	if got := given(briefing); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("named past the bound gave %v, want %v", got, want)
	}
	if strings.Join(briefing.namedListedOnly, ",") != "named-oldest" || len(briefing.listed) != 4 {
		t.Errorf("named listed only = %v of %d listed, want named-oldest of 4", briefing.namedListedOnly, len(briefing.listed))
	}
	if briefing.full[0].memory.Name != "marked" {
		t.Errorf("the marked memory is not given first: %v", given(briefing))
	}

	// The list past its bound leaves out the oldest, and none of them is given in
	// full even where it qualifies.
	var many []runstate.Memory
	for index := range 200 {
		many = append(many, memory(fmt.Sprintf("note-%03d", index), "yoyodyne-5w70", 1, false, time.Duration(index)*time.Minute))
	}
	briefing = memoryBriefingFor(many, "yoyodyne-5w70")
	listBytes := 0
	for _, listed := range briefing.listed {
		listBytes += len(runstate.MemoryListLine(listed.Current()))
	}
	if briefing.unlisted == 0 || len(briefing.listed)+briefing.unlisted != len(many) || listBytes > runstate.MaxMemoryListBytes {
		t.Errorf("the list carries %d (%d bytes) and leaves out %d, want it held to %d bytes", len(briefing.listed), listBytes, briefing.unlisted, runstate.MaxMemoryListBytes)
	}
	if last := briefing.listed[len(briefing.listed)-1].Name; last != fmt.Sprintf("note-%03d", len(briefing.listed)-1) {
		t.Errorf("the list ends at %s, want the oldest left out", last)
	}
	if len(briefing.full) != len(briefing.listed) {
		t.Errorf("%d given in full of %d listed, want every listed named one", len(briefing.full), len(briefing.listed))
	}
}

// A message names a subject only as a whole name: a longer identifier, a child
// item, or a path that continues it is another thing.
func TestAMessageNamesASubjectOnlyAsAWholeName(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		message, subject string
		names            bool
	}{
		{"Where does yoyodyne-ifd.4 stand?", "yoyodyne-ifd.4", true},
		{"See yoyodyne-ifd.4.", "yoyodyne-ifd.4", true},
		{"(yoyodyne-ifd.4)", "yoyodyne-ifd.4", true},
		{"Read docs/designs/one.md, then decide.", "docs/designs/one.md", true},
		{"About Yoyodyne-IFD.4", "yoyodyne-ifd.4", true},
		{"yoyodyne-ifd.43 merged", "yoyodyne-ifd.4", false},
		{"yoyodyne-ifd.4.1 merged", "yoyodyne-ifd.4", false},
		{"my-yoyodyne-ifd.4 merged", "yoyodyne-ifd.4", false},
		{"docs/designs/one.md.bak", "docs/designs/one.md", false},
		{"old/docs/designs/one.md", "docs/designs/one.md", false},
		{"yoyodyne-ifd.4 and yoyodyne-ifd.43", "yoyodyne-ifd.43", true},
		{"yoyodyne-ifd.43 then yoyodyne-ifd.4", "yoyodyne-ifd.4", true},
		{"anything", "", false},
	} {
		if got := messageNames(tc.message, tc.subject); got != tc.names {
			t.Errorf("messageNames(%q, %q) = %v, want %v", tc.message, tc.subject, got, tc.names)
		}
	}
}
