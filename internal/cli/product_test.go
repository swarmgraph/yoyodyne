package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend/codex/codextest"
	"github.com/mason-bryant/yoyodyne/internal/buildinfo"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/harnesssecrets"
	"github.com/mason-bryant/yoyodyne/internal/home/hometest"
	"github.com/mason-bryant/yoyodyne/internal/launchd"
	"github.com/mason-bryant/yoyodyne/internal/logread"
	"github.com/mason-bryant/yoyodyne/internal/maintenancejob"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/shutdown"
	"github.com/mason-bryant/yoyodyne/internal/slack"
	"github.com/mason-bryant/yoyodyne/internal/supervise"
)

// productHelperVariable is how the test below tells the process `yoyo start`
// detaches to be the harness rather than to run tests. The supervisor is a
// process of its own by design — it has to outlive the verb that started it —
// so the verb is exercised by actually detaching one, from this binary, and
// stopping it again.
const productHelperVariable = "YOYODYNE_PRODUCT_TEST_COMMAND"

// supervisorRecordBound is how long the start test lets the detached
// supervisor take to record the parts. The verb waits for that record itself,
// looking every tenth of a second and reporting as soon as it is there, so on
// an idle machine this costs nothing; the bound is only the ceiling, and it is
// generous because a supervisor started under the race detector on a busy
// machine has taken more than the operator's fifteen seconds.
const supervisorRecordBound = 3 * time.Minute

// helperBound is how long a process started from this binary as the harness
// lives if nothing stops it. It outlasts every wait a test puts on one — the
// supervisor's record, and a stop's grace after it — so a helper the machine is
// slow to start is never one that has ended itself while a test still expects
// it to be running.
const helperBound = supervisorRecordBound + supervise.StopGrace + time.Minute

func TestMain(m *testing.M) {
	if os.Getenv(productHelperVariable) == "" {
		// No test here leaves a record in the machine's live home, whatever
		// the private default store below misses (hometest).
		// Nor does any reach the Codex home of whoever runs the suite: every
		// test, and every process one starts, is given an empty one
		// (codextest). It is made inside the guard, under the temporary
		// directory the guard gives the tests.
		os.Exit(hometest.GuardLiveHomes(func() int {
			return codextest.Run(func() int { return runCLITests(m) }, os.Stderr)
		}, os.Stderr))
	}
	// The process answers a stop signal exactly as the real binary does, and it
	// carries a bound of its own: a helper the test failed to stop ends itself
	// rather than running on the machine after the test is over.
	ctx, stop := shutdown.Answering(context.Background(), os.Stderr)
	ctx, cancel := context.WithTimeout(ctx, helperBound)
	code := RunContext(ctx, os.Args[1:], os.Stdout, os.Stderr, "test")
	cancel()
	stop()
	os.Exit(code)
}

func runCLITests(m *testing.M) int {
	// The harness develops itself, so this suite is run from a developer's
	// own shell as often as from the harness's check -- and that shell is
	// marked as the developer's, which the verbs that record a person's
	// decision refuse. The tests exercise those verbs as a person would, so
	// the marker is cleared here; the tests that assert the refusal set it
	// again for themselves.
	os.Unsetenv(execution.AgentRoleVariable)
	// Every CLI test and detached helper inherits a private default store.
	root, err := os.MkdirTemp("", "yoyodyne-cli-state-")
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("YOYODYNE_STATE_HOME", root); err != nil {
		panic(err)
	}
	// No test reaches the network: the probe `yoyo start` makes of GitHub succeeds.
	reachGitHub = func(context.Context) error { return nil }
	code := m.Run()
	// Direct supervisor and installer tests must use their product's own
	// store, rather than leaking records into even the suite's default.
	paths, err := filepath.Glob(filepath.Join(root, "projects", "*", "state", "config-readers", "supervisor-*.json"))
	if err != nil || len(paths) != 0 {
		fmt.Fprintf(os.Stderr, "supervisor tests leaked configuration records into the default state: %v, %v\n", paths, err)
		code = 1
	}
	// The store began as a new machine home, and every command the suite ran
	// without a home of its own wrote into it. A products/ directory in it
	// would switch the whole home to the earlier layout under every store
	// reading it (home.EarlierLayout), so a writer that made one fails here.
	if _, err := os.Stat(filepath.Join(root, "products")); !os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "a new machine home acquired a products/ directory, which switches it to the earlier layout: %v\n", err)
		code = 1
	}
	os.RemoveAll(root)
	return code
}

// A product with every part off, so starting it exercises the supervisor and
// nothing that would spawn a scheduler or ask a keychain.
const quietProductConfig = validConfig + `services:
  slack:
    enabled: false
  dashboard:
    enabled: false
  scheduler:
    enabled: false
  maintenance:
    enabled: false
`

