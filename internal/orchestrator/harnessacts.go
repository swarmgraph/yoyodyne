package orchestrator

// The harness's own acts on a stop while the development manager is
// unavailable (docs/designs/forward-progress.md, point 4). On each pull the
// watch loop asks HarnessActor.Act: it takes a fresh health observation, and
// only where that observation finds her unavailable does it look at the stops
// on her list. For each it lets runstate.ChooseHarnessAct pick the one act, if
// any, within the bounds, sends that act through run.recover with the harness
// named and the time she became unavailable, and checks it with run.verify.
//
// It never repairs, reruns, gives an item back, raises a limit, cancels a run,
// or lifts a hold or the operator's pause. A continue it asks for is taken up
// by the carry-out of recorded decisions as a silent session's continuation is
// (stallcontinue.go, harnessContinueTask); a finish of the merge by the same
// carry-out's finish of a merge asked for through run.recover.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/runinspect"
	"github.com/mason-bryant/yoyodyne/internal/runrecover"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// HarnessObservation is what the acts read of one health observation: its
// identity and time, which every act is bound to, the development manager's
// availability as it found it, and whether every copy of the harness is on the
// newest build.
type HarnessObservation struct {
	ID          string
	ObservedAt  time.Time
	Unavailable bool
	Since       time.Time
	// NewBuildRunning is no copy of the harness found on an old build.
	NewBuildRunning bool
	// Problem is why no observation could be taken, where none was.
	Problem string
}

// HarnessRecoverer is run.recover as the harness's own acts use it; it is
// satisfied by runrecover.Recoverer.
type HarnessRecoverer interface {
	RecoverFor(ctx context.Context, requester runrecover.Requester, request runrecover.Request) runrecover.Result
	VerifyHarnessAct(ctx context.Context, runID, requestID string) runinspect.Verification
}

// HarnessActor takes the harness's own acts on the stops on the development
// manager's list while she is unavailable.
type HarnessActor struct {
	Docket CarryOutDocket
	Runs   HarnessRuns
	Claims interface {
		List() ([]runstate.Rerun, error)
	}
	// Observe takes and keeps a fresh health observation.
	Observe func(ctx context.Context) HarnessObservation
	// Passes is the record of recurring passes. Optional: where it is wired,
	// no observation is taken while the development manager's latest pass
	// completed within the hour, since every reason she counts as unavailable
	// needs her latest pass overdue or not completing (mayBeUnavailable).
	Passes interface {
		List() ([]runstate.Sweep, []runstate.UnreadableSweep, error)
	}
	// Causes says whether a stop's cause has demonstrably cleared.
	Causes HarnessCauses
	// OnTarget reads whether the run's commit is on its target branch, read as
	// the act is decided.
	OnTarget func(ctx context.Context, state runstate.State) (bool, error)
	// Finishable is the recovery tool's rule for finishing a merge
	// (RecoveryFinishable).
	Finishable func(runstate.State) error
	Recover    HarnessRecoverer
	// PerHour is execution.harness_recovery_per_hour in force.
	PerHour int
	Clock   execution.Clock
}

// HarnessActTaken is one act the harness sent, and what became of it.
type HarnessActTaken struct {
	RunID      string                  `json:"run_id"`
	WorkItemID string                  `json:"work_item_id"`
	Act        runstate.HarnessAct     `json:"act"`
	Request    string                  `json:"request"`
	Says       string                  `json:"says"`
	Outcome    runrecover.Outcome      `json:"outcome"`
	Result     string                  `json:"result"`
	Verified   runinspect.Verdict      `json:"verified,omitempty"`
	Action     runstate.RecoveryAction `json:"action"`
}

func (a HarnessActor) now() time.Time {
	if a.Clock == nil {
		return execution.RealClock{}.Now().UTC()
	}
	return a.Clock.Now().UTC()
}

