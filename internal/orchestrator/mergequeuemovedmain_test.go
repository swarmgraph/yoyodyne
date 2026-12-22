package orchestrator

// Watching for a moved main (mergequeuemovedmain.go): a candidate sent to
// GitHub and not landed, whose base main has moved off by any merge, is
// returned to draft, has merging when ready turned off, and is built again on
// main as it stands, charged to nothing and naming the commit main moved to.
// A pull request GitHub reads as conflicting because main moved is the same.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// landOnMain moves main as the harness's own landing does: committed on the
// local target and pushed to the remote.
func landOnMain(t *testing.T, f *promotionFixture) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.repository, "landed.txt"), []byte("another entry's change\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runPipelineGit(t, f.repository, "add", "landed.txt")
	runPipelineGit(t, f.repository, "-c", "user.name=Harness", "-c", "user.email=harness@example.invalid", "commit", "-q", "-m", "landed")
	runPipelineGit(t, f.repository, "push", "-q", f.remote, "main")
}

// assertChargedNothing checks a moved main wrote nothing to the run and handed
// nothing back, which is where a repair would be charged.
func (f *promotionFixture) assertChargedNothing() {
	f.t.Helper()
	if f.run.saveCount() != 0 || f.landing().Handback != nil {
		f.t.Fatal("the moved main wrote to the run or handed the entry back, which is where a repair would be charged")
	}
}

// A candidate whose pull request is waiting on GitHub when a person merges
// something else to main is withdrawn by the next pass: returned to draft with
// merging when ready off, set aside naming the new main, and built again on it.
func TestAPassWithdrawsACandidateOnGitHubThatAPersonsMergeMovedMainOff(t *testing.T) {
	t.Parallel()

	f, d, _ := newDraftFixture(t)
	withdrawer := &withdrawingForge{forge: f.forge.Forge}
	f.promoter.Withdrawer = withdrawer
	first := f.verify()
	if waiting, err := f.promote(); err != nil || !waiting.NotMergeable {
		t.Fatalf("Promote() = %#v, %v; want the candidate's pull request waiting on GitHub's checks", waiting, err)
	}
	// A pass with main unmoved leaves the candidate alone.
	if pass := f.passAt(0); pass.Outcome != runstate.MergeQueuePassWaiting || d.returned != 0 || withdrawer.count() != 0 {
		t.Fatalf("Pass() = %#v, returned to draft %d, merging when ready turned off %d; want the candidate left waiting", pass, d.returned, withdrawer.count())
	}

	// A person marks the request ready by hand and merges another pull request.
	d.setReady()
	pushUnrelatedCommit(t, f.remote)
	moved := gitLine(t, f.remote, "rev-parse", "main")

	pass := f.passAt(0)
	if !strings.Contains(pass.Says, "has moved to "+shortCommit(moved)) {
		t.Fatalf("Pass() says %q, want it naming the main it moved to", pass.Says)
	}
	if !d.draft || d.returned == 0 || withdrawer.count() == 0 {
		t.Fatalf("draft = %v, returned %d, merging when ready turned off %d; want the request a draft again with merging when ready off", d.draft, d.returned, withdrawer.count())
	}
	if len(d.pushedAtReturn) == 0 || d.pushedAtReturn[0] != first.Candidate {
		t.Fatalf("the branch held %v when returned to draft, want the first candidate before anything new was pushed", d.pushedAtReturn)
	}
	attempt := f.landing().Attempts[0]
	if attempt.SetAside == nil || !attempt.SetAside.Drift || !strings.Contains(attempt.SetAside.Reason, moved) {
		t.Fatalf("attempt 1 set aside = %#v, want it set aside as drift naming %s", attempt.SetAside, moved)
	}
	generations := f.generations()
	if invalidated := generations[0].Invalidated; invalidated == nil || invalidated.ObservedTarget != moved {
		t.Fatalf("generation 1 invalidation = %#v, want it naming the main it moved to (%s)", invalidated, moved)
	}
	if len(generations) < 2 || generations[1].TargetBase != moved {
		t.Fatalf("generations = %d, want a second built on the moved main %s", len(generations), moved)
	}
	if len(f.forge.MergeRequests()) != 0 {
		t.Fatalf("merges = %#v, want none asked for", f.forge.MergeRequests())
	}
	f.assertChargedNothing()
}

