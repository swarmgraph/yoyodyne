package scheduletests

// What the scheduler chooses, how many at a time, and what it records about
// having chosen. The end-to-end test at the top is the acceptance criterion
// itself — several real runs at once, each in a worktree of its own, none of
// them force-integrated — and the rest are about the arithmetic and the
// refusals, which are cheaper to drive against a fake harness than against
// three real Git worktrees.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/directive"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/staleness"
)

// The acceptance criterion, against the real pipeline: three ready items, a
// configured capacity of two, and every run in a worktree of its own. Two
// developers are held in a rendezvous until both are inside, which is what makes
// "concurrently" an observation rather than an inference, and all three changes
// reach the target branch by fast-forward — the second and third having been
// replayed onto where the first left it rather than forced over it.
func TestSchedulerRunsSeveralEligibleItemsAtOnceInWorktreesOfTheirOwn(t *testing.T) {
	t.Parallel()

	harness := testharness.NewRealScheduleHarness(t, 2, "yoyodyne-alpha", "yoyodyne-beta", "yoyodyne-gamma")
	// Worktrees are registered and unregistered underneath these runs for the
	// whole test, by Git run outside the worktree manager and so outside its
	// registry lease. This test was one of the two seen failing intermittently
	// on a rebase that crossed another run's half-written registration, so the
	// condition is part of what it judges rather than something that has to be
	// turned on: see StartCreationLoop.
	testharness.StartCreationLoop(t, harness.Repository)
	// Two developers must be inside at once before either is let out. With a
	// capacity of one this deadlocks until the rendezvous times out, which is
	// exactly the failure the criterion is about.
	harness.DevelopersMeet(2)

	scheduler := orchestrator.Scheduler{Open: harness.Open}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 3 {
		t.Fatalf("started = %d run(s) (%s), want all three items pulled", len(schedule.Started), schedule.Render())
	}
	for _, started := range schedule.Started {
		if started.Failure != "" || started.Declined != "" {
			t.Fatalf("%s did not run: failure=%q declined=%q", started.WorkItemID, started.Failure, started.Declined)
		}
		if started.Outcome.Integration == nil {
			t.Fatalf("%s was not integrated: %#v", started.WorkItemID, started.Outcome)
		}
	}

	// Every run had its own worktree and its own branch. Sharing either is the
	// thing the design forbids outright, so it is checked rather than assumed
	// from the runs having succeeded.
	worktrees := map[string]string{}
	branches := map[string]string{}
	for _, started := range schedule.Started {
		if previous, seen := worktrees[started.Outcome.WorktreePath]; seen {
			t.Fatalf("%s and %s shared worktree %s", previous, started.WorkItemID, started.Outcome.WorktreePath)
		}
		worktrees[started.Outcome.WorktreePath] = started.WorkItemID
		if previous, seen := branches[started.Outcome.Branch]; seen {
			t.Fatalf("%s and %s shared branch %s", previous, started.WorkItemID, started.Outcome.Branch)
		}
		branches[started.Outcome.Branch] = started.WorkItemID
	}

	// The target branch carries all three changes, each promoted onto the one
	// before it. A promotion that had been forced would have left one of these
	// files behind.
	for _, id := range []string{"yoyodyne-alpha", "yoyodyne-beta", "yoyodyne-gamma"} {
		if _, err := os.Stat(filepath.Join(harness.Repository, id+".txt")); err != nil {
			t.Fatalf("%s is not on the target branch after its run integrated: %v", id, err)
		}
	}

	// Every run accounts for itself in durable state: work the harness chose
	// without a recorded reason is what the reason exists to make impossible.
	recorded, err := harness.Store.Recorded()
	if err != nil {
		t.Fatalf("Recorded() error = %v", err)
	}
	if len(recorded) != 3 {
		t.Fatalf("recorded runs = %d, want one per started item", len(recorded))
	}
	for _, state := range recorded {
		if state.Selection == nil {
			t.Fatalf("run %s (%s) recorded no reason it was selected", state.RunID, state.WorkItemID)
		}
		if state.Selection.By != runstate.SelectedByScheduler {
			t.Fatalf("run %s was selected by %q, want the scheduler", state.RunID, state.Selection.By)
		}
		if !strings.Contains(state.Selection.Reason, state.WorkItemID) {
			t.Fatalf("run %s reason = %q, want it to account for the item it chose", state.RunID, state.Selection.Reason)
		}
	}
}

