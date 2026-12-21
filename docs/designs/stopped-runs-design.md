---
id: stopped-runs-design
kind: design
title: 'Stopped runs: why a run stops, what is waited out, the development manager''s decisions, and how the harness carries them out'
supports:
    - v1-goals
covers:
    - internal/runrecover
    - internal/recovery
    - internal/triage
    - internal/runstate/stopclass.go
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
    - internal/orchestrator/forgewait.go
checked_at: 752d98b2d11cb3f69414a36bb4e9699c1a8f72c6
built: partly built
parent: stopped-runs
status: active
revision: 11
changed:
    action: amended
    by: architect
    at: 2026-12-21T23:22:26.067346Z
    reason: 'Applies approved amendment 3609e3a7 from the item refusing a third same act on one failure (yoyodyne-ifd.428.99.5.2): piece 2 is built, with how acts are counted until slice 3 binds decisions to stops, and the harness''s own continues that are not yet refused are placed in piece 5. Also marks piece 1 built, as the design''s built list already says.'
approved:
    policy: approvals.designs
    revision: 11
    by: harness
    at: 2026-12-21T23:22:26.067346Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6555, for document-6555.1 under the automatic approval policy
---
# Stopped runs

Part of: overview > stopped-runs

A developer run can stop before its change lands. This design states every decision that still applies to such a run: which failures the harness waits out instead of stopping, how the cause of a stop is decided, how the stop reaches the development manager, what she may decide, and how the harness carries her decision out. For how the code does each of these today, read [the stopped runs part](../parts/stopped-runs.md).

It serves the autonomy goal: a stopped run should reach a decision and an effect without a person carrying it, and without a fix to one step undoing another. It serves the operator's standing rules that the harness never fails outright on anything that can recover, and that a run is never killed for a flaky network or a sleeping laptop.

## Where this came from, and what stays elsewhere

This design merges the stopped run recovery design of October 2026, the recoverable and terminal failures design of September 2026, and the recovery half of [fresh factory health and preserved-run recovery](fresh-factory-health-and-preserved-run-recovery.md), under merging the designs into one per subject (yoyodyne-lssw.3). Every rule they held that still applies is stated here. The older designs are retired into the history folder once every link to them points here, and each names this one.

The documents pass listed five designs for this merge and left the list for the architect to confirm. Two of them are not merged, because they are about another subject and are built:

- [Stopping every process a run started](stopping-what-a-run-started.md) is about a run's leftover processes, not about a stop's decision. It stays under the developer runs part.
- [Clearing leftovers of finished work](clearing-leftovers-of-finished-work.md) is mostly about the dashboard's stalled list and maintenance tasks. It stays under the status and factory health part. Its one decision on the development manager's list, retiring a kept change on a closed item, is listed in step 3 here.

The health half of fresh factory health and preserved-run recovery stays in that design: the health observation, run inspection, how a worker is identified, accountable pass completion, and the prompt rules. That design is revised to point here for everything about the recovery tool.

Three designs this one applies are unchanged: [follow-ups](follow-ups.md), which keeps every wait; [forward progress](forward-progress.md), which says what the harness may do on its own while the development manager is unavailable; and [fewer lifecycle states](fewer-lifecycle-states.md), under which the unresolved hold becomes a wait that keeps the stop listed.

## What is built and what is not

Read in the code at main 8c91dce61341, with the four parts of what failed added from the item that records them (yoyodyne-ifd.428.99.5.1).

Built:

- The stop on the run record with its cause from a closed list, and the three classes of cause, in `internal/runstate/stopcause.go` and `internal/runstate/stopclass.go`.
- What failed, as four parts, on every stop the run store writes, in `internal/runstate/runstop.go`, and one function, `runstate.SameFailure`, that compares two stops on those four parts and nothing else. A stop written before the parts were recorded still loads and is the same failure as no other stop.
- The hold on new work counts the harness's own failures, a dead process, a cancellation naming no origin, a publishing failure other than the forge's retries running out, and a cause it does not recognise. It leaves out every other cause outside the work.
- A tracker write whose retries ran out, and catching up with the target branch whose retries ran out for a reason other than a conflict, are outside the work: they charge no repair attempt and the hold does not count them (yoyodyne-ifd.428.99.35). Piece 1 of the build pieces below is therefore built.
- A stop whose reason the harness does not recognise charges no repair attempt (yoyodyne-ifd.428.99.28).
- An approved change that conflicts with the target branch when it lands gets up to three attempts to bring it level, apart from its repair attempts (yoyodyne-ifd.429.298).
- The waits out of dropped connections, with their closed list of phrases and the recovery series, in `internal/recovery`. A forge outage gives the promotion lease back before it waits.
- The two reruns of a check stopped by its time limit, and the single rerun of a failure confined to untouched tests on the same candidate commit.
- Raising an item's limit on attempts: five by the development manager, five more by the Lead Product Manager, none past ten.
- The recovery tool, `run.recover`, for continue, finish the merge, wait on the item's dependencies, a hold, and release.
- The harness carrying out a recorded repair or rerun itself.

Not built:

- Nothing yet refuses a third use of the same act on the same failure; `runstate.SameFailure` is what that refusal will use.
- The development manager's list is still kept in its two logs; it is not yet worked out from run records (slices 2 and 3 below).
- Repair, rerun, giving the item back and asking the Lead Product Manager through `run.recover` are refused as not yet built; repair and rerun are carried out from a decision on the list instead.
- The unresolved hold is still a recovery action; it is read as a wait that keeps the stop listed.
- The harness continuing a run on its own while the development manager is unavailable, within the bounds of forward progress.
- The provider boundary's window of thirty minutes: the shared window of two hours still applies.
- The limit of fifteen minutes on waits taken while holding the promotion lease. The fifteen minutes in `internal/runstate/promotion.go` limits only the wait to get the lease.
- Running failing tests on the base commit after a second failure. The stop cause for tests that also fail on the base exists, but nothing sets it.
- The count across runs of tests that failed and then passed, and its dashboard entry.

## 1. Rules across every step

