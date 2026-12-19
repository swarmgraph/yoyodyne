package orchestrator

// What a person or the development manager does about a merge queue entry the
// queue has stopped on (`yoyo queue retry`, `yoyo queue hand-back`, and the
// development manager's "queue" action in her conversation, which is
// ReleaseHead). The promotion keeps a mutation it could not settle by itself as
// it is rather than asking for it again on a guess (mergequeuepromotion.go),
// and a pass then ends on that entry every time; so does an entry whose
// candidate cannot be built, such as one whose approved commit is already on
// the target. These are the supported ways past it: take the entry up again, so
// the next pass intends a fresh attempt on the same verified candidate; hand it
// back to its run with a reason, so the entries behind it go on; set the head
// entry aside, writing nothing to its run's record, for one that cannot be
// handed back; or, for the head entry whose approved commit the target already
// holds, record it as landed outside the queue. The last two are also taken,
// with a commit the target contains named for a landing, for an entry that is
// not the head but that a pass cannot get past (passOver). None moves a target
// or pushes anything itself, and
// each refuses where something the queue asked for could still land the
// change.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// MergeQueueEntryRefusal is a request about one entry that changed nothing,
// and why.
type MergeQueueEntryRefusal struct {
	EntryID string
	Reason  string
}

func (e MergeQueueEntryRefusal) Error() string {
	return fmt.Sprintf("merge queue entry %s was left as it is: %s", e.EntryID, e.Reason)
}

// Retry takes up again an entry whose newest promotion attempt the queue
// stopped on: the attempt is set aside with the reason, and the next pass
// intends a fresh one under everything read again, on the same verified
// candidate where it still stands. It refuses an entry with nothing stopped,
// one whose last request is still waiting to be looked at (the next pass does
// that by itself), and one where something the queue asked for could still
// land the change.
func (p MergeQueuePromoter) Retry(ctx context.Context, key runstate.MergeQueueKey, entryID, reason string) (MergeQueuePromotion, error) {
	q, release, err := p.stoppedEntry(ctx, key, entryID, reason)
	if err != nil {
		return MergeQueuePromotion{}, err
	}
	defer release()
	refuse := func(format string, args ...any) (MergeQueuePromotion, error) {
		return q.result(), MergeQueueEntryRefusal{EntryID: entryID, Reason: fmt.Sprintf(format, args...)}
	}
	attempt := q.attempt()
	switch {
	case attempt == nil || attempt.SetAside != nil:
		return refuse("no promotion attempt is under way, so there is nothing to take up again; the next pass begins one by itself")
	case attempt.Landed != nil:
		return refuse("promotion attempt %d landed the change", attempt.Number)
	}
	if record, unsettled := attempt.Unsettled(); unsettled {
		return refuse("the %s of promotion attempt %d has no recorded answer yet, and the next pass looks at whether it was made before asking for it again", record.Mutation, attempt.Number)
	}
	if refusal := q.landing.HeadRewriteRefusal(); refusal != "" {
		return refuse("%s", refusal)
	}
	if err := q.setAside(attempt, "taken up again by hand: "+reason, false); err != nil {
		return q.result(), err
	}
	return q.result(), nil
}

// HandBack ends an entry's turn in the queue with its change kept on its run
// for the development manager, with the reason given, so the entries behind it
// go on. Whatever the queue asked the forge for is withdrawn first, exactly as
// Withdraw does, and the hand-back is refused while that withdrawal is not
// confirmed. An entry whose change the target already carries — merged by hand
// while the queue was stopped on it — leaves the queue as landed instead, and
// its run and item are settled as after any landing (reachedTarget); one whose
// landing cannot be confirmed is handed back saying why.
func (p MergeQueuePromoter) HandBack(ctx context.Context, key runstate.MergeQueueKey, entryID, reason string) (MergeQueuePromotion, error) {
	q, release, err := p.stoppedEntry(ctx, key, entryID, reason)
	if err != nil {
		return MergeQueuePromotion{}, err
	}
	defer release()
	refuse := func(format string, args ...any) (MergeQueuePromotion, error) {
		return q.result(), MergeQueueEntryRefusal{EntryID: entryID, Reason: fmt.Sprintf(format, args...)}
	}
	if q.landing.Handback != nil {
		return refuse("it already left the queue (%s): %s", q.landing.Handback.Continuation, q.landing.Handback.Reason)
	}
	return p.handBackStopped(ctx, q, refuse, "handed back by hand: "+reason)
}

