package supervise

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func moveRecord(build, deployed string, children ...runstate.SupervisedChild) runstate.Supervision {
	return runstate.Supervision{Build: build, Deployed: deployed, Children: children}
}

func TestUpdateStandingSaysWhereTheMoveOntoTheNewestBuildStands(t *testing.T) {
	const old, newest = "aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb"
	scheduler := func(build string, child runstate.SupervisedChild) runstate.SupervisedChild {
		child.Service, child.State, child.Build = config.ServiceScheduler, runstate.ChildRunning, build
		return child
	}
	cases := []struct {
		name     string
		recorded runstate.Supervision
		found    bool
		running  bool
		unread   string
		want     MoveState
		says     []string
	}{
		{name: "not running", running: false, want: MoveCannot, says: []string{"not running", "`yoyo start`"}},
		{name: "no record yet", running: true, want: MoveUnderway, says: []string{"has not recorded"}},
		{
			name: "every part on the newest build", running: true, found: true,
			recorded: moveRecord(newest, newest, scheduler(newest, runstate.SupervisedChild{}), runstate.SupervisedChild{Service: config.ServiceSlack, State: runstate.ChildOff}),
			want:     MoveOnNewest, says: []string{"every part is on the newest installed build " + newest[:12]},
		},
		{
			name: "the scheduler winding down", running: true, found: true,
			recorded: moveRecord(newest, newest, scheduler(old, runstate.SupervisedChild{Redeploy: "winding down: 2 runs in flight"})),
			want:     MoveUnderway, says: []string{"the scheduler is on build " + old[:12], "winding down: 2 runs in flight"},
		},
		{
			name: "the supervisor waiting on its parts", running: true, found: true,
			recorded: runstate.Supervision{Build: old, Deployed: newest, TakeUpWait: "once the dashboard has settled"},
			want:     MoveUnderway, says: []string{"the supervisor is on build " + old[:12] + " and moves onto it once the dashboard has settled"},
		},
		{
			name: "a release being cut", running: true, found: true,
			recorded: runstate.Supervision{Build: old, Deployed: newest, TakeUpWait: runstate.TakeUpWaitRelease + "2026-12-22 09:00 PST has finished"},
			want:     MoveRefused, says: []string{"not moving while a release is being cut", "has finished"},
		},
		{
			name: "a build installed a moment ago", running: true, found: true, unread: "cccccccccccccccc",
			recorded: moveRecord(newest, newest),
			want:     MoveUnderway, says: []string{"the binary on disk is build cccccccccccc", "has not read yet"},
		},
		{
			name: "no deployed build", running: true, found: true,
			recorded: moveRecord(newest, ""),
			want:     MoveCannot, says: []string{"could not be read"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := UpdateStanding("calc", tc.recorded, tc.found, tc.running, tc.unread)
			if got.State != tc.want {
				t.Fatalf("state = %q (%s), want %q", got.State, got.Says, tc.want)
			}
			for _, want := range tc.says {
				if !strings.Contains(got.Says, want) {
					t.Fatalf("says %q, want it to contain %q", got.Says, want)
				}
			}
		})
	}
}

// A part left down holds the move back no more than a part nobody can read:
// both are said, and neither keeps the product from being on the newest build.
func TestUpdateStandingNotesWhatItCannotReadWithoutWaitingOnIt(t *testing.T) {
	const newest = "bbbbbbbbbbbbbbbb"
	got := UpdateStanding("calc", moveRecord(newest, newest,
		runstate.SupervisedChild{Service: config.ServiceSlack, State: runstate.ChildDegraded, Reason: "failed five times"},
		runstate.SupervisedChild{Service: config.ServiceDashboard, State: runstate.ChildRunning},
	), true, true, "")
	if got.State != MoveOnNewest || len(got.Notes) != 2 {
		t.Fatalf("got %+v, want on the newest build with two notes", got)
	}
}
