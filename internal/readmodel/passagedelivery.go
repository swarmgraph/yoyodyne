package readmodel

// The delivery of one agreed passage, for the delivery panel on the page for
// its document (docs/designs/delivery-made-real.md, How the page reads it): the
// epics, open work and landed changes that carry it out. A link between a
// passage and a work item has two sides, each its own writer's record: an
// outcome in the document's header, and a line in the item's notes
// (goal.PassagesIn). Both are read, with the item's goal line, each time the
// panel is opened, and nothing here is kept.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/goal"
)

const (
	// MaxDeliveryItems is the most work items listed for one passage.
	MaxDeliveryItems = 100
	// MaxDeliveryMerges is how many of the newest merge commits are read for
	// changes that landed before the merge queue kept its records.
	MaxDeliveryMerges = 1000
)

// DeliveryRecords is what a delivery is read from besides the documents. Each
// is asked for once a reading, and one that fails is said in the answer.
type DeliveryRecords struct {
	// Items is every work item the tracker holds, closed ones included.
	Items func(ctx context.Context) ([]beads.WorkItem, error)
	// Epics is each epic with the work items in it. An error may come with the
	// epics that could be read.
	Epics func() ([]EpicItems, error)
	Goals func() (goal.Set, error)
	// Queues is the merge queues, and nil where there are none to read.
	Queues func() (MergeQueues, error)
	// Merges is the newest merge commits up to a commit, and how many are older.
	Merges func(ctx context.Context, commit string, limit int) ([]doccoverage.Merge, int, error)
	// Placed is the work items as the work items page last placed them, whose
	// words for an item's state are used here. It may be nil.
	Placed []WorkItemRow
	// Verification is what the passage's state is read from.
	Verification VerificationRecords
}

// EpicItems is one epic and every work item in it.
type EpicItems struct {
	ID    string
	Items []string
	// NamedAt is when the operator last named it, and Earlier each of Items that
	// only an earlier naming of it had.
	NamedAt time.Time
	Earlier []string
}

// NamedEpicItems is the epics the operator named, each with its members and the
// pieces that joined it. Where what joined cannot be read, the members are given
// with the error.
func NamedEpicItems(records EpicRecords) ([]EpicItems, error) {
	record, err := records.Named()
	if err != nil {
		return nil, fmt.Errorf("the epics could not be read: %w", err)
	}
	view, _, err := records.Progress(record)
	if err != nil {
		err = fmt.Errorf("the pieces that joined each epic could not be read: %w", err)
	}
	var epics []EpicItems
	for _, epic := range record.Epics {
		at := slices.IndexFunc(epics, func(each EpicItems) bool { return each.ID == epic.WorkItemID })
		if at < 0 {
			epics = append(epics, EpicItems{ID: epic.WorkItemID})
			at = len(epics) - 1
		}
		named := view.Items(epic)
		epics[at].NamedAt = epic.NamedAt
		epics[at].Earlier = slices.DeleteFunc(slices.Clone(epics[at].Items), func(item string) bool { return slices.Contains(named, item) })
		for _, item := range named {
			if !slices.Contains(epics[at].Items, item) {
				epics[at].Items = append(epics[at].Items, item)
			}
		}
	}
	return epics, err
}

// PassageDelivery is what carries out one passage.
type PassageDelivery struct {
	Commit  string `json:"commit"`
	Passage string `json:"passage"`
	// Agreed says the passage is agreed. Work is linked to no other passage, so
	// for any other there is nothing here.
	Agreed bool `json:"agreed"`
	// Goal says the passage is a goal, so Attributed is the work whose goal line
	// names it and no line or outcome links.
	Goal       bool           `json:"goal,omitempty"`
	Epics      []DeliveryEpic `json:"epics"`
	Open       []DeliveryItem `json:"open"`
	Landed     []DeliveryItem `json:"landed"`
	Closed     []DeliveryItem `json:"closed"`
	Attributed []DeliveryItem `json:"attributed"`
	// Removed is the open work naming a passage this document no longer has.
	Removed []DeliveryItem `json:"removed"`
	// LeftOut is how many linked items are not listed, past MaxDeliveryItems.
	LeftOut int `json:"left_out,omitempty"`
	// MergesNotRead is how many merge commits are older than the ones read for
	// an item the merge queue's record names no landing of.
	MergesNotRead int `json:"merges_not_read,omitempty"`
	// CommitsNotRead is how many changes to the document are older than the ones
	// read for the outcomes that link work.
	CommitsNotRead int `json:"commits_not_read,omitempty"`
	// Checks is whether the passage has been checked (passageverification.go),
	// and nil for one that is not agreed.
	Checks *PassageStanding `json:"checks,omitempty"`
	// Unread is each record that could not be read, in words. While there is
	// one, every list may lack some.
	Unread []string `json:"unread,omitempty"`
}

