package orchestrator

// Where a run hands its approved change to the merge queue instead of
// promoting it itself: execution.merge_queue on, in
// docs/designs/merge-queue-design.md, section 1.
//
// The run's own gate is earned exactly as it always is — the protected-path
// gate, the checks, and an independent review of the change — and is read off
// the record before anything is admitted. What the switch removes is the run's
// own promotion and with it the replay onto a target that moved: the queue
// builds its candidate from the target as it then stands, and that candidate
// earns its own gate before it lands. The run's approval admits the change; it
// authorizes no landing.
//
// The mode is chosen at admission (internal/queuemode). Where neither mode can
// land into the target as it is protected — the target lands changes only
// through the forge's own merge queue — or GitHub answered the read of the
// protection with a refusal, nothing is admitted and nothing is merged the old way either: the
// operator chose the queue by the switch, and replaying the change would land
// it through the path they turned off. The change waits at its promotion with
// its approval standing, held with the setting named (CauseMergeQueueHeld),
// and the queue files one report for the condition however many changes it
// holds. The design is "GitHub's own merge queue" in the document above;
// mergequeueheld.go is what takes the held changes up again once the
// condition clears or the switch is turned off. A read of the protection that
// cannot reach GitHub at all is not a hold: the run waits for GitHub and asks
// again (gitHubWaitingQueueReader in forgewait.go). Nor is a read the run's own
// stop for a restart cut off: the run is paused at its promotion and reads
// again when it is taken up (cutOffByRestart).
//
// A run whose change is admitted ends succeeded with its item still claimed and
// its branch and worktree kept, because the queue may hand the change back to
// this run for repair; it holds no developer slot while it waits. The queue
// records the landing on the run and settles the item when it lands.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/queuemode"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// MergeQueueAdmissions is the queue a pipeline admits approved changes to, and
// where it records why a queue refused one. It is satisfied by
// *runstate.MergeQueueStore.
type MergeQueueAdmissions interface {
	runstate.MergeQueueAdmitter
	Refusal(key runstate.MergeQueueKey) (runstate.MergeQueueRefusal, bool, error)
	RecordRefusal(ctx context.Context, key runstate.MergeQueueKey, refusal runstate.MergeQueueRefusal) error
	ClearRefusal(ctx context.Context, key runstate.MergeQueueKey) error
}

// mergeQueueChecks is the checks the queue verifies an entry's candidate by:
// the project's configured checks, run whole, for every change, and for a
// change wholly inside the artifact homes the document checks where the project
// declares any, as a document's own landing runs
// (docs/designs/document-landing-route.md, rule 3). Which of the two an entry
// is follows from the paths its change makes against its run's recorded base
// (queueOrder.documentKind), read with paths, and never from the kind it was
// recorded as: an entry recorded as a document whose change touches any other
// path is checked as code, so a pass of the document checks never lands code.
// Paths that cannot be read make the entry code, which costs the full checks
// and never lands a change on the document checks alone.
//
// A project that declares which of its checks the queue runs
// (config.MergeQueueChecks) has exactly those run, and the narrowed race check
// added where its change owes one (mergequeuedeclared.go).
//
// A change whose run left its whole check to the queue
// (runstate.ChecksPassed.WholeLeftToQueue) is checked by every check that run
// narrowed as well, those that could not run before review among them, where
// the configured checks no longer name one — because they changed after the
// change was admitted. So the queue's check of the candidate always covers the
// whole check the run did not make, and the gate it lands on requires each of
// them to pass on that exact candidate (mergequeuewhole.go). A path check is
// left out: the queue never runs one, and its result before review is already
// its whole one. A run record that cannot be read adds nothing here; the
// promotion reads it again and refuses on what it cannot read. A change wholly
// inside the artifact homes is the exception: it runs the document checks
// alone, and those stand in for the whole check its run left to the queue,
// because they are what the project declares a document change needs and the
// narrowed checks cover code such a change does not touch (mergequeuewhole.go).
//
// Where checks on CI is on, every other entry runs only the quick local checks
// and the forge's required checks on its candidate stand in for the rest
// (quickQueueChecks, mergequeuequick.go), until one of its candidates finds the
// forge's checks unable to settle; generations is the entry's candidates so
// far, which say whether one has.
//
// A candidate that carries other entries besides entry runs every check any of
// them would run alone, added after entry's own (candidateQueueChecks). The
// other entries are those the entry's newest generation lists; the worker,
// which chooses them before that generation is built, names them itself.
func (p *Pipeline) mergeQueueChecks(ctx context.Context, paths changedPathReader, entry runstate.MergeQueueEntry, generations []runstate.MergeQueueGeneration) runstate.MergeQueueCheckConfiguration {
	var others []runstate.MergeQueueEntry
	if count := len(generations); count > 0 {
		others = listedOthers(generations[count-1])
	}
	return p.candidateQueueChecks(ctx, paths, entry, others, generations)
}

