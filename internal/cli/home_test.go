package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// onAMachineNobodyConfigured clears every variable that would choose a home,
// so the home is found the way a machine with nothing exported finds it, under
// a user home of the test's own.
func onAMachineNobodyConfigured(t *testing.T) string {
	t.Helper()
	user := t.TempDir()
	t.Setenv("HOME", user)
	for _, variable := range []string{"YOYODYNE_STATE_HOME", "XDG_STATE_HOME", "XDG_CONFIG_HOME", "YOYODYNE_CONFIG_HOME"} {
		t.Setenv(variable, "")
	}
	return user
}

// `yoyo home migrate` moves nothing while a run is in flight and says which, in
// one sentence; once nothing is, it moves the product's records and the machine
// file out of the earlier homes, says what it moved and what it left, binds the
// project, and the checkout's commands then run on the machine home, its marker
// following the state.
func TestHomeMigrateRefusesWhileARunIsInFlightAndThenMovesTheHome(t *testing.T) {
	// Not parallel: the home every command resolves is set for this process.
	user := onAMachineNobodyConfigured(t)
	project, configPath := stateRootProject(t)
	earlier, err := home.EarlierDefault(os.Getenv, os.UserHomeDir, runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(earlier, "products", "yoyodyne"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := runCLI(t, "reports", "--config", configPath); code != 0 {
		t.Fatalf("reports on the earlier home code = %d, stderr = %q", code, stderr)
	}
	machineFile := filepath.Join(user, ".config", "yoyodyne", home.MachineFileName)
	if err := os.MkdirAll(filepath.Dir(machineFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(machineFile, []byte("# nothing set here\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// The record of heavy check places as earlier builds kept it, at the top.
	now := time.Now().UTC()
	topLevel, err := json.Marshal(runstate.HeavyCheckRecord{SchemaVersion: runstate.HeavyCheckSchemaVersion, Permits: []runstate.HeavyCheckPermit{{
		ID: "permit-0123456789abcdef", Product: "yoyodyne", RunID: "run-earlier", Check: "make race", Command: "make race",
		Priority: domain.HeavyCheckOrdinary, State: runstate.HeavyCheckReleased, AskedAt: now, ReleasedAt: &now,
		Hold: "permit-0123456789abcdef.hold", HoldMark: "mark",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(earlier, runstate.HeavyCheckDirectory), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(earlier, runstate.HeavyCheckDirectory, "permits.json"), topLevel, 0o600); err != nil {
		t.Fatal(err)
	}

	runID := "run-" + strings.Repeat("0", 32)
	lease, held, err := runstate.TryLeasePath(filepath.Join(home.ProductDirectory(earlier, "yoyodyne"), "runs", runID+".lease"), "a run the test holds")
	if err != nil || !held {
		t.Fatalf("TryLeasePath() = %v, %v", held, err)
	}
	_, stderr, code := runCLI(t, "home", "migrate", "--config", configPath)
	if code == 0 || !strings.Contains(stderr, "moved nothing") || !strings.Contains(stderr, "run "+runID) || strings.Count(strings.TrimSpace(stderr), "\n") != 0 {
		t.Fatalf("migrate with a run in flight: code = %d, stderr = %q; want one sentence refusing and naming the run", code, stderr)
	}
	machineHome := filepath.Join(user, home.DirectoryName)
	if _, err := os.Stat(machineHome); !os.IsNotExist(err) || !home.EarlierLayout(earlier) {
		t.Fatalf("the refused migration moved something (machine home: %v)", err)
	}
	if err := lease.Release(); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runCLI(t, "home", "migrate", "--config", configPath)
	if code != 0 {
		t.Fatalf("migrate code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "stop any dashboard you started by hand") {
		t.Errorf("migrate did not say to stop a dashboard started by hand before it moved anything: stderr = %q", stderr)
	}
	if help, _, _ := runCLI(t, "home", "help"); !strings.Contains(help, "dashboard you started by hand") {
		t.Errorf("the migration's help does not say to stop a dashboard started by hand: %q", help)
	}
	for _, want := range []string{"moved the harness's state from " + earlier, "the records of yoyodyne", "the machine file", "left behind", "bound it to the repository"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("migrate said %q, want it to say %q", stdout, want)
		}
	}
	for _, target := range []string{home.ProductDirectory(machineHome, "yoyodyne"), filepath.Join(machineHome, home.MachineFileName), home.BindingPath(machineHome, "yoyodyne")} {
		if _, err := os.Stat(target); err != nil {
			t.Errorf("%s is not there after the migration: %v", target, err)
		}
	}
	if _, err := os.Stat(machineFile); !os.IsNotExist(err) {
		t.Errorf("the earlier machine file is still there (%v)", err)
	}
	// The record of heavy check places is the machine's, kept at the top of the
	// home under the architect's machine-home ruling, so it moves to the top of
	// the machine home whole.
	if moved, err := os.ReadFile(filepath.Join(machineHome, runstate.HeavyCheckDirectory, "permits.json")); err != nil || !strings.Contains(string(moved), "permit-0123456789abcdef") {
		t.Errorf("the record of heavy check places at the top of the machine home = %q, %v; want the earlier record there", moved, err)
	}
	if _, err := os.Stat(filepath.Join(earlier, runstate.HeavyCheckDirectory)); !os.IsNotExist(err) {
		t.Errorf("the record of heavy check places is still in the earlier home (%v)", err)
	}

	// The marker names the machine home as soon as the migration ends, so a
	// process resolving the emptied home, as an older build does, is refused.
	marker, err := runstate.ReadRootMarker(project)
	if err != nil || !home.SameDirectory(marker.Recorded, machineHome) {
		t.Fatalf("marker = %+v, %v; want it to name %s once the migration ends", marker, err, machineHome)
	}
	t.Setenv(home.StateHomeVariable, earlier)
	if _, stderr, code := runCLI(t, "reports", "--config", configPath); code == 0 || !strings.Contains(stderr, machineHome) {
		t.Fatalf("reports on the emptied home code = %d, stderr = %q; want it refused naming %s", code, stderr, machineHome)
	}
	t.Setenv(home.StateHomeVariable, "")
	if _, stderr, code := runCLI(t, "reports", "--config", configPath); code != 0 {
		t.Fatalf("reports after the migration code = %d, stderr = %q; want the marker to agree", code, stderr)
	}
	if stdout, _, code := runCLI(t, "project", "list", "--home"); code != 0 || strings.TrimSpace(stdout) != machineHome {
		t.Fatalf("project list --home = %q (%d), want %s", stdout, code, machineHome)
	}
}

// Until the migration moves it, the machine file earlier builds kept in
// ~/.config/yoyodyne is read where the machine home holds none, rather than the
// home it names going unread; one in the machine home wins once it is there.
func TestTheEarlierMachineFileIsReadUntilTheMigrationMovesIt(t *testing.T) {
	// Not parallel: the home every command resolves is set for this process.
	user := onAMachineNobodyConfigured(t)
	named := t.TempDir()
	earlierFile := filepath.Join(user, ".config", "yoyodyne", home.MachineFileName)
	if err := os.MkdirAll(filepath.Dir(earlierFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(earlierFile, []byte("state_root: "+named+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if stdout, stderr, code := runCLI(t, "project", "list", "--home"); code != 0 || strings.TrimSpace(stdout) != named {
		t.Fatalf("project list --home = %q (%d, %q), want the home the earlier machine file names, %s", stdout, code, stderr, named)
	}
	current := t.TempDir()
	if err := os.MkdirAll(filepath.Join(user, home.DirectoryName), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(user, home.DirectoryName, home.MachineFileName), []byte("state_root: "+current+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if stdout, _, code := runCLI(t, "project", "list", "--home"); code != 0 || strings.TrimSpace(stdout) != current {
		t.Fatalf("project list --home = %q (%d), want the machine home's file, %s", stdout, code, current)
	}
}

// `yoyo home migrate` refuses, before touching anything, while the
// supervisor's move is under way, naming it, or while the record of one cannot
// be read; a record in the phase ended refuses nothing. A move home-move.json shows was
// interrupted stops every other command in both homes, and the migration
// finishes it from the record, in the homes it began with.
func TestHomeMigrateRefusesDuringTheSupervisorsMoveAndFinishesAnInterruptedOne(t *testing.T) {
	// Not parallel: the home every command resolves is set for this process.
	user := onAMachineNobodyConfigured(t)
	_, configPath := stateRootProject(t)
	earlier, err := home.EarlierDefault(os.Getenv, os.UserHomeDir, runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(earlier, "products", "yoyodyne"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := runCLI(t, "reports", "--config", configPath); code != 0 {
		t.Fatalf("reports on the earlier home code = %d, stderr = %q", code, stderr)
	}
	machineHome := filepath.Join(user, home.DirectoryName)

	moving := filepath.Join(earlier, home.MovingFileName)
	store, err := runstate.NewMovingStore(earlier)
	if err != nil {
		t.Fatal(err)
	}
	supervisor := runstate.MovingSupervisor{ProductID: "yoyodyne", Process: 4242}
	if _, wrote, err := store.Write(context.Background(), runstate.MovingAbsentOrEnded(), func(current runstate.Moving, _ bool) runstate.Moving {
		current.Phase, current.CreatedBy = runstate.MovingDraining, supervisor
		current.CreatedAt, current.DrainLimit = time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC), 2*time.Hour
		return current
	}); err != nil || !wrote {
		t.Fatalf("begin the supervisor's move: %v, %v", wrote, err)
	}
	if _, stderr, code := runCLI(t, "home", "migrate", "--config", configPath); code == 0 || !strings.Contains(stderr, "moved nothing") || !strings.Contains(stderr, moving) {
		t.Fatalf("migrate during the supervisor's move: code = %d, stderr = %q; want it refused naming %s", code, stderr, moving)
	}
	if _, err := os.Stat(machineHome); !os.IsNotExist(err) || !home.EarlierLayout(earlier) {
		t.Fatalf("the refused migration moved something (machine home: %v)", err)
	}
	draining, err := os.ReadFile(moving)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(moving, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := runCLI(t, "home", "migrate", "--config", configPath); code == 0 || !strings.Contains(stderr, "moved nothing") || !strings.Contains(stderr, "could not be read") {
		t.Fatalf("migrate with an unreadable moving.json: code = %d, stderr = %q; want it refused with the reason", code, stderr)
	}
	if err := os.WriteFile(moving, draining, 0o600); err != nil {
		t.Fatal(err)
	}
	// The attempt gives up. Its record is kept, and from here on refuses nothing.
	if _, wrote, err := store.Write(context.Background(), runstate.MovingStillCarriedBy(supervisor), func(current runstate.Moving, _ bool) runstate.Moving {
		current.Phase = runstate.MovingEnded
		return current
	}); err != nil || !wrote {
		t.Fatalf("end the supervisor's move: %v, %v", wrote, err)
	}

	steps := home.CarryOutOptions{MigrateOptions: home.MigrateOptions{From: earlier, To: machineHome}}
	for _, step := range home.MoveSteps[:2] {
		if _, err := home.CarryOutStep(steps, step); err != nil {
			t.Fatalf("CarryOutStep(%q) = %v", step, err)
		}
	}
	if _, stderr, code := runCLI(t, "reports", "--config", configPath); code == 0 || !strings.Contains(stderr, "is being moved") {
		t.Fatalf("reports during an interrupted move code = %d, stderr = %q; want it to do nothing and say why", code, stderr)
	}
	stdout, stderr, code := runCLI(t, "home", "migrate", "--config", configPath)
	if code != 0 || !strings.Contains(stderr, "finishing the move") {
		t.Fatalf("migrate of an interrupted move code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	if strings.Contains(stdout, "moving.") {
		t.Fatalf("migrate said the record of the supervisor's move or its lock is the operator's: %q", stdout)
	}
	if _, found, err := home.ReadMoveRecord(machineHome); found || err != nil {
		t.Fatalf("home-move.json after the move was finished: found %v, %v", found, err)
	}
	if movedTo, ok := home.MovedTo(earlier); !ok || !home.SameDirectory(movedTo, machineHome) {
		t.Fatalf("the earlier home's marker names %q, %v; want %s", movedTo, ok, machineHome)
	}
	if _, stderr, code := runCLI(t, "reports", "--config", configPath); code != 0 {
		t.Fatalf("reports after the move code = %d, stderr = %q", code, stderr)
	}
}
