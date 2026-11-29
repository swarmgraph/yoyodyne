package composition

// GitHub runs this repository's checks on Ubuntu, and a developer run runs its
// own inside a sandbox, so a test that skips itself off macOS or inside a
// sandbox runs in neither place. `make test-macos` runs the packages the
// Makefile's MACOS_TEST_PACKAGES names whole, and the tests its MACOS_TESTS
// names, on macOS outside a sandbox before anything lands, which makes it the
// one place such a test runs. The test below finds every such test and fails,
// naming the package and the test, when neither list covers it.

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

// Every test that runs only on macOS, or only outside a sandbox, is one
// `make test-macos` runs: its package is in MACOS_TEST_PACKAGES, or the test is
// named in MACOS_TESTS. Every name MACOS_TESTS gives is a test its package has.
func TestEveryPackageWhoseTestsSkipOffMacOSOrInASandboxIsAMacOSTestPackage(t *testing.T) {
	t.Parallel()

	makefile, err := os.ReadFile(filepath.Join(repositoryRoot, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	whole := makeList(t, string(makefile), "MACOS_TEST_PACKAGES")
	named, err := macOSTestNames(makeList(t, string(makefile), "MACOS_TESTS"))
	if err != nil {
		t.Fatal(err)
	}
	for pkg, names := range named {
		declared := testFunctions(t, pkg)
		for name := range names {
			if !declared[name] {
				t.Errorf("MACOS_TESTS in the Makefile runs %s in %s, which has no such test", name, pkg)
			}
		}
	}
	found, err := macOSOnlyTests(repositoryRoot)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(slices.Collect(maps.Keys(found)), "./internal/checks") {
		t.Fatalf("found no test in ./internal/checks that skips off macOS or in a sandbox, so this check has stopped seeing the kind of test it is for; found %v", found)
	}
	for _, problem := range missingMacOSTests(found, whole, named) {
		t.Error(problem)
	}
}

// The check fails, naming the package and the test that put it there, for each
// kind of test it looks for when neither list covers it, and passes once one
// does. A package listed by name passes only when every such test in it is
// named. A package whose tests skip for any other reason is not asked for.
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

func TestAlsoOutsideASandbox(t *testing.T) {
	if err := start(); err != nil {
		t.Skip("a sandbox refused it")
	}
}

func TestAnywhere(t *testing.T) {}

func start() error { return nil }
`,
		"internal/helper/a_test.go": `package helper

import "testing"

func TestThroughAHelper(t *testing.T) { restricted(t) }

func restricted(t *testing.T) {
	t.Skip("inside a sandbox already")
}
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
	want := []string{"./internal/darwinfile", "./internal/helper", "./internal/offmac", "./internal/sandboxed", "./internal/taggedfile"}
	got := slices.Sorted(maps.Keys(found))
	if !slices.Equal(got, want) {
		t.Fatalf("packages found = %q, want %q (%v)", got, want, found)
	}
	byName := func(entries ...string) map[string]map[string]bool {
		t.Helper()
		named, err := macOSTestNames(entries)
		if err != nil {
			t.Fatal(err)
		}
		return named
	}
	others := []string{"./internal/offmac", "./internal/darwinfile", "./internal/taggedfile", "./internal/helper"}

	// A package neither list names fails, naming its tests.
	problems := missingMacOSTests(found, others, nil)
	if len(problems) != 2 || !strings.Contains(problems[0], "./internal/sandboxed") || !strings.Contains(problems[0], "TestAlsoOutsideASandbox") ||
		!strings.Contains(problems[1], "TestOutsideASandbox") || !strings.Contains(problems[0], "MACOS_TEST_PACKAGES") {
		t.Fatalf("with ./internal/sandboxed in neither list, problems = %q, want one for each of its two tests, naming the package, the test, and the lists", problems)
	}
	// A package listed by name that leaves one of its tests out fails, naming
	// that test and only that test.
	problems = missingMacOSTests(found, others, byName(`./internal/sandboxed='^(TestOutsideASandbox|TestAnywhere)$$'`))
	if len(problems) != 1 || !strings.Contains(problems[0], "./internal/sandboxed") || !strings.Contains(problems[0], "TestAlsoOutsideASandbox") || !strings.Contains(problems[0], "MACOS_TESTS") {
		t.Fatalf("with ./internal/sandboxed listed by name without TestAlsoOutsideASandbox, problems = %q, want one naming the package and that test", problems)
	}
	// A package listed by name with every such test named passes.
	if problems := missingMacOSTests(found, others, byName(`./internal/sandboxed='^(TestOutsideASandbox|TestAlsoOutsideASandbox)$$'`)); len(problems) != 0 {
		t.Fatalf("with every such test in ./internal/sandboxed named, problems = %q, want none", problems)
	}
	// A package listed whole passes.
	if problems := missingMacOSTests(found, want, nil); len(problems) != 0 {
		t.Fatalf("with every package listed whole, problems = %q, want none", problems)
	}
	// A file built only on macOS, or a skip in a helper, names no one test, so
	// naming tests in its package does not cover it.
	problems = missingMacOSTests(found, []string{"./internal/offmac", "./internal/sandboxed", "./internal/taggedfile"},
		byName(`./internal/darwinfile='^TestTerminal$$'`, `./internal/helper='^TestThroughAHelper$$'`))
	if len(problems) != 2 || !strings.Contains(problems[0], "./internal/darwinfile") || !strings.Contains(problems[1], "./internal/helper") ||
		!strings.Contains(problems[0], "whole") || !strings.Contains(problems[1], "whole") {
		t.Fatalf("with a macOS-only file and a helper's skip covered only by name, problems = %q, want one for each asking for the package whole", problems)
	}
}

// macOSOnlyTest is one thing in a package that runs only on macOS or only
// outside a sandbox. Test is the test function it is in, which MACOS_TESTS can
// name; it is empty for a whole file built only on macOS and for a skip in a
// helper, which only listing the package whole covers.
type macOSOnlyTest struct {
	Test  string
	Where string
}

// missingMacOSTests is one problem for each test found that neither the
// packages run whole nor the tests named by package cover, in order of package.
func missingMacOSTests(found map[string][]macOSOnlyTest, whole []string, named map[string]map[string]bool) []string {
	var problems []string
	for _, pkg := range slices.Sorted(maps.Keys(found)) {
		if slices.Contains(whole, pkg) {
			continue
		}
		for _, test := range found[pkg] {
			switch {
			case test.Test == "":
				problems = append(problems, fmt.Sprintf("%s: %s runs only on macOS or only outside a sandbox and is no single test "+
					"MACOS_TESTS could name, and MACOS_TEST_PACKAGES in the Makefile does not run %s whole, so neither GitHub's Linux "+
					"checks nor a developer run's sandboxed checks run it; add %s to MACOS_TEST_PACKAGES", pkg, test.Where, pkg, pkg))
			case !named[pkg][test.Test]:
				problems = append(problems, fmt.Sprintf("%s: %s (%s) runs only on macOS or only outside a sandbox, and neither "+
					"MACOS_TEST_PACKAGES nor MACOS_TESTS in the Makefile runs it, so neither GitHub's Linux checks nor a developer run's "+
					"sandboxed checks do; add %s to MACOS_TEST_PACKAGES, or %s to its package's entry in MACOS_TESTS",
					pkg, test.Test, test.Where, pkg, test.Test))
			}
		}
	}
	return problems
}

// macOSTestNames is MACOS_TESTS as the Makefile runs it: each package with the
// names its -run pattern lists, joined across the package's entries. A pattern
// has to be an anchored list of test names, as in DOCUMENT_TESTS, so that what
// it runs can be read without running it.
func macOSTestNames(entries []string) (map[string]map[string]bool, error) {
	named := map[string]map[string]bool{}
	for _, entry := range entries {
		pkg, pattern, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, fmt.Errorf("MACOS_TESTS entry %q is not package=pattern", entry)
		}
		pattern = strings.ReplaceAll(strings.Trim(pattern, "'"), "$$", "$")
		inner, ok := strings.CutPrefix(pattern, "^(")
		if inner, ok = strings.CutSuffix(inner, ")$"); !ok {
			inner, ok = strings.CutPrefix(pattern, "^")
			if inner, ok = strings.CutSuffix(inner, "$"); !ok || strings.ContainsAny(inner, "(|)") {
				return nil, fmt.Errorf("MACOS_TESTS runs %q in %s, which is not an anchored list of test names", pattern, pkg)
			}
		}
		if named[pkg] == nil {
			named[pkg] = map[string]bool{}
		}
		for _, name := range strings.Split(inner, "|") {
			named[pkg][name] = true
		}
	}
	return named, nil
}

