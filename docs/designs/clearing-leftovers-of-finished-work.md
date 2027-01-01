---
id: clearing-leftovers-of-finished-work
kind: design
title: 'Clearing leftovers of finished work: kept changes on closed items, maintenance tasks that keep failing, and what the dashboard calls a stall'
supports:
    - v1-goals
covers:
    - internal/orchestrator/closeditems.go
    - internal/orchestrator/maintenancetasks.go
    - internal/runstate/maintenancetasks.go
    - internal/readmodel/problems.go
    - internal/readmodel/maintenancetasks.go
checked_at: 118d98d1d863a56396162610b3e7f92594f53fca
built: built
parent: status-and-factory-health
status: active
revision: 6
changed:
    action: amended
    by: architect
    at: 2027-01-01T07:35:50.124361Z
    reason: The section said the maintenance pass closes the pull request of every weekly header landing that ended without landing. At 118d98d1d, closedItemCandidate skips a run with a merge queue record, so one handed back by the queue is closed only when it is retired. This also separates closing from retiring, which the contradiction with design-document-upkeep turned on.
approved:
    policy: approvals.designs
    revision: 6
    by: harness
    at: 2027-01-01T07:35:50.124361Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 195, for document-195.1 under the automatic approval policy
---
# Clearing leftovers of finished work

Part of: overview > status-and-factory-health

## What this is for

On December 2, 2026, at about 13:45 PST, the dashboard showed 54 entries under its stalled heading while the factory was landing work normally, and the operator asked for the bug to be fixed. His assistant found that all 54 were leftovers of finished work from August 19 to November 23, as recorded on the ruling item (yoyodyne-7750):

- 46 on the development manager's list for items already closed: 28 "run not finished", where the pull request was kept open; 17 "merge stuck", where the forge dropped a queued merge; and 1 "merge waiting".
- 8 maintenance tasks the harness tries again on every maintenance pass. Each fails the same way every time, reaches nobody, and together they take most of each idle pass.

New entries have nearly stopped since earlier fixes landed between November 18 and 22. What is missing is a way to clear them. This design rules three things: how a kept change on a closed item is cleared, what happens to a maintenance task that fails the same way pass after pass, and how the dashboard tells leftovers apart from work that is genuinely not moving.

It serves the goal that development runs nearly autonomously: today only a person acting on the forge clears these entries. It is held to the plain language goal, because a heading that called months old leftovers a stall read to the operator as an alarm.

## What the development manager can do today

When this was ruled, the operator's assistant read the situation this way:

- none of the development manager's decisions closed a pull request;
- a repair or a fresh run on a closed item is refused by design;
- an entry cleared only when its pull request was closed, merged or replaced on the forge.

The first build piece, clearing kept changes on closed items (yoyodyne-aau3), checked that reading against the code and found it correct. It added the one decision the development manager lacked: retiring a kept change, recorded on the run. The harness carries it out as section 1 says. That piece's code is in the orchestrator's closed items file.

The harness could already close a pull request on the development manager's decision in one case. When she retires a document run held because the target branch's copy changed, the harness closes the run's pull request and lands nothing ([the artifact contract](artifact-contract.md#how-a-document-reaches-the-repository), point 6). The retire decision closes a pull request the same way.

## 1. Clearing a kept change on a closed item

A kept change on a closed item can never land: its item is closed, and nothing starts a run on a closed item. Clearing it means three things, all done by the harness and never by an agent:

- Its pull request is closed on the forge, with a comment saying why and naming what replaced it, where something did.
- Its branch is kept, so nothing written is lost.
- The item and the run each record what was cleared, when, by whom, and which branch keeps the change.

The entry for the kept change clears once the pull request is closed. If the pull request is found already merged or closed on the forge, the entry clears with nothing else to do. The entry asks nothing of any role: a kept change is a wait the harness is already carrying out, not a decision waiting for the development manager.

**Who clears it.** The first of these that applies:

1. **The harness, when the closing names a replacement.** Where the item's closing names a commit on the target branch, or another item that has landed, the harness clears the kept change at its next maintenance pass.
2. **The harness, after a week.** Where the item has been closed for more than seven days and no run is going on it, the harness clears the kept change at its next maintenance pass.
3. **The development manager, sooner, if she chooses.** She may record one decision on the run, retire the kept change, which the harness carries out as above. It is never needed: she takes it only when she can see the change is not wanted before the week is out. The harness reads a standing decision of hers as it reads any other, so one that has expired no longer counts.

The harness clears after a week without asking anyone for three reasons. A change abandoned for a week is not going to be finished by waiting. The branch keeps it. And asking a role to approve each one would be the routine approval the autonomy goal removes. The 46 entries on the list today are all older than a week, so the first maintenance pass after this lands clears them, and each item records its own.

**Restarts.** The harness records the decision before it acts. A pass stopped partway leaves the pull request open with the decision recorded, and the next pass closes it. Closing a pull request that is already closed does nothing.

**Reopening.** Reopening the item does not reopen the pull request. The record on the item names the kept branch, so whoever takes the item next can start from it.

