package testharness

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/directive"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/readiness"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/staleness"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// LandedOnPull is a landing sweep that reports the given items landed, closing
// them in the harness's tracker as the real one closes them in bd, and refuses
// to say anything about the rest.
type LandedOnPull struct {
	Harness *ScheduleHarness
	Landed  map[string]bool
	Settles int
}

func (l *LandedOnPull) Settle(_ context.Context, entries []backlog.Entry, _ map[string]beads.WorkItem) (orchestrator.LandingSweep, error) {
	l.Settles++
	var sweep orchestrator.LandingSweep
	for _, entry := range entries {
		if !l.Landed[entry.ID] {
			continue
		}
		l.Harness.Mu.Lock()
		for index := range l.Harness.Items {
			if l.Harness.Items[index].ID == entry.ID {
				l.Harness.Items[index].Status = "closed"
			}
		}
		l.Harness.Mu.Unlock()
		sweep.Landed = append(sweep.Landed, orchestrator.LandedConversation{
			WorkItemID: entry.ID, Executor: entry.Executor,
			Document:  "docs/designs/management-and-supervision.md",
			RevisedAt: time.Date(2026, 9, 7, 5, 30, 0, 0, time.UTC),
			Reason:    entry.ID + " - side conversations designed",
		})
	}
	return sweep, nil
}

// ArchitectItemLanded is an item carried in the architect's conversation whose
// answering document is on the target branch.
func ArchitectItemLanded() beads.WorkItem {
	return beads.WorkItem{
		ID: "yoyodyne-ifd.429.199", Title: "The architect picks how the slow queue is read", Status: "open", Priority: 1,
		Executor: domain.ConversationWith(domain.RoleArchitect),
	}
}

// DeployedOver is the session's own binary: unchanged until a test deploys over
// it, and unreadable where a test says the reading itself fails.
type DeployedOver struct {
	Mu          sync.Mutex
	WasReplaced bool
	Failure     error
}

func (d *DeployedOver) Deploy() {
	d.Mu.Lock()
	defer d.Mu.Unlock()
	d.WasReplaced = true
}

func (d *DeployedOver) Replaced() (bool, error) {
	d.Mu.Lock()
	defer d.Mu.Unlock()
	if d.Failure != nil {
		return false, d.Failure
	}
	return d.WasReplaced, nil
}

func SameStates(got, want []runstate.WatchState) bool {
	if len(got) != len(want) {
		return false
	}
	for index := range got {
		if got[index] != want[index] {
			return false
		}
	}
	return true
}

