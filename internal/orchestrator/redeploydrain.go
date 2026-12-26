package orchestrator

// A run stopped for the redeploy of the session hosting it.
//
// A watching session that finds a build deployed over it waits out the runs it
// hosts before it restarts, and the wait is bounded: past
// execution.redeploy_drain_limit the session restarts anyway. What that costs
// the run it was hosting is this file. The session cancels the run's context
// with RedeployDrain as the cause, the run's pipeline reads that cause where
// it turns a stopped step into an ending, and instead of the cancelled run a
// killed process leaves — item still claimed, work to be developed again from
// scratch — it records a stop the session that comes back can continue from:
// the phase it was at, in the worktree and developer session it already has
// (a developer attempt stopped before its provider reported a session resumes
// in a new session in the same worktree), with every counter as it was.
//
// It is the same shape as a provider the harness stopped on time, and
// deliberately so: both are the harness's own clock ending an invocation the
// provider had not finished, and both leave the run in flight and resumable.
// What differs is what the run is owed. A stopped provider is owed the rest of
// the attempt it was making; a run stopped at its checks is owed the gate from
// the checks, and one stopped at its review is owed the gate again, because a
// verdict half-made is no verdict.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/shutdown"
)

// RedeployDrain is the cause a watch session cancels a hosted run's context
// with when its drain bound has run out. It is an error because that is what a
// context carries as its cause, and it is a type rather than a sentinel because
// what the run records about the stop — when, how long the session drained,
// which session — travels on it.
type RedeployDrain struct {
	At    time.Time
	Bound time.Duration
	// Since is when the session found the build to move onto and began waiting
	// to restart, where the stop says. A recurring pass stopped for the restart
	// reads it to say how long the session waited for that pass, which is from
	// the later of this and the pass's own start (describeRestartStop).
	Since     time.Time
	SessionID string
	// WaitedFor is the check the session let finish before the run stopped,
	// where it asked the run to stop before its next check (checkYield) rather
	// than cancelling it outright.
	WaitedFor string
	// Signal is set where the stop was not a move onto a new build but the
	// process carrying the run being asked to stop — `yoyo stop`, Ctrl-C, or a
	// signal from outside (shutdown.Stop) — and names the signal. Such a stop is
	// for a restart too: the run is put down with its work kept, and the next
	// session started takes it up. Bound is zero on it, because nothing drained.
	Signal string
}

func (d RedeployDrain) Error() string {
	if d.Signal != "" {
		return fmt.Sprintf("the process carrying this run was asked to stop (%s), by `yoyo stop` or from outside, so the run was stopped for a restart with its work kept", d.Signal)
	}
	return fmt.Sprintf("the watch session hosting this run stopped it to restart into the build deployed over it, after draining for its bound of %s", d.Bound)
}

// drainedForRedeploy reports the run's context having been cancelled for a
// restart, and the cause it was cancelled with: by its hosting session for a
// redeploy, or by the process carrying it being asked to stop (shutdown.Stop),
// which is read as the same stop with the signal named on it. It reads the
// context's cause rather than the error a step returned, because the step that
// met the cancellation may have wrapped it any number of ways on the way up,
// and a cause on the context is the one account nothing on that path can hide.
//
// A process's stop is a restart's rather than an ending because nothing about
// the work was judged: the operator stopping the product, or whatever ended
// the process from outside, is the harness being put down, and the run is owed
// the rest of what it was doing on the next start, from its kept branch and
// worktree, exactly as one a move onto a new build stopped is.
func drainedForRedeploy(ctx context.Context) (RedeployDrain, bool) {
	cause := context.Cause(ctx)
	var drained RedeployDrain
	if errors.As(cause, &drained) {
		return drained, true
	}
	var asked shutdown.Stop
	if errors.As(cause, &asked) {
		return RedeployDrain{At: asked.At, Signal: asked.Signal}, true
	}
	return RedeployDrain{}, false
}

// redeployCommitTimeout bounds how long the commit of what a developer attempt
// left in the worktree is given to finish once its run is stopped, for a
// redeploy or otherwise (commitAttempt). The commit is made under a context the
// stop does not cancel at once, so it needs a bound of its own; a commit that
// does not finish inside it is not lost, because the worktree still holds the
// change and the continuation's own attempt commits it.
const redeployCommitTimeout = time.Minute

// startedTrackerCallGrace is how long a tracker call a run has made is given to
// finish once the run is stopped under it. It is well inside the two minutes a
// process asked to stop gives itself (shutdown.Grace), so the call ends and the
// stop is recorded before the process does.
const startedTrackerCallGrace = time.Minute

