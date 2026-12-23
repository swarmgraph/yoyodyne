package director

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// updateMachine answers the project listing and each factory's
// `yoyo update --json`, by the --config it was given, from a script of
// answers per factory; the last answer repeats. Its first asks wait for one
// another, so a director that asked the factories one after another would
// never get past the first.
type updateMachine struct {
	mu      sync.Mutex
	listing string
	script  map[string][]updateReply // by --config
	asked   map[string]int
	calls   []string
	// together is how many factories' first asks must arrive before any is
	// answered, and arrived closes once they have.
	together int
	firsts   int
	arrived  chan struct{}
}

type updateReply struct {
	out string
	err error
}

func (m *updateMachine) run(_ context.Context, name string, args []string, dir string, _ time.Duration) ([]byte, error) {
	m.mu.Lock()
	m.calls = append(m.calls, strings.Join(args, " "))
	if args[0] == "project" {
		m.mu.Unlock()
		return []byte(m.listing), nil
	}
	config := args[len(args)-1]
	asked := m.asked[config]
	m.asked[config]++
	if asked == 0 {
		m.firsts++
		if m.firsts == m.together {
			close(m.arrived)
		}
	}
	replies := m.script[config]
	reply := replies[min(asked, len(replies)-1)]
	m.mu.Unlock()
	if asked == 0 {
		select {
		case <-m.arrived:
		case <-time.After(10 * time.Second):
			return nil, errors.New("the other factories were never asked while this one waited: they are being asked one after another")
		}
	}
	return []byte(reply.out), reply.err
}

func moveAnswer(state, says string) string {
	return fmt.Sprintf(`{"product":"x","state":%q,"says":%q,"newest":"bbbbbbbbbbbb","an_unknown_field":true}`, state, says)
}

func TestUpdateAsksEveryFactoryAtOnceAndFollowsEachToItsEnd(t *testing.T) {
	home := t.TempDir()
	machine := &updateMachine{
		listing:  boundListing(home, "", "alpha", "beta", "gamma", "delta"),
		asked:    map[string]int{},
		together: 4,
		arrived:  make(chan struct{}),
		script: map[string][]updateReply{
			"/repos/alpha/config.yaml": {
				{out: moveAnswer(MovedMoving, "moving onto build bbbbbbbbbbbb: the scheduler is winding down")},
				{out: moveAnswer(MovedMoving, "moving onto build bbbbbbbbbbbb: the scheduler is winding down")},
				{out: moveAnswer(MovedOnNewest, "every part is on the newest installed build bbbbbbbbbbbb")},
			},
			"/repos/beta/config.yaml": {
				{out: moveAnswer(MovedMoving, "moving onto build bbbbbbbbbbbb: the supervisor moves onto it at its next look")},
				{out: moveAnswer(MovedOnNewest, "every part is on the newest installed build bbbbbbbbbbbb")},
			},
			// A refusal exits non-zero with its answer.
			"/repos/gamma/config.yaml": {
				{out: moveAnswer(MovedRefused, "not moving while a release is being cut"), err: errors.New("it exited with status 1")},
			},
			"/repos/delta/config.yaml": {
				{err: errors.New(`it exited with status 2: unknown command "update"`)},
			},
		},
	}
	var mu sync.Mutex
	var progress []string
	updater := Updater{
		Reader: Reader{Self: "/bin/yoyo", Run: machine.run, Now: time.Now},
		Sleep:  func(context.Context, time.Duration) bool { return true },
		Progress: func(moved Moved) {
			mu.Lock()
			defer mu.Unlock()
			progress = append(progress, moved.ID+" "+moved.State)
		},
	}
	report, err := updater.Update(context.Background(), func(string) (Config, error) { return Config{}, nil })
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Moved{}
	for _, factory := range report.Factories {
		got[factory.ID] = factory
	}
	if got["alpha"].State != MovedOnNewest || got["alpha"].Asks != 3 {
		t.Fatalf("alpha = %+v, want on the newest build after three asks", got["alpha"])
	}
	if got["beta"].State != MovedOnNewest || got["beta"].Asks != 2 {
		t.Fatalf("beta = %+v, want on the newest build after two asks", got["beta"])
	}
	if got["gamma"].State != MovedRefused || got["gamma"].Asks != 1 || !strings.Contains(got["gamma"].Says, "release is being cut") {
		t.Fatalf("gamma = %+v, want its refusal shown after one ask", got["gamma"])
	}
	if got["delta"].State != MovedNotAsked || !strings.Contains(got["delta"].Says, "before `yoyo update` existed") {
		t.Fatalf("delta = %+v, want it shown as on a build too old to ask", got["delta"])
	}
	if report.AllOnNewest() {
		t.Fatal("a report with a refusal says every factory is on its newest build")
	}
	// Each answer is shown once, when it changes: alpha's repeated moving
	// answer is not shown twice.
	mu.Lock()
	alphaMoving := 0
	for _, line := range progress {
		if line == "alpha moving" {
			alphaMoving++
		}
	}
	mu.Unlock()
	if alphaMoving != 1 {
		t.Fatalf("alpha's moving answer was shown %d times, want once: %v", alphaMoving, progress)
	}
	// The director only lists the projects and asks each factory's own
	// command: it signals nothing and builds or installs nothing.
	for _, call := range machine.calls {
		if call != "project list --json" && !strings.HasPrefix(call, "update --json --config ") {
			t.Fatalf("the director ran %q in a factory, want only `yoyo update --json`", call)
		}
	}
	rendered := report.Render(time.UTC)
	for _, want := range []string{"alpha: On the newest build", "gamma: Refused", "not moving while a release is being cut", "delta: Not asked"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("the report does not say %q:\n%s", want, rendered)
		}
	}
}

