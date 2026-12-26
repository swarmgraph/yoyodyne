package health

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

var observedAt = time.Date(2026, 10, 16, 15, 0, 0, 0, time.UTC)

const product = domain.ProductID("yoyodyne")

// fakeRuns is a run store whose runs and presence a test sets: a run named in
// absent has no process behind it, and one named in unreadable cannot be asked.
type fakeRuns struct {
	states     []runstate.State
	err        error
	absent     map[string]bool
	unreadable map[string]bool
}

func (f fakeRuns) Incomplete() ([]runstate.State, error)  { return f.states, f.err }
func (f fakeRuns) Outstanding() ([]runstate.State, error) { return f.states, f.err }
func (f fakeRuns) Recorded() ([]runstate.State, error)    { return f.states, f.err }
func (f fakeRuns) Price(string) (runstate.ItemPrice, error) {
	return runstate.ItemPrice{}, nil
}
func (f fakeRuns) Presence(state runstate.State, _ time.Duration, _ time.Time) (runstate.RunPresence, error) {
	if f.unreadable[state.RunID] {
		return runstate.RunPresence{Found: true}, errors.New("the holder stamp could not be read")
	}
	if f.absent[state.RunID] {
		return runstate.RunPresence{Says: "the process that held it, pid 4242, has exited without recording an ending"}, nil
	}
	return runstate.RunPresence{Found: true}, nil
}

type fakeReaders struct {
	running []runstate.ConfigReader
}

func (f fakeReaders) Mismatches() ([]runstate.ConfigMismatch, error) { return nil, nil }
func (f fakeReaders) Running() ([]runstate.ConfigReader, error)      { return f.running, nil }

// fakeBuildOrder answers how far a copy's build is from the build on disk, as
// changes it holds that the build on disk does not and the other way round; a
// build it does not hold is a repository that could not answer.
type fakeBuildOrder map[string][2]int

func (f fakeBuildOrder) Apart(_ context.Context, build, _ string) (int, int, error) {
	apart, held := f[build]
	if !held {
		return 0, 0, errors.New("git rev-list failed")
	}
	return apart[0], apart[1], nil
}

type fakePasses struct{ passes []runstate.Sweep }

func (f fakePasses) List() ([]runstate.Sweep, []runstate.UnreadableSweep, error) {
	return f.passes, nil, nil
}

// fakeFiles is the file system as a test arranges it: every path named is a
// file anybody may execute, and every other path is missing.
type fakeFiles map[string]bool

type fileInfo struct{ fs.FileInfo }

func (fileInfo) Mode() fs.FileMode { return 0o755 }

func (f fakeFiles) stat(path string) (fs.FileInfo, error) {
	if f[path] {
		return fileInfo{}, nil
	}
	return nil, fs.ErrNotExist
}

func run(id, item string) runstate.State {
	started := observedAt.Add(-2 * time.Hour)
	return runstate.State{SchemaVersion: runstate.StateSchemaVersion, RunID: id, ProductID: product, RepositoryID: "yoyodyne",
		Backend: domain.BackendClaudeCode, WorkItemID: item, Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping, StartedAt: started, UpdatedAt: started}
}

// whole is a factory every source of which reads whole: one supervisor and a
// scheduler on the current build, on a search path that finds the provider's
// command, naming a configuration file that exists.
func whole(t *testing.T) (Observer, fakeFiles) {
	t.Helper()
	keeper, err := runstate.NewHealthObservationStore(t.TempDir(), product)
	if err != nil {
		t.Fatal(err)
	}
	files := fakeFiles{"/bin/claude": true, "/repo/.yoyodyne/config.yaml": true}
	started := observedAt.Add(-time.Hour)
	readers := fakeReaders{running: []runstate.ConfigReader{
		{Service: runstate.ConfigReaderSupervisor, PID: 100, Build: "build-current", StartedAt: started, ConfigPath: "/repo/.yoyodyne/config.yaml", SearchPath: "/bin"},
		{Service: "scheduler", PID: 200, Build: "build-current", StartedAt: started, ConfigPath: "/repo/.yoyodyne/config.yaml", SearchPath: "/bin"},
	}}
	standing := readmodel.Standing{Services: &readmodel.Services{SupervisorRunning: true, Recorded: true, Record: runstate.Supervision{
		PID: 100, Deployed: "build-current", Children: []runstate.SupervisedChild{{Service: config.ServiceScheduler, State: runstate.ChildRunning, PID: 200}},
	}}}
	observer := Observer{
		Product:          product,
		Sources:          readmodel.Sources{Runs: fakeRuns{}, ConfigReaders: readers, Passes: fakePasses{}},
		Standing:         func(context.Context) readmodel.Standing { return standing },
		ProviderCommands: []string{"claude"},
		Keeper:           keeper,
		Now:              func() time.Time { return observedAt },
		Stat:             files.stat,
	}
	return observer, files
}

func withStanding(o Observer, standing readmodel.Standing) Observer {
	services := o.standing(context.Background()).Services
	if standing.Services == nil {
		standing.Services = services
	}
	o.Standing = func(context.Context) readmodel.Standing { return standing }
	return o
}

func find(t *testing.T, observation Observation, key string) Anomaly {
	t.Helper()
	for _, anomaly := range observation.Anomalies {
		if anomaly.Key == key {
			return anomaly
		}
	}
	t.Fatalf("no condition %s in %+v", key, observation.Anomalies)
	return Anomaly{}
}

// A factory read whole with nothing wrong is said to be so, and only then.
func TestAWholeReadingWithNothingFoundSaysSo(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	if !observation.Complete || len(observation.Failures) != 0 || observation.Totals.Conditions != 0 {
		t.Fatalf("observation = %+v, want a whole reading with nothing found", observation)
	}
	if observation.Says != "Every source was read whole, and no condition was found." {
		t.Fatalf("says %q", observation.Says)
	}
	if !strings.HasPrefix(observation.ID, "health-20261016T150000Z-") || !observation.ObservedAt.Equal(observedAt) {
		t.Fatalf("observation is %s at %s", observation.ID, observation.ObservedAt)
	}
	names := map[string]bool{}
	for _, source := range observation.Sources {
		names[source.Name] = source.Complete
	}
	for _, name := range []string{SourceRuns, SourceHeld, SourceFactory, SourceServices, SourceEnvironment, SourcePasses} {
		if complete, read := names[name]; !read || !complete {
			t.Fatalf("source %q was not reported read whole: %+v", name, observation.Sources)
		}
	}
}

// A run in flight with no process behind it is an actionable condition the
// development manager owns; a run paused on work its item waits on, and one
// waiting out a usage limit, are legitimate waits naming what releases them;
// a run whose worker is live is no condition at all.
func TestARunWithNoWorkerIsActionableAndAWaitIsNot(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	workerless, paused, limited, live := run("run-dead", "yoyodyne-a"), run("run-paused", "yoyodyne-b"), run("run-limited", "yoyodyne-c"), run("run-live", "yoyodyne-d")
	paused.DependencyPause = &runstate.DependencyPause{Blockers: []string{"yoyodyne-z"}}
	resets := observedAt.Add(time.Hour)
	limited.UsageLimitResetsAt, limited.PauseCause = &resets, runstate.PauseUsageLimit
	observer.Sources.Runs = fakeRuns{states: []runstate.State{workerless, paused, limited, live}, absent: map[string]bool{"run-dead": true, "run-paused": true, "run-limited": true}}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)

	dead := find(t, observation, "yoyodyne/run-dead/no-process")
	if dead.Classification != ClassWorkerless || !dead.Actionable || dead.Owner != readmodel.MoverDevelopmentManager || !strings.Contains(dead.Says, "pid 4242") || dead.Needs == "" {
		t.Fatalf("workerless run = %+v", dead)
	}
	wait := find(t, observation, "yoyodyne/run-paused/dependency-wait")
	if wait.Classification != ClassDependencyWait || wait.Actionable || !strings.Contains(wait.Needs, "yoyodyne-z") {
		t.Fatalf("dependency wait = %+v", wait)
	}
	usage := find(t, observation, "yoyodyne/run-limited/wait")
	if usage.Classification != ClassWait || usage.Actionable {
		t.Fatalf("usage-limit wait = %+v", usage)
	}
	if observation.Totals != (Totals{Conditions: 3, Actionable: 1, Waits: 2, Services: 2}) {
		t.Fatalf("totals = %+v", observation.Totals)
	}
	if observation.Anomalies[0].Key != dead.Key {
		t.Fatalf("the actionable condition is not listed first: %+v", observation.Anomalies)
	}
	for _, anomaly := range observation.Anomalies {
		if anomaly.Identity.Run == "run-live" {
			t.Fatalf("a run with a live worker was listed: %+v", anomaly)
		}
	}
}

