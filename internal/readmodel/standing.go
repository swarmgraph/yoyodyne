// Package readmodel is the one server-side derivation the operator surfaces
// project. Nothing here renders for a particular surface and nothing here
// writes: it reads the durable records the harness already keeps and says what
// they mean, so that a number the CLI reports and the same number a channel
// reports cannot disagree.
//
// What it answers first is the standing question — where does the harness stand
// right now — in the four lines the operator ratified:
//
//	Running        the developer runs in flight, each with item, phase, elapsed, spend
//	Working        the persona conversations with a turn in flight
//	Not startable  each admitted item nothing will pull, with the refusal that stops it
//	Needs a human  what is waiting on a person, and whose move it is
//
// The lines are a contract rather than a layout. Every one of them is printed
// on every reading, because the failure they exist to end is silence: an
// operator who sees nothing cannot tell a quiet machine from a dead one, and
// four lines that are sometimes absent are four lines nobody can rely on. A
// line with nothing in it says "nothing", and a line whose source could not be
// read says that instead — never "nothing", which would be the confident
// emptiness every report in this harness is written to avoid.
//
// There is no fifth line and no residual category. Work that is admitted, has a
// free slot, and is held back by nothing is startable and is about to be
// started, so it is named in the not-startable line's own count of the backlog
// rather than in a bucket for whatever was left over: a residual category is
// where the states nobody thought about go to be invisible.
//
// # Where the answers come from
//
// Each line reads the truest record for it and nothing else. The runs come from
// durable run state, the conversations from the conversation records and the
// advisory hold that is the only thing that actually knows a turn is in flight
// — observed rather than taken, so that reading the status never costs the
// operator the conversation it describes — the refusals from the queue's own
// account of what holds each entry back, and the attention conditions from the
// switches, directives, proposals, and unsettled runs the harness records as it
// goes. Nothing is read from a session's memory of what it has already tried:
// that is a fact about one process rather than about the product, and an item
// passed over because a watch session remembers failing at it is an item this
// says nothing about.
package readmodel

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/developerslot"
	"github.com/mason-bryant/yoyodyne/internal/directive"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/protectedpath"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/teamclaim"
	"github.com/mason-bryant/yoyodyne/internal/triage"
	"github.com/mason-bryant/yoyodyne/internal/workref"
)

// backlogStatuses are the tracker slices the admitted work is assembled from.
// They are the queue's own, because the queue this describes has to be the queue
// that is actually pulled from.
var backlogStatuses = backlog.AdmittedStatuses()

// maxRefusalBytes bounds one refusal as this renders it. A parking reason and a
// directive are prose somebody wrote at whatever length they wanted, and this is
// a status line.
//
// It binds every surface, and the strictest requirement on it is not this one's.
// A terminal prints a refusal when somebody asks for it; the channel heartbeat
// says the same words again every hour while a state stands, which is a line
// that has to stay a line or become the thing people mute. Raising this would
// lengthen that message too, so it is raised for both surfaces or for neither.
const maxRefusalBytes = 160

// Runs is the durable run state the standing status reads. It reads and never
// adopts: what is in flight and what is unsettled are both questions about runs
// other processes own, and answering them is not acting on one.
//
// Recorded is every run, and it is read for the one question the other two
// listings cannot answer: which promotions the forge has not published. A run
// settled after a dropped merge owes no step and is not in flight, and its
// publication is still not on the remote.
//
// It is satisfied by *runstate.Store.
type Runs interface {
	Incomplete() ([]runstate.State, error)
	Outstanding() ([]runstate.State, error)
	Recorded() ([]runstate.State, error)
	Price(workItemID string) (runstate.ItemPrice, error)
}

// KeptCheckouts lists the finished runs whose checkout the harness left
// standing because it holds files nothing else has. It is an optional
// capability of Runs, satisfied by *runstate.Store: a reading over runs that
// cannot answer it names none.
type KeptCheckouts interface {
	KeptCheckouts() ([]runstate.State, error)
}

// UnendedDecisions lists the repairs and re-runs the development manager
// decided that ended none of the three ways a decision the harness carries out
// ends (runstate.Store.UnendedDecisions). It is an optional capability of Runs,
// satisfied by *runstate.Store: a reading over runs that cannot answer it names
// none.
type UnendedDecisions interface {
	UnendedDecisions(now time.Time) ([]runstate.UnendedDecision, error)
}

// LeftRunning lists the runs, ended or not, the harness last found a process
// still running for. It is an optional capability of Runs, satisfied by
// *runstate.Store: a reading over runs that cannot answer it names none.
type LeftRunning interface {
	LeftRunning() ([]runstate.State, error)
}

// LeftRunProcess is one process a run left running, under the run.
type LeftRunProcess struct {
	RunID      string `json:"run_id"`
	WorkItemID string `json:"work_item_id"`
	PID        int    `json:"pid"`
	// Says is the line every surface shows for it
	// (execution.LeftProcess.Describe).
	Says string `json:"says"`
}

// readLeftProcesses is every process the runs on record were last found to
// have left running, by run and then by process number.
func readLeftProcesses(sources Sources) ([]LeftRunProcess, string) {
	lister, ok := sources.Runs.(LeftRunning)
	if !ok {
		return nil, ""
	}
	states, err := lister.LeftRunning()
	if err != nil {
		return nil, fmt.Sprintf("the processes runs left running could not be read: %v", err)
	}
	var left []LeftRunProcess
	for _, state := range states {
		for _, process := range state.LeftProcesses {
			left = append(left, LeftRunProcess{RunID: state.RunID, WorkItemID: state.WorkItemID, PID: process.PID, Says: process.Describe()})
		}
	}
	return left, ""
}

// RunPresence is whether a process can be found behind a run in flight, asked
// without taking anything. It is an optional capability of Runs rather than a
// member of it: every store the harness wires satisfies it, and a reading over
// runs that cannot answer it reads every run as having a process, which is what
// every reading did before it could be asked. It is satisfied by
// *runstate.Store.
type RunPresence interface {
	Presence(state runstate.State, quiet time.Duration, now time.Time) (runstate.RunPresence, error)
}

// RunStops reads the stop somebody recorded on a run, from beside the run where
// it is written (runstate.Store.StopRequested). Every wired store satisfies it;
// a reading over runs that cannot answer it says no run is stopping.
type RunStops interface {
	StopRequested(runID string) (runstate.StopRequest, bool, error)
}

// RunSlots reads whether a run in flight holds a developer slot by the rule the
// reservation and the scheduler count by: a run whose worker's process is gone
// holds none (runstate.Store.HoldsDeveloperSlotNow). Every wired store
// satisfies it; readings over fixtures may omit it, and then a run in flight
// is counted by its record alone.
type RunSlots interface {
	HoldsDeveloperSlotNow(state runstate.State, now time.Time) bool
}

// RunSlotHolders lists what the harness counts as holding each developer slot
// (runstate.Store.SlotHolders). Every wired store satisfies it; readings over
// fixtures may omit it, and then no holders are listed.
type RunSlotHolders interface {
	SlotHolders(states []runstate.State, now time.Time) []runstate.SlotHolder
}

// RunHolder observes a lease's process even after the run's record went
// terminal, while landing checks may still be running. Every wired store
// satisfies it; readings over fixtures may omit it.
type RunHolder interface {
	Held(runID string) (bool, error)
}

// Conversations is the durable conversation state, and the observation that
// says whether a turn is in flight. Both are needed and neither is enough: the
// record says what the conversation is and how many turns it has had, and only
// the hold says whether one is happening right now.
//
// The hold is observed rather than taken. A reading of the standing status must
// leave every conversation exactly as free as it found it, because this is
// asked of every conversation on every reading and hourly by the heartbeat, and
// a probe that acquired would be refusing the operator their own chat for the
// instant it held.
//
// It is satisfied by *runstate.ConversationStore.
type Conversations interface {
	Recorded() ([]runstate.Conversation, error)
	InFlight(runstate.ConversationIdentity) (bool, error)
}

// Tracker is the admitted work and the tracker's own account of what can be
// pulled. Readiness is asked for rather than inferred, for the reason the
// backlog states: a listing carries dependencies without carrying whether they
// are finished.
//
// It is satisfied by beads.Client.
type Tracker interface {
	List(ctx context.Context, status string) ([]beads.WorkItem, error)
	Ready(ctx context.Context) ([]beads.WorkItem, error)
}

// Directives is what the operator has told the harness, read for the ones
// nobody has settled. It is satisfied by *runstate.DirectiveStore.
type Directives interface {
	List() ([]directive.Directive, error)
}

// Amendments is the changes proposed to documents their proposer does not own,
// read for the ones nobody has decided. It is satisfied by
// *runstate.AmendmentStore.
type Amendments interface {
	List() ([]amendment.Record, error)
}

// OperatorHolds is the switch over everything the harness would spend on a
// provider. It is satisfied by *runstate.OperatorHoldStore.
type OperatorHolds interface {
	Held() (runstate.OperatorHold, bool, error)
}

// IntakeHolds is the switch over the work the harness chooses for itself. It is
// satisfied by *runstate.IntakeHoldStore.
type IntakeHolds interface {
	Held() (runstate.IntakeHold, bool, error)
}

// TeamPause is the team pause as this machine last fetched it from the shared
// remote, in team mode. It asks the remote nothing. It is satisfied by
// teamclaim.TeamPause.
type TeamPause interface {
	Fetched(ctx context.Context) (teamclaim.Pause, bool, error)
}

// Moving is the record of the move to the new home. It is satisfied by
// *runstate.MovingStore, and read and never written here.
type Moving interface {
	Underway() (runstate.Moving, bool, error)
}

// Sessions is what the sessions that choose work have said about themselves. It
// is satisfied by *runstate.WatchStore.
type Sessions interface {
	List() ([]runstate.WatchTransition, error)
}

// Reports is the pile every role files what it noticed into, and what became of
// the ones somebody has decided. It is read for one derived fact — how deep the
// pile is and how old the oldest undecided report in it is — because that is the
// only way an operator can tell a channel that is being worked through from one
// that is quietly filling up. It is satisfied by *runstate.ReportStore.
type Reports interface {
	List() ([]report.Report, error)
	Handlings() ([]report.Handling, error)
}

// ProviderOutages is the provider answering nobody, as a reading asks it. It is
// satisfied by *runstate.ProviderOutageStore.
type ProviderOutages interface {
	Standing() (runstate.ProviderOutage, bool, error)
}

// Docket is the development manager's triage docket, read for the one entry the
// attention line names: a product decision about a run in flight she has not yet
// answered. It is satisfied by *runstate.DocketStore.
type Docket interface {
	List() ([]triage.Entry, error)
}

// DivergedTargets is the product's record of the target branches the harness
// will not catch up to the remote's, as a reading asks it. It is satisfied by
// *runstate.DivergedTargetStore.
type DivergedTargets interface {
	Standing() ([]runstate.DivergedTarget, error)
}

// LaunchSettingsHolds is the product's record of a developer's provider found
// not to put in force what a developer is launched with, as a reading asks it.
// It is satisfied by *runstate.LaunchSettingsHoldStore.
type LaunchSettingsHolds interface {
	Standing() (runstate.LaunchSettingsHold, bool, error)
}

// Gates is the human gates a person has recorded passing. It is read rather than
// inferred, and it is read from the harness's own store rather than from the
// tracker, because the tracker has no way to answer it: the only completion it
// records is an item being closed, and closure passing a gate that reserved
// somebody's step is the failure the gate exists to end.
//
// It is satisfied by *runstate.Store.
type Gates interface {
	DischargedGates() (map[string][]string, error)
}

// Sources are the durable records one standing reading is assembled from, and
// the two configured numbers it is read against. Every store is an interface so
// that this derivation can be exercised without a state directory, which is the
// only way a format nobody may break gets a fixture that holds it.
type Sources struct {
	// epicLogs, where set, is the conversations' logs as the epic lines read
	// them, scanned from the start of the reading (epicconversations.go).
	epicLogs *epicConversations
	// Repository is where the current terms register is read at render time.
	Repository string
	Runs       Runs
	// CheaperFirst is execution.developer_cheaper_first, read for the trial of
	// starting developers on the cheaper model (modeltrial.go). The zero value
	// is the setting off with the default run count.
	CheaperFirst config.DeveloperCheaperFirst
	// ConflictResolutionModel is execution.conflict_resolution_model, read for
	// the trial of resolving small conflicts on the cheaper model
	// (modeltrial.go). Empty is the setting not set.
	ConflictResolutionModel config.ModelKind
	// CompareDocumentReviews is execution.reviewer_models.compare_documents,
	// read for the listing of document reviews made on both models
	// (reviewcomparison.go).
	CompareDocumentReviews bool
	Conversations          Conversations
	// DocumentConfirmations says which waiting documents the harness confirms
	// by itself, which are the harness's to send rather than the operator's to
	// approve (documentapprovals.go). It is optional, and a reading without it
	// lists every unconfirmed document as waiting for the operator, the side
	// that never hides a decision that is his.
	DocumentConfirmations DocumentConfirmations
	Tracker               Tracker
	// Protected is the paths no developer run may write unless its item grants
	// them, as the scheduler's check of overlapping files reads them, so the
	// epics' line about a run held outside them names the same shared files the
	// scheduler would (epicFacts.sharedWithMembers). The zero value protects
	// nothing.
	Protected protectedpath.Set
	// TrackerPrefixes are the tracker's id prefixes as the configuration names
	// them — the product's id — so a reference is still recognised, and marked
	// as unreadable, when the tracker could not be listed. A listing adds the
	// prefixes its items carry.
	TrackerPrefixes []string
	// Stoppages is what the harness has stopped and nobody has decided about, which
	// is what separates an item held for a person from one whose dependencies have
	// all landed. It is optional, and a reading without one holds every blocked
	// item rather than releasing work whose hold it could not read; see
	// backlog.Holds for why that is the safe direction.
	Stoppages Stoppages
	// Decisions is what triage has already decided about those stoppages, which is
	// what separates an item waiting on the development manager from one waiting
	// on the harness carrying her decision out. It is optional, and a reading
	// without one reports every held item as one nobody has decided about, saying
	// so in the refusal rather than guessing the other way.
	Decisions Decisions
	// Remains is the repository, asked whether each stopped run's change is still
	// there; a hold on a preserved change is decided from that rather than from
	// the run's removal flags. It is optional, and a reading without one decides
	// from the record and says so in the hold.
	Remains       Remains
	Directives    Directives
	Amendments    Amendments
	OperatorHolds OperatorHolds
	IntakeHolds   IntakeHolds
	Sessions      Sessions
	// WatchHolding says which session holds the product's watch now, so a
	// session in the log whose process is gone is read as stopped rather than
	// as one still choosing work (SessionsAsTheyStand). It is the same store as
	// Sessions for a product's own reading. A reading without one reads the
	// log alone.
	WatchHolding WatchHolding
	// WatchPulls is the stamp the session holding the watch writes beside the
	// lock as each pull begins, read to say a pull is still running where it
	// has run far past its bound (readLatestPull). It is the same store as
	// Sessions for a product's own reading; a reading without one says no pull
	// is running.
	WatchPulls WatchPulls
	// WorkPoll is execution.work_poll, the scheduler's wait between pulls, so a
	// session waiting it out is not said to be running a pull. Zero reads as the
	// configuration's default.
	WorkPoll time.Duration
	// Gates is the human acts a person has recorded, which is what separates an
	// item waiting on a person's reserved step from one nothing is holding. It is
	// optional, and a reading without one holds every declared gate rather than
	// passing a step nobody recorded taking; readQueue says why that is the safe
	// direction and where the gap is reported.
	Gates Gates
	// Reports is the collected pile. It is optional, and a reading without one
	// says nothing about the pile rather than reporting it empty: "nobody has
	// reported anything" and "nothing was wired to read what anybody reported" are
	// opposite answers, and only one of them means there is nothing to do.
	Reports Reports
	// ReportReaders is the roles an enabled recurring task wakes in the project's
	// configuration, which is what says whether any pass reads an addressee's
	// reports. Nil is a project with none enabled.
	ReportReaders report.Readers
	// SharedRecords is the state of this machine's record sharing with the team's
	// other factories. It is optional, and a reading without one says nothing
	// about shared records rather than that none wait: only team mode writes the
	// state, so its absence is not a count of zero records kept back.
	SharedRecords SharedRecords
	// Interventions is the record of the operator's hand steps and messages,
	// read for the count of his interventions. It is optional, and a reading
	// without it says that nothing but the asks was counted.
	Interventions InterventionLog
	// Docket is the triage docket, read for the Lead Product Manager's decisions
	// about runs in flight that the development manager has not answered. It is
	// optional, and a reading without one names none of them.
	Docket Docket
	// Sweeps is the recurring tasks' reports, read for the recommendations an
	// owning role recorded on the proposed changes put to it. It is optional,
	// and a reading without one names the undecided proposals and says nothing
	// about what their owners argued — which is what every surface showed
	// before the queue had a cadence.
	Sweeps Sweeps
	// RecurringPassesAtOnce is how many recurring passes a watch session takes
	// side by side (orchestrator.MaxConcurrentFirings), which is how many other
	// passes have to be running before one counts as keeping a due pass waiting
	// (WatchAvailability.Cause). It is optional, and a reading without it counts
	// any other pass running as a wait.
	RecurringPassesAtOnce int
	// UsageLimits is the provider's refusals outside a run, read with the runs
	// above — for the ones parked on a limit — and the agents below for the one
	// thing the three say together: whether the provider is holding every role
	// at once. It is optional, and a reading without one reads the hold from the
	// runs alone and says nothing about the log rather than reporting it empty —
	// a project whose every refusal went unread for five days is the reason
	// this is here.
	UsageLimits UsageLimits
	// CapacityServed is the latest moment the provider served each account and
	// model, read against the refusals above: a refusal recorded before a served
	// turn on its account and model is read as lifted, whatever reset it quoted.
	// It is optional, and a reading without one clears nothing early — every
	// refusal then stands until its quoted reset, as it did before the record
	// existed.
	CapacityServed CapacityServedRecord
	// UsageWindows is the provider's latest reading of each account's usage
	// windows, UsageAccounts the accounts to say it for — each of them said with
	// "no reading yet" where none has arrived — and UsageWindowDegradedPercent
	// execution.usage_window_degraded_percent as the caller read it, zero taking
	// DefaultUsageWindowDegradedPercent. The record is optional, and a reading
	// without it says nothing about any window.
	UsageWindows               UsageWindowRecord
	UsageAccounts              []UsageAccount
	UsageWindowDegradedPercent int
	// ProviderOutages is the product's record of the provider answering nobody.
	// It is optional, and a reading without one says nothing about an outage
	// rather than reporting none — three days of a login nobody was told had
	// expired is the reason this is here.
	ProviderOutages ProviderOutages
	// LoginCommand is what the operator runs to log one provider account in
	// again, as `yoyo doctor` names it, so a lapsed login is said with the
	// command that ends it. The account is empty where the refusal was met
	// before any account was chosen. It is optional, and a reading without one
	// tells the operator to log in without naming the command.
	LoginCommand func(provider domain.Backend, account string) string
	// DivergedTargets is the product's record of the target branches the harness
	// will not catch up to the remote's. It is optional, and a reading without
	// one says nothing about a divergence rather than reporting none.
	DivergedTargets DivergedTargets
	// LaunchSettingsHolds is the product's record of developers held on a
	// provider whose CLI did not apply what a developer is launched with, and
	// ReadingGuardHolds its record of reviewers and reading architects held on
	// one whose CLI would not run their guard (providerhold.go). Each is
	// optional, and a reading without one says nothing about that hold rather
	// than reporting none.
	LaunchSettingsHolds LaunchSettingsHolds
	ReadingGuardHolds   LaunchSettingsHolds
	// Supervision is the product's supervisor: whether one is running, and what
	// it last recorded about the parts of the product. It is optional, and a
	// reading without one says nothing about the parts rather than reporting
	// them all off — a part the supervisor has left down is the one state here
	// that nothing else reports.
	Supervision Supervision
	Machine     MachineHistory
	// AtLogin says whether something on this machine starts the supervisor when
	// the operator logs in. It is optional, and nil on a platform with no such
	// thing to ask about.
	AtLogin AtLogin
	// LaunchAgent is the supervisor's record of keeping the launch agent
	// written, which the `at login:` answer carries. It is optional, and read
	// only where AtLogin is set.
	LaunchAgent LaunchAgentKept
	// ConfigReaders is what each running part of the product recorded, as it
	// started, about the configuration keys its build reads, compared against
	// the file each reads now. It is optional, and a reading without it says
	// nothing about the parts' builds rather than reporting every part current.
	ConfigReaders ConfigReaders
	// Builds is the repository's history, which says whether a running copy's
	// build is newer or older than the build on disk. It is optional, and a
	// reading without it says a differing build is not the one on disk without
	// saying which of the two is newer.
	Builds BuildOrder
	// Dashboards is the dashboard's own records, which say which running
	// dashboards the supervisor started by the start records it kept. It is
	// optional, and a reading without it tells no earlier copy of the
	// supervisor's from one somebody else started.
	Dashboards Dashboards
	// CPUUse is the parts' readings of their own processor time. It is
	// optional, and a reading without it says nothing about processor use.
	CPUUse CPUUses
	// ProgramManagers is every configured agent on the program manager role,
	// with its lane and its schedule, and RestartRequests is the log of their
	// requests that the supervisor restart a part. LaneReports, Passes, and
	// Exchanges are the rest of what an instance's status is derived from: its
	// report's citations are resolved against the requests, the reports, the
	// amendments, and the exchanges, and its passes are attributed to it through
	// the conversations. All are optional: a reading without the instances
	// carries none, and one without a store it needs says so rather than
	// reporting what it could not read as nothing. FirstSeen is when each
	// instance was first seen in the loaded configuration, which is what an
	// instance that has never completed a pass is measured from.
	ProgramManagers []ProgramManagerInstance
	// ManagementRoles is each management role whose availability the reading
	// decides, with the agent and scheduled interval the configuration gives it
	// (RoleAvailabilityOf). It is optional, and a reading without it says
	// nothing about whether a role is unavailable.
	ManagementRoles []ManagedRole
	// MergeQueues is the product's merge queues; nil reads none.
	MergeQueues MergeQueues
	// LandingHolds is the holds a person's script has placed on landing; nil
	// reads none. It is satisfied by *runstate.LandingHoldStore.
	LandingHolds LandingHolds
	// Epics is the epics the operator named, and what was not started because
	// it is outside them (epics.go); nil reads none.
	Epics EpicRecords
	// NeedsDesignLabelled is since when each item has carried the needs-design
	// label, for the factory problems and the queue's refusal. Optional: a
	// reading without it shows each waiting item without the time.
	NeedsDesignLabelled NeedsDesignLabelled
	// MCPCalls is the record of the MCP calls the harness made, counted with no
	// content (mcpcalls.go); nil reads none.
	MCPCalls MCPCallRecord
	// IntakeQueries is the intake record, counted with no content
	// (intakequeries.go); nil reads none.
	IntakeQueries IntakeRecord
	// MainChecks is the record of the checks run on the head of the target
	// branch (maincheck.go); nil reads none.
	MainChecks MainCheckRecord
	// TeamBranchUpdates is the record of bringing the target branch up to date
	// with the team's branch; nil reads none, which is what a project with no
	// execution.upstream_branch has.
	TeamBranchUpdates TeamBranchUpdates
	// BatchRoute is the batch pull request settings of a project whose route is
	// on (config.Execution.BatchRouteOn), and nil otherwise, which says nothing
	// of the route. BatchRecords is where its record is read from.
	BatchRoute      *config.BatchPullRequest
	BatchRecords    BatchRecords
	RestartRequests RestartRequests
	LaneReports     LaneReports
	Passes          Passes
	// DocumentPassStarts is the record of document checks, read for the
	// scheduled document pass being refused its start. A reading without it
	// says nothing about that.
	DocumentPassStarts DocumentPassStarts
	Exchanges          Exchanges
	FirstSeen          FirstSeen
	// PassRequests is the requests made for each instance's pass, so whoever
	// asked can read what became of one. Optional: a reading without it carries
	// no instance's requests.
	PassRequests PassRequests
	// Agents is every configured agent, as the configuration resolved it: what
	// each asks for and what each may be served by instead. It is the other half
	// of the hold above, because a refusal holds a role only against what that
	// role is configured to ask.
	Agents []AgentEndpoint
	// UnknownResetPause is execution.usage_limit_unknown_reset_pause as the caller
	// read it: how long a refusal that named no reset stands before the harness
	// asks again, which is the same interval failover reads the same log on.
	UnknownResetPause time.Duration
	// Capacity is execution.max_concurrent_developers as the caller read it. It is
	// what turns "nothing is starting" into "there is no slot", which are opposite
	// things for an operator to do about.
	Capacity int
	// Slots is execution.developer_slots as the caller read it: what each of the
	// Capacity developer slots prefers. It is what lets the running line say
	// which slot each run occupies and name the preferred label beside each slot,
	// read off the same derivation the scheduler fills the free slots from. Empty
	// is every slot preferring nothing, and the line then reads exactly as it did
	// before slots could prefer anything.
	Slots []domain.DeveloperSlot
	// BrakeProbeOverdueAfter is execution.brake_probe_overdue_after as the
	// caller read it: how long a probe run under the brake's hold may be out
	// before the held line puts it back on the development manager's list of
	// stopped runs. Zero puts none back.
	BrakeProbeOverdueAfter time.Duration
	// SchedulingWaitProblemAfter is execution.scheduling_wait_problem_after as
	// the caller read it. Zero takes DefaultSchedulingWaitProblemAfter.
	SchedulingWaitProblemAfter time.Duration
	// MergeQueueStepOverdueAfter is execution.merge_queue_step_overdue_after
	// as the caller read it: how long one step of a merge queue entry may run
	// before the entry is a problem. Zero takes
	// DefaultMergeQueueStepOverdueAfter.
	MergeQueueStepOverdueAfter time.Duration
	// MaxWaitingPullRequests is execution.max_waiting_pull_requests as the
	// caller read it: how many approved changes may wait for a person to merge
	// them before the scheduler starts no new developer work. Zero is no limit,
	// and nothing is said about it (waitingpullrequests.go).
	MaxWaitingPullRequests int
	// TeamPause is the team pause, wired only where the project's team mode is
	// on. Nil is a project working its repository alone, which has no team
	// pause, and nothing is said about one.
	TeamPause TeamPause
	// Moving is the record of the move to the new home, at the top of the home
	// every product on the machine shares. Nil reads none, and nothing is said
	// about a move.
	Moving Moving
	// FactoryStallAfter is execution.factory_stall_after as the caller read it:
	// how long no pull and no successful recurring pass may go before the
	// factory is said to have stalled. Zero takes DefaultFactoryStallAfter.
	FactoryStallAfter time.Duration
	// ParkedStallAfter is execution.goal_review_idle_after as the caller read
	// it: how long developer slots may have nothing to start in epic mode before
	// epic work held only by parked items is said to have stalled the factory.
	// Zero takes DefaultParkedStallAfter.
	ParkedStallAfter time.Duration
	// CouldNotRunBeforeStatus is execution.could_not_run_before_status as the
	// caller read it: how many changes in a row a check has to have been unable
	// to run on before the attention line says so. Zero takes
	// DefaultCouldNotRunBeforeStatus.
	CouldNotRunBeforeStatus int
	// GateChecks is every command the configuration has a run's check stage
	// run now — the checks and the path checks — as the caller read it. A check
	// that could not run is reported only while it is still one of these, so a
	// check somebody changed or took out stops being reported. Nil is a caller
	// that read no configuration, and holds nothing back.
	GateChecks []string
	// TrackerListings is how the tracker's listings stand, as every listing the
	// harness's tracker client makes records it. Nil says nothing about them.
	TrackerListings TrackerListingRecord
	// ForgeCertificates is whether the supervisor's forge checks are failing on
	// the system certificate store, as its forge check records it. Nil says
	// nothing about them.
	ForgeCertificates ForgeCertificateRecord
	// DiskSpace reads free space on each disk the factory uses, DiskLowFree is
	// execution.disk_low_free_gib in bytes, and DiskMeasurements the
	// maintenance pass's latest figures for what the factory holds of it. Nil
	// or zero says nothing about the disk. LocalSnapshots says the local
	// snapshots of a disk under the level; nil says nothing about them.
	DiskSpace        DiskSpaceReader
	DiskLowFree      int64
	DiskMeasurements DiskMeasurementRecord
	LocalSnapshots   LocalSnapshotReader
	// DiskHold says the hold on new work for low disk space where it stands,
	// so a run waiting for a place among the heavy checks is said to be held
	// by it. Nil says nothing about it.
	DiskHold DiskHoldReader
	// MaintenanceTasks is the reconcile sweep's count of its cleanups that
	// keep failing, as runstate's maintenancetasks.go keeps it. Nil says
	// nothing about them.
	MaintenanceTasks MaintenanceTaskRecord
	// HeavyChecks is the record of places for the machine's heavy checks, which
	// every product under the state root shares. Nil says nothing about them.
	HeavyChecks HeavyCheckPlaces
	// TrackerTimeout bounds one tracker command, so an unresponsive tracker costs
	// this answer a line rather than hanging the surface that asked.
	TrackerTimeout time.Duration
	// TrackerReadings is the product's one shared reading of the tracker, which
	// a standing's two tracker commands are answered from where it is set
	// (sharedlisting.go). It is optional: without it a standing asks the
	// tracker itself.
	TrackerReadings TrackerReadings
	// Now stamps the reading. It defaults to the wall clock and is injected so a
	// test can pin an elapsed time.
	Now func() time.Time
}