// candidateQueueChecks is entry's checks with every check each of others would
// run alone added after them.
func (p *Pipeline) candidateQueueChecks(ctx context.Context, paths changedPathReader, entry runstate.MergeQueueEntry, others []runstate.MergeQueueEntry, generations []runstate.MergeQueueGeneration) runstate.MergeQueueCheckConfiguration {
	configured := p.entryQueueChecks(ctx, paths, entry, generations)
	for _, other := range others {
		configured = configured.Adding(p.entryQueueChecks(ctx, paths, other, nil).Commands)
	}
	return configured
}

// listedOthers is every entry after the first that the generation's candidate
// carries, as much of each as the generation records: its id, order, run,
// work item and the head applied for it, which is all choosing its checks
// reads. A generation of one entry, or one whose list does not hold together,
// has none.
func listedOthers(generation runstate.MergeQueueGeneration) []runstate.MergeQueueEntry {
	listed, err := generation.CandidateEntries()
	if err != nil || len(listed) < 2 {
		return nil
	}
	others := make([]runstate.MergeQueueEntry, 0, len(listed)-1)
	for _, one := range listed[1:] {
		others = append(others, runstate.MergeQueueEntry{EntryID: one.EntryID, Order: one.EntryOrder, RunID: one.RunID, WorkItemID: one.WorkItemID, ApprovedHead: one.Head})
	}
	return others
}

// entryQueueChecks is the checks entry's candidate runs where it carries that
// entry alone.
func (p *Pipeline) entryQueueChecks(ctx context.Context, paths changedPathReader, entry runstate.MergeQueueEntry, generations []runstate.MergeQueueGeneration) runstate.MergeQueueCheckConfiguration {
	if documents := p.entryDocumentChecks(ctx, paths, entry); len(documents) > 0 {
		return runstate.NewMergeQueueCheckConfiguration(documents)
	}
	if p.forgeChecksStandIn() && forgeChecksFellBack(generations) == "" {
		return p.quickQueueChecks(entry)
	}
	if p.Config.DeclaresMergeQueueChecks() {
		return p.declaredQueueChecks(entry)
	}
	commands := append([]string(nil), p.Config.Checks...)
	if p.Store != nil {
		if run, err := p.Store.Load(entry.RunID); err == nil {
			commands = append(commands, leftToQueue(run, commands, p.Config.PathChecks)...)
		}
	}
	return runstate.NewMergeQueueCheckConfiguration(commands)
}

// entryDocumentChecks is the project's document checks where entry's change is
// wholly inside the artifact homes and the project declares any, which are
// then every check the queue runs for that entry alone, and nil otherwise. It
// is the one place the queue answers that question, both when it chooses the
// entry's checks and when it reads whether they stood in for the whole check
// its run left to the queue (mergeQueueStandsIn), so the two never disagree.
func (p *Pipeline) entryDocumentChecks(ctx context.Context, paths changedPathReader, entry runstate.MergeQueueEntry) []string {
	if len(p.Config.DocumentChecks) == 0 || !(queueOrder{pipeline: p, paths: paths}).documentKind(ctx, entry) {
		return nil
	}
	return p.Config.DocumentChecks
}

// changedPathReader lists the paths a change makes against a base, measured
// from where the two meet (gitworktree.Manager.CandidatePaths). A nil reader
// reads nothing, which makes every entry code.
type changedPathReader = func(ctx context.Context, base, candidate string) ([]string, error)

// candidatePaths is the reader a promotion chooses an entry's checks with: its
// lander's, which is the worker's worktree manager, so the promotion and the
// worker that built the candidate answer the same question the same way.
func (p MergeQueuePromoter) candidatePaths() changedPathReader {
	if p.Lander == nil {
		return nil
	}
	return p.Lander.CandidatePaths
}

