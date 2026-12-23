package runstate

// What the development manager's recovery tool, run.recover, writes on a run.
//
// The tool is specified in "The five capabilities" and the sections after it of
// docs/designs/fresh-factory-health-and-preserved-run-recovery.md, and the code
// that carries a request out is internal/runrecover. What is here is only the
// part that has to outlive the conversation that asked: the request itself,
// recorded on the run under the run's lease in the same write as its effect, so
// a repeat of the request, a restart, or a response that never reached its
// caller can always be settled by reading the run; the unresolved hold a request
// can leave; and the continuation a request asks the work session to carry out.
//
// The request and its effect are one write on purpose. Applied is the request's
// entry on the record with its effect beside it, so a reader that finds the
// entry has found the effect, and one that does not find it has found that
// nothing happened. A request whose entry is recorded and whose outcome is not
// is one whose writer could not read its own write back; the next request
// under the lease reads it back and says so.

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// RecoveryAction is one action of run.recover. The list is closed, and it is
// the list of the development manager's decisions in step 3 of
// docs/designs/stopped-runs-design.md (section 6) with the release of a finished run's
// reservation added, in the design's order.
type RecoveryAction string

const (
	RecoverContinue    RecoveryAction = "continue"
	RecoverRepair      RecoveryAction = "repair"
	RecoverRerun       RecoveryAction = "rerun"
	RecoverFinishMerge RecoveryAction = "finish the merge"
	RecoverWait        RecoveryAction = "wait"
	RecoverGiveBack    RecoveryAction = "give the item back"
	RecoverHold        RecoveryAction = "record an unresolved hold"
	RecoverAsk         RecoveryAction = "ask the lead product manager"
	RecoverRelease     RecoveryAction = "release the reservation"
)

var recoveryActions = []RecoveryAction{
	RecoverContinue, RecoverRepair, RecoverRerun, RecoverFinishMerge, RecoverWait,
	RecoverGiveBack, RecoverHold, RecoverAsk, RecoverRelease,
}

// RecoveryActions is the closed list, in the design's order.
func RecoveryActions() []RecoveryAction { return append([]RecoveryAction(nil), recoveryActions...) }

// Known reports an action on the closed list.
func (a RecoveryAction) Known() bool {
	for _, known := range recoveryActions {
		if a == known {
			return true
		}
	}
	return false
}

// MaxRecoveryRequests is how many requests one run keeps. The oldest is let go
// first. A request older than any observation it could have rested on is
// refused for its observation's age before its identifier is looked for, so
// letting one go loses nothing a repeat could still have been told.
const MaxRecoveryRequests = 16

// RecoveryOutcome is what a recorded request came to. A request a
// conversation sends is recorded only when it reaches its write, so a refusal
// of one is never recorded: it changed nothing, including this record. A
// decision from the list that the harness carries out is recorded before its
// act and its result after (runrecover's carry.go), so that one is recorded
// carrying, and then applied or refused.
type RecoveryOutcome string

const (
	// RecoveryPending is a request written with its effect whose writer had not
	// yet read the write back. Its effect is on the record, because the two are
	// one write; what is not known is only whether the caller was told.
	RecoveryPending RecoveryOutcome = ""
	RecoveryApplied RecoveryOutcome = "applied"
	// RecoveryCarrying is a decision the harness recorded before carrying it
	// out, whose result is not yet written. One left so by a process that died
	// is settled from the run's records by the next carry-out of it.
	RecoveryCarrying RecoveryOutcome = "carrying"
	// RecoveryRefused is a carried decision whose act was not taken: nothing
	// changed, so the same decision may be carried again.
	RecoveryRefused RecoveryOutcome = "refused"
)

// RecoveryRequest is one run.recover request as the run recorded it.
type RecoveryRequest struct {
	// ID is the identifier the caller made up, and Digest is the request's
	// whole content, so a repeat with the same identifier and other content is
	// told apart from a repeat of the same request.
	ID     string         `json:"id"`
	Digest string         `json:"digest"`
	Action RecoveryAction `json:"action"`
	// Observation is the health observation the decision rested on.
	Observation string `json:"observation"`
	// By is the role that asked.
	By          domain.AgentRole `json:"by"`
	Reason      string           `json:"reason"`
	RequestedAt time.Time        `json:"requested_at"`
	Outcome     RecoveryOutcome  `json:"outcome,omitempty"`
	SettledAt   *time.Time       `json:"settled_at,omitempty"`
	// Carried says the harness carried this out from a decision on the
	// development manager's list, rather than a conversation asking. Such an
	// entry rests on her decision, not on a health observation, so it names
	// none; By is still her role, because the decision is hers.
	Carried bool `json:"carried,omitempty"`
	// Result is what the carried act came to, in a sentence a person reads,
	// written after the act.
	Result string `json:"result,omitempty"`
	// Harness marks a request the harness made on its own while the
	// development manager was unavailable (harnessact.go). By is still her
	// role, because the stop it answers is on her list, and the act is listed
	// to her at the start of her next completed pass.
	Harness *HarnessActing `json:"harness,omitempty"`
}

