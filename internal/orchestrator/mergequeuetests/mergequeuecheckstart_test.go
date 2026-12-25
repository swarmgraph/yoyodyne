package mergequeuetests

// A required GitHub check that never starts, or that GitHub skips, is asked
// for again once, with the entry kept at the head of the queue, and the queue
// acts only once GitHub has answered or has left the check unstarted through
// one more wait: the candidate's next generation runs the full local checks,
// or a held merge is withdrawn and handed back as a failure outside the
// change. A change withdrawn a second time is set aside for the development
// manager rather than handed back to be admitted again.

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/publish"
)

func TestAChangeWithdrawnFromTheQueueASecondTimeIsSetAsideForTheDevelopmentManager(t *testing.T) {
	t.Parallel()

	f, _, _ := testharness.QueuedMergeFixture(t)
	repair := &testharness.RecordingRepair{}
	f.Promoter.Repair = repair

	// The first withdrawal is handed back to the run, as before.
	f.WithdrawAndPass(f.Entry.EntryID, "GitHub held the merge too long")
	if repair.Count() != 1 || len(repair.Reported) != 0 {
		t.Fatalf("handed back %d and reported %d, want the first withdrawal handed back", repair.Count(), len(repair.Reported))
	}

	// The same change, at the same approved head, admitted again, verified,
	// queued with the forge, and withdrawn a second time: set aside for the
	// development manager.
	again := f.AdmitAgain(f.Entry.ApprovedHead)
	f.WithdrawAndPass(again.EntryID, "GitHub held the merge too long")
	if repair.Count() != 1 || len(repair.Reported) != 1 {
		t.Fatalf("handed back %d and reported %d, want the second withdrawal reported rather than handed back", repair.Count(), len(repair.Reported))
	}
	handback := f.Landing().Handback
	if handback == nil || !handback.IsSetAside() || !strings.Contains(handback.SetAside, "same approved head, 2 times") || !strings.Contains(handback.SetAside, "development manager") {
		t.Fatalf("hand-back = %#v, want it set aside for the development manager as the second withdrawal", handback)
	}
}

// A change whose required check started and failed is handed back for a
// repair; the repaired change carries a new approved head, so when its check
// fails again it is handed back for a repair again rather than set aside.
func TestARepairedChangeWithdrawnAgainAfterAFailedCheckIsHandedBackForRepair(t *testing.T) {
	t.Parallel()

	f, _, _ := testharness.QueuedMergeFixture(t)
	repair := &testharness.RecordingRepair{}
	f.Promoter.Repair = repair
	failed := "GitHub's checks on pull request 41 failed: the required check test ended in failure"
	f.WithdrawAndPass(f.Entry.EntryID, failed)
	if repair.Count() != 1 {
		t.Fatalf("handed back %d, want the failed change handed back for a repair", repair.Count())
	}

	// The run's repair commits on top of the change, and the repaired head is
	// admitted again.
	testharness.RunPipelineGit(t, f.Repository, "switch", "-c", "repaired", f.Entry.ApprovedHead)
	testharness.WriteQueueFile(t, f.Repository, "repaired.txt", "repaired\n")
	testharness.RunPipelineGit(t, f.Repository, "add", "repaired.txt")
	testharness.RunPipelineGit(t, f.Repository, "commit", "-m", "the repair")
	repaired := testharness.GitLine(t, f.Repository, "rev-parse", "HEAD")
	testharness.RunPipelineGit(t, f.Repository, "switch", "main")
	again := f.AdmitAgain(repaired)

	f.WithdrawAndPass(again.EntryID, failed)
	if repair.Count() != 2 || len(repair.Reported) != 0 {
		t.Fatalf("handed back %d and reported %d, want the repaired change handed back for a repair again", repair.Count(), len(repair.Reported))
	}
	if handback := f.Landing().Handback; handback == nil || handback.IsSetAside() {
		t.Fatalf("hand-back = %#v, want it given to the run, not set aside", handback)
	}
}

// A candidate whose required check GitHub skipped has it asked for again, and
// lands on GitHub's checks once the request runs it, with no full local run.
func TestASkippedRequiredCheckIsAskedForAgainAndTheRequestRunsIt(t *testing.T) {
	t.Parallel()

	asker := &testharness.AskingForge{}
	f, _ := testharness.QuickFixture(t, func(commit, name string, _ int) publish.CheckResult {
		if name == "test" && asker.Count() == 0 {
			return publish.CheckSkipped
		}
		return publish.CheckPassed
	})
	f.Worker.Asker, f.Worker.Reruns = asker, f.Queue
	verification, err := f.Work()
	if err != nil || verification.Verified || !strings.Contains(verification.Waiting, "asked it to run test") || asker.Count() != 1 {
		t.Fatalf("Work() = %#v, %v after %d requests; want the skipped test asked for again", verification, err, asker.Count())
	}
	if recorded, err := f.Queue.CheckReruns(testharness.QueueKey, f.Entry.EntryID); err != nil || len(recorded) != 1 || recorded[0].Check != "test" || !strings.Contains(recorded[0].Why, "skipped") {
		t.Fatalf("recorded requests = %#v, %v; want the request for test, saying it was skipped", recorded, err)
	}
	verification, err = f.Work()
	if err != nil || !verification.Verified || asker.Count() != 1 {
		t.Fatalf("Work() = %#v, %v after %d requests; want the candidate verified on GitHub's checks", verification, err, asker.Count())
	}
	generations := f.Generations()
	if len(generations) != 1 || generations[0].CIChecks == nil || generations[0].CIChecks.FellBack != "" {
		t.Fatalf("generations = %#v, want one candidate settled by GitHub's checks", generations)
	}
}
