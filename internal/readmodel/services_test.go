package readmodel

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type fakeSupervision struct {
	running     bool
	recorded    runstate.Supervision
	found       bool
	failRunning error
	failLoad    error
}

func (f fakeSupervision) Running() (bool, error) { return f.running, f.failRunning }

func (f fakeSupervision) Load() (runstate.Supervision, bool, error) {
	return f.recorded, f.found, f.failLoad
}

// A part the supervisor has left down is down and not coming back on its own,
// so it is on the attention line with the supervisor's own reason, and the
// record is carried whole beside the lines for the surfaces that read it.
func TestADegradedServiceWaitsOnTheHarnessWithTheSupervisorsReason(t *testing.T) {
	t.Parallel()

	sources := quietSources()
	sources.Supervision = fakeSupervision{
		running: true,
		found:   true,
		recorded: runstate.Supervision{
			PID: 4242,
			Children: []runstate.SupervisedChild{
				{Service: config.ServiceSlack, State: runstate.ChildRunning, PID: 77},
				{Service: config.ServiceScheduler, State: runstate.ChildDegraded, Reason: "died 6 times within 2m0s of being started, most recently at 2026-09-19T12:03:00Z, so it is left down"},
			},
		},
	}
	standing := ReadStanding(context.Background(), sources)
	if standing.Services == nil || !standing.Services.SupervisorRunning || !standing.Services.Recorded || standing.Services.Record.PID != 4242 {
		t.Fatalf("Services = %+v, want the supervisor running and its record carried", standing.Services)
	}
	if len(standing.NeedsHuman) != 1 {
		t.Fatalf("NeedsHuman = %+v, want the one degraded child", standing.NeedsHuman)
	}
	if got := standing.NeedsHuman[0]; !strings.Contains(got.What(), "scheduler service is degraded") || !strings.Contains(got.What(), "died 6 times") || !strings.HasPrefix(got.Whose(), "the harness's") {
		t.Errorf("attention = %+v, want the child, the reason, and whose move it is", got)
	}
	rendered := standing.Render()
	if !strings.Contains(rendered, "Waiting on the harness (1):\n  the scheduler service is degraded: died 6 times") {
		t.Errorf("rendered:\n%s\nwant the degraded child on the attention line", rendered)
	}
}

// A running part is not attention, a product nothing has supervised says so
// rather than reporting parts down, and a reading with nothing wired says
// nothing at all.
func TestARunningServiceAndAnUnsupervisedProductWaitOnNobody(t *testing.T) {
	t.Parallel()

	sources := quietSources()
	sources.Supervision = fakeSupervision{running: true, found: true, recorded: runstate.Supervision{
		PID:      1,
		Children: []runstate.SupervisedChild{{Service: config.ServiceSlack, State: runstate.ChildRunning}},
	}}
	if standing := ReadStanding(context.Background(), sources); len(standing.NeedsHuman) != 0 {
		t.Errorf("a running service was reported as waiting on somebody: %+v", standing.NeedsHuman)
	}

	sources.Supervision = fakeSupervision{}
	standing := ReadStanding(context.Background(), sources)
	if standing.Services == nil || standing.Services.SupervisorRunning || standing.Services.Recorded || len(standing.NeedsHuman) != 0 {
		t.Errorf("an unsupervised product = %+v, %+v, want no supervisor, no record, and nothing waiting", standing.Services, standing.NeedsHuman)
	}

	sources.Supervision = nil
	if standing := ReadStanding(context.Background(), sources); standing.Services != nil {
		t.Errorf("Services = %+v with nothing wired, want nil", standing.Services)
	}
}

// A record that cannot be read is said on the line it would have been said on
// rather than read as every part running.
func TestAnUnreadableSupervisionRecordIsSaidRatherThanAssumedHealthy(t *testing.T) {
	t.Parallel()

	sources := quietSources()
	sources.Supervision = fakeSupervision{failLoad: errors.New("decode supervision record: unexpected EOF")}
	standing := ReadStanding(context.Background(), sources)
	if !strings.Contains(standing.ServicesProblem, "unexpected EOF") || !strings.Contains(standing.NeedsHumanProblem, "unexpected EOF") {
		t.Errorf("problems = %q / %q, want the unreadable record named on both", standing.ServicesProblem, standing.NeedsHumanProblem)
	}
}

