package testharness

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/publish"
)

// QueueForge is the forge a queue candidate is pushed to and read from. answer
// gives each required check's result on a commit, told how many reads came
// before.
type QueueForge struct {
	Mu       sync.Mutex
	Answer   func(commit, name string, read int) publish.CheckResult
	Reads    int
	Pushes   []string
	Ensured  []publish.Request
	ReadsFor []string
	// Output is what CheckOutput gives for a check's log, and empty where nil.
	Output func(publish.RequiredCheck) (publish.CheckOutput, error)
	// Started is when the forge says a check began running, and zero for every
	// check where nil.
	Started func(commit, name string) time.Time
}

func (f *QueueForge) PushBranch(context.Context, publish.PushRequest) error { return nil }

func (f *QueueForge) EnsureDraft(context.Context, publish.Request) (publish.PullRequest, error) {
	return publish.PullRequest{}, errors.New("a queue candidate is never opened as a draft")
}

func (f *QueueForge) RequiredChecks(_ context.Context, commit string, required []string) (publish.RequiredCheckReading, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	read := f.Reads
	f.Reads++
	f.ReadsFor = append(f.ReadsFor, commit)
	reading := publish.RequiredCheckReading{Commit: commit}
	for _, name := range required {
		check := publish.RequiredCheck{Name: name, Result: f.Answer(commit, name, read), Commit: commit}
		if f.Started != nil {
			check.StartedAt = f.Started(commit, name)
		}
		reading.Checks = append(reading.Checks, check)
	}
	return reading, nil
}

func (f *QueueForge) CheckOutput(_ context.Context, check publish.RequiredCheck) (publish.CheckOutput, error) {
	if f.Output != nil {
		return f.Output(check)
	}
	return publish.CheckOutput{}, nil
}

func (f *QueueForge) WorkflowDigest(context.Context, string) (string, error) {
	return "sha256:workflows-v1", nil
}

func (f *QueueForge) Availability(context.Context) (publish.Availability, error) {
	return publish.Availability{}, nil
}

func (f *QueueForge) Ensure(_ context.Context, request publish.Request) (publish.PullRequest, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Ensured = append(f.Ensured, request)
	return publish.PullRequest{Number: 41, URL: "https://forge.example/pull/41", State: "OPEN"}, nil
}

func (f *QueueForge) Merge(context.Context, publish.MergeRequest) (publish.MergeResult, error) {
	return publish.MergeResult{}, errors.New("the worker never merges")
}

func (f *QueueForge) State(context.Context, string) (publish.PullRequest, error) {
	return publish.PullRequest{}, nil
}

func (f *QueueForge) Protection(context.Context, string) (publish.BranchProtection, error) {
	return publish.BranchProtection{Protected: true}, nil
}

func (f *QueueForge) QueueCandidateBranchCommit(context.Context, string) (string, bool, error) {
	return "", false, nil
}

func (f *QueueForge) PublishQueueCandidate(_ context.Context, branch, candidate, _ string) error {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Pushes = append(f.Pushes, branch+"@"+candidate)
	return nil
}

func (f *QueueForge) Pushed() []string {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.Pushes)
}

// QuickFixture is the queue fixture with checks on CI on: its first check is
// the quick local check, and the forge requires "test" and "race".
func QuickFixture(t *testing.T, answer func(commit, name string, read int) publish.CheckResult) (*QueueFixture, *QueueForge) {
	t.Helper()
	f := NewQueueFixture(t)
	forge := &QueueForge{Answer: answer}
	p := f.Worker.Pipeline
	p.CIForge, p.Publisher = forge, forge
	p.Config.Approvals.Publishing = domain.ApprovalAutomatic
	p.Config.Execution.CIChecks.Enabled = true
	p.Config.Execution.CIChecks.Local = []string{QueueChecks[0]}
	p.Config.Execution.CIChecks.Required = []string{"test", "race"}
	f.Worker.Publish = forge
	f.Worker.ForgePoll = 10 * time.Millisecond
	return f, forge
}
