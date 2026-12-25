package orchestrator

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A pull that finds every seat taken ends a hold a declined start began, just
// as a pull that fills a free seat does, and a run stopped for the move stays
// held whatever later pulls find, because it waits for the session on the new
// build to continue it.
func TestAMovesHoldEndsAtAPullThatFindsEverySeatTakenButNotAtAStoppedRun(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 12, 19, 11, 28, 0, 0, time.UTC)
	drain := redeployDrain{active: true, since: start, limit: 15 * time.Minute}

	drain.paused(start.Add(time.Minute), runstate.DrainHoldDeclinedStart)
	drain.paused(start.Add(2*time.Minute), runstate.DrainHoldPassNotStarted)
	if at, by := drain.held(); !at.Equal(start.Add(time.Minute)) || by != runstate.DrainHoldDeclinedStart {
		t.Fatalf("held = %s, %q; want the first declined start", at, by)
	}
	drain.pulling()
	if at, by := drain.held(); !at.IsZero() || by != "" {
		t.Fatalf("held = %s, %q after a pull found every seat taken; want no hold", at, by)
	}
	if recorded := drain.record(1); !recorded.PausedSince.IsZero() || recorded.PausedBy != "" {
		t.Fatalf("recorded = %+v, want no hold on the record", recorded)
	}

	drain.paused(start.Add(15*time.Minute), runstate.DrainHoldRunStopped)
	drain.paused(start.Add(16*time.Minute), runstate.DrainHoldDeclinedStart)
	drain.pulling()
	if at, by := drain.held(); !at.Equal(start.Add(15*time.Minute)) || by != runstate.DrainHoldRunStopped {
		t.Fatalf("held = %s, %q; want the stopped run still held after a later pull", at, by)
	}

	// A hold begun by a declined start before a run was stopped keeps its
	// earlier moment and says what began it.
	earlier := redeployDrain{active: true, since: start, limit: 15 * time.Minute}
	earlier.paused(start.Add(14*time.Minute), runstate.DrainHoldDeclinedStart)
	earlier.paused(start.Add(15*time.Minute), runstate.DrainHoldRunStopped)
	if recorded := earlier.record(1); !recorded.PausedSince.Equal(start.Add(14*time.Minute)) || recorded.PausedBy != runstate.DrainHoldDeclinedStart {
		t.Fatalf("recorded = %+v, want the declined start at 11:42", recorded)
	}

	// A drain not yet begun holds nothing back.
	idle := redeployDrain{}
	idle.paused(start, runstate.DrainHoldRunStopped)
	if at, _ := idle.held(); !at.IsZero() {
		t.Fatalf("an inactive drain recorded a hold at %s", at)
	}
}

