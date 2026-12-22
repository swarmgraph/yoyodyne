package director

import (
	"context"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// answer is a status --json answer with the standing given and the brief
// lines a factory prints.
func answer(standing string) string {
	return `{"standing":` + standing + `,"standing_brief":"Running: nothing\nWorking: nothing\nNot startable: nothing\nNeeds a human: nothing\n","runs":[]}`
}

const supervised = `"services":{"supervisor_running":true,"record":{"children":[{"service":"watch","state":"running"}]}}`

func TestStateOfSaysEachStateInOrder(t *testing.T) {
	cases := []struct {
		name  string
		out   string
		state State
		why   string
	}{
		{"stopped", answer(`{"services":{"supervisor_running":false}}`), Stopped, "no supervisor"},
		// A stopped factory is Stopped even when it is also paused: the
		// states are judged in order.
		{"stopped before paused", answer(`{"services":{"supervisor_running":false},"needs_human":[{"kind":"hold","id":"operator"}]}`), Stopped, "no supervisor"},
		{"operator's pause", answer(`{` + supervised + `,"needs_human":[{"kind":"hold","id":"operator"}],"running":[{}]}`), Paused, "operator's pause"},
		{"operator's pause as the stall", answer(`{` + supervised + `,"starts_stopped":{"stall":{"reason":"hold"}}}`), Paused, "operator's pause"},
		{"provider not logged in", answer(`{` + supervised + `,"provider_outage":{"cause":"login"}}`), Paused, "answering nobody"},
		{"provider out of usage", answer(`{` + supervised + `,"capacity_hold":{"models":["x"]}}`), Paused, "out of usage"},
		{"provider window as the stall", answer(`{` + supervised + `,"starts_stopped":{"stall":{"reason":"provider"}}}`), Paused, "out of usage"},
		{"paused before stuck", answer(`{` + supervised + `,"needs_human":[{"kind":"factory-stall"},{"kind":"hold","id":"operator"}]}`), Paused, "operator's pause"},
		{"own stall reading", answer(`{` + supervised + `,"needs_human":[{"kind":"factory-stall","id":"2026-12-21T10:00:00Z"}],"running":[{}]}`), Stuck, "nothing has moved"},
		{"service left down", answer(`{"services":{"supervisor_running":true,"record":{"children":[{"service":"slack","state":"degraded","reason":"failed five times"}]}}}`), Stuck, "left slack down: failed five times"},
		{"service left down on the problems list", answer(`{` + supervised + `,"factory_problems":[{"kind":"degraded-service","id":"dashboard"}]}`), Stuck, "left dashboard down"},
		{"working on a run", answer(`{` + supervised + `,"running":[{"work_item_id":"x-1"}],"working":[]}`), Working, "names something"},
		{"working on a turn", answer(`{` + supervised + `,"running":[],"working":[{"role":"architect"}]}`), Working, "names something"},
		{"idle", answer(`{` + supervised + `,"running":[],"working":[]}`), Idle, "both say nothing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			state, why, brief, err := StateOf([]byte(c.out))
			if err != nil {
				t.Fatalf("StateOf: %v", err)
			}
			if state != c.state || !strings.Contains(why, c.why) {
				t.Fatalf("StateOf = %s (%q), want %s with %q", state, why, c.state, c.why)
			}
			if !strings.HasPrefix(brief, "Running: nothing\n") {
				t.Fatalf("brief = %q, want the factory's own lines", brief)
			}
		})
	}
}

// Every answer that does not say how the factory stands is an error, which the
// reader shows as Not readable and never as healthy.
func TestStateOfRefusesAnAnswerThatDoesNotSay(t *testing.T) {
	for name, out := range map[string]string{
		"not JSON":                "Running: nothing",
		"an error":                `{"error":"configuration not found","runs":[]}`,
		"no standing":             `{"runs":[]}`,
		"no word on a supervisor": answer(`{"services_problem":"the lease could not be read","running":[],"working":[]}`),
		"running unreadable":      answer(`{` + supervised + `,"running_problem":"runs unreadable","working":[]}`),
	} {
		t.Run(name, func(t *testing.T) {
			if state, _, _, err := StateOf([]byte(out)); err == nil {
				t.Fatalf("StateOf = %s with no error, want an error", state)
			}
		})
	}
}

// fakeMachine answers the commands the reader runs: the project listing from
// the director's own binary, and each factory's status from whichever binary.
type fakeMachine struct {
	mu       sync.Mutex
	listing  string
	statuses map[string]string // by --config
	failures map[string]error  // by --config
	delay    time.Duration
	calls    []string
	running  int
	most     int
}

func (f *fakeMachine) run(ctx context.Context, name string, args []string, dir string, limit time.Duration) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	f.running++
	f.most = max(f.most, f.running)
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		f.running--
		f.mu.Unlock()
	}()
	if args[0] == "project" {
		return []byte(f.listing), nil
	}
	time.Sleep(f.delay)
	config := args[len(args)-1]
	if err := f.failures[config]; err != nil {
		return nil, err
	}
	return []byte(f.statuses[config]), nil
}

