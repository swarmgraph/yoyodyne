package orchestrator

// What works the merge queues. docs/designs/merge-queue-design.md
// is the design; the worker (mergequeueworker.go), the promoter
// (mergequeuepromotion.go) and recovery (mergequeuerecovery.go) are the parts,
// and this is the loop that takes one queue through them until it has nothing
// more it can do now.
//
// One pass of one queue, in order: a failed candidate is read for what it says
// and handed back where it is the change's (Recover); an entry whose change
// already reached the target, or whose pull request was closed, outside the
// queue leaves it (SettleOutside); a waiting entry that no longer merges onto
// the target is handed back (mergequeueconflicts.go); the first unfinished entry is landed, or
// taken up where an earlier pass stopped (Promote); and where nothing is under
// way the next waiting entry's candidate is built, checked and reviewed
// (Work). Each of the five takes the queue's worker lease
// for itself, so one process works a queue at a time however many sessions are
// watching, and a pass that finds the lease taken does nothing. A pass ends on
// its own: when the queue has nothing waiting, when what is left waits on
// something outside the harness — the operator's pause, a provider, a merge the
// forge holds, GitHub not being reachable (mergequeuegithubwait.go) — or when it stops on something a person or the development
// manager has to look at. It is bounded in steps as well, and the next pass
// carries on from the records.
//
// Neither a pass nor a queued entry is a run, so neither holds a developer
// slot; the reviews a pass asks for are charged to the run whose change they
// judge, as every review is. What the pass ended on is written beside the
// queue (runstate's MergeQueuePass) for status and the dashboard to read.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/recovery"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// maxMergeQueuePassSteps bounds the steps one pass takes. A step lands an
// entry, hands one back, or verifies one, so this is several entries' worth;
// what is left is the next pass's.
const maxMergeQueuePassSteps = 24

// MergeQueueDirectory is what the driver reads to find the queues with work in
// them, and where it writes what a pass found. It is satisfied by
// *runstate.MergeQueueStore.
type MergeQueueDirectory interface {
	Keys() ([]runstate.MergeQueueKey, error)
	Entries(key runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error)
	Landing(key runstate.MergeQueueKey, entryID string) (runstate.MergeQueueLanding, bool, error)
	RecordPass(ctx context.Context, key runstate.MergeQueueKey, pass runstate.MergeQueuePass) error
}

// MergeQueueDriver works the product's merge queues.
type MergeQueueDriver struct {
	Worker   MergeQueueWorker
	Promoter MergeQueuePromoter
	Queues   MergeQueueDirectory
	// Held takes up the approved changes the queue held out because the
	// target required the forge's own merge queue (mergequeueheld.go). Nil
	// takes none up.
	Held *MergeQueueHeldChanges
	// Identity takes up the runs that stopped only because the harness could
	// not reach GitHub as itself, once GitHub answers that identity again
	// (githubidentity.go). Nil takes none up.
	Identity *GitHubIdentityStops
	// MergeTests remembers which waiting entries merged cleanly onto the target
	// as it stands, so a pass merges again only what could answer differently.
	// Nil remembers within one pass.
	MergeTests *MergeQueueMergeTests
	// Logins remembers which queues' last pass ended on GitHub's command line
	// tool answering that it is not logged in, so a pass stops on that answer
	// only when the pass before it had it too. Nil remembers nothing between
	// passes, and a pass stops on the first such answer.
	Logins *MergeQueueLoginAnswers
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// TakeHeld takes up the changes the merge queue held whose condition has
// cleared. The same look also takes up the runs stopped because GitHub would
// not accept the harness's identity, once GitHub answers it again, and folds
// what that found into the pass: its runs count as Held, and those taken up as
// Resumed.
func (d MergeQueueDriver) TakeHeld(ctx context.Context) MergeQueueHeldPass {
	var pass MergeQueueHeldPass
	if d.Held != nil {
		pass = d.Held.Take(ctx)
	}
	if d.Identity != nil {
		identity := d.Identity.Take(ctx)
		pass.Held += identity.Stopped
		pass.Resumed += identity.TakenUp
		switch {
		case pass.Says == "":
			pass.Says = identity.Says
		case identity.Says != "":
			pass.Says += ". " + identity.Says
		}
	}
	return pass
}

func (d MergeQueueDriver) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// Pending is every queue with an entry the queue has not finished with: one
// not landed and not handed back, or handed back and not yet given to whoever
// takes it up. It reads every queue whether or not execution.merge_queue is
// on, because turning the switch off admits nothing new and drains what was
// already admitted.
func (d MergeQueueDriver) Pending() ([]runstate.MergeQueueKey, error) {
	keys, err := d.Queues.Keys()
	if err != nil {
		return nil, err
	}
	var pending []runstate.MergeQueueKey
	for _, key := range keys {
		unfinished, err := d.unfinished(key)
		if err != nil {
			return nil, err
		}
		if unfinished {
			pending = append(pending, key)
		}
	}
	return pending, nil
}

func (d MergeQueueDriver) unfinished(key runstate.MergeQueueKey) (bool, error) {
	entries, err := d.Queues.Entries(key)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		landing, found, err := d.Queues.Landing(key, entry.EntryID)
		if err != nil {
			return false, err
		}
		switch {
		case !found:
			return true, nil
		case landing.PassedOver != nil:
			// The development manager passed it over, so nothing is owed to it.
		case landing.Handback != nil:
			if handbackOwed(*landing.Handback) {
				return true, nil
			}
		case landing.Completion == nil || !landing.Completion.Whole():
			return true, nil
		}
	}
	return false, nil
}

