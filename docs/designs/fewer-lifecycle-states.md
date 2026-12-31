---
id: fewer-lifecycle-states
kind: design
title: 'Fewer lifecycle states: one record for every wait and hold, one meaning for each recovery decision, one writer for each store'
supports:
    - v1-goals
covers:
    - internal/followup
    - internal/runstate
checked_at: 51611ec0fba511a2f3eab9496001b78988b23b04
built: partly built
parent: stopped-runs
status: active
revision: 11
changed:
    action: amended
    by: architect
    at: 2026-12-31T01:23:04.416872Z
    reason: 'yoyodyne-hczrn: the design was marked proposed, and parts of pieces 2, 4, 7 and 11 are built. The Build section now says, piece by piece, what is built and what is not, read at main 755d820826cd. The pieces themselves are unchanged.'
approved:
    policy: approvals.designs
    revision: 11
    by: harness
    at: 2026-12-31T01:23:04.416872Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 262, for document-262.1 under the automatic approval policy
---
# Fewer lifecycle states: one record for every wait and hold, one meaning for each recovery decision, one writer for each store

Part of: overview > stopped-runs

## What this is for

Serves the autonomy goal: the line runs without a person carrying it, and that needs recovery a person can reason about. In the week before October 24, recovery grew by one special case for each incident:

- the brake on new work gained trial runs, an overdue setting and a fresh decision on every development manager pass;
- the hold on new work for a cause outside the work gained a check of its own;
- the pause for an exhausted provider endpoint gained a probe on its own schedule.

Each was right on its own. Together they are several ways of waiting, each with its own check, its own schedule and its own place on a surface, and the next incident would have added another.

The operator asked on October 24 for a review that designs fewer of them (yoyodyne-ifd.428.113). This design gives:

- an inventory of the states an item and a run can be in, the recovery paths, and who owns each stored record;
- a target with fewer of each;
- the order the special cases fold into the general mechanism;
- the test any future fix must meet;
- the build pieces.

It was first written on October 24 without reading the code. It was checked against the code on November 22 and again on December 4, and the sections below say what those checks found. The finding that matters most is that the inventory was incomplete then and is further from complete now: many ways of waiting and holding were added after October 24, and none of them came to the architect for a ruling, although the test in this design asked for one. The December 4 check found one more: the wait and hold on the reading guard, ruled on below.

## What it rests on, and what was not read

Read whole at commit a7f6d4b6 when first written:

- [forward progress](forward-progress.md);
- [follow-ups](follow-ups.md);
- the stopped run recovery design, since merged into [stopped runs](stopped-runs-design.md);
- [fresh factory health and preserved run recovery](fresh-factory-health-and-preserved-run-recovery.md);
- the recoverable and terminal failures design, since merged into [stopped runs](stopped-runs-design.md).

Read at commit 939bc805 on November 22:

- this design, whole;
- in `internal/runstate`: `followup.go`, `hold.go`, `intakebrake.go` and `landinghold.go`;
- in `internal/orchestrator`: `neverendingwait.go`;
- the listing of `internal/runstate`, whole;
- the listing of `internal/orchestrator`, cut at its first 400 of 503 names, so files later in the alphabet than `runindexrebuild_test.go` were not seen.

Read on December 4 at main e00d7336, as the change since the last check: the new `readingguardwait.go` and `readingguardhold.go` in `internal/runstate`, the changes to `launchsettingshold.go`, `slotgivenback.go`, `continuationwait.go`, `slotrelease.go`, `state.go` and `store.go`, and the check runner's list of checks that are not re-checks. Only that change was read, not the files around it.

Not read: every other file named in the inventory below, the scheduler's code, the readiness check and the read model. What those files hold is known only from their names. Each build piece starts by reading the code it changes, and where it finds a wait, a hold or a store this design does not name, it stops and the architect is asked.

## The inventory

### What an admitted item can be in

The states are those of point 1 of [forward progress](forward-progress.md), worked out from records and never stored:

- running;
- waiting for capacity;
- waiting with a follow-up;
- stopped;
- waiting on its conversation.

Beside them, the tracker stores a status (open, in progress, closed), an assignee set when the harness claims an item, a parked label, and dependencies. The stored status and assignee are copies of what the run records say. They have drifted from them: items have shown as in progress with no run, and items have kept an assignee after their run ended (yoyodyne-819, yoyodyne-ifd.392).

### What a run can be in

- **Saved status and step**, on the run record.
- **Worker presence**, worked out by the one rule for identifying a worker: live, absent or uncertain.
- **Waits taken inside a run while its worker is live:**
  - a usage limit waited to its reset;
  - a provider overload waited out;
  - a provider that cannot be reached;
  - a permit for a heavy check;
  - the recovery series at each boundary.
