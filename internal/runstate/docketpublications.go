package runstate

// Publication entries worked out from run records.
//
// Two kinds of docket entry are about a run's publication rather than about a
// stop on its record: a stuck publication, an approved change the forge has not
// merged and is not going to without somebody looking at it, and a merge whose
// run record and target branch disagree, a run recorded as merged whose change
// the target branch was not found to carry. Each is worked out from the run's
// record (docs/designs/stopped-runs-design.md, step 2): the record says whether
// the run has one, and the entry is built from what the record holds. The
// docket's line for one, where one was written, keeps only what the record
// cannot say: when it was listed, which the decisions are joined by, the item's
// counters as they were read then, and what the repository was found to hold.
// DocketStore.List reads the two together through recordedPublication, for the
// runs its lines name and the runs the run index names by the field
// publicationMayBeListed decides (runIndexEntry.Publication), so a publication
// with no line is still found.

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// PublicationStuck reports an approved publication that did not finish and is
// not going to without somebody looking at it. There are two kinds, and they
// are one class because they need the same thing from the same reader.
//
// The first is a publication the harness already recorded as outstanding: a
// merge the forge dropped because a requirement of the base branch went unmet,
// which the harness never merges past, or one the forge performed that the
// harness could not then confirm. Nothing about either changes with time, so
// both are docketable the moment they are recorded.
//
// The second is a publication nothing has recorded anything about, which is
// what a merge that is simply not happening looks like. Nothing happened to it,
// so there is no event to hang a deadline on, and it is docketed on its age
// instead — measured from when the run that made it ended, which is when it
// became something waiting on the forge.
func PublicationStuck(state State, now time.Time, stuckMergeAge time.Duration) bool {
	switch publicationStanding(state) {
	case publicationRecorded:
		return true
	case publicationAging:
		// A threshold of no time at all would docket every publication the
		// instant it was made, which the configuration refuses; this refuses to
		// act on one anyway, because a docket built from a configuration nobody
		// validated must not be a docket of everything.
		return stuckMergeAge > 0 && now.Sub(PublicationApprovedAt(state)) >= stuckMergeAge
	}
	return false
}

// publicationStand is where an approved publication stands, before its age is
// weighed: finished with or not one at all, unfinished on the record's own
// account and so stuck whatever its age, or waiting on the forge and stuck once
// it has waited the configured age.
type publicationStand int

const (
	publicationFinished publicationStand = iota
	publicationRecorded
	publicationAging
)

// publicationStanding is where the run's publication stands before its age is
// weighed (PublicationStuck says why each case is what it is).
func publicationStanding(state State) publicationStand {
	if state.Retirement != nil {
		return publicationFinished
	}
	// A change the merge queue landed is on the target whatever became of the
	// run's own request, which the queue closes or the forge reads as merged.
	// Its integration is settled rather than through that request, so without
	// this it reads as a promotion nobody asked to merge (docketqueuelanded.go).
	if LandedByMergeQueue(state) {
		return publicationFinished
	}
	published := state.PullRequest
	if published == nil {
		// A promotion whose record holds no request is docketed from the record's
		// own account of that, before anything has asked the forge: it is the one
		// publication the harness has no request to finish, and an entry that
		// waited for the request would wait for exactly the sweep whose failure
		// leaves this standing.
		if state.PublicationUnrecorded() {
			return publicationRecorded
		}
		return publicationFinished
	}
	// A run still in flight owns its own publication, and a parked one is owed
	// the rest of its own step. Neither is work that has stopped.
	if !state.Status.Terminal() {
		return publicationFinished
	}
	// A publication handed back for a fresh run has been decided and carried
	// out: the change is the fresh run's, and docketing the request again on its
	// age would put a question to the development manager she has answered.
	if published.HandedBack != nil {
		return publicationFinished
	}
	// A publication the harness retired as superseded is finished with, for the
	// opposite reason a merged one is: its work landed by another vehicle and
	// the request itself is closed. Docketing it would send the development
	// manager to a pull request the harness has already dealt with.
	if strings.TrimSpace(published.Superseded) != "" {
		return publicationFinished
	}
	// Only an approved publication is stuck. A pull request from a run that was
	// never approved is a branch nobody authorized merging, and the run's own
	// blocker is what says so.
	if state.ReviewDecision != ReviewApprove {
		return publicationFinished
	}
	// An outstanding publication the harness recorded is docketable whichever
	// way the merge went, and there are two of those: a merge the forge dropped,
	// and one it performed that the harness could not confirm. The second is the
	// reason this is asked before the merged publication below is dismissed —
	// the merge happened and the publication still did not finish.
	if state.PublishFailure != "" {
		return publicationRecorded
	}
	// Past that, a merged publication is finished work.
	if published.Merged {
		return publicationFinished
	}
	// A request nothing ever asked the forge to merge is docketed at once, like
	// the recorded ones above rather than on its age: nothing is waiting for the
	// forge, so no amount of time changes it, and until yoyodyne-ifd.429.31 its
	// only exit was a person merging it by hand. The development manager decides
	// it — a re-arm the harness carries out, or a re-run.
	if state.PublicationUnasked() {
		return publicationRecorded
	}
	return publicationAging
}

