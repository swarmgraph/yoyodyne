package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/contextbundle"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// docs/designs/refreshing-a-resumed-session.md, decision 1: a recurring pass's
// picture went to a session of its own, so it is not recorded as the one the
// conversation's session received. The kept picture and its form are
// unchanged, the refresh is still owed, and the next typed turn resumes the
// conversation's session carrying the changes against the picture it holds.
func TestAPassesPictureIsNotRecordedAsTheConversations(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	first := syntheticPicture("Brief.", []string{"yoyodyne-ifd.1 [open, p1] One"})
	second := syntheticPicture("Brief.", []string{"yoyodyne-ifd.1 [closed, p1] One"})
	provider := &speakingBackend{results: []backendapi.RunResult{
		{SessionID: "operator-session", ResolvedModel: "claude-opus-5", FinalText: "Briefed."},
		{SessionID: "pass-session", ResolvedModel: "claude-opus-5", FinalText: "The pass looked at the queue and closes here."},
		{SessionID: "operator-session", ResolvedModel: "claude-opus-5", FinalText: "Reconciled."},
	}}
	ground := &fakeGround{}
	options := testOptions(t, provider)
	options.Store = newTestStore(t, root)
	options.Ground = ground
	options.Briefing = Briefing{Text: first, GatheredAt: gatheredAt, Commit: "a1a1a1a1a1a1a1a1"}
	session := openTestSession(t, options)
	ctx := context.Background()
	if _, err := session.Send(ctx, "first"); err != nil {
		t.Fatalf("first Send() error = %v", err)
	}

	ground.movement = Movement{Commits: 30}
	ground.briefing = Briefing{Text: second, GatheredAt: fixedClock{}.Now(), Commit: "b2b2b2b2b2b2b2b2"}
	session.ForPass("product-manager-pass#1")
	if _, err := session.Send(ctx, "The pass's message."); err != nil {
		t.Fatalf("the pass's Send() error = %v", err)
	}
	if err := session.EndPass(); err != nil {
		t.Fatal(err)
	}
	if provider.requests[1].SessionID != "" {
		t.Fatalf("the pass resumed %q, want a session of its own", provider.requests[1].SessionID)
	}

	store := newTestStore(t, root)
	kept, err := store.DeliveredPictureText(productManagerIdentity())
	if err != nil {
		t.Fatalf("DeliveredPictureText() error = %v", err)
	}
	if kept != first {
		t.Fatalf("after the pass the kept picture is %d bytes, want the %d the conversation's session received", len(kept), len(first))
	}
	recorded, err := store.Load(productManagerIdentity())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if recorded.PendingPicture == nil || recorded.PendingPicture.Commit != "b2b2b2b2b2b2b2b2" || recorded.DeliveredPictureForm != "" {
		t.Fatalf("after the pass the record owes %+v in form %q, want the re-read still owed and the whole form kept",
			recorded.PendingPicture, recorded.DeliveredPictureForm)
	}

	ground.movement = Movement{Commits: 1}
	session.ForPass("")
	if _, err := session.Send(ctx, "back"); err != nil {
		t.Fatalf("the typed turn's Send() error = %v", err)
	}
	asked := provider.requests[2]
	if asked.SessionID != "operator-session" || !strings.Contains(asked.Prompt, changesLead) ||
		!strings.Contains(asked.Prompt, "+- yoyodyne-ifd.1 [closed, p1] One") || len(asked.Prompt) > maxTurnAfterRefreshBytes {
		t.Fatalf("the typed turn resumed %q with %d bytes, want the conversation's session given the changes since the picture it holds",
			asked.SessionID, len(asked.Prompt))
	}
}

