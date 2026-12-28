package orchestrator

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/teamclaim"
)

// movingSwitch is a record of the move a test turns on and off between polls.
type movingSwitch struct {
	mu       sync.Mutex
	underway bool
}

func (m *movingSwitch) set(underway bool) { m.mu.Lock(); m.underway = underway; m.mu.Unlock() }

func (m *movingSwitch) Underway() (runstate.Moving, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.underway {
		return runstate.Moving{}, false, nil
	}
	return runstate.Moving{
		Phase:      runstate.MovingDraining,
		CreatedBy:  runstate.MovingSupervisor{ProductID: "yoyodyne", Process: 4242},
		CreatedAt:  time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC),
		DrainLimit: 2 * time.Hour,
	}, true, nil
}

// whileMoving is the harness's pull reading the record of the move.
func whileMoving(harness *scheduleHarness, moving MovingRecords) func(context.Context) (Pull, error) {
	return func(ctx context.Context) (Pull, error) {
		pull, err := harness.open(ctx)
		pull.Moving = moving
		return pull, err
	}
}

// While the record of the move stands, the scheduler starts no run, re-run,
// recurring pass or delivery, and says why its free slot is empty in the
// closed list's words; once the record is ended every one of them starts
// again.
func TestWhileTheStateIsBeingMovedTheSchedulerStartsNoRunPassOrDelivery(t *testing.T) {
	t.Parallel()

	harness := newScheduleHarness(readyItems("yoyodyne-one")...)
	moving := &movingSwitch{underway: true}
	const endedAt = 6
	var startedAt, firedAt, deliveredAt, carriedAt []int
	harness.run = func(h *scheduleHarness, id string) (Outcome, error) {
		h.mu.Lock()
		startedAt = append(startedAt, h.sleeps)
		h.mu.Unlock()
		return h.complete(id), nil
	}
	// fire, escalate and outstanding are called with the harness's lock
	// already held, so they read its count without taking it again.
	harness.fire = func(h *scheduleHarness, _ int) (RecurringSweep, error) {
		firedAt = append(firedAt, h.sleeps)
		return RecurringSweep{}, nil
	}
	harness.escalate = func(h *scheduleHarness, _ int) (EscalationSweep, error) {
		deliveredAt = append(deliveredAt, h.sleeps)
		return EscalationSweep{}, nil
	}
	harness.outstanding = func(h *scheduleHarness) ([]CarryOutTask, error) {
		carriedAt = append(carriedAt, h.sleeps)
		return nil, nil
	}
	harness.onSleep = func(_ *scheduleHarness, sleeps int) bool {
		if sleeps == endedAt {
			moving.set(false)
		}
		return sleeps < endedAt+4
	}
	sessions := &recordedSessions{}
	scheduler := Scheduler{Open: whileMoving(harness, moving), Watching: true, Sleep: harness.sleep, besideTurns: harness.beside, Sessions: sessions, Now: harness.clock}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	for name, at := range map[string][]int{"run": startedAt, "recurring pass": firedAt, "delivery": deliveredAt, "re-run or repair": carriedAt} {
		if len(at) == 0 {
			t.Errorf("no %s started after the move ended; want it started again", name)
		}
		for _, poll := range at {
			if poll < endedAt {
				t.Errorf("a %s started at poll %d, before the move ended at %d", name, poll, endedAt)
			}
		}
	}
	blocked, ok := sessions.entered(runstate.WatchBlocked)
	if !ok || !strings.Contains(blocked.reason, runstate.MovingReason) {
		t.Fatalf("blocked transition = %+v, %t; want the move said for status and the channel", blocked, ok)
	}
	var said *runstate.EmptySlots
	for _, note := range emptySlotNotes(sessions) {
		if strings.Contains(note.Reason, runstate.MovingReason) {
			said = &note
			break
		}
	}
	if said == nil || said.Cause != ownership.EmptySlotRule {
		t.Fatalf("empty slot notes = %+v; want one naming the move as a rule keeping work out", emptySlotNotes(sessions))
	}
	if schedule.Moving != "" {
		t.Fatalf("schedule.Moving = %q after the move ended; want it cleared", schedule.Moving)
	}
}

