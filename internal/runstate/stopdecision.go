package runstate

// The checks every decision answering a stop is held to when it is recorded:
// it names the stop it answers and how the run stood when the development
// manager read it, it is one the entry for that stop accepts, and it is hers
// (docs/designs/stopped-runs-decisions.md, sections 2, 4 and 5).
//
// What the list offers for a stop and what recording refuses are both answered
// by DecisionsAccepted, so the offer and the refusal cannot disagree.

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// StopBinding names the stop a decision answers and how the run stood when the
// entry was read. The development manager's conversation copies it from the
// entry she read; she never types it.
type StopBinding struct {
	// Attempt and StoppedAt are the stop exactly as the run's record keeps it.
	Attempt   int       `json:"attempt"`
	StoppedAt time.Time `json:"stopped_at"`
	// Status and Step are the run's saved status and step as the entry showed
	// them.
	Status Status `json:"status"`
	Step   Phase  `json:"step"`
}

// StepBeforeFirst is the step a binding names for a run that stopped before it
// reached any step, such as one that died while its worktree was being set up.
// Its record saves no phase, and a binding never names a blank step, so the
// binding names this instead. It is not a phase: no run is saved at it and
// nothing continues a run at it, so it is declared without the Phase type and
// is not among the phases every registered action is held to covering
// (TestEveryRunPhaseHasARegisteredAction in internal/orchestrator).
const StepBeforeFirst = "before-first-step"

// BoundStep is the step a binding names for a run saved at that phase: the
// phase itself, or StepBeforeFirst where none is saved. Every binding is built
// and compared through it, so a binding copied from the list matches the run it
// was copied from whether or not the run reached a step.
func BoundStep(phase Phase) Phase {
	if strings.TrimSpace(string(phase)) == "" {
		return StepBeforeFirst
	}
	return phase
}

// stepSays is where a binding's step puts the run, in the words a person reads.
func stepSays(step Phase) string {
	if BoundStep(step) == StepBeforeFirst {
		return "before its first step"
	}
	return fmt.Sprintf("at the %s step", step)
}

// Says is the binding in the words a refusal names it in.
func (b StopBinding) Says() string {
	return fmt.Sprintf("attempt %d stopped at %s, with the run %s %s",
		b.Attempt, b.StoppedAt.UTC().Format(time.RFC3339Nano), b.Status, stepSays(b.Step))
}

// BindingOf is the binding that names the run's latest stop as the run stands
// now, which is what the list shows beside the entry for her to copy. It
// reports false for a run with no stop on its record.
func BindingOf(state State) (StopBinding, bool) {
	stop, found := state.LatestStop()
	if !found {
		return StopBinding{}, false
	}
	return StopBinding{Attempt: stop.Attempt, StoppedAt: stop.StoppedAt.UTC(), Status: state.Status, Step: BoundStep(state.Phase)}, true
}

// StateMovedError refuses a decision bound to a stop or a state the run is no
// longer at. It names every difference, so she reads the entry again and
// decides on what it now says.
type StateMovedError struct {
	RunID   string
	Differs []string
}

func (e StateMovedError) Error() string {
	return fmt.Sprintf("the state moved: run %s is no longer as the entry you decided on showed it (%s), so nothing was recorded and nothing was spent; read the entry again and decide on it as it stands",
		e.RunID, strings.Join(e.Differs, "; "))
}

// StopNotRecordedError refuses a decision naming a stop the run's record does
// not keep.
type StopNotRecordedError struct {
	RunID   string
	Binding StopBinding
}

func (e StopNotRecordedError) Error() string {
	return fmt.Sprintf("run %s has no stop of attempt %d at %s on its record, so the decision answers nothing and was not recorded; copy the stop from the entry you are deciding",
		e.RunID, e.Binding.Attempt, e.Binding.StoppedAt.UTC().Format(time.RFC3339Nano))
}

