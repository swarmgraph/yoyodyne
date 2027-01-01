// Package maystart decides whether something may start under the epics the
// operator has named. It is the only code that answers that, and it is asked
// beside the hold on new work, the hold for design and every other check: a yes
// here lifts none of them.
//
// Membership is read from the record of named epics (epicscope) and the pieces
// recorded as joined (epicprogress), and never worked out from the tracker.
package maystart

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epiccost"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
)

// Answer is what was decided. Only May starts anything.
type Answer string

const (
	May          Answer = "may"
	MayNot       Answer = "may-not"
	CouldNotTell Answer = "could-not-tell"
)

// Decision is the answer and, unless it is May, why in plain words.
type Decision struct {
	Answer Answer
	Why    string
	// Open is the epics that have not ended, on a run refused for being in none
	// of them: each is one the operator can add its item to.
	Open []string
	// Clears is what lets the same start go ahead, in words, where it is neither
	// adding the item nor a file being mended.
	Clears string
	// ByBudget is a refusal by the epic's budget. It is not kept in the record of
	// refused starts: the epic's own line in status says it.
	ByBudget bool `json:"by_budget,omitempty"`
	// Outside is a refusal of a work item's run because the item is in no open
	// epic, as against one refused for any other reason. The read model asks it
	// to put the Blocked list's work outside the open epics in a group of its
	// own (docs/designs/dashboard-design.md, under "The Blocked list in groups"),
	// so that rule is decided here once.
	Outside bool `json:"outside,omitempty"`
	// NotKept is why Ask could not keep the answer in the record of refused
	// starts. The answer stands either way.
	NotKept error `json:"-"`
}

// MayStart reports a yes. Being unable to tell is not one, and nor is a decision
// nobody made.
func (d Decision) MayStart() bool { return d.Answer == May }

// Start is what is about to start and by which path. It is made only by the
// functions below, and one made by none of them cannot be judged.
type Start struct {
	path  Path
	what  what
	items []string
	role  domain.AgentRole

	// runID is the run a work item's start is about; see OfRun.
	runID string

	document Document

	// checked is the document a writing turn is about, judged against the open
	// epics as the caller read them; see DocumentWritingOf.
	checked *checkedDocument

	// target is the branch a team branch update is for.
	target string

	// naming is the naming of an epic a piece would join.
	naming epicprogress.Naming

	// agent, source and due are said of a role's pass only; see OfAgent and Due.
	agent  string
	source string
	due    string
}

// Document is which document a run publishes. A refusal of it is kept under its
// identifier, so the same document is one entry whichever write is refused.
type Document struct {
	ID    string
	Title string
	// WriteID is the write being published, and ConfirmedAt when it was
	// confirmed, which says which of two writes is the newer.
	WriteID     string
	ConfirmedAt time.Time
	// Owner is the role that wrote it, which status names and the harness
	// wakes while epic mode keeps it waiting.
	Owner domain.AgentRole
	// ForPerson says a person's own command asked for the write
	// (runstate.DocumentPublication.ForPerson), which epic mode never refuses.
	ForPerson bool
	// ForChildLinks says the revision only adds links its owner owes to the
	// document's children (runstate.DocumentPublication.ForChildLinks), which
	// epic mode lets through.
	ForChildLinks bool
}

// Path is the way it is about to start, and empty for what is on no path.
func (s Start) Path() Path { return s.path }

type what int

const (
	workItemRun what = iota + 1
	documentRun
	rolePass
	goalReview
	messageReading
	teamBranchUpdate
	joiningJudgment
	wholeEpicCheck
	commentJudgment
	documentCheck
	documentWriting
	operatorConversation
	roleQuestion
)

// Run is a run for a work item: a developer run, a repair, a continuation or any
// other that does not publish a document.
func Run(path Path, item string) Start {
	return Start{path: path, what: workItemRun, items: []string{item}}
}

// DocumentRun is a run that publishes a document, with the work items the
// document answers. A path that repairs or picks up runs may start one too, and
// it is still judged by what it answers. What asks also says which document it
// is (Of), without which a refusal cannot be kept.
func DocumentRun(path Path, answers ...string) Start {
	return Start{path: path, what: documentRun, items: append([]string(nil), answers...)}
}