// finishingStep is the context a step the harness has started runs under when
// stopping it part-way would cost more than letting it end: the commit of what
// a developer attempt left in the worktree (commitAttempt), and a run's tracker
// write (recoveringTrackerWrite). A stop of ctx — a restart onto a new build, or
// the process being asked to stop — does not reach the step's commands at once.
// They are given grace from that moment to finish, and only then cancelled, with
// ctx's cause; a step begun after the stop is given the same grace from its
// start. A step whose ctx is never stopped runs as it would have under ctx. What
// the run does next meets the stop as it always did, so the run is still
// stopped, between steps rather than inside one. The returned function is owed
// once the step returns.
func finishingStep(ctx context.Context, grace time.Duration) (context.Context, context.CancelFunc) {
	step, cancel := context.WithCancelCause(context.WithoutCancel(ctx))
	var mu sync.Mutex
	var overdue *time.Timer
	release := context.AfterFunc(ctx, func() {
		mu.Lock()
		defer mu.Unlock()
		if step.Err() != nil {
			return
		}
		overdue = time.AfterFunc(grace, func() {
			cancel(fmt.Errorf("the step was given %s to finish after it was asked to stop, and had not: %w", grace, context.Cause(ctx)))
		})
	})
	return step, func() {
		release()
		mu.Lock()
		defer mu.Unlock()
		if overdue != nil {
			overdue.Stop()
		}
		cancel(context.Canceled)
	}
}

// landingNoticeKey is the context key a hosting session's landing notice
// travels under.
type landingNoticeKey struct{}

// withLandingNotice is a hosted run's context carrying what the run calls as
// its landing checks begin. It travels on the context for the reason a
// dispatch's waits do: the session that hosts the run is the scheduler, the
// pipeline is built by whoever wired the start, and the context is the one
// thing both hand along.
func withLandingNotice(ctx context.Context, notice func()) context.Context {
	return context.WithValue(ctx, landingNoticeKey{}, notice)
}

// landingBegun tells the session hosting this run, where one asked, that the
// run is over and its landing checks are starting. From there the run has no
// in-flight record for the drain bound to read a phase off, and without the
// notice it would read as a run still before its claim.
func landingBegun(ctx context.Context) {
	if notice, wired := ctx.Value(landingNoticeKey{}).(func()); wired && notice != nil {
		notice()
	}
}

// hostedLandings is which of a session's hosted runs are in their landing
// checks, by their index on the schedule, and the yield each hosted run's
// check stage answers. It is written from each run's own goroutine as its
// landing begins and read by the session as it applies the drain bound, so it
// is guarded.
type hostedLandings struct {
	mu      sync.Mutex
	landing map[int]bool
	yields  map[int]*checkYield
	// move is the session's move onto a new build, once it has found one to
	// move onto. A session asked to stop while it is moving — the supervisor
	// restarting a scheduler that has gone past its limit for the move — stops
	// its runs for the move rather than as cancelled (stopCause).
	move *RedeployDrain
}

// moving records that the session is moving onto a new build, under bound,
// so that its own stop from here is the move's (stopCause). It is called again
// whenever the bound is read, so a lengthened bound is the one recorded.
func (h *hostedLandings) moving(bound time.Duration, sessionID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.move = &RedeployDrain{Bound: bound, SessionID: sessionID}
}

// stopCause is what a hosted run is stopped with when the session's own
// context ends: the session's own cause, unless the session was moving onto a
// new build, in which case the stop is the move's. The supervisor restarts a
// scheduler whose move has gone on past its limit by asking it to stop, and a
// run stopped by that is stopped by the harness's own restart exactly as one
// the drain bound stopped is, so it is recorded and taken up again the same
// way rather than ended as cancelled.
//
// It is answered on whichever goroutine the session's context ended on, so it
// reads only what the lock guards and the wall clock, never the scheduler's
// own clock, which is the session goroutine's; the run dates its own record of
// the stop by its own clock (pauseForRedeploy).
func (h *hostedLandings) stopCause(session context.Context) (error, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.move == nil {
		return context.Cause(session), false
	}
	stop := *h.move
	stop.At = time.Now().UTC()
	return stop, true
}

// hostedContext is the context a session hosts one run under: one of its own,
// so the drain bound can stop it without stopping the session, carrying the
// landing notice and the check yield the bound reaches the run through.
//
// The run's context carries the session's values and deadline but not its
// cancellation directly: when the session's context ends, the run is stopped
// with stopCause, so a session asked to stop while it moves onto a new build
// stops its runs for the move.
func hostedContext(ctx context.Context, index int, landings *hostedLandings) (context.Context, context.CancelCauseFunc) {
	base := context.WithoutCancel(ctx)
	endDeadline := context.CancelFunc(func() {})
	if deadline, bounded := ctx.Deadline(); bounded {
		base, endDeadline = context.WithDeadline(base, deadline)
	}
	runCtx, cancelRun := context.WithCancelCause(base)
	release := context.AfterFunc(ctx, func() {
		cause, moving := landings.stopCause(ctx)
		// A session that ran out of its own deadline, and is not moving, leaves
		// the run to the same deadline, which it carries, so the run ends timed
		// out as it always did.
		if !moving && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return
		}
		cancelRun(cause)
	})
	cancel := context.CancelCauseFunc(func(cause error) {
		release()
		cancelRun(cause)
		endDeadline()
	})
	runCtx = withLandingNotice(runCtx, func() { landings.begun(index) })
	runCtx, yield := withCheckYield(runCtx, cancel)
	landings.mu.Lock()
	defer landings.mu.Unlock()
	if landings.yields == nil {
		landings.yields = make(map[int]*checkYield)
	}
	landings.yields[index] = yield
	return runCtx, cancel
}

// yieldAt is the check yield of the run hosted at index, where it was hosted
// with one.
func (h *hostedLandings) yieldAt(index int) *checkYield {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.yields[index]
}

