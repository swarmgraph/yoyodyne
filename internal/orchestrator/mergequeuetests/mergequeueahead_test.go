package mergequeuetests

// Checking the next merge queue candidate while the current one is still being
// checked (mergequeueahead.go): a candidate checked ahead lands only once the
// candidate before it landed as exactly the commit it was built on, and is
// thrown away and built again on the real target, with nothing charged to its
// change, when the one before it fails, is withdrawn, or lands as another
// commit. The project's checks here are shell commands over its own files.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// aheadFixture is a queue landing locally with two admitted changes, the
// fixture's own first and another behind it, checked by checks expects.
func aheadFixture(t *testing.T, checks ...string) (*testharness.PromotionFixture, runstate.MergeQueueEntry) {
	t.Helper()
	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	f.Worker.CheckAhead = true
	f.Worker.Pipeline.Config.Checks = checks
	second := f.AdmitAnother(testharness.QueueKey, "second", "second.txt", "the second change\n")
	return f, second
}

func TestACandidateCheckedAheadLandsOnceTheOneBeforeItLandsAsItself(t *testing.T) {
	t.Parallel()

	f, second := aheadFixture(t, "test -f other.txt")
	// The first check stage waits for the second to start, so the two can only
	// both finish if they run side by side.
	together := make(chan struct{})
	overlapped := false
	f.Checks.Before = func(call int) {
		switch call {
		case 1:
			select {
			case <-together:
				overlapped = true
			case <-time.After(30 * time.Second):
			}
		case 2:
			close(together)
		}
	}
	base := f.Local("main")
	verification, err := f.Work()
	if err != nil || !verification.Verified || verification.Ahead == nil || !verification.Ahead.Verified || verification.Ahead.Entry.EntryID != second.EntryID {
		t.Fatalf("Work() = %#v (ahead %#v), %v; want the first verified and the second verified ahead of it", verification, verification.Ahead, err)
	}
	if !overlapped {
		t.Fatal("the candidate checked ahead did not run beside the current one")
	}
	current := verification.Generation
	ahead := verification.Ahead.Generation
	if current.TargetBase != base || ahead.TargetBase != current.Candidate || ahead.BuiltAhead == nil ||
		ahead.BuiltAhead.Candidate != current.Candidate || ahead.BuiltAhead.OnTarget != base || ahead.BuiltAhead.EntryID != f.Entry.EntryID {
		t.Fatalf("ahead generation base %s built ahead %#v, want it on the current candidate %s while the target is at %s", ahead.TargetBase, ahead.BuiltAhead, current.Candidate, base)
	}
	if parents := testharness.GitLine(t, f.Repository, "rev-list", "--parents", "-n", "1", ahead.Candidate); !strings.HasPrefix(parents, ahead.Candidate+" "+current.Candidate+" ") {
		t.Fatalf("ahead candidate parents = %q, want the current candidate first", parents)
	}
	if !strings.Contains(f.Reviewer.Last().Context, "built ahead") && !strings.Contains(f.Reviewer.Requests[0].Context, "built ahead") {
		t.Fatal("the reviewer of the candidate checked ahead was not told what it stands on")
	}

	pass := f.Pass(testharness.QueueKey)
	if pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want both changes landed", pass)
	}
	// The candidate checked ahead landed as it was checked: nothing was built,
	// checked or reviewed again.
	if f.Checks.Calls() != 2 || f.Reviewer.Calls() != 2 {
		t.Fatalf("checks ran %d times and reviews %d, want one of each per change", f.Checks.Calls(), f.Reviewer.Calls())
	}
	if f.Local("main") != ahead.Candidate {
		t.Fatalf("main = %s, want the candidate checked ahead, %s", f.Local("main"), ahead.Candidate)
	}
	landed := f.LandingOf(second)
	if landed.Completion == nil || landed.Completion.Landed != ahead.Candidate || landed.Completion.Binding != ahead.Binding() || landed.Completion.TargetBase != current.Candidate {
		t.Fatalf("completion = %#v, want the candidate checked ahead landed on the one before it", landed.Completion)
	}
	if generations := f.GenerationsOf(second); len(generations) != 1 || generations[0].Invalidated != nil {
		t.Fatalf("generations of the entry behind = %#v, want the one checked ahead and nothing else", generations)
	}
}

