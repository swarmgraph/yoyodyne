package orchestrator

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

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// aheadFixture is a queue landing locally with two admitted changes, the
// fixture's own first and another behind it, checked by checks expects.
func aheadFixture(t *testing.T, checks ...string) (*promotionFixture, runstate.MergeQueueEntry) {
	t.Helper()
	f := newPromotionFixture(t, landLocally)
	f.worker.CheckAhead = true
	f.worker.Pipeline.Config.Checks = checks
	second := f.admitAnother(queueKey, "second", "second.txt", "the second change\n")
	return f, second
}

func (f *promotionFixture) generationsOf(entry runstate.MergeQueueEntry) []runstate.MergeQueueGeneration {
	f.t.Helper()
	generations, err := f.queue.Generations(queueKey, entry.EntryID)
	if err != nil {
		f.t.Fatalf("Generations() error = %v", err)
	}
	return generations
}

func (f *promotionFixture) landingOf(entry runstate.MergeQueueEntry) runstate.MergeQueueLanding {
	f.t.Helper()
	landing, _, err := f.queue.Landing(queueKey, entry.EntryID)
	if err != nil {
		f.t.Fatalf("Landing() error = %v", err)
	}
	return landing
}

// assertRebuiltUncharged checks the entry's candidate checked ahead was thrown
// away as a base that did not land, a candidate built on the real target
// landed in its place, and nothing about it was handed back or charged.
func (f *promotionFixture) assertRebuiltUncharged(entry runstate.MergeQueueEntry, ahead string) {
	f.t.Helper()
	generations := f.generationsOf(entry)
	if len(generations) != 2 {
		f.t.Fatalf("generations of the entry behind = %d, want the one checked ahead and its rebuild", len(generations))
	}
	first, second := generations[0], generations[1]
	if first.BuiltAhead == nil || first.TargetBase != ahead || first.Invalidated == nil || first.Invalidated.Reason != runstate.MergeQueueBaseNotLanded {
		f.t.Fatalf("generation 1 = built ahead %#v on %s, invalidated %#v; want it built on %s and thrown away because that did not land", first.BuiltAhead, first.TargetBase, first.Invalidated, ahead)
	}
	if second.BuiltAhead != nil || second.TargetBase == ahead {
		f.t.Fatalf("generation 2 = built ahead %#v on %s, want it built on the real target", second.BuiltAhead, second.TargetBase)
	}
	landing := f.landingOf(entry)
	if landing.Handback != nil {
		f.t.Fatalf("handback = %#v, want nothing handed back for a base that did not land", landing.Handback)
	}
	if landing.Completion == nil || !landing.Completion.Whole() || landing.Completion.Landed != second.Candidate || landing.Completion.TargetBase != second.TargetBase {
		f.t.Fatalf("completion = %#v, want the rebuilt candidate landed", landing.Completion)
	}
	if run := f.run.admittedRun.others[entry.RunID]; run.RepairAttempts != 0 {
		f.t.Fatalf("the run behind spent %d repair attempts, want none", run.RepairAttempts)
	}
}

