package config

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/mason-bryant/yoyodyne/internal/domain"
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

var landingKeys = []string{"approvals.integration", "approvals.publishing", "execution.merge_queue", "execution.upstream_branch"}

// drawnSettings are the settings the picture of the workflow has a box for, in
// the groups that are marked together: the places in the file tried by
// themselves where it does not read whole, and how each group is left out of a
// configuration that does.
var drawnSettings = []struct {
	keys    []string
	decoded []string
	without func(*Config)
}{
	{landingKeys, landingKeys, func(c *Config) {
		usual := newResolution().config
		c.Approvals.Integration, c.Approvals.Publishing = "human", "human"
		c.Execution.MergeQueue, c.Execution.UpstreamBranch = usual.Execution.MergeQueue, usual.Execution.UpstreamBranch
	}},
	{[]string{"intake.queries"}, []string{"intake"}, func(c *Config) { c.Intake = Intake{} }},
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
	resolved, left, err := loadRefused(path, activations)
	if err != nil {
		return Config{}, Unread{}, refused
	}
	unread, whole := whoseProblems(resolved.Config)
	unread.Agents, unread.Settings = union(left.Agents, unread.Agents), union(left.Settings, unread.Settings)
	// With nothing named, something else refused the configuration.
	if !whole || len(unread.Agents)+len(unread.Settings) == 0 {
		return Config{}, Unread{}, refused
	}
	return resolved.Config, unread, nil
}

func union(one, other []string) []string {
	both := append(slices.Clone(one), other...)
	slices.Sort(both)
	return slices.Compact(both)
}

// loadRefused follows loadResolvedSource and carries on past what is wrong with
// one agent or one setting with a box. What does not decode or resolve is left
// out and named (partlyRead); a persona that cannot be read is left empty, and a role definition
// that cannot be used is left as the name the agent gives. Validation then
// finds the agent at fault for each of those.
func loadRefused(path string, activations RoleActivationReader) (Resolved, Unread, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return Resolved{}, Unread{}, err
	}
	source, err := os.ReadFile(absolute)
	if err != nil {
		return Resolved{}, Unread{}, err
	}
	// Whether this build is older than the file is asked of Git, so it is asked
	// once. Loading the file has already said which settings that leaves out.
	older := olderBuild(sync.OnceValues(olderThanRepository(absolute)))
	resolved, unread, err := partlyRead(source, func(part []byte) (Resolved, error) {
		document, err := decodeDocumentAt(bytes.NewReader(part), "", older, io.Discard)
		if err != nil {
			return Resolved{}, err
		}
		return resolveDocument(document, absolute, emptyWhereUnread{personaLoaderFor(absolute)})
	})
	if err != nil {
		return Resolved{}, Unread{}, err
	}
	resolved.Path = absolute
	if err := resolved.followBinding(absolute); err != nil {
		return Resolved{}, Unread{}, err
	}
	if err := resolveIntentRepository(&resolved.Config, absolute); err != nil {
		return Resolved{}, Unread{}, err
	}
	if problems := installRepositoryProblems(context.Background(), resolved.Config.Install, installRepository(absolute, resolved.Config.Product)); len(problems) > 0 {
		return Resolved{}, Unread{}, ValidationError{Problems: problems}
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
	return resolved, unread, nil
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
// problem is about neither.
func whoseProblems(c Config) (Unread, bool) {
	left := problemsOf(c)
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
		at := goneWithout(without)
		// An agent whose role is not one may be the only one meant for a role the
		// project has to fill, so each role is tried in its place too.
		if agent := c.Agents[name]; !agent.Role.Valid() {
			for _, role := range domain.Roles() {
				agent.Role = role
				without.Agents[name] = agent
				at = goneWithout(without) || at
			}
		}
		if at {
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
