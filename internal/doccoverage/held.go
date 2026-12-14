package doccoverage

// The words for a document epic mode holds (docs/designs/documents-pass.md,
// decision 16): one that needs review or an update while epic mode is on and
// that no open epic covers, by the inside test the upkeep pass applies
// (maystart.Scope.Inside). The tree page, `yoyo document due`, `yoyo status`
// and the count at the top of every turn all say it in these words, so a
// person reads one label wherever the document is shown.

import "fmt"

// HeldLabel is shown beside a held document's state.
const HeldLabel = "held until epic mode ends"

// HeldReason says why one document is held, in the terms of the inside test:
// it answers no open epic or work item in one, and no work item in an open
// epic touches the code it covers.
const HeldReason = "no open epic covers it: it answers no open epic or work item in one, and no work item in an open epic touches the code it covers, so the document upkeep run does not revise it until epic mode ends"

// HeldRelease says how one held document is released.
func HeldRelease(id string) string {
	return fmt.Sprintf("released when the operator runs `yoyo document update %s`, or when an epic covering its code is named or extended", id)
}

// HeldReleaseAny says how any held document is released, where several are
// counted together.
const HeldReleaseAny = "each is released when the operator runs `yoyo document update <name>` for it, or when an epic covering its code is named or extended"

// HeldSays is the label and how the document is released, in one phrase.
func HeldSays(id string) string {
	return HeldLabel + ", " + HeldRelease(id)
}
