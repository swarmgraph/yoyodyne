package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/launchd"
	"github.com/mason-bryant/yoyodyne/internal/machinedash"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// fakeLaunchd answers launchctl for any job as a machine would: a job is
// loaded once bootstrapped and until booted out, and every command is kept.
type fakeLaunchd struct {
	loaded   map[string]bool
	commands []string
}

func (f *fakeLaunchd) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	joined := command.Name + " " + strings.Join(command.Args, " ")
	f.commands = append(f.commands, joined)
	target := command.Args[len(command.Args)-1]
	label := filepath.Base(target)
	label = strings.TrimSuffix(label, ".plist")
	switch command.Args[0] {
	case "print":
		if !f.loaded[label] {
			return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 113}, nil
		}
	case "bootstrap":
		f.loaded[label] = true
	case "bootout":
		f.loaded[label] = false
	}
	return execution.ProcessResult{Status: execution.ProcessSucceeded}, nil
}

// withFakeLaunchAgents puts the watch's agent and the one dashboard's under a
// home of the test's own, driven by one fake launchd.
func withFakeLaunchAgents(t *testing.T) (*fakeLaunchd, *launchd.Agent, *launchd.Agent) {
	t.Helper()
	withDirectorWatchFakes(t)
	userHome := t.TempDir()
	fake := &fakeLaunchd{loaded: map[string]bool{}}
	controller := launchd.Controller{Runner: fake, UserHomeDir: func() (string, error) { return userHome, nil }, Getuid: func() int { return 501 }}
	watch, dashboard := launchd.DirectorAgent(controller), launchd.DirectorDashboardAgent(controller)
	directorAgent = func() *launchd.Agent { return watch }
	oneDashboardAgent = func() *launchd.Agent { return dashboard }
	return fake, watch, dashboard
}

func programOf(t *testing.T, agent *launchd.Agent) string {
	t.Helper()
	content, found, err := agent.Installed()
	if err != nil || !found {
		t.Fatalf("%s is not installed (%v)", agent.Label, err)
	}
	args, err := launchd.ProgramArguments(content)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(args, " ")
}

// `yoyo director start` installs the watch's agent and the one dashboard's
// from the same binary, the one dashboard running in the machine home it
// covers and printing no token; `yoyo director stop` stops both and removes
// the one dashboard's, so a factory there serves its own page again.
func TestDirectorStartInstallsTheOneDashboardWithTheWatchAndStopRemovesIt(t *testing.T) {
	home := t.TempDir()
	fake, watch, dashboard := withFakeLaunchAgents(t)
	withDirectorReader(t, listingOnly(home))

	stdout, stderr, code := runCLI(t, "director", "start")
	if code != 0 || !strings.Contains(stdout, "started the director's watch through its launch agent com.yoyodyne.director") || !strings.Contains(stdout, "started the one dashboard from the same build through its launch agent com.yoyodyne.director.dashboard") {
		t.Fatalf("director start = %d, %q, %q", code, stdout, stderr)
	}
	if got := programOf(t, watch); got != "/bin/yoyo director start --foreground" {
		t.Errorf("the watch's agent runs %q", got)
	}
	if got := programOf(t, dashboard); got != "/bin/yoyo director dashboard --launched" {
		t.Errorf("the one dashboard's agent runs %q", got)
	}
	if !dashboard.RunsFor(home) || !fake.loaded[launchd.DirectorDashboardLabel] || !fake.loaded[launchd.DirectorLabel] {
		t.Fatalf("after start: runs for the home %t, loaded %v", dashboard.RunsFor(home), fake.loaded)
	}

	stdout, stderr, code = runCLI(t, "director", "stop")
	if code != 0 || !strings.Contains(stdout, "the one dashboard is stopped and its launch agent com.yoyodyne.director.dashboard removed") {
		t.Fatalf("director stop = %d, %q, %q", code, stdout, stderr)
	}
	if _, found, _ := dashboard.Installed(); found || fake.loaded[launchd.DirectorDashboardLabel] || fake.loaded[launchd.DirectorLabel] {
		t.Fatalf("after stop: one dashboard installed %t, loaded %v", found, fake.loaded)
	}
}

