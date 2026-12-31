package epicprogress

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

func noFileOf(member string) NoFileClose {
	return NoFileClose{Member: member, FinishedBy: domain.RoleDevelopmentManager, FollowUp: "followup-1", FinishedAt: namedAt.Add(time.Hour),
		ClosedAt: namedAt.Add(2 * time.Hour), Role: domain.RoleProductManager, Conversation: "chat-1", Turn: 4, At: namedAt.Add(3 * time.Hour), Reason: "the note is on the epic"}
}

// The record is kept beside the entries, so naming the epic again keeps it; the
// same record again changes nothing; and a later one stands in its place.
func TestARecordThatAMemberChangesNoFileIsKeptBesideTheEntries(t *testing.T) {
	t.Parallel()
	root, _, _ := twoNamed(t)
	store := storeAt(t, root)
	must(t, store.InOpenEpic(memberA))
	first := noFileOf(memberA)
	must(t, store.CloseNoFile(first))
	again := first
	again.At = again.At.Add(time.Minute)
	must(t, store.CloseNoFile(again))
	if kept := view(t, root).progress.NoFileCloses; len(kept) != 1 || kept[0] != first {
		t.Fatalf("the records kept are %+v, want the first alone", kept)
	}
	second := again
	second.ClosedAt, second.At = second.ClosedAt.Add(time.Hour), second.At.Add(time.Hour)
	must(t, store.CloseNoFile(second))
	_, err := operatorAt(t, root).End(epicA, "", namedAt.Add(6*time.Hour))
	must(t, err)
	name(t, root, epicA, namedAt.Add(7*time.Hour), memberA)
	if standing, found := view(t, root).NoFileClose(memberA); !found || standing != second || len(view(t, root).progress.NoFileCloses) != 2 {
		t.Errorf("the record standing is %+v, %t, want the later one with the first kept", standing, found)
	}
}

func TestARecordThatAMemberChangesNoFileIsRefusedOutsideEveryOpenEpic(t *testing.T) {
	t.Parallel()
	root, _, _ := twoNamed(t)
	store := storeAt(t, root)
	const says = "in no epic the operator has not ended"
	wantError(t, store.InOpenEpic("yoyodyne-none"), says)
	wantError(t, store.CloseNoFile(noFileOf("yoyodyne-none")), says)
	unfinished := noFileOf(memberA)
	unfinished.FollowUp = ""
	wantError(t, store.CloseNoFile(unfinished), "the role that finished it")
	if _, found := view(t, root).NoFileClose(memberA); found {
		t.Error("a refused record was written")
	}
}

// The record counts the item only as it was closed when the record was made.
func TestARecordThatAMemberChangesNoFileStandsForItsOwnClosing(t *testing.T) {
	t.Parallel()
	recorded := noFileOf(memberA)
	good := beads.WorkItem{ID: memberA, Status: "closed", ClosedAt: recorded.ClosedAt.Add(time.Second), Executor: domain.ConversationWith(domain.RoleDevelopmentManager)}
	if !recorded.Stands(good) {
		t.Error("the record does not stand for the closing it was made for")
	}
	for name, change := range map[string]func(*beads.WorkItem){
		"open again":           func(item *beads.WorkItem) { item.Status = "open" },
		"closed again later":   func(item *beads.WorkItem) { item.ClosedAt = item.ClosedAt.Add(time.Hour) },
		"retired":              func(item *beads.WorkItem) { item.CloseReason = beads.RetiredWithoutBeingDone },
		"a developer run's":    func(item *beads.WorkItem) { item.Executor = "" },
		"carried by architect": func(item *beads.WorkItem) { item.Executor = domain.ConversationWith(domain.RoleArchitect) },
	} {
		item := good
		change(&item)
		if recorded.Stands(item) {
			t.Errorf("%s: the record still stands", name)
		}
	}
}