// MergeQueueRelease is the development manager releasing the entry at the head
// of a queue, so the entries behind it go on whatever stopped it.
type MergeQueueRelease struct {
	// EntryID is the entry released, and has to be the one at the head.
	EntryID string
	// WorkItemID is the item the entry has to be for, where the caller names
	// one: a release written against one item and naming another's entry is
	// refused rather than recorded on the wrong item.
	WorkItemID string
	// Landed records the entry as landed outside the queue rather than handing
	// it back, and is refused unless the target already holds its approved
	// commit.
	Landed bool
	// SetAside sets the entry aside rather than handing it back, and writes
	// nothing to its run's record (setAsideStopped). It is refused beside
	// Landed.
	SetAside bool
	// LandedAt is a full commit id the target contains, named as already
	// carrying the entry's change, and records the entry as landed there. It
	// implies Landed, is refused beside SetAside, and is refused where the
	// target does not contain it.
	LandedAt string
	// Reason is why, and By who released it, in words a person reads on the
	// queue entry and the work item.
	Reason string
	By     string
}

// ReleaseHead ends the turn of the entry at the head of the queue, for the
// development manager, whatever stopped it there: a push the remote refused, a
// push cut off before it was answered, an approved commit already on the
// target, or a candidate that could not be built. Three things can become of
// it. Set aside, it leaves the queue with nothing written to its run's record,
// and its run is put on her list of stopped runs (setAsideStopped); that is
// the answer for an entry that cannot be handed back, whatever the cause.
// Handed back, it leaves the queue exactly as HandBack leaves it: with its
// change kept on its run and the item blocked with the reason, or, where the
// target shows the change already landed (reachedTarget), as landed. Recorded as
// landed, which is only for an approved commit the target already holds, it
// leaves the queue as landed outside it (runstate.MergeQueueLandedOutside): the
// run records the integration, and the item says who released it and why and is
// settled as its run's claim says, so an item already closed stays closed and
// no repair is offered.
//
// Only the head is handed back, or recorded as landed at its approved commit,
// because that is the entry that holds every other one back; an entry behind
// it is not stopped, only waiting. Setting an entry aside, or recording it as
// landed at a commit she names (LandedAt), is also taken for an entry whose
// record shows a landing or a hand-back not yet finished, or that another
// entry's landing names as landed with it, wherever it stands, because the
// entry a pass cannot get past is not always the head (passOver). Whatever the queue asked the forge for is withdrawn first, as a
// hand-back's is, and the release is refused while that is not confirmed, so
// nothing released can still be landed by a request the queue made. The next
// pass of the queue goes on to the entry behind it.
func (p MergeQueuePromoter) ReleaseHead(ctx context.Context, key runstate.MergeQueueKey, release MergeQueueRelease) (MergeQueuePromotion, error) {
	if strings.TrimSpace(release.By) == "" {
		return MergeQueuePromotion{}, errors.New("releasing the head of a merge queue says who released it")
	}
	landedAt := strings.TrimSpace(release.LandedAt)
	if (release.Landed || landedAt != "") && release.SetAside {
		return MergeQueuePromotion{}, errors.New("an entry is either recorded as landed or set aside, not both")
	}
	if landedAt != "" && !fullCommitID.MatchString(landedAt) {
		return MergeQueuePromotion{}, fmt.Errorf("%q is not a full commit id; name the commit the entry landed in by its whole id, as git rev-parse prints it", landedAt)
	}
	why := fmt.Sprintf("released from the head of the queue by %s: %s", strings.TrimSpace(release.By), strings.TrimSpace(release.Reason))
	q, unlock, err := p.lockedEntry(ctx, key, release.EntryID, release.Reason)
	if err != nil {
		return MergeQueuePromotion{}, err
	}
	defer unlock()
	refuse := func(format string, args ...any) (MergeQueuePromotion, error) {
		return q.result(), MergeQueueEntryRefusal{EntryID: release.EntryID, Reason: fmt.Sprintf(format, args...)}
	}
	if want := strings.TrimSpace(release.WorkItemID); want != "" && want != q.entry.WorkItemID {
		return refuse("it is the entry of %s, not of %s, the item the release named; nothing was recorded", MergeQueueEntryItem(q.entry), want)
	}
	// Setting an entry aside, or recording it as landed at a named commit, is
	// taken for whichever entry the queue cannot move past, and that is not
	// always the head its order names (passOver).
	if release.SetAside || landedAt != "" {
		return p.passOver(ctx, q, refuse, strings.TrimSpace(release.By), strings.TrimSpace(release.Reason), landedAt, why)
	}
	if q.landing.Completion != nil {
		return refuse("its change has landed")
	}
	if refused, err := p.notHead(ctx, q); refused != "" || err != nil {
		if err != nil {
			return q.result(), err
		}
		return refuse("%s", refused)
	}
	if q.landing.Handback != nil {
		return refuse("it already left the queue (%s): %s", q.landing.Handback.Continuation, q.landing.Handback.Reason)
	}
	if !release.Landed {
		return p.handBackStopped(ctx, q, refuse, why)
	}
	return p.releaseLandedOutside(ctx, q, refuse, why, "")
}

