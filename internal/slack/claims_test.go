package slack

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/notify"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// readsReleasedClaims points the feed at a claim log and hands it back, the way
// watchesForStalls does for the stalls beside it.
func (h *testHarness) readsReleasedClaims(t *testing.T) *runstate.ClaimStore {
	t.Helper()
	claims, err := runstate.NewClaimStore(h.root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewClaimStore() error = %v", err)
	}
	h.feed.Claims = claims
	return claims
}

func recordedRelease(at time.Time) runstate.ReleasedClaim {
	return runstate.ReleasedClaim{
		SchemaVersion: runstate.ReleasedClaimSchemaVersion,
		ProductID:     "yoyodyne",
		WorkItemID:    "yoyodyne-ifd.264",
		WorkItemTitle: "Recoverable failures retry with backoff",
		RunID:         "run-264",
		Since:         at.Add(-9 * time.Hour),
		Because:       "its run run-264 is recorded as still in flight and last said anything at " + at.Add(-9*time.Hour).UTC().Format(time.RFC3339),
		ReleasedAt:    at,
	}
}

// The night this exists for, from the reporting side: an item that sat claimed
// with nothing working on it, the harness gave it back, and the channel is told
// once, at the top as well as in the item's thread. It is not sent to the
// operators directly, because nothing in it waits on them.
func TestAReleasedClaimIsSaidInTheChannelOnce(t *testing.T) {
	t.Parallel()

	harness := newTestHarness(t, time.Time{})
	claims := harness.readsReleasedClaims(t)
	released := recordedRelease(moment)
	if err := claims.Append(released); err != nil {
		t.Fatalf("Append() error = %v", err)
	}

	harness.now = moment.Add(time.Minute)
	batch, err := harness.feed.Poll(t.Context(), harness.start())
	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	var said *Delivery
	for index, delivery := range batch.Deliveries {
		if delivery.Stream == claimStream && !delivery.Silent() {
			said = &batch.Deliveries[index]
		}
	}
	if said == nil {
		t.Fatalf("nothing was said about the released claim: %+v", batch.Deliveries)
	}
	if said.Direct {
		t.Fatal("the release was sent to the operators directly, want it in the channel alone: it waits on nobody")
	}
	if reach := said.Notification.Reach(); reach != notify.ReachChannel {
		t.Fatalf("reach = %q, want the release shown at the top of the channel as well as in its thread", reach)
	}
	if said.Notification.Event.Severity != report.SeverityWarning {
		t.Fatalf("severity = %q, want a degraded harness rather than a note", said.Notification.Event.Severity)
	}
	if said.Notification.Event.Kind != notify.KindClaimReleased {
		t.Fatalf("kind = %q, want the release said as itself", said.Notification.Event.Kind)
	}
	// It lands in the item's own thread, where the run that died already said
	// everything it said.
	if said.Notification.Topic.Kind != notify.TopicWorkItem || said.Notification.Topic.ID != released.WorkItemID {
		t.Fatalf("topic = %+v, want the item's own thread", said.Notification.Topic)
	}
	message, err := notify.Render(said.Notification.Topic, said.Notification.Speaker, said.Notification.Event)
	if err != nil {
		t.Fatalf("the release could not be said: %v", err)
	}
	// The item is named the way every message in its own thread names it — by
	// its title, under a thread already headed by the identifier — and the run
	// whose death left the claim is the record the message points at.
	if !strings.Contains(message.Body, released.WorkItemTitle) || !strings.Contains(message.Body, released.Because) {
		t.Fatalf("the message does not name the item and what became of its run:\n%s", message.Body)
	}
	if message.Refs.RunID != released.RunID || message.Refs.WorkItemID != released.WorkItemID {
		t.Fatalf("refs = %+v, want the run that left the claim and the item it was on", message.Refs)
	}

	// And it is said once. Every pass after the first re-says nothing, which is
	// the log's position rather than any memory of this process.
	cursors := harness.poll(t, harness.start(), notify.KindClaimReleased)
	for pass := 0; pass < 20; pass++ {
		harness.now = harness.now.Add(7 * time.Minute)
		cursors = harness.poll(t, cursors)
	}
}

// A release older than the moment this sink began reporting is history: it is
// read past rather than announced, exactly as every other log here is.
func TestAReleaseFromBeforeTheSinkBeganIsReadPast(t *testing.T) {
	t.Parallel()

	harness := newTestHarness(t, moment)
	claims := harness.readsReleasedClaims(t)
	if err := claims.Append(recordedRelease(moment.Add(-time.Hour))); err != nil {
		t.Fatalf("Append() error = %v", err)
	}
	harness.now = moment.Add(time.Minute)
	harness.poll(t, harness.start())
}

// A feed with no claim log says everything else and never mentions a release,
// which is what a sink assembled without one has always done.
func TestASinkWithNoClaimLogSaysEverythingElse(t *testing.T) {
	t.Parallel()

	harness := newTestHarness(t, time.Time{})
	harness.now = moment.Add(time.Minute)
	batch, err := harness.feed.Poll(t.Context(), harness.start())
	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if _, carried := batch.Streams[claimStream]; carried {
		t.Fatal("a feed with no claim log declared the stream, so its cursor would be kept for a log nobody reads")
	}
}

// Neither kind of release waits on a person, so neither is sent to the
// operators directly. A run the harness ended leaves an item pullable again; a
// run whose process died without a word leaves one whose run is the
// development manager's to decide. Both are said in the channel, and both say
// the next move is nobody's.
func TestNoReleasedClaimIsSentToTheOperatorsDirectly(t *testing.T) {
	t.Parallel()

	harness := newTestHarness(t, time.Time{})
	claims := harness.readsReleasedClaims(t)
	ended := recordedRelease(moment)
	ended.Because = "its run run-264 ended at " + moment.Add(-time.Hour).UTC().Format(time.RFC3339) + " with the claim still standing"
	killed := recordedRelease(moment.Add(time.Second))
	killed.WorkItemID, killed.RunID = "yoyodyne-ifd.265", "run-265"
	for _, released := range []runstate.ReleasedClaim{ended, killed} {
		if err := claims.Append(released); err != nil {
			t.Fatalf("Append() error = %v", err)
		}
	}

	harness.now = moment.Add(time.Minute)
	batch, err := harness.feed.Poll(t.Context(), harness.start())
	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	said := 0
	for _, delivery := range batch.Deliveries {
		if delivery.Stream != claimStream || delivery.Silent() {
			continue
		}
		said++
		if delivery.Direct {
			t.Fatalf("the release of %s was sent to the operators directly; it asks nothing of them", delivery.Notification.Topic.ID)
		}
		if delivery.Tag {
			t.Fatalf("the release of %s tagged the operators; it asks nothing of them", delivery.Notification.Topic.ID)
		}
		if reach := delivery.Notification.Reach(); reach != notify.ReachChannel {
			t.Fatalf("reach = %q, want the release still posted at the top of the channel", reach)
		}
		message, err := notify.Render(delivery.Notification.Topic, delivery.Notification.Speaker, delivery.Notification.Event)
		if err != nil {
			t.Fatalf("the release could not be said: %v", err)
		}
		if !strings.Contains(message.Body, "nobody's") {
			t.Fatalf("the release does not say its next move is nobody's, which is why it is not sent directly:\n%s", message.Body)
		}
	}
	if said != 2 {
		t.Fatalf("said %d releases, want both", said)
	}
}