// RunningRun is one developer run in flight, as the four-line status names it.
type RunningRun struct {
	RunID      string `json:"run_id"`
	WorkItemID string `json:"work_item_id"`
	// Title is the work item's title as the run recorded it at its claim, and
	// empty on a run recorded before titles were carried. It is here for the
	// surface that shows a run as a card rather than a line: an id alone is a
	// lookup, and a title beside it is a glance.
	Title string `json:"title,omitempty"`
	// Labels is the tracker's labels on the item as the run recorded them at its
	// claim, and empty on a run recorded before labels were carried. They are
	// what the slot below is read from.
	Labels []string `json:"labels,omitempty"`
	// recordedSlot is the developer slot the run's record names, and zero where
	// it names none; the slot below is read from it before the labels.
	recordedSlot int
	// documentLanding is a confirmed document's landing, which is counted
	// against execution.document_landings and holds no developer slot.
	documentLanding bool
	// DocumentPublication is documentLanding as a surface reads it: a run that
	// publishes a document rather than a developer working on a work item. It
	// has no developer, no developer slot, and often no work item, so every
	// surface names it apart from the developer runs and counts it on its own.
	// Publishes is what it publishes, in words — "document forward-progress
	// (Forward progress)" — and empty on every developer run.
	DocumentPublication bool   `json:"document_publication,omitempty"`
	Publishes           string `json:"publishes,omitempty"`
	// Backend, Model, and Account are what the run is spending: the provider it
	// runs on, the model it asked for (the resolved identifier where the provider
	// reported one), and the account alias it runs under. The alias is exactly
	// what lets this be said on a page — it names nothing a credential is.
	Backend domain.Backend `json:"backend,omitempty"`
	Model   string         `json:"model,omitempty"`
	// Effort is the effort level the run's developer invocations ask for, said
	// beside the model, and absent where the developer agent configured none.
	Effort            string `json:"effort,omitempty"`
	EffortDescription string `json:"effort_description,omitempty"`
	Account           string `json:"account,omitempty"`
	// Subagents says whether the run hands work to sub-agents, why it is going
	// without them where it cannot, and what each model did as the provider
	// reported it, as the record words it; empty for a run with none of that to
	// say. See runstate.State.SubagentsSays.
	Subagents string         `json:"subagents,omitempty"`
	Phase     runstate.Phase `json:"phase,omitempty"`
	// Phase is the run's phase as a surface prints it (runstate.PhaseShown): a
	// phase this build does not know arrives said as unknown with what the record
	// holds, so no surface prints it as though it knew it.
	//
	// Stage is the phase folded onto the three parts of a run a pipeline shows,
	// derived here so no surface keeps its own list of which phase is which.
	Stage Stage `json:"stage"`
	// ResumingIntegration reports a run at its promotion again after the
	// environment stopped it there, with its approval standing. The line says
	// runstate.ResumingIntegrationSays for it in place of the bare phase, because
	// a run integrating after such a stop and one integrating for the first time
	// are the same phase and different facts.
	ResumingIntegration bool `json:"resuming_integration,omitempty"`
	// Checks is where the check stage stands, said as the record words it —
	// "checks: 14m of 30m, on make race" — and empty for a run whose current
	// attempt is not in its checks. The line says it in place of the bare phase,
	// because a run "checking" for forty minutes and a run fourteen minutes into
	// a thirty-minute stage are the same phase and different facts, and the
	// second is the one an operator watching a slow stage is reading for.
	Checks string `json:"checks,omitempty"`
	// AfterReply says the developer's session has written its final reply and
	// is still running on work it started in the background, as the record
	// words it — "reply written, waiting for background processes: 2m of 5m" —
	// and is empty otherwise. The line says it in place of the bare phase,
	// because a run "developing" whose turn is over and one whose provider is
	// still working are the same phase and different facts, and only the second
	// is the provider's.
	AfterReply string `json:"after_reply,omitempty"`
	// Stopping says somebody has asked the run to stop and it has not ended yet:
	// who asked, when, and by when it ends — or, once that has passed, that it
	// is overdue and how long it has run on (runstate.State.StoppingSays). It is
	// empty where no stop is on file. The line says it in place of the bare
	// phase, because a run asked to stop is not doing what its phase names any
	// more, and a stop that never reached its run read as a run still developing.
	Stopping string `json:"stopping,omitempty"`
	// Install says the run is waiting to try one of the project's install steps
	// again after it failed for a cause outside the work, naming the step and
	// the local time of the next try — runstate.InstallWait.Describe — and is
	// empty otherwise. The line says it in place of the bare phase, because a
	// run waiting out the package registry is not doing what its phase names. A
	// run waiting for a machine that could not start a check's programs says so
	// here too (runstate.MachineWait.Describe).
	Install string `json:"install,omitempty"`
	// Environments names the environments the run's work item needs whose
	// checks did not pass before the developer's turn, each with the criteria
	// it blocks — runstate.State.EnvironmentsStillToCheckSays — and is empty
	// for a run with none still to be checked. It is said beside the phase
	// rather than in place of it, because the run goes on.
	Environments string `json:"environments,omitempty"`
	// ProcessStop is the last time the harness stopped something of the run for
	// holding too many processes, in one line, with whether its developer has
	// been told — runstate.State.LatestProcessStopSays — and is empty for a run
	// that has had none. It is said beside the phase, as Environments is.
	ProcessStop string `json:"process_stop,omitempty"`
	// Evidence is the newest result the run's record holds about its current
	// change, in words — the checks passing or failing, a protected file
	// refused, or the review's verdict — and empty where nothing has judged it
	// yet. EvidenceAt is when it was recorded, where the record says. It is what
	// the owner summary says beside each run in progress (ownersummary.go).
	Evidence   string    `json:"evidence,omitempty"`
	EvidenceAt time.Time `json:"evidence_at,omitzero"`
	// NoProcess says why no process can be found behind the run, and is empty
	// where one can. A run's record says "running" until something writes its
	// ending, and a process that dies writes nothing, so a run with no process is
	// still in flight, still holding its slot, and still listed here — but the line
	// says it is not running rather than printing the phase the dead process last
	// wrote. It is read without taking the run's lease, from the holder stamp the
	// lease keeps; see runstate.Store.Presence.
	NoProcess string `json:"no_process,omitempty"`
	// NoProcessRemedy is what ends such a run, which is not the same for every
	// park: runstate.DeadRunRemedy, from the sweep's own rules. It is set exactly
	// where NoProcess is.
	NoProcessRemedy string `json:"no_process_remedy,omitempty"`
	// Unrecorded says that the harness's sweep has been carrying the run on and
	// every try came back without taking it up, and that it stops the run for
	// the development manager after runstate.MaxUnrecordedContinuations of
	// them: runstate.State.UnrecordedContinuationsSays. Empty on nearly every
	// run. Such a run is not being worked on, whatever its phase says.
	Unrecorded string `json:"unrecorded,omitempty"`
	// HoldsNoSlot is why a run whose record says it is in flight holds no
	// developer slot: its worker's process is gone. It is read by the rule the
	// reservation and the scheduler count by (RunSlots), so the slots this
	// reading says are taken are the ones the scheduler will not fill. Such a run
	// stays on the running line, because its record still says it is going.
	HoldsNoSlot string              `json:"holds_no_slot,omitempty"`
	StartedAt   time.Time           `json:"started_at"`
	Elapsed     time.Duration       `json:"elapsed"`
	CostText    string              `json:"cost_text"`
	Tokens      runstate.TokenUsage `json:"tokens"`
	CostUSD     float64             `json:"cost_usd"`
	// UnknownCost says why there is no figure rather than reporting one of zero: a
	// run whose evidence cannot be read has not cost nothing.
	UnknownCost string `json:"unknown_cost,omitempty"`
	// Slot is the developer slot this run occupies, counted from 1 as the
	// configuration counts them, and SlotPrefers what that slot prefers. Both are
	// read off the derivation the scheduler reads, so the slot this says a run
	// holds is the slot the scheduler will not fill. Zero is a run in flight
	// beyond the configured capacity, which no slot holds, or one holding no
	// developer slot at all. SlotSays is the same in words — "in developer slot
	// 3, which prefers no label" — for the surface that shows it as a sentence.
	Slot        int      `json:"developer_slot,omitempty"`
	SlotPrefers []string `json:"slot_prefers,omitempty"`
	SlotSays    string   `json:"slot_says,omitempty"`
	// SlotDedicated is a slot kept for what it prefers, where the running line
	// also says whether the run is on that work or outside it.
	SlotDedicated bool `json:"slot_dedicated,omitempty"`
	// SlotMoved is the run's move to another developer slot when it was taken
	// up again — which slot it left, when, and why — as its record says it
	// (runstate.State.SlotMoveSays), and empty for a run never moved. It is
	// carried whatever the slots prefer, because a move is never left silent.
	SlotMoved string `json:"slot_moved,omitempty"`
	// WaitingOn is the unfinished work a run paused on a dependency is waiting
	// for, as its record names it, and PausedSince when it last wrote its record,
	// which for such a run is when it recorded the pause. Both are carried only
	// on Standing.PausedRuns.
	WaitingOn   string    `json:"waiting_on,omitempty"`
	PausedSince time.Time `json:"paused_since,omitempty"`
	// WaitingForCI is set on a paused run that pushed its candidate commit and
	// waits for the forge's required checks on it (checks on CI), and CIWaited is
	// how long it has waited, measured from the push. WaitingOn then names the
	// checks and the commit.
	WaitingForCI bool          `json:"waiting_for_ci,omitempty"`
	CIWaited     time.Duration `json:"ci_waited,omitempty"`
	// WaitingOnReadingGuard is set on a paused run whose review the reviewer's
	// provider would not start for want of the guard in front of its reads
	// (runstate.ReadingGuardWait). WaitingOn then names the hold.
	WaitingOnReadingGuard bool `json:"waiting_on_reading_guard,omitempty"`
	// CIDecided is the forge's decision on that commit as the scheduler recorded
	// it while the run waited (runstate.CIWait.DecidedSays), and empty while the
	// forge has not decided: a run carrying it is due to be continued.
	CIDecided string `json:"ci_decided,omitempty"`
	// ContinuationWaiting is what a continuation the development manager asked
	// for on this run was last found waiting on, with the request it answers, and
	// empty where none is outstanding or nothing has been found in its way.
	ContinuationWaiting string `json:"continuation_waiting,omitempty"`
	// NotContinued is why the scheduler last passed over continuing the paused
	// run, with since when it has said so (runstate.ContinuationWait), and empty
	// where no pull has passed it over since it paused.
	NotContinued string `json:"not_continued,omitempty"`
	// WaitingForGitHub is a run whose approved change is waiting at its merge
	// step for GitHub to be reachable again, said as its record says it
	// (runstate.ForgeWait.Says): what it was doing and when it next tries. Such
	// a run holds no developer slot, so it is carried on Standing.PausedRuns,
	// with PausedSince when its first try failed.
	WaitingForGitHub string `json:"waiting_for_github,omitempty"`
	// WaitingForRemote is set on a run in team mode that holds its developer slot
	// and waits for the shared remote to take the record of its review round: the
	// run's own account of it (runstate.SpendWait.Summary), with how long it has
	// waited and how many tries the remote has refused. Carried on Standing.Running.
	WaitingForRemote string        `json:"waiting_for_remote,omitempty"`
	RemoteWaited     time.Duration `json:"remote_waited,omitempty"`
	RemoteTries      int           `json:"remote_tries,omitempty"`
	// Waiting is what the run waits on rather than being worked on, in words,
	// with since when in local time or that its record does not say, and empty
	// for a run a live process is working on (runwaits.go). It is what puts a run
	// on yoyo status's waiting line rather than its running line, and the
	// dashboard says it on the item's card. WaitingSince is when
	// the wait began, where the record says.
	Waiting      string    `json:"waiting,omitempty"`
	WaitingSince time.Time `json:"waiting_since,omitzero"`
	// wait is the wait before its items are named (Standing.sayWaits).
	wait *runWait
	// waitingForEpic is a run whose record says it stopped before its next step
	// because its item is in no open epic the operator named (epics.go).
	waitingForEpic bool
}

// DeveloperSlotStanding is one configured developer slot as the standing status
// names it: its number, what it prefers, and the run in it where one is, with
// Says the slot and its preference in words — "developer slot 3 is free and
// prefers no label" for a free slot, "developer slot 1, which prefers the
// reliability label" for one with a run in it — so no surface words a
// preference of its own.
type DeveloperSlotStanding struct {
	developerslot.Slot
	Says string `json:"says"`
}

// SlotsPrefer reports whether any configured developer slot prefers a label,
// which is what decides whether the running line says anything about slots.
func (s Standing) SlotsPrefer() bool {
	for _, slot := range s.DeveloperSlots {
		if slot.Preferring() {
			return true
		}
	}
	return false
}

// slotDescribed is a slot and what it prefers as a phrase that reads on its
// own, a slot with no preference included: "developer slot 3, which prefers no
// label", or "developer slot 1, which is kept for the team-development label".
func slotDescribed(slot developerslot.Slot) string {
	if slot.Dedicated && slot.Preferring() {
		return fmt.Sprintf("developer slot %d, which is kept for %s", slot.Number, slot.Preference())
	}
	return fmt.Sprintf("developer slot %d, which prefers %s", slot.Number, slot.Preference())
}

// freeSlotSays is a free slot in words: "developer slot 2 is free and prefers
// the dashboard label", or "... is free and kept for ..." for a dedicated slot.
func freeSlotSays(slot developerslot.Slot) string {
	if slot.Dedicated && slot.Preferring() {
		return fmt.Sprintf("developer slot %d is free and kept for %s", slot.Number, slot.Preference())
	}
	return fmt.Sprintf("developer slot %d is free and prefers %s", slot.Number, slot.Preference())
}

// WorkingTurn is one persona conversation with a turn in flight. It is the fact
// no surface counted before this: a conversation is not a run, so a machine
// spending an operator's money on six persona turns reported nothing running at
// all.
type WorkingTurn struct {
	Agent string           `json:"agent"`
	Role  domain.AgentRole `json:"role"`
	// Backend and Model are what the turn is spending, as the conversation record
	// carries them; the model is the resolved identifier where the provider
	// reported one.
	Backend domain.Backend `json:"backend,omitempty"`
	Model   string         `json:"model,omitempty"`
	// Effort is the effort level the conversation's last recorded turn asked
	// for, and absent where the agent configured none.
	Effort            string `json:"effort,omitempty"`
	EffortDescription string `json:"effort_description,omitempty"`
	// Turns is how many turns the record holds, which is the turn before the one
	// in flight: a turn is recorded as it completes.
	Turns int `json:"turns"`
	// Since is when the record last moved, which is the closest thing the durable
	// state has to when the turn in flight began.
	Since   time.Time     `json:"since"`
	Elapsed time.Duration `json:"elapsed"`
}

// Refused is one admitted item nothing will pull, with the refusal that stops
// it. The reason is the queue's or the harness's own account rather than a
// paraphrase, because a reason nobody can act on is the whole of what this line
// exists to replace.
type Refused struct {
	WorkItemID string `json:"work_item_id"`
	Title      string `json:"title,omitempty"`
	Reason     string `json:"reason"`
	// Kind is which pile the refusal puts the item in, from the queue's own
	// closed vocabulary. It is carried for the surface that shows where admitted
	// work accumulates, so that surface counts the piles from the reading that
	// worded the refusals rather than from a second parse of them.
	Kind backlog.HoldKind `json:"kind"`
	// HeldSince is when an item held after a stopped run came to be held, read
	// from the record that holds it — the run's stop, the stoppage's docketing,
	// or the decision that stopped it — and nil for every other kind and for a
	// record that names no moment. It is what lets a reader tell a hold from
	// yesterday from one three weeks old, which the reason alone does not say.
	HeldSince *time.Time `json:"held_since,omitempty"`
	// RunID is the stopped run an item held for a person is held over, where
	// the hold names one, and empty for every other refusal. It is what keeps
	// a stoppage and a newer run of the same item two conditions rather than
	// one (internal/health).
	RunID string `json:"run_id,omitempty"`
	// Status is the item's tracker status, carried only on an entry of
	// Standing.AlsoHeld, so a surface can say a held item is marked, say, in
	// progress. ListedFor is, on such an entry, the reason the not-startable
	// line gives for the item instead of its hold, and empty where the line
	// does not list it at all.
	Status    string `json:"status,omitempty"`
	ListedFor string `json:"listed_for,omitempty"`
	// MergeQueued reports an item held for a person whose hold is its run's
	// approved change still waiting in a merge queue (backlog.Hold.MergeQueued):
	// nobody owes a decision on it, and the harness moves next.
	MergeQueued bool `json:"merge_queued,omitempty"`
	// MergeQueueHandedBack reports an item held for a person whose hold is its
	// run's approved change handed back by a merge queue for the development
	// manager to decide (backlog.Hold.MergeQueueHandedBack).
	MergeQueueHandedBack bool `json:"merge_queue_handed_back,omitempty"`
	// AwaitingUnparking is the reason the item is parked, where its hold is a
	// recorded decision that waits for the parking to be released
	// (backlog.Hold.WaitsOnParking). Empty for every other entry, a parked item
	// nobody has decided about included.
	AwaitingUnparking string `json:"awaiting_unparking,omitempty"`
	// AwaitingNamedEpics reports an item whose hold is a recorded decision that
	// waits for the epics the operator named to let the item start
	// (backlog.Hold.WaitsOnNamedEpics).
	AwaitingNamedEpics bool `json:"awaiting_named_epics,omitempty"`
	// Asks is who decides and the question, in the words of the item's row, for
	// an item held for a person that needs a decision (workitemdecisions.go).
	Asks string `json:"asks,omitempty"`
}