// stuckAge is triage.stuck_merge_age: how long a merge may wait with the
// forge before it is withdrawn, as a run's own queued merge may.
func (d MergeQueueDriver) stuckAge() time.Duration {
	if d.Promoter.Pipeline == nil {
		return 0
	}
	return time.Duration(d.Promoter.Pipeline.Config.Triage.StuckMergeAge)
}

// heldTooLong reports a merge the forge has held past the limit, or a
// candidate GitHub would not merge directly for that long
// (MergeQueuePromotion.NotMergeable). The limit counts from when the harness
// asked the forge for the merge, or opened the pull request of the candidate
// it would not merge, or from when it last asked GitHub to start a check it
// had not started (MergeQueuePromotion.ForgeHeldSince), which is only ever
// done for the entry
// at the head of the queue, so the time an entry spent waiting behind others,
// and having its own candidate checked and reviewed, never counts toward it.
func (d MergeQueueDriver) heldTooLong(promoted MergeQueuePromotion) bool {
	return promoted.ForgeHeldSince != nil && d.stuckAge() > 0 && d.now().Sub(*promoted.ForgeHeldSince) > d.stuckAge()
}

// heldTooLongReason says why a merge the forge held past the limit is
// withdrawn: how long the forge held it, counted from when the harness asked
// for it, and how long the entry was in the queue before that, which the limit
// does not count.
func (d MergeQueueDriver) heldTooLongReason(promoted MergeQueuePromotion) string {
	asked := *promoted.ForgeHeldSince
	reason := fmt.Sprintf("the forge held its merge for %s after the harness asked for it at %s, longer than the %s a merge may be held (triage.stuck_merge_age)",
		waitedFor(d.now().Sub(asked)), asked.Local().Format("2006-01-02 15:04 MST"), waitedFor(d.stuckAge()))
	if promoted.NotMergeable {
		// No merge was asked for: GitHub would not merge the pull request yet
		// (mergeReadiness), and the wait counts from when it was opened, or from
		// the last request for a check GitHub had not started.
		reason = fmt.Sprintf("GitHub would not merge its pull request for %s after the harness opened it, or last asked GitHub to start one of its checks, at %s, longer than the %s a merge may wait (triage.stuck_merge_age), so no merge was asked for",
			waitedFor(d.now().Sub(asked)), asked.Local().Format("2006-01-02 15:04 MST"), waitedFor(d.stuckAge()))
	}
	if joined := promoted.Entry.AdmittedAt; !joined.IsZero() && asked.After(joined) {
		reason += fmt.Sprintf("; before that it was in the queue for %s, from when it joined at %s, waiting its turn and having its candidate checked and reviewed, and that time does not count toward the limit",
			waitedFor(asked.Sub(joined)), joined.Local().Format("2006-01-02 15:04 MST"))
	}
	if promoted.ForgeSays != "" {
		reason += "; the last time it was asked, " + promoted.ForgeSays
	}
	return reason
}

// Pass works one queue as far as it can go now, records what it ended on, and
// reports it. It never returns an error: what stopped it is the pass's account.
func (d MergeQueueDriver) Pass(ctx context.Context, key runstate.MergeQueueKey) runstate.MergeQueuePass {
	progress := &queueProgress{}
	pass := d.pass(withQueueProgress(ctx, progress), key)
	pass.At = d.now()
	// When the pass got the queue moving: the first check stage or review it
	// started, or, for a pass that did neither, its end where it landed or
	// handed back an entry or found nothing to move.
	if moved, ok := progress.moved(); ok {
		pass.Moved = &moved
	} else if pass.Outcome == runstate.MergeQueuePassLanded || pass.Outcome == runstate.MergeQueuePassHandedBack || pass.Outcome == runstate.MergeQueuePassIdle {
		moved := pass.At
		pass.Moved = &moved
	}
	pass.ForRestart = pass.Outcome == runstate.MergeQueuePassWaiting && queueCheckStagesOf(ctx).restarting()
	pass.Order = progress.order()
	if err := d.Queues.RecordPass(context.WithoutCancel(ctx), key, pass); err != nil && pass.Outcome != runstate.MergeQueuePassStopped {
		pass.Says = fmt.Sprintf("%s; and what the pass found could not be recorded: %v", pass.Says, err)
	}
	return pass
}

// MergeQueueLoginAnswers remembers, for each queue, how many of its passes in
// a row ended on the GitHub command line tool answering that it is not logged
// in.
//
// gh gives that answer for a login nobody has, and also for a request about
// the token that failed on its way to GitHub (publish.notLoggedIn), so one
// such answer alone is asked again on the next pass, about a minute later,
// rather than stopping the queue and asking the operator to log in. Only
// notLoggedInAnswersToStop such answers on passes in a row stop it, the same
// count a run's start reads (resolvePublishingAtStart). A pass that ends any
// other way forgets the answers. A login check that failed without answering
// at all is never counted here: the queue waits for GitHub on it
// (queuePromotion.path).
//
// It is kept in memory only, like MergeQueueMergeTests: a new process asks
// again before it stops. It is safe for concurrent use.
type MergeQueueLoginAnswers struct {
	mu          sync.Mutex
	notLoggedIn map[runstate.MergeQueueKey]int
}

// stopsOn reports whether one more not-logged-in answer, on top of those the
// queue's passes in a row already ended on, reaches notLoggedInAnswersToStop.
// With no memory it reports true, so the first answer stops the pass.
func (l *MergeQueueLoginAnswers) stopsOn(key runstate.MergeQueueKey) bool {
	if l == nil {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.notLoggedIn[key]+1 >= notLoggedInAnswersToStop
}

// remember records how the queue's pass ended: one more not-logged-in answer
// in a row, or any other ending, which forgets them.
func (l *MergeQueueLoginAnswers) remember(key runstate.MergeQueueKey, notLoggedIn bool) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !notLoggedIn {
		delete(l.notLoggedIn, key)
		return
	}
	if l.notLoggedIn == nil {
		l.notLoggedIn = map[runstate.MergeQueueKey]int{}
	}
	l.notLoggedIn[key]++
}

