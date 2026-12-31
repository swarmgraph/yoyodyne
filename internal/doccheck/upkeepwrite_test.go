package doccheck

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/invariant"
)

// writer is the architect's document upkeep conversation as the pass sees it:
// it answers each writing turn with what a test set, and has the places for
// waiting documents a test gave it.
type writer struct {
	free    int
	waiting map[string]bool
	answer  Written
	asked   []WriteRequest
}

func (w *writer) Room() (int, map[string]bool, error) { return w.free, w.waiting, nil }

func (w *writer) Write(_ context.Context, permit budget.Permission, request WriteRequest) (Written, error) {
	if !permit.Granted() {
		return Written{}, errors.New("not permitted")
	}
	w.asked = append(w.asked, request)
	return w.answer, nil
}

func wroteRevision() Written {
	return Written{WriteID: "document-1.1", ConversationID: "chat-upkeep", Model: "sonnet", CostUSD: 0.2, CostKnown: true}
}

// untrueQueue is a repository whose one document is behind its code.
func untrueQueue(t *testing.T) (repository, string, string, []doccoverage.Document) {
	t.Helper()
	repo := newRepository(t)
	base := repo.commit(map[string]string{"internal/queue/order.go": "one\n", "docs/designs/queue.md": "# The queue\nIt orders by one.\n"})
	head := repo.commit(map[string]string{"internal/queue/order.go": "two\n"})
	return repo, base, head, []doccoverage.Document{{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: base}}
}

// When the pass finds a document untrue it writes a revision in the upkeep
// conversation, handed what the check found, and records the turn under the
// conversation; a later pass does not write it again while the revision waits.
func TestThePassRevisesADocumentItFindsUntrue(t *testing.T) {
	t.Parallel()

	repo, _, head, documents := untrueQueue(t)
	ask := &asker{reply: `{"answer": "untrue", "why": "It says one; the code says two."}`}
	pass := upkeepPass(t, repo, ask, documents, Budget{LimitUSD: 10})
	write := &writer{free: 8, answer: wroteRevision()}
	pass.Writer = write

	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(ask.asked) != 1 || len(write.asked) != 1 || len(result.Written) != 1 {
		t.Fatalf("asked %d, wrote %d, result %+v; want one check and one writing turn", len(ask.asked), len(write.asked), result)
	}
	request := write.asked[0]
	if request.Head != head || !strings.Contains(request.Finding, "the code says two") || !strings.Contains(request.Text, "It orders by one.") || !strings.Contains(request.Change, "+two") {
		t.Fatalf("the writing turn was handed %+v", request)
	}
	written := result.Written[0]
	if !written.Writing || !written.Scheduled || written.Written != "document-1.1" || written.Conversation != "chat-upkeep" || written.Answer != doccoverage.AnswerUntrue || !strings.Contains(written.Reason, "waits to land") {
		t.Fatalf("written = %+v", written)
	}
	// What the writing turn cost counts against the week's budget as the pass
	// goes, beside the check's.
	if spent := result.Budget.SpentUSD; spent < 0.209 || spent > 0.211 {
		t.Fatalf("spent = %v, want the check's $0.01 and the turn's $0.20", spent)
	}

	again, err := pass.Run(context.Background())
	if err != nil || len(write.asked) != 1 || len(ask.asked) != 1 || again.Left != 1 {
		t.Fatalf("second pass = %+v, %v; asked %d, wrote %d; want the waiting revision left alone", again, err, len(ask.asked), len(write.asked))
	}
}

// A document whose latest answer is untrue, with nothing it covers changed
// since, goes straight to a writing turn: no quick check is made of it.
func TestADocumentAlreadyFoundUntrueGoesStraightToAWritingTurn(t *testing.T) {
	t.Parallel()

	repo, _, head, documents := untrueQueue(t)
	ask := &asker{reply: `{"answer": "untrue", "why": "unused"}`}
	pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
	write := &writer{free: 8, answer: wroteRevision()}
	pass.Writer = write
	if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "queue", Path: "docs/designs/queue.md", Commit: head, At: at.Add(-1), Answer: doccoverage.AnswerUntrue, Reason: "order changed"}); err != nil {
		t.Fatal(err)
	}

	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(ask.asked) != 0 {
		t.Fatalf("a quick check was made %d time(s) of a document already found untrue", len(ask.asked))
	}
	if len(write.asked) != 1 || write.asked[0].Finding == "" || len(result.Settled) != 0 || len(result.Written) != 1 {
		t.Fatalf("result = %+v, wrote %+v", result, write.asked)
	}
}

