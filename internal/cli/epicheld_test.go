package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The pass a held document's event starts is recorded on the document, and so
// is its end; then the operator is asked one question, which neither a second
// pull nor a restart files again.
func TestADocumentKeptWaitingIsPutToTheOperatorOnceAfterItsWritersPass(t *testing.T) {
	t.Parallel()
	stateRoot := t.TempDir()
	product := domain.ProductID("held-product")
	operator, err := epicscope.ForOperator(stateRoot, product)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := operator.Start(epicscope.Naming{Epic: "yoyodyne-ep", Members: []string{"yoyodyne-ep.1"}, From: "terminal"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	confirmed := time.Now().Add(-48 * time.Hour)
	if decision := maystart.Ask(stateRoot, product, maystart.DocumentRun(maystart.PublishDocument).Of(maystart.Document{
		ID: "a-design", Title: "A design", WriteID: "document-1.1", ConfirmedAt: confirmed, Owner: domain.RoleArchitect,
	}), time.Now()); decision.MayStart() {
		t.Fatal("a document answering nothing may start in epic mode")
	}
	reports, err := runstate.NewReportStore(stateRoot, product)
	if err != nil {
		t.Fatal(err)
	}
	wakes := epicWakes{parts: components{config: config.Config{Product: config.Product{ID: product, RepositoryID: "held-repository"}}, stateRoot: stateRoot, reports: reports}}
	held := func() readmodel.HeldDocument {
		t.Helper()
		listed, err := readmodel.ReadHeldDocuments(stateRoot, product)
		if err != nil || len(listed) != 1 {
			t.Fatalf("ReadHeldDocuments = %+v, %v; want the one document", listed, err)
		}
		return listed[0]
	}
	ask := func(wakes epicWakes) []report.Report {
		t.Helper()
		filed, err := reports.List()
		if err != nil {
			t.Fatal(err)
		}
		if err := wakes.askHeldDocuments([]readmodel.HeldDocument{held()}, filed); err != nil {
			t.Fatal(err)
		}
		if filed, err = reports.List(); err != nil {
			t.Fatal(err)
		}
		return filed
	}

	// Before its writer's pass ends, nothing is asked.
	if filed := ask(wakes); len(filed) != 0 {
		t.Fatalf("before any wake, %d questions were filed", len(filed))
	}
	event := epicwake.Kept{Event: epicwake.Event{Key: epicwake.HeldDocumentEvent + "a-design:document-1.1", Role: domain.RoleArchitect, Says: "kept waiting"}, Seen: time.Now()}
	if err := wakes.Woken(domain.RoleArchitect, "pass-1", []epicwake.Kept{event}); err != nil {
		t.Fatal(err)
	}
	if document := held(); document.Woken == nil || document.WriterPassEnded || document.Answer.Owner != "architect" {
		t.Fatalf("after the wake the document reads %+v, want it woken and still the architect's", document)
	}
	if filed := ask(wakes); len(filed) != 0 {
		t.Fatalf("while the writer's pass runs, %d questions were filed", len(filed))
	}
	if err := wakes.Ended("pass-1", orchestrator.Fired{}); err != nil {
		t.Fatal(err)
	}
	filed := ask(wakes)
	if len(filed) != 1 {
		t.Fatalf("after the writer's pass, %d questions were filed, want one", len(filed))
	}
	question := filed[0]
	if !strings.HasPrefix(question.RunID, report.HeldDocumentQuestionRun) || question.For != domain.RoleProductManager || question.Role != report.HarnessReporter {
		t.Fatalf("the question is %+v", question)
	}
	for _, want := range []string{"for the reason own-hold: ", "A design (a-design, document-1.1), written by the architect and confirmed on " + confirmed.Local().Format("2006-01-02"), "serves none of the open epics", "land now", "until epic mode ends",
		"To let it land now, run `yoyo epic land a-design`; to keep it until epic mode ends, run `yoyo epic keep a-design`."} {
		if !strings.Contains(question.Message, want) {
			t.Errorf("the question does not say %q: %s", want, question.Message)
		}
	}
	if document := held(); document.Asked != question.ID || !document.Answer.Owner.IsOperator() {
		t.Fatalf("after the question the document reads %+v", document)
	}

	// A second pull, and a restart's fresh reading, file nothing more.
	if filed = ask(wakes); len(filed) != 1 {
		t.Fatalf("a second pull filed %d questions in all, want one", len(filed))
	}
	restarted := epicWakes{parts: components{config: wakes.parts.config, stateRoot: stateRoot, reports: reports}}
	if filed = ask(restarted); len(filed) != 1 {
		t.Fatalf("after a restart %d questions were filed in all, want one", len(filed))
	}
	if err := restarted.Woken(domain.RoleArchitect, "pass-2", []epicwake.Kept{event}); err != nil {
		t.Fatal(err)
	}
	if document := held(); document.Woken == nil || !document.WriterPassEnded {
		t.Fatalf("a second wake replaced the first: %+v", document)
	}
}

func TestHeldDocumentKeyReadsTheDocumentAndTheWrite(t *testing.T) {
	t.Parallel()
	for key, want := range map[string]maystart.DocumentKey{
		"held-document:a-design:document-1.1": {DocumentID: "a-design", WriteID: "document-1.1"},
		"held-document:a:b:document-2.3":      {DocumentID: "a:b", WriteID: "document-2.3"},
	} {
		if got, ok := heldDocumentKey(key); !ok || got != want {
			t.Errorf("heldDocumentKey(%q) = %+v, %v; want %+v", key, got, ok, want)
		}
	}
	for _, key := range []string{"report:report-1", "held-document:", "held-document:a-design", "held-document:a-design:"} {
		if _, ok := heldDocumentKey(key); ok {
			t.Errorf("heldDocumentKey(%q) read a document", key)
		}
	}
}
