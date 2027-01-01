# internal/orchestrator — code map

Read this before paging through `pipeline.go` or `schedule.go`, both very
large. It names symbols, not line numbers; find them
with `rg -n 'func \(a \*activeRun\) verify\b' internal/orchestrator`.

## What the package does

It runs one work item from claim to closure, and decides what runs next.

- `pipeline.go` is one run: claim the item, cut a worktree, invoke the
  developer, put the change through path checks, self-verification and the
  configured checks, get an independent review, hand failures back to the
  developer within a budget, promote the approved change onto the target
  branch, record the outcome on the item, and clean up. Every way a run can
  stop or pause is decided here too.
- `schedule.go` is the watch loop: which ready items to start, how many at
  once, when to fire recurring role passes, when to stop starting work.
- The other files are the things that act on runs that already stopped:
  continuing them, re-running them, docketing them for the development
  manager, reconciling what they left behind, and the recurring role passes.

The durable run record is `runstate.State` (in `internal/runstate`); the
pipeline reads and writes it through the `StateStore` interface. Most "what
field holds X" questions are answered in `internal/runstate/state.go`.

## Map of pipeline.go, in file order

1. **Interfaces the pipeline is built from.** `WorkTracker`, `Pricer`,
   `WorktreeManager` (includes `ContentIdentity`), `PullRequests`,
   `ChangeReviewer`, `StateStore`, `CheckRunner`, `LandingCheckouts`,
   `WorkFiler`, `Directives`, `OperatorHolds`, `IntakeHolds`.
2. **`Pipeline` struct** — every dependency and setting a run uses
   (`Config`, `Tracker`, `Store`, `Worktrees`, `Reviewer`, `Docket`, ...).
   Account choice: `AccountChooser`, `chooseAccount`, `reserveRun`
   (records model, effort and account on the new run), `accountFor`.
3. **Result types.** `Preservation` (what is left of a failed run's branch and
   worktree), `Outcome` (what `Run` returns; mirrors much of `runstate.State`),
   `ExistingRunError`, `EnvironmentRefusedError` / `refusedByEnvironment`.
4. **Starting a run.** `Pipeline.Run` — the whole start sequence, in order:
   `validateDispatch`, `operatorHold`, `resolvePublishingAtStart` (`resolvePublishing`,
   asking again a login check GitHub did not answer, `publish.go`), `readWorkItem`,
   `pausingDirectives`, `blockingDependencies` (an item that waits gives a
   workerless run in flight a durable wait, `waitInFlightOnDependencies`), `Store.Adopt` (resume an
   in-flight run via `resumeRun`, or refuse with `ExistingRunError`),
   `holdIntake`, `MayStart` (the one decision on what may start under the epics
   the operator named, asked of every selection, the operator's own included;
   `namedepics.go`), `PieceTexts.refuse` (a piece that joined a named epic starts
   no run on a text nobody decided is inside it; asked again of an adopted run in
   `waitForEpic` and before every developer session in `holdForPieceText`,
   `epicwait.go`), `refuseNeedsDesign` (an item labelled needs-design is refused
   for every selection but the operator's, `NeedsDesignError`, and an operator's
   run records the override), `refuseSubstitutedHandback`, `validateReadyItem`,
   `refuseUngrantedCondition`, `loadInvariants`, `Worktrees.ValidateReady`,
   `requireBackendReady`, `requireLaunchSettings`, `reserveRun`, `beginDeliveryTrial`, `claim`,
   `fetchTarget` (the target fetched under its promotion lease just before the
   worktree is cut, `startingtarget.go`), `Worktrees.Create`,
   `recordStartingTarget`, `liftPreserved`, `prepareScratch`,
   `installBeforeDeveloper` (the project's declared install steps, run in the
   worktree with the package cache under the state directory and each run of a
   step recorded on the run, `install.go`; a failure is sorted by
   `installSorted` and held by `blockOnInstall`), then `develop` and
   `verifyReviewAndFinish`. `installWhereDue` runs a step again wherever it
   is due (`installDue`): at the top of `develop`, before `verify` runs its
   checks (a step the change broke is handed back as a failing check,
   `installChangeFailure`), and before `runLandingChecks`; the merge queue's
   checks run it through `MergeQueueWorker.installWhereDue`
   (`mergequeueinstall.go`).
5. **Continuing a run.** `Pipeline.Continue` (re-enter one named run;
   `ContinuationMismatchError`), `reclaimSlot` (a paused run asks the
   checkout, `refuseUnreadyResume`, before it takes its slot back; every other
   path that makes a run live asks `checkoutReadyToTakeUp` before
   `ReserveLive`), `takeUp` (`takeup.go`: `Run` and `Continue` take a
   waiting run up through it, and a refusal before the run is under way puts
   its wait back, giving the slot back at once, `giveSlotBack`; the steps
   `resumeRun` takes before the run is under way are bounded by
   `Pipeline.TakeUpLimit`, ten minutes by default, past which the take-up is
   ended as `TakeUpTimeoutError` with the run's work kept), `resumeRun` (picks the step
   to resume at from the record, and only once the run is under way writes the
   note telling its item a run paused on its dependencies is going again,
   `recordDependencyContinued`), `resumedDeveloperPrompt`, and the predicates
   that read a record: `handedBackRepair`, `owesVerification`,
   `resumesAnExistingChange`, `continuableStall`, `stallResumesPastTheAttempt`,
   `owedARepair`, `refuseSubstitutedHandback`.
6. **`activeRun` struct** — one run in progress (state, outcome, worktree,
   context). Invariant delivery: `deliveredInvariants`, `reviewedInvariants`,
   `workItemEvidence`, `grantEvidence`, `refuseProviderGrant`.
