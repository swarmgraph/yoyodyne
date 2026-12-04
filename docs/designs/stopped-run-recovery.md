---
id: stopped-run-recovery
kind: design
title: 'Stopped run recovery: every step from the stop to the run going on, and what each step may never do'
supports:
    - v1-goals
covers:
    - internal/triage
    - internal/runstate/stopcause.go
    - internal/runstate/runstop.go
    - internal/runstate/docket.go
    - internal/runstate/triage.go
    - internal/runstate/triagecarryout.go
    - internal/runstate/triagedecision.go
    - internal/runstate/triageoverride.go
    - internal/runstate/rerun.go
    - internal/runstate/escalation.go
    - internal/runstate/escalationended.go
    - internal/runstate/integrationresume.go
    - internal/orchestrator/triage.go
    - internal/orchestrator/triagecaps.go
    - internal/orchestrator/carryout.go
    - internal/orchestrator/carryoutcause.go
    - internal/orchestrator/carryoutstart.go
    - internal/orchestrator/rerun.go
    - internal/orchestrator/repaircontinue.go
    - internal/orchestrator/resumable.go
    - internal/orchestrator/stopcauses.go
    - internal/orchestrator/escalate.go
    - internal/orchestrator/docketnothingkept.go
    - internal/orchestrator/docketredispatch.go
    - internal/orchestrator/docketsupersededruns.go
checked_at: 16d93ff4e7eafd5300b11de1c2a8689d2547ade8
status: active
revisions:
    - action: created
      by: architect
      at: 2026-10-15T09:22:49.968988Z
      reason: 'yoyodyne-gtx: the one design for stopped run recovery the operator asked for on October 8, written again whole against recoverable-and-terminal-failures as amended on October 12, after review refused the October 9 copy (document-642.1) for contradicting it; that copy is not to be published'
    - action: amended
      by: architect
      at: 2026-10-18T01:19:46.462493Z
      reason: 'Answers the developer''s report-ba29f069 from the merge-finishing slice: a stop the harness itself takes on, by continuing the run or confirming its merge, now leaves the development manager''s list and takes the place of any earlier wait, so a wait never brings a closed stop back. Changes step 2, the writes of steps 5 and 8, slice 2''s tests and one reviewer check; nothing else.'
    - action: amended
      by: architect
      at: 2026-10-19T19:09:00.497254Z
      reason: 'Answers the reviewer''s report-0b4eddea: failing tests a change did not touch that fail again and also fail on the base commit, ruled outside the work on October 19, are added to step 1''s list so the hold on new work keeps them out of its count, and step 1 now says any cause recoverable-and-terminal-failures places outside the work is added here in the same decision. Adds one slice 1 test, one reviewer check and one rejected alternative; nothing else.'
    - action: amended
      by: architect
      at: 2026-10-20T02:11:47.339332Z
      reason: 'Answers the reviewer''s report-40dbc3db on the fix counting unrecognised stop causes toward the hold on new work (yoyodyne-ifd.428.99.12): step 1 now names the usage limit, a provider session ending after its retries, an unusable provider account and a stop by the operator or the development manager as outside the work, and rules that a dead process, a cancellation with no recorded origin, and a publishing failure other than the two named count toward the hold. Adds slice 1 tests, one reviewer check and two rejected alternatives; nothing else.'
    - action: amended
      by: architect
      at: 2026-10-23T00:04:59.548363Z
      reason: 'yoyodyne-ifd.432.25.12: rules who may raise an item''s limit on attempts once the development manager''s own five raises are used. Past her five she asks the Lead Product Manager, who may grant up to five more, each recorded with the item''s cost so far; after ten no role raises it again and the item is rewritten, split or closed; the operator is told afterwards in his summary and is never asked. Adds one subsection to step 3 and corrects its ''widen a budget'' line; nothing else changes. The ownership design''s hand case for this raise follows in its own revision.'
    - action: amended
      by: architect
      at: 2026-10-24T22:27:28.123672Z
      reason: 'yoyodyne-ifd.432.25.20: the revision the follow-up queue design and the forward-progress design (yoyodyne-ifd.428.112) both promised. Rule 1 gains the one exception that a wait''s follow-up is kept in the follow-up store and named on the run record; step 1 records what failed; step 2 keeps a stop off the list only while its wait''s follow-up is open and before its first deadline, and a wait the harness records while the development manager is unavailable keeps the stop listed; step 3 requires a wait to write its follow-up and refuses a third use of the same act on the same failure; step 5 adds the harness''s own continue within the forward-progress bounds; step 8 records a wait where the harness finds no merged commit. Adds slice tests, reviewer checks and two rejected alternatives; nothing else changes.'
    - action: amended
      by: architect
      at: 2026-10-25T00:43:49.426245Z
      reason: 'Applies the design for fewer lifecycle states (yoyodyne-ifd.428.113): the unresolved hold leaves step 3''s closed list of decisions and becomes a wait that keeps the stop listed; step 2 says such a wait takes nothing off the list whoever recorded it; step 4''s unknown result puts that wait on the run; slices, reviewer checks, the designs this amends and one rejected alternative follow. The forward-progress additions to steps 1, 3 and 5 were already made on October 24 and are unchanged; nothing else changes.'
    - action: amended
      by: architect
      at: 2026-10-27T10:36:55.654698Z
      reason: 'Approves amendment-e6fce551 from the developer on the hold on new work''s count of stop causes (yoyodyne-ifd.428.99.15): step 1 named execution.integration_retries_before_reconciliation as the limit on lost races to merge, but the code uses that setting for replays that stop on the change itself, and lost races have a fixed limit of five. Step 1 now names the limit of five and says a replay stopped past the setting is about the work and counts toward the hold. Rests on the developer''s account of the code, not read by the architect. Nothing else changes.'
    - action: amended
      by: architect
      at: 2026-10-30T11:02:57.974046Z
      reason: 'Approves amendment-37d821dd from the developer on the landing-conflict fix (yoyodyne-ifd.429.96): a lost race whose replay applied cleanly onto the newer target branch and passed its checks is not counted toward the five, each retry starts from the target branch as it stands then, and a conflict at landing gets one reconciliation attempt not charged to repair attempts. Step 1 only; rests on that item''s conditions for being done, not its code. Nothing else changes.'
    - action: amended
      by: architect
      at: 2026-11-18T15:52:07.594856Z
      reason: 'yoyodyne-ifd.428.160 and yoyodyne-ifd.428.99.26: step 1 now states plainly that a stop with an unrecognised reason and the harness''s own failures charge no repair attempt, are listed at once with the change kept, and count toward the hold on new work, read from the specific cause rather than the three-way cause (reviewer reports 297c50db and 94a66ddb). A new subsection rules that the two stored logs, docket.jsonl and docket-closed.jsonl, are retired in steps rather than kept as a rebuilt copy, and that slice 2 comes before slice 3 (reports dfabb4ae and 316cac33). Read at commit 11ccc6a1. No other section changes.'
    - action: amended
      by: architect
      at: 2026-11-20T01:15:47.787501Z
      reason: 'amendment-bfea6bc6, approved Nov 19, from the slice 2 developer (yoyodyne-ifd.428.99.3): the Nov 18 subsection wrongly said escalations and failed starts have no stop on a run record. Every entry whose run has a run record (stopped runs, failed starts, escalations, stuck publications, merge disagreements) is now worked out from it; the code that builds entries moves next to the one listing function; the latest decision on a stop is the one shown. Read at commit 8c492930. No other section changes.'
    - action: amended
      by: architect
      at: 2026-11-20T16:30:17.009052Z
      reason: 'amendment-7727641a, approved Nov 19, from the developer of the extra-attempts build (yoyodyne-ifd.432.25.13): the paragraph saying the operator types a raise past the development manager''s five until the build lands is replaced by one saying the harness carries out the Lead Product Manager''s raise, tells the operator afterwards and refuses a raise past ten, so it is no longer a case for the operator''s hand. Read at commit bba1815a. Held until that build closes; the ownership design''s matching revision (document-3150.1) is held the same way. No other text in the subsection or the design changes.'
    - action: amended
      by: architect
      at: 2026-11-20T18:08:30.003049Z
      reason: 'Part of replacing the coined vocabulary in the governed documents (yoyodyne-ifd.437.21): step 4''s list of what it reads used the retired word for a required check, and now says required checks. Read whole at commit 5d0520ed. No other text in the section or the design changes.'
    - action: amended
      by: architect
      at: 2026-11-22T04:45:41.90194Z
      reason: 'Step 1 now lists a tracker write whose retries ran out, and catching up with the target branch whose retries ran out for a reason other than a conflict, as outside the work, for the build that stops charging them (428.99.35 in the body). It stands alone: the failures design already keeps out of the hold exactly the causes step 1 lists. Replaces the held document-3386.1 and the dropped failures revision document-3400.1. Read at commit 7459b7cb. No other section changes.'
    - action: amended
      by: architect
      at: 2026-11-23T17:44:50.138616Z
      reason: Says which parts of stopped run recovery are built and which are not, because the steps read as if all had landed. Parts read in the code at main e78f63e889a3 are kept apart from parts that rest on the November 21 second reading at 848d86190, and the list says it is not complete. Adds that the tracker write ruling is not built in the hold's sorting. No rule, slice or test changes; only this section is replaced.
    - action: amended
      by: architect
      at: 2026-11-26T00:38:19.582408Z
      reason: 'yoyodyne-32of.2: step 1 allows up to three attempts for a conflict at landing instead of one, as decision 3 of approved changes that no longer merge on main says, and a fourth conflict stops the run. It names the build (yoyodyne-ifd.429.298) that still allows one until it lands. Adds a November 25 ruling and changes the must never line; the subsection on where stops are kept is unchanged. Read whole at 0f35eeff1e4a.'
    - action: amended
      by: architect
      at: 2026-12-04T01:50:46.289634Z
      reason: 'yoyodyne-ihd7.8: the design names none of the code it describes. This adds the list, checked against main at 16d93ff4. The section''s text is unchanged.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-10-15T09:22:49.968988Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 998, for document-998.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-10-18T01:19:46.462493Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1185, for document-1185.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 2
      by: harness
      at: 2026-10-19T19:09:00.497254Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1298, for document-1298.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 3
      by: harness
      at: 2026-10-20T02:11:47.339332Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1318, for document-1318.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 4
      by: harness
      at: 2026-10-23T00:04:59.548363Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1522, for document-1522.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 5
      by: harness
      at: 2026-10-24T22:27:28.123672Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1657, for document-1657.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 6
      by: harness
      at: 2026-10-25T00:43:49.426245Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1667, for document-1667.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 7
      by: harness
      at: 2026-10-27T10:36:55.654698Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1845, for document-1845.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 8
      by: harness
      at: 2026-10-30T11:02:57.974046Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1969, for document-1969.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 9
      by: harness
      at: 2026-11-18T15:52:07.594856Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3007, for document-3007.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 10
      by: harness
      at: 2026-11-20T01:15:47.787501Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3145, for document-3145.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 11
      by: harness
      at: 2026-11-20T16:30:17.009052Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3153, for document-3153.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 12
      by: harness
      at: 2026-11-20T18:08:30.003049Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3195, for document-3195.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 13
      by: harness
      at: 2026-11-22T04:45:41.90194Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3402, for document-3402.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 14
      by: harness
      at: 2026-11-23T17:44:50.138616Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3722, for document-3722.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 15
      by: harness
      at: 2026-11-26T00:38:19.582408Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4082, for document-4082.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 16
      by: harness
      at: 2026-12-04T01:50:46.289634Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5029, for document-5029.1 under the automatic approval policy
