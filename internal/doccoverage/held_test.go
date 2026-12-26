package doccoverage

import (
	"strings"
	"testing"
)

// A held document that covers code is offered an epic as its release, and one
// that covers none is told what releases it instead.
func TestHeldReleaseOffersAnEpicOnlyToADocumentCoveringCode(t *testing.T) {
	t.Parallel()

	const epic = "an epic covering its code is named or extended"
	if got := HeldRelease("lease", []string{"internal/lease"}); got != "released when the operator runs `yoyo document update lease`, or when "+epic {
		t.Fatalf("HeldRelease(covering code) = %q", got)
	}
	if got := HeldRelease("notes", nil); strings.Contains(got, epic) || !strings.Contains(got, "names an open epic or a work item in one among what it answers") {
		t.Fatalf("HeldRelease(no code) = %q", got)
	}
	if got := HeldReleaseCounted(2, 0); got != HeldReleaseAny {
		t.Fatalf("HeldReleaseCounted(all covering code) = %q", got)
	}
	if got := HeldReleaseCounted(0, 2); strings.Contains(got, epic) || !strings.Contains(got, "it covers no code") {
		t.Fatalf("HeldReleaseCounted(none covering code) = %q", got)
	}
	if got := HeldReleaseCounted(1, 1); !strings.HasPrefix(got, HeldReleaseAny+"; one that covers no code is released instead") {
		t.Fatalf("HeldReleaseCounted(mixed) = %q", got)
	}
}