// With every place for a waiting document in the upkeep conversation taken,
// the pass writes nothing, and a document already found untrue stays due.
func TestThePassWritesNothingWhenTheUpkeepConversationIsFull(t *testing.T) {
	t.Parallel()

	repo, _, head, documents := untrueQueue(t)
	ask := &asker{reply: `{"answer": "untrue", "why": "unused"}`}
	pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
	write := &writer{free: 0, answer: wroteRevision()}
	pass.Writer = write
	if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "queue", Path: "docs/designs/queue.md", Commit: head, At: at.Add(-1), Answer: doccoverage.AnswerUntrue, Reason: "order changed"}); err != nil {
		t.Fatal(err)
	}

	result, err := pass.Run(context.Background())
	if err != nil || !result.Full || result.Waiting != 1 || len(write.asked) != 0 || len(ask.asked) != 0 {
		t.Fatalf("Run() = %+v, %v; asked %d, wrote %d; want it stopped with nothing spent", result, err, len(ask.asked), len(write.asked))
	}
	latest, _ := pass.Record.Latest()
	standings, err := doccoverage.Stand(context.Background(), repo.reader(), documents, head, latest)
	if err != nil || len(standings) != 1 || standings[0].State != doccoverage.StateNeedsUpdate {
		t.Fatalf("standings = %+v, %v; want the document still due", standings, err)
	}
}

// With the week's budget spent, no writing turn is taken and the document
// waits for the next week.
func TestNoWritingTurnIsTakenOnceTheBudgetIsSpent(t *testing.T) {
	t.Parallel()

	repo, _, head, documents := untrueQueue(t)
	pass := upkeepPass(t, repo, &asker{}, documents, Budget{LimitUSD: 5, SpentUSD: 5})
	write := &writer{free: 8, answer: wroteRevision()}
	pass.Writer = write
	if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "queue", Path: "docs/designs/queue.md", Commit: head, At: at.Add(-1), Answer: doccoverage.AnswerUntrue, Reason: "order changed"}); err != nil {
		t.Fatal(err)
	}
	result, err := pass.Run(context.Background())
	if err != nil || len(write.asked) != 0 || result.Full || result.Waiting != 1 {
		t.Fatalf("Run() = %+v, %v; wrote %d", result, err, len(write.asked))
	}
}

// A writing turn that finds the document true after all clears it from the
// list; one already waiting in the upkeep conversation is not written again.
func TestAWritingTurnMayFindTheDocumentStillTrue(t *testing.T) {
	t.Parallel()

	repo, _, head, documents := untrueQueue(t)
	pass := upkeepPass(t, repo, &asker{}, documents, Budget{Unlimited: true})
	write := &writer{free: 8, answer: Written{StillTrue: true, Reason: "two is what it means by one", ConversationID: "chat-upkeep"}}
	pass.Writer = write
	if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "queue", Path: "docs/designs/queue.md", Commit: head, At: at.Add(-1), Answer: doccoverage.AnswerUntrue, Reason: "order changed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := pass.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	latest, _ := pass.Record.Latest()
	standings, err := doccoverage.Stand(context.Background(), repo.reader(), documents, head, latest)
	if err != nil || len(standings) != 1 || standings[0].State != doccoverage.StateCurrent {
		t.Fatalf("standings = %+v, %v; want it cleared", standings, err)
	}

	waiting := upkeepPass(t, repo, &asker{}, documents, Budget{Unlimited: true})
	held := &writer{free: 7, waiting: map[string]bool{"queue": true}, answer: wroteRevision()}
	waiting.Writer = held
	if err := waiting.Record.Append(Check{ID: "document-check-1", DocumentID: "queue", Path: "docs/designs/queue.md", Commit: head, At: at.Add(-1), Answer: doccoverage.AnswerUntrue, Reason: "order changed"}); err != nil {
		t.Fatal(err)
	}
	if result, err := waiting.Run(context.Background()); err != nil || len(held.asked) != 0 || result.Left != 1 {
		t.Fatalf("Run() = %+v, %v; wrote %d; want the document already waiting left alone", result, err, len(held.asked))
	}
}

// yoyo document update takes one writing turn on the document named, through
// the same conversation and budget as the pass, and is recorded the same way
// without counting as a scheduled pass. It refuses with the budget spent or
// the conversation full, and writes nothing.
func TestUpdateOneWritesTheNamedDocumentWithinTheBudget(t *testing.T) {
	t.Parallel()

	repo, _, head, documents := untrueQueue(t)
	ask := &asker{}
	pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
	write := &writer{free: 8, answer: wroteRevision()}
	pass.Writer = write

	check, err := pass.UpdateOne(context.Background(), "docs/designs/queue.md")
	if err != nil {
		t.Fatalf("UpdateOne() error = %v", err)
	}
	if len(ask.asked) != 0 || len(write.asked) != 1 || write.asked[0].Head != head {
		t.Fatalf("asked %d, wrote %+v", len(ask.asked), write.asked)
	}
	if !check.Writing || check.Scheduled || check.Written != "document-1.1" || check.DocumentID != "queue" {
		t.Fatalf("check = %+v", check)
	}
	if latest, _ := pass.Record.Latest(); latest["queue"].Commit != head {
		t.Fatalf("the turn was not recorded: %+v", latest)
	}

	spent := upkeepPass(t, repo, ask, documents, Budget{LimitUSD: 5, SpentUSD: 5})
	spent.Writer = &writer{free: 8}
	if _, err := spent.UpdateOne(context.Background(), "queue"); err == nil || !strings.Contains(err.Error(), "budget") {
		t.Fatalf("UpdateOne() with the budget spent = %v", err)
	}
	full := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
	full.Writer = &writer{free: 0}
	if _, err := full.UpdateOne(context.Background(), "queue"); err == nil || !strings.Contains(err.Error(), "no place left") {
		t.Fatalf("UpdateOne() with the conversation full = %v", err)
	}
	if _, err := pass.UpdateOne(context.Background(), "nothing"); err == nil {
		t.Fatal("a document nobody filed was written")
	}
}