// One verb starts the product and one stops it; a second start while it runs
// says so and does nothing; and what is started is a process of its own, found
// again by its lease and its record rather than by anything the first verb
// kept.
func TestTheProductStartsOnceStopsOnceAndASecondStartDoesNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the supervisor is detached and signalled on the Unix hosts Yoyodyne supports")
	}
	stateRoot := t.TempDir()
	t.Setenv("YOYODYNE_STATE_HOME", stateRoot)
	t.Setenv(productHelperVariable, "1")
	// The real verb retires the operator's maintenance launchd job from the
	// home it runs under, so this one runs under a home of its own: a job
	// found there is none, and the machine's own is never touched.
	t.Setenv("HOME", t.TempDir())
	configPath := writeConfig(t, quietProductConfig)
	// The report is checked for every part, which the verb gives only once the
	// supervisor has recorded them: it waits for the record naming the process
	// it started, and this test raises that wait's ceiling to one a slow machine
	// fits under (supervisorRecordBound). The test cannot run in parallel, so
	// nothing else reads the wait meanwhile.
	defaultWait := startWait
	startWait = supervisorRecordBound
	t.Cleanup(func() { startWait = defaultWait })
	// The test may itself run where certificates cannot be verified, which is
	// not what it is about (TestStartRefusesToDetachASupervisorThatCannotVerifyGitHub is).
	defaultProbe := forgeTrustProbe
	forgeTrustProbe = func() error { return nil }
	t.Cleanup(func() { forgeTrustProbe = defaultProbe })
	store, err := runstate.NewSupervisionStore(stateRoot, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	// Whatever the test finds, the process it started does not outlive it: the
	// cleanup is registered before the start, so a failure anywhere after it
	// still stops the supervisor the record names and collects it.
	t.Cleanup(func() {
		if recorded, found, err := store.Load(); err == nil && found && recorded.PID > 0 {
			stopTestProcess(recorded.PID)
		}
	})

	stdout, stderr, code := runCLI(t, "start", "--config", configPath)
	if code != 0 {
		t.Fatalf("start code = %d, stderr %q", code, stderr)
	}
	if strings.Contains(stdout, "still bringing the parts up") {
		// The supervisor's own log says where it was when the ceiling passed,
		// which is what the next person to see this needs.
		logRoot, logPath := store.SupervisorLog()
		said, _ := os.ReadFile(filepath.Join(logRoot, filepath.FromSlash(logPath)))
		t.Fatalf("the supervisor recorded nothing within %s; start said %q, and the supervisor's log says %q", supervisorRecordBound, stdout, said)
	}
	for _, want := range []string{"started the supervisor for yoyodyne as pid", "slack: off", "dashboard: off", "scheduler: off", "maintenance: off", "yoyo stop"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("start said %q, want %q in it", stdout, want)
		}
	}
	recorded, found, err := store.Load()
	if err != nil || !found {
		t.Fatalf("Load() = %t, %v after start, want the supervisor's record", found, err)
	}
	if running, err := store.Running(); err != nil || !running {
		t.Fatalf("Running() = %t, %v after start, want the detached supervisor holding its lease", running, err)
	}

	stdout, stderr, code = runCLI(t, "start", "--config", configPath, "--json")
	if code != 0 {
		t.Fatalf("second start code = %d, stderr %q", code, stderr)
	}
	var second startReport
	if err := json.Unmarshal([]byte(stdout), &second); err != nil {
		t.Fatalf("second start wrote %q, want JSON: %v", stdout, err)
	}
	if second.Started || second.PID != recorded.PID || second.Recorded == nil {
		t.Fatalf("second start = %+v, want nothing started and the running supervisor named", second)
	}
	if running, err := store.Running(); err != nil || !running {
		t.Fatalf("Running() = %t, %v after a second start, want the first supervisor still there", running, err)
	}

	// The reading `yoyo status` takes is wired to the same record.
	if sources := standingSources(configPath); sources.Supervision == nil {
		t.Error("standingSources() wired nothing to read the supervisor, so `yoyo status` cannot say a part is degraded")
	}

	stdout, stderr, code = runCLI(t, "stop", "--config", configPath)
	if code != 0 {
		t.Fatalf("stop code = %d, stderr %q stdout %q", code, stderr, stdout)
	}
	if !strings.Contains(stdout, fmt.Sprintf("supervisor: stopped pid %d", recorded.PID)) {
		t.Errorf("stop said %q, want the supervisor stopped by pid", stdout)
	}
	if running, err := store.Running(); err != nil || running {
		t.Fatalf("Running() = %t, %v after stop, want the lease let go", running, err)
	}

	stdout, _, code = runCLI(t, "stop", "--config", configPath)
	if code != 0 || !strings.Contains(stdout, "supervisor: was not running") {
		t.Errorf("stopping a stopped product = %d %q, want it said to be not running and no failure", code, stdout)
	}
}

// recordingLauncher stands in for the detached launcher: it records what it
// was asked to start and runs a supervisor in this process against the same
// store, which is what the detached one would do.
type recordingLauncher struct {
	launched []slack.Launch
	store    *runstate.SupervisionStore
	children []supervise.Child
	cancel   context.CancelFunc
	done     chan struct{}
}

func (l *recordingLauncher) Launch(spec slack.Launch) (int, error) {
	l.launched = append(l.launched, spec)
	ctx, cancel := context.WithCancel(context.Background())
	l.cancel = cancel
	l.done = make(chan struct{})
	supervisor := &supervise.Supervisor{
		Records:  l.store,
		Product:  "yoyodyne",
		Children: l.children,
		Off:      []config.ServiceName{config.ServiceMaintenance},
		Poll:     time.Millisecond,
		PID:      4242,
	}
	go func() {
		defer close(l.done)
		_ = supervisor.Run(ctx)
	}()
	return 4242, nil
}

type startedChild struct {
	name    config.ServiceName
	running bool
}

func (c *startedChild) Name() config.ServiceName              { return c.name }
func (c *startedChild) Running(context.Context) (bool, error) { return c.running, nil }
func (c *startedChild) Ensure(context.Context) (supervise.Ensured, error) {
	c.running = true
	return supervise.Ensured{Started: true, PID: 77, Log: "/state/" + string(c.name) + ".log"}, nil
}
func (c *startedChild) Stop(context.Context) (supervise.Stopped, error) {
	c.running = false
	return supervise.Stopped{WasRunning: true, PID: 77}, nil
}

// What `yoyo start` says is what the supervisor recorded: each part by name,
// running as the process it was started as, off where the section leaves it
// off. The
// supervisor is started with the Slack variables taken out of its environment
// and told which configuration to read.
func TestStartSaysWhatTheSupervisorRecordedAboutEachPart(t *testing.T) {
	t.Parallel()

	stateRoot := t.TempDir()
	store, err := runstate.NewSupervisionStore(stateRoot, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := config.LoadResolved(writeConfig(t, validConfig))
	if err != nil {
		t.Fatal(err)
	}
	launcher := &recordingLauncher{store: store, children: []supervise.Child{
		&startedChild{name: config.ServiceSlack},
		&startedChild{name: config.ServiceDashboard},
		&startedChild{name: config.ServiceScheduler},
	}}
	p := &product{
		resolved:  resolved,
		stateRoot: stateRoot,
		store:     store,
		program:   "/opt/yoyo/bin/yoyo",
		launcher:  launcher,
		environ:   []string{"HOME=/Users/mason", slack.BotTokenVariable + "=xoxb-secret", slack.AppTokenVariable + "=xapp-secret"},
		now:       time.Now,
	}
	var stdout, stderr strings.Builder
	if code := p.start(context.Background(), &stdout, &stderr, false); code != 0 {
		t.Fatalf("start code = %d, stderr %q", code, stderr.String())
	}
	defer func() {
		launcher.cancel()
		<-launcher.done
	}()
	for _, want := range []string{
		"started the supervisor for yoyodyne as pid 4242",
		"slack: running as pid 77, logging to /state/slack.log",
		"dashboard: running as pid 77, logging to /state/dashboard.log",
		"scheduler: running as pid 77",
		"maintenance: off",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("start said:\n%s\nwant %q in it", stdout.String(), want)
		}
	}
	if len(launcher.launched) != 1 {
		t.Fatalf("launched %d processes, want the one supervisor", len(launcher.launched))
	}
	launch := launcher.launched[0]
	if launch.Program != "/opt/yoyo/bin/yoyo" || strings.Join(launch.Args, " ") != "start --foreground --config "+resolved.Path {
		t.Errorf("launched %s %v, want this binary as the foreground supervisor reading this configuration", launch.Program, launch.Args)
	}
	if strings.Join(launch.Env, " ") != "HOME=/Users/mason "+supervise.StartVariable+"="+supervise.StartedByYoyoStart {
		t.Errorf("supervisor environment = %v, want the Slack variables taken out and `yoyo start` named as what started it", launch.Env)
	}
	if launch.LogRoot != stateRoot || !strings.HasSuffix(launch.Log, "supervisor/supervisor.log") {
		t.Errorf("supervisor log = %q under %q, want it beside the supervisor's record", launch.Log, launch.LogRoot)
	}
}