type ScheduleHarness struct {
	orchestratortest.ScheduleTracker
	Mu                *sync.Mutex
	InFlight          map[string]runstate.State
	PausingDirectives map[string][]directive.Directive
	StaleItems        []staleness.WorkItem
	StaleErr          error
	IntakeHold        *runstate.IntakeHold
	Capacity          int
	// Slots is execution.developer_slots as each pull reads it: what each slot
	// prefers. Every other test here leaves it empty, which is every slot pulling
	// in the product manager's order.
	Slots   []domain.DeveloperSlot
	OpenErr error
	// Discharged is the human gates a person has recorded passing, and GatesErr
	// is a store that will not answer. Nothing recorded is the default, so an item
	// declaring a gate is one no pass may pull.
	Discharged map[string][]string
	GatesErr   error
	// BlockedRuns is the brake bound each pull reports, and prices is what each
	// run this harness ran cost. Both are per pull for the reason capacity is:
	// the scheduler re-reads them, and a test changes them under it.
	BlockedRuns int
	Prices      map[string]float64
	Dirty       []string
	// Sleeps counts the intervals a watching scheduler waited out, and OnSleep is
	// how a test changes the world between polls. It reports whether the session
	// carries on, so returning false is the operator stopping it.
	Sleeps  int
	OnSleep func(*ScheduleHarness, int) bool
	// OnPull runs at the start of every pull with the number of pulls already
	// made, which is how a test changes the configuration under a running
	// scheduler.
	OnPull func(*ScheduleHarness, int)
	// OnSchedulingWait runs, with the harness unlocked, after each reason the
	// pull keeps on an item, which is how a test makes those writes slow.
	OnSchedulingWait func(*ScheduleHarness)
	// FailList decides whether a tracker listing fails, with the number of
	// listings already made. It stands in for the store contention a reconcile or
	// a settling run makes, which is a reading that fails and then does not.
	Lists    int
	FailList func(*ScheduleHarness, int) error
	// Now is the clock a watching session stamps its retries against. The fake
	// sleep below advances it by exactly the interval it was asked to wait, so a
	// test that drives a session through a store outage spends no real time
	// reaching the window the session gives up at.
	Now time.Time
	// Run stands in for the pipeline. The default completes the item; a test
	// that cares about a refusal or a failure replaces it.
	Run func(*ScheduleHarness, string) (orchestrator.Outcome, error)
	// FeedbackRepairs is where a pull finds the repairs decided from feedback on
	// tracked pull requests; none by default.
	FeedbackRepairs orchestrator.ScheduleFeedbackRepairs
	// Stoppages is the harness's own record of work it stopped and nobody has
	// decided about, which is what separates a blocked status somebody has to
	// release from one whose blockers have all closed. A pull is wired with one
	// only where a test asks for it; without it a pull holds every blocked item,
	// which is what every other test here means.
	Stoppages readmodel.Stoppages
	// Decisions is what triage has already decided about the items those
	// stoppages belong to, which is what separates a held item waiting on the
	// development manager from one waiting on the harness carrying her decision
	// out. A pull wired without one passes every held item over as one nobody has
	// decided about, which is what every other test here means.
	Decisions readmodel.Decisions
	// escalate stands in for putting stopped work to the development manager,
	// with the number of passes already made. A pull is wired with one only where
	// a test asks for it, so every other test's pass is what it always was.
	Escalations  int
	EscalateFunc func(*ScheduleHarness, int) (orchestrator.EscalationSweep, error)
	// SummonFunc stands in for the brake firing her sweep out of its cadence, with
	// the hold as it was summoned over and the number of summonses so far.
	// summonses is every hold this harness was asked to summon her over,
	// releases every hold the scheduler lifted, and revisions how many times the
	// brake's record was rewritten. BrakeErr refuses the hold, cooldown is
	// execution.brake_cooldown as a pull reads it, and CycleBound is
	// execution.brake_escalation_cycles — left at zero, which is no bound, by
	// every test that is not about it.
	SummonFunc func(*ScheduleHarness, orchestrator.BrakeSummons, int) (orchestrator.Fired, error)
	// Beside counts the turns a session wired with it takes beside the pull — the
	// summons first among them — until each is handed back, and every poll this
	// harness sleeps waits them out first, so a summons is collected at the pull
	// after the one that made it however the goroutines were scheduled.
	Beside     *sync.WaitGroup
	Summonses  []runstate.IntakeHold
	Releases   []runstate.IntakeHold
	Revisions  int
	BrakeErr   error
	Cooldown   time.Duration
	CycleBound int
	// Tree stands in for the repository an item's stated prerequisites are read
	// against, and docketed is every unready item this harness was asked to route
	// to triage, by the key the docket would hold it under. A pull is wired with a
	// tree only where a test asks for one, so every other test's pass reads no
	// repository at all — which is what every pass did before this existed.
	Tree       orchestrator.ScheduleTree
	RouteErr   error
	Docketed   []string
	Unroutable bool
	// Triage is a real docket to route to in place of this harness's stand-in,
	// for the tests about what the durable docket and the report pile end up
	// holding across pulls.
	Triage orchestrator.ScheduleTriage
	// Attempts is every dispatch that never became a run this harness was asked to
	// record, and AttemptErr is a docket that refuses the write. They are separate
	// from the unready routing above because they describe the opposite thing: one
	// is an item nothing was spent on, and this is a start that was made and left
	// nothing behind.
	Attempts   []orchestrator.UnstartedAttempt
	AttemptErr error
	// fire stands in for waking a role on its cadence, with the number of passes
	// already made. A pull is wired with one only where a test asks for it, so
	// every other test's pass is a project that has scheduled nothing — which is
	// every project until one opts in.
	Firings  int
	FireFunc func(*ScheduleHarness, int) (orchestrator.RecurringSweep, error)
	// Recurring replaces the schedule a pull carries outright, for a test that
	// needs one that can also say when it is due.
	Recurring orchestrator.ScheduleRecurring
	// Outages is the product's record of the provider answering nobody, and
	// provider is what a watch asks whether the login has been renewed. A pull is
	// wired with them only where a test asks for it, so every other test's pass
	// reads no outage at all — which is what every pass did before the wait was
	// named.
	Outages     orchestrator.ScheduleOutages
	Provider    orchestrator.ScheduleProvider
	OutageProbe time.Duration
	// Divergences is the product's record of the target branches the harness
	// will not catch up to the remote's. A pull is wired with it only where a
	// test asks, so every other test's pass reads no divergence at all.
	Divergences orchestrator.ScheduleDivergences
	// MaxWaitingPullRequests and PersonMerges are the limit on pull requests
	// waiting for a person to merge and the runs waiting, wired only where a
	// test asks.
	MaxWaitingPullRequests int
	PersonMerges           orchestrator.PersonMergeWaits
	// LaunchSettings is the product's record of a developer's provider that did
	// not apply its launch settings, build the harness revision the
	// pull runs, and DeveloperProvider the configured developer's provider. A
	// pull is wired with them only where a test asks.
	LaunchSettings    orchestrator.ScheduleLaunchSettings
	Build             string
	DeveloperProvider domain.Backend
	// UsageLimits is the product's record of the provider refusing the harness
	// for want of capacity, and developers every endpoint a developer's turn can
	// end on. A pull is wired with them only where a test asks, so every other
	// test's pass reads no recorded window — which is what every pass did before.
	UsageLimits readmodel.UsageLimits
	Developers  []readmodel.AgentEndpoint
	// DeveloperModels is execution.developer_models, for a test that reads a
	// window against the model each item's labels map its run to.
	DeveloperModels []config.DeveloperModelRule
	// CapacityServed is what the provider has served since, read against the
	// refusals above; nil for every test that does not ask, which lifts nothing.
	CapacityServed readmodel.CapacityServedRecord
	// CapacityProbes and UnknownResetProbe are the probe record and the interval
	// a refusal with no reset is probed on; nil and zero for every test that does
	// not ask, which holds nothing on such a refusal.
	CapacityProbes    readmodel.CapacityProbeRecorder
	UnknownResetProbe time.Duration
	// outstanding stands in for the decisions the development manager recorded
	// and nobody has acted on, and carry for what firing one comes to. A pull is
	// wired with them only where a test asks, so every other test's pass carries
	// nothing out — which is what every pass did before this existed.
	Carried         []orchestrator.CarryOutTask
	OutstandingFunc func(*ScheduleHarness) ([]orchestrator.CarryOutTask, error)
	CarryFunc       func(*ScheduleHarness, orchestrator.CarryOutTask) (orchestrator.CarriedOut, orchestrator.Outcome, error)
	// PassedOver is what each pull handed the carry-out as the decisions it
	// offered and did not attempt, one map per pull, in order.
	PassedOver []map[string]string
	// Unattempted is told each time a pull hands over what it passed over, so a
	// test can wait on the account rather than poll for it; nil for every test
	// that does not wait, which tells nobody.
	Unattempted chan<- struct{}
	// Paused is the operator's pause over everything the harness spends, as the
	// pull reads it. A pull is wired with the switch only where a test asks, so
	// every other test's pass cannot see it — which is what every pass was before.
	Paused    bool
	SeePaused bool
	// audit stands in for the claim audit, with the claimed items the pull read,
	// and claims is the real one where a test drives it end to end. A pull is
	// wired with at most one of them and only where a test asks, so every other
	// test's pass is what it always was.
	Audits    int
	AuditFunc func(*ScheduleHarness, []beads.WorkItem) (orchestrator.ClaimSweep, error)
	Claims    orchestrator.ScheduleClaims
	// Finished is every run this harness has recorded an ending for, which is what
	// a claim audit settling a dead run produces.
	Finished []runstate.State
	// Landings stands in for the landing sweep. A pull is wired with one only
	// where a test asks, so every other test's pass closes nothing — which is
	// what every pass did before this existed.
	Landings orchestrator.ScheduleLandings
	// TeamClaims keeps the claims on the shared remote, where a test wires one.
	TeamClaims orchestrator.ScheduleTeamClaims
	// Poll is the interval a watching pull reports. A minute is the shipped one,
	// which no test spends: the fake sleep advances the clock by it instead. A
	// test that needs the session to wake from a run it is waiting on, in real
	// time, sets one short enough to.
	Poll time.Duration
	// DrainLimit is the bound a watching pull reports on the session's wait to
	// restart into a deployed build. The default is the shipped one, which no
	// test reaches in real time; a test about the bound running out sets one
	// short enough to.
	DrainLimit time.Duration
	// HostedRun stands in for the pipeline where a test needs the run to see the
	// context the session hosts it under — which is how the drain bound reaches
	// a run. It takes precedence over run where both are set.
	HostedRun func(context.Context, *ScheduleHarness, string) (orchestrator.Outcome, error)

	Pulls      int
	Order      []string
	Selections map[string]runstate.Selection
	Running    int
	Peak       int
	// Started is announced on every start, and holds one announcement however
	// many starts made it, so a test that read the order and found it short
	// waits here for the next start rather than polling a clock.
	Started chan struct{}

	// The rendezvous a test uses to require that runs actually overlap.
	Meet    int
	Arrived int
	Gate    chan struct{}
}

