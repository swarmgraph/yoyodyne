package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// standingPublisher answers where each document's run stands from what a test
// set, by write, and records what it was asked to withdraw and publish. A
// document it was given no standing for has not started.
type standingPublisher struct {
	standings map[string]runstate.DocumentStanding
	withdrawn []string
	offered   []string
	ended     []string
}

func (p *standingPublisher) DocumentEnded(id string) { p.ended = append(p.ended, id) }

// PublishesDocuments is false, so a new revision is never confirmed by policy
// here: what these tests follow is where it waits.
func (p *standingPublisher) PublishesDocuments() bool { return false }

func (p *standingPublisher) PublishDocument(_ context.Context, document runstate.DocumentPublication) (runstate.DocumentDelivery, error) {
	p.offered = append(p.offered, document.WriteID)
	standing := p.standings[document.WriteID]
	if !standing.Started {
		return runstate.DocumentDelivery{RunID: document.RunID()}, nil
	}
	return standing.Delivery, nil
}

func (p *standingPublisher) DocumentStanding(document runstate.DocumentPublication) (runstate.DocumentStanding, error) {
	return p.standings[document.WriteID], nil
}

func (p *standingPublisher) WithdrawDocument(document runstate.DocumentPublication) error {
	standing := p.standings[document.WriteID]
	if standing.Running() {
		return fmt.Errorf("run %s has started publishing it and has not ended", standing.RunID)
	}
	p.withdrawn = append(p.withdrawn, document.WriteID)
	return nil
}

func running(run string) runstate.DocumentStanding {
	return runstate.DocumentStanding{RunID: run, Started: true, Delivery: runstate.DocumentDelivery{RunID: run}}
}

func handedBack(run, detail string, judged bool) runstate.DocumentStanding {
	return runstate.DocumentStanding{RunID: run, Started: true, Delivery: runstate.DocumentDelivery{RunID: run, Settled: true, Judged: judged, Detail: detail}}
}

// standingSession is a conversation holding the given waiting documents, with
// a publisher that reads their runs' standings.
func standingSession(t *testing.T, standings map[string]runstate.DocumentStanding, records ...*writeRecord) (*Session, *standingPublisher) {
	t.Helper()
	session, _ := heldSession(t, nil, records...)
	publisher := &standingPublisher{standings: standings}
	session.options.DocumentPublisher = publisher
	return session, publisher
}

// writeAgain puts a new revision of a document through the gate and records it,
// as Send does, and returns what the role was told.
func writeAgain(t *testing.T, session *Session, write artifact.Write) string {
	t.Helper()
	if err := session.refuseWrites(context.Background(), []artifact.Write{write}); err != nil {
		t.Fatalf("the revision of %s was refused: %v", write.ID, err)
	}
	if _, err := session.recordWritesWithoutToolAudit([]artifact.Write{write}); err != nil {
		t.Fatal(err)
	}
	return session.state.PendingTrackerResults
}

func latestRecord(session *Session) *writeRecord { return session.writes[len(session.writes)-1] }

func TestANewRevisionReplacesAConfirmedOneWhoseRunHasNotStarted(t *testing.T) {
	t.Parallel()

	waiting := confirmedRecord(t, "rules", "document-1.1", "# Rules", "")
	session, publisher := standingSession(t, nil, waiting)
	told := writeAgain(t, session, landedWrite("rules", "# Rules, revised"))

	if !waiting.decided || len(publisher.withdrawn) != 1 || publisher.withdrawn[0] != "document-1.1" {
		t.Fatalf("decided = %v, withdrawn = %v; want the unstarted revision replaced and taken off the wait", waiting.decided, publisher.withdrawn)
	}
	fresh := latestRecord(session)
	if len(publisher.ended) != 0 {
		t.Fatalf("ended = %v, want the replaced document still waiting as its newer revision", publisher.ended)
	}
	if !strings.Contains(told, "Document "+fresh.pending.ID+" (rules") || !strings.Contains(told, "it replaces document-1.1, whose run had not started") {
		t.Fatalf("the role was told %q", told)
	}
	if events := landedEvents(t, session, execution.EventDocumentReplaced); len(events) != 1 {
		t.Fatalf("replaced events = %#v", events)
	}
}

