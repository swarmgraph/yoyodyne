package orchestrator

// Where each item held for a design stands in the backlog, so the architect
// designs the ones about to be started first.
//
// Section 6 of docs/designs/design-document-upkeep.md is what this builds. The
// hold itself is unchanged: an item carrying the needs-design label is not
// started (backlog.Order), and nothing here adds a hold or delays an item that
// carries none. What changes is what the architect's wake tells her:
//
//   - every held item, in the backlog's order, with its position and how many
//     ready items stand ahead of it;
//   - an item with fewer ready items ahead of it than twice the number of
//     developer seats is marked next to be picked, and wakes her again even if
//     she was woken for it when it was labelled. The record of that wake
//     (runstate.NeedsDesignWakes.NearHead) keeps it to once for each time the
//     item comes near the head;
//   - she is asked to take them nearest the head first.
//
// Ready items ahead, rather than the bare position, is what is counted because
// only ready items take a developer seat: an item behind ten parked ones is as
// near to being started as one at the head.
//
// The order is the one the scheduler pulls in and every surface reads
// (readmodel.Queue), asked for only on a pull where the wake could be taken.
// A trigger wired without it, or a reading that failed, lists the items as the
// wake did before the order was read, and marks none next to be picked.

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// NeedsDesignNearHeadSeats is how many rounds of the developer seats an item
// held for a design may stand from the head of the backlog and still be put to
// the architect as next to be picked.
const NeedsDesignNearHeadSeats = 2

// heldPlace is where one held item stands in the backlog.
type heldPlace struct {
	// Position counts from one, as backlog.Entry.Position does.
	Position int
	// ReadyAhead is how many items ahead of it nothing holds back.
	ReadyAhead int
}

// needsDesignOrder is the backlog's order as one pull read it for the held
// items. The zero value is an order that was not read.
type needsDesignOrder struct {
	read bool
	// problem is why the order was not read, where it was asked for.
	problem string
	places  map[string]heldPlace
	// within is the most ready items that may stand ahead of an item for it to
	// be next to be picked, exclusive.
	within int
	// newly is the items the architect has not been woken for since they were
	// labelled, as against those put to her again for coming near the head.
	newly map[string]bool
}

// readNeedsDesignOrder reads the backlog's order and places each labelled item
// in it. An item not in the order, such as one a run is already carrying, has no
// place and is never next to be picked.
func (t Trigger) readNeedsDesignOrder(ctx context.Context, labelled []NeedsDesignItem) (needsDesignOrder, error) {
	if t.NeedsDesignQueue == nil {
		return needsDesignOrder{}, nil
	}
	queue, err := t.NeedsDesignQueue(ctx)
	if err != nil {
		reason := strings.Join(strings.Fields(err.Error()), " ")
		return needsDesignOrder{problem: reason}, fmt.Errorf("read the backlog's order, so the %s items are put to the architect by when they were labelled rather than by how near each is to being started: %w", domain.NeedsDesignLabel, err)
	}
	return placeHeld(queue, labelled, t.DeveloperSeats), nil
}

// placeHeld places each labelled item in the queue.
func placeHeld(queue backlog.Queue, labelled []NeedsDesignItem, seats int) needsDesignOrder {
	wanted := make(map[string]bool, len(labelled))
	for _, item := range labelled {
		wanted[item.ID] = true
	}
	order := needsDesignOrder{read: true, places: map[string]heldPlace{}, within: NeedsDesignNearHeadSeats * max(seats, 1)}
	ready := 0
	for index, entry := range queue.Entries {
		if wanted[entry.ID] {
			position := entry.Position
			if position <= 0 {
				position = index + 1
			}
			order.places[entry.ID] = heldPlace{Position: position, ReadyAhead: ready}
		}
		if entry.Ready {
			ready++
		}
	}
	return order
}

// sort returns the items in the backlog's order, those with no place after the
// rest in the order given. An order not read leaves them as given.
func (o needsDesignOrder) sort(items []NeedsDesignItem) []NeedsDesignItem {
	if !o.read {
		return items
	}
	sorted := append([]NeedsDesignItem(nil), items...)
	sort.SliceStable(sorted, func(i, j int) bool {
		left, leftPlaced := o.places[sorted[i].ID]
		right, rightPlaced := o.places[sorted[j].ID]
		if leftPlaced != rightPlaced {
			return leftPlaced
		}
		return leftPlaced && left.Position < right.Position
	})
	return sorted
}

