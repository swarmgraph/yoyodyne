package supervise

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// fakeCheckout answers the Git questions the rebuilder asks about a checkout
// whose branch stands at tip, and records every build it is asked for.
type fakeCheckout struct {
	branch   string
	tip      string
	changed  string
	dirty    string
	fail     bool
	builds   []execution.Command
	commands []string
}

func (f *fakeCheckout) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	joined := strings.Join(append([]string{command.Name}, command.Args...), " ")
	f.commands = append(f.commands, joined)
	succeeded := func(stdout string) (execution.ProcessResult, error) {
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: stdout}, nil
	}
	switch {
	case command.Name == "make":
		f.builds = append(f.builds, command)
		if f.fail {
			return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 2, Stderr: "internal/cli/x.go:1: syntax error"}, nil
		}
		return succeeded("")
	case strings.Contains(joined, "symbolic-ref"):
		if f.branch == "" {
			return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1}, nil
		}
		return succeeded(f.branch + "\n")
	case strings.Contains(joined, "rev-parse"):
		return succeeded(f.tip + "\n")
	case strings.Contains(joined, " diff "):
		return succeeded(f.changed)
	case strings.Contains(joined, " status "):
		return succeeded(f.dirty)
	}
	return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1}, nil
}

func newRebuilder(t *testing.T, checkout *fakeCheckout, built *string) *Rebuilder {
	t.Helper()
	return &Rebuilder{
		Checkout:  "/src/yoyodyne",
		Binary:    "/src/yoyodyne/bin/yoyo",
		Runner:    checkout,
		Every:     time.Minute,
		BuiltFrom: func(string) (string, error) { return *built, nil },
		Log:       t.Logf,
	}
}

// A landing that touched what the binary is made of is built, once, into the
// binary the product runs from; the same tip is not built again; and the next
// landing is.
func TestTheSupervisorRebuildsTheBinaryWhenTheBranchLands(t *testing.T) {
	t.Parallel()

	built := "aaaa"
	checkout := &fakeCheckout{branch: "main", tip: "aaaa"}
	rebuilder := newRebuilder(t, checkout, &built)
	start := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)

	rebuilder.Look(context.Background(), start)
	if len(checkout.builds) != 0 {
		t.Fatalf("built %d times with the binary at the tip, want none", len(checkout.builds))
	}

	checkout.tip = "bbbb"
	checkout.changed = "internal/cli/product.go\n"
	rebuilder.Look(context.Background(), start.Add(30*time.Second))
	if len(checkout.builds) != 0 {
		t.Fatal("built before its own interval had passed")
	}
	rebuilder.Look(context.Background(), start.Add(time.Minute))
	if len(checkout.builds) != 1 {
		t.Fatalf("built %d times after a landing, want once", len(checkout.builds))
	}
	build := checkout.builds[0]
	if build.Dir != "/src/yoyodyne" || strings.Join(build.Args, " ") != "build BINARY=/src/yoyodyne/bin/yoyo" {
		t.Errorf("build = make %v in %s, want make build into the product's binary in the checkout", build.Args, build.Dir)
	}

	// The build would have stamped the binary; this one did not, and the tip it
	// was made for is still not built again.
	rebuilder.Look(context.Background(), start.Add(2*time.Minute))
	if len(checkout.builds) != 1 {
		t.Fatalf("built %d times over one tip, want once", len(checkout.builds))
	}

	checkout.tip = "cccc"
	rebuilder.Look(context.Background(), start.Add(3*time.Minute))
	if len(checkout.builds) != 2 {
		t.Fatalf("built %d times after a second landing, want twice", len(checkout.builds))
	}
}

