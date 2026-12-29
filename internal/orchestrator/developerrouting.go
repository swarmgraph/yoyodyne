package orchestrator

// Running a developer run's invocations on the endpoint pair its developer slot
// is pinned to (docs/designs/claude-execution-and-account-routing.md).
//
// A slot with an explicit `routing` pair is the whole of what this file acts
// on. A run reserved for such a slot records the slot and the resolved pair on
// its own record before anything is claimed, and every developer invocation the
// run makes after that — the first attempt, a repair, a reissue after a wait, a
// resumed attempt after a restart — reads its endpoint off that record rather
// than off the configuration, so a reload, an edited label rule, or another
// run taking a slot changes nothing about a run already going. A slot with no
// pair, and every project that configures none, takes none of this beyond the
// slot number every developer run records: its runs are invoked exactly as they
// always were. A run that started before its project configured
// pairs is given its slot's pair at its next repair or continuation
// (adoptDeveloperRouting), and is routed from then on as if it had started on it.
//
// The work a routed run asks of its developer is divided into logical
// operations: the first attempt at the item is one, and each repair answering
// a recorded failure is another. An operation's identity survives a reissue, a
// wait, and a restart, because it is found again on the run's record by what it
// is for (the repair attempt it answers) rather than minted afresh. Every
// provider launch under it is a separately recorded attempt, started behind the
// launch gate of runstate's launch.go so the attempt's process is written down
// before the provider can begin work.
//
// An operation may move from its primary to its alternate once, and only for a
// usage limit: the provider classifying an attempt's refusal as one, or the
// primary already known to be limited before anything is launched, in which case
// the alternate serves the first attempt and no primary attempt is recorded.
// Nothing else switches — a login, a permission refusal, an unknown failure, a
// failing check, or a reviewer's finding is answered exactly as it is on a run
// with no pair. The alternate is checked before it is used, and one that cannot
// serve leaves the operation on its primary, waiting the limit out the way a run
// with no pair does, with the reason recorded on the operation. Once switched,
// the operation stays on the alternate through every reissue and wait; the next
// genuine operation starts from the primary again.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// RoutingStore is the run store's routing writer, the launch gate's record, and
// launch recovery. It is satisfied by *runstate.Store. A run whose slot has an
// explicit endpoint pair needs it; any other run records its slot through it
// where the store has it, and goes without a recorded slot where it has not.
type RoutingStore interface {
	ClaimSlot(ctx context.Context, held runstate.State, number, capacity int, at time.Time) (runstate.State, error)
	UpdateRouting(ctx context.Context, held runstate.State, change func(*runstate.RunRouting) (bool, error)) (runstate.State, error)
	BeginLaunch(ctx context.Context, runID, operationID, attemptID string) (*runstate.AttemptLaunch, error)
	ReconcileLaunch(ctx context.Context, runID, operationID string, recovery runstate.LaunchRecovery) (runstate.LaunchReconciliation, error)
}

// RoutingMigrator establishes routing for a run recorded without a pair. It is
// satisfied by *runstate.Store (MigrateRouting), and a store without it leaves
// such a run as it is (adoptDeveloperRouting).
type RoutingMigrator interface {
	MigrateRouting(ctx context.Context, held runstate.State, capacity int, snapshotFor func(slot int) (runstate.RoutingSnapshot, error), operation *runstate.OperationRequest, at time.Time) (runstate.State, error)
}

// EndpointLimits says whether an account and model are already known to have
// reached a usage limit, before anything is launched on them.
type EndpointLimits interface {
	KnownLimited(accountAlias, model string, now time.Time) (KnownLimit, bool, error)
}

// KnownLimit is a usage limit recorded against an account and model that still
// stands: when it resets where the provider said, and what recorded it.
type KnownLimit struct {
	ResetsAt *time.Time
	Says     string
}

// RecordedEndpointLimits reads known limits from the refusals the harness has
// already written down: the usage-limit log, every run parked on a limit, and
// the served invocations that lift a refusal before its quoted reset. A
// refusal that named no reset stands for one probe interval from when it was
// met, because that is how long the harness itself waits before asking again.
type RecordedEndpointLimits struct {
	Refusals          readmodel.UsageLimits
	Runs              ScheduleRuns
	Served            readmodel.CapacityServedRecord
	UnknownResetPause time.Duration
}

// KnownLimited reports the latest standing refusal of exactly this account and
// model. A refusal that names no account is not read as one of this account's,
// because guessing which account it was is how a working endpoint gets skipped.
func (l RecordedEndpointLimits) KnownLimited(accountAlias, model string, now time.Time) (KnownLimit, bool, error) {
	var refusals []runstate.UsageLimitExhaustion
	if l.Refusals != nil {
		logged, err := l.Refusals.List()
		if err != nil {
			return KnownLimit{}, false, fmt.Errorf("read the usage-limit log: %w", err)
		}
		refusals = append(refusals, logged...)
	}
	if l.Runs != nil {
		runs, err := l.Runs.Incomplete()
		if err != nil {
			return KnownLimit{}, false, fmt.Errorf("read the runs parked on a usage limit: %w", err)
		}
		refusals = append(refusals, readmodel.ParkedRunRefusals(runs)...)
	}
	evidence := readmodel.CapacityEvidence{}
	if l.Served != nil {
		served, err := l.Served.List()
		if err != nil {
			return KnownLimit{}, false, fmt.Errorf("read the invocations the provider served: %w", err)
		}
		evidence.Served = served
	}
	found, known := KnownLimit{}, false
	var latest time.Time
	for _, refusal := range evidence.Standing(refusals) {
		if strings.TrimSpace(refusal.AccountAlias) != accountAlias || strings.TrimSpace(refusal.Model) != model {
			continue
		}
		switch {
		case refusal.ResetsAt != nil && refusal.ResetsAt.After(now):
		case refusal.ResetsAt == nil && l.UnknownResetPause > 0 && now.Sub(refusal.At) < l.UnknownResetPause:
		default:
			continue
		}
		if known && !refusal.At.After(latest) {
			continue
		}
		latest, known = refusal.At, true
		found = KnownLimit{ResetsAt: refusal.ResetsAt, Says: fmt.Sprintf("a usage limit was recorded against it at %s for %s", refusal.At.UTC().Format(time.RFC3339), refusal.Waiting)}
		if refusal.ResetsAt != nil {
			found.Says += fmt.Sprintf(", resetting at %s", refusal.ResetsAt.UTC().Format(time.RFC3339))
		} else {
			found.Says += ", naming no reset time"
		}
	}
	return found, known, nil
}

// developerSlotKey carries the developer slot the scheduler pulled a run into,
// on the context the run is started under, for the reason the landing notice
// travels that way: the scheduler hosts the run and whoever wired the start
// builds the pipeline, and the context is the one thing both hand along.
type developerSlotKey struct{}

func withDeveloperSlot(ctx context.Context, slot int) context.Context {
	return context.WithValue(ctx, developerSlotKey{}, slot)
}

// developerSlotOf is the slot a run was pulled into, and zero for a run started
// any other way — by name, or by a continuation of a run that already has one.
func developerSlotOf(ctx context.Context) int {
	slot, _ := ctx.Value(developerSlotKey{}).(int)
	return slot
}

