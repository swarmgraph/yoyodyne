package orchestrator

// The ready-work scheduler: what the harness starts when nobody names an item.
//
// Every run before this one was an operator typing an identifier, so choosing
// was not a thing the harness did and concurrency was not a thing it had. This
// is both at once, and the two are the same mechanism: the scheduler reads the
// backlog in the product manager's order, takes the items the tracker itself
// reports as pullable, and starts as many of them at once as the configured
// developer capacity leaves free.
//
// Almost nothing here enforces anything. Every constraint a scheduled run is
// held to is already enforced where it belongs — capacity and duplicate work at
// the reservation, the intake hold and the unresolved directives in the
// pipeline, integration order in the promotion lease, and a moved target branch
// in the promotion itself — and re-implementing any of them here would create a
// second account of the same rule that could disagree with the first. What this
// adds is the choosing: which items, in what order, how many at a time, and, for
// every one of them, the recorded reason it was chosen.
//
// Four things it does decide about an item itself, and all four are choosing
// rather than enforcing, which is why they are here. The first is whether the
// item is work at all: a container whose unfinished children carry its execution
// is a heading over the queue rather than an entry in it, and nothing downstream
// can tell — the tracker reports it as pullable, the reservation sees a different
// item from its child, and both runs then make the same change twice. The second
// is whether it is work to start now: an item and the epic a run is already
// over, or two items over the same files, still integrate correctly when they
// are raced, and what that costs is a replay, a fresh set of checks, and a fresh
// review on whichever loses. So they are sequenced instead. See conflict.go,
// which also says why being filed under one epic is not itself a race.
//
// The third is whether a developer run is what carries the work at all. An item
// admitted as conversation-executed — a promotion the architect makes to a
// document it owns, a decomposition settled in conversation — is passed over
// rather than started, and the backlog is where that is decided rather than
// here: an item nothing can run has to look the same to everything that reads
// the order. What is here is saying so against the item, because the alternative
// is silence. The cost of not doing it was measured: an architect's item was
// selected as ordinary developer work and spent a whole run and two review
// rounds producing a correctly refused empty diff — and those rounds count
// against the item's cap, so a second mis-selection would have escalated work
// nobody had ever started.
//
// Parked work is the same shape and was measured the same way. An item the
// product manager has deliberately taken out of reach is passed over rather than
// started, decided in the backlog for the same reason, and said out loud here
// for the same one. The cost that bought it: the parking used to be expressed as
// the bottom of the priority order, which is a reading nothing that pulls
// shares, and on 2026-08-27 a drained queue reached it and spent $34.38 on a run
// of deferred work that failed. Nothing about that selection was wrong. What was
// wrong was that the decision lived somewhere selection could not look, and a
// watch session drains a queue every day it is quiet.
//
// The fourth is whether the tree holds what the item says it needs. An item that
// pinpoints code the tree no longer has, or that states in its own words that
// something must land first, is passed over and put on the development manager's
// docket rather than started. It is here for the reason the other three are —
// nothing downstream can tell, because the tracker knows about dependency links
// and not about a sentence or a citation — and it is the only one that costs a
// read of the repository, which is why it is asked last, of an item everything
// else would have started. Four items in a fortnight were dispatched with an
// unmeetable prerequisite and cost a full run each to establish it; see the
// readiness package for which four and what the two readings are.
//
// # Work the queue never offers
//
// One kind of work reaches a developer through this loop without ever being in
// the queue: a stoppage the development manager has already decided about. Her
// decision is durable and spends the item's budget as she records it, and until
// yoyodyne-ifd.346 the only thing that acted on one was a person typing `yoyo
// triage repair` — which left thirty-three items decided and unfired, some for
// days. So the pull fires them, as many as it has slots for, against the same
// capacity everything else is chosen against and before the queue is read,
// because a stoppage already
// judged is work this harness has spent a run on and the queue's own entries have
// not been. Every gate that refused a carry-out typed by hand refuses this one,
// and every refusal is written onto the item where the development manager reads
// it. See carryout.go.
//
// # A pull re-reads the configuration
//
// The scheduler is the first thing in the harness that holds a configuration
// across time. Every command before it loaded the file, did one thing, and
// exited, so "when is a capacity change picked up?" had the answer "at the next
// command" without anybody deciding it. Here it is decided: the configuration is
// re-read at every pull, so a capacity raised or a priority reordered takes
// effect at the next selection. That keeps the answer the one the rest of the
// harness already gives, and it matches how the backlog is steered — a product
// manager reorders the queue and expects the next thing pulled to reflect it,
// not the next restart. Runs already in flight keep the configuration they
// started under, because a run's own parameters are fixed when it is reserved.
//
// # What it will not do
//
// It never withholds work because something upstream of it changed. Staleness is
// derived rather than stored and stops, closes, blocks, and reorders nothing, so
// an item whose goal was amended after it was admitted is pulled exactly as it
// would have been — and the fact is written into the run's recorded selection
// reason, where whoever reads what the harness chose can see it.
//
// # Draining and watching
//
// A pass either drains what is ready and returns, or stays open until somebody
// stops it. They are one loop with one difference: where a drain concludes the
// queue is empty and stops choosing, a watch waits out a configured interval and
// reads it again. Nothing else changes, and nothing else needed to — every pull
// already re-reads the configuration, re-reads the intake hold, takes the queue
// in the product manager's order, and records why it chose what it chose, so a
// reprioritization is honored at the next pull and an admission at the next poll
// without anything here detecting either.
//
// What watching adds is four guards, and each one is against a failure that
// only exists because the loop no longer ends. An item whose run failed before
// it ever started is left alone until something about the item changes, because
// a queue the harness cannot get past is one it would otherwise re-pull every
// interval for as long as it ran. Runs blocking one after another with nothing
// landing between them hold intake, because systemic breakage left overnight
// would otherwise put the whole backlog through a failed run each — and the
// hold is then worked rather than waited on: the development manager is
// summoned at once to decide it, and a probe run decides it on evidence if she
// does not, so a brake hold leaves the harness's loop only once it is
// escalated, to the Lead Product Manager with the operator told — by her, or by
// the harness after that summons-and-probe loop has gone round its configured
// number of times (see brake, workBrake, and settleProbe). And a
// session says what it is doing
// where somebody who is not at its terminal can read it, because an idle
// session and a dead one are the same silence.
//
// # A session that redeploys itself
//
// The fourth thing watching adds is the one failure the loop is itself. A
// session goes on choosing and dispatching from the binary it was started with
// while fixes land behind it, so the work it dispatches is spent against defects
// that were fixed hours before — which reads as agents failing rather than as a
// process nobody restarted. It cost three review rounds on 2026-08-30 against a
// bug that had been dead for a day, and on 2026-08-31 the session choosing work
// was found forty-three changes old.
//
// Nothing outside the process can close that. Killing a session cancels the run
// it is carrying, so an external job may only bounce it while nothing is
// running; with more than one developer slot and a deep queue the next run
// starts the moment one settles, and a poll at any interval never lands in that
// window. The session is the only thing standing in it.
//
// So the session takes the deploy up itself. When it finds that the binary it
// was started from has been replaced, it stops choosing, waits out the runs it
// already started, and stops with ScheduleRedeployed — which is the caller's
// signal to re-execute. A live run is never interrupted for it, and that is why
// this wins the race an external restart loses rather than being the same thing
// moved inside: the session declining to claim anything more is what makes the
// window exist at all, and nothing but the session can decline.
//
// A drain never does any of this. It is a command somebody is waiting on the
// return of, and restarting it would run the pass again from the beginning.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/developerslot"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/followup/checkrun"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/protectedpath"
	"github.com/mason-bryant/yoyodyne/internal/readiness"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/staleness"
	"github.com/mason-bryant/yoyodyne/internal/teamclaim"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// scheduledStatuses are the tracker slices the backlog is assembled from: work
// that has been admitted and is not finished. Claimed work has been pulled
// already and closed work has left, so neither is still queued.
var scheduledStatuses = []string{"open", "blocked"}

// claimedStatus is the tracker slice that has left the backlog by being pulled.
// The scheduler does not choose from it, and reads it for one thing: a child
// somebody is running right now is the strongest possible cover over its
// parent's execution, and it is precisely the child a queue reading alone cannot
// see. It is the backlog's name for that slice rather than a second one, so the
// surfaces that read coverage read the same slice this pass does.
const claimedStatus = backlog.StatusClaimed

// maxScheduleReasonBytes bounds one part of a recorded selection reason that
// came from a document rather than from this package. The reason as a whole has
// its own bound in the run state; this keeps a single amendment's prose from
// filling it.
const maxScheduleReasonBytes = 240

// Bound the cause alone, leaving the condition and remedy readable.
const maxBlockedDetailBytes = 100

// How a watch session rides through a reading of the harness that failed.
//
// The tracker is a database a reconcile and every settling run write to, so a
// reading that fails is contention far more often than it is a store that is
// broken. The one that ended a session on 2026-09-01 succeeded again in 0.4s a
// few minutes later, and what it cost was the session: it stopped on that single
// reading, and the queue sat until an external job noticed the process was gone
// and started another. A session that dies on one contended read defeats
// everything built on the session outliving the work it starts, the
// self-redeploy above first among it.
//
// So a watch waits and reads again, doubling the wait from the first delay to
// the longest, and stops only once the readings have gone on failing for the
// window. The window is the whole of what separates contention from breakage,
// which is why a session that stops on one says how long it tried rather than
// only what failed.
const (
	firstReadRetryDelay   = 2 * time.Second
	longestReadRetryDelay = 30 * time.Second
	readRetryWindow       = 5 * time.Minute
)

// Why the scheduler stopped pulling. Each is a different thing for an operator
// to do about it, which is why they are stated apart rather than folded into one
// "nothing more was started".
const (
	// ScheduleDrained reports a scheduler that ran out of work to pull: nothing
	// the tracker reports as ready is left that this pass has not already tried.
	ScheduleDrained = "nothing more is ready to pull"
	// ScheduleIntakeHeld reports intake being held. Nothing further was chosen;
	// whatever was already running carried on to its own end. Who is holding it
	// is on the hold this schedule carries rather than in this sentence: a
	// constant cannot know whether the operator or the harness's own brake
	// placed it, and one that named either would be wrong half the time.
	ScheduleIntakeHeld = "intake is held, so nothing more was chosen"
	// ScheduleLimitReached reports the requested number of runs having been
	// started, which is the operator bounding one pass rather than the harness
	// running out of anything.
	ScheduleLimitReached = "the requested number of runs was started"
	// ScheduleCapacityFull reports every developer slot occupied by runs this
	// scheduler does not own, so there was nothing to wait for and no room to
	// start anything.
	ScheduleCapacityFull = "every developer slot is held by a run this pass did not start"
	// ScheduleUnreadable reports a pull that could not be made at all. What
	// failed is on the schedule beside it; runs already started were waited out
	// rather than abandoned.
	ScheduleUnreadable = "the harness could not be read for another pull"
	ScheduleBlocked    = "no run can be started until what is stopping them is cleared"
	// ScheduleCancelled reports a scheduler whose context ended. Runs already
	// started see the same cancellation and are waited out.
	ScheduleCancelled = "the scheduler was cancelled"
	// ScheduleBudgetSpent reports a session that reached the spend the operator
	// bounded it to. It is the operator bounding one session rather than the
	// harness running out of anything, which is why it reads like the limit
	// above rather than like a failure.
	ScheduleBudgetSpent = "the session spent the budget it was given"
	// ScheduleRedeployed reports a session that stopped to take up the binary
	// deployed over the one it was started from. It is not the end of the line:
	// the caller re-executes, and the session that comes back is watching the
	// same queue from the build that was deployed.
	ScheduleRedeployed = "a build was deployed over the one this session was started from, and the session is restarting into it"
	// ScheduleProviderAway reports a drain that stopped because the provider is
	// answering nobody — a login nobody has renewed, an API nothing reaches. A
	// watch waits it out instead; a drain is a command somebody is waiting on the
	// return of, and one that slept through a login would be one that hung.
	ScheduleProviderAway = "the provider is answering nobody, so nothing more was chosen"
	// ScheduleProviderWindow reports a drain that stopped because a recorded
	// usage limit covers every model a developer's turn could end on, and the
	// provider named a reset that has not come. A watch waits it out instead.
	ScheduleProviderWindow = "the provider's usage limit is reached for every developer model, so nothing more was chosen"
	// ScheduleDivergedTarget reports a drain that stopped because a target branch
	// stands recorded as one the harness will not catch up to the remote's. A
	// watch waits it out instead, until the convergence sweep finds the branches
	// converged; every run a drain started into it would stop on the same
	// divergence after a whole development and review.
	ScheduleDivergedTarget = "a target branch will not catch up to the remote's, so nothing more was chosen"
	// ScheduleWaitingPullRequests reports a drain that stopped because as many
	// approved changes as execution.max_waiting_pull_requests allows are waiting
	// for a person to merge their pull requests. A watch waits it out instead,
	// and chooses again once one is merged or closed (waitingpullrequests.go).
	ScheduleWaitingPullRequests = "as many pull requests as the limit allows are waiting for a person to merge, so nothing more was chosen"
	// ScheduleLaunchSettingsHeld reports a drain that stopped because the
	// developer's provider was found not to apply what a developer is
	// launched with. A watch waits it out instead; every developer a drain
	// started into it would be refused on the same check.
	ScheduleLaunchSettingsHeld = "every developer slot is on a provider that did not apply its sandbox and guard, so nothing more was chosen"
	// ScheduleSpendUnreadable reports a bounded session that stopped because it
	// could not tell what it had spent. A budget measured against evidence
	// nobody can read is not a smaller budget, it is no budget at all, so the
	// session stops rather than carrying on inside a bound it has lost the
	// ability to hold. An unbounded pass is unaffected: nothing there was
	// spending against a number.
	ScheduleSpendUnreadable = "what this session had spent could not be read, and it was given a budget to stay inside"
)

// ScheduleTracker is the tracker access one pull needs: the work, by status, so
// the admitted part can be put in the product manager's order and the claimed
// part can say what is already being worked on, and the tracker's own account of
// what can be pulled now. Readiness is asked for rather than inferred, for the
// reason the backlog states — a listing carries dependencies without carrying
// whether they are finished, so only the tracker's dependency graph can answer
// it.
type ScheduleTracker interface {
	List(ctx context.Context, status string) ([]beads.WorkItem, error)
	Ready(ctx context.Context) ([]beads.WorkItem, error)
}

// ScheduleRuns is the durable run state one pull reads. It reads and never
// adopts: what is in flight is both what fills the configured capacity and what
// must not be started a second time, and answering either question is not acting
// on a run another process owns.
type ScheduleRuns interface {
	Incomplete() ([]runstate.State, error)
}

// ScheduleSlotRelease lets go of the developer slot of every run in flight that
// counts against the slots with no live worker behind it, and records on each
// run what it released and why (runstate.Store.ReleaseSlotsWithNoLiveWorker).
// A pull asks it of its runs where they satisfy it, which *runstate.Store does;
// a pull over runs that do not frees nothing, which is what every pull did
// before this existed.
type ScheduleSlotRelease interface {
	ReleaseSlotsWithNoLiveWorker(ctx context.Context, now time.Time) ([]runstate.ReleasedSlot, error)
}

// ScheduleSlotReleaseNotes appends to a work item's notes, which is where a
// pull says on the item that it gave back the developer slot of the item's run,
// with when and why. A pull with none still releases the slot and records the
// release on the run.
type ScheduleSlotReleaseNotes interface {
	RecordOutcome(ctx context.Context, id, notes string) (beads.WorkItem, error)
}

// ScheduleLeftovers stops every process that started with the identifier of
// a run nothing holds, for a harness that stopped or crashed between a
// session's end and the stop that follows it
// (docs/designs/stopping-what-a-run-started.md, decision 3 point 3). A session
// takes it once, at its first pull, before it starts anything; the maintenance
// pass takes the same stop on every pass. It is satisfied by
// *maintain.Leftovers.
type ScheduleLeftovers interface {
	Stop(ctx context.Context) runstate.SweepStep
}

// ScheduleRunIndex rebuilds the index of run records from every record
// (runstate.Store.RebuildRunIndex). A session asks it of its runs where they
// satisfy it, which *runstate.Store does, once, at its first pull and before
// anything there counts the runs in flight: a record an older build changed in
// place during a redeploy is then in the index before any reservation counts
// it. Runs that do not satisfy it are counted from the index as it stands.
type ScheduleRunIndex interface {
	RebuildRunIndex() error
}

// ScheduleGates is the human gates a person has recorded passing. It is required
// rather than optional, and it is required of the pull rather than read from the
// tracker, because it is the one refusal the tracker cannot express: a step
// somebody reserved for themselves has no encoding there but an item to close,
// and machinery closing that item is how a reserved step was jumped once
// already. A pull that cannot read it schedules nothing rather than scheduling
// past a gate.
//
// It is satisfied by *runstate.Store.
type ScheduleGates interface {
	DischargedGates() (map[string][]string, error)
}

// ScheduleStaleness reports the admitted work something upstream of changed
// after it was admitted. It is optional and it decides nothing: a pull wired
// without one schedules exactly the same items in exactly the same order, and
// what is lost is a sentence in each run's recorded reason.
type ScheduleStaleness interface {
	Stale(ctx context.Context) ([]staleness.WorkItem, error)
}

// ScheduleBrake is how a failure storm stops the line: the same intake hold an
// operator places, placed by the harness when runs keep blocking with nothing
// landing between them. It is satisfied by runstate.IntakeHoldStore.
//
// What the harness releases is its own hold and never the operator's. A brake
// hold used to wait on a person exactly as the operator's does, and that was
// the stall the operator ended on 2026-09-19: five trips in seventeen days,
// each held until somebody noticed. Now the brake summons the development
// manager the moment it trips, releases on her decision, and — where she has
// decided nothing by the cooldown — probes the line with one run and releases
// on that run landing. A brake hold leaves that loop only once it is
// escalated, to the Lead Product Manager with the operator told: by her, or by
// the harness itself once a bounded number of those summons-and-probe cycles
// have gone round with her not escalating it.
// ReleaseBrake is here for those two releases; ReviseBrake is how the summons,
// the decision's carry-out, the probe, and the harness's own escalation are
// written onto the hold's own record, so every surface reading the hold says
// what is deciding it. The operator's hold is never touched by any of them:
// ReleaseBrake and
// ReviseBrake both refuse any hold that is not the brake's own.
type ScheduleBrake interface {
	Brake(trip runstate.IntakeBrake, reason string, at time.Time) (runstate.IntakeHold, error)
	ReviseBrake(revise func(*runstate.IntakeBrake) error) (runstate.IntakeHold, error)
	ReleaseBrake(by string, at time.Time) (runstate.IntakeHold, bool, error)
}

// ScheduleSummons is how the brake puts its trip in front of the development
// manager at once: her sweep fired out of its cadence, with the runs that
// blocked and the reason each did in the message that wakes her. It is
// satisfied by *Trigger.
//
// It is optional, and a session wired without one still brakes and still
// releases itself: what is lost is the summons, so the hold is decided by the
// cooldown's probe rather than by her, and the hold's record says she could not
// be summoned.
type ScheduleSummons interface {
	Summon(ctx context.Context, summons BrakeSummons) (Fired, error)
}

// ScheduleSpend prices what a session has spent, from the same recorded run
// evidence `yoyo cost` reads.
//
// It is optional exactly as far as the budget is. A pass with no budget runs the
// same items without one and simply prices nothing; a pass given a budget is
// refused without one, because a bound nothing can measure is not a bound and
// must not be reported as one. The same rule holds once a session is running: a
// run whose evidence will not price stops a bounded session rather than being
// counted as free.
//
// It is satisfied by runstate.Store.
type ScheduleSpend interface {
	Price(workItemID string) (runstate.ItemPrice, error)
}

// ScheduleDeployment reports whether the binary this session is executing has
// been deployed over since it started. It is satisfied by redeploy.Binary.
//
// It is optional, and a session wired without one behaves exactly as every
// session did before: it goes on running what it was started with until somebody
// restarts it, which is the state the package comment above describes the cost
// of. It is asked once per pull and answers from one file reading, so an idle
// session pays for it what it pays for reading the queue.
type ScheduleDeployment interface {
	Replaced() (bool, error)
}

// SessionState is one transition a watch session records about itself: what it
// entered, when, why, and whether the stop it is recording is a session coming
// straight back rather than a line going down.
type SessionState struct {
	State  runstate.WatchState
	At     time.Time
	Reason string
	// Running is how many developer runs the pass could see in flight when it
	// recorded this, and Executor is the conversation that carries the work it
	// passed over where one does. They travel with the reason because they are the
	// two facts a reader of an idle line was missing: whether the harness is
	// nonetheless working, and who has to act before the answer changes.
	Running  int
	Executor domain.WorkItemExecutor
	// PassedOver is what the poll left where it was, in the classes the read model
	// groups them into. The reason says the same account in prose for whoever is
	// reading the log; this is the same account for whatever has to answer a
	// question about it, and it is what keeps the stall alarm from deriving its own
	// answer beside a session that had already worked one out.
	PassedOver runstate.PassedOver
	// Unreadable marks the poll that chose nothing because the harness could not
	// be read at all. It travels for the same reason the two above do: nothing a
	// person admits, releases, or opens changes the answer while the store will
	// not answer, so a reader told to admit work would be told to do the one thing
	// that cannot help.
	Unreadable bool
	// ProviderWindow marks the poll made while the provider is refusing the harness
	// for want of capacity, and ProviderWindowResetsAt is when the provider said
	// that window lifts. They travel for the same reason again, and they close the
	// case that had nothing at all saying it: a session waiting out a window looks
	// from every record like a session finding nothing to start, so ninety minutes
	// of it on 2026-09-05 was read as a line that had stopped and woke somebody.
	ProviderWindow         bool
	ProviderWindowResetsAt *time.Time
	// Restarting marks the one stop that is not an ending — the session waiting
	// out its runs to be re-executed into a build deployed over it. It is what
	// keeps every surface from telling the operator to start a session that is
	// already on its way back, which is the standing chore this whole mechanism
	// exists to end rather than reproduce once per deploy.
	Restarting bool
	// Released marks a resume that is the harness releasing a hold it placed
	// itself because the check that hold's follow-up waited on passed
	// (followups.go).
	Released bool
	// Mover is whose move follows a braked poll, worded by the hold's own record
	// where the hold carries one. It travels for the reason the executor does:
	// the clause a channel closes a braked message on used to name the operator
	// whatever held the line, and a brake hold is the development manager's or
	// the harness's until she escalates it.
	Mover string
	// DispatchWait is a dispatch this session started waiting out a tracker failure
	// before it has claimed anything. An entry carrying one is a note about that
	// dispatch rather than a transition of the session, and is written from the
	// dispatch's own goroutine as the wait is taken; see
	// runstate.WatchTransition.Note.
	DispatchWait *runstate.DispatchWait
	// WorktreeCrossing is a Git command a dispatch this session started ran again
	// because it crossed another worktree's creation or removal. It is a note
	// about that dispatch in the same way a dispatch wait is; see
	// runstate.WatchTransition.WorktreeCrossing.
	WorktreeCrossing *runstate.WorktreeCrossing
	// RecurringPass is a recurring pass the session has begun, beside its poll
	// or, for a schedule that can only fire there, inside it, written as the pass
	// starts. It is a note in the same way a dispatch wait
	// is; see runstate.WatchTransition.RecurringPass.
	RecurringPass *runstate.WatchPass
	// EmptySlots is the session's account of the developer slots it left empty
	// while ready work waited, written when the account changes (emptyslots.go).
	// It is a note in the same way a dispatch wait is; see
	// runstate.WatchTransition.EmptySlots.
	EmptySlots *runstate.EmptySlots
	// ClearingReasons is how many items still carry an old reason the session is
	// clearing a few at a time (lapsedwaits.go). It is a note in the same way a
	// dispatch wait is; see runstate.WatchTransition.ClearingReasons.
	ClearingReasons *runstate.ClearingReasons
	// Draining marks every transition the session makes while it waits out the
	// runs it hosts to restart into a build deployed over it, with the bound on
	// that wait. It is beside the state rather than a state because draining is
	// about the runs the session hosts and not about what it is otherwise doing:
	// a draining session polls, pulls into free seats, and fires its recurring
	// tasks as it did until its bound is less than one poll away, and each of
	// those lines is owed the drain beside it.
	Draining *runstate.WatchDrain
}

// ScheduleEnvironment reports whether the machine can start a run at all. It is
// the same readiness a run checks for itself, asked before anything is chosen
// rather than after — satisfied by *gitworktree.Manager.
//
// Asking it here changes nothing about what is enforced, exactly as the intake
// hold read below changes nothing: the run would refuse for itself either way.
// What it changes is what the refusal is a fact about. Met inside a run, a dirty
// primary checkout arrives as that item's failed start, and a watching session
// records the item as one it has tried and moves down the queue doing the same to
// every other item in it — after which a backlog full of ready work reads as an
// exhausted one, and the operator has a silent machine with no line anywhere
// saying why. Met here it is a state of the line, said in words that name the
// file and the move that ends it.
//
// It is optional, and a pull wired without one chooses exactly what it would have
// chosen. What is lost is the naming, not the choosing.
type ScheduleEnvironment interface {
	ValidateReady(ctx context.Context) error
}

// WatchSessions is where a watch session says what it is doing, for the reader
// who is not at its terminal. It is optional: a session wired without one
// behaves identically and is simply invisible between the runs it starts, which
// is the state this exists to end.
//
// Record is called from the dispatches a session starts as well as from the
// session itself, so it is called concurrently.
type WatchSessions interface {
	Record(SessionState) error
}

// ScheduleTree is the repository as it stands, which is what an item's stated
// prerequisites are checked against before a slot is spent on it. It is
// satisfied by *readiness.Repository.
//
// It is optional, and a pull wired without one chooses exactly what it chose
// before this existed: no item is held back for a prerequisite nobody read, and
// what is lost is the catching rather than the choosing.
type ScheduleTree interface {
	readiness.Tree
}

// ScheduleTriage routes an item the tree is not ready for to the development
// manager's docket, naming what is unmet. It is satisfied by Docketer.
//
// It is optional and separate from the reading, deliberately. A pull that can
// read the tree and cannot write the docket still passes the item over rather
// than dispatching it — the refusal is the useful half, and it is on the pass's
// own report either way — and what it loses is the durable record. Withholding
// the refusal because the record could not be made would spend a run to avoid
// losing a line.
//
// It also records the dispatch that never became a run, which is the other
// thing this pass knows and nothing else does. A run that dies after it is
// reserved leaves a record for a sweep to find; one that dies before that leaves
// nothing anywhere, so the only process that can say it happened is the one that
// tried it.
//
// And it takes the unready entries off again. An entry is a reading of the item
// at one pull, and each pull reads the item again, so it can say the reading no
// longer holds; see Docketer.SettleUnreadyItems. The docket also reads them
// again each time it is built for the development manager to read, where it is
// wired to (Docketer.Unready), so a hold whose words are gone does not wait for
// a free slot to be noticed.
type ScheduleTriage interface {
	RecordUnreadyItem(item beads.WorkItem, unmet []readiness.Unmet) (bool, error)
	SettleUnreadyItems(reread func(workItemID string) UnreadyReading) (int, error)
	RecordUnstartedAttempt(attempt UnstartedAttempt) (bool, error)
}

// ScheduleEscalations puts stopped work in front of the development manager,
// once per docketed stoppage. It is satisfied by Escalator.
//
// It is optional, and a pull wired without one pulls exactly the same work: what
// is lost is the delivery, so a run that stopped waits on somebody carrying it
// to her, which is what every pass did before this existed.
type ScheduleEscalations interface {
	Escalate(ctx context.Context) (EscalationSweep, error)
}

// ScheduleCarryOut fires the triage decisions the development manager recorded
// and nobody has acted on, as many per pull as there are developer slots for
// them, and writes down every one it did not reach. It is satisfied by CarryOut.
//
// It is optional, and a pull wired without one pulls exactly the same work: what
// is lost is the firing, so a recorded decision waits on somebody typing `yoyo
// triage repair` or `yoyo triage rerun`, which is what every one of them waited
// on before this existed — thirty-three of them at once, for days.
//
// It is split in two because a carry-out is a run rather than a turn. The pass
// asks what is outstanding, which reads records and starts nothing, and then
// starts the ones it chose in goroutines against developer slots, exactly as it
// starts an item the queue offered. A sweep that did both inside the pull would
// hold the queue closed for the length of a whole run.
//
// The third half is the account of what the pass did not attempt. A decision
// the pass never hands to an action is one no gate refuses, so nothing else
// writes a word of it: RecordUnattempted is given the offered decisions the pull
// passed over, with why, and writes onto the item every decision standing a
// poll interval after it was recorded with nothing attempted.
type ScheduleCarryOut interface {
	Outstanding() ([]CarryOutTask, error)
	Carry(ctx context.Context, task CarryOutTask) (CarriedOut, Outcome, error)
	RecordUnattempted(ctx context.Context, poll time.Duration, passed map[string]string) ([]CarriedOut, error)
}

// ScheduleRearms fires the re-arms decided about publications — a merge nothing
// ever asked the forge for, or one the forge dropped. A ScheduleCarryOut that also satisfies it has them
// fired on every pull; it is satisfied by *CarryOut, and asked for by assertion
// so a carry-out that fires only runs is wired exactly as it was.
type ScheduleRearms interface {
	CarryRearms(ctx context.Context, intakeHeld bool) ([]CarriedOut, error)
}

// ScheduleClaimGiveBacks gives back the re-run claims the development manager
// decided to give back. A ScheduleCarryOut that also satisfies it has them
// carried out on every pull; it is satisfied by *CarryOut.
type ScheduleClaimGiveBacks interface {
	CarryClaimGiveBacks(ctx context.Context) ([]CarriedOut, error)
}

// ScheduleCarryOutNotes delivers pending tracker notes without retrying a
// refused action or occupying a developer slot. It is satisfied by *CarryOut.
type ScheduleCarryOutNotes interface {
	DeliverNotes(context.Context) error
}

// ScheduleRecurring fires the configured recurring tasks, at most one per pass,
// taking the firing's turns inside the pull. It is satisfied by Trigger, which
// also satisfies ScheduleRecurringConcurrent, and a pull whose schedule does is
// fired through that instead: its turns are taken beside the pull, and firings
// of different roles side by side.
//
// It is optional, and a pull wired without one pulls exactly the same work: what
// is lost is the schedule, so standing work waits on a person remembering to
// start it, which is what it waited on before this existed.
type ScheduleRecurring interface {
	Fire(ctx context.Context) (RecurringSweep, error)
}

// ScheduleCorrections wakes the role whose tracker block the harness refused, at
// most one per pass. It is satisfied by Corrector.
//
// It is optional, and a pull wired without one pulls exactly the same work: what
// is lost is the self-correction, so a refused block waits on somebody opening
// that role's conversation, which is what it waited on before this existed.
type ScheduleCorrections interface {
	Correct(ctx context.Context) (CorrectionSweep, error)
}

// ScheduleCorrectionsConcurrent is corrections a watching session claims a
// wakeup from and takes its turn beside the pull, rather than inside, among the
// conversations no turn of the session's is holding. It is satisfied by
// Corrector, and asked for by assertion, so corrections that can only wake in
// place are woken in place as they always were.
type ScheduleCorrectionsConcurrent interface {
	Start(ctx context.Context, busy map[string]bool) (CorrectionStart, error)
}

// ScheduleLandings closes the items a conversation carries whose landing is
// already in the repository — a revision of a document the conversation's role
// owns, opening with the item's identifier, in each document the item's text
// names. It is satisfied by ConversationLander, which reads each item's text
// from items, the tracker's reading the queue was ordered from.
//
// It is optional, and a pull wired without one pulls exactly the same work:
// what is lost is the closing, so a design-only item waits on the product
// manager closing it on evidence after the fact, which is what every one of
// them waited on before this existed — and what two of them cost a turn each
// for, one of them after a developer run had been spent on it.
type ScheduleLandings interface {
	Settle(ctx context.Context, entries []backlog.Entry, items map[string]beads.WorkItem) (LandingSweep, error)
}

// ScheduleClaims audits the items the tracker says are claimed against the runs
// the harness actually has, and gives back the ones with nothing alive behind
// them. It is satisfied by ClaimAuditor.
//
// It is optional, and a pull wired without one pulls exactly the same work and
// spends exactly what it spent before — the tracker reading the audit needs is
// made where the audit is, so a pull with no audit makes it where it always did.
// What is lost is the only thing that ever frees an item whose run died, which is
// why every session the harness builds is given one.
type ScheduleClaims interface {
	Audit(ctx context.Context, claimed []beads.WorkItem) (ClaimSweep, error)
}

// Starter runs one chosen item to its end. It is a function rather than the
// pipeline itself because a pull hands each run the configuration that pull
// read, and because what the scheduler needs from a run is only its outcome.
type Starter func(ctx context.Context, workItemID string, selection runstate.Selection) (Outcome, error)

// Pull is one reading of the harness: the configuration in force, the durable
// state built from it, and the way a chosen item is run. It is assembled fresh
// for every pull rather than once for the command, which is what makes a
// configuration edit take effect at the next selection.
type Pull struct {
	Tracker ScheduleTracker
	Runs    ScheduleRuns
	// Leftovers stops what runs with nothing going left running, once, as the
	// session starts (ScheduleLeftovers). Nil stops nothing there.
	Leftovers ScheduleLeftovers
	// SlotReleaseNotes is where each developer slot the pull gives back is said
	// on the run's work item (releaseSlots).
	SlotReleaseNotes ScheduleSlotReleaseNotes
	// Stoppages is the harness's own record of the work it stopped and nobody has
	// decided about, which is what tells a dependency block that has since cleared
	// from a stoppage somebody still has to release. It is optional, and a pull
	// wired without it holds every blocked item rather than choosing work whose
	// hold it could not read; see backlog.Holds for why that is the safe
	// direction. It is satisfied by *runstate.Store.
	Stoppages readmodel.Stoppages
	// Decisions is what triage has already decided about the items those
	// stoppages belong to, which is what separates a held item waiting on the
	// development manager from one waiting on the harness carrying her decision
	// out. It is optional, and a pull wired without it passes every held item over
	// as one nobody has decided about — which is where the answer went before the
	// two were told apart. It is satisfied by *runstate.TriageStore.
	Decisions readmodel.Decisions
	// Remains is what the repository actually holds of each stopped run's
	// change, which is what a hold on a preserved change is decided from rather
	// than the run's own removal flags. It is optional, and a pull wired without
	// it decides from the record and says so in the hold. It is satisfied by
	// *gitworktree.Manager.
	Remains readmodel.Remains
	Intake  IntakeHolds
	// MayStart is the decision on what may start under the named epics; the
	// pipeline asks it again where the run would begin. See StartDecision.
	MayStart StartDecision
	// Holds is the operator's pause over everything the harness spends. The pass
	// enforces nothing with it — the actions it fires read the same switch and
	// refuse under it — and reads it for one thing: whether a decision the pause
	// already stopped once is worth attempting again this pull. Optional, and a
	// pull wired without it attempts such a decision on every pull the pause
	// stands, which is what a pass that cannot see a switch has to do.
	Holds OperatorHolds
	// Moving is whether the state is being moved to the new home. While it is,
	// the pull starts nothing (moving.go). Optional, and a pull wired without it
	// reads no such record.
	Moving     MovingRecords
	Directives Directives
	// Gates is the human gates a person has passed; see ScheduleGates for why a
	// pull without one is refused rather than run.
	Gates ScheduleGates
	// NeedsDesignLabelled is since when each item has carried the needs-design
	// label, so the refusal of one says it. Optional: a pull wired without it
	// refuses the item in the same words without the time.
	NeedsDesignLabelled NeedsDesignLabelledReader
	// Staleness is optional; see ScheduleStaleness for what a pull without one
	// loses, which is a sentence rather than a constraint.
	Staleness ScheduleStaleness
	// Environment is the readiness a run also checks before reserving.
	Environment ScheduleEnvironment
	// Capacity is execution.max_concurrent_developers as this pull read it. It
	// bounds how many runs the scheduler starts; the reservation enforces the
	// same number across every process, and this only keeps the scheduler from
	// walking into a refusal it can see coming.
	Capacity int
	// MaxWaitingPullRequests is execution.max_waiting_pull_requests as this pull
	// read it, and PersonMerges is where the runs waiting for a person to merge
	// their pull request are read from. At the limit the pull chooses nothing
	// from the queue (waitingpullrequests.go). Zero, or no PersonMerges, is no
	// limit. PersonMerges is satisfied by *runstate.Store.
	MaxWaitingPullRequests int
	PersonMerges           PersonMergeWaits
	// TeamMerges is where the runs waiting for the team's merge are read from,
	// and TargetBranch is the branch this pull's runs land on. An item that
	// depends on one of those runs' items, which lands on the same target, is
	// offered although the tracker does not report it ready (teammergedeps.go).
	// Both are optional: no TeamMerges offers nothing extra, and no TargetBranch
	// counts a wait on any target as met, which is right for a harness with one
	// target branch. TeamMerges is satisfied by *runstate.Store.
	TeamMerges   TeamMergeWaits
	TargetBranch func(ctx context.Context) (string, error)
	// Slots is execution.developer_slots as this pull read it: what each of the
	// Capacity developer slots prefers, in slot order, with the slots the list
	// does not name preferring nothing. A slot that prefers a label pulls the
	// ready work carrying it first and the rest of the backlog only when none is
	// ready; see developerslot for how the free slots are read off what is in
	// flight. Empty is every slot pulling in the product manager's order, which
	// is what every pull did before slots could prefer anything.
	Slots []domain.DeveloperSlot
	// DeveloperProvider is the backend the configured developer runs on, which
	// is the provider a dispatch into a slot without an endpoint pair of its own
	// first invokes. Empty is a pull that cannot say, and every slot is then read
	// as being on whatever provider a hold names.
	DeveloperProvider domain.Backend
	// Poll is execution.work_poll as this pull read it: how long a watch session
	// waits before reading the queue again. It is read per pull like everything
	// else here, so an interval changed under a running session takes effect at
	// the next wait rather than at the next restart. A drain never waits and
	// never reads it.
	Poll time.Duration
	// BlockedRunsBeforeIntakeHold is execution.blocked_runs_before_intake_hold as
	// this pull read it: how many runs may block in a row, with nothing landing
	// between them, before the brake holds intake. Zero never brakes.
	BlockedRunsBeforeIntakeHold int
	// BrakeCooldown is execution.brake_cooldown as this pull read it: how long a
	// tripped brake waits for the development manager's decision before it
	// probes the line by itself. Zero waits for her summoned turn and no longer,
	// because the cooldown probes nothing while a summons is being taken or
	// waits for her conversation; see workBrake.
	BrakeCooldown time.Duration
	// BrakeEscalationCycles is execution.brake_escalation_cycles as this pull
	// read it: how many summons-and-probe cycles the brake goes round before it
	// escalates the hold to the Lead Product Manager itself, with the operator
	// told. Zero never escalates on its own.
	BrakeEscalationCycles int
	// Brake places that hold and works it. It is optional, and a session wired
	// without one counts the storm and reports it without stopping the line,
	// because a brake nothing can apply must not be reported as applied.
	Brake ScheduleBrake
	// Summons puts the trip in front of the development manager the moment the
	// brake trips. Optional; see ScheduleSummons.
	Summons ScheduleSummons
	// Spend prices what the session has spent. It is required of a pass that was
	// given a budget and of no other; see ScheduleSpend.
	Spend ScheduleSpend
	// Escalations delivers stopped work to the development manager. Optional; see
	// ScheduleEscalations.
	Escalations ScheduleEscalations
	// CarryOut fires the decisions she recorded about it. Optional; see
	// ScheduleCarryOut. It is re-read at every pull like everything else here, so a
	// decision recorded at any hour is fired at the next interval rather than at
	// the next time somebody looks.
	CarryOut ScheduleCarryOut
	// FeedbackRepairs is where the repairs decided from feedback on tracked pull
	// requests are found and carried out, in the scheduler's own order. Optional:
	// a pull wired without it leaves them to the forge check.
	FeedbackRepairs ScheduleFeedbackRepairs
	// Tree is the repository an item's stated prerequisites are read against, and
	// Triage is where an item that does not meet them is routed. Both optional;
	// see ScheduleTree and ScheduleTriage. They are re-read at every pull like
	// everything else here, so an item held back for a pinpoint the tree does not
	// have is pulled at the first pull after the code lands.
	Tree   ScheduleTree
	Triage ScheduleTriage
	// OtherFactories asks the factory an item's waits-on-factory marker names
	// whether its item there is live, and holds the item until it says so; see
	// otherfactory.go. It is kept across pulls by the session, so each check runs
	// at most once a minute. Nil asks nothing, and an item carrying the marker is
	// then held, because only an answer of live releases it.
	OtherFactories *OtherFactoryChecks
	// Protected is the set of paths a developer run's change may not touch,
	// built from the configuration this pull read and the exports its worktrees
	// hold out: the set the protected-path check in front of a run's checks
	// refuses. A file an item names inside it is not a file its run will change,
	// so the check of overlapping files leaves it out (writableSurfaces). The
	// zero value protects only the role definitions, which no grant reaches.
	Protected protectedpath.Set
	// Recurring fires what the configuration schedules on a cadence. Optional;
	// see ScheduleRecurring.
	Recurring ScheduleRecurring
	// Corrections wakes a role whose tracker block was refused, so the actions it
	// lost are re-issued without a person prompting it. Optional; see
	// ScheduleCorrections.
	Corrections ScheduleCorrections
	// EpicJoins judges the pieces that may join a named epic. Optional; see
	// ScheduleEpicJoins.
	EpicJoins ScheduleEpicJoins
	// EpicChecks makes the check of the whole of a named epic whose members are
	// all done. Optional; see ScheduleEpicChecks.
	EpicChecks ScheduleEpicChecks
	// Outages is the product's record of the provider answering nobody, and
	// Provider is what a watch asks whether the login has been renewed. Both
	// optional; see ScheduleOutages. A pull wired without them counts a dispatch
	// the provider turned away toward nothing all the same — that is decided from
	// the dispatch's own error — and loses only the wait between pulls.
	Outages  ScheduleOutages
	Provider ScheduleProvider
	// OutageProbe is how long a provider nobody can reach is left before a pull
	// is made into it again to find out whether it answers. It is
	// execution.usage_limit_unknown_reset_pause as this pull read it, because
	// that is the one interval the configuration states for "ask again rather
	// than being told when". Zero reads as the login's interval: a pull every
	// poll.
	OutageProbe time.Duration
	// DiskSpace reads free space on the disks the factory uses, and
	// DiskHoldFree is execution.disk_hold_free_gib in bytes: under it, the pull
	// places the hold on new work for low disk space (diskhold.go). Either
	// unset places no such hold; one already standing is still read.
	DiskSpace    ScheduleDiskSpace
	DiskHoldFree int64
	// UsageLimits is the product's record of the provider refusing the harness for
	// want of capacity, and Developers is every endpoint a developer's turn can
	// end on. Both optional; see usageWindow. A pull wired without them learns a
	// window only from a run that came back parked on one, which is what a session
	// restarted inside a window never has.
	UsageLimits readmodel.UsageLimits
	Developers  []readmodel.AgentEndpoint
	// DeveloperModels is execution.developer_models as this pull read it, so a
	// window that closes some developer models and not others is read against the
	// model each item's run would ask for. The first of Developers is the
	// developer agent as configured, which is what an item no rule names takes.
	// Optional; a pull wired without it reads every item as asking for that agent's
	// own model.
	DeveloperModels []config.DeveloperModelRule
	// CapacityProbes is the record of the probes sent into windows the provider
	// refused with no reset time, and UnknownResetProbe the interval they are
	// paced on: execution.usage_limit_unknown_reset_pause as this pull read it.
	// A refusal with no reset holds fresh dispatch to its model until one
	// interval after the later of the refusal and the last probe, when one run is
	// sent as the next probe. Both optional: a pull wired without the interval
	// holds nothing on a refusal with no reset, and one wired without the record
	// paces its probes in memory only, so a restarted session may probe at once.
	CapacityProbes    readmodel.CapacityProbeRecorder
	UnknownResetProbe time.Duration
	// CapacityServed and Conversations are what the refusals above are read
	// against before they hold anything: a refusal the provider has since served
	// its account and model through, or a refusal of a conversation its role has
	// replaced, holds no intake. Both optional; a pull wired without them holds on
	// every refusal until its quoted reset, as it did before the record existed.
	CapacityServed readmodel.CapacityServedRecord
	Conversations  readmodel.Conversations
	// Claims gives back the claims with nothing alive behind them. Optional; see
	// ScheduleClaims.
	Claims ScheduleClaims
	// TeamClaims keeps the claims this machine holds on the shared remote. It is
	// nil unless the project has team mode on; see ScheduleTeamClaims.
	TeamClaims ScheduleTeamClaims
	// Assignees clears, once, the assignees ended runs' claims left on
	// unfinished items (leftoverassignees.go). Optional; see ScheduleAssignees.
	Assignees ScheduleAssignees
	// Landings closes conversation-carried work whose landing is in the
	// repository. Optional; see ScheduleLandings. It is re-read at every pull
	// like everything else here, so an item whose design lands is closed at the
	// first pull after the revision is in the tree.
	Landings ScheduleLandings
	// Continuations is what a pull reads to continue a run paused on work its
	// item waits on once that work has closed. Optional; see
	// ScheduleContinuations.
	Continuations ScheduleContinuations
	// EndStopped ends a run no process holds that was asked to stop. Optional:
	// without it such a run waits for the next sweep (endStoppedCIWaits).
	EndStopped func(ctx context.Context, state runstate.State) error
	// CIWaits is what a pull reads about runs waiting for the forge's checks,
	// continuing each once the forge has decided. Optional; see CIWaitReader.
	CIWaits CIWaitReader
	// Documents is the confirmed documents waiting for a document landing to
	// free, which a pull starts as landings free whatever the developer slots
	// hold. Optional; see ScheduleDocuments.
	Documents ScheduleDocuments
	// Offers is the conversations holding a document write something held
	// back, whose writes a pull offers without waiting for the writer's next
	// message. Optional; see ScheduleOffers.
	Offers ScheduleOffers
	// OutsideFiles is the pinned outside files the harness brings in, at most
	// one at a time and holding no developer slot. Optional; see
	// ScheduleOutsideFiles.
	OutsideFiles ScheduleOutsideFiles
	// DocumentLandings is execution.document_landings as this pull read it: how
	// many confirmed documents may be landing at once, counted apart from
	// Capacity. Zero reads as the configuration's default.
	DocumentLandings int
	// Divergences is the product's record of the target branches the harness
	// will not catch up to the remote's. Optional; see ScheduleDivergences. A
	// pull wired without it chooses into a wedged target exactly as it did, and
	// each run it starts stops on the divergence itself.
	Divergences ScheduleDivergences
	// LaunchSettings is the product's record of a developer's provider that did
	// not put in force what a developer is launched with, and Build the harness
	// revision this pull runs, which a hold another build placed is lifted on.
	// Optional; see launchSettingsHeld. A pull wired without the record chooses
	// as it did, and each dispatch it makes is refused on the check itself.
	LaunchSettings ScheduleLaunchSettings
	// ReadingGuard is the product's record of a reviewer's provider that would
	// not run the guard in front of its reads. A run whose review waits on it
	// is continued once it has lifted (readingGuardLifted). Optional; a pull
	// wired without it continues no such run, and says so.
	ReadingGuard ScheduleReadingGuard
	// MergeQueues is the merge queues the session works beside its pulls, each
	// in a goroutine of its own (mergequeuedriver.go). Nil works none.
	MergeQueues ScheduleMergeQueues
	// IntakeQueries is the project's scheduled intake queries, each run in a
	// goroutine of its own beside the pull and holding no developer slot
	// (intakequeries.go). Nil runs none.
	IntakeQueries ScheduleIntake
	Build         string
	// RedeployDrainLimit is execution.redeploy_drain_limit as this pull read it:
	// how long a session that has found a build deployed over it waits out the
	// runs it hosts before restarting anyway, with those runs stopped and
	// preserved for the session that comes back. It is re-read at every pull like
	// everything else here, so a bound lengthened under a draining session moves
	// its deadline at the next pull. A drain never reads it.
	RedeployDrainLimit time.Duration
	Start              Starter
	// listings is this pull's one reading of each tracker listing it makes,
	// shared by everything in the pull that asks (cyclelistings.go). Schedule
	// sets it once per pull; a pull without it reads the tracker directly.
	listings *cycleListings
}

// ScheduleOutages is the product's record of the provider answering nobody, as
// a watch reads and clears it. It is satisfied by *runstate.ProviderOutageStore.
//
// A watch reads it before every pull. While it stands the session chooses
// nothing and says why — the brake never counts a dispatch the provider turned
// away, and a dispatch made into a login nobody has renewed would be turned
// away again — and it is the watch that finds the login renewed: a login is
// asked about cheaply, and a session polling every minute is what makes
// re-authentication resume the line without anybody releasing anything.
type ScheduleOutages interface {
	Standing() (runstate.ProviderOutage, bool, error)
	Clear() (runstate.ProviderOutage, bool, error)
}

// ScheduleProvider is the developer's provider, as a watch asks it one thing:
// whether the machine is logged in. It is satisfied by backend.Backend.
type ScheduleProvider interface {
	CheckAvailability(ctx context.Context) (backend.Availability, error)
}

// pullNeeds is what this pass will actually ask of a pull, which is not the same
// for every pass. A watch waits, so it needs an interval; a session spending
// against a number needs a way to read what it has spent. A drain asks for
// neither and is not refused for lacking either.
type pullNeeds struct {
	waits   bool
	bounded bool
}

func (p Pull) validate(needs pullNeeds) error {
	var problems []error
	if needs.waits && p.Poll <= 0 {
		problems = append(problems, fmt.Errorf("a watch interval of %s reads the queue with nothing between the readings", p.Poll))
	}
	// A drain with no bound is a session that waits on whatever its hosted run
	// happens to be doing, which is the two-hour silence the bound exists to end.
	if needs.waits && p.RedeployDrainLimit <= 0 {
		problems = append(problems, fmt.Errorf("a redeploy drain limit of %s never restarts a session that is hosting a run", p.RedeployDrainLimit))
	}
	// A budget with nothing to measure it against is the one refusal here that
	// is about the operator rather than about the harness: they asked for a
	// bound, and a pass that ran anyway would be reporting a bound it never had.
	if needs.bounded && p.Spend == nil {
		problems = append(problems, errors.New("a pull given a budget requires a way to price what it has spent"))
	}
	if p.Tracker == nil {
		problems = append(problems, errors.New("a pull requires a work tracker"))
	}
	if p.Runs == nil {
		problems = append(problems, errors.New("a pull requires the durable run state"))
	}
	if p.Intake == nil {
		problems = append(problems, errors.New("a pull requires the intake hold"))
	}
	if p.Directives == nil {
		problems = append(problems, errors.New("a pull requires the recorded directives"))
	}
	// A pull with no way to read the recorded human acts cannot tell a gate
	// somebody passed from one nobody has, so it would either hold every gated
	// item forever or start past all of them. Refusing here is the only reading
	// of that which is neither.
	if p.Gates == nil {
		problems = append(problems, errors.New("a pull requires the steps a person has recorded taking"))
	}
	if p.Start == nil {
		problems = append(problems, errors.New("a pull requires a way to start a run"))
	}
	if p.Capacity < 1 {
		problems = append(problems, fmt.Errorf("developer capacity is %d, which schedules nothing", p.Capacity))
	}
	return errors.Join(problems...)
}

// ended tells Ended, where set, that a run or pass of this session has ended.
func (s Scheduler) ended() {
	if s.Ended != nil {
		s.Ended()
	}
}

// Scheduler starts the work the harness chooses for itself, up to the
// configured developer capacity, and waits for every run it started.
type Scheduler struct {
	// Open assembles one pull. It is called once per pull rather than once per
	// scheduler, which is the whole of how a configuration change is picked up.
	Open func(ctx context.Context) (Pull, error)
	// Ended, where set, is told each time a run this session started, or a
	// recurring pass or turn it took beside the pull, has ended. It is called on
	// the session's own goroutine and decides nothing; the harness uses it to
	// know a status picture it keeps between pulls may have changed.
	Ended func()
	// CarryOutStartWait bounds how long a pull waits to hear whether the decided
	// recoveries it fired began, before giving a slot one of them handed back to
	// the decisions behind it. Zero is carryOutStartWait; see carryoutstart.go.
	CarryOutStartWait time.Duration
	// Limit bounds how many runs one pass starts. Zero means no bound on the
	// count, which is what an unattended scheduler wants; an operator sitting in
	// front of one wants a number. What ends an unbounded pass is what it was
	// asked for: an empty queue for a drain, and the operator for a watch.
	Limit int
	// Watching keeps the pass open when it runs out of work instead of
	// returning: the queue is read again after the configured interval, and the
	// pass ends only when the operator stops it, when a bound it was given is
	// reached, or when the harness can no longer be read.
	Watching bool
	// Budget caps what one session may spend, in the provider's own reported
	// dollars, over everything the session spends on: the runs it starts, and the
	// turns it takes itself putting stopped work in front of the development
	// manager. Zero is unbounded, which is what a drain has always been. The bound
	// is checked between pulls rather than during a run or a turn: what is already
	// spent is spent, and what stopping part way would lose is the work it bought.
	Budget float64
	// Sessions is where the session's state transitions are recorded. Optional;
	// see WatchSessions.
	Sessions WatchSessions
	// SessionID names this session where a run it stops for its own redeploy
	// records which session stopped it. Optional; a run stopped by a session
	// that gave none records none.
	SessionID string
	// Deployment is how a watching session finds out that the binary it is
	// executing has been deployed over. Optional; see ScheduleDeployment. It is
	// consulted only while watching, because a drain is a command somebody is
	// waiting on the return of rather than a process that outlives a deploy.
	Deployment ScheduleDeployment
	// stoppedRunGrace is how long a session restarting past its drain bound
	// waits for the runs it stopped to report back; zero is stoppedRunGrace's
	// default. It is a field only so a test can shorten it.
	stoppedRunGrace time.Duration
	// queueStepGrace is how long a session restarting past its drain bound
	// gives its merge queue passes to end on their own; zero is
	// queueStepGrace's default. It is a field only so a test can shorten it.
	queueStepGrace time.Duration
	// moveCheckEvery is how often the session's own timer looks at whether a
	// move onto a newly installed build has fallen due; zero is
	// buildMoveCheckEvery. It is a field only so a test can shorten it.
	moveCheckEvery time.Duration
	// moveFound, where set, is called on the timer's goroutine once the timer
	// has kept the moment it found the move due, so a test can wait for that
	// rather than for a fixed time. It is a field only for tests.
	moveFound func()
	// Watchdog notices that this product has started nothing at all while work
	// was ready, and records it where every surface reads it back. It is called
	// once per pull, from this loop's own goroutine and before anything is
	// chosen, and it decides nothing about the pass: it cannot stop it, cannot
	// fail it, and is never consulted about what to start.
	//
	// It is here because this is the harness's own loop — the one process that is
	// running whenever the harness is choosing work at all — and a watchdog that
	// hung off an optional process was no watchdog for the products that never
	// started one. What it catches from here is the session that is alive and has
	// stopped starting anything; the session that died writes nothing and is
	// caught by `yoyo reconcile`, which is the other invoker for exactly that
	// reason.
	//
	// It is optional, and a pass wired without one runs precisely as it did
	// before this existed. A drain is wired without one deliberately: it is a
	// command somebody is waiting on the return of rather than a process that
	// keeps running, which is the same reason the redeploy check is a watch's
	// alone. What it costs is the caller's to bound — see the gate in the command
	// that wires it, because this loop polls in seconds and the reading behind it
	// spawns a tracker process.
	//
	// pulled is when this session's previous pull began, and zero before its
	// first. The reading is taken before this pull, so work that became ready
	// while the session slept has not been pulled yet; a previous pull that
	// left no slot empty beside ready work says any work ready now became ready
	// after it, and the reading dates the wait no earlier
	// (readmodel.ReadyWaitingSince).
	Watchdog func(ctx context.Context, pulled time.Time)
	// PullBegan is told when each pull begins, from this loop's own goroutine,
	// after the stall reading above and before anything is chosen. A watching
	// session stamps the time beside its watch lock with it, so the stall check
	// `yoyo reconcile` takes from outside this loop can date a wait from this
	// session's latest pull rather than from its start
	// (docs/designs/dating-a-stall-from-outside-the-scheduler.md). Like the
	// watchdog it decides nothing about the pass, and a pass wired without it
	// runs as it did before.
	PullBegan func(at time.Time)
	// Sleep waits out one poll interval and reports false when the context ended
	// first. It is injected so a test does not have to spend real seconds, and
	// defaults to a timer.
	Sleep func(ctx context.Context, interval time.Duration) bool
	// Interval is the poll interval a watching session with a developer slot free
	// waits on beside a run of its own, which a completion may cut short. It is
	// injected apart from Sleep because it is raced against the run rather than
	// waited out whole, and defaults to a timer.
	Interval func(interval time.Duration) <-chan time.Time
	// MergeQueueAgain is how long a merge queue pass that ended waiting waits
	// before it goes round again on its own, without waiting for the next pull
	// (mergeQueuePasses.work). Zero is mergeQueueAgainEvery; a test shortens it.
	MergeQueueAgain time.Duration
	// Now stamps the recorded transitions. It defaults to the wall clock.
	Now func() time.Time
	// FollowUps is the check runner, whose round each poll runs before any hold
	// is read, and where a hold whose cause a check can confirm records the
	// follow-up it waits on. Optional; see ScheduleFollowUps.
	FollowUps ScheduleFollowUps
	// Log is where the session says what it met and could not sort, such as a
	// stop cause this build does not recognise. The command wires its error
	// output, which is the session's log; a scheduler without one says nothing.
	Log io.Writer
	// besideTurns, where set, counts each turn taken beside the pull that is not
	// a recurring firing until it has been handed back to be collected, so a test
	// whose injected Sleep does not wait in real time can wait one out; see
	// launchTurn.
	besideTurns *sync.WaitGroup
}

// Started is one item this pass chose, and what became of the run for it.
type Started struct {
	WorkItemID string `json:"work_item_id"`
	// Reason is what was recorded on the run as why this item was chosen. It is
	// repeated here so a schedule read on its own accounts for every run in it,
	// which is the same reason the run records it at all.
	Reason  string  `json:"reason"`
	Outcome Outcome `json:"outcome"`
	// Declined reports a start that never became a run because the slot or the
	// item went to another process between this pull and the reservation. It is
	// not a failure: the scheduler asked for something that had just stopped
	// being available, which is the ordinary outcome of two schedulers running.
	//
	// A triage decision the harness fired and a gate stopped is recorded here too,
	// and for the same reason rather than by analogy: nothing was reserved, claimed
	// or spent, so what happened is a start that never became a run. What the gate
	// said is the whole of the text, and the same account is on the item's own
	// triage record where it outlives this pass.
	//
	// So is an item the pipeline would not start because it was labelled
	// needs-design between this pull and the reservation (NeedsDesignError):
	// nothing was reserved, and the next pull reads the label and passes the item
	// over in the queue's own words.
	//
	// So is an item whose last run kept its approved change to be resumed
	// (KeptApprovalError): nothing was reserved, no other process took the work,
	// and that run holds the item until it is resumed or a re-run is decided.
	Declined string `json:"declined,omitempty"`
	// heldForDesign marks a Declined that is the needs-design label rather than
	// another process, so the exclusion says which.
	heldForDesign bool
	// heldByNamedEpics marks a Declined that is the item being outside the epics
	// the operator named.
	heldByNamedEpics bool
	// heldOnRemote marks a Declined that is the item's claim on the shared
	// remote, held by another factory or not reachable to take, in team mode.
	heldOnRemote bool
	// heldByKeptChange marks a Declined that is the item's last run keeping its
	// approved change to be resumed (KeptApprovalError).
	heldByKeptChange bool
	Failure          string `json:"failure,omitempty"`
	// NoteProblem is a run that paused and made its pause durable, and whose note
	// saying so on its work item could not be written (PauseNoteError). It is not
	// a Failure: the run is exactly as paused and resumable as one whose note was
	// written, so it counts toward nothing the brake counts, and the failed write
	// is said here instead so the item going quiet is still explained.
	NoteProblem string `json:"note_problem,omitempty"`
	// Probe marks the run the brake started under its own hold to find out
	// whether the line is fine. It is on the record because what became of it
	// decided the hold, and a reader of the schedule has to be able to see which
	// run that was.
	Probe bool `json:"probe,omitempty"`
	// Slot is the developer slot the item was pulled into, counted from 1 as the
	// configuration counts them. It is on the record beside the reason, which
	// says why that slot took it, so a reader checking a slot's preference against
	// what it actually pulled has both in one place.
	Slot int `json:"developer_slot,omitempty"`
	// Readopted names the run this start continued rather than began: one the
	// session before this one stopped for its own redeploy, picked up from
	// durable state at its recorded phase with every counter as it was. It is
	// on the record because a reader of the schedule is owed the difference
	// between a run this session chose and one it was handed.
	Readopted string `json:"readopted,omitempty"`
	// Readoptions counts how many times this session tried to pick that run up.
	// A re-adoption the pipeline never took — a lease another process held at
	// that moment, a tracker that would not answer — leaves the run's record
	// carrying its stop, and the session tries again at its next pull rather
	// than leaving a run whose note promises a re-adoption nobody is going to
	// make. The count is how a reader tells one such refusal from a run that
	// keeps being refused.
	Readoptions int `json:"readoptions,omitempty"`
	// began is when this session made the start, which a decision passed over
	// because of a start still before its reservation is told (occupiedWhy).
	began time.Time
	// slotless marks a start that holds no developer slot: a task that came
	// back without starting a run, or had not said whether it began by the
	// pull's bound, whose slot the pull took back; or a decided recovery the
	// pull fired with no slot free, only so that its own capacity check records
	// the full harness. It is never counted against a slot until its run is on
	// record (slotlessStarts).
	slotless bool
	// onRecord is the run a pull last saw on record over this start's item,
	// and countCorrected the run this session last said it had over-counted
	// (ownStartsTheRecordsFree, sayOwnSlotCountCorrected).
	onRecord       string
	countCorrected string
	// tookUp is the run already on record that this start took up — a
	// continuation after GitHub's checks or another wait, a re-adoption, a
	// decision carried out on a kept change — named when the start is made, so
	// the slot it counts is given back once that run ends even where no pull saw
	// it in flight in between (ownStartsTheRecordsFree). Empty for a fresh start.
	tookUp string
	// awayCause is set when Failure is the provider turning the dispatch away —
	// a login nobody has renewed, an API nothing reaches — which the settle reads
	// to count the start toward nothing. It is not on the record because the
	// failure already is, in words that say the same thing.
	awayCause domain.ProviderOutageCause
	// itemStatusRefused is set when Failure is a run that holds its item not
	// continued because of the status the item reads (ItemStatusRefusal), which
	// the settle reads to count the start toward nothing.
	itemStatusRefused bool
	// settingsHeld is set when Failure is the developer's provider found not to
	// put in force what a developer is launched with, which the settle counts
	// toward nothing for the same reason. See LaunchSettingsError.
	settingsHeld bool
	// environmental is set when the run stopped for a cause the environment
	// answers for rather than a verdict on the change — a dirty checkout, a
	// transport that did not answer, a sandbox that would not spawn, a target
	// branch that diverged from the remote's — which the settle reads to count
	// the stop toward nothing. It is not on the record because the outcome
	// already carries the classification.
	environmental bool
}

// Deferred is one pullable item this pass declined to start, and why.
//
// Six things land here: an unresolved directive, an item whose unfinished
// children already carry its execution, an item that would have raced work
// already in flight over the epic it was broken out of or over the same files,
// an item whose
// executor is a persona conversation rather than a developer run, an item
// somebody parked, and an item every free developer slot walked past for the
// label it prefers — left for another slot, which is a wait on capacity rather
// than on anything about the item. Each is named
// against the item rather than counted, because each is a fact about that item
// that nothing else in the harness would report — the first needs a person, and
// the rest are the scheduler passing over something the tracker called ready.
// The third is a wait rather than a refusal: the item is pulled at the
// first pull where what it would have raced has ended, and the run that pulls it
// records having waited. The last two are the opposite of a wait, and say so: no
// pull will ever take either, and what moves them is somebody opening the
// conversation the item names, or the product manager releasing the parking.
// The other reasons an
// item is not started — the tracker not calling it ready, a run for it already
// being in flight, no free developer slot — are facts about the pass rather than
// about any one item, and the counts on the schedule report them at that grain.
// A line per unready item would be a line per backlog entry on every pass, which
// is how a listing stops being read at all.
//
// An item is one line however many pulls passed it over, and the line says what
// the last of those pulls found rather than the first: an item held behind
// three runs in turn over a session names the third, with the run itself named
// so the reader can check it against `yoyo status`.
type Deferred struct {
	WorkItemID string `json:"work_item_id"`
	Reason     string `json:"reason"`
}

// Schedule is what one pass did.
type Schedule struct {
	Started  []Started  `json:"started,omitempty"`
	Deferred []Deferred `json:"deferred,omitempty"`
	// IntakeHeld is the operator's hold, when one is what stopped the choosing.
	IntakeHeld *runstate.IntakeHold `json:"intake_held,omitempty"`
	// Capacity and Occupied are what the last pull read: the configured limit,
	// and how many developer slots were already taken when it read it.
	Capacity int `json:"capacity"`
	Occupied int `json:"occupied"`
	// Admitted and Pullable are the size of the backlog and how much of it the
	// tracker called ready, as of the last pull that got far enough to read the
	// queue — a pull that found every slot taken stops before that, and leaves
	// these where the pull before it put them.
	//
	// They are the pass-level answer to why an item was not started, and they are
	// counts rather than a list on purpose: "nothing more is ready to pull" is a
	// different fact when the backlog is empty and when forty admitted items are
	// all waiting on something, and naming those forty every pass would bury the
	// deferrals that actually need reading.
	Admitted int `json:"admitted"`
	Pullable int `json:"pullable"`
	// BacklogRead reports that some pull got as far as reading the queue. Without
	// it, counts of zero would be indistinguishable from a pass that stopped
	// before it ever looked — a held intake, or a machine already full — and
	// "0 admitted items" over a backlog nobody read is the confident emptiness
	// every report in this harness is written to avoid.
	BacklogRead bool `json:"backlog_read"`
	// Stopped says why the scheduler stopped pulling, in the words of one of the
	// Schedule* reasons above.
	Stopped string `json:"stopped"`
	// Blocked is what refuses every run, as of the last pull.
	Blocked string `json:"blocked,omitempty"`
	// StalenessProblem names a staleness reading that failed. It costs the
	// recorded reasons a sentence and costs the schedule nothing else, so it is
	// reported beside the pass rather than failing it.
	StalenessProblem string `json:"staleness_problem,omitempty"`
	// AttemptProblem names a dispatch that never became a run and could not be
	// recorded where anything outside this session would find it. It costs the pass
	// nothing it was doing, so it is reported beside the pull rather than stopping
	// it — but never left unsaid: an attempt that failed into no record at all is
	// the silence the record exists to end, and a record that failed to be made is
	// the same silence one step further back.
	AttemptProblem string `json:"attempt_problem,omitempty"`
	// ReadinessProblem names a reading of the tree that failed, or an unready item
	// that could not be routed to the development manager. Neither stops the pass:
	// the first leaves the item chosen exactly as it would have been, and the
	// second leaves the refusal on this report rather than on the docket. Both are
	// said out loud, because a guard that silently stopped guarding is the failure
	// the guard was written against, one level up.
	ReadinessProblem string `json:"readiness_problem,omitempty"`
	// ReadinessUnchecked names citations the readiness check passed through
	// without checking, for the first item this pass found any in: a name in a
	// language it cannot read, or a standard Go name on a machine where Go's
	// standard library cannot be found. It is not a problem and holds nothing
	// back; it is said so a clean reading is not taken for a complete one.
	ReadinessUnchecked string `json:"readiness_unchecked,omitempty"`
	// Watched reports a pass that stayed open rather than draining, and Polls
	// counts the intervals it waited out. A session that started nothing and
	// polled four hundred times is a session that was alive, which is the fact a
	// schedule read afterwards would otherwise be missing.
	Watched bool `json:"watched,omitempty"`
	Polls   int  `json:"polls,omitempty"`
	// Escalated is the stopped work this pass put in front of the development
	// manager, and what she recorded about it. It is on the schedule for the
	// reason the started runs are: a pass that woke a role and spent a turn doing
	// it is a pass that did something, and an operator reading what the session
	// did must not have to infer it from her conversation.
	Escalated []Escalated `json:"escalated,omitempty"`
	// EscalationProblem names a delivery that did not reach her. It costs the
	// pass nothing it was doing, so it is reported beside the pull rather than
	// stopping it — but never left unsaid, because stopped work nobody was told
	// about is exactly what the delivery exists to prevent.
	EscalationProblem string `json:"escalation_problem,omitempty"`
	// EscalationsWaiting is the stopped work the epics the operator named keep
	// from her, as the latest sweep found it. Waiting is not a problem: each is
	// put to her once it may be.
	EscalationsWaiting []Escalated `json:"escalations_waiting,omitempty"`
	// CarriedOut is the decisions of hers this pass fired. Each is a run as well,
	// and appears among the started runs above like any other: this is the account
	// of why that run exists, which the queue-level report cannot give because the
	// item was never in the queue.
	CarriedOut []CarriedOut `json:"carried_out,omitempty"`
	// CarryOutProblem names a decision the harness tried to fire and a gate
	// stopped. It costs the pass nothing it was doing, so it is reported beside the
	// pull rather than stopping it — and it is never left unsaid, because a decision
	// that quietly fails to fire is the exact condition this pass exists to end. The
	// same account is on the item's own triage record and on the docket entry the
	// development manager reads, which is where it survives the session.
	CarryOutProblem string `json:"carry_out_problem,omitempty"`
	// HarnessActs is every act the harness took on its own on a stop while the
	// development manager was unavailable, on this pull (harnessacts.go).
	HarnessActs []HarnessActTaken `json:"harness_acts,omitempty"`
	// CarryOutReadProblem names a reading of the recorded decisions that failed,
	// which is a different fact from a gate refusing one and is kept apart from it
	// for that reason. A pass can read part of the record, fire what it could read,
	// and still have a decision nobody could read at all — and folding the two into
	// one line meant the successful attempt erased the account of the item nothing
	// ever looked at.
	CarryOutReadProblem string `json:"carry_out_read_problem,omitempty"`
	// CarryOutNoteProblem says a permanent refusal's tracker note is still
	// pending. It is independent of reading or attempting the refused action.
	CarryOutNoteProblem string `json:"carry_out_note_problem,omitempty"`
	// CarryOutUnattempted is the decisions of hers this pass found standing a poll
	// interval or more after they were recorded with no pass having attempted
	// them, each with why, and wrote onto the item. A decision the pass attempts
	// is fired or refused, and both say so; this is the ending that said nothing
	// until yoyodyne-ifd.428.39, and two re-runs sat in it for a week.
	CarryOutUnattempted []CarriedOut `json:"carry_out_unattempted,omitempty"`
	// CarryOutWaiting is every decision this pass offered and did not start,
	// each with what it waits on. The item's record is written only once a
	// decision has stood a poll interval (CarryOutUnattempted), and not at all
	// for one a gate already refused; this is what the pass's own log says about
	// it every pass, so a decided re-run never waits without its line.
	CarryOutWaiting []CarryOutWait `json:"carry_out_waiting,omitempty"`
	// ContinuationProblem names a run paused on work its item waits on that the
	// pass could not read or could not record continuing. It costs the pass
	// nothing it was doing, so it is reported beside the pull rather than stopping
	// it, and the paused run is read again at the next pull.
	ContinuationProblem string `json:"continuation_problem,omitempty"`
	// DocumentProblem says the documents waiting for a document landing to free
	// could not be read. Like a continuation problem it stops nothing else the pass does,
	// and the waits are read again at the next pull.
	DocumentProblem string `json:"document_problem,omitempty"`
	// DocumentOffers is how many times this session offered a conversation's
	// held-back document writes, and DocumentOfferProblem what went wrong with
	// the latest offer where something did (documentoffers.go).
	DocumentOffers       int    `json:"document_offers,omitempty"`
	DocumentOfferProblem string `json:"document_offer_problem,omitempty"`
	// OutsideFileProblem says the target branch's records of pinned outside files could
	// not all be read. It stops nothing else the pass does, and they are read
	// again at the next pull.
	OutsideFileProblem string `json:"outside_file_problem,omitempty"`
	// Fired is the recurring tasks this pass woke a role for, and what came back.
	// It is on the schedule for the reason the escalations are: a pass that woke a
	// role and spent turns doing it is a pass that did something, and an operator
	// reading what the session did must not have to infer it from a conversation.
	Fired []Fired `json:"fired,omitempty"`
	// RecurringProblem names a firing that failed or a schedule that could not be
	// read. Like the escalation's, it costs the pass nothing it was doing and is
	// reported beside the pull rather than stopping it.
	RecurringProblem string `json:"recurring_problem,omitempty"`
	// Corrected is the refused tracker blocks this pass woke a role to re-issue,
	// and what came back. It is on the schedule for the reason the firings are: a
	// pass that woke a role and spent a turn doing it is a pass that did something.
	Corrected []Corrected `json:"corrected,omitempty"`
	// CorrectionProblem names a wakeup that failed or a set of conversations that
	// could not be read. Like the two above, it costs the pass nothing it was doing
	// and is reported beside the pull rather than stopping it — but never left
	// unsaid, because a refusal nobody woke for is exactly the loss the wakeup
	// exists to prevent.
	CorrectionProblem string `json:"correction_problem,omitempty"`
	// EpicJoinProblem is why a piece that may join a named epic could not be judged.
	EpicJoinProblem string `json:"epic_join_problem,omitempty"`
	// EpicCheckProblem is why the check of the whole of a named epic could not be
	// made.
	EpicCheckProblem string `json:"epic_check_problem,omitempty"`
	// ProviderAway counts the dispatches this pass made that the provider turned
	// away because nobody was logged into it or nobody could reach it, and
	// ProviderOutage is the outage as the last pull found it standing, nil once
	// the provider answered. Neither counts toward the brake: the item is exactly
	// as startable as it was, and a brake that tripped on it would prescribe
	// `yoyo release`, which lifts nothing here.
	ProviderAway   int                      `json:"provider_away,omitempty"`
	ProviderOutage *runstate.ProviderOutage `json:"provider_outage,omitempty"`
	// OutageProblem names an outage that could not be read or cleared. It costs
	// the pass its wait between pulls and nothing else, so it is reported beside
	// the pull rather than stopping it.
	OutageProblem string `json:"outage_problem,omitempty"`
	// FollowUpReleased is every hold of the session's own it released because the check
	// that hold's follow-up waited on passed, each said as the channel was told
	// it, and FollowUpProblem names a follow-up that could not be read or
	// written. Neither stops the pass.
	FollowUpReleased []string `json:"follow_up_released,omitempty"`
	FollowUpProblem  string   `json:"follow_up_problem,omitempty"`
	// DiskHoldPlaced is the hold on new work for low disk space a pull of this
	// pass placed, said as the channel was told it, and DiskHeld the hold as
	// the last pull found it standing.
	DiskHoldPlaced []string `json:"disk_hold_placed,omitempty"`
	DiskHeld       string   `json:"disk_held,omitempty"`
	// Moving is the move to the new home as the last pull found it under way,
	// in one sentence, and empty where none was: while it stands the pull
	// starts nothing (moving.go).
	Moving string `json:"moving,omitempty"`
	// DivergedTargets is every target branch the last pull found recorded as one
	// the harness will not catch up to the remote's, empty once the convergence
	// sweep has lifted them. While any stands the session chooses nothing.
	// DivergedTargetProblem names a record that could not be read, which the pull
	// read past as though none stood.
	DivergedTargets       []runstate.DivergedTarget `json:"diverged_targets,omitempty"`
	DivergedTargetProblem string                    `json:"diverged_target_problem,omitempty"`
	// WaitingPullRequests is the pull requests waiting for a person to merge as
	// the last pull found them, where they were at the limit that stops new
	// work, and nil otherwise. WaitingPullRequestsProblem names a reading that
	// failed, which the pull read past as though the limit were not reached.
	WaitingPullRequests        *runstate.WaitingPullRequests `json:"waiting_pull_requests,omitempty"`
	WaitingPullRequestsProblem string                        `json:"waiting_pull_requests_problem,omitempty"`
	// LaunchSettingsHold is the hold on developers the last pull found standing,
	// nil once it is lifted or a pull was let through to check again.
	// LaunchSettingsProblem names a record that could not be read or lifted.
	LaunchSettingsHold    *runstate.LaunchSettingsHold `json:"launch_settings_hold,omitempty"`
	LaunchSettingsProblem string                       `json:"launch_settings_problem,omitempty"`
	// UsageWindowResetsAt is when the provider said the recorded window that held
	// this pass's last pull lifts, nil once no recorded window holds it.
	// UsageWindowProblem names a record that could not be read, which the pull
	// read past as though no window stood.
	UsageWindowResetsAt *time.Time `json:"usage_window_resets_at,omitempty"`
	UsageWindowProblem  string     `json:"usage_window_problem,omitempty"`
	// CapacityProbes is the developer runs this pass sent as the paced probe of a
	// window the provider refused with no reset time, at most one per window per
	// probe interval.
	CapacityProbes []CapacityProbeSent `json:"capacity_probes,omitempty"`
	// ReleasedClaims is the claims this pass audited against the runs the harness
	// has, found nothing alive behind, and gave back to the queue. It is on the
	// schedule for the reason the started runs are: a pass that freed work somebody
	// would otherwise have found stuck in the morning is a pass that did something.
	// It is named apart from Released below, which is the brake's own hold this
	// session lifted: two different things are given back, and one key for both
	// would have a reader of the JSON take a lifted hold for an unstuck item.
	//
	// ClaimProblem names the claims it found dead and could not give back. It costs
	// the pass nothing it was doing, so it is reported beside the pull rather than
	// stopping it — and never left unsaid, because an item nothing will ever pull
	// is exactly what the audit exists to stop being invisible.
	ReleasedClaims []runstate.ReleasedClaim `json:"released_claims,omitempty"`
	ClaimProblem   string                   `json:"claim_problem,omitempty"`
	// TeamClaims is what this pass did to the claims this machine holds on the
	// shared remote, in team mode: which it renewed, released, or found had been
	// taken over. TeamClaimProblem is what did not reach the remote; each is tried
	// again on the next pass and stops nothing.
	TeamClaims       *teamclaim.Upkeep `json:"team_claims,omitempty"`
	TeamClaimProblem string            `json:"team_claim_problem,omitempty"`
	// AssigneeCleanup is what this pass said about the one-time clearing of the
	// assignees ended runs' claims left on unfinished items, on the pass that
	// ran it; AssigneeCleanupProblem is why it could not run or be recorded,
	// which the next pass tries again.
	AssigneeCleanup        string `json:"assignee_cleanup,omitempty"`
	AssigneeCleanupProblem string `json:"assignee_cleanup_problem,omitempty"`
	// ReleasedSlots is the developer slots this pass let go because no live
	// worker was behind the run counting in them (ScheduleSlotRelease), each as
	// it was recorded on its run. SlotReleaseProblem is what could not be read or
	// written while doing so; it stops nothing.
	ReleasedSlots      []runstate.ReleasedSlot `json:"released_slots,omitempty"`
	SlotReleaseProblem string                  `json:"slot_release_problem,omitempty"`
	// SlotCountCorrections is each time this pass found it had counted a
	// developer slot for a run of its own that the run records say holds none,
	// in the words its log said it in (sayOwnSlotCountCorrected).
	SlotCountCorrections []string `json:"slot_count_corrections,omitempty"`
	// RunIndexProblem is what stopped the session rebuilding the index of run
	// records as it started (ScheduleRunIndex). It stops nothing: the next pull
	// tries again, and the index as it stands is read meanwhile.
	RunIndexProblem string `json:"run_index_problem,omitempty"`
	// Landed is the conversation-carried items this pass found landed in the
	// repository and closed. It is on the schedule for the reason the released
	// claims are: a pass that closed work somebody would otherwise have closed by
	// hand some turns later is a pass that did something, and a reader must not
	// have to infer it from the item's own record.
	//
	// LandingProblem names a landing the pass found and could not close, or a
	// reading of the homes that failed. It costs the pass nothing it was doing,
	// so it is reported beside the pull rather than stopping it — and never left
	// unsaid, because an item whose work is done and which nothing will close is
	// exactly the ceremony this exists to end.
	Landed         []LandedConversation `json:"landed,omitempty"`
	LandingProblem string               `json:"landing_problem,omitempty"`
	// QueuePasses are the merge queue passes this session made, and
	// QueueProblem what stopped the latest of them where something did.
	QueuePasses  []ScheduledQueuePass `json:"merge_queue_passes,omitempty"`
	QueueProblem string               `json:"merge_queue_problem,omitempty"`
	// IntakeRuns is how many intake query runs this session started, and
	// IntakeProblem what went wrong with the latest where something did
	// (intakequeries.go).
	IntakeRuns    int    `json:"intake_runs,omitempty"`
	IntakeProblem string `json:"intake_problem,omitempty"`
	// QueueHeld is the latest look at the approved changes the merge queue
	// held out, where it found any.
	QueueHeld *MergeQueueHeldPass `json:"merge_queue_held,omitempty"`
	// Braked is the intake hold this session's own failure-storm brake placed,
	// and BlockedInARow is what tripped it. What lifts it is on the hold's own
	// record: the development manager's decision, or a probe run that lands.
	Braked        *runstate.IntakeHold `json:"braked,omitempty"`
	BlockedInARow int                  `json:"blocked_in_a_row,omitempty"`
	// BrakeProblem names a brake that could not be applied or worked — no way to
	// place the hold, a hold that would not be written, a summons that did not
	// reach the development manager, a probe that could not be recorded. The
	// storm is still counted and still reported, because a brake that failed is
	// exactly the thing an operator must not find out about by inferring it from
	// the silence.
	BrakeProblem string `json:"brake_problem,omitempty"`
	// Released is the brake's own hold this session lifted, and why: the
	// development manager decided to, or the probe run landed. It is on the
	// schedule for the reason the brake is — a session that stopped the line and
	// started it again did both, and a reader must not have to infer the second
	// from the runs that followed.
	Released []BrakeRelease `json:"released,omitempty"`
	// BrakeEscalated is the brake's hold this session escalated to the Lead
	// Product Manager itself, with the operator told, at the cycle bound, with the cycles it spent and what stopped the
	// last probe. It is on the schedule for the reason a release is: a session
	// that stopped summoning anybody over a hold did something, and a reader must
	// not have to infer it from the summonses that stopped.
	BrakeEscalated *runstate.BrakeEscalation `json:"brake_escalated,omitempty"`
	// SpentUSD is what this pass spent, as the provider reported it: the runs it
	// started, and the turns it took itself putting stopped work in front of the
	// development manager. Budget is what it was allowed. Both are absent from a
	// pass nobody bounded and nothing priced.
	SpentUSD float64 `json:"spent_usd,omitempty"`
	Budget   float64 `json:"budget,omitempty"`
	// SpendProblem names run evidence that could not be priced. On an unbounded
	// pass it is a note beside a total that is a floor rather than an exact
	// number; on a bounded one it is why the session stopped, because a budget
	// measured against evidence nobody can read is no budget at all.
	SpendProblem string `json:"spend_problem,omitempty"`
	// RedeployProblem names a reading of the session's own binary that failed, so
	// whether a build has been deployed over it is a question nobody answered. It
	// costs the session its self-redeployment and nothing else, so it is reported
	// beside the pass rather than stopping it: a session that stopped choosing
	// work because it could not stat a file would be a worse failure than the
	// staleness it is guarding against.
	RedeployProblem string `json:"redeploy_problem,omitempty"`
	// Drain is the account of the session having found a build deployed over it
	// and waited out the runs it hosted: since when, for how long at most, and
	// what became of the runs still going when that bound ran out. It is absent
	// from a session nothing was deployed over.
	Drain *ScheduleDrain `json:"drain,omitempty"`
	// SessionProblem names a transition that could not be recorded. It costs the
	// session its visibility rather than its work, so it is reported beside the
	// pass rather than failing it — the alternative is a session that stops
	// working because nobody could be told it was working.
	SessionProblem string `json:"session_problem,omitempty"`
	// ReadsRetried counts the readings of the harness that failed and were made
	// again rather than stopping the session, and ReadProblem names the last of
	// them. Both are for the reader afterwards: a reading that succeeded on the
	// second attempt leaves nothing at all behind, so a session that rode out a
	// store outage overnight would otherwise be a session nobody could tell had
	// met one.
	ReadsRetried int    `json:"reads_retried,omitempty"`
	ReadProblem  string `json:"read_problem,omitempty"`
	// ReadFailure is the reading the session finally stopped on. A watch also
	// records how long the harness had gone on being unreadable when it did.
	//
	// It is a field of its own rather than the last value of ReadProblem because
	// the two are facts about different moments, and only this one is why the pass
	// ended. A pass stops as unreadable for a second reason — a pull that
	// assembles and is unusable — and a session that had ridden through a
	// contended reading an hour earlier would otherwise report that reading as
	// what stopped it, in the log this exists to make worth trusting.
	ReadFailure string `json:"read_failure,omitempty"`
}

// ScheduleDrain is what a session did about a build deployed over it. It is on
// the schedule for the reason the started runs are: a session that stopped two
// runs on its own clock did something to them, and an operator reading what the
// session did must not have to infer it from the runs' own records.
type ScheduleDrain struct {
	// Since is when the session found the deploy and stopped waiting on nothing
	// but the runs it hosted, and Bound is how long it was willing to wait.
	Since time.Time     `json:"since"`
	Bound time.Duration `json:"bound"`
	// BoundReached reports the wait having run out with runs still going, and
	// Stopped names the work items whose runs were stopped and preserved for the
	// session that comes back. A session whose runs all ended inside the bound
	// reports neither.
	BoundReached bool     `json:"bound_reached,omitempty"`
	Stopped      []string `json:"stopped,omitempty"`
	// Landings names the work items whose runs had already landed and were
	// running their landing checks when the bound ran out. Those checks were
	// stopped, so each landing is recorded as unverified; nothing is left for
	// the session that comes back.
	Landings []string `json:"landings,omitempty"`
	// QueueChecksWaited names the merge queues, by target branch, whose
	// candidate's checks were running when the bound ran out and were let finish
	// rather than run again whole on the new build.
	QueueChecksWaited []string `json:"queue_checks_waited,omitempty"`
	// ChecksWaited names the work items whose runs had a check running when the
	// bound ran out and were left to finish it rather than stopped part-way
	// through it; each then stopped itself before its next check. Records from
	// sessions that waited out whole check stages name those here too.
	ChecksWaited []string `json:"checks_waited,omitempty"`
	// ChecksCut names the work items whose runs were being waited on for a
	// running check past the bound and were stopped part-way through it instead,
	// because another developer slot was held by a run stopped for the restart,
	// which only the new build can continue (cutCheckWaits). Each is in Stopped too; the check runs again from its
	// start on the new build, and the checks it had passed keep their results.
	ChecksCut []string `json:"checks_cut,omitempty"`
	// Unreported names the work items whose runs the bound stopped and which had
	// not reported back within stoppedRunGrace when the session restarted. The
	// restart does not wait on them: a stopped run has no process left to wait
	// for, and the session that comes back reads each run's own record.
	Unreported []string `json:"unreported,omitempty"`
	// Unworked names the work items whose start the session stopped waiting on
	// because it had had no run in flight on record for countedGrace or longer:
	// nobody was working it, so the move did not wait on it (stopUnworked).
	Unworked []string `json:"unworked,omitempty"`
	// Skipped counts the pulls the session declined to make into a free seat
	// because the bound was closer than one poll interval away, and Problem
	// names a reading of the hosted runs that failed while the bound was being
	// applied. Both are said because a pull the session did not make is
	// otherwise indistinguishable from one it found nothing for.
	Skipped int    `json:"skipped,omitempty"`
	Problem string `json:"problem,omitempty"`
	// PassesHeld reports the session having stopped starting recurring passes
	// because the bound was too close, or past, for one to finish before the
	// restart (redeployDrain.declinesPasses); the session that comes back takes
	// any that fell due. PassesStopped names the recurring passes still taking their turns
	// when the session stopped them for the restart; each is taken again first
	// by the session that comes back.
	PassesHeld    bool     `json:"passes_held,omitempty"`
	PassesStopped []string `json:"passes_stopped,omitempty"`
	// Promotions names the work items whose runs were at their promotion past
	// the bound, and Documents those of the document landing runs the session
	// hosted then; PassDocuments is the most document landing runs its
	// recurring passes had going at one look past the bound. The restart waits
	// for each of them to end, because none is stopped part-way.
	Promotions    []string `json:"promotions,omitempty"`
	Documents     []string `json:"documents,omitempty"`
	PassDocuments int      `json:"pass_documents,omitempty"`
	// RestartedAt is when the session restarted, so a restart that came after
	// its bound can say how long after and why (LateSays).
	RestartedAt time.Time `json:"restarted_at,omitzero"`
}

// LateSays is why a restart came after its bound ran out, in plain words, and
// empty for one that came inside it: how long after, and each thing the
// session waited for on purpose past the bound. Where nothing it waits for on
// purpose was recorded, it says so, because then the time past the bound is
// not the restart's ordinary timing and somebody should look at it.
func (d ScheduleDrain) LateSays() string {
	if d.RestartedAt.IsZero() || d.Bound <= 0 {
		return ""
	}
	end := d.Since.Add(d.Bound)
	late := d.RestartedAt.Sub(end).Round(time.Second)
	if late < time.Second {
		return ""
	}
	said := fmt.Sprintf("the restart came at %s, %s after its limit of %s ran out at %s", runstate.LocalStamp(d.RestartedAt), late, d.Bound, runstate.LocalStamp(end))
	var waits []string
	if len(d.Promotions) > 0 {
		waits = append(waits, fmt.Sprintf("%d run(s) at their promotion, which is never stopped part-way: %s", len(d.Promotions), strings.Join(d.Promotions, ", ")))
	}
	if documents := len(d.Documents) + d.PassDocuments; documents > 0 {
		waits = append(waits, fmt.Sprintf("%d document landing run(s), which are never stopped part-way", documents))
	}
	if len(d.QueueChecksWaited) > 0 {
		waits = append(waits, fmt.Sprintf("the running checks of the merge queue candidate for %s, which are never cut off", strings.Join(d.QueueChecksWaited, ", ")))
	}
	if len(d.ChecksWaited) > 0 {
		waits = append(waits, fmt.Sprintf("a check already running in %d run(s), so it was not started over on the new build: %s", len(d.ChecksWaited), strings.Join(d.ChecksWaited, ", ")))
	}
	if len(d.PassesStopped) > 0 {
		waits = append(waits, fmt.Sprintf("%d recurring pass(es) to record that the restart stopped them: %s", len(d.PassesStopped), strings.Join(d.PassesStopped, ", ")))
	}
	if len(d.Stopped) > 0 {
		waits = append(waits, fmt.Sprintf("%d stopped run(s) to record where they got to", len(d.Stopped)))
	}
	if len(waits) == 0 {
		return said + ", and nothing the session waits for on purpose was recorded as holding it, so the delay is not the restart's ordinary timing: the session was busy with other work between its looks at the limit, or there is a fault, and it is worth looking into"
	}
	return said + ", because it waited for " + strings.Join(waits, "; and for ")
}

// Chosen is how many runs this pass chose and began, which is what a `--limit`
// counts. A run re-adopted from the session before this one was chosen by that
// session and counted there; counting it again here would spend the operator's
// bound on a continuation every deploy hands over.
func (s Schedule) Chosen() int {
	chosen := 0
	for _, started := range s.Started {
		if started.Readopted == "" {
			chosen++
		}
	}
	return chosen
}

// Schedule pulls ready work and runs it, up to the capacity the configuration
// allows. A drain returns once every run it started has ended; a watch stays
// open, waiting out the configured interval whenever it finds nothing to start,
// and returns when the operator stops it or a bound it was given is reached.
//
// It returns an error only for something that stopped it pulling. A run that
// failed is on the schedule as a failed run, because one item failing is not a
// reason for the pass to stop choosing others — that decision belongs to the
// operator holding intake, or to the development manager replanning the item.
func (s Scheduler) Schedule(ctx context.Context) (Schedule, error) {
	if s.Open == nil {
		return Schedule{}, errors.New("a scheduler requires a way to open a pull")
	}
	if s.Limit < 0 {
		return Schedule{}, fmt.Errorf("a scheduler limit of %d starts nothing", s.Limit)
	}
	if s.Budget < 0 {
		return Schedule{}, fmt.Errorf("a session budget of %.2f spends nothing", s.Budget)
	}

	schedule := Schedule{Watched: s.Watching, Budget: s.Budget}
	session := s.session(&schedule)
	// completions carries each started run back to this goroutine, which is the
	// only one that touches the schedule. The runs themselves never share
	// anything: each has its own worktree, its own reservation, and its own
	// pipeline built from the configuration its pull read.
	completions := make(chan completed)
	// deliver is how a run's goroutine hands its ending to completions. A session
	// restarting past its drain bound stops waiting for runs it stopped that have
	// not reported back, and a delivery made after that is dropped rather than
	// left blocked on a channel nobody reads any more.
	abandoned := make(chan struct{})
	defer close(abandoned)
	// handedBack is the starts whose goroutine has finished and is handing its
	// ending back, noted before the hand-over, which waits until the session
	// next collects an ending: at the top of the next look, or in a wait. A look
	// can take minutes, so a start that failed or came back without reserving
	// can stay on mine for the rest of the look it ended in. A decided recovery
	// of its item reads this so it is not passed over for a start that has
	// already ended (nextCarryOutsExcept).
	handedBack := &startsHandedBack{}
	// returning counts every ending being handed over and not yet collected,
	// decisions carried out included, which is what the top of each look
	// collects (collectReturned).
	var returning atomic.Int64
	deliver := func(done completed) {
		returning.Add(1)
		// A decision carried out is not one that came back without starting: it
		// is the decision done, and the item stays this session's until its
		// ending is collected. Noted, a pull that had read the decisions still
		// outstanding just before it finished would fire the same decision again.
		if done.carriedOut == nil || !done.carriedOut.Carried {
			handedBack.note(done.index)
		}
		select {
		case completions <- done:
		case <-abandoned:
		}
	}
	// mine is the items this pass has started and not yet collected, by work
	// item. It exists because a run does not appear in the durable state until it
	// reserves, which is several steps after it is started, and a pull that
	// counted only the recorded runs would start the same slot twice. A start
	// that has waited far longer than that, on a slow tracker, stops counting
	// against the slots while its item stays taken (stalledStarts).
	mine := make(map[string]int)
	// remember puts one start on mine and notes when it was made, so a decision
	// passed over because of it can say which start it was and how long ago it
	// began (occupiedWhy).
	remember := func(id string, index int) {
		mine[id] = index
		schedule.Started[index].began = s.now()
	}
	// elsewhere is the runs another process had in flight at the last pull, by run
	// identifier, and ended is the runs of this session collected since then. The
	// next pull reads both to say which slots freed and whose runs had held them:
	// a run of another process leaves no completion here, so the only way this
	// session learns one ended is that a pull no longer finds it in flight.
	elsewhere := map[string]string{}
	var ended []freedSlot
	// indexRebuilt is whether this session has rebuilt the index of run records
	// yet; see ScheduleRunIndex.
	indexRebuilt := false
	// leftoversStopped is whether this session has stopped what runs with
	// nothing going left running; see ScheduleLeftovers.
	leftoversStopped := false
	// cadence is what this pass knows about why a recurring task might not have
	// fired when it fell due; see recurringWatch.
	cadence := recurringWatch{opened: s.now(), missed: map[string]time.Time{}, waiting: map[string]recurringHold{}}
	// firings is the recurring firings this session has in flight, each taking
	// its turns in a goroutine of its own and holding its own conversation and
	// nothing else; see recurringfirings.go. They are collected at the top of
	// every pull and waited out when the session ends, like its runs.
	// publications is the document landing runs those firings have going, which
	// a restart waits for rather than stops; see passPublications.
	publications := &passPublications{}
	// passesMove tells those firings when a move onto a new build falls due, so
	// each starts no further turn from then; see passMove.
	passesMove := &passMove{}
	firings := newRecurringFirings(withPassMove(withPassPublications(session.passingBeside(ctx), publications), passesMove))
	firings.taken = s.besideTurns
	defer firings.cancel(nil)
	// queuePasses is the merge queue passes in flight, one per queue, worked
	// beside the pull as the firings are and collected the same way.
	queuePasses := newMergeQueuePasses(session.passingBeside(ctx))
	queuePasses.again = s.MergeQueueAgain
	defer queuePasses.cancel()
	// intakeRuns is the intake query runs in flight, at most one per query,
	// worked beside the pull as the queue passes are and collected the same way.
	intakeRuns := newIntakeRuns(session.passingBeside(ctx))
	defer intakeRuns.cancel()
	// offers is the offers of conversations' held-back document writes in
	// flight, worked beside the pull as the intake runs are and collected the
	// same way; a document landing run one starts is counted with the passes'
	// (documentoffers.go).
	offers := newDocumentOffers(ctx, publications)
	defer offers.cancel()
	// tried is every item this pass has already started, against the item as it
	// read at the time and what became of the start. A drain never looks at that
	// reading: nothing is ever removed, because a run that ends without moving the
	// item out of the ready queue would otherwise be chosen again on the next pull.
	//
	// A watch cannot afford that rule in either direction. Keeping an item out
	// for the life of a session that never ends is a queue the session can never
	// get back to; letting it back in unconditionally is the failure that
	// provoked this guard — an item whose run fails before it starts leaves the
	// item exactly as ready as it was, and a loop with no memory would re-pull it
	// every interval until somebody noticed. So a watch remembers what the item
	// looked like and tries it again when that changes, which is the same thing a
	// person means by "nothing has changed, don't try again".
	//
	// What each exclusion is for travels with it, because the exclusion outlives
	// every other account of the start that made it. A run this session started and
	// finished has a record anybody can read; a start that failed before a run was
	// reserved has none at all, so an item excluded by one is an item nothing
	// anywhere accounts for. That is the shape that idled a queue of seventy-four
	// on 2026-09-13, and it is why the reason is carried rather than derived by
	// whoever asks later.
	tried := make(map[string]attempt)
	// deferred is the items already named on the schedule as passed over — paused
	// by a directive, or covered by children carrying their execution — against
	// where on the schedule each is named. It bounds the report rather than the
	// choosing: both are re-read at every pull, so an item stops being deferred
	// the moment somebody resolves what paused it or closes what covered it.
	deferred := make(map[string]int)
	// passOver names an item on the schedule as passed over, once: an item held
	// across a hundred polls is one line in the report. A later pull that passes
	// the same item over for a later reason rewrites that line rather than leaving
	// the first, because the report is rendered when the session ends and the
	// reason it carries has to be the last pull's. On 2026-09-18 a report rendered
	// with each sibling's first reason named a run that had failed two days
	// earlier as what they were all still waiting on, and was read as the guard
	// holding a developer slot on a dead run.
	passOver := func(workItemID, reason string) {
		if index, named := deferred[workItemID]; named {
			schedule.Deferred[index].Reason = reason
			return
		}
		deferred[workItemID] = len(schedule.Deferred)
		schedule.Deferred = append(schedule.Deferred, Deferred{WorkItemID: workItemID, Reason: reason})
	}
	// keepWait keeps, on a ready item this pull did not start, the reason it
	// did not start, as the one current value the tracker holds for the item
	// beside its notes; see schedulingwait.go. It decides nothing: every pull
	// still asks every question afresh, and the value is only what the last pull
	// that passed the item over said about it. waitTracker and waitItems are the
	// pull's, set once the queue is read.
	var waitTracker ScheduleTracker
	var waitItems map[string]beads.WorkItem
	// keptThisPull is every item the pull has decided a reason for so far, so
	// that clearing lapsed reasons after the slots are filled does not wipe one
	// the pull has just kept (lapsedwaits in schedulingwait.go). It is reset at
	// the top of every pull.
	keptThisPull := map[string]bool{}
	// firingsBetween claims the recurring passes that fell due while the pull is
	// still at work below the schedule; it is set once the session's firings
	// are, below.
	var firingsBetween func()
	// keepReason is the tracker half of keepWait, for a reason already worded;
	// an empty reason clears the value.
	keepReason := func(workItemID string, class runstate.PassedOverClass, reason string) {
		keptThisPull[workItemID] = true
		// The queue was read with each item's kept reason, so a reason that has
		// not changed costs no tracker write and no read.
		if item, read := waitItems[workItemID]; read {
			if _, changed := beads.NextSchedulingWait(item.SchedulingWait, string(class), reason, s.now()); !changed {
				return
			}
		}
		// Each reason kept is a tracker read and a write, and a pull that keeps
		// a hundred of them against a slow tracker is half an hour long.
		firingsBetween()
		if err := recordSchedulingWait(ctx, waitTracker, workItemID, class, reason, s.now()); err != nil {
			schedule.CarryOutReadProblem = joinProblem(schedule.CarryOutReadProblem, fmt.Sprintf("record why %s has not started: %v", workItemID, err))
		}
	}
	// pullSlots is what the pull says about the developer slots it leaves empty,
	// and whyPassed the reason it kept for each item it passed over, which that
	// account names (emptyslots.go). Both are the pull's and are reset at the top
	// of every pull.
	pullSlots := newSlotAccount()
	whyPassed := map[string]string{}
	keepWait := func(workItemID string, class runstate.PassedOverClass, reason string) {
		whyPassed[workItemID] = reason
		passOver(workItemID, reason)
		keepReason(workItemID, class, schedulingWaitReason(reason, waitItems))
	}
	// keepOnItem is keepWait's tracker half alone, for an exclusion the poll
	// already names in its own words; see eligibilityReading.keepReason.
	keepOnItem := func(workItemID string, class runstate.PassedOverClass, reason string) {
		keepReason(workItemID, class, schedulingWaitReason(reason, waitItems))
	}
	// sequencedEarlier is the items this pass passed over because starting them
	// would have raced work already in flight, against the conflict that held
	// each one. It
	// decides nothing — every pull re-reads what is actually in flight — and is
	// remembered so that the selection which eventually pulls one can say it
	// waited, which is the only place that fact survives the pass.
	sequencedEarlier := make(map[string]conflict)
	// waitingOn is the decisions this session has attempted and a gate shut for
	// everything at once stopped, against the gate that stopped each. The record
	// does not pace those refusals, so it offers the same decision on every pull
	// the gate stands; this is what keeps the pass from attempting every offer.
	// It is read against the switches the pull can see, and a decision is dropped
	// from it by any attempt that ended some other way.
	waitingOn := make(map[string]string)
	// blockedInARow counts the runs that ended blocked with nothing landing
	// between them. It is the storm the brake watches for, and it is reset by any
	// run that finishes: one item failing is not a systemic failure, and the
	// per-item guard above is what that case is for. storm is those same runs
	// by name, with the reason each blocked, because a brake that trips puts
	// them in front of the development manager rather than telling her a number.
	blockedInARow := 0
	var storm []runstate.BrakeBlockedRun
	// spend is how the runs this session started are priced, taken from the last
	// pull that could be opened. It is held outside the loop because a run
	// collected after the final pull still cost what it cost.
	var spend ScheduleSpend
	var environment ScheduleEnvironment
	refused := ""
	// checksHeld is a run of this session's having stopped because no configured
	// check could run on its change, which holds new work until a probe
	// (machineChecksHold).
	var checksHeld machineChecksHold
	// diskHeld is the hold on new work for low disk space as the last pull found
	// it standing, kept only so its lifting can be said (diskhold.go); whether it
	// stands is read from its follow-up at every pull.
	var diskHeld checkrun.DiskHold
	// A refusal cools only until the next poll, never until the item changes.
	pollPassed := func() {
		forget(tried)
		refused = ""
	}
	// docket is where a dispatch that never became a run is recorded, taken from
	// the same pull and held outside the loop for the same reason: a start that
	// fails after the final pull failed just as much, and the record of it is the
	// only thing that will ever say so.
	var docket ScheduleTriage
	// brake is the hold the brake works, and summons how it reaches the
	// development manager, both taken from the same pull and held outside the
	// loop for the same reason again: the probe run is collected wherever it
	// ends, and what it decides about the hold has to be written when it does.
	var brake ScheduleBrake
	var summons ScheduleSummons
	var cooldown time.Duration
	var cycleBound int
	// drain is the session having found a build deployed over the one it is
	// executing. From that point it restarts the moment it hosts nothing, and
	// until then carries on — polling, pulling into free seats, firing its
	// recurring tasks — for at most the bound the configuration puts on the wait.
	// Past the bound the runs it hosts are stopped where they are and preserved
	// for the session that comes back. Draining is about the runs the session
	// hosts and not about the scheduler's other duties: the two-hour silence of
	// 2026-09-19 was a session that had stopped everything to wait on one run's
	// checks under load, with the second seat empty and two recurring passes
	// missed.
	var drain redeployDrain
	// moves is the session's own timer on whether a move onto a newly
	// installed build has fallen due, which a pull asks before every start it
	// makes (movewatch.go), and noticeMove begins the drain from the moment the
	// timer found the move due, once, wherever the pull is when it asks.
	moves := &moveWatch{}
	stopMoveWatch := s.watchForMove(ctx, moves)
	defer stopMoveWatch()
	var noticeMove func() bool
	// hosted is how each run this pass started is stopped for the drain bound, by
	// its index on the schedule. Each run has a context of its own rather than
	// sharing one so that a run at its promotion can be left to finish while the
	// ones at their checks are stopped.
	hosted := make(map[int]context.CancelCauseFunc)
	// landings is which of those runs are over and in their landing checks, as
	// each run's pipeline says so on the context it is hosted under. A run in its
	// landing has no in-flight record to read a phase off, and is told apart
	// from one still before its claim by this alone.
	landings := &hostedLandings{}
	// boundSaid is the bound running out having been said in the watch log,
	// which is done once however many looks at the top of the loop apply it —
	// except while the restart waits on a promotion, a running check, or a
	// document landing, which is said again; see promotionResayEvery.
	// boundSaidAt is when it was last said, and waitingSaid what that line was
	// waiting on (redeployDrain.waitingOn).
	boundSaid := false
	var boundSaidAt time.Time
	waitingSaid := ""
	// queueWaits is the merge queue check stages the last look past the bound
	// left running, which the restart waits for; see queueCheckStages.
	var queueWaits []runstate.WatchCheckWait
	// runs is the durable run state as the last pull read it, held outside the
	// loop because the drain bound is applied at the top of the loop, before a
	// pull is opened, and applying it means reading which phase each hosted run
	// is at.
	var runs ScheduleRuns
	// readopted is every run this session has tried to pick up from a session
	// before it, by run id, against its entry on the schedule. The entry is kept
	// so a re-adoption made again is one line reporting its latest attempt rather
	// than a line per poll: what decides whether it is made again is the run's
	// own record, which carries the stop until a pipeline consumes it.
	readopted := make(map[string]int)
	// runsSaidFree is every run, other than this session's own starts, that a
	// pull found its record holding no slot and said so once
	// (sayRunCountCorrected).
	runsSaidFree := map[string]bool{}
	// pulledAgainFor is every run whose leaving its slot part-way through a pull
	// sent the session straight into another pull (slotsLeftDuringPull), so
	// one run does that at most once.
	pulledAgainFor := map[string]bool{}
	// retries is the run of harness readings that have failed with none
	// succeeding between them. See readRetries: it is what lets a watch ride
	// through the store contention a reconcile or a settling run makes, and what
	// stops the session once the failures have gone on too long to be contention.
	var retries readRetries
	// window is the provider's usage window this session is inside, learned from a
	// run that came back parked on one. It is held across pulls because that is how
	// long it lasts: the run that met the limit is one invocation, and every other
	// one the session would make meets the same refusal until the window rolls.
	//
	// It is what the session had no way to say before. The refusal was durable in
	// the run's own state and nowhere a surface reading the product would look, so
	// a session waiting out ninety minutes of it on 2026-09-05 was indistinguishable
	// from one that had died — and the watchdog said exactly that.
	var window providerWindow
	running := 0
	// The schedule is fired once at its place in every pull, and a pull can be
	// long: one that keeps the reason on each of a hundred items a pull passed
	// over, against a tracker taking up to two minutes a call, is half an hour,
	// and a pass falling due just after the pull's firing would wait all of it
	// with places free. So a pull at work below the schedule goes back to it
	// between its slow steps, at most once every firingCheckEvery: it takes in the
	// firings that have ended, so their places are free, and claims what has
	// fallen due, on the session's own goroutine as the pull's firing does.
	// pullRecurring is the schedule this pull fired, and nil before it has, or
	// where it fires only in place.
	var pullRecurring ScheduleRecurringConcurrent
	var firingsChecked time.Time
	waitsSaid := ""
	// pullPoll is the poll interval the latest pull read, which the drain's test
	// for starting a recurring pass is made against (passesHeld), and passesHeldSaid
	// whether the session has said yet that it holds passes back for the restart.
	var pullPoll time.Duration
	passesHeldSaid := false
	// movingHeld is whether the latest pull found the state being moved to the
	// new home, which starts no recurring pass between its steps either.
	movingHeld := false
	// passesHeld reports a session draining to restart that starts no new
	// recurring pass now: one that hosts no run, so the restart is not put off by
	// one, which is work held back for the move; or one whose bound is too close
	// or past for a pass started now to finish before it
	// (redeployDrain.declinesPasses), which is said once. The second is not
	// counted as work held back, because nothing here knows whether any pass was
	// due, and a move is reckoned from the first moment it held work back.
	passesHeld := func() bool {
		if movingHeld {
			return true
		}
		if !drain.active {
			return false
		}
		if running == 0 {
			drain.paused(s.now(), runstate.DrainHoldPassNotStarted)
			return true
		}
		boundIn, declined := drain.declinesPasses(pullPoll, s.now())
		if !declined {
			return false
		}
		schedule.Drain.PassesHeld = true
		if !passesHeldSaid {
			passesHeldSaid = true
			session.note(passesHeldSays(boundIn, drain.boundReached || !s.now().Before(drain.deadline())), running)
		}
		return true
	}
	fireBeside := func() {
		firingsChecked = s.now()
		cadence.hold(s.startFirings(ctx, &schedule, pullRecurring, firings, &cadence))
		waitsSaid = sayWaitingFirings(session, cadence.waiting, waitsSaid, running)
	}
	firingsBetween = func() {
		noticeMove()
		if pullRecurring == nil || ctx.Err() != nil || s.now().Before(firingsChecked.Add(firingCheckEvery)) {
			return
		}
		s.collectFirings(&schedule, firings, &cadence, false)
		// A session draining to restart starts a new firing only where it could
		// expect to finish before the restart, as at the pull's own firing.
		if passesHeld() {
			return
		}
		fireBeside()
	}
	// continuing is the started entries that are continuations of a run paused on
	// work its item waited on, against that run, and refusedContinuations is the
	// continuations this session attempted that did not get the run going, so a
	// pull leaves each for continuationRetry rather than attempting it every poll.
	continuing := map[int]string{}
	// continuedFrom is the record each of those continuations was started from,
	// so a pull can tell a run whose dispatch has yet to take its slot back,
	// whose record still shows that pause, from one that took it and has since
	// paused again (stillPausedAsContinued).
	continuedFrom := map[int]runstate.State{}
	refusedContinuations := map[string]refusedContinuation{}
	// refusedDocuments is the waiting documents this session started whose start
	// failed, so a pull leaves each for continuationRetry rather than attempting
	// it every poll.
	refusedDocuments := map[string]refusedDocument{}
	// myDocuments is the waiting documents this session started whose runs have
	// not come back, by the run each is landed as, so a pull counts each against
	// the document landings rather than a developer slot before its run is
	// recorded.
	myDocuments := map[string]bool{}
	// myOutsideFile is the run that brings a file in this session started and
	// that has not come back, so a pull starts no second one beside it before
	// its run is recorded.
	myOutsideFile := ""

	// settle takes one finished run into the schedule: what became of it, what it
	// cost, and what it does to the storm the brake is counting.
	settle := func(done completed) {
		started := &schedule.Started[done.index]
		// A waiting document's run is the owning role's document being landed, not
		// development work: what became of it says nothing about the backlog or
		// the machine, so it is recorded and priced and counts toward no storm and
		// no item's exclusion. A start that failed is left for continuationRetry; one
		// that lost the slot to another run is tried at the next pull.
		if done.document || done.outsideFile {
			delete(myDocuments, started.WorkItemID)
			if done.outsideFile {
				myOutsideFile = ""
			}
			started.record(done)
			if cancel, live := hosted[done.index]; live {
				cancel(nil)
				delete(hosted, done.index)
			}
			if started.Failure != "" {
				refusedDocuments[started.WorkItemID] = refusedDocument{at: s.now(), why: started.Failure}
			} else {
				delete(refusedDocuments, started.WorkItemID)
			}
			if cost, problem := priceRun(spend, started.Outcome); problem != "" {
				schedule.SpendProblem = problem
			} else {
				schedule.SpentUSD += cost
			}
			return
		}
		if runID, continuation := continuing[done.index]; continuation {
			from := continuedFrom[done.index]
			delete(continuing, done.index)
			delete(continuedFrom, done.index)
			record := *started
			record.record(done)
			// One that lost its slot, or was turned away by a checkout that was not
			// ready, is attempted again at the next pull, ahead of new work, rather
			// than paced (lostTheSlot, refusedForUnreadyCheckout). So is one that
			// went on and pushed again, and is now waiting for GitHub's checks on
			// that push (pausedOnANewPush): it is taken up at the first pull after
			// GitHub decides them.
			if why, refused := continuationRefused(done, record); refused && !lostTheSlot(done) && !refusedForUnreadyCheckout(done) && !pausedOnANewPush(done, from) {
				refusedContinuations[runID] = refusedContinuation{at: s.now(), why: why}
			} else {
				delete(refusedContinuations, runID)
			}
		}
		// A carry-out of the development manager's decision accounts for itself
		// before anything else is decided about it, because whether it is a run at
		// all is what it answers. One that fired is a run like any other from here
		// on; one a gate stopped started nothing, so it is neither priced, nor
		// counted toward the failure storm, nor reported as a run that failed.
		if carried := done.carriedOut; carried != nil {
			if !carried.Carried && carried.Waiting {
				waitingOn[carried.WorkItemID] = carried.Gate
			} else {
				delete(waitingOn, carried.WorkItemID)
			}
			if !s.settleCarryOut(&schedule, started, *carried) {
				if started.Probe {
					s.settleRefusedRecovery(&schedule, brake, cooldown, *started)
				}
				return
			}
		}
		started.record(done)
		refusal, byTheMachine := "", false
		if started.Declined == "" {
			refusal, byTheMachine = refusedByTheMachine(ctx, environment, done)
		}
		if byTheMachine {
			started.environmental = true
			refused, schedule.Blocked = refusal, refusal
		}
		if held, holds := machineChecksHeldBy(started.Outcome, tried[started.WorkItemID].title, s.now()); holds {
			checksHeld = s.attachChecksFollowUp(&schedule, held)
		} else {
			checksHeld = checksHeld.settled(done.index, started.Outcome)
		}
		// The run's own context is released with it, whether or not the drain
		// bound cancelled it first.
		if cancel, live := hosted[done.index]; live {
			cancel(nil)
			delete(hosted, done.index)
		}
		// What became of the start is written into the exclusion it made, before
		// anything else is decided about it. A start this session made is the only
		// thing keeping the item out of the pulls that follow, so an exclusion that
		// could not say why is the whole of what a reader gets.
		excluded, held := tried[started.WorkItemID]
		if held {
			excluded.reason = excludedBecause(*started)
			// A run the provider's usage window stopped holds its item until the
			// window resets and no longer. That is a wait with an end rather than a
			// memory of having tried: the session's own exclusion ends the moment
			// the reset passes, and what holds the item after that is the stopped run
			// the development manager decides about.
			excluded.until = time.Time{}
			if resetsAt, windowed := usageWindowReset(started.Outcome); windowed {
				excluded.until = resetsAt
			}
		}
		// And the one ending that leaves no record anywhere else. A dispatch that
		// failed before a run was reserved wrote nothing to the run store, so every
		// surface downstream of that store reads it as though the item was never
		// tried — which is what it looked like on 2026-09-13, four hours into a
		// capacity window, over a queue of seventy-four.
		// A dispatch the provider turned away — nobody logged in, nobody able to
		// reach it — is the one ending that leaves everything as it was. Nothing is
		// docketed, because the item has no stoppage; nothing is excluded, because
		// the item is exactly as startable as it was and is started when the
		// provider answers; and nothing is counted toward the brake below, because
		// the brake's remedy lifts nothing here. What is recorded is the wait, so
		// the next pull reads it before dispatching into the same refusal.
		if started.Declined != "" || byTheMachine {
			// No work was attempted. Keep only the backoff, with no item fingerprint
			// and no docket entry, so the next poll can retry the same work.
			reason := excluded.reason
			if byTheMachine {
				reason = refusedOutsideTheWork(*started)
			}
			excluded = attempt{title: excluded.title, reason: reason, retryAtPoll: true, refusedAt: s.now()}
		} else if unstartedAttempt(*started) && started.providerAway() {
			schedule.ProviderAway++
			delete(tried, started.WorkItemID)
			held = false
		} else if unstartedAttempt(*started) && started.Readopted == "" {
			// A re-adoption the pipeline never took is not a dispatch that never
			// became a run: the run exists, its record says so, and the next pull
			// tries it again.
			recorded, problem := recordAttempt(docket, *started, excluded, s.Watching)
			excluded.reason = recorded
			if problem != "" && schedule.AttemptProblem == "" {
				schedule.AttemptProblem = problem
			}
		}
		if held {
			tried[started.WorkItemID] = excluded
		}
		// What the provider said, taken from the run that was told it. A later
		// refusal replaces an earlier one rather than being merged with it: the
		// deadline a run was just given is the provider's current answer, and an
		// older one is a window that has already been superseded.
		if met := windowFrom(started.Outcome); met.waiting {
			window = met
		}
		switch {
		case started.Declined != "":
			// The work went to another process, which is two schedulers doing
			// exactly what they should. It says nothing about the machine and
			// nothing about the item, so it neither counts nor clears.
		case started.providerAway():
			// The provider turned the dispatch away. It says nothing about the
			// item and nothing about the machine that a run could fix, so it
			// neither counts nor clears: three of these in a row on 2026-09-17 are
			// what tripped the brake over a login.
		case started.environmental:
			// The environment stopped the run — a dirty checkout, a transport that
			// did not answer, a sandbox that would not spawn, a target branch the
			// harness will not catch up onto the remote's — which is a verdict on
			// nothing. It neither counts nor clears, for the reason the provider
			// turning a dispatch away does not: two of the three stops that tripped
			// the brake on 2026-09-19 were of this class, all three on 2026-09-21
			// were the one diverged target, and a brake tripped on them summons a
			// decision about a change nobody judged.
		case started.stoppedOutsideTheWork():
			// The run's record names a stop cause outside the work — a move to a
			// new build, a login the provider refused, the forge's retries
			// running out — or a stop the operator or the development manager
			// asked for. It is a verdict on nothing for the reason the
			// environment's stops are, and neither counts nor clears.
		case started.itemStatusRefused:
			// A run that holds its item was not continued because of the status the
			// item reads in the tracker. Nothing about the change was judged and
			// nothing was attempted, so it neither counts nor clears.
		case started.Readopted != "" && unstartedAttempt(*started):
			// A re-adoption that never reached the run says nothing about the
			// machine either, and is tried again at the next pull.
		case started.Outcome.Paused:
			// A paused run is owed a continuation rather than having failed, and
			// that holds whether or not the note saying so reached its item.
		case started.blockedRun():
			blockedInARow++
			if blockedInARow > schedule.BlockedInARow {
				schedule.BlockedInARow = blockedInARow
			}
			storm = append(storm, started.blockedEntry())
		default:
			blockedInARow = 0
			storm = nil
		}
		if class := started.unrecognisedStop(); class != "" && s.Log != nil {
			fmt.Fprintf(s.Log, "%s: run%s stopped for a reason this build does not recognise (%q), so it counts towards the hold on new work as a stop about the work would\n",
				started.WorkItemID, namedRun(started.Outcome.RunID), class)
		}
		if cost, problem := priceRun(spend, started.Outcome); problem != "" {
			schedule.SpendProblem = problem
		} else {
			schedule.SpentUSD += cost
		}
		// What became of the probe decides the hold, and it is decided here
		// because here is where the probe's ending is in hand: a landing releases
		// the hold, a blocking keeps it and puts the question to the development
		// manager again, and anything else leaves the cooldown to decide.
		if started.Probe {
			s.settleProbe(ctx, &schedule, firings, brake, summons, cooldown, cycleBound, *started)
		}
	}

	// finish takes one run of this session's off the books once it has ended.
	// Every wait that can collect a run collects it through here, so none of them
	// can take a run back differently from the others.
	finish := func(done completed) {
		returning.Add(-1)
		running--
		s.ended()
		forgetStart(mine, schedule.Started[done.index].WorkItemID, done.index)
		handedBack.forget(done.index)
		settle(done)
		// Only a start that became a run held a slot anybody could see; one that
		// was declined before it reserved anything frees nothing worth naming.
		if started := schedule.Started[done.index]; started.Outcome.RunID != "" {
			ended = append(ended, freedSlot{runID: started.Outcome.RunID, workItemID: started.WorkItemID, ours: true})
		}
	}

	// collectReturned takes every run that has handed back off the session's own
	// count, all of them at once and without waiting for any still going. The
	// waits below collect one ending each and are reached only by a look that
	// filled no slot, so a session whose every look fills one collects here or
	// nowhere. Until a run is collected its item is on mine, and a run on mine
	// whose checks have passed on GitHub is not offered a slot
	// (continuationCandidates), so fresh work would go ahead of it. A run that is
	// collected and whose checks are still going stays paused on its record. An
	// ending counted as returning is one its goroutine is about to send, so each
	// receive returns at once.
	collectReturned := func() {
		for returning.Load() > 0 {
			finish(<-completions)
		}
	}

	// poll is the interval the last pull read, held outside the loop because
	// collect below wakes on it before a pull is opened.
	var poll time.Duration
	// collect takes one finished run, or one poll interval passing with none
	// finished. It reports false when the context ended first, which stops the
	// pulling; the runs still in flight are waited out below either way.
	//
	// The interval is why a session hosting a run is not a session doing nothing
	// else. Until 2026-09-19 this waited on the run alone, so a session whose
	// seats were full, or whose queue had nothing more to start beside the run
	// it hosted, fired no recurring task and noticed no deploy until that run
	// ended — which for a race suite under load was two hours. Waking once a
	// poll costs what an idle poll costs, and it is what lets the loop's top
	// look at the deploy and the cadences again.
	collect := func(wake time.Duration) bool {
		var woken <-chan time.Time
		if wake > 0 {
			timer := time.NewTimer(wake)
			defer timer.Stop()
			woken = timer.C
		}
		select {
		case done := <-completions:
			finish(done)
			return true
		case <-woken:
			pollPassed()
			return ctx.Err() == nil
		case <-drain.due:
			// The drain bound ran out while the session was waiting on a run. The
			// wait is over: the loop applies the bound at its top, and a session
			// that went on waiting here would be the unbounded drain this closes.
			drain.reached()
			return true
		case <-ctx.Done():
			return false
		}
	}

	// recheckSoon marks a drain bound applied with a hosted run still before its
	// claim, which the next look at the top of the loop stops. The wait below
	// comes back sooner than a poll while it is set.
	recheckSoon := false
	// wake is how long a wait on a hosted run lasts before the loop looks again.
	wake := func() time.Duration {
		if recheckSoon {
			return min(poll, drainRecheck)
		}
		return poll
	}

	// collectUntilDue is collect bounded by the recurring schedule as well as by
	// the poll: it takes one finished run, or returns when the next recurring
	// task falls due or the poll interval passes, whichever comes first, so the
	// pass goes back round to fire it. A run is not a bound on a cadence. On
	// 2026-09-13 this session's wait was on the run alone, one run of its own
	// took twenty hours, and the development manager's hourly task fired nothing
	// in any of them — the session was live throughout and the cadence resumed
	// seven seconds after the run ended.
	//
	// A pull whose schedule cannot say when it is next due is waited on exactly
	// as collect waits.
	collectUntilDue := func(pull Pull) bool {
		due, bounded := s.nextFiring(ctx, pull)
		if !bounded {
			return collect(wake())
		}
		var woken <-chan time.Time
		if w := wake(); w > 0 {
			timer := time.NewTimer(w)
			defer timer.Stop()
			woken = timer.C
		}
		waiting, stopWaiting := context.WithCancel(ctx)
		defer stopWaiting()
		interval := make(chan bool, 1)
		go func() {
			interval <- s.sleep(waiting, due)
		}()
		// The wait is stopped and then waited for whichever way it ends early, so
		// nothing this pass started is still sleeping once it has moved on. What it
		// answers then is not read: it was stopped here, and a stop this pass made
		// is not the operator's.
		stop := func() {
			stopWaiting()
			<-interval
		}
		select {
		case done := <-completions:
			stop()
			finish(done)
			return true
		case <-woken:
			stop()
			pollPassed()
			return ctx.Err() == nil
		case <-drain.due:
			// The drain bound ran out while the session was waiting on a run; see
			// collect.
			stop()
			drain.reached()
			return true
		case slept := <-interval:
			if slept {
				pollPassed()
			}
			return slept && ctx.Err() == nil
		case <-ctx.Done():
			return false
		}
	}

	// wait is what a watch does instead of concluding the queue is empty: it
	// collects a run of its own if one is still going, because a run finishing
	// changes the answer sooner than any interval would, and otherwise sleeps out
	// the interval this pull read. It reports false when the context ended, which
	// is the operator stopping the session.
	wait := func(pull Pull, state runstate.WatchState, said account) bool {
		session.emptySlots(pullSlots.orElse(state, said.reason, false))
		session.enter(state, said)
		if running > 0 {
			return collectUntilDue(pull)
		}
		schedule.Polls++
		if !s.sleep(ctx, pull.Poll) {
			return false
		}
		pollPassed()
		return true
	}

	// awaitRunOrPoll waits for whichever comes first of a run of this session
	// ending and the poll interval this pull read, and reports false when the
	// context ended. It is what a watch waits on whenever something other than its
	// own runs can change the answer: a slot it could not fill, or a slot another
	// process holds, which that process's run ending frees without this session
	// hearing of it until it reads the runs in flight again.
	awaitRunOrPoll := func(pull Pull) bool {
		select {
		case done := <-completions:
			finish(done)
			return true
		case <-s.interval(pull.Poll):
			pollPassed()
			schedule.Polls++
			return true
		case <-ctx.Done():
			return false
		}
	}

	// refill is the wait of a watching session with a developer slot free that
	// this poll could not fill. With no run of its own going it is wait. With one
	// going it is whichever comes first of that run ending and the poll interval
	// this pull read: a run ending still wakes the pass at once, because it frees
	// a slot and may close what something else was waiting on, and the interval
	// wakes it whether or not anything has ended. It reports false when the
	// context ended, which is the operator stopping the session.
	//
	// wait above collects a completion and nothing else whenever a run of this
	// session is going, and that is the wait that idled two of three slots for
	// over an hour on 2026-09-26: two runs ended early, the pulls they woke found
	// nothing they could start just then, and the session went back to waiting on
	// the third run's completion while the queue behind it stood ready. Nothing
	// about a slot that is free waits on a run that is not in it, so a free slot
	// is refilled at the next poll, whatever else is still in flight. A session
	// whose slots are all taken by its own runs still waits on a completion,
	// because a run ending is then the only thing that can change the answer; one
	// whose slots are all taken with another process holding any of them waits on
	// the interval as well, for the same reason a free slot does.
	refill := func(pull Pull, said account) bool {
		if running == 0 {
			return wait(pull, runstate.WatchIdle, said)
		}
		session.emptySlots(pullSlots.orElse(runstate.WatchIdle, said.reason, false))
		session.enter(runstate.WatchIdle, said)
		return awaitRunOrPoll(pull)
	}

	// awaitProvider waits out one interval of the provider answering nobody. It
	// differs from wait in one way: a run of this session ending mid-wait is
	// collected and the interval is waited out regardless, rather than the run
	// ending being what wakes the pass. The runs in flight are each waiting on
	// the same provider, on their own probes, and a login renewed while they wait
	// has to be noticed at the next interval rather than when the last of them
	// finishes.
	awaitProvider := func(pull Pull, said account) bool {
		session.emptySlots(pullSlots.orElse(runstate.WatchIdle, said.reason, true))
		session.enter(runstate.WatchIdle, said)
		schedule.Polls++
		if running == 0 {
			return s.sleep(ctx, pull.Poll)
		}
		interval := make(chan struct{})
		go func() {
			defer close(interval)
			s.sleep(ctx, pull.Poll)
		}()
		for {
			select {
			case done := <-completions:
				finish(done)
			case <-drain.due:
				// The drain bound ran out while the provider was away. The runs in
				// flight are each asleep on the same provider, and the bound stops
				// them exactly as it stops a run at its checks.
				drain.reached()
				return ctx.Err() == nil
			case <-interval:
				return ctx.Err() == nil
			case <-ctx.Done():
				return false
			}
		}
	}

	var failure error
	// unreadable takes a reading of the harness that failed and says whether the
	// pass carries on. It sets what stopped the pass, and the failure it stopped
	// with, wherever it does not — so a caller handed false has only to break.
	//
	// A drain stops on the first one, exactly as it always has: it is a command
	// somebody is waiting on the return of, and one that slept through a store
	// outage would be one that hung. A watch waits and reads again, and stops only
	// once the readings have gone on failing past the window. See the retry
	// constants for what that is worth and what it cost to find out.
	unreadable := func(err error) bool {
		if !s.Watching {
			schedule.Stopped = ScheduleUnreadable
			schedule.ReadFailure = err.Error()
			failure = err
			return false
		}
		retries.failed = true
		now := s.now()
		if retries.since.IsZero() {
			retries.since = now
			retries.delay = firstReadRetryDelay
		}
		retries.attempts++
		cadence.hold(recurringHold{why: fmt.Sprintf("the watch session could not read the harness and was reading it again rather than firing anything: %v", err), at: now})
		if tried := now.Sub(retries.since); tried >= readRetryWindow {
			schedule.Stopped = ScheduleUnreadable
			schedule.ReadFailure = fmt.Sprintf(
				"the harness went on being unreadable for %s across %d reading(s), which is longer than a store somebody else is writing to takes to come back, so the session stopped rather than polling something it cannot read: %v",
				tried.Round(time.Second), retries.attempts, err)
			failure = errors.New(schedule.ReadFailure)
			return false
		}
		schedule.ReadsRetried++
		schedule.ReadProblem = fmt.Sprintf(
			"reading %d, failing for %s, read again in %s: %v",
			retries.attempts, now.Sub(retries.since).Round(time.Second), retries.delay, err)
		// What the session says about itself leaves the changing numbers of the
		// outage out — which attempt this is, how long it has been failing — so an
		// outage is one line in the log rather than one per attempt. What they are
		// is on the schedule, which is where a reader afterwards looks.
		//
		// The runs it already has going are not one of those numbers. They are the
		// difference between a line that has stopped and a line that is working
		// while one reading fails, and they are named for the same reason the idle
		// account below names them.
		outage := fmt.Sprintf(
			"the harness could not be read and is being read again for up to %s before the session gives up on it: %v",
			readRetryWindow, err)
		if running > 0 {
			outage = fmt.Sprintf("%s in flight; %s", plural(running, "run", "runs"), outage)
		}
		session.enter(runstate.WatchIdle, account{reason: outage, running: running, unreadable: true})
		if !s.sleep(ctx, retries.delay) {
			schedule.Stopped = ScheduleCancelled
			return false
		}
		retries.delay = min(retries.delay*2, longestReadRetryDelay)
		return true
	}

	// beginMove is the move onto a newly installed build beginning: the drain
	// starts from at, which is now at the top of the loop and the moment the
	// session's timer found the move due where that was earlier.
	beginMove := func(at time.Time) {
		drain.begin(at)
		landings.moving(drain.limit, s.SessionID)
		// A pass going round on its own stops at its next turn, so the
		// restart is not held for a queue waiting on the forge.
		queuePasses.settle()
		// No queue starts a new candidate check from here, so the move's wait
		// for the checks already running always ends; those run to their own
		// end or limit and are never cut off (queueCheckStages).
		queuePasses.checks.moveDue()
		// A recurring pass ends once the turn it is in has given its account,
		// rather than taking more turns until the bound stops it part-way.
		passesMove.begin()
		schedule.Drain = &ScheduleDrain{Since: drain.since, Bound: drain.limit}
		session.draining(drain.record(running))
		session.note(drain.found(running), running)
	}
	noticeMove = func() bool {
		if drain.active {
			return false
		}
		at, due := moves.due()
		if !due {
			return false
		}
		beginMove(at)
		// The pull that finds the move due starts nothing more, and the next
		// pull is the first made under the drain (redeployDrain.foundInPull).
		drain.foundInPull = true
		return true
	}
	session.enter(runstate.WatchWatching, account{reason: s.opening()})
	// pulledAt is when the previous pull began, handed to the stall reading.
	var pulledAt time.Time
pulling:
	for {
		pullSlots, whyPassed = newSlotAccount(), map[string]string{}
		keptThisPull = map[string]bool{}
		drain.foundInPull = false
		// A pull that read everything it needed clears the failures behind it. What
		// the window measures is a store that has gone on being unreadable, rather
		// than a count of the contended readings one session met over a long life.
		if !retries.failed {
			retries = readRetries{}
		}
		retries.failed = false
		// The runs that have handed back are taken in first, so what this look
		// reads of the session's own runs, its spend, and its slots is as it stands.
		collectReturned()
		// Firings whose turns ended since the last pull are taken into the schedule
		// here, before anything reads what the session has spent or whether it
		// still hosts anything.
		s.collectFirings(&schedule, firings, &cadence, false)
		s.collectQueuePasses(&schedule, queuePasses, false)
		collectIntakeRuns(&schedule, intakeRuns, false)
		collectDocumentOffers(&schedule, offers, false)
		if s.Limit > 0 && schedule.Chosen() >= s.Limit {
			schedule.Stopped = ScheduleLimitReached
			break
		}
		if s.Budget > 0 && schedule.SpentUSD >= s.Budget {
			schedule.Stopped = ScheduleBudgetSpent
			break
		}
		// A bounded session that has lost the ability to measure itself stops
		// here rather than at the end. Carrying on would be spending against a
		// number nothing is comparing anything to, and the operator would find
		// out in the morning — from a field on a schedule this session does not
		// return until it is over.
		if s.Budget > 0 && schedule.SpendProblem != "" {
			schedule.Stopped = ScheduleSpendUnreadable
			break
		}
		if ctx.Err() != nil {
			schedule.Stopped = ScheduleCancelled
			break
		}
		// Whether a build has been deployed over this one, asked before anything
		// is chosen and before the configuration is even read. It is asked here
		// rather than after a run settles because those are the same moment seen
		// from either side — this is the top of the loop a settled run returns to,
		// and it is the last point before the next item is claimed. It is asked
		// before the stall reading below, so a wind-down that begins here is on
		// the watch log when that reading is taken: the timer that finds a move
		// due is what wakes a quiet loop, and a reading taken first counted the
		// wait the move was about to explain as ready work left waiting.
		if !drain.active && s.Watching && s.Deployment != nil {
			replaced, err := s.Deployment.Replaced()
			switch {
			case err != nil:
				if schedule.RedeployProblem == "" {
					schedule.RedeployProblem = fmt.Sprintf("whether a build has been deployed over this session could not be read, so it goes on running what it was started with: %v", err)
				}
			case replaced:
				// A move is due as soon as a newer build is installed, with no least
				// time between moves, so every part moves onto a new build together
				// (docs/designs/management-and-supervision.md, yoyodyne-ifd.428.225).
				// Take re-executes the file as it stands when the session restarts,
				// so builds that land while it winds down are never moved onto one
				// by one: it moves onto the newest.
				at := s.now()
				if found, due := moves.due(); due && found.Before(at) {
					at = found
				}
				beginMove(at)
			}
		}
		// Whether anything is happening at all, asked before anything is chosen
		// and answered from records rather than from this pass's own account of
		// itself. A session that has stopped choosing would report nothing about
		// that however carefully this loop described itself, which is the whole
		// reason the reading is of the durable records instead.
		if s.Watchdog != nil {
			s.Watchdog(ctx, pulledAt)
		}
		pulledAt = s.now()
		if s.PullBegan != nil {
			s.PullBegan(pulledAt)
		}
		if drain.active {
			// A start nobody is working is not waited on, before the bound or after
			// it (stopUnworked); its goroutine comes back at the next collect.
			if unworked := s.stopUnworked(&schedule, &drain, hosted, landings, mine, runs); len(unworked) > 0 {
				session.note(unworkedSays(unworked), running)
			}
			// The restart is made the moment the session hosts nothing: the window
			// an external restart could never find is one this makes rather than
			// waits for, and nothing is pulled into it first. A firing still taking
			// its turns is hosted too — a restart under it would cut its pass off
			// part-way — so it is waited out, and past the bound it is stopped, which
			// records it as stopped for the restart and makes it due again, so the
			// next session tries it again (Trigger.run).
			if running == 0 && firings.idle() && queuePasses.idle() && offers.idle() {
				schedule.Stopped = ScheduleRedeployed
				break
			}
			// Past the bound a firing starts no new document landing run, and one
			// that has a document landing going is not stopped until it ends: a
			// document landing is never cut off part-way for a restart.
			if drain.expired(s.now()) {
				publications.close()
			}
			if running == 0 && drain.expired(s.now()) && publications.active() == 0 {
				drain.paused(s.now(), runstate.DrainHoldPassNotStarted)
				stopPassesForRestart(&schedule, firings, RedeployDrain{At: s.now(), Bound: drain.limit, Since: drain.since, SessionID: s.SessionID})
				// A merge queue pass in its candidate's checks is let finish them
				// rather than having every check in the stage run again on the new
				// build; every other pass is stopped (queueCheckStages).
				queuePasses.stopForRestart(s.now())
			}
			// Past the bound the session hosts nothing more. The runs still going
			// are stopped where they are — each at a phase the session that comes
			// back can continue from — and preserved. A run at its promotion is one
			// exception: it holds the target branch's lease, and stopping it
			// would leave a promotion only the repository could say the outcome of,
			// so it is waited out. A run with a check running is another: it
			// finishes that check, up to the check's own limit, and is stopped
			// before its next one, so no check is started over for the new build.
			// A document landing run is the third, waited for at any step. A stage
			// that has just ended gets a brief grace to record its verdict — see
			// stopHosted. Every such wait is the session's ordinary loop,
			// not a silence: the pull below is still opened, and its recurring
			// tasks fire on their cadence while the restart waits on a promotion,
			// a document landing or a merge queue check, which nothing started
			// then can make longer (passesHeld); only new starts are declined. A
			// forge outage can hold a promotion for hours, and a session that
			// stopped everything to wait on it would be the 07:35Z silence again
			// with a different run at the bottom of it.
			if drain.expired(s.now()) {
				// Marked as reached before it is said, so the lines that say it
				// carry the mark `yoyo status` names the restart from — whichever
				// of the timer and the clock found the bound out.
				drain.reached()
				// The merge queues' running checks are read first, because a run is
				// left working rather than stopped while the restart waits on one
				// (stopHosted).
				queueWaits = queuePasses.checkWaits(s.now())
				// A run still before its claim has no phase to read and nothing yet
				// to preserve, so it is left to reach one and stopped at the next
				// look rather than cancelled into a dispatch that never became a
				// run — and the look comes sooner than a poll. The look comes
				// before the line is said, so it names the runs stopped for the
				// restart.
				recheckSoon = s.stopHosted(&schedule, &drain, hosted, landings, mine, runs, publications.active(), len(queueWaits) > 0) > 0
				drain.publishing += publications.active()
				drain.unstoppable = drain.promoting + drain.publishing
				drain.checkWaits = append(drain.checkWaits, queueWaits...)
				for _, wait := range queueWaits {
					if !slices.Contains(schedule.Drain.QueueChecksWaited, wait.Queue) {
						schedule.Drain.QueueChecksWaited = append(schedule.Drain.QueueChecksWaited, wait.Queue)
					}
				}
				reached := drain.record(running)
				session.draining(reached)
				// Said once, as it happens, in whatever state the session is in:
				// the runs it stops go on holding their seats in flight, so no
				// pull that follows need write a line of its own, and `yoyo status`
				// would otherwise go on reading a drain inside its bound.
				//
				// A wait on a promotion, a running check, or a document landing is
				// said again at intervals, and when what it waits on changes, so a
				// reader can tell a session waiting out a long promotion or check
				// from one that died while it waited, and is told which run's check
				// it is waiting on now; see promotionResayEvery.
				waitingOn := drain.waitingOn()
				resay := drain.waitingOnAny() &&
					(waitingOn != waitingSaid || !s.now().Before(boundSaidAt.Add(promotionResayEvery)))
				if !boundSaid || resay {
					boundSaid, boundSaidAt, waitingSaid = true, s.now(), waitingOn
					session.note("the watch session is "+reached.Says(), running)
				}
			}
			// Past the bound, a run the session has stopped is not one it hosts:
			// its process is gone and what is left is a record, so the restart
			// follows in this same step once nothing it hosts is still live. It is
			// not left to a later look. On 2026-10-05 three runs stopped at the
			// bound had ended within a second, but this loop went straight on into
			// two recurring passes before it read their endings, and the session
			// went on pulling nothing for forty minutes until it was restarted by
			// hand. The stopped runs are collected below, after the loop.
			if drain.boundReached && liveHosted(mine, hosted) == 0 && publications.active() == 0 && len(queueWaits) == 0 {
				schedule.Stopped = ScheduleRedeployed
				break
			}
		}
		pull, err := s.Open(ctx)
		if err != nil {
			if !unreadable(fmt.Errorf("open a pull: %w", err)) {
				break
			}
			continue
		}
		pull = pull.sharingListings()
		// A pull that was assembled and is not usable is a decision somebody made
		// about the configuration rather than a reading that failed, so it stops the
		// pass at once. Waiting out a window for a capacity of zero to become
		// something else is a session that hangs, not one that rides out contention.
		if err := pull.validate(pullNeeds{waits: s.Watching, bounded: s.Budget > 0}); err != nil {
			failure = fmt.Errorf("open a pull: %w", err)
			schedule.Stopped = ScheduleUnreadable
			break
		}
		spend = pull.Spend
		environment = pull.Environment
		docket = pull.Triage
		brake, summons, cooldown, cycleBound = pull.Brake, pull.Summons, pull.BrakeCooldown, pull.BrakeEscalationCycles
		runs = pull.Runs
		poll = pull.Poll
		pullPoll = pull.Poll
		// Before anything counts the slots, every run counting against them with
		// no live worker behind it lets its slot go. It is the first thing each
		// pull does, so it is also the first thing a scheduler does as it starts:
		// a worker that vanished with the scheduler before it is found at once
		// rather than at some later pull.
		if !indexRebuilt {
			indexRebuilt = s.rebuildRunIndex(&schedule, pull)
		}
		if !leftoversStopped {
			leftoversStopped = true
			s.stopLeftovers(ctx, pull)
		}
		s.releaseSlots(ctx, &schedule, pull)
		// The bound is read at every pull like everything else, so a session
		// draining under a bound somebody lengthens moves its deadline at the next
		// pull rather than at the next deploy.
		drain.arm(pull.RedeployDrainLimit, s.now())
		if drain.active {
			landings.moving(drain.limit, s.SessionID)
			schedule.Drain.Bound = drain.limit
			session.draining(drain.record(running))
		}
		// While the state is being moved to the new home, this pull starts
		// nothing at all: no run, re-run, recurring pass, merge queue pass,
		// delivery or wakeup (moving.go). It is read before everything below
		// that starts any of them. The runs this session already hosts carry on,
		// and the wait collects them as they end, which is what the move waits
		// for.
		moving, underway, err := movingUnderway(pull.Moving)
		movingHeld = err != nil || underway
		schedule.Moving = ""
		if movingHeld {
			// The claims on the shared remote are looked after on this pull too,
			// because it goes no further than here: the runs still finishing hold
			// claims another factory may take over once they lapse
			// (teamclaims.go). Renewing them starts no work.
			s.tendTeamClaims(ctx, &schedule, pull)
		}
		if err != nil {
			if !unreadable(err) {
				break
			}
			continue
		}
		if underway {
			said := moving.Says()
			// The hold is a quiet one, as the operator's pause is: a pass that
			// falls due while the state is being moved is recorded as missed for
			// the move, and reported to nobody as breakage.
			cadence.hold(recurringHold{why: said, at: s.now(), quiet: true})
			schedule.Blocked = said
			schedule.Moving = said
			pullSlots.say(pullSlots.ruleAccount(said))
			if !s.Watching {
				schedule.Stopped = ScheduleBlocked
				break
			}
			if !wait(pull, runstate.WatchBlocked, account{reason: said, running: running}) {
				schedule.Stopped = ScheduleCancelled
				break
			}
			continue
		}
		// The check runner's round, before any hold is read, so a hold whose
		// follow-up passed is released at the pull that found it (followups.go).
		s.followUpRound(ctx, &schedule, session, pull, &checksHeld, &diskHeld)
		// Stopped work reaches the development manager here, rather than by
		// somebody carrying it to her. It is done before the brake and before the
		// hold, because it chooses nothing and starts nothing: what it produces is
		// her judgment about work that has already stopped, which is exactly what a
		// held or braked queue is usually waiting on. What it delivers is bounded to
		// one stoppage per pass; see Escalator.
		// A delivery is a turn in the development manager's conversation, so it
		// waits while a firing of hers is taking turns there, and is made at the
		// first pull after that ends.
		if _, busy := firings.holding(roleConversationKey(domain.RoleDevelopmentManager)); !busy {
			s.escalate(ctx, &schedule, pull)
			s.summonWaiting(ctx, &schedule, firings, pull)
		}
		// The schedule is fired here for the same reasons: it chooses nothing and
		// starts no run, so neither the brake nor the hold below stops it. It is
		// placed after the escalation, which goes first because stopped work is a
		// specific thing that has already gone wrong and is waiting on a
		// judgment, where a recurring pass is the standing look that runs whether
		// or not anything happened.
		//
		// A task that went a whole interval unfired is recorded as missed first,
		// with what kept it, before the firing that resumes it; see missed.
		//
		// The two are not bounded alike. The escalation delivers at most one
		// stoppage per pass and takes its turn inside the pull. A schedule that
		// can fire beside the pull does: the firings due are claimed here, in the
		// order of how long each has waited, and their turns are taken in
		// goroutines of their own, one per conversation and at most
		// MaxConcurrentFirings at once, so no role's pass holds another role's
		// and none holds the pull — the queue below is read and started from
		// while they run. A schedule that cannot is fired in place, one firing
		// per pass, as it always was. A session draining to restart that hosts
		// no run starts no new firing, so the restart is not put off by one, and
		// one that hosts runs starts a firing only on the test developer work is
		// held to: not with the bound less than one poll away, nor past it unless
		// the restart is waiting on something it cannot stop (passesHeld). A pass
		// started then would only be cut off part-way and taken again.
		s.missed(ctx, &schedule, pull, &cadence)
		pullRecurring = nil
		if concurrent, beside := pull.Recurring.(ScheduleRecurringConcurrent); beside {
			pullRecurring = concurrent
			if !passesHeld() {
				fireBeside()
			}
		} else if !passesHeld() {
			cadence.hold(s.fire(session.passing(ctx), &schedule, pull))
		}
		// The merge queues are worked here for the reason the schedule is fired
		// here: a queue pass chooses no work and starts no run, so neither the
		// brake nor the intake hold below stops it — what it lands was approved
		// already. Each pass passes the operator's pause itself, at every stage
		// that would spend. A session draining to restart that hosts no run
		// starts no new pass.
		if pull.MergeQueues != nil && (!drain.active || running > 0) {
			// A session stopping its passes for a restart starts none, and a
			// queue with work and no pass going that it turns away is work held
			// back for the move like any other.
			if s.startQueuePasses(&schedule, pull.MergeQueues, queuePasses, pull.Moving) {
				drain.paused(s.now(), runstate.DrainHoldPassNotStarted)
			}
		}
		// The intake queries are run here for the same reason: a query run
		// chooses no work, starts no run and holds no developer slot, so neither
		// the brake nor the intake hold stops it; it reads the operator's pause
		// itself before it spends anything. A session draining to restart starts
		// none, and the session that comes back runs whatever fell due.
		if pull.IntakeQueries != nil && !drain.active {
			intakeRuns.mayStart = pull.MayStart
			s.startIntakeRuns(&schedule, pull.IntakeQueries, intakeRuns)
		}
		// And a role whose tracker block the harness refused is woken here, last of
		// the three. It is placed after the other two because it is the cheapest to
		// be late with: the refusal is already in that conversation's next turn
		// whenever one happens, so what a later pass costs it is an interval, where
		// a stoppage nobody delivers and a cadence nobody fires cost their whole
		// pass. Like the firings it takes its turn beside the pull, at most one at
		// a time and never in a conversation a turn of this session's holds; see
		// correct.
		s.correct(ctx, &schedule, pull, firings, !drain.active || running > 0)
		s.judgeEpicPieces(ctx, &schedule, pull, firings, !drain.active || running > 0)
		s.checkWholeEpics(ctx, &schedule, pull, firings, !drain.active || running > 0)
		// The claims the tracker holds are audited here, for the reason the three
		// above it run here: it chooses nothing and starts nothing, so none of what
		// follows is allowed to stop it happening. It is last of the four because it
		// spends no turn — it is a reading and, on the rare pass, a tracker write —
		// so nothing it does bears on how much waking the pass has done.
		//
		// Each of the four things below would, and each is a state the audit is most
		// needed in. A provider answering nobody is a wait this session sits in for
		// as long as a login takes to renew, and a run killed before the outage
		// began is exactly as dead through it — the runs that are waiting hold their
		// claims by their own pause, so the audit reads nothing wrong in them. A
		// held intake is often this session's own brake, which is placed exactly
		// when runs are failing one after another — the pass where a claim is most
		// likely to have just died is the pass a hold would have silenced. A full
		// machine is the state a dead claim produces: two slots held by runs nobody
		// is running, and no pull that stops at the capacity check ever gets as far
		// as the queue. And the queue read below is the last of them, which is why
		// the claimed items are read here and handed down to it rather than read
		// twice.
		//
		// It costs a waiting, held, or full session one tracker read a poll it did
		// not pay before, and buys the only thing that ever frees those slots. A
		// pull wired without an audit spends nothing at all: the reading is the
		// audit's, so that pull makes it where it always did, in the queue below.
		claimed, claimedRead, died := s.audit(ctx, &schedule, pull)
		// The claims this machine holds on the shared remote are kept here for the
		// same reason the audit is: a waiting, held, or full session still holds
		// runs whose claims lapse in two hours if nobody renews them
		// (teamclaims.go).
		s.tendTeamClaims(ctx, &schedule, pull)
		// The names ended runs' claims left on unfinished items are cleared once,
		// here beside the audit that gives dead claims back, so it is the harness
		// and never a person that does it.
		clearLeftoverAssignees(ctx, &schedule, pull)
		// The audit and the claims are tracker calls each, which can be slow.
		firingsBetween()
		// The runs this audit ended because the process carrying them died count
		// toward the hold on new work, and count once however many there are: a
		// machine restart ends every run it was carrying, and the first audit of
		// the session that comes back finds them all together. Counting each would
		// hold new work over one restart; counting none would let a harness whose
		// process keeps dying never be held (stopped-runs-design, section 4, step 1).
		if len(died) > 0 {
			blockedInARow++
			if blockedInARow > schedule.BlockedInARow {
				schedule.BlockedInARow = blockedInARow
			}
			storm = append(storm, diedTogether(died))
		}
		// A provider answering nobody is read before the brake and before anything
		// is chosen. It is read here rather than folded into the hold below because
		// it is the opposite kind of stop: nothing a person placed and nothing
		// `yoyo release` lifts, and a session that dispatched into it would count
		// the refusals as blocked runs and place exactly that hold. While it stands
		// the session chooses nothing and says why, and it is the session that
		// finds the login renewed — which is what makes re-authentication resume
		// the line without anybody releasing anything.
		outage, away, resumed := s.providerAway(ctx, &schedule, pull)
		if resumed != "" {
			// The provider's program was found again: the session chooses work
			// again at once, and says so where the operator reads its state.
			s.release(&schedule, session, resumed)
		}
		// A missing program holds back only the work that would start on its
		// provider, as a launch-settings hold does: where some slot starts on
		// another provider, the pull carries on and that provider's slots are
		// passed over below. Only when every slot is on it does the session stop
		// choosing.
		var missingProvider domain.Backend
		if away && outage.Cause == domain.ProviderProgramMissing && outage.Provider != "" && !pull.everySlotOn(outage.Provider) {
			missingProvider, away = outage.Provider, false
		}
		if away {
			if !s.Watching {
				schedule.Stopped = ScheduleProviderAway
				break
			}
			cadence.provider(outage.Says())
			if !awaitProvider(pull, account{reason: outage.Says(), running: running}) {
				schedule.Stopped = ScheduleCancelled
				break
			}
			continue
		}
		// A usage window the record says is closed over every model a developer's
		// turn could end on is read here, for the reason the outage above is: it is
		// nothing a person placed and nothing `yoyo release` lifts, and a pull made
		// into it starts runs the provider refuses. It is read from the durable
		// record at every pull rather than remembered, which is what makes a
		// restarted session honour it from its first poll: on 2026-09-23 a session
		// restarted over and over inside a seven_day window pulled fresh items into
		// the same refusal each time, and one limit became twelve failed runs. It
		// lifts at the reset the provider named, with nothing to release.
		//
		// A window that closes some developer models and not others stops nothing
		// here: what it closes is read again per item below, so an item whose run
		// would ask for a closed model waits in its place in the order while work
		// on a model still served is pulled past it.
		recordedClosed, capacityWindows, standing := s.usageWindow(&schedule, pull)
		if standing {
			if !s.Watching {
				schedule.Stopped = ScheduleProviderWindow
				break
			}
			said := account{reason: windowReason(recordedClosed.window, recordedClosed.found), running: running, window: recordedClosed.window}
			cadence.provider(said.reason)
			if !awaitProvider(pull, said) {
				schedule.Stopped = ScheduleCancelled
				break
			}
			continue
		}
		// A target branch the harness will not catch up to the remote's is read
		// here, for the reason the two above are: nothing a person placed and
		// nothing `yoyo release` lifts, and every run a pull started into it would
		// spend a whole development and review before stopping on the same
		// divergence. The brake does not count those stops, so without this the line
		// went on paying for them one item at a time until somebody unwedged the
		// branch. It is read from the durable record the refusing run wrote, and it
		// lifts when the convergence sweep finds the branches converged — the next
		// pull after that chooses again, with nothing to release.
		if diverged, standing := s.divergedTarget(&schedule, pull); standing {
			if !s.Watching {
				schedule.Stopped = ScheduleDivergedTarget
				break
			}
			if !awaitProvider(pull, account{reason: divergedTargetReason(diverged), running: running}) {
				schedule.Stopped = ScheduleCancelled
				break
			}
			continue
		}
		// A developer's provider found not to put its launch settings in force is
		// read here, for the reason the divergence above is: nothing a person
		// placed and nothing `yoyo release` lifts, and every developer a pull
		// started into it would be refused on the same check. It lifts on a check
		// that finds the settings in force, which this reading lets one dispatch
		// make once the probe interval has passed, or on a new harness build.
		//
		// The hold is on one provider. Where some developer slot dispatches onto
		// another, the pull carries on and only the held provider's slots are
		// passed over below; it stops whole only when every slot is on it.
		heldProvider := missingProvider
		if held, standing := s.launchSettingsHeld(&schedule, pull); standing && !pull.everySlotOn(held.Provider) {
			heldProvider = held.Provider
		} else if standing {
			if !s.Watching {
				schedule.Stopped = ScheduleLaunchSettingsHeld
				break
			}
			if !awaitProvider(pull, account{reason: held.Says(), running: running}) {
				schedule.Stopped = ScheduleCancelled
				break
			}
			continue
		}
		// The brake is applied before the hold is read, so the reading that
		// follows is what stops the choosing whether the operator held intake or
		// this session did. Nothing else in the loop knows the difference, which
		// is the point: a brake that stopped the line by its own separate path
		// would be a second account of a rule that already has one.
		if s.Watching && blockedInARow > 0 && pull.BlockedRunsBeforeIntakeHold > 0 && blockedInARow >= pull.BlockedRunsBeforeIntakeHold {
			s.brake(ctx, &schedule, firings, pull, session, running, blockedInARow, storm)
			blockedInARow = 0
			storm = nil
		}
		// The intake hold is read before anything is chosen, because choosing is
		// the whole of what it holds. It is asked again on every pull rather than
		// once for the pass: the hold that matters is the one the operator places
		// while the scheduler is running, and a pass that answered from its first
		// reading would keep choosing work for as long as it lasted.
		//
		// It is read here, ahead of the carry-out below, and acted on after it. The
		// reading chooses nothing; what it is for at this point is telling the
		// carry-out whether a decision the hold already stopped once is worth
		// attempting again, which it is not while the hold still stands.
		hold, held, err := pull.Intake.Held()
		if err != nil {
			if !unreadable(fmt.Errorf("read whether intake is held: %w", err)) {
				break
			}
			continue
		}
		paused, err := pull.paused()
		if err != nil {
			if !unreadable(err) {
				break
			}
			continue
		}
		// What is in flight is read before the hold is acted on rather than after.
		// It chooses nothing — it is two counts taken from the durable records — and
		// reading it here is what lets the carry-out below be attempted whatever
		// the hold turns out to say.
		occupied, err := occupiedItems(pull.Runs)
		if err != nil {
			if !unreadable(err) {
				break
			}
			continue
		}
		// A run paused on work its item waits on holds no developer slot, so it is
		// taken out of what counts against the capacity here and kept only for the
		// race guard below: its change is still in its worktree, and work started
		// beside it that shares its files would conflict with it when it lands. So
		// is a run waiting at its merge step for GitHub to be reachable again
		// (runstate.ForgeWait), whose process is still behind it.
		//
		// A confirmed document's landing holds no developer slot either, and is
		// taken out first: it is counted against the document landings alone
		// (nextDocuments), and it waits on nothing.
		landing := documentLandings(occupied)
		waitingRuns := waitingOnDependencies(occupied)
		// The runs a session before this one stopped for its own redeploy are
		// picked up here, before anything new is chosen and before the intake hold
		// is acted on: each already holds a seat and a claim, so continuing it
		// chooses no work — a held intake lets what is running finish, and a
		// stopped run is running work put down for a moment — and it is exactly the
		// work the restart was made to preserve. Nothing is pulled into a seat a
		// re-adopted run holds, because the seat was never free.
		//
		// A draining session re-adopts nothing, and no session re-adopts a run it
		// stopped itself. The runs a draining session finds carrying a stop are the
		// ones it put down for the session that comes back, and picking one up
		// again would resume it only to stop it at the next look — once a poll for
		// as long as a promotion beside it is waited out, each round re-running the
		// run's checks and noting another redeploy stop on its item.
		//
		// A run the development manager asked through run.recover to have
		// continued is picked up here too, whichever session last held it: it is
		// a run in flight with nobody behind it, as a redeployed one is, and the
		// request is what says it may be continued (recoveryrequest.go). So is a
		// run parked on a tracker read that went unanswered: its process exited,
		// and the dispatch re-reads the tracker before it takes the run, so a store
		// that still does not answer leaves it parked to be tried at the next pull.
		if s.Watching && !drain.active {
			for id, state := range occupied {
				asked := recoveryContinuationDue(state)
				parked := pausedForTracker(state)
				if _, ours := mine[id]; ours || (state.RedeployStop == nil && !asked && !parked) {
					continue
				}
				// A run she asked about that waits on GitHub's checks is the
				// continuations' below, which wait for a slot it can take and say on
				// her request what it waits on (askedContinuationLeftToThePull).
				if asked && state.RedeployStop == nil && askedContinuationLeftToThePull(pull.Runs, state, s.now()) {
					continue
				}
				if !asked && state.RedeployStop != nil && s.SessionID != "" && state.RedeployStop.SessionID == s.SessionID {
					continue
				}
				selection := runstate.Selection{
					By:     runstate.SelectedByScheduler,
					Reason: readoptionReason(state),
				}
				// A run this session already tried and the pipeline never took is
				// tried again on the same entry. The record still carrying its stop
				// is what says the pipeline never took it: a resumed run clears the
				// stop as it is picked up.
				index, tried := readopted[state.RunID]
				if tried {
					schedule.Started[index] = Started{WorkItemID: id, Reason: selection.Reason, Readopted: state.RunID, Readoptions: schedule.Started[index].Readoptions + 1, tookUp: state.RunID}
				} else {
					index = len(schedule.Started)
					schedule.Started = append(schedule.Started, Started{WorkItemID: id, Reason: selection.Reason, Readopted: state.RunID, Readoptions: 1, tookUp: state.RunID})
					readopted[state.RunID] = index
				}
				remember(id, index)
				running++
				s.host(session.dispatching(ctx, id), pull, id, index, selection, hosted, landings, deliver)
			}
		}
		noteOwnRunsOnRecord(occupied, waitingRuns, mine, schedule.Started)
		returned := handedBack.snapshot()
		// takingUp is the continuations counted below under their run before
		// their dispatch has taken the slot back (continuationsNotInTheirSlot).
		takingUp := map[string]bool{}
		for id := range mine {
			// A run this session started and that has not reserved yet is in flight
			// with no identifier to name; one that has reserved is already here under
			// the identifier the store gave it.
			if id == myOutsideFile {
				continue
			}
			if myDocuments[id] {
				if _, recorded := landing[id]; !recorded {
					landing[id] = runstate.State{WorkItemID: id}
				}
				continue
			}
			// A run of this session's that holds no developer slot — one waiting at
			// its merge step for GitHub to be reachable again — is already among the
			// waiting runs and is not counted against the slots a second time.
			//
			// The exception is a continuation this session started of a paused run
			// whose dispatch has not yet taken a slot back: the run's record still
			// shows the pause it was continued from until the dispatch adopts it, but
			// the slot it is about to take is not free for anything else. It is
			// counted under its run, with the slot its pause recorded left off, since
			// takeUpSlot may move it. One that took its slot and has paused again
			// shows a new pause, and gives the slot back as any waiting run does.
			if waitingState, waiting := waitingRuns[id]; waiting {
				index := mine[id]
				if from, continued := continuedFrom[index]; continued && !returned[index] && stillPausedAsContinued(waitingState, from) {
					if _, recorded := occupied[id]; !recorded {
						counted := waitingState
						counted.Routing = nil
						occupied[id] = counted
						takingUp[id] = true
					}
				}
				continue
			}
			if _, recorded := occupied[id]; !recorded {
				occupied[id] = runstate.State{WorkItemID: id}
			}
		}
		// A run another process left recorded as in flight, whose worker has been
		// shown to be gone, is doing no work and is not counted against the slots
		// (runstate.Store.HoldsDeveloperSlotNow), the same way the reservation does
		// not count it. It stays in occupied, because its item still has a run
		// standing over it and one item is never given two.
		//
		// A start of this session's own that has waited past the time a dispatch
		// takes to reserve, the tracker keeping it waiting, is not counted against
		// the slots either, and stays in occupied for the same reason
		// (stalledStarts). Nor is a start of this session's own whose run is not
		// working in a slot any more — waiting on GitHub's checks, approved into
		// the merge queue, stopped with its change kept — while the session has
		// yet to collect it (idleStarts), and nor is a start of this session's own
		// whose own run the records say holds no slot, which the pull says it
		// counted wrong (ownStartsTheRecordsFree). uncounted is all of these, and
		// is what every count of the free slots below leaves out.
		gone := workersGone(pull.Runs, occupied, mine, s.now())
		uncounted := slotlessStarts(occupied, mine, schedule.Started)
		for id, why := range ownStartsTheRecordsFree(pull.Runs, withoutItems(occupied, uncounted), mine, schedule.Started, handedBack.snapshot(), runHistory(pull.Runs), s.now()) {
			uncounted[id] = true
			sayOwnSlotCountCorrected(s.Log, &schedule, &schedule.Started[mine[id]], id, why)
		}
		for id := range idleStarts(occupied, waitingRuns, mine, schedule.Started, handedBack.snapshot(), continuing, runHistory(pull.Runs)) {
			uncounted[id] = true
		}
		for id := range stalledStarts(withoutItems(occupied, uncounted), mine, schedule.Started, pull.Capacity, s.now()) {
			uncounted[id] = true
		}
		for id, why := range continuationsNotInTheirSlot(takingUp, mine, schedule.Started, s.now()) {
			uncounted[id] = true
			sayOwnSlotCountCorrected(s.Log, &schedule, &schedule.Started[mine[id]], id, why)
		}
		for id := range gone {
			uncounted[id] = true
		}
		// Last, every run still counted is checked against its own record, read
		// again now, so the count never holds a slot for a run whose record says
		// it holds none (runsTheRecordsFree).
		for id, why := range runsTheRecordsFree(pull.Runs, withoutItems(occupied, uncounted), mine, runHistory(pull.Runs), s.now()) {
			uncounted[id] = true
			sayRunCountCorrected(s.Log, &schedule, runsSaidFree, occupied[id].RunID, id, why)
		}
		free := pull.Capacity - (len(occupied) - len(uncounted))
		pullSlots.counted(free, slotNumbers(pull.slotsOf(withoutItems(occupied, uncounted), nil).Free()), withoutItems(occupied, uncounted), takingUp)
		// Below the hold level of free disk space, nothing new is started: no
		// developer run, no decided repair or continuation, no document run.
		// Runs already going carry on, and the merge queue, worked beside the
		// pull above, goes on landing (diskhold.go).
		if standing, diskHolds := s.diskHold(&schedule, session, pull, &diskHeld); diskHolds {
			said := standing.Says()
			schedule.Blocked = said
			if pullSlots.free > 0 {
				pullSlots.say(pullSlots.diskHoldAccount(said))
			}
			// Closing an item whose work has already landed starts nothing,
			// so the hold does not stop it, as no hold on new work does: the
			// queue is read for the landing sweep alone, and only the
			// operator's pause of everything the harness spends reads nothing.
			s.landWithoutChoosing(ctx, &schedule, pull, func() *pulled {
				if paused {
					return nil
				}
				read, err := pull.queue(ctx, claimed, claimedRead)
				if err != nil {
					return nil
				}
				return &read
			})
			if !s.Watching {
				schedule.Stopped = ScheduleBlocked
				break
			}
			if !wait(pull, runstate.WatchBlocked, account{reason: said, running: running}) {
				schedule.Stopped = ScheduleCancelled
				break
			}
			continue
		}
		// freed is the slots that came free since the last pull and whose runs had
		// held them, which the line a filling poll writes says; heldElsewhere is how
		// many slots another process's runs hold now, which decides what a session
		// at full capacity waits on below.
		var freed []freedSlot
		freed, ended, elsewhere = freedSince(elsewhere, ended, occupied, mine, schedule.Started)
		heldElsewhere := len(elsewhere)
		// freeAtPoll and filledByCarryOut are what the line a filling poll writes
		// says about the slots: how many this poll found free, and how many of them
		// a carried-out decision took before the queue was read.
		freeAtPoll, filledByCarryOut := max(free, 0), 0

		// Past the drain bound, a free slot is filled while a running check is
		// waited for (redeployDrain.declinesDeveloperStarts), but a slot still
		// held by a run stopped for this restart can only be continued by the
		// session the restart brings up. So where such a slot sits idle, the wait
		// is given up: the runs it was for are stopped part-way through their
		// check, and the restart follows at the next look (idleBesideCheckWaits).
		if drain.boundReached {
			if idle := s.idleBesideCheckWaits(&drain, occupied, gone, mine, hosted); idle > 0 {
				if runs := s.cutCheckWaits(&schedule, &drain, hosted, mine); len(runs) > 0 {
					session.draining(drain.record(running))
					session.note(cutCheckWaitsSays(idle, runs), running)
					continue
				}
			}
		}

		// A confirmed document waiting for a document landing to free is started
		// as soon as one has, whatever the developer slots hold: it is a short
		// reviewed run of a document a role has already written, counted against
		// the document landings alone, and what it unblocks is usually work
		// waiting behind it. It takes no developer slot, so the queue below is
		// chosen against the same free slots whether or not one starts. It is held
		// back by the same switches a continuation is, for the same reasons, and
		// the run reads them again itself.
		startedDocuments := 0
		noticeMove()
		// Before that, each conversation holding a document write that something
		// held back is offered, so a write nothing holds back any more is
		// confirmed and sent without its writer's next message. It is held back
		// by the switches a waiting document is, and a session draining to
		// restart offers nothing: the session that comes back does
		// (documentoffers.go).
		if _, declining := drain.declinesStarts(pull.Poll, s.now()); pull.Offers != nil && !paused && !held && !declining && !drain.active {
			s.startDocumentOffers(&schedule, pull.Offers, offers)
		}
		if _, declining := drain.declinesStarts(pull.Poll, s.now()); !paused && !held && !declining {
			documents, err := s.nextDocuments(pull, landing, mine, refusedDocuments, len(schedule.Started), passOver)
			if err != nil {
				schedule.DocumentProblem = err.Error()
			} else {
				schedule.DocumentProblem = ""
			}
			for _, wait := range documents {
				runID := wait.RunID()
				delete(deferred, runID)
				index := len(schedule.Started)
				schedule.Started = append(schedule.Started, Started{WorkItemID: runID, Reason: documentReason(wait)})
				landing[runID] = runstate.State{WorkItemID: runID}
				remember(runID, index)
				myDocuments[runID] = true
				running++
				startedDocuments++
				// Hosted like any run this session starts, so a drain bound that runs
				// out finds it; a document landing is waited for rather than stopped
				// (stopHosted).
				runCtx, cancel := hostedContext(session.dispatching(ctx, runID), index, landings)
				hosted[index] = cancel
				go func(document runstate.DocumentPublication) {
					outcome, err := pull.Documents.Publish(runCtx, document)
					deliver(completed{index: index, outcome: outcome, err: err, document: true})
				}(wait.Document)
			}
		}

		// A pinned outside file whose record on the target branch is due is
		// brought in by a run of the harness's own, one at a time and holding no
		// developer slot, under the same switches a document is
		// (outsidefilelanding.go). Its record is read here and fetched by the run;
		// one already in flight in another process, or left in flight by a
		// session that stopped, is what the run continues instead.
		if _, declining := drain.declinesStarts(pull.Poll, s.now()); pull.OutsideFiles != nil && !paused && !held && !declining &&
			myOutsideFile == "" && (s.Limit <= 0 || len(schedule.Started) < s.Limit) {
			next, due, err := pull.OutsideFiles.Next(ctx)
			if err != nil {
				schedule.OutsideFileProblem = err.Error()
			} else {
				schedule.OutsideFileProblem = ""
			}
			if due {
				id := next.WorkItemID()
				index := len(schedule.Started)
				schedule.Started = append(schedule.Started, Started{WorkItemID: id, Reason: outsideFileReason(next)})
				remember(id, index)
				myOutsideFile = id
				running++
				runCtx, cancel := hostedContext(session.dispatching(ctx, id), index, landings)
				hosted[index] = cancel
				go func(landing runstate.OutsideFileLanding) {
					outcome, err := pull.OutsideFiles.BringIn(runCtx, landing)
					deliver(completed{index: index, outcome: outcome, err: err, outsideFile: true})
				}(next)
			}
		}

		// A decision the development manager recorded is fired here, against the same
		// capacity the queue's own work is chosen against and before any of it at
		// its item's priority or below: a stoppage she has already judged is work
		// that was chosen once and stopped, and leaving it behind the queue would be
		// the harness preferring fresh work to work it has already spent a run on.
		// Ready work of a higher priority is the exception, below, except where the
		// decision builds on a change a run already wrote and kept.
		//
		// It takes a slot and is waited out exactly as a chosen item is. What it is
		// not is a queue entry: the item is blocked or claimed rather than pullable,
		// so nothing below would ever have reached it, and the started entry it
		// leaves is what accounts for the run.
		//
		// It is attempted before the hold and before the capacity check below are
		// acted on, and that placement is the whole of what keeps those two gates
		// from being silent. Both stop the pass here, so a carry-out placed after
		// either would never be reached while either was closed — and a decision
		// that cannot be carried out with nothing anywhere saying why is the one
		// outcome this mechanism exists to end. Nothing is chosen by attempting it:
		// the hold and the capacity are read again inside the action, which is where
		// they refuse and where the refusal is written onto the item as a finding the
		// development manager reads. So the harness claims nothing under a hold and
		// records why it did not, which is what the hold is for and what she was
		// missing.
		//
		// Once, though, per closing of the gate. A refusal by a gate shut for
		// everything at once is not paced in the record, because pacing it would leave
		// a lifted hold unnoticed for the whole delay — so the record offers the same
		// decision again on every pull the gate stands, and a pass that attempted
		// every offer would append a started entry and rewrite the item's record once
		// per poll interval for the length of a pause. What bounds that is the pass's
		// own memory of which gate stopped which decision, read against the switches
		// this pull can see: a decision the hold stopped is left alone while the hold
		// is up and attempted on the first pull it is down, which is the latency the
		// unpaced record exists to keep. See nextCarryOut.
		// A re-arm she decided about a publication — a merge nothing ever asked the
		// forge for, or one the forge dropped — is fired first, and in the pull's
		// own thread: it is one merge request rather than a run, so it takes no slot
		// and leaves nothing to wait out.
		s.carryOutNotes(ctx, &schedule, pull)
		// The harness's own acts on stops while the development manager is
		// unavailable, before the decisions are fired, so a continue it asks for
		// is offered to a free slot on this same pull.
		s.carryOutHarnessActs(ctx, &schedule, pull)
		s.carryOutClaimGiveBacks(ctx, &schedule, pull)
		s.carryOutRearms(ctx, &schedule, pull, held)
		//
		// A draining session that has stopped pulling into free seats does not
		// carry a decision out either: the run it would start is one the drain
		// stops at its next look, and the record offers the decision again to the
		// session that comes back.
		//
		// The capacity gate is shut only where the runs on record hold every slot
		// as well (recordedSlotsFull). The session's own count also holds a slot
		// for each start of its own that has not reserved one yet, and a
		// carry-out the tracker keeps waiting is such a start for as long as the
		// tracker takes; read alone, that count kept a decided re-run a full
		// harness once refused from ever being tried again while slots stood
		// empty, as every newer decision was tried and started ahead of it. The
		// re-run action and the reservation count from the records, so they are
		// what decides whether the attempt finds a slot.
		closed := closedGates{intake: held, pause: paused, capacity: capacityGateShut(free, pull.Runs, occupied, pull.Capacity, s.now())}
		// A decided recovery of the hold's own test run is kept for the hold's next
		// start rather than attempted beside the queue and refused by the hold
		// (testRunRecovery), where a watching session works the brake's hold.
		if held && hold.Braked() && pull.Brake != nil && s.Watching {
			closed.brake = hold.Brake
		}
		carrying := false
		// A session bounded by --limit is bounded here too: every decision fired is
		// a run started, and the bound is on runs started.
		remaining := 0
		if s.Limit > 0 {
			remaining = s.Limit - len(schedule.Started)
		}
		// A decision goes ahead of the queue only where nothing ready in the Lead
		// Product Manager's order outranks the item it is about. Until
		// yoyodyne-ifd.428.58 every decision took a free slot before the queue was
		// read, whatever the priority of its item, and on 2026-09-29 the slot a run
		// freed at 13:42 PDT went twenty-five seconds later to a re-run of the
		// concurrent tracker access item (yoyodyne-ifd.271) at priority 3 while
		// two priority-0 items stood ready. A decision outranked that way is held
		// for the walk below, which fires it into a slot at the point in the order
		// its item's priority puts it; a decision about an item at the same priority
		// as the best ready work still goes first, for the reason above.
		//
		// Knowing that takes the queue, so the queue is read here, once, and only
		// where a decision asks — the pull below reads it again otherwise. A read
		// that failed ranks nothing and the decision goes first as it always did,
		// because a decision held back on a queue nobody could read is held on no
		// reason at all. Under the hold or the pause nothing is held back either:
		// the queue is not pulled while they stand, so the attempt is what records
		// the gate's refusal on the item.
		//
		// A pull that found no slot free asks too. It attempts a decision only so
		// that the capacity gate's refusal is recorded, and the action reads the
		// runs again: one that ended since this pull read them leaves the gate a
		// slot to give, and an outranked decision attempted then took it ahead of
		// the work that outranks it.
		//
		// Work on a change a run already wrote and kept is the exception, by the
		// operator's standing rule recorded in the operating rules: the
		// longer a repair waits for a slot, the more the target moves under it and
		// the dearer the repair becomes. So a decision that builds on a kept change
		// (keptChange says which those are) is outranked by nothing: it takes a
		// freed slot ahead of fresh work of any priority, and ahead of a slot's
		// label preference, since the slots' walk of the order comes after it.
		// Among several, the Lead Product Manager's order decides (precedence), and
		// between them and paused runs due to be continued, priority and then the
		// longest wait (continuationsFirst, below).
		// What keeps one change from holding slots for ever is the per-item bound
		// on each kind of recovery, which every kind getting this precedence has
		// (see keptChange). A re-run whose earlier change is gone starts over from
		// the target, so it is fresh work and is ordered by priority like any other.
		var early *pulled
		earlyAsked := false
		readEarly := func() *pulled {
			if held || paused {
				return nil
			}
			if !earlyAsked {
				earlyAsked = true
				if read, err := pull.queue(ctx, claimed, claimedRead); err == nil {
					early = &read
				}
			}
			return early
		}
		// readForLanding is the queue the landing sweep reads on a pull that
		// chooses nothing. Closing an item whose work has already landed starts
		// nothing, so a hold on new work never stops it: under a held intake the
		// queue is read for the sweep alone, kept apart from early so nothing a
		// held pull ranks or chooses is read off it. Only the operator's pause of
		// everything the harness spends still reads nothing here.
		var landingRead *pulled
		landingAsked := false
		readForLanding := func() *pulled {
			if paused {
				return nil
			}
			if !held {
				return readEarly()
			}
			if !landingAsked {
				landingAsked = true
				if read, err := pull.queue(ctx, claimed, claimedRead); err == nil {
					landingRead = &read
				}
			}
			return landingRead
		}
		kept, stoppedRun := keptChange(ctx, pull, s.now)
		outranked := func(task CarryOutTask) (outrankedCarryOut, bool) {
			if task.Decision == DecisionContinueStall {
				return outrankedCarryOut{}, false
			}
			onKept := kept(task)
			read := readEarly()
			if read == nil {
				return outrankedCarryOut{task: task, kept: onKept}, false
			}
			ranked, outranks := outranking(task, *read, occupied)
			if onKept {
				ranked.kept = true
				return ranked, false
			}
			return ranked, outranks
		}
		// precedence puts decisions on kept changes ahead of the rest of the
		// docket, the highest priority first, so where the slots run out the ones
		// left waiting are the lower-priority ones. Among them, one whose item
		// carries the labels of a free slot that prefers them goes first, dedicated
		// or not: a freed slot takes written work on its own labels before written
		// work on any other (labelledForFreeSlot).
		//
		// The priority is the pull's own reading of the item where it has one, and
		// otherwise the priority the stopped run recorded when it claimed the item
		// (recordedPriority), exactly as a paused run falls back to its own record
		// in continuationCandidates. Without it, a pull whose reading of the queue
		// failed would know no priority for any written work, and the order would
		// fall to the longest wait alone, putting a lower-priority decision that
		// happened to be older ahead of a higher-priority paused run.
		precedence := func(task CarryOutTask) (bool, bool, int) {
			if !kept(task) {
				return false, false, 0
			}
			priority, labelled, known := math.MaxInt, false, false
			if read := readEarly(); read != nil {
				var item beads.WorkItem
				if item, known = read.items[task.WorkItemID]; known {
					priority = item.Priority
					labelled = labelledForFreeSlot(pull.slotsOf(occupied, read.items).Free(), item.Labels)
				}
			}
			if !known {
				if run, found := stoppedRun(task.RunID); found {
					if recorded, ok := recordedPriority(run); ok {
						priority = recorded
					}
				}
			}
			return true, labelled, priority
		}
		// The paused runs ready to be continued are read before any decision is
		// fired, because both are written work and one order decides between them:
		// work carrying a free slot's labels first, then the Lead Product Manager's
		// priority, then the longest wait (writtenWorkOrder). A decision on a kept change is passed over where the
		// free slots go to paused runs ahead of it in that order, and those runs
		// are continued below, once the decisions are fired; a decision that does
		// not build on a kept change is fresh work, and every paused run goes ahead
		// of it. Nothing is continued under the operator's pause or by a declining
		// drain, and while intake is held only a run continuedUnderHold names (see
		// the continuations below), so nothing else is read here then either. The item a run is about is read off the pull's
		// own reading of the queue, and only where a slot is free to be ordered.
		var continuationCandidates []pausedContinuation
		var continuationsRead error
		var continuationsFirst func(CarryOutTask) []string
		// drainDeclinesNow asks the drain whether a start made now would only be
		// stopped, against the clock as it stands rather than as it stood when the
		// pull began. One pull can take longer than the whole bound: its tracker
		// reads and writes are each allowed two minutes, and the decisions it fires
		// are each waited on to begin. The bound is applied only at the top of the
		// loop, so a pull that had asked once, near its start, went on starting
		// work past the bound and kept the session from the top of the loop until
		// it was done, which could be past the five minutes the supervisor gives a
		// session past its bound before it stops it
		// (docs/history/diagnoses/yoyodyne-ifd-428-192-scheduler-past-its-wind-down-limit.md).
		// So the pull asks again before every start it makes, and once the answer
		// is yes it starts nothing more and goes back to the top, where the bound
		// is applied.
		drainDeclinesNow := func() bool {
			noticeMove()
			_, declined := drain.declinesDeveloperStarts(pull.Poll, s.now())
			return declined
		}
		declining := drainDeclinesNow()
		stopsEnded := s.endStoppedCIWaits(ctx, pull, mine)
		if !paused && !declining {
			var itemOf func(string) (beads.WorkItem, bool)
			if free >= 1 {
				itemOf = func(id string) (beads.WorkItem, bool) {
					read := readEarly()
					if read == nil {
						return beads.WorkItem{}, false
					}
					item, known := read.items[id]
					return item, known
				}
			}
			continuationCandidates, continuationsRead = s.continuationCandidates(ctx, pull, occupied, mine, refusedContinuations, held, itemOf, passOver)
			// A paused run whose item carries a free slot's labels goes ahead of
			// written work carrying none, as a decision on a kept change does in
			// precedence above.
			if read := readEarly(); read != nil && free >= 1 {
				freeNow := pull.slotsOf(occupied, read.items).Free()
				for index := range continuationCandidates {
					continuationCandidates[index].labelled = labelledForFreeSlot(freeNow, continuationCandidates[index].labels)
				}
			}
			if len(continuationCandidates) > 0 && !held {
				continuationsFirst = func(task CarryOutTask) []string {
					onKept, labelled, priority := precedence(task)
					return continuationsAhead(continuationCandidates, onKept, labelled, priority, task.DecidedAt, task.RunID)
				}
			}
		}
		// firedAhead names, by run, the decisions fired into a free slot this pull,
		// which a paused run left without one names as what took the slots.
		firedAhead := map[string]string{}
		var firedOrder []string
		var tasks []CarryOutTask
		var passedCarryOuts map[string]string
		var pendingCarryOuts []outrankedCarryOut
		// slotBound is a decision passed over for want of a slot, and attempted
		// the decisions this pull has fired, by run; see the rounds below.
		slotBound := false
		attempted := map[string]bool{}
		if !declining {
			tasks, passedCarryOuts, pendingCarryOuts, slotBound = s.nextCarryOutsExcept(&schedule, pull, occupied, mine, handedBack, waitingOn, closed, free, remaining, outranked, precedence, continuationsFirst, attempted)
		} else if pull.CarryOut != nil {
			// Nothing is attempted, and nothing is written onto the items, but the
			// log still names each decision this pass left standing and why.
			if outstanding, err := pull.CarryOut.Outstanding(); err == nil {
				for _, task := range outstanding {
					schedule.waitCarryOut(task, drain.stepDownSays())
				}
			}
		}
		firedCarryOuts := 0
		// fireCarryOut starts one decision in its own goroutine. Where signalled,
		// it hands back what the carry-out tells the pull first: that its run
		// began, or what it came back with (carryoutstart.go).
		fireCarryOut := func(task CarryOutTask, signalled bool) *carryOutSignal {
			reusesSlot := task.Recover && occupied[task.WorkItemID].RunID == task.RunID && occupied[task.WorkItemID].RepairDispatchPending()
			index := len(schedule.Started)
			schedule.Started = append(schedule.Started, Started{
				WorkItemID: task.WorkItemID,
				Reason:     carryingOutReason(task),
				tookUp:     task.RunID,
			})
			// Both, for the two different questions below: occupied is what stops the
			// queue scan choosing the same item beside this, and mine is what stops the
			// next pull counting the slot free before the run has reserved it.
			occupied[task.WorkItemID] = runstate.State{WorkItemID: task.WorkItemID}
			remember(task.WorkItemID, index)
			running++
			// Only where there was one to take. An attempt made with no slot free is
			// one the action's own capacity gate refuses before it reserves anything,
			// and a count driven negative here would offer the queue below room the
			// harness does not have.
			tookSlot := false
			if free > 0 && !reusesSlot {
				free--
				filledByCarryOut++
				tookSlot = true
				named := task.WorkItemID
				if early != nil {
					if title := strings.TrimSpace(early.items[task.WorkItemID].Title); title != "" {
						named = fmt.Sprintf("%s (%s)", title, task.WorkItemID)
					}
				}
				firedAhead[task.RunID] = named
				firedOrder = append(firedOrder, task.RunID)
			}
			// One fired with no slot free took none, and is left out of every count
			// of the slots, in this pull and the next, until its run is on record.
			if !tookSlot && !reusesSlot {
				schedule.Started[index].slotless = true
				uncounted[task.WorkItemID] = true
			}
			carrying = true
			firedCarryOuts++
			// Hosted like any run this session starts, so a drain bound that runs
			// out stops a carried-out run at its checks exactly as it stops a chosen
			// one, rather than waiting it out past the bound.
			runCtx, cancel := hostedContext(session.dispatching(ctx, task.WorkItemID), index, landings)
			hosted[index] = cancel
			var signal *carryOutSignal
			if signalled && (tookSlot || slotBound) {
				signal = newCarryOutSignal(task, index, tookSlot)
				runCtx = withCarryOutBegun(runCtx, signal.begun)
			}
			go func(task CarryOutTask) {
				carried, outcome, err := pull.CarryOut.Carry(runCtx, task)
				if signal != nil {
					signal.returned(carried)
				}
				deliver(completed{index: index, outcome: outcome, err: err, carriedOut: &carried})
			}(task)
			return signal
		}
		// giveBack takes back the slot a fired decision took that came back
		// without starting a run. It holds none, so the queue's slot reading and
		// every later pull must not count one for it, and it is kept only so its
		// item is not started beside it.
		giveBack := func(signal *carryOutSignal) {
			if signal.tookSlot {
				free++
				filledByCarryOut--
				delete(firedAhead, signal.task.RunID)
				schedule.Started[signal.index].slotless = true
			}
			id := signal.task.WorkItemID
			if state, placed := occupied[id]; placed && state.RunID == "" {
				delete(occupied, id)
				delete(uncounted, id)
				waitingRuns[id] = state
			}
		}
		// giveBackUnheard takes back the slot of one that has not said whether it
		// began. Its item keeps its place, since a run of it may yet begin.
		giveBackUnheard := func(signal *carryOutSignal) {
			if !signal.tookSlot {
				return
			}
			free++
			filledByCarryOut--
			delete(firedAhead, signal.task.RunID)
			schedule.Started[signal.index].slotless = true
			if state, placed := occupied[signal.task.WorkItemID]; placed && state.RunID == "" {
				uncounted[signal.task.WorkItemID] = true
			}
		}
		// The decisions are fired in rounds. The pull waits for each decided
		// recovery it fired into a free slot, or fired while a decision behind it
		// was passed over for want of one, to say whether its run began; one that
		// came back without starting gives its slot back, and the next round offers
		// it to the decisions behind, in this same pull, so a decision refused on
		// every pass never keeps the slot from them (carryoutstart.go). What is left
		// over after the last round goes to the queue below, so a decided repair
		// that waits for the one slot it keeps never leaves another free slot
		// empty while ready work waits. A refusal for a full harness ends the
		// rounds, because nothing more can start in this pull.
		_, waits := pull.CarryOut.(carryOutStarts)
		unstartedCarryOuts := 0
		for {
			var signals []*carryOutSignal
			for _, task := range tasks {
				attempted[task.RunID] = true
				if signal := fireCarryOut(task, waits); signal != nil {
					signals = append(signals, signal)
				}
			}
			if len(signals) == 0 {
				break
			}
			unstarted, silent, full := awaitCarryOutStarts(ctx, signals, s.carryOutStartWait())
			unstartedCarryOuts += len(unstarted)
			for _, signal := range unstarted {
				giveBack(signal)
			}
			for _, signal := range silent {
				giveBackUnheard(signal)
			}
			// Another round after one that outlasted the bound would keep the queue
			// waiting on the same slow tracker.
			if len(unstarted) == 0 || len(silent) > 0 || full {
				break
			}
			if s.Limit > 0 {
				remaining = s.Limit - len(schedule.Started)
				if remaining <= 0 {
					break
				}
			}
			// Each round waits for its runs to begin, so the drain is asked again
			// before the next round is fired; see drainDeclinesNow.
			if drainDeclinesNow() {
				break
			}
			tasks, passedCarryOuts, pendingCarryOuts, slotBound = s.nextCarryOutsExcept(&schedule, pull, occupied, mine, handedBack, waitingOn, closed, free, remaining, outranked, precedence, continuationsFirst, attempted)
			for _, task := range tasks {
				schedule.unwaitCarryOut(task)
			}
		}
		// A decision that came back without starting a run was not carried out,
		// so where every one this pull fired came back that way the pull does not
		// say it carried one out.
		if firedCarryOuts > 0 && unstartedCarryOuts == firedCarryOuts {
			carrying = false
		}
		// The rounds above can take minutes, so what follows asks the drain again.
		if !declining {
			declining = drainDeclinesNow()
		}
		// With no slot free this pull never walks the queue, so a decision held back
		// for outranking work is written up now, beside the ones passed over.
		if freeAtPoll < 1 && len(pendingCarryOuts) > 0 {
			for _, pending := range pendingCarryOuts {
				passedCarryOuts[pending.task.RunID] = pending.reason()
				schedule.waitCarryOut(pending.task, pending.reason())
			}
			pendingCarryOuts = nil
		}
		// A declining drain attempted nothing and is within a poll of its restart,
		// so a decision it left standing is the returning session's to fire or to
		// record as unattempted, rather than this one's to write up as passed over.
		if !declining {
			s.recordUnattempted(ctx, &schedule, pull, passedCarryOuts)
		}

		continuationProblems := []error{stopsEnded}
		// A run paused on work its item waits on is continued here once that work
		// has closed, beside the decisions above and for the same reason: its item
		// is claimed rather than pullable, so nothing below would ever reach it, and
		// before this the only thing that did was somebody typing `yoyo run`. It is
		// not attempted under the operator's pause, which the continued run would
		// only meet again at its first step. While intake is held it waits for the
		// hold to lift exactly as a recorded repair does, because picking a paused
		// run back up is the harness choosing what to spend a slot on — except a run
		// the operator started by name (continuedUnderHold), which the hold was never
		// over. A declining drain continues nothing either, for the
		// reason it carries no decision out: the run would be one the drain stops
		// at its next look, and the returning session continues it instead.
		if !paused && !declining {
			var ahead []string
			for _, run := range firedOrder {
				if named, fired := firedAhead[run]; fired {
					ahead = append(ahead, named)
				}
			}
			continuations := s.takeContinuations(ctx, pull, continuationCandidates, mine, free, len(schedule.Started), ahead, passOver)
			continuationProblems = append(continuationProblems, continuationsRead)
			for _, continuation := range continuations {
				workItemID := continuation.state.WorkItemID
				delete(deferred, workItemID)
				index := len(schedule.Started)
				continuing[index] = continuation.state.RunID
				continuedFrom[index] = continuation.state
				selection := runstate.Selection{By: runstate.SelectedByScheduler, Reason: continuation.reason}
				schedule.Started = append(schedule.Started, Started{WorkItemID: workItemID, Reason: selection.Reason, tookUp: continuation.state.RunID})
				occupied[workItemID] = continuation.state
				remember(workItemID, index)
				running++
				if !continuation.holdsOne {
					free--
				}
				// Hosted like any run this session starts, so a drain bound that runs
				// out stops a continued run exactly as it stops a chosen one.
				s.host(session.dispatching(ctx, workItemID), pull, workItemID, index, selection, hosted, landings, deliver)
			}
		}
		if paused || held || declining {
			// Nothing else is continued, but what GitHub has decided on a waiting run is
			// still read and recorded on it, and a continuation the development
			// manager asked for says what it waits on.
			var continued func(runstate.State) bool
			waits := "the operator has paused everything the harness spends, so nothing is continued until that lifts"
			switch {
			case declining && drain.foundInPull:
				waits = movedInPullSays
			case declining:
				waits = "this session is stepping down to restart on a newly deployed build, so the session that replaces it continues it"
			case held:
				waits = "the operator has held what the harness chooses, so nothing is continued until the hold lifts"
				if paused {
					waits = "the operator has held what the harness chooses and paused everything it spends, so nothing is continued until both lift"
				} else if pull.Continuations != nil {
					now := s.now()
					continued = func(state runstate.State) bool { return continuedUnderHold(pull.Runs, state, now) }
				}
			}
			if err := s.recordCIDecisions(ctx, pull, waits, continued); err != nil {
				continuationProblems = append(continuationProblems, err)
			}
		}
		schedule.ContinuationProblem = ""
		if err := errors.Join(continuationProblems...); err != nil {
			schedule.ContinuationProblem = err.Error()
		}

		// A repair decided from feedback on a pull request is taken into a free slot
		// here, ahead of the queue below, as the decisions on a kept change above
		// are: it builds on a change a run already wrote, so by the operator's
		// standing rule it goes ahead of fresh work of any priority. Its run has
		// not begun when it is fired, so the pull waits to hear that it has and
		// gives the slot back to the next repair, or the queue, where it has not.
		if !paused && !held && !declining {
			s.carryOutFeedbackRepairs(ctx, &schedule, pull, feedbackRepairSlots{
				free: &free, running: &running, filled: &filledByCarryOut, fired: &firedCarryOuts,
				occupied: occupied, uncounted: uncounted, mine: mine,
			}, remember, func(index int) context.Context {
				runCtx, cancel := hostedContext(session.dispatching(ctx, schedule.Started[index].WorkItemID), index, landings)
				hosted[index] = cancel
				return runCtx
			}, deliver)
		}

		// probing is this pull starting the brake's probe run under the hold: one
		// item, chosen exactly as any other would be, and named on the hold's own
		// record before it starts so the pipeline lets it through the hold.
		probing := false
		if held {
			schedule.IntakeHeld = &hold
			if !s.Watching {
				// The hold stops choosing, and a landing's close is not a choice; see
				// landWithoutChoosing.
				s.landWithoutChoosing(ctx, &schedule, pull, readForLanding)
				schedule.Stopped = ScheduleIntakeHeld
				break
			}
			// The brake's own hold is worked rather than waited on: released where
			// its record says to release it, probed where its record says a probe
			// is due, and waited on otherwise — which is the development manager
			// deciding, a probe in flight, or her having escalated it.
			switch s.workBrake(&schedule, pull, hold, mine, firings.summonsPending()) {
			case brakeReleased:
				schedule.IntakeHeld = nil
				session.resume("the brake's hold was released on the development manager's decision")
				continue
			case brakeProbing:
				probing = true
			default:
				// A held intake is a brake rather than a stop: the session keeps
				// polling and chooses nothing, and resumes in place when it is
				// released. That is what makes holding intake something an operator
				// can do to a session they are not sitting at.
				if pullSlots.free > 0 {
					pullSlots.say(pullSlots.holdAccount(hold))
				}
				// A pull that releases the brake or probes under it goes on to the
				// queue and its sweep below, so only one that waits sweeps here.
				s.landWithoutChoosing(ctx, &schedule, pull, readForLanding)
				if !wait(pull, runstate.WatchBraked, account{
					reason: brakedReason(hold),
					// This session's own runs: a held intake stops the choosing and
					// interrupts nothing, and the reader has to be able to tell those apart.
					// What another process has going is not read until after the hold is.
					running: running,
					mover:   brakedMover(hold),
				}) {
					schedule.Stopped = ScheduleCancelled
					break pulling
				}
				continue
			}
		} else {
			schedule.IntakeHeld = nil
		}

		if stopped := pull.blocked(ctx); stopped != "" {
			schedule.Blocked = stopped
			s.landWithoutChoosing(ctx, &schedule, pull, readForLanding)
			if !s.Watching {
				schedule.Stopped = ScheduleBlocked
				break
			}
			if !wait(pull, runstate.WatchBlocked, account{reason: stopped, running: running}) {
				schedule.Stopped = ScheduleCancelled
				break
			}
			continue
		}
		// Checks the machine could not run hold new work the same way, for as long
		// as the probe interval since a run of this session's met them, and then
		// until the one run started to find out has ended (machineChecksHold).
		stopped, checksHold := checksHeld.state(s.now(), pull.OutageProbe)
		checksProbing := checksHold == machineChecksProbe
		checksBefore := len(schedule.Started)
		if checksHold == machineChecksWaiting {
			schedule.Blocked = stopped
			s.landWithoutChoosing(ctx, &schedule, pull, readForLanding)
			if !s.Watching {
				schedule.Stopped = ScheduleBlocked
				break
			}
			if !wait(pull, runstate.WatchBlocked, account{reason: stopped, running: running}) {
				schedule.Stopped = ScheduleCancelled
				break
			}
			continue
		}
		schedule.Blocked = refused

		schedule.Capacity = pull.Capacity
		schedule.Occupied = len(occupied) - len(uncounted)
		// A probe is one run, whatever the capacity leaves free: what it is for is
		// finding out whether the line is fine, and two of them would be two runs
		// spent on one question.
		if (probing || checksProbing) && free > 1 {
			free = 1
		}
		if free < 1 {
			// The slots were counted from the run records read at the top of this
			// pull, and a pull can take minutes. A run that ended in between, its
			// approved change admitted to the merge queue above all, holds no slot
			// any more, so a session that waited now would leave that slot empty
			// until its next pull. It pulls again at once instead, from a fresh
			// reading (slotsLeftDuringPull).
			if s.Watching {
				again := false
				for id, why := range slotsLeftDuringPull(withoutItems(occupied, uncounted), runHistory(pull.Runs)) {
					runID := occupied[id].RunID
					if pulledAgainFor[runID] {
						continue
					}
					pulledAgainFor[runID] = true
					sayRunCountCorrected(s.Log, &schedule, runsSaidFree, runID, id, why)
					again = true
				}
				if again {
					continue
				}
			}
			// A pull that finds every seat taken holds nothing back for a move, as
			// one that fills a free seat does not, so it ends a hold a declined
			// start or a pass not started began (redeployDrain.pulling).
			drain.pulling()
			// Every slot is counted as taken, which is an empty slot only where one
			// is counted for a start of this session that has no run on record.
			counted := countedAccount(withoutItems(occupied, uncounted), uncounted, mine, schedule.Started, s.now())
			if counted == nil {
				counted = everyTaken(withoutItems(occupied, uncounted), takingUp)
			}
			pullSlots.say(counted)
			session.emptySlots(pullSlots.account)
			// Closing a conversation-carried item whose document has landed needs
			// no slot, so a full machine does not hold it back: the queue is read
			// here for the landing sweep alone (landWithoutChoosing). Without this,
			// an item stayed open for as long as every slot was busy, which on a
			// busy day was until somebody closed it by hand.
			s.landWithoutChoosing(ctx, &schedule, pull, readForLanding)
			// A watch with a slot another process holds waits on the interval as
			// well as on its own runs: that process's run ending frees a slot this
			// session hears of only by reading the runs in flight again, so a wait on
			// its own completions alone left the slot empty until one of them ended.
			// With every slot its own, a run of its own ending is still the only
			// thing that can change the answer, and it waits on that as it did.
			if running > 0 && s.Watching && heldElsewhere > 0 {
				if !awaitRunOrPoll(pull) {
					schedule.Stopped = ScheduleCancelled
					break
				}
				continue
			}
			if running > 0 {
				if !collectUntilDue(pull) {
					schedule.Stopped = ScheduleCancelled
					break
				}
				continue
			}
			if !s.Watching {
				schedule.Stopped = ScheduleCapacityFull
				break
			}
			if !wait(pull, runstate.WatchIdle, account{
				reason:  "every developer slot is held by a run this session did not start",
				running: len(occupied),
			}) {
				schedule.Stopped = ScheduleCancelled
				break
			}
			continue
		}

		// A draining session pulls into its free seats right up to the restart,
		// with two exceptions it says out loud. A pull made with the bound closer
		// than one poll away would start a run only to stop it, so the seat is
		// left for the session that comes back; and past the bound, while a run
		// recording a finished check stage or still being stopped is waited out,
		// a run started now would be stopped at the next look. While a promotion,
		// a document landing, or a check running in a merge queue candidate or in
		// one of the session's own runs is waited out, the seats are pulled into
		// as before (declinesDeveloperStarts): the restart cannot come before it
		// ends, and a run started then is paused with the others once it has. Skipped rather than found empty, and said as skipped,
		// because the two are otherwise the same silence — and marked on the
		// drain as well as said, so the read model names the poll as the session
		// restarting rather than as an idle session over a queue with work in it.
		// A pull that goes on into its free seats ends any hold on them, so the
		// move's held time is counted from the hold that leads to the restart.
		noticeMove()
		boundIn, declined := drain.declinesDeveloperStarts(pull.Poll, s.now())
		if !declined {
			drain.pulling()
		}
		if remaining := boundIn; declined {
			drain.paused(s.now(), runstate.DrainHoldDeclinedStart)
			pullSlots.say(pullSlots.ruleAccount("the session is restarting onto a newly deployed build, so it starts nothing new into a free slot and the session that comes back fills it"))
			schedule.Drain.Skipped++
			skipped := drain.record(running)
			skipped.PullSkipped = true
			session.draining(skipped)
			reason := fmt.Sprintf("nothing more is pulled into the %d free seat(s): the drain bound is %s away, which is less than one poll, so the session that comes back pulls them; %s",
				free, remaining.Round(time.Second), skipped.Says())
			if drain.boundReached {
				reason = fmt.Sprintf("nothing more is pulled into the %d free seat(s): the drain bound has run out and the restart is waiting for %s, so the session that comes back pulls them; %s",
					free, drain.holdingRestart(), skipped.Says())
			}
			if drain.foundInPull {
				reason = fmt.Sprintf("nothing more is pulled into the %d free seat(s) by this pull: %s; %s", free, movedInPullSays, skipped.Says())
			}
			if !wait(pull, runstate.WatchIdle, account{reason: reason, running: len(occupied)}) {
				schedule.Stopped = ScheduleCancelled
				break
			}
			continue
		}

		// The hold's start goes first to a decided recovery of its own test run,
		// ahead of every other decision and every ready item: that recovery is the
		// hold's test run still, its landing lifts the hold and its blocking keeps
		// it, and a fresh probe chosen from the queue instead would leave the run
		// that was nearly through waiting behind every probe that follows.
		if probing {
			if task, found := s.testRunRecovery(pull, hold, occupied); found {
				if s.recordProbe(&schedule, pull, task.WorkItemID, task.RunID) {
					fireCarryOut(task, false)
					schedule.Started[len(schedule.Started)-1].Probe = true
					if probed, held, err := pull.Intake.Held(); err == nil && held {
						session.enter(runstate.WatchBraked, account{reason: brakedReason(probed), running: running, mover: brakedMover(probed)})
					}
					continue
				}
				if !wait(pull, runstate.WatchBraked, account{reason: brakedReason(hold), running: running, mover: brakedMover(hold)}) {
					schedule.Stopped = ScheduleCancelled
					break
				}
				continue
			}
		}

		// At the limit on pull requests waiting for a person to merge, nothing is
		// chosen from the queue. It is read here, after every start that is not
		// new work has been made above — decided repairs, the decided recovery of
		// the brake's own test run, continuations, re-adopted runs, documents,
		// outside files — so those carry on, and a probe the brake would choose
		// fresh from the queue waits like any other new work. It is read again at
		// every pull, so the merge or closing that brings the count below the
		// limit starts new work at the next pull with nothing to release
		// (waitingpullrequests.go).
		if waiting, reached := s.waitingPullRequestsReached(&schedule, pull); reached {
			pullSlots.say(pullSlots.ruleAccount(waiting.Says()))
			// The limit holds back new work, and a landing's close is not new
			// work; see landWithoutChoosing.
			s.landWithoutChoosing(ctx, &schedule, pull, readForLanding)
			if !s.Watching {
				schedule.Stopped = ScheduleWaitingPullRequests
				break
			}
			if !awaitProvider(pull, account{reason: waiting.Says(), running: running}) {
				schedule.Stopped = ScheduleCancelled
				break
			}
			continue
		}

		// The queue a decision was ranked against is the one this pull chooses from,
		// so the order that held a decision back is the order that decides when it
		// fires.
		var read pulled
		if early != nil {
			read = *early
		} else {
			read, err = pull.queue(ctx, claimed, claimedRead)
			if err != nil {
				if !unreadable(err) {
					break
				}
				continue
			}
		}
		queue := read.queue
		// Work a conversation carries whose landing is already in the repository
		// is closed here, off the queue this pull just read, before anything is
		// chosen from it. It is done here rather than beside the four sweeps above
		// because it needs the queue — it reads the entries' executors — and
		// because the entries it closes must not then be passed over on this same
		// pull as work still waiting on somebody opening a conversation.
		waitTracker = pull.Tracker
		waitItems = read.items
		// Reading the queue is a tracker listing, which can be slow.
		firingsBetween()
		queue.Entries = s.land(ctx, &schedule, pull, queue.Entries, read.items)
		// Work the tracker leaves out of its ready set is never asked about by a
		// slot, so its reason is kept here, over the whole queue; see
		// keepUnreadyWaits.
		keepUnreadyWaits(queue.Entries, read.items, keepReason)
		// A reason kept for an attempt or an epic refusal that no longer holds is
		// found here, whether or not a slot reaches the item this pull, and
		// cleared a few at a time once the free slots are filled below
		// (lapsedClearsPerPull).
		lapsedPath := maystart.ReadyWork
		if probing {
			lapsedPath = maystart.HoldTest
		}
		lapsed := lapsedWaits(queue.Entries,
			func(id string) bool { return s.cooling(tried, read.items[id], pull.Poll) },
			func(id string) bool { return pull.MayStart.refuseRun(lapsedPath, id) != nil })
		schedule.Admitted = len(queue.Entries)
		schedule.Pullable = queue.Ready()
		schedule.BacklogRead = true
		// Every item the docket holds as unready is read again off the backlog this
		// pull just read, before anything is chosen, so an item amended since the
		// last pull stands on the docket in the words it now carries or not at all.
		if problem := pull.settleUnready(read); problem != "" && schedule.ReadinessProblem == "" {
			schedule.ReadinessProblem = problem
		}
		stale, stalenessProblem := pull.stale(ctx)
		if stalenessProblem != "" {
			schedule.StalenessProblem = stalenessProblem
		}

		// What the runs already going have taken, so nothing that would race one
		// is started beside it. It is seeded from every item in flight anywhere —
		// this pass's own runs and another process's alike — and grows as this
		// pull starts things.
		//
		// A run whose last continuations came back without taking it up is left
		// out: no process is behind it and nothing has carried it on since, so
		// there is no work going for anything to race, and the sweep stops it for
		// the development manager once the row reaches its bound
		// (boundContinuation). Should it go on after all, the promotion lease
		// and the replay keep the two changes apart, as they always do.
		flight := newInFlight(pull.Protected)
		//
		// A run epic mode holds, because its item is in none of the epics the
		// operator named, keeps no epic member from starting over the files they
		// share (takeOutsideEpics).
		takeRun := func(id string, run runstate.State) {
			if pausedForEpic(run) && pull.MayStart.refuseContinuing(run) != nil {
				flight.takeOutsideEpics(read.items[id], run.RunID)
				return
			}
			flight.take(read.items[id], run.RunID)
		}
		for id, run := range occupied {
			if _, unrecorded := run.CurrentUnrecordedContinuations(); unrecorded {
				continue
			}
			takeRun(id, run)
		}
		for id, run := range waitingRuns {
			takeRun(id, run)
		}
		// Which developer slots are free, in the order this pull fills them: the
		// slots that prefer a label first, so labelled work is pulled into the slot
		// configured for it before a slot with no preference reaches it. It is
		// read from what is in flight rather than remembered, like everything
		// else here, and it is the same reading the standing status makes.
		freeSlots := pull.slotsOf(withoutItems(occupied, uncounted), read.items).Free()
		if len(freeSlots) > free {
			freeSlots = freeSlots[:free]
		}
		// A change the merge queue handed back, its wait over, is work already
		// written: the next free slots are left for it ahead of the queue
		// (mergequeueconflictwait.go). A test of a hold is not fresh work to leave
		// out, so it keeps its slot.
		leftForReturned := 0
		if !probing && !checksProbing {
			leftForReturned = min(slotsOwedToReturned(pull.Runs, s.now()), len(freeSlots))
			freeSlots = freeSlots[:len(freeSlots)-leftForReturned]
		}
		// sequenced names the items this pull has held back for a conflict so
		// far, in the order the product manager set. An item started after one of
		// them was pulled ahead of it, and its recorded reason says so.
		var sequenced []string
		// What this pull passed over and why, assembled as it goes so that a poll
		// which starts nothing can say what it actually found rather than only that
		// it found nothing. It is this pull's own reading and is discarded with it.
		poll := idlePoll{}

		// eligible is whether one entry may be started this pull, decided once per
		// entry however many slots ask about it, with what passed it over recorded
		// at the first asking. Every question but the conflict one is asked here:
		// the conflict depends on what this pull has already started, so it is
		// asked again at every attempt, where the others hold for the whole pull.
		//
		// It is asked lazily — of the entries a slot actually reaches — rather than
		// of the whole queue up front, because the last of its questions reads the
		// repository and a pull with one free slot has no business reading the tree
		// for forty items to fill it.
		decided := make(map[string]eligibility)
		path := lapsedPath
		// outsideEpics is each entry the named epics refused this pull, kept on
		// the entry once the walk has started lower work (keepPassedForLower).
		outsideEpics := make(map[string]string)
		eligible := func(entry backlog.Entry) (eligibility, error) {
			if answer, asked := decided[entry.ID]; asked {
				return answer, nil
			}
			answer, err := s.eligibility(entry, eligibilityReading{
				pull: pull, read: read, tried: tried, occupied: occupied, waiting: waitingRuns,
				schedule: &schedule, poll: &poll, passOver: passOver, keepWait: keepWait,
				keepReason: keepOnItem, outsideEpics: outsideEpics,
				windows: capacityWindows, path: path,
			})
			if err == nil {
				decided[entry.ID] = answer
			}
			return answer, err
		}
		// start spends one free slot on one entry. It reports false where the
		// probe's record would not take the item, which ends the choosing for this
		// pull exactly as it did before slots had preferences.
		started := 0
		startedNow := make(map[string]bool)
		start := func(entry backlog.Entry, slot developerslot.Slot, into pulledInto) bool {
			delete(deferred, entry.ID)
			// The exclusion is made as the start is, and says what it is for from the
			// first poll that meets it. A start in flight is the one state here nobody
			// has to be told about afterwards, and it is still said: an exclusion whose
			// reason appeared only once the run ended would be blank for exactly as long
			// as the run took.
			tried[entry.ID] = attempt{
				fingerprint: fingerprint(read.items[entry.ID]),
				title:       read.items[entry.ID].Title,
				reason:      "this session started it at an earlier poll and that run has not ended yet",
			}

			// Only an item that was actually held back carries the first half of
			// this; the second is whatever this pull passed over ahead of it.
			ordering := sequencing{after: sequencedEarlier[entry.ID], ahead: append([]string(nil), sequenced...), pastHeld: flight.pastHeld(read.items[entry.ID])}
			delete(sequencedEarlier, entry.ID)

			index := len(schedule.Started)
			selection := runstate.Selection{
				By:     runstate.SelectedByScheduler,
				Reason: scheduleReason(entry, queue, free, pull.Capacity, stale[entry.ID], ordering) + into.reason(pull.Slots),
			}
			if probing {
				// The probe is named on the hold's own record before it starts,
				// because that record is what the pipeline reads to let this one run
				// through the hold: a selection that merely said it was the probe
				// would be a hold any caller could talk its way past. A record that
				// will not take it starts nothing, and says so.
				selection = runstate.Selection{By: runstate.SelectedByBrake, Reason: probeReason(hold, selection.Reason)}
				if !s.recordProbe(&schedule, pull, entry.ID, "") {
					delete(tried, entry.ID)
					return false
				}
			}
			schedule.Started = append(schedule.Started, Started{WorkItemID: entry.ID, Reason: selection.Reason, Probe: probing, Slot: slot.Number})
			flight.take(read.items[entry.ID], "")
			remember(entry.ID, index)
			startedNow[entry.ID] = true
			running++
			started++
			// The slot travels with the run, so a slot with an endpoint pair starts
			// the run on that pair rather than on whichever slot the run would
			// otherwise be read into (developerrouting.go).
			s.host(withDeveloperSlot(session.dispatching(ctx, entry.ID), slot.Number), pull, entry.ID, index, selection, hosted, landings, deliver)
			return true
		}
		// firedInWalk is the slots the walk gave to a decision held back above for
		// ready work that outranked it, which fill a slot as a start does.
		firedInWalk := 0
		bounded := func() bool {
			return started+firedInWalk == len(freeSlots) || (s.Limit > 0 && schedule.Chosen() >= s.Limit)
		}
		// firePending gives the slot being filled to the decision held back for
		// outranked work, where the walk has reached work its item's priority
		// matches or beats — or, with any, reached the end of the queue with the
		// slot still empty. The highest-priority decision goes first, and the
		// docket's order between two at one priority.
		//
		// One that comes back without starting a run gives the slot to the next,
		// and where none is left the walk goes on and fills it from the queue. One
		// refused for a full harness, or not heard from in time, ends the offering
		// of slots to decisions for this pull.
		offering := true
		firePending := func(priority int, any bool) (string, bool) {
			for offering {
				chosen := -1
				for index, pending := range pendingCarryOuts {
					if (any || pending.priority <= priority) && (chosen < 0 || pending.priority < pendingCarryOuts[chosen].priority) {
						chosen = index
					}
				}
				if chosen < 0 {
					return "", false
				}
				task := pendingCarryOuts[chosen].task
				pendingCarryOuts = append(pendingCarryOuts[:chosen:chosen], pendingCarryOuts[chosen+1:]...)
				carried := carrying
				if signal := fireCarryOut(task, waits); signal != nil {
					unstarted, silent, full := awaitCarryOutStarts(ctx, []*carryOutSignal{signal}, s.carryOutStartWait())
					if len(unstarted) > 0 {
						giveBack(signal)
						carrying, offering = carried, !full
						if s.Limit > 0 && schedule.Chosen() >= s.Limit {
							offering = false
						}
						continue
					}
					if len(silent) > 0 {
						giveBackUnheard(signal)
						offering = false
						continue
					}
				}
				flight.take(read.items[task.WorkItemID], "")
				firedInWalk++
				return task.WorkItemID, true
			}
			return "", false
		}

		// racedNow is the entries this pull found racing work in flight. The
		// flight only grows within a pull, so an entry that raced once races at
		// every later asking, and it is accounted for at the first.
		racedNow := make(map[string]bool)
		// fill walks the queue in the product manager's order for one free slot
		// and starts the first entry the slot may take. A slot asking for its
		// preferred label walks past everything not carrying it without asking
		// anything else about it, and where it then takes something, what it
		// walked past on the way is remembered: an entry ranked above the one it
		// took, that no slot then reaches, is what the pass reports as left for
		// another slot. A walk that takes nothing leaves nothing for anyone — the
		// slot falls back over the same entries, or the pass's bound stops it.
		//
		// Priority 0 work is walked past like any other: a slot that prefers labels
		// takes its own labelled work ahead of priority 0 work carrying none of
		// them, dedicated or not, and a priority 0 item no slot's labels cover is
		// reported as waiting for a slot with none of its own labelled work ready
		// (see scheduleslots.go).
		var leftBehind []walkedPast
		// capacityHeld is the items a recorded window kept from the slot that
		// reached them, with what is said of each. One another slot then started
		// is not waiting on anything, so each is named only once the slots are
		// filled.
		capacityHeld := map[string]string{}
		// stoppedForMove is the walk having stopped because the drain declined a
		// start partway through it (drainDeclinesNow): reading the queue and
		// asking each entry whether it may start both read the harness, and the
		// bound can run out while they do.
		stoppedForMove := false
		// declinedReady is the walk having stopped for the move at a free seat
		// with work it could have started there: an entry of the queue not yet
		// asked, or a decision the order held back. Only that holds work back for
		// the move; a seat whose walk had found nothing to start holds nothing.
		declinedReady := false
		fill := func(slot developerslot.Slot, labelled bool) (walk, error) {
			var past []walkedPast
			for _, entry := range queue.Entries {
				if startedNow[entry.ID] || racedNow[entry.ID] {
					continue
				}
				if drainDeclinesNow() {
					stoppedForMove, declinedReady = true, true
					return walkStopped, nil
				}
				preferred := slot.Prefers(read.items[entry.ID].Labels)
				if labelled && !preferred {
					past = append(past, walkedPast{entry: entry, slot: slot})
					continue
				}
				if took, fired := firePending(entry.Priority, false); fired {
					for index := range past {
						past[index].took = took
					}
					leftBehind = append(leftBehind, past...)
					return walkStarted, nil
				}
				// A decision fired here that gave its slot back still counts as a start
				// against the session's limit, as one fired before the walk does, so
				// the limit is asked again before the slot goes to fresh work.
				if s.Limit > 0 && schedule.Chosen() >= s.Limit {
					return walkNothing, nil
				}
				answer, err := eligible(entry)
				if err != nil {
					return walkUnreadable, err
				}
				if answer != startable {
					continue
				}
				// Work that would race something already going is sequenced behind it
				// rather than started beside it. This enforces nothing — the promotion
				// lease and the replay still do all of that — and buys the difference
				// between a wait and a replayed, re-checked, re-reviewed run. It is
				// re-read at every pull like everything else here, so an item held back
				// now is pulled at the first pull where the run it would have raced has
				// ended. The line it leaves on the schedule names the run this pull found
				// it behind, so a session that held an item behind three runs in turn
				// reports the last of them rather than the first.
				if racing, races := flight.against(read.items[entry.ID]); races {
					racedNow[entry.ID] = true
					keepWait(entry.ID, runstate.PassedOverSequencedBehindWork, racing.reason())
					sequencedEarlier[entry.ID] = racing
					sequenced = append(sequenced, entry.ID)
					poll.pass(entry.ID, runstate.PassedOverSequencedBehindWork, "")
					continue
				}
				// The recorded windows are asked again for the slot taking the item:
				// a slot with an endpoint pair of its own sends the run somewhere
				// the pull-wide answer did not read, and a window whose probe is due
				// lets exactly one item through as that probe.
				window, models, verdict := s.windowFor(pull, capacityWindows, read.items[entry.ID], slot.Number)
				if verdict == readmodel.CapacityClosed {
					capacityHeld[entry.ID] = windowReasonFor(window, models)
					continue
				}
				if !start(entry, slot, pulledInto{slot: slot, labelled: labelled && preferred}) {
					return walkStopped, nil
				}
				// The probe is recorded once the run is actually started, so a start
				// that did not happen never pushes the next probe back an interval.
				if verdict == readmodel.CapacityProbeDue {
					s.sendCapacityProbe(&schedule, pull, capacityWindows, window, entry.ID)
				}
				for index := range past {
					past[index].took = entry.ID
				}
				leftBehind = append(leftBehind, past...)
				return walkStarted, nil
			}
			// A slot the queue left empty goes to a decision the order held back,
			// since what outranked it was not startable after all. A slot walking
			// only its label's work leaves it for the fallback walk, which asks the
			// whole order first.
			if !labelled {
				if drainDeclinesNow() {
					stoppedForMove = true
					declinedReady = declinedReady || len(pendingCarryOuts) > 0
					return walkStopped, nil
				}
				if _, fired := firePending(0, true); fired {
					return walkStarted, nil
				}
			}
			return walkNothing, nil
		}

		// The slots are filled in three passes. First every free preferring slot
		// pulls its own label's work, wherever that sits in the order. Then every
		// free slot with no preference pulls what is left, in the order. Last, a
		// preferring slot that found none of its label's work ready falls back to
		// the rest of the backlog — which is the difference between a slot that
		// prefers a label and one reserved for it: it never idles on an empty label.
		filled := make(map[int]bool, len(freeSlots))
		passes := []struct{ labelled, preferring bool }{{true, true}, {false, false}, {false, true}}
	filling:
		for _, pass := range passes {
			for _, slot := range freeSlots {
				if filled[slot.Number] || slot.Preferring() != pass.preferring || bounded() {
					continue
				}
				if heldProvider != "" && pull.slotOn(slot.Number, heldProvider) {
					continue
				}
				walked, err := fill(slot, pass.labelled)
				switch walked {
				case walkStarted:
					filled[slot.Number] = true
				case walkStopped:
					break filling
				case walkUnreadable:
					if !unreadable(err) {
						break pulling
					}
					// The items this pull already started keep running and are collected
					// like any other; the pull that follows re-reads the queue and passes
					// over them because they are in flight.
					continue pulling
				}
			}
		}
		// A walk the drain stopped leaves what it did not reach to the session
		// that comes back, as a pull the drain declines outright does: nothing it
		// walked past is written up as left for another slot, no decision as
		// unattempted, and a walk that started nothing waits a poll at most and
		// goes back to the top, where the bound is applied.
		if stoppedForMove {
			leftBehind = nil
			for _, pending := range pendingCarryOuts {
				schedule.waitCarryOut(pending.task, drain.stepDownSays())
			}
			pendingCarryOuts = nil
			if declinedReady {
				drain.paused(s.now(), runstate.DrainHoldDeclinedStart)
			}
			if started == 0 && firedInWalk == 0 && !carrying && startedDocuments == 0 {
				pullSlots.say(pullSlots.ruleAccount("the session is restarting onto a newly deployed build, so it starts nothing new into a free slot and the session that comes back fills it"))
				schedule.Drain.Skipped++
				skipped := drain.record(running)
				skipped.PullSkipped = true
				session.draining(skipped)
				reason := fmt.Sprintf("nothing more is pulled into the %d free seat(s): the drain bound came within a poll while this pull was reading the queue, so the session that comes back pulls them; %s",
					len(unfilledSlots(freeSlots, filled)), skipped.Says())
				if !wait(pull, runstate.WatchIdle, account{reason: reason, running: len(occupied)}) {
					schedule.Stopped = ScheduleCancelled
					break
				}
				continue
			}
		}
		for _, entry := range queue.Entries {
			if reason, held := capacityHeld[entry.ID]; held && !startedNow[entry.ID] {
				keepWait(entry.ID, runstate.PassedOverWaitingOnUsageWindow, reason)
				poll.passWindow(entry.ID, reason)
			}
		}
		// What a preferring slot walked past for want of its label on the way to
		// what it took, and that no slot then reached, is accounted for here. Each
		// is asked the same questions a slot would have asked it — these are the
		// entries a walk with no preference would have reached, so this reads no
		// more of the harness than that walk did — and one that could have been
		// started is left for another slot, while one that could not keeps the
		// account those questions gave it. An entry some slot did reach has its
		// own account already.
		for _, past := range leftBehind {
			if _, asked := decided[past.entry.ID]; asked || startedNow[past.entry.ID] || racedNow[past.entry.ID] {
				continue
			}
			answer, err := eligible(past.entry)
			if err != nil {
				if !unreadable(err) {
					break pulling
				}
				continue pulling
			}
			if answer != startable {
				continue
			}
			if racing, races := flight.against(read.items[past.entry.ID]); races {
				racedNow[past.entry.ID] = true
				keepWait(past.entry.ID, runstate.PassedOverSequencedBehindWork, racing.reason())
				sequencedEarlier[past.entry.ID] = racing
				poll.pass(past.entry.ID, runstate.PassedOverSequencedBehindWork, "")
				continue
			}
			// The report names the slot and what it took; the tracker keeps a
			// sentence that stays the same while the item waits (scheduleslots.go).
			reason, kept := leftForAnotherSlotReason(past.slot, past.took), keptLeftForAnotherSlotReason()
			if past.entry.Priority == 0 && !coveredBySlot(pull.Capacity, pull.Slots, read.items[past.entry.ID].Labels) {
				waiting := titledItem(read.items[past.entry.ID], past.entry.ID)
				reason = waitingForAnotherSlotReason(past.slot, waiting, titledItem(read.items[past.took], past.took))
				kept = keptWaitingForAnotherSlotReason(waiting)
			}
			whyPassed[past.entry.ID] = reason
			passOver(past.entry.ID, reason)
			keepReason(past.entry.ID, runstate.PassedOverLeftForAnotherSlot, kept)
			poll.pass(past.entry.ID, runstate.PassedOverLeftForAnotherSlot, "")
		}
		keepPassedForLower(queue.Entries, startedNow, outsideEpics, keepOnItem)
		// The slots are filled, so the lapsed reasons found above are cleared
		// now, a few of them, and the session says how many are left so status
		// reads the clearing as what it is rather than as a stall.
		if pending := clearLapsedWaits(lapsed, keptThisPull, 0, nil); pending > 0 || session.clearing != nil {
			session.clearingReasons(pending)
			session.clearingReasons(clearLapsedWaits(lapsed, keptThisPull, lapsedClearsPerPull, keepReason))
		}
		// A decision the walk never reached a slot for is written onto its item as
		// unattempted, with the ready work that outranked it named, which is where the
		// development manager reads why a decision of hers is standing.
		if len(pendingCarryOuts) > 0 {
			outrankedBy := make(map[string]string, len(pendingCarryOuts))
			for _, pending := range pendingCarryOuts {
				outrankedBy[pending.task.RunID] = pending.reason()
				schedule.waitCarryOut(pending.task, pending.reason())
			}
			pendingCarryOuts = nil
			s.recordUnattempted(ctx, &schedule, pull, outrankedBy)
		}
		// The first run this pull started is the one that finds out whether the
		// checks can run again, and nothing else starts until it ends.
		if checksProbing && len(schedule.Started) > checksBefore {
			checksHeld.probeStarted, checksHeld.probeIndex = true, checksBefore
		}
		if probing && started == 0 {
			// Nothing was startable under the hold, so the probe found nothing to
			// probe with. That is said on the hold and the cooldown is restarted,
			// so a queue with nothing pullable is asked again once per cooldown
			// rather than once per poll — and it is not a landing, because nothing
			// landed. The session is still braked, and waits as one.
			s.recordNoProbe(&schedule, pull, readmodel.IdleLine(poll.passedOver(queue), len(occupied)))
			unprobed, stillHeld, err := pull.Intake.Held()
			if err != nil || !stillHeld {
				unprobed = hold
			}
			if !wait(pull, runstate.WatchBraked, account{reason: brakedReason(unprobed), running: running, mover: brakedMover(unprobed)}) {
				schedule.Stopped = ScheduleCancelled
				break
			}
			continue
		}
		if started > 0 || carrying || startedDocuments > 0 {
			// A run the provider accepted is the provider serving again, whatever
			// deadline it last named. Keeping the window would have the session go on
			// reporting itself held while it works, which is the false half of the same
			// misreading this exists to end.
			window = providerWindow{}
			if !probing {
				// A pull that filled some free slots and left others empty says why
				// about the ones it left, from what it passed over on the way; one
				// that filled every free slot clears whatever it said before.
				// The walk sees only the numbered slots it was given, so slots kept
				// back before it are counted here against what this pull found free
				// (fewerFilled). A probe of the checks and a limit on starts fill
				// fewer on purpose and say so elsewhere.
				left := freeAtPoll - filledByCarryOut - started - firedInWalk
				if checksProbing || (s.Limit > 0 && schedule.Chosen() >= s.Limit) {
					left = 0
				}
				session.emptySlots(fewerFilled(walkAccount(unfilledSlots(freeSlots, filled), queue, poll.passed, whyPassed, refused, heldProvider, startedNow),
					left, leftForReturned, readyLeft(queue, startedNow)))
			}
			if probing {
				// The line is still held: what started is the probe, and the session
				// says so rather than saying it is choosing again. The hold is read
				// back rather than remembered, because recording the probe changed it.
				if probed, held, err := pull.Intake.Held(); err == nil && held {
					session.enter(runstate.WatchBraked, account{reason: brakedReason(probed), running: running, mover: brakedMover(probed)})
				}
				continue
			}
			// A pass that started nothing from the queue and fired a decision is a pass
			// that started work, and it says which: the item it took is not in the
			// backlog counts beside it, so a line about the queue alone would report a
			// session that pulled nothing while a run of its own was starting.
			//
			// Every poll that fills a slot says how many it filled, of how many it
			// found free, and how many of its own runs were already going. That is
			// said on every such poll rather than only the first after a wait,
			// because a slot left empty beside a run in flight is what a reader of
			// this log has to be able to see.
			//
			// It also says which slots freed since the last poll and whose runs had
			// held them, because a slot another process's run freed is refilled here
			// with nothing of this session's having ended, and a reader who sees only
			// the count cannot tell where the room came from.
			// A document landing fills no developer slot, so it is said beside the
			// count rather than in it.
			slots := filledLine(filledByCarryOut+started, freeAtPoll, running-firedCarryOuts-startedDocuments-started)
			if started == 0 {
				what := "a triage decision the development manager recorded was carried out"
				switch {
				case startedDocuments > 0 && carrying:
					what = "a confirmed document that waited for a document landing to free was started, and " + what
				case startedDocuments > 0:
					what = "a confirmed document that waited for a document landing to free was started"
				}
				session.filled(fmt.Sprintf("%s; %s; nothing was pulled from a backlog of %d admitted, %d of them ready",
					slots, what, len(queue.Entries), queue.Ready()) + freedLine(freed))
				continue
			}
			session.filled(fmt.Sprintf("%s; %d item(s) pulled from a backlog of %d admitted, %d of them ready", slots, started, len(queue.Entries), queue.Ready()) + freedLine(freed))
			continue
		}
		// Nothing was startable this pull. With runs of ours still going, one of
		// them finishing changes the answer — it frees a slot, and it may close the
		// item something else was waiting on — so the pass waits rather than
		// concluding the queue is empty.
		if running == 0 && !s.Watching {
			schedule.Stopped = ScheduleDrained
			break
		}
		// What this poll actually found, rather than the bare fact that it started
		// nothing: the runs already going, the items passed over and why, the
		// conversation that has to act where one does, and the provider's usage
		// window where the answer is that nothing would be served anyway.
		//
		// The window is said the moment the session enters it rather than at some
		// later poll, because that is the whole of what makes it worth recording: an
		// account that arrived an hour into the wait would arrive after the watchdog
		// had already woken somebody over the silence.
		passed := poll.passedOver(queue)
		if leftForReturned > 0 && len(freeSlots) == 0 {
			pullSlots.say(pullSlots.ruleAccount("each free slot is left for a change the merge queue handed back, which is brought up to date ahead of fresh work"))
		} else {
			pullSlots.say(walkAccount(slotNumbers(freeSlots), queue, poll.passed, whyPassed, refused, heldProvider, startedNow))
		}
		said := account{
			reason:     readmodel.IdleLine(passed, len(occupied)),
			running:    len(occupied),
			executor:   readmodel.Carrier(passed),
			passedOver: passed,
		}
		if window.standing(s.now()) {
			said.window = window
			said.reason = windowReason(window, said.reason)
		}
		// A slot is free here — the pull got past the capacity check — so a watch
		// waits on the interval rather than on a run of its own: work that becomes
		// startable while that run goes, admitted, released, or no longer racing
		// anything, is started at the next poll. A drain waits on the completion,
		// because it is a command somebody is waiting on and a run ending is the
		// only thing that ends it.
		var waited bool
		if refused != "" {
			said.reason = refused
			waited = wait(pull, runstate.WatchBlocked, said)
		} else if s.Watching {
			waited = refill(pull, said)
		} else {
			waited = wait(pull, runstate.WatchIdle, said)
		}
		if !waited {
			schedule.Stopped = ScheduleCancelled
			break
		}
	}

	// Every run this pass started is waited out, including when the pass stopped
	// pulling because something failed or the context ended. A scheduler that
	// returned with runs still going would leave work in flight that nothing in
	// the schedule accounts for, which is the state this whole package exists to
	// keep the harness out of.
	//
	// A session restarting past its drain bound is the one exception, and only
	// for the runs it stopped: each records its stop and reports back within
	// seconds, and it is waited for so that what it recorded is on the schedule
	// and its stop is durable before the process is replaced. One that has not
	// reported back within the grace is named and left. Its process is gone, and
	// its own record is what the session that comes back reads, so the restart
	// does not wait on it.
	var grace <-chan time.Time
	if schedule.Stopped == ScheduleRedeployed && drain.boundReached && running > 0 {
		timer := time.NewTimer(s.stopGrace())
		defer timer.Stop()
		grace = timer.C
	}
collecting:
	for running > 0 {
		select {
		case done := <-completions:
			running--
			forgetStart(mine, schedule.Started[done.index].WorkItemID, done.index)
			settle(done)
		case <-grace:
			for id := range mine {
				schedule.Drain.Unreported = append(schedule.Drain.Unreported, id)
			}
			slices.Sort(schedule.Drain.Unreported)
			break collecting
		}
	}
	// And every firing it started, for the same reason: its pass is recorded by
	// the goroutine taking it, and what it cost is this session's spend. A
	// session restarting past its drain bound stops the firings still taking
	// their turns first, as it stopped its runs, so the restart waits only for
	// each to record itself as stopped for the restart rather than for its turns
	// to end.
	//
	// Its merge queue passes are not stopped with them: each is given a short
	// grace to end the step it is in, which ends it waiting, and only one still
	// going after that is stopped (endQueuePasses). Cut off part-way, a pass's
	// step fails on the cancellation, and that failure says nothing about the
	// queue.
	if schedule.Stopped == ScheduleRedeployed && drain.boundReached {
		stopPassesForRestart(&schedule, firings, RedeployDrain{At: s.now(), Bound: drain.limit, Since: drain.since, SessionID: s.SessionID})
		queuePasses.checks.close()
		s.endQueuePasses(&schedule, queuePasses, s.queueGrace())
	}
	s.collectFirings(&schedule, firings, &cadence, true)
	// A queue pass going round on its own ends at its next turn rather than
	// going round for as long as its queue waits.
	queuePasses.settle()
	s.collectQueuePasses(&schedule, queuePasses, true)
	// An intake query run makes at most a handful of calls, each bounded by the
	// call path's own time limit, so the session waits for those in flight.
	collectIntakeRuns(&schedule, intakeRuns, true)
	// An offer ends once its document step does, which waits out any document
	// landing run it started; that run is never cut off for a restart.
	collectDocumentOffers(&schedule, offers, true)
	drain.stop()
	if schedule.Stopped == ScheduleRedeployed && schedule.Drain != nil {
		schedule.Drain.RestartedAt = s.now()
	}
	// The last line, and whether it is an ending. A session stopping to be
	// restarted into the build deployed over it is waiting on nothing and nobody,
	// and a reader told otherwise is being handed the chore this exists to end.
	session.draining(drain.record(0))
	session.stop(stopping(schedule), schedule.Redeploying())
	return schedule, failure
}

// stopping is what the session's last recorded line says: why it stopped, and
// the detail behind it where the reason alone would not be actionable. A session
// that stopped because it could not price itself is read in a channel rather
// than in this process's terminal, so the run nothing could price has to travel
// with the reason rather than staying on a schedule nobody there sees.
//
// A session that stopped because the harness would not be read travels the same
// way and for a sharper reason: what tells an operator whether they are looking
// at a broken store or at one bad minute is how long it went on failing, and the
// reason alone says neither.
func stopping(schedule Schedule) string {
	switch {
	case schedule.Stopped == ScheduleSpendUnreadable && schedule.SpendProblem != "":
		return schedule.Stopped + ": " + schedule.SpendProblem
	case schedule.Stopped == ScheduleUnreadable && schedule.ReadFailure != "":
		return schedule.Stopped + ": " + schedule.ReadFailure
	case schedule.Stopped == ScheduleRedeployed && schedule.Drain != nil && schedule.Drain.BoundReached:
		// A restart made with runs stopped for it says so, and names them: the
		// session that comes back re-adopts them, and a reader of this line is
		// owed what that session is about to pick up. A bound that ran out over
		// nothing but promotions stopped nothing, and says that
		// instead.
		said := schedule.Stopped
		switch {
		case len(schedule.Drain.Stopped) > 0:
			said = fmt.Sprintf("%s; the drain bound of %s ran out with %d run(s) still going, which were stopped and preserved for the session that comes back: %s",
				said, schedule.Drain.Bound, len(schedule.Drain.Stopped), strings.Join(schedule.Drain.Stopped, ", "))
		case len(schedule.Drain.Landings) == 0 && len(schedule.Drain.ChecksWaited) == 0 && len(schedule.Drain.QueueChecksWaited) == 0 && len(schedule.Drain.PassesStopped) == 0:
			said = fmt.Sprintf("%s; the drain bound of %s ran out with only a run at its promotion still going, which was waited out rather than stopped",
				said, schedule.Drain.Bound)
			if late := schedule.Drain.LateSays(); late != "" {
				said += "; " + late
			}
			return said
		default:
			said = fmt.Sprintf("%s; the drain bound of %s ran out", said, schedule.Drain.Bound)
		}
		if len(schedule.Drain.QueueChecksWaited) > 0 {
			said += fmt.Sprintf("; the checks of the candidate in %d merge queue(s) were let finish rather than run again on the new build: %s",
				len(schedule.Drain.QueueChecksWaited), strings.Join(schedule.Drain.QueueChecksWaited, ", "))
		}
		if len(schedule.Drain.ChecksWaited) > 0 {
			said += fmt.Sprintf("; the check running in %d run(s) was let finish rather than started over on the new build, and each run stopped before its next check, keeping the results of the checks it had passed: %s",
				len(schedule.Drain.ChecksWaited), strings.Join(schedule.Drain.ChecksWaited, ", "))
		}
		if len(schedule.Drain.ChecksCut) > 0 {
			said += fmt.Sprintf("; the check running in %d run(s) was stopped part-way rather than waited for, because a developer slot was held by a run stopped for the restart, so that check runs again from its start on the new build: %s",
				len(schedule.Drain.ChecksCut), strings.Join(schedule.Drain.ChecksCut, ", "))
		}
		if len(schedule.Drain.Landings) > 0 {
			said += fmt.Sprintf("; the landing checks of %d run(s) that had already landed were stopped, so each landing is recorded as unverified: %s",
				len(schedule.Drain.Landings), strings.Join(schedule.Drain.Landings, ", "))
		}
		if len(schedule.Drain.Unreported) > 0 {
			said += fmt.Sprintf("; %d stopped run(s) had not reported back in the time a stop takes to record and were not waited for, so the session that comes back reads what each one's own record says: %s",
				len(schedule.Drain.Unreported), strings.Join(schedule.Drain.Unreported, ", "))
		}
		if len(schedule.Drain.PassesStopped) > 0 {
			said += fmt.Sprintf("; %d recurring pass(es) were stopped part-way and are taken again first by the session that comes back: %s",
				len(schedule.Drain.PassesStopped), strings.Join(schedule.Drain.PassesStopped, ", "))
		}
		if late := schedule.Drain.LateSays(); late != "" {
			said += "; " + late
		}
		return said
	}
	return schedule.Stopped
}

// readRetries is the run of harness readings that have failed with none
// succeeding between them: when the first of them was, how many there have been,
// and how long the next wait is.
//
// It is cleared by a pull that read everything it needed rather than by a single
// successful reading, because what the window measures is a store that has gone
// on being unreadable — a pull whose queue read succeeds and whose directive read
// fails is not a store that came back.
type readRetries struct {
	since    time.Time
	attempts int
	delay    time.Duration
	// failed marks the pull being made now as having had a reading fail, which is
	// what keeps a pull that failed from clearing itself at the top of the loop.
	failed bool
}

// cooling reports an item this pass has already started and should not start
// again. A drain never starts one twice at all. A watch starts one again when
// the item itself has changed, and not otherwise: what a failed start leaves
// behind is an item exactly as it was, and re-reading it will produce exactly
// the same failure until somebody edits the work, reprioritizes it, or unblocks
// what it depends on.
//
// It covers every item the session has started rather than only the starts that
// failed, and that is deliberate. The case it must not miss is the one that
// leaves an item pullable and unclaimed with nothing recorded anywhere — a run
// the operator's hold stopped before it claimed anything — where starting again
// produces the same non-result immediately and with no wait in between. Narrowed
// to failed starts, that case spins.
//
// A start refused by something outside the work is the exception: it is held
// for one poll interval, poll, and then tried again whatever the item says.
func (s Scheduler) cooling(tried map[string]attempt, item beads.WorkItem, poll time.Duration) bool {
	recorded, attempted := tried[item.ID]
	if !attempted {
		return false
	}
	if recorded.retryAtPoll {
		// The hold lasts one poll interval from the refusal, counted on the clock.
		// A poll that passes with nothing finishing also lifts it (forget), but a
		// session whose slots keep finishing runs sooner than that never sees such
		// a poll, so the clock is what makes the hold end in a busy session.
		return poll <= 0 || recorded.refusedAt.IsZero() || s.now().Before(recorded.refusedAt.Add(poll))
	}
	if !recorded.until.IsZero() {
		return s.now().Before(recorded.until)
	}
	return !s.Watching || recorded.fingerprint == fingerprint(item)
}

// attempt is one item this pass has already started: the item as it read when
// the start was made, what it is called, and what the exclusion it produced is
// for.
//
// The last two are carried rather than looked up because neither survives the
// start. A pull reads the queue afresh every interval and an item excluded by
// this session is one no later pull dispatches, so by the time anybody asks why,
// the only thing that still holds the answer is this.
type attempt struct {
	// retryAtPoll is a backoff for a start that attempted no work, and refusedAt
	// is when that start was refused, from which the backoff ends one poll
	// interval later (cooling).
	retryAtPoll bool
	refusedAt   time.Time
	fingerprint string
	title       string
	reason      string
	// until is when the exclusion lifts by itself, and zero for every exclusion
	// but one: a run the provider's usage window stopped, which is held until the
	// window resets and is then pulled again whatever became of the item.
	until time.Time
}

// forget releases starts the environment refused after a poll interval.
func forget(tried map[string]attempt) {
	for id, recorded := range tried {
		if recorded.retryAtPoll {
			delete(tried, id)
		}
	}
}

// refusedByTheMachine reports a failed start that the machine refused rather
// than the work failing, and says what refused it.
//
// It answers two ways, and it needs both. The first is what the refusal itself
// says: a step that refuses before the work is ever attempted marks its failure
// as the machine's, and that mark travels with the error. This is the half that
// covers what nothing here can see — a shell the sandbox will not spawn, a state
// store that will not open, an invariants directory that will not read — because
// the site that met the condition is the only place that knows the condition was
// not about the item. The second is asking the machine: where nothing declared
// anything, a start that failed over a checkout that is still refusing work was
// refused by that checkout, whatever else it looked like.
//
// Neither alone is the rule. A readiness read is blind to every way a machine can
// be unusable that leaves the repository clean, and it was the whole of this
// function once — which had a sandbox refusal recorded as the item's own failure,
// held out until somebody edited work that was never the problem, and counted
// toward a brake that then held intake over it. A declaration alone would miss a
// refusal raised outside the pipeline, which is why the probe stayed.
//
// A start that got as far as reserving already has its own durable record, so
// neither question is asked here. Its environmental classification comes from
// that record rather than from a later readiness read.
//
// A session that has been stopped is not asked at all. Every run it started sees
// the same cancellation, so a readiness read taken while it is unwinding reports
// the stop rather than the machine — and a session's last recorded line must not
// be an invented account of why it could not work.
func refusedByTheMachine(ctx context.Context, environment ScheduleEnvironment, done completed) (string, bool) {
	if done.err == nil || ctx.Err() != nil || strings.TrimSpace(done.outcome.RunID) != "" {
		return "", false
	}
	var refused EnvironmentRefusedError
	if errors.As(done.err, &refused) {
		return blockedReason(done.err), true
	}
	if _, environmental := environmentalCauseOf(done.err); environmental {
		return blockedReason(done.err), true
	}
	if environment == nil {
		return "", false
	}
	err := environment.ValidateReady(ctx)
	if err == nil {
		return "", false
	}
	return blockedReason(err), true
}

// blocked is what the machine refuses every run for, in the words the operator
// will read, and the empty string where it refuses nothing. A readiness that
// cannot be established at all is itself a refusal to choose under: a machine
// nothing can say is ready is not one to start work on.
func (p Pull) blocked(ctx context.Context) string {
	if p.Environment == nil {
		return ""
	}
	if err := p.Environment.ValidateReady(ctx); err != nil {
		return blockedReason(err)
	}
	return ""
}

// blockedReason is what a condition that refuses every run says: what cannot
// happen, what is causing it, and, for a dirty checkout, the move that ends it.
// A message that stops at the diagnosis leaves the reader where the silence did.
//
// The dirty checkout has its own sentence because it is the one this was written
// for and because the file is the whole of the remedy. It is looked for first and
// through whatever wrapped it, so the sentence an operator acts on is the same
// whether the refusal was declared by a pipeline step or found by the readiness
// read. Everything else is carried in the words of whatever refused — the
// condition it named where it named one — which is more useful than a paraphrase
// and is the only honest thing to say about a refusal nothing here anticipated.
func blockedReason(err error) string {
	var dirty gitworktree.PrimaryDirtyError
	if errors.As(err, &dirty) {
		return fmt.Sprintf("runs cannot start: uncommitted changes in the primary checkout (%s); commit or stash to release",
			singleLine(strings.Join(dirty.Paths, ", "), maxBlockedDetailBytes))
	}
	var refused EnvironmentRefusedError
	if errors.As(err, &refused) {
		// describe bounds the cause itself; bounding it again here is what would
		// spend the budget on the condition and cut the reason off the end.
		return "runs cannot start: " + refused.describe()
	}
	return "runs cannot start: " + singleLine(err.Error(), maxBlockedDetailBytes)
}

// usageWindowReset is when the provider's usage window that stopped a run
// resets, where that is what stopped it.
func usageWindowReset(outcome Outcome) (time.Time, bool) {
	if !stoppedByUsageWindow(outcome.Environmental) || outcome.Environmental.ResetsAt == nil {
		return time.Time{}, false
	}
	return outcome.Environmental.ResetsAt.UTC(), true
}

// unstartedAttempt reports a start that failed with no run behind it: the
// dispatch died before anything reserved a run, so the run store holds nothing
// about it and neither does anything built on the run store.
//
// It is the one failure in this loop that is invisible everywhere else. A run
// that fails after it is reserved has a record, and the sweep, the docket, the
// status surfaces and the stall alarm are all built on that record; this one has
// none, and until it was recorded the only trace it left was the item quietly
// dropping out of the session's own choosing.
func unstartedAttempt(started Started) bool {
	return started.Failure != "" && strings.TrimSpace(started.Outcome.RunID) == ""
}

// excludedBecause is what the exclusion this start made says about itself. It is
// derived once, as the start settles, rather than by whoever reads the exclusion
// later: the outcome is in hand here and nowhere afterwards.
func excludedBecause(started Started) string {
	if stoppedByUsageWindow(started.Outcome.Environmental) {
		return fmt.Sprintf("run %s was stopped by the provider's usage limit rather than by anything about the work, and its claim was released: %s; the development manager decides what happens to the run",
			started.Outcome.RunID, started.Outcome.Environmental.ResetSays())
	}
	switch {
	case started.heldForDesign, started.heldOnRemote, started.heldByNamedEpics, started.heldByKeptChange:
		return "this session chose it and did not start it: " + started.Declined
	case started.Declined != "":
		return "this session started it and the work went to another process: " + started.Declined
	case unstartedAttempt(started):
		return "this session tried it and the dispatch failed before any run was recorded: " + started.Failure
	case strings.TrimSpace(started.Outcome.RunID) == "":
		if started.Outcome.Paused {
			return "this session tried it and the dispatch stopped before a run was recorded; the work is paused and owed a continuation"
		}
		return "this session tried it and the dispatch returned without recording a run"
	case started.Failure != "":
		return fmt.Sprintf("run %s failed: %s", started.Outcome.RunID, started.Failure)
	case started.Outcome.Blocked:
		return fmt.Sprintf("run %s stopped on a durable blocker and its change is preserved", started.Outcome.RunID)
	case started.Outcome.Paused:
		return fmt.Sprintf("run %s is paused and owed a continuation", started.Outcome.RunID)
	default:
		return fmt.Sprintf("run %s ended %s", started.Outcome.RunID, started.Outcome.Status)
	}
}

// refusedOutsideTheWork is what an item says while it waits out a start that a
// check outside the work refused before any run was recorded: the settings check
// that did not answer, a machine refusing every start. It says first that
// nothing is held against the item, because that is what tells it apart from a
// start that failed on the item itself, which is held until the item changes.
func refusedOutsideTheWork(started Started) string {
	return "a check outside the work refused the start before any run was recorded, so nothing is held against the item and it is tried again once a poll interval has passed: " + started.Failure
}

// failedOnTheItem is the opening of what an item says while it is held for a
// start that failed before any run was recorded on something nothing marked as
// outside the work, which the session therefore holds against the item. It says
// how long the hold lasts, because that is what tells it apart from a start a
// check outside the work refused (refusedOutsideTheWork). It is kept short
// because the reason is cut to runstate.MaxPassedOverReasonBytes and the failure
// that follows it is what a reader most needs to see.
func failedOnTheItem(watching bool) string {
	const tried = "this session tried it and the dispatch failed before any run was recorded"
	if watching {
		return tried + "; held until the item changes"
	}
	return tried + "; not tried again in this pass"
}

// recordAttempt dockets one dispatch that never became a run, and reports what
// the exclusion behind it now says and what stopped the record where something
// did.
//
// The record is made where the failure happened because there is nowhere else it
// could be made from: no run was reserved, so no sweep will ever walk past this
// and re-derive it. A docket that refuses the write leaves the session's own
// account as the whole of what says the attempt happened, and says so rather
// than reading like a record that was made.
//
// What the exclusion says puts the record ahead of the failure, deliberately:
// the reason is cut to a line wherever it is read, and the failure is the half
// that is on the docket in full where the record was made — so where anything is
// lost to the cut it is the tail of something a reader can find, never the fact
// of whether they can.
func recordAttempt(docket ScheduleTriage, started Started, excluded attempt, watching bool) (string, string) {
	tried := failedOnTheItem(watching)
	if docket == nil {
		return tried + "; nothing was wired to record that durably, so this is the only account of it: " + started.Failure,
			fmt.Sprintf("the dispatch of %s failed before any run was recorded and nothing was wired to docket it, so nothing outside this session's log says it happened: %s",
				started.WorkItemID, started.Failure)
	}
	if _, err := docket.RecordUnstartedAttempt(UnstartedAttempt{
		WorkItemID:    started.WorkItemID,
		WorkItemTitle: excluded.title,
		// The selection this pass recorded, which is the reason that would have gone
		// onto the run record had one been written.
		SelectedBecause: started.Reason,
		Failure:         started.Failure,
		// A drain excludes it for the rest of a pass that is about to end anyway; a
		// watch excludes it until somebody edits the item, which is the state worth
		// putting in front of a person.
		ExcludedForTheSession: watching,
	}); err != nil {
		return tried + "; it could not be recorded on the docket, so this is the only account of it: " + started.Failure,
			fmt.Sprintf("record that the dispatch of %s never became a run: %v", started.WorkItemID, err)
	}
	return tried + "; it is on the development manager's docket: " + started.Failure, ""
}

// fingerprint is what "something about the item changed" means: every part of
// the item a person steers with — what the work says, what it is for, where it
// sits in the queue, what it waits on — and the notes, which is where the
// harness records what became of a run.
//
// The notes are the half that is not obvious, and they are what makes the
// ordinary recovery work. A run that stops on a blocker takes the item out of
// the ready queue and writes the blocker into its notes; a development manager
// who then unblocks it without editing anything leaves every other field exactly
// as this session first read it, and a fingerprint that ignored the notes would
// have the session refusing to pull work somebody had just deliberately
// released. Reading them costs the guard nothing, because the one case it exists
// for — a start that fails before a run claims anything — writes to the tracker
// not at all: the harness only ever appends to the notes of an item it has
// claimed, blocked, or closed, and none of those is an item still sitting
// pullable in the queue. A change that made the harness write to a pullable
// item's notes would put that spin back.
func fingerprint(item beads.WorkItem) string {
	parts := []string{
		item.Status,
		fmt.Sprint(item.Priority),
		item.Title,
		item.Description,
		item.Design,
		item.AcceptanceCriteria,
		item.Notes,
		item.Assignee,
		item.Parent,
	}
	// A dependency is named rather than counted, because one swapped for another
	// is a different piece of work with the same arithmetic.
	for _, dependency := range item.Dependencies {
		parts = append(parts, dependency.ID, dependency.Type)
	}
	return strings.Join(parts, "\x00")
}

// brake holds intake because runs kept blocking with nothing landing between
// them, and summons the development manager to decide what happens to it. What
// it places is the operator's own switch, which is deliberate: an operator
// arriving at a stopped line finds one thing to understand and one thing to
// lift, rather than a second mechanism that stops work in a way only this
// package knows how to undo.
// What it records as the reason is the cause alone — who placed it is the
// holder beside it — because every surface that prints a hold composes those
// two itself, and a reason that also named the holder is what stacked three
// accounts of one hold into a line nobody could read. The runs that blocked
// ride the hold's own record, which is what the summons puts in front of her.
func (s Scheduler) brake(ctx context.Context, schedule *Schedule, firings *recurringFirings, pull Pull, session *watchSession, running, blocked int, storm []runstate.BrakeBlockedRun) {
	reason := fmt.Sprintf("%d run(s) blocked in a row with nothing landing between them, which is the configured brake at %d",
		blocked, pull.BlockedRunsBeforeIntakeHold)
	if pull.Brake == nil {
		schedule.BrakeProblem = fmt.Sprintf(
			"runs kept blocking and nothing was wired to hold intake, so the line was left choosing work: %s", reason)
		return
	}
	at := s.now().UTC()
	trip := runstate.IntakeBrake{Blocked: storm, CooldownEndsAt: at.Add(pull.BrakeCooldown), CycleBound: pull.BrakeEscalationCycles}
	held, err := pull.Brake.Brake(trip, reason, at)
	if err != nil {
		schedule.BrakeProblem = fmt.Sprintf("intake could not be held after %d run(s) blocked in a row, so the line is still choosing work: %v", blocked, err)
		return
	}
	// Holding what is already held leaves the hold that was there, so this is
	// this session's brake only when this call is what placed it. A pass that
	// took an operator's standing hold for its own would report the line as
	// braked to a reader whose queue was stopped for an entirely different
	// reason — and would summon the development manager over a hold that is
	// the operator's to lift.
	if !held.HeldAt.Equal(at) || held.HeldBy != runstate.IntakeHolderBrake {
		return
	}
	schedule.Braked = &held
	// The trip is said before the summons is made, so the log carries the line
	// stopping — which is what a channel wakes somebody over — whether or not
	// her turn releases it a moment later.
	session.enter(runstate.WatchBraked, account{reason: brakedReason(held), running: running, mover: brakedMover(held)})
	s.summon(ctx, schedule, firings, pull.Brake, pull.Summons, held)
}

// summon puts the brake's hold in front of the development manager at once,
// and writes onto the hold whether it reached her. Nothing here waits on the
// answer: what she decides is written by her conversation onto the same
// record, and the next poll reads it there.
//
// A summons that could not be made is recorded on the hold and does not stop
// anything. The cooldown is what makes that safe: a hold she was never asked
// about is probed by the harness exactly as one she left undecided, so the line
// is released or kept on evidence either way, and what is lost is her judgment
// rather than the release.
//
// A summons is a turn in the development manager's conversation, so it is
// taken where the recurring firings take theirs: beside the pull, holding her
// conversation until it ends, so the watch goes on pulling while she answers
// and no firing of hers is claimed into the conversation meanwhile; see
// launchTurn. One that finds a pass of hers, or any other turn of this
// session's, still taking turns there is not made into it: the summons claims
// her task's firing before it asks her anything, and a turn the conversation is
// held for would be refused after that claim, spending it on a failed firing
// and leaving the hold to the cooldown's probe for nothing. It waits instead,
// and is made at the first pull after that turn ends while the brake's hold
// still stands; see summonWaiting. While it waits or is being taken the brake
// probes nothing on the cooldown alone; see workBrake.
func (s Scheduler) summon(ctx context.Context, schedule *Schedule, firings *recurringFirings, brake ScheduleBrake, summons ScheduleSummons, held runstate.IntakeHold) {
	if brake == nil {
		return
	}
	if summons == nil {
		s.summoned(schedule, brake, false, Fired{}, nil, s.now())
		return
	}
	if firings == nil {
		fired, err := summons.Summon(ctx, BrakeSummons{Hold: held})
		s.summoned(schedule, brake, true, fired, err, s.now())
		return
	}
	conversation := roleConversationKey(domain.RoleDevelopmentManager)
	if _, busy := firings.inFlight[conversation]; busy {
		firings.summoning = &waitingSummons{brake: brake, summons: summons}
		return
	}
	// One that may not start takes no conversation and writes nothing on the
	// hold; it waits, and summonWaiting makes it again at each pull while the
	// hold stands.
	if asking, asks := summons.(summonsAsking); asks && asking.MaySummon(BrakeSummons{Hold: held}) != nil {
		firings.summoning = &waitingSummons{brake: brake, summons: summons}
		return
	}
	firings.launchTurn(StartedFiring{Task: summonsTask, Role: domain.RoleDevelopmentManager, Conversation: conversation},
		func(ctx context.Context) func(*Schedule) {
			fired, err := summons.Summon(ctx, BrakeSummons{Hold: held})
			at := s.now()
			return func(schedule *Schedule) {
				// Refused between the two times it is asked.
				if errors.Is(err, ErrSummonsOutsideNamedEpics) {
					firings.summoning = &waitingSummons{brake: brake, summons: summons}
					return
				}
				s.summoned(schedule, brake, true, fired, err, at)
			}
		}, s.now)
}

// summoned writes what one summons came to onto the schedule and the hold, at
// the moment its turn ended. It is written on the session's goroutine, once the
// summons is collected.
func (s Scheduler) summoned(schedule *Schedule, brake ScheduleBrake, wired bool, fired Fired, err error, ended time.Time) {
	var problem string
	if !wired {
		problem = "nothing was wired to summon the development manager, so the hold is decided by the cooldown's probe rather than by her"
	} else {
		// What the summons cost is the session's spend, exactly as a firing's is
		// and for the same reason.
		schedule.SpentUSD += fired.CostUSD
		switch {
		case err != nil:
			problem = fmt.Sprintf("the development manager could not be summoned, so the hold is decided by the cooldown's probe rather than by her: %v", err)
		case fired.Turns == 0:
			problem = fmt.Sprintf("the summons did not reach the development manager, so the hold is decided by the cooldown's probe rather than by her: %s", fired.Problem)
			schedule.Fired = append(schedule.Fired, fired)
		default:
			schedule.Fired = append(schedule.Fired, fired)
		}
	}
	at := ended.UTC()
	// A hold lifted while her turn was being taken — by her own decision, or by
	// `yoyo release` — has no record to write onto, and that is not a failure:
	// the summons did what it was for.
	if _, err := brake.ReviseBrake(func(trip *runstate.IntakeBrake) error {
		if problem != "" {
			trip.SummonProblem = runstate.BoundBrakeText(problem)
			return nil
		}
		trip.SummonedAt = &at
		trip.SummonProblem = ""
		return nil
	}); err != nil && !errors.Is(err, runstate.ErrNoBrakeHold) {
		problem = appendProblem(problem, fmt.Sprintf("and whether the development manager was summoned could not be recorded on the hold: %v", err))
	}
	if problem != "" {
		schedule.BrakeProblem = appendProblem(schedule.BrakeProblem, problem)
	}
}

// What one poll under the brake's hold does.
type brakeAction int

const (
	// brakeWaiting is the hold standing: the development manager deciding, a
	// probe in flight, or the hold escalated to the Lead Product Manager. The session waits
	// as it always did under a held intake.
	brakeWaiting brakeAction = iota
	// brakeReleased is the hold lifted by this poll, on her decision to release
	// it. The session chooses work again at once.
	brakeReleased
	// brakeProbing is a probe due: on her decision, or on the cooldown running
	// out with none. The poll chooses one item and starts it under the hold.
	brakeProbing
)

// workBrake reads what the brake's own record says to do about its hold on
// this poll. The operator's hold, and a brake hold from before the brake
// worked its own holds, are waited on: nothing here decides about a hold the
// harness did not place, and nothing here revises a record it did not write.
//
// A probe another process recorded in flight and no process is running is a
// session that died holding it — a harness restart, most often. It is settled
// here as a probe that ended without a record, which is not a landing and not a
// blocking: the session going away is a stop from outside the work, so it is
// not a cycle. The next probe still waits a cooldown, because no probe ending
// makes the next one due at once (settleProbe).
//
// While a summons of hers is being taken, or waits for her conversation, the
// cooldown running out probes nothing: the summons is how she is asked, and a
// cooldown of zero waits for her summoned turn and no longer. A probe she
// decided on is made whatever else is in flight.
func (s Scheduler) workBrake(schedule *Schedule, pull Pull, hold runstate.IntakeHold, mine map[string]int, summoning bool) brakeAction {
	if !hold.Braked() || pull.Brake == nil {
		return brakeWaiting
	}
	trip := *hold.Brake
	now := s.now().UTC()
	// Her release is read ahead of an escalation because the two can stand
	// together: a hold the harness escalated at the bound is still hers to
	// release if she finds the line is fine, and that release must not wait on
	// the operator the harness handed it to.
	switch {
	case trip.Decision == runstate.BrakeDecisionRelease:
		by := "the harness, on the development manager's decision to release it"
		if decidedBy := strings.TrimSpace(trip.DecidedBy); decidedBy != "" {
			by += " (" + decidedBy + ")"
		}
		if _, released, err := pull.Brake.ReleaseBrake(by, now); err != nil {
			schedule.BrakeProblem = appendProblem(schedule.BrakeProblem, fmt.Sprintf(
				"the development manager decided to release the brake's hold and it could not be lifted: %v", err))
			return brakeWaiting
		} else if released {
			schedule.Released = append(schedule.Released, BrakeRelease{
				At:     now,
				Reason: "the development manager decided to release it: " + singleLine(trip.DecisionReason, maxScheduleReasonBytes),
			})
		}
		return brakeReleased
	case trip.Escalated():
		return brakeWaiting
	case trip.Probing():
		if _, ours := mine[trip.Probe.WorkItemID]; ours {
			return brakeWaiting
		}
		occupied, err := occupiedItems(pull.Runs)
		if err != nil {
			return brakeWaiting
		}
		if _, running := occupied[trip.Probe.WorkItemID]; running {
			return brakeWaiting
		}
		s.settleLostProbe(schedule, pull, now)
		return brakeWaiting
	case trip.ProbeDue(now) && (trip.Decision == runstate.BrakeDecisionProbe || !summoning):
		return brakeProbing
	default:
		return brakeWaiting
	}
}

// settleLostProbe closes a probe whose session died before its ending was
// written: the record says a probe is in flight, and nothing is running it. The
// next probe is due a cooldown from now, as after any probe that decided
// nothing.
func (s Scheduler) settleLostProbe(schedule *Schedule, pull Pull, now time.Time) {
	if _, err := pull.Brake.ReviseBrake(func(trip *runstate.IntakeBrake) error {
		if trip.Probe == nil || !trip.Probe.InFlight() {
			return nil
		}
		ended := now
		trip.Probe.EndedAt = &ended
		trip.Probe.Reason = "its ending was never recorded, and no run of it is in flight; the session that started it went away holding it, which decides nothing about the line, so another probe starts once the usual wait between probes has passed"
		if trip.Decision == runstate.BrakeDecisionProbe {
			trip.Decision = ""
			trip.DecidedAt = nil
		}
		trip.CooldownEndsAt = now.Add(pull.BrakeCooldown)
		return nil
	}); err != nil {
		schedule.BrakeProblem = appendProblem(schedule.BrakeProblem, fmt.Sprintf(
			"a probe nothing is running could not be settled on the hold: %v", err))
	}
}

// recordProbe names the item about to be started as the brake's probe on the
// hold's own record, and reports whether it was recorded. The record is what
// the pipeline reads to let the run through the hold, so a record that will
// not take it is a probe that does not start. recovers is the run of the hold's
// earlier test run where the probe carries out a decided recovery of it, and
// empty for a probe chosen from the queue.
func (s Scheduler) recordProbe(schedule *Schedule, pull Pull, workItemID, recovers string) bool {
	now := s.now().UTC()
	if _, err := pull.Brake.ReviseBrake(func(trip *runstate.IntakeBrake) error {
		trip.Probe = &runstate.IntakeProbe{WorkItemID: workItemID, StartedAt: now, Recovers: recovers}
		trip.Probes++
		// A decision on a probe is carried out by this, and cleared so the next
		// poll does not read it as a second probe owed.
		if trip.Decision == runstate.BrakeDecisionProbe {
			trip.Decision = ""
			trip.DecidedAt = nil
		}
		return nil
	}); err != nil {
		schedule.BrakeProblem = appendProblem(schedule.BrakeProblem, fmt.Sprintf(
			"the probe run of %s could not be recorded on the hold, so it was not started: %v", workItemID, err))
		return false
	}
	return true
}

// testRunRecovery is the decided recovery of the hold's own test run that this
// pull starts as the hold's probe, where one is outstanding: the oldest repair
// or re-run the development manager decided about the run the hold's last probe
// ran. One whose item has a run going is not startable beside it and is left
// for the pull after that run ends. What could be read is searched even where
// part of the reading failed; the failure is said on the pass by the carry-out
// reading this pull already made, and a pull that finds none probes from the
// queue as it always did.
func (s Scheduler) testRunRecovery(pull Pull, hold runstate.IntakeHold, occupied map[string]runstate.State) (CarryOutTask, bool) {
	if pull.CarryOut == nil || !hold.Braked() {
		return CarryOutTask{}, false
	}
	outstanding, _ := pull.CarryOut.Outstanding()
	slices.SortStableFunc(outstanding, func(a, b CarryOutTask) int {
		return a.DecidedAt.Compare(b.DecidedAt)
	})
	for _, task := range outstanding {
		if !decidedRecovery(task.Decision) || !hold.Brake.TestRun(task.RunID) {
			continue
		}
		if _, busy := occupied[task.WorkItemID]; busy {
			continue
		}
		return task, true
	}
	return CarryOutTask{}, false
}

// settleRefusedRecovery closes a probe that was to carry out a decided recovery
// of the hold's test run and that the recovery's own action declined to start.
// Nothing ran, so it decides nothing about the line; the record keeps the run it
// was recovering, so the hold's next start goes to the same recovery, and that
// start waits the cooldown as after any probe that decided nothing, so a refusal
// that stands is not asked again on every poll.
func (s Scheduler) settleRefusedRecovery(schedule *Schedule, brake ScheduleBrake, cooldown time.Duration, started Started) {
	if brake == nil {
		return
	}
	now := s.now().UTC()
	if _, err := brake.ReviseBrake(func(trip *runstate.IntakeBrake) error {
		if trip.Probe == nil || !trip.Probe.InFlight() || trip.Probe.WorkItemID != started.WorkItemID {
			return nil
		}
		trip.Probe.EndedAt = &now
		trip.Probe.Reason = runstate.BoundBrakeText(fmt.Sprintf("the decided recovery of run %s could not be started, which decides nothing about the line, so the hold's next start goes to it again once the usual wait between probes has passed: %s",
			trip.Probe.Recovers, started.Declined))
		if trip.Decision == runstate.BrakeDecisionProbe {
			trip.Decision = ""
			trip.DecidedAt = nil
		}
		trip.CooldownEndsAt = now.Add(cooldown)
		return nil
	}); err != nil && !errors.Is(err, runstate.ErrNoBrakeHold) {
		schedule.BrakeProblem = appendProblem(schedule.BrakeProblem, fmt.Sprintf(
			"the probe that was to recover the hold's test run, and could not start, could not be settled on the hold: %v", err))
	}
}

// recordNoProbe says on the hold that a probe was due and nothing was startable,
// and restarts the cooldown so the question is asked again once per cooldown.
func (s Scheduler) recordNoProbe(schedule *Schedule, pull Pull, found string) {
	now := s.now().UTC()
	if _, err := pull.Brake.ReviseBrake(func(trip *runstate.IntakeBrake) error {
		if trip.Decision == runstate.BrakeDecisionProbe {
			trip.Decision = ""
			trip.DecidedAt = nil
		}
		trip.CooldownEndsAt = now.Add(pull.BrakeCooldown)
		return nil
	}); err != nil {
		schedule.BrakeProblem = appendProblem(schedule.BrakeProblem, fmt.Sprintf(
			"a probe was due and nothing was startable, and the cooldown could not be restarted on the hold: %v", err))
	}
	schedule.BrakeProblem = appendProblem(schedule.BrakeProblem, fmt.Sprintf(
		"a probe run was due and nothing was startable under the hold, so none was made and the cooldown was restarted: %s", found))
}

// settleProbe decides the hold on what became of the probe. A landing releases
// it: the line is fine. A blocking keeps it, restarts the cooldown, and puts the
// question to the development manager again with the probe's own stoppage in
// front of her — so a machine that is still broken is probed once per cooldown
// and decided by her each time, rather than by nobody. Every other ending — the
// work going to another process, the run parked on the provider, the
// environment stopping it — is a verdict on nothing, and leaves the cooldown to
// ask again.
//
// The blocking is also the one place the loop is counted, because a blocked
// probe is what makes a cycle: it is what summons her again and starts another
// cooldown. The cycle that reaches the bound is not summoned over. The harness
// escalates the hold to the Lead Product Manager instead, on its own record,
// and the sink tells the operator so once, directly — a loop that costs one of her turns and one
// run per cooldown must not go round all night on a machine that stays broken,
// with nothing getting louder because the one role who could escalate it has
// not.
func (s Scheduler) settleProbe(ctx context.Context, schedule *Schedule, firings *recurringFirings, brake ScheduleBrake, summons ScheduleSummons, cooldown time.Duration, cycleBound int, started Started) {
	if brake == nil {
		return
	}
	now := s.now().UTC()
	// revise rewrites the probe on the hold's record and reports what stopped
	// it, except a hold lifted while the probe ran — by the development
	// manager's decision, or by `yoyo release` — which has no record to write
	// onto and is not a failure: the probe was a run like any other, and the
	// hold it was for is gone.
	revise := func(what string, change func(*runstate.IntakeBrake)) (runstate.IntakeHold, bool) {
		revised, err := brake.ReviseBrake(func(trip *runstate.IntakeBrake) error {
			if trip.Probe == nil {
				trip.Probe = &runstate.IntakeProbe{WorkItemID: started.WorkItemID, StartedAt: now}
			}
			change(trip)
			return nil
		})
		switch {
		case errors.Is(err, runstate.ErrNoBrakeHold):
			return revised, false
		case err != nil:
			schedule.BrakeProblem = appendProblem(schedule.BrakeProblem, fmt.Sprintf("%s could not be recorded on the hold: %v", what, err))
			return revised, false
		}
		return revised, true
	}
	switch {
	case started.Declined != "":
		// Another process took the item, so the probe never ran. The record is
		// cleared rather than settled, and the next poll makes another.
		revise("the declined probe", func(trip *runstate.IntakeBrake) { trip.Probe = nil })
	case started.landed():
		revise("the landed probe", func(trip *runstate.IntakeBrake) {
			trip.Probe.EndedAt = &now
			trip.Probe.RunID = started.Outcome.RunID
			trip.Probe.Landed = true
		})
		if _, released, err := brake.ReleaseBrake(fmt.Sprintf("the harness, because the probe run%s of %s landed", namedRun(started.Outcome.RunID), started.WorkItemID), now); err != nil {
			schedule.BrakeProblem = appendProblem(schedule.BrakeProblem, fmt.Sprintf(
				"the probe run of %s landed and the brake's hold could not be lifted: %v", started.WorkItemID, err))
		} else if released {
			schedule.Released = append(schedule.Released, BrakeRelease{
				At:     now,
				Reason: fmt.Sprintf("the probe run%s of %s landed", namedRun(started.Outcome.RunID), started.WorkItemID),
			})
		}
	case started.blockedRun() && !started.environmental && !started.providerAway():
		revised, recorded := revise("the blocked probe", func(trip *runstate.IntakeBrake) {
			trip.Probe.EndedAt = &now
			trip.Probe.RunID = started.Outcome.RunID
			trip.Probe.Blocked = true
			trip.Probe.Reason = runstate.BoundBrakeText(started.blockedEntry().Reason)
			trip.Decision, trip.DecidedAt, trip.DecidedBy, trip.DecisionReason = "", nil, "", ""
			trip.SummonedAt, trip.SummonProblem = nil, ""
			trip.Cycles++
			// The bound is the pull's, re-read like the cooldown beside it, so an
			// operator who tightens it under a standing loop is heard at the next
			// probe rather than at the next trip.
			trip.CycleBound = cycleBound
			if trip.CycleBoundReached() {
				trip.Escalation = &runstate.BrakeEscalation{
					At:     now,
					Cycles: trip.Cycles,
					Probe:  started.WorkItemID,
					Reason: trip.Probe.Reason,
				}
				return
			}
			trip.CooldownEndsAt = now.Add(cooldown)
		})
		if !recorded {
			return
		}
		if revised.Brake != nil && revised.Brake.EscalatedByHarness() {
			schedule.BrakeEscalated = revised.Brake.Escalation
			return
		}
		s.summon(ctx, schedule, firings, brake, summons, revised)
	case started.endedOutsideTheWork():
		// Something outside the work stopped the probe — a move to a new build, a
		// login the provider refused, the environment, a stop the operator or the
		// development manager asked for — so it says nothing about whether the
		// line is fine: it spends no cycle and summons nobody. The next probe still waits the cooldown, as after any other
		// probe that decided nothing. Making it due at once would let a stop that
		// keeps recurring, or one sorted outside the work by mistake, start
		// probes back to back with no limit (stopped-runs-design,
		// section 4, on what the hold on new work counts); a decision of hers to probe is spent on this one for
		// the same reason.
		revise("the probe's ending", func(trip *runstate.IntakeBrake) {
			trip.Probe.EndedAt = &now
			trip.Probe.RunID = started.Outcome.RunID
			trip.Probe.Reason = runstate.BoundBrakeText("it was stopped by something outside the work, which decides nothing about the line, so another probe starts once the usual wait between probes has passed: " + started.ending())
			if trip.Decision == runstate.BrakeDecisionProbe {
				trip.Decision = ""
				trip.DecidedAt = nil
			}
			trip.CooldownEndsAt = now.Add(cooldown)
		})
	default:
		revise("the probe's ending", func(trip *runstate.IntakeBrake) {
			trip.Probe.EndedAt = &now
			trip.Probe.RunID = started.Outcome.RunID
			trip.Probe.Reason = runstate.BoundBrakeText("it ended neither landed nor blocked, which decides nothing about the line: " + started.ending())
			if trip.Decision == runstate.BrakeDecisionProbe {
				trip.Decision = ""
				trip.DecidedAt = nil
			}
			trip.CooldownEndsAt = now.Add(cooldown)
		})
	}
}

// namedRun is " <run id>" where the run recorded one and nothing otherwise, so
// a sentence about a run the record does not name does not carry a hole.
func namedRun(runID string) string {
	if strings.TrimSpace(runID) == "" {
		return ""
	}
	return " " + strings.TrimSpace(runID)
}

// BrakeRelease is one release of the brake's own hold this session made, and
// why.
type BrakeRelease struct {
	At     time.Time `json:"at"`
	Reason string    `json:"reason"`
}

// landed reports a run whose work reached the target branch, which is the one
// ending of a probe that says the line is fine.
func (s Started) landed() bool {
	return s.Failure == "" && s.Declined == "" && !s.Outcome.Blocked && !s.Outcome.Paused &&
		s.Outcome.Status == runstate.StatusSucceeded
}

// ending is one line saying how a run that neither landed nor blocked ended.
func (s Started) ending() string {
	switch {
	case s.Failure != "":
		return s.Failure
	case s.Outcome.Paused:
		return "the run is paused and owed a continuation"
	default:
		return fmt.Sprintf("the run ended %s", s.Outcome.Status)
	}
}

// blockedEntry is this run as the brake's record names it: the run, the item,
// and the reason it blocked in the run's own words.
func (s Started) blockedEntry() runstate.BrakeBlockedRun {
	reason := s.Failure
	if strings.TrimSpace(reason) == "" {
		reason = s.Outcome.Failure
	}
	if strings.TrimSpace(reason) == "" && s.Outcome.ReviewDecision != "" {
		reason = fmt.Sprintf("independent review ended %s: %s", s.Outcome.ReviewDecision, s.Outcome.ReviewSummary)
	}
	if strings.TrimSpace(reason) == "" {
		reason = "stopped on a durable blocker the run recorded on the item"
	}
	return runstate.BrakeBlockedRun{
		RunID:      strings.TrimSpace(s.Outcome.RunID),
		WorkItemID: s.WorkItemID,
		Reason:     runstate.BoundBrakeText(reason),
	}
}

// probeReason is the recorded reason the brake's probe exists: that it is the
// probe, whose hold it runs under, and the selection the queue would have made
// anyway, so the run's own account says why this item and not another.
func probeReason(hold runstate.IntakeHold, selected string) string {
	return fmt.Sprintf("the intake brake's probe run: intake is held since %s (%s), and this is the one run started under it to find out whether the line is fine — a landing reopens intake, a blocking keeps it held. %s",
		hold.HeldAt.UTC().Format(time.RFC3339), hold.Says(), selected)
}

// providerAway reads whether the provider is answering nobody, and reports the
// outage where one stands. A pull wired without the record reads none, and a
// record that cannot be read is said on the schedule and read past: a session
// that stopped choosing work because it could not open one file would be a
// worse failure than dispatching into a refusal.
//
// The two causes are asked about differently, because what ends them is
// different. A login whose provider the outage names, in a session wired with
// the check runner, waits on its follow-up and is asked about by that runner
// alone (loginFollowUp in followups.go). Otherwise a login is asked about cheaply — the provider's own availability
// check reads its local record of being signed in — so while that stands the
// session asks at every pull and clears the outage the moment the answer is
// yes. Nothing cheaper than an invocation says whether the network is back, so
// a provider nobody can reach is left the probe interval and then pulled into
// again: the dispatch is the probe, and a run it starts waits on its own if the
// answer is still no.
//
// A provider's program that cannot be found is asked about at every pull too,
// as cheaply: the availability check looks for the program again, on the
// search path and in the usual install folders, and runs its version check.
// The moment it is found the outage is cleared and the third value says so in
// a sentence the session records, so work resumes without a restart and the
// status line says why.
func (s Scheduler) providerAway(ctx context.Context, schedule *Schedule, pull Pull) (runstate.ProviderOutage, bool, string) {
	if pull.Outages == nil {
		return runstate.ProviderOutage{}, false, ""
	}
	outage, standing, err := pull.Outages.Standing()
	if err != nil {
		schedule.OutageProblem = fmt.Sprintf("whether the provider is answering could not be read, so the pull was made as though it were: %v", err)
		return runstate.ProviderOutage{}, false, ""
	}
	if !standing {
		schedule.ProviderOutage = nil
		return runstate.ProviderOutage{}, false, ""
	}
	// Only the provider the pull can ask is asked: the developer's. A missing
	// program of another provider is never cleared on the developer's program
	// being found; it is left the probe interval, below, and the next attempt
	// that needs it finds it or confirms it missing.
	asksMissing := outage.Provider == "" || pull.DeveloperProvider == "" || outage.Provider == pull.DeveloperProvider
	if outage.Cause == domain.ProviderProgramMissing && pull.Provider != nil && asksMissing {
		availability, err := pull.Provider.CheckAvailability(ctx)
		if err == nil && availability.Installed {
			if _, _, err := pull.Outages.Clear(); err != nil {
				schedule.OutageProblem = fmt.Sprintf("the provider's program was found again and the outage could not be cleared: %v", err)
			}
			schedule.ProviderOutage = nil
			return runstate.ProviderOutage{}, false, programFound(outage, availability, s.now())
		}
		schedule.ProviderOutage = &outage
		return outage, true, ""
	}
	// A lapsed login the check runner can ask about is its to re-check: the
	// outage waits on its follow-up and asks the provider nothing itself.
	if waiting, followed := s.loginFollowUp(schedule, outage, pull); followed {
		schedule.ProviderOutage = &outage
		return waiting, true, ""
	}
	if outage.Cause == domain.ProviderUnauthenticated && pull.Provider != nil {
		if loginAskedWithoutARunner(ctx, pull.Provider) {
			if _, _, err := pull.Outages.Clear(); err != nil {
				schedule.OutageProblem = fmt.Sprintf("the provider is logged in again and the outage could not be cleared: %v", err)
			}
			schedule.ProviderOutage = nil
			return runstate.ProviderOutage{}, false, ""
		}
		schedule.ProviderOutage = &outage
		return outage, true, ""
	}
	// A provider nobody can reach, or a login nothing here can ask about: the
	// pull is the probe, once the interval has passed since the provider was
	// last met refusing.
	if !s.now().Before(outage.LastSeen.Add(pull.OutageProbe)) {
		schedule.ProviderOutage = nil
		return runstate.ProviderOutage{}, false, ""
	}
	schedule.ProviderOutage = &outage
	return outage, true, ""
}

// programFound is the sentence the session records when a provider's program
// that could not be found is found again: which program, where, and that work
// is being started again.
func programFound(outage runstate.ProviderOutage, availability backend.Availability, now time.Time) string {
	program := "the provider's program"
	if outage.Provider != "" {
		program = "the " + string(outage.Provider) + " program"
	}
	where := ""
	if path := strings.TrimSpace(availability.Path); path != "" {
		where = " at " + path
	}
	return fmt.Sprintf("runs are being started again: the harness found %s%s at %s, after it could not be found since %s",
		program, where, localTime(now), localTime(outage.Since))
}

// recordedWindow is a usage window the durable record says is closed over
// every developer model: the window itself, and what the session says it found.
type recordedWindow struct {
	window providerWindow
	found  string
}

// usageWindow reads whether a recorded usage limit with a reset still to come
// covers the model every developer's turn ends on, and reports the window where
// one stands.
//
// It is the same reading the capacity hold takes of the same two records — the
// usage-limit log and the runs parked on a limit — narrowed to the developer's
// endpoints, and narrowed to refusals the provider named a reset for: a limit
// with no reset is the unknown-reset probe's business, and a dispatch is how
// that one is asked about. An endpoint whose turn can end on a model the record
// does not refuse is one a run could be served on, so a single such endpoint
// holds nothing.
//
// A third record is read beside those two: the runs the window ended rather
// than parked, because the reset lay past what a run may wait. Such a run is
// finished, its claim given back, and its record is the only durable account of
// the window — so a reading without it pulled a fresh item into the same
// refusal at every pull, and a restarted session did the same from its first.
// See readmodel.WindowStoppedRunRefusals.
//
// Where the window closes some developer models and not every one, nothing
// stands for the whole pull, and what is returned instead is every window the
// records hold (readmodel.ReadCapacityWindows): an item whose run would ask
// only for closed models is passed over by itself, keeping its place in the
// order (see windowFor). Those windows include the refusals that named no
// reset, which hold their models until the next paced probe, and the
// account-wide limits, which close every developer model of their provider.
//
// A pull wired without the endpoints reads none, and a record that cannot be
// read is said on the schedule and read past, for the reason the outage reading
// gives: a session that stopped choosing work because it could not open one
// file would be a worse failure than dispatching into a refusal.
func (s Scheduler) usageWindow(schedule *Schedule, pull Pull) (recordedWindow, readmodel.CapacityWindows, bool) {
	schedule.UsageWindowResetsAt = nil
	if len(pull.Developers) == 0 || (pull.UsageLimits == nil && pull.Stoppages == nil) {
		return recordedWindow{}, readmodel.CapacityWindows{}, false
	}
	var refusals []runstate.UsageLimitExhaustion
	if pull.UsageLimits != nil {
		listed, err := pull.UsageLimits.List()
		if err != nil {
			schedule.UsageWindowProblem = fmt.Sprintf("whether a provider usage limit is reached could not be read, so work was picked as though none were: %v", err)
			return recordedWindow{}, readmodel.CapacityWindows{}, false
		}
		refusals = listed
	}
	var runs []runstate.State
	if pull.Runs != nil {
		if incomplete, err := pull.Runs.Incomplete(); err == nil {
			runs = incomplete
		}
	}
	var stopped []runstate.UsageLimitExhaustion
	if pull.Stoppages != nil {
		recorded, err := pull.Stoppages.Recorded()
		if err != nil {
			schedule.UsageWindowProblem = fmt.Sprintf("which runs a provider usage limit ended could not be read, so work was picked as though none had: %v", err)
		} else {
			stopped = readmodel.WindowStoppedRunRefusals(recorded)
		}
	}
	// Only refusals of a model a developer's turn can end on, or of no model
	// named, are read: the reset said is the latest of these, and a refusal of
	// some other role's model would otherwise lend the window its later reset.
	developerModels := map[string]bool{}
	for _, endpoint := range pull.Developers {
		developerModels[strings.TrimSpace(endpoint.Model)] = true
		developerModels[strings.TrimSpace(endpoint.Alternate)] = true
	}
	relevant := func(all []runstate.UsageLimitExhaustion) []runstate.UsageLimitExhaustion {
		var kept []runstate.UsageLimitExhaustion
		for _, refusal := range all {
			if model := strings.TrimSpace(refusal.Model); model == "" || developerModels[model] {
				kept = append(kept, refusal)
			}
		}
		return kept
	}
	parked := relevant(readmodel.ParkedRunRefusals(runs))
	standing := append(append(parked, relevant(stopped)...), relevant(refusals)...)
	now := s.now()
	// The refusals are read against the same evidence every surface reads them
	// against, so intake is never held on a window a served turn has disproved.
	// Evidence that could not be read clears nothing, and holding on is the
	// direction that costs only time.
	evidence, _ := readmodel.ReadCapacityEvidence(pull.CapacityServed, pull.Conversations)
	// No unknown-reset pause: only a reset the provider named makes a refusal
	// stand here.
	hold := readmodel.ReadCapacityHold(pull.Developers, nil, standing, now, 0, evidence)
	if !hold.Holding || hold.ResetsAt.IsZero() || !now.Before(hold.ResetsAt) {
		// Every refusal is read here, not only the developer models': a limit
		// over the whole account met by another role's model closes the
		// developer's models too.
		all := append(append(readmodel.ParkedRunRefusals(runs), stopped...), refusals...)
		return recordedWindow{}, s.capacityWindows(schedule, pull, all, runs, evidence, now), false
	}
	resetsAt := hold.ResetsAt.UTC()
	schedule.UsageWindowResetsAt = &resetsAt
	limit := "a usage limit"
	if hold.Kind != "" {
		limit = "the " + hold.Kind + " usage limit"
	}
	models := hold.Models
	if len(hold.Alternates) > 0 {
		models = hold.Alternates
	}
	return recordedWindow{
		window: providerWindow{waiting: true, resetsAt: resetsAt},
		found: fmt.Sprintf("the usage-limit record holds %s closed on %s until %s, which every developer turn ends on, so nothing is chosen until it lifts",
			limit, strings.Join(models, " and "), resetsAt.Format(time.RFC3339)),
	}, readmodel.CapacityWindows{}, true
}

// capacityWindows is the windows the refusals hold at this pull, read against
// every endpoint a developer run can be sent to: the developer's own, each model
// execution.developer_models maps a label to, and each developer slot's own
// endpoint pair. A probe record that cannot be read paces nothing, and is said.
func (s Scheduler) capacityWindows(schedule *Schedule, pull Pull, refusals []runstate.UsageLimitExhaustion, runs []runstate.State, evidence readmodel.CapacityEvidence, now time.Time) readmodel.CapacityWindows {
	var probes []runstate.CapacityProbe
	if pull.CapacityProbes != nil {
		listed, err := pull.CapacityProbes.List()
		if err != nil {
			schedule.UsageWindowProblem = fmt.Sprintf("when the provider was last asked again about a usage limit with no reset time could not be read, so a probe may be sent early: %v", err)
		}
		probes = listed
	}
	return readmodel.ReadCapacityWindows(readmodel.CapacityWindowReading{
		Refusals:  refusals,
		Runs:      runs,
		Probes:    probes,
		Endpoints: append(append([]readmodel.AgentEndpoint(nil), pull.Developers...), pull.slotEndpoints()...),
		Evidence:  evidence,
		Interval:  pull.UnknownResetProbe,
	}, now)
}

// slotEndpoints is each developer slot's own endpoint pair as the window
// reading needs it, so an account-wide window closes a slot's models too.
func (pull Pull) slotEndpoints() []readmodel.AgentEndpoint {
	var endpoints []readmodel.AgentEndpoint
	for index := range pull.Slots {
		asks := pull.slotAsks(index + 1)
		if len(asks) == 0 {
			continue
		}
		endpoint := readmodel.AgentEndpoint{Name: fmt.Sprintf("developer slot %d", index+1), Provider: pull.pairProvider(index+1, false), Model: asks[0].Model}
		if len(asks) > 1 {
			endpoint.Alternate, endpoint.AlternateProvider = asks[1].Model, pull.pairProvider(index+1, true)
		}
		endpoints = append(endpoints, endpoint)
	}
	return endpoints
}

// slotAsks is what a run dispatched into a slot with an endpoint pair of its own
// asks for: the pair's primary, then its alternate, each on the account it
// names. A spec that names no model asks for the developer's. It is nil for a
// slot with no enabled pair, whose runs ask what the developer asks.
func (pull Pull) slotAsks(number int) []readmodel.CapacityAsk {
	if number < 1 || number > len(pull.Slots) || len(pull.Developers) == 0 {
		return nil
	}
	pair := pull.Slots[number-1].Routing
	if pair == nil || !pair.Enabled || pair.Primary == nil {
		return nil
	}
	developer := pull.Developers[0]
	ask := func(spec *domain.EndpointSpec, fallback string) readmodel.CapacityAsk {
		model := strings.TrimSpace(spec.ModelVersion)
		if model == "" {
			model = strings.TrimSpace(spec.Model)
		}
		if model == "" {
			model = strings.TrimSpace(fallback)
		}
		return readmodel.CapacityAsk{Account: strings.TrimSpace(spec.Account), Model: model}
	}
	asks := []readmodel.CapacityAsk{ask(pair.Primary, developer.Model)}
	if pair.Alternate != nil {
		asks = append(asks, ask(pair.Alternate, developer.Alternate))
	}
	return asks
}

// pairProvider is the provider a slot's primary, or its alternate, runs on: the
// spec's own where it names one, and the developer's otherwise.
func (pull Pull) pairProvider(number int, alternate bool) domain.Backend {
	pair := pull.Slots[number-1].Routing
	spec := pair.Primary
	if alternate {
		spec = pair.Alternate
	}
	if spec != nil && strings.TrimSpace(string(spec.Provider)) != "" {
		return spec.Provider
	}
	if len(pull.Developers) > 0 {
		return pull.Developers[0].Provider
	}
	return ""
}

// windowFor reports what the recorded windows make of an item's developer run
// started in a slot: open, closed until the window's next reset or probe, or the
// paced probe of a window refused with no reset.
//
// The run asks for the developer's model, or the one execution.developer_models
// maps the item's labels to — the same resolution the run makes as it is
// reserved — and falls over to the developer's alternate where one is
// configured, so the item waits only where both are closed, and until the
// earlier of the two reopens. A slot with an endpoint pair of its own dispatches
// onto that pair rather than this resolution, so a run in it asks for the
// pair's primary and alternate, on their accounts. Slot 0 is no particular
// slot, and asks what a slot without a pair would.
func (Scheduler) windowFor(pull Pull, windows readmodel.CapacityWindows, item beads.WorkItem, slot int) (readmodel.CapacityWindow, string, readmodel.CapacityVerdict) {
	if windows.Empty() || len(pull.Developers) == 0 {
		return readmodel.CapacityWindow{}, "", readmodel.CapacityOpen
	}
	asks := pull.slotAsks(slot)
	if len(asks) == 0 {
		developer := pull.Developers[0]
		model := strings.TrimSpace(developer.Model)
		if choice := config.ResolveDeveloperModel(pull.DeveloperModels, item.Labels, model); choice.Chosen() {
			model = strings.TrimSpace(choice.Model)
		}
		asks = []readmodel.CapacityAsk{{Model: model}}
		if alternate := strings.TrimSpace(developer.Alternate); alternate != "" {
			asks = append(asks, readmodel.CapacityAsk{Model: alternate})
		}
	}
	window, verdict := windows.Ask(asks...)
	models := make([]string, 0, len(asks))
	for _, ask := range asks {
		models = append(models, ask.Model)
	}
	return window, strings.Join(models, " and "), verdict
}

// routesSlots reports a pull with any developer slot dispatching onto an
// endpoint pair of its own, whose items are read per slot rather than once.
func (pull Pull) routesSlots() bool {
	for index := range pull.Slots {
		if len(pull.slotAsks(index+1)) > 0 {
			return true
		}
	}
	return false
}

// sendCapacityProbe records that a developer run of an item is being sent as
// the paced probe of a window refused with no reset, and holds the rest of the
// pull off the same window: one probe per interval, never one per pull. The
// record is what a restarted session reads the next probe time from; one that
// cannot be written is said, and the pull still holds off in memory.
func (s Scheduler) sendCapacityProbe(schedule *Schedule, pull Pull, windows readmodel.CapacityWindows, window readmodel.CapacityWindow, workItemID string) {
	now := s.now()
	windows.Probed(window, now)
	schedule.CapacityProbes = append(schedule.CapacityProbes, CapacityProbeSent{WorkItemID: workItemID, Models: append([]string(nil), window.Scope...), At: now.UTC()})
	if pull.CapacityProbes == nil {
		return
	}
	for _, probe := range window.Probes(now, "a developer run of "+workItemID) {
		if err := pull.CapacityProbes.Record(probe); err != nil && schedule.UsageWindowProblem == "" {
			schedule.UsageWindowProblem = fmt.Sprintf("the developer run of %s was sent to ask the provider again about %s, and that could not be recorded, so a restarted session may ask again before the interval: %v", workItemID, probe.Model, err)
		}
	}
}

// CapacityProbeSent is one developer run sent to ask the provider again whether
// a window it refused with no reset time has reopened: the item, the models the
// window covers, and when.
type CapacityProbeSent struct {
	WorkItemID string    `json:"work_item_id"`
	Models     []string  `json:"models"`
	At         time.Time `json:"at"`
}

// windowReasonFor is what the report says of an item a closed window holds:
// the models, the limit, when it is next tried, and that the item has kept its
// place.
func windowReasonFor(window readmodel.CapacityWindow, models string) string {
	return fmt.Sprintf("waiting for provider capacity: its developer run would ask for %s, and %s; it keeps its place in the order and is pulled again once the window reopens or a probe finds it open",
		models, window.Says(window.Model))
}

// escalate puts the oldest stopped run the development manager has not been
// shown in front of her, and records what came back on the schedule.
//
// Nothing here stops the pass. A delivery that failed costs the pass nothing it
// was doing — no work was chosen by it and none is withheld for it — so it is
// reported beside the pull rather than in place of it, exactly as a staleness
// reading or a brake that could not be placed is. What must not happen is
// silence: a stoppage that reached nobody is the state this exists to end.
//
// What it does cost is the pull's own thread while the turn is taken, which is
// the one thing worth knowing before reading further: runs already going are
// untouched, but one that finishes mid-delivery is collected when the delivery
// returns rather than at once, so a free slot is refilled a turn later than it
// would have been. That is bounded by the turn and by one delivery per pass, and
// it is the trade the placement was chosen for — a run that delivered its own
// stoppage would hold a developer slot instead, which is the same wait taken out
// of the scarcer thing.
func (s Scheduler) escalate(ctx context.Context, schedule *Schedule, pull Pull) {
	if pull.Escalations == nil {
		return
	}
	sweep, err := pull.Escalations.Escalate(ctx)
	schedule.EscalationsWaiting = sweep.Waiting
	var problems []string
	if err != nil {
		problems = append(problems, fmt.Sprintf("stopped work could not be put to the development manager, so it is waiting on somebody carrying it to her: %v", err))
	}
	delivered := false
	for _, escalated := range sweep.Escalated {
		// What the delivery cost is the session's spend, exactly as a run's is. It
		// is counted whichever way the turn went and before anything else is
		// decided about it, because the provider charged for it either way — and a
		// session bounded by a budget that spent past it on turns nothing counted
		// would be the operator's cap disappearing quietly, which is the one thing
		// a bound must not do. The bound itself is read at the top of the next
		// pull, like every other spend this session makes.
		schedule.SpentUSD += escalated.CostUSD
		// A delivery that happened is kept, because it is one of the things this
		// pass did and there are as many of them as there were stoppages. One that
		// did not happen is a problem rather than an event, and the problems are
		// this sweep's rather than every sweep's: a session polling all night
		// against a conversation nothing can open would otherwise report the same
		// failure a thousand times.
		if escalated.Delivered {
			schedule.Escalated = append(schedule.Escalated, escalated)
			delivered = true
		}
		if escalated.Problem != "" {
			problems = append(problems, escalated.Problem)
		}
	}
	// What the pass says is replaced by what this sweep found, and cleared only by
	// a delivery that actually happened. A sweep that found nothing to say is not
	// evidence that the failure before it was resolved — the stoppage may simply
	// be waiting out its retry delay — and a pass that erased its own account of
	// having failed to reach her would end reporting nothing at all about stopped
	// work, which is the silence this exists to end. A failure that is still
	// happening is restated by the sweep that meets it again, so what stands at
	// the end of a pass is what is still true.
	switch {
	case len(problems) > 0:
		schedule.EscalationProblem = strings.Join(problems, "; ")
	case delivered:
		schedule.EscalationProblem = ""
	}
}

// fire wakes whichever recurring task is due, and records what came back on the
// schedule.
//
// Nothing here stops the pass, for the reason the escalation beside it does not:
// a firing that failed costs the pass nothing it was doing, so it is reported
// beside the pull rather than in place of it. What it costs is the pull's own
// thread while the turns are taken, bounded by the task's turn bound and by one
// firing per pass — the same trade the delivery above was placed for, and made
// once for both.
//
// What it returns is what this pass's firing says would keep a due task from
// firing — the schedule failing, the operator's pause, or another task taking
// the pass's one firing — and empty where nothing did. It is what a missed
// cadence found at a later pass is attributed to.
func (s Scheduler) fire(ctx context.Context, schedule *Schedule, pull Pull) recurringHold {
	if pull.Recurring == nil {
		return recurringHold{}
	}
	sweep, err := pull.Recurring.Fire(ctx)
	var problems []string
	held := recurringHold{at: s.now()}
	if err != nil {
		problems = append(problems, fmt.Sprintf("the recurring schedule could not be fired, so standing work is waiting on somebody starting it: %v", err))
		held.why = fmt.Sprintf("the harness could not fire its recurring schedule: %v", err)
	}
	if sweep.Paused != nil {
		held.why = fmt.Sprintf("the operator paused harness activity at %s", sweep.Paused.HeldAt.UTC().Format(time.RFC3339))
		held.quiet = true
	}
	fired := false
	for _, task := range sweep.Fired {
		switch {
		case held.why != "":
		case task.Skipped != "":
			// A skipped firing spent nothing and holds nothing back.
		case task.Turns == 0 && strings.TrimSpace(task.Problem) != "":
			// A firing that reached nobody — the provider out of capacity or
			// answering nobody, the role's conversation held — says why in the
			// words the refusal came with, the provider's reset among them. It is
			// the provider's or the lease's rather than the harness's own, so a
			// miss it leads to is said as a warning; the refusal itself has its own
			// notice already.
			held.why = strings.TrimSpace(task.Problem)
			held.refused = true
		default:
			held.why = fmt.Sprintf("the pass took its one firing for the recurring task %s", task.Task)
			held.fired = task.Task
		}
		// What the firing cost is the session's spend, exactly as a delivery's is
		// and for the same reason: the provider charged for the turns either way,
		// and a session bounded by a budget must not spend past it on turns nothing
		// counted.
		schedule.SpentUSD += task.CostUSD
		if task.Turns > 0 {
			schedule.Fired = append(schedule.Fired, task)
			fired = true
		}
		if task.Problem != "" {
			problems = append(problems, task.Problem)
		}
	}
	// What the pass says is replaced by what this firing found, and cleared only
	// by a firing that actually took a turn — for the reason the escalation's
	// problem is kept the same way: a pass that fired nothing is not evidence that
	// the failure before it is resolved, since the task may simply not be due.
	switch {
	case len(problems) > 0:
		schedule.RecurringProblem = strings.Join(problems, "; ")
	case fired:
		schedule.RecurringProblem = ""
	}
	return held
}

// recurringHold is what kept a pass from firing a due task, and when the pass
// found it. Quiet marks the operator's own pause and the move to the new home,
// which a missed cadence records and says to nobody: a stop placed on purpose
// is not breakage. Refused marks a firing the provider or the role's lease turned
// away, which is said as a warning rather than as the harness's own breakage.
type recurringHold struct {
	why     string
	at      time.Time
	quiet   bool
	refused bool
	// fired is the task the pass's one firing went to, where that is the hold. It
	// kept every other due task and never the one it fired.
	fired string
	// due is when the task a waiting hold kept fell due, where that is known.
	due time.Time
}

// said is the severity a miss this hold kept is reported at.
func (h recurringHold) said() report.Severity {
	switch {
	case h.quiet:
		return ""
	case h.refused:
		return report.SeverityWarning
	default:
		return report.SeverityCritical
	}
}

// recurringWatch is what a pass knows about why a recurring task might not have
// fired when it fell due. The claim store knows only when each task last fired;
// what the session was doing instead is known here or nowhere, and a gap
// recorded without it is the twenty hours of 2026-09-13 again — a cadence that
// stopped, with a session live throughout and nothing saying why.
type recurringWatch struct {
	// opened is when this session began. A task that fell due before it did fell
	// due with no session of this one's running to fire it.
	opened time.Time
	// held is the most recent thing that kept the pass from firing a due task,
	// newest wins, and cleared by a pass that reached the schedule and found
	// nothing in its way.
	held recurringHold
	// missed is each task's due time already recorded as missed, keyed by the
	// task and the trigger that owed it, so one gap is recorded once however many
	// passes find it standing.
	missed map[string]time.Time
	// waiting is what kept each task that was due and not claimed at the last
	// pull that reached the schedule: its conversation taking another firing's
	// turns, or every firing the session takes at once in flight. It is replaced
	// at every such pull, so it says what is true now rather than what once was.
	waiting map[string]recurringHold
	// allowed is, for each pass the named epics held out, when a pull first found
	// it allowed again, and zero while it is still held out.
	allowed map[string]time.Time
}

// late is whether a due pass may be counted as late, with its due time moved on
// to when it was first allowed where the decision on what may start refused it
// earlier. A session that opened after the named epics last changed has not seen
// that change allow the pass, so it counts from its own start.
func (w *recurringWatch) late(cadence RecurringCadence, due *RecurringDue, now time.Time) bool {
	asking, asks := cadence.(interface {
		PassMayBeLate(due RecurringDue) (bool, time.Time)
	})
	if !asks || now.Before(due.At) {
		return true
	}
	allowed, changed := asking.PassMayBeLate(*due)
	if w.allowed == nil {
		w.allowed = map[string]time.Time{}
	}
	if !allowed {
		w.allowed[due.key()] = time.Time{}
		return false
	}
	from, refused := w.allowed[due.key()]
	if refused && from.IsZero() {
		from = now
		w.allowed[due.key()] = now
	}
	if !refused && due.At.Before(changed) && !changed.After(w.opened) {
		from = w.opened
	}
	if from.After(due.At) {
		due.At = from
	}
	return true
}

func (w *recurringWatch) hold(held recurringHold) {
	held.why = strings.TrimSpace(held.why)
	w.held = held
}

// provider adds what the session read of the provider — a usage window closed
// with its reset, or the provider answering nobody — to a firing the provider
// turned away, so a miss it leads to says when the wait lifts even where the
// refusal's own words did not. A hold of any other kind is left as it is: the
// session's reading is about developer turns, and it says nothing about a task
// the pass had some other reason not to fire.
func (w *recurringWatch) provider(said string) {
	said = strings.TrimSpace(said)
	if !w.held.refused || said == "" || strings.Contains(w.held.why, said) {
		return
	}
	w.held.why += "; the provider was still refusing when the session last read it: " + said
}

// nextFiring is how long a session waiting on its own runs waits before going
// back round to the schedule: until the soonest enabled task falls due, and
// never less than the pull's interval, so a task that is due and not firing —
// paused, or refused by a schedule that cannot be claimed — is looked at once an
// interval rather than spun on. It reports false for a pull with no schedule, or
// one that cannot say when it is due, and the session then waits on the run.
func (s Scheduler) nextFiring(ctx context.Context, pull Pull) (time.Duration, bool) {
	cadence, readable := pull.Recurring.(RecurringCadence)
	if !readable {
		return 0, false
	}
	dues, err := cadence.Cadence(ctx)
	if err != nil {
		// A schedule that cannot be read is one the pass has to reach to say so.
		return pull.Poll, true
	}
	if len(dues) == 0 {
		return 0, false
	}
	wake := time.Duration(0)
	for i, due := range dues {
		until := due.At.Sub(s.now())
		if i == 0 || until < wake {
			wake = until
		}
	}
	return max(wake, pull.Poll), true
}

// missed records every task that has gone a whole interval past the time it
// fell due without firing, once per gap, with what kept it.
//
// A whole interval is the threshold because anything shorter is the ordinary
// shape of a cadence: a task waits while its conversation is taking another
// pass's turns, or while every firing the session takes at once is in flight. A
// task that has gone a whole interval unfired is a firing that should have
// happened and did not, which is the thing the operator's own maintenance job
// found on 2026-09-14 and the harness never said.
//
// What kept it comes from OS sleep history, scheduler presence and the other
// passes recorded during the gap, alongside current holds this session found
// and the firing this session kept it behind. An operator's pause is still
// quiet. The previous firing's failure is not evidence about this gap.
// The harness holding its own schedule is breakage and is
// said at critical, which is what puts it in front of the operator; no session
// running is a warning, since whoever stopped the harness knows; and the
// operator's pause is recorded against the cadence and said to nobody.
func (s Scheduler) missed(ctx context.Context, schedule *Schedule, pull Pull, watch *recurringWatch) {
	cadence, readable := pull.Recurring.(RecurringCadence)
	if !readable {
		return
	}
	dues, err := cadence.Cadence(ctx)
	if err != nil {
		schedule.RecurringProblem = fmt.Sprintf("when the recurring tasks are due could not be read, so a missed scheduled run may go unrecorded: %v", err)
	}
	now := s.now()
	var problems []string
	for _, due := range dues {
		if due.At.IsZero() || due.Every <= 0 || !watch.late(cadence, &due, now) || now.Before(due.At.Add(due.Every)) {
			continue
		}
		if recorded, found := watch.missed[due.key()]; found && recorded.Equal(due.At) {
			continue
		}
		miss := RecurringMiss{Task: due.Task, Role: due.Role, Every: due.Every, Due: due.At, Trigger: due.Trigger, Instance: due.Instance, LastFired: due.LastFired, ScheduleNote: due.ScheduleNote}
		// A hold this session found at or after the task fell due is what kept it,
		// even where the session opened after that: a session that opened late and
		// then could not fire for hours was kept by that, not by the gap before it.
		//
		// Only such a hold. One found before the task fell due is the state of the
		// last pass before the gap rather than what caused it — the commonest being
		// the task's own firing, an interval earlier — and naming it would be a
		// confident wrong reason where the honest one is that nothing was recorded.
		// A pass's one firing is never what kept the task that took it.
		held := watch.held.why != "" && !watch.held.at.Before(due.At) && watch.held.fired != due.Task
		observed := readmodel.GapCause{}
		if reader, ok := cadence.(interface {
			MissCause(time.Time, time.Time, string) readmodel.GapCause
		}); ok {
			observed = reader.MissCause(due.At, now, due.Task)
		}
		// What kept this task behind another firing is the task's own, and it is
		// the harness holding its cadence, so it is said at critical.
		behind, waited := watch.waiting[due.Task]
		waited = waited && behind.why != "" && !behind.at.Before(due.At)
		switch {
		case held:
			miss.Why = watch.held.why
			miss.Severity = watch.held.said()
			if observed.Why != "" {
				miss.Why += "; " + observed.Why
			}
			if observed.Waiting && !watch.held.quiet {
				miss.Severity = report.SeverityCritical
			}
		case waited:
			miss.Why = behind.why
			miss.Severity = behind.said()
			if observed.Why != "" {
				miss.Why += "; " + observed.Why
			}
		case observed.Why != "":
			miss.Why = observed.Why
			miss.Severity = report.SeverityWarning
			if observed.Waiting {
				miss.Severity = report.SeverityCritical
			}
		case observed.Checked:
			miss.Why = "the watch session did not reach its schedule while the task was due; no machine sleep, harness downtime or wait behind another pass was established for this gap"
			miss.Severity = report.SeverityCritical
		case watch.opened.After(due.At):
			miss.Why = fmt.Sprintf("no watch session was running to fire it; this one opened at %s", watch.opened.UTC().Format(time.RFC3339))
			miss.Severity = report.SeverityWarning
		default:
			miss.Why = "the watch session did not reach its schedule while the task was due, and recorded nothing that kept it"
			miss.Severity = report.SeverityCritical
		}
		if observed.Problem != "" {
			miss.Why += "; machine observations incomplete: " + observed.Problem
		}
		// Marked before it is written, so a record that failed is said once on the
		// pass rather than attempted again at every poll of a gap still standing.
		watch.missed[due.key()] = due.At
		if err := cadence.Missed(ctx, miss); err != nil {
			problems = append(problems, err.Error())
		}
	}
	if len(problems) > 0 {
		schedule.RecurringProblem = strings.Join(problems, "; ")
	}
}

// correct wakes whichever role is owed a correction, and records what came back
// on the schedule.
//
// Corrections that can wake beside the pull do: the wakeup is claimed here,
// among the conversations no firing or other turn of this session is holding, and
// its turn is taken on the path the recurring firings take theirs, so the watch
// goes on pulling while the role answers and a refusal in a conversation a pass is
// using waits for the pass to end rather than being woken into it. One wakeup is
// in flight at a time, and a session draining to restart that hosts no run starts
// none, for the reason it starts no firing. Corrections that cannot are woken in
// place, as they always were.
//
// Nothing here stops the pass, for the reason the firing and the delivery beside
// it do not: a wakeup that failed costs the pass nothing it was doing, so it is
// reported beside the pull rather than in place of it.
func (s Scheduler) correct(ctx context.Context, schedule *Schedule, pull Pull, firings *recurringFirings, starting bool) {
	if pull.Corrections == nil {
		return
	}
	concurrent, beside := pull.Corrections.(ScheduleCorrectionsConcurrent)
	if !beside || firings == nil {
		sweep, err := pull.Corrections.Correct(ctx)
		s.corrected(schedule, sweep, err)
		return
	}
	if !starting || firings.taking(correctionTask) {
		return
	}
	start, err := concurrent.Start(ctx, firings.busy())
	if start.Started == nil {
		s.corrected(schedule, CorrectionSweep{Paused: start.Paused}, err)
		return
	}
	started := *start.Started
	firings.launchTurn(StartedFiring{Task: correctionTask, Role: started.Identity.Role, Conversation: started.Conversation},
		func(ctx context.Context) func(*Schedule) {
			corrected := started.Take(ctx)
			return func(schedule *Schedule) {
				s.corrected(schedule, CorrectionSweep{Corrected: []Corrected{corrected}}, nil)
			}
		}, s.now)
}

// corrected writes what one pass did about the refusals onto the schedule. A
// wakeup taken beside the pull is written once it is collected.
func (s Scheduler) corrected(schedule *Schedule, sweep CorrectionSweep, err error) {
	var problems []string
	if err != nil {
		problems = append(problems, fmt.Sprintf("a role whose tracker block was refused could not be woken to re-issue it, so those actions are waiting on somebody prompting it: %v", err))
	}
	woken := false
	for _, corrected := range sweep.Corrected {
		// What the wakeup cost is the session's spend, exactly as a firing's is and
		// for the same reason: the provider charged for the turn either way, and a
		// session bounded by a budget must not spend past it on turns nothing
		// counted.
		schedule.SpentUSD += corrected.CostUSD
		if corrected.Woken {
			schedule.Corrected = append(schedule.Corrected, corrected)
			woken = true
		}
		if corrected.Problem != "" {
			problems = append(problems, corrected.Problem)
		}
	}
	// What the pass says is replaced by what this sweep found, and cleared only by
	// a wakeup that actually took a turn — for the reason the two above are kept
	// the same way: a pass that woke nobody is not evidence that the failure before
	// it is resolved, since there may simply have been no refusal to wake for.
	switch {
	case len(problems) > 0:
		schedule.CorrectionProblem = strings.Join(problems, "; ")
	case woken:
		schedule.CorrectionProblem = ""
	}
}

// nextCarryOuts is the decisions of the development manager's this pull fires,
// and the ones it offered and passed over, by run, with why.
//
// As many as there are developer slots free for them — and as the session's
// --limit leaves, since each is a run started — and one where none is: a
// decision is attempted on every pull it could be, whatever its place in the
// docket. Until yoyodyne-ifd.428.39 a pull fired one, which put every decision
// but the oldest behind it however many slots stood empty; a decision attempted
// with no slot free is refused by the action's own capacity gate, and that
// refusal is written onto the item where the development manager reads it. The
// decisions left over once the slots are spent are not attempted, and what the
// pull says about each is handed to RecordUnattempted, which writes it onto the
// item once the decision has stood a poll interval.
//
// The oldest decision goes first, by when it was recorded, and the docket's own
// order — the order the stoppages were recorded in — between two recorded at
// one moment.
//
// A reading that failed is reported and starts nothing. That is the same
// direction every other optional part of a pull fails in: the queue's own work is
// untouched, and a decision fired on a record nobody could read would be the one
// thing worse than one that waits.
//
// An item this pass has already started is passed over, exactly as the queue scan
// passes one over. The reading behind the outstanding decisions is of the durable
// records, and a run does not appear in those until it reserves — several steps
// after the pass started it — so a pull that did not ask this would fire the same
// decision again on the very next pull and put two developers on one item.
//
// And a decision this session already attempted, which a gate shut for everything
// at once stopped, is passed over for as long as this pull can see that gate
// still shut. The record offers it on every pull on purpose, so that the first
// pull after the gate opens fires it; attempting every offer would append a
// started entry and rewrite the item's record once per poll interval for the
// whole length of a pause. The gates the pass can see are the three that stop
// everything — the intake hold, the operator's pause, and a full harness — which
// is exactly the set the record leaves unpaced. A gate it cannot see is attempted,
// because the alternative is a decision this session never fires. Such a
// decision was attempted, and its refusal is on the item, so it is not among
// the ones passed over.
//
// A decision about an item that ready work in the Lead Product Manager's order
// outranks is not fired here at all, and not passed over either: it is returned
// as pending, for the walk of the queue to fire at the point in the order its
// item's priority puts it. outranked says which decisions those are; nil says
// none are, which is every decision before yoyodyne-ifd.428.58.
func (s Scheduler) nextCarryOuts(schedule *Schedule, pull Pull, occupied map[string]runstate.State, mine map[string]int, waitingOn map[string]string, closed closedGates, free, remaining int, outranked func(CarryOutTask) (outrankedCarryOut, bool)) ([]CarryOutTask, map[string]string, []outrankedCarryOut) {
	chosen, passed, pending, _ := s.nextCarryOutsExcept(schedule, pull, occupied, mine, nil, waitingOn, closed, free, remaining, outranked, nil, nil, nil)
	return chosen, passed, pending
}

// nextCarryOutsExcept is nextCarryOuts leaving out the decisions about the runs
// in attempted, which this pull has already fired: their own attempts are what
// account for them. slotBound reports a decision passed over because the slots
// ran out, which is what a decision that came back without starting gives one
// back to. precedence, where given, says which decisions build on a kept change,
// whether a free slot prefers its item's labels, and at what priority, and
// those are offered the slots first. continuationsFirst, where
// given, names the paused runs the written-work order puts ahead of a decision
// (continuationsAhead): a slot is kept for each, so a decision is passed over
// where the slots this pull has are spent on the decisions chosen before it and
// those runs.
func (s Scheduler) nextCarryOutsExcept(schedule *Schedule, pull Pull, occupied map[string]runstate.State, mine map[string]int, handedBack *startsHandedBack, waitingOn map[string]string, closed closedGates, free, remaining int, outranked func(CarryOutTask) (outrankedCarryOut, bool), precedence func(CarryOutTask) (bool, bool, int), continuationsFirst func(CarryOutTask) []string, attempted map[string]bool) (chosen []CarryOutTask, passed map[string]string, pending []outrankedCarryOut, slotBound bool) {
	if pull.CarryOut == nil {
		return nil, nil, nil, false
	}
	// Which of this session's starts had already ended is read before the
	// decisions are, never after. A start that ends between the two reads ended
	// after the list was taken, so the list can still show the decision that
	// start carried out; read afterwards, that start would count as ended and its
	// decision would be carried out a second time. Taken first, it is still busy
	// on this pull and its item is passed over until the next one.
	endedBefore := handedBack.snapshot()
	outstanding, err := pull.CarryOut.Outstanding()
	// Kept apart from what a gate said about the attempt this pass then makes.
	// Reading part of the record and firing what could be read are compatible, and
	// a pass that reported them in one line had the successful attempt erase the
	// account of the decision nothing could look at.
	schedule.CarryOutReadProblem = ""
	if err != nil {
		schedule.CarryOutReadProblem = fmt.Sprintf(
			"what the development manager has decided and the harness has not carried out could not be read in full, so a decision may be waiting that nothing here fired: %v", err)
	}
	// Oldest decision first. The docket's order is the order the stoppages were
	// recorded in, and a decision recorded late about an early stoppage is not
	// older than one recorded early about a later one; a decision nobody recorded
	// — the harness's own continuation of a check stage — keeps its place ahead.
	slices.SortStableFunc(outstanding, func(a, b CarryOutTask) int {
		return a.DecidedAt.Compare(b.DecidedAt)
	})
	// Then the decisions that build on a kept change ahead of the rest, those
	// carrying a free slot's labels first, then in the Lead Product Manager's
	// order between them and oldest first at one priority: they are the ones a
	// freed slot goes to first.
	if precedence != nil && len(outstanding) > 1 {
		type ranked struct {
			task     CarryOutTask
			kept     bool
			labelled bool
			priority int
		}
		order := make([]ranked, len(outstanding))
		for index, task := range outstanding {
			onKept, labelled, priority := precedence(task)
			order[index] = ranked{task: task, kept: onKept, labelled: labelled, priority: priority}
		}
		slices.SortStableFunc(order, func(a, b ranked) int {
			switch {
			case a.kept != b.kept:
				if a.kept {
					return -1
				}
				return 1
			case a.kept && a.labelled != b.labelled:
				if a.labelled {
					return -1
				}
				return 1
			case a.kept:
				return cmp.Compare(a.priority, b.priority)
			default:
				return 0
			}
		})
		for index, entry := range order {
			outstanding[index] = entry.task
		}
	}
	slots := free
	if slots < 1 {
		slots = 1
	}
	passed = make(map[string]string)
	taken := make(map[string]string)
	newSlots := make(map[string]bool)
	// pass passes a decision over for the item's record and says so on this
	// pass's log, where a decision that waits is named with what it waits on.
	pass := func(task CarryOutTask, why string) {
		passed[task.RunID] = why
		schedule.waitCarryOut(task, why)
	}
	for _, task := range outstanding {
		if attempted[task.RunID] {
			continue
		}
		if run, ours := taken[task.WorkItemID]; ours {
			pass(task, fmt.Sprintf("this pull was already carrying out a decision about run %s of the same item, and one item is never given two runs at once", run))
			continue
		}
		state, busy := occupied[task.WorkItemID]
		reusesSlot := task.Recover && state.RunID == task.RunID && state.RepairDispatchPending()
		// A carry-out this session has already dispatched still owns the item,
		// including the gap before the pipeline acquires the run lease.
		index, ours := mine[task.WorkItemID]
		// One that has already ended and is only waiting to be collected does not:
		// it failed, or came back without reserving, and nothing more will come of
		// it, so the decision goes ahead exactly as it would once the session has
		// collected that ending.
		leftover := ours && state.RunID == "" && endedBefore[index]
		if busy && !leftover && (!reusesSlot || ours) {
			var earlier *Started
			if ours && index >= 0 && index < len(schedule.Started) {
				earlier = &schedule.Started[index]
			}
			pass(task, occupiedWhy(pull.Runs, state, earlier, s.now()))
			continue
		}
		if closed.keptForTheHold(task) {
			pass(task, keptForTheHoldReason(task, *closed.brake))
			continue
		}
		if gate, stopped := waitingOn[task.WorkItemID]; stopped && closed.stillShut(gate) {
			if task.Decision == DecisionContinueChecks {
				pass(task, fmt.Sprintf("the continuation is still waiting on %s; once that clears the next pull attempts it", gate))
				continue
			}
			// Its refusal is on the item already, so it is not passed over for the
			// record; the log still names it, since this pass started nothing for it.
			schedule.waitCarryOut(task, fmt.Sprintf("%s refused its last attempt and is still shut; the first pull after it opens attempts it again", gate))
			continue
		}
		if remaining > 0 && len(chosen) >= remaining {
			pass(task, fmt.Sprintf("the session was bounded to %d more run(s) by its --limit, and %d decision(s) ahead of it on the docket took them", remaining, len(chosen)))
			continue
		}
		if !reusesSlot && len(newSlots) >= slots {
			// With no slot free the pull still attempts a decision, so the full
			// harness is recorded where the development manager reads it; what
			// keeps the rest back then is the runs holding the slots, not that
			// attempt, and the reason says so.
			switch {
			case free < 1 && closed.capacity:
				pass(task, fmt.Sprintf("no developer slot was free at this pull: all %d are held by runs in flight, so the pull started nothing and tried the decisions ahead of this one only to record that the slots are full", pull.Capacity))
			case free < 1:
				pass(task, fmt.Sprintf("this session counted all %d developer slots taken, its own starts that hold no slot on record yet among them, while the runs on record leave a slot free; the pull tried the decision ahead of this one in that slot, and this one goes at the next pull", pull.Capacity))
			default:
				pass(task, fmt.Sprintf("every developer slot this pull had was spent on %d decision(s) ahead of it on the docket", len(newSlots)))
			}
			slotBound = true
			continue
		}
		// Paused runs ahead of it in the written-work order take a slot before it
		// does, and are continued once the decisions are fired (takeContinuations).
		// With no slot free nothing is kept for them: the one attempt then is only
		// what records the full harness.
		if continuationsFirst != nil && !reusesSlot && free >= 1 {
			if ahead := continuationsFirst(task); len(ahead) > 0 && len(newSlots)+len(ahead) >= slots {
				pass(task, fmt.Sprintf("written work waiting for a developer slot is taken where it carries a free developer slot's own labels first, then by priority and then by longest wait, and %s ahead of it: %s, so the slots this pull had went to %s",
					plural(len(ahead), "paused run whose checks have cleared or whose dependencies have closed stands", "paused runs whose checks have cleared or whose dependencies have closed stand"),
					listedNames(ahead), plural(len(newSlots)+len(ahead), "run of written work", "runs of written work")))
				slotBound = true
				continue
			}
		}
		// An unserved continuation already holds its slot. Recovering it does
		// not compete with ready work for another one.
		if outranked != nil && !reusesSlot {
			held, outranks := outranked(task)
			if outranks {
				pending = append(pending, held)
				continue
			}
			if held.kept {
				task.KeptChange = true
				task.AheadOf = held.named
			}
		}
		chosen = append(chosen, task)
		if !reusesSlot {
			occupied[task.WorkItemID] = runstate.State{WorkItemID: task.WorkItemID}
			newSlots[task.WorkItemID] = true
		}
		taken[task.WorkItemID] = task.RunID
	}
	// The occupancy marked above is only for the choosing: the caller marks each
	// fired decision again as it starts it, and must see the rest as it was.
	for id := range newSlots {
		delete(occupied, id)
	}
	return chosen, passed, pending, slotBound
}

// CarryOutWait is one decision a pass offered and did not start: the item, the
// run it is about, what was decided, and what it waits on, in the words the
// pass's log says it in.
type CarryOutWait struct {
	WorkItemID string `json:"work_item_id"`
	RunID      string `json:"run_id"`
	Decision   string `json:"decision"`
	Waits      string `json:"waits"`
}

// waitCarryOut names a decision this pass did not start, once however many
// times the pass passes it over: the last account given is the one kept.
func (s *Schedule) waitCarryOut(task CarryOutTask, why string) {
	wait := CarryOutWait{WorkItemID: task.WorkItemID, RunID: task.RunID, Decision: task.Decision, Waits: strings.TrimSpace(why)}
	for index, existing := range s.CarryOutWaiting {
		if existing.RunID == task.RunID && existing.Decision == task.Decision {
			s.CarryOutWaiting[index] = wait
			return
		}
	}
	s.CarryOutWaiting = append(s.CarryOutWaiting, wait)
}

// unwaitCarryOut takes back what this pass said a decision waits on, once a
// later round of the same pull has fired it.
func (s *Schedule) unwaitCarryOut(task CarryOutTask) {
	s.CarryOutWaiting = slices.DeleteFunc(s.CarryOutWaiting, func(existing CarryOutWait) bool {
		return existing.RunID == task.RunID && existing.Decision == task.Decision
	})
}

// Render is the wait as the pass's log line says it.
func (w CarryOutWait) Render() string {
	var what string
	switch w.Decision {
	case DecisionContinueChecks:
		what = fmt.Sprintf("the harness's own continuation of run %s at its checks", w.RunID)
	case DecisionContinueStall:
		what = fmt.Sprintf("the harness's own continuation of run %s after its AI session stopped", w.RunID)
	case DecisionResumeIntegration:
		what = fmt.Sprintf("the harness's own resumption of run %s's approved change", w.RunID)
	case runstate.TriageDecisionRerun:
		what = fmt.Sprintf("the re-run the development manager decided about run %s", w.RunID)
	default:
		what = fmt.Sprintf("the %s the development manager decided about run %s", w.Decision, w.RunID)
	}
	return fmt.Sprintf("%s was not started this pass: %s waits, because %s\n", w.WorkItemID, what, w.Waits)
}

// outrankedCarryOut is a decision held back from going ahead of the queue
// because ready work in the Lead Product Manager's order outranks its item: the
// decision, its item's priority, and the ready items ahead of it.
type outrankedCarryOut struct {
	task     CarryOutTask
	priority int
	ahead    []string
	// named is the same ready work by what it is, each title with its
	// identifier after it, for the sentences a person reads on the item.
	named []string
	// kept says the decision builds on a change a run already wrote and kept,
	// so nothing outranks it and named is the ready work it goes ahead of.
	kept bool
}

// outranking is whether ready work in the order outranks the item a decision is
// about, read off the queue the pull chooses from. Work that is in flight, or is
// the decision's own item, outranks nothing: it is not what a slot would go to.
// An item the reading does not hold is outranked by nothing, because a decision
// held back on a priority nobody read is held on no reason at all.
func outranking(task CarryOutTask, read pulled, occupied map[string]runstate.State) (outrankedCarryOut, bool) {
	item, known := read.items[task.WorkItemID]
	if !known {
		return outrankedCarryOut{}, false
	}
	held := outrankedCarryOut{task: task, priority: item.Priority}
	for _, entry := range read.queue.Entries {
		if entry.Priority >= item.Priority {
			break
		}
		if !entry.Ready || entry.ID == task.WorkItemID {
			continue
		}
		if _, busy := occupied[entry.ID]; busy {
			continue
		}
		held.ahead = append(held.ahead, entry.ID)
		named := entry.ID
		if title := strings.TrimSpace(read.items[entry.ID].Title); title != "" {
			named = fmt.Sprintf("%s (%s)", title, entry.ID)
		}
		held.named = append(held.named, named)
	}
	return held, len(held.ahead) > 0
}

// reason is what the item's record says of a decision the walk never reached a
// slot for: the ready work that outranked it, and what fires it.
func (o outrankedCarryOut) reason() string {
	return fmt.Sprintf("its item is at priority %d and %s of higher priority in the Lead Product Manager's order stood ready (%s), so a free developer slot goes to that work first; priority decides between items and a decision goes first only over work at its own priority or lower, so this one takes the first slot left once the walk of the order reaches priority %d",
		o.priority, plural(len(o.named), "item", "items"), listedNames(o.named), o.priority)
}

// listedNames lists work items, each already named by its title with its
// identifier after it, for a sentence a person reads, up to the bound the
// passed-over account names, and counts the rest.
func listedNames(names []string) string {
	named := names
	if len(named) > readmodel.MaxPassedOverNamed {
		named = named[:readmodel.MaxPassedOverNamed]
	}
	listed := strings.Join(named, ", ")
	if further := len(names) - len(named); further > 0 {
		listed += fmt.Sprintf(", and %d further", further)
	}
	return listed
}

// carryOutRearms fires the re-arms the development manager decided about
// publications, whether nothing ever asked the forge to merge them or the forge
// dropped the merge, and says on the pass what
// each came to. A failure to read is said beside the pass rather than stopping
// it, like every other account the carry-out keeps.
func (s Scheduler) carryOutRearms(ctx context.Context, schedule *Schedule, pull Pull, intakeHeld bool) {
	rearms, fires := pull.CarryOut.(ScheduleRearms)
	if pull.CarryOut == nil || !fires {
		return
	}
	carried, err := rearms.CarryRearms(ctx, intakeHeld)
	for _, attempt := range carried {
		if attempt.Carried {
			schedule.CarriedOut = append(schedule.CarriedOut, attempt)
		}
		problems := make([]string, 0, 2)
		if !attempt.Carried {
			problems = append(problems, attempt.Problem)
		}
		if attempt.RecordProblem != "" {
			problems = append(problems, attempt.RecordProblem)
		}
		if len(problems) > 0 {
			schedule.CarryOutProblem = joinProblem(schedule.CarryOutProblem, strings.Join(problems, "; "))
		}
	}
	if err != nil {
		schedule.CarryOutReadProblem = joinProblem(schedule.CarryOutReadProblem,
			fmt.Sprintf("the re-arms the development manager decided about publications could not be read in full, so one may be waiting that nothing here fired: %v", err))
	}
}

// carryOutClaimGiveBacks gives back the re-run claims the development manager
// decided to give back, before the pull reads what is outstanding, so the re-run
// a give-back makes outstanding again is one the next reading offers. A failure
// is said beside the pass rather than stopping it.
func (s Scheduler) carryOutClaimGiveBacks(ctx context.Context, schedule *Schedule, pull Pull) {
	gives, fires := pull.CarryOut.(ScheduleClaimGiveBacks)
	if pull.CarryOut == nil || !fires {
		return
	}
	carried, err := gives.CarryClaimGiveBacks(ctx)
	for _, attempt := range carried {
		schedule.CarriedOut = append(schedule.CarriedOut, attempt)
		if attempt.RecordProblem != "" {
			schedule.CarryOutProblem = joinProblem(schedule.CarryOutProblem, attempt.RecordProblem)
		}
	}
	if err != nil {
		schedule.CarryOutProblem = joinProblem(schedule.CarryOutProblem,
			fmt.Sprintf("a re-run claim the development manager decided to give back was not given back on this pull: %v", err))
	}
}

func (s Scheduler) carryOutNotes(ctx context.Context, schedule *Schedule, pull Pull) {
	schedule.CarryOutNoteProblem = ""
	notes, delivers := pull.CarryOut.(ScheduleCarryOutNotes)
	if !delivers {
		return
	}
	if err := notes.DeliverNotes(ctx); err != nil {
		schedule.CarryOutNoteProblem = fmt.Sprintf("pending carry-out notes remain for a later pull: %v", err)
	}
}

// joinProblem adds one account to a pass's line of them.
func joinProblem(line, problem string) string {
	if line == "" {
		return problem
	}
	return line + "; " + problem
}

// recordUnattempted writes onto the items every decision of hers standing a
// poll interval with no pass having attempted it, and says so on the pass. A
// failure to write is said beside the pass rather than stopping it, like every
// other account the carry-out keeps: it costs the pass nothing it was doing.
func (s Scheduler) recordUnattempted(ctx context.Context, schedule *Schedule, pull Pull, passed map[string]string) {
	if pull.CarryOut == nil {
		return
	}
	poll := pull.Poll
	if poll <= 0 {
		poll = time.Minute
	}
	written, err := pull.CarryOut.RecordUnattempted(ctx, poll, passed)
	schedule.CarryOutUnattempted = append(schedule.CarryOutUnattempted, written...)
	if err != nil {
		problem := fmt.Sprintf("whether every decision the development manager recorded has been attempted could not be read in full, so a decision may stand unattempted that nothing here wrote down: %v", err)
		if schedule.CarryOutReadProblem == "" {
			schedule.CarryOutReadProblem = problem
		} else {
			schedule.CarryOutReadProblem += "; " + problem
		}
	}
}

// closedGates is what this pull can see of the switches that stop everything at
// once, read before the carry-out is chosen. It decides nothing about whether a
// decision may fire — the action reads each switch again and refuses under it —
// and is only what says whether attempting a decision one of them already stopped
// would find the same switch still shut.
type closedGates struct {
	intake   bool
	pause    bool
	capacity bool
	// brake is the brake's own record on a hold this session works, and nil
	// otherwise. It is what names the run whose decided recovery waits for the
	// hold's next start (keptForTheHold).
	brake *runstate.IntakeBrake
}

// keptForTheHold reports a decision this pull keeps for the hold's next start
// rather than attempting: a repair or re-run the development manager decided of
// the run the hold's last probe ran. That recovery is the hold's test run, and
// the start the hold allows goes to it ahead of every other decision and every
// ready item (testRunRecovery), so attempting it here would only have the hold
// refuse it.
func (c closedGates) keptForTheHold(task CarryOutTask) bool {
	return c.intake && c.brake != nil && decidedRecovery(task.Decision) && c.brake.TestRun(task.RunID)
}

// decidedRecovery reports a decision of the development manager's that starts a
// run again on a stopped run's behalf: a repair of that run, or a re-run of its
// item. The harness's own continuations are nobody's decision.
func decidedRecovery(decision string) bool {
	return decision == runstate.TriageDecisionRepair || decision == runstate.TriageDecisionRerun
}

// keptChange answers whether a decision builds on a change a run already wrote
// and kept, which is the work a freed developer slot takes ahead of fresh work
// of any priority. The Lead Product Manager decided which work that is:
// an approved change being finished or replayed onto the target, a
// repair or continuation of a kept change, and a re-run that starts from the
// kept change. A re-run that starts the developer over from the target is fresh
// work.
//
// So, by kind, and with the bound that stops one change holding slots for ever
// beside each, all of them per item or per run and none of them reset by the
// precedence:
//
//   - the harness's continuation of a check stage the bound stopped, and of a
//     run its AI session stalled in, always: each continues the same run in its
//     own worktree. The first is bounded by runstate.MaxCheckStageContinuations
//     on one candidate, the second happens once.
//   - a finished merge asked for through run.recover, always: only an approved
//     change with its branch and worktree preserved is offered one, and it is
//     bounded by the run's integration resumptions (ResumptionsLeft).
//   - a decided repair, where the stopped run's branch or worktree is still
//     there. Bounded by the item's repair grant cap, which the development
//     manager may cross five times (runstate.MaxDelegatedCapCrossings), the
//     Lead Product Manager five more (runstate.MaxLeadCapGrants), and the
//     operator by his own override.
//   - a decided re-run, where the stopped run's branch is still there, whatever
//     stopped that run: the re-run starts from that kept change (liftOf). A
//     re-run whose earlier change is gone starts from the target and is fresh
//     work. Bounded by the item's re-run cap, crossed the same way.
//
// A merge re-armed at the forge takes no developer slot and is fired before
// any of these (carryOutRearms), bounded by the merge re-arm cap on each
// publication.
//
// Whether the change is still there is the same look in the repository the
// hold and the docket take. The stopped runs are read once, and only where a
// repair or re-run asks. A pull wired with no record of its stopped runs, a run
// it cannot find, and a look that failed all answer no, which leaves the
// decision where the order puts it rather than ahead of the queue on a change
// nobody saw.
func keptChange(ctx context.Context, pull Pull, now func() time.Time) (func(CarryOutTask) bool, func(runID string) (runstate.State, bool)) {
	var runs map[string]runstate.State
	read := false
	// stopped looks a stopped run up by its identifier in the harness's record
	// of the work it stopped, read once, the first time it is asked, for the
	// pull that asks it. It is handed back beside the answer so a pull that asks
	// other things of the same runs (the priority a stopped run recorded, in
	// Scheduler.Schedule's precedence) reads them once. A pull with no such
	// record, or one that could not be read, knows no run.
	stopped := func(runID string) (runstate.State, bool) {
		if pull.Stoppages == nil {
			return runstate.State{}, false
		}
		if !read {
			read = true
			if recorded, err := pull.Stoppages.Recorded(); err == nil {
				runs = make(map[string]runstate.State, len(recorded))
				for _, run := range recorded {
					runs[run.RunID] = run
				}
			}
		}
		run, known := runs[runID]
		return run, known
	}
	look := readmodel.Looking(ctx, pull.Remains, now)
	kept := func(task CarryOutTask) bool {
		switch task.Decision {
		case DecisionContinueChecks, DecisionContinueStall, DecisionFinishMerge, DecisionResumeIntegration:
			return true
		case runstate.TriageDecisionRepair, runstate.TriageDecisionRerun:
		default:
			return false
		}
		run, known := stopped(task.RunID)
		if !known {
			return false
		}
		found := look(run)
		if found.Unknown {
			return false
		}
		if task.Decision == runstate.TriageDecisionRerun {
			return found.BranchThere
		}
		return found.BranchThere || found.WorktreeThere
	}
	return kept, stopped
}

// keptForTheHoldReason is what a decided recovery of the hold's test run says
// while it waits for the hold's next start, on the pass's log and on its item.
func keptForTheHoldReason(task CarryOutTask, brake runstate.IntakeBrake) string {
	return fmt.Sprintf("it recovers run %s, the test run the hold on new work started, so it is the run that lifts the hold: while the hold stands it lets one run start at a time, and this recovery takes the next of those starts ahead of every other decision and every ready item. It waits for %s; if it lands the hold is lifted, and if it stops again the hold stays",
		task.RunID, brake.NextStart())
}

// stillShut reports the named gate being one this pull can see, and shut. A gate
// the pass cannot see reads as open, so the decision it stopped is attempted and
// the action answers — the direction that costs an attempt rather than a decision
// this session never fires.
func (c closedGates) stillShut(gate string) bool {
	switch gate {
	case runstate.TriageGateIntakeHold:
		return c.intake
	case runstate.TriageGateSpendingPause:
		return c.pause
	case runstate.TriageGateCapacity:
		return c.capacity
	default:
		return false
	}
}

// paused reports the operator's pause as this pull can see it. A pull with no way
// to read it reports it open, which is what lets a decision the pause stopped be
// attempted again rather than never; see closedGates.
func (p Pull) paused() (bool, error) {
	if p.Holds == nil {
		return false, nil
	}
	_, held, err := p.Holds.Held()
	if err != nil {
		return false, fmt.Errorf("read whether the operator has paused harness activity: %w", err)
	}
	return held, nil
}

// carryingOutReason is what the started entry says about a run the harness fired
// from a recorded decision, before the action itself has said anything.
//
// It is replaced by the action's own reason the moment the run starts, and that
// is the one the record keeps: the run's selection reason cites the decision, who
// recorded it, in which conversation and on which turn, and none of that is this
// package's to assert. What this is for is the pass that never gets that far — a
// gate stopped it, or the process died — where a started entry with no reason at
// all would be the only thing in the report that could not say what it was doing.
func carryingOutReason(task CarryOutTask) string {
	if ahead := aheadOfQueue(task); ahead != "" {
		return carryingOutWhat(task) + ". " + ahead
	}
	return carryingOutWhat(task)
}

// carryingOutWhat is what carryingOutReason says of the decision itself.
func carryingOutWhat(task CarryOutTask) string {
	if task.Decision == DecisionContinueChecks {
		return fmt.Sprintf("the check stage bound stopped run %s under load and the harness is continuing it at its checks", task.RunID)
	}
	if task.Decision == DecisionContinueStall {
		return fmt.Sprintf("the harness stopped the AI session of run %s itself, because it went silent or its total budget ran out, and is continuing the run itself, once, at the phase it stopped in", task.RunID)
	}
	if task.Decision == DecisionResumeIntegration && task.Cause == triage.CauseMergeQueueReleased {
		return fmt.Sprintf("the merge queue let run %s's approved change go for something that says nothing about the change, and the harness is resuming the run by itself from its kept commit, with its approval standing, to admit it to the queue again", task.RunID)
	}
	if task.Decision == DecisionResumeIntegration {
		return fmt.Sprintf("the tracker, the forge, or the network did not answer while run %s's approved change was being promoted, and the harness is resuming it by itself now that they answer, with its approval standing", task.RunID)
	}
	if task.Decision == DecisionFinishMerge {
		return fmt.Sprintf("the development manager asked through run.recover for the integration of run %s's approved change to be finished, and the harness is finishing it", task.RunID)
	}
	return fmt.Sprintf("the development manager recorded a %q about the stoppage of run %s and the harness is carrying it out",
		task.Decision, task.RunID)
}

// settleCarryOut takes one fired decision into the schedule and reports whether
// what came back is a run to settle like any other.
//
// An attempt a gate stopped is not. Nothing was reserved, nothing was claimed and
// nothing was spent, so it is recorded as a start that never became a run — which
// is what Declined already means — rather than as a run that failed: counting it
// toward the failure storm would have the brake hold intake because a decision was
// waiting on the intake hold, and pricing it would charge the session for a run
// that does not exist.
//
// The account is kept whichever way it went, and the pass-level problem is
// cleared only by an attempt that fired, for the reason the sweeps beside it keep
// theirs: a pass that found nothing to fire is not evidence that the gate that
// refused the last one has opened.
func (s Scheduler) settleCarryOut(schedule *Schedule, started *Started, carried CarriedOut) bool {
	problems := make([]string, 0, 2)
	if !carried.Carried {
		problems = append(problems, carried.Problem)
	}
	if carried.RecordProblem != "" {
		problems = append(problems, carried.RecordProblem)
	}
	switch {
	case len(problems) > 0:
		schedule.CarryOutProblem = strings.Join(problems, "; ")
	case carried.Carried:
		schedule.CarryOutProblem = ""
	}
	if !carried.Carried {
		if carried.Problem == "" {
			// A carry-out that neither fired nor said what stopped it is not a gate
			// this can report, and it must not be swallowed as one: what the action
			// returned is left to be recorded as the failure it is.
			return true
		}
		started.Declined = carried.Problem
		return false
	}
	schedule.CarriedOut = append(schedule.CarriedOut, carried)
	if reason := strings.TrimSpace(carried.Reason); reason != "" {
		started.Reason = reason
	}
	return true
}

// audit gives back the claims with nothing alive behind them, and records on the
// schedule what it freed and what it could not.
//
// Nothing here stops the pass, for the reason nothing in escalate does: an audit
// that failed costs the pass nothing it was doing, and a pass that stopped
// choosing work because it could not read a claim would be a worse failure than
// the stuck item it was looking for. What must not happen is silence, which is
// the whole of what this exists to end.
//
// What it does cost is the pull's own thread while the records are read — the
// runs and the log of what has already been given back, once per pass — and one
// tracker write per stuck item, which on the ordinary pass is none.
//
// It returns what the tracker holds as claimed and whether that reading was made,
// because the queue below needs the same listing: a pull makes it once, here,
// and a pull with no audit wired makes it there instead and pays nothing for this.
//
// A reading that fails here is reported rather than retried, which is the one
// place in this loop that is true of a reading. Every other one is something the
// pass cannot go on without; this is only the audit's, and routing it through the
// retry would make a held intake — which is answered from a switch and needs no
// tracker at all — stop being answerable on a machine whose tracker is down. The
// queue below is not asked again behind a failure here: the pull's listings are
// shared (cyclelistings.go), so the queue is handed this same failure and the
// pass treats the tracker as unreadable at once. A watch waits and reads again
// with a new pull; a pass that is not watching stops.
func (s Scheduler) audit(ctx context.Context, schedule *Schedule, pull Pull) ([]beads.WorkItem, bool, []runstate.ReleasedClaim) {
	if pull.Claims == nil {
		return nil, false, nil
	}
	claimed, err := pull.claimed(ctx)
	if err != nil {
		schedule.ClaimProblem = fmt.Sprintf("what the tracker holds as claimed could not be read, so an item whose run died stays claimed and nothing will pull it: %v", err)
		return nil, false, nil
	}
	sweep, err := pull.Claims.Audit(ctx, claimed)
	var problems []string
	if err != nil {
		problems = append(problems, fmt.Sprintf("the claims the tracker holds could not be audited against the runs the harness has, so an item whose run died stays claimed and nothing will pull it: %v", err))
	}
	schedule.ReleasedClaims = append(schedule.ReleasedClaims, sweep.Released...)
	problems = append(problems, sweep.Problems...)
	// What the pass says is replaced by what this sweep found, and cleared by a
	// sweep that found nothing wrong. Unlike a stopped delivery there is no retry
	// delay here — every pull audits every claim — so on most passes a sweep with
	// no problems means the problem before it is gone. The one exception is a run
	// the audit settled whose release the tracker then refused: the settling dated
	// the run's record from the audit's own write, so the claim is not read as
	// dead again until the threshold has passed over that, and the problem line
	// goes quiet for that long before the release is tried again and said again.
	// The item is still claimed through it, so an empty line here is not proof
	// that every claim is pullable — only that this sweep found nothing it could
	// still act on.
	schedule.ClaimProblem = strings.Join(problems, "; ")
	return claimed, true, sweep.Died
}

// rebuildRunIndex rebuilds the index of run records as the session starts, and
// reports whether that is done: rebuilt, or not something the pull's runs can
// do. A rebuild that failed is said on the schedule and tried at the next pull.
func (s Scheduler) rebuildRunIndex(schedule *Schedule, pull Pull) bool {
	index, ok := pull.Runs.(ScheduleRunIndex)
	if !ok {
		return true
	}
	if err := index.RebuildRunIndex(); err != nil {
		schedule.RunIndexProblem = fmt.Sprintf("the index of run records could not be rebuilt as the session started, so a run record changed outside the harness may be missing from the runs in flight until it is; the next pull tries again: %v", err)
		return false
	}
	schedule.RunIndexProblem = ""
	return true
}

// stopLeftovers stops what runs with nothing going left running, as the
// session starts, and says in the session's log what it did where it did or
// found anything. It is taken before anything is started, so no run of this
// session can be among them.
func (s Scheduler) stopLeftovers(ctx context.Context, pull Pull) {
	if pull.Leftovers == nil {
		return
	}
	step := pull.Leftovers.Stop(ctx)
	if step.Outcome == runstate.StepSkipped || s.Log == nil {
		return
	}
	fmt.Fprintf(s.Log, "as the session started, the harness looked for processes runs left running: %s, %s\n", step.Outcome, step.Detail)
}

// ScheduleAssignees clears the assignees ended runs' claims left on
// unfinished items, once: RunOnce answers nil where it has already run. It is
// satisfied by OnceAssigneeCleanup.
type ScheduleAssignees interface {
	RunOnce(ctx context.Context) (*runstate.AssigneeCleanupRecord, error)
	Path() string
}

// Path is where the clean-up's record, with every item it cleared or left, is
// kept.
func (o OnceAssigneeCleanup) Path() string {
	if o.Records == nil {
		return ""
	}
	return o.Records.Path()
}

// clearLeftoverAssignees runs the one-time clean-up and says on the schedule
// what it did. Like the audit, nothing here stops the pass: a clean-up that
// failed is tried again on the next one.
func clearLeftoverAssignees(ctx context.Context, schedule *Schedule, pull Pull) {
	if pull.Assignees == nil {
		return
	}
	record, err := pull.Assignees.RunOnce(ctx)
	if err != nil {
		schedule.AssigneeCleanupProblem = fmt.Sprintf("the assignees ended runs' claims left on unfinished items were not cleared, and the next pass tries again: %v", err)
		return
	}
	if record != nil {
		schedule.AssigneeCleanup = "The harness " + DescribeAssigneeCleanup(*record, pull.Assignees.Path()) + "."
	}
}

// releaseSlots frees the developer slots no live worker is behind, before the
// pull counts what is free, and records what it freed on the schedule. The
// development manager is told of each from the run's own record: the health
// check her passes carry names every released run that is still in flight
// (health.ClassSlotReleased), with what the release did and what would finish
// the run. Each release is also appended to the notes of the run's work item,
// in the words written on the run, so a reader of the item sees when its slot
// was given back and why. What could not be read or written is said beside the
// pull and stops nothing, because a pull that frees nothing still counts
// exactly as before.
func (s Scheduler) releaseSlots(ctx context.Context, schedule *Schedule, pull Pull) {
	releaser, ok := pull.Runs.(ScheduleSlotRelease)
	if !ok {
		return
	}
	released, err := releaser.ReleaseSlotsWithNoLiveWorker(ctx, s.now())
	schedule.ReleasedSlots = append(schedule.ReleasedSlots, released...)
	schedule.SlotReleaseProblem = ""
	var problems []string
	if err != nil {
		problems = append(problems, fmt.Sprintf("a developer slot with no live worker behind it could not be freed, so it may still read as taken: %v", err))
	}
	if pull.SlotReleaseNotes != nil {
		for _, slot := range released {
			if strings.TrimSpace(slot.WorkItemID) == "" {
				continue
			}
			if _, err := pull.SlotReleaseNotes.RecordOutcome(ctx, slot.WorkItemID, slotReleaseNote(slot)); err != nil {
				problems = append(problems, fmt.Sprintf("the developer slot given back from run %s was recorded on the run, but could not be appended to %s's notes: %v", slot.RunID, slot.WorkItemID, err))
			}
		}
	}
	schedule.SlotReleaseProblem = strings.Join(problems, "; ")
}

// slotReleaseNote is what a work item's notes say when the developer slot of
// its run is given back: the run, and the release in the words written on it,
// which carry the time and the reason.
func slotReleaseNote(slot runstate.ReleasedSlot) string {
	return fmt.Sprintf("Run %s: %s", slot.RunID, slot.Release.Says)
}

// diedTogether is the one stop the hold on new work counts for the runs one
// claim audit found dead together, named by the first of them and listing the
// rest, so the development manager summoned over it reads every run it ended.
func diedTogether(died []runstate.ReleasedClaim) runstate.BrakeBlockedRun {
	runs := make([]string, 0, len(died))
	for _, released := range died {
		runs = append(runs, nonEmpty(released.RunID, released.WorkItemID))
	}
	reason := fmt.Sprintf("the process carrying run %s died", runs[0])
	if len(runs) > 1 {
		reason = fmt.Sprintf("the processes carrying %d runs were found dead together, counted as one stop: %s", len(runs), strings.Join(runs, ", "))
	}
	return runstate.BrakeBlockedRun{
		RunID:      strings.TrimSpace(died[0].RunID),
		WorkItemID: died[0].WorkItemID,
		Reason:     runstate.BoundBrakeText(reason),
	}
}

// landWithoutChoosing runs the landing sweep on a pull that chooses nothing:
// because every developer slot is held, the limit on pull requests waiting for
// a person is reached, intake is held, the machine refuses to start runs, or
// checks the machine could not run are holding back new work. Closing an item
// whose document has landed starts no run and takes no slot, so none of these
// is a reason to leave it open; the Lead Product Manager decided on
// yoyodyne-ifd.428.159 that a hold on new work never stops these closes. A
// pull a restart declines may skip it, because the next pull makes it. The
// queue comes from read, which reads nothing while everything is paused; a
// reading that fails is left to the next pull, as an unreadable queue is
// everywhere else.
func (s Scheduler) landWithoutChoosing(ctx context.Context, schedule *Schedule, pull Pull, read func() *pulled) {
	if pull.Landings == nil {
		return
	}
	reading := read()
	if reading == nil {
		return
	}
	reading.queue.Entries = s.land(ctx, schedule, pull, reading.queue.Entries, reading.items)
}

// land closes the conversation-carried entries whose landing is in the
// repository, records what it did on the schedule, and returns the queue with
// the closed entries taken out of it.
//
// Nothing here stops the pass, for the reason the audit above does not: a
// close that failed costs the pass nothing it was doing, so it is reported
// beside the pull rather than in place of it. What the pass says is replaced by
// what this sweep found, and cleared by a sweep that found nothing wrong —
// every pull reads every landing, so a sweep with no problems means the
// problem before it is gone or the item it was about is closed.
func (s Scheduler) land(ctx context.Context, schedule *Schedule, pull Pull, entries []backlog.Entry, items map[string]beads.WorkItem) []backlog.Entry {
	if pull.Landings == nil {
		return entries
	}
	sweep, err := pull.Landings.Settle(ctx, entries, items)
	var problems []string
	if err != nil {
		problems = append(problems, fmt.Sprintf("the landings of conversation-carried work could not be read, so an item whose design has landed stays open until somebody closes it: %v", err))
	}
	problems = append(problems, sweep.Problems...)
	schedule.LandingProblem = strings.Join(problems, "; ")
	if len(sweep.Landed) == 0 {
		return entries
	}
	schedule.Landed = append(schedule.Landed, sweep.Landed...)
	closed := make(map[string]bool, len(sweep.Landed))
	for _, landed := range sweep.Landed {
		closed[landed.WorkItemID] = true
	}
	remaining := make([]backlog.Entry, 0, len(entries))
	for _, entry := range entries {
		if !closed[entry.ID] {
			remaining = append(remaining, entry)
		}
	}
	return remaining
}

// priceRun is what one finished run cost, from the recorded evidence. A run that
// never got as far as a record is priced at nothing because there is nothing to
// price, which is the truth about a start that failed before it began; evidence
// that exists and cannot be read is reported rather than assumed to be free, and
// under a budget that report is what stops the session.
//
// A pass with nothing to price with reaches here only when nothing is bounded,
// because a budget without a way to measure it is refused at the pull. So the
// nil is silence about a pass nobody asked to bound rather than a bound quietly
// dropped.
func priceRun(spend ScheduleSpend, outcome Outcome) (float64, string) {
	if spend == nil || strings.TrimSpace(outcome.RunID) == "" {
		return 0, ""
	}
	price, err := spend.Price(outcome.WorkItemID)
	if err != nil {
		return 0, fmt.Sprintf("what run %s cost could not be read, so the session's spend is a floor rather than a total: %v", outcome.RunID, err)
	}
	for _, run := range price.Runs {
		if run.RunID != outcome.RunID {
			continue
		}
		if !run.Known() {
			return 0, fmt.Sprintf("run %s left no evidence to price, so the session's spend is a floor rather than a total: %s", run.RunID, run.Unknown)
		}
		if !run.Complete() {
			return run.CostUSD, fmt.Sprintf("run %s could be priced from only part of its evidence, so the session's spend shown is at least what it cost rather than all of it: %s", run.RunID, run.Incomplete)
		}
		return run.CostUSD, ""
	}
	return 0, fmt.Sprintf("run %s is not among the recorded runs of %s, so the session's spend is a floor rather than a total", outcome.RunID, outcome.WorkItemID)
}

// blockedRun reports a run that ended without getting its work anywhere: it
// failed outright, or it stopped on a durable blocker. Both are the storm the
// brake counts, and neither is a run somebody is owed a continuation of.
//
// A paused run is never one, whatever else came back with it: it is owed a
// continuation. Nor is a run whose record names a stop cause outside the work —
// a move to a new build, a provider that refused the login, the forge's retries
// running out — or a stop the operator or the development manager asked
// for, because the brake counts verdicts on a change, and those are verdicts on
// nothing. The cause is the one the run recorded where it stopped, sorted by
// runstate.StopKeptOutOfHoldAfter rather than decided again here, so the
// harness's own step failing around the run, a cancellation whose origin is not
// recorded, a publishing failure, and a cause this build does not recognise
// are counted.
func (s Started) blockedRun() bool {
	if s.Outcome.Paused || s.stoppedOutsideTheWork() || s.itemStatusRefused {
		return false
	}
	return s.Failure != "" || s.Outcome.Blocked
}

// stoppedOutsideTheWork reports a run whose record names a stop cause the
// brake leaves out of its count (runstate.StopKeptOutOfHoldAfter, read with the
// waits the run recorded so the forge's retries running out stay out). A record
// that names no cause is not read as one: a cause nobody recorded is not
// excused.
func (s Started) stoppedOutsideTheWork() bool {
	class := s.Outcome.StopClass
	return class != "" && runstate.StopKeptOutOfHoldAfter(class, s.Outcome.Retries)
}

// unrecognisedStop is the stop cause the run recorded where this build does
// not recognise it, and empty otherwise. The brake counts such a stop, and the
// session's log names the cause each time it is met so whoever reads it can
// see what the harness did not know how to sort.
func (s Started) unrecognisedStop() runstate.StopClass {
	class := s.Outcome.StopClass
	if class == "" || runstate.StopRecognised(class) {
		return ""
	}
	return class
}

// endedOutsideTheWork reports a run something outside the work ended or put
// down: the environment, the provider turning it away, a stop cause outside the
// work on its record, or a pause for the session's own move to a new build, for
// the provider being stopped on time, or for a provider nobody is logged into or
// nobody can reach. It is what a probe ending this way is read as — not a
// blocking, and not a reason to wait a whole cooldown for the next probe either.
func (s Started) endedOutsideTheWork() bool {
	if s.environmental || s.providerAway() || s.stoppedOutsideTheWork() {
		return true
	}
	if !s.Outcome.Paused {
		return false
	}
	_, outage := runstate.PausedForProviderOutage(s.Outcome.PauseCause)
	return s.Outcome.RedeployStop != nil || s.Outcome.ProviderStop != "" || outage
}

// providerAway reports a start the provider turned away before any run was
// recorded, because nobody was logged into it or nobody could reach it. It is
// read from the failure the dispatch reported rather than from anything the
// scheduler remembers, so a pull that met it counts it the same whether or not
// an outage store was wired.
//
// A dispatch refused because the provider did not put the developer's launch
// settings in force is the same ending: the item is as startable as it was, and
// the record of the hold is what the next pull reads.
func (s Started) providerAway() bool {
	return s.awayCause != "" || s.settingsHeld
}

// idlePoll is what one pull found while it started nothing, in the product
// manager's own order: every item it met, and the class it met it in.
//
// It is this pull's reading rather than the session's memory, and that is the
// whole of what makes it worth recording. What it produces is read at the moment
// somebody is deciding whether the harness is working at all, so a count carried
// over from an earlier poll would be an account of a queue that has since
// changed.
//
// The classes, the grouping, and the words are the read model's rather than this
// package's. Two surfaces answering "why is nothing happening" from their own
// readings is the disagreement one derivation exists to prevent, and it cost a
// page on 2026-09-06: see internal/readmodel/passedover.go.
type idlePoll struct {
	passed []readmodel.PassedOverItem
}

// pass records one item this poll left where it was. The role is empty for every
// class but the conversation-carried one, which is the only class whose answer
// is a person rather than a wait.
func (p *idlePoll) pass(id string, class runstate.PassedOverClass, role domain.AgentRole) {
	p.passed = append(p.passed, readmodel.PassedOverItem{ID: id, Class: class, Role: role})
}

// passTried records one item this session has already started and will not start
// again, with what excluded it. It is one of the two classes that carry a
// reason, and both carry one because their cause is not somewhere a reader can go
// and look: every other exclusion names a state of the item, the queue, or the
// machine, and these name a run only this process remembers.
func (p *idlePoll) passTried(id, reason string) {
	p.passed = append(p.passed, readmodel.PassedOverItem{
		ID:     id,
		Class:  runstate.PassedOverAlreadyTried,
		Reason: reason,
	})
}

// passWindow records one item this session is holding until the provider's
// usage window that stopped its run resets. It carries its reason for the reason
// passTried does — only this process remembers the run — and it is a class of
// its own because nothing about the item was tried and found wanting.
func (p *idlePoll) passWindow(id, reason string) {
	p.passed = append(p.passed, readmodel.PassedOverItem{
		ID:     id,
		Class:  runstate.PassedOverWaitingOnUsageWindow,
		Reason: reason,
	})
}

// passedOver is what this poll left where it was, grouped as every reader of it
// reads it and counted against the queue it was read from. It is what the
// session records, and what the idle line and the stall alarm are both rendered
// from.
func (p idlePoll) passedOver(queue backlog.Queue) runstate.PassedOver {
	return readmodel.GroupPassedOver(p.passed, len(queue.Entries))
}

// plural counts something in words, so a line an operator reads says "1 run"
// rather than "1 run(s)". The parenthesised plural is what a status line looks
// like when nobody read it out loud.
func plural(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", count, many)
}

// conversationExecutedReason says that the work was admitted for something other
// than a developer run, and that this is not a wait. Every other deferral here
// ends when something clears — a directive resolved, a child closed, a run
// finished — and this one ends when somebody opens the conversation the item
// names, which is why it says so rather than reading like a queue that will move
// on its own.
func conversationExecutedReason(executor domain.WorkItemExecutor) string {
	return fmt.Sprintf("its executor is %q rather than a developer run, so nothing a run can do would carry it out; the item is done in the conversation it names, and it is passed over here rather than waiting for anything", executor)
}

// passedOverReason says why an unready entry is being named rather than counted,
// and says nothing for the entries that are counted. Five kinds are named: work
// no run can carry, work somebody parked, work labelled as waiting on the
// architect's design, work somebody is holding, and work held by a step only a
// person can take. None of the five is a wait on anything the
// harness will finish, and the order between them is the order the queue's own
// account gives — an item in more than one is told the thing that would still
// hold once the others lifted.
func passedOverReason(entry backlog.Entry) (string, bool) {
	switch {
	case !entry.Executor.DeveloperRun():
		return conversationExecutedReason(entry.Executor), true
	case entry.Parking.Parked():
		return parkedReason(entry.Parking), true
	case entry.NeedsDesign:
		return needsDesignReason(entry.NeedsDesignSince), true
	case entry.Awaiting != "" && !entry.AwaitingLanding:
		return heldReason(entry), true
	case entry.HumanGates.Holds():
		return entry.Hold(), true
	default:
		return "", false
	}
}

// unreadyClass is which class an unready entry is passed over in, and it makes
// the same distinction passedOverReason does and in the same order: work no run
// can carry, then work somebody parked, then work waiting on the architect's
// design, then work somebody is holding, then work
// held by a step only a person can take, then everything that is genuinely
// waiting for something. An item in more than one is told the thing that would
// still hold once the others lifted.
//
// A held item is one of four classes rather than one, because what each waits
// for differs: a stoppage nobody has decided about waits on the development
// manager, a decision she recorded waits on the harness, and a decision to wait
// waits on the work item or the time it names. The queue already knows which —
// the hold says so, and a wait that is over or can never end is no longer on it
// (readmodel's endWaits) — and reporting a decided one as undecided sends a
// reader to somebody who owes nothing.
// A gated item is a third mover again — the person whose step it is — and is its
// own class for the same reason.
func unreadyClass(entry backlog.Entry) runstate.PassedOverClass {
	switch {
	case !entry.Executor.DeveloperRun():
		return runstate.PassedOverCarriedInConversation
	case entry.Parking.Parked():
		return runstate.PassedOverParked
	case entry.NeedsDesign:
		return runstate.PassedOverWaitingOnDesign
	case entry.AwaitingCarryOut:
		return runstate.PassedOverAwaitingCarryOut
	case entry.AwaitingWork != "":
		return runstate.PassedOverAwaitingWork
	case entry.AwaitingUntil != nil:
		return runstate.PassedOverAwaitingTime
	case entry.Awaiting != "" && !entry.AwaitingLanding:
		return runstate.PassedOverAwaitingDecision
	case entry.HumanGates.Holds():
		return runstate.PassedOverWaitingOnAPerson
	default:
		// A child waiting on its parent's change to land is waiting on other work,
		// exactly as one waiting on a dependency is: it clears by itself.
		return runstate.PassedOverWaitingOnOtherWork
	}
}

// heldReason says that the item is somebody's to release, and what they have to
// decide or carry out. Like the parking above it is not a wait, and it is named
// against the item for the same reason: the count it would otherwise disappear
// into is work that becomes pullable on its own, and this never does.
//
// Naming it is the whole of what the status field could not do. A blocked status
// says one word about a stoppage nobody has decided and about work whose every
// blocker closed months ago, so a queue that reported both as unready reported
// nothing anybody could act on — which is how 41 items, two of them p0, went a
// morning without one line saying which of them were waiting on a person.
//
// It opens on which of the waits unreadyClass tells apart this is, because that
// is what says who to go to. The words after it are the hold's own account, which
// is what the health reading says of the item too.
func heldReason(entry backlog.Entry) string {
	held := "it is held for a decision nobody has made and this is not a wait for anything"
	switch unreadyClass(entry) {
	case runstate.PassedOverAwaitingCarryOut:
		held = "it is held for the carry-out of a decision already recorded and this is not a wait for anything"
	case runstate.PassedOverAwaitingWork:
		held = "it is held by the development manager's decision to wait on " + entry.AwaitingWork
	case runstate.PassedOverAwaitingTime:
		held = "it is held by the development manager's decision to wait until " + localStamp(*entry.AwaitingUntil)
	}
	return fmt.Sprintf("%s: %s. Until that is settled, it is passed over at every pull",
		held, singleLine(entry.Awaiting, maxScheduleReasonBytes))
}

// parkedReason says that the work was deliberately taken out of reach, and says
// what decided it. Like the executor above it is not a wait, and unlike every
// other deferral here nothing clears it but a person releasing the item.
//
// It says the queue depth outright, because that is the misreading it exists to
// end. Parking used to be expressed as the bottom of the order, which reads as
// "last" to everything that pulls — so a queue with nothing else left took it,
// and the run cost $34.38 to fail at work somebody had already decided to defer.
// A pull that reaches a parked item now says it will never take it, however
// little else there is.
func parkedReason(parking domain.WorkItemParking) string {
	return fmt.Sprintf("it is parked, so no pull selects it however far the queue drains and this is not a wait for anything: %s. Releasing it is the Lead Product Manager's, and until they do it is passed over at every pull",
		singleLine(parking.Reason(), maxScheduleReasonBytes))
}

// needsDesignReason says that the item carries the needs-design label, in the
// queue's own words, and that this is not a wait the queue drains towards: like
// a parking, nothing clears it but somebody acting, here the architect. It says
// since when the item has waited where the harness's record of that was read.
func needsDesignReason(since time.Time) string {
	return "it is " + backlog.NeedsDesignHoldSince(since) + ". It is passed over at every pull until the label is removed, however far the queue drains"
}

// unreadyReason says that the item asks for something the tree does not have,
// and names each unmet prerequisite with the read that found it and who releases
// it. Like the parking and the hold above it is not a wait: the pinpoint half
// clears when the code lands, and the stated half never clears until somebody
// acts, so the reason says who.
//
// It is named against the item rather than counted, for the reason those two are:
// the count it would otherwise disappear into is work that becomes pullable on
// its own, and an item nothing in the tracker holds back and nothing in the tree
// serves is exactly the item a reader would otherwise expect to see start.
func unreadyReason(unmet []readiness.Unmet) string {
	return fmt.Sprintf("the tree does not meet what it asks for, so it is passed over at every pull rather than dispatched: %s",
		singleLine(readiness.Describe(unmet), maxScheduleReasonBytes))
}

// brakedReason says which brake stopped the line, because what an operator does
// about it depends entirely on which one it was. It reads that off the hold
// rather than off whether this session happens to have braked: a session that
// answered from its own state named the operator for a hold its own brake had
// placed, and named its brake for a hold the operator had placed before it
// tripped.
func brakedReason(hold runstate.IntakeHold) string {
	// What the surfaces reading this already say is that the session is choosing
	// nothing, so this adds the one thing they do not: what lifts the hold. The
	// operator's does not clear itself; the brake's says who is deciding it and
	// what the harness does if nobody does.
	return hold.Says() + ", and " + hold.Standing()
}

// brakedMover is whose move a braked poll is, where the hold's own record says.
// It is empty for the operator's hold and for a brake hold from before the
// brake worked its own holds, so the surfaces reading it fall back to what they
// said about a held intake before: that it is the operator's.
func brakedMover(hold runstate.IntakeHold) string {
	if !hold.Braked() {
		return ""
	}
	return hold.Whose()
}

// opening says what the session was started to do, which is the first thing its
// log holds and the only line a session that dies immediately will ever write.
func (s Scheduler) opening() string {
	if !s.Watching {
		return "draining what is ready"
	}
	opening := "watching the backlog until stopped"
	if s.Limit > 0 {
		opening += fmt.Sprintf(", stopping after %d run(s)", s.Limit)
	}
	if s.Budget > 0 {
		opening += fmt.Sprintf(", within a budget of $%.2f", s.Budget)
	}
	return opening
}

// sleep waits out one interval between readings of the queue.
func (s Scheduler) sleep(ctx context.Context, interval time.Duration) bool {
	if s.Sleep != nil {
		return s.Sleep(ctx, interval)
	}
	timer := time.NewTimer(interval)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// interval is the tick a free slot is refilled on while a run of this session
// goes on beside it.
func (s Scheduler) interval(interval time.Duration) <-chan time.Time {
	if s.Interval != nil {
		return s.Interval(interval)
	}
	return time.After(interval)
}

func (s Scheduler) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now().UTC()
}

// session records what the pass is doing, once per change rather than once per
// poll. A session idling all night writes one line, which is what makes the log
// worth reading and what makes a line appearing in it mean something.
//
// A drain records nothing at all: it is a command somebody is waiting on the
// return of, and the schedule it returns is the account of it.
func (s Scheduler) session(schedule *Schedule) *watchSession {
	if !s.Watching || s.Sessions == nil {
		return &watchSession{}
	}
	return &watchSession{to: s.Sessions, now: s.now, schedule: schedule}
}

// account is what a session says about the state it is entering: why it is in
// it, how many developer runs it can see in flight, and the conversation that
// has to act before its answer changes where there is one.
//
// The last two are on the account rather than folded into the prose because
// something other than a person reads them. The reason is a sentence, and whose
// move follows an idle poll is a fact a channel closes its message on — derived
// from these fields rather than parsed back out of the words.
type account struct {
	reason  string
	running int
	// executor is the conversation the session is waiting on, and unreadable marks
	// the poll that chose nothing because the harness itself could not be read.
	// They are the two states whose next move is not an admission, and they are
	// carried as facts rather than left in the prose because the clause a channel
	// closes on is derived from them.
	executor   domain.WorkItemExecutor
	unreadable bool
	// window is the provider's usage window this poll was made inside, where the
	// session is inside one. It is a value rather than a pointer because an account
	// is compared with the one before it to decide whether anything is news, and a
	// pointer would make two identical accounts two different ones.
	window providerWindow
	// passedOver is the same account the reason states, in the classes every
	// reader of it reads rather than in prose. It travels so that a surface which
	// has to answer a question about the queue reads the answer this poll already
	// came to, rather than deriving a second one from the silence around it.
	passedOver runstate.PassedOver
	// mover is whose move a braked poll is, in the hold's own words, where the
	// hold carries them. It is empty everywhere else.
	mover string
	// drain is the session's drain as this account was said under it, filled in
	// by the session rather than the caller: a bound reached is news even where
	// nothing else about the poll changed.
	drain runstate.WatchDrain
}

// sameDrain reports two drains as the same drain. It is a function rather
// than a comparison because the waits on running checks are a slice.
func sameDrain(a, b runstate.WatchDrain) bool {
	return reflect.DeepEqual(a, b)
}

// same reports two accounts as the same account, which is what makes a poll that
// found what the poll before it found no news. It is a method rather than the
// comparison the caller used to make because the classes carry a slice, and a
// slice is not something Go will compare for us.
func (a account) same(other account) bool {
	if a.reason != other.reason || a.running != other.running ||
		a.executor != other.executor || a.unreadable != other.unreadable ||
		a.window != other.window || a.mover != other.mover || !sameDrain(a.drain, other.drain) {
		return false
	}
	if a.passedOver.Admitted != other.passedOver.Admitted ||
		len(a.passedOver.Groups) != len(other.passedOver.Groups) {
		return false
	}
	for index, group := range a.passedOver.Groups {
		against := other.passedOver.Groups[index]
		if group.Class != against.Class || group.Role != against.Role ||
			group.Count != against.Count || !slices.Equal(group.Items, against.Items) {
			return false
		}
	}
	return true
}

// providerWindow is the provider refusing this session for want of capacity: that
// it is, and when the provider said it lifts.
//
// It is what a run brings back rather than anything this package asks for. A run
// that meets an exhausted limit writes the deadline into its own durable state
// and hands the session an outcome carrying it, so the session knows the window
// without making a provider call of its own — and the moment it knows is the
// moment it can say so.
type providerWindow struct {
	waiting  bool
	resetsAt time.Time
}

// standing reports a window that has not lifted yet. A window whose deadline has
// passed accounts for nothing: the session goes back to saying what it actually
// found, and the watchdog goes back to being able to catch a session that has
// stopped working.
func (w providerWindow) standing(now time.Time) bool {
	return w.waiting && (w.resetsAt.IsZero() || now.Before(w.resetsAt))
}

// windowFrom is the provider window a finished run came back inside, or none.
//
// Only an exhausted usage limit counts. A transient server overload lifts in
// seconds and is waited out inside the run, so a session that reported itself
// held by one would be describing a wait that was already over; and a run parked
// for an operator hold, a directive, or work it depends on is waiting on
// something the surfaces already say.
func windowFrom(outcome Outcome) providerWindow {
	// A run the window stopped rather than parked brought the same answer back,
	// and the item it gave up waits on exactly that reset.
	if resetsAt, windowed := usageWindowReset(outcome); windowed {
		return providerWindow{waiting: true, resetsAt: resetsAt}
	}
	if !outcome.Paused || outcome.PauseCause != runstate.PauseUsageLimit {
		return providerWindow{}
	}
	window := providerWindow{waiting: true}
	if outcome.UsageLimitResetsAt != nil {
		window.resetsAt = outcome.UsageLimitResetsAt.UTC()
	}
	return window
}

// windowReason is what the session says about a poll made inside a provider's
// usage window: the window first, because it is the whole of why nothing
// started, and what the poll otherwise found behind it, because the queue is
// still what will be pulled when the window lifts.
func windowReason(window providerWindow, found string) string {
	said := readmodel.ProviderWindow{Waiting: true, ResetsAt: window.resetsAt}.Says()
	if strings.TrimSpace(found) == "" {
		return said
	}
	return said + "; " + found
}

// drainRecheck is how long a session whose drain bound has run out waits before
// looking again at a hosted run that had not reached its claim when the bound
// was applied. Such a run is seconds from a phase it can be stopped at, so the
// look is cheap to repeat and expensive to make into a cancelled dispatch.
const drainRecheck = 5 * time.Second

// redeployDrain is the session's wait to restart into a build deployed over it:
// since when, under what bound, and whether the bound has run out.
//
// The bound is watched two ways, and both are needed. The timer is what ends a
// wait the session is inside — a collect blocked on a run in its second hour —
// and the clock is what catches a bound that ran out while the session was busy
// with something else, a recurring firing say, and only now got back to the top
// of its loop.
type redeployDrain struct {
	active       bool
	since        time.Time
	limit        time.Duration
	boundReached bool
	// promoting is how many hosted runs the last look past the bound left going
	// at their promotion, and promotingSince when the session began waiting on
	// them; see promoted.
	promoting      int
	promotingSince time.Time
	// checkWaits is the hosted runs the last look past the bound left going
	// because a check was running in them, each asked to stop before its next
	// check, and publishing the document landing runs it waited for, hosted
	// ones and those its recurring passes have going. Both are rewritten at
	// every look.
	checkWaits []runstate.WatchCheckWait
	publishing int
	// keptGoing is how many hosted runs the last look past the bound left
	// working because a check it waits for was still running (stopHosted).
	// pausedSince and pausedBy are when the hold a later pull can end began and
	// what began it, and stoppedSince the first run the session stopped for the
	// move, which no pull ends (paused, pulling).
	keptGoing    int
	pausedSince  time.Time
	pausedBy     runstate.DrainHold
	stoppedSince time.Time
	// unstoppable is how many promotions and document landings the last look
	// past the bound left the restart waiting on, which nothing the session can
	// stop shortens; developing is how many runs at their developer attempt
	// that look left going because of them (stopHosted). Both are rewritten at
	// every look.
	unstoppable int
	developing  int
	// unready is how many hosted runs the last look past the bound could not
	// stop yet: one with no phase recorded, or a check stage still recording its
	// verdict. Giving up a wait on a check does not bring the restart sooner
	// while one is left (idleBesideCheckWaits).
	unready int
	// stopping is how many hosted runs the session has stopped for the restart
	// and is still waiting to hear back from (stopHosted).
	stopping int
	// due fires when the bound runs out. It is nil until the drain is armed with
	// a bound, and a nil channel is one a select never chooses.
	due   <-chan time.Time
	timer *time.Timer
	// foundInPull is the drain having begun inside the pull now under way,
	// because the session's timer found the move due while the pull was at
	// work (movewatch.go). That pull starts nothing more, so the move is not
	// held by work it found after the move fell due; the pulls after it are
	// made under the drain like any other.
	foundInPull bool
}

// begin is the deploy having been found. The bound the last pull read is what
// the drain starts under; a session that finds the deploy before its first pull
// is armed by that pull instead.
func (d *redeployDrain) begin(now time.Time) {
	d.active = true
	d.since = now
	limit := d.limit
	d.limit = 0
	d.arm(limit, now)
}

// arm gives the drain its bound, or a new one where the configuration moved
// under it. Before the deploy is found it only remembers the bound the pull
// read. The timer runs from now for what is left of the bound rather than for
// the whole of it, so a bound read a poll after the deploy was found does not
// extend the wait by a poll.
func (d *redeployDrain) arm(limit time.Duration, now time.Time) {
	if limit <= 0 || limit == d.limit {
		return
	}
	d.limit = limit
	if !d.active {
		return
	}
	if d.timer != nil {
		d.timer.Stop()
	}
	d.timer = time.NewTimer(max(d.deadline().Sub(now), 0))
	d.due = d.timer.C
}

func (d redeployDrain) deadline() time.Time { return d.since.Add(d.limit) }

// redeployCheckWaitCeiling is how long past the drain bound a session waits for
// checks already running in its runs before it stops them too and restarts.
// Without it the wait runs to each check's own limit, which can be an hour,
// and the scheduler stays on the old build for all of it, filling its free
// developer slots meanwhile (declinesDeveloperStarts). A check stopped here runs again on
// the new build, which costs the machine that check's time; ten minutes is
// long enough for a check that is nearly done to finish and short enough that
// the scheduler is on a landed build within the drain bound and this of
// finding the deploy. A merge queue's candidate checks are not held to it: a
// move never cuts one off, and none starts once the move is due
// (queueCheckStages), so each is waited for to its own end or its own limit.
// A promotion and a document landing are also waited for to their end,
// because stopping either part-way is worse than the wait, and the session's
// line names each.
const redeployCheckWaitCeiling = 10 * time.Minute

// checksCeiling is the moment past which no check running in a run holds the
// restart. A merge queue's candidate checks have no such moment.
func (d redeployDrain) checksCeiling() time.Time {
	return d.deadline().Add(redeployCheckWaitCeiling)
}

// reached marks the bound as having run out, however that was found.
func (d *redeployDrain) reached() { d.boundReached = true }

// paused marks the moment the restart began holding work back for the move,
// and what held it: a start into a free seat it declined, a recurring pass or
// merge queue pass that was due and that it did not start, or a run it
// stopped. What the move held is reckoned from it (runstate.BuildMoves), so
// later moments of the same hold leave it as it is. A run stopped for the move
// is held until the session on the new build continues it, so its moment is
// kept apart, where no pull ends it.
func (d *redeployDrain) paused(now time.Time, by runstate.DrainHold) {
	if !d.active {
		return
	}
	if by == runstate.DrainHoldRunStopped {
		if d.stoppedSince.IsZero() {
			d.stoppedSince = now
		}
		return
	}
	if d.pausedSince.IsZero() {
		d.pausedSince, d.pausedBy = now, by
	}
}

// pulling is a pull while the session drains that fills a free seat, or that
// finds every seat taken, which ends a hold begun by a declined start or a
// pass not started: nothing waits on a free seat, so the move is not holding
// that work back, and the hold that leads to the restart is counted from when
// it begins again rather than from a hold that ended. A busy factory whose
// pulls find every seat taken all the time it winds down is the case this
// keeps to its restart; a seat left empty a poll before the bound and then
// filled again while the move waits for a merge queue check is another. A run
// already stopped for the move stays held (paused).
func (d *redeployDrain) pulling() { d.pausedSince, d.pausedBy = time.Time{}, "" }

// held is when the hold that leads to the restart began and what began it:
// the earlier of the hold a pull can end and the first run stopped for the
// move. Zero is a drain that holds nothing back.
func (d redeployDrain) held() (time.Time, runstate.DrainHold) {
	switch {
	case d.stoppedSince.IsZero():
		return d.pausedSince, d.pausedBy
	case d.pausedSince.IsZero() || d.stoppedSince.Before(d.pausedSince):
		return d.stoppedSince, runstate.DrainHoldRunStopped
	}
	return d.pausedSince, d.pausedBy
}

// waitingOnQueue reports the restart, past the bound, waiting for a merge
// queue candidate's check to finish. The restart cannot come before that
// check ends, and the move never cuts it off for a free seat, so a seat left
// empty meanwhile would only be idle: developer runs go on starting, and the
// hold on new starts begins with the restart itself.
func (d redeployDrain) waitingOnQueue() bool {
	if !d.boundReached {
		return false
	}
	for _, wait := range d.checkWaits {
		if wait.Queue != "" {
			return true
		}
	}
	return false
}

// promoted records how many hosted runs a look past the bound left going at
// their promotion. The wait is dated from the first look that found one and
// keeps that date while any remains, so a reader is told how long the restart
// has been waiting on a promotion rather than when it was last looked at.
func (d *redeployDrain) promoted(count int, now time.Time) {
	switch {
	case count == 0:
		d.promotingSince = time.Time{}
	case d.promoting == 0 || d.promotingSince.IsZero():
		d.promotingSince = now
	}
	d.promoting = count
}

// stop releases the timer, for a session ending however it ends.
func (d *redeployDrain) stop() {
	if d.timer != nil {
		d.timer.Stop()
	}
}

// expired reports the bound having run out: the timer fired, or the clock has
// passed the deadline. A drain not yet armed with a bound has not expired,
// whatever the clock says, because a bound of nothing is not a bound of zero.
func (d redeployDrain) expired(now time.Time) bool {
	if !d.active || d.limit <= 0 {
		return false
	}
	return d.boundReached || !now.Before(d.deadline())
}

// declinesStarts reports the drain being too close to its bound, or past it,
// for a pull into a free seat to be worth making — a run started now would only
// be stopped — and how far off the bound is, which is nothing once it has run
// out.
func (d redeployDrain) declinesStarts(poll time.Duration, now time.Time) (time.Duration, bool) {
	if !d.active {
		return 0, false
	}
	if d.foundInPull {
		return max(d.deadline().Sub(now), 0), true
	}
	if d.limit <= 0 {
		return 0, false
	}
	if d.boundReached {
		return 0, true
	}
	remaining := d.deadline().Sub(now)
	if remaining > poll {
		return remaining, false
	}
	return max(remaining, 0), true
}

// declinesDeveloperStarts is declinesStarts for work that takes a developer
// slot. Past the bound it declines nothing while the restart is waiting on a
// promotion or a document landing: those cannot be stopped, so the restart is
// not coming at the next look whatever is started, and a slot left empty
// meanwhile is a slot idle with work waiting. A run started then is at its
// developer attempt, which the session leaves going until nothing of that
// kind is left and then stops for the session that comes back to continue
// (stopHosted). The same holds while the restart waits for a running check,
// a merge queue candidate's (waitingOnQueue) or one inside one of the
// session's own runs (waitForRunningCheck), which can last up to
// redeployCheckWaitCeiling past the bound: the restart cannot come before that
// check ends, so a run started then is left working beside the session's
// others until it does, and is then stopped with them for the restart,
// keeping its work for the session that comes back.
func (d redeployDrain) declinesDeveloperStarts(poll time.Duration, now time.Time) (time.Duration, bool) {
	if d.boundReached && (d.unstoppable > 0 || len(d.checkWaits) > 0) {
		return 0, false
	}
	return d.declinesStarts(poll, now)
}

// declinesPasses reports a session draining to restart that starts no new
// recurring pass, and how far off the bound is. It is the test developer work
// is held to (declinesDeveloperStarts): a pass started with the bound less
// than one poll away, or past it, would only be cut off part-way by the
// restart and have to be taken again on the new build. Past the bound it
// declines nothing while the restart waits on a promotion, a document landing
// or a merge queue candidate's check, because the restart is not coming at the
// next look whatever is started. Unlike a developer start, it is still
// declined while only a check inside one of the session's own runs is waited
// for: a pass started then would be cut off when that check ends, while a run
// started then is paused with its work kept.
func (d redeployDrain) declinesPasses(poll time.Duration, now time.Time) (time.Duration, bool) {
	if !d.active {
		return 0, false
	}
	if d.boundReached && (d.unstoppable > 0 || d.waitingOnQueue()) {
		return 0, false
	}
	return d.declinesStarts(poll, now)
}

// stopPassesForRestart stops every recurring pass a session restarting past its
// drain bound still has taking its turns, and names each on the restart's
// record, so what held the restart past its limit can be read off it
// (ScheduleDrain.LateSays). Each pass records its own stop as it ends
// (Trigger.run).
func stopPassesForRestart(schedule *Schedule, firings *recurringFirings, stop RedeployDrain) {
	if schedule.Drain != nil {
		for _, task := range firings.passes() {
			if !slices.Contains(schedule.Drain.PassesStopped, task) {
				schedule.Drain.PassesStopped = append(schedule.Drain.PassesStopped, task)
			}
		}
		slices.Sort(schedule.Drain.PassesStopped)
	}
	firings.cancel(stop)
}

// passesHeldSays is what a session says the first time it holds a recurring
// pass back for the restart.
func passesHeldSays(boundIn time.Duration, reached bool) string {
	if reached {
		return "no new recurring pass is started: the limit for the restart onto the new build has run out, so a pass started now would only be cut off part-way; the session that comes back takes every pass that falls due meanwhile"
	}
	return fmt.Sprintf("no new recurring pass is started: the limit for the restart onto the new build runs out within %s, sooner than the next poll, so a pass started now would only be cut off part-way; the session that comes back takes every pass that falls due meanwhile",
		max(boundIn, time.Second).Round(time.Second))
}

// stepDownSays is what a pull declining starts for the move says of a
// decision it leaves standing.
func (d redeployDrain) stepDownSays() string {
	if d.foundInPull {
		return movedInPullSays
	}
	return "this session is stepping down to restart on a newly deployed build and starts nothing new before then; the session that replaces it attempts it at its first pull"
}

// found is what the session says the moment it finds the deploy: what it will
// do, and under what bound.
func (d redeployDrain) found(hosting int) string {
	said := "a build was deployed over the one this session was started from; it restarts into it the moment it hosts no run"
	if recorded := d.record(hosting); recorded != nil {
		return said + ", and is " + recorded.Says()
	}
	return said + ", and is draining under the bound its next pull reads"
}

// record is the drain as the watch log carries it, against the runs the session
// is hosting at that moment. A drain not yet armed with a bound records the
// bound it will be given at the next pull as nothing, which the log refuses, so
// it is recorded only once armed; the transition before that carries the
// deploy in its reason.
func (d redeployDrain) record(hosting int) *runstate.WatchDrain {
	if !d.active || d.limit <= 0 {
		return nil
	}
	recorded := &runstate.WatchDrain{
		Since:        d.since,
		BoundSeconds: int64(d.limit / time.Second),
		Until:        d.deadline(),
		Hosting:      hosting,
		BoundReached: d.boundReached,
	}
	if d.boundReached && d.promoting > 0 {
		recorded.Promoting, recorded.PromotingSince = d.promoting, d.promotingSince
	}
	if d.boundReached && len(d.checkWaits) > 0 {
		recorded.CheckWaits = slices.Clone(d.checkWaits)
		recorded.Checking = len(d.checkWaits)
		for _, wait := range d.checkWaits {
			if wait.Until.After(recorded.ChecksUntil) {
				recorded.ChecksUntil = wait.Until
			}
			if wait.Queue != "" && wait.Until.After(recorded.QueueChecksUntil) {
				recorded.QueueChecksUntil = wait.Until
			}
		}
	}
	if d.boundReached {
		recorded.Publishing = d.publishing
		recorded.KeptGoing = d.keptGoing
		recorded.Unready = d.unready
		recorded.Stopping = d.stopping
	}
	recorded.PausedSince, recorded.PausedBy = d.held()
	return recorded
}

// waitingOn is what the restart is waiting for past the bound, as one string
// that changes whenever the waits do: a session says its drain again when it
// does, so the line a reader is shown names the runs it is waiting on now.
func (d redeployDrain) waitingOn() string {
	if !d.boundReached {
		return ""
	}
	var parts []string
	for _, wait := range d.checkWaits {
		parts = append(parts, wait.RunID+" "+wait.Check)
	}
	return fmt.Sprintf("%v promoting=%d publishing=%d", parts, d.promoting, d.publishing)
}

// holdingRestart says in plain words what the restart is waiting for past the
// bound, as the last look found it: each run finishing a check, by run and
// check, and how many are landing their change, landing a document, not yet at
// a step they can be continued from, or stopped and still recording where they
// got to.
func (d redeployDrain) holdingRestart() string {
	var waits []string
	if d.promoting > 0 {
		waits = append(waits, plural(d.promoting, "run", "runs")+" landing on the target branch")
	}
	for _, wait := range d.checkWaits {
		if wait.Queue != "" {
			waits = append(waits, fmt.Sprintf("the merge queue for %s to finish the check %s", wait.Queue, wait.Check))
			continue
		}
		waits = append(waits, fmt.Sprintf("run %s for %s to finish the check %s", wait.RunID, wait.WorkItemID, wait.Check))
	}
	if d.publishing > 0 {
		waits = append(waits, plural(d.publishing, "document", "documents")+" being landed")
	}
	if d.unready > 0 {
		waits = append(waits, plural(d.unready, "run", "runs")+" to reach a step that can be continued from")
	}
	if d.stopping > 0 {
		waits = append(waits, plural(d.stopping, "run", "runs")+" it stopped, still recording how far each got")
	}
	if len(waits) == 0 {
		return "the runs it hosts to be stopped"
	}
	return strings.Join(waits, ", and ")
}

// waitingOnAny reports the restart waiting on a run it does not stop past the
// bound: a promotion, a running check, or a document landing.
func (d redeployDrain) waitingOnAny() bool {
	return d.boundReached && (d.promoting > 0 || len(d.checkWaits) > 0 || d.publishing > 0)
}

// host starts one run under a context of its own, so the drain bound can stop
// it without stopping the session, and carries what became of it back to the
// scheduling goroutine.
func (s Scheduler) host(ctx context.Context, pull Pull, workItemID string, index int, selection runstate.Selection, hosted map[int]context.CancelCauseFunc, landings *hostedLandings, deliver func(completed)) {
	runCtx, cancel := hostedContext(ctx, index, landings)
	hosted[index] = cancel
	go func() {
		outcome, err := pull.Start(runCtx, workItemID, selection)
		deliver(completed{index: index, outcome: outcome, err: err})
	}()
}

// liveHosted is how many of the session's runs are still live: started and
// not yet collected, and not stopped by the drain bound. stopHosted takes a run
// it stops out of hosted, so a run in mine and no longer in hosted is one the
// session stopped and is only waiting to hear back from.
func liveHosted(mine map[string]int, hosted map[int]context.CancelCauseFunc) int {
	live := 0
	for _, index := range mine {
		if _, hosting := hosted[index]; hosting {
			live++
		}
	}
	return live
}

// promotionResayEvery is how often a session past its drain bound says again
// that it is waiting out a run at its promotion. A promotion has no bound of
// its own — a forge outage can hold one for hours — and the session otherwise
// writes nothing while the wait is unchanged, so the readers of the watch log
// take the latest line's age as the evidence the session is still alive: one
// whose line is older than readmodel.DrainOverrunGrace is read as stuck. This
// is a third of that, so a session looking at least once a poll is not read as
// stuck while it waits.
const promotionResayEvery = 10 * time.Minute

// stoppedRunGrace is how long a session restarting past its drain bound waits
// for the runs it stopped to report back. A stopped run records its stop and
// returns within seconds — the slowest part, the commit a developer attempt
// is given of what it left, is bounded at redeployCommitTimeout — so this is
// a backstop against a run that never reports rather than a wait anybody
// ordinarily sees.
const stoppedRunGrace = 2 * time.Minute

func (s Scheduler) stopGrace() time.Duration {
	if s.stoppedRunGrace > 0 {
		return s.stoppedRunGrace
	}
	return stoppedRunGrace
}

// stopHosted applies the drain bound to the runs this session hosts: each one
// at a phase the session that comes back can continue from is cancelled with
// the drain as the cause, which its pipeline reads and records as a stop rather
// than a failure. It reports how many hosted runs were left going for want of a
// phase to read — runs still before their claim, or a moment past a check stage
// that has just ended — so the caller can look again rather than wait on them.
//
// A run at its promotion or past it is left to finish. It holds the target
// branch's lease and is minutes from its end, and a promotion interrupted
// part-way is the one boundary durable state cannot describe.
//
// A run with a check running is left to finish that check, and no more: it is
// asked to stop before its next check starts (checkYield), and the checks it
// has passed keep their results, so the session that comes back runs only the
// checks that had not finished and none is started over because of the new
// build. The wait is bounded by the running check's own limit
// (waitForRunningCheck) rather than by the stage's, which scales with machine
// load and can be hours away. A stage between checks, or waiting for a heavy
// check's place, is stopped at once, because nothing in it is running; a stage
// that has just ended gets a brief grace for the pipeline to record its
// verdict and move to the next phase.
//
// A document landing run is waited for at any step: see the comment where it
// is read.
//
// A run that is over and in its landing checks is stopped too. Nothing about
// the run is at stake by then — it has landed, its item is settled, and a
// landing check stopped short judged nothing, so the landing is recorded as
// unverified and files nothing — while the suite it is running is the one the
// landing budget allows hours for, which is exactly the wait this bound exists
// to refuse.
//
// While the restart waits for a running check — one of these runs', or a merge
// queue candidate's, which queueChecking reports — every other run is left
// working rather than stopped. The restart cannot happen before that check
// ends, so a run stopped now would only sit idle in its seat until then, and
// a run kept working loses nothing it would not have lost anyway: it is
// stopped, at whatever phase it has reached, the first time a look finds no
// check left to wait for, and the restart follows within seconds. That keeps
// what the move costs — the time the session holds work back — to the moments
// around the restart itself rather than the whole of the wait.
//
// While a promotion or a document landing is still being waited out — by a
// hosted run, or by a document landing one of the session's recurring passes
// has going (passPublishing) — the restart cannot happen however many other
// runs are stopped, so a run at its developer attempt is left going rather
// than stopped, and the session goes on pulling into its free seats
// (redeployDrain.declinesDeveloperStarts). Stopping such a run later costs
// nothing: it is continued in the same developer session by the session that
// comes back. A run at its checks or its review is still stopped, so nothing
// left going reaches a promotion of its own and holds the restart back
// further. Once nothing of that kind is left, every run at its developer
// attempt is stopped like any other, except one started moments ago that has
// no developer session recorded yet, which is left to record one
// (freshRunGrace) rather than cancelled into a run nothing could continue.
func (s Scheduler) stopHosted(schedule *Schedule, drain *redeployDrain, hosted map[int]context.CancelCauseFunc, landings *hostedLandings, mine map[string]int, runs ScheduleRuns, passPublishing int, queueChecking bool) int {
	drain.reached()
	schedule.Drain.BoundReached = true
	schedule.Drain.PassDocuments = max(schedule.Drain.PassDocuments, passPublishing)
	drain.keptGoing, drain.unready = 0, 0
	if runs == nil {
		return 0
	}
	inFlight, err := occupiedItems(runs)
	if err != nil {
		// The runs cannot be told apart, so none is stopped on this look: a
		// promotion cancelled because a listing failed would be worse than one
		// more interval of the wait. It is said, and the next look asks again.
		schedule.Drain.Problem = fmt.Sprintf("which phase each hosted run is at could not be read, so none was stopped on this look: %v", err)
		drain.unready = len(mine)
		return len(mine)
	}
	unstopped, promoting := 0, 0
	now := s.now()
	drain.checkWaits, drain.publishing, drain.developing = nil, 0, 0
	defer func() { drain.promoted(promoting, now) }()
	stop := RedeployDrain{At: now, Bound: drain.limit, SessionID: s.SessionID}
	type stoppable struct {
		id     string
		index  int
		cancel context.CancelCauseFunc
	}
	var stopping []stoppable
	unstoppable := passPublishing
	for id, index := range mine {
		if _, live := hosted[index]; !live {
			continue
		}
		if state, recorded := inFlight[id]; recorded && (state.HarnessAuthored() || atPromotion(state)) {
			unstoppable++
		}
	}
	for id, index := range mine {
		cancel, live := hosted[index]
		if !live {
			continue
		}
		state, recorded := inFlight[id]
		if !recorded {
			if landings.landingAt(index) {
				cancel(stop)
				delete(hosted, index)
				schedule.Drain.Landings = append(schedule.Drain.Landings, id)
				continue
			}
			unstopped++
			continue
		}
		// A document landing run is waited for at whatever step it is at. It is
		// short — the document checks and one review — and bounded by their own
		// limits, and one stopped part-way was cancelled and run again from the
		// start, which a deploy on nearly every landing turned into a document
		// that never landed.
		if state.HarnessAuthored() {
			drain.publishing++
			if !slices.Contains(schedule.Drain.Documents, id) {
				schedule.Drain.Documents = append(schedule.Drain.Documents, id)
			}
			continue
		}
		if atPromotion(state) {
			promoting++
			if !slices.Contains(schedule.Drain.Promotions, id) {
				schedule.Drain.Promotions = append(schedule.Drain.Promotions, id)
			}
			continue
		}
		switch state.Phase {
		case runstate.PhaseDeveloping:
			if unstoppable > 0 {
				drain.developing++
				continue
			}
			if state.ProviderSessionID == "" && now.Sub(state.StartedAt) < freshRunGrace {
				unstopped++
				continue
			}
		case runstate.PhaseChecking:
			if checkStageFinishing(state, now) {
				unstopped++
				continue
			}
			if wait, waiting := s.waitForRunningCheck(state, index, landings, stop, now, drain.checksCeiling()); waiting {
				drain.checkWaits = append(drain.checkWaits, wait)
				if !slices.Contains(schedule.Drain.ChecksWaited, id) {
					schedule.Drain.ChecksWaited = append(schedule.Drain.ChecksWaited, id)
				}
				continue
			}
		}
		stopping = append(stopping, stoppable{id: id, index: index, cancel: cancel})
	}
	if len(stopping) > 0 && (len(drain.checkWaits) > 0 || queueChecking) {
		drain.keptGoing = len(stopping)
		stopping = nil
	}
	for _, run := range stopping {
		drain.paused(now, runstate.DrainHoldRunStopped)
		run.cancel(stop)
		delete(hosted, run.index)
		schedule.Drain.Stopped = append(schedule.Drain.Stopped, run.id)
	}
	slices.SortFunc(drain.checkWaits, func(a, b runstate.WatchCheckWait) int { return strings.Compare(a.RunID, b.RunID) })
	slices.Sort(schedule.Drain.Stopped)
	slices.Sort(schedule.Drain.Landings)
	slices.Sort(schedule.Drain.ChecksWaited)
	slices.Sort(schedule.Drain.Promotions)
	slices.Sort(schedule.Drain.Documents)
	drain.unready = unstopped
	drain.stopping = 0
	for _, index := range mine {
		if _, live := hosted[index]; !live {
			drain.stopping++
		}
	}
	return unstopped
}

// stopUnworked is the drain letting go of the starts this session hosts that
// nobody is working: a start that has had no run in flight on record for
// countedGrace or longer. That is a start still waiting to reserve its run,
// which on a slow tracker can wait an hour, or one whose run has already ended
// on record while its goroutine has not yet come back. Neither holds a run's
// lease or has a worker in a developer slot, so a move onto a new
// build that has fallen due does not wait on one, before the drain bound or
// after it: each is cancelled with the drain as its cause and taken out of
// hosted, so the restart follows as soon as the rest of what the session hosts
// allows. A start that never reserved has nothing to keep and its item is
// chosen again by the session that comes back; a run already on record keeps
// its record, branch, worktree and change, which is what the session that
// comes back continues from, as it does for every run the drain stops. A run
// waiting on GitHub's checks or on other work is still in flight on record and
// is left to stopHosted's own rules, as is a run at its landing checks, which
// stopHosted has a rule of its own for. It reports the work items it let go
// of.
func (s Scheduler) stopUnworked(schedule *Schedule, drain *redeployDrain, hosted map[int]context.CancelCauseFunc, landings *hostedLandings, mine map[string]int, runs ScheduleRuns) []string {
	if runs == nil || len(hosted) == 0 {
		return nil
	}
	inFlight, err := occupiedItems(runs)
	if err != nil {
		// Which starts have a run in flight cannot be told, so none is let go of
		// on this look; the next look asks again.
		return nil
	}
	now := s.now()
	stop := RedeployDrain{At: now, Bound: drain.limit, SessionID: s.SessionID}
	var unworked []string
	for id, index := range mine {
		cancel, live := hosted[index]
		if !live {
			continue
		}
		if _, recorded := inFlight[id]; recorded {
			continue
		}
		if landings.landingAt(index) {
			continue
		}
		if index < 0 || index >= len(schedule.Started) {
			continue
		}
		began := schedule.Started[index].began
		if began.IsZero() || now.Sub(began) < countedGrace {
			continue
		}
		drain.paused(now, runstate.DrainHoldRunStopped)
		cancel(stop)
		delete(hosted, index)
		unworked = append(unworked, id)
	}
	slices.Sort(unworked)
	if schedule.Drain != nil {
		for _, id := range unworked {
			if !slices.Contains(schedule.Drain.Unworked, id) {
				schedule.Drain.Unworked = append(schedule.Drain.Unworked, id)
			}
		}
		slices.Sort(schedule.Drain.Unworked)
	}
	return unworked
}

// unworkedSays is the line a session writes when its drain lets go of starts
// nobody was working (stopUnworked).
func unworkedSays(unworked []string) string {
	return fmt.Sprintf("the watch session is winding down to move onto a new build and stopped waiting on %s with no run in progress on record for %s or more (%s): nobody was working them, so the move does not wait on them; whatever a run left on record is kept for the session that comes back, and an item whose run never began is chosen again",
		plural(len(unworked), "start", "starts"), countedGrace, strings.Join(unworked, ", "))
}

// cutCheckWaitsSays is the line a session writes when it gives up waiting on
// checks running in its runs because a developer slot held by a run stopped
// for the restart sat idle.
func cutCheckWaitsSays(idle int, runs []string) string {
	return fmt.Sprintf("the watch session is past its drain bound with %s held by a run stopped for the restart, which only the new build can continue, so it stopped waiting for running checks and stopped %s part-way through its check (%s), which runs that check again from its start and keeps the results of the checks it had passed; it restarts into the new build at its next look, unless a merge queue check is still running, which is always let finish, and the session that comes back continues the stopped runs",
		plural(idle, "developer slot", "developer slots"), plural(len(runs), "run", "runs"), strings.Join(runs, ", "))
}

// atPromotion reports a run at its promotion or past it, which the drain bound
// never stops: it holds the target branch's lease, and a promotion stopped
// part-way is the one boundary durable state cannot describe.
func atPromotion(state runstate.State) bool {
	switch state.Phase {
	case runstate.PhaseIntegrating, runstate.PhaseCompleting, runstate.PhaseCleaningUp, runstate.PhaseComplete:
		return true
	}
	return false
}

// freshRunGrace is how long after it started a run at its developer attempt
// with no developer session recorded is left for one to be recorded, rather
// than stopped, once the restart is due. A run stopped before its developer
// session is recorded is one nothing can continue, so it is cancelled; the
// provider's session is recorded within moments of the attempt starting, so
// this is a backstop for one that never records one.
const freshRunGrace = 2 * time.Minute

// waitForRunningCheck decides whether a run at its checks past the drain bound
// is waited for, because a check is running in it, and asks it to stop before
// its next check where it is. The wait lasts until the check's own configured
// limit (runstate.CheckStage.CheckRunningUntil) and checkYieldGrace beyond it,
// for a check stopped at that limit to be recorded; a run still at that check
// past then is stopped like any other. No wait runs past ceiling
// (redeployCheckWaitCeiling): a run whose check is still going then is stopped,
// and that check runs again on the new build.
// A stage with no check launched — waiting for a heavy check's place, or
// between two checks — has nothing a stop would start over, so it is stopped
// at once.
func (s Scheduler) waitForRunningCheck(state runstate.State, index int, landings *hostedLandings, stop RedeployDrain, now, ceiling time.Time) (runstate.WatchCheckWait, bool) {
	stage := state.CheckStage
	if stage == nil || !now.Before(ceiling) {
		return runstate.WatchCheckWait{}, false
	}
	until, running := stage.CheckRunningUntil()
	if !running || !now.Before(until.Add(checkYieldGrace)) {
		return runstate.WatchCheckWait{}, false
	}
	if until.After(ceiling) {
		until = ceiling
	}
	yield := landings.yieldAt(index)
	if yield == nil {
		return runstate.WatchCheckWait{}, false
	}
	check := oneline.Fold(stage.Command, 512)
	stop.WaitedFor = check
	yield.ask(stop)
	return runstate.WatchCheckWait{RunID: state.RunID, WorkItemID: state.WorkItemID, Check: check, Until: until}, true
}

// idleBesideCheckWaits is how many developer slots are sitting empty while the
// session, past its drain bound, waits for a check running in a run it hosts,
// in a way the old build cannot fill. It is nothing where no such wait is going
// on, and nothing where giving the wait up would not let the restart follow at
// the next look.
//
// The slot that counts is one still held by a run stopped for this restart, by
// this session or one before it, and no longer live here: nothing runs in it,
// and only the session the restart brings up can continue it. The wait on a
// check exists so the check is not run again on the new build, which saves at
// most that check's run time, and a check's limit can be most of an hour; that
// trade is the wrong way round while such a slot stands idle, so the wait is
// given up and the new build continues the stopped run.
//
// A free slot does not count. The old build fills it while the check runs
// (redeployDrain.declinesDeveloperStarts), and the run started into it is left
// working until the check ends and then paused with the others, so the wait
// keeps no free slot empty and giving it up would only start the check over.
//
// Giving the wait up gains nothing while the restart is held by something else
// too: a promotion or a document landing still going, which is never stopped
// part-way, a merge queue candidate's check, which the move never cuts off, or
// a hosted run not yet at a phase it can be stopped at. In those cases the
// check is left to finish.
func (s Scheduler) idleBesideCheckWaits(drain *redeployDrain, occupied map[string]runstate.State, gone map[string]bool, mine map[string]int, hosted map[int]context.CancelCauseFunc) int {
	if len(drain.checkWaits) == 0 || drain.unstoppable > 0 || drain.waitingOnQueue() {
		return 0
	}
	if drain.unready > 0 {
		return 0
	}
	idle := 0
	for id, state := range occupied {
		if gone[id] || state.RedeployStop == nil {
			continue
		}
		if index, ours := mine[id]; ours {
			if _, live := hosted[index]; live {
				continue
			}
		}
		idle++
	}
	return idle
}

// cutCheckWaits gives up every wait on a check running in a hosted run past
// the drain bound and reports the runs it stopped, by work item. Each run is
// stopped as any run is at the bound: cancelled with the drain as its cause, so
// it records a stop at its checks the session that comes back continues from,
// with the checks it passed kept and the one cut short run again from its
// start. A merge queue's candidate checks are never cut off for a move, so a
// wait on one is kept (queueCheckStages).
func (s Scheduler) cutCheckWaits(schedule *Schedule, drain *redeployDrain, hosted map[int]context.CancelCauseFunc, mine map[string]int) []string {
	stop := RedeployDrain{At: s.now(), Bound: drain.limit, SessionID: s.SessionID}
	var runs []string
	var kept []runstate.WatchCheckWait
	for _, wait := range drain.checkWaits {
		if wait.Queue != "" {
			kept = append(kept, wait)
			continue
		}
		index, ours := mine[wait.WorkItemID]
		if !ours {
			continue
		}
		cancel, live := hosted[index]
		if !live {
			continue
		}
		cancel(stop)
		delete(hosted, index)
		runs = append(runs, wait.WorkItemID)
	}
	drain.checkWaits = kept
	slices.Sort(runs)
	schedule.Drain.ChecksWaited = slices.DeleteFunc(schedule.Drain.ChecksWaited, func(id string) bool { return slices.Contains(runs, id) })
	for _, id := range runs {
		if !slices.Contains(schedule.Drain.Stopped, id) {
			schedule.Drain.Stopped = append(schedule.Drain.Stopped, id)
		}
		if !slices.Contains(schedule.Drain.ChecksCut, id) {
			schedule.Drain.ChecksCut = append(schedule.Drain.ChecksCut, id)
		}
	}
	slices.Sort(schedule.Drain.Stopped)
	slices.Sort(schedule.Drain.ChecksCut)
	return runs
}

// checkYieldGrace is how long past a running check's own limit a session waits
// for the run to stop before its next check. A check that reaches its limit is
// killed with every process it started and recorded within moments, so this is
// a backstop against a run that never reaches the boundary rather than a wait
// anybody ordinarily sees.
const checkYieldGrace = 5 * time.Minute

// checkStageDrainGrace is how long past the stage's recorded end a run still
// reading as at its checks is waited on. The pipeline records the verdict and
// moves the run on within seconds, so a run still at its checks a minute later
// is stopped like any other.
const checkStageDrainGrace = time.Minute

// checkStageFinishing reports a stage that has just ended with the run not yet
// moved on from it. A drain looks again shortly rather than throwing away the
// verdict the stage has reached. Running stages are stopped at the drain bound.
func checkStageFinishing(state runstate.State, now time.Time) bool {
	stage := state.CheckStage
	if stage == nil || stage.StartedAt.IsZero() || stage.BoundSeconds <= 0 {
		return false
	}
	return !stage.Running() && now.Before(stage.FinishedAt.Add(checkStageDrainGrace))
}

// readoptionReason is what a run picked up from the session before this one
// records as why it was chosen: it was not chosen, it was handed over, and the
// reason says by what and from where.
func readoptionReason(state runstate.State) string {
	if state.RedeployStop == nil && !recoveryContinuationDue(state) && pausedForTracker(state) {
		return fmt.Sprintf("re-adopted because run %s was parked at its %s phase when %s, and nothing else continues such a park; the run continues from durable state with every counter as it was",
			state.RunID, nonEmpty(string(state.Phase), "unrecorded"), state.TrackerPause.Summary())
	}
	if recoveryContinuationDue(state) {
		asked := state.RecoveryContinuation
		return fmt.Sprintf("re-adopted because the development manager asked through run.recover (request %s, at %s) for run %s to be continued from its %s phase: %s; the run continues from durable state with every counter as it was",
			asked.RequestID, asked.RequestedAt.UTC().Format(time.RFC3339), state.RunID, nonEmpty(string(state.Phase), "unrecorded"), asked.Reason)
	}
	if state.RedeployStop.ForProcessStop() {
		return fmt.Sprintf("re-adopted after a restart: run %s was %s; %s; the run continues from durable state, on its kept branch and worktree, with every counter as it was",
			state.RunID, state.RedeployStop.Says(), redeployStepSays(*state.RedeployStop))
	}
	return fmt.Sprintf("re-adopted by the watch session that restarted into the deployed build: run %s was stopped at its %s phase at %s by the session before this one, after that session had drained for its bound of %s to restart; %s; the run continues from durable state with every counter as it was",
		state.RunID, state.RedeployStop.Phase, state.RedeployStop.At.UTC().Format(time.RFC3339), state.RedeployStop.Bound(), redeployStepSays(*state.RedeployStop))
}

type watchSession struct {
	to       WatchSessions
	now      func() time.Time
	schedule *Schedule
	state    runstate.WatchState
	said     account
	// drain is the session's wait to restart into a build deployed over it, as
	// every transition carries it while it lasts. It is nil for a session nothing
	// was deployed over, which is most of them.
	drain *runstate.WatchDrain
	// slots is the account of its empty developer slots the session last wrote,
	// and nil before it has written one (emptyslots.go).
	slots *runstate.EmptySlots
	// clearing is the count of old reasons to clear the session last wrote, and
	// nil before it has written one or once it has written the clearing done
	// (clearingReasons in schedulingwait.go).
	clearing *runstate.ClearingReasons
}

// draining sets what every transition from here on carries about the drain. A
// drain that has not changed writes nothing on its own; what writes a line is
// the next transition, or note below.
func (w *watchSession) draining(drain *runstate.WatchDrain) {
	w.drain = drain
}

// note records the session saying something in the state it is already in,
// which is what the deploy being found is: nothing about what the session is
// doing changed, and a reader is still owed the line.
func (w *watchSession) note(reason string, running int) {
	if w.to == nil {
		return
	}
	state := w.state
	if state == "" {
		state = runstate.WatchWatching
	}
	w.state, w.said = state, account{reason: reason, running: running}
	w.record(SessionState{State: state, Reason: reason, Running: running, Draining: w.drain})
}

// enter records the session arriving in a state. The same state said the same
// way is the session still being in it, which is not news.
//
// "The same way" is the whole account rather than the reason alone, so a poll
// that finds what the poll before it found writes nothing however many times it
// is made — a session idling all night over an unchanging queue is still one
// line. What does write a second line is the account changing: an item passed
// over for a different reason, or a run starting or finishing. Both are news to
// somebody reading an idle line, and both are bounded by the poll interval,
// because a pass records at most one transition per poll.
func (w *watchSession) enter(state runstate.WatchState, said account) {
	if w.drain != nil {
		said.drain = *w.drain
	}
	if w.to == nil || (w.state == state && w.said.same(said)) {
		return
	}
	w.state, w.said = state, said
	transition := SessionState{
		State:      state,
		Reason:     said.reason,
		Running:    said.running,
		Executor:   said.executor,
		Unreadable: said.unreadable,
		PassedOver: said.passedOver,
		Mover:      said.mover,
		Draining:   w.drain,
	}
	if said.window.waiting {
		transition.ProviderWindow = true
		if !said.window.resetsAt.IsZero() {
			resetsAt := said.window.resetsAt.UTC()
			transition.ProviderWindowResetsAt = &resetsAt
		}
	}
	w.record(transition)
}

// stop records the session's last line, and whether the stop is the session
// being restarted into a build deployed over it rather than the line going down.
// The two read identically in the log and mean opposite things to whoever is
// waiting: one is a session somebody has to start again, and the other is a
// session that is already on its way back.
func (w *watchSession) stop(reason string, restarting bool) {
	if w.to == nil {
		return
	}
	w.state, w.said = runstate.WatchStopped, account{reason: reason}
	w.record(SessionState{State: runstate.WatchStopped, Reason: reason, Restarting: restarting, Draining: w.drain})
}

// resume records the session choosing work again after a wait. It leaves the
// session in the watching state rather than a resumed one, so a queue that goes
// quiet and busy all day reads as alternating rather than as a session
// restarting every hour.
func (w *watchSession) resume(reason string) {
	if w.to == nil || w.state == runstate.WatchWatching {
		return
	}
	w.state, w.said = runstate.WatchWatching, account{reason: reason}
	w.record(SessionState{State: runstate.WatchResumed, Reason: reason, Draining: w.drain})
}

// filled records a poll that started work. After a wait it is the session
// choosing again, said exactly as resume says it; while the session is already
// choosing it is one more line in the same state, because what each filling
// poll found and took is the account of the slots, and a session that said it
// only on the first poll after a wait would hide every refill that followed.
func (w *watchSession) filled(reason string) {
	if w.to == nil {
		return
	}
	if w.state != runstate.WatchWatching {
		w.resume(reason)
		return
	}
	w.said = account{reason: reason}
	w.record(SessionState{State: runstate.WatchWatching, Reason: reason})
}

// filledLine is what a filling poll says about the developer slots: how many it
// filled of those it found free, and how many runs of this session were
// already going beside them.
func filledLine(filled, free, alreadyRunning int) string {
	line := fmt.Sprintf("filled %d of %s", filled, plural(free, "free developer slot", "free developer slots"))
	if alreadyRunning > 0 {
		line += fmt.Sprintf(", beside %s this session already had in flight", plural(alreadyRunning, "run", "runs"))
	}
	return line
}

// freedSlot is a developer slot that came free between two pulls: the run that
// had held it, the item that run was over, and whether the run was this
// session's or another process's.
type freedSlot struct {
	runID      string
	workItemID string
	ours       bool
}

// startsHandedBack is the starts of one session, by their index on its
// schedule, whose goroutine has finished and is handing its ending back. It is
// written from each start's own goroutine and read by the session, so it is
// guarded. A nil one holds nothing.
type startsHandedBack struct {
	mu      sync.Mutex
	indices map[int]bool
}

func (h *startsHandedBack) note(index int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.indices == nil {
		h.indices = make(map[int]bool)
	}
	h.indices[index] = true
}

func (h *startsHandedBack) forget(index int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.indices, index)
}

// snapshot is the starts handed back so far, as they stand now. A nil
// collection has none.
func (h *startsHandedBack) snapshot() map[int]bool {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return maps.Clone(h.indices)
}

func (h *startsHandedBack) has(index int) bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.indices[index]
}

// forgetStart takes one collected start off mine, where it is still the start mine
// holds for its item. A decided recovery started beside a start that had
// already ended (startsHandedBack) holds the item by then, and collecting the
// earlier start's ending must not take the later one off with it.
func forgetStart(mine map[string]int, id string, index int) {
	if held, ok := mine[id]; ok && held == index {
		delete(mine, id)
	}
}

// occupiedWhy says why a decision about an item that has a run is passed over.
// A run this session started and that has not reserved has no record yet, and
// is said as that; a reserved run is named, with whose it is by the worker
// identity every reader applies, so a run an earlier program in this process
// left in flight is never described as one this session started.
//
// earlier is the start of this session's that stands over the item, where there
// is one. A start before its reservation is said with when it began, how long
// ago that was, and what it was started to do, so a reader can tell a start
// still on its way to reserving from one left behind. A start that failed or
// came back without reserving is not said this way: one whose goroutine has
// finished no longer stands over its item (startsHandedBack), even before the
// session has collected its ending.
func occupiedWhy(runs ScheduleRuns, state runstate.State, earlier *Started, now time.Time) string {
	if state.RunID == "" {
		const why = "this session had already started a run of the item that had not yet reserved"
		const rule = "one item is never given two runs at once"
		if earlier == nil || earlier.began.IsZero() {
			return why + ", and " + rule
		}
		said := fmt.Sprintf("%s: it was started at %s, %s ago, and has not come back yet", why, earlier.began.Local().Format("2006-01-02 15:04 MST"), waitedFor(now.Sub(earlier.began)))
		if reason := strings.TrimSpace(earlier.Reason); reason != "" {
			said += "; the reason recorded for that start is: " + singleLine(reason, runstate.MaxSelectionReasonBytes)
		}
		return said + "; " + rule
	}
	return fmt.Sprintf("run %s of the item is recorded as %s, and one item is never given two runs at once; %s", state.RunID, state.Status, inFlightWorker(runs, state, now))
}

// freedSince reads which slots freed since the last pull. The runs of this
// session that ended are the ones it collected, handed in as ended; the runs of
// another process that ended are the ones the last pull found in flight,
// handed in as elsewhere, that this pull does not. It returns those together,
// ended emptied for the next pull, and the runs another process has in flight
// now, which the next pull reads the same way.
//
// A run is judged this session's by its identifier against every run the
// session has started, as well as by the item it is over, so a run of its own
// the store still lists for a moment after it was collected is never counted
// again as another process's.
func freedSince(elsewhere map[string]string, ended []freedSlot, occupied map[string]runstate.State, mine map[string]int, started []Started) ([]freedSlot, []freedSlot, map[string]string) {
	ours := make(map[string]bool, len(started))
	for _, run := range started {
		if run.Outcome.RunID != "" {
			ours[run.Outcome.RunID] = true
		}
	}
	inFlight := make(map[string]bool, len(occupied))
	now := make(map[string]string)
	for id, state := range occupied {
		if state.RunID == "" {
			continue
		}
		inFlight[state.RunID] = true
		if _, mineToo := mine[id]; mineToo || ours[state.RunID] {
			continue
		}
		now[state.RunID] = id
	}
	freed := ended
	var gone []freedSlot
	for runID, id := range elsewhere {
		if !inFlight[runID] {
			gone = append(gone, freedSlot{runID: runID, workItemID: id})
		}
	}
	slices.SortFunc(gone, func(a, b freedSlot) int { return strings.Compare(a.runID, b.runID) })
	return append(freed, gone...), nil, now
}

// freedLine is what a filling poll adds about the slots that freed since the
// last poll, and nothing where none did.
func freedLine(freed []freedSlot) string {
	if len(freed) == 0 {
		return ""
	}
	named := make([]string, 0, len(freed))
	for _, slot := range freed {
		whose := "another process's run"
		if slot.ours {
			whose = "this session's run"
		}
		named = append(named, fmt.Sprintf("%s over %s, %s", slot.runID, slot.workItemID, whose))
	}
	return fmt.Sprintf("; %s since the last poll: %s",
		plural(len(freed), "developer slot freed", "developer slots freed"), strings.Join(named, "; "))
}

// dispatching is the context a dispatch this session starts runs under, carrying
// where the dispatch records a wait it takes before it has claimed anything. Such
// a wait holds a developer slot with no run record, for up to the recovery
// window, and this log is the one place that outlives both the dispatch and the
// session that can say so.
//
// The note is written from the dispatch's goroutine rather than handed back to
// this one, because this one is asleep between polls for exactly as long as the
// wait is worth saying. It touches nothing of the session's but the log: the
// state the session is in is unchanged by it, and a note that could not be
// written costs that wait its visibility and nothing else, so it is not put on
// the schedule the session goroutine owns.
//
// The same holds for a Git command the dispatch ran again because it crossed
// another worktree's creation or removal: the re-run absorbs it, so this log is
// the only place a crossing is ever said, and it is said against the item the
// dispatch was for.
func (w *watchSession) dispatching(ctx context.Context, workItemID string) context.Context {
	if w.to == nil {
		return ctx
	}
	to, now := w.to, w.now
	ctx = gitworktree.WithCrossings(ctx, func(crossed gitworktree.Crossing) {
		crossing := runstate.WorktreeCrossing{
			WorkItemID: workItemID,
			Command:    crossed.Command,
			Attempt:    crossed.Attempt,
			Attempts:   crossed.Attempts,
			At:         now(),
			Refusal:    boundedFailureDetail(crossed.Refusal),
		}
		_ = to.Record(SessionState{
			State:            runstate.WatchWatching,
			At:               crossing.At,
			Reason:           crossing.Says(),
			WorktreeCrossing: &crossing,
		})
	})
	return withDispatchWaits(ctx, func(wait runstate.DispatchWait) {
		_ = to.Record(SessionState{
			State:        runstate.WatchWatching,
			At:           wait.At,
			Reason:       readmodel.DispatchWait{DispatchWait: wait}.Says(),
			DispatchWait: &wait,
		})
	})
}

// passing hands a firing the means to say, as each recurring pass begins,
// which pass the session is inside and since when. It is for a schedule that
// can only fire inside the poll — one that fires beside it is given
// passingBeside — and such a session fires its passes inside its poll, so for as long as one runs the session pulls nothing and,
// until this, wrote nothing either: a pass that spanned the machine's sleep on
// 2026-09-29 left the log silent for twelve hours
// (docs/history/diagnoses/yoyodyne-ifd-433-20-tracker-listing-timeouts.md). The line is
// written from the firing's own call, on the poll's goroutine, as a note rather
// than a transition, so every fold of the log into the session's state reads
// past it.
func (w *watchSession) passing(ctx context.Context) context.Context {
	if w.to == nil {
		return ctx
	}
	return withPassStarting(ctx, func(pass runstate.WatchPass) {
		w.record(SessionState{
			State:         runstate.WatchWatching,
			Reason:        pass.Says(),
			RecurringPass: &pass,
		})
	})
}

// passingBeside is passing for the passes a session takes beside its poll
// rather than inside it: each pass's note is written from the pass's own
// goroutine as it begins, the way a dispatch's wait is, so it touches nothing
// of the session's but the log, and it says the poll goes on pulling while the
// pass runs.
func (w *watchSession) passingBeside(ctx context.Context) context.Context {
	if w.to == nil {
		return ctx
	}
	to := w.to
	return withPassStarting(ctx, func(pass runstate.WatchPass) {
		pass.Beside = true
		_ = to.Record(SessionState{
			State:         runstate.WatchWatching,
			At:            pass.At,
			Reason:        pass.Says(),
			RecurringPass: &pass,
		})
	})
}

// record writes one transition. A transition that cannot be written costs the
// session its visibility and not its work: what is reported is a session nobody
// can see, which is worth saying out loud and is not worth stopping the work
// for.
func (w *watchSession) record(transition SessionState) {
	transition.At = w.now()
	if err := w.to.Record(transition); err != nil && w.schedule.SessionProblem == "" {
		w.schedule.SessionProblem = fmt.Sprintf("the session could not record that it was %s, so what it is doing is not readable from anywhere but here: %v", transition.State, err)
	}
}

// completed is one finished run on its way back to the scheduling goroutine.
type completed struct {
	index   int
	outcome Outcome
	err     error
	// carriedOut is the account of a triage decision this entry was the harness
	// firing, where it was one. It is a pointer because its absence is the answer
	// for every ordinary run: the queue chose those, and there is no decision behind
	// them to account for.
	carriedOut *CarriedOut
	// document marks the run of a confirmed document that waited for a landing;
	// see nextDocuments.
	document bool
	// outsideFile marks a run that brings a pinned outside file in; see
	// ScheduleOutsideFiles. It is settled the way a document's run is.
	outsideFile bool
}

// record takes a finished run into its schedule entry. A refusal that means the
// work went to somebody else is recorded as declined rather than failed: two
// schedulers racing for the last slot is the design working, and reporting it as
// a failure would make ordinary concurrency look like breakage.
func (s *Started) record(done completed) {
	s.Outcome = done.outcome
	s.environmental = environmentalStop(done.outcome)
	if done.err == nil {
		return
	}
	var capacity runstate.CapacityError
	var existing ExistingRunError
	var behind DocumentBehindError
	var notStarted feedbackRepairNotStarted
	var note PauseNoteError
	var design NeedsDesignError
	var outside *OutsideNamedEpicsError
	var kept KeptApprovalError
	switch {
	case done.outcome.Paused && errors.As(done.err, &note):
		s.NoteProblem = done.err.Error()
	case errors.As(done.err, &notStarted):
		s.Declined = notStarted.Error()
	case errors.As(done.err, &design):
		s.Declined = done.err.Error()
		s.heldForDesign = true
	case errors.As(done.err, &outside):
		s.Declined = done.err.Error()
		s.heldByNamedEpics = true
	case errors.As(done.err, &capacity) && capacity.Landings:
		s.Declined = fmt.Sprintf("the last free document landing went to another document before this one was reserved (%d landing, limit %d)",
			capacity.Active, capacity.Limit)
	case errors.As(done.err, &capacity) && capacity.Slot != 0:
		// A run waiting for the one slot it records is not short of capacity in
		// general, and the count alone would say a slot was free and still refused.
		s.Declined = capacity.Error()
	case errors.As(done.err, &capacity):
		s.Declined = fmt.Sprintf("the last free developer slot went to another run before this one was reserved (%d active, limit %d)",
			capacity.Active, capacity.Limit)
	case errors.As(done.err, &existing):
		s.Declined = fmt.Sprintf("another process is already running %s as %s", existing.State.WorkItemID, existing.State.RunID)
	case errors.As(done.err, &kept):
		// The item is held by the run that kept its approved change, which is
		// resumed rather than replaced; nothing failed in turning the start down.
		s.Declined = kept.Error()
		s.heldByKeptChange = true
	case errors.As(done.err, &behind):
		s.Declined = behind.Error()
	case teamClaimDeclined(done.err):
		s.Declined, _ = teamClaimHeld(done.err)
		s.heldOnRemote = true
	default:
		s.Failure = done.err.Error()
		var away ProviderOutageError
		if errors.As(done.err, &away) {
			s.awayCause = away.Cause
		}
		var held LaunchSettingsError
		if errors.As(done.err, &held) {
			s.settingsHeld = true
		}
		var status ItemStatusRefusal
		if errors.As(done.err, &status) {
			s.itemStatusRefused = true
		}
		// A dispatch the environment turned away before any run recorded it — a
		// worktree that could not be cut from a dirty checkout, a process the
		// machine would not start — is the environment's stop as much as one a
		// run classified, and it is read off the error because the error is all
		// there is.
		if _, environmental := environmentalCauseOf(done.err); environmental {
			s.environmental = true
		}
	}
}

// environmentalStop reports a run that stopped for a cause the environment
// answers for rather than a verdict on its change: a round the settle refused
// as environmental, a round nothing of ran, an approved change the environment
// stopped short of its promotion, or a promotion refused because the target
// branch and the remote's have diverged. It is the class the brake does not
// count, because a brake tripped on it summons a decision about a change
// nobody judged and prescribes a release that fixes nothing.
//
// The diverged target is in the class whether or not it stopped an approved
// change. A catch-up the harness will not make is a stop the harness made, and
// every run reaching integration meets the same one until a person settles the
// branches — which the item's own blocker already asks of them, in the words
// docs/guides/git-maintenance-and-a-diverged-target.md gives for unwedging it, and after which an approved change
// it stopped is resumed as an integration stop. Three identical refusals tripped
// the brake on 2026-09-21, and what that bought was a second hold on the line
// over one cause a person had already been told about once.
func environmentalStop(outcome Outcome) bool {
	if outcome.IntegrationStop != nil || outcome.DivergedTarget != nil {
		return true
	}
	refusal := outcome.Environmental
	return refusal != nil && (refusal.Refused || refusal.NothingRan)
}

// occupiedItems names the work items with a run in flight anywhere, each
// against the run that is in flight over it. It is both halves of what a pull
// needs from the durable state: how many developer slots are taken, and which
// items must not be started again or raced.
//
// In flight is runstate.Status.InFlight — pending or running — which is the one
// predicate the status surface's running count and the store's own listing are
// both built on, so what this refuses an item for is a run `yoyo status` lists.
// The phase does not enter into it: a run integrating is in flight, and holds
// its epic until the promotion settles. A failed run over an item — one that
// stopped on a replay conflict, say, with its branch and pull request preserved
// and a decision about it still owed — is a record of that item, and a record
// holds neither a slot nor an epic. The store's listing already answers in these
// terms, and the predicate is applied here as well so that the guard's reading
// is the status's own rather than whatever the listing it was handed returns.
//
// Each item is held against the run's whole record rather than only its id,
// because the developer slot a run occupies is read off what the record says the
// item carried when the run started — see developerslot for the derivation.
func occupiedItems(runs ScheduleRuns) (map[string]runstate.State, error) {
	incomplete, err := runs.Incomplete()
	if err != nil {
		return nil, fmt.Errorf("read what is already in flight: %w", err)
	}
	occupied := make(map[string]runstate.State, len(incomplete))
	for _, state := range incomplete {
		if !state.Status.InFlight() {
			continue
		}
		occupied[state.WorkItemID] = state
	}
	return occupied, nil
}

// workersGone is the items in occupied whose run holds no developer slot because
// its worker has been shown to be gone (holdsDeveloperSlot). A run this session
// started or picked up is its own and is never among them, nor is an entry
// with no run recorded yet: both are this session's to count.
func workersGone(runs ScheduleRuns, occupied map[string]runstate.State, mine map[string]int, now time.Time) map[string]bool {
	gone := map[string]bool{}
	for id, state := range occupied {
		if _, ours := mine[id]; ours || state.RunID == "" {
			continue
		}
		if !holdsDeveloperSlot(runs, state, now) {
			gone[id] = true
		}
	}
	return gone
}

// capacityGateShut reports the capacity gate shut for a decision it already
// refused: no slot free by this session's count, and none by the records'
// either. See the call in Scheduler.Schedule for why both are asked.
func capacityGateShut(free int, runs ScheduleRuns, occupied map[string]runstate.State, capacity int, now time.Time) bool {
	return free < 1 && recordedSlotsFull(runs, occupied, capacity, now)
}

// recordedSlotsFull reports the runs on record in occupied holding every
// developer slot, counted by the rule the reservation and the re-run action
// count by (holdsDeveloperSlot). An entry with no run recorded is a start of
// this session's that has not reserved yet, which holds no slot anybody else
// can see, so it is not counted here.
func recordedSlotsFull(runs ScheduleRuns, occupied map[string]runstate.State, capacity int, now time.Time) bool {
	holding := 0
	for _, state := range occupied {
		if state.RunID != "" && holdsDeveloperSlot(runs, state, now) {
			holding++
		}
	}
	return holding >= capacity
}

// stalledStarts is the starts of this session's own that have gone past
// countedGrace with no run on record, which a pull leaves out of the developer
// slots it counts as busy: the oldest first, and at most capacity of them.
//
// A start holds no slot anybody else can see until its run reserves one. The
// session counts one for it before then only so the next pull does not offer
// the same slot again in the seconds a dispatch takes to reserve (see mine).
// A start the tracker keeps waiting can stand there for an hour, and a count
// that kept its slot all that time started nothing in it while the records
// showed it empty and ready work waited.
//
// Leaving such a start out of the count never gives one slot to two runs. The
// reservation counts the runs on record under its lock and refuses a run past
// the capacity (runstate.Store.Reserve), and a run records a slot number only
// where no other run holds it (claimDeveloperSlot). So where fresh work takes
// the slot first, the stalled start is refused when it reaches its reservation,
// recorded as declined, and its item tried again. Its item stays in occupied
// meanwhile, so it is never started a second time beside the start that has
// not come back.
//
// The bound keeps a tracker that makes every start wait from turning the slots
// into a pile of starts: without it the session would begin another start
// each grace period for as long as the tracker stayed slow. Past capacity
// stalled starts, the rest are counted again and the session waits.
func stalledStarts(occupied map[string]runstate.State, mine map[string]int, started []Started, capacity int, now time.Time) map[string]bool {
	type waiting struct {
		id    string
		began time.Time
	}
	var stalled []waiting
	for id, state := range occupied {
		index, ours := mine[id]
		if !ours || state.RunID != "" || index < 0 || index >= len(started) {
			continue
		}
		if began := started[index].began; !began.IsZero() && now.Sub(began) >= countedGrace {
			stalled = append(stalled, waiting{id: id, began: began})
		}
	}
	slices.SortFunc(stalled, func(a, b waiting) int {
		return cmp.Or(a.began.Compare(b.began), cmp.Compare(a.id, b.id))
	})
	set := make(map[string]bool, len(stalled))
	for _, start := range stalled[:min(len(stalled), max(capacity, 0))] {
		set[start.id] = true
	}
	return set
}

// slotlessStarts is the session's own starts with no run on record that hold no
// developer slot (Started.slotless): one whose carry-out came back without a run
// or went unheard past the pull's bound gave its slot back, and the others were
// fired with no slot free. A pull with no slot
// free still fires a decided recovery so that its capacity check records the
// full harness; that start holds no slot, and counting one for it while it
// waits on the tracker kept the next pull full as well, which fired the next
// decision the same way, so fresh work never found a slot. Unlike a stalled
// start it is left out at once and without a bound: it was never given a slot.
// Its run, once reserved, is counted from its record like any other.
func slotlessStarts(occupied map[string]runstate.State, mine map[string]int, started []Started) map[string]bool {
	set := map[string]bool{}
	for id, state := range occupied {
		index, ours := mine[id]
		if !ours || state.RunID != "" || index < 0 || index >= len(started) {
			continue
		}
		if started[index].slotless {
			set[id] = true
		}
	}
	return set
}

// stillPausedAsContinued reports a run's record showing the same pause as the
// record it was continued from: its dispatch has not taken its slot back yet.
// A run that took its slot and paused again records a new pause, with its own
// push, dependency, or wait for GitHub.
func stillPausedAsContinued(now, from runstate.State) bool {
	return now.RunID == from.RunID && reflect.DeepEqual(now.CIWait, from.CIWait) &&
		reflect.DeepEqual(now.DependencyPause, from.DependencyPause) && reflect.DeepEqual(now.EpicWait, from.EpicWait) && reflect.DeepEqual(now.ReadingGuardWait, from.ReadingGuardWait) && reflect.DeepEqual(now.ForgeWait, from.ForgeWait)
}

// withoutItems is occupied without the items named, as a copy.
func withoutItems(occupied map[string]runstate.State, items map[string]bool) map[string]runstate.State {
	if len(items) == 0 {
		return occupied
	}
	kept := make(map[string]runstate.State, len(occupied))
	for id, state := range occupied {
		if !items[id] {
			kept[id] = state
		}
	}
	return kept
}

// waitingOnDependencies takes the runs paused on work their items wait on out of
// occupied and returns them. Such a run is in flight and holds no developer slot
// (runstate.State.HoldsDeveloperSlot), so what is left in occupied is what the
// capacity is counted against.
func waitingOnDependencies(occupied map[string]runstate.State) map[string]runstate.State {
	waiting := map[string]runstate.State{}
	for id, state := range occupied {
		if !state.HoldsDeveloperSlot() {
			waiting[id] = state
			delete(occupied, id)
		}
	}
	return waiting
}

// documentLandings takes the confirmed documents' landings out of occupied and
// returns them. Such a run holds no developer slot
// (runstate.State.HoldsDocumentLanding), so what is left in occupied is what the
// capacity is counted against, and what is returned is what the document
// landings are.
func documentLandings(occupied map[string]runstate.State) map[string]runstate.State {
	landing := map[string]runstate.State{}
	for id, state := range occupied {
		if state.HoldsDocumentLanding() {
			landing[id] = state
			delete(occupied, id)
		}
	}
	return landing
}

// slotsOf reads which developer slot each run in flight occupies and which are
// free, from the same derivation the standing status reads. A run whose record
// carries no labels — one this session started and that has not reserved yet,
// or one recorded before labels were written onto records — is read as its item
// reads now, so a labelled item this pull just started into a preferring slot is
// counted in that slot at the next pull rather than in one preferring nothing.
func (p Pull) slotsOf(occupied map[string]runstate.State, items map[string]beads.WorkItem) developerslot.Assignment {
	inFlight := make([]developerslot.Run, 0, len(occupied))
	for id, state := range occupied {
		labels := state.WorkItemLabels
		if len(labels) == 0 {
			labels = items[id].Labels
		}
		inFlight = append(inFlight, developerslot.Run{
			RunID:      state.RunID,
			WorkItemID: id,
			Labels:     labels,
			StartedAt:  state.StartedAt,
			Slot:       state.RecordedSlot(),
		})
	}
	return developerslot.Assign(p.Capacity, p.Slots, inFlight)
}

// pulled is one reading of the queue: the admitted work in the product
// manager's order, and the items it was assembled from. The items are kept
// because the order alone does not carry what the work says, and a watch has to
// be able to tell an item that has changed since it was tried from one that has
// not.
type pulled struct {
	queue backlog.Queue
	// items is every work item this pull read, by identifier: the admitted ones
	// the queue was assembled from, and the claimed ones that have left it. The
	// claimed half is there because what a run in flight is going to change is
	// what says whether something else may be started beside it, and an item
	// somebody has already pulled is not in the queue to be read from.
	items map[string]beads.WorkItem
	// coverage names the unfinished children of each item in this reading — the
	// ones still queued, and the ones somebody has already pulled — in the
	// product manager's order. A child that has closed is not here, which is
	// exactly when its parent stops being covered by it. It is the backlog's
	// derivation rather than this package's, so what a pass will not pull and
	// what the surfaces report as not startable are one answer.
	coverage backlog.Coverage
}

// claimed is the tracker slice that has left the backlog by being pulled. It is
// read on its own because two things in one pull need it and neither is the
// other's: the claim audit reads it before the machine's capacity is even
// consulted, and the queue below reads it for coverage. One reading serves both,
// so a pull spawns `bd` for it once.
func (p Pull) claimed(ctx context.Context) ([]beads.WorkItem, error) {
	items, err := p.list(ctx, claimedStatus)
	if err != nil {
		return nil, fmt.Errorf("list %s work items: %w", claimedStatus, err)
	}
	return items, nil
}

// queue assembles the admitted work into the product manager's order. It is the
// same assembly a conversation's backlog uses and the same one a development
// manager reads, built from the tracker every pull rather than stored, so what
// the scheduler pulls can never drift from the priorities actually set.
//
// The claimed slice is passed in rather than read here because the pull has
// already read it for the claim audit; see Pull.claimed. Where that reading did
// not happen — the audit's read failed, and it is reported rather than retried —
// this asks for it, because the coverage below is not optional the way the audit
// is and a pull that skipped it would start a parent beside the child running it.
// In a scheduling pass the pull's shared listings answer with the audit's
// failure rather than asking the tracker again (cyclelistings.go), so the queue
// fails as unreadable and the session reads again after its wait, with a new
// pull.
func (p Pull) queue(ctx context.Context, claimed []beads.WorkItem, read bool) (pulled, error) {
	var admitted []beads.WorkItem
	for _, status := range scheduledStatuses {
		items, err := p.list(ctx, status)
		if err != nil {
			return pulled{}, fmt.Errorf("list %s work items: %w", status, err)
		}
		admitted = append(admitted, items...)
	}
	ready, err := p.ready(ctx)
	if err != nil {
		return pulled{}, fmt.Errorf("list the work items the tracker reports as ready: %w", err)
	}
	pullable := make([]string, 0, len(ready))
	for _, item := range ready {
		pullable = append(pullable, item.ID)
	}
	pullable, err = p.withTeamMergeDependents(ctx, pullable, admitted)
	if err != nil {
		return pulled{}, err
	}
	items := make(map[string]beads.WorkItem, len(admitted))
	for _, item := range admitted {
		items[item.ID] = item
	}
	// What the harness is holding for a person, which is what a status of blocked
	// cannot say: it is written when work stops and never rewritten when what
	// stopped it clears. A pull wired without the records reads no holds and the
	// queue then holds every blocked item, which is what this did before the
	// records were consulted at all.
	var held backlog.Holds
	if p.Stoppages != nil {
		held, err = readmodel.HeldForAPerson(ctx, p.Stoppages, p.Decisions, p.Remains, readmodel.WaitedOnOf(p.Tracker))
		if err != nil {
			return pulled{}, fmt.Errorf("read what the harness is holding back after stopped runs: %w", err)
		}
	}
	// The gates a person has recorded passing come from the harness's own store,
	// because the tracker cannot answer the question: the only completion it
	// records is an item being closed, and an item's closure passing a step the
	// operator reserved for themselves is what these exist to stop. A pull that
	// could not read them treats every declared gate as still holding, which
	// stops work rather than starting it past somebody's step.
	discharged, err := p.Gates.DischargedGates()
	if err != nil {
		return pulled{}, fmt.Errorf("read the steps a person has recorded taking: %w", err)
	}
	queue := backlog.Order(admitted, pullable, held, discharged)
	// Since when each item has waited on the architect's design, so the refusal
	// says it. A record that cannot be read costs the time and nothing else: the
	// label holds the item whether or not anybody knows since when.
	if p.NeedsDesignLabelled != nil {
		if record, _, err := p.NeedsDesignLabelled.Load(); err == nil {
			queue = queue.WithNeedsDesignSince(record.Since)
		}
	}
	// Coverage is read one status wider than the backlog. A claimed child has left
	// the queue and is never chosen from here, but it is a run in flight over the
	// same work, so its parent is the last thing that should be started beside it.
	if !read {
		claimed, err = p.claimed(ctx)
		if err != nil {
			return pulled{}, err
		}
	}
	for _, item := range claimed {
		items[item.ID] = item
	}
	return pulled{queue: queue, items: items, coverage: backlog.Cover(queue, admitted, claimed)}, nil
}

// unready is the prerequisites this item states that the tree does not meet,
// the reading that failed where one did, and a note naming the citations the
// reading passed through unchecked — a name in a language the readiness check
// cannot read, or a standard name on a machine where Go's standard library
// cannot be found. Those hold nothing back and fail nothing; the note is said so
// that an item let through is not taken to have had every citation read. A pull
// with no tree wired reads nothing and refuses nothing, which is what every pass
// did before this existed.
//
// The items the pull read are handed in so a sentence naming one of them is read
// against the dependency the tracker records between the two: a sentence naming
// an item that waits on this one is never a prerequisite of it (see
// readiness.ReadWith).
func (p Pull) unready(item beads.WorkItem, items map[string]beads.WorkItem) ([]readiness.Unmet, string, string) {
	if p.Tree == nil || strings.TrimSpace(item.ID) == "" {
		return nil, "", ""
	}
	reading, err := readiness.ReadWith(item, p.Tree, relatedIn(items))
	var unchecked string
	if said := readiness.DescribeUnchecked(reading.Unchecked); said != "" {
		unchecked = fmt.Sprintf("%s cites names the readiness check could not read, so they were %s", item.ID, said)
	}
	if err == nil {
		return reading.Unmet, "", unchecked
	}
	// Whatever could be read is still acted on. A tree that answered two of an
	// item's three citations answered two of them, and the one it could not is
	// reported rather than turned into either a refusal or a clean bill.
	return reading.Unmet, fmt.Sprintf("what %s asks of the tree could not be read in full, so it was judged on what could: %v", item.ID, err), unchecked
}

// relatedIn is a lookup of the items one reading of the tracker holds, and nil
// for a reading that holds none.
func relatedIn(items map[string]beads.WorkItem) readiness.Related {
	if len(items) == 0 {
		return nil
	}
	return func(workItemID string) (beads.WorkItem, bool) {
		item, found := items[workItemID]
		return item, found
	}
}

// route puts an item the tree is not ready for on the development manager's
// docket. A pull with nowhere to route it says so and passes the item over
// anyway; see ScheduleTriage for why that is the direction.
func (p Pull) route(item beads.WorkItem, unmet []readiness.Unmet) error {
	if p.Triage == nil {
		return fmt.Errorf("%s states prerequisites the tree does not meet and nothing was wired to docket that, so the finding is on this pass and nowhere durable", item.ID)
	}
	if _, err := p.Triage.RecordUnreadyItem(item, unmet); err != nil {
		return fmt.Errorf("route %s to triage for an unmet prerequisite: %w", item.ID, err)
	}
	return nil
}

// settleUnready reads again every item the docket holds as unready, from the
// items this pull read, and takes off the entries the reading no longer
// supports. A pull with no tree or no docket wired settles nothing, because it
// read nothing and docketed nothing; a reading that failed is reported beside
// the pass, like the readiness reading it repeats.
func (p Pull) settleUnready(read pulled) string {
	if p.Tree == nil || p.Triage == nil {
		return ""
	}
	_, err := p.Triage.SettleUnreadyItems(func(workItemID string) UnreadyReading {
		item, present := read.items[workItemID]
		if !present {
			return UnreadyReading{}
		}
		unmet, problem, _ := p.unready(item, read.items)
		return UnreadyReading{Present: true, Unmet: unmet, Unreadable: problem != ""}
	})
	if err != nil {
		return fmt.Sprintf("the items the docket holds as unready could not all be read again, so some may still stand there under words their item no longer carries: %v", err)
	}
	return ""
}

// stale reads what changed upstream of the admitted work after it was admitted,
// keyed by work item. It withholds nothing and reorders nothing; what it
// produces goes into the recorded reason a run was chosen. A reading that failed
// is described rather than raised, because losing it costs a sentence.
func (p Pull) stale(ctx context.Context) (map[string][]staleness.Change, string) {
	if p.Staleness == nil {
		return nil, ""
	}
	items, err := p.Staleness.Stale(ctx)
	if err != nil {
		return nil, fmt.Sprintf("what changed upstream of the admitted work could not be read, so no recorded reason names it: %v", err)
	}
	changes := make(map[string][]staleness.Change, len(items))
	for _, item := range items {
		changes[item.ID] = item.Changes
	}
	return changes, ""
}

// scheduleReason is what the run records as why the harness chose this item. It
// is prose rather than a code because what makes a choice defensible is the
// argument for it: an operator reading a run months later needs where the item
// sat in the order, what else was pullable, and how much of the machine was
// already busy.
//
// Staleness goes in the same sentence and is stated as not having decided
// anything, because that is exactly what would otherwise be misread: an item
// pulled with a change named beside it looks like an item pulled in spite of a
// warning, and it is neither.
//
// Sequencing goes in the same reason for the opposite purpose: it did decide
// something. Where conflict-avoidance moved what was started, the run that was
// started says so, because an order departed from silently is one nobody can
// account for afterwards.
func scheduleReason(entry backlog.Entry, queue backlog.Queue, free, capacity int, stale []staleness.Change, ordering sequencing) string {
	reason := fmt.Sprintf(
		"the scheduler pulled %s from the backlog: position %d of %d admitted item(s) at priority %d, one of the %d the tracker reports as ready, with %d of %d developer slot(s) free",
		entry.ID, entry.Position, len(queue.Entries), entry.Priority, queue.Ready(), free, capacity)
	if len(stale) > 0 {
		change := stale[0]
		reason += fmt.Sprintf(
			". %s was %s by the %s after this item was admitted (%s), and %d further change(s) upstream of it; staleness is reported rather than acted on, so it held nothing back",
			change.ArtifactID, change.Action, change.By,
			singleLine(change.Reason, maxScheduleReasonBytes), len(stale)-1)
	}
	return reason + "." + ordering.reason()
}

// Render describes a pass for an operator: what it started, what became of each
// one, and why it stopped choosing. What it will not do is print a line per
// quiet outcome — a pass that started nothing says so in one line, because that
// is the whole of what happened.
func (s Schedule) Render() string {
	var rendered strings.Builder
	if len(s.Started) == 0 {
		fmt.Fprintf(&rendered, "nothing was started: %s\n", s.Stopped)
	} else {
		fmt.Fprintf(&rendered, "%d run(s) started, %d of %d developer slot(s) taken at the last pull\n",
			len(s.Started), s.Occupied, s.Capacity)
	}
	// What the queue looked like is the pass-level answer to why an item was not
	// started, so it is said whichever way the pass went — and said as counts,
	// because the alternative is a line for every admitted item on every pass. A
	// pass that never got as far as the queue says nothing here rather than
	// printing zeroes it did not read.
	if s.BacklogRead {
		fmt.Fprintf(&rendered, "backlog at the last pull: %d admitted item(s), %d of them ready to pull\n",
			s.Admitted, s.Pullable)
	}
	for _, started := range s.Started {
		fmt.Fprintf(&rendered, "%s: %s\n", started.WorkItemID, started.state())
		if started.Probe {
			fmt.Fprintln(&rendered, "  the intake brake's probe run, started under its hold")
		}
		fmt.Fprintf(&rendered, "  chosen because %s\n", started.Reason)
		if started.Readoptions > 1 {
			fmt.Fprintf(&rendered, "  re-adopted %d times this session: the run's record still carried its stop after each earlier try, and this line is the latest\n", started.Readoptions)
		}
		if started.Outcome.Integration != nil {
			fmt.Fprintf(&rendered, "  integrated into %s: %s\n",
				started.Outcome.Integration.TargetBranch, started.Outcome.Integration.TargetCommit)
		}
		if started.Declined != "" {
			fmt.Fprintf(&rendered, "  not started: %s\n", started.Declined)
		}
		if started.Failure != "" {
			fmt.Fprintf(&rendered, "  failed: %s\n", started.Failure)
		}
		if started.NoteProblem != "" {
			fmt.Fprintf(&rendered, "  the run is paused and resumable, and the note saying so on its work item could not be written: %s\n", started.NoteProblem)
		}
	}
	for _, deferred := range s.Deferred {
		fmt.Fprintf(&rendered, "%s was not pulled: %s\n", deferred.WorkItemID, deferred.Reason)
	}
	// What the pass put in front of the development manager, said beside what it
	// pulled: a run stopped hours ago reaching her now is the other half of what
	// this session did with its time.
	rendered.WriteString(EscalationSweep{Escalated: s.Escalated, Waiting: s.EscalationsWaiting}.Render())
	if s.EscalationProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.EscalationProblem)
	}
	// And what the pass fired of what she has already decided, said beside what it
	// put to her: the two are the same loop seen at its two ends, and a decision
	// that could not be fired is the half nobody used to be told about at all.
	for _, carried := range s.CarriedOut {
		rendered.WriteString(carried.Render())
	}
	written := make(map[string]bool, len(s.CarryOutUnattempted))
	for _, unattempted := range s.CarryOutUnattempted {
		rendered.WriteString(unattempted.Render())
		written[unattempted.RunID] = true
	}
	for _, waiting := range s.CarryOutWaiting {
		if !written[waiting.RunID] {
			rendered.WriteString(waiting.Render())
		}
	}
	if s.CarryOutProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.CarryOutProblem)
	}
	if s.CarryOutReadProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.CarryOutReadProblem)
	}
	if s.CarryOutNoteProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.CarryOutNoteProblem)
	}
	// A paused run the pass could not read for continuing is said beside the
	// decisions, for the same reason: a continuation that quietly never happens
	// is the stall it exists to end.
	if s.ContinuationProblem != "" {
		fmt.Fprintf(&rendered, "a run paused on work its item waits on was not continued: %s\n", s.ContinuationProblem)
	}
	if s.DocumentProblem != "" {
		fmt.Fprintf(&rendered, "a confirmed document waiting for a document landing to free was not started: %s\n", s.DocumentProblem)
	}
	if s.DocumentOfferProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.DocumentOfferProblem)
	}
	if s.OutsideFileProblem != "" {
		fmt.Fprintf(&rendered, "the pinned outside files' records were not all read: %s\n", s.OutsideFileProblem)
	}
	// And what the pass woke on a cadence, said beside both: a session that spent
	// turns on a sweep is a session that did something, and the whole account of
	// it is in the durable report `yoyo sweeps` reads.
	rendered.WriteString(RecurringSweep{Fired: s.Fired}.Render())
	if s.RecurringProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.RecurringProblem)
	}
	// And what the pass woke to put a refused block right, said beside both: the
	// actions a role lost are actions an operator may be expecting, and a pass that
	// spent a turn getting them re-issued is a pass that did something.
	rendered.WriteString(CorrectionSweep{Corrected: s.Corrected}.Render())
	if s.EpicJoinProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.EpicJoinProblem)
	}
	if s.EpicCheckProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.EpicCheckProblem)
	}
	if s.CorrectionProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.CorrectionProblem)
	}
	// What the pass gave back, said beside what it pulled: an item the harness
	// unstuck is work that will be started again, and a reader who is not told
	// would find a second run for it with nothing accounting for the first.
	for _, released := range s.ReleasedClaims {
		fmt.Fprintf(&rendered, "%s was claimed with nothing working on it and was given back to the queue: %s\n",
			released.WorkItemID, released.Because)
	}
	if s.ClaimProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.ClaimProblem)
	}
	// What the pass did to this machine's claims on the shared remote, in team
	// mode. A renewal is routine and stays in the JSON; a release, a claim found
	// taken over by another factory, and one that could not be renewed or
	// released are what a reader is owed (teamclaims.go).
	if team := s.TeamClaims; team != nil {
		for _, item := range team.Released {
			fmt.Fprintf(&rendered, "the claim on %s on the shared remote was released, because its run no longer holds the item\n", item)
		}
		for _, lost := range team.Lost {
			fmt.Fprintf(&rendered, "%s\n", lost)
		}
	}
	if s.TeamClaimProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.TeamClaimProblem)
	}
	if s.AssigneeCleanup != "" {
		fmt.Fprintf(&rendered, "%s\n", s.AssigneeCleanup)
	}
	if s.AssigneeCleanupProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.AssigneeCleanupProblem)
	}
	for _, released := range s.ReleasedSlots {
		fmt.Fprintf(&rendered, "run %s of %s: %s\n", released.RunID, released.WorkItemID, released.Release.Says)
	}
	for _, corrected := range s.SlotCountCorrections {
		fmt.Fprintf(&rendered, "%s\n", corrected)
	}
	if s.RunIndexProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.RunIndexProblem)
	}
	if s.SlotReleaseProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.SlotReleaseProblem)
	}
	// What the pass closed because its landing was already in the tree, said
	// beside what it pulled: an item closed by the harness rather than by the
	// product manager is one she would otherwise go looking for.
	rendered.WriteString(LandingSweep{Landed: s.Landed}.Render())
	if s.LandingProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.LandingProblem)
	}
	if s.Blocked != "" {
		fmt.Fprintln(&rendered, s.Blocked)
	}
	if s.IntakeHeld != nil {
		fmt.Fprintf(&rendered, "intake has been held since %s: %s\n",
			s.IntakeHeld.HeldAt.UTC().Format("2006-01-02 15:04:05Z"), s.IntakeHeld.Account())
	}
	// A session that waited says how long it was alive for, because the whole
	// point of watching is that nothing happening is not the same as nothing
	// running.
	if s.Watched && s.Polls > 0 {
		fmt.Fprintf(&rendered, "waited out %d poll interval(s) with nothing to start\n", s.Polls)
	}
	// A session that rode through readings that failed says so. The reading that
	// succeeded afterwards leaves nothing behind, so an outage nobody was told
	// about is one that gets diagnosed from scratch the next time it happens. The
	// last of them is named except where the session went on to stop on a reading
	// too, which is said once in the failure it stopped with rather than twice.
	if s.ReadsRetried > 0 {
		fmt.Fprintf(&rendered, "%d reading(s) of the harness failed and were made again rather than stopping the session\n", s.ReadsRetried)
	}
	if s.ReadProblem != "" && s.ReadFailure == "" {
		fmt.Fprintf(&rendered, "the last of them: %s\n", s.ReadProblem)
	}
	if s.ReadFailure != "" {
		fmt.Fprintf(&rendered, "%s\n", s.ReadFailure)
	}
	// The provider answering nobody is said with what ends it rather than with
	// a command, because there is none: the brake's remedy is the one an operator
	// reaches for, and it lifts nothing here.
	if s.ProviderOutage != nil {
		fmt.Fprintf(&rendered, "%s\n", s.ProviderOutage.Says())
	}
	if s.ProviderAway > 0 {
		fmt.Fprintf(&rendered, "%d dispatch(es) were turned away by the provider and counted toward nothing; the items are started when it answers\n", s.ProviderAway)
	}
	for _, placed := range s.DiskHoldPlaced {
		fmt.Fprintf(&rendered, "%s\n", placed)
	}
	for _, released := range s.FollowUpReleased {
		fmt.Fprintf(&rendered, "%s\n", released)
	}
	if s.FollowUpProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.FollowUpProblem)
	}
	if s.OutageProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.OutageProblem)
	}
	// A diverged target is said with its recovery, because it is the operator's
	// and nothing the harness does ends it except finding the branches settled.
	for _, diverged := range s.DivergedTargets {
		fmt.Fprintf(&rendered, "%s\n", divergedTargetReason(diverged))
	}
	if s.DivergedTargetProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.DivergedTargetProblem)
	}
	if s.WaitingPullRequests != nil {
		fmt.Fprintf(&rendered, "%s\n", s.WaitingPullRequests.Says())
	}
	if s.WaitingPullRequestsProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.WaitingPullRequestsProblem)
	}
	if s.LaunchSettingsHold != nil {
		fmt.Fprintf(&rendered, "%s\n", s.LaunchSettingsHold.Says())
	}
	if s.LaunchSettingsProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.LaunchSettingsProblem)
	}
	if s.Braked != nil {
		// The brake places a hold nobody chose, so the line that reports it says
		// what lifts it: the development manager's decision, or the probe run the
		// harness makes if she records none. `yoyo release` still lifts it from a
		// terminal, for whoever would rather not wait for either.
		fmt.Fprintf(&rendered, "this session's own brake held intake after %d run(s) blocked in a row and summoned the development manager; the hold is released on her decision or on a probe run that lands, and `yoyo release` lifts it sooner\n", s.BlockedInARow)
	}
	for _, released := range s.Released {
		fmt.Fprintf(&rendered, "the brake's hold was released at %s: %s\n", released.At.UTC().Format(time.RFC3339), released.Reason)
	}
	if escalated := s.BrakeEscalated; escalated != nil {
		fmt.Fprintf(&rendered, "the brake's hold was escalated to the Lead Product Manager, with the operator told, at %s, after %d summons-and-probe cycle(s) with the development manager not escalating it; the last probe run, of %s, blocked: %s\n",
			escalated.At.UTC().Format(time.RFC3339), escalated.Cycles, escalated.Probe, singleLine(escalated.Reason, maxScheduleReasonBytes))
	}
	if s.BrakeProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.BrakeProblem)
	}
	if s.SpentUSD > 0 || s.Budget > 0 {
		fmt.Fprintf(&rendered, "spent $%.2f", s.SpentUSD)
		if s.Budget > 0 {
			fmt.Fprintf(&rendered, " of the $%.2f this session was given", s.Budget)
		}
		rendered.WriteString("\n")
	}
	if s.SpendProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.SpendProblem)
	}
	if s.SessionProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.SessionProblem)
	}
	if s.RedeployProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.RedeployProblem)
	}
	// What the session did about a build deployed over it: the drain, its bound,
	// and what became of the runs still going when the bound ran out. A session
	// whose runs all ended inside the bound says the drain and nothing more.
	if s.Drain != nil {
		fmt.Fprintf(&rendered, "a build was deployed over this session at %s; it drained to restart into it, bounded at %s\n",
			s.Drain.Since.UTC().Format("2006-01-02 15:04:05Z"), s.Drain.Bound)
		switch {
		case s.Drain.BoundReached && len(s.Drain.Stopped) == 0 && len(s.Drain.Landings) == 0:
			rendered.WriteString("the drain bound ran out with only a run at its promotion still going, which was waited out rather than stopped\n")
		case s.Drain.BoundReached && len(s.Drain.Stopped) > 0:
			fmt.Fprintf(&rendered, "the drain bound ran out with %d run(s) still going, stopped and preserved for the session that comes back: %s\n",
				len(s.Drain.Stopped), strings.Join(s.Drain.Stopped, ", "))
		}
		if len(s.Drain.ChecksWaited) > 0 {
			fmt.Fprintf(&rendered, "the check running in %d run(s) was let finish rather than started over on the new build, and each run stopped before its next check: %s\n",
				len(s.Drain.ChecksWaited), strings.Join(s.Drain.ChecksWaited, ", "))
		}
		if len(s.Drain.ChecksCut) > 0 {
			fmt.Fprintf(&rendered, "the check running in %d run(s) was stopped part-way rather than waited for, because a developer slot was held by a run stopped for the restart: %s\n",
				len(s.Drain.ChecksCut), strings.Join(s.Drain.ChecksCut, ", "))
		}
		if s.Drain.BoundReached && len(s.Drain.Landings) > 0 {
			fmt.Fprintf(&rendered, "the landing checks of %d run(s) that had already landed were stopped at the drain bound, so each landing is recorded as unverified: %s\n",
				len(s.Drain.Landings), strings.Join(s.Drain.Landings, ", "))
		}
		if len(s.Drain.Unreported) > 0 {
			fmt.Fprintf(&rendered, "%d stopped run(s) had not reported back when the session restarted and were not waited for: %s\n",
				len(s.Drain.Unreported), strings.Join(s.Drain.Unreported, ", "))
		}
		if s.Drain.Skipped > 0 {
			fmt.Fprintf(&rendered, "%d poll(s) pulled nothing into a free seat because the bound was less than one poll away\n", s.Drain.Skipped)
		}
		if s.Drain.PassesHeld {
			rendered.WriteString("no new recurring pass was started once the bound was less than one poll away, because one would only have been cut off part-way; any that fell due are left for the session that comes back\n")
		}
		if len(s.Drain.PassesStopped) > 0 {
			fmt.Fprintf(&rendered, "%d recurring pass(es) were stopped part-way for the restart and are taken again first by the session that comes back: %s\n",
				len(s.Drain.PassesStopped), strings.Join(s.Drain.PassesStopped, ", "))
		}
		if late := s.Drain.LateSays(); late != "" {
			fmt.Fprintf(&rendered, "%s\n", late)
		}
		if s.Drain.Problem != "" {
			fmt.Fprintf(&rendered, "%s\n", s.Drain.Problem)
		}
	}
	if s.StalenessProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.StalenessProblem)
	}
	if s.ReadinessProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.ReadinessProblem)
	}
	if s.ReadinessUnchecked != "" {
		fmt.Fprintf(&rendered, "%s\n", s.ReadinessUnchecked)
	}
	if s.AttemptProblem != "" {
		fmt.Fprintf(&rendered, "%s\n", s.AttemptProblem)
	}
	if len(s.Started) > 0 {
		fmt.Fprintf(&rendered, "stopped pulling: %s\n", s.Stopped)
	}
	return rendered.String()
}

// state is the one-line account of what became of a started run. A declined
// start is neither a success nor a failure and is named as itself.
//
// A run that reached an ending is named by that ending, in the read model's own
// vocabulary, rather than by the error the start came back with. Every stoppage
// returns one: a run handed to a person with its branch and worktree intact
// comes back to the scheduler as an error exactly as a run that broke does, so
// reading the error first put "failed" over both. Which of them it was is the
// pass's to report and not to work out — Ending is the same derivation `yoyo
// status` and the channel read.
func (s Started) state() string {
	switch {
	case s.Declined != "":
		return "declined"
	case endedWithoutSucceeding(s.Outcome.Status):
		return string(s.Outcome.Ending())
	case s.Failure != "":
		// No run reached a status, so there is no ending to name: the start itself
		// is what failed.
		return "failed"
	case s.Outcome.Paused && s.Outcome.RedeployStop != nil && s.Outcome.RedeployStop.ForProcessStop():
		return "stopped for a restart and kept"
	case s.Outcome.Paused && s.Outcome.RedeployStop != nil:
		// Stopped by this session for its own restart rather than by anything
		// about the run, and said as that: a reader of "paused" goes looking for
		// a provider window or a directive, and there is neither.
		return "stopped for the redeploy and preserved"
	case s.Outcome.Paused:
		return "paused"
	case s.Outcome.Integration != nil:
		return "integrated"
	default:
		return string(s.Outcome.Status)
	}
}

// endedWithoutSucceeding reports a run that reached a terminal status other than
// success, which is the whole of where the four-way vocabulary applies.
func endedWithoutSucceeding(status runstate.Status) bool {
	return status.Terminal() && status != runstate.StatusSucceeded
}

// Redeploying reports a session that stopped in order to be restarted into the
// build deployed over it, with every run it started waited out first.
//
// It is read from why the session stopped rather than from a flag of its own,
// because the two can disagree and only one of them is the truth: a session that
// had decided to redeploy and was then stopped by its operator stopped for the
// operator, and restarting it would be this loop overriding the person who
// closed it.
func (s Schedule) Redeploying() bool {
	return s.Stopped == ScheduleRedeployed
}

// Failed reports a pass with something in it an operator has to act on. A
// declined start is deliberately not one: the work went to another process,
// which is two schedulers doing exactly what they should.
func (s Schedule) Failed() bool {
	for _, started := range s.Started {
		if started.Failure != "" {
			return true
		}
	}
	return false
}

// feedbackRepairNotStarted is what a repair decided from feedback came back
// with when its run never began, which the pull records as the work going to
// somebody else rather than as a run that failed.
type feedbackRepairNotStarted struct{ why string }

func (e feedbackRepairNotStarted) Error() string { return e.why }

// feedbackRepairSlots is the pull's own accounting of its slots, which a repair
// decided from feedback takes from and gives back to.
type feedbackRepairSlots struct {
	free, running, filled, fired *int
	occupied                     map[string]runstate.State
	uncounted                    map[string]bool
	mine                         map[string]int
}

// carryOutFeedbackRepairs fires each repair decided from feedback on a tracked
// pull request into a free slot, one at a time, waiting for each to say its run
// has begun before the next takes a slot. One that came back without a run gives
// its slot back. A failure to read is said beside the pass rather than stopping it.
func (s Scheduler) carryOutFeedbackRepairs(ctx context.Context, schedule *Schedule, pull Pull, slots feedbackRepairSlots,
	remember func(string, int), hostedContextFor func(int) context.Context, deliver func(completed)) {
	if pull.FeedbackRepairs == nil || *slots.free < 1 {
		return
	}
	tasks, err := pull.FeedbackRepairs.Owed(ctx)
	if err != nil {
		schedule.CarryOutReadProblem = joinProblem(schedule.CarryOutReadProblem,
			fmt.Sprintf("the repairs decided from feedback on pull requests could not be read in full, so one may be waiting that nothing here started: %v", err))
	}
	for _, task := range tasks {
		if *slots.free < 1 {
			return
		}
		if s.Limit > 0 && s.Limit-len(schedule.Started) <= 0 {
			return
		}
		if _, taken := slots.occupied[task.WorkItemID]; taken {
			continue
		}
		if _, started := slots.mine[task.WorkItemID]; started {
			continue
		}
		index := len(schedule.Started)
		schedule.Started = append(schedule.Started, Started{
			WorkItemID: task.WorkItemID,
			Reason:     fmt.Sprintf("a repair decided from feedback %s on pull request #%d: it builds on a change a run already wrote, so it takes a freed developer slot ahead of fresh work", task.FeedbackID, task.PullRequest),
			tookUp:     task.RunID,
		})
		slots.occupied[task.WorkItemID] = runstate.State{WorkItemID: task.WorkItemID}
		remember(task.WorkItemID, index)
		*slots.running++
		*slots.free--
		*slots.filled++
		*slots.fired++
		signal := newCarryOutSignal(CarryOutTask{WorkItemID: task.WorkItemID, RunID: task.RunID}, index, true)
		runCtx := withCarryOutBegun(hostedContextFor(index), signal.begun)
		go func(task FeedbackRepairTask) {
			carried := pull.FeedbackRepairs.CarryTask(runCtx, task)
			var outcome Outcome
			if carried.Outcome != nil {
				outcome = *carried.Outcome
			}
			var runErr error
			switch {
			case carried.Failure != "":
				runErr = errors.New(carried.Failure)
			case !carried.Started:
				runErr = feedbackRepairNotStarted{why: "the repair decided from feedback did not start: " + carried.Waiting}
			}
			signal.returned(CarriedOut{Carried: carried.Started})
			deliver(completed{index: index, outcome: outcome, err: runErr})
		}(task)
		unstarted, silent, _ := awaitCarryOutStarts(ctx, []*carryOutSignal{signal}, s.carryOutStartWait())
		if len(unstarted) == 0 && len(silent) == 0 {
			continue
		}
		*slots.free++
		*slots.filled--
		schedule.Started[index].slotless = true
		if len(silent) > 0 {
			// Its run may yet begin, so its item keeps its place and only the slot
			// goes back; nothing more is tried on a tracker this slow.
			slots.uncounted[task.WorkItemID] = true
			return
		}
		*slots.fired--
		delete(slots.occupied, task.WorkItemID)
		delete(slots.uncounted, task.WorkItemID)
	}
}
