---
id: waiting-apart-in-a-pass
kind: design
title: 'Items a pass lists apart: work that waits only on its own child items, or on the harness sending its document'
supports:
    - v1-goals
covers:
    - internal/contextbundle/conversationwork.go
    - internal/cli/recurring.go
    - internal/orchestrator/repeatleave.go
    - internal/sweep/sweep.go
checked_at: 83d4141f3ef7b18a5134efba4ce4eaf4d8d32376
built: proposed
parent: conversations
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-19T05:48:41.476892Z
    reason: 'yoyodyne-ifd.430.84: rules where a role records that a conversation item waits on its open child items (a field on its left entry, kept on the existing pass record and carried by the harness), how harness publication items are recognised, and that the pass''s message may list both apart. This is the ruling the rule on new waiting records requires for that list.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-19T05:48:41.476892Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6402, for document-6402.1 under the automatic approval policy
---
Part of: overview > conversations

## Why this exists

A recurring pass is handed the work items carried in its role's conversation, and has to take each one or say in its account why it left it. An item left first in the order on two passes in a row, with nothing outside the role holding it, is put back to the role to decide again or to ask one question about it.

Two kinds of item are left every time and have nothing to decide:

- A coordinating item that waits only on its own open child items. The tracker refuses a parent that depends on its own children, so nothing records it as held. On November 19 the development manager was made to decide the document-landing coordinator (yoyodyne-fp3) again four times, a pass each time, while it waited on two of its children.
- A publication item the harness filed for a document, where the document is written and confirmed and only the harness's own sending holds it. On November 25 the architect's passes took up the scheduled message intake publication item (yoyodyne-ysap) five times, and were made to decide it again three times, with nothing left to rule on.

This design settles the fix for both (yoyodyne-ifd.430.84). It serves the autonomy goal and the goal that spend follows the work, in [the v1 goals](../product/goals/v1-goals.md) and [the operations goals](../product/goals/operations-goals.md). A pass spent deciding something already decided costs a provider call and puts nothing new on the record.

## What is there today

Read at main 47c2bcf5. The command line builds a pass's work in `internal/cli/recurring.go` (the conversation work reading). It records each listed item on the pass record, with a reason saying what outside the role holds it (`heldOutside`): an unfinished item it depends on, or the tracker's blocked status. `internal/orchestrator/repeatleave.go` counts only items with no such reason. The section the role reads is written by `internal/contextbundle/conversationwork.go`. A pass's account, including its `left` entries, is decoded in `internal/sweep/sweep.go`. When the harness files a publication item, it writes the note `Document publication: <write> from <conversation>` on it (`documentFiledMarker` in `internal/orchestrator/documentpublication.go`).

## The decision

1. **A role says an item waits on its children in its `left` entry.** The entry gains one optional field, `"waits_on":"children"`. The harness accepts it only for an item that has at least one open child item when the account is read. A child item is one whose parent is this item, and an open child is one that is not closed. For any other item the field is dropped, the entry is kept as an ordinary left entry, and the pass is told so in its next turn.
2. **The word is kept on the pass record that already exists.** The pass record's entry for the item gains two fields: that the role said the item waits on its children, with the pass that said it, and the open children's identifiers at that time, at most ten with a count of the rest. They are written only through the pass record's existing save.
3. **The word is carried while any child is open.** When the next pass's work is built, the harness reads the latest completed pass record of the same recurring task. That record is already read for counting repeated leaves. If its entry for an item carries the word and the item still has an open child, the item is listed apart (point 5), and its new entry carries the word forward with the open children as they are now. The children are worked out from the same tracker listing the reading already makes, so this adds no tracker read.
4. **Publication items are recognised by the harness's own note, and need no word from the role.** An item carrying the harness's `Document publication:` note names the write it publishes. The harness reads that write's publication record and the conversation's waiting writes, both of which it already keeps. If they say a run is publishing the document, the document waits in a merge queue, waits for a free landing, is held until a named item closes, or is kept for want of a waiting place, the item is listed apart, saying which one. If nothing holds the document, or the record cannot be read, the item is listed as today, and an unreadable record is said beside it.
5. **The pass's message lists these items apart.** A section headed `Waiting on their own child items or on the harness` follows the work waiting in the conversation. It names each item with its title and identifier, and says what it waits on in ordinary words, such as "waits on its open child items A and B" or "its document waits in the merge queue on pull request #5157". An item listed apart is not in the work to take. It needs no `left` entry, is never counted as left or as passed over, and never brings the instruction to decide it again or ask a question about it. Its entry on the pass record says why it was listed apart, which counts as being held from outside the role for the existing count. The list is bounded like the work list, and the rest are counted.
6. **It comes back when the wait ends.** An item whose last open child has closed goes back to the work to take on the next pass. One line under it names the children that closed since the pass that recorded the word, and the word is dropped. A publication item goes back when its run hands the document back, as today, because a document handed back is the writer's to revise or withdraw.
7. **Nothing is hidden by default.** An item with open children that no role has recorded as waiting on them is listed as today. An item named first by the Lead Product Manager is always in the work to take, whatever it waits on, because naming it asks for this pass's step.