7. **The gate.** `verifyReviewAndFinish` → `repairLoop` → `promoteApproved` →
   `integrate` → `finish`. An approved change with no file differences from
   its base is neither queued nor promoted: `admitToMergeQueue` and
   `promoteApproved` hand it to `completeUnchanged` (`approvedunchanged.go`),
   which ends the run complete and closes the item, or puts it back open
   where the landing or an evidence approval says. Promotion races: `contendedIntegration`,
   `prepareIntegrationRetry`, `lostRacesBeforeGivingBackTheSlot` and
   `blockOnLostRaces` (a run that keeps losing gives back its slot with its
   work kept), `replayOntoTarget` (a replay the harness stopped on its time
   limit is asked again, `replayKilledRetries` times, on a doubled limit),
   `recordRebase`, `continueOnRebaseConflict`,
   `moveOntoTargetForRepair`, `reconcile` (each of the first three conflicts at
   landing, one of the run's reconciliation attempts, numbered on its record by
   `runstate.State.UseReconciliation`, charging no repair attempt and made in a
   new developer session; a fourth stops the run, whose prompt and author records are
   `conflictresolution.go`; a resolution confined to the conflicting files
   rejoins the merge queue with no review of its own, through
   `rejoinsUnreviewed` in `repairLoop` and `admitConfined` at the top of
   `promoteApproved`, both in `confinedresolution.go`), `noteReplay`
   and `judgeReplay` (what each lost landing's replay made of the change; a
   clean one is not counted, `runstate`'s `landingattempts.go`),
   `recordReplayConflict` (also records the hand-back,
   `runstate`'s `conflicthandback.go`, which `spendAttribution` charges the
   attempt and its reviews to), `blockOnRebaseConflict`, `blockOnDivergedTarget`,
   `blockOnPromotedDivergence`. Budget: `repairBudget`, `repair`,
   `chargeReplayStop`, `blockOnChargedReplay`.
8. **Repair inputs and budget-spent stops.** `recordCheckFailure`,
   `reviewBeforeCheck`, `recordPathRefusal`, `blockOnUnresolvedFindings`, `blockOnFailingCheck`,
   `blockOnRefusedPaths`, `verifyHandback`, `blockOnMissingPreservedChange`,
   `block` (writes the blocker on the item). A recorded commit whose history
   the harness refuses as not its own is held by `holdOnForeignHistory` in
   `harnesshistory.go`, reached from `stop`, charging nothing.
9. **Environment-caused stops.** `recordEnvironmentalRefusal`,
   `settleEnvironmentalRound`, `roundDelivered`, `environmentalCauseOf`,
   `integrationStopCauseOf`, `recordIntegrationStop`,
   `refuseDispatchEnvironmentally`, `stepCauseOf`, `withFailedRecord`.
10. **Developer invocation.** `develop` (one attempt plus relaunches and
    waits), `attemptDevelopment` (the metered backend call),
    `recordDevelopment`, `developerFailure` / `sessionLastLines` (what a
    failed attempt is recorded as ending on), `carrySession`, `mayRelaunch`,
    `diedTransiently`,
    `recordRelaunch`, `blockOnSpentRelaunchBudget`, `account`,
    `developerModel`, `developerEffort`. A developer holding an MCP tool is
    told of the `yoyodyne-mcp` block (`withMCPContract`); a run of an item
    started from an intake message holds none (`newDeveloperAsks`), and a clean reply
    ending in one is carried out through `Pipeline.MCP` and the same session
    resumed within the attempt rather than read as the account (`carryOutAsk`,
    `mcpask.go`); a turn that also left background work running is sent back
    for that first.
11. **Provider refusals and pauses.** `refusedForUsageLimit`,
    `refusedForServerOverload`, `providerStopReason`, `providerStop`,
    `recordProviderStop`, `stoppedProviderIsResumable`, `pauseForUsageLimit`,
    `pauseForServerOverload`, `awaitRecordedUsageLimit`, `waitForProbe`,
    `releasedByOperator`, `blockOnUsageLimit`, `stopOnUsageWindow`,
    `usageWindowStop`, `usageLimitPause`, `pausedForUsageLimit`.
12. **Directive, dependency, tracker and operator holds.** For each:
    `holdFor…`, `record…Pause`, `clear…Pause`, a pause error type, and a
    `pausedFor…` predicate — `directivePause`, `dependencyPause`,
    `trackerPause`, `operatorHoldPause`. Also `operatorHold`, `holdWorkItem`,
    `holdIntake`, `stopRequested` / `operatorStop`, `holdForOperator`. How a
    stop reaches a run that is working is `promptstop.go`: `watchForStop`
    cuts a developer attempt or check stage short once a stop has waited
    `runstate.StopTakesEffectWithin`, and `honorStop` keeps a change whose
    checks already passed for its review, recording the stop as late. A stop
    answered that way carries no weight for the rest of the attempt
    (`answeredLate`; the whole check of the merge candidate in
    `checkCandidateWhole` and a watch that starts with the checks passed never
    cut short), and counts again only at the next developer attempt
    (`stopRequestedAtNewAttempt`); the sweep does the same for a run no process holds
    (`recordLateStopOnUnheldRun`, asked from `Reconciler.settle` before
    `settleStopRequest`).
13. **Checks.** `verify` (path gate, review-bound gate — `gateReviewBound`
    and `blockOnReviewBound` in `reviewbound.go` — self-verification gate,
    configured checks, then `testEnvironmentsAtSubmittedHead` in
    `environmenttests.go`: each passing environment's test at the submitted
    head (`runstate.State.SubmittedHead`, the base commit for a change that
    changed nothing), a failure handed back as a `checkFailure`,
    `environmentTestsBeforeReview`, which `checkRound` asks last so no review
    starts while a result is owed, and the reviewer's account of each result
    with its command, followed by each check before the developer's turn
    with the end of what it printed, `describeEnvironmentEvidence`; the checks before
    the developer's turn and `runEnvironmentCommand`, which both run through,
    are `environments.go`), `integrationEarned` (reads the record, compares
    `ContentIdentity`), `closeCheckStage`, `scaleCheckStage`,
    `checkStageTimeout`, `checkLimit` and `checkTimeout` (each check's own
    limit, scaled and capped), `checkTimedOut` (a check unfinished at its own
    limit), `checkStopSays` (how every check that ran out of time is said: what it
    ran for and the limit that stopped it), `landingCheckTimeout`, `gateProtectedPaths`,
    `pathRefusal`, `checkFailure`. A stage that ends on a failure confined to
    tests the change does not touch runs those tests once more before any
    repair attempt is spent (`rerunUntouched` in `untouchedrerun.go`, decided by
    `checks.PlanUntouchedRerun` and recorded as `runstate.UntouchedRerun` before
    it starts); tests that fail again are run once on the base commit in a
    checkout made and removed for it (`settleOnBase` in `untouchedbase.go`),
    which hands the developer both failures where they pass there and stops the
    run as `runstate.StopBaseFailing` with a warning report per test where they
    fail there too (`blockOnBaseFailing`); the reviewer is shown each test that failed and then passed
    (`describeUntouchedReruns`), and `checkCandidateWhole` checks the merge
    candidate whole after one (`untouchedRerunPassedBeforeReview`). A stage every check of which could not run
    stops the run instead of earning evidence (`noCheckVerified`,
    `blockOnNoCheckRan` in `nocheckran.go`), and the scheduler then holds new
    work (`machineChecksHold`, same file): where `followups.go` recognises the
    cause it waits on a follow-up whose check the check runner
    (`internal/followup/checkrun`) re-checks at the top of every poll
    (`followUpRound`), and otherwise until a probe run. Which checks a stage runs for a run
    taken up again at its checks (`ResumeAtChecks`), whatever stopped it, at
    its checks or at its review, is `keepChecks` in `keptchecks.go`: checks
    that already passed on the same change keep their results, from
    `runstate.KeptChecks` where the stage was stopped part-way and from
    `runstate.ChecksPassed` where it had passed whole (`passedStageAsKept`),
    and `keepPassed` records each check as it passes. The evidence a
    passing stage writes keeps each check as it ended, with the closing lines
    of what it printed (`recordChecks` in
    `reviewedchecks.go`, onto `runstate.ChecksPassed.Ran`), and a review made
    by a later process than the one that ran the checks, such as after the
    wait for the forge's checks, is handed that record
    (`reviewedRecordedChecks`, same file) rather than told no check ran. The merge
    queue does the same for a candidate's checks: each passed check is written
    onto the generation as it passes, `setAside` keeps them on the
    interruption, and `keptQueueChecks` (`mergequeueworker.go`) has the next
    attempt on the same generation run only the others. A heavy check
    (`execution.heavy_checks`) waits for a place among the machine's before it
    launches: `HeavyCheckPermits` and `heavyCheckPriority` in
    `heavychecks.go` are what `verify`, `runLandingChecks` and the merge queue
    worker ask through, and the record of places is `runstate`'s
    `heavycheck.go`. Below `execution.disk_hold_free_gib` the scheduler
    holds new work for low disk space (`diskHold` in `diskhold.go`): the hold
    is its follow-up, stands while that is open, and gives no heavy check a
    place while it does (`DiskHoldPermits`, same file as `HeavyCheckPermits`).
    While the state is being moved to the new home (`runstate.MovingStore`,
    `moving.json`), a pull starts nothing at all, read through
    `movingUnderway` in `moving.go` ahead of every step that starts a run,
    re-run, pass, merge queue pass, delivery or wakeup, and records the move
    as a rule keeping work out of its free slots; a merge queue pass that
    ends waiting reads the same record before it goes round again
    (`mergeQueuePasses.work`) and ends instead; no recurring pass is
    started between the pull's steps meanwhile, and `Trigger.Start`, `Trigger.Summon` and
    `Corrector.Start` refuse on their own (`RecurringStart.Moving`,
    `CorrectionStart.Moving`).
14. **Promotion and landing.** `integrate`, `finish`, `runLandingChecks`,
    `leaseLanding`, `fileRedLanding`, `nameUnreadingParts`.
    A hold an outside tool placed on landing on the target
    (`runstate.LandingHold`, `yoyo landing hold`) is read in `landinghold.go`
    under the promotion lease just before the guarded change: `integrate` lets
    the lease go and waits in probes (`awaitLandingHold`) with its evidence
    kept, the merge queue's `fresh` refuses, and `armRecoveredMerge` and
    `Rearmer.repeat` stop before asking the forge.
15. **Endings.** `complete` (outcome notes, close, price, terminal record;
    a change that lands with environments still to be checked leaves its item
    open and parked and is put on the development manager's list, and a re-run
    of it checks only those at the target's head before any developer turn,
    `recheckLeftEnvironments`, and closes the item with none where they pass,
    `completeEnvironmentsConfirmed`, all in `environmentsleft.go`),
    `cleanUp`, `stop` (routes a stop to a pause or an ending), `escalate`,
    `pause`, `pauseForProviderStop`, `pauseForDirective`,
    `pauseForDependency`, `pauseForTracker`, `pauseForOperatorHold`, `fail`
    (terminal failure, failure notes, docket entry),
    `recordEndingAfterRefusedSave`, `recordPrice`.
16. **Bookkeeping.** `sink` (events), `recordWorktree`, `liftPreserved`
    (a start from the target without the kept change is recorded as
    `runstate.State.LiftSkipped` and told to the item by `recordLiftSkipped`;
    the docket entry reads it back through `liftSkippedOf` in `triage.go`),
    `prepareScratch`, `verifyPreservation`, `recordChanges`,
    `recordHarnessCommit`, `reportCompletionRecordingFailure`,
    `reportOutstandingCleanup`.
17. **Review.** `reviewChange` (waits and relaunches around one review, and
    asks once more in the reviewer's own session after a reply
    `unsettledReply` cannot settle a verdict from, or in a fresh one when the
    provider refuses that resume — `review.ResumeRefusedError`),
    `attemptReview` (builds `review.Request`, calls `Reviewer.Review`,
    records the verdict), `recordReviewVerdict`, `reviewedContext`,
    `developerSummaryForReview`, `reviewedMCPCalls` (the MCP call records of
    the run, `mcpask.go`), `clearReviewEvidence`, `carryReviewEvidence`,
    `durableFindings` / `reportedFindings`, and the resume predicates
    `resumableRepair`, `continuedAtCheckStage`, `resumableIntegration`.
18. **Stop classes.** `phaseError`, `classifiedStop`, `stoppedBy`,
    `classifyStop`, `recordedStopIn`, `stopRequestClass`, `failureStatus`.
19. **Validation and agent lookup.** `validate`, `validateReviewPolicy`,
    `validateIndependentInvocations`, `developer`, `reviewer`,
    `runsOnCompiledAdapter`, `validateWorkItem`,
    `blockingDependencies`.
20. **Prompts.** `developerContract` / `developerContractTemplate`,
    `developerPrompt`, `repairPrompt`, `pathRefusalRepairPrompt`,
    `checkRepairPrompt`, `replayConflictRepairPrompt`,
    `accountPrompt`, `boundedCheckOutput`. The prompt of the session that
    resolves a handed-back conflict is `conflictResolutionPrompt`, in
    `conflictresolution.go`.
21. **Notes written on the work item.** `renderOutcomeNotes` (success),
    `renderFailureNotes` + `renderPreservationNotes` (failure), one
    `render…Notes` per blocker and pause, `renderReviewNotes`,
    `renderCheckNotes`, `renderCleanupNotes`, `renderLandingAttemptNotes`
    (the reconciliation attempt and each lost landing, in the summary and the
    landing stops), `integrationMessage`. A run
    that stops while landing ends its blocker and its failure note on the
    step it stopped at and what the forge said there: `integrate`,
    `publishIntegration` and `prepareIntegrationRetry` record the step with
    `landingAt`, and `renderLandingStop` in `landingstop.go` writes the line.

## Questions developer runs keep asking

### Where does a run wait for CI?

`cichecks.go`. With `execution.ci_checks.enabled`, `repairLoop` calls
`checkRound` instead of `verify`: `verify` over `shortLocalChecks`, then
`pushAndWait` records `runstate.CIWait` and parks the run with `ciWaitPause`
(`pauseForCIWait`), which holds no developer slot. A pull's
`nextContinuations` asks `ForgeCIWaits` whether the forge has decided
(`readCIWait`, which also records the decision on the run as
`runstate.CIWait.Decided`; `recordCIDecisions` does the same for a pull that
continues nothing) and continues the run. A continuation `resumeRun` refuses
after `reclaimSlot` took the slot back, such as an item that does not read in
progress, is put back to waiting with the slot given back and the refusal on
its record (`refusedAfterTakeUp`, `giveBackCIWaitSlot`). `settleCIWait` then reads the forge for the recorded commit
without pushing, and either goes on to review, parks again, ends the wait
and runs the full checks (`endCIWaitWithFullChecks`), or, for a required check
that failed, reads its output and returns a `checkFailure` (`handBackCIFailure`)
that the repair loop answers with one repair round like a local failure. A log
that cannot be read is handed back all the same, with why and where it is, and
reported once for the commit (`readCIOutputs`,
`runstate.CIWaitEnd.UnreadLogReported`) rather than sending the run to the full
checks. A pull request that conflicts with its target ends the wait first
(`ciconflict.go`): `bringTargetIn` replays the change onto the target and waits
again on the new head, and a replay that conflicts goes back to the developer
through `handCIWaitConflict`. After the fallback `lateCIResult` reads the forge again for the same
commit — once the local checks pass, and from `checkCandidateWhole` before
promotion — records any answer on `runstate.CIWaitLate`, and returns a forge
failure as a `checkFailure` carrying the failing tests and the end of each
failing check's log (`lateCIFailureSays`). A push refused for what the change
carries goes back to the developer (`pushrefusal.go`, below); any other refused
push ends in `blockOnRefusedPush`.

### What happens when the forge refuses a push for what the change carries?
`pushrefusal.go`. `publishAttempt` and `pushAndWait` ask `recordRefusedPush`,
which reads the error with `recovery.ContentRefusedDetail` (GitHub's push
protection, its file size limit) and records `runstate.PushRefusal` with the
forge's words. `checkRoundChecks` hands it back first through
`refusedPushFailure`, as a `checkFailure` the repair loop charges one repair
round for, and `checkRepairPrompt` opens with `refusedPushRepairOpening`. Before
the repaired change is pushed, `rebuildPastRefusedPush` rebuilds the branch as
one commit onto `PushRefusal.Onto` (`gitworktree.Manager.RebuildOnto`), so the
refused commit is never pushed again. A run of the harness's own is not handed
back (`handsBackRefusedPush`), and pushes that replace a branch
(`republishRebase`, `publishOntoPullRequest`) and the one after a person's
approval stop as before.

### What are the developer and the reviewer told about a condition asking for a whole suite?
`wholesuites.go`. `Pipeline.suiteRuns` reads from the settings what runs on the
commit the harness makes of a change; `forDeveloper` goes in front of the work
item in every prompt that carries it (`itemForDeveloper`), and `forReviewer`
into `review.Request.WholeSuites` (`wholeSuitesForReview`).

### Where does a run move from checks to review, and back to the developer?
`repairLoop`. Each round: `holdForDirective`, `holdForDependency`, then
`verify`. A `reviewBoundRefusal` (in `reviewbound.go`) goes back to the
developer once through `repair` with `reviewBoundRepairPrompt`; a second one on
the same run, or one that finds the budget spent, ends the run through
`blockOnReviewBound`. The size check (`gateReviewBound`) also measures the
reviewer's whole copy, built by `reviewRequest` and measured by
`review.Reviewer.MeasureCopy` (`measureReviewCopy`); a copy too large because of
what does not come from the change is a `reviewCopyOutsideChange`, which ends
the run at once through `blockOnReviewCopy` with no repair spent. The merge
queue measures a candidate the same way before its checks
(`candidateCopyTooLarge`, over `candidateReviewRequest`, in
`mergequeueworker.go`) and hands one too large back. A
`pathRefusal`, `missingVerification` (in `selfcheck.go`) or `checkFailure` goes
back to the developer through `repair` with the matching prompt; any other
`verify` error ends the run. When `verify` passes,
`reviewChange` runs. Approve goes to `checkCandidateWhole`, which, where the
checks were narrowed to the packages the change touches, runs them again over
the merge candidate told the whole module (`verifyCandidate`) and hands a
`checkFailure` back like any other — except with the merge queue on
(`queueChecksCandidateWhole`), where it only marks the evidence
`WholeLeftToQueue`. Admission takes such a change only into the harness's own
queue (`queuemode.Admitter.Only`); where it would choose the forge's
(`queueElsewhere`), or the switch was turned off since, `promoteApproved` has
`checkCandidateWhole` run the pass first, saying why (`wholeCheckOwedHere`,
`wholeHereBecause`), and admits again. The queue checks such a candidate with
every check the run left to it as well as the configured ones
(`Pipeline.mergeQueueChecks`, `leftToQueue` in `mergequeuewhole.go`) and
names its check on the run as the change lands (`mergeQueueWholeBy`);
then the loop returns to
`verifyReviewAndFinish`. Escalate
returns `escalationRaised`; anything else is handed back with `repairPrompt`
until `repairBudget` is spent, then `blockOnUnresolvedFindings`. Without
automatic integration (`automatic()` false) there is no loop: `verifyCandidate`
once, then `finish`.

### What does the reviewer receive, and where is the verdict recorded?
`attemptReview` builds the `review.Request`, its evidence through
`reviewRequest`, which the size check builds it with too: diff from
`Worktrees.UnifiedChanges`, context from `reviewedContext`, invariants from
`reviewedInvariants`, the developer's summary from
`developerSummaryForReview`, the MCP calls the developer asked for from
`reviewedMCPCalls` (read from `Pipeline.MCPRecords`; nothing where it is nil),
account from `account`. It saves the verdict,
model and effort (`ReviewEffort`) on the state before returning.
`recordReviewVerdict` charges the item's triage counters.
`validateIndependentInvocations` refuses promotion if developer and reviewer
sessions are not distinct. The reviewer itself is in `internal/review`.

### Which backend, model, effort and account does an invocation use?
Chosen once, in `reserveRun` (`state.ProviderEffort` comes from
`Config.InvocationEffort` in `internal/config/effort.go`), then read back off
the record by `developerBackendFor` (`recordedbackend.go`), `developerModel`,
`developerEffort` and `account`. A run recorded on a backend other than the
configured developer's runs on `Pipeline.RecordedBackends`, or is refused with
`RecordedBackendError` before any provider call; it asks for the model its
record names (`recordedModel`), put back from the spend log by `restoreModel`
where a failed launch erased it, or is refused with `RecordedModelError`. A
launch that fails before opening a session leaves the record's model as it
was (`attemptDevelopment`). The backend
side of effort is `backend.Descriptor.InvocationEffort`
(`internal/backend/effort.go`).

A run reserved for a developer slot with an explicit endpoint pair is the
exception, and `developerrouting.go` is all of it: `pinDeveloperRouting`
(called from `Pipeline.Run` before the claim) records the slot and the pair
and puts the primary in those same fields; `develop` then opens or finds the
run's logical operation (`beginDeveloperOperation`), reserves and gates each
attempt (`prepareDeveloperAttempt`, `Pipeline.EndpointLimits` for a primary
already known to be limited), records how it ended (`finishDeveloperAttempt`),
and on a classified usage limit makes the operation's one switch
(`switchDeveloperEndpoint`), which rewrites those fields to the alternate. A
run whose process died inside one of those launches is one `Pipeline.Run`
takes up (`launchInterruptedIsResumable`, one of `resumeShapes` in
`resumable.go`), and its `develop` settles the launch first
(`reconcileLaunch`): an attempt still running there was launched by a process
that let go of the run, so it is ended with what it started
(`endUnsupervisedAttempt`) and settled as interrupted, and one that cannot be
shown stopped after two minutes stops the run as `earlier-attempt-running`,
recorded where it is decided so the round's grant is given back. The supervisor's
stop for a watch session it killed still covers such a run: it asks
`saysHowItIsContinued`, which is the same list without that one shape. The
slot comes from the scheduler on the run's context (`withDeveloperSlot`). Every
developer run records a slot, pair or none: a run started with none named on
its context, as a re-run decision starts one, takes the first free slot in the
order `developerslot.Assign` places it (`claimDeveloperSlot`,
`slotClaimOrder`), and a run taken up again whose record names no slot records
one as it is taken up (`recordTakenUpSlot`, called from `Pipeline.reclaimSlot`).
A run taken up again while another run holds the slot it records is moved to a free
slot and records it (runstate's `takeUpSlot`, reached through `AdoptWithin`,
`ReclaimSlot` and `ReserveLive`), unless it is pinned to that slot's pair, in
which case it waits for the slot. `AdoptWithin` counts the slot against the
capacity and writes the attempt taking it to the run's record before it lets go
of the reservation lock, so no reservation in another process takes the slot
before the run's first save; the lease it hands back gives the slot back, in a
write saying why, if it is let go before this process writes to the run
(runstate's `adoption.go`; `Pipeline.Run` says why with `Lease.Abandon` for a
run it cannot take up from its record). A moved run settles its sub-agent setting
afresh from the new slot (`settleSubagents`), and the move, with its reason, is
written once into its event log when it is next taken up (`recordSlotMove`).
A run that started before its project configured pairs is given the slot it
runs in and that slot's pair at its next developer invocation, a repair or a
continuation (`adoptDeveloperRouting`, called from `develop` through runstate's
`MigrateRouting`), and keeps them from then on as a run started on a pair does.
A round already under way when it is given them is recorded with its history
unknown and no switch; a repair begun since (`genuineDeveloperRound`) opens
with its own.

The reviewer has a pair of its own, turned on by enabling fallback on the
reviewer agent, and `reviewerrouting.go` is all of it. It is separate from the
developer's: a slot, a label or the developer's account never picks the
reviewer's endpoint. `attemptReview` opens or finds the logical operation that
judges the candidate commit (`beginReviewOperation`, which pins the pair with
`pinReviewerRouting`), reserves and gates the attempt
(`prepareReviewAttempt`, building the reviewer for the chosen endpoint through
`Pipeline.ReviewerFor`), and records how it ended (`finishReviewAttempt`, which
takes the result for the attempt and candidate it belongs to and refuses a
late, duplicate or other-candidate one as a verdict). `reviewChange` makes the
operation's one switch on a classified usage limit (`switchReviewEndpoint`) and
closes the operation when a verdict is counted (`completeReviewOperation`). The
review runs under the endpoint's own account, and a wait on a limit records that
account and model on the run (`UsageLimitAccount`) rather than the developer's.
The merge queue's review of a candidate uses the same pair
(`mergequeuereviewrouting.go`): the operation is the generation, its endpoint and
its one switch are kept on `MergeQueueGeneration.ReviewRouting`, and the serving
endpoint is on the review evidence. A project that does not enable fallback never
reaches any of this. With `execution.reviewer_models.shadow_merge_queue` set, `ask` also starts a
shadow review of the candidate beside the counting one (`beginShadowReview`,
settled by `shadowAsking.settle` before the generation is read again;
`mergequeueshadow.go`), and records it on `MergeQueueGeneration.ShadowReview`,
which nothing reads to decide anything.

### How is a stopped run classified, and what does the item say?
`stop` decides first whether the error is a pause (usage limit, provider stop,
directive, dependency, tracker, operator hold, redeploy drain — see
`redeploydrain.go`) or an ending (usage window, escalation, operator stop).
Everything else goes to `fail`, which records any environmental cause, sets
the stop class with `classifyStop`, writes `renderFailureNotes` to the item
via `Tracker.RecordOutcome`, and calls `Docket.RecordStoppedRun`
(`triage.go`), which writes a docket line only for a run that landed with
environments still to be checked. Every stop of a run that has a run record —
a stopped or cancelled run, a re-run that ended with no blocker, a run that
died before it took its item, an escalation — gets no line: the terminal save
marks its stop and the list works it out from the run's record
(`runstate.DocketStore.List`). A sweep that settles an ended run with a
blocker, and the merge queue's hand-back of a run that had already ended
(`MergeQueueRunHandback`), record a fresh stop where the run's current one is
not on her list (`stopsAfresh`, `reconcile.go`).
A stop for a restart onto a new build is `pauseForRedeploy` (`redeploydrain.go`),
including one that arrives because the session hosting the run was asked to
stop while moving (`hostedContext`, `stopCause`), and one that arrives because
the process carrying the run was asked to stop — `yoyo stop`, Ctrl-C, a signal
from outside — which `drainedForRedeploy` reads off the `shutdown.Stop` cause
and records with `RedeployStop.ProcessStop`; a step it cut off part-way is
named on the stop (`redeployCutOff`). A run stopped at its promotion before
its change landed is taken up there again (`redeployStoppedAtPromotion`, read by
`resumeRun` as `atPromotion`, which leaves a landing the repository already
shows to the sweep, `landedUnrecorded`), and one stopped after it landed is
left in flight for the sweep's `completeIntegrated` (`leaveLandedForSweep`,
`runstate.State.LandedBeforeRestart`); `PreserveRunsOfForcedHost`
(`forcedhost.go`) gives a killed scheduler's runs the same two answers. The commit of a developer attempt's
leftovers (`commitAttempt`) and a run's tracker write (`recoveringTrackerWrite`)
run under `finishingStep`, so a stop lets them finish first. Stop
class names are in `internal/runstate/stopclass.go`. A site marks its own
class with `stoppedBy(runstate.Stop…, err)`. A re-run the harness carried out
that then ended failed or out of time with no blocker is listed from its own
record, which names the stopped run it answers
(`runstate.State.EndedRerunWithNoBlocker`), so the development manager is asked
about it. A continuation the harness declines (`StallContinuer.refuse`,
`CheckStageContinuer.refuse`) writes its refusal on the run and leaves the stop
open on her list.

### Why is a stop counted as the environment's and not the work's?
`environmentalCauseOf` / `integrationStopCauseOf` map errors to
`runstate.EnvironmentalCause`; `recordEnvironmentalRefusal` writes it;
`settleEnvironmentalRound` decides, at the end, whether the round is given
back. `EnvironmentRefusedError` is the same idea before anything was claimed.

### What happens when the provider dies, stalls or refuses?
In `develop` (and `reviewChange` for review): a transient death
(`diedTransiently`) is relaunched while `mayRelaunch`, counted by
`recordRelaunch`, and ends in `blockOnSpentRelaunchBudget`. A harness timeout
(idle or budget) becomes `providerStop` via `recordProviderStop`; the first
such stop, idle or budget, is continued by `StallContinuer` in
`stallcontinue.go`. Usage
limits and overloads wait in `pauseForUsageLimit` / `pauseForServerOverload`;
a reset past the maximum wait ends the run through `stopOnUsageWindow`. Login
and outage refusals: `provideroutage.go`.

### Which in-flight runs does a new dispatch pick up?
`Pipeline.Run` calls `Store.Adopt` and asks `resumable` (`resumable.go`),
which checks the run against `resumeShapes`, the one list of every resumable
shape (`pausedForUsageLimit`, `pausedForDirective`, ...,
`stoppedForRedeployIsResumable`, `continuedAtCheckStage`, `resumableRepair`,
`pausedForEpic` for one that waits for its epic (`epicwait.go`),
`pausedForReadingGuard` for one whose review waits on the reading guard hold
(`readingguard.go`),
`recoveryContinuationDue` for a run the development manager asked to have
continued through `run.recover`, and `updateLostItsHost`). A new pause kind is
added there; `resumable_test.go` fails on a pause field of `runstate.State` or a
`pausedFor…` predicate the list does not account for. Anything else is
`ExistingRunError`. `resumable` is `resumeFrom`, the one decision of whether
a run resumes and from which step (`ResumeAtDevelopment`, `ResumeAtChecks`,
`ResumeAtPromotion`, named by `resumeStepOf`): it takes up the shapes above
and an approved change the integration resumer made live again at its
promotion (`resumableIntegration`). `resumeRun` goes on from the step
`resumeStepOf` names. `Pipeline.Continue`, the door used when the development
manager decided a repair (`repaircontinue.go`) or a check-stage continuation
(`checkstagecontinue.go`), and when the integration resumer promotes, asks
`resumeFrom` too, and `RecoveryContinuable` reads the same list of shapes,
so no resuming path decides for itself; `resumable_test.go` checks that the
paths reach the same step for the same record. An approved change recorded at
its checks after its merge candidate passed the whole-module check, such as one
the merge queue held, goes back to `ResumeAtPromotion`
(`runstate.State.CheckedWholeSinceApproval`, which `ApprovedAwaitingIntegration`
also reads, so the integration resumer takes a held one up). An ended run that
kept its change is not resumed, but `Run`'s next fresh start of the item lifts
that change (`keptChangeToStartFrom`, then `liftPreserved`). That lift records
when the earlier run started (`runstate.Lift.RunStartedAt`), and `liftSection`
then tells the developer, through `keptChangeWordingNote`, to check the kept
change against the item as it reads now; a decided re-run is not told this.

### Where are the content fingerprint and "checks passed" bound together?
`verify` records `ChecksPassed` with `Worktrees.ContentIdentity`, and with
`Narrowed` set where the checks were told less than the whole module;
`integrationEarned` compares it again before promotion and refuses narrowed
evidence (`ErrIntegrationUnearned`). The fingerprint itself is
`gitworktree.Manager.ContentIdentity` (`internal/gitworktree/identity.go`).

### Where is the change committed, pushed, merged, and the item closed?
`commitAttempt` and `publishAttempt` (`publish.go`, called from `develop`;
a pull request the forge would not open for a reason the harness does not
recognise stops the run with words naming the branch its change is kept on and
the development manager as the one to decide, `pullRequestNotOpened`);
`integrate` (promotion lease, fast-forward, `publishIntegration`,
`awaitMerge`); `finish` → `complete` (`Tracker.RecordOutcome`,
`Tracker.Complete`, `closeDocketWithItem`) → `cleanUp`. What the developer
claims about closure is read in `landing.go` (`arrangeUndischarged`).
Landing checks after the run: `runLandingChecks`, `fileRedLanding`.

