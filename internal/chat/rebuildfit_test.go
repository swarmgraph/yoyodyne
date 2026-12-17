package chat

// A rebuild past the limit on one turn's input is made smaller until it fits,
// rather than refusing the turn: the refusal was met again by every later turn,
// because each one rebuilds the same record, so a conversation in that state
// could take no turn at all until somebody started it afresh.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/contextbundle"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// overLimitBriefing is a picture that does not fit within MaxTurnInputBytes on
// its own, made of product intent that may give way around fixed sections and
// the standing goals, which may not. It is product intent because that is what
// a rebuilt conversation keeps of a picture; every other document it leaves
// out from the start (contextbundle.RebuildContext).
func overLimitBriefing(t *testing.T) string {
	t.Helper()
	return largeBriefingOf(t, MaxTurnInputBytes+(1<<20), "## "+contextbundle.IntentHeading+": docs/product/large-")
}

// largeBriefing is a picture carrying at least size bytes of designs that may
// give way, beside fixed sections and the standing goals, which may not.
func largeBriefing(t *testing.T, size int) string {
	t.Helper()
	return largeBriefingOf(t, size, "## Design: docs/designs/large-")
}

// largeBriefingOf is largeBriefing with sections opened by heading, followed
// by a name of their own.
func largeBriefingOf(t *testing.T, size int, heading string) string {
	t.Helper()
	briefing := assembledBriefing(t, 0, 0, 0)
	filler := strings.Repeat("a design paragraph that may give way when the picture is too large\n", 1<<10)
	var designs strings.Builder
	for index := 0; designs.Len() < size; index++ {
		designs.WriteString(heading + string(rune('a'+index%26)) + string(rune('a'+index/26)) + ".md\n\n")
		designs.WriteString(filler)
		designs.WriteString("\n")
	}
	at := strings.Index(briefing, "## Design:")
	if at < 0 {
		t.Fatalf("the assembled briefing carries no design section to add beside:\n%s", briefing)
	}
	return briefing[:at] + designs.String() + briefing[at:]
}

// The case this exists for: a conversation whose session is past its budget
// and whose picture is past what one turn may hold. Its next turn, in a process
// opened afresh on the same record, compacts the session, shortens the picture
// in the rebuild, says so, and is sent.
func TestARebuildOverTheTurnLimitIsShortenedAndTheTurnIsSent(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	first := &speakingBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "Two goals, then."}}}
	options := compactingOptions(t, root, first, 1)
	if _, err := openTestSession(t, options).Send(context.Background(), "what should we do?"); err != nil {
		t.Fatalf("Send() error = %v on the first turn", err)
	}
	store := newTestStore(t, root)
	before, err := store.Load(options.identity())
	if err != nil {
		t.Fatal(err)
	}
	before.PendingConcerns = []runstate.PendingConcern{{ID: "c1.1", Kind: "conflict", Question: "Does the goal still stand?", Turn: 1}}
	if err := store.Save(before); err != nil {
		t.Fatal(err)
	}

	briefing := overLimitBriefing(t)
	later := &speakingBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: "Nothing to save."},
		{SessionID: "session-2", FinalText: "The second one first."},
	}}
	reopened := compactingOptions(t, root, later, 1)
	reopened.Briefing.Text = briefing
	session := openTestSession(t, reopened)
	if _, err := session.Send(context.Background(), "and after that?"); err != nil {
		t.Fatalf("Send() error = %v, want the turn sent with the rebuild shortened", err)
	}

	asked := later.requests[len(later.requests)-1]
	if asked.SessionID != "" || !strings.HasPrefix(asked.Prompt, rebuiltContextHeader) {
		t.Fatalf("session = %q, want the turn sent rebuilt with no session", asked.SessionID)
	}
	if size := len(asked.SystemPrompt) + len(asked.Prompt); size > MaxTurnInputBytes {
		t.Fatalf("the turn sent is %d bytes, want it within %d", size, MaxTurnInputBytes)
	}
	for _, want := range []string{rebuiltPictureShortened, contextbundle.RebuildHeading, standingGoalsLine,
		"Current work stays in the briefing", "Two goals, then.", "and after that?"} {
		if !strings.Contains(asked.Prompt, want) {
			t.Fatalf("the rebuilt turn lacks %q", want)
		}
	}

	var compacted struct {
		BriefingBytes       int                           `json:"briefing_bytes"`
		BriefingFittedBytes int                           `json:"briefing_fitted_bytes"`
		Sections            []contextbundle.FittedSection `json:"briefing_sections"`
	}
	if err := json.Unmarshal([]byte(onlyEventPayload(t, root, session, execution.EventSessionCompacted)), &compacted); err != nil {
		t.Fatal(err)
	}
	if compacted.BriefingBytes != len(strings.TrimSpace(briefing)) || compacted.BriefingFittedBytes >= compacted.BriefingBytes || len(compacted.Sections) == 0 {
		t.Fatalf("session.compacted = %+v, want what the picture was shortened from and to, and what gave way", compacted)
	}

	after, err := store.Load(options.identity())
	if err != nil {
		t.Fatal(err)
	}
	if len(after.PendingConcerns) != 1 || after.PendingConcerns[0].ID != "c1.1" {
		t.Fatalf("pending questions = %+v, want the unanswered question kept on the record", after.PendingConcerns)
	}
	if after.ProviderSessionID != "session-2" {
		t.Fatalf("session = %q, want the new session the turn started", after.ProviderSessionID)
	}
}

