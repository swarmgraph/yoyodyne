package cli

import (
	"os"
	"regexp"
	"strconv"
	"testing"
	"time"
)

// ciJobSetup is the most the steps ahead of the suite in GitHub's test and race
// jobs are allowed: checking out the whole history, which the document header
// check needs, and setting up Go with its cache.
const ciJobSetup = 5 * time.Minute

// TestGitHubsTestJobsOutlastTheSuitesOwnTimeLimit holds the test and race jobs
// in .github/workflows/ci.yml, and the ones of the same names in
// .github/workflows/release.yml that a tag waits on before it is published, to
// at least the Makefile's TEST_TIMEOUT plus
// ciJobSetup. A job whose limit is shorter cancels a package that is still
// inside its own limit, and GitHub's log of a cancelled job names no failing
// test, so the change is handed back with nothing to repair.
func TestGitHubsTestJobsOutlastTheSuitesOwnTimeLimit(t *testing.T) {
	t.Parallel()

	makefile, err := os.ReadFile("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^TEST_TIMEOUT \?= (\S+)$`).FindSubmatch(makefile)
	if match == nil {
		t.Fatal("the Makefile sets no TEST_TIMEOUT for this test to compare GitHub's jobs with")
	}
	suite, err := time.ParseDuration(string(match[1]))
	if err != nil {
		t.Fatalf("the Makefile's TEST_TIMEOUT %q does not read as a duration: %v", match[1], err)
	}

	for _, file := range []string{"ci.yml", "release.yml"} {
		workflow, err := os.ReadFile("../../.github/workflows/" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, job := range []string{"test", "race"} {
			limit := regexp.MustCompile(`(?m)^  ` + job + `:\n(?:    .*\n)*?    timeout-minutes: (\d+)$`).FindSubmatch(workflow)
			if limit == nil {
				t.Errorf("GitHub's %s job in %s has no timeout-minutes this test can read", job, file)
				continue
			}
			minutes, err := strconv.Atoi(string(limit[1]))
			if err != nil {
				t.Fatal(err)
			}
			if got, want := time.Duration(minutes)*time.Minute, suite+ciJobSetup; got < want {
				t.Errorf("GitHub's %s job in %s may run %s, less than the %s the Makefile gives one package's tests plus %s to check out and set up Go; raise its timeout-minutes to at least %d, or lower TEST_TIMEOUT",
					job, file, got, suite, ciJobSetup, int(want.Minutes()))
			}
		}
	}
}
