package orchestrator

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/health"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runinspect"
	"github.com/mason-bryant/yoyodyne/internal/runrecover"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// harnessActsDocket is the development manager's list as the acts read it,
// and the closing the harness's continuation makes on it.
type harnessActsDocket struct {
	entries []triage.Entry
	closed  []triage.Closure
}

func (d *harnessActsDocket) List() ([]triage.Entry, error) { return d.entries, nil }

func (d *harnessActsDocket) Close(closure triage.Closure) (bool, error) {
	d.closed = append(d.closed, closure)
	for index := range d.entries {
		if d.entries[index].Key == closure.Key {
			closed := closure
			d.entries[index].Closed = &closed
		}
	}
	return true, nil
}

type harnessActsWorktrees struct{}

func (harnessActsWorktrees) VerifyOwnedHead(context.Context, gitworktree.Worktree) error { return nil }
func (harnessActsWorktrees) ChangedPaths(context.Context, gitworktree.Worktree) ([]string, error) {
	return []string{"internal/example.go"}, nil
}

type harnessActsUsage struct {
	refusals []runstate.UsageLimitExhaustion
}

func (u *harnessActsUsage) List() ([]runstate.UsageLimitExhaustion, error) { return u.refusals, nil }

type harnessActsFollowUps struct{ recorded []followup.FollowUp }

func (f *harnessActsFollowUps) List() ([]followup.FollowUp, error) { return f.recorded, nil }

type noOutage struct{}

func (noOutage) Standing() (runstate.ProviderOutage, bool, error) {
	return runstate.ProviderOutage{}, false, nil
}

// harnessActsHome is a state folder of its own holding one run that ended at
// its checks on a provider's usage limit, outside the work, with its change
// kept, on the development manager's list.
type harnessActsHome struct {
	store        *runstate.Store
	observations *runstate.HealthObservationStore
	docket       *harnessActsDocket
	usage        *harnessActsUsage
	run          runstate.State
	unavailable  bool
	followUps    harnessActsFollowUps
	since        time.Time
}

func newHarnessActsHome(t *testing.T) *harnessActsHome {
	t.Helper()
	return newHarnessActsHomeStopped(t, runstate.StopUsagePause)
}

func newHarnessActsHomeStopped(t *testing.T, reason runstate.StopClass) *harnessActsHome {
	t.Helper()
	root := t.TempDir()
	store, err := runstate.NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	observations, err := runstate.NewHealthObservationStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now().UTC().Add(-3 * time.Hour)
	running := runstate.State{
		SchemaVersion: runstate.StateSchemaVersion, RunID: runID, ProductID: "yoyodyne", RepositoryID: "yoyodyne",
		WorkItemID: "yoyodyne-task", Backend: domain.BackendClaudeCode, Status: runstate.StatusRunning, Phase: runstate.PhaseChecking,
		StartedAt: started, UpdatedAt: started,
		WorktreePath: "/state/worktrees/yoyodyne-task", Branch: "yoyodyne/yoyodyne-task/1a2b3c4d", BaseCommit: strings.Repeat("a", 40), TargetBranch: "main",
		ProviderSessionID: "7a04a848-4264-45f1-a310-0792bdcac02d",
	}
	if err := store.Create(running); err != nil {
		t.Fatal(err)
	}
	stoppedAt := time.Now().UTC().Add(-time.Hour)
	stopped := running
	stopped.Status, stopped.StopClass, stopped.UpdatedAt, stopped.CompletedAt = runstate.StatusFailed, reason, stoppedAt, &stoppedAt
	stopped.Blocker = "Yoyodyne stopped this item: the provider's usage limit"
	if err := store.Save(stopped); err != nil {
		t.Fatal(err)
	}
	read, err := store.Load(runID)
	if err != nil {
		t.Fatal(err)
	}
	if stop, found := read.LatestStop(); !found || !stop.Kept || (reason != runstate.StopChecks && stop.Cause != runstate.StopCauseOutside) {
		t.Fatalf("stop = %+v, want one with its change kept, outside the work unless it is a check failure", stop)
	}
	resets := time.Now().UTC().Add(time.Hour)
	return &harnessActsHome{
		store: store, observations: observations, run: read,
		docket: &harnessActsDocket{entries: []triage.Entry{{SchemaVersion: triage.SchemaVersion, Key: "stop-" + runID, Class: triage.ClassStoppedRun,
			ProductID: "yoyodyne", RunID: runID, WorkItemID: read.WorkItemID, RecordedAt: stoppedAt}}},
		usage: &harnessActsUsage{refusals: []runstate.UsageLimitExhaustion{{At: stoppedAt, ResetsAt: &resets, WorkItemID: read.WorkItemID}}},
		since: time.Now().UTC().Add(-2 * time.Hour),
	}
}