- **Waits that outlive the worker and give the developer slot back.** The code's rule for which runs hold a slot (`HoldsDeveloperSlot` in `internal/runstate/state.go`) names four, and the first design named only the first and last:
  - a dependency wait;
  - a wait for the run's epic;
  - a wait on the reading guard hold (`ReadingGuardWait`, `internal/runstate/readingguardwait.go`), added after November 22: a run whose review the reviewer's provider would not start, because the installed CLI would not run the guard in front of the reviewer's tools. It keeps its claim, branch, checkout and developer session, and a watching session's pull continues it once no hold stands on that provider;
  - a run waiting only to land, or for GitHub's checks, under forward progress.
- **A stop**, with its cause (about the work, outside the work, or uncertain) and what failed.
- **A decision on a stop:** recorded, being carried out, carried out and checked, refused, or unknown.
- **An unresolved hold:** recorded as a decision, or put on the run by an unknown result.
- **Integration recorded**, owing the steps after it.
- **Ended**, possibly still owing cleanup or holding preserved work.

### What holds new work, as built on December 4

1. **The brake on new work** (`internal/runstate/intakebrake.go`). It trips on counted stops and keeps its own record on the hold on new work. It was not folded into a follow-up. Since October 24 it has grown two pieces of its own: a count of trial runs that were blocked, with a bound after which the harness hands the hold to the Lead Product Manager; and a decision for the development manager with three answers, release it, try a trial run now, or hand it up.
2. **A hold for a cause outside the work,** such as a license not accepted, checked again by a command (yoyodyne-ifd.432.25.19). Its code was not read.
3. **The pause for provider capacity,** for each exhausted endpoint. Fresh dispatch is held until the endpoint's reset or a successful probe (yoyodyne-ifd.435.10), on a paced schedule where there is no reset (yoyodyne-ifd.435.21). Its files are `internal/runstate/capacityprobe.go` and `internal/runstate/provideroutage.go`; not read.
4. **The operator's pause,** set by `yoyo pause`. It is one file at the root of the state directory, and every provider call on the machine reads it before spending. It is not one product's hold on new work, as this design first said; it stops spending across the machine.
5. **The readiness check holding one item,** such as for a missing cited name.
6. **Parking one item.**
7. **The landing hold** (`internal/runstate/landinghold.go`), which this design first missed. A tool outside the harness stops landing on one branch through `yoyo landing hold`, for at most four hours. It ends on its own at its expiry, or when that tool releases it.
8. **The reading guard hold** (`internal/runstate/readingguardhold.go`), added after November 22. When the installed CLI will not run the guard that keeps a reviewer's or reading architect's shell to Git and its reads inside its checkout, that refusal is recorded once for the product. It is the same record as the launch settings hold (`launchsettingshold.go`), kept by the same store in a file of its own (`reading-guard-hold.json`, built by `NewReadingGuardHoldStore`) so that neither hold lifts or reopens the other. The first refusal opens it and files one critical report; later refusals on the same provider, version and build only count. A review waiting on it spends no repair attempt and asks again on the probe interval. A reading session on that provider that starts is the check finding the guard active again, and lifts it, through `noticeReadingGuardServed`. That check runs outside the follow-up check runner, and the runner's list of checks that are not re-checks (`notReChecks` in `internal/followup/checkrun`) was extended to name it, as it names the launch settings and provider outage checks. This is a check of a hold's cause outside the follow-up check runner, which this design rules out; it is ruled on under the target below, and it is not a precedent.

### The wait the development manager decides

When the development manager decides to wait on a stopped run, the decision is kept as a closed entry on her list of stopped runs, naming the item it waits on and a time it holds until. It is not a follow-up. A sweep in `internal/orchestrator/neverendingwait.go` reopens any such wait that names an item above the stopped one, or an item that still has open child items, because an item cannot close while work under it is open and such a wait would never end on the work it meant. A new wait of that kind is already refused when it is recorded, so the sweep only mends records written before that refusal existed. It is a check of a wait's cause running outside the follow-up checks, which this design rules out.

### Holds and waits known only by file name

The listings show these further ways of waiting, holding or stopping, none of them in the inventory as first written. What each holds, who writes it and who reads it is not known until build piece 8 reads them.

In `internal/runstate`:

