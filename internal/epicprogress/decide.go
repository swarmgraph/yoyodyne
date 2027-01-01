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

// InsideWithoutRoom reports a piece a role decided is inside, or a reviewer session
// judged so in an earlier build, that did not join only because as many had joined
// as may. One turned away before anybody decided it names no session.
func (p Piece) InsideWithoutRoom() bool {
	return p.Outcome != nil && p.Outcome.Answer == AnswerLimit && p.Outcome.Session != ""
}

// LeadDecides reports a piece the Lead Product Manager owes a decision, in or out:
// one in the epic, or made to join it, whose present text no role decided and no
// reviewer judged inside. It is worked out at each reading, so the step is hers
// until her decision is recorded and is nobody's after it. What the operator put in
// or took out is his, and a piece decided inside that only waits for room is not hers.
func (v View) LeadDecides(epic epicscope.Epic, item beads.WorkItem) bool {
	entry, _ := v.Entry(Of(epic))
	piece, asked := entry.Asked(item.ID)
	switch {
	case !asked || epic.Has(item.ID) || epic.TakenOut(item.ID) || entry.LeftOut(item.ID):
		return false
	case entry.Has(item.ID):
		return v.TextWait(item) != ""
	case len(v.Holders(item.ID)) > 0:
		return false
	}
	return !piece.InsideWithoutRoom() || piece.Digest != TextDigest(item) || !entry.madeInside(v.Items(epic), piece)
}

// LeadDecidesNow is, by report identifier, the piece each question the harness put
// to the operator about one piece asked about, where the Lead Product Manager
// decides that piece now and nobody has answered yet.
func (v View) LeadDecidesNow() map[string]string {
	moved := map[string]string{}
	for _, epic := range v.Record.OpenEpics() {
		entry, _ := v.Entry(Of(epic))
		for _, piece := range entry.Pieces {
			id := piece.WorkItemID
			settled := piece.Outcome != nil && (piece.Outcome.Role != "" || piece.Outcome.Answer == AnswerInside || piece.InsideWithoutRoom())
			if settled || epic.Has(id) || epic.TakenOut(id) || entry.LeftOut(id) {
				continue
			}
			if answer := piece.Answered; answer != nil && answer.Asked != nil {
				moved[answer.Asked.Report] = id
			}
			if piece.Admitted() && !entry.Has(id) {
				moved[piece.Question] = id
				if piece.Reread != nil {
					moved[piece.Reread.Question] = id
				}
			}
		}
	}
	delete(moved, "")
	return moved
}