// The other half of the criterion, and the case concurrency is what makes
// reachable at all: two runs started from the same base, both approved, both
// changing the same line. One of them promotes; the other finds its target
// moved and cannot replay onto it, and the conflict goes back to the developer
// that wrote the losing change, as the first of the run's reconciliation attempts, rather
// than to a person. It settles it in its own
// session and lands too.
//
// The harness still chooses nothing. What reaches the target is what the loser's
// own developer decided, judged again by the checks and by an independent
// reviewer before it was promoted — which is the difference between resolving a
// conflict and forcing one.
//
// Which of the two wins is decided by the promotion lease and is deliberately
// not asserted: what matters is that exactly one promoted first and the other
// reconciled onto it.
func TestSchedulerReturnsAConflictToTheLoserRatherThanForcingIt(t *testing.T) {
	t.Parallel()

	harness := testharness.NewRealScheduleHarness(t, 2, "yoyodyne-alpha", "yoyodyne-beta")
	// Both developers are inside before either returns, so both runs were created
	// from the same base commit: that is what makes the second promotion a
	// contended one rather than a fast-forward onto work it already had.
	harness.DevelopersMeet(2)
	harness.Develop = func(workItemID, worktree string) error {
		shared := filepath.Join(worktree, "shared.txt")
		// A worktree that already holds Git's markers is the continuation: the
		// loser has been moved onto the winner's change and is being asked to
		// reconcile with it. This developer settles it by keeping both answers,
		// which is a decision it makes rather than one anything made for it.
		if existing, err := os.ReadFile(shared); err == nil && strings.Contains(string(existing), "<<<<<<<") {
			return os.WriteFile(shared, []byte(withoutConflictMarkers(string(existing))), 0o600)
		}
		return os.WriteFile(shared, []byte(workItemID+" wrote this\n"), 0o600)
	}

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 2 {
		t.Fatalf("started = %d run(s), want both items pulled: %s", len(schedule.Started), schedule.Render())
	}

	var reconciled *orchestrator.Started
	for index := range schedule.Started {
		started := &schedule.Started[index]
		if started.Outcome.Blocked || started.Outcome.Integration == nil {
			t.Fatalf("%s did not land: %s", started.WorkItemID, schedule.Render())
		}
		if started.Outcome.Reconciliation != nil {
			reconciled = started
		}
	}
	if reconciled == nil {
		t.Fatalf("neither run reconciled anything, so nothing contended: %s", schedule.Render())
	}
	// One continuation, not a fresh run and not a person: the conflict cost the
	// loser the first of its reconciliation attempts and no repair attempt.
	if reconciled.Outcome.RepairAttempts != 0 {
		t.Fatalf("%s spent %d repair attempt(s) on one conflict", reconciled.WorkItemID, reconciled.Outcome.RepairAttempts)
	}

	// The target branch carries what the loser's developer settled on, which is
	// both answers: a promotion that had been forced through would show one of
	// them, and nothing here chose between them on anybody's behalf.
	content, err := os.ReadFile(filepath.Join(harness.Repository, "shared.txt"))
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	for _, item := range []string{"yoyodyne-alpha", "yoyodyne-beta"} {
		if !strings.Contains(string(content), item+" wrote this") {
			t.Fatalf("shared.txt = %q, want the reconciliation the loser's developer made", content)
		}
	}

	// And neither item was handed to a person, which is the whole saving.
	for _, started := range schedule.Started {
		item, err := harness.Show(context.Background(), started.WorkItemID)
		if err != nil {
			t.Fatalf("Show() error = %v", err)
		}
		if item.Status == "blocked" {
			t.Fatalf("%s was blocked: %q", item.ID, item.Notes)
		}
	}
}

// withoutConflictMarkers is how the fake developer above settles a conflict:
// both sides kept, Git's markers dropped. It is what a developer asked to
// reconcile does in the simplest case, done simply enough to assert on.
func withoutConflictMarkers(conflicted string) string {
	var kept []string
	for _, line := range strings.Split(conflicted, "\n") {
		switch {
		case strings.HasPrefix(line, "<<<<<<<"), strings.HasPrefix(line, "======="), strings.HasPrefix(line, ">>>>>>>"):
		case line == "":
		default:
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n") + "\n"
}

// A capacity of one -- the default -- serializes the work: three items still all
// run, and never two at a time.
func TestSchedulerHonorsACapacityOfOne(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two", "yoyodyne-three")...)
	harness.Capacity = 1

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 3 {
		t.Fatalf("started = %d, want every item run: %s", len(schedule.Started), schedule.Render())
	}
	if harness.Peak != 1 {
		t.Fatalf("peak concurrent runs = %d, want a configured capacity of one to be honored", harness.Peak)
	}
	if schedule.Stopped != orchestrator.ScheduleDrained {
		t.Fatalf("stopped = %q, want the queue drained", schedule.Stopped)
	}
}

// A raised capacity runs more at once, and the arithmetic accounts for the runs
// this pass has started but that have not reserved yet: a scheduler that counted
// only the recorded runs would start the same slot repeatedly.
func TestSchedulerRunsUpToTheConfiguredCapacity(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two", "yoyodyne-three", "yoyodyne-four")...)
	harness.Capacity = 3
	harness.DevelopersMeet(3)

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 4 {
		t.Fatalf("started = %d, want every item run: %s", len(schedule.Started), schedule.Render())
	}
	if harness.Peak > 3 {
		t.Fatalf("peak concurrent runs = %d, want no more than the configured capacity of 3", harness.Peak)
	}
}

// The intake hold is the operator's narrow control over work the harness chooses
// for itself, and the scheduler is the thing that chooses. Nothing is started
// and nothing is claimed.
func TestSchedulerStartsNothingWhileIntakeIsHeld(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two")...)
	harness.IntakeHold = &runstate.IntakeHold{
		SchemaVersion: runstate.IntakeHoldSchemaVersion,
		ProductID:     "yoyodyne",
		HeldAt:        time.Date(2026, 8, 19, 9, 0, 0, 0, time.UTC),
		Reason:        "the decomposition is heading somewhere odd",
	}

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 0 {
		t.Fatalf("started = %#v, want nothing chosen while intake is held", schedule.Started)
	}
	if schedule.Stopped != orchestrator.ScheduleIntakeHeld || schedule.IntakeHeld == nil {
		t.Fatalf("schedule = %#v, want the hold reported as what stopped the choosing", schedule)
	}
	if !strings.Contains(schedule.Render(), "the decomposition is heading somewhere odd") {
		t.Fatalf("rendered = %q, want the operator's own reason for the hold", schedule.Render())
	}
	// A held pass never reads the queue, so it says nothing about it rather than
	// reporting the zeroes it did not read. "0 admitted items" over a backlog
	// nobody looked at would be worse than saying nothing.
	if schedule.BacklogRead {
		t.Fatalf("schedule = %#v, want no claim about a backlog a held pass never read", schedule)
	}
	if strings.Contains(schedule.Render(), "backlog at the last pull") {
		t.Fatalf("rendered = %q, want no backlog counts from a pass that stopped before reading it", schedule.Render())
	}
}

// A hold placed while the scheduler is running stops it choosing anything more,
// and leaves what is already running alone. That is the whole difference between
// holding intake and pausing everything.
func TestSchedulerStopsChoosingWhenIntakeIsHeldMidPass(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two", "yoyodyne-three")...)
	harness.Capacity = 1
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		h.Mu.Lock()
		if len(h.Order) == 1 {
			h.IntakeHold = &runstate.IntakeHold{
				SchemaVersion: runstate.IntakeHoldSchemaVersion,
				ProductID:     "yoyodyne",
				HeldAt:        time.Date(2026, 8, 19, 9, 0, 0, 0, time.UTC),
			}
		}
		h.Mu.Unlock()
		return h.Complete(id), nil
	}

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 {
		t.Fatalf("started = %d, want the run already going to finish and nothing more chosen: %s",
			len(schedule.Started), schedule.Render())
	}
	if schedule.Started[0].Outcome.Status != runstate.StatusSucceeded {
		t.Fatalf("outcome = %#v, want the run in flight to have finished", schedule.Started[0].Outcome)
	}
	if schedule.Stopped != orchestrator.ScheduleIntakeHeld {
		t.Fatalf("stopped = %q, want the hold to be what stopped the choosing", schedule.Stopped)
	}
}

// Work an unresolved directive pauses is named and skipped rather than started
// into a pause. The pipeline stops it either way; what this saves is the slot,
// and what it adds is the directive's own words in the schedule.
func TestSchedulerSkipsWorkAnUnresolvedDirectivePauses(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two")...)
	harness.PausingDirectives["yoyodyne-one"] = []directive.Directive{{
		ID:         "directive-1",
		Kind:       directive.KindArtifact,
		Text:       "the goal is being rewritten",
		Unresolved: "which goal this item now serves",
	}}

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].WorkItemID != "yoyodyne-two" {
		t.Fatalf("started = %#v, want only the item nothing pauses", schedule.Started)
	}
	if len(schedule.Deferred) != 1 || schedule.Deferred[0].WorkItemID != "yoyodyne-one" {
		t.Fatalf("deferred = %#v, want the paused item named rather than dropped", schedule.Deferred)
	}
	if !strings.Contains(schedule.Deferred[0].Reason, "directive-1") {
		t.Fatalf("deferred reason = %q, want the directive that paused it named", schedule.Deferred[0].Reason)
	}
}