// reconcileWait bounds how long a run waits, in this process, for an earlier
// attempt it cannot show has stopped, and reconcilePoll is how often it looks.
// Past the bound the run stops with the reason rather than launching beside it.
const (
	reconcileWait = 2 * time.Minute
	reconcilePoll = 5 * time.Second
)

// routesDeveloperSlots reports a configuration naming an endpoint pair for at
// least one developer slot. Only such a project refuses to start a run the
// scheduler did not pull into a slot when no slot number is free to record it
// in (pinDeveloperRouting).
func (p Pipeline) routesDeveloperSlots() bool {
	for _, slot := range p.Config.Execution.DeveloperSlots {
		if slot.Routing != nil {
			return true
		}
	}
	return false
}

func (p Pipeline) routingStore() (RoutingStore, bool) {
	store, ok := p.Store.(RoutingStore)
	return store, ok
}

// developerName is the configured developer agent's name, which endpoint
// resolution reads the developer's defaults under.
func (p Pipeline) developerName() string {
	for _, name := range p.agentNames() {
		if p.Config.Agents[name].Role == domain.RoleDeveloper {
			return name
		}
	}
	return ""
}

// slotPair is the explicit endpoint pair configured for a slot, resolved now,
// and false for a slot with none.
func (p Pipeline) slotPair(slot int, labels []string) (config.ResolvedEndpointPair, bool, error) {
	if slot < 1 || slot > len(p.Config.Execution.DeveloperSlots) || p.Config.Execution.DeveloperSlots[slot-1].Routing == nil {
		return config.ResolvedEndpointPair{}, false, nil
	}
	pair, err := (config.Resolved{Config: p.Config}).ResolveDeveloperEndpoints(slot, p.developerName(), labels)
	if err != nil {
		return config.ResolvedEndpointPair{}, false, fmt.Errorf("resolve developer slot %d's endpoints: %w", slot, err)
	}
	return pair, pair.Explicit, nil
}

// withSlotPairs hands the store the endpoints of every developer slot, as the
// configuration resolves them now, on the context a run is taken up under. A
// run that keeps its slot's pair and finds that slot held by another run is
// then moved to a free slot and pinned to that slot's own endpoints — its
// explicit pair, or the developer's own endpoint where it configures none —
// rather than waiting for its own slot while the free one goes to fresh work
// (runstate.Store.takeUpSlot).
func (p Pipeline) withSlotPairs(ctx context.Context) context.Context {
	return runstate.WithSlotPairs(ctx, p.slotSnapshot)
}

// SlotPairsFor is the same resolver for whatever takes a run up again outside
// a pipeline — a decided repair, a continuation after a silent stream or at the
// checks, an integration resumption, the merge queue's catch-up, and the
// reconcile sweep's put-backs — each of which hands it to the store with the
// run it makes live (Store.ReserveLive), so a run keeping its slot's pair takes
// any free slot ahead of fresh work rather than wait for its own.
func SlotPairsFor(cfg config.Config) runstate.SlotPairs {
	return Pipeline{Config: cfg}.slotSnapshot
}

// withPairs is ctx carrying pairs where there are any, for the take-ups that
// hold a SlotPairs field rather than a pipeline.
func withPairs(ctx context.Context, pairs runstate.SlotPairs) context.Context {
	if pairs == nil {
		return ctx
	}
	return runstate.WithSlotPairs(ctx, pairs)
}

// slotSnapshot is the pair a run is pinned to in a developer slot it is moved
// to, resolved now for the run's labels: the slot's explicit pair, or the
// developer's own endpoint where the slot configures none.
func (p Pipeline) slotSnapshot(state runstate.State, slot int) (runstate.RoutingSnapshot, error) {
	pair, err := (config.Resolved{Config: p.Config}).ResolveDeveloperEndpoints(slot, p.developerName(), state.WorkItemLabels)
	if err != nil {
		return runstate.RoutingSnapshot{}, err
	}
	return runstate.RoutingSnapshotOf(pair, runstate.RoutingReconfigured, p.clock().Now()), nil
}

// dispatchBackend is the adapter and backend a dispatch into the slot the
// scheduler chose will first invoke: the slot's primary where it has a pair,
// and the configured developer's otherwise. It is what is asked whether it is
// installed and logged in before anything is claimed.
func (p Pipeline) dispatchBackend(ctx context.Context) (backend.Backend, domain.Backend, error) {
	pair, explicit, err := p.slotPair(developerSlotOf(ctx), nil)
	if err != nil {
		return nil, "", err
	}
	if !explicit {
		return p.Backend, p.developer().Backend, nil
	}
	named := pair.Primary.Endpoint.Provider
	adapter, ok := p.adapterFor(named)
	if !ok {
		return nil, named, fmt.Errorf("developer slot %d's primary endpoint runs on %s, which this harness cannot start", pair.Slot, named)
	}
	return adapter, named, nil
}

// adapterFor is the adapter a developer invocation on a backend is made
// through: the pipeline's own for the configured developer's backend, and the
// one built for any other.
func (p Pipeline) adapterFor(named domain.Backend) (backend.Backend, bool) {
	if named == p.developer().Backend && p.Backend != nil {
		return p.Backend, true
	}
	if p.RecordedBackends != nil {
		if adapter, ok := p.RecordedBackends(named); ok && adapter != nil {
			return adapter, true
		}
	}
	return nil, false
}

// requestedModel is the selector an invocation on an endpoint asks for: its
// pinned version where it has one, as endpoint resolution reads it.
func requestedModel(endpoint runstate.RoutedEndpoint) string {
	if version := strings.TrimSpace(endpoint.ModelVersion); version != "" {
		return version
	}
	return endpoint.Model
}

// describeEndpoint names an endpoint as a person reads it.
func describeEndpoint(endpoint runstate.RoutedEndpoint) string {
	return fmt.Sprintf("%s model %s on account %s", endpoint.Provider, requestedModel(endpoint), endpoint.AccountAlias)
}

// sameEndpoint reports two endpoints a native session could pass between: the
// same provider, account and model. Anything else starts a new session.
func sameEndpoint(a, b runstate.RoutedEndpoint) bool {
	return a.Provider == b.Provider && a.AccountAlias == b.AccountAlias && requestedModel(a) == requestedModel(b)
}

// claimDeveloperSlot records the slot a fresh run occupies: the one the
// scheduler pulled it into where that is still free, and otherwise the first
// free one in the order developerslot.Assign places a run whose record names
// none — a slot preferring one of its labels, then a slot preferring nothing,
// then any — so the number recorded is the one the status line would have read
// it into. A slot another run holding a slot now records is never taken from
// it; one recorded by a run holding none — paused, or released for want of a
// live worker — is free, and that run is taken up again in another free slot,
// switched to that slot's own endpoints where it keeps an endpoint pair
// (runstate's takeUpSlot, given the slots' endpoints by withSlotPairs).
func claimDeveloperSlot(ctx context.Context, store RoutingStore, held runstate.State, requested, capacity int, preferences []domain.DeveloperSlot, at time.Time) (runstate.State, int, error) {
	order := make([]int, 0, capacity)
	if requested >= 1 && requested <= capacity {
		order = append(order, requested)
	}
	order = append(order, slotClaimOrder(capacity, preferences, held.WorkItemLabels, requested)...)
	var occupied []string
	for _, number := range order {
		claimed, err := store.ClaimSlot(ctx, held, number, capacity, at)
		var taken runstate.SlotOccupiedError
		if errors.As(err, &taken) {
			occupied = append(occupied, taken.Error())
			continue
		}
		if err != nil {
			return held, 0, err
		}
		return claimed, number, nil
	}
	return held, 0, fmt.Errorf("no developer slot from 1 to %d is free to record this run in: %s", capacity, strings.Join(occupied, "; "))
}

