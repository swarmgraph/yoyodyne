---
id: backlog-order-and-scheduler
kind: part
title: 'Backlog order and scheduler: which ready item a free developer seat takes next, and whether it may start'
supports:
    - design-document-upkeep
covers:
    - internal/backlog
    - internal/developerslot
    - internal/maystart
checked_at: a247c31e433b2d9346087d42d948118083370170
status: active
revisions:
    - action: created
      by: architect
      at: 2026-12-03T18:55:19.836787Z
      reason: 'For the part descriptions work under the design document upkeep epic (yoyodyne-ufy5). Rewrites the backlog order and scheduler description, refused because its sections lacked the six required headings, with the same facts read at main c3e7f7183ce7: the order, what holds an item, how developer seats fill, and the start decision. The scheduler loop is described from the orchestrator''s guide only.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-12-03T18:55:19.836787Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4780, for document-4780.1 under the automatic approval policy
---
# Backlog order and scheduler: which ready item a free developer seat takes next, and whether it may start

## What the part does

This part decides what developer work starts next. It puts the open work in one order, says which items in that order are held and may not be pulled, fills free developer seats from that order, and asks one question of every way work can start: may this start now, under the epics the operator named?

It does four things:

- Orders the backlog. Items go by the tracker's own priority, highest first. Within one priority, items the Lead Product Manager placed first go ahead, earliest placement first, and after them the oldest admitted.
- Says which items are held. An item is held if anything other than a developer run carries it, if it is parked, if it carries the label saying it needs a design first, if it has a step only a person can take, or if a stopped run or a decision about one holds it. An item whose own work has been split into child items that are not all finished is passed over in favour of those children.
- Fills developer seats. A run whose record names its seat stays in that seat. Free seats are filled with seats that prefer a label first, then seats with no preference.
- Answers whether work may start. Every way work can start asks the same function first, and a refusal is kept where the status command can show it.

## Rules that must hold

1. Open and blocked items both stay in the order. Being blocked changes whether an item is ready, never where it stands.
2. An open item is ready when the tracker says it is. A blocked item's readiness is worked out from what it actually waits on, and only where the record of stopped runs could be read.
3. A held item is never the next one pulled, whatever its priority.
4. A child of an item whose change is still waiting in the merge queue waits until that change lands.
5. A run keeps the seat its record names. A free seat that prefers labels takes ready work carrying one of its labels ahead of priority 0 work carrying none, and falls back to the ordinary order when none of its own work is ready, so it never sits idle while other ready work waits.
6. Every way work can start asks the start decision before starting. There are 27 of them, and the one exception is a review a person asks for, which always starts.
7. An epic's budget refuses only fresh starts. Work that already began is not stopped by it.
8. Refusals to start are kept in one record, and the status command reads that record rather than working the answer out again.
9. A document counts as inside an epic when it answers an open epic or one of its open members, or when it covers code such a member changes.

## What it connects to

- The tracker, for each item's priority, state, labels and readiness.
- The Lead Product Manager's placements, which put an item first within its priority.
- The record of stopped runs and of decisions about them, which holds items and settles a blocked item's readiness.
- The merge queue, whose waiting changes hold their children.
- The epics the operator named, and their budgets, read by the start decision.
- The scheduler's watch loop in the orchestrator, which calls this part when a seat frees and keeps a record of why a developer seat was left empty.
- The status command and the dashboard, which show the order, the held items, and the refusals.
- The operating rules, which say how seats that prefer labels and work on an already written change are ordered.

## Where its code is

- The backlog folder: the order, the reasons an item is held, how a blocked item's readiness is worked out, and the file that says which items have their work split into unfinished children.
- The developer seat folder: which seat a run keeps, and the order free seats are filled in.
- The start decision folder: the closed list of ways work can start, the one function each asks, the test for whether a document is inside an epic, and the record of refusals.

The scheduler's watch loop is in the orchestrator folder. This description gives its account of the loop from the orchestrator's own guide to its code, not from the loop's code, so it does not yet list the orchestrator as covered. A developer changing the loop reads its code first, and adds its path and what it does here in the same change.

## How to test it

Run the project's Go tests for the three folders named above. A change to the order needs a test that placement only reorders within one priority and that a blocked item keeps its place. A change to what holds an item needs a test for each reason in rule 3. A new way of starting work needs a test that it asks the start decision first, and is added to the closed list in the same change.

## Known traps

- **Ready is two different answers.** For an open item the tracker answers; for a blocked one this part works it out. Reading the tracker's readiness alone gets blocked items wrong.
- **An unreadable stopped run record.** Where that record cannot be read, a blocked item's readiness is not worked out from it, so blocked work can look stuck when it is not.
- **The exception is narrow.** Only a review a person asks for skips the start decision. Every other start, including retries and repairs, asks it.
- **Budgets refuse starts, not runs.** A run already going is not ended when its epic's budget runs out; only the next fresh start is refused.
- **Parents are passed over, not closed.** An item whose work was split stays open while its children run, and is not pulled itself until they are finished.
- **Work on a change already written goes first.** The operating rules put a kept change's repair, continuation or merge retry ahead of fresh work of any priority in any free seat. This description has not confirmed where the code does that; check before changing the order.