func (r RecoveryRequest) Validate() error {
	var problems []error
	if !ValidRecoveryRequestID(r.ID) {
		problems = append(problems, fmt.Errorf("id %q is not a plain request identifier", r.ID))
	}
	if strings.TrimSpace(r.Digest) == "" {
		problems = append(problems, errors.New("digest is required"))
	}
	if !r.Action.Known() {
		problems = append(problems, fmt.Errorf("action %q is not one of the recovery actions", r.Action))
	}
	if !r.Carried && !ValidHealthObservationID(r.Observation) {
		problems = append(problems, errors.New("observation must name a health observation"))
	}
	if !r.By.Valid() {
		problems = append(problems, fmt.Errorf("by %q is not a role", r.By))
	}
	if r.RequestedAt.IsZero() {
		problems = append(problems, errors.New("requested_at is required"))
	}
	if r.Harness != nil {
		if r.Harness.Since.IsZero() {
			problems = append(problems, errors.New("a request the harness made on its own records when the development manager became unavailable"))
		}
		if !slices.Contains(HarnessActions, r.Action) {
			problems = append(problems, fmt.Errorf("the harness takes no %q on its own", r.Action))
		}
	}
	switch r.Outcome {
	case RecoveryPending:
		if r.SettledAt != nil {
			problems = append(problems, errors.New("a pending request has no settled_at"))
		}
	case RecoveryApplied:
		if r.SettledAt == nil {
			problems = append(problems, errors.New("an applied request records when it was read back"))
		}
	case RecoveryCarrying, RecoveryRefused:
		if !r.Carried {
			problems = append(problems, fmt.Errorf("only a decision the harness carries out is recorded %s", r.Outcome))
		}
		if (r.Outcome == RecoveryRefused) != (r.SettledAt != nil) {
			problems = append(problems, errors.New("a refused carry-out records when its result was written, and one still carrying does not"))
		}
	default:
		problems = append(problems, fmt.Errorf("outcome %q is not one a recorded request can have", r.Outcome))
	}
	return errors.Join(problems...)
}

// ValidRecoveryRequestID is an identifier a caller may make up: a plain name.
func ValidRecoveryRequestID(id string) bool {
	return id != "" && len(id) <= 96 && !strings.ContainsAny(id, "/\\ \t\r\n")
}

// RecoveryRequest is the recorded request with this identifier.
func (s State) RecoveryRequest(id string) (RecoveryRequest, bool) {
	for _, request := range s.RecoveryRequests {
		if request.ID == id {
			return request, true
		}
	}
	return RecoveryRequest{}, false
}

// PendingRecoveryRequests are the recorded requests whose writer did not read
// its write back.
func (s State) PendingRecoveryRequests() []RecoveryRequest {
	var pending []RecoveryRequest
	for _, request := range s.RecoveryRequests {
		if request.Outcome == RecoveryPending {
			pending = append(pending, request)
		}
	}
	return pending
}

// RecoveryHold is an unresolved recovery hold: a run nobody can continue yet,
// with the role whose move it is, what that move is, and when or on what it is
// looked at again. It is the development manager's account standing on the
// run, so a sweep does not settle the run as one nothing serves while it
// stands, and every health observation reports it until something later
// replaces it.
type RecoveryHold struct {
	RequestID string `json:"request_id"`
	// Owner is the role whose move it is. It is never the operator: a hold is a
	// recovery decision, and none of those is his (internal/ownership).
	Owner      domain.AgentRole `json:"owner"`
	NextAction string           `json:"next_action"`
	// FollowUp is the time or the event it is looked at again on; FollowUpAt is
	// that time where it is one.
	FollowUp   string     `json:"follow_up"`
	FollowUpAt *time.Time `json:"follow_up_at,omitempty"`
	At         time.Time  `json:"at"`
}