func listing(home string, ids ...string) string {
	type project struct {
		ID            string `json:"id"`
		Configuration string `json:"configuration"`
	}
	projects := []project{}
	for _, id := range ids {
		projects = append(projects, project{ID: id, Configuration: "/repos/" + id + "/config.yaml"})
	}
	out, _ := json.Marshal(map[string]any{"home": home, "projects": projects})
	return string(out)
}

func TestStatusReadsEveryFactoryAndLeavesOutWhatTheConfigurationNames(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, DirectoryName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, DirectoryName, ConfigFile), []byte("leave_out:\n  - scratch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	machine := &fakeMachine{
		listing: listing(home, "alpha", "beta", "scratch"),
		statuses: map[string]string{
			"/repos/alpha/config.yaml": answer(`{` + supervised + `,"running":[{}],"working":[]}`),
			"/repos/beta/config.yaml":  answer(`{` + supervised + `,"running":[],"working":[]}`),
		},
		failures: map[string]error{
			"/repos/beta/config.yaml": errors.New("it did not answer within 30s"),
		},
	}
	readAt := time.Date(2026, 12, 21, 16, 5, 0, 0, time.UTC)
	alphaBinary := filepath.Join(t.TempDir(), "yoyo")
	if err := os.WriteFile(alphaBinary, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	reader := Reader{
		Self: "/usr/local/bin/yoyo",
		Run:  machine.run,
		Locate: func(id string) (Located, bool, error) {
			if id == "alpha" {
				return Located{Agent: "/agents/alpha.plist", Binary: alphaBinary, Config: "/repos/alpha/config.yaml"}, true, nil
			}
			return Located{}, false, nil
		},
		Now: func() time.Time { return readAt },
	}
	report, err := reader.Status(context.Background(), LoadConfig)
	if err != nil {
		t.Fatal(err)
	}
	if report.WatchRunning || report.Watch != WatchNotRunning {
		t.Fatalf("report says the watch is %v (%q), want not running", report.WatchRunning, report.Watch)
	}
	if strings.Join(report.LeftOut, ",") != "scratch" {
		t.Fatalf("left out = %v, want scratch", report.LeftOut)
	}
	if len(report.Factories) != 2 {
		t.Fatalf("factories = %+v, want alpha and beta", report.Factories)
	}
	for _, call := range machine.calls {
		if strings.Contains(call, "scratch") {
			t.Fatalf("a project the configuration leaves out was read: %s", call)
		}
	}
	alpha, beta := report.Factories[0], report.Factories[1]
	if alpha.ID != "alpha" || alpha.State != Working || alpha.Binary != alphaBinary || alpha.BinaryFrom != FromLaunchAgent {
		t.Fatalf("alpha = %+v, want Working read with its launch agent's binary", alpha)
	}
	if !json.Valid(alpha.Status) || !strings.Contains(string(alpha.Status), `"standing"`) {
		t.Fatalf("alpha's whole status answer is not carried: %s", alpha.Status)
	}
	// A read that timed out is Not readable with the error, never healthy.
	if beta.ID != "beta" || beta.State != NotReadable || !strings.Contains(beta.Why, "did not answer within 30s") {
		t.Fatalf("beta = %+v, want Not readable with the time limit named", beta)
	}
	if beta.Binary != "/usr/local/bin/yoyo" || beta.BinaryFrom != FromDirector {
		t.Fatalf("beta read with %q from %q, want the director's own binary", beta.Binary, beta.BinaryFrom)
	}
	if !alpha.ReadAt.Equal(readAt) || !beta.ReadAt.Equal(readAt) {
		t.Fatalf("read at %v and %v, want %v", alpha.ReadAt, beta.ReadAt, readAt)
	}

	zone := time.FixedZone("PST", -8*3600)
	text := report.Render(zone)
	for _, want := range []string{
		WatchNotRunning,
		"Left out by the director's configuration: scratch.",
		"alpha: Working\n  read at 2026-12-21 08:05:00 PST\n",
		"\n  Running: nothing\n  Working: nothing\n  Not startable: nothing\n  Needs a human: nothing\n",
		"beta: Not readable\n",
		"  error: its status command failed: it did not answer within 30s\n",
		"  read with " + FromDirector + "\n",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("rendered report lacks %q:\n%s", want, text)
		}
	}
}

// A launch agent that names a binary no longer there, or no configuration, is
// the factory saying how it expects to be read: it is Not readable with that
// reason and the path, and is never read with the director's own binary.
func TestABrokenLaunchAgentIsNotReadableAndNeverReadAnotherWay(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone", "yoyo")
	present := filepath.Join(t.TempDir(), "yoyo")
	if err := os.WriteFile(present, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		located Located
		want    string
	}{
		"binary missing": {Located{Agent: "/agents/calc.plist", Binary: missing, Config: "/repos/calc/config.yaml"}, "its launch agent /agents/calc.plist names the binary " + missing + ", which is not there"},
		"no --config":    {Located{Agent: "/agents/calc.plist", Binary: present}, "its launch agent /agents/calc.plist names no --config path"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			machine := &fakeMachine{statuses: map[string]string{"/repos/calc/config.yaml": answer(`{` + supervised + `,"running":[],"working":[]}`)}}
			reader := Reader{
				Self:   "/usr/local/bin/yoyo",
				Run:    machine.run,
				Locate: func(string) (Located, bool, error) { return c.located, true, nil },
			}
			factory := reader.Read(context.Background(), Project{ID: "calc", Configuration: "/repos/calc/config.yaml"})
			if factory.State != NotReadable || factory.Why != c.want {
				t.Fatalf("factory = %s (%q), want Not readable with %q", factory.State, factory.Why, c.want)
			}
			if len(machine.calls) != 0 {
				t.Fatalf("the factory was read anyway: %v", machine.calls)
			}
		})
	}
}