func TestACandidateCheckedAheadIsRebuiltUnchargedWhenTheOneBeforeItFails(t *testing.T) {
	t.Parallel()

	// The first change adds feature.txt, which this check refuses; the second
	// does not, so its candidate built ahead fails too, only because of the
	// first.
	f, second := aheadFixture(t, "test ! -f feature.txt")
	f.Run.AdmittedRun.State.Branch = "change"
	f.Worker.Pipeline.Config.Execution.RepairAttemptsBeforeReplan = 2
	// The first candidate's check fails at once, and a candidate checked ahead
	// is stopped when the one before it does not end verified. Neither check
	// starts until both have been asked for, so the candidate checked ahead has
	// been built and recorded by the time the first one fails, however the two
	// goroutines are scheduled; otherwise it may be stopped before it is built
	// and the entry behind is only ever built once, on the real target.
	bothAsked := make(chan struct{})
	f.Checks.Before = func(call int) {
		if call == 2 {
			close(bothAsked)
		}
		select {
		case <-bothAsked:
		case <-time.After(30 * time.Second):
		}
	}
	repair := &testharness.RecordingRepair{}
	f.Promoter.Repair = repair
	base := f.Local("main")
	verification, err := f.Work()
	if err != nil || verification.Verified || verification.Ahead == nil {
		t.Fatalf("Work() = %#v, %v; want the first refused and the second checked ahead", verification, err)
	}
	ahead := verification.Generation.Candidate

	pass := f.Pass(testharness.QueueKey)
	if pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the first handed back and the second landed", pass)
	}
	if repair.Count() != 1 || repair.Given[0].Continuation != runstate.MergeQueueContinueRepair {
		t.Fatalf("repair given %#v, want only the failing change handed back", repair.Given)
	}
	if f.Landing().Handback == nil {
		t.Fatal("the change whose own candidate failed was not handed back")
	}
	f.AssertRebuiltUncharged(second, ahead)
	if rebuilt := f.GenerationsOf(second)[1]; rebuilt.TargetBase != base || f.Local("main") != rebuilt.Candidate {
		t.Fatalf("the rebuilt candidate stands on %s and main is %s, want it on %s and landed", rebuilt.TargetBase, f.Local("main"), base)
	}
}

func TestACandidateCheckedAheadIsRebuiltUnchargedWhenTheOneBeforeItIsWithdrawn(t *testing.T) {
	t.Parallel()

	f, second := aheadFixture(t, "test -f other.txt")
	base := f.Local("main")
	verification, err := f.Work()
	if err != nil || !verification.Verified || verification.Ahead == nil || !verification.Ahead.Verified {
		t.Fatalf("Work() = %#v, %v; want both verified", verification, err)
	}
	withdrawn, err := f.Promoter.Withdraw(context.Background(), testharness.QueueKey, f.Entry.EntryID, "its head is to be rewritten")
	if err != nil || !withdrawn.Withdrawn {
		t.Fatalf("Withdraw() = %#v, %v; want the first entry withdrawn", withdrawn, err)
	}
	if pass := f.Pass(testharness.QueueKey); pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want the second landed", pass)
	}
	f.AssertRebuiltUncharged(second, verification.Generation.Candidate)
	if rebuilt := f.GenerationsOf(second)[1]; rebuilt.TargetBase != base {
		t.Fatalf("the rebuilt candidate stands on %s, want the target the withdrawn one never moved, %s", rebuilt.TargetBase, base)
	}
}

func TestACandidateCheckedAheadIsRebuiltUnchargedWhenTheOneBeforeItLandsAsAnotherCommit(t *testing.T) {
	t.Parallel()

	f, second := aheadFixture(t, "test -f other.txt")
	verification, err := f.Work()
	if err != nil || !verification.Verified || verification.Ahead == nil || !verification.Ahead.Verified {
		t.Fatalf("Work() = %#v, %v; want both verified", verification, err)
	}
	// The target comes to land through a pull request, which the forge merges
	// with a merge commit of its own above the candidate.
	f.Remote = testharness.AddBareRemote(t, f.Repository)
	f.Forge = &testharness.StoppingForge{Forge: &orchestratortest.Forge{Remote: f.Remote, TargetProtection: publish.BranchProtection{Protected: true, By: "a ruleset"}}, Stop: map[runstate.MergeQueueMutation]string{}}
	*f.Worker.Pipeline = testharness.Publishing(*f.Worker.Pipeline, f.Forge)

	if pass := f.Pass(testharness.QueueKey); pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want both landed", pass)
	}
	first := f.Landing().Completion
	if first == nil || first.Landed != verification.Generation.Candidate {
		t.Fatalf("first completion = %#v, want the first candidate landed", first)
	}
	f.AssertRebuiltUncharged(second, verification.Generation.Candidate)
	rebuilt := f.GenerationsOf(second)[1]
	if rebuilt.TargetBase == first.Landed || f.GenerationsOf(second)[0].Invalidated.ObservedTarget != rebuilt.TargetBase {
		t.Fatalf("rebuilt on %s, want it on the forge's merge commit rather than the candidate %s", rebuilt.TargetBase, first.Landed)
	}
}