// landedInCandidate reports another entry's recorded landing naming this one
// as landed with it, where this entry's own record may not say so yet
// (mergequeuelandedwith.go).
func (p MergeQueuePromoter) landedInCandidate(q *queuePromotion) (bool, error) {
	entries, err := p.Queue.Entries(q.key)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.EntryID == q.entry.EntryID {
			continue
		}
		landing, found, err := p.Queue.Landing(q.key, entry.EntryID)
		if err != nil {
			return false, err
		}
		if !found || landing.Completion == nil {
			continue
		}
		for _, with := range landing.Completion.With {
			if with.EntryID == q.entry.EntryID {
				return true, nil
			}
		}
	}
	return false, nil
}

// notHead says why an entry is not the one at the head of its queue, and is
// empty where it is.
func (p MergeQueuePromoter) notHead(ctx context.Context, q *queuePromotion) (string, error) {
	head, found, err := p.head(ctx, q.key)
	switch {
	case err != nil:
		return "", err
	case !found:
		return fmt.Sprintf("the queue for %s has no unfinished entry at its head", q.key.TargetBranch), nil
	case head.EntryID != q.entry.EntryID:
		return fmt.Sprintf("it is entry %d, and the head of the queue for %s is entry %d (%s, for %s); only the head holds the queue back, so only the head is released",
			q.entry.Order, q.key.TargetBranch, head.Order, head.EntryID, MergeQueueEntryItem(head)), nil
	}
	return "", nil
}

