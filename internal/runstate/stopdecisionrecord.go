package runstate

// Where a decision answering a stop is written, and how the one standing for a
// stop is read (docs/designs/stopped-runs-decisions.md, section 3).
//
// RecordStopDecision is the one function that writes a decision answering a
// stop of a run that has a run record: it passes the decision through
// CheckStopDecision (stopdecision.go) and appends it to the run's own list of
// decisions through the store's narrow update, so a save by the run's worker
// never overwrites it. RecordHarnessClosure is its counterpart for the
// harness's own closures of a stop, which are not decisions and are not checked
// as one, written to the same list (section 3, points 4 and 5 of the design). StandingStopDecision is the one function that reads which
// decision stands for a stop: the run's own list first, and the two older
// records, the item's triage record and the docket's decision log, only for a
// stop the run's list has no decision for. Every reader of a decision about a
// run reads through it, or through the functions below built on it: the run's
// latest stop (StandingAboutRun), every run of one item (StandingAboutItem),
// and, for a caller holding the item's triage record and no run store, the
// same reading without the log (StandingStopDecisionIn).
//
// Every closure the harness makes of a stop of a run that has a run record is
// written by RecordHarnessClosure, through the docket's Close
// (DocketStore.closeOnRunRecord), and none is written to the docket's decision
// log any more; closures already there are still read. The development
// manager's decisions on such a stop are written by RecordStopDecision, through
// the item's triage record where they spend or replace something there
// (stopdecisionspend.go), and none is written to the log or to the item's list
// of decisions; decisions already there are still read. Every reader reads
// through StandingStopDecision, so no decision goes unread wherever it was
// written.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// MaxStopDecisions bounds the decisions one run record keeps. A recorded
// decision is never removed, so a run past it refuses another rather than
// letting an old one go; it is the bound the item's triage record holds its own
// list of decisions to (MaxTriageDecisions).
const MaxStopDecisions = MaxTriageDecisions

// stopDecisionIDPattern is the identifier every recorded decision carries.
var stopDecisionIDPattern = regexp.MustCompile(`^decision-[a-f0-9]{32}$`)

// NewStopDecisionID makes the identifier of one recorded decision.
func NewStopDecisionID() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate a decision identifier: %w", err)
	}
	return "decision-" + hex.EncodeToString(bytes), nil
}

// RecordedStopDecision is one decision answering one stop, as the run's record
// keeps it. It is never changed or removed once written.
type RecordedStopDecision struct {
	// ID is made when the decision is recorded and names this decision alone.
	// A decision read from one of the two older records has none.
	ID string `json:"id"`
	// Stop is the stop the decision answers and how the run stood when the
	// development manager read the entry.
	Stop StopBinding `json:"stop"`
	// Decision is a word from StopDecisionVocabulary, one that answers a stop
	// (AnswersStop): a triage word, or run.recover's continue or finish-merge.
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
	// DecidedBy is who recorded it: the development manager's role, for every
	// decision written by RecordStopDecision.
	DecidedBy    string    `json:"decided_by"`
	Conversation string    `json:"conversation,omitempty"`
	Turn         int       `json:"turn,omitempty"`
	DecidedAt    time.Time `json:"decided_at"`
	// Attempts is what a repair grants. On a decision read from the item's
	// triage record it is the rounds that record reserved for it.
	Attempts int `json:"attempts,omitempty"`
	// WaitsOn is the work item a wait depends on, and RevisitAfter when a wait
	// naming none lapses; both only on a wait.
	WaitsOn      string    `json:"waits_on,omitempty"`
	RevisitAfter time.Time `json:"revisit_after,omitempty"`
	// EscalatedTo, OperatorReason, Credential and Hand are whom an escalation
	// goes to, as the item's triage record keeps them (TriageDecision): the role
	// it goes to, or, where the operator is named, his closed-list reason with
	// the credential it needs, or the hand her own decision is handed to. Only an
	// escalation carries any of them, and an escalation to a role carries the
	// role alone, so it never reads as one to the operator.
	EscalatedTo    domain.AgentRole         `json:"escalated_to,omitempty"`
	OperatorReason ownership.OperatorReason `json:"operator_reason,omitempty"`
	Credential     *ownership.Credential    `json:"credential,omitempty"`
	Hand           ownership.HandNeed       `json:"hand,omitempty"`
	// Replaces is the re-run this decision took the place of before the harness
	// started it, and what became of the allowance that re-run spent, as the
	// item's triage record keeps it (TriageDecision.Replaces).
	Replaces *TriageReplacement `json:"replaces,omitempty"`
	// Harness marks a closure the harness recorded itself, by
	// Store.RecordHarnessClosure, rather than a role's decision: the harness
	// settling or taking on the stop, or closing the stop of a run in flight the
	// development manager asked it to stop (section 3, points 4 and 5 of the
	// decisions design). Its word is the harness's own, the one the docket's
	// decision log keeps for the same closure, or TriageDecisionStop for that
	// stopped run.
	Harness bool `json:"harness,omitempty"`
	// SupersededBy is the work item doing the stopped run's work instead, on the
	// harness's closure of a run in flight that was stopped, where her decision
	// named one.
	SupersededBy string `json:"superseded_by,omitempty"`
	// Landed is the work item a wait was on, on the harness's closure ending that
	// wait because the item closed (triage.WaitLandedDecision). Like that closure
	// in the log, it holds nothing.
	Landed string `json:"landed,omitempty"`
}

// Answers reports whether this decision is about that stop.
func (d RecordedStopDecision) Answers(stop RunStop) bool {
	return d.Stop.Attempt == stop.Attempt && d.Stop.StoppedAt.Equal(stop.StoppedAt)
}

// Validate refuses a decision the run's record cannot keep.
func (d RecordedStopDecision) Validate() error {
	var problems []error
	if !stopDecisionIDPattern.MatchString(d.ID) {
		problems = append(problems, fmt.Errorf("%q is not a decision identifier", d.ID))
	}
	if err := d.Stop.Validate(); err != nil {
		problems = append(problems, err)
	}
	if d.Harness {
		problems = append(problems, d.harnessClosureProblems()...)
	} else {
		problems = append(problems, d.roleDecisionProblems()...)
	}
	switch reason := strings.TrimSpace(d.Reason); {
	case reason == "":
		problems = append(problems, errors.New("a decision on a stop records the reasoning it was made on"))
	case len(reason) > MaxTriageDecisionReasonBytes:
		problems = append(problems, fmt.Errorf("the decision reason is %d bytes, limit is %d", len(reason), MaxTriageDecisionReasonBytes))
	}
	switch by := strings.TrimSpace(d.DecidedBy); {
	case by == "":
		problems = append(problems, errors.New("a decision on a stop names who recorded it"))
	case len(by) > MaxTriageDecisionByBytes:
		problems = append(problems, fmt.Errorf("who decided is %d bytes, limit is %d", len(by), MaxTriageDecisionByBytes))
	}
	if len(strings.TrimSpace(d.Conversation)) > MaxTriageDecisionConversationBytes {
		problems = append(problems, fmt.Errorf("the conversation is %d bytes, limit is %d", len(strings.TrimSpace(d.Conversation)), MaxTriageDecisionConversationBytes))
	}
	if d.Turn < 0 {
		problems = append(problems, fmt.Errorf("turn %d is not a turn", d.Turn))
	}
	if d.DecidedAt.IsZero() {
		problems = append(problems, errors.New("a decision on a stop records when it was made"))
	}
	return errors.Join(problems...)
}