// The mis-selection this guard exists for, replayed: the architect's
// brief-promotion item, admitted and pullable and reported by the tracker as
// ready, with a free developer slot and an unattended scheduler. What it cost
// the first time was a whole run and two review rounds producing a correctly
// refused empty diff — and those rounds count against the item's cap, so a
// second mis-selection escalates work nobody ever started.
//
// So: nothing is started, and the pass says which item it passed over and why.
// Saying why is half the criterion. The item is not waiting for anything and
// never becomes pullable, so a pass that silently counted it among the unready
// would report a queue that is about to move when it is not.
func TestSchedulerNeverSelectsWorkAConversationCarries(t *testing.T) {
	t.Parallel()

	promotion := beads.WorkItem{
		ID: "yoyodyne-ifd.138", Title: "Promote the brief", Status: "open", Priority: 0,
		Executor: domain.WorkItemExecutorConversation,
	}
	harness := testharness.NewScheduleHarness(promotion)

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 0 {
		t.Fatalf("started = %#v, want nothing selected for a run that cannot execute it: %s", schedule.Started, schedule.Render())
	}
	if len(schedule.Deferred) != 1 || schedule.Deferred[0].WorkItemID != promotion.ID {
		t.Fatalf("deferred = %#v, want the item named rather than counted among the unready", schedule.Deferred)
	}
	if !strings.Contains(schedule.Deferred[0].Reason, "conversation") {
		t.Fatalf("deferred reason = %q, want what carries the work named", schedule.Deferred[0].Reason)
	}
	// The item is still admitted work in the product manager's order; what it is
	// not is pullable.
	if schedule.Admitted != 1 || schedule.Pullable != 0 {
		t.Fatalf("backlog = %d admitted, %d pullable, want it queued and unpullable", schedule.Admitted, schedule.Pullable)
	}
	if !strings.Contains(schedule.Render(), promotion.ID+" was not pulled") {
		t.Fatalf("rendered = %q, want the pass readable by an operator", schedule.Render())
	}
}

