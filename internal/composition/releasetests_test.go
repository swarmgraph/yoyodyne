package composition

// When the harness cuts a release, GitHub's passing results for the commit
// stand in for running make check here (internal/releasecut/github.go). They
// cannot stand in for a test that passed there by skipping itself, for want of
// a program GitHub's machines do not have. `make test-release` runs those
// tests, which the Makefile's RELEASE_TESTS names, and `make test-macos` the
// ones that run only on macOS (macostests_test.go). The check below finds each
// test of that kind in the source and fails when nothing runs it.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/releasecut"
)

// onGitHub is every program a test here looks for that the machines of
// GitHub's test job have. A program not named here is taken to be missing
// there, so a test that skips without it has to be run for a release here.
var onGitHub = []string{"awk", "bash", "echo", "gh", "git", "go", "make", "node", "npm", "python3", "sed", "sh"}

// ranByGettingStarted is what the getting-started job in
// .github/workflows/ci.yml runs besides the walkthrough, with bd installed:
// `go test ./internal/beads -run Conformance`.
var ranByGettingStarted = struct {
	pkg   string
	names *regexp.Regexp
}{"./internal/beads", regexp.MustCompile("Conformance")}

// notRunForARelease is each test found that need not run for a release, by
// package and name, with the reason.
var notRunForARelease = map[string]string{}

