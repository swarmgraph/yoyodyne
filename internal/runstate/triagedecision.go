package runstate

// What the development manager decided about one stoppage, as a record rather
// than as prose.
//
// The counters beside this have always said how much triage spent on an item,
// and that is not the same thing as what it decided. A spent re-run says a
// decision was made; it does not say which stoppage it was about, who recorded
// it, or what the argument was. Those lived in the item's notes, which is prose
// nothing reads, so the harness that carried a decision out had to be handed the
// reasoning again — as words on a command line, attributed to a role that never
// saw them. A run could therefore carry a development-manager attribution nobody
// in that role wrote, which is exactly what
// `selected-work-passes-intake-and-records-why` exists to make impossible.
//
// So the decision is written where the budget it spends is written: on the
// item's own counter record, under the same lock and in the same update, at the
// moment the development manager's conversation records it. The verb that
// carries a decision out reads it from here and takes no words from anybody.
//
// One decision stands per stopped run. A run is decided about as one thing, so a
// later decision about the same run supersedes the earlier one rather than
// standing beside it: what a reader and a carry-out both need is the decision
// that holds now. What that leaves is a record bounded by the runs an item has
// had, which is bounded in turn by every cap the counters enforce.
//
// The one exception is a wait that names nothing to wait on, recorded through
// the conversation over a repair or re-run that is still to be carried out: that
// decision is what is being waited for, so it stays standing
// (Store.RecordTriageDecision).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// The decisions triage may record. They are the development manager's own
// vocabulary, declared here because this is where a decision becomes durable:
// the conversation that records one and the action that carries one out are two
// packages, and a word each of them spelled for itself is a word they could
// spell differently.
const (
	// TriageDecisionRepair hands the item another bounded go at the change it
	// already has.
	TriageDecisionRepair = "repair"
	// TriageDecisionRerun runs the item again from the start.
	TriageDecisionRerun = "rerun"
	// TriageDecisionRescope splits what was out of scope into a child of the item.
	TriageDecisionRescope = "rescope"
	// TriageDecisionRearm repeats an authorized merge request the forge dropped.
	TriageDecisionRearm = "rearm"
	// TriageDecisionWait is the decision that nothing is to be done yet.
	TriageDecisionWait = "wait"
	// TriageDecisionEscalate hands the entry up the escalation ladder: to the
	// role it names, or to the operator for a reason on the closed list
	// (`docs/designs/ownership-and-the-operator.md`).
	TriageDecisionEscalate = "escalate"
	// TriageDecisionStop stops a run still in flight whose work the development
	// manager has decided is superseded, narrowed, or mis-launched. It is the one
	// decision about a run that has not stopped: the harness asks the run to stop
	// exactly as the operator's stop does, at its next boundary with its change
	// preserved, and the stoppage that leaves is already decided.
	TriageDecisionStop = "stop"
	// TriageDecisionProceed lets a run in flight finish. It answers the Lead
	// Product Manager's decision that the run's item is superseded, narrowed, or
	// to be retired, where the development manager judges the run worth finishing
	// anyway: nothing is asked of the run, and the decision is the record that she
	// looked and chose not to stop it. Like a stop, it decides no stoppage.
	TriageDecisionProceed = "proceed"
	// TriageDecisionRetireRaise ends an item a role raised as unmeetable where the
	// item's owner amended it so that what the raising run left is moot: the item
	// goes back to the queue to be started from the target branch, and nothing
	// lifts the raising run's change into the run that does it. It answers a raise
	// and nothing else — a stopped run has no raise to retire — and it spends
	// nothing, because it buys no attempt.
	TriageDecisionRetireRaise = "retire-raise"
	// TriageDecisionRetireKeptChange clears the kept change of a run whose work
	// item is closed: the harness closes the run's pull request at its next
	// maintenance pass and keeps its branch
	// (docs/designs/clearing-leftovers-of-finished-work.md, section 1). It spends
	// nothing and starts no run; the harness does the same by itself once the
	// item has been closed a week, so this is how she clears one sooner.
	TriageDecisionRetireKeptChange = "retire-kept-change"
	// TriageDecisionStart starts one ready item that has never had a run, into
	// the next free developer slot, without the scheduler's listing of ready
	// work. It is the one decision keyed by an item rather than a stop, and it is
	// kept on the item's record apart from the decisions about its runs
	// (startdecision.go; docs/designs/starting-an-item-directly.md).
	TriageDecisionStart = "start"
	// TriageDecisionCauseCleared settles a start failure whose cause the
	// development manager judges has cleared: a run that died before it took its
	// item, or an attempt that never became a run. It uses up none of the item's
	// limits, starts nothing, releases nothing, and is not written to the item's
	// record of what triage spent and decided, because nothing carries it out. It
	// settles the entry for good, and the item waits for its ordinary turn in the
	// pull (docs/designs/stopped-runs-design.md, section 5).
	TriageDecisionCauseCleared = "cause-cleared"
)

// TriageDecisionVocabulary lists the decisions in the order the development
// manager's contract states them, so a refusal names exactly what was available.
func TriageDecisionVocabulary() []string {
	return []string{
		TriageDecisionRepair, TriageDecisionRerun, TriageDecisionRescope,
		TriageDecisionRearm, TriageDecisionWait, TriageDecisionEscalate,
		TriageDecisionStop, TriageDecisionProceed, TriageDecisionRetireRaise,
		TriageDecisionRetireKeptChange, TriageDecisionStart, TriageDecisionCauseCleared,
	}
}

// CauseClearedAnswers names the two kinds of entry a cause-cleared decision
// answers, for every refusal that has to say so.
const CauseClearedAnswers = "a run that died before it took its item, or an attempt that never became a run"

