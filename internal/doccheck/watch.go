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

// Watch is the supervisor's resident that checks documents after each
// landing. It remembers only, in memory, the head it last saw: a harness that
// was down while changes landed checks none of them, and the documents they
// touched are simply behind and listed as needs review.
type Watch struct {
	Git   doccoverage.Git
	Every time.Duration
	// Checker builds the checker for one look, so it reads the configuration
	// and the documents as they are then. An error is said and nothing is
	// checked.
	Checker func() (Checker, error)
	Log     func(format string, args ...any)

	mu       sync.Mutex
	seen     string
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
	if w.seen == "" || w.seen == head {
		w.seen = head
		return
	}
	landings, err := w.Git.FirstParents(ctx, w.seen, head)
	w.seen = head
	if err != nil {
		w.log("could not read what landed: %v", err)
		return
	}
	if len(landings) > MaxLandingsAtOnce {
		landings = landings[len(landings)-MaxLandingsAtOnce:]
	}
	if len(landings) == 0 {
		return
	}
	checker, err := w.Checker()
	if err != nil {
		w.log("checks nothing after this landing: %v", err)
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
			if err != nil {
				w.log("stopped checking the documents after %s: %v", short(landing), err)
				continue
			}
			if len(checks) > 0 {
				w.log("checked %d document(s) after %s", len(checks), short(landing))
			}
		}
	}()
}

func (w *Watch) log(format string, args ...any) {
	if w.Log != nil {
		w.Log(Name+": "+format, args...)
	}
}
