package composition

// GitHub runs this repository's checks on Ubuntu, and a developer run runs its
// own inside a sandbox, so a test that skips itself off macOS or inside a
// sandbox runs in neither place. `make test-macos` runs the Makefile's
// MACOS_TEST_PACKAGES on macOS outside a sandbox before anything lands, which
// makes it the one place such a test runs. The test below finds every package
// holding one and fails when the list leaves it out.

import (
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Every package with a test that runs only on macOS, or only outside a
// sandbox, is among the packages `make test-macos` runs whole.
func TestEveryPackageWhoseTestsSkipOffMacOSOrInASandboxIsAMacOSTestPackage(t *testing.T) {
	t.Parallel()

	makefile, err := os.ReadFile(filepath.Join(repositoryRoot, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	listed := makeList(t, string(makefile), "MACOS_TEST_PACKAGES")
	found, err := macOSOnlyTests(repositoryRoot)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(slices.Collect(maps.Keys(found)), "./internal/checks") {
		t.Fatalf("found no test in ./internal/checks that skips off macOS or in a sandbox, so this check has stopped seeing the kind of test it is for; found %v", found)
	}
	for _, problem := range missingMacOSTestPackages(found, listed) {
		t.Error(problem)
	}
}

// The check fails, naming the package and the test that put it there, for each
// kind of test it looks for when that package is missing from the list, and
// passes once the list names it. A package whose tests skip for any other
// reason is not asked for.
func TestTheMacOSTestPackageCheckNamesAMissingPackage(t *testing.T) {
	t.Parallel()

	root := writeFixture(t, map[string]string{
		"go.mod": "module example\n",
		"internal/offmac/a_test.go": `package offmac

import (
	"runtime"
	"testing"
)

func TestOnlyOnMacOS(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
}
`,
		"internal/sandboxed/a_test.go": `package sandboxed

import "testing"

const refusal = "this process is inside a sandbox already"

func TestOutsideASandbox(t *testing.T) {
	if err := start(); err != nil {
		t.Skipf("%s: %v", refusal, err)
	}
}

func start() error { return nil }
`,
		"internal/darwinfile/a_darwin_test.go": "package darwinfile\n\nimport \"testing\"\n\nfunc TestTerminal(t *testing.T) {}\n",
		"internal/taggedfile/a_test.go":        "//go:build darwin\n\npackage taggedfile\n\nimport \"testing\"\n\nfunc TestKeychain(t *testing.T) {}\n",
		"internal/unix/a_test.go":              "//go:build unix\n\npackage unix\n\nimport \"testing\"\n\nfunc TestSignals(t *testing.T) {}\n",
		"internal/ordinary/a_test.go": `package ordinary

import (
	"os/exec"
	"runtime"
	"testing"
)

func TestNeedsGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	if runtime.GOOS == "windows" {
		t.Skip("no shell")
	}
}
`,
		"internal/ordinary/testdata/a_test.go": "package fixture\n\nimport \"testing\"\n\nfunc TestIgnored(t *testing.T) { t.Skip(\"inside a sandbox\") }\n",
	})
	found, err := macOSOnlyTests(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"./internal/darwinfile", "./internal/offmac", "./internal/sandboxed", "./internal/taggedfile"}
	got := slices.Sorted(maps.Keys(found))
	if !slices.Equal(got, want) {
		t.Fatalf("packages found = %q, want %q (%v)", got, want, found)
	}

	problems := missingMacOSTestPackages(found, []string{"./internal/offmac", "./internal/darwinfile", "./internal/taggedfile"})
	if len(problems) != 1 || !strings.Contains(problems[0], "./internal/sandboxed ") || !strings.Contains(problems[0], "TestOutsideASandbox") || !strings.Contains(problems[0], "MACOS_TEST_PACKAGES") {
		t.Fatalf("with ./internal/sandboxed missing, problems = %q, want one naming the package, its test, and the list", problems)
	}
	if problems := missingMacOSTestPackages(found, want); len(problems) != 0 {
		t.Fatalf("with every package listed, problems = %q, want none", problems)
	}
}

// missingMacOSTestPackages is one problem for each package found that the
// listed packages leave out, in order of package.
func missingMacOSTestPackages(found map[string][]string, listed []string) []string {
	var problems []string
	for _, pkg := range slices.Sorted(maps.Keys(found)) {
		if slices.Contains(listed, pkg) {
			continue
		}
		problems = append(problems, fmt.Sprintf("%s has tests that run only on macOS or only outside a sandbox (%s), "+
			"and MACOS_TEST_PACKAGES in the Makefile does not name it, so neither GitHub's Linux checks nor a developer run's "+
			"sandboxed checks run them; add %s to MACOS_TEST_PACKAGES", pkg, strings.Join(found[pkg], "; "), pkg))
	}
	return problems
}

// macOSOnlyTests is every package under root, as ./dir, with a test that runs
// only on macOS or only outside a sandbox, each with where and why. Read from
// the source, such a test is one of:
//
//   - a test file whose build constraint holds on macOS and not on Linux;
//   - a Skip, Skipf or SkipNow inside an if whose condition compares
//     runtime.GOOS with "darwin";
//   - a Skip, Skipf or SkipNow whose message says "sandbox", in a string
//     written in the call or in a constant of the same package it names.
//
// testdata and directories starting with "." or "_" are not Go packages and
// are passed over, as go test passes over them.
func macOSOnlyTests(root string) (map[string][]string, error) {
	type parsed struct {
		dir  string
		name string
		file *ast.File
	}
	var files []parsed
	constants := map[string]map[string]string{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); path != root && (name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return err
		}
		dir := "./" + filepath.ToSlash(rel)
		files = append(files, parsed{dir: dir, name: filepath.Base(path), file: file})
		if constants[dir] == nil {
			constants[dir] = map[string]string{}
		}
		for name, value := range stringConstants(file) {
			constants[dir][name] = value
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// A package's non-test files can declare the constant a message names.
	for dir := range constants {
		sources, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(dir), "*.go"))
		for _, source := range sources {
			if strings.HasSuffix(source, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(fset, source, nil, 0)
			if err != nil {
				return nil, err
			}
			for name, value := range stringConstants(file) {
				if _, ok := constants[dir][name]; !ok {
					constants[dir][name] = value
				}
			}
		}
	}

	found := map[string][]string{}
	for _, f := range files {
		if macOSOnlyFile(f.name, f.file) {
			found[f.dir] = append(found[f.dir], f.name+" is built only on macOS")
		}
		for _, reason := range macOSOnlySkips(fset, f.file, constants[f.dir]) {
			found[f.dir] = append(found[f.dir], f.name+": "+reason)
		}
	}
	for dir := range found {
		sort.Strings(found[dir])
	}
	return found, nil
}

// macOSOnlyFile says whether a test file is built on macOS and not on Linux,
// by its name's suffix or its //go:build line.
func macOSOnlyFile(name string, file *ast.File) bool {
	if strings.HasSuffix(name, "_darwin_test.go") {
		return true
	}
	for _, group := range file.Comments {
		if group.Pos() >= file.Package {
			break
		}
		for _, comment := range group.List {
			if !constraint.IsGoBuild(comment.Text) {
				continue
			}
			expr, err := constraint.Parse(comment.Text)
			if err != nil {
				continue
			}
			on := func(goos string) bool {
				return expr.Eval(func(tag string) bool {
					return tag == goos || tag == "unix" || tag == "gc"
				})
			}
			return on("darwin") && !on("linux")
		}
	}
	return false
}

// macOSOnlySkips is, for each test function in the file with a skip that
// holds off macOS or in a sandbox, the function and why.
func macOSOnlySkips(fset *token.FileSet, file *ast.File, constants map[string]string) []string {
	var reasons []string
	for _, decl := range file.Decls {
		function, ok := decl.(*ast.FuncDecl)
		if !ok || function.Body == nil {
			continue
		}
		var why []string
		var conditions []ast.Expr
		var visit func(node ast.Node) bool
		visit = func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.IfStmt:
				if node.Init != nil {
					ast.Inspect(node.Init, visit)
				}
				ast.Inspect(node.Cond, visit)
				conditions = append(conditions, node.Cond)
				ast.Inspect(node.Body, visit)
				if node.Else != nil {
					ast.Inspect(node.Else, visit)
				}
				conditions = conditions[:len(conditions)-1]
				return false
			case *ast.CallExpr:
				selector, ok := node.Fun.(*ast.SelectorExpr)
				if !ok || (selector.Sel.Name != "Skip" && selector.Sel.Name != "Skipf" && selector.Sel.Name != "SkipNow") {
					return true
				}
				line := fset.Position(node.Pos()).Line
				if slices.ContainsFunc(conditions, comparesGOOSWithDarwin) {
					why = append(why, fmt.Sprintf("line %d skips off macOS", line))
				} else if strings.Contains(strings.ToLower(messageOf(node, constants)), "sandbox") {
					why = append(why, fmt.Sprintf("line %d skips in a sandbox", line))
				}
			}
			return true
		}
		ast.Inspect(function.Body, visit)
		if len(why) > 0 {
			reasons = append(reasons, function.Name.Name+" ("+strings.Join(why, ", ")+")")
		}
	}
	return reasons
}

// comparesGOOSWithDarwin says whether an if's condition compares runtime.GOOS
// with "darwin" anywhere in it.
func comparesGOOSWithDarwin(condition ast.Expr) bool {
	found := false
	ast.Inspect(condition, func(node ast.Node) bool {
		binary, ok := node.(*ast.BinaryExpr)
		if !ok || (binary.Op != token.EQL && binary.Op != token.NEQ) {
			return true
		}
		if (isGOOS(binary.X) && isDarwin(binary.Y)) || (isGOOS(binary.Y) && isDarwin(binary.X)) {
			found = true
		}
		return !found
	})
	return found
}

func isGOOS(expr ast.Expr) bool {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "GOOS" {
		return false
	}
	pkg, ok := selector.X.(*ast.Ident)
	return ok && pkg.Name == "runtime"
}

func isDarwin(expr ast.Expr) bool {
	literal, ok := expr.(*ast.BasicLit)
	return ok && literal.Kind == token.STRING && literal.Value == `"darwin"`
}

// messageOf is the text a skip call is given: every string written in its
// arguments, and every constant of the package they name.
func messageOf(call *ast.CallExpr, constants map[string]string) string {
	var message strings.Builder
	for _, argument := range call.Args {
		ast.Inspect(argument, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.BasicLit:
				if node.Kind == token.STRING {
					if value, err := strconv.Unquote(node.Value); err == nil {
						message.WriteString(value + " ")
					}
				}
			case *ast.Ident:
				if value, ok := constants[node.Name]; ok {
					message.WriteString(value + " ")
				}
			}
			return true
		})
	}
	return message.String()
}

// stringConstants is every constant in the file whose value is written as one
// string or strings joined with +.
func stringConstants(file *ast.File) map[string]string {
	constants := map[string]string{}
	for _, decl := range file.Decls {
		general, ok := decl.(*ast.GenDecl)
		if !ok || general.Tok != token.CONST {
			continue
		}
		for _, spec := range general.Specs {
			values, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range values.Names {
				if i >= len(values.Values) {
					break
				}
				var text strings.Builder
				ast.Inspect(values.Values[i], func(node ast.Node) bool {
					if literal, ok := node.(*ast.BasicLit); ok && literal.Kind == token.STRING {
						if value, err := strconv.Unquote(literal.Value); err == nil {
							text.WriteString(value)
						}
					}
					return true
				})
				if text.Len() > 0 {
					constants[name.Name] = text.String()
				}
			}
		}
	}
	return constants
}