// slotClaimOrder is the slots from 1 to capacity, other than skip, in the order
// developerslot.Assign fills them for a run carrying labels: the slots
// preferring one of its labels, then the slots preferring nothing, then the
// rest, each in configured order.
func slotClaimOrder(capacity int, preferences []domain.DeveloperSlot, labels []string, skip int) []int {
	preference := func(number int) domain.DeveloperSlot {
		if number <= len(preferences) {
			return preferences[number-1]
		}
		return domain.DeveloperSlot{}
	}
	var suited, plain, rest []int
	for number := 1; number <= capacity; number++ {
		if number == skip {
			continue
		}
		switch slot := preference(number); {
		case slot.Preferring() && slot.Prefers(labels):
			suited = append(suited, number)
		case !slot.Preferring():
			plain = append(plain, number)
		default:
			rest = append(rest, number)
		}
	}
	return append(append(suited, plain...), rest...)
}

// pinDeveloperRouting records the run's developer slot and, where that slot
// has an explicit pair, the pair itself, before the run claims anything. The
// run's backend, account, model and effort are then the primary's, and every
// later invocation reads them back off the record.
//
// Every developer run records the slot it occupies, whether or not any slot has
// a pair, because the slot's other settings — its sub-agents first
// (subagents.go) — are read off the record, and so are the health check's and
// the status line's slot numbers. A run the scheduler pulled into a slot takes
// that one where it is still free. A run started any other way — a re-run or a
// fresh run a development manager's decision started, or a run started by name
// — takes the first free slot in the order developerslot.Assign would have read
// it into; before it did, such a run recorded none and was shown in no slot at
// all while it held one. Where the slot the scheduler chose is no longer free
// and the run is recorded in another, its selection reason says so, so the
// status line, which reads the record, and the reason name the same slot.
//
// In a project with no pairs, a run that finds no number free to record — every
// number recorded by a run holding a slot, which only a run started beyond the
// capacity leaves — goes on unrecorded rather than fail, as it would have
// before every run recorded one: the reservation already decided it holds a
// slot, and the number is what it is called, not what it may do.
func (a *activeRun) pinDeveloperRouting(ctx context.Context) error {
	p := a.pipeline
	routed, requested := p.routesDeveloperSlots(), developerSlotOf(ctx)
	if a.state.HarnessAuthored() {
		return nil
	}
	store, ok := p.routingStore()
	if !ok {
		if !routed {
			return nil
		}
		return errors.New("developer slots are configured with endpoint pairs, and this run's state store cannot record a run's slot and pair, so the run was not started on a pair it could not keep to")
	}
	now := p.clock().Now()
	claimed, slot, err := claimDeveloperSlot(ctx, store, a.state, requested, p.Config.Execution.MaxConcurrentDevelopers, p.Config.Execution.DeveloperSlots, now)
	if err != nil {
		if !routed && requested == 0 {
			return nil
		}
		return fmt.Errorf("record the developer slot this run occupies: %w", err)
	}
	a.state.Routing = claimed.Routing
	if requested != 0 && slot != requested && a.state.Selection != nil {
		a.state.Selection.Reason += fmt.Sprintf(" Developer slot %d was held by another run when this run recorded its slot, so it runs in developer slot %d.", requested, slot)
		if err := p.Store.Save(a.state); err != nil {
			return fmt.Errorf("save the developer slot this run was recorded in: %w", err)
		}
	}
	pair, explicit, err := p.slotPair(slot, a.state.WorkItemLabels)
	if err != nil || !explicit {
		return err
	}
	snapshot := runstate.RoutingSnapshotOf(pair, runstate.RoutingClaimed, now)
	if err := a.updateRouting(ctx, func(routing *runstate.RunRouting) (bool, error) {
		return routing.RecordSnapshot(snapshot)
	}); err != nil {
		return fmt.Errorf("pin developer slot %d's endpoints to this run: %w", slot, err)
	}
	a.applyDeveloperEndpoint(runstate.EndpointPrimary, snapshot.Primary)
	if err := p.Store.Save(a.state); err != nil {
		return fmt.Errorf("save the endpoint developer slot %d starts this run on: %w", slot, err)
	}
	return nil
}

// adoptDeveloperRouting gives a run that holds no endpoint pair, in a project
// that now configures pairs, the slot it runs in and that slot's pair, at its
// next developer invocation — the repair or continuation after the project
// configured them. It is the design's migration of a run recorded before
// routing (runstate's MigrateRouting): the slot the record already names is
// kept; a run recording none takes the slot the scheduler pulled it into where
// that is free, and otherwise the lowest free one. The pair is the slot's as
// resolved now, recorded once with the migrated origin, and from then on the run
// reads it off its record exactly as a run started on a pair does, so a later
// reload, label change, or restart chooses nothing new.
//
// The round the developer is asked for decides the operation's allowance. A
// genuine new round — a repair this process began, or a decided repair not yet
// answered — is opened later as any operation is, with its own switch. Any
// other round was already under way before the pair was recorded, so it is
// recorded now as the run's unfinished operation with its history unknown and
// no switch, as the design requires of a migrated run; it still runs on the
// pair's primary. Nothing here touches the repair or review counters.
//
// A run whose slot has no pair, a project with none, a harness-authored run,
// and a store that cannot record routing all keep the run exactly as it was.
// So does a run that records no slot when none is free: it is not made a
// developer beyond capacity, and the next invocation asks again.
func (a *activeRun) adoptDeveloperRouting(ctx context.Context) error {
	p := a.pipeline
	if a.routedDeveloper() || a.state.HarnessAuthored() || !p.routesDeveloperSlots() {
		return nil
	}
	store, ok := p.routingStore()
	if !ok {
		return nil
	}
	now := p.clock().Now()
	capacity := p.Config.Execution.MaxConcurrentDevelopers
	if a.state.RecordedSlot() == 0 && developerSlotOf(ctx) != 0 {
		claimed, _, err := claimDeveloperSlot(ctx, store, a.state, developerSlotOf(ctx), capacity, p.Config.Execution.DeveloperSlots, now)
		if err == nil {
			a.state.Routing = claimed.Routing
		}
	}
	if slot := a.state.RecordedSlot(); slot != 0 {
		if _, explicit, err := p.slotPair(slot, a.state.WorkItemLabels); err != nil || !explicit {
			return err
		}
	}
	migrator, ok := p.Store.(RoutingMigrator)
	if !ok {
		return nil
	}
	errNoPair := errors.New("the slot has no endpoint pair")
	snapshotFor := func(slot int) (runstate.RoutingSnapshot, error) {
		pair, explicit, err := p.slotPair(slot, a.state.WorkItemLabels)
		if err != nil {
			return runstate.RoutingSnapshot{}, err
		}
		if !explicit {
			return runstate.RoutingSnapshot{}, errNoPair
		}
		return runstate.RoutingSnapshotOf(pair, runstate.RoutingMigrated, now), nil
	}
	var unfinished *runstate.OperationRequest
	if !a.genuineDeveloperRound() {
		request := a.developerRound()
		minted, err := runstate.NewRoutingID("op")
		if err != nil {
			return err
		}
		request.ID = minted
		unfinished = &request
	}
	migrated, err := migrator.MigrateRouting(ctx, a.state, capacity, snapshotFor, unfinished, now)
	var full runstate.CapacityError
	switch {
	case errors.Is(err, errNoPair), errors.As(err, &full):
		return nil
	case err != nil:
		return fmt.Errorf("give this run its developer slot's endpoint pair: %w", err)
	}
	// Only the routing is taken here, and the store has already written it. The
	// pair's endpoint is put on the run, and saved, by beginDeveloperOperation's
	// selectOperationEndpoint, which develop calls next, as for any routed run.
	a.state.Routing = migrated.Routing
	return nil
}

