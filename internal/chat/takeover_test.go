package chat

// A new conversation started over one that had not finished everything.

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/tooluse"
)

// resumingPublisher sends documents as sendingPublisher does and counts the
// returned runs of the conversations it is asked about.
type resumingPublisher struct {
	*sendingPublisher
	judged map[string]map[string]int
}

func (p *resumingPublisher) ResumableDocuments(conversationIDs ...string) ([]runstate.DocumentPublication, map[string]int, map[string]string, error) {
	judged := map[string]int{}
	for _, conversation := range conversationIDs {
		for id, returns := range p.judged[conversation] {
			judged[id] += returns
		}
	}
	return nil, judged, map[string]string{}, nil
}

func (p *resumingPublisher) NewerDocumentCopy(context.Context, string, artifact.ConfirmedDocument) (*runstate.DocumentCountRestart, error) {
	return nil, nil
}

// unfinished is an architect's conversation holding one of everything a
// conversation can leave unfinished, saved.
type unfinished struct {
	options   Options
	publisher *resumingPublisher
	provider  *fakeBackend
	tracker   *fakeTracker
	old       runstate.Conversation
}

func (u *unfinished) store() *runstate.ConversationStore {
	return u.options.Store.(*runstate.ConversationStore)
}

func (u *unfinished) saved(t *testing.T) runstate.Conversation {
	t.Helper()
	saved, err := u.store().Load(u.options.identity())
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

// replace starts a new conversation over the recorded one.
func (u *unfinished) replace(t *testing.T) *Session {
	t.Helper()
	fresh := u.options
	fresh.Fresh = true
	return openTestSession(t, fresh)
}

func unfinishedConversation(t *testing.T) *unfinished {
	t.Helper()
	provider := &fakeBackend{}
	options, _ := documentOptions(t, provider)
	options.Role, options.Agent = domain.RoleArchitect, string(domain.RoleArchitect)
	options.DocumentPolicy = artifact.Policy{Designs: domain.ApprovalAutomatic}
	tracker := &fakeTracker{items: map[string]beads.WorkItem{"yoyodyne-fix": {ID: "yoyodyne-fix", Status: "open"}}}
	options.Tracker = tracker
	options.Reports = &fakeReports{}
	options.ToolUse = tooluse.Watch{Reports: &toolUsePile{}, RepositoryID: "yoyodyne", Clock: fixedClock{}, Problem: func(err error) { t.Errorf("tool-use report: %v", err) }}
	publisher := &resumingPublisher{
		sendingPublisher: &sendingPublisher{standingPublisher: &standingPublisher{standings: map[string]runstate.DocumentStanding{}}},
		judged:           map[string]map[string]int{},
	}
	options.DocumentPublisher = publisher
	u := &unfinished{options: options, publisher: publisher, provider: provider, tracker: tracker}

	session := openTestSession(t, options)
	session.state.Turns, session.state.ProviderModel, session.state.ProviderSessionID = 7, "opus", "session-old"
	session.state.PassCarriedForward, session.state.LastRunWorkItemID = "the old account", "yoyodyne-old"
	at := fixedClock{}.Now()
	add := func(id string, write artifact.Write, change func(*PendingWrite)) {
		pending := PendingWrite{ID: id, ConversationID: session.state.ConversationID, Turn: 1, WrittenAt: at, Write: write}
		pending.Write.MadeAt = at
		pending.Write.Answers = []string{"yoyodyne-" + write.ID}
		if change != nil {
			change(&pending)
		}
		session.writes = append(session.writes, &writeRecord{pending: pending})
	}
	add("document-1.1", keptDesign("publishing"), func(p *PendingWrite) {
		candidate, automatic, err := options.Documents.(confirmationPreparer).PrepareConfirmation(domain.RoleArchitect, p.Write, options.DocumentPolicy, "confirmed under policy", at)
		if err != nil || !automatic {
			t.Fatalf("PrepareConfirmation() = %v, %v", automatic, err)
		}
		p.Publication = &runstate.DocumentPublication{Candidate: candidate, WriteID: p.ID, ConversationID: p.ConversationID, Turn: 1,
			Owner: domain.RoleArchitect, AuthorBackend: string(domain.BackendClaudeCode), AuthorModel: "opus"}
	})
	publisher.standings["document-1.1"] = running("run-1")
	question := keptDesign("asked")
	question.Impact = &artifact.Impact{Question: &artifact.ImpactQuestion{Asks: "Which of the two?", Reason: artifact.ImpactGoalsAdmit, Unblocks: "the exporter"}}
	add("document-1.2", question, nil)
	add("document-1.3", keptDesign("waits-for-room"), func(p *PendingWrite) { p.WaitsForRoom = true })
	add("document-1.4", keptDesign("held"), func(p *PendingWrite) {
		p.Write.Hold = &artifact.SendingHold{UntilClosed: "yoyodyne-fix", Reason: "after the fix"}
	})
	runs := []runstate.ReturnedRun{{Run: "run-a", Findings: "no owner", At: at}, {Run: "run-b", Findings: "no limit", At: at}, {Run: "run-c", Findings: "no end", At: at}}
	add("document-1.5", keptDesign("stopped"), func(p *PendingWrite) {
		p.ReturnsHold = &runstate.DocumentReturnsHold{HeldAt: at, Why: "same copy", LastRun: "run-c"}
		p.ReturnedFindings, p.ReturnedRuns = "no end", runs
	})
	session.state.DocumentReturns = map[string]int{"stopped": 3, "twice": 2}
	session.state.DocumentLastReturn = map[string]string{"stopped": "run-c", "twice": "run-b"}
	session.state.DocumentReturnedRuns = map[string][]runstate.ReturnedRun{"stopped": runs, "twice": runs[:2]}
	publisher.judged[session.state.ConversationID] = map[string]int{"stopped": 3, "twice": 2}
	session.state.HandedBack = []runstate.HandedBackDocument{{ID: "document-1.6", Artifact: "back", Turn: 1, RunID: "run-back", Reason: "a check failed", At: at, Body: "# Back"}}
	session.proposals = []*proposalRecord{{pending: PendingProposal{ID: "1.1", ConversationID: session.state.ConversationID, Turn: 1,
		Proposal: Proposal{Title: "Fix the exporter", Description: "d", Rationale: "r", Goal: "g", Kind: domain.WorkItemKindBug}, Asking: "you decide"}}}
	session.concerns = []*concernRecord{{pending: PendingConcern{ID: "c1.1", ConversationID: session.state.ConversationID, Turn: 1,
		Concern: Concern{Kind: ConcernJudgement, Subject: "Retention", Detail: "two readings", Question: "How long are logs kept?"}}}}
	session.state.UnsentBlockCalls = []runstate.UnsentBlockCall{{ID: "unsent-1.1", Tool: "yoyodyne-artifact", Block: "yoyodyne-artifact", Content: "{\"documents\":[]}", Turn: 1, At: at}}
	session.FromPerson("the command line")
	if err := session.recordAhead("When does the exporter ship?"); err != nil {
		t.Fatal(err)
	}
	if err := session.carryResults("The old conversation's untold result.\n"); err != nil {
		t.Fatal(err)
	}
	u.old = u.saved(t)
	return u
}

// asTakenOver is a list as the new record holds it, with what only names where
// each was written taken off, so it can be compared whole with the old one.
func asTakenOver[T any](t *testing.T, from string, list []T, origin func(*T) *string) []T {
	t.Helper()
	list = slices.Clone(list)
	for i := range list {
		if named := origin(&list[i]); *named != from {
			t.Errorf("%+v names %q, want the conversation it was written in, %s", list[i], *named, from)
		} else {
			*named = ""
		}
	}
	return list
}

func checkTakenOver(t *testing.T, old, now runstate.Conversation) {
	t.Helper()
	for what, pair := range map[string][2]any{
		"documents":     {old.PendingWrites, asTakenOver(t, old.ConversationID, now.PendingWrites, func(w *runstate.PendingWrite) *string { return &w.WrittenIn })},
		"handed back":   {old.HandedBack, asTakenOver(t, old.ConversationID, now.HandedBack, func(w *runstate.HandedBackDocument) *string { return &w.WrittenIn })},
		"proposals":     {old.PendingProposals, asTakenOver(t, old.ConversationID, now.PendingProposals, func(w *runstate.PendingProposal) *string { return &w.WrittenIn })},
		"questions":     {old.PendingConcerns, asTakenOver(t, old.ConversationID, now.PendingConcerns, func(w *runstate.PendingConcern) *string { return &w.WrittenIn })},
		"messages":      {old.UnansweredMessages, asTakenOver(t, old.ConversationID, now.UnansweredMessages, func(w *runstate.UnansweredMessage) *string { return &w.WrittenIn })},
		"blocks":        {old.UnsentBlockCalls, now.UnsentBlockCalls},
		"returns":       {old.DocumentReturns, now.DocumentReturns},
		"last returns":  {old.DocumentLastReturn, now.DocumentLastReturn},
		"returned runs": {old.DocumentReturnedRuns, now.DocumentReturnedRuns},
		"results":       {old.PendingTrackerResults, now.PendingTrackerResults},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("%s = %+v, want them as they were: %+v", what, pair[1], pair[0])
		}
	}
}

