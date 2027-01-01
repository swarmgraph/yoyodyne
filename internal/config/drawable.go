package config

import (
	"context"
	"os"
	"path/filepath"
	"slices"
)

// Unread is what of a configuration could not be read where the rest could:
// each such agent by its name, and each such setting by its key.
type Unread struct {
	Agents   []string
	Settings []string
}

// Setting reports whether any of some keys could not be read.
func (u Unread) Setting(keys ...string) bool {
	return slices.ContainsFunc(keys, func(key string) bool { return slices.Contains(u.Settings, key) })
}

// drawnSettings are the settings the picture of the workflow has a box for, in
// the groups that are marked together, and how each is left out.
var drawnSettings = []struct {
	keys    []string
	without func(*Config)
}{
	{[]string{"approvals.integration", "approvals.publishing", "execution.merge_queue", "execution.upstream_branch"}, func(c *Config) {
		usual := newResolution().config
		c.Approvals.Integration, c.Approvals.Publishing = "human", "human"
		c.Execution.MergeQueue, c.Execution.UpstreamBranch = usual.Execution.MergeQueue, usual.Execution.UpstreamBranch
	}},
	{[]string{"intake.queries"}, func(c *Config) { c.Intake = Intake{} }},
}

// LoadForDrawing reads a configuration to be drawn and for nothing else. One
// the harness would load is read exactly as LoadResolvedActivated reads it. One
// it refuses is read as far as it can be: where every refusal is about an
// agent, or a setting the picture has a box for, those are named and the rest
// is given. Any other refusal is returned as it is.
//
// What it gives for a refused configuration has not been accepted, so nothing
// may be run from it.
func LoadForDrawing(path string, activations RoleActivationReader) (Config, Unread, error) {
	resolved, refused := LoadResolvedActivated(path, activations)
	if refused == nil {
		return resolved.Config, Unread{}, nil
	}
	resolved, err := loadRefused(path, activations)
	if err != nil {
		return Config{}, Unread{}, refused
	}
	unread, whole := whoseProblems(resolved.Config)
	if !whole {
		return Config{}, Unread{}, refused
	}
	return resolved.Config, unread, nil
}

// loadRefused follows loadResolvedSource and carries on past what is wrong with
// one agent: a persona that cannot be read is left empty, and a role definition
// that cannot be used is left as the name the agent gives. Validation then
// finds the agent at fault for each.
func loadRefused(path string, activations RoleActivationReader) (Resolved, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return Resolved{}, err
	}
	file, err := os.Open(absolute)
	if err != nil {
		return Resolved{}, err
	}
	defer file.Close()
	document, err := decodeDocumentAt(file, absolute, olderThanRepository(absolute), nil)
	if err != nil {
		return Resolved{}, err
	}
	resolved, err := resolveDocument(document, absolute, emptyWhereUnread{personaLoaderFor(absolute)})
	if err != nil {
		return Resolved{}, err
	}
	resolved.Path = absolute
	if err := resolved.followBinding(absolute); err != nil {
		return Resolved{}, err
	}
	if err := resolveIntentRepository(&resolved.Config, absolute); err != nil {
		return Resolved{}, err
	}
	if problems := installRepositoryProblems(context.Background(), resolved.Config.Install, installRepository(absolute, resolved.Config.Product)); len(problems) > 0 {
		return Resolved{}, ValidationError{Problems: problems}
	}
	if resolved.RoleDefinitions, err = LoadRoleDefinitions(absolute); err != nil {
		resolved.RoleDefinitions = nil
	}
	for name, agent := range resolved.Config.Agents {
		alone := resolved
		alone.Config.Agents = map[string]AgentConfig{name: agent}
		if alone.bindRoleDefinitions(activations) == nil {
			resolved.Config.Agents[name] = alone.Config.Agents[name]
		}
	}
	return resolved, nil
}

// emptyWhereUnread gives a persona that cannot be read as an empty one, which
// validation refuses for the agent that names it.
type emptyWhereUnread struct{ personaLoader }

func (l emptyWhereUnread) load(kind, path string) (string, string, error) {
	text, source, err := l.personaLoader.load(kind, path)
	if err != nil {
		return "", path, nil
	}
	return text, source, nil
}

// whoseProblems finds which agent or setting each problem with a configuration
// is about: the one without which the problem is gone. It is false where any
// problem is about neither, and where there is none, since then something else
// refused the configuration.
func whoseProblems(c Config) (Unread, bool) {
	left := problemsOf(c)
	if len(left) == 0 {
		return Unread{}, false
	}
	var unread Unread
	goneWithout := func(without Config) bool {
		before, remain := len(left), problemsOf(without)
		left = slices.DeleteFunc(left, func(problem string) bool { return !slices.Contains(remain, problem) })
		return len(left) < before
	}
	for _, setting := range drawnSettings {
		without := c
		setting.without(&without)
		if goneWithout(without) {
			unread.Settings = append(unread.Settings, setting.keys...)
		}
	}
	for _, name := range sortedConfiguredAgents(c.Agents) {
		without := c
		without.Agents = make(map[string]AgentConfig, len(c.Agents))
		for other, agent := range c.Agents {
			if other != name {
				without.Agents[other] = agent
			}
		}
		if goneWithout(without) {
			unread.Agents = append(unread.Agents, name)
		}
	}
	return unread, len(left) == 0
}

func problemsOf(c Config) []string {
	err := c.Validate()
	if err == nil {
		return nil
	}
	if invalid, ok := err.(ValidationError); ok {
		return slices.Clone(invalid.Problems)
	}
	return []string{err.Error()}
}
