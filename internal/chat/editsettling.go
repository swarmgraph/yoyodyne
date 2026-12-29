package chat

// What a role says became of the edits it makes to agreed passages, and of the
// ones still open (docs/designs/edit-outcomes.md). The store checks the entries
// against the document and records them (internal/artifact/outcomes.go); this
// file checks the work items they name, which only the tracker knows, joins a
// settle to a revision already waiting, and tells the role each turn which of
// its documents' edits have no outcome yet.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// documentSettler is the documents' settle, where no reviewed run carries it
// (artifact.Store.Settle).
type documentSettler interface {
	Settle(role domain.AgentRole, id string, edits []artifact.SettledEdit, reason string, now time.Time) (artifact.Artifact, error)
}

// openEditReader is the part of the store that names the open edits of a
// role's documents.
type openEditReader interface {
	OpenEditsOf(role domain.AgentRole) ([]artifact.OpenDocument, error)
}

// maxOpenEditsSaid bounds the open edits named in one turn.
const maxOpenEditsSaid = 100

// renderOpenEdits is the open edits of the documents this role owns, a line for
// each document, and nothing where none is open or no store can say. A
// reading that fails says so rather than reading as none.
func (s *Session) renderOpenEdits() string {
	reader, ok := s.options.Documents.(openEditReader)
	if !ok {
		return ""
	}
	documents, err := reader.OpenEditsOf(s.state.Role)
	if err != nil {
		return "Which edits to your documents are still open could not be read this turn: " + singleLine(err.Error(), maxTrackerFailureBytes) + "\n\n"
	}
	if len(documents) == 0 {
		return ""
	}
	var said strings.Builder
	said.WriteString("These edits to agreed passages of your documents have no outcome recorded yet. Record what became of each with the \"settle\" action once you know:\n")
	named, left := 0, 0
	for _, document := range documents {
		var edits []string
		for _, edit := range document.Edits {
			if named == maxOpenEditsSaid {
				left++
				continue
			}
			named++
			edits = append(edits, fmt.Sprintf("%s in revision %d, open since %s, which the %s moves next", edit.Passage, edit.Revision, localTime(edit.Opened), edit.Next.Title()))
		}
		if len(edits) > 0 {
			fmt.Fprintf(&said, "- %s: %s\n", document.ID, strings.Join(edits, "; "))
		}
	}
	if left > 0 {
		fmt.Fprintf(&said, "%d more are open and not named here; settling some of these brings them in.\n", left)
	}
	return said.String() + "\n"
}

// outcomeSaid is one outcome as a person reads it.
func outcomeSaid(outcome artifact.Outcome, names string) string {
	if names = strings.TrimSpace(names); names != "" {
		return string(outcome) + ", " + names
	}
	return string(outcome)
}

// namesWorkItem reports whether what stands beside this word is a work item.
func namesWorkItem(outcome artifact.Outcome) bool {
	return outcome == artifact.OutcomeExistingWork || outcome == artifact.OutcomeNewWork
}

// namesWork reports whether any outcome in the write names a work item.
func namesWork(write artifact.Write) bool {
	return slices.ContainsFunc(write.Outcomes, func(entry artifact.PassageOutcome) bool { return namesWorkItem(entry.Outcome) }) ||
		slices.ContainsFunc(write.Settle, func(edit artifact.SettledEdit) bool { return namesWorkItem(edit.Outcome) })
}

