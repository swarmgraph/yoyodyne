package runstate

// The harness's own acts on a stop while the development manager is
// unavailable (docs/designs/forward-progress.md, point 4, "What the harness
// does on its own, and nothing else" and "The bounds"). This file decides which
// act, if any, the harness may take on one stop, from the records it is handed;
// it writes nothing. Every act it chooses is then carried out through
// run.recover with the harness named as the one acting
// (internal/runrecover), which records it on the run as a RecoveryRequest
// carrying HarnessActing.
//
// The acts are three, and nothing else:
//
//   - continue a run whose stop is outside the work, once its cause has
//     demonstrably cleared (HarnessContinuableStops);
//   - finish the merge of a run the recovery tool's finish already accepts,
//     only where its commit is already on the target branch;
//   - record a wait owned by the development manager that keeps the stop on her
//     list, on every other stop that reaches it.
//
// It never repairs, reruns, gives an item back, raises a limit, cancels a run,
// or lifts a hold or the operator's pause: those are judgments, and they wait
// for her. No release act is chosen: a finished run holds no developer slot or
// file reservation, and its claim is the item's, which the harness does not
// give back (rule 11 of the recovery tool part).

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// HarnessActing marks a recovery request the harness made on its own while the
// development manager was unavailable, rather than one she asked for. Since is
// when she became unavailable, as the reading of management roles decided it
// (readmodel.RoleAvailabilityOf), and the reason every such act records.
// Verified is run.verify's answer for the act, written after it.
type HarnessActing struct {
	Since    time.Time `json:"since"`
	Verified string    `json:"verified,omitempty"`
}

// Says is the reason every act of the harness's own records, the time in local
// time with its zone.
func (h HarnessActing) Says() string {
	return "the development manager has been unavailable since " + h.Since.Local().Format("Jan 2, 2006 15:04 MST")
}

// HarnessAct is which of the harness's acts it may take on one stop.
type HarnessAct string

const (
	// HarnessNoAct is no act at all: the development manager is available, the
	// harness has already acted on the stop, or the stop's failure is shared
	// across items.
	HarnessNoAct HarnessAct = ""
	// HarnessContinue continues the run at the step it stopped at, with its
	// change, spending and granting no repair attempt.
	HarnessContinue HarnessAct = "continue"
	// HarnessFinishMerge confirms a merge whose commit is on the target branch
	// and completes the steps after it.
	HarnessFinishMerge HarnessAct = "finish-merge"
	// HarnessKeepListed records a wait owned by the development manager that
	// keeps the stop on her list, deciding nothing about it.
	HarnessKeepListed HarnessAct = "keep-listed"
)

// RecoveryAction is the run.recover action the act is carried out as. A wait
// that keeps the stop listed is a hold owned by the development manager, which
// records no decision on the stop.
func (a HarnessAct) RecoveryAction() RecoveryAction {
	switch a {
	case HarnessContinue:
		return RecoverContinue
	case HarnessFinishMerge:
		return RecoverFinishMerge
	case HarnessKeepListed:
		return RecoverHold
	}
	return ""
}

// HarnessActions is the run.recover actions the harness may take on its own,
// and no other.
var HarnessActions = []RecoveryAction{RecoverContinue, RecoverFinishMerge, RecoverHold}

// HarnessContinuableStops are the stop reasons outside the work that the
// harness continues once their cause has cleared: a provider's usage limit, a
// provider that could not be reached or a session that ended after its
// retries, a lapsed login, a cause with an environment check the harness
// supplies, and a restart onto a new build the watch session could not pick
// up. A check stopped by its time limit, a failure that also fails on the base
// commit, a merge the forge refused and every stop about the work are not
// here, and are never continued by the harness.
var HarnessContinuableStops = []StopClass{
	StopUsagePause, StopProvider, StopRelaunchBudget,
	StopDeveloperAccount, StopReviewAccount, StopOutside, StopRedeploy,
}

