package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// heldWrite asks about a document's publishing run as the scheduler does, and
// returns the decision, which is kept in the record of what was not started.
func (b *epicBench) heldWrite(id, write string, confirmed time.Time) maystart.Decision {
	b.t.Helper()
	return maystart.Ask(b.stateRoot, "yoyodyne", maystart.DocumentRun(maystart.PublishDocument, "yoyodyne-loose").Of(maystart.Document{
		ID: id, Title: "Notes " + id, WriteID: write, ConfirmedAt: confirmed, Owner: domain.RoleArchitect,
	}), time.Now())
}

// scopeBytes is the record of named epics as its file holds it, which a build
// from before answers existed reads.
func (b *epicBench) scopeBytes() []byte {
	b.t.Helper()
	content, err := os.ReadFile(filepath.Join(home.ProductDirectory(b.stateRoot, "yoyodyne"), "epic-scope.json"))
	if err != nil {
		b.t.Fatal(err)
	}
	return content
}

func (b *epicBench) refusedDocuments() map[string]string {
	b.t.Helper()
	refusals, err := maystart.ReadRefusals(b.stateRoot, "yoyodyne")
	if err != nil {
		b.t.Fatal(err)
	}
	writes := map[string]string{}
	for _, entry := range refusals.Documents {
		writes[entry.DocumentID] = entry.WriteID
	}
	return writes
}

