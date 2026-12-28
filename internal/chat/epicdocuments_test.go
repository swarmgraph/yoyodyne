package chat

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
)

// fixedScope answers the same open epics whatever it is asked.
type fixedScope struct{ scope maystart.Scope }

func (f fixedScope) DocumentScope(context.Context, domain.AgentRole, bool) (maystart.Scope, error) {
	return f.scope, nil
}

func openEpicScope() maystart.Scope {
	return maystart.Scope{On: true, Epics: []maystart.ScopeEpic{{ID: "yoyodyne-epic", Title: "Upkeep", Members: []maystart.ScopeMember{
		{ID: "yoyodyne-m1", Title: "Refuse writes", Touches: []string{"internal/chat/document.go"}},
		{ID: "yoyodyne-m2", Title: "Rules waiting on you", ForWriter: true, Touches: []string{"internal/maystart"}},
	}}}}
}

func epicTracker() *fakeTracker {
	return &fakeTracker{items: map[string]beads.WorkItem{
		"yoyodyne-epic": {ID: "yoyodyne-epic", Title: "Upkeep"},
		"yoyodyne-m1":   {ID: "yoyodyne-m1", Title: "Refuse writes"},
		"yoyodyne-m2":   {ID: "yoyodyne-m2", Title: "Rules waiting on you"},
		"yoyodyne-out":  {ID: "yoyodyne-out", Title: "Outside every epic"},
	}}
}

// outsideWrite is a document that answers nothing in the open epics: its
// reason names no item by its first word, and it covers no code.
func outsideWrite() artifact.Write {
	write := landedWrite("rules", "# Rules")
	write.Reason = "rules already given"
	// Marked consistent, a reason naming no item would be handed back for that
	// before the epics are asked (refuseUnnamedMarks), so it is left unmarked.
	write.Intent = ""
	return write
}

func TestAWriteOutsideTheOpenEpicsIsRefusedInTheSameMessageWithTheMembers(t *testing.T) {
	t.Parallel()
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing.")},
		{SessionID: "session-1", FinalText: "Understood."},
	}}
	options, _ := documentOptions(t, provider)
	options.EpicDocuments = fixedScope{openEpicScope()}
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "Write the goals up.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(session.writes) != 0 || len(reply.Writes) != 0 || len(landedEvents(t, session, execution.EventDocumentDrafted)) != 0 {
		t.Fatalf("a refused write was recorded: writes %d, drafted events %d", len(session.writes), len(landedEvents(t, session, execution.EventDocumentDrafted)))
	}
	if len(provider.requests) != 2 {
		t.Fatalf("the refusal was not handed back in the same message: %d provider turns", len(provider.requests))
	}
	told := provider.requests[1].Prompt
	for _, want := range []string{"Document submission refused", "v2-goals names no open epic", "Upkeep (yoyodyne-epic)", "Rules waiting on you (yoyodyne-m2)", "Refuse writes (yoyodyne-m1)", "may also name an open epic itself"} {
		if !strings.Contains(told, want) {
			t.Fatalf("the refusal does not say %q:\n%s", want, told)
		}
	}
	// The reply says which refusal epic mode made, so the scheduled document
	// pass can tell it from a refusal of the document's words.
	if len(reply.EpicRefusals) != 1 || len(reply.DocumentRefusals) != 1 || !strings.HasPrefix(reply.EpicRefusals[0], "Epic mode is on, and v2-goals names no open epic") {
		t.Fatalf("the reply's epic refusals are %q; want the one refusal epic mode made", reply.EpicRefusals)
	}
	if strings.Index(told, "yoyodyne-m2") > strings.Index(told, "(yoyodyne-m1)") {
		t.Fatalf("the member waiting on the writer is not listed first:\n%s", told)
	}
	if !strings.Contains(provider.requests[0].Prompt, "Epic mode is on. The open epics are Upkeep (yoyodyne-epic, 2 open members)") {
		t.Fatalf("the turn did not open with the open epics:\n%s", provider.requests[0].Prompt)
	}
}