func NewScheduleHarness(items ...beads.WorkItem) *ScheduleHarness {
	harness := &ScheduleHarness{
		InFlight:          map[string]runstate.State{},
		PausingDirectives: map[string][]directive.Directive{},
		Selections:        map[string]runstate.Selection{},
		Prices:            map[string]float64{},
		Capacity:          1,
		Cooldown:          30 * time.Minute,
		Poll:              time.Minute,
		DrainLimit:        15 * time.Minute,
		Gate:              make(chan struct{}),
		Started:           make(chan struct{}, 1),
		Beside:            &sync.WaitGroup{},
		// The morning the session that provoked the retry died, so a test reading
		// its own timings reads the ones in the report.
		Now: time.Date(2026, 9, 1, 5, 40, 0, 0, time.UTC),
	}
	harness.ScheduleTracker = orchestratortest.ScheduleTracker{Items: items, ReadyItems: map[string]bool{}}
	harness.Mu = &harness.ScheduleTracker.Mu
	for _, item := range items {
		harness.ReadyItems[item.ID] = true
	}
	harness.Run = func(h *ScheduleHarness, id string) (orchestrator.Outcome, error) { return h.Complete(id), nil }
	return harness
}

// ReadyItems builds the ordinary case: open work at one priority, in the order
// given.
func ReadyItems(ids ...string) []beads.WorkItem {
	items := make([]beads.WorkItem, 0, len(ids))
	for _, id := range ids {
		items = append(items, beads.WorkItem{ID: id, Title: id, Status: "open", Priority: 2})
	}
	return items
}

// DevelopersMeet requires that many runs to be inside at once before any of them
// is let out. A test that asks for more overlap than the capacity allows
// deadlocks here, and is reported by the binary's own timeout with every run
// named in the dump as parked in rendezvous -- rather than by a bound of this
// test's own, which a loaded machine reaches with the scheduler working.
func (h *ScheduleHarness) DevelopersMeet(count int) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	h.Meet = count
}

func (h *ScheduleHarness) Rendezvous() {
	h.Mu.Lock()
	if h.Meet == 0 {
		h.Mu.Unlock()
		return
	}
	h.Arrived++
	if h.Arrived == h.Meet {
		close(h.Gate)
	}
	gate := h.Gate
	h.Mu.Unlock()
	<-gate
}

