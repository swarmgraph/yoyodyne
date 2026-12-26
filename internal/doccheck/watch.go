package doccheck

import (
	"context"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// Name is what the supervisor calls the watch among its residents.
const Name = "document check"

const (
	// DefaultWatchEvery is how often the watch asks where the target branch
	// stands. A landing waits at most this long for its checks to start.
	DefaultWatchEvery = 30 * time.Second
	// MaxLandingsAtOnce bounds how many landings found at one look are
	// checked. Older ones are left behind the code, listed as needs review,
	// rather than made up all at once.
	MaxLandingsAtOnce = 5
)

// Landings keeps, outside the process, the last landing the watch finished
// with. The record of document checks keeps it (landing.go).
type Landings interface {
	// LastLanding is the landing last kept, and false where none is.
	LastLanding() (string, bool, error)
	KeepLanding(commit string, at time.Time) error
}

// Watch is the supervisor's resident that checks documents after each
// landing. It keeps the last landing it finished with in Kept, so a
// supervisor that restarts, as it does when it moves onto a new build a
// minute after a landing, carries on from there and checks every landing
// since, at most MaxLandingsAtOnce of them, before it takes new ones. Where
// nothing has been kept yet, it starts from where the target branch stands.
type Watch struct {
	Git   doccoverage.Git
	Every time.Duration
	// Checker builds the checker for one look, so it reads the configuration
	// and the documents as they are then. An error is said and nothing is
	// checked.
	Checker func() (Checker, error)
	// Kept keeps the last landing finished with. Nil keeps it in memory only,
	// so a restart starts from where the target branch stands.
	Kept Landings
	Log  func(format string, args ...any)

	mu       sync.Mutex
	seen     string
	started  bool
	looked   time.Time
	checking bool
}

func (w *Watch) Name() string { return Name }

// Look checks the landings since the head it last saw, when the branch has
// moved and no check is under way. The checks run beside the supervisor's
// loop, so a slow provider never holds it up, and end with ctx.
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
	head, err := w.Git.Head(ctx)
	if err != nil {
		w.log("could not read where the target branch stands: %v", err)
		return
	}
	if !w.started {
		w.started = true
		w.seen = w.lastKept()
	}
	if w.seen == "" || w.seen == head {
		if w.seen == "" {
			w.keep(head)
		}
		w.seen = head
		return
	}
	landings, err := w.Git.FirstParents(ctx, w.seen, head)
	w.seen = head
	if err != nil {
		w.log("could not read what landed: %v", err)
		w.keep(head)
		return
	}
	if len(landings) > MaxLandingsAtOnce {
		landings = landings[len(landings)-MaxLandingsAtOnce:]
	}
	if len(landings) == 0 {
		w.keep(head)
		return
	}
	checker, err := w.Checker()
	if err != nil {
		w.log("checks nothing after this landing: %v", err)
		w.keep(head)
		return
	}
	w.checking = true
	go func() {
		defer func() {
			w.mu.Lock()
			w.checking = false
			w.mu.Unlock()
		}()
		for _, landing := range landings {
			if ctx.Err() != nil {
				return
			}
			checks, err := checker.CheckLanding(ctx, landing)
			// A check ended by the supervisor stopping is not finished with, so
			// the next start checks this landing again.
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				w.log("stopped checking the documents after %s: %v", short(landing), err)
			} else if len(checks) > 0 {
				w.log("checked %d document(s) after %s", len(checks), short(landing))
			}
			w.keep(landing)
		}
	}()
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