// DeliveryItem is one work item linked to a passage.
type DeliveryItem struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
	// StateKey and DetailKey are what the work items page keys the state's
	// colour by, empty where that page has not placed the item.
	StateKey  WorkItemStateKey  `json:"state_key,omitempty"`
	DetailKey WorkItemDetailKey `json:"detail_key,omitempty"`
	// Says is which side recorded the link, and at which revision.
	Says   string            `json:"says"`
	Flag   *DeliveryFlag     `json:"flag,omitempty"`
	Landed []DeliveryLanding `json:"landed,omitempty"`
	closed bool
	direct bool
}

// DeliveryFlag is why a link needs its role's attention: the passage's words
// changed after it was recorded, or the document no longer has the passage. It
// is worked out on every read and kept nowhere.
type DeliveryFlag struct {
	// State is what the flag is, in the page's own word for it.
	State string `json:"state"`
	Says  string `json:"says"`
	Next  string `json:"next"`
	// Passage is the passage's name in words, and Open its identity where the
	// document still has it.
	Passage string `json:"passage"`
	Open    string `json:"open,omitempty"`
}

// DeliveryLanding is one change that landed for an item.
type DeliveryLanding struct {
	Commit string    `json:"commit"`
	At     time.Time `json:"at,omitzero"`
	Says   string    `json:"says"`
}

// DeliveryEpic is one epic and each passage it serves.
type DeliveryEpic struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
	// StateKey and DetailKey are as on DeliveryItem.
	StateKey  WorkItemStateKey  `json:"state_key,omitempty"`
	DetailKey WorkItemDetailKey `json:"detail_key,omitempty"`
	Passages  []DeliveryPassage `json:"passages"`
}

// DeliveryPassage is one passage an epic's work serves, at the revision its
// link names, which is nil where none was recorded. Address is empty where the
// passage is not in the tree's documents now.
type DeliveryPassage struct {
	Document string `json:"document"`
	Passage  string `json:"passage"`
	Name     string `json:"name"`
	Address  string `json:"address,omitempty"`
	Revision *int   `json:"revision,omitempty"`
	Says     string `json:"says"`
}

// DocumentDelivery is the open work whose link to a passage of one document
// needs its role's attention, for the Conflicts view.
type DocumentDelivery struct {
	Commit  string         `json:"commit"`
	Flagged []DeliveryItem `json:"flagged"`
	Unread  []string       `json:"unread,omitempty"`
}

// deliveryLink is how one item is linked to the passage.
type deliveryLink struct {
	line *goal.ServedPassage
	// edit is the newest edit whose outcome names the item.
	edit *PassageEdit
	// ended says the item's notes record that it no longer serves the passage,
	// which is looked for only where an outcome links it.
	ended bool
	goal  bool
}

func (l deliveryLink) says() string {
	switch {
	case l.line != nil && l.edit != nil:
		return fmt.Sprintf("Recorded by both: the work item, at revision %d, and the document, for its revision %d.", l.line.Revision, l.edit.Revision)
	case l.line != nil:
		return fmt.Sprintf("Recorded by the work item, at revision %d.", l.line.Revision)
	case l.edit != nil:
		says := fmt.Sprintf("Recorded by the document only, for its revision %d.", l.edit.Revision)
		if l.ended {
			says += " The work item has since recorded that it no longer serves this passage."
		}
		return says
	}
	return "Recorded by the work item, which names this goal. The revision it was admitted against was not recorded."
}

func (l deliveryLink) revision() *int {
	switch {
	case l.line != nil:
		return &l.line.Revision
	case l.edit != nil:
		return &l.edit.Revision
	}
	return nil
}