// A person merging by hand while a candidate is out for GitHub's checks, where
// GitHub then will not turn off merging when ready on the candidate for a
// reason the harness does not know, does not stop the queue: the pass ends
// waiting with GitHub's words, nothing about the withdrawal is written, and the
// next pass asks again and withdraws the candidate once GitHub answers.
func TestARefusedAutoMergeWithdrawalAfterAHandMergeWaitsForTheNextPass(t *testing.T) {
	t.Parallel()

	f, d, _ := newDraftFixture(t)
	const words = "GraphQL: Something new went wrong (disablePullRequestAutoMerge)"
	var mu sync.Mutex
	refuse := true
	withdrawer := &withdrawingForge{forge: f.forge.Forge, answer: func(int) error {
		mu.Lock()
		defer mu.Unlock()
		if refuse {
			return errors.New("withdraw the queued merge of pull request 1 failed: exit code 1: " + words)
		}
		return nil
	}}
	f.promoter.Withdrawer = withdrawer
	f.verify()
	if waiting, err := f.promote(); err != nil || !waiting.NotMergeable {
		t.Fatalf("Promote() = %#v, %v; want the candidate's pull request waiting on GitHub's checks", waiting, err)
	}

	pushUnrelatedCommit(t, f.remote)
	moved := gitLine(t, f.remote, "rev-parse", "main")

	pass := f.passAt(0)
	if pass.Outcome != runstate.MergeQueuePassWaiting {
		t.Fatalf("Pass() outcome = %q (%s), want the pass waiting rather than stopped", pass.Outcome, pass.Says)
	}
	if !strings.Contains(pass.Says, words) || !strings.Contains(pass.Says, "the next pass asks GitHub again") {
		t.Fatalf("Pass() says %q, want GitHub's words and that the next pass asks again", pass.Says)
	}
	if withdrawer.count() == 0 {
		t.Fatal("merging when ready was never asked to be turned off")
	}
	if attempt := f.landing().Attempts[0]; attempt.SetAside != nil {
		t.Fatalf("attempt 1 set aside = %#v, want it left standing for the next pass to withdraw", attempt.SetAside)
	}
	if invalidated := f.generations()[0].Invalidated; invalidated != nil {
		t.Fatalf("generation 1 invalidated = %#v, want nothing written while the withdrawal is refused", invalidated)
	}

	mu.Lock()
	refuse = false
	mu.Unlock()
	pass = f.passAt(0)
	if !strings.Contains(pass.Says, "has moved to "+shortCommit(moved)) {
		t.Fatalf("Pass() says %q, want the candidate withdrawn naming %s", pass.Says, moved)
	}
	if attempt := f.landing().Attempts[0]; attempt.SetAside == nil || !attempt.SetAside.Drift {
		t.Fatalf("attempt 1 set aside = %#v, want it set aside as drift once GitHub answered", attempt.SetAside)
	}
	if !d.draft {
		t.Fatal("the candidate's pull request is not a draft")
	}
	if len(f.forge.MergeRequests()) != 0 {
		t.Fatalf("merges = %#v, want none asked for", f.forge.MergeRequests())
	}
	f.assertChargedNothing()
}

// recordForgePush writes down that the worker pushed the entry's newest
// candidate to GitHub for its checks, on pull request 1.
func (f *promotionFixture) recordForgePush() runstate.MergeQueueGeneration {
	f.t.Helper()
	generations := f.generations()
	generation := generations[len(generations)-1]
	generation.ForgePush = &runstate.MergeQueueForgePush{Binding: generation.Binding(), Branch: runstate.MergeQueueCandidateBranch(f.entry.EntryID),
		Commit: generation.Candidate, PushedAt: time.Now().UTC(), PullRequest: 1}
	worker, held, err := f.queue.LeaseWorker(context.Background(), queueKey)
	if err != nil || !held {
		f.t.Fatalf("LeaseWorker() = %t, %v", held, err)
	}
	defer func() { _ = worker.Release() }()
	if err := f.queue.RecordGeneration(worker, queueKey, generation); err != nil {
		f.t.Fatalf("record the worker's push: %v", err)
	}
	return generation
}

