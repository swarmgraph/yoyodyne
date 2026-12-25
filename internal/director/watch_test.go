package director

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// scheduledWatch is a watch over calc and slow on a test clock, whose
// readings wait for every read to finish, however busy the machine.
func scheduledWatch(t *testing.T, states map[string]string) (*Watch, *gatedFactories, *testClock, *tellings) {
	t.Helper()
	factories := &gatedFactories{home: t.TempDir(), states: states, gates: map[string]chan struct{}{}, calls: map[string]int{}}
	told := &tellings{}
	clock := &testClock{at: start}
	watch := &Watch{
		Reader: Reader{Self: "/bin/yoyo", Run: factories.run, Now: clock.now, Limit: time.Hour},
		Load:   LoadConfig,
		Tell:   told.tell,
		Zone:   pacific,
		Wait:   20 * time.Millisecond,
	}
	watch.waitsWhole = func(string) bool { return true }
	t.Cleanup(watch.Stop)
	return watch, factories, clock, told
}

func (f *gatedFactories) called(id string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[id]
}

func (f *gatedFactories) set(id, state string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.states[id] = state
}

func passOnce(t *testing.T, watch *Watch, told *tellings) []string {
	t.Helper()
	if err := watch.Pass(context.Background()); err != nil {
		t.Fatalf("Pass: %v", err)
	}
	return told.take()
}

// A factory read at one moment is read again five minutes after that reading
// ended, and not before (docs/designs/director.md, section 2).
func TestTheWatchReadsAFactoryAgainFiveMinutesAfterItsReadingEnded(t *testing.T) {
	working := `{` + supervised + `,"running":[{}]}`
	watch, factories, clock, told := scheduledWatch(t, map[string]string{"calc": working, "slow": working})
	passOnce(t, watch, told)
	if got := factories.called("calc"); got != 1 {
		t.Fatalf("the first reading ran calc's status %d times, want once", got)
	}
	for minute := 1; minute < 5; minute++ {
		clock.step()
		passOnce(t, watch, told)
		if got := factories.called("calc"); got != 1 {
			t.Fatalf("%d minutes after its reading ended calc's status had run %d times, want once", minute, got)
		}
	}
	// What it was last judged in is kept while it is not read.
	alerts, err := LoadAlerts(factories.home)
	if err != nil {
		t.Fatal(err)
	}
	if entry := alerts.Factories["calc"]; entry.Seen != Working {
		t.Fatalf("calc's entry is %+v while it was not due, want its last reading kept", entry)
	}
	// The loop sleeps until the factory is due rather than a whole minute.
	clock.stepBy(30 * time.Second)
	if wait := watch.Next(); wait != 30*time.Second {
		t.Fatalf("30 seconds before calc is due the watch would wait %s for its next reading, want 30s", wait)
	}
	clock.stepBy(30 * time.Second)
	passOnce(t, watch, told)
	if got := factories.called("calc"); got != 2 {
		t.Fatalf("five minutes after its reading ended calc's status had run %d times, want twice", got)
	}
}

// A factory whose reading is still running is not read a second time, however
// many readings pass, and is read five minutes after that reading ends.
func TestTheWatchNeverReadsAFactoryWhoseReadingStillRuns(t *testing.T) {
	working := `{` + supervised + `,"running":[{}]}`
	watch, factories, clock, told := scheduledWatch(t, map[string]string{"calc": working, "slow": working})
	gate := make(chan struct{})
	factories.mu.Lock()
	factories.gates["slow"] = gate
	factories.mu.Unlock()
	watch.waitsWhole = func(id string) bool { return id != "slow" }
	passOnce(t, watch, told)
	for range 12 {
		clock.step()
		passOnce(t, watch, told)
	}
	if got := factories.called("slow"); got != 1 {
		t.Fatalf("slow's status was run %d times while its first read ran, want once", got)
	}
	factories.mu.Lock()
	delete(factories.gates, "slow")
	factories.mu.Unlock()
	close(gate)
	watch.waitsWhole = func(string) bool { return true }
	passOnce(t, watch, told)
	clock.stepBy(4 * time.Minute)
	passOnce(t, watch, told)
	if got := factories.called("slow"); got != 1 {
		t.Fatalf("four minutes after its read ended slow's status had run %d times, want once", got)
	}
	clock.step()
	passOnce(t, watch, told)
	if got := factories.called("slow"); got != 2 {
		t.Fatalf("five minutes after its read ended slow's status had run %d times, want twice", got)
	}
}

