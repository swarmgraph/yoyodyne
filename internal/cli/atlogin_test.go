package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/launchd"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// disabledList answers `launchctl print-disabled` with the listing a test
// sets, or fails as a sandboxed session's launchctl does.
type disabledList struct {
	listing string
	refuse  bool
}

func (d disabledList) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	if d.refuse {
		return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "Could not print cache: 1: Operation not permitted"}, nil
	}
	return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: d.listing}, nil
}

// The status's answer to what starts the supervisor at login reads the agent's
// file and launchd's list of jobs turned off together: installed for this
// checkout and not turned off starts it; turned off is the owner's choice,
// whether or not the file is still there; neither is nothing starting it; and
// a list that cannot be read leaves the answer unread, because an agent turned
// off and one never installed look the same on disk.
func TestTheStartAtLoginIsReadFromTheAgentAndLaunchdsListOfJobsTurnedOff(t *testing.T) {
	t.Parallel()
	const configPath = "/repo/.yoyodyne/config.yaml"
	const label = "com.yoyodyne.supervisor.calc"
	off := "disabled services = {\n\t\"" + label + "\" => disabled\n}\n"
	for _, tc := range []struct {
		name      string
		installed bool
		runner    disabledList
		state     string
		err       string
	}{
		{name: "installed", installed: true, runner: disabledList{listing: "disabled services = {\n}\n"}, state: readmodel.LoginStarts},
		{name: "missing", runner: disabledList{listing: "disabled services = {\n}\n"}, state: readmodel.LoginNothingStarts},
		{name: "turned off with the file kept", installed: true, runner: disabledList{listing: off}, state: readmodel.LoginTurnedOff},
		{name: "turned off with the file removed", runner: disabledList{listing: off}, state: readmodel.LoginTurnedOff},
		{name: "unreadable", installed: true, runner: disabledList{refuse: true}, err: "Operation not permitted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			agent := launchd.AgentFor("calc", launchd.Controller{Runner: tc.runner, UserHomeDir: func() (string, error) { return home, nil }, Getuid: func() int { return 501 }})
			if tc.installed {
				if err := agent.Install(launchd.Render(launchd.Spec{Label: agent.Label, Program: "/bin/yoyo", Args: []string{"start", "--foreground", "--config", configPath}, WorkingDirectory: "/repo"})); err != nil {
					t.Fatal(err)
				}
			}
			login, err := launchAgentAtLogin{agent: agent, configPath: configPath}.StartsAtLogin()
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("StartsAtLogin() = %+v, %v; want it unread with launchctl's message", login, err)
				}
				return
			}
			if err != nil || login.LoginState() != tc.state || login.Label != label {
				t.Fatalf("StartsAtLogin() = %+v (%s), %v; want %s", login, login.LoginState(), err, tc.state)
			}
		})
	}
}
