package testharness

import (
	"context"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

type KeptMergeReports struct {
	Mu   sync.Mutex
	Kept []report.Report
}

func (k *KeptMergeReports) Append(r report.Report) error {
	k.Mu.Lock()
	defer k.Mu.Unlock()
	k.Kept = append(k.Kept, r)
	return nil
}

type AnsweringConfirmer struct {
	Check gitworktree.MergeCheck
	Err   error
}

func (a AnsweringConfirmer) CheckMergeCommit(_ context.Context, merge, base, candidate string) (gitworktree.MergeCheck, error) {
	check := a.Check
	check.MergeCommit, check.RecordedBase, check.Candidate = merge, base, candidate
	return check, a.Err
}

type FakeAuditor struct {
	AnsweringConfirmer
	Landings []gitworktree.LandedPullRequest
}

func (f FakeAuditor) LandedPullRequests(context.Context, string, time.Time) ([]gitworktree.LandedPullRequest, error) {
	return f.Landings, nil
}