// The services line says which build each part is on and when it last moved,
// beside what the binary on disk is, and where a deploy is moving a part.
func TestTheServicesLineSaysWhichBuildEachPartIsOnAndWhenItMoved(t *testing.T) {
	t.Parallel()

	moved := time.Date(2026, 9, 28, 16, 40, 0, 0, time.UTC)
	sources := quietSources()
	sources.Supervision = fakeSupervision{
		running: true,
		found:   true,
		recorded: runstate.Supervision{
			PID:      4242,
			Deployed: "3d3d367a1b2c4d5e",
			Children: []runstate.SupervisedChild{
				{Service: config.ServiceSlack, State: runstate.ChildRunning, PID: 77, Build: "3d3d367a1b2c4d5e", BuildSince: moved, Restarts: 1},
				{Service: config.ServiceScheduler, State: runstate.ChildRunning, PID: 78, Build: "1a2b3c4d5e6f7a8b", BuildSince: moved.Add(-time.Hour),
					Redeploy: "on build 1a2b3c4d5e6f, behind the deployed 3d3d367a1b2c; the watch restarts itself into it between runs"},
			},
		},
	}
	rendered := ReadStanding(context.Background(), sources).RenderServices()
	for _, want := range []string{
		"Services (supervisor running as pid 4242; the binary on disk is build 3d3d367a1b2c):\n",
		"  slack: running as pid 77, on build 3d3d367a1b2c since " + moved.Local().Format("2006-01-02 15:04 MST") + " (restarted into a deployed build once)\n",
		"  scheduler: running as pid 78, on build 1a2b3c4d5e6f since ",
		"; on build 1a2b3c4d5e6f, behind the deployed 3d3d367a1b2c; the watch restarts itself into it between runs\n",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered:\n%s\nwant it to contain %q", rendered, want)
		}
	}
}

// A product no supervisor has run for prints no services line at all.
func TestAnUnsupervisedProductPrintsNoServicesLine(t *testing.T) {
	t.Parallel()

	sources := quietSources()
	sources.Supervision = fakeSupervision{}
	if rendered := ReadStanding(context.Background(), sources).RenderServices(); rendered != "" {
		t.Errorf("rendered %q, want nothing for a product no supervisor has run for", rendered)
	}
}

type fakeConfigReaders struct {
	mismatches []runstate.ConfigMismatch
	running    []runstate.ConfigReader
	err        error
}

func (f fakeConfigReaders) Mismatches() ([]runstate.ConfigMismatch, error) {
	return f.mismatches, f.err
}

func (f fakeConfigReaders) Running() ([]runstate.ConfigReader, error) {
	return f.running, f.err
}

// A running part whose build cannot read the configuration is on the attention
// line naming the part, its build, and the key, as the harness's move — the
// dashboard as well as the watch, with what restarts each said beside it.
func TestAPartWhoseBuildCannotReadTheConfigurationIsNamed(t *testing.T) {
	t.Parallel()

	sources := quietSources()
	started := time.Date(2026, 9, 26, 23, 36, 0, 0, time.UTC)
	mismatches := []runstate.ConfigMismatch{
		{Service: "dashboard", PID: 4242, Build: "0364141b2c3d4e5f", ConfigPath: "/work/.yoyodyne/config.yaml", StartedAt: started, Keys: []string{"agents.developer.effort"}},
		{Service: "dashboard", PID: 4243, Build: "0364141b2c3d4e5f", ConfigPath: "/work/.yoyodyne/config.yaml", StartedAt: started, Keys: []string{"agents.developer.effort"}},
		{Service: "scheduler", PID: 4343, Build: "0364141b2c3d4e5f", ConfigPath: "/work/.yoyodyne/config.yaml", StartedAt: started, Keys: []string{"agents.developer.effort"}},
	}
	sources.ConfigReaders = fakeConfigReaders{mismatches: mismatches}
	standing := ReadStanding(context.Background(), sources)
	movers := map[string]Mover{}
	for _, entry := range standing.NeedsHuman {
		if entry.Kind == AttentionConfigMismatch {
			movers[entry.ID] = entry.Mover
			if !strings.Contains(entry.What(), "build 0364141b2c3d") || !strings.Contains(entry.What(), "agents.developer.effort") {
				t.Errorf("what = %q, want the build and the key", entry.What())
			}
		}
	}
	if len(movers) != len(mismatches) {
		t.Fatalf("movers = %v, want all three instances", movers)
	}
	for _, mismatch := range mismatches {
		if movers[mismatch.InstanceID()] != MoverHarness {
			t.Fatalf("movers = %v, want every instance to be the harness's", movers)
		}
	}
	rendered := standing.Render()
	if !strings.Contains(rendered, "the dashboard service, running build 0364141b2c3d") {
		t.Errorf("rendered:\n%s\nwant the dashboard named", rendered)
	}

	sources.ConfigReaders = fakeConfigReaders{err: errors.New("decode configuration reader record: unexpected EOF")}
	unread := ReadStanding(context.Background(), sources)
	if !strings.Contains(unread.NeedsHumanProblem, "unexpected EOF") {
		t.Errorf("NeedsHumanProblem = %q, want the unreadable record said", unread.NeedsHumanProblem)
	}
}