// OfRun is a work item's start naming the run it is about, so that a refusal of
// it is kept naming that run (RefusedItem.RunID). The update of a change queued
// on GitHub, or waiting for a person's merge, names its run.
func (s Start) OfRun(runID string) Start {
	s.runID = runID
	return s
}

// Of is the start with the document it publishes named.
func (s Start) Of(document Document) Start {
	s.document = document
	return s
}

// Pass is a role's pass that nobody is talking to the role in.
func Pass(path Path, role domain.AgentRole) Start {
	return Start{path: path, what: rolePass, role: role}
}

// OfAgent is a pass of one agent of its role: a program manager instance. Every
// other role's pass names none.
func (s Start) OfAgent(agent string) Start {
	s.agent = agent
	return s
}

// Due says what the pass came due for, so that a refusal of it is counted once
// however often it is asked about: source is what can start it, and due names
// this one time that source did. A pass that says neither is counted every time.
func (s Start) Due(source, due string) Start {
	s.source, s.due = source, due
	return s
}

// GoalReview is the review of unmet goals.
func GoalReview() Start { return Start{path: UnmetGoalReview, what: goalReview} }

// MessageReading is reading outside messages for work: the queries in the
// project's intake configuration, which are the only ones a reader runs.
func MessageReading() Start { return Start{path: MessagesForWork, what: messageReading} }

// UpdateFromTeam is bringing the target branch up to date with the team's branch.
func UpdateFromTeam(target string) Start {
	return Start{path: TeamBranchUpdate, what: teamBranchUpdate, target: target}
}

// JudgmentOfAPiece is judging whether a piece joins one naming of an epic. Nothing
// is kept of a refusal: the piece itself is kept, and status says it is not judged.
func JudgmentOfAPiece(naming epicprogress.Naming) Start {
	return Start{path: JoiningJudgment, what: joiningJudgment, naming: naming}
}

// CheckOfTheEpic is the check of one naming of an epic as a whole. Nothing is
// kept of a refusal: a naming that has ended owes no check, and status already
// names one whose progress cannot be read.
func CheckOfTheEpic(naming epicprogress.Naming) Start {
	return Start{path: WholeEpicCheck, what: wholeEpicCheck, naming: naming}
}

// JudgmentOfAComment is judging whether a change request on a member's pull
// request asks only for what one naming of an epic already asks, before the
// repair that would answer it starts. Nothing is kept of a refusal: the comment
// starts no repair, and is read again by the next check of the pull request.
func JudgmentOfAComment(naming epicprogress.Naming) Start {
	return Start{path: CommentJudgment, what: commentJudgment, naming: naming}
}

// CheckOfADocument is the check of one document against the code it covers:
// the quick check after a landing, the questions about contradictions a landing
// asks, or the daily document pass settling a document due (internal/doccheck).
// Every document is checked whether or not epic mode is on, inside the open
// epics or outside them, so while epic mode is on it always may start
// (docs/designs/documents-in-epic-mode.md, "Checking every document"). It asks
// all the same, so a check is judged by the one decision every start is.
func CheckOfADocument() Start { return Start{path: DocumentCheck, what: documentCheck} }

// DocumentWritingOf is the daily document pass's writing turn on one document
// a check found untrue, judged by whether the document is inside an open epic:
// whether it answers an open epic or a member of one, or covers code a member
// touches, as scope reads them (docs/designs/documents-in-epic-mode.md,
// "Inside and outside"). The items that place it inside are then judged
// against the record of named epics as a document's run is. Nothing is kept of
// a refusal: the document stays listed with what its check found.
func DocumentWritingOf(scope Scope, answers, covers []string) Start {
	inside, _ := scope.Inside(answers, covers)
	return Start{path: DocumentWriting, what: documentWriting, checked: &checkedDocument{read: scope.On, inside: inside}}
}

// checkedDocument is what DocumentWritingOf found of one document: whether the
// open epics were read with epic mode on, and why the document is inside.
type checkedDocument struct {
	read   bool
	inside Inside
}

// OperatorConversation is the operator's own conversation with a role. It is on
// no path, because it always may start.
func OperatorConversation() Start { return Start{what: operatorConversation} }

// RoleQuestion is a question one role asks another inside a turn that was
// allowed to start. The turn was what was decided, so the question is on no path.
func RoleQuestion() Start { return Start{what: roleQuestion} }

