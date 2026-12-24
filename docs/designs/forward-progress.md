---
id: forward-progress
kind: design
title: 'Forward progress: every admitted item moves or stops with an owner, slots fill when work and capacity exist, recovery ends, and the harness repairs within bounds when management cannot'
supports:
    - v1-goals
covers:
    - internal/readmodel
    - internal/health
    - internal/followup
    - internal/runrecover
    - internal/developerslot
    - internal/cli/schedule.go
    - internal/cli/status.go
checked_at: 00f7f47603a8faa7cb37ec7947a5052be9e03524
built: partly built
parent: status-and-factory-health
status: active
revision: 20
changed:
    action: amended
    by: architect
    at: 2026-12-24T03:45:29.512141Z
    reason: 'The merge queue reviewer returned the previous revision because a second landing of the harness''s own acts on a stop (yoyodyne-ifd.428.99.6.1, commit 2795744c) built what piece 7 said was missing. Piece 7 is rewritten from the code at commit 00f7f476: the acts run on each pull, her next pass lists them, and a recorded wait no longer uses the stop''s one act. Only this section changes.'
approved:
    policy: approvals.designs
    revision: 20
    by: harness
    at: 2026-12-24T03:45:29.512141Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6852, for document-6852.1 under the automatic approval policy
---
# Forward progress: every admitted item moves or stops with an owner, slots fill when work and capacity exist, recovery ends, and the harness repairs within bounds when management cannot

Part of: overview > status-and-factory-health

## What this is for

Serves the autonomy goal: the operator states intent and answers what only he can answer, and the line runs the rest. In the week before October 24 it did not. Ready work waited while developer slots stood empty:

- behind the hold on new work after the Xcode license was accepted, because nothing checked the hold's cause again;
- behind the brake on new work, waiting for a trial run nobody followed;
- behind confirmations nobody gave.

In each case every part was doing what it was built to do. Nothing said that an admitted item had stopped moving, and nothing acted when the role that should act could not.

The operator asked for a design that settles four things (yoyodyne-ifd.428.112):

1. every admitted item is always either moving or stopped with a named owner and a next step, and that is checked;
2. slots are filled whenever ready work and capacity exist;
3. recovery ends, rather than retrying the same failure, and the recovery machinery is sturdier than what it repairs;
4. a bounded repair path still works when the management roles are down or out of capacity.

This design settles each and names the build pieces. It adds no new store and no new list. It works out what already exists: run records, the follow-up store, the registry of waiting entries, the health observation and the recovery tool.

## What it rests on, and what was not read

Read whole at commit 4efea121, and read again at commit e1e232af for the revision of October 24, together with [fewer lifecycle states](fewer-lifecycle-states.md):

