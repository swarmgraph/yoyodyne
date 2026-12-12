package readmodel

import (
	"slices"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// mayBeOwed asks EpicCheckMayBeOwed of the bench's epic, from the records the
// whole standing reads, and fails where it reads anything but the epic's own
// items.
func (b *stateBench) mayBeOwed() bool {
	b.t.Helper()
	b.write()
	record, err := epicscope.Read(b.root, "yoyodyne")
	b.must(err)
	view, err := epicprogress.Read(b.root, "yoyodyne", record)
	b.must(err)
	epic, _ := record.Named(stateEpic)
	members := view.Items(epic)
	reads := EpicCheckReads{
		Runs: func(id string) ([]runstate.State, error) {
			if !slices.Contains(members, id) {
				b.t.Errorf("the runs of %s were read, which is not in the epic", id)
			}
			return slices.Clone(b.runs[id]), nil
		},
		Items: func(ids []string) (map[string]beads.WorkItem, error) {
			read := map[string]beads.WorkItem{}
			for _, id := range ids {
				if !slices.Contains(members, id) {
					b.t.Errorf("the tracker was asked for %s, which is not in the epic", id)
				}
				if item, held := b.items[id]; held {
					read[id] = item
				}
			}
			return read, nil
		},
	}
	may, err := EpicCheckMayBeOwed(epic, view, reads)
	b.must(err)
	return may
}

// The cheap answer never says no where the whole standing finds the check owed
// or under way, and says no in the idle cases it is for: a member not done, a
// check that did not pass, and a passed check that stands.
func TestWhetherAnEpicCheckMayBeOwedAgreesWithTheWholeStanding(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		given func(*stateBench)
		// idle is where the cheap answer must be no, and otherwise the check is
		// due and the cheap answer says it may be.
		idle bool
	}{
		"nothing done":         {func(*stateBench) {}, true},
		"one member not done":  {func(b *stateBench) { b.landed(stateOne) }, true},
		"one running":          {func(b *stateBench) { b.landed(stateOne); b.ready = []string{stateTwo} }, true},
		"every member done":    {func(b *stateBench) { b.landed(stateOne, stateTwo) }, false},
		"one handed over":      {func(b *stateBench) { b.landed(stateOne); b.handedOver(stateTwo) }, false},
		"a check did not pass": {func(b *stateBench) { b.landed(stateOne, stateTwo); b.check(epicprogress.FoundNotMet, hours(2)) }, true},
		"a check could not tell": {func(b *stateBench) {
			b.landed(stateOne, stateTwo)
			b.check(epicprogress.FoundCannotTell, hours(2))
		}, true},
		"delivered": {func(b *stateBench) { b.landed(stateOne, stateTwo); b.deliver(hours(2)) }, true},
		"delivered, handed over": {func(b *stateBench) {
			b.landed(stateOne)
			b.handedOver(stateTwo)
			b.lastRun(stateTwo, func(run *runstate.State) { run.PullRequest.HeadCommit = "head-1" })
			b.entry.Checks = []epicprogress.Check{{ID: "check-1", Commit: "head-1", Found: epicprogress.FoundAllMet, At: hours(2)}}
			b.entry.Deliveries = []epicprogress.Delivery{{At: hours(2), Evidence: "check-1"}}
		}, true},
		"handed over and repaired since the check passed": {func(b *stateBench) {
			b.landed(stateOne)
			b.handedOver(stateTwo)
			b.lastRun(stateTwo, func(run *runstate.State) { run.PullRequest.HeadCommit = "head-2" })
			b.entry.Checks = []epicprogress.Check{{ID: "check-1", Commit: "head-1", Found: epicprogress.FoundAllMet, At: hours(2)}}
			b.entry.Deliveries = []epicprogress.Delivery{{At: hours(2), Evidence: "check-1"}}
		}, false},
		"a check under way": {func(b *stateBench) {
			b.landed(stateOne, stateTwo)
			b.entry.Reservations = append(b.entry.Reservations, epicprogress.Reservation{ID: epicprogress.ChecksRun("review-1", "abc"), For: "the checks", At: hours(2)})
		}, false},
		"a member added after the check passed": {func(b *stateBench) {
			b.landed(stateOne, stateTwo)
			b.deliver(hours(-1))
		}, false},
		"a piece joined and not done": {func(b *stateBench) {
			b.landed(stateOne, stateTwo)
			b.join(statePiece, stateOne, hours(2))
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newStateBench(t)
			test.given(b)
			due := b.read().Open[0].CheckDue()
			may := b.mayBeOwed()
			if due && !may {
				t.Fatalf("the whole standing finds the check due and the cheap answer says it is not")
			}
			if test.idle == (may || due) {
				t.Fatalf("may be owed %t, due %t; want both %t", may, due, !test.idle)
			}
		})
	}
}
