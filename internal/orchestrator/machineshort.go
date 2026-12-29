package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A check that failed because the machine could not start programs
// (checks.MachineShortage) judged nothing about the change, so it is waited out
// and run again on the same commit, for a run and for the merge queue alike:
//
//   - the failure is recorded, and nothing is asked of the developer;
//   - after each of the growing waits runstate.MachineWait gives, the machine
//     is read, and once it has room and a small program starts, the check runs
//     again from its start, with the rest of the list after it;
//   - the waits for one check on one commit are bounded in all and so are its
//     reruns, and either bound spent is machineCouldNotStart, which a run stops
//     on (blockOnMachineShort) and the queue handles in mergequeuemachine.go.
//
// The check's process has ended and its heavy-check place is given back before
// any wait, and each rerun begins its limits afresh, so a wait counts against
// none of them. The rule is "A check that failed because the machine could
// not start a program" in docs/designs/waiting-out-failures.md.

// MachineRoom reads whether this machine has room to start a program, and
// tries. It is satisfied by execution.Machine.
type MachineRoom interface {
	Read(of execution.CheckProcesses) execution.MachineReading
	TrialStart(ctx context.Context) error
}

func (p Pipeline) machine() MachineRoom {
	if p.Machine != nil {
		return p.Machine
	}
	return execution.Machine{}
}

// machineWaitSlice is how often a wait asks whether its caller is to stop.
const machineWaitSlice = 5 * time.Second

// machineCouldNotStart is a check whose waits or reruns are spent, or whose
// caller does not wait (machineLedger.looksOnce).
type machineCouldNotStart struct{ wait runstate.MachineWait }

func (m machineCouldNotStart) Error() string {
	spent := "it runs again once the machine has room"
	switch {
	case m.wait.WaitSpent() && !m.wait.GivenUp:
		spent = fmt.Sprintf("the harness waited %s for it in all", m.wait.Waited())
	case m.wait.GivenUp:
		spent = fmt.Sprintf("the check failed that way again after being run again %d times", m.wait.Reruns)
	}
	return fmt.Sprintf("the machine could not start programs, so %s could not be judged: %s; %s", m.wait.Command, spent, m.wait.Shortage)
}

// machineLedger is where one caller keeps what its checks have spent on the
// machine. interrupted, where set, is asked between the pieces of a wait and
// reports, or brings about through the wait's context, that the caller is to
// stop.
type machineLedger struct {
	commit      string
	waits       func() []runstate.MachineWait
	record      func(ctx context.Context, wait runstate.MachineWait) error
	interrupted func() bool
	// looksOnce is a caller that never waits: a check the machine failed is
	// recorded as due a look and left, and one already due is looked at once
	// and runs again only where there is room.
	looksOnce bool
}

// runChecks runs the request's checks, waiting out and running again each one
// the machine failed. Its results are those the change is to be judged by. An
// error is the runner's own, a record that would not save, or
// machineCouldNotStart, whose failed check is then the last result. A wait cut
// short ends the results in a check stopped by its caller without being
// launched, as the runner ends a list stopped between two checks.
func (p Pipeline) runChecks(ctx context.Context, request checks.Request, sink func(execution.Event) error, ledger machineLedger) ([]checks.Result, uint64, error) {
	request.TellMachineFailures = true
	last := request.LastSequence
	var judged []checks.Result
	// A wait an earlier process began is finished before its check runs again.
	for _, command := range request.Commands {
		if wait := runstate.MachineWaitFor(ledger.waits(), ledger.commit, command); wait.Waiting() {
			if going, err := p.waitForMachine(ctx, ledger, &wait); err != nil || !going {
				return []checks.Result{p.cutWhileWaiting(command)}, last, err
			}
			break
		}
	}
	for {
		results, reached, err := p.Checks.Run(ctx, request, sink)
		last = max(last, reached)
		position := len(results) - 1
		if err != nil || position < 0 || results[position].MachineShort == nil {
			return append(judged, results...), last, err
		}
		failed := results[position]
		judged = append(judged, results[:position]...)
		wait := runstate.MachineWaitFor(ledger.waits(), ledger.commit, failed.Command)
		wait.FailedAt, wait.Looks, wait.NextLookAt = p.clock().Now().UTC(), 0, nil
		wait.Shortage, wait.Output = failed.MachineShort.Says(), boundedCheckOutput(failed)
		if wait.RerunsSpent() {
			wait.GivenUp = true
			if err := ledger.record(ctx, wait); err != nil {
				return append(judged, failed), last, err
			}
			return append(judged, failed), last, machineCouldNotStart{wait: wait}
		}
		going, err := p.waitForMachine(ctx, ledger, &wait)
		if err != nil {
			return append(judged, failed), last, err
		}
		if !going {
			return append(judged, p.cutWhileWaiting(failed.Command)), last, nil
		}
		request.ProviderCLIs = shiftedProviderCLIs(request.ProviderCLIs, position, len(request.Commands))
		request.Commands = request.Commands[position:]
		request.LastSequence = last
	}
}