// A newer run of an item with an older stoppage is a condition of its own: its
// identity names its own run, so it is first seen now and has recurred once,
// while the older stoppage keeps the history the pass records give it.
func TestANewerRunOfAnItemWithAnOlderStoppageHasADistinctIdentity(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	observer.Sources.Runs = fakeRuns{states: []runstate.State{run("run-new", "yoyodyne-x")}, absent: map[string]bool{"run-new": true}}
	observer = withStanding(observer, readmodel.Standing{NotStartable: []readmodel.Refused{
		{WorkItemID: "yoyodyne-x", Title: "the item", Kind: backlog.HeldForAPerson, RunID: "run-old", Reason: "run run-old stopped; the development manager has not decided"},
	}})
	earlier := observedAt.Add(-3 * time.Hour)
	observer.Sources.Passes = fakePasses{passes: []runstate.Sweep{
		{Task: "triage", Role: domain.RoleDevelopmentManager, StartedAt: earlier, EndedAt: earlier,
			Health: &runstate.SweepHealth{Observation: "health-20261016T120000Z-00000000", ObservedAt: earlier, Delivered: []string{"yoyodyne/run-old/held-after-stoppage"}}},
	}}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)

	old := find(t, observation, "yoyodyne/run-old/held-after-stoppage")
	newer := find(t, observation, "yoyodyne/run-new/no-process")
	if old.Key == newer.Key || old.Identity.Run == newer.Identity.Run {
		t.Fatalf("the two runs of one item share an identity: %+v and %+v", old, newer)
	}
	if !old.FirstSeen.Equal(earlier) || old.Recurrence != 2 || !old.LastSeen.Equal(observedAt) {
		t.Fatalf("the older stoppage's history = first %s, recurrence %d, last %s", old.FirstSeen, old.Recurrence, old.LastSeen)
	}
	if !newer.FirstSeen.Equal(observedAt) || newer.Recurrence != 1 {
		t.Fatalf("the newer run inherited the stoppage's history: first %s, recurrence %d", newer.FirstSeen, newer.Recurrence)
	}
	if newer.WorkItem != old.WorkItem {
		t.Fatalf("both conditions are about yoyodyne-x: %q and %q", newer.WorkItem, old.WorkItem)
	}
}

// A source that could not be read is named, and its failure said, and the
// observation is partial rather than empty or healthy, though it found nothing
// in what it could read.
func TestAFailedSourceIsShownAndNeverReadAsHealthy(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	observer.Sources.Runs = fakeRuns{err: errors.New("runs directory unreadable")}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	if observation.Complete || len(observation.Failures) != 1 || !strings.Contains(observation.Failures[0], "runs directory unreadable") {
		t.Fatalf("observation = %+v, want the runs' failure said", observation)
	}
	if !strings.HasPrefix(observation.Says, "Partial: runs in flight could not be read whole") || strings.Contains(observation.Says, "no condition was found") {
		t.Fatalf("a partial observation says %q", observation.Says)
	}
	for _, source := range observation.Sources {
		if source.Name == SourceRuns && (source.Complete || source.Problem == "") {
			t.Fatalf("the runs source = %+v", source)
		}
	}
	section := Section(observation)
	if !strings.Contains(section, "What could not be read:") || !strings.Contains(section, "runs directory unreadable") {
		t.Fatalf("the pass's section hides the failure:\n%s", section)
	}

	// A run whose worker could not be asked is uncertain, and the run source is
	// partial with it.
	observer.Sources.Runs = fakeRuns{states: []runstate.State{run("run-q", "yoyodyne-q")}, unreadable: map[string]bool{"run-q": true}}
	observation = observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	if uncertain := find(t, observation, "yoyodyne/run-q/process-unknown"); uncertain.Classification != ClassWorkerUncertain || observation.Complete {
		t.Fatalf("an unreadable worker = %+v, complete %t", uncertain, observation.Complete)
	}

	// Nothing wired is a source not read, never an empty one.
	observer.Sources = readmodel.Sources{}
	observation = observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	if observation.Complete || len(observation.Failures) < 3 {
		t.Fatalf("an observation over nothing = %+v", observation)
	}
}

// Each supervised service is reported with every running copy's build and
// start time and whether that build is current; an older copy left running
// beside the supervisor's is a condition, and so is each copy's build.
func TestAnOlderCopyLeftRunningIsReported(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	readers := observer.Sources.ConfigReaders.(fakeReaders)
	readers.running = append(readers.running, runstate.ConfigReader{Service: "scheduler", PID: 150, Build: "build-old", StartedAt: observedAt.Add(-48 * time.Hour), ConfigPath: "/repo/.yoyodyne/config.yaml", SearchPath: "/bin"})
	observer.Sources.ConfigReaders = readers
	observer.Sources.Builds = fakeBuildOrder{"build-old": {0, 4}}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)

	var scheduler Service
	for _, service := range observation.Services {
		if service.Name == "scheduler" {
			scheduler = service
		}
	}
	if len(scheduler.Copies) != 2 || scheduler.Copies[0].PID != 150 || scheduler.Copies[0].BuildIs != "older" || scheduler.Copies[0].Supervised ||
		scheduler.Copies[1].PID != 200 || scheduler.Copies[1].BuildIs != "current" || !scheduler.Copies[1].Supervised || scheduler.State != string(runstate.ChildRunning) {
		t.Fatalf("scheduler = %+v", scheduler)
	}
	old := find(t, observation, fmt.Sprintf("yoyodyne/-/old-build:scheduler:pid-150-%d", observedAt.Add(-48*time.Hour).Unix()))
	if old.Classification != ClassOldBuild || !old.Actionable || !strings.Contains(old.Says, "build-old") || !strings.Contains(old.Says, "older than the build on disk build-curren") ||
		!strings.Contains(old.Says, "outside the supervisor") || !strings.Contains(old.Needs, "did not start") {
		t.Fatalf("old copy = %+v", old)
	}
	if observation.Totals.Actionable != 1 || !observation.Complete {
		t.Fatalf("observation = %+v", observation)
	}
}

// A part that launches roles is checked for every provider command on the
// search path it runs with, not on anybody's shell; a part that recorded no
// search path makes the reading partial rather than passing it.
func TestAProviderCommandMissingFromAServicesSearchPathIsReported(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	observer.ProviderCommands = []string{"claude", "codex"}
	readers := observer.Sources.ConfigReaders.(fakeReaders)
	readers.running[1].SearchPath = "/usr/bin:/bin"
	observer.Sources.ConfigReaders = readers
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)

	missing := find(t, observation, "yoyodyne/-/missing-command:scheduler:codex")
	if missing.Classification != ClassMissingCommand || !missing.Actionable || !strings.Contains(missing.Says, "codex") {
		t.Fatalf("missing command = %+v", missing)
	}
	for _, service := range observation.Services {
		if service.Name != "scheduler" {
			if len(service.Copies) > 0 && len(service.Copies[0].Commands) > 0 {
				t.Fatalf("a part that launches no role was checked for provider commands: %+v", service)
			}
			continue
		}
		commands := service.Copies[0].Commands
		want := []Command{{Name: "claude", Found: true, Path: "/bin/claude"}, {Name: "codex"}}
		if service.Copies[0].SearchPath != "/usr/bin:/bin" || !reflect.DeepEqual(commands, want) {
			t.Fatalf("scheduler copy = %+v", service.Copies[0])
		}
	}

	readers.running[1].SearchPath = ""
	observer.Sources.ConfigReaders = readers
	observation = observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	if observation.Complete || !strings.Contains(strings.Join(observation.Failures, "\n"), "records no search path") {
		t.Fatalf("a copy with no recorded search path read whole: %+v", observation)
	}
}

// The configuration file a running part names is looked for, and one that is
// not there is a condition.
func TestAConfigurationFileAServiceNamesThatIsMissingIsReported(t *testing.T) {
	t.Parallel()

	observer, files := whole(t)
	delete(files, "/repo/.yoyodyne/config.yaml")
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	missing := find(t, observation, "yoyodyne/-/missing-config:scheduler:/repo/.yoyodyne/config.yaml")
	if missing.Classification != ClassMissingConfig {
		t.Fatalf("missing configuration = %+v", missing)
	}
	for _, service := range observation.Services {
		for _, copied := range service.Copies {
			if copied.ConfigExists || copied.ConfigFile != "/repo/.yoyodyne/config.yaml" {
				t.Fatalf("copy = %+v", copied)
			}
		}
	}
}