// CheckStopBinding refuses a binding that does not name a stop this run's
// record keeps, that names a stop a later one has replaced, or that names a
// status or step the run is no longer at.
func (s State) CheckStopBinding(binding StopBinding) error {
	index := slices.IndexFunc(s.Stops, func(stop RunStop) bool {
		return stop.Attempt == binding.Attempt && stop.StoppedAt.Equal(binding.StoppedAt)
	})
	if index < 0 {
		return StopNotRecordedError{RunID: s.RunID, Binding: binding}
	}
	var differs []string
	if later := s.Stops[len(s.Stops)-1]; index < len(s.Stops)-1 {
		differs = append(differs, fmt.Sprintf("it stopped again since, at attempt %d at %s, which replaces the stop you named",
			later.Attempt, later.StoppedAt.UTC().Format(time.RFC3339Nano)))
	}
	if s.Status != binding.Status {
		differs = append(differs, fmt.Sprintf("its status is %s, not %s", s.Status, binding.Status))
	}
	if BoundStep(s.Phase) != BoundStep(binding.Step) {
		differs = append(differs, fmt.Sprintf("its step is %s, not %s", BoundStep(s.Phase), BoundStep(binding.Step)))
	}
	if len(differs) > 0 {
		return StateMovedError{RunID: s.RunID, Differs: differs}
	}
	return nil
}

// StopDecider is who records a decision: the role the conversation belongs to,
// and the person where a person is acting on that role's behalf.
type StopDecider struct {
	Role   domain.AgentRole
	Person string
}

// CheckStopDecider refuses anyone but the development manager herself. A
// program manager, the architect, the Lead Product Manager, and a person acting
// on a role's behalf are each refused. The harness's own closures and the
// operator's override are not decisions and do not come here.
func CheckStopDecider(decider StopDecider) error {
	if person := strings.TrimSpace(decider.Person); person != "" {
		return fmt.Errorf("%s is a person acting on the %s's behalf, and only the development manager records a decision on a stop; nothing was recorded", person, decider.Role.Title())
	}
	if decider.Role != domain.RoleDevelopmentManager {
		who := decider.Role.Title()
		if strings.TrimSpace(string(decider.Role)) == "" {
			who = "nobody named"
		}
		return fmt.Errorf("only the development manager records a decision on a stop, and this one was recorded by %s; nothing was recorded", who)
	}
	return nil
}

// The two run.recover actions that answer a stop, recorded under these names
// (docs/designs/stopped-runs-decisions.md, section 3, point 3). They are not
// words of TriageDecisionVocabulary: the triage decision neither offers nor
// accepts them, and only run.recover carries them.
const (
	StopDecisionContinue    = "continue"
	StopDecisionFinishMerge = triage.FinishMergeRequest
)

// recoveryStopDecisions are the run.recover actions recorded as decisions on a
// stop.
var recoveryStopDecisions = []string{StopDecisionContinue, StopDecisionFinishMerge}

// StopDecisionVocabulary is the one closed list of what a role's decision
// recorded about a run may be: the twelve words of TriageDecisionVocabulary and
// the two run.recover actions that answer a stop. The recording function
// refuses anything else, and the list of what an entry accepts answers from it.
func StopDecisionVocabulary() []string {
	return append(TriageDecisionVocabulary(), recoveryStopDecisions...)
}

// isStopDecisionWord reports a word on StopDecisionVocabulary.
func isStopDecisionWord(decision string) bool {
	return slices.Contains(StopDecisionVocabulary(), strings.TrimSpace(decision))
}

// IsRecoveryStopDecision reports a run.recover action recorded as a decision on
// a stop, which the triage decision does not carry.
func IsRecoveryStopDecision(decision string) bool {
	return slices.Contains(recoveryStopDecisions, strings.TrimSpace(decision))
}

// stopDecisions are the decisions that answer a stop, in the order the list
// offers them, every one of them on StopDecisionVocabulary. A stop, a proceed,
// and a start answer no stop and are not here.
var stopDecisions = []string{
	TriageDecisionRepair, TriageDecisionRerun, TriageDecisionRescope,
	TriageDecisionRearm, TriageDecisionWait, TriageDecisionEscalate,
	TriageDecisionRetireRaise, TriageDecisionRetireKeptChange, TriageDecisionCauseCleared,
	StopDecisionContinue, StopDecisionFinishMerge,
}