// CauseClearedRefusal says why a cause-cleared decision cannot answer the run
// whose record this is, or nothing where it can. It answers only a run that
// died before it took its item, and only one that holds nothing: a run that took
// its item, or was raised as unmeetable, is another kind of entry, and one that
// still holds the item's claim or a developer slot, or whose record says a
// change was kept, is refused naming what it holds, so the decision that deals
// with that is taken instead.
func CauseClearedRefusal(state State) string {
	run := state.RunID
	notThatKind := func(why string) string {
		return fmt.Sprintf("run %s %s, and %q answers only %s", run, why, TriageDecisionCauseCleared, CauseClearedAnswers)
	}
	var holds []string
	if state.WorkItemClaimedAt != nil {
		holds = append(holds, "the item's claim")
	}
	if state.HoldsDeveloperSlot() {
		holds = append(holds, "a developer slot")
	}
	switch {
	case state.Escalated():
		return notThatKind("raised its item as one that cannot be met as it stands")
	case state.Status.InFlight() && len(holds) > 0:
		return fmt.Sprintf("run %s is still in flight and holds %s, so %q cannot settle it; it answers only %s", run, strings.Join(holds, " and "), TriageDecisionCauseCleared, CauseClearedAnswers)
	case state.Status.InFlight():
		return notThatKind("is still in flight")
	case state.Status != StatusFailed:
		return notThatKind(fmt.Sprintf("ended %s rather than dying before it took its item", state.Status))
	case state.WorkItemClaimedAt != nil || strings.TrimSpace(state.Blocker) != "":
		return notThatKind("took its item and stopped on it")
	}
	var kept []string
	if worktree := strings.TrimSpace(state.WorktreePath); worktree != "" && !state.WorktreeRemoved {
		kept = append(kept, "its worktree "+worktree)
	}
	if stop, stopped := state.CurrentStop(); stopped && stop.Kept {
		kept = append(kept, "a kept change")
	}
	if len(kept) > 0 {
		return fmt.Sprintf("run %s died before it took its item, but its record says it holds %s, so %q cannot settle it: take the decision that deals with what it holds", run, strings.Join(kept, " and "), TriageDecisionCauseCleared)
	}
	return ""
}

// The bounds one decision is held to. The reasoning is the whole of what makes a
// decision answerable later and is bounded like an override's; the role and the
// conversation are identifiers rather than arguments.
const (
	MaxTriageDecisionReasonBytes       = 4 << 10
	MaxTriageDecisionByBytes           = 256
	MaxTriageDecisionConversationBytes = 256
	MaxTriageDecisionSupersededBytes   = 256
)

// MaxTriageDecisions bounds how many stoppages one item's record carries
// decisions about. One decision stands per run, so reaching it would take an
// item more runs than every cap here permits between them.
const MaxTriageDecisions = 64

// TriageDecision is one decision the development manager recorded about one
// stopped run.
//
// Every field is required, which is the point of the record: a decision nobody
// is named for, or one that names no stoppage, is exactly the prose this exists
// to replace. Who recorded it and where are what make the attribution on a run
// citable — a re-run says which conversation and which turn decided it, and a
// reader can go and find that turn.
type TriageDecision struct {
	// Decision is the word from the vocabulary above.
	Decision string `json:"decision"`
	// RunID is the stopped run whose docket entry this settles. It is what makes
	// the record one per stoppage rather than one per item: an item decided about
	// twice was decided about twice, and each decision is about its own run.
	RunID string `json:"run_id"`
	// Reason is the development manager's own reasoning, in its own words. It is
	// what a carry-out records as why the run it starts exists, so it is kept
	// verbatim rather than summarized.
	Reason string `json:"reason"`
	// DecidedBy is the role that recorded it. It is written down rather than
	// assumed, because the whole value of the record is that the attribution on a
	// run is read from something the role itself wrote.
	DecidedBy string `json:"decided_by"`
	// Conversation and Turn are where it was recorded, which is what a citation
	// points at: an attribution naming neither is one nobody can go and check.
	Conversation string    `json:"conversation"`
	Turn         int       `json:"turn"`
	DecidedAt    time.Time `json:"decided_at"`
	// Rounds is what a repair decision reserved of the item's round budget when
	// it was recorded: the grant as the cap left it. It is written by the grant
	// and by nothing else, so every other decision carries zero, and it is what a
	// decision that supersedes the repair releases — the rounds this reservation
	// promised and the item never spent. A repair recorded before this was kept
	// carries zero too, and superseding it releases whatever the item stands
	// committed to beyond what it has cost, which is the one reservation such a
	// record can be holding.
	Rounds int `json:"rounds,omitempty"`
	// Truncated says the round cap cut this decision's grant below what the
	// project configured a grant to be worth, so Rounds is what the cap had room
	// for. It is written beside Rounds and by the same grant, so a carry-out can
	// say whether the grant it carries out was the one cut rather than whether
	// any grant on the item ever was.
	Truncated bool `json:"truncated,omitempty"`
	// SupersededBy is the work item that supersedes the stopped run's work, on a
	// stop decision where there is one. It is taken by that decision and by no
	// other: what a stop answers is why the run should not go on, and the item
	// doing the work instead is the half of that a reader goes looking for.
	SupersededBy string `json:"superseded_by,omitempty"`
	// WaitsOn is the admitted work item a wait decision depends on, where the
	// development manager named one. It is taken by that decision and by no
	// other, and it is what tells a stoppage waiting on named work apart from one
	// nobody has decided about wherever held work is counted.
	WaitsOn string `json:"waits_on,omitempty"`
	// EscalatedTo is the role an escalate decision handed the entry to: the Lead
	// Product Manager on the item's intent, or the architect on its design. It is
	// empty on an escalation to the operator, which carries OperatorReason
	// instead, and on every other decision.
	EscalatedTo domain.AgentRole `json:"escalated_to,omitempty"`
	// OperatorReason is the closed-list reason an escalation to the operator was
	// made for. An escalation recorded before the list was enforced carries none.
	OperatorReason ownership.OperatorReason `json:"operator_reason,omitempty"`
	// Credential says which secret or account an escalation to the operator
	// under "credential" needs (ownership.CheckCredential). One recorded before
	// that had to be said carries none.
	Credential *ownership.Credential `json:"credential,omitempty"`
	// Hand is the capability the harness lacks, on an escalation that hands the
	// operator's keyboard her own decision rather than a decision of his: a cap
	// crossing past the ones she may record herself is the case today. It is
	// taken instead of OperatorReason, never beside it, and the finding it makes
	// stays hers (ownership.HandNeeds).
	Hand ownership.HandNeed `json:"hand,omitempty"`
	// Replaces is the re-run this decision took the place of while the harness
	// had not yet started it, and what became of the re-run allowance that re-run
	// spent. It is written by the store when the decision is recorded and by
	// nothing else (TriageStore.settleReplacedRerun); every other decision
	// carries none.
	Replaces *TriageReplacement `json:"replaces,omitempty"`
	// Answer, where the caller supplies it, says the decision answers the stop
	// of a run that has a run record, and is to be kept on that record rather
	// than in this one's list of decisions (stopdecisionspend.go). It is never
	// written to this record.
	Answer *StopAnswer `json:"-"`
}