// passOver sets aside, or records as landed at a named commit the target
// contains, an entry the queue cannot move past, whichever entry that is. The
// head the queue's order names is not always the entry a pass stops on: an
// entry that landed in another entry's candidate, or whose landing is
// recorded and not yet finished, is not the head, yet the pass that cannot
// finish recording it stops there every time, and the fix for that stop may be
// the head, queued behind it. So such an entry is taken wherever it stands,
// and so is one another entry's landing names as landed with it while its own
// record still reads as waiting, because writing that is what can fail.
//
// Any other entry still waiting has to be the head, since one behind the head
// holds nothing back. It leaves the queue as setAsideStopped or releaseLandedOutside
// leave it, which also write its run and its item and keep their refusals
// while something the queue asked the forge for could still land the change.
// An entry whose record already says more than that — a
// landing not yet recorded whole, a landing in another entry's candidate, or a
// hand-back still being given — cannot take a hand-back, so only the
// development manager's record is written on it (runstate.MergeQueuePassedOver):
// the queue then builds, lands, records, and hands back nothing more for it,
// and its run and its item are left as they stand for her. The one refusal for
// a named commit is a target that does not contain it.
func (p MergeQueuePromoter) passOver(ctx context.Context, q *queuePromotion, refuse func(string, ...any) (MergeQueuePromotion, error), by, reason, landedAt, why string) (MergeQueuePromotion, error) {
	target := q.key.TargetBranch
	switch landing := q.landing; {
	case landing.PassedOver != nil:
		return refuse("%s already passed it over: %s", landing.PassedOver.By, landing.PassedOver.Reason)
	case landing.Completion != nil && landing.Completion.Whole():
		return refuse("its landing at %s is already recorded in full, so it holds nothing back", landing.Completion.Landed)
	case landing.Handback != nil && !handbackOwed(*landing.Handback):
		return refuse("it already left the queue (%s): %s", landing.Handback.Continuation, landing.Handback.Reason)
	}
	if landedAt != "" {
		held, err := p.Lander.TargetHolds(ctx, target, landedAt)
		if err != nil {
			return q.result(), fmt.Errorf("read whether %s contains the commit %s named as carrying merge queue entry %d: %w", target, landedAt, q.entry.Order, err)
		}
		if !held {
			return refuse("%s does not contain the commit %s, so the entry cannot be recorded as landed there; nothing was recorded", target, landedAt)
		}
	}
	inCandidate, err := p.landedInCandidate(q)
	if err != nil {
		return q.result(), err
	}
	if q.landing.Waiting() && !inCandidate {
		if refused, err := p.notHead(ctx, q); refused != "" || err != nil {
			if err != nil {
				return q.result(), err
			}
			return refuse("%s", refused)
		}
		if landedAt != "" {
			return p.releaseLandedOutside(ctx, q, refuse, why, landedAt)
		}
		return p.setAsideStopped(ctx, q, refuse, by, reason)
	}
	q.landing.PassedOver = &runstate.MergeQueuePassedOver{
		At: q.now(), By: oneline.Fold(by, 1500), Reason: oneline.Fold(reason, 1500), Landed: landedAt,
	}
	if err := q.save(); err != nil {
		q.landing.PassedOver = nil
		return q.result(), err
	}
	return q.result(), nil
}

// setAsideStopped sets the head entry aside for the development manager. It
// is the release for an entry the queue cannot hand back, most often because
// its run's record refuses what a hand-back writes, so it writes only the
// queue's own record of the entry: the run keeps its approved commit, its
// checks and its approval exactly as they stand, and is put on her list of
// stopped runs with that commit, so she can admit the same change to the queue
// again rather than have it redone. Whatever the queue asked the forge for is
// withdrawn first, as a hand-back's is, and the set-aside is refused while
// that is not confirmed. An entry whose change the target already carries is
// refused too, because recording it as landed is the answer for that.
//
// The entries behind it go on at the queue's next pass. Putting the run on her
// list is tried again on every pass until it is done (handbackOwed), so a
// docket or a tracker that cannot be reached delays that and holds up nothing.
func (p MergeQueuePromoter) setAsideStopped(ctx context.Context, q *queuePromotion, refuse func(string, ...any) (MergeQueuePromotion, error), by, reason string) (MergeQueuePromotion, error) {
	why := fmt.Sprintf("set aside from the head of the queue by %s: %s", by, reason)
	if err := withdrawForDevelopmentManager(ctx, q, why); err != nil {
		return q.result(), err
	}
	if q.landing.Completion != nil {
		return refuse("its change has landed")
	}
	if !q.outcome.Withdrawn {
		return refuse("what the queue asked for is not confirmed withdrawn (%s)",
			nonEmpty(q.outcome.Unresolved, q.outcome.Refusal, q.outcome.Waiting, "no answer was recorded"))
	}
	q.outcome.Refusal, q.outcome.Unresolved, q.outcome.Waiting = "", "", ""
	if refusal := q.landing.HeadRewriteRefusal(); refusal != "" {
		return refuse("%s", refusal)
	}
	target, head := q.key.TargetBranch, q.entry.ApprovedHead
	// A target that cannot be read does not refuse the set-aside: it is the
	// recovery for an entry nothing else gets past, and setting a landed change
	// aside loses nothing, since the run keeps it and her list shows it.
	if held, err := p.Lander.TargetHolds(ctx, target, head); err == nil && held {
		return refuse("%s already carries its approved commit %s, so it has landed; record it as landed instead", target, head)
	}
	at := q.now()
	q.landing.Handback = &runstate.MergeQueueHandback{
		At: at, Continuation: runstate.MergeQueueReleased, Mover: ownership.MoverDevelopmentManager,
		Reason: oneline.Fold(fmt.Sprintf("%s; nothing was written to run %s, which keeps its approved commit %s and its approval, and the entries behind it go on",
			why, q.entry.RunID, head), 1500),
		ApprovedHead: head,
		SetAside:     oneline.Fold(reason, 1500), SetAsideAt: &at, SetAsideBy: oneline.Fold(by, 1500),
	}
	if err := q.save(); err != nil {
		q.landing.Handback = nil
		return q.result(), err
	}
	q.outcome.HandedBack = q.landing.Handback
	// The set-aside stands once it is saved; a list that could not be written
	// now is written by a later pass, so its failure is not this decision's.
	_ = q.handBack(ctx)
	return q.result(), nil
}