// Decisions 2 and 3: a typed turn whose changes are larger than the picture a
// rebuild starts from is compacted, with its own reason, and served in a fresh
// session; the picture that rebuild carried is kept, in the rebuilt form; and
// the next refresh is measured in that form, so it carries only what moved and
// resumes the new session.
func TestATypedTurnTooFarBehindIsRebuiltAndTheNextRefreshCarriesOnlyWhatMoved(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	first := changedPicture("on the first reading", 60)
	second := changedPicture("on the second reading", 60)
	third := strings.Replace(second, "- yoyodyne-ifd.1 [open, p1] One", "- yoyodyne-ifd.1 [closed, p1] One", 1)
	start := contextbundle.RebuildContext(strings.TrimSpace(second), 0).Text
	if changes := pictureChanges(first, second); len(changes) <= len(start) {
		t.Fatalf("the changes are %d bytes against a rebuild of %d, want them larger", len(changes), len(start))
	}
	provider := &speakingBackend{results: []backendapi.RunResult{
		{SessionID: "old", ResolvedModel: "claude-opus-5", FinalText: "Briefed."},
		{SessionID: "old", ResolvedModel: "claude-opus-5", FinalText: "Nothing to save."},
		{SessionID: "new", ResolvedModel: "claude-opus-5", FinalText: "Reconciled."},
		{SessionID: "new", ResolvedModel: "claude-opus-5", FinalText: "ifd.1 closed."},
	}}
	ground := &fakeGround{}
	options := compactingOptions(t, root, provider, 64<<20)
	options.Ground = ground
	options.Briefing = Briefing{Text: first, GatheredAt: gatheredAt, Commit: "a1a1a1a1a1a1a1a1"}
	session := openTestSession(t, options)
	ctx := context.Background()
	if _, err := session.Send(ctx, "first"); err != nil {
		t.Fatalf("first Send() error = %v", err)
	}

	ground.movement = Movement{Commits: 30}
	ground.briefing = Briefing{Text: second, GatheredAt: fixedClock{}.Now(), Commit: "b2b2b2b2b2b2b2b2"}
	if _, err := session.Send(ctx, "second"); err != nil {
		t.Fatalf("second Send() error = %v", err)
	}
	if len(provider.requests) != 3 {
		t.Fatalf("the provider was asked %d time(s), want the first turn, the save, and the rebuilt turn", len(provider.requests))
	}
	asked := provider.requests[2]
	if asked.SessionID != "" || !strings.HasPrefix(asked.Prompt, rebuiltContextHeader) || !strings.Contains(asked.Prompt, pictureMovedTooFar) {
		t.Fatalf("the typed turn resumed %q, want it served in a fresh session rebuilt because the picture moved", asked.SessionID)
	}
	if !strings.Contains(asked.Prompt, start) || strings.Contains(asked.Prompt, changesLead) {
		t.Fatal("the rebuilt turn does not carry the picture a rebuild starts from, or still carries the changes")
	}
	var compacted struct {
		Reason              string `json:"reason"`
		ChangesBytes        int    `json:"changes_bytes"`
		RebuildPictureBytes int    `json:"rebuild_picture_bytes"`
	}
	if err := json.Unmarshal([]byte(onlyEventPayload(t, root, session, execution.EventSessionCompacted)), &compacted); err != nil {
		t.Fatalf("decode session.compacted: %v", err)
	}
	if compacted.Reason != compactionPictureMoved || compacted.RebuildPictureBytes != len(start) || compacted.ChangesBytes <= compacted.RebuildPictureBytes {
		t.Fatalf("session.compacted = %+v, want the picture-moved reason with both sizes", compacted)
	}
	store := newTestStore(t, root)
	kept, err := store.DeliveredPictureText(productManagerIdentity())
	if err != nil {
		t.Fatalf("DeliveredPictureText() error = %v", err)
	}
	recorded, err := store.Load(productManagerIdentity())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if kept != start || recorded.DeliveredPictureForm != runstate.DeliveredPictureRebuilt || recorded.PendingPicture != nil {
		t.Fatalf("after the rebuilt turn the kept picture is %d bytes in form %q (owed %+v), want the %d bytes the rebuild carried, in the rebuilt form, and nothing owed",
			len(kept), recorded.DeliveredPictureForm, recorded.PendingPicture, len(start))
	}

	// One item moves. The refresh is measured against what the rebuilt session
	// holds, so it names that item and none of the documents it only saw listed.
	ground.movement = Movement{Commits: 30}
	ground.briefing = Briefing{Text: third, GatheredAt: fixedClock{}.Now(), Commit: "c3c3c3c3c3c3c3c3"}
	if _, err := session.Send(ctx, "third"); err != nil {
		t.Fatalf("third Send() error = %v", err)
	}
	asked = provider.requests[3]
	if asked.SessionID != "new" || !strings.Contains(asked.Prompt, changesLead) || !strings.Contains(asked.Prompt, "+- yoyodyne-ifd.1 [closed, p1] One") {
		t.Fatalf("the next typed turn resumed %q, want the new session given the changes", asked.SessionID)
	}
	if strings.Contains(asked.Prompt, "Shipped documentation") || strings.Contains(asked.Prompt, "## New:") || strings.Contains(asked.Prompt, "## Gone:") ||
		len(asked.Prompt) > maxTurnAfterRefreshBytes {
		t.Fatalf("the next typed turn carried %d bytes, want only the one item that moved", len(asked.Prompt))
	}
	kept, err = store.DeliveredPictureText(productManagerIdentity())
	if err != nil {
		t.Fatalf("DeliveredPictureText() error = %v", err)
	}
	if want := contextbundle.RebuildContext(strings.TrimSpace(third), 0).Text; kept != want {
		t.Fatalf("after the resumed turn the kept picture is %d bytes, want the new picture in the rebuilt form, %d", len(kept), len(want))
	}
}