// AnswersStop reports a decision that answers a stop, and so is bound to one.
func AnswersStop(decision string) bool {
	word := strings.TrimSpace(decision)
	return isStopDecisionWord(word) && slices.Contains(stopDecisions, word)
}

// DecisionsAccepted is the one answer to which decisions the entry for this
// run's stop accepts, and why each other one is refused. The list offers
// exactly the accepted ones, and recording refuses every other one with the
// reason given here.
//
// A repair is accepted on a run that stopped before any check ran with its
// change kept: its first attempt hands the developer the kept change with the
// stop's reason and step (section 4 of the decisions design). It is refused
// only on a run that raised its item, which did not stop.
func DecisionsAccepted(state State) (accepted []string, refused map[string]string) {
	refused = map[string]string{}
	raised := state.Escalated()
	for _, decision := range stopDecisions {
		var why string
		if why = ownItemRefusal(state, decision); why != "" {
			refused[decision] = why
			continue
		}
		switch decision {
		case TriageDecisionRepair:
			if raised {
				why = fmt.Sprintf("run %s raised its item as one that cannot be met as it stands rather than stopping, so there is no stopped run for a repair to continue; %q or %q answers a raise", state.RunID, TriageDecisionRerun, TriageDecisionRetireRaise)
			} else {
				why = repairRefusal(state)
			}
		case TriageDecisionRetireKeptChange:
			if state.PullRequest == nil {
				why = fmt.Sprintf("run %s opened no pull request, so it keeps no change for the harness to clear", state.RunID)
			}
		case TriageDecisionRetireRaise:
			if !raised {
				why = fmt.Sprintf("run %s did not raise its item as unmeetable, so there is no raise to retire", state.RunID)
			}
		case TriageDecisionRerun:
			// The record's one refusal of a re-run, which the step carrying one out
			// makes too (orchestrator.rerunnable): a run not yet ended is owed a
			// continuation rather than a fresh run.
			if !state.Status.Terminal() {
				why = fmt.Sprintf("run %s is recorded as %s rather than ended, so it is owed a continuation rather than a fresh run; a re-run is refused while anything of it is resumable", state.RunID, state.Status)
			}
		case TriageDecisionRearm:
			// The record's own checks of a re-arm, which the step carrying one out
			// makes too (rearmcheck.go).
			why, _ = state.RearmRefusal()
		case TriageDecisionCauseCleared:
			why = CauseClearedRefusal(state)
		case StopDecisionContinue:
			// Only a run still in flight is continued (run.recover's continue); a
			// stop of a run that has ended is repaired or re-run.
			if state.Status.Terminal() {
				why = fmt.Sprintf("run %s has ended %s, and only a run still in flight is continued; a repair or a re-run answers a run that has ended", state.RunID, state.Status)
			}
		case StopDecisionFinishMerge:
			why = finishMergeRefusal(state)
		}
		if why != "" {
			refused[decision] = why
			continue
		}
		accepted = append(accepted, decision)
	}
	if retirableHeaderLanding(state) {
		accepted = append(accepted, DocumentDecisionRetire)
	}
	return accepted, refused
}

// retirableHeaderLanding reports a weekly header landing the development
// manager may retire: one that has not landed and has not been decided already.
// The retirement is carried out through a document publication's retire steps
// (orchestrator DocumentDecider.RetireDocument) and recorded on the run's own
// record (State.DocumentDecision), so the word is offered here beside the
// decisions that answer a stop and is not one of them.
func retirableHeaderLanding(state State) bool {
	return state.NamesItselfAsItem() && state.Headers != nil && state.Status != StatusSucceeded && state.DocumentDecision == nil
}

// ownItemAnswers are the decisions that answer a stop of a run recorded under
// itself as its item (State.NamesItselfAsItem): each asks nothing of a work
// item, so it is kept on the run's own record alone.
var ownItemAnswers = []string{TriageDecisionWait, TriageDecisionEscalate}

