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
//
// A change request on a member's open pull request is still judged by a reviewer
// session before the existing repair from pull request feedback answers it
// (comment.go).
package epicjoin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

const (
	// maxFailures is how many sessions may end without answering a judgment before
	// the development manager decides. A call the provider refused costs nothing and
	// is not one.
	maxFailures = 6

	// SettlesWithin is how long after an item is made the round leaves it alone, so
	// that the role making it lets it in within its own act and it is never named as
	// a step nobody took.
	SettlesWithin = 2 * time.Minute

	maxWhyBytes = 2 << 10
	source      = "harness.epic-join"
)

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

// Log keeps what was sent and what came back of each judgment, under its
// identifier. It is what a judgment is looked up in.
type Log interface {
	AppendEvent(event execution.Event) error
	LoadEvents(id string) ([]execution.Event, error)
}

// Request is one judgment for a fresh reviewer session.
type Request struct {
	ID           string
	System       string
	Prompt       string
	LastSequence uint64
	Sink         func(execution.Event) error
	// Permission is the leave to make the call (internal/budget).
	Permission budget.Permission
}

// Joiner makes the round over the open epics, and judges a review comment.
type Joiner struct {
	StateRoot string
	Product   domain.ProductID
	Progress  Progress
	Log       Log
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
	// nothing is asked. A question about a review comment, and the operator's about
	// room in an epic, are filed in the same pile.
	Evidence Evidence
	// Judge makes the call in a session of its own, which is never resumed.
	Judge func(ctx context.Context, request Request) (backend.RunResult, error)
	// MayStart asks the one decision on what may start (internal/maystart).
	MayStart func(maystart.Start) maystart.Decision
	// Paused is whether the operator has paused what the harness spends, read before
	// each call. One that cannot be read is an error and makes no call.
	Paused func() (bool, error)
	Now    func() time.Time
}

var errPaused = errors.New("the operator has paused what the harness spends")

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

// ending is what the harness writes of a judgment once its call has ended: the
// outcome, as it is kept, or why nothing answered.
type ending struct {
	Outcome string `json:"outcome,omitempty"`
	Refused string `json:"refused,omitempty"`
	// Failed is that a session was started, so the call may have cost something.
	Failed bool `json:"failed,omitempty"`
}

type sentState int

const (
	notSent sentState = iota
	sent
	unanswered
	answered
)

type sending struct {
	state    sentState
	at       time.Time
	outcome  string
	failures int
	sequence uint64
}

// lastOf is how the last sending of a judgment stands in its log.
func lastOf(events []execution.Event) sending {
	var last sending
	for _, event := range events {
		last.sequence = max(last.sequence, event.Sequence)
		if event.Source != source {
			continue
		}
		last.at = event.Timestamp
		if event.Type == execution.EventReviewStarted {
			last.state = sent
			continue
		}
		var ended ending
		if json.Unmarshal(event.Payload, &ended) != nil {
			continue
		}
		last.state, last.outcome = answered, ended.Outcome
		if ended.Outcome == "" {
			last.state = unanswered
			if ended.Failed {
				last.failures++
			}
		}
	}
	return last
}

// lookUp finds what became of a judgment that was reserved. A log that cannot be
// read shows nothing.
func (j Joiner) lookUp(id string) (string, epicprogress.Looked, error) {
	events, err := j.Log.LoadEvents(id)
	if err != nil {
		return "", epicprogress.CannotTell, nil
	}
	switch last := lastOf(events); {
	case last.state == answered:
		return last.outcome, epicprogress.Found, nil
	case last.state == sent:
		return "", epicprogress.CannotTell, nil
	case !last.permission().Granted():
		return fmt.Sprintf("%d sessions ended without answering", last.failures), epicprogress.CannotTell, nil
	default:
		return "", epicprogress.NotSent, nil
	}
}

// permission is the budget's leave to send a judgment again.
func (s sending) permission() budget.Permission {
	return budget.Decide(budget.Spent{Turns: s.failures}, budget.Limits{Turns: maxFailures}).Permission
}

