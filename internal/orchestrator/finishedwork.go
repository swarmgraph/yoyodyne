package orchestrator

// Work a role finishes in its own conversation, as a recurring pass sees it
// (docs/designs/finished-conversation-work.md).
//
// A pass's account may say, in a "left" entry carrying "waits_on":"close",
// that the role finished an item and only the Lead Product Manager's closing
// it is left. Each such entry is carried out by the same act the "finished"
// tracker action uses (internal/finishedwork.Record), and an item it records
// is judged taken, so no note saying the pass left it is written on it. While
// the follow-up it writes is open, the role's passes list the item apart from
// their work to take (cli's sweepConversationWork), and the Lead Product
// Manager's passes are handed every such item under a heading of their own.

import (
	"context"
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

// recordFinished carries out each "left" entry of the account saying the role
// finished an item, marks each item it recorded taken, and says each that
// could not be recorded as a problem of the pass.
func (t Trigger) recordFinished(ctx context.Context, pass string, role domain.AgentRole, account *sweep.Result, delivered []runstate.DeliveredWork) ([]runstate.DeliveredWork, []string) {
	if account == nil {
		return delivered, nil
	}
	finished := account.LeftFinished()
	if len(finished) == 0 {
		return delivered, nil
	}
	if t.FinishedWork == nil {
		return delivered, []string{fmt.Sprintf("the account said %d item(s) are finished and wait only to be closed, but nothing is wired to record finished work, so each stands as left", len(finished))}
	}
	var problems []string
	for _, left := range finished {
		id := strings.TrimSpace(left.Item)
		if err := t.FinishedWork.Record(ctx, role, id, left.Reason, pass); err != nil {
			problems = append(problems, fmt.Sprintf("%s was not recorded finished, so it stands as left: %v", id, err))
			continue
		}
		for i := range delivered {
			if delivered[i].ID == id {
				delivered[i].Taken, delivered[i].Reason = true, ""
			}
		}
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
