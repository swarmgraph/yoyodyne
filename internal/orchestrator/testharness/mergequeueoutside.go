package testharness

import (
	"context"
	"strings"
	"sync"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// HandActedForge answers what became of a pull request a person acted on; it
// is asked nothing else.
type HandActedForge struct {
	orchestrator.PullRequests
	Mu     sync.Mutex
	Answer publish.PullRequest
	Err    error
	Asked  []string
}

func (f *HandActedForge) State(_ context.Context, head string) (publish.PullRequest, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Asked = append(f.Asked, head)
	return f.Answer, f.Err
}

// PublishedBy gives the admitted run the pull request a person then acts on,
// and the promoter a forge that answers about it.
func (f *PromotionFixture) PublishedBy(answer publish.PullRequest) *HandActedForge {
	f.T.Helper()
	f.Run.AdmittedRun.State.Branch = "change"
	f.Run.AdmittedRun.State.PullRequest = &runstate.PullRequest{Branch: "change", Number: 1759, URL: "https://forge.example/pull/1759", HeadCommit: f.Head}
	forge := &HandActedForge{Answer: answer}
	pipeline := *f.Promoter.Pipeline
	pipeline.Publisher = forge
	f.Promoter.Pipeline = &pipeline
	return forge
}

// AssertBuiltNothing checks no candidate was built, checked, or reviewed.
func (f *PromotionFixture) AssertBuiltNothing() {
	f.T.Helper()
	if generations := f.Generations(); len(generations) != 0 {
		f.T.Fatalf("%d candidates were built, want none for a change that left the queue before its turn", len(generations))
	}
	if f.Checks.Count != 0 || len(f.Reviewer.Requests) != 0 {
		f.T.Fatalf("checks ran %d times and the reviewer was asked %d times, want neither", f.Checks.Count, len(f.Reviewer.Requests))
	}
}

func (f *PromotionFixture) AssertLandedOutside(carrying string) {
	f.T.Helper()
	handback := f.Landing().Handback
	if handback == nil || handback.Continuation != runstate.MergeQueueLandedOutside || handback.TargetBase != carrying || handback.HandedBackAt == nil {
		f.T.Fatalf("handback = %#v, want the entry landed outside the queue at %s and recorded", handback, carrying)
	}
	if saved := f.Run.LatestSaved(); saved.Integration == nil || saved.Integration.TargetCommit != carrying {
		f.T.Fatalf("run integration = %#v, want the landing at %s recorded on the run", saved.Integration, carrying)
	}
	if !f.Tracker.Closed || !strings.Contains(f.Tracker.Notes, "outside the merge queue") {
		f.T.Fatalf("work item closed %v with notes %q, want it closed and told the change landed outside the queue", f.Tracker.Closed, f.Tracker.Notes)
	}
	if pending := f.Pending(); len(pending) != 0 {
		f.T.Fatalf("Pending() = %v, want nothing left in the queue", pending)
	}
	f.AssertBuiltNothing()
}

// AssertStopsRepeat runs three passes and checks each stopped on the entry with
// the same words and recorded want, which is what status reads a repeated stop
// and its owner from.
func (f *PromotionFixture) AssertStopsRepeat(want ownership.PersonOnlyReason) {
	f.T.Helper()
	var first runstate.MergeQueuePass
	for pass := range 3 {
		stopped := f.Pass(QueueKey)
		if stopped.Outcome != runstate.MergeQueuePassStopped || stopped.EntryID != f.Entry.EntryID || stopped.PersonOnly != want {
			f.T.Fatalf("Pass() = %#v, want it stopped on the entry recording %q", stopped, want)
		}
		if pass == 0 {
			first = stopped
		} else if stopped.Says != first.Says {
			f.T.Fatalf("pass %d says %q, want the same stop as before: %q", pass+1, stopped.Says, first.Says)
		}
	}
}