// deliveryReading is one reading of a document's delivery.
type deliveryReading struct {
	reading  DesignDocuments
	line     TreeDocument
	now      *documentVersion
	read     func(ctx context.Context, commit, path string) ([]byte, error)
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error)
	records  DeliveryRecords
	names    *impactNames
	items    map[string]beads.WorkItem
	order    []string
	noItems  bool
	placed   map[string]WorkItemRow
	unread   []string
	// said is the other documents unread already names.
	said map[string]bool
}

func newDeliveryReading(ctx context.Context, reading DesignDocuments, id string,
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error),
	read func(ctx context.Context, commit, path string) ([]byte, error), records DeliveryRecords) (*deliveryReading, error) {
	line, found := reading.FindTreeDocument(id)
	if !found {
		return nil, ErrNoSuchDocument
	}
	d := &deliveryReading{reading: reading, line: line, landings: landings, read: readOnce(read), records: records, items: map[string]beads.WorkItem{}, placed: map[string]WorkItemRow{}, said: map[string]bool{}}
	if d.now = readVersion(ctx, reading.Commit, line, d.read); d.now.problem != "" {
		return nil, fmt.Errorf("read %s at %s: %s", line.Path, shortCommit(reading.Commit), d.now.problem)
	}
	d.names = &impactNames{reading: reading, read: d.read}
	if d.now.headerProblem != "" {
		d.unread = append(d.unread, "the document's header, which records its passages' identities: "+d.now.headerProblem)
	}
	items, err := records.Items(ctx)
	if err != nil {
		d.noItems = true
		d.unread = append(d.unread, "the work items: "+err.Error())
	}
	for _, item := range items {
		d.items[item.ID] = item
		d.order = append(d.order, item.ID)
	}
	for _, row := range records.Placed {
		d.placed[row.ID] = row
	}
	return d, nil
}

// readOnce is read answering a file it has read before from memory: one
// delivery follows the same history for outcomes and for removed passages.
func readOnce(read func(ctx context.Context, commit, path string) ([]byte, error)) func(ctx context.Context, commit, path string) ([]byte, error) {
	held := map[[2]string][]byte{}
	return func(ctx context.Context, commit, path string) ([]byte, error) {
		if content, found := held[[2]string{commit, path}]; found {
			return content, nil
		}
		content, err := read(ctx, commit, path)
		if err == nil {
			held[[2]string{commit, path}] = content
		}
		return content, err
	}
}

// ReadPassageDelivery is what carries out the passage of the document id names,
// given by its identity or its address, up to the commit the reading was taken
// at. landings and read are as ReadDocumentChanges takes them. An id the tree
// does not hold is ErrNoSuchDocument, and a passage the text does not hold
// ErrNoSuchPassage. An identity asked for while the header that records
// identities cannot be read is an error of its own, because whether the
// document holds that passage is not known.
func ReadPassageDelivery(ctx context.Context, reading DesignDocuments, id, passage string,
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error),
	read func(ctx context.Context, commit, path string) ([]byte, error), records DeliveryRecords) (PassageDelivery, error) {
	d, err := newDeliveryReading(ctx, reading, id, landings, read, records)
	if err != nil {
		return PassageDelivery{}, err
	}
	here, found := d.now.passageNamed(passage)
	if !found && d.now.headerProblem != "" && ValidPassageIdentity(passage) {
		return PassageDelivery{}, fmt.Errorf("the header of %s, which records its passages' identities, could not be read at %s: %s", d.line.Path, shortCommit(reading.Commit), d.now.headerProblem)
	}
	if !found {
		return PassageDelivery{}, ErrNoSuchPassage
	}
	delivery := PassageDelivery{Commit: reading.Commit, Passage: passage, Agreed: here.Agreed,
		Epics: []DeliveryEpic{}, Open: []DeliveryItem{}, Landed: []DeliveryItem{}, Closed: []DeliveryItem{}, Attributed: []DeliveryItem{}, Removed: []DeliveryItem{}}
	if !here.Agreed {
		return delivery, nil
	}
	delivery.Goal = d.line.Kind == string(artifact.KindGoals) && here.AgreedBy != "marked"
	checks := verifying{commit: reading.Commit, line: d.line, now: d.now, landings: landings, read: d.read, records: records.Verification}
	delivery.Checks = checks.passageStanding(ctx, here)
	links := d.links(ctx, here, &delivery)
	delivery.Epics = d.epics(ctx, here, links)

	listed := d.linkedItems(links, here)
	delivery.LeftOut = max(0, len(listed)-MaxDeliveryItems)
	listed = listed[:len(listed)-delivery.LeftOut]
	landed, notRead := d.landedFor(ctx, listed)
	delivery.MergesNotRead = notRead
	for _, item := range listed {
		item.Landed = landed[item.ID]
		if !item.direct {
			delivery.Attributed = append(delivery.Attributed, item)
			continue
		}
		if len(item.Landed) > 0 {
			delivery.Landed = append(delivery.Landed, item)
		}
		if !item.closed {
			item.Landed = nil
			delivery.Open = append(delivery.Open, item)
		} else if len(item.Landed) == 0 {
			delivery.Closed = append(delivery.Closed, item)
		}
	}
	delivery.Removed = d.flagged(ctx, true)
	delivery.Unread = d.unread
	return delivery, ctx.Err()
}