// RecordKey is the stopped run the decision is about, which the record holds
// one decision for (recordjson.Keyed).
func (d TriageDecision) RecordKey() string { return d.RunID }

// What became of the re-run allowance a replaced re-run had spent.
const (
	// RerunAllowanceGivenBack is a re-run replaced by a decision that is not a
	// re-run: the allowance it spent was returned to the item.
	RerunAllowanceGivenBack = "given back"
	// RerunAllowanceCarriedOver is a re-run replaced by another re-run of the same
	// stopped run: the new decision is the same re-run decided again, and it stands
	// on the allowance the first one spent rather than spending a second.
	RerunAllowanceCarriedOver = "carried over"
)

// TriageReplacement is the re-run decision a later decision replaced before the
// harness started it. A re-run spends the item's re-run allowance when it is
// decided, and one nobody started bought nothing, so the allowance is not left
// spent on it: the record says which re-run that was and where its allowance
// went, so a reader of the item's budget can see why it reads lower than the
// re-runs decided.
type TriageReplacement struct {
	Decision  string    `json:"decision"`
	DecidedAt time.Time `json:"decided_at"`
	DecidedBy string    `json:"decided_by,omitempty"`
	Allowance string    `json:"allowance"`
}

func (r TriageReplacement) validate() error {
	var problems []error
	if r.Decision != TriageDecisionRerun {
		problems = append(problems, fmt.Errorf("a replacement names the re-run it replaced, and this one names %q", r.Decision))
	}
	if r.DecidedAt.IsZero() {
		problems = append(problems, errors.New("a replacement says when the re-run it replaced was decided"))
	}
	if r.Allowance != RerunAllowanceGivenBack && r.Allowance != RerunAllowanceCarriedOver {
		problems = append(problems, fmt.Errorf("%q is not what became of a re-run allowance; it is %q or %q", r.Allowance, RerunAllowanceGivenBack, RerunAllowanceCarriedOver))
	}
	return errors.Join(problems...)
}

// Says is the replacement in a sentence, for whoever reads the item's record.
func (r TriageReplacement) Says() string {
	if r.Allowance == RerunAllowanceCarriedOver {
		return fmt.Sprintf("replaces the re-run decided at %s, which the harness had not started; this re-run stands on the allowance that one spent", LocalStamp(r.DecidedAt))
	}
	return fmt.Sprintf("replaces the re-run decided at %s, which the harness had not started; the re-run allowance it spent was given back", LocalStamp(r.DecidedAt))
}

// EscalatesToOperator reports an escalate decision that handed the entry to the
// operator rather than to a role.
func (d TriageDecision) EscalatesToOperator() bool {
	return d.Decision == TriageDecisionEscalate && d.EscalatedTo == ""
}

// EscalatesToLeadProductManager reports an escalate decision that handed the
// entry to the Lead Product Manager. While it stands it holds the item, and her
// answer on the item hands the stop back to the development manager
// (orchestrator's Docketer.ReturnAnsweredEscalations).
func (d TriageDecision) EscalatesToLeadProductManager() bool {
	return d.Decision == TriageDecisionEscalate && d.EscalatedTo == domain.RoleProductManager
}

