package director

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"
)

// Interval is the longest the watch's loop sleeps between readings. A reading
// reads only the factories that are due (ReadEvery, ReadAgainAfter) and takes
// the answer of any read still running, so waking this often costs a factory
// nothing.
const Interval = time.Minute

// ReadEvery is how long after a factory's reading ended the watch reads it
// again. A healthy factory's `yoyo status --json` costs its tracker store a few
// seconds of work, so reading it once a minute slowed the factory's own
// listings; the interval is fixed in code because it is set by that cost, which
// is the same for every factory (docs/designs/director.md, section 2).
const ReadEvery = 5 * time.Minute

// ReadAgainAfter is how long after a reading that first finds a factory out of
// Working or Idle the watch reads it again: that is the second of the two
// readings in a row (Readings) it takes before telling the operator, so a stop
// is still told about a minute after it is first seen.
const ReadAgainAfter = time.Minute

// WatchCaller is the words the watch hands a factory's `yoyo status`, through
// OnBehalfOfVariable, for its tracker call record.
const WatchCaller = "the director's watch"

// LeaseFile is the watch's lease, under DirectoryName: one watch per machine.
const LeaseFile = "watch.lease"

// LogFile is where the watch says what it is doing, under DirectoryName.
const LogFile = "watch.log"

// PassWait is how long one reading waits for the factories' reads before it
// goes on without those still running. A read still running is not cut short:
// it goes on, up to ReadLimit, and the reading after it finishes takes its
// answer. Meanwhile the factory keeps the state it was last judged in for
// alerting, so one slow factory neither holds back what the watch tells about
// the others nor is alerted on for being slow; it is judged Not readable only
// once its read runs past ReadLimit (docs/designs/director.md, section 12).
const PassWait = 30 * time.Second

// Watch is the director's watch: plain code that reads every factory and
// tells the operator when one stops or starts again, and when the decisions
// a factory lists as waiting on him grow. Nothing in a reading asks a provider
// anything; the AI director's turns it wakes (Wake) run beside the readings.
type Watch struct {
	Reader Reader
	Load   func(home string) (Config, error)
	Tell   func(ctx context.Context, config Config, line string) (bool, []string)
	Zone   *time.Location
	Log    io.Writer
	// Wait is PassWait where left zero.
	Wait time.Duration
	// Every and Again are ReadEvery and ReadAgainAfter where left zero, which
	// is everywhere but a test of the watch's own loop: the interval is fixed
	// in code and no configuration reaches it.
	Every, Again time.Duration
	// Wake, where set, notices after each reading what the AI director is
	// woken for, and starts its turns (aiwake.go). Nothing in a reading waits
	// on it.
	Wake *Waker
	// waitsWhole is nil except in a test, which uses it to have a reading wait
	// for a factory's read to finish however long it takes, so what the test
	// checks does not depend on how busy the machine is.
	waitsWhole func(id string) bool

	// due is when each factory is next to be read, set from when its latest
	// reading ended. Like reads it is held in this process only: a restarted
	// watch reads every factory on its first reading.
	due map[string]time.Time

	// reads is each factory's read still running. It is held in this process
	// only, so that no factory has two reads at once, and is never written
	// anywhere or shown.
	reads *watchReads
}

type watchReads struct {
	ctx     context.Context
	cancel  context.CancelFunc
	slots   chan struct{}
	mu      sync.Mutex
	running map[string]*watchRead
	group   sync.WaitGroup
}

// watchRead is one factory's read, which may run across several readings.
type watchRead struct {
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
	factories, unread := w.read(ctx, covered)
	next, messages := before.Plan(factories, w.Reader.now(), w.zone())
	// A factory whose read is still running, or that is not due to be read
	// yet, is in no reading this time, so its entry is carried forward as it
	// was: it keeps the state it was last judged in, and nothing is told about
	// it.
	for _, id := range unread {
		if entry, ok := before.Factories[id]; ok {
			next.Factories[id] = entry
		}
	}
	w.schedule(before, factories)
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
	if err := SaveAlerts(listing.Home, next); err != nil {
		return err
	}
	if w.Wake != nil {
		w.Wake.Notice(ctx, w.Reader, listing.Home, next)
	}
	return nil
}

