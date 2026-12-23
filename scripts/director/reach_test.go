package director

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// calls is, for each function in the files read, every name it calls: the
// selector of a method or a package's function, or a plain function's name.
// A function is named by its receiver's type and its own name, as
// "Reader.Command", or by its name alone.
func calls(t *testing.T, paths ...string) map[string]map[string]bool {
	t.Helper()
	found := map[string]map[string]bool{}
	files := token.NewFileSet()
	for _, path := range paths {
		parsed, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range parsed.Decls {
			function, ok := decl.(*ast.FuncDecl)
			if !ok || function.Body == nil {
				continue
			}
			name := function.Name.Name
			if function.Recv != nil {
				name = receiverName(function.Recv.List[0].Type) + "." + name
			}
			called := map[string]bool{}
			ast.Inspect(function.Body, func(node ast.Node) bool {
				switch node := node.(type) {
				case *ast.CallExpr:
					switch fun := node.Fun.(type) {
					case *ast.SelectorExpr:
						called[fun.Sel.Name] = true
						if pkg, ok := fun.X.(*ast.Ident); ok {
							called[pkg.Name+"."+fun.Sel.Name] = true
						}
					case *ast.Ident:
						called[fun.Name] = true
					}
				case *ast.CompositeLit:
					if selector, ok := node.Type.(*ast.SelectorExpr); ok {
						if pkg, ok := selector.X.(*ast.Ident); ok {
							called[pkg.Name+"."+selector.Sel.Name+"{}"] = true
						}
					}
				}
				return true
			})
			found[name] = called
		}
	}
	return found
}

// receiverName is a method receiver's type name, with any pointer and type
// parameters taken off.
func receiverName(receiver ast.Expr) string {
	switch receiver := receiver.(type) {
	case *ast.StarExpr:
		return receiverName(receiver.X)
	case *ast.IndexExpr:
		return receiverName(receiver.X)
	case *ast.IndexListExpr:
		return receiverName(receiver.X)
	case *ast.Ident:
		return receiver.Name
	}
	return "?"
}

func withCall(functions map[string]map[string]bool, name string) []string {
	var callers []string
	for function, called := range functions {
		if called[name] {
			callers = append(callers, function)
		}
	}
	slices.Sort(callers)
	return callers
}

func checkOneReach(t *testing.T, _ *world) {
	repository := filepath.Join("..", "..")
	sources, err := filepath.Glob(filepath.Join(repository, "internal", "director", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	sources = slices.DeleteFunc(sources, func(path string) bool { return strings.HasSuffix(path, "_test.go") })
	functions := calls(t, sources...)
	// Only Reader.Command runs a command in a factory. Reader.Projects runs
	// the director's own binary to list the factories, Teller.Tell runs the
	// desktop notification, and RunCommand is the process runner a Reader is
	// given, which knows nothing of factories.
	if runs := withCall(functions, "Run"); !reflect.DeepEqual(runs, []string{"Reader.Command", "Reader.Projects", "RunCommand", "Teller.Tell"}) {
		t.Fatalf("the functions in internal/director that run a command are %v", runs)
	}
	for _, start := range []string{"exec.Command", "exec.CommandContext", "os.StartProcess", "execution.Command{}"} {
		if starters := withCall(functions, start); len(starters) > 0 && !reflect.DeepEqual(starters, []string{"RunCommand"}) {
			t.Fatalf("%v start a process with %s", starters, start)
		}
	}
	// Every reader of a factory goes through it.
	for function, through := range map[string]string{
		"Reader.Read":         "Command", // the status command, and the watch below
		"Reader.ReadAll":      "Read",
		"Reader.Status":       "ReadAll",
		"Reader.Waiting":      "Status",
		"Watch.read":          "Read",
		"Reader.DocumentTree": "Command",
		"Reader.Documents":    "DocumentTree",
		"Updater.ask":         "Command",
		"Reader.AskLive":      "Command", // the pick
		"Reader.File":         "Command", // yoyo part ask
		"Reader.ReadHandling": "Command",
		"Reader.Held":         "Command",
		"AI.factoryStatus":    "Read",
		"AI.factoryJSON":      "Command",
		"Reader.ReachNamed":   "Reach",
		"Reader.Command":      "Run",
		"Updater.follow":      "Reach",
	} {
		if !functions[function][through] {
			t.Fatalf("%s does not call %s", function, through)
		}
	}
	commands := calls(t, filepath.Join(repository, "internal", "cli", "director.go"), filepath.Join(repository, "internal", "cli", "keptstanding.go"))
	for function, through := range map[string]string{
		"directorStatus": "Status", "directorWaiting": "Waiting", "directorDocuments": "Documents", "directorUpdate": "Update", "newOtherFactoryChecks": "AskLive",
	} {
		if !commands[function][through] {
			t.Fatalf("%s does not call %s", function, through)
		}
	}
	// Nothing that reaches another factory through the director starts a
	// process or reads a launch agent itself. A factory's own commands, such
	// as `yoyo update` reading its own launch agent, do not import it.
	var reaching []string
	_ = filepath.WalkDir(filepath.Join(repository, "internal"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
			filepath.Base(filepath.Dir(path)) == "director" {
			return err
		}
		content, readErr := os.ReadFile(path)
		if readErr == nil && strings.Contains(string(content), `"github.com/mason-bryant/yoyodyne/internal/director"`) {
			reaching = append(reaching, path)
		}
		return readErr
	})
	if len(reaching) == 0 {
		t.Fatal("no code outside internal/director imports it")
	}
	others := calls(t, reaching...)
	for _, start := range []string{"exec.Command", "exec.CommandContext", "os.StartProcess", "execution.Command{}", "director.LaunchAgent", "director.RunCommand", "launchd.ProgramArguments", "launchd.AgentFor"} {
		if starters := withCall(others, start); len(starters) > 0 {
			t.Errorf("%v, outside internal/director, call %s", starters, start)
		}
	}
}