func (h *hostedLandings) begun(index int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.landing == nil {
		h.landing = make(map[int]bool)
	}
	h.landing[index] = true
}

func (h *hostedLandings) landingAt(index int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.landing[index]
}

// checkYieldKey is the context key a hosted run's checkYield travels under.
type checkYieldKey struct{}

// checkYield is how a session past its drain bound stops a run that has a
// check running without starting that check over: rather than cancelling the
// run, it asks it to stop at its next boundary between checks, and the run's
// check stage, which asks at each such boundary, cancels itself there with the
// drain as the cause. From there it is stopped exactly as a run the session
// cancelled is, at its checks, and the checks it has passed keep their results
// (keptchecks.go), so nothing it ran is run again.
//
// It is asked from the session's goroutine and answered from the run's, so it
// is guarded.
type checkYield struct {
	mu     sync.Mutex
	cancel context.CancelCauseFunc
	asked  *RedeployDrain
}

// withCheckYield is a hosted run's context carrying the yield the session asks
// through, and the yield itself.
func withCheckYield(ctx context.Context, cancel context.CancelCauseFunc) (context.Context, *checkYield) {
	yield := &checkYield{cancel: cancel}
	return context.WithValue(ctx, checkYieldKey{}, yield), yield
}

// ask is the session asking the run to stop before its next check. Asking
// again changes nothing: the first ask's moment is the stop's.
func (y *checkYield) ask(drained RedeployDrain) {
	y.mu.Lock()
	defer y.mu.Unlock()
	if y.asked == nil {
		y.asked = &drained
	}
}

// yieldBetweenChecks is the run's check stage at a boundary between checks —
// before a check launches, and once the last has ended — stopping there if its
// hosting session asked it to. It reports whether it stopped.
func yieldBetweenChecks(ctx context.Context) bool {
	yield, wired := ctx.Value(checkYieldKey{}).(*checkYield)
	if !wired || yield == nil {
		return false
	}
	yield.mu.Lock()
	defer yield.mu.Unlock()
	if yield.asked == nil {
		return false
	}
	yield.cancel(*yield.asked)
	return true
}

// passPublicationsKey is the context key a session's passPublications travels
// under, on the context its recurring passes take their turns in.
type passPublicationsKey struct{}

// passPublications is the document landing runs a session's recurring passes
// have going. A pass can publish a document its role wrote (internal/chat,
// PublishDocuments), and that run is short and is never stopped for a
// restart: the session waits for each to end before it stops its passes, and
// once its drain bound has run out it lets no pass start another, which is
// left waiting for the session that comes back to start instead
// (holdDocumentForRestart).
//
// It is counted from the passes' goroutines and read from the session's, so it
// is guarded.
type passPublications struct {
	mu      sync.Mutex
	running int
	closed  bool
}

func withPassPublications(ctx context.Context, publications *passPublications) context.Context {
	return context.WithValue(ctx, passPublicationsKey{}, publications)
}

func passPublicationsOf(ctx context.Context) *passPublications {
	publications, _ := ctx.Value(passPublicationsKey{}).(*passPublications)
	return publications
}

// begin is a document landing run starting, or continuing a run already
// recorded, inside a pass. A new run is refused once the drain bound has run
// out; one already recorded is continued whatever, because stopping it is
// what this exists to prevent. Where begin agrees, end is owed.
func (p *passPublications) begin(recorded bool) bool {
	if p == nil {
		return true
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed && !recorded {
		return false
	}
	p.running++
	return true
}

func (p *passPublications) end() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.running--
}

// close is the drain bound having run out: no pass starts a new document
// landing run from here.
func (p *passPublications) close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
}

// active is how many document landing runs the passes have going.
func (p *passPublications) active() int {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.running
}

// passMoveKey is the context key a session's passMove travels under, on the
// context its recurring passes take their turns in.
type passMoveKey struct{}

// passMove is a session's move onto a new build having fallen due, as its
// recurring passes read it between turns. A pass takes several turns, each of
// which can run for many minutes, and a pass that went on taking them while the
// session waited to restart ran past the drain bound and was stopped part-way,
// to be taken again from its start on the new build. Where builds land more
// often than a pass takes to run, every pass was stopped and none completed. So
// from the moment the move is due a pass starts no further turn: it ends once
// the turn it is in has given its account, keeping that account as a partial
// pass whose rest waits for the next firing (Trigger.run), and the restart is
// held only for the turn already under way.
//
// It is set from the session's goroutine and read from the passes', so it is
// guarded.
type passMove struct {
	mu  sync.Mutex
	due bool
}

func withPassMove(ctx context.Context, move *passMove) context.Context {
	return context.WithValue(ctx, passMoveKey{}, move)
}

// begin is the session's move onto a new build falling due. A session never
// calls a move off once it is due, so nothing clears it.
func (m *passMove) begin() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.due = true
}

// moveDueForPass reports whether the session a pass is taking its turns in is
// waiting to restart onto a new build, so the pass should start no further
// turn. A pass run outside a watching session is never told so.
func moveDueForPass(ctx context.Context) bool {
	move, _ := ctx.Value(passMoveKey{}).(*passMove)
	if move == nil {
		return false
	}
	move.mu.Lock()
	defer move.mu.Unlock()
	return move.due
}

