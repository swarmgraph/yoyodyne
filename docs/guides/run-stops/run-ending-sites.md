---
id: run-ending-sites
kind: guide
title: Where the code ends a run
covers:
    - internal/orchestrator
    - internal/runstate
checked_at: 5559ad44b7d276b833d8eed062168fc438ee9b3a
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
    at: 2026-12-08T16:18:24.369384Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5681, for document-5681.1 under the automatic approval policy
---
# Where the code ends a run

Part of: developer-runs

This guide is for a developer or reviewer changing code that ends a run, or
that adds a cause or stop class, whose `make test` has failed on the run-stop
inventory. It answers how that test works and lists every place in the code
that ends a run, with what each one does. The places that look like an ending
and are not, and the source of every figure in
[what stops a run](what-stops-a-run.md), are in
[sites that do not end a run, and the source of every bound](sites-and-bound-values.md).

## How the inventory stays true

`internal/orchestrator/run_stops_inventory_test.go` reads this guide and
[sites that do not end a run, and the source of every bound](sites-and-bound-values.md)
under `make test`. It walks every non-test Go source, skipping test fixtures and build
output. In the package that owns run endings it finds calls to `fail`, `stop`,
`finish`, `complete`, and `escalate`, constructions of `phaseError`, calls to
`stoppedBy`, and every assignment to a `Status` field. Elsewhere it finds direct
terminal run-status assignments and literals, including imported aliases. It
also finds the typed constants for causes outside the work and stop classes.

The table below and the first table in that guide pin the file, declaration,
signal, and number of sites, with an account of each. A new site in an already-listed function fails just as a
new function does. Missing, renamed, duplicate, and stale rows fail too. Its
second table pins the source expressions of the defaults and hard-coded
bounds; changing a figure requires updating its account there and in
[what stops a run](what-stops-a-run.md).

Some recognized syntax does not end a run: a status can be a projection, a
continuation can write `running`, and a scheduler's `stop` can end its own pull.
Those are listed in that guide with a reason, rather than silently filtered out.
This is a mechanical floor like the [authority inventory](../developing-yoyo/authority-inventory.md):
it does not prove that every error returned through an existing ending has
been explained, or recognize a new ending primitive with unrelated syntax.
Those semantic changes still need review. The tables in [what stops a run](what-stops-a-run.md) explain
those errors by the operation that failed; the source tables let a reviewer
find every path into their settlement. These machine-read tables are code
blocks so their literal Go identifiers and paths remain exact.

## Run-ending sites

