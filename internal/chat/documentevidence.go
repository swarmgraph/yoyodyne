package chat

// What a document write's evidence is checked against beside the document
// itself (docs/designs/verification-made-real.md, ruling 11): the project's
// declared checks, the files Git tracks on the target branch, and the outcomes
// that have left the document's header.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
)

// EvidenceFacts is what the evidence a role names is checked against. It is
// optional, and a conversation without one refuses a write that names a check
// or takes an entry away, since neither could be checked.
type EvidenceFacts interface {
	// DeclaredChecks is every check of main_checks and main_forge_checks, as
	// the configuration writes it now.
	DeclaredChecks() ([]string, error)
	// InTrackedFile says whether a file the target branch holds contains the
	// text.
	InTrackedFile(ctx context.Context, text string) (bool, error)
	// AlreadyTrueNames is the evidence entries the passage's newest outcome
	// names where it is already-true, and none otherwise, read from the
	// document's history on the target branch.
	AlreadyTrueNames(ctx context.Context, document artifact.Artifact, path, commit, passage string) ([]string, error)
}

// refuseUnfoundEvidence refuses each entry that names a check the project does
// not declare or a test in no tracked file, and each removal of one an
// already-true outcome still names.
func (s *Session) refuseUnfoundEvidence(ctx context.Context, writes []artifact.Write) error {
	var problems []error
	for _, write := range writes {
		id := strings.TrimSpace(write.ID)
		for _, problem := range s.unfoundEvidence(ctx, write) {
			problems = append(problems, fmt.Errorf("document %s: %w", id, problem))
		}
		if err := s.refuseHeldRemovals(ctx, write); err != nil {
			problems = append(problems, fmt.Errorf("document %s: %w", id, err))
		}
	}
	return errors.Join(problems...)
}

func (s *Session) unfoundEvidence(ctx context.Context, write artifact.Write) []error {
	var problems []error
	var declared []string
	read := false
	for _, change := range write.Evidence {
		if change.Remove || change.Kind != artifact.EvidenceCheck {
			continue
		}
		if s.options.Evidence == nil {
			return []error{errors.New("nothing is wired to this conversation to read the project's declared checks, so evidence naming a check could not be checked")}
		}
		if !read {
			var err error
			if declared, err = s.options.Evidence.DeclaredChecks(); err != nil {
				return []error{fmt.Errorf("the project's declared checks could not be read, so its evidence could not be checked; write it again: %w", err)}
			}
			read = true
		}
		name, check, test := strings.TrimSpace(change.Name), strings.TrimSpace(change.Names), strings.TrimSpace(change.Test)
		if !slices.Contains(declared, check) {
			known := "it declares none"
			if len(declared) > 0 {
				known = "it declares " + strings.Join(declared, ", ")
			}
			problems = append(problems, fmt.Errorf("evidence %q names the check %q, which the project's configuration does not declare for its main branch; %s", name, check, known))
		}
		if test == "" {
			continue
		}
		found, err := s.options.Evidence.InTrackedFile(ctx, test)
		switch {
		case err != nil:
			problems = append(problems, fmt.Errorf("evidence %q names the test %q, and the files on the main branch could not be searched for it; write it again: %w", name, test, err))
		case !found:
			problems = append(problems, fmt.Errorf("evidence %q names the test %q, which appears in no file Git tracks on the main branch", name, test))
		}
	}
	return problems
}

// refuseHeldRemovals refuses taking away an entry the passage's newest outcome
// names, where that outcome has left the header the store reads. A passage the
// revision removes, or gives another outcome, holds nothing.
func (s *Session) refuseHeldRemovals(ctx context.Context, write artifact.Write) error {
	documents, ok := s.options.Documents.(editedDocuments)
	if !ok || write.Action != artifact.WriteRevise || !slices.ContainsFunc(write.Evidence, func(change artifact.EvidenceChange) bool { return change.Remove }) {
		return nil
	}
	if s.options.Evidence == nil || s.options.DocumentLandings == nil {
		return errors.New("nothing is wired to this conversation to read which outcomes name an evidence entry, so none could be removed")
	}
	edits, err := documents.WriteEdits(s.state.Role, write)
	if err != nil {
		return err
	}
	landed, err := s.landedDocument(ctx, write.ID)
	if errors.Is(err, errNotLanded) {
		// Nothing on the target branch holds an outcome to keep.
		return nil
	}
	if err != nil {
		return fmt.Errorf("the outcomes naming the evidence it removes could not be read; write it again: %w", err)
	}
	answered := map[string]bool{}
	for _, entry := range edits.Recorded.Revisions[len(edits.Recorded.Revisions)-1].Outcomes {
		answered[entry.Passage] = entry.Outcome != artifact.OutcomeWordingOnly
	}
	var problems []error
	for _, passage := range edits.Recorded.Passages {
		if answered[passage.ID] {
			continue
		}
		var gone []string
		for _, entry := range landed.document.EvidenceFor(passage.ID) {
			if !slices.ContainsFunc(edits.Recorded.EvidenceFor(passage.ID), func(kept artifact.EvidenceEntry) bool { return kept.Name == entry.Name }) {
				gone = append(gone, entry.Name)
			}
		}
		if len(gone) == 0 {
			continue
		}
		held, err := s.options.Evidence.AlreadyTrueNames(ctx, landed.document, landed.path, landed.commit, passage.ID)
		if err != nil {
			problems = append(problems, fmt.Errorf("the outcomes of passage %s could not be read, so its evidence could not be removed; write it again: %w", passage.ID, err))
			continue
		}
		for _, name := range gone {
			if slices.Contains(held, name) {
				problems = append(problems, fmt.Errorf("evidence removes %q, which the \"already-true\" outcome of passage %s still names", name, passage.ID))
			}
		}
	}
	return errors.Join(problems...)
}

// evidenceSaid is one evidence entry a write adds or removes, as its card says
// it.
func evidenceSaid(change artifact.EvidenceChange) string {
	if change.Remove {
		return fmt.Sprintf("evidence removed: %s", change.Name)
	}
	said := fmt.Sprintf("evidence added for passage %s: %s, a %s of %s", change.Passage, change.Name, change.Kind, change.Names)
	switch change.Kind {
	case artifact.EvidenceCheck:
		said = fmt.Sprintf("evidence added for passage %s: %s, the check %s", change.Passage, change.Name, change.Names)
	case artifact.EvidenceOutside:
		return fmt.Sprintf("evidence added for passage %s: %s, something outside the repository, %s, read by the %s", change.Passage, change.Name, change.Names, change.Reader.Title())
	}
	if change.Test != "" {
		said += ", for the test " + change.Test
	}
	return said
}