- stopped run recovery, since merged into [stopped runs](stopped-runs-design.md);
- [follow-ups](follow-ups.md);
- [fresh factory health and preserved run recovery](fresh-factory-health-and-preserved-run-recovery.md);
- [management and supervision](management-and-supervision.md);
- recoverable and terminal failures, since merged into [stopped runs](stopped-runs-design.md);
- capacity for heavy checks, since merged into [checks](checks-design.md#3-heavy-checks-how-many-run-at-once);
- the items for this design and for re-checking a hold whose cause a command can confirm (yoyodyne-ifd.432.25.19).

Not read:

- the scheduler's code, including how it selects work, the developer slots and their tags, and the brake on new work;
- the read model;
- the code of the recovery tool.

Where this design says how the build behaves today, it takes that from those designs and from tracker notes. A developer building a piece reads the code it changes first. Where the code does something this design does not account for, the piece stops and the architect is asked.

## Point 1: every admitted item has one state, and an item with none is a problem

### The states

Every open work item that is not a parent of open items has exactly one of the states below. The state is worked out from records each time it is read, and is never stored. A parent is counted through its children.

- **Running.** A run of the item has a live worker, by the one rule for identifying a worker in fresh factory health. Owner: the run's role.
- **Waiting for capacity.** The item is ready, nothing holds it, and it was not started at the last pull only because no place was free. A place is a developer slot whose provider can be used, or a permit for a heavy check. The state names which. Owner: nobody; the harness shows it and does nothing about it beyond starting the item when a place frees. An item waiting behind ready work of higher priority is in this state too, with the work ahead of it counted.
- **Waiting with a follow-up.** The item, or its stopped run, waits on something, and an open follow-up from [follow-ups](follow-ups.md) records it. That covers:
  - an item that depends on another item;
  - a parked item;
  - a run's dependency wait;
  - a wait the development manager decided on a stop;
  - a hold on new work;
  - a question to another role or to the operator.

  Owner: the follow-up's owner, with its check and deadlines.
- **Stopped.** A stop of its run is on the development manager's list, as step 2 of stopped run recovery says. That includes a stop carrying a wait that keeps the stop listed, which is the wait the harness records after a recovery act whose result it cannot tell, or on her behalf while she is unavailable under point 4. Owner: the development manager.
- **Waiting on its conversation.** The item is done by a role's conversation rather than a developer run. Owner: that role. The item gets a follow-up when it is admitted, with the check that the item is closed and deadlines from its priority, so it comes back to its owner like any other wait.

An item can look as though it fits two states, such as a stopped run whose stop has a wait recorded. The one that applies is the first of these that fits: stopped, then waiting with a follow-up, then running, then waiting for capacity. A wait the development manager decides takes the stop off her list under step 2 of stopped run recovery, so that item is waiting with a follow-up and not stopped. A wait that keeps the stop listed takes nothing off, so that item is stopped, and its follow-up is shown with the stop rather than as a second state.

### The check

The read model works out the state of every admitted item. The health observation reports an item that fits none of them as a problem: no recorded way forward, owned by the development manager. It names:

- the item, by title and identifier;
- its tracker status;
- the records that were read.

This check runs while the factory runs, not only in a test. A new kind of wait that some later change records outside the follow-up store, or a parked item that lost its follow-up, is found the next time anyone observes. A test cannot know about a kind of wait nobody has built yet.

The counts in each state are shown on `yoyo status` and on the dashboard, in that order, with the oldest entry of each.

## Point 2: slots fill whenever ready work and capacity exist

### Starting work when a place frees

The scheduler pulls new work on its regular interval, as today. It also pulls within one minute of any of these:

- a developer slot freeing;
- a permit for a heavy check freeing, where a ready item is waiting for it;
- a hold on new work being released;
- an item becoming ready, such as the item it depended on closing;
- a provider becoming usable again.

The pull itself is unchanged: the same order, which is the Lead Product Manager's to set, and the same checks before an item is started.

### Recording why ready work was not started

At every pull, the scheduler records, for each ready item it did not start, the one reason it did not. The reason is chosen from a closed list kept in the harness's code:

- no free slot;
- no free slot whose tag accepts the item;
- the slot's provider cannot be used;
- the hold on new work;
- the operator's pause, set by `yoyo pause`;
- the item is reserved by another run;
- the readiness check is holding it;
- a run of the item already exists;
- work of higher priority took the free places.

The record is kept with the pull, in the scheduler's own records, and the health observation reads the latest one. Nothing else is recorded for an item that was started.

Every reason that is a hold or a pause already has its follow-up under [follow-ups](follow-ups.md). A hold that keeps every slot empty counts as priority 0 there, whatever it is about, so its first deadline is one hour.

### An empty slot beside ready work is a defect

A developer slot whose provider can be used, left empty for ten minutes while at least one ready item it accepts was not started, is a problem: a slot empty beside ready work. That holds unless the recorded reason is a hold or a pause with an open follow-up. Where the latest pull recorded no reason, or recorded only a reason that does not apply to that slot, the harness files a reliability bug at priority 0, as the operating rule on reliability defects says. It files through the same intake as any filing, with its origin recorded as the harness. While that bug is open, a later occurrence is added to it as a note rather than filed again. The ten minutes is `execution.idle_slot_after`, which the development manager sets under section 6 of [portable agent configuration](portable-agent-configuration.md).

How the stall check that runs outside the scheduler learns when the scheduler last pulled, so it does not date a wait from when the scheduler's session started, is settled in [dating a stall from outside the scheduler](dating-a-stall-from-outside-the-scheduler.md).

### Capacity is counted where it is, and only there

- A slot whose provider cannot be used, by the pause on an exhausted provider endpoint (yoyodyne-ifd.435.10) or a login that has lapsed, is not a free slot. It is shown as a slot without capacity, and the items it would take are waiting for capacity, not neglected.
- A run waiting for a permit for a heavy check keeps its developer slot, as [the checks design's section on heavy checks](checks-design.md#3-heavy-checks-how-many-run-at-once) says, and is running rather than waiting for capacity, because its worker is live.
- **A run waiting only to land holds no developer slot.** That is a run whose change is approved and whose remaining steps are the landing and confirming its merge. Those steps are the harness's own under the target branch's landing lease, and a developer slot taken by them keeps a developer from new work while nothing is being developed. The slot is released when the run reaches that step, as a dependency wait releases it. The item stays reserved against a second run. If the run is sent back to its developer, by a conflict the developer can resolve or by checks before landing failing, it takes a slot again as a decided repair does. Under the [operating rule](../product/operating-rules.md) that work on a change a run has already written and kept goes first, any freed developer slot takes it, any dedicated slot included, ahead of fresh work of any priority.

### Landing is coordinated, and visible when it is not

One promotion per target branch and the merge queue, where it is switched on, decide the order changes land. This design adds only that an approved change that has waited more than one hour to land is shown on `yoyo status` and in the dashboard's section for what is broken, stalled, blocked or degraded. It shows what it waits behind and who owns that, so a landing that has stopped is never seen only as empty slots.

## Point 3: recovery ends

### What failed is recorded, so a repeat can be recognised

Step 1 of stopped run recovery already records the cause on every stop. Each stop now also records what failed, as four things together:

- the cause, from step 1's list;
- the step the run was at;
- the failing check, or the failing tests where they can be named with their files, or the kind of provider error;
- the item.

Two stops are the same failure when all four match. Nothing else, such as the time, the run, or the wording of an error message, enters the comparison, so a failure that recurs is recognised even when its output differs.

### The same act is not taken on the same failure again and again

- The recovery tool refuses a decision whose act was already carried out twice on the same failure of the same item. The refusal names the two earlier stops and the acts taken on them. The acts counted are continuing the same run, a repair, and a rerun, whether the development manager decided them or the harness took them on its own. The development manager then takes a different decision: another kind of act, giving the item back, a wait, or asking the Lead Product Manager.
- A rerun that stops with the same failure as the run it replaced shows the failure is not about that run. The second such rerun is refused by the rule above, and the item is given back or rewritten.
- The limits on repair attempts and on raising them stay as stopped run recovery sets them. This rule bounds how often one act can be taken on one failure inside those limits, so an item cannot spend its whole allowance on the same move.

### A continuation that gets nowhere is tried a bounded number of times, on every path

Decided December 7, 2026, for the fix to runs whose continuation is retried forever (yoyodyne-obeq).

The maintenance pass continues a run with no process on three paths: after a usage limit's wait has passed (`ContinueWaits` in `internal/orchestrator/reconcilewait.go`), when the merge queue hands an approved change back to be brought up to date with main (`ContinueUpdates` in `internal/orchestrator/queuedchecks.go`), and when pull request feedback asks for a repair (`internal/orchestrator/forgefeedback.go`). Each hands the run to the same pipeline continue.

- **What counts.** A continuation counts against the limit when it ends with no result written to the run, and also when the pipeline turns the run away before entering it, for example because a dependency was added after the run started. Both leave the record as it was, so without a count the next pass takes the run up again and the same thing happens.
- **One count, one owner.** The limit and what happens when it is reached are one piece of code that all three paths call, not a copy on each path. The count is kept on the run record, so it survives a restart and a second maintenance pass reads the same count. A continuation that does enter the run and records a result resets it.
- **When the limit is reached.** The run is stopped and handed to the development manager as a stopped run, with the reason in plain words: what the pass tried, how many times, and what the pipeline said. Its branch and worktree are kept. From then on it no longer counts as in flight, so ready work on the same files can start, and status names it as stopped and waiting on the development manager.
- **The number.** The fix chooses a small number and states it in one place. It is a limit held in code, not a setting.

A change that bounds one of the three paths and leaves the others unbounded does not meet the item's first acceptance criterion. Where the fix touches only one path, the reviewer refuses it, naming the paths left out.

### The same failure across items is one problem

The same failure, matching on everything but the item, on three or more items within twenty four hours is shown once as one problem. It names the items, the failing check or tests and the first time it was seen, and is owned by the development manager. While it is shown, the harness takes no act of its own under point 4 on a stop with that failure, because three items failing the same way is most likely the harness or the target branch, which no act on one run will mend. A failure that also fails on the base commit is already filed as a warning report under the section "3. A check that fails only in tests the change does not touch" of [stopped runs](stopped-runs-design.md), and is shown once, with that report beside it.

### Recovery is sturdier than what it repairs

These hold for every part that recovers runs: the list of stopped runs, the recovery tool, the follow-up checks, the hold's own re-checks, and the harness's own acts under point 4.

- **Carrying out needs no model.** Deciding a stop may need the development manager. Carrying the decision out, checking its effect with `run.verify`, running a follow-up's check and taking the harness's own acts never call a provider. They therefore keep working while a provider's usage limit is reached, as [management and supervision](management-and-supervision.md) already requires of detecting that nothing is running.
- **One bad record does not stop recovery.** A run record that cannot be read is listed as unreadable and the rest are read. A record the reading build does not fully understand is read with the unknown values marked, not refused. This is what the items on one unreadable run record not failing a listing (yoyodyne-6d1) and on run records read tolerantly (yoyodyne-d56) build.
- **A busy tracker is waited out, never charged.** A tracker read or write that times out inside a recovery act is retried within the tracker boundary's window under recoverable and terminal failures. A recovery act that could not finish because of it spends no rerun and no attempt, and is put back to be carried out, as the item on recoveries refused for a tracker timeout (yoyodyne-ifd.428.99.17) does once.
- **Recovery runs in the watch loop.** The recovery parts run as steps of the scheduler's watch loop, under the supervisor, as the dispatchers do. A recovery part that fails is restarted with that loop and, past its bound, shown as a degraded part of the harness, owned by the development manager. It never stops unrelated work from being started.
- **A failure of recovery is shown, not retried in a loop.** A recovery act whose result is unknown records a wait that keeps the stop listed, with the check that the run has been reloaded, as [stopped runs](stopped-runs-design.md) and [follow-ups](follow-ups.md) say. The stop stays on the development manager's list until she decides it. A follow-up check that cannot run three times in a row is shown as degraded, as [follow-ups](follow-ups.md) says.

## Point 4: the harness repairs within bounds when management cannot

### When the development manager counts as unavailable

The harness decides this from its own records, with no model. The development manager is unavailable while any of these is true:

- her pass is overdue, as the next paragraphs say;
- every provider endpoint her conversation may use cannot be used, by the provider's usage limit, an exhausted endpoint or a lapsed login;
- her last three passes, scheduled or started by an event, each ended without completing.

While epic mode is off, her pass is overdue when her scheduled pass has not completed for twice its scheduled interval, and for at least one hour.

While epic mode is on, the Lead Product Manager's, the development manager's and the architect's passes are started by events of the named epics rather than by the clock, so the time since the last pass says nothing about whether the role is answering. Their pass is then overdue when an event owed to the role, as the read model lists the events owed (`readmodel.EpicWakeEvents`), was recorded after the role's last completed pass and has waited twice the role's scheduled interval, and at least one hour, with no pass of the role completing since. The clock starts at the oldest such event. A role with no event owed to it is not overdue, however long ago its last pass was. A role whose task is turned off has no pass an event can start, so an event owed to it makes it overdue like any other. The program manager's passes stay on the clock while epic mode is on, so the program manager is read as when epic mode is off.

A role is available again when one of its passes completes, whether the clock or an event started it. Whether each role is unavailable, since when in the operator's local time with the zone named, and for which of the three reasons in plain words, is shown on `yoyo status`, on the dashboard, and by `health.observe`.

Two other readings were rejected. Counting from the last completed pass, as when epic mode is off, would mark a role unavailable whenever no event arrived for two intervals, and would let the harness act on the development manager's behalf while nothing was waiting on her. Dropping the overdue reason while epic mode is on would leave a role that never answers its events counted as available, because the three-pass reason only sees passes that start.

The same test applies to the other management roles and is shown for each. Only the development manager's unavailability lets the harness act on its own, because only her decisions keep runs moving. The Lead Product Manager's or the architect's unavailability leaves their follow-ups to lapse and escalate as [follow-ups](follow-ups.md) says.

### What the harness does on its own, and nothing else

While the development manager is unavailable, the harness takes these acts by fixed rules. Each is already on the recovery tool's closed list of actions. Stopped run recovery already lets the harness continue a run and confirm a merge by itself.

1. **Continue a run whose stop is outside the work, once the cause has demonstrably cleared.** That is a stop for:
   - a provider's usage limit, once its reset has passed;
   - a provider that could not be reached, or a session that ended after its retries, once a check of the provider succeeds;
   - a lapsed login, once the provider check succeeds;
   - a cause with an environment check the harness supplies under [follow-ups](follow-ups.md), once that check passes;
   - a restart onto a new build that the watch session could not pick up, once the new build is running.

   Never for a check stopped by its time limit whose reruns are spent, for a failure that also fails on the base commit, for a merge the forge refused, or for any stop about the work.

   Every stop on the development manager's list belongs to a run that has ended, and the recovery tool's continue refuses a run that has ended (`DecisionsAccepted` in `internal/runstate/stopdecision.go`). The continue therefore accepts a run that has ended in one case only, and all of these must hold:
   - the harness is the one acting, under the rules in this point;
   - the run's stop is one of the kinds listed above;
   - the cause's check passed in the observation the act is bound to;
   - the run record still keeps its change and the step it stopped at.

   It is carried out as the harness's continue of a run whose AI session went silent is: the run resumes at the step on record, with its change, and no repair attempt is spent or granted. It goes through the one function that resumes a run. Where that function refuses, the harness takes no act and records a wait that keeps the stop listed for her. The development manager's own continue of a run that has ended stays refused: she repairs or reruns it, as now. Letting the harness repair instead was rejected, because a repair spends the item's attempts and is a judgment about the change.
2. **Release a hold whose follow-up check has passed,** as [follow-ups](follow-ups.md) already says. This is the hold re-check (yoyodyne-ifd.432.25.19), and it runs whether or not the development manager is available.
3. **Finish a merge** by step 8 of stopped run recovery, only for a run the recovery tool's decision to finish a merge already accepts (`finishMergeRefusal` in `internal/runstate/stopdecision.go`): a run that has ended whose change was approved and stopped short of its promotion, or one whose merge the forge accepted and then dropped. No other kind of run is added. The harness reads the target branch in the observation the act is bound to. Where the commit is there, it confirms the merge and completes the steps after it. Where the commit is not there, it never promotes the change or sends it to the forge again; it takes no further act and records a wait that keeps the stop listed for her. A run recorded as merged whose commit is not on the target branch is not finished by the harness: it reaches the development manager through the sweep that finds such runs.
4. **Release what a finished run with no worker still holds:** its developer slot, the item's claim or its file reservations, by the release action in fresh factory health.
5. **Record a wait that keeps the stop listed** on every other stop that reaches her list. Its follow-up names her, and its check is that the stop has left the list, which happens when she decides it, or when the harness continues the run under act 1 as the next paragraph says. So the stop is on her list with its deadlines the moment she is back.

**A stop act 1 could continue, whose cause has not cleared.** Such a stop gets both acts, in this order:

- The harness records the wait that keeps the stop listed at once, as act 5 says, so the stop has its deadlines from the start.
- While that wait stands and the development manager is still unavailable, the harness checks the cause again on each maintenance pass, with the check act 1 names for that kind of stop.
- Once that check passes, the harness continues the run under act 1, within the bounds below. The run resuming takes the stop off her list, and that is what answers the wait.
- Where the cause has not cleared when she is available again, the harness takes no further act on the stop. It is hers to decide, with its wait, like any other stop on her list.

Recording a wait that keeps the stop listed changes nothing about the run, so it is not the one act the bounds allow on a stop; the continue is. The same holds wherever this point says the harness takes no act and records such a wait.

Two other orders were rejected. Taking no act at all on such a stop leaves it with no deadlines while she is away, so if the cause never clears nothing brings it back to anyone. Counting the wait as the stop's one act means a usage limit that resets an hour later is never continued, which is the idle factory this point exists to end.

The harness never, on its own:

- repairs, reruns or gives an item back;
- raises a limit on attempts;
- asks the Lead Product Manager on her behalf;
- changes a priority or admits work;
- cancels a run;
- lifts a hold the development manager decided, except by its follow-up's check passing;
- lifts the operator's own pause.

Those are judgments, and they wait for the role whose judgment they are.

### The bounds

- At most one act of the harness's own on any stop.
- An automatic continue that stops again with the same failure is not continued automatically again. The second stop gets a wait that keeps the stop listed for the development manager.
- At most four automatic continues an hour across the product, set by `execution.harness_recovery_per_hour`, which the development manager sets under section 6 of portable agent configuration. Past it, further stops get a wait that keeps the stop listed.
- No act on a stop whose failure is shown as the same failure across items, as point 3 says.
- Every act goes through the recovery tool exactly as hers does. It is bound to an observation taken within fifteen minutes, with the run's expected state and the stop. It is recorded before and after with the harness as the one who acted and the reason "the development manager has been unavailable since" the time, and checked with `run.verify`. The hold on new work, the operator's pause and the pause for provider capacity apply to it as they apply to any act that starts a provider.

### Handing back

When the development manager's next pass completes, it opens with every act the harness took on its own since her last completed pass. For each it gives the stop, the act, the reason and the `run.verify` result. Stops that got a wait that keeps the stop listed are on her list as usual. She decides those stops as she would any other; the acts already taken are not undone, and a stop that came back after one is a new stop.

The Lead Product Manager's summary and the operator's regular summary show how long the development manager was unavailable and how many acts the harness took. Neither is asked anything about it. Where the development manager stays unavailable past four hours, the second deadline for anything holding every slot, the follow-ups she owns are put to the Lead Product Manager as [follow-ups](follow-ups.md) says. The Lead Product Manager can admit work on the failing conversation; she still does not decide stops.

## What each existing piece becomes

- **Stopped run recovery (yoyodyne-ifd.428.99):**
  - step 1 records what failed on each stop;
  - step 3 gains the refusal of a third use of the same act on the same failure;
  - step 5 gains the harness's automatic continue under point 4, within its bounds.

  Its rules, closed list of decisions and slices otherwise stand. Its revision for this design and for [fewer lifecycle states](fewer-lifecycle-states.md) has landed; it replaced the unresolved hold with a wait that keeps the stop listed.
- **The follow-up queue (yoyodyne-ifd.432.25.20)** is what gives every waiting state in point 1 an owner, a check and deadlines, including the wait that keeps a stop listed. Its first piece is a prerequisite for this design's first piece.
- **The hold re-check (yoyodyne-ifd.432.25.19)** is piece 2 of follow-ups, and act 2 under point 4. Nothing is added to it.
- **Fresh factory health:**
  - `health.observe` reports the state of every admitted item, the problem of an item in no state, a slot empty beside ready work, and whether each management role is unavailable;
  - `run.recover` accepts the harness as the one who acts, for the five acts of point 4 only;
  - `run.verify` is unchanged.

  Its revision for this design has landed.
- **Management and supervision:** unchanged. The harness's own acts run in the watch loop it already describes.
- **Capacity for heavy checks and recoverable and terminal failures:** unchanged; this design applies them.
- **[Fewer lifecycle states](fewer-lifecycle-states.md) (yoyodyne-ifd.428.113)** starts from the states in point 1, which are the whole set of ways an admitted item can stand, and this revision is the last change it asked of this design.

## What is enforced in code, and what is not an invariant

- A test builds an item in each state and checks that the read model gives it exactly that state. It also builds one in none, a parked item with no follow-up, and checks that the health observation reports it. It builds a stopped run with a wait that keeps the stop listed and checks that the item is stopped, and one with a wait the development manager decided and checks that it is waiting with a follow-up.
- A test fails where a pull leaves a ready item unstarted without recording a reason from the closed list.
- A test holds a slot with capacity empty beside a ready item it accepts for the configured time with no reason recorded, and checks that one bug is filed and that a second occurrence is added to it as a note.
- A test refuses a third use of the same act on the same failure of one item.
- A test makes the development manager unavailable and checks that the harness takes each of the five acts within their bounds and no other act. That includes one continue for one cleared stop, a wait that keeps the stop listed for a stop about the work, no act on a failure shown across items, and a wait that keeps the stop listed past four continues in an hour.
- A test runs the recovery parts with every provider refusing calls and checks that carrying out, `run.verify`, follow-up checks and the harness's own acts all still work.

No invariant is added. Every rule here goes through the read model, the scheduler's pull, the recovery tool or the follow-up store, and their tests hold it. Point 1's check is made while the factory runs, which catches a wait recorded somewhere none of them reaches.

## Alternatives rejected

- **Storing each item's state.** A stored state disagrees with the records it was copied from the first time one of them changes without it. That is how items sat in the tracker as in progress with no run.
- **Letting the harness repair or rerun when the development manager is unavailable.** A repair spends the item's allowance and a rerun discards a run's place, and both are judgments about the change. The harness can tell that a usage limit has reset. It cannot tell whether a failing check is worth another attempt.
- **Leaving everything to wait for the development manager.** The factory's week of empty slots was largely stops whose cause had already cleared. Waiting for a role that cannot run keeps the factory idle for the whole time she is down.
- **Asking the operator when the development manager is unavailable.** Nothing here is on his closed list. Routing routine recovery to him is what the autonomy goal refuses.
- **A watchdog that asks a model whether the factory is stuck.** It stops at a usage limit, exactly when it is needed, as management and supervision already rules out.
- **An unlimited number of the same act on the same failure inside the item's allowance.** That is the loop this design exists to end. Two is enough to rule out bad luck.
- **Keeping a developer slot for a run waiting to land.** No developer is working while the harness lands a change, and on a busy afternoon several slots sat empty this way while ready work waited.
- **Letting the harness record a wait that takes the stop off her list while she is unavailable.** The stop would leave her list with nobody deciding it, and act 5's check would pass the moment it was written.

## Build

These are the pieces; turning them into work items is the development manager's.

The points above say what this design asks for, and most of it is not built. Each piece below says what is built and what remains. The empty slot causes, the report of an empty slot, the release of a hold by a follow-up check, the recovery tool and the harness's continue of a silent run were read in the code at commit d09aba1e586b on November 23, 2026, after the list under "What it rests on, and what was not read" was written. Piece 7 was read in the code at commit 00f7f47603a8 on December 23, 2026. The rest is taken from the comparison of this design with the code at commit 848d86190, in [its second reading](../history/diagnoses/yoyodyne-ifd-437-84-2b.md), and was not read again. A developer building a piece still reads its code first.

1. **Each item's state, and the problem of an item in none.** The read model works out the state of every admitted item. `health.observe` reports an item in no state, with the counts on `yoyo status` and on the dashboard. Items done by a conversation get their follow-up when admitted. Depends on piece 1 of [follow-ups](follow-ups.md). Not built.
2. **Why ready work was not started.** The closed list of reasons, recorded at each pull, the problem of a slot empty beside ready work, and the bug filed or noted. Depends on nothing new. Built in part: the scheduler records one cause for an empty slot beside ready work, `yoyo status` and the health observation show it with its age and its owner, and it names items it passed over with why. Not built: a reason from the closed list for every ready item not started, `execution.idle_slot_after`, and the bug.
3. **Pulling when a place frees.** The pull within one minute of each event listed in point 2. Depends on nothing new. Built in part: a run of the session ending starts a pull at once. The comparison found nothing that does so for a hold being released, an item becoming ready or a provider becoming usable, and did not settle it.
4. **A run waiting only to land holds no developer slot,** and takes one again ahead of fresh work if sent back to its developer. The developer reads the scheduler first. If the build already releases the slot, this piece is the test alone. Depends on nothing new. Built in part: a run waiting on GitHub's checks, on a forge that cannot be reached, or in the merge queue holds no slot. A run at the landing step itself still holds one.
5. **What failed, recorded on each stop, and the limit on repeating an act.** The four things recorded, the refusal of a third use of the same act on the same failure, and the problem of the same failure across items. Depends on slices 1 and 3 of stopped run recovery. Not built. The program manager's count of stops by cause, side and step is a different thing: it names no item and no failing check, and nothing is refused by it.
6. **When a management role is unavailable.** Worked out from pass records and endpoint state, shown for each role. Depends on nothing new. Not built.
7. **The harness's own acts.** The five acts and their bounds, the recovery tool accepting the harness as the one who acts, every wait the harness records keeping the stop listed, and the hand back at the next completed pass. Depends on pieces 5 and 6, on slice 3 of fresh factory health, and on piece 2 of follow-ups. Built, by the harness's own acts on a stop (yoyodyne-ifd.428.99.6.1), apart from what is listed after this:
   - On every pull of the work session, where the development manager's latest pass did not complete or her last completed pass ended an hour or more ago, the harness takes a health observation. Only where that observation finds her unavailable does it look at the stops on her list (`HarnessActor` in `internal/orchestrator/harnessacts.go`).
   - For each stop on her list that she has not decided, it chooses at most one act (`runstate.ChooseHarnessAct` in `internal/runstate/harnessact.go`): act 1, act 3, or act 5. The bounds are built: no act on a failure shown on several items, one act on a stop with the wait not counted as that act, no second continue after the same failure, and at most `execution.harness_recovery_per_hour` continues in the hour across the product, four unless the project sets another number from 1 to 30.
   - Whether a stop's cause has cleared is read from the harness's own records (`HarnessCauses`): no usage limit or provider outage still standing, a check of the provider or of the environment recorded on the run's follow-ups that passed after the stop, or no copy of the harness left on an old build. A stop whose cause has not cleared gets the wait at once, and the cause is read again on later pulls.
   - Each act goes through the recovery tool with the harness named as the one acting and the time she became unavailable, bound to the observation, and is checked with `run.verify`. A continue is carried out as the harness's continue of a silent run is (`internal/orchestrator/stallcontinue.go`).
   - Her next pass opens with every act the harness took since her last completed pass (`health.HarnessActsSection`, `internal/cli/health.go`).

   Act 2 is built apart from this piece, by the scheduler, as "Where the code and the points above differ" says. Act 4 is not built: the recovery tool's release action refuses every request, as that list also says. Not read: whether the Lead Product Manager's summary and the operator's regular summary show how long the development manager was unavailable and how many acts the harness took, as "Handing back" asks. Pieces 5 and 6 were not read again: this piece brought its own reading of whether she is unavailable and its own limit on repeating an act after the same failure, which may have built part of them.
8. **The landing that has waited more than one hour,** shown with what it waits behind and who owns that. Depends on nothing new. Whether any of it is built was not established.

Pieces 2, 3, 4, 6 and 8 can start at once. Piece 1 waits on the follow-up store, and piece 5 on the stopped run recovery slices it names. Piece 7 is built.

### Where the code and the points above differ

These were decided on November 23, 2026. The list of causes was brought up to date with the code on December 19, 2026, after the fix to how the health check reads an empty developer slot (yoyodyne-ifd.428.178) landed. The last item was added on December 23, 2026.

- **Two lists, for two questions.** The code's causes answer why a slot is empty: a hold on new work, a rule keeping work out, a slot still counted as taken, no eligible item, a pull still running, a free slot the scheduler has not reported, and not known (`internal/ownership/emptyslot.go`). The closed list in point 2 answers why one item was not started. Both are kept, and neither replaces the other. Runs waiting on GitHub's checks are no longer a cause: such a run holds no developer slot, as piece 4 says, so naming it sent whoever read the cause after the wrong thing.
- **Which causes file the bug.** Once piece 2 is complete, the causes not known, a slot still counted as taken, a pull still running, and a free slot the scheduler has not reported file the bug after `execution.idle_slot_after`, because in each the pull's reasons do not account for that slot. A hold on new work, a rule keeping work out, and no eligible item do not, where the pull recorded a reason for each ready item that applies to the slot. A pull still running is shown only once the pull has run far longer than a pull takes, and that delay stays.
- **Continues the harness already makes.** The harness continues a run once itself when its AI session went silent or used its whole time. It also continues a check stage stopped by its time limit, within the limits for the checks and the review in section 2 of [stopped runs](stopped-runs-design.md). It does both whether or not the development manager is available. They stay: they are owed to the run and judge nothing. They are not acts under point 4, so they are not counted in its four an hour and do not go through the recovery tool. They do count as the one act of the harness's own on that stop, and toward the refusal of a third use of the same act on the same failure.
- **Act 2 is not a recovery tool action.** The scheduler runs the follow-up checks and releases the hold itself when the check passes, as fresh factory health says. The sentence in point 4 that counts every act as already on the recovery tool's list, and the bound that every act goes through it, are true of the other four only.
- **Act 4 has only a claim left to release.** A run that has ended holds no developer slot and no file reservation. What can remain is the item's claim, and giving that back is giving the item back, which the harness never does on its own. Piece 7 therefore builds no release act unless the code it reads shows something else a finished run still holds.
- **The cause is read again on each pull.** Point 4 says the harness checks a stop's cause again on each maintenance pass. The code reads it again on each pull of the work session, which runs at least as often, so that is kept and point 4 is read that way.

Built apart from any piece: an unreadable run record is listed as unreadable and the rest are read, as point 3 asks.

## What a reviewer can check

- Every admitted item that is not a parent shows exactly one state, and an item in none is reported with its owner.
- A stopped run with a wait that keeps the stop listed shows as stopped; one with a wait the development manager decided shows as waiting with a follow-up.
- No pull leaves a ready item unstarted without a recorded reason from the closed list.
- A slot with capacity left empty beside ready work it accepts, for the configured time with no reason, files one bug and notes repeats on it.
- A run waiting only to land holds no developer slot.
- No act is taken a third time on the same failure of the same item.
- While the development manager is unavailable, the harness takes only the five acts, at most one on any stop and at most the configured number of continues an hour, each bound, recorded and checked like hers, and none on a failure shown across items. Every wait it records keeps the stop listed.
- Every act the harness took on its own is shown at the start of her next completed pass.
- No recovery part calls a provider in order to carry out, check or take its own acts.