// A candidate the worker pushed for GitHub's checks, with no landing attempt
// yet, is withdrawn the same way whichever merge moved main: a person's on
// GitHub, or the harness's own landing of another entry.
func TestACandidatePushedForGitHubsChecksIsWithdrawnWhenMainMovesByAnyMerge(t *testing.T) {
	t.Parallel()

	for name, move := range map[string]func(*testing.T, *promotionFixture){
		"a person's merge on GitHub": func(t *testing.T, f *promotionFixture) { pushUnrelatedCommit(t, f.remote) },
		"the harness's own landing":  landOnMain,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, d, _ := newDraftFixture(t)
			withdrawer := &withdrawingForge{forge: f.forge.Forge}
			f.forge.Number = 1
			f.promoter.Withdrawer = withdrawer
			f.verify()
			pushed := f.recordForgePush()

			said, err := f.promoter.withdrawMovedCandidates(context.Background(), queueKey)
			if err != nil || len(said) != 0 || d.returned != 0 {
				t.Fatalf("withdrawMovedCandidates() on an unmoved main = %v, %v, returned %d; want nothing done", said, err, d.returned)
			}

			move(t, f)
			moved := gitLine(t, f.remote, "rev-parse", "main")
			said, err = f.promoter.withdrawMovedCandidates(context.Background(), queueKey)
			if err != nil || len(said) != 1 || !strings.Contains(said[0], "has moved to "+shortCommit(moved)) {
				t.Fatalf("withdrawMovedCandidates() = %v, %v; want the candidate withdrawn naming %s", said, err, moved)
			}
			if d.returned != 1 || !d.draft || withdrawer.count() != 1 {
				t.Fatalf("returned to draft %d, draft = %v, merging when ready turned off %d; want each once", d.returned, d.draft, withdrawer.count())
			}
			generation := f.generations()[pushed.Number-1]
			if generation.Invalidated == nil || generation.Invalidated.Reason != runstate.MergeQueueTargetMoved || generation.Invalidated.ObservedTarget != moved {
				t.Fatalf("invalidation = %#v, want the moved main %s named", generation.Invalidated, moved)
			}
			if local := f.local("main"); local != moved {
				t.Fatalf("local main at %s, want it brought onto GitHub's %s so the candidate is built again there", local, moved)
			}
			if len(f.landing().Attempts) != 0 {
				t.Fatal("a landing attempt was begun")
			}
			f.assertChargedNothing()

			// The next look finds nothing more to withdraw, and the worker builds the
			// entry again on main as it stands.
			if said, err := f.promoter.withdrawMovedCandidates(context.Background(), queueKey); err != nil || len(said) != 0 {
				t.Fatalf("withdrawMovedCandidates() again = %v, %v; want nothing left", said, err)
			}
			if rebuilt := f.verify(); rebuilt.TargetBase != moved {
				t.Fatalf("rebuilt on %s, want the moved main %s", rebuilt.TargetBase, moved)
			}
		})
	}
}

// A candidate whose own pull request GitHub reports merged is its landing, and
// is left for the queue to record, not withdrawn.
func TestACandidateWhosePullRequestWasMergedIsNotWithdrawnAsAMovedMain(t *testing.T) {
	t.Parallel()

	f, d, _ := newDraftFixture(t)
	f.forge.Number = 1
	f.promoter.Withdrawer = &withdrawingForge{forge: f.forge.Forge}
	f.verify()
	pushed := f.recordForgePush()
	gitLine(t, f.repository, "push", f.remote, pushed.Candidate+":refs/heads/"+pushed.ForgePush.Branch)
	if err := d.forge.MergeIntoRemote("main", pushed.Candidate); err != nil {
		t.Fatal(err)
	}
	d.forge.Merged = true
	said, err := f.promoter.withdrawMovedCandidates(context.Background(), queueKey)
	if err != nil || len(said) != 0 || d.returned != 0 {
		t.Fatalf("withdrawMovedCandidates() = %v, %v, returned %d; want the merged candidate left alone", said, err, d.returned)
	}
	if f.generations()[pushed.Number-1].Invalidated != nil {
		t.Fatal("the merged candidate's generation was invalidated")
	}
}

