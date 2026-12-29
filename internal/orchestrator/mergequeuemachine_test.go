package orchestrator

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	generations := f.generations()
	if waits := generations[len(generations)-1].MachineWaits; f.checks.count != 1 || len(waits) != 1 || waits[0].Waited() != runstate.MaxMachineWait || f.machineReports() != 1 {
		t.Fatalf("checked %d times, waits %#v, %d reports; want once, 15 minutes, and one report", f.checks.count, waits, f.machineReports())
	}
	machine.setRoom(true)
	if landed := f.pass(queueKey); f.landing().Completion == nil {
		t.Fatalf("pass once the machine has room = %#v, want the entry landed", landed)
	}
}

// setRoom says whether every later look finds the machine with room.
func (m *fedMachine) setRoom(room bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.shortLooks = -1
	if room {
		m.shortLooks = 0
	}
}

// Once the time for waiting is spent, a check that fails for the machine again
// is still run only after a look finds room, and at most three times over: on
// the candidate, and on the target branch itself.
func TestAQueueWhoseWaitIsSpentStillLooksFirstAndStopsAtThreeReruns(t *testing.T) {
	t.Parallel()

	always := failsForTheMachine(t, 99, "fork/exec /usr/bin/git: resource temporarily unavailable")
	for _, test := range []struct {
		name, check string
		// before is how many times the check runs before the machine fails it.
		before int
	}{
		{"on the candidate", always, 0},
		{"on the target branch", "if grep -qs implemented feature.txt; then echo broken; exit 1; fi; " + always, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			machine := &fedMachine{shortLooks: -1}
			f := shortQueue(t, 0, machine)
			f.worker.Pipeline.Config.Checks = []string{test.check}
			filer := &orchestratortest.RecordingFiler{}
			f.worker.Pipeline.Filer = filer
			f.promoter.Repair = &recordingRepair{}
			waits := func(when string, runs int) {
				t.Helper()
				if waited := f.pass(queueKey); waited.Outcome != runstate.MergeQueuePassWaiting || f.checks.count != test.before+runs || f.landing().Handback != nil {
					t.Fatalf("%s: pass = %#v after %d runs, handback %#v; want the queue waiting after %d", when, waited, f.checks.count, f.landing().Handback, test.before+runs)
				}
			}
			waits("the time is spent", 1)
			for rerun := 1; rerun <= 2; rerun++ {
				machine.setRoom(true)
				waits("the machine had room", 1+rerun)
				machine.setRoom(false)
				waits("the machine is short again", 1+rerun)
			}
			machine.setRoom(true)
			f.pass(queueKey)
			handback := f.landing().Handback
			if handback == nil || handback.Continuation != runstate.MergeQueueReleased || !strings.Contains(handback.Reason, "run again 3 times") || f.checks.count != test.before+4 {
				t.Fatalf("handback = %#v after %d runs, want the entry released after the third rerun", handback, f.checks.count)
			}
			if len(filer.Filed) != 0 {
				t.Fatalf("filed %#v, want nothing", filer.Filed)
			}
		})
	}
}