// A second `yoyo director start` while the one dashboard runs, after a person
// was bound under dashboard.people, restarts that dashboard rather than
// leaving the process that read the earlier list, says so, and says whose own
// token it now accepts, never the token.
func TestDirectorStartRestartsARunningOneDashboardAndSaysWhomItAccepts(t *testing.T) {
	home := t.TempDir()
	fake, _, dashboard := withFakeLaunchAgents(t)
	withDirectorReader(t, listingOnly(home))
	previousKeychain := directorKeychain
	directorKeychain = func(string) machinedash.SecretReader { return nil }
	t.Cleanup(func() { directorKeychain = previousKeychain })

	stdout, stderr, code := runCLI(t, "director", "start")
	if code != 0 || !strings.Contains(stdout, "started the one dashboard") || !strings.Contains(stdout, "nobody is bound to a token of their own") {
		t.Fatalf("first director start = %d, %q, %q", code, stdout, stderr)
	}

	if err := os.MkdirAll(filepath.Join(home, director.DirectoryName), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, director.DirectoryName, director.ConfigFile), []byte("dashboard:\n  people:\n    mason-bryant:\n      token: file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	receipt, err := machinedash.PublishToken(home, strings.Repeat("s", 64))
	if err != nil {
		t.Fatal(err)
	}
	defer receipt.Withdraw()
	token := strings.Repeat("p", 64)
	if err := os.WriteFile(machinedash.PersonFile(home, "mason-bryant"), []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake.commands = nil

	stdout, stderr, code = runCLI(t, "director", "start")
	if code != 0 || !strings.Contains(stdout, "restarted the one dashboard on the same build through its launch agent com.yoyodyne.director.dashboard") ||
		!strings.Contains(stdout, "the one dashboard accepts mason-bryant's own token") || strings.Contains(stdout+stderr, token) {
		t.Fatalf("second director start = %d, %q, %q", code, stdout, stderr)
	}
	restarted := false
	for _, command := range fake.commands {
		if command == "launchctl kickstart -k gui/501/"+launchd.DirectorDashboardLabel {
			restarted = true
		}
	}
	if !restarted || !fake.loaded[launchd.DirectorDashboardLabel] || !dashboard.RunsFor(home) {
		t.Fatalf("the running one dashboard was not restarted:\n%s", strings.Join(fake.commands, "\n"))
	}

	// A person whose token is not stored is named with the reason, so the
	// refusal they meet on the page is explained where start was typed.
	if err := os.Remove(machinedash.PersonFile(home, "mason-bryant")); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = runCLI(t, "director", "start")
	if code != 0 || !strings.Contains(stderr, "mason-bryant is not bound to a token of their own") || strings.Contains(stdout, "accepts mason-bryant") {
		t.Fatalf("director start with the token missing = %d, %q, %q", code, stdout, stderr)
	}
}

// `yoyo director stop` leaves nothing installed that would start the watch or
// the one dashboard at the next login, says so, and says so again run a
// second time; `yoyo director start` then puts both launch agents back.
func TestDirectorStopLeavesNothingToStartAtLoginAndStartPutsItBack(t *testing.T) {
	home := t.TempDir()
	fake, watch, dashboard := withFakeLaunchAgents(t)
	withDirectorReader(t, listingOnly(home))

	if stdout, stderr, code := runCLI(t, "director", "start"); code != 0 {
		t.Fatalf("director start = %d, %q, %q", code, stdout, stderr)
	}
	until := "nothing starts the director's watch or the one dashboard again, at login or otherwise, until `yoyo director start` is run"
	for round := 1; round <= 2; round++ {
		stdout, stderr, code := runCLI(t, "director", "stop")
		if code != 0 || !strings.Contains(stdout, until) {
			t.Fatalf("director stop, round %d = %d, %q, %q", round, code, stdout, stderr)
		}
		removed := strings.Contains(stdout, "the director's watch's launch agent com.yoyodyne.director is removed, so it does not start the watch at the next login")
		if removed != (round == 1) {
			t.Errorf("director stop, round %d, says the watch's agent was removed: %t, in %q", round, removed, stdout)
		}
		if _, found, _ := watch.Installed(); found {
			t.Fatalf("after stop, round %d: the watch's launch agent is still installed", round)
		}
		if _, found, _ := dashboard.Installed(); found {
			t.Fatalf("after stop, round %d: the one dashboard's launch agent is still installed", round)
		}
		if fake.loaded[launchd.DirectorLabel] || fake.loaded[launchd.DirectorDashboardLabel] {
			t.Fatalf("after stop, round %d: loaded %v", round, fake.loaded)
		}
	}

	stdout, stderr, code := runCLI(t, "director", "start")
	if code != 0 || !strings.Contains(stdout, "started the director's watch through its launch agent com.yoyodyne.director") {
		t.Fatalf("director start after stop = %d, %q, %q", code, stdout, stderr)
	}
	if got := programOf(t, watch); got != "/bin/yoyo director start --foreground" {
		t.Errorf("after start again, the watch's agent runs %q", got)
	}
	if got := programOf(t, dashboard); got != "/bin/yoyo director dashboard --launched" {
		t.Errorf("after start again, the one dashboard's agent runs %q", got)
	}
	if !fake.loaded[launchd.DirectorLabel] || !fake.loaded[launchd.DirectorDashboardLabel] {
		t.Fatalf("after start again: loaded %v", fake.loaded)
	}
}

// A watch its launch agent runs from an older binary is moved onto the
// binary `yoyo director start` runs from before the one dashboard is
// installed, so both run one build; and that build's watch starts, and keeps
// reading, with a person bound under dashboard.people, which an older build's
// loader would refuse.
func TestDirectorStartMovesAnOlderWatchOntoItsBuildBeforeTheOneDashboard(t *testing.T) {
	home := t.TempDir()
	fake, watch, dashboard := withFakeLaunchAgents(t)
	withDirectorReader(t, listingOnly(home))
	if err := watch.Install(launchd.Render(launchd.Spec{Label: watch.Label, Program: "/old/yoyo", Args: []string{"director", "start", "--foreground"}, WorkingDirectory: home})); err != nil {
		t.Fatal(err)
	}
	fake.loaded[launchd.DirectorLabel] = true
	lease, held, err := runstate.TryLeasePathNamingHolder(filepath.Join(home, director.DirectoryName, director.LeaseFile), "older watch")
	if err != nil || !held {
		t.Fatalf("take the watch's lease: %v, %v", held, err)
	}
	defer lease.Release()

	stdout, stderr, code := runCLI(t, "director", "start")
	if code != 0 || !strings.Contains(stdout, "moved the director's watch, which was running as pid") || strings.Contains(stdout, "refused") {
		t.Fatalf("director start over a running watch = %d, %q, %q", code, stdout, stderr)
	}
	if watchRuns, dashboardRuns := programOf(t, watch), programOf(t, dashboard); !strings.HasPrefix(watchRuns, "/bin/yoyo ") || !strings.HasPrefix(dashboardRuns, "/bin/yoyo ") {
		t.Fatalf("the watch runs %q and the one dashboard %q, want one build", watchRuns, dashboardRuns)
	}
	moved, installed := -1, -1
	for i, command := range fake.commands {
		if strings.HasPrefix(command, "launchctl bootstrap gui/501 ") && strings.HasSuffix(command, launchd.DirectorLabel+".plist") && moved < 0 {
			moved = i
		}
		if strings.HasPrefix(command, "launchctl bootstrap gui/501 ") && strings.HasSuffix(command, launchd.DirectorDashboardLabel+".plist") {
			installed = i
		}
	}
	if moved < 0 || installed < 0 || moved > installed {
		t.Fatalf("the watch was not moved before the one dashboard was installed:\n%s", strings.Join(fake.commands, "\n"))
	}
	lease.Release()

	if err := os.WriteFile(filepath.Join(home, director.DirectoryName, "config.yaml"), []byte("dashboard:\n  people:\n    mason:\n      token: file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	listing := listingOnly(home)
	reads := 0
	reader := director.Reader{Self: "/bin/yoyo", Run: func(ctx context.Context, name string, args []string, dir string, limit time.Duration) ([]byte, error) {
		if args[0] == "status" {
			if reads++; reads == 3 {
				cancel()
			}
		}
		return listing(ctx, name, args, dir, limit)
	}}
	var out, errs strings.Builder
	if code := runDirectorWatch(ctx, reader, home, &out, &errs); code != 0 || strings.Contains(errs.String(), "this reading failed") {
		t.Fatalf("the watch on this build exited %d with dashboard.people set: %s", code, errs.String())
	}
	alerts, err := director.LoadAlerts(home)
	if err != nil {
		t.Fatal(err)
	}
	if entry := alerts.Factories["calc"]; entry.Seen != director.Stopped || entry.SeenReadings < 2 {
		t.Fatalf("alerts.json holds %+v, want calc read stopped more than once", entry)
	}
}

// Whether the director runs the one dashboard is read off its agent's
// property list: installed for this machine home, yes; for another, or not
// installed, or off macOS, no.
func TestOneDashboardRunsOnlyForTheMachineHomeItsAgentNames(t *testing.T) {
	userHome, machineHome := t.TempDir(), t.TempDir()
	getenv := func(name string) string {
		if name == "YOYODYNE_STATE_HOME" {
			return machineHome
		}
		return ""
	}
	homeDir := func() (string, error) { return userHome, nil }
	if OneDashboardRuns(getenv, homeDir, "darwin") {
		t.Fatal("the one dashboard runs with no agent installed")
	}
	agent := launchd.DirectorDashboardAgent(launchd.Controller{UserHomeDir: homeDir})
	if err := agent.Install(oneDashboardSpec(agent, "/bin/yoyo", machineHome)); err != nil {
		t.Fatal(err)
	}
	if !OneDashboardRuns(getenv, homeDir, "darwin") {
		t.Fatal("the one dashboard does not run with its agent installed for this home")
	}
	if OneDashboardRuns(getenv, homeDir, "linux") {
		t.Fatal("the one dashboard runs off macOS")
	}
	if err := agent.Install(oneDashboardSpec(agent, "/bin/yoyo", t.TempDir())); err != nil {
		t.Fatal(err)
	}
	if OneDashboardRuns(getenv, homeDir, "darwin") {
		t.Fatal("the one dashboard runs for a home its agent does not name")
	}
}
