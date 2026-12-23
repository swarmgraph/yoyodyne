package readmodel

import (
	"sync"

	"github.com/mason-bryant/yoyodyne/internal/epiccost"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
)

// epicReading is what one status reading has read of the epic records: the
// record of named epics, their progress, the record of refused starts, the
// record of epic passes, and what each epic has cost. Each is read the first
// time it is asked for and handed to every later asker.
//
// A reading asks of them for every open epic, every member, and every entry
// on the Blocked list, and each ask used to read and decode the files again;
// on a product whose record and progress are a few megabytes and whose
// Blocked list holds a hundred entries, that decoding was most of what a
// status reading spent. A reading is one moment, so one read of each answers
// it whole; the next reading reads them afresh.
type epicReading struct {
	mu sync.Mutex
	// reads counts the files' readings, for the test that holds this to one
	// each.
	reads epicReadCounts

	namedRead   bool
	record      epicscope.Record
	recordErr   error
	progressSet bool
	view        epicprogress.View
	viewErr     error
	refusalsSet bool
	refusals    maystart.Refusals
	refusalsErr error
	wakesSet    bool
	wakeRecord  epicwake.Record
	wakesErr    error
	costs       map[string]epicCost
}

// epicReadCounts is how many times each record was read rather than handed
// on.
type epicReadCounts struct {
	named, progress, refusals, wakes, costs int
	// asks is how many times anything was asked of the records, read or not.
	asks int
}

type epicCost struct {
	standing epiccost.Standing
	err      error
}

// oneReading is the records answering one reading from one read of each.
func (e epicRecords) oneReading() epicRecords {
	e.reading = &epicReading{costs: map[string]epicCost{}}
	return e
}

func (r *epicReading) named(e epicRecords) (epicscope.Record, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.namedLocked(e)
}

func (r *epicReading) namedLocked(e epicRecords) (epicscope.Record, error) {
	r.reads.asks++
	if !r.namedRead {
		r.reads.named++
		r.record, r.recordErr = epicscope.Read(e.stateRoot, e.product)
		r.namedRead = true
	}
	return r.record, r.recordErr
}

// progress is the progress read once, for the record this reading read. A
// record the reading did not read itself is read for as it always was.
func (r *epicReading) progress(e epicRecords, record epicscope.Record) (epicprogress.View, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.namedRead || r.recordErr != nil || !sameEpics(record.Epics, r.record.Epics) {
		r.reads.progress++
		return epicprogress.Read(e.stateRoot, e.product, record)
	}
	return r.progressLocked(e)
}

func (r *epicReading) progressLocked(e epicRecords) (epicprogress.View, error) {
	if !r.progressSet {
		r.reads.progress++
		r.view, r.viewErr = epicprogress.Read(e.stateRoot, e.product, r.record)
		r.progressSet = true
	}
	return r.view, r.viewErr
}

// sameEpics reports two readings' epics being one slice: the record this
// reading handed out, passed back.
func sameEpics(a, b []epicscope.Epic) bool {
	if len(a) != len(b) {
		return false
	}
	return len(a) == 0 || &a[0] == &b[0]
}

func (r *epicReading) notStarted(e epicRecords) (maystart.Refusals, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.refusalsSet {
		r.reads.refusals++
		r.refusals, r.refusalsErr = maystart.ReadRefusals(e.stateRoot, e.product)
		r.refusalsSet = true
	}
	return r.refusals, r.refusalsErr
}

func (r *epicReading) wakes(e epicRecords) (epicwake.Record, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.wakesSet {
		r.reads.wakes++
		r.wakeRecord, r.wakesErr = epicwake.Read(e.stateRoot, e.product)
		r.wakesSet = true
	}
	return r.wakeRecord, r.wakesErr
}

// cost is what one naming of an epic has cost, read once for the reading.
func (r *epicReading) cost(e epicRecords, view epicprogress.View, epic epicscope.Epic) (epiccost.Standing, error) {
	key := epic.WorkItemID + "@" + epic.NamedAt.String()
	r.mu.Lock()
	known, read := r.costs[key]
	r.mu.Unlock()
	if read {
		return known.standing, known.err
	}
	standing, err := e.readCost(view, epic)
	r.mu.Lock()
	r.reads.costs++
	r.costs[key] = epicCost{standing: standing, err: err}
	r.mu.Unlock()
	return standing, err
}

// mayStart is the one decision on a start, over the record and progress this
// reading read (maystart.DecideOn).
func (r *epicReading) mayStart(e epicRecords, start maystart.Start) maystart.Decision {
	r.mu.Lock()
	record, recordErr := r.namedLocked(e)
	view, err := maystart.ViewOf(record, recordErr, func() (epicprogress.View, error) { return r.progressLocked(e) })
	r.mu.Unlock()
	return maystart.DecideOn(view, err, start, func(epic epicscope.Epic) (epiccost.Standing, error) {
		return r.cost(e, view, epic)
	})
}