## The ruling the rule on new waiting records asks for

[The rule on new waiting records](../decisions/invariants/new-waiting-records-need-a-ruling.md) asks for a ruling on any new list on a surface. Point 5 adds such a list, so this is that ruling. None of [the four lists](fewer-lifecycle-states.md#the-test-for-any-future-fix) fits:

- The causes of a stopped run and the triage decisions concern runs. A coordinating item has no run, and a publication item's run is already listed where runs are.
- A follow-up is a wait one role leaves for another, with an owner and two deadlines. These items wait on the role's own child items, or on the harness, and nobody else owes anything.
- The reasons a pull records concern work a developer run could start. No pull starts an item carried in a conversation.

No new record is added. Points 1 and 2 add fields to records that already exist (a pass's account, and the pass record), written through their existing saves, and there is no second writer. The list reads only what the reading already reads.

## Alternatives rejected

- **A note on the item.** Rejected because notes are append-only: the harness would have to find the latest such note among every other note, and a stale one could never be withdrawn, only answered by another note. The code that reads notes is also where a pass's own decision was miscounted on November 25.
- **A key in the tracker's own fields on the item.** Rejected because a role never writes the tracker directly, and a key the harness writes for a role is a second writer to the item for one fact that only matters to the pass.
- **Holding every item with open children, with no word from the role.** Rejected by the item's done conditions and for good reason: a parent can have open children and still need its own decision, and hiding it by default is the silence the passes exist to end.

## Who owns it, and what happens on a restart

The recurring pass owns the word, through its account. The harness owns carrying it and listing apart, at the point it builds the pass's work. Everything is on the saved pass record and the harness's publication records, so a restart loses nothing. A pass that fails before its account is saved leaves the previous record, and with it the word as it was, in place.

## How to test it

- A left entry with the field saying it waits on its children, for an item with an open child, is saved on the pass record. The next pass lists the item apart, naming its open children, with no left entry needed, and nothing counts it as left.
- The same field on an item with no open child is dropped, the entry stands as an ordinary left entry, and the next turn says the field was dropped.
- When the last open child closes, the next pass lists the item among the work to take, names the children that closed, and drops the word.
- An item with open children and no recorded word is listed as today, and leaving it twice brings the instruction to decide it again, as today.
- A publication item whose document is in a running publish, in a merge queue, waiting for a free landing, held until an item closes, or kept for want of a place is listed apart with that wait in words. One whose document was handed back, or whose record cannot be read, is listed as today, and an unreadable record is said beside it.
- An item named first is always in the work to take.
- No extra tracker read is made: the test's tracker counts calls.
- make test and make race pass.

## Build pieces

This answers the fix for items listed apart (yoyodyne-ifd.430.84) and meets each of its done conditions. It is about 500 to 700 changed lines with tests. If it runs past the range, it splits into two pieces along the two kinds:

1. The field saying an item waits on its children, carrying it forward, the separate section, and the return (done conditions 1 to 4 and their tests).
2. Publication items listed apart from the harness's own records (done condition 5 and its tests), building on the section from the first piece.