// Act takes the observation and every act it allows. While the development
// manager is available it sends nothing.
func (a HarnessActor) Act(ctx context.Context) ([]HarnessActTaken, error) {
	if a.Observe == nil || a.Docket == nil || a.Runs == nil || a.Recover == nil {
		return nil, errors.New("the harness's own acts on a stop need an observation, the list of stopped runs, the run records and run.recover wired")
	}
	if a.Passes != nil {
		if passes, _, err := a.Passes.List(); err == nil && !mayBeUnavailable(passes, a.now()) {
			return nil, nil
		}
	}
	entries, err := a.Docket.List()
	if err != nil {
		return nil, fmt.Errorf("read the list of stopped runs: %w", err)
	}
	if len(openStops(entries)) == 0 {
		return nil, nil
	}
	observation := a.Observe(ctx)
	if observation.ID == "" {
		return nil, fmt.Errorf("no health observation could be taken, so the harness took no act of its own: %s", nonEmpty(observation.Problem, "nothing was said"))
	}
	if !observation.Unavailable {
		return nil, nil
	}
	runs, err := HarnessActRuns(a.Runs, entries, a.now().Add(-runstate.SharedFailureWindow))
	if err != nil {
		return nil, err
	}
	var claims []runstate.Rerun
	if a.Claims != nil {
		if claims, err = a.Claims.List(); err != nil {
			return nil, fmt.Errorf("read the re-run claims: %w", err)
		}
	}
	byID := make(map[string]runstate.State, len(runs))
	for _, run := range runs {
		byID[run.RunID] = run
	}
	var taken []HarnessActTaken
	var problems []error
	seen := map[string]bool{}
	for _, entry := range openStops(entries) {
		if seen[entry.RunID] {
			continue
		}
		seen[entry.RunID] = true
		state, found := byID[entry.RunID]
		if !found || !state.Status.Terminal() {
			continue
		}
		stop, stopped := state.LatestStop()
		if !stopped {
			continue
		}
		// A stop she has already decided is hers to have carried out.
		if _, decided := state.StopDecisionOf(stop); decided {
			continue
		}
		act, err := a.actOn(ctx, observation, state, stop, runs, claims)
		if err != nil {
			problems = append(problems, err)
		}
		if act != nil {
			taken = append(taken, *act)
		}
	}
	return taken, errors.Join(problems...)
}

func (a HarnessActor) actOn(ctx context.Context, observation HarnessObservation, state runstate.State, stop runstate.RunStop, runs []runstate.State, claims []runstate.Rerun) (*HarnessActTaken, error) {
	now := a.now()
	in := runstate.HarnessActInputs{Unavailable: true, Run: state, ProductRuns: runs, PerHour: a.PerHour, Now: now}
	itemRuns, err := a.Runs.Runs(state.WorkItemID)
	if err != nil {
		return nil, fmt.Errorf("read the runs of %s: %w", state.WorkItemID, err)
	}
	in.ItemRuns = itemRuns
	for _, claim := range claims {
		if claim.WorkItemID == state.WorkItemID {
			in.Claims = append(in.Claims, claim)
		}
	}
	if a.Finishable != nil && a.Finishable(state) == nil {
		in.FinishMergeAccepted = true
		if a.OnTarget != nil {
			onTarget, err := a.OnTarget(ctx, state)
			if err != nil {
				return nil, fmt.Errorf("read whether run %s's commit is on its target branch: %w", state.RunID, err)
			}
			in.CommitOnTarget = onTarget
		}
	} else if runstate.HarnessContinuable(state) == "" {
		cause := a.Causes.Cleared(observation, state, now)
		in.CauseCleared = cause.Cleared
		// A stop whose cause something will look at again is left alone while
		// the cause stands: its one act is kept for the continue, the stop stays
		// on her list meanwhile, and the next pull looks again. One that nothing
		// would show clearing goes on to the hold owned by her now
		// (ChooseHarnessAct keeps a stop whose cause has not cleared listed).
		if !cause.Cleared && cause.Pending {
			return nil, nil
		}
	}
	choice := runstate.ChooseHarnessAct(in)
	if choice.Act == runstate.HarnessNoAct {
		return nil, nil
	}
	request := runrecover.Request{
		ID: harnessRequestID(state.RunID, stop, choice.Act), Run: state.RunID, Observation: observation.ID,
		ExpectStatus: state.Status, ExpectPhase: state.Phase, Stop: &runrecover.Stop{Attempt: stop.Attempt, At: stop.StoppedAt},
		Action: choice.Act.RecoveryAction(), Reason: oneline.Bound(choice.Says, runrecover.MaxTextBytes),
	}
	if choice.Act == runstate.HarnessKeepListed {
		request.Hold = &runrecover.HoldRequest{
			Owner:      domain.RoleDevelopmentManager,
			NextAction: "decide this stop when you are back; the harness took no other act on it",
			FollowUp:   "the stop stays on your list until you decide it",
		}
	}
	acting := &runstate.HarnessActing{Since: observation.Since}
	result := a.Recover.RecoverFor(ctx, runrecover.Requester{Role: domain.RoleDevelopmentManager, Harness: acting}, request)
	act := &HarnessActTaken{RunID: state.RunID, WorkItemID: state.WorkItemID, Act: choice.Act, Request: request.ID, Says: choice.Says,
		Outcome: result.Outcome, Result: result.Says, Action: request.Action}
	if result.Outcome == runrecover.Applied && !result.Repeat {
		act.Verified = a.Recover.VerifyHarnessAct(ctx, state.RunID, request.ID).Verdict
	}
	return act, nil
}