func TestANewRevisionWaitsBehindOneWhoseRunHasStarted(t *testing.T) {
	t.Parallel()

	started := confirmedRecord(t, "rules", "document-1.1", "# Rules", "")
	standings := map[string]runstate.DocumentStanding{"document-1.1": running("run-1")}
	session, publisher := standingSession(t, standings, started)
	told := writeAgain(t, session, landedWrite("rules", "# Rules, revised"))

	fresh := latestRecord(session)
	if started.decided || fresh.decided || len(publisher.withdrawn) != 0 {
		t.Fatalf("started decided = %v, new decided = %v, withdrawn = %v; want both kept", started.decided, fresh.decided, publisher.withdrawn)
	}
	if !strings.Contains(told, "its earlier revision document-1.1 is being published in run run-1, and this one is sent once that run ends") {
		t.Fatalf("the role was told %q", told)
	}
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fresh.pending.Publication != nil || len(publisher.offered) != 1 || publisher.offered[0] != "document-1.1" {
		t.Fatalf("offered = %v, new publication = %v; want only the started run offered", publisher.offered, fresh.pending.Publication)
	}
	// Once the run ahead of it ends, the new revision is no longer behind it.
	publisher.standings["document-1.1"] = runstate.DocumentStanding{RunID: "run-1", Started: true, Delivery: runstate.DocumentDelivery{RunID: "run-1", Settled: true, Landed: true, Passed: true, Detail: "landed\n"}}
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !started.decided {
		t.Fatal("the landed revision was not settled")
	}
	if behind, _ := session.waitingBehind(fresh); behind != nil {
		t.Fatal("the new revision still waits behind a run that ended")
	}
}

// The architect's corrected revision once waited behind the copy the reviewer
// refused, until a person retired the refused run; and a publishing run that
// ended in clean-up without landing left its document waiting with nothing
// able to clear it. Either way the run has ended, so the author's next revision
// opens a fresh run.
func TestAHandedBackRevisionIsFollowedByANewRevisionThatOpensAFreshRun(t *testing.T) {
	t.Parallel()

	for name, standing := range map[string]runstate.DocumentStanding{
		"refused by the review":             handedBack("run-1", "Document document-1.1 did not land in run run-1. Review finding: the goal is not named.\n", true),
		"ended without reaching the target": handedBack("run-1", "Document document-1.1 did not land in run run-1. It ended at its clean-up step.\n", false),
	} {
		refused := confirmedRecord(t, "rules", "document-1.1", "# Rules", "")
		session, publisher := standingSession(t, map[string]runstate.DocumentStanding{"document-1.1": standing}, refused)
		told := writeAgain(t, session, landedWrite("rules", "# Rules, corrected"))

		fresh := latestRecord(session)
		if !refused.decided || fresh.decided {
			t.Fatalf("%s: handed back decided = %v, new decided = %v", name, refused.decided, fresh.decided)
		}
		if behind, _ := session.waitingBehind(fresh); behind != nil {
			t.Fatalf("%s: the new revision waits behind the one handed back", name)
		}
		if !strings.Contains(told, "document-1.1's run run-1 ended without landing it, so that revision no longer waits and this one opens a fresh run") {
			t.Fatalf("%s: the role was told %q", name, told)
		}
		if returns := session.state.DocumentReturns["rules"]; (returns == 1) != standing.Delivery.Judged {
			t.Fatalf("%s: returns counted = %d, want one only for a run that judged it", name, returns)
		}
		if len(session.state.HandedBack) != 0 {
			t.Fatalf("%s: the entry handed back outlived the new revision of its document: %#v", name, session.state.HandedBack)
		}
		if len(publisher.withdrawn) != 0 {
			t.Fatalf("%s: withdrawn = %v", name, publisher.withdrawn)
		}
	}
}

// A run's account of why it handed a document back can run past the bound its
// reason is kept to. Cutting it to the bound and then adding a mark past it made
// the reason longer than its limit, so recording the turn was refused, and the
// architect's recurring pass, offered the same record each time, failed each
// time. The turn is recorded with the reason cut to fit, saying it was cut, how
// long the whole was, and which run's record keeps all of it.
func TestATurnIsRecordedWhenAHandedBackReasonIsOverItsLimit(t *testing.T) {
	t.Parallel()

	// Words with no gap at the bound, as a check's output often has, which is
	// what left the old cut over its limit.
	account := "Document document-1.1 did not land in run run-1. " + strings.Repeat("checkoutput", runstate.MaxHandedBackReasonBytes/10)
	whole := len(strings.Join(strings.Fields(account), " "))
	if whole <= runstate.MaxHandedBackReasonBytes {
		t.Fatalf("the account is %d bytes, want it over the %d-byte limit", whole, runstate.MaxHandedBackReasonBytes)
	}
	refused := confirmedRecord(t, "rules", "document-1.1", "# Rules", "")
	session, _ := standingSession(t, map[string]runstate.DocumentStanding{"document-1.1": handedBack("run-1", account, true)}, refused)

	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatalf("PublishDocuments() = %v, want the turn recorded", err)
	}
	recorded, err := session.options.Store.Load(session.options.identity())
	if err != nil {
		t.Fatal(err)
	}
	if len(recorded.HandedBack) != 1 {
		t.Fatalf("handed back = %#v, want the one revision kept", recorded.HandedBack)
	}
	reason := recorded.HandedBack[0].Reason
	if len(reason) > runstate.MaxHandedBackReasonBytes {
		t.Fatalf("the kept reason is %d bytes, limit is %d", len(reason), runstate.MaxHandedBackReasonBytes)
	}
	said := fmt.Sprintf("[cut here: the whole was %d bytes, and the record of run run-1 keeps all of it]", whole)
	if !strings.HasPrefix(reason, "Document document-1.1 did not land in run run-1. checkoutput") || !strings.HasSuffix(reason, said) {
		t.Fatalf("the kept reason does not say it was cut and where the rest is:\n%s", reason)
	}
}