// stopPersonOnly is the act only a person can take that an error a pass
// stopped on establishes by its type, and empty for any other error. A forge
// that refused the harness's token, or a Git remote that refused its key or
// login, is a credential only a person can give; the pass records it so a stop
// that repeats is put to the operator for that reason rather than to a role
// (readmodel's mergequeuesteps.go). Nothing is read off the error's words here.
func stopPersonOnly(err error) ownership.PersonOnlyReason {
	if errors.Is(err, gitworktree.ErrRemoteAuthRefused) && !errors.Is(err, gitworktree.ErrRemoteCredentialNotPresented) {
		return ownership.PersonCredential
	}
	if errors.Is(err, publish.ErrForgeAccessRefused) {
		return ownership.PersonCredential
	}
	// The pass stops on this answer only once it has repeated
	// (MergeQueueLoginAnswers), and logging in is the operator's.
	var notLoggedIn gitHubNotLoggedIn
	if errors.As(err, &notLoggedIn) {
		return ownership.PersonCredential
	}
	return ""
}

// nothingInQueueCanMove is what a pass says that found nothing to do. It is
// never said while an approved change is held (heldSays).
const nothingInQueueCanMove = "nothing in the queue can move now: every entry has landed, been handed back, or waits on its target being made to pass a check"

// heldSays names each approved change the pass's last choice held for another
// that is still in the queue, what it is held for, the files, and until when at
// the latest, and is empty where none is held.
func (d MergeQueueDriver) heldSays(ctx context.Context, key runstate.MergeQueueKey) string {
	progress, _ := ctx.Value(queueProgressKey{}).(*queueProgress)
	if progress == nil {
		return ""
	}
	order := progress.order()
	if order == nil {
		return ""
	}
	var says []string
	for _, held := range order.Held {
		if landing, found, err := d.Queues.Landing(key, held.EntryID); err == nil && found && !landing.Waiting() {
			continue
		}
		says = append(says, held.ChangeSays())
	}
	return strings.Join(says, "; ")
}