// A landing that touched nothing the binary is made of builds nothing, and a
// checkout with uncommitted changes to what it is made of is not built over.
func TestALandingOfNothingTheBinaryIsMadeOfAndADirtyCheckoutBuildNothing(t *testing.T) {
	t.Parallel()

	built := "aaaa"
	checkout := &fakeCheckout{branch: "main", tip: "bbbb", changed: ""}
	rebuilder := newRebuilder(t, checkout, &built)
	now := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)
	rebuilder.Look(context.Background(), now)
	if len(checkout.builds) != 0 {
		t.Fatal("built for a landing that touched only what the binary is not made of")
	}

	checkout.tip = "cccc"
	checkout.changed = "internal/supervise/rebuild.go\n"
	checkout.dirty = " M internal/cli/doctor.go\n"
	rebuilder.Look(context.Background(), now.Add(time.Minute))
	if len(checkout.builds) != 0 {
		t.Fatal("built over uncommitted changes to what the binary is made of")
	}
	checkout.dirty = ""
	rebuilder.Look(context.Background(), now.Add(2*time.Minute))
	if len(checkout.builds) != 1 {
		t.Fatalf("built %d times once the checkout was clean, want once", len(checkout.builds))
	}
}

// A checkout on no branch has no landing checked out, and builds nothing.
func TestACheckoutOnNoBranchBuildsNothing(t *testing.T) {
	t.Parallel()

	built := "aaaa"
	checkout := &fakeCheckout{tip: "bbbb", changed: "cmd/yoyo/main.go\n"}
	newRebuilder(t, checkout, &built).Look(context.Background(), time.Now())
	if len(checkout.builds) != 0 {
		t.Fatal("built a detached checkout")
	}
}

// The supervisor carries the rebuild on its own tick, beside its children.
func TestTheSupervisorHostsTheRebuildOnItsTick(t *testing.T) {
	t.Parallel()

	built := "aaaa"
	checkout := &fakeCheckout{branch: "main", tip: "bbbb", changed: "go.mod\n"}
	clock := &clock{now: time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)}
	supervisor := newSupervisor(t, newStore(t), clock, &fakeChild{name: config.ServiceScheduler})
	supervisor.Residents = []Resident{newRebuilder(t, checkout, &built)}
	supervisor.Tick(context.Background())
	if len(checkout.builds) != 1 {
		t.Fatalf("a tick built %d times over a landing, want once", len(checkout.builds))
	}
}

// The rebuild is the duty of a product whose binary is built from its own
// checkout, and of nothing else.
func TestARebuilderIsMadeOnlyForABinaryBuiltFromItsCheckout(t *testing.T) {
	t.Parallel()

	checkout := t.TempDir()
	runner := &fakeCheckout{}
	if _, ok := NewRebuilder(checkout, filepath.Join(checkout, "bin", "yoyo"), runner, nil, nil); ok {
		t.Error("a rebuilder was made for a checkout that is not the harness's source")
	}
	if err := os.MkdirAll(filepath.Join(checkout, "cmd", "yoyo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(checkout, "Makefile"), []byte("build:\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := NewRebuilder(checkout, "/usr/local/bin/yoyo", runner, nil, nil); ok {
		t.Error("a rebuilder was made for a binary installed outside the checkout")
	}
	if _, ok := NewRebuilder(checkout, filepath.Join(checkout, "bin", "yoyo"), runner, nil, nil); !ok {
		t.Error("no rebuilder was made for the harness's own binary in its own checkout")
	}
}

// A build that fails is said, and not tried again until the branch moves.
func TestAFailedBuildIsNotRetriedUntilTheBranchMoves(t *testing.T) {
	t.Parallel()

	built := "aaaa"
	checkout := &fakeCheckout{branch: "main", tip: "bbbb", changed: "internal/x.go\n", fail: true}
	var said []string
	rebuilder := newRebuilder(t, checkout, &built)
	rebuilder.Log = func(format string, args ...any) { said = append(said, strings.TrimSpace(format)) }
	now := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)
	rebuilder.Look(context.Background(), now)
	rebuilder.Look(context.Background(), now.Add(time.Minute))
	if len(checkout.builds) != 1 {
		t.Fatalf("built %d times over one failing tip, want once", len(checkout.builds))
	}
	if len(said) == 0 {
		t.Fatal("a failed build said nothing")
	}
}

// fixedDay is a day the rebuilder reads: the runs counted against the slots
// and the day's held time, as the test sets them.
func fixedDay(counted *int, held *time.Duration) func(time.Time) (runstate.BuildMoveDay, error) {
	return func(time.Time) (runstate.BuildMoveDay, error) {
		return runstate.BuildMoveDay{Counted: *counted, Held: *held}, nil
	}
}

// A landing touching the code while no developer run is counted is built at
// the first check after it lands.
func TestALandingIsBuiltAtOnceWhenNoRunIsCounted(t *testing.T) {
	t.Parallel()

	built := "aaaa"
	checkout := &fakeCheckout{branch: "main", tip: "bbbb", changed: "internal/cli/product.go\n"}
	counted, held := 0, 20*time.Minute
	rebuilder := newRebuilder(t, checkout, &built)
	rebuilder.Day = fixedDay(&counted, &held)
	rebuilder.Look(context.Background(), time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC))
	if len(checkout.builds) != 1 {
		t.Fatalf("built %d times with no run counted and 20 minutes held, want once", len(checkout.builds))
	}
}