// While epic mode is on, yoyo document update, a person's own command, writes
// a document inside none of the open epics as well as one inside one, and marks
// its turn as the person's so the revision is neither refused nor held. The
// scheduled pass, given the same document outside the epics, still starts no
// turn on it, and its turns are never marked as a person's.
func TestUpdateOneWhileEpicModeIsOnWritesADocumentOutsideTheEpics(t *testing.T) {
	t.Parallel()

	repo, _, head, documents := untrueQueue(t)
	outside := upkeepPass(t, repo, &asker{}, documents, Budget{Unlimited: true})
	outside.MayStart = epicModeOn(t)
	outside.Scope = memberTouches("internal/lease")
	written := &writer{free: 8, answer: wroteRevision()}
	outside.Writer = written
	check, err := outside.UpdateOne(context.Background(), "queue")
	if err != nil || check.Written != "document-1.1" || len(written.asked) != 1 {
		t.Fatalf("UpdateOne() outside the open epics = %+v, %v; wrote %d", check, err, len(written.asked))
	}
	if request := written.asked[0]; !request.ForPerson || request.Inside.Holds() {
		t.Fatalf("the turn outside the open epics was handed %+v; want it marked as a person's command and inside nothing", request)
	}

	scheduled := upkeepPass(t, repo, &asker{}, documents, Budget{Unlimited: true})
	scheduled.MayStart = epicModeOn(t)
	scheduled.Scope = memberTouches("internal/lease")
	held := &writer{free: 8, answer: wroteRevision()}
	scheduled.Writer = held
	if err := scheduled.Record.Append(Check{ID: "document-check-1", DocumentID: "queue", Path: "docs/designs/queue.md", Commit: head, At: at.Add(-1), Answer: doccoverage.AnswerUntrue, Reason: "order changed"}); err != nil {
		t.Fatal(err)
	}
	if result, err := scheduled.Run(context.Background()); err != nil || result.Outside != 1 || len(held.asked) != 0 {
		t.Fatalf("Run() outside the open epics = %+v, %v; wrote %d; want no turn", result, err, len(held.asked))
	}

	inside := upkeepPass(t, repo, &asker{}, documents, Budget{Unlimited: true})
	inside.MayStart = epicModeOn(t)
	inside.Scope = memberTouches("internal/queue")
	write := &writer{free: 8, answer: wroteRevision()}
	inside.Writer = write
	if check, err := inside.UpdateOne(context.Background(), "queue"); err != nil || check.Written != "document-1.1" || len(write.asked) != 1 {
		t.Fatalf("UpdateOne() inside an open epic = %+v, %v; wrote %d", check, err, len(write.asked))
	}
	if request := write.asked[0]; !request.ForPerson || !request.Inside.Holds() {
		t.Fatalf("the turn inside an open epic was handed %+v; want it marked and told why it is inside", request)
	}
}

// The latest check hands the list of documents due the revision a writing turn
// wrote, which is how the list tells a revision that has landed from one that
// still waits (doccoverage.Stand); any other check names none.
func TestLatestNamesTheRevisionAWritingTurnWrote(t *testing.T) {
	t.Parallel()

	document := doccoverage.Document{ID: "queue-order", Path: "docs/designs/queue-order.md", Covers: []string{"internal/queue"}}
	at := time.Date(2026, 12, 5, 18, 37, 0, 0, time.UTC)
	quick := Check{DocumentID: document.ID, Commit: "c1", At: at, Answer: doccoverage.AnswerUntrue, Reason: "stale"}
	turn := WritingCheck("check-2", document, "c1", at.Add(time.Minute), true, Written{WriteID: "document-6.1", ConversationID: "chat-upkeep"}, nil)
	if got := Latest([]Check{quick})[document.ID]; got.Written != "" {
		t.Fatalf("a quick check names revision %q", got.Written)
	}
	if got := Latest([]Check{quick, turn})[document.ID]; got.Written != "document-6.1" || !strings.Contains(got.Reason, "waits to land") {
		t.Fatalf("latest = %#v", got)
	}
}