// LandedByMergeQueue reports a run whose approved change the harness's merge
// queue landed. The queue writes a landing onto the run only once it is
// confirmed on the target (MergeQueueRunCompletion.RecordRun, and RecordOutside
// for a change merged outside the queue), and writes it settled rather than
// through a pull request, so an integration on an admitted run that is not
// waiting on the forge is that landing. A run whose publication the harness
// recorded as unfinished is left out: that account is the docket's to show.
func LandedByMergeQueue(state State) bool {
	return state.MergeQueue != nil && state.Integration != nil && !state.Integration.ThroughPullRequest &&
		strings.TrimSpace(state.PublishFailure) == "" && state.MergeDisagreement == nil
}

// PublicationApprovedAt is when the publication became something waiting on the
// forge. It is the moment the run ended rather than the moment the record was
// last touched: a sweep that walks past a stuck publication and writes nothing
// must not be able to reset its age, and one that does write must not either.
func PublicationApprovedAt(state State) time.Time {
	if state.CompletedAt != nil {
		return *state.CompletedAt
	}
	return state.UpdatedAt
}

// PublicationEntry is the entry for a run's unfinished publication, recorded at
// a moment, as the run's record holds it: the request, the forge's last word on
// it, what went wrong, and the reviewer's summary and findings. What the
// repository holds of the change and the item's counters are the caller's to
// add. It is not validated: the caller validates what it adds to.
func PublicationEntry(state State, at time.Time) triage.Entry {
	// The publication is keyed to the run and the pull request together, so what
	// an entry is about is two durable facts a reader can check rather than
	// something anybody has to infer from the state of the item. A record that
	// holds no request is keyed to the run alone, which is the shape the re-arm
	// and the docketed check both already read; the request the sweep recovers
	// afterwards joins the same entry rather than opening a second.
	var published PullRequest
	key := triage.Key(triage.ClassPublication, state.RunID)
	if state.PullRequest != nil {
		published = *state.PullRequest
		key = triage.PublicationKey(state.RunID, published.Number)
	}
	// The branch is the run's own where no request is recorded: it is what the
	// forge is asked by, and the one handle the entry can name.
	branch := published.Branch
	if strings.TrimSpace(branch) == "" {
		branch = state.Branch
	}
	return triage.Entry{
		SchemaVersion: triage.SchemaVersion,
		Key:           key,
		Class:         triage.ClassPublication,
		ProductID:     state.ProductID,
		RunID:         state.RunID,
		WorkItemID:    state.WorkItemID,
		WorkItemTitle: state.WorkItemTitle,
		StopClass:     state.RecordedStopClass().Name(),
		RecordedAt:    at.UTC(),
		Summary:       DocketSummary(state),
		Findings:      DocketFindings(state.ReviewFindingDetails, state),
		Artifacts:     DocketArtifacts(state),
		Publication: &triage.Publication{
			Number:      published.Number,
			URL:         published.URL,
			Branch:      branch,
			HeadCommit:  published.HeadCommit,
			State:       published.State,
			Merged:      published.Merged,
			MergeQueued: published.MergeQueued,
			MergeMethod: published.MergeMethod,
			MergeCommit: published.MergeCommit,
			Message:     publicationMessage(state),
			Checks:      publicationChecks(published, state),
			WaitingOn:   publicationWaitingOn(published),
			ApprovedAt:  PublicationApprovedAt(state).UTC(),
		},
	}
}

