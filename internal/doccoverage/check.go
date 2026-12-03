package doccoverage

import (
	"context"
	"fmt"
)

// Problem is one thing wrong with a document's header that only the
// repository can show: a covered path the commit being checked does not hold,
// or a last check at a commit that is not on the target branch.
//
// CannotTell marks the one finding that is not a problem with the header: the
// checkout was made without the target branch's history, so a checked_at it
// cannot find there may be on the branch all the same. Such a finding names
// the document and why, and is never a refusal.
type Problem struct {
	ID         string `json:"id"`
	Path       string `json:"path"`
	Reason     string `json:"reason"`
	CannotTell bool   `json:"cannot_tell,omitempty"`
}

func (p Problem) String() string { return p.Path + ": " + p.Reason }

// CheckHeaders reads each document's covered paths and last-checked commit
// against head, the commit being checked, and returns every problem found.
// The header's shape is the artifact contract's to refuse (artifact.Validate);
// this is the half that needs the repository. An invariant's scope is its own
// directory's to judge, so invariants are not checked here.
//
// Where the checkout was made without its whole history, a checked_at it does
// not find on the branch is returned as CannotTell rather than as off the
// branch (docs/designs/design-document-upkeep.md, section 1).
func CheckHeaders(ctx context.Context, git Git, documents []Document, head string) ([]Problem, error) {
	var problems []Problem
	var shallow *bool
	for _, document := range documents {
		if document.Kind == KindInvariant || !document.DescribesCode() {
			continue
		}
		for _, entry := range document.Covers {
			exists, err := git.Exists(ctx, head, entry)
			if err != nil {
				return nil, fmt.Errorf("check %s covers %s: %w", document.ID, entry, err)
			}
			if !exists {
				problems = append(problems, Problem{ID: document.ID, Path: document.Path,
					Reason: fmt.Sprintf("covers %q, and commit %s holds no file or folder there", entry, short(head))})
			}
		}
		if document.CheckedAt == "" {
			continue
		}
		onBranch, err := git.OnBranch(ctx, document.CheckedAt, head)
		if err != nil {
			return nil, fmt.Errorf("check %s checked_at: %w", document.ID, err)
		}
		if onBranch {
			continue
		}
		if shallow == nil {
			cut, err := git.Shallow(ctx)
			if err != nil {
				return nil, fmt.Errorf("read whether this checkout holds its whole history: %w", err)
			}
			shallow = &cut
		}
		if *shallow {
			problems = append(problems, Problem{ID: document.ID, Path: document.Path, CannotTell: true,
				Reason: fmt.Sprintf("cannot tell whether checked_at %s is on the target branch, because this checkout was made without the branch's history; fetch the whole history (git fetch --unshallow) and check again", document.CheckedAt)})
			continue
		}
		problems = append(problems, Problem{ID: document.ID, Path: document.Path,
			Reason: fmt.Sprintf("checked_at %s is not a commit on the target branch that %s descends from", document.CheckedAt, short(head))})
	}
	return problems, nil
}
