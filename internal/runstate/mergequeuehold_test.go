//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package runstate

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestAStageIsHeldForAsLongAsAProcessItStartedIsAlive(t *testing.T) {
	t.Parallel()

	store := newMergeQueueStore(t, t.TempDir())
	lease := workerLease(t, store, mainQueue)
	generation := testGeneration(t, 1)
	if running, _, err := store.StageRunning(mainQueue, generation, MergeQueueStageChecks); err != nil || running {
		t.Fatalf("StageRunning(never started) = %t, %v", running, err)
	}
	if _, err := store.HoldStage(nil, mainQueue, generation, MergeQueueStageChecks); !errors.Is(err, ErrMergeQueueWorkerLeaseRequired) {
		t.Fatalf("HoldStage(no lease) = %v, want it refused", err)
	}
	hold, err := store.HoldStage(lease, mainQueue, generation, MergeQueueStageChecks)
	if err != nil {
		t.Fatalf("HoldStage() = %v", err)
	}
	inherited, err := hold.Inherited()
	if err != nil {
		t.Fatal(err)
	}
	// A process the stage started, in a process group of its own, outliving
	// the worker that started it: the worker lets go of its own copy and the
	// child keeps the hold taken.
	child := exec.Command("/bin/sh", "-c", "end=$(( $(date +%s) + 60 )); while [ \"$(date +%s)\" -lt \"$end\" ]; do sleep 1; done")
	child.ExtraFiles = append(child.ExtraFiles, inherited)
	child.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	inherited.Close()
	if err := hold.Close(); err != nil {
		t.Fatal(err)
	}
	running, reason, err := store.StageRunning(mainQueue, generation, MergeQueueStageChecks)
	if err != nil || !running || reason == "" {
		t.Fatalf("StageRunning() = %t, %q, %v; want the live child found", running, reason, err)
	}
	var waiting MergeQueueStageRunningError
	if _, err := store.HoldStage(lease, mainQueue, generation, MergeQueueStageChecks); !errors.As(err, &waiting) {
		t.Fatalf("HoldStage() beside the live child = %v, want it refused", err)
	}

	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	deadline := time.Now().Add(10 * time.Second)
	for {
		running, _, err = store.StageRunning(mainQueue, generation, MergeQueueStageChecks)
		if err != nil || !running || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil || running {
		t.Fatalf("StageRunning() after the child ended = %t, %v", running, err)
	}
	again, err := store.HoldStage(lease, mainQueue, generation, MergeQueueStageChecks)
	if err != nil {
		t.Fatalf("HoldStage() after the child ended = %v", err)
	}
	_ = again.Close()
}

// A process forked while the worker held the stage carries a copy of the hold
// until it replaces itself with the program it was starting. That copy is the
// hold of nothing the stage started, so a stage whose own processes have all
// ended is not read as running for the moment such a copy outlives them; it is
// waited out within MergeQueueHoldForkGrace.
func TestAMomentaryCopyOfAStagesHoldIsNotAStageStillRunning(t *testing.T) {
	t.Parallel()

	store := newMergeQueueStore(t, t.TempDir())
	lease := workerLease(t, store, mainQueue)
	generation := testGeneration(t, 1)
	hold, err := store.HoldStage(lease, mainQueue, generation, MergeQueueStageChecks)
	if err != nil {
		t.Fatalf("HoldStage() = %v", err)
	}
	inherited, err := hold.Inherited()
	if err != nil {
		t.Fatal(err)
	}
	// The stand-in for the forked copy lives a fraction of the grace and is
	// nothing the stage recorded starting.
	copyHolder := exec.Command("/bin/sh", "-c", "sleep 0.5")
	copyHolder.ExtraFiles = append(copyHolder.ExtraFiles, inherited)
	copyHolder.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := copyHolder.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = copyHolder.Process.Kill(); _ = copyHolder.Wait() })
	inherited.Close()
	if err := hold.Close(); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	running, reason, err := store.StageRunning(mainQueue, generation, MergeQueueStageChecks)
	if err != nil || running {
		t.Fatalf("StageRunning() = %t, %q, %v; want the momentary copy waited out", running, reason, err)
	}
	if waited := time.Since(started); waited > MergeQueueHoldForkGrace {
		t.Fatalf("StageRunning() waited %s, past the grace of %s", waited, MergeQueueHoldForkGrace)
	}
	again, err := store.HoldStage(lease, mainQueue, generation, MergeQueueStageChecks)
	if err != nil {
		t.Fatalf("HoldStage() once the copy is gone = %v", err)
	}
	_ = again.Close()
}