// waitForMachine waits until the machine has room and a small program starts,
// and records the rerun that follows before returning true. False is a wait cut
// short by its caller. Each wait is recorded before it begins.
func (p Pipeline) waitForMachine(ctx context.Context, ledger machineLedger, wait *runstate.MachineWait) (bool, error) {
	if ledger.looksOnce && !wait.Waiting() {
		wait.LookNext(p.clock().Now())
		if err := ledger.record(ctx, *wait); err != nil {
			return false, fmt.Errorf("record a check the machine could not start programs for: %w", err)
		}
		return false, machineCouldNotStart{wait: *wait}
	}
	for {
		if !wait.Waiting() {
			begun := wait.BeginWait(p.clock().Now())
			if err := ledger.record(ctx, *wait); err != nil {
				return false, fmt.Errorf("record the wait for a machine that could not start programs: %w", err)
			}
			if !begun {
				return false, machineCouldNotStart{wait: *wait}
			}
		}
		for left := wait.NextLookAt.Sub(p.clock().Now()); left > 0 && !ledger.looksOnce; left -= machineWaitSlice {
			if ledger.interrupted != nil && ledger.interrupted() || ctx.Err() != nil {
				return false, nil
			}
			if err := p.sleep(ctx, min(left, machineWaitSlice)); err != nil {
				if ctx.Err() != nil {
					return false, nil
				}
				return false, fmt.Errorf("wait for a machine that could not start programs: %w", err)
			}
		}
		if ctx.Err() != nil {
			return false, nil
		}
		if p.machineHasRoom(ctx) {
			wait.Reruns, wait.NextLookAt = wait.Reruns+1, nil
			if err := ledger.record(ctx, *wait); err != nil {
				return false, fmt.Errorf("record that a check runs again: %w", err)
			}
			return true, nil
		}
		// The last wait keeps the time of its look, so whoever takes the check up
		// later looks once more before giving up on it.
		if wait.WaitSpent() || ledger.looksOnce {
			return false, machineCouldNotStart{wait: *wait}
		}
		wait.Looks, wait.NextLookAt = wait.Looks+1, nil
	}
}

// machineHasRoom reports a machine that is no longer short and on which a small
// program starts.
func (p Pipeline) machineHasRoom(ctx context.Context) bool {
	machine := p.machine()
	return !machine.Read(execution.CheckProcesses{}).Short() && machine.TrialStart(ctx) == nil
}

// cutWhileWaiting is the result of a check whose wait was cut short.
func (p Pipeline) cutWhileWaiting(command string) checks.Result {
	now := p.clock().Now()
	return checks.Result{
		Command:         command,
		Process:         execution.ProcessResult{Status: execution.ProcessCancelled, ExitCode: -1, StartedAt: now, FinishedAt: now},
		StoppedByCaller: true, NotLaunched: true,
	}
}

// machineLedger keeps the waits on the run's record. ctx is what the checks run
// under; a run its session asked to stop for a restart stops during a wait as
// it does between two checks (checkYield).
func (a *activeRun) machineLedger(ctx context.Context) machineLedger {
	return machineLedger{
		commit: a.state.CheckedCommit(),
		waits:  func() []runstate.MachineWait { return a.state.MachineWaits },
		record: func(ctx context.Context, wait runstate.MachineWait) error {
			held := a.state.Revision
			written, err := a.pipeline.Store.Update(context.WithoutCancel(ctx), a.state.RunID, runstate.MachineWaitRecorded{Wait: wait, At: a.pipeline.clock().Now()})
			if err != nil {
				return err
			}
			if written.Revision == held+1 {
				a.state.MachineWaits, a.state.Revision, a.state.UpdatedAt = written.MachineWaits, written.Revision, written.UpdatedAt
				return nil
			}
			a.state = written
			return nil
		},
		interrupted: func() bool { return yieldBetweenChecks(ctx) },
	}
}

// blockOnMachineShort ends a run one of whose checks the machine kept failing.
// The change was never judged, so it does not go on to review, whatever its
// other checks said; it is kept, nothing is charged, and the item is blocked so
// the stop reaches the development manager.
func (a *activeRun) blockOnMachineShort(short machineCouldNotStart) error {
	a.recordEnvironmentalRefusal(runstate.CauseMachineCouldNotStart, short.Error(), ranAnyway)
	a.state.ChecksPassed = nil
	class := runstate.CauseMachineCouldNotStart.StopClass()
	notes := strings.Join([]string{
		"Yoyodyne did not integrate this item's change: the machine could not start programs, so one of its checks could not be judged.",
		"Nothing was handed back to the developer and no repair attempt or review round was spent, because the failure is the machine's rather than the change's.",
		"Run: " + a.outcome.RunID,
		"Branch: " + a.outcome.Branch,
		"Worktree: " + a.outcome.WorktreePath,
		"The branch and worktree are preserved. Once the machine can start programs again, the change can be run again from where it stopped.",
		"What happened: " + short.Error(),
	}, "\n")
	if err := a.block(notes); err != nil {
		return stoppedBy(class, errors.Join(short, fmt.Errorf("record that the machine could not start programs as a blocker: %w", err)))
	}
	return stoppedBy(class, short)
}
