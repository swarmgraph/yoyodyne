package health

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/launchd"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runinspect"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The sources an observation reads, by the names it reports them under.
const (
	SourceRuns        = "runs in flight"
	SourceKept        = "finished runs whose checkout was kept"
	SourceHeld        = "work held after a stoppage"
	SourceFactory     = "factory problems"
	SourceServices    = "the supervisor's record of the services"
	SourceEnvironment = "what each running copy recorded as it started"
	SourcePasses      = "pass records"
	SourceSlots       = "what holds each developer slot"
	SourceEmptySlots  = "why a developer slot stands empty"
	SourceMergeQueues = "the merge queues' records"
	SourceBuildMoves  = "the watch log's moves onto new builds today"
	SourceUnended     = "decisions recorded and not carried out"
	SourceRoles       = "whether each management role is unavailable"
)

// launchesRoles is the parts that launch a provider's command: the scheduler,
// which runs developers and scheduled passes, and the Slack sink, which holds
// the Lead Product Manager's conversation. The others launch none, so a
// provider command missing from their search path is nothing they need.
var launchesRoles = map[string]bool{string(config.ServiceScheduler): true, string(config.ServiceSlack): true}

// Keeper is where observations are kept for following. It is satisfied by
// *runstate.HealthObservationStore.
type Keeper interface {
	Save(id string, observedAt time.Time, observation []byte) error
	Load(id string) (runstate.HealthObservationRecord, error)
}

// Caller is who an observation is taken for: the role, and the program manager
// instance where it is one. It decides only what "since your last pass" means
// for the maintenance failures; every classification is the same for every
// caller.
type Caller struct {
	Role  domain.AgentRole
	Agent string
}

// Observer takes observations of one product.
type Observer struct {
	Product domain.ProductID
	// Sources is the shared read model's sources. Runs, ConfigReaders, and
	// Passes are read directly; the rest through the standing reading.
	Sources readmodel.Sources
	// Standing is the shared read model's standing reading; nil reads
	// readmodel.ReadStanding over Sources.
	Standing func(context.Context) readmodel.Standing
	// ProviderCommands is every provider command the configured agents launch,
	// as the configuration resolves each.
	ProviderCommands []string
	// InstallFolders are the usual install folders the harness looks in for a
	// provider command it does not find on the search path, and FolderCommands
	// the commands it does that for: those nothing configured a path for. A
	// command found there is one the part will start, so it is not missing.
	InstallFolders []string
	FolderCommands map[string]bool
	// ServicesEnabled is whether the configuration enables any of the
	// product's services, so a supervisor is meant to be running them; and
	// SetupCommand is the command that installs the launch agent for this
	// checkout. Nothing starting the supervisor at login is a condition only
	// where ServicesEnabled is set.
	ServicesEnabled bool
	SetupCommand    string
	Keeper          Keeper
	RedactValues    []string
	Now             func() time.Time
	// Stat and Executable are seams over the file system, for a test that
	// arranges a missing file without touching the machine's.
	Stat func(string) (fs.FileInfo, error)
}

func (o Observer) now() time.Time {
	if o.Now == nil {
		return time.Now().UTC()
	}
	return o.Now().UTC()
}

func (o Observer) stat(path string) (fs.FileInfo, error) {
	if o.Stat == nil {
		return os.Stat(path)
	}
	return o.Stat(path)
}

func (o Observer) standing(ctx context.Context) readmodel.Standing {
	if o.Standing != nil {
		return o.Standing(ctx)
	}
	return readmodel.ReadStanding(ctx, o.Sources)
}

// kept is what is kept for following: the observation as first rendered, and
// every condition it found up to MaxKept.
type kept struct {
	Observation Observation `json:"observation"`
	All         []Anomaly   `json:"all"`
}

// reading is one observation as it is assembled.
type reading struct {
	now        time.Time
	product    domain.ProductID
	restricted map[string]bool
	sources    []Source
	failures   []string
	found      []Anomaly
	services   []Service
	slots      []runstate.SlotHolder
	atLogin    *LoginStart
}

func (r *reading) source(name, problem string) {
	r.sources = append(r.sources, Source{Name: name, Complete: problem == "", Problem: problem})
	if problem != "" {
		r.failures = append(r.failures, name+": "+problem)
	}
}

func (r *reading) add(anomaly Anomaly) {
	anomaly.Identity.Product = r.product
	anomaly.Actionable = anomaly.Classification.Actionable()
	r.found = append(r.found, anomaly)
}

// keeps is whether a run's condition is inside the observation's restriction.
func (r *reading) keeps(run string) bool {
	return len(r.restricted) == 0 || r.restricted[run]
}

// Observe takes one observation. It never fails: what could not be read is a
// source not read whole, and a read failure said, rather than a missing answer.
func (o Observer) Observe(ctx context.Context, caller Caller, runs []string) Observation {
	now := o.now()
	r := &reading{now: now, product: o.Product}
	if len(runs) > 0 {
		r.restricted = make(map[string]bool, len(runs))
		for _, run := range runs {
			r.restricted[run] = true
		}
	}
	o.readRuns(ctx, r)
	o.readKeptCheckouts(r)
	o.readUnendedDecisions(r)
	standing := o.standing(ctx)
	o.readHeld(r, standing)
	r.source(SourceSlots, standing.SlotHoldersProblem)
	r.slots = standing.SlotHolders
	o.readFactory(r, standing)
	o.readEmptySlots(r, standing)
	o.readServices(ctx, r, standing)
	queues, leftOut := o.readMergeQueues(r, standing)
	moves := o.readBuildMoves(r)
	unbuilt := readKeptLanding(r, standing)
	roles := o.readRoles(r, standing)
	passes := o.readPasses(r)
	maintenance, since := o.readMaintenance(r, caller, passes)
	readFailedRequests(r, passes)

	all := order(dedupe(r.found))
	history(all, passes, now)
	observation := Observation{
		ID: newID(now), Product: o.Product, ObservedAt: now,
		Sources: r.sources, Failures: r.failures, Services: r.services, Slots: r.slots,
		Maintenance: maintenance, MaintenanceSince: since,
		MergeQueues: queues, QueueEntriesLeftOut: leftOut,
		BuildMoves: moves, KeptLanding: unbuilt, Roles: roles, AtLogin: r.atLogin,
	}
	if len(runs) > 0 {
		observation.RestrictedTo = append([]string(nil), runs...)
	}
	observation.Complete = len(r.failures) == 0
	observation.Totals = totals(all, len(r.services))
	observation.Says = verdict(observation)
	redactor := execution.NewRedactor(o.RedactValues...)
	redact(&observation, all, redactor.Redact)

	keep := all
	if len(keep) > MaxKept {
		observation.Unkept = len(keep) - MaxKept
		keep = keep[:MaxKept]
	}
	observation.Anomalies, observation.Omitted, observation.Cursor = page(keep, 0)
	if o.Keeper == nil {
		observation.KeepProblem = "nothing is wired to keep observations, so what this one leaves out cannot be followed"
	} else if encoded, err := json.Marshal(kept{Observation: observation, All: keep}); err != nil {
		observation.KeepProblem = fmt.Sprintf("the observation could not be encoded to be kept: %v", err)
	} else if err := o.Keeper.Save(observation.ID, now, encoded); err != nil {
		observation.KeepProblem = redactor.Redact(fmt.Sprintf("the observation could not be kept, so what it leaves out cannot be followed: %v", err))
	}
	return observation
}

