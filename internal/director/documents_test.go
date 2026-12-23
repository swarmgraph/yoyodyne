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
	"strings"
	"sync"
	"testing"
	"time"
)

// treeMachine answers the project listing and each factory's `document tree`,
// by the --config it was given, and records every command it was asked to run
// with the binary and directory it ran from.
type treeMachine struct {
	mu       sync.Mutex
	listing  string
	trees    map[string]string // the text form, by --config
	jsons    map[string]string // the JSON form, by --config
	failures map[string]error  // by --config
	calls    []string
	limits   map[string]time.Duration // the time limit each command was given, by its first word
}

func (m *treeMachine) run(_ context.Context, name string, args []string, dir string, limit time.Duration) ([]byte, error) {
	m.mu.Lock()
	m.calls = append(m.calls, name+" "+strings.Join(args, " ")+" in "+dir)
	if m.limits == nil {
		m.limits = map[string]time.Duration{}
	}
	m.limits[args[0]] = limit
	m.mu.Unlock()
	if args[0] == "project" {
		return []byte(m.listing), nil
	}
	config := args[len(args)-1]
	if err := m.failures[config]; err != nil {
		return nil, err
	}
	if args[0] == "document" && args[1] == "tree" {
		if args[2] == "--json" {
			return []byte(m.jsons[config]), nil
		}
		return []byte(m.trees[config]), nil
	}
	return []byte(answer(`{` + supervised + `,"running":[],"working":[]}`)), nil
}

// boundListing is a project listing in which each project is bound to
// /repos/<id> and keeps its configuration there, and the project named
// unbound keeps a configuration but is bound to no repository.
func boundListing(home string, unbound string, ids ...string) string {
	projects := []map[string]any{}
	for _, id := range ids {
		project := map[string]any{"id": id, "configuration": "/repos/" + id + "/config.yaml"}
		if id != unbound {
			project["bound"] = true
			project["binding"] = map[string]string{"repository": "/repos/" + id}
		}
		projects = append(projects, project)
	}
	out, _ := json.Marshal(map[string]any{"home": home, "projects": projects})
	return string(out)
}

