package readmodel

import (
	"fmt"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/epiccost"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// What a surface that builds the standing every few seconds keeps between its
// builds, so a build over records nothing has written since the last one
// decodes nothing.
//
// The dashboard builds the standing every ten seconds. Each build decoded every
// run record two or three times, the sweep log nine times, and the cost log
// once for every open epic, which on a product with eight thousand runs took
// about thirty seconds and kept most of a core busy; pricing every run of
// every named epic, ended ones included, was the largest part once the rest
// was kept. What each build says is unchanged: a run record is kept only while
// its file is the one decoded, a log only while it is the same file grown by
// appending, and a run's price only while every file it was read from is
// unchanged (runstate/keptreading.go and runstate/keptlogs.go say why that is
// enough to tell), so every build still reads what is on disk at the moment
// it reads it.

// KeptReadings is what one surface keeps between its builds of the standing
// over one product. The zero value is ready to use, and it is safe for
// concurrent builds. A nil one keeps nothing, and every build reads every
// record again.
//
// What it holds is bounded by the work in flight rather than by every run the
// product has had (docs/decisions/kept-run-records-are-bounded-by-work-in-flight.md):
// a run still in progress is kept whole, an ended run as its file's stamp and
// what the standing reads of it (runstate.RecordMemo), and the cost log as its
// lines charged to a branch review call. The sweep log is kept whole, because
// the standing reads every entry of it (runstate/keptlogs.go says why).
type KeptReadings struct {
	runs   runstate.RecordMemo
	sweeps runstate.KeptSweepLog
	spend  runstate.KeptSpendLog
	// reports, handlings, sessions and docket are the report pile, what
	// became of each report, the watch log and the triage docket, each kept
	// while its files are unchanged.
	reports   keptFile[[]report.Report]
	handlings keptFile[[]report.Handling]
	sessions  keptFile[[]runstate.WatchTransition]
	docket    keptFile[[]triage.Entry]

	// said is when SayHolding last wrote its line.
	saidMu sync.Mutex
	said   time.Time
}

// RunRecordsHeld is how many run records k holds whole, which are the runs
// not yet ended, and how many as their file's stamp with only what the
// standing reads of them.
func (k *KeptReadings) RunRecordsHeld() (whole, stamps int) {
	if k == nil {
		return 0, 0
	}
	return k.runs.Holding()
}

// holdingInterval is how often at most SayHolding writes its line.
const holdingInterval = time.Hour

// SayHolding writes one line to log saying how many run records k holds whole
// and how many as stamps, at most once an hour, so a return of what the
// decision bounding these records ruled out — memory growing with every run —
// is visible in the surface's own log. It reports whether it wrote the line.
func (k *KeptReadings) SayHolding(log io.Writer, now time.Time) bool {
	if k == nil || log == nil {
		return false
	}
	k.saidMu.Lock()
	defer k.saidMu.Unlock()
	if !k.said.IsZero() && now.Sub(k.said) < holdingInterval {
		return false
	}
	k.said = now
	whole, stamps := k.RunRecordsHeld()
	fmt.Fprintf(log, "%s: run records the status picture holds whole, for runs not yet ended: %d; held as file stamps with only what the picture shows, for runs that have ended: %d\n", now.Local().Format("2006-01-02 15:04 MST"), whole, stamps)
	return true
}

// RunRecordsDecoded is how many run records builds through k have read from
// disk rather than taken from what was kept.
func (k *KeptReadings) RunRecordsDecoded() int {
	if k == nil {
		return 0
	}
	return k.runs.Decoded()
}

// RunsPriced is how many runs builds through k have priced from their records
// and logs, for the cost of a named epic, rather than taken from what was kept.
func (k *KeptReadings) RunsPriced() int {
	if k == nil {
		return 0
	}
	return k.runs.Priced()
}

// SweepBytesDecoded and SpendBytesDecoded are how many bytes of the sweep log
// and the cost log builds through k have decoded.
func (k *KeptReadings) SweepBytesDecoded() int64 {
	if k == nil {
		return 0
	}
	return k.sweeps.DecodedBytes()
}

func (k *KeptReadings) SpendBytesDecoded() int64 {
	if k == nil {
		return 0
	}
	return k.spend.DecodedBytes()
}

// RememberingRuns is store reading its run records through what k keeps, for
// a caller that reads them beside a standing built through k, such as the
// history `yoyo status` lists, so each record is decoded once between them.
func (k *KeptReadings) RememberingRuns(store *runstate.Store) *runstate.Store {
	if k == nil || store == nil {
		return store
	}
	return store.Remembering(&k.runs)
}

// TakeUpSavedRuns fills what k keeps of the run records with the ended runs
// the store's saved copy holds (runstate/savedrunrecords.go), for a command
// that runs once and so has kept nothing yet, such as `yoyo status`. A record
// whose file has changed since is still decoded from its file. It reports how
// many it took, and why it took none where the copy could not be used.
func (k *KeptReadings) TakeUpSavedRuns(store *runstate.Store) (int, error) {
	if k == nil {
		return 0, nil
	}
	return k.runs.TakeUpSaved(store)
}

// SaveRuns writes the ended runs k keeps to the store's saved copy where they
// changed since it was taken up, so the next command decodes only what changed
// after this one. It is called once the readings through k are done.
func (k *KeptReadings) SaveRuns(store *runstate.Store) (bool, error) {
	if k == nil {
		return false, nil
	}
	return k.runs.SaveTo(store)
}

// Over is sources reading through what k keeps: the run store's records, the
// sweep log, and, for the cost of each named epic, the run records and the
// cost log. Every source it does not recognise is left as it is.
func (k *KeptReadings) Over(sources Sources) Sources {
	if k == nil {
		return sources
	}
	remember := func(source any) (*runstate.Store, bool) {
		store, ok := source.(*runstate.Store)
		if !ok || store == nil {
			return nil, false
		}
		return store.Remembering(&k.runs), true
	}
	if store, ok := remember(sources.Runs); ok {
		sources.Runs = store
	}
	if store, ok := remember(sources.Stoppages); ok {
		sources.Stoppages = store
	}
	if store, ok := remember(sources.Gates); ok {
		sources.Gates = store
	}
	if log, ok := sources.Sweeps.(*runstate.SweepStore); ok && log != nil {
		sources.Sweeps = keptSweeps{log, &k.sweeps}
	}
	if log, ok := sources.Passes.(*runstate.SweepStore); ok && log != nil {
		sources.Passes = keptSweeps{log, &k.sweeps}
	}
	if records, ok := sources.Epics.(epicRecords); ok {
		records.kept = k
		records.stamps = runstate.NewFileStamps()
		sources.Epics = records
	}
	if pile, ok := sources.Reports.(*runstate.ReportStore); ok && pile != nil {
		sources.Reports = keptReports{pile, k}
	}
	if log, ok := sources.Sessions.(*runstate.WatchStore); ok && log != nil {
		sources.Sessions = keptSessions{log, k}
	}
	if docket, ok := sources.Docket.(*runstate.DocketStore); ok && docket != nil {
		sources.Docket = keptDocket{docket, k}
	}
	return sources
}

// OverEpicLimits is sources reading what each open epic with a spending limit
// has cost through what k keeps, and no other epic's cost at all, for a reader
// that shows no cost: the scheduler's reading of which events owe a role a pass.
// The events are worked out from where each epic stands, which its limit is part
// of, and while the cost beside a limit cannot be read no event is owed anybody;
// the cost of an epic with no limit, or of one that ended, changes nothing but
// the cost line. Every other source is read as it was.
func (k *KeptReadings) OverEpicLimits(sources Sources) Sources {
	if k == nil {
		return sources
	}
	if records, ok := sources.Epics.(epicRecords); ok {
		records.kept, records.limitsOnly = k, true
		records.stamps = runstate.NewFileStamps()
		sources.Epics = records
	}
	return sources
}

// keptFile is what one whole reading of a few files said, kept while every one
// of them is unchanged, or still absent. These logs are read whole and parsed
// whole, so a change anywhere in one reads it again; what is saved is every
// build over logs nothing wrote to.
type keptFile[T any] struct {
	mu     sync.Mutex
	stamps []fileState
	value  T
	held   bool
	// reads is how many times the files were read rather than taken from what
	// was kept.
	reads int
}

type fileState struct {
	stamp runstate.FileStamp
	found bool
}

// read is the kept reading where the files at paths are unchanged since it
// was taken, and otherwise read, kept where it read without error. The stamps
// are taken before the read, so a file changed between the two is read again
// next time.
func (k *keptFile[T]) read(paths []string, read func() (T, error)) (T, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	stamps := make([]fileState, 0, len(paths))
	stamped := true
	for _, path := range paths {
		stamp, found, err := runstate.StampFile(path)
		stamped = stamped && err == nil
		stamps = append(stamps, fileState{stamp, found})
	}
	if stamped && k.held && unchanged(k.stamps, stamps) {
		return k.value, nil
	}
	k.reads++
	value, err := read()
	k.held = err == nil && stamped
	k.stamps, k.value = stamps, value
	return value, err
}

// unchanged reports two stampings of the same files agreeing on every file.
func unchanged(was, now []fileState) bool {
	if len(was) != len(now) {
		return false
	}
	for index := range was {
		if was[index].found != now[index].found || (now[index].found && !was[index].stamp.Same(now[index].stamp)) {
			return false
		}
	}
	return true
}

// keptReports is the report pile and its handlings read through k.
type keptReports struct {
	pile *runstate.ReportStore
	kept *KeptReadings
}

func (r keptReports) List() ([]report.Report, error) {
	reports, err := r.kept.reports.read([]string{r.pile.Path()}, r.pile.List)
	return slices.Clone(reports), err
}

func (r keptReports) Handlings() ([]report.Handling, error) {
	handlings, err := r.kept.handlings.read([]string{r.pile.HandlingPath()}, r.pile.Handlings)
	return slices.Clone(handlings), err
}

// keptSessions is the watch log read through k.
type keptSessions struct {
	log  *runstate.WatchStore
	kept *KeptReadings
}

func (s keptSessions) List() ([]runstate.WatchTransition, error) {
	transitions, err := s.kept.sessions.read([]string{s.log.Path()}, s.log.List)
	return slices.Clone(transitions), err
}

// Sessions is the watch log as k keeps it, read whole only where it changed
// since a reading through k last read it, for a caller beside a standing built
// through k, such as the line `yoyo status` writes about the session choosing
// work. A nil k reads the log.
func (k *KeptReadings) Sessions(log *runstate.WatchStore) ([]runstate.WatchTransition, error) {
	if k == nil || log == nil {
		if log == nil {
			return nil, nil
		}
		return log.List()
	}
	return keptSessions{log, k}.List()
}

// keptDocket is the triage docket, its entries and the decisions that closed
// them, read through k.
type keptDocket struct {
	docket *runstate.DocketStore
	kept   *KeptReadings
}

func (d keptDocket) List() ([]triage.Entry, error) {
	entries, err := d.kept.docket.read([]string{d.docket.Path(), d.docket.ClosurePath()}, d.docket.List)
	return slices.Clone(entries), err
}

// LogsRead is how many times builds through k read the report pile, its
// handlings, the watch log or the docket whole, rather than taking what was kept.
func (k *KeptReadings) LogsRead() int {
	if k == nil {
		return 0
	}
	count := func(reads *int, mu *sync.Mutex) int {
		mu.Lock()
		defer mu.Unlock()
		return *reads
	}
	return count(&k.reports.reads, &k.reports.mu) + count(&k.handlings.reads, &k.handlings.mu) + count(&k.sessions.reads, &k.sessions.mu) + count(&k.docket.reads, &k.docket.mu)
}

// keptSweeps is the sweep log listed through what was kept of it. The
// standing's two sweep sources are one log under the state root, so they keep
// one reading of it.
type keptSweeps struct {
	log  *runstate.SweepStore
	kept *runstate.KeptSweepLog
}

func (s keptSweeps) List() ([]runstate.Sweep, []runstate.UnreadableSweep, error) {
	return s.log.ListKept(s.kept)
}

// cost is epiccost.Read over the run records and the cost log as k keeps them:
// of the cost log, only the lines charged to a branch review call, which are
// the only lines a named epic's cost reads (epiccost.SpendPrices).
func (k *KeptReadings) cost(e epicRecords, view epicprogress.View, epic epicscope.Epic) (epiccost.Standing, error) {
	store, err := runstate.NewStore(e.stateRoot, e.product)
	if err != nil {
		return epiccost.Standing{}, fmt.Errorf("open the run records: %w", err)
	}
	spends, err := runstate.NewSpendStore(e.stateRoot, e.product)
	if err != nil {
		return epiccost.Standing{}, fmt.Errorf("open the cost log: %w", err)
	}
	log, err := spends.ReadBranchReviewsKept(&k.spend)
	if err != nil {
		return epiccost.Standing{}, fmt.Errorf("read the cost log: %w", err)
	}
	wakes, err := e.wakes()
	if err != nil {
		return epiccost.Standing{}, err
	}
	return epiccost.ReadFromWakes(store.Remembering(&k.runs).StampingWith(e.stamps), log, wakes, view, epic), nil
}
