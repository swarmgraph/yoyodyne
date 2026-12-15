package runstate

// The developer slot a run taken up again holds, from the moment it is taken
// up, and giving it back when the take-up goes no further.
//
// A run whose worker is gone, or whose slot the harness released for that
// worker (SlotRelease), holds no developer slot by HoldsDeveloperSlotNow. When
// a process takes such a run up again (Store.AdoptWithin), the run holds a slot
// again only once its record names the new worker attempt. If that waited for
// the worker's first save, the reservation lock was let go with the run still
// counted free, and a fresh start in another process could reserve the slot and
// claim its number in between: two developers in one slot at a capacity of
// one. So AdoptWithin counts the slot and writes the new attempt to the record
// before it lets go of the reservation lock (recordAdoption), and every other
// reservation, which reads the records under that lock, counts the run from
// then on.
//
// A take-up can still go no further: the run is not one that can be taken up
// from its record, or something is refused before the run is under way. A run
// that held no slot before it was taken up then gives the slot back through the
// run store, in one write that records why (adoptionAbandoned): a SlotRelease
// against the attempt that took it up, which HoldsDeveloperSlotNow reads as
// holding none. That happens when the lease AdoptWithin handed over is let go
// before anything was written to the run in this process after the take-up
// (Lease.Release), or when the caller says why (Lease.Abandon). A run that held
// a slot before it was taken up — one whose worker could not be shown gone, or
// one stopped for a redeploy — is left counted as it was, and the harness's
// release of runs with no live worker settles it as it would have.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// pendingAdoptions is, for each run lease this process took a run up under
// with a slot to give back, the worker attempt that took it, keyed by the stamp
// beside the lease. An entry is removed by the first write of the run this
// process makes after the take-up (adoptionWentOn), which is the run going on,
// and by the give-back itself.
var pendingAdoptions = struct {
	sync.Mutex
	byHolder map[string]int
}{byHolder: map[string]int{}}

// pendingAdoption is the slot a lease returned by AdoptWithin gives back if it
// is let go before the run goes on.
type pendingAdoption struct {
	store   *Store
	runID   string
	holder  string
	attempt int
}

// adoptionWentOn marks the run as gone on after its take-up: a write of it by
// this process, so letting go of its lease no longer gives its slot back.
func (s *Store) adoptionWentOn(runID string) {
	holder, err := s.holderPath(runID)
	if err != nil {
		return
	}
	pendingAdoptions.Lock()
	defer pendingAdoptions.Unlock()
	delete(pendingAdoptions.byHolder, holder)
}

// recordAdoption writes the attempt that has just taken the run up to its
// record, under the reservation lock the caller holds, and marks the slot to be
// given back if the take-up goes no further and the run held no slot before it
// (heldBefore). It hands back the run as written, which is the copy the
// caller's later saves are made from.
//
// The write is a whole save of the record as stored, which writes the worker
// this process holds the lease as (workerToWrite) and moves no revision, so a
// copy the caller read before the take-up saves as it did before. A narrow
// update landing between the read and the save is read again, a few times.
func (s *Store) recordAdoption(lease *Lease, state State, heldBefore bool) (State, error) {
	var written State
	var err error
	for try := 0; try < 3; try++ {
		if written, err = s.Load(state.RunID); err != nil {
			break
		}
		worker := *state.Worker
		written.Worker = &worker
		if err = s.Save(written); err == nil {
			break
		}
		var stale StaleRunError
		if !errors.As(err, &stale) {
			break
		}
	}
	if err != nil {
		return State{}, fmt.Errorf("record on run %s the attempt that took it up again, which holds its developer slot: %w", state.RunID, err)
	}
	if heldBefore || lease.holder == "" {
		return written, nil
	}
	pendingAdoptions.Lock()
	pendingAdoptions.byHolder[lease.holder] = state.Worker.Attempt
	pendingAdoptions.Unlock()
	lease.adoption = &pendingAdoption{store: s, runID: state.RunID, holder: lease.holder, attempt: state.Worker.Attempt}
	return written, nil
}

// adoptionLetGo is why a take-up's slot is given back when its lease is let go
// with nothing said.
const adoptionLetGo = "it let go of the run without writing anything to it"

// giveBack gives the slot back, where the run has not gone on since it was
// taken up. Its context is never the caller's: a take-up stopped by a shutdown
// is one more that should not hold a slot.
func (p *pendingAdoption) giveBack(why string) error {
	pendingAdoptions.Lock()
	attempt, pending := pendingAdoptions.byHolder[p.holder]
	delete(pendingAdoptions.byHolder, p.holder)
	pendingAdoptions.Unlock()
	if !pending || attempt != p.attempt {
		return nil
	}
	if _, err := p.store.Update(context.Background(), p.runID, adoptionAbandoned{Attempt: p.attempt, Why: why, At: time.Now()}); err != nil {
		return fmt.Errorf("give back the developer slot of run %s, which was taken up again and then let go before it was under way: %w", p.runID, err)
	}
	return nil
}

// Abandon gives back the developer slot a run took up again holds, saying why
// the take-up went no further, and lets go of the lease. It gives nothing back
// where the run held a slot before it was taken up, or where this process has
// written to the run since, which is the run going on. On any other lease it is
// Release.
func (l *Lease) Abandon(why string) error {
	if l == nil {
		return nil
	}
	var gave error
	if pending := l.adoption; pending != nil && l.file != nil {
		l.adoption = nil
		why = strings.TrimSuffix(strings.TrimSpace(why), ".")
		if why == "" {
			why = adoptionLetGo
		}
		gave = pending.giveBack(why)
	}
	return errors.Join(gave, l.Release())
}

// adoptionAbandoned gives back the developer slot of a run whose take-up went
// no further, by releasing it for the attempt that took it up, with why. It
// changes nothing on a run another attempt has taken since, one that holds no
// slot by its record, or one already released for that attempt.
type adoptionAbandoned struct {
	Attempt int
	Why     string
	At      time.Time
}

func (u adoptionAbandoned) apply(state *State) (bool, error) {
	if !state.Status.InFlight() || !state.HoldsDeveloperSlot() || state.Worker == nil || state.Worker.Attempt != u.Attempt ||
		state.SlotRelease.releasesWorker(state.Worker) {
		return false, nil
	}
	release := SlotRelease{At: u.At.UTC(), Slot: state.RecordedSlot(), WorkerAttempt: u.Attempt}
	slot := "the developer slot it took"
	if release.Slot != 0 {
		slot = fmt.Sprintf("developer slot %d", release.Slot)
	}
	release.Says = fmt.Sprintf("The harness gave back %s at %s because the process that took the run up again, as attempt %d, went no further with it: %s. The run keeps its claim, branch and worktree, and takes a slot again when a repair or a continuation picks it up.",
		slot, u.At.Local().Format(personTime), u.Attempt, u.Why)
	state.SlotRelease = &release
	return true, nil
}
