// Package maintain is the product supervisor's periodic pass: what the interim
// maintenance job did by hand every ten minutes, taken by the resident on the
// cadence services.maintenance.every sets, and written down each time.
//
// The job it absorbs ran as a launchd script outside the repository, and its
// history is the reason each rule here is what it is. An operator's script
// beside it rewrote four tracker statuses with a bare `bd update --status`
// nobody could see, so this pass writes no tracker status of its own: `yoyo
// reconcile` writes settlements, each recorded with a note, and the release
// step only appends notes to the release item it cut. The job force-restarted the
// watch 158 times while the provider's login was expired, so nothing here
// restarts anything while the provider cannot be reached or is not logged in.
// It bounced a live watch session for a redeploy and cancelled a run, so the
// scheduler is never stopped by this pass: a session takes a build up itself,
// between the runs it hosts, on its own drain rules. And it ran with no record
// of its own, so each pass here is a sweep record beside the recurring tasks',
// with every step it took and every step it skipped saying why.
//
// The steps, in the order they are recorded:
//
//   - provider: whether the provider is answering, read from the product's
//     outage record. While it is not, the supervisor holds every restart it
//     would choose to make, and the steps below say so where it held one.
//   - index: the index of run records rebuilt from every record
//     (runstate.Store.RebuildRunIndex), so a record changed in place by
//     something that went round the run store — an older build still running
//     through a redeploy — is in the index by the time anything counts the runs
//     in flight, and a bad entry is cleared without anybody removing the index
//     by hand. It names each record that could not be read. It runs off the
//     supervisor's goroutine, before reconcile, so reconcile reads the index
//     as rebuilt.
//   - reconcile: `yoyo reconcile` from the supervisor's own binary, which
//     settles what interrupted runs left behind, converges the checkout and
//     the worktrees, and takes the stall reading. It is the one slow step, so
//     it runs beside the supervisor's looks at the children rather than
//     holding them up. A clean-up of one finished run that fails the same way
//     three passes in a row is handed to the development manager and tried
//     once a day after that (orchestrator, maintenancetasks.go).
//   - scratch: the scratch folders runs were given under the repository's
//     .git directory before scratch moved to the state directory, removed for
//     every run that has ended, and what was removed and left said
//     (oldscratch.go). Nothing makes a folder there any more, so after the
//     first pass on a build that carries the move this finds nothing, unless a
//     run still going then kept its folder. It runs after reconcile, on the
//     same goroutine, so a run reconcile settled is read as ended.
//   - leftovers: every process that started with a run's identifier, stopped
//     where nothing holds that run's lease, so nothing of its sessions or
//     checks is going; every process a run's record names as still running is
//     tried again, and goes from the record once it is gone; and a process
//     still running after three passes is reported to the development manager
//     once (leftovers.go). It runs after scratch, on the same goroutine, so a
//     run reconcile settled is read as settled.
//   - build-cache: the shared build cache the harness names for every run held
//     under execution.build_cache_limit_gib, oldest files first
//     (buildcache.go). It runs after scratch, on the same goroutine, ahead of
//     the tracker's steps so a long measurement does not put it off. Where an
//     hour passes without one, the supervisor takes one of its own.
//   - disk: how much of the disk the run checkouts, the scratch folders, the
//     run temporary folders, the tracker's store and the shared build cache
//     hold, measured at most once an hour and recorded with when each was
//     measured, for the health check's warning of low disk space (disk.go). A
//     folder whose measurement passes 30 seconds is recorded as at least what
//     was found. It runs after build-cache, so the cache's size is its trim's.
//   - launch-agent: the product's login launch agent written where it is
//     missing or stale, so the factory comes back after a restart
//     (launchagent.go, and launchd.Keep for the decision). Only on macOS, with
//     services turned on, where launchd has not turned it off, no person
//     declined it, neither the configuration nor the binary is under a
//     temporary folder, and fewer than three writes were made in the last 24
//     hours. It runs launchctl only to read which jobs are turned off, and
//     records each keeping in the supervision folder's launch-agent.json.
//   - cleanup: the work tracker's store cleaned up, once it has grown
//     services.maintenance.tracker_cleanup.grown_megabytes since the last
//     cleanup left it or that section's "every" has passed since then. bd
//     never reclaims the room its changes leave behind, and every tracker call
//     opens the whole store, so one nobody cleans up slows every call. It runs
//     after reconcile, on the same goroutine, so the pass's own tracker calls
//     are over before it starts. A store past the tracker_limits size bound is
//     also cleaned up every overBoundEvery. A due cleanup is put off while any
//     other process has the store open, and each postponement is recorded; once it
//     has waited busyPatience it starts beside them, since with every
//     developer slot busy the store may never be free, and bd's lock keeps
//     their calls whole (internal/beads, cleanup.go). It is stopped once it
//     has held the store for the section's max_hold, so no call waiting
//     behind it runs past its own limit. Being put off or stopped is a skip,
//     never a failure: the next pass tries again. Nothing before the cleanup or while
//     it holds the store lists or counts work items, which an oversized store
//     cannot answer in time; whether one is due is read from the store's size
//     on disk. Each cleanup that ran is recorded with when, the store's size
//     either side, its count of work items after it, or why that count could
//     not be taken, and how long it held the store; the latest is said on the
//     pass's line in `yoyo status`, with the store's size at the last pass. A cleanup that fails is a failure of the pass,
//     recorded, and the next cleanup waits until one is due; a count that
//     could not be taken is not. A cleanup recorded by an earlier build, which
//     counted either side, after which an item it held before was missing
//     still holds the cleanups back: the pass looks for those items again,
//     one by one, each time a cleanup is due, and cleanups resume on their
//     own once all of them are back.
//   - measure: the work tracker's store copied and measured on the
//     copy (internal/beads, storemeasure.go): its size and how much of it is
//     leftover data a cleanup takes back, how long a listing of open items, a
//     listing of ready items, and a read of one item take as it is and after
//     the cleanup, and whether a full export is the same after it. It runs
//     neither `bd compact` nor `bd flatten`, which the design on keeping the
//     store small dropped. On a second copy it
//     starts the tracker's server mode and records where the server listens,
//     whether a connection made under the developer sandbox's network rules
//     reaches it, and which writes grew the store over the last week; and it
//     counts the harness's own tracker calls over the hour before by caller,
//     from the log every process keeps. The live store is
//     only read, and only to copy it, while no other process has it open. It
//     runs after the cleanup, on the same goroutine, where none has been
//     recorded, a week after the last that finished, or a day after the last
//     that failed; it is recorded under the product's state, and its figures
//     are said in full on the step. It holds the pass up while it runs, for as
//     much as measureBound, which is why it is not taken more often. Each
//     records whether the listings as the store was are within the design's
//     ten second limit and for how many measurements in a row, the second in
//     a row being when the tracker read wait may be revisited, and whether the
//     store as it was is within its size limit on disk. Listings past their
//     limit make the store due a rebuild at the shrink step that follows.
//   - shrink: the live tracker store rebuilt from its own export, under
//     the design on keeping the store small
//     (docs/designs/tracker-store-size.md) (trackerrebuild.go). It runs after
//     the measurement, on the same goroutine, where the live store is past its
//     size limit on disk or the latest measurement on a copy, taken since the
//     store was last rebuilt, found its listings past their limit; deciding
//     reads the size from the disk and the listings from the measurement's
//     record, and lists or counts no work items. It rebuilds a copy first, compares what it
//     built with what it started from, and rebuilds the live store only where
//     every record was the same and the copy took no more than a minute. The
//     live rebuild holds the store for that long and every other tracker call
//     waits behind it; nothing waits for runs in flight and nothing holds new
//     runs. The store it replaced is kept for 14 days. A rebuild that did not
//     go ahead, or left the store past its limit, warns the development manager
//     once.
//   - limits: the live store's size on disk, and how long the harness's own
//     listings of open and ready work took over the hour before, against
//     services.maintenance.tracker_limits (trackerlimits.go). It asks the store
//     nothing, says the figures either way, and warns the development manager
//     once when either is past its bound.
//   - secrets: the tracker's export in the primary checkout, which is committed
//     to Git, read for whole keys and tokens (trackersecrets.go). Each found is
//     reported once, naming the item and the kind of secret and never the
//     value, so the credential can be replaced; nothing is edited. A key prefix
//     quoted in a note is not a key, and is not reported.
//   - item-moves: every unfinished work item's state compared with the one the
//     last pass read (itemmoves.go). A move the list of moves does not have is
//     reported to the architect once, until that report is handled.
//   - sandbox: the live checks of the installed provider's sandbox, each a real
//     session in a throwaway repository, judged by what it did
//     (sandboxchecks.go). It is taken once a day or when the installed version
//     changes, holds the pass up while it runs, and records each check on the
//     step. A failing check is reported to the development manager once for each
//     version and set of failing checks.
//   - rebuild: what the supervisor's rebuilder last came to — it builds the
//     binary on its own thirty-second look when the branch lands something the
//     binary is made of, so a deploy has a build to take up.
//   - restart-requests: the restarts program managers asked for, each answered
//     on the request with what the supervisor did.
//   - redeploy: the deployed build taken up. The parts are moved onto it by
//     the supervisor's own looks; what this step adds is the supervisor
//     itself, which re-executes into the build once this record is written.
//   - slack: `yoyo slack ensure`, as the supervisor's own look at the sink
//     already takes it every few seconds; the step records where it stands.
//   - release: a release the Lead Product Manager decided, cut and its tag
//     pushed under approvals.releases: automatic (internal/releasecut). Its
//     gates take the better part of an hour, so the cut runs beside the pass
//     rather than inside it: a pass starts one where none is under way, and the
//     pass that finds it finished records what it came to. While one is under
//     way the supervisor takes up no deployed build, because re-executing would
//     leave the cut's gates running with nothing to record them.
package maintain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/diskspace"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/releasecut"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/shutdown"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