// ReadDocumentDelivery is every flagged link to the document id names.
func ReadDocumentDelivery(ctx context.Context, reading DesignDocuments, id string,
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error),
	read func(ctx context.Context, commit, path string) ([]byte, error), records DeliveryRecords) (DocumentDelivery, error) {
	d, err := newDeliveryReading(ctx, reading, id, landings, read, records)
	if err != nil {
		return DocumentDelivery{}, err
	}
	flagged := d.flagged(ctx, false)
	return DocumentDelivery{Commit: reading.Commit, Flagged: flagged, Unread: d.unread}, ctx.Err()
}

// links is each item linked to the passage, by its identifier.
func (d *deliveryReading) links(ctx context.Context, here artifact.PassageReading, delivery *PassageDelivery) map[string]*deliveryLink {
	links := map[string]*deliveryLink{}
	of := func(id string) *deliveryLink {
		if links[id] == nil {
			links[id] = &deliveryLink{}
		}
		return links[id]
	}
	outcomes, err := ReadPassageOutcomes(ctx, d.reading, d.line.ID, here.Address, d.landings, d.read,
		func(context.Context) (*WorkItemTitles, error) { return &WorkItemTitles{unreadable: true}, nil })
	if err != nil {
		d.unread = append(d.unread, "the outcomes the document records: "+err.Error())
	}
	delivery.CommitsNotRead = outcomes.NotRead
	d.unread = append(d.unread, outcomes.Unread...)
	for i := range outcomes.Edits {
		edit := &outcomes.Edits[i]
		named := strings.TrimSpace(edit.Names)
		if named != "" && (edit.Outcome == artifact.OutcomeExistingWork || edit.Outcome == artifact.OutcomeNewWork) && of(named).edit == nil {
			of(named).edit = edit
		}
	}
	var goals goal.Set
	if delivery.Goal {
		if goals, err = d.records.Goals(); err != nil {
			d.unread = append(d.unread, "the recorded goals: "+err.Error())
		}
	}
	for _, id := range d.order {
		notes := d.items[id].WithText().Notes
		for _, line := range goal.PassagesIn(notes) {
			if here.ID != "" && line.Document == d.line.ID && line.Passage == here.ID {
				of(id).line = &line
			}
		}
		if link := links[id]; link != nil && here.ID != "" {
			link.ended = goal.PassageEnded(notes, d.line.ID, here.ID)
		}
		if !delivery.Goal || err != nil {
			continue
		}
		if named, recorded := goal.NamedIn(notes); recorded {
			if attributed := goals.Attribute(named); attributed.Resolved() && isGoal(attributed.Goal, d.line.ID, here.Words) {
				of(id).goal = true
			}
		}
	}
	return links
}

// isGoal says a goal is the one a passage of its document states: by its
// identifier where the passage opens with one, and otherwise by its words, which
// the passage holds before what the goal supports.
func isGoal(stated goal.Goal, document, words string) bool {
	if stated.ArtifactID != document {
		return false
	}
	identity, statement := goal.SplitIdentity(words)
	if identity != "" || stated.Identity != "" {
		return identity == stated.Identity
	}
	return strings.HasPrefix(goal.Folded(statement), goal.Folded(stated.Statement))
}

