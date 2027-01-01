package epicprogress

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A role's decision that a piece one of the five acts made is in the epic or out
// of it. It is kept as the piece's Outcome with the role added, its session being
// the conversation and turn that decided, and it stands over any judgment of the
// same text. docs/decisions/roles-decide-what-joins-an-epic.md, points 4, 5 and 8,
// states the rule.

// Decided is the latest decision a role recorded about the piece, where one did.
func (p Piece) Decided() (Outcome, bool) { return p.decidedBy("") }

// decidedBy is the latest decision of one role, or of any where none is named.
func (p Piece) decidedBy(role domain.AgentRole) (Outcome, bool) {
	by := func(o Outcome) bool { return o.Role != "" && (role == "" || o.Role == role) }
	if p.Outcome != nil && by(*p.Outcome) {
		return *p.Outcome, true
	}
	for _, earlier := range slices.Backward(p.Earlier) {
		if by(earlier.Outcome) {
			return earlier.Outcome, true
		}
	}
	return Outcome{}, false
}

// questionsDecided is each question about scope filed about the piece before a
// role decided it.
func (p Piece) questionsDecided() []string {
	_, made := p.Decided()
	before := len(p.Earlier)
	if p.Outcome == nil || p.Outcome.Role == "" {
		for before > 0 && p.Earlier[before-1].Outcome.Role == "" {
			before--
		}
	}
	var questions []string
	for _, earlier := range p.Earlier[:before] {
		if made && earlier.Question != "" {
			questions = append(questions, earlier.Question)
		}
	}
	return questions
}

// LeftOut reports a piece whose latest decision by a role is that it is out. One
// that had joined is stopped: it keeps its place among Joined, and so counts
// toward the limit, and it is no item of the epic until a role lets it back in.
func (e Entry) LeftOut(item string) bool {
	piece, _ := e.Asked(item)
	decided, made := piece.Decided()
	return made && decided.Answer == AnswerOutside
}

// in reports an item that joined and was not stopped since.
func (e Entry) in(item string) bool { return e.Has(item) && !e.LeftOut(item) }

// LeftOutOf is the open epic a role's decision left an item out of, and that
// decision, for an item in no open epic.
func (v View) LeftOutOf(item string) (epic string, decided Outcome, found bool) {
	if len(v.Holders(item)) > 0 {
		return "", Outcome{}, false
	}
	for _, open := range v.Record.OpenEpics() {
		entry, _ := v.Entry(Of(open))
		if piece, _ := entry.Asked(item); entry.LeftOut(item) && !open.TakenOut(item) {
			decided, _ = piece.Decided()
			return open.WorkItemID, decided, true
		}
	}
	return "", Outcome{}, false
}

// Says is who decided and when, as status and a refusal name it.
func (o Outcome) Says() string {
	word := "out"
	if o.Answer == AnswerInside {
		word = "in"
	}
	return fmt.Sprintf("decided %s by the %s in %s", word, o.Role.Title(), o.Session)
}

// MadeFrom is the piece an item nothing is recorded of yet would be, and the
// review comment whose owed correction names it, where one does: a correction, read
// from the progress alone, or a piece the development manager split from an item in
// the epic while it was one. splitFrom reads the split from the item's notes. It
// answers no for an item no act of the rule made, or that an open epic holds.
func (v View) MadeFrom(epic epicscope.Epic, item beads.WorkItem, splitFrom func(notes string) (string, bool)) (Piece, *Comment, bool) {
	if len(v.Holders(item.ID)) > 0 {
		return Piece{}, nil, false
	}
	entry, _ := v.Entry(Of(epic))
	piece := Piece{WorkItemID: item.ID, Digest: TextDigest(item)}
	if comment, correcting := entry.CorrectingComment(item.ID); correcting {
		piece.From = FromComment(comment.ID)
		return piece, &comment, true
	}
	if check, correcting := entry.Correcting(item.ID); correcting {
		piece.From = FromCheck(check.ID)
		return piece, nil, true
	}
	from, split := splitFrom(item.Notes)
	entered, member := v.enteredAt(epic, from)
	// The split is of a member only where it was one at the time. The tracker
	// keeps whole seconds.
	if !split || !member || item.CreatedAt.IsZero() || item.CreatedAt.Before(entered.Truncate(time.Second)) || item.ID == epic.WorkItemID {
		return Piece{}, nil, false
	}
	piece.From = from
	return piece, nil, true
}