// The step names, as the sweep record carries them.
const (
	StepProvider            = "provider"
	StepRunIndex            = "index"
	StepReconcile           = "reconcile"
	StepTrackerCleanup      = "cleanup"
	StepTrackerMeasure      = "measure"
	StepTrackerStoreRebuild = "shrink"
	StepTrackerLimits       = "limits"
	StepRebuild             = "rebuild"
	StepRestartRequests     = "restart-requests"
	StepRedeploy            = "redeploy"
	StepSlack               = "slack"
	StepRelease             = releasecut.StepName
)

const (
	// ReconcileTimeout bounds `yoyo reconcile`. It asks the forge about every
	// unsettled publication and waits a dropped connection out on its own
	// backoff, so it is given long enough to do that and no longer.
	ReconcileTimeout = 15 * time.Minute
	// maxOutputBytes bounds how much of a command's output one step's detail
	// carries. The whole of it is in the supervisor's log.
	maxOutputBytes = 1 << 10
	// StartedByMaintenance is what a `yoyo` this pass starts is marked as
	// started by.
	StartedByMaintenance = "the supervisor's maintenance pass"
	// measureEvery is how long after a measurement of the tracker's store that
	// finished the next is due, and measureRetry how long after one that failed.
	// A measurement copies the whole store and runs a cleanup over the copy, so
	// it is taken rarely; one that failed is tried again
	// sooner because its figures are what somebody is waiting on.
	measureEvery = 7 * 24 * time.Hour
	measureRetry = 24 * time.Hour
	// measureBound bounds one measurement, every call on the copy included.
	measureBound = 2 * time.Hour
)

// RunIndex is the index of the product's run records, rebuilt on every pass,
// and the records it could not read. It is satisfied by *runstate.Store.
type RunIndex interface {
	RebuildRunIndex() error
	UnreadableRuns() ([]runstate.Unreadable, error)
}

// Claims is where the pass records its cadence and its report: the sweep
// store every recurring task records in. It is satisfied by
// *runstate.SweepStore.
type Claims interface {
	Claim(ctx context.Context, task string, every time.Duration, now time.Time) (runstate.SweepClaim, error)
	Settle(ctx context.Context, task, problem string) (runstate.SweepClaim, error)
	Find(task string) (runstate.SweepClaim, bool, error)
	Append(recorded runstate.Sweep) error
}

// Outages is the product's record of the provider answering nobody. It is
// satisfied by *runstate.ProviderOutageStore.
type Outages interface {
	Standing() (runstate.ProviderOutage, bool, error)
}

// Requests is the log of program managers' restart requests. It is satisfied
// by *runstate.RestartRequestStore.
type Requests interface {
	Open() ([]runstate.RestartRequest, error)
	Answer(id, answer string, at time.Time) (runstate.RestartRequest, error)
}

// Rebuild is the supervisor's rebuilder as the pass reads it. It is satisfied
// by *supervise.Rebuilder.
type Rebuild interface {
	Standing() (string, bool)
}

// Host is the supervisor as the pass sees it. It is satisfied by
// *supervise.Supervisor, and every call on it is made on the supervisor's own
// goroutine.
type Host interface {
	ChildState(name config.ServiceName) (runstate.SupervisedChild, bool)
	Hosted(name config.ServiceName) string
	RunningBuild() string
	Deployed() string
	Moving() string
	TakeUp(into string) error
	AwaitTakeUp(why string)
	RestartOnRequest(ctx context.Context, name config.ServiceName, now time.Time) string
}

// TrackerStore is the work tracker's store as the cleanup step sees it. It is
// satisfied by beads.Client.
type TrackerStore interface {
	StoreSize() (string, int64, error)
	CleanUpStore(ctx context.Context, hold time.Duration) (beads.StoreCleanup, error)
	CleanUpStoreBeside(ctx context.Context, hold time.Duration) (beads.StoreCleanup, error)
	MissingItems(ctx context.Context, ids []string) ([]string, error)
}

// Cleanups is the record of each cleanup of the tracker's store that ran, and
// of each one that was due and put off. It is satisfied by
// *runstate.TrackerStoreCleanupStore.
type Cleanups interface {
	Read() (runstate.TrackerStoreCleanups, error)
	Record(runstate.TrackerStoreCleanup) error
	RecordPutOff(runstate.TrackerStoreCleanupPutOff) error
	PutOffsSince(since time.Time) (runstate.TrackerStoreCleanupPutOffs, error)
}

// StoreMeasurer measures the work tracker's store on a copy of it. It is
// satisfied by beads.Client.
type StoreMeasurer interface {
	MeasureStore(ctx context.Context, work *repowrite.PinnedRoot) (beads.StoreMeasurement, error)
}

// Measurements is the record of each measurement of the tracker's store, and
// where the copy is made. It is satisfied by
// *runstate.TrackerStoreMeasurementStore.
type Measurements interface {
	Read() (runstate.TrackerStoreMeasurements, error)
	Record(runstate.TrackerStoreMeasurement) error
	WorkDirectory() (*repowrite.PinnedRoot, error)
	Path() string
}

// Underway says what work in this process holds the move onto a deployed
// build back, in words that finish "it moves onto it", and nothing where none
// does. It is satisfied by *maincheck.Check.
type Underway interface {
	Underway() string
}

// Releaser is the release step: a decided release cut and its tag pushed. It
// is satisfied by *releasecut.Cutter.
type Releaser interface {
	Pass(ctx context.Context) runstate.SweepStep
}