// Validate reports every contract violation in the decision at once.
func (d TriageDecision) Validate() error {
	var problems []error
	if IsRecoveryStopDecision(d.Decision) {
		// run.recover's continue and finish-merge are recorded only on the run's
		// own record, as a decision on the stop they answer.
		if d.Answer == nil {
			problems = append(problems, fmt.Errorf("%q is a run.recover action, recorded only on the run's own record as a decision on the stop it answers", d.Decision))
		}
	} else if err := validTriageDecision(d.Decision); err != nil {
		problems = append(problems, err)
	}
	switch run := strings.TrimSpace(d.RunID); {
	case d.Decision == TriageDecisionStart:
		if _, keyed := StartDecisionItem(run); !keyed {
			problems = append(problems, fmt.Errorf("a %q decision is keyed %q followed by the item it starts, and this one is keyed %q", TriageDecisionStart, startDecisionKeyPrefix, d.RunID))
		}
	case run == "":
		problems = append(problems, errors.New("a triage decision names the stopped run it is about"))
	case !ValidRunID(run):
		problems = append(problems, fmt.Errorf("%q is not a run identifier; a triage decision names the run its docket entry is about", d.RunID))
	}
	switch reason := strings.TrimSpace(d.Reason); {
	case reason == "":
		problems = append(problems, errors.New("a triage decision records the reasoning it was made on, which is what a carry-out records as why the run it starts exists"))
	case len(reason) > MaxTriageDecisionReasonBytes:
		problems = append(problems, fmt.Errorf("the decision reason is %d bytes, limit is %d", len(reason), MaxTriageDecisionReasonBytes))
	}
	switch by := strings.TrimSpace(d.DecidedBy); {
	case by == "":
		problems = append(problems, errors.New("a triage decision names the role that recorded it; one nobody is named for is what this record exists to replace"))
	case len(by) > MaxTriageDecisionByBytes:
		problems = append(problems, fmt.Errorf("the deciding role is %d bytes, limit is %d", len(by), MaxTriageDecisionByBytes))
	}
	switch conversation := strings.TrimSpace(d.Conversation); {
	case conversation == "":
		problems = append(problems, errors.New("a triage decision names the conversation it was recorded in, which is what an attribution citing it points at"))
	case len(conversation) > MaxTriageDecisionConversationBytes:
		problems = append(problems, fmt.Errorf("the conversation is %d bytes, limit is %d", len(conversation), MaxTriageDecisionConversationBytes))
	}
	if d.Turn < 0 {
		problems = append(problems, fmt.Errorf("turn %d is not a turn", d.Turn))
	}
	if d.Rounds < 0 {
		problems = append(problems, fmt.Errorf("%d reserved round(s) is not a reservation", d.Rounds))
	}
	if d.Rounds > 0 && d.Decision != TriageDecisionRepair {
		problems = append(problems, fmt.Errorf("a %q decision reserves no rounds, and this one records %d", d.Decision, d.Rounds))
	}
	if d.Truncated && d.Rounds < 1 {
		problems = append(problems, errors.New("a decision whose grant the round cap cut records the rounds it was cut to"))
	}
	switch superseded := strings.TrimSpace(d.SupersededBy); {
	case superseded == "":
	case d.Decision != TriageDecisionStop:
		problems = append(problems, fmt.Errorf("only a %q decision names the item that supersedes a run, and this one is %q", TriageDecisionStop, d.Decision))
	case len(superseded) > MaxTriageDecisionSupersededBytes:
		problems = append(problems, fmt.Errorf("the superseding item is %d bytes, limit is %d", len(superseded), MaxTriageDecisionSupersededBytes))
	}
	switch waitsOn := strings.TrimSpace(d.WaitsOn); {
	case waitsOn == "":
	case d.Decision != TriageDecisionWait:
		problems = append(problems, fmt.Errorf("only a %q decision names the work item it waits on, and this one is %q", TriageDecisionWait, d.Decision))
	case len(waitsOn) > MaxTriageDecisionSupersededBytes:
		problems = append(problems, fmt.Errorf("the item waited on is %d bytes, limit is %d", len(waitsOn), MaxTriageDecisionSupersededBytes))
	}
	if err := escalationProblems(d.Decision, d.EscalatedTo, d.OperatorReason, d.Hand); err != nil {
		problems = append(problems, err)
	}
	if d.Replaces != nil {
		if err := d.Replaces.validate(); err != nil {
			problems = append(problems, err)
		}
	}
	if d.DecidedAt.IsZero() {
		problems = append(problems, errors.New("a triage decision records when it was made"))
	}
	return errors.Join(problems...)
}

// escalationProblems refuses whom a decision escalates to where the decision is
// not an escalation, or names more than one of a role, the operator's reason
// and the hand, or names one that is not on its closed list. The item's triage
// record and the run's record hold a decision to the same rule.
func escalationProblems(decision string, to domain.AgentRole, reason ownership.OperatorReason, hand ownership.HandNeed) error {
	switch {
	case to == "" && reason == "" && hand == "":
	case strings.TrimSpace(decision) != TriageDecisionEscalate:
		return fmt.Errorf("only a %q decision names whom it escalates to, and this one is %q", TriageDecisionEscalate, decision)
	case to != "" && reason != "":
		return fmt.Errorf("an escalation to the %s carries no operator reason; that is for an escalation to the operator", to.Title())
	case to != "" && hand != "":
		return fmt.Errorf("an escalation to the %s carries no hand; that is for her own decision handed to the operator's keyboard", to.Title())
	case reason != "" && hand != "":
		return errors.New("an escalation gives the operator a reason of his own or hands him her decision, and this one does both")
	case hand != "":
		return hand.CheckStored()
	case to != "" && !slices.Contains(ownership.EscalatesTo(domain.RoleDevelopmentManager), to):
		return fmt.Errorf("%q is not a role triage escalates to", to)
	case reason != "":
		return reason.Check()
	}
	return nil
}

// Cite names the record itself, for an attribution that has to be checkable
// rather than only plausible. What it points at is the turn the decision was
// recorded on, which is where the reasoning beside it was written.
func (d TriageDecision) Cite() string {
	return fmt.Sprintf("recorded by the %s in conversation %s after turn %d, at %s",
		strings.TrimSpace(d.DecidedBy), strings.TrimSpace(d.Conversation), d.Turn, d.DecidedAt.UTC().Format(time.RFC3339))
}

