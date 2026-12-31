package readmodel

// Which items made a move the list does not have, between one reading of every
// work item and the next (docs/designs/every-work-item-and-its-state.md, under
// "The state diagram, and keeping it true"). Only moves between main states,
// and into or out of cannot be read, are compared: a run passes through its own
// steps faster than anybody reads them, and its record dates only the last.

import (
	"fmt"
	"slices"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// UnlistedMove is an item's move that the list does not have. From and To name
// the two states, Pair is the same for every item making the move, and At is
// when a record dates it, or when the later reading found it.
type UnlistedMove struct {
	Pair     string
	From, To string
	Item     string
	Title    string
	At       time.Time
}

// StatesRead is the unfinished items of a list as the next pass compares them.
func (l WorkItemList) StatesRead() []runstate.WorkItemStateWas {
	rows := l.Unfinished().Items
	read := make([]runstate.WorkItemStateWas, 0, len(rows))
	for _, row := range rows {
		read = append(read, runstate.WorkItemStateWas{ID: row.ID, State: string(row.State), Detail: string(row.Detail)})
	}
	return read
}

// UnlistedMoves compares every unfinished item, and every item closed or opened
// since, with where it was. An item may move several times between two readings,
// so the states its runs' records date in between are taken as steps on its way,
// and each step is asked about by itself. An item one of whose runs cannot be
// read is left out, because what it passed through is then not known.
func UnlistedMoves(before runstate.WorkItemStatesRead, list WorkItemList, records runOutlines) ([]UnlistedMove, error) {
	outlines, err := records.RunOutlines()
	if err != nil {
		return nil, fmt.Errorf("read the runs the items passed through: %w", err)
	}
	was := make(map[string]itemPlace, len(before.Items))
	for _, item := range before.Items {
		was[item.ID] = placeKept(WorkItemStateKey(item.State), WorkItemDetailKey(item.Detail))
	}
	// The outlines are newest first, so an item's first is its latest run, and
	// only that one or a run started since can have changed anything.
	runs := map[string][]runstate.RunOutline{}
	for _, run := range outlines {
		if len(runs[run.WorkItemID]) == 0 || run.StartedAt.After(before.ReadAt) {
			runs[run.WorkItemID] = append(runs[run.WorkItemID], run)
		}
	}
	var unlisted []UnlistedMove
	for _, row := range list.Items {
		now := placeKept(row.State, row.Detail)
		from, known := was[row.ID]
		finished := now == placeMerged || now == placeNotMerged
		if !known {
			if finished {
				// Closed before the last reading, or filed and closed since: both are listed.
				continue
			}
			from = placeNotMerged
			if row.Filed == nil || row.Filed.After(before.ReadAt) {
				from = placeCreated
			}
		}
		if from == now && !slices.ContainsFunc(runs[row.ID], func(run runstate.RunOutline) bool { return run.StartedAt.After(before.ReadAt) }) {
			continue
		}
		path, readable := passedThrough(records, runs[row.ID], before.ReadAt, list.ObservedAt)
		if !readable {
			continue
		}
		for _, step := range append(path, passage{now, list.ObservedAt}) {
			if !moveListed(from, step.place) {
				unlisted = append(unlisted, UnlistedMove{Pair: from.key() + "-to-" + step.place.key(), From: from.name(), To: step.place.name(),
					Item: row.ID, Title: row.Title, At: step.at})
			}
			from = step.place
		}
	}
	return unlisted, nil
}

// passage is a state an item was in at a moment a record gives.
type passage struct {
	place itemPlace
	at    time.Time
}

// passedThrough is the states an item's runs say it was in after since and no
// later than until, in order, and false where one of the runs cannot be read.
func passedThrough(records runOutlines, runs []runstate.RunOutline, since, until time.Time) ([]passage, bool) {
	var path []passage
	note := func(place itemPlace, at time.Time) {
		if at.After(since) && !at.After(until) {
			path = append(path, passage{place, at})
		}
	}
	for _, outline := range runs {
		if outline.Unreadable != "" {
			return nil, false
		}
		run, err := records.Read(outline.RunID)
		if err != nil {
			return nil, false
		}
		note(placeWorkedOn, run.StartedAt)
		if run.MergeQueue != nil {
			note(placeApproved, run.MergeQueue.AdmittedAt)
		}
		if at, landed := run.RecordedLanding(); landed && !run.Discharges() {
			if at.IsZero() {
				// The merge queue's landing is not dated on the run, whose last
				// write is no earlier than it.
				at = run.UpdatedAt
			}
			note(placeHeldBack, at)
		}
		stopped := run.Status.Terminal() && run.Status != runstate.StatusSucceeded || run.Escalated() || run.RaisedForDesign()
		if stopped && run.CompletedAt != nil {
			note(placeStopped, *run.CompletedAt)
		}
	}
	slices.SortStableFunc(path, func(a, b passage) int { return a.at.Compare(b.at) })
	return path, true
}

// placeKept is where an item is as the comparison counts it: its main state, or
// cannot be read.
func placeKept(state WorkItemStateKey, detail WorkItemDetailKey) itemPlace {
	if detail == DetailUnreadable {
		return placeUnreadable
	}
	return itemPlace{State: state}
}

func (p itemPlace) key() string {
	if p == placeUnreadable {
		return string(DetailUnreadable)
	}
	return string(p.State)
}

// moveListed is whether the list has the move. An item filed or opened again is
// ready before anything takes it, however soon that is, so a move from ready
// counts for it too.
func moveListed(from, to itemPlace) bool {
	direct := func(from, to itemPlace) bool {
		return slices.ContainsFunc(workItemMoves, func(move WorkItemMove) bool {
			return slices.Contains(move.from, from) && slices.Contains(move.to, to)
		})
	}
	if from == to || direct(from, to) {
		return true
	}
	return (from == placeCreated || from == placeMerged || from == placeNotMerged) && direct(placeReady, to)
}
