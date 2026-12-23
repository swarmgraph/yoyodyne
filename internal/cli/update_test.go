package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/supervise"
)

// The director reads a factory's `yoyo update --json` by its own copies of the
// states, because it imports nothing that reads a factory's records; they are
// held to the factory's here.
func TestDirectorUpdateReadsTheStatesTheFactoryAnswersWith(t *testing.T) {
	for read, factory := range map[string]supervise.MoveState{
		director.MovedOnNewest: supervise.MoveOnNewest,
		director.MovedMoving:   supervise.MoveUnderway,
		director.MovedRefused:  supervise.MoveRefused,
		director.MovedCannot:   supervise.MoveCannot,
	} {
		if read != string(factory) {
			t.Fatalf("the director reads %q where the factory answers %q", read, factory)
		}
	}
}

// `yoyo update` reads the supervisor's record and its lease, and says where
// the move stands; it records nothing.
func TestUpdateSaysWhereTheProductsMoveStandsFromTheSupervisorsRecord(t *testing.T) {
	resolved, err := config.LoadResolved(writeConfig(t, validConfig))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	store, err := runstate.NewSupervisionStore(root, resolved.Config.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	p := &product{resolved: resolved, stateRoot: root, store: store}
	now := time.Date(2026, 12, 22, 17, 0, 0, 0, time.UTC)
	got, err := p.update(now)
	if err != nil || got.State != supervise.MoveCannot || !strings.Contains(got.Says, "not running") {
		t.Fatalf("update with no supervisor = %+v, %v; want cannot move, because it is not running", got, err)
	}
	lease, held, err := store.Lease()
	if err != nil || !held {
		t.Fatalf("lease = %v, %v", held, err)
	}
	defer lease.Release()
	if err := store.Save(runstate.Supervision{
		SchemaVersion: runstate.SupervisionSchemaVersion, ProductID: resolved.Config.Product.ID, PID: os.Getpid(),
		Build: "aaaaaaaaaaaaaaaa", Deployed: "bbbbbbbbbbbbbbbb", TakeUpWait: runstate.TakeUpWaitRelease + "2026-12-22 08:40 PST has finished",
		StartedAt: now, ObservedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadDir(root)
	got, err = p.update(now)
	if err != nil || got.State != supervise.MoveRefused || got.Newest != "bbbbbbbbbbbbbbbb" {
		t.Fatalf("update while a release is cut = %+v, %v; want refused", got, err)
	}
	after, _ := os.ReadDir(root)
	if len(before) != len(after) {
		t.Fatalf("update wrote into the state directory: %d entries before, %d after", len(before), len(after))
	}
}

// A binary is taken as a build the supervisor has not read yet only where it
// was written after the supervisor's last reading and within the last minute;
// anything else leaves the record's reading standing.
func TestUnreadBuildIgnoresABinaryTheSupervisorIsNotWatching(t *testing.T) {
	path := filepath.Join(t.TempDir(), "yoyo")
	if err := os.WriteFile(path, []byte("not a binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	written := time.Now()
	recorded := runstate.Supervision{Deployed: "bbbb", DeployedAt: written.Add(-time.Hour)}
	if got := unreadBuild(filepath.Join(t.TempDir(), "missing"), recorded, written); got != "" {
		t.Fatalf("a missing binary read as build %q", got)
	}
	if got := unreadBuild(path, recorded, written.Add(2*supervise.UnreadAfter)); got != "" {
		t.Fatalf("a binary written long ago read as unread build %q", got)
	}
	recorded.DeployedAt = written.Add(time.Hour)
	if got := unreadBuild(path, recorded, written); got != "" {
		t.Fatalf("a binary older than the supervisor's reading read as unread build %q", got)
	}
	if got := unreadBuild(path, runstate.Supervision{}, written); got != "" {
		t.Fatalf("a file with no build in it read as build %q", got)
	}
}

// `yoyo director update` asks each factory through its own `yoyo update
// --json`, prints each answer as it comes and where each ended, and exits
// non-zero while any factory is not on its newest build.
func TestDirectorUpdateShowsEachFactorysMoveAndTheRefusal(t *testing.T) {
	home := t.TempDir()
	withDirectorReader(t, func(_ context.Context, _ string, args []string, _ string, _ time.Duration) ([]byte, error) {
		if args[0] == "project" {
			return []byte(`{"home":` + strconvQuote(home) + `,"projects":[{"id":"calc","configuration":"/repos/calc/config.yaml"},{"id":"shop","configuration":"/repos/shop/config.yaml"}]}`), nil
		}
		if strings.Join(args[:2], " ") != "update --json" {
			return nil, errors.New("asked something other than `yoyo update --json`: " + strings.Join(args, " "))
		}
		if args[len(args)-1] == "/repos/shop/config.yaml" {
			return []byte(`{"product":"shop","state":"refused","says":"not moving while a release is being cut"}`), errors.New("it exited with status 1")
		}
		return []byte(`{"product":"calc","state":"on_newest","says":"every part is on the newest installed build bbbbbbbbbbbb"}`), nil
	})
	previous := directorSleep
	directorSleep = func(context.Context, time.Duration) bool { return true }
	t.Cleanup(func() { directorSleep = previous })

	stdout, stderr, code := runCLI(t, "director", "update")
	if code != 1 {
		t.Fatalf("director update = %d, want 1 with a factory refusing; stderr %q", code, stderr)
	}
	for _, want := range []string{"calc: On the newest build: every part", "shop: Refused: not moving while a release is being cut", "\nshop: Refused\n", "it stopped no process and built or installed nothing"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("director update lacks %q:\n%s", want, stdout)
		}
	}
	stdout, stderr, code = runCLI(t, "director", "update", "--json")
	if code != 1 {
		t.Fatalf("director update --json = %d; stderr %q", code, stderr)
	}
	var report director.UpdateReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("decode: %v (%q)", err, stdout)
	}
	if len(report.Factories) != 2 || report.Factories[0].State != director.MovedOnNewest || report.Factories[1].State != director.MovedRefused {
		t.Fatalf("director update --json = %+v", report)
	}
	if !strings.Contains(stderr, "shop: Refused") {
		t.Fatalf("director update --json put no progress on standard error: %q", stderr)
	}
}