func TestDocumentsListsEveryFactoryWithItsTreeAndShowsTheOneThatCannotBeRead(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, DirectoryName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, DirectoryName, ConfigFile), []byte("leave_out:\n  - scratch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	alphaBinary := filepath.Join(t.TempDir(), "yoyo")
	if err := os.WriteFile(alphaBinary, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	machine := &treeMachine{
		listing: boundListing(home, "delta", "alpha", "beta", "gamma", "delta", "scratch"),
		trees: map[string]string{
			"/agents/alpha/config.yaml": "overview (overview): level 0, 2.0 KB of 16.0 KB, current\n  brief (brief): level 1, 5.0 KB of 16.0 KB, current\n\nthe tree check finds nothing wrong\n",
			"/repos/gamma/config.yaml":  "overview (overview): level 0, 1.0 KB of 16.0 KB, current\n",
		},
		jsons: map[string]string{
			"/agents/alpha/config.yaml": `{"tree":[{"id":"overview","children":[{"id":"brief"}]}],"report":{}}`,
			"/repos/gamma/config.yaml":  `{"tree":[{"id":"overview"}],"report":{}}`,
		},
		failures: map[string]error{
			"/repos/beta/config.yaml": errors.New("it exited with status 1: resolve product repository: no such directory"),
		},
	}
	readAt := time.Date(2026, 12, 22, 21, 0, 0, 0, time.UTC)
	reader := Reader{
		Self: "/usr/local/bin/yoyo",
		Run:  machine.run,
		Locate: func(id string) (Located, bool, error) {
			if id == "alpha" {
				return Located{Agent: "/agents/alpha.plist", Binary: alphaBinary, Config: "/agents/alpha/config.yaml"}, true, nil
			}
			return Located{}, false, nil
		},
		Now: func() time.Time { return readAt },
	}

	report, err := reader.Documents(context.Background(), LoadConfig, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(report.LeftOut, ",") != "scratch" || len(report.Factories) != 4 {
		t.Fatalf("report = %+v, want alpha, beta, gamma and delta with scratch left out", report)
	}
	alpha, beta, gamma, delta := report.Factories[0], report.Factories[1], report.Factories[2], report.Factories[3]
	if alpha.ID != "alpha" || alpha.Unread != "" || alpha.Binary != alphaBinary || alpha.BinaryFrom != FromLaunchAgent || !strings.Contains(alpha.Text, "brief (brief)") {
		t.Fatalf("alpha = %+v, want its tree read with its launch agent's binary", alpha)
	}
	// A factory whose tree cannot be read says why in words, and the others
	// still show.
	if beta.ID != "beta" || beta.Unread != "its document tree command failed: it exited with status 1: resolve product repository: no such directory" {
		t.Fatalf("beta = %+v, want the reason its tree could not be read", beta)
	}
	if gamma.ID != "gamma" || gamma.Unread != "" || gamma.BinaryFrom != FromDirector || gamma.Directory != "/repos/gamma" {
		t.Fatalf("gamma = %+v, want its tree read with the director's own binary from its repository", gamma)
	}
	// A factory bound to no repository has no documents to show, says so in
	// those words, and nothing is run for it.
	if delta.ID != "delta" || !delta.NoRepository || delta.Unread != WhyNoRepository {
		t.Fatalf("delta = %+v, want it shown as bound to no repository", delta)
	}
	// Each tree read is given the 60-second limit, twice a status read's.
	if machine.limits["document"] != TreeReadLimit || TreeReadLimit != 60*time.Second {
		t.Fatalf("a tree read was given %s, want %s", machine.limits["document"], 60*time.Second)
	}

	zone := time.FixedZone("PST", -8*3600)
	text := report.Render(zone)
	for _, want := range []string{
		"Left out by the director's configuration: scratch.",
		"\nalpha:\n  read at 2026-12-22 13:00:00 PST\n  from /repos/alpha\n\n" + machine.trees["/agents/alpha/config.yaml"] + "\nbeta: ",
		"\nbeta: its document tree could not be read\n",
		"  error: its document tree command failed: it exited with status 1",
		"\ngamma:\n",
		"  read with " + FromDirector + "\n\n" + machine.trees["/repos/gamma/config.yaml"] + "\ndelta: no documents to show\n",
		"  because " + WhyNoRepository + "\n",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("rendered report lacks %q:\n%s", want, text)
		}
	}

	report, err = reader.Documents(context.Background(), LoadConfig, true)
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Factories []struct {
			ID     string          `json:"id"`
			Unread string          `json:"unread"`
			Tree   json.RawMessage `json:"tree"`
		} `json:"factories"`
	}
	if err := json.Unmarshal(out, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Factories) != 4 ||
		string(decoded.Factories[0].Tree) != machine.jsons["/agents/alpha/config.yaml"] ||
		decoded.Factories[1].Unread == "" || decoded.Factories[1].Tree != nil ||
		string(decoded.Factories[2].Tree) != machine.jsons["/repos/gamma/config.yaml"] {
		t.Fatalf("--json = %s, want each factory's whole tree answer and beta's reason", out)
	}

	// Nothing but the listing and each factory's own read-only tree command
	// was run, and nothing for the project left out.
	for _, call := range machine.calls {
		if strings.Contains(call, "scratch") || strings.Contains(call, "delta") {
			t.Fatalf("a project left out or bound to no repository was read: %s", call)
		}
		if !strings.Contains(call, " project list --json ") && !strings.Contains(call, " document tree ") {
			t.Fatalf("the director ran %q, which is not the listing or a factory's document tree", call)
		}
	}
	for _, want := range []string{
		alphaBinary + " document tree --config /agents/alpha/config.yaml in /repos/alpha",
		"/usr/local/bin/yoyo document tree --json --config /repos/gamma/config.yaml in /repos/gamma",
	} {
		found := false
		for _, call := range machine.calls {
			found = found || call == want
		}
		if !found {
			t.Fatalf("calls %v lack %q", machine.calls, want)
		}
	}
}

func TestATreeAnswerThatCannotBeUsedIsNotReadable(t *testing.T) {
	cases := map[string]struct {
		asJSON bool
		answer string
		err    error
		want   string
	}{
		"not JSON":      {true, "overview (overview): level 0", nil, "its document tree command answered with something that is not JSON"},
		"nothing":       {false, "  \n", nil, "its document tree command printed nothing"},
		"older build":   {false, "", errors.New("it exited with status 2: Commands:"), "its build may be older than the `yoyo document tree` command"},
		"out of time":   {false, "", errors.New("it did not answer within 30s"), "its document tree command failed: it did not answer within 30s"},
		"launch broken": {false, "", nil, "names no --config path"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			reader := Reader{Self: "/usr/local/bin/yoyo", Run: func(context.Context, string, []string, string, time.Duration) ([]byte, error) {
				return []byte(c.answer), c.err
			}}
			if name == "launch broken" {
				reader.Locate = func(string) (Located, bool, error) {
					return Located{Agent: "/agents/calc.plist", Binary: "/bin/sh"}, true, nil
				}
			}
			project := Project{ID: "calc", Configuration: "/repos/calc/config.yaml"}
			project.Binding = &struct {
				Repository string `json:"repository"`
			}{Repository: "/repos/calc"}
			tree := reader.DocumentTree(context.Background(), project, c.asJSON)
			if !strings.Contains(tree.Unread, c.want) || tree.Tree != nil || tree.Text != "" {
				t.Fatalf("tree = %+v, want not readable with %q", tree, c.want)
			}
		})
	}
}

