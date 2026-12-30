package cli

// The claims `yoyo reconcile` leaves as they are.
//
// The sweep settles runs that owe a step. An item the tracker holds as claimed
// whose last run ended — cancelled when its process was stopped, above all —
// owes none, so the sweep passes it by, and it said nothing about it: the item
// stayed claimed with nothing working on it and no line anywhere naming it. So
// the sweep says each one it left, and why, in the words `yoyo status` uses
// for the same items (readmodel.ClaimsWithNoRun).

import (
	"context"
	"fmt"
	"io"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// claimsLeftAlone is every claimed item no run in flight carries, read after
// the sweep has settled what it settles. A reading that fails is said and
// fails nothing else.
func claimsLeftAlone(ctx context.Context, parts components) ([]readmodel.ClaimedNoRun, string) {
	if parts.store == nil {
		return nil, ""
	}
	claimed, err := parts.tracker().List(ctx, backlog.StatusClaimed)
	if err != nil {
		return nil, fmt.Sprintf("the claimed items could not be read to say which this sweep left with no run working on them: %v", err)
	}
	if len(claimed) == 0 {
		return nil, ""
	}
	incomplete, err := parts.store.Incomplete()
	if err != nil {
		return nil, fmt.Sprintf("the runs in flight could not be read to say which claimed items this sweep left with no run working on them: %v", err)
	}
	carried := make(map[string]bool, len(incomplete))
	for _, run := range incomplete {
		carried[run.WorkItemID] = true
	}
	return readmodel.ClaimsWithNoRun(claimed, carried, parts.store)
}

// printClaimsLeftAlone says each claim the sweep left as it is, and why.
func printClaimsLeftAlone(stdout, stderr io.Writer, left []readmodel.ClaimedNoRun, problem string) {
	for _, claim := range left {
		named := claim.WorkItemID
		if claim.Title != "" {
			named += " (" + claim.Title + ")"
		}
		moves := claim.Moves()
		if moves != "" {
			moves = "; " + moves
		}
		fmt.Fprintf(stdout, "left as it is: %s — %s; this sweep settles runs that still owe a step, and no run of this item owes one%s\n", named, claim.Says, moves)
	}
	if problem != "" {
		fmt.Fprintf(stderr, "%s\n", problem)
	}
}