// HarnessContinuable says why the harness may not continue this ended run on
// its own, or nothing where it may as far as the record says: its latest stop
// is one of HarnessContinuableStops, decided as outside the work, and the
// record still keeps its change and the step it stopped at. Whether the cause
// has cleared is the observation's, not the record's.
func HarnessContinuable(state State) string {
	stop, stopped := state.LatestStop()
	switch {
	case !state.Status.Terminal():
		return fmt.Sprintf("run %s is %s rather than ended", state.RunID, state.Status)
	case !stopped:
		return fmt.Sprintf("run %s records no stop", state.RunID)
	case stop.Cause != StopCauseOutside || !slices.Contains(HarnessContinuableStops, stop.Reason):
		return fmt.Sprintf("run %s stopped for %s, which is not a stop outside the work the harness continues once its cause clears", state.RunID, stop.Reason)
	case !stop.Kept:
		return fmt.Sprintf("run %s's record does not keep the change it had when it stopped", state.RunID)
	case stop.Step == "":
		return fmt.Sprintf("run %s's record does not say which step it stopped at", state.RunID)
	}
	return ""
}

// HarnessActInputs is everything the choice reads.
type HarnessActInputs struct {
	// Unavailable says the development manager is unavailable by forward
	// progress's test; while it is false the harness takes no act.
	Unavailable bool
	// Run is the ended run whose latest stop is on her list.
	Run State
	// ItemRuns and Claims are every run of the run's item and the item's rerun
	// claims, for the acts already taken on the same failure.
	ItemRuns []State
	Claims   []Rerun
	// ProductRuns is every run of the product the caller read, for the
	// continues the harness made in the last hour and the failures shown
	// across items in the last day.
	ProductRuns []State
	// CauseCleared says the cause's check passed in the observation the act is
	// bound to. CommitOnTarget says the run's commit is on its target branch,
	// read in that observation.
	CauseCleared   bool
	CommitOnTarget bool
	// FinishMergeAccepted says the recovery tool's finish of the merge accepts
	// the run (DecisionsAccepted).
	FinishMergeAccepted bool
	// PerHour is execution.harness_recovery_per_hour in force.
	PerHour int
	Now     time.Time
}

// HarnessActChoice is the act chosen and why, in words a person reads.
type HarnessActChoice struct {
	Act  HarnessAct
	Says string
}

// SharedFailureItems is how many items, the stop's own included, a failure has
// to be shown on within SharedFailureWindow before the harness takes no act on
// it at all.
const (
	SharedFailureItems  = 3
	SharedFailureWindow = 24 * time.Hour
)

// SameFailureButItem reports two stops whose failure matches on every part but
// the item. A stop recording no failure matches none.
func SameFailureButItem(a, b RunStop) bool {
	if a.WhatFailed == nil || b.WhatFailed == nil {
		return false
	}
	x, y := *a.WhatFailed, *b.WhatFailed
	x.Item, y.Item = "", ""
	return SameFailure(RunStop{WhatFailed: &x}, RunStop{WhatFailed: &y})
}

// itemsSharing is the items, the stop's own among them, whose runs stopped on
// the same failure but for the item within the window before now.
func itemsSharing(stop RunStop, runs []State, now time.Time) []string {
	items := []string{}
	if stop.WhatFailed != nil {
		items = append(items, stop.WhatFailed.Item)
	}
	for _, run := range runs {
		for _, other := range run.Stops {
			if now.Sub(other.StoppedAt) > SharedFailureWindow || other.StoppedAt.After(now) || !SameFailureButItem(stop, other) {
				continue
			}
			if item := other.WhatFailed.Item; !slices.Contains(items, item) {
				items = append(items, item)
			}
		}
	}
	slices.Sort(items)
	return items
}

// HarnessActOnStop is one act of the harness's own as a run's record keeps it.
type HarnessActOnStop struct {
	RunID      string
	WorkItemID string
	// WorkItemTitle is what the item was called when the run started, as the
	// run's record keeps it; empty where the record names none.
	WorkItemTitle string
	Request       RecoveryRequest
	// Stop is the stop it answered: the run's latest recorded at or before it.
	Stop RunStop
}

// HarnessActsOn is every act the harness took on its own on these runs, oldest
// first, refused ones excluded, since a refused request is never recorded.
func HarnessActsOn(runs []State) []HarnessActOnStop {
	var acts []HarnessActOnStop
	for _, run := range runs {
		for _, request := range run.RecoveryRequests {
			if request.Harness == nil {
				continue
			}
			stop, _ := stopAnsweredAt(run, request.RequestedAt)
			acts = append(acts, HarnessActOnStop{RunID: run.RunID, WorkItemID: run.WorkItemID, WorkItemTitle: run.WorkItemTitle, Request: request, Stop: stop})
		}
	}
	slices.SortStableFunc(acts, func(a, b HarnessActOnStop) int { return a.Request.RequestedAt.Compare(b.Request.RequestedAt) })
	return acts
}

