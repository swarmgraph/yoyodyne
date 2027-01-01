package readmodel

// Where each epic the operator named stands, worked out from the records at each
// reading: docs/designs/epic-mode-design.md, section 4 (piece 8).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/directive"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epiccost"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/exchange"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// EpicState is where an epic stands. It is empty where it could not be worked
// out.
type EpicState string

const (
	EpicCancelled       EpicState = "cancelled"
	EpicIntegrated      EpicState = "delivered-integrated"
	EpicHandedOver      EpicState = "delivered-handed-over"
	EpicWorking         EpicState = "working"
	EpicOutOfBudget     EpicState = "out-of-budget"
	EpicWaitsOnOperator EpicState = "waiting-on-the-operator"
	EpicBlockedOutside  EpicState = "blocked-outside-the-factory"
)

// The states of an epic nobody has named, which only a document's page shows
// (documentepics.go).
const (
	EpicNotStarted EpicState = "not-started"
	EpicStarted    EpicState = "started"
	EpicClosed     EpicState = "closed"
)

// EpicStates is every state an epic can stand in, which the dashboard's table of
// words is held to.
func EpicStates() []EpicState {
	return []EpicState{EpicCancelled, EpicIntegrated, EpicHandedOver, EpicWorking, EpicOutOfBudget, EpicWaitsOnOperator, EpicBlockedOutside, EpicNotStarted, EpicStarted, EpicClosed}
}

var epicStateSays = map[EpicState]string{
	EpicCancelled:       "Cancelled: you ended it before it was delivered",
	EpicIntegrated:      "Delivered, integrated: every member's change is on the target branch",
	EpicHandedOver:      "Delivered, handed over: every change is approved, and at least one pull request is not merged",
	EpicWorking:         "Working",
	EpicOutOfBudget:     "Out of budget",
	EpicWaitsOnOperator: "Waiting on the operator",
	EpicBlockedOutside:  "Blocked outside the factory",
}

// EpicWait is one thing a member, or the whole epic where no member is named,
// waits for, and who moves it.
type EpicWait struct {
	WorkItemID string `json:"work_item_id,omitempty"`
	Owner      Mover  `json:"owner"`
	Says       string `json:"says"`
	// WaitingOn is who moves it in the words status heads its line with, such
	// as "Waiting on the development manager", which the dashboard's epic card
	// heads each group of waits with (OpenEpic.forTheCard).
	WaitingOn string `json:"waiting_on,omitempty"`
	// CheckOwed is the check of the whole epic owed and not begun, and
	// CheckUnderway one begun and not finished. The harness makes both.
	CheckOwed     bool `json:"check_owed,omitempty"`
	CheckUnderway bool `json:"check_underway,omitempty"`
	// NotTaken is set where the role owing the step was woken for it until its
	// passes ran out, and no pass starts for it again (epicstepnottaken.go).
	NotTaken *EpicStepNotTaken `json:"not_taken,omitempty"`
	// AskedOfOperator is set where the role owing the step answered it by asking
	// the operator to run an epic add or remove, which makes the wait his
	// (epicaskedofoperator.go).
	AskedOfOperator *EpicAskedOfOperator `json:"asked_of_operator,omitempty"`
	// step is what is owed, where two records can ask for the same one: a question
	// and a hold of the same step are one wait.
	step string
	// link marks a wait that is only a blocking link to other work, which is
	// what the parked hold reads through (epicparked.go).
	link bool
	// report is the report the step waits on the owning role's answer to, where
	// it waits on one, and titled each item its words name with its title, as
	// "TITLE (ID)". The event the step is gives the report, so the pass it wakes
	// is handed it whole, and shortens those titles first where its words are
	// too long (EpicWakeEvents).
	report string
	titled []titledItem
}

// titledItem is an item a wait's words name as "TITLE (ID)".
type titledItem struct{ id, title string }

// titledName is name, "TITLE (ID)", recorded in titled so the title can be
// shortened later without touching the identifier.
func (s *epicStandings) titledName(id string, titled *[]titledItem) string {
	title := s.title(id, "")
	*titled = append(*titled, titledItem{id: id, title: title})
	return title + " (" + id + ")"
}

// CheckDue reports an epic whose check of the whole epic the harness owes: one
// not begun, or one begun and not finished, which it looks up before going on.
func (s EpicStanding) CheckDue() bool {
	return slices.ContainsFunc(s.Waits, func(wait EpicWait) bool { return wait.CheckOwed || wait.CheckUnderway })
}

// outside is a wait that no role, the harness or the operator ends.
func (w EpicWait) outside() bool {
	return slices.Contains([]Mover{MoverForge, MoverProvider, MoverNobody}, w.Owner)
}

// EpicStanding is the one state of an epic and what it waits for.
type EpicStanding struct {
	State   EpicState  `json:"state,omitempty"`
	Waits   []EpicWait `json:"waits,omitempty"`
	Problem string     `json:"state_problem,omitempty"`
	// Budget is why the next start is refused by the epic's budget, where it is.
	Budget string `json:"budget,omitempty"`
	// HeldByBudget is each ready member the epic's budget refuses to start,
	// with why, whatever the epic's state, so a free slot over them is said as
	// the operator's limit rather than a stall (emptyslotsepics.go).
	HeldByBudget *EpicBudgetHold `json:"held_by_budget,omitempty"`
	// DeliveredBefore is a delivery that no longer counts, because the epic opened
	// again afterwards.
	DeliveredBefore *time.Time `json:"delivered_before,omitempty"`
	// Cost is what this naming of the epic has cost beside its limit, and
	// CostProblem why that could not be read.
	Cost        *epiccost.Standing `json:"cost,omitempty"`
	CostProblem string             `json:"cost_problem,omitempty"`
	// epic is the epic's identifier, which the cost line names its command with.
	epic string
	// TakenOut is each item the operator took out of the epic, with the
	// operator's words. Status shows it beside a delivery only; the dashboard's
	// epic card lists it in the epic's history for an open epic too.
	TakenOut []EpicTakenOut `json:"taken_out,omitempty"`
	// Feedback is each comment left on a member's merged pull request once the
	// epic was delivered, and the item it became, shown beside the epic while that
	// item is open and outside it, also once the epic opened again for another
	// reason. It starts nothing; the Lead Product
	// Manager asks the operator whether to add it.
	Feedback []EpicFeedback `json:"feedback,omitempty"`
	// Joined is each item that joined without the operator, by any of the five
	// acts (epicjoined.go), and JoinedMay how many may (epicprogress.MayJoin),
	// carried where any has. Findings is each finding or build piece admitted
	// naming the epic that did not join, which he was asked about.
	Joined []EpicJoined `json:"joined,omitempty"`
	// LeftOut is each piece a role decided is out that never joined.
	LeftOut   []EpicJoined          `json:"left_out,omitempty"`
	JoinedMay int                   `json:"joined_may,omitempty"`
	Findings  []EpicFindingQuestion `json:"findings,omitempty"`
	// Landed is each closed member counted done because a commit recorded for
	// one of its runs is on its target branch, or because a document answering
	// it landed (epicdocuments.go), naming that commit, so a member whose change
	// no run of it landed itself is seen to be done and why.
	Landed []EpicLandedCommit `json:"landed_by_commit,omitempty"`
	// ParkedHold is the parked items that alone hold every unfinished member,
	// where they do (epicparked.go).
	ParkedHold *EpicParkedHold `json:"parked_hold,omitempty"`
}

// EpicBudgetHold is the ready members an epic's budget refuses to start, and
// why the budget refuses them.
type EpicBudgetHold struct {
	Why     string   `json:"why"`
	Members []string `json:"members"`
}

// EpicLandedCommit is the commit on its target branch that counted a closed
// member done, and the run it was recorded for. For a ruling or design member
// it is the commit its document landed as: Document names the document, and
// RunID the run that published it, or Conversation the conversation that
// recorded it landed with no run of its own. Revision is set where the write
// that counted did not create the document, which counts only for a member a
// role's conversation carries (epicdocuments.go).
type EpicLandedCommit struct {
	WorkItemID   string `json:"work_item_id"`
	RunID        string `json:"run_id,omitempty"`
	Commit       string `json:"commit"`
	Branch       string `json:"branch,omitempty"`
	Document     string `json:"document,omitempty"`
	Conversation string `json:"conversation,omitempty"`
	Revision     bool   `json:"revision,omitempty"`
	// DeliveredBy is the item a tie names as having delivered the member, where
	// the member is counted done by that tie: the commit, run and document are
	// then that item's own landed change (epictie.go).
	DeliveredBy string `json:"delivered_by,omitempty"`
	// NoFile is set for a member counted done because its close recorded that its
	// work changes no file (epicnofile.go); there is then no commit.
	NoFile *EpicNoFileWork `json:"no_file,omitempty"`
	// Says is the line status prints for it (Line), which the dashboard's epic
	// card lists in the epic's history.
	Says string `json:"says,omitempty"`
	// name is the member as status names it.
	name string
}

// Line is the status line for it.
func (l EpicLandedCommit) Line() string {
	name := l.name
	if name == "" {
		name = l.WorkItemID
	}
	if l.NoFile != nil {
		return l.NoFile.line(name)
	}
	if l.DeliveredBy != "" {
		return l.deliveredLine(name)
	}
	if l.Document == "" {
		return fmt.Sprintf("%s is done: commit %s, recorded for its run %s, is on %s", name, l.Commit, l.RunID, l.Branch)
	}
	where := "landed"
	if l.Branch != "" {
		where += " on " + l.Branch
	}
	by := fmt.Sprintf("published by run %s", l.RunID)
	if l.RunID == "" {
		by = fmt.Sprintf("as conversation %s recorded it", l.Conversation)
	}
	what := "its document"
	if l.Revision {
		what = "its revision of document"
	}
	return fmt.Sprintf("%s is done: %s %s %s as commit %s, %s", name, what, l.Document, where, shortCommit(l.Commit), by)
}

// EpicFeedback is one comment left after delivery and the item it became, which
// is empty until the harness has filed it.
type EpicFeedback struct {
	Comment     string `json:"comment"`
	Member      string `json:"member"`
	PullRequest int    `json:"pull_request"`
	Says        string `json:"says"`
	WorkItemID  string `json:"work_item_id,omitempty"`
	// Said is what status prints for it after "Feedback " (EpicFeedback.Line),
	// which the dashboard's epic card lists in the epic's history.
	Said string `json:"said,omitempty"`
}

// feedbackAfterDelivery is each comment the naming read once the epic was
// delivered whose item is not closed and has not been put in the epic.
func feedbackAfterDelivery(epic epicscope.Epic, entry epicprogress.Entry, items map[string]beads.WorkItem) []EpicFeedback {
	var feedback []EpicFeedback
	for _, comment := range entry.Comments {
		later := comment.Later
		if later == nil || later.Item != "" && (epic.Has(later.Item) || entry.Has(later.Item) || items[later.Item].Status == "closed") {
			continue
		}
		feedback = append(feedback, EpicFeedback{Comment: comment.ID, Member: comment.Member, PullRequest: comment.PullRequest, Says: later.Says, WorkItemID: later.Item})
	}
	return feedback
}

// EpicFeedbackWaiting is each comment left after delivery, in every naming the
// operator has not ended, whose item is not closed and is not in its epic, as the
// lines the Lead Product Manager's turns are shown. items is what is known of the
// items filed; one not in it is shown.
func EpicFeedbackWaiting(record epicscope.Record, view epicprogress.View, items map[string]beads.WorkItem) []string {
	var lines []string
	for _, epic := range record.OpenEpics() {
		entry, _ := view.Entry(epicprogress.Of(epic))
		for _, feedback := range feedbackAfterDelivery(epic, entry, items) {
			lines = append(lines, fmt.Sprintf("Epic %s: feedback %s", epic.WorkItemID, feedback.Line(epic.WorkItemID)))
		}
	}
	return lines
}

// Line is what status and the Lead Product Manager's turns show for it.
func (f EpicFeedback) Line(epic string) string {
	said := fmt.Sprintf("after delivery, on merged pull request #%d of %s (comment %s): %s", f.PullRequest, f.Member, f.Comment, singleLine(f.Says, maxEpicReasonBytes))
	if f.WorkItemID == "" {
		return said + "; the harness files it as an item that starts nothing"
	}
	return fmt.Sprintf("%s; it is %s, which starts nothing: the Lead Product Manager asks you whether to add it with `yoyo epic add %s %s`, which opens the epic again", said, f.WorkItemID, epic, f.WorkItemID)
}