// Everything unfinished is on the new record with every field it had, and the
// discussion, the provider session and the picture are not. A second
// replacement straight after loses nothing either.
func TestANewConversationTakesOverEverythingUnfinishedAndNothingElse(t *testing.T) {
	t.Parallel()

	u := unfinishedConversation(t)
	if len(u.old.PendingWrites) != 5 || len(u.old.UnansweredMessages) != 1 {
		t.Fatalf("the old record is not the one these tests need: %+v", u.old)
	}
	for _, clear := range []func(runstate.ConversationIdentity, string) error{u.store().SavePendingPictureText, u.store().SaveDeliveredPictureText} {
		if err := clear(u.options.identity(), "the old picture"); err != nil {
			t.Fatal(err)
		}
	}
	first := u.replace(t)
	now := u.saved(t)
	if now.ConversationID == u.old.ConversationID || first.Resumed() {
		t.Fatal("no new conversation was started")
	}
	checkTakenOver(t, u.old, now)
	if now.Turns != 0 || now.ProviderSessionID != "" || now.ProviderModel != "" || now.LastRunWorkItemID != "" || now.PendingPicture != nil || !now.ContextGatheredAt.IsZero() {
		t.Errorf("the new record carries the old discussion, session or picture: %+v", now)
	}
	// The one reply that goes on is the last recurring turn's, which opens the next
	// one's message.
	if now.PassCarriedForward != u.old.PassCarriedForward {
		t.Errorf("the last recurring turn's reply = %q, want %q", now.PassCarriedForward, u.old.PassCarriedForward)
	}
	for _, left := range []string{".picture", ".delivered"} {
		if _, err := os.Stat(filepath.Join(u.store().Root(), "architect"+left)); !os.IsNotExist(err) {
			t.Errorf("the old picture's %s text is still there: %v", left, err)
		}
	}

	second := u.replace(t)
	again := u.saved(t)
	checkTakenOver(t, u.old, again)
	if want := []string{u.old.ConversationID, now.ConversationID}; !slices.Equal(again.Replaced, want) {
		t.Errorf("the second replacement names %v, want %v", again.Replaced, want)
	}
	if told := second.renderTakeover(); !strings.Contains(told, "When does the exporter ship?") || !strings.Contains(told, "Design held") {
		t.Errorf("after two replacements the role is told:\n%s", told)
	}
}