// heldThenFreed is a stage whose hold was taken and let go with nothing
// holding it, and which recorded one process on this machine leading the
// given process group: what a restart finds once every process the stage
// started has let go of the hold.
func heldThenFreed(t *testing.T, store *MergeQueueStore, group int) (*Lease, MergeQueueGeneration) {
	t.Helper()
	lease := workerLease(t, store, mainQueue)
	generation := testGeneration(t, 1)
	hold, err := store.HoldStage(lease, mainQueue, generation, MergeQueueStageChecks)
	if err != nil {
		t.Fatalf("HoldStage() = %v", err)
	}
	if err := hold.Close(); err != nil {
		t.Fatal(err)
	}
	waitForTheHoldToBeFree(t, store.StageHoldPath(mainQueue, generation, MergeQueueStageChecks))
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	generation.Launches = []MergeQueueLaunch{{
		Stage: MergeQueueStageChecks, Command: "sh ./check.sh", Host: host,
		PID: group, ProcessGroup: group, StartedAt: time.Now().UTC(),
	}}
	return lease, generation
}

// waitForTheHoldToBeFree waits until nothing holds a stage's hold. A process
// another test in this package starts while the hold is taken carries a copy
// of it until it replaces itself with the program it was starting, and that
// copy keeps the hold taken a moment after the stage let go of it. A test that
// replaces how the group is looked at, and asserts what StageRunning says, has
// to start from a free hold, or StageRunning answers from the copy instead.
func waitForTheHoldToBeFree(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		taken, err := tryLockStateFile(file)
		_ = releaseStateFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if taken {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the hold %s was still taken 10s after the stage let go of it", path)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// exitedProcessGroup is the process id of a process this test started in a
// process group of its own and waited for, so neither the process nor the
// group is running. A test that records a stage or a launch whose processes
// have gone uses it rather than a fixed number, which some other process on
// the machine may have.
func exitedProcessGroup(t *testing.T) int {
	t.Helper()
	command := exec.Command("/bin/sh", "-c", "exit 0")
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := command.Run(); err != nil {
		t.Fatal(err)
	}
	return command.Process.Pid
}

// How many times groupAlive looks at a group is asserted exactly here, where
// nothing but the replaced look decides it. The StageRunning tests below assert
// only what StageRunning answers and, where they count, a lower bound: a hold
// that a process another test in this package forked still carries makes
// StageRunning look at the group once more before it waits the copy out
// (anyRecordedAlive), so an exact count there depends on what the rest of the
// package is starting at the time.
func TestAGroupIsLookedAtAgainOnlyWhileItSeemsToHaveMembers(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		answers []error
		alive   bool
		looks   int
	}{
		{name: "not found at the first look", answers: []error{syscall.ESRCH}, alive: false, looks: 1},
		{name: "gone at the second look", answers: []error{nil, syscall.ESRCH}, alive: false, looks: 2},
		{name: "members at both looks", answers: []error{nil, nil}, alive: true, looks: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := &MergeQueueStore{}
			looks := 0
			store.signalGroup = func(int) error {
				looks++
				if looks > len(tc.answers) {
					return tc.answers[len(tc.answers)-1]
				}
				return tc.answers[looks-1]
			}
			if alive, reason := store.groupAlive(exitedProcessGroup(t)); alive != tc.alive {
				t.Fatalf("groupAlive() = %t, %q; want %t", alive, reason, tc.alive)
			}
			if looks != tc.looks {
				t.Fatalf("the group was looked at %d times, want %d", looks, tc.looks)
			}
		})
	}
}