// The real parts are assembled from the services section: a part that is off
// is off, and the dashboard and the scheduler are children, the dashboard on
// the configured port with the token source the section names. No enabled part
// is left waiting to be adopted.
func TestTheRealPartsFollowTheServicesSection(t *testing.T) {
	t.Parallel()

	resolved, err := config.LoadResolved(writeConfig(t, validConfig+`services:
  slack:
    enabled: false
  dashboard:
    enabled: true
  scheduler:
    enabled: true
  maintenance:
    enabled: true
`))
	if err != nil {
		t.Fatal(err)
	}
	p := &product{resolved: resolved, stateRoot: t.TempDir(), program: "/opt/yoyo/bin/yoyo", launcher: slack.DetachedLauncher{}, goos: "darwin"}
	children, notYet, off, err := p.realChildren()
	if err != nil {
		t.Fatalf("realChildren() error = %v", err)
	}
	if len(children) != 2 || children[0].Name() != config.ServiceDashboard || children[1].Name() != config.ServiceScheduler {
		t.Fatalf("children = %v, want the dashboard and then the scheduler", children)
	}
	dashboardPart := children[0].(dashboardChild)
	if dashboardPart.port != config.DefaultDashboardPort || dashboardPart.source != config.DashboardTokenGenerated ||
		dashboardPart.log != "projects/yoyodyne/state/dashboard.log" || dashboardPart.program != "/opt/yoyo/bin/yoyo" {
		t.Errorf("dashboard child = port %d, token %q, log %q, program %q", dashboardPart.port, dashboardPart.source, dashboardPart.log, dashboardPart.program)
	}
	scheduler := children[1].(schedulerChild)
	if scheduler.logRoot != p.stateRoot || scheduler.log != "projects/yoyodyne/state/scheduler.log" {
		t.Fatalf("watch output = %q under %q", scheduler.log, scheduler.logRoot)
	}
	outputPath := filepath.Join(scheduler.logRoot, filepath.FromSlash(scheduler.log))
	if err := os.MkdirAll(filepath.Dir(outputPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outputPath, []byte("watch output\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cursor := int64(0)
	reader := logread.Reader{StateRoot: p.stateRoot, ProductID: "yoyodyne"}
	results, err := reader.Read(context.Background(), []logread.Request{{Record: "watch", Name: "output", Cursor: &cursor, MaxBytes: 1024}})
	if err != nil || len(results) != 1 || results[0].Content != "watch output\n" {
		t.Fatalf("log.read of watch output = %v, %v", results, err)
	}
	// The maintenance pass is the supervisor's own rather than a process, so it
	// is neither a child nor a part waiting to be adopted, and nothing else is
	// waiting either.
	if len(notYet) != 0 {
		t.Errorf("notYet = %+v, want nothing left waiting to be adopted", notYet)
	}
	if len(off) != 1 || off[0] != config.ServiceSlack {
		t.Errorf("off = %v, want slack", off)
	}

	// A scheduler that is not running is nothing to stop, and says so.
	stopped, err := children[1].Stop(context.Background())
	if err != nil || stopped.WasRunning {
		t.Errorf("Stop() of a scheduler that is not running = %+v, %v, want nothing stopped and no failure", stopped, err)
	}
}

// The sink reads its tokens from their files in the services folder on every
// platform, so a machine without the macOS keychain starts it the same way: with
// nothing stored it is unstartable for want of the tokens, naming them, and
// never for want of a keychain.
func TestTheSinkReadsItsTokensFromTheirFilesWhereThereIsNoKeychain(t *testing.T) {
	t.Parallel()

	stateRoot := t.TempDir()
	store, err := slack.NewStore(stateRoot, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	child := slackChild{store: store, goos: "linux", supervisor: slack.Supervisor{
		Store:    store,
		Secrets:  runstate.SecretFiles{Root: stateRoot},
		Launcher: refusingLauncher{},
	}}
	ensured, err := child.Ensure(context.Background())
	if err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}
	if strings.Contains(ensured.Unstartable, "keychain") || !strings.Contains(ensured.Unstartable, "yoyo-slack-bot.yoyodyne") || !strings.Contains(ensured.Unstartable, "services folder") {
		t.Errorf("Unstartable = %q, want the token files named and no keychain", ensured.Unstartable)
	}
}

// refusingLauncher fails any start, for a test that must start nothing.
type refusingLauncher struct{}

func (refusingLauncher) Launch(slack.Launch) (int, error) {
	return 0, errors.New("nothing is started in this test")
}

// Both verbs are in the command list and the help, because they are what an
// operator reaches for first.
func TestStartAndStopAreListedAmongTheCommands(t *testing.T) {
	t.Parallel()

	var usage strings.Builder
	printUsage(&usage)
	for _, want := range []string{"  start ", "  stop "} {
		if !strings.Contains(usage.String(), want) {
			t.Errorf("usage does not list %q", strings.TrimSpace(want))
		}
	}
	var start, stop strings.Builder
	printStartUsage(&start)
	printStopUsage(&stop)
	for _, want := range []string{"yoyo slack ensure", "yoyo work --watch", "degraded", "--foreground", "second start"} {
		if !strings.Contains(start.String(), want) {
			t.Errorf("start usage does not say %q", want)
		}
	}
	for _, want := range []string{"reverse", "for a restart", "yoyo pause"} {
		if !strings.Contains(stop.String(), want) {
			t.Errorf("stop usage does not say %q", want)
		}
	}
}

// machineRunner is the machine the supervisor is installed on: launchd holding
// the operator's maintenance job until it is booted out, and a checkout whose
// branch has landed something the product's binary is made of. It records the
// build it is asked for, and ends the supervisor once it has one.
type machineRunner struct {
	mu         sync.Mutex
	loaded     bool
	loadedFrom string
	asked      []string
	builds     []execution.Command
	built      func()
}

func (m *machineRunner) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	joined := strings.Join(append([]string{command.Name}, command.Args...), " ")
	m.asked = append(m.asked, joined)
	succeeded := execution.ProcessResult{Status: execution.ProcessSucceeded}
	switch {
	case joined == "launchctl print gui/501/com.yoyodyne.maintenance":
		if !m.loaded {
			return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 113}, nil
		}
		succeeded.Stdout = "gui/501/com.yoyodyne.maintenance = {\n\tpath = " + m.loadedFrom + "\n}\n"
		return succeeded, nil
	case joined == "launchctl bootout gui/501/com.yoyodyne.maintenance":
		m.loaded = false
		return succeeded, nil
	case command.Name == "make":
		m.builds = append(m.builds, command)
		if m.built != nil {
			m.built()
		}
		return succeeded, nil
	case strings.Contains(joined, "symbolic-ref"):
		succeeded.Stdout = "main\n"
		return succeeded, nil
	case strings.Contains(joined, "rev-parse"):
		succeeded.Stdout = "b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0\n"
		return succeeded, nil
	case strings.Contains(joined, " status "):
		return succeeded, nil
	}
	return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "not a command this machine answers"}, nil
}

