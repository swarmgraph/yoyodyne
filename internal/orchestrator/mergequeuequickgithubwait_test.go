package orchestrator

// The merge queue's worker waiting out GitHub being unreachable where it pushes
// a candidate for GitHub's checks (pushForForge in mergequeuequick.go): the
// push is tried again on the paced intervals the landing waits on, the pass
// ends waiting rather than stopped, the landing's own pass leaves the wait
// alone, and a push the remote refuses is not waited out. The wait is kept on
// the candidate's own record, never in the record beside the queue that the
// landing keeps.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/recovery"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// quickOutageFixture is quickFixture with a clock moved by hand.
func quickOutageFixture(t *testing.T) (*queueFixture, *queueForge, *gitHubWaitClock) {
	t.Helper()
	f, forge := quickFixture(t, func(string, string, int) publish.CheckResult { return publish.CheckPassed })
	clock := &gitHubWaitClock{now: time.Now().UTC()}
	f.worker.Pipeline.Clock = clock
	return f, forge, clock
}

// recordedGitHubWait is the wait recorded on the entry's newest candidate,
// and fails the test where the landing's record beside the queue holds one,
// because only the landing writes that.
func (f *queueFixture) recordedGitHubWait() (runstate.MergeQueueGitHubWait, bool) {
	f.t.Helper()
	if beside, found, err := f.queue.GitHubWait(queueKey); err != nil || found {
		f.t.Fatalf("GitHubWait() = %#v, %t, %v; want the landing's record left alone", beside, found, err)
	}
	generations := f.generations()
	if len(generations) == 0 {
		f.t.Fatal("no candidate is recorded")
	}
	wait := generations[len(generations)-1].ForgePushWait
	if wait == nil {
		return runstate.MergeQueueGitHubWait{}, false
	}
	return *wait, true
}

func (f *queueForge) pushTries() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tries
}

func unreachablePush(try int) error {
	if try == 1 {
		return fmt.Errorf("%w: publish ended failed with exit code 128 and no answer from the remote: fatal: unable to access: Could not resolve host: github.com",
			gitworktree.ErrRemotePushInterrupted)
	}
	return orchestratortest.ConnectionReset("git push")
}

func TestAPushForGitHubsChecksThatCannotReachGitHubIsWaitedOutAndThenCarriesOn(t *testing.T) {
	t.Parallel()

	f, forge, clock := quickOutageFixture(t)
	forge.pushFails = func(try int) error {
		if try <= 3 {
			return unreachablePush(try)
		}
		return nil
	}

	// The push beside the quick checks cannot reach GitHub: the quick checks
	// still run, the push after them cannot reach it either, and the call ends
	// waiting with the wait recorded, nothing handed back and nothing refused.
	verification, err := f.work()
	if err != nil || verification.Verified || verification.Refusal != "" || verification.GitHubWait == nil {
		t.Fatalf("Work() = %#v, %v; want it waiting for GitHub", verification, err)
	}
	if !strings.Contains(verification.Waiting, "waiting for GitHub to be reachable again") || !strings.Contains(verification.Waiting, "next try at") {
		t.Fatalf("Waiting = %q, want it to say the queue waits for GitHub and when it next tries", verification.Waiting)
	}
	wait, found := f.recordedGitHubWait()
	if !found || wait.EntryID != f.entry.EntryID || wait.Wait.Tries != 1 || !strings.Contains(wait.Wait.Step, "for GitHub's checks") {
		t.Fatalf("recorded wait = %#v (found %t), want the worker's push waiting after one try", wait, found)
	}
	if tries := forge.pushTries(); tries != 2 {
		t.Fatalf("push tries = %d, want one beside the quick checks and one after them", tries)
	}
	if ran := f.checks.ran(); len(ran) != 1 {
		t.Fatalf("checks run = %v, want the quick checks run once despite the push", ran)
	}
	if f.reviewer.calls() != 0 {
		t.Fatalf("reviews = %d, want none before the candidate reaches GitHub", f.reviewer.calls())
	}

	// A call before the next try is due asks GitHub nothing.
	if verification, err := f.work(); err != nil || verification.GitHubWait == nil || verification.GitHubWait.Wait.Tries != 1 {
		t.Fatalf("Work() before the try is due = %#v, %v; want the same wait", verification, err)
	}
	if tries := forge.pushTries(); tries != 2 {
		t.Fatalf("push tries before the next is due = %d, want still two", tries)
	}

	// Once it is due the push is tried again, and fails again: the next try
	// is put off by the paced interval for the second try.
	clock.advance(recovery.Interval(1))
	verification, err = f.work()
	if err != nil || verification.GitHubWait == nil || verification.GitHubWait.Wait.Tries != 2 {
		t.Fatalf("Work() at the second try = %#v, %v; want two tries waited", verification, err)
	}
	if got, want := verification.GitHubWait.Wait.NextTryAt, clock.Now().Add(recovery.Interval(2)); !got.Equal(want) {
		t.Fatalf("next try at %s, want %s", got, want)
	}

	// GitHub answers: the push is made, the wait goes, and the candidate is
	// reviewed and verified without its quick checks running again.
	clock.advance(recovery.Interval(2))
	verification, err = f.work()
	if err != nil || !verification.Verified || verification.GitHubWait != nil || verification.Waiting != "" {
		t.Fatalf("Work() once GitHub answers = %#v, %v; want the candidate verified", verification, err)
	}
	if _, found := f.recordedGitHubWait(); found {
		t.Fatal("the wait for GitHub is still recorded after the push was made")
	}
	if pushed := forge.pushed(); len(pushed) != 1 {
		t.Fatalf("pushes made = %v, want the candidate pushed once", pushed)
	}
	if ran := f.checks.ran(); len(ran) != 1 {
		t.Fatalf("checks run = %v, want the quick checks not run again", ran)
	}
	if f.reviewer.calls() != 1 {
		t.Fatalf("reviews = %d, want one once the candidate reached GitHub", f.reviewer.calls())
	}
}

