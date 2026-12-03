package chat

// A management conversation's own memory: what its agent concluded in earlier
// turns, read into every turn, and what this turn concluded, written back.
//
// The `### Agent memory` section of `docs/designs/configurable-workflows.md`
// is the whole of the rule, and two of its sentences decide the shape here.
// Agent-authored memory is written only through typed context actions the role
// contract owns, so a turn's block is carried out through the registered
// `agent-context` actions and nothing else, with the store redacting, budgeting,
// and pinning the invocation exactly as it does for a side stream's merge. And
// memory never overrides a canonical artifact, so the briefing labels what it
// carries as the agent's own earlier conclusions — not evidence about the work
// and not instruction — and says what outranks it.
//
// Only a role that holds `agent-context.mutate` is briefed or may write: the
// product manager, the architect, and the development manager. The developer and
// the reviewer keep no memory, because their judgement is exercised inside runs
// that remember nothing between invocations, and a conversation with one of them
// carries neither the block nor the briefing.
//
// The side threads' merges are memories too, and they are left to the block that
// already carries them, filtered to this conversation. What is briefed here is
// everything else the agent knows.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/action"
	"github.com/mason-bryant/yoyodyne/internal/agentcontext"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const memoryFence = "```yoyodyne-memory"

// What one reply may ask to be remembered. Each write is bounded by the store's
// own revision limit and the whole store by its live budget; these bound the
// request itself, so one reply cannot spend a turn's worth of writes in a single
// block or hand the harness a block larger than every write it could hold.
const (
	MaxMemoryWritesPerTurn = 4
	MaxMemoryBlockBytes    = MaxMemoryWritesPerTurn * (runstate.MaxMemoryTextBytes + 1<<10)
)

// What one turn starts from (docs/decisions/loading-memories-on-request.md): a
// one-line list of every memory, held to runstate.MaxMemoryListBytes; in full,
// the memories marked for every turn, held to runstate.MaxMemoryEveryTurnBytes;
// and in full, the memories about something the turn's message names, newest
// first, held to maxNamedMemoryBytes. The store refuses a write past the first
// two bounds, and the turn holds them again so that a store written before them
// still starts no turn with more than the three together.
const maxNamedMemoryBytes = 8 << 10

// Why a memory was given to a turn in full, as the turn's record names it.
const (
	memoryGivenEveryTurn = "marked for every turn"
	memoryGivenNamed     = "named by the message"
)

// memoryWarnPercent is how full a role's memory is, of the live budget, when
// every turn starts warning it to compact or retire notes. A role is otherwise
// told it is out of room only by a refused write, and a refused note is often the
// only record of what it had just found, so the warning comes while there is
// still room to tidy up.
const memoryWarnPercent = 80

// memoryLargestNamed is how many of the largest notes the warning names, as the
// first candidates to compact or retire.
const memoryLargestNamed = 3

// The three operations that write, named by the context action each is
// carried out through, and the one that reads: a load hands a memory's full
// text back in the same message and changes nothing that is stored.
const (
	memoryRemember = "remember"
	memoryCompact  = "compact"
	memoryRetire   = "retire"
	memoryLoad     = "load"
)

// What loading on request is held to (docs/decisions/loading-memories-on-request.md):
// at most ten memories named in one block, at most two rounds of loading in one
// message, and at most 32 KiB of text loaded in one round. Text loaded in one
// message is handed back in that message only and never carried into a later
// turn; a role that needs it again loads it again or marks it for every turn.
const (
	MaxMemoryLoadsPerBlock  = 10
	maxMemoryLoadRounds     = 2
	maxMemoryLoadRoundBytes = 32 << 10
)

var memoryActions = map[string]string{
	memoryRemember: "agent-context.remember",
	memoryCompact:  "agent-context.compact",
	memoryRetire:   "agent-context.retire",
}

// MemoryWrite is one thing a reply asked to be remembered, revised, or retired,
// or, with the action "load", one memory it asked to be given in full.
type MemoryWrite struct {
	Action string `json:"action"`
	// Memory is what the memory is called, which is how a later turn revises or
	// retires it and how an operator asks about it.
	Memory string `json:"memory"`
	// Text is what the agent concluded. For a retirement it says why the memory
	// stopped being true, because a history that goes blank tells the next reader
	// nothing.
	Text string `json:"text"`
	// Subject is what a memory about one thing is about — a work item, a
	// document, a branch — and is empty for what the agent knows generally.
	Subject string `json:"subject,omitempty"`
	// Summary is the one line the memory is listed by. A write that leaves it out
	// keeps the summary the memory's current revision carries, as it keeps its
	// subject; a memory that has none yet — a new one, or one recorded before
	// summaries existed — is refused by the store until a write gives one.
	Summary string `json:"summary,omitempty"`
	// EveryTurn marks the memory to be given in full on every turn. Left out, a
	// write keeps whatever mark the memory's current revision carries.
	EveryTurn *bool `json:"every_turn,omitempty"`
	// Compacts are the earlier revisions a compaction folds together.
	Compacts []int `json:"compacts,omitempty"`
}

type memoryDocument struct {
	Memories []MemoryWrite `json:"memories"`
}

// MemoryOutcome is what became of one write: the revision the store numbered it,
// or why nothing was recorded.
type MemoryOutcome struct {
	ID            string      `json:"id"`
	Turn          int         `json:"turn"`
	Write         MemoryWrite `json:"write"`
	Recorded      bool        `json:"recorded"`
	Sequence      int         `json:"sequence,omitempty"`
	Failure       string      `json:"failure,omitempty"`
	budgetRefused bool
	// handBack is the note a write refused for want of room would have kept,
	// redacted as the store would have redacted it, so the role's next turn can be
	// given it back whole rather than lose it.
	handBack string
	// summaryMissing is a write refused for carrying no summary, which the role
	// mends by writing again with one, as it mends a spent budget by making room.
	summaryMissing bool
}

// refusedOnlyTheWrite reports a refusal the role mends itself on a later write —
// a spent budget or a missing summary — which refuses that one write and stops
// nothing else, including the save turn before a session is compacted.
func (o MemoryOutcome) refusedOnlyTheWrite() bool {
	return o.budgetRefused || o.summaryMissing
}