// Where two products' supervisors run on one machine, each one's scheduler
// reads the one record at the top of the home they share, and each starts
// nothing for its own product, whichever product's supervisor began the move.
func TestEachProductOnTheMachineStartsNothingWhileTheStateIsBeingMoved(t *testing.T) {
	t.Parallel()

	store, err := runstate.NewMovingStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, wrote, err := store.Write(context.Background(), runstate.MovingAbsentOrEnded(), func(current runstate.Moving, _ bool) runstate.Moving {
		current.Phase = runstate.MovingDraining
		current.CreatedBy = runstate.MovingSupervisor{ProductID: "alpha", Process: 4242}
		current.CreatedAt = time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC)
		current.DrainLimit = 2 * time.Hour
		return current
	}); err != nil || !wrote {
		t.Fatalf("begin the move: %v, %v", wrote, err)
	}
	for _, product := range []domain.ProductID{"alpha", "beta"} {
		harness := newScheduleHarness(readyItems(string(product) + "-one")...)
		started := 0
		harness.run = func(h *scheduleHarness, id string) (Outcome, error) { started++; return h.complete(id), nil }
		scheduler := Scheduler{Open: whileMoving(harness, store), Sleep: harness.sleep, Now: harness.clock}
		schedule, err := scheduler.Schedule(context.Background())
		if err != nil {
			t.Fatalf("%s: Schedule() error = %v", product, err)
		}
		if started != 0 || schedule.Stopped != ScheduleBlocked || !strings.Contains(schedule.Blocked, runstate.MovingReason) {
			t.Fatalf("%s: started %d, stopped %q, blocked %q; want nothing started and the move said", product, started, schedule.Stopped, schedule.Blocked)
		}
	}
}

// The dispatchers read the record themselves, so a wakeup started from
// anywhere else is refused while the move stands, and nothing is claimed.
func TestWhileTheStateIsBeingMovedTheDispatchersStartNoWakeup(t *testing.T) {
	t.Parallel()

	moving := &movingSwitch{underway: true}

	sweeps := sweepStore(t)
	role := &wokenRole{}
	trigger := Trigger{Tasks: hourlyTask("sweep"), Claims: sweeps, Reports: sweeps, Roles: role, Moving: moving, Clock: recurringClock{}}
	start, err := trigger.Start(context.Background(), nil, 1)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if !strings.Contains(start.Moving, runstate.MovingReason) || len(start.Started) != 0 || len(role.messages) != 0 {
		t.Fatalf("start = %+v, messages = %v; want nothing fired and the move said", start, role.messages)
	}
	if _, found, err := sweeps.Find("a-sweep"); err != nil || found {
		t.Fatalf("Find() = %v, %v; want no claim taken while the move stands", found, err)
	}

	root := t.TempDir()
	conversations := conversationStore(t, root)
	refusedConversation(t, conversations, "product-manager", 1, correctionNow, "a refusal nobody is woken for while the move stands")
	corrected := &correctedRole{}
	corrector := Corrector{Conversations: conversations, Claims: conversations, Roles: corrected, Moving: moving, Clock: correctionClock{}}
	waiting, err := corrector.Start(context.Background(), nil)
	if err != nil {
		t.Fatalf("Corrector.Start() error = %v", err)
	}
	if waiting.Started != nil || !strings.Contains(waiting.Moving, runstate.MovingReason) || len(corrected.woken) != 0 {
		t.Fatalf("correction = %+v, woken = %v; want nobody woken and the move said", waiting, corrected.woken)
	}

	// Once the record is ended, the wakeup is owed and taken as before.
	moving.set(false)
	waiting, err = corrector.Start(context.Background(), nil)
	if err != nil || waiting.Started == nil {
		t.Fatalf("after the move: %+v, %v; want the wakeup claimed", waiting, err)
	}
}

