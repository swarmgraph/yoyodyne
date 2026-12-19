package claudecode

import (
	"fmt"
	"os"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// testScratch is a scratch folder cut for testRunID, for the tests that are not
// about it: every developer invocation has to carry one.
var testScratch string

// testState is the state directory it is cut in, for a session of any other role.
var testState string

// testCache is the shared build cache in that state directory, which every
// developer invocation is granted beside its scratch folder.
var testCache string

func TestMain(m *testing.M) {
	if handled := actAsLocalServiceProbe(); handled {
		return
	}
	if handled := actAsSandboxProbeCLI(); handled {
		return
	}
	// The reading sessions' hook runs this process's own executable as the
	// guard, which under test is this test binary.
	if len(os.Args) == 4 && os.Args[1] == readGuardCommand[0] && os.Args[2] == readGuardCommand[1] {
		os.Exit(GuardReadingTool(os.Args[3], os.Stdin, os.Stderr))
	}
	state, err := os.MkdirTemp("", "yoyodyne-claudecode-test-")
	if err == nil {
		testState = state
		testScratch, err = execution.PrepareScratchDirectory(state, testRunID)
	}
	if err == nil {
		testCache, err = execution.PrepareGoBuildCache(state)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(state)
	os.Exit(code)
}
