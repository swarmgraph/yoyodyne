package slack

// The claims the harness gave back because nothing was working on them.
//
// It is the other half of the stall watchdog beside it, and it exists because
// that one is blind to this case by construction. A stall is derived from work
// the tracker calls ready going unstarted; an item the harness claimed is not
// ready, so a machine whose only startable work is sitting under dead claims
// reads from every surface here as a drained queue. Four nights of the week of
// 2026-09-01 went that way, and on the last of them both developer slots died
// inside an hour and nothing said a word until somebody looked in the morning.
//
// Nothing here notices anything, which is the difference from the stall stream.
// The audit runs in the watch loop, because giving a claim back is directing work
// and a reporting surface does not direct work; what is left here is what this
// surface has always done — reading a durable log, and saying each release once
// in the item's thread and at the top of the channel.

import (
	"time"

	"github.com/mason-bryant/yoyodyne/internal/notify"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// claimDeliveries says each claim the harness gave back, once each.
//
// It advances by position like the reports pile, which is the whole of "once"
// across a restart: the release is a line in a log that is never rewritten, and
// the cursor records how far this sink has read. Nothing re-says a release, and
// nothing here decides whether a claim should have been released — that decision
// is already made and already durable by the time this reads it.
func (f *HarnessFeed) claimDeliveries(cursor Cursor, since time.Time, streams map[string]struct{}) ([]Delivery, error) {
	if f.Claims == nil {
		return nil, nil
	}
	streams[claimStream] = struct{}{}
	released, skipped, err := f.Claims.Scan()
	if err != nil {
		return nil, err
	}
	// Every release is said in the item's thread and at the top of the channel,
	// and never to the operators directly: a direct message is for a step that
	// waits on a person, and a release waits on nobody. The harness has already
	// put the item back in the queue and ended the run that left it, so what
	// follows is the item being pulled again in its turn, or the development
	// manager's decision about that run, and neither is the operator's; the
	// message's own next clause says the move is nobody's. That is every case a
	// release can be, so none sets Direct. A release that one day waits on the
	// operator is the one case that would, and it would be decided by asking the
	// ownership registry, as the provider outage beside this is.
	return f.logDeliveries(claimStream, "released claims", cursor, len(released), skipped, since,
		func(index int) (time.Time, notify.Notification, error) {
			notification, err := notify.FromReleasedClaim(released[index])
			return released[index].ReleasedAt, notification, err
		})
}

// ReleasedClaims is where the claims the harness gave back are read from. It is
// an interface rather than the store itself so a test can hand the feed a log
// without a filesystem, exactly as the other readings here are given one. It is
// read by position, with the lines that would not decode holding theirs, for the
// reason every log the sink reads is.
type ReleasedClaims interface {
	Scan() ([]runstate.ReleasedClaim, []runstate.SkippedLine, error)
}
