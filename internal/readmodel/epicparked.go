package readmodel

// Work in the named epics that nothing but a parking holds, and the factory
// stall it is once developer slots have had nothing to start for long enough.
//
// While epic mode is on, only members of the named epics start. Where every
// unfinished member of an open epic is parked, or waits through blocking links
// on items that are parked, the epic moves only when the Lead Product Manager
// releases one, and nothing else in the factory will. Each open epic's reading
// says which parked items hold it (EpicStanding.ParkedHold). Where every open
// epic that is not delivered is held that way, or waits only on a step only a
// person can take, and developer slots have had nothing to start for as long as
// execution.goal_review_idle_after, the factory has stalled on those parked
// items: the line under the running section says so, naming each with its
// parking reason, when it was parked, and any item that reason names which has
// closed since; an entry on the attention line puts it to the Lead Product
// Manager; and an event of the epics wakes her pass for it (EpicWakeEvents).
//
// Nothing here is recorded. Each reading works the stall out afresh from the
// tracker, the watch log and the run index, so it clears at the first reading
// after a developer run starts or a parked item is released.
//
// A parked item whose epic's work also waits on a step only a person can take
// raises no stall: releasing it would start nothing until the person acts, so
// the line says it is the person's step instead.

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
)

// parkingStep is the step a parked member waits on (epicHoldSteps).
const parkingStep = "parking"

// DefaultParkedStallAfter is how long developer slots go with nothing to start
// before parked epic work is a stall, where the reading is given no limit. It
// matches execution.goal_review_idle_after's default.
const DefaultParkedStallAfter = 30 * time.Minute

// EpicParkedHold is the parked items that alone hold an open epic's unfinished
// members: each member is parked, or waits through blocking links only on items
// that are.
type EpicParkedHold struct {
	Parked []ParkedHolder `json:"parked"`
	// PersonsStep is a step only a person can take that the epic's work also
	// waits on, in the epic's own words, where one does. The hold is then the
	// person's, and not a stall.
	PersonsStep string `json:"persons_step,omitempty"`
}

// ParkedHolder is one parked item holding epic work.
type ParkedHolder struct {
	// Epic is the open epic whose work it holds, set where a stall names it.
	Epic       string `json:"epic,omitempty"`
	WorkItemID string `json:"work_item_id"`
	Title      string `json:"title,omitempty"`
	Reason     string `json:"reason"`
	// ParkedAt is when the parking was written, absent for a parking written
	// before the tracker kept the moment beside it.
	ParkedAt *time.Time `json:"parked_at,omitempty"`
	// Holds is how many other unfinished members wait on it through links.
	Holds int `json:"holds"`
	// ClosedSince is each item the parking reason names that has closed since
	// the item was parked, or at any time where when it was parked is unknown.
	ClosedSince []WorkItemRef `json:"closed_since,omitempty"`
}

// Line is the parked item in one sentence.
func (p ParkedHolder) Line() string {
	var said strings.Builder
	fmt.Fprintf(&said, "%s (%s) is parked", p.Title, p.WorkItemID)
	if p.ParkedAt != nil {
		said.WriteString(" since " + localMoment(*p.ParkedAt))
	} else {
		said.WriteString(", since a moment the tracker did not record,")
	}
	if p.Holds > 0 {
		fmt.Fprintf(&said, " and holds %s waiting on it", count(p.Holds, "other member"))
	}
	fmt.Fprintf(&said, ". Parked for: %s", singleLine(p.Reason, maxEpicReasonBytes))
	if len(p.ClosedSince) > 0 {
		named := make([]string, 0, len(p.ClosedSince))
		for _, closed := range p.ClosedSince {
			named = append(named, fmt.Sprintf("%s (%s)", closed.Title, closed.WorkItemID))
		}
		verb := "has"
		if len(named) > 1 {
			verb = "have"
		}
		fmt.Fprintf(&said, ". %s, which the reason names, %s closed since", strings.Join(named, " and "), verb)
	}
	return said.String()
}

// EpicParkedStall is the factory stalled on parked epic work.
type EpicParkedStall struct {
	// IdleSince is when developer slots last had something to start, and Limit
	// how long they may have nothing before this is a stall.
	IdleSince time.Time     `json:"idle_since"`
	Limit     time.Duration `json:"limit"`
	// Parked is each parked item holding the epics' work, in the epics' order.
	Parked []ParkedHolder `json:"parked"`
	// Said is Says, carried for a surface that does not render it itself.
	Said string `json:"says"`
}

// Says is the stall in plain words, naming every parked item.
func (p EpicParkedStall) Says() string {
	lines := make([]string, 0, len(p.Parked))
	for _, parked := range p.Parked {
		lines = append(lines, "in "+parked.Epic+", "+parked.Line())
	}
	return fmt.Sprintf("The factory has stalled: developer slots have had nothing to start since %s, past the limit of %s, and the work in the epics you named is held only by parked items. %s. Releasing them, or saying why they stay parked, is the %s's step, and her pass is woken for it",
		localMoment(p.IdleSince), hoursAndMinutes(p.Limit), strings.Join(lines, ". "), domain.RoleProductManager.Title())
}