// admitsToMergeQueue reports whether an approved change of this run goes to
// the merge queue rather than being promoted by the run.
func (a *activeRun) admitsToMergeQueue() bool {
	p := a.pipeline
	// The merge queue lands into the project's target branch, so a landing in
	// the companion intent repository is promoted by the run itself.
	if a.landsInIntentRepository() {
		return false
	}
	// A confirmed document and a run that brings a file in go through the queue
	// like any approved change: with the queue on, nothing replays a change
	// onto a target that moved, so one kept out could land on a target its
	// checks never saw (outsidefilequeue.go).
	return p.Config.Execution.MergeQueue && p.MergeQueue != nil
}

// admitToMergeQueue admits the run's approved change to its target's queue and
// ends the run, or ends it holding the change where the queue cannot take it.
// The boolean is whether the run has ended here, which with the switch on it
// always has, with one exception below.
//
// A resolution confined to the conflicting files is admitted with it named
// (confinedresolution.go): on the approval of the head it resolves, with both
// heads and the comparison on the entry, and to the harness's own queue or not
// at all, because it is that queue's review of the candidate that is the
// resolution's only review. Where that queue does not take it straight away,
// nothing is admitted, the run notes why, and the boolean says the run goes
// on, to have the resolution reviewed as any other.
func (a *activeRun) admitToMergeQueue(ctx context.Context, resolution *runstate.ConflictResolution) (Outcome, bool, error) {
	if !a.admitsToMergeQueue() {
		return Outcome{}, false, nil
	}
	p := a.pipeline
	end := func(err error) (Outcome, bool, error) {
		outcome, err := a.endPromotion(ctx, stoppedBy(runstate.StopIntegration, err))
		return outcome, true, err
	}
	earned := a.integrationEarned
	if resolution != nil {
		earned = a.integrationEarnedBeforeReview
	}
	if err := earned(ctx); err != nil {
		return end(err)
	}
	// What was approved is committed, so the queue merges a commit rather than
	// a worktree: a published run's change is committed already, and a local
	// one's is committed here with nothing about its content changed.
	head, err := p.Worktrees.CommitAttempt(a.recordingGitLocks(ctx), a.worktree, integrationMessage(a.item, a.outcome))
	if approvedUnchanged(err) && resolution == nil {
		// An approved change with nothing above its base has nothing for the
		// queue to land, and the run ends complete (approvedunchanged.go).
		outcome, err := a.completeUnchanged(ctx)
		return outcome, true, err
	}
	if err != nil {
		return end(fmt.Errorf("commit the approved change for the merge queue: %w", err))
	}
	// A resolution's comparison is on the record before the entry is admitted
	// on it, saved here with the commit.
	//
	// An approved change is recorded at its integrating phase, with the commit,
	// before admission reads anything (integratingForAdmission). A resolution
	// confined to the conflicting files is not: it has no approval of its own,
	// and one stopped here goes round the gate again.
	integrating := resolution == nil && a.state.Phase != runstate.PhaseIntegrating
	if head != a.state.HarnessCommit || resolution != nil || integrating {
		a.recordHarnessCommit(head)
		if integrating {
			a.integratingForAdmission()
		}
		a.state.UpdatedAt = p.clock().Now()
		if err := p.Store.Save(a.state); err != nil {
			return end(fmt.Errorf("record the commit admitted to the merge queue: %w", err))
		}
	}
	admitter, waiting, err := a.queueAdmitter(ctx)
	if err != nil {
		return end(err)
	}
	admission := a.queueAdmission()
	key := admission.Key
	admission.ApprovedHead = head
	if resolution != nil {
		if head != resolution.ResolvedHead {
			return a.declineConfined(fmt.Sprintf("the commit admitted, %s, is not the resolution that was compared, %s", head, resolution.ResolvedHead))
		}
		recorded := runstate.NewMergeQueueResolution(*resolution)
		admission.ApprovedHead, admission.ResolvedHead, admission.Resolution = resolution.Approved.HeadCommit, head, &recorded
		admitter.Only = runstate.MergeQueueHarness
	}
	// A change whose run left its whole check to the harness's queue is
	// admitted to that queue or not at all: where the forge's own queue is
	// chosen instead, nothing is admitted, and the promotion has the run check
	// the change whole first and asks again (promoteApproved).
	a.queueElsewhere = ""
	if passed := a.state.ChecksPassed; passed != nil && passed.WholeLeftToQueue {
		admitter.Only = runstate.MergeQueueHarness
	}
	admitted, err := admitter.Admit(ctx, admission)
	if waiting != nil && waiting.stopped != nil {
		// The operator stopped the run while it waited for GitHub; the read's
		// failure the admitter saw is not what ended it.
		return end(waiting.stopped)
	}
	if err == nil && admitted.Hold != nil {
		if cut, restarting := cutOffByRestart(ctx, *admitted.Hold); restarting {
			return end(cut)
		}
	}
	if resolution != nil && errors.Is(err, runstate.ErrMergeQueueFull) {
		// Reviewed, the change is held for room as any approved change is, and
		// taken up again by itself once the record has some.
		return a.declineConfined("the merge queue's record had no room for it: " + err.Error())
	}
	if err != nil {
		return end(fmt.Errorf("admit the approved change to the merge queue for %s: %w", key.TargetBranch, err))
	}
	if resolution != nil && (admitted.Elsewhere != "" || admitted.Hold != nil) {
		why := "the merge queue would admit the change only to the forge's own queue, whose landing this harness does not review"
		if admitted.Hold != nil {
			why = "the merge queue holds approved changes out for now: " + strings.TrimSpace(admitted.Hold.Requirement)
		}
		return a.declineConfined(why)
	}
	if admitted.Elsewhere != "" {
		a.queueElsewhere = admitted.Elsewhere
		return Outcome{}, false, nil
	}
	if admitted.Hold != nil {
		return a.holdFromMergeQueue(ctx, key, *admitted.Hold)
	}
	_ = p.MergeQueue.ClearRefusal(ctx, key)
	outcome, err := a.completeQueued(ctx, admitted.Entry)
	return outcome, true, err
}

