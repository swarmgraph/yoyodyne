package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs/crossing"
)

// stoppedDocument is a conversation whose document stopped after three returned
// runs and whose next revision is held. Each message opens the conversation
// afresh, as a later process does.
type stoppedDocument struct {
	store    *runstate.ConversationStore
	provider *orchestratortest.Backend
	runs     *runstate.Store
	// quiet makes the architect's next replies carry no document.
	quiet bool
	send  func()
}

func stopDocument(t *testing.T) *stoppedDocument {
	t.Helper()
	stopped := returningDocument(t)
	for i := 0; i <= runstate.MaxDocumentReturns; i++ {
		stopped.send()
	}
	stopped.quiet = true
	stopped.send()
	return stopped
}

// returningDocument is a conversation whose every revision of one document is
// returned by its review, each review saying something of its own, before any
// message is sent.
func returningDocument(t *testing.T) *stoppedDocument {
	t.Helper()
	_, provider, pipeline, runs, _ := contestedFixture(t)
	stopped := &stoppedDocument{provider: provider, runs: runs}
	var reviewed atomic.Int64
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role == domain.RoleArchitect {
			if stopped.quiet {
				return backend.RunResult{SessionID: "author", FinalText: "Read."}, nil
			}
			turn := len(provider.RequestsForRole(domain.RoleArchitect))
			return backend.RunResult{SessionID: "author", FinalText: fmt.Sprintf("Revised.\n%s\n{\"documents\":[{\"action\":\"revise\",\"id\":%q,\"body\":\"# Revision %d\",\"reason\":\"revised by the architect\"}]}\n```", artifact.WriteFence, contestedDesign, turn)}, nil
		}
		// Each review says something of its own, so the list can be checked for
		// every returned run's findings and not only the last one's.
		reviews := reviewed.Add(1)
		return backend.RunResult{SessionID: "independent", FinalText: fmt.Sprintf(`{"decision":"repair","summary":"revise the document","findings":[{"severity":"blocker","message":"state the missing decision (review %d)"}]}`, reviews)}, nil
	}
	options, store := publicationConversation(t, pipeline, provider)
	stopped.store = store
	stopped.send = func() {
		t.Helper()
		session, err := chat.Open(options)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := session.Send(context.Background(), "Revise it."); err != nil {
			t.Fatal(err)
		}
		if len(session.Writes()) != 0 {
			t.Fatalf("a held document was put to the operator: %+v", session.Writes())
		}
	}
	return stopped
}

func (s *stoppedDocument) runCount(t *testing.T) int { return len(documentRuns(t, s.runs)) }

// held is the one revision on the development manager's list.
func (s *stoppedDocument) held(t *testing.T) readmodel.DocumentReturnsWait {
	t.Helper()
	recorded, err := s.store.Recorded()
	if err != nil {
		t.Fatal(err)
	}
	held := readmodel.HeldDocuments(recorded, nil)
	if len(held) != 1 {
		t.Fatalf("held = %+v, want one document; record %+v", held, conversationRecord(t, s.store).PendingWrites)
	}
	return held[0]
}

func (s *stoppedDocument) decide(t *testing.T, decision, reason string) {
	t.Helper()
	conversation, write, _ := strings.Cut(s.held(t).Reference, "/")
	if _, err := s.store.DecideReturnedDocument(context.Background(), conversation, write, returnsDecision(decision, reason)); err != nil {
		t.Fatal(err)
	}
}

func returnsDecision(decision, reason string) runstate.DocumentReturnsDecision {
	return runstate.DocumentReturnsDecision{Decision: decision, Reason: reason, DecidedBy: "the development manager in conversation chat-dm at turn 4", DecidedAt: time.Now().UTC()}
}

