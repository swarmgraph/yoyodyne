package mergequeuetests

// A landing the forge reports merged is confirmed by the remote target holding
// the merge, and a fetch of the target that fails first is tried again rather
// than read as the target not holding the candidate (confirmWith).

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
)

// unreadTargetLander fails the first fails confirmations of the remote target
// with the error unread gives, as a fetch of the target that failed does.
type unreadTargetLander struct {
	*testharness.StoppingLander
	fails  *int
	unread func() error
}

func (l unreadTargetLander) ConfirmRemoteTarget(ctx context.Context, integration gitworktree.Integration, mergeCommit string) (string, error) {
	if *l.fails > 0 {
		*l.fails--
		return "", l.unread()
	}
	return l.StoppingLander.ConfirmRemoteTarget(ctx, integration, mergeCommit)
}

func TestAForgeReportedMergeIsConfirmedAfterAFailedFirstFetchOfTheTarget(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		unread  func() error
		gitHub  bool
		waiting string
	}{
		{
			name: "a fetch that failed on this machine",
			unread: func() error {
				return fmt.Errorf("%w: main on origin was not read after 3 tries, the last: fetch main from origin failed with exit code 128: error: cannot lock ref 'refs/yoyodyne/fetched-remote-target'",
					gitworktree.ErrRemoteTargetUnread)
			},
			waiting: "could not be fetched to confirm it holds the candidate",
		},
		{
			name: "a fetch that could not reach GitHub",
			unread: func() error {
				return fmt.Errorf("%w: main on origin was not read after 3 tries, the last: %w", gitworktree.ErrRemoteTargetUnread, orchestratortest.ConnectionReset("fetch main from origin"))
			},
			gitHub:  true,
			waiting: "the merge queue is waiting for GitHub to be reachable again",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f, _, clock, generation := testharness.GitHubOutageFixture(t)
			fails := 1
			f.Promoter.Lander = unreadTargetLander{StoppingLander: f.Lander, fails: &fails, unread: tc.unread}

			first, err := f.Promote()
			if err != nil || first.Landed || first.HandedBack != nil || first.Unresolved != "" || first.Refusal != "" {
				t.Fatalf("Promote() with the first fetch of main failing = %#v, %v; want it waiting, nothing stopped or handed back", first, err)
			}
			if !strings.Contains(first.Waiting, tc.waiting) || (first.GitHubWait != nil) != tc.gitHub {
				t.Fatalf("Waiting = %q (waiting for GitHub %t); want it to say %q", first.Waiting, first.GitHubWait != nil, tc.waiting)
			}
			if !tc.gitHub && (!strings.Contains(first.Waiting, "pull request") || !strings.Contains(first.Waiting, "cannot lock ref")) {
				t.Fatalf("Waiting = %q; want it to name the pull request the forge reports merged and why the fetch failed", first.Waiting)
			}
			if landing := f.Landing(); landing.Handback != nil || landing.Completion != nil {
				t.Fatalf("landing = %#v, want the entry still in the queue", landing)
			}

			clock.Advance(time.Hour)
			landed, err := f.Promote()
			if err != nil || !landed.Landed || !landed.Completed || landed.Unresolved != "" {
				t.Fatalf("Promote() once main is fetched = %#v, %v; want the landing confirmed", landed, err)
			}
			f.AssertLandedOnce(generation)
			if merges := len(f.Forge.MergeRequests()); merges != 1 {
				t.Fatalf("the forge was asked for %d merges, want the one", merges)
			}
		})
	}
}