// EpicTakenOut is one item the operator took out and has not put back.
type EpicTakenOut struct {
	WorkItemID string    `json:"work_item_id"`
	At         time.Time `json:"at"`
	Words      string    `json:"words"`
	// Title is the item's title, as the epic card names it.
	Title string `json:"title,omitempty"`
}

// takenOut is each item the operator took out of the epic and has not put back,
// with the last removal's words.
func takenOut(epic epicscope.Epic) []EpicTakenOut {
	var out []EpicTakenOut
	for _, removal := range slices.Backward(epic.Removed) {
		if epic.TakenOut(removal.WorkItemID) && !slices.ContainsFunc(out, func(kept EpicTakenOut) bool { return kept.WorkItemID == removal.WorkItemID }) {
			out = append(out, EpicTakenOut{WorkItemID: removal.WorkItemID, At: removal.RemovedAt, Words: removal.Words})
		}
	}
	slices.Reverse(out)
	return out
}

func (s EpicStanding) delivered() bool {
	return s.State == EpicIntegrated || s.State == EpicHandedOver
}

// Delivered reports an epic delivered, integrated or handed over, as status
// shows it. Feedback on a member's merged pull request is read against it.
func (s EpicStanding) Delivered() bool { return s.delivered() }

// EndedEpic is an epic the operator ended.
type EndedEpic struct {
	WorkItemID string `json:"work_item_id"`
	Title      string `json:"title"`
	EpicStanding
	// counted is its members as an open epic's are counted, which the page of a
	// document it built shows (documentepics.go).
	counted OpenEpic
}

func (s EpicStanding) render() string {
	var rendered strings.Builder
	if s.State == "" {
		fmt.Fprintf(&rendered, "%swhere it stands could not be worked out: %s\n", partialRead, s.Problem)
	} else {
		fmt.Fprintf(&rendered, "    %s", epicStateSays[s.State])
		if s.Budget != "" {
			fmt.Fprintf(&rendered, "; the next start is refused by its budget: %s", s.Budget)
		}
		rendered.WriteString("\n")
	}
	if s.DeliveredBefore != nil {
		fmt.Fprintf(&rendered, "    It was delivered at %s and opened again since.\n", localMoment(*s.DeliveredBefore))
	}
	if s.delivered() {
		for _, out := range s.TakenOut {
			fmt.Fprintf(&rendered, "    Delivered without %s, which you took out at %s: %s\n", out.WorkItemID, localMoment(out.At), out.Words)
		}
	}
	for _, feedback := range s.Feedback {
		fmt.Fprintf(&rendered, "    Feedback %s\n", feedback.Line(s.epic))
	}
	for _, landed := range s.Landed {
		fmt.Fprintf(&rendered, "    %s\n", landed.Line())
	}
	s.renderJoined(&rendered)
	switch {
	case s.Cost != nil:
		fmt.Fprintf(&rendered, "    %s\n", s.Cost.Says(s.epic))
	case s.CostProblem != "":
		fmt.Fprintf(&rendered, "%swhat it has cost could not be read: %s\n", partialRead, s.CostProblem)
	}
	for _, wait := range s.Waits {
		if wait.Owner == MoverNobody {
			fmt.Fprintf(&rendered, "    %s\n", wait.Says)
		} else {
			fmt.Fprintf(&rendered, "    %s: %s\n", wait.Owner.WaitingOn(), wait.Says)
		}
	}
	return rendered.String()
}

// EpicBudgets is the epic's budget refusing its next start, as why, and empty
// where it does not. It is an optional capability of EpicRecords, which a test
// gives in place of EpicCosts.
type EpicBudgets interface {
	RefusesStart(naming epicprogress.Naming) (string, error)
}

// EpicCosts is what a naming of an epic has cost beside its limit. It is an
// optional capability of EpicRecords, satisfied by the records the harness
// wires; the budget's refusal of a start is then read from it.
type EpicCosts interface {
	Cost(view epicprogress.View, epic epicscope.Epic) (epiccost.Standing, error)
}

// TargetContents is the repository asked whether a commit is in a local branch's
// history. It is an optional capability of Remains, satisfied by
// *gitworktree.Manager, and reads that repository only. A reading without it
// counts a member landed only where the harness itself recorded the landing.
type TargetContents interface {
	ContainsCommit(ctx context.Context, commit, branch string) (bool, error)
}

// epicStandings is what the states are worked out from.
type epicStandings struct {
	epicFacts
	ctx context.Context
	// heldRevisions is each document revision held for the development
	// manager's decision, which a member it answers waits on.
	heldRevisions []DocumentReturnsWait
	// contents is asked whether a commit recorded for a member is on its target
	// branch, and carried is each answer, by branch and commit.
	contents TargetContents
	carried  map[[2]string]bool
	// onBranch is each closed item counted done by a commit recorded for one of
	// its runs being on its target branch, with that commit.
	onBranch map[string]EpicLandedCommit
	// onBranchAt is the same for an ended epic's members, as they stood when
	// the operator ended it; ended fills it afresh for each epic.
	onBranchAt map[string]EpicLandedCommit
	runs       itemRuns
	recorded   map[string][]runstate.State
	groups     map[string]WaitGroup
	held       map[string]Refused
	capacity   map[string]bool
	// paused is each member's run in flight that holds no developer slot: one
	// paused on work its item waits on, one waiting on GitHub's checks, or one
	// waiting for GitHub to be reachable again.
	paused    map[string]RunningRun
	needs     []Attention
	exchanges []exchange.Exchange
	// prefixes are the tracker's id prefixes, which is how the work items a
	// question between roles names are found in it (trackerPrefixes).
	prefixes   []string
	directives []directive.Directive
	budgets    EpicBudgets
	costs      EpicCosts
	unfinished map[string]struct{}
	problem    string
	// conversations is read for the questions put to the operator, and asked is
	// what was read.
	conversations Conversations
	asked         []operatorQuestion
	askedRead     bool
	// needsProblem is why a question may be missing from needs, so that an epic is
	// not shown as delivered.
	needsProblem string
	// steps is what the steps read from records of their own are worked out
	// from (epicsteps.go).
	steps stepRecords
	// landings is each document the conversations recorded as landed with no
	// run, read once and only when a member needs it (epicdocuments.go).
	landings     []documentLanding
	landingsRead bool
	// firsts is asked which commit first brought a document to its branch, so
	// that only a document's first landing finishes a member (epicdocuments.go).
	firsts DocumentFirstLandings
	// reports is the pile, askingOperator the reports that ask the operator for an epic
	// add or remove, read once and only where a wait needs them, and answered
	// the key of each step event a role answered by asking the operator for a
	// command (epicaskedofoperator.go).
	reports        Reports
	askingOperator askedReports
	answered       map[string]bool
}

func newEpicStandings(ctx context.Context, facts epicFacts, sources Sources, standing Standing, needs []Attention, needsProblem, problem string, progressErr error) *epicStandings {
	s := &epicStandings{epicFacts: facts, needs: needs, needsProblem: needsProblem, conversations: epicConversationsOf(sources), problem: problem, recorded: map[string][]runstate.State{}, groups: map[string]WaitGroup{},
		held: map[string]Refused{}, capacity: map[string]bool{}, paused: map[string]RunningRun{}, unfinished: map[string]struct{}{}}
	s.ctx, s.carried, s.onBranch, s.onBranchAt = ctx, map[[2]string]bool{}, map[string]EpicLandedCommit{}, map[string]EpicLandedCommit{}
	s.contents, _ = sources.Remains.(TargetContents)
	s.firsts, _ = sources.Remains.(DocumentFirstLandings)
	s.runs, _ = sources.Runs.(itemRuns)
	s.budgets, _ = sources.Epics.(EpicBudgets)
	s.costs, _ = sources.Epics.(EpicCosts)
	s.reports, s.answered = sources.Reports, map[string]bool{}
	s.prefixes = slices.Clone(sources.TrackerPrefixes)
	s.steps = readStepRecords(sources)
	if s.steps.problem != "" {
		s.problem = joinProblems(s.problem, s.steps.problem)
	}
	for _, err := range []error{progressErr, s.readExchanges(sources), s.readDirectives(sources)} {
		if err != nil {
			s.problem = joinProblems(s.problem, singleLine(err.Error(), maxEpicReasonBytes))
		}
	}
	for id := range facts.items {
		if !facts.done(id) {
			s.unfinished[id] = struct{}{}
		}
	}
	for _, group := range standing.NotStartableGroups {
		for _, item := range group.Items {
			s.groups[item.WorkItemID] = group
		}
	}
	for _, refused := range slices.Concat(standing.AlsoHeld, standing.NotStartable) {
		if refused.Kind == backlog.HeldForAPerson {
			s.held[refused.WorkItemID] = refused
		}
	}
	for _, run := range standing.CapacityBlocked.Runs {
		s.capacity[run.WorkItemID] = s.capacity[run.WorkItemID] || run.State == CapacityStateWaiting
	}
	for _, run := range standing.PausedRuns {
		s.paused[run.WorkItemID] = run
	}
	s.heldRevisions = standing.DocumentsHeld
	return s
}

// heldRevisionStep opens the step of a member that waits on a revision held for
// the development manager, followed by the revision's reference, so the wait is
// one step whatever its words, and the event of the same revision is not owed a
// second time (heldForDevelopmentManagerEvents).
const heldRevisionStep = "held-revision:"

// heldRevisionWait is the development manager's step on a member that is not
// moving, where a revision held for her decision answers it: its design or
// ruling cannot go on until she releases the revision for one reviewed run or
// declines it, whichever role's conversation carries the member. It is worded
// as her list of held revisions words it, and moves up from her as any of her
// steps does. The revision held longest is named.
func (s *epicStandings) heldRevisionWait(id string) (EpicWait, bool) {
	for _, held := range s.heldRevisions {
		if slices.Contains(held.Answers, id) {
			return s.wait(id, MoverDevelopmentManager, heldRevisionStep+held.Reference,
				"waits on the %s's decision about %s: %s", domain.RoleDevelopmentManager.Title(), held.Says(), held.Next()), true
		}
	}
	return EpicWait{}, false
}

// writtenDocumentStep opens the step of a member whose design or ruling is
// written and waits only on a person, followed by the document's entry, so the
// wait is one step whatever its words.
const writtenDocumentStep = "written-document:"

// writtenDocumentWait is the step on a member that is not moving where a
// document answering it is written and waits only on a person: for the
// operator's approval, or for him to put it in a repository the harness cannot
// reach. No pass of the role that wrote it can move it, so the wait is
// whoever acts next on the document's entry (ownership.Answer.ActsNext), which
// is the operator both where he decides it and where a role's decision needs
// his hand. The document waiting longest is named, as the line lists them.
func (s *epicStandings) writtenDocumentWait(id string) (EpicWait, bool) {
	for _, entry := range s.needs {
		d := entry.DocumentApproval
		if entry.Kind != AttentionDocumentApproval || d == nil || !d.WaitsOnAPerson() || !slices.Contains(d.Answers, id) {
			continue
		}
		name := d.WriteID + ", " + d.what()
		if d.Placement != nil {
			return s.wait(id, entry.Ownership.ActsNext(), writtenDocumentStep+entry.ID,
				"has its design or ruling finished: %s, which waits for a person to put it at %s in %s", name, d.Placement.Path, d.Placement.Repository), true
		}
		return s.wait(id, entry.Ownership.ActsNext(), writtenDocumentStep+entry.ID,
			"has its design or ruling written: %s, which waits only for the operator's approval in conversation %s", name, d.ConversationID), true
	}
	return EpicWait{}, false
}

func (s *epicStandings) readExchanges(sources Sources) error {
	if sources.Exchanges == nil {
		return nil
	}
	listed, err := sources.Exchanges.List()
	if err != nil {
		return fmt.Errorf("the questions between roles could not be read: %w", err)
	}
	s.exchanges = listed
	return nil
}

func (s *epicStandings) readDirectives(sources Sources) (err error) {
	if sources.Directives == nil {
		return nil
	}
	if s.directives, err = sources.Directives.List(); err != nil {
		return fmt.Errorf("what the operator has directed could not be read: %w", err)
	}
	return nil
}

