package composition

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The Go targets run on the Go version go.mod names, which is what GitHub's
// checks install, rather than whatever newer Go this machine has. These cases
// run the Makefile's own toolchaincheck and cachecheck with a stand-in for the
// Go command that behaves as Go's toolchain selection does: asked its version,
// it answers the exact version GOTOOLCHAIN names, and this machine's own
// version otherwise.

// The repository's own go.mod gives the version its go line names, and every
// Go command the targets run is handed it.
func TestTheGoTargetsRunOnTheVersionThisRepositorysGoModNames(t *testing.T) {
	t.Parallel()

	requireTool(t, "make")
	want := thisRepositorysGoVersion(t)
	run := runToolchainCheck(t, repositoryRoot, toolchainCase{})
	if run.err != nil {
		t.Fatalf("make cachecheck failed (%v):\n%s", run.err, run.output)
	}
	if !strings.Contains(run.output, "Go checks run on "+want+", the version go.mod names.") {
		t.Fatalf("make cachecheck said %q, want it to say the checks run on %s", run.output, want)
	}
	if len(run.calls) == 0 {
		t.Fatal("make cachecheck ran no Go command")
	}
	for _, call := range run.calls {
		if !strings.HasSuffix(call, "|"+want) {
			t.Fatalf("make cachecheck ran Go as %q, want every call given GOTOOLCHAIN=%s", call, want)
		}
	}
}

// A toolchain line is preferred to the go line, and a go line with no patch
// number means that version's first release.
func TestTheGoTargetsReadTheVersionFromGoMod(t *testing.T) {
	t.Parallel()

	requireTool(t, "make")
	for _, test := range []struct{ goMod, want string }{
		{"module example.com/m\n\ngo 1.25.0\n", "go1.25.0"},
		{"module example.com/m\n\ngo 1.24\n", "go1.24.0"},
		{"module example.com/m\n\ngo 1.25.0\n\ntoolchain go1.25.4\n", "go1.25.4"},
	} {
		directory := t.TempDir()
		if err := os.WriteFile(filepath.Join(directory, "go.mod"), []byte(test.goMod), 0o644); err != nil {
			t.Fatal(err)
		}
		run := runToolchainCheck(t, directory, toolchainCase{})
		if run.err != nil || !strings.Contains(run.output, "Go checks run on "+test.want+", the version go.mod names.") {
			t.Fatalf("with go.mod %q, make cachecheck said (%v):\n%s\nwant it to run on %s", test.goMod, run.err, run.output, test.want)
		}
	}
}

// Where that version cannot be run, the target fails with the line the harness
// reads as a check that could not run, carries Go's own reason, and asks
// nothing further of Go: the cache step behind it never runs, so nothing is
// built or tested on another version.
func TestTheGoTargetsSayPlainlyWhenGoModsVersionCannotBeRun(t *testing.T) {
	t.Parallel()

	requireTool(t, "make")
	version := thisRepositorysGoVersion(t)
	refusal := "go: download " + version + ": mkdir /home/go/pkg/mod/cache/download/golang.org/toolchain: operation not permitted"
	run := runToolchainCheck(t, repositoryRoot, toolchainCase{refusal: refusal})
	if run.err == nil {
		t.Fatalf("make cachecheck passed where the version go.mod names cannot be run:\n%s", run.output)
	}
	for _, want := range []string{
		"yoyo check could not run: " + version + ", the version go.mod names, could not be fetched or run on this machine: " + refusal,
		"nothing was built or tested on another version instead",
		"GOTOOLCHAIN=local",
	} {
		if !strings.Contains(run.output, want) {
			t.Fatalf("make cachecheck said:\n%s\nwant it to say %q", run.output, want)
		}
	}
	for _, call := range run.calls {
		if strings.HasPrefix(call, "env GOCACHE") {
			t.Fatalf("make cachecheck went on to ask Go for its cache (%q) after the version could not be run", run.calls)
		}
	}
}