// enteredAt is when an item now in an epic entered it.
func (v View) enteredAt(epic epicscope.Epic, id string) (time.Time, bool) {
	if at := slices.IndexFunc(epic.Members, func(m epicscope.Member) bool { return m.WorkItemID == id }); at >= 0 {
		return epic.Members[at].AddedAt, true
	}
	entry, _ := v.Entry(Of(epic))
	if at := slices.IndexFunc(entry.Joined, func(j Joined) bool { return j.WorkItemID == id }); at >= 0 && slices.Contains(v.Items(epic), id) {
		return entry.Joined[at].At, true
	}
	return time.Time{}, false
}

// Decision is a role's decision about one piece, with what the rules ask beside
// the record.
type Decision struct {
	Item beads.WorkItem
	Role domain.AgentRole
	In   bool
	Why  string
	// Session is the conversation and turn that decided.
	Session string
	// SplitFrom reads from an item's notes what the development manager split it from.
	SplitFrom func(notes string) (from string, split bool)
	// Items is every item the tracker holds, closed ones too, asked only to let one in.
	Items func() ([]beads.WorkItem, error)
	// Landed is why the piece's change can no longer be stopped, and empty where it
	// can: asked only to leave one out.
	Landed func() (string, error)
}

func (d Decision) name() string { return strings.TrimSpace(d.Item.Title) + " (" + d.Item.ID + ")" }

func (d Decision) answer() Answer {
	if d.In {
		return AnswerInside
	}
	return AnswerOutside
}

// Settled is what became of a decision that was not refused.
type Settled struct {
	Epic, From string
	// Unchanged is that the record said so already, and Standing the decision that does.
	Unchanged bool
	Standing  Outcome
	// Joined is that the piece had joined before the decision.
	Joined bool
}

// DecidePiece records a role's decision that a piece is in its epic or out of it.
// Every refusal changes nothing and names the piece and the rule that stopped it.
// What is asked of the tracker and the runs is asked before the operator's record
// is held still, and the rules the record answers are asked again under it.
func (s *Store) DecidePiece(decision Decision) (Settled, error) {
	if decision.Role != domain.RoleProductManager && decision.Role != domain.RoleDevelopmentManager {
		return Settled{}, fmt.Errorf("only the Lead Product Manager and the development manager decide whether a piece is in an epic, so the %s cannot decide %s", decision.Role.Title(), decision.name())
	}
	if !beads.ValidIssueID(decision.Item.ID) || strings.TrimSpace(decision.Why) == "" || decision.Session == "" {
		return Settled{}, errors.New("a decision about a piece needs the piece, a reason, and the conversation and turn that decided")
	}
	record, err := epicscope.Read(s.stateRoot, s.product)
	if err != nil {
		return Settled{}, err
	}
	view, err := Read(s.stateRoot, s.product, record)
	if err != nil {
		return Settled{}, err
	}
	epic, _, settled, err := view.decides(decision)
	if err != nil || settled.Unchanged {
		return settled, err
	}
	if err := decision.outside(view, epic); err != nil {
		return Settled{}, err
	}
	judgment, err := runstate.NewBranchReviewID()
	if err != nil {
		return Settled{}, err
	}
	err = epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		view, err := Read(s.stateRoot, s.product, record)
		if err != nil {
			return err
		}
		var piece Piece
		if epic, piece, settled, err = view.decides(decision); err != nil || settled.Unchanged {
			return err
		}
		return s.change(Of(epic), func(entry *Entry) error {
			at, wasIn := entry.piece(piece.WorkItemID), entry.in(piece.WorkItemID)
			if at < 0 {
				piece.At = s.now().UTC()
				entry.Pieces, at = append(entry.Pieces, piece), len(entry.Pieces)
			}
			settled.Standing = Outcome{At: s.now().UTC(), Answer: decision.answer(), Why: strings.TrimSpace(decision.Why), Session: decision.Session, Role: decision.Role}
			entry.Pieces[at].decide(judgment, TextDigest(decision.Item), settled.Standing)
			if decision.In && !wasIn {
				entry.letIn(Joined{WorkItemID: piece.WorkItemID, From: piece.From, Judgment: judgment + ": " + settled.Standing.Why, Session: decision.Session, At: settled.Standing.At})
			}
			return nil
		})
	})
	if err != nil {
		return Settled{}, err
	}
	return settled, nil
}

