package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

// quickBench is one role's pass, or one program manager instance's, pulled a
// minute at a time.
type quickBench struct {
	t       *testing.T
	clock   *movingRecurringClock
	store   *runstate.SweepStore
	role    *wokenRole
	trigger Trigger
}

func newQuickBench(t *testing.T, instances bool) *quickBench {
	t.Helper()
	b := &quickBench{t: t, clock: &movingRecurringClock{now: recurringNow}, store: sweepStore(t), role: &wokenRole{}}
	b.trigger = Trigger{Tasks: hourlyTask("sweep"), Claims: b.store, Reports: b.store, Roles: b.role, Clock: b.clock}
	if instances {
		b.trigger.Tasks, b.trigger.Instances = nil, instance(time.Hour)
	}
	return b
}

// workLeft is a turn that says there is more to do, having changed those items.
func workLeft(items ...string) scriptedTurn {
	return scriptedTurn{result: &sweep.Result{Status: sweep.StatusMore, Summary: "more to do"}, actedOn: items}
}

// pass is one pull a minute after the last, and the pass it took, where it took
// one that the role answered with those turns.
func (b *quickBench) pass(answers ...scriptedTurn) *runstate.Sweep {
	b.t.Helper()
	b.clock.now = b.clock.now.Add(time.Minute)
	b.role.answers = answers
	fired, err := b.trigger.Fire(context.Background())
	if err != nil {
		b.t.Fatal(err)
	}
	if len(fired.Fired) == 0 {
		return nil
	}
	recorded, _, err := b.store.List()
	if err != nil {
		b.t.Fatal(err)
	}
	return &recorded[len(recorded)-1]
}

// A pass that ended early or at its limit with more to do is followed within a
// minute; one that finished, or failed, is not.
func TestAPassWithMoreToDoIsFollowedAtOnce(t *testing.T) {
	t.Parallel()
	missing := scriptedTurn{missing: true}
	for name, test := range map[string]struct {
		turns  []scriptedTurn
		reason runstate.QuickStartReason
	}{
		"at the limit":      {[]scriptedTurn{workLeft("a"), workLeft("a"), workLeft("a")}, runstate.QuickTurnLimit},
		"ended early":       {[]scriptedTurn{workLeft("a"), missing, missing}, runstate.QuickEndedEarly},
		"finished":          {[]scriptedTurn{{result: complete("done"), actedOn: []string{"a"}}}, ""},
		"gave no report":    {[]scriptedTurn{missing}, ""},
		"limit on instance": {[]scriptedTurn{}, runstate.QuickTurnLimit},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			onInstance := name == "limit on instance"
			b := newQuickBench(t, onInstance)
			turns := test.turns
			if onInstance {
				for range (config.RecurringTask{}).Turns() {
					turns = append(turns, workLeft("a"))
				}
			}
			if first := b.pass(turns...); first == nil || first.QuickStart != nil {
				t.Fatalf("first pass = %+v, want an ordinary one", first)
			}
			next := b.pass(scriptedTurn{result: complete("done")})
			switch {
			case test.reason == "" && next != nil:
				t.Fatalf("next pass = %+v, want the usual wait", next)
			case test.reason != "" && (next == nil || next.QuickStart == nil || next.QuickStart.Reason != test.reason || next.QuickStart.InARow != 1):
				t.Fatalf("next pass = %+v, want one started for %s", next, test.reason)
			}
		})
	}
}

// After three quick starts in a row, or one that carried nothing out, the usual
// wait applies until a pass has started in the usual way.
func TestQuickStartsGiveWayToTheUsualWait(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		does  []string
		quick int
	}{
		"three in a row":      {[]string{"yoyodyne-one"}, runstate.MaxQuickStarts},
		"carried nothing out": {nil, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newQuickBench(t, false)
			full := []scriptedTurn{workLeft(test.does...), workLeft(), workLeft()}
			b.pass(full...)
			started := 0
			for range 50 {
				if b.pass(full...) != nil {
					started++
				}
			}
			if started != test.quick {
				t.Fatalf("%d passes started without the usual wait, want %d", started, test.quick)
			}
			b.clock.now = b.clock.now.Add(time.Hour)
			if usual := b.pass(full...); usual == nil || usual.QuickStart != nil {
				t.Fatalf("pass = %+v, want one started by the clock", usual)
			}
			if again := b.pass(full...); again == nil || again.QuickStart == nil || again.QuickStart.InARow != 1 {
				t.Fatalf("pass = %+v, want the count started again after it", again)
			}
		})
	}
}