// A maintenance failure since the caller's last pass is listed with whether a
// finding has carried it to a role; one that none has is a condition, and the
// ones a raised finding carries are not.
func TestAnUndeliveredMaintenanceFailureIsReported(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	failed := func(at time.Time) runstate.Sweep {
		return runstate.Sweep{Task: config.MaintenanceTaskName, StartedAt: at, EndedAt: at.Add(time.Minute), Problem: "reconcile failed",
			Steps: []runstate.SweepStep{{Name: "reconcile", Outcome: runstate.StepFailed, Detail: "bd timed out"}}}
	}
	ran := func(at time.Time) runstate.Sweep {
		return runstate.Sweep{Task: config.MaintenanceTaskName, StartedAt: at, EndedAt: at.Add(time.Minute), Result: &sweep.Result{Status: sweep.StatusComplete, Summary: "ran"},
			Steps: []runstate.SweepStep{{Name: "reconcile", Outcome: runstate.StepRan}}}
	}
	lastPass := observedAt.Add(-5 * time.Hour)
	passes := []runstate.Sweep{
		{Task: "triage", Role: domain.RoleDevelopmentManager, StartedAt: lastPass, EndedAt: lastPass, Result: &sweep.Result{Status: sweep.StatusComplete, Summary: "done"}},
		// A run of three, raised as a finding, then cleared.
		failed(observedAt.Add(-4 * time.Hour)), failed(observedAt.Add(-3*time.Hour - 50*time.Minute)), failed(observedAt.Add(-3*time.Hour - 40*time.Minute)),
		ran(observedAt.Add(-3 * time.Hour)),
		// One failure since, which no finding carries.
		failed(observedAt.Add(-10 * time.Minute)),
		// And one before the caller's last pass, which is not since it.
		failed(observedAt.Add(-6 * time.Hour)),
	}
	observer.Sources.Passes = fakePasses{passes: passes}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)

	if observation.MaintenanceSince == nil || !observation.MaintenanceSince.Equal(lastPass) || len(observation.Maintenance) != 4 {
		t.Fatalf("maintenance since %v = %+v", observation.MaintenanceSince, observation.Maintenance)
	}
	for i, delivered := range []bool{true, true, true, false} {
		if observation.Maintenance[i].Delivered != delivered || !strings.Contains(observation.Maintenance[i].Problem, "bd timed out") {
			t.Fatalf("maintenance failure %d = %+v, want delivered %t", i, observation.Maintenance[i], delivered)
		}
	}
	key := "yoyodyne/-/maintenance-failure:" + observedAt.Add(-10*time.Minute).Format(time.RFC3339Nano)
	if undelivered := find(t, observation, key); undelivered.Classification != ClassUndeliveredMaintenance || !undelivered.Actionable {
		t.Fatalf("undelivered failure = %+v", undelivered)
	}
	if observation.Totals.Actionable != 1 {
		t.Fatalf("totals = %+v; only the undelivered failure is a condition", observation.Totals)
	}
}

// A program manager pass somebody asked for that failed is a condition the
// first time it fails, naming the instance, when, and why; a pass of another
// instance its own triggers started, failing once, raises nothing; and a later
// pass of the asked-for instance that carries out its work ends the condition.
func TestAFailedRequestedPassIsSaidTheFirstTimeAndATriggeredOneIsNot(t *testing.T) {
	t.Parallel()

	failedAt := observedAt.Add(-7 * time.Hour)
	requested := runstate.Sweep{Task: "program-manager:technical-health", Role: domain.RoleProgramManager, Agent: "technical-health",
		StartedAt: failedAt, EndedAt: failedAt.Add(time.Minute), Turns: 1, Failed: true,
		Problem: "turn 1 of the recurring task program-manager:technical-health failed: provider exited 1",
		Request: "pass-request-1", AskedBy: runstate.PassAskerProductManager}
	triggered := runstate.Sweep{Task: "program-manager:factory-flow", Role: domain.RoleProgramManager, Agent: "factory-flow",
		StartedAt: failedAt, EndedAt: failedAt.Add(time.Minute), Turns: 1, Failed: true, Problem: "provider exited 1"}
	key := "yoyodyne/-/requested-pass-failure:pass-request-1"

	observer, _ := whole(t)
	observer.Sources.Passes = fakePasses{passes: []runstate.Sweep{requested, triggered}}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	failure := find(t, observation, key)
	if failure.Classification != ClassFailedRequestedPass || !failure.Actionable || failure.Owner != ownership.MoverDevelopmentManager {
		t.Fatalf("failed requested pass = %+v", failure)
	}
	for _, want := range []string{"technical-health", "the Lead Product Manager", failedAt.Local().Format("2006-01-02 15:04 MST"), "provider exited 1"} {
		if !strings.Contains(failure.Says, want) {
			t.Fatalf("the condition says %q, which does not name %q", failure.Says, want)
		}
	}
	if observation.Totals.Conditions != 1 {
		t.Fatalf("conditions = %+v; the triggered pass's single failure is not one", observation.Anomalies)
	}

	worked := runstate.Sweep{Task: requested.Task, Role: domain.RoleProgramManager, Agent: "technical-health",
		StartedAt: failedAt.Add(time.Hour), EndedAt: failedAt.Add(time.Hour + time.Minute), Turns: 1,
		Result: &sweep.Result{Status: sweep.StatusComplete, Summary: "done"}}
	observer.Sources.Passes = fakePasses{passes: []runstate.Sweep{requested, triggered, worked}}
	if again := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil); again.Totals.Conditions != 0 {
		t.Fatalf("conditions after the instance's pass worked = %+v", again.Anomalies)
	}
}

// A result larger than the rendering bound carries exact totals, the
// identities it left out, and a cursor; health.follow returns the rest part by
// part; and an observation older than fifteen minutes is refused.
func TestARenderingBoundIsFollowedToTheEndAndAnOldObservationIsRefused(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	var states []runstate.State
	absent := map[string]bool{}
	for i := range 45 {
		id := fmt.Sprintf("run-%02d", i)
		states = append(states, run(id, "yoyodyne-"+id))
		absent[id] = true
	}
	observer.Sources.Runs = fakeRuns{states: states, absent: absent}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	if observation.Totals.Conditions != 45 || len(observation.Anomalies) != MaxRendered || len(observation.Omitted) != 25 || observation.Cursor != "20" || observation.KeepProblem != "" {
		t.Fatalf("first part: totals %+v, %d shown, %d omitted, cursor %q, keep %q", observation.Totals, len(observation.Anomalies), len(observation.Omitted), observation.Cursor, observation.KeepProblem)
	}
	if observation.Omitted[0] != "yoyodyne/run-20/no-process" {
		t.Fatalf("omitted = %v", observation.Omitted)
	}
	section := Section(observation)
	if !strings.Contains(section, "20 of the 45 conditions") || !strings.Contains(section, "cursor 20") {
		t.Fatalf("the section does not say how to follow:\n%s", section)
	}

	seen := len(observation.Anomalies)
	cursor := observation.Cursor
	for cursor != "" {
		part, err := observer.Follow(observation.ID, cursor)
		if err != nil {
			t.Fatalf("Follow(%s) error = %v", cursor, err)
		}
		if part.Totals != observation.Totals || part.Anomalies[0].Key != fmt.Sprintf("yoyodyne/run-%02d/no-process", seen) {
			t.Fatalf("part from %s = %+v", cursor, part)
		}
		seen += len(part.Anomalies)
		if len(part.Omitted) != 45-seen {
			t.Fatalf("part from %s leaves %d out, want %d", cursor, len(part.Omitted), 45-seen)
		}
		cursor = part.Cursor
	}
	if seen != 45 {
		t.Fatalf("following handed back %d conditions, want 45", seen)
	}
	if _, err := observer.Follow(observation.ID, "60"); err == nil {
		t.Fatal("a cursor past the end was followed")
	}
	if _, err := observer.Follow("health-20261016T150000Z-ffffffff", "20"); !errors.Is(err, runstate.ErrHealthObservationUnknown) {
		t.Fatalf("an unknown observation: %v", err)
	}

	observer.Now = func() time.Time { return observedAt.Add(MaxAge + time.Second) }
	if _, err := observer.Follow(observation.ID, "20"); err == nil || !strings.Contains(err.Error(), "observe again") {
		t.Fatalf("an observation older than %s was followed: %v", MaxAge, err)
	}
}

// The development manager and the factory-flow program manager observing the
// same state are handed the same conditions, classified the same way, over the
// same sources read as completely.
func TestBothManagersReceiveTheSameClassificationAndCoverage(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	paused := run("run-paused", "yoyodyne-b")
	paused.DependencyPause = &runstate.DependencyPause{Blockers: []string{"yoyodyne-z"}}
	observer.Sources.Runs = fakeRuns{states: []runstate.State{run("run-dead", "yoyodyne-a"), paused}, absent: map[string]bool{"run-dead": true}, unreadable: map[string]bool{"run-paused": true}}
	observer = withStanding(observer, readmodel.Standing{NotStartableProblem: "the tracker did not answer"})
	manager := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	flow := observer.Observe(context.Background(), Caller{Role: domain.RoleProgramManager, Agent: "factory-flow"}, nil)
	if manager.ID == flow.ID {
		t.Fatal("two observations share an identifier")
	}
	if !reflect.DeepEqual(manager.Anomalies, flow.Anomalies) || !reflect.DeepEqual(manager.Sources, flow.Sources) ||
		!reflect.DeepEqual(manager.Failures, flow.Failures) || manager.Complete != flow.Complete || manager.Says != flow.Says {
		t.Fatalf("the managers were handed different observations:\n%+v\n%+v", manager, flow)
	}
	if manager.Complete || len(manager.Anomalies) != 2 {
		t.Fatalf("observation = %+v", manager)
	}
}