// A push GitHub refuses for the change's own content is an answer: it is
// returned as it always was, and nothing is waited out.
func TestAPushForGitHubsChecksTheRemoteRefusesIsNotWaitedOut(t *testing.T) {
	t.Parallel()

	f, forge, _ := quickOutageFixture(t)
	forge.pushFails = func(int) error {
		return fmt.Errorf("%w: ! [rejected] candidate -> yoyodyne/merge-queue/entry (pre-receive hook declined)", gitworktree.ErrRemotePushRejected)
	}
	verification, err := f.work()
	if !errors.Is(err, gitworktree.ErrRemotePushRejected) || verification.GitHubWait != nil {
		t.Fatalf("Work() = %#v, %v; want the refusal returned and no wait", verification, err)
	}
	if _, found := f.recordedGitHubWait(); found {
		t.Fatal("a refused push was recorded as a wait for GitHub")
	}
}

// The driver ends a pass whose push for GitHub's checks could not reach GitHub
// waiting, with the wait on the pass for status, rather than stopped; the
// landing's own step, which runs first in every pass, leaves the wait alone.
func TestAQueuePassWhosePushForGitHubsChecksCannotReachGitHubEndsWaiting(t *testing.T) {
	t.Parallel()

	queued, forge, clock := quickOutageFixture(t)
	forge.pushFails = unreachablePush
	f := newPromotionFixtureOn(t, landLocally, queued)
	f.promoter.GitHubWaits = f.queue
	driver := f.driver()

	pass := driver.Pass(context.Background(), queueKey)
	if pass.Outcome != runstate.MergeQueuePassWaiting || pass.GitHubWait == nil ||
		!strings.Contains(pass.Says, "waiting for GitHub to be reachable again") {
		t.Fatalf("Pass() = %#v, want it waiting for GitHub", pass)
	}
	recorded, found, err := f.queue.LastPass(queueKey)
	if err != nil || !found || recorded.GitHubWait == nil || recorded.GitHubWait.Wait.Tries != 1 {
		t.Fatalf("LastPass() = %#v, %t, %v; want the wait for GitHub on the recorded pass", recorded, found, err)
	}

	// A pass before the next try is due asks GitHub nothing.
	if pass := driver.Pass(context.Background(), queueKey); pass.Outcome != runstate.MergeQueuePassWaiting || pass.GitHubWait == nil {
		t.Fatalf("Pass() before the try is due = %#v, want it still waiting", pass)
	}
	if tries := forge.pushTries(); tries != 2 {
		t.Fatalf("push tries = %d, want two before the next is due", tries)
	}

	// Once the try is due, the landing's step answers for an entry not yet
	// verified and leaves the candidate's wait as it was; the next pass tries
	// the push again.
	clock.advance(recovery.Interval(1))
	if _, err := f.promote(); err != nil {
		t.Fatalf("Promote() error = %v", err)
	}
	if wait, found := f.recordedGitHubWait(); !found || wait.Wait.Tries != 1 {
		t.Fatalf("recorded wait after the landing's step = %#v (found %t), want the worker's wait left as it was", wait, found)
	}
	if pass := driver.Pass(context.Background(), queueKey); pass.Outcome != runstate.MergeQueuePassWaiting || pass.GitHubWait == nil || pass.GitHubWait.Wait.Tries != 2 {
		t.Fatalf("Pass() once the try is due = %#v, want it waiting after a second try", pass)
	}
	if tries := forge.pushTries(); tries != 3 {
		t.Fatalf("push tries = %d, want three once the next was due", tries)
	}
}