// A quick start is held by what holds an ordinary one, and goes once it lifts.
func TestAQuickStartObeysThePauseAndTheLimits(t *testing.T) {
	t.Parallel()
	resets := recurringNow.Add(30 * time.Minute)
	for name, hold := range map[string]func(*quickBench) func(){
		"the operator's pause": func(b *quickBench) func() {
			b.trigger.Holds = pausedHolds{hold: runstate.OperatorHold{HeldAt: recurringNow}, held: true}
			return func() { b.trigger.Holds = nil }
		},
		"a provider's usage limit": func(b *quickBench) func() {
			b.trigger.UsageLimits = conversationRefusal(b.t, recurringNow, &resets)
			b.trigger.Endpoint, b.trigger.UnknownResetProbe = opusRoles, 30*time.Minute
			return func() { b.clock.now = resets }
		},
		"which work may start a pass": func(b *quickBench) func() {
			b.trigger.MayStart = func(maystart.Start) maystart.Decision { return maystart.Decision{Answer: maystart.MayNot} }
			return func() { b.trigger.MayStart = nil }
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newQuickBench(t, false)
			b.pass(workLeft("a"), workLeft(), workLeft())
			lift := hold(b)
			if held := b.pass(scriptedTurn{result: complete("done")}); held != nil {
				t.Fatalf("pass = %+v, want none while it is held", held)
			}
			lift()
			if next := b.pass(scriptedTurn{result: complete("done")}); next == nil || next.QuickStart == nil {
				t.Fatalf("pass = %+v, want it started once nothing holds it", next)
			}
		})
	}
	// Nor is a second pass started into the role's conversation while one runs.
	b := newQuickBench(t, false)
	b.pass(workLeft("a"), workLeft(), workLeft())
	start, err := b.trigger.Start(context.Background(), map[string]bool{roleConversationKey(domain.RoleDevelopmentManager): true}, MaxConcurrentFirings)
	if err != nil || len(start.Started) != 0 {
		t.Fatalf("Start() = %+v, %v; want nothing started beside a pass in flight", start, err)
	}
}

// While epic mode is on, two events waiting on a role start its next pass at
// once, and one does only where the last pass left more to do.
func TestEventsWaitingOnARoleStartItsNextPassAtOnce(t *testing.T) {
	t.Parallel()
	architect := domain.RoleArchitect
	for name, test := range map[string]struct {
		events int
		more   bool
		quick  bool
	}{"two waiting": {2, false, true}, "one waiting": {1, false, false}, "one waiting and more to do": {1, true, true}, "none waiting and more to do": {0, true, false}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newWakeBench(t)
			b.role.more = test.more
			first := event("a design to write", architect)
			b.owe(first)
			b.pull(recurringNow)
			if woken := b.pull(recurringNow.Add(epicwake.Gather)); len(woken) != 1 {
				t.Fatalf("woke %v, want the architect", woken)
			}
			b.owe([]epicwake.Event{first, event("a ruling to make", architect)}[:test.events]...)
			woken := b.pull(recurringNow.Add(epicwake.Gather + time.Minute))
			if (len(woken) == 1) != test.quick {
				t.Fatalf("a minute later woke %v, want a pass started: %v", woken, test.quick)
			}
		})
	}
}

// An instance its events alone wake is followed at once for the work it left,
// with no new event and inside the minimum between its passes; one with no
// triggers passes only when it is asked for, whatever its last pass left.
func TestAnInstanceWithNoScheduleIsFollowedOnlyWhereItHasTriggers(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		on    []config.TriggerEvent
		quick bool
	}{"woken by events": {[]config.TriggerEvent{config.TriggerLandings}, true}, "no triggers": {nil, false}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newQuickBench(t, true)
			b.pass(append([]scriptedTurn{workLeft("a"), workLeft()}, scriptedTurn{missing: true}, scriptedTurn{missing: true})...)
			b.trigger.Instances = instance(0, test.on...)
			next := b.pass(scriptedTurn{result: complete("done")})
			if (next != nil) != test.quick || (next != nil && next.QuickStart == nil) {
				t.Fatalf("next pass = %+v, want one started at once: %v", next, test.quick)
			}
		})
	}
}