// An observation restricted to runs carries only those runs' conditions.
func TestAnObservationRestrictedToRunsCarriesOnlyThem(t *testing.T) {
	t.Parallel()

	observer, files := whole(t)
	delete(files, "/repo/.yoyodyne/config.yaml")
	observer.Sources.Runs = fakeRuns{states: []runstate.State{run("run-a", "yoyodyne-a"), run("run-b", "yoyodyne-b")}, absent: map[string]bool{"run-a": true, "run-b": true}}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, []string{"run-b"})
	if len(observation.Anomalies) != 1 || observation.Anomalies[0].Key != "yoyodyne/run-b/no-process" || !reflect.DeepEqual(observation.RestrictedTo, []string{"run-b"}) {
		t.Fatalf("restricted observation = %+v", observation.Anomalies)
	}
}

// What a pass's record keeps is every condition the observation found, shown
// or left out, in its order.
func TestThePassRecordKeepsEveryIdentityDelivered(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	var states []runstate.State
	absent := map[string]bool{}
	for i := range 25 {
		id := fmt.Sprintf("run-%02d", i)
		states = append(states, run(id, "yoyodyne-"+id))
		absent[id] = true
	}
	observer.Sources.Runs = fakeRuns{states: states, absent: absent}
	section, record := observer.Deliver(context.Background(), Caller{Role: domain.RoleDevelopmentManager})
	if record == nil || len(record.Delivered) != 25 || record.Delivered[24] != "yoyodyne/run-24/no-process" || !record.Complete || record.Validate() != nil {
		t.Fatalf("record = %+v", record)
	}
	if !strings.Contains(section, record.Observation) || !strings.Contains(section, "not from the events since your last pass") {
		t.Fatalf("section = %s", section)
	}
}

// The request block refuses what it cannot answer before anything is read.
func TestTheRequestBlockIsValidatedWhole(t *testing.T) {
	t.Parallel()

	for _, bad := range []string{
		`{"requests":[{"action":"observe","observation":"health-20261016T150000Z-1a2b3c4d"}]}`,
		`{"requests":[{"action":"follow","observation":"health-20261016T150000Z-1a2b3c4d","cursor":"0"}]}`,
		`{"requests":[{"action":"follow","observation":"../../etc","cursor":"20"}]}`,
		`{"requests":[{"action":"observe","runs":["../run"]}]}`,
		`{"requests":[{"action":"heal"}]}`,
		`{"requests":[{"action":"observe","extra":true}]}`,
		`{"requests":[]}`,
	} {
		if _, err := Decode(bad); err == nil {
			t.Errorf("Decode(%s) accepted it", bad)
		}
	}
	requests, err := Decode(`{"requests":[{"action":"observe","product":"yoyodyne","runs":["run-1"]},{"action":"follow","observation":"health-20261016T150000Z-1a2b3c4d","cursor":"20"}]}`)
	if err != nil || len(requests) != 2 || requests[1].Tool() != "health.follow" || requests[0].Tool() != "health.observe" {
		t.Fatalf("Decode() = %+v, %v", requests, err)
	}
}

// Over the real run store, an observation delivered to a pass is taken when
// the pass is taken: a run recorded in flight after the observer was built,
// with no process behind it, is in the section the pass is handed, with no
// event read and nothing cached in between.
func TestAPassIsHandedTheWorkerlessRunsTheStoreHoldsWhenItIsTaken(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	runs, err := runstate.NewStore(root, product)
	if err != nil {
		t.Fatal(err)
	}
	sweeps, err := runstate.NewSweepStore(root, product)
	if err != nil {
		t.Fatal(err)
	}
	observer, _ := whole(t)
	observer.Sources.Runs, observer.Sources.Passes = runs, sweeps
	before, _ := observer.Deliver(context.Background(), Caller{Role: domain.RoleProgramManager, Agent: "flow-watcher"})
	if strings.Contains(before, "run-") {
		t.Fatalf("an empty store was delivered runs:\n%s", before)
	}

	id, err := runstate.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	state := run(id, "yoyodyne-late")
	if err := runs.Create(state); err != nil {
		t.Fatal(err)
	}
	section, record := observer.Deliver(context.Background(), Caller{Role: domain.RoleProgramManager, Agent: "flow-watcher"})
	key := "yoyodyne/" + id + "/no-process"
	if !strings.Contains(section, key) || !strings.Contains(section, `"classification":"no process behind the run"`) || record == nil || len(record.Delivered) != 1 || record.Delivered[0] != key {
		t.Fatalf("the pass was not handed the workerless run %s:\n%s\nrecord %+v", id, section, record)
	}
}

// A run whose developer slot the harness freed for want of a live worker is
// put in front of the development manager as its own condition, saying what
// the release did, and the observation carries what holds each developer slot
// as the standing read it.
func TestAReleasedSlotIsTheDevelopmentManagersAndTheSlotHoldersAreCarried(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	released := run("run-released", "yoyodyne-a")
	released.Worker = &runstate.WorkerIdentity{PID: 4242, RunID: "run-released", Attempt: 1}
	released.SlotRelease = &runstate.SlotRelease{At: observedAt, Slot: 3, WorkerAttempt: 1, Says: "The harness freed developer slot 3."}
	observer.Sources.Runs = fakeRuns{states: []runstate.State{released}, absent: map[string]bool{"run-released": true}}
	holders := []runstate.SlotHolder{{Slot: 3, RunID: "run-released", WorkItemID: "yoyodyne-a", Since: observedAt.Add(-time.Hour), Says: "not counted: The harness freed developer slot 3."}}
	observer = withStanding(observer, readmodel.Standing{SlotHolders: holders})
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)

	freed := find(t, observation, "yoyodyne/run-released/slot-released")
	if freed.Classification != ClassSlotReleased || !freed.Actionable || freed.Owner != readmodel.MoverDevelopmentManager ||
		!strings.Contains(freed.Says, "freed developer slot 3") || freed.Needs == "" {
		t.Fatalf("released run = %+v", freed)
	}
	if len(observation.Slots) != 1 || observation.Slots[0].RunID != "run-released" || observation.Slots[0].Since.IsZero() {
		t.Fatalf("Slots = %+v, want the slot holder the standing read", observation.Slots)
	}
	if !strings.Contains(Section(observation), `"developer_slots"`) {
		t.Fatal("the pass's health section does not carry the developer slots")
	}
}

// trackerOf answers each status listing with the items a test filed under it,
// a listing of no status with every item, and the open ones as ready, as bd
// does for work nothing blocks.
type trackerOf map[string][]beads.WorkItem

func (t trackerOf) List(_ context.Context, status string) ([]beads.WorkItem, error) {
	if status != "" {
		return t[status], nil
	}
	var every []beads.WorkItem
	for _, items := range t {
		every = append(every, items...)
	}
	return every, nil
}

func (t trackerOf) Ready(context.Context) ([]beads.WorkItem, error) { return t["open"], nil }

// stoppedRuns is the harness's record of the runs it stopped, and no
// escalations.
type stoppedRuns []runstate.State

func (s stoppedRuns) Recorded() ([]runstate.State, error)       { return s, nil }
func (s stoppedRuns) Escalated() ([]runstate.Escalation, error) { return nil, nil }