func (d MergeQueueDriver) pass(ctx context.Context, key runstate.MergeQueueKey) runstate.MergeQueuePass {
	landed, handedBack := 0, 0
	var untidied []string
	// retried is each candidate checkout the worker tried again within this
	// pass, so a pass that went on to land says what the busy machine cost it,
	// and each candidate whose cut-off checks it took up again or built anew
	// instead, and why (resumedSays).
	var retried []string
	// unrecorded is a landing whose work item the last Promote could not record
	// in time. It holds no entry up, and a pass that would otherwise end with
	// nothing to do ends waiting on it instead, so it goes round again soon.
	unrecorded := ""
	// gitHubWait is the queue's wait for GitHub where a step of this pass could
	// not reach it (mergequeuegithubwait.go); the pass ends waiting with it.
	var gitHubWait *runstate.MergeQueueGitHubWait
	// notLoggedIn is the pass ending on the GitHub command line tool answering
	// that it is not logged in, which the next pass is told (Logins).
	notLoggedIn := false
	// moved is each candidate sent to GitHub that this pass withdrew because
	// main moved off its base, or had to leave (mergequeuemovedmain.go).
	var moved []string
	sayMoved := func(said []string) {
		for _, one := range said {
			if !slices.Contains(moved, one) {
				moved = append(moved, one)
			}
		}
	}
	done := func(outcome runstate.MergeQueuePassOutcome, entry runstate.MergeQueueEntry, says string) runstate.MergeQueuePass {
		d.Logins.remember(key, notLoggedIn)
		if outcome == runstate.MergeQueuePassStopped && ctx.Err() != nil {
			outcome, says = runstate.MergeQueuePassWaiting, cutShortSays(ctx, says)
		}
		held := d.heldSays(ctx, key)
		if held != "" && unrecorded == "" && outcome == runstate.MergeQueuePassIdle {
			// Something can move, once the change that holds the files has landed
			// or its time is up.
			says, held = held, ""
			if landed == 0 && handedBack == 0 {
				outcome = runstate.MergeQueuePassWaiting
			}
		}
		if unrecorded != "" {
			if outcome == runstate.MergeQueuePassIdle {
				outcome, says = runstate.MergeQueuePassWaiting, unrecorded
			} else {
				says = fmt.Sprintf("%s; %s", says, unrecorded)
			}
		}
		if outcome == runstate.MergeQueuePassIdle {
			switch {
			case handedBack > 0:
				outcome = runstate.MergeQueuePassHandedBack
			case landed > 0:
				outcome = runstate.MergeQueuePassLanded
			}
		}
		if landed > 0 || handedBack > 0 {
			says = fmt.Sprintf("%s (this pass landed %d and handed back %d)", says, landed, handedBack)
		}
		if len(untidied) > 0 {
			says = fmt.Sprintf("%s; %s", says, strings.Join(untidied, "; "))
		}
		if len(retried) > 0 {
			says = fmt.Sprintf("%s; %s", says, strings.Join(retried, "; "))
		}
		if len(moved) > 0 {
			says = fmt.Sprintf("%s; %s", says, strings.Join(moved, "; "))
		}
		if held != "" {
			says = fmt.Sprintf("%s; %s", says, held)
		}
		pass := runstate.MergeQueuePass{Outcome: outcome, EntryID: entry.EntryID, WorkItemID: entry.WorkItemID, Says: says}
		if outcome == runstate.MergeQueuePassWaiting {
			pass.GitHubWait = gitHubWait
		}
		return pass
	}
	// stoppedOn is a pass stopped on an entry, saying why, where cause is the
	// error behind it and nil where there is none.
	stoppedOn := func(entry runstate.MergeQueueEntry, says string, cause error) runstate.MergeQueuePass {
		pass := done(runstate.MergeQueuePassStopped, entry, says)
		if pass.Outcome == runstate.MergeQueuePassStopped {
			pass.PersonOnly = stopPersonOnly(cause)
		}
		return pass
	}
	stopped := func(entry runstate.MergeQueueEntry, err error) runstate.MergeQueuePass {
		if errors.Is(err, ErrMergeQueueWorkerBusy) {
			return done(runstate.MergeQueuePassWaiting, entry, "another process is working this queue")
		}
		var refused gitHubNotLoggedIn
		if errors.As(err, &refused) {
			notLoggedIn = true
			if !d.Logins.stopsOn(key) {
				return done(runstate.MergeQueuePassWaiting, entry, notLoggedInOnce(refused))
			}
		}
		return stoppedOn(entry, err.Error(), err)
	}
	// An entry whose handback is recorded has already left the line, so a
	// handback that could not be given to its run holds up nothing behind it:
	// the pass passes over that entry, says why, and the next pass tries the
	// handback again.
	passedOver := map[string]bool{}
	passOver := func(err error) bool {
		var undelivered MergeQueueHandbackUndelivered
		if !errors.As(err, &undelivered) || undelivered.Entry.EntryID == "" || passedOver[undelivered.Entry.EntryID] {
			return false
		}
		passedOver[undelivered.Entry.EntryID] = true
		untidied = append(untidied, fmt.Sprintf("entry %d has left the queue, but %v; it is tried again on the next pass, and the entries behind it went on",
			undelivered.Entry.Order, undelivered.Err))
		return true
	}
	tests := d.MergeTests
	if tests == nil {
		tests = &MergeQueueMergeTests{}
	}
	// conflicts takes what a look for conflicts did into the pass's account.
	conflicts := func(found mergeQueueConflictsFound) {
		handedBack += found.handedBack
		landed += found.landed
		for _, problem := range found.problems {
			if says := problem.Error(); !passOver(problem) && !slices.Contains(untidied, says) {
				untidied = append(untidied, says)
			}
		}
	}
	// watched is what was found while the worker verified a candidate. The
	// worker waits for its last look before it returns, so it is read unlocked.
	var watched mergeQueueConflictsFound
	var watchedMoved []string
	d.Worker.TargetMoved = func(ctx context.Context, lease *runstate.Lease, working string) {
		watched.add(d.Promoter.handBackConflictsUnder(ctx, lease, key, working, tests))
		// Seeing the target move while an entry is verified is when candidates
		// sent to GitHub that it moved off are withdrawn, as on every pass.
		said, err := d.Promoter.withdrawMovedUnder(ctx, lease, key, working)
		watchedMoved = append(watchedMoved, said...)
		if err != nil {
			watchedMoved = append(watchedMoved, "looking for candidates on GitHub that main moved off failed: "+err.Error())
		}
	}
	repeated := ""
	// looked is the entries this pass has looked at for a change that reached
	// the target outside the queue, each asked about once a pass.
	looked := map[string]bool{}
	for step := 0; step < maxMergeQueuePassSteps; step++ {
		if ctx.Err() != nil {
			return done(runstate.MergeQueuePassWaiting, runstate.MergeQueueEntry{}, "the session working the queue stopped; the next pass carries on from the records")
		}
		recovered, err := d.Promoter.recover(ctx, key, passedOver)
		if passOver(err) {
			continue
		}
		if err != nil {
			return stopped(recovered.Entry, err)
		}
		if wait := recovered.Withdrawal.GitHubWait; wait != nil {
			// Withdrawing a defective candidate's merge could not reach GitHub:
			// the pass waits, and the next takes the withdrawal up.
			gitHubWait = wait
			return done(runstate.MergeQueuePassWaiting, recovered.Entry, recovered.Withdrawal.Waiting)
		}
		if recovered.Handback != nil {
			if recovered.Handback.Continuation == runstate.MergeQueueLandedOutside {
				landed++
			} else {
				handedBack++
			}
			continue
		}
		// An entry whose change already reached the target, or whose pull request
		// was closed, outside the queue leaves it before anything is built for it
		// (mergequeueoutside.go).
		outside, err := d.Promoter.settleOutside(ctx, key, looked)
		if passOver(err) {
			continue
		}
		if err != nil {
			return stopped(outside.Entry, err)
		}
		if outside.Handback != nil {
			if outside.Handback.Continuation == runstate.MergeQueueLandedOutside {
				landed++
			} else {
				handedBack++
			}
			continue
		}
		// A candidate sent to GitHub that main moved off is withdrawn and built
		// again before anything is landed (mergequeuemovedmain.go).
		said, err := d.Promoter.withdrawMovedCandidates(ctx, key)
		sayMoved(said)
		if err != nil {
			return stopped(runstate.MergeQueueEntry{}, err)
		}
		found, err := d.Promoter.handBackConflicts(ctx, key, tests)
		if err != nil {
			return stopped(runstate.MergeQueueEntry{}, err)
		}
		conflicts(found)
		promoted, err := d.Promoter.Promote(ctx, key)
		unrecorded = promoted.Unrecorded
		if passOver(err) {
			continue
		}
		if err != nil {
			return stopped(promoted.Entry, err)
		}
		// The promoter steps past an entry waiting on its target, so finding
		// nothing to land still leaves the worker to look: the target may have
		// moved under that entry, which is when it is built again.
		underWay := promoted.Attempt.Number != 0 && promoted.Attempt.SetAside == nil
		switch {
		case promoted.GitHubWait != nil:
			// A step could not reach GitHub, or the next try is not due yet: the
			// entry keeps its place and the pass waits (mergequeuegithubwait.go).
			gitHubWait = promoted.GitHubWait
			return done(runstate.MergeQueuePassWaiting, promoted.Entry, promoted.Waiting)
		case promoted.Landed && promoted.Completed:
			landed++
			if promoted.Untidied != "" {
				untidied = append(untidied, promoted.Untidied)
			}
			continue
		case promoted.Landed:
			continue
		case promoted.HandedBack != nil:
			// The remote refused this entry's candidate: the entry is handed back
			// to its run, and the entries behind it go on.
			handedBack++
			continue
		case promoted.Drift:
			continue
		case promoted.Dropped || promoted.Unjudged != "" || promoted.ChecksFailed != "" || promoted.RequiredFailed != "" || d.heldTooLong(promoted):
			// A merge the forge dropped, one it can never make because a check
			// on the candidate ended without judging the change again after
			// being run again (mergequeuecheckrerun.go), one whose checks failed
			// (and, where only tests the change does not touch failed, failed
			// again on GitHub's second run; forgererun.go), one whose required
			// check GitHub reports failed (mergequeueforgewait.go), or one it has held
			// queued past the limit on a queued merge's wait, is withdrawn and
			// the entry released, so it stops standing at the head of the queue;
			// the next step hands the change back to its run, kept.
			var why string
			switch {
			case promoted.Dropped:
				why = "the forge stopped holding its merge without making it: " + promoted.Unresolved
			case promoted.Unjudged != "":
				why = promoted.Unjudged
			case promoted.ChecksFailed != "":
				// A failed check is withdrawn at once: waiting out the limit on a
				// merge whose checks failed only holds every entry behind it.
				why = promoted.ChecksFailed
			case promoted.RequiredFailed != "":
				why = promoted.RequiredFailed
			case promoted.NeverStarted != "":
				// GitHub was asked for its check once more and has still not
				// started it, and the limit has passed again since: the merge is
				// handed back as a failure outside the change
				// (mergequeuecheckstart.go).
				why = fmt.Sprintf("%s%s %s later, past the %s a merge may wait (triage.stuck_merge_age); no repair attempt is charged for it, and the change is not at fault",
					outsideFailureLead, promoted.NeverStarted, waitedFor(d.now().Sub(*promoted.ForgeHeldSince)), waitedFor(d.stuckAge()))
			default:
				why = d.heldTooLongReason(promoted)
			}
			// Only a candidate one of whose checks failed may be the change's own
			// failure, whatever its merge is withdrawn for, so only that release is
			// the development manager's to decide on; every other one says nothing
			// about the change, and its run resumes from its kept commit by itself
			// (resumesFromKeptCommit).
			withdraw := d.Promoter.Withdraw
			if promoted.ChecksFailed != "" || promoted.RequiredFailed != "" || promoted.CheckFailed {
				withdraw = d.Promoter.WithdrawFailedChecks
			}
			withdrawn, err := withdraw(ctx, key, promoted.Entry.EntryID, why)
			switch {
			case passOver(err):
				continue
			case err != nil:
				return stopped(promoted.Entry, err)
			case withdrawn.Withdrawn || withdrawn.Landed:
				continue
			case withdrawn.GitHubWait != nil:
				gitHubWait = withdrawn.GitHubWait
				return done(runstate.MergeQueuePassWaiting, promoted.Entry, withdrawn.Waiting)
			}
			return stoppedOn(promoted.Entry, nonEmpty(withdrawn.Unresolved, withdrawn.Refusal, withdrawn.Waiting, "the merge could not be withdrawn"), withdrawn.UnresolvedBy)
		case promoted.Waiting != "":
			return done(runstate.MergeQueuePassWaiting, promoted.Entry, promoted.Waiting)
		case promoted.Unresolved != "":
			return stoppedOn(promoted.Entry, promoted.Unresolved, promoted.UnresolvedBy)
		case underWay && promoted.Refusal != "":
			return done(runstate.MergeQueuePassStopped, promoted.Entry, promoted.Refusal)
		case promoted.Uncovered:
			// The candidate's checks do not cover what its run left to them, and
			// verifying it again changes nothing, so the pass stops and records
			// why rather than going round (mergequeuewhole.go).
			return done(runstate.MergeQueuePassStopped, promoted.Entry, promoted.Refusal)
		}
		verified, err := d.Worker.Work(ctx, key)
		conflicts(watched)
		watched = mergeQueueConflictsFound{}
		sayMoved(watchedMoved)
		watchedMoved = nil
		retried = append(retried, verified.CheckoutRetries...)
		retried = append(retried, verified.Resumed...)
		if verified.Ahead != nil {
			retried = append(retried, verified.Ahead.CheckoutRetries...)
		}
		if err != nil {
			return stopped(verified.Entry, err)
		}
		switch {
		case verified.Conflict != nil:
			conflicted := verified.ConflictEntry.EntryID
			if conflicted == "" {
				conflicted = verified.Entry.EntryID
			}
			if _, err := d.Promoter.HandBackConflict(ctx, key, conflicted, *verified.Conflict); err != nil && !passOver(err) {
				return stopped(verified.Entry, err)
			}
			handedBack++
		case verified.UnreadableReview != "":
			// The reviewer kept answering with no verdict that could be read: the
			// entry is handed back with that reason and the entries behind it go on.
			if _, err := d.Promoter.HandBackUnreadableReview(ctx, key, verified.Entry.EntryID, verified.UnreadableReview); err != nil && !passOver(err) {
				return stopped(verified.Entry, err)
			}
			handedBack++
		case verified.Waiting != "":
			// The push of a candidate for GitHub's checks that could not reach
			// GitHub ends the pass waiting until its next try is due.
			gitHubWait = verified.GitHubWait
			return done(runstate.MergeQueuePassWaiting, verified.Entry, verified.Waiting)
		case verified.Entry.EntryID == "" && promoted.Entry.EntryID == "":
			return done(runstate.MergeQueuePassIdle, runstate.MergeQueueEntry{}, nothingInQueueCanMove)
		case verified.Entry.EntryID == "":
			return done(runstate.MergeQueuePassStopped, promoted.Entry, nonEmpty(promoted.Refusal, "the first unfinished entry is not one the worker can verify"))
		case verified.Verified:
			repeated = ""
		case verified.Refusal != "":
			// A candidate that did not pass is read by Recover on the next step.
			// The same refusal twice in a row is one Recover found nothing to do
			// about, so the pass stops on it rather than going round.
			signature := verified.Entry.EntryID + "\x00" + verified.Refusal
			if signature == repeated {
				return done(runstate.MergeQueuePassStopped, verified.Entry, verified.Refusal)
			}
			repeated = signature
		}
	}
	return done(runstate.MergeQueuePassWaiting, runstate.MergeQueueEntry{}, fmt.Sprintf("the pass took its %d steps; the next pass carries on", maxMergeQueuePassSteps))
}

