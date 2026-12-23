package orchestrator

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/director"
)

// otherFactory stands in for the factory a marker names: it answers each
// question with whatever the test set last, counts the questions, and may be
// made to hold every answer until the test lets it go.
type otherFactory struct {
	mu     sync.Mutex
	answer director.Live
	asked  int
	hold   chan struct{}
	now    time.Time
}

func (f *otherFactory) ask(ctx context.Context, factory, item string) director.Live {
	f.mu.Lock()
	f.asked++
	hold, answer := f.hold, f.answer
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	return answer
}

func (f *otherFactory) clock() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *otherFactory) set(answer director.Live, later time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answer = answer
	f.now = f.now.Add(later)
}

func (f *otherFactory) questions() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asked
}

const heldItem = "yoyodyne-held"

// waitingItems is an item held behind shop-7 in the factory shop, at priority
// 0, and an ordinary item behind it at priority 2.
func waitingItems(marker string) []beads.WorkItem {
	return []beads.WorkItem{
		{ID: heldItem, Title: "The client half", Status: "open", Priority: 0,
			Description: "The client half of the change.\n\n" + marker + "\n"},
		{ID: "yoyodyne-plain", Title: "Unrelated work", Status: "open", Priority: 2},
	}
}

// pullOnce runs one pull and answers what it started and what it said of the
// held item.
func pullOnce(t *testing.T, harness *scheduleHarness) ([]string, string) {
	t.Helper()
	schedule, err := Scheduler{Open: harness.open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	var started []string
	for _, start := range schedule.Started {
		if start.Declined == "" {
			started = append(started, start.WorkItemID)
		}
	}
	var said string
	for _, deferred := range schedule.Deferred {
		if deferred.WorkItemID == heldItem {
			said = deferred.Reason
		}
	}
	return started, said
}

func TestAnItemHeldBehindAnotherFactoryIsNotStartedUntilThatFactorySaysLive(t *testing.T) {
	t.Parallel()

	factory := &otherFactory{now: time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)}
	factory.set(director.Live{Why: "shop says shop-7 is landed and not live: the live check says this commit is not live yet"}, 0)
	harness := newScheduleHarness(waitingItems("waits-on-factory: shop:shop-7")...)
	harness.ReadyItems["yoyodyne-plain"] = false
	harness.otherFactories = NewOtherFactoryChecks(factory.ask, factory.clock, 0)

	// The first pull has no answer yet, and holds the item while it asks.
	started, said := pullOnce(t, harness)
	if len(started) != 0 || !strings.Contains(said, "shop has not yet said whether shop-7 is live") {
		t.Fatalf("started %v, said %q; want the item held while shop is asked", started, said)
	}
	harness.otherFactories.wait()

	// Answered not live: still held, naming the other factory and its item.
	started, said = pullOnce(t, harness)
	if len(started) != 0 || !strings.Contains(said, "shop says shop-7 is landed and not live") {
		t.Fatalf("started %v, said %q; want the item held on shop's answer", started, said)
	}
	if factory.questions() != 1 {
		t.Fatalf("shop was asked %d times within a minute, want once", factory.questions())
	}

	// A minute on, shop says live, and the pull after the answer starts it.
	factory.set(director.Live{Live: true, Why: "shop says shop-7 is live"}, time.Minute)
	if started, _ = pullOnce(t, harness); len(started) != 0 {
		t.Fatalf("started %v on the pull that asked again, before shop answered", started)
	}
	harness.otherFactories.wait()
	if started, _ = pullOnce(t, harness); len(started) != 1 || started[0] != heldItem {
		t.Fatalf("started %v, want the item started once shop said live", started)
	}
}

func TestAnItemHeldBehindAFactoryThatCannotBeReadOrIsTooSlowStaysHeldWithTheReason(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]director.Live{
		"cannot be read": {Why: "shop cannot be read, so whether shop-7 is live is not known: it is bound to no repository and keeps no configuration, so there is nothing to run its commands from"},
		"too slow":       {Why: director.SlowLiveReason("shop", "shop-7", director.ItemLiveLimit)},
	} {
		t.Run(name, func(t *testing.T) {
			factory := &otherFactory{now: time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)}
			factory.set(answer, 0)
			harness := newScheduleHarness(waitingItems("waits-on-factory: shop:shop-7")...)
			harness.ReadyItems["yoyodyne-plain"] = false
			harness.otherFactories = NewOtherFactoryChecks(factory.ask, factory.clock, 0)
			pullOnce(t, harness)
			harness.otherFactories.wait()
			started, said := pullOnce(t, harness)
			if len(started) != 0 || !strings.Contains(said, answer.Why) {
				t.Fatalf("started %v, said %q; want it held saying %q", started, said, answer.Why)
			}
		})
	}
	if got := director.SlowLiveReason("shop", "shop-7", director.ItemLiveLimit); got != "shop did not say within 30 seconds whether shop-7 is live" {
		t.Fatalf("the reason for a slow check is %q", got)
	}
}

func TestAnItemHeldBehindAFactoryOnAnotherMachineStaysHeldAndNothingIsAsked(t *testing.T) {
	t.Parallel()

	factory := &otherFactory{}
	harness := newScheduleHarness(waitingItems("waits-on-factory: shop@studio:shop-7")...)
	harness.ReadyItems["yoyodyne-plain"] = false
	harness.otherFactories = NewOtherFactoryChecks(factory.ask, nil, 0)
	started, said := pullOnce(t, harness)
	if len(started) != 0 || !strings.Contains(said, "this names a factory on another machine, which no build reaches yet") {
		t.Fatalf("started %v, said %q; want it held for naming another machine", started, said)
	}
	harness.otherFactories.wait()
	if factory.questions() != 0 {
		t.Fatalf("a factory on another machine was asked %d times", factory.questions())
	}
	// A pull with nothing wired to ask holds the item too.
	harness.otherFactories = nil
	harness.ScheduleTracker.Items = waitingItems("waits-on-factory: shop:shop-7")
	if started, said = pullOnce(t, harness); len(started) != 0 || !strings.Contains(said, "nothing was wired to ask another factory") {
		t.Fatalf("started %v, said %q; want it held with nothing to ask", started, said)
	}
}

func TestAnItemWithoutTheMarkerStartsWhileAnotherItemsCheckIsStillRunning(t *testing.T) {
	t.Parallel()

	factory := &otherFactory{hold: make(chan struct{})}
	harness := newScheduleHarness(waitingItems("waits-on-factory: shop:shop-7")...)
	harness.otherFactories = NewOtherFactoryChecks(factory.ask, nil, 0)
	started, said := pullOnce(t, harness)
	close(factory.hold)
	harness.otherFactories.wait()
	if len(started) != 1 || started[0] != "yoyodyne-plain" {
		t.Fatalf("started %v, want the item with no marker started while shop's check was still running", started)
	}
	if !strings.Contains(said, "shop has not yet said whether shop-7 is live") {
		t.Fatalf("said %q of the held item", said)
	}
}
