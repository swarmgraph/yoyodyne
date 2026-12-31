package doccheck

import (
	"context"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Name is what the supervisor calls the watch among its residents.
const Name = "document check"

const (
	// DefaultWatchEvery is how often the watch asks where the target branch
	// stands. A landing waits at most this long for its round to start.
	DefaultWatchEvery = 30 * time.Second
	// RoundEvery is how long the watch waits, with nothing landed, before it
	// makes another round, so documents a busy hour left behind the code are
	// checked in a quiet one rather than waiting for the daily pass.
	RoundEvery = time.Hour
)

// Landings keeps, outside the process, the last landing the watch finished
// with. The record of document checks keeps it (landing.go).
type Landings interface {
	// LastLanding is the landing last kept, and false where none is.
	LastLanding() (string, bool, error)
	KeepLanding(commit string, at time.Time) error
}

// Watch is the supervisor's resident that checks documents in rounds
// (round.go). It makes a round at the newest commit when the target branch has
// moved, at its first look after the harness starts, and once RoundEvery has
// passed with no round, and never two at once: a landing found while a round
// runs is taken by the next one. It keeps the last landing a round finished
// with in Kept, so a supervisor that restarts, as it does when it moves onto a
// new build a minute after a landing, asks the questions about contradictions
// for every landing since. Where nothing has been kept yet, it starts from
// where the target branch stands. A round the operator's pause stopped leaves
// the last landing where it was, and the first round after the pause lifts
// takes every landing since.
type Watch struct {
	Git   doccoverage.Git
	Every time.Duration
	// Checker builds the checker for one round, so it reads the configuration
	// and the documents as they are then. An error is said and nothing is
	// checked.
	Checker func() (Checker, error)
	// Kept keeps the last landing finished with. Nil keeps it in memory only,
	// so a restart starts from where the target branch stands.
	Kept Landings
	// Moving, where wired, is read before each look: while the state is being
	// moved to the new home, or whether it is cannot be read, no round starts
	// and the last landing seen stays where it was, so the first look after the
	// move takes every landing made during it.
	Moving runstate.MovingReader
	// Pause, where wired, is read while a round the operator's pause stopped is
	// still owed, so that round is made as soon as the pause lifts. What stops a
	// call is the budget's own question as the call starts, never this.
	Pause budget.PauseReader
	// After, where wired, is what else each round does at the commit it was made
	// at, once the checks have ended or where none could be made.
	After func(ctx context.Context, head string)
	Log   func(format string, args ...any)

	held runstate.MovingHold
	mu   sync.Mutex
	// seen is the last landing finished with, and tried the commit of the last
	// round made. They differ while owed says the operator's pause stopped that
	// round, whose landings the next one takes again.
	seen     string
	tried    string
	owed     bool
	started  bool
	looked   time.Time
	rounded  time.Time
	checking bool
}

func (w *Watch) Name() string { return Name }

// Look makes a round when one is due and none is under way. The round runs
// beside the supervisor's loop, so a slow provider never holds it up, and
// ends with ctx.
func (w *Watch) Look(ctx context.Context, now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	every := w.Every
	if every <= 0 {
		every = DefaultWatchEvery
	}
	if w.checking || (!w.looked.IsZero() && now.Sub(w.looked) < every) {
		return
	}
	w.looked = now
	if w.held.Holds(w.Moving, "a round of checks was", w.log) {
		return
	}
	head, err := w.Git.Head(ctx)
	if err != nil {
		w.log("could not read where the target branch stands: %v", err)
		return
	}
	first := !w.started
	if first {
		w.started = true
		w.seen = w.lastKept()
		w.tried = w.seen
	}
	var landings []string
	if w.seen != "" && w.seen != head {
		if landings, err = w.Git.FirstParents(ctx, w.seen, head); err != nil {
			w.log("could not read what landed, so asks nothing about contradictions for it: %v", err)
			landings = nil
		}
	}
	moved := w.seen != head
	lifted := w.owed && !w.Pause.Read().Held
	if !first && w.tried == head && !lifted && now.Sub(w.rounded) < RoundEvery {
		return
	}
	before := w.seen
	w.seen, w.tried, w.owed, w.rounded = head, head, false, now
	checker, err := w.Checker()
	if err != nil {
		w.log("checks nothing at %s: %v", short(head), err)
		if moved {
			w.keep(head)
		}
		if w.After != nil {
			w.checking = true
			go func() {
				defer w.ended()
				w.After(ctx, head)
			}()
		}
		return
	}
	w.checking = true
	go func() {
		defer w.ended()
		checks, err := checker.CheckRound(ctx, head, landings)
		// A round ended by the supervisor stopping is not finished with, so
		// the next start asks about these landings again.
		if ctx.Err() != nil {
			return
		}
		paused := budget.PausedBy(err) != nil
		if paused {
			w.mu.Lock()
			w.owed = true
			if before != "" {
				w.seen = before
			}
			w.mu.Unlock()
		}
		if err != nil {
			w.log("stopped the round of checks at %s: %v", short(head), err)
		} else if len(checks) > 0 {
			w.log("checked %d document(s) at %s", len(checks), short(head))
		}
		// A round made only because an hour passed found the branch where
		// it was kept, so there is nothing new to keep.
		// A round the pause stopped has not finished with its landings, except
		// where none was kept before it: the next starts from this one.
		if moved && (!paused || before == "") {
			w.keep(head)
		}
		if w.After != nil {
			w.After(ctx, head)
		}
	}()
}

// ended lets the next round start.
func (w *Watch) ended() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.checking = false
}

// lastKept is the landing kept by an earlier start, empty where none is or it
// cannot be read, which starts from where the target branch stands.
func (w *Watch) lastKept() string {
	if w.Kept == nil {
		return ""
	}
	commit, found, err := w.Kept.LastLanding()
	if err != nil {
		w.log("could not read the last landing checked, so starts from where the target branch stands: %v", err)
		return ""
	}
	if !found {
		return ""
	}
	return commit
}

// keep records commit as the last landing finished with. A failure is said:
// the next start then carries on from an earlier landing, or from where the
// target branch stands.
func (w *Watch) keep(commit string) {
	if w.Kept == nil {
		return
	}
	if err := w.Kept.KeepLanding(commit, time.Now()); err != nil {
		w.log("could not keep %s as the last landing checked: %v", short(commit), err)
	}
}

func (w *Watch) log(format string, args ...any) {
	if w.Log != nil {
		w.Log(Name+": "+format, args...)
	}
}
