package orchestrator

// Work a role finishes in its own conversation, as a recurring pass sees it
// (docs/designs/finished-conversation-work.md).
//
// A pass's account may say, in a "left" entry carrying "waits_on":"close",
// that the role finished an item and only the Lead Product Manager's closing
// it is left. Each such entry is carried out by the same act the "finished"
// tracker action uses (internal/finishedwork.Record), and an item it records
// is judged taken, so no note saying the pass left it is written on it. An item
// earlier passes kept leaving is recorded before the pass would be sent back to
// it (repeatleave.go), and every other one when the pass ends. While
// the follow-up it writes is open, the role's passes list the item apart from
// their work to take (cli's sweepConversationWork), and the Lead Product
// Manager's passes are handed every such item under a heading of their own.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/finishedwork"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

// RecurringFinishedWork is where finished conversation work is recorded and
// read back for the Lead Product Manager's heading. It is satisfied by the
// harness from the follow-up store and the tracker.
type RecurringFinishedWork interface {
	// Record records that the role finished the item, for the reason, said in
	// the named pass; a refusal writes nothing and says why.
	Record(ctx context.Context, role domain.AgentRole, item, reason, pass string) error
	// Section is the Lead Product Manager's heading of finished work waiting
	// for her to close, empty where none waits.
	Section(ctx context.Context) (string, error)
}

// passFinishes is what one pass's account has already had recorded, so an item
// recorded before the pass ended is not asked for again when it does, and which
// items it tried and could not record.
type passFinishes struct {
	recorded map[string]bool
	refused  map[string]bool
}

// recordFinish records one item the account says is finished, once in a pass.
// An item the role already recorded finished, as with the "finished" action on
// an earlier turn of the pass, is recorded.
func (t Trigger) recordFinish(ctx context.Context, pass string, role domain.AgentRole, left sweep.Left, finishes *passFinishes) error {
	id := strings.TrimSpace(left.Item)
	if finishes.recorded[id] {
		return nil
	}
	err := errNoFinishedWork
	if t.FinishedWork != nil {
		err = t.FinishedWork.Record(ctx, role, id, left.Reason, pass)
	}
	if err != nil && !errors.Is(err, finishedwork.ErrAlreadyRecorded) {
		if finishes.refused == nil {
			finishes.refused = map[string]bool{}
		}
		finishes.refused[id] = true
		return err
	}
	if finishes.recorded == nil {
		finishes.recorded = map[string]bool{}
	}
	finishes.recorded[id] = true
	return nil
}

var errNoFinishedWork = errors.New("nothing is wired to record finished work")

// recordFinished carries out each "left" entry of the account saying the role
// finished an item, marks each item it recorded taken, and says each that
// could not be recorded as a problem of the pass. An item whose finish was
// refused earlier in the pass, and which the pass then decided or asked about,
// is not asked for again: the later answer stands.
func (t Trigger) recordFinished(ctx context.Context, pass string, role domain.AgentRole, account *sweep.Result, delivered []runstate.DeliveredWork, finishes *passFinishes) ([]runstate.DeliveredWork, []string) {
	if account == nil {
		return delivered, nil
	}
	taken := func(id string) {
		for i := range delivered {
			// One listed apart was finished by an earlier pass, not this one.
			if delivered[i].ID == id && !delivered[i].Apart {
				delivered[i].Taken, delivered[i].Reason = true, ""
			}
		}
	}
	// One recorded while the pass was still running stands whatever a later
	// turn's entry says of the item.
	for id := range finishes.recorded {
		taken(id)
	}
	finished := account.LeftFinished()
	if t.FinishedWork == nil && len(finished) > 0 {
		return delivered, []string{fmt.Sprintf("the account said %d item(s) are finished and wait only to be closed, but %v, so each stands as left", len(finished), errNoFinishedWork)}
	}
	var problems []string
	for _, left := range finished {
		id := strings.TrimSpace(left.Item)
		if _, settled := account.SettledItem(id); settled && finishes.refused[id] {
			continue
		}
		if err := t.recordFinish(ctx, pass, role, left, finishes); err != nil {
			problems = append(problems, fmt.Sprintf("%s was not recorded finished, so its entry counts as an ordinary left entry: %v", id, err))
			continue
		}
		taken(id)
	}
	return delivered, problems
}

// finishedWorkSection is the Lead Product Manager's heading of finished work,
// and the problem where it could not be read.
func (t Trigger) finishedWorkSection(ctx context.Context) (string, string) {
	section, err := t.FinishedWork.Section(ctx)
	if err != nil {
		return "## " + finishedwork.HeadingTitle + "\n\nThe work other roles recorded finished in their own conversations could not be read just now: " + err.Error() + "\n",
			"the work other roles recorded finished could not be read for the Lead Product Manager's heading: " + err.Error()
	}
	return section, ""
}