// Decide says whether the start may go ahead for the product whose record is
// under the state root.
func Decide(stateRoot string, product domain.ProductID, start Start) Decision {
	return decideWith(stateRoot, product, start, epiccost.Read)
}

// Decider reads the record once and decides every start asked of it against
// that one reading, as Decide would, for a caller asking about many starts at
// once: the stall watchdog's count of the ready queue, which would otherwise
// read the record once for each item. What an epic has spent is read once for
// each epic. A record that cannot be read is an error rather than an answer, so
// such a caller can say it could not count instead of counting everything or
// nothing. Nothing it decides is kept in the record of refused starts.
func Decider(stateRoot string, product domain.ProductID) (func(Start) Decision, error) {
	view, err := read(stateRoot, product)
	if err != nil {
		return nil, err
	}
	type spent struct {
		standing epiccost.Standing
		err      error
	}
	costs := map[string]spent{}
	cost := func(epic epicscope.Epic) (epiccost.Standing, error) {
		key := epic.WorkItemID + "@" + epic.NamedAt.String()
		if known, read := costs[key]; read {
			return known.standing, known.err
		}
		standing, err := epiccost.Read(stateRoot, product, view, epic)
		costs[key] = spent{standing: standing, err: err}
		return standing, err
	}
	return func(start Start) Decision { return decideRead(view, start, cost) }, nil
}

// costReader is what an epic has cost beside its limit (epiccost.Read).
type costReader func(stateRoot string, product domain.ProductID, view epicprogress.View, epic epicscope.Epic) (epiccost.Standing, error)

func decideWith(stateRoot string, product domain.ProductID, start Start, cost costReader) Decision {
	// These may start whatever the record says, so a record that cannot be read
	// does not stop the operator talking to a role about it.
	if start.what == operatorConversation || start.what == roleQuestion {
		return Decision{Answer: May}
	}
	view, err := read(stateRoot, product)
	if err != nil {
		return couldNotTell("%v", err)
	}
	return decideRead(view, start, func(epic epicscope.Epic) (epiccost.Standing, error) {
		return cost(stateRoot, product, view, epic)
	})
}

// decideRead is the answer a reading of the record gives, with an epic's budget
// asked of a new start that everything else allows.
func decideRead(view epicprogress.View, start Start, cost func(epicscope.Epic) (epiccost.Standing, error)) Decision {
	if start.what == operatorConversation || start.what == roleQuestion {
		return Decision{Answer: May}
	}
	decision := decide(view, start)
	if decision.MayStart() && view.Record.On() && start.what == workItemRun && newStarts[start.path] {
		return byBudget(view, start.items[0], cost)
	}
	return decision
}

// newStarts is each path that starts an item's work afresh. An epic's budget
// refuses only these: a run already under way finishes its repairs, its review
// and its landing whatever the epic has spent.
var newStarts = map[Path]bool{ReadyWork: true, NamedRun: true, HoldTest: true, DecidedRerun: true, DecidedStart: true}

// byBudget is the answer for a new start that everything else allows: refused
// where the epic holding the item has spent its limit.
func byBudget(view epicprogress.View, item string, cost func(epicscope.Epic) (epiccost.Standing, error)) Decision {
	holders := view.Holders(item)
	if len(holders) != 1 || holders[0].Budget == nil {
		return Decision{Answer: May}
	}
	epic := holders[0]
	standing, err := cost(epic)
	if err != nil {
		decision := couldNotTell("what epic %s has spent, beside its budget, could not be read (%v)", epic.WorkItemID, err)
		decision.Clears = "the run records can be read again"
		return decision
	}
	if !standing.Refuses() {
		return Decision{Answer: May}
	}
	decision := mayNot("epic %s has %s, so nothing new starts in it", epic.WorkItemID, standing.Why())
	decision.ByBudget = true
	decision.Clears = fmt.Sprintf("the operator raises its limit with `yoyo epic budget %s <dollars>`", epic.WorkItemID)
	return decision
}

// read reads what a decision rests on: the record of named epics and, while epic
// mode is on, what is kept of each epic's progress.
func read(stateRoot string, product domain.ProductID) (epicprogress.View, error) {
	record, err := epicscope.Read(stateRoot, product)
	return ViewOf(record, err, func() (epicprogress.View, error) { return epicprogress.Read(stateRoot, product, record) })
}

