package beads

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// listingLockName is the lock file, beside the ones each item's writes queue
// on (writelock.go), that one listing holds while bd reads the store.
const listingLockName = "listings.lock"

// listingKey names one listing: the same store, the same bd, the same
// arguments. Two clients that agree on all of it are asking for one answer.
type listingKey struct {
	store   string
	binary  string
	server  bool
	command string
	// generation is the client's listingGeneration: a read made for a shared
	// listing after a write never joins one made before it (sharedlistings.go).
	generation string
}

// listingFlight is a listing being read, and everything a second request for
// it needs to be answered from that read.
type listingFlight struct {
	done chan struct{}
	data []byte
	err  error
	// asked is the caller whose context the read ran under. A read that ended
	// because that caller gave up says nothing about the tracker, so a waiter
	// that has not given up reads again rather than inheriting it.
	asked context.Context
	// kind is what the read is for. A caller waits for it only where it is
	// answered no later than the caller's own read would be (turnkind.go).
	kind turnKind
}

var (
	listingFlightsMu sync.Mutex
	listingFlights   = map[listingKey]*listingFlight{}
)

// sharedListingKey is the key for a listing this client may share, and false
// for a client that cannot name its store. The runner is left out of the key on
// purpose: production clients are all built with an execution.OSProcessRunner,
// a value holding functions that cannot be compared, and what two of them ask
// of one store with one bd is one question whatever runs it.
func (c Client) sharedListingKey(args []string) (listingKey, bool) {
	if c.Dir == "" || c.Runner == nil {
		return listingKey{}, false
	}
	store := storeDirectory(c.Dir, c.beadsDirVariable())
	if store == "" {
		return listingKey{}, false
	}
	return listingKey{store: store, binary: c.Binary, server: c.serverMode, command: fmt.Sprint(args), generation: c.listingGeneration}, true
}

// runListing is one bd listing read under two rules, so the tracker's store,
// which admits one bd process at a time and makes every other wait its turn
// (docs/history/diagnoses/yoyodyne-ifd-428-126-4-14-1-reconcile-tracker-waits.md), is
// asked for each listing as seldom as possible.
//
// Within this process, a request for a listing already being read waits for
// that read and is answered from it, its failure included: every waiter gets
// the one answer or the one error. Across processes, no two harness processes
// have the store open for a listing at once: the line every call waits in
// (turns.go) keeps that, and a client whose calls do not wait in it holds an
// advisory lock inside the store instead (runLocked). The answer is the bytes
// bd wrote, so each caller decodes its own copy.
func (c Client) runListing(ctx context.Context, args ...string) ([]byte, error) {
	key, shared := c.sharedListingKey(args)
	if !shared {
		return c.runLocked(ctx, args...)
	}
	kind := c.kindOf(ctx, args[0])
	for {
		listingFlightsMu.Lock()
		flight, reading := listingFlights[key]
		reading = reading && flight.kind >= kind
		if !reading {
			flight = &listingFlight{done: make(chan struct{}), asked: ctx, kind: kind}
			listingFlights[key] = flight
		}
		listingFlightsMu.Unlock()
		if !reading {
			flight.data, flight.err = c.runLocked(ctx, args...)
			listingFlightsMu.Lock()
			if listingFlights[key] == flight {
				delete(listingFlights, key)
			}
			listingFlightsMu.Unlock()
			close(flight.done)
			return flight.data, flight.err
		}
		select {
		case <-flight.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if flight.err != nil && flight.asked.Err() != nil && ctx.Err() == nil {
			continue
		}
		return flight.data, flight.err
	}
}

// runLocked is one listing under the store's listing lock, for a client whose
// calls do not wait in the line. Where no store is found there is nothing to
// lock and bd is left to say so itself. The wait for the listing lock is
// counted as part of the listing's wait for its answer, as the wait for its
// turn is (turns.go).
//
// A client whose calls wait in the line takes no listing lock: the line already
// lets one of the harness's bd processes in at a time, in the order they asked.
// The lock was held for as long as its listing waited for its turn, so a second
// listing could not join the line until the first had waited and run, and then
// waited for its own turn from the back. On the live factory listings waited
// about three times as long as other calls for that reason
// (docs/history/diagnoses/yoyodyne-ifd-428-126-4-24-slow-listings.md).
func (c Client) runLocked(ctx context.Context, args ...string) ([]byte, error) {
	ctx = withWaitingSince(ctx, time.Now())
	if c.takesTurns() {
		return c.run(ctx, args...)
	}
	unlock, err := c.lockListings(ctx)
	if err != nil {
		if errors.Is(err, ErrUnanswered) {
			c.logUnmade(ctx, args, waitingSince(ctx))
		}
		return nil, err
	}
	defer unlock()
	return c.run(ctx, args...)
}

// lockListings takes the store's listing lock, waiting for whichever process
// holds it for as long as one bd call may run, and returns what releases it.
func (c Client) lockListings(ctx context.Context) (func(), error) {
	if c.Dir == "" {
		return func() {}, nil
	}
	store := storeDirectory(c.Dir, c.beadsDirVariable())
	if store == "" {
		return func() {}, nil
	}
	root, err := repowrite.NewRoot(store)
	if err != nil {
		return nil, fmt.Errorf("lock listings: %w", err)
	}
	file, err := root.OpenAppend(writeLockDirectory+"/"+listingLockName, 0o600, 0o700)
	if err != nil {
		return nil, fmt.Errorf("lock listings: %w", err)
	}
	waiting, cancel := context.WithTimeout(ctx, c.timeout())
	defer cancel()
	if err := lockWriteFile(waiting, file); err != nil {
		_ = file.Close()
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			held := c.whoHeld("the listing lock", filepath.Join(store, writeLockDirectory, listingLockName))
			return nil, listingBusy{fmt.Errorf("another listing held the store for longer than %s, so this one was not made (%s): %w", c.timeout(), held, err)}
		}
		return nil, fmt.Errorf("lock listings: %w", err)
	}
	return func() {
		_ = unlockWriteFile(file)
		_ = file.Close()
	}, nil
}

// listingBusy is a listing that never got the store's listing lock within one
// call's bound. Like a listing bd's own bound killed, it is asked again after
// the listing waits (timedOut), because the holder it waited on will have
// finished by then.
type listingBusy struct{ error }

func (b listingBusy) Unwrap() error        { return b.error }
func (b listingBusy) Is(target error) bool { return target == ErrUnanswered }