func (h *ScheduleHarness) Open(context.Context) (orchestrator.Pull, error) {
	h.Mu.Lock()
	pulls := h.Pulls
	h.Pulls++
	onPull := h.OnPull
	h.Mu.Unlock()
	if onPull != nil {
		onPull(h, pulls)
	}
	h.Mu.Lock()
	openErr, capacity, slots := h.OpenErr, h.Capacity, append([]domain.DeveloperSlot(nil), h.Slots...)
	h.Mu.Unlock()
	if openErr != nil {
		return orchestrator.Pull{}, openErr
	}
	h.Mu.Lock()
	blockedRuns, cooldown, cycleBound := h.BlockedRuns, h.Cooldown, h.CycleBound
	stoppages, decisions := h.Stoppages, h.Decisions
	var escalations orchestrator.ScheduleEscalations
	if h.EscalateFunc != nil {
		escalations = h
	}
	// The summons is wired only where a test supplies one, for the reason the
	// escalation is: a pull without one brakes and probes exactly as it would,
	// and records that she could not be summoned.
	var summons orchestrator.ScheduleSummons
	if h.SummonFunc != nil {
		summons = h
	}
	// A project that has scheduled nothing carries no trigger at all rather than
	// one with an empty schedule, which is what recurringTrigger returns for it.
	var recurring orchestrator.ScheduleRecurring
	if h.FireFunc != nil {
		recurring = h
	}
	if h.Recurring != nil {
		recurring = h.Recurring
	}
	var carryOut orchestrator.ScheduleCarryOut
	if h.OutstandingFunc != nil {
		carryOut = h
	}
	var holds orchestrator.OperatorHolds
	if h.SeePaused {
		holds = HarnessPause{h}
	}
	h.Mu.Unlock()
	h.Mu.Lock()
	tree := h.Tree
	poll, drainLimit := h.Poll, h.DrainLimit
	// The docket is wired whether or not a tree is, because the two things it
	// records are found at different moments: an unready item is found by reading
	// the tree, and a dispatch that never became a run is found by making one. A
	// pull that carries no docket at all is what `Unroutable` asks for.
	var docket orchestrator.ScheduleTriage
	if !h.Unroutable {
		docket = h
	}
	if h.Triage != nil {
		docket = h.Triage
	}
	claims := h.Claims
	feedbackRepairs := h.FeedbackRepairs
	if h.AuditFunc != nil {
		claims = h
	}
	h.Mu.Unlock()
	return orchestrator.Pull{
		Tracker: h, Runs: h, Intake: h, Directives: h, Staleness: h, Gates: h,
		Stoppages: stoppages, Decisions: decisions,
		Environment: h,
		Capacity:    capacity, Slots: slots, Start: h.Start, Escalations: escalations,
		Tree: tree, Triage: docket, Recurring: recurring, CarryOut: carryOut, Holds: holds, FeedbackRepairs: feedbackRepairs,
		Claims: claims, Landings: h.Landings, TeamClaims: h.TeamClaims,
		// A minute is the shipped interval, and no test spends one: the sleep is
		// the harness's own, so this is only what a watching pull is validated
		// against — unless a test shortened it to wake a waiting session.
		Poll:                        poll,
		BlockedRunsBeforeIntakeHold: blockedRuns,
		BrakeCooldown:               cooldown,
		BrakeEscalationCycles:       cycleBound,
		Brake:                       h,
		Summons:                     summons,
		Spend:                       h,
		Outages:                     h.Outages,
		Provider:                    h.Provider,
		OutageProbe:                 h.OutageProbe,
		UsageLimits:                 h.UsageLimits,
		Developers:                  h.Developers,
		DeveloperModels:             h.DeveloperModels,
		CapacityServed:              h.CapacityServed,
		CapacityProbes:              h.CapacityProbes,
		UnknownResetProbe:           h.UnknownResetProbe,
		Divergences:                 h.Divergences,
		MaxWaitingPullRequests:      h.MaxWaitingPullRequests,
		PersonMerges:                h.PersonMerges,
		LaunchSettings:              h.LaunchSettings,
		Build:                       h.Build,
		DeveloperProvider:           h.DeveloperProvider,
		RedeployDrainLimit:          drainLimit,
	}, nil
}

// Fire stands in for waking a role on its cadence, which like the delivery
// below is a provider turn the scheduler never makes itself.
func (h *ScheduleHarness) Fire(context.Context) (orchestrator.RecurringSweep, error) {
	h.Mu.Lock()
	h.Firings++
	passes, fire := h.Firings, h.FireFunc
	h.Mu.Unlock()
	return fire(h, passes)
}

// Escalate stands in for delivering one stopped run to the development
// manager's conversation, which is a provider turn the scheduler never makes
// itself.
func (h *ScheduleHarness) Escalate(context.Context) (orchestrator.EscalationSweep, error) {
	h.Mu.Lock()
	h.Escalations++
	passes, escalate := h.Escalations, h.EscalateFunc
	h.Mu.Unlock()
	return escalate(h, passes)
}

// Audit stands in for auditing the claims the tracker holds against the runs the
// harness has, which is the one thing in a pull that writes to the tracker
// without starting anything.
func (h *ScheduleHarness) Audit(_ context.Context, claimed []beads.WorkItem) (orchestrator.ClaimSweep, error) {
	h.Mu.Lock()
	h.Audits++
	audit := h.AuditFunc
	h.Mu.Unlock()
	return audit(h, claimed)
}

// Sleep stands in for waiting out a poll interval. It spends no time at all: a
// test that wants a session to end says so by returning false, which is the
// operator stopping it. The clock moves by what the wait asked for, so a session
// backing off through an outage reaches the window it gives up at.
func (h *ScheduleHarness) Sleep(_ context.Context, interval time.Duration) bool {
	h.Beside.Wait()
	h.Mu.Lock()
	h.Sleeps++
	h.Now = h.Now.Add(interval)
	sleeps, onSleep := h.Sleeps, h.OnSleep
	h.Mu.Unlock()
	if onSleep == nil {
		return false
	}
	return onSleep(h, sleeps)
}

// Brake is the brake placing the operator's own switch with its trip attached.
// Like the store it stands in for, it leaves a hold already in force exactly as
// it was.
func (h *ScheduleHarness) Brake(trip runstate.IntakeBrake, reason string, at time.Time) (runstate.IntakeHold, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	if h.BrakeErr != nil {
		return runstate.IntakeHold{}, h.BrakeErr
	}
	if h.IntakeHold != nil {
		return *h.IntakeHold, nil
	}
	held := runstate.IntakeHold{
		SchemaVersion: runstate.IntakeHoldSchemaVersion,
		ProductID:     "yoyodyne",
		HeldAt:        at,
		HeldBy:        runstate.IntakeHolderBrake,
		Reason:        reason,
		Brake:         &trip,
	}
	if err := held.Validate(); err != nil {
		return runstate.IntakeHold{}, err
	}
	h.IntakeHold = &held
	return held, nil
}

// ReviseBrake rewrites the brake's record on its own hold, refusing every other
// hold exactly as the store does.
func (h *ScheduleHarness) ReviseBrake(revise func(*runstate.IntakeBrake) error) (runstate.IntakeHold, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	if h.IntakeHold == nil || !h.IntakeHold.Braked() {
		return runstate.IntakeHold{}, runstate.ErrNoBrakeHold
	}
	revised := *h.IntakeHold.Brake
	if err := revise(&revised); err != nil {
		return *h.IntakeHold, err
	}
	if err := revised.Validate(); err != nil {
		return *h.IntakeHold, err
	}
	h.IntakeHold.Brake = &revised
	h.Revisions++
	return *h.IntakeHold, nil
}