// The status reader and the documents reader reach a factory the one way:
// for the same launch agent, both run the same binary with the same
// configuration from the same directory.
func TestStatusAndDocumentsReachAFactoryTheSameWay(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "yoyo")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	machine := &treeMachine{trees: map[string]string{"/agents/calc/config.yaml": "overview (overview)\n"}}
	reader := Reader{
		Self: "/usr/local/bin/yoyo",
		Run:  machine.run,
		Locate: func(string) (Located, bool, error) {
			return Located{Agent: "/agents/calc.plist", Binary: binary, Config: "/agents/calc/config.yaml"}, true, nil
		},
	}
	project := Project{ID: "calc", Configuration: "/repos/calc/config.yaml"}
	project.Binding = &struct {
		Repository string `json:"repository"`
	}{Repository: "/repos/calc"}
	status := reader.Read(context.Background(), project)
	tree := reader.DocumentTree(context.Background(), project, false)
	if status.State != Idle || tree.Unread != "" {
		t.Fatalf("status %+v, tree %+v; want both read", status, tree)
	}
	if status.Binary != tree.Binary || status.BinaryFrom != tree.BinaryFrom || status.Directory != tree.Directory {
		t.Fatalf("status reached %s (%s) in %s, documents %s (%s) in %s; want the same", status.Binary, status.BinaryFrom, status.Directory, tree.Binary, tree.BinaryFrom, tree.Directory)
	}
	want := []string{
		binary + " status --json --config /agents/calc/config.yaml in /repos/calc",
		binary + " document tree --config /agents/calc/config.yaml in /repos/calc",
	}
	if strings.Join(machine.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls = %v, want %v", machine.calls, want)
	}
	// The one way of reaching a factory runs each command under the time
	// limit it is given: 30 seconds for status, 60 for a document tree.
	if machine.limits["status"] != ReadLimit || machine.limits["document"] != TreeReadLimit {
		t.Fatalf("limits = %v, want status %s and document tree %s", machine.limits, ReadLimit, TreeReadLimit)
	}
}

// Every command the director runs in a factory goes through Reader.Command,
// which runs it the way Reach found: only Command, and Projects, which runs
// the director's own binary to list the factories, call the runner directly.
func TestEveryFactoryCommandGoesThroughTheOneWayOfReachingIt(t *testing.T) {
	allowed := map[string]bool{"Command": true, "Projects": true}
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
		for _, decl := range parsed.Decls {
			function, ok := decl.(*ast.FuncDecl)
			if !ok || function.Body == nil || allowed[function.Name.Name] {
				continue
			}
			ast.Inspect(function.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				if selector, ok := call.Fun.(*ast.SelectorExpr); ok && selector.Sel.Name == "Run" {
					if inner, ok := selector.X.(*ast.Ident); ok && inner.Name == "r" {
						t.Errorf("%s: %s runs a command with r.Run; run a factory's command with Reader.Command", file, function.Name.Name)
					}
				}
				return true
			})
		}
	}
}

// A factory kept in the earlier home with nothing naming its repository is
// shown with that reason, not as an error, and nothing is run for it.
func TestATreeKeptInTheEarlierHomeIsShownWithItsReasonNotAsAnError(t *testing.T) {
	machine := &treeMachine{}
	reader := Reader{Self: "/usr/local/bin/yoyo", Run: machine.run}
	tree := reader.DocumentTree(context.Background(), Project{ID: "old", Earlier: true}, false)
	if !tree.EarlierHome || tree.Unread != WhyEarlierHomeTree || len(machine.calls) != 0 {
		t.Fatalf("tree = %+v, calls %v; want it kept in the earlier home with nothing run", tree, machine.calls)
	}
	text := DocumentsReport{Factories: []DocumentTree{tree}}.Render(time.UTC)
	if !strings.Contains(text, "  because "+WhyEarlierHomeTree+"\n") || strings.Contains(text, "error:") {
		t.Fatalf("rendered:\n%s", text)
	}
}

// The tree is printed byte for byte as the factory printed it, under the
// factory's name, with only a newline added where the factory did not end on
// one.
func TestATreeIsPrintedByteForByteAsTheFactoryPrintedIt(t *testing.T) {
	for name, printed := range map[string]string{
		"ends on a newline":    "overview (overview): level 0\n  brief (brief): level 1\n\nthe tree check finds nothing wrong\n\n",
		"ends on no newline":   "overview (overview): level 0\n\tindented with a tab",
		"lines starting blank": "\n\n  overview (overview)\n",
	} {
		t.Run(name, func(t *testing.T) {
			report := DocumentsReport{Factories: []DocumentTree{{ID: "calc", ReadAt: time.Unix(0, 0), Directory: "/repos/calc", Text: printed}, {ID: "next", Unread: "x"}}}
			text := report.Render(time.UTC)
			head := "\ncalc:\n  read at 1970-01-01 00:00:00 UTC\n  from /repos/calc\n\n"
			start := strings.Index(text, head)
			if start < 0 {
				t.Fatalf("rendered report lacks the factory's heading:\n%s", text)
			}
			body := text[start+len(head):]
			body = body[:strings.Index(body, "\nnext: ")]
			want := printed
			if !strings.HasSuffix(want, "\n") {
				want += "\n"
			}
			if body != want {
				t.Fatalf("printed tree = %q, want the factory's own %q", body, want)
			}
		})
	}
}