// linkedItems is every linked item, the ones linked by a line or an outcome
// first, open work before closed, and the newest first.
func (d *deliveryReading) linkedItems(links map[string]*deliveryLink, here artifact.PassageReading) []DeliveryItem {
	listed := []DeliveryItem{}
	for id, link := range links {
		item := d.item(id)
		item.Says, item.direct = link.says(), link.line != nil || link.edit != nil
		if link.line != nil && !item.closed {
			item.Flag = d.olderFlag(id, *link.line, here)
		}
		listed = append(listed, item)
	}
	last := func(is bool) int {
		if is {
			return 1
		}
		return 0
	}
	slices.SortFunc(listed, func(a, b DeliveryItem) int {
		return cmp.Or(last(!a.direct)-last(!b.direct), last(a.closed)-last(b.closed),
			d.items[b.ID].CreatedAt.Compare(d.items[a.ID].CreatedAt), strings.Compare(a.ID, b.ID))
	})
	return listed
}

// item is a work item by its title and state. The state is the one the work
// items page gives it, and the tracker's own where that page has not placed it.
func (d *deliveryReading) item(id string) DeliveryItem {
	listed := DeliveryItem{ID: id}
	item, held := d.items[id]
	switch {
	case d.noItems:
		listed.Title, listed.State = "A work item whose title could not be read", "State could not be read"
		listed.DetailKey = DetailUnreadable
		return listed
	case !held:
		listed.Title, listed.State = "A work item the tracker does not hold", "State not known"
		return listed
	}
	listed.closed = strings.TrimSpace(item.Status) == "closed"
	if listed.Title = singleLine(item.Title, maxCitedTitleBytes); listed.Title == "" {
		listed.Title = "A work item with no title recorded"
	}
	if row, placed := d.placed[id]; placed {
		for _, state := range WorkItemStates() {
			// An item closed or opened since the page placed it is not in the
			// state that page still gives it.
			if state.Key != row.State || state.Finished != listed.closed {
				continue
			}
			listed.State, listed.StateKey, listed.DetailKey = state.Name, row.State, row.Detail
			for _, detail := range state.Details {
				if detail.Key == row.Detail && detail.Name != state.Name {
					listed.Detail = detail.Name
				}
			}
			return listed
		}
	}
	listed.State = "Not finished"
	if listed.closed {
		listed.State = "Closed"
	}
	return listed
}

// epics is each epic with a linked item in it, and every passage its items
// serve. An item linked to this passage by its document or its goal alone has no
// line of its own, so that link is added.
func (d *deliveryReading) epics(ctx context.Context, here artifact.PassageReading, links map[string]*deliveryLink) []DeliveryEpic {
	found := []DeliveryEpic{}
	epics, err := d.records.Epics()
	if err != nil {
		d.unread = append(d.unread, err.Error())
	}
	hereID := cmp.Or(here.ID, here.Address)
	for _, epic := range epics {
		if !slices.ContainsFunc(epic.Items, func(item string) bool { return links[item] != nil }) {
			continue
		}
		listed := d.item(epic.ID)
		entry := DeliveryEpic{ID: epic.ID, Title: listed.Title, State: listed.State, Detail: listed.Detail, StateKey: listed.StateKey, DetailKey: listed.DetailKey, Passages: []DeliveryPassage{}}
		add := func(served DeliveryPassage) {
			if !slices.ContainsFunc(entry.Passages, func(each DeliveryPassage) bool {
				return each.Document == served.Document && each.Passage == served.Passage && each.Says == served.Says
			}) {
				entry.Passages = append(entry.Passages, served)
			}
		}
		for _, item := range epic.Items {
			if link := links[item]; link != nil {
				add(DeliveryPassage{Document: d.line.ID, Passage: hereID, Name: passageName(d.line, here), Address: passageAddress(d.line, hereID),
					Revision: link.revision(), Says: link.says()})
			}
		}
		for _, item := range epic.Items {
			for _, line := range goal.PassagesIn(d.items[item].WithText().Notes) {
				if line.Document != d.line.ID || line.Passage != here.ID {
					add(d.served(ctx, line))
				}
			}
		}
		found = append(found, entry)
	}
	return found
}

// served is a passage a work item's line names, as the tree holds it now. One in
// a document whose text or header could not be read is said to be unread, since
// whether the document still holds it is not known.
func (d *deliveryReading) served(ctx context.Context, line goal.ServedPassage) DeliveryPassage {
	served := DeliveryPassage{Document: line.Document, Passage: line.Passage, Revision: &line.Revision, Says: deliveryLink{line: &line}.says()}
	document, passage, found := d.names.find(ctx, line.Document, line.Passage)
	switch {
	case found:
		served.Name, served.Address = passageName(document, passage), passageAddress(document, line.Passage)
	case document.ID == "":
		served.Name = "A passage of a document that is not in the tree as last read"
	case d.unreadDocument(document):
		served.Name = shortTitle(document) + ", a passage that could not be read"
	default:
		served.Name = shortTitle(document) + ", a passage its text no longer holds"
	}
	return served
}