// runsOf is an item's runs, newest first.
func (s *epicStandings) runsOf(id string) ([]runstate.State, error) {
	if known, read := s.recorded[id]; read {
		return known, nil
	}
	if s.runs == nil {
		return nil, errors.New("nothing was wired to read one item's runs")
	}
	runs, err := s.runs.Runs(id)
	if err != nil {
		return nil, fmt.Errorf("the runs of %s could not be read: %w", id, err)
	}
	runs = slices.Clone(runs)
	slices.SortStableFunc(runs, func(a, b runstate.State) int { return b.StartedAt.Compare(a.StartedAt) })
	s.recorded[id] = runs
	return runs, nil
}

// epicMember is where one item of an epic stands. onMember is a member held by
// another unfinished member of the epic through a blocking link, or by a child
// in it, which is the one way a member waits for nothing but the epic itself.
type epicMember struct {
	done, handed, underway, refusedByBudget, onMember bool
	waits                                             []EpicWait
	// heads is each approved head handed over for a person to merge.
	heads []string
}

// of is where an epic stands, with what it has cost.
func (s *epicStandings) of(epic epicscope.Epic) EpicStanding {
	var cost *epiccost.Standing
	var costProblem string
	if s.costs != nil && s.view.Unreadable(epicprogress.Of(epic)) == "" {
		read, err := s.costs.Cost(s.view, epic)
		if err != nil {
			costProblem = singleLine(err.Error(), maxEpicReasonBytes)
		} else if read.Budget != nil || read.Runs > 0 || read.Calls > 0 || read.CheckRuns > 0 {
			// An epic with no limit that nothing was spent on has no cost to say.
			cost = &read
		}
	}
	standing := s.stateOf(epic, cost, costProblem)
	standing.Cost, standing.CostProblem, standing.epic = cost, costProblem, epic.WorkItemID
	if entry, _ := s.view.Entry(epicprogress.Of(epic)); epic.Open() && s.view.Unreadable(epicprogress.Of(epic)) == "" {
		standing.Feedback = feedbackAfterDelivery(epic, entry, s.items)
		standing.Joined, standing.Findings = s.joinedOf(epic, entry)
		standing.LeftOut = s.leftOutOf(epic, entry)
		if len(standing.Joined) > 0 {
			standing.JoinedMay = epicprogress.MayJoin(epic)
		}
	}
	return standing
}

func (s *epicStandings) stateOf(epic epicscope.Epic, cost *epiccost.Standing, costProblem string) EpicStanding {
	var standing EpicStanding
	naming := epicprogress.Of(epic)
	entry, _ := s.view.Entry(naming)
	fail := func(why string) EpicStanding { return EpicStanding{Problem: singleLine(why, maxEpicReasonBytes)} }
	if why := s.view.Unreadable(naming); why != "" {
		return fail("its progress cannot be read: " + why)
	}
	if s.problem != "" {
		return fail(s.problem)
	}
	if epic.Open() && s.budgets != nil {
		why, err := s.budgets.RefusesStart(naming)
		if err != nil {
			return fail(fmt.Sprintf("its budget could not be read: %v", err))
		}
		standing.Budget = why
	} else if epic.Open() && s.costs != nil && epic.Budget != nil {
		if cost == nil {
			return fail("what it has cost, beside its budget, could not be read: " + costProblem)
		}
		standing.Budget = cost.Why()
	}
	if epic.Ended != nil && len(entry.Deliveries) == 0 {
		return EpicStanding{State: EpicCancelled}
	}
	opened, err := s.openedAgain(epic, entry)
	if err != nil {
		return fail(err.Error())
	}
	if epic.Ended != nil {
		state, err := s.ended(epic, entry, opened)
		if err != nil {
			return fail(err.Error())
		}
		ended := EpicStanding{State: state}
		if ended.delivered() {
			ended.TakenOut = takenOut(epic)
			for _, id := range s.view.Items(epic) {
				if found, counted := s.onBranchAt[id]; counted {
					found.name = s.name(id, "")
					ended.Landed = append(ended.Landed, found)
				}
			}
		}
		return ended
	}
	for _, delivery := range entry.Deliveries {
		if !delivery.At.After(opened) {
			at := delivery.At
			standing.DeliveredBefore = &at
		}
	}
	allDone, handed, underway, refused, onMember := true, false, false, false, false
	var heads, unfinished []string
	for _, id := range s.view.Items(epic) {
		member, err := s.member(epic, entry, id, standing.Budget != "", map[string]bool{})
		if err != nil {
			return fail(err.Error())
		}
		if found, counted := s.onBranch[id]; counted && member.done && !member.handed {
			found.name = s.name(id, "")
			standing.Landed = append(standing.Landed, found)
		}
		questions := s.questions(id)
		allDone = allDone && member.done && len(questions) == 0
		handed = handed || member.handed
		heads = append(heads, member.heads...)
		underway = underway || member.underway
		refused = refused || member.refusedByBudget
		if member.refusedByBudget {
			if standing.HeldByBudget == nil {
				standing.HeldByBudget = &EpicBudgetHold{Why: standing.Budget}
			}
			standing.HeldByBudget.Members = append(standing.HeldByBudget.Members, id)
		}
		onMember = onMember || member.onMember && !member.done
		if !member.done {
			unfinished = append(unfinished, id)
			member.waits = append(member.waits, s.otherHolds(id)...)
		}
		for _, wait := range questions {
			wait.WorkItemID = id
			standing.Waits = append(standing.Waits, wait)
		}
		for _, wait := range member.waits {
			wait.WorkItemID = id
			if !slices.ContainsFunc(standing.Waits, func(other EpicWait) bool {
				return other.WorkItemID == id && other.Owner == wait.Owner && (other.Says == wait.Says || wait.step != "" && other.step == wait.step)
			}) {
				standing.Waits = append(standing.Waits, wait)
			}
		}
	}
	if waits := s.piecesAsked(epic, entry); len(waits) > 0 {
		allDone = false
		standing.Waits = append(standing.Waits, waits...)
	}
	if waits := commentsOwed(entry, s.closedOrGone); len(waits) > 0 {
		allDone = false
		standing.Waits = append(standing.Waits, waits...)
	}
	if waits := commentsUnknown(entry); len(waits) > 0 {
		allDone = false
		standing.Waits = append(standing.Waits, waits...)
	}
	standing.Waits = append(standing.Waits, s.blockersAsked(epic, entry)...)
	standing.Waits = append(standing.Waits, s.recordedSteps(epic, entry)...)
	delivered := EpicIntegrated
	if handed {
		delivered = EpicHandedOver
	}
	if allDone {
		waits := s.checkOwed(epic, entry, opened, heads)
		if len(waits) == 0 && s.needsProblem != "" {
			return fail("whether a question about it is open could not be read: " + s.needsProblem)
		}
		if len(waits) == 0 {
			standing.State, standing.Budget = delivered, ""
			standing.TakenOut = takenOut(epic)
			return standing
		}
		for _, wait := range waits {
			// A step recordedSteps already names is said once.
			if wait.step == "" || !slices.ContainsFunc(standing.Waits, func(other EpicWait) bool { return other.step == wait.step && other.Owner == wait.Owner }) {
				standing.Waits = append(standing.Waits, wait)
			}
		}
	}
	// The members wait only for each other where one is held by another through
	// a blocking link. A member waiting on GitHub's checks, the merge queue or a
	// run is under way and names what it waits on, so it never reaches this.
	switch {
	case len(standing.Waits) > 0 || underway || refused:
	case onMember:
		standing.Waits = append(standing.Waits, EpicWait{Owner: MoverDevelopmentManager, Says: "its members wait only for each other, so none can start: decide what to change"})
	default:
		standing.Waits = append(standing.Waits, EpicWait{Owner: MoverDevelopmentManager, Says: "no member is running, ready or waiting on anything this reading can name: find out why"})
	}
	// A step its role answered by asking the operator for an epic add or remove
	// is his, and the epic waits on him for it.
	for at, wait := range standing.Waits {
		standing.Waits[at], _ = s.askedOfOperator(epic, wait)
	}
	working := underway || slices.ContainsFunc(standing.Waits, func(wait EpicWait) bool { return !wait.outside() && !wait.Owner.IsOperator() })
	switch {
	case working:
		standing.State = EpicWorking
	case refused:
		standing.State = EpicOutOfBudget
	case slices.ContainsFunc(standing.Waits, EpicWait.outside):
		// What also waits on the operator is named with it.
		standing.State = EpicBlockedOutside
	default:
		standing.State = EpicWaitsOnOperator
	}
	if standing.State != EpicOutOfBudget {
		standing.Budget = ""
	}
	if !underway && !refused {
		standing.ParkedHold = s.parkedHold(epic.WorkItemID, unfinished, standing.Waits)
	}
	return standing
}

// ended is where an epic the operator ended stood when it was ended, which nothing
// recorded later changes. It had been delivered where
// its delivery still counted then, every member's change was landed or handed
// over, and no question was open.
func (s *epicStandings) ended(epic epicscope.Epic, entry epicprogress.Entry, opened time.Time) (EpicState, error) {
	at := epic.Ended.At
	counts := func(recorded time.Time) bool { return recorded.After(opened) && !recorded.After(at) }
	if !slices.ContainsFunc(entry.Checks, func(check epicprogress.Check) bool { return check.Passed() && counts(check.At) }) ||
		!slices.ContainsFunc(entry.Deliveries, func(delivery epicprogress.Delivery) bool { return counts(delivery.At) }) {
		return EpicCancelled, nil
	}
	state := EpicIntegrated
	s.onBranchAt = map[string]EpicLandedCommit{}
	for _, id := range s.view.Items(epic) {
		done, handed, err := s.doneAt(epic, entry, id, at, map[string]bool{})
		if err != nil {
			return "", err
		}
		if !done || s.questionOpenAt(id, at) {
			return EpicCancelled, nil
		}
		if handed {
			state = EpicHandedOver
		}
	}
	var delivered time.Time
	for _, delivery := range entry.Deliveries {
		if counts(delivery.At) && delivery.At.After(delivered) {
			delivered = delivery.At
		}
	}
	// The logs are long, so they are read only for what is otherwise delivered.
	asked := s.operatorQuestions()
	for _, id := range s.view.Items(epic) {
		if slices.ContainsFunc(asked, func(question operatorQuestion) bool {
			return namesItem(id, question.texts...) && question.openAt(at, delivered)
		}) {
			return EpicCancelled, nil
		}
	}
	return state, nil
}

// ConcernEvents is when each question to the operator was raised and answered,
// which the saved conversation does not hold. It is an optional capability of
// Conversations, satisfied by *runstate.ConversationStore.
type ConcernEvents interface {
	// LoggedConversations is every conversation with a log, those replaced since
	// included.
	LoggedConversations() ([]string, error)
	EventsOfType(conversationID string, types ...execution.EventType) ([]execution.Event, []runstate.SkippedLine, error)
}

// operatorQuestion is one question a role put to the operator.
type operatorQuestion struct {
	texts    []string
	raised   time.Time
	answered *time.Time
	// pending is that the saved conversation still holds it.
	pending bool
}

// openAt reports a question open at a moment. One that was never answered and
// that no saved conversation holds was dropped at a time nothing records. An epic
// is delivered only with none open, so one raised before the delivery was dropped
// by then.
func (q operatorQuestion) openAt(at, delivered time.Time) bool {
	if q.raised.After(at) {
		return false
	}
	if q.answered != nil {
		return q.answered.After(at)
	}
	return q.pending || q.raised.After(delivered)
}

// operatorQuestions is every question put to the operator whose time the logs
// give, read once for a reading. What cannot be read is left out, because nothing
// shows that it stood when an epic was ended.
func (s *epicStandings) operatorQuestions() []operatorQuestion {
	if !s.askedRead {
		s.asked, s.askedRead = readOperatorQuestions(s.ctx, s.conversations), true
	}
	return s.asked
}

