package runstate

import (
	"strings"
	"testing"
)

func TestAQueueSelectionRecordsTheEntriesSharingItsCandidateAndThosePassedOver(t *testing.T) {
	t.Parallel()

	const a, b = "mqe-0123456789abcdef0123456789abcdef", "mqe-fedcba9876543210fedcba9876543210"
	selection := MergeQueueSelection{Rule: "code, by priority", Why: "it is code", SharedWith: []string{a},
		NotShared: []MergeQueueNotSharedWith{{EntryID: b, Reason: "it changes internal/x.go, which an entry already in the candidate changes"}}}
	if err := selection.validate(); err != nil {
		t.Fatalf("validate() = %v, want a selection naming real entries accepted", err)
	}
	same := selection
	same.SharedWith = []string{a}
	if !selection.Same(same) {
		t.Fatal("Same() = false for two selections that say the same thing")
	}
	other := selection
	other.NotShared = nil
	if selection.Same(other) {
		t.Fatal("Same() = true for a selection that names no entry passed over")
	}
	for name, broken := range map[string]MergeQueueSelection{
		"a shared entry that is no entry id":    {Rule: "r", Why: "w", SharedWith: []string{"b"}},
		"a passed entry that is no entry id":    {Rule: "r", Why: "w", NotShared: []MergeQueueNotSharedWith{{EntryID: "b", Reason: "why"}}},
		"a passed entry with no reason":         {Rule: "r", Why: "w", NotShared: []MergeQueueNotSharedWith{{EntryID: b}}},
		"a passed entry with too long a reason": {Rule: "r", Why: "w", NotShared: []MergeQueueNotSharedWith{{EntryID: b, Reason: strings.Repeat("x", MaxMergeQueueTextBytes+1)}}},
	} {
		if err := broken.validate(); err == nil {
			t.Fatalf("validate() accepted %s", name)
		}
	}
}