// parkedHold is the parked items that alone hold the unfinished members, given
// every wait the epic has: nil where any wait is somebody's other than a
// parking, the Lead Product Manager's, or a person's, or where any member is not
// parked and waits on something other than parked work.
func (s *epicStandings) parkedHold(epic string, unfinished []string, waits []EpicWait) *EpicParkedHold {
	if len(unfinished) == 0 {
		return nil
	}
	hold := &EpicParkedHold{}
	for _, wait := range waits {
		switch {
		case wait.step == parkingStep && wait.Owner == MoverProductManager, wait.link:
		case wait.Owner.IsOperator():
			if hold.PersonsStep == "" {
				hold.PersonsStep = singleLine(wait.Says, maxEpicReasonBytes)
			}
		default:
			return nil
		}
	}
	reach := parkedReach{s: s, epic: epic, found: map[string][]string{}, path: map[string]bool{}}
	held := map[string]int{}
	var order []string
	for _, id := range unfinished {
		roots, ok := reach.roots(id)
		if !ok {
			return nil
		}
		for _, root := range roots {
			if _, seen := held[root]; !seen {
				order = append(order, root)
				held[root] = 0
			}
			if root != id {
				held[root]++
			}
		}
	}
	slices.Sort(order)
	for _, id := range order {
		hold.Parked = append(hold.Parked, s.parkedHolder(id, held[id]))
	}
	return hold
}

// parkedReach finds the parked items an item waits on. An item is held by
// parked work where it is parked, with whatever it waits on held the same way,
// or where it is not parked and waits on something, all of it held that way.
// An item that waits on nothing and is not parked, and a cycle, are not.
type parkedReach struct {
	s     *epicStandings
	epic  string
	found map[string][]string
	path  map[string]bool
	none  map[string]bool
}

func (r *parkedReach) roots(id string) ([]string, bool) {
	if roots, known := r.found[id]; known {
		return roots, true
	}
	if r.path[id] || r.none[id] {
		return nil, false
	}
	r.path[id] = true
	defer delete(r.path, id)
	var roots []string
	if r.s.items[id].Parking.Parked() {
		roots = append(roots, id)
	}
	blockers := r.s.blockers(r.epic, id)
	if len(roots) == 0 && len(blockers) == 0 {
		r.fail(id)
		return nil, false
	}
	for _, on := range blockers {
		found, ok := r.roots(on)
		if !ok {
			r.fail(id)
			return nil, false
		}
		for _, root := range found {
			if !slices.Contains(roots, root) {
				roots = append(roots, root)
			}
		}
	}
	r.found[id] = roots
	return roots, true
}

func (r *parkedReach) fail(id string) {
	if r.none == nil {
		r.none = map[string]bool{}
	}
	r.none[id] = true
}

// blockers is every unfinished item an item waits on, as waitsOnItems reads
// them: the blocking links of the item and of each item it was broken out of,
// and the pieces broken out of it, leaving out the epic itself.
func (s *epicStandings) blockers(epic, id string) []string {
	var on []string
	add := func(blocker string) {
		if blocker != id && blocker != epic && !s.done(blocker) && !slices.Contains(on, blocker) {
			on = append(on, blocker)
		}
	}
	seen := map[string]bool{}
	for above := id; above != "" && !seen[above]; above = s.items[above].DecomposedFrom() {
		seen[above] = true
		for _, blocker := range s.items[above].WaitingOn(s.unfinished) {
			add(blocker)
		}
	}
	for child, item := range s.items {
		if item.DecomposedFrom() == id {
			add(child)
		}
	}
	slices.Sort(on)
	return on
}

// mentionedItem is what a work item's identifier looks like in a parking
// reason.
var mentionedItem = regexp.MustCompile(`[a-z][a-z0-9]*-[a-z0-9]+(?:\.[0-9]+)*`)

// parkedHolder is one parked item as a stall names it.
func (s *epicStandings) parkedHolder(id string, holds int) ParkedHolder {
	item := s.items[id]
	holder := ParkedHolder{WorkItemID: id, Title: s.title(id, ""), Reason: item.Parking.Reason(), Holds: holds}
	if !item.ParkedAt.IsZero() {
		at := item.ParkedAt
		holder.ParkedAt = &at
	}
	for _, named := range mentionedItem.FindAllString(holder.Reason, -1) {
		mentioned, read := s.items[named]
		if named == id || !read || mentioned.Status != trackerClosed || slices.ContainsFunc(holder.ClosedSince, func(ref WorkItemRef) bool { return ref.WorkItemID == named }) {
			continue
		}
		if holder.ParkedAt != nil && !mentioned.ClosedAt.IsZero() && mentioned.ClosedAt.Before(*holder.ParkedAt) {
			continue
		}
		holder.ClosedSince = append(holder.ClosedSince, WorkItemRef{WorkItemID: named, Title: s.title(named, "")})
	}
	return holder
}

// RunStartsSince says when a developer run last started at or after a moment.
// It is an optional capability of Runs, satisfied by *runstate.Store; a reading
// without it takes the idle stretch from the watch log alone.
type RunStartsSince interface {
	LastRunStartedSince(since time.Time) (time.Time, error)
}