// A document contradicted by its parent goes straight to a writing turn
// handed both passages, even where its code is unchanged and a check against
// the code would find it still true, and is not written again while that
// revision waits (docs/designs/documents-pass.md, decision 15).
func TestAContradictedDocumentGoesStraightToAWritingTurnWithBothPassages(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"README.md": "start\n"})
	head := repo.commit(map[string]string{"internal/queue/order.go": "one\n", "docs/designs/queue.md": "# The queue\nNo queue.\n"})
	documents := []doccoverage.Document{{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: head, Parent: "overview"}}
	ask := &asker{reply: `{"answer": "still true", "why": "the code agrees"}`}
	pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
	write := &writer{free: 8, answer: wroteRevision()}
	pass.Writer = write
	found := doccoverage.Contradiction{Lower: "queue", Upper: "overview", LowerPassage: "No queue.", UpperPassage: "Every run is queued.", Commit: head, At: at.Add(-time.Minute)}
	if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "overview", Commit: head, At: found.At, Answer: doccoverage.AnswerUntrue,
		Contradiction: &ContradictionQuestion{Asked: []string{"queue"}, Found: []doccoverage.Contradiction{found}}}); err != nil {
		t.Fatal(err)
	}

	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(ask.asked) != 0 || len(write.asked) != 1 || len(result.Written) != 1 {
		t.Fatalf("asked %d, wrote %d, result %+v; want no check against the code and one writing turn", len(ask.asked), len(write.asked), result)
	}
	if finding := write.asked[0].Finding; !strings.Contains(finding, `"No queue."`) || !strings.Contains(finding, `"Every run is queued."`) {
		t.Fatalf("the writing turn was handed %q; want both passages", finding)
	}

	again, err := pass.Run(context.Background())
	if err != nil || len(write.asked) != 1 || again.Waiting != 0 {
		t.Fatalf("second pass = %+v, %v; wrote %d; want the waiting revision left alone", again, err, len(write.asked))
	}
}

// manyBehind is a repository with count documents, each behind the code it
// covers, named d00, d01 and so on.
func manyBehind(t *testing.T, count int) (repository, string, []doccoverage.Document) {
	t.Helper()
	repo := newRepository(t)
	first, second := map[string]string{}, map[string]string{}
	for index := 0; index < count; index++ {
		name := fmt.Sprintf("d%02d", index)
		first["internal/"+name+"/code.go"] = "one\n"
		first["docs/designs/"+name+".md"] = "# " + name + "\n"
		second["internal/"+name+"/code.go"] = "two\n"
	}
	base := repo.commit(first)
	head := repo.commit(second)
	documents := make([]doccoverage.Document, 0, count)
	for index := 0; index < count; index++ {
		name := fmt.Sprintf("d%02d", index)
		documents = append(documents, doccoverage.Document{ID: name, Title: name, Path: "docs/designs/" + name + ".md", Covers: []string{"internal/" + name}, CheckedAt: base})
	}
	return repo, head, documents
}

// With no place left in the upkeep conversation the pass still checks the
// documents that need review and records their answers. A document it finds
// untrue stays at needs update for the next pass, and one already found
// untrue waits without a turn.
func TestThePassGoesOnCheckingWhenItsWritingPlacesAreFull(t *testing.T) {
	t.Parallel()

	repo, head, documents := manyBehind(t, 3)
	ask := &asker{reply: `{"answer": "untrue", "why": "It says one; the code says two."}`}
	pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
	write := &writer{free: 0, answer: wroteRevision()}
	pass.Writer = write
	// d00 is already found untrue at head, with nothing changed since, so it
	// would go straight to a writing turn.
	if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "d00", Path: "docs/designs/d00.md", Commit: head, At: at.Add(-time.Hour), Answer: doccoverage.AnswerUntrue, Reason: "order changed"}); err != nil {
		t.Fatal(err)
	}

	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !result.Full || len(write.asked) != 0 || len(result.Written) != 0 {
		t.Fatalf("result = %+v, wrote %d; want no writing turn with every place taken", result, len(write.asked))
	}
	if len(ask.asked) != 2 || len(result.Settled) != 2 || result.Waiting != 3 {
		t.Fatalf("asked %d, result %+v; want d01 and d02 checked and all three left due", len(ask.asked), result)
	}
	latest, err := pass.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	standings, err := doccoverage.Stand(context.Background(), repo.reader(), documents, head, latest)
	if err != nil {
		t.Fatal(err)
	}
	for _, standing := range standings {
		if standing.State != doccoverage.StateNeedsUpdate || latest[standing.Document.ID].Commit != head {
			t.Fatalf("%s stands %+v, latest %+v; want it at needs update, checked at head", standing.Document.ID, standing, latest[standing.Document.ID])
		}
	}
}