// The supervisor installed over the operator's loaded maintenance job retires
// it — booted out of launchd, its property list removed, what it was recorded —
// and carries the one duty of it the product still needs: the target branch
// having landed, the supervisor rebuilds the product's binary in its checkout.
func TestTheSupervisorInstalledOverTheMaintenanceJobRetiresItAndCarriesTheRebuild(t *testing.T) {
	t.Parallel()

	// The checkout the product's binary is built from, with the job installed
	// under a home of its own.
	configPath := writeConfig(t, quietProductConfig)
	checkout := config.ProjectDirectory(configPath)
	for _, directory := range []string{filepath.Join(checkout, "cmd", "yoyo"), filepath.Join(checkout, "bin")} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(checkout, "Makefile"), []byte("build:\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	plist := filepath.Join(home, "Library", "LaunchAgents", maintenancejob.Label+".plist")
	script := filepath.Join(home, ".local", "yoyodyne", "yoyodyne-maintenance.sh")
	for path, content := range map[string]string{
		plist:  "<plist version=\"1.0\"><dict><key>Label</key><string>" + maintenancejob.Label + "</string><key>ProgramArguments</key><array><string>" + script + "</string></array></dict></plist>\n",
		script: "#!/bin/bash\nmake build\nnohup bin/yoyo work --watch &\nbin/yoyo slack ensure\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	resolved, err := config.LoadResolved(configPath)
	if err != nil {
		t.Fatal(err)
	}
	stateRoot := t.TempDir()
	store, err := runstate.NewSupervisionStore(stateRoot, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	machine := &machineRunner{loaded: true, loadedFrom: plist, built: cancel}
	p := &product{
		resolved:  resolved,
		stateRoot: stateRoot,
		store:     store,
		program:   filepath.Join(checkout, "bin", "yoyo"),
		environ:   []string{"HOME=" + home, slack.BotTokenVariable + "=xoxb-secret"},
		goos:      "darwin",
		now:       time.Now,
		machine:   maintenancejob.Machine{Home: home, UID: 501, GOOS: "darwin", Runner: machine},
		runner:    machine,
		children: func() ([]supervise.Child, []supervise.NotYet, []config.ServiceName, error) {
			return nil, nil, config.ServiceNames, nil
		},
	}

	t.Cleanup(func() {
		readers, err := runstate.NewConfigReaderStore(stateRoot, resolved.Config.Product.ID)
		if err != nil {
			t.Fatal(err)
		}
		live, err := readers.Running()
		if err != nil || len(live) != 1 || live[0].ConfigPath != resolved.Path {
			t.Errorf("supervisor did not record its actual configuration in its own store: %+v, %v", live, err)
		}
	})

	var stdout, stderr strings.Builder
	if code := p.supervise(ctx, &stdout, &stderr); code != 0 {
		t.Fatalf("supervise code = %d, stderr %q", code, stderr.String())
	}

	// The job is gone: unloaded, its property list removed, its script left.
	machine.mu.Lock()
	loaded, builds := machine.loaded, machine.builds
	machine.mu.Unlock()
	if loaded {
		t.Error("the maintenance job is still loaded after the supervisor was installed")
	}
	if _, err := os.Stat(plist); !os.IsNotExist(err) {
		t.Errorf("the job's property list is still installed: %v", err)
	}
	if _, err := os.Stat(script); err != nil {
		t.Errorf("the job's script, the operator's file, was not left: %v", err)
	}
	if !strings.Contains(stdout.String(), "retired the operator's maintenance job com.yoyodyne.maintenance") {
		t.Errorf("the supervisor said:\n%s\nwant the retirement said", stdout.String())
	}
	retired, err := store.RetiredJobs()
	if err != nil || len(retired) != 1 {
		t.Fatalf("RetiredJobs() = %+v, %v, want the one retirement recorded", retired, err)
	}
	record := retired[0]
	if !record.WasLoaded || !record.Unloaded || !record.Removed || record.By != "the supervisor" || !strings.Contains(record.PlistContent, script) {
		t.Errorf("recorded %+v, want the job unloaded and removed by the supervisor, with its property list kept", record)
	}
	if !slices.Equal(record.Duplicated, []string{"scheduler", "slack", "rebuild"}) {
		t.Errorf("recorded duplicates %v, want what its script ran", record.Duplicated)
	}

	// And the rebuild is the supervisor's: the branch has landed, and the
	// product's binary is built again in its checkout, without a Slack token.
	if len(builds) != 1 {
		t.Fatalf("built %d times, want the supervisor to rebuild the binary once", len(builds))
	}
	build := builds[0]
	if build.Dir != checkout || strings.Join(build.Args, " ") != "build BINARY="+filepath.Join(checkout, "bin", "yoyo") {
		t.Errorf("build = make %v in %s, want the product's binary built in its checkout", build.Args, build.Dir)
	}
	if slices.ContainsFunc(build.Env, func(entry string) bool { return strings.HasPrefix(entry, slack.BotTokenVariable) }) {
		t.Errorf("the build ran with a Slack token in its environment: %v", build.Env)
	}

	// Installing again finds nothing to retire.
	if said, problem := p.retireMaintenanceJob(context.Background(), "yoyo start"); said != "" || problem != "" {
		t.Errorf("a second retirement = %q, %q, want nothing to do", said, problem)
	}
}

// The real children say which build they run from their own records, and the
// sink says it is busy while it holds a conversation for a turn, which is what
// a restart into a deployed build waits out.
func TestTheRealChildrenSayWhichBuildTheyRunAndWhatTheyAreDoing(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store, err := slack.NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("slack.NewStore() error = %v", err)
	}
	conversations, err := runstate.NewConversationStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewConversationStore() error = %v", err)
	}
	if err := store.SavePresence(slack.Presence{PID: os.Getpid(), Build: "1111111111111111"}); err != nil {
		t.Fatalf("SavePresence() error = %v", err)
	}
	sink := slackChild{store: store, conversations: conversations}
	if build, err := sink.Build(context.Background()); err != nil || build != "1111111111111111" {
		t.Fatalf("sink Build() = %q, %v, want the build its presence records", build, err)
	}
	if busy, err := sink.Busy(context.Background()); err != nil || busy != "" {
		t.Fatalf("sink Busy() = %q, %v, want nothing while it holds no conversation", busy, err)
	}
	held, err := conversations.Hold(runstate.ConversationIdentity{Agent: "product-manager", Role: domain.RoleProductManager})
	if err != nil {
		t.Fatalf("Hold() error = %v", err)
	}
	defer held.Release()
	if busy, err := sink.Busy(context.Background()); err != nil || !strings.Contains(busy, "product-manager conversation") {
		t.Fatalf("sink Busy() = %q, %v, want the turn it is answering named", busy, err)
	}

	watch, err := runstate.NewWatchStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewWatchStore() error = %v", err)
	}
	lease, taken, err := watch.Lease("watch-0123456789abcdef0123456789abcdef")
	if err != nil || !taken {
		t.Fatalf("Lease() = %t, %v, want the watch taken", taken, err)
	}
	defer lease.Release()
	scheduler := schedulerChild{watch: watch}
	if build, err := scheduler.Build(context.Background()); err != nil || build != buildinfo.Commit() {
		t.Fatalf("scheduler Build() = %q, %v, want the build the holder stamped, %q", build, err, buildinfo.Commit())
	}
	var restartsItself supervise.Child = scheduler
	if _, ok := restartsItself.(supervise.RestartsItself); !ok {
		t.Fatal("the scheduler does not say it restarts itself, so the supervisor would stop it and cancel its runs")
	}
	if _, ok := restartsItself.(supervise.Deployable); !ok {
		t.Fatal("the scheduler is not a part whose build the supervisor reads")
	}
	// It says when it is overdue to restart itself, from its own watch log: a
	// wind-down whose limit passed five minutes ago with nothing since.
	if _, ok := restartsItself.(supervise.OverdueRestart); !ok {
		t.Fatal("the scheduler cannot say it is overdue to restart, so a stuck wind-down would hold it on the old build for ever")
	}
	began := time.Now().Add(-time.Hour).Truncate(time.Second)
	limit := began.Add(15 * time.Minute)
	if err := watch.Record(runstate.WatchTransition{SchemaVersion: runstate.WatchSchemaVersion, SessionID: "watch-0123456789abcdef0123456789abcdef", ProductID: "yoyodyne", State: runstate.WatchWatching, At: began.Add(time.Minute), Reason: "draining",
		Draining: &runstate.WatchDrain{Since: began, BoundSeconds: 900, Until: limit, Hosting: 1}}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	if overdue, err := scheduler.RestartOverdue(context.Background(), limit.Add(4*time.Minute)); err != nil || overdue != "" {
		t.Fatalf("RestartOverdue() = %q, %v, want nothing four minutes past the limit", overdue, err)
	}
	if overdue, err := scheduler.RestartOverdue(context.Background(), limit.Add(19*time.Minute)); err != nil || !strings.Contains(overdue, "past its limit for winding down to move onto a new build for 19m0s") {
		t.Fatalf("RestartOverdue() = %q, %v, want the session named as overdue nineteen minutes past its limit", overdue, err)
	}
	// A session still saying it waits out a promotion past its limit is given
	// longer, and is then restarted whatever it waits on, with that named.
	late := limit.Add(readmodel.UnstoppedRestartAfter)
	if err := watch.Record(runstate.WatchTransition{SchemaVersion: runstate.WatchSchemaVersion, SessionID: "watch-0123456789abcdef0123456789abcdef", ProductID: "yoyodyne", State: runstate.WatchWatching, At: late.Add(-time.Minute), Reason: "waiting out a promotion",
		Draining: &runstate.WatchDrain{Since: began, BoundSeconds: 900, Until: limit, Hosting: 1, BoundReached: true, Promoting: 1, PromotingSince: limit}}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	if overdue, err := scheduler.RestartOverdue(context.Background(), limit.Add(19*time.Minute)); err != nil || overdue != "" {
		t.Fatalf("RestartOverdue() = %q, %v, want a session waiting out a promotion left nineteen minutes past its limit", overdue, err)
	}
	if overdue, err := scheduler.RestartOverdue(context.Background(), late); err != nil || !strings.Contains(overdue, "still waiting out a promotion") {
		t.Fatalf("RestartOverdue() = %q, %v, want the session named as overdue whatever it waits on once its longer allowance has passed", overdue, err)
	}
	var sinkChild supervise.Child = sink
	if _, ok := sinkChild.(supervise.RestartsItself); ok {
		t.Fatal("the sink says it restarts itself, so nothing would move it onto a deployed build")
	}
}

// Every part the supervisor starts has to say which build it runs, or a deploy
// never reaches it — which is how the dashboard served a day and a half from a
// stale build. So a part adopted as a child cannot land without it: this fails
// for any child that does not. The dashboard is moved by replacement, ready
// before the old one stops, and says where it serves and how its health stands.
func TestEveryPartTheSupervisorStartsIsMovedOntoADeployedBuild(t *testing.T) {
	t.Parallel()

	resolved, err := config.LoadResolved(writeConfig(t, validConfig+`slack:
  enabled: true
  channel: C0123456789
services:
  slack:
    enabled: true
  dashboard:
    enabled: true
  scheduler:
    enabled: true
  maintenance:
    enabled: true
`))
	if err != nil {
		t.Fatal(err)
	}
	p := &product{resolved: resolved, stateRoot: t.TempDir(), program: "/opt/yoyo/bin/yoyo", launcher: slack.DetachedLauncher{}, goos: "darwin"}
	children, _, _, err := p.realChildren()
	if err != nil {
		t.Fatalf("realChildren() error = %v", err)
	}
	if len(children) == 0 {
		t.Fatal("realChildren() started nothing with every part enabled")
	}
	for _, child := range children {
		if _, ok := child.(supervise.Deployable); !ok {
			t.Errorf("the %s service is not a supervise.Deployable: it does not say which build it runs or what it is in the middle of, so no deploy would ever move it", child.Name())
		}
		if _, ok := child.(supervise.Identified); !ok {
			t.Errorf("the %s service is not a supervise.Identified: taken back running, it cannot say which process it is, so the supervisor cannot tell its own copy from one it did not start", child.Name())
		}
		_, self := child.(supervise.RestartsItself)
		_, passes := child.(supervise.Passes)
		if child.Name() == config.ServiceSlack && !passes {
			t.Error("the slack service cannot be held between passes, so a restart into a deployed build could land in the middle of one")
		}
		if child.Name() == config.ServiceScheduler && !self {
			t.Error("the scheduler does not say it restarts itself, so the supervisor would stop it and cancel its runs")
		}
		if child.Name() == config.ServiceDashboard {
			if _, replaces := child.(supervise.Replaces); !replaces {
				t.Error("the dashboard is not a supervise.Replaces, so a deploy would stop it before its replacement was ready")
			}
			if _, serves := child.(supervise.Serves); !serves {
				t.Error("the dashboard is not a supervise.Serves, so `yoyo status` could not say its port and health")
			}
		}
	}
}

// A foreground supervisor refused because another holds the product's lease
// exits cleanly: the launch agent restarts the supervisor only on an
// unsuccessful exit, and a refusal read as one would start another every few
// seconds for as long as the first one ran.
func TestAForegroundSupervisorRefusedByAnotherExitsCleanly(t *testing.T) {
	t.Parallel()

	resolved, err := config.LoadResolved(writeConfig(t, validConfig))
	if err != nil {
		t.Fatal(err)
	}
	stateRoot := t.TempDir()
	store, err := runstate.NewSupervisionStore(stateRoot, resolved.Config.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	lease, held, err := store.Lease()
	if err != nil || !held {
		t.Fatalf("Lease() = %t, %v, want the lease for the first supervisor", held, err)
	}
	defer lease.Release()
	p := &product{
		resolved:  resolved,
		stateRoot: stateRoot,
		store:     store,
		program:   "/opt/yoyo/bin/yoyo",
		goos:      "darwin",
		now:       time.Now,
		children: func() ([]supervise.Child, []supervise.NotYet, []config.ServiceName, error) {
			return nil, nil, config.ServiceNames, nil
		},
	}
	t.Cleanup(func() {
		readers, err := runstate.NewConfigReaderStore(stateRoot, resolved.Config.Product.ID)
		if err != nil {
			t.Fatal(err)
		}
		live, err := readers.Running()
		if err != nil || len(live) != 1 || live[0].ConfigPath != resolved.Path {
			t.Errorf("supervisor did not record its actual configuration in its own store: %+v, %v", live, err)
		}
	})

	var stdout, stderr strings.Builder
	if code := p.supervise(context.Background(), &stdout, &stderr); code != 0 {
		t.Errorf("supervise code = %d, want 0 for a refusal", code)
	}
	if !strings.Contains(stderr.String(), "start refused") {
		t.Errorf("stderr = %q, want the refusal said", stderr.String())
	}
}

// The probe error a shell inside an AI session's sandbox gets from GitHub.
var sandboxCertificateError = errors.New(`Head "https://api.github.com": tls: failed to verify certificate: x509: OSStatus -26276`)

// agentMachine is a machine whose launch agent is installed and not loaded: a
// bootstrap loads it, which starts a supervisor in this process against the
// product's store, as launchd would start one outside the calling shell.
type agentMachine struct {
	mu        sync.Mutex
	asked     []string
	launcher  *recordingLauncher
	bootstrap error
}

func (m *agentMachine) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	joined := strings.Join(append([]string{command.Name}, command.Args...), " ")
	m.asked = append(m.asked, joined)
	switch {
	case strings.HasPrefix(joined, "launchctl print "):
		return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 113}, nil
	case strings.HasPrefix(joined, "launchctl bootstrap "):
		if m.bootstrap != nil {
			return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 5, Stderr: m.bootstrap.Error()}, nil
		}
		// The launcher records the launch for its own use; the test reads
		// whether anything was launched detached from the product's launcher.
		m.launcher.Launch(slack.Launch{})
		return execution.ProcessResult{Status: execution.ProcessSucceeded}, nil
	}
	return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "not a command this machine answers"}, nil
}

