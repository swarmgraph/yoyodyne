package config

import (
	"os"
	"path/filepath"
	"reflect"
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
		"a setting and an agent":        {"approvals: {integration: sometimes}\nagents:\n  developer: {model: \"\"}\n", Unread{Agents: []string{"developer"}, Settings: landing}},
	} {
		path := filepath.Join(t.TempDir(), FileName)
		if err := os.WriteFile(path, []byte(drawnFile+test.more), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, unread, err := LoadForDrawing(path, everyRole)
		if err != nil || !reflect.DeepEqual(unread, test.want) {
			t.Errorf("%s: unread %+v and %v, want %+v", name, unread, err, test.want)
			continue
		}
		if len(loaded.Agents) < 5 || loaded.Agents["reviewer"].Model == "" {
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
		"a setting with no box": drawnFile + "approvals: {work_items: sometimes}\n",
		"a key nobody knows":    drawnFile + "no_such_key: 1\n",
		"a file that is broken": "version: [\n",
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