// WorkItemRef names one admitted work item, by id and title, for a surface that
// lists a grouping of the queue rather than counting it. It carries no more than
// that: what an item is in full is ReadWorkItem's answer, one item at a time.
//
// Where the scheduler kept a reason the item has not started, it carries that
// too, as SchedulingWait and in words as WaitReason; a reason that has stood past
// the configured time is marked prolonged, with whose move ends it. See
// schedulingwait.go.
type WorkItemRef struct {
	WorkItemID              string                `json:"work_item_id"`
	Title                   string                `json:"title,omitempty"`
	SchedulingWait          *beads.SchedulingWait `json:"scheduling_wait,omitempty"`
	WaitReason              string                `json:"wait_reason,omitempty"`
	SchedulingWaitProlonged bool                  `json:"scheduling_wait_prolonged,omitempty"`
	SchedulingWaitWhose     string                `json:"scheduling_wait_whose,omitempty"`
	// PlacedFirst is the line saying the Lead Product Manager placed this item
	// first among work of its priority, in the words every listing of the queue
	// uses, and empty for an item with no placement.
	PlacedFirst string `json:"placed_first,omitempty"`
}

// Standing is where the harness stands, in the four lines and nothing else.
// Every line carries its own problem rather than a shared one, because a
// tracker that will not answer says nothing whatever about the runs in flight,
// and one failure standing for all four would lose three answers the caller
// still has.
type Standing struct {
	// LeftProcesses is every process a run, ended or not, was last found to
	// have left running: one the harness could not stop, or one inside the
	// run's folders carrying no sign the run started it, which it never stops
	// (runstate.State.LeftProcesses). LeftProcessesProblem says why it could not
	// be read.
	LeftProcesses        []LeftRunProcess `json:"left_processes,omitempty"`
	LeftProcessesProblem string           `json:"left_processes_problem,omitempty"`
	// SchedulingWaits is every admitted item no run carries and no refusal
	// names, for which the scheduler kept a reason it has not started, and
	// SchedulingWaitProblems is those whose reason has stood past
	// execution.scheduling_wait_problem_after.
	SchedulingWaits        []WorkItemRef `json:"scheduling_waits"`
	SchedulingWaitProblems []WorkItemRef `json:"scheduling_wait_problems"`
	// FactoryProblems is the same raised pass-failure entries the fourth line
	// carries, projected for the dashboard's factory-problems section.
	FactoryProblems        []Attention `json:"factory_problems"`
	FactoryProblemsProblem string      `json:"factory_problems_problem,omitempty"`
	// Problems is everything broken, stalled, blocked, or degraded as one list,
	// each with its kind, age, count, cost, owner, and fixing item: the
	// needs-a-human line, the factory problems, and the work held on provider
	// capacity, folded by identity (problems.go). Its entries whose owner is the
	// operator are exactly the needs-a-human line's. ProblemsProblem names every
	// source the list could not read whole.
	Problems        []Problem `json:"problems"`
	ProblemsProblem string    `json:"problems_problem,omitempty"`
	// RerunPassedTests is every test the kept run records hold failing and then
	// passing on its rerun, with how often and when it last did, and whether it
	// is recurring enough to be on the attention line (rerunpassedtests.go).
	RerunPassedTests []RerunPassedTest `json:"rerun_passed_tests,omitempty"`
	// BlockedGroups is the problems of kind blocked in the groups every surface
	// shows them in, the operator's first, and while epic mode is on the work
	// outside every open epic last and uncounted (blockedgroups.go).
	BlockedGroups []BlockedGroup `json:"blocked_groups"`
	// ReportGroups is the reports not yet handled, apart from the Blocked list
	// and never counted in it, in the groups every surface shows them in, and
	// while epic mode is on those no role's pass will start for last and
	// uncounted (blockedgroups.go, GroupReports).
	ReportGroups []BlockedGroup `json:"report_groups"`
	// KeptReports is the entries ReportGroups names, carried only where the
	// reports shown are from an earlier reading (keptsections.go). They are
	// not in Problems, which lists what this reading found.
	KeptReports []Problem `json:"kept_reports,omitempty"`
	// KeptProblems is each entry of the Blocked list or the problems that was
	// there when the record it comes from was last read whole, and that this
	// reading, which could not read that record, does not have (keptentries.go).
	KeptProblems []KeptProblem `json:"kept_problems,omitempty"`
	// sources is each record the entries come from, as this reading read it.
	sources []entrySource
	// HandedOnTasks is each clean-up the maintenance pass handed to the
	// development manager after it failed the same way three passes in a row,
	// which puts its run's entries among the leftovers of finished work.
	HandedOnTasks []runstate.MaintenanceTask `json:"handed_on_tasks,omitempty"`
	ObservedAt    time.Time                  `json:"observed_at"`
	// TrackerListing is when the tracker's open and ready listings this
	// standing was read from were taken, which can be up to a minute before
	// ObservedAt (sharedlisting.go), and what the latest listing said where it
	// failed and the last good one was used. It is absent where the standing
	// did not read from the shared listing.
	TrackerListing *TrackerListingAge `json:"tracker_listing,omitempty"`
	// TrackerReach is how the tracker's store is reached, and absent where that
	// was not asked.
	TrackerReach *TrackerReach `json:"tracker_reach,omitempty"`

	// UsageWindows is each account's usage windows as the provider last
	// reported them: the share of the week used, each model's own week beside
	// it, and when each resets. It is information rather than attention, and
	// the dashboard prints it at the top of its Spend section; a window past the
	// configured threshold is said among the factory problems instead.
	UsageWindows UsageWindows `json:"usage_windows"`

	// OwnerInterventions is how often the operator was asked or stepped in, over
	// the last day and each of the last four weeks (ownerinterventions.go). Like
	// the usage windows it is information under the four lines, and waits on
	// nobody.
	OwnerInterventions OwnerInterventions `json:"owner_interventions"`

	// RaisedItems is every unfinished item the operator raised on purpose,
	// read from the raised-by-operator label and its note whether or not a
	// review of unmet goals is running (raiseditems.go). Like the
	// interventions it is information under the four lines, and waits on
	// nobody.
	RaisedItems RaisedItems `json:"raised_items"`

	// Paused is the harness waiting out the provider's usage window, said above
	// the four lines rather than inside them. Where the provider pauses nothing,
	// it says instead that no new work is starting because as many pull
	// requests as the limit allows are waiting for a person to merge
	// (WaitingPullRequests below): that pause is otherwise a quiet line nobody
	// can tell from a stalled one. The move to the new home is the one thing
	// said beside a provider pause rather than instead of it (Moving below).
	//
	// The provider's pause is the state that goes there first, and it is there because the operator
	// asked for it in those terms: when the system is paused on a provider usage
	// window, the cause is the first words of any message that reaches him. A
	// reading is a message — it is what he runs when he wants to know why nothing
	// is happening — and the window said only as one item's refusal is the cause
	// three lines down and possibly tenth in a list. It is not a fifth line: the
	// four still render exactly as they did, and this is a banner above them, in
	// the shape `yoyo status --list` already puts the operator's own pause in.
	Paused string `json:"paused,omitempty"`
	// CapacityHold is the provider holding every configured role at once, as the
	// refusal log and the agents' configuration say it, and nil where it is not.
	// It is carried whole for the surfaces that read the model rather than its
	// lines: the banner above says it in one sentence, and this is the reset, the
	// count, and the models behind that sentence.
	CapacityHold *CapacityHold `json:"capacity_hold,omitempty"`
	// CapacityBlocked is what is parked or held on provider capacity, one run
	// and one conversation at a time: the hold above is every role refused at
	// once, and this is each thing the provider has stopped on its own, with
	// its deadline and what a person can do about it. It is not a fifth line
	// and is not rendered as one; it is carried for the surfaces that read the
	// model rather than its lines — the JSON a script reads, and the capacity
	// panel the dashboard design asks for — and it is always present, with each
	// half saying so where its records could not be read.
	CapacityBlocked CapacityBlocked `json:"capacity_blocked"`
	// ProviderOutage is the provider answering nobody — a login nobody has
	// renewed, an API nothing reaches — as the product's record says it, and nil
	// where it is answering. It is carried whole for the surfaces that read the
	// model rather than its lines; the banner above says it in one sentence.
	ProviderOutage *runstate.ProviderOutage `json:"provider_outage,omitempty"`
	// DivergedTargets is every target branch the product's record holds as one
	// the harness will not catch up to the remote's, carried whole for the
	// surfaces that read the model rather than its lines. While any stands a
	// watching session chooses nothing; each is on the attention line as the
	// operator's, with the recovery.
	DivergedTargets []runstate.DivergedTarget `json:"diverged_targets,omitempty"`
	// WaitingPullRequests is the pull requests waiting for a person to merge,
	// where as many are waiting as execution.max_waiting_pull_requests allows,
	// and nil otherwise. While it stands the scheduler starts no new developer
	// work, and the banner above says so, naming each pull request and its work
	// item, wherever nothing that stops more than new work is said there first.
	// WaitingPullRequestsProblem is why the waits could not be read.
	WaitingPullRequests        *runstate.WaitingPullRequests `json:"waiting_pull_requests,omitempty"`
	WaitingPullRequestsProblem string                        `json:"waiting_pull_requests_problem,omitempty"`
	// WaitingForTeamMerge is the items whose change landed on the target branch
	// and waits for the team to merge it into execution.upstream_branch, each
	// holding its claim meanwhile. Each says which branch it landed on and which
	// it waits to be merged into (WaitingForTeamMergeItem.Says).
	// WaitingForTeamMergeProblem is why they could not be read.
	// WaitingForTeamMergeSays is each of them as one sentence, for the surfaces
	// that print what the model says rather than compose it.
	WaitingForTeamMerge        []runstate.WaitingForTeamMergeItem `json:"waiting_for_team_merge,omitempty"`
	WaitingForTeamMergeSays    []string                           `json:"waiting_for_team_merge_says,omitempty"`
	WaitingForTeamMergeProblem string                             `json:"waiting_for_team_merge_problem,omitempty"`
	// BatchPullRequestSays is what the harness's own batch pull request into the
	// team's branch is waiting on, one sentence for each target branch, and
	// BatchPullRequestProblem is why its record could not be read. Both are empty
	// with the route off.
	BatchPullRequestSays    []string `json:"batch_pull_request_says,omitempty"`
	BatchPullRequestProblem string   `json:"batch_pull_request_problem,omitempty"`
	// TeamPause is the team pause on the shared remote, as this machine last
	// fetched it, where the project's team mode is on and the pause is set, and
	// nil otherwise. While it stands no factory working the repository starts new
	// work the harness chose, and the banner above says so and who set it,
	// wherever nothing that stops more than new work is said there first.
	// TeamPauseProblem is why this machine's copy could not be read.
	TeamPause        *teamclaim.Pause `json:"team_pause,omitempty"`
	TeamPauseProblem string           `json:"team_pause_problem,omitempty"`
	// Moving is the move to the new home while it stands, and nil otherwise.
	// While it stands no product on the machine starts new work, and the
	// banner above says so ahead of the team pause, and after a provider pause
	// where one stands too. The surfaces go on showing
	// everything else the state holds. MovingProblem is why the record could
	// not be read.
	Moving        *runstate.Moving `json:"moving,omitempty"`
	MovingProblem string           `json:"moving_problem,omitempty"`
	// RecordsNotShared is how many records filed on this machine have not reached
	// the team's shared remote, RecordsNotSharedSays the sentence saying so for the
	// surfaces that print what the model says, and RecordsNotSharedProblem why the
	// state could not be read.
	RecordsNotShared        int    `json:"records_not_shared,omitempty"`
	RecordsNotSharedSays    string `json:"records_not_shared_says,omitempty"`
	RecordsNotSharedProblem string `json:"records_not_shared_problem,omitempty"`
	// TeamBranchUpdates is the record of bringing the target branch up to date
	// with the team's branch, TeamBranchUpdateSays each as sentences (the
	// records' own Says), and TeamBranchUpdateProblem why they could not be
	// read.
	TeamBranchUpdates       []runstate.TeamBranchUpdate `json:"team_branch_updates,omitempty"`
	TeamBranchUpdateSays    []string                    `json:"team_branch_update_says,omitempty"`
	TeamBranchUpdateProblem string                      `json:"team_branch_update_problem,omitempty"`

	// Running is every run in flight that is not paused: the developer runs and,
	// marked DocumentPublication, the document publications, which hold no
	// developer slot and are counted apart from the developers.
	Running        []RunningRun `json:"running"`
	RunningProblem string       `json:"running_problem,omitempty"`
	// RunningSays is the running line's figure in words, read off Running and
	// DeveloperSlots by Standing.RunningFigure: how many of the configured
	// developer slots are taken and what the developers in them are doing, and
	// how many document publications are going beside them — "3 of 3 developer
	// slots taken: 2 developing, 1 in its checks; 1 document publication". It is
	// carried so the dashboard says the figure the terminal says rather than
	// counting the list itself. Empty where the runs could not be read.
	RunningSays string `json:"running_says,omitempty"`
	// NoDeveloperSays is what is under way while no developer works on anything
	// (Standing.UnderWayWithNoDeveloper), said in place of the figure, and empty
	// where a developer is working or nothing is under way.
	NoDeveloperSays string `json:"no_developer_says,omitempty"`
	// PausedRuns is the runs in flight paused on work their items wait on, and
	// the runs waiting at their merge step for GitHub to be reachable again
	// (WaitingForGitHub). A run paused on work its item waits on
	// has no process, spends nothing, and holds no developer slot
	// (runstate.State.HoldsDeveloperSlot), so it is said here rather than on the
	// running line, and the slot it gave up is counted free wherever capacity is
	// said. It keeps its claim, branch, worktree, and session, and continuing it
	// takes a slot again.
	PausedRuns []RunningRun `json:"paused_runs,omitempty"`
	// Dispatching is every dispatch a watch session started that is waiting out a
	// tracker failure before it has claimed anything, as WaitingOnTracker reads it
	// from the watch log. Such a dispatch holds a developer slot with no run
	// record, so it is on no list above, and it is said on the running line
	// because that is where a reader looks for what is holding the slots.
	// DispatchingProblem is a watch log that could not be read for them, said
	// under the line rather than in place of it: the runs above were read.
	Dispatching        []DispatchWait `json:"dispatching,omitempty"`
	DispatchingProblem string         `json:"dispatching_problem,omitempty"`
	// DeveloperSlots is every configured developer slot with the run in it and
	// what it prefers, in slot order, wherever the runs could be read and the
	// configuration allows any developer run at all; nil otherwise. The
	// dashboard lists every one of them, idle or not; the running line names the
	// free ones under itself only where some slot prefers a label
	// (SlotsPrefer), so a project that configured no preference reads there as
	// it did before slots could prefer anything.
	DeveloperSlots []DeveloperSlotStanding `json:"developer_slots,omitempty"`
	// SlotHolders is every run in flight the harness reads against the developer
	// slots — counted against them or recording a slot number — with whether it
	// counts now, since when, the provider attempt that may still be executing
	// under it, and why (runstate.Store.SlotHolders). It is read whatever the
	// slots prefer, because it is what says what is holding a slot that reads
	// taken. SlotHoldersProblem is why it could not be read.
	SlotHolders        []runstate.SlotHolder `json:"slot_holders,omitempty"`
	SlotHoldersProblem string                `json:"slot_holders_problem,omitempty"`
	// EmptySlots is the scheduler's account of the developer slots it left
	// empty while ready work waited, where one stands (emptyslots.go): the
	// reason in its words, the slots, the ready items it passed over and why,
	// since when, and who moves it. The running line says it as a problem.
	// EmptySlotsProblem is why the watch log could not be read for it.
	EmptySlots        *EmptySlots `json:"empty_slots,omitempty"`
	EmptySlotsProblem string      `json:"empty_slots_problem,omitempty"`
	// FreeSlots is free developer slots beside ready items that each have a
	// reason on record for not starting, which is no problem (notstarted.go).
	FreeSlots *FreeSlots `json:"free_slots,omitempty"`
	// EmptySlotsForEpics is, in epic mode, the developer slots left free because
	// no member of the named epics can start, with what the members wait on
	// (emptyslotsepics.go). Where it is set EmptySlots is not: ready work outside
	// the named epics is not work a slot could take, so it is no problem.
	EmptySlotsForEpics *EmptySlotsForEpics `json:"empty_slots_for_epics,omitempty"`
	// HeldLine is the brake's hold on new work with what it is costing, and nil
	// where the brake holds nothing. It is what every pass of the development
	// manager's is shown while the hold stands (heldline.go).
	HeldLine *HeldLine `json:"held_line,omitempty"`

	Working        []WorkingTurn `json:"working"`
	WorkingProblem string        `json:"working_problem,omitempty"`
	// Waiting turns have put down their conversation while no provider is
	// serving them. They are visible without counting as turns in flight.
	Waiting        []runstate.ConversationWait `json:"waiting,omitempty"`
	WaitingProblem string                      `json:"waiting_problem,omitempty"`

	NotStartable []Refused `json:"not_startable"`
	// StartsStopped is the condition that refuses every new run start, with who
	// can clear it, while one stands, and nil otherwise (Stall.StopsEveryStart).
	// It is carried whether or not any admitted work is ready behind it, because
	// a machine refusing runs over an empty queue still refuses the next item
	// admitted and every item the operator names.
	StartsStopped *StartsStopped `json:"starts_stopped,omitempty"`
	// AlsoHeld is every other item the harness holds after a stopped run:
	// held, not closed, carried by no run in flight, and not listed in
	// NotStartable as held, whatever its tracker status or assignee. Oldest
	// hold first, each a refusal of kind HeldForAPerson with its hold's reason.
	//
	// Two kinds of item land here. One the tracker marks with a status the
	// admitted queue is not assembled from — in progress above all, because a
	// run claims its item when it starts and nothing reopens it when the run
	// stops, so it stays in progress and assigned to whoever claimed it, and
	// deferred too. The other is admitted work the queue gives another reason
	// for first, such as a parking, the needs-design label, or a conversation
	// carrying it; that reason is in Refused.ListedFor. Neither is listed
	// under the not-startable line as held, but both are counted in its head's
	// held counts (AwaitingDecision and the rest) and so on the attention
	// line's held-work entries. It is carried for the surface that lists every
	// held item (internal/health), and is nil where the queue could not be
	// read.
	AlsoHeld []Refused `json:"also_held,omitempty"`
	// ClaimedNoRun is every item the tracker holds as claimed that no run in
	// flight carries, with what the record says of its last run
	// (claimednorun.go). ClaimedNoRunProblem says what could not be read for it.
	ClaimedNoRun        []ClaimedNoRun `json:"claimed_no_run,omitempty"`
	ClaimedNoRunProblem string         `json:"claimed_no_run_problem,omitempty"`
	// NotStartableGroups is the not-startable items counted by what they wait
	// on, each group with its next step and whose move it is, in the order a
	// reader acts on them. NotStartableForOperator is the one sentence saying
	// whether any of it is the operator's. Both are absent where the queue could
	// not be read, as NotStartable's entries are.
	NotStartableGroups      []WaitGroup `json:"not_startable_groups,omitempty"`
	NotStartableForOperator string      `json:"not_startable_for_operator,omitempty"`
	// WaitingForSlot is the ready work waiting only for a developer slot, where
	// every slot is taken and something is ready behind them, and nil otherwise.
	// It is not refused work and is counted in Startable, never in NotStartable:
	// the harness starts the next of it as a run finishes.
	WaitingForSlot *SlotWait `json:"waiting_for_slot,omitempty"`
	// DocumentsWaitingForSlot is the confirmed documents whose reviewed run found
	// every document landing taken, or another copy of the same document still
	// going or waiting in a merge queue, longest waiting first, each with the
	// role that owns it and, for the second, what it waits behind. They are not
	// admitted work and are counted nowhere above: the harness starts each as a
	// document landing frees, or once the copy ahead of it lands or is handed
	// back, without taking a developer slot, and nothing is asked of anybody.
	// DocumentsWaitingProblem says they could not be read.
	DocumentsWaitingForSlot []DocumentSlotWait `json:"documents_waiting_for_slot,omitempty"`
	DocumentsWaitingProblem string             `json:"documents_waiting_problem,omitempty"`
	// DocumentsHeld is the document revisions held for the development manager
	// because publication of their documents stopped after returned runs, longest
	// held first. DocumentsHeldProblem says they could not be read.
	DocumentsHeld        []DocumentReturnsWait `json:"documents_held,omitempty"`
	DocumentsHeldProblem string                `json:"documents_held_problem,omitempty"`
	// OperatorDecisions is what the attention line names as the operator's
	// that a verb approves or declines, opened into the records it carries,
	// which the dashboard puts to him one at a time; see ReadOperatorDecisions.
	// OperatorDecisionsProblem says a source of them could not be read.
	OperatorDecisions        []OperatorDecision `json:"operator_decisions,omitempty"`
	OperatorDecisionsProblem string             `json:"operator_decisions_problem,omitempty"`
	// Admitted is the whole backlog this reading saw, so a short not-startable
	// list is legible: two refusals out of three admitted items and two out of
	// forty are different states of the same machine.
	Admitted int `json:"admitted"`
	// AwaitingDecision and AwaitingCarryOut are how much work is held after a
	// stopped run, split by whose move it is: a stoppage the development manager
	// has still to decide about, and a decision she recorded that the harness has
	// still to act on. They count every held item, the ones NotStartable lists as
	// held and every one in AlsoHeld, each once, so they agree with the health
	// check's list of held items whatever each item's tracker status. They are
	// counted separately and said in the head of the not-startable line, because
	// the head is the whole of what an hourly message carries and one figure
	// covering both is what sent an operator's attention to the wrong role for
	// days. AwaitingWork and AwaitingNamedEpics count over the same items.
	AwaitingDecision int `json:"awaiting_decision"`
	AwaitingCarryOut int `json:"awaiting_carry_out"`
	// AwaitingWork is the held stoppages the development manager decided to wait
	// on unfinished admitted work for. She has decided them, so they are not in
	// AwaitingDecision; what moves next is that work landing, after which each is
	// back on her docket and counted as awaiting a decision again.
	AwaitingWork int `json:"awaiting_work"`
	// AwaitingTime is the held stoppages the development manager decided to leave
	// until a set time that has not come. They are not in AwaitingDecision.
	AwaitingTime int `json:"awaiting_time,omitempty"`
	// AwaitingNamedEpics is the held stoppages with a decision recorded whose
	// item the epics the operator named do not let start. They are not in
	// AwaitingCarryOut: nothing pulls them until the item may start.
	AwaitingNamedEpics int `json:"awaiting_named_epics,omitempty"`
	// CarryOutsRefused and CarryOutsUnattempted count, over the same held items,
	// the recorded decisions the harness has not carried out, by what became of
	// them: a gate refused the attempt, or no pass attempted it at all. They are
	// said beside each other because they send a reader to different places — the
	// gate, or the pass — and until yoyodyne-ifd.428.39 only the first was ever
	// written anywhere, so two re-runs nobody attempted read as nothing at all.
	CarryOutsRefused     int `json:"carry_outs_refused"`
	CarryOutsUnattempted int `json:"carry_outs_unattempted"`
	// Startable is how much of the admitted work nothing refuses: the items the
	// harness would start next, counted over the same entries the refusals are,
	// so the head of the line, the refusals under it, and this are one set of
	// items. It is zero whenever the pass-level stall stands, because a stall
	// is precisely every pullable item refused at once — except a full machine,
	// which refuses nothing: the ready items behind every slot being taken are
	// the ones started next, so they are counted here and named again under
	// WaitingForSlot. It is not printed — the
	// four lines say it by the absence of a refusal — and is carried for the
	// surface that shows the pipeline, so that surface reads the count rather
	// than subtracting one list from another.
	Startable int `json:"startable"`
	// AdmittedItems and StartableItems name the items behind Admitted and
	// Startable, each in the product manager's order, so a surface that opens a
	// grouping of the queue lists the same items the count counts rather than
	// assembling a list of its own from the lines. The refusals above already
	// name the held-back items, so with these three every item Admitted counts is
	// named exactly once, and an item a run is carrying is in AdmittedItems and
	// on the running line and nowhere else. Both are nil where the queue could
	// not be read, as NotStartable is, and empty rather than absent otherwise.
	AdmittedItems       []WorkItemRef `json:"admitted_items"`
	StartableItems      []WorkItemRef `json:"startable_items"`
	NotStartableProblem string        `json:"not_startable_problem,omitempty"`

	NeedsHuman        []Attention `json:"needs_human"`
	NeedsHumanProblem string      `json:"needs_human_problem,omitempty"`

	// Reports is how the collected pile stands. It is not a fifth line among the
	// four, which are a contract the operator ratified; it is carried for the
	// JSON a script or a dashboard reads, for the arithmetic behind the attention
	// entry below, and for the reports line printed under the four
	// (RenderReports). Whether the pile is draining is a question about a week
	// rather than a moment, and it is answerable only if each reading says how
	// deep the pile is and how old the oldest undecided report in it was. Its
	// addressees say how many wait on each role and whether a pass reads them.
	Reports report.Pile `json:"reports"`
	// ReportsSays is the reports line as `yoyo status` prints it after
	// "reports: ", and empty where no report stands unhandled
	// (docs/designs/reports-nobody-reads.md, Decision 1).
	ReportsSays string `json:"reports_says,omitempty"`
	// ReportsProblem is a pile that could not be read. It is stated rather than
	// reported as an empty pile, for the reason every other line here states its
	// own failure: a reader told nothing concludes there is nothing.
	ReportsProblem string `json:"reports_problem,omitempty"`

	// Amendments is how the queue of proposed changes stands, the pile's
	// sibling and carried for the same reason: whether the queue is draining is
	// a question about a week of readings, answerable only if each says how deep
	// it is and how old the oldest undecided proposal was. RecommendedAmendments
	// is the batch the owning roles have argued and the operator has still to
	// decide, read off the recurring passes, which is what a surface that puts
	// the batch to him reads. AmendmentsProblem is a queue that could not be
	// read, stated rather than reported as empty.
	Amendments            amendment.Queue        `json:"amendments"`
	RecommendedAmendments []RecommendedAmendment `json:"recommended_amendments"`
	AmendmentsProblem     string                 `json:"amendments_problem,omitempty"`

	// Services is the product's parts as its supervisor last recorded them, and
	// whether a supervisor is running now. It is not a fifth line: it is carried
	// for the surfaces that read the model, and the one thing in it that waits
	// on a person — a part the supervisor has left down — is on the attention
	// line with its reason. It is nil where nothing was wired to read it.
	Services        *Services `json:"services,omitempty"`
	ServicesProblem string    `json:"services_problem,omitempty"`

	// PartsCPU is each running part's share of one processor core over the
	// last ten minutes, from the readings the parts take of their own
	// processor time (cpuuse.go). It is not a fifth line and asks nothing of
	// anybody; it is empty where no part is recording.
	PartsCPU        []PartCPU `json:"parts_cpu,omitempty"`
	PartsCPUProblem string    `json:"parts_cpu_problem,omitempty"`

	// ProgramManagers is each program manager instance as its one query carries
	// it: its lane, its status, what its report is blocked on, and its open
	// restart requests. It is not a fifth line: nothing here is waiting on a
	// person, and the operator reviews an instance when he chooses. `yoyo status`
	// prints a line per instance under the four, and the channel's hourly line
	// counts the stale ones where it already posts. It is absent where no
	// instance is configured and none has asked for anything.
	ProgramManagers        []ProgramManager `json:"program_managers,omitempty"`
	ProgramManagersProblem string           `json:"program_managers_problem,omitempty"`
	// RoleAvailability is whether each management role is unavailable, since
	// when and why (RoleAvailabilityOf), and RoleAvailabilityProblem a record it
	// could not read. Both are absent where no role was configured to read.
	RoleAvailability        []RoleAvailability `json:"role_availability,omitempty"`
	RoleAvailabilityProblem string             `json:"role_availability_problem,omitempty"`

	// ConversationPasses is each recurring task's last answered pass over the
	// work waiting in its role's conversation: the item first in its order and
	// whether the pass took it. It is not a fifth line, for the reason the
	// program managers are not: it says whether a role's passes reach the top of
	// its queue, and `yoyo status` prints it under the four. See
	// conversationpasses.go.
	ConversationPasses        []ConversationPass `json:"conversation_passes,omitempty"`
	ConversationPassesProblem string             `json:"conversation_passes_problem,omitempty"`

	// MergeQueues is each merge queue and where each change in it stands.
	MergeQueues        []MergeQueueStanding `json:"merge_queues,omitempty"`
	MergeQueuesProblem string               `json:"merge_queues_problem,omitempty"`

	// LandingHolds is each hold standing on landing on a target branch, as of
	// this reading.
	LandingHolds        []runstate.LandingHold `json:"landing_holds,omitempty"`
	LandingHoldsProblem string                 `json:"landing_holds_problem,omitempty"`
	// Epics is which mode the factory is in and, in epic mode, where the epics
	// the operator named stand; nil where none was ever named. See epics.go.
	Epics *Epics `json:"epics,omitempty"`
	// MCPCalls is the MCP calls of the last day, by tool and outcome, with no
	// content; nil where the product has made none. See mcpcalls.go.
	MCPCalls        *MCPCalls `json:"mcp_calls,omitempty"`
	MCPCallsProblem string    `json:"mcp_calls_problem,omitempty"`
	// IntakeQueries is each scheduled intake query, counted with no content;
	// nil where the product has none. See intakequeries.go.
	IntakeQueries        *IntakeQueries `json:"intake_queries,omitempty"`
	IntakeQueriesProblem string         `json:"intake_queries_problem,omitempty"`
	// MainChecks is when the target branch last passed the checks run on its
	// head, and what the latest run came to; nil where none has run. See
	// maincheck.go.
	MainChecks        *MainChecks `json:"main_checks,omitempty"`
	MainChecksProblem string      `json:"main_checks_problem,omitempty"`
	// MainForgeChecks is the same for the forge's results for the branch's
	// head (main_forge_checks); nil where none has been recorded.
	MainForgeChecks *MainChecks `json:"main_forge_checks,omitempty"`

	// SectionHealth is when each section KeptSections keeps was read and, where
	// the latest reading of it failed, why, by the section's name. Only a surface
	// that keeps the sections fills it.
	SectionHealth map[string]SectionHealth `json:"section_health,omitempty"`

	// Titles is this reading's one listing of the tracker, which the rendered
	// lines show every work item they name against. It is nil where no tracker
	// was wired, and the unreadable reading where the tracker could not be
	// listed, so each item is then shown marked rather than bare.
	Titles *WorkItemTitles `json:"-"`
	// WorkItemNames is each work item this reading names, as Titles names it
	// in the operator's form — "(P1, reliability) Retry the merge (ex-7)" —
	// for a surface that lists items from the fields rather than the lines: the
	// dashboard's cards and groupings show these and assemble no name of their
	// own. It is absent where no tracker was wired.
	WorkItemNames map[string]string `json:"work_item_names,omitempty"`
	// WorkItems is every work item in its one state (workitemplaces.go), served
	// at an address of its own rather than with these lines.
	WorkItems *WorkItemList `json:"-"`
	// worksOn is the work on each document (WorkOn, documentepics.go),
	// served with the document rather than with these lines.
	worksOn documentsWork
}