// Each document is still sent, decided or settled as it would have been, under
// the conversation and name it was written with, and nobody writes it again.
func TestDocumentsTakenOverAreSentDecidedAndSettledAsTheyWouldHaveBeen(t *testing.T) {
	t.Parallel()

	u := unfinishedConversation(t)
	u.replace(t)
	old := u.old.ConversationID

	// The development manager releases the stopped one under its old name.
	release := runstate.DocumentReturnsDecision{Decision: runstate.DocumentReturnsRelease, Reason: "the findings are answered", DecidedBy: "the development manager", DecidedAt: fixedClock{}.Now()}
	if _, err := u.store().DecideReturnedDocument(context.Background(), old, "document-1.5", release); err != nil {
		t.Fatalf("a decision under the old conversation was refused: %v", err)
	}
	// The item the held one waits for closes, and the running one lands.
	u.tracker.items["yoyodyne-fix"] = beads.WorkItem{ID: "yoyodyne-fix", Status: "closed"}
	u.publisher.standings["document-1.1"] = landed("run-1")

	session := openTestSession(t, u.options)
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	sent := sentWrites(u.publisher.sendingPublisher)
	for _, id := range []string{"document-1.1", "document-1.3", "document-1.4", "document-1.5"} {
		if !slices.Contains(sent, id) {
			t.Errorf("%s was not sent; sent = %v", id, sent)
		}
	}
	for _, publication := range u.publisher.sent {
		if publication.ConversationID != old || publication.WriteID == "document-1.2" {
			t.Errorf("sent %s of %s, want each under the conversation that wrote it, %s, and the undecided one not at all", publication.WriteID, publication.ConversationID, old)
		}
		if !slices.Contains(publication.Answers, "yoyodyne-"+publication.Candidate.Artifact.ID) && publication.WriteID != "document-1.1" {
			t.Errorf("%s was sent answering %v, want the item it was written for", publication.WriteID, publication.Answers)
		}
	}
	if !session.writes[0].decided {
		t.Error("the landed document still waits")
	}

	// The operator decides the one put to them as their page showed it.
	shown := ShownWrite{ConversationID: old, WriteID: "document-1.2", Digest: u.old.PendingWrites[1].ShownDigest()}
	if _, decided, err := session.DecideShownWrite(shown, false, "not yet"); err != nil || !decided {
		t.Fatalf("deciding the document shown = %v, %v", decided, err)
	}
	if held := session.holdsDocument("asked"); held {
		t.Error("the declined document still waits")
	}
}

