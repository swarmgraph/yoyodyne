---
id: documents-and-code-in-one-merge-queue
kind: decision
title: Documents and code stay in one merge queue, the ruled order is finished first, and GitHub's merge queue waits on measured waits
supports:
    - milestone-goals
covers:
    - internal/orchestrator/mergequeueorder.go
    - internal/orchestrator/mergequeuedocumentbatch.go
checked_at: 6cecdb594a4b884712041a010a130ee4a0dc781f
built: built
parent: merge-queue
status: active
revision: 6
changed:
    action: amended
    by: architect
    at: 2026-12-31T06:03:28.150865Z
    reason: 'It said a document never starts ahead of any code already waiting and no longer takes turns with code, which contradicts the merge queue description and the code at 6cecdb594a4b: only code admitted before a document holds it back, and after a document lands waiting ordinary code goes next. No ruling about the queue changes.'
approved:
    policy: approvals.designs
    revision: 6
    by: harness
    at: 2026-12-31T06:03:28.150865Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 161, for document-161.1 under the automatic approval policy
---
# Documents and code in one merge queue, and GitHub's merge queue

Part of: overview > merge-queue

Ruled by the architect on November 22, 2026, at the operator's request through his assistant at 2:30 PM PST, on two questions he asked after saying the merge queue seemed a bottleneck. It serves the milestone goal of a week in which no hour passes with ready work waiting, and the goal of integrating successful work automatically. [The merge queue design](../designs/merge-queue-design.md) states the order this record rules, in its section [3. The order the queue takes entries in](../designs/merge-queue-design.md#3-the-order-the-queue-takes-entries-in), and names this record as one it applies unchanged.

## What was found

Figures from the operator's assistant, read from the queue's own records from November 19 to 22:

- code: 93 landed and 32 handed back; median wait 2.5 hours, a quarter of entries over 8.4 hours, longest 9.3 hours; 21 to 31 code landings a day;
- documents: 123 landed, 57% of all landings; median wait 1.0 hour; 5% handed back;
- on November 22 from 12:05 to 2:24 PM PST the queue landed 7 documents and 2 priority 0 fixes, and no priority 1 code; 18 code entries and 7 documents were waiting.

Read at main 7d182b7d1: the order code and the design. Read at 2:32 PM PST: the item for the queue order fix (yoyodyne-ifd.429.266) as the tracker held it.

The order running then was not the order the design ruled. The code took an entry by age only after eight hours, put every document ahead of code that was not priority 0, put the architect's oldest document beside priority 0 code, and landed each document as a candidate of its own. Landing documents together was not built.

So the eight hour wait for priority 1 code came mostly from the order not yet built, not from the queue itself.

## Decision 1: documents stay in the one queue

Documents and code keep landing through one queue on main. What changes is how much a document costs code: waiting documents land together, and a document never starts ahead of code already waiting (decision 2).

Why not a separate line, or landing a document with no combined candidate:

- there is one main. Every landing moves it, and under the rule for a moved main every code candidate already sent to GitHub is returned to draft and built again. A document landed by any other route moves main just the same, so it costs code as much as now, or more;
- two lines landing on one target would need two promotions at once, which [one promotion per target branch](invariants/one-promotion-per-target-branch.md) forbids;
- a document landed without a candidate built on main as it stands is never checked against main, so a link to a file or heading another change removed would land broken.

What changes the cost is the number of landings documents take, and when they take them. Landing up to eight together cuts the number by up to eight times, and starting them only where no code admitted before them is waiting means none of them delays a code landing that was already waiting.

## Decision 2: the backlog's order, and documents never ahead of code already waiting

The operator asked, if the queue stays, about documents ahead of all code that is not priority 0, with code taken by age only after eight hours. That is not kept: it is what held priority 1 code for eight hours.

The order this record first ruled began with four hours by age, then priority 0 code, then waiting documents together, never a document candidate twice in a row while ordinary code waits, then other code by priority. On November 27, 2026 the operator directed that the queue lands approved changes in the backlog's order: priority first, then placement, then approval time (yoyodyne-ifd.429.320). That day about six hours of approved changes were waiting, so nearly every entry had waited four hours or more and the age rule decided every choice: the queue landed oldest first, and the entries the next day's work depended on stood 14th and 15th. The age rule is removed. No entry goes ahead for having waited long, and there is no age limit, fixed or set.