// integratingForAdmission moves the run's record to its integrating phase as
// its approved change is admitted to the merge queue, as integrate does before
// a promotion of the run's own. Admission is the run's promotion step with the
// queue on: its checks have passed and the reviewer has approved, and what is
// left reads the target's protection and hands the commit to the queue. So a
// restart that stops the run while it is admitted, cutting off that reading
// (cutOffByRestart) or between it and the record of the admission, records the
// stop at the integrating phase. The run is then taken up at its promotion
// (redeployStoppedAtPromotion, resumeStepOf), which admits the change again
// without running its checks or review again, and the development manager may
// ask for its merge to be finished (RecoveryFinishable). Left at its review,
// it was taken up at its checks, ran them and the review again, and finishing
// its merge was refused.
//
// A run that ends from here without its change admitted — held by the queue,
// or refused — ends at its promotion exactly as one whose own promotion
// stopped does, with its approval standing (ApprovedAwaitingIntegration). One
// whose change is admitted moves on to its clean-up (runstate.QueuedRunCompleted).
//
// The move itself is the run store's (runstate.State.AdmittingToMergeQueue).
func (a *activeRun) integratingForAdmission() {
	a.state = a.state.AdmittingToMergeQueue()
	a.outcome.Phase = a.state.Phase
}

// queueAdmitter is the admitter this run's approved change is admitted with:
// the queue, and the forge asked what its own merge queue establishes where
// the project publishes. The waiting reader it also returns, nil where the
// forge is not asked, is what says the operator stopped the run while it
// waited for GitHub, which the admitter would otherwise turn into a hold.
func (a *activeRun) queueAdmitter(ctx context.Context) (queuemode.Admitter, *gitHubWaitingQueueReader, error) {
	p := a.pipeline
	publishing, _, err := p.resolvePublishing(ctx)
	if err != nil {
		return queuemode.Admitter{}, nil, fmt.Errorf("resolve whether the project publishes: %w", err)
	}
	var forge publish.QueueCapabilityReader
	var waiting *gitHubWaitingQueueReader
	if publishing {
		if reader, ok := p.Publisher.(publish.QueueCapabilityReader); ok {
			// A protection read that cannot reach GitHub is waited out here rather
			// than turned into a hold (forgewait.go): a hold blocks the item and
			// reports it, which is the run ended for a network outage.
			waiting = &gitHubWaitingQueueReader{run: a, inner: reader}
			forge = waiting
		}
	}
	return queuemode.Admitter{
		Queue: p.MergeQueue, Forge: forge, Now: p.clock().Now,
		Harness: queuemode.Harness{PullRequests: publishing, CheckConfiguration: runstate.NewMergeQueueCheckConfiguration(p.Config.Checks).Digest},
	}, waiting, nil
}

