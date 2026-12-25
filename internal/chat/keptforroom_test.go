package chat

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// keptDesign is an architect's design, which this project's policy confirms by
// itself.
func keptDesign(id string) artifact.Write {
	return artifact.Write{Action: artifact.WriteCreate, ID: id, Kind: artifact.KindDesign, Title: "Design " + id, Directory: "docs/designs", Body: "# Design " + id + "\n\nWhat the code does.\n", Reason: "the design the item asks for"}
}

// fullArchitectConversation is an architect's conversation whose every waiting
// place is taken by a confirmed design whose run is going, saved, with a
// publisher that confirms and sends what the harness lets in. The options open
// the same conversation again, as a restarted process does.
func fullArchitectConversation(t *testing.T) (*Session, Options, *sendingPublisher, *fakeBackend) {
	t.Helper()
	provider := &fakeBackend{}
	options, _ := documentOptions(t, provider)
	options.Role, options.Agent = domain.RoleArchitect, string(domain.RoleArchitect)
	options.DocumentPolicy = artifact.Policy{Designs: domain.ApprovalAutomatic}
	publisher := &sendingPublisher{standingPublisher: &standingPublisher{standings: map[string]runstate.DocumentStanding{}}}
	options.DocumentPublisher = publisher
	if options.Model == "" {
		options.Model = "opus"
	}
	session := openTestSession(t, options)
	// The conversation has taken turns on its provider, as one that wrote
	// documents has, so what it confirms names who wrote it.
	session.state.Turns, session.state.Backend, session.state.ProviderSessionID = 100, domain.BackendClaudeCode, "session-1"
	session.state.ProviderModel = "opus"
	for index := 1; index <= runstate.MaxPendingWrites; index++ {
		writeID := fmt.Sprintf("document-%d.1", index)
		write := keptDesign(fmt.Sprintf("design-%d", index))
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
	return session, options, publisher, provider
}

// writeInTurn writes one document in a turn of its own, as a role does.
func writeInTurn(t *testing.T, session *Session, write artifact.Write) string {
	t.Helper()
	session.state.Turns++
	return writeAgain(t, session, write)
}

// landed is the standing of a run that landed its document.
func landed(run string) runstate.DocumentStanding {
	return runstate.DocumentStanding{RunID: run, Started: true, Delivery: runstate.DocumentDelivery{RunID: run, Settled: true, Landed: true, Passed: true, Detail: "landed in " + run + "\n"}}
}

func sentWrites(publisher *sendingPublisher) []string {
	var sent []string
	for _, document := range publisher.sent {
		sent = append(sent, document.WriteID)
	}
	return sent
}

func writeByArtifact(t *testing.T, session *Session, artifactID string) *writeRecord {
	t.Helper()
	for _, record := range session.writes {
		if !record.decided && record.pending.Write.ID == artifactID {
			return record
		}
	}
	t.Fatalf("no waiting write of %s in %d writes", artifactID, len(session.writes))
	return nil
}

// Two documents kept because every waiting place was taken are sent one at a
// time, the older first, each as soon as a place frees. Each place frees while
// no process holds the conversation, the way a document's run lands in another
// process and the harness is then restarted, so the sending is done by the
// process that reads the conversation back. Nothing is asked of the writer: no
// turn of the role is spent on it.
func TestKeptDocumentsAreSentOldestFirstOnceAPlaceFreesAcrossARestart(t *testing.T) {
	t.Parallel()

	session, options, publisher, provider := fullArchitectConversation(t)
	writeInTurn(t, session, keptDesign("kept-older"))
	writeInTurn(t, session, keptDesign("kept-newer"))
	older, newer := writeByArtifact(t, session, "kept-older"), writeByArtifact(t, session, "kept-newer")
	if !older.keptForRoom() || !newer.keptForRoom() {
		t.Fatalf("older = %+v, newer = %+v; want both kept until there is room", older.pending, newer.pending)
	}
	olderID, newerID := older.pending.ID, newer.pending.ID

	// The first place frees, and the harness restarts before anything sends.
	publisher.standings["document-1.1"] = landed("run-1")
	restarted := openTestSession(t, options)
	if kept := writeByArtifact(t, restarted, "kept-older"); !kept.keptForRoom() {
		t.Fatalf("the saved record does not keep %s until there is room: %+v", olderID, kept.pending)
	}
	if err := restarted.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	sent := sentWrites(publisher)
	if !containsString(sent, olderID) || containsString(sent, newerID) {
		t.Fatalf("sent = %v, want %s sent and %s still kept", sent, olderID, newerID)
	}
	if kept := writeByArtifact(t, restarted, "kept-newer"); !kept.keptForRoom() {
		t.Fatalf("the newer document took a place nobody freed: %+v", kept.pending)
	}
	if told := restarted.state.PendingTrackerResults; !strings.Contains(told, "Document "+olderID+" (Design kept-older) was kept because the documents waiting for publication were at their limit") {
		t.Fatalf("the role was told %q", told)
	}

	// The second place frees, and again the harness restarts first.
	publisher.standings["document-2.1"] = landed("run-2")
	again := openTestSession(t, options)
	if err := again.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if sent := sentWrites(publisher); !containsString(sent, newerID) {
		t.Fatalf("sent = %v, want %s sent once the second place freed", sent, newerID)
	}
	if len(provider.requests) != 0 {
		t.Fatalf("the writer was asked %d times; sending a kept document asks nothing of it", len(provider.requests))
	}
}

// A kept document the saved record cannot hold, however it came to be over the
// record's bound, is handed back to its writer with the reason and is listed
// among its documents handed back, with its text, in this process and in the
// next one. Before, the record left it out without a word, and a restart lost
// it.
func TestAKeptDocumentTheRecordCannotHoldIsHandedBackWithTheReason(t *testing.T) {
	t.Parallel()

	var records []*writeRecord
	for index := 1; index <= runstate.MaxHeldWrites+1; index++ {
		write := landedWrite(fmt.Sprintf("rules-kept-%d", index), fmt.Sprintf("# Rules %d", index))
		records = append(records, &writeRecord{pending: PendingWrite{ID: fmt.Sprintf("document-%d.1", index), Turn: index, Write: write, WaitsForRoom: true}})
	}
	session, publisher := standingSession(t, nil, records...)
	if err := session.record(); err != nil {
		t.Fatal(err)
	}

	oldest := records[0]
	if !oldest.decided {
		t.Fatal("the document past the record's bound is still waiting in memory, so this process alone would send it")
	}
	for _, record := range records[1:] {
		if record.decided {
			t.Fatalf("%s is within the bound and was handed back", record.pending.ID)
		}
	}
	told := session.state.PendingTrackerResults
	if !strings.Contains(told, "Document document-1.1 (rules-kept-1), written at turn 1, is not sent and is handed back to you") || !strings.Contains(told, fmt.Sprintf("keeps at most %d documents held for sending or kept until there is room", runstate.MaxHeldWrites)) {
		t.Fatalf("the writer was told %q", told)
	}
	if len(publisher.ended) != 1 || publisher.ended[0] != "rules-kept-1" {
		t.Fatalf("ended = %v, want the handed-back document's end said", publisher.ended)
	}

	later := openTestSession(t, session.options)
	if len(later.writes) != runstate.MaxHeldWrites {
		t.Fatalf("the reopened conversation holds %d writes, want %d", len(later.writes), runstate.MaxHeldWrites)
	}
	if len(later.state.HandedBack) != 1 || later.state.HandedBack[0].ID != "document-1.1" || later.state.HandedBack[0].Body != "# Rules 1" || !strings.Contains(later.state.HandedBack[0].Reason, "is not sent and is handed back") {
		t.Fatalf("handed back = %+v, want the document kept with its text and the reason", later.state.HandedBack)
	}
	if !strings.Contains(later.state.PendingTrackerResults, "document-1.1") {
		t.Fatalf("the notice did not survive the restart: %q", later.state.PendingTrackerResults)
	}
	if listed := later.renderWaitingDocuments(); !strings.Contains(listed, "- document-1.1: rules-kept-1") {
		t.Fatalf("the list does not show the handed-back document:\n%s", listed)
	}
}

// A kept document a newer revision of the same document replaces is not sent,
// and its writer is told so in the answer to the newer revision.
func TestAKeptDocumentANewerRevisionReplacesIsToldToItsWriter(t *testing.T) {
	t.Parallel()

	session, _, _, _ := fullArchitectConversation(t)
	writeInTurn(t, session, keptDesign("kept"))
	kept := writeByArtifact(t, session, "kept")
	if !kept.keptForRoom() {
		t.Fatalf("kept = %+v, want it kept until there is room", kept.pending)
	}
	keptID := kept.pending.ID

	revised := keptDesign("kept")
	revised.Body += "\nAnd one more thing.\n"
	told := writeInTurn(t, session, revised)
	if !kept.decided {
		t.Fatal("the replaced revision still waits")
	}
	if !strings.Contains(told, "it replaces "+keptID+", whose run had not started; that revision is no longer sent") {
		t.Fatalf("the writer was told %q", told)
	}
	if events := landedEvents(t, session, execution.EventDocumentReplaced); len(events) != 1 {
		t.Fatalf("replaced events = %#v", events)
	}
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