// roleDecisionProblems is what a role's decision on a stop is refused for.
func (d RecordedStopDecision) roleDecisionProblems() []error {
	var problems []error
	decision := strings.TrimSpace(d.Decision)
	if !AnswersStop(decision) {
		problems = append(problems, fmt.Errorf("%q is not a decision that answers a stop", d.Decision))
	}
	if strings.TrimSpace(d.Conversation) == "" {
		problems = append(problems, errors.New("a decision on a stop names the conversation it was recorded in"))
	}
	if d.Attempts < 0 || (d.Attempts > 0 && decision != TriageDecisionRepair) {
		problems = append(problems, fmt.Errorf("only a repair grants attempts, and this %q records %d", d.Decision, d.Attempts))
	}
	waitsOn := strings.TrimSpace(d.WaitsOn)
	if waitsOn != "" && decision != TriageDecisionWait {
		problems = append(problems, fmt.Errorf("only a wait names the work item it waits on, and this one is %q", d.Decision))
	}
	if len(waitsOn) > MaxTriageDecisionSupersededBytes {
		problems = append(problems, fmt.Errorf("the item waited on is %d bytes, limit is %d", len(waitsOn), MaxTriageDecisionSupersededBytes))
	}
	if !d.RevisitAfter.IsZero() {
		switch {
		case decision != TriageDecisionWait:
			problems = append(problems, fmt.Errorf("only a wait is looked at again, and this one is %q", d.Decision))
		case waitsOn != "":
			problems = append(problems, errors.New("a wait on a named work item has no time to look again: it lasts until that item is closed"))
		case !d.RevisitAfter.After(d.DecidedAt):
			problems = append(problems, errors.New("a decision to look again does so after it was made"))
		}
	}
	if err := escalationProblems(decision, d.EscalatedTo, d.OperatorReason, d.Hand); err != nil {
		problems = append(problems, err)
	}
	if d.Credential != nil {
		if err := ownership.CheckCredential(d.OperatorReason, d.Credential); err != nil {
			problems = append(problems, err)
		}
	}
	if d.Replaces != nil {
		if err := d.Replaces.validate(); err != nil {
			problems = append(problems, err)
		}
		if by := strings.TrimSpace(d.Replaces.DecidedBy); len(by) > MaxTriageDecisionByBytes {
			problems = append(problems, fmt.Errorf("who decided the replaced re-run is %d bytes, limit is %d", len(by), MaxTriageDecisionByBytes))
		}
	}
	if strings.TrimSpace(d.SupersededBy) != "" {
		problems = append(problems, errors.New("only the harness's closure of a run in flight that was stopped names the item doing its work instead"))
	}
	if strings.TrimSpace(d.Landed) != "" {
		problems = append(problems, errors.New("only the harness's closure ending a wait names the item that landed"))
	}
	return problems
}

// harnessClosureProblems is what a closure the harness records itself is
// refused for. Its word is the harness's own, carried as the word rather than
// checked against a list, as the docket's decision log carries it
// (triage.Closure.Decision), except that it is never a role's decision word:
// the one exception is TriageDecisionStop, on the closure of a run in flight
// the development manager asked to be stopped. It grants nothing, waits on
// nothing and escalates to nobody.
func (d RecordedStopDecision) harnessClosureProblems() []error {
	var problems []error
	decision := strings.TrimSpace(d.Decision)
	switch {
	case decision == "":
		problems = append(problems, errors.New("a closure by the harness names what it did"))
	case len(decision) > triage.MaxDecisionBytes:
		problems = append(problems, fmt.Errorf("the closure's word is %d bytes, limit is %d", len(decision), triage.MaxDecisionBytes))
	case decision != TriageDecisionStop && isStopDecisionWord(decision):
		problems = append(problems, fmt.Errorf("%q is a role's decision, and the harness records its own closures only", decision))
	}
	if d.Attempts != 0 || strings.TrimSpace(d.WaitsOn) != "" || !d.RevisitAfter.IsZero() {
		problems = append(problems, errors.New("a closure by the harness grants no attempts and waits on nothing"))
	}
	if d.EscalatedTo != "" || d.OperatorReason != "" || d.Credential != nil || d.Hand != "" || d.Replaces != nil {
		problems = append(problems, errors.New("a closure by the harness escalates to nobody and replaces no re-run"))
	}
	switch superseded := strings.TrimSpace(d.SupersededBy); {
	case superseded == "":
	case decision != TriageDecisionStop:
		problems = append(problems, fmt.Errorf("only the closure of a run in flight that was stopped names the item doing its work instead, and this one is %q", decision))
	case len(superseded) > MaxTriageDecisionSupersededBytes:
		problems = append(problems, fmt.Errorf("the superseding item is %d bytes, limit is %d", len(superseded), MaxTriageDecisionSupersededBytes))
	}
	switch landed := strings.TrimSpace(d.Landed); {
	case landed == "" && decision == triage.WaitLandedDecision:
		problems = append(problems, fmt.Errorf("a %q closure names the item whose landing ended the wait", decision))
	case landed == "":
	case decision != triage.WaitLandedDecision:
		problems = append(problems, fmt.Errorf("only a %q closure names the item that landed, and this one is %q", triage.WaitLandedDecision, decision))
	case len(landed) > MaxTriageDecisionSupersededBytes:
		problems = append(problems, fmt.Errorf("the landed item is %d bytes, limit is %d", len(landed), MaxTriageDecisionSupersededBytes))
	}
	return problems
}

// closure is the decision in the shape the docket's decision log keeps, so
// that which decision replaces which is answered by the one rule the log is
// held to (RoleDecisionReplaces) and whether it still holds by Closure.Holds.
func (d RecordedStopDecision) closure() triage.Closure {
	by := strings.TrimSpace(d.DecidedBy)
	if conversation := strings.TrimSpace(d.Conversation); conversation != "" {
		by += " in conversation " + conversation
	}
	return triage.Closure{
		Decision:     strings.TrimSpace(d.Decision),
		Reason:       d.Reason,
		DecidedBy:    by,
		ClosedAt:     d.DecidedAt,
		WaitsOn:      d.WaitsOn,
		RevisitAfter: d.RevisitAfter,
		Landed:       d.Landed,
	}
}

// StopDecisionOf is the latest decision the run's own record keeps about one
// of its stops, which is the one that stands for it. A decision about an
// earlier stop never answers a later one.
func (s State) StopDecisionOf(stop RunStop) (RecordedStopDecision, bool) {
	for index := len(s.StopDecisions) - 1; index >= 0; index-- {
		if s.StopDecisions[index].Answers(stop) {
			return s.StopDecisions[index], true
		}
	}
	return RecordedStopDecision{}, false
}

// keepsUnsettledListedStop reports a run whose record keeps a marked stop
// (RunStop.Listed) that no decision on the record settles for good. It is the
// one rule for the run index's field naming runs whose stops the development
// manager's list finds from the record (runIndexEntry.ListedStops), so a run
// settled for good drops out of what the listing reads
// (docs/designs/stopped-runs-decisions.md, section 6, point 1).
func (s State) keepsUnsettledListedStop() bool {
	return slices.ContainsFunc(s.Stops, func(stop RunStop) bool { return stop.Listed && !s.stopSettledForGood(stop) })
}

// stopSettledForGood reports a stop that a decision on the run's record settles
// for good, so that nothing can put it back on the list and nothing about it is
// left for the harness to carry out:
//
//   - her retry or retirement of a document run, bound to a publication dated no
//     earlier than the stop (State.DocumentDecisionSettles), which is carried
//     out as it is recorded;
//   - a closure the harness made of the stop that holds with no end: the harness
//     settling or taking the stop on is the last word about it;
//   - a role's decision that holds with no end, about a stop the run has made a
//     later stop after, which is how the record shows the decision was carried
//     out.
//
// A wait never settles for good, because it lapses or ends when the work it
// names lands, nor does any closure that holds only until a moment or holds
// nothing. A role's decision about the run's latest stop does not either, even
// where it holds: the harness finds the decisions it carries out, a repair, a
// re-run, a re-arm or a finished merge, by walking the list, so the run stays
// named until the harness has acted and recorded so.
func (s State) stopSettledForGood(stop RunStop) bool {
	if s.Document != nil && s.DocumentDecision != nil && s.DocumentDecisionSettles(stop.StoppedAt) {
		return true
	}
	decision, decided := s.StopDecisionOf(stop)
	if !decided || strings.TrimSpace(decision.Decision) == TriageDecisionWait {
		return false
	}
	closure := decision.closure()
	if !closure.RevisitAfter.IsZero() || !closure.Holds(closure.ClosedAt) {
		return false
	}
	if decision.Harness {
		return true
	}
	latest, stopped := s.LatestStop()
	return stopped && latest.StoppedAt.After(stop.StoppedAt)
}

