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
checked_at: d08a969a6cf7d130c3b97381614394c24f6b79d4
built: built
parent: document-landing-route
passages:
    - id: p2.1
      at: decision/1
      words: Her decision is kept in a file of
      changed: 2
    - id: p2.2
      at: decision/2
      words: She is told at once that it was
      changed: 2
    - id: p2.3
      at: decision/3
      words: The writer's conversation carries it out under its
      changed: 2
    - id: p2.4
      at: decision/4
      words: A kept decision is never offered back as
      changed: 2
    - id: p2.5
      at: decision/5
      words: She is told what became of it. At
      changed: 2
    - id: p2.6
      at: decision/6
      words: Bounds. Her file keeps at most 16 kept
      changed: 2
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-30T18:40:45.827754Z
    reason: 'yoyodyne-hczrn: corrects the mark, which still said proposed. The one build piece (yoyodyne-5kylu) landed on December 26, 2026, and every point of the decision, the section on restarts and each listed test was read against main at 1ffa263dc. Adds how much is built and where the code is, puts what was wrong in the past tense, and corrects which piece of records shared across builds moves conversation records. Notes that a kept decision follows a revision a new conversation took over. No point of the decision changes.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-30T18:40:45.827754Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 131, for document-131.1 under the automatic approval policy
---
Part of: overview > writing-and-publishing-documents > document-landing-route

Decided on December 26, 2026 by the architect, for keeping a development manager's decision on a held document (yoyodyne-5kylu). Revised the same day, twice. First, after the developer's report that the earlier version would have stopped older builds from loading two conversation records. Second, after the reviewer found that the replacement file's name ended in `.json`, which every build reads as a conversation record. Read from main at commit 72f22efd.

It serves the goal that development runs nearly autonomously: a decision a role has made must take effect without anybody making it again. It changes one step of rule 7 of [the route for landing confirmed documents](document-landing-route.md), the hold after returned runs, and nothing else in that design.

## How much is built

All of it, by yoyodyne-5kylu, on main since December 26, 2026. Each point of the decision, the section on restarts and each test under Build piece was read against main at 1ffa263dc on December 30, 2026.

The code is in `internal/chat/helddecisions.go` (keeping a decision, carrying it out and telling the decider), `internal/runstate/helddecisions.go` (the file), `DecideReturnedDocument` in `internal/runstate/documentreturns.go`, and `HeldDocuments` in `internal/readmodel/documentreturns.go`.

One thing has changed since. When a new conversation replaces the writer's, it now takes over the revisions the old one had not finished (yoyodyne-krmuo). A kept decision follows such a revision, and is carried out in the conversation that holds it now. She is told that the conversation was replaced only where nothing took the revision over.

## What was wrong

After three returned runs of one document in one conversation, the writer's next revision is held for the development manager. She releases it for one reviewed run or declines it with the `held_document` action. Before this design, her session wrote her decision straight onto the held revision in the writer's conversation record. To write there it took the hold on that conversation, waited up to one minute for it, and otherwise refused and recorded nothing.

In the document trees epic the architect's conversation was nearly always in the middle of a turn. On December 26 her release of the tool-interface revision and her decline of a stopped-runs revision were refused on every try across two hourly passes, and both came back to her each hour as undecided (report b4d30470).

## Decision

1. **Her decision is kept in a file of her own when the writer's conversation is busy.** Her session tries the hold on the writer's conversation once, without waiting. If it gets it, the decision is written onto the held revision exactly as today. If the writer's conversation is in a turn, the decision is kept in a file beside her conversation record, named for her agent with no `.json` ending: `<agent>.held-decisions`, such as `development-manager.held-decisions`. Each entry holds the writer's conversation, the write as her list named it (such as `document-7216.1`), and the decision as it is recorded today: release or decline, reason, who decided and when. Only her own session writes the file, during her own turn and so under her own conversation's hold. It is saved whole by writing a temporary file whose name starts with a dot and renaming it into place, so a reader sees either the old file or the new one.
2. **She is told at once that it was recorded.** The action's result says the decision is recorded and is carried out when the writer's conversation finishes its turn. It is never refused for the writer being busy. The one-minute wait (`decideDocumentWait`) goes, so her turn no longer stalls on another conversation.
3. **The writer's conversation carries it out under its own hold.** At the start of `PublishDocuments`, before held revisions are settled, the writer's session reads every `*.held-decisions` file in the conversation folder. For each kept decision that names its own conversation and a write it holds undecided, it writes that decision onto the revision exactly as a direct decision is written today, with the same decider and decision time, and counts it as something it is told. Nothing is added to the conversation record: no new field and no time it was carried out. `PublishDocuments` already runs at the start of every message, after each reply's documents are written, and in the scheduler's document step. So a kept decision is carried out at the end of the round in which the writer's turn was busy, or at the next of those, whichever comes first. A release then starts its run there, as a release written directly does today.
4. **A kept decision is never offered back as undecided.** The list of held documents (`readmodel.HeldDocuments`) leaves out a held revision for which any `*.held-decisions` file keeps a decision. A second `held_document` action on it is refused as already decided, naming when, as a decision written directly is today.
5. **She is told what became of it.** At the start of each of her messages, her session compares each kept decision with the writer's record. A decision counts as carried out when the revision carries a decision with the same decider and the same decision time. She is then told it was carried out, and the entry is dropped from her file. If the revision is no longer held there, she is told why in ordinary words and the entry is dropped. For example, the writer replaced it with `document-7250.1`, which is on her list; or the writer withdrew it; or its conversation was replaced. A replacement that is itself held appears on her list undecided, because her decision was about the text she read and not the new one. When her file holds no entries it is removed.
6. **Bounds.** Her file keeps at most 16 kept decisions. A seventeenth is refused with the reason. That cannot happen in practice, because a writer holds at most four documents for sending. Where two files keep a decision on one revision, the earlier decision is carried out, and the later decider is told it was already decided.

