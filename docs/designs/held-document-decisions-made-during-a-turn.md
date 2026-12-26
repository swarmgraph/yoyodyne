---
id: held-document-decisions-made-during-a-turn
kind: design
title: A decision on a held document made while its writer is in the middle of a turn is kept and carried out after
supports:
    - v1-goals
covers:
    - internal/chat/documentreturns.go
    - internal/runstate/documentreturns.go
    - internal/runstate/conversation.go
checked_at: 72f22efd51b0aacd9216e1fc167c87ca00eb0522
built: proposed
parent: document-landing-route
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-26T10:44:40.52674Z
    reason: The developer on yoyodyne-5kylu reported (report f9d94d29) that the design's promise about older builds was false. At main af21d0a2, ConversationStore.Load reads a conversation record strictly (internal/runstate/conversation.go:1928, 2005), conversation records have not moved onto the shared reader that keeps unknown fields (piece 3 of records-shared-across-builds, yoyodyne-tvd1u, not built), and no test lists fields. A new field on the development manager's record, and adopted_at on the writer's, would have made a build from before the change refuse both conversations until the build move ended. Kept decisions now go in a file of their own beside her conversation record, written only by her session, and adopted_at is dropped, so no conversation record changes shape.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-26T10:44:40.52674Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7263, for document-7263.1 under the automatic approval policy
---
Part of: overview > writing-and-publishing-documents > document-landing-route

Decided on December 26, 2026 by the architect, for keeping a development manager's decision on a held document (yoyodyne-5kylu). Read from main at commit edc208c6, and revised the same day at main af21d0a2 after the developer's report that the first version would have stopped older builds (report f9d94d29).

It serves the goal that development runs nearly autonomously: a decision a role has made must take effect without anybody making it again. It changes one step of rule 7 of [the route for landing confirmed documents](document-landing-route.md), the hold after returned runs, and nothing else in that design.

## What is wrong

After three returned runs of one document in one conversation, the writer's next revision is held for the development manager. She releases it for one reviewed run or declines it with the `held_document` action. Her session calls `DecideReturnedDocument` (`internal/runstate/documentreturns.go`), which writes her decision onto the held revision in the writer's conversation record. To write there it takes the hold on that conversation, waits up to one minute for it, and otherwise refuses and records nothing.

In the document trees epic the architect's conversation is nearly always in the middle of a turn. On December 26 her release of the tool-interface revision and her decline of a stopped-runs revision were refused on every try across two hourly passes, and both came back to her each hour as undecided (report b4d30470).

## Decision

1. **Her decision is kept in a file beside her own conversation record when the writer's is busy.** Her session tries the hold on the writer's conversation once, without waiting. If it gets it, the decision is written onto the held revision exactly as today. If the writer's conversation is in a turn, the decision is kept in a file of its own beside her conversation record in the conversation store's folder, named for her agent as the other files there are: `<agent>.held-decisions.json`. Each entry holds the writer's conversation, the write as her list named it (such as `document-7216.1`), and the decision as it is recorded today: release or decline, reason, who decided and when. Only her own session writes that file, and only while it holds her own conversation, so it has one writer. Her conversation record itself is not changed.
2. **She is told at once that it was recorded.** The action's result says: the decision is recorded and is carried out when the writer's conversation finishes its turn. It is never refused for the writer being busy. The one-minute wait (`decideDocumentWait`) goes, so her turn no longer stalls on another conversation.
3. **The writer's conversation carries it out under its own hold.** At the start of `PublishDocuments`, before held revisions are settled, the writer's session reads every file of kept decisions in the store's folder. For each kept decision naming its own conversation and a write it holds undecided, it writes the decision onto that revision exactly as a decision written directly is written today, with the same decider, reason and time, and counts it as something it is told. No new field is added to the revision. `PublishDocuments` already runs at the start of every message, after each reply's documents are written, and in the scheduler's document step. So a kept decision is carried out at the end of the round in which the writer's turn was busy, or at the next of those, whichever comes first. A release then starts its run there, as a release written directly does today.
4. **A kept decision is never offered back as undecided.** The list of held documents (`readmodel.HeldDocuments`) leaves out a held revision for which any file of kept decisions holds a decision. A second `held_document` action on it is refused as already decided, naming when, as a decision written directly is today.
5. **She is told what became of it.** At the start of each of her messages, her session compares each kept decision with the writer's record. If the revision carries a decision with her decider and decision time, she is told it was carried out, and the entry is dropped. If the revision is no longer held there, she is told why in ordinary words, such as that the writer replaced it with `document-7250.1`, which is on her list, or that the writer withdrew it or its conversation was replaced, and the entry is dropped. A replacement that is itself held appears on her list undecided, because her decision was about the text she read and not the new one.
6. **Bounds.** Her file keeps at most 16 kept decisions. A seventeenth is refused with the reason, which cannot happen while a writer holds at most four documents for sending. Where two conversations keep a decision on one revision, the earlier decision is carried out and the later one is told it was already decided.