// HarnessRuns is the run records the harness's own acts read, through the
// run store's indexes rather than every record it holds.
type HarnessRuns interface {
	Load(runID string) (runstate.State, error)
	Runs(workItemID string) ([]runstate.State, error)
	RunsEndedOrStartedSince(since time.Time) ([]runstate.State, []runstate.Unreadable, error)
}

// HarnessActRuns is the runs the harness's own acts are counted and listed
// from: every run that started or ended since the moment, which holds the
// continues of the last hour and the failures of the last day, and every run
// with an open stop on the development manager's list, which holds every act
// still standing on a stop however long ago its run ended.
func HarnessActRuns(runs HarnessRuns, entries []triage.Entry, since time.Time) ([]runstate.State, error) {
	recent, _, err := runs.RunsEndedOrStartedSince(since)
	if err != nil {
		return nil, fmt.Errorf("read the runs since %s: %w", since.Local().Format("Jan 2 15:04 MST"), err)
	}
	seen := make(map[string]bool, len(recent))
	for _, run := range recent {
		seen[run.RunID] = true
	}
	for _, entry := range openStops(entries) {
		if seen[entry.RunID] {
			continue
		}
		seen[entry.RunID] = true
		state, err := runs.Load(entry.RunID)
		if err != nil {
			continue
		}
		recent = append(recent, state)
	}
	return recent, nil
}

// openStops is the entries on the development manager's list that nothing has
// settled: stopped runs and publications.
func openStops(entries []triage.Entry) []triage.Entry {
	var open []triage.Entry
	for _, entry := range entries {
		if entry.Closed == nil && (entry.Class == triage.ClassStoppedRun || entry.Class == triage.ClassPublication) && entry.RunID != "" {
			open = append(open, entry)
		}
	}
	return open
}

// mayBeUnavailable is false only where the development manager's latest pass
// completed within the hour, which no reason she counts as unavailable allows
// for long: an overdue pass is at least an hour overdue, three passes in a row
// not completing leave her latest not completed, and an endpoint refusing every
// call stops her next pass completing. It decides nothing; the observation does.
func mayBeUnavailable(passes []runstate.Sweep, now time.Time) bool {
	var latest *runstate.Sweep
	for index := range passes {
		pass := passes[index]
		if pass.Role != domain.RoleDevelopmentManager || pass.IsSkip() {
			continue
		}
		if latest == nil || pass.StartedAt.After(latest.StartedAt) {
			latest = &passes[index]
		}
	}
	if latest == nil || latest.Unfinished() {
		return true
	}
	return now.Sub(runstate.LastCompletedPassEnd(passes, domain.RoleDevelopmentManager)) >= time.Hour
}