// Follow is the next part of what an observation left out. It is refused for
// an observation older than MaxAge, so the caller observes again.
func (o Observer) Follow(id, cursor string) (Part, error) {
	offset, err := parseCursor(cursor)
	if err != nil {
		return Part{}, err
	}
	if o.Keeper == nil {
		return Part{}, errors.New("nothing is wired to keep observations, so none can be followed")
	}
	record, err := o.Keeper.Load(id)
	if err != nil {
		return Part{}, err
	}
	if age := o.now().Sub(record.ObservedAt); age > MaxAge {
		return Part{}, fmt.Errorf("observation %s was taken at %s, %s ago, and an observation older than %s is not followed: observe again",
			id, record.ObservedAt.Local().Format("2006-01-02 15:04 MST"), age.Round(time.Second), MaxAge)
	}
	var stored kept
	if err := json.Unmarshal(record.Observation, &stored); err != nil {
		return Part{}, fmt.Errorf("observation %s could not be read: %v", id, err)
	}
	if offset >= len(stored.All) {
		return Part{}, fmt.Errorf("observation %s kept %d conditions, so cursor %s is past its end", id, len(stored.All), cursor)
	}
	part := Part{Observation: id, ObservedAt: stored.Observation.ObservedAt, Complete: stored.Observation.Complete, Totals: stored.Observation.Totals, From: offset}
	part.Anomalies, part.Omitted, part.Cursor = page(stored.All, offset)
	return part, nil
}

// page is the conditions from offset that one part carries, the identities of
// those after them, and the cursor for the next part.
func page(all []Anomaly, offset int) ([]Anomaly, []string, string) {
	end := min(offset+MaxRendered, len(all))
	shown := append([]Anomaly{}, all[offset:end]...)
	if end == len(all) {
		return shown, nil, ""
	}
	omitted := make([]string, 0, len(all)-end)
	for _, anomaly := range all[end:] {
		omitted = append(omitted, anomaly.Key)
	}
	return shown, omitted, cursorOf(end)
}

func newID(now time.Time) string {
	var random [4]byte
	_, _ = rand.Read(random[:])
	return "health-" + now.UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(random[:])
}

func (o Observer) readRuns(ctx context.Context, r *reading) {
	if o.Sources.Runs == nil {
		r.source(SourceRuns, "nothing was wired to read the runs in flight")
		return
	}
	states, err := o.Sources.Runs.Incomplete()
	if err != nil {
		r.source(SourceRuns, fmt.Sprintf("the runs in flight could not be read: %v", err))
		return
	}
	presence, asked := o.Sources.Runs.(readmodel.RunPresence)
	// What ends a run with no process behind it turns on whether its item's
	// status lets the run be taken up, so the remedy is told that status, as
	// status's is (runstate.DeadRunRemedyFor).
	statusOf := o.Sources.ItemStatuses(ctx)
	remedy := func(state runstate.State) string {
		return runstate.DeadRunRemedyFor(state, readmodel.DefaultDeadClaimThreshold, statusOf(state.WorkItemID))
	}
	var problems []string
	if !asked {
		problems = append(problems, "the run store cannot be asked whether a process is behind a run, so no run's worker could be established")
	}
	for _, state := range states {
		if !state.Status.InFlight() || !r.keeps(state.RunID) {
			continue
		}
		base := Anomaly{Identity: Identity{Run: state.RunID}, WorkItem: state.WorkItemID, Title: state.WorkItemTitle}
		// What the development manager's run.recover requests left on the run
		// comes first: it is her account of the run, and it is what says what
		// anything else about it means.
		if pending := state.PendingRecoveryRequests(); len(pending) > 0 {
			last := pending[len(pending)-1]
			anomaly := base
			anomaly.Classification, anomaly.Identity.Condition = ClassRecoveryUnknown, "recovery-unknown"
			anomaly.Says = fmt.Sprintf("run.recover request %s (%s) on run %s of %s was written and its writer could not read it back", last.ID, last.Action, state.RunID, state.WorkItemID)
			anomaly.Owner = ownership.MoverDevelopmentManager
			anomaly.Needs = "nothing is decided on this run until a run.recover request for it — a repeat of the same one is the plainest — has the harness read the write back under the run's lease and say what it holds"
			r.add(anomaly)
			continue
		}
		if hold := state.RecoveryHold; hold != nil {
			anomaly := base
			anomaly.Classification, anomaly.Identity.Condition = ClassRecoveryHold, "recovery-hold"
			anomaly.Says = fmt.Sprintf("run %s of %s is %s at %s and carries an unresolved hold recorded at %s", state.RunID, state.WorkItemID, state.Status, state.Phase, hold.At.Local().Format("2006-01-02 15:04 MST"))
			anomaly.Owner = ownership.MoverOf(hold.Owner)
			anomaly.Needs = fmt.Sprintf("%s; looked at again %s", hold.NextAction, hold.FollowUp)
			r.add(anomaly)
			continue
		}
		if wait := runinspect.WaitOf(state); wait != nil {
			anomaly := base
			anomaly.Classification, anomaly.Identity.Condition = ClassWait, "wait"
			if state.DependencyPause != nil {
				anomaly.Classification, anomaly.Identity.Condition = ClassDependencyWait, "dependency-wait"
			}
			anomaly.Says = fmt.Sprintf("run %s of %s is parked on %s", state.RunID, state.WorkItemID, wait.Kind)
			anomaly.Owner = ownership.MoverHarness
			anomaly.Needs = "released by " + wait.Release + "; " + remedy(state)
			r.add(anomaly)
			continue
		}
		if release := state.SlotRelease; state.SlotReleased() {
			anomaly := base
			anomaly.Classification, anomaly.Identity.Condition = ClassSlotReleased, "slot-released"
			anomaly.Says = fmt.Sprintf("run %s of %s is %s at %s with no live worker. %s", state.RunID, state.WorkItemID, state.Status, state.Phase, release.Says)
			anomaly.Owner = ownership.MoverDevelopmentManager
			anomaly.Needs = remedy(state)
			r.add(anomaly)
			continue
		}
		if !asked {
			anomaly := base
			anomaly.Classification, anomaly.Identity.Condition = ClassWorkerUncertain, "process-unknown"
			anomaly.Says = fmt.Sprintf("whether a process is behind run %s of %s could not be asked", state.RunID, state.WorkItemID)
			anomaly.Owner, anomaly.Needs = ownership.MoverDevelopmentManager, "run.inspect shows the run whole; nothing is decided on it until its worker is established"
			r.add(anomaly)
			continue
		}
		found, err := presence.Presence(state, readmodel.DefaultDeadClaimThreshold, r.now)
		switch {
		case err != nil:
			problems = append(problems, fmt.Sprintf("whether a process is behind run %s could not be read: %v", state.RunID, err))
			anomaly := base
			anomaly.Classification, anomaly.Identity.Condition = ClassWorkerUncertain, "process-unknown"
			anomaly.Says = fmt.Sprintf("whether a process is behind run %s of %s could not be read: %v", state.RunID, state.WorkItemID, err)
			anomaly.Owner, anomaly.Needs = ownership.MoverDevelopmentManager, "run.inspect shows the run whole; nothing is decided on it until its worker is established"
			r.add(anomaly)
		case !found.Found:
			anomaly := base
			anomaly.Classification, anomaly.Identity.Condition = ClassWorkerless, "no-process"
			anomaly.Says = fmt.Sprintf("run %s of %s is %s at %s and %s", state.RunID, state.WorkItemID, state.Status, state.Phase, found.Says)
			anomaly.Owner = ownership.MoverDevelopmentManager
			anomaly.Needs = remedy(state)
			r.add(anomaly)
		}
	}
	r.source(SourceRuns, strings.Join(problems, "; "))
}

