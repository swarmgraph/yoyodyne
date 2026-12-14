package epicprogress

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
)

func tieOf(member, by, commit string) Tie {
	return Tie{Member: member, DeliveredBy: by, Commit: commit, Branch: "main", Role: domain.RoleProductManager,
		Conversation: "chat-1", Turn: 4, At: namedAt.Add(2 * time.Hour), Reason: "its work landed under " + by}
}

// A tie is written beside the entries, beginning the epic's entry where none
// was; a second replaces the first and keeps it as history; the same tie again
// changes nothing; and naming the epic again keeps it.
func TestATieIsKeptBesideTheEntriesAndASecondReplacesTheFirst(t *testing.T) {
	t.Parallel()
	root, a, _ := twoNamed(t)
	store := storeAt(t, root)
	first := tieOf(memberA, "yoyodyne-y7r2", "4c7ef195")
	must(t, store.Tie(first))
	if tie, tied := view(t, root).Tie(memberA); !tied || tie != first {
		t.Fatalf("the tie standing is %+v, %t, want %+v", tie, tied, first)
	}
	if _, begun := view(t, root).Entry(a); !begun {
		t.Error("the epic holding the member was not begun")
	}
	must(t, store.Tie(first))
	if earlier := view(t, root).EarlierTies(memberA); len(earlier) != 0 {
		t.Errorf("the same tie written again was kept as history: %+v", earlier)
	}
	second := tieOf(memberA, "yoyodyne-z1", "9b1967f8")
	must(t, store.Tie(second))
	if tie, _ := view(t, root).Tie(memberA); tie != second {
		t.Errorf("the tie standing is %+v, want the second", tie)
	}
	if earlier := view(t, root).EarlierTies(memberA); len(earlier) != 1 || earlier[0] != first {
		t.Errorf("the history is %+v, want the first tie", earlier)
	}

	// Ended and named again, the epic starts an empty entry and the tie stands.
	_, err := operatorAt(t, root).End(epicA, "", namedAt.Add(3*time.Hour))
	must(t, err)
	name(t, root, epicA, namedAt.Add(4*time.Hour), memberA)
	if tie, tied := view(t, root).Tie(memberA); !tied || tie != second {
		t.Errorf("after naming the epic again the tie is %+v, %t, want it kept", tie, tied)
	}
}

// A tie is refused, and nothing is written, for an item in no epic the operator
// has not ended, and for one that is not whole.
func TestATieIsRefusedOutsideEveryOpenEpic(t *testing.T) {
	t.Parallel()
	root, _, _ := twoNamed(t)
	store := storeAt(t, root)
	wantError(t, store.Tie(tieOf("yoyodyne-none", "yoyodyne-y7r2", "4c7ef195")), "in no epic the operator has not ended")
	_, err := operatorAt(t, root).End(epicB, "", namedAt.Add(time.Hour))
	must(t, err)
	wantError(t, store.Tie(tieOf(memberB, "yoyodyne-y7r2", "4c7ef195")), "in no epic the operator has not ended")
	wantError(t, store.Tie(tieOf(memberA, memberA, "4c7ef195")), "a tie needs")
	wantError(t, store.Tie(tieOf(memberA, "yoyodyne-y7r2", "")), "a tie needs")
	if _, err := Read(root, product, view(t, root).Record); err != nil {
		t.Fatal(err)
	}
	if _, tied := view(t, root).Tie(memberB); tied {
		t.Error("a tie was written for a member of an ended epic")
	}
	assertNotBegun(t, root, Of(mustNamed(t, root, epicA)))
}

func mustNamed(t *testing.T, root, epic string) epicscope.Epic {
	t.Helper()
	named, found := view(t, root).Record.Named(epic)
	if !found {
		t.Fatalf("%s is not named", epic)
	}
	return named
}
