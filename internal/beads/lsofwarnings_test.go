package beads

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Every use of lsof, in the code, the tests and the scripts, passes -w. Without
// it lsof warns on its error output about any network drive it cannot look at,
// whatever it was asked, and a reader that takes that text for a failure stops
// working while the drive is mounted.
func TestEveryUseOfLsofPassesW(t *testing.T) {
	t.Parallel()
	root := batchedShowModuleRoot(t)
	files := token.NewFileSet()
	var refused []string
	uses := 0
	err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); file != root && (strings.HasPrefix(name, ".") || name == "vendor" || name == "testdata" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		relative, _ := filepath.Rel(root, file)
		var without []int
		switch {
		// This file's own samples leave -w out on purpose.
		case entry.Name() == "lsofwarnings_test.go":
			return nil
		case strings.HasSuffix(file, ".go"):
			parsed, err := parser.ParseFile(files, file, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			var found int
			found, without = lsofUses(files, parsed)
			uses += found
		case strings.HasSuffix(file, ".sh") || entry.Name() == "Makefile":
			content, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			for index, line := range strings.Split(string(content), "\n") {
				if shellLsofWithoutW(line) {
					without = append(without, index+1)
				}
			}
		}
		for _, line := range without {
			refused = append(refused, filepath.ToSlash(relative)+":"+strconv.Itoa(line))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if uses == 0 {
		t.Error("no use of lsof was found, so this check no longer reads the code that runs it")
	}
	if len(refused) > 0 {
		t.Errorf("these run lsof without \"-w\" written as an argument of its own where lsof is named, so a mounted network drive puts a warning in their answer; -w also hides that a directory given to +d or +D could not be read, so name files where that matters (internal/beads/exportcleanup.go):\n%s", strings.Join(refused, "\n"))
	}
}

// The check has to recognise the shapes a use of lsof is written in and pass
// what is not one, or it would pass everything.
func TestLsofUsesFindsEachShape(t *testing.T) {
	t.Parallel()
	const source = `package sample

func calls() {
	_ = execution.Command{Name: "lsof", Args: []string{"-nP"}}                         // line 4
	_ = execution.Command{Name: "lsof", Args: append([]string{"-nP"}, paths...)}       // line 5
	_ = execution.Command{Name: "lsof", Args: args}                                    // line 6
	_ = execution.Command{Name: "lsof"}                                                // line 7
	_ = exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", file)                        // line 8
	_ = exec.Command("lsof", args...)                                                  // line 9
	_ = "kill $(lsof -t file)"                                                         // line 10
	_ = exec.Command("sh", "-c", "lsof -nP +d /tmp | grep x -w")                       // line 11

	_ = execution.Command{Name: "lsof", Args: []string{"-nP", "-w"}}
	_ = execution.Command{Name: "lsof", Args: append([]string{"-w"}, args...)}
	_ = exec.Command("lsof", append([]string{"-w"}, args...)...)
	_ = "kill $(lsof -w -t file)"
	_, _ = exec.LookPath("lsof")
	_ = command.Name != "lsof"
	_ = "lsof could not be run"
}

func written(file string) {
	args := []string{"-w", "-n"}
	args = append(args, file)
	_ = execution.Command{Name: "lsof", Args: args}
}
`
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, "sample.go", source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	uses, without := lsofUses(files, parsed)
	if want := []int{4, 5, 6, 7, 8, 9, 10, 11}; uses != 13 || !slices.Equal(without, want) {
		t.Fatalf("lsofUses() = %d uses, without -w on lines %v; want 13 and %v", uses, without, want)
	}
}

// lsofUses counts the places a file runs lsof, and gives the line of each that
// does not write -w out: in the arguments themselves, or in the slice a
// variable passed as them is first given in the same function. A place is a
// command literal whose Name is lsof, a call to exec's Command or
// CommandContext, or a shell command written out in a string.
func lsofUses(files *token.FileSet, parsed *ast.File) (int, []int) {
	uses := 0
	var without []int
	note := func(at token.Pos, passes bool) {
		uses++
		if !passes {
			without = append(without, files.Position(at).Line)
		}
	}
	for _, declaration := range parsed.Decls {
		assigned := map[string]ast.Expr{}
		ast.Inspect(declaration, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.AssignStmt:
				if node.Tok == token.DEFINE && len(node.Lhs) == len(node.Rhs) {
					for index, left := range node.Lhs {
						if name, ok := left.(*ast.Ident); ok {
							assigned[name.Name] = node.Rhs[index]
						}
					}
				}
			case *ast.CompositeLit:
				var named bool
				var args ast.Expr
				for _, element := range node.Elts {
					pair, ok := element.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					key, _ := pair.Key.(*ast.Ident)
					switch {
					case key != nil && key.Name == "Name":
						named = namesLsof(pair.Value)
					case key != nil && key.Name == "Args":
						args = pair.Value
					}
				}
				if named {
					note(node.Pos(), writesW(args, assigned))
				}
			case *ast.CallExpr:
				selector, ok := node.Fun.(*ast.SelectorExpr)
				if !ok || (selector.Sel.Name != "Command" && selector.Sel.Name != "CommandContext") {
					return true
				}
				if at := slices.IndexFunc(node.Args, namesLsof); at >= 0 {
					note(node.Pos(), slices.ContainsFunc(node.Args[at+1:], func(arg ast.Expr) bool { return writesW(arg, assigned) }))
				}
			case *ast.BasicLit:
				if text, ok := writtenString(node); ok && shellLsof.MatchString(text) {
					note(node.Pos(), !shellLsofWithoutW(text))
				}
			}
			return true
		})
	}
	return uses, without
}

func namesLsof(expression ast.Expr) bool {
	text, ok := writtenString(expression)
	return ok && path.Base(text) == "lsof"
}

// writesW reports whether an argument, or the slice it is or grows from, has -w
// written in it.
func writesW(expression ast.Expr, assigned map[string]ast.Expr) bool {
	switch expression := expression.(type) {
	case *ast.BasicLit:
		text, _ := writtenString(expression)
		return text == "-w"
	case *ast.CompositeLit:
		return slices.ContainsFunc(expression.Elts, func(element ast.Expr) bool { return writesW(element, nil) })
	case *ast.CallExpr:
		name, ok := expression.Fun.(*ast.Ident)
		return ok && name.Name == "append" && slices.ContainsFunc(expression.Args, func(arg ast.Expr) bool { return writesW(arg, assigned) })
	case *ast.Ident:
		return assigned != nil && writesW(assigned[expression.Name], nil)
	}
	return false
}

// shellLsof is lsof followed by its options in a shell command, which prose
// about lsof is not.
var shellLsof = regexp.MustCompile(`\blsof((?:\s+[-+]\S+)+)`)

func shellLsofWithoutW(text string) bool {
	return slices.ContainsFunc(shellLsof.FindAllStringSubmatch(text, -1), func(use []string) bool {
		return !slices.Contains(strings.Fields(use[1]), "-w")
	})
}