// settleParkedStall decides, in epic mode with developer slots free and no
// member of the named epics able to start, whether the epics' work is held only
// by parked items for longer than the idle limit. Where it is, the stall is put
// on the free slots' line and on the epics, and returned as the attention
// entry. Where the parked work is also held by a step only a person can take,
// the free slots' line says that is the person's step. A limit the operator
// set holding a ready member, or an epic some role, the harness or something
// outside can still move, is no stall. The words returned are why how long the
// slots have been idle could not be read, where that is why none is said.
func (s *Standing) settleParkedStall(sources Sources, now time.Time) ([]Attention, string) {
	slots := s.EmptySlotsForEpics
	if slots == nil || slots.Held > 0 || !s.Epics.readWhole() {
		return nil, ""
	}
	var parked []ParkedHolder
	moving := false
	for _, open := range s.Epics.Open {
		switch hold := open.ParkedHold; {
		case open.delivered():
		case hold != nil && hold.PersonsStep == "":
			for _, holder := range hold.Parked {
				holder.Epic = open.WorkItemID
				parked = append(parked, holder)
			}
		case hold != nil:
			if slots.PersonsStep == "" {
				slots.PersonsStep = fmt.Sprintf("the work in %s is held by parked items and also waits on a step only a person can take, which is that person's to take before releasing them would start anything: %s", open.WorkItemID, hold.PersonsStep)
			}
		case open.State != "" && open.Running == 0 && len(open.Waits) > 0 && !slices.ContainsFunc(open.Waits, func(wait EpicWait) bool { return !wait.Owner.IsOperator() }):
			// An epic that waits only on a person stops nothing the parked work
			// holds.
		default:
			moving = true
		}
	}
	defer func() { slots.Said = slots.Says() }()
	if moving || len(parked) == 0 {
		return nil, ""
	}
	since, idle, problem := idleSince(sources)
	limit := sources.ParkedStallAfter
	if limit <= 0 {
		limit = DefaultParkedStallAfter
	}
	if !idle || now.Before(since.Add(limit)) {
		return nil, problem
	}
	stall := &EpicParkedStall{IdleSince: since, Limit: limit, Parked: parked}
	stall.Said = stall.Says()
	slots.ParkedStall, s.Epics.ParkedStall = stall, stall
	return []Attention{resolved(Attention{Kind: AttentionHeldWork, ID: "parked-epic-work@" + since.UTC().Format(time.RFC3339),
		HeldWork: &HeldWork{Awaiting: HeldAwaitingRelease, Count: len(parked), ParkedStall: stall}})}, ""
}

// idleSince is when the stretch of developer idleness standing now began, as
// the review of unmet goals reads it (CurrentIdleStretch), and false where none
// stands or it could not be read, with why it could not.
func idleSince(sources Sources) (time.Time, bool, string) {
	if sources.Sessions == nil {
		return time.Time{}, false, ""
	}
	sessions, err := sources.Sessions.List()
	if err != nil {
		return time.Time{}, false, fmt.Sprintf("how long the developer slots have been idle could not be read: %v", err)
	}
	stretch, standing := CurrentIdleStretch(sessions)
	if !standing {
		return time.Time{}, false, ""
	}
	if starts, ok := sources.Runs.(RunStartsSince); ok {
		started, err := starts.LastRunStartedSince(stretch.Since)
		if err != nil {
			return time.Time{}, false, fmt.Sprintf("when a developer run last started could not be read: %v", err)
		}
		stretch = stretch.After(started)
	}
	return stretch.Since, true, ""
}

// ParkedStallEvent opens the key of the event that wakes the Lead Product
// Manager for a stall on parked epic work. The key carries when the idleness
// began and which items are parked, so a new stretch, or a different set of
// parked items, is a new event with its count of passes started over.
const ParkedStallEvent = "parked-stall:"

// parkedStallEvents is the event a stall on parked epic work owes the Lead
// Product Manager, once for the stall.
func parkedStallEvents(stall *EpicParkedStall, epics *Epics) []epicwake.Event {
	if stall == nil {
		return nil
	}
	var namings []epicprogress.Naming
	var items, ids []string
	for _, epic := range epics.record.OpenEpics() {
		if slices.ContainsFunc(stall.Parked, func(holder ParkedHolder) bool { return holder.Epic == epic.WorkItemID }) {
			namings = append(namings, epicprogress.Of(epic))
		}
	}
	for _, holder := range stall.Parked {
		ids = append(ids, holder.WorkItemID)
		if holder.WorkItemID != holder.Epic && !slices.Contains(items, holder.WorkItemID) {
			items = append(items, holder.WorkItemID)
		}
	}
	return []epicwake.Event{{
		Key:  ParkedStallEvent + stall.IdleSince.UTC().Format(time.RFC3339) + ":" + digest(ids...),
		Role: domain.RoleProductManager, Namings: namings, Items: items,
		Says: stall.Says() + ". Release each item whose parking reason is settled; one that must stay parked, say why in your account",
	}}
}