// Pass is the supervisor's periodic pass over one product.
type Pass struct {
	Product domain.ProductID
	// Every is the cadence, from the services section.
	Every time.Duration
	// Program is the binary the supervisor is running, which is what
	// `reconcile` is run from, Config the configuration file it reads, and
	// Repository where it runs.
	Program    string
	Config     string
	Repository string
	// Environ is what reconcile is given, with the Slack variables already
	// taken out by whoever started the supervisor.
	Environ []string

	Claims   Claims
	Outages  Outages
	Requests Requests
	// Rebuild is the supervisor's rebuilder, and nil where the binary is not
	// built from this checkout; NoRebuild then says why.
	Rebuild   Rebuild
	NoRebuild string
	Host      Host
	Runner    execution.ProcessRunner
	// Moving, where wired, is read before each step that starts work: reconcile,
	// the live checks of the sandbox, and the release cut. While the state is
	// being moved to the new home the step is skipped, and where whether it is
	// cannot be read the step fails (heldForMove).
	Moving runstate.MovingReader
	// Release cuts a decided release, and is nil where nothing is wired to;
	// the step then says so.
	Release Releaser
	// MainCheck, where wired, is the run of the checks on main
	// (internal/maincheck), which holds the move onto a deployed build back
	// while a run is under way: the run is in this process, and a whole suite
	// outlasts the gap between two landings.
	MainCheck Underway
	// Tracker is the primary checkout's tracker store and Cleanups the record
	// of its cleanups; where either is nil the cleanup step says so. Cleanup is
	// when one is due and how long it may hold the store, and its zero value is
	// the configuration's default.
	Tracker        TrackerStore
	Cleanups       Cleanups
	TrackerCleanup config.TrackerCleanup
	// Measurer is the primary checkout's tracker store as the measuring step
	// copies it, and Measurements the record of its measurements; where either
	// is nil the step says so.
	Measurer     StoreMeasurer
	Measurements Measurements
	// Calls is the log of every tracker call the harness's processes made,
	// which the measurement counts by caller and the limits step reads the
	// listings' times from, and TrackerLimits the bounds that step holds the
	// store to; its zero value is the configuration's default.
	Calls         TrackerCalls
	TrackerLimits config.TrackerLimits
	// Rebuilder is the primary checkout's tracker store as the rebuilding step
	// rebuilds it, Rebuilds the record of each decision and where the replaced
	// stores are kept, and Reports where the warnings are filed; where
	// Rebuilder or Rebuilds is nil the step says so. RepositoryID and Build are
	// what a warning is attributed to.
	Rebuilder    StoreRebuilder
	Rebuilds     Rebuilds
	Reports      Reports
	RepositoryID string
	Build        string
	// WorkItems reads every work item and its state, ItemRuns is the run records
	// that date the states an item passed through, and ItemStates the states the
	// last pass read; where one is nil the item moves step says so.
	WorkItems  func(context.Context) *readmodel.WorkItemList
	ItemRuns   ItemRuns
	ItemStates ItemStates
	// RunIndex is the run records' index the pass rebuilds; where it is nil the
	// step says nothing is wired and the index is rebuilt only by the other
	// readers that rebuild it (runstate.Store.RebuildRunIndex).
	RunIndex RunIndex
	// Runs is the run records the scratch step reads to tell a run that
	// has ended from one still going, and to find the runs still going that
	// may hold the old build cache's path; where it is nil the step says so and
	// removes nothing.
	Runs RunRecords
	// BuildCache trims the shared build cache; where it is nil the step says so.
	BuildCache *BuildCache
	// Leftovers stops what runs with nothing going left running; where it is
	// nil the step says so.
	Leftovers *Leftovers
	// Disk is the record of how much of the disk the factory's folders hold,
	// and DiskFolders the folders measured into it: the run checkouts, the
	// scratch folders, and the run temporary folders (disk.go). Where Disk is
	// nil the step says so. DiskMeasureLimit bounds each folder's measurement,
	// and its zero value is DiskMeasureLimit.
	Disk             DiskMeasurements
	DiskFolders      []diskspace.Place
	DiskMeasureLimit time.Duration
	// TemporaryFolders clears what checks left in the harness's temporary
	// folders (checktemp.go); where it is nil the step says so.
	TemporaryFolders *TemporaryFolders
	// LaunchAgent keeps the product's login launch agent written; where it is
	// nil the step says so (launchagent.go).
	LaunchAgent *LaunchAgent
	// SandboxChecks opens the provider whose sandbox is checked; where it is nil
	// the step says so (sandboxchecks.go). SandboxTemporary is the harness's
	// temporary folder, and empty is the system's.
	SandboxChecks    OpenSandboxProvider
	SandboxTemporary string

	Now func() time.Time
	Log func(format string, args ...any)
	// RecordFailures files or clears the shared finding after recording a pass.
	RecordFailures func(context.Context) error

	// nextDue is when the cadence next fires, kept so a supervisor looking every
	// few seconds does not open the claim each time.
	nextDue time.Time
	// running is the pass under way: when it started, and where its reconcile
	// reports once it is done.
	running *underway
	last    *runstate.Sweep
	// releasing is the release cut under way beside the passes, and released
	// what one came to once a Wait collected it before a pass did.
	releasing *cutting
	released  *runstate.SweepStep
	// releaseHeld is why the pass under way started no release cut, where that
	// was the move to the new home, and nil otherwise.
	releaseHeld *runstate.SweepStep
	// cleanedUp is the latest cleanup of the tracker's store, for the pass's
	// line; cleanupsRead says the record has been read for it once.
	cleanedUp    *runstate.TrackerStoreCleanup
	cleanupsRead bool
	// storeSize is the tracker store's size as the last pass read it, for the
	// pass's line, and putOffSince since when a due cleanup has waited for the
	// store to be free, zero where none is waiting.
	storeSize     *storeReading
	storeSizeRead bool
	putOffSince   time.Time
	// lostLookedAt is when the pass last looked for the items a cleanup found
	// missing, so it looks once a cleanup interval rather than at every pass.
	lostLookedAt time.Time
	// limitsWarned is which of the tracker's limits the development manager was
	// last warned of being past, and empty once both are within them
	// (trackerlimits.go).
	limitsWarned string
	// secretsFiled is the fingerprint of every whole secret in the tracker's
	// export a report has been filed for, read from the report pile the first
	// time it is needed (trackersecrets.go).
	secretsFiled map[string]bool
	// sandboxReading is the newest reading of the live sandbox checks, for the
	// step and the pass's line; sandboxRead says the passes' records were read
	// for it, and sandboxUnread why they could not be. The three are the
	// supervisor's goroutine's.
	sandboxReading *runstate.SandboxReading
	sandboxRead    bool
	sandboxUnread  error
	// sandboxAttempt is the last round of those checks that could not be taken,
	// and sandboxFiled the fingerprint of every reading reported. Only the
	// goroutine a pass runs its steps on reads or writes them.
	sandboxAttempt *sandboxAttempt
	sandboxFiled   map[string]bool
}

type cutting struct {
	started time.Time
	done    chan runstate.SweepStep
}

type underway struct {
	started time.Time
	firing  int
	done    chan offGoroutine
}

// offGoroutine is what the pass does off the supervisor's goroutine: the run
// index rebuilt, then reconcile, then the old scratch folders under .git
// cleared, then what ended runs left running stopped, then the shared build cache trimmed, then what the factory holds on the disk measured, then the launch agent kept, then the tracker's cleanup, with the record of the cleanup where one ran,
// then the measurement of the tracker's store, then its rebuild, then the
// check of its limits, then the read of its export for secrets, then the
// work items' moves compared with the list, and then the live checks of the
// provider's sandbox.
type offGoroutine struct {
	indexed    runstate.SweepStep
	reconciled runstate.SweepStep
	oldScratch runstate.SweepStep
	leftovers  runstate.SweepStep
	temporary  runstate.SweepStep
	buildCache runstate.SweepStep
	disk       runstate.SweepStep
	agent      runstate.SweepStep
	cleaned    cleanedTracker
	measured   runstate.SweepStep
	rebuilt    runstate.SweepStep
	limits     runstate.SweepStep
	secrets    runstate.SweepStep
	itemMoves  runstate.SweepStep
	sandbox    runstate.SweepStep
}

// Name is how the pass is named in what the supervisor says, and Service the
// part of the product it is recorded as.
func (p *Pass) Name() string { return config.MaintenanceTaskName }

func (p *Pass) Service() config.ServiceName { return config.ServiceMaintenance }

// Describe is the pass's line in the supervisor's record: its cadence, and
// what the last pass came to.
func (p *Pass) Describe() string {
	said := fmt.Sprintf("every %s", p.every())
	if p.last != nil {
		said += fmt.Sprintf("; last pass at %s (%s)", p.last.StartedAt.UTC().Format(time.RFC3339), summarize(p.last.Steps))
	}
	if p.running != nil {
		said += fmt.Sprintf("; a pass has been under way since %s", p.running.started.UTC().Format(time.RFC3339))
	} else if !p.nextDue.IsZero() {
		said += fmt.Sprintf("; next at %s", p.nextDue.UTC().Format(time.RFC3339))
	}
	if cleanup := p.latestCleanup(); cleanup != nil {
		said += "; the tracker's store was last cleaned up " + cleanup.Says()
	}
	if p.storeSize == nil && p.Tracker != nil && !p.storeSizeRead {
		// Read once before the first pass has, so the line says it from the
		// start; each pass reads it afresh after that.
		p.storeSizeRead = true
		if _, size, err := p.Tracker.StoreSize(); err == nil {
			p.storeSize = &storeReading{size: size, at: p.now()}
		}
	}
	if p.storeSize != nil {
		said += fmt.Sprintf("; the tracker's store measured %s at %s", runstate.SayBytes(p.storeSize.size), local(p.storeSize.at))
	}
	if !p.sandboxRead && p.sandboxUnread == nil {
		p.loadSandboxReading()
	}
	if p.sandboxReading != nil {
		said += "; the sandbox checks were last " + p.sandboxReading.Says()
	}
	if !p.putOffSince.IsZero() {
		said += fmt.Sprintf("; a cleanup due since %s has been put off because other processes had the store open, and starts beside them from %s", local(p.putOffSince), local(p.putOffSince.Add(busyPatience)))
	}
	return said
}

// latestCleanup is the latest cleanup of the tracker's store, read from its
// record the first time it is asked for and kept from each pass after that.
func (p *Pass) latestCleanup() *runstate.TrackerStoreCleanup {
	if !p.cleanupsRead && p.Cleanups != nil {
		p.cleanupsRead = true
		if cleanups, err := p.Cleanups.Read(); err == nil {
			if latest, found := cleanups.Latest(); found {
				p.cleanedUp = &latest
			}
		}
	}
	return p.cleanedUp
}

