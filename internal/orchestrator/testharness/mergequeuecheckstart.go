package testharness

import (
	"context"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// PassAhead runs a pass with every clock read as now plus ahead, and the limit
// on a held merge's wait set to an hour.
func (f *PromotionFixture) PassAhead(ahead time.Duration) runstate.MergeQueuePass {
	f.T.Helper()
	f.Worker.Pipeline.Config.Triage.StuckMergeAge = config.Duration(time.Hour)
	f.Worker.Pipeline.Clock = AheadClock{By: ahead}
	driver := f.Driver()
	driver.Now = func() time.Time { return time.Now().Add(ahead) }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return driver.Pass(ctx, QueueKey)
}

// WithdrawAndPass withdraws the entry's queued merge with the reason given and
// runs a pass, which hands the change back or sets it aside.
func (f *PromotionFixture) WithdrawAndPass(entryID, why string) {
	f.T.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if withdrawn, err := f.Promoter.Withdraw(ctx, QueueKey, entryID, why); err != nil || !withdrawn.Withdrawn {
		f.T.Fatalf("Withdraw() = %#v, %v; want the merge withdrawn", withdrawn, err)
	}
	f.PassNow()
}

// AdmitAgain admits the same run's change at head behind its earlier entry,
// verifies it, and has the forge queue its merge.
func (f *PromotionFixture) AdmitAgain(head string) runstate.MergeQueueEntry {
	f.T.Helper()
	again, _, err := f.Queue.Admit(context.Background(), runstate.MergeQueueAdmission{
		Key: QueueKey, WorkItemID: f.Entry.WorkItemID, WorkItemTitle: f.Entry.WorkItemTitle, RunID: f.Entry.RunID,
		ApprovedHead: head, IntegrationPolicy: f.Entry.IntegrationPolicy, Mode: f.Entry.Mode, ModeEvidence: f.Entry.ModeEvidence,
	})
	if err != nil || again.Supersedes != f.Entry.EntryID {
		f.T.Fatalf("Admit() = %#v, %v; want the change admitted again after its first entry", again, err)
	}
	f.Entry = again
	f.Verify()
	if waiting, err := f.Promote(); err != nil || waiting.Waiting == "" {
		f.T.Fatalf("Promote() = %#v, %v; want the merge queued with the forge again", waiting, err)
	}
	return again
}

// AskingForge records each request to run a check again.
type AskingForge struct {
	Mu    sync.Mutex
	Asked []string
}

func (a *AskingForge) AskChecksAgain(_ context.Context, commit string, checkRun int64) (string, error) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.Asked = append(a.Asked, commit)
	return "asked GitHub to run workflow run 9 (ci) again", nil
}

func (a *AskingForge) Count() int {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	return len(a.Asked)
}

func CurrentCandidate(f *PromotionFixture) string {
	attempt, _ := f.Landing().Current()
	return attempt.Candidate
}