// closedOnRunRecord closes an entry listed from a run's record for one of its
// stops by the decision the run's own record keeps about that stop, which
// stands ahead of anything the docket's decision log says about it, as it does
// in StandingStopDecision. An entry no decision on the run's record answers
// keeps what the log joined to it.
//
// An entry of the run that is about no stop, such as its unfinished
// publication, is closed by her decision on the run's latest stop
// (closedByRoleDecision).
//
// An entry of a document run is closed by her retry or retirement of the run,
// recorded on its record, where that decision is bound to the publication the
// entry is about (closedByDocumentDecision).
func closedOnRunRecord(entry *triage.Entry, state State, productID domain.ProductID) {
	if closedByDocumentDecision(entry, state, productID) {
		return
	}
	// An entry about a stop is answered by a decision about that stop. Any other
	// entry of the run, such as its unfinished publication, is settled on its
	// own: by the publication, or by a decision of hers about the run.
	if entry.Stop == nil || !isDocketStopKind(entry.Class) {
		closedByRoleDecision(entry, state, productID)
		return
	}
	stop, found := state.stopOfBinding(StopBinding{Attempt: entry.Stop.Attempt, StoppedAt: entry.Stop.StoppedAt})
	if !found {
		return
	}
	decision, decided := state.StopDecisionOf(stop)
	if !decided {
		return
	}
	// A role's decision the log joined to the entry after the harness's own
	// closure on the run's record was made is the later word, as it was when both
	// were in the log: decisions written there before they moved onto run
	// records are still read.
	if decision.Harness && entry.Closed != nil && isRoleWord(entry.Closed.Decision) && entry.Closed.ClosedAt.After(decision.DecidedAt) {
		return
	}
	closeEntryBy(entry, decision, state, productID)
}

// closedByRoleDecision closes an entry of the run that is about no stop, such
// as its unfinished publication, by her decision standing for the run's latest
// stop, where that decision was made no earlier than the entry and later than
// anything the log joined to it. Her decision about a run settles every entry
// of the run that was open when she made it, as closing it in the log did (the
// conversation's DocketClosure), and it is no longer written to the log. A
// closure the harness made of the run's stop settles no other entry: its
// closures of those are still the log's (DocketStore.closeOnRunRecord).
func closedByRoleDecision(entry *triage.Entry, state State, productID domain.ProductID) {
	if entry.Document != nil || entry.Class == triage.ClassProductDecision {
		return
	}
	latest, stopped := state.LatestStop()
	if !stopped {
		return
	}
	decision, decided := state.StopDecisionOf(latest)
	if !decided || decision.Harness || decision.DecidedAt.Before(entry.RecordedAt) ||
		(entry.Closed != nil && !decision.DecidedAt.After(entry.Closed.ClosedAt)) {
		return
	}
	closeEntryBy(entry, decision, state, productID)
}

// closedByDocumentDecision closes an entry of a document run by the development
// manager's retry or retirement of the run, where the decision is bound to the
// publication the entry is dated from (State.DocumentDecisionSettles), and
// reports whether the decision settles the entry. The entry is joined to the
// decision by that date and not by its key, so the escalation the reviewer
// raised on the same stop, which the record lists under a key of its own, is
// settled with the stopped run's entry rather than coming back as undecided
// (docs/designs/stopped-runs-decisions.md, section 6, point 3). A closure the
// decision log already joined to the entry, which is the same decision written
// there before, is left where it is; so is any later closure there that holds.
func closedByDocumentDecision(entry *triage.Entry, state State, productID domain.ProductID) bool {
	if state.Document == nil || state.DocumentDecision == nil || entry.Class == triage.ClassProductDecision {
		return false
	}
	at := entry.RecordedAt
	if entry.Stop != nil {
		at = entry.Stop.StoppedAt
	}
	if !state.DocumentDecisionSettles(at) {
		return false
	}
	if entry.Closed != nil && !entry.Closed.ClosedAt.Before(state.DocumentDecision.DecidedAt) && entry.Closed.Holds(entry.Closed.ClosedAt) {
		return true
	}
	closed := state.DocumentDecision.closure()
	closed.SchemaVersion = triage.ClosureSchemaVersion
	closed.Key = entry.Key
	closed.ProductID = productID
	closed.RunID = state.RunID
	closed.WorkItemID = state.WorkItemID
	entry.Closed = &closed
	return true
}

// closeEntryBy puts a decision kept on the run's record on the entry it closes.
func closeEntryBy(entry *triage.Entry, decision RecordedStopDecision, state State, productID domain.ProductID) {
	closed := decision.closure()
	closed.SchemaVersion = triage.ClosureSchemaVersion
	closed.Key = entry.Key
	closed.ProductID = productID
	closed.RunID = state.RunID
	closed.WorkItemID = state.WorkItemID
	entry.Closed = &closed
}

// closeOnRunRecord records a closure the harness makes of a docket entry onto
// the run record the entry was listed from, and reports whether it was one:
// an entry about a stop of a run (a stopped run, a run that died before it took
// its item, an escalation) whose run's record keeps that stop. That is the
// entry closedOnRunRecord reads a decision back onto, so a closure written here
// is always read. Any other entry's closure is the decision log's, and onRecord
// is false.
//
// The closure of a run in flight the development manager asked to be stopped
// (TriageDecisionStop) carries the item doing the run's work instead, which the
// stop's own copy of her request names (AskedStop.SupersededBy).
func (s *DocketStore) closeOnRunRecord(entry triage.Entry, closure triage.Closure) (took, onRecord bool, err error) {
	runID := strings.TrimSpace(entry.RunID)
	if s.runs == nil || entry.Stop == nil || runID == "" || entry.RunUnreadable != "" || !isDocketStopKind(entry.Class) || isRoleWord(closure.Decision) {
		return false, false, nil
	}
	state, err := s.runs.Read(runID)
	if errors.Is(err, os.ErrNotExist) {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("read run %s to record the harness's closure of its stop: %w", runID, err)
	}
	stop, kept := state.stopOfBinding(StopBinding{Attempt: entry.Stop.Attempt, StoppedAt: entry.Stop.StoppedAt})
	if !kept {
		return false, false, nil
	}
	supersededBy := ""
	if strings.TrimSpace(closure.Decision) == TriageDecisionStop && stop.Requested != nil {
		supersededBy = stop.Requested.SupersededBy
	}
	_, took, err = s.runs.RecordHarnessClosure(context.Background(), HarnessStopClosure{
		RunID:        runID,
		Attempt:      stop.Attempt,
		StoppedAt:    stop.StoppedAt,
		Decision:     closure.Decision,
		Reason:       closure.Reason,
		DecidedBy:    oneline.Bound(strings.TrimSpace(closure.DecidedBy), MaxTriageDecisionByBytes),
		At:           closure.ClosedAt,
		SupersededBy: supersededBy,
		Landed:       closure.Landed,
	})
	if err != nil {
		return false, true, fmt.Errorf("record the harness's closure of run %s's stop on its run record: %w", runID, err)
	}
	return took, true, nil
}

// isRoleWord reports a role's decision word, other than the stop of a run in
// flight the harness closes on her behalf. A role's decision sent through Close
// is not the harness's own closure: it stays in the decision log, which keeps
// roles' decisions only about runs that have no run record, and those written
// before decisions moved onto run records (RecordStopDecision).
func isRoleWord(decision string) bool {
	word := strings.TrimSpace(decision)
	return word != TriageDecisionStop && isStopDecisionWord(word)
}

// stopOfBinding is the stop on the record a binding names.
func (s State) stopOfBinding(binding StopBinding) (RunStop, bool) {
	for _, stop := range s.Stops {
		if stop.Attempt == binding.Attempt && stop.StoppedAt.Equal(binding.StoppedAt) {
			return stop, true
		}
	}
	return RunStop{}, false
}

// StopDecisionRecord is one decision on a stop as it is recorded: the request
// CheckStopDecision is asked about, and what the record keeps beside it.
type StopDecisionRecord struct {
	StopDecisionRequest
	// ID is the decision's identifier where it was made before the decision is
	// recorded: a repair or re-run, whose budget names it before the decision is
	// written (stopdecisionspend.go). Left empty, one is made here.
	ID           string
	Reason       string
	Conversation string
	Turn         int
	At           time.Time
	// Attempts is what a repair grants. They are taken from the item's budget by
	// the caller, before this records the decision (section 4 of the decisions
	// design).
	Attempts     int
	WaitsOn      string
	RevisitAfter time.Time
	// EscalatedTo, OperatorReason, Credential and Hand are whom an escalation
	// goes to, and Replaces the re-run a decision took the place of, as the
	// item's triage record keeps them (TriageDecision).
	EscalatedTo    domain.AgentRole
	OperatorReason ownership.OperatorReason
	Credential     *ownership.Credential
	Hand           ownership.HandNeed
	Replaces       *TriageReplacement
	// StandingCarriedOut says the caller read, under the item's triage lock,
	// that the repair or re-run standing about the stop has been carried out,
	// so a wait naming no work item replaces it, as it does on the item's
	// record (TriageDecision.KeepsStanding), rather than being kept behind it.
	StandingCarriedOut bool
}