// Look is the pass as a resident of the supervisor. On every tick it finishes
// a pass whose reconcile has come back, and begins one when the cadence has
// come round. It never returns an error: a pass that failed is a fact in the
// record, and the next pass looks at everything this one would have.
func (p *Pass) Look(ctx context.Context, now time.Time) {
	if p.running != nil {
		select {
		case done := <-p.running.done:
			p.finish(ctx, done)
		default:
		}
		return
	}
	if !p.due(now) {
		p.takeUpPromptly()
		return
	}
	claimed, err := p.Claims.Claim(ctx, config.MaintenanceTaskName, p.every(), now)
	if err != nil {
		var notDue runstate.SweepNotDueError
		if errors.As(err, &notDue) {
			p.nextDue = notDue.NextDue
			return
		}
		// Tried again at the next cadence rather than every tick, for the reason
		// a failed firing moves a recurring task's clock.
		p.nextDue = now.Add(p.every())
		p.log("the maintenance pass could not be claimed, so it was not taken: %v", err)
		return
	}
	p.nextDue = claimed.NextDue(p.every())
	p.running = &underway{started: now, firing: claimed.Firings, done: make(chan offGoroutine, 1)}
	p.log("maintenance pass %d starting", claimed.Firings)
	done := p.running.done
	p.loadSandboxReading()
	sandbox, sandboxUnread := p.sandboxReading, p.sandboxUnread
	go func() {
		work := offGoroutine{indexed: p.rebuildRunIndex()}
		work.reconciled = p.reconcile(ctx)
		work.oldScratch = p.clearOldScratch(ctx)
		work.leftovers = p.stopLeftovers(ctx)
		work.temporary = p.clearTemporaryFolders(ctx)
		work.buildCache = p.trimBuildCache(ctx)
		work.disk = p.measureDisk(ctx)
		work.agent = p.keepLaunchAgent(ctx)
		work.cleaned = p.cleanUpTracker(ctx)
		work.measured = p.measureTracker(ctx)
		work.rebuilt = p.rebuildTracker(ctx)
		work.limits = p.checkTrackerLimits()
		work.secrets = p.checkTrackerSecrets()
		work.itemMoves = p.checkItemMoves(ctx)
		work.sandbox = p.checkSandbox(ctx, sandbox, sandboxUnread)
		done <- work
	}()
	p.releaseHeld = nil
	if p.Release != nil && p.releasing == nil && p.released == nil {
		if held, step := p.heldForMove(StepRelease, "no release cut was started"); held {
			p.releaseHeld = &step
			return
		}
		// Beside the pass rather than inside it: see the package comment. It
		// touches nothing of the supervisor's.
		p.releasing = &cutting{started: now, done: make(chan runstate.SweepStep, 1)}
		done := p.releasing.done
		go func() { done <- p.Release.Pass(ctx) }()
	}
}

// Wait finishes the pass under way, blocking until its reconcile is back. It
// is for a test, and for nothing that holds the supervisor's looks.
func (p *Pass) Wait(ctx context.Context) {
	if p.releasing != nil {
		select {
		case released := <-p.releasing.done:
			p.releasing, p.released = nil, &released
		case <-ctx.Done():
			return
		}
	}
	if p.running == nil {
		return
	}
	select {
	case done := <-p.running.done:
		p.finish(ctx, done)
	case <-ctx.Done():
	}
}

// Last is the most recent pass this process recorded.
func (p *Pass) Last() (runstate.Sweep, bool) {
	if p.last == nil {
		return runstate.Sweep{}, false
	}
	return *p.last, true
}

// due reports whether the cadence has come round. It reads the durable claim
// once and then keeps the answer.
func (p *Pass) due(now time.Time) bool {
	if p.nextDue.IsZero() {
		claimed, found, err := p.Claims.Find(config.MaintenanceTaskName)
		if err != nil || !found {
			// A claim that cannot be read is answered by claiming, which refuses
			// on its own reading; a claim nobody made is a pass that is due.
			return true
		}
		p.nextDue = claimed.NextDue(p.every())
	}
	return !now.Before(p.nextDue)
}

// finish takes the steps that read and change the supervisor's account of its
// children, on its own goroutine, and records the pass.
func (p *Pass) finish(ctx context.Context, done offGoroutine) {
	started := p.running.started
	p.running = nil
	recorded := runstate.Sweep{
		SchemaVersion: runstate.SweepSchemaVersion,
		ProductID:     p.Product,
		Task:          config.MaintenanceTaskName,
		StartedAt:     started.UTC(),
	}
	recorded.Steps = append(recorded.Steps, p.provider())
	recorded.Steps = append(recorded.Steps, done.indexed)
	recorded.Steps = append(recorded.Steps, done.reconciled)
	recorded.Steps = append(recorded.Steps, done.oldScratch)
	recorded.Steps = append(recorded.Steps, done.leftovers)
	recorded.Steps = append(recorded.Steps, done.temporary)
	recorded.Steps = append(recorded.Steps, done.buildCache)
	recorded.Steps = append(recorded.Steps, done.disk)
	recorded.Steps = append(recorded.Steps, done.agent)
	recorded.Steps = append(recorded.Steps, done.cleaned.step)
	recorded.Steps = append(recorded.Steps, done.measured)
	recorded.Steps = append(recorded.Steps, done.rebuilt)
	recorded.Steps = append(recorded.Steps, done.limits)
	recorded.Steps = append(recorded.Steps, done.secrets)
	recorded.Steps = append(recorded.Steps, done.itemMoves)
	recorded.Steps = append(recorded.Steps, done.sandbox)
	if done.sandbox.SandboxReading != nil {
		p.sandboxReading = done.sandbox.SandboxReading
	}
	if done.cleaned.cleanup != nil {
		p.cleanedUp, p.cleanupsRead = done.cleaned.cleanup, true
	}
	if done.cleaned.size != nil {
		p.storeSize = done.cleaned.size
	}
	p.putOffSince = done.cleaned.putOffSince
	recorded.Steps = append(recorded.Steps, p.rebuild())
	recorded.Steps = append(recorded.Steps, p.restartRequests(ctx))
	// Collected before the redeploy is decided, so a cut that has just finished
	// does not hold a take-up back for a pass.
	release := p.release()
	redeploy, takeUp := p.redeploy()
	recorded.Steps = append(recorded.Steps, redeploy)
	recorded.Steps = append(recorded.Steps, p.slack())
	recorded.Steps = append(recorded.Steps, release)
	for index := range recorded.Steps {
		recorded.Steps[index].Detail = bounded(recorded.Steps[index].Detail)
		step := recorded.Steps[index]
		p.log("maintenance: %s: %s, %s", step.Name, step.Outcome, step.Detail)
	}

	recorded.EndedAt = p.now().UTC()
	recorded.Result = &sweep.Result{Status: sweep.StatusComplete, Summary: summarize(recorded.Steps)}
	recorded.Problem = bounded(failures(recorded.Steps))
	if err := p.Claims.Append(recorded); err != nil {
		p.log("the maintenance pass could not be recorded, so `yoyo sweeps` will not show it: %v", err)
	}
	if _, err := p.Claims.Settle(ctx, config.MaintenanceTaskName, recorded.Problem); err != nil {
		p.log("the maintenance pass's claim could not be settled: %v", err)
	}
	if p.RecordFailures != nil {
		if err := p.RecordFailures(ctx); err != nil {
			p.log("the product pass failure finding could not be recorded: %v", err)
		}
	}
	p.last = &recorded
	// Last, once the record that says so is written: the supervisor lets its
	// lease go at the end of this tick and re-executes into the build.
	if takeUp != "" {
		if err := p.Host.TakeUp(takeUp); err != nil {
			p.log("the deployed build %s was not taken up: %v", takeUp, err)
		}
	}
}

// release is what the release cut beside the passes came to, where it has
// finished, and that it is under way where it has not.
func (p *Pass) release() runstate.SweepStep {
	step := runstate.SweepStep{Name: StepRelease}
	if p.Release == nil {
		step.Outcome, step.Detail = runstate.StepSkipped, "no release cut is wired, so a decided release is cut by a person"
		return step
	}
	if p.released != nil {
		step, p.released = *p.released, nil
		return step
	}
	if p.releaseHeld != nil {
		return *p.releaseHeld
	}
	if p.releasing == nil {
		step.Outcome, step.Detail = runstate.StepSkipped, "no release cut is under way; the next pass starts one"
		return step
	}
	select {
	case released := <-p.releasing.done:
		p.releasing = nil
		return released
	default:
	}
	step.Outcome, step.Detail = runstate.StepSkipped, fmt.Sprintf("a release cut has been under way since %s; the pass that finds it finished records what it came to", p.releasing.started.UTC().Format(time.RFC3339))
	return step
}

// provider reads whether the provider is answering. The hold itself is the
// supervisor's, read from the same record wherever it would restart anything;
// this step is what puts the reading on the pass.
func (p *Pass) provider() runstate.SweepStep {
	step := runstate.SweepStep{Name: StepProvider}
	if p.Outages == nil {
		step.Outcome, step.Detail = runstate.StepSkipped, "no outage record is wired, so whether the provider is answering is not read"
		return step
	}
	outage, standing, err := p.Outages.Standing()
	switch {
	case err != nil:
		step.Outcome, step.Detail = runstate.StepFailed, fmt.Sprintf("whether the provider is answering could not be read: %v", err)
	case standing:
		step.Outcome, step.Detail = runstate.StepRan, outage.Says()+"; nothing is restarted while it stands"
	default:
		step.Outcome, step.Detail = runstate.StepRan, "answering"
	}
	return step
}

