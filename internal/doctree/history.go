package doctree

// The history rule (docs/designs/documents-pass.md, decision 13): a change may
// add a file under the history folder and never edit or delete one. It is read
// from Git: every file ever added under the folder is compared with what the
// commit that added it put there, so a file that differs at HEAD or is gone
// fails, and so does every such change uncommitted in the checkout. It judges
// what the folder holds rather than each commit, so an edit later put back
// exactly passes: one mistaken commit, once landed by a merge, could never be
// taken out of main's history, and judging commits would fail the check on
// main for every later change.

import (
	"context"
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// History is what the history rule found.
type History struct {
	Edits []doccoverage.FolderEdit `json:"edits,omitempty"`
	// CannotTell says why the committed edits could not be read: a checkout
	// made without the commit that created the folder. Uncommitted edits are
	// still read.
	CannotTell string `json:"cannot_tell,omitempty"`
}

// CheckHistory reads the edits under folder. On a shallow checkout whose
// oldest commit is where the folder first appears, that commit may not be the
// one that created it, so the committed edits cannot be told and the check
// says so rather than passing them as none; the merge queue's checks run with
// the whole history, so they hold the rule on every landing.
func CheckHistory(ctx context.Context, git doccoverage.Git, folder string) (History, error) {
	var history History
	created, parented, err := git.FolderCreated(ctx, folder)
	if err != nil {
		return History{}, fmt.Errorf("read when %s was created: %w", folder, err)
	}
	if created != "" {
		shallow, err := git.Shallow(ctx)
		if err != nil {
			return History{}, fmt.Errorf("read whether this checkout holds its whole history: %w", err)
		}
		if shallow && !parented {
			history.CannotTell = fmt.Sprintf("this checkout was made without its whole history, and lacks the commit that created %s, so whether a commit edited a file there could not be told", folder)
		} else {
			edits, err := git.DriftUnder(ctx, folder)
			if err != nil {
				return History{}, fmt.Errorf("compare the files under %s with what added them: %w", folder, err)
			}
			history.Edits = edits
		}
	}
	uncommitted, err := git.UncommittedEditsUnder(ctx, folder)
	if err != nil {
		return History{}, fmt.Errorf("read the uncommitted changes under %s: %w", folder, err)
	}
	history.Edits = append(history.Edits, uncommitted...)
	return history, nil
}