// DisagreementEntry is the publication entry a merge disagreement on the run's
// record is listed as: the request, the forge's state, what was read of the
// target branch, and the uncertain cause, keyed apart from the publication's
// other entries (triage.DisagreementKey). It is dated by the disagreement, and
// at the moment given only where the record does not say when it was found.
// What the repository holds of the change and the item's counters are the
// caller's to add. It is not validated: the caller validates what it adds to.
func DisagreementEntry(state State, at time.Time) triage.Entry {
	entry := PublicationEntry(state, at)
	disagreement := state.MergeDisagreement
	if disagreement == nil {
		return entry
	}
	entry.Key = triage.DisagreementKey(state.RunID, entry.Publication.Number)
	// The entry is dated by the disagreement on the run rather than by the sweep
	// that lists it, because every sweep re-derives it from that one record. Dated
	// by the sweep, each one after a decision would read as a newer stoppage than
	// the decision (DocketStore.RecordOnce), list the run again with a new time,
	// and drop the wait the development manager had recorded on it. A run whose
	// record carries a later disagreement is the one that is listed again.
	if !disagreement.FoundAt.IsZero() {
		entry.RecordedAt = disagreement.FoundAt.UTC()
	}
	if forgeState := strings.TrimSpace(disagreement.ForgeState); forgeState != "" {
		entry.Publication.State = forgeState
	}
	entry.Publication.Message = oneline.Bound(disagreement.Detail, triage.MaxBlockerBytes)
	entry.Publication.Disagreement = &triage.MergeDisagreement{
		FoundAt:      disagreement.FoundAt.UTC(),
		TargetBranch: disagreement.TargetBranch,
		Commit:       disagreement.Commit,
		TargetTip:    disagreement.TargetTip,
		Cause:        triage.MergeDisagreementCause,
		Detail:       oneline.Bound(disagreement.Detail, triage.MaxBlockerBytes),
	}
	return entry
}

// publicationMessage is what the entry says went wrong with the publication:
// the run's own account where it wrote one, and for a request nothing ever asked
// the forge to merge — which carries no account, because nothing failed — the
// two decisions that answer it, so the entry never reads as a publication with
// nothing to say about it.
func publicationMessage(state State) string {
	if !state.PublicationUnasked() {
		return state.PublishFailure
	}
	target := state.TargetBranch
	if state.Integration != nil {
		target = state.Integration.TargetBranch
	}
	if state.PullRequest.Closed() {
		return oneline.Bound(closedUnaskedPublication(state.PullRequest.Number, target), triage.MaxBlockerBytes)
	}
	return oneline.Bound(unarmedPublication(state.PullRequest.Number, target), triage.MaxBlockerBytes)
}

// closedUnaskedPublication is the account of a request nothing ever asked the
// forge to merge that the forge has since closed: there is nothing left to arm,
// so the one decision that answers it is a re-run.
func closedUnaskedPublication(number int, target string) string {
	return fmt.Sprintf("nothing ever asked the forge to merge pull request %d into %s, and the forge has closed it unmerged, so there is nothing left to arm: a re-run hands the change back for a fresh run",
		number, target)
}

// unarmedPublication is the account of a request nothing ever asked the forge
// to merge, in the words the docket entry and the arming's refusals share.
func unarmedPublication(number int, target string) string {
	return fmt.Sprintf("nothing ever asked the forge to merge pull request %d into %s: a re-arm decision has the harness arm it as the run would have, under the same landing checks, and a re-run hands the change back for a fresh run",
		number, target)
}

// publicationWaitingOn is the entry's account of a merge withdrawn for its
// target's red check, in the sentence every surface says of it, or nothing.
func publicationWaitingOn(published PullRequest) string {
	if published.TargetRed == nil || published.MergeQueued || published.Merged {
		return ""
	}
	return oneline.Bound(published.TargetRed.Describe(), triage.MaxBlockerBytes)
}

// publicationChecks is the entry's account of the request's checks, in the
// sentence every surface says of them, or nothing where no sweep has read them.
func publicationChecks(published PullRequest, state State) string {
	if published.Checks == nil {
		return ""
	}
	target := state.TargetBranch
	if state.Integration != nil {
		target = state.Integration.TargetBranch
	}
	return oneline.Bound(published.Checks.Describe(target), triage.MaxBlockerBytes)
}