// pauseForRedeploy ends this process's part in a run its hosting session
// stopped for a redeploy, leaving the run in flight for the session that comes
// back.
//
// The stop is made durable first, and only where the run can be continued from
// it: a run stopped at its checks or its review before it recorded a developer
// session, or at a phase nothing knows how to re-enter, has nothing a continuation could pick up, and
// is ended as cancelled with its branch and worktree preserved and its reason
// naming the redeploy — never left in flight with a marker nothing can act on,
// and never silently held.
//
// A run stopped at its promotion before its change landed is continued like the
// rest: the session that comes back makes the promotion again on the approval
// that stands (redeployStoppedAtPromotion). A run stopped after its change
// landed, at the publication or completion that follows, has nothing to make
// again and is left to the maintenance sweep to finish (leaveLandedForSweep).
//
// cause is what the run's step ended on. Where it is the stop itself, the run
// stopped between steps or let the step it was in finish; anything else is a
// step the stop cut off part-way, which is recorded in its own words
// (redeployCutOff) and treated as the restart's, never as that step failing.
//
// The run's workflow instance was left in the state the stop found it in
// (stoppedForRestart). A run kept in flight leaves it there for the session that
// comes back; a run ended as cancelled here sends it to that state's ending
// first, so the instance does not read as still going beside a cancelled run
// (observeRestartEnded).
func (a *activeRun) pauseForRedeploy(ctx context.Context, drained RedeployDrain, cause error) (Outcome, error) {
	stopped := runstate.RedeployStop{
		At:           a.pipeline.clock().Now(),
		Phase:        a.state.Phase,
		BoundSeconds: int64(drained.Bound / time.Second),
		SessionID:    drained.SessionID,
		CutOff:       redeployCutOff(cause),
		ProcessStop:  drained.Signal,
	}
	if a.state.Phase == runstate.PhaseChecking {
		stopped.Checks = stoppedChecks(drained, a.outcome.Checks)
	}
	if a.state.Integration != nil {
		return a.leaveLandedForSweep(ctx, stopped)
	}
	a.state.RedeployStop = &stopped
	if !stoppedForRedeployIsResumable(a.state) {
		a.state.RedeployStop = nil
		a.observeRestartEnded(ctx)
		return a.fail(fmt.Errorf("%w; the run was at its %s phase with nothing recorded that a continuation could pick up, so it is cancelled with its branch and worktree preserved rather than held for a session that could not re-adopt it",
			drained, nonEmpty(string(a.state.Phase), "unrecorded")), runstate.StatusCancelled)
	}
	a.state.UpdatedAt = stopped.At
	if err := a.pipeline.Store.Save(a.state); err != nil {
		// A stop that could not be made durable leaves nothing for the session
		// that comes back to re-adopt, so the run is ended as cancelled rather
		// than left in flight claiming a continuation that is not recorded.
		a.state.RedeployStop = nil
		a.observeRestartEnded(ctx)
		return a.fail(fmt.Errorf("%w; recording the stop failed, so the run is cancelled with its branch and worktree preserved rather than held: %v", drained, err), runstate.StatusCancelled)
	}
	a.outcome.Status = runstate.StatusRunning
	a.outcome.Phase = a.state.Phase
	a.outcome.Paused = true
	a.outcome.RedeployStop = &stopped
	a.outcome.Branch = a.state.Branch
	a.outcome.WorktreePath = a.state.WorktreePath
	a.outcome.BaseCommit = a.state.BaseCommit
	a.outcome.ProviderSessionID = a.state.ProviderSessionID
	if !a.claimed {
		return a.outcome, nil
	}
	recordCtx, cancel := runTrackerContext(a.state.RunID, a.state.WorkItemID)
	defer cancel()
	if _, err := a.pipeline.Tracker.RecordOutcome(recordCtx, a.state.WorkItemID, renderRedeployStopNotes(a.outcome)); err != nil {
		// The stop is already durable, so a note that could not be written costs
		// the run nothing. It is still reported, for the same reason every other
		// pause reports it: an operator watching the tracker would otherwise see
		// the item simply stop moving.
		return a.outcome, PauseNoteError{What: "the redeploy stop", Err: err}
	}
	return a.outcome, nil
}

// redeployCutOff is the step a stop for a restart cut off, in the words it
// failed with, or empty where the run ended on the stop itself.
// A cause that joins the stop to a step's failure — a commit the stop's grace
// ran out on — names that step. A developer or reviewer invocation the stop
// ended is not a harness step and is not named: the run is owed that
// invocation again, as it always was, and the provider's words for being
// stopped say nothing about it.
func redeployCutOff(cause error) string {
	causes := []error{cause}
	if joined, ok := cause.(interface{ Unwrap() []error }); ok {
		causes = joined.Unwrap()
	}
	var cut []string
	for _, each := range causes {
		var drained RedeployDrain
		var asked shutdown.Stop
		if each == nil || errors.As(each, &drained) || errors.As(each, &asked) {
			continue
		}
		if class, classified := recordedStopIn(each); classified && class == runstate.StopProvider {
			continue
		}
		cut = append(cut, each.Error())
	}
	return oneline.Fold(strings.Join(cut, "; "), runstate.MaxRedeployCutOffBytes/2)
}