---
# Stopped run recovery: every step from the stop to the run going on, and what each step may never do

## What this is for

The operator's direction of October 8 asked for one design covering stopped run recovery (yoyodyne-gtx). About a third of the 479 items filed from September 23 to October 7 concerned it, and its fixes came in chains where each fix broke something the one before had mended, because each step was designed on its own. This design states every step a stopped run can take: the stop itself, the development manager's list, her decision, the harness carrying it out, continuing the same run, a repair, a rerun, and finishing a merge. For each step it says what the step reads, what it writes, and what it must never do. It serves the autonomy goal: a stopped run should reach a decision and an effect without a person carrying it, and without a fix to one step undoing another.

It replaces the design written on October 9 (document-642.1), which review refused because it contradicted [recoverable-and-terminal-failures](recoverable-and-terminal-failures.md) as amended on October 12. That copy is not to be published. This design agrees with recoverable-and-terminal-failures in full and with [fresh-factory-health-and-preserved-run-recovery](fresh-factory-health-and-preserved-run-recovery.md), and amends the second in one place, named below. It works with [follow-ups](follow-ups.md), which keeps every wait this design records, and with [forward progress](forward-progress.md), which says what the harness may do on its own while the development manager is unavailable and how often one act may be taken on one failure. It applies [fewer lifecycle states](fewer-lifecycle-states.md), under which there is no unresolved hold of its own: what was one is a wait that keeps the stop listed.

## What it rests on, and what was not read

Read at commit fac5822d: recoverable-and-terminal-failures, fresh-factory-health-and-preserved-run-recovery, and [management-and-supervision](management-and-supervision.md). Read at commit 46bbf9eb for the October 19 revision of step 1: recoverable-and-terminal-failures again, and `internal/runstate/stopcause.go`, which names the stop causes a run record prints. Read at commit 25ddd3dd for the first October 24 revision: follow-ups and forward progress. Read at commit 48d4541a for the second October 24 revision: fewer lifecycle states, forward progress again, and this design. Read at commit e78f63e889a3 for the November 23 revision of this section: this design, recoverable-and-terminal-failures, the part of `internal/runstate/stopcause.go` that sorts a stop's cause, and the two readings of these designs against the code made on November 21, `docs/diagnoses/yoyodyne-ifd-437-84-2.md` and `docs/diagnoses/yoyodyne-ifd-437-84-2b.md`. Not read for this design: the code in `internal/orchestrator` (`triage.go`, the carry out files, `rerun.go`, `repaircontinue.go`, `schedule.go`, `pipeline.go`) and `internal/triage/window.go`. Where this design names how the code behaves as it ships and does not name a commit the code was read at, it takes that from tracker notes, reports and those two readings. A developer building a slice reads the code it changes first. Where the code does something this design does not account for, the slice stops and the architect is asked, rather than the design being bent around it.

### What is built and what is not

The steps below state what must hold once every slice has landed. Several slices have not landed, so a step is not an account of the code today. This list says where some parts stand. It is not complete, and a part it does not name may be built or not.

Read in the code at commit e78f63e889a3:

- **What the hold on new work counts.** The sorting in `internal/runstate/stopcause.go` counts the harness's own failures, a dead process, a cancellation naming no origin, and a stop cause it does not recognise. A publishing failure counts too, unless the forge's retries ran out; a merge refused for a reason not about the change records a cause of its own and is kept out. That part of step 1 is built.
- **A tracker write whose retries ran out.** The same file leaves a spent retry window out of the hold's count only at the forge's and the provider's boundaries, so this stop still counts. The ruling of November 21 is not built there; the work that builds it is the item counting these stops as outside the work (yoyodyne-ifd.428.99.35).

