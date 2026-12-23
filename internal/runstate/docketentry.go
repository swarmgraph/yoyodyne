package runstate

// Docket entries built from a run record.
//
// The docket is listed in one place, DocketStore.List, and the entries it
// lists are built here, beside it: a stop worked out from a run's record
// (docketstops.go), and the entries the harness writes as a line on the docket
// as a run stops — a stopped run (StoppedRunEntry), a run that died before it
// took its item (UnstartedRunEntry) and an escalation (EscalationEntry) — which
// the orchestrator adds only what the repository and the item's triage record
// say to. Nothing outside this package builds one of these from a run record.

import (
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// StoppedRunEntry is the entry for a run's current stop as its record holds it,
// recorded at a moment, carrying the failure the caller names as what makes it a
// stoppage (empty where the blocker says it). It carries what the record alone
// says: the item, the stop and its cause, the blocker, the reviewer's summary
// and findings, the failing check, the branch and worktree as recorded, and the
// record's own accounts of a stall, a check stage stopped by load, an
// integration stopped by the environment and a replay that conflicted. What the
// repository holds of the change, the item's counters, and whether a session can
// be continued are the caller's to add, because they are read from outside the
// record. It is not validated: the caller validates what it adds to.
func StoppedRunEntry(state State, at time.Time, failure string) triage.Entry {
	return triage.Entry{
		SchemaVersion: triage.SchemaVersion,
		Key:           triage.Key(triage.ClassStoppedRun, state.RunID),
		Class:         triage.ClassStoppedRun,
		ProductID:     state.ProductID,
		RunID:         state.RunID,
		WorkItemID:    state.WorkItemID,
		WorkItemTitle: state.WorkItemTitle,
		StopClass:     state.RecordedStopClass().Name(),
		RecordedAt:    at.UTC(),
		Blocker:       state.Blocker,
		// The reason the run gave for dying is carried only where it is what makes
		// this a stoppage. Every other entry has a blocker that says the same thing
		// in the words the work item carries.
		Failure:         failure,
		Summary:         DocketSummary(state),
		Findings:        DocketFindings(stopFindings(state), state),
		Check:           DocketCheck(state.CheckFailure),
		Stop:            currentStopRecord(state),
		Artifacts:       DocketArtifacts(state),
		Environmental:   DocketEnvironmental(state.Environmental),
		IntegrationStop: DocketIntegrationStop(state.IntegrationStop),
		// A stage the bound stopped says so in the run's own sentence, which the
		// channel says too, and whether the harness is the one that continues it.
		CheckStageStop:         oneline.Bound(state.CheckStageStopSays(), triage.MaxMessageBytes),
		CheckStageFailure:      stageBoundFailure(state),
		HarnessContinuesChecks: state.HarnessContinuesCheckStage(),
		// A silent-stream stall says so in the run's own sentence, whether it began
		// in a session a re-adoption resumed, and whether the harness still
		// continues it itself.
		StallStop:             oneline.Bound(state.StallStopSays(), triage.MaxMessageBytes),
		HarnessContinuesStall: state.HarnessContinuesStall(),
		ReplayConflict:        docketReplayConflict(state.ReplayConflict),
	}
}

// SetAsideRunEntry is the entry for the run of a merge queue entry the
// development manager set aside, recorded at a moment. The run did not stop:
// its record still says it succeeded with its change approved, and nothing is
// written on it. So the entry is a line of its own, keyed on the run as a
// stopped run's is, carrying the set-aside as its failure (SetAsideSays) and
// marked as a set-aside, which is what keeps the listing from taking it for
// one of the run's stops (docs/designs/stopped-runs-design.md, section 5). It
// carries no stop. What the repository holds of the change and the item's
// counters are the caller's to add, and it is not validated.
func SetAsideRunEntry(state State, at time.Time, entry MergeQueueEntry, handback MergeQueueHandback) triage.Entry {
	built := StoppedRunEntry(state, at, oneline.Bound(SetAsideSays(entry, handback), triage.MaxMessageBytes))
	built.Stop = nil
	setAt := at.UTC()
	if handback.SetAsideAt != nil {
		setAt = handback.SetAsideAt.UTC()
	}
	built.SetAside = &triage.QueueSetAside{
		TargetBranch: entry.TargetBranch,
		Order:        entry.Order,
		EntryID:      entry.EntryID,
		By:           oneline.Bound(handback.SetAsideBy, triage.MaxMessageBytes),
		At:           setAt,
	}
	return built
}

// SetAsideSays is what the development manager's list and the work item say
// of a merge queue entry somebody set aside: the queue, the entry, who set it
// aside and why, that the run was left as it stands, and how the change goes
// back.
func SetAsideSays(entry MergeQueueEntry, handback MergeQueueHandback) string {
	return fmt.Sprintf("The merge queue for %s set aside entry %d (%s): %s set it aside because %s. Nothing was written to run %s, which keeps its approved commit %s and its approval; the development manager's \"readmit\" answer naming this entry puts the same change back in the queue.",
		entry.TargetBranch, entry.Order, entry.EntryID, handback.SetAsideBy, handback.SetAside, entry.RunID, handback.ApprovedHead)
}

// UnstartedRunEntry is the entry for a run that died before it took its work
// item, recorded at a moment, as its record holds it. It carries no change
// evidence, because nothing was claimed, cut, written, reviewed or checked: the
// failure is the whole of what there is to decide from. The item's counters are
// the caller's to add. It is not validated: the caller validates what it adds
// to.
func UnstartedRunEntry(state State, at time.Time) triage.Entry {
	return triage.Entry{
		SchemaVersion: triage.SchemaVersion,
		Key:           triage.Key(triage.ClassUnstartedRun, state.RunID),
		Class:         triage.ClassUnstartedRun,
		ProductID:     state.ProductID,
		RunID:         state.RunID,
		WorkItemID:    state.WorkItemID,
		// The title is the one thing a run that never claimed still has: it is
		// written onto the record when the run is reserved.
		WorkItemTitle: state.WorkItemTitle,
		StopClass:     state.RecordedStopClass().Name(),
		RecordedAt:    at.UTC(),
		// Bounded to what an entry may carry: an entry refused for its length is a
		// failure the development manager never hears about.
		Failure: RecordFailure(state.Failure),
	}
}

// EscalationEntry is the entry for a run a developer or reviewer ended by
// saying its work item cannot be met as it stands, recorded at a moment, as its
// record holds it: who raised it and in what words, the branch and worktree as
// recorded, and any round the environment refused. It carries no findings or
// check, because an escalated run is a judgement about the item rather than a
// change somebody is deciding about. What the repository holds of the change
// and the item's counters are the caller's to add. It is not validated: the
// caller validates what it adds to.
func EscalationEntry(state State, at time.Time) triage.Entry {
	return triage.Entry{
		SchemaVersion: triage.SchemaVersion,
		Key:           triage.Key(triage.ClassEscalation, state.RunID),
		Class:         triage.ClassEscalation,
		ProductID:     state.ProductID,
		RunID:         state.RunID,
		WorkItemID:    state.WorkItemID,
		WorkItemTitle: state.WorkItemTitle,
		StopClass:     state.RecordedStopClass().Name(),
		RecordedAt:    at.UTC(),
		Escalation: &triage.Escalation{
			RaisedBy: state.EscalatedBy(),
			Reason:   RecordEscalationReason(state.EscalationReason()),
		},
		Artifacts:     DocketArtifacts(state),
		Environmental: DocketEnvironmental(state.Environmental),
	}
}

// UndocketedStopEntry is the entry standing for a stop of a run the docket
// holds no line for, recorded at a moment: the stopped-run key the docket would
// give it, the item and the run, and nothing about the stop itself. A decision
// about such a run is still made against this key, so a re-run claimed under it
// holds once per stop exactly as for a docketed one, and a resumption the
// harness makes of it has an entry to report against.
func UndocketedStopEntry(state State, at time.Time) triage.Entry {
	entry := triage.Entry{
		SchemaVersion:   triage.SchemaVersion,
		Key:             triage.Key(triage.ClassStoppedRun, state.RunID),
		Class:           triage.ClassStoppedRun,
		ProductID:       state.ProductID,
		RunID:           state.RunID,
		WorkItemID:      state.WorkItemID,
		WorkItemTitle:   state.WorkItemTitle,
		IntegrationStop: DocketIntegrationStop(state.IntegrationStop),
	}
	if !at.IsZero() {
		entry.RecordedAt = at.UTC()
	}
	return entry
}

// ProductDecisionEntry is the entry for the Lead Product Manager's decision
// about a run still in progress, recorded at a moment. It names where the run
// stood as the decision gives it, and its branch and worktree as recorded;
// nothing was looked for in the repository, because the docket's build looks
// every time it is read. Nothing about it is written on the run's record.
func ProductDecisionEntry(state State, decision triage.ProductDecision, at time.Time) triage.Entry {
	return triage.Entry{
		SchemaVersion:   triage.SchemaVersion,
		Key:             triage.ProductDecisionKey(state.RunID, decision.Decision),
		Class:           triage.ClassProductDecision,
		ProductID:       state.ProductID,
		RunID:           state.RunID,
		WorkItemID:      state.WorkItemID,
		WorkItemTitle:   state.WorkItemTitle,
		RecordedAt:      at.UTC(),
		ProductDecision: &decision,
		Artifacts:       DocketArtifacts(state),
	}
}

// DocketArtifacts is the branch, worktree, session and pull request a run
// recorded, in the docket's shape, with nothing said about what the repository
// holds of them: the caller that looked says what it found (Artifacts.Found).
func DocketArtifacts(state State) triage.Artifacts {
	artifacts := triage.Artifacts{
		Branch:          state.Branch,
		WorktreePath:    state.WorktreePath,
		TargetBranch:    state.TargetBranch,
		BaseCommit:      state.BaseCommit,
		BranchRemoved:   state.BranchRemoved,
		WorktreeRemoved: state.WorktreeRemoved,
		// The session the developer was working in is an artifact of the run in
		// the way the branch is: a repair continues it, and a re-run discards it
		// along with whatever it had not committed.
		DeveloperSession: state.ProviderSessionID,
	}
	// The request the run published through is an artifact of the run the way
	// its branch is: a stopped or escalated run leaves it open on the forge.
	if state.PullRequest != nil {
		artifacts.PullRequest = state.PullRequest.Number
		artifacts.PullRequestURL = state.PullRequest.URL
		artifacts.PullRequestMerged = state.PullRequest.Merged
		artifacts.PullRequestMergeQueued = state.PullRequest.MergeQueued
	}
	return artifacts
}

// DocketCheck is the failing check a run recorded, in the docket's shape.
func DocketCheck(failure *CheckFailure) *triage.Check {
	if failure == nil {
		return nil
	}
	return &triage.Check{Command: failure.Command, ExitCode: failure.ExitCode, Output: failure.Output, ForgeHeadCommit: failure.ForgeHeadCommit}
}

// DocketIntegrationStop carries the run's record of the environment stopping
// its approved change onto the entry, in the docket's own shape. It is the whole
// of what tells the development manager this stoppage asks her for nothing.
func DocketIntegrationStop(stopped *IntegrationStop) *triage.IntegrationStop {
	if stopped == nil {
		return nil
	}
	return &triage.IntegrationStop{
		Cause:  string(stopped.Cause),
		Detail: oneline.Bound(stopped.Detail, triage.MaxMessageBytes),
		Phase:  string(stopped.Phase),
		Title:  stopped.Cause.Title(),
		// Whether nobody has a step to take for it, and what the harness's own
		// resumption last found, read from the record that resumption writes.
		HarnessResumes: stopped.HarnessResumes(),
		Waiting:        oneline.Bound(stopped.WaitingSays(), triage.MaxMessageBytes),
	}
}

// QueueReviewReadAt says where the merge queue reviewer's summary and findings
// are kept whole, for a finding shortened to fit an entry or a note.
func QueueReviewReadAt(workItemID, runID string) string {
	return fmt.Sprintf("run %s's record keeps the reviewer's summary and every finding whole: `yoyo status %s` prints each finding, and `yoyo status %s --json` carries them under failing_check.queue_review",
		runID, workItemID, workItemID)
}

// docketReplayConflict carries the run's record of its approved change
// conflicting on replay onto the entry. It is what tells the development
// manager the stoppage is hers or a person's, and not the resume verb's.
func docketReplayConflict(conflicted *ReplayConflict) *triage.ReplayConflict {
	if conflicted == nil {
		return nil
	}
	return &triage.ReplayConflict{
		TargetBranch: conflicted.TargetBranch,
		Detail:       oneline.Bound(conflicted.Detail, triage.MaxMessageBytes),
		Phase:        string(conflicted.Phase),
		BeforeReview: conflicted.BeforeReview(),
	}
}

// DocketEnvironmental carries the run's account of a round the environment
// refused onto the entry. It is settled as the run ends, before the entry
// exists, so it is written into the entry rather than joined where the docket
// is read.
func DocketEnvironmental(refused *EnvironmentalRefusal) *triage.Environmental {
	if refused == nil {
		return nil
	}
	return &triage.Environmental{
		Cause:         string(refused.Cause),
		Detail:        refused.Detail,
		Settled:       refused.Settled,
		Refused:       refused.Refused,
		RoundReturned: refused.RoundReturned,
		GrantReturned: refused.GrantReturned,
		Problem:       refused.Problem,
		// The accounting sentence is carried rather than re-derived from the flags
		// beside it, so the docket, the thread, and the run's own notes say the same
		// words about what this round cost.
		Account: refused.Describe(),
	}
}

// stageBoundFailure is where the check stage bound stopped the stage, in the
// words the run ended on, for a run the bound stopped and for no other.
func stageBoundFailure(state State) string {
	if !state.StoppedUnfinishedAtChecks() {
		return ""
	}
	return RecordFailure(state.Failure)
}

// queueReviewOf is the merge queue's review that sent the run's change back,
// where its failed check records one.
func queueReviewOf(state State) *ReviewBefore {
	if failure := state.CheckFailure; failure != nil && failure.QueueReview != nil {
		return failure.QueueReview
	}
	return nil
}

// stopFindings are the reviewer's findings the entry carries: the run's own,
// or, where a check failed after a review and the run's own were cleared for
// the repair, the ones the stop kept from that review. A change the merge
// queue's reviewer sent back carries that review's findings, which are the ones
// the stop is about.
func stopFindings(state State) []Finding {
	if queued := queueReviewOf(state); queued != nil {
		return queued.Findings
	}
	if len(state.ReviewFindingDetails) > 0 {
		return state.ReviewFindingDetails
	}
	if stop, ok := state.CurrentStop(); ok {
		return stop.Evidence.Findings
	}
	return nil
}

// DocketFindings copies the reviewer's own words rather than summarizing them.
// A merge queue reviewer's finding may be longer than an entry carries; it is
// shortened between words and says where it is whole, rather than the entry
// being refused for its length.
func DocketFindings(findings []Finding, state State) []triage.Finding {
	if len(findings) == 0 {
		return nil
	}
	docketed := make([]triage.Finding, 0, min(len(findings), triage.MaxFindings))
	for _, finding := range findings[:min(len(findings), triage.MaxFindings)] {
		message := finding.Message
		if len(message) > triage.MaxMessageBytes {
			message = oneline.Shorten(message, QueueReviewReadAt(state.WorkItemID, state.RunID), triage.MaxMessageBytes)
		}
		docketed = append(docketed, triage.Finding{
			Severity: finding.Severity,
			Message:  message,
			File:     finding.File,
			Line:     finding.Line,
		})
	}
	return docketed
}

// DocketSummary is what the reviewer said about the change, bounded to what an
// entry may carry: the merge queue reviewer's where it sent the change back,
// and otherwise the run's own or what its stop kept.
func DocketSummary(state State) string {
	if queued := queueReviewOf(state); queued != nil && strings.TrimSpace(queued.Summary) != "" {
		return RecordReviewSummary(queued.Summary)
	}
	if len(state.ReviewFindingDetails) == 0 {
		if stop, ok := state.CurrentStop(); ok && stop.Evidence.ReviewSummary != "" {
			return RecordReviewSummary(stop.Evidence.ReviewSummary)
		}
	}
	return RecordReviewSummary(state.ReviewSummary)
}

// currentStopRecord is the stop the run recorded as it stopped, with the cause
// decided then. A run picked up again since its last stop, or one that stopped
// before stops were kept, carries none.
func currentStopRecord(state State) *triage.StopRecord {
	stop, ok := state.CurrentStop()
	if !ok {
		return nil
	}
	return docketStopRecord(stop, time.Time{})
}