// send makes the call for a review comment's judgment, after the one decision
// allows start. What it is and what came of it are written to its log
// before and after.
func (j Joiner) send(ctx context.Context, start maystart.Start, id, system, asked string) (string, error) {
	events, err := j.Log.LoadEvents(id)
	if err != nil {
		return "", err
	}
	before := lastOf(events)
	permission := before.permission()
	if !permission.Granted() {
		return "", errors.New("no further session may be started for it")
	}
	if decision := j.MayStart(start); !decision.MayStart() {
		return "", fmt.Errorf("the judgment may not start: %s", decision.Why)
	}
	if paused, err := j.Paused(); err != nil {
		return "", fmt.Errorf("read whether the operator has paused what the harness spends: %w", err)
	} else if paused {
		return "", errPaused
	}
	sequence := before.sequence
	write := func(kind execution.EventType, payload any) error {
		event, err := execution.NewEvent(id, sequence+1, j.Now(), kind, source, payload)
		if err == nil {
			err = j.Log.AppendEvent(event)
		}
		if err == nil {
			sequence++
		}
		return err
	}
	if err := write(execution.EventReviewStarted, nil); err != nil {
		return "", fmt.Errorf("record that the judgment is sent: %w", err)
	}
	result, err := j.Judge(ctx, Request{ID: id, System: system, Prompt: asked, LastSequence: sequence, Permission: permission,
		Sink: func(event execution.Event) error {
			sequence = max(sequence, event.Sequence)
			return j.Log.AppendEvent(event)
		}})
	if paused := budget.PausedBy(err); paused != nil {
		// The pause came on after it was read above: nothing was sent, so the
		// judgment stays owed.
		return "", errors.Join(errPaused, write(execution.EventReviewCompleted, ending{Refused: paused.Error()}))
	}
	if why, failed := noAnswer(ctx, result, err); why != "" {
		return "", errors.Join(errors.New(why), write(execution.EventReviewCompleted, ending{Refused: why, Failed: failed}))
	}
	says, err := encode(outcomeOf(result))
	if err != nil {
		return "", err
	}
	if err := write(execution.EventReviewCompleted, ending{Outcome: says}); err != nil {
		return "", fmt.Errorf("record the answer: %w", err)
	}
	return says, nil
}

func encode(outcome epicprogress.Outcome) (string, error) {
	encoded, err := json.Marshal(outcome)
	return string(encoded), err
}

// noAnswer is why a session that failed answered nothing, and empty for one that
// completed. failed is that it may have cost something.
func noAnswer(ctx context.Context, result backend.RunResult, err error) (why string, failed bool) {
	switch {
	case err == nil && !result.IsError:
		return "", false
	case result.UsageLimit != nil:
		return "the provider has no capacity left in its usage limit", false
	case result.ServerOverload != nil || result.ProviderOutage != nil:
		return "the provider did not answer", false
	case ctx.Err() != nil:
		return "the harness stopped while the judging session ran", true
	case err != nil:
		return oneline.Fold(fmt.Sprintf("the judging session failed: %v", err), maxWhyBytes), result.SessionID != "" || result.LastEvent != 0
	default:
		return oneline.Fold("the judging session failed: "+result.DescribeFailure(), maxWhyBytes), true
	}
}

// outcomeOf reads what a session that completed answered. An answer that cannot be
// read cannot tell.
func outcomeOf(result backend.RunResult) epicprogress.Outcome {
	cannot := func(why string) epicprogress.Outcome {
		return epicprogress.Outcome{Answer: epicprogress.AnswerCannotTell, Why: why, Session: result.SessionID}
	}
	var said struct {
		Answer epicprogress.Answer `json:"answer"`
		Why    string              `json:"why"`
	}
	from, to := strings.Index(result.FinalText, "{"), strings.LastIndex(result.FinalText, "}")
	if from < 0 || to < from || json.Unmarshal([]byte(result.FinalText[from:to+1]), &said) != nil {
		return cannot("the judging session's answer could not be read")
	}
	why := oneline.Fold(said.Why, maxWhyBytes)
	switch {
	case why == "" || result.SessionID == "":
		return cannot("the judging session gave no reason, or is not known")
	case slices.Contains([]epicprogress.Answer{epicprogress.AnswerInside, epicprogress.AnswerOutside, epicprogress.AnswerCannotTell}, said.Answer):
		return epicprogress.Outcome{Answer: said.Answer, Why: why, Session: result.SessionID}
	}
	return cannot("the judging session gave none of the three answers")
}

// removedOf is each item the operator took out of the epic and has not put back,
// with the operator's words, as a judging session is given them.
func removedOf(epic epicscope.Epic, items []beads.WorkItem) string {
	var said strings.Builder
	for _, removal := range epic.Removed {
		if !epic.TakenOut(removal.WorkItemID) {
			continue
		}
		var item beads.WorkItem
		if at := slices.IndexFunc(items, func(listed beads.WorkItem) bool { return listed.ID == removal.WorkItemID }); at >= 0 {
			item = items[at]
		}
		fmt.Fprintf(&said, "- %s, %s: %s\n  The operator: %s\n", removal.WorkItemID, item.Title, item.Description, removal.Words)
	}
	if said.Len() == 0 {
		return "None.\n"
	}
	return said.String()
}