// The selection this guard exists for, replayed exactly: a queue drained to the
// bottom, and the Codex backend sitting there — open, at the lowest priority,
// reported by the tracker as ready, with a free developer slot and an unattended
// watch session. That is what happened on 2026-08-27, and it cost $34.38 for a
// run that failed at work a scope decision had put off the critical path months
// earlier. The deferral was expressed as priority 4, which reads as "last" to
// everything that pulls, so nothing about the pull was wrong.
//
// Parked, the same pass selects nothing. Draining to the bottom now finds
// nothing at the bottom, and the pass says which item it passed over and that
// releasing it is a decision rather than a wait.
func TestSchedulerNeverSelectsParkedWorkHoweverFarTheQueueDrains(t *testing.T) {
	t.Parallel()

	codex := beads.WorkItem{
		ID: "yoyodyne-ifd.6", Title: "Add the thin Codex developer and reviewer backend",
		Status: "open", Priority: 4,
		Parking: "off the critical path by the scope decision; released when a second backend is wanted",
	}
	harness := testharness.NewScheduleHarness(codex)

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 0 {
		t.Fatalf("started = %#v, want a drained queue to select nothing parked: %s", schedule.Started, schedule.Render())
	}
	if schedule.Stopped != orchestrator.ScheduleDrained {
		t.Fatalf("stopped = %q, want the pass to have drained rather than stopped for anything else", schedule.Stopped)
	}
	if len(schedule.Deferred) != 1 || schedule.Deferred[0].WorkItemID != codex.ID {
		t.Fatalf("deferred = %#v, want the parked item named rather than counted among the unready", schedule.Deferred)
	}
	// Half the criterion is saying why. Parking is not a wait: an operator told
	// only that it was not pulled would go looking for a blocker to clear.
	reason := schedule.Deferred[0].Reason
	for _, required := range []string{"parked", "however far the queue drains", "off the critical path by the scope decision"} {
		if !strings.Contains(reason, required) {
			t.Fatalf("deferred reason = %q, want it to contain %q", reason, required)
		}
	}
	// It is still admitted work in the product manager's order; what it is not is
	// pullable.
	if schedule.Admitted != 1 || schedule.Pullable != 0 {
		t.Fatalf("backlog = %d admitted, %d pullable, want it queued and unpullable", schedule.Admitted, schedule.Pullable)
	}
	if !strings.Contains(schedule.Render(), codex.ID+" was not pulled") {
		t.Fatalf("rendered = %q, want the pass readable by an operator", schedule.Render())
	}
}

// Parking one item does not stop the pass: the slot goes to the next thing in
// the order rather than being spent on it or idled beside it. This is the other
// half of the parked set staying out of reach — a scheduler that stalled on a
// parked item would be a worse failure than the one it replaced.
func TestSchedulerCarriesOnPastParkedWork(t *testing.T) {
	t.Parallel()

	parked := beads.WorkItem{
		ID: "yoyodyne-ifd.77", Title: "First-class external configuration",
		Status: "open", Priority: 0,
		Parking: "deferred until team mode is scoped",
	}
	ordinary := beads.WorkItem{ID: "yoyodyne-ifd.188", Title: "Parked work is unschedulable", Status: "open", Priority: 1}
	harness := testharness.NewScheduleHarness(parked, ordinary)

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].WorkItemID != ordinary.ID {
		t.Fatalf("started = %#v, want the pass to carry on past the parked item: %s", schedule.Started, schedule.Render())
	}
	if schedule.Stopped != orchestrator.ScheduleDrained {
		t.Fatalf("stopped = %q, want the pass to have drained", schedule.Stopped)
	}
}

// A machine that refuses to start any run, here for a dirty primary checkout,
// holds back new work and still closes an item whose document has landed.
func TestAConversationsItemWhoseDesignLandedIsClosedWhileTheMachineRefusesRuns(t *testing.T) {
	t.Parallel()

	landed := testharness.ArchitectItemLanded()
	harness := testharness.NewScheduleHarness(landed, beads.WorkItem{ID: "yoyodyne-one", Title: "Ready work", Status: "open", Priority: 2})
	harness.Dirty = []string{"internal/orchestrator/schedule.go"}
	sweep := &testharness.LandedOnPull{Harness: harness, Landed: map[string]bool{landed.ID: true}}
	harness.Landings = sweep

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Stopped != orchestrator.ScheduleBlocked || len(schedule.Started) != 0 {
		t.Fatalf("schedule = %#v, want nothing started while runs cannot start", schedule)
	}
	if len(schedule.Landed) != 1 || schedule.Landed[0].WorkItemID != landed.ID {
		t.Fatalf("landed = %#v, want the item closed although runs could not start", schedule.Landed)
	}
}

// A marked item does not stop the pass: the slot it would have taken goes to the
// next thing in the order rather than being spent on it or idled beside it.
func TestSchedulerCarriesOnPastWorkAConversationCarries(t *testing.T) {
	t.Parallel()

	promotion := beads.WorkItem{
		ID: "yoyodyne-ifd.138", Title: "Promote the brief", Status: "open", Priority: 0,
		Executor: domain.WorkItemExecutorConversation,
	}
	ordinary := beads.WorkItem{ID: "yoyodyne-ifd.144", Title: "Mark them", Status: "open", Priority: 1}
	harness := testharness.NewScheduleHarness(promotion, ordinary)

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].WorkItemID != ordinary.ID {
		t.Fatalf("started = %#v, want the pass to carry on to the next item: %s", schedule.Started, schedule.Render())
	}
	if schedule.Stopped != orchestrator.ScheduleDrained {
		t.Fatalf("stopped = %q, want the pass to have drained", schedule.Stopped)
	}
}

