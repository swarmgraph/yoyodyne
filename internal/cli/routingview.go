package cli

import (
	"fmt"
	"io"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// configuredRouting resolves the pair the configuration gives a role now, the
// way a new run would be pinned: the developer's for its slot and labels, and
// the reviewer's. The agent of each role is the one the pipeline picks
// (config.Config.AgentNameForRole). It is shown beside a run's pinned pair as the published
// setting, never as what the run used.
func configuredRouting(resolved config.Resolved) runstate.ConfiguredPair {
	return func(role domain.AgentRole, slot int, labels []string) (runstate.RoutingSnapshot, error) {
		name := resolved.Config.AgentNameForRole(role)
		if name == "" {
			return runstate.RoutingSnapshot{}, fmt.Errorf("the configuration names no %s", role)
		}
		var pair config.ResolvedEndpointPair
		var err error
		if role == domain.RoleReviewer {
			pair, err = resolved.ResolveReviewerEndpoints(name)
		} else {
			pair, err = resolved.ResolveDeveloperEndpoints(slot, name, labels)
		}
		if err != nil {
			return runstate.RoutingSnapshot{}, err
		}
		return runstate.RoutingSnapshotOf(pair, runstate.RoutingClaimed, time.Now()), nil
	}
}

// printRunRouting prints a run's routing in the lines every surface shows it
// in, where the listing carried it.
func printRunRouting(writer io.Writer, run runstate.RunSummary) {
	if run.Routing == nil {
		return
	}
	for _, line := range run.Routing.Says {
		fmt.Fprintln(writer, "  "+line)
	}
}