// unreadDocument reports whether the text or header of a document names has
// looked in could not be read, and names it in unread once. This document's own
// header is named there already.
func (d *deliveryReading) unreadDocument(document TreeDocument) bool {
	version := d.names.held[document.ID]
	problem := cmp.Or(version.problem, version.headerProblem)
	if problem == "" {
		return false
	}
	if document.ID != d.line.ID && !d.said[document.ID] {
		d.said[document.ID] = true
		d.unread = append(d.unread, shortTitle(document)+", which an epic's work serves: "+problem)
	}
	return true
}

// mover is the role that admitted an item, which is who records its passages
// again, or that it no longer serves one. Only the two roles that admit work can, so any other item is the Lead
// Product Manager's.
func (d *deliveryReading) mover(id string) string {
	if by := d.items[id].Origin.AdmittedBy; by == domain.RoleDevelopmentManager {
		return by.Title()
	}
	return domain.RoleProductManager.Title()
}

// olderFlag flags a line recorded before the revision that last changed the
// passage's words, and is nil for any other.
func (d *deliveryReading) olderFlag(id string, line goal.ServedPassage, now artifact.PassageReading) *DeliveryFlag {
	if line.Revision >= now.Changed {
		return nil
	}
	next := d.mover(id)
	return &DeliveryFlag{State: "Based on an older revision", Next: next, Passage: passageName(d.line, now), Open: line.Passage,
		Says: fmt.Sprintf("This work was last recorded against revision %d, and revision %d has changed the passage's words since. The %s moves it next, by recording that the work serves the passage as it reads now or that it no longer serves it, or by closing the item.",
			line.Revision, now.Changed, next)}
}

// flagged is the open work with a flagged link to this document, each link once.
// With removed set it is only the work naming a passage the document no longer
// has.
func (d *deliveryReading) flagged(ctx context.Context, removed bool) []DeliveryItem {
	flagged := []DeliveryItem{}
	if d.now.headerProblem != "" {
		return flagged
	}
	gone := map[string]*DeliveryFlag{}
	for _, id := range d.order {
		if strings.TrimSpace(d.items[id].Status) == "closed" {
			continue
		}
		for _, line := range goal.PassagesIn(d.items[id].WithText().Notes) {
			if line.Document != d.line.ID {
				continue
			}
			item := d.item(id)
			item.Says = deliveryLink{line: &line}.says()
			at := slices.IndexFunc(d.now.passages, func(each artifact.PassageReading) bool { return each.ID == line.Passage })
			if at < 0 {
				item.Flag = &DeliveryFlag{State: "Serves a removed passage", Next: d.mover(id), Open: line.Passage}
				gone[line.Passage] = nil
				item.Flag.Says = fmt.Sprintf("This work was last recorded against revision %d, and", line.Revision)
			} else if !removed {
				item.Flag = d.olderFlag(id, line, d.now.passages[at])
			}
			if item.Flag != nil {
				flagged = append(flagged, item)
			}
		}
	}
	if len(gone) == 0 {
		return flagged
	}
	d.findRemoved(ctx, gone)
	for i := range flagged {
		if found, isGone := gone[flagged[i].Flag.Open]; isGone {
			flag := flagged[i].Flag
			flag.Passage, flag.Open = found.Passage, ""
			flag.Says += " " + found.Says + fmt.Sprintf(" The %s moves it next, by recording that the work no longer serves the passage, or by closing the item.", flag.Next)
		}
	}
	return flagged
}