// Describe says what one decision was, for whoever is reading an item's record.
func (d TriageDecision) Describe() string {
	if d.InFlight() {
		described := fmt.Sprintf("%q of run %s in flight, %s: %s",
			d.Decision, d.RunID, d.Cite(), strings.TrimSpace(d.Reason))
		if superseded := strings.TrimSpace(d.SupersededBy); superseded != "" {
			described += "; superseded by " + superseded
		}
		return described
	}
	described := fmt.Sprintf("%q on the stopped work of run %s, %s: %s",
		d.Decision, d.RunID, d.Cite(), strings.TrimSpace(d.Reason))
	switch {
	case d.EscalatedTo != "":
		described += "; escalated to the " + d.EscalatedTo.Title()
	case d.OperatorReason != "":
		described += "; escalated to the operator for " + d.OperatorReason.Says()
	case d.Hand != "":
		described += "; handed to the operator's hand, because the harness has no way yet of " + d.Hand.Missing()
	}
	if d.Replaces != nil {
		described += "; " + d.Replaces.Says()
	}
	return described
}

// InFlight reports a decision made about a run that had not stopped: a stop, or
// letting the run finish. Neither decides a stoppage, because neither was made
// about one: a stop decides only the stoppage it causes, which is docketed
// already closed by it, and a run let finish that stops anyway reached a
// stoppage nobody has looked at.
func (d TriageDecision) InFlight() bool {
	return d.Decision == TriageDecisionStop || d.Decision == TriageDecisionProceed
}

// Spends reports a decision that buys another attempt at work that already
// failed once, which is the half of the vocabulary the durable budgets bound.
// The rest buy no attempt and are never refused for budget.
func (d TriageDecision) Spends() bool {
	switch d.Decision {
	case TriageDecisionRepair, TriageDecisionRerun, TriageDecisionRearm:
		return true
	default:
		return false
	}
}

// DecisionOf is the decision standing about one stopped run, and whether there
// is one at all. It is what a carry-out reads: an item with a spent budget and
// no decision naming this stoppage is an item whose decision was about some
// other run of it.
func (c TriageCounters) DecisionOf(runID string) (TriageDecision, bool) {
	run := strings.TrimSpace(runID)
	if run == "" {
		return TriageDecision{}, false
	}
	for index := len(c.Decisions) - 1; index >= 0; index-- {
		if c.Decisions[index].RunID == run {
			return c.Decisions[index], true
		}
	}
	return TriageDecision{}, false
}

// LatestDecision is the decision recorded last about any of the item's runs,
// and whether there is one.
func (c TriageCounters) LatestDecision() (TriageDecision, bool) {
	var latest TriageDecision
	found := false
	for _, decision := range c.Decisions {
		if !found || !decision.DecidedAt.Before(latest.DecidedAt) {
			latest, found = decision, true
		}
	}
	return latest, found
}

// Standing is what this record says about one stopped run, in the shape the
// shared carry-out rule reads. It is the one place the ledger is reduced to that
// shape, so the docket's copy of the counters and a surface reading the ledger
// itself are reading the same facts rather than each deriving their own.
//
// A stop, or a decision to let a run finish, is not counted as deciding anything
// here. A stop is recorded against a run
// in flight, and the stoppage it decides is the one it causes, which is docketed
// already closed by it. A run that passed its last boundary before the stop was
// read and then stopped for another reason reached a stoppage the stop was never
// about, and that one is undecided whatever the record says about the run.
func (c TriageCounters) Standing(runID string) triage.Standing {
	decision, decided := c.DecisionOf(runID)
	_, refused := c.RefusedCarryOut(runID)
	_, settled := c.NoLongerApplies(runID)
	return triage.Standing{
		Decided:           decided && !decision.InFlight(),
		Spends:            decision.Spends(),
		Repair:            decision.Decision == TriageDecisionRepair,
		GrantOutstanding:  c.GrantOutstanding(),
		Refused:           refused,
		NoLongerApplies:   settled,
		WaitsOnParking:    decided && c.waitsOnParking(runID, decision),
		WaitsOnNamedEpics: decided && c.waitsOnNamedEpics(runID, decision),
	}
}

// waitsOnParking reports the finding standing about this decision being that
// it waits for its item to be unparked. A finding about an earlier decision
// about the same run says nothing about this one.
func (c TriageCounters) waitsOnParking(runID string, decision TriageDecision) bool {
	finding, found := c.CarryOutOf(runID)
	return found && finding.WaitsOnParking() && finding.AboutDecision(decision.Decision, decision.DecidedAt)
}

// waitsOnNamedEpics is waitsOnParking's question of the named epics.
func (c TriageCounters) waitsOnNamedEpics(runID string, decision TriageDecision) bool {
	finding, found := c.CarryOutOf(runID)
	return found && finding.WaitsOnNamedEpics() && finding.AboutDecision(decision.Decision, decision.DecidedAt)
}

// StandingOf is Standing read with the stopped run's own record beside it, which
// is what answers whether a granted repair was handed back. The item's grant
// counter cannot: it turns into counted rounds only as the attempts it bought
// are judged, so a repaired run approved in fewer rounds than it was granted, and
// then stopped at its promotion, left the item committed to rounds nothing would
// ever spend — and the supervisor's periodic pass (yoyodyne-ifd.413) read as the
// harness's to carry out on 2026-09-30 after its repair had been carried out
// (yoyodyne-8ff). A continuation of the run made since the decision is the
// carry-out itself, and the carry-out reads it the same way: one decision buys
// one continuation and no more.
//
// A repair carried out decides nothing about where the run stands now. The
// run can only have stopped again since, so what stands is a stoppage nobody
// has decided: the recovery rules classify it as they would a first stop, and a
// refusal recorded about carrying the earlier decision out is history rather
// than a gate on it. Its grant may still read as unspent where the environment's
// round was given back; that is the budget's account and is left as it is.
func (c TriageCounters) StandingOf(run State) triage.Standing {
	standing := c.Standing(run.RunID)
	if !standing.Repair || !standing.Decided {
		return standing
	}
	decision, _ := c.DecisionOf(run.RunID)
	if run.RepairContinuedSince(decision.DecidedAt) {
		standing.Decided = false
		standing.CarriedOut = true
		standing.GrantOutstanding = false
		standing.Refused = false
	}
	return standing
}