// The record's last fit catches a reason written past its limit by any route,
// so saving the record shortens it rather than refusing the turn.
func TestRecordingFitsAStoredReasonThatIsOverItsLimit(t *testing.T) {
	t.Parallel()

	session, _ := standingSession(t, nil)
	long := strings.Repeat("x", runstate.MaxHandedBackReasonBytes+2)
	session.state.HandedBack = []runstate.HandedBackDocument{{ID: "document-0.1", Artifact: "rules-z", RunID: "run-0", Reason: long, At: session.state.StartedAt}}
	session.state.RefusedBlock = &runstate.TrackerRefusal{Turn: 1, Problem: strings.Repeat("y", runstate.MaxTrackerRefusalProblemBytes+5), RefusedAt: session.state.StartedAt}

	if err := session.record(); err != nil {
		t.Fatalf("record() = %v, want the turn recorded", err)
	}
	recorded, err := session.options.Store.Load(session.options.identity())
	if err != nil {
		t.Fatal(err)
	}
	if reason := recorded.HandedBack[0].Reason; len(reason) > runstate.MaxHandedBackReasonBytes || !strings.Contains(reason, fmt.Sprintf("the whole was %d bytes, and the record of run run-0 keeps all of it", len(long))) {
		t.Fatalf("the kept reason is %d bytes and says:\n%s", len(reason), reason)
	}
	if problem := recorded.RefusedBlock.Problem; len(problem) > runstate.MaxTrackerRefusalProblemBytes || !strings.HasSuffix(problem, fmt.Sprintf("[cut here: the whole was %d bytes]", runstate.MaxTrackerRefusalProblemBytes+5)) {
		t.Fatalf("the kept refusal is %d bytes and ends:\n%s", len(problem), problem[max(len(problem)-120, 0):])
	}
}

// A document written while every waiting place is taken is kept, not refused,
// and the role is told it does not need writing again; only documents beyond
// the allowance kept apart for them are refused.
func TestTheNinthWaitingDocumentIsKeptUntilThereIsRoom(t *testing.T) {
	t.Parallel()

	var records []*writeRecord
	standings := map[string]runstate.DocumentStanding{}
	for index := 1; index <= runstate.MaxPendingWrites; index++ {
		writeID := fmt.Sprintf("document-%d.1", index)
		records = append(records, confirmedRecord(t, fmt.Sprintf("rules-%d", index), writeID, "# Rules", ""))
		standings[writeID] = running(fmt.Sprintf("run-%d", index))
	}
	session, _ := standingSession(t, standings, records...)

	ninth := landedWrite("rules-ninth", "# Rules")
	if err := session.refuseWrites(context.Background(), []artifact.Write{ninth}); err != nil {
		t.Fatalf("refuseWrites(ninth) = %v, want it kept until there is room", err)
	}
	var over []artifact.Write
	for index := 0; index <= runstate.MaxHeldWrites; index++ {
		over = append(over, landedWrite(fmt.Sprintf("rules-over-%d", index), "# Rules"))
	}
	err := session.refuseWrites(context.Background(), over)
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("limit of %d per role", runstate.MaxPendingWrites)) || !strings.Contains(err.Error(), "full too") || !strings.Contains(err.Error(), `"withdraw"`) {
		t.Fatalf("refuseWrites(%d more) = %v, want it refused with the limits and what to do", len(over), err)
	}
	// A new revision of a document already waiting takes no new place.
	if err := session.refuseWrites(context.Background(), []artifact.Write{landedWrite("rules-1", "# Rules, revised")}); err != nil {
		t.Fatalf("a new revision of a waiting document was refused: %v", err)
	}

	pending, err := session.recordWritesWithoutToolAudit([]artifact.Write{ninth})
	if err != nil || len(pending) != 1 || !pending[0].WaitsForRoom {
		t.Fatalf("recorded = %+v, %v, want the ninth kept until there is room", pending, err)
	}
	kept := session.writes[len(session.writes)-1]
	if told := session.state.PendingTrackerResults; !strings.Contains(told, "so the harness keeps it and sends it at the first message after one of them is settled; it does not need writing again") {
		t.Fatalf("the role was told %q", told)
	}
	if note := session.rulingNote(kept.pending); !strings.Contains(note, "kept until there is room among the documents waiting") || strings.Contains(note, "sent for publication") {
		t.Fatalf("the note on an answered item says %q", note)
	}
	if listed := session.renderWaitingDocuments(); !strings.Contains(listed, "Documents held for sending and documents kept until there is room are counted apart") {
		t.Fatalf("the list says %q", listed)
	}
	for _, write := range session.Writes() {
		if write.ID == kept.pending.ID {
			t.Fatal("a document kept for room is put to the operator")
		}
	}
	recorded, err := session.options.Store.Load(session.options.identity())
	if err != nil {
		t.Fatal(err)
	}
	if last := recorded.PendingWrites[len(recorded.PendingWrites)-1]; last.ID != kept.pending.ID || !last.WaitsForRoom || !last.Held() {
		t.Fatalf("the record keeps %+v, want the kept document counted apart", last)
	}

	// While every place is still taken it stays kept; once one is settled it
	// takes that place.
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !kept.keptForRoom() {
		t.Fatal("the kept document was let in while every place was taken")
	}
	records[0].decided = true
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if kept.keptForRoom() || kept.decided {
		t.Fatalf("kept = %+v, want it let in once a place came free", kept.pending)
	}
	if told := session.state.PendingTrackerResults; !strings.Contains(told, "One of them is settled, so it now takes that place") {
		t.Fatalf("the role was told %q", told)
	}
}