Code entries land in the backlog's order. Waiting documents still land together, after priority 0 code. A document entry never starts ahead of a code entry that was already waiting when the document joined the queue, whatever that code's priority. Code of priority 1 or lower that joins after a document does not hold the document back. Priority 0 code, a change brought up to date after a conflict and the parts of a split candidate go ahead of documents whenever they joined. Code held for a change handed back for a conflict, or waiting on another queue entry's item, cannot be chosen and so does not hold a document back, unless every entry not held is waiting on another. After a document candidate lands, ordinary code goes next where any waits, so documents never land twice in a row while ordinary code waits. The [design for design document upkeep](../designs/design-document-upkeep.md), section 5, rules that documents do not take code's turns, because a document landing must never delay a code change that was already waiting. A document landing still runs only the checks that read documents. The full order is the design's section on the order the queue takes entries in.

While the order fix waited, the architect sent no new revisions for the review of every design against the code (yoyodyne-ifd.437.84), so they added nothing to the line.

What has been done, and what is left:

1. The order fix (yoyodyne-ifd.429.266) landed as pull request #2683. In `internal/orchestrator/mergequeueorder.go` the age rule is removed, and a document goes ahead of code that is not priority 0 only where that code was admitted after it, so it never starts ahead of code already waiting.
2. Landing waiting documents together landed with the batched landings piece (yoyodyne-ifd.429.267.3). In `internal/orchestrator/mergequeuedocumentbatch.go` one document candidate carries up to eight entries.
3. Still to do: read the daily wait for each kind of entry from the queue's records, as the design already requires. Decision 3 is reconsidered from those figures.

## Decision 3: not GitHub's merge queue, for now

The design says the harness cannot bind its checks and review to the combined commit GitHub's queue builds. That is now only partly true:

- the checks can be bound. GitHub runs the required checks on the exact commit its queue builds, and that commit is the one that lands, so the harness can read and record them for that commit, as it does now for its own candidate;
- the harness's own review, and its quick local checks such as the tests only macOS runs, can be bound only one way: the harness runs them on GitHub's commit and posts the result as a status that GitHub requires before it lands anything. Without that, GitHub lands a commit no review of the harness judged.

What moving would take:

1. a person turns on GitHub's merge queue for main and makes the harness's status a required check, because the harness's token cannot change those settings;
2. the harness's token can post statuses;
3. the workflow runs its jobs for GitHub's queue as well as for pull requests;
4. the harness watches GitHub's queue, runs its review and quick checks on each commit GitHub builds within GitHub's time limit for a queue entry, and posts the result, within the capacity for heavy checks;
5. the harness asks GitHub to add an approved pull request to its queue, and treats a pull request GitHub takes out of its queue as handed back;
6. priority 0 work asks GitHub to put it at the front of its queue; placement and keeping documents behind waiting code are given up, because GitHub's queue takes entries first in, first out;
7. a trial on this repository, with one setting to go back to the harness's own queue.

What it would give that nothing else can: on GitHub the harness lands a merge commit above its candidate, so it cannot check a second candidate while the first is checked; GitHub's queue lands the commit it checked, so it can check several at once.

Why not now:

- the wait seen on November 22 had a known cause with an approved fix waiting, and a second fix already ruled. Moving before those land would hide whether the queue was ever the limit;
- every landing would then wait on a setting only a person can change, which the design already rejected for its rule on draft pull requests: if that setting were missing or wrong, nothing would land;
- on the figures above the harness's queue lands 21 to 31 code changes a day, against about 11 on GitHub's queue with replay from October 26 to November 7, although much else changed between those periods.

When it is reconsidered: once the order fix and landing documents together have run three working days, if priority 1 code still waits a median of more than two hours, or more than four hours for a quarter of its entries, the architect designs the move to GitHub's queue as above. That is a design, not a change of goal: no goal admits or refuses different work because of it.

## Alternatives rejected

- A separate line for documents, or landing documents without a combined candidate: see decision 1.
- Documents ahead of all ordinary code with an eight hour age limit: it held priority 1 code for eight hours.
- Keeping an age rule ahead of the backlog's order: when the queue is long, every entry passes the limit, the rule decides every choice, and the queue lands oldest first whatever the priority.
- Documents taking turns with code whenever each joined: a document still went ahead of code already waiting at every other landing, which delays that code for a document; see decision 2.
- Moving to GitHub's merge queue now: see decision 3.

## What a reviewer can check

- The queue's records show no entry taken ahead of the backlog's order for its age alone.
- The queue's records show no document entry started while a code entry admitted before it was waiting and could have been chosen.
- After documents land together, one landing records several document entries.
- Whether to design the move to GitHub's queue is decided from the daily wait for each kind of entry in the queue's records, not estimated.