// ViewOf is what a decision rests on, from a reading of the record of named
// epics the caller already made and, while epic mode is on, its progress,
// which progress reads only then. It is read's answer, for a caller that
// reads the records once and asks many decisions of them (DecideOn).
func ViewOf(record epicscope.Record, recordErr error, progress func() (epicprogress.View, error)) (epicprogress.View, error) {
	if recordErr != nil {
		return epicprogress.View{}, fmt.Errorf("the record of the epics the operator named could not be read (%v)", recordErr)
	}
	if !record.On() {
		return epicprogress.View{Record: record}, nil
	}
	view, err := progress()
	if err != nil {
		return epicprogress.View{}, fmt.Errorf("what is kept of the named epics' progress could not be read (%v)", err)
	}
	return view, nil
}

// DecideOn is Decide's answer over a reading ViewOf made, with what an epic
// has spent read by cost, for a caller that asks many decisions of one reading
// of the records: the read model's status reading, which asks one for every
// entry on its Blocked list. Nothing it decides is kept in the record of
// refused starts.
func DecideOn(view epicprogress.View, readErr error, start Start, cost func(epicscope.Epic) (epiccost.Standing, error)) Decision {
	if start.what == operatorConversation || start.what == roleQuestion {
		return Decision{Answer: May}
	}
	if readErr != nil {
		return couldNotTell("%v", readErr)
	}
	return decideRead(view, start, cost)
}

// decide is the answer the files that were read give.
func decide(view epicprogress.View, start Start) Decision {
	if !view.Record.On() {
		return Decision{Answer: May}
	}
	if problem := start.problem(); problem != "" {
		return couldNotTell("%s", problem)
	}
	switch start.what {
	case workItemRun:
		return decideRun(view, start.items[0])
	case documentRun:
		// A person's own command is never refused by epic mode
		// (docs/designs/design-document-upkeep.md, section 7).
		// Nor is a revision that only adds the links to its children its owner
		// was asked for (docs/designs/missing-child-links-reach-their-owner.md,
		// decision 4).
		if start.document.ForPerson || start.document.ForChildLinks {
			return Decision{Answer: May}
		}
		// The operator's answer to let this one write land lifts epic mode's
		// hold for it alone (epicscope.Record.LetsLand).
		if view.Record.LetsLand(epicscope.DocumentWrite{DocumentID: start.document.ID, WriteID: start.document.WriteID}) {
			return Decision{Answer: May}
		}
		return decideDocument(view, start.items)
	case rolePass:
		return decidePass(view, start.path, start.role)
	case goalReview:
		return mayNot("the review of unmet goals does not start while the factory works only on the epics the operator named")
	case messageReading:
		// Rule 10: a query in the project's intake configuration is the
		// operator's own act authorizing its reading, which goes on whether or
		// not an epic is open. What a message admits is in no epic, so rule 5
		// still refuses every run of it until he adds it
		// (docs/designs/epic-mode-design.md, section 2, "Reading a query the
		// operator configured"). A record that cannot be read was refused above.
		return Decision{Answer: May}
	case documentCheck:
		return Decision{Answer: May}
	case documentWriting:
		return decideDocumentWriting(view, start.checked)
	case teamBranchUpdate:
		if openEpic(view, func(string) bool { return true }) {
			return Decision{Answer: May}
		}
		return noEpic(view)
	case joiningJudgment, wholeEpicCheck, commentJudgment:
		return decideJudgment(view, start.naming)
	default:
		return couldNotTell("nothing says what is about to start")
	}
}