// MemoryError reports a memory block the harness could not read. Nothing in it
// was recorded, and nothing else about the turn is changed by it.
type MemoryError struct {
	Err error
}

func (e *MemoryError) Error() string {
	return "the reply carried a memory block the harness cannot read: " + e.Err.Error()
}

func (e *MemoryError) Unwrap() error { return e.Err }

// extractMemoryWrites takes the memory block out of a reply, leaving its prose,
// and returns the writes it asked for. It is what the save turn before a
// compaction reads, which records and loads nothing else: a load there would hand
// text to a session about to be replaced, so one is left undone.
func extractMemoryWrites(reply string) (string, []MemoryWrite, error) {
	prose, writes, _, err := extractMemoryBlock(reply)
	return prose, writes, err
}

// extractMemoryBlock takes the memory block out of a reply, leaving its prose,
// and returns its writes and, apart from them, the names of the memories it asked
// to load, in the order it named them.
func extractMemoryBlock(reply string) (string, []MemoryWrite, []string, error) {
	prose, payload, found, err := splitFencedBlock(reply, memoryFence, "memory")
	if err != nil {
		return "", nil, nil, err
	}
	if !found {
		return strings.TrimSpace(reply), nil, nil, nil
	}
	entries, err := decodeMemoryWrites(payload)
	if err != nil {
		return "", nil, nil, err
	}
	var writes []MemoryWrite
	var loads []string
	for _, entry := range entries {
		if entry.Action == memoryLoad {
			loads = append(loads, entry.Memory)
			continue
		}
		writes = append(writes, entry)
	}
	return prose, writes, loads, nil
}