// The last process of a stage lets go of the hold as it exits, a moment before
// it leaves its process group. A restart that looks at the group in that
// moment sees a member, and looks again before believing it: the group gone at
// the second look is a stage that has stopped.
func TestAStageGroupGoneBetweenTheTwoLooksIsNotRunning(t *testing.T) {
	t.Parallel()

	store := newMergeQueueStore(t, t.TempDir())
	_, generation := heldThenFreed(t, store, exitedProcessGroup(t))
	looks := 0
	store.signalGroup = func(int) error {
		looks++
		if looks == 1 {
			return nil
		}
		return syscall.ESRCH
	}
	running, reason, err := store.StageRunning(mainQueue, generation, MergeQueueStageChecks)
	if err != nil || running {
		t.Fatalf("StageRunning() with the group gone at the second look = %t, %q, %v; want it stopped", running, reason, err)
	}
	if looks < 2 {
		t.Fatalf("the group was looked at %d times, want at least 2", looks)
	}
}

// A group that cannot be found has gone, so the stage is not running. That it
// is not looked at a second time is TestAGroupIsLookedAtAgainOnlyWhileItSeemsToHaveMembers.
func TestAStageGroupThatCannotBeFoundIsGone(t *testing.T) {
	t.Parallel()

	store := newMergeQueueStore(t, t.TempDir())
	_, generation := heldThenFreed(t, store, exitedProcessGroup(t))
	looks := 0
	store.signalGroup = func(int) error { looks++; return syscall.ESRCH }
	running, reason, err := store.StageRunning(mainQueue, generation, MergeQueueStageChecks)
	if err != nil || running {
		t.Fatalf("StageRunning() with no group = %t, %q, %v; want it stopped", running, reason, err)
	}
	if looks < 1 {
		t.Fatal("the group was never looked at")
	}
}

// A group that has members at both looks is a stage still running, and
// nothing is started beside it.
func TestAStageGroupWithMembersAtBothLooksIsRunning(t *testing.T) {
	t.Parallel()

	store := newMergeQueueStore(t, t.TempDir())
	_, generation := heldThenFreed(t, store, exitedProcessGroup(t))
	looks := 0
	store.signalGroup = func(int) error { looks++; return nil }
	running, reason, err := store.StageRunning(mainQueue, generation, MergeQueueStageChecks)
	if err != nil || !running || !strings.Contains(reason, "still has members") {
		t.Fatalf("StageRunning() with members at both looks = %t, %q, %v; want it running", running, reason, err)
	}
	if looks < 2 {
		t.Fatalf("the group was looked at %d times, want at least 2", looks)
	}
}

// A process the stage started that let go of the hold but is still alive in
// its process group keeps the stage running, looked at the real way, and
// nothing is started beside it.
func TestAStageWhoseGroupStillHasALiveMemberIsRunning(t *testing.T) {
	t.Parallel()

	store := newMergeQueueStore(t, t.TempDir())
	member := exec.Command("/bin/sh", "-c", "end=$(( $(date +%s) + 60 )); while [ \"$(date +%s)\" -lt \"$end\" ]; do sleep 1; done")
	member.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := member.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-member.Process.Pid, syscall.SIGKILL); _ = member.Wait() })
	lease, generation := heldThenFreed(t, store, member.Process.Pid)
	running, reason, err := store.StageRunning(mainQueue, generation, MergeQueueStageChecks)
	if err != nil || !running || !strings.Contains(reason, "still has members") {
		t.Fatalf("StageRunning() beside a live member = %t, %q, %v; want it running", running, reason, err)
	}
	var waiting MergeQueueStageRunningError
	if _, err := store.HoldStage(lease, mainQueue, generation, MergeQueueStageChecks); !errors.As(err, &waiting) {
		t.Fatalf("HoldStage() beside a live member = %v, want it refused", err)
	}

	// The whole group is ended, the shell and the sleep it is waiting on. The
	// sleep is reaped by whoever inherits it, so the group is looked at again
	// for a bounded while.
	if err := syscall.Kill(-member.Process.Pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	_ = member.Wait()
	deadline := time.Now().Add(10 * time.Second)
	for {
		running, reason, err = store.StageRunning(mainQueue, generation, MergeQueueStageChecks)
		if err != nil || !running || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil || running {
		t.Fatalf("StageRunning() once the group has ended = %t, %q, %v", running, reason, err)
	}
}