// More than one copy of a part running, and a copy on another build, are in the
// reading `yoyo status` draws from: each copy with its process, build, and
// start, and which is the supervisor's, said on the services line, on the
// attention line with whose move it is, and among the factory problems. A part
// with one copy is counted and raises nothing.
func TestMoreThanOneCopyAndACopyOnAnotherBuildAreInTheReadModel(t *testing.T) {
	t.Parallel()

	deployed := "3d3d367a1b2c4d5e"
	started := time.Date(2026, 10, 4, 17, 35, 0, 0, time.UTC)
	sources := quietSources()
	sources.Supervision = fakeSupervision{running: true, found: true, recorded: runstate.Supervision{
		PID:      4242,
		Deployed: deployed,
		Children: []runstate.SupervisedChild{
			{Service: config.ServiceSlack, State: runstate.ChildRunning, PID: 77, Build: deployed},
			{Service: config.ServiceDashboard, State: runstate.ChildNotYet},
			{Service: config.ServiceScheduler, State: runstate.ChildRunning, PID: 78, Build: deployed},
		},
	}}
	sources.ConfigReaders = fakeConfigReaders{running: []runstate.ConfigReader{
		{Service: "supervisor", PID: 4242, Build: deployed, StartedAt: started.Add(time.Hour)},
		{Service: "slack", PID: 77, Build: deployed, StartedAt: started.Add(time.Hour)},
		{Service: "slack", PID: 99, Build: "1a2b3c4d5e6f7a8b", StartedAt: started},
		{Service: "scheduler", PID: 78, Build: deployed, StartedAt: started.Add(time.Hour)},
		// Copies of a part the supervisor does not start are not its to count.
		{Service: "dashboard", PID: 80, Build: "1a2b3c4d5e6f7a8b", StartedAt: started},
		{Service: "dashboard", PID: 81, Build: deployed, StartedAt: started},
	}}
	standing := ReadStanding(context.Background(), sources)

	counts := map[string]int{}
	var slack ServiceCopies
	for _, copies := range standing.Services.Copies {
		counts[copies.Service] = copies.Count()
		if copies.Service == "slack" {
			slack = copies
		}
	}
	if want := map[string]int{"slack": 2, "scheduler": 1, "supervisor": 1}; !reflect.DeepEqual(counts, want) {
		t.Fatalf("copies counted = %v, want %v", counts, want)
	}
	if extra := slack.Extra(); len(extra) != 1 || extra[0].PID != 99 || !extra[0].Behind || extra[0].Build != "1a2b3c4d5e6f7a8b" || !extra[0].StartedAt.Equal(started) {
		t.Fatalf("slack's extra copies = %+v, want pid 99, on its other build, with its start", extra)
	}

	var raised []Attention
	for _, entry := range standing.NeedsHuman {
		if entry.Kind == AttentionServiceCopies {
			raised = append(raised, entry)
		}
	}
	if len(raised) != 1 || raised[0].ID != "slack" || raised[0].Mover != MoverDevelopmentManager {
		t.Fatalf("attention = %+v, want the slack service alone, the development manager's", raised)
	}
	if what := raised[0].What(); !strings.Contains(what, "the slack service has 2 copies running") || !strings.Contains(what, "pid 99 on build 1a2b3c4d5e6f, not the build on disk 3d3d367a1b2c, and which of the two is newer could not be told,") ||
		!strings.Contains(what, "started outside the supervisor") {
		t.Errorf("what = %q, want the count and the copy on its other build, never called old where nothing could tell", what)
	}
	inFactory := false
	for _, entry := range standing.FactoryProblems {
		inFactory = inFactory || (entry.Kind == AttentionServiceCopies && entry.ID == "slack")
	}
	if !inFactory {
		t.Errorf("factory problems = %+v, want the extra copy among them", standing.FactoryProblems)
	}
	rendered := standing.Render() + standing.RenderServices()
	for _, want := range []string{"Waiting on the development manager", "the slack service has 2 copies running, where one should run", "(started outside the supervisor, so it is left running; `kill 99` stops it)"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered:\n%s\nwant %q in it", rendered, want)
		}
	}
}

