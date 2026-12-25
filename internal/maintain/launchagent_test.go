package maintain

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/launchd"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// readOnlyLaunchctl answers `launchctl print-disabled` with nothing turned off,
// and remembers every command it was asked to run.
type readOnlyLaunchctl struct{ commands []string }

func (r *readOnlyLaunchctl) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	r.commands = append(r.commands, command.Name+" "+strings.Join(command.Args, " "))
	return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "disabled services = {\n}\n"}, nil
}

// launchAgentPass is a pass keeping an agent under an injected home, with a
// binary and a configuration that exist, and its record in a state directory
// of the test's own. Nothing is written under the real home.
func launchAgentPass(t *testing.T, now *time.Time) (*Pass, *launchd.Agent, *runstate.LaunchAgentStore, *readOnlyLaunchctl) {
	t.Helper()
	base := t.TempDir()
	home := filepath.Join(base, "home")
	program := filepath.Join(base, "bin", "yoyo")
	configPath := filepath.Join(base, "calc", ".yoyodyne", "config.yaml")
	for _, path := range []string{program, configPath} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	runner := &readOnlyLaunchctl{}
	agent := launchd.AgentFor("calc", launchd.Controller{Runner: runner, UserHomeDir: func() (string, error) { return home, nil }, Getuid: func() int { return 501 }})
	records, err := runstate.NewLaunchAgentStore(filepath.Join(base, "state"), "calc")
	if err != nil {
		t.Fatal(err)
	}
	pass := &Pass{
		Product: "calc",
		LaunchAgent: &LaunchAgent{
			Agent:            agent,
			Wanted:           launchd.Spec{Label: agent.Label, Program: program, Args: []string{"start", "--foreground", "--config", configPath}},
			Config:           configPath,
			GOOS:             "darwin",
			ServicesOn:       true,
			Records:          records,
			TemporaryFolders: []string{"/nowhere-temporary"},
		},
		Now: func() time.Time { return *now },
	}
	return pass, agent, records, runner
}

// An agent that keeps going missing is put back three times in 24 hours, the
// fourth write is refused and recorded with its reason, and it is put back
// again once the first of those writes is a day old. Every keeping is in the
// pass's step and in the record, and launchctl is only read.
func TestTheLaunchAgentStepPutsAMissingAgentBackThreeTimesADay(t *testing.T) {
	now := time.Date(2026, 12, 25, 9, 14, 0, 0, time.UTC)
	pass, agent, records, runner := launchAgentPass(t, &now)
	first := now
	for write := 1; write <= launchd.MaxWritesADay; write++ {
		step := pass.keepLaunchAgent(context.Background())
		if step.Name != StepLaunchAgent || step.Outcome != runstate.StepRan || !strings.Contains(step.Detail, "because it was missing") {
			t.Fatalf("write %d: step = %+v", write, step)
		}
		if _, found, _ := agent.Installed(); !found {
			t.Fatalf("write %d did not write the agent", write)
		}
		recorded, err := records.Read()
		if err != nil || recorded.Latest == nil || recorded.Latest.Outcome != string(launchd.KeepWrote) || len(recorded.Writes) != write {
			t.Fatalf("write %d: record = %+v, %v", write, recorded, err)
		}
		if err := agent.Remove(); err != nil {
			t.Fatal(err)
		}
		now = now.Add(10 * time.Minute)
	}

	step := pass.keepLaunchAgent(context.Background())
	if step.Outcome != runstate.StepSkipped || !strings.Contains(step.Detail, "put back 3 times in the last 24 hours") {
		t.Fatalf("the fourth write's step = %+v", step)
	}
	if _, found, _ := agent.Installed(); found {
		t.Fatal("the fourth write in 24 hours was made")
	}
	recorded, _ := records.Read()
	if recorded.Latest == nil || recorded.Latest.Reason != launchd.KeepWriteLimit || recorded.LatestWrite == nil || len(recorded.Writes) != launchd.MaxWritesADay {
		t.Fatalf("record after the refusal = %+v", recorded)
	}

	now = first.Add(runstate.LaunchAgentWindow)
	if step := pass.keepLaunchAgent(context.Background()); step.Outcome != runstate.StepRan {
		t.Fatalf("a day after the first write the step = %+v", step)
	}
	for _, command := range runner.commands {
		if !strings.HasPrefix(command, "launchctl print-disabled ") {
			t.Fatalf("the step ran %q; it may only read which jobs are turned off", command)
		}
	}
}

// A decline in the record is a skip with its reason, and a failed write is a
// failed step recorded as the latest failure.
func TestTheLaunchAgentStepRecordsADeclineAndAFailure(t *testing.T) {
	now := time.Date(2026, 12, 25, 9, 14, 0, 0, time.UTC)
	t.Run("a decline", func(t *testing.T) {
		pass, agent, records, _ := launchAgentPass(t, &now)
		pass.LaunchAgent.Records = declined{records}
		step := pass.keepLaunchAgent(context.Background())
		if step.Outcome != runstate.StepSkipped || !strings.Contains(step.Detail, "declined") {
			t.Fatalf("step = %+v", step)
		}
		if _, found, _ := agent.Installed(); found {
			t.Fatal("a declined agent was written")
		}
		if recorded, _ := records.Read(); recorded.Latest == nil || recorded.Latest.Reason != launchd.KeepDeclined {
			t.Fatalf("record = %+v", recorded)
		}
	})
	t.Run("a failed write", func(t *testing.T) {
		pass, agent, records, _ := launchAgentPass(t, &now)
		folder := filepath.Dir(agent.Path)
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(folder, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
		step := pass.keepLaunchAgent(context.Background())
		if step.Outcome != runstate.StepFailed || !strings.Contains(step.Detail, "could not write the launch agent") {
			t.Fatalf("step = %+v", step)
		}
		recorded, _ := records.Read()
		if recorded.LatestFailure == nil || recorded.LatestFailure.Reason != launchd.KeepWriteFailed || len(recorded.Writes) != 0 {
			t.Fatalf("record = %+v", recorded)
		}
	})
	t.Run("nothing wired", func(t *testing.T) {
		if step := (&Pass{}).keepLaunchAgent(context.Background()); step.Outcome != runstate.StepSkipped || step.Detail == "" {
			t.Fatalf("step = %+v", step)
		}
	})
}

// declined reads a record carrying a person's decline, as `yoyo setup`
// records one.
type declined struct{ *runstate.LaunchAgentStore }

func (d declined) Read() (runstate.LaunchAgentRecord, error) {
	record, err := d.LaunchAgentStore.Read()
	record.Decline = &runstate.LaunchAgentDecline{At: time.Now(), By: "yoyo setup"}
	return record, err
}
