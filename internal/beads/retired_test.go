package beads

import (
	"slices"
	"testing"
)

func TestOnlyAClosedItemWhoseReasonBeginsWithTheHarnesssWordsIsRetired(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		status, reason string
		want           bool
	}{
		{"closed", RetiredWithoutBeingDone + " by the Lead Product Manager in conversation chat-1, after turn 2.", true},
		{"closed", "  " + RetiredWithoutBeingDone, true},
		{"closed", "Closed as done by the Lead Product Manager.\n\nReason: " + RetiredWithoutBeingDone, false},
		{"closed", "Closed as delivered by yoyodyne-b2", false},
		{"closed", "retired", false},
		{"open", RetiredWithoutBeingDone, false},
	} {
		if got := (WorkItem{Status: test.status, CloseReason: test.reason}).RetiredWithoutBeingDone(); got != test.want {
			t.Errorf("%s, %q: retired = %t, want %t", test.status, test.reason, got, test.want)
		}
	}
}

func TestBelowAndAboveReadTheTreeHoweverFarDown(t *testing.T) {
	t.Parallel()

	items := []WorkItem{{ID: "p-1.1.1", Parent: "p-1.1"}, {ID: "p-1.1", Parent: "p-1", Status: "closed"}, {ID: "p-1"}, {ID: "p-2", Parent: "p-1", Dependencies: nil},
		{ID: "loop-a", Parent: "loop-b"}, {ID: "loop-b", Parent: "loop-a"}, {ID: "alone"}}
	ids := func(items []WorkItem) (ids []string) {
		for _, item := range items {
			ids = append(ids, item.ID)
		}
		return ids
	}
	if got := ids(Below("p-1", items)); !slices.Equal(got, []string{"p-1.1.1", "p-1.1", "p-2"}) {
		t.Errorf("Below(p-1) = %v", got)
	}
	if got := ids(UnfinishedBelow("p-1", items)); !slices.Equal(got, []string{"p-1.1.1", "p-2"}) {
		t.Errorf("UnfinishedBelow(p-1) = %v", got)
	}
	byID := map[string]WorkItem{}
	for _, item := range items {
		byID[item.ID] = item
	}
	for id, want := range map[string][]string{"p-1.1.1": {"p-1.1", "p-1"}, "p-1": nil, "loop-a": {"loop-b"}, "alone": nil} {
		if got := ids(Above(byID[id], byID)); !slices.Equal(got, want) {
			t.Errorf("Above(%s) = %v, want %v", id, got, want)
		}
	}
}