// genuineDeveloperRound reports a developer round nobody has yet been asked
// for: a repair this process began (repair), or a decided repair whose
// continuation returned a new failure and which no developer has answered yet.
// The first attempt at the item, a stalled round resumed, and anything the
// record cannot vouch for are not.
func (a *activeRun) genuineDeveloperRound() bool {
	repairs := a.state.RepairAttempts
	if repairs == 0 {
		return false
	}
	if a.repairBegunHere == repairs {
		return true
	}
	continuations := a.state.RepairContinuations
	if len(continuations) == 0 {
		return false
	}
	latest := continuations[len(continuations)-1]
	if latest.Stall || latest.CheckStage || latest.ByHarness {
		return false
	}
	return a.state.DeveloperSummary == nil || a.state.DeveloperSummary.Attempt < repairs
}

// routedDeveloper reports a run pinned to an explicit endpoint pair.
func (a *activeRun) routedDeveloper() bool {
	return a.state.Routing != nil && a.state.Routing.Developer != nil
}

// launchInterruptedIsResumable reports a run whose process stopped inside a
// developer launch on its slot's endpoint pair: still running at its developer
// phase with its change preserved, and an open developer operation holding an
// attempt with no confirmed ending, a switch whose destination has not ended,
// or a launch recovery is waiting on. A process killed between reserving an
// attempt and recording how it ended leaves exactly that, and nothing else on
// the run says it may be continued.
//
// Taking such a run up is safe because the developer invocation it resumes
// settles the operation's launch before anything else is launched
// (beginDeveloperOperation's reconcileDeveloperOperation): a provider that may
// still be running is waited for, one that stopped with no result is ended as
// interrupted, and a reserved attempt that never began is launched under its
// own identity. The operation, its switch, and every counter are read off the
// record, so a restart neither spends nor gives back anything.
func launchInterruptedIsResumable(state runstate.State) bool {
	if state.Status != runstate.StatusRunning || state.Phase != runstate.PhaseDeveloping {
		return false
	}
	if state.WorktreePath == "" || state.Branch == "" || state.BaseCommit == "" {
		return false
	}
	if state.Routing == nil || state.Routing.Developer == nil {
		return false
	}
	for _, operation := range state.Routing.Operations {
		if operation.Role != domain.RoleDeveloper || operation.Completed != nil {
			continue
		}
		if operation.Reconciling != nil {
			return true
		}
		if sw := operation.Switch; sw != nil && sw.Progress != runstate.TransitionOutcomeRecorded {
			return true
		}
		for _, attempt := range operation.Attempts {
			if attempt.Ended == nil || attempt.Ended.Termination != runstate.TerminationConfirmed {
				return true
			}
		}
	}
	return false
}

// updateRouting applies one routing change to the run's record and takes the
// routing it wrote, so the run's next whole-record save is not refused as
// stale. Only the routing is taken: everything else this process holds is
// ahead of what is stored.
func (a *activeRun) updateRouting(ctx context.Context, change func(*runstate.RunRouting) (bool, error)) error {
	store, ok := a.pipeline.routingStore()
	if !ok {
		return errors.New("this run's state store cannot record routing")
	}
	written, err := store.UpdateRouting(ctx, a.state, change)
	if err != nil {
		return err
	}
	a.state.Routing = written.Routing
	return nil
}

// adoptStoredRouting takes the routing the store holds now, after something
// that writes it on its own — a launch registering its process, recovery
// recording what it found — has written it.
func (a *activeRun) adoptStoredRouting() error {
	stored, err := a.pipeline.Store.Load(a.state.RunID)
	if err != nil {
		return fmt.Errorf("read back this run's routing: %w", err)
	}
	a.state.Routing = stored.Routing
	return nil
}

// applyDeveloperEndpoint makes an endpoint the one this run's developer
// invocations are made on, in the fields every invocation already reads.
func (a *activeRun) applyDeveloperEndpoint(choice runstate.EndpointChoice, endpoint runstate.RoutedEndpoint) {
	a.state.Backend = endpoint.Provider
	a.state.AccountAlias = endpoint.AccountAlias
	a.state.DeveloperModel = requestedModel(endpoint)
	a.state.DeveloperModelReason = fmt.Sprintf("the %s endpoint of developer slot %d", choice, a.state.RecordedSlot())
	// The slot's endpoint names the model, so a run that was settled to start
	// cheaper or stronger takes no part in that trial (cheaperfirst.go).
	if a.state.CheaperFirst != nil && a.state.CheaperFirst.Move == nil {
		a.state.CheaperFirst = nil
	}
	a.state.ProviderEffort = endpoint.Effort
	a.state.ProviderEffortDescription = a.pipeline.Config.DescribeInvocationEffort(config.AgentConfig{Backend: endpoint.Provider}, endpoint.Effort, "", false)
	a.state.EffortSettled = true
}

// selectedDeveloperEndpoint is the endpoint the run's open developer operation
// has selected, read off its pinned pair.
func (a *activeRun) selectedDeveloperEndpoint() runstate.RoutedEndpoint {
	snapshot := a.state.Routing.Developer
	if operation := a.openDeveloperOperation(); operation != nil && operation.Selected == runstate.EndpointAlternate && snapshot.Alternate != nil {
		return *snapshot.Alternate
	}
	return snapshot.Primary
}

// developerRoute is one logical operation a developer invocation is serving,
// and the attempt being made under it now.
type developerRoute struct {
	operation string
	// attempt is the latest attempt prepared under the operation, and launch
	// its launch between prepare and finish.
	attempt string
	launch  *runstate.AttemptLaunch
	// firstEvent is the first event sequence the attempt can have written.
	firstEvent uint64
	// relaunch marks the next attempt as a relaunch after something outside the
	// work stopped the last one.
	relaunch bool
}