// findRemoved finds, for each identity, the revision that removed its passage
// and what the passage said, in the changes ReadPassageOutcomes would read.
func (d *deliveryReading) findRemoved(ctx context.Context, gone map[string]*DeliveryFlag) {
	for identity := range gone {
		gone[identity] = &DeliveryFlag{Passage: shortTitle(d.line) + ", a passage its text no longer holds"}
	}
	// notFound is what is said of each passage still looked for.
	notFound := func(why string) {
		for _, flag := range gone {
			if flag.Open == "" {
				flag.Says = "this document no longer has the passage. " + why
			}
		}
	}
	commits, err := d.landings(ctx, d.reading.Commit, d.line.Path, MaxOutcomeCommits)
	if err != nil {
		d.unread = append(d.unread, "the document's history, for the revision that removed a passage: "+err.Error())
		notFound("Its history could not be read, so which revision removed the passage is not known.")
		return
	}
	// newer is the oldest version read so far, which holds none still looked
	// for, and skipped says one between it and the next could not be read.
	newer, skipped, left, unread := d.now, false, len(gone), 0
	for _, commit := range commits {
		if left == 0 || ctx.Err() != nil {
			break
		}
		version := readVersion(ctx, commit.ID, d.line, d.read)
		if version.problem != "" || version.headerProblem != "" {
			skipped = true
			unread++
			continue
		}
		for identity, flag := range gone {
			at := slices.IndexFunc(version.passages, func(each artifact.PassageReading) bool { return each.ID == identity })
			if at < 0 || flag.Open != "" {
				continue
			}
			flag.Open = identity
			left--
			flag.Passage = passageName(d.line, version.passages[at])
			flag.Says = fmt.Sprintf("revision %d removed the passage from this document.", newer.revision)
			if skipped {
				flag.Says = fmt.Sprintf("the passage was gone from this document by revision %d; a change between could not be read, so it may have gone earlier.", newer.revision)
			}
		}
		newer, skipped = version, false
	}
	if unread > 0 {
		notFound(fmt.Sprintf("Which revision removed it is not known: %s to the document could not be read.", counted(unread, "change", "changes")))
		return
	}
	notFound(fmt.Sprintf("Which revision removed it was not found in its latest %d changes.", MaxOutcomeCommits))
}

// landedFor is what landed for each item: from the merge queues' records, and
// for an item they name no landing of, the newest merge commit whose first line
// names it. The number is how many merge commits were not read.
func (d *deliveryReading) landedFor(ctx context.Context, items []DeliveryItem) (map[string][]DeliveryLanding, int) {
	landed := map[string][]DeliveryLanding{}
	if len(items) == 0 {
		return landed, 0
	}
	wanted := map[string]bool{}
	for _, item := range items {
		wanted[item.ID] = true
	}
	if err := d.queueLandings(wanted, landed); err != nil {
		d.unread = append(d.unread, "the merge queue's record of what landed: "+err.Error())
	}
	named := map[string]string{}
	for id := range wanted {
		if len(landed[id]) == 0 {
			named[id], named[branchItem(id)] = id, id
		}
	}
	if len(named) == 0 {
		return landed, 0
	}
	merges, notRead, err := d.records.Merges(ctx, d.reading.Commit, MaxDeliveryMerges)
	if err != nil {
		d.unread = append(d.unread, "the merge commits on the main branch: "+err.Error())
		return landed, 0
	}
	for _, merge := range merges {
		if id := named[mergedItem(merge.Subject)]; id != "" && len(landed[id]) == 0 {
			landed[id] = []DeliveryLanding{{Commit: merge.ID, At: merge.At, Says: "from the first line of its merge commit"}}
		}
	}
	return landed, notRead
}

func (d *deliveryReading) queueLandings(wanted map[string]bool, landed map[string][]DeliveryLanding) error {
	store, err := d.records.Queues()
	if err != nil || store == nil {
		return err
	}
	keys, err := store.Keys()
	if err != nil {
		return err
	}
	var problems []error
	for _, key := range keys {
		entries, err := store.Entries(key)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		queues, done := landingsOnce(store, key)
		for _, entry := range entries {
			if !wanted[entry.WorkItemID] {
				continue
			}
			landing, found, err := queues.Landing(key, entry.EntryID)
			if err != nil {
				problems = append(problems, err)
				continue
			}
			read := QueueEntryStanding{EntryID: entry.EntryID}
			if !found || !placedByLanding(&read, landing) || read.State != QueueEntryLanded && read.State != QueueEntryRecording || read.Landed == "" {
				continue
			}
			setStep(&read, entry, landing, nil, nil)
			if read.left.IsZero() && read.StepSince != nil {
				read.left = *read.StepSince
			}
			landed[entry.WorkItemID] = append(landed[entry.WorkItemID], DeliveryLanding{Commit: read.Landed, At: read.left, Says: "from the merge queue's record"})
		}
		done()
	}
	for _, landings := range landed {
		slices.SortStableFunc(landings, func(a, b DeliveryLanding) int { return b.At.Compare(a.At) })
	}
	return errors.Join(problems...)
}

