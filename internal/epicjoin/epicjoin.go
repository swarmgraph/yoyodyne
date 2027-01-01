// Package epicjoin is the harness's round over the pieces made to join a named
// epic. It asks no reviewer session whether a piece belongs: the role that makes a
// piece decides that, in the act that makes it, and a piece no role decided is a step
// the Lead Product Manager owes (epicprogress.View.LeadDecides).
// docs/decisions/roles-decide-what-joins-an-epic.md states the rule.
//
// For a piece the round does three things, and calls no provider for any of them
// (pieces.go). It records one that an act made and no role decided, so that status
// names it and her pass is started for it. It lets in one decided inside that was
// turned away for the limit alone, oldest first, once there is room
// (docs/decisions/how-many-pieces-may-join-an-epic.md). And while any needs room it
// has one question for the epic put to the operator, which ends when none does
// (room.go).
//
// It knows an act by what the act wrote: the note a split writes, the owed
// correction of a check of the whole epic or of a review comment that names the
// piece, and the record an admission wrote of a finding or a build piece.
//
// It also asks the Lead Product Manager, by a report, for the evidence a check of
// the whole epic that could not tell lacked (evidence.go), and about open work
// outside an epic that could block a member (blockers.go), and reports a paid call
// whose result cannot be known (unknown.go).
package epicjoin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// SettlesWithin is how long after an item is made the round leaves it alone, so
// that the role making it lets it in within its own act and it is never named as
// a step nobody took.
const SettlesWithin = 2 * time.Minute

// Progress is what is written. It is satisfied by the store of internal/epicprogress.
type Progress interface {
	Ask(naming epicprogress.Naming, piece epicprogress.Piece) error
	JoinForRoom(naming epicprogress.Naming, item, digest string) (joined bool, err error)
	RoomQuestioned(naming epicprogress.Naming, report string) (string, error)
	RoomEnded(naming epicprogress.Naming) error
	Alone() (release func() error, held bool, err error)
	Noted(epic, check string) error
	AskEvidence(naming epicprogress.Naming, check, reportID string) error
	BlockerAsked(naming epicprogress.Naming, blocker epicprogress.Blocker) (string, error)
	EvidenceAnswered(naming epicprogress.Naming, check, reportID, reason string, recorded time.Time, operator ownership.OperatorReason) error
}

// Joiner makes the round over the open epics.
type Joiner struct {
	StateRoot string
	Product   domain.ProductID
	Progress  Progress
	// Items is every item the tracker holds.
	Items func(ctx context.Context) ([]beads.WorkItem, error)
	// SplitFrom reads from an item's notes what the development manager split it from.
	SplitFrom func(notes string) (from string, split bool)
	// Note appends a note to an item. It writes the note of fixed form on a
	// correcting piece whose owed correction names it and says no note is on it.
	Note  func(ctx context.Context, item, note string) error
	NewID func() (string, error)
	// Evidence is where the question about the evidence a check that could not
	// tell lacked is filed and its answer read (evidence.go). Without its reports
	// nothing is asked. The operator's question about room in an epic is filed in
	// the same pile.
	Evidence Evidence
	Now      func() time.Time
}

// Owed reports whether the round has something to do now: a piece to record or let
// in, a note on a correcting piece, or a question to file or whose answer to read.
// It calls no provider.
func (j Joiner) Owed(ctx context.Context) (bool, error) {
	if steps, err := j.pieceSteps(ctx); err != nil || len(steps) > 0 {
		return len(steps) > 0, err
	}
	if steps, err := j.roomSteps(ctx); err != nil || len(steps) > 0 {
		return len(steps) > 0, err
	}
	notes, err := j.unnoted()
	if err != nil || len(notes) > 0 {
		return len(notes) > 0, err
	}
	if owed, err := j.evidenceOwed(); err != nil || owed {
		return owed, err
	}
	return j.blockersOwed(ctx)
}

// unnoted is each correction that names its piece and has no note on it yet: a
// check's, or a review comment's where comment is set.
type unnoted struct {
	naming  epicprogress.Naming
	check   epicprogress.Check
	comment *epicprogress.Comment
}

func (u unnoted) piece() string {
	if u.comment != nil {
		return u.comment.Owed.Piece
	}
	return u.check.Owed.Piece
}