// developerRound is the logical operation the run's developer is asked for
// now: the first attempt at the item, or the repair answering the recorded
// failure the repair counter names. Being found again by what it is for is
// what keeps a reissue, a wait, or a restart inside the same operation.
func (a *activeRun) developerRound() runstate.OperationRequest {
	repairs := a.state.RepairAttempts
	request := runstate.OperationRequest{Kind: runstate.OperationDevelop, Budget: runstate.OperationBudget{RepairAttempts: &repairs}}
	if repairs > 0 {
		request.Kind = runstate.OperationRepair
		request.Findings = fmt.Sprintf("repair-attempt-%d", repairs)
	}
	return request
}

func (a *activeRun) openDeveloperOperation() *runstate.RoutedOperation {
	if a.state.Routing == nil {
		return nil
	}
	for index := range a.state.Routing.Operations {
		operation := &a.state.Routing.Operations[index]
		if operation.Role == domain.RoleDeveloper && operation.Completed == nil {
			return operation
		}
	}
	return nil
}

func (a *activeRun) developerOperation(id string) (runstate.RoutedOperation, error) {
	operation, ok := a.state.Routing.Operation(id)
	if !ok {
		return runstate.RoutedOperation{}, fmt.Errorf("developer operation %s is not on this run's record", id)
	}
	return *operation, nil
}

// beginDeveloperOperation finds or opens the operation this developer
// invocation serves, settles anything an earlier process left running under
// it, and puts the operation's selected endpoint on the run. It answers nil
// for a run with no pair.
func (a *activeRun) beginDeveloperOperation(ctx context.Context) (*developerRoute, error) {
	if !a.routedDeveloper() {
		return nil, nil
	}
	if err := a.adoptStoredRouting(); err != nil {
		return nil, err
	}
	now := a.pipeline.clock().Now()
	want := a.developerRound()
	open := a.openDeveloperOperation()
	if open != nil && (open.Kind != want.Kind || open.Findings != want.Findings) {
		// A genuinely new operation: the one before it is over, once nothing
		// launched under it can still be running.
		superseded := open.ID
		if err := a.reconcileSupersededOperation(ctx, superseded, "developer"); err != nil {
			return nil, err
		}
		if err := a.updateRouting(ctx, func(routing *runstate.RunRouting) (bool, error) {
			return routing.CompleteOperation(superseded, fmt.Sprintf("superseded by the %s for %s", want.Kind, describeRound(want)), now)
		}); err != nil {
			return nil, fmt.Errorf("close developer operation %s: %w", superseded, err)
		}
		open = nil
	}
	var id string
	if open != nil {
		id = open.ID
	} else {
		minted, err := runstate.NewRoutingID("op")
		if err != nil {
			return nil, err
		}
		want.ID = minted
		if err := a.updateRouting(ctx, func(routing *runstate.RunRouting) (bool, error) {
			return routing.OpenOperation(want, now)
		}); err != nil {
			return nil, fmt.Errorf("open the developer operation for %s: %w", describeRound(want), err)
		}
		id = minted
	}
	if err := a.reconcileDeveloperOperation(ctx, id); err != nil {
		return nil, err
	}
	if err := a.selectOperationEndpoint(id); err != nil {
		return nil, err
	}
	return &developerRoute{operation: id}, nil
}

func describeRound(request runstate.OperationRequest) string {
	if request.Kind == runstate.OperationRepair && request.Budget.RepairAttempts != nil {
		return fmt.Sprintf("repair attempt %d", *request.Budget.RepairAttempts)
	}
	return "the first attempt at the work item"
}

// selectOperationEndpoint puts the operation's selected endpoint on the run,
// which is where a switch recorded before a process died is picked up from.
func (a *activeRun) selectOperationEndpoint(id string) error {
	operation, err := a.developerOperation(id)
	if err != nil {
		return err
	}
	endpoint := a.state.Routing.Developer.Primary
	if operation.Selected == runstate.EndpointAlternate && a.state.Routing.Developer.Alternate != nil {
		endpoint = *a.state.Routing.Developer.Alternate
	}
	before := a.state
	a.applyDeveloperEndpoint(operation.Selected, endpoint)
	if before.Backend == a.state.Backend && before.AccountAlias == a.state.AccountAlias && before.DeveloperModel == a.state.DeveloperModel &&
		before.ProviderEffort == a.state.ProviderEffort && before.DeveloperModelReason == a.state.DeveloperModelReason {
		return nil
	}
	a.state.UpdatedAt = a.pipeline.clock().Now()
	if err := a.pipeline.Store.Save(a.state); err != nil {
		return fmt.Errorf("save the endpoint developer operation %s is on: %w", id, err)
	}
	return nil
}

// reconcileDeveloperOperation settles what an earlier launch under the
// operation left: a reserved attempt that never began is launched again under
// its own identity, one that stopped without a recorded result is ended as
// interrupted, and one still running is ended (endUnsupervisedAttempt) and then
// settled as interrupted. Nothing is launched beside an attempt that may still
// be running; past the wait's bound the run stops with the reason, preserved,
// rather than guessing.
func (a *activeRun) reconcileDeveloperOperation(ctx context.Context, id string) error {
	return a.reconcileOperation(ctx, id, "developer")
}

// reconcileOperation is reconcileDeveloperOperation for an operation of either
// role; what names the role in the words it stops with.
func (a *activeRun) reconcileOperation(ctx context.Context, id, what string) error {
	return a.reconcileLaunch(ctx, id, what, false)
}

// reconcileSupersededOperation is reconcileOperation for the operation a new
// one replaces. Whatever it left running is an earlier round's, so a stop here
// is a round of which nothing ran.
func (a *activeRun) reconcileSupersededOperation(ctx context.Context, id, what string) error {
	return a.reconcileLaunch(ctx, id, what, true)
}

func (a *activeRun) reconcileLaunch(ctx context.Context, id, what string, superseded bool) error {
	store, ok := a.pipeline.routingStore()
	if !ok {
		return errors.New("this run's state store cannot reconcile a launch")
	}
	var waited time.Duration
	ended := false
	for {
		found, err := store.ReconcileLaunch(ctx, a.state.RunID, id, runstate.LaunchRecovery{})
		if adoptErr := a.adoptStoredRouting(); adoptErr != nil && err == nil {
			err = adoptErr
		}
		if err != nil {
			return fmt.Errorf("reconcile %s operation %s's last launch: %w", what, id, err)
		}
		if found.Verdict != runstate.LaunchRunning && found.Verdict != runstate.LaunchUncertain {
			return nil
		}
		if found.Verdict == runstate.LaunchRunning && !ended && a.pipeline.RunProcesses != nil {
			ended = true
			a.endUnsupervisedAttempt(ctx, what, found)
			continue
		}
		if waited >= reconcileWait {
			// The round this stop ends bought nothing where the attempt left running
			// was an earlier round's, so it is recorded as stopped by something outside
			// the work, and the settle gives back what the round was charged.
			reason := fmt.Sprintf("%s attempt %s of this run may still be running, so no other attempt is started beside it: %s; the run is preserved, and a continuation reconciles it again",
				what, found.Attempt, found.Reason)
			a.recordEnvironmentalRefusal(runstate.CauseEarlierAttemptRunning, reason, superseded)
			return stoppedBy(runstate.StopHarness, phaseError{status: runstate.StatusFailed, cause: errors.New(reason)})
		}
		if err := a.pipeline.sleep(ctx, reconcilePoll); err != nil {
			return err
		}
		waited += reconcilePoll
	}
}