### What is the developer told?
`developerPrompt` = `developerContract` + persona + invariants + context
bundle; an invocation given sub-agents also gets the built-in instruction after
the persona, added by `instructSubagents` in `attemptDevelopment`. Repair rounds use the `…RepairPrompt` functions; a resumed run
rebuilds its prompt with `resumedDeveloperPrompt`. Both then carry the
development manager's decision and the item as it stands (`handBackForRepair`
and `repairContext`, `repaircontext.go`), and a change the merge queue's reviewer
sent back carries every finding (`writeQueueReview`, `mergequeuefindings.go`). The
same file keeps those findings readable elsewhere: the hand-back's reason is
shortened between words and says where the whole review is (`handbackReason`),
the item's note carries each finding whole or says where the rest is
(`queueReviewNotes`), and the development manager's list takes the queue's
review over the run's own approval (`StoppedRunEntry` in
`internal/runstate/docketentry.go`, which builds every stopped-run entry from a
run record beside the docket's one listing function, `DocketStore.List`, as
`docketpublications.go` there builds every publication entry). Relevant goals and the
context bundle come from `internal/contextbundle`. The documents covering the
code an item names (`itemCovering`) or a change touches (`changeCovering`,
for `reviewedContext`) are chosen in `coveringdocuments.go`, and so is what
each was found to contradict (`coveringContradictions`),
which a developer's briefing quotes under it.

## Sibling files these questions lead to

This table is not a list of every file, and a change that adds a file does not
add a row: two changes that each did so conflicted here. Start from a file's
own leading comment, or `ls internal/orchestrator`, for one not named below.
`TestReadmeNamesOnlyFilesThatExist` and `TestReadmeNamesOnlySymbolsThatExist`
fail when this file names a file or a Go identifier that no longer exists, so
keep it to names and leave out sizes and counts.