// ErrNoRunRecord refuses recording a decision on the run's record for a run
// that has none. Such a stop is listed from its docket line, and its decision
// is still written to the docket's decision log.
var ErrNoRunRecord = errors.New("the run has no run record to record the decision on")

// RecordStopDecision records a decision answering a stop of a run that has a
// run record, onto that run record. It is checked by CheckStopDecision first,
// and checked again against the record as stored, under the run's write lock,
// so a run that stopped again or moved in between refuses it. It returns the
// decision that stands for the stop afterwards, and whether this call recorded
// it: the same decision recorded again, or a wait naming no work recorded over
// a repair or re-run, leaves the standing one in place (RoleDecisionReplaces),
// as the docket's decision log does.
func (s *Store) RecordStopDecision(ctx context.Context, record StopDecisionRecord) (RecordedStopDecision, bool, error) {
	state, err := s.CheckStopDecision(record.StopDecisionRequest)
	if err != nil {
		return RecordedStopDecision{}, false, err
	}
	if strings.TrimSpace(state.RunID) == "" {
		return RecordedStopDecision{}, false, fmt.Errorf("%w: run %s", ErrNoRunRecord, strings.TrimSpace(record.RunID))
	}
	decision, err := recordedOf(state, record)
	if err != nil {
		return RecordedStopDecision{}, false, err
	}
	written, err := s.Update(ctx, state.RunID, StopDecisionRecorded{Decision: decision, StandingCarriedOut: record.StandingCarriedOut})
	if err != nil {
		return RecordedStopDecision{}, false, err
	}
	stop, _ := written.stopOfBinding(decision.Stop)
	standing, _ := written.StopDecisionOf(stop)
	return standing, standing.ID == decision.ID, nil
}

// recordedOf is the decision a record asks for, as the run's record keeps it.
func recordedOf(state State, record StopDecisionRecord) (RecordedStopDecision, error) {
	if record.Binding == nil {
		return RecordedStopDecision{}, fmt.Errorf("run %s keeps no stop on its record for a decision to answer, so nothing was recorded", state.RunID)
	}
	id := strings.TrimSpace(record.ID)
	if id == "" {
		made, err := NewStopDecisionID()
		if err != nil {
			return RecordedStopDecision{}, err
		}
		id = made
	}
	at := record.At
	if at.IsZero() {
		at = time.Now()
	}
	decision := RecordedStopDecision{
		ID:           id,
		Stop:         *record.Binding,
		Decision:     strings.TrimSpace(record.Decision),
		Reason:       strings.TrimSpace(record.Reason),
		DecidedBy:    string(record.Decider.Role),
		Conversation: strings.TrimSpace(record.Conversation),
		Turn:         record.Turn,
		DecidedAt:    at.UTC(),
		Attempts:     record.Attempts,
		WaitsOn:      strings.TrimSpace(record.WaitsOn),

		EscalatedTo:    record.EscalatedTo,
		OperatorReason: record.OperatorReason,
		Credential:     record.Credential,
		Hand:           record.Hand,
		Replaces:       record.Replaces,
	}
	if !record.RevisitAfter.IsZero() {
		decision.RevisitAfter = record.RevisitAfter.UTC()
	}
	if err := decision.Validate(); err != nil {
		return RecordedStopDecision{}, fmt.Errorf("record a decision on run %s's stop: %w", state.RunID, err)
	}
	return decision, nil
}

// wouldStand reports whether recording the decision onto the run's record as
// it was read would keep it, without writing anything, and the decision that
// stands for its stop if it would not. A refusal by the record is returned.
func (s State) wouldStand(record StopDecisionRecord) (RecordedStopDecision, bool, error) {
	decision, err := recordedOf(s, record)
	if err != nil {
		return RecordedStopDecision{}, false, err
	}
	trial := s
	trial.StopDecisions = slices.Clone(s.StopDecisions)
	wrote, err := StopDecisionRecorded{Decision: decision, StandingCarriedOut: record.StandingCarriedOut}.apply(&trial)
	if err != nil || wrote {
		return RecordedStopDecision{}, wrote, err
	}
	stop, _ := s.stopOfBinding(decision.Stop)
	standing, _ := s.StopDecisionOf(stop)
	return standing, false, nil
}

// StopDecisionRecorded appends one decision to the run's list of decisions on
// its stops. It refuses one bound to a stop or a state the stored record is no
// longer at, and changes nothing where the decision standing for that stop
// still holds and this one does not replace it.
type StopDecisionRecorded struct {
	Decision RecordedStopDecision
	// StandingCarriedOut lets a wait naming nothing replace a role's repair or
	// re-run the caller found carried out (StopDecisionRecord).
	StandingCarriedOut bool
}

func (u StopDecisionRecorded) apply(state *State) (bool, error) {
	if err := state.CheckStopBinding(u.Decision.Stop); err != nil {
		return false, err
	}
	stop, _ := state.stopOfBinding(u.Decision.Stop)
	if standing, found := state.StopDecisionOf(stop); found {
		if standing.ID == u.Decision.ID {
			return false, nil
		}
		held := standing.closure()
		decided := u.Decision.closure()
		replaces := RoleDecisionReplaces(decided, held) ||
			(u.StandingCarriedOut && !standing.Harness && !sameRoleDecision(decided, held))
		// A wait naming no work does not replace a continue or a finish still to
		// be carried out, as it does not replace a repair or a re-run (section 3,
		// point 5 of the decisions design).
		if decided.Decision == TriageDecisionWait && !decided.WaitsOnWork() && !standing.Harness && state.recoveryStillOwed(standing.Decision) {
			replaces = false
		}
		if held.Holds(u.Decision.DecidedAt) && !replaces {
			return false, nil
		}
	}
	if len(state.StopDecisions) >= MaxStopDecisions {
		return false, fmt.Errorf("run %s already keeps %d decisions on its stops, the most a record keeps, and none is ever removed; nothing was recorded", state.RunID, MaxStopDecisions)
	}
	decisions := make([]RecordedStopDecision, 0, len(state.StopDecisions)+1)
	state.StopDecisions = append(append(decisions, state.StopDecisions...), u.Decision)
	return true, nil
}

// recoveryStillOwed reports a continue or a finish-merge whose request the
// run's record still carries for the harness to carry out.
func (s State) recoveryStillOwed(decision string) bool {
	switch strings.TrimSpace(decision) {
	case StopDecisionContinue:
		return s.RecoveryContinuationOutstanding(RecoverContinue)
	case StopDecisionFinishMerge:
		return s.RecoveryContinuationOutstanding(RecoverFinishMerge)
	}
	return false
}

// HarnessStopClosure is one closure the harness records itself on the stop of
// a run that has a run record (section 3, points 4 and 5 of the decisions
// design): settling the stop or taking the work on, handing an escalation back,
// ending a wait, or closing the stop of a run in flight the development manager
// asked to be stopped. It is not a role's decision, so it is not checked as one
// (CheckStopDecision): it names the stop it closes, and nothing about how the
// run stood, because the harness closes a stop whatever has happened to the run
// since, a run it continued included.
type HarnessStopClosure struct {
	RunID     string
	Attempt   int
	StoppedAt time.Time
	// Decision is the harness's word for what it did, the one the docket's
	// decision log keeps for the same closure, or TriageDecisionStop.
	Decision  string
	Reason    string
	DecidedBy string
	At        time.Time
	// SupersededBy is the item doing the work instead, on the closure of a run
	// stopped in flight; Landed the item whose closing ended a wait.
	SupersededBy string
	Landed       string
}

