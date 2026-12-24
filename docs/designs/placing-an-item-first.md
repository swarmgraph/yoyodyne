---
id: placing-an-item-first
kind: design
title: The Lead Product Manager can place an item first among work of its own priority
supports:
    - v1-goals
covers:
    - internal/backlog/backlog.go
    - internal/beads
    - internal/chat/placement.go
checked_at: 6cfaac9c2b2459eb9d1409473d2e37765c6cf292
built: built
parent: backlog-order-and-scheduler
status: active
revision: 5
changed:
    action: amended
    by: architect
    at: 2026-12-07T12:04:36.708443Z
    reason: 'Placing existing documents in the document tree (yoyodyne-okuj): puts this design under the backlog order and scheduler part and marks it built. Its What is built section is brought up to date from main at 1bc80bed: the Lead Product Manager-only actions, the refusal of a fourth placement, the note on a priority change and the dashboard line, all unconfirmed before, are built. The code list adds internal/chat/placement.go, where the actions live. The decision itself is unchanged.'
approved:
    policy: approvals.designs
    revision: 5
    by: harness
    at: 2026-12-07T12:04:36.708443Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5361, for document-5361.1 under the automatic approval policy
---
# Placing an item first among work of its own priority

Part of: overview > backlog-order-and-scheduler

## What this is for

On October 28 the Lead Product Manager promised that the build letting a developer slot be dedicated to its label (yoyodyne-ifd.428.130) and the configuration change that uses it (yoyodyne-u6ei) would go first among fresh priority 0 work, on the operator's direction. At 04:21 PDT on October 29 a freed developer slot took an older priority 0 item instead. Within one priority, work is pulled oldest admitted first, and nothing a role can do changes that. The promise was made in a conversation, and the scheduler never reads one. The same gap stopped the sub-agent slot fix (yoyodyne-ifd.428.126.2.2) from being moved ahead the day before.

The order work is pulled in is the Lead Product Manager's to decide. This design gives her a way to write that order where the scheduler reads it. It serves the goal of running nearly autonomously: a promise about order is kept by the harness, not by somebody watching the queue. It keeps whole the goals on plain language, on a traceable chain, and on a team sharing one repository.

## The decision

**1. Placing an item first is a typed tracker action, and only the Lead Product Manager may take it.** She names the item and gives a reason. The action records who placed it, when, and why. Removing a placement is a second action of hers, recorded the same way. No other role may place or remove one, because the order is hers. The development manager and the program managers ask her, as they ask about any other ordering.

**2. The placement is kept on the item in the tracker.** It is not kept in one harness's own state directory. Every harness sharing the repository reads the same order, and the placement travels with the item as the tracker's other fields do. The build piece chooses the tracker field and names it.

**3. Within one priority, placed items come first, earliest placement first.** The order among fresh ready work becomes:

1. priority, highest first, exactly as today;
2. within one priority, placed items before unplaced ones;
3. among placed items, the one placed earliest first, so a later promise never overtakes an earlier one without the Lead Product Manager removing the earlier placement;
4. among unplaced items, oldest admitted first, exactly as today.

A placement never lifts an item above work of a higher priority. An item held from selection, such as a parked item or one waiting on the architect's design, stays held whatever its placement; the placement counts again once the hold comes off.

**4. Work on a change a run has already written still goes first.** The operating rule of October 25 puts such work ahead of fresh work of any priority, for every freed slot, any slot dedicated to one kind of work included. That rule is the operator's and is not changed here. The slot once kept for reliability work, which this point used to name, was ended by the operator on November 22, 2026; the rule applies the same way to the slots that remain. Placement orders fresh work only. Within each step of a dedicated slot's order (the decision record on dedicated developer slots), and within a slot's label preference, items of one priority follow the order in point 3.

**5. At most three items are placed in one priority at a time.** The Lead Product Manager may use placement for promises, not as a second scale of priorities. A fourth placement in the same priority is refused, and the refusal names the three already placed and when each was placed, so she can remove one.