// A supervisor behind the binary on disk says so on its own line: which build
// it is on, since when it has been behind — the moment it first recorded
// itself behind, not when the binary was written, which every landing moves —
// by when it is to be on the newest build, and what it waits for before it
// moves. Past that limit the line says it is still on the older build and
// what holds it. One on the deployed build adds no such line.
func TestStatusSaysWhatTheSupervisorWaitsForBeforeItMovesAndSinceWhen(t *testing.T) {
	t.Parallel()
	written := time.Date(2026, 11, 11, 4, 24, 0, 0, time.UTC)
	behind := written.Add(-40 * time.Minute)
	record := runstate.Supervision{PID: 7045, Build: "d7993656aaaaaaaa", Deployed: "3ca5a10bbbbbbbbb", DeployedAt: written,
		BehindSince: behind, BehindBy: behind.Add(15 * time.Minute), TakeUpWait: "once the dashboard has settled",
		Children: []runstate.SupervisedChild{{Service: config.ServiceScheduler, State: runstate.ChildRunning, Build: "d7993656aaaaaaaa",
			RestartingInto: "3ca5a10bbbbbbbbb", Redeploy: "on build d7993656aaaa, behind the deployed 3ca5a10bbbbb; it restarts itself into it between runs"}}}
	within := Standing{ObservedAt: behind.Add(5 * time.Minute), Services: &Services{Recorded: true, SupervisorRunning: true, Record: record}}
	for _, want := range []string{
		"the binary on disk is build 3ca5a10bbbbb, written at " + localMoment(written),
		"supervisor: on build d7993656aaaa, behind the deployed 3ca5a10bbbbb since " + localMoment(behind) + ", to be on it by " + localMoment(behind.Add(15*time.Minute)) + "; it moves onto it once the dashboard has settled",
		"behind the deployed 3ca5a10bbbbb; it restarts itself into it between runs",
	} {
		if rendered := within.RenderServices(); !strings.Contains(rendered, want) {
			t.Errorf("services = %s\nwant %q in it", rendered, want)
		}
	}
	past := within
	past.ObservedAt = behind.Add(20 * time.Minute)
	want := "supervisor: the supervisor is still on the older build d7993656aaaa while the newest installed build is 3ca5a10bbbbb, behind since " + localMoment(behind) +
		", and it was to be on the newest build by " + localMoment(behind.Add(15*time.Minute)) + "; it moves onto it once the dashboard has settled"
	if rendered := past.RenderServices(); !strings.Contains(rendered, want) {
		t.Errorf("services = %s\nwant %q in it", rendered, want)
	}
	record.Build = record.Deployed
	if rendered := (Standing{Services: &Services{Recorded: true, SupervisorRunning: true, Record: record}}).RenderServices(); strings.Contains(rendered, "supervisor: on build") {
		t.Errorf("services = %s, want no line for a supervisor on the deployed build", rendered)
	}
}

// The scheduler held past its limit is said plainly: still on the older build,
// since when, by when it was to move, and what holds it; one within its limit
// is moving and is not overdue.
func TestTheSchedulerHeldPastItsLimitSaysWhatHoldsIt(t *testing.T) {
	t.Parallel()
	behind := time.Date(2026, 11, 27, 20, 18, 0, 0, time.UTC)
	held := "run run-7 (yoyodyne-9k1y.27) to finish make test, until 2026-11-27 12:05 AKST at the latest"
	services := &Services{Recorded: true, SupervisorRunning: true, Record: runstate.Supervision{PID: 1, Deployed: "ca6dac6eaaaaaaaa",
		Children: []runstate.SupervisedChild{{Service: config.ServiceScheduler, State: runstate.ChildRunning, Build: "74073639bbbbbbbb",
			MoveDue: behind, MoveBy: behind.Add(15 * time.Minute), MoveHeld: held}}}}
	if move, known := services.SchedulerMove(behind.Add(10 * time.Minute)); !known || !move.Waiting || move.Overdue {
		t.Fatalf("SchedulerMove() within its limit = %+v, %t; want it moving and not overdue", move, known)
	}
	move, known := services.SchedulerMove(behind.Add(time.Hour))
	if !known || !move.Overdue {
		t.Fatalf("SchedulerMove() past its limit = %+v, %t; want it overdue", move, known)
	}
	want := "the scheduler is still on the older build 74073639bbbb while the rest of the product is on the newest installed build ca6dac6eaaaa, behind since " +
		localMoment(behind) + ", and it was to be on the newest build by " + localMoment(behind.Add(15*time.Minute)) + "; held by " + held
	if said := move.Says(); said != want {
		t.Fatalf("Says() = %q\nwant %q", said, want)
	}
}

