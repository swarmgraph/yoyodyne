package readmodel

// The epics a document belongs to, and whether it is being built now
// (docs/designs/what-is-built-and-what-is-wanted.md, rulings 10 to 12). Both are
// worked out on each reading of the standing from the items, the epics and the
// rows that reading already holds, so an epic's state and count are the ones the
// list of open epics shows, and nothing is stored.

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/goal"
)

// DocumentWork is what one document's page says of the work on it. All of it is
// empty for a document no item belongs to.
type DocumentWork struct {
	// Epics is each epic holding an item that belongs to the document: one being
	// worked on first, then one not started, then one delivered or ended.
	Epics []DocumentEpic `json:"epics"`
	// BeingBuilt is the label shown while a run that has not ended, or the merge
	// queue, holds an item that belongs to the document.
	BeingBuilt *doccoverage.Label `json:"being_built,omitempty"`
	// Problem says what could not be read, and when what is shown was read where
	// the latest reading failed, in whole sentences.
	Problem string `json:"problem,omitempty"`
}

// DocumentEpic is one epic as the list of epics has it: its title, its state,
// or why that could not be worked out, and its count of pieces landed in words.
type DocumentEpic struct {
	WorkItemID   string    `json:"work_item_id"`
	Title        string    `json:"title"`
	State        EpicState `json:"state,omitempty"`
	StateProblem string    `json:"state_problem,omitempty"`
	Landed       string    `json:"landed"`
	// Address is the epic's card on the main page, or, for an ended epic, which
	// has no card, the card of its work item.
	Address string `json:"address"`
	place   int
}

// documentsWork is the work on every document that has any, by document, and
// problem what is said on every document where that could not be read. unlisted
// is no listing of the items being held, not even an older one.
type documentsWork struct {
	of       map[string]DocumentWork
	problem  string
	unlisted bool
}

// WorkOn is what the page for one document says of the work on it. Where the
// tracker's latest listing failed and the last good one stands in for it, the
// work is that listing's, and Problem says so.
func (s Standing) WorkOn(document string) DocumentWork {
	work := s.worksOn.of[document]
	if work.Epics == nil {
		work.Epics = []DocumentEpic{}
	}
	if s.worksOn.problem != "" {
		work.Problem = s.worksOn.problem
	}
	if listing := s.TrackerListing; listing != nil && listing.Failure != "" && !s.worksOn.unlisted {
		work = work.keptFrom("the tracker's last good listing", "listing", listing.TakenAt, listing.FailedAt, listing.Failure)
	}
	return work
}

// FromLastReading is the work as the dashboard's last good reading had it,
// saying so because its latest reading failed.
func (w DocumentWork) FromLastReading(takenAt time.Time, failedAt *time.Time, failure string) DocumentWork {
	return w.keptFrom("the dashboard's last good reading", "reading", takenAt, failedAt, failure)
}

// keptFrom adds to Problem that the work is from source, an older reading of
// the kind named, when that was taken, and when and why the latest one failed.
// It gives moments and no age, so the sentence stays the same between readings.
func (w DocumentWork) keptFrom(source, kind string, takenAt time.Time, failedAt *time.Time, failure string) DocumentWork {
	said := "The epics this document belongs to, and whether it is being built now, are from " + source + ", taken " + localMoment(takenAt) + ", because the latest " + kind + " failed"
	if failedAt != nil && !failedAt.IsZero() {
		said += " at " + localMoment(*failedAt)
	}
	w.Problem = joinSentences(w.Problem, said+": "+singleLine(failure, maxEpicReasonBytes)+".")
	return w
}

// documentsOf is every document an item belongs to: each its notes say it
// builds, and each it serves an agreed passage of. A line serving a passage is
// only ever recorded for an agreed one.
func documentsOf(item beads.WorkItem) []string {
	var documents []string
	notes := item.WithText().Notes
	for _, built := range goal.BuildsIn(notes) {
		documents = append(documents, built.Document)
	}
	for _, served := range goal.PassagesIn(notes) {
		documents = append(documents, served.Document)
	}
	slices.Sort(documents)
	return slices.Compact(documents)
}

