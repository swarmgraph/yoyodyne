package cli

import (
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// configuredRouting resolves the pair the configuration gives a role now, the
// way a new run would be pinned: the developer's for its slot and labels, and
// the reviewer's. The agent of each role is the first by name, as the
// pipeline picks it. It is shown beside a run's pinned pair as the published
// setting, never as what the run used.
func configuredRouting(resolved config.Resolved) runstate.ConfiguredPair {
	return func(role domain.AgentRole, slot int, labels []string) (runstate.RoutingSnapshot, error) {
		names := make([]string, 0, len(resolved.Config.Agents))
		for name, agent := range resolved.Config.Agents {
			if agent.Role == role {
				names = append(names, name)
			}
		}
		if len(names) == 0 {
			return runstate.RoutingSnapshot{}, fmt.Errorf("the configuration names no %s", role)
		}
		sort.Strings(names)
		var pair config.ResolvedEndpointPair
		var err error
		if role == domain.RoleReviewer {
			pair, err = resolved.ResolveReviewerEndpoints(names[0])
		} else {
			pair, err = resolved.ResolveDeveloperEndpoints(slot, names[0], labels)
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
