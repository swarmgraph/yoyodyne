package readmodel

import (
	"context"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
)

// WaitedOnMany is a reading of waited work that can read several work items
// in one call, as a listing gives them: each with its status, closed time and
// own links, but not the items it links to, which endWaits never asks about. It
// is satisfied by beads.Client, whose ItemsAsListed answers an id it holds no
// item under by leaving it out.
type WaitedOnMany interface {
	ItemsAsListed(ctx context.Context, ids []string) (map[string]beads.WorkItem, error)
}

// maxWaitAncestry bounds how many levels above a held item its parents are
// read ahead, the depth the tracker's own holding-back is read to
// (beads.AncestorChain stops there too).
const maxWaitAncestry = 16

// waitReads is what endWaits read ahead of need: the work each standing wait
// names, and every held item with a wait and its parents up to the top, each
// level in one batched call (beads.Client.ItemsAsListed).
//
// endWaits runs in every pull of `yoyo work --watch` and every reading of the
// holds. A status reading answers it from the listing it already has
// (listedWork); a pull and a conversation ask the tracker. They once asked for
// each of those items with a `bd show` of its own. bd lets one command into its
// store at a time, reads included, so dozens of reads made one after another in
// every pull kept the store busy and every listing waited behind them
// (docs/history/diagnoses/yoyodyne-ifd-428-126-4-24-slow-listings.md). Read together,
// they wait once for each level of the deepest chain.
//
// Each level is read as a listing gives it and not as a show would
// (beads.Client.ShowMany), which reads every item linked to in one more call
// for each fifty: endWaits needs an item's status, its closed time and its
// parent, and a listing carries all three. Read with ShowMany, these reads were
// half the store's time in an hour with no slow listing, and about half of that
// was the linked items nothing here reads
// (docs/history/diagnoses/yoyodyne-ifd-428-126-4-43-slow-listings.md).
//
// items holds what was read. failed is the error of a batch that went
// unanswered: every item not yet read is then said to be unreadable with it,
// rather than asked about once more each, since each of those reads would wait
// on the same store that has just not answered. An item a batch that did
// answer left out is not held by the tracker as far as it said, and is read on
// its own, which tells a missing item from a tracker that did not answer.
type waitReads struct {
	items  map[string]beads.WorkItem
	failed error
}

// readWaitsAhead reads ahead what endWaits will ask about, where the reading
// given can read several items at once. One that cannot reads nothing ahead,
// and endWaits asks for each item as it did before.
func readWaitsAhead(ctx context.Context, held map[string]backlog.Hold, waited WaitedOn) waitReads {
	reads := waitReads{items: map[string]beads.WorkItem{}}
	many, ok := waited.(WaitedOnMany)
	if !ok {
		return reads
	}
	var frontier []string
	chains := map[string]bool{}
	for workItemID, hold := range held {
		waitsOn := strings.TrimSpace(hold.WaitsOn)
		if waitsOn == "" {
			continue
		}
		frontier = append(frontier, waitsOn, workItemID)
		chains[workItemID] = true
	}
	asked := map[string]bool{}
	for depth := 0; depth <= maxWaitAncestry && len(frontier) > 0; depth++ {
		var wanted []string
		for _, id := range frontier {
			if id == "" || asked[id] || !beads.ValidIssueID(id) {
				continue
			}
			asked[id] = true
			wanted = append(wanted, id)
		}
		if len(wanted) == 0 {
			break
		}
		items, err := many.ItemsAsListed(ctx, wanted)
		if err != nil {
			reads.failed = err
			return reads
		}
		frontier = frontier[:0]
		for _, id := range wanted {
			item, found := items[id]
			if !found {
				continue
			}
			reads.items[id] = item
			// Only a held item's chain is walked; the work a wait names is read
			// for its status alone.
			if chains[id] {
				if parent := item.DecomposedFrom(); parent != "" {
					chains[parent] = true
					frontier = append(frontier, parent)
				}
			}
		}
	}
	return reads
}

// waitedOn is the reading of waited work a standing's holds ask (endWaits),
// with each answer bounded by the sources' tracker time limit. A standing reads
// it out of the listing of every item it already shares (listedWork), so its
// waits cost the tracker nothing more. Any other reading asks its tracker.
func (s Sources) waitedOn() WaitedOn {
	if shared, ok := s.Tracker.(*sharedTracker); ok {
		listed := &listedWork{shared: shared}
		return boundedWaitedOnMany{boundedWaitedOn: boundedWaitedOn{waited: listed, bound: s.bounded}, many: listed}
	}
	waited := WaitedOnOf(s.Tracker)
	if waited == nil {
		return nil
	}
	bounded := boundedWaitedOn{waited: waited, bound: s.bounded}
	if many, ok := waited.(WaitedOnMany); ok {
		return boundedWaitedOnMany{boundedWaitedOn: bounded, many: many}
	}
	return bounded
}

// listedWork answers waited work out of a reading's one listing of every item
// (sharedlisting.go), which holds what endWaits needs of each: its status, its
// closed time and its parent. Asking the tracker instead costs one more listing,
// each after the last, for every level of a held item's parents, and a status
// reading made while people are writing can run past its deadline on them.
//
// The listing may be a minute old, so for that long a wait whose work has just
// closed still reads as standing, as the rest of the reading has that work still
// unfinished. Only a reading that shows where things stand is answered this way:
// a pull and a conversation act on the holds, and ask the tracker itself.
type listedWork struct {
	shared *sharedTracker
	items  map[string]beads.WorkItem
}

func (l *listedWork) ItemsAsListed(ctx context.Context, ids []string) (map[string]beads.WorkItem, error) {
	if l.items == nil {
		every, err := l.shared.List(ctx, "")
		if err != nil {
			return nil, err
		}
		l.items = make(map[string]beads.WorkItem, len(every))
		for _, item := range every {
			l.items[item.ID] = item
		}
	}
	found := make(map[string]beads.WorkItem, len(ids))
	for _, id := range ids {
		if item, ok := l.items[id]; ok {
			found[id] = item
		}
	}
	return found, nil
}

func (l *listedWork) Show(ctx context.Context, id string) (beads.WorkItem, error) {
	items, err := l.ItemsAsListed(ctx, []string{id})
	if err != nil {
		return beads.WorkItem{}, err
	}
	item, found := items[id]
	if !found {
		return beads.WorkItem{}, fmt.Errorf("its latest listing of every item has no %s", id)
	}
	return item, nil
}

// boundedWaitedOn shows one item under a bound of its own for each call.
type boundedWaitedOn struct {
	waited WaitedOn
	bound  func(context.Context) (context.Context, context.CancelFunc)
}

func (b boundedWaitedOn) Show(ctx context.Context, id string) (beads.WorkItem, error) {
	bounded, cancel := b.bound(ctx)
	defer cancel()
	return b.waited.Show(bounded, id)
}

// boundedWaitedOnMany is boundedWaitedOn over a tracker that reads several
// items in one call, which keeps that call (readWaitsAhead).
type boundedWaitedOnMany struct {
	boundedWaitedOn
	many WaitedOnMany
}

func (b boundedWaitedOnMany) ItemsAsListed(ctx context.Context, ids []string) (map[string]beads.WorkItem, error) {
	bounded, cancel := b.bound(ctx)
	defer cancel()
	return b.many.ItemsAsListed(bounded, ids)
}

// The pull and the conversations read the holds through beads.Client; were it
// to stop reading several items at once, endWaits would go back to a read for
// each item without anything failing, so the build says so instead.
var _ WaitedOnMany = beads.Client{}
