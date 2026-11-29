package composition

// A test that sets a fixed date and measures it against the real clock passes or
// fails by the day it runs: it passes on the day it was written and fails some
// later day, on every machine at once, with no change to blame. The tests below
// find that shape in this repository's own tests mechanically, so it fails
// `make test` on the change that adds it rather than stopping the merge queue on
// the day it comes due. The reviewer is asked to look for the cases this cannot
// see (internal/review, the paragraph on where a test runs).
//
// What is found is one expression measuring a fixed date against the real
// clock: time.Since or time.Until of a fixed date, or Before, After, Equal,
// Compare, or Sub between a fixed date and time.Now(). A fixed date is a call of
// time.Date or time.Unix whose first argument is a number written in the
// source, any method chained onto one (Add, UTC, Truncate), or a name assigned
// only such a value in the same function or at the top of the file. A fixed
// date reached through a struct field or another package, or a real clock read
// inside the code under test, is not seen here; that is what the reviewer is
// asked.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// No test in this repository measures a fixed date against the real clock.
func TestNoTestInThisRepositoryMeasuresAFixedDateAgainstTheRealClock(t *testing.T) {
	t.Parallel()

	var found []string
	scanned := 0
	err := filepath.WalkDir(repositoryRoot, func(file string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); file != repositoryRoot && (name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(file, "_test.go") {
			return nil
		}
		source, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(repositoryRoot, file)
		if err != nil {
			return err
		}
		scanned++
		lines, err := fixedDatesAgainstTheClock(filepath.ToSlash(relative), source)
		if err != nil {
			return err
		}
		found = append(found, lines...)
		return nil
	})
	if err != nil {
		t.Fatalf("read the tests: %v", err)
	}
	if scanned == 0 {
		t.Fatal("no test file was read, so this check would hold nothing")
	}
	for _, line := range found {
		t.Errorf("%s measures a fixed date against the real clock, so whether it passes depends on the day it runs; "+
			"give the code under test a clock the test sets, and measure against that", line)
	}
}

// The check finds each shape it names and nothing a test bench with its own
// clock does.
func TestTheFixedDateCheckFindsAFixedDateMeasuredAgainstTheRealClock(t *testing.T) {
	t.Parallel()

	source := `package sample

import (
	"testing"
	clock "time"
)

var written = clock.Date(2026, 11, 26, 0, 0, 0, 0, clock.UTC)

func TestDue(t *testing.T) {
	deadline := clock.Date(2026, 11, 27, 9, 0, 0, 0, clock.UTC).Add(clock.Hour)
	if clock.Now().After(deadline) {
		t.Fatal("late")
	}
	if clock.Since(written) > 48*clock.Hour {
		t.Fatal("old")
	}
	if clock.Until(clock.Unix(1795000000, 0)) < 0 {
		t.Fatal("gone")
	}
	_ = written.UTC().Sub(clock.Now().UTC())
	_ = clock.Now().Compare(written)
}

func TestBench(t *testing.T) {
	now := clock.Date(2026, 11, 26, 0, 0, 0, 0, clock.UTC)
	later := now.Add(clock.Hour)
	if !later.After(now) {
		t.Fatal("order")
	}
	started := clock.Now()
	if clock.Since(started) > clock.Minute {
		t.Fatal("slow")
	}
	if clock.Unix(0, 0).Before(started) {
		_ = clock.Since(clock.Unix(0, 0))
	}
	reused := clock.Date(2026, 1, 1, 0, 0, 0, 0, clock.UTC)
	reused = clock.Now()
	_ = clock.Since(reused)
}
`
	got, err := fixedDatesAgainstTheClock("sample_test.go", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"sample_test.go:12 (TestDue)",
		"sample_test.go:15 (TestDue)",
		"sample_test.go:18 (TestDue)",
		"sample_test.go:21 (TestDue)",
		"sample_test.go:22 (TestDue)",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("found\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A file that does not import time, or measures nothing, has nothing found.
func TestTheFixedDateCheckFindsNothingInAFileWithoutTheClock(t *testing.T) {
	t.Parallel()

	got, err := fixedDatesAgainstTheClock("plain_test.go", []byte("package sample\n\nfunc Since(int) int { return 0 }\n\nvar _ = Since(2026)\n"))
	if err != nil || len(got) != 0 {
		t.Fatalf("found %q, %v; want nothing", got, err)
	}
}

// fixedDatesAgainstTheClock is each place in one test file that measures a
// fixed date against the real clock, as "file:line (function)", in line order.
func fixedDatesAgainstTheClock(name string, source []byte) ([]string, error) {
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, name, source, 0)
	if err != nil {
		return nil, err
	}
	timeName := ""
	for _, spec := range parsed.Imports {
		if path, _ := strconv.Unquote(spec.Path.Value); path == "time" {
			timeName = "time"
			if spec.Name != nil {
				timeName = spec.Name.Name
			}
		}
	}
	if timeName == "" || timeName == "_" || timeName == "." {
		return nil, nil
	}
	check := dateCheck{timeName: timeName}
	topLevel := map[string]bool{}
	for _, declaration := range parsed.Decls {
		if general, ok := declaration.(*ast.GenDecl); ok {
			topLevel = check.fixedNames(general, topLevel)
		}
	}

	var found []string
	for _, declaration := range parsed.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Body == nil {
			continue
		}
		local := check.fixedNames(function.Body, topLevel)
		ast.Inspect(function.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if ok && check.measuresAgainstTheClock(call, local) {
				found = append(found, name+":"+strconv.Itoa(files.Position(call.Pos()).Line)+" ("+function.Name.Name+")")
			}
			return true
		})
	}
	sort.SliceStable(found, func(i, j int) bool { return lineOf(found[i]) < lineOf(found[j]) })
	return found, nil
}

