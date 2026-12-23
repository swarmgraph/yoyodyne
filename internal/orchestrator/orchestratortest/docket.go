package orchestratortest

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// DocketProduct is the product every docket and run store here is opened for.
const DocketProduct domain.ProductID = "yoyodyne"

// StoreDocket is the docket a test reads stopped work from: runstate's
// DocketStore over the run store in the same state root. A stop of a run that
// has a record there is listed from that record as well as from any line, as
// the harness lists it (runstate's DocketStore.List), so a test reads what the
// development manager is shown rather than which lines happen to be written.
//
// It is bound to a state root on first use: to the root of the run store a
// test hands it (Over), so the stops it lists are that store's, and otherwise
// to a fresh root of the test's own.
type StoreDocket struct {
	t testing.TB
	// FailOn refuses every line of one class, for a test about a docket that
	// cannot take one.
	FailOn triage.Class
	// FailOnRun refuses every line about one run, for a test about a docket
	// that cannot take one run's line while it takes the others'.
	FailOnRun string
	docket    *runstate.DocketStore
	runs      *runstate.Store
	root      string
	now       func() time.Time
	// stuckMergeAge is the age past which the docket lists a publication waiting
	// on the forge from its run's record, as the harness's own docket is given
	// triage.stuck_merge_age (runstate's DocketStore.WithStuckMergeAge). Zero is
	// DefaultStuckMergeAge.
	stuckMergeAge time.Duration
}

// DefaultStuckMergeAge is the age a test docket lists a publication waiting on
// the forge past, where the test sets none: the configuration's own default.
const DefaultStuckMergeAge = 2 * time.Hour

// NewStoreDocket is an empty docket, not yet bound to a state root.
func NewStoreDocket(t testing.TB) *StoreDocket { return &StoreDocket{t: t} }

// Over binds the docket to the state root runs keeps its records in, and
// returns it. A docket already bound to another root is a test wiring two
// products' records together, which is refused.
func (d *StoreDocket) Over(runs *runstate.Store) *StoreDocket {
	d.t.Helper()
	if runs == nil {
		return d
	}
	root := stateRootOf(d.t, runs)
	if d.docket != nil {
		if root != d.root {
			d.t.Fatalf("the docket is bound to %s and was handed the run store in %s", d.root, root)
		}
		return d
	}
	d.bind(root, runs)
	return d
}

// Apart binds the docket to a state root of its own, and returns it: a docket
// a test writes to and never reads, kept apart from the run store the test
// reads its stops from.
func (d *StoreDocket) Apart() *StoreDocket {
	d.t.Helper()
	d.bound()
	return d
}

// TB is the test the docket reports its failures to.
func (d *StoreDocket) TB() testing.TB { return d.t }

// Bound reports the docket bound to a state root.
func (d *StoreDocket) Bound() bool { return d.docket != nil }

// At lists the docket against a clock of the test's, for how long each stop
// has waited.
func (d *StoreDocket) At(now func() time.Time) *StoreDocket {
	d.now = now
	if d.docket != nil {
		d.docket = d.docket.WithClock(now)
	}
	return d
}

// StuckMergeAge lists a publication waiting on the forge from its run's record
// once it has waited age, as the harness lists it under the configured
// triage.stuck_merge_age, and returns the docket.
func (d *StoreDocket) StuckMergeAge(age time.Duration) *StoreDocket {
	d.stuckMergeAge = age
	if d.docket != nil {
		d.docket = d.docket.WithStuckMergeAge(d.mergeAge())
	}
	return d
}

func (d *StoreDocket) mergeAge() time.Duration {
	if d.stuckMergeAge == 0 {
		return DefaultStuckMergeAge
	}
	return d.stuckMergeAge
}

// Runs is the run store the docket lists stops from.
func (d *StoreDocket) Runs() *runstate.Store {
	d.bound()
	return d.runs
}

// Store is the durable docket itself.
func (d *StoreDocket) Store() *runstate.DocketStore { return d.bound() }

// Record creates each state's run record, so the docket lists the stops those
// records keep. A run already recorded is refused: a record changes only through
// the run store's own updates, which a test makes itself.
func (d *StoreDocket) Record(states ...runstate.State) {
	d.t.Helper()
	runs := d.Runs()
	for _, state := range states {
		if err := runs.Create(state); err != nil {
			d.t.Fatalf("record run %s: %v", state.RunID, err)
		}
	}
}