func readOperatorQuestions(ctx context.Context, conversations Conversations) (asked []operatorQuestion) {
	events, can := conversations.(ConcernEvents)
	if !can {
		return nil
	}
	pending := map[string]bool{}
	recorded, _ := conversations.Recorded()
	for _, conversation := range recorded {
		for _, concern := range conversation.PendingConcerns {
			pending[concernWaitID(concern.WrittenInConversation(conversation.ConversationID), concern.ID)] = true
		}
	}
	logged, _ := events.LoggedConversations()
	// A question taken over is answered on the log of the conversation that
	// replaced the one it was asked in, so the two are matched across the logs.
	at, answers := map[string]int{}, map[string]time.Time{}
	for _, conversation := range logged {
		Step(ctx, "reading the questions to the operator in the log of conversation "+conversation)
		found, _, err := events.EventsOfType(conversation, execution.EventConcernRaised, execution.EventConcernAnswered)
		if err != nil {
			continue
		}
		for _, event := range found {
			// chat.PendingConcern, which this package cannot import.
			var concern struct {
				ID             string `json:"id"`
				ConversationID string `json:"conversation_id"`
				Concern        struct {
					Subject  string `json:"subject"`
					Detail   string `json:"detail"`
					Question string `json:"question"`
				} `json:"concern"`
			}
			if err := json.Unmarshal(event.Payload, &concern); err != nil || concern.ID == "" {
				continue
			}
			if concern.ConversationID == "" {
				concern.ConversationID = conversation
			}
			id := concernWaitID(concern.ConversationID, concern.ID)
			switch {
			case event.Type == execution.EventConcernRaised:
				at[id] = len(asked)
				asked = append(asked, operatorQuestion{texts: []string{concern.Concern.Subject, concern.Concern.Detail, concern.Concern.Question}, raised: event.Timestamp,
					pending: pending[id]})
			case answers[id].IsZero():
				answers[id] = event.Timestamp
			}
		}
	}
	for id, answered := range answers {
		if index, known := at[id]; known {
			asked[index].answered = &answered
		}
	}
	return asked
}

// doneAt is whether a member of an epic ended at a moment was done then, and
// whether its change was not merged yet. Runs started later are not looked at, and
// what was recorded of the others later is not either.
func (s *epicStandings) doneAt(epic epicscope.Epic, entry epicprogress.Entry, id string, at time.Time, seen map[string]bool) (done, handed bool, err error) {
	runs, err := s.runsOf(id)
	if err != nil {
		return false, false, err
	}
	closedBy := s.done(id) && !s.items[id].ClosedAt.After(at)
	if s.items[id].Landing != "" && !s.items[id].ClosedAt.After(at) {
		return true, false, nil
	}
	runs = slices.DeleteFunc(slices.Clone(runs), func(run runstate.State) bool { return run.StartedAt.After(at) })
	for _, run := range runs {
		if !run.Discharges() {
			continue
		}
		for steps := 0; run.PersonMerge != nil && run.PersonMerge.Superseded() && !run.PersonMerge.SupersededAt.After(at) && steps < len(runs); steps++ {
			next := slices.IndexFunc(runs, func(other runstate.State) bool { return other.RunID == run.PersonMerge.SupersededBy })
			if next < 0 {
				break
			}
			run = runs[next]
		}
		// What a retirement recorded later ended was still so at the moment.
		standing := run.Retirement != nil && run.Retirement.At.After(at) && run.Retirement.PriorStatus == runstate.StatusSucceeded
		closed := closedUnmerged(run)
		switch {
		case closed != nil && !closed.After(at):
			continue
		case run.TeamMerge != nil && run.TeamMerge.PullRequest == nil && (run.TeamMerge.FoundAt == nil || run.TeamMerge.FoundAt.After(at)):
			continue
		case closed != nil, run.WaitingForPersonMerge(), run.BringingPersonMergeUpToDate(),
			run.PersonMerge != nil && (run.PersonMerge.Superseded() || run.PersonMerge.Merged() && run.PersonMerge.MergedAt.After(at)),
			standing && run.PersonMerge != nil && run.PersonMerge.Waiting() && run.Integration == nil && run.PullRequest != nil,
			run.TeamMerge != nil && (run.TeamMerge.FoundAt == nil || run.TeamMerge.FoundAt.After(at)):
			done, handed = true, true
		case landed(run), approvedSummary(run),
			standing && run.Integration != nil && (run.PullRequest == nil || run.PullRequest.Merged):
			return true, false, nil
		}
	}
	// A commit on the target branch says nothing of when it got there, so it
	// counts only for an item the tracker had closed by the moment. It is read
	// from every run started by then, as onTarget says, and not only from the
	// runs that discharged the item.
	if closedBy {
		for _, run := range runs {
			commit, err := s.onTarget(run)
			if err != nil {
				return false, false, err
			}
			if commit != "" {
				s.onBranchAt[id] = EpicLandedCommit{WorkItemID: id, RunID: run.RunID, Commit: commit, Branch: run.TargetBranch}
				return true, false, nil
			}
		}
		found, landed, err := s.documentLanded(id, at)
		if err != nil {
			return false, false, err
		}
		if landed {
			s.onBranchAt[id] = found
			return true, false, nil
		}
	}
	if done {
		return done, handed, nil
	}
	pieces := 0
	for _, piece := range s.pieces(epic, entry, id, runs, seen) {
		pieceDone, pieceHanded, err := s.doneAt(epic, entry, piece, at, seen)
		if err != nil || !pieceDone {
			return false, false, err
		}
		pieces++
		handed = handed || pieceHanded
	}
	if pieces == 0 && closedBy {
		done, handed, err := s.childrenDoneAt(epic, entry, id, at, seen)
		if err != nil || done {
			return done, handed, err
		}
		return s.recordedAt(id, at)
	}
	return pieces > 0, handed, nil
}

// childrenDoneAt is whether an item held at least one child in the tracker and
// every child was done at a moment, by doneAt's rules, at any depth.
func (s *epicStandings) childrenDoneAt(epic epicscope.Epic, entry epicprogress.Entry, id string, at time.Time, seen map[string]bool) (done, handed bool, err error) {
	held := 0
	for child, item := range s.items {
		if item.DecomposedFrom() != id || seen[child] {
			continue
		}
		seen[child] = true
		childDone, childHanded, err := s.doneAt(epic, entry, child, at, seen)
		if err != nil || !childDone {
			return false, false, err
		}
		held++
		handed = handed || childHanded
	}
	return held > 0, handed, nil
}

// questionOpenAt reports a question between roles that names an item and was
// waiting for its answer at a moment, or a directive that names it and was not
// settled then. For an epic the operator ended, this counts only a question
// still waiting for its answer at that moment, by choice: one whose round had
// come back is not counted, unlike in questions, which reads where an open epic
// stands now.
func (s *epicStandings) questionOpenAt(id string, at time.Time) bool {
	open := func(since time.Time, settled ...*time.Time) bool {
		return !since.After(at) && !slices.ContainsFunc(settled, func(end *time.Time) bool { return end != nil && !end.After(at) })
	}
	return slices.ContainsFunc(s.exchanges, func(asked exchange.Exchange) bool {
		return asked.AwaitsAnswerAt(at) && namesItem(id, questionsOf(asked)...)
	}) || slices.ContainsFunc(s.directives, func(said directive.Directive) bool {
		return said.Kind.Pauses() && len(said.Scope) > 0 && said.Affects(id) && open(said.ReceivedAt, said.ResolvedAt, said.WithdrawnAt, said.BecameAt)
	})
}

// openedAgain is when an epic was last opened to more work: a member was added or
// joined, or a person closed one of its pull requests unmerged while it was in
// the epic. A check or a delivery from before then no longer counts.
func (s *epicStandings) openedAgain(epic epicscope.Epic, entry epicprogress.Entry) (time.Time, error) {
	var latest time.Time
	until := func(at, end time.Time) {
		if at.After(latest) && (end.IsZero() || !at.After(end)) {
			latest = at
		}
	}
	var ended time.Time
	if epic.Ended != nil {
		ended = epic.Ended.At
	}
	in := map[string]time.Time{}
	for _, removal := range epic.Removed {
		in[removal.WorkItemID] = removal.RemovedAt
		if removal.AddedAt != nil {
			until(*removal.AddedAt, ended)
		}
	}
	for _, id := range s.view.Items(epic) {
		in[id] = ended
	}
	for _, member := range epic.Members {
		until(member.AddedAt, ended)
	}
	for _, joined := range entry.Joined {
		until(joined.At, ended)
	}
	for id, left := range in {
		runs, err := s.runsOf(id)
		if err != nil {
			return time.Time{}, err
		}
		for _, run := range runs {
			if closed := closedUnmerged(run); closed != nil && closed.After(epic.NamedAt) {
				until(*closed, left)
			}
		}
	}
	return latest, nil
}

// closedUnmerged is when a person closed a run's pull request without merging it.
func closedUnmerged(run runstate.State) *time.Time {
	if run.PersonMerge != nil && run.PersonMerge.Returned() {
		return run.PersonMerge.ClosedAt
	}
	if run.TeamMerge != nil && run.TeamMerge.Returned != nil {
		return &run.TeamMerge.Returned.ClosedAt
	}
	return nil
}

// checkOwed is what the check of the whole epic still needs, and nothing where it
// passed. One that did not pass is made again after a removal, and is then not a
// round of correction; so is one that passed and is made again because a change
// handed over was repaired since, on the new approved heads (Entry.Repaired). Each step the check found the description reserves for a
// person waits on the operator beside whatever else the check owes, so a
// question to the Lead Product Manager or a correction never hides it.
func (s *epicStandings) checkOwed(epic epicscope.Epic, entry epicprogress.Entry, opened time.Time, heads []string) []EpicWait {
	last := s.lastCheck(epic, entry, opened)
	if repaired := last != nil && last.Passed() && entry.Repaired(epic, heads); last == nil || repaired {
		done, again := "every member is done and", ""
		if repaired {
			done, again = "a change handed over was repaired after the check of the whole epic passed, so", " again, on the new approved heads, before the epic is delivered again"
		}
		if reserved, waiting := entry.CheckWaiting(); waiting {
			// Its answer was refused, or nothing can tell what it answered: the role
			// the report about it is for decides, as recordedSteps names under the
			// same step, and the check is neither owed afresh nor under way.
			owner, said := unknownStep(reserved)
			return []EpicWait{{Owner: owner, step: "unknown:" + reserved.ID, Says: fmt.Sprintf("%s the check of the whole epic %s has no answer that could be kept: %s", done, reserved.ID, said)}}
		}
		if id, underway := entry.CheckUnderway(); underway {
			return []EpicWait{{Owner: MoverOf(domain.RoleReviewer), Says: fmt.Sprintf("%s the check of the whole epic is under way%s, as %s", done, again, id), CheckUnderway: true}}
		}
		return []EpicWait{{Owner: MoverOf(domain.RoleReviewer), Says: done + " the check of the whole epic is owed" + again, CheckOwed: true}}
	}
	if last.Passed() {
		return nil
	}
	waits := personsSteps(*last)
	if rest := s.checkRest(epic, entry, *last); rest != nil {
		waits = append(waits, *rest)
	}
	return waits
}

// personsSteps is a wait on the operator for each step a check found the
// description reserves for a person, naming the step and what the check said of
// it. A check recorded without its answers that found only such a step still
// waits on him, for a step it cannot name.
func personsSteps(check epicprogress.Check) []EpicWait {
	owner := humanGateAttention("", HumanGateWait{}).Ownership.Owner
	const says = "the epic's description reserves a step for a person, and it has not been taken"
	var waits []EpicWait
	for _, step := range epicprogress.PersonsSteps(check) {
		waits = append(waits, EpicWait{Owner: owner, Says: fmt.Sprintf("%s: %s (%s)", says, singleLine(step.Asks, maxEpicReasonBytes), singleLine(step.Says, maxEpicReasonBytes))})
	}
	if len(waits) == 0 && check.Found == epicprogress.FoundPersonsStep {
		waits = append(waits, EpicWait{Owner: owner, Says: says})
	}
	return waits
}

// lastCheck is the check of the whole epic that counts, and nil where none has
// been made since the epic last opened to more work.
func (s *epicStandings) lastCheck(epic epicscope.Epic, entry epicprogress.Entry, opened time.Time) *epicprogress.Check {
	var last *epicprogress.Check
	for _, check := range entry.Checks {
		if entry.Superseded(epic, check) {
			continue
		}
		if check.At.After(opened) && (check.Passed() || !slices.ContainsFunc(epic.Removed, func(r epicscope.Removal) bool { return r.RemovedAt.After(check.At) })) {
			last = &check
		}
	}
	return last
}

