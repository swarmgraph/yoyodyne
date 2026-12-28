package chat

// The account a revision carries of what it affects, checked as a role writes
// it (docs/designs/impact-before-work.md, rulings 3, 7 and 8). The harness
// works out what depends on each agreed passage the revision changes, and
// refuses the document back naming whatever the account does not answer for.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// editedDocuments is the part of the document store that says which agreed
// passages a write changes and holds the text what depends on them is read
// from. It is satisfied by artifact.Store.
type editedDocuments interface {
	readmodel.WrittenDocuments
	WriteEdits(domain.AgentRole, artifact.Write) (artifact.WrittenEdits, error)
}

// OverlappedWork is the admitted work a document a role is writing overlaps, by
// the check a role's pass is handed.
type OverlappedWork func(ctx context.Context, write runstate.PendingWrite) ([]readmodel.OverlappedWork, error)

// accountForImpact joins to a revision's account the ones of the proposed
// changes it carries, and refuses the revision where what it then says does not
// answer for everything the revision affects.
func (s *Session) accountForImpact(ctx context.Context, write *artifact.Write) error {
	documents, ok := s.options.Documents.(editedDocuments)
	if !ok || write.Action != artifact.WriteRevise {
		return nil
	}
	id := strings.TrimSpace(write.ID)
	edits, err := documents.WriteEdits(s.state.Role, *write)
	if err != nil {
		return err
	}
	proposed, err := s.carriedAccounts(write.Carries)
	if err != nil {
		return err
	}
	if len(edits.Changed) == 0 && len(proposed) == 0 {
		return nil
	}
	var work []readmodel.OverlappedWork
	if len(edits.Changed) > 0 && s.options.OverlappedWork != nil {
		if work, err = s.options.OverlappedWork(ctx, PendingWrite{Write: *write}.recorded().RecordRevisedPath(edits.Recorded.Path)); err != nil {
			return fmt.Errorf("the admitted work document %s overlaps could not be read, so its account of what it affects could not be checked; write it again: %w", id, err)
		}
	}
	affected, err := readmodel.AffectedByRevision(documents, edits, work)
	if err != nil {
		return fmt.Errorf("what document %s affects could not be worked out: %w", id, err)
	}
	account := edits.Impact
	for _, each := range proposed {
		if account, err = account.Carry(each, affected); err != nil {
			return fmt.Errorf("document %s: %w", id, err)
		}
	}
	problems := account.AnswerProblems(affected)
	if len(proposed) > 0 {
		problems = append(problems, account.WrittenProblems(write.Intent)...)
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("document %s: %w", id, err)
	}
	// A passage the revision adds is kept by its address: its identity holds the
	// revision's number, which moves on where an earlier revision lands first.
	for _, passage := range affected {
		for at := range account.Passages {
			if passage.Added && account.Passages[at].Passage == passage.ID {
				account.Passages[at].Passage = passage.At
			}
		}
	}
	write.Impact = account
	return nil
}

// carriedAccounts is the account of each proposed change named that has one.
func (s *Session) carriedAccounts(carries []string) ([]*artifact.Impact, error) {
	if len(carries) == 0 {
		return nil, nil
	}
	records, err := s.options.Amendments.List()
	if err != nil {
		return nil, fmt.Errorf("read the amendment log for what the carried changes affect: %w", err)
	}
	var accounts []*artifact.Impact
	for _, id := range carries {
		if proposal, found := amendment.Find(records, strings.TrimSpace(id)); found && proposal.Impact != nil {
			accounts = append(accounts, proposal.Impact)
		}
	}
	return accounts, nil
}