- `needsdesignwake.go` and `needsdesignlabelled.go`, work held until the architect settles its design;
- `conversationwait.go`, an item waiting on its conversation;
- `continuationwait.go`, a run waiting to be continued;
- `documentwait.go`, an item waiting on a document;
- `forgewait.go`, a wait on GitHub;
- `mergequeuehold.go`, a hold on the harness's merge queue;
- `launchsettingshold.go`, a hold on launch settings, whose store the reading guard hold shares;
- `identitystop.go`, a stop for GitHub refusing the harness's identity;
- `divergedtarget.go`, a target branch that has diverged from GitHub;
- `stall.go` and `factorystall.go`, a stalled factory;
- two files on a provider's usage limit and the time it resets.

In `internal/orchestrator`:

- `needsdesignwait.go`;
- `reconcilewait.go`, a wait while a merge is reconciled;
- `mergequeuewait.go` and `mergequeueforgewait.go`, merge queue entries waiting, including on GitHub;
- `redtarget.go`, work held while the target branch fails its checks;
- `pausenote.go`;
- `githubidentity.go` and `provideroutage.go`, the orchestrator's side of two holds above.

### Recovery paths

- **Retried in place:** the recoverable failures at each boundary of recoverable and terminal failures, inside each boundary's window.
- **Checks run again:** a check stopped by its time limit, run again up to twice; a failure confined to untouched tests, run again once.
- **A repair loop,** while repair attempts remain.
- **The development manager's decisions** on a stop: continue, repair, rerun, finish the merge, wait, give the item back, record an unresolved hold, ask the Lead Product Manager. Beside them is the one recovery act that is not a decision: releasing what a finished run with no worker still holds.
- **The harness's own five acts** while she is unavailable.
- **Releasing an earlier program's leases** when a program starts.
- **Reconciling a merge** that was asked for and never confirmed.

### Stores and who writes them

| Record | Kept in | Written by |
| --- | --- | --- |
| Run record and the item's recovery budget | the run store | the harness under the run lease, for the run's worker and for recovery acts |
| Follow-ups | the follow-up store, one file per follow-up under each product, kept on the machine that recorded it | the act that leaves something waiting, in the same act; the check runner; a close with a reason |
| Item status, assignee, labels, dependencies, notes | the tracker | the harness on roles' behalf |
| Waiting entries | worked out from the records above | nobody; read only |
| The development manager's list of stopped runs, including her waits | its own store | the harness for her decisions; the sweep that reopens waits that cannot end |
| Pass records, dispositions and reports | the pass and report stores | the harness for each role's pass |
| Why ready work was not started | the scheduler's pull records | the scheduler |
| When ready work began waiting | worked out from the scheduler's lines on the watch log about empty slots, and its stamp as the watching session | nobody; read only |
| Workflow observation | the workflow store | the harness, observing the run |
| Program start records and records beside leases | the state directory | each program, and each worker as it starts |
| The brake's record, count and trial runs | the hold on new work | the scheduler and the development manager's decision |
| The operator's pause | one file at the state root | `yoyo pause` |
| The landing hold | its own record | the outside tool, through `yoyo landing hold` |
| The pause for each endpoint | the scheduler's own records | the scheduler |
| The launch settings hold and the reading guard hold | one file each under the product, kept by one store | the harness, each as a launch or a reading session is refused, and lifted by a session that starts |
| A run's wait on the reading guard hold | the run record | the harness, when the run gives its slot back; cleared when the run is picked up again |
| The records named only by file above | the run state and orchestrator packages | not read |

#### When ready work began waiting

Ruled on December 3, 2026 for the fix that stops false stall alarms (yoyodyne-jque). The stall alarm needs the moment ready work began waiting beside an empty developer slot. That moment gets no store of its own and no line in the stall log.

- **No new file.** A file such as `ready-waiting.json` would have three writers (the watching session, the sweep and the Slack sink), its time would depend on which of them looked first, and it would copy what the watch log already holds. A new store needs the architect's ruling, and each store has one writer.
- **Nothing in the stall log.** Every line there opens or closes a stall, and the Slack messages and reports that read it would have to skip lines that are not stalls.

Every reader works the moment out the same way, from records the scheduler already writes:

1. **The newest running watch session has a line standing that says it left a slot empty beside ready work**, and it has not filled the slot since: the wait counts from the first such line after it last filled its slots.
2. **That session has no such line standing:** the wait counts from the later of that session's start and the start of its most recent pull. A pull that left no slot empty beside ready work left no work waiting, so work ready now became ready after it.
3. **No watch session is running:** the wait counts from when a run last started or ended. A stopped scheduler with work waiting is a real stall.

**The one-poll gap, and what closes it.** The scheduler writes a line about an empty slot only when its reason for leaving the slot empty changes, so a session that has sat idle for hours with nothing ready writes nothing in that time and its start is hours old. Work that becomes ready during one poll interval has not been pulled yet. Without step 2's pull time, a reader would date that work's wait from the session's start and report a stall for work ready only seconds ago.