// The count of returned runs goes on where it was, so a document stopped after
// three stays stopped and one with two stops at its next.
func TestReturnedRunsStillCountAfterAConversationIsReplaced(t *testing.T) {
	t.Parallel()

	u := unfinishedConversation(t)
	session := u.replace(t)
	session.state.Turns, session.state.ProviderModel = 1, "opus"
	writeAgain(t, session, keptDesign("stopped"))
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if count := session.state.DocumentReturns; count["stopped"] != 3 || count["twice"] != 2 {
		t.Fatalf("returns = %v after looking at the run store, want 3 and 2", count)
	}
	revised := writeByArtifact(t, session, "stopped")
	if revised.pending.ReturnsHold == nil || revised.pending.Publication != nil || len(revised.pending.ReturnedRuns) != 3 || revised.pending.ReturnedRuns[2].Findings != "no end" {
		t.Fatalf("a new revision of the stopped document = %+v, want it held with what the three runs said", revised.pending)
	}
}

// Proposals, questions, messages and blocks are each still answerable.
func TestWhatAnotherConversationAskedCanStillBeAnswered(t *testing.T) {
	t.Parallel()

	u := unfinishedConversation(t)
	session := u.replace(t)
	if err := session.Reject("1.1", "not now"); err != nil {
		t.Errorf("the proposal could not be decided: %v", err)
	}
	if err := session.Answer("c1.1", "ninety days"); err != nil {
		t.Errorf("the question could not be answered: %v", err)
	}
	u.provider.results = []backendapi.RunResult{{SessionID: "session-new", FinalText: "It ships on Friday.\n\n```yoyodyne-tracker\n" + `{"actions":[{"action":"drop-unsent","unsent":"unsent-1.1","reason":"sent since"}]}` + "\n```"}, {SessionID: "session-new", FinalText: "Dropped."}}
	session.FromPerson("the command line")
	if _, err := session.Send(context.Background(), "When does the exporter ship?"); err != nil {
		t.Fatal(err)
	}
	prompt := u.provider.requests[0].Prompt
	if !strings.Contains(prompt, "ninety days") || strings.Count(prompt, "When does the exporter ship?") != 1 {
		t.Errorf("the first turn does not carry the answer, or gives the message sent again twice:\n%s", prompt)
	}
	if now := u.saved(t); len(now.UnansweredMessages)+len(now.PendingProposals)+len(now.PendingConcerns)+len(now.UnsentBlockCalls) != 0 {
		t.Errorf("still waiting: %+v, %+v, %+v, %+v", now.UnansweredMessages, now.PendingProposals, now.PendingConcerns, now.UnsentBlockCalls)
	}
}