// ReleaseBrake is the harness lifting the brake's own hold and no other: on
// the development manager's decision, or on a probe that landed.
func (h *ScheduleHarness) ReleaseBrake(string, time.Time) (runstate.IntakeHold, bool, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	if h.IntakeHold == nil || !h.IntakeHold.Braked() {
		return runstate.IntakeHold{}, false, nil
	}
	lifted := *h.IntakeHold
	h.IntakeHold = nil
	h.Releases = append(h.Releases, lifted)
	return lifted, true, nil
}

// Summon stands in for firing the development manager's sweep out of its
// cadence, which is a provider turn the scheduler never makes itself. It is
// wired into a pull only where a test supplies it.
func (h *ScheduleHarness) Summon(_ context.Context, summons orchestrator.BrakeSummons) (orchestrator.Fired, error) {
	h.Mu.Lock()
	h.Summonses = append(h.Summonses, summons.Hold)
	count, summon := len(h.Summonses), h.SummonFunc
	h.Mu.Unlock()
	return summon(h, summons, count)
}

// DecideBrake is the development manager recording a decision about the
// brake's hold from her conversation, which is a write the scheduler reads at
// its next poll rather than one it makes.
func (h *ScheduleHarness) DecideBrake(decision runstate.IntakeBrakeDecision, reason string) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	if h.IntakeHold == nil || !h.IntakeHold.Braked() {
		panic("decideBrake on a hold the brake did not place")
	}
	at := h.Now
	revised := *h.IntakeHold.Brake
	revised.Decision, revised.DecidedAt, revised.DecisionReason = decision, &at, reason
	h.IntakeHold.Brake = &revised
}

// Price is what the runs of one item cost, as the recorded evidence would say.
func (h *ScheduleHarness) Price(workItemID string) (runstate.ItemPrice, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	cost, priced := h.Prices[workItemID]
	if !priced {
		return runstate.ItemPrice{WorkItemID: workItemID}, nil
	}
	return runstate.ItemPrice{
		WorkItemID: workItemID,
		Runs:       []runstate.RunPrice{{RunID: "run-" + workItemID, WorkItemID: workItemID, CostUSD: cost}},
		TotalUSD:   cost,
	}, nil
}

// Admit puts work in the backlog, ready to pull. It is what a product manager
// admitting something while a session watches looks like from the queue's side.
func (h *ScheduleHarness) Admit(items ...beads.WorkItem) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	h.Items = append(h.Items, items...)
	for _, item := range items {
		h.ReadyItems[item.ID] = true
	}
}

// Block is what a run that stopped on a blocker does to the tracker: the item's
// status moves out of the ready queue and the reason is appended to its notes,
// which is exactly what beads.Client.Block does.
func (h *ScheduleHarness) Block(workItemID, reason string) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	delete(h.ReadyItems, workItemID)
	for index := range h.Items {
		if h.Items[index].ID == workItemID {
			h.Items[index].Status = "blocked"
			h.Items[index].Notes = strings.TrimSpace(h.Items[index].Notes + "\n" + reason)
		}
	}
}

// Unblock is the development manager releasing that item and changing nothing
// else about it, which is the recovery a session has to notice.
func (h *ScheduleHarness) Unblock(workItemID string) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	h.ReadyItems[workItemID] = true
	for index := range h.Items {
		if h.Items[index].ID == workItemID {
			h.Items[index].Status = "open"
		}
	}
}

// Amend changes what an item says, which is what a development manager
// replanning stopped work does to it.
func (h *ScheduleHarness) Amend(workItemID, description string) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	for index := range h.Items {
		if h.Items[index].ID == workItemID {
			h.Items[index].Description = description
		}
	}
}

// Release lifts the intake hold, which is the operator letting a braked session
// carry on.
func (h *ScheduleHarness) Release() {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	h.IntakeHold = nil
}

// RecordedSessions is the durable account a watch session writes about itself,
// as a test reads it back.
type RecordedSessions struct {
	Mu          sync.Mutex
	Transitions []RecordedTransition
	Failure     error
}

type RecordedTransition struct {
	State  runstate.WatchState
	Reason string
	// Running, executor, and unreadable are what a reader takes whose move follows
	// an idle poll from: the runs the session could see going, the conversation
	// carrying the work it passed over, and a reading of the harness that failed.
	Running    int
	Executor   domain.WorkItemExecutor
	Unreadable bool
	// Restarting is the session marking its last line as a restart rather than an
	// ending, which is what every surface reads to tell the operator whether
	// anything is waiting on them.
	Restarting bool
	// Released is a resume that is the harness releasing its own hold.
	Released bool
	// Window and WindowResetsAt are the provider's usage window the poll was made
	// inside, which is what every surface reads to tell this silence from one
	// nothing accounts for.
	Window         bool
	WindowResetsAt *time.Time
	// PassedOver is the same account the reason states, in the classes every
	// reader of it reads. It is what the stall alarm names a cause from, so a test
	// about what a woken operator is told reads it here.
	PassedOver runstate.PassedOver
	// Mover is whose move a braked poll is, in the hold's own words.
	Mover string
	// Draining is the session's wait to restart into a deployed build, with its
	// bound, on every line written while it lasts.
	Draining *runstate.WatchDrain
	// Pass is the recurring pass a note says the session has begun.
	Pass *runstate.WatchPass
	// EmptySlots is the account of empty developer slots a note carries.
	EmptySlots *runstate.EmptySlots
	// Clearing is the count of old reasons to clear a note carries.
	Clearing *runstate.ClearingReasons
}

func (r *RecordedSessions) Record(transition orchestrator.SessionState) error {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Failure != nil {
		return r.Failure
	}
	r.Transitions = append(r.Transitions, RecordedTransition{
		State:      transition.State,
		Mover:      transition.Mover,
		Reason:     transition.Reason,
		Running:    transition.Running,
		Executor:   transition.Executor,
		Unreadable: transition.Unreadable,
		Restarting: transition.Restarting,
		Released:   transition.Released,

		Window:         transition.ProviderWindow,
		WindowResetsAt: transition.ProviderWindowResetsAt,
		PassedOver:     transition.PassedOver,
		Draining:       transition.Draining,
		Pass:           transition.RecurringPass,
		EmptySlots:     transition.EmptySlots,
		Clearing:       transition.ClearingReasons,
	})
	return nil
}

