---
id: backlog-order-and-scheduler
kind: part
title: 'Backlog order and scheduler: which ready item a free developer seat takes next, and whether it may start'
supports:
    - design-document-upkeep
covers:
    - internal/backlog
    - internal/developerslot
checked_at: 7e02aeec2cb0eef79cfdef0efa0a8d3c8ece039c
parent: overview
status: active
revision: 4
changed:
    action: amended
    by: architect
    at: 2026-12-27T05:29:46.29504Z
    reason: 'Part of bringing the document tree up to date (yoyodyne-3wiii). Checked against main at 7e02aeec. Since the last check at 0d99ca86 the backlog folder gained raised.go, which lists the items the operator raised on purpose for status, the dashboard and the daily review (yoyodyne-ifd.430.80), and two new reasons status gives for a held item: outside the named epics, and refused by an epic''s budget, neither of which is a stall (yoyodyne-tl6fy, yoyodyne-dzyza). This adds both as rules 8 and 9 with matching lines elsewhere, and leaves rules 1 to 7 word for word.'
approved:
    policy: approvals.designs
    revision: 4
    by: harness
    at: 2026-12-27T05:29:46.29504Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7301, for document-7301.1 under the automatic approval policy
---
# Backlog order and scheduler: which ready item a free developer seat takes next, and whether it may start

Part of: overview

## What the part does

This part decides what developer work starts next. It puts the open work in one order, says which items in that order are held and may not be pulled, and fills free developer seats from that order. Before anything it chooses starts, it asks the start decision, which belongs to [the epic mode part](epic-mode.md): may this start now, under the epics the operator named?

It does four things:

- Orders the backlog. Items go by the tracker's own priority, highest first. Within one priority, items the Lead Product Manager placed first go ahead, earliest placement first, and after them the oldest admitted.
- Says which items are held. An item is held if anything other than a developer run carries it, if it is parked, if it carries the label saying it needs a design first, if it has a step only a person can take, or if a stopped run or a decision about one holds it. An item whose own work has been split into child items that are not all finished is passed over in favour of those children. While epic mode is on, status also says when a ready item waits because it is outside the epics the operator named, or because an epic's budget, a limit the operator set, refuses its start; neither is a stall.
- Fills developer seats. A run whose record names its seat stays in that seat. Free seats are filled with seats that prefer a label first, then seats with no preference.
- Lists the items the operator raised on purpose. Each unfinished item carrying the `raised-by-operator` label is listed in backlog order, with the latest note recording his raising and the admitted items it now stands ahead of. Status, the dashboard and the daily review of unmet goals all read this one list.

## Rules that must hold

1. Open and blocked items both stay in the order. Being blocked changes whether an item is ready, never where it stands.
2. An open item is ready when the tracker says it is. A blocked item's readiness is worked out from what it actually waits on, and only where the record of stopped runs could be read.
3. A held item is never the next one pulled, whatever its priority.
4. A child of an item whose change is still waiting in the merge queue waits until that change lands.
5. A run keeps the seat its record names. A free seat that prefers labels takes ready work carrying one of its labels ahead of priority 0 work carrying none, and falls back to the ordinary order when none of its own work is ready, so it never sits idle while other ready work waits.
6. Every way the scheduler starts work asks the start decision first, and a start goes ahead only on its yes. The one exception is a review a person asks for, which always starts.
7. A refusal to start is kept in the start decision's one record, and the status command reads that record rather than working the answer out again.
8. Empty seats are called a stall only when nothing explains them. Where epic mode leaves nothing ready inside the named epics, or an epic's budget holds the one item that could start, status says that instead. The queue itself does not make these two refusals; status makes them from the epics' own reading.
9. The items the operator raised are read from their label and their latest note in the fixed form, and from nothing else. This part keeps no list of its own. What an item stands ahead of is read from the order now, not copied from the note. An item carrying the label whose note cannot be read is still listed, saying the note could not be read.

## What it connects to

- The tracker, for each item's priority, state, labels, notes and readiness.
- The Lead Product Manager's placements, which put an item first within its priority.
- The record of stopped runs and of decisions about them, which holds items and settles a blocked item's readiness.
- The merge queue, whose waiting changes hold their children.
- The start decision and the epics the operator named, with their budgets, described in [the epic mode part](epic-mode.md).
- The scheduler's watch loop in the orchestrator, which calls this part when a seat frees and keeps a record of why a developer seat was left empty.
- The status command and the dashboard, which show the order, the held items, the refusals, and the items the operator raised.
- The daily review of unmet goals, which reads the items the operator raised from this part.
- The operating rules, which say how seats that prefer labels and work on an already written change are ordered.
- The documents filed under this part:
  - [Placing an item first](../designs/placing-an-item-first.md): how the Lead Product Manager puts an item ahead of others of its own priority.
  - [Holding an item until its design is readable](../designs/needs-design-gate.md): the label that keeps an item from being pulled until its design can be read.
  - [Reviewing unmet goals](../designs/unmet-goal-review.md): what happens when developers have nothing to start, the daily review of goals no work serves, and the items the operator raised on purpose.
  - [Seats that prefer a label](../decisions/dedicated-developer-slots.md): the decision that a seat takes its own label's work ahead of priority 0 work elsewhere.
  - [How large a work item should be](../decisions/work-item-size.md): the decision on the size of a work item and the bounds held in code.
  - [Letting the harness choose the work](../guides/work/choosing-the-work.md): the guide for a person on how the next item is chosen.

## Where its code is

- The backlog folder: the order, the reasons an item is held, how a blocked item's readiness is worked out, the file that says which items have their work split into unfinished children, and `raised.go`, which lists the items the operator raised.
- The developer seat folder: which seat a run keeps, and the order free seats are filled in.

The start decision folder is described in [the epic mode part](epic-mode.md), not here.

The scheduler's watch loop is in the orchestrator folder. This description gives its account of the loop from the orchestrator's own guide to its code, not from the loop's code, so it does not yet list the orchestrator as covered. A developer changing the loop reads its code first, and adds its path and what it does here in the same change.

## How to test it

Run the project's Go tests for the two folders named above. A change to the order needs a test that placement only reorders within one priority and that a blocked item keeps its place. A change to what holds an item needs a test for each reason in rule 3. A change to the items the operator raised needs a test that an item with an unreadable note is still listed and that what it stands ahead of follows the order now. A new way of starting work is tested against the start decision as the epic mode part says.

## Known traps

- **Ready is two different answers.** For an open item the tracker answers; for a blocked one this part works it out. Reading the tracker's readiness alone gets blocked items wrong.
- **An unreadable stopped run record.** Where that record cannot be read, a blocked item's readiness is not worked out from it, so blocked work can look stuck when it is not.
- **The exception is narrow.** Only a review a person asks for skips the start decision. Every other start, including retries and repairs, asks it.
- **Parents are passed over, not closed.** An item whose work was split stays open while its children run, and is not pulled itself until they are finished.
- **Empty seats in epic mode are not a stall.** With epic mode on and nothing ready in the named epics, seats sit empty on purpose. Calling that a stall sends somebody looking for a fault that is not there.
- **Work on a change already written goes first.** The operating rules put a kept change's repair, continuation or merge retry ahead of fresh work of any priority in any free seat. This description has not confirmed where the code does that; check before changing the order.