// The pass makes at most MaxChecksPerPass calls for checks, whatever the
// budget leaves, and leaves the rest due; the checks take nothing from its
// writing turns.
func TestThePassHoldsItsChecksToTheirOwnBound(t *testing.T) {
	t.Parallel()

	repo, _, documents := manyBehind(t, MaxChecksPerPass+5)
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(ask.asked) != MaxChecksPerPass || len(result.Settled) != MaxChecksPerPass || result.Waiting != 5 || !result.ChecksBounded || result.TurnsBounded {
		t.Fatalf("asked %d, settled %d, waiting %d, bounded %v/%v; want %d checks and 5 left", len(ask.asked), len(result.Settled), result.Waiting, result.ChecksBounded, result.TurnsBounded, MaxChecksPerPass)
	}
}

// The pass takes at most MaxDocumentsPerPass writing turns, and a check made
// in the same pass does not count against them.
func TestThePassHoldsItsWritingTurnsToTheirOwnBound(t *testing.T) {
	t.Parallel()

	count := MaxDocumentsPerPass + 5
	repo, head, documents := manyBehind(t, count+1)
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
	write := &writer{free: count + 1, answer: wroteRevision()}
	pass.Writer = write
	// Every document but the last is already found untrue at head, so it goes
	// straight to a writing turn; the last needs a check.
	for _, document := range documents[:count] {
		if err := pass.Record.Append(Check{ID: "document-check-" + document.ID, DocumentID: document.ID, Path: document.Path, Commit: head, At: at.Add(-time.Hour), Answer: doccoverage.AnswerUntrue, Reason: "changed"}); err != nil {
			t.Fatal(err)
		}
	}
	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(write.asked) != MaxDocumentsPerPass || result.Waiting != 5 || !result.TurnsBounded || result.ChecksBounded {
		t.Fatalf("wrote %d, waiting %d, bounded %v/%v; want %d turns and 5 left", len(write.asked), result.Waiting, result.TurnsBounded, result.ChecksBounded, MaxDocumentsPerPass)
	}
	if len(ask.asked) != 1 || len(result.Settled) != 1 {
		t.Fatalf("asked %d, settled %d; want the last document checked after the writing turns ran out", len(ask.asked), len(result.Settled))
	}
}

// contradictedQueue is a repository whose design, queue, is current against
// its code but contradicted by its parent, overview, as the question asked
// after a landing found it.
func contradictedQueue(t *testing.T) (repository, string, []doccoverage.Document, UpkeepPass, *writer) {
	t.Helper()
	repo := newRepository(t)
	repo.commit(map[string]string{"README.md": "start\n"})
	head := repo.commit(map[string]string{"internal/queue/order.go": "one\n", "docs/designs/queue.md": "# The queue\nNo queue.\n", "docs/overview.md": "# Overview\nEvery run is queued.\n"})
	documents := []doccoverage.Document{
		{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: head, Parent: "overview"},
		{ID: "overview", Title: "Overview", Path: "docs/overview.md", Kind: "overview"},
	}
	pass := upkeepPass(t, repo, &asker{reply: `{"answer": "still true", "why": "the code agrees"}`}, documents, Budget{Unlimited: true})
	write := &writer{free: 8}
	pass.Writer = write
	found := doccoverage.Contradiction{Lower: "queue", Upper: "overview", LowerPassage: "No queue.", UpperPassage: "Every run is queued.", Commit: head, At: at.Add(-time.Minute), Related: doccoverage.RelationAbove}
	if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "overview", Commit: head, At: found.At, Answer: doccoverage.AnswerUntrue,
		Contradiction: &ContradictionQuestion{Asked: []string{"queue"}, Found: []doccoverage.Contradiction{found}}}); err != nil {
		t.Fatal(err)
	}
	return repo, head, documents, pass, write
}

// standingOf is each document's standing as the list of documents due reads
// the record now, by id; a document not listed is absent.
func standingOf(t *testing.T, repo repository, head string, documents []doccoverage.Document, pass UpkeepPass) map[string]doccoverage.Standing {
	t.Helper()
	latest, err := pass.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	standings, err := doccoverage.Stand(context.Background(), repo.reader(), documents, head, latest)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]doccoverage.Standing{}
	for _, standing := range standings {
		byID[standing.Document.ID] = standing
	}
	return byID
}