// checkRest is what a check that did not pass owes besides the steps reserved for
// a person, and nil where it owes nothing else.
func (s *epicStandings) checkRest(epic epicscope.Epic, entry epicprogress.Entry, last epicprogress.Check) *EpicWait {
	switch {
	case last.Owed != nil:
		return correctionOwed(entry, last, s.closedOrGone)
	case last.Found == epicprogress.FoundNotMet && entry.Rounds(epic) <= epicprogress.MaxRounds:
		return &EpicWait{Owner: MoverDevelopmentManager, Says: "write the piece that corrects what the check of the whole epic found missing"}
	case last.Found == epicprogress.FoundNotMet:
		return thirdFailed(epic, last)
	case last.Found == epicprogress.FoundPersonsStep:
		return nil
	default:
		return evidenceAsked(last)
	}
}

// thirdFailed is the Lead Product Manager's decision after a check found something
// missing once the rounds of correction were spent. It names the check, the
// commit it read and what it found missing, so the decision can be made from the
// wait alone; every check's findings, the earlier rounds among them, are given
// whole beside the event in the pass it wakes and with a read of the epic by name
// (epicprogress.ChecksSaid). The step is the check, so the event keeps its count
// of passes whatever the words.
func thirdFailed(epic epicscope.Epic, last epicprogress.Check) *EpicWait {
	missing := "what it found missing was not kept with it"
	if said := epicprogress.Missing(last); strings.TrimSpace(said) != "" {
		missing = "found missing: " + singleLine(said, maxEpicReasonBytes)
	}
	return &EpicWait{Owner: MoverProductManager, step: "third-failed:" + last.ID, Says: fmt.Sprintf(
		"the check of the whole epic found something missing a third time, after two rounds of correction, so no correction starts by itself: decide on one more round or ask about scope. The latest check, %s, read commit %s; %s. What every check of the epic found is given with a read of %s",
		last.ID, last.Commit, missing, epic.WorkItemID)}
}

// evidenceAsked is who owes the next step of a check that could not tell and owes
// no correction yet. The Lead Product Manager answers the question the harness
// files her by handling it, and until her handling is recorded the step is hers.
// A handling that recorded that only the operator can act makes the epic wait on
// him, as the ownership registry resolves it.
func evidenceAsked(check epicprogress.Check) *EpicWait {
	asked := check.Asked
	switch {
	case asked == nil:
		return &EpicWait{Owner: MoverProductManager, Says: "say what evidence the check of the whole epic lacked, for the development manager to have written; the harness is filing her the question"}
	case asked.Operator != "":
		answer := resolved(Attention{Kind: AttentionOperatorAction, OperatorAction: &OperatorAction{Needs: asked.Says, Reason: asked.Operator, ReportID: asked.Report}}).Ownership
		return &EpicWait{Owner: answer.Owner, Says: fmt.Sprintf("the check %s of the whole epic could not tell, and the answer to %s says only the operator can act (%s): %s", check.ID, asked.Report, asked.Operator, singleLine(asked.Says, maxEpicReasonBytes))}
	}
	return &EpicWait{Owner: MoverProductManager, report: asked.Report, Says: fmt.Sprintf("say what evidence the check of the whole epic lacked, for the development manager to have written, by handling report %s", asked.Report)}
}

// correctionOwed is who owes the next step of the correction a check owes: the
// development manager writes the piece, a reviewer session judges whether it
// joins, and a piece judged anything but inside is a question about scope. A
// piece closed, gone from the tracker or left out by a role before it joined asks nothing more
// (piecesAsked), so the correction is owed again, for the evidence the check
// asked for, and the development manager writes another piece in its place
// (epicprogress.Store.Correcting).
func correctionOwed(entry epicprogress.Entry, check epicprogress.Check, ended func(string) bool) *EpicWait {
	owed := check.Owed
	// Before what is missing, which can be long enough for the end to be cut.
	outputs := ""
	if said := epicprogress.OutputsSaid(owed.Outputs); said != "" {
		outputs = " (" + said + ")"
	}
	if why := lostCorrection(entry, owed.Piece, ended); why != "" {
		return &EpicWait{Owner: MoverDevelopmentManager, Says: fmt.Sprintf("write the piece that corrects the check %s of the whole epic, naming that check, in place of %s, which %s%s: %s", check.ID, owed.Piece, why, outputs, owed.Missing)}
	}
	if owed.Piece == "" {
		return &EpicWait{Owner: MoverDevelopmentManager, Says: fmt.Sprintf("write the piece that corrects the check %s of the whole epic, naming that check%s: %s", check.ID, outputs, owed.Missing)}
	}
	if piece, asked := entry.Asked(owed.Piece); asked && piece.Outcome != nil && piece.Outcome.Answer != epicprogress.AnswerInside {
		return &EpicWait{Owner: MoverProductManager, Says: fmt.Sprintf("the correction owed by the check %s waits on the question about scope its piece %s is", check.ID, owed.Piece)}
	}
	return &EpicWait{Owner: MoverOf(domain.RoleReviewer), Says: fmt.Sprintf("judge whether the correcting piece %s joins the epic", owed.Piece)}
}

// member is where one item stands.
func (s *epicStandings) member(epic epicscope.Epic, entry epicprogress.Entry, id string, budgetRefuses bool, seen map[string]bool) (epicMember, error) {
	waits := func(owner Mover, format string, args ...any) (epicMember, error) {
		return epicMember{waits: []EpicWait{s.wait(id, owner, "", format, args...)}}, nil
	}
	stopped := func(owner Mover) (epicMember, error) {
		return epicMember{waits: []EpicWait{s.stoppage(id, owner)}}, nil
	}
	if s.running[id] {
		if s.capacity[id] {
			return waits(MoverProvider, "has a run that waits for the provider")
		}
		// A repair answering a change request on its pull request is named, so a
		// handed over epic shows what it is Working on. Runs that cannot be read
		// leave it named only as under way.
		runs, _ := s.runsOf(id)
		if at := slices.IndexFunc(runs, func(run runstate.State) bool { return run.Status == runstate.StatusRunning && run.ForgeFeedback != nil }); at >= 0 {
			return epicMember{underway: true, waits: []EpicWait{s.wait(id, MoverHarness, "", "has a repair under way answering the changes asked for on pull request #%d", runs[at].ForgeFeedback.PullRequest)}}, nil
		}
		return epicMember{underway: true}, nil
	}
	runs, err := s.runsOf(id)
	if err != nil {
		return epicMember{}, err
	}
	for _, run := range runs {
		if run.Discharges() && (run.WaitingForPersonMerge() || run.WaitingForTeamMerge() && run.TeamMerge.PullRequest != nil) {
			handed := epicMember{done: true, handed: true}
			if run.WaitingForPersonMerge() {
				handed.heads = []string{run.PullRequest.HeadCommit}
			}
			return handed, nil
		}
	}
	returned := len(runs) > 0 && closedUnmerged(runs[0]) != nil
	if s.done(id) || s.gone(id) {
		finished, err := s.finished(id)
		if err != nil || finished {
			return epicMember{done: finished}, err
		}
		if slices.ContainsFunc(runs, runstate.State.AwaitingForge) {
			return waits(MoverForge, "has a change the forge has not merged yet")
		}
		if slices.ContainsFunc(runs, mergeUnconfirmed) {
			return waits(MoverHarness, "has a pull request the forge reports merged, and the harness has not yet confirmed that merge on the target branch")
		}
		held, notDone, err := s.children(id, map[string]bool{})
		if err != nil || held > 0 && len(notDone) == 0 {
			return epicMember{done: err == nil}, err
		}
		if counted, err := s.countRecorded(id); err != nil || counted {
			return epicMember{done: err == nil}, err
		}
		return s.replaced(epic, entry, id, returned, budgetRefuses, seen, notDone...)
	}
	if held, owed := s.heldRevisionWait(id); owed && !s.ready[id] {
		return epicMember{waits: []EpicWait{held}}, nil
	}
	if written, owed := s.writtenDocumentWait(id); owed && !s.ready[id] {
		return epicMember{waits: []EpicWait{written}}, nil
	}
	group, grouped := s.groups[id]
	if s.ready[id] {
		stalled := grouped && group.Kind == backlog.HeldByStall
		switch {
		case budgetRefuses:
			return epicMember{refusedByBudget: true}, nil
		case s.view.TextWait(s.items[id]) != "":
			// A piece whose text no judgment found inside starts nothing, and the
			// step it waits on is named with the pieces asked about (piecesAsked).
			return epicMember{}, nil
		case stalled && (group.Mover.IsOperator() || EpicWait{Owner: group.Mover}.outside()):
			return waits(group.Mover, "is ready, and nothing starts: %s", withoutStallGroupSays(group.WaitsOn))
		}
		return epicMember{underway: true}, nil
	}
	if refused, held := s.held[id]; held && refused.MergeQueued {
		return s.mergeQueued(id), nil
	} else if held && refused.AwaitingNamedEpics {
		return epicMember{underway: true}, nil
	} else if held && refused.AwaitingUnparking != "" {
		return epicMember{waits: []EpicWait{s.wait(id, MoverProductManager, "parking", "has a decision that waits for it to be taken out of parking")}}, nil
	}
	if grouped {
		if returned && group.Kind == backlog.HeldParked {
			return s.replaced(epic, entry, id, true, budgetRefuses, seen)
		}
		// An item the queue could not explain is often waiting on claimed work it
		// could not see; said that way, it is not left as a question for anyone.
		if group.Kind == backlog.HeldUnread {
			if waits := s.waitsOnUnfinished(id, offeredOnceFinished); len(waits) > 0 {
				return epicMember{waits: waits}, nil
			}
		}
		switch {
		case group.Kind == backlog.HeldForAPerson && group.Awaiting == HeldAwaitingDecision:
			return stopped(group.Mover)
		case group.Kind == backlog.HeldForAPerson && group.Awaiting == HeldAwaitingWork:
			return waits(MoverNobody, "waits for work the development manager decided to wait for")
		case group.Kind == backlog.HeldForAPerson && group.Awaiting == HeldAwaitingTime:
			return waits(MoverNobody, "waits until a time the development manager set")
		case group.Kind == backlog.HeldWaitingOn || group.Kind == backlog.HeldInherited || group.Kind == backlog.HeldCovered:
			return s.waitsOnItems(epic, id), nil
		case group.Kind == backlog.HeldByConversation:
			return s.carriedByConversation(epic, id, group.Mover), nil
		case group.Mover == MoverHarness:
			return epicMember{underway: true}, nil
		}
		return epicMember{waits: []EpicWait{s.wait(id, group.Mover, epicHoldSteps[group.Kind], "%s", epicHoldSays[group.Kind])}}, nil
	}
	if paused, held := s.paused[id]; held {
		if member, outside := s.pausedOnGitHub(id, paused); outside {
			return member, nil
		}
		return s.waitsOnItems(epic, id), nil
	}
	switch {
	case slices.ContainsFunc(runs, runstate.State.AwaitingMergeQueue):
		return s.mergeQueued(id), nil
	case slices.ContainsFunc(runs, runstate.State.AwaitingForge):
		return waits(MoverForge, "has a change the forge has not merged yet")
	case slices.ContainsFunc(runs, runstate.State.WaitingForTeamMerge):
		return waits(MoverNobody, "has landed and waits for the team to merge it")
	case slices.ContainsFunc(runs, runstate.State.WaitingForPersonMerge):
		return waits(MoverNobody, "waits for a person to merge its pull request, which does not finish it")
	}
	if _, held := s.held[id]; held {
		return stopped(MoverDevelopmentManager)
	}
	if waits := s.waitsOnUnfinished(id, offeredOnceFinished); len(waits) > 0 {
		return epicMember{waits: waits}, nil
	}
	return waits(MoverDevelopmentManager, "is neither running, ready nor held: find out why")
}