func (h RecoveryHold) Validate() error {
	var problems []error
	if !ValidRecoveryRequestID(h.RequestID) {
		problems = append(problems, errors.New("request_id is required"))
	}
	if !RecoveryHoldOwner(h.Owner) {
		problems = append(problems, fmt.Errorf("owner %q is not a role a recovery hold may name", h.Owner))
	}
	if strings.TrimSpace(h.NextAction) == "" {
		problems = append(problems, errors.New("next_action is required"))
	}
	if strings.TrimSpace(h.FollowUp) == "" {
		problems = append(problems, errors.New("follow_up is required"))
	}
	if h.At.IsZero() {
		problems = append(problems, errors.New("at is required"))
	}
	return errors.Join(problems...)
}

// RecoveryHoldOwner reports a role a hold may name: one of the managing
// roles. A developer or reviewer acts only inside a run, and the operator is
// named only by the ownership registry, for reasons none of which is a
// recovery decision.
func RecoveryHoldOwner(role domain.AgentRole) bool {
	switch role {
	case domain.RoleDevelopmentManager, domain.RoleProductManager, domain.RoleArchitect, domain.RoleProgramManager:
		return true
	}
	return false
}

// RecoveryContinuation is a continuation a run.recover request asked the work
// session to carry out: the same run continued from its recorded phase, or the
// steps after an approved change's stopped integration finished. The
// conversation that asked cannot run either, because each is a run of the
// pipeline, so the request is written here and the work session's next pull
// takes it up, under the run's lease and through the same path that would
// have taken the run up anyway.
type RecoveryContinuation struct {
	RequestID   string         `json:"request_id"`
	Action      RecoveryAction `json:"action"`
	Reason      string         `json:"reason"`
	RequestedAt time.Time      `json:"requested_at"`
	// TakenUpAt is when the pipeline took the run up for it. A continuation
	// taken up is kept, as the account of why the run went on.
	TakenUpAt *time.Time `json:"taken_up_at,omitempty"`
	// Refused is why the work session could not carry it out and will not try
	// again by itself; a new request replaces it.
	Refused   string     `json:"refused,omitempty"`
	RefusedAt *time.Time `json:"refused_at,omitempty"`
	// Waiting is what an outstanding continuation was last found waiting on
	// when the work session tried it — the intake hold, the operator's pause, or
	// every developer slot occupied — and WaitingSince is when that wait was
	// first written. Nothing is refused by it: the next pull asks again, and
	// taking the continuation up or refusing it clears it.
	Waiting      string     `json:"waiting,omitempty"`
	WaitingSince *time.Time `json:"waiting_since,omitempty"`
}

func (c RecoveryContinuation) Validate() error {
	var problems []error
	if !ValidRecoveryRequestID(c.RequestID) {
		problems = append(problems, errors.New("request_id is required"))
	}
	if c.Action != RecoverContinue && c.Action != RecoverFinishMerge {
		problems = append(problems, fmt.Errorf("action %q is not one the work session carries out", c.Action))
	}
	if c.RequestedAt.IsZero() {
		problems = append(problems, errors.New("requested_at is required"))
	}
	if c.TakenUpAt != nil && c.Refused != "" {
		problems = append(problems, errors.New("a continuation taken up was not refused"))
	}
	if (c.Refused == "") != (c.RefusedAt == nil) {
		problems = append(problems, errors.New("refused and refused_at are recorded together"))
	}
	if (c.Waiting == "") != (c.WaitingSince == nil) {
		problems = append(problems, errors.New("waiting and waiting_since are recorded together"))
	}
	if c.Waiting != "" && (c.TakenUpAt != nil || c.Refused != "") {
		problems = append(problems, errors.New("only an outstanding continuation is waiting"))
	}
	return errors.Join(problems...)
}

// Outstanding reports a continuation nothing has taken up or refused yet.
func (c *RecoveryContinuation) Outstanding() bool {
	return c != nil && c.TakenUpAt == nil && c.Refused == ""
}

// FinishMergeSetAsidePrefix opens what the work session writes onto a request
// to finish a merge that it set aside because the request no longer applies:
// the run's item closed since, or another item carries its work. Every reader
// that has to tell such a request from one refused for another reason reads it
// by this opening (FinishMergeSetAside).
const FinishMergeSetAsidePrefix = "it was not carried out because it no longer applies: "

// FinishMergeSetAside is why the development manager's request to finish this
// run's merge was set aside because it no longer applies, with the opening
// FinishMergeSetAsidePrefix taken off, and false where no such request stands.
// A request set aside before the run's current integration stop was recorded is
// about an earlier stop, so it says nothing about this one.
func (s State) FinishMergeSetAside() (string, bool) {
	asked := s.RecoveryContinuation
	if asked == nil || asked.Action != RecoverFinishMerge || asked.RefusedAt == nil ||
		!strings.HasPrefix(asked.Refused, FinishMergeSetAsidePrefix) {
		return "", false
	}
	if s.IntegrationStop != nil && asked.RefusedAt.Before(s.IntegrationStop.RecordedAt) {
		return "", false
	}
	return strings.TrimPrefix(asked.Refused, FinishMergeSetAsidePrefix), true
}