// Entered is the first transition recorded into a state, whole rather than only
// its reason: a test about what a reader is told has to read the fields the
// reader's whose-move clause is derived from too.
func (r *RecordedSessions) Entered(state runstate.WatchState) (RecordedTransition, bool) {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	for _, transition := range r.Transitions {
		if transition.State == state {
			return transition, true
		}
	}
	return RecordedTransition{}, false
}

// Recorded is every transition in the order it was written, which is what a test
// about a state the session came out of has to read: entered above answers with
// the first of a state, and a window that lifted is a question about the last.
func (r *RecordedSessions) Recorded() []RecordedTransition {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	return append([]RecordedTransition(nil), r.Transitions...)
}

func (r *RecordedSessions) States() []runstate.WatchState {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	states := make([]runstate.WatchState, 0, len(r.Transitions))
	for _, transition := range r.Transitions {
		// An account of empty slots is a note about the slots rather than a
		// state the session entered, as every fold of the real log reads it.
		if transition.EmptySlots != nil {
			continue
		}
		states = append(states, transition.State)
	}
	return states
}

// Restarted reports the session having marked a stop as a restart rather than as
// an ending, which is what a reader takes whose move follows from.
func (r *RecordedSessions) Restarted() bool {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	for _, transition := range r.Transitions {
		if transition.Restarting {
			return true
		}
	}
	return false
}

// LastMover is whose move the most recent transition into a state named.
func (r *RecordedSessions) LastMover(state runstate.WatchState) string {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	mover := ""
	for _, transition := range r.Transitions {
		if transition.State == state {
			mover = transition.Mover
		}
	}
	return mover
}

func (r *RecordedSessions) Said(state runstate.WatchState) string {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	for _, transition := range r.Transitions {
		if transition.State == state {
			return transition.Reason
		}
	}
	return ""
}

// Clock is what a scheduler stamps its own timings with, moved only by the fake
// sleep above.
func (h *ScheduleHarness) Clock() time.Time {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	return h.Now
}

func (h *ScheduleHarness) List(ctx context.Context, status string) ([]beads.WorkItem, error) {
	h.Mu.Lock()
	h.Lists++
	lists, failList := h.Lists, h.FailList
	h.Mu.Unlock()
	if failList != nil {
		if err := failList(h, lists); err != nil {
			return nil, err
		}
	}
	return h.ScheduleTracker.List(ctx, status)
}

func (h *ScheduleHarness) Incomplete() ([]runstate.State, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	states := make([]runstate.State, 0, len(h.InFlight))
	for _, state := range h.InFlight {
		states = append(states, state)
	}
	return states, nil
}

func (h *ScheduleHarness) Held() (runstate.IntakeHold, bool, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	if h.IntakeHold == nil {
		return runstate.IntakeHold{}, false, nil
	}
	return *h.IntakeHold, true, nil
}

// DischargedGates is the human gates a person has recorded passing, as this
// harness is told to report them. Nothing recorded is the ordinary fixture: an
// item declaring a gate is then an item the scheduler must not pull.
func (h *ScheduleHarness) DischargedGates() (map[string][]string, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	if h.GatesErr != nil {
		return nil, h.GatesErr
	}
	discharged := make(map[string][]string, len(h.Discharged))
	for subject, gates := range h.Discharged {
		discharged[subject] = append([]string(nil), gates...)
	}
	return discharged, nil
}

func (h *ScheduleHarness) Pausing(workItemID string) ([]directive.Directive, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	return h.PausingDirectives[workItemID], nil
}

func (h *ScheduleHarness) Stale(context.Context) ([]staleness.WorkItem, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	if h.StaleErr != nil {
		return nil, h.StaleErr
	}
	return h.StaleItems, nil
}

// Start stands in for a reservation and a run: the item takes a slot, the
// selection is kept for the test to read, and the replaceable run decides what
// becomes of it.
func (h *ScheduleHarness) Start(ctx context.Context, workItemID string, selection runstate.Selection) (orchestrator.Outcome, error) {
	h.Mu.Lock()
	h.Order = append(h.Order, workItemID)
	select {
	case h.Started <- struct{}{}:
	default:
	}
	h.Selections[workItemID] = selection
	// A run a session before this one stopped for its redeploy is already in
	// flight, and re-adopting it continues that record rather than making one.
	prior, adopted := h.InFlight[workItemID]
	if !adopted {
		h.InFlight[workItemID] = runstate.State{RunID: "run-" + workItemID, WorkItemID: workItemID, Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping}
	}
	h.Running++
	if h.Running > h.Peak {
		h.Peak = h.Running
	}
	run, hostedRun := h.Run, h.HostedRun
	h.Mu.Unlock()

	h.Rendezvous()
	var outcome orchestrator.Outcome
	var err error
	if hostedRun != nil {
		outcome, err = hostedRun(ctx, h, workItemID)
	} else {
		outcome, err = run(h, workItemID)
	}

	h.Mu.Lock()
	switch {
	case err == nil && outcome.RedeployStop != nil:
		// A run the drain bound stopped is left in flight carrying its stop,
		// whoever started it, which is what the real pipeline records: the next
		// pull reads it exactly as the session that comes back will.
		stopped := h.InFlight[workItemID]
		stopped.Phase = outcome.RedeployStop.Phase
		stopped.RedeployStop = outcome.RedeployStop
		h.InFlight[workItemID] = stopped
	case adopted && (err != nil || outcome.Paused):
		// A re-adoption the pipeline refused or parked leaves the record exactly
		// as it found it, stop and all, which is what the real pipeline does:
		// only a run it picked up clears the stop.
		h.InFlight[workItemID] = prior
	default:
		delete(h.InFlight, workItemID)
	}
	h.Running--
	h.Mu.Unlock()
	return outcome, err
}

