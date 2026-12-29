package beads

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"
)

// The open and ready listings are shared, and any write clears them.
//
// Every bd call opens the whole store, and while the store carries a journal
// that costs from under a second to several seconds a call, so a listing that
// several callers each ask for in the same half minute is several of those
// costs for one answer (docs/designs/tracker-store-size.md, build piece 10). So
// one listing of the unfinished items and one of what is ready are kept for each
// store, and every caller of either in any harness process on this machine is
// answered from it: the scheduler's pull, reconcile, status, the dashboard and
// the recurring passes. How an answer is kept, how long it is handed out for,
// and how a write in any process ends that is in sharedanswers.go. What is here
// is that callers in one process asking at once wait for one read.
//
// The listing of open work is bd's listing of every unfinished item (`bd list`
// with no status, ListUnfinished), and a listing of one unfinished status, or of
// several, is read out of it item for item: it is the same verb writing the
// same fields, and bd lists every status but closed in it
// (TestUnfinishedAndChangedClosedListingConformance). A listing that names
// closed work, or every status, is not shared and asks bd itself.
//
// A listing begun while a write was under way is handed to the callers waiting
// for it and never kept. Nothing is decided from a shared listing on the way to
// a write: a claim reads its item afresh first (claimWouldMark), the claim past
// a stale blocked status lists what is unfinished afresh (live), and the callers
// that give a claim back or clear an assignee read the item they are about to
// change first.
//
// What is kept is the bytes bd wrote, so each caller decodes its own copy and
// no caller can change another's items. A listing that fails is not kept: its
// failure is handed to the callers that waited for it, and the next caller asks
// again.

// sharedListingFresh is how old a shared answer may be, counted from when the
// read of it began, and still be handed to a caller.
const sharedListingFresh = 30 * time.Second

// sharedListingRead is a read of a shared listing under way, and what the
// callers waiting for it are answered with.
type sharedListingRead struct {
	done       chan struct{}
	generation string
	data       []byte
	err        error
	// asked is the context the read runs under. A read that ended because its
	// caller gave up says nothing about the tracker, so a waiter that has not
	// given up reads again rather than inheriting it.
	asked context.Context
	// kind is what the read is for. A caller waits for it only where it is
	// answered no later than the caller's own read would be (turnkind.go).
	kind turnKind
}

var (
	sharedListingsMu sync.Mutex
	// sharedListingGenerations counts, for each store, the writes this process
	// has made to it, so a caller never waits for a read begun before one of them
	// even where the store's mark could not be written.
	sharedListingGenerations = map[string]uint64{}
	sharedListings           = map[listingKey]*sharedListingRead{}
)

// sharedListingKeyFor is the key of the shared listing args asks for, and false
// for a client that does not share: one with no store whose answers it shares
// (answersStore), and one made to read afresh (live).
func (c Client) sharedListingKeyFor(args []string) (listingKey, bool) {
	if c.unshared || c.answersStore() == "" {
		return listingKey{}, false
	}
	return c.sharedListingKey(args)
}

// listingGenerationOf names the writes made to store so far: this process's
// count of its own, and the mark every process's writes replace.
func (c Client) listingGenerationOf(store string) string {
	mark := writesTo(store).Mark
	sharedListingsMu.Lock()
	defer sharedListingsMu.Unlock()
	return fmt.Sprintf("%d %s", sharedListingGenerations[store], mark)
}