1. **One record.** Every step reads and writes the run record and the item's recovery budget, under the run lease. No step keeps a list, a counter or a decision of its own elsewhere. The one exception is a wait's follow-up, kept in the follow-up store, and named on the stop by its identifier.
2. **One way of deciding whether a run can resume.** One function over the run's saved state decides whether it can go on and from which step (yoyodyne-0rm). The watch session after a redeploy, `yoyo run` on an item, and carrying out a decision all call it.
3. **One unit of budget.** A repair grant and a repair attempt are counted in one unit, one attempt (yoyodyne-ifd.428.86). A rerun is counted apart, one for each stop.
4. **A cause is decided once,** when the run stops, and never changed later. A later stop of the same run is a new stop (yoyodyne-ifd.428.74).
5. **Nothing was judged when the cause is outside the work.** Such a stop charges no repair attempt and no review round, and the change is kept.
6. **Every act is recorded before it is taken and read back after,** as section 7 says, including an act the harness takes on its own.

## 2. What is waited out, and what is an answer

Every failure where the harness meets somebody else's system is one of three things, decided by one question: would the identical request, made again later, get a different answer for no reason of ours?

- **Recoverable:** yes. A connection reset, a transport drop, a store too busy to answer, an error on the server's side that is not an answer about the request. It is waited out on the recovery series and asked again inside the boundary's window, with every wait recorded before it is taken.
- **An answer:** no. A verdict, a failing check, a refused protected path, a conflict, an authentication refusal, a protection rule unmet, any 4xx, a merge method forbidden. It goes at once to the party whose answer it is and is never retried.
- **Ambiguous:** the request may have taken effect and nothing said so, such as a push or a merge that timed out after it was sent. It is never retried blind: the harness reads the state it would have changed and adopts what it finds, or retries a request that is safe to repeat by construction. Every request that changes a remote is a compare and swap or is pinned to a commit.

A failure whose class the harness does not recognise is an answer and is reported, never retried. The recoverable set is small and listed for each boundary; widening it is a change to this design.

The pauses run 1, 1, 2, 3, 5, 8 seconds and so on, never more than thirty minutes. None of this is configurable: it measures how long a connection takes to come back, which is the same for every project. A refused credential is never waited out, whatever the connection said after it.

### The boundaries

- **The AI provider.** Recoverable: a connection closed partway through a response, a transport error, an `api_error` with a 5xx status other than 529, and a stream that ended an invocation twice. Each is reissued in the same session under `execution.transient_relaunches_before_blocking`. Past that, only a plainly dropped connection goes on to the recovery series, inside a window of thirty minutes, because every reissue is a full paid invocation. A usage limit, an overload and an unauthenticated or unreachable provider keep their own waits. Answers: a 4xx other than the authentication refusal, a stream the harness cannot read, and a stop the harness made for a stall or a spent budget, which owes a continuation rather than a retry.
- **The forge and the remote:** the push, the pull request, the remote target read, the merge and its confirmation, the remote branch deleted, the catch up. Recoverable: transport failures, 5xx answers, and a rate limit naming when to ask again. Each keeps a window of two hours. When the harness finds the forge itself unreachable, it gives the promotion lease back before waiting, the run holds no developer slot while it waits, and the wait has no limit, because a network that is down is waited out and never ends a run. That is built in `internal/orchestrator/forgewait.go` and stands.
- **The tracker.** Recoverable: the tracker's command killed under load, a lock that timed out, a listing that did not return. Answers: a refusal by content. A run's read between two steps parks the run when its window is spent, rather than ending it; a dispatch's read before any run exists refuses the dispatch. A conversation's calls share one window for each operator message.
- **Local Git.** A command the harness's own budget ended was refused from outside the work and is not retried in place: a replay it killed is recorded as an integration stop the resume picks up, and a checkout it killed is refused with nothing charged. A conflict is an answer, with both sides kept.
- **The checks and the review.** A failing check and a repair verdict are answers to the developer and are never retried, except for the rule in section 3. A check stopped by its own time limit or the stage's limit did not finish, so it is neither a pass nor a failure and earns no credit. It is run again from the start on the same candidate commit at most twice, and the first run and both reruns together take at most three times its limit. Each rerun is recorded before it starts, a restart never resets the count, scaling the limit for machine load adds no reruns, and a new candidate commit starts again. When either bound is spent, the change is kept, nothing is charged, and the run stops outside the work. A reviewer invocation the provider killed is the provider boundary.

### What a retry may never do

- **Promote twice.** Promotion is a compare and swap onto the exact commit the harness made, and a merge is pinned to that commit and confirmed by finding it on the target branch. A retry that finds the target moved is a lost race: it is replayed onto the target branch as it stands then, never forced, and a merge the forge already made is never asked again.
- **Spend twice.** Every wait is recorded before it is taken, every budget committed before it is spent, and a process that dies partway through a wait comes back to the window it had spent.
- **Hold a shared lease through an outage.** The check before the merge and the merge request stay together under the target branch's promotion lease. A promotion waits at most fifteen minutes for its turn at the lease. Waits taken while holding the lease are limited to fifteen minutes in total across every boundary of one promotion; past that the holder gives the lease back with the boundary's state recorded (a merge asked and unconfirmed, a confirmation not made, a branch not deleted, a catch up owed), and reconciliation asks each again under the lease. A forge outage gives the lease back before waiting, so it needs no limit.

### What a spent window produces

Never a silent failure. A window that runs out produces what the boundary would have produced on an answer, with the attempts and the time in front of it: an unfinished publication on the item, a blocker naming the provider's last message, a parked run naming the read it could not make, or a refused dispatch naming the store. The escalation names the failure, the boundary, the attempts and the window, so a person knows the network was retried and for how long. A run stopped this way is a stop outside the work.

## 3. A check that fails only in tests the change does not touch

Ruled on October 19, 2026 for running such a failure once more before a repair attempt is spent (yoyodyne-ifd.429.86). A test that fails only when the machine is busy is a fault in that test, fixed by its own work; this rule stops it spending a change's repair attempts meanwhile, without ever letting a real failure through.