// forgeProduct is a product by hand whose supervisor checks the forge and whose
// GitHub probe fails with the given error.
func forgeProduct(t *testing.T, probe error, automatic bool) (*product, *recordingLauncher, *int) {
	t.Helper()
	stateRoot := t.TempDir()
	store, err := runstate.NewSupervisionStore(stateRoot, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := config.LoadResolved(writeConfig(t, validConfig))
	if err != nil {
		t.Fatal(err)
	}
	if automatic {
		resolved.Config.Approvals.Publishing = domain.ApprovalAutomatic
	}
	launcher := &recordingLauncher{store: store}
	probed := 0
	p := &product{
		resolved:  resolved,
		stateRoot: stateRoot,
		store:     store,
		program:   "/opt/yoyo/bin/yoyo",
		launcher:  launcher,
		now:       time.Now,
		reachForge: func(context.Context) error {
			probed++
			return probe
		},
	}
	return p, launcher, &probed
}

func stopRecordingLauncher(launcher *recordingLauncher) {
	if launcher.cancel != nil {
		launcher.cancel()
		<-launcher.done
	}
}

func TestStartRefusesWithoutALaunchAgentWhereTheCertificateStoreFails(t *testing.T) {
	t.Parallel()

	p, launcher, _ := forgeProduct(t, sandboxCertificateError, true)
	defer stopRecordingLauncher(launcher)
	var stdout, stderr strings.Builder
	if code := p.start(context.Background(), &stdout, &stderr, false); code != 1 {
		t.Fatalf("start code = %d, want 1; stdout %q stderr %q", code, stdout.String(), stderr.String())
	}
	if len(launcher.launched) != 0 {
		t.Fatalf("launched %d processes, want none", len(launcher.launched))
	}
	for _, want := range []string{"system certificate store", "x509: OSStatus -26276", "yoyo setup --launch-agent --directory ", "start refused"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("start said %q, want %q in it", stderr.String(), want)
		}
	}
	if want := startRefusal(p.resolved.Path, "x", "", ""); !strings.Contains(want, setupLaunchAgentCommand(p.resolved.Path)) {
		t.Errorf("the refusal %q does not carry the command", want)
	}

	stdout.Reset()
	stderr.Reset()
	if code := p.start(context.Background(), &stdout, &stderr, true); code != 1 {
		t.Fatalf("json start code = %d, want 1", code)
	}
	var report startReport
	if err := json.Unmarshal([]byte(stdout.String()), &report); err != nil {
		t.Fatalf("start wrote %q, want JSON: %v", stdout.String(), err)
	}
	if report.Started || !strings.Contains(report.Refused, "system certificate store") || !strings.Contains(report.Refused, "yoyo setup --launch-agent") {
		t.Errorf("report = %+v, want a refusal naming the store and the command", report)
	}
	if len(launcher.launched) != 0 {
		t.Fatalf("launched %d processes after the json start, want none", len(launcher.launched))
	}
}

