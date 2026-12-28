package chat

// What the harness holds back after stopped runs, read once for a round of
// tracker actions.
//
// The whole reading looks at every stopped run on record, so a round that reads
// or surveys several items makes it once and answers each from it. An act is
// never judged on that answer: a repair reads its own item's hold as it runs
// (repairRecords), and an item the round has acted on is read again on its own.

import (
	"context"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
)

type roundHoldsKey struct{}

// roundHolds is one round's reading. It travels in the round's context rather
// than on the session, so a command typed while the round runs never uses it.
type roundHolds struct {
	read  bool
	holds backlog.Holds
	err   error
	// acted is the items this round has acted on since it began.
	acted map[string]bool
}

func sharingRoundHolds(ctx context.Context) (context.Context, *roundHolds) {
	shared := &roundHolds{acted: map[string]bool{}}
	return context.WithValue(ctx, roundHoldsKey{}, shared), shared
}

// noteAct records the item an action may have changed. A failed action counts,
// since a write can land before the failure.
func (r *roundHolds) noteAct(outcome TrackerOutcome) {
	if outcome.Action.Action == actionRead || outcome.Action.Action == actionSurvey {
		return
	}
	for _, id := range []string{outcome.Action.ID, outcome.WorkItemID} {
		if id = strings.TrimSpace(id); id != "" {
			r.acted[id] = true
		}
	}
}

// roundHolds is the whole reading, made at most once for a round, a reading
// that failed included.
func (s *Session) roundHolds(ctx context.Context) (backlog.Holds, error) {
	shared, sharing := ctx.Value(roundHoldsKey{}).(*roundHolds)
	if !sharing {
		return s.options.Held.HeldForAPerson(ctx)
	}
	if !shared.read {
		shared.holds, shared.err = s.options.Held.HeldForAPerson(ctx)
		shared.read = true
	}
	return shared.holds, shared.err
}

// itemHolds is the holds to answer about one item from: the round's reading,
// or the item's own where the round has acted on it or there is no round.
func (s *Session) itemHolds(ctx context.Context, workItemID string) (backlog.Holds, error) {
	shared, sharing := ctx.Value(roundHoldsKey{}).(*roundHolds)
	if !sharing || shared.acted[strings.TrimSpace(workItemID)] {
		return s.options.Held.ItemHeldForAPerson(ctx, workItemID)
	}
	return s.roundHolds(ctx)
}
