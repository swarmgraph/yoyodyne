package testharness

import (
	"testing"
)

// NewDirectMergeFixture is a protected target whose forge reports the
// candidate's pull request ready to merge.
func NewDirectMergeFixture(t *testing.T) *PromotionFixture {
	t.Helper()
	f := NewPromotionFixture(t, LandProtected)
	f.Forge.MergeStatus = "CLEAN"
	f.Promoter.Mergeable = f.Forge.Forge
	return f
}
