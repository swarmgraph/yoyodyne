---
id: sites-and-bound-values
kind: guide
title: Sites that do not end a run, and the source of every bound
covers:
    - internal/orchestrator
    - internal/runstate
    - internal/config
    - internal/backend
    - internal/checks
    - internal/review
    - internal/gitworktree
    - internal/recovery
    - internal/readmodel
    - internal/beads
    - internal/chat
    - internal/contextbundle
    - internal/publish
checked_at: 5691dcde075d30744696e561b3ee8eade9f39682
built: built
parent: developer-runs
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-06T23:40:00Z
    reason: Moved from docs/run-stops.md into the guides folder and split by reader so each file is under about 60 KB (documents pass, piece 5, yoyodyne-9gtg). The text is moved, with an opening paragraph added, links corrected for the new folder, and one retired word and one date taken out of the running text.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T16:31:22.540032Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5682, for document-5682.1 under the automatic approval policy
---
# Sites that do not end a run, and the source of every bound

Part of: overview > developer-runs

This guide is for a developer or reviewer whose change touches code that looks
like a run's ending but is not one, or changes a default or a limit held in
code. It lists the places the run-stop inventory test finds that do not end a
run, with why, and the Go expression behind every figure in
[what stops a run](what-stops-a-run.md). How the test reads these tables is in
[where the code ends a run](run-ending-sites.md#how-the-inventory-stays-true).

## Sites that do not end a run

```text
| File | Declaration | Signal | Count | Meaning |
| --- | --- | --- | --- | --- |
| `internal/orchestrator/documentpublication.go` | `(Pipeline).publishDocumentAttempt` | `status-write` | 2 | Marks the document run and its temporary bookkeeping as running; changes no backlog item. |
| `internal/orchestrator/outsidefilequeue.go` | `(HarnessRunItems).item` | `status-write` | 1 | Sets the status the merge queue reads on the bookkeeping item of a run that brings a file in or lands a document, built from the run's record; it writes no run and no backlog item. |
| `internal/orchestrator/documentpublication.go` | `(Pipeline).PublishWaitingDocument` | `status-write` | 1 | Copies the status the document run already recorded into the answer the scheduler reads after starting a document that waited for a document landing; writes nothing. |
| `internal/orchestrator/documentpublication.go` | `(*documentTracker).Block` | `status-write` | 1 | Changes temporary document bookkeeping; ordinary durable run state records the failure. |
| `internal/orchestrator/documentpublication.go` | `(*documentTracker).Claim` | `status-write` | 1 | Changes temporary document bookkeeping; creates no backlog claim. |
| `internal/orchestrator/documentpublication.go` | `(*documentTracker).Complete` | `status-write` | 1 | Changes temporary document bookkeeping; ordinary durable run state records completion. |
| `internal/orchestrator/documentpublication.go` | `(*documentTracker).Release` | `status-write` | 1 | Changes temporary document bookkeeping; returns no backlog item. |
| `internal/orchestrator/checkstagecontinue.go` | `continuedAtChecks` | `status-write` | 1 | Re-enters the same run at checks with running status; no terminal outcome. |
| `internal/orchestrator/integrationresume.go` | `(IntegrationResumer).supersedeOnRun` | `status-write` | 1 | Resumes preserved repair or approved integration with running status. |
| `internal/orchestrator/pipeline.go` | `(Pipeline).waitInFlightOnDependencies` | `status-write` | 1 | Copies the status of a run in flight into the paused answer a dispatch gives for an item that waits on unfinished work; the run it takes under its lease is given a dependency wait at its own phase and stays running. |
| `internal/orchestrator/pipeline.go` | `(Pipeline).Run` | `status-write` | 2 | Initial pending-to-running transition and its outcome projection; no terminal ending. |
| `internal/orchestrator/pipeline.go` | `(Pipeline).holdWorkItem` | `status-write` | 1 | Copies an existing run status into the held-item answer; no terminal write. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).pause` | `status-write` | 1 | Reports the pause as running, with change and session preserved; no terminal ending. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).pauseForProviderStop` | `status-write` | 1 | Reports the pause as running, with change and session preserved; no terminal ending. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).pauseForDirective` | `status-write` | 1 | Reports the pause as running, with change and session preserved; no terminal ending. |
| `internal/orchestrator/cichecks.go` | `(*activeRun).pauseForCIWait` | `status-write` | 1 | Reports the wait for the forge's checks as running, with change and session preserved and no developer slot held; no terminal ending. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).pauseForDependency` | `status-write` | 1 | Reports the pause as running, with change and session preserved; no terminal ending. |
| `internal/orchestrator/epicwait.go` | `(*activeRun).pauseForEpic` | `status-write` | 1 | Reports the wait for its epic as running, with change and session preserved and no developer slot held; no terminal ending. |
| `internal/orchestrator/readingguard.go` | `(*activeRun).pauseForReadingGuard` | `status-write` | 1 | Reports the wait on the reading guard hold, when the reviewer's provider would not run the guard in front of its reads, as running, with change and session preserved and no developer slot held; a watching session continues it once the hold lifts; no terminal ending. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).pauseForTracker` | `status-write` | 1 | Reports the pause as running, with change and session preserved; no terminal ending. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).pauseForOperatorHold` | `status-write` | 1 | Reports the pause as running, with change and session preserved; no terminal ending. |
| `internal/orchestrator/queuedchecks.go` | `(Reconciler).updateQueuedHead` | `status-write` | 1 | Resumes promotion after a queued head fell behind with running status. |
| `internal/orchestrator/recurring.go` | `(Trigger).run` | `call:finish` | 1 | Finishes a recurring firing or sets its sweep account to more; no developer run ends. |
| `internal/orchestrator/recurring.go` | `(Trigger).run` | `status-write` | 8 | Sets a sweep account to more for unhandled critical reports, docket entries not yet delivered, a turn the provider compacted twice, a later turn that gave no closing account or that the provider failed on so the earlier turns' account is kept, a pass stopped for a restart into a new build that keeps that account and is tried again, or a pass that takes no further turn because a restart onto a new build is due, including at the pass's ending; no developer run ends. |
| `internal/orchestrator/redeploydrain.go` | `(*activeRun).pauseForRedeploy` | `status-write` | 1 | Reports the pause as running, with change and session preserved; no terminal ending. |
| `internal/orchestrator/redeploydrain.go` | `(*activeRun).leaveLandedForSweep` | `status-write` | 1 | Reports a run a restart stopped after its change landed as running, recorded as stopped after its landing, for the maintenance sweep to finish; no terminal ending. |
| `internal/orchestrator/redeploydrain.go` | `(*activeRun).leaveUnrecordedLandingForSweep` | `status-write` | 1 | Reports a run taken up at its promotion whose change the repository already shows on its target as running, for the maintenance sweep to record the landing and finish; no terminal ending. |
| `internal/orchestrator/repaircontinue.go` | `(RepairContinuer).supersedeOnRun` | `status-write` | 1 | Resumes preserved repair or approved integration with running status. |
| `internal/orchestrator/schedule.go` | `(Scheduler).Schedule` | `call:stop` | 2 | Stops the drain and watch session or delivers escalations; no developer-run ending. |
| `internal/orchestrator/schedule.go` | `(Scheduler).Schedule` | `call:escalate` | 1 | Stops the drain and watch session or delivers escalations; no developer-run ending. |
| `internal/orchestrator/stallcontinue.go` | `continuedAfterStall` | `status-write` | 1 | Re-enters the same attempt after a stall with running status; no terminal outcome. |
| `internal/orchestrator/testharness/integrationresume.go` | `ApprovedStoppedState` | `terminal-literal` | 1 | A test fixture: it builds the record of an approved change the environment had already stopped, for a resumption test to act on. Only tests import the package, and no run ends there. |
| `internal/orchestrator/testharness/integrationresume.go` | `NewResumeHarness` | `terminal-literal` | 1 | A test fixture: the succeeded outcome is what its stand-in for starting the resumed run answers, so a resumption test has an ending to read without a run. Only tests import the package, and no run ends there. |
| `internal/orchestrator/testharness/mergequeuerecovery.go` | `(*PromotionFixture).PassedDeveloperRun` | `status-write` | 1 | A test fixture: it makes the stored run a merge queue test reads one that had already ended with its checks passed. Only tests import the package, and no run ends there. |
| `internal/orchestrator/testharness/mergequeuerecovery.go` | `ReleasedRunHandback` | `terminal-literal` | 1 | A test fixture: it builds the record of a run that had already ended with its change admitted to the merge queue, for a hand-back test to act on. Only tests import the package, and no run ends there. |
| `internal/orchestrator/testharness/runretirement.go` | `RecordSupersedingMerge` | `status-write` | 1 | A test fixture: it writes the record of a later run whose merge had already landed, for a retirement test to read. Only tests import the package, and no run ends there. |
| `internal/orchestrator/testharness/schedule.go` | `(*ScheduleHarness).Complete` | `terminal-literal` | 1 | A test fixture: the succeeded outcome is what the scheduler tests' stand-in for the pipeline answers when it closes an item, so a pass has an ending to read without a run. Only tests import the package, and no run ends there. |
| `internal/orchestrator/testharness/supersession.go` | `(QueuedFixture).DeadRun` | `terminal-literal` | 1 | A test fixture: it writes the durable record of a run that had already ended, for a reconciliation test to read. Only tests import the package, and no run ends there. |
```

## Bound source values

These are the Go expressions behind the figures in
[what stops a run](what-stops-a-run.md), held by the value test.

```text
| File | Declaration | Expression |
| --- | --- | --- |
| `internal/config/config.go` | `defaultCheckTimeout` | `Duration(30 * time.Minute)` |
| `internal/config/config.go` | `defaultCheckStageTimeout` | `Duration(30 * time.Minute)` |
| `internal/config/config.go` | `defaultLandingCheckTimeout` | `Duration(2 * time.Hour)` |
| `internal/config/config.go` | `defaultUsageLimitMaxPause` | `Duration(6 * time.Hour)` |
| `internal/config/config.go` | `defaultUsageLimitInProcessPause` | `defaultUsageLimitMaxPause` |
| `internal/config/config.go` | `defaultUsageLimitUnknownResetPause` | `Duration(30 * time.Minute)` |
| `internal/config/config.go` | `defaultServerOverloadPause` | `Duration(90 * time.Second)` |
| `internal/config/config.go` | `defaultRedeployDrainLimit` | `Duration(15 * time.Minute)` |
| `internal/config/config.go` | `defaultFactoryStallAfter` | `Duration(2 * time.Hour)` |
| `internal/config/config.go` | `defaultBlockedRunsBeforeIntakeHold` | `3` |
| `internal/config/config.go` | `defaultBrakeCooldown` | `Duration(30 * time.Minute)` |
| `internal/config/config.go` | `defaultBrakeEscalationCycles` | `4` |
| `internal/config/config.go` | `defaultReviewRoundsCap` | `4` |
| `internal/backend/claudecode/backend.go` | `defaultTimeout` | `4 * time.Hour` |
| `internal/backend/claudecode/backend.go` | `defaultIdleTimeout` | `5 * time.Minute` |
| `internal/backend/claudecode/backend.go` | `defaultAfterReplyTimeout` | `5 * time.Minute` |
| `internal/backend/codex/backend.go` | `defaultTimeout` | `4 * time.Hour` |
| `internal/backend/codex/backend.go` | `defaultIdleTimeout` | `5 * time.Minute` |
| `internal/backend/codex/backend.go` | `defaultAfterReplyTimeout` | `5 * time.Minute` |
| `internal/checks/runner.go` | `DefaultTimeout` | `30 * time.Minute` |
| `internal/checks/runner.go` | `DefaultStageTimeout` | `30 * time.Minute` |
| `internal/checks/runner.go` | `DefaultLandingCheckTimeout` | `2 * time.Hour` |
| `internal/review/reviewer.go` | `defaultReviewTimeout` | `15 * time.Minute` |
| `internal/review/reviewer.go` | `MaxReviewInputBytes` | `gitworktree.MaxReviewInputBytes` |
| `internal/review/copysize.go` | `PostCheckReserveBytes` | `64 << 10` |
| `internal/review/copysize.go` | `MaxChangeListBytes` | `32 << 10` |
| `internal/gitworktree/reviewlimits.go` | `MaxReviewInputBytes` | `768 << 10` |
| `internal/gitworktree/reviewlimits.go` | `MinReviewDiffBytes` | `64 << 10` |
| `internal/gitworktree/reviewlimits.go` | `MaxReviewDiffBytes` | `512 << 10` |
| `internal/gitworktree/reviewlimits.go` | `MinReviewFileBytes` | `16 << 10` |
| `internal/gitworktree/reviewlimits.go` | `MaxReviewFileBytes` | `128 << 10` |
| `internal/gitworktree/reviewlimits.go` | `MinReviewFiles` | `50` |
| `internal/gitworktree/reviewlimits.go` | `MaxReviewFiles` | `400` |
| `internal/recovery/recovery.go` | `Window` | `2 * time.Hour` |
| `internal/recovery/recovery.go` | `MaxInterval` | `30 * time.Minute` |
| `internal/orchestrator/reconcile.go` | `DefaultVanishedGrace` | `readmodel.DefaultDeadClaimThreshold` |
| `internal/readmodel/claims.go` | `DefaultDeadClaimThreshold` | `30 * time.Minute` |
| `internal/readmodel/silence.go` | `DefaultRunActivityWindow` | `time.Hour` |
| `internal/runstate/document.go` | `MaxDocumentReturns` | `3` |
| `internal/runstate/stallcontinue.go` | `MaxHarnessStallContinuations` | `1` |
| `internal/runstate/checkstagecontinue.go` | `MaxCheckStageContinuations` | `2` |
| `internal/runstate/checkstagecontinue.go` | `CheckRerunAllowanceFactor` | `3` |
| `internal/runstate/promotion.go` | `promotionQueueWait` | `15 * time.Minute` |
| `internal/runstate/store.go` | `maxEncodedStateBytes` | `1 << 20` |
| `internal/runstate/store.go` | `maxEncodedEventBytes` | `1 << 20` |
| `internal/runstate/mergequeue.go` | `maxEncodedMergeQueueBytes` | `16 << 20` |
| `internal/runstate/mergequeue.go` | `mergeQueueAdmissionRoom` | `64 << 10` |
| `internal/orchestrator/redeploydrain.go` | `redeployCommitTimeout` | `time.Minute` |
| `internal/orchestrator/redeploydrain.go` | `startedTrackerCallGrace` | `time.Minute` |
| `internal/orchestrator/triagecaps.go` | `triageActsAlone` | `1` |
| `internal/runstate/triageoverride.go` | `MaxDelegatedCapCrossings` | `5` |
| `internal/runstate/triageoverride.go` | `MaxLeadCapGrants` | `5` |
| `internal/runstate/triageoverride.go` | `MaxRoleCapRaises` | `MaxDelegatedCapCrossings + MaxLeadCapGrants` |
| `internal/runstate/triageoverride.go` | `MaxTriageOverrides` | `16` |
| `internal/orchestrator/schedule.go` | `firstReadRetryDelay` | `2 * time.Second` |
| `internal/orchestrator/schedule.go` | `longestReadRetryDelay` | `30 * time.Second` |
| `internal/orchestrator/schedule.go` | `readRetryWindow` | `5 * time.Minute` |
| `internal/beads/client.go` | `DefaultTimeout` | `120 * time.Second` |
| `internal/chat/chat.go` | `MaxOperatorMessageBytes` | `32 << 10` |
| `internal/chat/chat.go` | `MaxPassMessageBytes` | `256 << 10` |
| `internal/chat/chat.go` | `DefaultTurnTimeout` | `15 * time.Minute` |
| `internal/config/recurring.go` | `DefaultRecurringTurns` | `3` |
| `internal/config/recurring.go` | `MaxRecurringTurns` | `10` |
| `internal/config/recurring.go` | `MaxRecurringPromptLen` | `16 << 10` |
| `internal/contextbundle/bundle.go` | `defaultMaxBytes` | `gitworktree.WorkItemContextBytes` |
| `internal/gitworktree/reviewlimits.go` | `WorkItemContextBytes` | `256 << 10` |
| `internal/gitworktree/reviewlimits.go` | `MaxReviewDiffAndContextBytes` | `512 << 10` |
| `internal/gitworktree/manager.go` | `defaultTimeout` | `30 * time.Second` |
| `internal/gitworktree/manager.go` | `maxLoadFactor` | `10` |
| `internal/gitworktree/manager.go` | `checkoutFileBudget` | `50 * time.Millisecond` |
| `internal/gitworktree/manager.go` | `uncountedCheckoutFiles` | `2000` |
| `internal/gitworktree/manager.go` | `pushTimeout` | `5 * time.Minute` |
| `internal/gitworktree/manager.go` | `DefaultMaxDiffBytes` | `256 << 10` |
| `internal/gitworktree/manager.go` | `DefaultMaxDiffFileBytes` | `64 << 10` |
| `internal/gitworktree/manager.go` | `DefaultMaxDiffFiles` | `200` |
| `internal/gitworktree/manager.go` | `DefaultMaxListedFiles` | `1000` |
| `internal/publish/github.go` | `defaultTimeout` | `60 * time.Second` |
| `internal/config/resolve.go` | `newResolution:Execution.MaxConcurrentDevelopers` | `1` |
| `internal/config/resolve.go` | `newResolution:Execution.RepairAttemptsBeforeReplan` | `2` |
| `internal/config/resolve.go` | `newResolution:Execution.IntegrationRetriesBeforeReconciliation` | `2` |
| `internal/config/resolve.go` | `newResolution:Execution.TransientRelaunchesBeforeBlocking` | `2` |
```