// readKeptCheckouts names each finished run whose checkout the harness kept
// because it holds files nothing else has. It is a fact to show and owes
// nothing, so it is not actionable. Where the run store cannot be asked, nothing
// is said and no source is marked unread: the capability is optional.
func (o Observer) readKeptCheckouts(r *reading) {
	asking, ok := o.Sources.Runs.(readmodel.KeptCheckouts)
	if !ok {
		return
	}
	kept, err := asking.KeptCheckouts()
	if err != nil {
		r.source(SourceKept, fmt.Sprintf("the runs whose checkout was kept could not be read: %v", err))
		return
	}
	for _, state := range kept {
		if !r.keeps(state.RunID) {
			continue
		}
		r.add(Anomaly{
			Classification: ClassKeptCheckout, Identity: Identity{Run: state.RunID, Condition: "kept-checkout"},
			WorkItem: state.WorkItemID, Title: state.WorkItemTitle,
			Says:  state.KeptCheckout,
			Owner: ownership.MoverHarness,
			Needs: "nothing is owed; the checkout stays until its files are saved or discarded by hand",
		})
	}
}

// readUnendedDecisions reports each repair or re-run the development manager
// decided that ended none of the three ways step 4 of the stopped runs design
// allows: carried out and checked, refused with a reason, or unknown with a
// wait on the run. Such a decision was skipped with nothing saying so, which is
// a defect, so it is a condition for her to act on. Where the run store cannot
// be asked, nothing is said and no source is marked unread: the capability is
// optional, as the kept checkouts are.
func (o Observer) readUnendedDecisions(r *reading) {
	asking, ok := o.Sources.Runs.(readmodel.UnendedDecisions)
	if !ok {
		return
	}
	unended, err := asking.UnendedDecisions(r.now)
	r.source(SourceUnended, readProblem("the decisions recorded and not carried out could not all be read", err))
	for _, decision := range unended {
		if !r.keeps(decision.RunID) {
			continue
		}
		r.add(Anomaly{
			Classification: ClassUnendedDecision,
			Identity:       Identity{Run: decision.RunID, Condition: "decision-never-ended:" + decision.DecidedAt.UTC().Format(time.RFC3339Nano)},
			WorkItem:       decision.WorkItemID, Title: decision.WorkItemTitle,
			Says:  decision.Says(r.now),
			Owner: ownership.MoverDevelopmentManager,
			Needs: "the harness skipped this decision without carrying it out, refusing it or leaving a wait, which is a defect to report; run.inspect shows the run, and recording the decision again has the next pass carry it out or say why it cannot",
		})
	}
}

// readProblem is what a source says of a read that failed, and nothing where it
// did not.
func readProblem(what string, err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("%s: %v", what, err)
}

// readHeld lists every item the harness holds after a stopped run: those the
// refusals list as held, and every other one, whatever its tracker status, its
// assignee, or the reason the not-startable line gives for it first
// (readmodel.Standing.AlsoHeld). Each of the others says why that line does not
// show it as held.
func (o Observer) readHeld(r *reading, standing readmodel.Standing) {
	problem := standing.NotStartableProblem
	if problem == "" {
		problem = standing.ListingProblem()
	}
	r.source(SourceHeld, problem)
	held := make([]readmodel.Refused, 0, len(standing.NotStartable)+len(standing.AlsoHeld))
	held = append(held, standing.NotStartable...)
	held = append(held, standing.AlsoHeld...)
	for _, refused := range held {
		if refused.Kind != backlog.HeldForAPerson {
			continue
		}
		if !r.keeps(refused.RunID) {
			continue
		}
		if refused.MergeQueued {
			r.add(queuedChange(refused))
			continue
		}
		anomaly := Anomaly{Classification: ClassHeldStoppage, WorkItem: refused.WorkItemID, Title: refused.Title,
			Identity: Identity{Run: refused.RunID, Condition: "held-after-stoppage"}, Owner: ownership.MoverDevelopmentManager}
		if refused.RunID == "" {
			anomaly.Identity.Condition += ":" + refused.WorkItemID
		}
		anomaly.Says = fmt.Sprintf("%s is held after a stopped run", refused.WorkItemID)
		if refused.RunID != "" {
			anomaly.Says = fmt.Sprintf("%s is held after run %s stopped", refused.WorkItemID, refused.RunID)
		}
		if refused.MergeQueueHandedBack {
			anomaly.Classification = ClassMergeQueueHandback
			anomaly.Says = fmt.Sprintf("the merge queue handed back the approved change of %s from run %s, and no run takes it up", refused.WorkItemID, refused.RunID)
		}
		anomaly.Says += heldElsewhere(refused)
		anomaly.Needs = refused.Reason
		// A decision waiting for its item to be unparked asks nothing of the
		// development manager, who has decided, or of the harness, which starts
		// nothing until the release. Its owner is whoever the read model names for
		// parked work.
		if refused.AwaitingUnparking != "" {
			anomaly.Classification, anomaly.Owner = ClassWait, ownership.Resolve(ownership.KindHeldWork, ownership.Record{Parked: true}).Owner
			anomaly.Identity.Condition = "waiting-on-unparking"
			if refused.RunID == "" {
				anomaly.Identity.Condition += ":" + refused.WorkItemID
			}
			anomaly.Says = fmt.Sprintf("the decision recorded about %s after its run stopped waits for the item to be unparked", refused.WorkItemID)
			if refused.RunID != "" {
				anomaly.Says = fmt.Sprintf("the decision recorded about %s after run %s stopped waits for the item to be unparked", refused.WorkItemID, refused.RunID)
			}
			anomaly.Needs = fmt.Sprintf("released by whoever parked the item unparking it (parked because: %s); the harness then carries the decision out by itself", refused.AwaitingUnparking)
		}
		// Nor does one waiting for the named epics to let its item start.
		if refused.AwaitingNamedEpics {
			anomaly.Classification, anomaly.Owner = ClassWait, ownership.Resolve(ownership.KindHeldWork, ownership.Record{AwaitingCarryOut: true}).Owner
			anomaly.Identity.Condition = "waiting-on-named-epics"
			if refused.RunID == "" {
				anomaly.Identity.Condition += ":" + refused.WorkItemID
			}
			anomaly.Says = fmt.Sprintf("the decision recorded about %s after its run stopped waits for the epics the operator named to let the item start", refused.WorkItemID)
			if refused.RunID != "" {
				anomaly.Says = fmt.Sprintf("the decision recorded about %s after run %s stopped waits for the epics the operator named to let the item start", refused.WorkItemID, refused.RunID)
			}
		}
		r.add(anomaly)
	}
}

// queuedChange is an item held because its run's approved change is still
// waiting its turn in a merge queue. Nobody owes a decision on it: the harness
// moves next, by landing the change or recording its hand-back on the run, so it
// is a wait rather than a problem. An entry that does need a role is said apart
// from this: one whose step ran past its bound, or whose merge GitHub will not
// make, is a factory problem the read model raised (readFactory), and one handed
// back is held for the development manager, as its run's stoppage or, where the
// hand-back is on the queue's record alone, as a hand-back she decides.
func queuedChange(refused readmodel.Refused) Anomaly {
	anomaly := Anomaly{Classification: ClassMergeQueueWait, WorkItem: refused.WorkItemID, Title: refused.Title,
		Identity: Identity{Run: refused.RunID, Condition: "merge-queue-wait"}, Owner: ownership.MoverHarness}
	if refused.RunID == "" {
		anomaly.Identity.Condition += ":" + refused.WorkItemID
	}
	anomaly.Says = fmt.Sprintf("%s's approved change is waiting its turn in the merge queue", refused.WorkItemID)
	if refused.RunID != "" {
		anomaly.Says = fmt.Sprintf("%s's approved change from run %s is waiting its turn in the merge queue", refused.WorkItemID, refused.RunID)
	}
	anomaly.Says += heldElsewhere(refused)
	// The reason names the queue entry, says the harness moves next, and says
	// what releases the item.
	anomaly.Needs = refused.Reason
	return anomaly
}

