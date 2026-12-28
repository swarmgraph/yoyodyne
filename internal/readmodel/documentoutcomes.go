package readmodel

// What became of each edit to one passage, for the outcome panel on the page
// for its document (docs/designs/edit-outcomes.md, How the page reads it). A
// header keeps only its latest revision's outcomes and the later ones it has
// room for, so the passage is followed back through the file's own history in
// Git, read when the panel is opened and kept nowhere.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// MaxOutcomeCommits is how many of the latest landed changes to a document's
// file are read for what became of a passage's edits.
const MaxOutcomeCommits = 100

// What is known of what became of an edit.
const (
	// EditRecorded is an edit whose document records its outcome, or that it is
	// still open.
	EditRecorded = "recorded"
	// EditBeforeOutcomes is an edit made before outcomes were kept, which is
	// never counted as open.
	EditBeforeOutcomes = "before-outcomes"
	// EditNotRecorded is an edit made since, for which the history read holds
	// no outcome, such as one made by hand.
	EditNotRecorded = "not-recorded"
)

// ErrNoSuchPassage is a passage the document's text does not hold.
var ErrNoSuchPassage = errors.New("the document holds no such passage")

// OpenPassageEdit is an edit with no outcome yet, as the document's header
// records it, with the role that moves it next as a person reads it.
type OpenPassageEdit struct {
	artifact.OpenEdit
	Moves string `json:"moves"`
}

// PassageOutcomes is what became of each edit to one passage.
type PassageOutcomes struct {
	Commit  string `json:"commit"`
	Passage string `json:"passage"`
	// Agreed says the passage is agreed. Outcomes are kept only for agreed
	// passages, so for any other there are no edits here.
	Agreed bool `json:"agreed"`
	// Edits are newest first.
	Edits []PassageEdit `json:"edits"`
	// NotRead is how many landed changes to the file are older than the
	// MaxOutcomeCommits read.
	NotRead int `json:"not_read,omitempty"`
	// Unread is each change read whose text or header could not be, in words.
	Unread []string `json:"unread,omitempty"`
}

// PassageEdit is one edit to the passage and what became of it.
type PassageEdit struct {
	Revision int `json:"revision"`
	// At is when the edit was made, By who wrote it and Why, each left out for
	// an edit older than the history read.
	At  time.Time `json:"at,omitzero"`
	By  string    `json:"by,omitempty"`
	Why string    `json:"why,omitempty"`
	// Before and After are the passage's words either side of the edit.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	// State is one of the Edit values above. Outcome and Names are what the
	// document records, for a recorded one.
	State   string           `json:"state"`
	Outcome artifact.Outcome `json:"outcome,omitempty"`
	Names   string           `json:"names,omitempty"`
	// SettledIn is the revision that recorded the outcome of an edit that was
	// open until then, and nil for one recorded with the edit.
	SettledIn *int `json:"settled_in,omitempty"`
	// Moves is the role that moves an open edit next, and Opened since when.
	Moves  string    `json:"moves,omitempty"`
	Opened time.Time `json:"opened,omitzero"`
	// ImpactState is what the edit's account of what it affects is, one of the
	// Impact values (impactaccounts.go), and empty where the history read does
	// not hold the edit. Impact is the account, where one was given.
	ImpactState string         `json:"impact_state,omitempty"`
	Impact      *ImpactAccount `json:"impact,omitempty"`
	account     *artifact.Impact
}

// openPassageEdits is a header's open edits with their roles in words.
func openPassageEdits(edits []artifact.OpenEdit) []OpenPassageEdit {
	var open []OpenPassageEdit
	for _, edit := range edits {
		open = append(open, OpenPassageEdit{OpenEdit: edit, Moves: edit.Next.Title()})
	}
	return open
}

// openEditsIn is the open edits a document's file records. Most record none,
// so the header is read only where the field is there.
func openEditsIn(content []byte) []OpenPassageEdit {
	if !bytes.Contains(content, []byte("\nopen_edits:")) {
		return nil
	}
	recorded, err := artifact.ParseDocument(content)
	if err != nil {
		return nil
	}
	return openPassageEdits(recorded.OpenEdits)
}

// OpenEditOf is the open edit a revision made to the passage with an identity,
// as the reading's tree holds it.
func (d DesignDocuments) OpenEditOf(document, identity string, revision int) (OpenPassageEdit, bool) {
	line, _ := d.FindTreeDocument(document)
	for _, edit := range line.OpenEdits {
		if edit.Passage == identity && edit.Revision == revision {
			return edit, true
		}
	}
	return OpenPassageEdit{}, false
}