// maxUndecidedReportAge is how long the oldest report nobody has decided about
// may go unanswered before the pile is something waiting on a person rather
// than something a schedule is working through.
//
// A pile is meant to drain on its own: every role files into it, the product
// manager decides about what it is shown, and a recurring task works it on a
// cadence so that neither depends on an operator being at a terminal. The
// failure this catches is that machinery not running or not keeping up, which is
// invisible in any one reading — the pile looks the same the day it stops
// draining as it did the day before — and shows only as the oldest report's age
// climbing past anything a working cadence would leave.
const maxUndecidedReportAge = 7 * 24 * time.Hour

// ReadStanding assembles the four lines from the durable records. It never
// fails as a whole: a source that cannot be read costs its own line and leaves
// the other three, because an operator asking where things stand is worse off
// with nothing than with the three quarters the harness could answer, as long as
// the missing quarter says so.
func ReadStanding(ctx context.Context, sources Sources) Standing {
	now := sources.now()
	sources = sources.oneRunReading().lookingOnce()
	sources = sources.scanningEpicLogsEarly()
	// The tracker is asked twice in all, both at once, starting now
	// (sharedlisting.go).
	Step(ctx, "asking the tracker for the admitted and ready work")
	reach := readTrackerReach(ctx, sources)
	ctx, sources, shared := sources.sharing(ctx)
	shared.start(ctx)
	defer shared.finish()
	standing := Standing{
		ObservedAt:   now,
		Running:      []RunningRun{},
		Working:      []WorkingTurn{},
		NotStartable: []Refused{},
		NeedsHuman:   []Attention{},
	}

	Step(ctx, "reading the runs in flight")
	running, paused, unreadableRuns, runningProblem := readRunning(ctx, sources, now)
	standing.Running, standing.PausedRuns, standing.RunningProblem = running, paused, runningProblem
	standing.LeftProcesses, standing.LeftProcessesProblem = readLeftProcesses(sources)
	standing.Dispatching, standing.DispatchingProblem = readDispatching(sources, now)
	// Which slot each run occupies, and which slots are free, from the reading
	// the scheduler makes. It is read only where the runs could be read: a
	// slot said to be free over runs nobody could list would be the confident
	// emptiness this refuses.
	if runningProblem == "" {
		standing.DeveloperSlots = readSlots(sources, standing.Running)
		standing.RunningSays = standing.RunningFigure()
	}
	standing.SlotHolders, standing.SlotHoldersProblem = readSlotHolders(sources, now)

	Step(ctx, "reading the conversations with a turn in flight")
	standing.Working, standing.WorkingProblem = readWorking(sources, now)
	if waits, ok := sources.Conversations.(interface {
		WaitingTurns() ([]runstate.ConversationWait, error)
	}); ok {
		var err error
		standing.Waiting, err = waits.WaitingTurns()
		if err != nil {
			standing.WaitingProblem = fmt.Sprintf("the waiting conversation turns could not be read: %v", err)
		}
	}

	// The switches and the directives are read once and used twice: they are why
	// admitted work is not being pulled, and they are themselves things waiting on
	// a person. Reading them twice would be two chances for the two lines to
	// disagree about one file.
	Step(ctx, "reading the holds, the pause and the directives")
	switches := readSwitches(sources)
	if switches.intakeHeld {
		busy, slotsProblem := len(standing.Dispatching), runningProblem
		for _, run := range running {
			if !run.documentLanding && run.HoldsNoSlot == "" {
				busy++
			}
		}
		if slotsProblem != "" {
			busy = -1
		}
		if line, braked := HeldLineOf(switches.intake, sources.Capacity, busy, slotsProblem, sources.BrakeProbeOverdueAfter, now); braked {
			standing.HeldLine = &line
		}
	}
	Step(ctx, "reading the work that cannot start")
	refused, waits, queue, stall, notStartableProblem := readNotStartable(ctx, sources, switches, running, now)
	standing.NotStartable = refused
	standing.StartsStopped = waits.startsStopped
	standing.AlsoHeld = waits.alsoHeld
	// Read only where the runs could be read: an item called claimed with no run
	// over runs nobody could list would be the confident emptiness this refuses.
	if runningProblem == "" {
		carried := map[string]bool{}
		for _, run := range slices.Concat(standing.Running, standing.PausedRuns) {
			carried[run.WorkItemID] = true
		}
		for _, dispatch := range standing.Dispatching {
			carried[dispatch.WorkItemID] = true
		}
		standing.ClaimedNoRun, standing.ClaimedNoRunProblem = readClaimedNoRun(ctx, sources, carried)
	}
	standing.Admitted = len(queue.Entries)
	standing.AwaitingDecision = waits.awaitingDecision
	standing.AwaitingCarryOut = waits.awaitingCarryOut
	standing.AwaitingWork = waits.awaitingWork
	standing.AwaitingTime = waits.awaitingTime
	workWaits := waits.onWork
	standing.AwaitingNamedEpics = waits.awaitingNamedEpics
	standing.CarryOutsRefused = waits.carryOutsRefused
	standing.CarryOutsUnattempted = waits.carryOutsUnattempted
	standing.Startable = len(waits.startable)
	standing.StartableItems = waits.startable
	standing.AdmittedItems = waits.admitted
	// A run in flight for an item supersedes whatever the scheduler last said
	// about why it had not started, even while the run's clearing write is
	// still owed, so neither list carries the old reason beside the run.
	carried := make(map[string]bool, len(running))
	for _, run := range running {
		carried[run.WorkItemID] = true
	}
	for _, items := range [][]WorkItemRef{standing.AdmittedItems, standing.StartableItems} {
		for i := range items {
			if carried[items[i].WorkItemID] {
				items[i].SchedulingWait, items[i].WaitReason = nil, ""
			}
			markSchedulingWait(&items[i], now, sources.SchedulingWaitProblemAfter)
		}
	}
	// The waits listed on their own are the ones no other listing names: a
	// refused item carries its kept reason inside its refusal.
	standing.SchedulingWaits = []WorkItemRef{}
	standing.SchedulingWaitProblems = []WorkItemRef{}
	for _, item := range refused {
		carried[item.WorkItemID] = true
	}
	for _, item := range standing.AdmittedItems {
		if item.SchedulingWait == nil || carried[item.WorkItemID] {
			continue
		}
		standing.SchedulingWaits = append(standing.SchedulingWaits, item)
		if item.SchedulingWaitProlonged {
			standing.SchedulingWaitProblems = append(standing.SchedulingWaitProblems, item)
		}
	}
	standing.WaitingForSlot = waits.slotWait
	standing.DocumentsWaitingForSlot, standing.DocumentsWaitingProblem = readDocumentWaits(sources)
	standing.DocumentsHeld, standing.DocumentsHeldProblem = readHeldDocuments(sources)
	if waits.groups != nil {
		standing.NotStartableGroups = waits.groups
		standing.NotStartableForOperator = ForOperator(waits.groups)
	}
	standing.NotStartableProblem = notStartableProblem
	slots := emptySlotsReading{free: -1, startable: standing.Startable, intake: switches.intake, held: switches.intakeHeld}
	if notStartableProblem != "" {
		slots.startable = -1
	}
	if runningProblem == "" && sources.Capacity > 0 {
		busy := len(standing.Dispatching)
		for _, run := range running {
			if !run.documentLanding && run.HoldsNoSlot == "" {
				busy++
			}
		}
		slots.free = max(sources.Capacity-busy, 0)
	}
	standing.EmptySlots, standing.EmptySlotsProblem = readEmptySlots(sources, slots, paused, now)
	// The provider's usage window is read out of the same stall the refusals are
	// worded from, rather than derived a second time here: one reading of one
	// silence, said in two places, is the rule this whole package holds.
	if stall.Reason == ReasonProviderWindow || stall.Reason == ReasonProviderAway {
		standing.Paused = stall.Says
	}
	// The provider answering nobody is carried whole as well as said, and it is
	// read again here rather than only through the stall: the stall is dropped
	// where it stopped nothing, and a login that expired over an empty queue is
	// still a login the operator has to renew before anything can happen.
	if switches.providerAway {
		standing.ProviderOutage = &switches.providerOutage
		if standing.Paused == "" {
			standing.Paused = switches.providerOutage.Says()
		}
	}
	// The provider holding every role is the other pause, read from the refusal
	// log and the parked runs rather than from the session choosing work: on
	// 2026-09-08 that session was idle over items waiting on a decision, and the
	// role that would have decided was the one being refused, so the watch log
	// never said a window at all. The session's own account wins where it has
	// one, because it is the same window said with less inference; this says it
	// where nothing else does.
	hold, holdProblem := CapacityHoldOf(sources, now)
	if hold.Holding {
		standing.CapacityHold = &hold
		if standing.Paused == "" {
			standing.Paused = hold.Says()
		}
	}
	// What is parked or held on capacity one at a time is read from the same
	// records the hold and the running line are read from, and carried whole
	// rather than said: a run asleep on a reset is still on the running line,
	// and this is where a surface finds out that it is asleep.
	Step(ctx, "reading what the provider is holding back")
	standing.CapacityBlocked = CapacityBlockedOf(sources, now)
	standing.readEntries("work held on provider capacity", joinProblems(standing.CapacityBlocked.RunsProblem, standing.CapacityBlocked.ConversationsProblem), standing.CapacityBlocked.Attention()...)

	// The pile is read once and used three times: for how it stands, for the
	// findings in it that need the operator, and for the reports waiting on a
	// role. Two readings of one pile a moment
	// apart could disagree about whether a report is handled.
	Step(ctx, "reading the reports and their handlings")
	reports, handlings, pileProblem := readPile(sources)
	standing.Reports, standing.ReportsProblem = summarizePile(reports, handlings, pileProblem, now)
	standing.Reports = standing.Reports.ReadBy(sources.ReportReaders)
	standing.ReportsSays = standing.Reports.StatusLine()
	// An escalated stoppage is a finding while its item is still admitted and not
	// parked: an item the operator retired, or closed after doing what was asked,
	// and an item the Lead Product Manager parked are read from the same queue the
	// not-startable line was read from. A queue that could not be read admits
	// nothing this reading can see, and that must not read as every escalation
	// having ended: the findings are read as standing instead, which says one once
	// rather than never. The run's change being gone is asked of the repository,
	// by the same look the held work is read with.
	var items EscalatedItems
	if notStartableProblem == "" || len(queue.Entries) > 0 {
		inQueue := make(map[string]EscalatedItem, len(queue.Entries))
		for _, entry := range queue.Entries {
			inQueue[entry.ID] = EscalatedItem{Admitted: true, Parked: entry.Parking.Reason()}
		}
		items = func(id string) EscalatedItem { return inQueue[id] }
	}
	actions, actionsProblem := readOperatorActions(reports, handlings, pileProblem, sources, items, Looking(ctx, sources.Remains, nil))
	// The reports waiting on a role by name follow the operator's findings: a
	// critical one stands out under its role's head, never under his.
	passedOver, passedOverProblem := readPassedOver(sources)
	var filed, escalated []Attention
	for _, action := range actions {
		if action.OperatorAction != nil && action.OperatorAction.ReportID != "" {
			filed = append(filed, action)
		} else {
			escalated = append(escalated, action)
		}
	}
	standing.readEntries("findings in the reports", pileProblem, filed...)
	standing.readEntries("escalated stoppages", actionsProblem, escalated...)
	actions = append(actions, readAddressedReports(reports, handlings, pileProblem, passedOver)...)
	// The proposed changes are read once and used three times, as the switches
	// are: they are the queue's count and age, each undecided one is a thing
	// waiting on a person, and the batches their owners argued on a recurring
	// pass are findings for the operator beside the pile's. The recommendations
	// are read off the passes' own reports.
	Step(ctx, "reading the proposed changes to documents")
	amendments := readAmendments(sources, now)
	standing.Amendments = amendments.queue
	standing.RecommendedAmendments = amendments.recommended
	if standing.RecommendedAmendments == nil {
		standing.RecommendedAmendments = []RecommendedAmendment{}
	}
	standing.AmendmentsProblem = joinProblems(amendments.problem, amendments.sweepProblem)
	batches := amendments.batchAttention()
	standing.readEntries("recommended changes", joinProblems(amendments.problem, amendments.sweepProblem), batches...)
	actions = append(actions, batches...)
	// The documents waiting for approval are read once and used twice, like
	// the switches: they are on the line, and the ones it names as the
	// operator's are put to him on the page with the proposed changes that are
	// his, so the page and the line cannot disagree about one conversation.
	Step(ctx, "reading the documents waiting for a decision")
	documents := readDocuments(sources)
	standing.OperatorDecisions, standing.OperatorDecisionsProblem = amendments.operatorDecisions(documents.attention)
	standing.OperatorDecisionsProblem = joinProblems(standing.OperatorDecisionsProblem, documents.problem)
	// An item whose written design waits only on a person, for his approval or
	// to be put in place, is not counted as waiting on the architect's design
	// anywhere.
	standing.NotStartable, standing.NotStartableGroups = withoutFinishedDesignHolds(standing.NotStartable, standing.NotStartableGroups, documents.attention)
	if standing.NotStartableGroups != nil {
		standing.NotStartableForOperator = ForOperator(standing.NotStartableGroups)
	}

	Step(ctx, "reading what waits on a person")
	needs, needsProblem := readNeedsHuman(sources, switches, actions, amendments, documents, standing.readEntries)
	needsProblem = joinProblems(needsProblem, joinProblems(actionsProblem, passedOverProblem))
	// The provider answering nobody is on the attention line whatever the queue
	// holds, because what ends it is a person, and it is the first thing on it:
	// every role waits on it, so nothing else on the line can move until it
	// ends. It is carried by its own entry, with the command that ends a lapsed
	// login, rather than by the stall it causes, which is left off the line below.
	if switches.providerAway {
		needs = append([]Attention{sources.OutageAttention(switches.providerOutage)}, needs...)
		standing.readEntries(entriesOfSwitches, strings.Join(switches.problems, "; "), needs[0])
	}
	// A target branch the harness will not catch up to the remote's is on the
	// attention line whatever else is stopping the choosing, for the reason the
	// outage is: only a person settles it. Where it is what stops the choosing
	// the stall below carries the first; every other one is added here.
	standing.DivergedTargets = switches.diverged
	for index, diverged := range switches.diverged {
		if index == 0 && stall.Reason == ReasonDivergedTarget {
			continue
		}
		needs = append(needs, divergedTargetAttention(diverged))
		standing.readEntries(entriesOfSwitches, strings.Join(switches.problems, "; "), needs[len(needs)-1])
	}
	// The hold is waiting on a person in the one way a window is not: the window
	// lifts on the provider's clock, and the configuration that let it hold every
	// role is the operator's to change.
	standing.readEntries("provider capacity hold", holdProblem)
	if attention, held := hold.Attention(); held {
		needs = append(needs, attention)
		standing.readEntries("provider capacity hold", holdProblem, attention)
	}
	needsProblem = joinProblems(needsProblem, holdProblem)
	// A pile whose oldest undecided report has been waiting longer than any
	// working cadence would leave it is waiting on a person, whatever else is
	// running. Nothing else says so: the pile is not work, so no queue holds it,
	// and the reports themselves are filed and forgotten by the roles that filed
	// them.
	//
	// Reports that no pass reads at all, hers included, are named at once
	// rather than after the week, with how many and for whom: nothing else will
	// ever read them. Which pass reads them is read from the configuration now
	// and never from the reports, so a pass enabled later takes them off this
	// line. A reading with no configuration says nothing either way.
	switch {
	case sources.ReportReaders != nil && standing.Reports.UnreachedSays() != "":
		needs = append(needs, unreadReportsAttention(standing.Reports))
	case standing.Reports.OldestAge > maxUndecidedReportAge:
		needs = append(needs, reportsAttention(standing.Reports))
	}
	// The pile's sibling: a queue of proposed changes whose oldest undecided one
	// has waited longer than any working cadence would leave it. The undecided
	// proposals are each named on the line already; what this adds is the age,
	// which a list of them is not.
	if aged, waiting := amendments.ageAttention(); waiting {
		needs = append(needs, aged)
		standing.readEntries("proposed changes", amendments.problem, aged)
	}
	// A stall that is holding admitted work back and is nobody else's line to
	// carry is attention in its own right. Nothing else reports it: a live session
	// choosing nothing over a ready queue is a state no record announces, and the
	// only thing that ever said it was the silence afterwards. The provider
	// answering nobody is the exception, already carried first by its own entry.
	if waiting, attention := stall.Waiting(); attention && !(stall.Reason == ReasonProviderAway && switches.providerAway) {
		// A divergence's stall names its reason, which is every divergence's, so
		// its entry is keyed to the branch it is about like the ones above.
		if stall.Reason == ReasonDivergedTarget && len(switches.diverged) > 0 {
			waiting.ID = divergedTargetAttentionID(switches.diverged[0])
		}
		needs = append(needs, waiting)
		standing.readEntries(entriesOfQueue, notStartableProblem, waiting)
	}
	// A part of the product the supervisor has stopped restarting is down and
	// not coming back on its own, which is the design's degraded state reaching
	// the standing surfaces: it is said here with the reason the supervisor
	// recorded, and the record is carried whole beside the lines.
	Step(ctx, "reading the product's services")
	standing.Services, standing.ServicesProblem = readServices(ctx, sources)
	standing.PartsCPU, standing.PartsCPUProblem = readPartsCPU(sources, now)
	// The tracker is listed once, for the program managers' opening lists and,
	// below, for the titles every line is read beside.
	var listed []beads.WorkItem
	var listedErr error
	if sources.Tracker != nil {
		listed, listedErr = sources.list(ctx, "")
	}
	Step(ctx, "reading the program managers' lane reports")
	standing.ProgramManagers, standing.ProgramManagersProblem = readProgramManagers(sources, listed, listedErr)
	// What a program manager's report lists as blocked on a human is said
	// where the operator already looks, once per item.
	laneBlocks := laneHumanBlockAttention(standing.ProgramManagers)
	standing.readEntries("program managers' reports", standing.ProgramManagersProblem, laneBlocks...)
	needs = append(needs, laneBlocks...)
	Step(ctx, "reading the recurring passes over conversation work")
	standing.ConversationPasses, standing.ConversationPassesProblem = ReadConversationPasses(sources)
	Step(ctx, "reading the merge queues")
	standing.MergeQueues, standing.MergeQueuesProblem = ReadMergeQueuesAt(sources.MergeQueues, now, sources.MergeQueueStepOverdueAfter)
	sayReturnedWaits(standing.MergeQueues, sources.Runs)
	// The running figure says the approved changes waiting in the queues beside
	// the runs being worked on, so it is said again now the queues are read.
	if runningProblem == "" {
		standing.RunningSays = standing.RunningFigure()
		standing.NoDeveloperSays = standing.UnderWayWithNoDeveloper()
	}
	standing.LandingHolds, standing.LandingHoldsProblem = ReadLandingHolds(sources.LandingHolds, sources.now())
	Step(ctx, "reading the named epics")
	standing.Epics = readEpics(ctx, sources, standing, slices.Concat(needs, Gated(queue)), needsProblem, listed, listedErr)
	// A finding admitted naming an epic that did not join is a question the harness
	// put to the operator, so it is among what needs his decision.
	epicEntries := standing.Epics.findingAttention()
	// A step an open epic waits on that its role's passes ran out on waits on
	// nobody who will move it, so it is a problem of that role's, said where
	// the operator looks first (epicstepnottaken.go).
	epicEntries = append(epicEntries, standing.Epics.stepNotTakenAttention()...)
	standing.readEntries("named epics", standing.Epics.entriesUnread(), epicEntries...)
	needs = append(needs, epicEntries...)
	// A conversation whose turn cannot be made small enough to send takes no
	// turn until the harness is fixed, and nothing else says so
	// (conversationturntoolarge.go).
	tooLarge := readConversationsTurnTooLarge(sources)
	standing.readEntries("conversations stopped", documents.problem, tooLarge...)
	needs = append(needs, tooLarge...)
	standing.readEntries("epics held by parked work", joinProblems(runningProblem, standing.Epics.entriesUnread()))
	if runningProblem == "" {
		standing.settleEmptySlotsForEpics(slots.free, stall.Reason == ReasonOperatorHold)
		// Epic work held only by parked items past the idle limit is a stall of
		// the whole factory, said here and woken for (epicparked.go).
		parkedStall, idleProblem := standing.settleParkedStall(sources, now)
		standing.readEntries("epics held by parked work", idleProblem, parkedStall...)
		needs = append(needs, parkedStall...)
	}
	// Each ready item is put under its own reason, and only what has none is
	// left as a stall (notstarted.go).
	if waits.places != nil {
		waits.places.reasons = waits.places.reasons.underEpics(standing.Epics)
		needs = standing.settleNotStarted(waits.places.reasons, stall, sources, slots.free, needs)
	}
	markOutside(standing.DocumentsWaitingForSlot, standing.Epics)
	standing.MCPCalls, standing.MCPCallsProblem = ReadMCPCalls(sources.MCPCalls, now)
	standing.IntakeQueries, standing.IntakeQueriesProblem = ReadIntakeQueries(sources.IntakeQueries)
	standing.MainChecks, standing.MainForgeChecks, standing.MainChecksProblem = ReadMainChecks(sources.MainChecks)
	down := standing.Services.Attention()
	standing.readEntries("services", standing.ServicesProblem, down...)
	needs = append(needs, down...)
	needsProblem = joinProblems(needsProblem, standing.ServicesProblem)
	// A running part whose build cannot read a key the configuration now
	// carries shows a person the decoder's error and nothing else, so it is
	// said here naming the part, its build, and the keys.
	mismatches, mismatchProblem := readConfigMismatches(sources)
	standing.readEntries("settings a running part cannot read", mismatchProblem)
	for _, mismatch := range mismatches {
		needs = append(needs, configMismatchAttention(mismatch))
		standing.readEntries("settings a running part cannot read", mismatchProblem, needs[len(needs)-1])
	}
	needsProblem = joinProblems(needsProblem, mismatchProblem)
	// Every product pass is raised after three failed executions. Preserve the
	// earlier pre-turn signal at two failures without listing a pass twice.
	Step(ctx, "reading the recurring passes' failures")
	standing.FactoryProblems, standing.FactoryProblemsProblem = ReadPassFailures(sources)
	if standing.FactoryProblems == nil {
		standing.FactoryProblems = []Attention{}
	}
	standing.readEntries("failing passes", standing.FactoryProblemsProblem, standing.FactoryProblems...)
	raised := map[string]bool{}
	for _, entry := range standing.FactoryProblems {
		raised[entry.ID] = true
		needs = append(needs, entry)
	}
	// More than one copy of a part running is a factory problem as well: a copy
	// nobody accounts for posts, pulls, or reads beside the one that should.
	copies := standing.Services.CopiesAttention()
	standing.readEntries("services", standing.ServicesProblem, copies...)
	standing.FactoryProblems = append(standing.FactoryProblems, copies...)
	needs = append(needs, copies...)
	// A supervisor whose forge checks all fail on the system certificate store
	// cannot reach GitHub at all, which is a problem with the whole factory.
	failure, certificateProblem := ReadForgeCertificate(sources, standing.Services)
	standing.readEntries("forge certificate", joinProblems(certificateProblem, standing.ServicesProblem))
	if failure != nil {
		entry := forgeCertificateAttention(*failure)
		standing.readEntries("forge certificate", certificateProblem, entry)
		standing.FactoryProblems = append(standing.FactoryProblems, entry)
		needs = append(needs, entry)
	} else if certificateProblem != "" {
		standing.FactoryProblemsProblem = joinProblems(standing.FactoryProblemsProblem, certificateProblem)
	}
	// A disk the factory uses short of free space stops every checkout and
	// check once it fills, and nothing else would say so before it did.
	low, lowProblem := ReadLowDiskSpace(sources)
	standing.readEntries("free disk space", lowProblem)
	if low != nil {
		entry := lowDiskSpaceAttention(*low)
		standing.readEntries("free disk space", lowProblem, entry)
		standing.FactoryProblems = append(standing.FactoryProblems, entry)
		needs = append(needs, entry)
	}
	standing.FactoryProblemsProblem = joinProblems(standing.FactoryProblemsProblem, lowProblem)
	// A release tag pushed with no published release leaves the install script
	// giving the version before it, which nothing else would say.
	Step(ctx, "reading the release tags with no published release")
	unpublished, unpublishedProblem := ReadUnpublishedTags(sources)
	standing.readEntries("unpublished release tags", unpublishedProblem, unpublished...)
	standing.FactoryProblems = append(standing.FactoryProblems, unpublished...)
	needs = append(needs, unpublished...)
	standing.FactoryProblemsProblem = joinProblems(standing.FactoryProblemsProblem, unpublishedProblem)
	// A provider whose CLI will not run what developers, or reviewers and
	// reading architects, are launched with holds that whole class of work until
	// a check finds it fixed. It lifts by itself, but while it stands it is said
	// here and on the attention line, so a person sees it without having read
	// the one report it filed when it opened.
	Step(ctx, "reading what the provider is holding and how much of each account's usage limit is spent")
	providerHeld := readProviderHolds(sources)
	standing.readEntries("provider holds", providerHeld.problem, providerHeld.entries...)
	standing.FactoryProblems = append(standing.FactoryProblems, providerHeld.entries...)
	needs = append(needs, providerHeld.entries...)
	standing.FactoryProblemsProblem = joinProblems(standing.FactoryProblemsProblem, providerHeld.problem)
	// A usage window past the configured share is degraded capacity. It is a
	// factory problem and nobody's move, so it is not on the attention line:
	// the window lifts on the provider's clock, and a refusal when it comes is
	// waited out by the harness and said where refusals are.
	standing.UsageWindows = ReadUsageWindows(sources.UsageWindows, sources.UsageAccounts, sources.UsageWindowDegradedPercent, now)
	degraded := standing.UsageWindows.Degraded()
	standing.readEntries("provider usage", standing.UsageWindows.Problem, degraded...)
	standing.FactoryProblems = append(standing.FactoryProblems, degraded...)
	standing.OwnerInterventions = ReadOwnerInterventions(sources, now)
	standing.RaisedItems = ReadRaisedItems(ctx, sources, now)
	// A watch session draining past its bound without restarting is a factory
	// problem whatever the queue holds: it pulls nothing until it restarts, and
	// from every other record it reads as a session at work. It is on the
	// attention line already where it is also what stops ready work.
	overrun, overrunProblem := readDrainOverrun(sources, now)
	standing.readEntries("session draining", overrunProblem)
	if overrun != nil {
		entry, _ := overrun.Waiting()
		standing.readEntries("session draining", overrunProblem, entry)
		standing.FactoryProblems = append(standing.FactoryProblems, entry)
		if stall.Reason != ReasonDrainOverrun {
			needs = append(needs, entry)
		}
	} else if overrunProblem != "" {
		standing.FactoryProblemsProblem = joinProblems(standing.FactoryProblemsProblem, overrunProblem)
	}
	// Each item waiting on the architect's design is a factory problem of hers,
	// P0 first, and on the attention line, which is where `yoyo status` says it.
	// An item whose design she has written, and which waits only on a person
	// to approve it or put it in place, is said once, as that step, rather than
	// as hers.
	waitingOnDesign := withoutFinishedDesigns(DesignWaits(queue, now), documents.attention)
	standing.readEntries(entriesOfQueue, notStartableProblem, slices.Concat(waitingOnDesign, workWaits)...)
	standing.FactoryProblems = append(standing.FactoryProblems, waitingOnDesign...)
	// Each item held on unfinished work is a problem of its own naming that
	// work, so the Blocked list's group for it says what each waits on. It is
	// not put on the attention line, which counts these in the not-startable
	// line already.
	standing.FactoryProblems = append(standing.FactoryProblems, workWaits...)
	needs = append(needs, waitingOnDesign...)
	// A merge queue entry the queue has made no progress with past the bound,
	// or whose merge GitHub will not make by itself, holds every approved
	// change behind it, and the queue's own record is a file nobody reads by
	// accident, so it is a factory problem and on the attention line.
	queueOverdue := MergeQueueOverdue(standing.MergeQueues)
	standing.readEntries("merge queues", standing.MergeQueuesProblem, queueOverdue...)
	standing.FactoryProblems = append(standing.FactoryProblems, queueOverdue...)
	needs = append(needs, queueOverdue...)
	if len(waitingOnDesign) > 0 {
		if _, problem := readNeedsDesignSince(sources); problem != "" {
			needsProblem = joinProblems(needsProblem, problem)
		}
	}
	needsProblem = joinProblems(needsProblem, standing.FactoryProblemsProblem)
	Step(ctx, "reading the failing tasks, stalls and checks that could not run")
	failing, failingProblem := ReadFailingTasks(sources)
	standing.readEntries("failing tasks", failingProblem)
	for _, task := range failing {
		if !raised[task.Task] {
			needs = append(needs, FailingTaskAttention(task))
			standing.readEntries("failing tasks", failingProblem, needs[len(needs)-1])
		}
	}
	needsProblem = joinProblems(needsProblem, failingProblem)
	refusedPass, refusedPassProblem := ReadRefusedDocumentPass(sources)
	standing.readEntries("refused document pass", refusedPassProblem)
	if refusedPass != nil {
		needs = append(needs, FailingTaskAttention(*refusedPass))
		standing.readEntries("refused document pass", refusedPassProblem, needs[len(needs)-1])
	}
	needsProblem = joinProblems(needsProblem, refusedPassProblem)
	refusedLanding, refusedLandingProblem := ReadRefusedHeaderLanding(sources)
	standing.readEntries("refused landing", refusedLandingProblem)
	if refusedLanding != nil {
		needs = append(needs, FailingTaskAttention(*refusedLanding))
		standing.readEntries("refused landing", refusedLandingProblem, needs[len(needs)-1])
	}
	needsProblem = joinProblems(needsProblem, refusedLandingProblem)
	// A pass that reported findings and left no trace of them is the role's
	// problem to move rather than a person's, and is said with the role as its
	// mover until a pass of the same task takes a turn again.
	untraced, untracedProblem := ReadUntracedPasses(sources)
	standing.readEntries("untraced passes", untracedProblem)
	for _, pass := range untraced {
		needs = append(needs, untracedPassAttention(pass))
		standing.readEntries("untraced passes", untracedProblem, needs[len(needs)-1])
	}
	needsProblem = joinProblems(needsProblem, untracedProblem)
	// The factory having pulled nothing and completed no pass for longer than
	// its limit is said here as well as reported: the report is filed once, when
	// the supervisor notices, and this is where it stands until it clears.
	factoryStall, factoryStallProblem := ReadFactoryStall(sources)
	standing.readEntries("factory stall", factoryStallProblem)
	if factoryStall != nil {
		needs = append(needs, factoryStallAttention(*factoryStall))
		standing.readEntries("factory stall", factoryStallProblem, needs[len(needs)-1])
	}
	needsProblem = joinProblems(needsProblem, factoryStallProblem)
	// The tracker not answering listings is said here with since when, from the
	// record every listing writes, rather than learned from whichever pass or
	// docket last failed on one.
	unanswered, unansweredProblem := ReadTrackerUnanswered(sources)
	standing.readEntries("tracker listings", unansweredProblem)
	if unanswered != nil {
		needs = append(needs, trackerUnansweredAttention(*unanswered))
		standing.readEntries("tracker listings", unansweredProblem, needs[len(needs)-1])
	}
	needsProblem = joinProblems(needsProblem, unansweredProblem)
	// A check that keeps saying it could not run is said here once it has done
	// so on several changes in a row: each run says so only on itself, and a
	// gap that long is every change since landing without the check.
	//
	// A test that failed and then passed on its rerun is counted from the same
	// read, every one of them carried for a script, and one that has done so
	// three times within seven days is said here, as the development manager's,
	// until seven days pass without it doing so again: each run says so only on
	// itself, and the check counted as passed every time.
	unrun, reruns, unrunProblem := ReadCheckRecords(sources)
	standing.readEntries("check records", unrunProblem)
	for _, check := range unrun {
		needs = append(needs, unrunCheckAttention(check))
		standing.readEntries("check records", unrunProblem, needs[len(needs)-1])
	}
	standing.RerunPassedTests = reruns
	for _, test := range reruns {
		if test.Recurring {
			needs = append(needs, rerunPassedTestAttention(test))
			standing.readEntries("check records", unrunProblem, needs[len(needs)-1])
		}
	}
	needsProblem = joinProblems(needsProblem, unrunProblem)
	// A heavy check's place kept for leftover processes is said here because
	// every other run's check of that name on the machine is waiting behind it,
	// and the permit's own record is a file nobody reads by accident.
	kept, keptProblem := ReadKeptHeavyChecks(sources)
	standing.readEntries("heavy checks", keptProblem)
	for _, place := range kept {
		needs = append(needs, keptHeavyCheckAttention(place))
		standing.readEntries("heavy checks", keptProblem, needs[len(needs)-1])
	}
	needsProblem = joinProblems(needsProblem, keptProblem)
	// Held work is on both lines for the reason handed-off work below is, and says
	// a different thing on each: the queue's line says why nothing pulls each
	// item, and this says who has to move and how many items are waiting on them.
	queued := Held(standing.AwaitingDecision, standing.AwaitingCarryOut)
	// Work marked for a conversation is on both lines and says a different thing
	// on each: the queue's line says why nothing pulls it, and this says who has
	// to open the conversation. A reader looking for what waits on a person must
	// not have to read the queue to find the longest wait there is.
	queued = append(queued, HandedOff(queue)...)
	// A human gate is on both lines for the same reason and is the plainest case
	// of it: the queue says the item will not be pulled, and this says that the
	// reason is a step reserved for a person and that nothing else will ever take
	// it. An operator who only read the queue's line would be reading a wait.
	queued = append(queued, Gated(queue)...)
	standing.readEntries(entriesOfQueue, notStartableProblem, queued...)
	standing.NeedsHuman = append(needs, queued...)
	// A run record this reading read past is a factory problem, and on the
	// attention line so `yoyo status` names it too: it is left out of every
	// section that lists runs, so saying nothing would hide it. It is said once
	// every section has read, whichever of them met it first.
	// Any of the reading's listings of the runs may be the one that names a
	// record, so any of them failing may be why one is no longer named.
	Step(ctx, "reading the run records that will not read")
	standing.readEntries(entriesOfRuns, joinProblems(runningProblem, standing.CapacityBlocked.RunsProblem))
	for _, run := range readPastRuns(sources.Runs, unreadableRuns) {
		entry := unreadableRunAttention(run)
		standing.readEntries(entriesOfRuns, "", entry)
		standing.FactoryProblems = append(standing.FactoryProblems, entry)
		standing.NeedsHuman = append(standing.NeedsHuman, entry)
	}
	// A pile that could not be read is said on the line the pile would have been
	// said on, as well as in its own field. The field is what a script reads and
	// the line is what a person reads, and a failure only the script can see is
	// one nobody sees.
	standing.NeedsHumanProblem = joinProblems(needsProblem, standing.ReportsProblem)
	// Every work item a person reads here is shown with its priority, labels,
	// and title from this one listing. A tracker that cannot be listed costs the
	// titles and nothing else: the lines above are all still true without them,
	// and each item is shown marked as unreadable rather than bare.
	if sources.Tracker != nil {
		if listedErr == nil {
			standing.Titles = NewWorkItemTitles(listed, sources.TrackerPrefixes...)
		} else {
			// The configuration names the product's prefix; the runs in flight
			// name theirs too, for a reading made without a configuration.
			prefixes := slices.Clone(sources.TrackerPrefixes)
			for _, run := range standing.Running {
				prefixes = append(prefixes, workref.PrefixOf(run.WorkItemID))
			}
			standing.Titles = UnreadableWorkItemTitles(standing.ObservedAt, prefixes...)
		}
	}
	// The move to the new home stops new work on every product on the
	// machine, so it is said in the banner ahead of the team pause. A provider
	// pause already said there does not account for the acts and messages the
	// move refuses, so the move is said after it rather than left out.
	if sources.Moving != nil {
		if moving, underway, err := sources.Moving.Underway(); err != nil {
			standing.MovingProblem = fmt.Sprintf("whether the state is being moved to the new home could not be read: %v", err)
		} else if underway {
			standing.Moving = &moving
			if standing.Paused == "" {
				standing.Paused = moving.Says()
			} else {
				standing.Paused = strings.TrimSuffix(standing.Paused, ".") + "; " + moving.Says()
			}
		}
	}
	// The team pause stops new work on every factory sharing the repository,
	// which is more than the limit below stops, so it is said in the banner
	// ahead of it, and after anything that stops more than new work.
	if sources.TeamPause != nil {
		if pause, set, err := sources.TeamPause.Fetched(ctx); err != nil {
			standing.TeamPauseProblem = fmt.Sprintf("the team pause could not be read from this machine's copy: %v", err)
		} else if set {
			standing.TeamPause = &pause
			if standing.Paused == "" {
				standing.Paused = pause.Says()
			}
		}
	}
	// The limit on pull requests waiting for a person to merge is said in the
	// banner where nothing else is: every other banner stops more than new
	// work, so it is the first thing to say when it stands, and this says the
	// rest once it lifts. It is worded after the titles are read, so each pull
	// request's item is named with its title from this same listing.
	Step(ctx, "reading the pull requests waiting to merge")
	waiting, waitingProblem := WaitingPullRequestsOf(sources)
	standing.WaitingPullRequestsProblem = waitingProblem
	if waiting.Reached() {
		standing.WaitingPullRequests = &waiting
		if standing.Paused == "" {
			standing.Paused = SayWaitingPullRequests(waiting, standing.Titles)
		}
	}
	teamWaits, teamProblem := WaitingForTeamMerge(sources)
	standing.WaitingForTeamMerge = withTrackerTitles(teamWaits, standing.Titles)
	standing.WaitingForTeamMergeProblem = teamProblem
	standing.WaitingForTeamMerge, standing.BatchPullRequestSays, standing.BatchPullRequestProblem =
		ApplyBatchRoute(sources, standing.WaitingForTeamMerge, standing.ObservedAt)
	for _, item := range standing.WaitingForTeamMerge {
		standing.WaitingForTeamMergeSays = append(standing.WaitingForTeamMergeSays, "Waiting for the team's merge: "+item.Says())
	}
	standing.RecordsNotShared, standing.RecordsNotSharedSays, standing.RecordsNotSharedProblem = RecordsNotShared(sources)
	standing.TeamBranchUpdates, standing.TeamBranchUpdateProblem = ReadTeamBranchUpdates(sources.TeamBranchUpdates)
	for _, update := range standing.TeamBranchUpdates {
		standing.TeamBranchUpdateSays = append(standing.TeamBranchUpdateSays, update.Says()...)
	}
	// A run waiting for GitHub at its merge step is said in the banner where
	// nothing else is, because GitHub not answering stops every landing, and a
	// surface that lists only the running runs would otherwise not show it.
	if standing.Paused == "" {
		standing.Paused = SayWaitingForGitHub(standing.PausedRuns, standing.Titles)
	}
	standing.sayWaits()
	standing.WorkItemNames = standing.Titles.Names(standing.namedItems()...)
	for index := range standing.NeedsHuman {
		standing.NeedsHuman[index].titles = standing.Titles
	}
	// The items waiting on design are named with their titles in the factory
	// problems as they are on the attention line.
	for index := range standing.FactoryProblems {
		if standing.FactoryProblems[index].WorkItemID != "" {
			standing.FactoryProblems[index].titles = standing.Titles
		}
	}
	// Everything broken, stalled, blocked, or degraded, as one list, built
	// once every entry it is drawn from carries its titles; then the line takes
	// any of them that is the operator's and it does not carry yet.
	var fixing []beads.WorkItem
	if listedErr == nil {
		fixing = listed
	}
	Step(ctx, "reading the tidying of finished work handed to the development manager")
	standing.HandedOnTasks, standing.FactoryProblemsProblem = readHandedOnTasks(sources, standing.FactoryProblemsProblem)
	standing.SetProblems(fixing)
	// SetProblems groups the Blocked list as if epic mode were off; the reading
	// knows the epics, so it groups the list again under them.
	scope := epicScopeOf(standing.Epics, sources.Epics, reports, handlings)
	standing.GroupUnderEpics(scope)
	Step(ctx, "reading whether each management role is unavailable")
	standing.RoleAvailability, standing.RoleAvailabilityProblem = ReadRoleAvailability(sources, scope, now)
	for index := range standing.NeedsHuman {
		standing.NeedsHuman[index].titles = standing.Titles
	}
	for index := range standing.ProgramManagers {
		standing.ProgramManagers[index] = citeProgramManager(standing.ProgramManagers[index], standing.Titles)
	}
	Step(ctx, "working out the state each work item is in")
	standing.WorkItems = readWorkItemList(ctx, sources, &standing, waits.places, scope, listed, listedErr)
	standing.sayWorkItemPlaces()
	standing.MarkItemEntries()
	standing.NameServedPassages(listed)
	var members []EpicItems
	var membersErr error
	if sources.Epics != nil {
		members, membersErr = NamedEpicItems(sources.Epics)
	}
	standing.NameDocumentWork(listed, listedErr, members, membersErr)
	standing.TrackerListing = shared.listingAge()
	standing.TrackerReach = reach
	return standing
}