// queueShortOfRoom is a queue every candidate's check of which the machine fails while
// it is short, with a second change waiting. again gives the machine room.
func queueShortOfRoom(t *testing.T) (f *promotionFixture, behind runstate.MergeQueueEntry, again func()) {
	t.Helper()
	machine := &fedMachine{shortLooks: -1}
	f = shortQueue(t, 0, machine)
	short := filepath.Join(t.TempDir(), "short")
	if err := os.WriteFile(short, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f.worker.Pipeline.Config.Checks = []string{fmt.Sprintf("if [ -f %q ]; then echo 'fork/exec /usr/bin/git: resource temporarily unavailable'; exit 1; fi", short)}
	f.promoter.Repair = &recordingRepair{}
	behind = f.admitAnother(queueKey, "behind", "behind.txt", "behind\n")
	return f, behind, func() {
		if err := os.Remove(short); err != nil {
			t.Fatal(err)
		}
		machine.setRoom(true)
	}
}

// staysHeld passes over a held queue, which is to start no check, build no
// candidate, and tell the development manager nothing more.
func (f *promotionFixture) staysHeld(when string, behind runstate.MergeQueueEntry) {
	f.t.Helper()
	checked, built, ahead := f.checks.calls(), len(f.generations()), len(f.generationsOf(behind))
	waited := f.pass(queueKey)
	if waited.Outcome != runstate.MergeQueuePassWaiting || !strings.Contains(waited.Says, "every entry keeps its place") {
		f.t.Fatalf("%s: pass = %#v, want the queue waiting for the machine", when, waited)
	}
	if f.checks.calls() != checked || len(f.generations()) != built || len(f.generationsOf(behind)) != ahead || f.machineReports() != 1 {
		f.t.Fatalf("%s: %d checks (were %d), %d and %d candidates (were %d and %d), %d reports; want nothing started and one report",
			when, f.checks.calls(), checked, len(f.generations()), len(f.generationsOf(behind)), built, ahead, f.machineReports())
	}
}

// The next entry's candidate is not checked beside one that waits for the
// machine, and what was already being checked ahead spends no wait of its own.
func TestAQueueHeldForTheMachineChecksNothingAhead(t *testing.T) {
	t.Parallel()

	f, behind, again := queueShortOfRoom(t)
	f.worker.CheckAhead = true
	// The first pass's two check stages start side by side, before either has
	// shown the machine to be short.
	both := make(chan struct{})
	f.checks.before = func(call int) {
		if call == 2 {
			close(both)
		}
		select {
		case <-both:
		case <-time.After(30 * time.Second):
		}
	}
	f.pass(queueKey)
	if ahead := f.generationsOf(behind); f.checks.calls() != 2 || len(ahead) != 1 || len(ahead[0].MachineWaits) > 1 || len(ahead[0].MachineWaits) == 1 && ahead[0].MachineWaits[0].WaitedSeconds != 0 {
		t.Fatalf("%d checks, the entry behind has %#v; want one check each and no time waited for the one ahead", f.checks.calls(), ahead)
	}
	f.staysHeld("the machine is still short", behind)
	again()
	if landed := f.pass(queueKey); f.landing().Completion == nil || f.landingOf(behind).Completion == nil || f.machineReports() != 1 {
		t.Fatalf("pass once the machine has room = %#v with %d reports, want both changes landed and one report", landed, f.machineReports())
	}
}

// The hold is the queue's: it outlasts the candidate it began on.
func TestAQueueStaysHeldForTheMachineWhateverIsFirst(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		change func(f *promotionFixture)
		lands  bool
	}{
		{"the target moves", func(f *promotionFixture) { f.landOnTarget("elsewhere.txt", "elsewhere\n") }, true},
		{"the first entry leaves", func(f *promotionFixture) {
			if withdrawn, err := f.promoter.Withdraw(context.Background(), queueKey, f.entry.EntryID, "its head is to be rewritten"); err != nil || !withdrawn.Withdrawn {
				f.t.Fatalf("Withdraw() = %#v, %v; want the first entry withdrawn", withdrawn, err)
			}
		}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			f, behind, again := queueShortOfRoom(t)
			f.pass(queueKey)
			if f.checks.calls() != 1 {
				t.Fatalf("%d checks, want the one the machine failed", f.checks.calls())
			}
			test.change(f)
			f.staysHeld("after "+test.name, behind)
			f.staysHeld("on the pass after that", behind)
			again()
			landed := f.pass(queueKey)
			if (f.landing().Completion != nil) != test.lands || f.landingOf(behind).Completion == nil || f.machineReports() != 1 {
				t.Fatalf("pass once the machine has room = %#v with %d reports, want the queue going on and one report", landed, f.machineReports())
			}
			if waits, err := f.queue.LongWaits(queueKey); err != nil || waits.Machine != nil {
				t.Fatalf("LongWaits() = %#v, %v; want the queue no longer held", waits, err)
			}
		})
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