// problem is why a start cannot be judged: it says nothing, or the path it
// names is not on the closed list or does not start what it says.
func (s Start) problem() string {
	if s.what == 0 {
		return "nothing says what is about to start"
	}
	starts := s.path.starts()
	if starts == 0 {
		return fmt.Sprintf("%q is not one of the known ways work starts", s.path)
	}
	var fits bool
	switch s.what {
	case workItemRun:
		fits = starts == startsRun
	case documentRun:
		fits = starts == startsDocument || starts == startsRun
	case rolePass:
		fits = starts == startsPass
	case goalReview:
		fits = starts == startsGoalReview
	case messageReading:
		fits = starts == startsMessageReading
	case teamBranchUpdate:
		fits = starts == startsTeamBranchUpdate
	case joiningJudgment:
		fits = starts == startsJoiningJudgment
	case wholeEpicCheck:
		fits = starts == startsWholeEpicCheck
	case commentJudgment:
		fits = starts == startsCommentJudgment
	case documentCheck:
		fits = starts == startsDocumentCheck
	case documentWriting:
		fits = starts == startsDocumentWriting
	}
	if !fits {
		return fmt.Sprintf("what is about to start is not something %q starts", s.path)
	}
	if s.what == teamBranchUpdate && s.target == "" {
		return "nothing says which branch is about to be brought up to date"
	}
	if s.what == joiningJudgment && (!beads.ValidIssueID(s.naming.WorkItemID) || s.naming.NamedAt.IsZero()) {
		return "nothing says which naming of an epic the piece would join"
	}
	if s.what == wholeEpicCheck && (!beads.ValidIssueID(s.naming.WorkItemID) || s.naming.NamedAt.IsZero()) {
		return "nothing says which naming of an epic is to be checked"
	}
	if s.what == commentJudgment && (!beads.ValidIssueID(s.naming.WorkItemID) || s.naming.NamedAt.IsZero()) {
		return "nothing says which naming of an epic the review comment is judged against"
	}
	if s.what == workItemRun && !beads.ValidIssueID(s.items[0]) {
		return fmt.Sprintf("the run is for %q, which is not a work item identifier", s.items[0])
	}
	return ""
}

// decideJudgment lets a piece or a review comment be judged, or an epic be
// checked whole, only for a
// naming that has not ended and whose progress can be read.
func decideJudgment(view epicprogress.View, naming epicprogress.Naming) Decision {
	for _, epic := range view.Record.OpenEpics() {
		open := epicprogress.Of(epic)
		if open.WorkItemID != naming.WorkItemID || !open.NamedAt.Equal(naming.NamedAt) {
			continue
		}
		if why := view.Unreadable(open); why != "" {
			return progressUnreadable(open.WorkItemID, why)
		}
		return Decision{Answer: May}
	}
	return mayNot("that naming of epic %s has ended, or was never made", naming.WorkItemID)
}

func decideRun(view epicprogress.View, item string) Decision {
	record := view.Record
	if decision, held := inEpics(view, item); held {
		return decision
	}
	decision := mayNot("%s is not in an open epic the operator named", item)
	if epic, decided, left := view.LeftOutOf(item); left {
		decision.Why += fmt.Sprintf("; whether it is in epic %s was %s: %s", epic, decided.Says(), decided.Why)
	}
	decision.Outside = true
	for _, epic := range record.Epics {
		if epic.Open() {
			decision.Open = append(decision.Open, epic.WorkItemID)
		}
	}
	return decision
}

// inEpics is the answer for an item that is in an open epic, and false for one
// that is in none.
func inEpics(view epicprogress.View, item string) (Decision, bool) {
	switch holders := view.Holders(item); len(holders) {
	case 0:
		return Decision{}, false
	case 1:
		if why := view.Unreadable(epicprogress.Of(holders[0])); why != "" {
			return progressUnreadable(holders[0].WorkItemID, why), true
		}
		return Decision{Answer: May}, true
	default:
		var ids, ends []string
		for _, epic := range holders {
			ids = append(ids, epic.WorkItemID)
			ends = append(ends, "`yoyo epic end "+epic.WorkItemID+"`")
		}
		decision := mayNot("%s is in more than one open epic (%s), and may be in one only", item, strings.Join(ids, " and "))
		decision.Clears = "the operator ends all but one of those epics: " + strings.Join(ends, " or ") +
			", or takes it out of all but one with `yoyo epic remove`"
		return decision, true
	}
}

// progressUnreadable is a start in an epic whose own progress cannot be read. Other open
// epics carry on.
func progressUnreadable(epic, why string) Decision {
	decision := couldNotTell("the progress of epic %s cannot be read: %s", epic, why)
	decision.Clears = fmt.Sprintf("the operator runs `yoyo epic end %s` and then `yoyo epic start %s`, which begins it again", epic, epic)
	return decision
}

