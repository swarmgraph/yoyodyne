package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

// A recurring turn starting a session of its own is handed its picture whole,
// so a re-read an earlier turn left waiting is not what it carries: that
// picture can be hours old in the tracker while still inside the landing
// threshold, which counts commits and not tracker writes, and its listing then
// says "relevant goals: none recorded" for goals recorded since. The pass reads
// the tracker afresh instead, and the turn carries what it read.
func TestAFreshPassReadsAfreshRatherThanCarryingAWaitingPicture(t *testing.T) {
	t.Parallel()

	const (
		before = "- yoyodyne-task [open, p2, task] Rename the goal\n    relevant goals: none recorded\n"
		after  = "- yoyodyne-task [open, p2, task] Rename the goal\n    relevant goals: Maintain a traceable chain.\n"
	)
	root := t.TempDir()
	// The first process: a turn that lands, and then a turn past the threshold
	// whose provider fails after the harness has re-read, which leaves that
	// re-read waiting on the record.
	provider := &fakeBackend{
		results: []backendapi.RunResult{{SessionID: "session-1", ResolvedModel: "claude-opus-5", FinalText: "Noted."}},
		errs:    []error{nil, errors.New("the turn was refused")},
	}
	ground := &fakeGround{briefing: Briefing{Text: "# Product context\n\n" + before, GatheredAt: fixedClock{}.Now(), Commit: "b2b2b2b2b2b2b2b2"}}
	options := testOptions(t, provider)
	options.Store = newTestStore(t, root)
	options.Ground = ground
	options.Briefing.GatheredAt = gatheredAt
	options.Briefing.Commit = "a1a1a1a1a1a1a1a1"
	session := openTestSession(t, options)
	if _, err := session.Send(context.Background(), "Remember that."); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	ground.movement = Movement{Commits: 500}
	if _, err := session.Send(context.Background(), "What moved?"); err == nil {
		t.Fatal("the second turn was expected to fail")
	}
	identity := runstate.ConversationIdentity{Agent: string(domain.RoleProductManager), Role: domain.RoleProductManager}
	if recorded, err := newTestStore(t, root).Load(identity); err != nil || recorded.PendingPicture == nil {
		t.Fatalf("Load() = %#v, %v; want the re-read left waiting", recorded.PendingPicture, err)
	}

	// The next process opens a recurring pass. The branch has barely moved, so
	// the waiting picture is inside the threshold, but the goals were recorded
	// after it was read.
	passProvider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "pass-session", ResolvedModel: "claude-opus-5", FinalText: "Pass done."}}}
	passGround := &fakeGround{
		movement: Movement{Commits: 3, TrackerChanges: 1},
		briefing: Briefing{Text: "# Product context\n\n" + after, GatheredAt: fixedClock{}.Now(), Commit: "c3c3c3c3c3c3c3c3"},
	}
	passOptions := testOptions(t, passProvider)
	passOptions.Store = newTestStore(t, root)
	passOptions.Ground = passGround
	pass := openTestSession(t, passOptions)
	pass.ForPass("product-manager-sweep#1")
	reply, err := pass.Send(context.Background(), "Your recurring pass.")
	if err != nil {
		t.Fatalf("pass Send() error = %v", err)
	}
	if passGround.gathers != 1 {
		t.Fatalf("the fresh pass gathered %d time(s), want one fresh read", passGround.gathers)
	}
	// A pass carries its picture in its instructions and its message together
	// (passcontext.go), so both are read.
	prompt := passProvider.requests[0].SystemPrompt + passProvider.requests[0].Prompt
	if !strings.Contains(prompt, after) || strings.Contains(prompt, "relevant goals: none recorded") {
		t.Fatalf("the fresh pass = %q, want the listing read for it, with the goals recorded since", prompt)
	}
	if reply.Picture == nil || reply.Picture.Carried || reply.Picture.Outcome != PictureRefreshed || reply.Picture.RefreshedTo != "c3c3c3c3c3c3c3c3" {
		t.Fatalf("reply.Picture = %#v, want a picture read for this pass rather than carried", reply.Picture)
	}
	recorded, err := newTestStore(t, root).Load(identity)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	// The pass's picture went to a session of its own, so a re-read is still owed
	// to the conversation's session: the one this pass read, which replaces the
	// older one waiting, measured from the picture that session last received.
	if waiting := recorded.PendingPicture; waiting == nil || waiting.Commit != "c3c3c3c3c3c3c3c3" || waiting.ReplacesCommit != "a1a1a1a1a1a1a1a1" {
		t.Fatalf("waiting picture = %#v, want the pass's read waiting for the conversation's session", waiting)
	}
	text, err := newTestStore(t, root).PendingPictureText(identity)
	if err != nil || !strings.Contains(text, after) {
		t.Fatalf("PendingPictureText() = %q, %v; want the pass's read", text, err)
	}
}

// A message that continues a conversation still carries a waiting re-read
// rather than reading again, which is what keeps a burst of failing turns from
// costing a re-read apiece; only a pass that starts a session of its own reads
// afresh.
func TestAContinuingTurnStillCarriesAWaitingPicture(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	provider := &fakeBackend{
		results: []backendapi.RunResult{{SessionID: "session-1", ResolvedModel: "claude-opus-5", FinalText: "Noted."}},
		errs:    []error{nil, errors.New("the turn was refused")},
	}
	ground := &fakeGround{briefing: Briefing{Text: "# Product context\n\nWaiting.\n", GatheredAt: fixedClock{}.Now(), Commit: "b2b2b2b2b2b2b2b2"}}
	options := testOptions(t, provider)
	options.Store = newTestStore(t, root)
	options.Ground = ground
	options.Briefing.GatheredAt = gatheredAt
	options.Briefing.Commit = "a1a1a1a1a1a1a1a1"
	session := openTestSession(t, options)
	if _, err := session.Send(context.Background(), "Remember that."); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	ground.movement = Movement{Commits: 500}
	if _, err := session.Send(context.Background(), "What moved?"); err == nil {
		t.Fatal("the second turn was expected to fail")
	}

	nextProvider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", ResolvedModel: "claude-opus-5", FinalText: "From the waiting picture."}}}
	nextGround := &fakeGround{movement: Movement{Commits: 3}, briefing: Briefing{Text: "# Product context\n\nNewer.\n", GatheredAt: fixedClock{}.Now(), Commit: "c3c3c3c3c3c3c3c3"}}
	nextOptions := testOptions(t, nextProvider)
	nextOptions.Store = newTestStore(t, root)
	nextOptions.Ground = nextGround
	reply, err := openTestSession(t, nextOptions).Send(context.Background(), "And now?")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if nextGround.gathers != 0 || reply.Picture == nil || !reply.Picture.Carried {
		t.Fatalf("gathers = %d, picture = %#v; want the waiting picture carried", nextGround.gathers, reply.Picture)
	}
}