// The failure this guard exists for, replayed: an epic and the child that
// carries its execution both sitting ready, and a pass with room for both. The
// tracker reports both as pullable and the reservation sees two different items,
// so nothing downstream would have stopped two developers making the same change
// -- and the second of them would have met the first at integration.
func TestSchedulerLeavesAnEpicItsOpenChildrenAlreadyCover(t *testing.T) {
	t.Parallel()

	epic := beads.WorkItem{ID: "yoyodyne-epic", Title: "Rewrite the README", Status: "open", Priority: 1}
	child := beads.WorkItem{ID: "yoyodyne-epic.2", Title: "Rewrite the README", Status: "open", Priority: 1, Parent: epic.ID}
	harness := testharness.NewScheduleHarness(epic, child)
	harness.Capacity = 2

	// One pass with room for both is the whole of the failure: the epic is first
	// in the order, so a scheduler that did not know it was a container would have
	// started it — and started the child beside it.
	schedule, err := orchestrator.Scheduler{Open: harness.Open, Limit: 1}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].WorkItemID != child.ID {
		t.Fatalf("started = %#v, want only the child that carries the work: %s", schedule.Started, schedule.Render())
	}
	// The skip is named against the item like any other selection decision, and
	// it names where the execution went: a container left in the queue is only
	// legible if the report says what is covering it.
	if len(schedule.Deferred) != 1 || schedule.Deferred[0].WorkItemID != epic.ID {
		t.Fatalf("deferred = %#v, want the covered epic named rather than silently dropped", schedule.Deferred)
	}
	if !strings.Contains(schedule.Deferred[0].Reason, child.ID) {
		t.Fatalf("deferred reason = %q, want the child that covers it named", schedule.Deferred[0].Reason)
	}
	if !strings.Contains(schedule.Render(), epic.ID+" was not pulled") {
		t.Fatalf("rendered = %q, want the skip readable by an operator", schedule.Render())
	}
}

// The same guard against a shape a tracker can hand it. The pair above states
// its parentage as a field; this one states it only as a parent-child edge,
// which is what the tracker's own export does — carrying no parent field on any
// item in it — and a guard that read only the field would see such a store as a
// backlog with nothing decomposed in it.
//
// The identifiers are yoyodyne-ifd.121's because that is the decomposition the
// guard was written for, not because this reading is what failed on it: nothing
// keyed on parentage was in the tree when those two runs were started. See
// docs/history/diagnoses/yoyodyne-ifd-273-121-double-run-mechanism.md.
func TestSchedulerLeavesAnEpicCoveredByAChildTheTrackerStatesAsAnEdge(t *testing.T) {
	t.Parallel()

	epic := beads.WorkItem{
		ID: "yoyodyne-ifd.121", Title: "Docs architecture: a readable README", Status: "open", Priority: 1,
	}
	child := beads.WorkItem{
		ID: "yoyodyne-ifd.121.2", Title: "Execute the README split", Status: "open", Priority: 1,
		Dependencies: []beads.Dependency{
			{IssueID: "yoyodyne-ifd.121.2", ID: epic.ID, Type: "parent-child"},
		},
	}
	harness := testharness.NewScheduleHarness(epic, child)
	harness.Capacity = 2

	schedule, err := orchestrator.Scheduler{Open: harness.Open, Limit: 1}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if child.Parent != "" {
		t.Fatalf("child parent field = %q, want the shape the tracker states, which sets none", child.Parent)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].WorkItemID != child.ID {
		t.Fatalf("started = %#v, want only the child that carries the work: %s", schedule.Started, schedule.Render())
	}
	if len(schedule.Deferred) != 1 || schedule.Deferred[0].WorkItemID != epic.ID {
		t.Fatalf("deferred = %#v, want the covered epic named rather than silently dropped", schedule.Deferred)
	}
	if !strings.Contains(schedule.Deferred[0].Reason, child.ID) {
		t.Fatalf("deferred reason = %q, want the child that covers it named", schedule.Deferred[0].Reason)
	}
}

// The shape of the double-run as it actually happened, rather than of the cause
// that was recorded for it. From the two runs' own durable state: the scheduler
// pulled yoyodyne-ifd.121.2 at 2026-08-20T06:05:34Z as position 1 of 48, and
// twenty minutes later pulled the epic yoyodyne-ifd.121 at 06:25:43Z as position
// 2, while that first run was still going — it ended at 06:47:15Z. Both were
// started from the same base commit, which carried nothing keyed on parentage in
// either direction; the coverage guard landed 12h43m after that second pull. So
// the failure was the absence of a guard, and this is what the one that exists
// now does when handed that pull.
//
// Three things about that pull have to be together for it to be the observed
// one, and each is a separate way through the guard:
//
//   - the child is claimed rather than queued, so a reading of the queue alone
//     cannot see it;
//   - its parentage is stated only as an edge, so a reading of the parent field
//     alone cannot see it; and
//   - the epic carries a parent-child edge of its own, pointing up at the root
//     epic it belongs to, so a reading that took an edge's ends the other way
//     round would defer the child and run the epic — the double-run over again
//     with the two runs swapped.
func TestSchedulerLeavesTheEpicWhoseClaimedChildIsTheOneThe121DoubleRunStarted(t *testing.T) {
	t.Parallel()

	const root = "yoyodyne-ifd"
	epic := beads.WorkItem{
		ID: "yoyodyne-ifd.121", Title: "Docs architecture: a readable README", Status: "open", Priority: 2,
		Dependencies: []beads.Dependency{
			{IssueID: "yoyodyne-ifd.121", ID: root, Type: "parent-child"},
		},
	}
	child := beads.WorkItem{
		ID: "yoyodyne-ifd.121.2", Title: "Execute the README split", Status: "in_progress", Priority: 2,
		Dependencies: []beads.Dependency{
			{IssueID: "yoyodyne-ifd.121.2", ID: epic.ID, Type: "parent-child"},
		},
	}
	harness := testharness.NewScheduleHarness(epic, child)
	harness.Capacity = 2
	harness.InFlight[child.ID] = runstate.State{
		RunID: "run-44940ec3d71cdbc6e47e39745fedf15f", WorkItemID: child.ID, Status: runstate.StatusRunning,
	}

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	// The whole of the failure: a second developer run of the same scope, beside
	// the one already going.
	if len(schedule.Started) != 0 {
		t.Fatalf("started = %#v, want nothing started beside the run already carrying this scope: %s",
			schedule.Started, schedule.Render())
	}
	if len(schedule.Deferred) != 1 || schedule.Deferred[0].WorkItemID != epic.ID {
		t.Fatalf("deferred = %#v, want the epic named as covered by the run in flight under it", schedule.Deferred)
	}
	if !strings.Contains(schedule.Deferred[0].Reason, child.ID) {
		t.Fatalf("deferred reason = %q, want the child that covers it named", schedule.Deferred[0].Reason)
	}
	// And not the other way round, which is what a mirrored reading of the edges
	// would produce from this same pull.
	for _, deferred := range schedule.Deferred {
		if deferred.WorkItemID == child.ID {
			t.Fatalf("deferred = %#v, want the child left alone: it is the work, and its own edge points up at %s",
				schedule.Deferred, epic.ID)
		}
	}
}

