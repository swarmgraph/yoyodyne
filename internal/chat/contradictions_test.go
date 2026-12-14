package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// Every turn opens by counting the documents found contradicting another
// document in the document tree, naming those covering code
// (docs/designs/documents-pass.md, decision 15).
func TestEveryTurnOpensWithTheCountOfContradictedDocuments(t *testing.T) {
	t.Parallel()
	provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "Understood."}}}
	options, _ := documentOptions(t, provider)
	options.DocumentContradictions = func() ([]doccoverage.ContradictedDocument, error) {
		return []doccoverage.ContradictedDocument{
			{Document: doccoverage.Document{ID: "queue-part", Covers: []string{"internal/queue"}}, Contradictions: []doccoverage.Contradiction{{Lower: "queue-part", Upper: "queue"}}},
			{Document: doccoverage.Document{ID: "overview"}, Contradictions: []doccoverage.Contradiction{{Lower: "overview", Upper: "brief"}}},
		}, nil
	}
	session := openTestSession(t, options)
	if _, err := session.Send(context.Background(), "What is due?"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	prompt := provider.requests[0].Prompt
	if !strings.Contains(prompt, "Documents contradicting another document in the document tree: 2") || !strings.Contains(prompt, "Those covering code: queue-part (against queue).") {
		t.Fatalf("the turn did not open with the count:\n%s", prompt)
	}
}

func TestATurnSaysWhenTheContradictionsCouldNotBeRead(t *testing.T) {
	t.Parallel()
	provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "Understood."}}}
	options, _ := documentOptions(t, provider)
	options.DocumentContradictions = func() ([]doccoverage.ContradictedDocument, error) {
		return nil, errors.New("the record is unreadable")
	}
	session := openTestSession(t, options)
	if _, err := session.Send(context.Background(), "What is due?"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if prompt := provider.requests[0].Prompt; !strings.Contains(prompt, "could not be read this turn: the record is unreadable") {
		t.Fatalf("the turn did not say the reading failed:\n%s", prompt)
	}
}

// While epic mode is on, the count names the contradicted documents no open
// epic covers, each held until epic mode ends, apart from the ones the
// document upkeep run revises, and says how one is released
// (docs/designs/documents-pass.md, decision 16).
func TestTheTurnsCountSaysWhichContradictedDocumentsAreHeldUntilEpicModeEnds(t *testing.T) {
	t.Parallel()
	provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "Understood."}}}
	options, _ := documentOptions(t, provider)
	options.EpicDocuments = fixedScope{openEpicScope()}
	options.DocumentContradictions = func() ([]doccoverage.ContradictedDocument, error) {
		return []doccoverage.ContradictedDocument{
			{Document: doccoverage.Document{ID: "maystart-part", Covers: []string{"internal/maystart"}}, Contradictions: []doccoverage.Contradiction{{Lower: "maystart-part", Upper: "overview"}}},
			{Document: doccoverage.Document{ID: "queue-part", Covers: []string{"internal/queue"}}, Contradictions: []doccoverage.Contradiction{{Lower: "queue-part", Upper: "queue"}}},
		}, nil
	}
	session := openTestSession(t, options)
	if _, err := session.Send(context.Background(), "What is due?"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	prompt := provider.requests[0].Prompt
	for _, want := range []string{
		"The document upkeep run revises 1 of them. Those it revises that cover code: maystart-part (against overview).",
		"1 of them is held until epic mode ends and is not revised until then, because no open epic covers it: queue-part (against queue).",
		"`yoyo document update <name>`",
		"an epic covering its code is named or extended",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("the turn's count does not say %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, "maystart-part (against overview); queue-part") {
		t.Fatalf("the turn's count names the held document among the ones the upkeep run revises:\n%s", prompt)
	}
}