From the second reading of November 21, at commit 848d86190, and not read again for this revision:

- **The stop on the run record** is built with its three causes. What failed, as four parts, is not recorded, so nothing refuses a third use of the same act on the same failure.
- **A stop whose reason the harness does not recognise** still charges a repair attempt, against the ruling of November 18. The work is slice work already open (yoyodyne-ifd.428.99.28). A stop that records no reason at all charges nothing.
- **The list of stopped runs** is still kept in the two logs, and slices 2 and 3 have not landed.
- **A wait recorded through `run.recover`** is a wait on another item only, with no check, owner or deadlines. Follow-ups are written for two holds and for no stopped run.
- **Repair, rerun, giving the item back and asking the Lead Product Manager** are not carried by `run.recover`, which refuses them as not yet built; they go through the older triage path. The unresolved hold is still an action there.
- **The harness continuing a run by itself.** It does so after a session that went silent and at the check stage, without asking whether the development manager is available. Those continues do not go through `run.recover`. The bounded continues of step 5 while she is unavailable are not built.
- **One way of deciding whether a run can resume** is partly built: the function is in `internal/orchestrator/resumable.go`, but a continue decision and the resuming of a stopped landing each keep a copy of its rules.
- **Steps 7 and 8** are largely built through the older triage path: a rerun gives its claim back, and a refused merge keeps its record.
- **Two limits this design takes from recoverable-and-terminal-failures** are not built: the thirty minutes at the provider boundary, where two hours still stands, and the fifteen minutes of waiting while holding the promotion lease. What is built in `internal/runstate/promotion.go` limits only the wait to get the lease. A forge outage gives the lease back before the wait.
- **Failing tests that also fail on the base commit** have a stop cause, but nothing sets it yet.
- **Beside this design,** the program manager's record of repeated stop causes, kept in `internal/runstate/stopcause.go`, groups stops by the recorded cause, the kind of cause and the step. It carries no item or failing check, refuses nothing, and is not the record of what failed that step 1 asks for. The first of these facts was read in the code at commit e78f63e889a3.

## The rules that hold across every step

1. **One record.** Every step reads and writes the run record and the item's recovery budget, under the run lease. No step keeps a list, a counter or a decision of its own anywhere else. The development manager's list of stopped runs is worked out from run records each time it is read. The one exception is a wait's follow-up: it is kept in the follow-up store that [follow-ups](follow-ups.md) describes, because that store runs its check and keeps its deadlines for every kind of wait, and the run record names it by its identifier on the stop the wait was recorded for.
2. **One way of deciding whether a run can resume.** Whether a run can go on, and from which step, is decided by one function over the run's saved state (the work on one function deciding whether a paused run can resume, yoyodyne-0rm). The watch session coming back after a redeploy, `yoyo run` on an item, and the carrying out of a decision all call it. None decides it its own way.
3. **One unit of budget.** A repair grant and a repair attempt are counted in the same unit, one attempt (yoyodyne-ifd.428.86). A rerun is counted apart, as one rerun for each stop.
4. **A cause is decided once.** It is decided when the run stops and never changed by a later step. A later stop of the same run is a new stop, decided afresh (yoyodyne-ifd.428.74).
5. **Nothing was judged when the cause is outside the work.** A stop outside the work charges no repair attempt and no review round, and the change is kept, as recoverable-and-terminal-failures already says.
6. **Every act is recorded before it is taken and read back after.** How a request is bound to what the caller saw, how a repeat is recognised, and the three results applied, refused and unknown are those of `run.recover` in fresh-factory-health-and-preserved-run-recovery, and are not restated here. This holds the same for an act the harness takes on its own under [forward progress](forward-progress.md), which is recorded with the harness as the one who acted.

## Step 1: the run stops

Reads: what ended the run, the run's counters, and the bounds recoverable-and-terminal-failures sets for each boundary.

