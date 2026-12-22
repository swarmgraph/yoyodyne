package director

import (
	"context"
	"fmt"
	"io"
	"time"
)

// Interval is how often the watch reads every factory.
const Interval = time.Minute

// LeaseFile is the watch's lease, under DirectoryName: one watch per machine.
const LeaseFile = "watch.lease"

// LogFile is where the watch says what it is doing, under DirectoryName.
const LogFile = "watch.log"

// Watch is the director's watch: plain code that reads every factory and
// tells the operator when one stops or starts again, and when the decisions
// a factory lists as waiting on him grow. Nothing in it asks a provider
// anything.
type Watch struct {
	Reader Reader
	Load   func(home string) (Config, error)
	Tell   func(ctx context.Context, config Config, line string) (bool, []string)
	Zone   *time.Location
	Log    io.Writer
}

// Pass is one reading: list the projects, read every covered factory, compare
// each with what alerts.json says the operator was last told, tell him what
// has changed, and write alerts.json back. The first pass after a restart is
// the same as any other, which is what keeps a restart from repeating an alert
// or missing one: what was told before it is in the file, and every factory is
// read again before anything is told.
func (w Watch) Pass(ctx context.Context) error {
	listing, err := w.Reader.Projects(ctx)
	if err != nil {
		return err
	}
	config, err := w.Load(listing.Home)
	if err != nil {
		return err
	}
	before, err := LoadAlerts(listing.Home)
	if err != nil {
		return err
	}
	covered, _ := Cover(listing, config)
	factories := w.Reader.ReadAll(ctx, covered)
	next, messages := before.Plan(factories, w.Reader.now(), w.zone())
	for _, message := range messages {
		told, problems := w.Tell(ctx, config, message.Line)
		for _, problem := range problems {
			w.logf("%s", problem)
		}
		if !told {
			next.Untold(before, message)
			w.logf("not told, so the next reading tries again: %s", message.Line)
			continue
		}
		w.logf("told: %s", message.Line)
	}
	return SaveAlerts(listing.Home, next)
}

func (w Watch) zone() *time.Location {
	if w.Zone != nil {
		return w.Zone
	}
	return time.Local
}

func (w Watch) logf(format string, args ...any) {
	if w.Log == nil {
		return
	}
	fmt.Fprintf(w.Log, "%s director watch: %s\n", stamp(w.Reader.now(), w.zone()), fmt.Sprintf(format, args...))
}
