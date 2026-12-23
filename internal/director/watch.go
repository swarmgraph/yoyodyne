package director

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"
)

// Interval is how often the watch reads every factory.
const Interval = time.Minute

// LeaseFile is the watch's lease, under DirectoryName: one watch per machine.
const LeaseFile = "watch.lease"

// LogFile is where the watch says what it is doing, under DirectoryName.
const LogFile = "watch.log"

// PassWait is how long one reading waits for the factories' reads before it
// goes on without those still running. A read still running is not cut short:
// it goes on, up to ReadLimit, and the reading after it finishes takes its
// answer. Meanwhile the factory is shown as still being read, so one slow
// factory neither holds back what the watch tells about the others nor is
// alerted on for being slow.
const PassWait = 30 * time.Second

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
	// Wait is PassWait where left zero.
	Wait time.Duration

	// reads is what this watch is reading: each factory's read still running,
	// and its last finished reading. It is kept in this process only, never
	// written anywhere, and gone when the watch stops.
	reads *watchReads
}

type watchReads struct {
	ctx     context.Context
	cancel  context.CancelFunc
	slots   chan struct{}
	mu      sync.Mutex
	running map[string]*watchRead
	last    map[string]Factory
	group   sync.WaitGroup
}

// watchRead is one factory's read, which may run across several readings.
type watchRead struct {
	since   time.Time
	done    chan struct{}
	factory Factory
}

// Pass is one reading: list the projects, read every covered factory, compare
// each with what alerts.json says the operator was last told, tell him what
// has changed, and write alerts.json back. The first pass after a restart is
// the same as any other, which is what keeps a restart from repeating an alert
// or missing one: what was told before it is in the file, and every factory is
// read again before anything is told.
func (w *Watch) Pass(ctx context.Context) error {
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
	factories := w.read(ctx, covered)
	for _, factory := range factories {
		if factory.State == StillReading {
			w.logf("%s is still being read, since %s; %s", factory.ID, stamp(factory.ReadingSince, w.zone()), lastReading(factory, w.zone()))
		}
	}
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

// read starts a read for every covered factory not already being read, waits
// up to Wait for them all, and answers each factory's finished reading, or for
// one still running, the factory as still being read with its last reading.
// At most AtOnce factories are read at once, across readings.
func (w *Watch) read(ctx context.Context, projects []Project) []Factory {
	if w.reads == nil {
		readCtx, cancel := context.WithCancel(ctx)
		w.reads = &watchReads{
			ctx: readCtx, cancel: cancel,
			slots:   make(chan struct{}, w.Reader.atOnce()),
			running: map[string]*watchRead{},
			last:    map[string]Factory{},
		}
	}
	reads := w.reads
	pending := make([]*watchRead, len(projects))
	reads.mu.Lock()
	for index, project := range projects {
		read := reads.running[project.ID]
		if read == nil {
			read = &watchRead{since: w.Reader.now(), done: make(chan struct{})}
			reads.running[project.ID] = read
			reads.group.Add(1)
			go func() {
				defer reads.group.Done()
				defer close(read.done)
				select {
				case reads.slots <- struct{}{}:
				case <-reads.ctx.Done():
					read.factory = Factory{ID: project.ID, State: NotReadable, StateSays: NotReadable.Words(), Why: "the watch stopped before it was read", ReadAt: w.Reader.now()}
					return
				}
				defer func() { <-reads.slots }()
				read.factory = w.Reader.Read(reads.ctx, project)
			}()
		}
		pending[index] = read
	}
	reads.mu.Unlock()
	timer := time.NewTimer(w.wait())
	defer timer.Stop()
	expired := false
	for _, read := range pending {
		if expired {
			break
		}
		select {
		case <-read.done:
		case <-timer.C:
			expired = true
		case <-ctx.Done():
			expired = true
		}
	}
	factories := make([]Factory, len(projects))
	reads.mu.Lock()
	defer reads.mu.Unlock()
	for index, read := range pending {
		id := projects[index].ID
		select {
		case <-read.done:
			delete(reads.running, id)
			reads.last[id] = read.factory
			factories[index] = read.factory
			continue
		default:
		}
		still := Factory{
			ID: id, State: StillReading, StateSays: StillReading.Words(),
			Why:          fmt.Sprintf("its status command is still running; it is allowed %s before the factory is shown as not readable", w.Reader.limit()),
			ReadAt:       w.Reader.now(),
			ReadingSince: read.since,
		}
		if last, ok := reads.last[id]; ok {
			still.LastState, still.LastReadAt = last.State, last.ReadAt
		}
		factories[index] = still
	}
	return factories
}

// Stop ends every read still running and waits for each to finish, so a watch
// that stops or moves onto a new build leaves no factory command behind it.
func (w *Watch) Stop() {
	if w.reads == nil {
		return
	}
	w.reads.cancel()
	w.reads.group.Wait()
}

// lastReading says what a factory still being read was last read as.
func lastReading(factory Factory, zone *time.Location) string {
	if factory.LastReadAt.IsZero() {
		return "the watch has no earlier reading of it"
	}
	return fmt.Sprintf("its last reading, at %s, was %s", stamp(factory.LastReadAt, zone), factory.LastState.Words())
}

func (w *Watch) wait() time.Duration {
	if w.Wait > 0 {
		return w.Wait
	}
	return PassWait
}

func (w *Watch) zone() *time.Location {
	if w.Zone != nil {
		return w.Zone
	}
	return time.Local
}

func (w *Watch) logf(format string, args ...any) {
	if w.Log == nil {
		return
	}
	fmt.Fprintf(w.Log, "%s director watch: %s\n", stamp(w.Reader.now(), w.zone()), fmt.Sprintf(format, args...))
}