// Every item the harness holds after a stopped run is listed with its owner,
// whatever the tracker says of it. A run claims its item and nothing reopens it
// when the run stops, so a held item can stay marked in progress and assigned to
// whoever claimed it; the admitted queue is read from open and blocked work
// alone, and gives a parking, the needs-design label, or a conversation
// carrying the work as its reason ahead of a hold, which is how held items went
// missing from the list. The held items are built from tracker items and
// stopped runs and read through the read model itself, so a filter anywhere
// between the two drops one and fails here.
func TestEveryHeldItemIsListedWhateverItsStatusOrAssignee(t *testing.T) {
	t.Parallel()

	stopped := func(id, item string) runstate.State {
		state := run(id, item)
		completed := observedAt.Add(-time.Hour)
		state.Status, state.CompletedAt, state.UpdatedAt = runstate.StatusFailed, &completed, completed
		state.Branch, state.WorktreePath = "yoyodyne/"+item+"/"+id, "/state/worktrees/"+id
		state.Blocker = "Yoyodyne stopped this item: a configured check still failed after every permitted attempt."
		return state
	}
	tracker := trackerOf{
		"open": {
			{ID: "yoyodyne-open", Title: "held and open", Status: "open"},
			{ID: "yoyodyne-parked", Title: "held, open, and parked", Status: "open", Parking: "parked until the release ships"},
			{ID: "yoyodyne-design", Title: "held, open, and waiting on a design", Status: "open", Labels: []string{domain.NeedsDesignLabel}},
		},
		"blocked": {{ID: "yoyodyne-blocked", Title: "held and blocked", Status: "blocked", Assignee: "Mason Bryant"}},
		"in_progress": {
			{ID: "yoyodyne-claimed", Title: "held and marked in progress", Status: "in_progress"},
			{ID: "yoyodyne-assigned", Title: "held, in progress, and assigned to a person", Status: "in_progress", Assignee: "Mason Bryant"},
			// Carried by a run in flight, so it is on the running line and not held.
			{ID: "yoyodyne-carried", Title: "being worked on", Status: "in_progress", Assignee: "Mason Bryant"},
			// In progress with nothing holding it.
			{ID: "yoyodyne-free", Title: "claimed and not held", Status: "in_progress"},
		},
		"deferred": {{ID: "yoyodyne-deferred", Title: "held and deferred", Status: "deferred"}},
		// Closed work stalls nothing, so a hold left on it is not listed.
		"closed": {{ID: "yoyodyne-closed", Title: "held and closed", Status: "closed"}},
	}
	// Each held item, with the words that say why the not-startable line does
	// not show it as held, where it does not.
	held := map[string]string{
		"yoyodyne-open":     "",
		"yoyodyne-blocked":  "",
		"yoyodyne-claimed":  ", though the tracker marks it in progress",
		"yoyodyne-assigned": ", though the tracker marks it in progress",
		"yoyodyne-deferred": ", though the tracker marks it deferred",
		"yoyodyne-parked":   "; the list of work that cannot start gives another reason for it: ",
		"yoyodyne-design":   "; the list of work that cannot start gives another reason for it: ",
	}
	var stoppages stoppedRuns
	for item := range held {
		stoppages = append(stoppages, stopped("run-"+item, item))
	}
	stoppages = append(stoppages, stopped("run-carried-old", "yoyodyne-carried"), stopped("run-closed", "yoyodyne-closed"))
	carrying := run("run-carrying", "yoyodyne-carried")

	observer, _ := whole(t)
	observer.Sources.Runs = fakeRuns{states: []runstate.State{carrying}}
	services := observer.standing(context.Background()).Services
	sources := readmodel.Sources{Runs: fakeRuns{states: []runstate.State{carrying}}, Stoppages: stoppages, Tracker: tracker,
		Capacity: 2, Now: func() time.Time { return observedAt }}
	observer.Standing = func(ctx context.Context) readmodel.Standing {
		standing := readmodel.ReadStanding(ctx, sources)
		standing.Services = services
		return standing
	}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)

	for item, elsewhere := range held {
		var listed *Anomaly
		for i, anomaly := range observation.Anomalies {
			if anomaly.Key == "yoyodyne/run-"+item+"/held-after-stoppage" {
				listed = &observation.Anomalies[i]
			}
		}
		if listed == nil {
			t.Fatalf("held item %s is missing from the health check: %+v", item, observation.Anomalies)
		}
		if listed.Classification != ClassHeldStoppage || listed.WorkItem != item || listed.Owner != ownership.MoverDevelopmentManager || listed.Needs == "" {
			t.Fatalf("held item %s = %+v", item, *listed)
		}
		said := strings.TrimPrefix(listed.Says, item+" is held after run run-"+item+" stopped")
		if (elsewhere == "" && said != "") || !strings.HasPrefix(said, elsewhere) || (strings.HasPrefix(elsewhere, ";") && len(said) == len(elsewhere)) {
			t.Fatalf("held item %s says %q, want it to go on %q", item, listed.Says, elsewhere)
		}
	}
	for _, anomaly := range observation.Anomalies {
		switch {
		case anomaly.WorkItem == "yoyodyne-free", anomaly.WorkItem == "yoyodyne-closed",
			anomaly.WorkItem == "yoyodyne-carried" && anomaly.Classification == ClassHeldStoppage:
			t.Fatalf("an item nothing holds, or one a run is carrying or that is closed, was listed as held: %+v", anomaly)
		}
	}
}

// A standing read from the tracker's last good listing, because the latest one
// failed, leaves the held source not read whole, saying so: the held items it
// lists may be out of date, and an observation must not call it complete.
func TestAStandingFromTheLastGoodListingIsNotReadWhole(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	failedAt := observedAt.Add(-time.Minute)
	observer = withStanding(observer, readmodel.Standing{ObservedAt: observedAt, TrackerListing: &readmodel.TrackerListingAge{
		TakenAt: observedAt.Add(-time.Hour), Failure: "the listing of every item: bd list timed out after 30s", FailedAt: &failedAt,
	}})
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	for _, source := range observation.Sources {
		if source.Name != SourceHeld {
			continue
		}
		if source.Complete || !strings.Contains(source.Problem, "last good listing") || !strings.Contains(source.Problem, "bd list timed out after 30s") {
			t.Fatalf("the held source is %+v; want it not read whole, naming the last good listing and the failure", source)
		}
		return
	}
	t.Fatalf("no held source in %+v", observation.Sources)
}

// The program is looked for when the check is asked, not taken from what was
// found when the part started: a program removed after the scheduler started
// is reported missing on the next observation. One that moved to a usual
// install folder, where nothing configured its path, is found there and is
// not missing, because that is where the part will start it from.
func TestAProgramRemovedAfterTheSchedulerStartedIsReportedMissing(t *testing.T) {
	t.Parallel()

	observer, files := whole(t)
	observer.InstallFolders = []string{"/home/someone/.local/bin", "/opt/homebrew/bin"}
	observer.FolderCommands = map[string]bool{"claude": true}
	scheduler := func(observation Observation) Copy {
		for _, service := range observation.Services {
			if service.Name == "scheduler" {
				return service.Copies[0]
			}
		}
		t.Fatalf("no scheduler in %+v", observation.Services)
		return Copy{}
	}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	if got := scheduler(observation).Commands; !reflect.DeepEqual(got, []Command{{Name: "claude", Found: true, Path: "/bin/claude"}}) {
		t.Fatalf("before the removal = %+v", got)
	}

	delete(files, "/bin/claude")
	observation = observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	missing := find(t, observation, "yoyodyne/-/missing-command:scheduler:claude")
	if missing.Classification != ClassMissingCommand || !strings.Contains(missing.Says, "nor in the usual install folders /home/someone/.local/bin, /opt/homebrew/bin") {
		t.Fatalf("after the removal = %+v, want the program reported missing", missing)
	}

	files["/home/someone/.local/bin/claude"] = true
	observation = observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	want := []Command{{Name: "claude", Found: true, Path: "/home/someone/.local/bin/claude", InInstallFolder: true}}
	if got := scheduler(observation).Commands; !reflect.DeepEqual(got, want) {
		t.Fatalf("after the move = %+v, want %+v", got, want)
	}
	for _, anomaly := range observation.Anomalies {
		if anomaly.Classification == ClassMissingCommand {
			t.Fatalf("a program the part will find in a usual install folder was reported missing: %+v", anomaly)
		}
	}
}

// A developer slot the scheduler left empty while ready work waited is a
// condition needing an action, with the scheduler's reason, since when, and
// the owner the registry names; the observation is then never healthy.
func TestAnEmptySlotWithReadyWorkWaitingIsAProblemWithItsReason(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	since := observedAt.Add(-98 * time.Minute)
	observer = withStanding(observer, readmodel.Standing{ObservedAt: observedAt, EmptySlots: &readmodel.EmptySlots{
		EmptySlots: runstate.EmptySlots{Cause: ownership.EmptySlotRule, Reason: "a rule keeps yoyodyne-h0ou out: it overlaps run-c030729a",
			Slots: []int{3}, Ready: 2, Since: since, At: since},
		Owner: ownership.Resolve(ownership.KindEmptySlot, ownership.Record{EmptySlot: ownership.EmptySlotRule}),
	}})
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	empty := find(t, observation, "yoyodyne/-/empty-slot:"+string(ownership.EmptySlotRule))
	if empty.Classification != ClassEmptySlot || !empty.Actionable || empty.Owner != ownership.MoverHarness || empty.Needs == "" {
		t.Fatalf("empty slot = %+v, want an actionable condition the harness moves", empty)
	}
	for _, want := range []string{"developer slot 3", "yoyodyne-h0ou", "run-c030729a", "since"} {
		if !strings.Contains(empty.Says, want) {
			t.Fatalf("empty slot says %q, want it to contain %q", empty.Says, want)
		}
	}
	if strings.Contains(observation.Says, "no condition was found") {
		t.Fatalf("observation says %q, want an empty slot never read as healthy", observation.Says)
	}
}