// macOSOnlyTests is every package under root, as ./dir, with a test that runs
// only on macOS or only outside a sandbox, each with its test and where. Read
// from the source, such a test is one of:
//
//   - a test file whose build constraint holds on macOS and not on Linux;
//   - a Skip, Skipf or SkipNow inside an if whose condition compares
//     runtime.GOOS with "darwin";
//   - a Skip, Skipf or SkipNow whose message says "sandbox", in a string
//     written in the call or in a constant of the same package it names.
//
// testdata and directories starting with "." or "_" are not Go packages and
// are passed over, as go test passes over them.
func macOSOnlyTests(root string) (map[string][]macOSOnlyTest, error) {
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

	found := map[string][]macOSOnlyTest{}
	for _, f := range files {
		if macOSOnlyFile(f.name, f.file) {
			found[f.dir] = append(found[f.dir], macOSOnlyTest{Where: f.name + " is built only on macOS"})
		}
		for _, test := range macOSOnlySkips(fset, f.file, constants[f.dir]) {
			test.Where = f.name + " " + test.Where
			found[f.dir] = append(found[f.dir], test)
		}
	}
	for dir := range found {
		sort.Slice(found[dir], func(i, j int) bool {
			a, b := found[dir][i], found[dir][j]
			if a.Test != b.Test {
				return a.Test < b.Test
			}
			return a.Where < b.Where
		})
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

// macOSOnlySkips is, for each function in the file with a skip that holds off
// macOS or in a sandbox, the lines and why. The function is recorded as the
// test only where it is a top-level test, which MACOS_TESTS can name; a helper
// is recorded by its name in Where alone.
func macOSOnlySkips(fset *token.FileSet, file *ast.File, constants map[string]string) []macOSOnlyTest {
	var found []macOSOnlyTest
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
		if len(why) == 0 {
			continue
		}
		where := strings.Join(why, ", ")
		if name := function.Name.Name; function.Recv == nil && strings.HasPrefix(name, "Test") && name != "TestMain" {
			found = append(found, macOSOnlyTest{Test: function.Name.Name, Where: where})
		} else {
			found = append(found, macOSOnlyTest{Where: where + " in the helper " + function.Name.Name})
		}
	}
	return found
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