// namedItems is every work item the reading carries a field for, which is
// what WorkItemNames names.
func (s Standing) namedItems() []string {
	var ids []string
	for _, run := range s.Running {
		ids = append(ids, run.WorkItemID)
	}
	for _, run := range s.PausedRuns {
		ids = append(ids, run.WorkItemID)
	}
	for _, refused := range s.NotStartable {
		ids = append(ids, refused.WorkItemID)
	}
	for _, items := range [][]WorkItemRef{s.AdmittedItems, s.StartableItems, s.SchedulingWaits, s.SchedulingWaitProblems} {
		for _, item := range items {
			ids = append(ids, item.WorkItemID)
		}
	}
	for _, entry := range s.NeedsHuman {
		ids = append(ids, entry.WorkItemID)
	}
	for _, decision := range s.OperatorDecisions {
		ids = append(ids, decision.WorkItems...)
	}
	if s.WaitingPullRequests != nil {
		for _, request := range s.WaitingPullRequests.Waiting {
			ids = append(ids, request.WorkItemID)
		}
	}
	for _, item := range s.WaitingForTeamMerge {
		ids = append(ids, item.WorkItemID)
	}
	for _, instance := range s.ProgramManagers {
		for _, entries := range [][]LaneEntry{instance.Completed, instance.HandedOff} {
			for _, entry := range entries {
				ids = append(ids, entry.Item)
			}
		}
		for _, block := range instance.BlockedOnAHuman {
			ids = append(ids, block.Item)
		}
	}
	return ids
}