// A decided re-run waiting on a slot is said whole: the kept change, the
// decision standing over it, and the whole of why the harness has not carried
// it out, which at the old bound was cut off at "is waiting o". Text too long
// for the bound is cut between words, never inside one.
func TestADecidedRerunsWaitIsSaidWholeAndACutNeverSplitsAWord(t *testing.T) {
	t.Parallel()

	wait := `the "rerun" the development manager decided about the stoppage of run run-273b7c4d85397b33f32706ac59590fee is waiting on developer capacity: every developer slot is occupied: 3 active, limit 3. What clears it: a developer slot freeing, which needs nobody; nothing was claimed, so the stoppage keeps its re-run`
	reason := "run run-273b7c4d85397b33f32706ac59590fee stopped on it and its change is preserved (branch checked and there), so a fresh run would start over on top of work that is still there; " +
		"the development manager has already decided what happens to it, so what is outstanding is the harness carrying that decision out rather than a decision; " +
		"problem: the same reason has stood for more than 1h0m0s; first passed over at 2026-11-15 08:28 PST; current reason since 2026-11-15 09:23 PST: " + wait
	if len(reason) <= MaxTextBytes {
		t.Fatalf("the reason is %d bytes, want one longer than the %d bytes the old bound kept", len(reason), MaxTextBytes)
	}
	observer, _ := whole(t)
	observer = withStanding(observer, readmodel.Standing{NotStartable: []readmodel.Refused{
		{WorkItemID: "yoyodyne-7xx", Title: "Long harness output in yoyo chat", Kind: backlog.HeldForAPerson, RunID: "run-273b7c4d85397b33f32706ac59590fee", Reason: reason},
	}})
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	held := find(t, observation, "yoyodyne/run-273b7c4d85397b33f32706ac59590fee/held-after-stoppage")
	if held.Needs != reason {
		t.Fatalf("needs = %q, want the whole reason %q", held.Needs, reason)
	}
	if rendered := Render([]Result{{Action: ActionObserve, Observation: &observation}}); !strings.Contains(rendered, "is waiting on developer capacity: every developer slot is occupied: 3 active, limit 3. What clears it: a developer slot freeing, which needs nobody; nothing was claimed, so the stoppage keeps its re-run") {
		t.Fatalf("the rendered observation reads:\n%s\nwant the whole wait reason in it", rendered)
	}

	long := strings.Repeat("waiting ", MaxNeedsBytes/8+10)
	got := cut(long, MaxNeedsBytes)
	if len(got) > MaxNeedsBytes || !strings.HasSuffix(got, "waiting […]") {
		t.Fatalf("cut = …%q (%d bytes), want at most %d bytes ending on a whole word and the mark", got[len(got)-30:], len(got), MaxNeedsBytes)
	}
}

// An approved change waiting its turn in the merge queue holds its item, and
// the harness moves next, so it is a wait and not a decision the development
// manager owes. An entry the queue handed back is its run's stoppage, and that
// is hers to decide. An entry that landed holds nothing and is no condition at
// all. The counts are the conditions listed.
func TestAnApprovedChangeWaitingInTheMergeQueueIsTheHarnesssWait(t *testing.T) {
	t.Parallel()

	queuedReason := "run run-queued's approved change is in the merge queue for main as entry 40, and neither a landing nor a hand-back is recorded on the run yet, so a fresh run would duplicate an approved change; the harness moves next, and the item stays out of every pull until the queue lands the change or the hand-back is recorded on the run"
	observer, _ := whole(t)
	observer = withStanding(observer, readmodel.Standing{
		NotStartable: []readmodel.Refused{
			{WorkItemID: "yoyodyne-queued", Title: "the queued change", Kind: backlog.HeldForAPerson, RunID: "run-queued", Reason: queuedReason, MergeQueued: true},
			{WorkItemID: "yoyodyne-handed-back", Title: "the handed-back change", Kind: backlog.HeldForAPerson, RunID: "run-handed-back",
				Reason: "run run-handed-back stopped on it and its change is preserved; the development manager has not decided"},
			{WorkItemID: "yoyodyne-set-aside", Title: "the change set aside", Kind: backlog.HeldForAPerson, RunID: "run-set-aside", MergeQueueHandedBack: true,
				Reason: "run run-set-aside's approved change was entry 42 in the merge queue for main, which landed nothing and set it aside"},
		},
		AlsoHeld: []readmodel.Refused{
			{WorkItemID: "yoyodyne-queued-elsewhere", Title: "a queued change the tracker marks in progress", Kind: backlog.HeldForAPerson, RunID: "run-queued-elsewhere",
				Reason: queuedReason, MergeQueued: true, Status: "in_progress"},
		},
		MergeQueues: []readmodel.MergeQueueStanding{{TargetBranch: "main", Entries: []readmodel.QueueEntryStanding{
			{EntryID: "mqe-landed", Order: 39, WorkItemID: "yoyodyne-landed", RunID: "run-landed", State: readmodel.QueueEntryLanded},
			{EntryID: "mqe-queued", Order: 40, Place: 1, WorkItemID: "yoyodyne-queued", RunID: "run-queued", State: readmodel.QueueEntryWaiting, Step: "waiting for its candidate to be built"},
			{EntryID: "mqe-handed-back", Order: 41, Place: 2, WorkItemID: "yoyodyne-handed-back", RunID: "run-handed-back", State: readmodel.QueueEntryHandedBack},
		}}},
	})
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)

	for _, key := range []string{"yoyodyne/run-queued/merge-queue-wait", "yoyodyne/run-queued-elsewhere/merge-queue-wait"} {
		queued := find(t, observation, key)
		if queued.Classification != ClassMergeQueueWait || queued.Actionable || queued.Owner != ownership.MoverHarness {
			t.Errorf("the queued change = %+v, want a wait the harness moves", queued)
		}
		if !strings.Contains(queued.Says, "waiting its turn in the merge queue") || queued.Needs != queuedReason {
			t.Errorf("the queued change says %q and needs %q, want it to say it waits its turn and give the hold's whole reason", queued.Says, queued.Needs)
		}
	}
	handedBack := find(t, observation, "yoyodyne/run-handed-back/held-after-stoppage")
	if handedBack.Classification != ClassHeldStoppage || !handedBack.Actionable || handedBack.Owner != ownership.MoverDevelopmentManager {
		t.Errorf("the handed-back change = %+v, want a stoppage the development manager owes", handedBack)
	}
	setAside := find(t, observation, "yoyodyne/run-set-aside/held-after-stoppage")
	if setAside.Classification != ClassMergeQueueHandback || !setAside.Actionable || setAside.Owner != ownership.MoverDevelopmentManager {
		t.Errorf("the change set aside = %+v, want a hand-back the development manager owes", setAside)
	}
	if !strings.Contains(setAside.Says, "the merge queue handed back the approved change") || strings.Contains(setAside.Says, "stopped") {
		t.Errorf("the change set aside says %q, want what the queue did and no stopped run", setAside.Says)
	}
	for _, anomaly := range observation.Anomalies {
		if anomaly.WorkItem == "yoyodyne-landed" || anomaly.Identity.Run == "run-landed" {
			t.Errorf("the landed entry was listed as a condition: %+v", anomaly)
		}
		if anomaly.Classification == ClassHeldStoppage && anomaly.WorkItem != "yoyodyne-handed-back" {
			t.Errorf("a queued change was listed as a stoppage: %+v", anomaly)
		}
	}
	if observation.Totals != (Totals{Conditions: 4, Actionable: 2, Waits: 2, Services: 2}) {
		t.Errorf("totals = %+v, want the two handed-back changes needing a decision and the two queued changes as waits", observation.Totals)
	}
	if !strings.Contains(observation.Says, "2 needing a decision or an action, and 2 legitimate wait(s)") {
		t.Errorf("says %q, want the counts of what it lists", observation.Says)
	}
	if !observation.Anomalies[0].Actionable || !observation.Anomalies[1].Actionable {
		t.Errorf("the decisions owed are not listed first: %+v", observation.Anomalies)
	}
	// A change handed back has left the queue: its stoppage is listed above, and
	// the queue lists only the change still waiting to land.
	if len(observation.MergeQueues) != 1 || observation.MergeQueues[0].WorkItem != "yoyodyne-queued" {
		t.Errorf("merge queue entries listed = %+v, want the one waiting to land", observation.MergeQueues)
	}
}

