package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/launchd"
	"github.com/mason-bryant/yoyodyne/internal/maintain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestTheProductWiresMaintenanceFindingsIntoTheConfiguredFactoryFlowPass(t *testing.T) {
	t.Parallel()
	resolved, err := config.LoadResolved(writeConfig(t, validConfig))
	if err != nil {
		t.Fatal(err)
	}
	resolved.Config.Services.Maintenance.Enabled = true
	resolved.Config.Agents["factory-watch"] = config.AgentConfig{Role: domain.RoleProgramManager, Lane: "factory-flow", Triggers: config.Triggers{Every: config.Duration(time.Hour)}}
	root := t.TempDir()
	p := &product{resolved: resolved, stateRoot: root, program: "/opt/yoyo/bin/yoyo"}
	_, maintenance, err := p.residents(nil, nil)
	if err != nil || maintenance == nil || maintenance.RecordFailures == nil {
		t.Fatalf("maintenance = %+v, %v", maintenance, err)
	}
	store, _ := runstate.NewStore(root, resolved.Config.Product.ID)
	start := time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		at := start.Add(time.Duration(i) * 10 * time.Minute)
		if err := store.Sweeps().Append(runstate.Sweep{Task: config.MaintenanceTaskName, StartedAt: at, EndedAt: at.Add(time.Minute), Steps: []runstate.SweepStep{{Name: "reconcile", Outcome: runstate.StepFailed, Detail: "state refused"}}, Problem: "state refused"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := maintenance.RecordFailures(context.Background()); err != nil {
		t.Fatal(err)
	}
	reports, _ := runstate.NewReportStore(root, resolved.Config.Product.ID)
	filed, err := reports.List()
	if err != nil || len(filed) != 1 {
		t.Fatalf("filed = %+v, %v", filed, err)
	}
	trigger := recurringTrigger(components{config: resolved.Config, store: store, reports: reports, stateRoot: root}, "", io.Discard).(*orchestrator.Trigger)
	message := trigger.PassFailures(domain.RoleProgramManager, "factory-watch")
	if !strings.Contains(message, filed[0].ID) || !strings.Contains(message, "factory-flow program manager factory-watch") {
		t.Fatalf("factory-flow message = %q", message)
	}
	if other := trigger.PassFailures(domain.RoleProgramManager, "other-watch"); other != "" {
		t.Fatalf("another lane received %q", other)
	}
	if message := trigger.PassFailures(domain.RoleDevelopmentManager, ""); !strings.Contains(message, filed[0].ID) {
		t.Fatalf("resolving manager received %q", message)
	}
}

// The trim of the shared build cache is the supervisor's whether or not the
// maintenance pass is on, is held to the configured limit, and is left to the
// pass only where that runs at least hourly.
func TestTheProductWiresTheBuildCacheTrim(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		enabled bool
		every   time.Duration
		inPass  bool
	}{{true, 10 * time.Minute, true}, {true, 2 * time.Hour, false}, {false, 10 * time.Minute, false}} {
		resolved, err := config.LoadResolved(writeConfig(t, validConfig))
		if err != nil {
			t.Fatal(err)
		}
		resolved.Config.Services.Maintenance.Enabled = test.enabled
		resolved.Config.Services.Maintenance.Every = config.Duration(test.every)
		resolved.Config.Execution.BuildCacheLimitGiB = 7
		p := &product{resolved: resolved, stateRoot: t.TempDir(), program: "/opt/yoyo/bin/yoyo"}
		residents, pass, err := p.residents(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		var trim *maintain.BuildCache
		for _, resident := range residents {
			if found, ok := resident.(*maintain.BuildCache); ok {
				trim = found
			}
		}
		if trim == nil || trim.Limit != 7<<30 || trim.InPass != test.inPass {
			t.Fatalf("%+v: trim = %+v", test, trim)
		}
		if test.enabled && pass.BuildCache != trim {
			t.Fatalf("%+v: the pass takes another trim than the supervisor's", test)
		}
	}
}

// The maintenance pass records what the factory holds of the disk, walking the
// run checkouts, the scratch folders and the run temporary folders.
func TestTheProductWiresTheDiskMeasurement(t *testing.T) {
	t.Parallel()
	resolved, err := config.LoadResolved(writeConfig(t, validConfig))
	if err != nil {
		t.Fatal(err)
	}
	resolved.Config.Services.Maintenance.Enabled = true
	resolved.Config.Services.Maintenance.Every = config.Duration(10 * time.Minute)
	stateRoot := t.TempDir()
	p := &product{resolved: resolved, stateRoot: stateRoot, program: "/opt/yoyo/bin/yoyo"}
	_, pass, err := p.residents(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if pass.Disk == nil {
		t.Fatal("the pass has no record of what the factory holds of the disk")
	}
	var names []string
	for _, folder := range pass.DiskFolders {
		names = append(names, folder.Name)
		if folder.Path == "" {
			t.Fatalf("%s names no folder", folder.Name)
		}
	}
	if strings.Join(names, ", ") != "run checkouts, scratch folders, run temporary folders" {
		t.Fatalf("folders = %v", names)
	}
	if pass.DiskFolders[1].Path != filepath.Join(stateRoot, "scratch") {
		t.Fatalf("scratch folders = %s", pass.DiskFolders[1].Path)
	}
}

// The pass keeps the product's launch agent as setup writes it: the
// supervisor's own binary, this configuration, the project directory and the
// supervisor log. A product a test assembled on macOS with no agent keeps
// none; off macOS the step is wired and says nothing starts at login there.
func TestTheProductWiresTheLaunchAgentStep(t *testing.T) {
	t.Parallel()
	resolved, err := config.LoadResolved(writeConfig(t, validConfig))
	if err != nil {
		t.Fatal(err)
	}
	resolved.Config.Services.Maintenance.Enabled = true
	resolved.Config.Services.Maintenance.Every = config.Duration(10 * time.Minute)
	stateRoot := t.TempDir()
	store, err := runstate.NewSupervisionStore(stateRoot, resolved.Config.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	agent := launchd.AgentFor(resolved.Config.Product.ID, launchd.Controller{UserHomeDir: func() (string, error) { return home, nil }})
	p := &product{resolved: resolved, stateRoot: stateRoot, store: store, program: "/opt/yoyo/bin/yoyo", goos: "darwin", agent: agent}
	_, pass, err := p.residents(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	keeper := pass.LaunchAgent
	if keeper == nil || keeper.Agent != agent || keeper.Records == nil || !keeper.ServicesOn || keeper.Config != resolved.Path {
		t.Fatalf("the launch agent step is wired as %+v", keeper)
	}
	logRoot, logPath := store.SupervisorLog()
	wanted := keeper.Wanted
	if wanted.Label != agent.Label || wanted.Program != "/opt/yoyo/bin/yoyo" || strings.Join(wanted.Args, " ") != "start --foreground --config "+resolved.Path ||
		wanted.WorkingDirectory != config.ProjectDirectory(resolved.Path) || wanted.Log != filepath.Join(logRoot, filepath.FromSlash(logPath)) {
		t.Fatalf("the wanted agent is %+v", wanted)
	}

	p.agent = nil
	if _, pass, err = p.residents(nil, nil); err != nil || pass.LaunchAgent != nil {
		t.Fatalf("a macOS product with no agent keeps %+v, %v", pass.LaunchAgent, err)
	}
	p.goos = "linux"
	if _, pass, err = p.residents(nil, nil); err != nil || pass.LaunchAgent == nil || pass.LaunchAgent.GOOS != "linux" {
		t.Fatalf("a Linux product keeps %+v, %v", pass.LaunchAgent, err)
	}
}

// startsNoWork is each resident of the supervisor that starts no work, with what
// it does instead, so it goes on while the state is being moved to the new home.
var startsNoWork = map[string]string{
	"*supervise.Rebuilder":     "builds the product's own binary",
	"*supervise.TrackerServer": "keeps the tracker's server up, which what is still running needs",
	"*maintain.BuildCache":     "holds the shared build cache to its size",
}

// Every schedule of the supervisor that starts work reads the record of the
// move at the top of the home. It is asked of every resident the supervisor is
// given, by its Moving field, so one added later that neither reads the record
// nor is listed above as starting no work fails here.
func TestTheSupervisorsSchedulesReadTheRecordOfTheMove(t *testing.T) {
	t.Parallel()
	resolved, err := config.LoadResolved(writeConfig(t, validConfig))
	if err != nil {
		t.Fatal(err)
	}
	resolved.Config.Services.Maintenance.Enabled = true
	resolved.Config.Approvals.Publishing = domain.ApprovalAutomatic
	resolved.Config.MainChecks = []string{"make race"}
	p := &product{resolved: resolved, stateRoot: t.TempDir(), program: "/opt/yoyo/bin/yoyo", runner: execution.OSProcessRunner{}}
	residents, _, err := p.residents(nil, func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	reads := map[string]bool{}
	for _, resident := range residents {
		kind := fmt.Sprintf("%T", resident)
		if startsNoWork[kind] != "" {
			continue
		}
		moving := reflect.ValueOf(resident).Elem().FieldByName("Moving")
		if !moving.IsValid() || moving.IsNil() {
			t.Errorf("the supervisor's %s (%s) does not read the record of the move before it starts anything", resident.Name(), kind)
			continue
		}
		reads[kind] = true
	}
	for _, kind := range []string{"*maintain.Pass", "*forgecheck.Check", "*watchdog.FactoryWatch", "*maincheck.Check", "*doccheck.Watch", "*doccheck.PassWatch"} {
		if !reads[kind] {
			t.Errorf("the supervisor was given no %s reading the record; it was given %v", kind, reads)
		}
	}
}

// A document upkeep pass already going when the move begins may reach its weekly
// header landing after it has. No run is started then: the landing waits, and a
// record that cannot be read is said.
func TestTheWeeklyHeaderLandingWaitsForTheMove(t *testing.T) {
	t.Parallel()
	moving, err := runstate.NewMovingStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, wrote, err := moving.Write(context.Background(), runstate.MovingAbsentOrEnded(), func(runstate.Moving, bool) runstate.Moving {
		return runstate.Moving{Phase: runstate.MovingDraining, CreatedBy: runstate.MovingSupervisor{ProductID: "calc", Process: 42}, CreatedAt: time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC), DrainLimit: 2 * time.Hour}
	}); err != nil || !wrote {
		t.Fatalf("Write() = %t, %v", wrote, err)
	}
	// The pipeline here is empty, and refuses any landing it is handed.
	lander := headerLander{moving: moving}
	if _, started, err := lander.LandDocumentHeaders(context.Background(), runstate.HeaderLanding{}); started || err != nil {
		t.Fatalf("a landing during the move = %t, %v; want one that waits", started, err)
	}
	if err := os.WriteFile(moving.Path(), []byte("not a record"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, started, err := lander.LandDocumentHeaders(context.Background(), runstate.HeaderLanding{}); started || err == nil || !strings.Contains(err.Error(), "record of the move") {
		t.Fatalf("a landing over an unreadable record = %t, %v; want it not started, saying why", started, err)
	}
}
