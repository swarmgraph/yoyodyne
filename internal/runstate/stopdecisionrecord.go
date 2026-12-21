package runstate

// Where a decision answering a stop is written, and how the one standing for a
// stop is read (docs/designs/stopped-runs-decisions.md, section 3).
//
// RecordStopDecision is the one function that writes a decision answering a
// stop of a run that has a run record: it passes the decision through
// CheckStopDecision (stopdecision.go) and appends it to the run's own list of
// decisions through the store's narrow update, so a save by the run's worker
// never overwrites it. StandingStopDecision is the one function that reads which
// decision stands for a stop: the run's own list first, and the two older
// records, the item's triage record and the docket's decision log, only for a
// stop the run's list has no decision for. DecisionAboutRun is the same
// reading for the callers that carry a decision out and already hold the item's
// triage record: the carry-out, re-run claims and replaced re-runs, and repair
// continuation.
//
// The writers still write where they wrote before; moving them onto
// RecordStopDecision is later work, and every reader is moved onto
// StandingStopDecision before any writer is, so no decision goes unread.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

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
	// Decision is the word from TriageDecisionVocabulary, one that answers a
	// stop (AnswersStop).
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
	decision := strings.TrimSpace(d.Decision)
	if !AnswersStop(decision) {
		problems = append(problems, fmt.Errorf("%q is not a decision that answers a stop", d.Decision))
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
	switch conversation := strings.TrimSpace(d.Conversation); {
	case conversation == "":
		problems = append(problems, errors.New("a decision on a stop names the conversation it was recorded in"))
	case len(conversation) > MaxTriageDecisionConversationBytes:
		problems = append(problems, fmt.Errorf("the conversation is %d bytes, limit is %d", len(conversation), MaxTriageDecisionConversationBytes))
	}
	if d.Turn < 0 {
		problems = append(problems, fmt.Errorf("turn %d is not a turn", d.Turn))
	}
	if d.DecidedAt.IsZero() {
		problems = append(problems, errors.New("a decision on a stop records when it was made"))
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
	return errors.Join(problems...)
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
	Reason       string
	Conversation string
	Turn         int
	At           time.Time
	// Attempts is what a repair grants. Taking them from the item's budget is
	// not done here yet (section 4 of the decisions design).
	Attempts     int
	WaitsOn      string
	RevisitAfter time.Time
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
	if record.Binding == nil {
		return RecordedStopDecision{}, false, fmt.Errorf("run %s keeps no stop on its record for a decision to answer, so nothing was recorded", state.RunID)
	}
	id, err := NewStopDecisionID()
	if err != nil {
		return RecordedStopDecision{}, false, err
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
	}
	if !record.RevisitAfter.IsZero() {
		decision.RevisitAfter = record.RevisitAfter.UTC()
	}
	if err := decision.Validate(); err != nil {
		return RecordedStopDecision{}, false, fmt.Errorf("record a decision on run %s's stop: %w", state.RunID, err)
	}
	written, err := s.Update(ctx, state.RunID, StopDecisionRecorded{Decision: decision})
	if err != nil {
		return RecordedStopDecision{}, false, err
	}
	stop, _ := written.stopOfBinding(decision.Stop)
	standing, _ := written.StopDecisionOf(stop)
	return standing, standing.ID == decision.ID, nil
}

// StopDecisionRecorded appends one decision to the run's list of decisions on
// its stops. It refuses one bound to a stop or a state the stored record is no
// longer at, and changes nothing where the decision standing for that stop
// still holds and this one does not replace it.
type StopDecisionRecorded struct {
	Decision RecordedStopDecision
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
		if held.Holds(u.Decision.DecidedAt) && !RoleDecisionReplaces(u.Decision.closure(), held) {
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
	// ToCarryOut is a repair, re-run or re-arm the harness has still to carry
	// out, by the shared rule (triage.AwaitingCarryOut).
	ToCarryOut bool
}

// StandingStopDecision answers which decision stands for one stop of a run and
// whether it is still to be carried out. A decision on the run's own record is
// read in preference to the older records. Only where the run's record has no
// decision for the stop are the item's triage record and the docket's decision
// log read, and a decision there answers the stop only where it was made at or
// after the stop and before the run's next stop. It reports false where no
// record holds a decision for the stop.
func (s *Store) StandingStopDecision(run State, stop RunStop, at time.Time) (StandingStopDecision, bool, error) {
	var counters TriageCounters
	if strings.TrimSpace(run.WorkItemID) != "" {
		read, err := s.Triage().Counters(run.WorkItemID)
		if err != nil {
			return StandingStopDecision{}, false, fmt.Errorf("read the triage record of %s beside run %s's stop: %w", run.WorkItemID, run.RunID, err)
		}
		counters = read
	}
	if decision, found := run.StopDecisionOf(stop); found {
		return s.standingOf(run, counters, decision, StopDecisionOnRunRecord, decision.closure(), at), true, nil
	}
	from, until := stopWindow(run, stop)
	itemDecision, fromItem := itemDecisionFor(run, stop, counters, from, until)
	logged, fromLog, err := s.loggedDecisionFor(run, from, until)
	if err != nil {
		return StandingStopDecision{}, false, err
	}
	// The development manager's decisions were written to both older records at
	// once, a moment apart, so the log's copy is read only where it says
	// something the item's record does not: a later decision of another word,
	// such as the harness's own closure.
	if fromLog && (!fromItem || (logged.ClosedAt.After(itemDecision.DecidedAt) && strings.TrimSpace(logged.Decision) != itemDecision.Decision)) {
		return s.standingOf(run, counters, decisionOfClosure(logged, stop), StopDecisionInDecisionLog, logged, at), true, nil
	}
	if fromItem {
		standing := StandingStopDecision{Decision: itemDecision, Source: StopDecisionOnItemRecord, Holds: true}
		standing.ToCarryOut = triage.AwaitingCarryOut(counters.StandingOf(run)) && s.notRerunSince(run, itemDecision)
		return standing, true, nil
	}
	return StandingStopDecision{}, false, nil
}

// RunDecision is the decision standing about a run, in the shape the item's
// triage record keeps one, as DecisionAboutRun reads it.
type RunDecision struct {
	TriageDecision
	// Source is the record it was read from: the run's own record, or the item's
	// triage record.
	Source StopDecisionSource
	// ID is the recorded decision's identifier, on a decision read from the run's
	// own record; a decision from the item's triage record has none.
	ID string
}

// OnRunRecord reports a decision read from the run's own record.
func (d RunDecision) OnRunRecord() bool { return d.Source == StopDecisionOnRunRecord }

// DecisionAboutRun is StandingStopDecision's reading for a caller that already
// holds the item's triage record and acts on a decision rather than showing one:
// the carry-out of repairs and re-runs, re-run claims and replaced re-runs, and
// repair continuation. Those callers take the decision in the triage record's
// shape and answer what is still to be carried out by their own guards, which
// read the claims and continuations on the item's runs.
//
// The run's own record is read first, as StandingStopDecision reads it: the
// latest decision it keeps answering the run's latest stop. Where it keeps none
// for that stop, the latest decision about the run in either record is the one
// that stands, so a decision the run's record keeps about an earlier stop is
// not outranked by an older one on the item's record, and the callers' guards
// find it carried out as they find an item-record decision carried out. A run
// whose own record keeps no decision is read from the item's triage record
// exactly as those callers read it before decisions were kept on the run
// record (TriageCounters.DecisionOf), without the window StandingStopDecision
// holds an older decision to, so that a decision held only there is acted on as
// it always was.
func DecisionAboutRun(run State, counters TriageCounters) (RunDecision, bool) {
	if stop, stopped := run.LatestStop(); stopped {
		if recorded, found := run.StopDecisionOf(stop); found {
			return recorded.runDecision(run.RunID), true
		}
	}
	itemDecision, fromItem := counters.DecisionOf(run.RunID)
	if count := len(run.StopDecisions); count > 0 {
		latest := run.StopDecisions[count-1]
		if !fromItem || latest.DecidedAt.After(itemDecision.DecidedAt) {
			return latest.runDecision(run.RunID), true
		}
	}
	return RunDecision{TriageDecision: itemDecision, Source: StopDecisionOnItemRecord}, fromItem
}

// runDecision is the recorded decision in the triage record's shape. What a
// repair grants is the attempts it names, which the triage record keeps as the
// rounds it reserved.
func (d RecordedStopDecision) runDecision(runID string) RunDecision {
	return RunDecision{
		TriageDecision: TriageDecision{
			Decision:     d.Decision,
			RunID:        strings.TrimSpace(runID),
			Reason:       d.Reason,
			DecidedBy:    d.DecidedBy,
			Conversation: d.Conversation,
			Turn:         d.Turn,
			DecidedAt:    d.DecidedAt,
			Rounds:       d.Attempts,
			WaitsOn:      d.WaitsOn,
		},
		Source: StopDecisionOnRunRecord,
		ID:     d.ID,
	}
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
// where it answers this stop. The record keeps the latest decision per run, so
// a decision about a later stop leaves an earlier one with none there.
func itemDecisionFor(run State, stop RunStop, counters TriageCounters, from, until time.Time) (RecordedStopDecision, bool) {
	decision, found := counters.DecisionOf(run.RunID)
	if !found || !AnswersStop(decision.Decision) || !within(decision.DecidedAt, from, until) {
		return RecordedStopDecision{}, false
	}
	return RecordedStopDecision{
		Stop:         StopBinding{Attempt: stop.Attempt, StoppedAt: stop.StoppedAt},
		Decision:     decision.Decision,
		Reason:       decision.Reason,
		DecidedBy:    decision.DecidedBy,
		Conversation: decision.Conversation,
		Turn:         decision.Turn,
		DecidedAt:    decision.DecidedAt,
		Attempts:     decision.Rounds,
		WaitsOn:      decision.WaitsOn,
	}, true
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
func (s *Store) loggedDecisionFor(run State, from, until time.Time) (triage.Closure, bool, error) {
	log := &DocketStore{root: filepath.Dir(s.root), productID: s.productID, runs: s, now: time.Now}
	closures, err := log.Closures()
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
	}
}

// standingOf is what a decision read from the run's record or the docket's log
// still asks for. Whether the harness was refused carrying it out, or found it
// no longer applies, is still kept on the item's triage record, and is read
// there for this decision alone.
func (s *Store) standingOf(run State, counters TriageCounters, decision RecordedStopDecision, source StopDecisionSource, closure triage.Closure, at time.Time) StandingStopDecision {
	standing := StandingStopDecision{Decision: decision, Source: source, Holds: closure.Holds(at)}
	word := decision.Decision
	shared := triage.Standing{
		Decided: true,
		Spends:  word == TriageDecisionRepair || word == TriageDecisionRerun || word == TriageDecisionRearm,
		Repair:  word == TriageDecisionRepair,
	}
	shared.GrantOutstanding = shared.Repair && !run.RepairContinuedSince(decision.DecidedAt)
	if finding, found := counters.CarryOutOf(run.RunID); found && finding.AboutDecision(word, decision.DecidedAt) {
		if finding.Cause == triage.CarryOutNoLongerApplies {
			shared.NoLongerApplies = true
		} else if !finding.Waiting && !finding.Unattempted {
			shared.Refused = true
		}
		shared.WaitsOnParking = finding.WaitsOnParking()
		shared.WaitsOnNamedEpics = finding.WaitsOnNamedEpics()
	}
	standing.ToCarryOut = standing.Holds && triage.AwaitingCarryOut(shared) && s.notRerunSince(run, decision)
	return standing
}

// notRerunSince reports a re-run decision the harness has not started yet, and
// is true of every other decision: a claim on the run taken since the decision,
// and not given back, is the re-run carried out. A claim list that cannot be
// read is read as no claim, which keeps the decision rather than losing it.
func (s *Store) notRerunSince(run State, decision RecordedStopDecision) bool {
	if decision.Decision != TriageDecisionRerun || strings.TrimSpace(run.WorkItemID) == "" {
		return true
	}
	claims, err := s.Reruns().Claimed(run.WorkItemID)
	if err != nil {
		return true
	}
	return !rerunClaimedSince(claims, TriageDecision{RunID: run.RunID, DecidedAt: decision.DecidedAt})
}