// Turns count from the start again in a new conversation, so what it writes on
// its first turn would take the names of what it took over. They are kept
// apart, and a decision or a run's result reaches the one it was made about.
func TestATakenOverDocumentIsNeverTakenForANewOneOfItsName(t *testing.T) {
	t.Parallel()

	u := unfinishedConversation(t)
	session := u.replace(t)
	session.state.Turns, session.state.ProviderModel = 1, "opus"
	writeAgain(t, session, keptDesign("brand-new"))
	fresh := writeByArtifact(t, session, "brand-new")
	if fresh.pending.ID == "" || fresh.pending.ConversationID != session.state.ConversationID {
		t.Fatalf("the new document is %+v", fresh.pending)
	}
	seen := map[string]string{}
	for _, record := range session.writes {
		if other, taken := seen[record.pending.ID]; taken {
			t.Errorf("%s names both %s and %s", record.pending.ID, other, record.pending.Write.ID)
		}
		seen[record.pending.ID] = record.pending.Write.ID
	}
	raised, err := session.recordConcernsWithoutToolAudit([]Concern{{Kind: ConcernJudgement, Subject: "s", Detail: "d", Question: "q?"}})
	if err != nil || raised[0].ID == "c1.1" {
		t.Errorf("a new question took a taken-over one's name: %+v, %v", raised, err)
	}
	proposed, err := session.recordProposalsWithoutToolAudit([]Proposal{{Title: "t"}}, nil)
	if err != nil || proposed[0].ID == "1.1" || session.nextProposalID() == proposed[0].ID {
		t.Errorf("a new proposal took a taken-over one's name: %+v, %v", proposed, err)
	}
	if written := session.WrittenAfter(0); len(written) != 1 || written[0].Write.ID != "brand-new" {
		t.Errorf("WrittenAfter() = %+v, want this conversation's own document alone", written)
	}

	// The same name in the new conversation is another document, held too: the
	// record of a conversation where both are held for the development manager.
	record := u.saved(t)
	both := *record.PendingWrites[4].ReturnsHold
	for i := range record.PendingWrites {
		if record.PendingWrites[i].Artifact == "brand-new" {
			record.PendingWrites[i].ID, record.PendingWrites[i].ReturnsHold = "document-1.5", &both
		}
	}
	if err := u.store().Save(record); err != nil {
		t.Fatal(err)
	}
	decline := runstate.DocumentReturnsDecision{Decision: runstate.DocumentReturnsDecline, Reason: "split it", DecidedBy: "the development manager", DecidedAt: fixedClock{}.Now()}
	for conversation, want := range map[string]string{u.old.ConversationID: "stopped", record.ConversationID: "brand-new"} {
		decided, err := u.store().DecideReturnedDocument(context.Background(), conversation, "document-1.5", decline)
		if err != nil || decided.Artifact != want {
			t.Errorf("the decision on document-1.5 of %s reached %q, %v; want %s", conversation, decided.Artifact, err, want)
		}
	}
	// And a result addressed to the old conversation is told to the new one.
	if err := u.store().TellDocumentAuthor(u.old.ConversationID, "run-1 was handed back"); err != nil {
		t.Fatal(err)
	}
	if told := u.saved(t).PendingTrackerResults; !strings.Contains(told, "run-1 was handed back") {
		t.Errorf("the result did not reach the conversation that took the document over: %q", told)
	}
}

