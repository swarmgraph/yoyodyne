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
checked_at: edc208c6f554f326747ae411ed5a5c1c6982e305
built: proposed
parent: document-landing-route
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-26T09:18:54.462611Z
    reason: 'The developer''s run for yoyodyne-5kylu stopped asking where a decision on a held document should be kept while its writer is in the middle of a turn, and what carries it out. This rules on it: keep it on the decider''s own conversation record, and have the writer''s conversation carry it out in the step it already runs under its own hold.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-26T09:18:54.462611Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7248, for document-7248.1 under the automatic approval policy
---
Part of: overview > writing-and-publishing-documents > document-landing-route

Decided on December 26, 2026 by the architect, for keeping a development manager's decision on a held document (yoyodyne-5kylu). Read from main at commit edc208c6.

It serves the goal that development runs nearly autonomously: a decision a role has made must take effect without anybody making it again. It changes one step of rule 7 of [the route for landing confirmed documents](document-landing-route.md), the hold after returned runs, and nothing else in that design.

## What is wrong

After three returned runs of one document in one conversation, the writer's next revision is held for the development manager. She releases it for one reviewed run or declines it with the `held_document` action. Her session calls `DecideReturnedDocument` (`internal/runstate/documentreturns.go`), which writes her decision onto the held revision in the writer's conversation record. To write there it takes the hold on that conversation, waits up to one minute for it, and otherwise refuses and records nothing.

In the document trees epic the architect's conversation is nearly always in the middle of a turn. On December 26 her release of the tool-interface revision and her decline of a stopped-runs revision were refused on every try across two hourly passes, and both came back to her each hour as undecided (report b4d30470).

## Decision

1. **Her decision is kept on her own conversation record when the writer's is busy.** Her session tries the hold on the writer's conversation once, without waiting. If it gets it, the decision is written onto the held revision exactly as today. If the writer's conversation is in a turn, the decision is kept in a new field of her own conversation record, `held_document_decisions`. Each entry holds the writer's conversation, the write as her list named it (such as `document-7216.1`), and the decision as it is recorded today: release or decline, reason, who decided and when. That record is saved only by her own conversation's existing save, under her own hold, so nothing else writes it.
2. **She is told at once that it was recorded.** The action's result says: the decision is recorded and is carried out when the writer's conversation finishes its turn. It is never refused for the writer being busy. The one-minute wait (`decideDocumentWait`) goes, so her turn no longer stalls on another conversation.
3. **The writer's conversation carries it out under its own hold.** At the start of `PublishDocuments`, before held revisions are settled, the writer's session reads the recorded conversations. For each kept decision naming its own conversation and a write it holds undecided, it writes the decision onto that revision, with a new `adopted_at` time on the decision, and counts it as something it is told. `PublishDocuments` already runs at the start of every message, after each reply's documents are written, and in the scheduler's document step. So a kept decision is carried out at the end of the round in which the writer's turn was busy, or at the next of those, whichever comes first. A release then starts its run there, as a release written directly does today.
4. **A kept decision is never offered back as undecided.** The list of held documents (`readmodel.HeldDocuments`) leaves out a held revision for which any recorded conversation keeps a decision. A second `held_document` action on it is refused as already decided, naming when, as a decision written directly is today.
5. **She is told what became of it.** At the start of each of her messages, her session compares each kept decision with the writer's record. If the revision carries her decision with an `adopted_at`, she is told it was carried out, at that time in local time, and the entry is dropped. If the revision is no longer held there, she is told why in ordinary words, such as that the writer replaced it with `document-7250.1`, which is on her list, or that the writer withdrew it or its conversation was replaced, and the entry is dropped. A replacement that is itself held appears on her list undecided, because her decision was about the text she read and not the new one.
6. **Bounds.** Her record keeps at most 16 kept decisions. A seventeenth is refused with the reason, which cannot happen while a writer holds at most four documents for sending. Where two conversations keep a decision on one revision, the earlier decision is carried out and the later one is told it was already decided.

## Why this, under the rule on new records of waiting work

The rule that new records of waiting work need a ruling ([new waiting records need a ruling](../decisions/invariants/new-waiting-records-need-a-ruling.md)) is met: the kept decision is a field on an existing record, written only through that record's existing save, and the writer's conversation only reads it. No record gains a second writer. Entries end in two ways, both written by her session and both worked out from what the writer's record says.

## Rejected

- **A follow-up with a new check that the conversation is no longer in a turn.** A follow-up tells whoever waits and then ends; it carries out no act. The check runner would have to start writing the writer's conversation record, a second writer racing that conversation's own save. A check that is really a moment in time is also what the follow-ups design rejects.
- **Waiting longer for the hold.** The architect's turns run for most of an hour in this epic, so her turn would stall and still be refused.
- **Writing onto the writer's record without its hold.** The writer saves its whole record at the end of each round, so her decision would be lost to the next save.
- **A separate file of decisions in the state folder.** It would be a new record of waiting work with two writers, which is what the rule above exists to stop.

## Restart and old records

Both records are saved files, so a restart loses nothing: a kept decision is carried out at the writer's next `PublishDocuments` and reported at her next message. The two new fields are optional. Under [records shared across builds](../decisions/records-shared-across-builds.md), an older build reading a record that holds them must keep them rather than refuse the record; the strict reading test in `internal/runstate` lists both fields.

## Build piece

One piece, about 450 changed lines with its tests, for keeping a development manager's decision on a held document (yoyodyne-5kylu). It touches `internal/runstate/documentreturns.go` and `conversation.go`, `internal/chat/documentreturns.go` and `documentpublication.go`, and `internal/readmodel/documentreturns.go`. Splitting it would leave a recorded decision that nothing carries out, which cannot be checked on its own.

Tests show:

- a decision made while the writer's conversation is held is recorded on her record, her result says so, and the held document leaves her list;
- the writer's next `PublishDocuments` writes it onto the revision with `adopted_at`, and a release starts its run there;
- her next message tells her it was carried out and when, and drops the entry;
- a revision replaced during the writer's turn is not decided: she is told it was replaced and by what, and the replacement is on her list undecided;
- a second decision on a revision with a kept decision is refused as already decided;
- a decision made while the writer's conversation is free is written directly, as today.

## What a reviewer can check

No path in `DecideReturnedDocument` or `decideHeldDocument` refuses a decision because the writer's conversation is in a turn. Only the writer's own session writes the writer's record, and only her own session writes `held_document_decisions`.