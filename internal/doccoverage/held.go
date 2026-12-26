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

// heldReleaseNoCode is how a held document whose header names no covered code
// is released besides the operator's update. No epic can come to touch code it
// does not cover, so the inside test can only pass on what it answers: a write
// from its owner's conversation that names an open epic, or a work item in
// one, among its answers.
const heldReleaseNoCode = "or when its owner, writing it from their own conversation, names an open epic or a work item in one among what it answers; it covers no code, so naming or extending an epic does not release it"

// HeldRelease says how one held document is released. covers is the code its
// header names: a document that names none is not offered an epic, since no
// epic can cover code it does not have.
func HeldRelease(id string, covers []string) string {
	if len(covers) == 0 {
		return fmt.Sprintf("released when the operator runs `yoyo document update %s`, %s", id, heldReleaseNoCode)
	}
	return fmt.Sprintf("released when the operator runs `yoyo document update %s`, or when an epic covering its code is named or extended", id)
}

// HeldReleaseAny says how any held document is released, where several are
// counted together.
const HeldReleaseAny = "each is released when the operator runs `yoyo document update <name>` for it, or when an epic covering its code is named or extended"

// HeldReleaseCounted is HeldReleaseAny for the held documents counted
// together, given how many of them cover code and how many name none: all
// covering code reads as HeldReleaseAny, and none covering code never offers
// an epic.
func HeldReleaseCounted(coveringCode, noCode int) string {
	switch {
	case noCode == 0:
		return HeldReleaseAny
	case coveringCode == 0:
		return "each is released when the operator runs `yoyo document update <name>` for it, " + heldReleaseNoCode
	}
	return HeldReleaseAny + "; one that covers no code is released instead when its owner, writing it from their own conversation, names an open epic or a work item in one among what it answers"
}

// HeldSays is the label and how the document is released, in one phrase.
func HeldSays(id string, covers []string) string {
	return HeldLabel + ", " + HeldRelease(id, covers)
}