// A landing while a run is counted is built at the next check when the day
// has held nothing, and kept while it has held 12 minutes, until no run is
// counted.
func TestALandingWhileARunIsCountedIsBuiltOnlyWhileTheDayHasRoom(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	built := "aaaa"
	checkout := &fakeCheckout{branch: "main", tip: "bbbb", changed: "internal/cli/product.go\n"}
	counted, held := 1, time.Duration(0)
	rebuilder := newRebuilder(t, checkout, &built)
	rebuilder.Day = fixedDay(&counted, &held)
	rebuilder.Look(context.Background(), start)
	if len(checkout.builds) != 1 {
		t.Fatalf("built %d times with a run counted and nothing held today, want once", len(checkout.builds))
	}

	built, checkout.tip, held = "bbbb", "cccc", 12*time.Minute
	rebuilder.Look(context.Background(), start.Add(time.Minute))
	rebuilder.Look(context.Background(), start.Add(2*time.Minute))
	if len(checkout.builds) != 1 {
		t.Fatalf("built %d times with a run counted and 12 minutes held, want the landing kept", len(checkout.builds))
	}
	if standing, failed := rebuilder.Standing(); failed || !strings.Contains(standing, "no developer run is going") {
		t.Errorf("standing = %q (failed %v), want it to say the landing waits for no run to be going", standing, failed)
	}

	counted = 0
	rebuilder.Look(context.Background(), start.Add(3*time.Minute))
	if len(checkout.builds) != 2 {
		t.Fatalf("built %d times once no run was counted, want the kept landing built", len(checkout.builds))
	}
}

// A landing kept at 23:50 in the operator's local time, the day's moves
// having held 15 minutes, is built after midnight, when a new day has held
// nothing. The day is read as the health check reads it.
func TestALandingKeptLateInTheDayIsBuiltAfterMidnight(t *testing.T) {
	t.Parallel()

	pst := time.FixedZone("PST", -8*60*60)
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, pst) }
	transitions := []runstate.WatchTransition{
		{SessionID: "watch-one", State: runstate.WatchWatching, At: at(25, 9, 0), Build: "aaa"},
		{SessionID: "watch-one", State: runstate.WatchStopped, At: at(25, 10, 15), Build: "aaa", Restarting: true,
			Draining: &runstate.WatchDrain{Since: at(25, 9, 50), BoundSeconds: 900, Until: at(25, 10, 5), PausedSince: at(25, 10, 0)}},
		{SessionID: "watch-two", State: runstate.WatchWatching, At: at(25, 10, 15), Build: "bbb"},
	}
	built := "aaaa"
	checkout := &fakeCheckout{branch: "main", tip: "bbbb", changed: "internal/cli/product.go\n"}
	rebuilder := newRebuilder(t, checkout, &built)
	rebuilder.Day = func(now time.Time) (runstate.BuildMoveDay, error) {
		today := runstate.MovesToday(transitions, nil, now.In(pst))
		return runstate.BuildMoveDay{Counted: 1, Held: today.Total, Midnight: today.Midnight}, nil
	}
	rebuilder.Look(context.Background(), at(25, 23, 50))
	rebuilder.Look(context.Background(), at(25, 23, 59))
	if len(checkout.builds) != 0 {
		t.Fatalf("built %d times at 23:50 with a run counted and 15 minutes held, want the landing kept", len(checkout.builds))
	}
	rebuilder.Look(context.Background(), at(26, 0, 0).Add(30*time.Second))
	if len(checkout.builds) != 1 {
		t.Fatalf("built %d times after midnight, want the kept landing built once", len(checkout.builds))
	}
}

