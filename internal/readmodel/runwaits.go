package readmodel

import (
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// runWait is what a run in flight is waiting on rather than being worked on,
// worked out once here from records the run already keeps, so that the
// dashboard's Running now and Waiting sections and yoyo status's running and
// waiting lines always put a run in the same place and say the same thing about
// it. A run is being worked on only while a live process is doing its work: a
// developer writing, its checks running on this machine, or its review being
// made. Every other run in flight waits, and says on what.
//
// The words are held apart from the work items they name, because the titles
// are read after the runs (Standing.sayWaits); a wait naming other work names
// each item by its title with its identifier once they are.
type runWait struct {
	// what is the wait in words, as a phrase that follows the run's name —
	// "waiting on GitHub's checks (...)", "no process is working on it: ..." —
	// without the items or the time.
	what string
	// items are the work items the wait names, said after what.
	items []string
	// since is when the wait began, where the record says.
	since time.Time
	// sinceSaid is a wait whose words already say since when, or one that is
	// not a wait at all but a run nothing is working on, whose words say what
	// its record holds; no time is added to either.
	sinceSaid bool
}

// waitOf is the wait of one run in flight, read off its record and what the
// reading has already said of it, and nil for a run being worked on. paused is
// a run that holds no developer slot by its record (readRunning's second list).
// diskHeld is the hold on new work for low disk space in words, where it
// stands: no place among the heavy checks is given while it does, so it is
// what a run waiting for one is held by.
func waitOf(state runstate.State, run RunningRun, paused bool, diskHeld string) *runWait {
	if paused {
		switch {
		case state.EpicWait != nil:
			return &runWait{what: "waiting on " + state.EpicWait.Summary(), since: state.EpicWait.Since}
		case state.ReadingGuardWait.Waiting():
			return &runWait{what: "its review is waiting on " + state.ReadingGuardWait.Summary() + "; it is continued once the hold lifts", since: state.ReadingGuardWait.Since}
		case state.DependencyPause != nil:
			return &runWait{what: "waiting on other work it depends on: ", items: append([]string(nil), state.DependencyPause.Blockers...), since: state.UpdatedAt}
		case state.CIWait.Waiting():
			// Once GitHub has answered the run no longer waits on its checks: the
			// harness moves it next. That nothing has yet is the problem said
			// beside this (RunningRun.CIDecided).
			if decided := state.CIWait.Decided; decided != nil {
				return &runWait{what: "GitHub's checks have answered: " + decided.Says + "; nothing has taken the change up yet, and the harness moves it next", since: decided.At}
			}
			return &runWait{what: "waiting on " + strings.Replace(state.CIWait.Summary(), "the forge's checks", "GitHub's checks", 1), since: state.CIWait.PushedAt}
		case state.ForgeWait != nil:
			return &runWait{what: "approved and " + state.ForgeWait.Says(), sinceSaid: true}
		}
		return &runWait{what: "no process is working on it and it holds no developer slot, and its record does not say what it waits on", sinceSaid: true}
	}
	switch {
	case run.NoProcess != "":
		recorded := strings.TrimSpace(string(run.Phase))
		if recorded == "" {
			recorded = "not yet started"
		}
		what := "no process is working on it: " + run.NoProcess + "; recorded as " + recorded
		if run.HoldsNoSlot != "" {
			what += "; it holds no developer slot"
		}
		if run.NoProcessRemedy != "" {
			what += "; " + run.NoProcessRemedy
		}
		return &runWait{what: what, sinceSaid: true}
	case run.HoldsNoSlot != "":
		return &runWait{what: "no process is working on it: " + run.HoldsNoSlot, sinceSaid: true}
	case run.Unrecorded != "":
		return &runWait{what: "not being worked on: " + run.Unrecorded, sinceSaid: true}
	case state.SpendWait != nil:
		return &runWait{what: "waiting on the shared remote: " + state.SpendWait.Summary(), sinceSaid: true}
	case state.InstallWait != nil:
		return &runWait{what: "waiting to try an install step again: " + state.InstallWait.Describe()}
	case state.MachineWaitingOn() != nil:
		return &runWait{what: state.MachineWaitingOn().Describe()}
	case state.Phase == runstate.PhaseChecking && state.CheckStage != nil && state.CheckStage.PermitWait.Waiting():
		permit := state.CheckStage.PermitWait
		what := "waiting on a free place among this machine's heavy checks to run " + permit.Check
		if diskHeld != "" {
			what = "held by the hold on new work for low disk space, which gives no place among this machine's heavy checks while it stands, before it can run " + permit.Check + " (" + diskHeld + ")"
		}
		return &runWait{what: what, since: *permit.Since}
	}
	return nil
}

// DiskHoldReader says the hold on new work for low disk space in a few words,
// such as "follow-up followup-1, the development manager's", or "" where it
// does not stand. It is satisfied by a reader over the product's follow-ups
// (checkrun.ReadDiskHold) in the command line.
type DiskHoldReader interface {
	DiskHeld() string
}

// says is the wait in words, its items named as titles names them, and since
// when in the operator's local time with the zone named, or that the record
// does not say.
func (w *runWait) says(titles *WorkItemTitles) string {
	names := make([]string, 0, len(w.items))
	for _, id := range w.items {
		names = append(names, titles.Name(id))
	}
	said := w.what + strings.Join(names, ", ")
	switch {
	case w.sinceSaid:
		return said
	case w.since.IsZero():
		return said + "; its record does not say since when"
	}
	return said + "; since " + w.since.Local().Format("2006-01-02 15:04 MST")
}

// sayWaits words the wait of every run in flight that has one, once the titles
// are read, into the field every surface prints (RunningRun.Waiting).
func (s *Standing) sayWaits() {
	for _, runs := range [][]RunningRun{s.Running, s.PausedRuns} {
		for index := range runs {
			if wait := runs[index].wait; wait != nil {
				runs[index].Waiting = wait.says(s.Titles)
				runs[index].WaitingSince = wait.since
			}
		}
	}
}

// Waits reports whether the run is waiting rather than being worked on: it
// carries the words of a wait, or the reading found one before wording it.
func (r RunningRun) Waits() bool {
	return r.Waiting != "" || r.wait != nil
}

// BeingWorkedOn is the runs in flight a live process is doing work on, in the
// order the standing holds them: the developer runs and document publications
// on Running that wait on nothing. It is what Running now lists and counts.
func (s Standing) BeingWorkedOn() []RunningRun {
	var working []RunningRun
	for _, run := range s.Running {
		if !run.Waits() {
			working = append(working, run)
		}
	}
	return working
}

// WaitingRuns is every other run in flight: the runs on Running that wait on
// something or have no process working on them, then the runs holding no
// developer slot (PausedRuns). It is what Waiting lists, so no run is in both
// and none is left out.
func (s Standing) WaitingRuns() []RunningRun {
	var waiting []RunningRun
	for _, run := range s.Running {
		if run.Waits() {
			waiting = append(waiting, run)
		}
	}
	return append(waiting, s.PausedRuns...)
}
