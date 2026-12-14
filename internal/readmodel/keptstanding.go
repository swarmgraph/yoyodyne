package readmodel

import (
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/epiccost"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// What a surface that builds the standing every few seconds keeps between its
// builds, so a build over records nothing has written since the last one
// decodes nothing.
//
// The dashboard builds the standing every ten seconds. Each build decoded every
// run record two or three times, the sweep log nine times, and the cost log
// once for every open epic, which on a product with eight thousand runs took
// about thirty seconds and kept most of a core busy. What each build says is
// unchanged: a run record is kept only while its file is the one decoded, and
// a log only while it is the same file grown by appending
// (runstate/keptreading.go and runstate/keptlogs.go say why that is enough to
// tell), so every build still reads what is on disk at the moment it reads it.

// KeptReadings is what one surface keeps between its builds of the standing
// over one product. The zero value is ready to use, and it is safe for
// concurrent builds. A nil one keeps nothing, and every build reads every
// record again.
type KeptReadings struct {
	runs   runstate.RecordMemo
	sweeps runstate.KeptSweepLog
	spend  runstate.KeptSpendLog
}

// RunRecordsDecoded is how many run records builds through k have read from
// disk rather than taken from what was kept.
func (k *KeptReadings) RunRecordsDecoded() int {
	if k == nil {
		return 0
	}
	return k.runs.Decoded()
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
		sources.Epics = records
	}
	return sources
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

// cost is epiccost.Read over the run records and the cost log as k keeps them.
func (k *KeptReadings) cost(e epicRecords, view epicprogress.View, epic epicscope.Epic) (epiccost.Standing, error) {
	store, err := runstate.NewStore(e.stateRoot, e.product)
	if err != nil {
		return epiccost.Standing{}, fmt.Errorf("open the run records: %w", err)
	}
	spends, err := runstate.NewSpendStore(e.stateRoot, e.product)
	if err != nil {
		return epiccost.Standing{}, fmt.Errorf("open the cost log: %w", err)
	}
	log, err := spends.ReadKept(&k.spend)
	if err != nil {
		return epiccost.Standing{}, fmt.Errorf("read the cost log: %w", err)
	}
	return epiccost.ReadFrom(e.stateRoot, e.product, store.Remembering(&k.runs), log, view, epic)
}
