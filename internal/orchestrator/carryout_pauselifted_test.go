package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A decided re-run or repair of a kept change that the operator's pause, or his
// intake hold, refused is tried again once the switch is lifted, and the next
// freed developer slot takes it ahead of fresh work of any priority, as the
// operating rule on work already written and kept says. Fresh priority-0 work
// stands ready the whole time; the decision is about a priority-3 item.
func TestADecisionASwitchRefusedGoesAheadOfFreshWorkOnceTheSwitchIsLifted(t *testing.T) {
	t.Parallel()

	switches := []struct {
		name string
		gate string
		shut func(h *scheduleHarness)
		open func(h *scheduleHarness)
		// closed reports what the action meets when it is attempted, read under
		// the harness's lock.
		closed func(h *scheduleHarness) bool
	}{
		{
			name:   "the operator's pause",
			gate:   runstate.TriageGateSpendingPause,
			shut:   func(h *scheduleHarness) { h.seePaused, h.paused = true, true },
			open:   func(h *scheduleHarness) { h.mu.Lock(); h.paused = false; h.mu.Unlock() },
			closed: func(h *scheduleHarness) bool { return h.paused },
		},
		{
			name: "the intake hold",
			gate: runstate.TriageGateIntakeHold,
			shut: func(h *scheduleHarness) {
				h.held = &runstate.IntakeHold{HeldAt: h.now, Reason: "merge-queue switch first"}
			},
			open:   func(h *scheduleHarness) { h.release() },
			closed: func(h *scheduleHarness) bool { return h.held != nil },
		},
	}
	for _, gate := range switches {
		for _, decision := range []string{runstate.TriageDecisionRerun, runstate.TriageDecisionRepair} {
			t.Run(gate.name+"/"+decision, func(t *testing.T) {
				t.Parallel()

				harness := newScheduleHarness(
					beads.WorkItem{ID: "yoyodyne-fresh", Title: "Fresh priority-0 work", Status: "open", Priority: 0},
					beads.WorkItem{ID: "yoyodyne-kept", Title: "A team pause shared through the remote", Status: "blocked", Priority: 3},
				)
				harness.capacity = 1
				harness.ReadyItems["yoyodyne-kept"] = false
				harness.stoppages = preservedStoppage("yoyodyne-kept")
				gate.shut(harness)
				fired := map[string]bool{}
				task := decidedTask("yoyodyne-kept")
				task.Decision = decision
				harness.outstanding = outstandingUntilFired(fired, task)
				slotFree := carriedWhenASlotIsFree(fired)
				harness.carry = func(h *scheduleHarness, task CarryOutTask) (CarriedOut, Outcome, error) {
					h.mu.Lock()
					stillShut := gate.closed(h)
					h.mu.Unlock()
					if stillShut {
						return CarriedOut{
							WorkItemID: task.WorkItemID, RunID: task.RunID, Decision: task.Decision,
							Gate: gate.gate, Waiting: true,
							Problem: "the decision is waiting on " + gate.gate,
						}, Outcome{}, nil
					}
					return slotFree(h, task)
				}
				// The pass walks the queue under the operator's pause, and the
				// pipeline refuses what it offers before claiming anything, as
				// Pipeline.Run does.
				harness.run = func(h *scheduleHarness, id string) (Outcome, error) {
					h.mu.Lock()
					paused := h.paused
					h.mu.Unlock()
					if paused {
						return Outcome{WorkItemID: id, Paused: true, PauseCause: runstate.PauseOperatorHold,
							PausedByOperator: &runstate.OperatorHold{HeldAt: h.now}}, nil
					}
					return h.complete(id), nil
				}
				// Two polls with the switch shut, then it is lifted between polls.
				harness.onSleep = func(h *scheduleHarness, sleeps int) bool {
					if sleeps == 2 {
						gate.open(h)
					}
					return sleeps < 4
				}
				schedule, err := (Scheduler{Open: harness.open, Watching: true, Sleep: harness.sleep, Limit: 3}).Schedule(context.Background())
				if err != nil {
					t.Fatalf("Schedule() error = %v", err)
				}
				// Refused once while the switch stood, then carried out once it was lifted.
				if len(harness.carried) != 2 {
					t.Fatalf("carried = %d attempt(s) (%#v), want one refused while %s stood and one once it was lifted", len(harness.carried), harness.carried, gate.name)
				}
				if len(schedule.CarriedOut) != 1 || !schedule.CarriedOut[0].Carried {
					t.Fatalf("carried out = %#v, want the %s carried out once %s was lifted", schedule.CarriedOut, decision, gate.name)
				}
				// The fresh item the queue offered while the pause stood met the pause
				// in the pipeline and became no run, so only runs that began count.
				var started []string
				for _, start := range schedule.Started {
					if start.Declined == "" && !start.Outcome.Paused {
						started = append(started, start.WorkItemID)
					}
				}
				if len(started) == 0 || started[0] != "yoyodyne-kept" {
					t.Fatalf("started = %v, want the %s of the kept change in the first freed slot, ahead of the fresh priority-0 item", started, decision)
				}
				if carried := harness.carriedTask(t, "yoyodyne-kept"); !carried.KeptChange {
					t.Fatalf("carried = %#v, want the %s marked as building on a kept change", carried, decision)
				}
			})
		}
	}
}