// The revision written after three returned runs is held, and listed for the
// development manager with the document, its writer, why it is held, what each
// returned run found, and its text. It starts no run however many messages pass.
func TestARevisionAfterThreeReturnedRunsIsHeldForTheDevelopmentManager(t *testing.T) {
	t.Parallel()

	stopped := stopDocument(t)
	stopped.send()
	if got := stopped.runCount(t); got != runstate.MaxDocumentReturns {
		t.Fatalf("runs = %d, want the held revision to start none", got)
	}
	held := stopped.held(t)
	rendered := readmodel.RenderHeldDocuments([]readmodel.DocumentReturnsWait{held})
	for _, want := range []string{contestedDesign, held.Reference, "the architect's", "stopped after 3 returned runs", "same copy", "state the missing decision", "# Revision 4"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("her list does not say %q:\n%s", want, rendered)
		}
	}
	// Every one of the three returned runs is listed by name with what its
	// review said, oldest first.
	if len(held.Runs) != runstate.MaxDocumentReturns {
		t.Fatalf("held runs = %+v, want one for each returned run", held.Runs)
	}
	for i, run := range held.Runs {
		if run.Run == "" || !strings.Contains(rendered, "run "+run.Run) {
			t.Errorf("returned run %d is not named on her list: %+v", i, run)
		}
		if want := fmt.Sprintf("(review %d)", i+1); !strings.Contains(run.Findings, want) || !strings.Contains(rendered, want) {
			t.Errorf("returned run %d's findings %q are not on her list as %q:\n%s", i, run.Findings, want, rendered)
		}
	}
	saved := conversationRecord(t, stopped.store)
	if saved.PendingWrites[0].AwaitsDecision() {
		t.Error("the held document reads as waiting for the operator")
	}
	if told := toldArchitect(stopped.provider, saved); !strings.Contains(told, "held for the development manager, who releases it") {
		t.Errorf("the writer was not told: %s", told)
	}
	// The list is put in front of the one role whose conversation may decide it.
	_, shown := decideAs(t, decidesIn(t, string(handoffs.HeldDocument)), "Read.", func(options *chat.Options) { options.HeldConversations = stopped.store.Recorded })
	if !strings.Contains(shown.Prompt, held.Reference) {
		t.Fatalf("the turn does not show document %s:\n%s", held.Reference, shown.Prompt)
	}
	crossing.Crossed(t, handoffs.DocumentHeld, handoffs.By(handoffs.Role(held.Owner)), asked(shown), held.Owner)
}

// A release starts one run of the held text and the writer is told why. That
// run handed back, the next revision is held again and starts none.
func TestAReleasedRevisionRunsOnceAndItsReturnHoldsTheNext(t *testing.T) {
	t.Parallel()

	stopped := stopDocument(t)
	stopped.decide(t, runstate.DocumentReturnsRelease, "it now states the missing decision")
	before := len(stopped.provider.RequestsForRole(domain.RoleArchitect))
	stopped.send()
	requests := stopped.provider.RequestsForRole(domain.RoleArchitect)
	if len(requests) != before+1 || !strings.Contains(requests[before].Prompt, "released by the development manager in conversation chat-dm") || !strings.Contains(requests[before].Prompt, "it now states the missing decision") {
		t.Fatalf("the writer's next turn did not carry the release")
	}
	crossing.Crossed(t, handoffs.HeldDocumentDecided, handoffs.Giver{Act: handoffs.HeldDocument}, asked(requests[before]), domain.RoleArchitect)
	recorded := documentRuns(t, stopped.runs)
	if len(recorded) != runstate.MaxDocumentReturns+1 {
		t.Fatalf("runs = %d, want one for the release", len(recorded))
	}
	released := 0
	for _, state := range recorded {
		if state.Document.Released != nil {
			released++
			if !strings.Contains(state.Document.Candidate.Content, "# Revision 4") {
				t.Errorf("the released run carries %q, want the held text", state.Document.Candidate.Content)
			}
			if err := state.Validate(); err != nil {
				t.Error(err)
			}
		}
	}
	if released != 1 {
		t.Fatalf("%d runs record the release, want 1", released)
	}
	if got := conversationRecord(t, stopped.store).DocumentReturns[contestedDesign]; got != runstate.MaxDocumentReturns {
		t.Fatalf("returns = %d, want the stop still applied", got)
	}

	stopped.quiet = false
	stopped.send()
	stopped.quiet = true
	stopped.send()
	if got := stopped.runCount(t); got != runstate.MaxDocumentReturns+1 {
		t.Fatalf("runs = %d, want the next revision held", got)
	}
	stopped.held(t)
}