// ownItemRefusal says why a decision does not answer a stop of a run recorded
// under itself as its item, or nothing where it does or the run is not one.
// Every other decision acts on a work item: a repair or a re-run starts the
// item again, a re-scope splits a child of it, and clearing a kept change
// waits for it to close. Such a run has no item to do that to, and the weekly
// header landing it is is never made again within its week: the next week's
// landing works its header moves out afresh, and retires this one first if it
// is still stopped (docs/designs/design-document-upkeep.md, section 5).
func ownItemRefusal(state State, decision string) string {
	if !state.NamesItselfAsItem() || slices.Contains(ownItemAnswers, decision) {
		return ""
	}
	kind, afresh, answers := "run", "", fmt.Sprintf("%q or %q", TriageDecisionWait, TriageDecisionEscalate)
	if state.Headers != nil {
		kind, afresh = "weekly header landing", "; a header landing is never run again within its week, and the next week's header landing works its moves out afresh"
		answers = fmt.Sprintf("%q, %q or %q", TriageDecisionWait, TriageDecisionEscalate, DocumentDecisionRetire)
	}
	return fmt.Sprintf("run %s is the harness's own %s, recorded under its own run identifier rather than a work item, so there is no item for %q to act on%s, and %s answers this stop",
		state.RunID, kind, decision, afresh, answers)
}

// finishMergeRefusal says why a finish of the merge does not answer this run's
// stop, or nothing where it does: a run that has ended with its change approved
// and stopped short of its promotion, or whose merge the forge accepted and
// then dropped (section 3, point 3 of the decisions design). Whether its branch,
// checkout and item still allow it is asked when the harness carries it out.
func finishMergeRefusal(state State) string {
	switch {
	case !state.Status.Terminal():
		return fmt.Sprintf("run %s is %s at its %s step rather than ended, and only the merge of a run that has ended is finished", state.RunID, state.Status, state.Phase)
	case state.MergeDropped():
		return ""
	case state.IntegrationStop != nil && state.ReplayConflict == nil && state.ApprovedAwaitingIntegration():
		return ""
	}
	return fmt.Sprintf("run %s's change is neither approved and stopped short of its promotion nor one whose merge the forge accepted and then dropped, so there is no merge to finish", state.RunID)
}

// NotAcceptedError refuses a decision the entry for this stop does not accept,
// naming the ones it does.
type NotAcceptedError struct {
	RunID    string
	Decision string
	Why      string
	Accepted []string
}

func (e NotAcceptedError) Error() string {
	return fmt.Sprintf("%s; nothing was recorded and nothing was spent. The decisions the entry for run %s accepts are %s",
		e.Why, e.RunID, strings.Join(e.Accepted, ", "))
}

// StopDecisionRequest is one decision on a stop, as the recording function
// checks it.
type StopDecisionRequest struct {
	WorkItemID string
	RunID      string
	Decision   string
	// Binding is the stop answered and how the run stood. It is required where
	// the run's record keeps a stop.
	Binding *StopBinding
	Decider StopDecider
	// ItemOpen is whether the item is still open, as the tracker read it just
	// before recording, and nil where it was not read. Clearing a kept change is
	// carried out only once the item is closed, so it is refused on an open one.
	ItemOpen *bool
}

// keptChangeOnOpenItem says why clearing a kept change is refused while the
// run's item is open: the harness clears a kept change only for a closed item
// (orchestrator Reconciler.keptChangeRetired), so recorded now it would settle
// the stop and do nothing.
func keptChangeOnOpenItem(state State) string {
	return fmt.Sprintf("%s's item %s is still open, and a kept change is cleared only once its item is closed, so recorded now it would settle the stop and clear nothing", state.RunID, state.WorkItemID)
}

