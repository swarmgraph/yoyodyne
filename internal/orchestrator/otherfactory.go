package orchestrator

// Holding an item behind an item in another factory (docs/designs/director.md,
// sections 8 and 12).
//
// An item whose description carries the waits-on-factory marker is not ready
// while the other factory answers `yoyo item live` with anything but live. The
// pick never waits for that answer: each check runs beside the pulls, at most
// once a minute for each item it asks about, under the 30 seconds
// director.ItemLiveLimit gives it, and a pick reads the latest answer it has.
// So an item with no marker is judged and started exactly as before, whatever
// checks are still running, and an item whose check has not answered stays
// held. Only an answer of live releases an item: a factory that cannot be
// read, one named with a machine name, or one too slow to answer never does.
//
// What is kept here lives in the scheduler's memory only, and holds factory
// names, item ids and the reasons in words, never another factory's path,
// binary, configuration or process id: those are found afresh by the reaching
// code each time the factory is asked.

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/director"
)

// OtherFactoryCheckEvery is how often one item's check is run at most.
const OtherFactoryCheckEvery = time.Minute

// OtherFactoryAsk asks a factory, by its name, whether an item there is live.
// It is director.Reader.AskLive in a running scheduler, and bounds itself.
type OtherFactoryAsk func(ctx context.Context, factory, item string) director.Live

// OtherFactoryChecks keeps, across a scheduler's pulls, the latest answer each
// other factory gave about the item an item here waits on, and starts the next
// check when one is due. The zero value is not usable; build it with
// NewOtherFactoryChecks.
type OtherFactoryChecks struct {
	ask   OtherFactoryAsk
	now   func() time.Time
	every time.Duration

	mu     sync.Mutex
	checks map[otherFactoryKey]*otherFactoryCheck
	// running counts the checks still going, so a test can wait them out.
	running sync.WaitGroup
}

type otherFactoryKey struct{ factory, item string }

// otherFactoryCheck is one item's check: when it was last started, whether it
// is still going, and the answer it last gave where it has given one.
type otherFactoryCheck struct {
	started  time.Time
	going    bool
	answered bool
	answer   director.Live
}

// NewOtherFactoryChecks keeps checks asked with ask. now is time.Now and every
// OtherFactoryCheckEvery where left zero.
func NewOtherFactoryChecks(ask OtherFactoryAsk, now func() time.Time, every time.Duration) *OtherFactoryChecks {
	if now == nil {
		now = time.Now
	}
	if every <= 0 {
		every = OtherFactoryCheckEvery
	}
	return &OtherFactoryChecks{ask: ask, now: now, every: every, checks: map[otherFactoryKey]*otherFactoryCheck{}}
}

// Held says whether the item is held behind an item in another factory, and
// why. An item with no marker is never held. It never waits on a check: a
// check that is due is started beside the pull, and the answer the item is
// judged by is the latest one in hand.
func (c *OtherFactoryChecks) Held(item beads.WorkItem) (string, bool) {
	waits := director.WaitsOnFactory(item.Description)
	if len(waits) == 0 {
		return "", false
	}
	var reasons []string
	for _, wait := range waits {
		if wait.Problem != "" {
			reasons = append(reasons, wait.Problem)
			continue
		}
		if c == nil || c.ask == nil {
			reasons = append(reasons, director.NotAsked(wait.Factory, wait.Item).Why)
			continue
		}
		if answer, answered := c.latest(wait.Factory, wait.Item); !answered {
			reasons = append(reasons, wait.Factory+" has not yet said whether "+wait.Item+" is live; it has been asked")
		} else if !answer.Live {
			reasons = append(reasons, answer.Why)
		}
	}
	if len(reasons) == 0 {
		return "", false
	}
	return "it waits on an item in another factory: " + strings.Join(reasons, "; "), true
}

// latest answers the last answer the factory gave about item, and starts a
// check where none is going and the last began at least every ago.
func (c *OtherFactoryChecks) latest(factory, item string) (director.Live, bool) {
	key := otherFactoryKey{factory: factory, item: item}
	c.mu.Lock()
	defer c.mu.Unlock()
	check := c.checks[key]
	if check == nil {
		check = &otherFactoryCheck{}
		c.checks[key] = check
	}
	now := c.now()
	if !check.going && (check.started.IsZero() || now.Sub(check.started) >= c.every) {
		check.started, check.going = now, true
		c.running.Add(1)
		go c.run(key, check)
	}
	return check.answer, check.answered
}

// run is one check, bounded by the ask itself and, behind it, by the limit
// the design gives the pick. It is not tied to the pull that started it,
// which may end first.
func (c *OtherFactoryChecks) run(key otherFactoryKey, check *otherFactoryCheck) {
	defer c.running.Done()
	ctx, cancel := context.WithTimeout(context.Background(), director.ItemLiveLimit)
	defer cancel()
	answer := c.ask(ctx, key.factory, key.item)
	c.mu.Lock()
	defer c.mu.Unlock()
	check.going, check.answered, check.answer = false, true, answer
}

// wait returns once every check started so far has finished. Tests use it.
func (c *OtherFactoryChecks) wait() { c.running.Wait() }
