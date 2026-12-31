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
    - internal/orchestrator/leasewait.go
checked_at: b3657a08e7493eb029c342dba755f37b8d65ee3f
built: partly built
parent: stopped-runs
status: active
revision: 16
changed:
    action: amended
    by: architect
    at: 2026-12-31T00:07:46.059622Z
    reason: 'yoyodyne-hczrn: the design read as if a wait the development manager decides already wrote a follow-up. Read against main b3657a08e, only the wait after an unknown result writes one, so her wait moves to Not built, naming the follow-ups design whose piece 3 carries it. The account of what is built now also names the closures the harness makes by itself when an entry''s question was answered elsewhere, which the short account in section 5 leaves out. No rule changes.'
approved:
    policy: approvals.designs
    revision: 16
    by: harness
    at: 2026-12-31T00:07:46.059622Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 225, for document-225.1 under the automatic approval policy
---
# Stopped runs

Part of: overview > stopped-runs

A developer run can stop before its change lands. This design states the decisions that apply to such a run: how the cause of a stop is decided, what the development manager may decide, and how the harness carries her decision out. Three designs under it hold the rest: which failures the harness waits out instead of stopping, how a stop reaches the development manager, and how her decision is recorded. For how the code does each of these today, read [the stopped runs part](../parts/stopped-runs.md).

It serves the autonomy goal: a stopped run should reach a decision and an effect without a person carrying it, and without a fix to one step undoing another. It serves the operator's standing rules that the harness never fails outright on anything that can recover, and that a run is never killed for a flaky network or a sleeping laptop.

## Where this came from, and what stays elsewhere

This design merges the stopped run recovery design of October 2026, the recoverable and terminal failures design of September 2026, and the recovery half of [fresh factory health and preserved-run recovery](fresh-factory-health-and-preserved-run-recovery.md), under merging the designs into one per subject (yoyodyne-lssw.3). Every rule they held that still applies is stated here or in a design under this one. The older designs are retired into the history folder once every link to them points here, and each names this one.

The documents pass listed five designs for this merge and left the list for the architect to confirm. Two of them are not merged, because they are about another subject and are built:

- [Stopping every process a run started](stopping-what-a-run-started.md) is about a run's leftover processes, not about a stop's decision. It stays under the developer runs part.
- [Clearing leftovers of finished work](clearing-leftovers-of-finished-work.md) is mostly about the dashboard's stalled list and maintenance tasks. It stays under the status and factory health part. Its one decision on the development manager's list, retiring a kept change on a closed item, is listed in step 3 here.

The health half of fresh factory health and preserved-run recovery stays in that design: the health observation, run inspection, how a worker is identified, accountable pass completion, and the prompt rules. That design is revised to point here for everything about the recovery tool.

Three designs this one applies are unchanged: [follow-ups](follow-ups.md), which keeps every wait; [forward progress](forward-progress.md), which says what the harness may do on its own while the development manager is unavailable; and [fewer lifecycle states](fewer-lifecycle-states.md), under which the unresolved hold becomes a wait that keeps the stop listed.

Three designs sit under this one and hold detail split out of it:

