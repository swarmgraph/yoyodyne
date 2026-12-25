package director

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// slowMachine answers every factory at once except the one named slow. That
// one answers only once every other factory has finished and the reader has
// said that it alone is still being read, so the test waits on those events
// rather than on the machine's speed. With pastLimit it then answers
// as the process runner does for a command that ran out its time. It records
// the order the factories' commands finished in and the limits they were
// given.
type slowMachine struct {
	mu         sync.Mutex
	listing    string
	slow       string
	others     int
	pastLimit  bool
	seen       *stillSeen
	othersDone chan struct{}
	finished   []string
	limits     []time.Duration
}

func (m *slowMachine) run(ctx context.Context, _ string, args []string, dir string, limit time.Duration) ([]byte, error) {
	if args[0] == "project" {
		return []byte(m.listing), nil
	}
	id := filepath.Base(dir)
	m.mu.Lock()
	m.limits = append(m.limits, limit)
	m.mu.Unlock()
	if id == m.slow {
		// The deadline is reached only when the code under test is broken, so
		// a broken reader fails the test rather than hanging it.
		deadline := time.After(30 * time.Second)
		for _, event := range []chan struct{}{m.othersDone, m.seen.alone} {
			select {
			case <-event:
			case <-deadline:
				return nil, fmt.Errorf("the test's slow factory was never waited for as the only one still being read")
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if m.pastLimit {
			return nil, fmt.Errorf("it did not answer within %s", limit)
		}
	}
	m.mu.Lock()
	m.finished = append(m.finished, id)
	if id != m.slow && len(m.finished) == m.others {
		close(m.othersDone)
	}
	m.mu.Unlock()
	if args[0] == "document" {
		return []byte(id + "'s tree\n"), nil
	}
	return []byte(answer(`{` + supervised + `,"running":[{}],"working":[]}`)), nil
}

// stillSeen records every time the reader says which factories are still
// being read, and closes alone the first time a line names only slow. Lines
// printed while the other factories' reads are finishing may name them too:
// how long those reads take is the machine's, so the tests do not judge those
// lines, only that the line naming slow alone comes.
type stillSeen struct {
	mu    sync.Mutex
	slow  string
	calls [][]string
	alone chan struct{}
	once  sync.Once
}

func newStillSeen(slow string) *stillSeen { return &stillSeen{slow: slow, alone: make(chan struct{})} }

func (s *stillSeen) still(slow []Slow) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var named []string
	for _, item := range slow {
		named = append(named, item.ID)
	}
	s.calls = append(s.calls, named)
	if len(named) == 1 && named[0] == s.slow {
		s.once.Do(func() { close(s.alone) })
	}
}

// namedAlone fails unless a line named the slow factory and nothing else.
func (s *stillSeen) namedAlone(t *testing.T) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, call := range s.calls {
		if len(call) == 1 && call[0] == s.slow {
			return
		}
	}
	t.Fatalf("said to be still being read: %v, want a line naming only %s", s.calls, s.slow)
}

// read is one of the two commands that reach every factory, as the test
// sees what it showed of each: the state words, or the reason the tree could
// not be read, and whether it was read.
type readCommand func(r Reader) map[string]string

var readCommands = map[string]readCommand{
	"status": func(r Reader) map[string]string {
		report, err := r.Status(context.Background(), func(string) (Config, error) { return Config{}, nil })
		if err != nil {
			panic(err)
		}
		shown := map[string]string{}
		for _, factory := range report.Factories {
			shown[factory.ID] = factory.StateSays + " " + factory.Why
		}
		return shown
	},
	"documents": func(r Reader) map[string]string {
		report, err := r.Documents(context.Background(), func(string) (Config, error) { return Config{}, nil }, false)
		if err != nil {
			panic(err)
		}
		shown := map[string]string{}
		for _, tree := range report.Factories {
			if tree.Unread != "" {
				shown[tree.ID] = "unread " + tree.Unread
				continue
			}
			shown[tree.ID] = "read " + tree.Text
		}
		return shown
	},
}