// Complete is what an ordinary run does to the tracker: the item closes and
// leaves the queue.
func (h *ScheduleHarness) Complete(workItemID string) orchestrator.Outcome {
	h.Close(workItemID)
	return orchestrator.Outcome{WorkItemID: workItemID, Status: runstate.StatusSucceeded, WorkItemClosed: true}
}

func (h *ScheduleHarness) Close(workItemID string) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	delete(h.ReadyItems, workItemID)
	for index := range h.Items {
		if h.Items[index].ID == workItemID {
			h.Items[index].Status = "closed"
		}
	}
}

// Retire drops an item's readiness and leaves its status alone. The real harness
// uses it rather than close because there the pipeline is what sets the status —
// closed when the work landed, blocked when a conflict stopped it — and a
// fixture that overwrote it would have the test asserting its own bookkeeping
// instead of what the run actually recorded.
func (h *ScheduleHarness) Retire(workItemID string) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	delete(h.ReadyItems, workItemID)
}

func (h *ScheduleHarness) PullOrder() []string {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	return append([]string(nil), h.Order...)
}

func (h *ScheduleHarness) SelectionFor(workItemID string) runstate.Selection {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	return h.Selections[workItemID]
}

// RealScheduleHarness runs the actual pipeline: one Git repository, one worktree
// root, one run state store, and a fresh provider per run. The provider is per
// run rather than shared because that is what a run genuinely is — its own
// process — and because two runs sharing one fake would be a data race the
// harness itself does not have.
type RealScheduleHarness struct {
	*ScheduleHarness
	T            *testing.T
	Repository   string
	WorktreeRoot string
	Store        *runstate.Store
	Directives   *runstate.DirectiveStore
	Holds        *runstate.OperatorHoldStore
	Intake       *runstate.IntakeHoldStore
	// Notes is every note a run appended to an item, which a test about what a
	// run records on its item reads.
	Notes []string
	// Develop is what each run's developer writes into its worktree. The default
	// gives every item a file of its own, which is the ordinary case; a test
	// about what happens when two changes collide points them at one path.
	Develop func(workItemID, worktree string) error
}

func NewRealScheduleHarness(t *testing.T, capacity int, ids ...string) *RealScheduleHarness {
	t.Helper()
	store, err := runstate.NewStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("runstate.NewStore() error = %v", err)
	}
	harness := &RealScheduleHarness{
		ScheduleHarness: NewScheduleHarness(ReadyItems(ids...)...),
		T:               t,
		Repository:      PipelineRepository(t),
		WorktreeRoot:    filepath.Join(t.TempDir(), "worktrees"),
		Store:           store,
		Directives:      NewDirectiveStore(t),
		Holds:           NewOperatorHoldStore(t),
		Intake:          NewIntakeHoldStore(t),
	}
	harness.Capacity = capacity
	harness.Develop = func(workItemID, worktree string) error {
		return os.WriteFile(filepath.Join(worktree, workItemID+".txt"), []byte("implemented\n"), 0o600)
	}
	return harness
}

func (h *RealScheduleHarness) Open(context.Context) (orchestrator.Pull, error) {
	h.Mu.Lock()
	h.Pulls++
	capacity := h.Capacity
	h.Mu.Unlock()
	return orchestrator.Pull{
		Tracker: h, Runs: h.Store, Intake: h.Intake, Directives: h.Directives, Gates: h.Store,
		Capacity: capacity, Start: h.Start,
	}, nil
}

// Start builds one real pipeline over the shared repository and run state and
// runs the item through it, exactly as the command does.
func (h *RealScheduleHarness) Start(ctx context.Context, workItemID string, selection runstate.Selection) (orchestrator.Outcome, error) {
	h.Mu.Lock()
	h.Selections[workItemID] = selection
	h.Mu.Unlock()

	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		h.Rendezvous()
		return h.Develop(workItemID, request.WorkingDirectory)
	}, ApproveVerdict)
	pipeline := NewSharedPipeline(h.T, h.Repository, h.WorktreeRoot, h.Store, h, provider, []string{"exit 0"})
	pipeline.Config.Execution.MaxConcurrentDevelopers = h.ScheduleHarness.Capacity
	pipeline.Config.Approvals.Integration = domain.ApprovalAutomatic
	pipeline.Config.Agents["developer"] = config.AgentConfig{
		Role: domain.RoleDeveloper, Backend: domain.BackendClaudeCode, Model: TestDeveloperModel,
		Instances: h.ScheduleHarness.Capacity,
	}
	pipeline.Config.Agents["reviewer"] = config.AgentConfig{
		Role: domain.RoleReviewer, Backend: domain.BackendClaudeCode, Model: TestReviewerModel,
		Instances: h.ScheduleHarness.Capacity,
	}
	pipeline.Reviewer = review.Reviewer{Backend: provider, Model: TestReviewerModel}
	pipeline.Directives = h.Directives
	pipeline.Holds = h.Holds
	pipeline.Intake = h.Intake
	// Every run needs an identifier of its own; the shared fixture's constant one
	// would have two concurrent runs claiming the same lease.
	pipeline.NewRunID = runstate.NewRunID
	pipeline.Selection = selection

	outcome, err := pipeline.Run(ctx, workItemID)
	h.Retire(workItemID)
	return outcome, err
}

// Show, Claim, RecordOutcome, Block, and Complete are the tracker the real
// pipeline drives. They are the fake harness's items behind its own mutex,
// because three runs are calling them at once.
func (h *RealScheduleHarness) Show(_ context.Context, id string) (beads.WorkItem, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	for _, item := range h.Items {
		if item.ID == id {
			return item, nil
		}
	}
	return beads.WorkItem{}, fmt.Errorf("no work item %s", id)
}

func (h *RealScheduleHarness) Claim(_ context.Context, id string) (beads.WorkItem, *beads.StaleBlockClear, error) {
	item, err := h.SetStatus(id, "in_progress")
	return item, nil, err
}