func TestAWriteNamingAMemberOrTheEpicIsRecorded(t *testing.T) {
	t.Parallel()
	for _, named := range []string{"yoyodyne-m1", "yoyodyne-epic"} {
		session, _ := heldSession(t, nil)
		session.options.EpicDocuments = fixedScope{openEpicScope()}
		session.options.Tracker = epicTracker()
		write := outsideWrite()
		write.Answers = []string{named}
		told := writeAgain(t, session, write)
		if pending := latestRecord(session).pending; len(pending.Covering) != 0 || !strings.Contains(told, "is recorded") {
			t.Fatalf("naming %s: covering %v, told %q", named, pending.Covering, told)
		}
	}
}

func TestAWriteCoveringAMembersCodeIsRecordedNamingThatMember(t *testing.T) {
	t.Parallel()
	session, _ := heldSession(t, nil)
	session.state.Role = domain.RoleArchitect
	session.options.EpicDocuments = fixedScope{openEpicScope()}
	covers := []string{"internal/chat"}
	write := artifact.Write{Action: artifact.WriteCreate, ID: "chat-design", Kind: artifact.KindDesign, Title: "The chat", Directory: "docs/designs", Body: "# The chat", Reason: "says what the chat is", Covers: &covers}
	told := writeAgain(t, session, write)

	pending := latestRecord(session).pending
	if !slices.Equal(pending.Covering, []string{"yoyodyne-m1"}) {
		t.Fatalf("covering = %v, want the member whose code it covers", pending.Covering)
	}
	if !strings.Contains(told, "the code it covers is code yoyodyne-m1 changes") {
		t.Fatalf("the role was not told which member its covered code matched: %q", told)
	}
	if recorded := pending.recorded(); !slices.Equal(restoredWrite("c", recorded).Covering, []string{"yoyodyne-m1"}) {
		t.Fatalf("the member is not kept on the conversation's record: %v", recorded.Covering)
	}
}

