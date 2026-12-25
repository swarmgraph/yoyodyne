package chat

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Which waiting documents take one of a role's places: a document that has
// passed review and only waits in the merge queue takes none, and one that only
// waits on epic mode takes none from a document that answers an item of an
// open epic (runstate.CountWaiting).

const queuedSays = "it passed its checks and the independent review and waits in the merge queue for main as entry 3 (mqe-1), admitted Nov 23 16:00 PST; nothing has landed it or handed it back yet"

// inMergeQueue is a run that passed and waits in the merge queue.
func inMergeQueue(run string) runstate.DocumentStanding {
	return runstate.DocumentStanding{RunID: run, Started: true, Delivery: runstate.DocumentDelivery{RunID: run, Queued: queuedSays}}
}

// epicPublisher answers as standingPublisher does, except that a document it
// was told epic mode keeps back is answered as waiting for the named epics.
type epicPublisher struct {
	*standingPublisher
	outside map[string]bool
}

func (p epicPublisher) PublishDocument(ctx context.Context, document runstate.DocumentPublication) (runstate.DocumentDelivery, error) {
	if p.outside[document.WriteID] {
		return runstate.DocumentDelivery{RunID: document.RunID(), Outside: "the named epics leave it out",
			Retrying: fmt.Sprintf("Document %s is confirmed and waiting: the named epics leave it out.\n", document.WriteID)}, nil
	}
	return p.standingPublisher.PublishDocument(ctx, document)
}

// fullOf is a session holding a confirmed document for each standing, in
// order, with what each waits on read by one offer for publication.
func fullOf(t *testing.T, standings []runstate.DocumentStanding) (*Session, []*writeRecord, map[string]runstate.DocumentStanding) {
	t.Helper()
	var records []*writeRecord
	byWrite := map[string]runstate.DocumentStanding{}
	for index, standing := range standings {
		writeID := fmt.Sprintf("document-%d.1", index+1)
		records = append(records, confirmedRecord(t, fmt.Sprintf("rules-%d", index+1), writeID, "# Rules", ""))
		if standing.Started {
			byWrite[writeID] = standing
		}
	}
	session, _ := standingSession(t, byWrite, records...)
	return session, records, byWrite
}