func TestASlowFactoryWithinTheLimitIsWaitedForAndSaidToBeStillBeingRead(t *testing.T) {
	if ReadLimit < 2*time.Minute || TreeReadLimit < 2*time.Minute {
		t.Fatalf("limits are %s and %s, want a few minutes for each", ReadLimit, TreeReadLimit)
	}
	for name, command := range readCommands {
		t.Run(name, func(t *testing.T) {
			seen := newStillSeen("slow")
			machine := &slowMachine{listing: boundListing(t.TempDir(), "", "alpha", "slow", "gamma"), slow: "slow", others: 2, seen: seen, othersDone: make(chan struct{})}
			reader := Reader{Self: "/bin/yoyo", Run: machine.run, Still: seen.still, StillAfter: 20 * time.Millisecond}
			shown := command(reader)
			// The slow factory is read in full, never cut short as not
			// readable before its limit.
			if name == "status" && !strings.HasPrefix(shown["slow"], "Working") {
				t.Fatalf("slow was shown as %q, want it read as Working", shown["slow"])
			}
			if name == "documents" && shown["slow"] != "read slow's tree\n" {
				t.Fatalf("slow's tree was shown as %q, want it read", shown["slow"])
			}
			// While it was slow a line said it alone was still being read.
			seen.namedAlone(t)
			// The others were read meanwhile, before it finished.
			machine.mu.Lock()
			defer machine.mu.Unlock()
			if len(machine.finished) != 3 || machine.finished[2] != "slow" {
				t.Fatalf("finished in the order %v, want the others before slow", machine.finished)
			}
			for _, limit := range machine.limits {
				if limit != ReadLimit && limit != TreeReadLimit {
					t.Fatalf("a factory's command was given %s, want the few minutes allowed", limit)
				}
			}
		})
	}
}

func TestASlowFactoryPastTheLimitIsNotReadable(t *testing.T) {
	for name, command := range readCommands {
		t.Run(name, func(t *testing.T) {
			seen := newStillSeen("slow")
			machine := &slowMachine{listing: boundListing(t.TempDir(), "", "alpha", "slow"), slow: "slow", others: 1, pastLimit: true, seen: seen, othersDone: make(chan struct{})}
			reader := Reader{Self: "/bin/yoyo", Run: machine.run, Still: seen.still, StillAfter: 20 * time.Millisecond,
				Limit: 200 * time.Millisecond, TreeLimit: 200 * time.Millisecond}
			shown := command(reader)
			if !strings.Contains(shown["slow"], "did not answer within 200ms") ||
				(name == "status" && !strings.HasPrefix(shown["slow"], "Not readable")) ||
				(name == "documents" && !strings.HasPrefix(shown["slow"], "unread its document tree command failed")) {
				t.Fatalf("slow was shown as %q, want it not readable once its limit ran out", shown["slow"])
			}
			if strings.Contains(shown["alpha"], "Not readable") || strings.HasPrefix(shown["alpha"], "unread") {
				t.Fatalf("alpha was shown as %q, want it read", shown["alpha"])
			}
			seen.namedAlone(t)
		})
	}
}

// gatedFactories answers each factory's status from its state, except that a
// factory with a gate set answers only once the gate is closed, or runs out at
// its limit. It counts the status commands run for each factory.
type gatedFactories struct {
	mu     sync.Mutex
	home   string
	states map[string]string
	gates  map[string]chan struct{}
	calls  map[string]int
}

func (f *gatedFactories) run(ctx context.Context, _ string, args []string, dir string, limit time.Duration) ([]byte, error) {
	if args[0] == "project" {
		return []byte(listing(f.home, "calc", "slow")), nil
	}
	id := filepath.Base(dir)
	f.mu.Lock()
	f.calls[id]++
	gate := f.gates[id]
	f.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-time.After(limit):
			return nil, fmt.Errorf("it did not answer within %s", limit)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return []byte(answer(f.states[id])), nil
}

type testClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *testClock) step() { c.stepBy(time.Minute) }

func (c *testClock) stepBy(by time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(by)
}