func TestNothingIsCheckedAheadOnATargetThatLandsThroughAPullRequest(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandProtected)
	f.Worker.CheckAhead = true
	f.Worker.Pipeline.Config.Checks = []string{"test -f other.txt"}
	second := f.AdmitAnother(testharness.QueueKey, "second", "second.txt", "the second change\n")
	verification, err := f.Work()
	if err != nil || !verification.Verified || verification.Ahead == nil || !strings.Contains(verification.Ahead.Waiting, "merge commit of its own") {
		t.Fatalf("Work() = %#v (ahead %#v), %v; want the first verified and the reason nothing was checked ahead", verification, verification.Ahead, err)
	}
	if generations := f.GenerationsOf(second); len(generations) != 0 {
		t.Fatalf("generations of the entry behind = %#v, want none built", generations)
	}
}

// The candidate checked ahead is the entry the queue's order would take next,
// not the next one admitted. With code, a design, code and a second design
// admitted in that order and no priority 0 code, the worker takes the code
// admitted first, because a document never starts ahead of code already
// waiting, and checks the first design ahead: once that code has landed no
// code admitted before the first design waits. In admission order the same
// would be true, so the test also holds that the code admitted between the
// designs, which by priority alone would come next, is not what is checked.
func TestTheCandidateCheckedAheadIsTheOneTheOrderTakesNext(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	f.Worker.CheckAhead = true
	f.Tracker.Item.Priority = 4
	f.Tracker.Item.Description += "\nprotected-path grant: docs/designs/first.md\nprotected-path grant: docs/designs/second.md\n"
	pipeline := f.Worker.Pipeline
	pipeline.Config.Checks = []string{"true"}
	pipeline.Config.Product.Designs = "docs/designs"
	base := testharness.GitLine(t, f.Repository, "rev-parse", "main")
	admitted := f.Runs.(*testharness.AdmittedRun)
	admitted.State.BaseCommit = testharness.GitLine(t, f.Repository, "merge-base", "main", f.Head)
	firstDesign := f.AdmitAnother(testharness.QueueKey, "first-design", "docs/designs/first.md", "# First\n")
	admitted.Others[firstDesign.RunID] = withBase(admitted.Others[firstDesign.RunID], base)
	between := f.AdmitAnother(testharness.QueueKey, "between", "between.txt", "code admitted between the designs\n")
	admitted.Others[between.RunID] = withBase(admitted.Others[between.RunID], base)
	secondDesign := f.AdmitAnother(testharness.QueueKey, "second-design", "docs/designs/second.md", "# Second\n")
	admitted.Others[secondDesign.RunID] = withBase(admitted.Others[secondDesign.RunID], base)

	verification, err := f.Work()
	if err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if verification.Entry.EntryID != f.Entry.EntryID {
		t.Fatalf("worked entry %d, want the code admitted first, entry %d, ahead of the design admitted after it", verification.Entry.Order, f.Entry.Order)
	}
	if verification.Ahead == nil {
		t.Fatalf("nothing was checked ahead (%q), want the first design", verification.Waiting)
	}
	if got := verification.Ahead.Entry; got.EntryID != firstDesign.EntryID {
		t.Fatalf("checked entry %d ahead, want the first design, entry %d, which the order takes once the code before it has landed (not entry %d, admitted after it, nor the second design, entry %d, which waits behind that code)", got.Order, firstDesign.Order, between.Order, secondDesign.Order)
	}
}

// Checking ahead takes priority 0 code admitted later over priority 2 code
// admitted earlier, because that is what the queue takes once the entry being
// worked has landed; in admission order it would have checked the older one.
func TestCheckingAheadTakesPriorityZeroCodeOverOlderPriorityTwoCode(t *testing.T) {
	t.Parallel()

	f, older := testharness.PriorityFixture(t)
	urgent := f.AdmitAnotherFor(testharness.QueueKey, "yoyodyne-urgent", "urgent", "urgent.txt", "priority 0 code\n")
	verification, err := f.Work()
	if err != nil || verification.Entry.EntryID != f.Entry.EntryID {
		t.Fatalf("Work() = entry %d, %v; want the first priority 0 entry, %d", verification.Entry.Order, err, f.Entry.Order)
	}
	if verification.Ahead == nil || verification.Ahead.Entry.EntryID != urgent.EntryID {
		t.Fatalf("checked ahead %#v, want the priority 0 entry %d rather than the older priority 2 entry %d", verification.Ahead, urgent.Order, older.Order)
	}
	if generations := f.GenerationsOf(older); len(generations) != 0 {
		t.Fatalf("generations of the older priority 2 entry = %#v, want none built", generations)
	}
}