func (h *harnessActsHome) recoverer() runrecover.Recoverer {
	inspector := runinspect.Inspector{Runs: h.store}
	return runrecover.Recoverer{Runs: h.store, Observations: h.observations, Continuable: RecoveryContinuable, Finishable: RecoveryFinishable,
		Waitable: RecoveryWaitable, SameAct: h.store.SameActRefusal, Verify: inspector.VerifyCarried,
		Blockers: func(context.Context, string) ([]string, error) { return nil, nil }}
}

func (h *harnessActsHome) actor(t *testing.T) HarnessActor {
	return HarnessActor{
		Docket: h.docket, Runs: h.store, Claims: h.store.Reruns(), Recover: h.recoverer(), Finishable: RecoveryFinishable, PerHour: 4,
		Causes: HarnessCauses{UsageLimits: h.usage, Outages: noOutage{}, FollowUps: &h.followUps, UnknownResetPause: 30 * time.Minute},
		Observe: func(context.Context) HarnessObservation {
			observedAt := time.Now().UTC()
			id := "health-harness-" + observedAt.Format("150405.000000000")
			id = strings.ReplaceAll(id, ".", "-")
			if err := h.observations.Save(id, observedAt, json.RawMessage(`{}`)); err != nil {
				t.Fatalf("keep observation: %v", err)
			}
			return HarnessObservation{ID: id, ObservedAt: observedAt, Unavailable: h.unavailable, Since: h.since, NewBuildRunning: true}
		},
	}
}