// The first lines a merge that landed one item's change has: the harness's own
// merge or a merge queue candidate, which name the item, and the forge's merge
// of the item's branch.
var (
	mergeOfItem   = regexp.MustCompile(`^\S+: (?:merge queue candidate for )?(\S+)`)
	mergeOfBranch = regexp.MustCompile(`^Merge pull request #\d+ from [^/\s]+/yoyodyne/([^/\s]+)/[0-9a-f]+$`)
)

// mergedItem is the item a merge commit's first line names, as its identifier or
// as a branch writes it, and empty for a line that names none.
func mergedItem(subject string) string {
	if found := mergeOfBranch.FindStringSubmatch(subject); found != nil {
		return found[1]
	}
	if found := mergeOfItem.FindStringSubmatch(subject); found != nil {
		return found[1]
	}
	return ""
}

// branchItem is an item's identifier as its branch writes it
// (internal/gitworktree).
func branchItem(id string) string { return strings.ToLower(strings.ReplaceAll(id, ".", "-")) }

// PassageAtRevision is what one passage said at a revision of its document.
type PassageAtRevision struct {
	Passage  string `json:"passage"`
	Revision int    `json:"revision"`
	// At is when that revision landed, and Words what the passage said in it.
	At    time.Time `json:"at,omitzero"`
	Words string    `json:"words,omitempty"`
	// Says is how it compares with the passage now, or why it cannot be shown.
	Says string `json:"says"`
}

// ReadPassageAtRevision is the passage with an identity as the revision given
// left it, found in the document's latest MaxOutcomeCommits changes.
func ReadPassageAtRevision(ctx context.Context, reading DesignDocuments, id, identity string, revision int,
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error),
	read func(ctx context.Context, commit, path string) ([]byte, error)) (PassageAtRevision, error) {
	line, found := reading.FindTreeDocument(id)
	if !found {
		return PassageAtRevision{}, ErrNoSuchDocument
	}
	commits, err := landings(ctx, reading.Commit, line.Path, math.MaxInt32)
	if err != nil {
		return PassageAtRevision{}, fmt.Errorf("read the history of %s at %s: %w", line.Path, shortCommit(reading.Commit), err)
	}
	notRead := max(0, len(commits)-MaxOutcomeCommits)
	then := PassageAtRevision{Passage: identity, Revision: revision}
	of := func(version *documentVersion) (artifact.PassageReading, bool) {
		at := slices.IndexFunc(version.passages, func(each artifact.PassageReading) bool { return each.ID == identity })
		if at < 0 {
			return artifact.PassageReading{}, false
		}
		return version.passages[at], true
	}
	unread := 0
	for _, commit := range commits[:len(commits)-notRead] {
		version := readVersion(ctx, commit.ID, line, read)
		if version.problem != "" || version.headerProblem != "" {
			unread++
			continue
		}
		if version.revision > revision {
			continue
		}
		passage, held := of(version)
		if version.revision < revision || !held {
			break
		}
		then.At, then.Words = commit.At, passage.Words
		current := readVersion(ctx, reading.Commit, line, read)
		now, stands := of(current)
		switch {
		case current.problem != "" || current.headerProblem != "":
			then.Says = "Whether its words have changed since is not known, because the document as it stands now could not be read: " + cmp.Or(current.problem, current.headerProblem)
		case !stands:
			then.Says = "The document no longer has this passage."
		case now.Words == passage.Words:
			then.Says = "It reads the same now."
		default:
			then.Says = "Its words have changed since."
		}
		return then, ctx.Err()
	}
	switch {
	case ctx.Err() != nil:
		return PassageAtRevision{}, ctx.Err()
	case unread > 0:
		then.Says = fmt.Sprintf("What it said at revision %d is not shown: %s to the document could not be read.", revision, counted(unread, "change", "changes"))
	case notRead > 0:
		then.Says = fmt.Sprintf("What it said at revision %d was not found: only the document's latest %d changes were read, and %s not.", revision, MaxOutcomeCommits, counted(notRead, "older one was", "older ones were"))
	default:
		then.Says = fmt.Sprintf("What it said at revision %d was not found in the document's history on the main branch.", revision)
	}
	return then, nil
}