// What covers an item is an unfinished child, whatever slice of the tracker it
// is in. A blocked child is work somebody will release; a claimed one is a run
// in flight over the very same change, and it is the case a reading of the queue
// alone would miss, because a claimed item has left the queue.
func TestSchedulerLeavesAnEpicItsUnfinishedChildrenCoverWhereverTheySit(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name        string
		childStatus string
	}{
		{name: "a child waiting on a blocker", childStatus: "blocked"},
		{name: "a child somebody is already running", childStatus: "in_progress"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			epic := beads.WorkItem{ID: "yoyodyne-epic", Title: "Rewrite the README", Status: "open", Priority: 1}
			child := beads.WorkItem{ID: "yoyodyne-epic.2", Title: "Rewrite the README", Status: test.childStatus, Priority: 1, Parent: epic.ID}
			other := beads.WorkItem{ID: "yoyodyne-other", Title: "Something else", Status: "open", Priority: 2}
			harness := testharness.NewScheduleHarness(epic, child, other)
			harness.Capacity = 2

			schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
			if err != nil {
				t.Fatalf("Schedule() error = %v", err)
			}
			if len(schedule.Started) != 1 || schedule.Started[0].WorkItemID != other.ID {
				t.Fatalf("started = %#v, want the epic left to its child: %s", schedule.Started, schedule.Render())
			}
			if len(schedule.Deferred) != 1 || schedule.Deferred[0].WorkItemID != epic.ID {
				t.Fatalf("deferred = %#v, want the epic named as covered", schedule.Deferred)
			}
			if !strings.Contains(schedule.Deferred[0].Reason, child.ID) {
				t.Fatalf("deferred reason = %q, want the child that covers it named", schedule.Deferred[0].Reason)
			}
		})
	}
}

// Coverage is read from the tracker at every pull rather than remembered, so it
// is a state an item is in rather than a mark it carries: an item stops being
// covered when its last unfinished child leaves, and is ordinary work again.
// What the guard does not do is retire an item permanently -- a parent whose one
// child has closed while it stayed open is common, and holding it back forever
// would strand real work behind a decomposition that finished.
func TestSchedulerPullsAContainerOnceItsChildrenHaveLeftTheBacklog(t *testing.T) {
	t.Parallel()

	epic := beads.WorkItem{ID: "yoyodyne-epic", Title: "Rewrite the README", Status: "open", Priority: 1}
	child := beads.WorkItem{ID: "yoyodyne-epic.2", Title: "Rewrite the README", Status: "open", Priority: 1, Parent: epic.ID}
	harness := testharness.NewScheduleHarness(epic, child)

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if pulled := harness.PullOrder(); len(pulled) != 2 || pulled[0] != child.ID || pulled[1] != epic.ID {
		t.Fatalf("pulled = %v, want the child first and the parent only once its run had closed it: %s",
			pulled, schedule.Render())
	}
	// The deferral is what the pass said while the epic was covered, and it is
	// said once: the item is skipped for as long as the cover lasts, not reported
	// once per pull that skips it.
	if len(schedule.Deferred) != 1 || schedule.Deferred[0].WorkItemID != epic.ID {
		t.Fatalf("deferred = %#v, want the coverage said once rather than once per pull", schedule.Deferred)
	}
}

// Dependencies are the tracker's answer rather than the scheduler's guess: an
// admitted item the tracker does not report as ready is left in the queue,
// however high its priority.
func TestSchedulerLeavesWorkTheTrackerDoesNotReportAsReady(t *testing.T) {
	t.Parallel()

	blocked := beads.WorkItem{ID: "yoyodyne-blocked", Title: "Blocked", Status: "open", Priority: 0}
	ready := beads.WorkItem{ID: "yoyodyne-ready", Title: "Ready", Status: "open", Priority: 2}
	harness := testharness.NewScheduleHarness(blocked, ready)
	harness.ReadyItems = map[string]bool{ready.ID: true}

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].WorkItemID != ready.ID {
		t.Fatalf("started = %#v, want only the item the tracker reports as pullable", schedule.Started)
	}
	// The unready item is accounted for by the counts rather than by a line of its
	// own. Both halves matter: naming every unready item would print a line per
	// backlog entry on every pass, and reporting nothing at all would leave a
	// backlog full of unpullable work indistinguishable from an empty one.
	if len(schedule.Deferred) != 0 {
		t.Fatalf("deferred = %#v, want an unready item left to the counts", schedule.Deferred)
	}
	// The counts are the last pull's, which is deliberately the reading an
	// operator wants from a finished pass: the ready item ran and left the queue,
	// so what is left is the one item nothing can pull -- which is the answer to
	// "why did it stop with work still admitted?".
	if schedule.Admitted != 1 || schedule.Pullable != 0 {
		t.Fatalf("admitted = %d, pullable = %d, want the item nothing can pull still counted",
			schedule.Admitted, schedule.Pullable)
	}
	if !strings.Contains(schedule.Render(), "1 admitted item(s), 0 of them ready to pull") {
		t.Fatalf("rendered = %q, want the backlog counted in what an operator reads", schedule.Render())
	}
}

