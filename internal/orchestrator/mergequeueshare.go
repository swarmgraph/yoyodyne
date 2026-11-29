package orchestrator

// Which waiting code entries share a merge queue candidate with the entry the
// order chose: "Which entries share a code candidate" in
// docs/designs/landing-code-changes-together.md.
//
// The order chooses the first entry exactly as it always has (pick). Where that
// entry is code that may share, further waiting code entries are added in the
// order the same rules would choose them next (MergeQueueChoice.Order), until
// the candidate holds execution.merge_queue_code_batch entries. Each entry
// passed over waits for a later candidate, and the choice names it with the
// reason; passing over never moves the first entry. With the setting at 1 no
// other entry is considered, and the choice is exactly the one made before the
// setting existed.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// candidateSizer renders what a change makes against its base as one bounded
// change for its reviewer. It is satisfied by
// gitworktree.Manager.CandidateChanges.
type candidateSizer = func(ctx context.Context, base, candidate string, limits gitworktree.DiffLimits) (gitworktree.BranchChange, error)

// maxSharedFilesNamed is how many of the files an entry shares with the
// candidate its reason names; the rest are counted.
const maxSharedFilesNamed = 3

// codeBatch is the most code entries one candidate carries.
func (o queueOrder) codeBatch() int {
	if o.pipeline == nil {
		return 1
	}
	return o.pipeline.Config.Execution.MergeQueueCodeBatchInForce()
}

// share is the further entries chosen to share first's candidate, in the order
// they were chosen, and each waiting entry passed over with the reason. order
// is every waiting entry's id in the order the rules take them, ranked holds
// what the order read of each, and blocked the entries whose work item depends
// on the item of another entry that has not landed.
//
// The first entry goes alone where it is a document, whose candidate is a
// document candidate; where it is already being checked or reviewed, whose
// candidate is built; where it is a code entry brought up to date after a
// conflict, which takes the next candidate alone; and where its files or its
// size cannot be read, since nothing could then be kept apart from it.
func (o queueOrder) share(ctx context.Context, first rankedEntry, rule string, ranked []rankedEntry, order []string, blocked map[string]bool) ([]runstate.MergeQueueEntry, []runstate.MergeQueueNotSharedWith) {
	limit := o.codeBatch()
	if limit <= 1 || o.sizes == nil || first.document || !first.pathsRead || first.inProgress ||
		rule == MergeQueueRuleInProgress || rule == MergeQueueRuleReturned || !first.returnedAt.IsZero() {
		return nil, nil
	}
	limits := o.pipeline.reviewDiffLimits()
	bound := limits.WithDefaults().MaxTotalBytes
	size, err := o.changeSize(ctx, first, limits)
	if err != nil {
		return nil, nil
	}
	byID := make(map[string]rankedEntry, len(ranked))
	for _, r := range ranked {
		byID[r.entry.EntryID] = r
	}
	files := map[string]bool{}
	for _, path := range first.paths {
		files[path] = true
	}
	urgent := first.readable && first.priority == 0
	var shared []runstate.MergeQueueEntry
	var passed []runstate.MergeQueueNotSharedWith
	for _, id := range order {
		if len(shared)+1 >= limit {
			break
		}
		r, known := byID[id]
		if !known || id == first.entry.EntryID {
			continue
		}
		reason := ""
		switch {
		case r.document:
			reason = "it is a document, and documents land in candidates of their own"
		case r.inProgress:
			reason = "its own candidate is already being checked or reviewed"
		case !r.returnedAt.IsZero():
			reason = "it is code brought up to date after a conflict, which takes a candidate alone"
		case r.split != nil:
			reason = "it is in a part of a code candidate that failed and was split, and a part takes only the entries already in it"
		case o.heldFor != nil && o.heldFor(r.entry) != "":
			reason = fmt.Sprintf("it is held for the returned change %s", o.heldFor(r.entry))
		case !r.pathsRead:
			reason = "its files could not be read"
		case urgent && !(r.readable && r.priority == 0):
			reason = "the first entry is priority 0 code, and other code does not share its candidate"
		case blocked[id]:
			reason = "its work item depends on the work item of an entry not yet landed"
		}
		if reason == "" {
			if common := sharedFiles(r.paths, files); len(common) > 0 {
				reason = "it changes " + nameFiles(common) + ", which an entry already in the candidate changes"
			}
		}
		var added int
		if reason == "" {
			added, err = o.changeSize(ctx, r, limits)
			switch {
			case errors.Is(err, errOverReviewLimit):
				reason = fmt.Sprintf("its change alone is past the reviewer's limit of %d bytes on a change", bound)
			case err != nil:
				reason = fmt.Sprintf("its size against the reviewer's limit on a change could not be measured: %v", err)
			case size+added > bound:
				reason = fmt.Sprintf("adding its %d bytes to the candidate's %d would take the candidate past the reviewer's limit of %d bytes on a change", added, size, bound)
			}
		}
		if reason != "" {
			passed = append(passed, runstate.MergeQueueNotSharedWith{EntryID: id, Reason: reason})
			continue
		}
		shared = append(shared, r.entry)
		size += added
		for _, path := range r.paths {
			files[path] = true
		}
	}
	return shared, passed
}