// Decision 3 without a refresh: a turn compacted because its session outgrew
// its budget carried the picture as a rebuild starts from it, so that is kept
// as received, in the rebuilt form, though the turn carried no refresh.
func TestARebuiltTurnWithNoRefreshKeepsThePictureItCarried(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	first := syntheticPicture("Brief.", []string{"yoyodyne-ifd.1 [open, p1] One"})
	provider := &speakingBackend{results: []backendapi.RunResult{
		{SessionID: "old", ResolvedModel: "claude-opus-5", FinalText: "Briefed."},
		{SessionID: "old", ResolvedModel: "claude-opus-5", FinalText: "Nothing to save."},
		{SessionID: "new", ResolvedModel: "claude-opus-5", FinalText: "Carrying on."},
	}}
	options := compactingOptions(t, root, provider, 1)
	options.Briefing = Briefing{Text: first, GatheredAt: gatheredAt, Commit: "a1a1a1a1a1a1a1a1"}
	session := openTestSession(t, options)
	ctx := context.Background()
	for _, message := range []string{"first", "second"} {
		if _, err := session.Send(ctx, message); err != nil {
			t.Fatalf("Send(%q) error = %v", message, err)
		}
	}
	if asked := provider.requests[2]; asked.SessionID != "" || !strings.HasPrefix(asked.Prompt, rebuiltContextHeader) {
		t.Fatalf("the second turn resumed %q, want it compacted", asked.SessionID)
	}
	store := newTestStore(t, root)
	kept, err := store.DeliveredPictureText(productManagerIdentity())
	if err != nil {
		t.Fatalf("DeliveredPictureText() error = %v", err)
	}
	recorded, err := store.Load(productManagerIdentity())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := contextbundle.RebuildContext(strings.TrimSpace(first), 0).Text
	if kept != want || recorded.DeliveredPictureForm != runstate.DeliveredPictureRebuilt {
		t.Fatalf("after the rebuilt turn the kept picture is %d bytes in form %q, want the %d bytes the rebuild carried in the rebuilt form",
			len(kept), recorded.DeliveredPictureForm, len(want))
	}
}

// Decision 2's other side: a picture with nothing for a rebuild to leave out,
// whose raw changes are larger than the whole picture. The refresh sends the
// whole picture rather than the changes, and that is no larger than what a
// rebuild would carry, so the turn resumes its session and is not compacted.
// Comparing the raw changes instead would rebuild this session for nothing.
func TestATurnWhoseWholePictureIsNoLargerThanARebuildResumesAndSendsIt(t *testing.T) {
	t.Parallel()

	itemsPicture := func(status string) string {
		var picture strings.Builder
		picture.WriteString("# Product context\n\nThe sections below are the product as this repository records it today.\n\n## Beads work items\n\n")
		for item := 0; item < 200; item++ {
			fmt.Fprintf(&picture, "- yoyodyne-ifd.%d [%s, p2] Item %d\n", item, status, item)
		}
		return picture.String()
	}
	root := t.TempDir()
	first := itemsPicture("open")
	second := itemsPicture("closed")
	whole := strings.TrimSpace(second)
	if start := contextbundle.RebuildContext(whole, 0).Text; start != whole {
		t.Fatalf("a rebuild leaves %d of the picture's %d bytes, want nothing left out", len(start), len(whole))
	}
	if changes := pictureChanges(first, second); len(changes) <= len(second) {
		t.Fatalf("the changes are %d bytes against a picture of %d, want them larger", len(changes), len(second))
	}
	provider := &speakingBackend{results: []backendapi.RunResult{
		{SessionID: "kept", ResolvedModel: "claude-opus-5", FinalText: "Briefed."},
		{SessionID: "kept", ResolvedModel: "claude-opus-5", FinalText: "Everything closed."},
	}}
	ground := &fakeGround{}
	options := compactingOptions(t, root, provider, 64<<20)
	options.Ground = ground
	options.Briefing = Briefing{Text: first, GatheredAt: gatheredAt, Commit: "a1a1a1a1a1a1a1a1"}
	session := openTestSession(t, options)
	ctx := context.Background()
	if _, err := session.Send(ctx, "first"); err != nil {
		t.Fatalf("first Send() error = %v", err)
	}
	ground.movement = Movement{Commits: 30}
	ground.briefing = Briefing{Text: second, GatheredAt: fixedClock{}.Now(), Commit: "b2b2b2b2b2b2b2b2"}
	if _, err := session.Send(ctx, "second"); err != nil {
		t.Fatalf("second Send() error = %v", err)
	}
	if len(provider.requests) != 2 {
		t.Fatalf("the provider was asked %d time(s), want the two turns and no save before a compaction", len(provider.requests))
	}
	asked := provider.requests[1]
	if asked.SessionID != "kept" || strings.HasPrefix(asked.Prompt, rebuiltContextHeader) {
		t.Fatalf("the typed turn resumed %q, want the existing session resumed rather than rebuilt", asked.SessionID)
	}
	if !strings.Contains(asked.Prompt, whole) || strings.Contains(asked.Prompt, changesLead) {
		t.Fatal("the typed turn does not send the whole picture, or sends the changes")
	}
	if counted := countEvents(t, root, session); counted[execution.EventSessionCompacted] != 0 {
		t.Fatalf("the typed turn recorded %d compaction(s), want none", counted[execution.EventSessionCompacted])
	}
}