**A weekly header landing that ended is not a kept change.** The weekly header landing is the harness's own run that brings document headers up to date, and it has no work item. Once one has ended without landing, nothing can land it, because its run is never run again. A landing made again, in the same week or the next, is always a new run ([the scheduled run within a weekly budget](design-document-upkeep.md#5-the-scheduled-run-within-a-weekly-budget)). So, for an ended landing that never joined the merge queue, the same step closes its pull request at the first maintenance pass after it ended, without waiting a week and whether or not the development manager has decided its stop, with a comment naming the week and saying every header stays as it was. It deletes the run's branch and removes its checkout, and records the close on the run. Nothing is noted in the tracker, because there is no item. Deleting this branch loses nothing, unlike a kept change: the next landing, whether it is made again the same day or comes the next week, works the header moves out again from the start. A header landing still going, one that succeeded, and one whose change was promoted are left alone. This is in `endedHeaderLanding` in the orchestrator's closed items file. Closing the pull request here does not retire the run.

**One that joined the merge queue is left to retirement.** The maintenance step skips any run with a merge queue record, and a hand-back does not clear that record. So a header landing the queue handed back keeps its pull request until the run is retired. Retiring closes the pull request, deletes the branch and removes the checkout. The next try that week does it before it is worked out, the next week's landing does it for one still stopped, and the development manager may do it sooner ([a stopped header landing's run is never run again](design-document-upkeep.md#a-stopped-header-landings-run-is-never-run-again)).

**The entry's guidance.** The text an entry shows names the way it will clear: when the harness will clear it, and that she can clear it sooner with the retire decision. It no longer tells anyone to close the pull request on the forge.

**Epic mode.** Clearing starts no run and calls no model. It is therefore not one of the starts epic mode decides, and it runs while epic mode is on.

## 2. A maintenance task that fails the same way pass after pass

The harness keeps a count for each maintenance task, in its state folder: how many passes in a row the task has failed with the same failure. A failure counts as the same when the task and the kind of error are the same. A different error starts the count again, a success clears it, and the count survives a restart.

- **Handed on after three passes in a row with the same failure.** The harness files one report at warning to the development manager. It names the task, what the task is for, the failure, and when it first failed. The harness then stops trying the task on every pass.
- **Tried again once a day.** A task that was handed on is tried once a day, and at once when something it depends on changes: its item is reopened or closed, its run changes state, or the harness moves to a new build. A success clears it and says so on the report's item. Another failure the same way adds nothing new.
- **Decided by the development manager.** For each task she chooses to try again now, or to stop trying it, with a reason the harness records. A task she stops is never tried again, and its entry clears.
- **Checked before it is tried.** The harness first checks whether what the task was for is already done, such as a checkout folder whose pull request is merged on the forge, and clears it without trying.

The threshold is three passes, not one, because a single failure is often a slow tracker or forge that recovers by itself. It is not ten, because today these tasks take most of each pass's time.

## 3. What the dashboard calls a stall

The dashboard's stalled section, and status, list only entries on open items or on runs still going: work that should be moving and is not. The section's heading says that in plain words.

Leftovers of finished work are listed in a section of their own below it:

- It is closed by default, and its heading says these are leftovers of finished work and gives their number.
- Each entry says who clears it and when: the harness at its next pass, the harness once the item has been closed a week, or the development manager's decision.
- Maintenance tasks that were handed on are listed there too, as the development manager's.

A leftover is never counted in the stalled number, and every state is a word as well as a colour.

## Alternatives rejected

- **Leaving clearing to the development manager alone.** Each of the 46 entries would be a decision for her with only one answer, which is routine approval.
- **Clearing as soon as an item closes.** An item closed in error would lose its pull request before anyone noticed. A week leaves time, and the branch is kept either way.
- **Deleting the branch.** It is the only copy of work somebody paid for.
- **Handing failing tasks to the operator.** None of them needs anything only a person holds.
- **Hiding leftovers from the dashboard.** They are real records. They need a name that says what they are, not to disappear.

## Build pieces

Sizes are changed lines of code and tests together.

1. **Clearing kept changes on closed items (yoyodyne-aau3).** About 500 lines. It covers:
   - checking the reading above against the code;
   - the retire decision;
   - the harness clearing where the closing names a replacement, and after a week;
   - the records on the item and the run;
   - the entry's guidance.

   Tests cover run not finished, merge stuck, merge waiting, a closing that names its replacement, a pull request already merged, and a pass stopped after the decision was recorded.
2. **Handing on failing maintenance tasks, and the dashboard's sections (yoyodyne-975f).** About 500 lines, and independent of piece 1. It covers:
   - the count, and the report after three failures;
   - the daily try, and the development manager's two decisions;
   - the check that a task is already done;
   - the two dashboard sections, and status.

   Tests cover the hand off, the end of retries on every pass, and the headings.

## What a reviewer can check

- A closed item whose closing names a landed item has its pull request closed and its branch kept at the next maintenance pass, with a record on both the item and the run.
- A kept change on an item closed eight days ago is cleared the same way. One on an item closed two days ago is not, unless the development manager retires it.
- No agent pushes, merges or closes anything: the harness closes the pull request.
- A maintenance task that fails the same way three passes in a row produces one report to the development manager, and is not tried on the fourth pass.
- The stalled number on the dashboard and on status counts no entry on a closed item.