// A decline sends nothing, gives the waiting place back, and the writer reads
// the reason at their next turn; the revision after it is held in its turn.
func TestADeclinedRevisionIsNotSentAndItsWriterIsToldWhy(t *testing.T) {
	t.Parallel()

	stopped := stopDocument(t)
	stopped.decide(t, runstate.DocumentReturnsDecline, "it still leaves the decision out")
	before := len(stopped.provider.RequestsForRole(domain.RoleArchitect))
	stopped.send()
	requests := stopped.provider.RequestsForRole(domain.RoleArchitect)
	if len(requests) != before+1 || !strings.Contains(requests[before].Prompt, "it still leaves the decision out") {
		t.Fatalf("the writer's next turn did not carry the decline")
	}
	saved := conversationRecord(t, stopped.store)
	if len(saved.PendingWrites) != 0 || len(saved.HandedBack) != 1 || !strings.Contains(saved.HandedBack[0].Reason, "leaves the decision out") {
		t.Fatalf("waiting = %+v, handed back = %+v", saved.PendingWrites, saved.HandedBack)
	}
	stopped.quiet = false
	stopped.send()
	stopped.quiet = true
	stopped.send()
	if held := stopped.held(t); !strings.Contains(held.Findings, "leaves the decision out") {
		t.Errorf("findings = %q, want the decline's reason beside the next revision", held.Findings)
	}
	if got := stopped.runCount(t); got != runstate.MaxDocumentReturns {
		t.Fatalf("runs = %d, want none started", got)
	}
}

// A decision is recorded once, on a revision that is held, and not while the
// writer's conversation is in the middle of a turn.
func TestADecisionAboutAHeldDocumentIsRefusedWhereItCannotBeRecorded(t *testing.T) {
	t.Parallel()

	stopped := stopDocument(t)
	conversation, write, _ := strings.Cut(stopped.held(t).Reference, "/")
	decide := func(ctx context.Context, conversation, write string) error {
		_, err := stopped.store.DecideReturnedDocument(ctx, conversation, write, returnsDecision(runstate.DocumentReturnsRelease, "ready"))
		return err
	}
	if err := decide(context.Background(), conversation, "document-99.1"); err == nil || !strings.Contains(err.Error(), "not waiting") {
		t.Errorf("an unknown write: %v", err)
	}
	if err := decide(context.Background(), "chat-none", write); err == nil {
		t.Error("an unknown conversation was decided")
	}
	hold, err := stopped.store.TryClaim(runstate.ConversationIdentity{Role: domain.RoleArchitect, Agent: "architect"})
	if err != nil {
		t.Fatal(err)
	}
	// Mid-turn, the decision is neither refused nor waited on: the held
	// revision comes back for the decider to keep, and nothing is written in
	// the writer's record.
	began := time.Now()
	kept, err := stopped.store.DecideReturnedDocument(context.Background(), conversation, write, returnsDecision(runstate.DocumentReturnsRelease, "ready"))
	if !errors.Is(err, runstate.ErrWriterMidTurn) || kept.ID != write {
		t.Errorf("a conversation mid-turn: %+v, %v; want the held revision and ErrWriterMidTurn", kept, err)
	}
	// The old wait was a minute; a busy machine may be slow, but not that slow.
	if waited := time.Since(began); waited > 30*time.Second {
		t.Errorf("the decision waited %s for the writer's turn", waited)
	}
	if saved := conversationRecord(t, stopped.store); saved.PendingWrites[0].ReturnsHold.Decision != nil {
		t.Errorf("a decision was written into the writer's record mid-turn: %+v", saved.PendingWrites[0].ReturnsHold)
	}
	hold.Release()
	stopped.held(t)
	if err := decide(context.Background(), conversation, write); err != nil {
		t.Fatal(err)
	}
	if err := decide(context.Background(), conversation, write); err == nil || !strings.Contains(err.Error(), "already decided") {
		t.Errorf("a second decision: %v", err)
	}
}

