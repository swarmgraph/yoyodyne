package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const drawnFile = "version: 1\nextends: builtin:v1\nproduct:\n  id: example\n  repository: .\nchecks: [make test]\n"

// everyRole answers that every role definition is activated.
func everyRole(Resolved) (RoleActivationCheck, error) {
	return func(RoleDefinition) error { return nil }, nil
}

func TestWhatCannotBeReadIsNamedAndTheRestIsGiven(t *testing.T) {
	t.Parallel()
	landing := []string{"approvals.integration", "approvals.publishing", "execution.merge_queue", "execution.upstream_branch"}
	for name, test := range map[string]struct {
		more string
		want Unread
	}{
		"nothing wrong":                 {"", Unread{}},
		"an agent with no model":        {"agents:\n  developer: {model: \"\"}\n", Unread{Agents: []string{"developer"}}},
		"an agent with no such persona": {"agents:\n  architect: {persona: {version: mine, path: no-such-file.md}}\n", Unread{Agents: []string{"architect"}}},
		"two agents":                    {"agents:\n  architect: {model: \"\"}\n  developer: {model: \"\"}\n", Unread{Agents: []string{"architect", "developer"}}},
		"how a change lands":            {"approvals: {integration: sometimes}\n", Unread{Settings: landing}},
		"a count that is no number":     {"agents:\n  developer: {instances: many}\n", Unread{Agents: []string{"developer"}}},
		"an interval that is none":      {"agents:\n  night-watch: {role: program-manager, backend: claude-code, model: sonnet, lane: night, triggers: {every: sometimes}}\n", Unread{Agents: []string{"night-watch"}}},
		"half a persona, its version":   {"agents:\n  architect: {persona: {version: mine}}\n", Unread{Agents: []string{"architect"}}},
		"half a persona, its path":      {"agents:\n  architect: {persona: {path: mine.md}}\n", Unread{Agents: []string{"architect"}}},
		"half a remit":                  {"agents:\n  night-watch: {role: program-manager, backend: claude-code, model: sonnet, lane: night, remit: {version: mine}}\n", Unread{Agents: []string{"night-watch"}}},
		"a key no agent has":            {"agents:\n  developer: {modle: sonnet}\n", Unread{Agents: []string{"developer"}}},
		"a key given twice":             {"agents:\n  developer: {model: sonnet, model: haiku}\n", Unread{Agents: []string{"developer"}}},
		"an agent that is a word":       {"agents:\n  developer: sonnet\n", Unread{Agents: []string{"developer"}}},
		"a role that is a list":         {"agents:\n  extra: {role: [developer], backend: claude-code, model: sonnet}\n", Unread{Agents: []string{"extra"}}},
		"disabled and configured":       {"agents:\n  architect: {disabled: true, model: sonnet}\n", Unread{Agents: []string{"architect"}}},
		"an alias of another's value":   {"agents:\n  architect: {instances: &many many}\n  developer: {model: haiku, instances: *many}\n", Unread{Agents: []string{"architect", "developer"}}},
		"beside agents merged in":       {"agents:\n  <<: {reviewer: {model: haiku}}\n  developer: {instances: many}\n", Unread{Agents: []string{"developer"}}},
		"a queue neither on nor off":    {"execution: {merge_queue: maybe}\n", Unread{Settings: landing}},
		"an approval that is a list":    {"approvals: {integration: [automatic], publishing: automatic}\n", Unread{Settings: landing}},
		"a branch that is a list":       {"execution: {upstream_branch: [main]}\n", Unread{Settings: landing}},
		"outside messages":              {"intake: {queries: 7}\n", Unread{Settings: []string{"intake.queries"}}},
		"a queue, a count and a model":  {"execution: {merge_queue: maybe}\nagents:\n  developer: {instances: many}\n  architect: {model: \"\"}\n", Unread{Agents: []string{"architect", "developer"}, Settings: landing}},
		"a setting and an agent":        {"approvals: {integration: sometimes}\nagents:\n  developer: {model: \"\"}\n", Unread{Agents: []string{"developer"}, Settings: landing}},
	} {
		path := filepath.Join(t.TempDir(), FileName)
		if err := os.WriteFile(path, []byte(drawnFile+test.more), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, unread, err := LoadForDrawing(path, everyRole)
		if err != nil || !slices.Equal(unread.Agents, test.want.Agents) || !slices.Equal(unread.Settings, test.want.Settings) {
			t.Errorf("%s: unread %+v and %v, want %+v", name, unread, err, test.want)
			continue
		}
		if len(loaded.Agents) < 5 || loaded.Agents["reviewer"].Model == "" || slices.ContainsFunc(test.want.Agents, func(name string) bool { _, kept := loaded.Agents[name]; return !kept }) {
			t.Errorf("%s: the rest is not given: %d agents", name, len(loaded.Agents))
		}
		if _, err := LoadResolvedActivated(path, everyRole); (err != nil) != (test.more != "") {
			t.Errorf("%s: loading it to run from gives %v", name, err)
		}
	}
}

// A problem that is about no one agent and no setting with a box refuses the
// file whole, in the words loading it gives.
func TestAProblemWithNoBoxRefusesTheFile(t *testing.T) {
	t.Parallel()
	for name, content := range map[string]string{
		"a setting with no box":                drawnFile + "approvals: {work_items: sometimes}\n",
		"a key nobody knows":                   drawnFile + "no_such_key: 1\n",
		"a file that is broken":                "version: [\n",
		"a count with no box":                  drawnFile + "execution: {max_concurrent_developers: many}\n",
		"a count with no box, beside an agent": drawnFile + "execution: {max_concurrent_developers: many}\nagents:\n  developer: {instances: many}\n",
		"no version":                           "extends: builtin:v1\nagents:\n  developer: {instances: many}\n",
		"two documents":                        drawnFile + "agents:\n  developer: {instances: many}\n---\nversion: 1\n",
		"agents merged in":                     drawnFile + "agents:\n  <<: {developer: {instances: many}}\n",
		"an alias of itself":                   drawnFile + "agents: &all\n  developer: {instances: many}\n  other: *all\n",
	} {
		path := filepath.Join(t.TempDir(), FileName)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _, err := LoadForDrawing(path, everyRole)
		_, strict := LoadResolvedActivated(path, everyRole)
		if err == nil || strict == nil || err.Error() != strict.Error() {
			t.Errorf("%s: %v, want %v", name, err, strict)
		}
	}
}

// A project that extends nothing may have only one agent for a role it has to
// fill, and what is wrong with that agent is still said of that agent alone.
func TestTheOnlyDeveloperWithARoleThatCannotBeReadIsNamed(t *testing.T) {
	t.Parallel()
	for name, role := range map[string]string{"a list": "[developer]", "no role of the harness": "builder"} {
		path := filepath.Join(t.TempDir(), FileName)
		content := "version: 1\nproduct: {id: small, repository: .}\nchecks: [make test]\n" +
			"approvals: {brief: human, goals: human, designs: automatic, integration: human}\nagents:\n" +
			"  builder: {role: " + role + ", backend: claude-code, model: model-c}\n  judge: {role: reviewer, backend: claude-code, model: model-d}\n"
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, unread, err := LoadForDrawing(path, everyRole)
		if err != nil || !slices.Equal(unread.Agents, []string{"builder"}) || len(unread.Settings) != 0 || loaded.Agents["judge"].Model != "model-d" {
			t.Errorf("%s: unread %+v and %v", name, unread, err)
		}
	}
}