| File | What it holds |
|---|---|
| `invocations.go` | `activeRun.invocationRecorder`: where a developer invocation keeps what it is sent before the provider starts (the record itself is `runstate.InvocationStore`; the stop when it cannot be written is in `develop`) |
| `schedule.go` | `Scheduler.Schedule` (one watch poll; the top of each look takes every run that has handed back off the session's own count (`startsHandedBack` notes them), so a paused run whose checks have passed is offered a slot before fresh work), `Pull`, `Starter`, `Scheduler.host` (starts a run), `Scheduler.fire` (recurring passes), `Scheduler.brake` (the hold on new work after a run of blocked runs; its one start goes to a decided recovery of its own test run first, `testRunRecovery`), passed-over reasons (`passedOverReason`), redeploy drain bookkeeping (`redeployDrain`, `redeployDrain.foundInPull`, a drain the session's own timer began inside the pull under way, which then starts nothing more; `movewatch.go` holds that timer, `moveWatch` and `Scheduler.watchForMove`, which looks about once a minute whether a move onto a newly installed build is due, and the loop's `noticeMove` begins the drain from what it found; and `redeployDrain.paused`, the moment a move's restart began holding work back and what began it (a declined start, a pass not started, or a run stopped), which `redeployDrain.pulling` clears whenever a pull goes on into its free seats or finds every seat taken, except for a run stopped for the move, which stays held (`redeployDrain.held`), so a move's held time covers only what was held back and the restart; `redeployDrain.declinesDeveloperStarts`, asked again against the clock before every start a pull makes, so a pull slower than the bound starts nothing past it, and which declines nothing while the restart waits for a promotion, a document landing, or a running check, a merge queue candidate's (`redeployDrain.waitingOnQueue`) or one inside the session's own runs); `redeployDrain.declinesPasses`, the same test asked before every recurring pass a draining session would start (asked in `Scheduler.Schedule`), except that it still declines while only a check inside one of the session's own runs is waited for; `stopPassesForRestart`, which names on `ScheduleDrain.PassesStopped` every pass the restart cuts off; and `ScheduleDrain.LateSays`, the restart's account of how long after its bound it came and what it waited for, what a pull leaves out of the busy developer slots (`workersGone`; `slotlessStarts`: decided recoveries fired with no slot free, `Started.slotless`, left out until their run is on record; and `stalledStarts`: the session's own starts with no run on record past `countedGrace`, at most as many as there are slots); `idlestarts.go` leaves out the session's own starts whose run is recorded waiting (whether or not the session has taken its ending back yet) or has ended while its process still finishes (`idleStarts`, reading the item's latest run through `ScheduleRunHistory`); `ownslotcount.go` leaves out, and logs naming the run and the work item, the session's own starts whose own run the records say holds no slot — one taken up again that has since ended, entered the merge queue or gone back to waiting on GitHub's checks, one whose run taken up when the start was made (`Started.tookUp`) has completed since, even where no pull saw it in flight, or one whose slot the harness freed (`noteOwnRunsOnRecord`, `ownStartsTheRecordsFree`, `endedSince`, `Schedule.SlotCountCorrections`), or a continuation counted under its run that has not taken its slot back past `countedGrace` (`continuationsNotInTheirSlot`); and, last before the free slots are counted, any other run still counted whose own record, read again, holds no slot (`runsTheRecordsFree`, `sayRunCountCorrected`); `stopUnworked`, which whenever the session is draining stops waiting on its own starts with no run in progress on record past `countedGrace` (`ScheduleDrain.Unworked`); `stopHosted`, which past the bound leaves runs working while a check it waits for is still running, and leaves runs at their developer attempt going while a promotion or document landing is waited out, when `declinesDeveloperStarts` keeps filling free slots; `idleBesideCheckWaits` and `cutCheckWaits`, which give up the wait on a check running in a run while a developer slot is held by a run stopped for the restart, which only the new build can continue (a free slot is filled instead), and never while a merge queue candidate's check is waited for; whether a decision a full harness refused is still held back (`capacityGateShut`: only while the runs on record hold every slot too, `recordedSlotsFull`, since the session's own count also holds a slot for each start of its own not yet reserved) |
| `emptyslots.go` | why a pull left a developer slot empty while ready work waited: `slotAccount` (what one pull says, reset at the top of every pull in `Scheduler.Schedule`; `orElse` names a wait no site named as not known), `holdAccount`, `ruleAccount`, `countedAccount` (a slot counted for a start with no run on record), `walkAccount` (the queue walked and nothing started), `everyTaken`, `slotsFilled` and `noReadyWork` (which step found no slot empty, written on the cleared entry as `runstate.EmptySlotsEnded`, with what every slot was counted taken by), and `watchSession.emptySlots`, which writes `runstate.EmptySlots` onto the watch log only when the reason changes; the cause vocabulary and who moves each is `ownership.EmptySlotCause` |
| `recurring.go`, `recurringfirings.go` | `Trigger` — recurring role passes: `Cadence`, `Fire`, `Summon`, `run` (turn loop of one pass, `MissConversationHeld`), `Missed`, `earlierPasses`, `PassFailures`; passes taken beside the pull, at most `MaxConcurrentFirings` at once: `Trigger.Start` claims what is due, a pass a restart cut off (`RecurringDue.Owed`, from `runstate.SweepClaim.Owed`) ahead of every other, `Scheduler.startFirings` launches it, `collectFirings` takes in what ended; a pull at work below the schedule goes back to it between its slow steps, at most once every `firingCheckEvery` (the reasons it keeps on items, its audit, its queue read), and `sayWaitingFirings` writes each due pass left unclaimed, and what it waits on, on the session's status line |
| `passedover.go` | what a pass was handed of the work waiting in its role's conversation and which of it it took (`judgeDelivered`, which also marks an item whose finished document is held for sending, and refuses a held claim no such document backs), and the note on the first item when the pass did not take it, written once per reason with later passes giving the same reason marked as repeats on their records instead, judged from the pass records and from the task's last note on the item where the tracker can be read (`notePassedOver`, `repeatsLastPassedOverNote`, `passedOverNote`) |
| `standingrulings.go` | leaving out of the architect's pass an item whose newest note is her ruling and that nothing has changed since she dealt with it: an item's state and snapshot (`WaitingStateOf`, `RulingSnapshotOf`, `CitedDocuments`), the snapshots a pass leaves the next one, which never absorb a change she left or one that arrived while it ran (`rulingWatch`, `closingRulings`), what stands for the next pass (`standingRulings`, `reportedSince`), and what the pass is told (`standingRulingsSaid`) |
| `repeatleave.go` | an item a role's passes keep leaving with nothing outside the role holding it: the count (`earlierLeaves`, `streakFor`), telling the pass to decide, ask or say it is finished (`leaveStreak.message`), sending it back once unless its account's finish is recorded first (`Trigger.sendBackLeft`), the note on what it did (`noteSettled`), and what the development manager's pass is told (`itemsLeftAgain`, `leftAgainMessage`) |
| `waitingapart.go` | items a pass lists apart from the work to take (docs/designs/waiting-apart-in-a-pass.md): the role's word that an item waits on its own child items, carried from the last answered pass (`carriedWaits`) and kept or dropped on the record (`keepWaitsOnChildren`, `droppedWaitsSaid`), and what holds a publication item's document (`PublicationHeld`) |
| `finishedwork.go` | work a role finished in its own conversation (docs/designs/finished-conversation-work.md): a pass's `left` entries carrying `"waits_on":"close"` recorded through `Trigger.FinishedWork` and judged taken (`recordFinished`; `recordFinish` records one, once in a pass), and the Lead Product Manager's heading of such work waiting for her to close (`finishedWorkSection`) |
| `overdue.go` | the releases and priority 0 work the Lead Product Manager's pass is handed (`Trigger.WaitingWork`, `waitingWorkSection`, `renderWaitingWork`), and holding her account to acting on or explaining each item past seven days (`overdueCheck`: `deferred`, `sendBack`, which sends the pass back once naming each item only deferred, and `record`) |
| `programmanagerpass.go` | program manager pass wake-up and cursor (`readWake`, `advance`); how a stoppage is listed, whole or cut with the cut declared (`describeStopLine`) |
| `factoryflow.go` | the harness's own findings joined to a pass's account after its turns (`addHarnessFindings`), used for the factory-flow stalls `Trigger.FactoryFlow` reads through `internal/factoryflow` |
| `needsdesignwake.go` | the architect, named by the ownership registry (`needsDesignRole`), woken by the needs-design label and once a day behind it, asked as `maystart.NeedsDesignPass`, which epic mode refuses whole (`needsDesignWake`, `needsDesignMessage`, which shows a report addressed to her under the item it names, `addressedReports.beside`), recorded under `NeedsDesignWakeTask`; the reports addressed to a role that a pass lists are `addressedTo` (fewest times shown first, `leastShownFirst`; under the conversation work they name, `besideConversationWork`) in `criticalreports.go`, recorded as shown on the pass (`firing.addressed`), and a shown report its account says nothing about is named on the record (`passedOverAddressed`) |
| `needsdesignorder.go` | where each item held for a design stands in the backlog, read through `Trigger.NeedsDesignQueue` only on a pull where the wake could be taken (`readNeedsDesignOrder`, `placeHeld`): the wake lists held items in the backlog's order with the ready items ahead of each (`needsDesignOrder.orderedLines`), and an item with fewer ready items ahead than twice `Trigger.DeveloperSeats` is next to be picked and wakes her again, once each time it comes near, recorded in `runstate.NeedsDesignWakes.NearHead` |
| `needsdesignlift.go` | the needs-design label taken off once an architect's document answering the item lands (`documentItemRecorder.liftDesignHolds`, called from `settledDocumentAttempt` in `documentpublication.go` and from `HarnessRunItems.Complete` in `outsidefilequeue.go` for a merge queue landing): every open item `runstate.DocumentPublication.AnsweredItems` names that carries the label, through `NeedsDesignLifter` (`beads.Client.LiftNeedsDesign`), with a note naming the document, its revision and the commit (`designLandedNote`) |
| `designlandingwake.go` | the Lead Product Manager woken when an architect's document lands naming build pieces, whether or not epic mode is on: what waits is read from the landed document run's record through the run index (`runstate.Store.DesignPiecesWaitingSince`, `runstate.State.DesignPieces`, pieces read by `internal/buildpieces`), matched by their own words against the tracker (`matchPieces`), and delivered as a firing of her task in place of its own, asked as `maystart.PromptedPass` (`designLandingsWaiting`, `designLandingCandidate`, `wakeForDesignLandings`, `designLandingMessage`); a completed pass marks each run with `runstate.DesignPiecesWokenRecorded` |
| `childlinks.go` | a follow-up owned by the parent's owner for each child its parent does not link to (docs/designs/missing-child-links-reach-their-owner.md): `ChildLinkFollowUps.DocumentLanded`, called where a document run's landing is recorded (`settledDocumentAttempt` in `documentpublication.go`, `MergeQueueRunCompletion.RecordRun` and `RecordOutside`, and the sweep's `settleQueuedMerge`, `completeIntegrated` for an interrupted run, and the merge a person made in `personmerge.go`) through `documentLandedNoting`, which notes what could not be written on the document's work item, reads the tree at the landed commit (`doctree.AtCommit`) and writes one for each missing link with no open one, the check and the write being one step under the store's lock (`runstate.FollowUpStore.AddUnanswered`); `ChildLinkFollowUps.AtStart`, run as a watch session starts, writes one for each link missing at the commit of the branch the main checkout is on, read by name, that never had one; each is built by `ChildLinkFollowUp`, naming the branch and commit read (`ReadFrom`), with the `child-linked` check the check runner ends (`checkrun.ChildLinked`) |
| `childlinkwake.go` | the parent's owner woken for a missing child link past its first deadline, whether or not epic mode is on: read from the open `child-linked` follow-ups (`childLinksOverdue`), at most 20 parents a firing, and delivered as a firing of the owner's own recurring task in place of its own, asked as `maystart.PromptedPass` (`childLinkCandidate`, `wakeForChildLinks`, `childLinkMessage`), with titles and paths read from the tree on the branch the follow-up names (`readMissingLinks`); a completed pass is recorded on each follow-up (`runstate.FollowUpStore.OwnerWoken`), which wakes nobody again for `ChildLinkWakeEvery` |
| `goalreview.go` | the review of unmet goals, daily from 09:00 local (`goalReviewOwed`, `goalReview`, `goalReviewArchitectPass`, `goalReviewLead`, `goalReviewLeadPass`, `warnGoalReview`, `goalReviewArchitectMessage`, `goalReviewMessage`): each goal's fingerprint compared through `internal/goalreview`, the review recorded in `runstate.GoalReviewStore`, and, only where a goal changed, the architect's task summoned first, her `goals` entries recorded through the firing's `account`, then the Lead Product Manager's task once hers ends or an hour has passed, with one warning report where the review could not run; and the same review started once for each stretch in which developer slots had nothing to start for `execution.goal_review_idle_after` (`goalReviewIdle`, read from `readmodel.CurrentIdleStretch` and `runstate.Store.LastRunStartedSince`), with one warning report per stretch an hour past that limit with no review finished (`warnIdleStretch`) |
| `triage.go` | `Docketer`: `RecordStoppedRun` (a line only for a run that landed with environments still to be checked), `RecordUnstartedAttempt`, `SettleClosedItem`, `Build` (which joins onto each listed entry what the record cannot say: `joinWhatTheRecordCannotSay`, `joinRequestedStop`), and `NewlyListed`, which `yoyo reconcile` counts from; `EscalationAnswers.Return`, which hands a stop escalated to the Lead Product Manager back to the development manager once she acts on its item; a stop of a run that has a run record gets no line from any of them and is listed from the run's record |
| `docketsupersededruns.go` | `Docketer.settleSupersededRuns`, run by every `Build`: an earlier run's stopped-run, unstarted-run, escalation or publication entry is closed by the harness (`triage.SupersededByLaterRunDecision`, naming the later run) once a later run of the same item holds a change the reviewer approved or has landed one (`laterApprovedRun`); a wait standing over the entry gives way to it, any other decision stands |
| `docketqueuelanded.go` | `Docketer.settleQueueLandedPublications`, run by every `Build`: the publication entry of a run whose change the merge queue landed (`landedByMergeQueue`: admitted to the queue, with a settled integration the queue wrote and no unfinished publication recorded) is closed by the harness (`triage.SettledDecision`, naming the commit and the queue entry); a wait standing over the entry gives way to it, any other decision stands. `runstate.PublicationStuck` lists no such run in the first place, and only a publication line an earlier build wrote can need settling |
| `docketnothingkept.go` | `Docketer.settleCancelledLeavingNothing`, run by every `Build`: the open stopped-run entry of a run that ended cancelled holding its item is closed by the harness (`triage.NothingKeptDecision`) once neither its branch nor its checkout is in the repository, as looked for rather than as its record says, so the item leaves her list as it leaves the hold (`runstate.CancelledHoldingItem`) and is pulled again in its ordinary order; a decision standing over the entry stands |
| `docketcontinuedstall.go` | `Docketer.settleStopsLeftByStallContinuation`, run by every `Build`: the open stopped-run entry for a stop an older build recorded only because the harness's continuation of a stall left the stop reason on the run, which then finished approved or landed (`runstate.State.StopLeftByStallContinuation`), is closed by the harness (`triage.ContinuedStallDecision`, saying the run did not stop there); a genuine latest stop, a second stall included, stays open, and a decision standing over the entry stands |
| `neverendingwait.go` | a wait on a stopped item's own parent or an item above it, which can never end, or on any other item that still has open child items, which ends only once that whole area is done: `Reconciler.EndNeverEndingWaits`, run by the `yoyo reconcile` sweep, and `Docketer.EndWaitsOnAncestors`, which puts each such standing wait's entry back on the development manager's docket with a closure that holds nothing (`triage.WaitNeverEndsDecision`); a new one is refused when it is recorded (`chat`'s `refuseFinishedWaitsOn`), the walk up the parents is `beads.AncestorChain`, and the children are read through `Reconciler.Children` (`beads.Client.UnfinishedChildren`) |
| `cheaperfirst.go` | developer runs that start on the cheaper model: `cheaperFirstApplies` and `settleCheaperFirst`, asked by `reserveRun` under the rotation lease, write the trial's arm and the starting model on the run (the trial itself is read off the run index by `runstate.ReadCheaperFirstTrial`); `moveToStronger`, called in `repairLoop` and `checkCandidateWhole` just before `repair` for a failed review or failed checks, moves a run that started cheaper once to the stronger model and records the move and the spend before it; `moveResumedRepairToStronger`, called in `resumeRun` before a resumed repair attempt (a merge-queue hand-back or decided repair `RepairContinuer` carried out, or a pull request feedback round), makes the same move for a failed review or failed checks handed back that way; `noteAttemptModel`, called in `develop`, records the model each attempt asks for; `noteFirstReview` records the first review's decision for the trial. The trial's comparison reaches every development manager pass through `Trigger.ModelTrial` in `recurring.go`, wired from `readmodel.ModelTrial.PassSection` |
| `conflictmodel.go` | the model a run's first attempt at a small conflict asks for under `execution.conflict_resolution_model`: `settleConflictModel`, called in `reconcile` before the attempt is saved and in `resumeRun` before a merge queue's hand-back is resumed, decides whether the setting reaches the attempt and writes the side of the trial and the model on the run (the trial is read off the run index by `runstate.ReadConflictModelTrial`); `developerModel` asks for that model while the attempt is outstanding (`runstate.State.ConflictModelAsked`); `noteConflictModelChecksFailed`, called in `recordCheckFailure`, and `noteConflictModelReview`, called beside `noteFirstReview`, record what followed the resolution for the trial |
| `reviewermodel.go` | the model a review is made on, by kind of change (`execution.reviewer_models`): `reviewerForChange`, asked by `attemptReview` and by the merge queue's candidate review in `mergequeueworker.go`, gives a document publication's review the model `config.ReviewerModelFor` names and every other review the reviewer agent's own model; a review on a reviewer endpoint pair keeps the endpoint's model |
| `reviewcomparison.go` | a document publication's review made a second time on the cheaper model (`execution.reviewer_models.compare_documents`): `compareDocumentReview`, asked by `attemptReview` after a verdict, records the second verdict on the run beside the deciding one and decides nothing |
| `rerun.go`, `repaircontinue.go`, `carryout.go`, `carryrearm.go`, `rearm.go` | carrying out the development manager's decisions on docketed runs |
| `carryoutrecovery.go` | carrying a decided repair or re-run out through `run.recover` (`CarryOut.throughRecovery`, `runrecover.Recoverer.CarryOut`): recorded on the stopped run before the act and after it, a repeat answered from that record, a run another process holds or still in flight left alone, and the act checked with `run.verify`; `RecoveryCarrier` is the recovery tool over the run store, which a carry-out wired with none uses |
| `startitem.go` | carrying out the development manager's decision to start an item that has never had a run, without the scheduler's listing of ready work (`docs/designs/starting-an-item-directly.md`): `StartCheck.Refuse` reads the item with the tracker's single-item read and its runs with `Runs`, and is asked both where the decision is recorded (`conversationStartDecisions` in `internal/cli/ground.go`) and again by `ItemStarter.Start`, which `CarryOut.startItem` fires for each standing decision `CarryOut.read` offers; the decision is claimed just before the run starts (`runstate.TriageStore.ClaimStart`), given back where the pipeline refused or paused the run before its reservation, settled where a refusal will not pass by itself or another route started the item, and the run is named on the item as it reserves its slot (`noteRunStarted`) |
| `carryoutstart.go` | whether a task a pull fired began: `withCarryOutBegun` / `carryOutBegun` (called by `Pipeline.Run` once a re-run's fresh run has reserved its slot, by `RepairContinuer.dispatchContinuation`, and by the check-stage, stall and integration continuations as each takes its slot), `awaitCarryOutStarts`, and the rounds in `Scheduler.Schedule` that give a slot a refused decision handed back to the decisions behind it, and then to the queue, in the same pull (`nextCarryOutsExcept`); a decision waiting for the one slot its run keeps the pair of (`CarriedOut.WaitsForSlot`) never ends those rounds as a full harness, and one not heard from within the bound gives its slot to the queue (`Started.slotless`) |
| `recoveryapplicability.go` | whether a repair, re-run or request to finish a merge still applies: `settledWorkOf` (the run itself merged, a later run merged, or the harness settled its docket entry), `closedSinceDecided` (the item closed since the recovery was decided), `replacementOf` and `rebuildsRun` (another item holds the run's work as its replacement: a stop decision naming it, or an unfinished child naming the run that says it replaces, rebuilds or supersedes it, read through `CarryOut.Unfinished`), `documentRunSettled` (a document's publication run, which stands as its own item, published its document; or the recovery is a re-run or repair of an ended one, which can never start because both actions read a tracker item it does not have; or the document was retried or retired since the recovery was decided; read from the run's record without asking the tracker), and `CarryOut.recoverySettled`, asked by `CarryOut.read` before a recovery is offered and by `CarryOut.Carry` before one is carried out; `recordNoLongerApplies` writes the `no-longer-applies` finding and the item's note, or, for a request to finish a merge, writes it onto the run's request through `RecoveredIntegrations.SetAside`, which the docket reads back onto the run's entry through `setAsideFinishMerge` |
| `stallcontinue.go`, `checkstagecontinue.go`, `integrationresume.go` | the harness's own continuations of a stopped run |
| `harnessacts.go` | the harness's own acts on stops while the development manager is unavailable: `HarnessActor.Act`, asked on every pull through `CarryOut.CarryHarnessActs` (`Scheduler.carryOutHarnessActs`), takes a health observation where `mayBeUnavailable` allows, and for each open stop (`openStops`) sends the act `runstate.ChooseHarnessAct` picks through run.recover with the harness named, then checks it with run.verify; `HarnessCauses` says whether a stop's cause has cleared; `HarnessActRuns` is the runs the acts are counted and listed from. A continue it asks for is taken up by `CarryOut.harnessContinueTask` and `StallContinuer` |
| `transportresume.go` | an approved change the tracker, the forge or the network stopped by not answering, resumed by the harness itself: `CarryOut.resumeTask` offers it at every pull as `DecisionResumeIntegration`, `CarryOut.resumeIntegration` fires it through the integration resumer (which lists the target on the remote and reads the item before writing anything, `IntegrationResumer.causeCleared`), and `HarnessResumedIntegrations` writes what a try is waiting for and when onto the stop (`runstate.HarnessResumeWaited`) or, for a try that met anything else, ends the harness's tries and leaves the stop to the development manager (`runstate.HarnessResumeRefused`) |
| `recordedbackend.go` | `DeveloperBackends`, `developerBackendFor`, `RecordedBackendError`: a run's developer on the backend the run recorded; `recordedModel`, `restoreModel`, `RecordedModelError`: the model it asks for there; `erasedSession`: a session a failed attempt erased, read back from the event log |
| `subagents.go` | `settleSubagents`, the sub-agent setting a developer run records before its first launch; `subagentsFor`, what one developer invocation is allowed, and why it goes without them on a provider that does not offer them; `instructSubagents`, which gives an invocation that has them the built-in instruction for its arrangement of models after its persona and notes it on the run's record; `subagentInstructionFor`, which chooses between `developer-sub-agents-opus-main.md` (Opus developer, cheaper sub-agents), `developer-sub-agents-sonnet-main.md` (Sonnet developer, Opus sub-agents) and `developer-sub-agents.md` (any other) |
| `redeploydrain.go` | `RedeployDrain`, `drainedForRedeploy`, `pauseForRedeploy`; `stoppedChecks`, what a stop at a run's checks did to them, which the stop and pick-up notes read; `hostedContext`, the context a session hosts a run under; `checkYield` and `yieldBetweenChecks`, how a run with a check running is stopped before its next check rather than part-way through one; `RedeployDrain.Since`, when the session began winding down, which `describeRestartStop` in `recurring.go` reads to say how long the session waited for a pass it stopped; `passPublications`, the document landing runs a session's recurring passes have going, which a restart waits for; `passMove` and `moveDueForPass`, a move onto a new build having fallen due, which a recurring pass reads between turns so it takes no further turn (`Trigger.run` and `describeEndedForMove` in `recurring.go`); `queueCheckStages`, the merge queue check stages a session's queue passes have going, which a restart lets finish to each check's own end or limit (`mergeQueuePasses.stopForRestart` in `mergequeuedriver.go`), and which start no new stage once a move is due (`moveDue`) |
| `recoveryrequest.go` | what the work session does with the development manager's `run.recover` requests (`internal/runrecover`): `RecoveryContinuable`, `RecoveryFinishable` and `RecoveryWaitable`, the rules a request is accepted on (a finish is accepted on a run still in flight only where a restart stopped it at its promotion, `redeployStoppedAtPromotion`, and the take-up in `resumeRun` answers it; a merge the forge dropped, `runstate.State.MergeDropped`, is named as unfinished by `droppedMergeUnfinished` and left to the re-arm), and `integrationOwed`, which keeps a run whose integration is begun or done off any wait; `recoveryContinuationDue`, which `Pipeline.Run`'s adoption and the scheduler's re-adoption read; `RecoveredIntegrations` and `CarryOut.finishMergeTask` / `finishMerge`, which fire a finished merge through the integration resumer and write a wait or a refusal onto the request and the item; `supersedesFinishMerge`, which triage decision recorded after a request sets it aside; `BlockingDependencies` |
| `resumable.go` | `resumable` and `resumeShapes`: the one list of in-flight run shapes `Pipeline.Run` takes up again when it adopts a run; `resumable_test.go` fails on a pause kind the list does not account for |
| `runretirement.go` | `RunRetirer.Retire` — retire a run whose item closed on a confirmed merge |
| `intentroute.go` | a project's companion intent repository (`IntentWorktrees`): `intentRoute`, the copy of the pipeline a document landing in it runs on (`Worktrees` is that repository's manager, `projectWorktrees` the project's, `intentLanding` set), which publishes no pull request, takes no merge queue or install step or landing checks, and runs `Config.IntentChecks` with `YOYODYNE_CONFIG`; `intentRevision` (companion intent read at a recorded commit, `runstate.State.IntentCommit`, never the checkout), `projectCodeFor` (the project's code shown to that run's reviewer), `worktreesFor` and `Reconciler.forRepository` (which repository a recorded run's branch and checkout are in) |
| `designconflict.go` | `flagDesignConflicts`, run at the top of `PublishDocument` for a confirmed design: reads the landed copy (the target branch's committed file, never a working tree) and the unfinished work items (`unfinishedLister`), and files two warning reports (the owning role's and the Lead Product Manager's) for each item that names the design and quotes, in its own text or in a note other than the copies of documents the harness writes there, a passage the held revision drops, compared without line breaks or marks for emphasis; once per handoff and item (`reportLister`); never changes the publication |
| `documentpublication.go` | `PublishDocument`, exact-file gate, `publishDocumentAttempt` asks `MayStart` for a new run only and `waitOutsideEpics` keeps a refused document waiting, independent review without a developer (`consistentMarkReview` tells that reviewer to test a consistent-with-intent mark on a product-intent document the operator did not approve, and `childLinksReview` tells it that a revision was let through epic mode for its child links and to refuse anything more), returns to the owning conversation, retries of a run that judged nothing and the hand-over to the development manager once they are spent, or at once where a document it links to or supports was revised after it was confirmed and no run of the attempt exists yet (`artifact.Store.LinkedRevisionsSince`, refused as `runstate.DocumentLinksRevisedError` and handed back to its author by `chat`'s `returnLinksRevised`, who revises it or writes it again saying it still agrees; a retry the development manager decided has no conversation, so `tellAuthorLinksRevised` puts the refusal to the author through `Pipeline.Authors`, and a standing approval that waited for a landing and met it is put to every conversation of the owning role the same way, saying the approval is given again with yoyo artifact approve once the document is settled), or at once where the target's copy of the document changed after the text was written (`documentConflict`, recorded as `runstate.DocumentConflict`, never retried); `documentRouteRefusal` (only a change inside the artifact homes, the parts, guides or history folder, `documentRouteDirectories`, or to the overview's one file lands as a document); a retire lands as one change that removes the file it moves from and writes its copy in the history folder (`moveDocument`), and `gateDocument` admits exactly the paths `artifact.ConfirmedDocument.Changes` names, `documentChecks` and `documentCheckSet` (the declared document checks and the digest the evidence of a document landing and of the weekly header landing is bound to; where the list changed after the checks passed, `recheckChangedCheckSet` in `pipeline.go` runs the list now in force over the approved change before it lands); a document run is reserved against `execution.document_landings`, never a developer slot (`reserveRun`), `waitForSlot` records a document every landing refused (`runstate.DocumentWait`), and `PublishWaitingDocument` is the scheduler starting one; no run starts while a run of another handoff of the same document is still going or waiting in a merge queue (`DocumentPublishingAhead` over `runstate.PublishingAhead`; `waitBehind` keeps it waiting for the scheduler and answers `DocumentDelivery.WaitingBehind`, and `PublishWaitingDocument` answers the scheduler with `DocumentBehindError`, recorded as declined), and `ArtifactPublishingAhead` is what the owning conversation reads before confirming a revision; `DocumentStanding` reads where a document's runs stand without starting any, and `WithdrawDocument` takes one whose run has not started, or was handed back, off the wait, for its owning conversation's replacement and withdrawal |
| `documentrunend.go` | the sweep ending a document run whose process died before the run ended (`documentProcessGone`, asked from `Reconciler.settle` under the run's lease; never a run at its promotion, queued, or merging, nor one that recorded a pause such as the operator's hold or a usage limit, which `resumable` names), as a stop that judged nothing, so the next offer runs the same text again and later revisions stop waiting behind it; the item the run is recorded against is told, and a retry the development manager decided is left waiting for the scheduler. A run whose change waits in a merge queue says so through `runstate.State.MergeQueueSays`, which `documentDelivery`, `settledDocumentAttempt` and `yoyo status` use; `documentItemRecorder.file` in `documentpublication.go` files an item for a publication whose revision names none (`runstate.State.DocumentItem`) and `complete` closes it when the document lands |
| `documentdocket.go` | stopped document runs the development manager decides: every attempt spent, or a pull request left open that its conversation will not land, each listed from its run record with no docket line (runstate's `DocumentMayBeListed`); `joinDocuments` names the document, its pull request, and its newer or landed copies on the entry |
| `documentsupersession.go` | `closeEarlierDocumentCopies`, called once a document run records its pull request (`publishAttempt`): the open request of every stopped, unlanded earlier run of the same document onto the same target, a newer revision or a repeat attempt at the same text, is closed with a comment naming the new request, its branch deleted, and `PullRequest.Superseded` recorded (`earlierDocumentCopy` says which) |
| `closeditems.go` | the maintenance sweep's step after `partitionPublications` (`Reconciler.Converge`): every ended run's open pull request is decided by `decideClosedItemPublication` from whether its change is on the target through another pull request (`gitworktree.Manager.ChangeLanded`), its item's state in the tracker's closed listing, and a replacement on record (`recordedReplacement`: a retirement's confirmed merge or a later landing); a close names the work item and why (`renderClosedItemComment`), is recorded with `runstate.PullRequestSuperseded` and a note on the item, and lets the run's branches and checkout go (`releaseReplacedRun`); a closed item's request with neither is kept and its finding is the development manager's (`ownership.PublicationKeptForDecision`), and a retired item's is closed once that finding has been delivered (`retiredRequestShown`); a kept request, and a closed item's promoted run whose merge the forge dropped or was never asked to make (`keptChangeCandidate`), is closed with its branch kept by `clearKeptChange` once the closing names a replacement (`namedReplacement`), the development manager recorded `retire-kept-change` (`keptChangeRetired`), or the item has been closed a week with no run going on it; a document run is one of those promoted runs, read as the item its record names (`publicationItem`, from `runstate.State.DocumentItemSays`) or as having none, and closed first where a later landing of the same document replaced it (`documentReplacement`, `clearReplacedDocument`); a weekly header landing that ended without landing, retired or not, has its request closed at the next sweep with its branch and checkout let go (`endedHeaderLanding`), and nothing is read from or noted in the tracker under its run's name (`publicationItem` is empty for it) |
| `documentdecision.go` | `DocumentDecider`, carrying out her `retry` (a fresh handoff of the same text, `DocumentPublication.RetryOf`, written as waiting for a document landing) and `retire` (closing the pull request) of a stopped document run, recorded as `runstate.DocumentDecision` on the run; a retry is refused where the target already carries a later confirmed revision of the document (`laterRevision`); `retire` of a stopped weekly header landing (`adoptHeaders`, `retireHeaders`) also removes its checkout (`removeRetiredCheckout`) and ends a run still in flight, recorded in one write by `runstate.HeaderLandingRetired` |
| `scheduledocuments.go` | `ScheduleDocuments`, `nextDocuments`: each pull starts the documents waiting for a document landing as landings free, passing over one the named epics refuse (`MayStart`) and one whose document has another copy still going or waiting in a merge queue (`DocumentsAhead`, which the command line's `waitingDocuments` satisfies), counted apart from the developer slots (`documentLandings` in `schedule.go` takes landings out of what the slots are counted against) |
| `documentoffers.go` | `ScheduleOffers`, `startDocumentOffers` and `collectDocumentOffers`: each pull offers every conversation holding a document write something held back, at most once every `documentOfferInterval` per conversation and timed in the session's memory alone, each offer in a goroutine of its own whose document landing run is counted with the passes' (`passPublications`); the command line's `conversationOffers` opens the conversation with no briefing and no turn and runs its document step (`docs/designs/confirming-waiting-documents.md`) |
| `cyclelistings.go` | one pull's tracker listings, shared by everything in it that asks (`Pull.sharingListings`, `Pull.list`, `Pull.ready`): the open, blocked, and claimed items in one `bd list` where the tracker can list several statuses at once (`beads.Client.ListStatuses`), readiness asked once, and a failed listing kept as the pull's answer rather than asked again |
| `schedulingwait.go` | keeping a passed-over item's current reason on the item (`keepWait` in `Scheduler.Schedule`, `RecordUnattempted` in `carryout.go`, whose held decision's reason names its items by title from one batched read of the words that may be items, `carryOutWaitReason`), keeping the reason on an item the tracker does not offer because it waits on other work and clearing it once nothing holds the item that way (`keepUnreadyWaits`), keeping on an item this session already tried why it was passed over (`triedReason`, from `eligibility` in `scheduleslots.go`) and on an item outside the named epics the refusal, where the pull started lower work ahead of it (`keepPassedForLower`), and clearing either once its cause has gone, found over the whole queue (`lapsedWaits`) and cleared at most `lapsedClearsPerPull` at a pull, after the pull has filled its free developer slots (`clearLapsedWaits`), with the session writing how many are left on the watch log (`watchSession.clearingReasons`), clearing it when a run starts the item (`clearAcceptedSchedulingWait`), and reconcile's retry of a clearing that failed |
| `publish.go`, `publication.go` | pushing branches, pull requests, merge waits, re-asking the forge later |
| `reconcile.go`, `reconcilewait.go`, `reconcilefinding.go` | settling what stopped runs left on disk and on the forge; a dropped merge is written onto the run before the tracker is asked (`recordUnsettledDrop`, `runstate.MergeDropFound`) and finished from the record by a later sweep (`settleUnsettledDrop`); the outstanding runs' work items are read in one tracker call before any is settled (`prefetchItems`) |
| `rerunmerge.go` | what a re-run settles before it spends anything, beside the gates in `rerun.go`: a stopped run recorded as merged (`disagreementCandidate`) or that failed while merging (`failedWhileMerging`) has its remote target branch read for its commits (`mergeNotLanded`, `mergeCommitsOf`); a commit found there refuses the re-run as `merge-landed` and names finishing the merge, and one absent writes the merge disagreement on a run recorded as merged (`recordDisagreement`, `newMergeDisagreement`, through the run store's narrow update `runstate.MergeDisagreementFound`) before the re-run goes ahead. It also holds the bound on fresh runs of one decision that ended before taking the item (`MaxLostRerunClaims`, `lostClaimsSince`), which `withdrawLostClaim` refuses past as `claim-lost-repeatedly` |
| `rerunretirementretry.go` | the maintenance sweep's step before the checkout sweep (`Reconciler.Converge`): a re-run's retirement that `Rerunner.recordRemoval` could not write onto the stopped run is written again from the re-run's own record (`retryRerunRetirements`, `unrecordedRerunRetirement`), under the stopped run's lease and only for what the repository shows gone (`retryRerunRetirement`, through the run store's narrow update `runstate.RerunRetirementRecorded`, naming the fresh run in `artifacts_retired_by`); a write still refused is reported in the sweep's checkout or branch list as retired but not recorded, and counted by `noteTry`, so `maintenancetasks.go` hands it to the development manager on the third pass |
| `maintenancetasks.go` | the sweep's count of its cleanups of finished runs that keep failing (`MaintenanceTasks`, kept by `runstate.MaintenanceTaskStore`): `BeginMaintenanceTasks` decides before anything is settled which cleanups handed to the development manager are not due, and `putOff` keeps the sweep from trying them in `Reconcile` (`ActionPutOff`), the checkout and branch sweeps of `Converge`, and the item reads of `EndEscalations` (`putOffItems`); `recordReconcileFinding` and `maintainRunFindings` note each try (`noteTry`), `maintainRunFindings` also notes each refusal an ended run still holds (`noteStanding`), and `FinishMaintenanceTasks` counts the pass, hands a clean-up failing the same way three passes in a row to the development manager in one report (`handOff`), counts as failing each such refusal on a closed item's run that no step tried this pass (`noteStandingFindings`), and clears one that succeeded or was found done, telling its item (`tellCleared`); the development manager's `retry-cleanup` makes one due at the next pass and her `stop-cleanup` puts it off on every pass (`runstate.MaintenanceTask.Due`, recorded through `runstate.MaintenanceTaskStore.Decide` from `internal/chat`'s `cleanupdecision.go`) |
| `mergedisagreement.go` | runs recorded as merged (`runstate.State.RecordedAsMerged`) whose change is not on the target branch: `FindMergeDisagreements`, the sweep `yoyo reconcile` and a starting watch session run, which reads which items are closed with one tracker listing (`closedItems`, through the sweep's shared `ClosedListing` where `yoyo reconcile` wires one, and failing as `ClosedItemsUnread` where it cannot; both in `closedlisting.go`) and the remote target (`RemoteTargetCarries`) for each such run whose item is open, writes `runstate.MergeDisagreement` on it, which is what lists it: no docket line is written, and the list works the entry out from the run's record (`runstate.DisagreementEntry`, keyed by `triage.DisagreementKey` and dated by the disagreement's `FoundAt` so a recorded decision stands over every later sweep) with the cause uncertain, and closes that entry (`SettlePublication`) once the run's change is found on the target; and `recordUnconfirmedMerge`, which leaves a landing through the pull request at its merge when the forge says merged and the target does not carry it (`settleQueuedMerge`, `settleInterruptedLanding`). The run's own merge makes the same refusal in `publishIntegration` |
| `mergereplacement.go` | the part of the merge disagreement sweep (`FindMergeDisagreements`) for a run whose disagreement stands and whose work item is now closed (`replacementCandidate`, which a run whose dropped merge already keeps it from `RecordedAsMerged` still is): `findReplacement` reads the remote target again for the run's own commits, closing its entry where they have arrived, and otherwise for the landing commits (`landingCommits`) of each later run of the item or of one filed beneath it that is recorded as merged (`replacing`), earliest first and at most `maxReplacementReads`; the first the target carries is written on the run as `runstate.MergeReplacement` through the narrow update `runstate.MergeReplacementFound` (`recordReplacement`), which stops the run counting as merged and takes its entry off the development manager's list (`SettlePublication`). A run with no such change stays listed as a lost change |
| `trackershare.go` | in team mode, each forge check merges the export committed on the shared target into this machine's tracker (`TrackerShare.Check`, over `beads.MergeExports`); an item whose two versions cannot be merged is held in `runstate.TrackerMergeStore` and put on the development manager's list naming both, with neither edited, and her `keep_version` decision is carried out by the next check |
| `personmerge.go` | a change published for a person to merge (`approvals.integration: human`): `Reconciler.SettlePersonMerges`, run by the forge check (`forgecheck.go`), reads every request a run waits on (`runstate.State.PersonMerge`, listed from the run index) and, where the forge says merged, brings the local target onto it, closes the item naming the merge commit (the note written only where the item does not already carry its headline, `personMergedHeadline`, so a check repeating a write that timed out adds no second note), records the run as landed through its pull request (`runstate.PersonMergeMerged`) and finishes its cleanup through `completeIntegrated` (`settlePersonMerged`), and where it says closed unmerged, parks the item back with the Lead Product Manager naming who closed it and when, keeping the branch and checkout (`returnPersonMergeClosed`); where it says still open and the target has moved past it, reads how far the target has moved past the head (`behindBy`, through `BehindReads` where the forge has it), withdraws its merge authority, confirms it withdrawn, and puts the run back at its promotion with cause `person-merge-behind` for `ContinueUpdates` to host (`updatePersonMerge`; `runstate.State.PutBackToBringUpToDate` keeps one such resumption on the record however often the target moves), leaving a merge the forge is already holding alone, and leaving alone a request that a repair decided from feedback on it holds from the moment the decision is taken, whether that repair's run is going or has stopped (`runstate.PersonMerge.RepairHoldsRequest`), because the repair starts from this run's branch; a request it can never update, its branch, worktree, approval or developer session gone, is told on the item once and recorded on the wait (`refusePersonMergeUpdate`, `runstate.PersonMergeUpdateRefused`), which the ownership registry gives to the development manager; the run starts waiting in `complete` (`awaitsPersonMerge`) |
| `teammerge.go` | a change landing on the target branch of a project that names the team's branch (`execution.upstream_branch`): the run records that branch when it starts (`upstreamBranchFor`, `runstate.State.UpstreamBranch`), and every place that would close the item on the landing — `complete`, `completeIntegrated`, `closeSettledMerge`, the merge queue's `RecordWorkItem` and `settlePersonMerged` — instead leaves it claimed, says on it which branch it landed on and which it waits to be merged into, and records the wait (`awaitsTeamMerge`, `recordTeamMergeWait`, `runstate.TeamMerge`); `itemSettled` reads a waiting item still claimed as settled, so no sweep closes it |
| `teammergesettle.go` | closing those items: `Reconciler.SettleTeamMerges`, run by the forge check, lists the waiting runs from the run index (`runstate.Store.WaitingForTeamMerge`), fetches the team's branch (`TeamBranchReader`, which `gitworktree.Manager.RemoteTargetCarries` satisfies), and where it carries the landing commit closes the item naming that commit, writing its note only once (`teamMergeFoundHeadline`), and records when and at which tip it was found (`runstate.TeamMergeFound`) |
| `teampullrequest.go` | pull requests into the team's branch that the harness did not open: `Reconciler.TrackTeamPullRequest` and `UntrackTeamPullRequest` record which tracked pull request carries which waiting items after reading it (`TeamPullRequestReader`, which `publish.GitHub` satisfies), and `SettleTeamPullRequests`, run by the forge check before `SettleTeamMerges`, closes the items of one merged (through `closeOnTeamMerge`, shared with `settleTeamMerge`), gives back those of one closed without merging (`runstate.TeamMerge.Returned`, which `itemSettled` reads as settled on an open item), and adds the waiting items an open one carries but nobody named |
| `teampullrequestfeedback.go` | feedback on a tracked pull request into the team's branch: `Reconciler.TakeUpTeamFeedback`, run by the forge check last, reads what was said on each one still open since it was tracked (`newTeamFeedback`, leaving out what carries this product's mark, `teamOwnWords`, and what any carried run's record `runstate.TeamPullRequest.Feedback` names as acted on, by the forge's identifier for each piece), puts a requested change or a line comment on the development manager's list naming the items whose landing commits touched the file (`itemsTouching`, through `LandingPathReader`, which `gitworktree.Manager.LandingPaths` satisfies) and an ordinary comment naming none (`listTeamFeedback`), notes an approval on each item as information, and records on every held run each piece it acted on (`runstate.TeamPullRequestFeedbackRead`); it never starts a run, and the report tells her how to decide a repair from the entry (`teamfeedbackrepair.go`: `TeamFeedbackRepairer.Decide` records it on the landed run's wait and spends an attempt, `CarryOut` starts the new run, run by the forge check, and the scheduler takes the same decisions into a freed developer slot in its own order, ahead of fresh work, through `Owed` and `CarryTask`, which `Scheduler.carryOutFeedbackRepairs` fires beside the decisions on a kept change) |
| `batchroute.go` | the harness's own batch pull request, for a project with `execution.batch_pull_request.enabled` and `execution.upstream_branch` set (`Reconciler.BatchRoute`, nil otherwise, which runs none of it): the forge check says on each waiting item's notes where it stands on the batch route when that changes (`NoteBatchStates`, words from `runstate.BatchRecord.StateOf` and `runstate.WaitingOn`), and writes into the batch record that its pull request merged or closed (`endBatchRecord`); opening, growing and merging the batch are not here yet |
| `teambranchupdate.go` | keeping the target branch current with the team's branch: `TeamBranchUpdater.Update`, one call per forge check, reads the team's tip, and where the target does not carry it asks `MayStart` (`startsWork` says which checks begin work, `mayStart` asks) and builds a merge of it into the target in the merge queue's candidate checkout (`BuildQueueCandidate`, named by `teamBranchUpdateEntry`), runs the configured checks and an independent review of that exact commit (`BranchReviewer.ReviewCandidate`), and lands it under the promotion lease, locally or through a pull request the forge merges; a conflict is not resolved by the harness, it is recorded and told once to the development manager with the items on the target that touched the paths and what she can decide (`conflictChoices`), and her decision (`runstate.TeamBranchUpdate.DecideConflict`, up to `runstate.MaxTeamBranchConflictRounds` rounds kept on the update) is carried out at the next check by `resolve`; a merge carrying a run's resolution is not compared with the tree built again (`exactMerge`) and gets the check on protected paths on the paths the run wrote instead (`resolvedMerge`). Every step is saved on `runstate.TeamBranchUpdate` before the next. `yoyo forge-check` hosts it (`teamBranchUpdaterFrom` in `internal/cli/forgecheck.go`) in its own goroutine beside the update and repair continuations, after the read line and never inside `CheckForge`; `internal/readmodel/teambranchupdates.go` projects the records onto the status line and the dashboard |
| `epicjoin.go` | `settleEpicPieces`: the round over the pieces that may join a named epic (`internal/epicjoin`), made beside the pull with no provider call, one round at a time |
| `epiccheck.go` | `checkWholeEpics`: the check of the whole of a named epic whose members are all done (`internal/epiccheck`), made beside the pull, one round at a time |
| `epicwait.go` | a run already started whose item is outside the epics the operator named: `holdForEpic`, asked before every developer attempt and review, and `Pipeline.waitForEpic`, asked of every run `Run` and `Continue` adopt, record `runstate.EpicWait`, which gives the slot back; `continuationCandidates` (`schedulecontinue.go`) and `ContinueUpdates` (`queuedchecks.go`) ask before they take one up, and a conflict run is taken up by its update (`continueTeamBranchConflict`) |
| `quickstart.go` | a role's next pass started without the usual wait: `latestPasses` reads each role's last pass from the end of the log (`runstate.SweepStore.Recent`), `quickAfter` asks it whether it earns one (`runstate.Sweep.QuickStartAfter`), `quickTasks` and `quickTask` make the firing for a recurring task, `epicWakeCandidates` for a role with events waiting and `Trigger.pass` for a program manager instance; `lastPassSection` is what every pass is told of the role's last one |
| `epicwakes.go` | while epic mode is on, the three roles' passes started by events of the named epics in place of the clock (docs/designs/epic-mode-design.md, section 9, piece 13): `EpicWakes`, wired by cli's `epicWakes` from `readmodel.EpicWakeEvents` and paced by `internal/epicwake`; `epicWakeCandidates`, asked in `Trigger.candidates`, makes one firing of the role's own task for each role whose events are due, `wakeForEpics` claims it out of its cadence and records the pass before its first turn, and `leftToTheirRoles` keeps a critical report waiting on the development manager or the architect from also being delivered to the Lead Product Manager; such a pass is given only what piece 14 lists: `epicWakeMessage` writes the events, each epic's description (`EpicBrief`) and the reports that are the events, the firing is marked `epicEvents` so `Trigger.run` adds none of a recurring pass's other sections, and `RecurringTurnOptions.EpicEvents` has the role's session left out the queue and shipped documentation (chat's `ForEventPass`) |
| `teambranchresolve.go` | the run that resolves a conflict while the target branch is brought up to date with the team's branch: `Pipeline.ResolveTeamBranchConflict` asks `MayStart` of the item the development manager named and reserves a run of it (`runstate.State.TeamConflict`, never resumable by `Run`, claiming no tracker status), cuts its worktree from the target's head, begins the merge there (`gitworktree.Manager.StartMerge`, the worktree's `MergedCommit` keeping the team's commits from being read as another hand's), hands the conflict to the developer (`teamConflictPrompt`) and ends with the merge commit the harness commits, promoting nothing; `teamBranchRun.resolve` takes that merge as the update's candidate, and a run that made none is told once to the development manager (`resolutionFailed`) |
| `teammergedeps.go` | an item waiting for the team's merge counts as met for one that depends on it and lands on the same target branch: `Pipeline.releaseTeamMerged` (and `releaseTeamMergedFrom` for the continuers and the re-run, which hold only the run store) lifts such a dependency from the item every dispatch and re-entry check reads, and `Pull.withTeamMergeDependents` adds such dependents to what the tracker reported ready, in `Pull.queue`; the tracker's own dependency is never changed |
| `personmergeupdate.go` | the run's half of bringing a waiting pull request up to date: `bringPersonMergeUpToDate` (picked by `resumeRun` from `runstate.State.BringingPersonMergeUpToDate`) replays the change onto the moved target and re-earns the whole gate; a conflict is handed to the developer with its paths named (`handUpToDateConflict`, `upToDateConflictPrompt`), counted in `State.UpToDateConflicts` against `runstate.MaxUpToDateConflicts` rather than the repair attempts, and past that the run stops for the development manager with its change kept (`blockOnUpToDateConflicts`); `handOverApproved` pushes through `publishUpdated`, which reads the request immediately before the push and withholds it over a merge a person has in progress (`personMergeInProgress`) |
| `stuckmerge.go` | the limit on a queued merge's wait: `queuedPastLimit` (measured from `PullRequest.QueuedAt`, or the run's end on an older record, against `Reconciler.StuckMergeAge`), and `settleStuckMerge`, which reads the forge's merge state, withdraws a merge still held, and settles the run as a dropped merge with `stuckMerge`'s account; asked from `settleStillQueued`, `updateQueuedHead`'s wait and `replayDroppedLanding` in `queuedchecks.go`. A repair decided on such a run is the replay (`replaysDroppedMerge`, `dropReplayRefusal`, `putBackAtPromotion`, carried out by `RepairContinuer.Continue` in `repaircontinue.go`); one that cannot be replayed is refused with cause `merge-dropped` |
| `forgererun.go` | GitHub's checks failing only in tests a change does not touch: the failing Go tests named from GitHub's log of each failing job (`forgeTestNames`), each judged touched or untouched by the change's paths (`forgeTestTouched`, `judgeForgeTests`), and the one further run of the failing jobs per commit (`untouchedRerunDue`, `newUntouchedRerun`, `askForgeRerun`), recorded as `runstate.ForgeChecksRerun` before GitHub is asked; `forgeFailureWhose` is the sentence a stop ends on. A request GitHub's own merge queue dropped is read by `readQueueDrop`, and where only untouched tests failed on the queue's merge commit its merge is queued once more, once per head (`requeueUntouchedDrop` in `queuedchecks.go`, recorded as `runstate.PullRequest.QueueRerun`; and `queuePromotion.requeueUntouchedDrop` in `mergequeuepromotion.go`, recorded on the attempt's `ForgeRerun`, the one repeat of the merge request an attempt's record allows after a queued one). `settleStillQueued` uses it for a run's own queued merge, and `readHeldChecks` in `mergequeuepromotion.go` for a merge queue candidate |
| `queuedchecks.go` | a merge the forge holds queued, read with its checks (`settleStillQueued`, `handBackRedMerge`); a head behind its target failing checks outside its change is withdrawn and put back at its promotion (`updateQueuedHead`, `updatingQueuedHead`), and `Reconciler.ContinueUpdates` hosts it in the sweep's or forge check's own process. A restart onto a new build, or that process's own time limit, ends the process without stopping the run, so an update that had gone on past its promotion into its checks, review or a handed-back developer attempt (`updateLostItsHost`) is read as resumable by the settle and taken up again by the next `ContinueUpdates` from the step it reached, its passed checks kept, with a note on the item (`renderLostHostNotes`, `describeLostHost`) and no repair attempt charged |
| `lostracerepair.go` | a repair decided on a run that gave back its slot for losing races to land: `replaysLostRace` (it is carried out as the replay, put back at its promotion like a dropped merge's, not as a developer attempt), `putBackAfterLostRace` (clears the races the stopped stint lost, as every repair continuation does in `supersedeOnRun`), `resumedAfterLostRace` (its first refused promotion is a stale base, replayed without counting a race in `prepareIntegrationRetry`), `lostRaceReplayReason` |
| `intakemessage.go` | the message an item was started from, for an item whose origin names an intake message: `intakeMessageEvidence` reads it through `Pipeline.IntakeMessages` (the intake record) and adds it, with secrets removed, after the item's context at the claim, at a resume, in the team branch resolver, in `reviewedContext` and in the merge queue's review (`candidateIntakeMessages`), or says why it could not be read |
| `unaccounted.go` | `accountedForNothing`: a developer reply that is no account of the work, which `develop` asks for once more (`accountPrompt`) |
| `backgroundwork.go` | a developer turn that ended with its own background work still running (`outlivedReply`): `develop` sends it back once in the same session without spending a repair (`backgroundWorkPrompt`, `sendBackForBackgroundWork`), and takes the next such reply as it stands (`acceptDespiteBackgroundWork`); both are written into the run's event log (`recordBackgroundWork`) |
| `runprocesses.go` | stopping every process a run started (`execution.RunProcesses`, wired as `Pipeline.RunProcesses`): `stopWhatItStarted`, called in `develop` once each developer session returns, in the review once the reviewer session returns, and deferred in `Pipeline.Run` and `resumeRun` so it runs as the run ends, before its reservation or lease is let go, handing it the run's launch hold files (`runstate.Store.LaunchHolds`); what it left running is written on the run with `runstate.LeftProcessesFound` and into the event log, and `yoyo status` lists it |
| `selfcheck.go` | `gateSelfVerification`, `missingVerification`, `verificationRepairPrompt` |
| `forgefeedback.go` | what people say on a pull request waiting for a person to merge it (`runstate`'s `forgefeedback.go` sorts it): `Reconciler.TakeUpFeedback`, run by the forge check (`forgecheck.go`), reads the feedback a person left that no check has acted on, whatever head was pushed since, starting from the time the head was last pushed only on a record an earlier build wrote (`runstate.PullRequestFeedback.ReadsFrom`, with the reading point `ReadThrough` and `ReadThroughIDs` kept by `runstate.PullRequestFeedback.Act`), and any request for changes an earlier round had no room for (`newFeedback`, which reads whether a piece was acted on from its forge identifier alone, `runstate.PullRequestFeedback.Handled`, never from the newest time read; leaving out only what a factory of the product wrote — on the run's list of its writes, `runstate.PullRequest.Wrote`, or carrying the hidden mark, `factory.Identity.Mark` — and never testing the account, `ownWords`), lists the waiting runs from the run index (`runstate.Store.WaitingForPersonMerge`), first puts back each requested change an earlier build put to the Lead Product Manager instead of repairing it and that she has not answered (`EarlierChangeRequests`, `putBackUnanswered`, `runstate.FeedbackPutBack`; one she answered is read past with `runstate.FeedbackRead.Answered`), puts a requested change or a line comment to a repair round on the same run, at most `runstate.MaxForgeFeedbackItems` to a round with the rest recorded as carried (`forgeFeedbackRound`, `runstate.PullRequestFeedback.Carried`) (`runstate.State.PutBackForFeedback`, made live through `ReserveLive` and recorded as `runstate.State.ForgeFeedback`, or the narrow update `runstate.FeedbackRepairRefused` where the repair budget is spent), records what else it read with `runstate.FeedbackRead`, puts an ordinary comment on the development manager's list as a report (`listComment`), and records an approval as information only, telling the item before the approval is recorded as acted on and only where it does not already carry the note (`noteOnce`, `notesCarry`); `ContinueFeedbackRepairs` hosts the rounds it started through `Pipeline.Continue`, where `resumedDeveloperPrompt` hands the feedback back as evidence with the time the head it was left against was pushed (`forgeFeedbackRepairPrompt`, `headPushedAt`) and `handOverApproved` clears it once the repaired change is published |
| `epicmergedfeedback.go` | feedback on a member's merged pull request while the operator's naming of its epic is open: `Reconciler.TakeUpMergedFeedback`, run by the forge check, asks `EpicMergedFeedback.Members` for the members of the open namings (empty with epic mode off), finds each run whose pull request the harness recorded merged with its merge commit (`mergedPullRequests`, through the run store's `Runs`), reads what people said after the merge time the forge reports on the pull request by the open reader's rule (`newMergedFeedback`, `ownWords`), and, while the epic is not delivered, has each comment and the one correcting piece it owes written into the epic's progress (`EpicMergedFeedback.Owe`, `epicprogress.Store.MergedCommentRead`); once the epic is delivered each comment becomes one parked item for the Lead Product Manager (`EpicMergedFeedback.AfterDelivery`, `epicprogress.Store.DeliveredCommentRead`) |
| `forgecheck.go` | the forge check `yoyo forge-check` makes and the supervisor runs every `execution.forge_check_interval`, apart from the maintenance pass (`internal/forgecheck`): `Reconciler.CheckForge` settles the pull requests waiting for a person to merge them, settles the landed changes waiting for the team's merge (`SettleTeamMerges`), and then reads their feedback and that on tracked pull requests into the team's branch (`TakeUpTeamFeedback`), and that on the merged pull requests of the members of open named epics (`TakeUpMergedFeedback`, `epicmergedfeedback.go`), with `RetryAtNextCheck` set so a write that fails is not waited out inside the check (`recovering` in `recovery.go`) but made again by the next check, and `ForgeCheck.Failures` counts what the next check reads again |
| `declarative.go`, `workflow.go` | the delivery definition stepped beside a run (`observe`, `beginDeliveryTrial`) |
| `runsteps.go` | the definition a run is given, in words, for the picture of the steps of a run (`DeliverySteps`, read by `readmodel.ReadRunSteps`) |
| `landing.go` | developer's closure claims, `arrangeUndischarged` |
| `recovery.go` | `readWorkItem` and tracker read retries; `recoveringTrackerWrite`, `recordOutcomeOnce`: tracker writes read back before they are made again, and `waitOnTracker` once their window is spent; `createWorktree`: a tracker export that stalls while the run's worktree is prepared, waited out before any developer starts; `onceMore` / `againAfter`: a harness step with no recovery window of its own that fails on something that usually passes (`passingFailure`) is tried once more, recorded on the run, before it stops the run — a document or outside-file run's checkout (`cutOwnCheckout`), any other failure of a developer run's checkout, and a tracker write the window does not take |
| `forgewait.go` | an approved change whose merge step cannot reach GitHub waits for it, never ending and charged nothing. Before the promotion (`settleRemoteTarget`'s read of where the target stands) the step returns `forgeAwayError`, the lease goes back as `integrate` returns, and `promoteApproved` waits (`awaitForge`) and makes the landing again from the top. After it — the check and merge request, the question whether the pull request merged (`awaitMerge`), and the read that the target carries it (`publishIntegration`) — the step is asked again in place (`untilGitHubAnswers`), giving the lease back for each wait and taking it again before asking (`waitWithoutLease`, through `activeRun.promotionLease`). `recoveringReachable` returns a failure that never reached GitHub at once rather than waiting it out under the lease. Every wait is recorded as `runstate.ForgeWait` (the narrow update `runstate.ForgeWaitRecorded`), which frees the developer slot and is what status and the dashboard say. With `execution.merge_queue` on the run does not land its own change but is admitted to the queue and ends; admission's read of how the target is protected (`admitToMergeQueue`) is waited out the same way when GitHub cannot be reached (`gitHubWaitingQueueReader`), and only a read GitHub refused holds the change. The queue's own passes land it afterwards (`mergequeuepromotion.go`, `mergequeuerecovery.go`) and wait out GitHub being away themselves (`mergequeuegithubwait.go`), not through this wait |
| `leasewait.go` | the fifteen-minute limit (`leaseHeldWaitBound`) on the waits one promotion takes while holding its target's promotion lease, counted across every boundary: a run's `recoverFrom` and `waitOnTracker` (`recovery.go`) sleep through `activeRun.sleepWithinLeaseBound`, which gives the lease back for a wait that would pass the limit and takes it again before the boundary is asked again, recorded as `runstate.Retry.LeaseGivenBack` before the wait; the reconcile sweep finishes a merge the forge made — `settleQueuedMerge` (`reconcile.go`) and `finishPublication` (`publication.go`) — under the lease through `Reconciler.finishingUnderLease`, its `recovering` waits held to the same limit, and its `catchUp` (`converge.go`) using the lease it already holds |
| `provideroutage.go`, `usagelimit.go` | `requireBackendReady`, provider-away handling |
| `readingguard.go` | a reviewer the adapter did not start because its guard was not in force: `reviewChange` and the merge queue's `refusedReview` record the product's one `runstate` reading guard hold and its one report without charging the review. A developer run stops (`holdOnReadingGuard`) and records `runstate.ReadingGuardWait`, which gives its slot back; `continuationCandidates` (`schedulecontinue.go`) continues it once the hold has lifted (`readingGuardLifted`), and re-checks nothing about the hold itself. A document's landing, which holds no slot, waits in its own process (`waitOnReadingGuard`). A reviewer that starts on that provider lifts the hold and ends the wait |
| `launchsettings.go` | `requireLaunchSettings` (asked after `requireBackendReady` in `Pipeline.Run` and `resumeRun`): the developer's provider is asked whether its sandbox, notes guard and isolation settings took effect; `LaunchSettingsError`, the one report, and `Scheduler.launchSettingsHeld`, which passes over developer slots on the held provider while the product's `runstate.LaunchSettingsHold` stands |
| `supervision.go` | the management loop's own pass over role exchanges |
| `mergequeueadmission.go` | `(*activeRun).admitToMergeQueue` — with `execution.merge_queue` on, called from `promoteApproved` in place of `integrate` for every run, a document's and a pinned file's included: the earned gate is read (`integrationEarned`), the approved change committed and the run recorded at its integrating phase (`integratingForAdmission`, so a restart during admission is taken up at its promotion), then admitted through `queuemode.Admitter`, and the run ended succeeded and waiting (`completeQueued`; where the run's own record will not take the admission or that ending, the run is left in flight rather than failed, because the queue holds the change, and the next sweep ends it waiting, `leftInFlightForQueue`); a target that requires the forge's own merge queue, or whose protection GitHub answered with a refusal, holds the change instead (`holdFromMergeQueue`): the run stops at its promotion with cause `merge-queue-held` (`ErrMergeQueueHeld`), the item is blocked naming the setting, and one harness report is filed per condition (`reportMergeQueueHeld`). A protection read that cannot reach GitHub is not a hold: the run waits for GitHub and asks again (`gitHubWaitingQueueReader`, `forgewait.go`) |
| `mergequeueidentical.go` | a merge queue candidate whose files are identical to the head its run's review approved is not reviewed again: `identicalToApproved`, asked by `MergeQueueWorker.review` before any review session, compares the candidate's tree with the approved head's (`MergeQueueCandidates.CommitTree`) and, for a candidate of one entry where `approvalOfHead` finds the run's approval is of that head, records it as the candidate's review (`runstate.MergeQueueIdenticalApproval`, naming the run, both commits and both trees); `reviewedFilesStillIdentical`, asked by `queuePromotion.fresh` under the promotion lease, reads both trees from Git again before the target is changed, and `queuePromotion.reviewedFilesDiffer` sets a candidate whose files then differ aside to be built again (`runstate.MergeQueueReviewedFilesDiffer`) |
| `mergequeuesummaries.go` | what a merge queue candidate's reviewer is given from its run's record: the developer's summaries (`candidateDeveloperSummary`, `recordedEarlierSummaries`, the latter also what a run's own review is given) and the summary of the review that approved it (`candidateApprovingReview`), each said plainly where the record holds none |
| `mergequeuenote.go` | the note `completeQueued` writes on the item once the change is admitted, which records what the queue already holds and so never stops the run: `noteQueueAdmission` tries it with backoff, reading the item back before each try after the first, for at least one tracker call's bound (`mergeQueueNoteRetryFor`) under the run's context with its cancellation dropped, each wait recorded on the run as `runstate.RetryMergeQueueNote`; a note still not written is left on the run (`runstate.MergeQueueNoteOwed`, which makes the run outstanding until its change lands) and the run ends waiting on the queue as it would have; `Reconciler.retryMergeQueueNote`, called from `reconcileRun`, writes it at the next sweep |
| `mergequeuedriver.go` | `MergeQueueDriver` — what works the queues: `Pending` (queues with unfinished entries) and `Pass` (Recover, then SettleOutside, then the withdrawal of candidates on GitHub that main moved off (`mergequeuemovedmain.go`, also run from the worker's `TargetMoved` look), then the look for conflicts (`mergequeueconflicts.go`), then Promote, then Work, until nothing more can move now; a forge merge dropped, held past `triage.stuck_merge_age`, or that can never be made because a check on its candidate ended without judging the change again after being run again (`MergeQueuePromotion.Unjudged`, `mergequeuecheckrerun.go`), or whose checks failed other than only in untouched tests GitHub ran once more (`MergeQueuePromotion.ChecksFailed`, `forgererun.go`), or whose required check GitHub reports failed (`MergeQueuePromotion.RequiredFailed`, `mergequeueforgewait.go`), is withdrawn with `MergeQueuePromoter.Withdraw` and handed back to its run), and `TakeHeld` (`mergequeueheld.go`, plus `githubidentity.go` through `Identity`), recorded as `runstate.MergeQueuePass`. `ScheduleMergeQueues`, `startQueuePasses` and `collectQueuePasses` are how a `yoyo work` session runs one pass per queue beside its pulls; a pass that ends waiting goes round again on its own every `mergeQueueAgainEvery` (`mergeQueuePasses.work`) rather than at the next pull, so a merge the forge makes is noticed within minutes however long a pull takes, and stops going round once the session drains for a restart or ends (`settle`). A restart gives passes still in flight `queueStepGrace` to end their step before stopping them (`endQueuePasses`), and a pass its session stopped part-way records a wait, not a stop (`cutShortSays`). A pass that ends on the GitHub command line tool answering that it is not logged in (`gitHubNotLoggedIn`, from `resolvePublishing` in `publish.go`) ends waiting the first time and stops only when the pass before it ended the same way (`MergeQueueLoginAnswers`, kept in memory through `Logins`; `notLoggedInOnce`), and that stop names logging in as a credential only a person can give (`stopPersonOnly`). Every pass names each approved change its last choice held (`heldSays`), and one that would otherwise find nothing to move ends waiting on it. Each pass records when it got the queue moving (`queueProgress`, marked by the worker as a check stage or review begins) and whether it ended for a restart, which the account of what a move onto a new build cost reads (`runstate.BuildMoves`) |
| `intakequeries.go` | `ScheduleIntake`, `startIntakeRuns` and `collectIntakeRuns`: how a `yoyo work` session runs the project's scheduled intake queries (`internal/intake`) beside its pulls, at most one run per query in flight and holding no developer slot, collected at the top of every pull and waited out when the session ends |
| `mergequeuecheckrerun.go` | a check on a queued candidate's pull request that ended in the runner — cancelled by its own time limit, out of time, or never started — read while the forge holds the merge (`answerUnjudgedChecks`, asked first by `readHeldChecks` from `awaitForge` on the one reading it takes through `MergeQueuePromoter.Checks`; `judgedOnly` leaves the rest for the untouched-test judgment): the forge is asked to run it again once, the re-run written down first beside the queue, bound to the candidate's commit (`MergeQueuePromoter.Reruns`, runstate's `mergequeuereruns.go`, a file of its own so a build that does not know it never refuses the landing record) and marked refused there where the forge will not make it (`RefuseCheckRerun`); only a re-run recorded for the candidate's commit counts against it (`ranAgain`), and `readHeldChecks` hands it only a reading GitHub reports for that commit, saying it ignored any other (`otherHeadIgnored`); and one that ends that way again or cannot be run again, with nothing else still running, sets `Unjudged` for the driver to withdraw the merge at once; what it did is the pass's account, which status and the dashboard show |
| `mergequeuecheckstart.go` | a required GitHub check that never starts, or that GitHub skips or cancels, asked of GitHub once more (`MergeQueueChecksAsker`, `publish.GitHub.AskChecksAgain`), each request written down first beside the queue with the candidate and why (`MergeQueuePromoter.Reruns`, `MergeQueueWorker.Reruns`): under checks on CI, from `settleForge` (`askOnForge`), with the full local checks only once it has still not passed; on a merge GitHub holds, from `awaitForge`, or a candidate it would not yet merge directly, from `awaitMergeable` (`answerUnstartedChecks`), after `checkStartLimit`, with the stuck-merge limit counted again from the request and `MergeQueuePromotion.NeverStarted` set for the driver to withdraw it as a failure outside the change (`outsideFailureLead`, which `MergeQueueRunHandback.HandBack` reads to keep the run's passed checks and write no check failure). The same change withdrawn a second time — an earlier entry of the same run at the same approved head whose queued merge was confirmed withdrawn, or whose candidate was withdrawn with no merge asked for (`releasedAfterWithdrawal`) — is set aside for the development manager rather than handed back (`earlierWithdrawals`, in `handBack`, `mergequeuerecovery.go`); a repaired change has a new approved head and is not counted |
| `mergequeueforgewait.go` | what GitHub says a merge it holds for the queue is waiting on: `readMergeWait`, asked from `awaitForge` at every pass that finds the merge held, reads GitHub's account (`MergeQueueMergeWaits`, `publish.GitHub.MergeWait`) and keeps the latest reading per entry (`MergeQueueForgeReadings`, runstate's `mergequeueforgereading.go`), which the pass, the withdrawal for waiting past `triage.stuck_merge_age` and status say; a read that failed is kept as the reading and its time is left out of the wait (`ForgeHeldSince`), and a reading of a head other than the candidate's commit, or of none, keeps none of its checks and records the head it ignored (`IgnoredHead`); otherwise a required check that failed with none still running sets `RequiredFailed` (`requiredFailure`) for the driver to withdraw the merge at once, unless `readHeldChecks` finds the failure only in untouched tests and GitHub is running the failing job once more, which clears it |
| `mergequeuehandoff.go` | `MergeQueueWorker.recordHandoff` — as a candidate's checks begin, writes the wait from the queue's latest landing to that check (`runstate.MergeQueueHandoff`, one per landing, counted from the forge's own merge time where it gave one) for the queue's weekly figures |
| `mergequeueorder.go` | the order the queue takes its next entry in (`queueOrder.choose`, asked by `MergeQueueWorker.next` and `MergeQueuePromoter.next` alike, so the entry verified is the entry landed): an entry already being checked or reviewed, or checked and reviewed and waiting to land (`entryInProgress`; a candidate checked ahead counts only once the entry it was built on has landed as exactly the candidate it was built on, so the target is its base, and only once its own checks and review have finished, so one whose base never landed or whose checking ahead stopped part-way does not jump the order), then a code entry brought up to date after a conflict at landing, alone and the one whose latest hand-back for a conflict came earliest first (`MergeQueueRuleReturned`, decided at each choice by `queueConflicts.turn` (`mergequeuelastconflict.go`) from the change's latest conflict and whether an earlier entry of the run admitted since that hand-back had a candidate built, which spends the turn; `queueOrder.records` carries the queue's records, and without them no entry takes the turn; a document never does; `MergeQueueChoice.HandedBackAt` is said in `Why`), then priority 0 code (the age rule that once sent an entry waiting four hours first is removed; `MergeQueueRuleAged` is kept only so records of its earlier choices read) with no document beside it, then documents, each only where no code entry admitted before it is waiting, whether it heads the candidate or shares one (`notBehindCode`, `behindCode` in `mergequeuedocumentbatch.go`), so a document never takes the turn of code already waiting, then other code by priority, then code whose priority could not be read; when the last candidate the queue landed was a document and ordinary code waits, the document rule is passed over for that one choice (`lastLandingWasDocument` reads that from the landing the queue confirmed last and the choice recorded on its candidate, `MergeQueueSelection.Document`, so a restart chooses the same; a choice made checking ahead reads the entry it is built behind), and the choice says so (`MergeQueueChoice.DocumentPassedOver`); within the priority 0 rule and within each priority, an entry whose work item the Lead Product Manager placed first (`beads.WorkItem.PlacedFirst`) goes ahead, earliest placement first (`placedFirst`), never past an entry in progress, and the choice records whether a placement decided it (`MergeQueueChoice.PlacedFirst`); whether an entry is a document is read from the paths its approved head changes against its run's base (`documentKind`, through `changeIsDocument` in `documentpublication.go`, the test the document landing route uses), never from its recorded kind; the tracker is read at choosing time, every waiting entry's item in one call where the tracker can (`readEntryItems`, through `itemBatchReader` in `itembatch.go`, which `HarnessRunItems.ShowMany` satisfies over `beads.Client`), and an entry that cannot be read is ordered by what was last read for it — priority, placement and the items holding it back, with when each was read (`QueueReadings`, one value for the process, set in `internal/cli/run.go` so every scheduler pass shares it) — under the same rules as if just read, while an entry nothing is remembered for goes last among code in admission order, the choice naming both sets; `MergeQueueChoice.Why` states the rule that chose in plain words, and each candidate the worker builds records it as `MergeQueueGeneration.Selection`, with whether the entry is a document, whether a placement decided it and whether the document rule was passed over (a candidate built ahead records `aheadSelection`, with whether it is a document); `MergeQueueChoice.Order` is every waiting entry in the order the rules take them, and `MergeQueueChoice.Places` the same entries each with the rule that puts it at its place, its priority, whether a placement put it ahead and whether it waits on another entry's item (`rankAll`), which the driver records on the pass (`queueChose`, `MergeQueueChoice.Recorded`, `runstate.MergeQueuePass.Order`) and `yoyo status` and the dashboard show the entries in, with the rule that put the first one first (`readmodel.inChosenOrder`) and each entry's place, rule and wait (`readmodel.QueueOrderPlace`); a waiting entry a returned change's hold covers is passed over (`mergequeuehold.go`), a choice that finds every waiting entry held chooses nothing (`MergeQueueRuleAllHeld`), and each held entry is named in `MergeQueueChoice.Held`, which the pass records (`runstate.MergeQueueOrder.Held`) and status and the dashboard show on the held entry (`readmodel.sayHeld`) |
| `processlimit.go` | a run that held more processes than one run may (`execution.ProcessWatch`): `watchProcesses`, which every developer and reviewer session and every check of a run is started with; `recordProcessStop`, which puts each stop on the run with `runstate.ProcessStopRecorded`; `toldOfStop`, which marks a stop told once the developer's session shows its refusal and ends the session where the mark cannot be saved, and `openWithUntoldStops`, which opens the run's next prompt with what a session ended without being told, both through `markStops`; and `finishEndedSession` with `endedSessionFailure`, which hand a developer session the harness ended back as a failing check, as `pushrefusal.go` does a refused push |
| `machineshort.go` | a check the machine failed for want of room to start programs, waited out and run again: `runChecks`, which a run's check stages, the rerun of untouched tests, its base run and the merge queue all run their checks through; `machineLedger`, where each keeps what was spent; and `blockOnMachineShort`, the run's stop once it is spent |
| `mergequeuemachine.go` | the queue's side of the same: the waits kept on the generation, the one report and the hold on the whole queue once the time is spent (`stopForMachine`, `machineStillShort`, kept with the queue's long waits), nothing checked ahead beside a wait, and the entry leaving the queue once the reruns are (`mergeQueueMachineGivenUp`) |
| `mergequeuelongwait.go` | the one report a day's wait earns: once a waiting entry has waited 24 hours since admission (`mergeQueueLongWait`), `MergeQueueWorker.reportLongWaits`, called after each choice the worker makes, files one warning for the Lead Product Manager naming the entry, its work item, its priority, its place and its wait, and marks it in the queue's `long-waits.json` (`runstate.MergeQueueLongWaits`) before filing, so a restart never files it twice; a report not kept takes its mark back, and an entry that has left the queue is forgotten |
| `mergequeueheld.go` | `MergeQueueHeldChanges.Take` — takes up the changes the queue held: reads them off the docket, asks the forge again per target (`stands`), and once the requirement is gone or the switch is off clears the queue's refusal and resumes each held run at its promotion in the order they were held, through `IntegrationResumer`; a change refused because the queue's own record was over its size limit (`merge-queue-full`) is held the same way and resumed once `RoomForAdmission` finds room (`full`) |
| `mergequeuedeclared.go` | the checks a project declares for the queue (`config.MergeQueueChecks`): `Pipeline.declaredQueueChecks` gives the candidate exactly that list, recorded with its digest (`runstate.MergeQueueCheckConfiguration.Declared`), and adds the narrowed race check (`config.MergeQueueRaceCheck`) where `raceOwed` finds the approved head has no passing result of it and the change touches Go; `queueDeclaration` is what `mergeQueueStandsIn` reads at the promotion, and `MergeQueueWorker.check` runs the added check told only the packages the change touches (`addedRaceCheck`, `raceNarrowing`) |
| `mergequeuedrafts.go` | a candidate's pull request kept a draft until the harness merges it (docs/designs/merge-queue-landing-through-github.md, "A candidate's pull request cannot be merged before the harness is done"), through `MergeQueueCandidateDrafts`, which `publish.GitHub` satisfies (`internal/publish/draft.go`): `openPullRequest` and the worker's `pushForForge` open it with `EnsureDraft`; `mergeReadiness` reads a request GitHub calls DRAFT through `draftReadyToMark`, and `mutateTarget` marks it ready under the lease just before the merge (`markReady`, written first as `MergeQueuePromotionAttempt.MarkedReady`, then GitHub read until it would merge, or back to draft); `pushCandidate`, `pushForForge` and `withdrawnAside` (`mergequeuerecovery.go`) return it to draft first (`backToDraft`, `draftPushWait`), and so does `withdraw` for an entry with no landing attempt standing, whose pull request the worker opened (`entryBackToDraft`, `candidatePullRequest`); a merge a person made is found where it moved the remote (`personMerged` in `fresh`) or before the entry is built again (`candidateMergedOutside`, from `settleOutside` in `mergequeueoutside.go`), recorded as theirs (`MergeQueueLanded.ByPerson`, `MergedBy`, `NotMarkedReady`), and, where the harness had not marked it ready, reported once as critical for the development manager (`reportUnreadyMergeOnce`, written down as `MergeQueueLanding.UnreadyMergeReported`). An entry handed to GitHub's own merge queue is not kept a draft |
| `mergequeuemovedmain.go` | watching for a moved main (docs/designs/merge-queue-landing-through-github.md, "When main moves after a candidate was sent to GitHub"): `MergeQueuePromoter.withdrawMovedCandidates`, run on every pass after `settleOutside`, and `withdrawMovedUnder`, run from the worker's `TargetMoved` look while it verifies an entry, find each candidate on GitHub and not landed (`sentCandidates`: a standing attempt landing through the pull request that pushed its candidate and asked for no merge, `attemptSent`, or a newest generation pushed only for GitHub's checks) whose base is no longer main's tip. Main is read locally, and where a candidate stands on it, on the remote as the merge step reads it (`remoteMovedFrom`, `VerifyRemoteTarget`), bringing the local target onto it under the promotion lease (`followRemote`); a local branch that cannot follow leaves the candidates as they are and says so. A candidate whose own pull request GitHub reports merged is left to be recorded as a landing (`mergedOnGitHub`). Each other one is returned to draft with merging when ready turned off first (`withdrawSent`, `withdrawFromGitHub`, `disableAutoMerge`), then set aside as drift with its generation invalidated naming the new tip (`queuePromotion.drift`), or, pushed only for checks, its generation invalidated, so the worker builds it again; nothing is charged. `remoteMovedOff` is the promotion's reading of whether the remote moved off an attempt's base, which turns GitHub reading a candidate as conflicting (DIRTY) in `mergeReadiness`, refusing its direct merge in `mutateTarget`, or a refused merge found in `notMade`, into drift where main moved |
| `mergequeuewhole.go` | the queue standing in for a run's whole check of its merge candidate: `leftToQueue`, the checks a run that left that to the queue (`runstate.ChecksPassed.WholeLeftToQueue`) adds to the queue's checks of its candidate; `mergeQueueStandsIn`, the promotion's last reading of the same before it lands; `mergeQueueWholeBy`, what the landed run records as the check that stood in |
| `mergequeuewait.go` | what the sweep makes of a run whose approved change was admitted to the harness's merge queue and has not landed (`waitsOnMergeQueue`, asked by `Reconciler.settle` before any reading that could call it interrupted): `settleMergeQueueWait` reads the queue (`Reconciler.MergeQueues`, `ReconcileMergeQueues`) and leaves the run waiting while its entry stands, ends a run whose process died after recording the admission as waiting, reads the landing record of an entry that has left the queue, so a hand-back the queue recorded and has not yet given to the run is left for the queue to give and one it already gave is named as the reason, and stops a finished run whose entry is gone or was let go without landing, saying so (`stopLeftByMergeQueue`); a run in flight whose entry is not standing is a handed-back change under repair and is left to the rest of the sweep. A run in flight at its integrating phase whose record names no admission is asked of the queue too (`admissionUnrecorded`, `adoptUnrecordedAdmission`): where the queue holds an entry for it, the admission is written onto the run and the run ended waiting, so a change the queue holds never reads as an interrupted run. `cleanupCommit` is the commit a landed run's branch and worktree are proven against: the approved head where the queue landed its own merge commit |
| `mergequeueoutside.go` | `MergeQueuePromoter.SettleOutside` — before a candidate is built, a waiting entry whose run's own pull request the forge reports merged, or whose approved head the target already holds, leaves the queue as landed outside it (`runstate.MergeQueueLandedOutside`, `landedOutside`), with the landing recorded on the run as its integration and on the item, which is settled as any landing is (`recordLandedOutside`, `MergeQueueRunCompletion.RecordOutside`); one whose pull request was closed without merging is released and handed back to its run for the development manager (`closedOutside`). No check runs for either, and the driver asks the forge about each entry once a pass |
| `mergequeuestopped.go` | what is done about an entry the queue stopped on: `MergeQueuePromoter.Retry` and `HandBack` (`yoyo queue retry`, `yoyo queue hand-back`), and `ReleaseHead`, the development manager's `queue` action, which releases the entry at the head whatever stopped it, handing it back (`handBackStopped`) or, where the target already holds its approved commit, ending its turn as landed outside the queue through the same record `mergequeueoutside.go` writes (`releaseLandedOutside`), or setting it aside with nothing written to its run's record and the run put on her list of stopped runs (`setAsideStopped`, finished by `MergeQueueRunHandback.reportSetAside` and `Docketer.RecordSetAsideRun`, whose entry `runstate.SetAsideRunEntry` builds and marks so the docket lists it apart from the run's stops), with who released it and why in the reason; a set-aside, or a landing at a commit she names, is also taken for an entry a pass cannot get past that is not the head, such as one landed in another entry's candidate, which writes only her `runstate.MergeQueuePassedOver` record on it (`passOver`); `mergequeuereadmit.go` puts a set-aside change back in the queue at the same approved commit (`ReadmitSetAside`, her `readmit` answer), refused where the one decision on what may start says its item may not go on |
| `mergequeueretire.go` | `MergeQueuePublicationRetirer.Retire` — after a landing, deletes the queue's candidate branch and closes the run's own pull request and deletes its branch (`retireRunRequest`), recording `superseded` on the run |
| `mergequeueevidence.go` | The worker's protected-path check over the exact candidate (`checkPaths`) and the base check of a check that failed on it (`checkBase`, `knownGreen`, `fileRedBase`) |
| `mergequeueforgefailure.go` | What GitHub's log says about a required check that failed on a queue candidate: `readForgeFailures`, called from `settleForge` (`mergequeuequick.go`), reads each failed job's log through `CIForge.CheckOutput` and records on the generation (`runstate.MergeQueueCIEvidence.Failures`) the failing tests it names, each with its package and judged against the candidate's paths (`judgeForgeLog`, by `forgeTestTouched`), and the failing tests' own lines ahead of the end of the log (`forgeLogText`, in `cichecks.go`), or why it could not be read; `forgeFailure` puts it on the hand-back |
| `mergequeueforgechecks.go` | The forge's required checks read for the exact candidate commit and recorded on the generation (`readCIChecks`), and whether they still count as the full check at merge time (`ciChecksCount`, decided by `MergeQueueGeneration.CIChecksCount`) |
| `mergequeuequick.go` | The queue under checks on CI: a code entry's candidate runs only the quick local checks and, where owed and no required check is a race check, the narrowed race check (`Pipeline.quickQueueChecks`, chosen in `Pipeline.mergeQueueChecks`), with the forge's required checks recorded on the check set (`ForgeChecks`) so `MergeQueueGeneration.Gate` needs them passed on the exact candidate; the candidate is pushed and its pull request opened as its quick checks start, called from `verify` (`pushBesideQuickChecks`, `pushForForge`; a step of the push that cannot reach GitHub is tried in `pushForForgeOnce` and waited out on the queue's paced intervals as `mergeQueueGitHubWaiting`, `mergequeuegithubwait.go`), and once they pass the review runs while the forge is read and a failing required check stops it (`reviewBesideForge`, `reviewWhileWaiting`), the reading and each failed check's result at the base are recorded (`settleForge`) and read by recovery (`forgeFailure`: a failure in a test GitHub's log puts in a directory the change touches is the change's whatever the base did, and one the base fails too in no such test is the target's, which `runstate.MergeQueueGeneration.WaitsOnTarget` steps aside as it does a local check its base fails, so the entries behind go on); a check the forge cannot settle has the entry's next candidate run the full local checks (`fallBack`, `forgeChecksFellBack`) |
| `mergequeuetransfer.go` | `MergeQueuePromoter.Transfer` — the explicit move of an entry between the harness's queue and the forge's: confirmed withdrawal, a release naming the mode, and readmission in the same place (`runstate.MergeQueueStore.Transfer`) |
| `mergequeueshare.go` | which waiting code entries share the chosen entry's candidate (`queueOrder.share`, docs/designs/merge-queue-design.md, section 5.2): up to `execution.merge_queue_code_batch` (`queueOrder.codeBatch`), taken from `MergeQueueChoice.Order` after the first, passing over a document, an entry already being checked, a code entry brought up to date after a conflict, an entry in a part of a split (`mergequeuesplit.go`), one held for a returned change (`queueOrder.heldFor`), one whose files cannot be read, other code where the first is priority 0, one whose item depends on an entry not yet landed, one sharing a file with the candidate, and one past the reviewer's limit on a change (`changeSize`, through `queueOrder.sizes`, which only the worker sets); the first goes alone where it is a document, in progress, returned, or unreadable. `MergeQueueChoice.SharedWith` and `NotShared` carry the answer, said in `Why` (`sharing`) and recorded on `runstate.MergeQueueSelection`. The worker builds one candidate of the first entry and those that share it (`MergeQueueWorker.build`, `mergequeueworker.go`); a document's candidate is `mergequeuedocumentbatch.go`'s |
| `mergequeueworker.go` | `MergeQueueWorker.Work` — the merge queue's worker up to promotion: picks the entry the order puts first (`mergequeueorder.go`), builds or reconciles its candidate generation (`current`, `reconcile`; a candidate of several entries applies the first entry's head and each sharing entry's in order (`build`, with `candidateOthers` keeping a rebuilt candidate's entries where its first was already being checked, `candidateAuthors` naming the session that wrote every entry's change among those its reviewer must not be, and `candidateMessage`), runs every check any of them would run alone (`Pipeline.candidateQueueChecks`, `mergequeueadmission.go`), and where one head of a code candidate would not merge reports that entry (`MergeQueueVerification.ConflictEntry`, `conflictedEntry`) for the driver to hand back alone while the rest are built again without it; the promotion holds every entry's run to the same check (`mergeQueueStandsIn` over `listedOthers`) and the pull request names each entry (`candidatePullRequestTitle`, `candidatePullRequestItems`, `mergequeuedocumentbatch.go`); a generation whose checks were cut off has the target fetched first (`checksToResume`, `fetchBeforeResuming`, through `MergeQueueWorker.Fetch`), is built again where the target moved and otherwise taken up again, and says which on the pass's record (`resumedSays`, `MergeQueueVerification.Resumed`); a candidate checkout stopped at its time limit or refused by Git is removed and asked for again within the call, up to `maxMergeQueueCheckoutAttempts`, each retry said in `CheckoutRetries`), asks the protected-path gate of it (`checkPaths`), runs the configured checks (`check`; each check that fails keeps its failing tests, judged against the paths the candidate changes, and the end of its output with secrets removed, `recordFailedChecks`) and, where one fails, runs it on the target at the candidate's base (`checkBase`), has an independent review (`review`) of exactly that candidate, and rebuilds when the target moves (`moved`). An entry whose failing check fails on its base too steps aside until the target moves, and a head that will not merge is reported as `Conflict`. Each stage passes the operator's pause (`paused`), the review also the provider checks a run's review passes (`reviewerReady`), and every process a stage starts is written down and holds the stage's hold (`launches`); a restarted worker waits on a stage still running (`awaitUnfinished`). The generation record and its `Gate` are `internal/runstate/mergequeuegeneration.go`, and the hold is `internal/runstate/mergequeuehold.go` |
| `mergequeuecandidatereview.go` | the review of a candidate of several entries: `candidateItems` reads each entry's queue record and work item, `severalCandidateReviewContext` gives the reviewer each item under a heading naming its entry id, and `reviewCandidateEntries` is the list on `review.Request.CandidateEntries`, which offers the reviewer `Verdict.Refuses`; `MergeQueueWorker.ask` uses them for a candidate of several and records the refused entries, and a candidate of one entry is reviewed exactly as before; `Pipeline.candidateIntakeMessages` adds, after every entry's context and after the invariants are chosen, the message each item was started from through `intakeMessageEvidence`, one section per such item for a candidate of several |
| `mergequeueahead.go` | checking the next candidate while the current one is checked (`MergeQueueWorker.CheckAhead`): `aheadCheck` (`start`, `halt`, `collect`) runs `checkAhead` beside the current candidate's stages under the same worker lease, building on the current candidate the candidate of the entry the queue's order would take once the current one has landed (`nextAhead`, through `MergeQueueWorker.chooseNext`), `aheadGeneration`, `build` with `runstate.MergeQueueAhead`), only where a candidate lands as its own commit (a project that does not publish); a candidate whose base did not land is invalidated as `runstate.MergeQueueBaseNotLanded` by the worker (`moved`, `current`), the promotion (`drift`) or recovery (`MergeQueuePromoter.settleBuiltAhead`), and charged nothing |
| `mergequeuepromotion.go` | `MergeQueuePromoter.Promote` — the merge queue's promotion: lands the verified candidate of the entry the same order puts first among the unfinished (`next` chooses through `queueOrder`, as the worker does) (`begin`, `verified`, `path`), or takes up an attempt an earlier process left (`observe`, `notMade`). Mutations of the target happen under the promotion lease after everything is read again, the protected-path gate over the exact candidate among it (`mutateTarget`, `fresh`, `refusedPaths`). A candidate's merge is asked for directly, never with merging when ready, and only once GitHub reads the pull request as mergeable now (`mergeReadiness`, through `MergeQueueMergeStates`); while it does not, the wait is given a held merge's limits once the lease is given back (`awaitMergeable`: its checks read through `readHeldChecks`, and `MergeQueuePromotion.NotMergeable` with `ForgeHeldSince` counted from the pull request's opening, which the driver withdraws past `triage.stuck_merge_age`); GitHub reading it as behind the target, or refusing it as not up to date or because the target moved during the merge, is drift, and so is GitHub reading it as conflicting or refusing it otherwise where the remote target is found off the candidate's base (`remoteMovedOff`, `mergequeuemovedmain.go`); drift returns a candidate's pull request to draft with merging when ready off before it is written down (`drift`, `withdrawSent`); a direct merge found not made after GitHub could not be reached is set aside for a fresh attempt (`notMade`); publishing the candidate (`pushCandidate`, `openPullRequest`) and waiting on the forge (`awaitForge`, which reads a held merge's checks through `readHeldChecks`: a check that ended without judging the change is run again once (`answerUnjudgedChecks`, `mergequeuecheckrerun.go`), a failure only in untouched tests has GitHub's job run once more, and any other failure is `MergeQueuePromotion.ChecksFailed`, which the driver withdraws at once) happen outside it. A target that moved is drift (`drift`, `driftFrom`). A confirmed landing (`confirm`, `confirmWith`) is followed locally (`follow`) and completed part by part (`recordCompletion`, `MergeQueueRunCompletion`, which closes the item only where the run's landing claim and approval discharge it). Recording the work item is bounded by `mergeQueueWorkItemBound`; one not recorded in time is reported as `Unrecorded`, passed over for the rest of the call so the entry behind it is promoted, and tried again first at the next call, and the driver ends such a pass waiting so it goes round again. The landing record is `internal/runstate/mergequeuelanding.go`, and the Git half is `internal/gitworktree/queuelanding.go` |
| `mergequeuerecovery.go` | `MergeQueuePromoter.Withdraw` and `MergeQueuePromoter.Recover` — the merge queue's withdrawal and failure recovery. A queued merge is taken back before the change is handed anywhere: the withdrawal is written down, the forge is asked (`MergeQueueWithdrawer`, `DisableAutoMerge`), and only the pull request's state settles it (`withdraw`, `withdrawQueued`); a merge that landed first is completed through the promotion's own path (`withdrawalLanded`). `ClassifyMergeQueueFailure` reads a failed candidate as a defect of the change, the target's known failure, drift, infrastructure, or unreadable evidence; only a defect ends the entry's turn, with a handback decided from the run's own repair counters (`decide`) and given to its run once (`handBack`, `MergeQueueRepair`): `MergeQueueRunHandback` records the failure and a blocker on the same run and dockets it for the existing repair continuation; a failed check's tests and output (`runstate.MergeQueueFailedCheck`) go on the hand-back, the run's `CheckFailure`, the item's note and the docket. A withdrawal made for anything else releases the entry (`release`), ending its turn; one released for a transfer is admitted again in the other mode, and any other is handed back to its run (`runstate.MergeQueueHandback.GoesToRun`). A release that says nothing about the change, given to an approved developer's run, stops that run at its promotion with cause `merge-queue-released` and its approval, checks and commit kept (`resumesFromKeptCommit`), which the harness's own resumption (`transportresume.go`) takes up ahead of fresh work and admits to the queue again; a candidate whose checks failed is released for the development manager instead (`WithdrawFailedChecks`), and `Pipeline.refuseFreshOverKeptApproval` refuses a fresh run of an item whose approved change is kept so. A head that would not merge is handed back by `HandBackConflict` (first as the run's catch-up, `mergequeuecatchup.go`), and a handback no single run can take up is put on the docket (`MergeQueueRepair.Report`). The hand-back is saved on the run before the item's note is written, and the note is written only where the item does not already carry it (`noteAndDocket`, `noteOnce`); what became of the change (`runstate.MergeQueueHandbackBecame`) is answered by `HandBack` from the run as it was left (`becameOf`, `takenUpSince`) and saved by `handBack` with when it was given; a hand-back the run's record refuses (`MergeQueueHandbackRefusedError`) is set aside on the landing and reported for the development manager rather than stopping the queue |
| `mergequeuedocumentbatch.go` | waiting document entries landing together (docs/designs/merge-queue-design.md, section 5.1, "Waiting documents land together"): `documentsInOrder` orders the document rule (an entry still to be tried alone after a failed document candidate first, by `runstate.MergeQueueTryAlone` read through `queueOrder.tryAlone`, then placed items, then admission order), and `queueOrder.documentBatch` adds further documents up to `maxDocumentBatch`, passing over one already in progress, held, unreadable, dependent, still to be tried alone, admitted after code still waiting, sharing a file, or past the reviewer's limit; `MergeQueueChoice.SharedWith` and `NotShared` carry the answer, said in `Why` (`documentSharing`). The worker's `build` applies every chosen entry in order and drops a further document that conflicts with the target (`withoutConflicting`), adding each entry's author to the candidate's authors (`candidateAuthors`); `Pipeline.refusedEach` (`mergequeueevidence.go`) judges each entry's paths by its own item's grants, for the worker and again under the promotion lease; `carriedEntries`, `candidatePullRequestTitle` and `candidatePullRequestItems` name every work item on the candidate's pull request |
| `mergequeuerefusedentries.go` | a candidate of several entries whose review refused some by name (`runstate.MergeQueueReviewEvidence.RefusedEntries`): `Recover` sends a failure carrying `MergeQueueFailure.RefusedEntries` to `handBackRefused`, which writes a hand-back on each refused entry's own landing record (`decide`, under that entry's run's counters) and gives it to that entry's run, hands back no other entry, and, where the first entry was not refused, sets the candidate aside (`runstate.MergeQueueEntriesRefused`) so the rest are built again without the refused ones, and for a code candidate makes the rest one part of a split (`unrefused`, `writeSplit`, `mergequeuesplit.go`); a document candidate that failed a check or was refused as a whole (`splitsDocumentCandidate`) is set aside (`runstate.MergeQueueCandidateSplit`) by `splitDocumentCandidate`, which marks every entry's landing record to be tried alone and hands back none |
| `mergequeuesplit.go` | a failed code candidate of several entries halved until the entry at fault is found (docs/designs/merge-queue-design.md, section 6.2, "When a candidate fails"): `Recover` sends a failure naming no entry (`splitsCodeCandidate`) to `splitCodeCandidate`, which cuts the entries in two (`runstate.HalveEntries`) and `writeSplit`s them: each waiting entry's landing record is marked (`runstate.MergeQueueSplitMark`) and then the split is written on the failed generation with its invalidation (`runstate.MergeQueueSplit`), handing back and charging nothing. The order reads each waiting code entry's part at every choice (`queueOrder.splitPart`, where the first candidate built for a part after the split decides who is in it, and a split that cannot be read is named in `MergeQueueChoice.SplitUnread`); `rank` takes the parts by `MergeQueueRuleSplit` after priority 0 code that is in no split and before every numbered rule left, newest split first (`splitPart.before`), and the part carries only its own waiting entries (`splitPartOthers`, said in `splitSays`). `entriesLeft` finds the further entries of a candidate that left the queue, which the worker's `current` and the promotion's `begin` set aside (`leftInvalidation`) so it is built again without them |
| `mergequeuegithubwait.go` | the merge queue's landing and recovery passes waiting out GitHub being unreachable, as a run's merge step does. Each step that meets GitHub — the candidate branch read and push, opening the pull request, the remote target check before the merge (`fresh`), the merge and the later look at whether it was made (`observe`), confirming the landing (`confirm`, `confirmWith`), the follow (`follow`), and a withdrawal (`withdrawQueued`) — wraps a failure `recovery.Recoverable` recognises, or a push that ended unanswered, as `queueGitHubAway` (`gitHubAway`, `gitHubAwayOK`). The login check that decides how the target lands (`queuePromotion.path`) is wrapped the same way when it failed without saying the tool is not logged in (`publish.ErrLoginUnanswered`). `Promote`, `Withdraw` and `recover` read the queue's wait first (`waitingOnGitHub`: a try not yet due asks GitHub nothing) and turn such a failure into a recorded wait (`settleGitHub`, `runstate.MergeQueueGitHubWait` beside the queue, `MergeQueuePromoter.GitHubWaits`) on `recovery.Interval`, set as `MergeQueuePromotion.GitHubWait` and carried onto the pass (`runstate.MergeQueuePass.GitHubWait`); the driver ends the pass waiting and `nextPassIn` sleeps until the next try. An unanswered push, pull request or merge found not made while waiting is asked for again (`notMade`), a direct merge by a fresh attempt and the rest in place. The worker's push of a candidate for GitHub's checks (`pushForForge`) waits on the same intervals but keeps its wait on the candidate's own record (`runstate.MergeQueueGeneration.ForgePushWait`, saved with `RecordGeneration`), never in the record beside the queue: it records the next try (`waitForGitHubToPush`), asks GitHub nothing before it is due, ends its call waiting with it (`mergeQueueGitHubWaiting`, `MergeQueueVerification.GitHubWait`, which the driver puts on the pass), and a try GitHub answers takes it off; the push beside the quick checks records no wait and leaves a failed try to the push after them (`pushForGitHub`). A wait failing `mergeQueueGitHubWaitReportAfter` tries files one warning for the development manager (`reportQueueGitHubWait`) |
| `mergequeueconflicts.go` | finding a conflict as soon as the target moves: `handBackConflicts` merges every waiting entry's approved head onto the target in memory (`gitworktree.Manager.MergeTree`), with no check, and hands back each that conflicts through `handBackConflict` (`mergequeuerecovery.go`); asked in every step of a driver's pass and, while a candidate is verified, every `targetWatchEvery` (`MergeQueueWorker.watchTarget`, `TargetMoved`); `MergeQueueMergeTests` remembers what merged cleanly onto which target |
| `mergequeuecatchup.go` | a head the harness's queue could not merge only because the target moved under it: `MergeQueueRunHandback.catchUp`, asked by `HandBack` before its stop, gives the run its next reconciliation attempt (`runstate.State.UseReconciliation`, up to `runstate.MaxReconciliations`) instead — adopted under its lease and made live again at its developer attempt through `MergeQueueCatchUpRuns.ReserveLive`, with the conflict recorded as that attempt and a resumption of cause `merge-queue-behind` (`catchUpState`), and the item told once (`noteCatchUp`); `ContinueUpdates` hosts it (`catchUpNotTakenUp`, and `updateLostItsHost` if its process ends part-way), and the resumed run reconciles, re-earns its checks and review, and is admitted to the queue again. The sweep keeps the checkout and branch of a run waiting in the queue until the queue has finished handing its change back (`Reconciler.awaitsItsArtifacts`, `queueHandedBack`, `converge.go`); a run whose checkout is missing all the same has it rebuilt from its kept branch at the approved head first (`rebuildCheckout`, through `MergeQueueCatchUpCheckouts`), and is refused only where the branch, the head, or work the branch does not hold is missing. `catchUpRefusal` is why a hand-back gets the stop instead, which the stop says; a full harness or a held run is `MergeQueueCatchUpWaiting`, left owed for a later pass |
| `mergequeuecheckcatchup.go` | a change whose candidate failed a configured check, the queue's own or one GitHub requires, while the target alone passed it at the candidate's base (`runstate.MergeQueueHandback.BasePassed`, set by `ClassifyMergeQueueFailure` and `forgeFailure`): `MergeQueueRunHandback.catchUp` (`mergequeuecatchup.go`, the one way a catch-up is started), asked by `HandBack` before its stop, gives the run its one attempt to catch up (`runstate.QueueCheckCatchUp`) — adopted under its lease and made live at its developer attempt with the failing check as its repair input and a resumption of cause `merge-queue-behind` (`checkCatchUpState`, `runstate.State.PutBackToCatchUpWithFailedQueueCheck`), the item told once with the failing tests (`mergeQueueCheckCatchUpNotes`). The resumed run (`resumeRun`) moves the change onto the target through `moveOntoTargetForRepair` (`noteCheckCatchUpMoved`), hands the session that wrote it `queueCheckCatchUpPrompt`, counts no repair attempt, replaces its published branch (`reconcilingPublishedBranch`), re-earns its checks and review, and is admitted to the queue again; `ContinueUpdates` hosts it (`catchUpNotTakenUp`, `runstate.State.MakingQueueCheckCatchUp`). `checkCatchUpRefusal` is why a hand-back gets the stop instead, a second one of this kind among them |
| `mergequeueconflictwait.go` | what comes before that attempt: `waitForAhead` holds it, on the run's record (`runstate`'s `conflictwait.go`), until `MergeQueueReturns.Hold` finds the change holding its files with no candidate on them under way and no entry on them its item depends on, or until its two hours of holding are used; a change that waits to hold names the change ahead of it in the list; `rejoin` admits a change that merges again at the same approved head; `askForSlot` and `slotsOwedToReturned` leave the next free slot for a returned change ahead of fresh work. Tried again at each pass, and during a candidate's checks by `giveReturned` (`mergequeueconflicts.go`) |
| `mergequeuelastconflict.go` | the latest conflict each change met, whether the queue found it or the change's own run did before it joined: `readConflicts` reads one queue's entries and landings once a choice, `queueConflicts.latest` answers from them and the run's `ConflictHandbacks` (a conflict on both records is one, at the landing's time), and both the next turn (`turn`) and the holds (`returnedChanges`) read it, so the two rules count the same conflicts |
| `mergequeuehold.go` | the list of changes handed back for a conflict and the files each holds (docs/designs/merge-queue-design.md, section 4.2): `returnedChanges` finds them at every choice from the conflicts `mergequeuelastconflict.go` read, among the runs in the queue and the runs in flight that have not joined it yet, `returnedList` orders them (earliest hand-back first, after the returned changes their items depend on; earliest of all where every one left depends on another), `decideHolders` gives the files to the first with time left, `recordHolds` writes each spell of holding, and the change ahead a change waits for, on its run's record (`runstate.ConflictHoldRecorded`) while the run waits on the queue; a change whose run is live holds without a record and is charged from its attempt's start or its last spell's end (`impliedSpell`), written once the run waits again, and `heldEntries` says which waiting entries are held, never a change that has joined since its conflict or holds the next turn, an entry the holder's item depends on, priority 0 code, or an entry whose files cannot be read (`queueHolds.unreadable`); `queueHolds.heldFor` answers `queueOrder.heldFor` from the holds, so a held entry never shares another entry's code candidate (`mergequeueshare.go`) |

## Tests

`pipeline_test.go` and `schedule_test.go` mirror the two big files; the
scheduler's tests that reach nothing unexported are in `scheduletests/`, with
the fake scheduling harness exported in
`internal/orchestrator/testharness/schedule.go`, and the merge queue's,
the driver's among them, are in `mergequeuetests/`. Shared
fakes are in `orchestratortest/`. Prefer `rg -n 'func Test.*<Topic>'` over
reading the test files from the top, and search the subdirectories too: tests
that reach nothing unexported here are moving out, a subject at a time, into
packages of their own so they run as separate test binaries —
`publicationtests/` first — with the helpers they share exported in
`testharness/`. `go run ./scripts/movetests` lists which tests can move, and
moves a group.

## The weekly header landing

`headerlanding.go` is the harness bringing document headers up to date —
`checked_at` moved where the record of document checks found a document still
true, a missing `built` written with the value an upkeep turn found, a `built`
changed to what a reading of the code found, and a
stale `Part of` line rewritten (`internal/doccheck/headers.go` decides when and
what):
`LandDocumentHeaders` lands one `runstate.HeaderLanding` a week through a run
of its own — `runstate.State.Headers`, reserved against
`execution.document_landings` (`reserveRun`, `runstate.State.HoldsDocumentLanding`),
let through epic mode though it is for no open epic
(`runstate.State.LetThroughEpicMode`, recorded as `OutsideEpics`),
written by `writeHeaders` through `doccoverage.EditHeader` (`headerEdit`),
refused before its checks by `gateHeaders` (`headerChangeRefusal`, through
`doccoverage.OnlyHeaderEdited`) where any file changes in more than those
edits, any other change of `built` included, run with the document checks
(`documentChecks`) and reviewed through `reviewDocument`, the reviewer told by
`headerAccount` what may change in each file. `continueHeaders` takes up the week's run
already recorded. It is `runstate.State.HarnessAuthored`, so it is treated as
a document landing and a run that brings a file in are; in the merge queue
`HarnessRunItems` answers for it under its run identifier and writes onto no
work item, and `candidateDeveloperSummary` tells the candidate's reviewer the
same rule. A stopped one's run is never run again: it is retired
through `DocumentDecider.RetireDocument` in `documentdecision.go`, by the
development manager or, before the next landing is worked out, by
`landHeaders` in `internal/doccheck/headers.go`. One handed back only because
it no longer merges is made again the same week as a run of its own
(`internal/runstate/headerweek.go`); `headerhandback.go` writes onto the run a
hand-back only the merge queue's record holds.

## Pinned outside files

`outsidefilelanding.go` is the harness bringing in a pinned outside file:
`NextOutsideFile` reads the target branch's records and decides which is due,
`BringInOutsideFile` fetches it (internal/outsidefile) and lands it through a
run of its own — `runstate.State.OutsideFile`, reserved by
`ReserveOutsideFileLanding`, holding no developer slot, reviewed through
`reviewDocument` like a document landing, with its checks told the whole
module — and `settleOutsideFile` decides what becomes of the record, stopping
it where the merge step refused the run for a cause another run would meet
again (`refusedForGood`, `lastingRefusal` in `pipeline.go`). Both ask `MayStart`
of the item the record is for; `NextOutsideFile` passes a refused record over.
`licenseLanding` is the license file a record names, brought in by the same
run (`runstate.OutsideFileLanding.License`) where it is pinned too and not yet
on the target branch. `NextOutsideFile` decides every record before it
chooses one, so a license another due record brings in starts no run of its
own; `stopLanding` stops a file's record and its license's together; and a
stop at the merge step names the build that made it
(`runstate.OutsideFileAttempt.StoppedBuild`), which `dueOutsideFile` lifts once
another build is running. `pinnedfiles.go` is `gatePinnedFiles`, the comparison
`verify` makes of every pinned file with its record before the checks.
`runstate.State.HarnessAuthored` is what the places that treat a document
landing specially ask, so they treat this run the same way. With
`execution.merge_queue` on, the queue admits both kinds of run like any
approved change: `outsidefilequeue.go` is `HarnessRunItems`, the tracker the
queue is given, which answers for either run's bookkeeping item and writes onto
the item the run is for; a hand-back ends the run with no developer asked, for
`queueRefusedOutsideFile` to count or, for a document, to go back to its owner;
and `mergeQueueChecks` (`mergequeueadmission.go`) checks a candidate whose
change lies wholly inside the artifact homes and the parts folder with the
declared document checks
and every other candidate with the configured checks whole, chosen from the
paths the change makes (`queueOrder.documentKind`) and never from the kind the
entry was recorded as.