// endUnsupervisedAttempt ends an attempt of this run that is still running
// when this process reconciles it, with everything it started.
//
// Such an attempt has nobody supervising it. A process reconciles only while it
// holds the run's lease, and the process that launched the attempt held that
// lease for as long as it was running the attempt and ends the attempt's
// process group before letting go of it. So an attempt still alive here was
// launched by a process that is gone or has let go of the run: killed while it
// hosted the run, typically, because each attempt leads a process group of its
// own that the kill of its host does not reach. Its output went to that process
// and is read by nobody now, and its result can never be collected, so waiting
// for it buys nothing and holds back the work the run is here to do.
//
// It is ended by the run's own process stopper (stopWhatItStarted), which finds
// it by the run's identifier and the file its launch was handed, and the attempt
// is then settled as interrupted. What it changed in the worktree, and its
// provider session, are kept.
func (a *activeRun) endUnsupervisedAttempt(ctx context.Context, what string, found runstate.LaunchReconciliation) {
	started := ""
	if execution := found.Execution; execution != nil {
		started = fmt.Sprintf(", pid %d started at %s", execution.PID, execution.StartedAt.Local().Format("15:04 MST on Jan 2"))
	}
	a.recordBackgroundWork(fmt.Sprintf("%s attempt %s of this run was still running%s, but the process that started it no longer holds the run, so nothing was reading what it did or would collect its result. The harness ended it and everything it started; what it changed in the worktree and its session are kept, and the run goes on from there.",
		what, found.Attempt, started))
	a.stopWhatItStarted(ctx)
}

// prepareDeveloperAttempt reserves the next attempt of the operation and takes
// its launch, so the provider it starts is written down before it can begin.
// It answers the prompt and session the attempt is made with: an attempt on
// another endpoint than the run's last one starts a new session, rebuilt from
// what the run has recorded, and is never handed the old one.
func (a *activeRun) prepareDeveloperAttempt(ctx context.Context, route *developerRoute, prompt, sessionID string) (string, string, error) {
	p := a.pipeline
	if err := a.adoptStoredRouting(); err != nil {
		return prompt, sessionID, err
	}
	operation, err := a.developerOperation(route.operation)
	if err != nil {
		return prompt, sessionID, err
	}
	// A switch planned on a source attempt nobody has yet confirmed stopped
	// waits for that before its destination can be prepared.
	if sw := operation.Switch; sw != nil && sw.Progress == runstate.TransitionPlanned {
		if err := a.reconcileDeveloperOperation(ctx, route.operation); err != nil {
			return prompt, sessionID, err
		}
	}
	if operation.Waiting != nil {
		if err := a.updateRouting(ctx, func(routing *runstate.RunRouting) (bool, error) {
			return routing.ClearWaiting(route.operation)
		}); err != nil {
			return prompt, sessionID, err
		}
	}
	snapshot := *a.state.Routing.Developer
	reserved := reservedAttempt(operation)
	if reserved == nil && operation.Selected == runstate.EndpointPrimary && operation.Switch == nil {
		// The primary already known to be limited is skipped before anything is
		// launched on it, and no attempt is recorded for it.
		if limit, known := a.knownLimited(snapshot.Primary); known {
			evidence := fmt.Sprintf("%s was already known to have reached its usage limit: %s", describeEndpoint(snapshot.Primary), limit.Says)
			if _, err := a.switchDeveloperEndpoint(ctx, route, runstate.SwitchPrimaryLimited, "", evidence); err != nil {
				return prompt, sessionID, err
			}
		}
	}
	operation, err = a.developerOperation(route.operation)
	if err != nil {
		return prompt, sessionID, err
	}
	var attemptID string
	if reserved = reservedAttempt(operation); reserved != nil {
		// A reserved attempt that never began is launched again under its own
		// identity, with the session it was reserved with.
		attemptID = reserved.ID
		sessionID = ""
		if reserved.Mode == runstate.SessionNativeResume && reserved.Session != nil {
			sessionID = reserved.Session.SessionID
		} else if reserved.Mode == runstate.SessionReconstruction {
			prompt = a.reconstructedPrompt(prompt, a.lastLaunchedEndpoint(), reserved.Endpoint)
		}
	} else {
		endpoint := snapshot.Primary
		if operation.Selected == runstate.EndpointAlternate && snapshot.Alternate != nil {
			endpoint = *snapshot.Alternate
		}
		request := runstate.AttemptRequest{Mode: runstate.SessionFresh, Transient: route.relaunch}
		last := a.lastLaunchedEndpoint()
		switch {
		case last != nil && sameEndpoint(*last, endpoint) && sessionID != "":
			request.Mode = runstate.SessionNativeResume
			request.Session = &runstate.SessionEvidence{
				SessionID: sessionID, Provider: endpoint.Provider, AccountAlias: endpoint.AccountAlias, Model: endpoint.Model, Compatible: true,
				Reason: "the run's last attempt opened it on this same provider, account and model",
			}
		case last != nil && !sameEndpoint(*last, endpoint), last == nil && sessionID != "":
			// The session belongs to another endpoint, or to no attempt this run
			// recorded, so it is not offered to this one.
			request.Mode = runstate.SessionReconstruction
			sessionID = ""
			a.state.RecordWritingSession(a.state.ProviderSessionID, a.pipeline.clock().Now())
			a.state.ProviderSessionID = ""
			a.outcome.ProviderSessionID = ""
			prompt = a.reconstructedPrompt(prompt, last, endpoint)
		}
		request.Inputs = fmt.Sprintf("run %s branch %s from %s, %s", a.state.RunID, a.state.Branch, a.state.BaseCommit, describeRound(a.developerRound()))
		if sw := operation.Switch; sw != nil && sw.Progress == runstate.TransitionSourceReconciled {
			request.ID, request.Predecessor = sw.DestinationAttempt, sw.SourceAttempt
		} else {
			minted, err := runstate.NewRoutingID("att")
			if err != nil {
				return prompt, sessionID, err
			}
			request.ID = minted
			if count := len(operation.Attempts); count > 0 {
				request.Predecessor = operation.Attempts[count-1].ID
			}
		}
		now := p.clock().Now()
		if err := a.updateRouting(ctx, func(routing *runstate.RunRouting) (bool, error) {
			return routing.PrepareAttempt(route.operation, request, now)
		}); err != nil {
			return prompt, sessionID, fmt.Errorf("reserve the next developer attempt of operation %s: %w", route.operation, err)
		}
		attemptID = request.ID
	}
	store, _ := p.routingStore()
	// The launch writes the attempt's process down and later how it ended, and
	// both have to be written even when the run's context is cancelled under
	// it — a redeploy drain cancels a run mid-attempt and still commits what
	// the attempt left.
	launch, err := store.BeginLaunch(context.WithoutCancel(ctx), a.state.RunID, route.operation, attemptID)
	if err != nil {
		return prompt, sessionID, fmt.Errorf("begin the launch of developer attempt %s: %w", attemptID, err)
	}
	route.attempt, route.launch, route.relaunch = attemptID, launch, false
	route.firstEvent = a.state.LastSequence + 1
	gate := launch.Gate()
	register := gate.Register
	gate.Register = func(process execution.StartedProcess) error {
		if err := register(process); err != nil {
			return err
		}
		// The launch wrote the run's routing itself; every save after this one
		// has to carry what it wrote.
		return a.adoptStoredRouting()
	}
	a.launchGate = gate
	return prompt, sessionID, nil
}

