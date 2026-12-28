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
    at: 2026-12-28T14:11:04.439171Z
    reason: 'The epic mode design is within 500 bytes of its size limit, so it cannot state the new limit on pieces joining an epic (yoyodyne-gyhky) until a section moves out. This moves its section on managing work as epics, none of which is built, into a document of its own. It corrects what the reviewer refused in document-7522.1: a slot''s labels come first across all open epics, an item in the operator''s record starts with the second record damaged, and the reason none of the four lists fits is stated.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-28T14:11:04.439171Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7523, for document-7523.1 under the automatic approval policy
---
Part of: overview > epic-mode > epic-mode-design

Not built. This design keeps two or three epics open at once, gives work on the factory's own health an epic that stays open, and lets the Lead Product Manager propose the next epics and choose among them when the operator has not answered within 24 hours. The operator gave that direction on November 24, 2026.

It serves the autonomy goal: the factory goes on to the next epic without waiting for a routine answer, and the operator can still name, decline or end any epic. It rests on [the epic mode design](epic-mode-design.md), which says what an epic, a member and the operator's record are, and which this design does not change.

It was section 10 of the epic mode design, and moved here on December 28, 2026 because that design had reached its size limit. No rule changed in the move. Where that section was too short to be clear, the wording here follows [the retired design on managing work as epics](../history/designs/managing-work-as-epics.md), which holds the full account of the choices and of the ones rejected.

## Two records

The operator's record stays the operator's alone, and alone says whether epic mode is on.

A second record holds what the Lead Product Manager decided under the operator's direction: the proposals, the epics chosen, and the items that role joined to the standing epic. It is in a new folder with its own lock, its own strict reader and its own test of which code writes it. Each entry says it was decided under that direction, with the conversation turn, the time and the reason. Only two things write it: the harness action that carries out the Lead Product Manager's tracker block, and the operator's commands.

The one decision on what may start reads the operator's record first, and the second record only while epic mode is on. With the second record unreadable, any item the operator's record holds may still start, including one the operator put in the standing epic, and nothing else may.

### Why the second record is needed

This is the ruling that [the rule on new records of waiting work](../decisions/invariants/new-waiting-records-need-a-ruling.md) asks for. The second record is the only new record here, and none of the four lists that rule names fits it:

- It is not a recoverable failure of a boundary, and not a cause a run stopped for: nothing has failed when an epic is proposed or chosen.
- It is not a check a follow-up waits on. The wait on a proposal ends when 24 hours pass, and [the follow-ups design](follow-ups.md) rejects a check that is only a time. The record is also read each time something may start, long after the wait has ended.
- It is not a reason ready work was passed over. It says which work may start, and that reason is worked out from it.

It cannot be fields in the operator's record, because only the operator's commands write that one.

## The standing epic

The operator names it once with `yoyo epic start --standing <item>`, and at most one is open. It stays open until the operator ends it, is never delivered or checked whole, and has no budget unless the operator gives it one. The operator may add any item to it with `yoyo epic add`, and that item is then held in the operator's record.

The Lead Product Manager may join three kinds of work to it, saying which kind and why: a priority 0 bug, a security fix, or a repair of a broken target branch. The harness checks the type and the priority, that a security fix gives its reason, and, for a repair, that the target branch's checks record a failure not followed by a pass. An item joined this way is held in the second record.

The Lead Product Manager may take out what that role joined, and may not join what the operator removed. With no unfinished item in it, the standing epic does not count as open.

## Proposals and choices

The Lead Product Manager proposes at most three epics, in order, with the overlap in the paths their items name. One proposal stands at a time.

The time the proposal reached the operator is recorded: when Slack accepted the direct message, when status printed it whole, or when the operator's chat turn showed it. With no such record the wait never ends.

After 24 hours with no answer, or sooner for one epic if work has run out, the Lead Product Manager may choose from the proposal in its order until three ordinary epics are open.

The operator names an epic with `yoyo epic start`, declines one with `yoyo epic decline`, and may end or take over a chosen epic at any time. `yoyo epic off` stops chosen epics with the rest.

## Order

Among the items of open epics, a freed developer slot takes work in this order:

1. work on a change a run has already written and kept, whatever labels the slot prefers;
2. the standing epic's work;
3. the operator's epics, in the order they were named;
4. chosen epics, in the proposal's order.

A slot that prefers labels goes through 2 to 4 twice. First it takes only work carrying one of its labels, from every open epic, in that order. Only when none of that is ready does it take the rest, in the same order. So its own labelled work in one of the operator's epics comes ahead of the standing epic's work without those labels, which waits for a slot with none of its own work ready. That is [the operating rule](../product/operating-rules.md) on slots kept for one kind of work, unchanged.

Within one epic the backlog's own order holds. The place of each epic is handed to the one function that orders the backlog. With epic mode off the order is exactly as before.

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

## Rejected

- **Writing the Lead Product Manager's choices in the operator's record.** The two could no longer be told apart, and the operator's act would stop being the authorization.
- **Applying a slot's labels only inside each epic.** A slot kept for one kind of work would take other work from the standing epic while its own was ready, which the operating rules refuse.

## How a reviewer checks it

- With no epic named, every existing test passes unchanged.
- With the second record damaged, every item held in the operator's record may start, including one the operator added to the standing epic. An item held only in the second record may not: one the Lead Product Manager joined to the standing epic, or a member of a chosen epic.
- A slot that prefers labels takes its labelled work in a chosen epic ahead of the standing epic's work without those labels, and takes the standing epic's first once none of its own is ready. A slot with no labels takes the standing epic's work first. Both take kept work before either.
- Joining the standing epic is refused for a bug below priority 0, for a security fix with no reason, for a repair when the target branch's last checks passed, and for an item the operator removed.
- No epic is chosen before 24 hours from the recorded time the proposal reached the operator, except one where work has run out; with no recorded time, none is chosen at all.
- A fourth ordinary epic is never opened by a choice.
- A restart gives no second pass for the same event.