func lineOf(place string) int {
	_, rest, _ := strings.Cut(place, ":")
	line, _ := strconv.Atoi(strings.Fields(rest)[0])
	return line
}

// dateCheck reads one file's expressions, knowing the name it imports time by.
type dateCheck struct {
	timeName string
}

// fixedNames is the names under node assigned only fixed dates, added to those
// already known. A name also assigned anything else is not one.
func (c dateCheck) fixedNames(node ast.Node, known map[string]bool) map[string]bool {
	names := map[string]bool{}
	for name := range known {
		names[name] = true
	}
	other := map[string]bool{}
	note := func(ident *ast.Ident, value ast.Expr) {
		if ident == nil || ident.Name == "_" {
			return
		}
		if value != nil && c.fixed(value, names) {
			names[ident.Name] = true
		} else {
			other[ident.Name] = true
		}
	}
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for i, left := range n.Lhs {
				ident, _ := left.(*ast.Ident)
				var value ast.Expr
				if len(n.Lhs) == len(n.Rhs) {
					value = n.Rhs[i]
				}
				note(ident, value)
			}
		case *ast.ValueSpec:
			for i, ident := range n.Names {
				var value ast.Expr
				if len(n.Names) == len(n.Values) {
					value = n.Values[i]
				}
				note(ident, value)
			}
		}
		return true
	})
	for name := range other {
		delete(names, name)
	}
	return names
}

// measuresAgainstTheClock is whether one call measures a fixed date against the
// real clock.
func (c dateCheck) measuresAgainstTheClock(call *ast.CallExpr, names map[string]bool) bool {
	if c.timeCall(call, "Since") || c.timeCall(call, "Until") {
		return len(call.Args) == 1 && c.fixed(call.Args[0], names)
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	switch selector.Sel.Name {
	case "Before", "After", "Equal", "Compare", "Sub":
	default:
		return false
	}
	receiver, argument := selector.X, call.Args[0]
	return (c.realClock(receiver) && c.fixed(argument, names)) || (c.fixed(receiver, names) && c.realClock(argument))
}

// fixed is whether expression is a fixed date: time.Date or time.Unix with a
// number written in the source first, a name assigned only one, or a method
// chained onto either.
func (c dateCheck) fixed(expression ast.Expr, names map[string]bool) bool {
	switch e := expression.(type) {
	case *ast.ParenExpr:
		return c.fixed(e.X, names)
	case *ast.Ident:
		return names[e.Name]
	case *ast.CallExpr:
		if c.timeCall(e, "Date") || c.timeCall(e, "Unix") {
			literal, ok := e.Args[0].(*ast.BasicLit)
			// time.Unix(0, 0) is before every clock there will ever be.
			return ok && literal.Kind == token.INT && literal.Value != "0"
		}
		if selector, ok := e.Fun.(*ast.SelectorExpr); ok {
			return c.fixed(selector.X, names)
		}
	}
	return false
}

// realClock is whether expression is time.Now(), or a method chained onto it.
func (c dateCheck) realClock(expression ast.Expr) bool {
	switch e := expression.(type) {
	case *ast.ParenExpr:
		return c.realClock(e.X)
	case *ast.CallExpr:
		if c.timeCall(e, "Now") {
			return true
		}
		if selector, ok := e.Fun.(*ast.SelectorExpr); ok {
			return c.realClock(selector.X)
		}
	}
	return false
}

// timeCall is whether call is the time package's function of that name, with
// at least one argument where the function takes one.
func (c dateCheck) timeCall(call *ast.CallExpr, function string) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != function {
		return false
	}
	pkg, ok := selector.X.(*ast.Ident)
	if !ok || pkg.Name != c.timeName {
		return false
	}
	return function == "Now" || len(call.Args) > 0
}
