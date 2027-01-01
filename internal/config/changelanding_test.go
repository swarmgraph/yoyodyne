package config

import (
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// Every way an approved change can land, from the settings that decide it.
func TestHowAChangeLandsIsOneAnswerForEachSetting(t *testing.T) {
	t.Parallel()

	const automatic, person = domain.ApprovalAutomatic, domain.ApprovalHuman
	for _, test := range []struct {
		integration, publishing domain.ApprovalMode
		queue, intent           bool
		want                    ChangeLanding
	}{
		{automatic, automatic, true, false, MergeQueueLands},
		{automatic, person, true, false, MergeQueueLands},
		{automatic, automatic, false, false, HarnessLands},
		{automatic, person, false, false, HarnessLands},
		// The queue has no effect on a change a person merges.
		{person, automatic, true, false, PersonMergesPullRequest},
		{person, automatic, false, false, PersonMergesPullRequest},
		{person, person, true, false, PersonMergesBranch},
		{person, person, false, false, PersonMergesBranch},
		// The separate intent repository has no queue and no pull requests.
		{automatic, automatic, true, true, HarnessLands},
		{automatic, person, false, true, HarnessLands},
		{person, automatic, true, true, PersonMergesBranch},
		{person, person, false, true, PersonMergesBranch},
	} {
		var c Config
		c.Approvals.Integration, c.Approvals.Publishing, c.Execution.MergeQueue = test.integration, test.publishing, test.queue
		if got := c.ChangeLands(test.intent); got != test.want {
			t.Errorf("ChangeLands(%+v) = %s, want %s", test, got, test.want)
		}
	}
}

// The agent for a role is the first by name, whatever else is configured, and
// nobody where the project configures none.
func TestTheAgentForARoleIsTheFirstByName(t *testing.T) {
	t.Parallel()

	c := Config{Agents: map[string]AgentConfig{
		"zeta": {Role: domain.RoleDeveloper, Model: "z"}, "beta": {Role: domain.RoleDeveloper, Model: "b"},
		"alpha": {Role: domain.RoleReviewer, Model: "a"}, "gamma": {Role: domain.RoleReviewer, Model: "g"},
	}}
	for range 20 {
		if name, agent := c.AgentNameForRole(domain.RoleDeveloper), c.AgentForRole(domain.RoleDeveloper); name != "beta" || agent.Model != "b" {
			t.Fatalf("developer = %q on %q, want beta", name, agent.Model)
		}
		if name := c.AgentNameForRole(domain.RoleReviewer); name != "alpha" {
			t.Fatalf("reviewer = %q, want alpha", name)
		}
	}
	if name, agent := c.AgentNameForRole(domain.RoleArchitect), c.AgentForRole(domain.RoleArchitect); name != "" || agent.Role != "" {
		t.Fatalf("architect = %q, %+v; want nobody", name, agent)
	}
}