// stoppedCheckCommandBytes bounds each command the record of a stop at a run's
// checks names (runstate.RedeployStopChecks): a command is kept on one line and
// cut to this many bytes, and whatever compares a configured check with the
// record folds the check the same way first.
const stoppedCheckCommandBytes = 512

// stoppedChecks is what a stop at a run's checks did to them: the check the
// session let finish, where it waited for one, and, from the stage's results,
// a check the stop cut short and each that said it could not run. Every other
// check of the stage either passed, and is kept, or had not started.
func stoppedChecks(drained RedeployDrain, results []checks.Result) *runstate.RedeployStopChecks {
	stopped := &runstate.RedeployStopChecks{WaitedFor: drained.WaitedFor}
	for _, result := range results {
		switch {
		case result.Passed:
		case result.CouldNotRun != "":
			stopped.CouldNotRun = append(stopped.CouldNotRun, oneline.Fold(result.Command, stoppedCheckCommandBytes))
		case result.StoppedByCaller && !result.NotLaunched:
			stopped.CutShort = oneline.Fold(result.Command, stoppedCheckCommandBytes)
		}
	}
	return stopped
}

// stoppedForRedeployIsResumable reports a run its hosting session stopped for a
// redeploy and which can be continued from durable state. A run at its
// developer attempt continues in the session that attempt established, or in a
// new one in the same worktree where none was reported; a run at its checks or its review re-earns the gate from
// the checks, in the worktree the developer left, and needs the session for
// the independence integration later demands. A run at its promotion is never
// stopped for a redeploy, so it is never one of these.
func stoppedForRedeployIsResumable(state runstate.State) bool {
	if state.Status != runstate.StatusRunning || state.RedeployStop == nil {
		return false
	}
	// A run the drain stopped while it was already parked — asleep on a usage
	// limit, held by the operator, waiting on a directive or on other work — is
	// owed what that park owed it, which the park's own marker already says how
	// to continue. The stop is recorded beside it so the session that comes back
	// picks the run up, and the park is honoured from there.
	if pausedForEpic(state) || pausedForUsageLimit(state) || pausedForOperatorHold(state) || pausedForDirective(state) || pausedForDependency(state) || pausedForCIWait(state) {
		return true
	}
	switch state.Phase {
	case runstate.PhaseDeveloping, runstate.PhaseChecking, runstate.PhaseReviewing:
	case runstate.PhaseIntegrating:
		if !redeployStoppedAtPromotion(state) {
			return false
		}
	default:
		return false
	}
	// A developer attempt stopped before the provider reported a session has
	// nothing to resume in, but it also has nothing a fresh session would lose:
	// what the attempt wrote is in the preserved worktree, and the continuation
	// starts a new developer session there. Cancelling it instead would end a
	// run for a new build, which is not a reason to end one.
	if state.ProviderSessionID == "" && state.Phase != runstate.PhaseDeveloping {
		return false
	}
	return state.WorktreePath != "" && state.Branch != "" && state.BaseCommit != ""
}

// redeployStoppedAtPromotion reports a run a restart onto a new build stopped
// at its promotion before its change landed: running, at the integrating phase
// with the stop recorded there, its approval standing and no landing recorded,
// and holding the target, branch, worktree and developer session a promotion is
// made from and its independence is checked against. Such a run is taken up
// again at the promotion, exactly as an integration the environment stopped is
// (resumableIntegration): the checks passed and the reviewer approved, and the
// restart says nothing about the change. A replay conflict on the record is
// the one stop at a promotion that a person answers, so a run carrying one is
// not this.
//
// A promotion the stop cut off after its guarded change and before the landing
// was recorded is made again from here: the drift check before it finds the
// target already moved, and the replay that follows finds nothing left to land,
// as it does for an integration the environment stopped at the same point.
func redeployStoppedAtPromotion(state runstate.State) bool {
	if state.RedeployStop == nil || state.RedeployStop.Phase != runstate.PhaseIntegrating {
		return false
	}
	return promotionTakenUpAfterRestart(state)
}

// promotionTakenUpAfterRestart is redeployStoppedAtPromotion short of the stop
// itself: a run at its promotion that a stop for a restart may leave for the
// session that comes back to take up there. The supervisor's forced stop asks
// it before it writes that stop (PreserveRunsOfForcedHost).
func promotionTakenUpAfterRestart(state runstate.State) bool {
	if state.Status != runstate.StatusRunning || state.Phase != runstate.PhaseIntegrating {
		return false
	}
	if state.ReplayConflict != nil || !state.ApprovedAwaitingIntegration() {
		return false
	}
	return state.ProviderSessionID != "" && state.TargetBranch != "" &&
		state.WorktreePath != "" && state.Branch != "" && state.BaseCommit != ""
}

