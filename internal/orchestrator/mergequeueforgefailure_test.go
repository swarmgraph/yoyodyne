package orchestrator

// A merge queue candidate handed back over a required check GitHub failed
// names the failing tests GitHub's log names, each with its package and
// whether the change touches it, and keeps the end of the log; a log that
// cannot be read is said as such.

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// GitHub's failing tests are judged by the rule a run's own pull request's are:
// a changed file in the package's directory touches its tests.
func TestGitHubsFailingTestsAreJudgedAgainstTheCandidatesPaths(t *testing.T) {
	t.Parallel()

	output := publish.CheckOutput{FailingTests: []string{"TestBeads", "TestChat"}, Tail: "--- FAIL: TestBeads (0.01s)\nFAIL\nFAIL\texample.com/shop/internal/beads\t0.2s\n" +
		"--- FAIL: TestChat (0.01s)\nFAIL\nFAIL\texample.com/shop/internal/chat\t0.2s\n"}
	judged := judgeForgeLog(output, []string{"internal/beads/client.go"}, "")
	if len(judged.Tests) != 2 || !judged.Tests[0].Touched || judged.Tests[1].Touched || judged.Unnamed != "" {
		t.Fatalf("judgment = %#v, want TestBeads touched and TestChat not", judged)
	}
	unknown := judgeForgeLog(output, nil, "the candidate's paths could not be listed")
	if unknown.Tests[0].Touched || !strings.Contains(unknown.Unnamed, "could not be listed") || unknown.Untouched() {
		t.Fatalf("judgment = %#v, want no test judged untouched without the candidate's paths", unknown)
	}
	described := runstate.MergeQueueFailedCheck{Command: "test", ForgeTests: &judged}.DescribeTests()
	if want := "Failing tests in GitHub's log: TestBeads in example.com/shop/internal/beads, a package the change touches; TestChat in example.com/shop/internal/chat, a package the change does not touch."; described != want {
		t.Fatalf("described = %q, want %q", described, want)
	}
}
