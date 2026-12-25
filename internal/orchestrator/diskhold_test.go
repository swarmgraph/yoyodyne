package orchestrator

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/diskspace"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/followup/checkrun"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// lowDisk is a disk whose free space a test sets, read by the pull and by the
// check for enough space free alike.
type lowDisk struct {
	mu   sync.Mutex
	free int64
}

func (d *lowDisk) set(free int64) { d.mu.Lock(); d.free = free; d.mu.Unlock() }

func (d *lowDisk) Read() diskspace.Reading {
	d.mu.Lock()
	defer d.mu.Unlock()
	return diskspace.Reading{Disks: []diskspace.Disk{{Places: []string{diskspace.NameOfKey(diskspace.KeyState)}, Free: d.free, Key: diskspace.KeyState}}}
}

func (d *lowDisk) environment() checkrun.Environment {
	return checkrun.Environment{
		DiskFolders: []diskspace.Place{{Name: diskspace.NameOfKey(diskspace.KeyState), Path: "/state", Key: diskspace.KeyState}},
		DiskLevel:   40 << 30,
		DiskFree:    func(diskspace.Place) diskspace.Reading { return d.Read() },
	}
}

// onDisk is the harness's pull reading disk, with a hold level of 20 GiB.
func onDisk(harness *scheduleHarness, disk *lowDisk) func(context.Context) (Pull, error) {
	return func(ctx context.Context) (Pull, error) {
		pull, err := harness.open(ctx)
		pull.DiskSpace, pull.DiskHoldFree = disk, 20<<30
		return pull, err
	}
}

// Under the hold level the pull places the hold on new work with its
// follow-up, once, and starts nothing; the empty slot is recorded as the hold
// on new work, the development manager's to move, which is no defect. Free
// space back above the hold level but under the warning level keeps the hold;
// at the warning level the check runner's round releases it, says why, and
// work starts again.
func TestBelowTheHoldLevelNothingStartsUntilTheWarningLevelIsFree(t *testing.T) {
	t.Parallel()

	harness := newScheduleHarness(readyItems("yoyodyne-one")...)
	var startedAt []int
	harness.run = func(h *scheduleHarness, id string) (Outcome, error) {
		h.mu.Lock()
		startedAt = append(startedAt, h.sleeps)
		h.mu.Unlock()
		return h.complete(id), nil
	}
	disk := &lowDisk{free: 10 << 30}
	const aboveHoldAt, warningAt = 5, 30
	harness.onSleep = func(_ *scheduleHarness, sleeps int) bool {
		switch sleeps {
		case aboveHoldAt:
			disk.set(30 << 30)
		case warningAt:
			disk.set(45 << 30)
		}
		return sleeps < 60
	}
	store := followUpStore(t)
	sessions := &recordedSessions{}
	scheduler := Scheduler{Open: onDisk(harness, disk), Watching: true, Sleep: harness.sleep, besideTurns: harness.beside, Sessions: sessions, Now: harness.clock,
		FollowUps: &checkrun.Runner{Store: store, Environment: disk.environment()}}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}

	if len(startedAt) != 1 || startedAt[0] < warningAt || startedAt[0] > warningAt+int(checkrun.DefaultCommandInterval/time.Minute) {
		t.Fatalf("started after polls %v; want one run, within one check interval of the disk reaching the warning level at %d", startedAt, warningAt)
	}
	if len(schedule.DiskHoldPlaced) != 1 || !strings.Contains(schedule.DiskHoldPlaced[0], "has 10.0 GB free") {
		t.Fatalf("placed = %q, want the hold placed once, saying the disk and its free space", schedule.DiskHoldPlaced)
	}
	kept, err := store.List()
	if err != nil || len(kept) != 1 {
		t.Fatalf("follow-ups = %+v, %v; want the hold's one", kept, err)
	}
	passed := kept[0]
	if holds := passed.Holds(); len(holds) != 1 || holds[0] != checkrun.HoldID(checkrun.HoldLowDiskSpace, diskspace.KeyState) {
		t.Fatalf("follow-up holds %v, want the disk hold on the state directory", holds)
	}
	if passed.Owner != ownership.MoverDevelopmentManager || passed.State != followup.StatePassed || passed.ToManagerAt.Sub(passed.CreatedAt) != 4*time.Hour {
		t.Fatalf("follow-up = %+v, want the development manager's, priority 0 deadlines, passed", passed)
	}
	if len(schedule.FollowUpReleased) != 1 || !strings.Contains(schedule.FollowUpReleased[0], "at least the warning level free") {
		t.Fatalf("released = %q, want the release said with why", schedule.FollowUpReleased)
	}
	blocked, ok := sessions.entered(runstate.WatchBlocked)
	if !ok || !strings.Contains(blocked.reason, "new work is held for low disk space") {
		t.Fatalf("blocked transition = %+v, %t; want the hold said for status and the channel", blocked, ok)
	}
	if _, ok := releasedTransition(sessions); !ok {
		t.Fatal("the release was not recorded for status and the channel")
	}
	var held *runstate.EmptySlots
	for _, note := range emptySlotNotes(sessions) {
		if note.Hold == ownership.DiskSpaceHold {
			held = &note
			break
		}
	}
	if held == nil || held.Cause != ownership.EmptySlotHold {
		t.Fatalf("empty slot notes = %+v, want one recording the hold on new work for low disk space", emptySlotNotes(sessions))
	}
	owner := ownership.Resolve(ownership.KindEmptySlot, ownership.Record{EmptySlot: held.Cause, Hold: held.Hold})
	if owner.Owner != ownership.MoverDevelopmentManager {
		t.Fatalf("empty slot owner = %+v, want the development manager's, not an entry left unclassified", owner)
	}
}