func TestACandidateCheckedAheadLandsOnceTheOneBeforeItLandsAsItself(t *testing.T) {
	t.Parallel()

	f, second := aheadFixture(t, "test -f other.txt")
	// The first check stage waits for the second to start, so the two can only
	// both finish if they run side by side.
	together := make(chan struct{})
	overlapped := false
	f.checks.before = func(call int) {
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
	base := f.local("main")
	verification, err := f.work()
	if err != nil || !verification.Verified || verification.Ahead == nil || !verification.Ahead.Verified || verification.Ahead.Entry.EntryID != second.EntryID {
		t.Fatalf("Work() = %#v (ahead %#v), %v; want the first verified and the second verified ahead of it", verification, verification.Ahead, err)
	}
	if !overlapped {
		t.Fatal("the candidate checked ahead did not run beside the current one")
	}
	current := verification.Generation
	ahead := verification.Ahead.Generation
	if current.TargetBase != base || ahead.TargetBase != current.Candidate || ahead.BuiltAhead == nil ||
		ahead.BuiltAhead.Candidate != current.Candidate || ahead.BuiltAhead.OnTarget != base || ahead.BuiltAhead.EntryID != f.entry.EntryID {
		t.Fatalf("ahead generation base %s built ahead %#v, want it on the current candidate %s while the target is at %s", ahead.TargetBase, ahead.BuiltAhead, current.Candidate, base)
	}
	if parents := gitLine(t, f.repository, "rev-list", "--parents", "-n", "1", ahead.Candidate); !strings.HasPrefix(parents, ahead.Candidate+" "+current.Candidate+" ") {
		t.Fatalf("ahead candidate parents = %q, want the current candidate first", parents)
	}
	if !strings.Contains(f.reviewer.last().Context, "built ahead") && !strings.Contains(f.reviewer.requests[0].Context, "built ahead") {
		t.Fatal("the reviewer of the candidate checked ahead was not told what it stands on")
	}

	pass := f.pass(queueKey)
	if pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want both changes landed", pass)
	}
	// The candidate checked ahead landed as it was checked: nothing was built,
	// checked or reviewed again.
	if f.checks.calls() != 2 || f.reviewer.calls() != 2 {
		t.Fatalf("checks ran %d times and reviews %d, want one of each per change", f.checks.calls(), f.reviewer.calls())
	}
	if f.local("main") != ahead.Candidate {
		t.Fatalf("main = %s, want the candidate checked ahead, %s", f.local("main"), ahead.Candidate)
	}
	landed := f.landingOf(second)
	if landed.Completion == nil || landed.Completion.Landed != ahead.Candidate || landed.Completion.Binding != ahead.Binding() || landed.Completion.TargetBase != current.Candidate {
		t.Fatalf("completion = %#v, want the candidate checked ahead landed on the one before it", landed.Completion)
	}
	if generations := f.generationsOf(second); len(generations) != 1 || generations[0].Invalidated != nil {
		t.Fatalf("generations of the entry behind = %#v, want the one checked ahead and nothing else", generations)
	}
}

func TestACandidateCheckedAheadIsRebuiltUnchargedWhenTheOneBeforeItFails(t *testing.T) {
	t.Parallel()

	// The first change adds feature.txt, which this check refuses; the second
	// does not, so its candidate built ahead fails too, only because of the
	// first.
	f, second := aheadFixture(t, "test ! -f feature.txt")
	f.run.admittedRun.state.Branch = "change"
	f.worker.Pipeline.Config.Execution.RepairAttemptsBeforeReplan = 2
	// The first candidate's check fails at once, and a candidate checked ahead
	// is stopped when the one before it does not end verified. Neither check
	// starts until both have been asked for, so the candidate checked ahead has
	// been built and recorded by the time the first one fails, however the two
	// goroutines are scheduled; otherwise it may be stopped before it is built
	// and the entry behind is only ever built once, on the real target.
	bothAsked := make(chan struct{})
	f.checks.before = func(call int) {
		if call == 2 {
			close(bothAsked)
		}
		select {
		case <-bothAsked:
		case <-time.After(30 * time.Second):
		}
	}
	repair := &recordingRepair{}
	f.promoter.Repair = repair
	base := f.local("main")
	verification, err := f.work()
	if err != nil || verification.Verified || verification.Ahead == nil {
		t.Fatalf("Work() = %#v, %v; want the first refused and the second checked ahead", verification, err)
	}
	ahead := verification.Generation.Candidate

	pass := f.pass(queueKey)
	if pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the first handed back and the second landed", pass)
	}
	if repair.count() != 1 || repair.given[0].Continuation != runstate.MergeQueueContinueRepair {
		t.Fatalf("repair given %#v, want only the failing change handed back", repair.given)
	}
	if f.landing().Handback == nil {
		t.Fatal("the change whose own candidate failed was not handed back")
	}
	f.assertRebuiltUncharged(second, ahead)
	if rebuilt := f.generationsOf(second)[1]; rebuilt.TargetBase != base || f.local("main") != rebuilt.Candidate {
		t.Fatalf("the rebuilt candidate stands on %s and main is %s, want it on %s and landed", rebuilt.TargetBase, f.local("main"), base)
	}
}