// Landings that arrive while one is kept join it: the build, when the day
// allows it, is one build of the branch as it stands then.
func TestLandingsKeptTogetherAreOneBuild(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	built := "aaaa"
	checkout := &fakeCheckout{branch: "main", tip: "bbbb", changed: "internal/cli/product.go\n"}
	counted, held := 2, 12*time.Minute
	rebuilder := newRebuilder(t, checkout, &built)
	rebuilder.Day = fixedDay(&counted, &held)
	for index, tip := range []string{"bbbb", "cccc", "dddd"} {
		checkout.tip = tip
		rebuilder.Look(context.Background(), start.Add(time.Duration(index)*time.Minute))
	}
	if len(checkout.builds) != 0 {
		t.Fatalf("built %d times while the landings were kept, want none", len(checkout.builds))
	}
	counted = 0
	rebuilder.Look(context.Background(), start.Add(5*time.Minute))
	built = "dddd"
	rebuilder.Look(context.Background(), start.Add(6*time.Minute))
	if len(checkout.builds) != 1 {
		t.Fatalf("built %d times over three kept landings, want one build", len(checkout.builds))
	}
	if standing, _ := rebuilder.Standing(); !strings.Contains(standing, "dddd") {
		t.Errorf("standing = %q, want the build of the newest landing, dddd", standing)
	}
}

// A day that cannot be read keeps the landing rather than building into runs
// a move might stop, and says so as a failed look.
func TestALandingIsKeptWhenTheDayCannotBeRead(t *testing.T) {
	t.Parallel()

	built := "aaaa"
	checkout := &fakeCheckout{branch: "main", tip: "bbbb", changed: "internal/cli/product.go\n"}
	rebuilder := newRebuilder(t, checkout, &built)
	rebuilder.Day = func(time.Time) (runstate.BuildMoveDay, error) {
		return runstate.BuildMoveDay{}, os.ErrPermission
	}
	rebuilder.Look(context.Background(), time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC))
	if len(checkout.builds) != 0 {
		t.Fatal("built with the day unreadable")
	}
	if _, failed := rebuilder.Standing(); !failed {
		t.Error("an unreadable day was not said as a failed look")
	}
}