// RecordHarnessClosure records a closure of the harness's own on the stop it
// names, onto the run's record, through the same narrow update a role's
// decision is written through, and returns the decision standing for that stop
// afterwards and whether this call recorded it. It stands or gives way as the
// docket's decision log decides for the same closure (DocketStore.Close): a
// closure taking the work on stands against a later decision by a role, and
// one that holds nothing, such as handing an escalation back or ending a wait,
// gives way to one (StopDecisionRecorded).
func (s *Store) RecordHarnessClosure(ctx context.Context, closure HarnessStopClosure) (RecordedStopDecision, bool, error) {
	runID := strings.TrimSpace(closure.RunID)
	if runID == "" {
		return RecordedStopDecision{}, false, errors.New("a closure by the harness names the run whose stop it closes")
	}
	id, err := NewStopDecisionID()
	if err != nil {
		return RecordedStopDecision{}, false, err
	}
	at := closure.At
	if at.IsZero() {
		at = time.Now()
	}
	decision := RecordedStopDecision{
		ID:           id,
		Stop:         StopBinding{Attempt: closure.Attempt, StoppedAt: closure.StoppedAt.UTC()},
		Decision:     strings.TrimSpace(closure.Decision),
		Reason:       strings.TrimSpace(closure.Reason),
		DecidedBy:    strings.TrimSpace(closure.DecidedBy),
		DecidedAt:    at.UTC(),
		Harness:      true,
		SupersededBy: strings.TrimSpace(closure.SupersededBy),
		Landed:       strings.TrimSpace(closure.Landed),
	}
	written, err := s.Update(ctx, runID, HarnessClosureRecorded{Decision: decision})
	if err != nil {
		return RecordedStopDecision{}, false, err
	}
	stop, _ := written.stopOfBinding(decision.Stop)
	standing, _ := written.StopDecisionOf(stop)
	return standing, standing.ID == decision.ID, nil
}

// HarnessClosureRecorded appends one closure of the harness's own to the run's
// list of decisions on its stops. It binds the closure to the stop it names as
// the stored record keeps it, with the run's status and step as stored, and
// refuses a stop the record does not keep. A decision still holding over the
// stop that this closure does not supersede (triage.Closure.Supersedes) leaves
// it unchanged, as Close leaves the docket's log.
type HarnessClosureRecorded struct {
	Decision RecordedStopDecision
}

func (u HarnessClosureRecorded) apply(state *State) (bool, error) {
	decision := u.Decision
	stop, found := state.stopOfBinding(decision.Stop)
	if !found {
		return false, StopNotRecordedError{RunID: state.RunID, Binding: decision.Stop}
	}
	decision.Stop = StopBinding{Attempt: stop.Attempt, StoppedAt: stop.StoppedAt, Status: state.Status, Step: state.Phase}
	if err := decision.Validate(); err != nil {
		return false, fmt.Errorf("record the harness's closure of run %s's stop: %w", state.RunID, err)
	}
	if standing, found := state.StopDecisionOf(stop); found {
		if standing.ID == decision.ID {
			return false, nil
		}
		held := standing.closure()
		// The harness taking on a continue or a finish she decided is recorded
		// after her decision, not in place of it (section 3, point 7).
		takesHersOn := !standing.Harness && IsRecoveryStopDecision(standing.Decision) && decision.closure().TakesTheWorkOn()
		if held.Holds(decision.DecidedAt) && !decision.closure().Supersedes(held) && !takesHersOn {
			return false, nil
		}
	}
	if len(state.StopDecisions) >= MaxStopDecisions {
		return false, fmt.Errorf("run %s already keeps %d decisions on its stops, the most a record keeps, and none is ever removed; nothing was recorded", state.RunID, MaxStopDecisions)
	}
	decisions := make([]RecordedStopDecision, 0, len(state.StopDecisions)+1)
	state.StopDecisions = append(append(decisions, state.StopDecisions...), decision)
	return true, nil
}

// StopDecisionSource names the record a standing decision was read from.
type StopDecisionSource string

const (
	// StopDecisionOnRunRecord is the run's own list of decisions on its stops.
	StopDecisionOnRunRecord StopDecisionSource = "run record"
	// StopDecisionOnItemRecord is the item's triage record, read for a stop the
	// run's own list has no decision for.
	StopDecisionOnItemRecord StopDecisionSource = "item triage record"
	// StopDecisionInDecisionLog is the docket's decision log,
	// docket-closed.jsonl, read for a stop neither of the others answers more
	// recently. It holds the harness's own closures as well as roles' decisions.
	StopDecisionInDecisionLog StopDecisionSource = "decision log"
)

// StandingStopDecision is the decision that stands for one stop, where it was
// read from, and what it still asks for.
type StandingStopDecision struct {
	Decision RecordedStopDecision
	Source   StopDecisionSource
	// Holds is the decision still holding at the moment asked about: a wait that
	// lapsed, and the harness's closures that hand an entry back, do not.
	Holds bool
	// RepairContinued is a repair the run has been continued on since it was
	// decided, which carried it out; false for every other decision.
	RepairContinued bool
	// ToCarryOut is a repair, re-run or re-arm the harness has still to carry
	// out, by the shared rule (triage.AwaitingCarryOut).
	ToCarryOut bool
	// Rule is the decision in the shape the shared carry-out rule reads
	// (triage.Standing), which is what the docket, the holds and the status
	// surfaces ask of it. A decision read from the item's triage record is
	// reduced exactly as that record reduces one (TriageCounters.StandingOf).
	Rule triage.Standing
	// runID and item are the run asked about and, on a decision read from the
	// item's triage record, that record's decision whole (TriageDecision).
	runID string
	item  TriageDecision
}

// RunID is the run the decision is about.
func (s StandingStopDecision) RunID() string { return s.runID }

// TriageDecision is the standing decision in the shape the item's triage
// record keeps one, for a caller that cites it or carries it out. A decision
// read from that record is returned whole, exactly as the record keeps it; one
// from the run's record or the docket's log carries what that record keeps,
// with a repair's attempts as the rounds it grants.
func (s StandingStopDecision) TriageDecision() TriageDecision {
	if s.Source == StopDecisionOnItemRecord {
		return s.item
	}
	return TriageDecision{
		Decision:     s.Decision.Decision,
		RunID:        s.runID,
		Reason:       s.Decision.Reason,
		DecidedBy:    s.Decision.DecidedBy,
		Conversation: s.Decision.Conversation,
		Turn:         s.Decision.Turn,
		DecidedAt:    s.Decision.DecidedAt,
		Rounds:       s.Decision.Attempts,
		WaitsOn:      s.Decision.WaitsOn,

		EscalatedTo:    s.Decision.EscalatedTo,
		OperatorReason: s.Decision.OperatorReason,
		Credential:     s.Decision.Credential,
		Hand:           s.Decision.Hand,
		Replaces:       s.Decision.Replaces,
		SupersededBy:   s.Decision.SupersededBy,
	}
}

// StandingStopDecision answers which decision stands for one stop of a run and
// whether it is still to be carried out. It is the one reading of it: the
// carry-out of repairs and re-runs, re-run claims and replaced re-runs, and
// repair continuation ask it, through the run store. A decision on the run's
// own record is read in preference to the older records, and only the ones
// that answer this stop count: a decision about an earlier stop never answers a
// later one. Where the run's record has no decision for the stop, the item's
// triage record and the docket's decision log are read.
//
// How the older records are read turns on whether the run's own record keeps
// any decision at all. Where it keeps one, about an earlier stop, decisions are
// being written to the run's record, and a decision in the older records
// answers the stop only where it was made at or after the stop and before the
// run's next stop. Where it keeps none, the run was decided about, if at all,
// only in the older records, and they are read as every reader read them
// before decisions were kept on run records: the item's latest decision about
// the run, whatever stop it followed and whatever its word, a stop or a
// decision to let a run finish included (TriageCounters.DecisionOf), so that
// each reader acts on it exactly as it always did. The docket's decision log is
// read for this stop alone. Where the run's record keeps a decision, the log
// stands where it says something later than the item's record does. Read as
// before, it is read only where the item's record holds no decision about the
// run, and only a role's decision there stands, not the harness's own closure
// of the entry.
//
// It reports false where no record holds a decision for the stop. A run with
// no stop on its record is asked about with a zero stop, which the run's own
// record answers with nothing.
func (s *Store) StandingStopDecision(run State, stop RunStop, at time.Time) (StandingStopDecision, bool, error) {
	return s.StopDecisionReading().StandingStopDecision(run, stop, at)
}