// rebuildRunIndex rebuilds the index of run records from every record and says
// which records could not be read. A record that will not read is not the
// step failing: the index holds it as unreadable, every listing names it, and
// the dashboard says it among the factory problems.
func (p *Pass) rebuildRunIndex() runstate.SweepStep {
	step := runstate.SweepStep{Name: StepRunIndex}
	if p.RunIndex == nil {
		step.Outcome, step.Detail = runstate.StepSkipped, "no run store is wired, so the index of run records is rebuilt only when a listing finds an entry it cannot read"
		return step
	}
	if err := p.RunIndex.RebuildRunIndex(); err != nil {
		step.Outcome, step.Detail = runstate.StepFailed, fmt.Sprintf("the index of run records could not be rebuilt: %v", err)
		return step
	}
	unreadable, err := p.RunIndex.UnreadableRuns()
	switch {
	case err != nil:
		step.Outcome, step.Detail = runstate.StepRan, fmt.Sprintf("the index of run records was rebuilt from every record; which records it could not read could not be listed: %v", err)
	case len(unreadable) == 0:
		step.Outcome, step.Detail = runstate.StepRan, "the index of run records was rebuilt from every record, and every record reads"
	default:
		says := make([]string, 0, len(unreadable))
		for _, record := range unreadable {
			says = append(says, record.Says())
		}
		step.Outcome, step.Detail = runstate.StepRan, fmt.Sprintf("the index of run records was rebuilt from every record; %d could not be read: %s", len(unreadable), strings.Join(says, "; "))
	}
	return step
}

// heldForMove reports whether the named step may start nothing because the
// state is being moved to the new home, and the step that says so: skipped for
// the move, and failed where whether there is one cannot be read.
func (p *Pass) heldForMove(name, notDone string) (bool, runstate.SweepStep) {
	step := runstate.SweepStep{Name: name}
	if p.Moving == nil {
		return false, step
	}
	moving, underway, err := p.Moving.Underway()
	switch {
	case err != nil:
		step.Outcome, step.Detail = runstate.StepFailed, fmt.Sprintf("%s, because whether the state is being moved to the new home could not be read: %v", notDone, err)
	case underway:
		step.Outcome, step.Detail = runstate.StepSkipped, notDone+", because "+moving.Says()
	default:
		return false, step
	}
	return true, step
}

// reconcile runs `yoyo reconcile` from the running binary. It is a subprocess
// rather than a call because the verb is the whole of the settlement — runs,
// publications, convergence, the stall reading — and a second copy of its
// wiring here would be a second reconcile to keep in step with the first. It
// runs off the supervisor's goroutine and touches nothing of the supervisor's.
//
// The process is marked as this pass's, so the verb does not record it as the
// operator settling runs by hand (execution.StartedByVariable).
func (p *Pass) reconcile(ctx context.Context) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepReconcile}
	if p.Runner == nil {
		step.Outcome, step.Detail = runstate.StepSkipped, "no process runner is wired, so nothing can be run"
		return step
	}
	if held, step := p.heldForMove(StepReconcile, "yoyo reconcile was not run"); held {
		return step
	}
	result, err := p.Runner.Run(ctx, execution.Command{
		Name:    p.Program,
		Args:    []string{"reconcile", "--config", p.Config},
		Dir:     p.Repository,
		Env:     execution.WithStartedBy(p.Environ, StartedByMaintenance),
		Timeout: ReconcileTimeout,
		// The verb hosts runs, and each developer session it starts is a process
		// group of its own that killing the verb would leave running with nothing
		// reading it. Asked to stop, it ends them and records how they ended.
		StopGrace: shutdown.KillAfter,
	}, nil)
	switch {
	case err != nil:
		step.Outcome, step.Detail = runstate.StepFailed, fmt.Sprintf("yoyo reconcile could not be run: %v", err)
	case result.Status != execution.ProcessSucceeded:
		step.Outcome, step.Detail = runstate.StepFailed, "yoyo reconcile "+describeResult(result)
	default:
		step.Outcome, step.Detail = runstate.StepRan, "yoyo reconcile "+describeResult(result)
	}
	return step
}

// cleanUpTracker cleans up the tracker's store where a cleanup is due, and
// records it where one ran and where one was due and put off. It runs off the
// supervisor's goroutine, after reconcile, and touches nothing of the
// supervisor's.
func (p *Pass) cleanUpTracker(ctx context.Context) cleanedTracker {
	step := runstate.SweepStep{Name: StepTrackerCleanup}
	if p.Tracker == nil || p.Cleanups == nil {
		step.Outcome, step.Detail = runstate.StepSkipped, "no tracker store is wired, so nothing is cleaned up"
		return cleanedTracker{step: step}
	}
	bounds := p.cleanupBounds()
	earlier, err := p.Cleanups.Read()
	if err != nil {
		step.Outcome, step.Detail = runstate.StepFailed, fmt.Sprintf("the record of earlier cleanups of the tracker's store could not be read, so whether one is due cannot be told: %v", err)
		return cleanedTracker{step: step}
	}
	store, size, err := p.Tracker.StoreSize()
	if err != nil {
		step.Outcome, step.Detail = runstate.StepFailed, fmt.Sprintf("the tracker's store could not be measured, so whether a cleanup is due cannot be told: %v", err)
		return cleanedTracker{step: step}
	}
	now := p.now()
	result := cleanedTracker{size: &storeReading{size: size, at: now}}
	due := cleanupDue(earlier, size, bounds, p.trackerLimits().StoreMegabytes, now)
	reason := due.reason
	if latest, found := earlier.Latest(); found && latest.Lost() {
		back, held := p.lookForMissing(ctx, latest, reason != "", bounds)
		if held != "" {
			step.Outcome, step.Detail = runstate.StepFailed, held
			if reason != "" {
				step.Detail += p.recordPutOff(runstate.TrackerStoreCleanupPutOff{Store: store, At: now, SizeBefore: size, SizeAfter: size, Reason: reason, Why: held})
			}
			result.step = step
			return result
		}
		reason += "; " + back
	}
	if reason == "" {
		step.Outcome, step.Detail = runstate.StepSkipped, due.notDue
		result.step = step
		return result
	}
	waited, beside, waitUnread := p.busyWait(earlier, due.since, now)
	clean := p.Tracker.CleanUpStore
	if beside {
		clean = p.Tracker.CleanUpStoreBeside
		reason += fmt.Sprintf("; it has waited since %s for no other process to have the store open, which is as long as the pass waits (%s), so it was started beside them", local(waited), busyPatience)
	}
	cleaned, err := clean(ctx, bounds.MaxHold.Duration())
	if err != nil && (!cleaned.Ran() || ctx.Err() != nil) {
		// Nothing was started, or the supervisor is stopping: there is no
		// cleanup to record, and the next pass is due one again.
		step.Outcome, step.Detail = runstate.StepFailed, fmt.Sprintf("the tracker's store (%s) was due a cleanup because %s, and it could not be cleaned up: %v", runstate.SayBytes(size), reason, err)
		result.step = step
		return result
	}
	if !cleaned.Ran() {
		if waited.IsZero() {
			waited = now
		}
		why := fmt.Sprintf("another process had the store open, which a cleanup would have kept waiting: %s; it has waited for the store to be free since %s, and the first pass from %s starts it beside them",
			beads.SayHolders(cleaned.Busy), local(waited), local(waited.Add(busyPatience)))
		if waitUnread != "" {
			why += "; how long it has waited could not be read from its record, so it is measured from now: " + waitUnread
		}
		step.Outcome, step.Detail = runstate.StepSkipped, fmt.Sprintf("the tracker's store (%s) is due a cleanup because %s, and it was put off: %s", runstate.SayBytes(size), reason, why)
		step.Detail += p.recordPutOff(runstate.TrackerStoreCleanupPutOff{Store: cleaned.Store, At: now, SizeBefore: size, SizeAfter: size, Reason: reason, Why: why, Busy: true})
		result.step, result.putOffSince = step, waited
		return result
	}
	record := runstate.TrackerStoreCleanup{
		Store:             cleaned.Store,
		StartedAt:         cleaned.StartedAt,
		Took:              cleaned.Took,
		SizeBefore:        cleaned.SizeBefore,
		SizeAfter:         cleaned.SizeAfter,
		Stopped:           cleaned.Stopped,
		Said:              cleaned.Said,
		Reason:            reason,
		ItemsAfter:        cleaned.ItemsAfter,
		ItemsCountedAfter: cleaned.Counted,
		ItemsNotCounted:   cleaned.NotCounted,
	}
	if len(cleaned.Beside) > 0 {
		record.Beside = beads.SayHolders(cleaned.Beside)
	}
	if err != nil {
		record.Failed = err.Error()
	}
	result.size = &storeReading{size: cleaned.SizeAfter, at: cleaned.StartedAt.Add(cleaned.Took)}
	recordFailure := ""
	if err := p.Cleanups.Record(record); err != nil {
		recordFailure = fmt.Sprintf("; it could not be recorded, so the next pass measures from the cleanup before it: %v", err)
	}
	besideSaid := ""
	if record.Beside != "" {
		besideSaid = ", started beside the processes that had it open: " + record.Beside
	}
	switch {
	case record.Failed != "":
		step.Outcome, step.Detail = runstate.StepFailed, fmt.Sprintf("the tracker's store was due a cleanup because %s, and the cleanup failed after holding the store for %s%s: %s; it is not tried again until the next cleanup is due, at %s or once the store has grown %d MB%s",
			reason, roundTook(cleaned.Took), besideSaid, record.Failed, local(cleaned.StartedAt.Add(bounds.Every.Duration())), bounds.GrownMegabytes, recordFailure)
	case cleaned.Stopped:
		step.Outcome, step.Detail = runstate.StepSkipped, fmt.Sprintf("the tracker's store was due a cleanup because %s, and the cleanup was stopped once it had held the store for %s, so that no other tracker call waits on it past its own limit: from %s to %s, holding the store for %s%s, %s; the next pass finishes it%s",
			reason, bounds.MaxHold, runstate.SayBytes(cleaned.SizeBefore), runstate.SayBytes(cleaned.SizeAfter), roundTook(cleaned.Took), besideSaid, record.SaysItems(), recordFailure)
	default:
		step.Outcome, step.Detail = runstate.StepRan, fmt.Sprintf("cleaned up the tracker's store, due because %s: from %s to %s, holding the store for %s%s, %s%s",
			reason, runstate.SayBytes(cleaned.SizeBefore), runstate.SayBytes(cleaned.SizeAfter), roundTook(cleaned.Took), besideSaid, record.SaysItems(), recordFailure)
		if recordFailure != "" {
			step.Outcome = runstate.StepFailed
		}
	}
	result.step, result.cleanup = step, &record
	return result
}

