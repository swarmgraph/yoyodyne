package runstate

import (
	"strings"
	"testing"
)

// A failed call's line says it failed and why, within its bound; a line that
// did not fail says nothing about why it did.
func TestASpendLineMarksAFailedCall(t *testing.T) {
	t.Parallel()

	failed := testSpend(SpendPhaseDevelopment, 1.25)
	failed.Failed = true
	failed.Failure = "parse Claude Code stream: decode stream event: invalid character 'x'"
	if err := failed.Validate(); err != nil {
		t.Fatalf("Validate() error = %v, want a failed call's line accepted", err)
	}

	unmarked := testSpend(SpendPhaseDevelopment, 1.25)
	unmarked.Failure = "a reason with no failure"
	if err := unmarked.Validate(); err == nil || !strings.Contains(err.Error(), "only a failed call") {
		t.Fatalf("Validate() error = %v, want a reason without the mark refused", err)
	}

	long := failed
	long.Failure = strings.Repeat("x", MaxSpendFailureBytes+1)
	if err := long.Validate(); err == nil || !strings.Contains(err.Error(), "failure is") {
		t.Fatalf("Validate() error = %v, want an overlong reason refused", err)
	}
}