// heldElsewhere is why a held item is not shown as held on the not-startable
// line, in the words that close the health check's sentence about it, and
// empty for an item that line does show as held.
func heldElsewhere(refused readmodel.Refused) string {
	switch {
	case refused.ListedFor != "":
		return "; the list of work that cannot start gives another reason for it: " + refused.ListedFor
	case refused.Status != "":
		return ", though the tracker marks it " + strings.ReplaceAll(refused.Status, "_", " ")
	default:
		return ""
	}
}

func (o Observer) readFactory(r *reading, standing readmodel.Standing) {
	r.source(SourceFactory, standing.FactoryProblemsProblem)
	if len(r.restricted) > 0 {
		return
	}
	for _, entry := range standing.FactoryProblems {
		// More than one copy of a part is said per copy below, with its build.
		if entry.Kind == readmodel.AttentionServiceCopies {
			continue
		}
		r.add(Anomaly{Classification: ClassFactoryProblem, Identity: Identity{Condition: "factory-problem:" + string(entry.Kind) + ":" + entry.ID},
			WorkItem: entry.WorkItemID, Says: entry.What(), Owner: entry.Mover, Needs: entry.Whose()})
	}
}

// readRoles is whether each management role is unavailable, since when and
// why, exactly as the standing decided it (readmodel.RoleAvailabilityOf). A
// standing that read no role says nothing and reads no source.
func (o Observer) readRoles(r *reading, standing readmodel.Standing) []readmodel.RoleAvailability {
	if len(standing.RoleAvailability) == 0 && standing.RoleAvailabilityProblem == "" {
		return nil
	}
	r.source(SourceRoles, standing.RoleAvailabilityProblem)
	// A copy, because the observation's redaction rewrites what it carries.
	return append([]readmodel.RoleAvailability(nil), standing.RoleAvailability...)
}

// readMergeQueues lists every entry each merge queue has not finished with,
// in the order it is worked. An entry that is a problem is already a condition,
// from the factory problems the read model raised for it (readFactory).
func (o Observer) readMergeQueues(r *reading, standing readmodel.Standing) ([]QueueEntry, int) {
	r.source(SourceMergeQueues, standing.MergeQueuesProblem)
	var listed []QueueEntry
	leftOut := 0
	for _, queue := range standing.MergeQueues {
		for _, entry := range queue.Entries {
			if entry.Finished() {
				continue
			}
			if len(listed) == MaxQueueEntries {
				leftOut++
				continue
			}
			shown := QueueEntry{TargetBranch: queue.TargetBranch, Place: entry.Place, EntryID: entry.EntryID, WorkItem: entry.WorkItemID,
				Title: entry.Title, State: entry.Label, Step: entry.Step, Since: entry.StepSince, Problem: entry.Overdue != nil}
			if entry.StepSince != nil {
				shown.SinceLocal = entry.StepSince.Local().Format("2006-01-02 15:04 MST")
			}
			listed = append(listed, shown)
		}
	}
	return listed, leftOut
}

// readBuildMoves is how long each move onto a new build since midnight, in
// this machine's zone, held new work back and what began its hold, and the day's total against the
// thirty minutes a day may spend on them. A move holds work from the moment
// its restart begins until the session on the new build is working (and any
// merge queue the restart set aside is working again), so the wait while new
// work still starts is not counted (runstate.MovesToday). A queue whose
// passes cannot be read only leaves a move short, so it is said as a source
// not read whole rather than dropping the day.
func (o Observer) readBuildMoves(r *reading) *BuildMoves {
	// An observer given no watch log, as a test of another reading is, says
	// nothing about moves rather than naming a source it was never meant to
	// read; every observer the command line builds is given one.
	if o.Sources.Sessions == nil {
		return nil
	}
	transitions, err := o.Sources.Sessions.List()
	if err != nil {
		r.source(SourceBuildMoves, fmt.Sprintf("the watch log could not be read, so how long moves onto new builds held work back today is not known: %v", err))
		return nil
	}
	queues, problem := o.queuePasses()
	r.source(SourceBuildMoves, problem)
	today := runstate.MovesToday(transitions, queues, r.now.Local())
	limit := runstate.BuildMoveBudget
	moves := &BuildMoves{TotalMinutes: wholeMinutes(today.Total), LimitMinutes: wholeMinutes(limit)}
	if len(today.Moves) == 0 {
		moves.Says = fmt.Sprintf("No move onto a new build since midnight (%s), so none has held new work back today.", today.Midnight.Format("2006-01-02 15:04 MST"))
		return moves
	}
	verdict := "within"
	if today.Total > limit {
		verdict = "over"
	}
	moves.Says = fmt.Sprintf("%d move(s) onto a new build since midnight held new work back for %s in all today, %s the %s a day may spend on them. Each is counted from the moment its restart began holding new work back, not from when the build was found.",
		len(today.Moves), minutesSaid(today.Total), verdict, minutesSaid(limit))
	for _, move := range today.Moves {
		held := move.Cost(r.now)
		shown := MoveHeldFor{HeldFrom: move.HeldBack, HeldBy: move.HeldBy, WorkingFrom: move.End(), Minutes: wholeMinutes(held)}
		says := fmt.Sprintf("held new work back for %s, from %s", minutesSaid(held), move.HeldBack.Local().Format("15:04 MST"))
		switch {
		case move.End().IsZero():
			says += ", and is still holding it: the session on the new build is not working yet"
		default:
			says += " until " + move.End().Local().Format("15:04 MST") + ", when work started again on the new build"
		}
		says += "; " + move.HoldBeganSays()
		if move.Ended {
			says += "; the session winding down for it ended without recording its restart"
		}
		shown.Says = says
		moves.Moves = append(moves.Moves, shown)
	}
	return moves
}

// readKeptLanding is the newest landing the supervisor's rebuilder keeps
// unbuilt, as the supervisor's record carries it and `yoyo status` says it.
func readKeptLanding(r *reading, standing readmodel.Standing) *KeptLanding {
	says, ok := standing.Services.KeptLanding(r.now)
	if !ok {
		return nil
	}
	recorded := standing.Services.Record.KeptLanding
	return &KeptLanding{Says: says, Branch: recorded.Branch, Landing: recorded.Landing, Since: recorded.Since, Wait: recorded.Wait}
}

// queuePasses is every merge queue's recent passes by target branch, read to
// say when a queue a restart set aside was working again, and what could not
// be read.
func (o Observer) queuePasses() (map[string][]runstate.MergeQueuePass, string) {
	if o.Sources.MergeQueues == nil {
		return nil, ""
	}
	keys, err := o.Sources.MergeQueues.Keys()
	if err != nil {
		return nil, fmt.Sprintf("the merge queues could not be read, so the time a queue took to work again after a move is left out: %v", err)
	}
	passes := map[string][]runstate.MergeQueuePass{}
	var unread []string
	for _, key := range keys {
		history, err := o.Sources.MergeQueues.PassHistory(key)
		if err != nil {
			unread = append(unread, key.TargetBranch)
			continue
		}
		passes[key.TargetBranch] = history
	}
	if len(unread) > 0 {
		return passes, "the recent passes of the merge queue for " + strings.Join(unread, ", ") + " could not be read, so the time that queue took to work again after a move is left out"
	}
	return passes, ""
}

func wholeMinutes(d time.Duration) int { return int(d.Round(time.Minute) / time.Minute) }

// minutesSaid is a duration in whole minutes, or under a minute.
func minutesSaid(d time.Duration) string {
	switch m := wholeMinutes(d); {
	case d < time.Minute:
		return "under a minute"
	case m == 1:
		return "1 minute"
	default:
		return fmt.Sprintf("%d minutes", m)
	}
}