## Why this, under the rule on new records of waiting work

The rule that new records of waiting work need a ruling ([new waiting records need a ruling](../decisions/invariants/new-waiting-records-need-a-ruling.md)) is met, and this design is that ruling. Her file of kept decisions belongs to one conversation, is written only by that conversation's session under that conversation's own hold, and the writer's conversation only reads it. No record gains a second writer. Entries end in two ways, both written by her session and both worked out from what the writer's record says.

## Rejected

- **A new field on her conversation record, with a time the decision was carried out on the writer's revision.** This was the first version of this design. A conversation record is read strictly when a conversation is resumed (`ConversationStore.Load`), and conversation records have not yet moved onto the shared reader that keeps fields an older build does not know (piece 3 of [records shared across builds](../decisions/records-shared-across-builds.md), yoyodyne-tvd1u). A build from before this change would have refused both her conversation and the writer's until the build move ended, and a move can be held for hours while a long run finishes.
- **Moving conversation records onto the shared reader first, then adding the field.** The field would still reach a build from before the move unless a build move happened between the two landings, and nothing orders that.
- **A follow-up with a new check that the conversation is no longer in a turn.** A follow-up tells whoever waits and then ends; it carries out no act. The check runner would have to start writing the writer's conversation record, a second writer racing that conversation's own save. A check that is really a moment in time is also what the follow-ups design rejects.
- **Waiting longer for the hold.** The architect's turns run for most of an hour in this epic, so her turn would stall and still be refused.
- **Writing onto the writer's record without its hold.** The writer saves its whole record at the end of each round, so her decision would be lost to the next save.
- **One shared file of decisions in the state folder.** Every deciding conversation and every writer would write it, which is the second writer the rule above exists to stop.

## Restart and older builds

Her file of kept decisions and both conversation records are saved files, so a restart loses nothing: a kept decision is carried out at the writer's next `PublishDocuments` and reported at her next message. No record an older build reads changes shape: neither conversation record gains a field, and an older build never opens her file of kept decisions. While an older build still runs, it does not carry out kept decisions; they wait in the file until a process on this build runs `PublishDocuments`, which the build move brings. The file is read and saved through `internal/recordjson`, so a later field added to it is carried across builds by that decision's rules from the start.

## Build piece

One piece, about 450 changed lines with its tests, for keeping a development manager's decision on a held document (yoyodyne-5kylu). It touches `internal/runstate/documentreturns.go` and `conversation.go`, `internal/chat/documentreturns.go` and `documentpublication.go`, and `internal/readmodel/documentreturns.go`. Splitting it would leave a recorded decision that nothing carries out, which cannot be checked on its own.

Tests show:

- a decision made while the writer's conversation is held is recorded in her file of kept decisions, her result says so, and the held document leaves her list;
- the writer's next `PublishDocuments` writes it onto the revision with her decider, reason and time, and a release starts its run there;
- her next message tells her it was carried out, and drops the entry;
- a revision replaced during the writer's turn is not decided: she is told it was replaced and by what, and the replacement is on her list undecided;
- a second decision on a revision with a kept decision is refused as already decided;
- a decision made while the writer's conversation is free is written directly, as today;
- after a kept decision is recorded and after it is carried out, both conversation records still decode strictly into the `Conversation` type as it stood before this change.

## What a reviewer can check

No path in `DecideReturnedDocument` or `decideHeldDocument` refuses a decision because the writer's conversation is in a turn. Only the writer's own session writes the writer's record, and only her own session writes her file of kept decisions. The change adds no field to the conversation record or to a held revision's decision.