func TestACandidateCheckedAheadIsRebuiltUnchargedWhenTheOneBeforeItIsWithdrawn(t *testing.T) {
	t.Parallel()

	f, second := aheadFixture(t, "test -f other.txt")
	base := f.local("main")
	verification, err := f.work()
	if err != nil || !verification.Verified || verification.Ahead == nil || !verification.Ahead.Verified {
		t.Fatalf("Work() = %#v, %v; want both verified", verification, err)
	}
	withdrawn, err := f.promoter.Withdraw(context.Background(), queueKey, f.entry.EntryID, "its head is to be rewritten")
	if err != nil || !withdrawn.Withdrawn {
		t.Fatalf("Withdraw() = %#v, %v; want the first entry withdrawn", withdrawn, err)
	}
	if pass := f.pass(queueKey); pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want the second landed", pass)
	}
	f.assertRebuiltUncharged(second, verification.Generation.Candidate)
	if rebuilt := f.generationsOf(second)[1]; rebuilt.TargetBase != base {
		t.Fatalf("the rebuilt candidate stands on %s, want the target the withdrawn one never moved, %s", rebuilt.TargetBase, base)
	}
}

func TestACandidateCheckedAheadIsRebuiltUnchargedWhenTheOneBeforeItLandsAsAnotherCommit(t *testing.T) {
	t.Parallel()

	f, second := aheadFixture(t, "test -f other.txt")
	verification, err := f.work()
	if err != nil || !verification.Verified || verification.Ahead == nil || !verification.Ahead.Verified {
		t.Fatalf("Work() = %#v, %v; want both verified", verification, err)
	}
	// The target comes to land through a pull request, which the forge merges
	// with a merge commit of its own above the candidate.
	f.remote = addBareRemote(t, f.repository)
	f.forge = &stoppingForge{Forge: &orchestratortest.Forge{Remote: f.remote, TargetProtection: publish.BranchProtection{Protected: true, By: "a ruleset"}}, stop: map[runstate.MergeQueueMutation]string{}}
	*f.worker.Pipeline = publishing(*f.worker.Pipeline, f.forge)

	if pass := f.pass(queueKey); pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want both landed", pass)
	}
	first := f.landing().Completion
	if first == nil || first.Landed != verification.Generation.Candidate {
		t.Fatalf("first completion = %#v, want the first candidate landed", first)
	}
	f.assertRebuiltUncharged(second, verification.Generation.Candidate)
	rebuilt := f.generationsOf(second)[1]
	if rebuilt.TargetBase == first.Landed || f.generationsOf(second)[0].Invalidated.ObservedTarget != rebuilt.TargetBase {
		t.Fatalf("rebuilt on %s, want it on the forge's merge commit rather than the candidate %s", rebuilt.TargetBase, first.Landed)
	}
}