// queueAdmission is this run's admission to its target's queue, short of the
// approved head, which is the commit made at admission.
func (a *activeRun) queueAdmission() runstate.MergeQueueAdmission {
	p := a.pipeline
	publication := ""
	if a.state.PullRequest != nil {
		publication = a.state.PullRequest.URL
	}
	return runstate.MergeQueueAdmission{
		Key:        runstate.MergeQueueKey{Repository: nonEmpty(a.state.RepositoryID, string(p.Config.Product.ID)), TargetBranch: a.worktree.TargetBranch},
		WorkItemID: a.state.WorkItemID, RunID: a.state.RunID,
		WorkItemTitle:     oneline.Fold(strings.TrimSpace(nonEmpty(a.item.Title, a.state.WorkItemID)), runstate.MaxMergeQueueTextBytes),
		Publication:       publication,
		IntegrationPolicy: string(p.Config.Approvals.Integration),
	}
}

// wholeCheckOwedHere is why a change whose run left its whole check to the
// harness's merge queue (checkCandidateWhole) is to be checked whole here
// after all, and empty where the queue will check it:
//
//   - the switch has been turned off since, so the run promotes the change
//     itself;
//   - admission chose the forge's own merge queue for it (queueElsewhere),
//     which lands a commit this harness never checks.
//
// A change the queue holds, or whose target's protection GitHub refused to
// say, is not admitted at all, so nothing is owed yet: it is asked again when
// the hold is lifted and the change taken up.
func (a *activeRun) wholeCheckOwedHere() string {
	switch {
	case !a.queueChecksCandidateWhole():
		return "the merge queue was switched off after the change was left to it, so this run promotes the change itself"
	case a.queueElsewhere == runstate.MergeQueueForge:
		return "the change was to be admitted to the forge's own merge queue, which lands a commit this harness does not check"
	}
	return ""
}

// cutOffByRestart reports a hold that stands only on a reading of the target's
// protection that the run's own stop for a restart cut off: a move onto a new
// build, or the process carrying the run being asked to stop. That reading did
// not fail; it was not let finish, and it says nothing about the protection. So
// it is not a hold. Nothing is blocked, recorded as the queue's refusal, or
// reported, and the run is ended on the restart, which leaves it at its
// promotion for the session that comes back to read the protection again and
// admit the change on that reading (pauseForRedeploy). Before this, the hold
// blocked the item on the way to that pause, and the session that came back
// refused to continue a run whose item read blocked, while the look that takes
// held changes up (mergequeueheld.go) never saw it, because a paused run
// records no stop of the queue's.
func cutOffByRestart(ctx context.Context, hold queuemode.Hold) (error, bool) {
	if hold.ReadFailed == nil {
		return nil, false
	}
	drained, restarting := drainedForRedeploy(ctx)
	if !restarting {
		return nil, false
	}
	// Joined, so the error the run ends on carries both the stop and the
	// reading it cut off.
	return errors.Join(drained, fmt.Errorf("reading the target branch's protection rules to admit the change to the merge queue: %v", hold.ReadFailed)), true
}

// ErrMergeQueueHeld is what a run stopped because its approved change could
// not be admitted to the merge queue unwraps to. integrationStopCauseOf reads
// it as CauseMergeQueueHeld, which is what makes the stop one the harness
// resumes on its own with the approval standing.
var ErrMergeQueueHeld = errors.New("the approved change is held from the merge queue")