// NameDocumentWork works out the work on every document, once the standing holds
// its epics and its list of work items. members is the items of each named epic,
// and the two errors why the items and the members could not be read.
func (s *Standing) NameDocumentWork(items []beads.WorkItem, itemsErr error, members []EpicItems, membersErr error) {
	s.worksOn = documentsWork{of: map[string]DocumentWork{}}
	if itemsErr != nil {
		s.worksOn.unlisted = true
		s.worksOn.problem = "Which epic this document belongs to, and whether it is being built now, could not be read: " + singleLine(itemsErr.Error(), maxEpicReasonBytes) + "."
		return
	}
	if membersErr != nil {
		s.worksOn.problem = "Every epic this document belongs to could not be read: " + singleLine(membersErr.Error(), maxEpicReasonBytes) + "."
	}
	rows := map[string]WorkItemRow{}
	if s.WorkItems == nil || s.WorkItems.Problem != "" {
		why := "the work items were not read"
		if s.WorkItems != nil {
			why = singleLine(s.WorkItems.Problem, maxEpicReasonBytes)
		}
		s.worksOn.problem = joinSentences(s.worksOn.problem, "Whether this document is being built now could not be read: "+why+".")
	} else {
		for _, row := range s.WorkItems.Items {
			rows[row.ID] = row
		}
	}
	epics := s.documentEpics(members, rows)
	for _, item := range items {
		for _, document := range documentsOf(item) {
			work := s.worksOn.of[document]
			if beingBuilt(rows[item.ID]) {
				label := doccoverage.BeingBuilt()
				work.BeingBuilt = &label
			}
			for _, epic := range epics[item.ID] {
				if !slices.ContainsFunc(work.Epics, func(each DocumentEpic) bool { return each.WorkItemID == epic.WorkItemID }) {
					work.Epics = append(work.Epics, epic)
				}
			}
			s.worksOn.of[document] = work
		}
	}
	for _, work := range s.worksOn.of {
		slices.SortStableFunc(work.Epics, func(a, b DocumentEpic) int {
			return cmp.Or(cmp.Compare(a.place, b.place), cmp.Compare(a.Title, b.Title), cmp.Compare(a.WorkItemID, b.WorkItemID))
		})
	}
}

// beingBuilt says a run that has not ended, or the merge queue, holds the item.
// One a person marked as taken has no run, and one the merge queue handed back
// waits for a decision.
func beingBuilt(row WorkItemRow) bool {
	switch row.State {
	case WorkItemWorkedOn:
		return row.Detail != DetailByHand
	case WorkItemApproved:
		return row.Detail != DetailHandedBack
	}
	return false
}

// The order a document's epics are shown in.
const (
	epicWorkedOn = iota
	epicNotStarted
	epicOver
)

// documentEpics is each epic on the list of epics, by each item in it.
func (s Standing) documentEpics(members []EpicItems, rows map[string]WorkItemRow) map[string][]DocumentEpic {
	held := map[string][]DocumentEpic{}
	if s.Epics == nil {
		return held
	}
	add := func(counted OpenEpic, address string, over bool) {
		at := slices.IndexFunc(members, func(each EpicItems) bool { return each.ID == counted.WorkItemID })
		if at < 0 {
			return
		}
		epic := DocumentEpic{WorkItemID: counted.WorkItemID, Title: cmp.Or(counted.Title, counted.WorkItemID), State: counted.State,
			StateProblem: counted.Problem, Address: address}
		total := counted.Done + counted.Running + counted.Ready + counted.Waiting
		// A piece whose run stopped, or waits to merge, has started too.
		started := counted.Done+counted.Running > 0 || slices.ContainsFunc(members[at].Items, func(id string) bool {
			state := rows[id].State
			return state == WorkItemWorkedOn || state == WorkItemStopped || state == WorkItemApproved
		})
		switch {
		case s.Epics.ItemsProblem != "":
			epic.Landed = "How many of its pieces have landed could not be counted: " + s.Epics.ItemsProblem
		case total == 0:
			epic.Landed = "No piece of it is counted"
		default:
			epic.Landed = fmt.Sprintf("%d of %d %s landed", counted.Done, total, plural(total, "piece", "pieces"))
			if !started && !over && len(rows) > 0 {
				epic.Landed += ", and none has started"
				epic.place = epicNotStarted
			}
		}
		if over || counted.Delivered() {
			epic.place = epicOver
		}
		for _, id := range members[at].Items {
			held[id] = append(held[id], epic)
		}
	}
	for _, epic := range s.Epics.Open {
		add(epic, "/#epic-"+epic.WorkItemID, false)
	}
	for _, epic := range s.Epics.Ended {
		counted := epic.counted
		counted.WorkItemID, counted.Title, counted.EpicStanding = epic.WorkItemID, epic.Title, epic.EpicStanding
		add(counted, "/#item="+epic.WorkItemID, true)
	}
	return held
}

// joinSentences puts one whole sentence after another.
func joinSentences(first, then string) string {
	if first == "" {
		return then
	}
	return first + " " + then
}