func TestNothingIsCheckedAheadOnATargetThatLandsThroughAPullRequest(t *testing.T) {
	t.Parallel()

	f := newPromotionFixture(t, landProtected)
	f.worker.CheckAhead = true
	f.worker.Pipeline.Config.Checks = []string{"test -f other.txt"}
	second := f.admitAnother(queueKey, "second", "second.txt", "the second change\n")
	verification, err := f.work()
	if err != nil || !verification.Verified || verification.Ahead == nil || !strings.Contains(verification.Ahead.Waiting, "merge commit of its own") {
		t.Fatalf("Work() = %#v (ahead %#v), %v; want the first verified and the reason nothing was checked ahead", verification, verification.Ahead, err)
	}
	if generations := f.generationsOf(second); len(generations) != 0 {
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

	f := newPromotionFixture(t, landLocally)
	f.worker.CheckAhead = true
	f.tracker.Item.Priority = 4
	f.tracker.Item.Description += "\nprotected-path grant: docs/designs/first.md\nprotected-path grant: docs/designs/second.md\n"
	pipeline := f.worker.Pipeline
	pipeline.Config.Checks = []string{"true"}
	pipeline.Config.Product.Designs = "docs/designs"
	base := gitLine(t, f.repository, "rev-parse", "main")
	admitted := f.runs.(*admittedRun)
	admitted.state.BaseCommit = gitLine(t, f.repository, "merge-base", "main", f.head)
	firstDesign := f.admitAnother(queueKey, "first-design", "docs/designs/first.md", "# First\n")
	admitted.others[firstDesign.RunID] = withBase(admitted.others[firstDesign.RunID], base)
	between := f.admitAnother(queueKey, "between", "between.txt", "code admitted between the designs\n")
	admitted.others[between.RunID] = withBase(admitted.others[between.RunID], base)
	secondDesign := f.admitAnother(queueKey, "second-design", "docs/designs/second.md", "# Second\n")
	admitted.others[secondDesign.RunID] = withBase(admitted.others[secondDesign.RunID], base)

	verification, err := f.work()
	if err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if verification.Entry.EntryID != f.entry.EntryID {
		t.Fatalf("worked entry %d, want the code admitted first, entry %d, ahead of the design admitted after it", verification.Entry.Order, f.entry.Order)
	}
	if verification.Ahead == nil {
		t.Fatalf("nothing was checked ahead (%q), want the first design", verification.Waiting)
	}
	if got := verification.Ahead.Entry; got.EntryID != firstDesign.EntryID {
		t.Fatalf("checked entry %d ahead, want the first design, entry %d, which the order takes once the code before it has landed (not entry %d, admitted after it, nor the second design, entry %d, which waits behind that code)", got.Order, firstDesign.Order, between.Order, secondDesign.Order)
	}
}

// priorityFixture is a queue landing locally whose first change is priority 0
// code, with a priority 2 change admitted behind it, checked ahead by a check
// every candidate passes.
func priorityFixture(t *testing.T) (*promotionFixture, runstate.MergeQueueEntry) {
	t.Helper()
	f := newPromotionFixture(t, landLocally)
	f.worker.CheckAhead = true
	f.worker.Pipeline.Config.Checks = []string{"true"}
	f.tracker.Item.Priority = 0
	f.tracker.HoldsItem(beads.WorkItem{ID: "yoyodyne-older", Title: "Older work", Status: "open", Priority: 2})
	f.tracker.HoldsItem(beads.WorkItem{ID: "yoyodyne-urgent", Title: "Urgent work", Status: "open", Priority: 0})
	older := f.admitAnotherFor(queueKey, "yoyodyne-older", "older", "older.txt", "priority 2 code\n")
	return f, older
}

// Checking ahead takes priority 0 code admitted later over priority 2 code
// admitted earlier, because that is what the queue takes once the entry being
// worked has landed; in admission order it would have checked the older one.
func TestCheckingAheadTakesPriorityZeroCodeOverOlderPriorityTwoCode(t *testing.T) {
	t.Parallel()

	f, older := priorityFixture(t)
	urgent := f.admitAnotherFor(queueKey, "yoyodyne-urgent", "urgent", "urgent.txt", "priority 0 code\n")
	verification, err := f.work()
	if err != nil || verification.Entry.EntryID != f.entry.EntryID {
		t.Fatalf("Work() = entry %d, %v; want the first priority 0 entry, %d", verification.Entry.Order, err, f.entry.Order)
	}
	if verification.Ahead == nil || verification.Ahead.Entry.EntryID != urgent.EntryID {
		t.Fatalf("checked ahead %#v, want the priority 0 entry %d rather than the older priority 2 entry %d", verification.Ahead, urgent.Order, older.Order)
	}
	if generations := f.generationsOf(older); len(generations) != 0 {
		t.Fatalf("generations of the older priority 2 entry = %#v, want none built", generations)
	}
}

// A candidate checked ahead on an entry that then never landed as that
// candidate does not count as already being checked: it can never land, so it
// does not go ahead of priority 0 code the order puts first.
func TestACandidateCheckedAheadOfAnEntryThatNeverLandedDoesNotJumpTheOrder(t *testing.T) {
	t.Parallel()

	f, older := priorityFixture(t)
	verification, err := f.work()
	if err != nil || !verification.Verified || verification.Ahead == nil || verification.Ahead.Entry.EntryID != older.EntryID || !verification.Ahead.Verified {
		t.Fatalf("Work() = %#v (ahead %#v), %v; want the first verified and the priority 2 entry verified ahead of it", verification, verification.Ahead, err)
	}
	if withdrawn, err := f.promoter.Withdraw(context.Background(), queueKey, f.entry.EntryID, "its head is to be rewritten"); err != nil || !withdrawn.Withdrawn {
		t.Fatalf("Withdraw() = %#v, %v; want the first entry withdrawn", withdrawn, err)
	}
	urgent := f.admitAnotherFor(queueKey, "yoyodyne-urgent", "urgent", "urgent.txt", "priority 0 code\n")
	choice, found, err := f.worker.next(context.Background(), queueKey)
	if err != nil || !found {
		t.Fatalf("next() found %v, %v; want an entry", found, err)
	}
	if choice.Entry.EntryID != urgent.EntryID || choice.Rule != MergeQueueRuleUrgent {
		t.Fatalf("chose entry %d by %q, want the priority 0 entry %d by %q ahead of the priority 2 entry %d checked ahead of a withdrawn one", choice.Entry.Order, choice.Rule, urgent.Order, MergeQueueRuleUrgent, older.Order)
	}
}