type fakeAtLogin struct {
	starts    bool
	turnedOff bool
	err       error
}

func (f fakeAtLogin) StartsAtLogin() (LoginStart, error) {
	return LoginStart{Starts: f.starts, TurnedOff: f.turnedOff, Label: "com.yoyodyne.supervisor.yoyodyne"}, f.err
}

// After a restart the status says when the supervisor last started and why,
// and whether anything starts it at login, so a product that stayed down is
// told from one that came back by itself.
func TestTheServicesLineSaysWhenTheSupervisorStartedWhyAndWhetherItStartsAtLogin(t *testing.T) {
	t.Parallel()

	started := time.Date(2026, 11, 12, 8, 10, 0, 0, time.UTC)
	why := "its launch agent com.yoyodyne.supervisor.yoyodyne started it when you logged in, after the machine started at 2026-11-12 00:09 PST"
	supervision := fakeSupervision{running: true, found: true, recorded: runstate.Supervision{PID: 4242, StartedAt: started, StartedBy: why}}

	sources := quietSources()
	sources.Supervision = supervision
	sources.AtLogin = fakeAtLogin{starts: true}
	standing := ReadStanding(context.Background(), sources)
	rendered := standing.RenderServices()
	for _, want := range []string{
		"  supervisor: started at " + started.Local().Format("2006-01-02 15:04 MST") + "; " + why + "\n",
		"  at login: the launch agent com.yoyodyne.supervisor.yoyodyne starts the supervisor when you log in",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered:\n%s\nwant it to contain %q", rendered, want)
		}
	}
	if standing.Services.AtLogin == nil || !standing.Services.AtLogin.Starts {
		t.Errorf("Services.AtLogin = %+v, want the launch agent carried for every surface", standing.Services.AtLogin)
	}

	sources.Supervision = fakeSupervision{found: true, recorded: runstate.Supervision{PID: 4242, StartedAt: started, ObservedAt: started}}
	sources.AtLogin = fakeAtLogin{}
	rendered = ReadStanding(context.Background(), sources).RenderServices()
	for _, want := range []string{
		"  supervisor: last started at " + started.Local().Format("2006-01-02 15:04 MST") + "\n",
		"  at login: nothing starts the supervisor when you log in, so after a restart of the machine the product stays down until `yoyo start`; `yoyo setup --launch-agent` installs",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered:\n%s\nwant it to contain %q", rendered, want)
		}
	}

	sources.AtLogin = fakeAtLogin{turnedOff: true}
	rendered = ReadStanding(context.Background(), sources).RenderServices()
	if want := "  at login: the launch agent com.yoyodyne.supervisor.yoyodyne is turned off on this machine (launchctl disable), so nothing starts the supervisor"; !strings.Contains(rendered, want) {
		t.Errorf("rendered:\n%s\nwant it to contain %q", rendered, want)
	}

	sources.AtLogin = fakeAtLogin{err: errors.New("permission denied")}
	standing = ReadStanding(context.Background(), sources)
	if !strings.Contains(standing.ServicesProblem, "whether the supervisor starts when you log in could not be read: permission denied") {
		t.Errorf("ServicesProblem = %q, want the unreadable launch agent named", standing.ServicesProblem)
	}
	if login := standing.Services.AtLogin; login == nil || login.LoginState() != LoginNotRead || login.Problem != "permission denied" {
		t.Errorf("Services.AtLogin = %+v, want the unreadable answer carried for every surface", login)
	}
	if rendered := standing.RenderServices(); strings.Contains(rendered, "  at login:") {
		t.Errorf("rendered:\n%s\nwant the unreadable answer said once, on the partial-read line", rendered)
	}
}