// decide makes a role's decision the piece's outcome for the text it names. What
// was settled before is kept among the earlier ones, and a judgment still under
// way is no longer waited for.
func (p *Piece) decide(judgment, digest string, outcome Outcome) {
	if p.Outcome != nil {
		question := p.Question
		if question == "" && p.Reread != nil {
			question = p.Reread.Question
		}
		p.Earlier = append(p.Earlier, EarlierJudgment{Judgment: p.Judgment, Digest: p.Digest, Outcome: *p.Outcome, Question: question})
	}
	p.Judgment, p.Digest, p.Outcome, p.Question, p.Answered, p.Seen = judgment, digest, &outcome, "", nil, nil
	p.WithSource, p.Reread = true, nil
}

// letIn writes a piece among those that joined, in the place it has already where
// it was stopped. A piece that is in the epic already keeps when it joined, so the
// check of the whole epic is not owed again for it.
func (e *Entry) letIn(joined Joined) {
	if at := slices.IndexFunc(e.Joined, func(j Joined) bool { return j.WorkItemID == joined.WorkItemID }); at >= 0 {
		e.Joined[at] = joined
		return
	}
	e.Joined = append(e.Joined, joined)
}

// decides is the open epic whose record holds the piece, the piece, and how the
// decision stands against what the record alone can answer.
func (v View) decides(d Decision) (epicscope.Epic, Piece, Settled, error) {
	refuse := func(format string, args ...any) (epicscope.Epic, Piece, Settled, error) {
		return epicscope.Epic{}, Piece{}, Settled{}, fmt.Errorf(format, args...)
	}
	if !v.Record.On() {
		return refuse("epic mode is off, so nobody decides whether %s is in an epic", d.name())
	}
	epic, piece, err := v.madeIn(d)
	if err != nil {
		return refuse("%w", err)
	}
	entry, _ := v.Entry(Of(epic))
	settled := Settled{Epic: epic.WorkItemID, From: piece.From, Joined: entry.Has(d.Item.ID)}
	switch {
	case epic.Has(d.Item.ID):
		return refuse("the operator put %s in epic %s, so only the operator takes it out", d.name(), epic.WorkItemID)
	case epic.TakenOut(d.Item.ID):
		return refuse("the operator took %s out of epic %s, so no role decides it, and only the operator can put it back", d.name(), epic.WorkItemID)
	case d.Role == domain.RoleDevelopmentManager && piece.Admitted():
		return refuse("the Lead Product Manager admitted %s, so only the Lead Product Manager decides whether it is in epic %s; the development manager decides a piece split from the epic's work and a correction", d.name(), epic.WorkItemID)
	}
	lead, led := piece.decidedBy(domain.RoleProductManager)
	stopped := led && lead.Answer == AnswerOutside
	if d.Role == domain.RoleDevelopmentManager && stopped {
		if d.In {
			return refuse("the Lead Product Manager decided that %s is out of epic %s, and that stands over the development manager's decision, so only the Lead Product Manager can let it in: %s", d.name(), epic.WorkItemID, lead.Why)
		}
		settled.Unchanged, settled.Standing = true, lead
		return epic, piece, settled, nil
	}
	if standing, same := piece.standsAs(d); same {
		settled.Unchanged, settled.Standing = true, standing
		return epic, piece, settled, nil
	}
	if !d.In {
		return epic, piece, settled, nil
	}
	holders := slices.DeleteFunc(v.Holders(d.Item.ID), func(holder epicscope.Epic) bool { return holder.WorkItemID == epic.WorkItemID })
	switch {
	case len(holders) > 0:
		return refuse("%s is already in epic %s, and a piece is in one open epic at a time", d.name(), holders[0].WorkItemID)
	case d.Item.Status == "closed":
		return refuse("%s is closed, so there is nothing of it left to let into epic %s", d.name(), epic.WorkItemID)
	case !entry.madeInside(v.Items(epic), piece):
		return refuse("%s was made from %s, and that is no longer in epic %s, or another piece was written in its place, so it cannot be let in", d.name(), piece.From, epic.WorkItemID)
	case !settled.Joined && entry.Full(epic) != "":
		return refuse("%s cannot join epic %s: %s. Only the operator can add it past that, with `yoyo epic add %s %s`", d.name(), epic.WorkItemID, entry.Full(epic), epic.WorkItemID, d.Item.ID)
	}
	return epic, piece, settled, nil
}