Two places take the stall reading and work out the moment: the watching session itself, and the stall check `yoyo reconcile` takes from outside it. The Slack sink does not work the moment out; it reports stalls from the stall record those two write (`internal/slack/stall.go`), so it needs no pull time of its own.

- **The watching session's own reading: built.** It takes its stall reading at the top of each poll, before pulling, and passes in when its previous pull began. This landed with the stall fix (yoyodyne-jque) on December 3, 2026: the scheduler's loop in `internal/orchestrator/schedule.go` calls its stall check with the previous pull's start, and `ReadyWaitingSince` in `internal/readmodel/emptyslots.go` dates the wait no earlier than that pull.
- **The reading `yoyo reconcile` takes: built.** The scheduler-stall fix (yoyodyne-yrcv) found that this reading, which had no pull time, opened the false 14-minute stalls of December 3 and December 13, and built the stamp it now reads, as [dating a stall from outside the scheduler](dating-a-stall-from-outside-the-scheduler.md) decides. The watch holder stamp gains `pulled_at`, rewritten at the start of each pull by the session holding the lease alone, through the same whole-file replace (`StampPull` in `internal/runstate/watch.go`). The check in `internal/cli/reconcile.go` takes its reading through `CheckFromOutside` in `internal/watchdog/watchdog.go`, which uses that time only where the lease is held, the holder is the newest running session on the watch log, and `pulled_at` is set. In every other case, a stamp from a build older than the field included, it reads as before, which is no worse than before.
- The same field shows a session that has stopped pulling while still holding the lease: a pull time several poll intervals old beside ready work is a hung scheduler, and the wait is dated from that old pull, which is a real stall.

**A different alarm.** The alarm for a factory that has stopped altogether, in `internal/readmodel/factorystall.go`, is not this one. It counts from the later of the last pull and the last successful recurring pass, and nothing in this section changes it. A reader checking this section against the code reads `internal/readmodel/emptyslots.go`, not that file.

**A full machine is not ready work waiting.** A pull that finds every developer slot taken writes a cleared line naming what holds the slots, and step 2 counts it as leaving no work waiting. That stays, decided on December 3, 2026 on the reviewer's question (report 46839d8e). Counting a full machine as a wait would raise a stall whenever ready work sits behind long runs on a busy factory, which is the false alarm this fix exists to stop. A slot held by a run whose process has died is a different fault: the count of taken slots is wrong, not the time the wait began. Its fix belongs where slots are counted, in the same way that a start of the session's own with no run on record stops counting against the slots after two minutes. Until that is built, `yoyo reconcile` is what finds such a slot; whether anything else finds it while the scheduler is running was not checked when this was written.

The delay between a chain piece closing and the scheduler starting the next one, 1.9 to 4.3 minutes in the cases the scheduler-stall fix examined, is real and separate from these false alarms; whether the scheduler should notice sooner is not decided here.

## The target

### 1. Every wait and every hold is one follow-up

The target stands. A follow-up from [follow-ups](follow-ups.md) is the only record of anything waiting, whatever waits on it. That covers every hold above except the landing hold, every wait that gives a slot back, every wait on a stop, and every hold in the list known by file name unless piece 8 finds a reason to keep it. The following stop existing as separate mechanisms:

- any check of a hold's cause outside the follow-up check runner;
- any schedule for checking a cause again other than the check runner's intervals;
- any overdue setting other than the follow-up's deadlines;
- any surface entry for a hold other than the follow-up shown beside its own kind.

What each hold keeps of its own is only what starts it and what it blocks:

- **The brake** keeps its count of stops, which decides when it trips, and the spacing of trial runs, which recoverable and terminal failures sets; the trial run that starts by itself stays the brake's own for that reason. Tripping writes a follow-up owned by the development manager, which holds intake and so counts as priority 0. Its check is that an item has a run that landed on the target branch, naming the trial run's item. The pieces it has grown map onto the follow-up as follows:
  - the follow-up being on her list on every pass, until it ends, is the follow-up's first deadline, replacing the fresh decision on every pass (yoyodyne-ifd.432.25.8) and `execution.brake_probe_overdue_after`;
  - the harness handing the hold to the Lead Product Manager at the bound of blocked trial runs is the follow-up's second deadline;
  - her release closes the follow-up with her reason; her choice to try a trial run now asks for the brake's own trial run; her choice to hand it up is the second deadline taken early.