// leaveLandedForSweep ends this process's part in a run a restart onto a new
// build stopped after its change landed. What is left — the publication, the
// item's notes and closure, and the clean-up — is what the maintenance sweep
// does for any landed run whose process ended (Reconciler.completeIntegrated),
// so the run is left in flight for it, recorded as stopped after its landing,
// rather than cancelled for a decision nobody has to make or taken up by the
// session that comes back to make a landing again.
func (a *activeRun) leaveLandedForSweep(ctx context.Context, stopped runstate.RedeployStop) (Outcome, error) {
	written, err := a.pipeline.Store.Update(context.WithoutCancel(ctx), a.state.RunID, runstate.StoppedAfterLanding{Stop: stopped, Landing: *a.state.Integration})
	if err != nil {
		return a.outcome, fmt.Errorf("record that the restart stopped run %s after its change landed: %w", a.state.RunID, err)
	}
	a.state = written
	a.outcome.Status = runstate.StatusRunning
	a.outcome.Phase = a.state.Phase
	a.outcome.Paused = true
	a.outcome.Branch = a.state.Branch
	a.outcome.WorktreePath = a.state.WorktreePath
	a.outcome.BaseCommit = a.state.BaseCommit
	a.outcome.ProviderSessionID = a.state.ProviderSessionID
	if !a.claimed {
		return a.outcome, nil
	}
	recordCtx, cancel := runTrackerContext(a.state.RunID, a.state.WorkItemID)
	defer cancel()
	if _, err := a.pipeline.Tracker.RecordOutcome(recordCtx, a.state.WorkItemID, renderLandedBeforeRestartNotes(a.state)); err != nil {
		return a.outcome, PauseNoteError{What: "the stop after the landing", Err: err}
	}
	return a.outcome, nil
}

// landedUnrecorded reports a run taken up at its promotion whose branch the
// repository already shows on its target: a restart stopped the promotion after
// it moved the target and before the landing was saved, which the supervisor's
// forced stop can do, since it reads the run's record rather than the process.
// A repository that cannot be read says no, and the promotion's own drift check
// stands guard as it does for every promotion.
func (a *activeRun) landedUnrecorded(ctx context.Context) bool {
	observation, err := a.pipeline.Worktrees.Observe(ctx, a.worktree)
	return err == nil && observation.BranchIntegrated
}

// leaveUnrecordedLandingForSweep leaves a run whose landing the repository
// shows but its record does not to the maintenance sweep, which records that
// landing from the repository and finishes the run
// (Reconciler.recoverIntegration). Making the promotion again would find the
// target moved and replay a change that is already there. The restart that
// stopped it is kept on the record as the stop the run was taken up from
// (Readopted).
func (a *activeRun) leaveUnrecordedLandingForSweep(ctx context.Context) (Outcome, error) {
	written, err := a.pipeline.Store.Update(context.WithoutCancel(ctx), a.state.RunID, runstate.RestartStopTakenUp{At: a.pipeline.clock().Now()})
	if err != nil {
		return a.outcome, fmt.Errorf("leave run %s, whose change is already on %s, to the sweep: %w", a.state.RunID, a.state.TargetBranch, err)
	}
	a.state = written
	a.outcome.Status = runstate.StatusRunning
	a.outcome.Phase = a.state.Phase
	a.outcome.Paused = true
	return a.outcome, nil
}

// describeLandedBeforeRestart is the stop of a run after its change landed, as
// one clause, for the item's note and the sweep's account.
func describeLandedBeforeRestart(state runstate.State) string {
	stopped := state.LandedBeforeRestart
	target := state.TargetBranch
	if state.Integration != nil && state.Integration.TargetBranch != "" {
		target = state.Integration.TargetBranch
	}
	why := "a restart onto a new build"
	if stopped.ForProcessStop() {
		why = fmt.Sprintf("a stop for a restart, because the process carrying it was asked to stop (%s),", stopped.ProcessStop)
	}
	said := fmt.Sprintf("%s stopped the run at its %s phase at %s, after its change had landed on %s",
		why, stopped.Phase, stopped.At.UTC().Format(time.RFC3339), target)
	if stopped.CutOff != "" {
		said += " (it cut off " + strings.TrimSuffix(stopped.CutOff, ".") + ", which counts as the restart and not as that step failing)"
	}
	return said + "; the maintenance sweep finishes it from the repository, and nothing is charged"
}

// renderLandedBeforeRestartNotes is the note the item is given when a restart
// stops its run after the change landed.
func renderLandedBeforeRestartNotes(state runstate.State) string {
	lines := []string{
		"Yoyodyne was restarted while this run was finishing: " + describeLandedBeforeRestart(state) + ".",
		"The change is on the target branch. What remains is recording the landing on this item, closing it, and removing the run's worktree, and the next maintenance sweep does that without anyone deciding anything.",
		"Run: " + state.RunID,
		"Branch: " + state.Branch,
	}
	return strings.Join(lines, "\n")
}

// describeRedeployStop is the stop as one clause, for the reconcile listing and
// the schedule that re-adopts the run.
func describeRedeployStop(stopped runstate.RedeployStop) string {
	if stopped.ForProcessStop() {
		return fmt.Sprintf("the run was %s; its branch, worktree and developer session are kept, and %s",
			stopped.Says(), redeployStepSays(stopped))
	}
	return fmt.Sprintf("the watch session hosting it stopped it at its %s phase at %s to restart into the build deployed over it, after draining for its bound of %s; %s",
		stopped.Phase, stopped.At.UTC().Format(time.RFC3339), stopped.Bound(), redeployStepSays(stopped))
}