// A factory just seen Stopped after Working is read again one minute later,
// and the operator is told after that second reading; a factory that stays
// Stopped goes back to five minutes.
func TestTheWatchReadsAJustStoppedFactoryAgainAfterOneMinuteAndThenTells(t *testing.T) {
	working := `{` + supervised + `,"running":[{}]}`
	stopped := `{"services":{"supervisor_running":false}}`
	watch, factories, clock, told := scheduledWatch(t, map[string]string{"calc": working, "slow": working})
	passOnce(t, watch, told)
	clock.stepBy(ReadEvery)
	factories.set("calc", stopped)
	if got := passOnce(t, watch, told); len(got) != 0 {
		t.Fatalf("calc's first stopped reading told %q", got)
	}
	clock.step()
	if got := passOnce(t, watch, told); len(got) != 1 || !strings.HasPrefix(got[0], "calc is Stopped") {
		t.Fatalf("calc's second stopped reading, one minute later, told %q, want its stop", got)
	}
	if got := factories.called("calc"); got != 3 {
		t.Fatalf("calc's status was run %d times, want three", got)
	}
	if got := factories.called("slow"); got != 2 {
		t.Fatalf("slow's status was run %d times, want twice: slow was not due again", got)
	}
	clock.step()
	passOnce(t, watch, told)
	if got := factories.called("calc"); got != 3 {
		t.Fatalf("a minute after calc was told stopped its status had run %d times, want it back on five minutes", got)
	}
}

// Every command the director runs in a factory is run with the words its
// reader names in YOYO_ON_BEHALF_OF, and with none where it names none.
func TestCommandNamesWhoItIsFor(t *testing.T) {
	var mu sync.Mutex
	var heard []string
	run := func(ctx context.Context, _ string, args []string, _ string, _ time.Duration) ([]byte, error) {
		mu.Lock()
		heard = append(heard, OnBehalfOfIn(ctx))
		mu.Unlock()
		return []byte(answer(`{` + supervised + `}`)), nil
	}
	project := Project{ID: "calc", Configuration: "/repos/calc/config.yaml"}
	for _, words := range []string{WatchCaller, "yoyo director status", ""} {
		heard = nil
		reader := Reader{Self: "/bin/yoyo", Run: run, OnBehalfOf: words}
		reader.Read(context.Background(), project)
		if len(heard) != 1 || heard[0] != words {
			t.Fatalf("with OnBehalfOf %q the status command was run naming %q", words, heard)
		}
	}
}

// RunCommand puts the words in the command's environment, beside the rest of
// it, and an older binary that knows nothing of the variable still answers:
// the variable is not an option it could refuse.
func TestAnOlderBinaryGivenTheVariableStillAnswers(t *testing.T) {
	directory := t.TempDir()
	heard := filepath.Join(directory, "heard")
	// An older binary: it refuses any option it does not know, as a flag set
	// does, and says nothing of YOYO_ON_BEHALF_OF; the test notes what it was
	// given so the variable can be checked.
	older := filepath.Join(directory, "yoyo")
	script := `#!/bin/sh
if [ "$1 $2 $3" != "status --json --config" ] || [ $# -ne 4 ]; then
  echo "flag provided but not defined: $*" >&2
  exit 2
fi
printf '%s|%s' "$YOYO_ON_BEHALF_OF" "$HOME" > "` + heard + `"
printf '%s' '` + answer(`{`+supervised+`}`) + `'
`
	if err := os.WriteFile(older, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	reader := Reader{Self: older, Run: RunCommand, OnBehalfOf: WatchCaller}
	factory := reader.Read(context.Background(), Project{ID: "calc", Configuration: filepath.Join(directory, "config.yaml")})
	if factory.State == NotReadable {
		t.Fatalf("an older binary given the variable was not readable: %s", factory.Why)
	}
	content, err := os.ReadFile(heard)
	if err != nil {
		t.Fatal(err)
	}
	if want := WatchCaller + "|" + os.Getenv("HOME"); string(content) != want {
		t.Fatalf("the factory's command was given %q, want %q: the words beside the rest of the environment", content, want)
	}
}
