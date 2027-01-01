package readmodel

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/capability"
)

// Every permission there is has one sentence a person can read, and no
// sentence is for a permission there is not.
func TestEveryPermissionHasOnePlainSentence(t *testing.T) {
	t.Parallel()
	said := map[string]capability.Capability{}
	for _, permission := range capability.All() {
		words := maySentences[permission]
		if words == "" {
			t.Errorf("%s has no plain sentence: add one to maySentences", permission)
			continue
		}
		if !strings.HasSuffix(words, ".") || strings.Count(words, ".") != 1 || strings.ToUpper(words[:1]) != words[:1] || strings.Contains(words, string(permission)) {
			t.Errorf("%s: %q is not one plain sentence", permission, words)
		}
		if other, twice := said[words]; twice {
			t.Errorf("%s and %s say the same: %q", permission, other, words)
		}
		said[words] = permission
	}
	if len(maySentences) != len(said) {
		t.Errorf("%d sentences for %d permissions", len(maySentences), len(said))
	}
}

// Only the permissions to read runs and the factory's health turn on the lane.
func TestALaneHoldsBackOnlyTheFactoryFlowPermissions(t *testing.T) {
	t.Parallel()
	for _, permission := range capability.All() {
		flows := strings.HasPrefix(string(permission), "health.") || permission == capability.RunInspect || permission == capability.RunVerify
		for lane, may := range map[string]bool{"": true, FactoryFlowLane: true, "another-lane": !flows} {
			if LaneMayUse(lane, permission) != may {
				t.Errorf("an agent with the lane %q may use %s: %v", lane, permission, !may)
			}
		}
	}
}