// holdFromMergeQueue ends the run holding its approved change at the
// promotion: the item is blocked naming the setting that holds it, and the
// stop is recorded as the environment's, so it charges nothing and counts
// toward no brake. The queue's refusal record is what files the one report:
// a refusal already standing for this queue was reported when it was first
// found, and this change is only added to what it holds.
func (a *activeRun) holdFromMergeQueue(ctx context.Context, key runstate.MergeQueueKey, hold queuemode.Hold) (Outcome, bool, error) {
	p := a.pipeline
	requirement := strings.TrimSpace(hold.Requirement)
	says := fmt.Sprintf("The merge queue is switched on (execution.merge_queue), and this approved change is held rather than admitted to the queue for %s: %s What would let it be admitted: %s. It is not merged the way changes merge with the queue off, because the switch chose the queue; the harness admits it by itself, in the order the held changes were approved, at the first reading that finds the forge's merge queue no longer required, or integrates it the old way once execution.merge_queue is turned off.",
		key.TargetBranch, strings.TrimSuffix(requirement, ".")+".", strings.TrimSuffix(strings.TrimSpace(hold.Step), "."))
	if hold.PersonOnly != nil {
		says += " That is a repository setting or a login only a person can change; the harness changes no repository setting."
	}
	a.outcome.MergeQueueRefused = says
	if _, standing, err := p.MergeQueue.Refusal(key); err == nil && !standing {
		if err := p.MergeQueue.RecordRefusal(ctx, key, runstate.MergeQueueRefusal{
			At: p.clock().Now(), WorkItemID: a.state.WorkItemID, RunID: a.state.RunID,
			Requirement: oneline.Fold(requirement, runstate.MaxMergeQueueTextBytes),
			Step:        oneline.Fold(strings.TrimSpace(hold.Step), runstate.MaxMergeQueueTextBytes),
			PersonOnly:  hold.PersonOnly != nil,
		}); err == nil {
			a.reportMergeQueueHeld(key, says, hold)
		}
	}
	held := fmt.Errorf("%w: %s", ErrMergeQueueHeld, oneline.Fold(requirement, runstate.MaxEnvironmentalDetailBytes/2))
	if err := a.block(says); err != nil {
		outcome, err := a.endPromotion(ctx, stoppedBy(runstate.StopIntegration, withFailedRecord(held, fmt.Errorf("record the merge queue hold as a blocker: %w", err))))
		return outcome, true, err
	}
	outcome, err := a.endPromotion(ctx, stoppedBy(runstate.StopIntegration, held))
	return outcome, true, err
}

// reportMergeQueueHeld files the harness's one report of a queue it holds
// changes out of. It is a warning: nothing is lost and nothing lands wrongly,
// but approved work stops reaching the target until the condition clears. It
// is addressed to nobody where only a person can clear it, and to the
// development manager where what failed was a reading.
func (a *activeRun) reportMergeQueueHeld(key runstate.MergeQueueKey, says string, hold queuemode.Hold) {
	p := a.pipeline
	if p.Reports == nil {
		return
	}
	entry := report.Entry{Severity: report.SeverityWarning, Message: oneline.Fold(fmt.Sprintf(
		"Approved changes into %s are held out of the merge queue, starting with %s. %s", key.TargetBranch, a.state.WorkItemID, says), report.MaxMessageBytes)}
	if hold.PersonOnly == nil {
		entry.For = domain.RoleDevelopmentManager
	}
	collected, err := report.Collect([]report.Entry{entry}, report.Attribution{
		Role: report.HarnessReporter, RunID: a.state.RunID, WorkItemID: a.state.WorkItemID, Build: a.state.Build,
		ProductID: p.Config.Product.ID, RepositoryID: string(p.Config.Product.RepositoryID),
	}, p.clock().Now())
	if err != nil {
		a.noteReportProblem(report.HarnessReporter, err)
		return
	}
	for _, reported := range collected {
		if err := p.Reports.Append(reported); err != nil {
			a.noteReportProblem(report.HarnessReporter, err)
			continue
		}
		a.outcome.Reports = append(a.outcome.Reports, reported)
	}
}

// queueAdmissionNoteMarker is the part of the admission note below that names
// the entry, the same in both of its wordings. The note is written as the run
// ends, so a settlement made when the queue later lands the change finds it in
// the item's notes as the point the run ended (releasedAfterRunEnded).
func queueAdmissionNoteMarker(targetBranch string, order uint64) string {
	return fmt.Sprintf("merge queue for %s as entry %d (", targetBranch, order)
}

