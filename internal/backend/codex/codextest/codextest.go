// Package codextest keeps a package's tests out of the Codex home of whoever
// runs them.
//
// A Codex invocation that names no provider home runs under the one CODEX_HOME
// names, or ~/.codex, and the adapter links every entry of that home into a
// home it makes inside it (internal/backend/codex/context.go). Under a test
// that is the machine's own home: Codex writes into it while the tests run,
// and a developer run's sandbox refuses writes there, so the tests would fail
// at random and could leave the harness's made home in it. The adapter refuses
// such a home inside a test binary; Run is how a package whose tests make
// Codex invocations without naming a home gives every one of them an empty
// home of their own.
package codextest

import (
	"fmt"
	"io"
	"os"

	"github.com/mason-bryant/yoyodyne/internal/backend/codex"
)

// Run sets CODEX_HOME to an empty folder under the temporary directory, runs
// the tests, puts CODEX_HOME back as it was, and removes the folder. It returns
// the tests' exit code, or 1 where the folder could not be made, saying why on
// stderr. Call it from TestMain after anything that moves the temporary
// directory, so the folder is under the directory the tests use.
func Run(tests func() int, stderr io.Writer) int {
	home, err := os.MkdirTemp("", "yoyodyne-test-codex-home-")
	if err != nil {
		fmt.Fprintf(stderr, "make an empty Codex home for the tests: %v\n", err)
		return 1
	}
	defer os.RemoveAll(home)
	previous, had := os.LookupEnv(codex.ProviderHomeVariable)
	if err := os.Setenv(codex.ProviderHomeVariable, home); err != nil {
		fmt.Fprintf(stderr, "name an empty Codex home for the tests: %v\n", err)
		return 1
	}
	defer func() {
		if had {
			os.Setenv(codex.ProviderHomeVariable, previous)
		} else {
			os.Unsetenv(codex.ProviderHomeVariable)
		}
	}()
	return tests()
}
