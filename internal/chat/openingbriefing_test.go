package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// groundPicture is what the fake ground's Gather returns in these tests, so a
// prompt carrying it is a prompt carrying a picture the session gathered.
const groundPicture = "# Product context\n\nThe picture the session gathered for itself.\n"

// openedWithoutBriefing is the options `yoyo chat` opens with: a ground and no
// picture gathered beforehand.
func openedWithoutBriefing(t *testing.T, provider *fakeBackend, root string, ground *fakeGround) Options {
	t.Helper()
	options := testOptions(t, provider)
	options.Store = newTestStore(t, root)
	options.Briefing = Briefing{}
	options.Ground = ground
	return options
}

func lastMeasurement(t *testing.T, root string, session *Session) PictureAge {
	t.Helper()
	measured := eventsOfType(t, root, session, execution.EventContextMeasured)
	if len(measured) == 0 {
		t.Fatal("no context.measured event was recorded")
	}
	var age PictureAge
	if err := json.Unmarshal(measured[len(measured)-1].Payload, &age); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	return age
}

// A message to a resumed conversation reads the freshness measurement and
// nothing else: no tracker listing, no docket, no bundle of the documents. The
// session it resumes already holds its picture, so a picture gathered for it
// would be thrown away, and the record says the measurement was all it read.
func TestAMessageToAResumedConversationGathersNoPicture(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	first := &fakeGround{briefing: Briefing{Text: groundPicture, GatheredAt: gatheredAt, Commit: "a1a1a1a1"}}
	opening := openedWithoutBriefing(t, &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", ResolvedModel: "claude-opus-5", FinalText: "Noted."},
	}}, root, first)
	if _, err := openTestSession(t, opening).Send(context.Background(), "Remember that."); err != nil {
		t.Fatalf("first Send() error = %v", err)
	}

	ground := &fakeGround{briefing: Briefing{Text: groundPicture, GatheredAt: fixedClock{}.Now()}}
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", ResolvedModel: "claude-opus-5", FinalText: "Still noted."},
	}}
	resumed := openTestSession(t, openedWithoutBriefing(t, provider, root, ground))
	if !resumed.Resumed() {
		t.Fatal("the recorded conversation was not resumed")
	}
	if _, err := resumed.Send(context.Background(), "Anything new?"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if ground.gathers != 0 {
		t.Fatalf("a message to a resumed conversation gathered a picture %d time(s), want none", ground.gathers)
	}
	if len(ground.compared) != 1 || ground.compared[0].Commit != "a1a1a1a1" {
		t.Fatalf("compared against %#v, want the one measurement from the recorded picture", ground.compared)
	}
	if strings.Contains(provider.requests[0].Prompt, "The picture the session gathered for itself.") {
		t.Fatalf("the resumed turn carried a picture: %q", provider.requests[0].Prompt)
	}
	if age := lastMeasurement(t, root, resumed); age.Read != PictureReadMeasurement || age.Outcome != PictureCurrent {
		t.Fatalf("measurement = %#v, want the measurement alone", age)
	}
}

// A conversation's first turn carries a whole picture, so it gathers one, once,
// before it is measured, and the record says so. Opening it gathered nothing.
func TestAFirstTurnGathersThePictureItCarries(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	ground := &fakeGround{briefing: Briefing{
		Text: groundPicture, GatheredAt: fixedClock{}.Now(), Commit: "b2b2b2b2",
		Problems: []string{"a design could not be read"},
	}}
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-2", ResolvedModel: "claude-opus-5", FinalText: "Noted."},
	}}
	options := openedWithoutBriefing(t, provider, root, ground)
	var warnings bytes.Buffer
	options.BriefingWarnings = &warnings
	session := openTestSession(t, options)
	if ground.gathers != 0 {
		t.Fatalf("opening the conversation gathered %d time(s)", ground.gathers)
	}
	if freshness := session.Freshness(context.Background()); !strings.Contains(freshness, "the first message gathers it") {
		t.Fatalf("Freshness() = %q, want it to say no picture is gathered yet", freshness)
	}
	if _, err := session.Send(context.Background(), "Hello."); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if ground.gathers != 1 {
		t.Fatalf("the first turn gathered %d time(s), want once", ground.gathers)
	}
	if !strings.Contains(provider.requests[0].Prompt, "The picture the session gathered for itself.") {
		t.Fatalf("the first turn did not carry the gathered picture: %q", provider.requests[0].Prompt)
	}
	if !strings.Contains(warnings.String(), "warning: a design could not be read") {
		t.Fatalf("warnings = %q, want what the picture could not read", warnings.String())
	}
	age := lastMeasurement(t, root, session)
	if age.Read != PictureReadBriefing || age.Commit != "b2b2b2b2" {
		t.Fatalf("measurement = %#v, want the first turn's gathered picture", age)
	}
}

// A resumed turn rebuilt for a provider holding no session carries a picture,
// so that is where it is gathered: once, for the rebuild.
func TestARebuiltTurnGathersThePictureTheRebuildCarries(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	first := &fakeGround{briefing: Briefing{Text: groundPicture, GatheredAt: gatheredAt}}
	opening := openedWithoutBriefing(t, &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-2", ResolvedModel: "claude-opus-5", FinalText: "Noted."},
	}}, root, first)
	if _, err := openTestSession(t, opening).Send(context.Background(), "Remember that."); err != nil {
		t.Fatalf("first Send() error = %v", err)
	}
	// The record keeps no provider session, so the next turn has none to resume
	// and is rebuilt from the record.
	store := newTestStore(t, root)
	recorded, err := store.Load(runstate.ConversationIdentity{Agent: string(domain.RoleProductManager), Role: domain.RoleProductManager})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	recorded.ProviderSessionID = ""
	if err := store.Save(recorded); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	ground := &fakeGround{briefing: Briefing{Text: groundPicture, GatheredAt: fixedClock{}.Now()}}
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-3", ResolvedModel: "claude-opus-5", FinalText: "Still noted."},
	}}
	resumed := openTestSession(t, openedWithoutBriefing(t, provider, root, ground))
	if _, err := resumed.Send(context.Background(), "Anything new?"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if ground.gathers != 1 {
		t.Fatalf("the rebuilt turn gathered %d time(s), want once", ground.gathers)
	}
	prompt := provider.requests[0].Prompt
	if !strings.HasPrefix(prompt, rebuiltContextHeader) || !strings.Contains(prompt, "The picture the session gathered for itself.") {
		t.Fatalf("the rebuilt turn = %q, want the rebuild carrying the gathered picture", prompt)
	}
	if age := lastMeasurement(t, root, resumed); age.Read != PictureReadMeasurement {
		t.Fatalf("measurement = %#v, want the measurement alone before the rebuild", age)
	}
}