// cleanedTracker is what the cleanup step came to: its step, the cleanup it
// recorded where one ran, the store's size as last read, and since when a
// cleanup put off because the store was busy has waited.
type cleanedTracker struct {
	step        runstate.SweepStep
	cleanup     *runstate.TrackerStoreCleanup
	size        *storeReading
	putOffSince time.Time
}

// storeReading is the tracker store's size on disk and when it was read.
type storeReading struct {
	size int64
	at   time.Time
}

const (
	// overBoundEvery is how often a store past services.maintenance.tracker_limits'
	// size bound is cleaned up, however little it has grown; and busyPatience
	// is how long a due cleanup waits for no other process to have the store
	// open before it starts beside them. Together, with the pass's default
	// ten-minute cadence, a store past its bound has a cleanup start within
	// five and a half hours of the last, however busy every developer slot
	// keeps it. A cleanup reclaims what its history no longer reaches, which a
	// day of runs leaves plenty of, and holds every tracker call for at most
	// its max_hold, so four hours apart costs little.
	overBoundEvery = 4 * time.Hour
	busyPatience   = time.Hour
)

// busyWait is since when a due cleanup has waited for the store to be free,
// and whether it has waited busyPatience and so starts beside the processes
// holding it. The wait runs from the moment the cleanup fell due, where that is
// known, or from the first pass that put it off as busy since the last cleanup
// started, whichever is earlier: so a pass slower than the default cadence
// does not lengthen it. A record that cannot be read is said, and the wait is
// then measured from the moment it fell due alone.
func (p *Pass) busyWait(earlier runstate.TrackerStoreCleanups, dueSince, now time.Time) (since time.Time, beside bool, unread string) {
	since = dueSince
	var after time.Time
	if latest, found := earlier.Latest(); found {
		after = latest.StartedAt
	}
	putOffs, err := p.Cleanups.PutOffsSince(after)
	if err != nil {
		unread = err.Error()
	} else if first, found := putOffs.FirstBusy(); found && (since.IsZero() || first.At.Before(since)) {
		since = first.At
	}
	if since.IsZero() {
		return since, false, unread
	}
	return since, now.Sub(since) >= busyPatience, unread
}

// recordPutOff records a cleanup that was due and did not start, and says
// where that could not be done.
func (p *Pass) recordPutOff(putOff runstate.TrackerStoreCleanupPutOff) string {
	if err := p.Cleanups.RecordPutOff(putOff); err != nil {
		return fmt.Sprintf("; the postponement could not be recorded: %v", err)
	}
	return ""
}

// measureTracker measures the tracker's store on a copy of it where a
// measurement is due, and records it where one started. It runs off the
// supervisor's goroutine, after the cleanup, and touches nothing of the
// supervisor's.
func (p *Pass) measureTracker(ctx context.Context) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepTrackerMeasure}
	if p.Measurer == nil || p.Measurements == nil {
		step.Outcome, step.Detail = runstate.StepSkipped, "no measurement of the tracker's store is wired, so it is not measured"
		return step
	}
	earlier, err := p.Measurements.Read()
	if err != nil {
		step.Outcome, step.Detail = runstate.StepFailed, fmt.Sprintf("the record of earlier measurements of the tracker's store could not be read, so whether one is due cannot be told: %v", err)
		return step
	}
	if notDue := measurementDue(earlier, p.now()); notDue != "" {
		step.Outcome, step.Detail = runstate.StepSkipped, notDue
		return step
	}
	work, err := p.Measurements.WorkDirectory()
	if err != nil {
		step.Outcome, step.Detail = runstate.StepFailed, fmt.Sprintf("the directory the tracker's store is copied into to be measured could not be made: %v", err)
		return step
	}
	defer work.Close()
	bounded, cancel := context.WithTimeout(ctx, measureBound)
	measured, err := p.Measurer.MeasureStore(bounded, work)
	cancel()
	switch {
	case len(measured.Busy) > 0:
		step.Outcome, step.Detail = runstate.StepSkipped, fmt.Sprintf("the tracker's store is due to be measured, and it was not copied because another process had it open: %s; the next pass tries again", beads.SayHolders(measured.Busy))
		return step
	case measured.Moved != "":
		step.Outcome, step.Detail = runstate.StepSkipped, fmt.Sprintf("the tracker's store is due to be measured, and its copy was discarded because %s; the next pass tries again", measured.Moved)
		return step
	case measured.StartedAt.IsZero():
		step.Outcome, step.Detail = runstate.StepFailed, fmt.Sprintf("the tracker's store is due to be measured, and it could not be copied: %v", err)
		return step
	}
	record := runstate.TrackerStoreMeasurement{Measurement: measured, Callers: p.countCalls(measured.StartedAt)}
	if err != nil {
		record.Failed = err.Error()
	}
	if last, found := earlier.Latest(); found {
		before, beforeFound := last.Measurement.Stage(beads.StageAsItIs)
		now, nowFound := measured.Stage(beads.StageAsItIs)
		if beforeFound && nowFound && before.Size > 0 && now.Size > 0 {
			record.Grew = &runstate.StoreGrew{Since: last.StartedAt(), From: before.Size, To: now.Size}
		}
	}
	record.Listings = listingLimit(record, earlier)
	record.Size = sizeLimit(measured, p.trackerLimits())
	recordFailure := ""
	if err := p.Measurements.Record(record); err != nil {
		recordFailure = fmt.Sprintf("; it could not be recorded, so the next pass measures it again: %v", err)
	} else {
		recordFailure = "; recorded in " + p.Measurements.Path()
	}
	step.Outcome, step.Detail = runstate.StepRan, "measured the tracker's store on a copy of it "+record.Says()+recordFailure
	if record.Failed != "" || record.StageFailed() || !record.ExportsUnchanged() || strings.HasPrefix(recordFailure, "; it could not") {
		step.Outcome = runstate.StepFailed
	}
	return step
}

// listingLimit is how the measurement's listings of open and ready items, as
// the store was, stood against rebuildListingLimit, counting the measurements
// before it in a row that were within it too; nil where it did not time both.
// The earlier ones are judged from their own stages, so a measurement recorded
// before this was kept counts as well.
func listingLimit(measured runstate.TrackerStoreMeasurement, earlier runstate.TrackerStoreMeasurements) *runstate.ListingLimit {
	within, timed := listedAsItIsWithin(measured)
	if !timed {
		return nil
	}
	limit := &runstate.ListingLimit{Limit: rebuildListingLimit, Within: within}
	if !within {
		return limit
	}
	limit.InARow = 1
	for index := len(earlier) - 1; index >= 0; index-- {
		within, timed := listedAsItIsWithin(earlier[index])
		if !timed {
			continue
		}
		if !within {
			break
		}
		limit.InARow++
	}
	return limit
}

// sizeLimit is how the store's size, as the copy measured it before anything
// ran on it, stood against services.maintenance.tracker_limits.store_megabytes;
// nil where the measurement did not measure it. The rebuild step that follows
// reads the live store's own size on disk, so a store past its limit is due a
// rebuild at this pass whatever this records; this is the weekly figure kept
// beside the listings' times.
func sizeLimit(measured beads.StoreMeasurement, limits config.TrackerLimits) *runstate.SizeLimit {
	stage, found := measured.Stage(beads.StageAsItIs)
	if !found || stage.Size <= 0 {
		return nil
	}
	limit := int64(limits.StoreMegabytes) << 20
	return &runstate.SizeLimit{Size: stage.Size, Limit: limit, Within: stage.Size <= limit}
}

