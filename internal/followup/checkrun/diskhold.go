package checkrun

// The hold on new work for low disk space, as its follow-up records it
// (docs/designs/low-disk-space.md, section 4).
//
// The hold keeps no record of its own. The scheduler places it by writing its
// follow-up, and it stands for exactly as long as that follow-up is open: the
// check runner ending it when the disk has the warning level free, or the
// development manager closing it with a reason, is what lifts it. So every
// reader of the hold — the scheduler's pull, the places for heavy checks, and
// `yoyo status` — reads it here from the follow-ups, and a process that has just
// started finds it standing exactly as the one that placed it left it.

import (
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/diskspace"
	"github.com/mason-bryant/yoyodyne/internal/followup"
)

// Lister reads every kept follow-up. It is satisfied by
// *runstate.FollowUpStore.
type Lister interface {
	List() ([]followup.FollowUp, error)
}

// DiskHold is the hold on new work for low disk space standing: the hold, the
// key of the folder whose disk was low, its follow-up, and when it was placed.
type DiskHold struct {
	Hold     string
	Key      string
	FollowUp string
	Since    time.Time
}

// ReadDiskHold is the hold for low disk space where its follow-up is open. A
// list that could not be read whole still answers from what it read.
func ReadDiskHold(list Lister) (DiskHold, bool, error) {
	if list == nil {
		return DiskHold{}, false, nil
	}
	kept, err := list.List()
	for _, standing := range kept {
		if standing.State != followup.StateOpen {
			continue
		}
		for _, held := range standing.Holds() {
			if kind, key, _ := strings.Cut(held, ":"); kind == HoldLowDiskSpace {
				return DiskHold{Hold: held, Key: key, FollowUp: standing.ID, Since: standing.CreatedAt}, true, nil
			}
		}
	}
	return DiskHold{}, false, err
}

// Says is the hold in plain words: what is held, since when, what lifts it, and
// who owns its follow-up. It changes only when the hold does, so a session
// saying it at every pull says it once.
func (h DiskHold) Says() string {
	return fmt.Sprintf("new work is held for low disk space: the disk holding %s had less free than execution.disk_hold_free_gib at %s, so no developer run starts and no heavy check is given a place until it has the warning level free (execution.disk_low_free_gib); the harness checks every %s, and the development manager owns follow-up %s and may close it with a reason to release the hold",
		diskspace.NameOfKey(h.Key), h.Since.Local().Format("Jan 2 15:04 MST"), spanSaid(DefaultCommandInterval), h.FollowUp)
}

func spanSaid(span time.Duration) string {
	if minutes := int(span / time.Minute); minutes > 0 && span%time.Minute == 0 {
		return fmt.Sprintf("%d minutes", minutes)
	}
	return span.String()
}