func (h *harnessActsHome) load(t *testing.T) runstate.State {
	t.Helper()
	state, err := h.store.Load(h.run.RunID)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// A stop outside the work whose cause clears while the development manager
// is unavailable, walked from the stop to the harness's continue and its
// check: nothing while she is available, nothing while the usage limit
// stands, then one continue through run.recover with the harness named,
// checked with run.verify, taken up by the carry-out as a silent session's
// continuation is, spending nothing, and listed at the start of her next pass.
func TestTheHarnessContinuesAStopOutsideTheWorkOnceItsCauseClearsWhileSheIsUnavailable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarnessActsHome(t)

	// Available: the harness takes no act, whatever the stop.
	h.usage.refusals = nil
	if taken, err := h.actor(t).Act(ctx); err != nil || len(taken) != 0 {
		t.Fatalf("Act() while she is available = %#v, %v; want nothing", taken, err)
	}
	h.usage = &harnessActsUsage{refusals: newHarnessActsHome(t).usage.refusals}

	// Unavailable, the limit not reset: the wait owned by her that keeps the
	// stop listed, at once, and no second one on the next look.
	h.unavailable = true
	held, err := h.actor(t).Act(ctx)
	if err != nil || len(held) != 1 || held[0].Act != runstate.HarnessKeepListed || held[0].Outcome != runrecover.Applied {
		t.Fatalf("Act() before the reset = %#v, %v; want the hold owned by her", held, err)
	}
	if state := h.load(t); state.RecoveryHold == nil || state.RecoveryHold.Owner != domain.RoleDevelopmentManager {
		t.Fatalf("hold = %#v, want one owned by the development manager", state.RecoveryHold)
	}
	if again, err := h.actor(t).Act(ctx); err != nil || len(again) != 0 {
		t.Fatalf("Act() again before the reset = %#v, %v; want nothing more", again, err)
	}

	// The reset passes: one continue, recorded with the harness and the time.
	past := time.Now().UTC().Add(-time.Minute)
	h.usage.refusals[0].ResetsAt = &past
	taken, err := h.actor(t).Act(ctx)
	if err != nil || len(taken) != 1 || taken[0].Act != runstate.HarnessContinue || taken[0].Outcome != runrecover.Applied {
		t.Fatalf("Act() after the reset = %#v, %v; want one continue applied", taken, err)
	}
	if taken[0].Verified == "" {
		t.Fatalf("act %#v was not checked with run.verify", taken[0])
	}
	state := h.load(t)
	entry, found := state.RecoveryRequest(taken[0].Request)
	if !found || entry.Harness == nil || !entry.Harness.Since.Equal(h.since) || entry.Harness.Verified == "" {
		t.Fatalf("entry = %#v, want the harness named, the time she became unavailable and the check's answer", entry)
	}
	if state.RecoveryHold != nil {
		t.Fatalf("hold = %#v, want the harness's continue to have cleared it", state.RecoveryHold)
	}
	if asked, outstanding := state.HarnessContinueOutstanding(); !outstanding || asked.ID != entry.ID {
		t.Fatalf("HarnessContinueOutstanding() = %#v, %v; want the request outstanding", asked, outstanding)
	}
	// A second look takes no second act on the same stop.
	if again, err := h.actor(t).Act(ctx); err != nil || len(again) != 0 {
		t.Fatalf("Act() again = %#v, %v; want nothing more on the stop", again, err)
	}

	// The carry-out takes it up as a silent session's continuation.
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: state.WorkItemID, Title: "Task", Status: "blocked"}}
	started := ""
	continuer := StallContinuer{
		Docket: h.docket, Runs: h.store, Intake: newIntakeHoldStore(t), Items: tracker, Worktrees: harnessActsWorktrees{}, Capacity: 1,
		Start: func(_ context.Context, _, runID string) (Outcome, error) {
			started = runID
			return Outcome{RunID: runID}, nil
		},
	}
	carry := CarryOut{Docket: h.docket, Decisions: h.store.Triage(), Reruns: h.store.Reruns(), Runs: h.store, Stalls: continuer}
	tasks, err := carry.Outstanding()
	if err != nil || len(tasks) != 1 || tasks[0].Decision != DecisionContinueStall || tasks[0].RunID != state.RunID {
		t.Fatalf("Outstanding() = %#v, %v; want the harness's continue", tasks, err)
	}
	carried, _, err := carry.Carry(ctx, tasks[0])
	if err != nil || !carried.Carried || started != state.RunID {
		t.Fatalf("Carry() = %#v, %v (started %q); want the run continued", carried, err, started)
	}
	continued := h.load(t)
	last := continued.RepairContinuations[len(continued.RepairContinuations)-1]
	if continued.Status != runstate.StatusRunning || continued.Phase != runstate.PhaseChecking || !last.ByHarness || last.RecoveryRequest != entry.ID ||
		last.GrantedAttempts != 0 || continued.RepairAttempts != state.RepairAttempts || continued.RecoveryContinuation.TakenUpAt == nil {
		t.Fatalf("continued = %#v, want it running at its checks, the request taken up, nothing spent", continued)
	}
	if len(h.docket.closed) != 1 || !strings.Contains(h.docket.closed[0].DecidedBy, "development manager was unavailable") {
		t.Fatalf("closures = %#v, want the stop taken off her list by the harness", h.docket.closed)
	}
	if verification := h.recoverer().VerifyHarnessAct(ctx, state.RunID, entry.ID); verification.Verdict == runinspect.Unknown {
		t.Fatalf("VerifyHarnessAct() = %#v, want a verdict", verification)
	}
	// The harness's continue counts once as its act, not again as a stall's.
	if acts := runstate.ActsOnStops([]runstate.State{continued}, nil); len(acts) != 1 {
		t.Fatalf("ActsOnStops() = %#v, want the one continue", acts)
	}

	// Her next pass opens with it.
	runs, err := HarnessActRuns(h.store, h.docket.entries, h.since)
	if err != nil {
		t.Fatal(err)
	}
	section := health.HarnessActsSection(runstate.HarnessActsSince(runs, h.since))
	for _, want := range []string{"while you were unavailable", "continue on run " + state.RunID, string(runstate.StopUsagePause), "Check: "} {
		if !strings.Contains(section, want) {
			t.Fatalf("section does not say %q:\n%s", want, section)
		}
	}
}