// withdrawForDevelopmentManager withdraws whatever the entry's queue asked the
// forge for, on the development manager's decision, so she is who moves next
// once it is withdrawn. withdraw takes who moves next on the target branch and
// not on the commit this change was written from, so it is called in whichever
// of the two shapes this package has; once both are one, this is a plain call.
func withdrawForDevelopmentManager(ctx context.Context, q *queuePromotion, why string) error {
	switch withdraw := any(q.withdraw).(type) {
	case func(context.Context, string, ownership.Mover) error:
		return withdraw(ctx, why, ownership.MoverDevelopmentManager)
	case func(context.Context, string) error:
		return withdraw(ctx, why)
	}
	return errors.New("the merge queue's withdrawal could not be called")
}

// handBackStopped withdraws whatever the entry's queue asked the forge for and
// hands the entry back with the reason, or records it as landed where the
// target already carries its change, which is HandBack's whole work.
func (p MergeQueuePromoter) handBackStopped(ctx context.Context, q *queuePromotion, refuse func(string, ...any) (MergeQueuePromotion, error), why string) (MergeQueuePromotion, error) {
	if err := q.withdraw(ctx, why, ownership.MoverDevelopmentManager); err != nil {
		return q.result(), err
	}
	if q.landing.Completion != nil {
		return refuse("its change has landed")
	}
	if !q.outcome.Withdrawn {
		return refuse("what the queue asked for is not confirmed withdrawn (%s)",
			nonEmpty(q.outcome.Unresolved, q.outcome.Refusal, q.outcome.Waiting, "no answer was recorded"))
	}
	q.outcome.Refusal, q.outcome.Unresolved, q.outcome.Waiting = "", "", ""
	q.outcome.UnresolvedBy = nil
	if refusal := q.landing.HeadRewriteRefusal(); refusal != "" {
		return refuse("%s", refusal)
	}
	// An entry is handed back most often because its change was merged by
	// hand. Where the target shows that it did, the entry leaves the queue as
	// landed and its item is settled, rather than its run being stopped for a
	// development manager decision nothing needs.
	reached := q.reachedTarget(ctx)
	if reached.landed {
		err := q.landedOutside(ctx, reached.carrying, reached.how+"; "+why)
		q.outcome.HandedBack = q.landing.Handback
		return q.result(), err
	}
	if err := q.handBackEntry(ctx, why+"; "+reached.unconfirmed); err != nil {
		return q.result(), err
	}
	return q.result(), nil
}

// reachedTarget is what the target and the run's own pull request show of
// whether an entry's change already landed on the target outside the queue.
type reachedTarget struct {
	// landed is the change confirmed on the target.
	landed bool
	// carrying is the commit found carrying it, or empty for the target as it
	// stands; how says how it got there.
	carrying, how string
	// unconfirmed says in plain words why the change could not be confirmed on
	// the target, where landed is false.
	unconfirmed string
}

