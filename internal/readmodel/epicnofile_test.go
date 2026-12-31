package readmodel

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

// noteClosed is a member the development manager carried in her conversation,
// closed as done, whose close reason says in words that it changes no file.
func (b *stateBench) noteClosed(id string) {
	b.set(id, func(item *beads.WorkItem) {
		item.Status, item.ClosedAt, item.Executor = "closed", hours(2), domain.ConversationWith(domain.RoleDevelopmentManager)
		item.CloseReason = "Closed as done by the Lead Product Manager.\n\nReason: it changes no file"
	})
}

// noFile records that closing as of work that changes no file, as the close
// action writes it.
func (b *stateBench) noFile(id string, at int) {
	b.noFiles = append(b.noFiles, epicprogress.NoFileClose{Member: id, FinishedBy: domain.RoleDevelopmentManager, FollowUp: "followup-1", FinishedAt: hours(1),
		ClosedAt: hours(2), Role: domain.RoleProductManager, Conversation: "chat-1", Turn: 3, At: hours(at), Reason: "the closing note is on the epic"})
}

// A member carried in a conversation, finished by its role and closed with the
// record that it changes no file, is done, and with no other member left the check
// of the whole epic is owed.
func TestAMemberWhoseWorkChangesNoFileIsDoneByItsRecord(t *testing.T) {
	t.Parallel()
	b := newStateBench(t)
	b.landed(stateOne)
	b.noteClosed(stateTwo)
	b.noFile(stateTwo, 3)
	standing := b.wants(EpicWorking, "every member is done and the check of the whole epic is owed",
		"Title "+stateTwo+" ("+stateTwo+") is done, and its work changes no file: the development manager recorded it finished and the Lead Product Manager closed it, saying: the closing note is on the epic")
	if !standing.CheckDue() {
		t.Error("the check of the whole epic is not due")
	}
	if len(standing.Landed) != 1 || standing.Landed[0].NoFile == nil || standing.Landed[0].Commit != "" {
		t.Errorf("the member is counted as %+v, want it with no commit", standing.Landed)
	}
	b.check(epicprogress.FoundAllMet, hours(4))
	b.wants(EpicIntegrated)
}

// Without the record, the member is named as closed without its change, whatever
// its close reason says, and the message names the way that settles it. The way is
// not named for an item it would be refused on.
func TestAMemberClosedWithoutTheRecordIsStillNamedWithTheWayToSettleIt(t *testing.T) {
	t.Parallel()
	const closed = "was closed without its change having landed"
	const way = `if its work changes no file and the development manager recorded it finished before it was closed, close it again with "changes_no_file": true, which records that and does not reopen it; otherwise admit it again`
	for name, test := range map[string]struct {
		given func(*stateBench)
		way   bool
	}{
		"no record": {func(*stateBench) {}, true},
		"a record of an earlier closing": {func(b *stateBench) {
			b.noFile(stateTwo, 3)
			b.set(stateTwo, func(item *beads.WorkItem) { item.ClosedAt = hours(5) })
		}, true},
		"a developer run's": {func(b *stateBench) {
			b.noFile(stateTwo, 3)
			b.set(stateTwo, func(item *beads.WorkItem) { item.Executor = "" })
		}, false},
		"retired": {func(b *stateBench) {
			b.noFile(stateTwo, 3)
			b.set(stateTwo, func(item *beads.WorkItem) { item.CloseReason = beads.RetiredWithoutBeingDone })
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newStateBench(t)
			b.landed(stateOne)
			b.noteClosed(stateTwo)
			test.given(b)
			said := b.wants(EpicWorking, "Waiting on the Lead Product Manager: Title "+stateTwo+" ("+stateTwo+") "+closed).render()
			if strings.Contains(said, way) != test.way {
				t.Errorf("the way to settle it is named = %t, want %t:\n%s", !test.way, test.way, said)
			}
		})
	}
}

// An ended epic counts the record only where it was made by the end.
func TestAnEndedEpicCountsARecordOfNoFileMadeByItsEnd(t *testing.T) {
	t.Parallel()
	for recordedAt, want := range map[int]EpicState{3: EpicIntegrated, 6: EpicCancelled} {
		b := newStateBench(t)
		b.landed(stateOne)
		b.noteClosed(stateTwo)
		b.noFile(stateTwo, recordedAt)
		b.deliver(hours(4))
		b.end(hours(5))
		b.wants(want)
	}
}