## Why this, under the rule on new records of waiting work

The rule that new records of waiting work need a ruling ([new waiting records need a ruling](../decisions/invariants/new-waiting-records-need-a-ruling.md)) is met by this ruling. The file has one writer: her own session, under her own hold. The writer's conversation only reads it. Entries end in two ways, both written by her session and both worked out from what the writer's record says. No existing record gains a field, and no record gains a second writer.

## Rejected

- **A new field on her conversation record, and a carried-out time on the writer's.** A conversation record is read strictly when the conversation is resumed (`ConversationStore.Load`, `internal/runstate/conversation.go`). Conversation records have not moved onto the shared reader that keeps fields an older build does not know; that move is the fourth build piece of the decision on [records shared across builds](../decisions/records-shared-across-builds.md), and it is not built. During a held move onto a new build, an older build would refuse to load both conversations, and a move can be held for hours.
- **Moving conversation records onto the shared reader first and adding the field second.** Nothing makes sure a move onto a new build happens between the two landings.
- **Naming the file `<agent>.held-decisions.json`.** `ConversationStore.recorded` and `StreamStore.currentConversations` (`internal/runstate/stream.go`) read every file in the folder that ends in `.json` and does not start with a dot as a conversation record, on this build and older ones. The file would stop the listing of conversations or show as an unreadable conversation.
- **A follow-up with a new check that the conversation is no longer in a turn.** A follow-up tells whoever waits and then ends; it carries out no act. The check runner would have to start writing the writer's conversation record, a second writer racing that conversation's own save.
- **Waiting longer for the hold.** The architect's turns run for most of an hour in this epic, so her turn would stall and still be refused.
- **Writing onto the writer's record without its hold.** The writer saves its whole record at the end of each round, so her decision would be lost at the next save.
- **One shared file of decisions in the state folder.** It would have a writer for each deciding conversation, which is what the rule above exists to stop.

## Restart and older builds

The file and both conversation records are saved files, so a restart loses nothing: a kept decision is carried out at the writer's next `PublishDocuments` and reported at her next message.

An older build never opens the file. The four places that read the conversation folder pass it by:

- `ConversationStore.recorded` and `StreamStore.currentConversations` take only names ending in `.json`;
- `LoggedConversations` takes only names ending in `.events.jsonl`;
- `WaitingTurns` takes only names starting with `.waiting-chat-`.

The temporary file of a save starts with a dot, so the first two skip it as well. Neither conversation record changes shape, so an older build loads both as it does today. During a held move, a kept decision simply waits in her file until a process on the new build carries it out.

## Build piece

One piece, built by yoyodyne-5kylu. It was kept whole because splitting it would have left a recorded decision that nothing carries out, which cannot be checked on its own. Its tests are in `internal/chat/helddecisions_test.go`, `internal/runstate/helddecisions_test.go` and `internal/orchestrator/documentreturns_test.go`.

The tests show:

- a decision made while the writer's conversation is held is kept in her file, her result says so, and the held document leaves her list;
- the writer's next `PublishDocuments` writes it onto the revision with her decider and decision time, and a release starts its run there;
- her next message tells her it was carried out and drops the entry;
- a revision replaced during the writer's turn is not decided: she is told it was replaced and by what, and the replacement is on her list undecided;
- a second decision on a revision with a kept decision is refused as already decided;
- a decision made while the writer's conversation is free is written directly, as today;
- with a `*.held-decisions` file and its temporary file in the conversation folder, `Recorded`, `RecordedReadable`, `LoggedConversations`, `WaitingTurns` and the stream store's list of current conversations return what they return without them;
- both conversation records still decode strictly into the conversation type as it stands today.

## What a reviewer can check

No path in `DecideReturnedDocument` or `decideHeldDocument` refuses a decision because the writer's conversation is in a turn. Only the writer's own session writes the writer's record. Only her own session writes her `<agent>.held-decisions` file. The file's name, and the name of its temporary file, are not read as a conversation by any reader of the folder. The conversation record's fields are unchanged.