// queueProgressKey is the context key a pass's queueProgress travels under.
type queueProgressKey struct{}

// queueProgress is when a pass first got its queue moving: the worker marks it
// as a candidate's check stage or review begins (queueMoving). It is marked
// from the pass's own goroutine and read once the pass has ended, and guarded
// all the same, because a candidate checked ahead runs beside the pass.
type queueProgress struct {
	mu    sync.Mutex
	first time.Time
	// chosen is the last choice the queue's order made in the pass, which the
	// pass records as the order the waiting entries are taken in.
	chosen *MergeQueueChoice
}

// queueChose keeps the order's choice for the pass to record, where the pass
// asked to be told. The latest choice stands for the pass.
func queueChose(ctx context.Context, choice MergeQueueChoice) {
	progress, _ := ctx.Value(queueProgressKey{}).(*queueProgress)
	if progress == nil {
		return
	}
	progress.mu.Lock()
	defer progress.mu.Unlock()
	progress.chosen = &choice
}

// order is the last choice made in the pass as the pass records it, and nil
// where the pass made none.
func (p *queueProgress) order() *runstate.MergeQueueOrder {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.chosen == nil {
		return nil
	}
	return p.chosen.Recorded()
}

func withQueueProgress(ctx context.Context, progress *queueProgress) context.Context {
	return context.WithValue(ctx, queueProgressKey{}, progress)
}