// While a landing is kept unbuilt the rebuilder says which landing, since
// when and why, for each of the three reasons one is kept: a moment with no
// developer run going, midnight, and a day that could not be read. A newer
// landing joins the one kept without starting the wait again, its standing is
// the line the supervisor's record carries, and a build ends the keeping.
func TestAKeptLandingSaysWhichLandingSinceWhenAndWhy(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	for _, each := range []struct {
		name    string
		counted int
		held    time.Duration
		unread  bool
		wait    runstate.BuildWait
		says    string
		failed  bool
	}{
		{name: "a run is going", counted: 1, held: 22 * time.Minute, wait: runstate.BuildWaitsForNoRun,
			says: "it waits for a moment when no developer run is going, because 1 developer run is going and a move that stops one is allowed 20 minutes; today's moves onto a new build have held work back for 22 of 30 minutes"},
		{name: "the day is spent", counted: 0, held: 27 * time.Minute, wait: runstate.BuildWaitsForTheNextDay,
			says: "it waits until midnight, because today's moves onto a new build have held work back for 27 of 30 minutes"},
		{name: "the day cannot be read", unread: true, wait: runstate.BuildWaitsForTheDayToBeRead,
			says: "it waits for the next check, because whether a move now would stop a developer run, or how long today's moves have held work back, could not be read: permission denied", failed: true},
	} {
		t.Run(each.name, func(t *testing.T) {
			t.Parallel()
			built := "aaaa"
			checkout := &fakeCheckout{branch: "main", tip: "bbbb", changed: "internal/cli/product.go\n"}
			counted, held := each.counted, each.held
			rebuilder := newRebuilder(t, checkout, &built)
			rebuilder.Day = fixedDay(&counted, &held)
			if each.unread {
				rebuilder.Day = func(time.Time) (runstate.BuildMoveDay, error) { return runstate.BuildMoveDay{}, os.ErrPermission }
			}
			if rebuilder.KeptLanding() != nil {
				t.Fatal("a rebuilder that has not looked keeps a landing")
			}
			rebuilder.Look(context.Background(), start)
			checkout.tip = "cccc"
			rebuilder.Look(context.Background(), start.Add(time.Minute))
			kept := rebuilder.KeptLanding()
			if kept == nil {
				t.Fatal("no landing is kept")
			}
			if kept.Branch != "main" || kept.Landing != "cccc" || !kept.Since.Equal(start) || kept.Wait != each.wait {
				t.Fatalf("kept = %+v, want the newest landing cccc on main, kept since %s, waiting %q", kept, start, each.wait)
			}
			if !strings.Contains(kept.Why, each.says) {
				t.Errorf("why = %q, want %q in it", kept.Why, each.says)
			}
			line := kept.Says(start.Add(12 * time.Minute))
			for _, want := range []string{"the newest landing on main, cccc, is kept unbuilt since " + runstate.LocalStamp(start) + ", 12 minutes ago: ", each.says} {
				if !strings.Contains(line, want) {
					t.Errorf("line = %q, want %q in it", line, want)
				}
			}
			if standing, failed := rebuilder.Standing(); standing != kept.Says(time.Time{}) || failed != each.failed {
				t.Errorf("standing = %q (failed %v), want %q (failed %v)", standing, failed, kept.Says(time.Time{}), each.failed)
			}

			counted, held = 0, 0
			rebuilder.Day = fixedDay(&counted, &held)
			rebuilder.Look(context.Background(), start.Add(2*time.Minute))
			if len(checkout.builds) != 1 || rebuilder.KeptLanding() != nil {
				t.Fatalf("built %d times and kept %+v once the day allowed it, want one build and nothing kept", len(checkout.builds), rebuilder.KeptLanding())
			}
		})
	}
}

// The supervisor carries the landing its rebuilder keeps on its record, which
// is what `yoyo status` and the factory health check read.
func TestTheSupervisorRecordsTheLandingItsRebuilderKeeps(t *testing.T) {
	t.Parallel()

	built := "aaaa"
	checkout := &fakeCheckout{branch: "main", tip: "bbbb", changed: "go.mod\n"}
	clock := &clock{now: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	store := newStore(t)
	supervisor := newSupervisor(t, store, clock, &fakeChild{name: config.ServiceScheduler})
	counted, held := 1, 22*time.Minute
	rebuilder := newRebuilder(t, checkout, &built)
	rebuilder.Day = fixedDay(&counted, &held)
	supervisor.Residents = []Resident{rebuilder}
	supervisor.Tick(context.Background())
	clock.advance(time.Second)
	supervisor.Tick(context.Background())
	kept := loaded(t, store).KeptLanding
	if kept == nil || kept.Landing != "bbbb" || kept.Wait != runstate.BuildWaitsForNoRun {
		t.Fatalf("recorded kept landing = %+v, want bbbb kept for a moment with no run going", kept)
	}
}