// Letting one document kept waiting land lifts epic mode's hold for that one
// write: its publishing run may start, with nothing reserved in an epic it does
// not serve, while the other documents kept waiting, the epics and epic mode
// stay as they were. Every check reads the records from disk afresh, as the
// harness does after a restart, and a second answer is refused naming the
// first.
func TestLandingOneDocumentLiftsTheHoldForThatWriteAlone(t *testing.T) {
	bench := newEpicBench(t)
	bench.does("start", "yoyodyne-a")
	confirmed := time.Now().Add(-24 * time.Hour)
	for _, id := range []string{"d-one", "d-two", "d-three"} {
		if decision := bench.heldWrite(id, "document-"+id+".1", confirmed); decision.MayStart() {
			t.Fatalf("%s may start before any answer: %+v", id, decision)
		}
	}
	scope := bench.scopeBytes()
	if _, _, code := bench.run("keep", "d-three"); code != 0 {
		t.Fatal("keep d-three was refused")
	}
	if !bytes.Equal(bench.scopeBytes(), scope) {
		t.Fatal("a keep answer changed the record of named epics")
	}
	before := bench.record()

	stdout := bench.does("land", "d-one", "--words", "it is fine as it is")
	if !bytes.Equal(bench.scopeBytes(), scope) {
		t.Fatal("a land answer changed the record of named epics")
	}
	says(t, stdout, "document d-one (Notes d-one, document-d-one.1) may land now", "epic mode stays on for everything else")

	after := bench.record()
	if !after.On() || !reflect.DeepEqual(after.Epics, before.Epics) {
		t.Fatalf("landing one document changed epic mode or the epics: %+v", after)
	}
	answer, answered := after.DocumentAnswerFor(epicscope.DocumentWrite{DocumentID: "d-one", WriteID: "document-d-one.1"})
	if !answered || answer.Choice != epicscope.DocumentLand || answer.By != epicscope.AnsweredBy || answer.From != viaCommandLine || answer.At.IsZero() || answer.Words != "it is fine as it is" {
		t.Fatalf("the answer recorded is %+v", answer)
	}
	if refused := bench.refusedDocuments(); refused["d-one"] != "" || refused["d-two"] == "" || refused["d-three"] == "" {
		t.Fatalf("after the answer the record of what was not started holds %v, want only the other two documents", refused)
	}
	if decision := bench.heldWrite("d-one", "document-d-one.1", confirmed); !decision.MayStart() {
		t.Fatalf("the document let land may not start: %+v", decision)
	}
	for _, other := range []string{"d-two", "d-three"} {
		if decision := bench.heldWrite(other, "document-"+other+".1", confirmed); decision.MayStart() {
			t.Fatalf("%s may start after another document was let land: %+v", other, decision)
		}
	}
	progress, err := epicprogress.Open(bench.stateRoot, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := progress.ReserveRunOf("run-one", []string{"yoyodyne-loose"}, epicscope.DocumentWrite{DocumentID: "d-one", WriteID: "document-d-one.1"}, false); err != nil {
		t.Fatalf("the run of the document let land could not reserve its start: %v", err)
	}
	if _, err := progress.ReserveRunOf("run-two", []string{"yoyodyne-loose"}, epicscope.DocumentWrite{DocumentID: "d-two", WriteID: "document-d-two.1"}, false); err == nil {
		t.Fatal("the run of a document still kept waiting reserved its start")
	}
	// The start is recorded in the record of answers when the run's start is
	// reserved, once: a second reservation, as after a restart between the two,
	// keeps the first start and adds nothing.
	landed := epicscope.DocumentWrite{DocumentID: "d-one", WriteID: "document-d-one.1"}
	if started, _ := bench.record().DocumentAnswerFor(landed); started.Started == nil || started.Started.RunID != "run-one" {
		t.Fatalf("after its run was reserved, the answer reads started %+v, want run-one", started.Started)
	}
	answersPath := filepath.Join(home.ProductDirectory(bench.stateRoot, "yoyodyne"), "epic-scope-document-answers.jsonl")
	lines, err := os.ReadFile(answersPath)
	if err != nil {
		t.Fatal(err)
	}
	again, err := epicprogress.Open(bench.stateRoot, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := again.ReserveRunOf("run-one-again", []string{"yoyodyne-loose"}, landed, false); err != nil {
		t.Fatalf("reserving the landed document's run again was refused: %v", err)
	}
	if after, err := os.ReadFile(answersPath); err != nil || !bytes.Equal(after, lines) {
		t.Fatalf("a second reservation changed the record of answers (%v):\n%s", err, after)
	}
	if started, _ := bench.record().DocumentAnswerFor(landed); started.Started == nil || started.Started.RunID != "run-one" {
		t.Fatalf("after a second reservation the answer reads started %+v, want run-one", started.Started)
	}
	if !bytes.Equal(bench.scopeBytes(), scope) {
		t.Fatal("recording the start changed the record of named epics")
	}

	// A newer write of the same document is not covered by the answer.
	if decision := bench.heldWrite("d-one", "document-d-one.2", confirmed.Add(time.Hour)); decision.MayStart() {
		t.Fatalf("a newer write of the document let land may start: %+v", decision)
	}
	bench.refuses([]string{"keep", "d-two-unknown"}, "document d-two-unknown is not kept waiting for the epics")
	bench.refuses([]string{"land", "d-three"}, "document d-three (document-d-three.1) was already answered: keep it until epic mode ends, by the operator from the command line", "a second answer is refused")

	list := bench.does("list")
	says(t, list, "your answers about documents kept waiting for the epics:", "d-one (document-d-one.1): let it land now, by the operator from the command line at ",
		"d-three (document-d-three.1): keep it until epic mode ends")
}

// Keeping a document takes it off the operator's waiting-on-you line: status
// says it is kept by his answer and names nobody to act, and after a restart it
// still does and he is asked nothing more.
func TestKeepingADocumentTakesItOffTheOperatorsLine(t *testing.T) {
	bench := newEpicBench(t)
	bench.does("start", "yoyodyne-a")
	bench.heldWrite("d-kept", "document-7.1", time.Now().Add(-24*time.Hour))
	key := maystart.DocumentKey{DocumentID: "d-kept", WriteID: "document-7.1"}
	if err := maystart.DocumentsWoken(bench.stateRoot, "yoyodyne", "pass-1", []maystart.DocumentKey{key}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := maystart.DocumentPassEnded(bench.stateRoot, "yoyodyne", "pass-1", time.Now()); err != nil {
		t.Fatal(err)
	}
	held := func() readmodel.HeldDocument {
		t.Helper()
		documents, err := readmodel.ReadHeldDocuments(bench.stateRoot, "yoyodyne")
		if err != nil || len(documents) != 1 {
			t.Fatalf("ReadHeldDocuments = %+v, %v; want the one document", documents, err)
		}
		return documents[0]
	}
	waiting := held()
	if !waiting.Answer.Owner.IsOperator() || !strings.Contains(waiting.Line, "waiting on you: say whether to let it land now or keep it until epic mode ends: `yoyo epic land d-kept`, or `yoyo epic keep d-kept`") {
		t.Fatalf("before the answer the document reads %q", waiting.Line)
	}

	stdout := bench.does("keep", "d-kept")
	says(t, stdout, "is kept until epic mode ends; you are asked nothing more about it")

	kept := held()
	if kept.Answer.Owner.IsOperator() || kept.Kept == nil || kept.Kept.Choice != epicscope.DocumentKeep {
		t.Fatalf("after keep the document reads %+v", kept)
	}
	if strings.Contains(kept.Line, "waiting on you") || !strings.Contains(kept.Line, "; kept until epic mode ends, by your answer, given by the operator from the command line at ") {
		t.Fatalf("after keep status says %q", kept.Line)
	}
	if decision := bench.heldWrite("d-kept", "document-7.1", time.Now().Add(-24*time.Hour)); decision.MayStart() {
		t.Fatalf("a kept document may start: %+v", decision)
	}
	if again := held(); again.Line != kept.Line || again.Kept == nil {
		t.Fatalf("read again, the kept document reads %+v", again)
	}
	bench.refuses([]string{"keep", "d-kept"}, "was already answered: keep it until epic mode ends", "a second answer is refused")
}

// toldOwners stands in for the conversation store: it records what each role
// was told, and refuses while held says a conversation is mid-turn.
type toldOwners struct {
	held bool
	told map[domain.AgentRole][]string
}

func (o *toldOwners) TellDocumentOwner(role domain.AgentRole, text string) error {
	if o.held {
		return runstate.ErrConversationHeld
	}
	if o.told == nil {
		o.told = map[domain.AgentRole][]string{}
	}
	o.told[role] = append(o.told[role], text)
	return nil
}

// The conversation that wrote a document is told which answer the operator
// gave, once: a telling refused while the conversation is mid-turn is made at
// the next look, the telling is recorded in the record of answers, and a later
// look, as after a restart, tells nothing more.
func TestTheWriterIsToldTheOperatorsAnswerOnce(t *testing.T) {
	bench := newEpicBench(t)
	bench.does("start", "yoyodyne-a")
	bench.heldWrite("d-told", "document-8.1", time.Now().Add(-24*time.Hour))
	bench.heldWrite("d-landed", "document-8.2", time.Now().Add(-24*time.Hour))
	scope := bench.scopeBytes()
	bench.does("keep", "d-told")
	says(t, bench.does("land", "d-landed"), "the architect's conversation is told your answer the next time the harness looks at the named epics")

	owners := &toldOwners{held: true}
	if err := tellAnswers(bench.stateRoot, "yoyodyne", bench.record(), owners, time.Now()); err == nil {
		t.Fatal("telling a conversation mid-turn reported no failure")
	}
	for _, answer := range bench.record().Documents {
		if answer.Told != nil {
			t.Fatalf("a telling that failed was recorded: %+v", answer)
		}
	}
	owners.held = false
	if err := tellAnswers(bench.stateRoot, "yoyodyne", bench.record(), owners, time.Now()); err != nil {
		t.Fatal(err)
	}
	told := owners.told[domain.RoleArchitect]
	if len(told) != 2 {
		t.Fatalf("the architect was told %d times, want once for each answer: %q", len(told), told)
	}
	says(t, told[0], "document d-told (Notes d-told, write document-8.1)", "keep it until epic mode ends", "you may still tie it")
	says(t, told[1], "document d-landed (Notes d-landed, write document-8.2)", "let it land now", "nothing to write again")
	for _, answer := range bench.record().Documents {
		if answer.Told == nil {
			t.Fatalf("a telling that was made is not recorded: %+v", answer)
		}
	}
	if err := tellAnswers(bench.stateRoot, "yoyodyne", bench.record(), owners, time.Now()); err != nil || len(owners.told[domain.RoleArchitect]) != 2 {
		t.Fatalf("a later look told the architect again (%v): %q", err, owners.told[domain.RoleArchitect])
	}
	says(t, bench.does("list"), "the architect was told your answer at ")
	if !bytes.Equal(bench.scopeBytes(), scope) {
		t.Fatal("telling the writer changed the record of named epics")
	}
}

// A document a person's own command asked for, `yoyo document update`, is never
// held by epic mode: its publishing run may start and its start is reserved
// though it serves none of the open epics, while a role's write of the same
// document, unmarked, is still kept waiting and refused its reservation.
func TestAPersonsDocumentIsNotHeldForTheEpics(t *testing.T) {
	bench := newEpicBench(t)
	bench.does("start", "yoyodyne-a")
	scope := bench.scopeBytes()
	start := func(forPerson bool) maystart.Decision {
		return maystart.Ask(bench.stateRoot, "yoyodyne", maystart.DocumentRun(maystart.PublishDocument, "yoyodyne-loose").Of(maystart.Document{
			ID: "d-person", Title: "Notes d-person", WriteID: "document-d-person.1", ConfirmedAt: time.Now(), Owner: domain.RoleArchitect, ForPerson: forPerson,
		}), time.Now())
	}
	if decision := start(false); decision.MayStart() {
		t.Fatalf("a role's write outside the epics may start: %+v", decision)
	}
	if decision := start(true); !decision.MayStart() {
		t.Fatalf("the write a person's command asked for may not start: %+v", decision)
	}
	links := maystart.DocumentRun(maystart.PublishDocument, "yoyodyne-loose").Of(maystart.Document{
		ID: "d-links", Title: "Notes d-links", WriteID: "document-d-links.1", ConfirmedAt: time.Now(), Owner: domain.RoleArchitect, ForChildLinks: true,
	})
	if decision := maystart.Ask(bench.stateRoot, "yoyodyne", links, time.Now()); !decision.MayStart() {
		t.Fatalf("a revision let through for its child links may not start: %+v", decision)
	}
	if refused := bench.refusedDocuments(); refused["d-person"] != "" {
		t.Fatalf("the write a person's command asked for is still kept waiting: %v", refused)
	}
	progress, err := epicprogress.Open(bench.stateRoot, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	write := epicscope.DocumentWrite{DocumentID: "d-person", WriteID: "document-d-person.1"}
	if _, err := progress.ReserveRunOf("run-role", []string{"yoyodyne-loose"}, write, false); err == nil {
		t.Fatal("a role's write outside the epics reserved its start")
	}
	if _, err := progress.ReserveRunOf("run-person", []string{"yoyodyne-loose"}, write, true); err != nil {
		t.Fatalf("the write a person's command asked for could not reserve its start: %v", err)
	}
	if !bytes.Equal(bench.scopeBytes(), scope) {
		t.Fatal("a person's document changed the record of named epics")
	}
	if _, answered := bench.record().DocumentAnswerFor(write); answered {
		t.Fatal("a person's document was recorded as an answer of the operator's")
	}
}