// recordedPublication is the publication entry the run's record makes, where it
// makes one: a merge disagreement where the record carries one, and otherwise a
// stuck publication (PublicationStuck), weighed at the listing's moment against
// the configured age. A publication that is stuck only on its age is also
// worked out from the record where a publication line was already written for
// the run, whatever age the store was given: a build writes that line only once
// the age has passed, so the line says the record's publication reached it. A
// merge disagreement is the one entry the publication gets once it stands: a
// stuck publication beside it would list the same request twice. A document's
// run and a run bringing in an outside file are settled by their own paths and
// make none. It is dated at the moment the record says the publication stopped
// moving, which is when its wait began, and its counters are marked unread
// until the docket's build joins the item's triage record. An entry the record
// cannot make valid is not made, so a line written for it stands as it is.
func recordedPublication(state State, now time.Time, stuckMergeAge time.Duration, lined bool) (triage.Entry, bool) {
	if !publicationMayBeListed(state) {
		return triage.Entry{}, false
	}
	var entry triage.Entry
	switch {
	case state.MergeDisagreement != nil:
		entry = DisagreementEntry(state, PublicationApprovedAt(state))
	case PublicationStuck(state, now, stuckMergeAge), lined && publicationStanding(state) == publicationAging:
		entry = PublicationEntry(state, PublicationApprovedAt(state))
	default:
		return triage.Entry{}, false
	}
	entry.CountersProblem = stopCountersUnread
	if err := entry.Validate(); err != nil {
		return triage.Entry{}, false
	}
	return entry, true
}

// publicationMayBeListed reports a run whose record alone says its publication
// may be on the development manager's list: it carries a merge disagreement, or
// its publication is not finished (publicationStanding), whatever its age. It
// is the one rule for both the run index's field naming such runs
// (runIndexEntry.Publication), which the listing reads them by, and
// recordedPublication, which asks it before it weighs the publication's age
// (docs/designs/stopped-runs-design.md, finding escalations, start failures and
// publications without their lines, point 2). A document's run and a run
// bringing in an outside file are settled by their own paths and never are.
//
// Unlike the mark on a stop, the answer goes back to no once the record says
// the publication is finished, merged, handed back, superseded or retired,
// except while the record keeps a merge disagreement that no replacement has
// answered (MergeReplacement).
func publicationMayBeListed(state State) bool {
	if state.OutsideFile != nil || state.Document != nil || state.MergeReplacement != nil {
		return false
	}
	return state.MergeDisagreement != nil || publicationStanding(state) != publicationFinished
}

// publicationCovers reports a line on the docket that is about the publication
// entry a run's record makes: a merge disagreement's line under the same key,
// or any other publication line of the run for a stuck publication. The second
// is matched on the run rather than the key because a line written while the
// record held no request is keyed to the run alone, and the request recovered
// afterwards joins that entry rather than opening a second.
func publicationCovers(line, recorded triage.Entry) bool {
	if line.Class != triage.ClassPublication || line.RunID != recorded.RunID {
		return false
	}
	if disagreementLine(recorded) {
		return line.Key == recorded.Key
	}
	return !disagreementLine(line)
}

// disagreementLine reports a publication entry that is a merge disagreement.
func disagreementLine(entry triage.Entry) bool {
	return entry.Publication != nil && entry.Publication.Disagreement != nil
}

// publicationFromRecord is the publication entry the record makes, listed for
// a line written for it. The line keeps what the record cannot say: its key and
// when it was listed, which the decisions are joined by, the item's counters as
// they were read then, and what the repository was found to hold.
func publicationFromRecord(recorded, line triage.Entry) triage.Entry {
	entry := recorded
	entry.Key = line.Key
	entry.RecordedAt = line.RecordedAt
	entry.Counters, entry.CountersProblem = line.Counters, line.CountersProblem
	entry.Artifacts.Found = line.Artifacts.Found
	return entry
}

// unlinedPublications is the publication entries the runs' records make that no
// line covers and the walk over the lines has not placed, in the order of when
// each was dated, then by run.
func unlinedPublications(publications map[string]triage.Entry, lined, placed map[string]bool) []triage.Entry {
	var entries []triage.Entry
	for run, entry := range publications {
		if lined[run] || placed[run] {
			continue
		}
		placed[run] = true
		entries = append(entries, entry)
	}
	slices.SortFunc(entries, func(a, b triage.Entry) int {
		if order := a.RecordedAt.Compare(b.RecordedAt); order != 0 {
			return order
		}
		return strings.Compare(a.RunID, b.RunID)
	})
	return entries
}
