package orchestrator

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// shortQueue is a queue whose second check the machine fails the first times
// it runs.
func shortQueue(t *testing.T, times int, machine *fedMachine) *promotionFixture {
	t.Helper()
	f := newPromotionFixture(t, landLocally)
	pipeline := f.worker.Pipeline
	pipeline.Config.Checks = []string{"test -f feature.txt", failsForTheMachine(t, times, "fork/exec /usr/bin/git: resource temporarily unavailable")}
	onMachine(pipeline, machine)
	f.checks.runner, pipeline.Checks = pipeline.Checks, f.checks
	pipeline.Reports = &fakeReports{}
	return f
}

func (f *promotionFixture) machineReports() int {
	count := 0
	for _, filed := range f.worker.Pipeline.Reports.(*fakeReports).appended {
		if filed.For == domain.RoleDevelopmentManager && strings.Contains(filed.Message, "the machine could not start programs") {
			count++
		}
	}
	return count
}

func TestAQueueCandidateTheMachineFailedIsCheckedAgainInItsPlace(t *testing.T) {
	t.Parallel()

	f := shortQueue(t, 1, &fedMachine{shortLooks: 1})
	verification, err := f.work()
	if err != nil || !verification.Verified {
		t.Fatalf("Work() = %#v, %v; want the candidate verified", verification, err)
	}
	generation := verification.Generation
	if generation.Number != 1 || len(generation.MachineWaits) != 1 || generation.MachineWaits[0].Reruns != 1 || generation.BaseCheck != nil {
		t.Fatalf("generation = %#v, want the same candidate with one rerun and no base check", generation)
	}
	if f.landing().Handback != nil {
		t.Fatalf("handback = %#v, want none", f.landing().Handback)
	}
}

func TestAQueueStartsNothingAndKeepsItsPlacesWhileTheMachineHasNoRoom(t *testing.T) {
	t.Parallel()

	machine := &fedMachine{shortLooks: -1}
	f := shortQueue(t, 1, machine)
	behind := f.admitAnother(queueKey, "behind", "behind.txt", "behind\n")
	for pass := 1; pass <= 2; pass++ {
		if waited := f.pass(queueKey); waited.Outcome != runstate.MergeQueuePassWaiting || !strings.Contains(waited.Says, "every entry keeps its place") {
			t.Fatalf("pass %d = %#v, want the queue waiting for the machine", pass, waited)
		}
	}
	if landing, _, err := f.queue.Landing(queueKey, behind.EntryID); err != nil || landing.Handback != nil || f.landing().Handback != nil {
		t.Fatalf("landing of the entry behind = %#v, %v; want nothing handed back", landing, err)
	}
	if f.checks.count != 1 || !machine.sleptFor(runstate.MaxMachineWait) || f.machineReports() != 1 {
		t.Fatalf("checked %d times, slept %v, %d reports; want once, 15 minutes, and one report", f.checks.count, machine.slept, f.machineReports())
	}
	machine.mu.Lock()
	machine.shortLooks = 0
	machine.mu.Unlock()
	if landed := f.pass(queueKey); f.landing().Completion == nil {
		t.Fatalf("pass once the machine has room = %#v, want the entry landed", landed)
	}
}

func TestAQueueEntryLeavesUnchargedOnceItsRerunsAreSpent(t *testing.T) {
	t.Parallel()

	f := shortQueue(t, 9, &fedMachine{})
	f.promoter.Repair = &recordingRepair{}
	f.pass(queueKey)
	handback := f.landing().Handback
	if handback == nil || handback.Continuation != runstate.MergeQueueReleased || !strings.Contains(handback.Reason, "run again 3 times") {
		t.Fatalf("handback = %#v, want the entry released for the development manager", handback)
	}
	if f.checks.count != 4 || f.machineReports() != 1 {
		t.Fatalf("checked %d times with %d reports, want the first run, three more, and one report", f.checks.count, f.machineReports())
	}
}

// The queue runs a check that failed on a candidate again on the target branch
// itself, to learn whose the failure is. A machine that could not start a
// program there says nothing about the branch, so no item says it is broken.
func TestTheQueuesCheckOfTheTargetItselfIsRunAgainWhereTheMachineFailedIt(t *testing.T) {
	t.Parallel()

	fixture := func(t *testing.T, machine *fedMachine) (*promotionFixture, *orchestratortest.RecordingFiler) {
		f := shortQueue(t, 0, machine)
		f.promoter.Repair = &recordingRepair{}
		filer := &orchestratortest.RecordingFiler{}
		f.worker.Pipeline.Filer = filer
		// The change breaks the check, and the machine fails it once on the target.
		f.worker.Pipeline.Config.Checks = []string{"if grep -qs implemented feature.txt; then echo broken; exit 1; fi; " +
			failsForTheMachine(t, 1, "fork/exec /usr/bin/git: resource temporarily unavailable")}
		return f, filer
	}
	t.Run("once programs can start", func(t *testing.T) {
		t.Parallel()

		f, filer := fixture(t, &fedMachine{shortLooks: 1})
		verification, err := f.work()
		if err != nil {
			t.Fatalf("Work() error = %v", err)
		}
		generation := verification.Generation
		if base := generation.BaseCheck; !base.Settled() || !base.Passed || base.RedItem != "" || len(filer.Filed) != 0 {
			t.Fatalf("base check = %#v with %d items filed, want the target passing and nothing filed", base, len(filer.Filed))
		}
		if len(generation.MachineWaits) != 1 || generation.MachineWaits[0].Commit != generation.TargetBase || generation.MachineWaits[0].Reruns != 1 {
			t.Fatalf("machine waits = %#v, want one rerun on the target's commit", generation.MachineWaits)
		}
	})
	t.Run("while they cannot", func(t *testing.T) {
		t.Parallel()

		f, filer := fixture(t, &fedMachine{shortLooks: -1})
		for pass := 1; pass <= 2; pass++ {
			if waited := f.pass(queueKey); waited.Outcome != runstate.MergeQueuePassWaiting || !strings.Contains(waited.Says, "every entry keeps its place") {
				t.Fatalf("pass %d = %#v, want the queue waiting for the machine", pass, waited)
			}
		}
		if len(filer.Filed) != 0 || f.landing().Handback != nil || f.machineReports() != 1 {
			t.Fatalf("%d items filed, handback %#v, %d reports; want nothing filed or handed back and one report", len(filer.Filed), f.landing().Handback, f.machineReports())
		}
	})
}