// movingMergeState is main moving with a conflicting change between the
// queue's read of main and GitHub's answer about the pull request, which GitHub
// then reads as conflicting.
type movingMergeState struct {
	t      *testing.T
	remote string
}

func (m movingMergeState) MergeState(context.Context, int) (string, error) {
	pushUnrelatedCommit(m.t, m.remote)
	return "DIRTY", nil
}

// GitHub reading the candidate as conflicting because main moved, whether when
// asked before the merge or in refusing the merge itself, is a moved main: the
// candidate is built again, charged nothing, rather than stopping the queue.
func TestACandidateGitHubReadsAsConflictingBecauseMainMovedIsAMovedMain(t *testing.T) {
	t.Parallel()

	for _, during := range []string{"before the merge", "in refusing the merge"} {
		t.Run(during, func(t *testing.T) {
			t.Parallel()
			f := newDirectMergeFixture(t)
			f.verify()
			if during == "before the merge" {
				f.promoter.Mergeable = movingMergeState{t: t, remote: f.remote}
			} else {
				f.forge.OnMerge = func() {
					f.forge.OnMerge = nil
					pushUnrelatedCommit(t, f.remote)
					f.forge.MergeErr = publish.MergeRefused{Number: 1, Method: publish.MergeCommit, Status: "DIRTY", Reason: "Pull Request is not mergeable"}
				}
			}
			drifted, err := f.promote()
			if err != nil || !drifted.Drift || drifted.Landed || drifted.Unresolved != "" || drifted.Refusal != "" {
				t.Fatalf("Promote() = %#v, %v; want the conflict read as a moved main", drifted, err)
			}
			moved := gitLine(t, f.remote, "rev-parse", "main")
			if generation := f.generations()[0]; generation.Invalidated == nil || generation.Invalidated.ObservedTarget != moved {
				t.Fatalf("generation 1 invalidation = %#v, want it naming %s", generation.Invalidated, moved)
			}
			if during == "before the merge" && len(f.forge.MergeRequests()) != 0 {
				t.Fatalf("merges = %#v, want none asked for", f.forge.MergeRequests())
			}
			f.assertChargedNothing()

			f.forge.MergeErr = nil
			f.promoter.Mergeable = f.forge.Forge
			if fresh := f.verify(); fresh.TargetBase != moved {
				t.Fatalf("rebuilt on %s, want %s", fresh.TargetBase, moved)
			}
			if landed, err := f.promote(); err != nil || !landed.Landed {
				t.Fatalf("Promote() of the rebuilt candidate = %#v, %v; want it landed", landed, err)
			}
		})
	}
}

// A merge GitHub refused for a conflict while main stood still is kept as it
// is; once main is found moved off the candidate's base, the next call builds
// the candidate again instead of leaving it for somebody to retry.
func TestARefusedMergeIsTakenUpAsAMovedMainOnceMainHasMoved(t *testing.T) {
	t.Parallel()

	f := newDirectMergeFixture(t)
	f.verify()
	f.forge.MergeErr = publish.MergeRefused{Number: 1, Method: publish.MergeCommit, Status: "DIRTY", Reason: "Pull Request is not mergeable"}
	kept, err := f.promote()
	if err != nil || kept.Drift || kept.Unresolved == "" {
		t.Fatalf("Promote() with main unmoved = %#v, %v; want the refusal kept as it is", kept, err)
	}

	pushUnrelatedCommit(t, f.remote)
	moved := gitLine(t, f.remote, "rev-parse", "main")
	drifted, err := f.promote()
	if err != nil || !drifted.Drift || drifted.Unresolved != "" {
		t.Fatalf("Promote() once main moved = %#v, %v; want a moved main", drifted, err)
	}
	if generation := f.generations()[0]; generation.Invalidated == nil || generation.Invalidated.ObservedTarget != moved {
		t.Fatalf("generation 1 invalidation = %#v, want it naming %s", generation.Invalidated, moved)
	}
	f.assertChargedNothing()
}