// The scheduler moves onto the newest build within a limit counted from when
// the supervisor first recorded it behind, so its copy on an old build is not
// a condition while it is within that limit. Past it, the reading names it in
// one pass: that it is still on the older build, the build the rest of the
// product is on, since when, when it was to be moved by, and what holds it
// (yoyodyne-ifd.428.225).
func TestASchedulerLeftBehindPastItsMoveIsNamed(t *testing.T) {
	t.Parallel()

	reading := func(behind time.Time, held string) Observation {
		t.Helper()
		observer, _ := whole(t)
		readers := observer.Sources.ConfigReaders.(fakeReaders)
		readers.running[1].Build = "build-old"
		observer.Sources.ConfigReaders = readers
		standing := readmodel.Standing{Services: &readmodel.Services{SupervisorRunning: true, Recorded: true, Record: runstate.Supervision{
			PID: 100, Deployed: "build-current", Children: []runstate.SupervisedChild{{Service: config.ServiceScheduler, State: runstate.ChildRunning, PID: 200,
				Build: "build-old", MoveDue: behind, MoveBy: behind.Add(15 * time.Minute), MoveHeld: held}},
		}}}
		return withStanding(observer, standing).Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	}

	moving := reading(observedAt.Add(-5*time.Minute), "")
	for _, anomaly := range moving.Anomalies {
		if anomaly.Classification == ClassOldBuild {
			t.Fatalf("a scheduler moving within its limit was reported: %+v", anomaly)
		}
	}
	// Within its limit the reading says the newer build is waiting and when the
	// scheduler is to be on it, so a move under way is not taken for a missed
	// one (yoyodyne-ifd.428.177).
	stated := observedAt.Add(10 * time.Minute).Local().Format("2006-01-02 15:04 MST")
	scheduler := serviceNamed(t, moving, string(config.ServiceScheduler))
	for _, want := range []string{"a newer build, build-curren", "is installed and waiting for the scheduler", "still on build build-old", "to be on the newer build by " + stated, "has not missed its move"} {
		if !strings.Contains(scheduler.Move, want) {
			t.Fatalf("scheduler moving within its limit says %q, want %q in it", scheduler.Move, want)
		}
	}

	overdue := reading(observedAt.Add(-30*time.Minute), "")
	if scheduler := serviceNamed(t, overdue, string(config.ServiceScheduler)); scheduler.Move != "" {
		t.Fatalf("a scheduler past its stated move time is still said to be waiting: %q", scheduler.Move)
	}
	left := find(t, overdue, "yoyodyne/-/scheduler-move-overdue:build-current")
	for _, want := range []string{"the scheduler is still on the older build build-old", "the newest installed build build-curren", "behind since", "was to be on the newest build by"} {
		if !strings.Contains(left.Says, want) {
			t.Fatalf("scheduler left behind says %q, want %q in it", left.Says, want)
		}
	}
	if left.Classification != ClassOldBuild || !left.Actionable {
		t.Fatalf("scheduler left behind = %+v", left)
	}
	for _, anomaly := range overdue.Anomalies {
		if strings.HasPrefix(anomaly.Identity.Condition, "old-build:scheduler") {
			t.Fatalf("the scheduler was also reported as a plain old copy: %+v", anomaly)
		}
	}

	queue := "the merge queue for main, checking build 4 of the queued change, to finish make test, until 2026-11-27 12:40 AKST at the latest"
	held := find(t, reading(observedAt.Add(-time.Hour), queue), "yoyodyne/-/scheduler-move-overdue:build-current")
	if !strings.Contains(held.Says, "held by "+queue) {
		t.Fatalf("held scheduler says %q, want the queue check that holds it named", held.Says)
	}
}

func serviceNamed(t *testing.T, observation Observation, name string) Service {
	t.Helper()
	for _, service := range observation.Services {
		if service.Name == name {
			return service
		}
	}
	t.Fatalf("no service named %s in %+v", name, observation.Services)
	return Service{}
}

// The supervisor itself moves onto the newest build within 15 minutes of first
// recording itself behind: within that it is not a condition, and past it the
// reading says it is on the older build, since when, and what holds it.
func TestASupervisorBehindPastItsLimitIsNamed(t *testing.T) {
	t.Parallel()

	reading := func(behind time.Time) Observation {
		t.Helper()
		observer, _ := whole(t)
		readers := observer.Sources.ConfigReaders.(fakeReaders)
		readers.running[0].Build = "build-old"
		observer.Sources.ConfigReaders = readers
		standing := readmodel.Standing{Services: &readmodel.Services{SupervisorRunning: true, Recorded: true, Record: runstate.Supervision{
			PID: 100, Build: "build-old", Deployed: "build-current", BehindSince: behind, BehindBy: behind.Add(15 * time.Minute),
			TakeUpWait: "once the dashboard has settled",
			Children:   []runstate.SupervisedChild{{Service: config.ServiceScheduler, State: runstate.ChildRunning, PID: 200}},
		}}}
		return withStanding(observer, standing).Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	}

	for _, anomaly := range reading(observedAt.Add(-5 * time.Minute)).Anomalies {
		if anomaly.Classification == ClassOldBuild {
			t.Fatalf("a supervisor moving within its limit was reported: %+v", anomaly)
		}
	}
	left := find(t, reading(observedAt.Add(-20*time.Minute)), "yoyodyne/-/supervisor-move-overdue:build-current")
	for _, want := range []string{"the supervisor is still on the older build build-old", "behind since", "was to be on the newest build by", "once the dashboard has settled"} {
		if !strings.Contains(left.Says, want) {
			t.Fatalf("supervisor left behind says %q, want %q in it", left.Says, want)
		}
	}
}

type keptRuns struct {
	fakeRuns
	kept []runstate.State
}

func (k keptRuns) KeptCheckouts() ([]runstate.State, error) { return k.kept, nil }

// A finished run's kept checkout is shown with its run and its files, and asks
// nothing of anybody.
func TestAKeptCheckoutIsShownAndAsksNothing(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	finished := run("run-kept", "yoyodyne-kept")
	finished.KeptCheckout = "the checkout of run run-kept was kept at /w/kept because it holds files that are in no commit: unsaved.txt"
	observer.Sources.Runs = keptRuns{kept: []runstate.State{finished}}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	var found *Anomaly
	for index := range observation.Anomalies {
		if observation.Anomalies[index].Classification == ClassKeptCheckout {
			found = &observation.Anomalies[index]
		}
	}
	if found == nil || found.Identity.Run != "run-kept" || !strings.Contains(found.Says, "unsaved.txt") || found.Actionable {
		t.Fatalf("kept checkout = %+v, want it shown with its run and files and not actionable", found)
	}
	if observation.Totals.Actionable != 0 {
		t.Fatalf("totals = %+v, want nothing actionable", observation.Totals)
	}
}

// The summary sentence says a kept checkout in plain words and never counts it
// as a wait.
func TestTheSummaryDoesNotCountAKeptCheckoutAsAWait(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	finished := run("run-kept2", "yoyodyne-kept2")
	finished.KeptCheckout = "kept"
	observer.Sources.Runs = keptRuns{kept: []runstate.State{finished}}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	if observation.Totals.Waits != 0 || observation.Totals.Kept != 1 {
		t.Fatalf("totals = %+v, want one kept checkout and no waits", observation.Totals)
	}
	if !strings.Contains(observation.Says, "0 legitimate wait(s)") || !strings.Contains(observation.Says, "1 finished run(s) whose checkout was kept") {
		t.Fatalf("says = %q, want the kept checkout named apart from the waits", observation.Says)
	}
}

