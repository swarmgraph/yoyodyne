---
id: standing-and-chosen-epics
kind: design
title: The standing epic, and epics the Lead Product Manager chooses when the operator has not answered
supports:
    - v1-goals
built: proposed
parent: epic-mode-design
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-28T13:50:09.539302Z
    reason: The epic mode design is within 500 bytes of its size limit, so it cannot state the new limit on pieces joining an epic (yoyodyne-gyhky) until a section moves out. This moves its section on managing work as epics, none of which is built, into a document of its own with no rule changed.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-28T13:50:09.539302Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7522, for document-7522.1 under the automatic approval policy
---
# The standing epic, and epics the Lead Product Manager chooses

Part of: overview > epic-mode > epic-mode-design

Not built. This design keeps two or three epics open at once, gives work on the factory's own health an epic that stays open, and lets the Lead Product Manager propose the next epics and choose among them when the operator has not answered within 24 hours. The operator gave that direction on November 24, 2026.

It serves the autonomy goal: the factory goes on to the next epic without waiting for a routine answer, and the operator can still name, decline or end any epic. It rests on [the epic mode design](epic-mode-design.md), which says what an epic, a member and the operator's record are, and which this design does not change.

It was section 10 of the epic mode design, and moved here on December 28, 2026 because that design had reached its size limit. No rule changed in the move. The full account of the choices, and of the ones rejected, is in [the retired design on managing work as epics](../history/designs/managing-work-as-epics.md).

## Two records

The operator's record stays the operator's alone, and alone says whether epic mode is on.

A second record holds what the Lead Product Manager decided under the operator's direction. It is in a new folder with its own lock, its own strict reader and its own test of which code writes it. Each entry says it was decided under that direction, with the conversation turn, the time and the reason. Only two things write it: the harness action that carries out the Lead Product Manager's tracker block, and the operator's commands.

The one decision on what may start reads the operator's record first, and the second record only while epic mode is on. With the second record unreadable, a member of an epic the operator named may still start and nothing else may.

## The standing epic

The operator names it once with `yoyo epic start --standing <item>`, and at most one is open. It stays open until the operator ends it, is never delivered or checked whole, and has no budget unless the operator gives it one.

The Lead Product Manager may join three kinds of work to it, saying which kind and why: a priority 0 bug, a security fix, or a repair of a broken target branch. The harness checks the type and the priority, that a security fix gives its reason, and, for a repair, that the target branch's checks record a failure not followed by a pass.

The Lead Product Manager may take out what that role joined, and may not join what the operator removed. With no unfinished item in it, the standing epic does not count as open.

## Proposals and choices

The Lead Product Manager proposes at most three epics, in order, with the overlap in the paths their items name. One proposal stands at a time.

The time the proposal reached the operator is recorded: when Slack accepted the direct message, when status printed it whole, or when the operator's chat turn showed it. With no such record the wait never ends.

After 24 hours with no answer, or sooner for one epic if work has run out, the Lead Product Manager may choose from the proposal in its order until three ordinary epics are open.

The operator names an epic with `yoyo epic start`, declines one with `yoyo epic decline`, and may end or take over a chosen epic at any time. `yoyo epic off` stops chosen epics with the rest.

## Order

A freed developer slot takes work in this order:

1. work on a change a run has already written and kept;
2. the standing epic's work;
3. the operator's epics, in the order they were named;
4. chosen epics, in the proposal's order.

Within each, the backlog's own order holds, and the labels a developer slot prefers come first as they do now. The place of each epic is handed to the one function that orders the backlog. With epic mode off the order is exactly as before.

## What starts a pass

With no epic counting as open, the Lead Product Manager gets one pass for each of these: the last ordinary epic ended; a proposal's wait ended, or work ran out; a critical report addressed to that role arrived. Each is counted by its identifier, so a restart gives no second pass.

## The measured week

The week the milestone goals measure is run with epic mode off, because epic mode keeps ready work waiting on purpose and that week counts ready work left waiting beside an idle developer slot.

## Build pieces

Seven pieces, each about 300 to 600 changed lines with its tests. Every piece leaves behaviour with no epic named unchanged.

1. The second record, and the decision on what may start reading it. It needs nothing first.
2. The standing epic. It needs piece 1.
3. The proposal. It needs piece 1.
4. The choice. It needs piece 3.
5. The order a freed developer slot takes work in. It needs pieces 2 and 4.
6. What starts a pass. It needs pieces 2 and 4.
7. What status and the guides show. It needs piece 4.

The second record is the only new record here, and this design is the ruling that [the rule on new records of waiting work](../decisions/invariants/new-waiting-records-need-a-ruling.md) asks for.

## Rejected

- **Writing the Lead Product Manager's choices in the operator's record.** The two could no longer be told apart, and the operator's act would stop being the authorization.

## How a reviewer checks it

- With no epic named, every existing test passes unchanged.
- With the second record damaged, a member of an epic the operator named starts, and a member of a chosen or standing epic does not.
- Joining the standing epic is refused for a bug below priority 0, for a security fix with no reason, for a repair when the target branch's last checks passed, and for an item the operator removed.
- No epic is chosen before 24 hours from the recorded time the proposal reached the operator, except one where work has run out; with no recorded time, none is chosen at all.
- A fourth ordinary epic is never opened by a choice.
- A restart gives no second pass for the same event.
