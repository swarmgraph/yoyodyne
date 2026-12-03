package chat

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// handedOnCleanups is the failing count with one clean-up of stoppedRun handed
// to the development manager.
func handedOnCleanups(t *testing.T) *runstate.MaintenanceTaskStore {
	t.Helper()
	store, err := runstate.NewMaintenanceTaskStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC)
	var tasks runstate.MaintenanceTasks
	for range runstate.MaintenanceTaskPassesBeforeHandOff {
		tasks.Failed(stoppedRun, "yoyodyne-ifd.70", runstate.ReconcileRun, "move the worktree failed", runstate.MaintenanceTaskSeen{}, at)
	}
	tasks.HandOff(stoppedRun, runstate.ReconcileRun, "report-0123456789", at)
	if err := store.Write(tasks); err != nil {
		t.Fatal(err)
	}
	return store
}

func cleanupDecisionReply(t *testing.T, cleanups HandedOnCleanups, action string) Reply {
	t.Helper()
	options := triageOptions(t, &fakeTracker{items: map[string]beads.WorkItem{}}, nil, trackerReply("Deciding the clean-up handed to me.", action))
	options.Reports = &fakeReports{}
	options.Cleanups = cleanups
	return triageSend(t, options)
}

// Both decisions about a clean-up handed on name its run and no item, and are
// recorded with her reasoning and who she is on the failing count the sweep
// reads: a retry makes it due at the next pass, and a stop means it is never
// tried again.
func TestTheDevelopmentManagerRetriesOrStopsACleanUpHandedToHer(t *testing.T) {
	t.Parallel()
	for _, decided := range []string{runstate.MaintenanceDecisionRetry, runstate.MaintenanceDecisionStop} {
		t.Run(decided, func(t *testing.T) {
			t.Parallel()
			store := handedOnCleanups(t)
			reply := cleanupDecisionReply(t, store,
				`{"action":"triage","run":"`+stoppedRun+`","decision":"`+decided+`","reason":"the checkout folder was registered again by hand"}`)
			if len(reply.Actions) != 1 || !reply.Actions[0].Applied {
				t.Fatalf("actions = %#v", reply.Actions)
			}
			record, err := store.Read()
			if err != nil {
				t.Fatal(err)
			}
			task, _ := record.Find(stoppedRun, runstate.ReconcileRun)
			if task.Decision == nil || task.Decision.Decision != decided || !strings.Contains(task.Decision.Reason, "registered again") ||
				!strings.HasPrefix(task.Decision.DecidedBy, "the development manager in conversation ") {
				t.Fatalf("recorded %#v, want her decision with its reason and her conversation", task.Decision)
			}
			// An hour after it was last tried, nothing it depends on having changed.
			due := task.Due(task.LatestAt.Add(time.Hour), task.Seen)
			if due != (decided == runstate.MaintenanceDecisionRetry) {
				t.Fatalf("after %q the clean-up is due = %t", decided, due)
			}
			if decided == runstate.MaintenanceDecisionStop && task.Due(task.LatestAt.Add(30*24*time.Hour), runstate.MaintenanceTaskSeen{Build: "another"}) {
				t.Fatal("a stopped clean-up is due again a month later on a new build")
			}
			rendered := renderTrackerOutcomes(domain.RoleDevelopmentManager, reply.Actions)
			if !strings.Contains(rendered, "run "+stoppedRun+"'s clean-up") {
				t.Fatalf("she was not told what was done:\n%s", rendered)
			}
		})
	}
}

// A run with no clean-up handed on has nothing to decide, and the decision is
// refused rather than recorded; and the two decisions are refused without the
// run, or naming an item.
func TestACleanUpDecisionNeedsAHandedOnRun(t *testing.T) {
	t.Parallel()
	store, err := runstate.NewMaintenanceTaskStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	reply := cleanupDecisionReply(t, store, `{"action":"triage","run":"`+stoppedRun+`","decision":"stop-cleanup","reason":"not wanted"}`)
	if len(reply.Actions) != 1 || reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Failure, "nothing to decide") {
		t.Fatalf("actions = %#v, want the decision refused", reply.Actions)
	}
	for _, invalid := range []string{
		`{"action":"triage","decision":"retry-cleanup","reason":"no run named"}`,
		`{"action":"triage","id":"yoyodyne-ifd.70","run":"` + stoppedRun + `","decision":"stop-cleanup","reason":"an item named"}`,
		`{"action":"triage","run":"` + stoppedRun + `","decision":"stop-cleanup"}`,
	} {
		if _, _, err := decodeTrackerActions(`{"actions":[` + invalid + `]}`); err == nil {
			t.Fatalf("%s validated, want it refused", invalid)
		}
	}
}
