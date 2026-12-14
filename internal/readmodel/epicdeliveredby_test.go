package readmodel

import (
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// deliveredByBench is an epic whose second member was closed with the words
// given and has no run of its own, and an item outside it, stateOther, whose
// one run recorded the change given.
func deliveredByBench(t *testing.T, branch targetBranch, closedWith string, delivering func(*runstate.State)) *stateBench {
	t.Helper()
	b := newStateBench(t)
	b.sources.Remains = branch
	b.landed(stateOne)
	b.set(stateTwo, func(item *beads.WorkItem) { item.Status, item.CloseReason = "closed", closedWith })
	if delivering != nil {
		b.status(stateOther, "closed")
		b.run(stateOther, 1, func(run *runstate.State) {
			run.TargetBranch, run.BaseCommit, run.ReviewBaseCommit, run.ReviewHeadCommit = "main", cutFrom, cutFrom, approvedHead
			run.Changes = &runstate.Changes{Files: "M\tguide.md"}
			delivering(run)
		})
	}
	return b
}

// A member closed as already delivered by another item counts done where that
// item's change is on the target branch, and status names the item, its run and
// the commit; it is not offered back to the Lead Product Manager to admit again,
// replace or remove. Where the item named never landed, or the words name no
// other item, the member is still closed without its change having landed.
func TestAMemberClosedAsDeliveredByAnotherItemCountsWhereThatItemLanded(t *testing.T) {
	t.Parallel()
	const (
		deliveredBy = "Closed as done by the Lead Product Manager.\n\nReason: Already delivered: the waiting-out guide split (" +
			stateOther + ", commit 4c7ef195cc, Dec 12) moved the section. Run 933e6b79 confirmed both guides are under the limit."
		notLanded = "Waiting on the Lead Product Manager: Title " + stateTwo + " (" + stateTwo + ") was closed without its change having landed"
	)
	says := "Title " + stateTwo + " (" + stateTwo + ") is done: it was closed as delivered by " + stateOther +
		", and commit " + approvedHead + ", recorded for that item's run run-" + stateOther + ", is on main"
	throughTheQueue := func(run *runstate.State) {
		run.Integration = &runstate.Integration{TargetBranch: "main", SourceCommit: approvedHead, TargetCommit: mergeCommit, PreviousTargetCommit: cutFrom}
	}
	for name, test := range map[string]struct {
		branch     targetBranch
		closedWith string
		delivering func(*runstate.State)
		want       EpicState
		says       string
	}{
		"the item named has its approved head on main": {targetBranch{approvedHead: true}, deliveredBy, func(*runstate.State) {},
			EpicIntegrated, says},
		// The merge queue lands a candidate it built, which is the commit main
		// holds; the head the reviewer approved need not be.
		"the item named landed through the merge queue as a candidate": {targetBranch{mergeCommit: true}, deliveredBy, throughTheQueue,
			EpicIntegrated, "is done: it was closed as delivered by " + stateOther + ", and commit " + mergeCommit},
		"the item named never reached main": {targetBranch{}, deliveredBy, func(*runstate.State) {},
			EpicWorking, notLanded},
		"the item named only has the commit it was cut from on main": {targetBranch{cutFrom: true}, deliveredBy, throughTheQueue,
			EpicWorking, notLanded},
		"the item named was approved for another branch": {targetBranch{approvedHead: true}, deliveredBy, func(run *runstate.State) { run.TargetBranch = "release" },
			EpicWorking, notLanded},
		"the item named has no run": {targetBranch{approvedHead: true}, deliveredBy, nil,
			EpicWorking, notLanded},
		"the words name no other item": {targetBranch{approvedHead: true}, "Closed as done by the Lead Product Manager: already delivered on main", func(*runstate.State) {},
			EpicWorking, notLanded},
		"the words name only the member itself": {targetBranch{approvedHead: true}, "Closed: " + stateTwo + " is already on main", func(*runstate.State) {},
			EpicWorking, notLanded},
		"the words name an item the tracker does not hold": {targetBranch{approvedHead: true}, "Already delivered by yoyodyne-gone", func(*runstate.State) {},
			EpicWorking, notLanded},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := deliveredByBench(t, test.branch, test.closedWith, test.delivering)
			b.check(epicprogress.FoundAllMet, hours(2))
			standing := b.wants(test.want, test.says)
			if done := test.want == EpicIntegrated; done != (len(standing.Landed) == 1) {
				t.Errorf("the members named done by a commit are %+v, want one only where it is done", standing.Landed)
			}
			if test.want == EpicIntegrated && standing.Landed[0].DeliveredBy != stateOther {
				t.Errorf("the member's landing names %q as delivering it, want %q", standing.Landed[0].DeliveredBy, stateOther)
			}
		})
	}
}

// Two items closed each naming the other as having delivered it count neither:
// only the named item's own runs are read, never its own closing words.
func TestItemsClosedNamingEachOtherCountNeither(t *testing.T) {
	t.Parallel()
	b := deliveredByBench(t, targetBranch{approvedHead: true}, "Already delivered by "+stateOther, nil)
	b.set(stateOther, func(item *beads.WorkItem) { item.Status, item.CloseReason = "closed", "Already delivered by "+stateTwo })
	b.check(epicprogress.FoundAllMet, hours(2))
	b.wants(EpicWorking, "Title "+stateTwo+" ("+stateTwo+") was closed without its change having landed")
}

// An epic the operator ended counts a member closed as delivered by another
// item the same way, as it stood when he ended it.
func TestAnEndedEpicCountsAMemberDeliveredByAnotherItem(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		branch targetBranch
		want   EpicState
	}{
		"the item named is on main": {targetBranch{approvedHead: true}, EpicIntegrated},
		"the item named is not":     {targetBranch{}, EpicCancelled},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := deliveredByBench(t, test.branch, "Already delivered by "+stateOther, func(*runstate.State) {})
			b.deliver(hours(2))
			b.end(hours(3))
			b.wants(test.want)
		})
	}
}