type fakeLaunchAgentRecord struct {
	record runstate.LaunchAgentRecord
	err    error
}

func (f fakeLaunchAgentRecord) Read() (runstate.LaunchAgentRecord, error) { return f.record, f.err }

// The `at login:` line says the supervisor's write once, for 24 hours after
// it, with where, when and why, and then goes back to the ordinary line; a
// decline, a temporary folder, a failed write, a file that keeps going missing,
// a supervisor about to write it, and a system with no launchd each say so in
// their own words.
func TestTheAtLoginLineSaysWhatTheSupervisorWroteAndWhyNothingStarts(t *testing.T) {
	t.Parallel()

	const label = "com.yoyodyne.supervisor.yoyodyne"
	const path = "/Users/me/Library/LaunchAgents/" + label + ".plist"
	wrote := time.Date(2026, 12, 25, 17, 14, 0, 0, time.UTC)
	write := &runstate.LaunchAgentKeeping{At: wrote, Outcome: runstate.LaunchAgentWrote, Reason: "missing", Path: path}
	stale := &runstate.LaunchAgentKeeping{At: wrote, Outcome: runstate.LaunchAgentWrote, Reason: "missing-program", Path: path, Previous: "the program /gone/yoyo"}
	failed := &runstate.LaunchAgentKeeping{At: wrote, Outcome: runstate.LaunchAgentFailed, Reason: "write-failed", Says: "the supervisor could not write the launch agent at " + path + ": permission denied"}
	limit := &runstate.LaunchAgentKeeping{At: wrote, Outcome: "skipped", Reason: "write-limit", Says: "the launch agent has been put back 3 times in the last 24 hours and keeps going missing or changing; something on this machine is removing it"}
	temporary := &runstate.LaunchAgentKeeping{At: wrote, Outcome: "skipped", Reason: "temporary-folder", Says: "the configuration /tmp/p/.yoyodyne/config.yaml is under the temporary folder /tmp"}
	moment := wrote.Local().Format("2006-01-02 15:04 MST")

	for _, tc := range []struct {
		name    string
		login   LoginStart
		record  runstate.LaunchAgentRecord
		running bool
		now     time.Time
		state   string
		says    string
	}{
		{name: "just written", login: LoginStart{Starts: true}, record: runstate.LaunchAgentRecord{Latest: write, LatestWrite: write}, now: wrote.Add(23 * time.Hour), state: LoginStarts,
			says: "the supervisor wrote the launch agent " + label + " at " + path + " at " + moment + ", because it was missing; the factory now starts when you log in"},
		{name: "stale replaced", login: LoginStart{Starts: true}, record: runstate.LaunchAgentRecord{Latest: stale, LatestWrite: stale}, now: wrote.Add(time.Hour), state: LoginStarts,
			says: "because it named a binary that no longer exists (it named the program /gone/yoyo); the factory now starts when you log in"},
		{name: "a day after the write", login: LoginStart{Starts: true}, record: runstate.LaunchAgentRecord{Latest: write, LatestWrite: write}, now: wrote.Add(24 * time.Hour), state: LoginStarts,
			says: "the launch agent " + label + " starts the supervisor when you log in, so a restart of the machine brings the product back by itself"},
		{name: "declined", record: runstate.LaunchAgentRecord{Decline: &runstate.LaunchAgentDecline{At: wrote, By: "yoyo setup"}}, running: true, now: wrote, state: LoginDeclined,
			says: "because a person declined the launch agent " + label + " in `yoyo setup` at " + moment + "; the supervisor does not install it either, and `yoyo setup --launch-agent` changes that"},
		{name: "failed", record: runstate.LaunchAgentRecord{Latest: failed, LatestFailure: failed}, running: true, now: wrote, state: LoginNothingStarts,
			says: "until `yoyo start`: the supervisor could not write the launch agent at " + path + ": permission denied"},
		{name: "keeps going missing", record: runstate.LaunchAgentRecord{Latest: limit}, running: true, now: wrote, state: LoginNothingStarts,
			says: "keeps going missing or changing; something on this machine is removing it"},
		{name: "temporary folder", record: runstate.LaunchAgentRecord{Latest: temporary}, running: true, now: wrote, state: LoginNothingStarts,
			says: "is under the temporary folder /tmp"},
		{name: "written at the next pass", record: runstate.LaunchAgentRecord{Latest: write, LatestWrite: write}, running: true, now: wrote, state: LoginNothingStarts,
			says: "nothing starts the supervisor when you log in yet; the supervisor writes the launch agent at its next maintenance pass"},
		{name: "no supervisor running", record: runstate.LaunchAgentRecord{}, now: wrote, state: LoginNothingStarts,
			says: "`yoyo setup --launch-agent` installs the launch agent that starts it"},
		{name: "another system", login: LoginStart{NoLaunchd: "linux"}, now: wrote, state: LoginNoLaunchd,
			says: "this system (linux) has no launchd, so nothing starts the supervisor when you log in"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			login := tc.login
			login.Label = label
			sources := quietSources()
			sources.Supervision = fakeSupervision{running: tc.running, found: true, recorded: runstate.Supervision{PID: 4242, StartedAt: wrote}}
			sources.AtLogin = fixedAtLogin{login}
			sources.LaunchAgent = fakeLaunchAgentRecord{record: tc.record}
			now := tc.now
			sources.Now = func() time.Time { return now }
			standing := ReadStanding(context.Background(), sources)
			got := standing.Services.AtLogin
			if got == nil || got.LoginState() != tc.state {
				t.Fatalf("AtLogin = %+v, want state %q", got, tc.state)
			}
			if rendered := standing.RenderServices(); strings.Count(rendered, "  at login: ") != 1 || !strings.Contains(rendered, tc.says) {
				t.Errorf("rendered:\n%s\nwant one at login line containing %q", rendered, tc.says)
			}
		})
	}

	// A record that cannot be read leaves the answer standing and says so.
	sources := quietSources()
	sources.Supervision = fakeSupervision{running: true, found: true}
	sources.AtLogin = fixedAtLogin{LoginStart{Starts: true, Label: label}}
	sources.LaunchAgent = fakeLaunchAgentRecord{err: errors.New("bad json")}
	standing := ReadStanding(context.Background(), sources)
	if !strings.Contains(standing.ServicesProblem, "the supervisor's record of keeping the launch agent written could not be read: bad json") || standing.Services.AtLogin.LoginState() != LoginStarts {
		t.Errorf("ServicesProblem = %q, AtLogin = %+v", standing.ServicesProblem, standing.Services.AtLogin)
	}
}