// StopDecisionReading is the one reading of decisions (Store.StandingStopDecision)
// for a caller that asks it about many runs at one moment, such as one sweep of
// the carry-out. It takes the docket's decision log and the re-run records the
// first time a stop needs either and keeps what it took, and each item's triage
// record the first time it is asked about the item, so a sweep over every
// stopped run asks for each of them once rather than once a run, and answers
// every run from the same records. The log and the records are read from disk
// only where they changed since this process last read them (closureLogCache,
// rerunCache), so later sweeps of a pass read nothing nobody wrote. Asked about
// one run, it reads exactly what Store.StandingStopDecision reads.
//
// It writes nothing, and what it keeps is what the records held when it first
// read them. A caller that writes one of them, or wants what another process
// wrote since, builds a new reading: a reading is for one pass over the records,
// never for keeping.
type StopDecisionReading struct {
	store *Store

	mu           sync.Mutex
	logRead      bool
	logClosures  map[string][]triage.Closure
	logErr       error
	rerunsRead   bool
	reruns       []Rerun
	rerunsErr    error
	countersRead map[string]countersRead
}

type countersRead struct {
	counters TriageCounters
	err      error
}

// StopDecisionReading starts one reading of decisions over this store.
func (s *Store) StopDecisionReading() *StopDecisionReading {
	return &StopDecisionReading{store: s, countersRead: make(map[string]countersRead)}
}

// decisionLog is the docket's decision log this store's runs are decided in.
func (s *Store) decisionLog() *DocketStore {
	return &DocketStore{root: filepath.Dir(s.root), productID: s.productID, runs: s, now: time.Now}
}

// readsLogOf reports whether this reading's decision log is docket's own.
func (r *StopDecisionReading) readsLogOf(docket *DocketStore) bool {
	log := r.store.decisionLog()
	return docket != nil && docket.ClosurePath() == log.ClosurePath() && docket.productID == log.productID
}

// closures is the docket's decision log, read the first time it is asked for.
func (r *StopDecisionReading) closures() (map[string][]triage.Closure, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.logRead {
		r.logClosures, r.logErr = r.store.decisionLog().Closures()
		r.logRead = true
	}
	return r.logClosures, r.logErr
}

// Claimed is RerunStore.Claimed answered from the re-run records as this
// reading first read them.
func (r *StopDecisionReading) Claimed(workItemID string) ([]Rerun, error) {
	id := strings.TrimSpace(workItemID)
	if id == "" {
		return nil, errors.New("a work item is required to read the re-runs taken of its stoppages")
	}
	r.mu.Lock()
	if !r.rerunsRead {
		r.reruns, r.rerunsErr = r.store.Reruns().List()
		r.rerunsRead = true
	}
	recorded, err := r.reruns, r.rerunsErr
	r.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return claimedOf(recorded, id), nil
}

// ReadsRerunsAt reports whether this reading's re-run records are the ones
// kept in root (RerunStore.Root), so a caller holding that store may ask the
// reading in its place.
func (r *StopDecisionReading) ReadsRerunsAt(root string) bool {
	return root != "" && filepath.Clean(root) == filepath.Clean(r.store.Reruns().Root())
}

// Counters is TriageStore.Counters for this store's items, each item's record
// read the first time it is asked for.
func (r *StopDecisionReading) Counters(workItemID string) (TriageCounters, error) {
	id := strings.TrimSpace(workItemID)
	r.mu.Lock()
	known, seen := r.countersRead[id]
	r.mu.Unlock()
	if seen {
		return known.counters, known.err
	}
	counters, err := r.store.Triage().Counters(id)
	r.mu.Lock()
	r.countersRead[id] = countersRead{counters: counters, err: err}
	r.mu.Unlock()
	return counters, err
}

// StandingStopDecision is Store.StandingStopDecision answered from this
// reading's records.
func (r *StopDecisionReading) StandingStopDecision(run State, stop RunStop, at time.Time) (StandingStopDecision, bool, error) {
	var counters TriageCounters
	if strings.TrimSpace(run.WorkItemID) != "" {
		read, err := r.Counters(run.WorkItemID)
		if err != nil {
			return StandingStopDecision{}, false, fmt.Errorf("read the triage record of %s beside run %s's stop: %w", run.WorkItemID, run.RunID, err)
		}
		counters = read
	}
	from, until := stopWindow(run, stop)
	if decision, found := run.StopDecisionOf(stop); found {
		if decision.Harness {
			logged, fromLog, err := r.loggedDecisionFor(run, from, until)
			if err != nil {
				return StandingStopDecision{}, false, err
			}
			if later, found := laterRoleDecision(run, stop, counters, decision, logged, fromLog, at); found {
				return r.claimed(run, later), true, nil
			}
		}
		return r.claimed(run, standingOf(run, counters, decision, StopDecisionOnRunRecord, decision.closure(), at)), true, nil
	}
	logged, fromLog, err := r.loggedDecisionFor(run, from, until)
	if err != nil {
		return StandingStopDecision{}, false, err
	}
	standing, found := standingInOlderRecords(run, stop, counters, logged, fromLog, at)
	if !found {
		return StandingStopDecision{}, false, nil
	}
	return r.claimed(run, standing), true, nil
}

// StandingStopDecisionIn is StandingStopDecision for a caller holding the
// item's triage record and no run store, such as a surface built over the two
// records alone. It reads the run's own record first and the item's triage
// record after it exactly as StandingStopDecision does; the docket's decision
// log and the item's re-run claims are not read, so a decision held only in the
// log is not found, and a re-run already claimed still reads as one to carry
// out. Where nothing is found, the decision is empty and its Rule still carries
// what the item's record says of the run without one (undecidedRule).
func StandingStopDecisionIn(run State, stop RunStop, counters TriageCounters, at time.Time) (StandingStopDecision, bool) {
	if decision, found := run.StopDecisionOf(stop); found {
		if later, found := laterRoleDecision(run, stop, counters, decision, triage.Closure{}, false, at); decision.Harness && found {
			return later, true
		}
		return standingOf(run, counters, decision, StopDecisionOnRunRecord, decision.closure(), at), true
	}
	if standing, found := standingInOlderRecords(run, stop, counters, triage.Closure{}, false, at); found {
		return standing, true
	}
	return StandingStopDecision{Rule: undecidedRule(run, counters), runID: strings.TrimSpace(run.RunID)}, false
}

// undecidedRule is what the item's triage record says of a run no decision
// stands about, in the shape the shared carry-out rule reads: nothing decided,
// with the item's outstanding grant and any carry-out finding about the run
// carried as TriageCounters.StandingOf carries them, so a surface showing the
// figures for an undecided stop shows what it always did.
func undecidedRule(run State, counters TriageCounters) triage.Standing {
	_, refused := counters.RefusedCarryOutAbout(run.RunID, TriageDecision{}, false)
	finding, found := counters.CarryOutOf(run.RunID)
	settled := found && finding.Cause == triage.CarryOutNoLongerApplies
	return triage.Standing{GrantOutstanding: counters.GrantOutstanding(), Refused: refused, NoLongerApplies: settled}
}

// laterRoleDecision is a role's decision the two older records keep about the
// stop, made after the harness's own closure of it on the run's record. The
// harness's closures are written to the run's record while the writers of
// roles' decisions still write to the older records, so a role deciding after
// the harness closed the stop is the later word, as it was when both were kept
// in the older records.
func laterRoleDecision(run State, stop RunStop, counters TriageCounters, closure RecordedStopDecision, logged triage.Closure, fromLog bool, at time.Time) (StandingStopDecision, bool) {
	standing, found := standingInOlderRecords(run, stop, counters, logged, fromLog, at)
	if !found || !isRoleWord(standing.Decision.Decision) || !standing.Decision.DecidedAt.After(closure.DecidedAt) {
		return StandingStopDecision{}, false
	}
	return standing, true
}

