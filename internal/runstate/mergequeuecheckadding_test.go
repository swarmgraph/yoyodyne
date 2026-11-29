package runstate

import (
	"slices"
	"testing"
)

func TestAddingChecksKeepsTheFirstEntrysOrderAndDigestsTheWhole(t *testing.T) {
	first := NewMergeQueueDeclaredConfiguration([]string{"make test"}, []string{"make test"})
	same := first.Adding([]string{"make test"})
	if !same.Same(first) || same.Digest != first.Digest {
		t.Fatalf("adding a check already run = %+v, want the configuration unchanged", same)
	}
	both := first.Adding([]string{"make race", "make test"})
	if !slices.Equal(both.Commands, []string{"make test", "make race"}) {
		t.Fatalf("commands = %v, want the first entry's then the one added", both.Commands)
	}
	if both.Same(first) || both.Digest != NewMergeQueueCheckConfiguration(both.Commands).Digest {
		t.Fatalf("digest = %s, want the digest of the whole list", both.Digest)
	}
	if both.Declared == nil || !slices.Equal(both.Declared.Commands, []string{"make test"}) {
		t.Fatalf("declared = %+v, want the project's declaration kept", both.Declared)
	}
	if !slices.Equal(first.Commands, []string{"make test"}) {
		t.Fatalf("the first configuration was changed to %v", first.Commands)
	}
	forge := NewMergeQueueForgeConfiguration([]string{"make quick"}, []string{"make quick"}, []string{"test"})
	if added := forge.Adding([]string{"make race"}); added.Digest != added.digest() || slices.Equal(added.ForgeChecks, nil) {
		t.Fatalf("forge configuration added to = %+v, want its required checks kept in the digest", added)
	}
}