// A document returned once keeps that run on the conversation's record, naming
// the run and what its review found, and holds nothing.
func TestADocumentReturnedOnceKeepsThatRunWithItsFindings(t *testing.T) {
	t.Parallel()

	returning := returningDocument(t)
	returning.send()
	returning.quiet = true
	returning.send()
	saved := conversationRecord(t, returning.store)
	if got := saved.DocumentReturns[contestedDesign]; got != 1 {
		t.Fatalf("returns = %d, want 1", got)
	}
	runs := saved.DocumentReturnedRuns[contestedDesign]
	if len(runs) != 1 || runs[0].Run == "" || runs[0].Run != saved.DocumentLastReturn[contestedDesign] || !strings.Contains(runs[0].Findings, "(review 1)") {
		t.Fatalf("returned runs = %+v, last = %q; want the one run, named, with what its review found", runs, saved.DocumentLastReturn[contestedDesign])
	}
	for _, write := range saved.PendingWrites {
		if write.ReturnsHold != nil {
			t.Fatalf("a document returned once was held: %+v", write)
		}
	}
}

// A conversation saved by a build that kept only the last returned run's
// findings still reads: its held revision is listed with those findings. Once
// the released run is returned too, the next held revision names that run with
// what it found, and says the earlier runs' findings are not shown.
func TestAHeldDocumentSavedByAnOlderBuildReadsAndKeepsLaterReturnedRuns(t *testing.T) {
	t.Parallel()

	stopped := stopDocument(t)
	saved := conversationRecord(t, stopped.store)
	saved.DocumentReturnedRuns = nil
	for i := range saved.PendingWrites {
		saved.PendingWrites[i].ReturnedRuns = nil
	}
	if err := stopped.store.Save(saved); err != nil {
		t.Fatal(err)
	}
	held := stopped.held(t)
	rendered := readmodel.RenderHeldDocuments([]readmodel.DocumentReturnsWait{held})
	if len(held.Runs) != 0 || !strings.Contains(held.Findings, "(review 3)") || !strings.Contains(rendered, "the earlier returned runs were not kept") {
		t.Fatalf("held = %+v, want the last run's findings alone:\n%s", held, rendered)
	}

	stopped.decide(t, runstate.DocumentReturnsRelease, "it now states the missing decision")
	stopped.send()
	stopped.quiet = false
	stopped.send()
	stopped.quiet = true
	stopped.send()
	held = stopped.held(t)
	rendered = readmodel.RenderHeldDocuments([]readmodel.DocumentReturnsWait{held})
	if len(held.Runs) != 1 || held.Runs[0].Run == "" || !strings.Contains(held.Runs[0].Findings, "(review 4)") {
		t.Fatalf("held runs = %+v, want the released run, named, with what its review found", held.Runs)
	}
	for _, want := range []string{"run " + held.Runs[0].Run, "(review 4)", "The 2 returned run(s) before these"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("her list does not say %q:\n%s", want, rendered)
		}
	}
}