// readEmptySlots says a developer slot the scheduler left empty while ready
// work waited as a condition, with the reason the scheduler recorded, since
// when, and who moves it. Its identity is the cause, so a different reason is a
// different condition while the same one recurs across passes.
func (o Observer) readEmptySlots(r *reading, standing readmodel.Standing) {
	r.source(SourceEmptySlots, standing.EmptySlotsProblem)
	if len(r.restricted) > 0 || standing.EmptySlots == nil {
		return
	}
	empty := standing.EmptySlots
	says := empty.Problem(standing.ObservedAt)
	if counted := standing.EmptySlotsCountedFor(); len(counted) > 0 {
		says += "; the slot is still counted for " + strings.Join(counted, ", ")
	}
	r.add(Anomaly{Classification: ClassEmptySlot, Identity: Identity{Condition: "empty-slot:" + string(empty.Cause)},
		Says: says, Owner: empty.Owner.Owner, Needs: empty.Owner.Remedy})
}

func (o Observer) readServices(ctx context.Context, r *reading, standing readmodel.Standing) {
	services := standing.Services
	switch {
	case services == nil && standing.ServicesProblem == "":
		r.source(SourceServices, "nothing was wired to read the supervisor's record")
	default:
		r.source(SourceServices, standing.ServicesProblem)
	}
	o.readAtLogin(r, services)
	var record runstate.Supervision
	if services != nil && services.Recorded {
		record = services.Record
	}
	byName := map[string]*Service{}
	var names []string
	service := func(name string) *Service {
		if found, seen := byName[name]; seen {
			return found
		}
		byName[name] = &Service{Name: name, Deployed: record.Deployed, Copies: []Copy{}}
		names = append(names, name)
		return byName[name]
	}
	supervised := map[string]int{}
	// hosted is every part the supervisor's record says it runs, which a copy
	// it did not start stands in for when none of its own is running.
	hosted := map[string]bool{}
	if services != nil && services.Recorded {
		service(runstate.ConfigReaderSupervisor).State = "running as pid " + fmt.Sprint(record.PID)
		supervised[runstate.ConfigReaderSupervisor] = record.PID
		for _, child := range record.Children {
			found := service(string(child.Service))
			if child.State == runstate.ChildRunning || child.State == runstate.ChildDown || child.State == runstate.ChildDegraded {
				hosted[string(child.Service)] = true
			}
			found.State = string(child.State)
			found.ForcedStop, found.ForcedStopAt, found.ForcedStops = child.ForcedStop, child.ForcedStopAt, child.ForcedStops
			if child.State == runstate.ChildRunning {
				supervised[string(child.Service)] = child.PID
			}
		}
		if len(r.restricted) == 0 {
			for _, entry := range services.Attention() {
				r.add(Anomaly{Classification: ClassServiceDown, Identity: Identity{Condition: "service-down:" + entry.ID},
					Says: entry.What(), Owner: entry.Mover, Needs: entry.Whose()})
			}
		}
	}
	defer func() {
		sort.Strings(names)
		for _, name := range names {
			r.services = append(r.services, *byName[name])
		}
	}()
	if o.Sources.ConfigReaders == nil {
		r.source(SourceEnvironment, "nothing was wired to read what the running copies recorded")
		return
	}
	readers, err := o.Sources.ConfigReaders.Running()
	var problems []string
	if err != nil {
		problems = append(problems, fmt.Sprintf("the running copies could not all be read: %v", err))
	}
	counts := map[string]int{}
	for _, reader := range readers {
		counts[reader.Service]++
	}
	// The scheduler and the supervisor each move onto a new build within a
	// limit counted from when the supervisor first recorded them behind
	// (supervise.MoveLimit), so a copy on an older build is either one moving
	// within its limit, which is not a problem, or one held past it, which is
	// said with since when and what holds it.
	move, moveKnown := services.SchedulerMove(r.now)
	supervisorBehind, supervisorPast := services.SupervisorBehind(r.now)
	supervisorTimed := services != nil && services.Recorded && !record.BehindBy.IsZero()
	if moveKnown && move.Waiting {
		// Said whatever the restriction, because it is a fact about the
		// scheduler rather than a condition of any run.
		service(string(config.ServiceScheduler)).Move = move.Waits()
	}
	// Which running dashboards are earlier copies the supervisor started, by the
	// start records it kept (readmodel.ServiceCopy.Earlier), so they are not
	// named as started outside it.
	earlier := map[string]bool{}
	if services != nil {
		for _, copies := range services.Copies {
			for _, running := range copies.Copies {
				if running.Earlier {
					earlier[fmt.Sprintf("%s:%d", copies.Service, running.PID)] = true
				}
			}
		}
	}
	// Each copy's build is placed against the build on disk by the
	// repository's history (readmodel.PlaceBuild), so a copy on a newer build
	// is said as newer and never as old.
	builds := readmodel.NewBuildPlacer(ctx, o.Sources.Builds)
	for _, reader := range readers {
		found := service(reader.Service)
		copied := Copy{PID: reader.PID, Build: reader.Build, StartedAt: reader.StartedAt, ConfigFile: reader.ConfigPath,
			Supervised: supervised[reader.Service] > 0 && supervised[reader.Service] == reader.PID}
		place := builds.Place(reader.Build, record.Deployed)
		copied.BuildIs = string(place)
		copied.Earlier = earlier[fmt.Sprintf("%s:%d", reader.Service, reader.PID)]
		copied.OutsideSupervisor = services != nil && services.Recorded && !copied.Supervised && !copied.Earlier
		copyName := fmt.Sprintf("pid-%d-%d", reader.PID, reader.StartedAt.Unix())
		who := fmt.Sprintf("the %s copy with pid %d, started %s", reader.Service, reader.PID, reader.StartedAt.Local().Format("2006-01-02 15:04 MST"))
		switch {
		case copied.OutsideSupervisor && reader.Service == runstate.ConfigReaderSupervisor:
			who += " and not the supervisor its record names"
		case copied.OutsideSupervisor:
			who += " outside the supervisor"
		case copied.Earlier:
			who += " by the supervisor before the copy it runs now"
		}
		copied.Says = who + onBuild(reader.Build, place, record.Deployed)
		scheduler := reader.Service == string(config.ServiceScheduler) && copied.Supervised && moveKnown
		// A move the supervisor recorded is said in its own words, which call
		// the part's build the older one, so it is read only for a build that
		// is not newer than the build on disk.
		moving := place.Differs() && place != readmodel.BuildNewer
		if len(r.restricted) == 0 {
			switch {
			case moving && scheduler && move.Waiting:
				// Moving within its limit, as it should.
			case moving && scheduler && move.Overdue:
				needs := "the scheduler moves onto the newest build once what holds it ends; nothing ends a run to meet the limit"
				if move.Held == "" {
					needs = "the supervisor restarts the scheduler into the newest build at its next look"
				}
				r.add(Anomaly{Classification: ClassOldBuild, Identity: Identity{Condition: "scheduler-move-overdue:" + move.Deployed},
					Says: move.Says(), Owner: ownership.MoverDevelopmentManager, Needs: needs})
			case moving && reader.Service == runstate.ConfigReaderSupervisor && copied.Supervised && supervisorTimed && !supervisorPast:
				// The supervisor moving itself within its limit, as it should.
			case moving && reader.Service == runstate.ConfigReaderSupervisor && copied.Supervised && supervisorPast:
				r.add(Anomaly{Classification: ClassOldBuild, Identity: Identity{Condition: "supervisor-move-overdue:" + record.Deployed},
					Says: supervisorBehind, Owner: ownership.MoverDevelopmentManager, Needs: "the supervisor moves onto the newest build once what holds it ends"})
			case place.Differs():
				needs := "the supervisor moves the copy it runs onto the build on disk when it restarts it"
				switch {
				case copied.Earlier:
					needs = "the supervisor stops an earlier copy it started at its next look at builds"
				case !copied.Supervised:
					needs = "the supervisor did not start this copy and leaves it running: find what started it and stop it, keeping the copy the supervisor runs"
				}
				classification, condition := ClassOldBuild, "old-build:"
				if place != readmodel.BuildOlder {
					classification, condition = ClassOtherBuild, "other-build:"
				}
				r.add(Anomaly{Classification: classification, Identity: Identity{Condition: condition + reader.Service + ":" + copyName},
					Says: copied.Says, Owner: ownership.MoverDevelopmentManager, Needs: needs})
			case copied.OutsideSupervisor && counts[reader.Service] > 1 && supervised[reader.Service] > 0:
				r.add(Anomaly{Classification: ClassExtraCopy, Identity: Identity{Condition: "extra-copy:" + reader.Service + ":" + copyName},
					Says:  fmt.Sprintf("%s is running beside the copy the supervisor runs", who),
					Owner: ownership.MoverDevelopmentManager, Needs: "the supervisor did not start this copy and leaves it running: find what started it and stop it"})
			case copied.OutsideSupervisor && (hosted[reader.Service] || counts[reader.Service] > 1):
				r.add(Anomaly{Classification: ClassExtraCopy, Identity: Identity{Condition: "extra-copy:" + reader.Service + ":" + copyName},
					Says:  fmt.Sprintf("%s is running, and the supervisor runs no copy of this part", who),
					Owner: ownership.MoverDevelopmentManager, Needs: "the supervisor did not start this copy and leaves it running: find what started it and stop it, so the supervisor starts the part itself"})
			}
		}
		if reader.SearchPath == "" {
			copied.SearchPathUnknown = true
			problems = append(problems, fmt.Sprintf("%s was started by a build that records no search path, so whether it finds the provider commands is not known until it restarts", who))
		} else {
			copied.SearchPath = reader.SearchPath
			if launchesRoles[reader.Service] {
				for _, name := range o.ProviderCommands {
					command := o.lookOn(reader.SearchPath, name)
					copied.Commands = append(copied.Commands, command)
					if !command.Found && len(r.restricted) == 0 {
						r.add(Anomaly{Classification: ClassMissingCommand, Identity: Identity{Condition: "missing-command:" + reader.Service + ":" + name},
							Says:  fmt.Sprintf("%s runs with a search path on which the provider command %s is not found%s", who, name, o.alsoLookedIn(name)),
							Owner: ownership.MoverDevelopmentManager, Needs: "the part is started with a search path that finds the command, or the provider's configuration names the command by its full path; a search path set by hand in a person's shell does not reach the part"})
					}
				}
			}
		}
		if reader.ConfigPath != "" {
			_, err := o.stat(reader.ConfigPath)
			switch {
			case err == nil:
				copied.ConfigExists = true
			case errors.Is(err, fs.ErrNotExist):
				if len(r.restricted) == 0 {
					r.add(Anomaly{Classification: ClassMissingConfig, Identity: Identity{Condition: "missing-config:" + reader.Service + ":" + reader.ConfigPath},
						Says:  fmt.Sprintf("%s names the configuration file %s, which does not exist", who, reader.ConfigPath),
						Owner: ownership.MoverDevelopmentManager, Needs: "the part is restarted on the configuration file the product reads, or the file it names is put back"})
				}
			default:
				copied.ConfigProblem = err.Error()
				problems = append(problems, fmt.Sprintf("whether the configuration file %s that %s names exists could not be read: %v", reader.ConfigPath, who, err))
			}
		}
		found.Copies = append(found.Copies, copied)
	}
	for _, name := range names {
		sort.Slice(byName[name].Copies, func(i, j int) bool { return byName[name].Copies[i].StartedAt.Before(byName[name].Copies[j].StartedAt) })
	}
	r.source(SourceEnvironment, strings.Join(problems, "; "))
}