// listedAsItIsWithin reports whether a measurement timed both listings as the
// store was, and whether both finished within rebuildListingLimit. A listing
// that failed, which is how one that ran out of time is recorded, is past it.
func listedAsItIsWithin(measured runstate.TrackerStoreMeasurement) (within, timed bool) {
	stage, found := measured.Measurement.Stage(beads.StageAsItIs)
	if !found || stage.Failed != "" {
		return false, false
	}
	within = true
	for _, name := range []string{beads.ReadOpenListing, beads.ReadReadyListing} {
		listing, found := stage.Read(name)
		if !found {
			return false, false
		}
		if listing.Failed != "" || listing.Took > rebuildListingLimit {
			within = false
		}
	}
	return within, true
}

// measurementDue is why no measurement of the tracker's store is due and when
// the next is, and empty where one is due.
func measurementDue(earlier runstate.TrackerStoreMeasurements, now time.Time) string {
	last, found := earlier.Latest()
	if !found {
		return ""
	}
	wait, said := measureEvery, "finished"
	if last.Failed != "" || !last.Measurement.Measured() {
		wait, said = measureRetry, "failed"
	}
	next := last.StartedAt().Add(wait)
	if !now.Before(next) {
		return ""
	}
	return fmt.Sprintf("the tracker's store was last measured at %s, and that measurement %s; the next is due at %s", local(last.StartedAt()), said, local(next))
}

// lookForMissing looks for the items a cleanup found missing, where a cleanup
// is due and the pass has not looked within the cleanup interval, reading each
// item on its own rather than listing the store (beads.Client.MissingItems),
// and says
// either that they are all back, which lets the cleanup run, or why the store
// is still held from cleanups. A cleanup after which items are missing may have
// lost them, so no other cleanup runs over the store while any is; the hold
// ends on its own once every one of them is found again, so no person has to
// release it.
func (p *Pass) lookForMissing(ctx context.Context, lost runstate.TrackerStoreCleanup, due bool, bounds config.TrackerCleanup) (back, held string) {
	said := fmt.Sprintf("the tracker's store is not cleaned up: its last cleanup, at %s, held %s, so it may have lost them, and no cleanup runs while any of them is missing", local(lost.StartedAt), lost.SaysItems())
	ending := "cleanups resume on their own once every one of them is back in the store"
	now := p.now()
	if !due || (!p.lostLookedAt.IsZero() && now.Sub(p.lostLookedAt) < bounds.Every.Duration()) {
		next := lost.StartedAt.Add(bounds.Every.Duration())
		if !p.lostLookedAt.IsZero() {
			next = p.lostLookedAt.Add(bounds.Every.Duration())
		}
		return "", fmt.Sprintf("%s; the pass looks for them again when the next cleanup is due, at %s, and %s", said, local(next), ending)
	}
	p.lostLookedAt = now
	still, err := p.Tracker.MissingItems(ctx, lost.Missing)
	if err != nil {
		return "", fmt.Sprintf("%s; the pass looked for them and could not read the store: %v; it looks again at %s, and %s", said, err, local(now.Add(bounds.Every.Duration())), ending)
	}
	if len(still) > 0 {
		return "", fmt.Sprintf("%s; the pass looked for them at %s and %s is still missing; it looks again at %s, and %s", said, local(now), runstate.SayIdentifiers(still), local(now.Add(bounds.Every.Duration())), ending)
	}
	// Looked for again at the next pass where this one does not get to run the
	// cleanup, since nothing records that they were found.
	p.lostLookedAt = time.Time{}
	return fmt.Sprintf("the items its last cleanup, at %s, found missing (%s) are all in the store again", local(lost.StartedAt), runstate.SayIdentifiers(lost.Missing)), ""
}

// dueCleanup is whether a cleanup is due: why, where it is, and since when where that
// is known; or why not and when it will be.
type dueCleanup struct {
	reason, notDue string
	since          time.Time
}

// cleanupDue says why a cleanup of a store of size bytes is due, or, where
// none is, why not and when one will be. boundMegabytes is the size bound the
// store is held to (services.maintenance.tracker_limits.store_megabytes): a
// store past it is cleaned up every overBoundEvery.
func cleanupDue(earlier runstate.TrackerStoreCleanups, size int64, bounds config.TrackerCleanup, boundMegabytes int, now time.Time) dueCleanup {
	last, found := earlier.LastFinished()
	if !found {
		return dueCleanup{reason: "the harness has never finished cleaning it up"}
	}
	every := bounds.Every.Duration()
	grownBound := int64(bounds.GrownMegabytes) << 20
	sizeBound := int64(boundMegabytes) << 20
	grown := size - last.SizeAfter
	since := now.Sub(last.StartedAt)
	if since >= every {
		return dueCleanup{reason: fmt.Sprintf("its last cleanup, at %s, was more than %s ago", local(last.StartedAt), bounds.Every), since: last.StartedAt.Add(every)}
	}
	if grown >= grownBound {
		return dueCleanup{reason: fmt.Sprintf("it has grown %s since its last cleanup left it at %s, past the %d MB bound", runstate.SayBytes(grown), runstate.SayBytes(last.SizeAfter), bounds.GrownMegabytes)}
	}
	over := sizeBound > 0 && size > sizeBound
	if over && since >= overBoundEvery {
		fell := dueCleanup{reason: fmt.Sprintf("it is %s, past its %d MB size bound, and its last cleanup, at %s, was more than %s ago", runstate.SayBytes(size), boundMegabytes, local(last.StartedAt), config.Duration(overBoundEvery))}
		if last.SizeAfter > sizeBound {
			// It was past the bound once that cleanup ended, so it fell due as the
			// interval ran out; otherwise when it passed the bound is not known.
			fell.since = last.StartedAt.Add(overBoundEvery)
		}
		return fell
	}
	said := fmt.Sprintf("the tracker's store is %s", runstate.SayBytes(size))
	if grown > 0 {
		said += fmt.Sprintf(", %s more than its last cleanup at %s left it", runstate.SayBytes(grown), local(last.StartedAt))
	} else {
		said += fmt.Sprintf(", no more than its last cleanup at %s left it", local(last.StartedAt))
	}
	if last.Failed != "" {
		said += fmt.Sprintf("; that cleanup failed: %s", last.Failed)
	}
	next := last.StartedAt.Add(every)
	if over {
		next = last.StartedAt.Add(overBoundEvery)
		said += fmt.Sprintf(", past its %d MB size bound", boundMegabytes)
	}
	return dueCleanup{notDue: fmt.Sprintf("%s; the next cleanup is due at %s, or sooner once it has grown %d MB", said, local(next), bounds.GrownMegabytes)}
}

// cleanupBounds is the configured cleanup, with the default standing for each
// bound left at zero.
func (p *Pass) cleanupBounds() config.TrackerCleanup {
	bounds, defaults := p.TrackerCleanup, config.DefaultTrackerCleanup()
	if bounds.Every <= 0 {
		bounds.Every = defaults.Every
	}
	if bounds.GrownMegabytes <= 0 {
		bounds.GrownMegabytes = defaults.GrownMegabytes
	}
	if bounds.MaxHold <= 0 {
		bounds.MaxHold = defaults.MaxHold
	}
	return bounds
}

func local(moment time.Time) string {
	return moment.Local().Format("2006-01-02 15:04 MST")
}

func roundTook(took time.Duration) string {
	if took < time.Minute {
		return fmt.Sprintf("%.1f seconds", took.Seconds())
	}
	return took.Round(time.Second).String()
}

// rebuild is what the supervisor's rebuilder last came to.
func (p *Pass) rebuild() runstate.SweepStep {
	step := runstate.SweepStep{Name: StepRebuild}
	if p.Rebuild == nil {
		reason := p.NoRebuild
		if reason == "" {
			reason = "the supervisor has no rebuilder"
		}
		step.Outcome, step.Detail = runstate.StepSkipped, reason
		return step
	}
	standing, failed := p.Rebuild.Standing()
	switch {
	case standing == "":
		step.Outcome, step.Detail = runstate.StepSkipped, "the rebuilder has not looked at the checkout yet"
	case failed:
		step.Outcome, step.Detail = runstate.StepFailed, standing
	default:
		step.Outcome, step.Detail = runstate.StepRan, standing
	}
	return step
}

// restartRequests answers every open request a program manager made, each
// with what the supervisor did about it.
func (p *Pass) restartRequests(ctx context.Context) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepRestartRequests}
	if p.Requests == nil {
		step.Outcome, step.Detail = runstate.StepSkipped, "no restart request log is wired"
		return step
	}
	open, err := p.Requests.Open()
	if err != nil {
		step.Outcome, step.Detail = runstate.StepFailed, fmt.Sprintf("the restart requests could not be read: %v", err)
		return step
	}
	if len(open) == 0 {
		step.Outcome, step.Detail = runstate.StepSkipped, "no program manager has an open restart request"
		return step
	}
	var said []string
	var failed bool
	for _, request := range open {
		answer := p.Host.RestartOnRequest(ctx, request.Part, p.now())
		if _, err := p.Requests.Answer(request.ID, answer, p.now()); err != nil {
			failed = true
			said = append(said, fmt.Sprintf("%s (%s asked for the %s): %s, and the answer could not be recorded: %v", request.ID, request.Agent, request.Part, answer, err))
			continue
		}
		said = append(said, fmt.Sprintf("%s (%s asked for the %s): %s", request.ID, request.Agent, request.Part, answer))
	}
	step.Outcome, step.Detail = runstate.StepRan, strings.Join(said, "; ")
	if failed {
		step.Outcome = runstate.StepFailed
	}
	return step
}