func (d *StoreDocket) RecordOnce(entry triage.Entry) (bool, error) {
	if (d.FailOn != "" && entry.Class == d.FailOn) || (d.FailOnRun != "" && entry.RunID == d.FailOnRun) {
		return false, errors.New("the docket is unwritable")
	}
	return d.bound().RecordOnce(entry)
}

func (d *StoreDocket) List() ([]triage.Entry, error) { return d.bound().List() }

func (d *StoreDocket) Lines() ([]triage.Entry, error) { return d.bound().Lines() }

func (d *StoreDocket) Close(closure triage.Closure) (bool, error) { return d.bound().Close(closure) }

func (d *StoreDocket) Decide(closure triage.Closure) (bool, error) {
	return d.bound().Decide(closure)
}

// RecordLine writes one line, failing the test where the store refuses it. A
// line the store finds already written is not a failure.
func (d *StoreDocket) RecordLine(entry triage.Entry) {
	d.t.Helper()
	entry.Closed = nil
	if _, err := d.RecordOnce(entry); err != nil {
		d.t.Fatalf("record the docket line %s: %v", entry.Key, err)
	}
}

// Entries is the latest entry List shows under each key, in the listing's
// order, failing the test where the docket cannot be read. A key carries one
// entry for each stop of its run, newest first; the latest is the stop the key
// stands at, and it is what a decision about the key is recorded against.
func (d *StoreDocket) Entries() []triage.Entry {
	d.t.Helper()
	listed, err := d.List()
	if err != nil {
		d.t.Fatalf("list the docket: %v", err)
	}
	seen := make(map[string]bool, len(listed))
	var latest []triage.Entry
	for _, entry := range listed {
		if !seen[entry.Key] {
			seen[entry.Key] = true
			latest = append(latest, entry)
		}
	}
	return latest
}

// Keys is the key of each entry Entries shows, in its order.
func (d *StoreDocket) Keys() []string {
	d.t.Helper()
	var keys []string
	for _, entry := range d.Entries() {
		keys = append(keys, entry.Key)
	}
	return keys
}

// Entry is the latest entry listed under one key.
func (d *StoreDocket) Entry(key string) (triage.Entry, bool) {
	d.t.Helper()
	index := slices.IndexFunc(d.Entries(), func(entry triage.Entry) bool { return entry.Key == key })
	if index < 0 {
		return triage.Entry{}, false
	}
	return d.Entries()[index], true
}

// Decision is the latest decision recorded about one key, whether or not it
// still holds, about any of the key's stops: the latest the listing joins to an
// entry under the key, which for a stop of a run that has a run record may be on
// that record rather than in the decision log, and otherwise the log's latest
// under the key.
func (d *StoreDocket) Decision(key string) (triage.Closure, bool) {
	d.t.Helper()
	listed, err := d.List()
	if err != nil {
		d.t.Fatalf("list the docket: %v", err)
	}
	var latest *triage.Closure
	for _, entry := range listed {
		if entry.Key == key && entry.Closed != nil && (latest == nil || entry.Closed.ClosedAt.After(latest.ClosedAt)) {
			latest = entry.Closed
		}
	}
	if latest != nil {
		return *latest, true
	}
	// A run whose stops are all settled for good has left the run index, so the
	// listing no longer reads it (docs/designs/stopped-runs-decisions.md,
	// section 6); what settled it is on its record, and is the latest decision
	// about the key wherever it is later than the log's.
	var found triage.Closure
	recorded := d.Decisions()[key]
	if len(recorded) > 0 {
		found = recorded[len(recorded)-1]
	}
	if onRecord, ok := d.recordedDecision(key); ok && (len(recorded) == 0 || onRecord.ClosedAt.After(found.ClosedAt)) {
		return onRecord, true
	}
	return found, len(recorded) > 0
}