// NewsQuestion is what the role that moves an open edit next is asked when the
// owner asks for news of it from the page.
func NewsQuestion(edit OpenPassageEdit) string {
	return fmt.Sprintf("What is the news of the edit revision %d made to this passage? The document records it as open, with no outcome yet, since %s, and names the %s as the role that moves it next. Say where it stands and what it waits on.",
		edit.Revision, localMoment(edit.Opened), edit.Moves)
}

// ReadPassageOutcomes is what became of each edit to the passage of the
// document id names, given by its identity or its address, up to the commit the
// reading was taken at. landings and read are as ReadDocumentChanges takes
// them, and titles reads the titles of the work an account names. An id the tree does not hold is ErrNoSuchDocument, and a passage the
// text does not hold ErrNoSuchPassage.
func ReadPassageOutcomes(ctx context.Context, reading DesignDocuments, id, passage string,
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error),
	read func(ctx context.Context, commit, path string) ([]byte, error),
	titles func(ctx context.Context) (*WorkItemTitles, error)) (PassageOutcomes, error) {
	line, found := reading.FindTreeDocument(id)
	if !found {
		return PassageOutcomes{}, ErrNoSuchDocument
	}
	newest := readVersion(ctx, reading.Commit, line, read)
	if newest.problem != "" {
		return PassageOutcomes{}, fmt.Errorf("read %s at %s: %s", line.Path, shortCommit(reading.Commit), newest.problem)
	}
	at := -1
	for n, each := range newest.passages {
		if each.Address == passage || (each.ID != "" && each.ID == passage) {
			at = n
			break
		}
	}
	if at < 0 {
		return PassageOutcomes{}, ErrNoSuchPassage
	}
	outcomes := PassageOutcomes{Commit: reading.Commit, Passage: passage, Agreed: newest.passages[at].Agreed, Edits: []PassageEdit{}}
	if !outcomes.Agreed {
		return outcomes, nil
	}
	// Listing the commits is one question to Git however many there are, so
	// all are listed to count the ones not read.
	commits, err := landings(ctx, reading.Commit, line.Path, math.MaxInt32)
	if err != nil {
		return PassageOutcomes{}, fmt.Errorf("read the history of %s at %s: %w", line.Path, shortCommit(reading.Commit), err)
	}
	outcomes.NotRead = max(0, len(commits)-MaxOutcomeCommits)
	history := passageHistory{identity: newest.passages[at].ID, open: newest.header.OpenEdits, whole: outcomes.NotRead == 0}
	for _, commit := range commits[:len(commits)-outcomes.NotRead] {
		version := readVersion(ctx, commit.ID, line, read)
		switch {
		case ctx.Err() != nil:
			return PassageOutcomes{}, ctx.Err()
		case version.problem != "":
			outcomes.Unread = append(outcomes.Unread, fmt.Sprintf("the document as the change at %s left it: %s", shortCommit(commit.ID), version.problem))
			continue
		case version.headerProblem != "":
			outcomes.Unread = append(outcomes.Unread, fmt.Sprintf("the document's header as the change at %s left it: %s", shortCommit(commit.ID), version.headerProblem))
		}
		history.versions = append(history.versions, version)
		history.commits = append(history.commits, commit)
	}
	outcomes.Edits = history.edits(at)
	names := &impactNames{reading: reading, read: read, titles: titles}
	for i := range outcomes.Edits {
		edit := &outcomes.Edits[i]
		if edit.account != nil {
			account := names.account(ctx, edit.account, func(entry artifact.PassageImpact) bool { return entry.Passage == history.identity })
			edit.Impact = &account
		}
	}
	return outcomes, nil
}

// passageHistory is the versions of a document that could be read, newest
// first, each with the change that landed it, for one passage. whole says no
// older change was left unread.
type passageHistory struct {
	identity string
	open     []artifact.OpenEdit
	whole    bool
	versions []*documentVersion
	commits  []doccoverage.Commit
}