func TestStartThroughTheInstalledAgentWhereTheCertificateStoreFails(t *testing.T) {
	t.Parallel()

	p, launcher, _ := forgeProduct(t, sandboxCertificateError, false)
	p.resolved.Config.Execution.UpstreamBranch = "main"
	defer stopRecordingLauncher(launcher)
	// The agent is installed for this configuration and not loaded.
	home := t.TempDir()
	machine := &agentMachine{launcher: &recordingLauncher{store: p.store}}
	defer stopRecordingLauncher(machine.launcher)
	p.agent = launchd.AgentFor("yoyodyne", launchd.Controller{Runner: machine, UserHomeDir: func() (string, error) { return home, nil }, Getuid: func() int { return 501 }})
	plist := launchd.Render(launchd.Spec{Label: p.agent.Label, Program: "/opt/yoyo/bin/yoyo", Args: []string{"start", "--foreground", "--config", p.resolved.Path}})
	if err := p.agent.Install(plist); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	if code := p.start(context.Background(), &stdout, &stderr, false); code != 0 {
		t.Fatalf("start code = %d, stdout %q stderr %q", code, stdout.String(), stderr.String())
	}
	if len(launcher.launched) != 0 {
		t.Fatalf("launched %d processes detached, want none", len(launcher.launched))
	}
	machine.mu.Lock()
	asked := strings.Join(machine.asked, "\n")
	machine.mu.Unlock()
	if !strings.Contains(asked, "launchctl bootstrap gui/501 ") {
		t.Errorf("launchctl was asked %q, want a bootstrap", asked)
	}
	for _, want := range []string{p.agent.Label, "system certificate store"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("start said %q, want %q in it", stdout.String(), want)
		}
	}
}

