package readmodel

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// callsOld finds the word "old" on its own, which no build should be called
// where the history does not say it is older.
var callsOld = regexp.MustCompile(`\bold\b`)

// fakeBuildOrder answers how far apart two builds are from a fixed table, keyed
// by the copy's build; a build it does not hold is a repository that could not
// answer.
type fakeBuildOrder map[string][2]int

func (f fakeBuildOrder) Apart(_ context.Context, build, _ string) (int, int, error) {
	apart, held := f[build]
	if !held {
		return 0, 0, errors.New("git rev-list failed: fatal: bad revision")
	}
	return apart[0], apart[1], nil
}

// A build is newer where it holds every change the build on disk does and
// more, older where the build on disk has moved past it, current where the two
// match, and otherwise neither: separate lines of history, a repository that
// could not answer, and no repository at all are never called older.
func TestABuildIsPlacedNewerOlderOrCurrentOnlyWhereTheHistorySaysSo(t *testing.T) {
	t.Parallel()

	order := fakeBuildOrder{"newer": {3, 0}, "older": {0, 5}, "apart": {2, 4}, "same": {0, 0}}
	ctx := context.Background()
	for _, tc := range []struct {
		build, deployed string
		order           BuildOrder
		want            BuildPlace
	}{
		{"deployed", "deployed", order, BuildCurrent},
		{"newer", "deployed", order, BuildNewer},
		{"older", "deployed", order, BuildOlder},
		{"apart", "deployed", order, BuildOther},
		{"same", "deployed", order, BuildCurrent},
		{"unheld", "deployed", order, BuildOther},
		{"older", "deployed", nil, BuildOther},
		{"", "deployed", order, BuildUnknown},
		{"older", "", order, BuildUnknown},
	} {
		if got := PlaceBuild(ctx, tc.order, tc.build, tc.deployed); got != tc.want {
			t.Errorf("PlaceBuild(%q, %q, order set %t) = %q, want %q", tc.build, tc.deployed, tc.order != nil, got, tc.want)
		}
	}
	if says := BuildOther.Against("de570b66aaaa1111"); callsOld.MatchString(says) {
		t.Errorf("a build nothing could place reads %q, which calls it old", says)
	}
}

// A copy of the dashboard somebody started from a newer checkout, beside the
// supervisor's copy on the build on disk, is said as newer, never old, and as
// started outside the supervisor with its process and its start in local time;
// a copy on an older build is said as older; the supervisor's own copy on the
// build on disk carries no comparison.
func TestACopyOnANewerBuildIsNeverCalledOldAndOneTheSupervisorDidNotStartIsNamed(t *testing.T) {
	t.Parallel()

	deployed := "de570b66de570b66"
	started := time.Date(2026, 10, 21, 1, 32, 0, 0, time.UTC)
	sources := quietSources()
	sources.Supervision = fakeSupervision{running: true, found: true, recorded: runstate.Supervision{
		PID:      4242,
		Deployed: deployed,
		Children: []runstate.SupervisedChild{
			{Service: config.ServiceDashboard, State: runstate.ChildRunning, PID: 900, Build: deployed},
			{Service: config.ServiceSlack, State: runstate.ChildRunning, PID: 77, Build: deployed},
		},
	}}
	sources.ConfigReaders = fakeConfigReaders{running: []runstate.ConfigReader{
		{Service: "supervisor", PID: 4242, Build: deployed, StartedAt: started},
		{Service: "dashboard", PID: 900, Build: deployed, StartedAt: started},
		{Service: "dashboard", PID: 1567, Build: "7d1d90767d1d9076", StartedAt: started},
		{Service: "slack", PID: 77, Build: deployed, StartedAt: started},
		{Service: "slack", PID: 99, Build: "0c430a040c430a04", StartedAt: started},
	}}
	sources.Builds = fakeBuildOrder{"7d1d90767d1d9076": {4, 0}, "0c430a040c430a04": {0, 9}}
	standing := ReadStanding(context.Background(), sources)

	says := map[string]string{}
	for _, copies := range standing.Services.Copies {
		says[copies.Service] = copies.Says()
		for _, running := range copies.Copies {
			if running.Supervised && (running.Place != BuildCurrent || running.Behind) {
				t.Errorf("the supervisor's %s copy on the build on disk = %+v, want it current", copies.Service, running)
			}
		}
	}
	dashboard := says["dashboard"]
	for _, want := range []string{
		"pid 1567 on build 7d1d90767d1d, newer than the build on disk de570b66de57, since " + localMoment(started),
		"started outside the supervisor, so it is left running; `kill 1567` stops it",
	} {
		if !strings.Contains(dashboard, want) {
			t.Errorf("the dashboard's copies read %q, want %q", dashboard, want)
		}
	}
	if callsOld.MatchString(dashboard) {
		t.Errorf("the dashboard's copies read %q, which calls a newer build old", dashboard)
	}
	if want := "pid 99 on build 0c430a040c43, older than the build on disk de570b66de57,"; !strings.Contains(says["slack"], want) {
		t.Errorf("the slack service's copies read %q, want %q", says["slack"], want)
	}
	if strings.Contains(says["slack"], "pid 77 on build de570b66de57,") {
		t.Errorf("the supervisor's slack copy on the build on disk was compared with itself: %q", says["slack"])
	}
}
