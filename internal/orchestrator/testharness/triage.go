package testharness

import (
	"errors"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// StoreDocket is the docket the tests read stopped work from: runstate's
// DocketStore over the run records in the same state root
// (orchestratortest.StoreDocket).
type StoreDocket = orchestratortest.StoreDocket

// NewStoreDocket is an empty docket, bound to a state root on first use.
func NewStoreDocket(t testing.TB) *StoreDocket { return orchestratortest.NewStoreDocket(t) }

const (
	DocketedRunID = "run-0123456789abcdef0123456789abcdef"
	DocketedItem  = "yoyodyne-task"
	DocketedTitle = "Slack thread headers carry the item's title"
)

// DocketedTriage is the configuration a docket is built against in these tests,
// and DocketedCaps the ceilings assembled from it — the same ones the guards are
// refused against, which is the whole point of the docket reporting them.
var (
	DocketedTriage = config.Triage{
		StuckMergeAge:       config.Duration(2 * time.Hour),
		ReviewRoundsCap:     4,
		RepairGrantAttempts: 2,
	}
	DocketedCaps = orchestrator.TriageCaps(config.Execution{IntegrationRetriesBeforeReconciliation: 1}, DocketedTriage)
)

// DocketerOverStore is a docket over a real run store, reading the same two
// durable records the triage guards spend: the item's counters and the re-runs
// claimed against its stoppages.
//
// A store-backed docket not yet bound is bound to the store's own state root,
// so it lists the stops of the records the store keeps.
func DocketerOverStore(docket orchestrator.Docket, store *runstate.Store, cfg config.Config) *orchestrator.Docketer {
	if listing, ok := docket.(*StoreDocket); ok && !listing.Bound() {
		listing.Over(store)
	}
	return &orchestrator.Docketer{
		Docket:    docket,
		Runs:      store,
		Decisions: store.Triage(),
		Reruns:    store.Reruns(),
		Stops:     store,
		Caps:      orchestrator.TriageCaps(cfg.Execution, cfg.Triage),
		Triage:    cfg.Triage,
	}
}

// RecordedRuns is the run evidence a docket is built from.
type RecordedRuns struct {
	States []runstate.State
}

func (r RecordedRuns) Recorded() ([]runstate.State, error) { return r.States, nil }

// RecordedDecisions is the durable triage record the guards spend and refuse
// against, without the disk: what triage has decided about a work item, and what
// the harness has claimed against that item's stoppages.
type RecordedDecisions struct {
	CountersByItem map[string]runstate.TriageCounters
	ClaimedByItem  map[string][]runstate.Rerun
	// Unreadable is the work item whose record cannot be read, which is the case
	// an entry must never render as an item nothing was ever decided about.
	Unreadable string
}

func (d *RecordedDecisions) Counters(workItemID string) (runstate.TriageCounters, error) {
	if workItemID == d.Unreadable {
		return runstate.TriageCounters{}, errors.New("the triage record is unreadable")
	}
	return d.CountersByItem[workItemID], nil
}

func (d *RecordedDecisions) Claimed(workItemID string) ([]runstate.Rerun, error) {
	if workItemID == d.Unreadable {
		return nil, errors.New("the re-run records are unreadable")
	}
	return d.ClaimedByItem[workItemID], nil
}

var DocketedNow = time.Date(2026, 8, 19, 12, 0, 0, 0, time.UTC)

// DocketClock keeps the moment a docket is built fixed, so what a test is
// measuring is the age of the work rather than the age of the test.
type DocketClock struct{}

func (DocketClock) Now() time.Time { return DocketedNow }

func DocketerOver(states []runstate.State, docket *StoreDocket) orchestrator.Docketer {
	recorded := &RecordedDecisions{
		CountersByItem: map[string]runstate.TriageCounters{DocketedItem: {ReviewRounds: 3}},
	}
	return DocketerDeciding(states, docket, recorded, recorded)
}

// DocketerDeciding is a docket built over one triage record, for the tests that
// are about what the record says rather than about what stopped.
//
// The states are written as the docket's run records as well, so what it lists
// of their stops is worked out from those records as the harness works it out.
func DocketerDeciding(states []runstate.State, docket *StoreDocket, decisions orchestrator.DocketDecisions, claimed orchestrator.DocketReruns) orchestrator.Docketer {
	docket.Record(states...)
	return orchestrator.Docketer{
		Docket:    docket,
		Runs:      RecordedRuns{States: states},
		Decisions: decisions,
		Reruns:    claimed,
		// The caps are assembled the way every other reader of the same record
		// assembles them, so the docket cannot report an item against a ceiling
		// nothing enforces.
		Caps:   DocketedCaps,
		Triage: DocketedTriage,
		Clock:  DocketClock{},
	}
}