// A writing turn on a contradicted document that answers that the two agree,
// writing no revision, settles the contradiction: the document leaves the
// list, the answer is recorded with its reason, and no later pass takes it
// again.
func TestAnAnswerThatTheTwoAgreeSettlesTheContradiction(t *testing.T) {
	t.Parallel()

	repo, head, documents, pass, write := contradictedQueue(t)
	write.answer = Written{ConversationID: "chat-upkeep", StillTrue: true, Agree: true, Reason: "the overview speaks of runs and the design of documents, so they do not disagree", CostUSD: 0.1, CostKnown: true}

	if _, err := pass.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(write.asked) != 1 || len(write.asked[0].Contradictions) != 1 {
		t.Fatalf("wrote %+v; want one turn handed the contradiction", write.asked)
	}
	standings := standingOf(t, repo, head, documents, pass)
	if queue, listed := standings["queue"]; listed && (len(queue.Contradictions) > 0 || queue.State != doccoverage.StateCurrent) {
		t.Fatalf("queue stands %+v; want it off the list with no contradiction", queue)
	}
	if overview, listed := standings["overview"]; listed && len(overview.Contradictions) > 0 {
		t.Fatalf("overview stands %+v; want no contradiction moved to it", overview)
	}
	checks, err := pass.Record.List()
	if err != nil {
		t.Fatal(err)
	}
	settled := checks[len(checks)-1]
	if settled.Contradiction == nil || settled.DocumentID != "queue" || len(settled.Contradiction.Found) != 0 ||
		!strings.Contains(settled.Reason, "do not really disagree") || !strings.Contains(settled.Reason, "speaks of runs") {
		t.Fatalf("the last line recorded is %+v; want the settlement with its reason", settled)
	}

	if _, err := pass.Run(context.Background()); err != nil || len(write.asked) != 1 {
		t.Fatalf("second pass: %v, wrote %d; want nothing taken again", err, len(write.asked))
	}
}

// A writing turn on a contradicted document that answers only that it is
// still true settles nothing, even where its words blame the other document:
// the contradiction stays on this document, nothing is moved to the other,
// the turn is recorded as left for the architect, and no later pass takes it
// again.
func TestAStillTrueAnswerOnAContradictedDocumentLeavesTheContradictionStanding(t *testing.T) {
	t.Parallel()

	repo, head, documents, pass, write := contradictedQueue(t)
	write.answer = Written{ConversationID: "chat-upkeep", StillTrue: true, Reason: "this design is right; the overview is out of date", CostUSD: 0.1, CostKnown: true}

	if _, err := pass.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	standings := standingOf(t, repo, head, documents, pass)
	if queue := standings["queue"]; len(queue.Contradictions) != 1 || queue.State != doccoverage.StateNeedsUpdate {
		t.Fatalf("queue stands %+v; want the contradiction left standing on it", queue)
	}
	if overview, listed := standings["overview"]; listed && len(overview.Contradictions) > 0 {
		t.Fatalf("overview stands %+v; want no contradiction moved to it", overview)
	}
	checks, err := pass.Record.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range checks[1:] {
		if check.Contradiction != nil {
			t.Fatalf("recorded %+v; want no line settling or moving the contradiction", check)
		}
	}
	latest, err := pass.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	if got := latest["queue"]; got.Answer != doccoverage.AnswerUntrue || !strings.Contains(got.Reason, "answered only that this document is still true") || !strings.Contains(got.Reason, "left for the architect") {
		t.Fatalf("queue's latest turn = %+v; want it left for the architect, saying why", got)
	}
	if _, err := pass.Run(context.Background()); err != nil || len(write.asked) != 1 {
		t.Fatalf("second pass: %v, wrote %d; want no turn taken again", err, len(write.asked))
	}
}

// A writing turn that answers that the other document is the wrong one moves
// the contradiction to it, with the turn's reason, and the first document
// leaves the list. A turn on that other document that answers the same is not
// carried out, so the two are never sent to and fro: the contradiction stays
// for the architect.
func TestAnAnswerThatTheOtherDocumentIsWrongMovesTheContradictionToIt(t *testing.T) {
	t.Parallel()

	repo, head, documents, pass, write := contradictedQueue(t)
	write.answer = Written{ConversationID: "chat-upkeep", OtherWrong: true, Reason: "the overview still names the queue that was removed", CostUSD: 0.1, CostKnown: true}

	if _, err := pass.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	standings := standingOf(t, repo, head, documents, pass)
	if queue, listed := standings["queue"]; listed && (len(queue.Contradictions) > 0 || queue.State != doccoverage.StateCurrent) {
		t.Fatalf("queue stands %+v; want it off the list", queue)
	}
	overview, listed := standings["overview"]
	if !listed || overview.State != doccoverage.StateNeedsUpdate || len(overview.Contradictions) != 1 {
		t.Fatalf("overview stands %+v (listed %v); want it at needs update with the contradiction", overview, listed)
	}
	moved := overview.Contradictions[0]
	if moved.Related != doccoverage.RelationBelow {
		t.Fatalf("the moved contradiction is joined %q; want it said of overview", moved.Related)
	}
	if moved.Lower != "overview" || moved.Upper != "queue" || moved.LowerPassage != "Every run is queued." || moved.UpperPassage != "No queue." ||
		!strings.Contains(moved.Moved, "names the queue that was removed") || !strings.Contains(overview.Finding, "names the queue that was removed") {
		t.Fatalf("the moved contradiction is %+v, finding %q; want it against overview with the turn's reason", moved, overview.Finding)
	}

	// The next pass takes overview to a turn of its own, which answers that the
	// other is wrong too: not moved back.
	if _, err := pass.Run(context.Background()); err != nil {
		t.Fatalf("second Run() error = %v", err)
	}
	if len(write.asked) != 2 || write.asked[1].Document.ID != "overview" {
		t.Fatalf("wrote %+v; want a second turn, on overview", write.asked)
	}
	standings = standingOf(t, repo, head, documents, pass)
	if queue, listed := standings["queue"]; listed && len(queue.Contradictions) > 0 {
		t.Fatalf("queue stands %+v; want the contradiction not moved back", queue)
	}
	if overview := standings["overview"]; len(overview.Contradictions) != 1 {
		t.Fatalf("overview stands %+v; want the contradiction left standing for the architect", overview)
	}
	latest, err := pass.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	if got := latest["overview"]; got.Answer != doccoverage.AnswerUntrue || !strings.Contains(got.Reason, "left for the architect") {
		t.Fatalf("overview's latest turn = %+v; want it left for the architect", got)
	}
	if _, err := pass.Run(context.Background()); err != nil || len(write.asked) != 2 {
		t.Fatalf("third pass: %v, wrote %d; want no turn taken again", err, len(write.asked))
	}
}

