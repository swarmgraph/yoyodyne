package readmodel

// Documents kept waiting for the epics: each confirmed document epic mode keeps
// waiting because it serves none of the open epics, with who has to act next
// (docs/designs/design-document-upkeep.md, section 7, "A document already
// confirmed and kept waiting"). Status prints the list in its epic block, and
// the Design Documents page shows the same list as its own group, both from
// heldDocuments, so the two cannot disagree. The ownership registry says who
// has to act next (ownership.KindHeldDocument).

import (
	"fmt"
	"slices"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// MaxHeldDocumentsListed is how many documents kept waiting status names; past
// it, it gives the count.
const MaxHeldDocumentsListed = 10

// HeldDocument is one confirmed document epic mode keeps waiting because it
// serves none of the open epics.
type HeldDocument struct {
	DocumentID string `json:"document_id"`
	WriteID    string `json:"write_id"`
	Title      string `json:"title"`
	// Writer is the role that wrote it, and empty where an older build kept
	// the entry without one.
	Writer      domain.AgentRole `json:"writer,omitempty"`
	ConfirmedAt time.Time        `json:"confirmed_at,omitzero"`
	// Woken is when the harness started the writer's pass about it, and
	// WriterPassEnded whether that pass has ended.
	Woken           *time.Time `json:"woken,omitempty"`
	WriterPassEnded bool       `json:"writer_pass_ended,omitempty"`
	// Asked is the report that put the one question to the operator, once one
	// has.
	Asked string `json:"asked,omitempty"`
	// Answer is the registry's answer for who has to act next, and Next that
	// answer in the words status and the page print.
	Answer ownership.Answer `json:"answer"`
	Next   string           `json:"next"`
	// Line is the document as status prints it, which the page prints too.
	Line string `json:"says"`
}

// Key names the write of the document that is kept waiting.
func (h HeldDocument) Key() maystart.DocumentKey {
	return maystart.DocumentKey{DocumentID: h.DocumentID, WriteID: h.WriteID}
}

// heldDocuments is each refused document that serves none of the open epics,
// oldest confirmed first. inside says whether a work item is a member of an
// open epic or is one; a document answering one is about to start rather than
// kept waiting, and is left out.
func heldDocuments(refused []maystart.RefusedDocument, inside func(id string) bool) []HeldDocument {
	var held []HeldDocument
	for _, entry := range refused {
		if slices.ContainsFunc(entry.Answers, inside) {
			continue
		}
		document := HeldDocument{
			DocumentID: entry.DocumentID, WriteID: entry.WriteID, Title: entry.Title,
			Writer: entry.Owner, ConfirmedAt: entry.ConfirmedAt,
		}
		if entry.Woken != nil {
			woken := entry.Woken.At
			document.Woken = &woken
			document.WriterPassEnded = entry.Woken.Ended != nil
		}
		if entry.Asked != nil {
			document.Asked = entry.Asked.Report
		}
		document.Answer = ownership.Resolve(ownership.KindHeldDocument, ownership.Record{Role: entry.Owner, WriterPassEnded: document.WriterPassEnded})
		document.Next = nextSaid(document.Answer)
		document.Line = document.says()
		held = append(held, document)
	}
	slices.SortStableFunc(held, func(a, b HeldDocument) int {
		if c := a.ConfirmedAt.Compare(b.ConfirmedAt); c != 0 {
			return c
		}
		return compareStrings(a.DocumentID, b.DocumentID)
	})
	return held
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// nextSaid is who has to act next, as a line a person reads.
func nextSaid(answer ownership.Answer) string {
	if answer.Owner.IsOperator() {
		return "waiting on you: " + answer.Remedy
	}
	role := domain.AgentRole(answer.Owner)
	if role.Valid() {
		return fmt.Sprintf("waiting on the %s, to %s", role.Title(), answer.Remedy)
	}
	return fmt.Sprintf("waiting on %s, to %s", answer.Owner, answer.Remedy)
}

// says is the document as status prints it: its title, who wrote it, the day
// it was confirmed, and who has to act next.
func (h HeldDocument) says() string {
	title := singleLine(h.Title, maxCitedTitleBytes)
	if title == "" {
		title = "a document with no title recorded"
	}
	writer := "a role this record does not name"
	if h.Writer.Valid() {
		writer = "the " + h.Writer.Title()
	}
	confirmed := "on a day this record does not keep"
	if !h.ConfirmedAt.IsZero() {
		confirmed = "on " + h.ConfirmedAt.Local().Format("2006-01-02")
	}
	// The write is left out: status names it once, on the line that says why
	// the document was not started.
	return fmt.Sprintf("%s (%s), written by %s and confirmed %s; %s", title, h.DocumentID, writer, confirmed, h.Next)
}

// renderHeldDocuments is status's line for the documents kept waiting, and the
// documents under it, at most MaxHeldDocumentsListed of them.
func renderHeldDocuments(held []HeldDocument) string {
	if len(held) == 0 {
		return "  Documents kept waiting for the epics: none\n"
	}
	rendered := fmt.Sprintf("  Documents kept waiting for the epics, because each serves none of them: %d\n", len(held))
	listed := min(len(held), MaxHeldDocumentsListed)
	for _, document := range held[:listed] {
		rendered += "    " + document.Line + "\n"
	}
	if further := len(held) - listed; further > 0 {
		rendered += fmt.Sprintf("    and %s not named here\n", count(further, "more document"))
	}
	return rendered
}

// ReadHeldDocuments is the documents kept waiting for the epics, read from the
// record of named epics, their progress, and the record of what epic mode did
// not start, as status's epic block reads them. Epic mode off keeps none.
func ReadHeldDocuments(stateRoot string, product domain.ProductID) ([]HeldDocument, error) {
	record, err := epicscope.Read(stateRoot, product)
	if err != nil || !record.On() {
		return nil, err
	}
	view, err := epicprogress.Read(stateRoot, product, record)
	if err != nil {
		return nil, err
	}
	refusals, err := maystart.ReadRefusals(stateRoot, product)
	if err != nil {
		return nil, err
	}
	facts := epicFacts{record: record, view: view}
	return heldDocuments(refusals.Documents, facts.servesAnEpic), nil
}

// servesAnEpic is whether a work item a document answers is a member of an
// open epic or is one.
func (f epicFacts) servesAnEpic(id string) bool { return f.inside(id) || f.isOpenEpic(id) }