- **A hold for a cause outside the work** has the environment check the harness supplies, as follow-ups already says. Nothing else checks it.
- **The reading guard hold and the wait on it** (ruled December 4, 2026, from the check that found them). They fold like the launch settings hold they are built from, and they are not new exceptions. The hold's follow-up is owned by the role that files its report, holds the reviews and reading architect turns on that provider, and has as its check that a reading session on that provider has started with the guard active. That check runs in the check runner, which makes the entry for `noticeReadingGuardServed` in the runner's list of checks that are not re-checks go away with the fold; until then that entry is a known leftover and not a precedent for the next hold. The hold keeps its own count of refusals, which decides nothing but what the report says. The run's wait on it writes a follow-up when it gives the slot back, as point 5 says. The separate file for each hold stays only until each is a follow-up, and what keeps one hold from lifting the other is then that each has its own follow-up.
- **The pause for an exhausted endpoint** is a hold whose check is that a provider can be used again. The paced probe of yoyodyne-ifd.435.21 is how that check runs for an endpoint with no reset. Its pacing is the check's own interval, set in the check runner, not a schedule in the scheduler.
- **The operator's pause** keeps its one file at the state root, because every provider call on the machine reads it before spending, across every product. It also has a follow-up that he alone ends, so it shows beside every other hold.
- **The readiness check holding an item** parks the item, with its reason in the parking note. The parking follow-up's check is that the item is no longer parked, owned by the role that filed the item. A second way of holding one item from dispatch disappears.
- **Parking** is unchanged from follow-ups.
- **The development manager's wait** becomes a follow-up whose check is that the item waited on has closed. Refusing a wait on an item above the stopped one, or on an item with open child items, stays where it is, at the moment she records it. The sweep that reopens old waits of that kind stays only until no such record is left, and is then removed.

**The one exception is the landing hold.** It stays its own record, for three reasons. The tool that places it is outside the harness, so no role could own a follow-up for it. It carries its own expiry of at most four hours, which is the deadline a follow-up would give it. And nothing in the harness has to check its cause.

### 2. The unresolved hold is a wait that keeps the stop listed

The decision to record an unresolved hold, and the hold an unknown result puts on a run, become one thing: a wait whose follow-up keeps the stop on the development manager's list. It does not take the stop off. That is the meaning step 2 of stopped run recovery already gives a wait the harness records on its own.

It names:

- its owner;
- its next step;
- its check, most often that the stop has left the list, or for an unknown result that the run has been reloaded and what it holds established;
- its deadlines.

While it is open on a run after an unknown result, no act is taken on that run, as fresh factory health requires.

The closed list of decisions loses one entry. There are two kinds of wait, told apart by one field the follow-up carries, whether it keeps the stop off the list:

- a wait she decided, which takes the stop off the list while its follow-up is open and before its first deadline;
- a wait that keeps it listed.

Every decision then has one meaning, whoever takes it:

| Decision | Meaning |
| --- | --- |
| Continue | the same run goes on from its step, spending nothing |
| Repair | the same run goes back to its developer with stated attempts |
| Rerun | a fresh run of the item from the current target branch |
| Finish the merge | complete the steps after a recorded or possible integration |
| Wait | a follow-up, which either takes the stop off the list or keeps it listed |
| Give the item back | retire the run with its change kept, release the item, note the stop |
| Ask the Lead Product Manager | a question recorded on the run, with the stop it concerns |

The release of what a finished run still holds stays as the one act that is not a decision on a stop.

### 3. Tracker progress fields are display only

An item's status of in progress and its assignee stay written, because people read them in the tracker. No reader decides anything from them:

- not the scheduler;
- not the readiness check;
- not the health observation;
- not a role's survey;
- not the claim audit.

They decide from the run records and the reservation, as point 1 of forward progress works out each item's state.

The harness writes the copy when it claims an item, and clears it on every way a run ends, as yoyodyne-819 builds. A difference between the copy and the run records is shown by the health observation as a problem the harness owns, and the harness writes the copy again. It is never treated as a state of the item.

### 4. Each store has one writer

Every record in the table above has one writer, or names each writer and why. No record holds a copy of what another record already holds, except the tracker's display fields under point 3.

The small records in the run state package, and the records known only by file name, are each folded into one of three places, or kept with a stated reason:

- the run record, if it describes one run;
- the follow-up store, if it describes something waiting;
- the pass record, if it describes a pass.

A record that holds only a copy of another is removed, and its readers read the original.

### 5. Waits inside a run stay on the run

The waits taken while a run's worker is live are the boundary's own retries. They stay on the run record and are not follow-ups, because the run is running and its worker owns them. A wait like that whose worker is gone becomes a stop outside the work, by step 1 of stopped run recovery, and is decided like any stop.

Each wait that gives a developer slot back writes a follow-up when it gives it back:

- the dependency wait, whose check is that the item's dependencies have closed;
- the wait for the run's epic, whose check is that the item is in an open epic the operator named, or that epic mode is off;
- the wait on the reading guard hold, whose check is that no hold stands on the reviewer's provider;
- the wait to land, whose check is that the item has a run that landed on the target branch.

The item is then counted as waiting with a follow-up, and a wait that never ends comes back on its deadlines. The wait on the reading guard hold and the hold it waits on are the same cause, so they share one follow-up: the run's wait is the hold's follow-up as seen from that run, and nothing checks the cause twice.

## The order of folding

Each step folds one special case into the general mechanism and removes the special path. A step lands only when the general mechanism it relies on is built. The inventory goes first, because folding a hold nobody has listed cannot be checked.

1. **The inventory** of every hold and wait known only by file name: what each holds, who writes it, who reads it, and whether it folds or stays with a reason.
2. **The brake on new work:** tripping writes its follow-up; the pass list, the bound of blocked trial runs and her release map onto the follow-up as point 1 says. Needs pieces 1 to 4 of follow-ups.
3. **The hold for a cause outside the work:** any check of its own is removed in favour of the environment check in the check runner. Needs piece 2 of follow-ups. The launch settings hold and the reading guard hold go with it, since they check their cause the same way.
4. **The pause for an exhausted endpoint:** the pause writes its follow-up; the probe becomes how its check runs; the scheduler keeps no probe schedule of its own.
5. **The development manager's wait** becomes a follow-up; the sweep that reopens old waits is removed once none is left.
6. **The unresolved hold and the unknown result** become a wait that keeps the stop listed. The decision list loses its entry for an unresolved hold.
7. **The readiness check's hold** becomes parking.
8. **The tracker's display fields:** every reader moved off them, and the difference between copy and run records shown and repaired.
9. **Each hold the inventory found,** folded or kept with a reason, one a change.

## The test for any future fix

A new failure is handled through one of four existing lists:

- the recoverable failures of a boundary in recoverable and terminal failures;
- the stop causes of step 1 of stopped run recovery;
- the closed list of checks in follow-ups;
- the closed list of reasons a pull records for ready work it did not start, in forward progress.

A fix that adds an entry to one of those lists, in the design that owns the list and in the same decision, meets the test.

A fix that adds any of these needs an architect ruling before it is built, naming why none of the four lists fits:

- a store;
- a queue;
- a list on a surface;
- a schedule that checks something again;
- an overdue setting;
- a new decision;
- a wait that gives a developer slot back;
- a check of a hold's cause outside the follow-up check runner, such as an addition to that runner's list of checks that are not re-checks.

A reviewer refuses a change that adds one without that ruling.

This test did not hold between October 24 and December 4. Most of the holds known only by file name were added in that time, and so was the wait on the reading guard hold, and none came with a ruling. A rule in one design is delivered only to work that names that design; a change to the scheduler, a surface, the merge queue or a provider adapter can add its own wait while being correct in everything it set out to do.