// AwaitingCarryOut reports a decision standing about one stopped run that the
// harness has still to act on. It is triage.AwaitingCarryOut over this record,
// and exists so that a caller holding the ledger asks the question in one call
// rather than assembling the standing itself.
func (c TriageCounters) AwaitingCarryOut(runID string) bool {
	return triage.AwaitingCarryOut(c.Standing(runID))
}

// AwaitingCarryOutOf is AwaitingCarryOut with the run's own record read beside
// the ledger, by StandingOf.
func (c TriageCounters) AwaitingCarryOutOf(run State) bool {
	return triage.AwaitingCarryOut(c.StandingOf(run))
}

// RecordDecision records a triage decision that spends nothing: a re-scope, a
// wait, an escalation, a stop, a proceed, a raise retired, or a kept change
// retired. The three that buy another attempt are recorded by the
// operation that spends their budget, in the same write, so that a decision and
// the spend it authorizes can never be one without the other.
func (s *TriageStore) RecordDecision(ctx context.Context, workItemID string, decision TriageDecision, at time.Time) (TriageCounters, error) {
	return s.recordDecisionBeside(ctx, workItemID, decision, at, nil)
}

// RecordTriageDecision is RecordDecision as the development manager's
// conversation records it: with the run's own record and the item's re-run
// claims read beside the ledger, so that a wait naming no work item leaves a
// decided repair or re-run standing while it is still to be carried out.
//
// A wait that names nothing to wait on says nothing is to be done yet, and a
// repair or re-run decided about the same run and not yet carried out is
// already the thing being waited for: superseding it would leave a decision
// that asks for no run where one that does stood, and nothing would carry the
// repair or re-run out. A wait naming the work it depends on is a decision
// about what happens next, and still supersedes; so does every other decision.
//
// The returned record is what stands afterwards: where the earlier decision was
// kept, it is that decision the record holds about the run, which is how a
// caller tells the development manager so. Where the new decision put an end to
// a repair or re-run still to be carried out, the returned record names it in
// Replaced, so the caller can tell her that too.
func (s *Store) RecordTriageDecision(ctx context.Context, workItemID string, decision TriageDecision, at time.Time) (TriageCounters, error) {
	return s.Triage().recordDecisionBeside(ctx, workItemID, decision, at, func(standing TriageDecision, counters TriageCounters) bool {
		return s.stillToCarryOut(workItemID, standing, counters)
	})
}

// stillToCarryOut reports a repair or re-run standing about one run that the
// harness has not carried out yet, by the shared rule (triage.AwaitingCarryOut)
// with the run's own record beside the ledger, and for a re-run the item's
// claims: a claim taken on the run since the decision, and not given back, is
// the re-run having been carried out.
//
// A record that cannot be read leaves the ledger to answer alone, and a claim
// list that cannot be read is read as no claim. Both lean towards keeping the
// decision, which is the direction that loses nothing: a kept decision the
// harness has already acted on is refused by the guards that keep it from being
// carried out twice, while a cancelled one is a run nobody starts.
func (s *Store) stillToCarryOut(workItemID string, standing TriageDecision, counters TriageCounters) bool {
	if standing.Decision != TriageDecisionRepair && standing.Decision != TriageDecisionRerun {
		return false
	}
	run, err := s.Load(standing.RunID)
	if err != nil {
		run = State{RunID: standing.RunID}
	}
	// A re-run waiting for its item to be unparked is still to be carried out,
	// so a wait naming nothing keeps it standing as it keeps one the harness owes.
	if !triage.DecisionStands(counters.StandingOf(run)) {
		return false
	}
	if standing.Decision != TriageDecisionRerun {
		return true
	}
	claims, err := s.Reruns().Claimed(workItemID)
	if err != nil {
		return true
	}
	return !rerunClaimedSince(claims, standing)
}

// rerunStarted reports whether the harness has started the re-run one decision
// decided: a claim taken on the decided run since the decision, and not given
// back. A claim list that cannot be read is read as the re-run having started,
// which leaves its allowance spent rather than crediting one a run may have used
// (TriageStore.settleReplacedRerun).
func (s *Store) rerunStarted(workItemID string, decision TriageDecision) bool {
	claims, err := s.Reruns().Claimed(workItemID)
	if err != nil {
		return true
	}
	return rerunClaimedSince(claims, decision)
}

// rerunClaimedSince reports a claim among these that carried the decision out.
func rerunClaimedSince(claims []Rerun, decision TriageDecision) bool {
	for _, claim := range claims {
		if claim.PriorRunID == decision.RunID && claim.GivenBack == nil && !claim.ClaimedAt.Before(decision.DecidedAt) {
			return true
		}
	}
	return false
}

// KeepsStanding reports a decision that leaves a repair or re-run still to be
// carried out about the same run standing rather than superseding it: a wait
// naming no work item to wait on (Store.RecordTriageDecision).
func (d TriageDecision) KeepsStanding() bool {
	return d.Decision == TriageDecisionWait && strings.TrimSpace(d.WaitsOn) == ""
}