func TestStartRefusesWhenTheInstalledAgentCannotBeLoadedFromHere(t *testing.T) {
	t.Parallel()

	p, launcher, _ := forgeProduct(t, sandboxCertificateError, true)
	home := t.TempDir()
	machine := &agentMachine{launcher: launcher, bootstrap: errors.New("Operation not permitted")}
	p.agent = launchd.AgentFor("yoyodyne", launchd.Controller{Runner: machine, UserHomeDir: func() (string, error) { return home, nil }, Getuid: func() int { return 501 }})
	if err := p.agent.Install(launchd.Render(launchd.Spec{Label: p.agent.Label, Program: "/opt/yoyo/bin/yoyo", Args: []string{"start", "--foreground", "--config", p.resolved.Path}})); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	if code := p.start(context.Background(), &stdout, &stderr, false); code != 1 {
		t.Fatalf("start code = %d, want 1", code)
	}
	if len(launcher.launched) != 0 {
		t.Fatalf("launched %d processes, want none", len(launcher.launched))
	}
	for _, want := range []string{"Operation not permitted", p.agent.BootstrapCommand()} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("start said %q, want %q in it", stderr.String(), want)
		}
	}
}

func TestStartProceedsWhereTheProbeFailsForAnotherReason(t *testing.T) {
	t.Parallel()

	p, launcher, probed := forgeProduct(t, errors.New(`Head "https://api.github.com": dial tcp: lookup api.github.com: no such host`), true)
	defer stopRecordingLauncher(launcher)
	var stdout, stderr strings.Builder
	if code := p.start(context.Background(), &stdout, &stderr, false); code != 0 {
		t.Fatalf("start code = %d, stderr %q", code, stderr.String())
	}
	if *probed != 1 || len(launcher.launched) != 1 {
		t.Fatalf("probed %d times and launched %d, want one of each", *probed, len(launcher.launched))
	}
}

func TestStartProbesNothingWhereTheSupervisorChecksNoForge(t *testing.T) {
	t.Parallel()

	p, launcher, probed := forgeProduct(t, sandboxCertificateError, false)
	defer stopRecordingLauncher(launcher)
	var stdout, stderr strings.Builder
	if code := p.start(context.Background(), &stdout, &stderr, false); code != 0 {
		t.Fatalf("start code = %d, stderr %q", code, stderr.String())
	}
	if *probed != 0 || len(launcher.launched) != 1 {
		t.Fatalf("probed %d times and launched %d, want no probe and one launch", *probed, len(launcher.launched))
	}
}

// The local check needs no forge settings: a shell that cannot verify any
// certificate hands the start to the installed launch agent as well.
func TestStartThroughTheInstalledAgentWhereThisShellCannotVerify(t *testing.T) {
	t.Parallel()

	p, launcher, probed := forgeProduct(t, nil, false)
	p.verifies = func() error { return cannotVerify }
	defer stopRecordingLauncher(launcher)
	home := t.TempDir()
	machine := &agentMachine{launcher: &recordingLauncher{store: p.store}}
	defer stopRecordingLauncher(machine.launcher)
	p.agent = launchd.AgentFor("yoyodyne", launchd.Controller{Runner: machine, UserHomeDir: func() (string, error) { return home, nil }, Getuid: func() int { return 501 }})
	if err := p.agent.Install(launchd.Render(launchd.Spec{Label: p.agent.Label, Program: "/opt/yoyo/bin/yoyo", Args: []string{"start", "--foreground", "--config", p.resolved.Path}})); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	if code := p.start(context.Background(), &stdout, &stderr, false); code != 0 {
		t.Fatalf("start code = %d, stdout %q stderr %q", code, stdout.String(), stderr.String())
	}
	if *probed != 0 || len(launcher.launched) != 0 {
		t.Fatalf("probed %d times and launched %d detached, want neither", *probed, len(launcher.launched))
	}
	for _, want := range []string{p.agent.Label, "cannot verify GitHub's certificate"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("start said %q, want %q in it", stdout.String(), want)
		}
	}
}