// The role is told on the first turn and only then, by title; whoever started
// the conversation is told in two lines.
func TestTheRoleAndWhoeverStartedTheConversationAreToldWhatItTookOver(t *testing.T) {
	t.Parallel()

	u := unfinishedConversation(t)
	session := u.replace(t)
	want := "Took over from conversation " + u.old.ConversationID + ", which it replaces: 5 documents not landed yet (Design publishing; Design asked; Design waits-for-room; and 2 more), 1 document handed back (back), 2 documents' counts of returned runs, 1 proposal waiting for a decision (Fix the exporter), 1 question waiting for an answer (Retention), 1 message never answered, 1 block sent as a tool call and not settled, results the role had not been told.\nEach goes on as it stood; the role is told of them on the first turn."
	if told := session.TookOver(); told != want {
		t.Errorf("TookOver() = %q, want %q", told, want)
	}
	// A later process takes the first turn, after one that failed.
	u.provider.errs = []error{context.DeadlineExceeded}
	u.provider.results = []backendapi.RunResult{{}, {SessionID: "session-new", FinalText: "Understood."}, {SessionID: "session-new", FinalText: "Yes."}}
	later := openTestSession(t, u.options)
	if later.TookOver() != "" {
		t.Error("a process that only resumed the conversation says it started it")
	}
	if _, err := later.Send(context.Background(), "carry on"); err == nil {
		t.Fatal("the first turn did not fail")
	}
	for _, message := range []string{"carry on", "and now?"} {
		if _, err := later.Send(context.Background(), message); err != nil {
			t.Fatal(err)
		}
	}
	first, next := u.provider.requests[1].Prompt, u.provider.requests[2].Prompt
	for _, said := range []string{"# What this conversation took over", "Design publishing (publishing, document-1.1)", "Design asked (asked, document-1.2)", "Design waits-for-room", "Design held", "Design stopped",
		"back (document-1.6), handed back", "stopped: 3 returned runs", "twice: 2 returned runs", "run-b: no limit", "Fix the exporter (proposal 1.1)", "Retention (question c1.1): How long are logs kept?",
		"When does the exporter ship?", "unsent-1.1", "The old conversation's untold result."} {
		if !strings.Contains(first, said) {
			t.Errorf("the first turn does not say %q", said)
		}
	}
	if strings.Contains(next, "# What this conversation took over") || strings.Contains(next, "When does the exporter ship?") {
		t.Error("the second turn is told again")
	}
}

// A conversation started over one with nothing unfinished, or over none, says
// nothing to anybody.
func TestNothingIsSaidWhereNothingWasTakenOver(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "Hello."}}}
	options := testOptions(t, provider)
	options.Fresh = true
	for range 2 {
		session := openTestSession(t, options)
		if told := session.TookOver(); told != "" || session.renderTakeover() != "" || session.state.TakeoverUntold {
			t.Fatalf("told %q of nothing", told)
		}
	}
	session := openTestSession(t, options)
	if _, err := session.Send(context.Background(), "hello"); err != nil || strings.Contains(provider.requests[0].Prompt, "took over") {
		t.Fatalf("the first turn says something was taken over (%v):\n%s", err, provider.requests[0].Prompt)
	}
}

// Where the old record cannot be read, no conversation is started and the
// record is left byte for byte as it was, with why.
func TestNoConversationIsStartedOverARecordThatCannotBeRead(t *testing.T) {
	t.Parallel()

	u := unfinishedConversation(t)
	path := filepath.Join(u.store().Root(), "architect.json")
	broken := []byte(`{"schema_version": 1, "conversation_id": "chat-`)
	if err := os.WriteFile(path, broken, 0o600); err != nil {
		t.Fatal(err)
	}
	fresh := u.options
	fresh.Fresh = true
	_, err := Open(fresh)
	if err == nil || !strings.Contains(err.Error(), "no new conversation was started") || !strings.Contains(err.Error(), "left as it is") || !strings.Contains(err.Error(), "decode conversation state") {
		t.Fatalf("Open() error = %v, want it to say nothing was started, that the record stands, and why", err)
	}
	if after, err := os.ReadFile(path); err != nil || !slices.Equal(after, broken) {
		t.Fatalf("the unreadable record is now %q, %v", after, err)
	}
}

// A message taken over is held past the day after which a message is no longer
// taken as tried again, until the role has been given it.
func TestAnOldUnansweredMessageTakenOverIsStillPutToTheRole(t *testing.T) {
	t.Parallel()

	u := unfinishedConversation(t)
	u.options.Clock = laterClock{}
	session := u.replace(t)
	u.provider.results = []backendapi.RunResult{{SessionID: "session-new", FinalText: "On Friday."}}
	session.FromPerson("the command line")
	if _, err := session.Send(context.Background(), "something else"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(u.provider.requests[0].Prompt, "When does the exporter ship?") {
		t.Error("the message was dropped before the role was given it")
	}
}

type laterClock struct{}

func (laterClock) Now() time.Time { return fixedClock{}.Now().Add(48 * time.Hour) }