// near reports an item next to be picked: in the order, with fewer ready items
// ahead of it than twice the number of developer seats.
func (o needsDesignOrder) near(id string) bool {
	place, placed := o.places[id]
	return o.read && placed && place.ReadyAhead < o.within
}

// nearIDs is the items given that are next to be picked, in the order given.
func (o needsDesignOrder) nearIDs(items []NeedsDesignItem) []string {
	var ids []string
	for _, item := range items {
		if o.near(item.ID) {
			ids = append(ids, item.ID)
		}
	}
	return ids
}

// droppedBack is the items recorded as woken for near the head that this order
// no longer puts there, in a stable order. An order not read drops nothing.
func (o needsDesignOrder) droppedBack(record runstate.NeedsDesignWakes) []string {
	if !o.read {
		return nil
	}
	var dropped []string
	for id := range record.NearHead {
		if !o.near(id) {
			dropped = append(dropped, id)
		}
	}
	sort.Strings(dropped)
	return dropped
}

// why is the opening sentence of a wake taken because items needed her: newly
// labelled, come near the head of the backlog, or both.
func (o needsDesignOrder) why(fresh []NeedsDesignItem) string {
	labelled, near := false, false
	for _, item := range fresh {
		if o.newly[item.ID] {
			labelled = true
		} else if o.near(item.ID) {
			near = true
		}
	}
	switch {
	case labelled && near:
		return fmt.Sprintf("The harness woke you because the %s label was added to work items you have not been woken for, and because items carrying it came near the head of the backlog.", domain.NeedsDesignLabel)
	case near:
		return fmt.Sprintf("The harness woke you because items carrying the %s label came near the head of the backlog, so developers would start them soon if they were not held.", domain.NeedsDesignLabel)
	default:
		return fmt.Sprintf("The harness woke you because the %s label was added to work items you have not been woken for.", domain.NeedsDesignLabel)
	}
}

// orderedLines lists every held item in the backlog's order, each with its
// position, the ready items ahead of it, and whether it is next to be picked or
// newly labelled, up to the bound every wake lists to.
func (o needsDesignOrder) orderedLines(labelled []NeedsDesignItem, addressed *addressedReports) []string {
	lines := []string{fmt.Sprintf("Held for a design, in the backlog's order (%d):", len(labelled))}
	for index, item := range labelled {
		if index >= maxPassEventsListed {
			lines = append(lines, fmt.Sprintf("- and %d more not listed here", len(labelled)-index))
			break
		}
		line := "- " + item.ID
		if item.Priority != nil {
			line += fmt.Sprintf(" (P%d)", *item.Priority)
		}
		var notes []string
		if place, placed := o.places[item.ID]; placed {
			notes = append(notes, fmt.Sprintf("position %d", place.Position), readyAhead(place.ReadyAhead))
		} else {
			notes = append(notes, "not in the backlog's order")
		}
		if o.near(item.ID) {
			notes = append(notes, "next to be picked")
		}
		if o.newly[item.ID] {
			notes = append(notes, "newly labelled")
		}
		line += ", " + strings.Join(notes, ", ")
		if title := strings.Join(strings.Fields(item.Title), " "); title != "" {
			line += ": " + title
		}
		lines = append(lines, truncateLine(line, maxPassEventLineBytes))
		lines = append(lines, addressed.beside(item.ID)...)
	}
	if len(o.nearIDs(labelled)) > 0 {
		lines = append(lines, "", fmt.Sprintf("An item marked next to be picked has fewer than %d ready items ahead of it, twice the number of developer seats, so developers would start it soon if it were not held. Settle those first.", o.within))
	}
	return lines
}

// readyAhead says how many ready items stand ahead of an item.
func readyAhead(count int) string {
	switch count {
	case 0:
		return "no ready item ahead"
	case 1:
		return "1 ready item ahead"
	default:
		return fmt.Sprintf("%d ready items ahead", count)
	}
}
