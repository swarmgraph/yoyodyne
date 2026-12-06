package orchestrator

// The merge queue reading the GitHub command line tool's login check
// (MergeQueueLoginAnswers, queuePromotion.path): a check that failed without
// saying the tool is not logged in is waited out as GitHub not being reached,
// with nobody asked to log in, and only the tool answering that it is not
// logged in on two passes in a row stops the queue and asks for a login.

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// loginAnswer is one answer the login check gives.
type loginAnswer struct {
	availability publish.Availability
	err          error
}

// loginForge is the fixture's forge with its login check answering from a
// list, in order, and logged in once the list is spent.
type loginForge struct {
	*stoppingForge
	mu      sync.Mutex
	answers []loginAnswer
}

func (f *loginForge) Availability(context.Context) (publish.Availability, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.answers) == 0 {
		return publish.Availability{Installed: true, Authenticated: true}, nil
	}
	answer := f.answers[0]
	f.answers = f.answers[1:]
	return answer.availability, answer.err
}

// loginFixture is a protected target landing through a pull request, with a
// verified candidate waiting at the head of the queue, the login check
// answering as answers say, and a driver that remembers between passes.
func loginFixture(t *testing.T, answers ...loginAnswer) (*promotionFixture, MergeQueueDriver, *gitHubWaitClock, runstate.MergeQueueGeneration) {
	t.Helper()
	f := newPromotionFixture(t, landProtected)
	generation := f.verify()
	clock := &gitHubWaitClock{now: time.Now().UTC()}
	f.promoter.Pipeline.Clock = clock
	f.promoter.Pipeline.Publisher = &loginForge{stoppingForge: f.forge, answers: answers}
	f.promoter.GitHubWaits = f.queue
	driver := MergeQueueDriver{Worker: f.worker, Promoter: f.promoter, Queues: f.queue, Logins: &MergeQueueLoginAnswers{}}
	return f, driver, clock, generation
}

// notLoggedInAnswer is gh answering that it has no login.
var notLoggedInAnswer = loginAnswer{availability: publish.Availability{
	Installed: true, NotLoggedIn: "You are not logged into any GitHub hosts. To log in, run: gh auth login",
}}

// askedToLogIn reports a pass that tells somebody to log in, in the harness's
// own words rather than gh's.
func askedToLogIn(pass runstate.MergeQueuePass) bool {
	return strings.Contains(pass.Says, "before handing published work to Yoyodyne") || pass.PersonOnly != ""
}

// A login check that failed without saying the tool is not logged in — here
// gh timing out reaching GitHub — ends the pass waiting for GitHub, with the
// check's own words and no stop and no request to log in, and the next pass
// lands the change once the check answers.
func TestAQueueLoginCheckThatFailsOnceIsWaitedOutAndTheNextPassLands(t *testing.T) {
	t.Parallel()

	unanswered := fmt.Errorf("%w: `gh auth status` ended with exit code 1 without saying the tool is not logged in: github.com X Timeout trying to log in to github.com account octo (keyring)", publish.ErrLoginUnanswered)
	f, driver, clock, generation := loginFixture(t, loginAnswer{availability: publish.Availability{Installed: true}, err: unanswered})

	first := driver.Pass(context.Background(), queueKey)
	if first.Outcome != runstate.MergeQueuePassWaiting || first.GitHubWait == nil || askedToLogIn(first) {
		t.Fatalf("first Pass() = %#v, want it waiting for GitHub, asking nobody to log in", first)
	}
	if !strings.Contains(first.GitHubWait.Wait.Step, "checking that the GitHub command line tool is logged in") ||
		!strings.Contains(first.GitHubWait.Wait.Failure, "Timeout trying to log in to github.com") {
		t.Fatalf("wait = %#v, want it to name the login check and carry what gh said", first.GitHubWait.Wait)
	}
	if landing := f.landing(); landing.Handback != nil || landing.Completion != nil {
		t.Fatalf("landing = %#v, want the entry still in the queue", landing)
	}

	clock.advance(time.Hour)
	second := driver.Pass(context.Background(), queueKey)
	if second.Outcome == runstate.MergeQueuePassStopped || askedToLogIn(second) {
		t.Fatalf("second Pass() = %#v, want it to go on with nobody asked to log in", second)
	}
	f.assertLandedOnce(generation)
}

// gh answering that it is not logged in once is asked again on the next pass,
// and only the same answer on that pass stops the queue and asks for a login,
// as a credential only a person can give.
func TestTheQueueStopsForALoginOnlyWhenGitHubSaysNotLoggedInTwiceInARow(t *testing.T) {
	t.Parallel()

	f, driver, _, _ := loginFixture(t, notLoggedInAnswer, notLoggedInAnswer)

	first := driver.Pass(context.Background(), queueKey)
	if first.Outcome != runstate.MergeQueuePassWaiting || askedToLogIn(first) ||
		!strings.Contains(first.Says, "answered that it is not logged in") || !strings.Contains(first.Says, "asks again on its next pass") ||
		!strings.Contains(first.Says, "You are not logged into any GitHub hosts") {
		t.Fatalf("first Pass() = %#v, want it waiting to ask again, quoting gh, asking nobody to log in", first)
	}

	second := driver.Pass(context.Background(), queueKey)
	if second.Outcome != runstate.MergeQueuePassStopped || !strings.Contains(second.Says, "run `gh auth login` before handing published work to Yoyodyne") ||
		second.PersonOnly != ownership.PersonCredential {
		t.Fatalf("second Pass() = %#v, want it stopped asking the operator to log in", second)
	}
	if landing := f.landing(); landing.Handback != nil || landing.Completion != nil {
		t.Fatalf("landing = %#v, want the entry still in the queue", landing)
	}
}

// A not-logged-in answer followed by a pass that finds the tool logged in is
// not two in a row: the queue never stops and lands the change.
func TestOneNotLoggedInAnswerFollowedByALoginLandsWithoutAStop(t *testing.T) {
	t.Parallel()

	f, driver, _, generation := loginFixture(t, notLoggedInAnswer)

	if first := driver.Pass(context.Background(), queueKey); first.Outcome != runstate.MergeQueuePassWaiting || askedToLogIn(first) {
		t.Fatalf("first Pass() = %#v, want it waiting to ask again", first)
	}
	if second := driver.Pass(context.Background(), queueKey); second.Outcome == runstate.MergeQueuePassStopped || askedToLogIn(second) {
		t.Fatalf("second Pass() = %#v, want it to land with nobody asked to log in", second)
	}
	f.assertLandedOnce(generation)
}
