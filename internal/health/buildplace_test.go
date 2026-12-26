package health

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// callsOld finds the word "old" on its own.
var callsOld = regexp.MustCompile(`\bold\b`)

func copyOf(t *testing.T, observation Observation, service string, pid int) Copy {
	t.Helper()
	for _, found := range observation.Services {
		if found.Name != service {
			continue
		}
		for _, running := range found.Copies {
			if running.PID == pid {
				return running
			}
		}
	}
	t.Fatalf("no %s copy with pid %d in %+v", service, pid, observation.Services)
	return Copy{}
}

// A copy of a part on a newer build than the one on disk is said as newer and
// is never a copy on an old build; one on an older build is said as older and
// is; one on the build on disk is current and raises nothing; and one the
// repository's history could not place is said as not the build on disk
// without calling it either. Each copy the supervisor did not start is named
// as started outside it, with its process and its start in local time.
func TestACopysBuildIsSaidAsNewerOlderOrCurrentAndNeverOldWhenNewer(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	readers := observer.Sources.ConfigReaders.(fakeReaders)
	started := observedAt.Add(-3 * time.Hour)
	for _, added := range []runstate.ConfigReader{
		{Service: "scheduler", PID: 1567, Build: "build-newer", StartedAt: started},
		{Service: "scheduler", PID: 1568, Build: "build-older", StartedAt: started},
		{Service: "scheduler", PID: 1569, Build: "build-apart", StartedAt: started},
	} {
		added.ConfigPath, added.SearchPath = "/repo/.yoyodyne/config.yaml", "/bin"
		readers.running = append(readers.running, added)
	}
	observer.Sources.ConfigReaders = readers
	observer.Sources.Builds = fakeBuildOrder{"build-newer": {3, 0}, "build-older": {0, 2}}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)

	condition := func(kind string, pid int) string {
		return fmt.Sprintf("yoyodyne/-/%s:scheduler:pid-%d-%d", kind, pid, started.Unix())
	}
	at := started.Local().Format("2006-01-02 15:04 MST")

	newer := copyOf(t, observation, "scheduler", 1567)
	if newer.BuildIs != string(readmodel.BuildNewer) || !newer.OutsideSupervisor || newer.Supervised {
		t.Fatalf("the newer copy = %+v", newer)
	}
	newerCondition := find(t, observation, condition("other-build", 1567))
	for _, says := range []string{newer.Says, newerCondition.Says} {
		for _, want := range []string{"the scheduler copy with pid 1567, started " + at + " outside the supervisor", "runs build build-newer", "newer than the build on disk build-curren"} {
			if !strings.Contains(says, want) {
				t.Errorf("the newer copy reads %q, want %q", says, want)
			}
		}
		if callsOld.MatchString(says) {
			t.Errorf("the newer copy reads %q, which calls it old", says)
		}
	}
	if newerCondition.Classification != ClassOtherBuild || callsOld.MatchString(string(newerCondition.Classification)) {
		t.Errorf("the newer copy is classified %q", newerCondition.Classification)
	}

	older := copyOf(t, observation, "scheduler", 1568)
	olderCondition := find(t, observation, condition("old-build", 1568))
	if older.BuildIs != string(readmodel.BuildOlder) || olderCondition.Classification != ClassOldBuild ||
		!strings.Contains(olderCondition.Says, "older than the build on disk build-curren") || !strings.Contains(olderCondition.Says, "outside the supervisor") {
		t.Errorf("the older copy = %+v, its condition %+v", older, olderCondition)
	}

	apart := copyOf(t, observation, "scheduler", 1569)
	apartCondition := find(t, observation, condition("other-build", 1569))
	if apart.BuildIs != string(readmodel.BuildOther) || apartCondition.Classification != ClassOtherBuild ||
		!strings.Contains(apartCondition.Says, "not the build on disk build-curren, and which of the two is newer could not be told") {
		t.Errorf("the copy nothing could place = %+v, its condition %+v", apart, apartCondition)
	}

	matching := copyOf(t, observation, "scheduler", 200)
	if matching.BuildIs != string(readmodel.BuildCurrent) || matching.OutsideSupervisor || !matching.Supervised ||
		strings.Contains(matching.Says, "the build on disk") || strings.Contains(matching.Says, "outside the supervisor") {
		t.Errorf("the supervisor's copy on the build on disk = %+v", matching)
	}
	for _, anomaly := range observation.Anomalies {
		if strings.Contains(anomaly.Key, "pid-200-") {
			t.Errorf("the supervisor's copy on the build on disk raised %+v", anomaly)
		}
	}
}

// A copy of a part the supervisor runs, on the build on disk, that the
// supervisor did not start and that runs while none of the supervisor's own
// does, is a condition naming it as started outside the supervisor, with its
// process and its start in local time; an earlier dashboard the supervisor
// started is not.
func TestALoneCopyTheSupervisorDidNotStartIsNamed(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	started := time.Date(2026, 10, 21, 1, 32, 0, 0, time.UTC)
	readers := observer.Sources.ConfigReaders.(fakeReaders)
	readers.running = append(readers.running,
		runstate.ConfigReader{Service: "dashboard", PID: 1567, Build: "build-current", StartedAt: started, ConfigPath: "/repo/.yoyodyne/config.yaml", SearchPath: "/bin"},
		runstate.ConfigReader{Service: "dashboard", PID: 1500, Build: "build-current", StartedAt: started.Add(-time.Hour), ConfigPath: "/repo/.yoyodyne/config.yaml", SearchPath: "/bin"})
	observer.Sources.ConfigReaders = readers
	observer = withStanding(observer, readmodel.Standing{Services: &readmodel.Services{SupervisorRunning: true, Recorded: true,
		Record: runstate.Supervision{PID: 100, Deployed: "build-current", Children: []runstate.SupervisedChild{
			{Service: config.ServiceScheduler, State: runstate.ChildRunning, PID: 200},
			{Service: config.ServiceDashboard, State: runstate.ChildDown},
		}},
		Copies: []readmodel.ServiceCopies{{Service: "dashboard", Copies: []readmodel.ServiceCopy{{PID: 1500, Earlier: true}}}},
	}})
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)

	lone := find(t, observation, fmt.Sprintf("yoyodyne/-/extra-copy:dashboard:pid-1567-%d", started.Unix()))
	want := "the dashboard copy with pid 1567, started " + started.Local().Format("2006-01-02 15:04 MST") + " outside the supervisor is running, and the supervisor runs no copy of this part"
	if lone.Classification != ClassExtraCopy || lone.Says != want || !strings.Contains(lone.Needs, "find what started it") {
		t.Fatalf("the copy started outside the supervisor = %+v, want it said as %q", lone, want)
	}
	if copied := copyOf(t, observation, "dashboard", 1567); !copied.OutsideSupervisor || !strings.Contains(copied.Says, "outside the supervisor") {
		t.Errorf("the copy started outside the supervisor is listed as %+v", copied)
	}
	earlier := copyOf(t, observation, "dashboard", 1500)
	if earlier.OutsideSupervisor || !earlier.Earlier || !strings.Contains(earlier.Says, "by the supervisor before the copy it runs now") {
		t.Errorf("the earlier copy the supervisor started is listed as %+v", earlier)
	}
	for _, anomaly := range observation.Anomalies {
		if strings.Contains(anomaly.Key, "pid-1500-") {
			t.Errorf("the earlier copy the supervisor started raised %+v", anomaly)
		}
	}
}