// sendingPublisher reads where each run stands as standingPublisher does, and
// confirms and sends documents, keeping each one it was handed.
type sendingPublisher struct {
	*standingPublisher
	sent []runstate.DocumentPublication
}

func (p *sendingPublisher) PublishesDocuments() bool { return true }

func (p *sendingPublisher) PublishDocument(ctx context.Context, document runstate.DocumentPublication) (runstate.DocumentDelivery, error) {
	p.sent = append(p.sent, document)
	return p.standingPublisher.PublishDocument(ctx, document)
}

// A document kept because every waiting place was full is sent from the record
// the conversation saved, usually by a later process, so it is sent with the
// covers list it was written with, as one written into a free place is.
func TestADocumentKeptForRoomIsSentWithTheCoversItWasWrittenWith(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{}
	options, _ := documentOptions(t, provider)
	options.Role, options.Agent = domain.RoleArchitect, string(domain.RoleArchitect)
	options.DocumentPolicy = artifact.Policy{Designs: domain.ApprovalAutomatic}
	publisher := &sendingPublisher{standingPublisher: &standingPublisher{standings: map[string]runstate.DocumentStanding{}}}
	options.DocumentPublisher = publisher
	session := openTestSession(t, options)
	design := func(id string, covers *[]string) artifact.Write {
		return artifact.Write{Action: artifact.WriteCreate, ID: id, Kind: artifact.KindDesign, Title: "Design " + id, Directory: "docs/designs", Covers: covers, Body: "# Design " + id + "\n\nWhat the code does.\n", Reason: "the header names the code it covers"}
	}
	// Every waiting place is taken by a design whose run is going.
	for index := 1; index <= runstate.MaxPendingWrites; index++ {
		writeID := fmt.Sprintf("document-%d.1", index)
		write := design(fmt.Sprintf("design-%d", index), nil)
		candidate, automatic, err := options.Documents.(confirmationPreparer).PrepareConfirmation(domain.RoleArchitect, write, options.DocumentPolicy, "confirmed under policy", fixedClock{}.Now())
		if err != nil || !automatic {
			t.Fatalf("PrepareConfirmation() = %v, %v", automatic, err)
		}
		session.writes = append(session.writes, &writeRecord{pending: PendingWrite{
			ID: writeID, ConversationID: session.state.ConversationID, Turn: 1, Write: write,
			Publication: &runstate.DocumentPublication{
				Candidate: candidate, WriteID: writeID, ConversationID: session.state.ConversationID, Turn: 1, Owner: domain.RoleArchitect,
				AuthorBackend: string(domain.BackendClaudeCode), AuthorModel: "opus",
			},
		}})
		publisher.standings[writeID] = running(fmt.Sprintf("run-%d", index))
	}
	if err := session.record(); err != nil {
		t.Fatal(err)
	}

	// The role writes the design in a turn of its own, as it does in a
	// conversation.
	covers := []string{"internal/chat", "internal/runstate/conversation.go"}
	block, err := json.Marshal(map[string][]artifact.Write{"documents": {design("kept-design", &covers)}})
	if err != nil {
		t.Fatal(err)
	}
	provider.results = []backendapi.RunResult{{SessionID: "session-1", ResolvedModel: "opus", FinalText: "Here is the header.\n\n" + artifact.WriteFence + "\n" + string(block) + "\n```\n"}}
	if _, err := session.Send(context.Background(), "Write the header."); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	keptID := ""
	for _, record := range session.writes {
		if record.pending.Write.ID == "kept-design" && record.keptForRoom() {
			keptID = record.pending.ID
		}
	}
	if keptID == "" {
		t.Fatalf("the design was not kept until there is room; the role was told %q", session.state.PendingTrackerResults)
	}

	// A later process reads the conversation back from its saved record.
	later := openTestSession(t, options)
	var kept *writeRecord
	for _, record := range later.writes {
		if record.pending.ID == keptID {
			kept = record
		}
	}
	if kept == nil || !kept.keptForRoom() {
		t.Fatalf("the saved record does not keep %s until there is room", keptID)
	}
	if err := later.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !kept.keptForRoom() {
		t.Fatal("the kept document was let in while every place was taken")
	}

	// One place comes free, and the kept document is confirmed and sent.
	later.writes[0].decided = true
	if err := later.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	var sent *runstate.DocumentPublication
	for index := range publisher.sent {
		if publisher.sent[index].WriteID == keptID {
			sent = &publisher.sent[index]
		}
	}
	if sent == nil {
		t.Fatalf("the kept document was not sent once a place came free; kept = %+v", kept.pending)
	}
	if got := sent.Candidate.Artifact.Covers; !slices.Equal(got, covers) {
		t.Fatalf("the sent document covers %q, want %q as it was written", got, covers)
	}
	if !strings.Contains(sent.Candidate.Content, "covers:\n    - internal/chat\n    - internal/runstate/conversation.go\n") {
		t.Fatalf("the sent document's header does not carry its covers:\n%s", sent.Candidate.Content)
	}
}