// A merge the recovery tool would finish whose commit is not on the target
// branch is never promoted or sent to the forge again: while she is
// unavailable the harness records only a hold owned by her that keeps the stop
// listed.
func TestTheHarnessKeepsAnUnlandedMergeListedForHer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarnessActsHome(t)
	h.unavailable = true
	actor := h.actor(t)
	actor.Finishable = func(runstate.State) error { return nil }
	actor.OnTarget = func(context.Context, runstate.State) (bool, error) { return false, nil }
	taken, err := actor.Act(ctx)
	if err != nil || len(taken) != 1 || taken[0].Act != runstate.HarnessKeepListed || taken[0].Action != runstate.RecoverHold || taken[0].Outcome != runrecover.Applied {
		t.Fatalf("Act() = %#v, %v; want one hold owned by her keeping the stop listed", taken, err)
	}
	recorded := h.load(t)
	if recorded.RecoveryHold == nil || recorded.RecoveryHold.Owner != domain.RoleDevelopmentManager {
		t.Fatalf("hold = %#v, want one owned by the development manager", recorded.RecoveryHold)
	}
	if _, outstanding := recorded.HarnessContinueOutstanding(); outstanding {
		t.Fatal("a hold must not ask for a continue")
	}
	// That hold is its one act on the stop.
	if again, err := actor.Act(ctx); err != nil || len(again) != 0 {
		t.Fatalf("Act() again = %#v, %v; want nothing more", again, err)
	}
}

// Her pass is only skipped by the cheap reading where her latest pass
// completed within the hour.
func TestMayBeUnavailableReadsHerLatestPass(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	completed := runstate.Sweep{Role: domain.RoleDevelopmentManager, Turns: 1, StartedAt: now.Add(-20 * time.Minute), EndedAt: now.Add(-10 * time.Minute)}
	if mayBeUnavailable([]runstate.Sweep{completed}, now) {
		t.Fatal("a pass completed ten minutes ago leaves her available")
	}
	if !mayBeUnavailable([]runstate.Sweep{completed}, now.Add(2*time.Hour)) {
		t.Fatal("a pass completed over an hour ago may leave her unavailable")
	}
	if !mayBeUnavailable(nil, now) {
		t.Fatal("no pass at all may leave her unavailable")
	}
}

// checkFollowUp is a follow-up about the home's run with the check given,
// passed at the time given or still open.
func (h *harnessActsHome) checkFollowUp(check followup.Check, passed *time.Time) followup.FollowUp {
	recorded := followup.FollowUp{ID: "fu-" + h.run.RunID, About: []followup.Subject{{Kind: followup.SubjectRun, ID: h.run.RunID}}, Check: check, State: followup.StateOpen}
	if passed != nil {
		recorded.State, recorded.Passed = followup.StatePassed, &followup.Passed{At: *passed}
	}
	return recorded
}

// A stop whose cause has an environment check of its own is waited on while
// that check is open, kept listed by the hold owned by her at once, and
// continued once the check passed after the stop; where no check is recorded
// for it, it gets the hold and nothing more.
func TestTheHarnessReadsAnEnvironmentStopsFollowUpCheck(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	environment := followup.Check{Name: followup.CheckEnvironment, Arguments: map[string]string{followup.ArgCheck: string(followup.EnvironmentXcodeLicense)}}

	waiting := newHarnessActsHomeStopped(t, runstate.StopOutside)
	waiting.unavailable = true
	waiting.followUps.recorded = []followup.FollowUp{waiting.checkFollowUp(environment, nil)}
	if taken, err := waiting.actor(t).Act(ctx); err != nil || len(taken) != 1 || taken[0].Act != runstate.HarnessKeepListed {
		t.Fatalf("Act() with the check open = %#v, %v; want the hold owned by her", taken, err)
	}
	passed := time.Now().UTC().Add(-time.Minute)
	waiting.followUps.recorded = []followup.FollowUp{waiting.checkFollowUp(environment, &passed)}
	if taken, err := waiting.actor(t).Act(ctx); err != nil || len(taken) != 1 || taken[0].Act != runstate.HarnessContinue || taken[0].Outcome != runrecover.Applied {
		t.Fatalf("Act() once the check passed = %#v, %v; want one continue", taken, err)
	}

	unchecked := newHarnessActsHomeStopped(t, runstate.StopOutside)
	unchecked.unavailable = true
	if taken, err := unchecked.actor(t).Act(ctx); err != nil || len(taken) != 1 || taken[0].Act != runstate.HarnessKeepListed || taken[0].Outcome != runrecover.Applied {
		t.Fatalf("Act() with no check recorded = %#v, %v; want the hold owned by her", taken, err)
	}
}