// readAtLogin carries what starts the supervisor at login, and raises nothing
// starting it as one condition where the configuration enables services for
// it to run, with its words saying why the agent is not there
// (docs/designs/launch-agent-kept-by-the-supervisor.md, "When it cannot be
// written"). The harness owns it while the supervisor's next maintenance pass
// will write the agent, and the development manager owns it otherwise: a write
// that failed, a file that keeps going missing, a temporary folder, another
// checkout's agent, a system with no launchd, or no supervisor running to
// write it. An agent its owner turned off, and one a person declined in
// `yoyo setup`, are the owner's choice and are not raised; an answer that
// could not be read is already a source not read whole (readmodel's
// readServices joins it into the services problem), so it is carried and not
// raised either. The condition's identity is the agent's label, so it is the
// same condition from pass to pass whatever its words say, and is gone from
// the first observation after the agent is installed.
func (o Observer) readAtLogin(r *reading, services *readmodel.Services) {
	if services == nil || services.AtLogin == nil {
		return
	}
	login := *services.AtLogin
	r.atLogin = &LoginStart{State: login.LoginState(), Label: login.Label, Says: login.Says()}
	if !o.ServicesEnabled || len(r.restricted) > 0 {
		return
	}
	command := o.SetupCommand
	if command == "" {
		command = "yoyo setup --launch-agent"
	}
	anomaly := Anomaly{Classification: ClassNotStartedAtLogin, Identity: Identity{Condition: "not-started-at-login:" + login.Label}, Owner: ownership.MoverDevelopmentManager}
	switch login.LoginState() {
	case readmodel.LoginNoLaunchd:
		anomaly.Says = login.Says()
		anomaly.Needs = "this system has no launchd, and this harness writes no service of the system's own, such as a systemd user unit; a person who wants the product to start at login arranges for `yoyo start --foreground` to run then, and otherwise the development manager accepts that the product is started by hand after each restart"
	case readmodel.LoginNothingStarts:
		switch held := login.HeldBack(); {
		case login.SupervisorKeeps:
			anomaly.Owner = ownership.MoverHarness
			anomaly.Says = notStartedAtLogin + ": the supervisor writes the launch agent at its next maintenance pass"
			anomaly.Needs = "nothing is asked of a role: the supervisor writes the launch agent into ~/Library/LaunchAgents at its next maintenance pass, and this condition clears at the first observation after it is written"
		case held != "":
			anomaly.Says = notStartedAtLogin + ": " + login.Latest.Says
			anomaly.Needs = heldBackNeeds(held, command, login.Label)
		default:
			anomaly.Says = NotStartedAtLoginSays(login.Label)
			anomaly.Needs = NotStartedAtLoginNeeds(command, login.Label)
		}
	default:
		return
	}
	r.add(anomaly)
}

// notStartedAtLogin opens the condition's words where they go on to say why,
// short enough that the why fits within MaxTextBytes.
const notStartedAtLogin = "nothing starts the product's supervisor when the operator logs in on this machine, so after a restart no work runs until somebody types `yoyo start`"

// heldBackNeeds is what puts right an agent the supervisor did not write, for
// each reason its latest keeping gave.
func heldBackNeeds(held, command, label string) string {
	switch held {
	case launchd.KeepWriteLimit:
		return fmt.Sprintf("a person finds what on this machine keeps removing or changing ~/Library/LaunchAgents/%s.plist, such as a clean-up tool, and stops it; the supervisor writes the agent again 24 hours after the first of the day's writes, or a person runs `%s` from an ordinary terminal, outside any AI session", label, command)
	case launchd.KeepTemporaryFolder:
		return fmt.Sprintf("the supervisor does not make a product whose configuration or binary is under a temporary folder start at every login; a person who wants it to anyway runs `%s` from an ordinary terminal, outside any AI session, and otherwise the development manager accepts that this product is started by hand", command)
	case launchd.KeepOtherCheckout:
		return fmt.Sprintf("the launch agent starts another checkout of this product, which the supervisor leaves alone; a person who wants this checkout started at login instead runs `%s` from an ordinary terminal, outside any AI session, which asks before replacing it", command)
	}
	return fmt.Sprintf("the supervisor tries again at its next maintenance pass, up to %d writes a day; where the error stays, a person puts right what it names, such as the permissions of ~/Library/LaunchAgents, or runs `%s` from an ordinary terminal, outside any AI session", launchd.MaxWritesADay, command)
}

