package orchestrator

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A pass a restart onto a new build cut off part-way is taken first by the
// session that comes back, ahead of a pass that has waited as long or longer
// and was not cut off. With one place free, only the cut-off pass is claimed.
func TestAPassARestartCutOffIsTakenFirstOnTheNewBuild(t *testing.T) {
	t.Parallel()

	store := sweepStore(t)
	ctx := context.Background()
	tasks := map[string]config.RecurringTask{
		"a-sweep":        {Role: domain.RoleDevelopmentManager, Every: config.Duration(time.Hour), Enabled: true, Prompt: "sweep", MaxTurns: 3},
		"architect-pass": {Role: domain.RoleArchitect, Every: config.Duration(time.Hour), Enabled: true, Prompt: "pass", MaxTurns: 3},
	}
	// The development manager's pass has been due longest: it last fired three
	// hours ago. The architect's fired two hours ago and was cut off by the
	// restart, so it is owed.
	if _, err := store.Claim(ctx, "a-sweep", time.Hour, recurringNow.Add(-3*time.Hour)); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if _, err := store.Claim(ctx, "architect-pass", time.Hour, recurringNow.Add(-2*time.Hour)); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if _, err := store.Owe(ctx, "architect-pass", "stopped part-way for a restart"); err != nil {
		t.Fatalf("Owe() error = %v", err)
	}
	trigger := Trigger{Tasks: tasks, Claims: store, Reports: store, Roles: &wokenRole{}, Clock: recurringClock{}}

	start, err := trigger.Start(ctx, nil, 1)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if len(start.Started) != 1 || start.Started[0].Task != "architect-pass" {
		t.Fatalf("started = %+v, want the pass the restart cut off taken first", start.Started)
	}
	if len(start.Waiting) != 1 || start.Waiting[0].Task != "a-sweep" || !start.Waiting[0].Full {
		t.Fatalf("waiting = %+v, want the pass that was not cut off left for the next place", start.Waiting)
	}
	// Claiming it clears what it was owed, so it is an ordinary pass from here.
	if claim, _, err := store.Find("architect-pass"); err != nil || claim.Owed {
		t.Fatalf("Find() = %+v, %v, want the claim no longer owed once taken", claim, err)
	}
}

// A session winding down to restart onto a new build starts no recurring pass
// once its limit is less than one poll away, the same test a pull into a free
// developer slot is held to, and says so once.
func TestADrainingSessionStartsNoPassWithTheLimitUnderAPollAway(t *testing.T) {
	t.Parallel()

	harness := newScheduleHarness(readyItems("yoyodyne-one")...)
	harness.capacity = 1
	harness.poll = 5 * time.Millisecond
	deployment := &deployedOver{}
	sessions := &recordedSessions{}
	var moved, firedNearTheLimit atomic.Bool
	harness.fire = func(_ *scheduleHarness, _ int) (RecurringSweep, error) {
		if moved.Load() {
			firedNearTheLimit.Store(true)
		}
		return RecurringSweep{Fired: []Fired{{Task: "architect-pass", Role: domain.RoleArchitect, Turns: 1}}}, nil
	}
	held := make(chan struct{})
	harness.hostedRun = func(ctx context.Context, h *scheduleHarness, id string) (Outcome, error) {
		deployment.deploy()
		select {
		case <-held:
		case <-ctx.Done():
			return Outcome{WorkItemID: id, Status: runstate.StatusCancelled}, nil
		}
		return h.complete(id), nil
	}
	// Once the session has found the deploy, its clock is moved to half a poll
	// before the limit, on the pull itself so the firing after it reads it.
	harness.onPull = func(h *scheduleHarness, _ int) {
		if moved.Load() {
			return
		}
		for _, transition := range sessions.recorded() {
			if transition.draining != nil {
				h.mu.Lock()
				h.now = h.now.Add(15*time.Minute - h.poll/2)
				h.mu.Unlock()
				moved.Store(true)
				return
			}
		}
	}
	go func() {
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			for _, transition := range sessions.recorded() {
				if strings.Contains(transition.reason, "no new recurring pass is started") {
					close(held)
					return
				}
			}
			time.Sleep(time.Millisecond)
		}
		close(held)
	}()

	scheduler := Scheduler{Open: harness.open, Watching: true, Sleep: harness.sleep, Now: harness.clock, Sessions: sessions, Deployment: deployment}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Stopped != ScheduleRedeployed {
		t.Fatalf("stopped = %q, want the restart once the run ended: %s", schedule.Stopped, schedule.Render())
	}
	if !moved.Load() {
		t.Fatal("the session never found the deploy, so the limit was never brought near")
	}
	if firedNearTheLimit.Load() {
		t.Fatal("a recurring pass was started with the limit for the restart less than one poll away")
	}
	if schedule.Drain == nil || !schedule.Drain.PassesHeld {
		t.Fatalf("drain = %#v, want it to record that passes were held for the restart", schedule.Drain)
	}
	said := false
	for _, transition := range sessions.recorded() {
		if strings.Contains(transition.reason, "no new recurring pass is started") && strings.Contains(transition.reason, "sooner than the next poll") {
			said = true
		}
	}
	if !said {
		t.Fatalf("no line said recurring passes were held for the restart: %#v", sessions.recorded())
	}
	if !strings.Contains(schedule.Render(), "no new recurring pass was started") {
		t.Fatalf("render = %s, want the held passes said", schedule.Render())
	}
}