// Where what may give way has all given way and the rebuild still does not fit
// beside the turn, the turn is refused once, naming each part's size, and
// nothing is sent.
func TestARebuildThatCannotFitIsRefusedNamingTheSizes(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	first := &speakingBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "Two goals, then."}}}
	options := compactingOptions(t, root, first, 1)
	if _, err := openTestSession(t, options).Send(context.Background(), "what should we do?"); err != nil {
		t.Fatalf("Send() error = %v on the first turn", err)
	}

	// A work items section never gives way, so a picture made large by one has
	// nothing to shorten.
	fixed := assembledBriefing(t, 0, 0, 0) + "\n## Beads work items\n\n" +
		strings.Repeat("- an open work item that never gives way\n", (MaxTurnInputBytes+(1<<20))/41)
	later := &speakingBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "Nothing to save."}}}
	reopened := compactingOptions(t, root, later, 1)
	reopened.Briefing.Text = fixed
	session := openTestSession(t, reopened)

	_, err := session.Send(context.Background(), "and after that?")
	var tooLarge *RebuildTooLarge
	if !errors.Is(err, ErrCompactionFailed) || !errors.As(err, &tooLarge) {
		t.Fatalf("Send() error = %v, want a failed compaction naming the sizes", err)
	}
	if tooLarge.TotalBytes <= tooLarge.LimitBytes || tooLarge.PictureBytes == 0 || tooLarge.TurnBytes == 0 {
		t.Fatalf("refusal = %+v, want each part's size", tooLarge)
	}
	for _, request := range later.requests {
		if request.SessionID == "" {
			t.Fatal("a turn was sent with a rebuild that does not fit")
		}
	}

	// The refusal is on the record for status to say the conversation is
	// stopped, naming the sizes, and the first turn served clears it.
	store := newTestStore(t, root)
	recorded, err := store.Load(options.identity())
	if err != nil {
		t.Fatal(err)
	}
	stopped := recorded.TurnTooLarge
	if stopped == nil || stopped.Refusals != 1 || stopped.RequestBytes != tooLarge.TotalBytes || stopped.LimitBytes != MaxTurnInputBytes ||
		!strings.Contains(stopped.Problem, "rebuilt context") {
		t.Fatalf("recorded refusal = %+v, want the turn too large and its sizes", stopped)
	}
	recovered := &speakingBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: "Nothing to save."},
		{SessionID: "session-2", FinalText: "The second one first."},
	}}
	if _, err := openTestSession(t, compactingOptions(t, root, recovered, 1)).Send(context.Background(), "and after that?"); err != nil {
		t.Fatalf("Send() error = %v once the picture fits again", err)
	}
	if recorded, err = store.Load(options.identity()); err != nil || recorded.TurnTooLarge != nil {
		t.Fatalf("recorded refusal = %+v (%v), want it cleared by the turn served", recorded.TurnTooLarge, err)
	}
}