// standingInOlderRecords is the decision the two older records keep about a
// stop the run's own list has no decision for, with logged the docket log's
// latest decision within the stop's window where fromLog says there is one.
func standingInOlderRecords(run State, stop RunStop, counters TriageCounters, logged triage.Closure, fromLog bool, at time.Time) (StandingStopDecision, bool) {
	asBefore := len(run.StopDecisions) == 0
	from, until := stopWindow(run, stop)
	itemFrom, itemUntil := from, until
	if asBefore {
		itemFrom, itemUntil = time.Time{}, time.Time{}
	}
	item, itemDecision, fromItem := itemDecisionFor(run, stop, counters, itemFrom, itemUntil, asBefore)
	// Read as before, the item's record answers wherever it holds a decision
	// about the run, as TriageCounters.DecisionOf did: the log can disagree with
	// it on purpose, as where a wait naming no work was recorded over a repair or
	// re-run still to be carried out, which the item's record keeps standing
	// (TriageDecision.KeepsStanding) while the log takes the wait. Where the
	// item's record holds none, only a role's decision in the log stands: the
	// harness's own closures were never read as decisions about the run, and are
	// read off the docket entry they close.
	if asBefore && fromLog && (fromItem || !slices.Contains(TriageDecisionVocabulary(), strings.TrimSpace(logged.Decision))) {
		fromLog = false
	}
	// The development manager's decisions were written to both older records at
	// once, a moment apart, so the log's copy is read only where it says
	// something the item's record does not: a later decision of another word,
	// such as the harness's own closure.
	if fromLog && (!fromItem || (logged.ClosedAt.After(itemDecision.DecidedAt) && strings.TrimSpace(logged.Decision) != itemDecision.Decision)) {
		return standingOf(run, counters, decisionOfClosure(logged, stop), StopDecisionInDecisionLog, logged, at), true
	}
	if fromItem {
		standing := StandingStopDecision{Decision: itemDecision, Source: StopDecisionOnItemRecord, Holds: true, runID: strings.TrimSpace(run.RunID), item: item}
		standing.RepairContinued = itemDecision.Decision == TriageDecisionRepair && run.RepairContinuedSince(itemDecision.DecidedAt)
		standing.Rule = counters.StandingOf(run)
		standing.ToCarryOut = triage.AwaitingCarryOut(standing.Rule)
		return standing, true
	}
	return StandingStopDecision{}, false
}

// claimed is a standing decision with a re-run the item's claims show started
// since it was decided read as no longer to carry out (notRerunSince).
func (r *StopDecisionReading) claimed(run State, standing StandingStopDecision) StandingStopDecision {
	standing.ToCarryOut = standing.ToCarryOut && r.notRerunSince(run, standing.Decision)
	return standing
}

// StandingAboutRun is the decision standing about a run's latest stop, as the
// item the run was made for reads it. A run with no stop on its record is asked
// about with a zero stop, which the run's own record answers with nothing and
// the item's triage record answers as it always did.
func (s *Store) StandingAboutRun(run State, at time.Time) (StandingStopDecision, bool, error) {
	stop, _ := run.LatestStop()
	return s.StandingStopDecision(run, stop, at)
}

// StandingAboutRunIn is StandingAboutRun for a caller holding the item's triage
// record and no run store (StandingStopDecisionIn).
func StandingAboutRunIn(run State, counters TriageCounters, at time.Time) (StandingStopDecision, bool) {
	stop, _ := run.LatestStop()
	return StandingStopDecisionIn(run, stop, counters, at)
}

// StandingAboutItem is the decision standing about each run of one item that
// any record keeps one about, oldest decision first: each run given that
// belongs to the item, and each run the item's triage record keeps a decision
// about that is not among them, asked about as a run with no record of its own.
// It is what a reader asks that looks at every decision about an item rather
// than at one run, such as the holds on the item and a start decision.
func (s *Store) StandingAboutItem(workItemID string, runs []State, at time.Time) ([]StandingStopDecision, error) {
	counters, err := s.Triage().Counters(workItemID)
	if err != nil {
		return nil, fmt.Errorf("read the triage record of %s: %w", workItemID, err)
	}
	return StandingAboutItemBy(workItemID, runs, counters, func(run State) (StandingStopDecision, bool, error) {
		return s.StandingAboutRun(run, at)
	})
}

// StandingAboutItemIn is StandingAboutItem for a caller holding the item's
// triage record and no run store (StandingStopDecisionIn).
func StandingAboutItemIn(workItemID string, runs []State, counters TriageCounters, at time.Time) []StandingStopDecision {
	standing, _ := StandingAboutItemBy(workItemID, runs, counters, func(run State) (StandingStopDecision, bool, error) {
		decision, found := StandingAboutRunIn(run, counters, at)
		return decision, found, nil
	})
	return standing
}

// StandingAboutItemBy is StandingAboutItem with each run asked about through
// read, for a caller that holds its own form of the one reading, such as the
// carry-out's reading of each run once a pass. The item's triage record says
// which runs it keeps a decision about, and which decisions name no run;
// read is what says which decision stands about each run.
func StandingAboutItemBy(workItemID string, runs []State, counters TriageCounters, read func(State) (StandingStopDecision, bool, error)) ([]StandingStopDecision, error) {
	var standing []StandingStopDecision
	for _, run := range itemRuns(workItemID, runs, counters) {
		decision, found, err := read(run)
		if err != nil {
			return nil, err
		}
		if found {
			standing = append(standing, decision)
		}
	}
	return byDecisionTime(append(standing, unnamedDecisions(counters)...)), nil
}

// unnamedDecisions is each decision the item's triage record keeps that names
// no run, as the record keeps it. No run can be asked about it, and a reader
// such as the holds on the item still has to see it to say that its run
// reference cannot be reconciled.
func unnamedDecisions(counters TriageCounters) []StandingStopDecision {
	var unnamed []StandingStopDecision
	for _, decision := range counters.Decisions {
		if strings.TrimSpace(decision.RunID) != "" {
			continue
		}
		recorded := recordedOfTriageDecision(decision, StopBinding{})
		unnamed = append(unnamed, StandingStopDecision{Decision: recorded, Source: StopDecisionOnItemRecord, Holds: true, item: decision, Rule: counters.Standing(decision.RunID)})
	}
	return unnamed
}

// LatestStanding is the decision decided last among those given, oldest
// first as StandingAboutItem orders them, and whether there is one.
func LatestStanding(standing []StandingStopDecision) (StandingStopDecision, bool) {
	if len(standing) == 0 {
		return StandingStopDecision{}, false
	}
	return standing[len(standing)-1], true
}

// RefusedCarryOutIn is the refusal standing about the decision the one reading
// of decisions finds about the run (StandingAboutRunIn), for a caller holding
// the item's triage record and no run store. A refusal recorded about a
// decision a later one replaced, on either record, does not stand.
func RefusedCarryOutIn(run State, counters TriageCounters, at time.Time) (TriageCarryOut, bool) {
	standing, decided := StandingAboutRunIn(run, counters, at)
	return counters.RefusedCarryOutAbout(run.RunID, standing.TriageDecision(), decided)
}

// CarryOutFindingsIn counts the item's carry-out findings as they stand, each
// judged against the decision the one reading of decisions finds about its run
// (CarryOutFindingsAbout): the run as given where it is among runs, and
// otherwise a run with no record of its own, which reads the item's triage
// record as before.
func CarryOutFindingsIn(runs []State, counters TriageCounters, at time.Time) (refused, unattempted int) {
	byRun := make(map[string]State, len(runs))
	for _, run := range runs {
		byRun[run.RunID] = run
	}
	return counters.CarryOutFindingsAbout(func(runID string) (TriageDecision, bool) {
		run, known := byRun[runID]
		if !known {
			run = State{RunID: runID}
		}
		standing, decided := StandingAboutRunIn(run, counters, at)
		return standing.TriageDecision(), decided
	})
}

// StopsInFlight is every decision the item's triage record keeps to stop one
// of its runs in flight, oldest first. A stop answers no stop of a run
// (AnswersStop), so it is never kept on a run's own record and is not replaced
// by a later decision about a stop: the item's record is the one that keeps
// it, and this is how a reader outside this package reads it there.
func StopsInFlight(counters TriageCounters) []TriageDecision {
	var stops []TriageDecision
	for _, decision := range counters.Decisions {
		if decision.Decision == TriageDecisionStop {
			stops = append(stops, decision)
		}
	}
	return stops
}