// A writing turn that writes a revision leaves the contradiction standing
// until the revision lands, which answers it, as before.
func TestARevisionStillAnswersTheContradictionWhenItLands(t *testing.T) {
	t.Parallel()

	repo, head, documents, pass, write := contradictedQueue(t)
	write.answer = wroteRevision()

	if _, err := pass.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if queue := standingOf(t, repo, head, documents, pass)["queue"]; len(queue.Contradictions) != 1 {
		t.Fatalf("queue stands %+v; want the contradiction standing while its revision waits", queue)
	}
	checks, err := pass.Record.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range checks[1:] {
		if check.Contradiction != nil {
			t.Fatalf("recorded %+v; want no settlement for a turn that wrote a revision", check)
		}
	}

	landed := append([]doccoverage.Document(nil), documents...)
	landed[0].Revised = at.Add(time.Hour)
	if queue := standingOf(t, repo, head, landed, pass)["queue"]; len(queue.Contradictions) != 0 {
		t.Fatalf("queue stands %+v once its revision landed; want the contradiction answered", queue)
	}
}

// A turn on the overview that answers that the brief is the wrong one does
// not move the contradiction onto the brief: no contradiction is marked on a
// product document, which the product manager owns. It stays on the overview
// for the architect, with why, and is not taken again.
func TestAContradictionIsNeverMovedOntoAProductDocument(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"README.md": "start\n"})
	head := repo.commit(map[string]string{"docs/overview.md": "# Overview\nNo queue.\n", "docs/product/brief.md": "# Brief\nEvery run is queued.\n"})
	documents := []doccoverage.Document{
		{ID: "overview", Title: "Overview", Path: "docs/overview.md", Kind: "overview"},
		{ID: "brief", Title: "Brief", Path: "docs/product/brief.md", Kind: "brief", Parent: "overview"},
	}
	pass := upkeepPass(t, repo, &asker{reply: `{"answer": "still true", "why": "the code agrees"}`}, documents, Budget{Unlimited: true})
	write := &writer{free: 8, answer: Written{ConversationID: "chat-upkeep", OtherWrong: true, Reason: "the brief still names the old queue", CostUSD: 0.1, CostKnown: true}}
	pass.Writer = write
	found := doccoverage.Contradiction{Lower: "overview", Upper: "brief", LowerPassage: "No queue.", UpperPassage: "Every run is queued.", Commit: head, At: at.Add(-time.Minute)}
	if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "brief", Commit: head, At: found.At, Answer: doccoverage.AnswerUntrue,
		Contradiction: &ContradictionQuestion{Asked: []string{"overview"}, Found: []doccoverage.Contradiction{found}}}); err != nil {
		t.Fatal(err)
	}

	if _, err := pass.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(write.asked) != 1 || write.asked[0].Document.ID != "overview" {
		t.Fatalf("wrote %+v; want one turn, on the overview", write.asked)
	}
	standings := standingOf(t, repo, head, documents, pass)
	if brief, listed := standings["brief"]; listed && len(brief.Contradictions) > 0 {
		t.Fatalf("brief stands %+v; want no contradiction moved onto a product document", brief)
	}
	if overview := standings["overview"]; len(overview.Contradictions) != 1 || overview.State != doccoverage.StateNeedsUpdate {
		t.Fatalf("overview stands %+v; want the contradiction left on it", overview)
	}
	checks, err := pass.Record.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range checks[1:] {
		if check.Contradiction != nil {
			t.Fatalf("recorded %+v; want no line moving the contradiction", check)
		}
	}
	latest, err := pass.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	if got := latest["overview"]; got.Answer != doccoverage.AnswerUntrue || !strings.Contains(got.Reason, "product document") || !strings.Contains(got.Reason, "left for the architect") {
		t.Fatalf("overview's latest turn = %+v; want it left for the architect, saying why", got)
	}
	if _, err := pass.Run(context.Background()); err != nil || len(write.asked) != 1 {
		t.Fatalf("second pass: %v, wrote %d; want no turn taken again", err, len(write.asked))
	}
}

