package orchestrator

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// fakeOffers is the conversations holding held-back writes, and an offer that
// records each conversation it opened. A conversation in held is one a turn
// holds; one in failing fails to open; an offer waits on release where it is
// set.
type fakeOffers struct {
	mu      sync.Mutex
	waiting []runstate.ConversationIdentity
	held    map[runstate.ConversationIdentity]bool
	failing map[runstate.ConversationIdentity]error
	tried   map[runstate.ConversationIdentity]int
	opened  map[runstate.ConversationIdentity]int
	release chan struct{}
}

func newFakeOffers(waiting ...runstate.ConversationIdentity) *fakeOffers {
	return &fakeOffers{
		waiting: waiting,
		held:    map[runstate.ConversationIdentity]bool{},
		failing: map[runstate.ConversationIdentity]error{},
		tried:   map[runstate.ConversationIdentity]int{},
		opened:  map[runstate.ConversationIdentity]int{},
	}
}

func (f *fakeOffers) Waiting() ([]runstate.ConversationIdentity, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]runstate.ConversationIdentity(nil), f.waiting...), nil
}

func (f *fakeOffers) Offer(ctx context.Context, conversation runstate.ConversationIdentity) (bool, error) {
	f.mu.Lock()
	f.tried[conversation]++
	release := f.release
	if f.held[conversation] {
		f.mu.Unlock()
		return false, nil
	}
	if err := f.failing[conversation]; err != nil {
		f.mu.Unlock()
		return true, err
	}
	f.opened[conversation]++
	f.mu.Unlock()
	if release != nil {
		select {
		case <-release:
		case <-ctx.Done():
		}
	}
	return true, nil
}

func (f *fakeOffers) counts(conversation runstate.ConversationIdentity) (tried, opened int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tried[conversation], f.opened[conversation]
}

var (
	architectConversation = runstate.ConversationIdentity{Agent: "architect", Role: domain.RoleArchitect}
	managerConversation   = runstate.ConversationIdentity{Agent: "product-manager", Role: domain.RoleProductManager}
)

// offerPull is one pull's offers at the given time, waited out as the session
// does when it ends.
func offerPull(scheduler *Scheduler, clock *time.Time, at time.Duration, schedule *Schedule, offers *fakeOffers, running *documentOffers) {
	start := *clock
	scheduler.Now = func() time.Time { return start.Add(at) }
	scheduler.startDocumentOffers(schedule, offers, running)
	collectDocumentOffers(schedule, running, true)
}

// Two pulls within five minutes open a conversation once, and a pull five
// minutes after the first opens it again.
func TestAConversationIsOfferedAtMostOnceEveryFiveMinutes(t *testing.T) {
	t.Parallel()

	offers := newFakeOffers(architectConversation)
	running := newDocumentOffers(context.Background(), &passPublications{})
	defer running.cancel()
	clock := time.Date(2026, 11, 18, 21, 5, 0, 0, time.UTC)
	scheduler := &Scheduler{}
	var schedule Schedule
	for _, at := range []time.Duration{0, time.Minute, 4 * time.Minute} {
		offerPull(scheduler, &clock, at, &schedule, offers, running)
	}
	if _, opened := offers.counts(architectConversation); opened != 1 {
		t.Fatalf("opened the conversation %d times in three pulls within five minutes, want once", opened)
	}
	offerPull(scheduler, &clock, documentOfferInterval, &schedule, offers, running)
	if _, opened := offers.counts(architectConversation); opened != 2 {
		t.Fatalf("opened the conversation %d times by five minutes after the first offer, want twice", opened)
	}
	if schedule.DocumentOffers != 2 || schedule.DocumentOfferProblem != "" {
		t.Fatalf("schedule counted %d offers with problem %q, want 2 and none", schedule.DocumentOffers, schedule.DocumentOfferProblem)
	}
}