// reservedAttempt is an attempt of the operation reserved and never begun.
func reservedAttempt(operation runstate.RoutedOperation) *runstate.InvocationAttempt {
	for index := range operation.Attempts {
		attempt := operation.Attempts[index]
		if attempt.State == runstate.AttemptPrepared && attempt.Execution == nil {
			return &attempt
		}
	}
	return nil
}

// lastLaunchedEndpoint is the endpoint the run's latest developer attempt that
// began work ran on, whatever operation it served, and nil before any did. The
// developer session the run carries belongs to it, because every change of
// endpoint clears the session.
func (a *activeRun) lastLaunchedEndpoint() *runstate.RoutedEndpoint {
	var latest *runstate.InvocationAttempt
	for _, operation := range a.state.Routing.Operations {
		if operation.Role != domain.RoleDeveloper {
			continue
		}
		for index := range operation.Attempts {
			attempt := &operation.Attempts[index]
			if attempt.LaunchedAt == nil {
				continue
			}
			if latest == nil || attempt.LaunchedAt.After(*latest.LaunchedAt) {
				latest = attempt
			}
		}
	}
	if latest == nil {
		return nil
	}
	endpoint := latest.Endpoint
	return &endpoint
}

// finishDeveloperAttempt records how the attempt ended, with whether its
// process tree is confirmed stopped, and the usage it reported. One whose stop
// cannot be confirmed is waited on before anything else is launched.
func (a *activeRun) finishDeveloperAttempt(ctx context.Context, route *developerRoute, result backend.RunResult, err error) error {
	a.launchGate = nil
	launch := route.launch
	route.launch = nil
	if launch == nil {
		return nil
	}
	// Written whether or not the run's context was cancelled: see the launch.
	ctx = context.WithoutCancel(ctx)
	classification, said := classifyDeveloperAttempt(result, err)
	termination, finishErr := launch.Finish(runstate.AttemptEnding{Classification: classification, Result: said, At: a.pipeline.clock().Now()})
	if adoptErr := a.adoptStoredRouting(); finishErr == nil {
		finishErr = adoptErr
	}
	if finishErr != nil {
		return fmt.Errorf("record how developer attempt %s ended: %w", route.attempt, finishErr)
	}
	if result.LastEvent >= route.firstEvent {
		if attempt, ok := a.attemptRecord(route.operation, route.attempt); ok && attempt.Ended != nil {
			usage := fmt.Sprintf("events/%s/%d-%d", a.state.RunID, route.firstEvent, result.LastEvent)
			if err := a.updateRouting(ctx, func(routing *runstate.RunRouting) (bool, error) {
				_, changed, err := routing.AcceptResult(runstate.AttemptResult{Operation: route.operation, Attempt: route.attempt, Ending: *attempt.Ended, Usage: usage})
				return changed, err
			}); err != nil {
				return fmt.Errorf("record the usage developer attempt %s reported: %w", route.attempt, err)
			}
		}
	}
	if termination == runstate.TerminationUncertain {
		return a.reconcileDeveloperOperation(ctx, route.operation)
	}
	return nil
}

func (a *activeRun) attemptRecord(operationID, attemptID string) (runstate.InvocationAttempt, bool) {
	operation, ok := a.state.Routing.Operation(operationID)
	if !ok {
		return runstate.InvocationAttempt{}, false
	}
	for _, attempt := range operation.Attempts {
		if attempt.ID == attemptID {
			return attempt, true
		}
	}
	return runstate.InvocationAttempt{}, false
}

// classifyDeveloperAttempt names how an attempt ended, in the order the
// developer loop answers the same evidence. Only the provider's own usage-limit
// classification is runstate.UsageLimitClassification: a login or reachability
// refusal, an overload, a dropped connection, the harness's own stop, and every
// other failure are named for what they are and permit no switch.
func classifyDeveloperAttempt(result backend.RunResult, err error) (string, string) {
	if stop, ended := result.Process.EndingStop(); ended {
		return "harness_stopped", stop.Describe()
	}
	if outage, away := providerAway(result, err); away {
		return "provider_unavailable", outage.Detail
	}
	if limit, limited := refusedForUsageLimit(result, err); limited {
		said := "the provider refused the attempt for its usage limit"
		if limit.Kind != "" {
			said += " (" + limit.Kind + ")"
		}
		return runstate.UsageLimitClassification, said
	}
	if overload, overloaded := refusedForServerOverload(result, err); overloaded {
		return "server_overload", overload.Detail
	}
	if failure, died := diedTransiently(result.TransientFailure, result.Process.Status, result.IsError, err); died {
		return "transient_failure", failure.Detail
	}
	if reason, stopped := providerStopReason(result.Process.Status); stopped {
		return "harness_stopped", reason
	}
	switch {
	case err != nil:
		return "failed", err.Error()
	case result.IsError:
		return "provider_error", result.DescribeFailure()
	}
	return "served", ""
}

// knownLimited asks whether an endpoint is already known to have reached its
// usage limit. A record nothing can read establishes nothing, so the endpoint
// is tried rather than skipped.
func (a *activeRun) knownLimited(endpoint runstate.RoutedEndpoint) (KnownLimit, bool) {
	return a.pipeline.knownLimit(endpoint)
}

// endpointProblem says why an endpoint cannot serve a developer invocation
// now, and nothing where it can: a provider no longer allowed to serve the
// developer, an account the configuration no longer declares, an adapter this
// harness cannot start, a provider not installed or not logged in, or a usage
// limit already known to stand. It is asked of an alternate before a switch
// commits to it, so a configured alternate is never taken as a promise.
func (a *activeRun) endpointProblem(ctx context.Context, endpoint runstate.RoutedEndpoint) string {
	return a.endpointProblemFor(ctx, endpoint, domain.RoleDeveloper)
}