func TestTheWatchGoesOnWithoutASlowFactoryAndNeverAlertsOnItForBeingSlow(t *testing.T) {
	stopped := `{"services":{"supervisor_running":false}}`
	working := `{` + supervised + `,"running":[{}]}`
	factories := &gatedFactories{
		home:   t.TempDir(),
		states: map[string]string{"calc": stopped, "slow": working},
		gates:  map[string]chan struct{}{},
		calls:  map[string]int{},
	}
	told := &tellings{}
	clock := &testClock{at: start}
	var log bytes.Buffer
	watch := &Watch{
		Reader: Reader{Self: "/bin/yoyo", Run: factories.run, Now: clock.now, Limit: time.Hour},
		Load:   LoadConfig,
		Tell:   told.tell,
		Zone:   pacific,
		Log:    &log,
		Wait:   20 * time.Millisecond,
	}
	// Each reading waits for every read to finish, however busy the machine,
	// except slow's while the test holds it back: that one alone is left to
	// the reading's own wait, which it always outlasts.
	slowHeld := false
	watch.waitsWhole = func(id string) bool { return !(slowHeld && id == "slow") }
	t.Cleanup(watch.Stop)
	pass := func() []string {
		t.Helper()
		if err := watch.Pass(context.Background()); err != nil {
			t.Fatalf("Pass: %v", err)
		}
		// Every factory is due again by the next reading.
		clock.stepBy(ReadEvery)
		return told.take()
	}
	pass()
	// slow now takes longer than a reading waits.
	gate := make(chan struct{})
	factories.mu.Lock()
	factories.gates["slow"] = gate
	factories.mu.Unlock()
	slowHeld = true
	// calc is told about on its second reading although slow has not answered.
	if got := pass(); len(got) != 1 || !strings.HasPrefix(got[0], "calc is Stopped") {
		t.Fatalf("with slow still being read the watch told %q, want calc's stop", got)
	}
	if strings.Contains(log.String(), "slow") {
		t.Fatalf("the log says %q, want nothing shown about slow while its read runs", log.String())
	}
	for range 3 {
		if got := pass(); len(got) != 0 {
			t.Fatalf("while slow was still being read the watch told %q", got)
		}
	}
	alerts, err := LoadAlerts(factories.home)
	if err != nil {
		t.Fatal(err)
	}
	if entry := alerts.Factories["slow"]; entry.Seen != Working || entry.SeenReadings != 1 {
		t.Fatalf("slow's entry is %+v, want it left as its last reading", entry)
	}
	// The one read ran across every reading rather than being started again.
	factories.mu.Lock()
	if factories.calls["slow"] != 2 {
		t.Fatalf("slow's status was run %d times, want twice: once before it was slow and once since", factories.calls["slow"])
	}
	// Its answer, when it comes, is taken by the next reading like any other.
	factories.states["slow"] = stopped
	delete(factories.gates, "slow")
	factories.mu.Unlock()
	close(gate)
	slowHeld = false
	if got := pass(); len(got) != 0 {
		t.Fatalf("slow's first stopped reading told %q", got)
	}
	if got := pass(); len(got) != 1 || !strings.HasPrefix(got[0], "slow is Stopped") {
		t.Fatalf("slow's second stopped reading told %q, want its stop", got)
	}
}

func TestTheWatchCallsAFactoryNotReadableOnlyOnceItsReadRunsPastTheLimit(t *testing.T) {
	working := `{` + supervised + `,"running":[{}]}`
	factories := &gatedFactories{
		home:   t.TempDir(),
		states: map[string]string{"calc": working, "slow": working},
		gates:  map[string]chan struct{}{"slow": make(chan struct{})},
		calls:  map[string]int{},
	}
	told := &tellings{}
	clock := &testClock{at: start}
	watch := &Watch{
		Reader: Reader{Self: "/bin/yoyo", Run: factories.run, Now: clock.now, Limit: 100 * time.Millisecond},
		Load:   LoadConfig,
		Tell:   told.tell,
		Zone:   pacific,
	}
	// Each reading waits for slow's read to run out its limit, however busy
	// the machine.
	watch.waitsWhole = func(string) bool { return true }
	t.Cleanup(watch.Stop)
	for index := range 2 {
		if err := watch.Pass(context.Background()); err != nil {
			t.Fatalf("Pass: %v", err)
		}
		clock.step()
		got := told.take()
		if index == 0 && len(got) != 0 {
			t.Fatalf("one reading past the limit told %q", got)
		}
		if index == 1 && (len(got) != 1 || !strings.HasPrefix(got[0], "slow is Not readable")) {
			t.Fatalf("two readings past the limit told %q, want slow not readable", got)
		}
	}
}