func (j Joiner) unnoted() ([]unnoted, error) {
	view, err := j.read()
	if err != nil || !view.Record.On() {
		return nil, err
	}
	var found []unnoted
	for _, epic := range view.Record.OpenEpics() {
		entry, _ := view.Entry(epicprogress.Of(epic))
		for _, check := range entry.Checks {
			if check.Owed != nil && check.Owed.Piece != "" && !check.Owed.Noted {
				found = append(found, unnoted{naming: epicprogress.Of(epic), check: check})
			}
		}
		for _, comment := range entry.Comments {
			if comment.Owed != nil && comment.Owed.Piece != "" && !comment.Owed.Noted {
				found = append(found, unnoted{naming: epicprogress.Of(epic), comment: &comment})
			}
		}
	}
	return found, nil
}

// note writes the note of fixed form on each correcting piece that has none, the
// one a stop between the two writes of its creation left out.
func (j Joiner) note(ctx context.Context) error {
	found, err := j.unnoted()
	if err != nil || j.Note == nil {
		return err
	}
	var problems []error
	for _, one := range found {
		note := epicprogress.CorrectionNote(one.naming.WorkItemID, one.check)
		if one.comment != nil {
			note = epicprogress.CommentCorrectionNote(one.naming.WorkItemID, *one.comment)
		}
		if err := j.Note(ctx, one.piece(), note); err != nil {
			problems = append(problems, fmt.Errorf("write the note on %s: %w", one.piece(), err))
			continue
		}
		if one.comment != nil {
			noted, can := j.Progress.(commentNotes)
			if !can {
				problems = append(problems, errors.New("the epics' progress is wired without the record of review comments"))
				continue
			}
			problems = append(problems, noted.NotedComment(one.naming.WorkItemID, one.comment.ID))
			continue
		}
		problems = append(problems, j.Progress.Noted(one.naming.WorkItemID, one.check.ID))
	}
	return errors.Join(problems...)
}

// commentNotes writes that the note is on a piece a review comment's correction
// names. It is satisfied by the store of internal/epicprogress.
type commentNotes interface {
	NotedComment(epic, comment string) error
}

// Round does what is owed. Where another process is doing it, it does nothing.
func (j Joiner) Round(ctx context.Context) error {
	release, held, err := j.Progress.Alone()
	if err != nil || !held {
		return err
	}
	defer release()
	return errors.Join(j.note(ctx), j.evidence(), j.unknownCalls(), j.askBlockers(ctx), j.settlePieces(ctx), j.askRoom(ctx))
}

func (j Joiner) read() (epicprogress.View, error) {
	record, err := epicscope.Read(j.StateRoot, j.Product)
	if err != nil || !record.On() {
		return epicprogress.View{Record: record}, err
	}
	return epicprogress.Read(j.StateRoot, j.Product, record)
}

// undecided is each open item in no open epic that was made to join this one and
// that nobody has decided yet, or that waits only for room.
func (j Joiner) undecided(view epicprogress.View, epic epicscope.Epic, entry epicprogress.Entry, items []beads.WorkItem) map[string]bool {
	waiting := map[string]bool{}
	for _, item := range items {
		if item.Status == "closed" || epic.TakenOut(item.ID) || len(view.Holders(item.ID)) > 0 {
			continue
		}
		if piece, asked := entry.Asked(item.ID); asked {
			waiting[item.ID] = view.LeadDecides(epic, item) || piece.InsideWithoutRoom()
			continue
		}
		_, _, waiting[item.ID] = view.MadeFrom(epic, item, j.SplitFrom)
	}
	return waiting
}

// pile reads the collected reports once, where a question is asked about.
type pile struct {
	reports Reports
	read    bool
	ids     map[string]bool
}

func (p *pile) load() error {
	if p.read {
		return nil
	}
	if p.reports == nil {
		return errors.New("no pile of reports is wired to put a question about scope in")
	}
	reports, err := p.reports.List()
	if err != nil {
		return fmt.Errorf("read the reports: %w", err)
	}
	p.ids = map[string]bool{}
	for _, reported := range reports {
		p.ids[reported.ID] = true
	}
	p.read = true
	return nil
}

func (p *pile) filed(id string) (bool, error) {
	if id == "" {
		return false, nil
	}
	err := p.load()
	return p.ids[id], err
}
