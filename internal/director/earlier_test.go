package director

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/home"
)

// earlierMachine answers the listing, and each status by the directory it was
// run from, since a factory kept in the earlier home is read from its
// repository with no --config. Status reads every factory at once, so run
// holds mu while it records and answers a call.
type earlierMachine struct {
	mu      sync.Mutex
	listing string
	byDir   map[string]string
	calls   []string
}

func (m *earlierMachine) run(_ context.Context, _ string, args []string, dir string, _ time.Duration) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if args[0] == "project" {
		return []byte(m.listing), nil
	}
	m.calls = append(m.calls, dir+": "+strings.Join(args, " "))
	return []byte(m.byDir[dir]), nil
}

func earlierListing(t *testing.T, projects ...map[string]any) string {
	t.Helper()
	out, err := json.Marshal(map[string]any{"home": t.TempDir(), "projects": projects})
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// A factory kept in the earlier home whose worktrees name its repository is
// read through its own status command from that repository, in its true
// state. One whose repository nothing names is shown as kept in the earlier
// home, with the command that moves it, and never as Not readable; a project
// that is simply bound to nothing still is.
func TestAFactoryKeptInTheEarlierHomeIsReadInItsTrueState(t *testing.T) {
	machine := &earlierMachine{
		listing: earlierListing(t,
			map[string]any{"id": "calc", "earlier_layout": true, "earlier_repository": "/repos/calc"},
			map[string]any{"id": "idle", "earlier_layout": true},
			map[string]any{"id": "loose"},
		),
		byDir: map[string]string{"/repos/calc": answer(`{` + supervised + `,"running":[{}],"working":[]}`)},
	}
	readAt := time.Date(2026, 12, 22, 18, 45, 0, 0, time.UTC)
	reader := Reader{Self: "/usr/local/bin/yoyo", Run: machine.run, Now: func() time.Time { return readAt }}
	report, err := reader.Status(context.Background(), func(string) (Config, error) { return Config{}, nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Factories) != 3 {
		t.Fatalf("factories = %+v, want calc, idle and loose", report.Factories)
	}
	calc, idle, loose := report.Factories[0], report.Factories[1], report.Factories[2]
	if calc.State != Working || calc.Directory != "/repos/calc" || len(calc.Status) == 0 {
		t.Fatalf("calc = %+v, want Working, read from /repos/calc", calc)
	}
	if strings.Join(machine.calls, "\n") != "/repos/calc: status --json" {
		t.Fatalf("status commands run = %q, want only calc's, from its repository with no --config", machine.calls)
	}
	if idle.State != EarlierHome || idle.StateSays != "Kept in the earlier home" || idle.Why != WhyEarlierHome {
		t.Fatalf("idle = %+v, want kept in the earlier home", idle)
	}
	if loose.State != NotReadable {
		t.Fatalf("loose = %+v, want Not readable: it is bound to nothing and not kept the earlier way", loose)
	}

	text := report.Render(time.FixedZone("PST", -8*3600))
	for _, want := range []string{
		"calc: Working\n",
		"idle: Kept in the earlier home\n  read at 2026-12-22 10:45:00 PST\n  because it is still kept in the earlier home, under products/,",
		"this is not a fault in the factory. `yoyo home migrate` moves it into the machine home",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("rendered report lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "idle: Not readable") {
		t.Fatalf("a factory kept in the earlier home is shown as Not readable:\n%s", text)
	}

	waiting := idle.Waiting()
	if !waiting.EarlierHome || waiting.Unread != WhyEarlierHome {
		t.Fatalf("idle's list = %+v, want unread because it is kept in the earlier home", waiting)
	}
	listed := WaitingReport{Factories: []FactoryWaiting{waiting}}.Render(time.UTC, false)
	if !strings.Contains(listed, "idle: its list could not be read\n  because it is still kept") || strings.Contains(listed, "error:") {
		t.Fatalf("idle's list is not shown as kept in the earlier home:\n%s", listed)
	}
}

// The watch tells the operator once about a factory kept in the earlier home,
// on its first reading, never as a stop and never in the four-hour reminder,
// and says nothing when it is later read in a healthy state.
func TestTheWatchTellsOnceAboutAFactoryKeptInTheEarlierHome(t *testing.T) {
	alerts := Alerts{}
	step := func(at time.Duration, state State) []string {
		var messages []Message
		now := start.Add(at)
		alerts, messages = alerts.Plan(reading(now, map[string]State{"calc": state}), now, pacific)
		return lines(messages)
	}
	got := step(0, EarlierHome)
	want := "calc is kept in the earlier home, so the director cannot read its status; `yoyo home migrate` moves it. More: yoyo director status"
	if len(got) != 1 || got[0] != want {
		t.Fatalf("the first reading told %q, want exactly %q", got, want)
	}
	for _, at := range []time.Duration{time.Minute, 2 * time.Minute, Reminder, 2*Reminder + time.Minute} {
		if got := step(at, EarlierHome); len(got) != 0 {
			t.Fatalf("a later reading at %s told %q, want nothing", at, got)
		}
	}
	if got := step(3*Reminder, Working); len(got) != 0 {
		t.Fatalf("being read as Working after the earlier home told %q, want nothing", got)
	}
	// A stop after that is told as any stop is.
	step(3*Reminder+time.Minute, Stopped)
	if got := step(3*Reminder+2*time.Minute, Stopped); len(got) != 1 || !strings.Contains(got[0], "calc is Stopped since") {
		t.Fatalf("a stop after the earlier home told %q, want the stop", got)
	}
}

// The director names the migration command in its own words because it
// imports nothing that reads a factory's records; the two must agree.
func TestTheMigrateCommandIsTheHomePackagesCommand(t *testing.T) {
	if MigrateCommand != home.MigrateCommand {
		t.Fatalf("MigrateCommand = %q, want %q", MigrateCommand, home.MigrateCommand)
	}
}