// harnessRequestID is the one identifier an act of the harness's own on one
// stop is sent under, so a send whose answer was lost is answered from the
// record rather than made again.
func harnessRequestID(runID string, stop runstate.RunStop, act runstate.HarnessAct) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%s|%s", runID, stop.Attempt, stop.StoppedAt.UTC().Format(time.RFC3339Nano), act)))
	return "harness-" + string(act) + "-" + hex.EncodeToString(sum[:])[:24]
}

// HarnessCauses says whether the cause of a stop outside the work has
// demonstrably cleared, from the harness's own records and the observation the
// act is bound to:
//
//   - a provider's usage limit, once no refusal the provider recorded still
//     stands and no provider outage stands;
//   - an account the provider refused, or a lapsed login, once a check of the
//     provider recorded on the run's follow-ups passed after the stop (that the
//     provider can be used, or that its login is valid), with no refusal or
//     outage standing;
//   - a provider that could not be reached, or a session that ended after its
//     retries, once no provider outage stands or such a check passed;
//   - a cause with an environment check of its own, once that check, recorded
//     on the run's follow-ups, passed after the stop;
//   - a restart onto a new build, once the observation finds no copy of the
//     harness on an old build.
//
// Where the cause has not cleared, it also says whether something will look at
// it again: a usage limit still to reset, an outage the harness keeps probing,
// an open follow-up check on the run, or a copy still to move onto the new
// build. A stop with one of those is waited on, keeping the harness's one act
// for the continue; a stop with none gets the hold owned by her at once.
type HarnessCauses struct {
	UsageLimits interface {
		List() ([]runstate.UsageLimitExhaustion, error)
	}
	Outages interface {
		Standing() (runstate.ProviderOutage, bool, error)
	}
	// FollowUps is the follow-up records, where a check of the provider or of
	// the environment is recorded and its passing kept.
	FollowUps interface {
		List() ([]followup.FollowUp, error)
	}
	UnknownResetPause time.Duration
}

// CauseReading is what HarnessCauses found about one stop's cause.
type CauseReading struct {
	Cleared bool
	// Pending says something will look at the cause again, so the stop is
	// waited on rather than given the hold now.
	Pending bool
	Says    string
}

// Cleared reads the run's latest stop's cause.
func (c HarnessCauses) Cleared(observation HarnessObservation, state runstate.State, now time.Time) CauseReading {
	stop, _ := state.LatestStop()
	switch stop.Reason {
	case runstate.StopUsagePause:
		if reading, standing := c.standing(now); standing {
			return reading
		}
		return CauseReading{Cleared: true}
	case runstate.StopDeveloperAccount, runstate.StopReviewAccount:
		if reading, standing := c.standing(now); standing {
			return reading
		}
		return c.checkPassed(state, stop, providerCheck, "no check of the provider's login or account has passed since the stop")
	case runstate.StopProvider, runstate.StopRelaunchBudget:
		if reading, standing := c.standing(now); standing {
			return reading
		}
		return CauseReading{Cleared: true}
	case runstate.StopOutside:
		return c.checkPassed(state, stop, environmentCheck, "the stop's environment check is not recorded as passed since the stop")
	case runstate.StopRedeploy:
		if !observation.NewBuildRunning {
			return CauseReading{Pending: true, Says: "a copy of the harness is still on an old build"}
		}
		return CauseReading{Cleared: true}
	}
	return CauseReading{Says: fmt.Sprintf("nothing the harness reads shows the cause of a %s stop has cleared", stop.Reason)}
}

