package mergequeuetests

// A merge queue candidate handed back over a required check GitHub failed
// names the failing tests GitHub's log names, each with its package and
// whether the change touches it, and keeps the end of the log; a log that
// cannot be read is said as such.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// heldReviewer holds every review until its context ends, so GitHub's checks
// settle first.
type heldReviewer struct{ started chan struct{} }

func (r *heldReviewer) Review(ctx context.Context, _ review.Request) (review.Result, error) {
	select {
	case r.started <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return review.Result{}, ctx.Err()
}

func TestACandidateHandedBackOverAFailedGitHubCheckNamesItsFailingTests(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		output publish.CheckOutput
		err    error
		says   []string
		tests  int
		unread bool
	}{
		{
			name: "one failing test",
			output: publish.CheckOutput{FailingTests: []string{"TestBeads"}, Tail: "--- FAIL: TestBeads (0.01s)\n" +
				"    beads_test.go:12: the store said no\nFAIL\nFAIL\texample.com/shop/internal/beads\t0.2s\nok  \texample.com/shop/internal/chat\t0.1s\n"},
			says: []string{
				"Failing test in GitHub's log: TestBeads in example.com/shop/internal/beads, a package the change does not touch",
			},
			tests: 1,
		},
		{
			name: "several failing tests, one whose package the end of the log does not name",
			output: publish.CheckOutput{FailingTests: []string{"TestEarlier", "TestBeads/sub", "TestChat"}, Cut: true, Tail: "--- FAIL: TestBeads (0.01s)\n" +
				"    --- FAIL: TestBeads/sub (0.00s)\nFAIL\nFAIL\texample.com/shop/internal/beads\t0.2s\n" +
				"--- FAIL: TestChat (0.02s)\n    chat_test.go:4: timed out\nFAIL\nFAIL\texample.com/shop/internal/chat\t0.3s\n"},
			says: []string{
				"Failing tests in GitHub's log: TestBeads in example.com/shop/internal/beads, a package the change does not touch",
				"TestChat in example.com/shop/internal/chat, a package the change does not touch",
				"TestEarlier, whose package the end of GitHub's log that was read does not name",
			},
			tests: 3,
		},
		{
			name:   "a log that cannot be read",
			err:    errors.New("read the forge's log of check \"test\": HTTP 410: the log has expired"),
			says:   []string{"GitHub's log of test could not be read, so its failing tests are not named here: read the forge's log of check \"test\": HTTP 410: the log has expired"},
			unread: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var base string
			f, forge := testharness.QuickFixture(t, func(commit, name string, _ int) publish.CheckResult {
				if commit != base && name == "test" {
					return publish.CheckFailed
				}
				return publish.CheckPassed
			})
			base = testharness.GitLine(t, f.Repository, "rev-parse", "main")
			forge.Output = func(check publish.RequiredCheck) (publish.CheckOutput, error) {
				if check.Name != "test" {
					return publish.CheckOutput{}, errors.New("only test failed")
				}
				return tc.output, tc.err
			}
			f.Worker.Pipeline.Reviewer = &heldReviewer{started: make(chan struct{}, 1)}
			if verification, err := f.Work(); err != nil || verification.Verified {
				t.Fatalf("Work() = %#v, %v; want the candidate refused for the failed required check", verification, err)
			}
			generations := f.Generations()
			recorded := generations[len(generations)-1].CIChecks.FailureOf("test")
			if recorded == nil {
				t.Fatalf("GitHub's checks = %#v, want what the failed job's log said recorded", generations[len(generations)-1].CIChecks)
			}
			if tc.unread != (recorded.Unread != "") || (!tc.unread && (recorded.ForgeTests == nil || len(recorded.ForgeTests.Tests) != tc.tests || recorded.Output == "")) {
				t.Fatalf("the failed job's record = %#v, want %d tests and the end of its log, or why it could not be read", recorded, tc.tests)
			}
			failure, failed, err := orchestrator.ClassifyMergeQueueFailure(orchestrator.MergeQueueFailureEvidence{
				Generations: generations, Configured: generations[len(generations)-1].Checks,
			})
			if err != nil || !failed || failure.Class != runstate.MergeQueueCandidateDefect || failure.FailedCheck == nil || failure.FailedCheck.Command != "test" {
				t.Fatalf("ClassifyMergeQueueFailure() = %#v, %v, %v; want the change's defect carrying the failed job's record", failure, failed, err)
			}
			for _, want := range tc.says {
				if !strings.Contains(failure.Reason, want) {
					t.Fatalf("the hand-back's reason does not say %q:\n%s", want, failure.Reason)
				}
			}
			if !tc.unread && !strings.Contains(failure.FailedCheck.Output, "FAIL\texample.com/shop/internal/beads") {
				t.Fatalf("the hand-back keeps %q, want the end of GitHub's log", failure.FailedCheck.Output)
			}
		})
	}
}