**Which tests a change touches.** Each failing test must be named with its file, by the reading of the check's output that the project declares. Where any failing test cannot be named with its file, the failure is an ordinary failed check. A failing test is touched when its own file changed, or when any changed path is in its directory; a deleted file counts, and a renamed file counts under both paths. Where the project declares the analyser described in [narrowing a run's checks to what its change touches](checks-design.md#4-narrowing-a-runs-checks-to-what-its-change-touches) and it returns complete evidence, a test in a directory it lists as affected is touched too; the analyser only adds. A failure is confined to untouched tests only when every failing test is untouched and there are at most five.

**What the harness does.**

1. It runs only the failing tests again, once, on the same candidate commit, under the check's own limit, recorded before it starts.
2. If all pass, the check counts as passed. Both results are kept, and nothing is charged.
3. If any fails again, it runs those tests once on the base commit the candidate was built on. If they pass there, the failure is the change's and spends one repair attempt as an ordinary failed check. If they fail there too, the change is not integrated, is kept, spends nothing, and the run stops outside the work; the harness files a warning report naming each test and the base commit.
4. If the rerun or the base run is stopped by its time limit or cannot start, the first failure stands as an ordinary failed check.

Each check stage gets at most one such rerun for each candidate commit, at every stage that runs checks on this machine. The two reruns of a check stopped by its time limit are a separate allowance. Exactly one rerun, never more: a test that passes one time in three would land a real fault if run until it passed.

Nothing is hidden. The reviewer's evidence lists every test that failed and then passed, with the first output. The merge candidate is still checked in full before it lands, and CI still runs whole. The read model counts, for each test, how often it failed and then passed; a test seen three times in seven days is shown on the dashboard as broken, owned by the development manager. Where the full checks run on CI, a failure confined to untouched tests may be run again once through the forge adapter where it can ask for failed jobs to run again.

## 4. Step 1: the run stops

The stop is written on the run record where the run is stopped, and by nothing that reads the record later. It carries the attempt number, the stop time, the step, the candidate commit, whether the change is kept, the evidence (the failing check's output, the reviewer's findings, the provider's last message), what failed, and one of three causes.

- **About the work:** a failing check, a repair verdict, a conflict on replay the developer can resolve, a review refusal. While repair attempts remain, the run goes straight back to its developer and is not listed; when they are spent it is listed. An approved change that conflicts with the target branch when it lands gets up to three attempts of its own to bring it level, one for each conflict, none counted against the repair attempts. That rule is this design's; how each attempt runs, in a fresh session while entries changing the same files are held, is section 4 of [the merge queue design](merge-queue-design.md#4-an-approved-change-that-no-longer-merges). A fourth conflict stops the run as about the work, with the change kept. `execution.integration_retries_before_reconciliation` limits replays that stop on the change itself; a stop past it is about the work (ruled October 27, 2026).
- **Outside the work:** a check stopped by its time limit once its reruns are spent; a provider's usage limit; the provider ending a session, or a session silent too long, once its reissues and window are spent; an unusable provider account, such as a lapsed login; the operator or the development manager stopping the run; a redeploy the watch session could not pick up again; no configured check ran; the reviewer's session running out of budget before a verdict; an approved change that lost the race to merge five counted times, where a lost race whose replay onto the newer target branch applied cleanly and passed its checks is not counted (yoyodyne-ifd.429.96); a merge the forge refused for a reason not about the change (yoyodyne-doa); the forge's two hours of retries running out; a tracker write whose retries ran out; catching up with the target branch whose retries ran out for a reason other than a conflict (ruled November 21, 2026); failing tests the change did not touch that also fail on the base commit. Listed at once.
- **Uncertain:** the run may have merged and nothing said so. Listed at once, and only finishing the merge may act on it.

A redeploy the watch session picks up at its next start is not listed: the run goes on by step 5.

**What a stop charges, and what the hold on new work counts.** These are two questions. A stop charges a repair attempt only when it is about the work. The hold on new work leaves out exactly the causes listed outside the work above, and a cancellation whose recorded origin is a person, a recorded decision, or the product's move to a new build; it counts every other stop. So these count toward the hold while charging nothing, as ruled on October 19 and November 18, 2026:

- the process carrying the run died, with the runs found dead together at one start counted as one stop, so one machine restart counts once;
- a cancellation whose origin is not recorded;
- publishing to the forge failed for a reason other than its retries running out or a merge refused for a reason not about the change;
- the harness's own steps around the work failing, and any stop cause the harness does not recognise.

An unusable provider account is left out of the hold because the pause on new work for provider capacity already holds work for it (yoyodyne-ifd.435.10). A cause that is added outside the work is added to this list in the same decision, so what a stop charges and what the hold counts never disagree. A trial run the hold lets through that stops for a cause kept out of the count never makes the next trial due at once; it waits its ordinary spacing.

**What failed** is recorded on every stop as four parts: the cause, the step, the failing check (or the failing tests with their files, or the kind of provider error), and the item. Two stops are the same failure when all four match, and nothing else enters the comparison, so a failure that returns with different output is still recognised.

Must never: count a check stopped by its time limit as failing; charge a repair attempt or a review round for a cause outside the work, an unrecognised cause or the harness's own failure; decide whether a stop counts toward the hold from the three causes alone; end a run without a stop; drop the reviewer's findings when a later check fails (yoyodyne-ifd.429.68); write a stop without what failed; charge a reconciliation attempt against the repair attempts or start a fourth.

## 5. Step 2: the development manager's list

The list is worked out from run records each time it is read, and writes nothing. Each entry is one stop, named by product, run, attempt and stop time. It shows the item by title and identifier, the cause in plain words, what failed, how long it has waited in the operator's local time, whether the change is kept, the budget left, any decision with its state, and any wait's follow-up with its check, deadlines and age.

An entry leaves the list only when one of these is recorded for that same stop: a decision carried out and checked; the harness taking the run on, by continuing it or confirming its merge; or a wait the development manager decided that takes the stop off the list, while its follow-up is open and before its first deadline. Such a stop comes back when the follow-up's check passes or its first deadline passes. A wait that keeps the stop listed takes nothing off, whoever recorded it: every wait the harness records on its own, every wait she records with that choice, and the wait an unknown result puts on a run. A wait recorded against an earlier stop takes no later stop off. A decision carried out, or the harness taking the run on, replaces any earlier wait, whose follow-up is closed with that reason (yoyodyne-ifd.428.71).

**Retiring the two logs.** Today the list is kept in `docket.jsonl`, one line for each entry, and `docket-closed.jsonl`, one line for each decision or wait, joined by key; `docket-window.json` records where her last reading stopped. Ruled on November 18 and 19, 2026 (yoyodyne-ifd.428.99.26): the logs stop holding stops, rather than being kept as a copy rebuilt from run records.

1. Slice 2 works the list out from run records and writes no new line to the stop log for a stop. Every entry that is a stop of a run with a run record is worked out from that record, whatever its kind: a stopped run, a run that failed before it took its item, an escalation, a stuck publication, and a merge whose run record and the target branch disagree. One function lists the entries and builds each one; no caller builds one. Older lines are still read where no run record carries the entry, so nothing is lost or shown twice.
2. Slice 3 writes each decision and wait about a stop on the run record, bound to the stop it answers, and writes nothing new about a stop to the decision log.
3. Once no stop is read from either log, a small item stops reading their old stop lines. The files stay, because of the kinds below.

**Four kinds of entry stay in the logs** (the first three ruled December 19, 2026, for slice 2, yoyodyne-ifd.428.99.3, on the question run 23c14eae raised, read at main f34be478 in `internal/triage/triage.go` and `internal/orchestrator/productdecision.go`; the fourth ruled the same evening on amendment 11e7b036 from run 7eb6b4f0, read at main ba7032b8 in `internal/orchestrator/mergequeuestopped.go` and `internal/orchestrator/mergequeuerecovery.go`). None of them is a stop of a run with a run record, so the rules above do not reach them:

- **An item dispatch declined as not ready,** because a prerequisite it states is not met by the tree. No run was started, so there is no run record.
- **An attempt that never became a run:** the scheduler chose the item and the start failed before anything wrote a run record.
- **The Lead Product Manager's decision about a run still in progress,** that its item is superseded, narrowed or to be retired. The run has a record, but the entry is not a stop: it asks the development manager whether to stop the run. It keeps its log line, and where the run stands is read from the run record each time the list is read, as built. It is not written on the run record: the run's own worker saves that record, and another write would make the run's next save fail as out of date, which is the reason nothing about a reading of the list is written there either.
- **A merge queue run the development manager set aside.** Setting an entry aside writes only the merge queue's own record of the entry; the run's record is left as it stands, still saying the run succeeded with its change approved, and is often the very record that refused what handing the entry back would have written. The run did not stop, so its record carries no stop to work the entry out from. The entry keeps the line the queue's report of the set-aside writes to `docket.jsonl` today, keyed on the run as today, so a decision or wait already recorded on such an entry stays joined to it and nothing settled comes back. It is listed as its own entry, never folded into an earlier stop of the same run, and the code that writes its line moves with the rest of the code that builds entries. Her answer to readmit the entry, or any other decision on it, is recorded in `docket-closed.jsonl` as today.

Each of the four goes on being written to `docket.jsonl` as it happens, and its decision or wait to `docket-closed.jsonl`, joined by key as today, through the same one listing function. Slice 3 does not move them. The earlier text said no entry without a run record was expected after slice 2; that was wrong for the first two kinds, and the third and fourth were not counted.

A run that landed with environments still to be checked (`landedLeavingEnvironments` in `internal/orchestrator/triage.go`) is not a stop either: it landed, so its record carries no stop. Its entry keeps its line as today, and piece 6 (yoyodyne-ifd.428.99.3.6) does not stop writing it (ruled December 20, 2026, with the rules below).

Rejected: writing a run record for a start that never happened, because every count of runs and seats is built on run records and would count one that never ran; letting a second writer put the product decision on a run in progress, because only the run's worker writes its record until run records are written through narrow, version-checked updates (yoyodyne-ifd.428.126.1), and that ruling is not this item's; and a new file for these kinds, because it would be one more waiting record and gain nothing over the line they already have.

**Set-aside entries and their keys.** Rejected for the set-aside: working the entry out from the merge queue's record, because it would need a key that matches the decisions already recorded against today's lines, and a key that does not match brings a settled entry back to her as undecided, which is the failure this slice exists to end; handing the entry to the listing function as data from the merge queue, because that is a caller building an entry; and having slice 1 write a stop on the run record when an entry is set aside, because the record says the run succeeded with its change approved, a stop there would contradict that, the record is often the one refusing writes, and it is a change to slice 1 rather than this slice. The earlier ruling against writing on the run record was about a reading of the list; this rejection is a separate one, for these reasons.

Nothing about a reading of the list is written on the run record, because that would move the record's revision under the run's own next save. Where one stop carries several decisions or waits, the latest recorded is the one shown and acted on.

**How the list finds a stopped run** (ruled December 20, 2026, for piece 7, yoyodyne-ifd.428.99.3.7, on the gap report-50ca9142 named, read at main 9b45befe in `internal/runstate/runindex.go`, `runstop.go`, `store.go`, `runupdate.go`, `docket.go` and `docketstops.go`; point 1 narrowed the same day on the question run c15ad35c raised, read at main a7d44502 in `internal/orchestrator/triage.go`, `internal/runstate/runstop.go`, `cancelledholding.go`, `checkstagecontinue.go` and `state.go`). Today the listing reads only the runs its lines name, and lists a run's stops from the earliest stop a line is about. Once lines stop being written for stops, a run that stops afterwards would be named by nothing. It is found this way instead:

1. **A mark on each stop she has to decide.** A stop written from this piece on carries a mark saying it is listed from its record (a field on the recorded stop, such as `"listed": true`) when, and only when, it is a stop the list has always shown her. It is set only where the store appends the stop to the record (`withStopRecorded`), never by a caller, and never changed or cleared afterwards, as no part of a recorded stop is. Stops written by earlier builds carry no mark. Which stops qualify is decided by one function in `internal/runstate`, read from the record alone, and `RecordStoppedRun` asks the same function for its own test, so one rule decides both while lines are still written. The function is today's test in `RecordStoppedRun` with its repository look replaced: a stop qualifies unless the run is a document publication not yet handed over or a run bringing in an outside file, and it qualifies when the record carries a blocker, or the run died in its own process, was stopped unfinished at its checks, or was cancelled holding its item, each of the last three only where the change is kept. Where the store asks, kept is the stop's own reading (`RunStop.Kept`, the record's word that its branch or saved work was not removed); where `RecordStoppedRun` asks, it is the repository look as today. A stop's evidence is already taken from the write that records it and never changed, so the mark rests on that same write; a route that records a stop and writes its blocker or failure only in a later write is a defect to report, not a reason to change a mark afterwards.
2. **One field in the run index.** The run index gains one field for each run, either set or not, like its other flags: it is set where the run's record keeps at least one stop carrying the mark. It is worked out from the record in `runIndexEntryOf`, like every other field the index holds, and stored in the index in the same act as the record; it is not worked out when the list is read, because the index never reads a record to answer. `covers` and `widened` treat it as they treat the other flags, so once set it only widens. The index format moves on by one, and its comment says why.
3. **A crash.** The store adds the stop to the record before it works out the index entry (`store.go` save and create, `runupdate.go`), and `writeIndexed` writes an index that says more about a run before it writes the record. A crash between the two leaves the index naming a run whose record has no new stop; the listing reads that record, finds nothing more to list, and lists what the record keeps. The reverse, a marked stop the index does not name, cannot come from a crash. A record changed by something that went round the store is caught as every other field is: the index is rebuilt from every record when a record it chose will not read, as a watch session starts, and on every maintenance pass. There is no separate marker and no separate check at startup.
4. **Runs that stopped before this piece.** Nothing is filled in. The format change makes the first reader rebuild the index from every record. Their stops carry no mark, so the new field is not set for them, and they are found through their lines as today: every stop of a run that had a line when this piece lands still has that line, and an earlier stop nobody docketed stays off the list, as it always has.
5. **The listing.** `DocketStore.List` reads the runs its lines name, as today, and the runs the index names by the new field, through the run store's index rather than by reading every record. A run found both ways is read once and listed once. For each run, the stops listed start at the earliest stop a line is about or the earliest stop carrying the mark, whichever comes first, and run through every stop after it, as `runStopEntries` lists them today; decisions are joined by key and time, unchanged. A record the index names by the new field that will not read is listed as unreadable with the entries its lines give it, or with one entry saying only that the run's record could not be read where it has no line, so it is never dropped. The listing applies no further filter of its own: which stops are shown was decided when the mark was set.
6. **What it costs.** Until slice 3 writes decisions on the run record, the field says that a run has a marked stop, not that the stop is still unsettled, so the runs read grow by each run that stops, in a way she has to decide, from this piece on. Those are ended records, read through the store's existing memory of ended records it has read. Slice 3 (yoyodyne-ifd.428.99.4) narrows the field to a run with a marked stop that no decision recorded on its record settles, and moves the format again; that is part of slice 3, not a later item.

Tests this piece names: a stop whose record was written and whose final index write was lost is listed after the harness starts again; the index file removed, or left in the earlier format, is rebuilt and the run listed; a run with no stop is not named by the field and not listed; a stop from before this piece with a line is listed through its line, and one with neither mark nor line is not listed; a marked stop with no line is listed; a run with both a line and a marked stop is listed once; a stop of a document publication not handed over, of a run bringing in an outside file, and of a run ended by a time limit with nothing kept and no blocker carries no mark and is not listed; a run that died in its own process, or was cancelled holding its item, is marked when its stop says the change is kept and not when it says the change was removed; and for each kind of stop, the store's answer and `RecordStoppedRun`'s answer agree where the repository look and the record agree that the change is kept.

Rejected: reading every run record each time the list is read, because the list is read every minute by the status and the dashboard and the store's bounded reading check refuses a routine read of every record; a marker written into the index by the code that records a stop, record first and marker second, because a crash between them loses the run, which is the reverse of the index's own rule, and because the index is rebuilt from records, so anything in it not worked out from a record is lost at the next rebuild; a file holding the moment lines stopped being written, because it is one more record to keep and each product would hold a different moment; naming every run with any stop, because it would bring back stops since slice 1 began that nobody docketed and nothing settled; marking every stop from this piece on, because it would put on her list document publications that go back to the architect, outside files the harness already reports to her once by their own route, and ends nobody has to decide, such as a time limit with nothing kept; filtering on the index field, because the field is worked out from the record like the mark and cannot look in the repository either, so it gains nothing and adds a second place the rule lives; and filtering in `DocketStore.List`, because it would look in the repository for every marked run each time the list is read, and an entry would appear and vanish as branches are cleaned up rather than standing until a decision settles it.

**Finding escalations, start failures and publications without their lines** (ruled December 20, 2026, for piece 6, yoyodyne-ifd.428.99.3.6, on the question run 8ea4abcd raised, read at main ba8ff6a9 in `internal/runstate/runstop.go`, `runindex.go`, `docket.go`, `docketstops.go` and `docketpublications.go`). The mark above is set only on stops `RecordStoppedRun` has always written a line for. Four other kinds of entry with a run record are still found only through their lines: an escalation, a run that died before it took its item, a stuck publication, and a merge whose run record and target branch disagree. Once piece 6 stops their lines, nothing would name them, and they would drop off her list. They are found as below, in a piece of its own that the development manager carves under slice 2 and that lands before piece 6, so that piece 6 only removes writes from a list already shown to find everything without them.

1. **Escalations and runs that died before taking their item are marked.** The one function that decides the mark (`StopGoesOnTheList`) also says yes where the run escalated (`Escalated`) or died before it took its item (`DiedBeforeClaiming`), after its check for runs whose stops are decided elsewhere and before its check that the change is kept: both have always been put to her whatever was kept. Today's answer becomes a second function in `internal/runstate`, which the mark's function calls, and `RecordStoppedRun` asks that second function for its own stopped-run line while lines are still written, so it never writes a stopped-run line for an escalation or a start failure. Which kind of entry a marked stop is listed as is still decided by `recordedKinds`, not by the mark, so an escalation is listed as an escalation, and as a stopped run as well only where it carries a blocker, as today. An escalated or start-failed run whose record writes no stop is a defect to report, as point 1 above says of any route.
2. **One index field for an unfinished publication.** The run index gains one more field, set where the record alone says the run's publication may be listed: it carries a merge disagreement, or where its publication stands (`publicationStanding`) is not finished. One function in `internal/runstate` decides it, and `recordedPublication` asks the same function before it weighs the publication's age, so one rule decides both. Unlike the field for marked stops, it clears when the record says the publication is finished, merged, handed back, superseded or retired, so `covers` and `widened` treat it as they treat `InFlight` and `Outstanding`: wider before the record is written, exact after. The index format moves on by one, and its comment says why; the rebuild sets the field for runs from before the change.
3. **The listing.** `DocketStore.List` also reads the runs the index names by this field, through the index, each read once with the runs found the other ways. Each publication entry is built and dated as today, from when the run ended or, for a disagreement, from when the disagreement was found, so decisions already recorded stay joined by key and time and nothing settled comes back. A stuck publication waiting on its age is listed once its age passes, as today, and not before. A record the field names that will not read is listed as unreadable, as point 5 above says.
4. **What it costs.** The runs read grow by the approved runs waiting on the forge, which are few and leave the field when their merge is confirmed, and by runs whose record keeps a merge disagreement, which stay named while the record keeps it. Slice 3 narrows this field, as it narrows the field for marked stops, to runs no recorded decision settles.

Tests this piece names: an escalation raised by a developer and one raised by a reviewer, and a run that died before it took its item, are each marked, listed with no line, and listed as the kind they are; `RecordStoppedRun` writes no stopped-run line for either while lines are still written; a stuck publication with no line is listed once its age passes and not before; a recorded stuck publication and a merge disagreement with no line are each listed; a publication whose merge is confirmed leaves the field and the list; the index left in the earlier format is rebuilt with the field set; and a run found by a line, by the field for marked stops and by the publication field is listed once.

Rejected: keeping these four kinds' lines, like the four kinds above that stay in the logs, because all four are entries of runs that have a run record, which the November ruling moved off the logs, and keeping them would leave two sources for one entry for good; marking a publication on a stop, because a stuck publication or a disagreement records no stop, and one stuck by age has no write at all to put a mark on; a field for the publication that only widens, because a publication finishes, and a field that never clears would have every listing read every run that ever waited on the forge; and putting this in piece 6, because it is new reading where piece 6 is removal, piece 6 is already near its size limit, and removing writes before the list can find what they recorded is the failure piece 7 was put first to prevent.

Must never: show a carried out decision as waiting; drop an entry because its run could not be read (it stays, marked unreadable); fold two stops of one run into one entry, or a set-aside into a stop of its run; bring back a stop already closed; keep a stop off the list on a wait with no open follow-up or one that keeps the stop listed; write a new line to `docket.jsonl` for a stop of a run that has a run record once slice 2 has landed; stop writing the line for an escalation, a run that died before it took its item, a stuck publication or a merge disagreement before the piece that finds it from the record has landed; write the Lead Product Manager's decision about a run in progress, or a set-aside, onto that run's record; delete or rewrite either log; set the mark on a stop anywhere but where the store appends it, or clear it; decide which stops are marked, or which publications the index names, anywhere but one function each in `internal/runstate`; leave a run with a marked stop unnamed by the run index after the record is written.

## 6. Step 3: the decision

The development manager reads the entry, the run as `run.inspect` reports it, the recovery budget, what failed on this and the item's earlier stops, and a fresh health observation. She records one decision on the run record, bound to the stop and to the run's saved status and step as she saw them, with her reason. The decisions are a closed list:

- **Continue** the same run from the step it stopped at, spending nothing.
- **Repair:** the same run goes back to its developer with a stated number of attempts.
- **Rerun:** a fresh run of the item from the current target branch.
- **Finish the merge** after a recorded or possible integration.
- **Wait,** naming its check from the closed list of follow-ups and whether it takes the stop off the list or keeps it listed. The decision writes the follow-up in the same act and is refused without it, naming the missing field. A wait that keeps the stop listed is what she records where nothing can act yet; it replaces the unresolved hold.
- **Give the item back:** the run is retired with its change kept, the claim and slot released, and the item returns to the queue with the stop named in a note.
- **Ask the Lead Product Manager,** when the decision needs a priority or scope she owns.
- **Retire a kept change on a closed item,** as [clearing leftovers of finished work](clearing-leftovers-of-finished-work.md) says.
- **Settle a start failure whose cause has cleared** (`cause-cleared`), on an entry for a run that died before it took its item or an attempt that never became a run, as below.

A grant is taken from the budget when the decision is recorded; a decision asking for more is refused, naming what is left. Only the development manager decides. The harness's own acts while she is unavailable are not decisions and never include a repair, a rerun or giving an item back.

**The same act on the same failure.** A continue, repair or rerun is refused where that act has already been carried out twice on the same failure of the same item, counting acts by her and by the harness. The refusal names the two earlier stops; she then takes another kind of decision.

**Raising an item's limit on attempts.** Ruled on October 22, 2026 (yoyodyne-ifd.432.25.12) and built (yoyodyne-ifd.432.25.13). The development manager may raise an item's limit five times, each with her reason. After that she asks the Lead Product Manager, naming the attempts, the item's cost so far and why another raise would succeed; she may grant up to five more, one at a time, or refuse. After ten in all no role raises it again: the item is rewritten, split or closed. The operator is told afterwards in his summary, never asked, and may still use `yoyo triage override` himself as an override.

**A start failure whose cause has cleared** (ruled December 20, 2026, for piece 5, yoyodyne-ifd.428.99.3.5, on the question run 8678ef92 raised, read at main 26ac453e in `internal/runstate/triagedecision.go`, `internal/chat/triage.go`, `internal/triage/triage.go` and `internal/orchestrator/docketredispatch.go`). A run that died before it took its item, and an attempt that never became a run, kept no change and hold nothing: the item was never taken. Today no decision settles such an entry for good without using something up. A wait lapses and the entry comes back; a rerun uses up the item's rerun and has the harness start a run ahead of the ordinary pull; and the harness settles an attempt by itself only once its item has run again, so until then the entry is put to her on every pass. Start failures came back to her about eight times a day this way.

1. **The decision.** The development manager's decisions gain a twelfth, `cause-cleared`, declared beside the other eleven in `internal/runstate/triagedecision.go` and listed in `TriageDecisionVocabulary`. Her reason says what the cause was and why she judges it cleared; the harness does not check that judgment, as it does not check the reason for a wait.
2. **What it answers.** It answers an entry for a run that died before it took its item (`unstarted_run`) and an attempt that never became a run (`unstarted_attempt`), and nothing else. On the attempt it is one of the decisions that name no run, beside wait and escalate. On any other kind of entry it is refused, naming the two kinds it answers. On a run that died before it took its item it is refused where that run's record says a change was kept, or where the run still holds the item's claim or a developer slot, naming what it holds, so she takes the decision that deals with that instead.
3. **What it does.** It uses up nothing from the item's limits and is not written to the item's record of what triage spent and decided, because nothing carries it out. Nothing is started and nothing is released. Its whole record is the decision on the list, in `docket-closed.jsonl` until slice 3 moves decisions about runs onto the run record, and a note on the item in plain words, such as "Triaged: its start failure's cause has cleared; the item waits for its ordinary turn". It settles the entry for good: it does not lapse and the harness does not look at it again. The item is then picked up in its ordinary turn, in pull order, which is the Lead Product Manager's.
4. **A later start failure.** A start failure of the same item after the decision is a new entry. A run that dies before taking its item is a new run with its own key. An attempt that fails the same way again carries the same key, and is listed again because it is recorded after the decision that settled that key (`DocketStore.RecordOnce`). Every recurrence is listed, so a cause she judged cleared that has not cleared comes back to her on the next failure, and she then decides again.
5. **What the harness still does on its own.** It still settles an attempt once its item has been started again, and an older run that died before taking its item once a later run of the item has had its change approved. Neither changes.

Tests this piece names: a run that died before it took its item, settled as cleared, is not listed on the next reading of the list or the one after; an attempt that never became a run, settled as cleared, is not listed on the next two readings; a later run of the same item that dies before taking it is listed as a new entry; the same attempt failing the same way after the decision is listed again; the decision is refused on a stopped run, an escalation, a publication and an item the target branch is not ready for, naming the two kinds it answers; it is refused on a run that died before taking its item whose record says a change was kept; and the item's limits and its record of what triage spent are unchanged by it.

Rejected: a rerun that uses up nothing on this kind of entry, because one decision would then mean two things depending on the entry, and a rerun is carried out by the harness ahead of the ordinary pull, which is not what the cleared cause calls for; a wait that does not lapse, because a wait means not yet, and a wait that never comes back is a decision nobody looks at again; retiring a raise, because it answers only an item raised as unmeetable and takes the item off a raise that does not exist here; the harness settling a run that died before taking its item once the item has run again, as it does for attempts, because it settles the entry only after the next start, which leaves the entry in front of her on every pass until then, which is the failure this piece ends; and the harness checking that the cause has cleared, because the causes of a failed start are open-ended, and the next failure being listed again is already the check.

Must never: decide on a stop a later stop has replaced; widen a budget except by a raise within those bounds; take the same act a third time on the same failure; be taken by a program manager, the architect, or a person on a role's behalf; record `cause-cleared` on an entry other than a run that died before it took its item or an attempt that never became a run; let it use up any of the item's limits, start a run, or keep a later start failure of the same item off the list.

## 7. Step 4: carrying out the decision

There is one carrier. A decision on the list is carried out through `run.recover` and nothing else, and a `run.recover` call that answers a stop is that decision. An act the harness takes on its own goes through it too. Its actions are the closed list of step 3, plus one for a run with no stop to decide: release what a finished run with no worker still holds, its developer slot, the item's claim or its file reservations. A release on a finished run that holds none of them is refused, because nothing would change.

**What binds a request.** A request carries an identifier the caller makes up and never reuses, the run, the health observation the decision rests on, the saved status and phase the caller expects, the stop it answers where there is one, one action, who is acting, and a reason. The harness takes the run lease, reloads the record strictly and compares. Anything different refuses the request as state moved, naming what differs; so does a request for a stop a later stop has replaced. An observation older than fifteen minutes refuses any act, and its age is checked before taking the run and again just before acting. An action that needs no worker is refused if a worker is live or uncertain when the harness acts. A run another process holds is never acted on.

**Repeats.** The request is recorded on the run before the act and its result after. A repeat with the same identifier and content returns the recorded result; the same identifier with other content is refused.

**Three results.** Applied means written and read back, not that the run recovered. Refused means nothing changed, with one reason from a closed list: state moved, observation too old, worker live or uncertain, not allowed for the run's status and phase, more than the budget holds, the same act twice already on this failure, not allowed for the one acting, not yet built, no grant, or an identifier reused with other content. Unknown means the write could not be read back; the run then carries a wait that keeps its stop listed, owned by the development manager, whose check is that the run has been reloaded and what it holds established, and nothing acts on the run until then. A decision skipped without one of these is a defect the next health observation reports.

**Checking the outcome.** After an applied result the caller checks with `run.verify`: continuation started then worker live; repair started then worker live; rerun holds the item; integration completed; wait recorded of the kind asked; item given back; question recorded; reservation released. Unknown is never met.

**Who acts.** A request names the development manager or the harness. The harness acts only while she is unavailable by the test of forward progress, and only to: continue a run whose stop is outside the work and whose cause has demonstrably cleared; finish a merge, recording a wait for her where the commit is not on the target branch; release what a finished run holds; or record a wait owned by her that keeps the stop listed. It takes at most one act of its own on any stop, no second automatic continue after the same failure, at most `execution.harness_recovery_per_hour` continues an hour, and none on a failure shown as the same across items. Each is recorded with the harness as the one who acted and when she became unavailable, checked with `run.verify`, and listed at the start of her next completed pass. Only the development manager holds the grant for `run.recover`.

Which comes first, carrying out a decision or pulling new work, is pull order, which is the Lead Product Manager's.

## 8. Steps 5 to 8: what each decision does

**Continue.** The run goes on in the same branch, worktree, provider session and counters, under the delivery workflow it started with, from the step it stopped at. Development resumes development; a pause for a dependency never moves it on to checking. A check that passed on the same candidate commit keeps its result; one that had not finished runs again from the start, within its reruns. An interrupted review starts again from the checks. Before acting, whoever carries it out reads the item's current dependencies, the operator's pause, the directives and the checks still owed. Where unfinished dependencies prevent it, a dependency wait is recorded under the lease with its follow-up, the step is left where it was, the slot is given back and the item stays reserved; when they clear, the slot is taken again under the same reservation lock fresh work uses. A run taken up again looks at its artifacts and any change it already attempted before repeating it. When the harness continues a run itself, it records that it has taken the run on, which closes the stop.

**Repair.** The same run goes back to its repair loop with exactly the granted attempts. The developer is given the failing check and the reviewer's findings together where both exist. A repair for a conflict on replay is limited to that conflict. Never used where nothing in the change needs mending, and never taken by the harness on its own.

**Rerun.** A fresh run of the item from the current target branch on a new branch. The stopped run is retired and its branch kept until the rerun lands or is retired. A rerun is spent only when the fresh run holds the item; one that loses its claim first is given back on the record (yoyodyne-ifd.428.53), and a spent rerun is given back only by a recorded decision (yoyodyne-ifd.428.41). For a run recorded as merged, or that failed while merging, the harness reads whether its commit is on the target branch: if it is, the rerun is refused and the decision is finishing the merge; if not, the disagreement is written on the run and the rerun goes ahead. Never beside a live worker of the item, and never by the harness on its own.

**Finish the merge.** Under the promotion lease and within its fifteen minutes: confirm the merge by finding the commit on the target branch, delete the branch, close the item, and bring the local target branch up to date. A merge refused for a reason not about the change keeps its record, so trying again needs no fresh run. An approved change something outside the work stopped on its way is taken up again at that step with its approval, charging nothing, at most sixteen times for one run. When the merge is confirmed, the harness records that it has taken the run on, which closes the stop and replaces any earlier wait. Never starts development afresh, asks the forge twice for one merge, or forces a branch.

## Build pieces not yet built

Each piece carries a test that walks its step from the stop to the checked outcome in a test home. Turning them into work items is the development manager's. Pieces 1 and 2 are built; they keep their place so the numbers of the others do not move.

1. **Built: stops outside the work at the tracker and the catch up** (yoyodyne-ifd.428.99.35): a tracker write or catch up whose retries ran out is kept out of the hold and charged nothing.
2. **Built: what failed, and the refusal of a third same act.** The four parts are recorded on every stop and compared by one function (yoyodyne-ifd.428.99.5.1). A third repair or rerun decision, or a third continue through `run.recover`, on the same failure of one item is refused, naming the two earlier stops by run and stop time; it records and spends nothing (yoyodyne-ifd.428.99.5.2, in `internal/runstate/sameact.go`). Acts by the development manager and by the harness both count; a refused act, a rerun whose claim was given back, and an act whose result is unknown do not. Until decisions are bound to the stop they answer on the run record (slice 3), each act counts against the run's latest stop at or before it; a decision on a stop a later stop has replaced is already refused, so that is the stop the act answered. Once slice 3 lands, the count reads that binding instead.
3. **The list worked out from run records** (slice 2, yoyodyne-ifd.428.99.3), then **decisions and waits on the run record** (slice 3, yoyodyne-ifd.428.99.4), then the small item that stops reading the logs.
4. **The remaining `run.recover` actions:** repair, rerun, giving the item back and asking the Lead Product Manager, on slices 2 and 3; the unresolved hold becomes a wait that keeps the stop listed, as piece 4 of fewer lifecycle states.
5. **The harness's own continues** while the development manager is unavailable, as piece 7 of forward progress, on pieces 2 and 4. This includes refusing the harness's own continues under the rule of piece 2: today its continue after a silent provider session is counted toward the two but keeps only its own limit of one for each run, so across several runs of one item it could take a third continue on the same failure, and its continuations at the check step are not counted at all.
6. **The provider window of thirty minutes,** and **the limit of fifteen minutes while holding the promotion lease,** with the lease given back and the state recorded.
7. **The base commit run** after a second failure confined to untouched tests, with its warning report; then the count across runs and its dashboard entry; later, the same rule for checks on CI.

## Rejected

- Fixing each step as its bug arrived: that made the chains of fixes this design ends.
- A recovery store beside the run records, or keeping the two logs as a copy: a second account disagrees with the first.
- Keeping the development manager's decisions and `run.recover` apart: two carriers let one skip what the other checks.
- Letting a wait outrank what the harness already did to the run.
- Charging an unrecognised stop as about the work: nothing judged the change.
- A fourth cause for the harness's own failures: what failed already carries the difference the hold needs.
- Keeping a dead process or the harness's own failures out of the hold: a harness that keeps failing would never be held.
- Counting tests that also fail on the base commit, or an unusable account, toward the hold: the first stops changes that caused nothing, the second holds the same work twice.
- Running every failed check whole again, rerunning touched tests, more than one rerun, or a list of tests to skip.
- One attempt for a conflict at landing, or attempts without limit (ruled November 25, 2026, yoyodyne-32of.2).
- Leaving raises past five to the operator: a judgment of an item's worth is the roles', and he already sees its cost.
- Merging stopping every process a run started and clearing leftovers of finished work here: they are about other parts.

## How a reviewer checks it

- No step keeps state outside the run record and the recovery budget, except a wait's follow-up named on the stop.
- Every path that resumes a run calls the one function.
- No cause outside the work, unrecognised cause or harness failure charges a repair attempt or a review round.
- The hold keeps out exactly the causes listed outside the work and cancellations with a recorded origin, and counts the rest, a dead process included; no trial starts sooner than its ordinary spacing.
- Every stop records what failed, and the same failure is recognised by its four parts alone.
- Every decision ends applied and checked, refused with a reason, or unknown with a wait that keeps the stop listed.
- No wait brings back a stop already closed, and a wait that keeps the stop listed never takes it off.
- No continue, repair or rerun is taken a third time on the same failure of one item.
- A rerun is counted only when the fresh run holds the item.
- No merge is asked twice, and no lease is held through an outage past fifteen minutes.
- A failure confined to untouched tests is rerun once, on the same commit, recorded before it starts; a restart never grants a second.
- The merge candidate is still checked in full before it lands.