// readRunning is the developer runs in flight, priced from the same recorded
// evidence `yoyo cost` reads. A run whose price cannot be read is reported as
// unpriceable rather than as free, which is the rule every cost surface here
// already holds.
//
// In flight is runstate.Status.InFlight and nothing wider: the store's listing
// already answers in those terms, and the predicate is applied here as well so
// that this count is the status's own whatever listing it was handed. The
// scheduler reads the same predicate for the slots and epics already taken,
// which is what lets its refusals be checked against this line.
//
// A run paused on work its item waits on is returned apart, as the second list:
// it holds no developer slot, so counting it as running would say a slot is
// taken that the scheduler will fill.
//
// A run record that will not read is read past and returned as the third list
// rather than failing every run in flight with it (unreadableruns.go).
func readRunning(ctx context.Context, sources Sources, now time.Time) ([]RunningRun, []RunningRun, []UnreadableRun, string) {
	diskHeld := ""
	if sources.DiskHold != nil {
		diskHeld = sources.DiskHold.DiskHeld()
	}
	if sources.Runs == nil {
		return nil, nil, nil, "nothing was wired to read the runs in flight"
	}
	states, unreadable, err := readInFlight(sources.Runs)
	if err != nil {
		return nil, nil, nil, fmt.Sprintf("the runs in flight could not be read: %v", err)
	}
	running := make([]RunningRun, 0, len(states))
	var paused []RunningRun
	// The remedy for a run with no process behind it depends on whether its
	// item's status lets the run be taken up, so the tracker is asked, once and
	// only where some run needs it (ItemStatuses).
	statusOf := sources.ItemStatuses(ctx)
	for _, state := range states {
		if !state.Status.InFlight() {
			continue
		}
		run := RunningRun{
			RunID:               state.RunID,
			WorkItemID:          state.WorkItemID,
			Title:               state.WorkItemTitle,
			Labels:              append([]string(nil), state.WorkItemLabels...),
			recordedSlot:        state.RecordedSlot(),
			SlotMoved:           state.SlotMoveSays(),
			Backend:             state.Backend,
			Model:               modelOf(state.ProviderModel, state.ProviderResolvedModel),
			Effort:              strings.TrimSpace(state.ProviderEffort),
			EffortDescription:   state.ProviderEffortDescription,
			Account:             state.AccountAlias,
			Subagents:           state.SubagentsSays(),
			Phase:               runstate.PhaseShown(state.Phase),
			Stage:               StageOf(state.Phase),
			ResumingIntegration: state.ResumingIntegration(),
			Checks:              checksOf(state, now),
			AfterReply:          afterReplyOf(state, now),
			Install:             installOf(state),
			Environments:        state.EnvironmentsStillToCheckSays(),
			ProcessStop:         state.LatestProcessStopSays(),
			Unrecorded:          state.UnrecordedContinuationsSays(),
			StartedAt:           state.StartedAt,
			Elapsed:             now.Sub(state.StartedAt),
			// A run nothing has priced yet is stated as unpriced rather than as free.
			// It is overwritten below by whatever the ledger actually says.
			UnknownCost: "no priced invocation is recorded for it yet",
		}
		if presence, ok := sources.Runs.(RunPresence); ok {
			// A reading that could not be made says nothing: the line then reads as it
			// did before this could be asked, rather than calling a run dead on the
			// strength of a stamp nobody could read.
			if found, err := presence.Presence(state, DefaultDeadClaimThreshold, now); err == nil && !found.Found {
				run.NoProcess = found.Says
				run.NoProcessRemedy = runstate.DeadRunRemedyFor(state, DefaultDeadClaimThreshold, statusOf(state.WorkItemID))
			} else if err == nil && state.RedeployStop != nil && state.RedeployStop.ForProcessStop() {
				// A run an operator's stop put down has no process behind it from
				// the moment it stopped, and is said so at once rather than after
				// the quiet a dead process is given: a run picked up again clears
				// the stop as it is taken.
				run.NoProcess = "no process is carrying it since it was stopped for a restart"
				run.NoProcessRemedy = runstate.DeadRunRemedyFor(state, DefaultDeadClaimThreshold, statusOf(state.WorkItemID))
			}
		}
		// A stop that cannot be read is left off the line rather than failing the
		// reading, as the run summary leaves it off; the run itself fails its step
		// on it (runstate.Store.StopRequested).
		if stops, ok := sources.Runs.(RunStops); ok {
			if request, requested, err := stops.StopRequested(state.RunID); err == nil && requested {
				run.Stopping = state.StoppingSays(request, now)
			}
		}
		if slots, ok := sources.Runs.(RunSlots); ok && state.HoldsDeveloperSlot() && !slots.HoldsDeveloperSlotNow(state, now) {
			run.HoldsNoSlot = "the process that was working on it is gone, so it holds no developer slot and the scheduler counts that slot free"
			if state.SlotReleased() {
				run.HoldsNoSlot = "the harness freed its developer slot because no live worker is behind it, so the scheduler counts that slot free"
			}
		}
		price, err := sources.Runs.Price(state.WorkItemID)
		if err != nil {
			run.UnknownCost = fmt.Sprintf("what it has spent could not be read: %v", err)
		} else {
			for _, priced := range price.Runs {
				if priced.RunID != state.RunID {
					continue
				}
				run.CostUSD, run.UnknownCost = priced.CostUSD, priced.Unknown
				run.Tokens = priced.Tokens
				run.CostText = priced.Tokens.CostText(priced.CostUSD)
				break
			}
		}
		run.Evidence, run.EvidenceAt = evidenceOf(state)
		run.waitingForEpic = state.EpicWait != nil
		run.Subagents = subagentCallsOf(sources.Runs, state, run.NoProcess == "", run.Subagents)
		// A confirmed document's landing holds no developer slot either, but it is
		// running rather than paused: it is listed with the running and kept out
		// of the developer slots (readSlots).
		run.documentLanding = state.HoldsDocumentLanding()
		if run.documentLanding {
			run.DocumentPublication = true
			run.Publishes = publishesOf(state)
		}
		if !state.HoldsDeveloperSlot() && !run.documentLanding {
			// A run parked on a wait has no process behind it by design: nothing
			// holds it until the wait ends and the scheduler continues it. Saying
			// no process can be found behind it would draw an ordinary wait as a
			// dead run, so that is kept for a run parked on nothing.
			if state.AwaitsContinuation() || state.ForgeWait != nil {
				run.NoProcess, run.NoProcessRemedy = "", ""
			}
			run.PausedSince = state.UpdatedAt
			if state.EpicWait != nil {
				run.WaitingOn = state.EpicWait.Summary()
				run.PausedSince = state.EpicWait.Since
			} else if state.ReadingGuardWait.Waiting() {
				run.WaitingOn = state.ReadingGuardWait.Summary()
				run.WaitingOnReadingGuard = true
				run.PausedSince = state.ReadingGuardWait.Since
			} else if state.DependencyPause != nil {
				run.WaitingOn = state.DependencyPause.Summary()
			} else if state.CIWait.Waiting() {
				run.WaitingOn = state.CIWait.Summary()
				run.WaitingForCI = true
				run.CIWaited = state.CIWait.Waited(now)
				run.CIDecided = state.CIWait.DecidedSays()
			}
			if asked := state.RecoveryContinuation; state.RecoveryContinuationOutstanding(runstate.RecoverContinue) && asked.Waiting != "" {
				run.ContinuationWaiting = fmt.Sprintf("the development manager's request %s to continue it has not started: %s", asked.RequestID, asked.Waiting)
			}
			if wait := state.ContinuationWait; wait != nil && state.AwaitsContinuation() {
				run.NotContinued = fmt.Sprintf("not continued since %s: %s", wait.Since.Local().Format("2006-01-02 15:04 MST"), wait.Why)
			}
			if state.ForgeWait != nil {
				run.WaitingForGitHub = state.ForgeWait.Says()
				run.PausedSince = state.ForgeWait.Since
			}
			run.wait = waitOf(state, run, true, diskHeld)
			paused = append(paused, run)
			continue
		}
		if state.SpendWait != nil {
			run.WaitingForRemote = state.SpendWait.Summary()
			run.RemoteWaited = state.SpendWait.Waited(now)
			run.RemoteTries = state.SpendWait.Tries
		}
		run.wait = waitOf(state, run, false, diskHeld)
		running = append(running, run)
	}
	for _, runs := range [][]RunningRun{running, paused} {
		sort.SliceStable(runs, func(first, second int) bool {
			if !runs[first].StartedAt.Equal(runs[second].StartedAt) {
				return runs[first].StartedAt.Before(runs[second].StartedAt)
			}
			return runs[first].RunID < runs[second].RunID
		})
	}
	return running, paused, unreadable, ""
}

// readDispatching is the dispatches standing in a wait on the tracker. A reading
// wired with no watch log has none to report, which is every reading from before
// a session could record one.
func readDispatching(sources Sources, now time.Time) ([]DispatchWait, string) {
	if sources.Sessions == nil {
		return nil, ""
	}
	sessions, err := sources.Sessions.List()
	if err != nil {
		return nil, fmt.Sprintf("whether a dispatch is waiting out the tracker could not be read: %v", err)
	}
	waiting := WaitingOnTracker(sessions, now)
	if len(waiting) == 0 {
		return nil, ""
	}
	return waiting, ""
}

// readSlots is which developer slot each run in flight occupies and which are
// free, read from the same derivation the scheduler fills the free slots from,
// over the labels each run recorded at its claim, and what each slot prefers as
// execution.developer_slots says in the configuration this reading was given. A
// slot preferring nothing is carried too, so a surface can say so. It answers
// nothing where the configuration allows no developer run. The runs are given
// their slot in place.
func readSlots(sources Sources, running []RunningRun) []DeveloperSlotStanding {
	if sources.Capacity <= 0 {
		return nil
	}
	inFlight := make([]developerslot.Run, 0, len(running))
	for _, run := range running {
		if run.documentLanding || run.HoldsNoSlot != "" {
			continue
		}
		inFlight = append(inFlight, developerslot.Run{
			RunID:      run.RunID,
			WorkItemID: run.WorkItemID,
			Labels:     run.Labels,
			StartedAt:  run.StartedAt,
			Slot:       run.recordedSlot,
		})
	}
	assignment := developerslot.Assign(sources.Capacity, sources.Slots, inFlight)
	slots := make([]DeveloperSlotStanding, 0, len(assignment.Slots))
	for _, slot := range assignment.Slots {
		if slot.Free() {
			slots = append(slots, DeveloperSlotStanding{Slot: slot, Says: freeSlotSays(slot)})
			continue
		}
		slots = append(slots, DeveloperSlotStanding{Slot: slot, Says: slotDescribed(slot)})
		for index := range running {
			if running[index].RunID == slot.RunID {
				running[index].Slot = slot.Number
				running[index].SlotPrefers = slot.Preferred
				running[index].SlotDedicated = slot.Dedicated
				running[index].SlotSays = "in " + slotDescribed(slot)
				if working := slot.Working(running[index].Labels); working != "" {
					running[index].SlotSays += ", " + working
				}
			}
		}
	}
	return slots
}

// holdingSlots is how many of the running runs hold a developer slot, by the
// rule readSlots places them by: a document's landing is counted on its own,
// and a run whose worker is gone holds none. It is what the capacity line says
// is in the slots, so that line and the health check's slot holders count the
// same runs, and what decides that every slot is taken, so that is never said
// beside a slot counted free.
func holdingSlots(running []RunningRun) int {
	holding := 0
	for _, run := range running {
		if !run.documentLanding && run.HoldsNoSlot == "" {
			holding++
		}
	}
	return holding
}

// readSlotHolders is what the harness counts as holding each developer slot,
// read off the runs in flight by the store's own rule.
func readSlotHolders(sources Sources, now time.Time) ([]runstate.SlotHolder, string) {
	holders, ok := sources.Runs.(RunSlotHolders)
	if sources.Runs == nil || !ok {
		return nil, ""
	}
	states, _, err := readInFlight(sources.Runs)
	if err != nil {
		return nil, fmt.Sprintf("what holds the developer slots could not be read: %v", err)
	}
	return holders.SlotHolders(states, now), ""
}

// checksOf is where a run's check stage stands, for a run that is in it: what
// the stage has spent of its bound and which check it is on, in the record's
// own words. A run in any other phase says nothing here, and so does a record
// written before the stage was recorded.
func checksOf(state runstate.State, now time.Time) string {
	if state.Phase != runstate.PhaseChecking || state.CheckStage == nil || !state.CheckStage.Running() {
		return ""
	}
	return state.CheckStage.Describe(now)
}

// afterReplyOf is what a run in flight says while its developer's session is
// waiting out background work after its final reply, and empty for any other
// run: a finished wait is the attempt's history rather than where it stands.
func afterReplyOf(state runstate.State, now time.Time) string {
	if state.Phase != runstate.PhaseDeveloping || state.AfterReply == nil || !state.AfterReply.Waiting() {
		return ""
	}
	return state.AfterReply.Describe(now)
}

// installOf is what a run in flight says while it waits to try an install step
// again, or for the machine to be able to start a check's programs, and empty
// for any other run.
func installOf(state runstate.State) string {
	if state.InstallWait != nil {
		return state.InstallWait.Describe()
	}
	if waiting := state.MachineWaitingOn(); waiting != nil {
		return waiting.Describe()
	}
	return ""
}

// readWorking is the persona conversations with a turn in flight. A conversation
// nobody is holding is not listed at all: this line counts work happening now,
// and a record of every conversation the product has ever had would make the
// count mean nothing.
func readWorking(sources Sources, now time.Time) ([]WorkingTurn, string) {
	if sources.Conversations == nil {
		return nil, "nothing was wired to read the conversations"
	}
	recorded, err := sources.Conversations.Recorded()
	if err != nil {
		return nil, fmt.Sprintf("the conversations could not be read: %v", err)
	}
	working := make([]WorkingTurn, 0, len(recorded))
	var unanswered []string
	for _, conversation := range recorded {
		identity := runstate.ConversationIdentity{Agent: conversation.Agent, Role: conversation.Role}
		if identity.Agent == "" {
			identity.Agent = string(conversation.Role)
		}
		inFlight, problem := InFlight(sources.Conversations, identity)
		if problem != "" {
			unanswered = append(unanswered, fmt.Sprintf("%s (%s)", identity, problem))
			continue
		}
		if !inFlight {
			continue
		}
		working = append(working, WorkingTurn{
			Agent:             identity.Agent,
			Role:              conversation.Role,
			Backend:           conversation.Backend,
			Model:             modelOf(conversation.ProviderModel, conversation.ProviderResolvedModel),
			Effort:            strings.TrimSpace(conversation.ProviderEffort),
			EffortDescription: conversation.ProviderEffortDescription,
			Turns:             conversation.Turns,
			Since:             conversation.UpdatedAt,
			Elapsed:           now.Sub(conversation.UpdatedAt),
		})
	}
	sort.SliceStable(working, func(first, second int) bool {
		return working[first].Agent < working[second].Agent
	})
	if len(unanswered) > 0 {
		// The conversations that did answer are still reported. What is said beside
		// them is which ones this reading cannot speak for, because a count that
		// silently skipped them would be a count somebody trusts.
		return working, "whether a turn is in flight could not be asked of " + strings.Join(unanswered, "; ")
	}
	return working, ""
}

// Stage is the part of a run a phase belongs to, in the words a pipeline shows:
// not yet started, the developer's part, the checks, the reviewer's part, and the
// harness's landing. It is owned here so that no surface keeps its own list of
// which phase is which.
type Stage string

// publishesOf is what a document publication run publishes, in words: the
// document by id and title, or the week's moves of document headers.
func publishesOf(state runstate.State) string {
	switch {
	case state.Document != nil:
		document := state.Document.Candidate.Artifact
		if title := strings.TrimSpace(document.Title); title != "" && document.ID != "" {
			return fmt.Sprintf("document %s (%s)", document.ID, title)
		}
		if document.ID != "" {
			return "document " + document.ID
		}
		return "a document its record does not name"
	case state.Headers != nil:
		return "the week's moves of document headers"
	}
	return "a document its record does not name"
}

const (
	// StageStarting is a run that has not recorded a phase yet: it is still
	// being set up, and nothing is developing it.
	StageStarting Stage = "starting"
	// StageDeveloping is the developer at work.
	StageDeveloping Stage = "developing"
	// StageChecking is the run's checks, which the harness runs on the
	// developer's change; no developer is working while they run.
	StageChecking Stage = "checking"
	// StageReviewing is the independent review.
	StageReviewing Stage = "reviewing"
	// StageIntegrating is everything after an approval: the promotion and what
	// settles it.
	StageIntegrating Stage = "integrating"
	// StageUnknown is a run whose phase this build does not know, most often one
	// a newer build wrote: it may belong to any of the three, so it is shown on
	// its own rather than filed under one it may not be in.
	StageUnknown Stage = "unknown"
)

// StageOf folds a phase onto its stage. No phase recorded is a run still
// starting; every phase this build knows after the review is the harness's; a
// phase it does not know is StageUnknown.
func StageOf(phase runstate.Phase) Stage {
	switch phase {
	case "":
		return StageStarting
	case runstate.PhaseDeveloping:
		return StageDeveloping
	case runstate.PhaseChecking:
		return StageChecking
	case runstate.PhaseReviewing:
		return StageReviewing
	}
	if !phase.Valid() {
		return StageUnknown
	}
	return StageIntegrating
}

// modelOf is the model a record says an invocation ran on: the identifier the
// provider resolved the selector to where it reported one, and the selector
// itself otherwise. A selector such as "opus" floats; the resolved identifier is
// what was actually spent, so it is preferred where the record has it.
func modelOf(selector, resolved string) string {
	if strings.TrimSpace(resolved) != "" {
		return resolved
	}
	return selector
}

// InFlight reports whether a process is holding one agent's conversation right
// now, and why the question could not be answered when it could not. It
// observes the hold and acquires nothing, so asking costs the conversation
// nothing: every surface asks this of every conversation, and the answer must
// never be the reason the next question is answered differently.
//
// A failure to ask is not an answer. Reporting one as in flight would say every
// agent at once was mid-turn whenever the state directory could not be opened,
// which is both wrong and the opposite of what anybody would do about it.
func InFlight(conversations Conversations, identity runstate.ConversationIdentity) (bool, string) {
	inFlight, err := conversations.InFlight(identity)
	if err != nil {
		return false, err.Error()
	}
	return inFlight, ""
}

// switches is what has stopped the harness choosing work, read once for both the
// line that says which items are not startable and the line that says who has to
// act.
type switches struct {
	operator     runstate.OperatorHold
	operatorHeld bool
	intake       runstate.IntakeHold
	intakeHeld   bool
	// providerOutage is the provider answering nobody, and providerAway whether
	// that stands. It is read with the switches because it is read the way they
	// are — one file under the product, present or absent — and said the way
	// they are: as what stops the choosing, and as something waiting on a person.
	providerOutage runstate.ProviderOutage
	providerAway   bool
	// diverged is every target branch recorded as one the harness will not
	// catch up to the remote's.
	diverged []runstate.DivergedTarget
	// pausing are the unresolved directives that stop work, in the order they were
	// recorded.
	pausing []directive.Directive
	// problems are the switches that could not be read. A switch nobody can read is
	// never reported as clear: an operator told nothing is holding the line, by a
	// reading that could not open the hold file, has been told the one thing that
	// is worse than nothing.
	problems []string
}