// A scheduler that starts finds the hold an earlier one placed standing, with
// its follow-up open, even with the disk back above the hold level, and starts
// nothing and places nothing new. The development manager closing the
// follow-up with a reason releases it.
func TestARestartFindsTheDiskHoldStanding(t *testing.T) {
	t.Parallel()

	harness := newScheduleHarness(readyItems("yoyodyne-one")...)
	started := 0
	harness.run = func(h *scheduleHarness, id string) (Outcome, error) { started++; return h.complete(id), nil }
	disk := &lowDisk{free: 30 << 30}
	store := followUpStore(t)
	written, err := store.Add(checkrun.HoldFollowUp(checkrun.HoldID(checkrun.HoldLowDiskSpace, diskspace.KeyState),
		checkrun.EnvironmentCheck(followup.EnvironmentDiskSpaceFree, diskspace.KeyState), nil, harness.clock()))
	if err != nil {
		t.Fatal(err)
	}
	const closedAt = 8
	harness.onSleep = func(h *scheduleHarness, sleeps int) bool {
		if sleeps == closedAt {
			if _, err := store.Close(written.ID, followup.ClosedByOwner, "the development manager freed space by hand", h.clock()); err != nil {
				t.Error(err)
			}
		}
		return sleeps < 12
	}
	scheduler := Scheduler{Open: onDisk(harness, disk), Watching: true, Sleep: harness.sleep, besideTurns: harness.beside, Now: harness.clock,
		FollowUps: &checkrun.Runner{Store: store, Environment: disk.environment()}}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.DiskHoldPlaced) != 0 {
		t.Fatalf("placed = %q, want the standing hold found rather than another placed", schedule.DiskHoldPlaced)
	}
	if started != 1 || harness.sleeps < closedAt {
		t.Fatalf("started %d runs; want none until the follow-up was closed, and one after", started)
	}
	if len(schedule.FollowUpReleased) != 1 || !strings.Contains(schedule.FollowUpReleased[0], "freed space by hand") {
		t.Fatalf("released = %q, want the release said with the closing reason", schedule.FollowUpReleased)
	}
}

// The hold stops the harness starting work and never stops it closing work
// that has already landed, as no hold on new work does: a conversation-carried
// item whose document landed is closed on the held pull, by a drain and a
// watching session alike, with nothing started.
func TestAConversationsItemWhoseDesignLandedIsClosedWhileTheDiskHoldStands(t *testing.T) {
	t.Parallel()

	for _, watching := range []bool{false, true} {
		t.Run(fmt.Sprintf("watching=%t", watching), func(t *testing.T) {
			t.Parallel()
			landed := architectItemLanded()
			harness := newScheduleHarness(landed, beads.WorkItem{ID: "yoyodyne-one", Title: "Ready work", Status: "open", Priority: 2})
			started := 0
			harness.run = func(h *scheduleHarness, id string) (Outcome, error) { started++; return h.complete(id), nil }
			harness.onSleep = func(_ *scheduleHarness, sleeps int) bool { return sleeps < 1 }
			sweep := &landedOnPull{harness: harness, landed: map[string]bool{landed.ID: true}}
			harness.landings = sweep
			disk := &lowDisk{free: 10 << 30}
			scheduler := Scheduler{Open: onDisk(harness, disk), Watching: watching, Sleep: harness.sleep, besideTurns: harness.beside, Now: harness.clock,
				FollowUps: &checkrun.Runner{Store: followUpStore(t), Environment: disk.environment()}}
			schedule, err := scheduler.Schedule(context.Background())
			if err != nil {
				t.Fatalf("Schedule() error = %v", err)
			}
			if started != 0 || len(schedule.DiskHoldPlaced) != 1 {
				t.Fatalf("started %d runs, placed %q; want the hold placed and nothing started", started, schedule.DiskHoldPlaced)
			}
			if len(schedule.Landed) != 1 || schedule.Landed[0].WorkItemID != landed.ID || sweep.settles < 1 {
				t.Fatalf("landed = %#v after %d sweeps, want the item closed although new work was held", schedule.Landed, sweep.settles)
			}
		})
	}
}
