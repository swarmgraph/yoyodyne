---
id: confirming-waiting-documents
kind: design
title: Sending a waiting document without waiting for its writer's next turn
supports:
    - v1-goals
covers:
    - internal/chat/documentpublication.go
    - internal/orchestrator/scheduledocuments.go
    - internal/cli/schedule.go
checked_at: 6b2cb0599b1fe4e727215e3756082c725b5ecf54
built: proposed
parent: documents
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-19T05:06:57.034769Z
    reason: 'yoyodyne-ifd.430.82: the developer asked what should confirm and send an automatic document that waits unconfirmed, other than its writer''s next message. This rules it: the scheduler''s regular pull offers each conversation''s waiting writes, under the conversation''s existing hold, at most every five minutes, and makes no provider call. It also gives the ruling the rule on new waiting records requires for a check that repeats.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-19T05:06:57.034769Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6396, for document-6396.1 under the automatic approval policy
---
Part of: overview > documents

## Why this exists

A document whose kind the approval settings give to the harness should reach its reviewed run without anyone taking a turn. On November 18 one of the architect's decision records waited about nine minutes for her next turn, and a design revision written at 22:40 PST still had no run at 23:11 PST. The work item asking for this is the fix for documents that wait on their writer's next turn (yoyodyne-ifd.430.82).

Part of this is already built. A document written in a message is confirmed in that same message: the conversation runs its document step straight after recording the write, in `internal/chat/chat.go`, and that step opens the reviewed run. What is not built is the case the developer found. A write that something else holds back is looked at again only by that same step, and the step runs only at the start of the writer's next message. That message may be hours away. A write is held back like this when:

- an earlier revision of the same document is still being published from this conversation;
- a copy of the document, from any conversation, is still being published or still waits in a merge queue;
- its writer held its sending until a named work item closes;
- it was kept because the writer's eight waiting places were full;
- it was held after three returned runs, and the development manager has since released it.

This serves the autonomy goal and the measure of the owner's attention in [the v1 goals](../product/goals/v1-goals.md) and [the milestone goals](../product/milestone-goals.md): a document the settings already approve should not wait on anybody.

## The decision

1. **The scheduler's regular pull offers waiting writes.** That pull already starts confirmed documents that wait for a free document landing, in `internal/orchestrator/scheduledocuments.go`. Before doing that, it offers the waiting writes of each conversation that holds one. To offer means: take the conversation's existing hold, the same claim the relay to the Lead Product Manager and the operator's assistant take; open the conversation with no call to the AI provider; run the same document step a message starts with (`PublishDocuments`); save the conversation; and put the hold down. The command line supplies the offer to the scheduler from `internal/cli/schedule.go`, opening each conversation with the options the conversation command uses.
2. **Nothing new is recorded.** The waiting write on the conversation's record is already the record, and what it waits on is what the document step already reads. A write the step confirms starts its run, or joins the existing list of documents waiting for a free landing, exactly as it would at a message.
3. **Only conversations with something to offer are opened.** The pull first reads each conversation's saved record without the hold, as the status listing already does. A conversation is opened only if its record holds a write that is neither decided nor confirmed.
4. **A conversation in a turn is skipped.** The hold is tried, not waited for. That turn's own message runs the same step, so nothing is lost.
5. **Each conversation is offered at most once every five minutes.** The time of its last offer is kept in the scheduler's memory and never saved, so a restart offers each conversation at its first pull. This bounds the cost: a write held until an item closes costs one read of that one item per offer, never a listing, so a conversation with its four held writes costs at most four single-item tracker reads every five minutes.
6. **What the step would tell the role is kept for its next turn, as now.** A confirmed write, a started run or a write still held is carried to the writer's next turn. No provider call is made and no role is woken for it.
7. **A write that needs a person is unchanged.** Where the approval setting for its kind, or the project's integration setting, asks the operator, the offer leaves the write listed for him, exactly as a message does.

## The ruling the rule on new waiting records asks for

The offer is a schedule that checks something again, so [the rule on new waiting records](../decisions/invariants/new-waiting-records-need-a-ruling.md) needs a ruling before it is built. This is that ruling. None of the four lists fits. The reasons a run stopped and the decisions about stopped runs concern runs, and these writes have no run yet. A follow-up is a wait one role leaves for another, with an owner and two deadlines, and these writes wait only on the harness. The reasons a pull records concern ready work items, not documents. The offer adds no record, no new writer and no list on any surface. It repeats, at the pull, a step that already runs at every message, on a record that already exists, through the writer that already writes it: the conversation's own session, under its own hold.

## Alternatives rejected

- **Starting from whatever frees the write**: a run ending, landing or being handed back, an item closing, a place freeing. Rejected because these happen in many places (the merge queue, the scheduler, the conversation, the tracker), and the harness sees no event when an item closes. Each would need its own hook into the writer's conversation, and one hook missed leaves a write waiting as it does today.
- **Confirming the write at once and letting the list of documents waiting for a free landing carry it.** Rejected because a revision waiting behind another copy has to be confirmed against the copy that lands, not the one it replaces. A held write is checked again when its hold lifts, and its links may send it back to its writer. And a write that fails the document checks at confirmation goes back to its writer. All of these need the write to stay unconfirmed until nothing holds it back.
- **A separate maintenance job.** Rejected because the pull already runs regularly and already starts the documents that come next. A second caller would be one more place that opens conversations.

## Who owns it, and what happens on a restart

The pull owns the offer. The conversation's session owns the write, as it does now. A restart loses nothing: the writes are on the saved conversation record, and only the five-minute spacing lives in memory. A process that dies part way through an offer leaves the conversation as it was last saved, and its hold is freed the way any dead holder's is. A run started from an offer is recorded the same way as one started at a message, naming the conversation and the turn of the write.

## What anyone can see

The writer's next turn says what became of each waiting write, as it does now. The status listing of waiting documents is unchanged. Once a write is no longer held back, it is confirmed and sent within one offer, about five minutes at most.

## How to test it

- A write held behind an earlier revision's run: once that run ends, a pull with no message to the conversation confirms the write and starts its run.
- A write held until an item closes: once the item closes, a pull confirms the write and starts its run.
- A write kept for want of a waiting place: once a place frees, a pull confirms the write and starts its run.
- A conversation held by a turn is skipped, and its hold is not waited for.
- A write whose kind needs the operator stays unconfirmed after an offer.
- An offer makes no provider call: the test uses a backend that fails on any call.
- Two pulls within five minutes open the conversation once.
- make test and make race pass.

## Build piece

This is one piece, about 300 to 500 changed lines with its tests, answering the fix for documents that wait on their writer's next turn (yoyodyne-ifd.430.82). It meets that item's done conditions: an automatic write is confirmed and its run started with no further turn of its writer; a write that needs a person is unchanged; and the tests above show it.