// pausedOnGitHub is a member whose run gave its slot back to wait on GitHub:
// for the checks on the commit it pushed, or for GitHub to be reachable again.
// It is moving, and the wait is GitHub's or, once the checks are decided, the
// harness's to continue it; no role has anything to do. outside is false for a
// run paused on work its item waits on, which is said by what holds it.
func (s *epicStandings) pausedOnGitHub(id string, run RunningRun) (member epicMember, outside bool) {
	switch {
	case run.WaitingForGitHub != "":
		return epicMember{underway: true, waits: []EpicWait{s.wait(id, MoverForge, "", "has a run %s", run.WaitingForGitHub)}}, true
	case run.WaitingForCI && run.CIDecided != "":
		return epicMember{underway: true, waits: []EpicWait{s.wait(id, MoverHarness, "", "has a run GitHub's checks have answered, which the harness continues: %s", run.CIDecided)}}, true
	case run.WaitingForCI:
		checks := run.WaitingOn
		if checks == "" {
			checks = "GitHub's checks"
		}
		return epicMember{underway: true, waits: []EpicWait{s.wait(id, MoverForge, "", "has its change waiting on %s", checks)}}, true
	}
	return epicMember{}, false
}

// mergeQueued is a member whose approved change waits in the merge queue, which
// the harness lands.
func (s *epicStandings) mergeQueued(id string) epicMember {
	return epicMember{underway: true, waits: []EpicWait{s.wait(id, MoverHarness, "", "has its approved change waiting in the merge queue")}}
}

// epicHoldSays is what each other kind of hold leaves to do.
var epicHoldSays = map[backlog.HoldKind]string{
	backlog.HeldForAGate:       "needs a step only a person can take",
	backlog.HeldParked:         "is parked: decide what becomes of it",
	backlog.HeldForDesign:      "waits for its design to be written",
	backlog.HeldByDirective:    "is paused by a directive that is not settled",
	backlog.HeldByConversation: "is to be carried out in that role's conversation",
	backlog.HeldUnread:         "is not offered by the tracker: find out why",
}

// epicHoldSteps is the step each kind of hold that can also be told of another
// way is.
var epicHoldSteps = map[backlog.HoldKind]string{
	backlog.HeldForAGate:    "person",
	backlog.HeldParked:      "parking",
	backlog.HeldForDesign:   "design",
	backlog.HeldByDirective: "directive",
}

func (s *epicStandings) wait(id string, owner Mover, step, format string, args ...any) EpicWait {
	return EpicWait{Owner: owner, step: step, Says: s.name(id, "") + " " + fmt.Sprintf(format, args...)}
}

func (s *epicStandings) stoppage(id string, owner Mover) EpicWait {
	return s.wait(id, s.stoppageOwner(id, owner), "stoppage", "has a stopped run to decide about")
}

// otherHolds is each hold on a member beside the one reason the queue gives for
// not offering it.
func (s *epicStandings) otherHolds(id string) []EpicWait {
	group, grouped := s.groups[id]
	if !grouped || s.running[id] || s.ready[id] {
		return nil
	}
	var waits []EpicWait
	refused, held := s.held[id]
	if held && group.Kind != backlog.HeldForAPerson && !refused.MergeQueued && !refused.AwaitingNamedEpics && refused.AwaitingUnparking == "" {
		waits = append(waits, s.stoppage(id, MoverDevelopmentManager))
	}
	item := s.items[id]
	// One parked because its pull request was closed is said as that.
	runs := s.recorded[id]
	if item.Parking.Parked() && (len(runs) == 0 || closedUnmerged(runs[0]) == nil) {
		waits = append(waits, s.wait(id, MoverProductManager, "parking", "%s", epicHoldSays[backlog.HeldParked]))
	}
	// A design already written and held for the development manager's decision
	// is her step, which the member's own wait names (heldRevisionWait), and
	// one written and waiting only on a person is his (writtenDocumentWait).
	_, heldForHer := s.heldRevisionWait(id)
	_, written := s.writtenDocumentWait(id)
	if slices.Contains(item.Labels, domain.NeedsDesignLabel) && !heldForHer && !written {
		waits = append(waits, s.wait(id, ownership.ResolveNeedsDesign(), "design", "%s", epicHoldSays[backlog.HeldForDesign]))
	}
	return waits
}

// landed reports a run whose change is on its target branch and is the item's work.
func landed(run runstate.State) bool {
	return run.Discharges() && (run.RecordedAsMerged() || run.PersonMerge != nil && run.PersonMerge.Merged())
}

// finished reports a closed item whose work is done by its own runs: a landing
// the tracker or a run recorded, a summary the reviewer approved, or a commit
// recorded for any of its runs that is on its target branch however it got
// there; or, for a ruling or design, by a document answering it that landed
// (epicdocuments.go). Which commit counted it is kept in onBranch for status to
// name.
func (s *epicStandings) finished(id string) (bool, error) {
	runs, err := s.runsOf(id)
	if err != nil {
		return false, err
	}
	if s.items[id].Landing != "" || slices.ContainsFunc(runs, func(run runstate.State) bool { return landed(run) || approvedSummary(run) }) {
		return true, nil
	}
	found, landed, err := s.ownLandedChange(id)
	if err != nil || !landed {
		return false, err
	}
	s.onBranch[id] = found
	return true, nil
}

// ownLandedChange is the change an item is done by under the first way, and
// whether it has one: a commit recorded for any of its own runs that is on its
// target branch, or a document answering it that landed (epicdocuments.go). It
// reads nothing else: not a landing named only by the tracker, a run with no
// change, a tie, or the item's children, so a tie that names an item is
// checked against that item's own change alone and ties never chain
// (docs/designs/epic-mode-design.md, section 4, "When a member is done").
func (s *epicStandings) ownLandedChange(id string) (EpicLandedCommit, bool, error) {
	runs, err := s.runsOf(id)
	if err != nil {
		return EpicLandedCommit{}, false, err
	}
	for _, run := range runs {
		commit, err := s.onTarget(run)
		if err != nil {
			return EpicLandedCommit{}, false, err
		}
		if commit != "" {
			return EpicLandedCommit{WorkItemID: id, RunID: run.RunID, Commit: commit, Branch: run.TargetBranch}, true, nil
		}
	}
	return s.documentLanded(id, time.Time{})
}

// recordedCommits is each commit the harness recorded for a run that is its
// change: the head the reviewer approved, the merge commit of its pull request
// where the harness recorded the merge, and the merge commit the forge names
// for a pull request it reports merged, which after a squash or rebase is the
// only one of them the target holds. The base it was cut from is never one,
// because the target holds that whatever became of the change.
func recordedCommits(run runstate.State) []string {
	var commits []string
	if run.ReviewDecision == runstate.ReviewApprove {
		head := run.ReviewHeadCommit
		if head == "" {
			head = run.HarnessCommit
		}
		commits = append(commits, head)
	}
	if run.PullRequest != nil && run.PullRequest.Merged {
		commits = append(commits, run.PullRequest.MergeCommit, run.PullRequest.ForgeMergeCommit)
	}
	if run.PersonMerge != nil && run.PersonMerge.Merged() {
		commits = append(commits, run.PersonMerge.MergeCommit)
	}
	return slices.DeleteFunc(commits, func(commit string) bool {
		return strings.TrimSpace(commit) == "" || commit == run.BaseCommit || commit == run.ReviewBaseCommit
	})
}

// onTarget is the first of a run's recorded commits that is on its target
// branch, and empty where none is: through the merge queue, merged on the forge
// outside it, or merged by hand. A merge the forge reports counts only through
// the commit it names being on the branch: the forge's word alone is not
// enough, and nothing is asked of the forge here.
//
// It is asked only of an item the tracker holds closed, so it reads every run
// of the item, not only one that discharged it: a run whose landing was
// claimed as evidence, or one the item was later run again after, still put
// its change on the branch, and that change being there is the first way a
// member is done (docs/designs/epic-mode-design.md, section 4, "When a member is
// done"). Work that reached the branch only by a squash, rebase or cherry-pick
// the harness recorded no commit for is not seen here, and stays named.
func (s *epicStandings) onTarget(run runstate.State) (string, error) {
	return s.firstOnTarget(run, recordedCommits(run))
}

// firstOnTarget is the first of the commits given for a run that is on its
// target branch, and empty where none is.
func (s *epicStandings) firstOnTarget(run runstate.State, commits []string) (string, error) {
	if s.contents == nil || run.TargetBranch == "" {
		return "", nil
	}
	for _, commit := range commits {
		if strings.TrimSpace(commit) == "" {
			continue
		}
		key := [2]string{run.TargetBranch, commit}
		carried, asked := s.carried[key]
		if !asked {
			var err error
			if carried, err = s.contents.ContainsCommit(s.ctx, commit, run.TargetBranch); err != nil {
				return "", fmt.Errorf("whether %s of %s is on %s could not be read: %w", commit, run.RunID, run.TargetBranch, err)
			}
			s.carried[key] = carried
		}
		if carried {
			return commit, nil
		}
	}
	return "", nil
}

// mergeUnconfirmed reports a run that is the item's work whose pull request the
// forge reports merged, where the harness has not confirmed that merge on the
// target branch: it recorded no landing of it, or the commit it recorded is not
// on the branch it reads. A run that landed is read before this is asked.
func mergeUnconfirmed(run runstate.State) bool {
	return run.Discharges() && run.PullRequest != nil && run.PullRequest.Merged
}

// children is how many child items a closed item holds in the tracker, and each
// one, at any depth, that is not done: closed with its own work finished, or
// closed with every child it holds done in turn. Children are never members;
// this says only whether the item's own work is finished.
func (s *epicStandings) children(id string, seen map[string]bool) (held int, notDone []string, err error) {
	seen[id] = true
	var ids []string
	for child, item := range s.items {
		if item.DecomposedFrom() == id && !seen[child] {
			ids = append(ids, child)
		}
	}
	slices.Sort(ids)
	for _, child := range ids {
		held++
		done := s.done(child)
		if done {
			if done, err = s.finished(child); err != nil {
				return 0, nil, err
			}
		}
		if s.done(child) && !done {
			if done, err = s.countRecorded(child); err != nil {
				return 0, nil, err
			}
		}
		if s.done(child) && !done {
			below, belowNotDone, err := s.children(child, seen)
			if err != nil {
				return 0, nil, err
			}
			done = below > 0 && len(belowNotDone) == 0
			notDone = append(notDone, belowNotDone...)
		}
		if !done {
			notDone = append(notDone, child)
		}
	}
	return held, notDone, nil
}

// approvedSummary reports a run that ended complete with no change to land, whose
// summary the reviewer approved as the item's work.
func approvedSummary(run runstate.State) bool {
	return run.Status == runstate.StatusSucceeded && run.ReviewDecision == runstate.ReviewApprove && run.Discharges() &&
		run.Integration == nil && run.PullRequest == nil && run.PersonMerge == nil && run.Retirement == nil &&
		(run.Changes == nil || run.Changes.Files == "")
}

// replaced is a member that was closed with nothing landed. It counts as done
// once every piece written in its place is, and is otherwise decided by the
// Lead Product Manager.
// notDone is each child it holds that is not done, named with it.
func (s *epicStandings) replaced(epic epicscope.Epic, entry epicprogress.Entry, id string, returned, budgetRefuses bool, seen map[string]bool, notDone ...string) (epicMember, error) {
	runs, err := s.runsOf(id)
	if err != nil {
		return epicMember{}, err
	}
	whole, pieces := epicMember{done: true}, 0
	for _, piece := range s.pieces(epic, entry, id, runs, seen) {
		stands, err := s.member(epic, entry, piece, budgetRefuses, seen)
		if err != nil {
			return epicMember{}, err
		}
		pieces++
		whole.done, whole.handed = whole.done && stands.done, whole.handed || stands.handed
		whole.heads = append(whole.heads, stands.heads...)
	}
	if pieces > 0 {
		// What the pieces wait for is said of them.
		return whole, nil
	}
	why := "was closed without its change having landed"
	if returned {
		why = "had its pull request closed unmerged by a person"
	}
	if len(notDone) > 0 {
		named := make([]string, 0, len(notDone))
		for _, child := range notDone {
			named = append(named, s.name(child, ""))
		}
		why += "; the children it holds that are not done: " + strings.Join(named, ", ")
	}
	if waiting := s.waitingDocuments(id); len(waiting) > 0 {
		why += "; its document written and not landed yet: " + strings.Join(waiting, ", ")
	}
	if tie, tied := s.view.Tie(id); tied {
		why += fmt.Sprintf("; it is tied as delivered by %s, whose own landed change is not on its target branch, so the tie counts for nothing", s.name(tie.DeliveredBy, ""))
	}
	return epicMember{waits: []EpicWait{{Owner: MoverProductManager, Says: fmt.Sprintf(
		"%s %s: %sadmit it again, have it replaced, or ask the operator to take it out (yoyo epic remove %s %s --words <text>)", s.name(id, ""), why, s.noFileWay(id), epic.WorkItemID, id)}}}, nil
}