// Says is who decided and when, as status and a refusal name it.
func (o Outcome) Says() string {
	word := "in"
	if o.Answer == AnswerOutside {
		word = "out"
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
	// Edit is that the role edited the text of a piece that is in the epic and says
	// why it still is. The role that edits decides, whichever let the piece in, and
	// nothing joins, so what is asked of a piece joining is not asked again.
	Edit bool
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
	// Waits is why a piece decided in did not join yet: as many have joined as may.
	// It joins on this decision once there is room (Store.JoinForRoom).
	Waits string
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
	if !decision.Edit {
		if err := decision.outside(view, epic); err != nil {
			return Settled{}, err
		}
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
			if settled.Waits != "" {
				settled.Standing.Answer = AnswerLimit
			}
			entry.Pieces[at].decide(judgment, TextDigest(decision.Item), settled.Standing)
			if settled.Waits != "" {
				return nil
			}
			if decision.In && !wasIn {
				entry.letIn(Joined{WorkItemID: piece.WorkItemID, From: piece.From, Judgment: judgment + ": " + settled.Standing.Why, Session: decision.Session, At: settled.Standing.At,
					ToList: decision.Role == domain.RoleDevelopmentManager})
			} else if decision.Role == domain.RoleProductManager {
				entry.listed(piece.WorkItemID, "")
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
	case d.Edit && !entry.in(d.Item.ID):
		return refuse("%s is not in epic %s now, so an edit decides nothing about it", d.name(), epic.WorkItemID)
	case !d.Edit && d.Role == domain.RoleDevelopmentManager && piece.Admitted():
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
	waits := ""
	if d.In && !settled.Joined {
		waits = entry.Full(epic)
	}
	// One that waits for room is decided again only where there is room now.
	if standing, same := piece.standsAs(d); same && (standing.Answer != AnswerLimit || waits != "") {
		settled.Unchanged, settled.Standing, settled.Waits = true, standing, waits
		return epic, piece, settled, nil
	}
	if !d.In || d.Edit {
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
	}
	settled.Waits = waits
	return epic, piece, settled, nil
}

// standsAs is the decision that already says what this one asks. A piece left out
// stays out whatever its text becomes, and the Lead Product Manager's decision over
// the development manager's is a new one, because it is the one that binds her. A
// piece let in, by either, was let in with the text it had, and so was one that
// waits for room.
func (p Piece) standsAs(d Decision) (Outcome, bool) {
	standing, made := p.Decided()
	if !made || standing.Answer != d.answer() && !(d.In && standing.Answer == AnswerLimit) {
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
		return epicscope.Epic{}, Piece{}, fmt.Errorf("%s was not made as a piece of an open epic%s, so no role can put it in one or take it out: an item that already exists joins only where the operator adds it", d.name(), v.sourceIsOut(d))
	}
	return *found, made, nil
}

// sourceIsOut is why an item split from another is no piece of an open epic, as
// the record of the one it was split from says it, and empty for any other item.
func (v View) sourceIsOut(d Decision) string {
	if d.SplitFrom == nil {
		return ""
	}
	from, split := d.SplitFrom(d.Item.Notes)
	if !split {
		return ""
	}
	why := ", because " + from + ", which it was made from, "
	for _, epic := range slices.Backward(v.Record.Epics) {
		entry, _ := v.Entry(Of(epic))
		switch {
		case epic.WorkItemID == from && epic.Open():
			return why + "is the epic itself rather than an item in it"
		case epic.TakenOut(from):
			return why + "was taken out of epic " + epic.WorkItemID + " by the operator"
		case !epic.Has(from) && !entry.Has(from):
		case !epic.Open():
			return why + "was in epic " + epic.WorkItemID + ", which is no longer open"
		case entry.LeftOut(from) && !epic.Has(from):
			return why + "is out of epic " + epic.WorkItemID + " by a role's decision"
		default:
			return why + "entered epic " + epic.WorkItemID + " only after the split"
		}
	}
	return why + "is in no open epic"
}

// LetIn is the open epic an item is in because it joined rather than because the
// operator put it there, and empty for any other item and while epic mode is off.
// An edit by a role to the text of such a piece says why it is still in the epic.
func (s *Store) LetIn(item string) (string, error) {
	view, err := s.view()
	if err != nil {
		return "", err
	}
	for _, epic := range view.Record.OpenEpics() {
		if why := view.Unreadable(Of(epic)); why != "" && !epic.Has(item) {
			return "", fmt.Errorf("the progress of epic %s cannot be read: %s", epic.WorkItemID, why)
		}
		if entry, _ := view.Entry(Of(epic)); entry.in(item) && !epic.Has(item) && !epic.TakenOut(item) {
			return epic.WorkItemID, nil
		}
	}
	return "", nil
}

// view reads both records, and only the operator's while epic mode is off.
func (s *Store) view() (View, error) {
	record, err := epicscope.Read(s.stateRoot, s.product)
	if err != nil || !record.On() {
		return View{}, err
	}
	return Read(s.stateRoot, s.product, record)
}

// ToList is one piece the development manager let in that the Lead Product Manager
// has not been told of, and the epic it is in.
type ToList struct {
	Epic   string
	Piece  Joined
	naming Naming
}

// ToList is each such piece still in an open epic, in the order they joined. It is
// for her next turn to list, and is no step that anybody owes.
func (s *Store) ToList() ([]ToList, error) {
	view, err := s.view()
	if err != nil {
		return nil, err
	}
	var owed []ToList
	for _, epic := range view.Record.OpenEpics() {
		entry, _ := view.Entry(Of(epic))
		for _, joined := range entry.Joined {
			if joined.ToList && entry.in(joined.WorkItemID) && !epic.TakenOut(joined.WorkItemID) {
				owed = append(owed, ToList{Epic: epic.WorkItemID, Piece: joined, naming: Of(epic)})
			}
		}
	}
	return owed, nil
}

// Listed records that a turn of the Lead Product Manager's listed these pieces. One
// let in again since is still to be listed.
func (s *Store) Listed(pieces []ToList) error {
	for _, piece := range pieces {
		if err := s.change(piece.naming, func(entry *Entry) error {
			if !entry.listed(piece.Piece.WorkItemID, piece.Piece.Judgment) {
				return errUnchanged
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// listed takes a piece off what is to be listed, where it joined by the judgment
// named or none is named, and answers whether that changed anything.
func (e *Entry) listed(item, judgment string) bool {
	at := slices.IndexFunc(e.Joined, func(j Joined) bool {
		return j.WorkItemID == item && j.ToList && (judgment == "" || j.Judgment == judgment)
	})
	if at >= 0 {
		e.Joined[at].ToList = false
	}
	return at >= 0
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
