package codex

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// installedCLIVariable is what lets a test here start the Codex installed on
// the machine. Only `make codex-resume` sets it, and the harness runs that
// target with the provider CLIs on its search path and outside any developer
// run's sandbox. `make test` never sets it, so it never starts a real Codex:
// even one that makes no model call opens a session that tries to reach
// OpenAI's servers, which is a call a test suite has no business making and
// a sandbox refuses (docs/guides/configuration/check-environment.md).
const installedCLIVariable = "YOYODYNE_CODEX_INSTALLED_CLI"

// installedCodex is the installed Codex CLI a test may start, or the test
// skips: when installedCLIVariable is not set to 1, saying which target runs
// it, and when Codex is not installed, with notInstalled and the lookup's
// error. Every test in this package that starts the real CLI finds it here
// and nowhere else, which TestMakeTestStartsNoRealCodexCLI holds.
func installedCodex(t *testing.T, notInstalled string) string {
	t.Helper()
	if os.Getenv(installedCLIVariable) != "1" {
		t.Skipf("this test starts the installed Codex CLI, so it runs only in `make codex-resume`, which sets %s=1; `make test` starts no real provider CLI", installedCLIVariable)
	}
	binary, err := exec.LookPath("codex")
	if err != nil {
		t.Skipf("%s: %v", notInstalled, err)
	}
	return binary
}

// installedCLITests are the tests in this package that start the real Codex.
// `make codex-resume` runs exactly these, and the Makefile's -run pattern for
// it names the same list (TestTheCodexResumeCheckRunsOnlyForTheCodexAdapter in
// internal/composition holds that).
var installedCLITests = map[string]func(*testing.T){
	"TestNativeResumeReplacesSavedDirectoryGrants":      TestNativeResumeReplacesSavedDirectoryGrants,
	"TestTheInstalledCLIKeepsTheCommandContract":        TestTheInstalledCLIKeepsTheCommandContract,
	"TestTheInstalledCLIResolvesEachProfileAsDeclared":  TestTheInstalledCLIResolvesEachProfileAsDeclared,
	"TestTheInstalledCLIStartsNoMCPServerForADeveloper": TestTheInstalledCLIStartsNoMCPServerForADeveloper,
}

// startsTheInstalledCLI is how a test's source shows it finds the real CLI,
// put together so this file's own source does not show it.
const startsTheInstalledCLI = "installedCodex" + "(t,"

// With a Codex on the search path that records being started, and the
// variable unset as `make test` leaves it, every test that would start the
// real CLI skips and nothing starts it. No test file here looks Codex up but
// through installedCodex, so a new test that starts the CLI cannot slip past
// the variable; and every test that uses installedCodex is in the list above.
//
// It sets the environment, so it cannot run in parallel; the tests it runs
// are its subtests, which may.
func TestMakeTestStartsNoRealCodexCLI(t *testing.T) {
	folder := t.TempDir()
	started := filepath.Join(folder, "started")
	fake := "#!/bin/sh\necho \"$@\" >> '" + started + "'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(folder, "codex"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(installedCLIVariable, "")
	if found, err := exec.LookPath("codex"); err != nil || found != filepath.Join(folder, "codex") {
		t.Fatalf("LookPath(codex) = %q, %v; want the recording stand-in", found, err)
	}

	// The subtests that call t.Parallel record their outcome at once.
	var mu sync.Mutex
	skipped := make(map[string]bool)
	t.Run("the tests that start the installed CLI", func(t *testing.T) {
		for name, test := range installedCLITests {
			t.Run(name, func(t *testing.T) {
				defer func() {
					mu.Lock()
					defer mu.Unlock()
					skipped[name] = t.Skipped()
				}()
				test(t)
			})
		}
	})
	for name := range installedCLITests {
		if !skipped[name] {
			t.Errorf("%s did not skip with %s unset", name, installedCLIVariable)
		}
	}
	if record, err := os.ReadFile(started); err == nil {
		t.Errorf("a test started the Codex on the search path with %s unset: %q", installedCLIVariable, record)
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}

	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		text := string(content)
		if file != "installedcli_test.go" && strings.Contains(text, `exec.LookPath("codex")`) {
			t.Errorf("%s looks up the installed Codex itself; find it with installedCodex, so make test does not start it", file)
		}
		for _, declaration := range strings.Split(text, "\nfunc ")[1:] {
			name, _, _ := strings.Cut(declaration, "(")
			if strings.HasPrefix(name, "Test") && strings.Contains(declaration, startsTheInstalledCLI) && installedCLITests[name] == nil {
				t.Errorf("%s starts the installed Codex but is not in installedCLITests, so make codex-resume does not run it", name)
			}
		}
	}
}
