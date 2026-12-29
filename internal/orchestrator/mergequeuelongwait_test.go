package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Once an entry has waited 24 hours since admission, exactly one report is
// filed for the Lead Product Manager naming the entry, its work item, its
// priority and its wait, and none again while it waits, across a restart; an
// entry short of a day is not reported, and an entry that no longer waits is
// forgotten (yoyodyne-ifd.429.320).
func TestAnEntryWaitingADayIsReportedOnceToTheLeadProductManager(t *testing.T) {
	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	key := runstate.MergeQueueKey{Repository: "yoyodyne", TargetBranch: "main"}
	now := orderNow
	long := runstate.MergeQueueEntry{EntryID: "mqe-" + strings.Repeat("a", 32), Order: 1, WorkItemID: "yoyodyne-ifd.1", WorkItemTitle: "Low priority work",
		RunID: "run-" + strings.Repeat("a", 32), AdmittedAt: now.Add(-25 * time.Hour)}
	short := runstate.MergeQueueEntry{EntryID: "mqe-" + strings.Repeat("b", 32), Order: 2, WorkItemID: "yoyodyne-ifd.2",
		RunID: "run-" + strings.Repeat("b", 32), AdmittedAt: now.Add(-23 * time.Hour)}
	four := 4
	choice := MergeQueueChoice{Places: []runstate.MergeQueueOrderPlace{
		{EntryID: short.EntryID, Rule: MergeQueueRuleUrgent},
		{EntryID: long.EntryID, Rule: MergeQueueRulePriority, Priority: &four},
	}}
	reports := &collectedReports{}
	var cfg config.Config
	cfg.Product.ID, cfg.Product.RepositoryID = "yoyodyne", "yoyodyne"
	pipeline := func(at time.Time) *Pipeline {
		return &Pipeline{Config: cfg, Reports: reports, Clock: fixedClock{at: at}}
	}
	worker := MergeQueueWorker{Pipeline: pipeline(now), Queue: queue}
	waiting := []runstate.MergeQueueEntry{long, short}
	unlanded := map[string]bool{long.EntryID: true, short.EntryID: true}

	worker.reportLongWaits(context.Background(), key, waiting, unlanded, choice)
	if len(reports.reported) != 1 {
		t.Fatalf("filed %d reports, want one for the entry that waited a day", len(reports.reported))
	}
	filed := reports.reported[0]
	if filed.For != domain.RoleProductManager || filed.WorkItemID != long.WorkItemID {
		t.Fatalf("report for %q on %q, want the Lead Product Manager on %s", filed.For, filed.WorkItemID, long.WorkItemID)
	}
	for _, want := range []string{long.EntryID, "Low priority work (yoyodyne-ifd.1)", "waited 25 hours", "priority 4", "place 2 of 2"} {
		if !strings.Contains(filed.Message, want) {
			t.Fatalf("report %q does not say %q", filed.Message, want)
		}
	}

	// The queue's hold for the machine is on the same record, and stays there.
	if err := worker.holdForMachine(context.Background(), key, &runstate.MachineWait{Commit: strings.Repeat("c", 40), Command: "make test", FailedAt: now}); err != nil {
		t.Fatal(err)
	}

	// Later passes, and a worker started afresh on the same records, file
	// nothing more for it.
	worker.reportLongWaits(context.Background(), key, waiting, unlanded, choice)
	restarted := MergeQueueWorker{Pipeline: pipeline(now.Add(time.Hour)), Queue: queue}
	restarted.reportLongWaits(context.Background(), key, []runstate.MergeQueueEntry{long}, map[string]bool{long.EntryID: true}, choice)
	if len(reports.reported) != 1 {
		t.Fatalf("filed %d reports, want still one: the wait is reported once", len(reports.reported))
	}

	// The entry that waited a day has left the queue, so it is forgotten, and
	// the other reaches a day and is reported.
	later := MergeQueueWorker{Pipeline: pipeline(now.Add(2 * time.Hour)), Queue: queue}
	later.reportLongWaits(context.Background(), key, []runstate.MergeQueueEntry{short}, map[string]bool{short.EntryID: true}, choice)
	if len(reports.reported) != 2 || !strings.Contains(reports.reported[1].Message, short.EntryID) {
		t.Fatalf("reports %+v, want the second entry reported once it waited a day", reports.reported)
	}
	known, err := queue.LongWaits(key)
	if err != nil {
		t.Fatal(err)
	}
	if known.Machine == nil || known.Machine.Command != "make test" {
		t.Fatalf("hold for the machine = %#v, want it kept", known.Machine)
	}
	if _, kept := known.Reported[long.EntryID]; kept || len(known.Reported) != 1 {
		t.Fatalf("record %+v, want only the entry still waiting", known.Reported)
	}
}
