package orchestrator

import (
	"context"
	"fmt"
	"github.com/mason-bryant/yoyodyne/internal/followup/checkrun"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// HeavyCheckPermits is the check runner's way to the record of places for the
// machine's heavy checks (runstate's heavycheck.go): a command the project's
// execution.heavy_checks names asks the record for a place and waits for it,
// and any other command is launched at once. A place is given only while both
// the check's own count and execution.heavy_checks_total have room. It is what the runner is wired
// with only where the project names a heavy check, so a project that names
// none never opens the record.
type HeavyCheckPermits struct {
	Store     *runstate.HeavyCheckStore
	Product   domain.ProductID
	Execution config.Execution
	// Machine, where set, reads the machine as each heavy check launches, for
	// the measurements its limit is set from (runstate's heavycheckmeasure.go).
	Machine func() runstate.HeavyCheckReading
	// LandingNeeds, where set, says which heavy checks the merge queue still
	// needs, so a place is kept free for them (QueuedHeavyChecks.Needs).
	LandingNeeds func() map[string]bool
	// Held, where set, is the hold on new work for low disk space in words,
	// or empty where it does not stand (DiskHoldPermits.Held). While it stands
	// no place is given (runstate.HeavyCheckAsk.Held).
	Held func() string
}

// Acquire asks for a place for a heavy command, waiting for it.
func (h HeavyCheckPermits) Acquire(ctx context.Context, ask checks.PermitAsk, waiting func(check string, since time.Time)) (checks.Permit, error) {
	name, limit, heavy := h.Execution.HeavyCheck(ask.Command)
	if !heavy || h.Store == nil {
		return nil, nil
	}
	return h.acquire(ctx, ask, name, limit, 0, waiting)
}

// ReleaseHeavyCheck is the name the release step's own work is counted under
// where it is not one of the project's heavy checks, with one place for the
// whole machine, so one release runs its checks at a time.
const ReleaseHeavyCheck = "release"

// AcquireForRelease asks for a place for something the release step runs: under
// the project's own heavy check where the command is one, and otherwise under
// ReleaseHeavyCheck. Either counts in execution.heavy_checks_total. The place
// is asked for in the ordinary order, and after nextAfter in line it is the
// next given.
func (h HeavyCheckPermits) AcquireForRelease(ctx context.Context, ask checks.PermitAsk, nextAfter time.Duration) (checks.Permit, error) {
	name, limit, heavy := h.Execution.HeavyCheck(ask.Command)
	if !heavy {
		name, limit = ReleaseHeavyCheck, 1
	}
	return h.acquire(ctx, ask, name, limit, nextAfter, nil)
}

func (h HeavyCheckPermits) acquire(ctx context.Context, ask checks.PermitAsk, name string, limit int, nextAfter time.Duration, waiting func(check string, since time.Time)) (checks.Permit, error) {
	priority := ask.Priority
	if priority == "" {
		priority = domain.HeavyCheckOrdinary
	}
	grant, err := h.Store.Acquire(ctx, runstate.HeavyCheckAsk{
		Product: string(h.Product), RunID: ask.RunID, WorkItemID: ask.WorkItemID, Commit: ask.Commit,
		Check: name, Command: ask.Command, Limit: limit, Total: h.Execution.HeavyCheckTotal(), Priority: priority, NextAfter: nextAfter, Read: h.Machine, LandingNeeds: h.LandingNeeds, Held: h.Held,
	}, func(permit runstate.HeavyCheckPermit) {
		if waiting != nil {
			waiting(permit.Check, permit.AskedAt)
		}
	})
	if err != nil {
		return nil, err
	}
	return heavyCheckPermit{grant: grant}, nil
}

// DiskHoldPermits reads whether the hold on new work for low disk space
// stands, for the places for heavy checks: while it does, no place is given to
// a run's checks or the merge queue's (docs/designs/low-disk-space.md,
// section 4). Follow-ups is the product's follow-ups, where the hold is kept.
type DiskHoldPermits struct {
	FollowUps checkrun.Lister
}

// Held is the hold in words, or empty where it does not stand. Follow-ups
// that cannot be read hold nothing back here: the scheduler, which reads the
// same follow-ups at every pull, says they could not be read, and a check
// already waiting is not kept from running on a reading that failed.
func (d DiskHoldPermits) Held() string {
	hold, standing, _ := checkrun.ReadDiskHold(d.FollowUps)
	if !standing {
		return ""
	}
	return hold.Says()
}

// UnopenedHeavyChecks is what a project that declared heavy checks is wired
// with where the record of places could not be opened: every heavy check is
// refused with the reason, and every other check is launched as usual. A
// declared limit is never dropped without a word.
type UnopenedHeavyChecks struct {
	Execution config.Execution
	Err       error
}

// Acquire refuses a heavy command, naming why, and gives every other command
// no permit.
func (u UnopenedHeavyChecks) Acquire(_ context.Context, ask checks.PermitAsk, _ func(string, time.Time)) (checks.Permit, error) {
	name, _, heavy := u.Execution.HeavyCheck(ask.Command)
	if !heavy {
		return nil, nil
	}
	return nil, fmt.Errorf("the record of places for the machine's heavy checks could not be opened, so %s is not started without its execution.heavy_checks limit: %w", name, u.Err)
}

// AcquireForRelease refuses everything the release step would run, for the same
// reason.
func (u UnopenedHeavyChecks) AcquireForRelease(context.Context, checks.PermitAsk, time.Duration) (checks.Permit, error) {
	return nil, fmt.Errorf("the record of places for the machine's heavy checks could not be opened, so the release step runs nothing beside them: %w", u.Err)
}

// heavyCheckPermit is one granted place, as the runner holds it.
type heavyCheckPermit struct {
	grant *runstate.HeavyCheckGrant
}

func (p heavyCheckPermit) Check() string         { return p.grant.Permit.Check }
func (p heavyCheckPermit) Waited() time.Duration { return p.grant.Waited }
func (p heavyCheckPermit) Hold() *os.File        { return p.grant.Hold() }
func (p heavyCheckPermit) Register(process execution.StartedProcess) error {
	return p.grant.Register(process)
}

// MeasureProblem is why this launch's measurement could not be written, for
// the runner to say in the run's record (checks.MeasuredPermit).
func (p heavyCheckPermit) MeasureProblem() error { return p.grant.MeasureProblem }

// Finish records how the check ended, in the words a process result is read
// in, and gives its place back once its processes are gone.
func (p heavyCheckPermit) Finish(result execution.ProcessResult, budget time.Duration) error {
	ended := "not started"
	switch result.Status {
	case "":
	case execution.ProcessSucceeded:
		ended = fmt.Sprintf("%s, exit code %d", result.Status, result.ExitCode)
	default:
		ended = execution.Ending(result, nil)
	}
	p.grant.Measure(heavyCheckOutcome(result.Status), budget)
	_, err := p.grant.Finish(ended)
	return err
}

// heavyCheckOutcome is a process's end as a heavy check's measurement records
// it.
func heavyCheckOutcome(status execution.ProcessStatus) runstate.HeavyCheckOutcome {
	switch status {
	case execution.ProcessSucceeded:
		return runstate.HeavyCheckPassed
	case execution.ProcessFailed:
		return runstate.HeavyCheckFailed
	case execution.ProcessTimedOut:
		return runstate.HeavyCheckTimedOut
	case execution.ProcessStalled:
		return runstate.HeavyCheckStalled
	case execution.ProcessCancelled:
		return runstate.HeavyCheckStopped
	}
	return ""
}

// machineListingTimeout bounds the one process listing a heavy check's launch
// reads; a listing that takes longer is left out of the measurement.
const machineListingTimeout = 5 * time.Second

// HeavyCheckMachine reads the machine as a heavy check launches: the load, the
// free memory, and every process whose command is one of the project's heavy
// checks, from the machine's process listing taken through runner. Those
// processes are what tells a suite run in its place from one a developer runs
// inside its own session, which asks for none: the record of places tells them
// apart by process group. A suite started under a name execution.heavy_checks
// does not give — a make target that runs the race suite among others — is not
// in the listing's count, and shows only in the load.
func HeavyCheckMachine(runner execution.ProcessRunner, heavy config.Execution) func() runstate.HeavyCheckReading {
	return func() runstate.HeavyCheckReading {
		var reading runstate.HeavyCheckReading
		if load, cores, ok := gitworktree.MachineLoad(); ok {
			reading.Load, reading.Cores = &load, cores
		} else {
			reading.Cores = runtime.NumCPU()
		}
		if free, ok := gitworktree.MachineFreeMemory(); ok {
			reading.FreeMemory = &free
		}
		if runner == nil {
			return reading
		}
		ctx, cancel := context.WithTimeout(context.Background(), machineListingTimeout)
		defer cancel()
		var seen []runstate.HeavyCheckProcessSeen
		result, err := runner.Run(ctx, execution.Command{
			Name: "ps", Args: []string{"-axo", "pid=,pgid=,command="}, Timeout: machineListingTimeout,
		}, func(output execution.Output) {
			if output.Stream != execution.StreamStdout {
				return
			}
			if process, ok := heavyCheckProcess(output.Text, heavy); ok {
				seen = append(seen, process)
			}
		})
		if err == nil && result.Status == execution.ProcessSucceeded {
			reading.Listed, reading.Seen = true, seen
		}
		return reading
	}
}

// heavyCheckProcess reads one line of the process listing — its process, its
// process group, and its command line — as a process running a heavy check,
// where its command is one. The program is read by its own name, so a make
// the shell found at a full path is the same make.
func heavyCheckProcess(line string, heavy config.Execution) (runstate.HeavyCheckProcessSeen, bool) {
	fields := strings.Fields(line)
	if len(fields) < 3 {
		return runstate.HeavyCheckProcessSeen{}, false
	}
	pid, pidErr := strconv.Atoi(fields[0])
	group, groupErr := strconv.Atoi(fields[1])
	if pidErr != nil || groupErr != nil {
		return runstate.HeavyCheckProcessSeen{}, false
	}
	command := append([]string{filepath.Base(fields[2])}, fields[3:]...)
	name, _, ok := heavy.HeavyCheck(strings.Join(command, " "))
	if !ok {
		return runstate.HeavyCheckProcessSeen{}, false
	}
	return runstate.HeavyCheckProcessSeen{PID: pid, ProcessGroup: group, Check: name}, true
}

// heavyCheckPriority is the order this run's gate checks wait for places in: a
// replay onto a target branch that moved is checked for a promotion and goes
// first; a run continuing work an earlier attempt preserved — a decided
// repair, or a re-run holding that work — goes next; anything else goes last.
func heavyCheckPriority(state runstate.State) domain.HeavyCheckPriority {
	switch {
	case state.IntegrationRetries > 0:
		return domain.HeavyCheckForLanding
	case state.LiftedCommit != "" || len(state.RepairContinuations) > 0:
		return domain.HeavyCheckForPreservedWork
	}
	return domain.HeavyCheckOrdinary
}