// A document kept for room whose automatic publication has stopped over
// returned runs is let in first and only then held for the development
// manager: it is never held twice over, it holds a waiting place while she
// decides, and it is never put to the operator.
func TestADocumentKeptForRoomIsHeldForTheDevelopmentManagerOnceLetIn(t *testing.T) {
	t.Parallel()

	var records []*writeRecord
	standings := map[string]runstate.DocumentStanding{}
	for index := 1; index <= runstate.MaxPendingWrites; index++ {
		writeID := fmt.Sprintf("document-%d.1", index)
		records = append(records, confirmedRecord(t, fmt.Sprintf("rules-%d", index), writeID, "# Rules", ""))
		standings[writeID] = running(fmt.Sprintf("run-%d", index))
	}
	session, publisher := standingSession(t, standings, records...)
	session.options.DocumentPublisher = automaticPublisher{publisher}
	session.state.DocumentReturns = map[string]int{"rules-stopped": runstate.MaxDocumentReturns}
	session.state.HandedBack = []runstate.HandedBackDocument{{ID: "document-0.1", Artifact: "rules-stopped", Reason: "state the missing decision"}}

	writeAgain(t, session, landedWrite("rules-stopped", "# Rules"))
	kept := latestRecord(session)
	if !kept.keptForRoom() || kept.pending.ReturnedFindings != "state the missing decision" {
		t.Fatalf("recorded = %+v, want it kept for room with the returned run's findings", kept.pending)
	}
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !kept.keptForRoom() || kept.pending.ReturnsHold != nil {
		t.Fatalf("kept = %+v, want it kept and not held while every place is taken", kept.pending)
	}
	records[0].decided = true
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if kept.keptForRoom() || !kept.pending.recorded().AwaitsDevelopmentManager() || kept.pending.Publication != nil {
		t.Fatalf("kept = %+v, want it let in and held for the development manager", kept.pending)
	}
	if waiting := session.waitingWrites(); waiting != runstate.MaxPendingWrites {
		t.Fatalf("waiting = %d, want the held document to take the freed place", waiting)
	}
	if reason := session.waitingReason(kept, nil, ""); !strings.Contains(reason, "held for the development manager") {
		t.Fatalf("it waits because %q", reason)
	}
	if writes := session.Writes(); len(writes) != 0 {
		t.Fatalf("put to the operator: %+v", writes)
	}
}

// automaticPublisher is a standingPublisher that lands what the harness confirms.
type automaticPublisher struct{ *standingPublisher }

func (automaticPublisher) PublishesDocuments() bool { return true }