// CheckStopDecision is the one function every decision answering a stop of a
// run with a run record passes before anything is recorded or spent. It checks
// who decides, that the decision names the stop it answers and the state the
// run was in, that the entry accepts it, and that a re-run is not recorded on a
// stop that has already been re-run. It returns the run's record as it read it.
func (s *Store) CheckStopDecision(request StopDecisionRequest) (State, error) {
	if err := CheckStopDecider(request.Decider); err != nil {
		return State{}, err
	}
	decision := strings.TrimSpace(request.Decision)
	if !AnswersStop(decision) {
		return State{}, fmt.Errorf("%q answers no stop, so it is not checked as a decision on one", decision)
	}
	state, err := s.Read(strings.TrimSpace(request.RunID))
	if errors.Is(err, fs.ErrNotExist) {
		// The binding and what the entry accepts are checked for an entry of a
		// run that has a run record (docs/designs/stopped-runs-decisions.md,
		// sections 2 and 3). A stop listed from its docket line alone, of a run
		// whose record is gone, is still hers to decide, so only who decides is
		// held to it and the decision goes on to be recorded as before.
		return State{}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("read run %s, whose stop the decision answers: %w", request.RunID, err)
	}
	if item := strings.TrimSpace(request.WorkItemID); item != "" && strings.TrimSpace(state.WorkItemID) != "" && state.WorkItemID != item {
		return state, fmt.Errorf("run %s was made for %s, not %s, so this decision answers another item's stop; nothing was recorded", state.RunID, state.WorkItemID, item)
	}
	if len(state.Stops) > 0 {
		if request.Binding == nil {
			shown, _ := BindingOf(state)
			return state, fmt.Errorf("a decision on run %s names the stop it answers and how the run stood, as the entry shows them, and this one names none; nothing was recorded. Copy them from the entry, as \"stop\": %s", state.RunID, shown.JSON())
		}
		if err := state.CheckStopBinding(*request.Binding); err != nil {
			return state, err
		}
	} else if request.Binding != nil {
		return state, StopNotRecordedError{RunID: state.RunID, Binding: *request.Binding}
	}
	accepted, refused := s.decisionsAccepted(state)
	if request.ItemOpen != nil && *request.ItemOpen {
		accepted, refused = withoutKeptChangeClearing(state, accepted, refused)
	}
	if why, found := refused[decision]; found {
		return state, NotAcceptedError{RunID: state.RunID, Decision: decision, Why: why, Accepted: accepted}
	}
	return state, nil
}

// DecisionsAccepted is DecisionsAccepted over the run's record with the item's
// re-run claims read beside it: a stop already re-run accepts no second re-run,
// which is recorded on the run the re-run started instead, and a repair or
// re-run carried out twice already on the same failure of the item is not
// accepted a third time (Store.SameActRefusal).
func (s *Store) DecisionsAccepted(state State) (accepted []string, refused map[string]string) {
	return s.decisionsAccepted(state)
}

func (s *Store) decisionsAccepted(state State) ([]string, map[string]string) {
	return s.decisionsAcceptedWith(state, itemRecords{})
}

// itemRecords is how a check on a stop reads its item's runs and re-run
// claims. One left out is read from the store as the question is asked; a
// caller asking about many runs at one moment, such as one listing of the
// docket, reads each once for all of them (DocketStore.List).
type itemRecords struct {
	runs   func(workItemID string) ([]State, error)
	claims func(workItemID string) ([]Rerun, error)
}

// from is the records with what was left out read from the store.
func (r itemRecords) from(s *Store) itemRecords {
	if r.runs == nil {
		r.runs = s.Runs
	}
	if r.claims == nil {
		r.claims = s.Reruns().Claimed
	}
	return r
}

// decisionsAcceptedWith is decisionsAccepted with the item's runs and re-run
// claims read through records.
func (s *Store) decisionsAcceptedWith(state State, records itemRecords) ([]string, map[string]string) {
	records = records.from(s)
	accepted, refused := DecisionsAccepted(state)
	// A repair or a re-run already carried out twice on this failure of the
	// item is refused a third time (sameact.go), and the list offers neither.
	for decision, action := range map[string]RecoveryAction{TriageDecisionRepair: RecoverRepair, TriageDecisionRerun: RecoverRerun} {
		if _, already := refused[decision]; already {
			continue
		}
		if err := s.sameActRefusalWith(state, action, records); err != nil {
			refused[decision] = err.Error()
			accepted = slices.DeleteFunc(accepted, func(offered string) bool { return offered == decision })
		}
	}
	if _, already := refused[TriageDecisionRerun]; already {
		return accepted, refused
	}
	if fresh, rerun := rerunOfStopIn(state, records.claims); rerun {
		where := "a fresh run the harness has not recorded yet"
		if fresh != "" {
			where = "run " + fresh
		}
		refused[TriageDecisionRerun] = fmt.Sprintf("the stop of run %s you named was already re-run, as %s, so a re-run recorded here could never start; record it on the stop of %s instead", state.RunID, where, where)
		accepted = slices.DeleteFunc(accepted, func(decision string) bool { return decision == TriageDecisionRerun })
	}
	return accepted, refused
}