// A stop for an account the provider refused is continued only on a check of
// the provider that passed after the stop; no usage refusal and no outage on
// record is not enough, and with nothing to look again it is kept listed.
func TestTheHarnessContinuesAnAccountStopOnlyOnAPassedProviderCheck(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	provider := followup.Check{Name: followup.CheckProviderUsable, Arguments: map[string]string{followup.ArgProvider: "claude-code"}}

	unchecked := newHarnessActsHomeStopped(t, runstate.StopDeveloperAccount)
	unchecked.unavailable = true
	unchecked.usage.refusals = nil
	if taken, err := unchecked.actor(t).Act(ctx); err != nil || len(taken) != 1 || taken[0].Act != runstate.HarnessKeepListed {
		t.Fatalf("Act() with no provider check = %#v, %v; want the hold owned by her", taken, err)
	}

	checked := newHarnessActsHomeStopped(t, runstate.StopDeveloperAccount)
	checked.unavailable = true
	checked.usage.refusals = nil
	before := checked.run.Stops[len(checked.run.Stops)-1].StoppedAt.Add(-time.Minute)
	checked.followUps.recorded = []followup.FollowUp{checked.checkFollowUp(provider, &before)}
	if taken, err := checked.actor(t).Act(ctx); err != nil || len(taken) != 1 || taken[0].Act != runstate.HarnessKeepListed {
		t.Fatalf("Act() with a check that passed before the stop = %#v, %v; want the hold owned by her", taken, err)
	}

	passing := newHarnessActsHomeStopped(t, runstate.StopDeveloperAccount)
	passing.unavailable = true
	passing.usage.refusals = nil
	after := time.Now().UTC().Add(-time.Minute)
	passing.followUps.recorded = []followup.FollowUp{passing.checkFollowUp(provider, &after)}
	if taken, err := passing.actor(t).Act(ctx); err != nil || len(taken) != 1 || taken[0].Act != runstate.HarnessContinue || taken[0].Outcome != runrecover.Applied {
		t.Fatalf("Act() once the provider check passed = %#v, %v; want one continue", taken, err)
	}
}

// A stop the harness could continue gets the hold while its cause stands; if
// she is available again before the cause clears, the harness takes no
// further act, and the stop is hers.
func TestTheHarnessTakesNoFurtherActOnceSheIsBack(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarnessActsHome(t)
	h.unavailable = true
	if taken, err := h.actor(t).Act(ctx); err != nil || len(taken) != 1 || taken[0].Act != runstate.HarnessKeepListed {
		t.Fatalf("Act() before the reset = %#v, %v; want the hold owned by her", taken, err)
	}
	h.unavailable = false
	past := time.Now().UTC().Add(-time.Minute)
	h.usage.refusals[0].ResetsAt = &past
	if taken, err := h.actor(t).Act(ctx); err != nil || len(taken) != 0 {
		t.Fatalf("Act() once she is back = %#v, %v; want nothing", taken, err)
	}
	if _, outstanding := h.load(t).HarnessContinueOutstanding(); outstanding {
		t.Fatal("no continue is asked for once she is back")
	}
}

// With the development manager unavailable, a check failure on the change is
// hers to decide: the harness never continues it, and records only a wait
// owned by her that keeps the stop on her list, once.
func TestTheHarnessKeepsACheckFailureOnTheChangeListedForHer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarnessActsHomeStopped(t, runstate.StopChecks)
	if stop, _ := h.run.LatestStop(); stop.Cause == runstate.StopCauseOutside {
		t.Fatalf("stop = %+v, want one on the work", stop)
	}
	h.unavailable = true
	h.usage.refusals = nil
	taken, err := h.actor(t).Act(ctx)
	if err != nil || len(taken) != 1 || taken[0].Act != runstate.HarnessKeepListed || taken[0].Action != runstate.RecoverHold || taken[0].Outcome != runrecover.Applied {
		t.Fatalf("Act() = %#v, %v; want one wait owned by her", taken, err)
	}
	state := h.load(t)
	if state.RecoveryHold == nil || state.RecoveryHold.Owner != domain.RoleDevelopmentManager {
		t.Fatalf("hold = %#v, want one owned by the development manager", state.RecoveryHold)
	}
	entry, found := state.RecoveryRequest(taken[0].Request)
	if !found || entry.Harness == nil || !entry.Harness.Since.Equal(h.since) {
		t.Fatalf("entry = %#v, want the harness named as the one acting", entry)
	}
	if _, outstanding := state.HarnessContinueOutstanding(); outstanding {
		t.Fatal("a check failure on the change must not be continued")
	}
	if again, err := h.actor(t).Act(ctx); err != nil || len(again) != 0 {
		t.Fatalf("Act() again = %#v, %v; want no second wait", again, err)
	}
}