// An item another process already has in flight is not started a second time.
// The reservation refuses it anyway; what this checks is that the scheduler does
// not spend a slot finding that out.
func TestSchedulerLeavesWorkAlreadyInFlightAlone(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two")...)
	harness.Capacity = 2
	harness.InFlight["yoyodyne-one"] = runstate.State{
		RunID: "run-elsewhere", WorkItemID: "yoyodyne-one", Status: runstate.StatusRunning,
	}

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].WorkItemID != "yoyodyne-two" {
		t.Fatalf("started = %#v, want the item nobody else is running", schedule.Started)
	}
	// A run in flight is not a deferral: the item was chosen already, by whoever
	// is running it, and `yoyo status` is where that run is read. What this pass
	// owes is the slot arithmetic that explains its own choices.
	if len(schedule.Deferred) != 0 {
		t.Fatalf("deferred = %#v, want a run in flight left to the slot counts", schedule.Deferred)
	}
	if schedule.Occupied < 1 {
		t.Fatalf("occupied = %d, want the run another process holds counted against capacity", schedule.Occupied)
	}
}

// Every developer slot held by somebody else leaves the scheduler nothing to
// start and nothing to wait for, so it says so rather than spinning.
func TestSchedulerStopsWhenEveryDeveloperSlotIsHeldElsewhere(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	harness.Capacity = 1
	harness.InFlight["yoyodyne-elsewhere"] = runstate.State{
		RunID: "run-elsewhere", WorkItemID: "yoyodyne-elsewhere", Status: runstate.StatusRunning,
	}

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	// The stop reason is the whole account here: no item is named, because what
	// kept this one out was the machine being full rather than anything about it.
	if len(schedule.Started) != 0 || len(schedule.Deferred) != 0 || schedule.Stopped != orchestrator.ScheduleCapacityFull {
		t.Fatalf("schedule = %#v, want the full capacity reported rather than an empty queue", schedule)
	}
}

// The configuration is re-read at every pull, so a capacity raised while the
// scheduler is running takes effect at the next selection rather than at the
// next restart.
func TestSchedulerReadsTheConfigurationAtEveryPull(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two", "yoyodyne-three")...)
	harness.Capacity = 1
	// The operator raises the limit after the first pull, which is the case the
	// design question was actually about.
	harness.OnPull = func(h *testharness.ScheduleHarness, pulls int) {
		if pulls == 1 {
			h.Capacity = 3
		}
	}
	harness.DevelopersMeet(2)

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if harness.Pulls < 2 {
		t.Fatalf("pulls = %d, want the configuration read more than once", harness.Pulls)
	}
	if len(schedule.Started) != 3 {
		t.Fatalf("started = %d, want every item run: %s", len(schedule.Started), schedule.Render())
	}
}

// Staleness reports and decides nothing. An item whose goal was amended after it
// was admitted is pulled exactly as it would have been, and the change is
// written into the reason the run records, where somebody reading what the
// harness chose can see it.
func TestSchedulerPullsStaleWorkAndRecordsWhatChangedUnderIt(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	harness.StaleItems = []staleness.WorkItem{{
		ID:         "yoyodyne-one",
		ArtifactID: "v1-goals",
		Changes: []staleness.Change{{
			ArtifactID: "v1-goals",
			Action:     "amended",
			By:         domain.RoleProductManager,
			Reason:     "the second goal was narrowed",
		}},
	}}

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 {
		t.Fatalf("started = %#v, want stale work pulled rather than withheld", schedule.Started)
	}
	reason := harness.SelectionFor("yoyodyne-one").Reason
	if !strings.Contains(reason, "v1-goals") || !strings.Contains(reason, "the second goal was narrowed") {
		t.Fatalf("reason = %q, want what changed upstream named in it", reason)
	}
	if !strings.Contains(reason, "held nothing back") {
		t.Fatalf("reason = %q, want it stated that staleness decided nothing", reason)
	}
}

// A staleness reading that fails costs the recorded reasons a sentence and costs
// the pass nothing else.
func TestSchedulerSchedulesWhenStalenessCannotBeRead(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	harness.StaleErr = errors.New("the artifact home is unreadable")

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 {
		t.Fatalf("started = %#v, want the pass to carry on without a staleness reading", schedule.Started)
	}
	if !strings.Contains(schedule.StalenessProblem, "the artifact home is unreadable") {
		t.Fatalf("staleness problem = %q, want the failed reading named", schedule.StalenessProblem)
	}
}

// Two schedulers racing for the last slot is the design working, so a
// reservation that lost is reported as declined rather than as a failed run, and
// the pass exits zero.
func TestSchedulerReportsALostRaceAsDeclinedRatherThanFailed(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		h.Close(id)
		return orchestrator.Outcome{WorkItemID: id}, fmt.Errorf("reserve developer run: %w", runstate.CapacityError{Limit: 1, Active: 1})
	}

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].Declined == "" {
		t.Fatalf("started = %#v, want the lost race recorded as declined", schedule.Started)
	}
	if schedule.Started[0].Failure != "" || schedule.Failed() {
		t.Fatalf("schedule = %#v, want a lost race not to be a failure", schedule)
	}
}

