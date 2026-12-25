package mergequeuetests

// While GitHub holds a merge the queue asked for, every pass asks GitHub what
// the merge is waiting on and keeps the answer on the entry. A withdrawal for
// waiting too long names what GitHub last said; a read that failed is kept as
// a failure and not counted as GitHub holding the merge; and a required check
// that failed ends the wait at once.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestAMergeHeldOnAPendingRequiredCheckIsWithdrawnNamingThatCheck(t *testing.T) {
	t.Parallel()

	github := &testharness.RecordedGitHub{Reply: testharness.RecordedReply(t, "pending-required-check.json")}
	f, withdrawer, repair := testharness.HeldMergeFixture(t, github)

	// Inside the limit: the pass waits, says what GitHub said, and keeps it.
	pass := f.PassAt(0)
	if pass.Outcome != runstate.MergeQueuePassWaiting || !strings.Contains(pass.Says, `the required check "build" has not finished`) {
		t.Fatalf("Pass() = %#v, want it waiting and naming the build GitHub waits on", pass)
	}
	reading := f.ForgeReading()
	if reading.Unread != "" || reading.MergeState != "BLOCKED" || len(reading.PendingChecks) != 1 || reading.PendingChecks[0] != "build" || reading.At.IsZero() {
		t.Fatalf("reading = %#v, want GitHub's BLOCKED with the pending build, and its time", reading)
	}
	if withdrawer.Count() != 0 {
		t.Fatal("a merge inside the limit was withdrawn")
	}

	// Past the limit: withdrawn, and the handback names what GitHub last said.
	pass = f.PassAt(2 * time.Hour)
	if pass.Outcome != runstate.MergeQueuePassHandedBack || withdrawer.Count() != 1 || repair.Count() != 1 {
		t.Fatalf("Pass() = %#v with %d withdrawals, want the merge withdrawn and handed back", pass, withdrawer.Count())
	}
	reason := f.Landing().Handback.Reason
	for _, want := range []string{"longer than the 1 hour a merge may be held (triage.stuck_merge_age)", "GitHub said the merge of pull request", `the required check "build" has not finished`, "merge state BLOCKED"} {
		if !strings.Contains(reason, want) {
			t.Errorf("handback reason = %q, want it to say %q", reason, want)
		}
	}
}

func TestAMergeBlockedByABranchRuleIsWithdrawnNamingTheRule(t *testing.T) {
	t.Parallel()

	github := &testharness.RecordedGitHub{Reply: testharness.RecordedReply(t, "branch-rule.json")}
	f, withdrawer, _ := testharness.HeldMergeFixture(t, github)
	if pass := f.PassAt(2 * time.Hour); pass.Outcome != runstate.MergeQueuePassHandedBack || withdrawer.Count() != 1 {
		t.Fatalf("Pass() = %#v with %d withdrawals, want the merge withdrawn past the limit", pass, withdrawer.Count())
	}
	if reason := f.Landing().Handback.Reason; !strings.Contains(reason, "a branch rule requires an approving review") {
		t.Errorf("handback reason = %q, want the required review GitHub reports named", reason)
	}
}

func TestAFailedReadOfGitHubIsKeptAndNotCountedAsGitHubHoldingTheMerge(t *testing.T) {
	t.Parallel()

	github := &testharness.RecordedGitHub{Refuse: `Post "https://api.github.com/graphql": tls: failed to verify certificate: x509: certificate signed by unknown authority`}
	f, withdrawer, _ := testharness.HeldMergeFixture(t, github)

	// Past the limit, but GitHub cannot be asked: nothing is withdrawn, and the
	// entry keeps the failure rather than a reason.
	pass := f.PassAt(2 * time.Hour)
	if pass.Outcome != runstate.MergeQueuePassWaiting || withdrawer.Count() != 0 {
		t.Fatalf("Pass() = %#v with %d withdrawals, want it waiting with nothing withdrawn", pass, withdrawer.Count())
	}
	if !strings.Contains(pass.Says, "GitHub could not be asked") || !strings.Contains(pass.Says, "x509") {
		t.Errorf("pass says %q, want the failed read named", pass.Says)
	}
	if reading := f.ForgeReading(); reading.Unread == "" || reading.WaitingOn != "" || !strings.Contains(reading.Unread, "certificate") {
		t.Fatalf("reading = %#v, want the failed read kept as the reading", reading)
	}

	// GitHub answers again. The time since the failed read is taken off the
	// wait, so a merge that would otherwise be past the limit is not.
	reading := f.ForgeReading()
	reading.At = reading.At.Add(-2 * time.Hour)
	if err := f.Queue.RecordForgeReading(context.Background(), testharness.QueueKey, f.Entry.EntryID, reading); err != nil {
		t.Fatal(err)
	}
	github.Refuse, github.Reply = "", testharness.RecordedReply(t, "pending-required-check.json")
	pass = f.PassAt(2 * time.Hour)
	if pass.Outcome != runstate.MergeQueuePassWaiting || withdrawer.Count() != 0 {
		t.Fatalf("Pass() = %#v with %d withdrawals, want the unread time left out of the wait", pass, withdrawer.Count())
	}
	if after := f.ForgeReading(); after.Unread != "" || after.UnreadFor < 2*time.Hour {
		t.Fatalf("reading = %#v, want GitHub's answer kept with at least two hours unread", after)
	}
}

func TestAFailedRequiredCheckEndsTheWaitAtOnce(t *testing.T) {
	t.Parallel()

	github := &testharness.RecordedGitHub{Reply: testharness.RecordedReply(t, "failed-required-check.json")}
	f, withdrawer, repair := testharness.HeldMergeFixture(t, github)

	// Well inside the limit, the failed build ends the wait.
	pass := f.PassAt(0)
	if pass.Outcome != runstate.MergeQueuePassHandedBack || withdrawer.Count() != 1 || repair.Count() != 1 {
		t.Fatalf("Pass() = %#v with %d withdrawals, want the merge withdrawn at once and handed back", pass, withdrawer.Count())
	}
	reason := f.Landing().Handback.Reason
	if !strings.Contains(reason, `required check "build" (failure) failed`) || strings.Contains(reason, "docs-preview") {
		t.Errorf("handback reason = %q, want the failed required build named and nothing else", reason)
	}
}