// Every entry a merge queue has not finished with is in the observation, in
// the order it is worked, with its place, its step, and the time that step
// began in this machine's zone; an entry past its bound is also an actionable
// condition the development manager owns, saying what it waits on; and an
// entry the queue is done with is left out.
func TestEveryMergeQueueEntryIsShownWithItsStepAndAStuckOneIsAProblem(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	running, admitted := observedAt.Add(-3*time.Hour), observedAt.Add(-5*time.Hour)
	queues := []readmodel.MergeQueueStanding{{Repository: "yoyodyne", TargetBranch: "main", Entries: []readmodel.QueueEntryStanding{
		{EntryID: "mqe-17", Order: 17, Place: 1, WorkItemID: "yoyodyne-ifd.428.126.6.5", Title: "Stop the local race check",
			State: readmodel.QueueEntryVerifying, Label: "being verified", Step: "running make race, check 3 of 4", StepSince: &running,
			Overdue: &readmodel.QueueEntryOverdue{TargetBranch: "main", EntryID: "mqe-17", Order: 17, Place: 1, WorkItemID: "yoyodyne-ifd.428.126.6.5",
				Title: "Stop the local race check", Step: "running make race, check 3 of 4", Since: running, BoundSeconds: 7200, WaitingOn: "its step to finish"}},
		{EntryID: "mqe-19", Order: 19, Place: 2, WorkItemID: "yoyodyne-pxdz", Title: "Refused re-runs",
			State: readmodel.QueueEntryWaiting, Label: "waiting", Step: "waiting for its candidate to be built", StepSince: &admitted},
		{EntryID: "mqe-15", Order: 15, Place: 0, WorkItemID: "yoyodyne-ifd.78.4", State: readmodel.QueueEntryLanded, Label: "landed"},
	}}}
	observer = withStanding(observer, readmodel.Standing{ObservedAt: observedAt, MergeQueues: queues, FactoryProblems: readmodel.MergeQueueOverdue(queues)})
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)

	if len(observation.MergeQueues) != 2 || observation.MergeQueues[0].EntryID != "mqe-17" || observation.MergeQueues[1].EntryID != "mqe-19" {
		t.Fatalf("queue entries = %+v, want the two open entries in order", observation.MergeQueues)
	}
	head := observation.MergeQueues[0]
	if head.Place != 1 || head.Step != "running make race, check 3 of 4" || head.Since == nil || !head.Since.Equal(running) ||
		head.SinceLocal != running.Local().Format("2006-01-02 15:04 MST") || !head.Problem {
		t.Fatalf("head = %+v, want its place, step, local time, and the problem marked", head)
	}
	if observation.MergeQueues[1].Problem {
		t.Fatalf("the entry waiting behind the head is marked as a problem: %+v", observation.MergeQueues[1])
	}
	stuck := find(t, observation, "yoyodyne/-/factory-problem:merge-queue-overdue:mqe-17")
	if !stuck.Actionable || stuck.Owner != ownership.MoverDevelopmentManager || !strings.Contains(stuck.Says, "it is waiting on its step to finish") ||
		!strings.Contains(stuck.Needs, "yoyo queue hand-back mqe-17") {
		t.Fatalf("stuck entry = %+v, want an actionable condition the development manager owns, naming what it waits on", stuck)
	}
	complete := false
	for _, source := range observation.Sources {
		complete = complete || (source.Name == SourceMergeQueues && source.Complete)
	}
	if !complete {
		t.Fatalf("sources = %+v, want the merge queues read whole", observation.Sources)
	}
}

// parkedDecisions is the triage record of one item whose decided re-run waits
// on its parking.
type parkedDecisions map[string]runstate.TriageCounters

func (p parkedDecisions) Counters(id string) (runstate.TriageCounters, error) { return p[id], nil }

// A decided re-run waiting for its item to be unparked is a wait nobody here has
// to act on, whatever the tracker marks the item, naming the unparking as what
// ends it.
func TestARerunWaitingOnTheUnparkingIsAWaitAndNotActionable(t *testing.T) {
	t.Parallel()

	const runID = "run-0123456789abcdef0123456789abcdef"
	for _, status := range []string{"open", "in_progress"} {
		completed := observedAt.Add(-time.Hour)
		state := run(runID, "yoyodyne-waits")
		state.Status, state.CompletedAt, state.UpdatedAt = runstate.StatusFailed, &completed, completed
		state.Branch, state.WorktreePath = "yoyodyne/waits", "/state/worktrees/waits"
		state.Blocker = "a check failed"
		decided := observedAt.Add(-30 * time.Minute)
		counters := runstate.TriageCounters{WorkItemID: "yoyodyne-waits", Reruns: 1,
			Decisions: []runstate.TriageDecision{{Decision: runstate.TriageDecisionRerun, RunID: runID, DecidedAt: decided}},
			CarryOuts: []runstate.TriageCarryOut{{Decision: runstate.TriageDecisionRerun, RunID: runID, Gate: runstate.TriageGateParked, Unattempted: true, Refusal: "parked", Clears: "unparking", RefusedAt: observedAt}}}
		observer, _ := whole(t)
		services := observer.standing(context.Background()).Services
		sources := readmodel.Sources{Runs: fakeRuns{}, Stoppages: stoppedRuns{state}, Decisions: parkedDecisions{"yoyodyne-waits": counters},
			Tracker:  trackerOf{status: {{ID: "yoyodyne-waits", Title: "waits", Status: status, Parking: "held for the route"}}},
			Capacity: 2, Now: func() time.Time { return observedAt }}
		observer.Standing = func(ctx context.Context) readmodel.Standing {
			standing := readmodel.ReadStanding(ctx, sources)
			standing.Services = services
			return standing
		}
		observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
		found := 0
		for _, anomaly := range observation.Anomalies {
			if anomaly.WorkItem != "yoyodyne-waits" {
				continue
			}
			found++
			if anomaly.Classification != ClassWait || anomaly.Actionable || anomaly.Owner == ownership.MoverDevelopmentManager || anomaly.Owner == ownership.MoverHarness ||
				!strings.Contains(anomaly.Needs, "unparking it") || !strings.Contains(anomaly.Needs, "held for the route") {
				t.Fatalf("%s: anomaly = %+v, want a wait on the unparking", status, anomaly)
			}
		}
		if found != 1 {
			t.Fatalf("%s: found %d conditions, want 1: %+v", status, found, observation.Anomalies)
		}
	}
}

// Nor is a decided re-run waiting for the named epics to let its item start.
func TestARerunWaitingOnTheNamedEpicsIsAWaitAndNotActionable(t *testing.T) {
	t.Parallel()

	const runID = "run-0123456789abcdef0123456789abcdef"
	for _, status := range []string{"open", "in_progress"} {
		completed := observedAt.Add(-time.Hour)
		state := run(runID, "yoyodyne-waits")
		state.Status, state.CompletedAt, state.UpdatedAt = runstate.StatusFailed, &completed, completed
		state.Branch, state.WorktreePath = "yoyodyne/waits", "/state/worktrees/waits"
		state.Blocker = "a check failed"
		decided := observedAt.Add(-30 * time.Minute)
		counters := runstate.TriageCounters{WorkItemID: "yoyodyne-waits", Reruns: 1,
			Decisions: []runstate.TriageDecision{{Decision: runstate.TriageDecisionRerun, RunID: runID, DecidedAt: decided}},
			CarryOuts: []runstate.TriageCarryOut{{Decision: runstate.TriageDecisionRerun, RunID: runID, Gate: runstate.TriageGateNamedEpics, Unattempted: true, Refusal: "outside", Clears: "adding it", RefusedAt: observedAt}}}
		observer, _ := whole(t)
		services := observer.standing(context.Background()).Services
		sources := readmodel.Sources{Runs: fakeRuns{}, Stoppages: stoppedRuns{state}, Decisions: parkedDecisions{"yoyodyne-waits": counters},
			Tracker:  trackerOf{status: {{ID: "yoyodyne-waits", Title: "waits", Status: status}}},
			Capacity: 2, Now: func() time.Time { return observedAt }}
		observer.Standing = func(ctx context.Context) readmodel.Standing {
			standing := readmodel.ReadStanding(ctx, sources)
			standing.Services = services
			return standing
		}
		observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
		found := 0
		for _, anomaly := range observation.Anomalies {
			if anomaly.WorkItem != "yoyodyne-waits" {
				continue
			}
			found++
			if anomaly.Classification != ClassWait || anomaly.Actionable || anomaly.Owner != ownership.MoverHarness ||
				!strings.Contains(anomaly.Needs, "the epics the operator named do not let the item start") {
				t.Fatalf("%s: anomaly = %+v, want a wait on the named epics", status, anomaly)
			}
		}
		if found != 1 {
			t.Fatalf("%s: found %d conditions, want 1: %+v", status, found, observation.Anomalies)
		}
	}
}

// The factory health check says the landing the supervisor's rebuilder keeps
// unbuilt in the same line `yoyo status` does, and raises no condition for it.
func TestTheHealthCheckSaysTheLandingKeptUnbuilt(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	since := observedAt.Add(-12 * time.Minute)
	kept := &runstate.KeptLanding{Branch: "main", Landing: "9f8e7d6c5b4a3a2a", Since: since, Wait: runstate.BuildWaitsForTheNextDay,
		Why: "it waits until midnight, because today's moves onto a new build have held work back for 27 of 30 minutes"}
	services := &readmodel.Services{SupervisorRunning: true, Recorded: true, Record: runstate.Supervision{PID: 100, KeptLanding: kept,
		Children: []runstate.SupervisedChild{{Service: config.ServiceScheduler, State: runstate.ChildRunning, PID: 200}}}}
	observation := withStanding(observer, readmodel.Standing{Services: services}).Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	got := observation.KeptLanding
	if got == nil || got.Landing != kept.Landing || got.Wait != runstate.BuildWaitsForTheNextDay || !got.Since.Equal(since) {
		t.Fatalf("kept landing = %+v, want the landing kept until midnight", got)
	}
	if want := kept.Says(observedAt); got.Says != want {
		t.Errorf("says = %q, want %q, the line yoyo status says", got.Says, want)
	}
	for _, anomaly := range observation.Anomalies {
		if strings.Contains(anomaly.Says, "kept unbuilt") {
			t.Errorf("a kept landing was raised as a condition: %+v", anomaly)
		}
	}
}