func TestARoleWithdrawsItsOwnUnstartedOrHandedBackDocumentAndNothingElse(t *testing.T) {
	t.Parallel()

	unstarted := confirmedRecord(t, "rules-a", "document-1.1", "# Rules", "")
	started := confirmedRecord(t, "rules-b", "document-2.1", "# Rules", "")
	back := confirmedRecord(t, "rules-c", "document-3.1", "# Rules", "")
	session, publisher := standingSession(t, map[string]runstate.DocumentStanding{
		"document-2.1": running("run-2"),
		"document-3.1": handedBack("run-3", "it ended without landing\n", false),
	}, unstarted, started, back)

	answer, err := session.withdrawWrites([]artifact.Withdrawal{
		{Write: "document-1.1", Reason: "superseded by a plan"},
		{Write: "document-2.1", Reason: "changed my mind"},
		{Write: "document-3.1", Reason: "no longer needed"},
		{Write: "document-9.9", Reason: "not mine"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"- document-1.1: withdrawn. Its run had not started",
		"- document-2.1: refused. Its run run-2 has started and has not ended",
		"- document-3.1: withdrawn. Its run run-3 had ended without landing it",
		"- document-9.9: refused. No document of yours with that name is waiting in this conversation",
	} {
		if !strings.Contains(answer, want) {
			t.Errorf("the answer does not say %q:\n%s", want, answer)
		}
	}
	if !unstarted.decided || started.decided || !back.decided {
		t.Fatalf("decided = %v, %v, %v; want the unstarted ones and those handed back withdrawn and the running one kept", unstarted.decided, started.decided, back.decided)
	}
	if strings.Join(publisher.ended, " ") != "rules-a rules-c" {
		t.Fatalf("ended = %v, want the two withdrawn documents", publisher.ended)
	}
	if len(publisher.withdrawn) != 2 {
		t.Fatalf("taken off the wait = %v", publisher.withdrawn)
	}
	events := landedEvents(t, session, execution.EventDocumentWithdrawn)
	if len(events) != 2 || !strings.Contains(string(events[0].Payload), "superseded by a plan") || !strings.Contains(string(events[0].Payload), string(domain.RoleProductManager)) {
		t.Fatalf("withdrawn events = %#v", events)
	}
}

func TestAWithdrawalOfAnotherRolesDocumentIsRefused(t *testing.T) {
	t.Parallel()

	session, _ := standingSession(t, nil)
	architect := openArchitectSession(t, session)
	theirs := confirmedRecord(t, "rules", "document-1.1", "# Rules", "")
	architect.writes = append(architect.writes, theirs)

	answer, err := session.withdrawWrites([]artifact.Withdrawal{{Write: "document-1.1", Reason: "tidying"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(answer, "refused") || theirs.decided {
		t.Fatalf("answer = %q, decided = %v; want another role's document left alone", answer, theirs.decided)
	}
	if listed := session.renderWaitingDocuments(); strings.Contains(listed, "document-1.1") {
		t.Fatalf("the listing shows another role's document:\n%s", listed)
	}
}

// openArchitectSession is the architect's conversation over the same store.
func openArchitectSession(t *testing.T, beside *Session) *Session {
	t.Helper()
	options := beside.options
	options.Role, options.Agent = domain.RoleArchitect, string(domain.RoleArchitect)
	return openTestSession(t, options)
}

func TestARoleThatOwnsNoDocumentsCannotWithdrawOne(t *testing.T) {
	t.Parallel()

	session, _ := standingSession(t, nil)
	session.state.Role = domain.RoleDeveloper
	answer, err := session.withdrawWrites([]artifact.Withdrawal{{Write: "document-1.1", Reason: "tidying"}})
	if err != nil || !strings.Contains(answer, "owns no documents") {
		t.Fatalf("withdrawWrites() = %q, %v", answer, err)
	}
}

func TestTheListingShowsEachOfTheRolesDocumentsAndWhereItStands(t *testing.T) {
	t.Parallel()

	unconfirmed := &writeRecord{pending: PendingWrite{ID: "document-1.1", Turn: 1, Write: landedWrite("rules-a", "# Rules")}, waitsFor: "it waits for the operator's decision"}
	unstarted := confirmedRecord(t, "rules-b", "document-2.1", "# Rules", "")
	started := confirmedRecord(t, "rules-c", "document-3.1", "# Rules", "")
	behind := &writeRecord{pending: PendingWrite{ID: "document-4.1", Turn: 4, Write: landedWrite("rules-c", "# Rules, again")}}
	ended := confirmedRecord(t, "rules-d", "document-5.1", "# Rules", "")
	held := &writeRecord{pending: PendingWrite{ID: "document-6.1", Turn: 6, Write: landedWrite("rules-e", "# Rules")}}
	held.pending.Write.Hold = &artifact.SendingHold{UntilClosed: "yoyodyne-fix", Reason: "waits for the fix"}
	session, _ := standingSession(t, map[string]runstate.DocumentStanding{
		"document-3.1": running("run-3"),
		"document-5.1": handedBack("run-5", "Review finding: the goal is not named.\n", true),
	}, unconfirmed, unstarted, started, behind, ended, held)
	session.state.HandedBack = []runstate.HandedBackDocument{{ID: "document-0.1", Artifact: "rules-z", Turn: 0, RunID: "run-0", Reason: "a check failed"}}

	listed := session.renderWaitingDocuments()
	for _, want := range []string{
		"4 of 8 places for waiting documents are taken",
		"- document-1.1: create rules-a (rules) in docs/product, written at turn 1. Waiting to start: it waits for the operator's decision.",
		"- document-2.1: create rules-b (rules) in docs/product, written at turn 1. Waiting to start: it is confirmed and its run has not started yet.",
		"- document-3.1: create rules-c (rules) in docs/product, written at turn 1. Running: run run-3 is publishing it.",
		"- document-4.1: create rules-c (rules) in docs/product, written at turn 4. Waiting to start: its earlier revision document-3.1 is being published in run " + started.pending.Publication.RunID(),
		"- document-5.1: create rules-d (rules) in docs/product, written at turn 1. Handed back: run run-5 ended without landing it: Review finding: the goal is not named.",
		"- document-6.1: create rules-e (rules) in docs/product, written at turn 6. Waiting to start: you held sending it until yoyodyne-fix closes (waits for the fix).",
		"- document-0.1: rules-z, written at turn 0. Handed back by run run-0: a check failed",
	} {
		if !strings.Contains(listed, want) {
			t.Errorf("the listing does not say %q:\n%s", want, listed)
		}
	}
}

// A role asks for the listing and a withdrawal in its document block, and the
// answer comes back to it in the same message.
func TestAListAndAWithdrawalInTheBlockAreAnsweredToTheRole(t *testing.T) {
	t.Parallel()

	block := "\n```yoyodyne-artifact\n" + `{"withdraw":[{"write":"document-1.1","reason":"replaced by a plan"}],"list":true}` + "\n```\n"
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", ResolvedModel: "claude-opus-5", FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing.")},
		{SessionID: "session-1", FinalText: "Taking it back." + block},
		{SessionID: "session-1", FinalText: "Done."},
	}}
	options, _ := documentOptions(t, provider)
	session := openTestSession(t, options)
	if _, err := session.Send(context.Background(), "Write the goals up."); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Send(context.Background(), "Take that back."); err != nil {
		t.Fatal(err)
	}
	if len(session.Writes()) != 0 {
		t.Fatalf("waiting = %#v, want the document withdrawn", session.Writes())
	}
	prompt := provider.requests[len(provider.requests)-1].Prompt
	if !strings.Contains(prompt, "- document-1.1: withdrawn") || !strings.Contains(prompt, "# Your waiting documents") || !strings.Contains(prompt, "None is waiting.") {
		t.Fatalf("the role was not answered in its next turn:\n%s", prompt)
	}
}

func TestEveryWriteIsAnsweredAndAnUnansweredOneIsReported(t *testing.T) {
	t.Parallel()

	session, _ := standingSession(t, nil)
	reports := &fakeReports{}
	session.options.Reports = reports
	told := writeAgain(t, session, landedWrite("rules", "# Rules"))
	recorded := latestRecord(session)
	if recorded.unanswered || !strings.Contains(told, "Document "+recorded.pending.ID+" (rules, create rules (rules) in docs/product) is recorded. It is waiting: ") {
		t.Fatalf("unanswered = %v, told %q", recorded.unanswered, told)
	}
	if saved := session.undecidedWrites(); len(saved) != 1 || saved[0].Unanswered {
		t.Fatalf("saved = %#v, want it saved as answered", saved)
	}

	// A write recorded by a process that stopped before answering it.
	lost := &writeRecord{unanswered: true, pending: PendingWrite{ID: "document-7.1", Turn: 7, ConversationID: session.state.ConversationID, Write: landedWrite("rules-lost", "# Rules")}}
	session.writes = append(session.writes, lost)
	session.state.PendingTrackerResults = ""
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if lost.unanswered || !strings.Contains(session.state.PendingTrackerResults, "Document document-7.1 (rules-lost) was recorded at turn 7 and you were not told so; that was the harness's fault, and it is reported.") {
		t.Fatalf("unanswered = %v, told %q", lost.unanswered, session.state.PendingTrackerResults)
	}
	if len(reports.appended) != 1 || reports.appended[0].Role != report.HarnessReporter || !strings.Contains(reports.appended[0].Message, "Harness defect: document document-7.1") {
		t.Fatalf("reports = %#v, want one harness defect", reports.appended)
	}
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(reports.appended) != 1 {
		t.Fatalf("the defect was reported %d times, want once", len(reports.appended))
	}
}

// Waiting documents are also bounded by the bytes the conversation's record
// stores for them, so a few documents of the largest size cannot make the record
// too big to save: the one that would take it past the room is refused with the
// reason, while a document of ordinary size still has its place.
func TestADocumentThatWouldOverfillTheRecordIsRefusedWithTheReason(t *testing.T) {
	t.Parallel()

	big := strings.Repeat("x", 100<<10)
	var records []*writeRecord
	standings := map[string]runstate.DocumentStanding{}
	for index := 1; index <= 2; index++ {
		writeID := fmt.Sprintf("document-%d.1", index)
		records = append(records, confirmedRecord(t, fmt.Sprintf("design-%d", index), writeID, "# Design\n\n"+big, ""))
		standings[writeID] = running(fmt.Sprintf("run-%d", index))
	}
	session, _ := standingSession(t, standings, records...)

	err := session.refuseWrites(context.Background(), []artifact.Write{landedWrite("design-3", "# Design\n\n"+big)})
	if err == nil || !strings.Contains(err.Error(), "bytes of the") || !strings.Contains(err.Error(), `"withdraw"`) {
		t.Fatalf("refuseWrites(a third large document) = %v, want it refused with the room named and what to do", err)
	}
	if err := session.refuseWrites(context.Background(), []artifact.Write{landedWrite("rules", "# Rules")}); err != nil {
		t.Fatalf("a small document was refused: %v", err)
	}
}

// A document whose run passed it and whose change waits in the merge queue is
// listed as in the merge queue, with where it waits, and not as handed back or
// merely running.
func TestTheListingSaysADocumentWaitingInTheMergeQueueIsThere(t *testing.T) {
	t.Parallel()

	queued := confirmedRecord(t, "rules-q", "document-7.1", "# Rules", "")
	standing := running("run-7")
	standing.Delivery.Queued = "it passed its checks and the independent review and waits in the merge queue for main as entry 170 (mqe-1) on pull request #1899, admitted Nov 15 01:00 PST; nothing has landed it or handed it back yet"
	session, _ := standingSession(t, map[string]runstate.DocumentStanding{"document-7.1": standing}, queued)

	listed := session.renderWaitingDocuments()
	want := "In the merge queue: run run-7 ended once " + standing.Delivery.Queued + ". It is not handed back, and it takes no place among your waiting documents unless the queue hands it back."
	if !strings.Contains(listed, want) || strings.Contains(listed, "Running: run run-7") || !strings.Contains(listed, "0 of 8 places for waiting documents are taken.") {
		t.Fatalf("the listing does not say the document waits in the merge queue:\n%s", listed)
	}
}

// Secret masking runs over a role's reply before the harness reads it
// (execution.Redactor.WithSecretShapes). A document showing example token
// placeholders comes through the masking as written, is recorded, and is
// rendered into the file that is published with them intact.
func TestADocumentWithExamplePlaceholdersIsPublishedAsWritten(t *testing.T) {
	t.Parallel()

	written := "# Rules\n\n```sh\nexport SLACK_BOT_TOKEN=xoxb-...   # this process's environment\nexport SLACK_APP_TOKEN=xapp-…\ncredential: keychain\nAuthorization: Bearer <token>\n```"
	body := execution.NewRedactor().WithSecretShapes().Redact(written)
	if body != written {
		t.Fatalf("masking changed the document on its way through a reply:\n%s\nwant:\n%s", body, written)
	}
	session, _ := standingSession(t, nil)
	writeAgain(t, session, landedWrite("rules", body))
	if recorded := latestRecord(session).pending.Write.Body; recorded != written {
		t.Fatalf("recorded body = %q, want it exactly as written", recorded)
	}
	published := landedText(t, "rules", body)
	for _, want := range []string{"export SLACK_BOT_TOKEN=xoxb-...   #", "export SLACK_APP_TOKEN=xapp-…\n"} {
		if !strings.Contains(published, want) {
			t.Errorf("the published file does not carry %q:\n%s", want, published)
		}
	}
	if strings.Contains(published, execution.RedactedMarker) {
		t.Errorf("the published file carries the marker:\n%s", published)
	}
}

// A document carrying a value that looks like a real credential arrives with
// the marker where masking removed it. It is refused, naming each line that
// carries the marker and why, rather than recorded and published rewritten; the
// value itself never reaches the refusal.
func TestADocumentWithARealLookingSecretIsRefusedWithTheReason(t *testing.T) {
	t.Parallel()

	// Built from pieces so the source never holds a whole token shape, which
	// a forge's secret scanning would refuse; the code under test sees one.
	written := "# Rules\n\nsetting: kept\nexport SLACK_BOT_TOKEN=" + "xo" + "xb-" + "2468013579-AbCdEfGhIjKlMn"
	body := execution.NewRedactor().WithSecretShapes().Redact(written)
	if !strings.Contains(body, execution.RedactedMarker) || strings.Contains(body, "AbCdEfGhIjKlMn") {
		t.Fatalf("masking did not remove the token: %q", body)
	}
	session, _ := standingSession(t, nil)
	err := session.refuseWrites(context.Background(), []artifact.Write{landedWrite("rules-masked", body)})
	if err == nil {
		t.Fatal("a document carrying a masked value was not refused")
	}
	for _, want := range []string{
		"document rules-masked is not recorded",
		"secret masking removed a value it took for a credential",
		"body line 4: export SLACK_BOT_TOKEN=[REDACTED]",
		"A real credential never belongs in a document",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not say %q:\n%v", want, err)
		}
	}
	if strings.Contains(err.Error(), "body line 3") || strings.Contains(err.Error(), "AbCdEfGhIjKlMn") {
		t.Errorf("the refusal names a clean line or the value:\n%v", err)
	}
	if len(session.writes) != 0 {
		t.Errorf("a refused document was recorded: %d writes", len(session.writes))
	}

	masked := landedWrite("rules-reason", "# Rules")
	masked.Reason = "yoyodyne-ifd.433.17 - token: [REDACTED]"
	if err := session.refuseWrites(context.Background(), []artifact.Write{masked}); err == nil || !strings.Contains(err.Error(), "in the reason") {
		t.Errorf("a reason carrying the marker was not refused naming the reason: %v", err)
	}
}
