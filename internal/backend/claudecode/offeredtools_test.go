package claudecode

import (
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
)

// toolsOf is the tool names an invocation passed to --tools, and false where it
// passed none.
func toolsOf(args []string) ([]string, bool) {
	value, found := optionValue(args, "--tools")
	if !found {
		return nil, false
	}
	if value == "" {
		return []string{}, true
	}
	return strings.Split(value, ","), true
}

// A developer is offered the tools its rules allow and no other: the six it
// is given, and the sub-agent tool beside them only where its sub-agent
// setting is on. A developer offered the web tools or the sub-agent tool with
// sub-agents off could only be refused them.
func TestADeveloperIsOfferedOnlyTheToolsItIsAllowed(t *testing.T) {
	t.Parallel()
	base := []string{"Bash", "Read", "Edit", "Write", "Glob", "Grep"}
	for name, test := range map[string]struct {
		subagents *backendapi.SubagentRequest
		want      []string
	}{
		"sub-agents off": {nil, base},
		"sub-agents on":  {&backendapi.SubagentRequest{Model: "sonnet"}, append(append([]string(nil), base...), "Agent", "Task")},
	} {
		command := runDeveloper(t, test.subagents)
		tools, found := toolsOf(command.Args)
		if !found || !reflect.DeepEqual(tools, test.want) {
			t.Errorf("%s: --tools = %v (passed %t), want %v", name, tools, found, test.want)
		}
		if test.subagents == nil && slices.ContainsFunc(allowedToolsOf(command.Args), func(rule string) bool { return isSubagentTool(strings.SplitN(rule, "(", 2)[0]) }) {
			t.Errorf("%s: allowed %v, want no sub-agent rule", name, allowedToolsOf(command.Args))
		}
	}
}

// The checks made before a developer is dispatched launch the CLI as the
// developer is launched, so they ask about the tools the developer is offered.
func TestTheLaunchChecksOfferTheDevelopersTools(t *testing.T) {
	t.Parallel()
	want := []string{"Bash", "Read", "Edit", "Write", "Glob", "Grep"}
	for name, args := range map[string][]string{
		"the settings check": settingsCheckArgs("{}"),
		"the sandbox probe":  sandboxProbeArgs("{}"),
	} {
		if tools, found := toolsOf(args); !found || !reflect.DeepEqual(tools, want) {
			t.Errorf("%s: --tools = %v (passed %t), want %v", name, tools, found, want)
		}
		if got := allowedToolsOf(args); !reflect.DeepEqual(got, developerTools) {
			t.Errorf("%s: allowed %v, want %v", name, got, developerTools)
		}
	}
	_, _, rules, _, err := subagentLaunch(testRunID, backendapi.SubagentRequest{Model: "sonnet"}, developerTools, developerSettings)
	if err != nil {
		t.Fatal(err)
	}
	if tools := toolNames(rules); !slices.Contains(tools, "Agent") || !slices.Contains(tools, "Task") {
		t.Errorf("the sub-agent launch names %v, want the sub-agent tool among them", tools)
	}
}

// The installed CLI, launched as a developer is against a local stand-in for
// the provider, offers the model exactly the developer's tools: no web tool,
// and no sub-agent tool unless sub-agents are on. Without --tools the same
// launch offers both, which the control confirms, since without it the check
// would pass on a CLI that ignored the flag. It skips where Claude Code is not
// installed.
func TestTheInstalledCLIOffersADeveloperOnlyItsTools(t *testing.T) {
	t.Parallel()
	binary, err := exec.LookPath("claude")
	if err != nil {
		t.Skipf("Claude Code is not installed, so what it offers cannot be asked here: %v", err)
	}
	for name, test := range map[string]struct {
		subagents *backendapi.SubagentRequest
		agent     bool
	}{
		"sub-agents off": {nil, false},
		"sub-agents on":  {&backendapi.SubagentRequest{Model: "sonnet"}, true},
	} {
		command := runDeveloper(t, test.subagents)
		offered := offeredTools(t, binary, command.Dir, command.Args)
		if len(offered) == 0 {
			t.Fatalf("%s: the CLI sent the stand-in no tools", name)
		}
		for _, tool := range offered {
			if tool == "Agent" && test.agent {
				continue
			}
			if !slices.Contains(toolNames(developerTools), tool) {
				t.Errorf("%s: the CLI offered %q; it offered %v", name, tool, offered)
			}
		}
		if slices.Contains(offered, "Agent") != test.agent {
			t.Errorf("%s: the CLI offered %v, want the sub-agent tool %t", name, offered, test.agent)
		}
	}
	command := runDeveloper(t, nil)
	args := slices.Clone(command.Args)
	index := slices.Index(args, "--tools")
	args = slices.Delete(args, index, index+2)
	if offered := offeredTools(t, binary, command.Dir, args); !slices.Contains(offered, "WebFetch") || !slices.Contains(offered, "Agent") {
		t.Errorf("without --tools the CLI offered %v, which holds no web or sub-agent tool, so this check shows nothing", offered)
	}
}

// offeredTools is every tool name the CLI, run with args, sent the stand-in
// provider. Claude Code may add a placeholder for tools it would load later,
// which is not a tool the model can call, and it is left out.
func offeredTools(t *testing.T, binary, directory string, args []string) []string {
	t.Helper()
	sent, output := sentToTheProvider(t, binary, directory, "hello", args)
	decoder := json.NewDecoder(strings.NewReader(sent))
	var offered []string
	for {
		var body struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		}
		if err := decoder.Decode(&body); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("read what the CLI sent: %v: %s", err, output)
		}
		for _, tool := range body.Tools {
			if tool.Name != "DeferredToolPlaceholder" && !slices.Contains(offered, tool.Name) {
				offered = append(offered, tool.Name)
			}
		}
	}
	return offered
}