// queueMoving marks the queue moving at now, where the pass asked to be told.
func queueMoving(ctx context.Context, now time.Time) {
	progress, _ := ctx.Value(queueProgressKey{}).(*queueProgress)
	if progress == nil {
		return
	}
	progress.mu.Lock()
	defer progress.mu.Unlock()
	if progress.first.IsZero() {
		progress.first = now
	}
}

func (p *queueProgress) moved() (time.Time, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.first, !p.first.IsZero()
}

// notLoggedInOnce is what a pass says that ended on the GitHub command line
// tool answering, for the first time in a row, that it is not logged in. It
// asks nobody to do anything: the answer may be a request that failed on its
// way, and the next pass asks again.
func notLoggedInOnce(refused gitHubNotLoggedIn) string {
	said := ""
	if refused.said != "" {
		said = fmt.Sprintf(" (`gh auth status` said: %s)", refused.said)
	}
	return fmt.Sprintf("the GitHub command line tool answered that it is not logged in%s; gh says the same when a request to GitHub fails on its way, so the queue asks again on its next pass and stops only if the answer is the same", said)
}

// cutShortSays is what a pass says that its own session stopped part-way
// through a step, in place of the stop that step would otherwise have ended
// on. Stopping a pass cancels whatever it was doing — a check, a review, a git
// command reading where the target stands — and each of those then fails, but
// the failure is the session's stopping and nothing about the queue: every
// step leaves its records where the next pass takes them up (a check cut off
// keeps the checks that had passed, keptQueueChecks), so the pass is recorded
// as waiting on that next pass rather than as stopped on something somebody
// has to look at. A stop the step had genuinely found is found again by the
// next pass, which reads the same records.
func cutShortSays(ctx context.Context, found string) string {
	who := "the session working the queue stopped"
	if queueCheckStagesOf(ctx).restarting() {
		who = "the watch session working the queue restarted onto a new build"
	}
	return fmt.Sprintf("%s part-way through this pass, so what the step it cut short met (%s) says nothing about the queue; the next pass carries on from the records", who, found)
}

// ScheduleMergeQueues is the merge queues a watching session works beside its
// pulls, and the look at the changes held out of them, which also takes up the
// runs stopped because GitHub would not accept the harness's identity. It is
// satisfied by MergeQueueDriver. A pull wired without one works no
// queue: what is admitted waits until a session that has one is running.
type ScheduleMergeQueues interface {
	Pending() ([]runstate.MergeQueueKey, error)
	Pass(ctx context.Context, key runstate.MergeQueueKey) runstate.MergeQueuePass
	TakeHeld(ctx context.Context) MergeQueueHeldPass
}

// mergeQueueHeldEvery is how often a session looks again at the changes the
// queue held, and, in the same look, at the runs stopped because GitHub would
// not accept the harness's identity. Each look asks the forge about every
// target holding one, so it is paced in minutes rather than at every pull; the
// first look is at the session's first pull.
const mergeQueueHeldEvery = 5 * time.Minute