// recordDecisionBeside is RecordDecision with the question of whether the
// decision standing about the same run is still to be carried out, which a
// decision that keeps one standing asks. A nil question keeps nothing.
func (s *TriageStore) recordDecisionBeside(ctx context.Context, workItemID string, decision TriageDecision, at time.Time, stillToCarryOut func(TriageDecision, TriageCounters) bool) (TriageCounters, error) {
	if decision.Spends() {
		return TriageCounters{}, fmt.Errorf(
			"a %q decision spends the item's durable budget, so it is recorded by the operation that spends it rather than on its own",
			decision.Decision)
	}
	when := at
	if when.IsZero() {
		when = time.Now()
	}
	prepared, err := prepareTriageDecision(decision, when)
	if err != nil {
		return TriageCounters{}, err
	}
	var replaced, kept *TriageDecision
	counters, err := s.update(ctx, workItemID, when, func(counters *TriageCounters) error {
		replaced, kept = nil, nil
		decided := prepared
		// Asked under the item's lock and of the records as they stand under it,
		// so the decision found standing is the one the write would replace.
		place, err := s.placeOf(workItemID, decided)
		if err != nil {
			return err
		}
		standing, found, toCarryOut, err := s.standingAbout(place, *counters, decided, when)
		if err != nil {
			return err
		}
		if place == nil && found && stillToCarryOut != nil {
			toCarryOut = stillToCarryOut(standing, *counters)
		}
		// A wait naming nothing over a repair or re-run that is no longer to be
		// carried out replaces it, as it does on the item's record; the run's
		// record is told so, since its own rule cannot read whether it was.
		carriedOut := false
		if found && (place != nil || stillToCarryOut != nil) {
			if toCarryOut {
				if decided.KeepsStanding() {
					held := standing
					kept = &held
					return errNoTriageChange
				}
				held := standing
				replaced = &held
			} else {
				carriedOut = standing.Decision == TriageDecisionRepair || standing.Decision == TriageDecisionRerun
			}
		}
		if _, err := s.settleReplacedRerun(ctx, workItemID, counters, standing, found, &decided); err != nil {
			return err
		}
		if err := s.put(ctx, place, counters, standing, found, decided, carriedOut); err != nil {
			return err
		}
		// A run recorded under its own run identifier has no item's record: the
		// decision is kept on the run's record alone, in the one write put made,
		// and nothing is saved under the run's name.
		if place != nil && place.run.NamesItselfAsItem() {
			return errNoTriageChange
		}
		return nil
	})
	if err == nil {
		counters.Replaced = replaced
		if kept != nil {
			counters.StandingOnRun = kept
		}
	}
	return counters, err
}

// prepareTriageDecision trims what a caller supplied and dates the decision from
// the update's own clock, so the decision and the record that carries it can
// never disagree about when it was made.
func prepareTriageDecision(decision TriageDecision, at time.Time) (TriageDecision, error) {
	decision.Decision = strings.TrimSpace(decision.Decision)
	decision.RunID = strings.TrimSpace(decision.RunID)
	decision.Reason = strings.TrimSpace(decision.Reason)
	decision.DecidedBy = strings.TrimSpace(decision.DecidedBy)
	decision.Conversation = strings.TrimSpace(decision.Conversation)
	decision.SupersededBy = strings.TrimSpace(decision.SupersededBy)
	decision.DecidedAt = at.UTC()
	if err := decision.Validate(); err != nil {
		return TriageDecision{}, fmt.Errorf("invalid triage decision: %w", err)
	}
	return decision, nil
}

// recordDecision puts one decision on the item's record, in place of whatever
// was standing about the same stoppage. Superseding rather than appending is
// what keeps the record answerable: a development manager who decided a wait and
// then a re-run about one run decided a re-run, and a carry-out that found both
// would have to guess which.
//
// A repair it supersedes takes its reservation with it. The grant reserved rounds
// against the cap for attempts the harness would hand the stopped run, and a
// decision to run the item again, escalate it, or wait instead is the decision
// that those attempts will not be made — so the rounds they reserved and the
// item never spent are released before the new decision is measured against the
// cap. That is the second of yoyodyne-ifd.391's regression cases: a repair on
// yoyodyne-ifd.309 reserved the cap's last round, the harness found the worktree
// retired and refused to carry it out, and the re-run recorded in its place was
// refused at 6 of 6 for a round that never ran. A repair superseding a repair
// releases nothing, because the earlier grant may still be the one carried out
// and the later one is recorded on top of it; what the later one records as
// reserved is both together, so a decision that supersedes it afterwards
// releases what the run was reserved in total.
//
// What the harness last found trying to carry out the superseded decision goes
// with it. A finding is about one decision, and the one it was about will now
// never be carried out, so a refusal left beside its replacement could only be
// read as what the item waits on when it is not: a re-run refused for full
// developer slots and then replaced by a wait went on reading as waiting on
// those slots for a day and a half. The notes owed to the work item about a
// refusal are kept apart (PendingCarryOutNotes) and are not touched.
//
// A re-run it supersedes is settled before this is called, by the store, which
// alone can read whether the harness started it (TriageStore.settleReplacedRerun).
func (c *TriageCounters) recordDecision(decision TriageDecision) error {
	if decision.Decision == TriageDecisionStart {
		return fmt.Errorf("a %q decision is keyed by its item rather than by a stop, so it is recorded by RecordStartDecision rather than among the decisions about runs", TriageDecisionStart)
	}
	standing := make([]TriageDecision, 0, len(c.Decisions)+1)
	for _, existing := range c.Decisions {
		if existing.RunID != decision.RunID {
			standing = append(standing, existing)
			continue
		}
		c.replaceStanding(existing, &decision)
	}
	if len(standing) >= MaxTriageDecisions {
		return fmt.Errorf(
			"%s already carries decisions about %d stoppages, which is the bound: an item that has stopped this many times has something no further decision settles",
			c.WorkItemID, len(standing))
	}
	c.Decisions = append(standing, decision)
	return nil
}

