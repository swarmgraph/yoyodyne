package cli

// The harness's own acts on a stop while the development manager is
// unavailable (internal/orchestrator's harnessacts.go), wired over parts that
// are already built: the same health observation her passes are handed, the
// same run.recover her conversation asks through, and run.verify to check
// each act.

import (
	"context"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/health"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/runinspect"
	"github.com/mason-bryant/yoyodyne/internal/runrecover"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// harnessActorFrom is the harness's own acts, or nil where there is no run
// store or product to act on, which takes none.
func harnessActorFrom(parts components) *orchestrator.HarnessActor {
	if parts.store == nil || parts.stateRoot == "" || parts.config.Product.ID == "" {
		return nil
	}
	recoverer, ok := conversationRunRecoverer(parts).(runrecover.Recoverer)
	if !ok {
		return nil
	}
	inspector := runinspect.Inspector{Runs: parts.store, Remains: remainsOf(parts), RedactValues: parts.redactValues, Invocations: parts.store.Invocations()}
	recoverer.Verify = inspector.VerifyCarried
	actor := &orchestrator.HarnessActor{
		Docket:     parts.docket,
		Runs:       parts.store,
		Claims:     parts.store.Reruns(),
		Recover:    recoverer,
		Finishable: orchestrator.RecoveryFinishable,
		PerHour:    parts.config.Execution.HarnessRecoveryPerHourInForce(),
		Causes:     orchestrator.HarnessCauses{UnknownResetPause: parts.config.Execution.UsageLimitUnknownResetPause.Duration()},
		Observe: func(ctx context.Context) orchestrator.HarnessObservation {
			return harnessObservationOf(productHealth{parts: parts}.Observe(ctx, health.Caller{Role: domain.RoleDevelopmentManager}, nil))
		},
	}
	if usage, err := runstate.NewUsageLimitStore(parts.stateRoot, parts.config.Product.ID); err == nil {
		actor.Causes.UsageLimits = usage
	}
	if outages, err := runstate.NewProviderOutageStore(parts.stateRoot, parts.config.Product.ID); err == nil {
		actor.Causes.Outages = outages
	}
	if followUps, err := parts.store.FollowUps(); err == nil {
		actor.Causes.FollowUps = followUps
	}
	if passes, err := runstate.NewSweepStore(parts.stateRoot, parts.config.Product.ID); err == nil {
		actor.Passes = passes
	}
	if parts.worktrees != nil {
		worktrees := parts.worktrees
		actor.OnTarget = func(ctx context.Context, state runstate.State) (bool, error) {
			head, err := worktrees.TargetCommit(ctx, state.Branch)
			if err != nil {
				return false, err
			}
			return worktrees.ContainsCommit(ctx, head, state.TargetBranch)
		}
	}
	return actor
}

// harnessObservationOf is what the harness's own acts read of an observation.
// A copy on a build other than the one on disk, older or newer, is looked for
// among every condition the observation
// lists; one that leaves conditions out is not taken to show the newest build
// running.
func harnessObservationOf(observation health.Observation) orchestrator.HarnessObservation {
	read := orchestrator.HarnessObservation{ID: observation.ID, ObservedAt: observation.ObservedAt, Problem: observation.KeepProblem,
		NewBuildRunning: len(observation.Omitted) == 0 && observation.Unkept == 0}
	if observation.KeepProblem != "" {
		// An observation that could not be kept cannot be named by a request.
		read.ID = ""
	}
	for _, anomaly := range observation.Anomalies {
		if anomaly.Classification == health.ClassOldBuild || anomaly.Classification == health.ClassOtherBuild {
			read.NewBuildRunning = false
		}
	}
	for _, role := range observation.Roles {
		if role.Role == domain.RoleDevelopmentManager && role.Unavailable {
			read.Unavailable, read.Since = true, role.Since
		}
	}
	return read
}