// pieces is each piece in the epic that stands for a member: one that came from
// it, and, where a person closed its pull request, that joined after that. Each
// member is taken once.
func (s *epicStandings) pieces(epic epicscope.Epic, entry epicprogress.Entry, id string, runs []runstate.State, seen map[string]bool) []string {
	seen[id] = true
	var since time.Time
	if len(runs) > 0 {
		if closed := closedUnmerged(runs[0]); closed != nil {
			since = *closed
		}
	}
	items := s.view.Items(epic)
	var pieces []string
	for _, piece := range entry.Joined {
		if piece.From == id && !seen[piece.WorkItemID] && slices.Contains(items, piece.WorkItemID) && piece.At.After(since) {
			pieces = append(pieces, piece.WorkItemID)
		}
	}
	return pieces
}

// piecesAsked is each piece that may join and has not: one still to be judged, and
// one that is a question about scope. A piece that is closed, is in an open
// epic, joined and was taken out, or was left out by a role asks nothing more.
func (s *epicStandings) piecesAsked(epic epicscope.Epic, entry epicprogress.Entry) []EpicWait {
	var waits []EpicWait
	for _, piece := range entry.Pieces {
		id := piece.WorkItemID
		// A finding that did not join is the operator's question, and nothing
		// waits on it (epicjoined.go).
		if s.done(id) || s.gone(id) || epic.TakenOut(id) || entry.LeftOut(id) && !epic.Has(id) || entry.AsksOperator(piece) && !s.view.HasRoomAgain(epic, piece) {
			continue
		}
		// A piece that joined starts no developer on a text nobody decided is inside.
		// The Lead Product Manager owes that decision for each new text.
		if item, read := s.items[id]; read && entry.Has(id) && !epic.Has(id) {
			if why := s.view.TextWait(item); why != "" {
				owner, digest := MoverProductManager, epicprogress.TextDigest(item)
				// The question about scope names its report in why
				// (epicprogress.View.TextWait); the event gives that report too.
				says, asking, step := "starts no developer: "+why, "", "text:"+digest
				if answer, judged := piece.JudgedAs(digest); judged && answer.Asks() {
					asking, step = piece.Question, ""
				}
				if answered, said, ok := s.scopeStep(epic, piece, true); ok {
					owner, says, asking, step = answered, "starts no developer: it "+said, "", ""
				}
				var titled []titledItem
				waits = append(waits, EpicWait{WorkItemID: id, Owner: owner, step: step, report: asking, Says: fmt.Sprintf("%s, made from %s, %s", s.titledName(id, &titled), s.titledName(piece.From, &titled), says), titled: titled})
			}
		}
		if s.inside(id) {
			continue
		}
		owner, says, step, asking := MoverOf(domain.RoleReviewer), "has not been judged yet", "", ""
		reserved, _ := entry.Reservation(piece.Judgment)
		switch {
		case s.view.HasRoomAgain(epic, piece):
			says = "waits to be judged: " + s.view.WhyNotJoined(epic, piece)
		case piece.Outcome != nil:
			outcome := *piece.Outcome
			if outcome.Answer == epicprogress.AnswerLimit {
				outcome.Why = s.view.WhyNotJoined(epic, piece)
			}
			owner, says, asking = MoverProductManager, "is a question about scope and does not start: "+scopeQuestion(outcome)+askedIn(piece.Question), piece.Question
			if answered, said, ok := s.scopeStep(epic, piece, entry.Has(id)); ok {
				owner, says, asking = answered, "does not start: it "+said, ""
			}
		case reserved.Result != nil && reserved.Result.Unknown:
			// Whose step it is, and the report to handle, as for every paid call
			// whose result cannot be known (epicsteps.go).
			var said string
			owner, said = unknownStep(reserved)
			says = "was sent to be judged and has no known answer (" + singleLine(reserved.Result.Says, maxEpicReasonBytes) + "): " + said
			step = "unknown:" + reserved.ID
		}
		var titled []titledItem
		name := s.titledName(id, &titled)
		var from string
		if check, correcting := entry.Correcting(id); correcting && piece.From == epicprogress.FromCheck(check.ID) {
			from = piece.From + " of the whole epic"
		} else {
			from = s.titledName(piece.From, &titled)
		}
		waits = append(waits, EpicWait{WorkItemID: id, Owner: owner, step: step, report: asking, Says: fmt.Sprintf("%s, made from %s, %s", name, from, says), titled: titled})
	}
	return waits
}

// lostCorrection is why the piece written for a correction will not give it, and
// empty where it still may: it was closed before it joined, or a role left it out.
func lostCorrection(entry epicprogress.Entry, piece string, ended func(string) bool) string {
	switch {
	case piece == "":
		return ""
	case entry.LeftOut(piece):
		return "a role decided is out of the epic"
	case !entry.Has(piece) && ended(piece):
		return "was closed before it joined"
	}
	return ""
}

// askedIn names the report that puts a question about scope to the Lead Product
// Manager, which her handling answers, and is empty where none was filed.
func askedIn(question string) string {
	if question == "" {
		return ""
	}
	return fmt.Sprintf("; report %s asks it, and handling that report is the answer", question)
}

// commentsUnknown is each review comment whose judgment was sent and has no known
// answer, which the development manager decides about. Its change request starts
// no repair meanwhile.
// commentsOwed is who owes the next step of each correction a review comment on a
// member's merged pull request owes, until its piece joins: the development
// manager writes the piece, a reviewer session judges whether it joins, and a
// piece judged anything but inside is a question about scope. A piece closed
// before it joined owes the piece again, as for a check (correctionOwed).
func commentsOwed(entry epicprogress.Entry, ended func(string) bool) []EpicWait {
	var waits []EpicWait
	for _, comment := range entry.Comments {
		owed := comment.Owed
		switch {
		case owed == nil || entry.Has(owed.Piece):
		case lostCorrection(entry, owed.Piece, ended) != "":
			waits = append(waits, EpicWait{WorkItemID: comment.Member, Owner: MoverDevelopmentManager, Says: fmt.Sprintf(
				"write the piece that answers the review comment %s on merged pull request #%d of %s, naming that comment, in place of %s, which %s: %s",
				comment.ID, comment.PullRequest, comment.Member, owed.Piece, lostCorrection(entry, owed.Piece, ended), singleLine(owed.Missing, maxEpicReasonBytes))})
		case owed.Piece == "":
			waits = append(waits, EpicWait{WorkItemID: comment.Member, Owner: MoverDevelopmentManager, Says: fmt.Sprintf(
				"write the piece that answers the review comment %s on merged pull request #%d of %s, naming that comment: %s",
				comment.ID, comment.PullRequest, comment.Member, singleLine(owed.Missing, maxEpicReasonBytes))})
		default:
			if piece, asked := entry.Asked(owed.Piece); asked && piece.Outcome != nil && piece.Outcome.Answer != epicprogress.AnswerInside {
				waits = append(waits, EpicWait{WorkItemID: comment.Member, Owner: MoverProductManager, Says: fmt.Sprintf("the correction owed by the review comment %s waits on the question about scope its piece %s is", comment.ID, owed.Piece)})
				continue
			}
			waits = append(waits, EpicWait{WorkItemID: comment.Member, Owner: MoverOf(domain.RoleReviewer), Says: fmt.Sprintf("judge whether the piece %s, written for the review comment %s, joins the epic", owed.Piece, comment.ID)})
		}
	}
	return waits
}

func commentsUnknown(entry epicprogress.Entry) []EpicWait {
	var waits []EpicWait
	for _, comment := range entry.Comments {
		if reserved, _ := entry.Reservation(comment.Judgment); comment.Outcome == nil && reserved.Result != nil && reserved.Result.Unknown {
			// Whose step it is, and the report to handle, as for every paid call
			// whose result cannot be known (epicsteps.go).
			owner, said := unknownStep(reserved)
			waits = append(waits, EpicWait{WorkItemID: comment.Member, Owner: owner, step: "unknown:" + reserved.ID, Says: fmt.Sprintf(
				"the change request %s on pull request #%d of %s was sent to be judged against the epic and has no known answer (%s), so no repair answers it: %s",
				comment.ID, comment.PullRequest, comment.Member, singleLine(reserved.Result.Says, maxEpicReasonBytes), said)})
		}
	}
	return waits
}

// scopeStep is whose step a piece waits on once the Lead Product Manager has
// answered the question about scope its latest judgment put to her, and what it
// says; ok is false until she has. Where her handling recorded that only the
// operator can act, the harness asks him, and the step is his, as the ownership
// registry resolves it: a piece that never joined, joined is false, is offered
// the add, and one that joined the add or the remove. Otherwise the development
// manager rewrites the piece. An edit seen after her answer then waits to be
// judged, or, for a piece that joined, is hers to decide as any new text of one is.
func (s *epicStandings) scopeStep(epic epicscope.Epic, piece epicprogress.Piece, joined bool) (owner Mover, says string, ok bool) {
	answer := piece.Answered
	if piece.Outcome == nil || !piece.Outcome.Answer.Asks() || answer == nil {
		return "", "", false
	}
	if answer.Operator != "" {
		owner = resolved(Attention{Kind: AttentionOperatorAction, OperatorAction: &OperatorAction{Needs: answer.Says, Reason: answer.Operator, ReportID: piece.Question}}).Ownership.Owner
		question := epicprogress.OperatorQuestion{Joined: joined}
		if answer.Asked != nil {
			question = *answer.Asked
		}
		asked := "the operator is asked"
		if answer.Asked != nil {
			asked += " in " + answer.Asked.Report
		}
		return owner, fmt.Sprintf("was judged not to be asked for by the epic, and the Lead Product Manager's answer to %s names the operator (%s); %s, and answers with `%s`",
			piece.Question, singleLine(answer.Says, maxEpicReasonBytes), asked, strings.Join(question.Offers(epic.WorkItemID, piece.WorkItemID), "` or `")), true
	}
	if item, read := s.items[piece.WorkItemID]; read {
		digest := epicprogress.TextDigest(item)
		if _, judged := piece.JudgedAs(digest); !judged {
			if joined {
				return "", "", false
			}
			if at, seen := piece.SeenAt(digest); !seen || !at.Before(answer.At) {
				return MoverOf(domain.RoleReviewer), fmt.Sprintf("was rewritten after the Lead Product Manager answered %s, and its new text waits to be judged", piece.Question), true
			}
		}
	}
	then := "and the first edit after her answer is judged again"
	if joined {
		then = "saying in `epic_why` why it is inside the epic"
	}
	return MoverDevelopmentManager, fmt.Sprintf("was judged not to be asked for by the epic, and the Lead Product Manager answered %s: rewrite it to fit, %s", piece.Question, then), true
}

func scopeQuestion(outcome epicprogress.Outcome) string {
	why := singleLine(outcome.Why, maxEpicReasonBytes)
	switch outcome.Answer {
	case epicprogress.AnswerOutside:
		return "it asks for more than the epic's description (" + why + ")"
	case epicprogress.AnswerCannotTell:
		return "whether the epic's description asks for it cannot be told (" + why + ")"
	default:
		return why
	}
}

// waitsOnItems is a member held by other items: those outside the epic, on it or
// on an item it was broken out of, and nothing where they are all inside, which
// it marks as held by a member.
func (s *epicStandings) waitsOnItems(epic epicscope.Epic, id string) epicMember {
	inside := s.view.Items(epic)
	var member epicMember
	wait := func(on string) {
		if on != epic.WorkItemID && slices.Contains(inside, on) && !s.done(on) {
			member.onMember = true
		}
		if on != epic.WorkItemID && !slices.Contains(inside, on) && !s.done(on) {
			member.waits = append(member.waits, EpicWait{Owner: MoverNobody, link: true, Says: fmt.Sprintf("%s waits for %s, which is not in this epic.", s.name(id, ""), s.name(on, ""))})
		}
	}
	seen := map[string]bool{}
	for above := id; above != "" && !seen[above]; above = s.items[above].DecomposedFrom() {
		seen[above] = true
		for _, on := range s.items[above].WaitingOn(s.unfinished) {
			wait(on)
		}
	}
	for child, item := range s.items {
		if item.DecomposedFrom() == id {
			wait(child)
		}
	}
	slices.SortFunc(member.waits, func(a, b EpicWait) int { return strings.Compare(a.Says, b.Says) })
	return member
}