// maxMergeQueuePassesInFlight bounds how many queues a session works at once.
// Each queue has one pass at a time; this bounds the queues.
const maxMergeQueuePassesInFlight = 8

// mergeQueueAgainEvery is how long a queue pass that ended waiting waits before
// it goes round again on its own. A pass waiting on a merge the forge holds
// learns of that merge only by asking, and a pull can take most of an hour when
// the tracker is slow, so the queue does not wait for the next pull to ask
// again: it asks every minute, which keeps the wait from a merge to the next
// candidate's checks to a few minutes. Each turn asks the forge about one pull
// request per queue, well inside the forge's limits.
const mergeQueueAgainEvery = time.Minute

// mergeQueuePasses is the queue passes a session has in flight, each in a
// goroutine of its own, collected at the top of every pull and waited out when
// the session ends, like its recurring firings. A pass that ends waiting goes
// round again in the same goroutine (work), so a queue waiting on the forge or
// on another process is worked at its own pace rather than the pull's.
type mergeQueuePasses struct {
	// again is how long a pass that ended waiting waits before it goes round
	// again; zero is mergeQueueAgainEvery. settled is closed once the session
	// stops letting passes go round: when it begins draining for a restart, and
	// when it ends.
	again       time.Duration
	settled     chan struct{}
	settledOnce sync.Once
	inFlight    map[runstate.MergeQueueKey]bool
	// held is a look at the held changes in flight, and heldAt when the last
	// one began.
	held   bool
	heldAt time.Time
	done   chan mergeQueuePassDone
	ctx    context.Context
	cancel context.CancelFunc
	// stops stops one queue's pass, so a restart onto a new build can stop the
	// passes not in their checks while it waits for those that are, and checks
	// is the check stages the passes have going (queueCheckStages).
	stops  map[runstate.MergeQueueKey]context.CancelFunc
	checks *queueCheckStages
}

type mergeQueuePassDone struct {
	key  runstate.MergeQueueKey
	pass runstate.MergeQueuePass
	// held is set, and key and pass empty, on a look at the held changes.
	held *MergeQueueHeldPass
}

func newMergeQueuePasses(ctx context.Context) *mergeQueuePasses {
	checks := &queueCheckStages{}
	passCtx, cancel := context.WithCancel(withQueueCheckStages(ctx, checks))
	return &mergeQueuePasses{
		settled:  make(chan struct{}),
		inFlight: map[runstate.MergeQueueKey]bool{},
		done:     make(chan mergeQueuePassDone, maxMergeQueuePassesInFlight+1),
		ctx:      passCtx, cancel: cancel,
		stops:  map[runstate.MergeQueueKey]context.CancelFunc{},
		checks: checks,
	}
}

func (m *mergeQueuePasses) idle() bool { return len(m.inFlight) == 0 && !m.held }

// settle stops every pass going round again: each ends at its next turn with
// what it last found. It is safe to call more than once.
func (m *mergeQueuePasses) settle() {
	m.settledOnce.Do(func() { close(m.settled) })
}

// work passes one queue, and goes round again while the pass ends waiting —
// on a merge the forge holds, on another process working the queue, on the
// operator's pause or a provider — until a pass ends on anything else, the
// session settles, or the pass's context ends. Every pass records itself
// (MergeQueueDriver.Pass); the last is what the session collects.
//
// Going round again starts a pass, so moving is read first each time: while the
// state is being moved to the new home, or whether it is cannot be read, it ends
// with the waiting pass it has (moving.go). The passes are not settled for that,
// so the first pull after the move starts the queue again and it goes round as
// before.
func (m *mergeQueuePasses) work(ctx context.Context, queues ScheduleMergeQueues, key runstate.MergeQueueKey, moving MovingRecords) runstate.MergeQueuePass {
	again := m.again
	if again <= 0 {
		again = mergeQueueAgainEvery
	}
	for {
		pass := queues.Pass(ctx, key)
		if pass.Outcome != runstate.MergeQueuePassWaiting {
			return pass
		}
		timer := time.NewTimer(nextPassIn(pass, again))
		select {
		case <-timer.C:
		case <-m.settled:
			timer.Stop()
			return pass
		case <-ctx.Done():
			timer.Stop()
			return pass
		}
		if _, underway, err := movingUnderway(moving); err != nil || underway {
			return pass
		}
	}
}

// nextPassIn is how long a pass that ended waiting waits before the next: until
// the next try of a wait for GitHub, on that wait's paced intervals
// (mergequeuegithubwait.go), and otherwise again. It is never less than a
// second, so a clock read differently by the pass cannot make the loop spin, and
// never more than the longest paced interval.
func nextPassIn(pass runstate.MergeQueuePass, again time.Duration) time.Duration {
	if pass.GitHubWait == nil {
		return again
	}
	return min(max(time.Until(pass.GitHubWait.Wait.NextTryAt), time.Second), recovery.MaxInterval)
}

// stopForRestart is a session past its drain bound closing its queue passes to
// new work: none starts a new check stage or review from here, and none goes
// round again (settle). A pass whose candidate's checks are running is left to
// finish them, each check to its own limit, and it returns those check stages,
// which the restart waits for; a move never cuts a queue check off. Every
// other pass is left to end the step it is in, which takes seconds and ends it
// waiting, rather than being cut off part-way: the restart gives each
// queueStepGrace for that (endQueuePasses).
func (m *mergeQueuePasses) stopForRestart(now time.Time) []runstate.WatchCheckWait {
	m.settle()
	return m.checkWaits(now)
}

// queueStepGrace is how long a restart past its drain bound gives the merge
// queue passes still in flight to end on their own before it stops them. By
// then none can start a check stage or a review, and none goes round again,
// so a pass in flight is in a step that takes seconds — reading where the
// target stands, building or restoring a candidate, asking the forge about a
// merge — and stopping it part-way would cut that step off for nothing. A pass
// still going at the end of it is stopped, and records that it was stopped
// rather than a stop of the queue's own (cutShortSays).
const queueStepGrace = 30 * time.Second