Writes: one stop on the run record, carrying the attempt number, the stop time, the step the run was at, the candidate commit, whether the change is kept, the evidence (the failing check's output, the reviewer's findings, the provider's last message, as applies), what failed (below), and one of three causes:

- **About the work:** a failing check, a repair verdict from the reviewer, a conflict on replay that the developer can resolve, a review refusal. While repair attempts remain, the run goes straight back to its developer and is not listed. When they are spent, it stops and is listed. An approved change that conflicts with the target branch when it lands is the one exception: it gets up to three attempts of its own to bring the change level with the target branch, one for each conflict, whatever repair attempts remain, each recorded as a reconciliation and none counted against the repair attempts. A fourth conflict stops the run as about the work, with the change kept, and the stop says the reconciliation attempts were already used. Decision 3 of [approved changes that no longer merge](approved-changes-that-no-longer-merge.md) sets that number and what each attempt starts from.
- **Outside the work:** a check stopped by its time limit once both reruns or three times its limit are spent; a provider's usage limit spent, whether it paused the run or refused it; the AI provider ending a session, or a session producing no output for longer than it is allowed, once the reissues and the thirty minutes the provider boundary allows are spent; the developer's or the reviewer's provider account being unusable, such as a login that has lapsed; the operator or the development manager stopping the run; a redeploy the watch session could not pick up again; no configured check ran; the reviewer's session ending because its budget ran out before a verdict (yoyodyne-ifd.428.78, as the reports describe it); an approved change that has lost the race to merge five counted times, the fixed limit at which the run gives its developer slot back (yoyodyne-ifd.428.97), where each retry after a lost race starts from the target branch as it stands then, and a lost race whose replay onto the newer target branch applied cleanly and passed its checks is not counted (yoyodyne-ifd.429.96); a merge the forge refused for a reason not about the change (yoyodyne-doa); publishing to the forge stopped because the forge boundary's two hours of retries ran out; a write to the tracker that still failed when its retries ran out; catching the run up with the target branch, when that still failed after its retries ran out for a reason other than a conflict in the change, such as the target branch or the repository being unreadable (yoyodyne-ifd.428.99.35); failing tests the change did not touch that fail again when run once more and also fail on the base commit the change was built on, which means the target branch itself is failing (recoverable-and-terminal-failures, as ruled on October 19 for yoyodyne-ifd.429.86). Listed at once.
- **Uncertain:** the run may have merged and nothing said so. Listed at once, and only finishing the merge (step 8) may act on it.

Ruled on October 27, answering the developer's proposed change amendment-e6fce551 from the fix to the hold on new work's count (yoyodyne-ifd.428.99.15): `execution.integration_retries_before_reconciliation` is not the limit on lost races. It limits how many times an approved change is replayed onto the target branch when the replay stops on the change itself, through a conflict, a failing check or a repair verdict. A stop past that setting is about the work, as the first entry above says, and counts toward the hold on new work. Earlier copies of this step named that setting as the limit on lost races, which is not what it measures. This rests on the developer's account of the code, which the architect has not read; a slice that finds otherwise stops and asks.

Ruled on October 29, approving the developer's proposed change amendment-37d821dd from the fix for conflicts at landing (yoyodyne-ifd.429.96): a lost race whose replay onto the newer target branch applied cleanly and passed its checks is not counted toward the five, and each retry starts from the target branch as it stands then rather than from the base the change was last checked on. The replayed change is checked again and goes through review under the existing rules before it lands; nothing about the review or the checks is loosened. Attempts for a conflict at landing that are apart from the repair attempts are that item's too, and it allowed one. This rests on that item's conditions for being done as the Lead Product Manager admitted them, read on October 29, and not on its code; a slice that finds otherwise stops and asks.

Ruled on November 25, for the item revising three designs so a change brought up to date takes the merge queue's next turn (yoyodyne-32of.2): the one attempt for a conflict at landing becomes up to three, as decision 3 of approved changes that no longer merge says, and a fourth conflict stops the run. Until the build allowing the second and third attempts lands (yoyodyne-ifd.429.298), the code still allows one. A failing check or a refused review after an attempt is about the work and goes on as before, through the remaining repair attempts and then the development manager. The limit of three is held in code, the count is on the run record, and neither a restart nor a new build resets it. Read at commit 0f35eeff1e4a: this design and approved changes that no longer merge, both whole; no code was read. Rejected: one attempt, because the same change often conflicts again after hours in the queue and each further one then costs a decision and a new run; attempts without limit, because a change that keeps conflicting is a sign its files need splitting or its work ordering.

Ruled on November 21, for the build that stops charging these stops to the work (yoyodyne-ifd.428.99.35): a write to the tracker whose retries ran out, and catching the run up with the target branch when its retries ran out for a reason other than a conflict in the change, are outside the work and are on the list above. Neither says anything about the change: a developer cannot mend a tracker that will not take a write, or a target branch that cannot be read. As built, only the forge and provider limits are kept out, so these two spend a repair attempt and count toward the hold on new work; that account of the code is the one in the report that admitted the build, naming `internal/runstate/stopcause.go` and `runstop.go`, and was not read again for this revision. A conflict met while catching up is still about the work, as the first entry above says. Read at commit 7459b7cb: this design.

Alternatives rejected for the November 21 ruling:

- **Naming the two causes in recoverable-and-terminal-failures first.** That design keeps out of the hold exactly the causes this list names, so naming them there alone would leave the hold still counting them.
- **Landing a revision of each design together.** Each document lands through its own reviewed run, and two revisions each waiting for the other would never land.
- **Counting a conflict met while catching up as outside the work as well.** A conflict is something the developer can resolve, and the replay limits already bound it.

**What failed** is recorded on every stop, as four things together: the cause from the list above, the step the run was at, the failing check (or the failing tests with their files, where they can be named, or the kind of provider error), and the item. Two stops are the same failure when all four match. Nothing else, such as the time, the run, or the wording of an error message, enters the comparison, so a failure that comes back is recognised even when its output differs. Step 3 and [forward progress](forward-progress.md) use it to stop the same act being taken on the same failure again and again.

Every cause in the list outside the work is kept out of the hold on new work's count, as recoverable-and-terminal-failures says. A cause that recoverable-and-terminal-failures places outside the work is added to this list in the same decision, so the two designs never disagree about which stops the hold counts. This list may name a cause before that design does, as the ruling of November 21 above does for two; that design's hold reads this list, so the two still agree about what the hold counts. A provider account that cannot be used stops every run on that account the same way; it is kept out of the hold's count because the harness's pause on new work for provider capacity is what holds work for it (yoyodyne-ifd.435.10), and counting it as well would hold the same work twice for one cause.

Ruled on October 19, answering the reviewer's report-40dbc3db: the stops below count toward the hold on new work, as a failure of the harness itself does. They are not on the list above, because that list is the causes the hold leaves out; for what a stop charges, they are treated as outside the work, as the ruling of November 18 below says:

- **The process carrying the run died.** The run record cannot tell whether the harness's own process failed or the machine was shut down, and a harness process that keeps dying is what the hold exists to stop. Runs whose processes are found dead together when the watch session starts count as one stop, so one restart of the machine counts once and not once for each run it ended.
- **A cancellation whose origin is not recorded.** A cancellation is kept out only when the run record says it came from a person, from a recorded decision, or from the product restarting onto a new build, which is the redeploy named above. The harness records the origin of every cancellation it makes, and a cancellation that names none counts, as an unrecognised cause does.
- **Publishing the change to the forge failed** for any reason other than the two listed above: the forge boundary's retries running out, and a merge refused for a reason not about the change. A refusal of the harness's login or permission stops every run in the same way, so holding new work is right; the hold's escalation reaches the Lead Product Manager, who names the operator only where a credential or a repository setting is the cause.
- **The harness's own steps around the work failing**, such as recording the run or cleaning it up, and **any stop cause the harness does not recognise**, as recoverable-and-terminal-failures already says.

Counting a stop toward the hold changes only the hold. Whether a stop charges a repair attempt is decided by the three causes above, and none of these charges one, because nothing about the change was judged.

**Ruled on November 18** for the item settling how these stops are charged (yoyodyne-ifd.428.160), answering the reviewer's reports 297c50db and 94a66ddb on the first slice (yoyodyne-ifd.428.99.2), which said a stop with an unrecognised reason is about the work and charged:

- A stop whose reason the harness does not recognise charges no repair attempt and no review round. It is listed at once with its change kept, as a stop outside the work is, and it counts toward the hold on new work.
- Each of the harness's own failures in the list just above is the same: outside the work for what it charges, counted toward the hold.
- So such a stop records its cause as outside the work, and whether it counts toward the hold is read from its specific cause, as what failed records it, never from the three causes alone. The code that counts for the hold keeps out exactly the causes on the list outside the work and the cancellations whose origin is recorded, and counts every other stop.

Why: charging a repair attempt says the change was judged and found wanting. Nothing judged the change when the harness cannot say why the run stopped, or when the harness itself failed, and an attempt spent on it is taken from a developer who had nothing to mend (rule 5). Counting it toward the hold is what stops a harness that keeps failing in ways it cannot name from starting more work into the same failure, so the hold, and not the developer's attempts, is where such a stop costs.

Alternatives rejected:

- **Charging an unrecognised stop as about the work,** as the first slice's fourth condition said. A cause nobody can name is not evidence about the change, and a run that met it repeatedly would spend all its attempts and be given back for a fault in the harness.
- **A fourth cause for the harness's own failures.** Every step reads three causes, and a fourth would change them all for a difference only the hold needs; what failed already carries it.
- **Leaving these stops out of the hold as well.** A harness failing in a way nobody recognises would then keep starting work into the same failure.

A redeploy that the watch session picks up again at its next start, as it did for the change letting owning roles decide proposed changes on October 15, is not listed: the run goes on by step 5 by itself. It is listed only if picking it up is refused.

Must never: count a check stopped by its time limit as a failing check; charge a repair attempt or a review round for a cause outside the work; charge a repair attempt or a review round for a stop whose reason the harness does not recognise, or for the harness's own failure; decide whether a stop counts toward the hold from the three causes alone; end a run without writing a stop; write a stop that drops the reviewer's findings when a later check fails (yoyodyne-ifd.429.68); write a stop without what failed; count a replay stopped on the change itself as outside the work because the replay setting ran out; count toward the five lost races a replay that applied cleanly onto the newer target branch and passed its checks; charge any of the three reconciliation attempts for a conflict at landing against the repair attempts, or start a fourth; charge a repair attempt for, or count toward the hold, a tracker write whose retries ran out or a catching up with the target branch whose retries ran out for a reason other than a conflict in the change.

### Where stops and decisions are kept while the slices are built

Ruled on November 18 for the item asking what becomes of the two stored logs (yoyodyne-ifd.428.99.26), answering the developer's report dfabb4ae and the development manager's report 316cac33. Read at commit 11ccc6a1: `internal/runstate/docket.go`. As built, the development manager's list is kept per product in the state directory in two logs: `docket.jsonl`, one line for each stop, and `docket-closed.jsonl`, one line for each decision or wait recorded about a stop, joined to the stops by their key when the list is read. A third file, `docket-window.json`, records where the development manager's last reading of the list stopped.

Revised on November 19, approving the developer's proposed change amendment-bfea6bc6 from slice 2 (yoyodyne-ifd.428.99.3, run a4572183). The November 18 text said an escalation and a run that never started have no stop on a run record. That was wrong, and the parts below that depended on it are replaced. Read at commit 8c492930: this design. Not read: `internal/orchestrator/triage.go` and `runstop.go`; what this revision says of them rests on the developer's account of the code, and a slice that finds otherwise stops and asks.

The two logs are retired, not kept as a copy rebuilt from run records, in three steps:

1. **Slice 2** works the list out from run records, as rule 1 says, and writes nothing new to `docket.jsonl`. Lines already there are still read, so an entry recorded before the slice landed is not lost, but only where no run record carries that entry, so nothing is shown twice. Decisions and waits stay in `docket-closed.jsonl` for this slice, joined to an entry by its key and its time exactly as `DocketStore.List` joins them today.
2. **Slice 3** writes each decision and wait on the run record, bound to the stop it answers, as step 3 says, and writes nothing new to `docket-closed.jsonl`. Lines already there are still read for stops recorded before the slice landed.
3. **Once no entry on the list is read from either log,** the development manager admits one small item that stops reading them. The files are left in place, unchanged, as the history they are.

**Which entries are worked out from run records.** Slice 1 writes a stop on every run that ends with a stop reason, including a run that failed before it took its item and a run that escalated. The list as built makes five kinds of entry from a run record: a stopped run, a run that failed to start, an escalation, a stuck publication, and a merge whose run record and the target branch disagree. From slice 2:

- Every entry whose run has a run record is worked out from that record, whatever its kind. A failed start and an escalation are worked out from the stop slice 1 writes on their record. A stuck publication and a merge disagreement are worked out from what the run record says about the publication or the merge, as the code that builds those entries does today.
- None of these kinds writes a new line to `docket.jsonl`.
- An entry with no run record at all is still read from its log line. None is expected after slice 2, because every run that slice 1 sees has a run record; a slice that finds a new entry written without one stops and asks.

**Where entries are built.** One function lists the entries with their decisions, and it builds each entry itself from the run records; no caller builds one. As built, the list is read through `DocketStore.List` in `internal/runstate`, which is opened in five places, while the code that makes an entry from a run record is in `internal/orchestrator`. Slice 2 moves that code next to the listing function, so the five callers keep calling one function and change nothing of their own. Where the code needs something only `internal/orchestrator` holds, the slice either passes it in as plain data the listing function reads, or moves the listing function and the code that builds entries together into a package that the five callers and `internal/orchestrator` can all import. Which of the two is the developer's choice inside the slice, as long as there is one function and no caller builds an entry.

Nothing about a reading of the list is written on the run record. Writing it would move the record's revision, and the run's own next save would be refused as out of date. `docket-window.json` stays: it records where a reading stopped, not any entry. From slice 2 on, the position it holds is the entry's identity: for a stop, its run, attempt and stop time.

**When one stop carries more than one decision or wait.** The latest one recorded is the one the entry shows and the one the harness acts on. A later wait on the same stop replaces an earlier wait, and the earlier wait's follow-up is closed with that as its reason, as step 2 already says for a decision carried out. As built, recording a second wait while an earlier one still holds records nothing unless the earlier one's rule allows it, so the second never replaces the first. That fault is traced to the fix for a provider endpoint whose capacity is spent (yoyodyne-ifd.435.10, report e8d01592), and slice 2's test that a later decision stands depends on it.

This rests on a run record being kept while a stop on it is undecided. The slice 2 developer reports that run records are never deleted, and only other files of a run are cleaned up. Slice 2 carries a test that an entry whose run's other files were cleaned up is still listed.

**Slice 2 comes before slice 3.** Slice 2 needs nothing from slice 3: the decisions it shows are read from where they are kept today. Slice 3 needs slice 2, because a decision is bound to the stop it answers as the list names it, and until slice 2 the list names stops by the log's key, which all the stops of one run share. So stopped-run recovery slice 2 (yoyodyne-ifd.428.99.3) waits on neither of the pair, and slice 3 (yoyodyne-ifd.428.99.4) waits on slice 2. This is the order the Slices section already gives.

Why retired and not kept as a copy: a copy rebuilt from run records is a second record of the same stops, and the chains of fixes this design was written to end came from exactly that, a list and a run record that disagreed (rule 1). A copy is either never read, and then worth nothing, or read in place of the run records, and then its age is what a reader sees.

Alternatives rejected:

- **Keeping the logs as a copy rebuilt from run records,** for the reason above.
- **Retiring both logs in one slice.** It would change where every entry is read and every decision is written in one change too large to review, and leave no slice that can land on its own.
- **Moving the existing lines into run records.** A run record may already be settled, and the lines are history nobody decides on again; reading them where they are costs nothing.
- **Keeping failed starts, escalations, stuck publications and merge disagreements in the logs** although their runs have run records. That keeps two records of one entry, which rule 1 forbids; the November 18 text allowed it only because it wrongly assumed those runs had no stop recorded.
- **Giving each of the five callers its own source of stops.** Five ways in is how two of them would come to disagree about what the list holds.

Must never: write a new line to `docket.jsonl` for any entry whose run has a run record once slice 2 has landed; write a new decision or wait about a stop of a run to `docket-closed.jsonl` once slice 3 has landed; build an entry anywhere but in the one listing function; show one entry twice because it is in a log and on a run record; show an earlier decision on a stop in place of a later one; write anything about a reading of the list on a run record; delete or rewrite either log.

## Step 2: the development manager's list

Reads: every run record with a stop that has not been closed in one of the ways below, and the follow-up named by any wait recorded on those stops.

Writes: nothing. The list is worked out each time it is read.

Each entry is one stop, named by product, run, attempt number and stop time. It shows the item by its title and identifier, the cause in plain words, what failed, how long it has waited in the operator's local time, whether the change is kept, the budget left, and any decision already recorded with its state. Where a wait is recorded on the stop, it also shows the wait's follow-up: its check, its deadlines, its age, and whether it keeps the stop listed.

An entry leaves the list when, and only when, one of three things is recorded for that same stop:

- a decision for it has been carried out and checked (step 4);
- the harness has itself taken the run on, by continuing it (step 5) or by confirming its merge on the target branch (step 8), and recorded that on the stop;
- a wait the development manager decided for it (step 3) that takes the stop off the list, while that wait's follow-up is open and its first deadline has not passed.

A stop kept off the list by a wait comes back when the wait's follow-up passes its check, so that she can decide what the release now allows, or when its first deadline passes, shown ahead of her other entries of the same priority, as [follow-ups](follow-ups.md) says. A wait whose follow-up has been closed or withdrawn keeps nothing off the list.

A wait that keeps the stop listed takes nothing off the list, whoever recorded it. That is every wait the harness records on its own while the development manager is unavailable ([forward progress](forward-progress.md), act 5), every wait she decides with that choice, and the wait an unknown result puts on a run (step 4). Its follow-up names its owner and gives the entry its deadlines, so the stop stays in front of the development manager with its age. Only a decision of hers carried out, or the harness taking the run on, takes such a stop off the list.

A wait recorded against an earlier stop of the same run takes no later stop off the list. A decision carried out, or the harness taking the run on, takes the place of any wait recorded before it: the wait's follow-up is closed with that as its reason, and the wait does not bring the stop back when its check passes or its deadline arrives (yoyodyne-ifd.428.71). A wait is a pause on the development manager's attention, never a decision that outranks what has already happened to the run.

Must never: show a decision that was carried out as still waiting; drop an entry because its run could not be read (the entry stays, marked unreadable); fold two stops of one run into one entry; bring back a stop that a carried out decision or the harness taking the run on has already closed; keep a stop off the list on a wait with no open follow-up, or on a wait that keeps the stop listed.

## Step 3: the decision

Reads: the entry, the run as `run.inspect` reports it, the item's recovery budget, what failed on this stop and on the item's earlier stops, and a fresh health observation.

Writes: one decision on the run record, bound to the entry's stop and to the run's saved status and step as the development manager saw them, with her reason. The decisions are a closed list:

- **Continue** the same run from the step it stopped at, spending nothing.
- **Repair:** the same run goes back to its developer with a grant of a stated number of repair attempts.
- **Rerun:** a fresh run of the item from the current target branch.
- **Finish the merge:** complete the steps after a recorded or possible integration.
- **Wait,** naming the release condition as a check from the closed list in [follow-ups](follow-ups.md), and whether the wait takes the stop off the list or keeps it listed. The decision writes the wait's follow-up in the same act, with the development manager as the one who waits and the owner the registry resolves for that check, and is refused without it, or without the choice of taking the stop off the list or keeping it listed, naming the missing field.
- **Give the item back:** the run is retired with its change kept, the item's claim and developer slot are released, and the item returns to the queue with the stop named in a note.
- **Ask the Lead Product Manager,** when the decision needs a priority or a scope she owns.

A wait that keeps the stop listed is what the development manager records where something is unresolved and nobody can act yet: it names its owner, its next step, its check, most often that the stop has left the list, and its deadlines. It replaces the unresolved hold, which earlier copies of this design listed as a decision of its own; under [fewer lifecycle states](fewer-lifecycle-states.md) the two were one meaning kept in two records.

A grant is taken from the item's recovery budget when the decision is recorded. A decision that asks for more than the budget holds is refused at once, naming what is left. The development manager is the only role that decides, as fresh-factory-health-and-preserved-run-recovery already says, with the one exception for raises past her own five below. The harness's own acts while she is unavailable are not decisions: they are the bounded acts [forward progress](forward-progress.md) lists, and none of them is a repair, a rerun or giving an item back.

### The same act on the same failure

A decision to continue, repair or rerun is refused where that same act has already been carried out twice on the same failure of the same item, as step 1 defines the same failure. The acts are counted whether the development manager decided them or the harness took them on its own. The refusal names the two earlier stops and the acts taken on them. She then takes a different decision: another kind of act, giving the item back, a wait that keeps the stop listed, or asking the Lead Product Manager. A rerun that stops with the same failure as the run it replaced shows the failure is not about that run, so this rule refuses a second such rerun. The limits on repair attempts and on raising them stand as below; this rule only bounds how often one act is taken on one failure inside them.

### Raising an item's limit on attempts

Ruled on October 22 for the item asking who may let a work item go past its limit on attempts once the development manager's five raises are used (yoyodyne-ifd.432.25.12). The development manager may raise an item's limit on attempts herself five times for one item, as `yoyo triage override` does today. This design did not state that before, and this ruling does not change the size of one raise. Each raise is a decision recorded on the run record like those above, with her reason. The rest of this subsection says what happens after her five.

- **Past her five, she asks the Lead Product Manager.** Whether one item is worth more spending is a judgment of its value against the other work waiting, and that judgment is the Lead Product Manager's; the escalation ladder in [who owns what](ownership-and-the-operator.md#the-escalation-ladder) already sends an item's intent to her. The ask names the item, the attempts spent, what the item has cost so far as the provider reports it, and why another raise would succeed where the earlier ones did not.
- **The Lead Product Manager may grant up to five more raises for that item,** one at a time, each the same size as one of the development manager's, each recorded on the run record with her reason and the item's cost so far. She may refuse instead, and the development manager then takes one of the other decisions above, most often giving the item back.
- **After ten raises in all, no role raises the limit again.** The item is not working as written. The development manager rewrites or splits it into new items, or the Lead Product Manager closes it, and the stopped run is retired with its change kept. Ten is the bound because every raise is paid for on the operator's behalf, and an item that has failed through ten raises is more likely wrong than unlucky.
- **The operator is told afterwards, never asked.** Every raise the Lead Product Manager grants, and every item that reaches ten raises, appears in the regular summary he reads, with the item's cost. He may still raise or lower an item's limit himself with `yoyo triage override`; that is an override, never part of the ordinary loop.

Built under the item letting the Lead Product Manager grant these raises (yoyodyne-ifd.432.25.13). She records a raise past the development manager's five from her own conversation, as her decision with her reason and the item. The harness carries it out without the operator typing anything and tells him afterwards, and it refuses a raise that would take an item past ten, saying that ten is the limit no role may pass. A raise past the development manager's five is therefore no longer one of the cases needing the operator's hand in [who owns what](ownership-and-the-operator.md#a-roles-decision-that-needs-the-operators-hand), and the waiting entry for it names the Lead Product Manager as the one deciding.

Alternatives rejected:

- **Leaving raises past five to the operator as a safeguard on spending.** A limit on one item's spending is not a reason on the operator's closed list: it is a judgment about the item's worth, which the goals delegate to the roles, and the operator already sees what each item costs. Making it his would route a routine decision to him.
- **Letting the development manager raise without a bound.** She wrote the item and decides its runs, so a second role judges whether it is worth more; and with no bound an item that cannot succeed keeps spending.
- **Letting the Lead Product Manager raise without a bound.** For the same reason: something has to say that the item itself is wrong.

Must never: decide on an entry whose stop a later stop has replaced (refused as state moved); widen a budget except by a raise of the limit on attempts within the bounds above; grant a raise past ten for one item; take the same act a third time on the same failure of one item; record a wait without its follow-up, or without saying whether it keeps the stop listed; be taken by a program manager, by the architect, or by a person on a role's behalf.

## Step 4: carrying out the decision

Reads: the decision, the run under its lease, and the current dependencies, holds and required checks that apply.

Writes: the act, recorded before it is taken and its result after, then a check of the outcome with `run.verify`. The decision is carried out when the check reports met. Until then the entry stays listed with the decision shown as being carried out.

Every recorded decision ends in exactly one of three ways: carried out and checked; refused, with the reason written on the entry, which stays listed for a new decision; or unknown, with a wait on the run that keeps the stop listed, naming the development manager, whose check is that the run has been reloaded and what it holds established. While that wait is open, no act is taken on that run, as fresh-factory-health-and-preserved-run-recovery requires. A decision skipped without one of these is a defect, and the next health observation reports it (report f7f26899).

Which comes first, carrying out a decision or pulling new work, is pull order, which is the Lead Product Manager's to set; this design does not set it.

Must never: carry out a decision twice; carry out an act that needs no worker while a worker of the run is live or uncertain; spend more of the budget than the decision granted; take any act on a run while the wait an unknown result put on it is open.

## Step 5: continuing the same run

Reads: the run's saved step, its candidate commit, the results of checks already finished on that commit, and the bounds on reruns of a check stopped by its time limit.

Writes: the run goes on in the same branch, worktree, provider session and counters, from the step it stopped at. Development resumes development. At checks, a check that passed on the same candidate commit keeps its result. A check that had not finished is run again from the start, and a check stopped by its time limit counts against the two reruns within three times its limit, which no restart resets. An interrupted review starts again from the checks, as the delivery policy already says. When the harness continues a run by itself, with no decision asked, it records on the stop that it has taken the run on, which closes the stop on the list (step 2).

While the development manager is unavailable, as [forward progress](forward-progress.md) works that out, the harness may also continue a run whose stop is outside the work once its cause has demonstrably cleared, for the causes and within the bounds that design lists: at most one act of its own on any stop, no second automatic continue after the same failure, at most `execution.harness_recovery_per_hour` continues an hour across the product, and none on a failure shown as the same across items. Each such continue is recorded with the harness as the one who acted and the time she became unavailable, checked with `run.verify`, counted by the rule on the same act in step 3, and shown to her at the start of her next completed pass.

Must never: give credit to a check or a verdict that did not finish; move a run waiting on a dependency on to checking; start a new branch; reset a counter; continue on its own a stop about the work, a check stopped by its time limit whose reruns are spent, a failure that also fails on the base commit, or a merge the forge refused.

## Step 6: a repair

Reads: the stop's evidence and the grant.

Writes: the same run goes back into its repair loop with exactly the granted attempts. The developer is given the failing check and the reviewer's findings together when both exist. A repair decided for a conflict on replay is limited to that conflict.

Must never: be used for a cause outside the work when nothing in the change needs mending (continuing is the decision then); spend attempts past the grant; reset the item's earlier counts; be taken by the harness on its own.

## Step 7: a rerun

Reads: the item, the stopped run's record and branch, and whether the stopped run's commit is on the target branch.

Writes: a fresh run of the item from the current target branch, on a new branch. The stopped run is retired, and its branch is kept until the rerun lands or is itself retired.

- A rerun is spent only when the fresh run holds the item. If carrying out loses the claim before then, the rerun is given back on the record (yoyodyne-ifd.428.53). A rerun that never ran is never counted as carried out (report 0ba929cf).
- A rerun already spent is given back only by a decision recorded on the triage surface, never by editing the store by hand (yoyodyne-ifd.428.41).
- For a run recorded as merged, the harness reads whether its commit is on the target branch. If it is, the rerun is refused as finished, and the decision to take is finishing the merge. If it is not, the disagreement is written on the run and the rerun goes ahead (report 0ba929cf).
- For a run that failed while merging, the rerun goes ahead once the harness has read the target branch and found the commit absent. If it finds the commit there, the rule for a run recorded as merged applies.

Must never: run beside a live worker of the same item; take the item from a run that still holds it; land the stopped run's branch as well; be taken by the harness on its own.

## Step 8: finishing a merge

Reads: the target branch, the pull request's state on the forge, and the run's recorded integration steps.

Writes: whatever steps remain, under the target branch's promotion lease and within the fifteen minutes recoverable-and-terminal-failures allows for waits taken while holding it: confirming the merge by finding the commit on the target branch, deleting the branch, closing the item, and bringing the local copy of the target branch up to date. A merge the forge refused for a reason not about the change keeps its record of how it is to be merged, so trying it again needs no fresh run (yoyodyne-doa). When the merge is confirmed, the harness records on the stop that it has taken the run on, whether the merge was finished by a decision or by the harness alone, which closes the stop on the list (step 2) and takes the place of any wait recorded on it before. Where the harness finishes a merge on its own while the development manager is unavailable and finds the commit is not on the target branch, it takes no further step and records a wait for her that keeps the stop listed, as [forward progress](forward-progress.md) says.

Must never: start development afresh; ask the forge to merge a commit it has already merged; hold the lease past its bound; force a branch.

## Open items in this area

None is closed outright by this design. Each is narrowed into a slice below instead, so the work already admitted is kept.

Narrowed into the slices:

- a wait recorded on a stopped run's entry (yoyodyne-ifd.428.71);
- a run that stops again after a decided repair (yoyodyne-ifd.428.74);
- a spent rerun given back by decision (yoyodyne-ifd.428.41);
- a rerun that loses its claim (yoyodyne-ifd.428.53);
- a repair grant and attempt counted in one unit (yoyodyne-ifd.428.86);
- a check stopped by its own time limit (yoyodyne-ifd.428.37);
- a change that keeps losing the race to merge (yoyodyne-ifd.428.97);
- an approved change whose first merge is refused (yoyodyne-doa);
- one function deciding whether a paused run can resume (yoyodyne-0rm);
- the reviewer's findings kept after a failing check (yoyodyne-ifd.429.68);
- a change whose configured checks all could not run (yoyodyne-44j).

Left standing, outside this design:

- lifecycle recovery (yoyodyne-06m), shared health delivery (yoyodyne-e7c) and manager coverage validation (yoyodyne-5eu), which build the capabilities this design uses;
- the reviewer sending incomplete work back with four repair rounds before a replan (yoyodyne-o1b), which changes how large the budget is but not how it is counted;
- a parked item never being dispatched (yoyodyne-ifd.428.36);
- the follow-up store and its checks, built under [follow-ups](follow-ups.md), the harness's own acts while the development manager is unavailable, built under [forward progress](forward-progress.md), and the unresolved hold folded into the wait, built as piece 4 of [fewer lifecycle states](fewer-lifecycle-states.md).

The reports held behind this design are answered by it: f7f26899, 0ba929cf and 672b2b49, and those behind yoyodyne-ifd.428.78 and yoyodyne-ifd.429.65 as the Lead Product Manager recorded them. Report ba29f069, from the developer on finishing a merge (yoyodyne-ifd.428.99.10), is answered by step 2 as revised on October 17: the harness taking the run on closes the stop and takes the place of an earlier wait. Report 0b4eddea, from the reviewer of the October 19 revision of recoverable-and-terminal-failures, is answered by step 1 as revised on October 19: failing tests that also fail on the base commit are a cause outside the work, kept out of the hold on new work's count. Report 40dbc3db, from the reviewer of the fix counting unrecognised stop causes toward the hold (yoyodyne-ifd.428.99.12), is answered by step 1 as revised the same evening: the provider's usage limit, a provider session ending after its retries, an unusable provider account, and a stop by the operator or the development manager are named as outside the work; a dead process, a cancellation with no recorded origin, and a failure to publish other than the two named count toward the hold.

## Slices

Each slice is built and checked on its own. Each carries a test that walks its step from the stop to the checked outcome in a test home. Turning the slices into work items is the development manager's.

1. **Deciding the stop's cause and keeping its evidence.** Tests: a time limit stop after both reruns is listed with no attempt charged; a reviewer session out of budget is listed as outside the work; a failing check after review keeps the reviewer's findings; a spent race to merge is listed with the change kept; failing tests the change did not touch that fail again and also fail on the base commit are listed as outside the work, with no attempt charged, the change kept, and the stop left out of the hold on new work's count; a usage limit stop, an unusable provider account and a stop by the development manager are left out of the hold's count; a dead process, a cancellation naming no origin, and a publishing failure that is neither the forge's retries running out nor a merge refused for a reason not about the change each count toward it; three runs found dead together when the watch session starts count as one stop; every stop records what failed, and two stops whose four parts match but whose error messages differ are recognised as the same failure.
2. **The list worked out from run records, one entry for each stop.** Tests: a second stop of one run is a second entry; a wait on the first stop leaves the second listed; a decision carried out is never shown as waiting; an unreadable run stays listed as unreadable; a wait recorded on a stop and then the harness confirming that run's merge leaves the stop off the list, and it stays off after the wait's check passes or its deadline arrives; the same for the harness continuing the run by itself; a wait whose follow-up is open and that takes the stop off the list keeps it off, and the stop comes back when the follow-up's check passes and again when its first deadline passes; a wait whose follow-up was closed keeps nothing off; a wait that keeps the stop listed leaves it listed with the follow-up's deadlines, whether the harness recorded it on its own, the development manager decided it, or an unknown result put it on the run.
3. **The closed list of decisions, their binding, and the one unit of budget.** Tests: a grant above the budget is refused; a decision on a replaced stop is refused as state moved; grant and spend match in attempts; a wait decision with no follow-up, or without saying whether it keeps the stop listed, is refused naming the missing field; the closed list has no entry for an unresolved hold; a third continue, repair or rerun on the same failure of one item is refused naming the two earlier stops, counting an act the harness took on its own.
4. **Carrying out, with every decision ending in one of three ways.** Tests: a skipped decision is reported by the next health observation; a repeat of the same request does not act twice; an unknown result puts a wait on the run that keeps the stop listed, and no act is taken on that run while it is open.
5. **One function deciding whether a run can resume, used by every path.** Tests: the watch session after a redeploy, `yoyo run`, and carrying out a continue decision reach the same step for the same saved state; a check passed on the same commit keeps its result, and one that had not finished runs again.
6. **Reruns.** Tests: each case named in step 7, including spent only on holding the item, given back on losing the claim, given back by decision, and the merged and failed while merging cases.
7. **Finishing a merge.** Tests: a refused merge whose record is kept is tried again with no fresh run; a merge already made is found and not asked again; a wait past fifteen minutes releases the lease with its state recorded.

Slices 1 and 2 come first. Slices 3 and 4 depend on them and on the capabilities lifecycle recovery builds. Slices 5 to 7 depend on 4. The follow-up parts of slices 2 and 3 depend on piece 1 of [follow-ups](follow-ups.md); the harness's own continue in step 5 is built as piece 7 of [forward progress](forward-progress.md), on slices 1 and 3. The unresolved hold becoming a wait that keeps the stop listed is built as piece 4 of [fewer lifecycle states](fewer-lifecycle-states.md), on slice 3 and piece 1 of follow-ups; until that piece lands the build keeps its unresolved hold, and it is read as a wait that keeps the stop listed.

## Designs and invariants this amends

- **fresh-factory-health-and-preserved-run-recovery:** the closed list of `run.recover` actions becomes the closed list of decisions in step 3, adding repair, rerun, giving the item back and asking the Lead Product Manager, with no entry for an unresolved hold. The development manager's decisions and `run.recover` are then one path with one carrier. The revision of it written on October 24 makes that change, and folds the hold on an unknown result into the wait that keeps the stop listed.
- **recoverable-and-terminal-failures:** unchanged; this design applies it, including its October 19 rule on failures confined to tests a change did not touch and its rule that only step 1's list and cancellations by a person or a recorded decision are kept out of the hold's count.
- **management-and-supervision:** unchanged.
- **[follow-ups](follow-ups.md):** unchanged by this design; it applies follow-ups to the wait decision, as rule 1's exception and steps 2 and 3 say. Its own revision for [fewer lifecycle states](fewer-lifecycle-states.md) adds whether a follow-up keeps a stop listed.
- **[forward progress](forward-progress.md):** unchanged; this design applies its record of what failed, its limit on repeating one act on one failure, and its bounded acts of the harness's own, in steps 1, 3, 5 and 8. Where it still names an unresolved hold, among the decisions the development manager may turn to and as the result of an unknown recovery act, that is read as the wait that keeps the stop listed.
- **[fewer lifecycle states](fewer-lifecycle-states.md):** unchanged; this design applies its point 2 in steps 2, 3 and 4.
- **The recovery policy reconciliation (yoyodyne-ifd.429.42)** is folded in: its bounded reruns of a check are those of recoverable-and-terminal-failures, applied in steps 1 and 5.
- **Invariants:** none added. One promotion per target branch binds step 8. Integration needs evidence bound to the reviewed revision binds the kept check results in step 5. The rules above are enforced in code by the slices' tests rather than held over the whole repository, because nothing outside recovery can break them. The invariant fewer lifecycle states names, that nothing waits outside the follow-up store, is recorded there once the architect can submit invariant changes (yoyodyne-0bj).

## What a reviewer can check

- No step keeps state outside the run record and the item's recovery budget, except a wait's follow-up in the follow-up store, named on the stop.
- Every path that resumes a run calls the one function.
- No cause outside the work charges a repair attempt or a review round.
- Every cause recoverable-and-terminal-failures places outside the work appears in step 1's list.
- The code that sorts a stop's cause for the hold on new work keeps out exactly the causes step 1 lists outside the work and cancellations whose recorded origin is a person, a recorded decision or the product's restart, and counts every other cause, including a dead process.
- Every stop records what failed, and the same failure is recognised by its four parts alone.
- Every decision ends carried out and checked, refused with a reason, or unknown with a wait on the run that keeps the stop listed.
- The closed list of decisions has no entry for an unresolved hold.
- No wait brings back a stop that a carried out decision or the harness taking the run on has closed.
- A wait keeps a stop off the list only while its follow-up is open and before its first deadline, and a wait that keeps the stop listed, whoever recorded it, never does.
- No continue, repair or rerun is taken a third time on the same failure of one item.
- A rerun is counted only when the fresh run holds the item.
- No merge is asked for twice, and no lease is held past fifteen minutes.

## Alternatives rejected

- **Fixing each step as its bug arrived** was rejected because that is what made the chains of fixes the operator asked this design to end.
- **A recovery store of its own beside the run records** was rejected because a second account would disagree with the first, which fresh-factory-health-and-preserved-run-recovery already rejects.
- **Keeping the development manager's decisions and `run.recover` actions apart** was rejected because two carriers for one act would let one skip what the other checks.
- **Letting a wait outrank the harness's own finished act** was rejected because the wait was recorded about a run that has since moved on, and bringing it back asks the development manager to decide something already done.
- **Publishing the October 9 copy** was rejected because review refused it, and landing it would publish a contradiction.
- **Counting failures that also fail on the base commit toward the hold on new work** was rejected because nothing about the change was judged: the target branch itself is failing, which the harness's warning report and the dashboard's section for broken or degraded things already show, and holding unrelated new work for it would stop changes that caused nothing.
- **Keeping a dead process out of the hold's count** was rejected because the run record cannot tell the harness's own process failing from the machine shutting down, and a harness process that dies again and again would then never be stopped. Counting the runs found dead together at one start as one stop keeps a single machine restart from holding new work on its own.
- **Counting an unusable provider account toward the hold** was rejected because the harness's pause on new work for provider capacity already holds work for that account, and two holds for one cause would make the development manager clear the same thing twice.
- **Keeping a wait's release condition on the run record alone** was rejected because nothing then runs its check or brings it back when it is late, which is how waits were lost in the week before October 24; the follow-up store does both for every kind of wait, and the run record naming the follow-up keeps one account.
- **Letting a wait the harness records on its own take the stop off the list** was rejected because that wait's check is that the stop has left the list, so it would pass at once and the stop would be lost; keeping the stop listed puts it in front of the development manager when she is back, which is what the wait is for.
- **Keeping the unresolved hold as a decision of its own** was rejected because it names an owner, a next step and a time to look again, which a wait's follow-up already holds; two records for one meaning is the duplication [fewer lifecycle states](fewer-lifecycle-states.md) removes, and one more way of waiting is what the next incident would otherwise have added.