// redeploy is the deployed build taken up. The parts are moved onto it by the
// supervisor's own looks, one at a time and never in the middle of what one is
// doing; the scheduler takes it up itself between the runs it hosts; and the
// supervisor, which nothing else moves, re-executes into it once this pass is
// recorded. It returns the build to take up, and nothing where there is none.
func (p *Pass) redeploy() (runstate.SweepStep, string) {
	step := runstate.SweepStep{Name: StepRedeploy}
	deployed, running := p.Host.Deployed(), p.Host.RunningBuild()
	var parts []string
	for _, name := range config.ServiceNames {
		state, known := p.Host.ChildState(name)
		if known && state.Redeploy != "" {
			parts = append(parts, fmt.Sprintf("the %s is %s", name, state.Redeploy))
		}
	}
	switch {
	case deployed == "":
		step.Outcome, step.Detail = runstate.StepSkipped, "which build the binary on disk is could not be read, so nothing is taken up"
		return step, ""
	case running == "":
		step.Outcome, step.Detail = runstate.StepSkipped, "the supervisor's own build carries no revision, so whether it is behind the binary on disk cannot be told"
		return step, ""
	case running == deployed && len(parts) == 0:
		step.Outcome, step.Detail = runstate.StepSkipped, fmt.Sprintf("every part is on the deployed build %s; nothing to take up", short(deployed))
		return step, ""
	case running == deployed:
		step.Outcome, step.Detail = runstate.StepRan, strings.Join(parts, "; ")
		return step, ""
	}
	behind := fmt.Sprintf("the supervisor is on build %s, behind the deployed %s", short(running), short(deployed))
	if wait := p.takeUpWait(); wait != "" {
		p.Host.AwaitTakeUp(wait)
		parts = append([]string{fmt.Sprintf("%s, and it moves onto it %s", behind, wait)}, parts...)
		step.Outcome, step.Detail = runstate.StepSkipped, strings.Join(parts, "; ")
		return step, ""
	}
	parts = append([]string{behind + "; it re-executes into the deployed build once this pass is recorded, leaving every part running to be reattached"}, parts...)
	step.Outcome, step.Detail = runstate.StepRan, strings.Join(parts, "; ")
	return step, deployed
}

// takeUpWait is what holds the supervisor back from re-executing into the
// deployed build, in words that finish "it moves onto it", and nothing where
// nothing does: a release cut under way beside the passes, the provider guard,
// or a part the supervisor is itself moving or starting again.
func (p *Pass) takeUpWait() string {
	if p.releasing != nil {
		// A cut that has finished holds nothing back; what it came to is kept for
		// the next pass to record.
		select {
		case released := <-p.releasing.done:
			p.releasing, p.released = nil, &released
		default:
		}
	}
	if p.releasing != nil {
		return fmt.Sprintf("%s%s has finished", runstate.TakeUpWaitRelease, runstate.LocalStamp(p.releasing.started))
	}
	if p.released != nil {
		// A finished cut not yet recorded would be lost from the pass log by a
		// re-execution now; the next pass records it and takes the build up.
		return "once the next maintenance pass has recorded the release cut that has finished"
	}
	if p.MainCheck != nil {
		if wait := p.MainCheck.Underway(); wait != "" {
			return wait
		}
	}
	if held := p.hold(); held != "" {
		return "once nothing holds restarts back; nothing is restarted while " + held
	}
	if moving := p.Host.Moving(); moving != "" {
		return fmt.Sprintf("once the %s has settled", moving)
	}
	return ""
}

// takeUpPromptly is the supervisor's own move onto a deployed build, made at the
// first look nothing holds it back rather than at the end of the next pass,
// which is up to the pass's cadence away and then as long as the pass takes.
// It is taken only between passes, so no pass is left half-done by the
// re-execution; a pass that is due takes the build up itself once it is
// recorded. Where something holds it back, what that is goes on the
// supervisor's record, which is how `yoyo status` says it.
func (p *Pass) takeUpPromptly() {
	deployed, running := p.Host.Deployed(), p.Host.RunningBuild()
	if deployed == "" || running == "" || deployed == running {
		p.Host.AwaitTakeUp("")
		return
	}
	wait := p.takeUpWait()
	p.Host.AwaitTakeUp(wait)
	if wait != "" {
		return
	}
	if err := p.Host.TakeUp(deployed); err != nil {
		p.Host.AwaitTakeUp(fmt.Sprintf("once it can; it was refused at its last look: %v", err))
		return
	}
	p.log("the supervisor is on build %s, behind the deployed %s, and nothing holds it back, so it re-executes into the deployed build now rather than at the end of the next maintenance pass", short(running), short(deployed))
}

// slack is where the sink stands: `yoyo slack ensure`, which the supervisor's
// own look at the sink already takes every few seconds — lease-checked, from
// this product's own stored tokens, nothing done while one is running.
func (p *Pass) slack() runstate.SweepStep {
	step := runstate.SweepStep{Name: StepSlack}
	sink, known := p.Host.ChildState(config.ServiceSlack)
	if !known {
		step.Outcome, step.Detail = runstate.StepSkipped, "the sink is "+p.Host.Hosted(config.ServiceSlack)
		return step
	}
	switch sink.State {
	case runstate.ChildRunning:
		detail := "running"
		if sink.PID > 0 {
			detail = fmt.Sprintf("running as pid %d", sink.PID)
		}
		step.Outcome, step.Detail = runstate.StepRan, detail+"; the supervisor's own look keeps it up, which is `yoyo slack ensure` taken every few seconds"
	case runstate.ChildDown:
		step.Outcome, step.Detail = runstate.StepRan, "down, and the supervisor is starting it again: "+sink.Reason
	case runstate.ChildDegraded:
		step.Outcome, step.Detail = runstate.StepFailed, "degraded, and the supervisor has stopped restarting it: "+sink.Reason
	default:
		step.Outcome, step.Detail = runstate.StepSkipped, fmt.Sprintf("%s: %s", sink.State, sink.Reason)
	}
	return step
}

// hold is the provider guard as the redeploy step says it; the supervisor's
// TakeUp refuses on the same reading.
func (p *Pass) hold() string {
	if p.Outages == nil {
		return ""
	}
	outage, standing, err := p.Outages.Standing()
	if err != nil {
		return fmt.Sprintf("whether the provider is answering could not be read (%v)", err)
	}
	if standing {
		return outage.Says()
	}
	return ""
}

func (p *Pass) every() time.Duration {
	if p.Every > 0 {
		return p.Every
	}
	return config.DefaultMaintenanceInterval
}

func (p *Pass) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *Pass) log(format string, args ...any) {
	if p.Log != nil {
		p.Log(format, args...)
	}
}

// summarize is the pass in a sentence: how many steps ran, were skipped, and
// failed.
func summarize(steps []runstate.SweepStep) string {
	ran, skipped, failed := 0, 0, 0
	for _, step := range steps {
		switch step.Outcome {
		case runstate.StepRan:
			ran++
		case runstate.StepSkipped:
			skipped++
		case runstate.StepFailed:
			failed++
		}
	}
	return fmt.Sprintf("%d step(s) ran, %d skipped, %d failed", ran, skipped, failed)
}

// failures is what went wrong, for the record's problem and the claim's, and
// empty on a pass in which nothing did.
func failures(steps []runstate.SweepStep) string {
	var said []string
	for _, step := range steps {
		if step.Outcome == runstate.StepFailed {
			said = append(said, step.Name+": "+step.Detail)
		}
	}
	return strings.Join(said, "; ")
}

// describeResult is a command's ending in a line: its status and the tail of
// what it said, bounded.
func describeResult(result execution.ProcessResult) string {
	output := strings.TrimSpace(result.Stdout)
	said := fmt.Sprintf("exited %d", result.ExitCode)
	if result.Status != execution.ProcessSucceeded {
		if stderr := strings.TrimSpace(result.Stderr); stderr != "" {
			output = stderr
		}
		said = fmt.Sprintf("ended %s, exit %d", result.Status, result.ExitCode)
	}
	if output == "" {
		return said
	}
	return said + ": " + tail(output, maxOutputBytes)
}

func short(revision string) string {
	if len(revision) > 12 {
		return revision[:12]
	}
	return revision
}

// tail folds output onto one line and keeps its end, which is where a command
// says how it came out, never cutting mid-character.
func tail(text string, limit int) string {
	folded := strings.Join(strings.Fields(text), " ")
	if len(folded) <= limit {
		return folded
	}
	cut := folded[len(folded)-limit:]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[1:]
	}
	return "…" + strings.TrimSpace(cut)
}

// bounded keeps a detail inside what the record accepts.
func bounded(text string) string {
	if len(text) <= runstate.MaxSweepTextBytes {
		return text
	}
	return oneline.Fold(text, runstate.MaxSweepTextBytes-len(oneline.Marker))
}