// accepting reports whether a pass may start: not once the session has begun
// stopping its passes for a restart.
func (m *mergeQueuePasses) accepting() bool { return m.checks.accepting() }

// checkWaits is the check stages of the passes in flight the restart waits
// for, in the order of their queues, past the drain bound. Reading it closes
// the passes to new check stages and reviews, since only a session past its
// bound asks. Each stage is waited for to its own end, each check to its own
// limit, and no new one has started since the move fell due, so the wait ends.
func (m *mergeQueuePasses) checkWaits(now time.Time) []runstate.WatchCheckWait {
	m.checks.close()
	var waits []runstate.WatchCheckWait
	for key, wait := range m.checks.waiting(now) {
		if m.inFlight[key] {
			waits = append(waits, wait)
		}
	}
	slices.SortFunc(waits, func(a, b runstate.WatchCheckWait) int { return strings.Compare(a.Queue, b.Queue) })
	return waits
}

// release lets go of an ended pass's own context.
func (m *mergeQueuePasses) release(key runstate.MergeQueueKey) {
	if stop, ok := m.stops[key]; ok {
		stop()
		delete(m.stops, key)
	}
}

// startQueuePasses launches a pass of every queue with work in it and no pass
// in flight, and a look at the held changes where one is due. moving is read
// again before any of those passes goes round again.
//
// It reports whether it declined to start a pass a queue with work in it would
// otherwise have had, because the session is stopping its passes for a
// restart: that is work the move held back.
func (s Scheduler) startQueuePasses(schedule *Schedule, queues ScheduleMergeQueues, passes *mergeQueuePasses, moving MovingRecords) (declined bool) {
	// A session stopping its passes for a restart starts none: the session that
	// comes back works the queues from their records.
	if !passes.accepting() {
		pending, err := queues.Pending()
		if err != nil {
			return false
		}
		for _, key := range pending {
			if !passes.inFlight[key] {
				return true
			}
		}
		return false
	}
	if now := s.now(); !passes.held && (passes.heldAt.IsZero() || now.Sub(passes.heldAt) >= mergeQueueHeldEvery) {
		passes.held, passes.heldAt = true, now
		heldCtx, stop := context.WithCancel(passes.ctx)
		passes.stops[runstate.MergeQueueKey{}] = stop
		go func() {
			held := queues.TakeHeld(heldCtx)
			passes.done <- mergeQueuePassDone{held: &held}
		}()
	}
	pending, err := queues.Pending()
	if err != nil {
		schedule.QueueProblem = fmt.Sprintf("the merge queues could not be read, so nothing queued moves until they can: %v", err)
		return false
	}
	for _, key := range pending {
		if passes.inFlight[key] || len(passes.inFlight) >= maxMergeQueuePassesInFlight {
			continue
		}
		passes.inFlight[key] = true
		passCtx, stop := context.WithCancel(passes.ctx)
		passes.stops[key] = stop
		go func(key runstate.MergeQueueKey) {
			passes.done <- mergeQueuePassDone{key: key, pass: passes.work(passCtx, queues, key, moving)}
		}(key)
	}
	return false
}

// collectQueuePasses takes every pass that has ended into the schedule, and
// with block waits for every one still in flight.
func (s Scheduler) collectQueuePasses(schedule *Schedule, passes *mergeQueuePasses, block bool) {
	for !passes.idle() {
		var done mergeQueuePassDone
		if block {
			done = <-passes.done
		} else {
			select {
			case done = <-passes.done:
			default:
				return
			}
		}
		takeQueuePass(schedule, passes, done)
	}
}

// takeQueuePass takes one ended pass, or look at the held changes, into the
// schedule.
func takeQueuePass(schedule *Schedule, passes *mergeQueuePasses, done mergeQueuePassDone) {
	if done.held != nil {
		passes.held = false
		passes.release(runstate.MergeQueueKey{})
		if done.held.Held > 0 {
			schedule.QueueHeld = done.held
		}
		return
	}
	delete(passes.inFlight, done.key)
	passes.release(done.key)
	schedule.QueuePasses = append(schedule.QueuePasses, ScheduledQueuePass{Key: done.key, Pass: done.pass})
	switch done.pass.Outcome {
	case runstate.MergeQueuePassStopped:
		schedule.QueueProblem = fmt.Sprintf("the merge queue for %s stopped: %s", done.key.TargetBranch, done.pass.Says)
	default:
		schedule.QueueProblem = ""
	}
}

// endQueuePasses is a restarting session letting its queue passes end: each
// still in flight is given grace to end the step it is in on its own, and any
// still going after that is stopped. Every pass is collected into the schedule
// either way.
func (s Scheduler) endQueuePasses(schedule *Schedule, passes *mergeQueuePasses, grace time.Duration) {
	passes.settle()
	timer := time.NewTimer(grace)
	defer timer.Stop()
	for !passes.idle() {
		select {
		case done := <-passes.done:
			takeQueuePass(schedule, passes, done)
		case <-timer.C:
			passes.cancel()
			s.collectQueuePasses(schedule, passes, true)
			return
		}
	}
}

func (s Scheduler) queueGrace() time.Duration {
	if s.queueStepGrace > 0 {
		return s.queueStepGrace
	}
	return queueStepGrace
}

// ScheduledQueuePass is one merge queue pass a session made.
type ScheduledQueuePass struct {
	Key  runstate.MergeQueueKey  `json:"queue"`
	Pass runstate.MergeQueuePass `json:"pass"`
}