// standsAs is the decision that already says what this one asks. A piece left out
// stays out whatever its text becomes, and the Lead Product Manager's decision over
// the development manager's is a new one, because it is the one that binds her. A
// piece let in, by either, was let in with the text it had.
func (p Piece) standsAs(d Decision) (Outcome, bool) {
	standing, made := p.Decided()
	if !made || standing.Answer != d.answer() {
		return Outcome{}, false
	}
	if !d.In {
		return standing, standing.Role == d.Role
	}
	return standing, p.Outcome != nil && p.Outcome.Role != "" && p.Digest == TextDigest(d.Item)
}

// madeIn is the open epic one of the five acts made the piece in, and the piece as
// its record keeps it or would.
func (v View) madeIn(d Decision) (epicscope.Epic, Piece, error) {
	var found *epicscope.Epic
	var made Piece
	for _, epic := range v.Record.OpenEpics() {
		if why := v.Unreadable(Of(epic)); why != "" {
			return epicscope.Epic{}, Piece{}, fmt.Errorf("the progress of epic %s cannot be read, so nothing is decided about %s: %s", epic.WorkItemID, d.name(), why)
		}
		entry, _ := v.Entry(Of(epic))
		piece, asked := entry.Asked(d.Item.ID)
		if at := slices.IndexFunc(entry.Joined, func(j Joined) bool { return j.WorkItemID == d.Item.ID }); !asked && at >= 0 {
			piece, asked = Piece{WorkItemID: d.Item.ID, From: entry.Joined[at].From}, true // joined before pieces were kept
		}
		if !asked && d.SplitFrom != nil {
			piece, _, asked = v.MadeFrom(epic, d.Item, d.SplitFrom)
		}
		if !asked && epic.Has(d.Item.ID) {
			return epicscope.Epic{}, Piece{}, fmt.Errorf("the operator put %s in epic %s, so only the operator takes it out", d.name(), epic.WorkItemID)
		}
		// The epic it is in now answers before one it was only asked about in.
		if asked && (found == nil || entry.in(d.Item.ID)) {
			found, made = &epic, piece
		}
	}
	if found == nil {
		return epicscope.Epic{}, Piece{}, fmt.Errorf("%s was not made as a piece of an open epic, so no role can put it in one or take it out: an item that already exists joins only where the operator adds it", d.name())
	}
	return *found, made, nil
}

// outside asks what the record cannot answer: to let a piece in, whether open work
// outside the epic could block it; to leave one out, whether its change is past
// stopping. What cannot be read refuses.
func (d Decision) outside(view View, epic epicscope.Epic) error {
	if !d.In {
		if d.Landed == nil {
			return fmt.Errorf("whether the change of %s has landed cannot be read, so it is not stopped", d.name())
		}
		landed, err := d.Landed()
		if err != nil {
			return fmt.Errorf("whether the change of %s has landed or is in the merge queue could not be read, so it is not stopped: %w", d.name(), err)
		}
		if landed != "" {
			return fmt.Errorf("%s cannot be stopped, because its change %s", d.name(), landed)
		}
		return nil
	}
	if d.Items == nil {
		return fmt.Errorf("what %s waits on cannot be read, so it is not let in", d.name())
	}
	items, err := d.Items()
	if err != nil {
		return fmt.Errorf("what %s waits on could not be read, so it is not let in: %w", d.name(), err)
	}
	inside := append([]string{epic.WorkItemID, d.Item.ID}, view.Items(epic)...)
	var named, ids []string
	for _, blocker := range beads.OutsideBlockers([]string{d.Item.ID}, func(id string) bool { return slices.Contains(inside, id) }, items) {
		named, ids = append(named, strings.TrimSpace(blocker.Title)+" ("+blocker.ID+")"), append(ids, blocker.ID)
	}
	if len(named) > 0 {
		return fmt.Errorf("%s could be blocked by open work outside epic %s, so it cannot be let in: %s. Take that link off, or have the operator add the work with `yoyo epic add %s %s`",
			d.name(), epic.WorkItemID, strings.Join(named, ", "), epic.WorkItemID, strings.Join(ids, " "))
	}
	return nil
}