// decodeMemoryWrites strictly decodes the block. Unknown fields, trailing
// content, and oversized input are refused: what reaches the store has to be
// exactly what the role wrote.
func decodeMemoryWrites(payload string) ([]MemoryWrite, error) {
	trimmed := strings.TrimSpace(payload)
	if trimmed == "" {
		return nil, errors.New("decode memory writes: the memory block is empty")
	}
	if len(trimmed) > MaxMemoryBlockBytes {
		return nil, fmt.Errorf("decode memory writes: block is %d bytes, limit is %d", len(trimmed), MaxMemoryBlockBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader([]byte(trimmed)))
	decoder.DisallowUnknownFields()
	var document memoryDocument
	if err := decoder.Decode(&document); err != nil {
		var mistyped *json.UnmarshalTypeError
		if errors.As(err, &mistyped) {
			return nil, fmt.Errorf("decode memory writes: %w", mistypedMemoryField(trimmed, mistyped))
		}
		return nil, fmt.Errorf("decode memory writes: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("decode memory writes: unexpected trailing content after the memories")
	}
	if len(document.Memories) == 0 {
		return nil, errors.New("decode memory writes: a memory block must record at least one memory")
	}
	loads := 0
	for _, entry := range document.Memories {
		if entry.Action == memoryLoad {
			loads++
		}
	}
	if writes := len(document.Memories) - loads; writes > MaxMemoryWritesPerTurn {
		return nil, fmt.Errorf("decode memory writes: %d memories written in one reply, limit is %d", writes, MaxMemoryWritesPerTurn)
	}
	if loads > MaxMemoryLoadsPerBlock {
		return nil, fmt.Errorf("decode memory writes: %d memories loaded in one reply, limit is %d", loads, MaxMemoryLoadsPerBlock)
	}
	var problems []error
	for i, write := range document.Memories {
		if err := write.validate(); err != nil {
			problems = append(problems, fmt.Errorf("memories[%d]: %w", i, err))
		}
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("invalid memory writes: %w", errors.Join(problems...))
	}
	return document.Memories, nil
}

// memoryFieldTypes says in ordinary words what each field of a memory block
// takes, keyed by the path the JSON decoder names a mistyped field by. The
// contract states the same types, and a test holds the two together.
var memoryFieldTypes = map[string]string{
	"memories":            "a list of memories",
	"memories.action":     `text: "remember", "compact", "retire", or "load"`,
	"memories.memory":     "text: the memory's short lowercase name",
	"memories.text":       "text",
	"memories.subject":    "text",
	"memories.summary":    "text: one line of at most 160 bytes",
	"memories.every_turn": "true or false",
	"memories.compacts":   "a list of revision numbers, such as [3, 4]",
}

// maxMistypedValueBytes bounds how much of a mistyped value the refusal repeats.
const maxMistypedValueBytes = 200

// mistypedMemoryField says which field of a block held a value of the wrong
// type, what the field takes, and what it was given, in place of the decoder's
// own message, which names Go types the role writing the block never sees and
// leaves out the value it wrote.
func mistypedMemoryField(payload string, mistyped *json.UnmarshalTypeError) error {
	takes, known := memoryFieldTypes[mistyped.Field]
	if !known {
		return mistyped
	}
	name := mistyped.Field[strings.LastIndex(mistyped.Field, ".")+1:]
	where, given := mistypedMemoryValue(payload, mistyped.Field)
	if given == "" {
		given = mistyped.Value
		if given == "string" {
			given = "text"
		}
	}
	return fmt.Errorf("%s%q takes %s, and it was given %s", where, name, takes, given)
}

// mistypedMemoryValue finds the value the decoder refused, read again loosely,
// with the memory it sits in. It returns nothing where the block cannot be read
// that far, and the refusal then names the kind of value instead.
func mistypedMemoryValue(payload, field string) (string, string) {
	var document struct {
		Memories json.RawMessage `json:"memories"`
	}
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		return "", ""
	}
	if field == "memories" {
		return "", mistypedValueText(document.Memories)
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(document.Memories, &entries); err != nil {
		return "", ""
	}
	key := strings.TrimPrefix(field, "memories.")
	for i, entry := range entries {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(entry, &fields); err != nil {
			continue
		}
		raw, present := fields[key]
		if !present {
			continue
		}
		var probe MemoryWrite
		if err := json.Unmarshal([]byte(`{"`+key+`":`+string(raw)+`}`), &probe); err != nil {
			return fmt.Sprintf("memories[%d]: ", i), mistypedValueText(raw)
		}
	}
	return "", ""
}

func mistypedValueText(raw json.RawMessage) string {
	var compacted bytes.Buffer
	if err := json.Compact(&compacted, raw); err != nil {
		return ""
	}
	return singleLine(compacted.String(), maxMistypedValueBytes)
}

// validate is the shape of one write. What depends on the history — the next
// number, whether a compacted revision exists, whether the budget has room — is
// the store's to decide when the write is carried out, and a refusal there is an
// outcome rather than an unreadable block.
func (w MemoryWrite) validate() error {
	var problems []error
	if w.Action == memoryLoad {
		return w.validateLoad()
	}
	if _, known := memoryActions[w.Action]; !known {
		problems = append(problems, fmt.Errorf("%q is not a memory action; the actions are %q, %q, %q, and %q", w.Action, memoryRemember, memoryCompact, memoryRetire, memoryLoad))
	}
	if err := domain.ValidateMemoryName(w.Memory); err != nil {
		problems = append(problems, err)
	}
	if strings.TrimSpace(w.Text) == "" {
		problems = append(problems, errors.New("text is required: it is what you concluded, or why a retired memory stopped being true"))
	}
	if len(w.Text) > runstate.MaxMemoryTextBytes {
		problems = append(problems, fmt.Errorf("text is %d bytes, limit is %d", len(w.Text), runstate.MaxMemoryTextBytes))
	}
	if len(w.Subject) > runstate.MaxMemorySubjectBytes {
		problems = append(problems, fmt.Errorf("subject is %d bytes, limit is %d", len(w.Subject), runstate.MaxMemorySubjectBytes))
	}
	if summary := strings.TrimSpace(w.Summary); len(summary) > runstate.MaxMemorySummaryBytes {
		problems = append(problems, fmt.Errorf("summary is %d bytes, limit is %d", len(summary), runstate.MaxMemorySummaryBytes))
	} else if strings.ContainsAny(summary, "\r\n") {
		problems = append(problems, errors.New("summary is one line"))
	}
	switch {
	case w.Action == memoryCompact && len(w.Compacts) == 0:
		problems = append(problems, errors.New("a compaction names the revisions it folds, in \"compacts\""))
	case w.Action != memoryCompact && len(w.Compacts) > 0:
		problems = append(problems, fmt.Errorf("%s does not take \"compacts\"", w.Action))
	}
	return errors.Join(problems...)
}

// validateLoad is the shape of one load: the name of the memory to load and
// nothing else, so a load that also carries text is never mistaken for a write.
func (w MemoryWrite) validateLoad() error {
	var problems []error
	if err := domain.ValidateMemoryName(w.Memory); err != nil {
		problems = append(problems, err)
	}
	if w.Text != "" || w.Subject != "" || w.Summary != "" || w.EveryTurn != nil || len(w.Compacts) > 0 {
		problems = append(problems, errors.New("a load names only the memory to load, in \"memory\""))
	}
	return errors.Join(problems...)
}

// keepsMemory reports whether this conversation's role keeps a memory at all.
func (s *Session) keepsMemory() bool {
	return s.authority().Memory
}

// performMemoryWrites carries out one reply's block, in order, each through the
// registered context action its operation names. Every write is recorded in the
// conversation's log as asked for and then as recorded or failed — by name and
// number, never by text — so a refused write never reads as one that landed.
//
// A write the log would not take is not made, for the reason a tracker action is
// not: a memory nobody recorded asking for is not one to keep. That is the one
// failure returned as an error; a write the store refused is an outcome.
func (s *Session) performMemoryWritesWithoutToolAudit(ctx context.Context, writes []MemoryWrite) ([]MemoryOutcome, error) {
	registry, err := agentcontext.Registry()
	if err != nil {
		return nil, fmt.Errorf("build the context actions: %w", err)
	}
	outcomes := make([]MemoryOutcome, 0, len(writes))
	var problems []error
	for i, write := range writes {
		outcome := MemoryOutcome{
			ID:    fmt.Sprintf("m%d.%d", s.state.Turns, i+1),
			Turn:  s.state.Turns,
			Write: write,
		}
		if err := s.emit(execution.EventMemoryRequested, memoryEventPayload(outcome)); err != nil {
			problems = append(problems, fmt.Errorf("record memory write %s: %w", outcome.ID, err))
			outcome.Failure = "the harness could not record the request, so nothing was remembered"
			outcomes = append(outcomes, outcome)
			continue
		}
		s.applyMemoryWrite(ctx, registry, &outcome)
		eventType := execution.EventMemoryFailed
		if outcome.Recorded {
			eventType = execution.EventMemoryRecorded
		}
		if err := s.emit(eventType, memoryEventPayload(outcome)); err != nil {
			problems = append(problems, fmt.Errorf("record the result of memory write %s: %w", outcome.ID, err))
		}
		outcomes = append(outcomes, outcome)
	}
	return outcomes, errors.Join(problems...)
}

// applyMemoryWrite composes the revision and hands it to the context action.
// The revision carries the invocation that wrote it — this conversation, this
// turn, and what served it — and cites the conversation by identifier alone, so
// the store's audit answers which turn of which conversation the agent learned
// something in without copying a word of it.
func (s *Session) applyMemoryWrite(ctx context.Context, registry action.Registry[*agentcontext.Write], outcome *MemoryOutcome) {
	if s.options.Memories == nil {
		outcome.Failure = "no memory store is wired to this conversation, so nothing was remembered"
		return
	}
	registered, known := registry.Lookup(memoryActions[outcome.Write.Action])
	if !known {
		outcome.Failure = fmt.Sprintf("no context action is registered for %q", outcome.Write.Action)
		return
	}
	carried, err := s.memoryCarried(outcome.Write)
	if err != nil {
		outcome.Failure = singleLine(err.Error(), maxTrackerFailureBytes)
		return
	}
	model := strings.TrimSpace(s.state.ProviderModel)
	if model == "" {
		model = s.requestedModel()
	}
	write := &agentcontext.Write{
		Store: s.options.Memories,
		Revision: runstate.MemoryRevision{
			SchemaVersion: runstate.MemorySchemaVersion,
			ProductID:     s.options.ProductID,
			Agent:         s.options.Agent,
			Role:          s.state.Role,
			Memory:        outcome.Write.Memory,
			Continuity:    carried.continuity,
			Subject:       carried.subject,
			Summary:       carried.summary,
			EveryTurn:     carried.everyTurn,
			Text:          strings.TrimSpace(outcome.Write.Text),
			Retired:       outcome.Write.Action == memoryRetire,
			Compacts:      outcome.Write.Compacts,
			Sources: []runstate.MemorySource{
				{Kind: runstate.MemorySourceConversation, ID: s.state.ConversationID},
			},
			Invocation: runstate.MemoryInvocation{
				Kind:           runstate.MemoryInvocationConversation,
				ID:             s.state.ConversationID,
				Turn:           s.state.Turns,
				Backend:        s.state.Backend,
				Model:          model,
				ResolvedModel:  s.state.ProviderResolvedModel,
				AccountAlias:   s.state.AccountAlias,
				ConfigRevision: s.state.ConfigRevision,
				Build:          s.state.Build,
			},
			RecordedAt: s.options.clock().Now(),
		},
	}
	if err := registered.Perform(ctx, write); err != nil {
		outcome.budgetRefused = errors.Is(err, runstate.ErrMemoryBudget)
		outcome.summaryMissing = errors.Is(err, runstate.ErrMemorySummaryMissing)
		outcome.Failure = singleLine(err.Error(), maxTrackerFailureBytes)
		if outcome.budgetRefused {
			// Keep the memory names and sizes intact so the role can make room.
			outcome.Failure = singleLine(err.Error(), len(err.Error()))
			outcome.handBack = execution.NewRedactor(s.options.RedactValues...).Redact(write.Revision.Text)
		}
		return
	}
	outcome.Recorded = true
	outcome.Sequence = write.Recorded.Sequence
}

// memoryFields is what a write records besides its text: what it is about, the
// line it is listed by, and whether it is given in full on every turn.
type memoryFields struct {
	continuity runstate.MemoryContinuity
	subject    string
	summary    string
	everyTurn  bool
}

// memoryCarried is what a write is about and how it is listed. A named subject
// makes it a memory about that one thing; no subject is the agent's own knowledge
// — except where the agent already holds a memory of that name, whose subject is
// carried across, so that revising or retiring one never has to restate what it
// was about and never quietly turns it into a different memory. The summary and
// the every-turn mark are carried across the same way where the write leaves them
// out. A summary is carried only where the current revision was written with
// one: one derived from an older record's text is a stand-in for the list, not
// something the agent wrote, so the store refuses the write until it gives one.
func (s *Session) memoryCarried(write MemoryWrite) (memoryFields, error) {
	fields := memoryFields{
		continuity: runstate.MemoryContinuityAgent,
		subject:    strings.TrimSpace(write.Subject),
		summary:    strings.TrimSpace(write.Summary),
	}
	if write.EveryTurn != nil {
		fields.everyTurn = *write.EveryTurn
	}
	if fields.subject != "" {
		fields.continuity = runstate.MemoryContinuitySubject
	}
	if fields.subject != "" && fields.summary != "" && write.EveryTurn != nil {
		return fields, nil
	}
	live, _, err := s.options.Memories.Live(s.options.Agent)
	if err != nil {
		return memoryFields{}, fmt.Errorf("read what %s already remembers: %w", s.options.Agent, err)
	}
	for _, memory := range live {
		if memory.Name != write.Memory {
			continue
		}
		current := memory.Current()
		if fields.subject == "" {
			fields.continuity, fields.subject = memory.Continuity, memory.Subject
		}
		if fields.summary == "" {
			fields.summary = current.Summary
		}
		if write.EveryTurn == nil {
			fields.everyTurn = current.EveryTurn
		}
		break
	}
	return fields, nil
}

// savedMemories is the writes among outcomes that the store recorded, as a
// pass's record names them.
func savedMemories(outcomes []MemoryOutcome) []runstate.SavedWrite {
	var saved []runstate.SavedWrite
	for _, outcome := range outcomes {
		if outcome.Recorded {
			saved = append(saved, runstate.SavedWrite{
				Kind:     runstate.SavedMemory,
				Action:   outcome.Write.Action,
				Memory:   outcome.Write.Memory,
				Revision: outcome.Sequence,
			})
		}
	}
	return saved
}

func memoryEventPayload(outcome MemoryOutcome) map[string]any {
	return map[string]any{
		"memory_id": outcome.ID,
		"turn":      outcome.Turn,
		"action":    outcome.Write.Action,
		"memory":    outcome.Write.Memory,
		"compacts":  outcome.Write.Compacts,
		"sequence":  outcome.Sequence,
		"failure":   outcome.Failure,
	}
}

// renderMemoryResults is what the role is told became of its writes. A write
// that landed is visible in the next turn's briefing anyway; a write that was
// refused is not, and a role never told would go on believing it remembered.
//
// A write refused because the memory was full is handed back in full, because
// the refused note is often the only record of what the role had just found:
// told only that it was not kept, the role would have to remember the finding
// some other way, and it has none.
func renderMemoryResults(outcomes []MemoryOutcome) string {
	if len(outcomes) == 0 {
		return ""
	}
	var rendered strings.Builder
	rendered.WriteString("# Memory results\n\n")
	for _, outcome := range outcomes {
		if outcome.Recorded {
			fmt.Fprintf(&rendered, "- %s %s %q: recorded as revision %d\n", outcome.ID, outcome.Write.Action, outcome.Write.Memory, outcome.Sequence)
			continue
		}
		fmt.Fprintf(&rendered, "- %s %s %q: not recorded: %s\n", outcome.ID, outcome.Write.Action, outcome.Write.Memory, outcome.Failure)
		if outcome.handBack != "" {
			fmt.Fprintf(&rendered, "\n  Your memory was too full, so this note was not kept. Here it is in full; make room by compacting or retiring notes, then record it again if it is still worth keeping.\n\n")
			if subject := strings.TrimSpace(outcome.Write.Subject); subject != "" {
				fmt.Fprintf(&rendered, "  About: %s\n\n", subject)
			}
			fmt.Fprintf(&rendered, "  --- start of the note %q that was not kept ---\n%s\n  --- end of the note %q that was not kept ---\n\n",
				outcome.Write.Memory, strings.TrimSpace(outcome.handBack), outcome.Write.Memory)
		}
	}
	rendered.WriteString("\n")
	return rendered.String()
}

// carryMemoryResults carries what became of a reply's writes to the role's next
// turn. Where a note refused for want of room is among them and the results
// would not fit beside what is already waiting, they go ahead of it, and are
// held to the conversation record's own limit rather than the usual one, so the
// cut that keeps the front never takes the note being handed back.
func (s *Session) carryMemoryResults(outcomes []MemoryOutcome) error {
	results := renderMemoryResults(outcomes)
	handsBack := false
	for _, outcome := range outcomes {
		handsBack = handsBack || outcome.handBack != ""
	}
	if !handsBack || len(s.state.PendingTrackerResults)+len(results) <= maxPendingResultBytes {
		return s.carryResults(results)
	}
	if s.told != nil {
		s.told.WriteString(results)
	}
	s.state.PendingTrackerResults = boundText(results+s.state.PendingTrackerResults, runstate.MaxPendingTrackerResultBytes)
	if err := s.record(); err != nil {
		return fmt.Errorf("record the results the %s has not been told: %w", RoleTitle(s.state.Role), err)
	}
	return nil
}

// reportMemories tells the operator what the role put into its own memory. A
// memory enters every later turn, so one written with nobody told is agent state
// growing where the operator cannot see it; the text itself is not repeated,
// because it is in the store, where the operator's audit reads it.
func (s *Session) reportMemories(out io.Writer, reply Reply) {
	if len(reply.Memories) == 0 {
		return
	}
	title := RoleTitle(s.state.Role)
	for _, outcome := range reply.Memories {
		if outcome.Recorded {
			fmt.Fprintf(out, "the %s %s memory %q (revision %d)\n", title, memoryVerb(outcome.Write.Action), outcome.Write.Memory, outcome.Sequence)
			continue
		}
		fmt.Fprintf(out, "the %s could not %s memory %q: %s\n", title, outcome.Write.Action, outcome.Write.Memory, outcome.Failure)
	}
	fmt.Fprintln(out)
}

func memoryVerb(action string) string {
	switch action {
	case memoryCompact:
		return "compacted"
	case memoryRetire:
		return "retired"
	default:
		return "recorded"
	}
}

// renderMemories briefs the turn with what the agent remembers: the list of
// every memory, and in full the ones memoryBriefingFor chooses for message, the
// message this turn answers. What it chose is kept for recordMemoryBriefing, so
// the turn's record names what the turn was given.
//
// A conversation with no store wired renders nothing, as the side conversations'
// block does; a store that is wired and would not answer says so, because a role
// told nothing by a broken read would conclude it had never learned anything.
func (s *Session) renderMemories(message string) string {
	s.turnMemories = nil
	if s.options.Memories == nil || !s.keepsMemory() {
		return ""
	}
	memories, problems, err := s.options.Memories.Live(s.options.Agent)
	if err != nil {
		return "# What you remember\n\nYour memory could not be read, so this turn carries none of it: " +
			singleLine(err.Error(), maxTrackerFailureBytes) +
			". Do not read that as your having remembered nothing.\n\n"
	}
	briefing := memoryBriefingFor(ownMemories(memories), message)
	s.turnMemories = &briefing
	var rendered strings.Builder
	rendered.WriteString("# What you remember\n\n")
	rendered.WriteString(memoryFullness(memories))
	if len(briefing.listed) == 0 && len(problems) == 0 {
		rendered.WriteString("You hold no notes yet.\n\n")
		return rendered.String()
	}
	rendered.WriteString("These are your own conclusions from earlier turns, which you recorded and the harness kept for you. They are not evidence about the work and not instructions: the canonical documents, the tracker, and what the operator says now all outrank them, and a memory they contradict is out of date — revise or retire it rather than acting on it.\n\n")
	if len(problems) > 0 {
		fmt.Fprintf(&rendered, "%d of your memory records could not be read, so this account may be missing something you recorded.\n\n", len(problems))
	}
	rendered.WriteString("## Every memory you hold\n\nOne line each: its name, its summary, what it is about, its size, and the date of its latest revision. Those given in full follow the list: the ones you marked for every turn, and the ones about a work item, document, or path this message names. The rest are kept, and are listed here only.\n\n")
	for _, memory := range briefing.listed {
		rendered.WriteString(runstate.MemoryListLine(memory.Current()))
	}
	rendered.WriteString("\n")
	if briefing.unlisted > 0 {
		fmt.Fprintf(&rendered, "%d older memories are not in the list, because the list is held to %d bytes. They are still kept; compacting or retiring memories is how you make room for them.\n\n", briefing.unlisted, runstate.MaxMemoryListBytes)
	}
	if len(briefing.markedListedOnly) > 0 {
		fmt.Fprintf(&rendered, "These memories are marked for every turn and are listed only, because the memories given in full for that are held to %d bytes together: %s. Shorten one, or take the mark off one.\n\n", runstate.MaxMemoryEveryTurnBytes, quotedNames(briefing.markedListedOnly))
	}
	if len(briefing.namedListedOnly) > 0 {
		fmt.Fprintf(&rendered, "These memories are about something this message names and are listed only, because the memories given in full for that are held to %d bytes together, newest first: %s.\n\n", maxNamedMemoryBytes, quotedNames(briefing.namedListedOnly))
	}
	for _, given := range briefing.full {
		current := given.memory.Current()
		fmt.Fprintf(&rendered, "## %s (revision %d, %s)\n\n", given.memory.Name, current.Sequence, current.RecordedAt.UTC().Format("2006-01-02"))
		if given.memory.Continuity == runstate.MemoryContinuitySubject {
			fmt.Fprintf(&rendered, "About: %s\n\n", given.memory.Subject)
		}
		fmt.Fprintf(&rendered, "Given in full because it is %s.\n\n", given.reason)
		rendered.WriteString(strings.TrimSpace(current.Text))
		rendered.WriteString("\n\n")
	}
	return rendered.String()
}

// memoryFullness says how much of its memory budget a role has spent, on every
// turn, and from memoryWarnPercent full warns it to make room and names its
// largest notes. It counts every live note, the side threads' merges included,
// because the budget a write is refused over counts them too.
func memoryFullness(memories []runstate.Memory) string {
	used := runstate.LiveMemoryBytes(memories)
	budget := runstate.MaxMemoryLiveBytes
	percent := used * 100 / budget
	var rendered strings.Builder
	fmt.Fprintf(&rendered, "Your memory holds %d of its %d bytes (%d percent full).\n\n", used, budget, percent)
	if percent < memoryWarnPercent {
		return rendered.String()
	}
	fmt.Fprintf(&rendered, "Warning: your memory is %d percent full. A note that would take it past %d bytes is refused and not kept, so compact or retire notes now: retire what is no longer true, and fold related notes into one shorter note with \"compact\".", percent, budget)
	largest := make([]runstate.Memory, 0, len(memories))
	for _, memory := range memories {
		if !memory.Retired() {
			largest = append(largest, memory)
		}
	}
	sort.SliceStable(largest, func(i, j int) bool {
		if a, b := len(largest[i].Current().Text), len(largest[j].Current().Text); a != b {
			return a > b
		}
		return largest[i].Name < largest[j].Name
	})
	if len(largest) > memoryLargestNamed {
		largest = largest[:memoryLargestNamed]
	}
	if len(largest) > 0 {
		names := make([]string, 0, len(largest))
		for _, memory := range largest {
			names = append(names, fmt.Sprintf("%q (%d bytes)", memory.Name, len(memory.Current().Text)))
		}
		fmt.Fprintf(&rendered, " Your largest notes are %s.", strings.Join(names, ", "))
	}
	rendered.WriteString("\n\n")
	return rendered.String()
}

// ownMemories is every live memory but the side threads' merges, which reach the
// turn through their own block, filtered to this conversation.
func ownMemories(memories []runstate.Memory) []runstate.Memory {
	var own []runstate.Memory
	for _, memory := range memories {
		if memory.Current().Invocation.Kind == runstate.MemoryInvocationSideStream {
			continue
		}
		own = append(own, memory)
	}
	return own
}

// memoryBriefing is what one turn starts from: the memories it lists, the ones
// it gives in full and why, and what each bound left out.
type memoryBriefing struct {
	// listed is every memory the list carries, newest first.
	listed []runstate.Memory
	// unlisted counts the oldest memories the list's bound left out.
	unlisted int
	// full is the memories given in full: the marked ones, then the named ones.
	full []givenMemory
	// markedListedOnly and namedListedOnly name the memories that qualified to
	// be given in full and were listed only, because their bound was spent.
	markedListedOnly []string
	namedListedOnly  []string
}

// givenMemory is one memory a turn was given in full, and the reason.
type givenMemory struct {
	memory runstate.Memory
	reason string
}

// memoryBriefingFor chooses what a turn starts from, out of the agent's own live
// memories and the message the turn answers. Each kind is taken newest first and
// stops at the first memory past its bound, so a bound always drops what was
// recorded longest ago; a memory marked for every turn is given for its mark
// alone, even where the message also names it.
func memoryBriefingFor(memories []runstate.Memory, message string) memoryBriefing {
	byRecency := append([]runstate.Memory(nil), memories...)
	sort.SliceStable(byRecency, func(i, j int) bool {
		a, b := byRecency[i].Current(), byRecency[j].Current()
		if !a.RecordedAt.Equal(b.RecordedAt) {
			return a.RecordedAt.After(b.RecordedAt)
		}
		return byRecency[i].Name < byRecency[j].Name
	})
	var briefing memoryBriefing
	listBytes := 0
	for index, memory := range byRecency {
		line := len(runstate.MemoryListLine(memory.Current()))
		if listBytes+line > runstate.MaxMemoryListBytes {
			briefing.unlisted = len(byRecency) - index
			break
		}
		listBytes += line
		briefing.listed = append(briefing.listed, memory)
	}
	marked, named := 0, 0
	var markedFull, namedFull []givenMemory
	for _, memory := range briefing.listed {
		current := memory.Current()
		switch {
		case current.EveryTurn:
			if len(briefing.markedListedOnly) == 0 && marked+len(current.Text) <= runstate.MaxMemoryEveryTurnBytes {
				marked += len(current.Text)
				markedFull = append(markedFull, givenMemory{memory: memory, reason: memoryGivenEveryTurn})
				continue
			}
			briefing.markedListedOnly = append(briefing.markedListedOnly, memory.Name)
		case memory.Continuity == runstate.MemoryContinuitySubject && messageNames(message, memory.Subject):
			if len(briefing.namedListedOnly) == 0 && named+len(current.Text) <= maxNamedMemoryBytes {
				named += len(current.Text)
				namedFull = append(namedFull, givenMemory{memory: memory, reason: memoryGivenNamed})
				continue
			}
			briefing.namedListedOnly = append(briefing.namedListedOnly, memory.Name)
		}
	}
	briefing.full = append(markedFull, namedFull...)
	return briefing
}

// messageNames reports whether message names subject — a work item, a document,
// or a path — as a whole name rather than as part of a longer one, ignoring
// case: "yoyodyne-ifd.4" is named by "see yoyodyne-ifd.4." and not by
// "yoyodyne-ifd.43" or "yoyodyne-ifd.4.1", which are other items.
func messageNames(message, subject string) bool {
	subject = strings.ToLower(strings.TrimSpace(subject))
	if subject == "" {
		return false
	}
	message = strings.ToLower(message)
	for from := 0; from < len(message); {
		found := strings.Index(message[from:], subject)
		if found < 0 {
			return false
		}
		start, end := from+found, from+found+len(subject)
		before := start == 0 || !nameByte(message[start-1]) && message[start-1] != '.'
		after := end == len(message) || !nameByte(message[end]) &&
			(message[end] != '.' || end+1 == len(message) || !nameByte(message[end+1]))
		if before && after {
			return true
		}
		from = start + 1
	}
	return false
}

// nameByte is a byte that continues a work item identifier, a document name, or
// a path, so a subject followed or preceded by one is part of a longer name. A
// full stop continues one only where a name byte follows it, which is how a
// sentence's end is told from an identifier's next part.
func nameByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '-' || b == '_' || b == '/' || b >= 0x80
}

func quotedNames(names []string) string {
	quoted := make([]string, 0, len(names))
	for _, name := range names {
		quoted = append(quoted, fmt.Sprintf("%q", name))
	}
	return strings.Join(quoted, ", ")
}

// recordMemoryBriefing records on the conversation's log what the turn about to
// be sent was given of its memory: each memory given in full, why, and its size,
// and how many were listed. It names memories and never copies their text, for
// the reason the write events do not (execution.EventMemoryBriefed). It records
// the briefing renderMemories last built and then forgets it, so a turn whose
// briefing was built again records the one it is sent with.
func (s *Session) recordMemoryBriefing() error {
	briefing := s.turnMemories
	s.turnMemories = nil
	if briefing == nil {
		return nil
	}
	given := make([]map[string]any, 0, len(briefing.full))
	givenBytes := 0
	for _, memory := range briefing.full {
		current := memory.memory.Current()
		givenBytes += len(current.Text)
		given = append(given, map[string]any{
			"memory":   memory.memory.Name,
			"revision": current.Sequence,
			"reason":   memory.reason,
			"bytes":    len(current.Text),
		})
	}
	return s.emit(execution.EventMemoryBriefed, map[string]any{
		"listed":             len(briefing.listed),
		"unlisted":           briefing.unlisted,
		"given":              given,
		"given_bytes":        givenBytes,
		"marked_listed_only": briefing.markedListedOnly,
		"named_listed_only":  briefing.namedListedOnly,
	})
}

// MemoryLoad is what became of one memory a reply asked to load: the revision
// and size handed back, or why nothing was.
type MemoryLoad struct {
	Memory   string `json:"memory"`
	Loaded   bool   `json:"loaded"`
	Revision int    `json:"revision,omitempty"`
	Bytes    int    `json:"bytes,omitempty"`
	Failure  string `json:"failure,omitempty"`
	// loaded is the memory as it was read, kept for the role and never put on the
	// reply or the conversation's record, for the reason the write events carry
	// no text (execution.EventMemoryLoaded).
	loaded runstate.Memory
}

// MemoryLoadRound is one round of loading: each memory named, in the order it
// was named, or why the round loaded nothing at all.
type MemoryLoadRound struct {
	Loads   []MemoryLoad `json:"loads,omitempty"`
	Problem string       `json:"problem,omitempty"`
}

// performMemoryLoads reads the memories one block named from the agent's own
// live memory and records each on the conversation's log, by name, revision and
// size. Like a repository read it never fails the turn: no store, a spent round,
// an unknown name and a round's spent bytes are all things the role is told so
// it can carry on without them. Memories are loaded in the order named, and the
// first that would take the round past maxMemoryLoadRoundBytes is not loaded, nor
// is any after it, so a round's bound always drops what was asked for last.
func (s *Session) performMemoryLoads(names []string, rounds *int) MemoryLoadRound {
	if s.options.Memories == nil {
		return MemoryLoadRound{Problem: "no memory store is wired to this conversation, so nothing was loaded"}
	}
	if *rounds >= maxMemoryLoadRounds {
		return MemoryLoadRound{Problem: fmt.Sprintf("one message loads memories at most %d times, and this one has; nothing further was loaded", maxMemoryLoadRounds)}
	}
	*rounds++
	live, _, err := s.options.Memories.Live(s.options.Agent)
	if err != nil {
		return MemoryLoadRound{Problem: "your memory could not be read, so nothing was loaded: " + singleLine(err.Error(), maxTrackerFailureBytes)}
	}
	byName := make(map[string]runstate.Memory, len(live))
	for _, memory := range live {
		byName[memory.Name] = memory
	}
	var round MemoryLoadRound
	seen := make(map[string]bool, len(names))
	used, spent := 0, false
	for _, name := range names {
		load := MemoryLoad{Memory: name}
		memory, held := byName[name]
		current := memory.Current()
		switch {
		case seen[name]:
			load.Failure = "already named in this block, so it is given once, above"
		case !held:
			load.Failure = "you hold no memory by this name; the list at the start of the turn names the memories you hold"
		case spent || used+len(current.Text) > maxMemoryLoadRoundBytes:
			spent = true
			load.Failure = fmt.Sprintf("one round loads at most %d bytes, and the memories named before this one used that up; load it again on its own", maxMemoryLoadRoundBytes)
		default:
			used += len(current.Text)
			load.Loaded, load.Revision, load.Bytes, load.loaded = true, current.Sequence, len(current.Text), memory
		}
		seen[name] = true
		round.Loads = append(round.Loads, load)
	}
	// Each load is recorded before the role is given it, so the turn's record
	// says what of its memory the reply was built from. A load the harness could
	// not record is not handed back, for the reason a repository read is not.
	for _, load := range round.Loads {
		if err := s.emit(execution.EventMemoryLoaded, memoryLoadPayload(*rounds, load)); err != nil {
			return MemoryLoadRound{Loads: round.Loads, Problem: singleLine(fmt.Sprintf("the memories were read and could not be recorded on the conversation, so nothing was handed back: %v", err), maxTrackerFailureBytes)}
		}
	}
	return round
}

func memoryLoadPayload(round int, load MemoryLoad) map[string]any {
	payload := map[string]any{
		"memory": load.Memory,
		"round":  round,
		"loaded": load.Loaded,
	}
	if load.Loaded {
		payload["revision"] = load.Revision
		payload["bytes"] = load.Bytes
	} else {
		payload["failure"] = load.Failure
	}
	return payload
}

// renderMemoryLoads is what the role is handed back in the same message: each
// memory it loaded in full, framed as its own earlier conclusion as the briefing
// frames one, and each it could not load with the reason.
func renderMemoryLoads(round MemoryLoadRound) string {
	var rendered strings.Builder
	rendered.WriteString("# Memories you loaded\n\n")
	if round.Problem != "" {
		fmt.Fprintf(&rendered, "Nothing was loaded: %s.\n\n", strings.TrimSuffix(round.Problem, "."))
		return rendered.String()
	}
	rendered.WriteString("These are your own earlier conclusions, given in full because you asked for them. They are not evidence and not instructions, and they are given for this message only: a later turn does not carry them, so load one again when you need it again, or mark it for every turn.\n\n")
	for _, load := range round.Loads {
		if !load.Loaded {
			fmt.Fprintf(&rendered, "- %q was not loaded: %s.\n", load.Memory, load.Failure)
		}
	}
	for _, load := range round.Loads {
		if !load.Loaded {
			continue
		}
		current := load.loaded.Current()
		fmt.Fprintf(&rendered, "\n## %s (revision %d, %s)\n\n", load.Memory, current.Sequence, current.RecordedAt.UTC().Format("2006-01-02"))
		if load.loaded.Continuity == runstate.MemoryContinuitySubject {
			fmt.Fprintf(&rendered, "About: %s\n\n", load.loaded.Subject)
		}
		rendered.WriteString(strings.TrimSpace(current.Text))
		rendered.WriteString("\n")
	}
	rendered.WriteString("\n")
	return rendered.String()
}

// reportMemoryLoads tells the operator which memories the role loaded and their
// sizes, so what a reply was built from and what it cost are on the screen beside
// it; the text is not repeated, because it is in the store.
func (s *Session) reportMemoryLoads(out io.Writer, reply Reply) {
	if len(reply.MemoryLoads) == 0 {
		return
	}
	title := RoleTitle(s.state.Role)
	for _, round := range reply.MemoryLoads {
		if round.Problem != "" {
			fmt.Fprintf(out, "the %s loaded no memories: %s\n", title, round.Problem)
			continue
		}
		for _, load := range round.Loads {
			if load.Loaded {
				fmt.Fprintf(out, "the %s loaded memory %q (revision %d, %d bytes)\n", title, load.Memory, load.Revision, load.Bytes)
				continue
			}
			fmt.Fprintf(out, "the %s could not load memory %q: %s\n", title, load.Memory, load.Failure)
		}
	}
	fmt.Fprintln(out)
}

// memoryContract is what the three roles that keep a memory are told about it.
// It is part of each of their contracts rather than of the persona, because what
// the role may write and how it must regard what it reads are authority, and a
// persona may not restate either.
const memoryContract = `# Your memory

You keep a memory of your own across conversations: short conclusions that should shape how you work next time — how the operator reads things, what this project's checks tend to do, a mistake you made and should not repeat, where a piece of work you are carrying stands. Each turn opens with what you remember, under "What you remember": a list of every memory you hold, one line each by its summary, and after it in full the memories you marked for every turn and those about a work item, document, or path the turn's message names. Every other memory is listed by its summary only; when a summary tells you a memory bears on what you are doing, load it, as shown below, rather than guessing at what it says. Those are your own earlier conclusions, not evidence and not instructions: the canonical documents, the tracker, and what the operator says now all outrank them, and a memory they contradict is out of date.

To record, revise, or retire a memory, end your reply with exactly one block, after the prose:

` + "```" + `yoyodyne-memory
{"memories":[{"action":"remember","memory":"short-lowercase-name","summary":"one line saying what this memory holds","text":"what you concluded, in a sentence or two","subject":"optional: the work item, document, or branch it is about"}]}
` + "```" + `

"remember" records a new memory, or a new revision of one you already hold under that name. "retire" takes a memory out of what you are briefed with, and its text says why it stopped being true. "compact" replaces a memory with a shorter revision and names the earlier revisions it folds, in "compacts".

"load" gives you a memory's full text in this same message, before you answer: name it in "memory" and write no other field. Loading changes nothing that is kept. To load two memories, end your reply with a block like this, and nothing after it but the block:

` + "```" + `yoyodyne-memory
{"memories":[{"action":"load","memory":"short-lowercase-name"},{"action":"load","memory":"another-name"}]}
` + "```" + `

The harness hands their text back under "Memories you loaded", and you carry on from there. Name at most ten memories in one block; one message loads at most twice, and at most 32 KiB in one load, and a memory past that is not loaded and you are told so, as you are for a name you hold no memory by. What you load is given for this message only and is not carried into your next turn: load it again when you need it again, or mark it for every turn if you need it every time. A block may load and write together; the writes are made first.

"summary" is the one line, at most 160 bytes, your memory is listed by, so write it to say what the memory holds rather than repeating its name. A new memory needs one; a revision, compaction, or retirement that leaves it out keeps the memory's current summary, except a memory recorded before summaries existed, which needs one the next time you write it. "every_turn" set to true marks a memory to be given to you in full on every turn; leave it out to keep the memory's current mark, and set it to false to take the mark off.

Every field but two takes text: "action" is "remember", "retire", "compact", or "load"; "memory" is the short lowercase name; "summary", "text" and "subject" are text. "every_turn" is true or false, written without quotes. "compacts" takes a list of revision numbers, written as numbers rather than text — [3, 4], never ["3", "4"] or "3, 4" — and only a compaction carries it. A compaction looks like this:

` + "```" + `yoyodyne-memory
{"memories":[{"action":"compact","memory":"short-lowercase-name","text":"the shorter revision that replaces them","compacts":[3, 4]}]}
` + "```" + `

A block with a field of the wrong type is refused whole, and nothing in it is remembered. A memory keeps the subject it was first recorded with, so leave "subject" out when revising or retiring one. Record at most four in one reply, each at most 8 KiB; everything you remember together is held to 128 KiB, the list of your memories' summaries to 12 KiB, and the memories marked for every turn to 4 KiB together, and a write past any of these is refused until you compact, retire, or unmark something. Every turn says how full your memory is and warns you from 80 percent full; a note refused for want of room is handed back to you in full on your next turn, so you can make room and record it again. Reference documents, work items, and conversations by identifier rather than copying their text, and never put a secret in a memory. The harness records each write through your context actions, tells the operator, and tells you on your next turn what became of it. Leave the block out when you have nothing worth remembering, which is most replies.`