// completeQueued ends a run whose change the queue has taken. The admission is
// on the run's record before anything else is written, so a process that dies
// after it finds the run's change in the queue rather than admitting it again;
// a repeated admission of the same head is the same entry anyway.
func (a *activeRun) completeQueued(ctx context.Context, entry runstate.MergeQueueEntry) (Outcome, error) {
	p := a.pipeline
	admitted := entry.AdmissionRecord()
	a.state.MergeQueue = &admitted
	a.outcome.MergeQueue = &admitted
	a.state.UpdatedAt = p.clock().Now()
	if err := p.Store.Save(a.state); err != nil {
		return a.leftInFlightForQueue(entry, fmt.Errorf("record the merge queue admission: %w", err))
	}
	// The queue owns the entry from here, and may record on the run while this
	// process waits on the tracker, so every retry from now on is written as a
	// narrow update on the record as stored.
	a.narrowRetries = true
	// The run ends before the tracker is written to rather than after. Its work
	// is done once the queue holds its change, and a run still in flight holds
	// a developer slot (runstate.State.HoldsDeveloperSlot): ending it after the
	// note and the price kept a slot counted taken for as long as a slow
	// tracker took to answer both, with nothing working in it. The ending is a
	// narrow update of the run as stored, because the queue may already have
	// recorded on it — its landing, or a transfer.
	ended, err := p.Store.Update(ctx, a.state.RunID, runstate.QueuedRunCompleted{At: p.clock().Now()})
	if err != nil {
		return a.leftInFlightForQueue(entry, fmt.Errorf("save the run its change was queued by: %w", err))
	}
	a.state = ended
	notes := fmt.Sprintf("Approved and admitted to the %s%s queue), at %s. %s The queue builds a candidate from %s as it then stands with this change merged onto it, runs the configured checks on it, has an independent reviewer approve it, and lands exactly that candidate; this item is settled when it lands, or the change is handed back to this run if the candidate fails on the change.",
		queueAdmissionNoteMarker(entry.TargetBranch, entry.Order), modeName(entry.Mode), shortCommit(entry.ApprovedHead), entry.ModeEvidence.Explanation, entry.TargetBranch)
	if entry.ResolvedHead != "" {
		notes = fmt.Sprintf("Admitted to the %s%s queue), at resolved head %s, on the approval of head %s, which it resolves a conflict of. No reviewer has approved the resolved head: the harness compared it with Git's own merge of the approved head onto %s and found %s, so it rejoined without a review of its own. The queue builds a candidate from %s as it then stands with the resolved head merged onto it, runs the configured checks on it, and has an independent reviewer who wrote none of it review the whole candidate, shown the conflicts and how each was resolved; it lands exactly that candidate only if that review approves it, and the change is handed back to this run otherwise.",
			queueAdmissionNoteMarker(entry.TargetBranch, entry.Order), modeName(entry.Mode), shortCommit(entry.ResolvedHead), shortCommit(entry.ApprovedHead), shortCommit(entry.Resolution.TargetCommit),
			comparedSays(a.state.ConflictResolution), entry.TargetBranch)
	}
	// The checks before review were narrowed and this run did not run them again
	// over the whole module, because the queue does that on the candidate it
	// lands (checkCandidateWhole); the item says so, and the run's record names
	// the queue's run once it lands.
	if passed := a.state.ChecksPassed; passed != nil && passed.Narrowed != "" && passed.WholeLeftToQueue {
		notes += fmt.Sprintf(" The checks before review ran over %s only, and this run did not run the configured checks again over the whole module: the queue does that on the candidate it lands, and lands it only if every one of them passed there. The run's record names that check of the candidate once the change lands.", passed.Narrowed)
	}
	// The note records what the queue already holds, so a tracker that will not
	// take it never stops the run: it is tried with backoff, and left owed on
	// the run's record for reconciliation where it still is not written
	// (mergequeuenote.go).
	a.noteQueueAdmission(ctx, notes)
	a.recordPrice()
	a.outcome.Status = runstate.StatusSucceeded
	a.outcome.Phase = a.state.Phase
	return a.outcome, nil
}

// leftInFlightForQueue is how completeQueued ends when the run's own record
// will not take the admission or the ending after it. The queue already holds
// the change as entry, and only the queue ends the entry — by landing it,
// handing it back or withdrawing it — so the run is not ended as failed here:
// a failed run whose change then lands reads as a failure that was not one, and
// puts a stop on the development manager's list for a change still waiting.
// Nothing more is written; the run is left in flight at its integrating phase,
// and the next sweep, holding the run's lease, finds the entry standing and
// ends the run waiting on the queue as this process would have
// (settleMergeQueueWait, and adoptUnrecordedAdmission where the record never
// took the admission).
func (a *activeRun) leftInFlightForQueue(entry runstate.MergeQueueEntry, cause error) (Outcome, error) {
	admitted := entry.AdmissionRecord()
	a.outcome.MergeQueue = &admitted
	a.outcome.Phase = a.state.Phase
	return a.outcome, fmt.Errorf("the %s merge queue for %s holds the approved change as entry %d, so the run is not ended as failed; it is left in flight for the next sweep to end it waiting on the queue: %w",
		modeName(entry.Mode), entry.TargetBranch, entry.Order, cause)
}