// itemRuns is each run of the item to ask about: the runs given that belong to
// it, then a run with no record for each run the item's triage record names
// and none of them is.
func itemRuns(workItemID string, runs []State, counters TriageCounters) []State {
	var asked []State
	seen := make(map[string]bool)
	for _, run := range runs {
		id := strings.TrimSpace(run.RunID)
		if id == "" || run.WorkItemID != workItemID || seen[id] {
			continue
		}
		seen[id] = true
		asked = append(asked, run)
	}
	for _, decision := range counters.Decisions {
		id := strings.TrimSpace(decision.RunID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		asked = append(asked, State{RunID: id, WorkItemID: workItemID})
	}
	return asked
}

// byDecisionTime orders standing decisions oldest first, keeping the order
// given for two decided at the same moment.
func byDecisionTime(standing []StandingStopDecision) []StandingStopDecision {
	slices.SortStableFunc(standing, func(a, b StandingStopDecision) int { return a.Decision.DecidedAt.Compare(b.Decision.DecidedAt) })
	return standing
}

// stopWindow is when a decision about this stop can have been made: from the
// stop, and before the run's next stop where there is one.
func stopWindow(run State, stop RunStop) (time.Time, time.Time) {
	var until time.Time
	for index, recorded := range run.Stops {
		if recorded.Attempt == stop.Attempt && recorded.StoppedAt.Equal(stop.StoppedAt) && index+1 < len(run.Stops) {
			until = run.Stops[index+1].StoppedAt
		}
	}
	return stop.StoppedAt, until
}

func within(at, from, until time.Time) bool {
	return !at.Before(from) && (until.IsZero() || at.Before(until))
}

// itemDecisionFor is the decision the item's triage record keeps about the run,
// where it answers this stop, whole and in the run record's shape. The record
// keeps the latest decision per run, so a decision about a later stop leaves an
// earlier one with none there. Read as before (StandingStopDecision), a decision
// that answers no stop is taken too, as every reader took it then.
func itemDecisionFor(run State, stop RunStop, counters TriageCounters, from, until time.Time, asBefore bool) (TriageDecision, RecordedStopDecision, bool) {
	decision, found := counters.DecisionOf(run.RunID)
	if !found || (!asBefore && !AnswersStop(decision.Decision)) || !within(decision.DecidedAt, from, until) {
		return TriageDecision{}, RecordedStopDecision{}, false
	}
	return decision, recordedOfTriageDecision(decision, StopBinding{Attempt: stop.Attempt, StoppedAt: stop.StoppedAt}), true
}

// recordedOfTriageDecision is a decision the item's triage record keeps, in the
// run record's shape, carrying everything that record keeps for it.
func recordedOfTriageDecision(decision TriageDecision, stop StopBinding) RecordedStopDecision {
	return RecordedStopDecision{
		Stop:           stop,
		Decision:       decision.Decision,
		Reason:         decision.Reason,
		DecidedBy:      decision.DecidedBy,
		Conversation:   decision.Conversation,
		Turn:           decision.Turn,
		DecidedAt:      decision.DecidedAt,
		Attempts:       decision.Rounds,
		WaitsOn:        decision.WaitsOn,
		EscalatedTo:    decision.EscalatedTo,
		OperatorReason: decision.OperatorReason,
		Credential:     decision.Credential,
		Hand:           decision.Hand,
		Replaces:       decision.Replaces,
		SupersededBy:   decision.SupersededBy,
	}
}

// stopKeys are the docket keys a stop of a run is listed under.
func stopKeys(runID string) []string {
	return []string{
		triage.Key(triage.ClassStoppedRun, runID),
		triage.Key(triage.ClassUnstartedRun, runID),
		triage.Key(triage.ClassEscalation, runID),
	}
}

// loggedDecisionFor is the latest decision the docket's decision log keeps
// about this run's stop, under any key a stop of a run is listed under. A log
// that does not exist yet holds none.
func (r *StopDecisionReading) loggedDecisionFor(run State, from, until time.Time) (triage.Closure, bool, error) {
	closures, err := r.closures()
	if err != nil {
		return triage.Closure{}, false, fmt.Errorf("read the docket's decisions beside run %s's stop: %w", run.RunID, err)
	}
	var latest triage.Closure
	found := false
	for _, key := range stopKeys(run.RunID) {
		if decided, ok := decisionWithin(closures[key], from, until); ok && (!found || decided.ClosedAt.After(latest.ClosedAt)) {
			latest, found = decided, true
		}
	}
	return latest, found, nil
}

// decisionOfClosure is a decision from the docket's log in the shape the run's
// record keeps.
func decisionOfClosure(closure triage.Closure, stop RunStop) RecordedStopDecision {
	return RecordedStopDecision{
		Stop:         StopBinding{Attempt: stop.Attempt, StoppedAt: stop.StoppedAt},
		Decision:     strings.TrimSpace(closure.Decision),
		Reason:       closure.Reason,
		DecidedBy:    closure.DecidedBy,
		DecidedAt:    closure.ClosedAt,
		WaitsOn:      closure.WaitsOn,
		RevisitAfter: closure.RevisitAfter,
		Landed:       closure.Landed,
	}
}

// standingOf is what a decision read from the run's record or the docket's log
// still asks for. Whether the harness was refused carrying it out, or found it
// no longer applies, is still kept on the item's triage record, and is read
// there for this decision alone. Whether a re-run was claimed since is the
// store's to add (Store.claimed).
func standingOf(run State, counters TriageCounters, decision RecordedStopDecision, source StopDecisionSource, closure triage.Closure, at time.Time) StandingStopDecision {
	standing := StandingStopDecision{Decision: decision, Source: source, Holds: closure.Holds(at), runID: strings.TrimSpace(run.RunID)}
	word := decision.Decision
	shared := triage.Standing{
		Decided: true,
		Spends:  word == TriageDecisionRepair || word == TriageDecisionRerun || word == TriageDecisionRearm,
		Repair:  word == TriageDecisionRepair,
	}
	standing.RepairContinued = shared.Repair && run.RepairContinuedSince(decision.DecidedAt)
	shared.GrantOutstanding = shared.Repair && !standing.RepairContinued
	if finding, found := counters.CarryOutOf(run.RunID); found && finding.AboutDecision(word, decision.DecidedAt) {
		if finding.Cause == triage.CarryOutNoLongerApplies {
			shared.NoLongerApplies = true
		} else if !finding.Waiting && !finding.Unattempted {
			shared.Refused = true
		}
		shared.WaitsOnParking = finding.WaitsOnParking()
		shared.WaitsOnNamedEpics = finding.WaitsOnNamedEpics()
	}
	standing.ToCarryOut = standing.Holds && triage.AwaitingCarryOut(shared)
	// A decision that no longer holds, such as a wait that lapsed, decides
	// nothing; a repair carried out since leaves the stop after it undecided, as
	// the item's record reduces one (TriageCounters.StandingOf).
	shared.Decided = standing.Holds && !standing.RepairContinued
	if standing.RepairContinued {
		shared.CarriedOut = true
		shared.Refused = false
	}
	standing.Rule = shared
	return standing
}

// notRerunSince reports a re-run decision the harness has not started yet, and
// is true of every other decision: a claim on the run taken since the decision,
// and not given back, is the re-run carried out. A claim list that cannot be
// read is read as no claim, which keeps the decision rather than losing it.
func (r *StopDecisionReading) notRerunSince(run State, decision RecordedStopDecision) bool {
	if decision.Decision != TriageDecisionRerun || strings.TrimSpace(run.WorkItemID) == "" {
		return true
	}
	claims, err := r.Claimed(run.WorkItemID)
	if err != nil {
		return true
	}
	return !rerunClaimedSince(claims, TriageDecision{RunID: run.RunID, DecidedAt: decision.DecidedAt})
}

// WithStopDecisionsFrom is the run's holder taking in the decisions the
// harness wrote onto its run's record while it held the run, such as the
// closures of its item's earlier stops it makes as its item closes. Before is
// the record as stored when the holder's copy was last in step with it, and
// after the record as stored once the closures were written. Where they differ
// in the run's decisions alone, the holder's copy takes those decisions and the
// stored revision, and keeps everything else it holds, saved or not, so its
// next save is made from a copy in step with the store. Where anything else
// changed between them, the copy is returned as held, and the next save is
// refused as any save over another writer's update is.
func WithStopDecisionsFrom(held, before, after State) State {
	if held.Revision != before.Revision || after.Revision == before.Revision {
		return held
	}
	if fields := differingFields(before, after); len(fields) != 1 || fields[0] != "stop_decisions" {
		return held
	}
	held.StopDecisions = after.StopDecisions
	held.Revision = after.Revision
	return held
}