// reachedTarget looks for an entry's change on the target: its approved head
// in the target's history, or the run's own pull request reading as merged
// with that approved head as its head and its merge commit in the target's
// history, which is how a squash merge shows. Only the target confirms a
// landing; a pull request that reads as merged with nothing on the target to
// show for it is not one.
//
// The target is brought up to date from the remote first, and a commit counts
// as on it however many commits have landed above it since. Where the local
// copy could not be moved onto the remote's, the remote tip that was fetched
// is read as well, since that is the target the forge merged into.
func (q *queuePromotion) reachedTarget(ctx context.Context) reachedTarget {
	target, head := q.key.TargetBranch, q.entry.Head()
	freshness, remoteTip := q.catchUpTarget(ctx)
	// onlyOnRemote is the last commit asked about being found on the fetched
	// remote tip and not on the local copy, which is then the commit that
	// carries it.
	onlyOnRemote := false
	holds := func(commit string) (bool, string) {
		onlyOnRemote = false
		if !fullCommitID.MatchString(commit) {
			return false, fmt.Sprintf("%q is not a full commit id", commit)
		}
		held, err := q.p.Lander.TargetHolds(ctx, target, commit)
		if err != nil {
			return false, fmt.Sprintf("whether %s carries %s could not be read (%v)", target, commit, err)
		}
		if !held && remoteTip != "" {
			if onRemote, err := q.p.Lander.CommitCarries(ctx, remoteTip, commit); err == nil && onRemote {
				onlyOnRemote = true
				return true, ""
			}
		}
		return held, ""
	}
	headHeld, headProblem := holds(head)
	headCarrier := ""
	if onlyOnRemote {
		headCarrier = remoteTip
	}
	var said []string
	if headProblem != "" {
		said = append(said, headProblem)
	}

	run, err := q.p.Pipeline.Store.Load(q.entry.RunID)
	if published := run.PullRequest; err == nil && published != nil && published.Number > 0 &&
		strings.TrimSpace(published.Branch) != "" && q.p.Pipeline.Publisher != nil {
		observed, err := q.p.Pipeline.Publisher.State(ctx, published.Branch)
		switch {
		case err != nil:
			said = append(said, fmt.Sprintf("pull request #%d could not be read (%v)", published.Number, err))
		case observed.Number != published.Number:
			said = append(said, fmt.Sprintf("the forge answers about pull request #%d for %s, not the run's own #%d", observed.Number, published.Branch, published.Number))
		case observed.Merged:
			merge := strings.TrimSpace(observed.MergeCommit)
			if headHeld {
				return reachedTarget{landed: true, carrying: merge,
					how: fmt.Sprintf("pull request #%d, which carries this change, was merged into %s by hand, and %s carries its approved head %s", published.Number, target, target, head)}
			}
			mergeHeld, mergeProblem := holds(merge)
			if mergeHeld && strings.TrimSpace(observed.HeadCommit) == head {
				return reachedTarget{landed: true, carrying: merge,
					how: fmt.Sprintf("pull request #%d, which carries this change at its approved head %s, was merged into %s by hand as %s", published.Number, head, target, merge)}
			}
			switch {
			case mergeHeld:
				said = append(said, fmt.Sprintf("pull request #%d reads as merged as %s, but its head was %s rather than the approved head %s", published.Number, merge, nonEmpty(strings.TrimSpace(observed.HeadCommit), "not reported"), head))
			case mergeProblem != "":
				said = append(said, fmt.Sprintf("pull request #%d reads as merged, but %s", published.Number, mergeProblem))
			default:
				said = append(said, fmt.Sprintf("pull request #%d reads as merged, but %s does not carry its merge commit %s", published.Number, target, merge))
			}
		default:
			said = append(said, fmt.Sprintf("pull request #%d reads %s, not merged", published.Number, strings.ToLower(nonEmpty(strings.TrimSpace(observed.State), "with no state"))))
		}
	}
	if headHeld {
		return reachedTarget{landed: true, carrying: headCarrier, how: fmt.Sprintf("%s already carries the approved head %s, put there outside the merge queue", target, head)}
	}
	if headProblem == "" {
		said = append([]string{fmt.Sprintf("%s does not carry the approved head %s", target, head)}, said...)
	}
	return reachedTarget{unconfirmed: "the queue could not confirm the change reached " + target + " (" + freshness + "): " + strings.Join(said, ", and ")}
}

