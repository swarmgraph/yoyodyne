package orchestrator

// The hold on new work for low disk space (docs/designs/low-disk-space.md,
// section 4).
//
// At a pull, where the disk with least free space among those the factory uses
// has less free than execution.disk_hold_free_gib, the scheduler places the hold
// the harness places for an environment cause: a hold named by the kind disk
// and the key of the folder whose disk is low, written in the same act as its
// follow-up through checkrun.HoldFollowUp, the code the harness's other holds
// use. The follow-up is the development manager's, counts as priority 0 for its
// deadlines, and is checked by the environment check for enough space free,
// which passes at the warning level rather than the hold level.
//
// The hold keeps no record of its own: it stands for exactly as long as its
// follow-up is open (checkrun.ReadDiskHold). So a scheduler that starts finds it
// standing, the check runner ending the follow-up lifts it, and the development
// manager closing the follow-up with a reason lifts it too. While it stands the
// pull starts nothing and records the hold on new work as why a free slot is
// empty, and no place is given to a heavy check (DiskHoldPermits). Runs already
// going carry on, and the merge queue, worked beside the pull, goes on landing.

import (
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/diskspace"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/followup/checkrun"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// ScheduleDiskSpace reads free space on the disks the factory uses. It is
// satisfied by a reader over diskspace.Read with the factory's folders.
type ScheduleDiskSpace interface {
	Read() diskspace.Reading
}

// diskHold reports the hold on new work for low disk space standing at this
// pull, placing it first where the disk is under the hold level and none
// stands. last is the hold as the previous pull found it, kept so a hold
// lifted by its follow-up being closed is said once, with the reason.
func (s Scheduler) diskHold(schedule *Schedule, session *watchSession, pull Pull, last *checkrun.DiskHold) (checkrun.DiskHold, bool) {
	schedule.DiskHeld = ""
	if s.FollowUps == nil {
		return checkrun.DiskHold{}, false
	}
	standing, held, err := s.FollowUps.DiskHold()
	if err != nil {
		schedule.FollowUpProblem = fmt.Sprintf("whether new work is held for low disk space could not be read in full: %v", err)
	}
	if held {
		*last = standing
		schedule.DiskHeld = standing.Says()
		return standing, true
	}
	s.diskHoldEnded(schedule, session, last)
	if pull.DiskSpace == nil || pull.DiskHoldFree <= 0 {
		return checkrun.DiskHold{}, false
	}
	disk, found := pull.DiskSpace.Read().Lowest()
	if !found || disk.Free >= pull.DiskHoldFree || disk.Key == "" {
		return checkrun.DiskHold{}, false
	}
	hold := checkrun.HoldID(checkrun.HoldLowDiskSpace, disk.Key)
	check := checkrun.EnvironmentCheck(followup.EnvironmentDiskSpaceFree, disk.Key)
	written, err := s.FollowUps.Attach(checkrun.HoldFollowUp(hold, check, nil, s.now()))
	if err != nil {
		// The disk is low whether or not the follow-up could be written, so this
		// pull starts nothing either way; the next pull tries to write it again.
		schedule.FollowUpProblem = fmt.Sprintf("the follow-up for the hold on new work for low disk space could not be written, so this pull starts nothing and the next one tries again: %v", err)
		unwritten := checkrun.DiskHold{Hold: hold, Key: disk.Key, Since: s.now()}
		schedule.DiskHeld = unwritten.Says()
		return unwritten, true
	}
	placed := checkrun.DiskHold{Hold: hold, Key: disk.Key, FollowUp: written.ID, Since: written.CreatedAt}
	*last = placed
	said := fmt.Sprintf("new work is held: the disk holding %s has %s free, under the %s level below which new work is held (execution.disk_hold_free_gib); the hold lifts once it has the warning level free, and follow-up %s is the development manager's",
		disk.Holds(), runstate.SayDiskBytes(disk.Free), runstate.SayDiskBytes(pull.DiskHoldFree), written.ID)
	schedule.DiskHoldPlaced = append(schedule.DiskHoldPlaced, said)
	if s.Log != nil {
		fmt.Fprintln(s.Log, said)
	}
	schedule.DiskHeld = placed.Says()
	return placed, true
}

// diskHoldEnded says a hold the last pull found standing that no longer
// stands: released by the check runner (said in followUpRound), or closed by
// its owner or whoever waits on it with a reason, said here.
func (s Scheduler) diskHoldEnded(schedule *Schedule, session *watchSession, last *checkrun.DiskHold) {
	if last.FollowUp == "" {
		*last = checkrun.DiskHold{}
		return
	}
	ended := *last
	*last = checkrun.DiskHold{}
	closed, err := s.FollowUps.Load(ended.FollowUp)
	if err != nil || closed.State != followup.StateClosed || closed.Closed == nil {
		return
	}
	s.release(schedule, session, fmt.Sprintf("runs are being started again: the follow-up for the hold on new work for low disk space was closed by its %s at %s: %s",
		closed.Closed.By, localTime(closed.Closed.At), closed.Closed.Reason))
}

// diskHoldAccount is the hold on new work for low disk space keeping the free
// slots empty. It is a hold on new work with an open follow-up, which the rule
// on empty slots beside ready work exempts.
func (a slotAccount) diskHoldAccount(said string) *runstate.EmptySlots {
	account := a.unread(ownership.EmptySlotHold, "new work is held, so nothing is started into a free slot: "+said)
	account.Hold = ownership.DiskSpaceHold
	return account
}
