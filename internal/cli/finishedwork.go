package cli

// Finished conversation work, as the recurring passes reach it
// (docs/designs/finished-conversation-work.md): the follow-up store and the
// tracker behind orchestrator.RecurringFinishedWork, and the open follow-ups a
// role's pass reads to list an item it finished apart from its work to take.

import (
	"context"
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/finishedwork"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// finishedWorkTracker is the tracker as finished work reads and writes it.
type finishedWorkTracker interface {
	Show(ctx context.Context, id string) (beads.WorkItem, error)
	Update(ctx context.Context, id string, change beads.WorkItemChange) (beads.WorkItem, error)
	List(ctx context.Context, status string) ([]beads.WorkItem, error)
}

// finishedWorkStore is the follow-up store, opened for each act so a store
// that cannot be opened is said where it is asked for.
type finishedWorkStore func() (*runstate.FollowUpStore, error)

type finishedWork struct {
	tracker   finishedWorkTracker
	followUps finishedWorkStore
	now       func() time.Time
}

func newFinishedWork(parts components) finishedWork {
	return finishedWork{
		tracker:   withTrackerRecords(chatTracker(parts.runner, parts.repository), parts.trackerListings, parts.trackerSlowCalls),
		followUps: parts.store.FollowUps,
		now:       time.Now,
	}
}

func (w finishedWork) Record(ctx context.Context, role domain.AgentRole, item, reason, pass string) error {
	store, err := w.followUps()
	if err != nil {
		return fmt.Errorf("the follow-ups could not be opened, so nothing was written: %w", err)
	}
	_, err = finishedwork.Record(ctx, w.tracker, trackerNotes{tracker: w.tracker}, store, role, item, reason, "in its recurring pass "+pass, w.now())
	return err
}

func (w finishedWork) Section(ctx context.Context) (string, error) {
	store, err := w.followUps()
	if err != nil {
		return "", err
	}
	// The records that could be read come back beside an error naming the ones
	// that could not.
	kept, unread := store.List()
	if len(finishedwork.Open(kept)) == 0 {
		return "", unread
	}
	items, listErr := w.tracker.List(ctx, "")
	section := finishedwork.Heading(kept, items)
	if listErr != nil {
		section += "\nThe tracker could not be listed for the items' titles and reasons just now: " + listErr.Error() + "\n"
	}
	if unread != nil {
		if section == "" {
			return "", unread
		}
		section += "\nSome follow-up records could not be read, so an item another role finished may be missing from this list: " + singleLine(unread.Error()) + "\n"
	}
	return section, nil
}

// followUpList is the follow-ups as a role's pass reads them for the items it
// recorded finished; nil where the store cannot be opened.
type followUpList interface {
	List() ([]followup.FollowUp, error)
}

func finishedFollowUps(parts components) followUpList {
	store, err := parts.store.FollowUps()
	if err != nil {
		return nil
	}
	return store
}

// finishedApart is what an item its role recorded finished waits on, from the
// open follow-up, and the line under an item the Lead Product Manager sent
// back, which tells the role her reason.
func finishedApart(kept []followup.FollowUp, item string) (waitsOn, sentBack string) {
	if standing, open := finishedwork.OpenFor(kept, item); open {
		return fmt.Sprintf("you recorded it finished at %s (follow-up %s), and it waits for the Lead Product Manager to close it or send it back",
			standing.CreatedAt.Local().Format("15:04 MST on January 2, 2006"), standing.ID), ""
	}
	if back, found := finishedwork.SentBackFor(kept, item); found {
		return "", fmt.Sprintf("Back in your work to take: the Lead Product Manager sent it back at %s, after you recorded it finished, because: %s",
			back.Closed.At.Local().Format("15:04 MST on January 2, 2006"), back.Closed.Reason)
	}
	return "", ""
}

// conversationFinishedWork is the follow-up store a conversation records finished
// work in, and nil where it cannot be opened, which refuses the act.
func conversationFinishedWork(parts components) finishedwork.FollowUps {
	store, err := parts.store.FollowUps()
	if err != nil {
		return nil
	}
	return store
}