// Every test GitHub's machines skip for want of a program is run for a release
// here, or by another GitHub job, or need not be, for a stated reason. No name
// in RELEASE_TESTS or in the reasons is out of date.
func TestEveryTestGitHubsMachinesSkipIsRunForARelease(t *testing.T) {
	t.Parallel()

	makefile, err := os.ReadFile(filepath.Join(repositoryRoot, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	named, err := macOSTestNames(makeList(t, string(makefile), "RELEASE_TESTS"))
	if err != nil {
		t.Fatal(err)
	}
	macOSNamed, err := macOSTestNames(makeList(t, string(makefile), "MACOS_TESTS"))
	if err != nil {
		t.Fatal(err)
	}
	found, err := programTests(repositoryRoot)
	if err != nil {
		t.Fatal(err)
	}
	if found["./internal/backend/claudecode"]["TestTheInstalledCLIRunsOnlyGitAndReadsNothingOutsideTheCheckout"] == "" {
		t.Fatalf("the test that needs the installed Claude Code program was not found, so this check has stopped seeing the kind of test it is for; found %v", found)
	}
	whole := makeList(t, string(makefile), "MACOS_TEST_PACKAGES")
	for _, problem := range missingReleaseTests(found, whole, macOSNamed, named) {
		t.Error(problem)
	}
	for pkg, names := range named {
		for name := range names {
			if found[pkg][name] == "" {
				t.Errorf("RELEASE_TESTS in the Makefile runs %s in %s, which is no test that skips on GitHub for want of a program", name, pkg)
			}
		}
	}
	for test := range notRunForARelease {
		pkg, name, _ := strings.Cut(test, " ")
		if found[pkg][name] == "" {
			t.Errorf("notRunForARelease gives a reason for %s, which is no test that skips on GitHub for want of a program", test)
		}
	}
	workflow, err := os.ReadFile(filepath.Join(repositoryRoot, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if want := ranByGettingStarted.pkg + " -run " + ranByGettingStarted.names.String(); !strings.Contains(string(workflow), want) {
		t.Errorf("ci.yml no longer runs %q, which this check counts as running bd's own tests on GitHub", want)
	}
}

// The check fails, naming the package, the test and the program, for a test of
// that kind nothing runs: one that looks for the program itself, one that does
// so through a helper of its package or another, and one whose program cannot
// be read from the source. It passes once each is on the list, and never asks
// for a test whose program GitHub's machines have.
func TestTheReleaseTestCheckNamesANewTestGitHubSkips(t *testing.T) {
	t.Parallel()

	root := writeFixture(t, map[string]string{
		"go.mod": "module example.invalid/thing\n",
		"internal/direct/a_test.go": `package direct

import (
	"os/exec"
	"testing"
)

func TestNeedsClaude(t *testing.T) {
	if _, err := exec.LookPath("claude"); err != nil {
		t.Skip("not installed")
	}
}

func TestNeedsGitAndDolt(t *testing.T) {
	for _, tool := range []string{"git", "dolt"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
}

func TestNeedsGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("not installed")
	}
}

func TestFailsWithoutIt(t *testing.T) {
	if _, err := exec.LookPath("claude"); err != nil {
		t.Fatal(err)
	}
}
`,
		"internal/helped/a_test.go": `package helped

import (
	"testing"

	tracker "example.invalid/thing/internal/helper"
)

func TestThroughAnotherPackage(t *testing.T) { tracker.New(t) }

func TestThroughItsOwn(t *testing.T) { t.Run("x", func(t *testing.T) { start(t) }) }

func TestWithNothing(t *testing.T) {}

func start(t *testing.T) { tracker.New(t) }
`,
		"internal/helper/helper.go": `package helper

import (
	"os/exec"
	"testing"
)

func New(t testing.TB) { hold(t) }

func hold(t testing.TB) {
	if _, err := exec.LookPath("bd"); err != nil {
		t.Skip("not installed")
	}
}
`,
		"internal/unread/a_test.go": `package unread

import (
	"os/exec"
	"testing"
)

func TestNamesItElsewhere(t *testing.T) {
	if _, err := exec.LookPath(program()); err != nil {
		t.Skip("not installed")
	}
}

func program() string { return "claude" }
`,
	})
	found, err := programTests(root)
	if err != nil {
		t.Fatal(err)
	}
	problems := missingReleaseTests(found, nil, nil, nil)
	want := []string{"TestNeedsClaude claude", "TestNeedsGitAndDolt dolt", "TestThroughAnotherPackage bd", "TestThroughItsOwn bd", "TestNamesItElsewhere program"}
	if len(problems) != len(want) {
		t.Fatalf("problems = %q, want one for each of %q", problems, want)
	}
	for index, words := range want {
		for _, word := range strings.Fields(words) {
			if !strings.Contains(problems[index], word) {
				t.Errorf("problem %d = %q, want it to name %s", index, problems[index], word)
			}
		}
	}
	listed := map[string]map[string]bool{
		"./internal/direct": {"TestNeedsClaude": true, "TestNeedsGitAndDolt": true},
		"./internal/helped": {"TestThroughAnotherPackage": true, "TestThroughItsOwn": true},
	}
	if problems := missingReleaseTests(found, []string{"./internal/unread"}, nil, listed); len(problems) != 0 {
		t.Errorf("with every test listed, problems = %q, want none", problems)
	}
}

// make test-release runs each listed test once, without the race detector, and
// not from an earlier run's stored result.
func TestTheReleaseTestsRunOnceWithoutTheRaceDetector(t *testing.T) {
	t.Parallel()
	ran := goTestsOf(t, "test-release", false)
	entries := releaseTestEntries(t)
	if len(ran) != len(entries) {
		t.Fatalf("make test-release ran %q, want one go test for each of %q", ran, entries)
	}
	for _, entry := range entries {
		pkg, pattern, _ := strings.Cut(entry, "=")
		pattern = strings.ReplaceAll(strings.Trim(pattern, "'"), "$$", "$")
		if !slices.ContainsFunc(ran, func(line string) bool {
			return strings.HasSuffix(line, "-run "+pattern+" "+pkg) && strings.Contains(line, "-count=1") && !strings.Contains(line, "-race")
		}) {
			t.Errorf("make test-release ran %q, want %s of %s among them, without -race", ran, pattern, pkg)
		}
	}
}

// Where a release has to run make test or make race here, each go test of
// either that could reach a listed test leaves every one of them out, so none
// runs a second time or under the race detector. No other test shares a name
// with one, and without the setting both leave nothing out for this.
func TestAReleasesOwnTestAndRaceChecksLeaveOutTheListedTests(t *testing.T) {
	t.Parallel()
	named, err := macOSTestNames(releaseTestEntries(t))
	if err != nil {
		t.Fatal(err)
	}
	found, err := testsByName(repositoryRoot)
	if err != nil {
		t.Fatal(err)
	}
	for pkg, names := range named {
		for name := range names {
			if packages := found[name]; !slices.Equal(packages, []string{pkg}) {
				t.Errorf("RELEASE_TESTS names %s of %s, and packages %q have a test of that name; a release leaves the name out of all of them, so the others would not run", name, pkg, packages)
			}
		}
	}
	for _, target := range []string{"test", "race"} {
		launched := 0
		for _, line := range goTestsOf(t, target, true) {
			words := strings.Fields(line)
			at := slices.Index(words, "-skip")
			if run := slices.Index(words, "-run"); at < 0 && run >= 0 && run+1 < len(words) {
				// make test ends by running a few tests by name for what they
				// print. Those need no -skip while none of them is listed.
				only, err := regexp.Compile(words[run+1])
				if err != nil {
					t.Fatal(err)
				}
				for _, names := range named {
					for name := range names {
						if only.MatchString(name) {
							t.Errorf("a release's make %s would run %s again: %q", target, name, line)
						}
					}
				}
				continue
			}
			launched++
			if at < 0 || at+1 == len(words) {
				t.Errorf("a release's make %s ran %q, which leaves nothing out", target, line)
				continue
			}
			left, err := regexp.Compile(words[at+1])
			if err != nil {
				t.Errorf("a release's make %s ran %q, whose -skip is no pattern: %v", target, line, err)
				continue
			}
			for pkg, names := range named {
				for name := range names {
					if !left.MatchString(name) {
						t.Errorf("a release's make %s would run %s of %s again: %q", target, name, pkg, line)
					}
				}
			}
			if left.MatchString("TestTheInstalledCLI") {
				t.Errorf("a release's make %s leaves out more than whole names: %q", target, line)
			}
		}
		if want := map[string]int{"test": 1, "race": 4}[target]; launched != want {
			t.Errorf("a release's make %s ran go test %d times, want %d", target, launched, want)
		}
		for _, line := range goTestsOf(t, target, false) {
			if strings.Contains(line, "TestTheInstalledCLIRunsOnlyGitAndReadsNothingOutsideTheCheckout") {
				t.Errorf("make %s outside a release leaves out a listed test: %q", target, line)
			}
		}
	}
}

func releaseTestEntries(t *testing.T) []string {
	t.Helper()
	makefile, err := os.ReadFile(filepath.Join(repositoryRoot, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	return makeList(t, string(makefile), "RELEASE_TESTS")
}

// goTestsOf is the arguments of every go test a target of this Makefile
// starts, with a stand-in for go that runs none of them. release is whether
// the target is told what a release tells the check it runs on its own.
func goTestsOf(t *testing.T, target string, release bool) []string {
	t.Helper()
	requireTool(t, "make")
	directory := t.TempDir()
	// Each go test writes a file of its own, because some run side by side.
	record := filepath.Join(directory, "record")
	if err := os.Mkdir(record, 0o755); err != nil {
		t.Fatal(err)
	}
	stub := filepath.Join(directory, "go")
	script := "#!/bin/sh\ncase \"$1 $2\" in\n'env GOVERSION') sed -n 's/^go /go/p' go.mod ;;\n'env GOCACHE') echo '" + filepath.Join(directory, "cache") + "' ;;\n" +
		"'list '*) shift; for package in \"$@\"; do case $package in ./...) echo example/other; echo example/internal/orchestrator ;; *) echo example/internal/orchestrator ;; esac; done ;;\n" +
		"'test '*) printf '%s\\n' \"$*\" >'" + record + "'/$$ ;;\nesac\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	arguments := []string{"-C", repositoryRoot, target, "GO=" + stub}
	if target == "race" {
		// The packages are named so that whether this checkout differs from main
		// does not decide whether the race check runs.
		arguments = append(arguments, "RACE_PACKAGES=./...", "RACE_PARTS=3")
	}
	command := exec.Command(makeProgram(t), arguments...)
	for _, setting := range os.Environ() {
		name, _, _ := strings.Cut(setting, "=")
		if !slices.Contains([]string{"MAKEFLAGS", "MFLAGS", "MAKELEVEL", "CHANGED_GO_PACKAGES", "YOYODYNE_CHANGED_GO_PACKAGES", "YOYODYNE_FAILING_TESTS", "YOYODYNE_LEAVE_OUT_RELEASE_TESTS"}, name) {
			command.Env = append(command.Env, setting)
		}
	}
	if release {
		command.Env = append(command.Env, "YOYODYNE_LEAVE_OUT_RELEASE_TESTS=1")
	}
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("make %s: %v\n%s", target, err, output)
	}
	files, err := os.ReadDir(record)
	if err != nil {
		t.Fatal(err)
	}
	var ran []string
	for _, file := range files {
		content, err := os.ReadFile(filepath.Join(record, file.Name()))
		if err != nil {
			t.Fatal(err)
		}
		ran = append(ran, strings.TrimSpace(string(content)))
	}
	return ran
}

// testsByName is the packages under root, as ./dir, that declare each test.
func testsByName(root string) (map[string][]string, error) {
	found := map[string][]string{}
	declared := regexp.MustCompile(`(?m)^func (Test\w*)\(`)
	err := filepath.WalkDir(root, func(file string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); file != root && (name == "testdata" || name == "node_modules" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(file, "_test.go") {
			return nil
		}
		content, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, filepath.Dir(file))
		if err != nil {
			return err
		}
		pkg := "./" + filepath.ToSlash(relative)
		for _, match := range declared.FindAllStringSubmatch(string(content), -1) {
			if !slices.Contains(found[match[1]], pkg) {
				found[match[1]] = append(found[match[1]], pkg)
			}
		}
		return nil
	})
	return found, err
}

// Each check the list gives to GitHub is one its job runs, and make check is
// nothing beyond the list, so no check is dropped between the two.
func TestTheChecksGitHubAnswersForAreTheOnesItsJobsRun(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile(filepath.Join(repositoryRoot, filepath.FromSlash(releasecut.ChecksList)))
	if err != nil {
		t.Fatal(err)
	}
	listed, err := releasecut.ParseChecksList(string(text))
	if err != nil {
		t.Fatal(err)
	}
	commands := map[string]bool{}
	for _, check := range listed {
		commands[check.Command] = true
		workflow, err := os.ReadFile(filepath.Join(repositoryRoot, ".github", "workflows", check.Workflow))
		if err != nil {
			t.Errorf("%s: %v", check.Command, err)
			continue
		}
		if !strings.Contains(string(workflow), "\n  push:\n    branches: [main]\n") {
			t.Errorf("%s does not run for a push to main in the form this check reads, and only such a run is accepted", check.Workflow)
		}
		_, job, found := strings.Cut(string(workflow), "\n  "+check.Job+":\n")
		if next := regexp.MustCompile(`\n  [a-z][a-z-]*:\n`).FindStringIndex(job); next != nil {
			job = job[:next[0]]
		}
		if !found || !regexp.MustCompile(`(?m)^\s+((- )?run: |if ! )`+regexp.QuoteMeta(check.Command)+`(; then)?$`).MatchString(job) {
			t.Errorf("job %s of %s does not run %q", check.Job, check.Workflow, check.Command)
		}
		if strings.Contains(job, "\n    name:") || strings.Contains(job, "\n    strategy:") {
			t.Errorf("job %s of %s is shown under another name on GitHub than the one the list gives", check.Job, check.Workflow)
		}
	}
	makefile, err := os.ReadFile(filepath.Join(repositoryRoot, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	check := regexp.MustCompile(`(?m)^check: (.+)$`).FindStringSubmatch(string(makefile))
	if check == nil {
		t.Fatal("the Makefile has no check target")
	}
	for _, target := range strings.Fields(check[1]) {
		if !commands["make "+target] {
			t.Errorf("make check runs %s, which %s does not name, so a release that takes GitHub's results would run it nowhere", target, releasecut.ChecksList)
		}
	}
}

// missingReleaseTests is one problem for each test found that nothing runs for
// a release, in order of package and test.
func missingReleaseTests(found map[string]map[string]string, whole []string, macOSNamed, named map[string]map[string]bool) []string {
	var problems []string
	for _, pkg := range slices.Sorted(maps.Keys(found)) {
		if slices.Contains(whole, pkg) {
			continue
		}
		for _, name := range slices.Sorted(maps.Keys(found[pkg])) {
			if macOSNamed[pkg][name] || named[pkg][name] || notRunForARelease[pkg+" "+name] != "" ||
				(pkg == ranByGettingStarted.pkg && ranByGettingStarted.names.MatchString(name)) {
				continue
			}
			problems = append(problems, fmt.Sprintf("%s: %s skips itself without %s, which GitHub's machines are not known to have, so GitHub's passing result says nothing of it "+
				"and a release would be cut without it running; add it to RELEASE_TESTS in the Makefile, or to notRunForARelease with the reason it need not run", pkg, name, found[pkg][name]))
		}
	}
	return problems
}

// programTests is, for each package under root as ./dir, the tests that skip
// themselves for want of a program not in onGitHub, with those programs. Such a
// test is one whose body, or that of a function it calls in its own package or
// another of the module, both looks a program up with exec.LookPath and skips.
// The program is read where it is written in the call or in a list the call's
// variable ranges over; any other is reported as it is written, because it
// cannot be known to be there. Methods are followed by name alone.
func programTests(root string) (map[string]map[string]string, error) {
	module, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, err
	}
	first, _, _ := strings.Cut(string(module), "\n")
	modulePath := strings.TrimSpace(strings.TrimPrefix(first, "module "))

	type function struct{ pkg, name string }
	calls, wants, tests := map[function][]function{}, map[function][]string{}, map[function]bool{}
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(file string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); file != root && (name == "testdata" || name == "node_modules" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(file, ".go") {
			return nil
		}
		content, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		// Only a file that can hold a test or a test's helper is read.
		if !strings.Contains(string(content), `"testing"`) {
			return nil
		}
		parsed, err := parser.ParseFile(fset, file, content, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, filepath.Dir(file))
		if err != nil {
			return err
		}
		pkg := "./" + filepath.ToSlash(relative)
		imports := map[string]string{}
		for _, spec := range parsed.Imports {
			imported, _ := strconv.Unquote(spec.Path.Value)
			local, ours := strings.CutPrefix(imported, modulePath+"/")
			if !ours {
				continue
			}
			name := path.Base(imported)
			if spec.Name != nil {
				name = spec.Name.Name
			}
			imports[name] = "./" + local
		}
		for _, declaration := range parsed.Decls {
			declared, ok := declaration.(*ast.FuncDecl)
			if !ok || declared.Body == nil {
				continue
			}
			self := function{pkg, declared.Name.Name}
			if declared.Recv == nil && strings.HasSuffix(file, "_test.go") && strings.HasPrefix(self.name, "Test") && self.name != "TestMain" {
				tests[self] = true
			}
			ranged := map[string][]string{}
			var looked []string
			skips := false
			ast.Inspect(declared.Body, func(node ast.Node) bool {
				switch node := node.(type) {
				case *ast.RangeStmt:
					if value, ok := node.Value.(*ast.Ident); ok {
						ranged[value.Name] = writtenStrings(node.X)
					}
				case *ast.CallExpr:
					switch called := node.Fun.(type) {
					case *ast.Ident:
						calls[self] = append(calls[self], function{pkg, called.Name})
					case *ast.SelectorExpr:
						receiver, _ := called.X.(*ast.Ident)
						switch {
						case receiver != nil && receiver.Name == "exec" && called.Sel.Name == "LookPath" && len(node.Args) == 1:
							looked = append(looked, programsOf(fset, node.Args[0], ranged)...)
						case called.Sel.Name == "Skip" || called.Sel.Name == "Skipf" || called.Sel.Name == "SkipNow":
							skips = true
						case receiver != nil && imports[receiver.Name] != "":
							calls[self] = append(calls[self], function{imports[receiver.Name], called.Sel.Name})
						default:
							calls[self] = append(calls[self], function{pkg, called.Sel.Name})
						}
					}
				}
				return true
			})
			if skips {
				for _, program := range looked {
					if !slices.Contains(onGitHub, program) {
						wants[self] = append(wants[self], program)
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	found := map[string]map[string]string{}
	for test := range tests {
		reached := map[function]bool{test: true}
		programs := map[string]bool{}
		for next := []function{test}; len(next) > 0; {
			current := next[0]
			next = next[1:]
			for _, program := range wants[current] {
				programs[program] = true
			}
			for _, called := range calls[current] {
				if !reached[called] {
					reached[called] = true
					next = append(next, called)
				}
			}
		}
		if len(programs) == 0 {
			continue
		}
		if found[test.pkg] == nil {
			found[test.pkg] = map[string]string{}
		}
		found[test.pkg][test.name] = strings.Join(slices.Sorted(maps.Keys(programs)), " and ")
	}
	return found, nil
}

// programsOf is the programs a LookPath call names: the string written in it,
// those its variable ranges over, or, where neither can be read, its own words.
func programsOf(fset *token.FileSet, argument ast.Expr, ranged map[string][]string) []string {
	if written := writtenStrings(argument); len(written) > 0 {
		return written
	}
	if name, ok := argument.(*ast.Ident); ok && len(ranged[name.Name]) > 0 {
		return ranged[name.Name]
	}
	position := fset.Position(argument.Pos())
	return []string{fmt.Sprintf("a program named elsewhere (%s line %d)", filepath.Base(position.Filename), position.Line)}
}

// writtenStrings is the string written in expr, or every one in a list literal.
func writtenStrings(expr ast.Expr) []string {
	switch expr := expr.(type) {
	case *ast.BasicLit:
		if value, err := strconv.Unquote(expr.Value); err == nil && expr.Kind == token.STRING {
			return []string{value}
		}
	case *ast.CompositeLit:
		var values []string
		for _, element := range expr.Elts {
			values = append(values, writtenStrings(element)...)
		}
		return values
	}
	return nil
}