// A conversation a turn holds is skipped, its hold not waited for, and is
// offered again at the very next pull: the skip opened nothing, so it spends
// none of the spacing. Another conversation is offered beside it all the same.
func TestAConversationATurnHoldsIsSkippedAndOfferedAgainAtTheNextPull(t *testing.T) {
	t.Parallel()

	offers := newFakeOffers(architectConversation, managerConversation)
	offers.held[architectConversation] = true
	running := newDocumentOffers(context.Background(), &passPublications{})
	defer running.cancel()
	clock := time.Date(2026, 11, 18, 22, 40, 0, 0, time.UTC)
	scheduler := &Scheduler{}
	var schedule Schedule
	offerPull(scheduler, &clock, 0, &schedule, offers, running)
	if tried, opened := offers.counts(architectConversation); tried != 1 || opened != 0 {
		t.Fatalf("held conversation tried %d and opened %d times, want tried once and not opened", tried, opened)
	}
	if _, opened := offers.counts(managerConversation); opened != 1 {
		t.Fatalf("the conversation nothing held was opened %d times, want once", opened)
	}
	offers.mu.Lock()
	offers.held[architectConversation] = false
	offers.mu.Unlock()
	offerPull(scheduler, &clock, time.Minute, &schedule, offers, running)
	if _, opened := offers.counts(architectConversation); opened != 1 {
		t.Fatalf("the conversation was opened %d times at the pull after its turn ended, want once", opened)
	}
	if _, opened := offers.counts(managerConversation); opened != 1 {
		t.Fatalf("the conversation offered a minute ago was opened again: %d times", opened)
	}
}

// An offer still going, such as one whose document's reviewed run is under
// way, is not started a second time beside itself.
func TestAConversationWithAnOfferInFlightIsNotOfferedAgain(t *testing.T) {
	t.Parallel()

	offers := newFakeOffers(architectConversation)
	offers.release = make(chan struct{})
	running := newDocumentOffers(context.Background(), &passPublications{})
	defer running.cancel()
	start := time.Date(2026, 11, 18, 22, 40, 0, 0, time.UTC)
	scheduler := Scheduler{}
	var schedule Schedule
	for minute := range 12 {
		scheduler.Now = func() time.Time { return start.Add(time.Duration(minute) * time.Minute) }
		collectDocumentOffers(&schedule, running, false)
		scheduler.startDocumentOffers(&schedule, offers, running)
	}
	if running.idle() {
		t.Fatal("the offer in flight was not counted as in flight")
	}
	close(offers.release)
	collectDocumentOffers(&schedule, running, true)
	if tried, _ := offers.counts(architectConversation); tried != 1 {
		t.Fatalf("offered %d times while the first offer was going, want once", tried)
	}
}

// An offer that fails says which conversation and why beside the pull, and the
// next offer that succeeds clears it.
func TestAnOfferThatFailsIsSaidBesideThePull(t *testing.T) {
	t.Parallel()

	offers := newFakeOffers(architectConversation)
	offers.failing[architectConversation] = errors.New("the tracker did not answer")
	running := newDocumentOffers(context.Background(), &passPublications{})
	defer running.cancel()
	clock := time.Date(2026, 11, 18, 22, 40, 0, 0, time.UTC)
	scheduler := &Scheduler{}
	var schedule Schedule
	offerPull(scheduler, &clock, 0, &schedule, offers, running)
	for _, says := range []string{"architect", "the tracker did not answer"} {
		if !strings.Contains(schedule.DocumentOfferProblem, says) {
			t.Fatalf("problem = %q, want it to say %q", schedule.DocumentOfferProblem, says)
		}
	}
	if !strings.Contains(schedule.Render(), schedule.DocumentOfferProblem) {
		t.Fatalf("the rendered schedule does not carry the problem:\n%s", schedule.Render())
	}
	offers.mu.Lock()
	delete(offers.failing, architectConversation)
	offers.mu.Unlock()
	offerPull(scheduler, &clock, documentOfferInterval, &schedule, offers, running)
	if schedule.DocumentOfferProblem != "" {
		t.Fatalf("problem = %q after an offer that succeeded, want none", schedule.DocumentOfferProblem)
	}
}

// A watching session offers a conversation's held-back writes with nobody
// sending it a message, and waits the offer out before it ends.
func TestAWatchingSessionOffersHeldBackWritesWithNoMessage(t *testing.T) {
	t.Parallel()

	harness := newScheduleHarness()
	offers := newFakeOffers(architectConversation)
	open := func(ctx context.Context) (Pull, error) {
		pull, err := harness.open(ctx)
		pull.Offers = offers
		return pull, err
	}
	schedule, err := Scheduler{Open: open, Watching: true, Sleep: harness.sleep}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if _, opened := offers.counts(architectConversation); opened != 1 {
		t.Fatalf("opened the conversation %d times, want once", opened)
	}
	if schedule.DocumentOffers != 1 {
		t.Fatalf("schedule counted %d offers, want 1", schedule.DocumentOffers)
	}
	if schedule.Chosen() != 0 {
		t.Fatalf("an offer was counted as chosen work: %d", schedule.Chosen())
	}
}