type fixedAtLogin struct{ login LoginStart }

func (f fixedAtLogin) StartsAtLogin() (LoginStart, error) { return f.login, nil }

// A landing the supervisor's rebuilder keeps unbuilt is one line under the
// services: which landing, since when and how long ago, and why. A record a
// stopped supervisor left says nothing of it, because nothing keeps it now.
func TestStatusSaysTheLandingKeptUnbuilt(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, 12, 25, 18, 2, 0, 0, time.UTC)
	record := runstate.Supervision{PID: 7045, Deployed: "3ca5a10bbbbbbbbb", KeptLanding: &runstate.KeptLanding{
		Branch: "main", Landing: "9f8e7d6c5b4a3a2a", Since: since, Wait: runstate.BuildWaitsForNoRun,
		Why: "it waits for a moment when no developer run is going, because 1 developer run is going and a move that stops one is allowed 20 minutes; today's moves onto a new build have held work back for 22 of 30 minutes"}}
	running := Standing{ObservedAt: since.Add(12 * time.Minute), Services: &Services{Recorded: true, SupervisorRunning: true, Record: record}}
	want := "  rebuild: the newest landing on main, 9f8e7d6c5b4a, is kept unbuilt since " + localMoment(since) + ", 12 minutes ago: it waits for a moment when no developer run is going"
	if rendered := running.RenderServices(); !strings.Contains(rendered, want) {
		t.Errorf("services = %s\nwant %q in it", rendered, want)
	}
	stopped := running
	stopped.Services = &Services{Recorded: true, Record: record}
	if rendered := stopped.RenderServices(); strings.Contains(rendered, "rebuild:") {
		t.Errorf("services = %s, want no kept landing from a stopped supervisor's record", rendered)
	}
	record.KeptLanding = nil
	if rendered := (Standing{Services: &Services{Recorded: true, SupervisorRunning: true, Record: record}}).RenderServices(); strings.Contains(rendered, "rebuild:") {
		t.Errorf("services = %s, want no line while nothing is kept", rendered)
	}
}