Since December 4 the test itself is an invariant, [a change that adds a record of waiting work carries the architect's ruling first](../decisions/invariants/new-waiting-records-need-a-ruling.md), so it reaches every change, including one that never names this design. It needs no list of exceptions, which is why it could be recorded before the inventory.

The fuller rule is not yet an invariant:

> Nothing waits outside the follow-up store. Every record that holds work, an item, a run or intake back until something becomes true, and that outlives the process that wrote it, is a follow-up with an owner, a check from the closed list, and deadlines. The only exceptions are the retries a live run's worker takes at a boundary, the run record's own saved step, the operator's pause file, and the landing hold.

It is recorded once build piece 8 has listed every existing hold and wait, so that it can name every exception it allows. Recording it before then would have reviewers judging changes to waits nobody has listed. Until then this design and the reviewer's check hold it.

## Designs this changes

- **[Stopped runs](stopped-runs-design.md), which merged stopped run recovery:** step 3's list of decisions loses the unresolved hold, and the wait gains the choice of keeping the stop listed. Step 2 says a wait that keeps the stop listed takes nothing off the list, whoever recorded it. That revision has landed: [section 6](stopped-runs-design.md#6-step-3-the-decision) says such a wait replaces the unresolved hold, and [section 5](stopped-runs-design.md#5-step-2-the-development-managers-list) says it never takes the stop off the list.
- **[Fresh factory health and preserved run recovery](fresh-factory-health-and-preserved-run-recovery.md):**
  - the `run.recover` list loses the unresolved hold;
  - the hold on an unknown result is that wait;
  - `run.verify`'s expected state of an unresolved hold recorded becomes a wait recorded, naming whether it keeps the stop listed.
- **[Follow-ups](follow-ups.md):**
  - the brake's trip, the development manager's wait, the readiness check's parking and the reading guard hold join the acts that write a follow-up;
  - the follow-up record gains whether it keeps a stop listed;
  - the paced probe for an exhausted endpoint is named as how the check that a provider can be used again runs where there is no reset;
  - the closed list of checks gains, for the reading guard hold, that a reading session on the provider has started with the guard active.
- **[Stopped runs](stopped-runs-design.md), which merged recoverable and terminal failures:** unchanged; the brake's count and trial spacing stay in [section 4](stopped-runs-design.md#4-step-1-the-run-stops), which calls the brake the hold on new work.
- **[Forward progress](forward-progress.md):** unchanged; this design applies its states and its pull reasons.

## What is enforced in code

- A test lists every hold and wait in the inventory and fails where one can be in effect without an open follow-up, except the operator's pause file and the landing hold. It is the follow-ups test over every act that leaves something waiting, extended to the brake's trip, the endpoint pause, the development manager's wait, the dependency wait, the epic wait, the reading guard hold and the wait on it, the wait to land and the readiness check's parking.
- A test fails where any of the readers named in point 3 decides from an item's in progress status or assignee.
- A test fails where the closed list of decisions, the `run.recover` actions or the `run.verify` expected states disagree with one another.
- A test fails where a schedule outside the follow-up check runner checks a hold's cause again, and where the runner's list of checks that are not re-checks holds an entry for a hold's cause that this design has folded.

## Alternatives rejected

- **Keeping each hold's own check and folding only how they are shown.** One list on the surface would hide several schedules underneath, each of which can stop without anything noticing. That is the failure of the week before October 24.
- **A state machine stored for each item.** A stored state disagrees with the records it was copied from, as forward progress already rejects.
- **Removing the tracker's progress fields.** People read them in the tracker, and the tracker is the shared record between machines. They stay as a copy that nothing decides from.
- **Folding the waits a live run takes into follow-ups.** A live worker owns them and ends them within seconds or minutes. A follow-up for each would write constantly, and the run's own lease already makes them recoverable.
- **Keeping the unresolved hold as its own decision.** It names an owner, a next step and a time to look again, which is a follow-up. Two records for one meaning is the duplication this design removes.
- **Folding the landing hold into a follow-up.** No role in the harness could own it, and it already carries the deadline a follow-up would give it. A follow-up would be a second record of the same expiry.
- **Admitting the reading guard hold and its wait as exceptions.** A role owns the report it files, the hold has a cause that can be checked and deadlines, and the launch settings hold it copies is already due to fold. An exception would let the next hold copy it. They stay as built until the fold, and are listed as leftovers, not as exceptions.
- **Recording the invariant now.** It would have reviewers judge changes to holds nobody has listed, and its list of exceptions would be wrong the day it landed.
- **Making the test for future fixes a rule of this design only.** That was tried from October 24, and many new holds were added without a ruling. Only an invariant is delivered to work that does not name it.

## Build

These are the pieces; turning them into work items is the development manager's. Each removes a special path as well as moving it.

1. **The brake's follow-up:** tripping writes it with the trial run's landing as its check; her pass list, the bound of blocked trial runs and her release map onto it as point 1 says, and the special code for each is removed. Depends on pieces 1 to 4 of follow-ups.
2. **The check for a cause outside the work** checked against the check runner, and any loop of its own removed. The launch settings hold's and the reading guard hold's checks move into the runner the same way, and the runner's list of checks that are not re-checks loses the entries for them. Depends on piece 2 of follow-ups.
3. **The endpoint pause's follow-up:** the probe runs as its check, and the scheduler keeps no probe schedule. Depends on piece 2 of follow-ups, and on the fix holding dispatch for an exhausted endpoint (yoyodyne-ifd.435.10).
4. **The unresolved hold as a wait that keeps the stop listed,** across the decision list, `run.recover`, `run.verify` and the unknown result. Depends on piece 1 of follow-ups and slice 3 of stopped run recovery.
5. **The readiness check's hold as parking.** Depends on piece 3 of follow-ups.
6. **The dependency wait, the epic wait, the wait on the reading guard hold and the wait to land each write a follow-up.** Depends on piece 3 of follow-ups and piece 4 of forward progress.
7. **Readers off the tracker's progress fields,** the difference shown and repaired. Depends on yoyodyne-819.
8. **The inventory:** read each file named under holds and waits known only by file name, the hold for a cause outside the work, the two usage limit files, and the small records of the run state package; record for each what it holds, who writes and reads it, and whether it folds or stays with a stated reason. The result goes to the architect, who revises this design with it and then records the invariant. Depends on nothing, and goes first.
9. **The development manager's wait as a follow-up,** and the sweep that reopens old waits removed once none is left. Depends on piece 3 of follow-ups.
10. **Each hold piece 8 found,** folded or kept with its reason, one a change.
11. **The tests in the section on what is enforced.** Each goes in with the piece it covers.

Pieces 7 and 8 can start at once. Pieces 2 and 3 follow piece 2 of follow-ups, piece 1 follows piece 4, piece 10 follows piece 8, and the rest follow piece 3.

### What was found built

Read on December 30, 2026 at main 755d820826cd. The inventory above is as it stood on December 4 and was not read again. No test was run. Whoever turns a piece into work reads the code first and does not ask for finished work again.

Four places in the code write a follow-up: a hold on new work for a cause the harness recognises, the wait an unknown result leaves on a run, a missing link down to a child document, and work a role finished in its own conversation. The first two are part of this design.

- **Piece 1, the brake: not built.** Tripping writes no follow-up. The brake keeps its own record, its own schedule for trial runs and its own escalation (`internal/runstate/intakebrake.go`), and `execution.brake_probe_overdue_after` is still read.
- **Piece 2, a cause outside the work: partly built.** Three holds wait on a follow-up whose environment check the check runner runs: checks the machine could not start, where the harness recognises the cause; a lapsed provider login; and [low disk space](low-disk-space.md). Still missing:
  - where the harness does not recognise why the checks could not start, the session starts one run after its own interval to find out (`internal/orchestrator/nocheckran.go`);
  - a session with no check runner asks the provider about its login itself;
  - the launch settings hold and the reading guard hold write no follow-up, and keep their own ways of lifting.
- **Piece 3, the endpoint pause: not built.** The check that a provider can be used again is on the closed list, and nothing runs it.
- **Piece 4, the unresolved hold: partly built.**
  - Built: when the harness carries out a decision on a stopped run and cannot read back what it wrote, it leaves a follow-up owned by the development manager. That follow-up keeps the stop on her list, and the harness carries out nothing more on that run until the run's record reads again (`internal/runrecover/unknownwait.go`). A request sent from a conversation with an unknown result leaves none; the next request on that run settles it.
  - Built: the list of decisions on a stop has no entry for an unresolved hold. One recorded through `run.recover` on a stop is recorded as a wait that names no work item.
  - Not built: `run.recover` still offers the act of recording an unresolved hold, that act writes no follow-up, and `run.verify` still has it as an expected state.
- **Piece 5, the readiness check's hold: not built.** An item the check holds is an entry on the development manager's list, not a parked item.
- **Piece 6, the waits that give a slot back: not built.** None writes a follow-up. The code now has five: on the item's dependencies, on the item's epic, on the reading guard hold, on GitHub's checks of a pushed commit, and on GitHub being reachable again at the merge step.
- **Piece 7, the tracker's progress fields: partly built.**
  - Built: the scheduler's claim audit gives back an item marked in progress whose run has died, deciding from the run records that it has; and a clean-up the scheduler runs once clears the assignees that ended runs left.
  - Not built: readers still decide from the status. The scheduler chooses only among items marked open or blocked, and the claim audit looks only at items marked in progress.
- **Piece 8, the inventory: not built.** The code also has files for waits the inventory does not name, `conflictwait.go` and `machinewait.go` in `internal/runstate` among them, so piece 8 starts from a fresh listing and not only from the names above.
- **Piece 9, the development manager's wait: not built.** It is still a closed entry on her list, and the sweep that reopens waits that cannot end still runs.
- **Piece 10** follows piece 8 and has not begun.
- **Piece 11, the tests: partly built.** Tests in `internal/followup/checkrun/onlyrunner_test.go` fail where code outside the check runner runs a follow-up's check, or where the scheduler's package gains a new way of checking a hold's cause again. They allow the eleven that existed when the check runner landed, by name, and that list may only get shorter. The reading guard and launch settings entries are still on the separate list of checks that are not re-checks. The other tests were not looked for.

## What a reviewer can check

- No hold or wait that outlives its process exists without an open follow-up, except the operator's pause file and the landing hold.
- No schedule outside the follow-up check runner checks a hold's cause again, and nothing is added to that runner's list of checks that are not re-checks without an architect ruling.
- No reader decides anything from an item's in progress status or assignee.
- The decisions, `run.recover` actions and `run.verify` expected states are one list, and it has no entry for an unresolved hold.
- Each record in the stores table has one writer, or names each writer and why.
- A change that adds a store, queue, surface list, schedule that checks something again, overdue setting, decision or wait that gives a slot back carries an architect ruling naming why none of the four lists fits.