// switchDeveloperEndpoint makes the operation's one switch from its primary to
// its alternate, and reports whether it did. Where it cannot — fallback is off,
// the operation's switch is spent or it is already on its alternate, or the
// alternate cannot serve — the operation is left where it is, recorded as
// waiting on its selected endpoint with the reason, and the caller waits the
// limit out as a run with no pair does.
func (a *activeRun) switchDeveloperEndpoint(ctx context.Context, route *developerRoute, trigger runstate.SwitchTrigger, source, evidence string) (bool, error) {
	p := a.pipeline
	operation, err := a.developerOperation(route.operation)
	if err != nil {
		return false, err
	}
	snapshot := *a.state.Routing.Developer
	now := p.clock().Now()
	selected := snapshot.Primary
	if operation.Selected == runstate.EndpointAlternate && snapshot.Alternate != nil {
		selected = *snapshot.Alternate
	}
	var why string
	switch {
	case snapshot.Alternate == nil || !snapshot.FallbackEnabled:
		why = fmt.Sprintf("developer slot %d's pair has fallback switched off", snapshot.Slot)
	case operation.Selected != runstate.EndpointPrimary:
		why = "this operation has already moved to its alternate, and it does not move back"
	case operation.SwitchAllowance < 1:
		why = "this operation's one switch is spent, or its history before routing was recorded is unknown"
	default:
		if problem := a.endpointProblem(ctx, *snapshot.Alternate); problem != "" {
			why = fmt.Sprintf("the alternate, %s, cannot serve it: %s", describeEndpoint(*snapshot.Alternate), problem)
		}
	}
	if why != "" {
		if trigger == runstate.SwitchPrimaryLimited {
			// Nothing has refused this operation yet: the primary is tried, and
			// a refusal is waited out where it is met.
			return false, nil
		}
		reason := fmt.Sprintf("%s reached its usage limit and %s", describeEndpoint(selected), why)
		if err := a.updateRouting(ctx, func(routing *runstate.RunRouting) (bool, error) {
			return routing.SetWaiting(route.operation, runstate.OperationWait{Reason: reason, Endpoint: operation.Selected, Since: now})
		}); err != nil {
			return false, fmt.Errorf("record why developer operation %s waits: %w", route.operation, err)
		}
		return false, nil
	}
	switchID, err := runstate.NewRoutingID("sw")
	if err != nil {
		return false, err
	}
	destination, err := runstate.NewRoutingID("att")
	if err != nil {
		return false, err
	}
	request := runstate.SwitchRequest{
		ID: switchID, SourceAttempt: source, Trigger: trigger, Evidence: evidence, ConfigRevision: snapshot.ConfigRevision,
		ContextReferences:  []string{"run " + a.state.RunID, "branch " + a.state.Branch, describeRound(a.developerRound())},
		DestinationAttempt: destination,
	}
	if err := a.updateRouting(ctx, func(routing *runstate.RunRouting) (bool, error) {
		return routing.PlanSwitch(route.operation, request, now)
	}); err != nil {
		return false, fmt.Errorf("switch developer operation %s to its alternate: %w", route.operation, err)
	}
	if trigger == runstate.SwitchUsageLimit {
		// The source attempt's stop was confirmed as it was recorded, or the
		// switch waits for recovery to confirm it before its destination.
		if err := a.updateRouting(ctx, func(routing *runstate.RunRouting) (bool, error) {
			changed, err := routing.ReconcileSource(route.operation, switchID, now)
			if errors.Is(err, runstate.ErrRoutingConflict) {
				return false, nil
			}
			return changed, err
		}); err != nil {
			return false, err
		}
	}
	a.applyDeveloperEndpoint(runstate.EndpointAlternate, *snapshot.Alternate)
	// The session belongs to the endpoint that opened it; the alternate's
	// first attempt starts its own.
	a.state.RecordWritingSession(a.state.ProviderSessionID, a.pipeline.clock().Now())
	a.state.ProviderSessionID = ""
	a.outcome.ProviderSessionID = ""
	a.state.UpdatedAt = now
	if err := p.Store.Save(a.state); err != nil {
		return false, fmt.Errorf("save the switch of developer operation %s to its alternate: %w", route.operation, err)
	}
	return true, nil
}

// completeDeveloperOperation ends the operation once its developer has
// answered it.
func (a *activeRun) completeDeveloperOperation(ctx context.Context, route *developerRoute, outcome string) error {
	if route == nil {
		return nil
	}
	now := a.pipeline.clock().Now()
	if err := a.updateRouting(ctx, func(routing *runstate.RunRouting) (bool, error) {
		return routing.CompleteOperation(route.operation, outcome, now)
	}); err != nil {
		return fmt.Errorf("close developer operation %s: %w", route.operation, err)
	}
	return nil
}

// reconstructedPromptHeading opens what an attempt on a new endpoint is told
// about the run it is joining.
const reconstructedPromptHeading = "# A new session on another endpoint"

// reconstructedPrompt is the prompt an attempt on another endpoint than the
// run's last one is given. Its session is new, so it is told what the run
// recorded rather than handed a session from another provider, account, or
// model: the run and its branch, what the change touched and the developer's
// own summary of it, and the work item's context where the prompt does not
// already carry it. The failure a repair answers is in the prompt itself.
func (a *activeRun) reconstructedPrompt(prompt string, from *runstate.RoutedEndpoint, to runstate.RoutedEndpoint) string {
	if strings.Contains(prompt, reconstructedPromptHeading) {
		return prompt
	}
	var built strings.Builder
	built.WriteString(prompt)
	built.WriteString("\n\n" + reconstructedPromptHeading + "\n\n")
	earlier := "on an endpoint this run did not record"
	if from != nil {
		earlier = "on " + describeEndpoint(*from)
	}
	fmt.Fprintf(&built, "This session is new. This run's earlier developer attempts ran %s, and this one runs on %s, so nothing they did is in your context and their session is not resumed here. The change in your worktree is this run's earlier work, committed on its branch as they left it: read it, continue it, and do not start over.\n\n", earlier, describeEndpoint(to))
	fmt.Fprintf(&built, "Run: %s\nBranch: %s\nBase commit: %s\nTarget branch: %s\n", a.state.RunID, a.state.Branch, a.state.BaseCommit, a.state.TargetBranch)
	if a.state.Changes != nil && strings.TrimSpace(a.state.Changes.Files) != "" {
		built.WriteString("\nFiles the change touched when the run last recorded it:\n\n```\n")
		built.WriteString(strings.TrimSpace(a.state.Changes.Files))
		built.WriteString("\n```\n")
	}
	if a.state.DeveloperSummary != nil && strings.TrimSpace(a.state.DeveloperSummary.Text) != "" {
		built.WriteString("\nThe earlier developer's own summary of the change:\n\n")
		built.WriteString(strings.TrimSpace(a.state.DeveloperSummary.Text))
		built.WriteString("\n")
	}
	if bundle := strings.TrimSpace(a.context); bundle != "" && !strings.Contains(prompt, bundle) {
		built.WriteString("\n")
		built.WriteString(personaSection(a.pipeline.developer().Persona.Text))
		built.WriteString(a.itemForDeveloper())
	}
	return built.String()
}

// recordSlotMove writes into the run's event log a move to another developer
// slot the run store made when the run was taken up again (runstate's
// takeUpSlot) — which slot it left, which it is in, when, and why — once per
// move, so the run's history says it as well as its record and the status
// line. A line that cannot be written costs the history the sentence and
// nothing else, and the next process to take the run up tries again.
func (a *activeRun) recordSlotMove() {
	if !a.state.SlotMoveUnrecorded() {
		return
	}
	event, err := execution.NewEvent(a.state.RunID, a.state.LastSequence+1, a.pipeline.clock().Now(), execution.EventProcessOutput, "harness", map[string]any{
		"role": domain.RoleDeveloper, "text": "This run was taken up again in another developer slot: " + a.state.SlotMoveSays() + ".",
	})
	if err != nil {
		return
	}
	recorded := a.state.Routing.Slot.RecordedAt
	a.state.SlotMoveRecorded = &recorded
	if err := a.sink(event); err != nil {
		a.state.SlotMoveRecorded = nil
	}
}