// RecoveryContinuationOutstanding reports a run whose record asks the work
// session for this action and has not been answered.
func (s State) RecoveryContinuationOutstanding(action RecoveryAction) bool {
	return s.RecoveryContinuation.Outstanding() && s.RecoveryContinuation.Action == action
}

// TakeUpRecoveryContinuation marks an outstanding continuation of this kind
// taken up, as the pipeline picks the run up for it. The caller saves the run.
func (s *State) TakeUpRecoveryContinuation(action RecoveryAction, at time.Time) bool {
	if !s.RecoveryContinuationOutstanding(action) {
		return false
	}
	at = at.UTC()
	taken := *s.RecoveryContinuation
	taken.TakenUpAt = &at
	taken.Waiting, taken.WaitingSince = "", nil
	s.RecoveryContinuation = &taken
	return true
}

// WaitRecoveryContinuation records what an outstanding continuation of this
// kind is waiting on, and reports whether that changed the record: a wait
// already written in the same words is left with the time it was first
// written. The caller saves the run.
func (s *State) WaitRecoveryContinuation(action RecoveryAction, why string, at time.Time) bool {
	why = strings.TrimSpace(why)
	if !s.RecoveryContinuationOutstanding(action) || why == "" || s.RecoveryContinuation.Waiting == why {
		return false
	}
	at = at.UTC()
	waiting := *s.RecoveryContinuation
	waiting.Waiting, waiting.WaitingSince = why, &at
	s.RecoveryContinuation = &waiting
	return true
}

func (s State) validateRecovery() []error {
	var problems []error
	if len(s.RecoveryRequests) > MaxRecoveryRequests {
		problems = append(problems, fmt.Errorf("%d recovery requests are recorded, which exceeds the bound of %d", len(s.RecoveryRequests), MaxRecoveryRequests))
	}
	seen := make(map[string]bool, len(s.RecoveryRequests))
	for index, request := range s.RecoveryRequests {
		if err := request.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("recovery_requests[%d]: %w", index, err))
		}
		if seen[request.ID] {
			problems = append(problems, fmt.Errorf("recovery_requests[%d]: request %s is recorded twice", index, request.ID))
		}
		seen[request.ID] = true
	}
	if s.RecoveryHold != nil {
		if err := s.RecoveryHold.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("recovery_hold: %w", err))
		}
	}
	if s.RecoveryContinuation != nil {
		if err := s.RecoveryContinuation.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("recovery_continuation: %w", err))
		}
	}
	return problems
}

// RecordCarriedRecovery writes the entry of a decision the harness carries out
// through run.recover onto the run's recorded requests, in place of any earlier
// entry under its identifier, keeping at most MaxRecoveryRequests with the
// oldest let go first. It is a narrow update (Store.Update), so it changes no
// other field of the run: the carry-out records itself before its act and its
// result after, beside whatever the act itself wrote. Only a carried entry is
// written this way; a conversation's request is written with its effect.
type RecordCarriedRecovery struct {
	Entry RecoveryRequest
}

func (u RecordCarriedRecovery) apply(state *State) (bool, error) {
	if !u.Entry.Carried {
		return false, errors.New("only a decision the harness carries out is recorded by this update")
	}
	if err := u.Entry.Validate(); err != nil {
		return false, err
	}
	if existing, found := state.RecoveryRequest(u.Entry.ID); found && existing.Digest == u.Entry.Digest && existing.Outcome == u.Entry.Outcome &&
		existing.Result == u.Entry.Result && existing.RequestedAt.Equal(u.Entry.RequestedAt) {
		return false, nil
	}
	requests := make([]RecoveryRequest, 0, len(state.RecoveryRequests)+1)
	for _, request := range state.RecoveryRequests {
		if request.ID != u.Entry.ID {
			requests = append(requests, request)
		}
	}
	if len(requests) >= MaxRecoveryRequests {
		requests = requests[len(requests)-MaxRecoveryRequests+1:]
	}
	state.RecoveryRequests = append(requests, u.Entry)
	if u.Entry.RequestedAt.After(state.UpdatedAt) {
		state.UpdatedAt = u.Entry.RequestedAt
	}
	return true, nil
}