// followOne follows one factory through a script, on a clock only its own
// waits move.
func followOne(t *testing.T, id string, replies []updateReply, follow time.Duration) Moved {
	t.Helper()
	machine := &updateMachine{
		listing:  boundListing(t.TempDir(), "", id),
		asked:    map[string]int{},
		together: 1,
		arrived:  make(chan struct{}),
		script:   map[string][]updateReply{"/repos/" + id + "/config.yaml": replies},
	}
	clock := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	updater := Updater{
		Reader: Reader{Self: "/bin/yoyo", Run: machine.run, Now: func() time.Time { return clock }},
		Follow: follow,
		Sleep: func(_ context.Context, wait time.Duration) bool {
			clock = clock.Add(wait)
			return true
		},
	}
	report, err := updater.Update(context.Background(), func(string) (Config, error) { return Config{}, nil })
	if err != nil {
		t.Fatal(err)
	}
	return report.Factories[0]
}

// A factory still moving when the follow limit passes is shown as still
// moving with its last answer, not as moved or failed.
func TestUpdateStopsFollowingAFactoryStillMovingAtItsLimit(t *testing.T) {
	got := followOne(t, "slow", []updateReply{{out: moveAnswer(MovedMoving, "moving onto build bbbbbbbbbbbb: the scheduler is winding down")}}, time.Minute)
	if got.State != MovedStillMoving || !strings.Contains(got.Says, "winding down") || got.Asks != 5 {
		t.Fatalf("got %+v, want still moving with its last answer after five asks a quarter minute apart", got)
	}
}

// One failed ask, such as during a restart, is asked again; a command that
// keeps failing is shown as not asked only after several failures in a row.
func TestUpdateRidesOverAFailedAskAndGivesUpOnOneThatKeepsFailing(t *testing.T) {
	failed := updateReply{err: errors.New("it did not answer within 5m0s")}
	got := followOne(t, "flaky", []updateReply{failed, {out: moveAnswer(MovedOnNewest, "every part is on the newest installed build bbbbbbbbbbbb")}}, time.Hour)
	if got.State != MovedOnNewest || got.Asks != 2 {
		t.Fatalf("got %+v, want one failed ask ridden over", got)
	}
	got = followOne(t, "broken", []updateReply{failed}, time.Hour)
	if got.State != MovedNotAsked || got.Asks != failedAsksBeforeGivingUp || !strings.Contains(got.Says, "did not answer within") {
		t.Fatalf("got %+v, want not asked after %d failures in a row", got, failedAsksBeforeGivingUp)
	}
}

// A factory that cannot be reached is shown with the reason and asked
// nothing, and the others are still asked.
func TestUpdateShowsAnUnreachableFactoryAndAsksTheOthers(t *testing.T) {
	home := t.TempDir()
	machine := &updateMachine{
		listing:  boundListing(home, "", "alpha", "gone"),
		asked:    map[string]int{},
		together: 1,
		arrived:  make(chan struct{}),
		script: map[string][]updateReply{
			"/repos/alpha/config.yaml": {{out: moveAnswer(MovedOnNewest, "every part is on the newest installed build bbbbbbbbbbbb")}},
		},
	}
	locate := func(id string) (Located, bool, error) {
		if id == "gone" {
			return Located{Agent: "/agents/gone.plist", Binary: "/nowhere/yoyo", Config: "/repos/gone/config.yaml"}, true, nil
		}
		return Located{}, false, nil
	}
	updater := Updater{
		Reader: Reader{Self: "/bin/yoyo", Run: machine.run, Locate: locate},
		Sleep:  func(context.Context, time.Duration) bool { return true },
	}
	report, err := updater.Update(context.Background(), func(string) (Config, error) { return Config{}, nil })
	if err != nil {
		t.Fatal(err)
	}
	if report.Factories[0].State != MovedOnNewest {
		t.Fatalf("alpha = %+v, want it asked and on its newest build", report.Factories[0])
	}
	if gone := report.Factories[1]; gone.State != MovedNotAsked || gone.Asks != 0 || !strings.Contains(gone.Says, "which is not there") {
		t.Fatalf("gone = %+v, want it not asked, with the reason", gone)
	}
}