// The record of a pass a restart cut off says how long the pass had run and how
// long the session waited for it, from the pass's own start where it began
// after the session started waiting, and never the limit in place of either.
func TestAPassStoppedForARestartRecordsHowLongItRanAndWasWaitedFor(t *testing.T) {
	t.Parallel()

	since := time.Date(2026, 12, 22, 20, 45, 0, 0, time.UTC)
	drained := RedeployDrain{At: since.Add(19*time.Minute + 58*time.Second), Bound: 15 * time.Minute, Since: since, SessionID: "watch-1"}

	// Started after the limit had run out, as on December 22.
	late := describeRestartStop("architect-pass", domain.RoleArchitect, 1, drained, false, since.Add(15*time.Minute+28*time.Second), drained.At)
	for _, want := range []string{
		"the pass had run 4m30s since " + runstate.LocalStamp(since.Add(15*time.Minute+28*time.Second)),
		"the session had waited 4m30s for it",
		"having started after the session's limit of 15m0s for the restart had already run out at " + runstate.LocalStamp(since.Add(15*time.Minute)),
		"tried again once the new build is running",
	} {
		if !strings.Contains(late, want) {
			t.Errorf("record = %q, want it to say %q", late, want)
		}
	}
	if strings.Contains(late, "waiting 15m0s") {
		t.Errorf("record = %q, want the limit not given as the time waited", late)
	}

	// Started before the session began waiting: waited from the drain's start.
	early := describeRestartStop("architect-pass", domain.RoleArchitect, 2, drained, true, since.Add(-5*time.Minute), drained.At)
	for _, want := range []string{"the pass had run 24m58s", "the session had waited 19m58s for it, since " + runstate.LocalStamp(since), "under the session's limit of 15m0s"} {
		if !strings.Contains(early, want) {
			t.Errorf("record = %q, want it to say %q", early, want)
		}
	}

	// A stop because the process was asked to stop has no drain to wait out.
	signalled := describeRestartStop("architect-pass", domain.RoleArchitect, 1, RedeployDrain{At: drained.At, Signal: "interrupt"}, false, drained.At.Add(-time.Minute), drained.At)
	if !strings.Contains(signalled, "asked to stop (interrupt)") || !strings.Contains(signalled, "the pass had run 1m0s") || strings.Contains(signalled, "waited") {
		t.Errorf("record = %q, want the process stop and the time the pass ran, and no wait", signalled)
	}
}

// A restart that came after its limit says how long after and why; one with
// nothing recorded holding it says that is not ordinary timing; one inside its
// limit says nothing.
func TestARestartPastItsLimitSaysWhy(t *testing.T) {
	t.Parallel()

	since := time.Date(2026, 12, 22, 20, 45, 0, 0, time.UTC)
	held := ScheduleDrain{
		Since: since, Bound: 15 * time.Minute, BoundReached: true,
		RestartedAt:   since.Add(19*time.Minute + 58*time.Second),
		ChecksWaited:  []string{"yoyodyne-one"},
		PassesStopped: []string{"architect-pass"},
	}
	said := held.LateSays()
	for _, want := range []string{"4m58s after its limit of 15m0s ran out at " + runstate.LocalStamp(since.Add(15*time.Minute)), "a check already running in 1 run(s)", "yoyodyne-one", "architect-pass"} {
		if !strings.Contains(said, want) {
			t.Errorf("LateSays() = %q, want it to say %q", said, want)
		}
	}
	if line := stopping(Schedule{Stopped: ScheduleRedeployed, Drain: &held}); !strings.Contains(line, said) || !strings.Contains(line, "taken again first by the session that comes back: architect-pass") {
		t.Errorf("stopping() = %q, want the late restart and the stopped pass said", line)
	}

	unexplained := ScheduleDrain{Since: since, Bound: 15 * time.Minute, BoundReached: true, RestartedAt: since.Add(21 * time.Minute)}
	if said := unexplained.LateSays(); !strings.Contains(said, "6m0s after") || !strings.Contains(said, "not the restart's ordinary timing") {
		t.Errorf("LateSays() = %q, want the delay said to be worth looking into", said)
	}

	onTime := ScheduleDrain{Since: since, Bound: 15 * time.Minute, RestartedAt: since.Add(10 * time.Minute)}
	if said := onTime.LateSays(); said != "" {
		t.Errorf("LateSays() = %q, want nothing for a restart inside its limit", said)
	}
}