// A GOTOOLCHAIN a person set is kept, and the target names the version it gave
// beside the one go.mod names, rather than passing as if they matched.
func TestTheGoTargetsKeepAGoToolchainAPersonSetAndSaySo(t *testing.T) {
	t.Parallel()

	requireTool(t, "make")
	run := runToolchainCheck(t, repositoryRoot, toolchainCase{environment: "local"})
	if run.err != nil {
		t.Fatalf("make cachecheck failed with GOTOOLCHAIN=local (%v):\n%s", run.err, run.output)
	}
	want := "Go checks run on go1.99.0, because GOTOOLCHAIN is set to local; go.mod names " + thisRepositorysGoVersion(t)
	if !strings.Contains(run.output, want) {
		t.Fatalf("make cachecheck said:\n%s\nwant it to say %q", run.output, want)
	}
	for _, call := range run.calls {
		if !strings.HasSuffix(call, "|local") {
			t.Fatalf("make cachecheck ran Go as %q, want GOTOOLCHAIN=local kept", call)
		}
	}
}

// thisRepositorysGoVersion is the Go version the repository's go.mod names on
// its go line, as a toolchain name.
func thisRepositorysGoVersion(t *testing.T) string {
	t.Helper()

	goMod, err := os.ReadFile(filepath.Join(repositoryRoot, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile(`(?m)^go (\d+\.\d+\.\d+)\s*$`).FindSubmatch(goMod)
	if line == nil {
		t.Fatal("go.mod has no go line with a full version")
	}
	return "go" + string(line[1])
}

type toolchainCase struct {
	// environment, where not empty, is the GOTOOLCHAIN make is started with.
	environment string
	// refusal, where not empty, is what the stand-in Go prints when asked its
	// version, before exiting non-zero, as Go does when it cannot fetch one.
	refusal string
}

type toolchainRun struct {
	output string
	err    error
	// calls is every Go command the targets ran, as its arguments and the
	// GOTOOLCHAIN it was given, joined by "|".
	calls []string
}

// runToolchainCheck runs `make cachecheck` in directory with the repository's
// Makefile and the stand-in Go command. The GOTOOLCHAIN this test process was
// given -- `make test` hands it one -- is left out, so the Makefile chooses.
func runToolchainCheck(t *testing.T, directory string, test toolchainCase) toolchainRun {
	t.Helper()

	makefile, err := filepath.Abs(filepath.Join(repositoryRoot, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	scratch := t.TempDir()
	record := filepath.Join(scratch, "calls")
	fake := filepath.Join(scratch, "go")
	script := "#!/bin/sh\n" +
		"echo \"$*|$GOTOOLCHAIN\" >>\"$FAKE_GO_CALLS\"\n" +
		"case \"$1 $2\" in\n" +
		"'env GOVERSION')\n" +
		"\tif [ -n \"$FAKE_GO_REFUSAL\" ]; then echo \"$FAKE_GO_REFUSAL\" >&2; exit 1; fi\n" +
		"\tcase \"$GOTOOLCHAIN\" in go1*) echo \"$GOTOOLCHAIN\" ;; *) echo go1.99.0 ;; esac ;;\n" +
		"'env GOCACHE') echo \"$FAKE_GO_CACHE\" ;;\n" +
		"esac\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	var environment []string
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "GOTOOLCHAIN=") {
			environment = append(environment, entry)
		}
	}
	environment = append(environment, "MAKEFLAGS=", "MFLAGS=", "MAKELEVEL=0",
		"FAKE_GO_CACHE="+filepath.Join(scratch, "cache"), "FAKE_GO_CALLS="+record,
		"FAKE_GO_REFUSAL="+test.refusal)
	if test.environment != "" {
		environment = append(environment, "GOTOOLCHAIN="+test.environment)
	}
	command := exec.Command(makeProgram(t), "--no-print-directory", "-f", makefile, "cachecheck", "GO="+fake, "VERSION=toolchain-test")
	command.Dir = directory
	command.Env = environment
	out, runErr := command.CombinedOutput()
	recorded, err := os.ReadFile(record)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var calls []string
	for _, line := range strings.Split(strings.TrimSpace(string(recorded)), "\n") {
		if line != "" {
			calls = append(calls, line)
		}
	}
	return toolchainRun{output: string(out), err: runErr, calls: calls}
}