// HarnessActsSince is the acts the harness took on its own after the given
// moment: what the development manager's next completed pass opens with, when
// the moment is the end of her last completed one.
func HarnessActsSince(runs []State, since time.Time) []HarnessActOnStop {
	var acts []HarnessActOnStop
	for _, act := range HarnessActsOn(runs) {
		if act.Request.RequestedAt.After(since) {
			acts = append(acts, act)
		}
	}
	return acts
}

// harnessContinuesWithin counts the continues the harness made on its own under
// point 4 within the hour before now. The continues it makes after a silent
// session or a check's time limit are not point 4's acts and are not counted.
func harnessContinuesWithin(runs []State, now time.Time) int {
	count := 0
	for _, act := range HarnessActsOn(runs) {
		if act.Request.Action == RecoverContinue && act.Request.Outcome != RecoveryPending &&
			now.Sub(act.Request.RequestedAt) < time.Hour && !act.Request.RequestedAt.After(now) {
			count++
		}
	}
	return count
}

// ChooseHarnessAct decides the one act the harness may take on its own on the
// run's latest stop, within the bounds:
//
//   - no act while the development manager is available;
//   - no act at all on a stop whose failure, matching on everything but the
//     item, is shown on SharedFailureItems or more items within
//     SharedFailureWindow;
//   - at most one act of its own on any stop, where the continues the harness
//     already makes after a silent session or a check's time limit count as
//     that one act. A wait that keeps the stop listed changes nothing about the
//     run, so it is not that act: a stop the harness could continue whose cause
//     has not cleared gets the wait at once, and the continue still follows if
//     the cause clears while she is unavailable. A second wait on a stop
//     already kept listed is not recorded;
//   - no second automatic continue after the same failure, and no continue past
//     PerHour continues in the hour across the product: either gets a wait that
//     keeps the stop listed instead.
func ChooseHarnessAct(in HarnessActInputs) HarnessActChoice {
	run := in.Run
	stop, stopped := run.LatestStop()
	if !in.Unavailable {
		return HarnessActChoice{Says: "the development manager is available, so the stop is hers to decide"}
	}
	if !run.Status.Terminal() || !stopped {
		return HarnessActChoice{Says: fmt.Sprintf("run %s has no stop of an ended run on her list", run.RunID)}
	}
	if items := itemsSharing(stop, in.ProductRuns, in.Now); len(items) >= SharedFailureItems {
		return HarnessActChoice{Says: fmt.Sprintf("the same failure is shown on %d items in the last %s (%s), so it is one problem and the harness takes no act on it", len(items), SharedFailureWindow, strings.Join(items, ", "))}
	}
	held := false
	for _, act := range HarnessActsOn([]State{run}) {
		if act.Stop.Attempt != stop.Attempt || !act.Stop.StoppedAt.Equal(stop.StoppedAt) {
			continue
		}
		if act.Request.Action == RecoverHold {
			held = true
			continue
		}
		return HarnessActChoice{Says: fmt.Sprintf("the harness already took its one act on this stop of run %s (%s)", run.RunID, act.Request.Action)}
	}
	var earlier []ActOnStop
	for _, act := range ActsOnStops(in.ItemRuns, in.Claims) {
		if act.Action != RecoverContinue || !act.ByHarness {
			continue
		}
		if act.RunID == run.RunID && act.StoppedAt.Equal(stop.StoppedAt) {
			return HarnessActChoice{Says: fmt.Sprintf("the harness already continued run %s on its own after this stop, which is its one act on it", run.RunID)}
		}
		earlier = append(earlier, act)
	}
	keep := func(why string) HarnessActChoice {
		if held {
			return HarnessActChoice{Says: why + "; the wait owned by the development manager the harness already recorded keeps the stop on her list"}
		}
		return HarnessActChoice{Act: HarnessKeepListed, Says: why + "; a wait owned by the development manager keeps the stop on her list"}
	}
	if in.FinishMergeAccepted {
		if !in.CommitOnTarget {
			return keep(fmt.Sprintf("run %s's commit is not on its target branch, and the harness never promotes a change or sends it to the forge again", run.RunID))
		}
		return HarnessActChoice{Act: HarnessFinishMerge, Says: fmt.Sprintf("run %s's commit is on its target branch, so the harness confirms the merge and completes the steps after it", run.RunID)}
	}
	if why := HarnessContinuable(run); why != "" {
		return keep(why)
	}
	if !in.CauseCleared {
		return keep(fmt.Sprintf("the cause of run %s's stop (%s) has not been shown to have cleared", run.RunID, stop.Reason))
	}
	for _, act := range earlier {
		if SameFailure(act.Stop, stop) {
			return keep(fmt.Sprintf("the harness continued %s on its own once already and it stopped again with the same failure", act.Says()))
		}
	}
	limit := in.PerHour
	if limit <= 0 {
		limit = 1
	}
	if made := harnessContinuesWithin(in.ProductRuns, in.Now); made >= limit {
		return keep(fmt.Sprintf("the harness has made %d continues on its own in the last hour, and execution.harness_recovery_per_hour allows %d", made, limit))
	}
	return HarnessActChoice{Act: HarnessContinue, Says: fmt.Sprintf("run %s stopped for %s, outside the work, and its cause has cleared, so the harness continues it at its %s step with its change, spending no repair attempt", run.RunID, stop.Reason, stop.Step)}
}