// rerunOfStopIn reports a re-run the harness started from this run's latest
// stop, and the fresh run it started where one is recorded: a claim on the run
// taken at or after that stop and not given back, read through claimed. A claim
// list that cannot be read is read as no re-run, which leaves the decision to
// the carry-out's own guard that refuses a second re-run of one stop.
func rerunOfStopIn(state State, claimed func(string) ([]Rerun, error)) (string, bool) {
	stop, found := state.LatestStop()
	if !found || strings.TrimSpace(state.WorkItemID) == "" {
		return "", false
	}
	claims, err := claimed(state.WorkItemID)
	if err != nil {
		return "", false
	}
	for _, claim := range claims {
		if claim.PriorRunID == state.RunID && claim.GivenBack == nil && !claim.ClaimedAt.Before(stop.StoppedAt) {
			return claim.RunID, true
		}
	}
	return "", false
}

// withoutKeptChangeClearing is what a stop accepts while its item is open:
// everything it accepts but clearing the kept change.
func withoutKeptChangeClearing(state State, accepted []string, refused map[string]string) ([]string, map[string]string) {
	if _, already := refused[TriageDecisionRetireKeptChange]; already {
		return accepted, refused
	}
	refused[TriageDecisionRetireKeptChange] = keptChangeOnOpenItem(state)
	return slices.DeleteFunc(accepted, func(decision string) bool { return decision == TriageDecisionRetireKeptChange }), refused
}

// JSON is the binding as the action carries it, for a refusal that tells her
// exactly what to copy.
func (b StopBinding) JSON() string {
	return fmt.Sprintf(`{"attempt":%d,"stopped_at":%q,"status":%q,"step":%q}`,
		b.Attempt, b.StoppedAt.UTC().Format(time.RFC3339Nano), b.Status, b.Step)
}

// Validate refuses a binding that cannot name a stop.
func (b StopBinding) Validate() error {
	var problems []error
	if b.Attempt < 0 {
		problems = append(problems, errors.New("a stop's attempt cannot be negative"))
	}
	if b.StoppedAt.IsZero() {
		problems = append(problems, errors.New("a stop names when it stopped, as \"stopped_at\""))
	}
	if strings.TrimSpace(string(b.Status)) == "" {
		problems = append(problems, errors.New("a stop names the run's status as the entry showed it, as \"status\""))
	}
	// A run that stopped before its first step is named by StepBeforeFirst, which
	// the entry shows, so a blank step is still one nobody copied from it.
	if strings.TrimSpace(string(b.Step)) == "" {
		problems = append(problems, fmt.Errorf("a stop names the run's step as the entry showed it, as \"step\", which is %q for a run that stopped before its first step", StepBeforeFirst))
	}
	return errors.Join(problems...)
}

// KeptChangeUnjudged reports a run that stopped while its developer was still
// working, before any check or review judged its change, with that change
// kept: nothing was ever handed back, and a stall is not this. A repair of it hands the developer the kept change with the stop's
// reason and step, and spends one attempt (section 4 of the decisions
// design), rather than leaving only a re-run that throws the finished work
// away.
func (s State) KeptChangeUnjudged() bool {
	if !s.Status.Terminal() || s.Phase != PhaseDeveloping || s.HandedBack() || s.Escalated() {
		return false
	}
	// A run whose process vanished is a stall, which the harness carries on at
	// the attempt it stopped in under rules of its own, counting no attempt.
	if s.IntegrationStop != nil || s.MergeDrop != nil || s.SettledSilentStreamStall() ||
		(s.Environmental != nil && s.Environmental.Cause == CauseProcessVanished) {
		return false
	}
	if strings.TrimSpace(s.Branch) == "" || strings.TrimSpace(s.WorktreePath) == "" {
		return false
	}
	stop, stopped := s.LatestStop()
	return !stopped || stop.Kept
}

