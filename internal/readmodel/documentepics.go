package readmodel

// The epics a document belongs to, and whether it is being built now
// (docs/designs/what-is-built-and-what-is-wanted.md, rulings 10 to 12, and
// docs/designs/epics-nobody-has-named.md). Both are worked out on each reading of
// the standing from the items, the epics and the rows that reading already holds,
// and nothing is stored. An epic the operator named has the state the list of
// epics shows, and its count with the pieces that landed before it was named. One
// nobody has named has both from the items below it.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/goal"
)

// DocumentWork is what one document's page says of the work on it. All of it is
// empty for a document no item belongs to.
type DocumentWork struct {
	// Epics is each epic an item that belongs to the document is in. Those the
	// operator named come first: one being worked on, then one not started, then
	// one delivered or ended. Then those nobody has named: started, not started,
	// closed.
	Epics []DocumentEpic `json:"epics"`
	// BeingBuilt is the label shown while a run that has not ended, or the merge
	// queue, holds an item that belongs to the document.
	BeingBuilt *doccoverage.Label `json:"being_built,omitempty"`
	// Problem says what could not be read, and when what is shown was read where
	// the latest reading failed, in whole sentences.
	Problem string `json:"problem,omitempty"`
}

// DocumentEpic is one epic on a document's page: its title, its state, or why
// that could not be worked out, and its count of pieces landed in words.
type DocumentEpic struct {
	WorkItemID   string    `json:"work_item_id"`
	Title        string    `json:"title"`
	State        EpicState `json:"state,omitempty"`
	StateProblem string    `json:"state_problem,omitempty"`
	Landed       string    `json:"landed"`
	// Address is the epic's card on the main page, or, for one that has no card
	// because it ended or nobody has named it, the card of its work item.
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
	epics := s.epicsOfItems(items, members, membersErr == nil, rows)
	for _, item := range items {
		documents := documentsOf(item)
		if len(documents) == 0 {
			continue
		}
		itemEpics := epics.of(item)
		for _, document := range documents {
			work := s.worksOn.of[document]
			if beingBuilt(rows[item.ID]) {
				label := doccoverage.BeingBuilt()
				work.BeingBuilt = &label
			}
			for _, epic := range itemEpics {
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
	unnamedStarted
	unnamedNotStarted
	unnamedClosed
)

// itemEpics answers which epics an item that belongs to a document is in.
type itemEpics struct {
	listed []beads.WorkItem
	items  map[string]beads.WorkItem
	rows   map[string]WorkItemRow
	// complete says every epic the operator named, and every item in one, could
	// be read. Without that nothing says an item is in no named epic.
	complete bool
	// recorded is each epic the operator ever named, and by each item those that
	// have it. off is epic mode off: no epic is open, and one named earlier is
	// shown as one nobody has named.
	recorded map[string]EpicItems
	having   map[string][]string
	off      bool
	// open is each named epic that has not ended, and held each item one holds.
	open, held map[string]bool
	// lines is each epic's line, worked out once.
	lines map[string]DocumentEpic
}

func (s Standing) epicsOfItems(items []beads.WorkItem, members []EpicItems, complete bool, rows map[string]WorkItemRow) itemEpics {
	e := itemEpics{listed: items, items: make(map[string]beads.WorkItem, len(items)), rows: rows, complete: complete, off: s.Epics == nil || s.Epics.Mode == epicscope.ModeGoal,
		recorded: map[string]EpicItems{}, having: map[string][]string{}, open: map[string]bool{}, held: map[string]bool{}, lines: map[string]DocumentEpic{}}
	for _, item := range items {
		e.items[item.ID] = item
	}
	for _, epic := range members {
		e.recorded[epic.ID] = epic
	}
	if !e.off {
		for _, epic := range s.Epics.Open {
			e.open[epic.WorkItemID] = true
		}
	}
	for _, epic := range members {
		for _, id := range epic.Items {
			// An item only an earlier naming had is not in the epic as it is open now.
			if e.open[epic.ID] && slices.Contains(epic.Earlier, id) {
				continue
			}
			e.having[id] = append(e.having[id], epic.ID)
			e.held[id] = e.held[id] || e.open[epic.ID]
		}
	}
	if !e.off {
		for _, epic := range s.Epics.Open {
			e.addNamed(epic, "/#epic-"+epic.WorkItemID, false, s.Epics.ItemsProblem)
		}
		for _, epic := range s.Epics.Ended {
			counted := epic.counted
			counted.WorkItemID, counted.Title, counted.EpicStanding = epic.WorkItemID, epic.Title, epic.EpicStanding
			e.addNamed(counted, "/#item="+epic.WorkItemID, true, s.Epics.ItemsProblem)
		}
	}
	return e
}

// of is each epic the item is in (ruling 3): those that have it in the
// operator's record, and, unless one of them is open, the one it is filed below.
func (e itemEpics) of(item beads.WorkItem) []DocumentEpic {
	var epics []DocumentEpic
	add := func(line DocumentEpic) {
		if line.WorkItemID != "" {
			epics = append(epics, line)
		}
	}
	retired := item.RetiredWithoutBeingDone()
	for _, id := range e.having[item.ID] {
		if !e.off {
			add(e.lines[id])
		} else if !retired {
			add(e.unnamed(id))
		}
	}
	if e.held[item.ID] || retired || !e.complete {
		return epics
	}
	above := beads.Above(item, e.items)
	if !e.off && isClosed(item) {
		// The nearest epic named after the item closed. One that has ended holds
		// nothing, so it does not keep another from being shown beside it.
		ended := false
		for _, each := range above {
			switch epic, named := e.recorded[each.ID]; {
			case !named || !item.ClosedAt.Before(epic.NamedAt):
			case e.open[each.ID]:
				add(e.lines[each.ID])
				return epics
			case !ended:
				ended = true
				add(e.lines[each.ID])
			}
		}
	}
	for _, each := range above {
		if e.countsUnnamed(each) {
			add(e.unnamed(each.ID))
			break
		}
	}
	return epics
}

// countsUnnamed reports an item shown as an epic nobody has named.
func (e itemEpics) countsUnnamed(item beads.WorkItem) bool {
	if _, named := e.recorded[item.ID]; named {
		return e.off
	}
	epic, _ := goal.EpicAnswer(item.WithText().Notes)
	return epic
}

// epicPieces is the count of one epic's pieces.
type epicPieces struct {
	total, landed int
	// before is how many landed before the operator named the epic.
	before  int
	started bool
}

func (p epicPieces) says() string {
	if p.total == 0 {
		return "No piece of it is counted"
	}
	says := fmt.Sprintf("%d of %d %s landed", p.landed, p.total, plural(p.total, "piece", "pieces"))
	if p.before > 0 {
		says += fmt.Sprintf(", %d of them before it was named", p.before)
	}
	return says
}

// count adds to counted each piece among items (ruling 5). It leaves out an item
// an open named epic holds, a closed one a role carried in its conversation, such
// as the design written before the building, and one retired without being done.
// For a named epic, whose own pieces are in counted already, namedAt leaves only
// the ones that closed before it was named.
func (e itemEpics) count(counted epicPieces, items []beads.WorkItem, namedAt time.Time) epicPieces {
	for _, item := range items {
		closed := isClosed(item)
		if e.held[item.ID] || closed && (!item.Executor.DeveloperRun() || item.RetiredWithoutBeingDone()) ||
			!namedAt.IsZero() && !(closed && item.ClosedAt.Before(namedAt)) {
			continue
		}
		counted.total++
		counted.started = counted.started || closed || e.started(item.ID)
		if closed {
			counted.landed++
			if !namedAt.IsZero() {
				counted.before++
			}
		}
	}
	return counted
}

// started reports an item being worked on, stopped, or approved and waiting to
// merge.
func (e itemEpics) started(id string) bool {
	state := e.rows[id].State
	return state == WorkItemWorkedOn || state == WorkItemStopped || state == WorkItemApproved
}

// addNamed keeps the line of an epic on the list of epics.
func (e itemEpics) addNamed(listed OpenEpic, address string, over bool, uncounted string) {
	epic, held := e.recorded[listed.WorkItemID]
	if !held {
		return
	}
	line := DocumentEpic{WorkItemID: listed.WorkItemID, Title: cmp.Or(listed.Title, listed.WorkItemID), State: listed.State, StateProblem: listed.Problem, Address: address}
	current := slices.DeleteFunc(slices.Clone(epic.Items), func(id string) bool { return slices.Contains(epic.Earlier, id) })
	pieces := epicPieces{total: listed.Done + listed.Running + listed.Ready + listed.Waiting, landed: listed.Done,
		started: listed.Done+listed.Running > 0 || slices.ContainsFunc(current, e.started)}
	if !epic.NamedAt.IsZero() {
		pieces = e.count(pieces, slices.DeleteFunc(beads.Below(epic.ID, e.listed), func(item beads.WorkItem) bool { return slices.Contains(current, item.ID) }), epic.NamedAt)
	}
	line.Landed = pieces.says()
	if uncounted != "" {
		line.Landed = "How many of its pieces have landed could not be counted: " + uncounted
	} else if pieces.total > 0 && !pieces.started && !over && len(e.rows) > 0 {
		line.Landed += ", and none has started"
		line.place = epicNotStarted
	}
	if over || listed.Delivered() {
		line.place = epicOver
	}
	e.lines[epic.ID] = line
}

// unnamed is the line of an epic shown as one nobody has named (ruling 4).
func (e itemEpics) unnamed(id string) DocumentEpic {
	if line, known := e.lines[id]; known {
		return line
	}
	item, listed := e.items[id]
	below := beads.Below(id, e.listed)
	// What the operator's record has for an epic named earlier may be filed
	// elsewhere.
	for _, recorded := range e.recorded[id].Items {
		if !slices.Contains(e.recorded[id].Earlier, recorded) && !slices.ContainsFunc(below, func(each beads.WorkItem) bool { return each.ID == recorded }) {
			piece := e.items[recorded]
			piece.ID = recorded
			below = append(below, piece)
		}
	}
	pieces := e.count(epicPieces{}, below, time.Time{})
	line := DocumentEpic{WorkItemID: id, Title: cmp.Or(singleLine(item.Title, maxCitedTitleBytes), untitledWorkItem), Landed: pieces.says(), Address: "/#item=" + id}
	switch {
	case listed && isClosed(item):
		line.State, line.place = EpicClosed, unnamedClosed
	case pieces.started:
		line.State, line.place = EpicStarted, unnamedStarted
	case len(e.rows) == 0 && pieces.total > 0:
		line.StateProblem, line.place = "the states of its pieces could not be read", unnamedStarted
	default:
		line.State, line.place = EpicNotStarted, unnamedNotStarted
	}
	e.lines[id] = line
	return line
}

func isClosed(item beads.WorkItem) bool { return strings.TrimSpace(item.Status) == trackerClosed }

// joinSentences puts one whole sentence after another.
func joinSentences(first, then string) string {
	if first == "" {
		return then
	}
	return first + " " + then
}
