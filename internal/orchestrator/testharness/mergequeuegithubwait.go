package testharness

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func (f *PromotionFixture) GitHubWait() (runstate.MergeQueueGitHubWait, bool) {
	f.T.Helper()
	wait, found, err := f.Queue.GitHubWait(QueueKey)
	if err != nil {
		f.T.Fatalf("GitHubWait() error = %v", err)
	}
	return wait, found
}

// AssertWaitingForGitHub promotes and checks the promotion ended waiting for GitHub after
// tries failed tries, with nothing handed back, refused or left unresolved,
// and the wait recorded beside the queue.
func (f *PromotionFixture) AssertWaitingForGitHub(tries int) runstate.MergeQueueGitHubWait {
	f.T.Helper()
	promoted, err := f.Promote()
	if err != nil || promoted.GitHubWait == nil || promoted.HandedBack != nil || promoted.Refusal != "" || promoted.Unresolved != "" || promoted.Landed {
		f.T.Fatalf("Promote() = %#v, %v; want it waiting for GitHub with nothing handed back or refused", promoted, err)
	}
	if !strings.Contains(promoted.Waiting, "the merge queue is waiting for GitHub to be reachable again") || !strings.Contains(promoted.Waiting, "next try at") {
		f.T.Fatalf("Waiting = %q, want it to say the queue waits for GitHub and when it next tries", promoted.Waiting)
	}
	wait, found := f.GitHubWait()
	if !found || wait.EntryID != f.Entry.EntryID || wait.Wait.Tries != tries || !reflect.DeepEqual(*promoted.GitHubWait, wait) {
		f.T.Fatalf("recorded wait = %#v (found %t), outcome's = %#v; want %d tries for entry %s", wait, found, promoted.GitHubWait, tries, f.Entry.EntryID)
	}
	if landing := f.Landing(); landing.Handback != nil || landing.Completion != nil {
		f.T.Fatalf("landing = %#v, want the entry still in the queue", landing)
	}
	return wait
}

// GitHubWaitClock is a clock a test moves by hand.
type GitHubWaitClock struct {
	Mu sync.Mutex
	At time.Time
}

func (c *GitHubWaitClock) Now() time.Time {
	c.Mu.Lock()
	defer c.Mu.Unlock()
	return c.At
}

func (c *GitHubWaitClock) Advance(by time.Duration) {
	c.Mu.Lock()
	defer c.Mu.Unlock()
	c.At = c.At.Add(by)
}

// GitHubOutage is which of the queue's GitHub steps fail as unreachable, and
// how many more times each will.
type GitHubOutage struct {
	Mu    sync.Mutex
	Left  map[string]int
	Calls map[string]int
}

func NewGitHubOutage() *GitHubOutage {
	return &GitHubOutage{Left: map[string]int{}, Calls: map[string]int{}}
}

// Fails reports the error a step meets on this call, or nil where GitHub
// answers it.
func (o *GitHubOutage) Fails(step string, unreachable func() error) error {
	o.Mu.Lock()
	defer o.Mu.Unlock()
	o.Calls[step]++
	if o.Left[step] > 0 {
		o.Left[step]--
		return unreachable()
	}
	return nil
}

func (o *GitHubOutage) Set(step string, failures int) {
	o.Mu.Lock()
	defer o.Mu.Unlock()
	o.Left[step] = failures
}

func (o *GitHubOutage) Count(step string) int {
	o.Mu.Lock()
	defer o.Mu.Unlock()
	return o.Calls[step]
}

func ConnectionReset(step string) func() error {
	return func() error { return orchestratortest.ConnectionReset(step) }
}

// OutageForge is the fixture's forge with GitHub unreachable for the steps the
// outage names.
type OutageForge struct {
	*StoppingForge
	Outage *GitHubOutage
}

func (f OutageForge) Ensure(ctx context.Context, request publish.Request) (publish.PullRequest, error) {
	if err := f.Outage.Fails("open", ConnectionReset("open pull request")); err != nil {
		return publish.PullRequest{}, err
	}
	return f.StoppingForge.Ensure(ctx, request)
}

func (f OutageForge) Merge(ctx context.Context, request publish.MergeRequest) (publish.MergeResult, error) {
	if err := f.Outage.Fails("merge", ConnectionReset("merge pull request")); err != nil {
		return publish.MergeResult{}, err
	}
	return f.StoppingForge.Merge(ctx, request)
}

func (f OutageForge) State(ctx context.Context, head string) (publish.PullRequest, error) {
	if err := f.Outage.Fails("state", ConnectionReset("read pull request")); err != nil {
		return publish.PullRequest{}, err
	}
	return f.StoppingForge.State(ctx, head)
}

// OutageLander is the fixture's lander with GitHub unreachable for the steps
// the outage names.
type OutageLander struct {
	*StoppingLander
	Outage *GitHubOutage
}

func (l OutageLander) QueueCandidateBranchCommit(ctx context.Context, branch string) (string, bool, error) {
	if err := l.Outage.Fails("branch", ConnectionReset("ls-remote "+branch)); err != nil {
		return "", false, err
	}
	return l.StoppingLander.QueueCandidateBranchCommit(ctx, branch)
}

func (l OutageLander) PublishQueueCandidate(ctx context.Context, branch, candidate, expected string) error {
	unanswered := func() error {
		return fmt.Errorf("%w: publish %s on %s over %q ended failed with exit code 128 and no answer from the remote: fatal: unable to access: Could not resolve host: github.com",
			gitworktree.ErrRemotePushInterrupted, candidate, branch, expected)
	}
	if err := l.Outage.Fails("push", unanswered); err != nil {
		return err
	}
	return l.StoppingLander.PublishQueueCandidate(ctx, branch, candidate, expected)
}

func (l OutageLander) VerifyRemoteTarget(ctx context.Context, integration gitworktree.Integration) error {
	if err := l.Outage.Fails("verify", ConnectionReset("fetch origin")); err != nil {
		return err
	}
	return l.StoppingLander.VerifyRemoteTarget(ctx, integration)
}

func (l OutageLander) ConfirmRemoteTarget(ctx context.Context, integration gitworktree.Integration, mergeCommit string) (string, error) {
	if err := l.Outage.Fails("confirm", ConnectionReset("fetch origin")); err != nil {
		return "", err
	}
	return l.StoppingLander.ConfirmRemoteTarget(ctx, integration, mergeCommit)
}

// GitHubOutageFixture is a protected target landing through a pull request,
// with the queue's wait kept in the real store, a clock moved by hand, and
// GitHub unreachable wherever the outage says.
func GitHubOutageFixture(t *testing.T) (*PromotionFixture, *GitHubOutage, *GitHubWaitClock, runstate.MergeQueueGeneration) {
	t.Helper()
	f := NewPromotionFixture(t, LandProtected)
	generation := f.Verify()
	outage := NewGitHubOutage()
	clock := &GitHubWaitClock{At: time.Now().UTC()}
	f.Promoter.Pipeline.Clock = clock
	f.Promoter.Pipeline.Publisher = OutageForge{StoppingForge: f.Forge, Outage: outage}
	f.Promoter.Lander = OutageLander{StoppingLander: f.Lander, Outage: outage}
	f.Promoter.GitHubWaits = f.Queue
	return f, outage, clock, generation
}