// A contradiction that marks an invariant, whether the question after a
// landing placed it there or an upkeep turn moved it there, stands until the
// invariant's own latest revision, as for any other document.
func TestAContradictionMarkingAnInvariantEndsWhenTheInvariantIsRevised(t *testing.T) {
	t.Parallel()

	// mapped is the document map with the invariant's revisions made at these
	// times, built as every reader builds it.
	mapped := func(revised ...time.Time) []doccoverage.Document {
		lentOnce := invariant.Invariant{ID: "lent-once", Title: "A tool is lent once", Status: invariant.StatusActive, Path: "docs/decisions/invariants/lent-once.md"}
		for _, when := range revised {
			lentOnce.Revisions = append(lentOnce.Revisions, invariant.Revision{Action: invariant.ActionAmended, At: when})
		}
		return doccoverage.Documents(artifact.Set{Artifacts: []artifact.Artifact{{
			ID: "lending", Title: "Lending", Kind: artifact.KindDesign, Status: artifact.StatusActive, Built: artifact.BuiltBuilt, Path: "docs/designs/lending.md",
		}}}, invariant.Set{Active: []invariant.Invariant{lentOnce}})
	}
	created := at.Add(-24 * time.Hour)
	for name, moved := range map[string]bool{"placed on it": false, "moved onto it": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := newRepository(t)
			head := repo.commit(map[string]string{
				"docs/designs/lending.md":                "# Lending\nA tool may be lent twice.\n",
				"docs/decisions/invariants/lent-once.md": "# Lent once\nA tool is lent once.\n",
			})
			documents := mapped(created)
			pass := upkeepPass(t, repo, &asker{reply: `{"answer": "still true", "why": "the code agrees"}`}, documents, Budget{Unlimited: true})
			found := doccoverage.Contradiction{Lower: "lent-once", Upper: "lending", LowerPassage: "A tool is lent once.", UpperPassage: "A tool may be lent twice.", Commit: head, At: at.Add(-time.Minute), Related: doccoverage.RelationLinkedBy}
			if moved {
				found = doccoverage.Contradiction{Lower: "lending", Upper: "lent-once", LowerPassage: "A tool may be lent twice.", UpperPassage: "A tool is lent once.", Commit: head, At: at.Add(-time.Minute), Related: doccoverage.RelationLinks}
			}
			if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "lending", Commit: head, At: found.At, Answer: doccoverage.AnswerUntrue,
				Contradiction: &ContradictionQuestion{Asked: []string{"lent-once"}, Found: []doccoverage.Contradiction{found}}}); err != nil {
				t.Fatal(err)
			}
			if moved {
				pass.Writer = &writer{free: 8, answer: Written{ConversationID: "chat-upkeep", OtherWrong: true, Reason: "tools are lent twice now", CostUSD: 0.1, CostKnown: true}}
				if _, err := pass.Run(context.Background()); err != nil {
					t.Fatalf("Run() error = %v", err)
				}
			}
			marked := standingOf(t, repo, head, documents, pass)["lent-once"]
			if marked.State != doccoverage.StateNeedsUpdate || len(marked.Contradictions) != 1 || marked.Contradictions[0].Related != doccoverage.RelationLinkedBy {
				t.Fatalf("lent-once stands %+v; want it at needs update, linked to by lending", marked)
			}
			if after, listed := standingOf(t, repo, head, mapped(created, at.Add(time.Hour)), pass)["lent-once"]; listed {
				t.Fatalf("lent-once stands %+v once revised; want it off the list", after)
			}
		})
	}
}

// Latest carries both ends of the part a check found untrue, so nothing takes
// the first of several sections as the one the finding is about.
func TestLatestCarriesBothEndsOfThePartFoundUntrue(t *testing.T) {
	t.Parallel()

	latest := Latest([]Check{
		{DocumentID: "several", Commit: "abc", Answer: doccoverage.AnswerUntrue, Spent: true, Part: &CheckedPart{Index: 1, Count: 2, First: "A", Last: "D"}},
		{DocumentID: "whole", Commit: "abc", Answer: doccoverage.AnswerUntrue, Spent: true},
	})
	if got := latest["several"]; got.FirstSection != "A" || got.LastSection != "D" {
		t.Errorf("several sections = %+v", got)
	}
	if got := latest["whole"]; got.FirstSection != "" || got.LastSection != "" {
		t.Errorf("a document checked whole = %+v", got)
	}
}
