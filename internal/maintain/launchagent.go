package maintain

import (
	"context"
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/launchd"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// StepLaunchAgent keeps the product's login launch agent written, so the
// factory comes back after a restart without a person typing anything
// (docs/designs/launch-agent-kept-by-the-supervisor.md). launchd.Keep makes
// the decision and the write; this step gives it what it needs and records
// what it came to, with the pass and in the launch agent record.
const StepLaunchAgent = "launch-agent"

// LaunchAgentRecords is the launch agent record as the step reads and adds to
// it. It is satisfied by *runstate.LaunchAgentStore.
type LaunchAgentRecords interface {
	Read() (runstate.LaunchAgentRecord, error)
	Record(runstate.LaunchAgentKeeping) (runstate.LaunchAgentRecord, error)
}

// LaunchAgent is what the step is given: the product's agent, nil on a system
// without launchd; the spec it should hold; the configuration this supervisor
// reads; the system; whether the services section turns any service on; and
// the record. TemporaryFolders and Exists are launchd.KeepRequest's, and nil
// reads the machine.
type LaunchAgent struct {
	Agent            *launchd.Agent
	Wanted           launchd.Spec
	Config           string
	GOOS             string
	ServicesOn       bool
	Records          LaunchAgentRecords
	TemporaryFolders []string
	Exists           func(path string) bool
}

// keepLaunchAgent is the step. It runs off the supervisor's goroutine, because
// reading launchd's list of jobs turned off may take as long as launchctl's
// own time limit.
func (p *Pass) keepLaunchAgent(ctx context.Context) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepLaunchAgent}
	keeper := p.LaunchAgent
	if keeper == nil || keeper.Records == nil {
		step.Outcome, step.Detail = runstate.StepSkipped, "nothing is wired to keep the launch agent written, so it is written only by `yoyo setup`"
		return step
	}
	now := p.now()
	record, err := keeper.Records.Read()
	if err != nil {
		// Unread, a decline cannot be told from none, so nothing is written.
		step.Outcome, step.Detail = runstate.StepFailed, fmt.Sprintf("the launch agent record could not be read, so the launch agent was not written: %v", err)
		return step
	}
	writes, _ := record.WritesSince(now)
	kept := launchd.Keep(ctx, launchd.KeepRequest{
		Agent:            keeper.Agent,
		Wanted:           keeper.Wanted,
		Config:           keeper.Config,
		GOOS:             keeper.GOOS,
		ServicesOn:       keeper.ServicesOn,
		Declined:         record.Decline != nil,
		WritesADay:       writes,
		TemporaryFolders: keeper.TemporaryFolders,
		Exists:           keeper.Exists,
	})
	step.Detail = kept.Says
	switch kept.Outcome {
	case launchd.KeepWrote, launchd.KeepLeft:
		step.Outcome = runstate.StepRan
	case launchd.KeepFailed:
		step.Outcome = runstate.StepFailed
	default:
		step.Outcome = runstate.StepSkipped
	}
	if _, err := keeper.Records.Record(runstate.LaunchAgentKeeping{
		At:       now,
		Outcome:  string(kept.Outcome),
		Reason:   kept.Reason,
		Says:     kept.Says,
		Path:     kept.Path,
		Program:  kept.Program,
		Config:   kept.Config,
		Previous: kept.Previous,
	}); err != nil {
		step.Outcome = runstate.StepFailed
		step.Detail = fmt.Sprintf("%s; and the launch agent record could not be written, so the limit of %d writes a day may not count this one: %v", kept.Says, launchd.MaxWritesADay, err)
	}
	return step
}
