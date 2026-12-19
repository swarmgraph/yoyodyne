package gitworktree

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// A fetch of the remote target that fails says nothing about whether the
// forge's merge holds the promotion. It is tried again, and the merge the
// second fetch finds is confirmed, rather than the promotion being reported as
// missing from the target.
func TestManagerConfirmRemoteTargetFetchesAgainAfterAFailedFetch(t *testing.T) {
	t.Parallel()

	repository, remote := newPublishedRepository(t)
	setup := newRemoteManager(t, repository, filepath.Join(t.TempDir(), "worktrees"), "origin")
	integration := publishAndIntegrate(t, setup, "yoyodyne-fetch-again", "feature.txt", "published\n")
	merged := mergeInRemote(t, remote, "main", integration.TargetCommit)

	runner := &failingFetchRunner{delegate: execution.OSProcessRunner{}, fail: 1, status: execution.ProcessFailed}
	manager := newConvergeManagerWith(t, repository, runner)
	confirmed, err := manager.ConfirmRemoteTarget(context.Background(), integration, merged)
	if err != nil || confirmed != merged {
		t.Fatalf("ConfirmRemoteTarget() after one failed fetch = %q, %v; want the merge %q confirmed", confirmed, err, merged)
	}
	if runner.fetches != 2 {
		t.Fatalf("fetched %d times, want the failed fetch made once more", runner.fetches)
	}
}

// A remote target another merge moved between being resolved and being
// fetched is read again at its new tip, which still holds the promotion.
func TestManagerConfirmRemoteTargetReadsAgainARemoteThatMoved(t *testing.T) {
	t.Parallel()

	repository, remote := newPublishedRepository(t)
	setup := newRemoteManager(t, repository, filepath.Join(t.TempDir(), "worktrees"), "origin")
	integration := publishAndIntegrate(t, setup, "yoyodyne-moved-while-read", "feature.txt", "published\n")
	merged := mergeInRemote(t, remote, "main", integration.TargetCommit)

	runner := &movingRemoteRunner{delegate: execution.OSProcessRunner{}, beforeFetch: []func(){func() {
		commitElsewhere(t, remote, map[string]string{"on-top.txt": "a merge landing on top\n"})
	}}}
	manager := newConvergeManagerWith(t, repository, runner)
	confirmed, err := manager.ConfirmRemoteTarget(context.Background(), integration, merged)
	if err != nil || confirmed != merged {
		t.Fatalf("ConfirmRemoteTarget() with main moving while read = %q, %v; want the merge %q confirmed", confirmed, err, merged)
	}
	if runner.fetches != 2 {
		t.Fatalf("fetched %d times, want the moved remote read once more", runner.fetches)
	}
}

// A fetch that fails every time, or is cut short every time, is reported as a
// target that could not be read, saying which, and never as a target that does
// not hold the promotion.
func TestManagerConfirmRemoteTargetSaysTheTargetWasNotReadWhenEveryFetchFails(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		status execution.ProcessStatus
		says   string
	}{
		{name: "failed", status: execution.ProcessFailed, says: "fetch main from origin failed with exit code 128"},
		{name: "cut short", status: execution.ProcessTimedOut, says: "fetch main from origin was cut short (timed_out)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repository, remote := newPublishedRepository(t)
			setup := newRemoteManager(t, repository, filepath.Join(t.TempDir(), "worktrees"), "origin")
			integration := publishAndIntegrate(t, setup, "yoyodyne-never-read", "feature.txt", "published\n")
			merged := mergeInRemote(t, remote, "main", integration.TargetCommit)

			runner := &failingFetchRunner{delegate: execution.OSProcessRunner{}, fail: confirmReads, status: tc.status}
			manager := newConvergeManagerWith(t, repository, runner)
			_, err := manager.ConfirmRemoteTarget(context.Background(), integration, merged)
			if !errors.Is(err, ErrRemoteTargetUnread) || errors.Is(err, ErrRemoteTargetMismatch) {
				t.Fatalf("ConfirmRemoteTarget() with every fetch %s error = %v; want ErrRemoteTargetUnread and not a mismatch", tc.name, err)
			}
			if !strings.Contains(err.Error(), tc.says) {
				t.Fatalf("ConfirmRemoteTarget() error = %v; want it to say %q", err, tc.says)
			}
			if runner.fetches != confirmReads {
				t.Fatalf("fetched %d times, want %d", runner.fetches, confirmReads)
			}
		})
	}
}

// failingFetchRunner ends the first fail fetches it is given with status
// without running them, and runs everything else.
type failingFetchRunner struct {
	delegate execution.ProcessRunner
	fail     int
	status   execution.ProcessStatus
	fetches  int
}

func (r *failingFetchRunner) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	if hasArgument(command.Args, "fetch") {
		r.fetches++
		if r.fetches <= r.fail {
			exit := 128
			if r.status != execution.ProcessFailed {
				exit = -1
			}
			return execution.ProcessResult{Status: r.status, ExitCode: exit, Stderr: "fatal: unable to access the remote"}, nil
		}
	}
	return r.delegate.Run(ctx, command, observer)
}