func offer(t *testing.T, session *Session) {
	t.Helper()
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestADocumentOnlyInTheMergeQueueTakesNoPlace(t *testing.T) {
	t.Parallel()

	var standings []runstate.DocumentStanding
	for index := 1; index <= runstate.MaxPendingWrites; index++ {
		standings = append(standings, inMergeQueue(fmt.Sprintf("run-%d", index)))
	}
	session, records, _ := fullOf(t, standings)
	offer(t, session)
	for _, record := range records {
		if !record.pending.InMergeQueue || record.decided {
			t.Fatalf("record %s = %+v, want it read as waiting only in the merge queue", record.pending.ID, record.pending)
		}
	}
	if waiting := session.waitingWrites(); waiting != 0 {
		t.Fatalf("waiting = %d, want no place taken by documents only in the merge queue", waiting)
	}
	next := landedWrite("rules-next", "# Rules")
	if told := writeAgain(t, session, next); strings.Contains(told, "so the harness keeps it") {
		t.Fatalf("the new document was kept back behind documents only in the merge queue: %q", told)
	}
	if latestRecord(session).keptForRoom() {
		t.Fatal("the new document was kept until there is room")
	}
	recorded, err := session.options.Store.Load(session.options.identity())
	if err != nil {
		t.Fatal(err)
	}
	if count := runstate.CountWaiting(recorded.PendingWrites); len(count.InMergeQueue) != runstate.MaxPendingWrites || len(count.Counted) != 1 {
		t.Fatalf("the record counts %+v, want the eight queued apart and the new one counted", count)
	}
}

func TestEveryOtherWaitingDocumentStillTakesAPlace(t *testing.T) {
	t.Parallel()

	// Not yet sent (confirmed, run not started), running, and handed back to an
	// earlier revision behind a running run: each takes a place as before.
	session, records, _ := fullOf(t, []runstate.DocumentStanding{{}, running("run-2")})
	unconfirmed := &writeRecord{pending: PendingWrite{ID: "document-9.1", Turn: 9, Write: landedWrite("rules-9", "# Rules")}, waitsFor: "it waits for the operator's decision"}
	session.writes = append(session.writes, unconfirmed)
	offer(t, session)
	count, _ := session.waitingCount(nil)
	if strings.Join(count.Counted, " ") != "rules-1 rules-2 rules-9" || len(count.InMergeQueue) != 0 || len(count.OnEpicMode) != 0 {
		t.Fatalf("count = %+v, want every document counted", count)
	}
	if records[0].pending.InMergeQueue || records[1].pending.InMergeQueue {
		t.Fatal("a document not in the merge queue was read as in it")
	}
}

// A run the queue hands back to be built and checked again counts again. A role
// that is then over the limit keeps everything it has, and only a further new
// document is kept back until it is under the limit again.
func TestADocumentTheQueueHandsBackCountsAgainAndNothingIsLost(t *testing.T) {
	t.Parallel()

	var standings []runstate.DocumentStanding
	for index := 1; index <= runstate.MaxPendingWrites; index++ {
		standings = append(standings, running(fmt.Sprintf("run-%d", index)))
	}
	standings = append(standings, inMergeQueue("run-queued"))
	session, records, byWrite := fullOf(t, standings)
	offer(t, session)
	if waiting := session.waitingWrites(); waiting != runstate.MaxPendingWrites {
		t.Fatalf("waiting = %d, want the queued document apart", waiting)
	}

	queued := records[len(records)-1]
	byWrite[queued.pending.ID] = running("run-queued")
	offer(t, session)
	if queued.pending.InMergeQueue {
		t.Fatal("the document the queue handed back is still read as in the merge queue")
	}
	if waiting := session.waitingWrites(); waiting != runstate.MaxPendingWrites+1 {
		t.Fatalf("waiting = %d, want the handed-back document counted again", waiting)
	}
	recorded, err := session.options.Store.Load(session.options.identity())
	if err != nil {
		t.Fatal(err)
	}
	if len(recorded.PendingWrites) != len(records) {
		t.Fatalf("the record keeps %d documents, want all %d", len(recorded.PendingWrites), len(records))
	}
	for _, record := range records {
		if record.decided {
			t.Fatalf("document %s was dropped", record.pending.ID)
		}
	}

	writeAgain(t, session, landedWrite("rules-next", "# Rules"))
	if !latestRecord(session).keptForRoom() {
		t.Fatal("a new document was given a place while the role is over the limit")
	}
	// A revision of a document already waiting is still taken.
	if err := session.refuseWrites(context.Background(), []artifact.Write{landedWrite("rules-1", "# Rules, revised")}); err != nil {
		t.Fatalf("a revision of a waiting document was refused: %v", err)
	}
}

// A revision of a document whose run is in the merge queue waits behind that
// run and makes its document count.
func TestARevisionBehindARunInTheMergeQueueWaitsAndCounts(t *testing.T) {
	t.Parallel()

	session, records, _ := fullOf(t, []runstate.DocumentStanding{inMergeQueue("run-1")})
	offer(t, session)
	if session.waitingWrites() != 0 {
		t.Fatal("the queued document takes a place")
	}
	told := writeAgain(t, session, landedWrite("rules-1", "# Rules, revised"))
	if !strings.Contains(told, "its earlier revision document-1.1 is being published in run run-1") {
		t.Fatalf("the revision was told %q, want it waiting behind the queued run", told)
	}
	if records[0].decided {
		t.Fatal("the queued revision was replaced")
	}
	count, _ := session.waitingCount(nil)
	if strings.Join(count.Counted, " ") != "rules-1" || len(count.InMergeQueue) != 0 {
		t.Fatalf("count = %+v, want the document counted while its revision waits", count)
	}
}

// epicFull is a session in epic mode whose places are all taken by documents
// that only wait on epic mode.
func epicFull(t *testing.T) (*Session, []*writeRecord) {
	t.Helper()
	session, records, _ := fullOf(t, make([]runstate.DocumentStanding, runstate.MaxPendingWrites))
	outside := map[string]bool{}
	for _, record := range records {
		outside[record.pending.ID] = true
	}
	session.options.DocumentPublisher = epicPublisher{standingPublisher: session.options.DocumentPublisher.(*standingPublisher), outside: outside}
	session.options.EpicDocuments = fixedScope{openEpicScope()}
	session.options.Tracker = epicTracker()
	offer(t, session)
	for _, record := range records {
		if !record.pending.OnEpicMode {
			t.Fatalf("record %s = %+v, want it read as waiting only on epic mode", record.pending.ID, record.pending)
		}
	}
	return session, records
}

func TestADocumentForAnEpicIsNeverKeptBehindDocumentsWaitingOnEpicMode(t *testing.T) {
	t.Parallel()

	session, records := epicFull(t)
	write := landedWrite("rules-epic", "# Rules")
	write.Answers = []string{"yoyodyne-m1"}
	writeAgain(t, session, write)
	if latestRecord(session).keptForRoom() {
		t.Fatal("a document answering an epic member was kept behind documents waiting only on epic mode")
	}
	for _, record := range records {
		if record.decided {
			t.Fatalf("document %s was withdrawn", record.pending.ID)
		}
	}
}

func TestDocumentsWaitingOnEpicModeStillCountForEverythingElse(t *testing.T) {
	t.Parallel()

	session, _ := epicFull(t)
	// The one document a person's own command asked for is written whatever the
	// epics say, and the places hold for it.
	write := outsideWrite()
	write.ID = "rules-person"
	session.ForPersonsCommand(write.ID)
	writeAgain(t, session, write)
	if !latestRecord(session).keptForRoom() {
		t.Fatal("a document outside the epics was given a place held by documents waiting on epic mode")
	}
	if session.roomFor(false) {
		t.Fatal("the places are free for an ordinary document")
	}
}

func TestAKeptDocumentForAnEpicIsLetInPastDocumentsWaitingOnEpicMode(t *testing.T) {
	t.Parallel()

	session, _ := epicFull(t)
	kept := &writeRecord{pending: PendingWrite{ID: "document-9.1", Turn: 9, Write: landedWrite("rules-epic", "# Rules"), WaitsForRoom: true}}
	kept.pending.Write.Answers = []string{"yoyodyne-m1"}
	session.writes = append(session.writes, kept)
	offer(t, session)
	if kept.keptForRoom() {
		t.Fatal("a kept document answering an epic member stayed behind documents waiting only on epic mode")
	}
	plain := &writeRecord{pending: PendingWrite{ID: "document-10.1", Turn: 10, Write: outsideWrite(), WaitsForRoom: true}}
	plain.pending.Write.ID = "rules-plain"
	session.writes = append(session.writes, plain)
	offer(t, session)
	if !plain.keptForRoom() {
		t.Fatal("a kept document outside the epics was let in past documents waiting on epic mode")
	}
}

func TestTheListAndTheRefusalSayWhichDocumentsTakeAPlace(t *testing.T) {
	t.Parallel()

	standings := []runstate.DocumentStanding{running("run-1"), inMergeQueue("run-2"), {}}
	for index := 4; index <= runstate.MaxPendingWrites+1; index++ {
		standings = append(standings, running(fmt.Sprintf("run-%d", index)))
	}
	session, records, _ := fullOf(t, standings)
	session.options.DocumentPublisher = epicPublisher{standingPublisher: session.options.DocumentPublisher.(*standingPublisher), outside: map[string]bool{records[2].pending.ID: true}}
	offer(t, session)

	listed := session.renderWaitingDocuments()
	for _, want := range []string{
		"8 of 8 places for waiting documents are taken, by rules-1, rules-4",
		"Of those, rules-3 waits only because epic mode will not publish it, so a new document that answers an item of an open epic does not count it.",
		"rules-2 passed review and waits only in the merge queue, so it takes no place.",
		"- document-2.1: create rules-2 (rules) in docs/product, written at turn 1. In the merge queue: run run-2 ended once " + queuedSays + ". It is not handed back, and it takes no place among your waiting documents unless the queue hands it back.",
		"- document-3.1: create rules-3 (rules) in docs/product, written at turn 1. Waiting only on epic mode",
	} {
		if !strings.Contains(listed, want) {
			t.Errorf("the list does not say %q:\n%s", want, listed)
		}
	}

	var over []artifact.Write
	for index := 0; index <= runstate.MaxHeldWrites; index++ {
		over = append(over, landedWrite(fmt.Sprintf("rules-over-%d", index), "# Rules"))
	}
	err := session.refuseWrites(context.Background(), over)
	if err == nil {
		t.Fatal("documents beyond both limits were not refused")
	}
	for _, want := range []string{
		"8 of 8 places for waiting documents are taken, by rules-1",
		"rules-3 waits only because epic mode will not publish it",
		"rules-2 passed review and waits only in the merge queue, so it takes no place.",
		fmt.Sprintf("That is the limit of %d per role", runstate.MaxPendingWrites),
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not say %q:\n%v", want, err)
		}
	}
}