func (h *RealScheduleHarness) RecordOutcome(_ context.Context, id, notes string) (beads.WorkItem, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	h.Notes = append(h.Notes, notes)
	return h.ItemLocked(id)
}

// RecordedNotes is every note the runs appended to an item, in order.
func (h *RealScheduleHarness) RecordedNotes() []string {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	return append([]string(nil), h.Notes...)
}

func (h *RealScheduleHarness) Block(_ context.Context, id, _ string) (beads.WorkItem, error) {
	return h.SetStatus(id, "blocked")
}

func (h *RealScheduleHarness) Release(_ context.Context, id, _ string) (beads.WorkItem, error) {
	return h.SetStatus(id, "open")
}

func (h *RealScheduleHarness) Complete(_ context.Context, id, _ string) (beads.WorkItem, error) {
	return h.SetStatus(id, "closed")
}

// Reopen puts the item back in the backlog under the parking it was given, which
// is the whole of what a later pull reads: an item returned open and unparked is
// one the very next poll offers again.
func (h *RealScheduleHarness) Reopen(_ context.Context, id, _ string, parking domain.WorkItemParking) (beads.WorkItem, error) {
	h.Mu.Lock()
	for index := range h.Items {
		if h.Items[index].ID == id {
			h.Items[index].Parking = parking
		}
	}
	h.Mu.Unlock()
	return h.SetStatus(id, "open")
}

// ReturnForDesign puts the item back in the backlog labelled needs-design, which
// is what holds it from the next pull.
func (h *RealScheduleHarness) ReturnForDesign(_ context.Context, id, _ string) (beads.WorkItem, error) {
	h.Mu.Lock()
	for index := range h.Items {
		if h.Items[index].ID == id && !domain.NeedsDesign(h.Items[index].Labels) {
			h.Items[index].Labels = append(h.Items[index].Labels, domain.NeedsDesignLabel)
		}
	}
	h.Mu.Unlock()
	return h.SetStatus(id, "open")
}

func (h *RealScheduleHarness) AddBlocker(_ context.Context, id, blockerID string) error {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	for index := range h.Items {
		if h.Items[index].ID == id {
			h.Items[index].Dependencies = append(h.Items[index].Dependencies,
				beads.Dependency{IssueID: id, ID: blockerID, Type: "blocks"})
			return nil
		}
	}
	return fmt.Errorf("no work item %s", id)
}

func (h *RealScheduleHarness) SetStatus(id, status string) (beads.WorkItem, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	for index := range h.Items {
		if h.Items[index].ID == id {
			h.Items[index].Status = status
			return h.Items[index], nil
		}
	}
	return beads.WorkItem{}, fmt.Errorf("no work item %s", id)
}

func (h *RealScheduleHarness) ItemLocked(id string) (beads.WorkItem, error) {
	for _, item := range h.Items {
		if item.ID == id {
			return item, nil
		}
	}
	return beads.WorkItem{}, fmt.Errorf("no work item %s", id)
}

// RecordUnreadyItem stands in for routing an item the tree is not ready for to
// the development manager's docket, and records the key the durable docket would
// hold it under so a test can say that repeated pulls are one entry.
func (h *ScheduleHarness) RecordUnreadyItem(item beads.WorkItem, unmet []readiness.Unmet) (bool, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	if h.RouteErr != nil {
		return false, h.RouteErr
	}
	key := triage.UnreadyKey(item.ID, readiness.Kinds(unmet))
	for _, already := range h.Docketed {
		if already == key {
			return false, nil
		}
	}
	h.Docketed = append(h.Docketed, key)
	return true, nil
}

// SettleUnreadyItems stands in for taking an unready entry off the docket: a key
// whose item the pull no longer finds unready for the same kinds is dropped.
func (h *ScheduleHarness) SettleUnreadyItems(reread func(workItemID string) orchestrator.UnreadyReading) (int, error) {
	h.Mu.Lock()
	docketed := append([]string(nil), h.Docketed...)
	h.Mu.Unlock()
	var kept []string
	settled := 0
	for _, key := range docketed {
		id := strings.Split(key, ":")[1]
		reading := reread(id)
		if reading.Unreadable || (reading.Present && triage.UnreadyKey(id, readiness.Kinds(reading.Unmet)) == key) {
			kept = append(kept, key)
			continue
		}
		settled++
	}
	h.Mu.Lock()
	h.Docketed = kept
	h.Mu.Unlock()
	return settled, nil
}

// RecordUnstartedAttempt stands in for docketing a dispatch that failed before
// any run record existed, and keeps what it was handed so a test can say what the
// durable record would hold.
func (h *ScheduleHarness) RecordUnstartedAttempt(attempt orchestrator.UnstartedAttempt) (bool, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	if h.AttemptErr != nil {
		return false, h.AttemptErr
	}
	h.Attempts = append(h.Attempts, attempt)
	return true, nil
}

// RecordedAttempts is what this harness was asked to docket, read under the lock
// because the session records them from its own goroutine while a test reads
// them from another.
func (h *ScheduleHarness) RecordedAttempts() []orchestrator.UnstartedAttempt {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	return append([]orchestrator.UnstartedAttempt(nil), h.Attempts...)
}

// ValidateReady is the readiness gate: the machine refuses every run while
// somebody's uncommitted work is sitting in the primary checkout.
func (h *ScheduleHarness) ValidateReady(context.Context) error {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	if len(h.Dirty) == 0 {
		return nil
	}
	return gitworktree.PrimaryDirtyError{Paths: append([]string(nil), h.Dirty...)}
}

// LeaveUncommitted is the hand edit that stopped the line: two lines saved in
// the primary checkout and never committed.
func (h *ScheduleHarness) LeaveUncommitted(paths ...string) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	h.Dirty = paths
}

// Commit is the operator doing the one thing that releases the line.
func (h *ScheduleHarness) Commit() {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	h.Dirty = nil
}