// A revision that leaves "covers" out is judged by the covers the document's
// header keeps: inside where those reach a member's code, with that member
// recorded on it, and refused where they reach no member's code.
func TestARevisionWithoutCoversIsJudgedByTheCoversTheDocumentKeeps(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		kept   string
		inside bool
	}{{"internal/chat", true}, {"internal/lease", false}} {
		session, _ := heldSession(t, nil)
		session.state.Role = domain.RoleArchitect
		session.options.EpicDocuments = fixedScope{openEpicScope()}
		store := session.options.Documents.(artifact.Store)
		if _, err := store.Create(domain.RoleArchitect, artifact.Draft{ID: "chat-design", Kind: artifact.KindDesign, Title: "The chat", Covers: []string{test.kept}, Directory: "docs/designs", Body: "# The chat\n\nOne.\n", Reason: "owner decision"}, fixedClock{}.Now()); err != nil {
			t.Fatal(err)
		}
		revision := artifact.Write{Action: artifact.WriteRevise, ID: "chat-design", Body: "# The chat\n\nTwo.\n", Reason: "say what it does now"}

		err := session.refuseWrites(context.Background(), []artifact.Write{revision})
		var outside *OutsideEpicsError
		if !test.inside {
			if !errors.As(err, &outside) || !slices.Equal(outside.Documents, []string{"chat-design"}) {
				t.Fatalf("keeping %s: refuseWrites() = %v, want the revision refused as outside the epics", test.kept, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("keeping %s: the revision was refused: %v", test.kept, err)
		}
		if !slices.Equal(session.epicCovering["chat-design"], []string{"yoyodyne-m1"}) {
			t.Fatalf("keeping %s: covering = %v, want the member whose code the kept covers reach", test.kept, session.epicCovering)
		}
	}
}

// The document a person's own command asked the pass to revise, as `yoyo
// document update` does, is not refused while epic mode is on, though it is
// inside none of the open epics, and its handoff carries the mark so its run
// is not held for them. The same write from a role, a write of any other
// document in that pass, and the same write once the pass has ended are still
// refused exactly as before.
func TestTheDocumentAPersonsCommandAskedForIsNotRefusedForTheEpics(t *testing.T) {
	t.Parallel()
	refusedAsOutside := func(err error, document string) bool {
		var outside *OutsideEpicsError
		return errors.As(err, &outside) && slices.Equal(outside.Documents, []string{document})
	}

	role, _ := heldSession(t, nil)
	role.options.EpicDocuments = fixedScope{openEpicScope()}
	if err := role.refuseWrites(context.Background(), []artifact.Write{outsideWrite()}); !refusedAsOutside(err, "rules") {
		t.Fatalf("a role's write of the document outside the epics = %v, want it refused", err)
	}

	person, _ := heldSession(t, nil)
	person.options.EpicDocuments = fixedScope{openEpicScope()}
	person.ForPass("document upkeep on rules")
	person.ForPersonsCommand("rules")
	writeAgain(t, person, outsideWrite())
	record := latestRecord(person)
	if !record.pending.ForPerson || len(record.pending.Covering) != 0 {
		t.Fatalf("the person's write was recorded as %+v, want it marked as theirs", record.pending)
	}
	if recorded := record.pending.recorded(); !recorded.ForPerson || !restoredWrite("c", recorded).ForPerson {
		t.Fatal("the mark is not kept on the conversation's record")
	}
	if publication := person.publicationFor(record, artifact.ConfirmedDocument{}); !publication.ForPerson {
		t.Fatal("the handoff of the person's write does not carry the mark")
	}

	other := outsideWrite()
	other.ID = "other-rules"
	if err := person.refuseWrites(context.Background(), []artifact.Write{other}); !refusedAsOutside(err, "other-rules") {
		t.Fatalf("another document written in the person's pass = %v, want it refused", err)
	}
	if err := person.EndPass(); err != nil {
		t.Fatal(err)
	}
	if err := person.refuseWrites(context.Background(), []artifact.Write{outsideWrite()}); !refusedAsOutside(err, "rules") {
		t.Fatalf("the document written after the person's pass ended = %v, want it refused", err)
	}
}

func TestAWriteIsNotRefusedWhileEpicModeIsOff(t *testing.T) {
	t.Parallel()
	session, _ := heldSession(t, nil)
	session.options.EpicDocuments = fixedScope{maystart.Scope{}}
	if err := session.refuseWrites(context.Background(), []artifact.Write{outsideWrite()}); err != nil {
		t.Fatalf("refused with epic mode off: %v", err)
	}
}

func TestTyingAKeptDocumentToAMemberStartsItsRunAsConfirmed(t *testing.T) {
	t.Parallel()
	kept := confirmedRecord(t, "rules", "document-1.1", "# Rules", "")
	kept.pending.Write.Reason = "rules already given"
	session, publisher := standingSession(t, nil, kept)
	session.options.EpicDocuments = fixedScope{openEpicScope()}
	tracker := epicTracker()
	session.options.Tracker = tracker
	candidate := kept.pending.Publication.Candidate

	answer, err := session.answerDocumentRequests(context.Background(), parsedReply{Tie: []artifact.Tie{{Write: "document-1.1", Answers: []string{"yoyodyne-m1"}, Reason: "it is the rule the member needs"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(answer, "document-1.1: tied to yoyodyne-m1") {
		t.Fatalf("the role was told %q", answer)
	}
	if !slices.Equal(kept.pending.Publication.Answers, []string{"yoyodyne-m1"}) || !slices.Equal(kept.pending.Write.Answers, []string{"yoyodyne-m1"}) {
		t.Fatalf("answers = %v / %v, want the member added", kept.pending.Publication.Answers, kept.pending.Write.Answers)
	}
	if kept.pending.Publication.Candidate.Content != candidate.Content || len(session.writes) != 1 || kept.decided {
		t.Fatal("tying it made a new revision or changed what was confirmed")
	}
	if !slices.Contains(publisher.offered, "document-1.1") {
		t.Fatalf("its publishing run was not started: offered %v", publisher.offered)
	}
	if len(tracker.updates) != 1 || tracker.updates[0].id != "yoyodyne-m1" || !strings.Contains(tracker.updates[0].change.AppendNotes, "Design or ruling for this item written as rules") {
		t.Fatalf("the member's notes were not given the document: %+v", tracker.updates)
	}
	if events := landedEvents(t, session, execution.EventDocumentTied); len(events) != 1 {
		t.Fatalf("tied events = %d, want 1", len(events))
	}
}

func TestATieNamingAnItemOutsideTheEpicsIsRefusedWhole(t *testing.T) {
	t.Parallel()
	kept := confirmedRecord(t, "rules", "document-1.1", "# Rules", "")
	kept.pending.Write.Reason = "rules already given"
	session, publisher := standingSession(t, nil, kept)
	session.options.EpicDocuments = fixedScope{openEpicScope()}
	tracker := epicTracker()
	session.options.Tracker = tracker

	answer, err := session.answerDocumentRequests(context.Background(), parsedReply{Tie: []artifact.Tie{{Write: "document-1.1", Answers: []string{"yoyodyne-m1", "yoyodyne-out"}, Reason: "r"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(answer, "refused, and nothing in it was carried out. yoyodyne-out is not an open epic") {
		t.Fatalf("the role was told %q", answer)
	}
	if len(kept.pending.Publication.Answers) != 0 || len(tracker.updates) != 0 || len(publisher.offered) != 0 {
		t.Fatalf("a refused tie changed something: answers %v, notes %d, offered %v", kept.pending.Publication.Answers, len(tracker.updates), publisher.offered)
	}
}

func TestOnlyADocumentKeptWaitingForTheEpicsIsTied(t *testing.T) {
	t.Parallel()
	inside := confirmedRecord(t, "rules", "document-1.1", "# Rules", "")
	inside.pending.Publication.Answers = []string{"yoyodyne-m2"}
	unconfirmed := &writeRecord{pending: PendingWrite{ID: "document-2.1", Turn: 2, Write: outsideWrite()}}
	session, _ := standingSession(t, nil, inside, unconfirmed)
	session.options.EpicDocuments = fixedScope{openEpicScope()}
	session.options.Tracker = epicTracker()

	answer, err := session.answerDocumentRequests(context.Background(), parsedReply{Tie: []artifact.Tie{
		{Write: "document-1.1", Answers: []string{"yoyodyne-m1"}, Reason: "r"},
		{Write: "document-2.1", Answers: []string{"yoyodyne-m1"}, Reason: "r"},
		{Write: "document-9.9", Answers: []string{"yoyodyne-m1"}, Reason: "r"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"document-1.1: refused. It is already inside", "document-2.1: refused. It is not confirmed yet", "document-9.9: refused. No document of yours"} {
		if !strings.Contains(answer, want) {
			t.Fatalf("the role was not told %q: %q", want, answer)
		}
	}
}

func TestATieBlockIsDecodedAndAnIncompleteOneRefused(t *testing.T) {
	t.Parallel()
	block, err := artifact.DecodeDocumentBlock(`{"tie":[{"write":"document-12.1","answers":["yoyodyne-m1"],"reason":"why"}]}`)
	if err != nil || len(block.Tie) != 1 || block.Empty() {
		t.Fatalf("DecodeDocumentBlock() = %+v, %v", block, err)
	}
	_, err = artifact.DecodeDocumentBlock(`{"tie":[{"write":"","answers":[],"reason":""}]}`)
	for _, want := range []string{"write is required", "answers is required", "reason is required"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("an incomplete tie was not refused for %q: %v", want, err)
		}
	}
	var outside *OutsideEpicsError
	session, _ := heldSession(t, nil)
	session.options.EpicDocuments = fixedScope{openEpicScope()}
	if err := session.refuseWrites(context.Background(), []artifact.Write{outsideWrite()}); !errors.As(err, &outside) {
		t.Fatalf("refuseWrites() = %v, want the epics' refusal", err)
	}
}