// dropCarryOutsAbout removes the carry-out findings made about one decision,
// which is being superseded (recordDecision). A finding about any other
// decision of the same run, or one about no decision at all, stays.
func (c *TriageCounters) dropCarryOutsAbout(superseded TriageDecision) {
	if len(c.CarryOuts) == 0 {
		return
	}
	kept := c.CarryOuts[:0:0]
	for _, finding := range c.CarryOuts {
		if finding.RunID == superseded.RunID && finding.AboutDecision(superseded.Decision, superseded.DecidedAt) {
			continue
		}
		kept = append(kept, finding)
	}
	if len(kept) == 0 {
		kept = nil
	}
	c.CarryOuts = kept
}

// settleReplacedRerun is what a decision about to be recorded does to a re-run
// standing about the same stopped run that the harness has not started, and it
// is asked under the item's lock before the decision is put on the record.
//
// A re-run spends the item's re-run allowance when it is decided rather than
// when it is carried out, so that a process dying between the two costs a re-run
// nobody took rather than one nobody counted. A re-run a later decision replaces
// before anything started it is the other case: nothing will ever take it, and
// leaving its allowance spent meant deciding the re-run again needed a cap
// crossing for a re-run nobody had had.
//
// A decision that is not a re-run gives the allowance back: the count goes down
// by one, and with team mode on a record of the return is pushed first, so the
// count the whole team reads goes down with it. A re-run decided again about the
// same run reports carriedOver and spends nothing, because it is the same re-run
// decided again; the caller records it without asking the cap. Either way the
// new decision names the re-run it replaced and where its allowance went
// (TriageDecision.Replaces), so the record says why the count reads lower than
// the re-runs decided.
//
// Whether the harness started it is read from the item's re-run claims, through
// the run store that made this triage store (Store.rerunStarted). A triage store
// made without one cannot tell, and treats every re-run as started, which
// leaves the allowance spent: crediting an allowance a run did use would be a
// budget nothing bounds, where leaving one spent costs at most a cap crossing.
//
// The re-run replaced is the decision standing about the run as the caller read
// it under the same lock (TriageStore.standingAbout): the item's own record's
// for a decision kept there, and the one reading of decisions for one kept on
// the run's record.
func (s *TriageStore) settleReplacedRerun(ctx context.Context, workItemID string, counters *TriageCounters, standing TriageDecision, found bool, decision *TriageDecision) (carriedOver bool, err error) {
	if !found || standing.Decision != TriageDecisionRerun || s.rerunStarted == nil || s.rerunStarted(workItemID, standing) {
		return false, nil
	}
	replaced := &TriageReplacement{
		Decision:  standing.Decision,
		DecidedAt: standing.DecidedAt,
		DecidedBy: standing.DecidedBy,
		Allowance: RerunAllowanceGivenBack,
	}
	if decision.Decision == TriageDecisionRerun {
		replaced.Allowance = RerunAllowanceCarriedOver
		decision.Replaces = replaced
		return true, nil
	}
	if counters.Reruns > 0 {
		if err := s.spendShared(ctx, workItemID, counters, SharedSpend{Budget: TriageRerunBudget, Run: standing.RunID, Key: replacedRerunKey(standing), Return: true}, nil); err != nil {
			return false, err
		}
		counters.Reruns--
	}
	decision.Replaces = replaced
	return false, nil
}

// replacedRerunKey names one re-run decision for the shared record that returns
// its allowance, so the same return pushed twice is one record.
func replacedRerunKey(decision TriageDecision) string {
	return decision.RunID + "@" + decision.DecidedAt.UTC().Format(time.RFC3339Nano)
}

// validTriageDecision refuses a word the vocabulary does not have, and says what
// the words are.
func validTriageDecision(decision string) error {
	switch decision {
	case TriageDecisionRepair, TriageDecisionRerun, TriageDecisionRescope,
		TriageDecisionRearm, TriageDecisionWait, TriageDecisionEscalate,
		TriageDecisionStop, TriageDecisionProceed, TriageDecisionRetireRaise,
		TriageDecisionRetireKeptChange, TriageDecisionStart, TriageDecisionCauseCleared:
		return nil
	default:
		return fmt.Errorf("%q is not a triage decision; the decisions are %s",
			decision, strings.Join(TriageDecisionVocabulary(), ", "))
	}
}

// validateTriageDecisions reports every contract violation in one record's
// decisions at once. The one that is about the record rather than about any
// single decision is the stoppage: decisions supersede each other by run, so two
// standing about one run describe a record the only thing that writes them could
// not have written, and a carry-out reading it would have to choose between them.
func validateTriageDecisions(decisions []TriageDecision) []error {
	var problems []error
	if len(decisions) > MaxTriageDecisions {
		problems = append(problems, fmt.Errorf("decisions about %d stoppages are recorded, which exceeds the bound of %d", len(decisions), MaxTriageDecisions))
	}
	decided := map[string]bool{}
	for index, decision := range decisions {
		if err := decision.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("decisions[%d]: %w", index, err))
			continue
		}
		if decision.Decision == TriageDecisionStart {
			problems = append(problems, fmt.Errorf("decisions[%d]: a %q decision is kept under start, not among the decisions about runs", index, TriageDecisionStart))
		}
		if decided[decision.RunID] {
			problems = append(problems, fmt.Errorf(
				"decisions[%d]: the stoppage of run %s already has a decision standing, and a later one supersedes it rather than standing beside it",
				index, decision.RunID))
		}
		decided[decision.RunID] = true
	}
	return problems
}