// standing is a usage limit or a provider outage still standing, each of which
// the harness keeps looking at, or what could not be read about them, which
// nothing shows will clear.
func (c HarnessCauses) standing(now time.Time) (CauseReading, bool) {
	if c.UsageLimits == nil || c.Outages == nil {
		return CauseReading{Says: "what the provider has refused, or whether it answers, is not wired to be read"}, true
	}
	refusals, err := c.UsageLimits.List()
	if err != nil {
		return CauseReading{Says: fmt.Sprintf("what the provider has refused could not be read: %v", err)}, true
	}
	for _, refusal := range refusals {
		if refusal.WindowClosed(now, c.UnknownResetPause) {
			return CauseReading{Pending: true, Says: "a usage limit the provider named has not reset yet"}, true
		}
	}
	outage, outaged, err := c.Outages.Standing()
	switch {
	case err != nil:
		return CauseReading{Says: fmt.Sprintf("whether the provider answers could not be read: %v", err)}, true
	case outaged:
		return CauseReading{Pending: true, Says: strings.TrimSpace(outage.Says())}, true
	}
	return CauseReading{}, false
}

// providerCheck and environmentCheck are the follow-up checks that show each
// kind of cause cleared.
func providerCheck(check followup.Check) bool {
	return check.Name == followup.CheckProviderUsable ||
		(check.Name == followup.CheckEnvironment && check.Arguments[followup.ArgCheck] == string(followup.EnvironmentProviderLogin))
}

func environmentCheck(check followup.Check) bool {
	return check.Name == followup.CheckEnvironment || check.Name == followup.CheckCommand
}

// checkPassed is the cause cleared where a follow-up about the run with such a
// check passed after the stop, waited on where one is still open, and neither
// where none is recorded.
func (c HarnessCauses) checkPassed(state runstate.State, stop runstate.RunStop, kind func(followup.Check) bool, none string) CauseReading {
	if c.FollowUps == nil {
		return CauseReading{Says: "the follow-up checks are not wired to be read"}
	}
	followUps, err := c.FollowUps.List()
	if err != nil {
		return CauseReading{Says: fmt.Sprintf("the follow-up checks could not be read: %v", err)}
	}
	reading := CauseReading{Says: none}
	for _, recorded := range followUps {
		if !kind(recorded.Check) || !aboutRun(recorded, state.RunID) {
			continue
		}
		switch {
		case recorded.Passed != nil && recorded.Passed.At.After(stop.StoppedAt):
			return CauseReading{Cleared: true}
		case recorded.State == followup.StateOpen:
			reading = CauseReading{Pending: true, Says: "the stop's follow-up check has not passed yet"}
		}
	}
	return reading
}

// aboutRun reports a follow-up about the run or one of its stops.
func aboutRun(recorded followup.FollowUp, runID string) bool {
	for _, subject := range recorded.About {
		if (subject.Kind == followup.SubjectRun || subject.Kind == followup.SubjectStop) && strings.HasPrefix(subject.ID, runID) {
			return true
		}
	}
	return false
}

// ScheduleHarnessActs takes the harness's own acts on the stops on the
// development manager's list while she is unavailable. A ScheduleCarryOut that
// also satisfies it has them taken on every pull; it is satisfied by *CarryOut.
type ScheduleHarnessActs interface {
	CarryHarnessActs(ctx context.Context) ([]HarnessActTaken, error)
}

// CarryHarnessActs is HarnessActs.Act, or nothing where none is wired.
func (c CarryOut) CarryHarnessActs(ctx context.Context) ([]HarnessActTaken, error) {
	if c.HarnessActs == nil {
		return nil, nil
	}
	return c.HarnessActs.Act(ctx)
}

func (s Scheduler) carryOutHarnessActs(ctx context.Context, schedule *Schedule, pull Pull) {
	acts, takes := pull.CarryOut.(ScheduleHarnessActs)
	if pull.CarryOut == nil || !takes {
		return
	}
	taken, err := acts.CarryHarnessActs(ctx)
	schedule.HarnessActs = append(schedule.HarnessActs, taken...)
	if err != nil {
		schedule.CarryOutProblem = joinProblem(schedule.CarryOutProblem, fmt.Sprintf("the harness's own acts on stops while the development manager is unavailable were not all taken on this pull: %v", err))
	}
}