// edits is each edit to the passage that stands at index at of the newest
// version: one the document records an outcome for, and one that changed its
// words with none recorded. The oldest version is compared with nothing, so a
// document's creation, which edits nothing agreed, is no edit.
func (h passageHistory) edits(at int) []PassageEdit {
	edits := []PassageEdit{}
	kept := h.keptFrom()
	for i, version := range h.versions {
		var older *documentVersion
		if i+1 < len(h.versions) {
			older = h.versions[i+1]
		}
		revised := h.broughtItsChangedLine(i)
		before := -1
		if older != nil && at >= 0 {
			if earlier, continued := artifact.ContinuedPassages(older.passages, version.passages)[at]; continued {
				before = earlier
			}
		}
		edit := PassageEdit{Revision: version.revision, At: h.commits[i].At, State: EditNotRecorded}
		if at >= 0 {
			edit.After = version.passages[at].Words
		}
		if before >= 0 {
			edit.Before = older.passages[before].Words
		}
		if revised && !version.changed.At.IsZero() {
			edit.At, edit.By, edit.Why = version.changed.At, version.changed.By.Title(), version.changed.Reason
		}
		entry, recorded := h.entryIn(version)
		switch {
		case recorded && revised:
			edit.State, edit.Outcome, edit.Names = EditRecorded, entry.Outcome, entry.Names
			switch {
			case entry.Outcome == artifact.OutcomeWordingOnly:
				edit.ImpactState = ImpactNotNeeded
			case version.changed.Impact != nil:
				edit.ImpactState, edit.account = ImpactGiven, version.changed.Impact
			default:
				edit.ImpactState = ImpactBeforeRecord
			}
			// A later revision may have changed no text, so the edit's own
			// number is the one the passage was last changed in.
			if at >= 0 && version.passages[at].ID == h.identity && version.passages[at].Changed > 0 {
				edit.Revision = version.passages[at].Changed
			}
			edits = append(edits, edit)
		case older != nil && at >= 0 && edit.After != edit.Before:
			// Every edit made since accounts were kept has an outcome beside it.
			edit.ImpactState = ImpactBeforeRecord
			if !kept[i] {
				edit.State = EditBeforeOutcomes
			}
			edits = append(edits, edit)
		}
		at = before
	}
	return h.withSettled(edits)
}

// keptFrom says of each version whether it, or one before it, records any
// outcome: an edit made with none anywhere behind it was made before outcomes
// were kept.
func (h passageHistory) keptFrom() []bool {
	kept := make([]bool, len(h.versions)+1)
	for i := len(h.versions) - 1; i >= 0; i-- {
		version := h.versions[i]
		kept[i] = kept[i+1] || len(version.changed.Outcomes)+len(version.header.OpenEdits)+len(version.header.Settled) > 0
	}
	return kept
}

// broughtItsChangedLine says the version at i is the first with its changed
// line, passing over older versions whose header could not be read.
func (h passageHistory) broughtItsChangedLine(i int) bool {
	for _, older := range h.versions[i+1:] {
		if older.headerProblem == "" {
			return !older.changed.At.Equal(h.versions[i].changed.At)
		}
	}
	return true
}

func (h passageHistory) entryIn(version *documentVersion) (artifact.PassageOutcome, bool) {
	for _, entry := range version.changed.Outcomes {
		if h.identity != "" && entry.Passage == h.identity {
			return entry, true
		}
	}
	return artifact.PassageOutcome{}, false
}

// withSettled gives each edit recorded as open the outcome settled for it
// later, or the role that moves it next while it is still open, and adds an
// edit either names that the history read does not reach.
func (h passageHistory) withSettled(edits []PassageEdit) []PassageEdit {
	if h.identity == "" {
		return edits
	}
	editOf := func(revision int) *PassageEdit {
		for i := range edits {
			if edits[i].Revision == revision && edits[i].State == EditRecorded {
				return &edits[i]
			}
		}
		edits = append(edits, PassageEdit{Revision: revision, State: EditRecorded})
		return &edits[len(edits)-1]
	}
	settled := map[int]bool{}
	for i := len(h.versions) - 1; i >= 0; i-- {
		for _, entry := range h.versions[i].header.Settled {
			if entry.Passage != h.identity || settled[entry.Revision] {
				continue
			}
			settled[entry.Revision] = true
			edit := editOf(entry.Revision)
			edit.Outcome, edit.Names = entry.Outcome, entry.Names
			// The oldest version read may have carried it for some time.
			if i < len(h.versions)-1 || h.whole {
				in := h.versions[i].revision
				edit.SettledIn = &in
			}
		}
	}
	open := map[int]bool{}
	for _, entry := range h.open {
		if entry.Passage == h.identity {
			open[entry.Revision] = true
			edit := editOf(entry.Revision)
			edit.Outcome, edit.Names = artifact.OutcomeOpen, ""
			edit.Moves, edit.Opened = entry.Next.Title(), entry.Opened
		}
	}
	for i, edit := range edits {
		if edit.Outcome == artifact.OutcomeOpen && !open[edit.Revision] {
			// No longer open, and the change that settled it could not be read.
			edits[i].State, edits[i].Outcome, edits[i].Names = EditNotRecorded, "", ""
		}
	}
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].Revision > edits[j].Revision })
	return edits
}