// A move that outlasts a recurring task's interval and then ends is what kept
// the task: the miss names the move and carries no severity, so nothing is
// reported as breakage, and the task fires at the pull that finds it ended.
func TestAPassKeptByTheMovePastItsIntervalIsNoBreakage(t *testing.T) {
	t.Parallel()

	harness := newScheduleHarness()
	due := harness.clock().Add(10 * time.Minute)
	tasks := &cadencedTasks{clock: harness.clock, every: time.Hour, firedAt: due.Add(-time.Hour)}
	harness.recurring = tasks
	moving := &movingSwitch{underway: true}
	ends := due.Add(110 * time.Minute)
	harness.onSleep = func(h *scheduleHarness, _ int) bool {
		if !h.clock().Before(ends) {
			moving.set(false)
		}
		return h.clock().Before(ends.Add(10 * time.Minute))
	}
	scheduler := Scheduler{Open: whileMoving(harness, moving), Watching: true, Sleep: harness.sleep, besideTurns: harness.beside, Now: harness.clock}
	if _, err := scheduler.Schedule(context.Background()); err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	tasks.mu.Lock()
	defer tasks.mu.Unlock()
	if len(tasks.misses) != 1 || tasks.misses[0].Severity != "" || !strings.Contains(tasks.misses[0].Why, runstate.MovingReason) {
		t.Fatalf("misses = %+v, want one that names the move and carries no severity", tasks.misses)
	}
	if len(tasks.firings) != 1 || tasks.firings[0].Before(ends) {
		t.Fatalf("firings = %v, want one, once the move ended at %s", tasks.firings, ends)
	}
}

// unreadableMoving is a record of the move that cannot be read.
type unreadableMoving struct{}

func (unreadableMoving) Underway() (runstate.Moving, bool, error) {
	return runstate.Moving{}, false, errors.New("moving.json does not parse")
}

// countedTend is recordingTend counting how often it was asked.
type countedTend struct {
	recordingTend
	asked int
}

func (c *countedTend) Tend(ctx context.Context, holding teamclaim.Holding) (teamclaim.Upkeep, error) {
	c.asked++
	return c.recordingTend.Tend(ctx, holding)
}

// The claims this machine holds on the shared remote are looked after at every
// pull while the state is being moved, or while nothing can tell whether it is,
// so a run still finishing does not lose its item to another factory; and
// nothing is started.
func TestWhileTheStateIsBeingMovedTheClaimsOnTheRemoteAreStillLookedAfter(t *testing.T) {
	t.Parallel()

	for name, moving := range map[string]MovingRecords{
		"a move under way":             &movingSwitch{underway: true},
		"a record that cannot be read": unreadableMoving{},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			harness := newScheduleHarness(append(readyItems("yoyodyne-one"),
				beads.WorkItem{ID: "item-blocked", Title: "blocked", Status: "blocked", Priority: 2})...)
			harness.inFlight["run-in-flight"] = runstate.State{RunID: "run-in-flight", WorkItemID: "item-running", Status: runstate.StatusRunning}
			tend := &countedTend{}
			harness.teamClaims = tend
			started := 0
			harness.run = func(h *scheduleHarness, id string) (Outcome, error) { started++; return h.complete(id), nil }
			harness.onSleep = func(_ *scheduleHarness, sleeps int) bool { return sleeps < 3 }
			scheduler := Scheduler{Open: whileMoving(harness, moving), Watching: true, Sleep: harness.sleep, besideTurns: harness.beside, Now: harness.clock}
			schedule, err := scheduler.Schedule(context.Background())
			if err != nil {
				t.Fatalf("Schedule() error = %v", err)
			}
			if started != 0 {
				t.Fatalf("started %d run(s), want none", started)
			}
			if tend.asked != 3 {
				t.Fatalf("the claims were looked after %d time(s) over 3 pulls, want every pull", tend.asked)
			}
			if !tend.verdicts["item-running"] || !tend.verdicts["item-blocked"] || tend.verdicts["item-done"] {
				t.Fatalf("verdicts = %v, want the run in flight and the stopped item kept, and the ended one released", tend.verdicts)
			}
			if schedule.TeamClaims == nil || len(schedule.TeamClaims.Renewed) != 1 {
				t.Fatalf("schedule team claims = %#v, want the upkeep recorded", schedule.TeamClaims)
			}
		})
	}
}