// catchUpTarget brings the local target branch up to date from the remote
// before the target is read for a hand merge, because a merge made on the
// forge is on the remote before it is on the local copy. It says in plain
// words how that went, for the reason given when the change is still not
// found. A copy that could not be brought up to date is read as it stands, and
// where the remote's tip was fetched without the copy being moved onto it, that
// tip is returned too, to be read beside the copy; it is empty otherwise.
func (q *queuePromotion) catchUpTarget(ctx context.Context) (string, string) {
	target := q.key.TargetBranch
	lease, err := q.p.Pipeline.Store.LeasePromotion(ctx, target)
	if err != nil {
		return fmt.Sprintf("%s could not be brought up to date from the remote first, because the turn to move it was not available (%v)", target, err), ""
	}
	defer func() { _ = lease.Release() }()
	catchup, err := q.p.Lander.CatchUpTarget(ctx, target)
	switch {
	case err != nil:
		return fmt.Sprintf("%s could not be brought up to date from the remote first (%v)", target, err), ""
	case catchup.Held != "":
		// A held catch-up has fetched the remote's tip only when it got as far as
		// comparing the two; one held before that names no tip it has.
		fetched := ""
		if catchup.RemoteCommit != "" && catchup.RemoteCommit != catchup.LocalCommit {
			fetched = catchup.RemoteCommit
		}
		return fmt.Sprintf("%s was not brought up to date from the remote first: %s", target, catchup.Held), fetched
	case catchup.Advanced:
		return fmt.Sprintf("%s was brought up to date from the remote first, to %s", target, catchup.RemoteCommit), ""
	}
	return fmt.Sprintf("%s was brought up to date from the remote first and was already current", target), ""
}

// releaseLandedOutside ends the turn of an entry whose approved commit the
// target already holds as landed outside the queue. The target is read first,
// and a commit it does not hold is refused, so nothing is recorded as landed on
// a guess. Where the development manager named the commit carrying the change
// (landedAt), that is the commit read and recorded, which passOver has already
// found on the target: a change merged by squashing, or in a commit of its own,
// is on the target without its approved commit.
func (p MergeQueuePromoter) releaseLandedOutside(ctx context.Context, q *queuePromotion, refuse func(string, ...any) (MergeQueuePromotion, error), why, landedAt string) (MergeQueuePromotion, error) {
	target := q.key.TargetBranch
	if landedAt == "" {
		held, err := p.Lander.TargetHolds(ctx, target, q.entry.Head())
		if err != nil {
			return q.result(), fmt.Errorf("read whether %s holds the commit %s it admitted: %w", target, q.entry.Head(), err)
		}
		if !held {
			return refuse("%s does not hold its admitted commit %s, so it has not landed; hand it back instead, or name the commit on %s that carries it", target, q.entry.Head(), target)
		}
	}
	if err := q.withdraw(ctx, why, ownership.MoverDevelopmentManager); err != nil {
		return q.result(), err
	}
	if q.landing.Completion != nil {
		// The withdrawal found the queue's own attempt landed and completed it as
		// a landing through the queue, which is what it is.
		return q.result(), nil
	}
	if !q.outcome.Withdrawn {
		return refuse("what the queue asked for is not confirmed withdrawn (%s)",
			nonEmpty(q.outcome.Unresolved, q.outcome.Refusal, q.outcome.Waiting, "no answer was recorded"))
	}
	q.outcome.Refusal, q.outcome.Unresolved, q.outcome.Waiting = "", "", ""
	q.outcome.UnresolvedBy = nil
	carrying, because := landedAt, fmt.Sprintf("the development manager named %s, which %s contains, as carrying it", landedAt, target)
	if landedAt == "" {
		tip, err := p.Lander.TargetCommit(ctx, target)
		if err != nil {
			return q.result(), fmt.Errorf("read where %s stands to record merge queue entry %d as landed outside the queue: %w", target, q.entry.Order, err)
		}
		carrying, because = tip, fmt.Sprintf("%s already carries its admitted commit %s, at %s", target, q.entry.Head(), tip)
	}
	// It leaves the queue the way an entry the queue itself finds already on
	// the target leaves it (mergequeueoutside.go), so the run records the
	// integration and the item is noted and settled by the same code; only the
	// reason differs, naming who released it and why.
	q.landing.Handback = &runstate.MergeQueueHandback{
		At: q.now(), Continuation: runstate.MergeQueueLandedOutside, Mover: ownership.MoverHarness,
		Reason: oneline.Fold(fmt.Sprintf("%s; recorded as landed outside the queue because %s",
			why, because), 1500),
		TargetBase: carrying, ApprovedHead: q.entry.ApprovedHead, ResolvedHead: q.entry.ResolvedHead,
	}
	if err := q.save(); err != nil {
		q.landing.Handback = nil
		return q.result(), err
	}
	q.outcome.HandedBack = q.landing.Handback
	if err := q.handBack(ctx); err != nil {
		return q.result(), err
	}
	return q.result(), nil
}