// NotStartedAtLoginSays and NotStartedAtLoginNeeds are the condition's words:
// what is wrong, and what puts it right, including whether the command is
// safe to run where the agent is already installed, which ensureLaunchAgent
// in internal/cli is what makes true. They are the words where no supervisor
// is running to write the agent itself.
func NotStartedAtLoginSays(label string) string {
	return fmt.Sprintf("nothing starts the product's supervisor when the operator logs in on this machine: the launch agent %s is not installed for this checkout, so after the machine restarts the product stays down, and no work runs, until somebody types `yoyo start`", label)
}

func NotStartedAtLoginNeeds(command, label string) string {
	return fmt.Sprintf("a person runs `%s` from an ordinary terminal, outside any AI session: it writes the launch agent into ~/Library/LaunchAgents and loads it with launchctl, and an AI session's sandbox allows neither, so no role can run it and a role asks a person to. "+
		"It is safe to run again: where the agent is already installed and loaded for this checkout it changes nothing and says it is already installed, and where an older one is there it asks before replacing it, and a replacement restarts the supervisor and leaves the running parts running. A supervisor started with `yoyo start` writes it by itself too. "+
		"This condition clears at the first observation after the agent is installed. An owner who wants nothing to start the product at login turns the agent off with `launchctl disable gui/$(id -u)/%s` instead, and it is not raised then.", command, label)
}

// lookOn looks for a command on a search path as the part would: a command
// named by its path is looked for there, and a bare name in each directory of
// the path in turn, then in the usual install folders where nothing configured
// it, as a regular file anybody may execute. It looks at the files when it is
// asked, so a program removed after the part started is reported missing.
func (o Observer) lookOn(searchPath, name string) Command {
	command := Command{Name: name}
	executable := func(path string) bool {
		info, err := o.stat(path)
		return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
	}
	if strings.ContainsRune(name, filepath.Separator) {
		command.Found = executable(name)
		if command.Found {
			command.Path = name
		}
		return command
	}
	for _, directory := range filepath.SplitList(searchPath) {
		if directory == "" {
			continue
		}
		candidate := filepath.Join(directory, name)
		if executable(candidate) {
			command.Found, command.Path = true, candidate
			return command
		}
	}
	if o.FolderCommands[name] {
		for _, folder := range o.InstallFolders {
			candidate := filepath.Join(folder, name)
			if executable(candidate) {
				command.Found, command.Path, command.InInstallFolder = true, candidate, true
				return command
			}
		}
	}
	return command
}

// alsoLookedIn says which usual install folders a missing command was also
// looked for in, and nothing where none were.
func (o Observer) alsoLookedIn(name string) string {
	if !o.FolderCommands[name] || len(o.InstallFolders) == 0 {
		return ""
	}
	return ", nor in the usual install folders " + strings.Join(o.InstallFolders, ", ")
}

func (o Observer) readPasses(r *reading) []runstate.Sweep {
	if o.Sources.Passes == nil {
		r.source(SourcePasses, "nothing was wired to read the pass records, so no condition's history and no maintenance failure is known")
		return nil
	}
	passes, unreadable, err := o.Sources.Passes.List()
	switch {
	case err != nil:
		r.source(SourcePasses, fmt.Sprintf("the pass records could not be read: %v", err))
	case len(unreadable) > 0:
		r.source(SourcePasses, fmt.Sprintf("%d pass record line(s) could not be read", len(unreadable)))
	default:
		r.source(SourcePasses, "")
	}
	return passes
}

// maxMaintenanceListed bounds the maintenance failures one observation lists;
// the anomalies for the undelivered ones are not bounded by it.
const maxMaintenanceListed = 20

// readMaintenance is the maintenance pass's failures since the caller's last
// pass, newest last, each said with whether a finding has carried it to a
// role. A failure is carried once its run of failures reached the threshold a
// finding is raised at (runstate.PassFailuresOf), because that finding is put
// into the watching and the resolving roles' passes from then on.
func (o Observer) readMaintenance(r *reading, caller Caller, passes []runstate.Sweep) ([]MaintenanceFailure, *time.Time) {
	var since time.Time
	for _, pass := range passes {
		if pass.Missed != nil || pass.Role == "" || pass.Role != caller.Role || pass.Agent != caller.Agent {
			continue
		}
		if pass.StartedAt.After(since) {
			since = pass.StartedAt
		}
	}
	var raised []runstate.PassFailure
	for _, failure := range runstate.PassFailuresOf(passes) {
		if failure.Task == config.MaintenanceTaskName {
			raised = append(raised, failure)
		}
	}
	var failures []MaintenanceFailure
	for _, pass := range passes {
		if pass.Task != config.MaintenanceTaskName || !pass.StartedAt.After(since) || !runstate.PassFailed(pass) {
			continue
		}
		delivered := false
		for _, failure := range raised {
			if !pass.StartedAt.Before(failure.FirstAt) && (failure.ClearedAt.IsZero() || pass.StartedAt.Before(failure.ClearedAt)) {
				delivered = true
			}
		}
		problem := oneLine(pass.Problem)
		for _, step := range pass.Steps {
			if step.Outcome == runstate.StepFailed {
				problem = oneLine(step.Name + ": " + step.Detail)
			}
		}
		failures = append(failures, MaintenanceFailure{At: pass.StartedAt, Problem: problem, Delivered: delivered})
		if !delivered && len(r.restricted) == 0 {
			r.add(Anomaly{Classification: ClassUndeliveredMaintenance,
				Identity: Identity{Condition: "maintenance-failure:" + pass.StartedAt.UTC().Format(time.RFC3339Nano)},
				Says:     fmt.Sprintf("the maintenance pass failed at %s: %s", pass.StartedAt.Local().Format("2006-01-02 15:04 MST"), problem),
				Owner:    ownership.MoverDevelopmentManager,
				Needs:    fmt.Sprintf("no finding has carried it to a role: one is raised once the pass has failed %d times in a row, and until then this observation is where it is said; the development manager resolves its cause", runstate.PassFailureThreshold)})
		}
	}
	sort.SliceStable(failures, func(i, j int) bool { return failures[i].At.Before(failures[j].At) })
	if len(failures) > maxMaintenanceListed {
		failures = failures[len(failures)-maxMaintenanceListed:]
	}
	if since.IsZero() {
		return failures, nil
	}
	return failures, &since
}