// sharedListingData answers the listing args asks for from the shared one where
// one is kept and may be used, waits for the read under way in this process
// where there is one, and otherwise reads it with read, which keeps what it read
// (runWithInput). shared is false for a client that does not share, which then
// makes the listing itself.
func (c Client) sharedListingData(ctx context.Context, args []string, read func(Client, context.Context) ([]byte, error)) (data []byte, shared bool, err error) {
	key, shares := c.sharedListingKeyFor(args)
	if !shares {
		return nil, false, nil
	}
	kind := c.kindOf(ctx, args[0])
	for {
		if data, kept := c.sharedAnswer(args); kept {
			return data, true, nil
		}
		generation := c.listingGenerationOf(key.store)
		sharedListingsMu.Lock()
		if reading := sharedListings[key]; reading != nil && reading.generation == generation && reading.kind >= kind {
			sharedListingsMu.Unlock()
			select {
			case <-reading.done:
			case <-ctx.Done():
				return nil, true, ctx.Err()
			}
			if reading.err != nil && reading.asked.Err() != nil && ctx.Err() == nil {
				continue
			}
			return reading.data, true, reading.err
		}
		reading := &sharedListingRead{done: make(chan struct{}), generation: generation, asked: ctx, kind: kind}
		sharedListings[key] = reading
		sharedListingsMu.Unlock()

		// The read is keyed below this by its generation as well, so a read
		// begun after a write never joins one begun before it (runListing).
		reader := c
		reader.listingGeneration = generation
		reading.data, reading.err = read(reader, ctx)

		sharedListingsMu.Lock()
		if sharedListings[key] == reading {
			delete(sharedListings, key)
		}
		sharedListingsMu.Unlock()
		close(reading.done)
		return reading.data, true, reading.err
	}
}

// clearSharedAnswers ends the use of every answer shared for this client's
// store, which every bd command that is not a read does before it runs, for at
// most limit, and again through what this returns once it has ended. A client
// that shares no answers has none to clear.
func (c Client) clearSharedAnswers(limit time.Duration) (ended func()) {
	store := c.answersStore()
	if store == "" {
		return func() {}
	}
	count := func() {
		sharedListingsMu.Lock()
		sharedListingGenerations[store]++
		sharedListingsMu.Unlock()
	}
	count()
	noted := c.noteWrite(limit)
	return func() {
		noted()
		count()
	}
}

func (c Client) listingNow() time.Time {
	if c.listingClock != nil {
		return c.listingClock()
	}
	return time.Now()
}

// sharedOpen is every unfinished item, from the shared listing of open work,
// and shared is false for a client that does not share. The caller that makes
// the listing records how it ended (recordListing); one answered from it
// records nothing, because it learned nothing new about the tracker.
func (c Client) sharedOpen(ctx context.Context) (items []WorkItem, shared bool, err error) {
	data, shared, err := c.sharedListingData(ctx, openListingArgs, func(reader Client, ctx context.Context) ([]byte, error) {
		data, err := reader.listDataPatiently(ctx, nil)
		if err == nil {
			_, err = decodeWorkListing(data, "list", reader.writerZone())
		}
		reader.recordListing(ctx, err)
		return data, err
	})
	if !shared || err != nil {
		return nil, shared, err
	}
	items, err = decodeWorkListing(data, "list", c.writerZone())
	return items, true, err
}

// sharedReady is the tracker's account of what is ready, from the shared
// listing of it, recorded as sharedOpen is.
func (c Client) sharedReady(ctx context.Context) (items []WorkItem, shared bool, err error) {
	data, shared, err := c.sharedListingData(ctx, readyListingArgs, func(reader Client, ctx context.Context) ([]byte, error) {
		data, err := reader.workListingData(ctx, "ready", nil)
		if err == nil {
			_, err = decodeWorkListing(data, "ready", reader.writerZone())
		}
		reader.recordListing(ctx, err)
		return data, err
	})
	if !shared || err != nil {
		return nil, shared, err
	}
	items, err = decodeWorkListing(data, "ready", c.writerZone())
	return items, true, err
}

// sharedOpenHolding is the unfinished items holding any of statuses, read out
// of the shared listing of open work, and shared is false where the client
// does not share or a status named is closed, which that listing does not hold.
func (c Client) sharedOpenHolding(ctx context.Context, statuses []string) (items []WorkItem, shared bool, err error) {
	if slices.Contains(statuses, statusClosed) {
		return nil, false, nil
	}
	every, shared, err := c.sharedOpen(ctx)
	if !shared || err != nil {
		return nil, shared, err
	}
	matching := make([]WorkItem, 0, len(every))
	for _, item := range every {
		if slices.Contains(statuses, item.Status) {
			matching = append(matching, item)
		}
	}
	return matching, true, nil
}