// redeployStepSays is what became of the step the run was in when the restart
// stopped it, in plain words: let finish, or cut off and counted as the
// restart's own stop rather than as that step failing.
func redeployStepSays(stopped runstate.RedeployStop) string {
	if stopped.CutOff == "" {
		return "no step the harness had started was cut off: the run stopped between steps, or once the step it was in had finished"
	}
	return "the restart cut off a step the harness had started (" + strings.TrimSuffix(stopped.CutOff, ".") + "), which counts as the harness's own restart and not as that step failing, so nothing is charged and the run is taken up again"
}

// renderRedeployStopNotes describes a run its hosting session stopped for a
// redeploy, on the work item. It says plainly that the work was not abandoned
// and who continues it, because an operator reading a claimed item that has
// gone quiet has to be able to tell waiting from stopped.
func renderRedeployStopNotes(outcome Outcome) string {
	stopped := outcome.RedeployStop
	if stopped.ForProcessStop() {
		return renderProcessStopNotes(outcome)
	}
	said := fmt.Sprintf("Yoyodyne paused this run for a redeploy: the watch session hosting it found a build deployed over it, drained for its bound of %s, and restarted with this run still at its %s phase. The run was stopped and preserved rather than waited out; nothing here says the change is wrong.",
		stopped.Bound(), stopped.Phase)
	if atChecks := stopped.Checks; atChecks != nil {
		said = fmt.Sprintf("Yoyodyne paused this run for a redeploy: the watch session hosting it found a build deployed over it, drained for its bound of %s, and stopped this run at its checks to restart. Nothing here says the change is wrong.",
			stopped.Bound())
		switch {
		case atChecks.CutShort != "":
			said += fmt.Sprintf(" %s was still running when the run was stopped, so it runs again from its start when the run is picked back up.", atChecks.CutShort)
		case atChecks.WaitedFor != "":
			said += fmt.Sprintf(" %s was running when the bound ran out, so the session let it finish rather than start it over, and the run stopped before its next check.", atChecks.WaitedFor)
		default:
			said += " No check was running when the run stopped, so none was cut short."
		}
	}
	if stopped.CutOff != "" {
		said += fmt.Sprintf(" The restart cut off a step the harness had started (%s). That is the harness's own restart, not that step failing.", strings.TrimSuffix(stopped.CutOff, "."))
	}
	said += fmt.Sprintf(" This run is waiting to resume on the new build from its %s step; no repair attempt or re-run is spent on it.", stopped.Phase)
	if stopped.Phase == runstate.PhaseIntegrating {
		said += " Its change had not landed yet, and its passed checks and the reviewer's approval stand, so the promotion is made again on the new build with nothing checked or reviewed again unless the target branch has moved."
	}
	if outcome.ProviderSessionID == "" && stopped.Phase == runstate.PhaseDeveloping {
		said += " The developer had not reported a session when it was stopped, so it resumes in a new session in the same worktree, with what it had written kept."
	}
	lines := []string{
		said,
		"Run: " + outcome.RunID,
		"Branch: " + outcome.Branch,
		"Worktree: " + outcome.WorktreePath,
	}
	if outcome.ProviderSessionID != "" {
		lines = append(lines, "Claude session: "+outcome.ProviderSessionID)
	}
	lines = append(lines,
		"This item stays claimed and its branch, worktree, developer session, and every counter are preserved.",
		"The session that comes back re-adopts this run at its first pull and continues it from here; `yoyo run` on this item continues it too, if no session does.",
	)
	return strings.Join(lines, "\n")
}

// renderProcessStopNotes describes, on the work item, a run stopped because the
// process carrying it was asked to stop. It says what renderRedeployStopNotes
// says of a move onto a new build, in the words that fit this stop: the work
// was kept, and the next session started continues it ahead of new work.
func renderProcessStopNotes(outcome Outcome) string {
	stopped := outcome.RedeployStop
	said := fmt.Sprintf("Yoyodyne stopped this run for a restart: the process carrying it was asked to stop (%s), by `yoyo stop` or from outside, at %s, while the run was at its %s phase. Nothing here says the change is wrong.",
		stopped.ProcessStop, runstate.LocalStamp(stopped.At), stopped.Phase)
	if atChecks := stopped.Checks; atChecks != nil && atChecks.CutShort != "" {
		said += fmt.Sprintf(" %s was still running when the run was stopped, so it runs again from its start when the run is picked back up.", atChecks.CutShort)
	}
	if stopped.CutOff != "" {
		said += fmt.Sprintf(" The stop cut off a step the harness had started (%s). That is the stop, not that step failing.", strings.TrimSuffix(stopped.CutOff, "."))
	}
	said += fmt.Sprintf(" What the developer had written is committed on the run's branch, and the run continues from its %s step when the product is started again; no repair attempt or re-run is spent on it.", stopped.Phase)
	lines := []string{
		said,
		"Run: " + outcome.RunID,
		"Branch: " + outcome.Branch,
		"Worktree: " + outcome.WorktreePath,
	}
	if outcome.ProviderSessionID != "" {
		lines = append(lines, "Claude session: "+outcome.ProviderSessionID)
	}
	lines = append(lines,
		"This item stays claimed and its branch, worktree, developer session, and every counter are kept, so it is not given back to a fresh start from main.",
		"The next watching session started (`yoyo start`) takes this run up at its first pull, ahead of new work; `yoyo run` on this item continues it too.",
	)
	return strings.Join(lines, "\n")
}