// readFailedRequests raises a condition for each pass somebody asked for that
// failed, from its first failure, while no later pass of the same task has
// carried out its work. A pass its own triggers started is left to the rule of
// runstate.PassFailureThreshold failures in a row, so one failed hourly pass
// raises nothing here; a requested one has somebody waiting on its answer, so
// a single failure is said at once. A missed record is not a failure, except a
// pass cancelled before it completed, by the rule runstate.PassFailuresOf
// counts by.
func readFailedRequests(r *reading, passes []runstate.Sweep) {
	if len(r.restricted) > 0 {
		return
	}
	ordered := append([]runstate.Sweep(nil), passes...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].StartedAt.Before(ordered[j].StartedAt) })
	standing := map[string][]runstate.Sweep{}
	for _, pass := range ordered {
		if pass.Missed != nil && pass.Missed.How != runstate.MissCancelled {
			continue
		}
		switch {
		case runstate.PassFailed(pass):
			if pass.Request != "" {
				standing[pass.Task] = append(standing[pass.Task], pass)
			}
		case runstate.PassWorked(pass):
			delete(standing, pass.Task)
		}
	}
	for _, failed := range standing {
		for _, pass := range failed {
			instance := pass.Agent
			if instance == "" {
				instance = pass.Task
			}
			problem := oneLine(pass.Problem)
			if problem == "" {
				problem = "its record names no further cause"
			}
			r.add(Anomaly{Classification: ClassFailedRequestedPass,
				Identity: Identity{Condition: "requested-pass-failure:" + pass.Request},
				Says: fmt.Sprintf("the pass %s asked of %s (request %s) failed at %s: %s; %s", pass.AskedBy.Describe(), instance, pass.Request,
					pass.StartedAt.Local().Format("2006-01-02 15:04 MST"), runstate.PassWentWrong(pass), problem),
				Owner: ownership.MoverDevelopmentManager,
				Needs: fmt.Sprintf("a pass somebody asked for is said here from its first failure, and no finding carries it until %s's passes have failed %d times in a row; the development manager resolves its cause, and it is gone once a later pass of %s carries out its work", instance, runstate.PassFailureThreshold, instance)})
		}
	}
}

// history sets when each condition was first seen and how many passes it has
// been put to, from the pass records, and when it was last seen: now.
func history(all []Anomaly, passes []runstate.Sweep, now time.Time) {
	first := map[string]time.Time{}
	count := map[string]int{}
	for _, pass := range passes {
		if pass.Health == nil {
			continue
		}
		for _, key := range pass.Health.Delivered {
			count[key]++
			if seen, ok := first[key]; !ok || pass.Health.ObservedAt.Before(seen) {
				first[key] = pass.Health.ObservedAt
			}
		}
	}
	for i := range all {
		key := all[i].Key
		all[i].FirstSeen, all[i].LastSeen, all[i].Recurrence = now, now, count[key]+1
		if seen, ok := first[key]; ok && seen.Before(now) {
			all[i].FirstSeen = seen
		}
	}
}

// classOrder is the order conditions are listed in: what needs a decision on a
// run first, then the factory around the runs, then the waits.
var classOrder = map[Classification]int{
	ClassSlotReleased: 0, ClassWorkerless: 1, ClassWorkerUncertain: 2, ClassHeldStoppage: 3, ClassMergeQueueHandback: 3, ClassUnendedDecision: 3, ClassUndeliveredMaintenance: 4, ClassFailedRequestedPass: 4,
	ClassMissingCommand: 5, ClassMissingConfig: 6, ClassServiceDown: 7, ClassOldBuild: 8, ClassOtherBuild: 8, ClassExtraCopy: 9, ClassNotStartedAtLogin: 9,
	ClassFactoryProblem: 10, ClassDependencyWait: 11, ClassWait: 12, ClassMergeQueueWait: 13, ClassKeptCheckout: 14,
}

func dedupe(found []Anomaly) []Anomaly {
	seen := map[string]bool{}
	var unique []Anomaly
	for _, anomaly := range found {
		anomaly.Key = anomaly.Identity.Key()
		if seen[anomaly.Key] {
			continue
		}
		seen[anomaly.Key] = true
		unique = append(unique, anomaly)
	}
	return unique
}

func order(all []Anomaly) []Anomaly {
	sort.SliceStable(all, func(i, j int) bool {
		if classOrder[all[i].Classification] != classOrder[all[j].Classification] {
			return classOrder[all[i].Classification] < classOrder[all[j].Classification]
		}
		return all[i].Key < all[j].Key
	})
	if all == nil {
		return []Anomaly{}
	}
	return all
}

func totals(all []Anomaly, services int) Totals {
	t := Totals{Conditions: len(all), Services: services}
	for _, anomaly := range all {
		if anomaly.Actionable {
			t.Actionable++
		} else if anomaly.Classification == ClassKeptCheckout {
			t.Kept++
		} else {
			t.Waits++
		}
	}
	return t
}

// verdict is the observation in a sentence. One with a source not read whole
// is never said to be healthy, and never said to have found nothing.
func verdict(o Observation) string {
	found := fmt.Sprintf("%d condition(s): %d needing a decision or an action, and %d legitimate wait(s)", o.Totals.Conditions, o.Totals.Actionable, o.Totals.Waits)
	if o.Totals.Kept > 0 {
		found = fmt.Sprintf("%d condition(s): %d needing a decision or an action, %d legitimate wait(s), and %d finished run(s) whose checkout was kept", o.Totals.Conditions, o.Totals.Actionable, o.Totals.Waits, o.Totals.Kept)
	}
	if !o.Complete {
		var names []string
		for _, source := range o.Sources {
			if !source.Complete {
				names = append(names, source.Name)
			}
		}
		return fmt.Sprintf("Partial: %s could not be read whole, so this observation is not a healthy result whatever it lists. It found %s.", strings.Join(names, ", "), found)
	}
	if o.Totals.Conditions == 0 {
		return "Every source was read whole, and no condition was found."
	}
	return "Every source was read whole. It found " + found + "."
}

func redact(o *Observation, all []Anomaly, redact func(string) string) {
	for i := range o.Sources {
		o.Sources[i].Problem = redact(o.Sources[i].Problem)
	}
	for i := range o.Failures {
		o.Failures[i] = redact(o.Failures[i])
	}
	for i := range all {
		all[i].Says, all[i].Needs = cut(redact(all[i].Says), MaxTextBytes), cut(redact(all[i].Needs), MaxNeedsBytes)
	}
	for i := range o.Services {
		for j := range o.Services[i].Copies {
			c := &o.Services[i].Copies[j]
			c.SearchPath, c.ConfigFile, c.ConfigProblem = redact(c.SearchPath), redact(c.ConfigFile), redact(c.ConfigProblem)
		}
	}
	for i := range o.Maintenance {
		o.Maintenance[i].Problem = redact(o.Maintenance[i].Problem)
	}
	for i := range o.MergeQueues {
		o.MergeQueues[i].Title, o.MergeQueues[i].Step = redact(o.MergeQueues[i].Title), redact(o.MergeQueues[i].Step)
	}
	if o.KeptLanding != nil {
		// Its reason can carry a reading's failure, which can name a path.
		o.KeptLanding.Says = cut(redact(o.KeptLanding.Says), MaxTextBytes)
	}
	for i := range o.Roles {
		role := &o.Roles[i]
		role.Says = cut(redact(role.Says), MaxTextBytes)
		because := make([]readmodel.UnavailableBecause, len(role.Because))
		for j, each := range role.Because {
			each.Says = cut(redact(each.Says), MaxTextBytes)
			because[j] = each
		}
		role.Because = because
	}
}

func short(build string) string {
	if len(build) > 12 {
		return build[:12]
	}
	if build == "" {
		return "unrecorded"
	}
	return build
}

func oneLine(text string) string {
	return cut(strings.Join(strings.Fields(text), " "), 400)
}

// cut keeps at most limit bytes of text, ending after a whole word, and marks
// the cut. A word cut in half reads as a different word, or as none, so the cut
// goes back to the last space; only text with no space in the room left is cut
// inside a word, and then on a whole character.
func cut(text string, limit int) string {
	const marker = " […]"
	if len(text) <= limit {
		return text
	}
	end := limit - len(marker)
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	if space := strings.LastIndexByte(text[:end+1], ' '); space > 0 {
		end = space
	}
	return strings.TrimRight(text[:end], " ") + marker
}

// onBuild says which build a copy runs and where it stands against the build on
// disk, as the tail of a sentence that has named the copy.
func onBuild(build string, place readmodel.BuildPlace, deployed string) string {
	if build == "" {
		return ", on a build that recorded no revision"
	}
	says := ", runs build " + short(build)
	if against := place.Against(deployed); against != "" {
		says += ", " + against
	}
	return says
}