// errOverReviewLimit is a change that alone renders past the reviewer's limits.
var errOverReviewLimit = errors.New("the change is past the reviewer's limits")

// changeSize is how many bytes of the reviewer's copy the entry's change takes
// against the base its run recorded. The entries of one candidate change no
// file in common, so the candidate's copy is the entries' copies together, and
// its size is theirs added up.
func (o queueOrder) changeSize(ctx context.Context, r rankedEntry, limits gitworktree.DiffLimits) (int, error) {
	if r.base == "" || r.entry.Head() == "" {
		return 0, errors.New("the change's base or head is not recorded")
	}
	change, err := o.sizes(ctx, r.base, r.entry.Head(), limits)
	if err != nil {
		return 0, err
	}
	if len(change.Changes.OverReviewBound()) > 0 {
		return 0, errOverReviewLimit
	}
	return len(change.Changes.Patch), nil
}

// sharedFiles is each of paths already in files, in the order paths gives them.
func sharedFiles(paths []string, files map[string]bool) []string {
	var common []string
	for _, path := range paths {
		if files[path] {
			common = append(common, path)
		}
	}
	return common
}

// nameFiles names the first few files and counts the rest.
func nameFiles(files []string) string {
	named := files
	if len(named) > maxSharedFilesNamed {
		named = named[:maxSharedFilesNamed]
	}
	text := strings.Join(named, ", ")
	if rest := len(files) - len(named); rest > 0 {
		text += fmt.Sprintf(" and %d more", rest)
	}
	return text
}

// sharing says in ordinary words which entries share the chosen entry's
// candidate and which were passed over and why, and nothing where no other
// entry was considered. The worker builds one candidate of the chosen entry and
// those that share it, checked, reviewed and landed together
// (MergeQueueWorker.build).
func (c MergeQueueChoice) sharing() string {
	if len(c.SharedWith) == 0 && len(c.NotShared) == 0 {
		return ""
	}
	why := ""
	if n := len(c.SharedWith); n > 0 {
		ids := make([]string, 0, n)
		for _, entry := range c.SharedWith {
			ids = append(ids, entry.EntryID)
		}
		noun := "entries"
		if n == 1 {
			noun = "entry"
		}
		why += fmt.Sprintf("; %d further code %s (%s) share its candidate, which is built, checked, reviewed and landed with all of them together", n, noun, strings.Join(ids, ", "))
	} else {
		why += "; no other waiting entry could share its candidate"
	}
	if len(c.NotShared) > 0 {
		reasons := make([]string, 0, len(c.NotShared))
		for _, passed := range c.NotShared {
			reasons = append(reasons, passed.EntryID+" because "+passed.Reason)
		}
		why += "; passed over for it, to wait for a later candidate: " + strings.Join(reasons, "; ")
	}
	return why
}