func TestReadAllReadsAtMostFourAtOnce(t *testing.T) {
	ids := []string{}
	statuses := map[string]string{}
	for index := range 9 {
		id := "f" + strconv.Itoa(index)
		ids = append(ids, id)
		statuses["/repos/"+id+"/config.yaml"] = answer(`{` + supervised + `,"running":[],"working":[]}`)
	}
	machine := &fakeMachine{listing: listing("/home", ids...), statuses: statuses, delay: 20 * time.Millisecond}
	reader := Reader{Self: "yoyo", Run: machine.run}
	report, err := reader.Status(context.Background(), func(string) (Config, error) { return Config{}, nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Factories) != 9 {
		t.Fatalf("read %d factories, want 9", len(report.Factories))
	}
	for index, factory := range report.Factories {
		if factory.ID != ids[index] || factory.State != Idle {
			t.Fatalf("factory %d = %+v, want %s Idle in listed order", index, factory, ids[index])
		}
	}
	if machine.most > ReadsAtOnce || machine.most < 2 {
		t.Fatalf("at most %d reads ran at once, want between 2 and %d", machine.most, ReadsAtOnce)
	}
}

// The real runner ends a command at its time limit and says so.
func TestRunCommandEndsAReadAtItsLimit(t *testing.T) {
	started := time.Now()
	_, err := RunCommand(context.Background(), "/bin/sleep", []string{"5"}, t.TempDir(), 200*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "did not answer within 200ms") {
		t.Fatalf("RunCommand = %v, want the time limit named", err)
	}
	if time.Since(started) > 4*time.Second {
		t.Fatalf("the read ran %s past a 200ms limit", time.Since(started))
	}
	out, err := RunCommand(context.Background(), "/bin/echo", []string{`{"a":1}`}, t.TempDir(), 5*time.Second)
	if err != nil || strings.TrimSpace(string(out)) != `{"a":1}` {
		t.Fatalf("RunCommand = %q, %v, want the answer byte for byte", out, err)
	}
}

func TestLoadConfig(t *testing.T) {
	home := t.TempDir()
	if config, err := LoadConfig(home); err != nil || len(config.LeaveOut) != 0 {
		t.Fatalf("no configuration = %+v, %v, want every project covered", config, err)
	}
	directory := filepath.Join(home, DirectoryName)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, ConfigFile)
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if config, err := LoadConfig(home); err != nil || len(config.LeaveOut) != 0 {
		t.Fatalf("empty configuration = %+v, %v, want every project covered", config, err)
	}
	if err := os.WriteFile(path, []byte("leave_uot: [a]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(home); err == nil {
		t.Fatal("a misspelt setting was accepted, which would cover a project the operator meant to leave out")
	}
}

// No director code opens a factory's state directory, tracker store, or
// tracker server. The packages that open them are not imported at all. The
// read model and run state packages own vocabularies the judgement compares
// against, so they may be imported for those names alone: any other use of
// them, such as opening a store or reading a record, fails here.
func TestDirectorReachesFactoriesOnlyThroughTheirCommands(t *testing.T) {
	refused := []string{"/internal/beads", "/internal/home", "/internal/dolttool", "/internal/supervise", "/internal/config"}
	vocabularyOnly := map[string]map[string]bool{
		"/internal/readmodel": {"HoldOperator": true, "HoldCapacity": true},
		"/internal/runstate":  {"ChildState": true, "ChildDegraded": true},
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		allowed := map[string]map[string]bool{} // by the name the file imports it as
		for _, imported := range parsed.Imports {
			path, _ := strconv.Unquote(imported.Path.Value)
			for _, refuse := range refused {
				if strings.HasSuffix(path, refuse) {
					t.Errorf("%s imports %s, which reads a factory's own records", file, path)
				}
			}
			for suffix, names := range vocabularyOnly {
				if strings.HasSuffix(path, suffix) {
					local := filepath.Base(path)
					if imported.Name != nil {
						local = imported.Name.Name
					}
					allowed[local] = names
				}
			}
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := selector.X.(*ast.Ident)
			if !ok {
				return true
			}
			if names, ok := allowed[pkg.Name]; ok && !names[selector.Sel.Name] {
				t.Errorf("%s uses %s.%s; the director may take only the vocabulary it compares against from that package", file, pkg.Name, selector.Sel.Name)
			}
			return true
		})
	}
}
