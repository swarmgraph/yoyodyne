package artifact

// A placement: a revision that only puts a document in the document tree
// (docs/designs/documents-pass.md, decision 4, "Placing the existing
// documents in one pass"). It names a parent, may set built, and shortens the
// header, and says nothing new. Recorded as an amendment it would move the
// document's changed line, so everything that names it would read as out of
// date though nothing it says changed. So the store records it as
// ActionPlaced, which header.go folds the way it folds an identity revision.
//
// The store decides this itself from what it is about to write, whatever the
// owner called the write: nothing a role says makes a revision a placement,
// and what it says beyond the placing stops one being one: what became of a
// passage it marks agreed, which only an amendment's line can carry
// (outcomes.go), or the evidence it names (evidence.go).

import (
	"slices"
	"strings"
)

// saysNothing reports the revisions that raise the revision number and move
// none of what a short header keeps of what a document says: an identity
// revision, a placement, and one that only settles open edits.
func saysNothing(action Action) bool {
	return action == ActionIdentified || action == ActionPlaced || action == ActionSettled
}

// carriesIntent reports the revisions an intent may be recorded on. A
// placement carries one because the owner of a product document marks the
// write as it would mark any other, and approval of it reads that mark
// (Rewording) exactly as it would have read it on an amendment.
func carriesIntent(action Action) bool {
	return action == ActionCreated || action == ActionAmended || action == ActionPlaced
}

// isPlacement reports whether revising existing, whose text below the header
// was before, into revised with text after only places it: parent or built
// differs from the header it replaces, the text is exactly what it was apart
// from the "Part of" line, and the header differs in nothing else but its form.
//
// A revision that moves neither parent nor built is not a placement even when
// it changes nothing at all. An owner sends a document again unchanged to
// record that they read what changed upstream and found nothing to change, and
// only an ordinary revision replaces the changed line the stale report reads
// (documents pass, decision 4, "Sending a document again unchanged is not a
// placement").
func isPlacement(existing Artifact, before string, revised Artifact, after string) bool {
	if strings.TrimSpace(existing.Parent) == strings.TrimSpace(revised.Parent) && existing.Built == revised.Built {
		return false
	}
	if strings.TrimSpace(PlacePartOf(before, nil)) != strings.TrimSpace(PlacePartOf(after, nil)) {
		return false
	}
	return existing.Kind == revised.Kind &&
		strings.TrimSpace(existing.Title) == strings.TrimSpace(revised.Title) &&
		slices.Equal(trimmedList(existing.Supports), trimmedList(revised.Supports)) &&
		slices.Equal(trimmedList(existing.Covers), trimmedList(revised.Covers)) &&
		strings.TrimSpace(existing.CheckedAt) == strings.TrimSpace(revised.CheckedAt) &&
		existing.Status == revised.Status
}