- [What is waited out](waiting-out-failures.md): which failures the harness waits out instead of stopping, what counts as an answer, the rerun of a check that fails only in tests the change does not touch, and the rerun of a check that failed because the machine could not start a program.
- [The development manager's list of stopped runs](stopped-runs-list.md): how the list is worked out from run records, with one entry for each stop.
- [Decisions on a stopped run](stopped-runs-decisions.md): how a decision is bound to the stop it answers and written on the run record, and how repairs are counted in attempts.

## What is built and what is not

Read in the code at main 84a8baf3, except where an entry says otherwise. The entries marked December 30 were read on December 30, 2026, at main 87eb52385, and the two about waits and about the harness's own closures at main b3657a08e. No test was run for any of these readings. What is built of the rules on waiting out failures is listed in [What is waited out](waiting-out-failures.md#what-is-built-and-what-is-not).

Built:

- The stop on the run record, its cause from a closed list, and the three classes of cause (`internal/runstate/stopcause.go`, `stopclass.go`).
- What failed, as four parts, on every stop (`internal/runstate/runstop.go`), compared by `runstate.SameFailure` on those parts alone; an older stop without them matches no other stop (yoyodyne-ifd.428.99.5.1).
- The refusal of a third continue, repair or rerun on the same failure of one item, counting acts by her and by the harness (`internal/runstate/sameact.go`).
- The hold on new work counting the causes section 4 lists and no other cause outside the work. A tracker write or catch up whose retries ran out, other than for a conflict, and an unrecognised stop reason charge no repair attempt (yoyodyne-ifd.428.99.35, yoyodyne-ifd.428.99.28).
- The cause for a check that failed because the machine could not start a program, and the waits and reruns that come before it (yoyodyne-6878g; December 30). The waits and reruns, and the stop once they are spent, are in `internal/orchestrator/machineshort.go`. The stop is outside the work, charges nothing, and is left out of the hold.
- Up to three attempts to bring level an approved change that conflicts when it lands, apart from its repair attempts (yoyodyne-ifd.429.298).
- Raising an item's limit on attempts: five by the development manager, five more by the Lead Product Manager, none past ten.
- The development manager's list worked out from run records (slice 2), and every decision and wait on a stop of a run with a run record written on that record (slice 3, `internal/runstate/stopdecisionrecord.go`).
- The harness's own closures of an entry whose question was answered elsewhere (December 30). Section 5 names a decision carried out, the harness taking the run on, and a wait. The harness also closes an entry when its item is closed, when a later run of the item holds an approved change or has landed one, when any later run of the item follows a cancelled run, and when a cancelled run has neither its branch nor its checkout left (`internal/orchestrator/triage.go`, `docketsupersededruns.go`, `docketnothingkept.go`). Each is recorded as the harness's closure, with its reason. [The development manager's list of stopped runs](stopped-runs-list.md) is the design that holds what takes an entry off the list.
- Reading the two old logs only for what a run record cannot say, as [the decisions design](stopped-runs-decisions.md#7-the-last-small-step) rules (yoyodyne-ifd.428.99.4.4; December 30). A stop the run record keeps is listed from the record, and its old line gives only when it was written, the item's counters as read then, and what the repository was found to hold (`internal/runstate/docketstops.go`).
- `run.recover` for continue, repair, rerun, finish the merge, wait, the unresolved hold and release. The hold is recorded as a wait that keeps the stop listed. A repair or rerun is recorded as her decision on the stop and carried out by the work session through `run.recover`, which is the only way any decision on the list is repaired or rerun.
- The follow-up for a wait after an unknown result (December 30). It is owned by the development manager and ends once the run's record has been read again (`internal/runrecover/unknownwait.go`).
- A rerun starting from the change the stopped run kept, where its branch remains (`liftOf` in `internal/orchestrator/rerun.go`; December 30).
- The harness's own continues, finished merges and holds while the development manager is unavailable, within `execution.harness_recovery_per_hour` (`internal/runstate/harnessact.go`, yoyodyne-ifd.428.99.6.1, yoyodyne-ifd.428.99.43).
- Settling a start failure whose cause has cleared (`cause-cleared`).

Not built:

- The follow-up for a wait the development manager decides (December 30). Sections 5 and 6 say that her decision to wait writes a follow-up in the same act, that it is refused without one, and that the wait lasts only while the follow-up is open and before its first deadline. Today her wait is recorded as a decision and writes no follow-up. It ends at a set time to look again, or when the work item it names closes. This is part of piece 3 of [the follow-ups design](follow-ups.md), so it has no build piece here.
- Giving the item back and asking the Lead Product Manager through `run.recover` (December 30). Each is refused as not yet built (`internal/runrecover/recover.go`); until then she asks with the ask block.
- Ending a flaky test's entry when a fix for it lands: nothing records a fix as being for a named test, so the entry ends only after seven quiet days.

## 1. Rules across every step

1. **One record.** Every step reads and writes the run record and the item's recovery budget, under the run lease. No step keeps a list, a counter or a decision of its own elsewhere. The one exception is a wait's follow-up, kept in the follow-up store, and named on the stop by its identifier.
2. **One way of deciding whether a run can resume.** One function over the run's saved state decides whether it can go on and from which step (yoyodyne-0rm). The watch session after a redeploy, `yoyo run` on an item, and carrying out a decision all call it.
3. **One unit of budget.** A repair grant and a repair attempt are counted in one unit, one attempt (yoyodyne-ifd.428.86). A rerun is counted apart, one for each stop.
4. **A cause is decided once,** when the run stops, and never changed later. A later stop of the same run is a new stop (yoyodyne-ifd.428.74).
5. **Nothing was judged when the cause is outside the work.** Such a stop charges no repair attempt and no review round, and the change is kept.
6. **Every act is recorded before it is taken and read back after,** as section 7 says, including an act the harness takes on its own.

## 2. What is waited out, and what is an answer

Every failure where the harness meets somebody else's system is one of three things: recoverable, and waited out; an answer, which goes at once to the party whose answer it is; or ambiguous, where the harness reads the state it would have changed before it asks again. [What is waited out, and what is an answer](waiting-out-failures.md#1-what-is-waited-out-and-what-is-an-answer) holds the rule, and widening what is recoverable is a change to that design.

### The boundaries

What is waited out at each boundary (the AI provider, the forge and the remote, the tracker, local Git, and the checks and the review), and for how long, is in [its boundaries section](waiting-out-failures.md#the-boundaries). What a retry may never do, and what a window that runs out produces, follow it there. A run stopped because such a window ran out is a stop outside the work, as section 4 lists.

## 3. A check that fails only in tests the change does not touch

Such a failure is run once more on the same commit before a repair attempt is spent, and then on the base commit if it fails again. The rule is [section 2 of What is waited out](waiting-out-failures.md#2-a-check-that-fails-only-in-tests-the-change-does-not-touch). Where those tests also fail on the base commit, the run stops outside the work, as section 4 lists.

A check that failed because the machine could not start a program has [a rule of its own](waiting-out-failures.md#a-check-that-failed-because-the-machine-could-not-start-a-program), ruled on December 28, 2026 (yoyodyne-6878g), in the same section: how such a failure is recognised, its waits and its reruns. What this design decides about it is the cause of the stop, in section 4.

## 4. Step 1: the run stops

The stop is written on the run record where the run is stopped, and by nothing that reads the record later. It carries the attempt number, the stop time, the step, the candidate commit, whether the change is kept, the evidence (the failing check's output, the reviewer's findings, the provider's last message), what failed, and one of three causes.

- **About the work:** a failing check, a repair verdict, a conflict on replay the developer can resolve, a review refusal. While repair attempts remain, the run goes straight back to its developer and is not listed; when they are spent it is listed. An approved change that conflicts with the target branch when it lands gets up to three attempts of its own to bring it level, one for each conflict, none counted against the repair attempts. That rule is this design's; how each attempt runs, in a fresh session while entries changing the same files are held, is section 4 of [the merge queue design](merge-queue-design.md#4-an-approved-change-that-no-longer-merges). A fourth conflict stops the run as about the work, with the change kept. `execution.integration_retries_before_reconciliation` limits replays that stop on the change itself; a stop past it is about the work (ruled October 27, 2026).
- **Outside the work:** a check stopped by its time limit once its reruns are spent; a check that failed because the machine was short of processes or memory and could not start a program, once its fifteen minutes of waits or its three reruns are spent (ruled December 28, 2026, yoyodyne-6878g); a provider's usage limit; the provider ending a session, or a session silent too long, once its reissues and window are spent; an unusable provider account, such as a lapsed login; the operator or the development manager stopping the run; a redeploy the watch session could not pick up again; no configured check ran; the reviewer's session running out of budget before a verdict; an approved change that lost the race to merge five counted times, where a lost race whose replay onto the newer target branch applied cleanly and passed its checks is not counted (yoyodyne-ifd.429.96); a merge the forge refused for a reason not about the change (yoyodyne-doa); the forge's two hours of retries running out; a tracker write whose retries ran out; catching up with the target branch whose retries ran out for a reason other than a conflict (ruled November 21, 2026); failing tests the change did not touch that also fail on the base commit. Listed at once.
- **Uncertain:** the run may have merged and nothing said so. Listed at once, and only finishing the merge may act on it.

In two cases a check that could not start a program is still about the work: an ordinary failing check, handed to the developer with the reason.

- **The check filled the machine itself.** It held more than half of the user's processes when the machine ran short of them. The developer is given the number.
- **The harness stopped the check** because its run held too many processes, as [the design for one run using up the machine's processes](stopping-a-runaway-command.md) says (yoyodyne-2hhyz). The developer is told which command was stopped, how many processes it held, and the limit.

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

The list is worked out from run records each time it is read, and writes nothing. Each entry is one stop, named by product, run, attempt and stop time. An entry leaves the list only when one of these is recorded for that same stop: a decision carried out and checked; the harness taking the run on; or a wait the development manager decided that takes the stop off the list, while its follow-up is open and before its first deadline.

[The development manager's list of stopped runs](stopped-runs-list.md) holds this step whole: what an entry shows, how the list finds each stop from the run index, the kinds of entry that stay in the two older logs, and what the list must never do.

## 6. Step 3: the decision

The development manager reads the entry, the run as `run.inspect` reports it, the recovery budget, what failed on this and the item's earlier stops, and a fresh health observation. She records one decision on the run record, bound to the stop and to the run's saved status and step as she saw them, with her reason. The decisions are a closed list:

- **Continue** the same run from the step it stopped at, spending nothing.
- **Repair:** the same run goes back to its developer with a stated number of attempts.
- **Rerun:** a fresh run of the item, from the change the stopped run kept where its branch remains, and from the current target branch where it does not. Section 8 says how.
- **Finish the merge** after a recorded or possible integration.
- **Wait,** naming its check from the closed list of follow-ups and whether it takes the stop off the list or keeps it listed. The decision writes the follow-up in the same act and is refused without it, naming the missing field. A wait that keeps the stop listed is what she records where nothing can act yet; it replaces the unresolved hold.
- **Give the item back:** the run is retired with its change kept, the claim and slot released, and the item returns to the queue with the stop named in a note.
- **Ask the Lead Product Manager,** when the decision needs a priority or scope she owns.
- **Retire a kept change on a closed item,** as [clearing leftovers of finished work](clearing-leftovers-of-finished-work.md) says.
- **Settle a start failure whose cause has cleared** (`cause-cleared`), on an entry for a run that died before it took its item or an attempt that never became a run, as below.

A grant is taken from the budget when the decision is recorded; a decision asking for more is refused, naming what is left. Only the development manager decides. The harness's own acts while she is unavailable are not decisions and never include a repair, a rerun or giving an item back.

**The same act on the same failure.** A continue, repair or rerun is refused where that act has already been carried out twice on the same failure of the same item, counting acts by her and by the harness. The refusal names the two earlier stops; she then takes another kind of decision.

**Raising an item's limit on attempts.** Ruled on October 22, 2026 (yoyodyne-ifd.432.25.12) and built (yoyodyne-ifd.432.25.13). The development manager may raise an item's limit five times, each with her reason. After that she asks the Lead Product Manager, naming the attempts, the item's cost so far and why another raise would succeed; she may grant up to five more, one at a time, or refuse. After ten in all no role raises it again: the item is rewritten, split or closed. The operator is told afterwards in his summary, never asked, and may still use `yoyo triage override` himself as an override.

**A start failure whose cause has cleared** (ruled December 20, 2026, for piece 5, yoyodyne-ifd.428.99.3.5, on the question run 8678ef92 raised, read at main 26ac453e in `internal/runstate/triagedecision.go`, `internal/chat/triage.go`, `internal/triage/triage.go` and `internal/orchestrator/docketredispatch.go`). Built; its tests are in the code. A run that died before it took its item, and an attempt that never became a run, kept no change and hold nothing: the item was never taken. Before this, no decision settled such an entry for good without using something up. A wait lapses and the entry comes back; a rerun uses up the item's rerun and has the harness start a run ahead of the ordinary pull; and the harness settles an attempt by itself only once its item has run again, so until then the entry was put to her on every pass. Start failures came back to her about eight times a day this way.

1. **The decision.** The development manager's decisions gain a twelfth, `cause-cleared`, declared beside the other eleven in `internal/runstate/triagedecision.go` and listed in `TriageDecisionVocabulary`. Her reason says what the cause was and why she judges it cleared; the harness does not check that judgment, as it does not check the reason for a wait.
2. **What it answers.** It answers an entry for a run that died before it took its item (`unstarted_run`) and an attempt that never became a run (`unstarted_attempt`), and nothing else. On the attempt it is one of the decisions that name no run, beside wait and escalate. On any other kind of entry it is refused, naming the two kinds it answers. On a run that died before it took its item it is refused where that run's record says a change was kept, or where the run still holds the item's claim or a developer slot, naming what it holds, so she takes the decision that deals with that instead.
3. **What it does.** It uses up nothing from the item's limits and is not written to the item's record of what triage spent and decided, because nothing carries it out. Nothing is started and nothing is released. Its whole record is the decision on the list and a note on the item in plain words, such as "Triaged: its start failure's cause has cleared; the item waits for its ordinary turn". It settles the entry for good: it does not lapse and the harness does not look at it again. The item is then picked up in its ordinary turn, in pull order, which is the Lead Product Manager's.
4. **A later start failure.** A start failure of the same item after the decision is a new entry. A run that dies before taking its item is a new run with its own key. An attempt that fails the same way again carries the same key, and is listed again because it is recorded after the decision that settled that key (`DocketStore.RecordOnce`). Every recurrence is listed, so a cause she judged cleared that has not cleared comes back to her on the next failure, and she then decides again.
5. **What the harness still does on its own.** It still settles an attempt once its item has been started again, and an older run that died before taking its item once a later run of the item has had its change approved. Neither changes.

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

**Rerun.** A fresh run of the item on a new branch.

- **What it starts from.** Where the stopped run's branch is still there, the fresh run starts from the change that run kept, brought onto the target branch as it now stands. A conflict with the target branch does not drop the change: it is left for the developer to resolve. Where no kept branch remains, the run starts from the target branch. So does the rerun of a run whose change already landed with environments still to be checked, because the change is there already. An ordinary fresh start of an item whose last run kept its change also begins from that change, and [a decision of its own](../decisions/fresh-start-from-a-kept-change.md) says what its developer is told.
- **What becomes of the stopped run.** It is retired, and its branch is kept until the rerun lands or is retired.
- **When it is spent.** A rerun is spent only when the fresh run holds the item; one that loses its claim first is given back on the record (yoyodyne-ifd.428.53), and a spent rerun is given back only by a recorded decision (yoyodyne-ifd.428.41).
- **A change that may have landed.** For a run recorded as merged, or that failed while merging, the harness reads whether its commit is on the target branch: if it is, the rerun is refused and the decision is finishing the merge; if not, the disagreement is written on the run and the rerun goes ahead.

Never beside a live worker of the item, and never by the harness on its own.

**Finish the merge.** Under the promotion lease and within its fifteen minutes: confirm the merge by finding the commit on the target branch, delete the branch, close the item, and bring the local target branch up to date. A merge refused for a reason not about the change keeps its record, so trying again needs no fresh run. An approved change something outside the work stopped on its way is taken up again at that step with its approval, charging nothing, at most sixteen times for one run. When the merge is confirmed, the harness records that it has taken the run on, which closes the stop and replaces any earlier wait. Never starts development afresh, asks the forge twice for one merge, or forces a branch.

## Build pieces not yet built

Each piece carries a test that walks its step from the stop to the checked outcome in a test home. Turning them into work items is the development manager's. The sizes are estimates of changed lines, code and tests together. The pieces for waiting out failures are in [What is waited out](waiting-out-failures.md#build-pieces-not-yet-built).

1. **Giving the item back and asking the Lead Product Manager through `run.recover`,** each carried out and checked with `run.verify` as section 7 says, in place of today's refusal as not yet built. About 400 to 500 lines.
2. **Ending a flaky test's entry when its fix lands,** once something records a fix as being for a named test, which needs its own ruling first. About 300 lines.

## Rejected

- Fixing each step as its bug arrived: that made the chains of fixes this design ends.
- A recovery store beside the run records, or keeping the two logs as a copy: a second account disagrees with the first.
- Keeping the development manager's decisions and `run.recover` apart: two carriers let one skip what the other checks.
- Letting a wait outrank what the harness already did to the run.
- Charging an unrecognised stop as about the work: nothing judged the change.
- A fourth cause for the harness's own failures: what failed already carries the difference the hold needs.
- Keeping a dead process or the harness's own failures out of the hold: a harness that keeps failing would never be held.
- Counting tests that also fail on the base commit, an unusable account, or a machine that could not start a program toward the hold: the first and the last stop changes that caused nothing, and the second holds the same work twice.
- One attempt for a conflict at landing, or attempts without limit (ruled November 25, 2026, yoyodyne-32of.2).
- Leaving raises past five to the operator: a judgment of an item's worth is the roles', and he already sees its cost.
- Starting every rerun from the target branch: it throws away a finished change that stopped only on something outside the work, and has it written again.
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
- A rerun is counted only when the fresh run holds the item, and it starts from the kept change where that change's branch remains.
- What is waited out, the reruns of a failed check, and leases held through an outage are checked against [What is waited out](waiting-out-failures.md#how-a-reviewer-checks-it).
- The merge candidate is still checked in full before it lands.