// KeptChangeSays is the stop a kept-change repair hands the developer, in one
// sentence: the step it stopped at and the reason its record gives.
func (s State) KeptChangeSays() string {
	reason := strings.TrimSpace(s.Failure)
	if reason == "" {
		reason = strings.TrimSpace(s.Blocker)
	}
	if reason == "" {
		reason = "its record gives no reason"
	}
	return fmt.Sprintf("the run stopped at the %s step, before any check or review judged its change: %s", s.Phase, oneline.Bound(reason, 1200))
}

// repairRefusal says why a repair cannot be carried out on this run, from what
// its record alone shows, or nothing where the record leaves it possible. It
// asks what the carry-out asks of the record before it looks at the
// repository (orchestrator.continuableRepair), so the list never offers a
// repair the carry-out would refuse for a reason the record already gives.
// Whether the branch and worktree are still there is asked of the repository
// when the repair is carried out.
func repairRefusal(state State) string {
	run := state.RunID
	stall := recordedStall(state)
	unanswered := !state.HandedBack() && !stall && !state.StoppedUnfinishedAtChecks()
	// A repair of a dropped merge, or of a lost race, that nothing handed back
	// is a replay of the approved change onto its target, whose record checks
	// are the replay's own (dropreplay.go).
	droppedReplay := state.MergeDrop != nil && unanswered
	lostRaceReplay := !droppedReplay && state.LostRaceReplayableOnRecord()
	switch {
	case state.MergeWithdrawnOverForgeChecksUnkept():
		return fmt.Sprintf("run %s's merge was withdrawn with failing forge checks, but its record kept no failing check to hand a developer, and replaying it would queue the same failing change again; a re-run is what it supports", run)
	case state.IntegrationStop != nil && !droppedReplay && !lostRaceReplay:
		return fmt.Sprintf("run %s's change is approved and stopped on its way to the target branch, so what it needs is its merge finished or resumed, not a repair", run)
	case strings.TrimSpace(state.WorktreePath) == "" || strings.TrimSpace(state.Branch) == "" || strings.TrimSpace(state.BaseCommit) == "" || strings.TrimSpace(state.TargetBranch) == "":
		return fmt.Sprintf("run %s recorded no kept worktree and branch to continue in, so there is no change to repair; a re-run is what it needs", run)
	case droppedReplay && state.ForgeChecksFailTheChange():
		return fmt.Sprintf("run %s's change was approved and the forge did not merge it, and the forge's checks fail on the change itself, so bringing it up to date would only queue the same failing change again; a re-run is what it needs", run)
	case droppedReplay:
		if why := state.DropReplayRefusal(); why != "" {
			return fmt.Sprintf("run %s's change was approved and the forge did not merge it, and nothing was handed back to its developer, so a repair is its change brought up to date onto the target, which cannot be done because %s; a re-run is what it needs", run, why)
		}
		return ""
	case lostRaceReplay:
		return ""
	case state.CheckRerunSpent() != "":
		return fmt.Sprintf("run %s's checks will not be run again on this candidate: %s; a re-run is what remains", run, state.CheckRerunSpent())
	}
	answered := !unanswered || state.KeptChangeUnjudged()
	if !answered {
		return fmt.Sprintf("run %s recorded no failure handed back, no stall and no kept change nothing judged, so a repair has nothing to continue; a re-run is what it needs", run)
	}
	if strings.TrimSpace(state.ProviderSessionID) == "" && !(state.HandedBack() && !state.StoppedUnfinishedAtChecks()) && !state.KeptChangeUnjudged() {
		return fmt.Sprintf("run %s recorded no developer session, and nothing handed back for a fresh developer to repair, so there is no attempt to carry on with", run)
	}
	return ""
}

// recordedStall is a run whose process vanished while its developer, checks or
// review were working, with its session and kept change recorded, and nothing
// handed back: the stall a repair continues at the step it stopped in.
func recordedStall(state State) bool {
	if state.Environmental == nil || state.Environmental.Cause != CauseProcessVanished || state.IntegrationStop != nil || state.HandedBack() {
		return false
	}
	if strings.TrimSpace(state.ProviderSessionID) == "" {
		return false
	}
	switch state.Phase {
	case PhaseDeveloping, PhaseChecking, PhaseReviewing:
		return true
	default:
		return false
	}
}