// Once the operator's pause or the intake hold is lifted, the item's record
// stops saying the decision waits on it. A pass that then holds the decision
// back for something else — here ready work that outranks its item — writes
// that reason in place of the wait, so the docket the development manager reads
// names what is really in the way. While the switch stands, the wait stands.
func TestAWaitOnALiftedSwitchIsReplacedByWhatHoldsTheDecisionNow(t *testing.T) {
	t.Parallel()

	for _, gate := range []struct {
		name    string
		gate    string
		shut    func(t *testing.T, h *rerunHarness)
		release func(t *testing.T, h *rerunHarness)
	}{
		{
			name: "the operator's pause",
			gate: runstate.TriageGateSpendingPause,
			shut: func(t *testing.T, h *rerunHarness) {
				if _, err := h.holds.Hold(docketedNow); err != nil {
					t.Fatalf("Hold() error = %v", err)
				}
			},
			release: func(t *testing.T, h *rerunHarness) {
				if _, _, err := h.holds.Release(); err != nil {
					t.Fatalf("Release() error = %v", err)
				}
			},
		},
		{
			name: "the intake hold",
			gate: runstate.TriageGateIntakeHold,
			shut: func(t *testing.T, h *rerunHarness) {
				if _, err := h.intake.Hold(runstate.IntakeHolderOperator, "merge-queue switch first", docketedNow); err != nil {
					t.Fatalf("Hold() error = %v", err)
				}
			},
			release: func(t *testing.T, h *rerunHarness) {
				if _, _, err := h.intake.Release(); err != nil {
					t.Fatalf("Release() error = %v", err)
				}
			},
		},
	} {
		t.Run(gate.name, func(t *testing.T) {
			t.Parallel()

			harness := newRerunHarness(t, stoppedState())
			gate.shut(t, harness)
			waiting := harness.carryOutAt(time.Minute)
			task := theOneOutstanding(t, waiting)
			carried, _, err := waiting.Carry(context.Background(), task)
			if err != nil {
				t.Fatalf("Carry() error = %v", err)
			}
			if carried.Gate != gate.gate || !carried.Waiting {
				t.Fatalf("carried = %#v, want the decision waiting on %s", carried, gate.name)
			}
			finding := func() runstate.TriageCarryOut {
				t.Helper()
				counters, err := harness.runs.Triage().Counters(docketedItem)
				if err != nil {
					t.Fatalf("Counters() error = %v", err)
				}
				recorded, found := counters.CarryOutOf(task.RunID)
				if !found {
					t.Fatalf("no finding stands about run %s", task.RunID)
				}
				return recorded
			}
			outranked := "its item is at priority 3 and 2 items of higher priority in the Lead Product Manager's order stood ready (Fresh work (yoyodyne-fresh))"

			// The operator's pause is read again before its wait is replaced, so a
			// pass that holds the decision back while the pause still stands leaves
			// the wait standing.
			if gate.gate == runstate.TriageGateSpendingPause {
				if _, err := harness.carryOutAt(2*time.Minute).RecordUnattempted(context.Background(), time.Minute, map[string]string{task.RunID: outranked}); err != nil {
					t.Fatalf("RecordUnattempted() error = %v", err)
				}
				if standing := finding(); !standing.Waiting || standing.Gate != gate.gate {
					t.Fatalf("finding = %#v, want the wait on the pause left standing while the pause stands", standing)
				}
			}

			gate.release(t, harness)
			written, err := harness.carryOutAt(3*time.Minute).RecordUnattempted(context.Background(), time.Minute, map[string]string{task.RunID: outranked})
			if err != nil {
				t.Fatalf("RecordUnattempted() error = %v", err)
			}
			if len(written) != 1 || !strings.Contains(written[0].Problem, outranked) {
				t.Fatalf("written = %#v, want the decision said to be held back by the work that outranks it", written)
			}
			standing := finding()
			if standing.Waiting || standing.Gate == gate.gate || !standing.Unattempted || standing.Refusal != outranked {
				t.Fatalf("finding = %#v, want the wait on %s replaced by what holds the decision now", standing, gate.name)
			}
			counters, err := harness.runs.Triage().Counters(docketedItem)
			if err != nil {
				t.Fatalf("Counters() error = %v", err)
			}
			// The entry is listed from the run's record, and the build joins the
			// item's triage record onto it.
			entry := openEntryOf(t, docketerOverStore(harness.docket, harness.runs, rearmConfig()), docketedRunID)
			entry.CarryOut = docketedCarryOut(entry, counters, runstate.State{RunID: entry.RunID})
			rendered := entry.Render()
			if strings.Contains(rendered, gate.gate) || !strings.Contains(rendered, "Fresh work (yoyodyne-fresh)") {
				t.Fatalf("rendered entry = %q, want it to name the work in the way and no longer %s", rendered, gate.name)
			}
		})
	}
}
