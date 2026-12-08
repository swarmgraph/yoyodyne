package chat

// The count of documents found contradicting another document in the
// document tree, at the top of every role's turn
// (docs/designs/documents-pass.md, decision 15). It is read afresh each turn
// from the documents in force and the record of document checks, and names
// those covering code; nothing a role does is refused for it.

import (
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
	if line := doccoverage.ContradictionLine(found); line != "" {
		return line + "\n\n"
	}
	return ""
}