// MergeQueueEntryItem names the work item an entry is for as a person reads
// it: its title with its identifier after it, or the identifier alone, said
// to be a work item, where the entry was admitted without a title.
func MergeQueueEntryItem(entry runstate.MergeQueueEntry) string {
	if title := strings.TrimSpace(entry.WorkItemTitle); title != "" {
		return fmt.Sprintf("%q (%s)", title, entry.WorkItemID)
	}
	return "work item " + entry.WorkItemID
}

// head is the entry at the head of the queue: the one the queue's own
// promotion works next (MergeQueuePromoter.next), so the release and the queue
// can never disagree about which entry holds the rest back. That passes over an
// entry that has left the queue or landed whole, and one with nothing under way
// that waits on its target being made to pass a check, as the worker does: the
// entry behind such a one is the head, and is the one released.
func (p MergeQueuePromoter) head(ctx context.Context, key runstate.MergeQueueKey) (runstate.MergeQueueEntry, bool, error) {
	entry, _, found, err := p.next(ctx, key, nil)
	return entry, found, err
}

// stoppedEntry takes the queue's worker lease and reads one unfinished entry,
// for a request about it that says why it is made.
func (p MergeQueuePromoter) stoppedEntry(ctx context.Context, key runstate.MergeQueueKey, entryID, reason string) (*queuePromotion, func(), error) {
	q, release, err := p.lockedEntry(ctx, key, entryID, reason)
	if err != nil {
		return nil, nil, err
	}
	if q.landing.Completion != nil {
		release()
		return nil, nil, MergeQueueEntryRefusal{EntryID: entryID, Reason: "its change has landed"}
	}
	return q, release, nil
}

// lockedEntry takes the queue's worker lease and reads one entry, whatever
// its record says, for a request about it that says why it is made.
func (p MergeQueuePromoter) lockedEntry(ctx context.Context, key runstate.MergeQueueKey, entryID, reason string) (*queuePromotion, func(), error) {
	if err := p.validate(); err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(reason) == "" {
		return nil, nil, errors.New("taking up, handing back, or releasing a merge queue entry says why")
	}
	worker, held, err := p.Queue.LeaseWorker(ctx, key)
	if err != nil {
		return nil, nil, err
	}
	if !held {
		return nil, nil, ErrMergeQueueWorkerBusy
	}
	release := func() { _ = worker.Release() }
	entry, landing, err := p.entry(key, entryID)
	if err != nil {
		release()
		return nil, nil, err
	}
	q := &queuePromotion{p: p, worker: worker, key: key, entry: entry, landing: landing}
	q.outcome.Entry = entry
	return q, release, nil
}
