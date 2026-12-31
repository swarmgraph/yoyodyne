package readmodel

// What each change to a document set in motion, for the Changes view on its
// page (docs/designs/document-tree-as-the-specification.md, section 7): beside
// each passage a landed change touched, what became of that edit, and the work
// its outcome names with whether a change for it has landed. The outcomes are
// the outcome panel's (documentoutcomes.go) and the work and landings the
// delivery panel's (passagedelivery.go), read once for the whole list.

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// ChangeOutcomes is what became of each edit in a document's changes.
type ChangeOutcomes struct {
	Commit string `json:"commit"`
	// Landings holds, under the commit of each landed change DocumentChanges
	// lists, one entry for each of its passages, in the same order.
	Landings map[string][]ChangeOutcome `json:"landings"`
	// MergesNotRead is as on PassageDelivery.
	MergesNotRead int `json:"merges_not_read,omitempty"`
	// ItemsUnread and LandingsUnread say why the work items, and the records of
	// what landed, could not be read, empty where they could.
	ItemsUnread    string `json:"items_unread,omitempty"`
	LandingsUnread string `json:"landings_unread,omitempty"`
}

// ChangeOutcome is what became of one changed passage.
type ChangeOutcome struct {
	// Agreed says the passage was agreed as the change left it, or is now. No
	// outcome is kept for any other.
	Agreed bool `json:"agreed"`
	// Edit is what became of the edit, without its words, which the change
	// already gives. It is nil where Unread says why that is not known.
	Edit   *PassageEdit `json:"edit,omitempty"`
	Unread string       `json:"unread,omitempty"`
	// Item is the work item the outcome names, with what landed for it.
	Item *DeliveryItem `json:"item,omitempty"`
}

// ReadChangeOutcomes is what became of each edit ReadDocumentChanges lists for
// the document id names, up to the commit the reading was taken at. landings,
// read and records are as for ReadPassageDelivery. The work items and what
// landed are read only where an outcome names a work item.
func ReadChangeOutcomes(ctx context.Context, reading DesignDocuments, id string,
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error),
	read func(ctx context.Context, commit, path string) ([]byte, error), records DeliveryRecords) (ChangeOutcomes, error) {
	read = readOnce(read)
	changes, changed, err := readChanges(ctx, reading, id, landings, read)
	if err != nil {
		return ChangeOutcomes{}, err
	}
	line, _ := reading.FindTreeDocument(id)
	newest := readVersion(ctx, reading.Commit, line, read)
	if newest.problem != "" {
		return ChangeOutcomes{}, fmt.Errorf("read %s at %s: %s", line.Path, shortCommit(reading.Commit), newest.problem)
	}
	history, err := readHistory(ctx, reading.Commit, line, newest, landings, read)
	if err != nil {
		return ChangeOutcomes{}, err
	}
	followed := &followedChanges{history: history, edits: map[string][]PassageEdit{}}
	outcomes := ChangeOutcomes{Commit: reading.Commit, Landings: map[string][]ChangeOutcome{}}
	var named []DeliveryItem
	for i, landing := range changes.Landings {
		became := make([]ChangeOutcome, len(landing.Passages))
		for n, change := range landing.Passages {
			became[n] = followed.outcome(landing, change, changed[i][n])
			if item := itemNamed(became[n].Edit); item != "" {
				named = append(named, DeliveryItem{ID: item})
			}
		}
		outcomes.Landings[landing.Commit] = became
	}
	if len(named) == 0 {
		return outcomes, ctx.Err()
	}
	d, err := newDeliveryReading(ctx, reading, id, landings, read, records)
	if err != nil {
		return ChangeOutcomes{}, err
	}
	if d.noItems {
		outcomes.ItemsUnread = d.unread[len(d.unread)-1]
	}
	before := len(d.unread)
	landed, notRead := d.landedFor(ctx, named)
	outcomes.MergesNotRead, outcomes.LandingsUnread = notRead, strings.Join(d.unread[before:], "; ")
	for _, became := range outcomes.Landings {
		for n := range became {
			if id := itemNamed(became[n].Edit); id != "" {
				item := d.item(id)
				item.Landed = landed[id]
				became[n].Item = &item
			}
		}
	}
	return outcomes, ctx.Err()
}

// itemNamed is the work item an edit's outcome names, empty where it names none.
func itemNamed(edit *PassageEdit) string {
	if edit == nil || edit.Outcome != artifact.OutcomeExistingWork && edit.Outcome != artifact.OutcomeNewWork {
		return ""
	}
	return strings.TrimSpace(edit.Names)
}

// followedChanges is a document's history with the edits to each passage
// followed back through it so far.
type followedChanges struct {
	history passageHistory
	edits   map[string][]PassageEdit
}

// outcome is what became of one passage in a landed change.
func (f *followedChanges) outcome(landing DocumentLanding, change PassageChange, recorded changedPassage) ChangeOutcome {
	at := -1
	if change.Passage != "" {
		at = slices.IndexFunc(f.history.newest.passages, func(each artifact.PassageReading) bool {
			return cmp.Or(each.ID, each.Address) == change.Passage
		})
	}
	// A passage no longer in the document is followed by the identity it had.
	identity, agreed := recorded.identity, recorded.agreed
	if at >= 0 {
		now := f.history.newest.passages[at]
		identity, agreed = cmp.Or(now.ID, identity), agreed || now.Agreed
	}
	if !agreed {
		// The header may mark a passage agreed where no heading does.
		if recorded.headerProblem != "" {
			return ChangeOutcome{Unread: "the document's header as this change left it: " + recorded.headerProblem}
		}
		return ChangeOutcome{}
	}
	key := cmp.Or(identity, change.Passage)
	edits, followed := f.edits[key]
	if !followed {
		history := f.history
		history.identity = identity
		edits = history.edits(at)
		f.edits[key] = edits
	}
	became := PassageEdit{Revision: landing.Revision, State: f.unrecorded(landing.Commit)}
	if found := slices.IndexFunc(edits, func(edit PassageEdit) bool { return edit.landing == landing.Commit }); found >= 0 {
		became = edits[found]
		became.Before, became.After, became.Why, became.Impact, became.ImpactState = "", "", "", nil, ""
	}
	// An outcome may be recorded in a change that could not be read.
	if became.State != EditRecorded && len(f.history.unread) > 0 {
		return ChangeOutcome{Agreed: true, Unread: strings.Join(f.history.unread, "; ")}
	}
	return ChangeOutcome{Agreed: true, Edit: &became}
}

// unrecorded is what is known of an edit the history holds no outcome for.
func (f *followedChanges) unrecorded(commit string) string {
	at := slices.IndexFunc(f.history.commits, func(each doccoverage.Commit) bool { return each.ID == commit })
	if at >= 0 && !f.history.keptFrom()[at] {
		return EditBeforeOutcomes
	}
	return EditNotRecorded
}