// What has been said gives way only after the picture has: a rebuild that the
// picture's shortening alone brings within the limit keeps the conversation's
// recent messages.
func TestARebuildKeepsWhatWasSaidWhileThePictureCanGiveWay(t *testing.T) {
	t.Parallel()

	options := testOptions(t, &speakingBackend{})
	options.Briefing.Text = overLimitBriefing(t)
	session := openTestSession(t, options)
	session.state.Turns = 1
	events := []execution.Event{
		mustEvent(t, 1, execution.EventOperatorMessage, "what should we do?"),
		mustEvent(t, 2, execution.EventAgentMessage, "Two goals, then."),
	}
	rebuilt, fitted, err := session.fitRebuild(events, sessionCompacted, strings.TrimSpace(options.Briefing.Text),
		MaxTurnInputBytes-(64<<10), execution.NewRedactor())
	if err != nil {
		t.Fatalf("fitRebuild() error = %v", err)
	}
	if fitted == nil || !strings.Contains(rebuilt, "Two goals, then.") || strings.Contains(rebuilt, "earlier message(s) are not carried") {
		t.Fatalf("the rebuild dropped what was said while the picture could still give way")
	}
	if len(rebuilt) > MaxTurnInputBytes-(64<<10) {
		t.Fatalf("rebuild = %d bytes, want it within the room it was given", len(rebuilt))
	}
}

func mustEvent(t *testing.T, sequence uint64, eventType execution.EventType, text string) execution.Event {
	t.Helper()
	event, err := execution.NewEvent("chat-test", sequence, fixedClock{}.Now(), eventType, "test", map[string]any{"text": text})
	if err != nil {
		t.Fatal(err)
	}
	return event
}

// A conversation started afresh carries the whole picture in its first turn's
// own message. A picture past the limit is shortened there too, saying what
// gave way, and the turn is sent rather than refused.
func TestAFirstTurnCarryingAPictureOverTheLimitIsShortenedAndSent(t *testing.T) {
	t.Parallel()

	provider := &speakingBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "Two goals, then."}}}
	options := testOptions(t, provider)
	// The picture is within what may be kept of it, and the role's instructions
	// beside it take the turn past the limit.
	options.Briefing.Text = largeBriefing(t, MaxTurnInputBytes-(256<<10))
	options.Persona += "\n" + strings.Repeat("A long persona line that sits beside the picture in every turn.\n", (512<<10)/64)
	session := openTestSession(t, options)
	if size := len(options.Briefing.Text) + len(options.Persona); size <= MaxTurnInputBytes {
		t.Fatalf("the picture and persona are %d bytes, want them past the limit", size)
	}
	if _, err := session.Send(context.Background(), "what should we do?"); err != nil {
		t.Fatalf("Send() error = %v, want the first turn sent with its picture shortened", err)
	}
	asked := provider.requests[0]
	if size := len(asked.SystemPrompt) + len(asked.Prompt); size > MaxTurnInputBytes {
		t.Fatalf("the turn sent is %d bytes, want it within %d", size, MaxTurnInputBytes)
	}
	for _, want := range []string{contextbundle.FittedHeading, standingGoalsLine, "Current work stays in the briefing", "what should we do?"} {
		if !strings.Contains(asked.Prompt, want) {
			t.Fatalf("the first turn lacks %q", want)
		}
	}
	if session.state.TurnTooLarge != nil {
		t.Fatalf("recorded refusal = %+v, want none for a turn that was sent", session.state.TurnTooLarge)
	}
}

// A first turn whose picture cannot be shortened enough is refused, and only
// then recorded for status as too large with everything that may be shortened
// shortened.
func TestAFirstTurnThatCannotBeShortenedEnoughIsRecordedAsStopped(t *testing.T) {
	t.Parallel()

	provider := &speakingBackend{}
	options := testOptions(t, provider)
	options.Briefing.Text = assembledBriefing(t, 0, 0, 0) + "\n## Beads work items\n\n" +
		strings.Repeat("- an open work item that never gives way\n", (MaxTurnInputBytes+(1<<20))/41)
	session := openTestSession(t, options)
	if _, err := session.Send(context.Background(), "what should we do?"); !errors.Is(err, errTurnInputTooLarge) {
		t.Fatalf("Send() error = %v, want the turn refused as too large", err)
	}
	if len(provider.requests) != 0 {
		t.Fatalf("the provider was asked %d times, want none", len(provider.requests))
	}
	if stopped := session.state.TurnTooLarge; stopped == nil || stopped.RequestBytes <= MaxTurnInputBytes || stopped.LimitBytes != MaxTurnInputBytes {
		t.Fatalf("recorded refusal = %+v, want the turn's size and the limit", stopped)
	}
}