// queueCheckStagesKey is the context key a session's queueCheckStages travels under, on
// the context its merge queue passes work in.
type queueCheckStagesKey struct{}

// queueCheckStages is the merge queue check stages a session's queue passes have
// going. A stage stopped part-way is set aside: the checks that had passed in
// it keep their results, and the others run again, the one cut off from its
// start (keptQueueChecks in mergequeueworker.go). So that the check under way
// is not thrown away, a move onto a new build never stops a queue pass in its
// checks: it waits for the stage to end, each check held to its own configured
// limit, however long past the drain bound that is. So that the wait always
// ends, no queue starts a new check stage, or checks a candidate ahead, from
// the moment the move falls due (moveDue); the session that comes back runs
// it. This is part 2 of the ruling on moves onto a new build in
// docs/designs/management-and-supervision.md.
//
// It is written from the passes' goroutines and read from the session's, so it
// is guarded.
type queueCheckStages struct {
	mu sync.Mutex
	// due is a move onto a new build having fallen due: no new check stage
	// starts. closed is the drain bound having run out: nothing new starts
	// at all, a review included.
	due    bool
	closed bool
	stages map[runstate.MergeQueueKey]*queueCheckStage
}

// queueCheckStage is one queue's check stage in progress: which generation,
// the check it is on, when that check launched and under what limit, and when
// any of that last changed.
type queueCheckStage struct {
	generation uint64
	check      string
	launched   time.Time
	limit      time.Duration
	changed    time.Time
}

func withQueueCheckStages(ctx context.Context, checks *queueCheckStages) context.Context {
	return context.WithValue(ctx, queueCheckStagesKey{}, checks)
}

func queueCheckStagesOf(ctx context.Context) *queueCheckStages {
	checks, _ := ctx.Value(queueCheckStagesKey{}).(*queueCheckStages)
	return checks
}

// begin is a queue's check stage starting. It is refused once a move onto a
// new build is due; where it agrees, end is owed.
func (q *queueCheckStages) begin(key runstate.MergeQueueKey, generation uint64, now time.Time) bool {
	if q == nil {
		return true
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed || q.due {
		return false
	}
	if q.stages == nil {
		q.stages = map[runstate.MergeQueueKey]*queueCheckStage{}
	}
	q.stages[key] = &queueCheckStage{generation: generation, changed: now}
	return true
}

// accepting reports whether a new check stage may start: false once the drain
// bound has run out.
func (q *queueCheckStages) accepting() bool {
	if q == nil {
		return true
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	return !q.closed
}

// startsChecks reports whether a new candidate check may start, in a check
// stage or ahead of one: false once a move onto a new build is due.
func (q *queueCheckStages) startsChecks() bool {
	if q == nil {
		return true
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	return !q.closed && !q.due
}

// moveDue is a move onto a new build having fallen due: from here no queue
// starts a new candidate check, so the move waits only for the ones already
// running.
func (q *queueCheckStages) moveDue() {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.due = true
}

// started is the stage beginning a check, and launched that check launching
// under its limit.
func (q *queueCheckStages) started(key runstate.MergeQueueKey, check string, now time.Time) {
	q.update(key, func(stage *queueCheckStage) {
		stage.check, stage.launched, stage.limit, stage.changed = check, time.Time{}, 0, now
	})
}

func (q *queueCheckStages) launched(key runstate.MergeQueueKey, limit time.Duration, now time.Time) {
	q.update(key, func(stage *queueCheckStage) {
		stage.launched, stage.limit, stage.changed = now, limit, now
	})
}

func (q *queueCheckStages) update(key runstate.MergeQueueKey, change func(*queueCheckStage)) {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if stage, ok := q.stages[key]; ok {
		change(stage)
	}
}

func (q *queueCheckStages) end(key runstate.MergeQueueKey) {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	delete(q.stages, key)
}

// restarting reports whether the drain bound has run out, so a check stage
// stopped from here was cut off by the session's restart.
func (q *queueCheckStages) restarting() bool {
	if q == nil {
		return false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.closed
}

// close is the drain bound having run out: no queue starts a check stage from
// here.
func (q *queueCheckStages) close() {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.closed = true
}

// waiting is each queue whose check stage the restart is waiting for at a
// moment, with the latest time its current check can run to: its launch plus
// its limit, or, for a check not yet launched — between two checks, or waiting
// for a heavy check's place — checkYieldGrace from the stage's last change. A
// stage past that and the grace after it is not waited for. There is no
// ceiling beyond the check's own limit: a move never cuts a queue check off,
// and no new stage starts once the move is due, so the wait always ends.
func (q *queueCheckStages) waiting(now time.Time) map[runstate.MergeQueueKey]runstate.WatchCheckWait {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	waits := map[runstate.MergeQueueKey]runstate.WatchCheckWait{}
	for key, stage := range q.stages {
		until := stage.changed.Add(checkYieldGrace)
		if !stage.launched.IsZero() && stage.limit > 0 {
			until = stage.launched.Add(stage.limit)
		}
		if !now.Before(until.Add(checkYieldGrace)) {
			continue
		}
		check := nonEmpty(stage.check, "its first check")
		waits[key] = runstate.WatchCheckWait{Queue: key.TargetBranch, Generation: stage.generation, Check: oneline.Fold(check, 512), Until: until}
	}
	return waits
}
