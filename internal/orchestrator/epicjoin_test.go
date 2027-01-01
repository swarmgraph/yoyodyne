package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type gatedJoins struct {
	owed  bool
	calls chan struct{}
	gate  chan struct{}
	err   error
}

func (g *gatedJoins) Owed(context.Context) (bool, error) { return g.owed, nil }

func (g *gatedJoins) Round(context.Context) error {
	g.calls <- struct{}{}
	<-g.gate
	return g.err
}

// The pieces are settled beside the pull, one round at a time, and what went wrong
// is on the schedule once the round is collected.
func TestPiecesOfANamedEpicAreSettledBesideThePull(t *testing.T) {
	t.Parallel()
	joins := &gatedJoins{calls: make(chan struct{}, 2), gate: make(chan struct{}), err: errors.New("the disk is full")}
	firings := newRecurringFirings(context.Background())
	defer firings.cancel(nil)
	scheduler := Scheduler{Now: time.Now}
	var schedule Schedule
	round := func(pull Pull, starting bool) {
		scheduler.settleEpicPieces(context.Background(), &schedule, pull, firings, starting)
	}
	round(Pull{}, true)
	round(Pull{EpicJoins: joins}, true)
	joins.owed = true
	round(Pull{EpicJoins: joins}, false)
	if firings.taking(epicJoinsTask) {
		t.Fatal("a round was started with nothing owed, or while the session drains")
	}
	round(Pull{EpicJoins: joins}, true)
	round(Pull{EpicJoins: joins}, true)
	select {
	case <-joins.calls:
	case <-time.After(30 * time.Second):
		t.Fatal("no round was started")
	}
	close(joins.gate)
	scheduler.collectFirings(&schedule, firings, &recurringWatch{}, true)
	if len(joins.calls) != 0 || schedule.SpentUSD != 0 || firings.taking(epicJoinsTask) || !strings.Contains(schedule.Render(), "the disk is full") {
		t.Errorf("%d more rounds, spent %v, and the schedule says\n%s", len(joins.calls), schedule.SpentUSD, schedule.Render())
	}
}