**6. A placement ends on its own in three cases.** It ends when the item closes, when the item's priority changes, or when the Lead Product Manager removes it. A priority change ends it because the promise was about the item's place among its old priority. Each ending is recorded on the item with what ended it.

**7. Every listing of the queue says it in ordinary words.** A placed item carries one line, for example: "placed first among priority 0 by the Lead Product Manager at 06:50 PDT on October 29: promised first by the operator". The time is in the operator's local zone with the zone named. Items with no placement read exactly as before. This applies wherever the queue is listed: the briefings roles receive, the live survey a role asks for, `yoyo status`, and the dashboard.

## Alternatives rejected

- **A label.** A label says an item is placed but not in what order among several placed items, and it would mix ordering into the configured set of labels.
- **A priority above 0.** It would wear down what priority 0 means, the same objection the decision record on dedicated developer slots made to raising a label's work to priority 0.
- **Rewriting an item's admission time.** It falsifies the record of when the item was admitted, which the delivery figures read.
- **A list kept in the harness's own files.** Two collaborators' harnesses would disagree about the order, against the goal that a team shares one tracker.
- **No limit on placements.** Unlimited placement becomes a second priority scale that nobody reads as one.

## Build piece, for the development manager to break down

One piece, covering:

- the two typed tracker actions for the Lead Product Manager, placing and removing, refused for every other role, with the limit of three per priority and its refusal;
- the placement stored on the item in the tracker, and the three automatic endings recorded;
- the scheduler's order in point 3, inside every slot's choice of fresh work, with the rule for work on a change already written left above it;
- the line in every listing of the queue.

## What is built

Checked against main at commit 1bc80bed07b2 on December 7, 2026, by reading the code; nothing was run. Every point of the decision is built.

- **The placement on the item (point 2).** The tracker keeps it in the item's metadata under the key `yoyodyne_placed_first`, as one record of who placed it, when, the priority it was placed among, and the reason, with the reason held to one line. A value the harness could not have written reads as no placement. Removing writes the key empty, and a write the tracker did not keep is reported as a failure.
- **Who may place or remove (point 1).** Placing and removing are the tracker actions `place` and `unplace` in `internal/chat/placement.go`. Only a role holding the authority to order the backlog reaches them, and only the Lead Product Manager holds it. Each records who acted, when, and the reason in the item's notes.
- **The order (point 3).** The backlog sorts placed items first within one priority, earliest placement first, then the rest oldest admitted first, and never lifts a placed item above a higher priority. A parked item stays held whatever its placement. Placing an item that is already placed is refused, because placing it again would move it behind promises made after its own.
- **The limit of three (point 5).** A fourth placement in one priority is refused and nothing is written; the refusal names each item already placed among that priority and when it was placed.
- **The three endings (point 6).** Closing a placed item clears the placement and appends a note saying what it had been. A priority change made through the tracker action ends the placement and appends a note naming the old and new priority; a placement also stops ordering the item as soon as its priority differs from the one it was placed among. Removal by the Lead Product Manager is the `unplace` action.
- **The line (point 7)** in the briefings, the live survey, `yoyo status` and the dashboard's backlog listing, in the wording above, with the time in the operator's zone and the zone named. An unplaced item reads as it always did.

## How a reviewer checks an implementation

- With nothing placed, which work each slot takes is exactly today's.
- An item placed first among priority 0 is pulled before older unplaced priority 0 items.
- Of two placed items in one priority, the one placed earlier is pulled first.
- A placed priority 1 item is never pulled before ready priority 0 work.
- Work on a change a run has already written is still taken before any placed item.
- A fourth placement in one priority is refused, naming the three already placed.
- Closing an item or changing its priority ends its placement, and the ending is recorded.
- Only the Lead Product Manager's actions place or remove a placement.
- Every listing shows the placement line for a placed item and nothing new for an unplaced one.