// outcomeWorkProblems is what is wrong with the work items a write's outcomes
// name: one the tracker does not hold, one given as new work that was created
// before the edit was made, and one that says it serves other passages of the
// document and not the one edited (passageserving.go). A passage this write
// changes is edited by this write, and an open edit when it was opened.
func (s *Session) outcomeWorkProblems(ctx context.Context, write artifact.Write) []error {
	var problems []error
	read := map[string]beads.WorkItem{}
	identities := s.passageIdentities(write)
	check := func(label, passage string, outcome artifact.Outcome, id string, made time.Time, instead string) {
		id = strings.TrimSpace(id)
		if !namesWorkItem(outcome) {
			return
		}
		item, known := read[id]
		if !known {
			var err error
			if item, err = s.options.Tracker.Show(ctx, id); err != nil {
				problems = append(problems, fmt.Errorf("%s names work item %s, which could not be read: %w", label, id, err))
				return
			}
			read[id] = item
		}
		// The tracker keeps whole seconds, so an item created in the second the
		// edit was made is not before it.
		if outcome == artifact.OutcomeNewWork && !item.CreatedAt.IsZero() && item.CreatedAt.Before(made.Truncate(time.Second)) {
			problems = append(problems, fmt.Errorf("%s names %s as new work, and that item was created at %s, before the edit was made at %s; %s",
				label, id, localTime(item.CreatedAt), localTime(made), instead))
		}
		if err := servesOtherPassages(label, item, strings.TrimSpace(write.ID), passage, identities); err != nil {
			problems = append(problems, err)
		}
	}
	made := write.MadeAt
	if made.IsZero() {
		made = s.options.clock().Now()
	}
	for _, entry := range write.Outcomes {
		check("outcomes for "+strings.TrimSpace(entry.Passage), entry.Passage, entry.Outcome, entry.Names, made,
			`use "existing-work" for work already there, or "open" now and settle the edit once its work is admitted`)
	}
	if len(write.Settle) == 0 {
		return problems
	}
	opened := map[string]time.Time{}
	key := func(revision int, passage string) string {
		return fmt.Sprintf("%d %s", revision, strings.TrimSpace(passage))
	}
	if reader, ok := s.options.Documents.(openEditReader); ok {
		documents, err := reader.OpenEditsOf(s.state.Role)
		if err != nil {
			return append(problems, fmt.Errorf("the open edits of %s could not be read: %w", strings.TrimSpace(write.ID), err))
		}
		for _, document := range documents {
			if document.ID != strings.TrimSpace(write.ID) {
				continue
			}
			for _, edit := range document.Edits {
				opened[key(edit.Revision, edit.Passage)] = edit.Opened
			}
		}
	}
	for _, edit := range write.Settle {
		check(fmt.Sprintf("settle for %s in revision %d", strings.TrimSpace(edit.Passage), edit.Revision), edit.Passage, edit.Outcome, edit.Names,
			opened[key(edit.Revision, edit.Passage)], `use "existing-work" for work that was already there`)
	}
	return problems
}

// joinSettles keeps one waiting revision for each document where a settle and a
// text revision meet, changing writes in place: a settle takes on the revision
// that waits, and a revision takes on the settle entries of the one it
// replaces. Without it whichever came second would replace the first and lose
// what it said. What was joined is kept for the answer to the write.
//
// A joined revision keeps the time its own edits were made (Write.MadeAt), so
// work admitted for one before the settle was written is still newer than it.
//
// Only a revision whose run has not started is joined; one written while a run
// of the document is going waits behind that run as any other does.
func (s *Session) joinSettles(writes []artifact.Write) error {
	s.joinedSettles = map[string]string{}
	var problems []error
	for index := range writes {
		write := &writes[index]
		id := strings.TrimSpace(write.ID)
		if write.Action != artifact.WriteSettle && write.Action != artifact.WriteRevise {
			continue
		}
		for _, replaced := range s.placeRevision(*write).replaces {
			waiting := replaced.pending.Write
			switch {
			case write.Action == artifact.WriteSettle && waiting.Action == artifact.WriteRetire:
				problems = append(problems, fmt.Errorf("document %s waits to be retired as %s, and a settle would take its place; withdraw the retire first if the document is to stay", id, replaced.pending.ID))
			case write.Action == artifact.WriteSettle && (waiting.Action == artifact.WriteRevise || waiting.Action == artifact.WriteSettle):
				joined := waiting
				joined.Settle = mergeSettles(waiting.Settle, write.Settle)
				joined.Answers = mergeAnswers(waiting.Answers, write.Answers)
				if write.Hold != nil {
					joined.Hold = write.Hold
				}
				if reason := strings.TrimSpace(waiting.Reason) + "; " + strings.TrimSpace(write.Reason); len(reason) <= artifact.MaxReasonBytes {
					joined.Reason = reason
				}
				*write = joined
				s.joinedSettles[id] = fmt.Sprintf("Your settle of %s is joined to %s, the revision of it that was waiting, so both land as one revision.\n", id, replaced.pending.ID)
			case write.Action == artifact.WriteRevise && len(waiting.Settle) > 0:
				write.Settle = mergeSettles(waiting.Settle, write.Settle)
				s.joinedSettles[id] = fmt.Sprintf("The outcomes %s settled for open edits of %s were waiting with it, and this revision carries them.\n", replaced.pending.ID, id)
			}
		}
	}
	return errors.Join(problems...)
}

// mergeSettles is the earlier entries and the later ones, where a later entry
// for the same edit takes the earlier one's place.
func mergeSettles(earlier, later []artifact.SettledEdit) []artifact.SettledEdit {
	var merged []artifact.SettledEdit
	for _, edit := range earlier {
		if !slices.ContainsFunc(later, func(other artifact.SettledEdit) bool {
			return other.Revision == edit.Revision && strings.TrimSpace(other.Passage) == strings.TrimSpace(edit.Passage)
		}) {
			merged = append(merged, edit)
		}
	}
	return append(merged, later...)
}

func mergeAnswers(earlier, later []string) []string {
	merged := slices.Clone(earlier)
	for _, id := range later {
		if !slices.Contains(merged, id) {
			merged = append(merged, id)
		}
	}
	return merged
}