// keepDecision keeps a development manager's decision on the held revision in
// her own file, as her session does when its writer is mid-turn.
func (s *stoppedDocument) keepDecision(t *testing.T, held readmodel.DocumentReturnsWait, decision runstate.DocumentReturnsDecision) runstate.KeptDocumentDecision {
	t.Helper()
	conversation, write, _ := strings.Cut(held.Reference, "/")
	kept := runstate.KeptDocumentDecision{Conversation: conversation, Write: write, Artifact: held.Document, Decision: decision}
	if err := s.store.SaveKeptDecisions(developmentManager, []runstate.KeptDocumentDecision{kept}); err != nil {
		t.Fatal(err)
	}
	return kept
}

var developmentManager = runstate.ConversationIdentity{Agent: "development-manager", Role: domain.RoleDevelopmentManager}

// A decision kept in the development manager's file while the writer was
// mid-turn takes the document off her list, and the writer's next message
// carries it out: the released run carries her decision with its decider,
// reason and time, and is the one run it starts. A direct decision after it is
// refused as already decided, and the writer's record still reads strictly.
func TestADecisionKeptWhileTheWriterWasMidTurnIsCarriedOutByTheWriter(t *testing.T) {
	t.Parallel()

	stopped := stopDocument(t)
	kept := stopped.keepDecision(t, stopped.held(t), returnsDecision(runstate.DocumentReturnsRelease, "it now states the missing decision"))
	recorded, err := stopped.store.Recorded()
	if err != nil {
		t.Fatal(err)
	}
	all, err := stopped.store.AllKeptDecisions()
	if err != nil {
		t.Fatal(err)
	}
	if held := readmodel.HeldDocuments(recorded, all); len(held) != 0 {
		t.Fatalf("held = %+v, want a kept decision off her list", held)
	}
	if _, err := stopped.store.DecideReturnedDocument(context.Background(), kept.Conversation, kept.Write, returnsDecision(runstate.DocumentReturnsDecline, "second thoughts")); err == nil || !strings.Contains(err.Error(), "already decided") {
		t.Errorf("a second decision on a kept one: %v", err)
	}

	before := len(stopped.provider.RequestsForRole(domain.RoleArchitect))
	stopped.send()
	requests := stopped.provider.RequestsForRole(domain.RoleArchitect)
	if len(requests) != before+1 || !strings.Contains(requests[before].Prompt, "it now states the missing decision") {
		t.Fatalf("the writer's next turn did not carry the release")
	}
	if got := stopped.runCount(t); got != runstate.MaxDocumentReturns+1 {
		t.Fatalf("runs = %d, want one for the release", got)
	}
	var decided *runstate.DocumentReturnsDecision
	for _, state := range documentRuns(t, stopped.runs) {
		if state.Document.Released != nil {
			decided = state.Document.Released
		}
	}
	if decided == nil || *decided != kept.Decision {
		t.Fatalf("the released run carries %+v, want the kept decision %+v", decided, kept.Decision)
	}
	if _, err := stopped.store.Load(runstate.ConversationIdentity{Role: domain.RoleArchitect, Agent: "architect"}); err != nil {
		t.Fatalf("the writer's record no longer reads strictly: %v", err)
	}
}

// A revision its writer replaced during the turn is not decided by a decision
// kept on the one it replaced: the replacement is held, undecided, on her list.
func TestAKeptDecisionDoesNotDecideTheRevisionThatReplacedIt(t *testing.T) {
	t.Parallel()

	stopped := stopDocument(t)
	decided := stopped.held(t)
	// The writer replaces the revision in the turn the decision was made in,
	// and the decision is kept on the one she read.
	stopped.quiet = false
	stopped.send()
	stopped.quiet = true
	kept := stopped.keepDecision(t, decided, returnsDecision(runstate.DocumentReturnsRelease, "ready"))
	stopped.send()
	if got := stopped.runCount(t); got != runstate.MaxDocumentReturns {
		t.Fatalf("runs = %d, want the replacement held and no run started", got)
	}
	held := stopped.held(t)
	if _, write, _ := strings.Cut(held.Reference, "/"); write == kept.Write {
		t.Fatalf("held = %s, want the replacement and not %s", held.Reference, kept.Write)
	}
}