// noEpic is why nothing starts for the whole of the named epics: each has ended,
// or the ones that have not cannot be read.
func noEpic(view epicprogress.View) Decision {
	for _, epic := range view.Record.OpenEpics() {
		if why := view.Unreadable(epicprogress.Of(epic)); why != "" {
			return progressUnreadable(epic.WorkItemID, why)
		}
	}
	return mayNot("every epic the operator named has ended")
}

func decideDocument(view epicprogress.View, answers []string) Decision {
	var refused *Decision
	for _, item := range answers {
		decision, held := inEpics(view, item)
		if held && decision.MayStart() || openEpic(view, func(epic string) bool { return epic == item }) {
			return Decision{Answer: May}
		}
		for _, epic := range view.Record.OpenEpics() {
			if why := view.Unreadable(epicprogress.Of(epic)); why != "" && epic.WorkItemID == item {
				decision, held = progressUnreadable(item, why), true
			}
		}
		if held && refused == nil {
			refused = &decision
		}
	}
	if refused != nil {
		return *refused
	}
	if len(answers) == 0 {
		return mayNot("the document answers no work item, so it waits until epic mode is turned off or it is written again naming a member of an open epic")
	}
	return mayNot("the document answers no open epic the operator named and no work item in one")
}

// decideDocumentWriting lets a writing turn on a document start while epic
// mode is on only when the document is inside an open epic, and then as a run
// publishing it would be judged, by the items that place it inside.
func decideDocumentWriting(view epicprogress.View, checked *checkedDocument) Decision {
	switch {
	case checked == nil:
		return mayNot("while the factory works only on the epics the operator named, a document is rewritten only once it is judged inside one of them, and this turn named no document")
	case !checked.read:
		return couldNotTell("the open epics the document is judged against were not read with epic mode on, so it is not rewritten and stays listed with what its check found")
	case !checked.inside.Holds():
		return mayNot("the document answers no open epic or member of one and covers no code such a member touches, so it is not rewritten while the factory works only on the epics the operator named; it stays listed with what its check found")
	}
	return decideDocument(view, append(slices.Clone(checked.inside.Answered), checked.inside.Covered...))
}

// decidePass lets a pass of the three roles start while an epic is open, and then
// only one an event or a request started: while epic mode is on the
// clock starts none (docs/designs/epic-mode-design.md, section 9, "When each
// role runs"; internal/epicwake paces the passes events start).
func decidePass(view epicprogress.View, path Path, role domain.AgentRole) Decision {
	switch role {
	case domain.RoleProductManager, domain.RoleDevelopmentManager, domain.RoleArchitect:
		if !openEpic(view, func(string) bool { return true }) {
			return noEpic(view)
		}
		if path == NeedsDesignPass {
			// A member held for design wakes the architect as an event of its epic,
			// so her pass over the label, a new one's and the daily one, starts
			// nothing more while epic mode is on.
			decision := mayNot("the architect's pass over the items labelled needs-design does not start while the factory works only on the epics the operator named; a member of an open epic held for design wakes her as an event of that epic")
			decision.Clears = "a member of an open epic held for design wakes her, or the operator runs `yoyo epic off`"
			return decision
		}
		if path == RecurringPass {
			decision := mayNot("a role's pass is not started by the clock while the factory works only on the epics the operator named; an event of an open epic that the role owes something for starts it")
			decision.Clears = "an event of an open epic owes the role a step, or the operator runs `yoyo epic off`"
			return decision
		}
		return Decision{Answer: May}
	case domain.RoleProgramManager:
		return mayNot("a program manager's pass does not start while the factory works only on the epics the operator named")
	default:
		return couldNotTell("no rule covers a pass of the role %q", role)
	}
}

// openEpic looks at every entry because an epic that ended may have another. One
// whose progress cannot be read lets nothing start.
func openEpic(view epicprogress.View, matches func(epic string) bool) bool {
	for _, epic := range view.Record.OpenEpics() {
		if view.Unreadable(epicprogress.Of(epic)) == "" && matches(epic.WorkItemID) {
			return true
		}
	}
	return false
}

func mayNot(format string, args ...any) Decision {
	return Decision{Answer: MayNot, Why: fmt.Sprintf(format, args...)}
}

func couldNotTell(format string, args ...any) Decision {
	return Decision{Answer: CouldNotTell, Why: fmt.Sprintf(format, args...)}
}
