---
id: documents-and-code-in-one-merge-queue
kind: decision
title: Documents and code stay in one merge queue, the ruled order is finished first, and GitHub's merge queue waits on measured waits
supports:
    - milestone-goals
covers:
    - internal/orchestrator/mergequeueorder.go
    - internal/orchestrator/mergequeuedocumentbatch.go
checked_at: 0fd4a681cc05ae011e2423b96a6767dac52619e5
status: active
revisions:
    - action: created
      by: architect
      at: 2026-11-22T23:31:45.107341Z
      reason: 'Rules the operator''s two questions of November 22 on the merge queue: documents stay in the one queue, with landing them together and taking turns with code finished first; the order running today is not kept and the ruled order stands; GitHub''s merge queue is not adopted now, with what moving would take and the measured wait that would reopen it. Written from reads at main 7d182b7d1.'
    - action: amended
      by: architect
      at: 2026-11-29T00:38:06.07053Z
      reason: 'yoyodyne-ifd.429.320: decision 2 still began the queue order with four hours by age, which the operator''s November 27 direction to land in backlog order removed, and this record says it decides where it differs from the design. Decision 2 now states the backlog order and why the age rule went; documents landing together and taking turns with code still hold. Alternatives and reviewer checks follow. Reviewer report 29c3f9ec. Read at main 16d3be149e0a.'
    - action: amended
      by: architect
      at: 2026-12-03T01:44:25.124386Z
      reason: 'Reviewer report 9f2ec2a5 on the scheduled document pass (yoyodyne-ihd7.5): it builds the upkeep design''s rule that a document entry never starts ahead of code already waiting, while decision 2 still said documents take turns with code. Decision 2 and decision 1 now say documents never start ahead of waiting code; taking turns is a rejected alternative, and the reviewer check follows. Held until that item closes, so the record never runs ahead of the code.'
    - action: amended
      by: architect
      at: 2026-12-03T19:39:45.654355Z
      reason: 'Names the code this decision covers, for naming the code each design covers (yoyodyne-ihd7.8): the queue order file, where the age rule is removed and documents never start ahead of waiting code, and the document batch file, where up to eight waiting documents land together. Both read at main 0fd4a681cc05 and found to match decisions 1 and 2. The section text is unchanged; only the covered code is added.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-11-22T23:31:45.107341Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3601, for document-3601.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-11-29T00:38:06.07053Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4398, for document-4398.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 2
      by: harness
      at: 2026-12-03T01:44:25.124386Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4483, for document-4483.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 3
      by: harness
      at: 2026-12-03T19:39:45.654355Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4821, for document-4821.1 under the automatic approval policy
---
# Documents and code in one merge queue, and GitHub's merge queue

Ruled by the architect on November 22, 2026, at the operator's request through his assistant at 2:30 PM PST, on two questions he asked after saying the merge queue seemed a bottleneck. It serves the milestone goal of a week in which no hour passes with ready work waiting, and the goal of integrating successful work automatically. Until [integration through a merge queue](../designs/integration-through-a-merge-queue.md) is revised to match, this record decides where the two differ.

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

What changes the cost is the number of landings documents take, and when they take them. Landing up to eight together cuts the number by up to eight times, and starting them only when no code is waiting means none of them delays a code landing.

## Decision 2: the backlog's order, and documents never ahead of waiting code

The operator asked, if the queue stays, about documents ahead of all code that is not priority 0, with code taken by age only after eight hours. That is not kept: it is what held priority 1 code for eight hours.

The order this record first ruled began with four hours by age, then priority 0 code, then waiting documents together, never a document candidate twice in a row while ordinary code waits, then other code by priority. On November 27, 2026 the operator directed that the queue lands approved changes in the backlog's order: priority first, then placement, then approval time (yoyodyne-ifd.429.320). That day about six hours of approved changes were waiting, so nearly every entry had waited four hours or more and the age rule decided every choice: the queue landed oldest first, and the entries the next day's work depended on stood 14th and 15th. The age rule is removed. No entry goes ahead for having waited long, and there is no age limit, fixed or set.

Code entries land in the backlog's order. Waiting documents still land together. A document no longer takes turns with code: a document entry never starts ahead of a code entry already waiting in the queue, whatever that code's priority. The [design for design document upkeep](../designs/design-document-upkeep.md), section 5, rules this, because a document landing must never delay a code change's landing, and the scheduled document pass (yoyodyne-ihd7.5) builds it. Taking turns, which let a document go ahead of waiting priority 1 code at every other landing, is replaced. A document landing still runs only the checks that read documents. The full order is the design's section on the order the queue takes entries in.

While the order fix waited, the architect sent no new revisions for the review of every design against the code (yoyodyne-ifd.437.84), so they added nothing to the line.

To be done, in this order, for the Lead Product Manager to schedule:

1. Land the order fix (yoyodyne-ifd.429.266).
2. Landing waiting documents together, the design's build piece for it, admitted if it is not yet.
3. After three working days, read the daily wait for each kind of entry from the queue's records, as the design already requires.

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
- Documents taking turns with code: a document still went ahead of waiting code at every other landing, which delays code for a document; see decision 2.
- Moving to GitHub's merge queue now: see decision 3.

## What a reviewer can check

- The queue's records show no entry taken ahead of the backlog's order for its age alone.
- The queue's records show no document entry started while a code entry was already waiting.
- After documents land together, one landing records several document entries.
- Whether to design the move to GitHub's queue is decided from the daily wait figures in the queue's records, not estimated.