```text
| File | Declaration | Signal | Count | Meaning |
| --- | --- | --- | --- | --- |
| `internal/orchestrator/cichecks.go` | `(*activeRun).pushAndWait` | `classified-stop` | 1 | Classifies a candidate commit that is not named in full as a publishing stop. |
| `internal/orchestrator/cichecks.go` | `(*activeRun).blockOnRefusedPush` | `classified-stop` | 2 | Blocks a run whose push, or the draft pull request carrying it, the forge refused, as a publishing stop held for the development manager with the forge's words and no repair round spent, including a failed blocker write. |
| `internal/orchestrator/outsidefilelanding.go` | `(Pipeline).BringInOutsideFile` | `call:fail` | 2 | Ends the run that brings a pinned outside file in where its checkout could not be cut or the fetched file could not be written and committed; no developer slot is held, and the record is tried again after a wait or stopped and reported. |
| `internal/orchestrator/outsidefilelanding.go` | `(Pipeline).BringInOutsideFile` | `classified-stop` | 1 | Classifies a checkout that could not be cut for that run as a harness stop. |
| `internal/orchestrator/outsidefilelanding.go` | `(*activeRun).startHarnessChange` | `status-write` | 1 | Marks a run of the harness's own (one that brings a file in, or the weekly header landing) as running once its checkout is cut; changes no backlog item. |
| `internal/orchestrator/outsidefilelanding.go` | `(Pipeline).continueOutsideFile` | `call:fail` | 1 | Ends a run that brings a file in, left in flight with nothing of its fetch committed, so the next attempt fetches again. |
| `internal/orchestrator/outsidefilelanding.go` | `(Pipeline).continueOutsideFile` | `classified-stop` | 1 | Classifies that ending as a stop outside the work. |
| `internal/orchestrator/outsidefilelanding.go` | `(Pipeline).continueOutsideFile` | `status-write` | 1 | Copies the status the run already recorded into the answer the scheduler reads; writes nothing. |
| `internal/orchestrator/outsidefilelanding.go` | `(Pipeline).continueOutsideFile` | `call:finish` | 2 | Completes an already recorded integration of a run that brings a file in through ordinary settlement. |
| `internal/orchestrator/outsidefilelanding.go` | `writePinnedFile` | `classified-stop` | 1 | Classifies a record that changed on the target branch after it was chosen as a stop outside the work; the changed record is looked at afresh. |
| `internal/orchestrator/headerlanding.go` | `(Pipeline).LandDocumentHeaders` | `call:fail` | 2 | Ends the weekly header landing where its checkout could not be cut or its header moves could not be written and committed; it holds a document landing, never a developer slot, and every header stays as it was until next week's landing. |
| `internal/orchestrator/headerlanding.go` | `(Pipeline).LandDocumentHeaders` | `classified-stop` | 1 | Classifies a checkout that could not be cut for the weekly header landing as a harness stop. |
| `internal/orchestrator/headerlanding.go` | `(Pipeline).continueHeaders` | `call:fail` | 1 | Ends a weekly header landing left in flight with nothing of its moves committed; next week's landing works them out again. |
| `internal/orchestrator/headerlanding.go` | `(Pipeline).continueHeaders` | `classified-stop` | 1 | Classifies that ending as a stop outside the work. |
| `internal/orchestrator/headerlanding.go` | `(Pipeline).continueHeaders` | `status-write` | 1 | Marks the bookkeeping item the run is reviewed under as in progress; writes nothing to the run's record or the tracker. |
| `internal/orchestrator/headerlanding.go` | `(Pipeline).continueHeaders` | `call:finish` | 2 | Completes an already recorded integration of the weekly header landing through ordinary settlement. |
| `internal/orchestrator/headerlanding.go` | `(*activeRun).writeHeaders` | `classified-stop` | 2 | Classifies a document gone from the target branch, or a header that no longer records the commit its move starts from, as a stop outside the work; next week's landing works the moves out afresh. |
| `internal/orchestrator/pinnedfiles.go` | `(*activeRun).gatePinnedFiles` | `classified-stop` | 2 | Classifies a comparison of pinned outside files that could not list or read the candidate as a check-stage stop; a comparison that ran and found a mismatch is a failing check instead. |
| `internal/orchestrator/documentpublication.go` | `(Pipeline).publishDocumentAttempt` | `call:fail` | 2 | Ends one attempt at a document whose checkout could not be cut or whose preparation failed; a stop that judged nothing is tried again with the same text, and one that judged the document returns its cause to the owning conversation. |
| `internal/orchestrator/documentpublication.go` | `(Pipeline).publishDocumentAttempt` | `call:finish` | 1 | Completes an already recorded document integration through ordinary settlement. |
| `internal/orchestrator/documentpublication.go` | `(*activeRun).reviewDocument` | `call:fail` | 1 | Returns an independent review refusal to the document owner without invoking a developer. |
| `internal/orchestrator/documentpublication.go` | `(*activeRun).reviewDocument` | `classified-stop` | 1 | Classifies the document review refusal as a review failure. |
| `internal/orchestrator/documentpublication.go` | `(*activeRun).reviewDocument` | `call:stop` | 3 | Settles a directive, check, or review operation that stopped; failed publication returns to the document owner. |
| `internal/orchestrator/documentpublication.go` | `(*activeRun).reviewDocument` | `call:finish` | 1 | Where integration is not automatic, a document the operator approved that passed its checks and independent review ends succeeded on its branch for the operator to merge, as every change there does. |
| `internal/orchestrator/documentpublication.go` | `(Pipeline).settledDocumentAttempt` | `call:complete` | 1 | Closes the work item the harness filed for a publication whose revision names none, once its document has landed; it ends no run, and an item the revision names is only noted. |
| `internal/orchestrator/outsidefilequeue.go` | `(HarnessRunItems).Complete` | `call:complete` | 1 | Closes the work item the harness filed for a publication whose revision names none, once the merge queue has landed its document; it ends no run. |
| `internal/orchestrator/actions.go` | `deliverySteps` | `call:complete` | 1 | Registered completion action uses the ordinary terminal settlement. |
| `internal/orchestrator/claims.go` | `(ClaimAuditor).settle` | `status-write` | 1 | Cancels a dead claim verified under its lease; returns the item and touches no artifacts. |
| `internal/orchestrator/recordedbackend.go` | `(Pipeline).developerBackendFor` | `classified-stop` | 1 | Classifies a run whose recorded developer backend this harness cannot start as a harness stop, before any provider call and with the run's session left on its record; the run ends through the shared dispatcher. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).attemptDevelopment` | `classified-stop` | 2 | Classifies as a harness stop a run recorded on a backend other than the configured developer's whose record and spend log name no model it was developed with there, before any provider call and with the run's session left on its record, rather than launching it with no model; and classifies as `developer-account` an attempt the budget does not permit on the account it would be charged to, such as one budgeted at $0, before any provider process starts. The run ends through the shared dispatcher. |
| `internal/orchestrator/developerrouting.go` | `(*activeRun).reconcileLaunch` | `classified-stop` | 1 | Stops a run whose earlier developer or review attempt, on an endpoint pair, may still be running after the harness tried to end it and waited two minutes, so no second attempt is started beside it; the run ends preserved through the shared dispatcher, recorded as `earlier-attempt-running` outside the work, of which nothing ran where the attempt was a superseded operation's. |
| `internal/orchestrator/developerrouting.go` | `(*activeRun).reconcileLaunch` | `phase-error` | 1 | The same stop, reported as failed with the attempt and the reason its stop could not be confirmed. |
| `internal/orchestrator/pipeline.go` | `(Pipeline).Run` | `call:fail` | 9 | Claim, context, worktree, scratch, and state failures, a declared install step that did not pass before the developer started (held for the development manager where the cause is outside the change), a worktree whose tracker export did not answer through its window, a developer slot and endpoint pair that could not be recorded, or development ending through the shared dispatcher. |
| `internal/orchestrator/pipeline.go` | `(Pipeline).Run` | `call:stop` | 3 | A stop a person asked for while the claim waited on the tracker or while a failed install step waited to be tried again, or development ending through the shared dispatcher. |
| `internal/orchestrator/pipeline.go` | `(Pipeline).resumeRun` | `call:fail` | 8 | Continuation setup and invocation or check endings, retaining the existing change, including a move to the stronger model that could not be recorded before a resumed repair attempt, and the runs of the trial of resolving small conflicts on the cheaper model that could not be read before a resumed attempt at a conflict. |
| `internal/orchestrator/pipeline.go` | `(Pipeline).resumeRun` | `call:stop` | 5 | Continuation setup and invocation or check endings, retaining the existing change, including a move onto the target before a resumed attempt at a conflict, which a restart that cuts it off leaves in flight at that step rather than failing it. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).verifyReviewAndFinish` | `call:stop` | 2 | Endings of the shared check, review, and repair loop, under either integration policy. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).handOverApproved` | `call:fail` | 1 | Under a person's approval: refuses missing independence, honours late holds, ends on a failed publication, or finishes with the approved change left open for that person to merge; the checkout is kept. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).handOverApproved` | `call:stop` | 3 | Under a person's approval: refuses missing independence, honours late holds, ends on a failed publication, or finishes with the approved change left open for that person to merge; the checkout is kept. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).handOverApproved` | `call:finish` | 1 | Under a person's approval: refuses missing independence, honours late holds, ends on a failed publication, or finishes with the approved change left open for that person to merge; the checkout is kept. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).handOverApproved` | `classified-stop` | 2 | Under a person's approval: refuses missing independence, honours late holds, ends on a failed publication, or finishes with the approved change left open for that person to merge; the checkout is kept. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).payOwedPublish` | `classified-stop` | 1 | Ends as a publish stop a run taken up at its checks after GitHub would not accept the harness's identity, when the push it still owes fails after the checks pass and before the review; branch and checkout are kept, and a push refused for the same reason is recorded so the harness takes the run up again once GitHub answers. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).promoteApproved` | `call:fail` | 1 | Refuses missing independence, honours late holds, or finishes the approved promotion. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).promoteApproved` | `call:stop` | 4 | Refuses missing independence, honours late holds, stops where a document or weekly header landing whose list of checks changed after they passed fails that list when it is run again over the approved change, stops on the whole check of a change left to the merge queue that the forge's own queue would land, or that is promoted after the switch was turned off, or finishes the approved promotion. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).promoteApproved` | `call:finish` | 1 | Refuses missing independence, honours late holds, or finishes the approved promotion. |
| `internal/orchestrator/pipeline.go` | `callerStoppedCheck` | `classified-stop` | 1 | Classifies a check stopped when the deadline of the work that started its run passed as a time limit, naming that deadline rather than a budget the check did not reach; the run ends through the shared dispatcher. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).promoteApproved` | `classified-stop` | 2 | Refuses missing independence, honours late holds, ends the promotion where the merge queue would still admit a change only to the forge's own queue after it was checked whole, or finishes the approved promotion. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).endPromotion` | `call:fail` | 1 | Settles promotion failure, a stop for a restart (which pauses the run at its promotion, or leaves a landed run for the maintenance sweep), or the operator's stop of a run waiting for GitHub; any promotion already made stands. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).endPromotion` | `call:stop` | 1 | Settles promotion failure, a stop for a restart (which pauses the run at its promotion, or leaves a landed run for the maintenance sweep), or the operator's stop of a run waiting for GitHub; any promotion already made stands. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).blockOnChargedReplay` | `classified-stop` | 2 | Blocks on the charged replay budget, including a blocker write that failed. |
| `internal/orchestrator/personmergeupdate.go` | `(*activeRun).bringPersonMergeUpToDate` | `call:fail` | 2 | Ends a run bringing a waiting pull request up to date whose replay onto the moved target failed for anything but a conflict, or whose replay could not be recorded; the pull request keeps the head it had. |
| `internal/orchestrator/personmergeupdate.go` | `(*activeRun).bringPersonMergeUpToDate` | `call:stop` | 1 | Settles a conflict round that stopped, including one whose conflict rounds were spent. |
| `internal/orchestrator/personmergeupdate.go` | `(*activeRun).bringPersonMergeUpToDate` | `classified-stop` | 2 | Classifies a failed replay as an integration stop, with the approval already discarded because the change was to be replayed. |
| `internal/orchestrator/ciconflict.go` | `(*activeRun).bringTargetIn` | `classified-stop` | 3 | Stops on a failure to bring the target into a change whose pull request conflicts with it while it waits for GitHub's checks: the target could not be read or moved for a reason other than GitHub being out of reach, the replay failed on something other than a conflict, or its record could not be saved. |
| `internal/orchestrator/ciconflict.go` | `(*activeRun).blockOnCIWaitConflict` | `classified-stop` | 2 | Blocks for the development manager on a conflict found while the run waited for GitHub's checks, after its three reconciliation attempts were used, including a failed blocker write; the branch, worktree and pull request are kept, and the repair attempts are untouched. |
| `internal/orchestrator/confinedresolution.go` | `(*activeRun).admitConfined` | `call:stop` | 2 | Before admitting a resolution confined to the conflicting files to the merge queue, honours a directive or a dependency recorded since its checks, as a promotion does; nothing was admitted. |
| `internal/orchestrator/personmergeupdate.go` | `(*activeRun).blockOnUpToDateConflicts` | `classified-stop` | 2 | Blocks for the development manager on a conflict after the three conflict rounds for bringing a waiting pull request up to date were spent, including a failed blocker write; the branch, worktree and pull request are kept, and the repair attempts are untouched. |
| `internal/orchestrator/teambranchresolve.go` | `(Pipeline).ResolveTeamBranchConflict` | `call:fail` | 8 | Ends a run that resolves a conflict met while the target branch is brought up to date with the team's branch, when it could not be set up (pinning its endpoint, assembling the item's context, cutting its worktree, preparing its scratch folder, beginning the merge, recording that it is running, or the install step), or when the merge no longer conflicts. The update is told and the round stays counted where the run started; the item is not claimed, so no item status changes. |
| `internal/orchestrator/teambranchresolve.go` | `(Pipeline).ResolveTeamBranchConflict` | `status-write` | 1 | Writes the pending status the run is reserved with, before it has a worktree, as `Pipeline.Run` does; it ends nothing and changes no backlog item. |
| `internal/orchestrator/teambranchresolve.go` | `(*activeRun).resolveTeamConflict` | `call:fail` | 1 | Ends that run, started just now or taken up after its wait for its epic, when the developer left nothing to commit. The update is told and the round stays counted; no item status changes. |
| `internal/orchestrator/teambranchresolve.go` | `(*activeRun).resolveTeamConflict` | `call:stop` | 1 | Settles a developer attempt of that run that was stopped, paused or failed, through the shared dispatcher. A wait for its epic leaves the run in flight, and the update asks again at its next check with the round and the decision kept. |
| `internal/orchestrator/teambranchresolve.go` | `(Pipeline).continueTeamBranchConflict` | `call:fail` | 1 | Ends that run, taken up after its wait for its epic, when its scratch folder could not be prepared. The update is told and the round stays counted; no item status changes. |
| `internal/runstate/epicwait.go` | `(TeamConflictDropped).apply` | `status-write` | 1 | Cancels a run that resolves a team branch conflict and waits for its epic, once a branch it was merging moved, as a narrow update of the run as stored: its merge could not land. The decision stands with no round spent, and a fresh run carries it out once the item may start. Changes nothing on a run that is not waiting for its epic. |
| `internal/runstate/teambranchupdate.go` | `(TeamConflictMerged).apply` | `status-write` | 1 | Ends a run that resolved a team branch conflict as succeeded, with the merge commit it made, once the developer has finished; the run promoted nothing and the update takes the merge. |
| `internal/runstate/headerlanding.go` | `(HeaderLandingRetired).apply` | `status-write` | 1 | Cancels a stopped weekly header landing still in flight when it is retired, by the development manager or by the next week's landing, as a narrow update of the run as stored that records the retirement in the same write; its pull request is already closed, its document landing is given back, every header stays as it was, and nothing is spent. A run that has already ended keeps its status. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).blockOnLostRaces` | `classified-stop` | 2 | Blocks at the lost race that brings the counted ones to the bound (a race whose replay applied cleanly and passed its checks is not counted), giving back the developer slot with branch and worktree kept, including a failed blocker write. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).blockOnRebaseConflict` | `classified-stop` | 2 | Blocks on a fourth replay conflict, after the run's three reconciliation attempts were used, whatever repair attempts remain, saying the attempts were already used and listing each with the commit it conflicted with and why no hold prevented it, including a failed blocker write. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).blockOnDivergedTarget` | `classified-stop` | 2 | Blocks before promotion on target disagreement, including a failed blocker write. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).blockOnPromotedDivergence` | `classified-stop` | 2 | Blocks on target disagreement after local promotion; the promotion stands. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).blockOnUnresolvedFindings` | `classified-stop` | 2 | Blocks on review findings after shared repairs, including a failed blocker write. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).blockOnFailingCheck` | `classified-stop` | 2 | Blocks on the failed check after shared repairs, including a failed blocker write. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).blockOnMissingPreservedChange` | `classified-stop` | 2 | Refuses a continuation holding none of its change; records cause and blocker. |
| `internal/orchestrator/harnesshistory.go` | `(*activeRun).holdOnForeignHistory` | `call:fail` | 1 | Ends a run whose checkout is at the commit the harness recorded but whose history the harness refuses as not its own, wherever in the run that is read, held for the development manager with a blocker saying so, the repair the round was carried out under given back, and no repair attempt or review round charged. |
| `internal/orchestrator/harnesshistory.go` | `(*activeRun).holdOnForeignHistory` | `classified-stop` | 1 | Classifies that ending as the harness's own step failing around the work, which is charged nothing. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).blockOnRefusedPaths` | `classified-stop` | 2 | Blocks on refused paths after shared repairs, including a failed blocker write. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).develop` | `classified-stop` | 4 | Stops on two unaccounted replies, failed publication of an accepted attempt, an attempt that was not started because what it was to be sent could not be recorded first (no repair attempt is spent), or an attempt the budget did not permit on its account, which is never waited out or reissued (no repair attempt is spent). |
| `internal/orchestrator/mcpask.go` | `(*activeRun).carryOutAsk` | `classified-stop` | 2 | Stops a developer that asked for MCP calls with no session to resume with the answers, or that kept asking after its limit was spent and it was told to go on without the calls. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).blockOnSpentRelaunchBudget` | `classified-stop` | 2 | Stops on provider death after relaunches and applicable recovery. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).blockOnSpentRelaunchBudget` | `phase-error` | 1 | Stops on provider death after relaunches and applicable recovery. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).recordDevelopment` | `classified-stop` | 3 | Reports a refused probe, provider clock stop without resumable state, or developer failure. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).recordDevelopment` | `phase-error` | 3 | Reports a refused probe, provider clock stop without resumable state, or developer failure. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).blockOnUsageLimit` | `classified-stop` | 2 | Blocks on an unusable provider wait, including a failed blocker write. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).endOnUsageWindow` | `call:fail` | 1 | Cancels and returns the claim for a later window without judging the change. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).reviewChange` | `classified-stop` | 3 | Records the invocation clock, a second reply the review contract cannot read, or a second ask made in a fresh reviewer session (after the provider refused the resume) that failed too. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).verify` | `classified-stop` | 3 | Check infrastructure failure, failed check, stage bound, individual timeout, or cancellation. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).verify` | `phase-error` | 1 | Check infrastructure failure, failed check, stage bound, individual timeout, or cancellation. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).gateProtectedPaths` | `phase-error` | 1 | Creates a path refusal before checks; shared repairs decide handback or terminal stop. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).integrate` | `classified-stop` | 4 | Refuses promotion lease, target settlement, or integration failure; any completed promotion stands. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).finish` | `call:complete` | 1 | Completes before proof-based cleanup and separate landing checks. |
| `internal/orchestrator/mergequeueadmission.go` | `(*activeRun).holdFromMergeQueue` | `classified-stop` | 2 | With `execution.merge_queue` on, ends a run whose target requires the forge's own merge queue, or whose protection could not be read, as an integration stop of cause `merge-queue-held` with the approval standing, including a blocker the tracker would not take; nothing was admitted, replayed, or merged. |
| `internal/orchestrator/mergequeueadmission.go` | `(*activeRun).admitToMergeQueue` | `classified-stop` | 1 | With `execution.merge_queue` on, ends a run whose approved change could not be admitted to its target's merge queue — a check or review not yet passed, a commit, record, or publishing reading that failed, or a forge that could not say what its queue establishes — as a promotion that failed; nothing was admitted or moved. |
| `internal/orchestrator/approvedunchanged.go` | `(*activeRun).completeUnchanged` | `call:fail` | 4 | Ends a run whose reviewer approved a change with no file differences from its base, met as the commit for the merge queue or the promotion finding nothing above the base: nothing is queued or promoted, the item is closed where the change discharges it and otherwise put back open, parked or waiting on the work the landing named, and the run succeeds complete with its branch and worktree kept. An outcome note, a closure, a reopening, or the terminal record that could not be written ends it failed. |
| `internal/orchestrator/approvedunchanged.go` | `(*activeRun).completeUnchanged` | `classified-stop` | 4 | Ends a run whose reviewer approved a change with no file differences from its base, met as the commit for the merge queue or the promotion finding nothing above the base: nothing is queued or promoted, the item is closed where the change discharges it and otherwise put back open, parked or waiting on the work the landing named, and the run succeeds complete with its branch and worktree kept. An outcome note, a closure, a reopening, or the terminal record that could not be written ends it failed. |
| `internal/orchestrator/approvedunchanged.go` | `(*activeRun).completeUnchanged` | `status-write` | 1 | Reports a run succeeded and complete once its approved change is found to have no file differences from its base and its item is settled; the record is ended by the run store's narrow update for it (`UnchangedRunCompleted`, below), on the run as stored. |
| `internal/orchestrator/environmentsleft.go` | `(*activeRun).completeEnvironmentsConfirmed` | `call:fail` | 4 | Ends a re-run of an item whose earlier change landed with environments still to be checked, once the configured checks and those environments' tests all passed at the target's head before any developer turn: nothing is reviewed or integrated, the item is closed, the entries the development manager's list held for it are closed, and the run succeeds complete with its branch and worktree kept. A run whose record does not discharge its item, or an outcome note, closure, or terminal record that could not be written, ends it failed. |
| `internal/orchestrator/environmentsleft.go` | `(*activeRun).completeEnvironmentsConfirmed` | `classified-stop` | 3 | Ends a re-run of an item whose earlier change landed with environments still to be checked, once the configured checks and those environments' tests all passed at the target's head before any developer turn: nothing is reviewed or integrated, the item is closed, the entries the development manager's list held for it are closed, and the run succeeds complete with its branch and worktree kept. A run whose record does not discharge its item, or an outcome note, closure, or terminal record that could not be written, ends it failed. |
| `internal/orchestrator/environmentsleft.go` | `(*activeRun).completeEnvironmentsConfirmed` | `status-write` | 1 | Reports a run succeeded and complete once the environments its earlier landed change left still to be checked all passed at the target's head and its item is closed; the record is ended by the run store's narrow update for it (`EnvironmentsConfirmedCompleted`, below), on the run as stored. |
| `internal/orchestrator/mergequeueadmission.go` | `(*activeRun).completeQueued` | `status-write` | 1 | Reports a run succeeded once its approved change is admitted to the merge queue; the record is ended by the run store's narrow update for it (`QueuedRunCompleted`, below), on the run as stored after the tracker writes. Once the queue holds the entry it never fails the run: where the run's record will not take the admission or this ending, the run is left in flight (`leftInFlightForQueue`) and the next sweep ends it waiting on the entry, writing the admission onto the run first where the record never took it (`adoptUnrecordedAdmission` in `mergequeuewait.go`). An item note the tracker would not take stops nothing: it is tried with backoff for at least one tracker call's bound and then left on the run for `yoyo reconcile` to write (`mergequeuenote.go`). |
| `internal/orchestrator/mergequeuerecovery.go` | `(MergeQueueRunHandback).HandBack` | `status-write` | 1 | Fails a run whose merge queue candidate was a defect of its change, once its queued merge is confirmed withdrawn, including one that ended succeeded when its change was approved, since that change never landed: records the failing check and a blocker, blocks the item, and dockets the run for the existing repair continuation. An approved developer's change the queue released for something that says nothing about the change is recorded instead as an integration stop of cause `merge-queue-released`, with its approval, checks and commit kept, which the harness resumes by itself. A cancelled run keeps its status. Charges no repair attempt and preserves the branch, checkout, and session. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).complete` | `call:fail` | 6 | Refuses unrecorded publication, an unsaved landing configuration comparison, or outcome, item, or state write failures; otherwise succeeds. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).complete` | `classified-stop` | 6 | Refuses unrecorded publication, an unsaved landing configuration comparison, or outcome, item, or state write failures; otherwise succeeds. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).complete` | `status-write` | 2 | Refuses unrecorded publication, an unsaved landing configuration comparison, or outcome, item, or state write failures; otherwise succeeds. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).stop` | `call:fail` | 2 | Dispatches pauses separately from terminal usage windows, escalation, stops, and ordinary failure. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).stop` | `call:escalate` | 1 | Dispatches pauses separately from terminal usage windows, escalation, stops, and ordinary failure. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).escalate` | `call:fail` | 3 | Succeeds without promotion and parks the item; failures of that account end failed. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).escalate` | `status-write` | 2 | Succeeds without promotion and parks the item; failures of that account end failed. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).returnForDesign` | `call:fail` | 3 | Succeeds without promotion and returns the item labelled `needs-design`; failures of that account end failed. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).returnForDesign` | `status-write` | 1 | Reports a run succeeded without promotion once its item is back in the backlog labelled `needs-design`; the record is ended by the run store's narrow update for it (`RaisedForDesignCompleted`, below), on the run as stored. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).fail` | `status-write` | 2 | Shared terminal state and outcome writes, accounting for causes outside the work, preservation, and docketing; no cleanup. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).recordEndingAfterRefusedSave` | `status-write` | 1 | One salvage of the ending into the last valid durable state after schema refusal. |
| `internal/orchestrator/pipeline.go` | `(*activeRun).attemptReview` | `classified-stop` | 3 | Rejects a failed review invocation, a review result that cannot be taken for its attempt and candidate, or a reviewer that ran on the wrong model. |
| `internal/orchestrator/untouchedbase.go` | `(*activeRun).blockOnBaseFailing` | `classified-stop` | 2 | Blocks at the checks, spending no repair attempt, on a run whose failing tests the change does not touch failed again and also fail on the base commit, as `base-failing`, including a failed blocker write. |
| `internal/orchestrator/nocheckran.go` | `(*activeRun).blockOnNoCheckRan` | `classified-stop` | 2 | Blocks before review on a change every configured check of which could not run, as `no-check-ran`, including a failed blocker write. |
| `internal/orchestrator/install.go` | `(*activeRun).blockOnInstall` | `classified-stop` | 2 | Blocks a run whose declared install step failed for a cause outside the change, as `install-unavailable` once its tries are spent or `install-never-worked` at once, including a failed blocker write. |
| `internal/orchestrator/environments.go` | `(*activeRun).blockOnEnvironments` | `classified-stop` | 2 | Blocks a run before any developer turn when none of the environments its work item names was usable, as `environments-missing`, including a failed blocker write. |
| `internal/orchestrator/reviewbound.go` | `(*activeRun).blockOnReviewBound` | `classified-stop` | 2 | Blocks before any check or review on a change the reviewer could not be shown — source or test files the review bound would keep out, or a whole copy too large because of the change — after its one hand-back, including a failed blocker write. |
| `internal/orchestrator/reviewbound.go` | `(*activeRun).blockOnReviewCopy` | `classified-stop` | 2 | Blocks before any check or review, spending no repair attempt, on a run whose reviewer's copy is too large because of what does not come from the change, including a failed blocker write. |
| `internal/orchestrator/reviewbound.go` | `(*activeRun).gateReviewBound` | `classified-stop` | 1 | Fails a document run before any check or review when its reviewer's copy is too large; the document goes back to its owner. |
| `internal/orchestrator/publish.go` | `(*activeRun).blockOnUnlandedPullRequest` | `classified-stop` | 2 | Blocks on a forge landing neither merged nor queued, including a failed blocker write. |
| `internal/orchestrator/reconcile.go` | `(Reconciler).settleInterruptedLanding` | `status-write` | 1 | Records success for a confirmed queued forge landing; other answers reconcile or block. |
| `internal/orchestrator/reconcile.go` | `(Reconciler).completeIntegrated` | `status-write` | 1 | Records success after proving integration; cleanup requires that proof. |
| `internal/orchestrator/reconcile.go` | `(Reconciler).settleStopRequest` | `status-write` | 1 | Cancels an unheld run on its stop request; branch and checkout untouched. |
| `internal/orchestrator/reconcile.go` | `(Reconciler).saveTerminalFailure` | `status-write` | 1 | Fails an unfinishable interrupted run; already-terminal status retains its account. |
| `internal/orchestrator/runretirement.go` | `(RunRetirer).Retire` | `status-write` | 1 | Cancels a run whose closed item has a later settled confirmed merge through another run; releases its slot and reservations, preserves its artifacts and history, and notes retirement once without reopening the item. |
| `internal/orchestrator/redeploydrain.go` | `(*activeRun).pauseForRedeploy` | `call:fail` | 2 | Cancels without resumable state or durable marker; otherwise leaves the run in flight, a run whose change already landed included, for the maintenance sweep to finish. |
| `internal/orchestrator/selfcheck.go` | `(*activeRun).gateSelfVerification` | `phase-error` | 1 | Creates missing-verification refusal before checks; shared repairs decide its ending. |
| `internal/orchestrator/selfcheck.go` | `(*activeRun).blockOnMissingVerification` | `classified-stop` | 2 | Blocks on missing verification after shared repairs, including a failed blocker write. |
| `internal/runstate/environmental.go` | `CauseHandbackMissingChange` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseDirtyPrimary` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseWorktreeCheckoutKilled` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseSandboxSpawnFailure` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseStaleBinaryDispatch` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseTransportFailure` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseProcessVanished` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseUsageWindow` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseReplayKilled` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseDivergedTarget` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseRemoteAuthRefused` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseQueuedHeadBehind` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CausePersonMergeBehind` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseMergeQueueBehind` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseCheckStageBound` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseDeveloperSettingsNotApplied` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseCheckTimeLimit` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseMergeQueueHeld` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseMergeQueueFull` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseMergeQueueReleased` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseNoCheckRan` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseInstallUnavailable` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseInstallNeverWorked` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseGitLockHeld` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseEnvironmentsMissing` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/environmental.go` | `CauseEarlierAttemptRunning` | `EnvironmentalCause` | 1 | Closed cause listed under Causes outside the work; changing the vocabulary requires its account. |
| `internal/runstate/runupdate.go` | `(QueuedRunCompleted).apply` | `status-write` | 1 | Ends a run succeeded once its approved change is admitted to the merge queue, as a narrow update of the run as stored: the item stays claimed, the branch and worktree are kept for a handback, and no developer slot is held while the queue lands the change. Refused on a run with no admission recorded or one already ended another way. |
| `internal/runstate/runupdate.go` | `(UnchangedRunCompleted).apply` | `status-write` | 1 | Ends a run succeeded and complete, with nothing queued or integrated, once its reviewer approved a change with no file differences from its base and its item is settled, as a narrow update of the run as stored: it records the approval as one with no changes and where the settlement left an item it did not discharge, and keeps the branch and worktree. Refused on a run already ended another way. |
| `internal/runstate/environment.go` | `(EnvironmentsConfirmedCompleted).apply` | `status-write` | 1 | Ends a run succeeded and complete, with no developer turn, no review and nothing integrated, once the environments an earlier landed change left still to be checked all passed their tests at the target's head and its item is closed, as a narrow update of the run as stored: it records the run as confirmed by those tests and keeps the branch and worktree. Refused on a run already ended another way. |
| `internal/runstate/runupdate.go` | `(RaisedForDesignCompleted).apply` | `status-write` | 1 | Ends a run succeeded and complete, with the stop reason `work-item-needs-design`, once its developer raised that the item waits on the architect's design and the item is back in the backlog labelled `needs-design`, as a narrow update of the run as stored: nothing is integrated, and the branch and worktree are kept. Refused on a run already ended another way. |
| `internal/runstate/runupdate.go` | `(MergeQueueEntryLost).apply` | `status-write` | 1 | Fails a run that ended waiting on the merge queue once the sweep finds its entry gone, or let go without landing and without a handback reaching the run, as a narrow update of the run as stored: records the reason and the blocker the item was given, keeps the branch and worktree, and is docketed for the development manager (`(Reconciler).stopLeftByMergeQueue` in `internal/orchestrator/mergequeuewait.go`). Changes nothing on a run whose change landed or that already ended another way. |
| `internal/runstate/forgefeedback.go` | `(FeedbackRepairRefused).apply` | `status-write` | 1 | Stops a run waiting for a person to merge its pull request when a review there requested changes, or a comment was left on a line, after its repair budget was spent: ends it failed on the spent budget with the feedback as its repair input and a blocker, as a narrow update of the run as stored, after the item is blocked; the forge check that stops it dockets it for the development manager, and the reconcile sweep's docket catches any it missed; her repair decision hands the same feedback back. Charges no repair attempt and keeps the branch, checkout, and session. Refused on a run that is not waiting on that pull request or still has a repair attempt left. |
| `internal/runstate/stopclass.go` | `StopChecks` | `StopClass` | 1 | Closed recorded class: checks. Identifies the stopping operation; grants no action. |
| `internal/runstate/stopclass.go` | `StopReview` | `StopClass` | 1 | Closed recorded class: review. Identifies the stopping operation; grants no action. |
| `internal/runstate/stopclass.go` | `StopIntegration` | `StopClass` | 1 | Closed recorded class: integration. Identifies the stopping operation; grants no action. |
| `internal/runstate/stopclass.go` | `StopPublish` | `StopClass` | 1 | Closed recorded class: publish. Identifies the stopping operation; grants no action. |
| `internal/runstate/stopclass.go` | `StopCleanup` | `StopClass` | 1 | Closed recorded class: cleanup. Identifies the stopping operation; grants no action. |
| `internal/runstate/stopclass.go` | `StopRecording` | `StopClass` | 1 | Closed recorded class: recording. Identifies the stopping operation; grants no action. |
| `internal/runstate/stopclass.go` | `StopProvider` | `StopClass` | 1 | Closed recorded class: provider. Identifies the stopping operation; grants no action. |
| `internal/runstate/stopclass.go` | `StopOutside` | `StopClass` | 1 | Closed recorded class: outside. Identifies the stopping operation; grants no action. |
| `internal/runstate/stopclass.go` | `StopCancelled` | `StopClass` | 1 | Closed recorded class: cancelled. Identifies the stopping operation; grants no action. |
| `internal/runstate/stopclass.go` | `StopHarness` | `StopClass` | 1 | Closed recorded class: harness. Identifies the stopping operation; grants no action. |
| `internal/runstate/stopclass.go` | `StopUnknown` | `StopClass` | 1 | Closed recorded cause: `unknown`; grants no action. |
| `internal/runstate/stopclass.go` | `StopCheckTimeout` | `StopClass` | 1 | Closed recorded cause: `check-timeout`; grants no action. |
| `internal/runstate/stopclass.go` | `StopProviderIdle` | `StopClass` | 1 | Closed recorded cause: `provider-idle`; grants no action. |
| `internal/runstate/stopclass.go` | `StopProviderBudget` | `StopClass` | 1 | Closed recorded cause: `provider-budget`; grants no action. |
| `internal/runstate/stopclass.go` | `StopRelaunchBudget` | `StopClass` | 1 | Closed recorded cause: `relaunch-budget`; grants no action. |
| `internal/runstate/stopclass.go` | `StopRepairBudget` | `StopClass` | 1 | Closed recorded cause: `repair-budget`; grants no action. |
| `internal/runstate/stopclass.go` | `StopIntegrationBudget` | `StopClass` | 1 | Closed recorded cause: `integration-budget`; grants no action. |
| `internal/runstate/stopclass.go` | `StopPromotionWait` | `StopClass` | 1 | Closed recorded cause: `promotion-wait`; grants no action. |
| `internal/runstate/stopclass.go` | `StopUsagePause` | `StopClass` | 1 | Closed recorded cause: `usage-pause`; grants no action. |
| `internal/runstate/stopclass.go` | `StopOperator` | `StopClass` | 1 | Closed recorded cause: `operator-stop`; grants no action. |
| `internal/runstate/stopclass.go` | `StopManager` | `StopClass` | 1 | Closed recorded cause: `manager-stop`; grants no action. |
| `internal/runstate/stopclass.go` | `StopRedeploy` | `StopClass` | 1 | Closed recorded cause: `redeploy-drain`; grants no action. |
| `internal/runstate/stopclass.go` | `StopDeadClaim` | `StopClass` | 1 | Closed recorded cause: `dead-claim`; grants no action. |
| `internal/runstate/stopclass.go` | `StopDeveloperAccount` | `StopClass` | 1 | Closed recorded cause: `developer-account`; grants no action. |
| `internal/runstate/stopclass.go` | `StopReviewAccount` | `StopClass` | 1 | Closed recorded cause: `review-account`; grants no action. |
| `internal/runstate/stopclass.go` | `StopEscalated` | `StopClass` | 1 | Closed recorded cause: `work-item-escalated`; grants no action. |
| `internal/runstate/stopclass.go` | `StopNeedsDesign` | `StopClass` | 1 | Closed recorded cause: `work-item-needs-design`; grants no action. |
| `internal/runstate/stopclass.go` | `StopContextBound` | `StopClass` | 1 | Closed recorded cause: `context-bound`; grants no action. |
| `internal/runstate/stopclass.go` | `StopStateBound` | `StopClass` | 1 | Closed recorded cause: `state-bound`; grants no action. |
| `internal/runstate/stopclass.go` | `StopEventBound` | `StopClass` | 1 | Closed recorded cause: `event-bound`; grants no action. |
| `internal/runstate/stopclass.go` | `StopIntegrationPolicy` | `StopClass` | 1 | The configured policy leaves promotion outside this run; grants no action. |
| `internal/runstate/stopclass.go` | `StopRecoveryWindow` | `StopClass` | 1 | A boundary spent its bounded recovery waits; grants no action. |
| `internal/runstate/stopclass.go` | `StopReviewBound` | `StopClass` | 1 | Closed recorded cause: `review-bound`; grants no action. |
| `internal/runstate/stopclass.go` | `StopLostRaces` | `StopClass` | 1 | Closed recorded cause: `lost-races`; grants no action. |
| `internal/runstate/stopclass.go` | `StopReviewBudget` | `StopClass` | 1 | Closed recorded cause: `review-budget`; grants no action. |
| `internal/runstate/stopclass.go` | `StopBaseFailing` | `StopClass` | 1 | Closed recorded cause: `base-failing`; grants no action. |
| `internal/runstate/stopclass.go` | `StopForgeQueueRequired` | `StopClass` | 1 | Closed recorded cause: `forge-queue-required`; grants no action. |
```