// The scheduler says where its move onto a new build stands, from the watch
// log by the supervisor's own reading of it, so a scheduler on a build from
// before a fix to when it moves is still timed: not winding down, then winding
// down with the latest merge queue check it waits out and, by run and item,
// what else holds it.
func TestTheSchedulerSaysWhereItsMoveStands(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	watch, err := runstate.NewWatchStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewWatchStore() error = %v", err)
	}
	const session = "watch-0123456789abcdef0123456789abcdef"
	lease, taken, err := watch.Lease(session)
	if err != nil || !taken {
		t.Fatalf("Lease() = %t, %v, want the watch taken", taken, err)
	}
	defer lease.Release()
	scheduler := schedulerChild{watch: watch, drainLimit: 15 * time.Minute}
	var child supervise.Child = scheduler
	if _, ok := child.(supervise.ScheduledMove); !ok {
		t.Fatal("the scheduler cannot say where its move stands, so a scheduler that never begins one would hold the product on its build")
	}

	at := time.Now().Add(-time.Hour).Truncate(time.Second)
	record := func(transition runstate.WatchTransition) {
		t.Helper()
		transition.SchemaVersion, transition.ProductID = runstate.WatchSchemaVersion, "yoyodyne"
		if err := watch.Record(transition); err != nil {
			t.Fatalf("Record() error = %v", err)
		}
	}
	const build = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	record(runstate.WatchTransition{SessionID: session, State: runstate.WatchWatching, At: at, Build: build, Reason: "watching the backlog until stopped"})
	if standing, err := scheduler.MoveStanding(context.Background()); err != nil || standing.WindingDown {
		t.Fatalf("MoveStanding() = %+v, %v; want no wind-down", standing, err)
	}

	queueUntil := at.Add(40 * time.Minute)
	record(runstate.WatchTransition{SessionID: session, State: runstate.WatchWatching, At: at.Add(17 * time.Minute), Build: build, Reason: "draining",
		Draining: &runstate.WatchDrain{Since: at.Add(2 * time.Minute), BoundSeconds: 900, Until: at.Add(17 * time.Minute), Hosting: 2, BoundReached: true, Checking: 2,
			ChecksUntil: queueUntil, QueueChecksUntil: queueUntil,
			CheckWaits: []runstate.WatchCheckWait{
				{Queue: "main", Generation: 4, Check: "make test", Until: queueUntil},
				{RunID: "run-7", WorkItemID: "yoyodyne-ifd.9", Check: "make race", Until: at.Add(30 * time.Minute)},
			}}})
	standing, err := scheduler.MoveStanding(context.Background())
	if err != nil || !standing.WindingDown {
		t.Fatalf("MoveStanding() = %+v, %v; want the session's wind-down read", standing, err)
	}
	if !standing.QueueCheckUntil.Equal(queueUntil) || !strings.Contains(standing.QueueCheck, "the merge queue for main") || !strings.Contains(standing.QueueCheck, "make test") {
		t.Fatalf("MoveStanding() = %+v, want the queue check named with its own limit %s", standing, queueUntil)
	}
	if !strings.Contains(standing.Waiting, "run run-7 (yoyodyne-ifd.9) to finish make race") || strings.Contains(standing.Waiting, "merge queue") {
		t.Fatalf("waiting = %q, want the run named by run and item and the queue check said once, as the queue check", standing.Waiting)
	}
}

// The supervisor `yoyo start` detaches records `yoyo start` as why it started,
// and takes that word out of the environment its parts are started with.
func TestTheSupervisorRecordsYoyoStartAsWhyItStartedAndPassesItOnToNoPart(t *testing.T) {
	t.Parallel()
	store, err := runstate.NewSupervisionStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	p := &product{
		store:   store,
		environ: []string{"HOME=/Users/mason", supervise.StartVariable + "=" + supervise.StartedByYoyoStart, "PATH=/usr/bin"},
	}
	if got := p.startReason(context.Background()); got != supervise.StartedByYoyoStart {
		t.Errorf("startReason() = %q, want %q", got, supervise.StartedByYoyoStart)
	}
	if strings.Join(p.environ, " ") != "HOME=/Users/mason PATH=/usr/bin" {
		t.Errorf("the parts' environment = %v, want `yoyo start`'s word taken out and nothing else changed", p.environ)
	}
}

// loginKeychain stands in for the login keychain the supervisor moves secrets
// out of, which a test must not touch.
type loginKeychain struct{ entries map[string]string }

func (k *loginKeychain) Secret(_ context.Context, name string) (string, error) {
	value, ok := k.entries[name]
	if !ok {
		return "", errors.New("The specified item could not be found in the keychain.")
	}
	return value, nil
}

func (k *loginKeychain) Delete(_ context.Context, name string) error {
	delete(k.entries, name)
	return nil
}

// The supervisor's start moves each of this product's secrets an earlier build
// left in the login keychain into its file in the services folder, deletes the
// entry, and says in its log what it moved, naming no value.
func TestTheSupervisorsStartMovesTheProductsSecretsOutOfTheKeychain(t *testing.T) {
	t.Parallel()

	resolved, err := config.LoadResolved(writeConfig(t, validConfig))
	if err != nil {
		t.Fatal(err)
	}
	productID := resolved.Config.Product.ID
	keychain := &loginKeychain{entries: map[string]string{
		slack.BotSecret(productID): "xoxb-not-a-real-token",
		"yoyo-slack-bot.sibling":   "a sibling's, which this product does not name",
	}}
	stateRoot := t.TempDir()
	p := &product{resolved: resolved, stateRoot: stateRoot, keychain: keychain}
	var logged []string
	p.moveKeychainSecrets(context.Background(), func(format string, args ...any) {
		logged = append(logged, fmt.Sprintf(format, args...))
	})

	value, err := runstate.SecretFiles{Root: stateRoot}.Secret(context.Background(), slack.BotSecret(productID))
	if err != nil || value != "xoxb-not-a-real-token" {
		t.Fatalf("the moved secret reads %q, %v", value, err)
	}
	if _, left := keychain.entries[slack.BotSecret(productID)]; left {
		t.Fatal("the moved entry was left in the keychain")
	}
	if _, left := keychain.entries["yoyo-slack-bot.sibling"]; !left {
		t.Fatal("a sibling product's entry was moved")
	}
	if len(logged) != 1 || !strings.Contains(logged[0], "moved the secret "+slack.BotSecret(productID)) || strings.Contains(logged[0], "xoxb-not-a-real-token") {
		t.Fatalf("the supervisor said %q", logged)
	}
}

// The supervisor's start moves the Slack tokens out of slack.env under the home
// and says so in its log, on a machine with no keychain too.
func TestTheSupervisorsStartMovesTheSlackTokensOutOfTheEnvironmentFile(t *testing.T) {
	t.Parallel()

	resolved, err := config.LoadResolved(writeConfig(t, validConfig))
	if err != nil {
		t.Fatal(err)
	}
	productID := resolved.Config.Product.ID
	stateRoot, userHome := t.TempDir(), t.TempDir()
	file := harnesssecrets.SlackEnvFile(userHome, productID)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("SLACK_BOT_TOKEN=xoxb-not-a-real-token\nSLACK_APP_TOKEN=xapp-not-a-real-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := &product{resolved: resolved, stateRoot: stateRoot, machine: maintenancejob.Machine{Home: userHome}}
	var logged []string
	p.moveSlackEnv(context.Background(), func(format string, args ...any) {
		logged = append(logged, fmt.Sprintf(format, args...))
	})
	value, err := runstate.SecretFiles{Root: stateRoot}.Secret(context.Background(), slack.AppSecret(productID))
	if err != nil || value != "xapp-not-a-real-token" {
		t.Fatalf("the moved token reads %q, %v", value, err)
	}
	if len(logged) != 1 || !strings.Contains(logged[0], file) || strings.Contains(logged[0], "not-a-real-token") {
		t.Fatalf("the supervisor said %q", logged)
	}
}
