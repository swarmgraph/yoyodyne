package chat

// The count of documents found contradicting another document in the
// document tree, at the top of every role's turn
// (docs/designs/documents-pass.md, decision 15). It is read afresh each turn
// from the documents in force and the record of document checks, and names
// those covering code; nothing a role does is refused for it.

import (
	"context"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// renderContradictionLine is the line, and nothing where no document is
// contradicted or no reader is wired. A reading that fails says so in one
// line rather than reading as none.
func (s *Session) renderContradictionLine() string {
	if s.options.DocumentContradictions == nil {
		return ""
	}
	found, err := s.options.DocumentContradictions()
	if err != nil {
		return "Which documents contradict another document in the document tree could not be read this turn: " + singleLine(err.Error(), maxTrackerFailureBytes) + "\n\n"
	}
	problem := ""
	if len(found) > 0 {
		problem = s.markHeld(found)
	}
	if line := doccoverage.ContradictionLine(found); line != "" {
		return line + problem + "\n\n"
	}
	return ""
}

// markHeld marks each contradicted document no open epic covers while epic
// mode is on, by the inside test the upkeep pass applies, so the line counts
// those held until epic mode ends (docs/designs/documents-pass.md, decision
// 16). The open epics are read only where some document is contradicted. A
// scope that could not be read marks none and returns a sentence saying so.
func (s *Session) markHeld(found []doccoverage.ContradictedDocument) string {
	if s.options.EpicDocuments == nil {
		return ""
	}
	scope, err := s.options.EpicDocuments.DocumentScope(context.Background(), s.state.Role, true)
	if err != nil {
		return " Which of them are " + doccoverage.HeldLabel + " could not be read: " + singleLine(err.Error(), maxTrackerFailureBytes)
	}
	if !scope.On {
		return ""
	}
	for index := range found {
		_, inside := scope.Inside(found[index].Document.Answers, found[index].Document.Covers)
		found[index].Held = !inside
	}
	return ""
}