// RecordHarnessVerified writes run.verify's answer for an act the harness took
// on its own onto that act's entry, and changes no other field of the run. It
// is a narrow update (Store.Update), so a writer that changed the run in
// between loses nothing. An entry that is not the harness's own is refused.
type RecordHarnessVerified struct {
	RequestID string
	Verified  string
}

func (u RecordHarnessVerified) apply(state *State) (bool, error) {
	for index, request := range state.RecoveryRequests {
		if request.ID != u.RequestID {
			continue
		}
		if request.Harness == nil {
			return false, fmt.Errorf("request %s on run %s is not an act the harness took on its own", u.RequestID, state.RunID)
		}
		if request.Harness.Verified == u.Verified {
			return false, nil
		}
		requests := slices.Clone(state.RecoveryRequests)
		acting := *request.Harness
		acting.Verified = u.Verified
		requests[index].Harness = &acting
		state.RecoveryRequests = requests
		return true, nil
	}
	return false, fmt.Errorf("run %s records no request %s", state.RunID, u.RequestID)
}

// HarnessContinueOutstanding is the harness's own continue of this ended run
// that the work session has still to take up, and whether there is one: the
// run has ended, its record asks to be continued by a request the harness made
// on its own, that request was applied, and the run is still one the harness
// continues (HarnessContinuable) at a step the pipeline takes a run up at, with
// the branch, worktree and developer session it is continued in. The work
// session takes it up as it takes up a run whose AI session went silent
// (internal/orchestrator's stallcontinue.go).
func (s State) HarnessContinueOutstanding() (RecoveryRequest, bool) {
	if !s.Status.Terminal() || !s.RecoveryContinuationOutstanding(RecoverContinue) {
		return RecoveryRequest{}, false
	}
	request, found := s.RecoveryRequest(s.RecoveryContinuation.RequestID)
	if !found || request.Harness == nil || request.Outcome != RecoveryApplied || HarnessContinuable(s) != "" {
		return RecoveryRequest{}, false
	}
	switch s.Phase {
	case PhaseDeveloping, PhaseChecking, PhaseReviewing:
	default:
		return RecoveryRequest{}, false
	}
	if s.WorktreePath == "" || s.Branch == "" || s.BaseCommit == "" || s.TargetBranch == "" || s.WorktreeRemoved || s.BranchRemoved ||
		strings.TrimSpace(s.ProviderSessionID) == "" {
		return RecoveryRequest{}, false
	}
	return request, true
}

// LastCompletedPassEnd is when the role's latest completed pass ended, or the
// zero time where none has. A firing skipped because nothing had changed is not
// a completed pass, and neither is one that ended without completing, as the
// reading of whether a role is unavailable counts them.
func LastCompletedPassEnd(passes []Sweep, role domain.AgentRole) time.Time {
	var end time.Time
	for _, pass := range passes {
		if pass.Role != role || pass.IsSkip() || pass.Unfinished() {
			continue
		}
		ended := pass.EndedAt
		if ended.IsZero() {
			ended = pass.StartedAt
		}
		if ended.After(end) {
			end = ended
		}
	}
	return end
}