// recordedDecision is the decision the record of the key's run keeps about its
// latest stop, for a key that names a run with a record.
func (d *StoreDocket) recordedDecision(key string) (triage.Closure, bool) {
	at := strings.LastIndex(key, ":")
	if at < 0 || d.runs == nil {
		return triage.Closure{}, false
	}
	state, err := d.runs.Load(key[at+1:])
	if err != nil {
		return triage.Closure{}, false
	}
	stop, stopped := state.LatestStop()
	if !stopped {
		return triage.Closure{}, false
	}
	decided, ok := state.StopDecisionOf(stop)
	if !ok {
		return triage.Closure{}, false
	}
	return triage.Closure{
		SchemaVersion: triage.ClosureSchemaVersion,
		Key:           key,
		ProductID:     DocketProduct,
		RunID:         state.RunID,
		WorkItemID:    state.WorkItemID,
		Decision:      decided.Decision,
		Reason:        decided.Reason,
		DecidedBy:     decided.DecidedBy,
		ClosedAt:      decided.DecidedAt,
		RevisitAfter:  decided.RevisitAfter,
		WaitsOn:       decided.WaitsOn,
		Landed:        decided.Landed,
	}, true
}

// Decisions is every decision recorded, by key, in the order they were made.
func (d *StoreDocket) Decisions() map[string][]triage.Closure {
	d.t.Helper()
	closures, err := d.bound().Closures()
	if err != nil {
		d.t.Fatalf("read the docket's decisions: %v", err)
	}
	return closures
}

// Settle records a decision about the entry listed under one key, at a moment
// the caller names, because what a build does about a settled key turns on when
// it was settled.
func (d *StoreDocket) Settle(key, decision string, at time.Time) {
	d.t.Helper()
	d.settle(key, decision, at, time.Time{})
}

// WaitOn settles one entry with a decision that holds only until the moment it
// names, which is what waiting on a forge is.
func (d *StoreDocket) WaitOn(key string, at, revisitAfter time.Time) {
	d.t.Helper()
	d.settle(key, "wait", at, revisitAfter)
}

func (d *StoreDocket) settle(key, decision string, at, revisitAfter time.Time) {
	d.t.Helper()
	entry, found := d.Entry(key)
	if !found {
		d.t.Fatalf("no docket entry keyed %s is listed to settle", key)
	}
	recorded, err := d.Decide(triage.Closure{
		SchemaVersion: triage.ClosureSchemaVersion,
		Key:           key,
		ProductID:     DocketProduct,
		RunID:         entry.RunID,
		WorkItemID:    entry.WorkItemID,
		Decision:      decision,
		DecidedBy:     "the development manager in conversation chat-0123456789abcdef",
		ClosedAt:      at,
		RevisitAfter:  revisitAfter,
	})
	if err != nil || !recorded {
		d.t.Fatalf("settle %s with %s = %t, %v", key, decision, recorded, err)
	}
}

// ClearLines removes every line the docket has written, leaving the decisions
// and the run records, for a test about a stop whose line was never written.
func (d *StoreDocket) ClearLines() {
	d.t.Helper()
	if err := os.Remove(d.bound().Path()); err != nil && !errors.Is(err, os.ErrNotExist) {
		d.t.Fatalf("remove the docket's lines: %v", err)
	}
}

func (d *StoreDocket) bound() *runstate.DocketStore {
	d.t.Helper()
	if d.docket == nil {
		root := d.t.TempDir()
		runs, err := runstate.NewStore(root, DocketProduct)
		if err != nil {
			d.t.Fatalf("NewStore() error = %v", err)
		}
		d.bind(root, runs)
	}
	return d.docket
}

func (d *StoreDocket) bind(root string, runs *runstate.Store) {
	d.t.Helper()
	docket, err := runstate.NewDocketStore(root, DocketProduct)
	if err != nil {
		d.t.Fatalf("NewDocketStore() error = %v", err)
	}
	if d.now != nil {
		docket = docket.WithClock(d.now)
	}
	docket = docket.WithStuckMergeAge(d.mergeAge())
	d.docket, d.runs, d.root = docket, runs, root
}

// stateRootOf is the state root a run store keeps its records under: the root
// whose product directory holds the store's own.
func stateRootOf(t testing.TB, runs *runstate.Store) string {
	t.Helper()
	product := filepath.Dir(runs.Root())
	for root := filepath.Dir(product); root != filepath.Dir(root); root = filepath.Dir(root) {
		if home.ProductDirectory(root, string(DocketProduct)) == product {
			return root
		}
	}
	t.Fatalf("the run store in %s is not product %s's under any state root", runs.Root(), DocketProduct)
	return ""
}
