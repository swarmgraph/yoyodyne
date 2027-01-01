package config

import "github.com/mason-bryant/yoyodyne/internal/domain"

// AgentNameForRole names the configured agent that does a role's work: the
// first by name of those filling the role, so one configuration always chooses
// the same agent. It is empty where the project configures none. A project may
// configure several agents for a role, and a run, a pass, and a question asked
// in chat all take the one named here unless the command or the task names
// another.
func (c Config) AgentNameForRole(role domain.AgentRole) string {
	for _, name := range sortedConfiguredAgents(c.Agents) {
		if c.Agents[name].Role == role {
			return name
		}
	}
	return ""
}

// AgentForRole is the settings of the agent AgentNameForRole names, and the
// zero settings where it names none.
func (c Config) AgentForRole(role domain.AgentRole) AgentConfig {
	return c.Agents[c.AgentNameForRole(role)]
}