// A run that failed is a failed run, and it does not stop the pass choosing
// others: what stops the choosing is the operator holding intake, not one item
// going wrong.
func TestSchedulerCarriesOnAfterOneRunFails(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two")...)
	harness.Capacity = 1
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		h.Close(id)
		if id == "yoyodyne-one" {
			return orchestrator.Outcome{WorkItemID: id, Status: runstate.StatusFailed}, errors.New("the checks did not pass")
		}
		return h.Complete(id), nil
	}

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 2 {
		t.Fatalf("started = %d, want a failed run not to stop the pass: %s", len(schedule.Started), schedule.Render())
	}
	if schedule.Started[0].Failure == "" || !schedule.Failed() {
		t.Fatalf("schedule = %#v, want the failed run reported as a failure", schedule)
	}
}

// A pull that cannot be made stops the choosing and does not abandon the runs
// already going: a scheduler that returned with work in flight would leave runs
// nothing in its own report accounts for.
func TestSchedulerWaitsOutStartedRunsWhenAPullFails(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two")...)
	harness.Capacity = 1
	released := make(chan struct{})
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		<-released
		return h.Complete(id), nil
	}
	// The pull after the one that started the run is the one that fails, so what
	// the scheduler is holding when it stops is a run of its own still going.
	harness.OnPull = func(h *testharness.ScheduleHarness, pulls int) {
		if pulls == 1 {
			h.OpenErr = errors.New("the configuration is unreadable")
			close(released)
		}
	}

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err == nil || !strings.Contains(err.Error(), "the configuration is unreadable") {
		t.Fatalf("Schedule() error = %v, want the failed pull reported", err)
	}
	if schedule.Stopped != orchestrator.ScheduleUnreadable {
		t.Fatalf("stopped = %q, want the unreadable pull named", schedule.Stopped)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].Outcome.Status != runstate.StatusSucceeded {
		t.Fatalf("started = %#v, want the run already going to have been waited out", schedule.Started)
	}
}

// An operator watching a pass wants a number; an unattended one wants the queue
// drained. The bound is respected exactly.
func TestSchedulerStopsAtTheRequestedLimit(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two", "yoyodyne-three")...)
	harness.Capacity = 3

	schedule, err := orchestrator.Scheduler{Open: harness.Open, Limit: 2}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 2 || schedule.Stopped != orchestrator.ScheduleLimitReached {
		t.Fatalf("schedule = %#v, want exactly the requested number of runs", schedule)
	}
}

// An empty backlog is an answer rather than a failure.
func TestSchedulerReportsAnEmptyQueue(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness()

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 0 || schedule.Stopped != orchestrator.ScheduleDrained {
		t.Fatalf("schedule = %#v, want an empty queue reported as drained", schedule)
	}
	if !strings.Contains(schedule.Render(), orchestrator.ScheduleDrained) {
		t.Fatalf("rendered = %q, want it to say why nothing was started", schedule.Render())
	}
	// An empty backlog that was actually read is a different fact from one that
	// was not, and the emptiness is only reported because this pass looked.
	if !schedule.BacklogRead || schedule.Admitted != 0 {
		t.Fatalf("schedule = %#v, want an emptiness this pass actually read", schedule)
	}
	if !strings.Contains(schedule.Render(), "0 admitted item(s), 0 of them ready to pull") {
		t.Fatalf("rendered = %q, want the empty backlog counted", schedule.Render())
	}
}

// The order is the product manager's: highest priority first, and a lower
// priority never promoted past one because it happened to be listed earlier.
func TestSchedulerPullsInTheProductManagersOrder(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(
		beads.WorkItem{ID: "yoyodyne-low", Title: "Low", Status: "open", Priority: 3},
		beads.WorkItem{ID: "yoyodyne-high", Title: "High", Status: "open", Priority: 0},
		beads.WorkItem{ID: "yoyodyne-middle", Title: "Middle", Status: "open", Priority: 1},
	)
	harness.Capacity = 1

	if _, err := (orchestrator.Scheduler{Open: harness.Open}).Schedule(context.Background()); err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	want := []string{"yoyodyne-high", "yoyodyne-middle", "yoyodyne-low"}
	if strings.Join(harness.PullOrder(), ",") != strings.Join(want, ",") {
		t.Fatalf("pull order = %v, want %v", harness.PullOrder(), want)
	}
}

// A scheduler with nothing to open is refused rather than reporting a queue it
// never read, and so is one asked to start a negative number of runs.
func TestSchedulerRefusesAPassItCannotMake(t *testing.T) {
	t.Parallel()

	if _, err := (orchestrator.Scheduler{}).Schedule(context.Background()); err == nil {
		t.Fatal("Schedule() error = nil, want a scheduler with no way to pull refused")
	}
	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	if _, err := (orchestrator.Scheduler{Open: harness.Open, Limit: -1}).Schedule(context.Background()); err == nil {
		t.Fatal("Schedule() error = nil, want a negative limit refused")
	}
}

// A pull missing a collaborator is refused rather than half-used, because a
// scheduler that could not read the intake hold would be choosing work under a
// hold it never saw.
func TestSchedulerRefusesAnIncompletePull(t *testing.T) {
	t.Parallel()

	scheduler := orchestrator.Scheduler{Open: func(context.Context) (orchestrator.Pull, error) { return orchestrator.Pull{Capacity: 1}, nil }}
	schedule, err := scheduler.Schedule(context.Background())
	if err == nil {
		t.Fatal("Schedule() error = nil, want an incomplete pull refused")
	}
	if schedule.Stopped != orchestrator.ScheduleUnreadable {
		t.Fatalf("stopped = %q, want the unusable pull named", schedule.Stopped)
	}
}