func readSwitches(sources Sources) switches {
	var read switches
	if sources.OperatorHolds == nil {
		read.problems = append(read.problems, "nothing was wired to read the operator's pause")
	} else if hold, held, err := sources.OperatorHolds.Held(); err != nil {
		read.problems = append(read.problems, fmt.Sprintf("the operator's pause could not be read: %v", err))
	} else {
		read.operator, read.operatorHeld = hold, held
	}
	if sources.IntakeHolds == nil {
		read.problems = append(read.problems, "nothing was wired to read the intake hold")
	} else if hold, held, err := sources.IntakeHolds.Held(); err != nil {
		read.problems = append(read.problems, fmt.Sprintf("the intake hold could not be read: %v", err))
	} else {
		read.intake, read.intakeHeld = hold, held
	}
	if sources.ProviderOutages != nil {
		if outage, standing, err := sources.ProviderOutages.Standing(); err != nil {
			read.problems = append(read.problems, fmt.Sprintf("whether the provider is answering could not be read: %v", err))
		} else {
			read.providerOutage, read.providerAway = outage, standing
		}
	}
	if sources.DivergedTargets != nil {
		if diverged, err := sources.DivergedTargets.Standing(); err != nil {
			read.problems = append(read.problems, fmt.Sprintf("whether a target branch stands diverged from the remote's could not be read: %v", err))
		} else {
			read.diverged = diverged
		}
	}
	if sources.Directives == nil {
		read.problems = append(read.problems, "nothing was wired to read the recorded directives")
	} else if recorded, err := sources.Directives.List(); err != nil {
		read.problems = append(read.problems, fmt.Sprintf("the recorded directives could not be read: %v", err))
	} else {
		for _, given := range recorded {
			if given.Pauses() {
				read.pausing = append(read.pausing, given)
			}
		}
	}
	return read
}

// readNotStartable is every admitted item nothing will pull, with the refusal
// that stops it, how much admitted work this reading saw in all, and the stall
// that is actually holding some of it back.
//
// The refusals come from four places and each is the real one. An entry the
// queue itself calls unready carries the queue's own account. An item whose
// unfinished children already carry its execution carries those children, in the
// backlog's own words, because the scheduling pass will never pull it and an
// operator told otherwise is sent to investigate a stall that is not one. An
// item an unresolved directive pauses carries that directive, because the
// pipeline refuses to commit to the work for exactly that reason. Everything
// else is pullable, and what is left is the pass-level refusal — a switch, a
// full machine, nothing choosing — which is a fact about the harness said once
// against each item it actually stops.
//
// The order the four are asked in is the scheduling pass's own, so an item
// several of them stop is refused here for the same one the pass would name.
//
// The stall it returns is the one that stopped at least one item. A stall over
// an empty queue is a state of the machine and not something waiting on
// anybody, so it is returned as no stall at all rather than as attention nobody
// asked for.
//
// The held counts it returns are counted over every item held after a stopped
// run, in-flight work left out: the entries the refusals list as held, and the
// held items they do not (Standing.AlsoHeld), each once. Counting only the
// first left a held item the tracker marks in progress or deferred, or one
// also parked or labelled needs-design, out of the head and the attention
// line while the health check listed it.
//
// The groups come out in a fixed order (waitGroups.list), and the items in
// each in the queue's order, so the same records give the same answer on
// every reading.
func readNotStartable(ctx context.Context, sources Sources, held switches, running []RunningRun, now time.Time) ([]Refused, heldWork, backlog.Queue, Stall, string) {
	if sources.Tracker == nil {
		return nil, heldWork{}, backlog.Queue{}, Stall{}, "nothing was wired to read the admitted work"
	}
	queue, coverage, holds, gateProblem, err := readQueue(ctx, sources)
	if err != nil {
		return nil, heldWork{places: &queuePlaces{err: err}}, backlog.Queue{}, Stall{}, fmt.Sprintf("the admitted work could not be read: %v", err)
	}
	// An item a run is already carrying is on the running line. Naming it here as
	// well would report the machine working as work that will not start.
	inFlight := make(map[string]struct{}, len(running))
	for _, run := range running {
		inFlight[run.WorkItemID] = struct{}{}
	}
	// Why nothing more is being chosen, worked out once and by the derivation every
	// other surface reads. It names no reason when the harness would start the next
	// pullable item, which is what makes a pullable item's absence from this line
	// mean something.
	taken := holdingSlots(running)
	stopped := whyNothingStarts(sources, held, taken, now)
	reasons := startReasonsOf(sources, stopped, held, now)
	stopped = reasons.unstarted(stopped, sources, taken, now, slices.DeleteFunc(slices.Clone(queue.Entries), func(entry backlog.Entry) bool {
		_, carried := inFlight[entry.ID]
		return carried || !entry.Ready || len(coverage.Covering(entry.ID)) > 0 || pausedBy(held.pausing, entry.ID) != nil
	}))
	refusal := stopped.Refusal()
	places := queuePlacesOf(queue, coverage, holds, held, reasons)
	// What the stall could not read is said whatever the queue holds. It is a
	// gap in this reading rather than a fact about the work, so a queue with
	// nothing in it must not swallow it below. What could not be read about the
	// gates is carried the same way and for the same reason.
	problem := joinProblems(stopped.Problem, gateProblem)

	// Whether the stall actually stopped anything. A stall over an empty queue is
	// a state of the machine rather than something waiting on a person, and the
	// attention line must not be given one.
	stalled := false
	waits := heldWork{admitted: make([]WorkItemRef, 0, len(queue.Entries)), startable: []WorkItemRef{}}
	refused := make([]Refused, 0, len(queue.Entries))
	// The work a decision to wait can still be waiting for: what is admitted and
	// what a run is carrying. Anything else has been closed, and a wait on it is
	// over.
	unfinished := make(map[string]bool, len(queue.Entries)+len(inFlight))
	for _, entry := range queue.Entries {
		unfinished[entry.ID] = true
	}
	for id := range inFlight {
		unfinished[id] = true
	}
	waits.unfinished = unfinished
	waits.startsStopped = startsStoppedBy(stopped, held)
	groups := newWaitGroups(stopped, held)
	groups.unfinished = unfinished
	// A full machine refuses nothing. Every developer slot being taken is the
	// harness working, and an item ready behind it is the next one started as a
	// run finishes — so it is counted as startable and on a line of its own, and
	// never filed as not startable. On 2026-09-27 forty-five such items were
	// counted as work "nothing will pull", and the operator asked what he was
	// meant to do about it.
	full := stopped.Reason == ReasonNoCapacity
	if full {
		refusal = ""
	}
	var slotWait *SlotWait
	for _, entry := range queue.Entries {
		waits.admitted = append(waits.admitted, waitingWorkRef(entry))
		if _, carried := inFlight[entry.ID]; carried {
			continue
		}
		paused := pausedBy(held.pausing, entry.ID)
		covering := coverage.Covering(entry.ID)
		switch {
		case !entry.Ready:
			waits.count(entry)
			waits.countCarryOuts(sources.Decisions, sources.Runs, entry, now)
			kind := entry.HoldKind()
			held := Refused{WorkItemID: entry.ID, Title: entry.Title, Reason: entry.Hold(), Kind: kind}
			if kind == backlog.HeldForAPerson {
				held.HeldSince = entry.AwaitingSince
				held.RunID = entry.AwaitingRun
				held.MergeQueued = entry.AwaitingMergeQueue
				held.MergeQueueHandedBack = entry.MergeQueueHandedBack
				held.AwaitingNamedEpics = entry.AwaitingNamedEpics
			}
			refused = append(refused, held)
			groups.add(entry, kind)
		case len(covering) > 0:
			// A covered item is not stalled and never will be: nothing is holding it
			// back that clearing a switch or freeing a slot would release, so the
			// pass-level refusal below must not be the one it carries.
			refused = append(refused, Refused{WorkItemID: entry.ID, Title: entry.Title,
				Reason: backlog.CoveredReason(covering), Kind: backlog.HeldCovered})
			groups.add(entry, backlog.HeldCovered)
		case paused != nil:
			refused = append(refused, Refused{WorkItemID: entry.ID, Title: entry.Title,
				Reason: fmt.Sprintf("paused for unresolved directive %s: %s",
					paused.ID, singleLine(paused.Unresolved, maxRefusalBytes)),
				Kind: backlog.HeldByDirective})
			groups.add(entry, backlog.HeldByDirective)
		case refusal != "":
			refused = append(refused, Refused{WorkItemID: entry.ID, Title: entry.Title, Reason: refusal, Kind: backlog.HeldByStall})
			groups.add(entry, backlog.HeldByStall)
			stalled = true
		default:
			// Nothing refuses it: this is the work the harness starts next, now or,
			// on a full machine, as soon as a slot frees.
			ref := waitingWorkRef(entry)
			waits.startable = append(waits.startable, ref)
			if full {
				if slotWait == nil {
					slotWait = &SlotWait{Slots: sources.Capacity, InFlight: holdingSlots(running), Items: []WorkItemRef{}}
				}
				slotWait.Ready++
				slotWait.Items = append(slotWait.Items, ref)
			}
		}
	}
	if !stalled {
		stopped = Stall{}
	}
	for i := range refused {
		for _, entry := range queue.Entries {
			if entry.ID != refused[i].WorkItemID {
				continue
			}
			if kept := waitingWorkReason(entry, refused[i].Reason, now, sources.SchedulingWaitProblemAfter); kept != "" {
				refused[i].Reason += "; " + kept
			}
		}
	}
	oldestHoldFirst(refused)
	if slotWait != nil {
		slotWait.said()
	}
	waits.groups = groups.list()
	waits.places = places
	waits.slotWait = slotWait
	alsoHeld, alsoProblem := readAlsoHeld(ctx, sources, holds, refused, inFlight)
	waits.alsoHeld = alsoHeld
	waits.countAlsoHeld(holds, alsoHeld)
	problem = joinProblems(problem, alsoProblem)
	if len(held.problems) > 0 {
		problem = joinProblems(problem, strings.Join(held.problems, "; "))
	}
	return refused, waits, queue, stopped, problem
}

// oldestHoldFirst orders the items held after a stopped run by how long each has
// been held, oldest first, in the places those items already take in the list;
// every other refusal keeps its place in the product manager's order. The held
// items are the ones somebody has to act on, and a reader scanning thirty of them
// wants the one that has waited longest at the top, not wherever its priority
// put it. One whose moment is unknown goes after those whose moment is known,
// in the order it arrived.
func oldestHoldFirst(refused []Refused) {
	var places []int
	var held []Refused
	for place, item := range refused {
		if item.Kind == backlog.HeldForAPerson {
			places = append(places, place)
			held = append(held, item)
		}
	}
	sort.SliceStable(held, func(first, second int) bool {
		one, other := held[first].HeldSince, held[second].HeldSince
		switch {
		case one == nil:
			return false
		case other == nil:
			return true
		default:
			return one.Before(*other)
		}
	})
	for index, place := range places {
		refused[place] = held[index]
	}
}

// heldWork is how much of a reading's not-startable work is held, split by whose
// move it is. It is a pair rather than one figure because they are two different
// people to go to, and it is counted where the refusals are so that the head of
// that line and the entries under it describe one set of items.
type heldWork struct {
	awaitingDecision int
	awaitingCarryOut int
	awaitingWork     int
	awaitingTime     int
	// awaitingNamedEpics is Standing.AwaitingNamedEpics.
	awaitingNamedEpics int
	// unfinished is the work items a decision to wait may still be waiting on.
	unfinished map[string]bool
	// onWork is one entry for each held item counted in awaitingWork, naming
	// the unfinished item it waits on, for the Blocked list's group of work
	// waiting on other work (docs/designs/dashboard-design.md, under "The
	// Blocked list in groups").
	onWork []Attention
	// startable is the other side of the same count: the entries nothing
	// refuses, named rather than counted so the surface that lists them lists
	// the entries the count was taken over. admitted is every entry the reading
	// saw, in the same order, for the same reason.
	startable []WorkItemRef
	admitted  []WorkItemRef
	// startsStopped is the pass-level stall where it refuses every new run
	// start, kept before the stall is dropped for having held no item back.
	startsStopped *StartsStopped
	// carryOutsRefused and carryOutsUnattempted are the held items' recorded
	// decisions the harness has not carried out, by what became of them.
	carryOutsRefused     int
	carryOutsUnattempted int
	// groups is the refused items counted by what they wait on, and slotWait
	// the ready items waiting only for a developer slot.
	groups   []WaitGroup
	slotWait *SlotWait
	// alsoHeld is the held items the refusals do not list as held
	// (Standing.AlsoHeld).
	alsoHeld []Refused
	// places is what placing each item in its state needs of this reading.
	places *queuePlaces
}

// countCarryOuts counts one held item's decisions a gate refused and ones no
// pass attempted, from the item's own triage record. A record that cannot be
// read counts nothing here: the hold's own reason already says the record could
// not be read, which is where that is stated.
//
// Each finding is judged against the decision the one reading of decisions
// finds about its run (runstate.CarryOutFindingsIn), with the run's own record
// read where the runs can be asked for one, so a finding about a decision a
// later one replaced on the run's own record is not counted.
func (h *heldWork) countCarryOuts(decisions Decisions, runs Runs, entry backlog.Entry, now time.Time) {
	if held, _ := entry.Awaits(); !held || decisions == nil {
		return
	}
	counters, err := decisions.Counters(entry.ID)
	if err != nil {
		return
	}
	refused, unattempted := runstate.CarryOutFindingsIn(findingRuns(runs, counters), counters, now)
	h.carryOutsRefused += refused
	h.carryOutsUnattempted += unattempted
}

// runLoader is the one run's record a reading of runs can be asked for. It is
// satisfied by *runstate.Store.
type runLoader interface {
	Load(runID string) (runstate.State, error)
}

// findingRuns is the record of each run the item's carry-out findings are
// about, where runs can be asked for one; a run it cannot load is left out and
// read from the item's triage record alone.
func findingRuns(runs Runs, counters runstate.TriageCounters) []runstate.State {
	loader, ok := runs.(runLoader)
	if !ok {
		return nil
	}
	var loaded []runstate.State
	for _, finding := range counters.CarryOuts {
		if run, err := loader.Load(finding.RunID); err == nil && run.RunID == finding.RunID {
			loaded = append(loaded, run)
		}
	}
	return loaded
}

func (h *heldWork) count(entry backlog.Entry) {
	switch held, carryOut := entry.Awaits(); {
	case !held:
	case entry.AwaitingNamedEpics:
		h.awaitingNamedEpics++
	case carryOut:
		h.awaitingCarryOut++
	case waitingOnWork(entry, h.unfinished):
		h.awaitingWork++
		h.onWork = append(h.onWork, workWaitAttention(entry))
	case entry.AwaitingUntil != nil:
		h.awaitingTime++
	default:
		h.awaitingDecision++
	}
}

// waitingOnWork reports a held entry whose stoppage the development manager
// decided to wait on a work item for, while that item is unfinished. Once it is
// closed the wait is over and the stoppage is hers to decide again.
func waitingOnWork(entry backlog.Entry, unfinished map[string]bool) bool {
	waitsOn := strings.TrimSpace(entry.AwaitingWork)
	return waitsOn != "" && unfinished[waitsOn]
}

// workWaitAttention is one held item waiting on unfinished work, naming it.
func workWaitAttention(entry backlog.Entry) Attention {
	return resolved(Attention{Kind: AttentionHeldWork, ID: entry.ID, WorkItemID: entry.ID,
		HeldWork: &HeldWork{Awaiting: HeldAwaitingWork, Count: 1, WaitsOn: strings.TrimSpace(entry.AwaitingWork)}})
}

// readDrainOverrun reads the watch log for a session draining past its bound
// without restarting.
func readDrainOverrun(sources Sources, now time.Time) (*Stall, string) {
	if sources.Sessions == nil {
		return nil, ""
	}
	sessions, err := sources.Sessions.List()
	if err != nil {
		return nil, fmt.Sprintf("whether a watch session is draining past its bound could not be read: %v", err)
	}
	overrun, over := DrainOverrunOf(sessions, now)
	if !over {
		return nil, ""
	}
	return &overrun, ""
}

// whyNothingStarts is the pass-level stall: the reason a pullable item with
// nothing wrong with it is still not being started, from the records this
// reading holds. The derivation itself is shared, because a channel and a
// terminal that worked this out separately would be two answers to the one
// question an operator asks.
func whyNothingStarts(sources Sources, held switches, running int, now time.Time) Stall {
	conditions := Conditions{
		OperatorHold:   held.operator,
		OperatorHeld:   held.operatorHeld,
		IntakeHold:     held.intake,
		IntakeHeld:     held.intakeHeld,
		ProviderOutage: held.providerOutage,
		ProviderAway:   held.providerAway,
		Diverged:       held.diverged,
		Running:        running,
		Capacity:       sources.Capacity,
		// The reading's own moment, so a provider's usage window this line reports
		// as standing is one that had not lifted when the rest of these lines were
		// read.
		Now: now,
	}
	// The watch log costs a read, so it is passed as the question rather than the
	// answer: the derivation asks for it only where the switches and the capacity
	// did not already settle what has stopped the choosing.
	if sources.Sessions != nil {
		conditions.Sessions = sources.Sessions.List
	}
	return WhyNothingStarts(conditions)
}

// Choosing is the watch sessions still alive, latest transition per session. It
// reads the log per session rather than taking its last line, because one log
// holds every session a product has had and nothing stops two running at once: a
// last entry can be one session stopping while another carries on watching, and
// a reading that took it at face value would report a line that is being pulled
// from as one nobody is pulling from.
//
// It is exported and lives here for the reason the whole package does: which
// sessions are alive is one derivation, and two surfaces folding the same log
// their own way is how they come to disagree.
func Choosing(sessions []runstate.WatchTransition) []runstate.WatchTransition {
	return alive(sessions, func(state runstate.WatchState) bool {
		switch state {
		case runstate.WatchStopped, runstate.WatchIdle, runstate.WatchBlocked:
			// A stopped session is gone; idle and blocked sessions are alive but
			// choosing nothing — the same answer to "is anything being pulled".
			return false
		default:
			return true
		}
	})
}

// Live is the watch sessions that have not stopped, latest transition per
// session, including the idle ones. It is the other reading of the same fold: a
// session polling an empty queue is not choosing anything and is very much a
// process that is running, and the two questions have opposite answers about it.
func Live(sessions []runstate.WatchTransition) []runstate.WatchTransition {
	return alive(sessions, func(state runstate.WatchState) bool {
		return state != runstate.WatchStopped
	})
}

// alive folds a watch log to the last transition of each session and keeps the
// ones a caller counts as still going, newest first. A note about one of a
// session's dispatches is not a transition of the session, so it is read past;
// see runstate.WatchTransition.Note.
func alive(sessions []runstate.WatchTransition, keep func(runstate.WatchState) bool) []runstate.WatchTransition {
	last := make(map[string]runstate.WatchTransition, len(sessions))
	for _, transition := range sessions {
		if transition.Note() {
			continue
		}
		if recorded, seen := last[transition.SessionID]; seen && recorded.At.After(transition.At) {
			continue
		}
		last[transition.SessionID] = transition
	}
	kept := make([]runstate.WatchTransition, 0, len(last))
	for _, transition := range last {
		if keep(transition.State) {
			kept = append(kept, transition)
		}
	}
	sort.SliceStable(kept, func(first, second int) bool {
		if !kept[first].At.Equal(kept[second].At) {
			return kept[first].At.After(kept[second].At)
		}
		return kept[first].SessionID < kept[second].SessionID
	})
	return kept
}

// Queue is the admitted work as the standing reading assembles it, for a surface
// that lists the queue's own facts about an item rather than the four lines —
// `yoyo gate list` reads which items are held by a step only a person can take
// from here. It is exported so that such a surface is a projection of this
// derivation rather than a parallel assembly of it: two readers each calling the
// gate reader over their own choice of tracker slices agree only for as long as
// nobody changes one of them. The problem it returns is readQueue's — what could
// not be read about the gates, where that changed the answer.
func Queue(ctx context.Context, sources Sources) (backlog.Queue, string, error) {
	if sources.Tracker == nil {
		return backlog.Queue{}, "", errors.New("nothing was wired to read the admitted work")
	}
	queue, _, _, problem, err := readQueue(ctx, sources)
	return queue, problem, err
}

// readQueue assembles the admitted work in the product manager's order, the
// coverage over it, and what the harness holds after stopped runs, from the same five
// readings the scheduler makes: the listings that carry the order, the
// tracker's own account of what can be pulled, what the harness is holding for
// a person, the human gates a person has recorded passing, and the work that
// has already been pulled.
//
// The gates are the one of the four whose absence is survivable, so they are
// reported as a problem rather than as a failure. Nothing discharged means every
// declared gate holds, which overstates what is waiting on a person and never
// understates it — and an overstated gate is a line an operator can read and
// dismiss, where the other direction is work started past somebody's step.
func readQueue(ctx context.Context, sources Sources) (backlog.Queue, backlog.Coverage, backlog.Holds, string, error) {
	// What the harness holds for a person is read first, because it asks the
	// repository about every stopped run and needs nothing from the tracker: a
	// standing's tracker commands are already under way and answer while it
	// reads. A tracker that fails is still the failure reported.
	var held backlog.Holds
	var heldErr error
	if sources.Stoppages != nil {
		held, heldErr = HeldForAPerson(ctx, sources.Stoppages, sources.Decisions, sources.Remains, sources.waitedOn())
	}
	var admitted []beads.WorkItem
	for _, status := range backlogStatuses {
		items, err := sources.list(ctx, status)
		if err != nil {
			return backlog.Queue{}, nil, backlog.Holds{}, "", err
		}
		admitted = append(admitted, items...)
	}
	trackerCtx, cancel := sources.bounded(ctx)
	defer cancel()
	ready, err := sources.Tracker.Ready(trackerCtx)
	if err != nil {
		return backlog.Queue{}, nil, backlog.Holds{}, "", fmt.Errorf("list the work items the tracker reports as ready: %w", err)
	}
	pullable := make([]string, 0, len(ready))
	for _, item := range ready {
		pullable = append(pullable, item.ID)
	}
	if heldErr != nil {
		return backlog.Queue{}, nil, backlog.Holds{}, "", holdsUnread{fmt.Errorf("read what the harness is holding back after stopped runs: %w", heldErr)}
	}
	var discharged map[string][]string
	unread := ""
	switch {
	case sources.Gates == nil:
		unread = "nothing was wired to read them"
	default:
		passed, err := sources.Gates.DischargedGates()
		if err != nil {
			unread = err.Error()
		} else {
			discharged = passed
		}
	}
	queue := backlog.Order(admitted, pullable, held, discharged)
	// Since when each item has waited on the architect's design, so the refusal
	// says it as the scheduler's does. What could not be read is said with the
	// factory problems, where the time is shown.
	if since, _ := readNeedsDesignSince(sources); since != nil {
		queue = queue.WithNeedsDesignSince(since)
	}
	// What could not be read is reported only where it changed the answer. No
	// admitted item declares a gate on most readings, and a line that announced an
	// unread source every time would be a line reporting a gap that cost nothing —
	// which is how a caveat stops being read. Where it did cost something, the
	// count is said, because that is exactly what is being overstated.
	problem := ""
	if unread != "" && queue.Gated() > 0 {
		problem = fmt.Sprintf("the steps a person has recorded taking could not be read (%s), so all %d item(s) waiting on such a step are reported as still waiting on somebody",
			unread, queue.Gated())
	}
	// Coverage is read one status wider than the order, exactly as the scheduling
	// pass reads it. Leaving the claimed slice out would report an epic whose
	// child a run is carrying right now as pullable, which is the shape of the
	// disagreement this line exists to have none of.
	claimed, err := sources.list(ctx, backlog.StatusClaimed)
	if err != nil {
		return backlog.Queue{}, nil, backlog.Holds{}, "", err
	}
	return queue, backlog.Cover(queue, admitted, claimed), held, problem, nil
}