// carriedByConversation is a member the tracker holds for a role's conversation,
// read as step 1 of "The steps that needed a record" says
// (docs/designs/epic-mode-design.md, section 9). While a piece broken out of it, or an
// item it or an item it was broken out of depends on through a blocking link,
// is unfinished, it waits on that work, owned by nobody, so it is no role's
// step and wakes no pass. Once all of that is finished, a member with at least
// one piece is the Lead Product Manager's to close, whichever role's
// conversation holds it, because closing an item is hers; any other member goes
// back to the role whose conversation holds it, carrier.
func (s *epicStandings) carriedByConversation(epic epicscope.Epic, id string, carrier Mover) epicMember {
	inside := s.view.Items(epic)
	var member epicMember
	var pieces, open []string
	for child, item := range s.items {
		if item.DecomposedFrom() == id {
			pieces = append(pieces, child)
			if !s.done(child) {
				open = append(open, child)
			}
		}
	}
	slices.Sort(open)
	if len(open) > 0 {
		named := make([]string, 0, len(open))
		for _, piece := range open {
			named = append(named, s.name(piece, ""))
			member.onMember = member.onMember || slices.Contains(inside, piece)
		}
		member.waits = append(member.waits, EpicWait{Owner: MoverNobody, link: true, Says: fmt.Sprintf(
			"%s waits for the pieces broken out of it that are not finished: %s. No role has a step on it until they are.", s.name(id, ""), strings.Join(named, ", "))})
	}
	member.waits = append(member.waits, s.waitsOnUnfinished(id, "and no role has a step on it until that is finished", open...)...)
	if len(member.waits) > 0 {
		return member
	}
	if len(pieces) > 0 {
		return epicMember{waits: []EpicWait{s.wait(id, MoverProductManager, "close",
			"has every piece broken out of it finished, and is the %s's to close once those pieces together do what it asked", domain.RoleProductManager.Title())}}
	}
	return epicMember{waits: []EpicWait{s.wait(id, carrier, "", "%s", epicHoldSays[backlog.HeldByConversation])}}
}

// waitsOnUnfinished is what holds a member the queue could not explain, where
// it waits on unfinished work: each item it, or an item it was broken out of,
// depends on, named with its state. The queue reads a dependency against the
// backlog alone, so work somebody has claimed, which has left the backlog, is
// what it cannot see; the standing has read the claimed work too. Nothing is
// returned where nothing it depends on is unfinished, which is the only case
// where why the tracker does not offer it is still unknown. then is what each
// wait says follows once that work is finished, and an item in already is left
// out, because the caller has named it another way.
func (s *epicStandings) waitsOnUnfinished(id, then string, already ...string) []EpicWait {
	var waits []EpicWait
	named := map[string]bool{}
	for _, on := range already {
		named[on] = true
	}
	seen := map[string]bool{}
	for above := id; above != "" && !seen[above]; above = s.items[above].DecomposedFrom() {
		seen[above] = true
		for _, on := range s.items[above].WaitingOn(s.unfinished) {
			if named[on] || on == id || s.done(on) {
				continue
			}
			named[on] = true
			through := ""
			if above != id {
				through = ", through " + s.name(above, "") + ", which it was broken out of,"
			}
			waits = append(waits, EpicWait{Owner: MoverNobody, link: true, Says: fmt.Sprintf("%s waits%s for %s, which is %s, %s.",
				s.name(id, ""), through, s.name(on, ""), beads.StatusWords(s.statusOf(above, on)), then)})
		}
	}
	slices.SortFunc(waits, func(a, b EpicWait) int { return strings.Compare(a.Says, b.Says) })
	return waits
}

// offeredOnceFinished is what follows for a member a run carries once the work
// it waits on is finished.
const offeredOnceFinished = "and is offered once that is finished"

// statusOf is the tracker status of the item on, which the item from depends
// on: the item's own where it was read, and otherwise what the dependency
// carried.
func (s *epicStandings) statusOf(from, on string) string {
	if item, read := s.items[on]; read && item.Status != "" {
		return item.Status
	}
	for _, dependency := range s.items[from].Dependencies {
		if dependency.ID == on {
			return dependency.Status
		}
	}
	return ""
}

// stoppageOwner is who decides about a stopped run: whoever the attention line
// names for it, where it was passed on, and otherwise the owner given.
func (s *epicStandings) stoppageOwner(id string, otherwise Mover) Mover {
	for _, entry := range s.needs {
		if entry.WorkItemID == id && (entry.Kind == AttentionProductDecision || entry.Kind == AttentionOperatorAction && entry.OperatorAction != nil && entry.OperatorAction.RunID != "") {
			return entry.Ownership.Owner
		}
	}
	return otherwise
}

// questions is each unanswered question that names an item: one put to the
// operator, a directive, a decision, or a question between roles.
func (s *epicStandings) questions(id string) []EpicWait {
	var waits []EpicWait
	ask := func(owner Mover, step, what string) {
		waits = append(waits, s.wait(id, owner, step, "%s", what))
	}
	for _, entry := range s.needs {
		switch {
		case entry.Kind == AttentionConcern && entry.Concern != nil && namesItem(id, entry.Concern.Subject, entry.Concern.Detail, entry.Concern.Question):
			ask(entry.Ownership.Owner, "", "has a question with no answer: "+singleLine(entry.Concern.Question, maxRefusalBytes))
		case entry.Kind == AttentionDirective && entry.Directive != nil && len(entry.Directive.Scope) > 0 && entry.Directive.Affects(id):
			ask(entry.Ownership.Owner, "directive", "has a directive that is not settled: "+singleLine(entry.Directive.Unresolved, maxRefusalBytes))
		case entry.Kind == AttentionProductDecision && entry.WorkItemID == id:
			ask(entry.Ownership.Owner, "stoppage", "has a decision to make about its stopped run "+entry.ID)
		case entry.Kind == AttentionHumanGate && entry.HumanGate != nil && entry.WorkItemID == id:
			ask(entry.Ownership.Owner, "person", epicHoldSays[backlog.HeldForAGate]+": "+singleLine(entry.HumanGate.Statement+entry.HumanGate.Unreadable, maxRefusalBytes))
		}
	}
	// A question between roles holds the item while it is open, unless every work
	// item it names is closed: what it was asked about is finished, maintenance
	// closes it on its next sweep (exchange.Conductor.SettleItemsClosed), and the
	// same rule is read here so status does not show it, and no role is woken for
	// it, in the meantime. An open one waits on whoever can move it: the role that
	// answers while its latest round is not back, and the role that asked once that
	// round came back, answered or failed, because nothing asks it again on its own
	// and only the asker can ask again or close it.
	for _, asked := range s.exchanges {
		if !asked.Open() || !namesItem(id, questionsOf(asked)...) || s.settledByItems(asked) {
			continue
		}
		step := "exchange:" + asked.ID
		question := singleLine(asked.Question, maxRefusalBytes)
		round, back := asked.CameBack()
		switch {
		case !back:
			ask(MoverOf(asked.Answerer.Role), step, "has a question between roles that is not answered: "+question)
		case strings.TrimSpace(round.Answer) == "":
			ask(MoverOf(asked.Asker.Role), step, fmt.Sprintf("has a question between roles, %s, whose round %d came back from the %s with no answer (%s): the %s asks again or closes it: %s",
				asked.ID, round.Number, asked.Answerer.Role.Title(), singleLine(round.Problem, maxRefusalBytes), asked.Asker.Role.Title(), question))
		default:
			ask(MoverOf(asked.Asker.Role), step, fmt.Sprintf("has a question between roles, %s, that the %s answered and nobody closed: the %s asks again or closes it: %s",
				asked.ID, asked.Answerer.Role.Title(), asked.Asker.Role.Title(), question))
		}
	}
	return waits
}

// settledByItems is an open question between roles every work item of which the
// tracker listing holds as closed, by the rule maintenance closes it on
// (exchange.Exchange.SettledByItems). A listing that could not be read settles
// nothing.
func (s *epicStandings) settledByItems(asked exchange.Exchange) bool {
	if !s.readable {
		return false
	}
	prefixes := s.trackerPrefixes()
	statuses := map[string]string{}
	for _, id := range asked.NamedItems(prefixes...) {
		// An id the listing does not hold is a word shaped like one, which the
		// rule reads as an empty status.
		statuses[id] = s.items[id].Status
	}
	_, settled := asked.SettledByItems(prefixes, statuses)
	return settled
}

// trackerPrefixes is the tracker's id prefixes as the configuration names them,
// or, where the reading was given none, each prefix the listing's own ids carry.
func (s *epicStandings) trackerPrefixes() []string {
	if len(s.prefixes) > 0 {
		return s.prefixes
	}
	var found []string
	for id := range s.items {
		base, _, _ := strings.Cut(id, ".")
		if at := strings.LastIndex(base, "-"); at > 0 && !slices.Contains(found, base[:at]) {
			found = append(found, base[:at])
		}
	}
	slices.Sort(found)
	s.prefixes = found
	return found
}

// questionsOf is every question an exchange between roles asked.
func questionsOf(asked exchange.Exchange) []string {
	said := []string{asked.Question}
	for _, round := range asked.Rounds {
		said = append(said, round.Question)
	}
	return said
}

// namesItem reports a text that names the item, and not one its identifier only
// begins.
func namesItem(id string, texts ...string) bool {
	whole := regexp.MustCompile(`(^|[^\w.-])` + regexp.QuoteMeta(id) + `($|[^\w.-]|\.($|[^\w]))`)
	return slices.ContainsFunc(texts, whole.MatchString)
}

// suggestions counts the unfinished items outside the open epics that were
// admitted from a report filed during one of them.
func (f epicFacts) suggestions(sources Sources) (int, string) {
	reports, handlings, problem := readPile(sources)
	if problem != "" {
		return 0, problem
	}
	during, admitted := map[string]bool{}, map[string]bool{}
	for _, reported := range reports {
		during[reported.ID] = reported.DuringEpic != "" && f.isOpenEpic(reported.DuringEpic)
	}
	for _, handling := range handlings {
		for _, request := range handling.Requests {
			admitted[request.Admitted] = admitted[request.Admitted] || during[handling.ReportID]
		}
	}
	counted := 0
	for id, item := range f.items {
		if (during[item.Origin.Report] || admitted[id]) && !f.done(id) && !f.inside(id) && !f.isOpenEpic(id) {
			counted++
		}
	}
	return counted, ""
}

// blockersAsked is each open item outside the epic that a scheduler pass found
// could block a member, and asked the Lead Product Manager about, while it stays
// open and outside: it starts nothing and joins nothing, and her answer is the
// next step (docs/designs/epic-mode-design.md, section 5, "An item outside
// the epic that could block a member"). One a role has left out since is decided.
func (s *epicStandings) blockersAsked(epic epicscope.Epic, entry epicprogress.Entry) []EpicWait {
	var waits []EpicWait
	for _, blocker := range entry.Blockers {
		id := blocker.WorkItemID
		if s.done(id) || s.gone(id) || entry.LeftOut(id) || slices.ContainsFunc(s.view.Holders(id), func(holder epicscope.Epic) bool { return holder.WorkItemID == epic.WorkItemID }) {
			continue
		}
		var titled []titledItem
		waits = append(waits, EpicWait{WorkItemID: blocker.Member, Owner: MoverProductManager, report: blocker.Report, Says: fmt.Sprintf(
			"%s is open outside the epic and could block %s (%s), so it waits on the Lead Product Manager's answer to report %s; it starts nothing, and `yoyo epic add %s %s` adds it",
			s.titledName(id, &titled), s.titledName(blocker.Member, &titled), blocker.Link, blocker.Report, epic.WorkItemID, id), titled: titled})
	}
	return waits
}