// On a busy factory a move whose drain once declined a start into a free seat,
// and whose pulls from then on find every seat taken, counts only its restart:
// the hold the declined start began ends at the first pull that finds every
// seat taken, and the hold that leads to the restart begins when the bound
// runs out and the session stops its run.
func TestABusyFactorysMoveCountsOnlyItsRestart(t *testing.T) {
	t.Parallel()

	const hosted, waiting, elsewhere = "yoyodyne-hosted", "yoyodyne-waiting", "yoyodyne-elsewhere"
	harness := newScheduleHarness(readyItems(hosted)...)
	harness.capacity = 2
	// A session hosting a run waits on real timers of one poll, so the poll is
	// short and the clock moves only where the pulls below move it.
	harness.poll = 5 * time.Millisecond
	harness.drainLimit = 15 * time.Minute
	deployment := &deployedOver{}
	sessions := &recordedSessions{}
	var stage atomic.Int32
	var started atomic.Bool
	var declinedAt, boundRanOut time.Time
	fullPulls := 0
	drainSince := func() time.Time {
		for _, transition := range sessions.recorded() {
			if transition.draining != nil {
				return transition.draining.Since
			}
		}
		return time.Time{}
	}
	harness.onPull = func(h *scheduleHarness, _ int) {
		switch stage.Load() {
		case 0:
			if started.Load() {
				deployment.deploy()
				stage.Store(1)
			}
		case 1:
			since := drainSince()
			if since.IsZero() {
				return
			}
			// Less than a poll from the bound, with ready work and a free seat:
			// this pull declines the start.
			h.admit(readyItems(waiting)...)
			h.mu.Lock()
			h.now = since.Add(h.drainLimit - 2*time.Millisecond)
			declinedAt = h.now
			h.mu.Unlock()
			stage.Store(2)
		case 2:
			// Another process's run takes the free seat, and the clock stays
			// short of the bound, so this pull and the next find every seat
			// taken.
			h.mu.Lock()
			h.inFlight[elsewhere] = runstate.State{RunID: "run-" + elsewhere, WorkItemID: elsewhere, Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping}
			h.now = declinedAt.Add(time.Millisecond)
			h.mu.Unlock()
			stage.Store(3)
		case 3:
			fullPulls++
			if fullPulls < 2 {
				return
			}
			// The bound runs out, and the session stops its run at the top of
			// the next pull.
			h.mu.Lock()
			boundRanOut = drainSince().Add(h.drainLimit + time.Second)
			h.now = boundRanOut
			h.mu.Unlock()
			stage.Store(4)
		}
	}
	harness.hostedRun = func(ctx context.Context, h *scheduleHarness, id string) (Outcome, error) {
		h.mu.Lock()
		state := h.inFlight[id]
		state.Phase = runstate.PhaseDeveloping
		state.ProviderSessionID = "developer-session"
		h.inFlight[id] = state
		h.mu.Unlock()
		started.Store(true)
		<-ctx.Done()
		var drained RedeployDrain
		if !errors.As(context.Cause(ctx), &drained) {
			return Outcome{WorkItemID: id, Status: runstate.StatusCancelled}, nil
		}
		return Outcome{WorkItemID: id, Status: runstate.StatusRunning, Paused: true, RedeployStop: &runstate.RedeployStop{At: drained.At, Phase: runstate.PhaseDeveloping, BoundSeconds: int64(drained.Bound / time.Second), SessionID: drained.SessionID}}, nil
	}
	scheduler := Scheduler{Open: harness.open, Watching: true, Sleep: harness.sleep, Now: harness.clock, Sessions: sessions, SessionID: "watch-busy", Deployment: deployment}
	schedule, err := scheduleWithin(scheduler, time.Minute)
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Stopped != ScheduleRedeployed || !sessions.restarted() {
		var said []string
		for _, transition := range sessions.recorded() {
			said = append(said, transition.reason)
		}
		t.Fatalf("stopped = %q at stage %d, want the session restarted: %s\nthe session said:\n%s", schedule.Stopped, stage.Load(), schedule.Render(), strings.Join(said, "\n"))
	}
	if schedule.Drain.Skipped == 0 {
		t.Fatalf("drain = %+v, want the pull half a poll from the bound to have declined the free seat", schedule.Drain)
	}
	var last recordedTransition
	for _, transition := range sessions.recorded() {
		if transition.state == runstate.WatchStopped && transition.restarting {
			last = transition
		}
	}
	if last.draining == nil || last.draining.PausedSince.IsZero() {
		t.Fatalf("the restart line carries no moment the hold began: %+v", last.draining)
	}
	if last.draining.PausedSince.Before(boundRanOut) {
		t.Fatalf("the hold is recorded from %s (%q), before the bound ran out at %s: the declined start at %s was counted though every later pull found every seat taken",
			last.draining.PausedSince, last.draining.PausedBy, boundRanOut, declinedAt)
	}
	if last.draining.PausedBy != runstate.DrainHoldRunStopped {
		t.Fatalf("the hold was begun by %q, want the run stopped for the restart", last.draining.PausedBy)
	}
}