// readAlsoHeld is every item the harness holds after a stopped run that the
// refusals do not already list as held (Standing.AlsoHeld), read from the
// holds rather than from the queue: which tracker status an item has, who it
// is assigned to, and which reason the queue gives first decide nothing here.
// A closed item is left out, because closed work stalls nothing, and so is
// one a run in flight is carrying, which is on the running line.
//
// It lists every item rather than the admitted statuses. Within a standing
// that listing is the one the reading has already made and shares
// (sharedlisting.go), so it costs no tracker command of its own. A listing
// that fails is returned as a problem, and nothing is listed here.
func readAlsoHeld(ctx context.Context, sources Sources, holds backlog.Holds, refused []Refused, inFlight map[string]struct{}) ([]Refused, string) {
	every, err := sources.list(ctx, "")
	if err != nil {
		return nil, fmt.Sprintf("the held work outside the admitted queue could not be read: %v", err)
	}
	listedAs := make(map[string]Refused, len(refused))
	for _, item := range refused {
		listedAs[item.WorkItemID] = item
	}
	items := append([]beads.WorkItem(nil), every...)
	backlog.Sort(items)
	also := []Refused{}
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if item.Status == trackerClosed || seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		if _, carried := inFlight[item.ID]; carried {
			continue
		}
		hold, held := holds.Holding(item.ID)
		if !held {
			continue
		}
		entry := Refused{WorkItemID: item.ID, Title: item.Title, Reason: hold.Reason, Kind: backlog.HeldForAPerson,
			RunID: strings.TrimSpace(hold.RunID), Status: item.Status, MergeQueued: hold.MergeQueued, MergeQueueHandedBack: hold.MergeQueueHandedBack}
		if listed, admitted := listedAs[item.ID]; admitted {
			if listed.Kind == backlog.HeldForAPerson {
				continue
			}
			entry.ListedFor = listed.Reason
		}
		if hold.WaitsOnParking {
			entry.AwaitingUnparking = item.Parking.Reason()
		}
		entry.AwaitingNamedEpics = hold.WaitsOnNamedEpics
		if !hold.Since.IsZero() {
			since := hold.Since
			entry.HeldSince = &since
		}
		also = append(also, entry)
	}
	oldestHoldFirst(also)
	return also, ""
}

// countAlsoHeld counts the held items the queue does not list as held
// (Standing.AlsoHeld) into the held counts, by the same waits an admitted held
// entry is counted in (heldWork.count), so the head of the not-startable line
// and the waiting-on-a-person list count every held item the health check
// lists, each once. Which wait an item is in is read from its hold: a
// recorded decision is the harness's to carry out — including one waiting for
// its item to be unparked, which the harness carries out once it is released —
// unless it waits on the epics the operator named; an undecided stoppage the
// development manager decided to wait on unfinished work for is counted as
// waiting on that work, and one left until a set time as waiting for that time;
// anything else awaits her decision.
func (h *heldWork) countAlsoHeld(holds backlog.Holds, also []Refused) {
	for _, item := range also {
		hold, held := holds.Holding(item.WorkItemID)
		if !held {
			continue
		}
		waitsOn := strings.TrimSpace(hold.WaitsOn)
		switch {
		case hold.Decided && hold.WaitsOnNamedEpics:
			h.awaitingNamedEpics++
		case hold.Decided:
			h.awaitingCarryOut++
		case waitsOn != "" && h.unfinished[waitsOn]:
			h.awaitingWork++
			h.onWork = append(h.onWork, resolved(Attention{Kind: AttentionHeldWork, ID: item.WorkItemID, WorkItemID: item.WorkItemID,
				HeldWork: &HeldWork{Awaiting: HeldAwaitingWork, Count: 1, WaitsOn: waitsOn}}))
		case !hold.WaitsUntil.IsZero():
			h.awaitingTime++
		default:
			h.awaitingDecision++
		}
	}
}

// readReports is how the collected pile stands. A pile that could not be read
// says so and reports no counts at all: a zero here would read as a channel
// nobody has filed into, which is the one thing a broken read of it must never
// look like.
func readPile(sources Sources) ([]report.Report, []report.Handling, string) {
	if sources.Reports == nil {
		return nil, nil, "nothing was wired to read what the roles have reported"
	}
	reports, err := sources.Reports.List()
	if err != nil {
		return nil, nil, fmt.Sprintf("the collected reports could not be read: %v", err)
	}
	handlings, err := sources.Reports.Handlings()
	if err != nil {
		// The pile is readable and what became of it is not, so every report would
		// count as undecided. That overstates the backlog in the direction that
		// sends somebody to work on something already done, so no counts are given
		// at all and the gap is named.
		return nil, nil, fmt.Sprintf("what became of the collected reports could not be read, so how many are still waiting cannot be said: %v", err)
	}
	return reports, handlings, ""
}

// summarizePile is how the pile stands, from one reading of it, or the stated
// absence where it could not be read.
func summarizePile(reports []report.Report, handlings []report.Handling, problem string, now time.Time) (report.Pile, string) {
	if problem != "" {
		return report.Pile{}, problem
	}
	return report.Summarize(reports, handlings, now), ""
}

// readNeedsHuman is everything waiting on a person, with whose move it is.
//
// What is here and what is not is the whole of the line's value. A switch
// somebody placed, a directive nobody settled, a proposal nobody decided, a run
// that owes a step, held work, and work marked for a conversation are all
// waiting on somebody named and will wait forever without them. A parked item is
// not: parking is a decision already taken, and listing it would tell an
// operator to act on something somebody deliberately settled.
//
// Held work is the one entry here whose mover can be the harness rather than a
// person, and it is on this line for exactly that reason: an operator scanning
// for what is waiting on him has to be able to see which of it is not.
//
// A document a role wrote that waits for the operator's approval is on it too:
// nothing reaches the repository until he decides it, and nothing else tells
// him it is waiting outside the conversation it was written in. So is a
// concern a role raised and nobody answered, for the same reason.
//
// A finding only the operator can act on is named ahead of the undecided
// proposals and is never folded into the remainder: the brake's hold, with the
// runs that tripped it, and each report-derived finding by name. Those are the
// entries whose wait was measured in weeks before they were named here.
func readNeedsHuman(sources Sources, held switches, actions []Attention, amendments amendmentReading, documents documentReading, read func(string, string, ...Attention)) ([]Attention, string) {
	attention := make([]Attention, 0, 4+len(actions))
	if held.operatorHeld {
		attention = append(attention, operatorHoldAttention(held.operator))
	}
	if held.intakeHeld {
		// Who placed it is on the record and is said with it: the same switch is
		// placed by the operator and by the harness's own failure-storm brake,
		// and an operator told this hold is theirs when the brake placed it goes
		// looking for a decision they never made. Whose move it is comes from
		// the same record: the operator's hold is theirs, and the brake's is the
		// development manager's while she decides, the harness's while a probe
		// runs, and the operator's only once she has escalated it — with the
		// probe named where one is in flight, so the line says what is being
		// tried rather than only that something is.
		attention = append(attention, intakeHoldAttention(held.intake))
	}
	for _, paused := range held.pausing {
		attention = append(attention, directiveAttention(paused))
	}
	problem := strings.Join(held.problems, "; ")
	read(entriesOfSwitches, problem, attention...)
	attention = append(attention, actions...)

	// The proposed changes, read once above: each undecided one, after the
	// batches their owners argued, which are among the findings above.
	// A queue that could not be read is said here as well as in its own field,
	// for the reason the pile's failure is: the field is what a script reads and
	// the line is what a person reads.
	problem = joinProblems(problem, joinProblems(amendments.problem, amendments.sweepProblem))
	proposed := amendments.attention()
	read("proposed changes", amendments.problem, proposed...)
	attention = append(attention, proposed...)

	// The documents a role wrote that wait for the operator's approval, after
	// the changes proposed to documents, since both are documents somebody has
	// to decide.
	read("documents and concerns", documents.problem, documents.attention...)
	attention = append(attention, documents.attention...)
	problem = joinProblems(problem, documents.problem)

	decisions, decisionsProblem := readProductDecisions(sources)
	read("product decisions", decisionsProblem, decisions...)
	attention = append(attention, decisions...)
	problem = joinProblems(problem, decisionsProblem)

	if sources.Runs == nil {
		problem = joinProblems(problem, "nothing was wired to read the runs that owe a step")
		return attention, problem
	}
	// A run that owes a step and a promotion the forge has not published are two
	// entries where one run is both — a merge the forge still has queued — because
	// they are two different waits: the step is the harness's to take, and the
	// publication is whoever's the entry names.
	var owedProblem string
	var owed []Attention
	if outstanding, err := sources.Runs.Outstanding(); err != nil {
		owedProblem = fmt.Sprintf("the runs that owe a step could not be read: %v", err)
		read(entriesOfRuns, owedProblem)
	} else {
		for _, state := range outstanding {
			if !state.Status.Terminal() {
				continue
			}
			if presence, ok := sources.Runs.(RunHolder); ok {
				held, err := presence.Held(state.RunID)
				if err != nil {
					owedProblem = joinProblems(owedProblem, fmt.Sprintf("the process holding run %s could not be read: %v", state.RunID, err))
					continue
				}
				if held {
					continue
				}
			}
			if state.PullRequest != nil && (state.PullRequest.Superseded != "" || state.PullRequest.HandedBack != nil) {
				// The obsolete publication owes no merge, but it may still owe
				// landing settlement or local cleanup. Ask the same outstanding
				// predicate with only that merge obligation removed.
				remaining := state
				pr := *state.PullRequest
				pr.MergeQueued = false
				remaining.PullRequest = &pr
				if !remaining.Outstanding() {
					continue
				}
			}
			owed = append(owed, owedStepAttention(state))
		}
	}
	read("runs that owe a step", owedProblem, owed...)
	attention = append(attention, owed...)
	problem = joinProblems(problem, owedProblem)
	// What is awaiting the forge is read by the record's own predicate, over every
	// recorded run, because it is the same reading the channel's heartbeat counts:
	// a count said hourly in a channel and a line absent from the terminal is the
	// disagreement this whole package exists to prevent.
	var forgeProblem string
	var publishing []Attention
	if recorded, err := sources.Runs.Recorded(); err != nil {
		forgeProblem = fmt.Sprintf("the promotions awaiting the forge could not be read: %v", err)
		read(entriesOfRuns, forgeProblem)
	} else {
		for _, state := range recorded {
			if len(state.ReconcileFindings) > 0 && (!state.Status.Terminal() || !state.Outstanding()) && !state.AwaitingForge() {
				publishing = append(publishing, ReconcileFindingAttention(state))
			}
		}
		for _, state := range AwaitingForge(recorded) {
			publishing = append(publishing, awaitingForgeAttention(state))
		}
		// A change published for a person to merge is waiting on that person, and
		// is said wherever the line is read (personmerge.go in orchestrator).
		for _, state := range recorded {
			if state.WaitingForPersonMerge() {
				publishing = append(publishing, personMergeAttention(state))
			}
		}
	}
	read("promotions awaiting the forge", forgeProblem, publishing...)
	return append(attention, publishing...), joinProblems(problem, forgeProblem)
}

// readProductDecisions is every product decision about a run still in flight
// that the development manager has not answered, read off the docket she decides
// from. A run that has ended is left out: there is nothing left to stop, and the
// next docket build settles its entry. Where the runs cannot be read, every
// unanswered decision is named rather than none.
func readProductDecisions(sources Sources) ([]Attention, string) {
	if sources.Docket == nil {
		return nil, ""
	}
	entries, err := sources.Docket.List()
	if err != nil {
		return nil, fmt.Sprintf("the product decisions about runs in flight could not be read: %v", err)
	}
	var inFlight map[string]bool
	if sources.Runs != nil {
		if running, err := sources.Runs.Incomplete(); err == nil {
			inFlight = make(map[string]bool, len(running))
			for _, state := range running {
				inFlight[state.RunID] = true
			}
		}
	}
	now := sources.now()
	var attention []Attention
	for _, entry := range entries {
		if entry.Class != triage.ClassProductDecision || entry.ProductDecision == nil || !entry.Undecided(now) {
			continue
		}
		if inFlight != nil && !inFlight[entry.RunID] {
			continue
		}
		attention = append(attention, productDecisionAttention(entry))
	}
	return attention, ""
}

// Held is the admitted work somebody has to release, as attention rather than as
// queue entries: how many items wait on the development manager's decision and
// how many wait on the harness carrying out decisions she has already recorded.
//
// The two are separate entries because they are separate people, and that is the
// whole of what this exists for. Held work was named on the attention line only
// through the queue's own refusals, one per item and all of them wording one
// state, so an operator counting them read every held item as a decision
// somebody owed. On 2026-09-07 that was thirty-three items and none of them: the
// development manager had decided each one, and the gap was the harness never
// carrying them out.
//
// Counts rather than identifiers, for the reason the attention line bounds
// everything else it carries: what this line answers is who has to move, and a
// reader who wants the items has the not-startable line above it, which names
// them with the reason against each.
func Held(awaitingDecision, awaitingCarryOut int) []Attention {
	attention := make([]Attention, 0, 2)
	if awaitingDecision > 0 {
		attention = append(attention, heldWorkAttention(HeldAwaitingDecision, awaitingDecision))
	}
	if awaitingCarryOut > 0 {
		attention = append(attention, heldWorkAttention(HeldAwaitingCarryOut, awaitingCarryOut))
	}
	return attention
}

// awaits agrees the verb with the count, because a line that says "1 admitted
// item await" is one a reader stops trusting the arithmetic of.
func awaits(count int) string {
	if count == 1 {
		return "awaits"
	}
	return "await"
}

// HandedOff is the admitted work no run will ever carry, as attention rather
// than as a queue entry: the item is done in the conversation it names, and the
// wait between the handoff and somebody opening that conversation is the longest
// silence any of this has.
//
// It is derived from the same queue the not-startable line reads, and it is a
// separate function because the two lines say different things about the same
// item: one says why nothing pulls it, and this says who has to move.
func HandedOff(queue backlog.Queue) []Attention {
	attention := make([]Attention, 0, len(queue.Entries))
	for _, entry := range queue.Entries {
		if entry.Executor.DeveloperRun() {
			continue
		}
		attention = append(attention, carriedItemAttention(entry.ID, entry.Executor))
	}
	return attention
}

// Pausing is every directive holding one work item up, for a surface that has to
// name them rather than count them: a thread settling what it is waiting on has
// to know whether that is one thing or several before it settles anything.
//
// It is here rather than in the surface that asks, and it reads through the same
// source the four lines do, because which directives hold an item is the reading
// the run pipeline enforces on: a channel that worked it out its own way could
// lift a pause the pipeline still holds. Nothing about it revises the record —
// this says what is in force, and settling one stays with the acts that settle
// directives. That division is the architect's standing ruling rather than this
// package's preference; docs/guides/developing-yoyo/what-the-checks-hold.md records which ruling and what it
// said, under "Where a surface reads the work's own state from".
//
// A directive that named no scope holds every item, so it is here too. That is
// the pipeline's own reading and the honest one: it is what stops this item, and
// settling it from here settles it wherever else it was stopping work. A surface
// acting on this says so where it acts — a settlement that reached past the item
// somebody was looking at is the one thing they could not have known from the
// thread they were in.
func Pausing(sources Sources, workItemID string) ([]directive.Directive, error) {
	if sources.Directives == nil {
		return nil, errors.New("nothing was wired to read the recorded directives")
	}
	recorded, err := sources.Directives.List()
	if err != nil {
		return nil, fmt.Errorf("the recorded directives could not be read: %w", err)
	}
	pausing := directive.Pausing(recorded, workItemID)
	directive.Sort(pausing)
	return pausing, nil
}

// Gated is the admitted work held by a step only a person can take, as
// attention rather than as a queue entry: the item is not waiting on anything
// the harness will ever finish, and until somebody records the act it will sit
// exactly where it is.
//
// It is derived from the same queue the not-startable line reads, and it is a
// separate function for the reason HandedOff beside it is: the two lines say
// different things about one item, and one of them has to say whose move it is.
func Gated(queue backlog.Queue) []Attention {
	attention := make([]Attention, 0, len(queue.Entries))
	for _, entry := range queue.Entries {
		if !entry.HumanGates.Holds() {
			continue
		}
		for _, gate := range entry.HumanGates.Gates {
			attention = append(attention, humanGateAttention(entry.ID, HumanGateWait{Gate: gate.Name, Statement: gate.Statement}))
		}
		// A declaration nothing could read holds the item exactly as a gate does,
		// and is on this line for the same reason: it will wait forever without a
		// person. What it waits for is different, so what it says is different —
		// there is no name to record an act against, and the author has to correct
		// the line.
		for _, unreadable := range entry.HumanGates.Unreadable {
			attention = append(attention, humanGateAttention(entry.ID, HumanGateWait{Unreadable: unreadable}))
		}
	}
	return attention
}

// humanGateAttention is one step an item reserves for a person, as the
// attention line carries it. It is the operator's move, because recording the
// act is his; an unreadable declaration is his to see and its author's to
// correct, and the sentence says so.
func humanGateAttention(workItemID string, wait HumanGateWait) Attention {
	return resolved(Attention{Kind: AttentionHumanGate, ID: wait.Gate, WorkItemID: workItemID, HumanGate: &wait})
}

// pausedBy is the unresolved directive that stops one item, or nothing.
func pausedBy(pausing []directive.Directive, workItemID string) *directive.Directive {
	for index := range pausing {
		if pausing[index].Affects(workItemID) {
			return &pausing[index]
		}
	}
	return nil
}

// ItemStatuses is a reader of the status each work item reads in the tracker,
// for the remedies said beside runs (runstate.DeadRunRemedyFor). The tracker is
// listed the first time it is asked and not again, through the same listing a
// standing shares (sharedlisting.go) where the sources carry one. Where no
// tracker is wired, or the listing fails, every item reads as not known, and the
// remedy is said as it would be without the status.
func (s Sources) ItemStatuses(ctx context.Context) func(workItemID string) string {
	var statuses map[string]string
	read := false
	return func(workItemID string) string {
		if !read {
			read = true
			if s.Tracker != nil {
				if items, err := s.list(ctx, ""); err == nil {
					statuses = make(map[string]string, len(items))
					for _, item := range items {
						statuses[item.ID] = item.Status
					}
				}
			}
		}
		return statuses[workItemID]
	}
}

func (s Sources) list(ctx context.Context, status string) ([]beads.WorkItem, error) {
	trackerCtx, cancel := s.bounded(ctx)
	defer cancel()
	items, err := s.Tracker.List(trackerCtx, status)
	if err != nil {
		return nil, fmt.Errorf("list %s work items: %w", status, err)
	}
	return items, nil
}

// bounded gives one tracker command its own deadline, so a tracker that will not
// answer costs this reading a line rather than hanging whatever asked for it. A
// caller that configured no bound gets the context it passed in.
func (s Sources) bounded(ctx context.Context) (context.Context, context.CancelFunc) {
	if s.TrackerTimeout <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, s.TrackerTimeout)
}

func (s Sources) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// joinProblems puts two accounts of what could not be read on one line, and
// keeps whichever of them there is when there is only one.
func joinProblems(first, second string) string {
	switch {
	case strings.TrimSpace(first) == "":
		return second
	case strings.TrimSpace(second) == "":
		return first
	default:
		return first + "; " + second
	}
}

// singleLine folds prose somebody wrote into the one line a status can carry,
// and says where it was cut. The fold and the cut are oneline's, on a rune
// boundary, because a line truncated mid-rune is not text; the mark is this
// package's own ellipsis, which every status line already ends a cut with.
func singleLine(text string, limit int) string {
	bounded := oneline.Bound(text, limit)
	if len(bounded) == len(strings.Join(strings.Fields(text), " ")) {
		return bounded
	}
	return bounded + "…"
}

// RunEvents is a run's event log, where the hand-offs to its sub-agents are
// recorded. It is satisfied by *runstate.Store.
type RunEvents interface {
	LoadEvents(runID string) ([]execution.Event, error)
}

// subagentCallsOf adds to what a run says about sub-agents how many calls it
// has handed them and how many were interrupted, read off its event log, for a
// run with sub-agents on. A log that cannot be read adds nothing, and the
// line reads as it did. A call is in progress only while the run is developing
// with a process behind it; otherwise one never finished was interrupted.
func subagentCallsOf(runs any, state runstate.State, present bool, says string) string {
	if state.Subagents == nil || !state.Subagents.Enabled {
		return says
	}
	log, ok := runs.(RunEvents)
	if !ok {
		return says
	}
	events, err := log.LoadEvents(state.RunID)
	if err != nil {
		return says
	}
	calls := runstate.SubagentCallsOf(events, present && state.Phase == runstate.PhaseDeveloping)
	if len(calls) == 0 {
		return says
	}
	interrupted := 0
	for _, call := range calls {
		if call.Interrupted {
			interrupted++
		}
	}
	said := count(len(calls), "sub-agent call")
	if interrupted > 0 {
		said += fmt.Sprintf(", %d interrupted", interrupted)
	}
	if says == "" {
		return said
	}
	return says + "; " + said
}

// oneRunReading is the sources with the run store answering each of its
// listings once for the whole reading (runstate.Store.OneReading): every
// section that lists the runs in flight, the runs owing a step, or every run
// kept is then reading one listing rather than making its own, and all of them
// the same moment. The reading reads past a run record that will not read
// (runstate.Store.OneReadingPast), so one such record costs the standing that
// record, named among the factory problems, rather than every section that
// lists runs; the standing acts on no run, which is what makes that safe. A
// store that cannot open a reading of its own, such as a fixture, is used as it
// is.
func (s Sources) oneRunReading() Sources {
	if store, ok := s.Runs.(interface{ OneReadingPast() *runstate.Store }); ok {
		s.Runs = store.OneReadingPast()
	} else if store, ok := s.Runs.(interface{ OneReading() *runstate.Store }); ok {
		s.Runs = store.OneReading()
	}
	// The stoppages are the same records, read by the held items and the
	// operator's findings, which refuse rather than read past a record that will
	// not read; they share one listing of their own for the reading.
	if store, ok := s.Stoppages.(interface{ OneReading() *runstate.Store }); ok {
		s.Stoppages = store.OneReading()
	}
	// The watch log is listed by the dispatching line, the empty slots, the
	// drain bound and the availability alike, so the reading lists it once and
	// all four read the same moment, as they read one listing of the runs.
	if s.Sessions != nil {
		s.Sessions = &sessionsOnce{Sessions: s.Sessions, holding: s.WatchHolding}
	}
	// The epic records are asked of for every member, entry and epic, so the
	// reading reads each of them once (epicreading.go).
	if records, ok := s.Epics.(epicRecords); ok && records.reading == nil {
		s.Epics = records.oneReading()
	}
	return s
}

// sessionsOnce is the watch log listed once for one reading.
type sessionsOnce struct {
	Sessions
	holding     WatchHolding
	once        sync.Once
	transitions []runstate.WatchTransition
	err         error
}

// List is the reading's one listing, as a copy each caller may reorder.
//
// A session whose process is gone is read as stopped here, once for the whole
// reading, where the sources say which session holds the watch
// (Sources.WatchHolding, SessionsAsTheyStand), so every part of the reading
// agrees on which sessions are running.
func (s *sessionsOnce) List() ([]runstate.WatchTransition, error) {
	s.once.Do(func() {
		s.transitions, s.err = s.Sessions.List()
		if s.err == nil {
			s.transitions = SessionsAsTheyStand(s.transitions, s.holding)
		}
	})
	if s.err != nil {
		return nil, s.err
	}
	return append([]runstate.WatchTransition(nil), s.transitions...), nil
}
