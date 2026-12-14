package readmodel

import (
	"context"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// tie records that a member was delivered by another item, as the close action
// writes it.
func (b *stateBench) tie(member, by string) {
	b.ties = append(b.ties, epicprogress.Tie{Member: member, DeliveredBy: by, Commit: approvedHead, Branch: "main",
		Role: domain.RoleProductManager, Conversation: "chat-1", Turn: 3, At: hours(3), Reason: "its work landed under " + by})
}

// deliveredBy is the other item, closed, whose own run's approved head is the
// change the tie names.
func (b *stateBench) deliveredBy(id string) {
	b.items[id] = beads.WorkItem{ID: id, Title: "Title " + id, Status: "closed"}
	b.run(id, 1, func(run *runstate.State) {
		run.TargetBranch, run.BaseCommit, run.ReviewBaseCommit, run.ReviewHeadCommit = "main", cutFrom, cutFrom, approvedHead
		run.Changes = &runstate.Changes{Files: "M\tguide.md"}
	})
}

// A closed member counts done by its tie where the tied item's own change is on
// main at this reading, and is named as closed without a landed change, with the
// tie beside it, where it is not. Nothing is read from the close reason.
func TestAClosedMemberIsDoneByATieToAnItemWhoseChangeIsOnMain(t *testing.T) {
	t.Parallel()
	given := func(t *testing.T, branch targetBranch, tied bool) *stateBench {
		b := newStateBench(t)
		b.sources.Remains = branch
		b.landed(stateOne)
		b.status(stateTwo, "closed")
		b.set(stateTwo, func(item *beads.WorkItem) {
			item.CloseReason = "delivered by " + stateOther + ", whose change is on main"
		})
		b.deliveredBy(stateOther)
		if tied {
			b.tie(stateTwo, stateOther)
		}
		b.check(epicprogress.FoundAllMet, hours(4))
		return b
	}

	counted := given(t, targetBranch{approvedHead: true}, true)
	standing := counted.wants(EpicIntegrated, "Title "+stateTwo+" ("+stateTwo+") is done, delivered by "+stateOther+", landed on main as commit "+shortCommit(approvedHead))
	if len(standing.Landed) != 1 || standing.Landed[0].DeliveredBy != stateOther || standing.Landed[0].Commit != approvedHead {
		t.Errorf("the member counted by its tie is %+v, want it named with %s and its commit", standing.Landed, stateOther)
	}

	// The tied item's change is no longer on main: the tie counts for nothing.
	absent := given(t, targetBranch{}, true)
	absent.wants(EpicWorking, "Waiting on the Lead Product Manager: Title "+stateTwo+" ("+stateTwo+") was closed without its change having landed; it is tied as delivered by Title "+stateOther+" ("+stateOther+"), whose own landed change is not on its target branch")

	// With no tie the close reason naming the other item counts for nothing.
	untied := given(t, targetBranch{approvedHead: true}, false)
	if said := untied.wants(EpicWorking, "was closed without its change having landed").render(); strings.Contains(said, "tied") {
		t.Errorf("a member with no tie is said to have one:\n%s", said)
	}
}

// A tie to an item that is itself done only by a tie of its own counts for
// nothing: ties never chain.
func TestATieToAnItemDoneOnlyByATieCountsForNothing(t *testing.T) {
	t.Parallel()
	const first = "yoyodyne-first"
	b := newStateBench(t)
	b.sources.Remains = targetBranch{approvedHead: true}
	b.landed(stateOne)
	b.status(stateTwo, "closed")
	b.items[stateOther] = beads.WorkItem{ID: stateOther, Title: "Title " + stateOther, Status: "closed"}
	b.deliveredBy(first)
	b.tie(stateOther, first)
	b.tie(stateTwo, stateOther)
	b.check(epicprogress.FoundAllMet, hours(4))
	b.wants(EpicWorking, "was closed without its change having landed; it is tied as delivered by")
}

// The close action's check reads an item's own landed change as status does,
// and finds none for an item done only by a tie, its children or a run with no
// change.
func TestTheLandedChangeOfAnItemIsItsOwn(t *testing.T) {
	t.Parallel()
	b := newStateBench(t)
	b.deliveredBy(stateOther)
	b.items[stateTwo] = beads.WorkItem{ID: stateTwo, Status: "closed"}
	b.run(stateTwo, 1, func(run *runstate.State) { run.TargetBranch = "main" })
	b.tie(stateTwo, stateOther)
	b.standing()
	for _, test := range []struct {
		branch targetBranch
		item   string
		want   bool
	}{
		{targetBranch{approvedHead: true}, stateOther, true},
		{targetBranch{}, stateOther, false},
		// Approved with no change, and tied: neither is a landed change of its own.
		{targetBranch{approvedHead: true}, stateTwo, false},
	} {
		sources := b.sources
		sources.Remains = test.branch
		found, landed, err := ItemLandings{Sources: func() Sources { return sources }}.LandedChange(context.Background(), b.items[test.item])
		if err != nil || landed != test.want || landed && found.Commit != approvedHead {
			t.Errorf("the landed change of %s with main holding %v is %+v, %t, %v; want landed %t", test.item, test.branch, found, landed, err, test.want)
		}
	}
	sources := b.sources
	sources.Remains = nil
	if _, _, err := (ItemLandings{Sources: func() Sources { return sources }}).LandedChange(context.Background(), b.items[stateOther]); err == nil {
		t.Error("a reading with no repository to ask found an answer")
	}
}

// An ended epic counts a tie only where it was written by the end.
func TestAnEndedEpicCountsATieWrittenByItsEnd(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		end  int
		want EpicState
	}{
		"tied before the end": {5, EpicIntegrated},
		"tied after the end":  {2, EpicCancelled},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newStateBench(t)
			b.sources.Remains = targetBranch{approvedHead: true}
			b.landed(stateOne)
			b.status(stateTwo, "closed")
			b.set(stateTwo, func(item *beads.WorkItem) { item.ClosedAt = hours(1) })
			b.deliveredBy(stateOther)
			b.tie(stateTwo, stateOther)
			b.deliver(hours(test.end - 1))
			b.end(hours(test.end))
			b.wants(test.want)
		})
	}
}