// schedule sets when each factory just read is next due: ReadAgainAfter after
// its reading ended where that reading put it in a state worth telling and the
// reading before did not (or there was none), and ReadEvery otherwise.
func (w *Watch) schedule(before Alerts, factories []Factory) {
	if w.due == nil {
		w.due = map[string]time.Time{}
	}
	for _, factory := range factories {
		after := orDefault(w.Every, ReadEvery)
		if FirstSeenOut(before.Factories[factory.ID].Seen, factory.State) {
			after = orDefault(w.Again, ReadAgainAfter)
		}
		w.due[factory.ID] = factory.ReadAt.Add(after)
	}
}

// FirstSeenOut reports a reading that finds a factory in a state worth telling
// where the reading before found it in none ("" where there was none), which
// is the one reading after which a factory is read again in ReadAgainAfter
// rather than ReadEvery. A factory that stays stopped, and one leaving the
// earlier home, are read every ReadEvery. The watch and the one dashboard both
// judge by it, so the dashboard reads a factory no more often than the watch.
func FirstSeenOut(previous, state State) bool {
	return alerting(state) && !alerting(previous) && previous != EarlierHome
}

// Next is how long the watch's loop waits before its next reading: until the
// earliest factory is due, and never longer than Interval, so a read still
// running and a factory newly listed are taken up within a minute.
func (w *Watch) Next() time.Duration {
	wait := Interval
	now := w.Reader.now()
	for _, at := range w.due {
		// A time already past is a factory this reading started, whose
		// answer is taken up within Interval.
		if until := at.Sub(now); until > 0 && until < wait {
			wait = until
		}
	}
	return max(wait, time.Second)
}

// read starts a read for every covered factory that is due and not already
// being read, waits up to Wait for those and any still running, and answers
// each finished reading, in the order given, and the ids of the factories in
// no reading this time: those whose read is still running and those not due
// yet. At most AtOnce factories are read at once, across readings.
func (w *Watch) read(ctx context.Context, all []Project) ([]Factory, []string) {
	if w.reads == nil {
		readCtx, cancel := context.WithCancel(ctx)
		w.reads = &watchReads{
			ctx: readCtx, cancel: cancel,
			slots:   make(chan struct{}, w.Reader.atOnce()),
			running: map[string]*watchRead{},
		}
	}
	reads := w.reads
	now := w.Reader.now()
	var projects []Project
	var unread []string
	covered := map[string]bool{}
	reads.mu.Lock()
	for _, project := range all {
		covered[project.ID] = true
		_, running := reads.running[project.ID]
		if due, scheduled := w.due[project.ID]; !running && scheduled && now.Before(due) {
			unread = append(unread, project.ID)
			continue
		}
		projects = append(projects, project)
	}
	for id := range w.due {
		if !covered[id] {
			delete(w.due, id)
		}
	}
	pending := make([]*watchRead, len(projects))
	for index, project := range projects {
		read := reads.running[project.ID]
		if read == nil {
			read = &watchRead{done: make(chan struct{})}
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
	for index, read := range pending {
		if w.waitsWhole != nil && w.waitsWhole(projects[index].ID) {
			select {
			case <-read.done:
			case <-ctx.Done():
			}
			continue
		}
		if expired {
			continue
		}
		select {
		case <-read.done:
		case <-timer.C:
			expired = true
		case <-ctx.Done():
			expired = true
		}
	}
	var factories []Factory
	reads.mu.Lock()
	defer reads.mu.Unlock()
	for index, read := range pending {
		id := projects[index].ID
		select {
		case <-read.done:
			delete(reads.running, id)
			factories = append(factories, read.factory)
		default:
			unread = append(unread, id)
		}
	}
	return factories, unread
}

// Stop ends every read still running and waits for each to finish, so a watch
// that stops or moves onto a new build leaves no factory command behind it.
func (w *Watch) Stop() {
	if w.Wake != nil {
		w.Wake.Stop()
	}
	if w.reads == nil {
		return
	}
	w.reads.cancel()
	w.reads.group.Wait()
}

func (w *Watch) wait() time.Duration { return orDefault(w.Wait, PassWait) }

func orDefault(set, otherwise time.Duration) time.Duration {
	if set > 0 {
		return set
	}
	return otherwise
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
