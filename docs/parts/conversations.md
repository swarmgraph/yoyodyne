---
id: conversations
kind: part
title: 'Conversations: how a management role is spoken to, turn by turn, and what each turn is briefed with'
supports:
    - design-document-upkeep
covers:
    - internal/chat
    - internal/contextbundle
checked_at: 13b98f72a38323409382a192b6c04e29b7c0b132
parent: overview
passages:
    - id: p8.1
      at: rules-that-must-hold/1
      words: Rules 1 to 5 are as the chats
      changed: 10
    - id: p8.2
      at: rules-that-must-hold/2
      words: Nothing a role's reply asks for is carried
      changed: 8
    - id: p8.3
      at: rules-that-must-hold/3
      words: A message's rounds end when a round asks
      changed: 8
    - id: p8.4
      at: rules-that-must-hold/4
      words: Results not yet delivered to the role are
      changed: 8
    - id: p8.5
      at: rules-that-must-hold/5
      words: One process holds a conversation at a time.
      changed: 8
    - id: p8.6
      at: rules-that-must-hold/6
      words: A recurring pass sets the conversation's own session
      changed: 9
    - id: p8.7
      at: rules-that-must-hold/7
      words: A document a role writes is checked for
      changed: 10
    - id: p8.8
      at: rules-that-must-hold/8
      words: Before a turn is sent, it is measured
      changed: 8
    - id: p8.9
      at: rules-that-must-hold/9
      words: 'Briefing sections give way in this order: shipped'
      changed: 8
    - id: p8.10
      at: rules-that-must-hold/10
      words: A section that gives way keeps its heading,
      changed: 8
    - id: p8.11
      at: rules-that-must-hold/11
      words: A recurring pass keeps the product intent and
      changed: 8
    - id: p8.12
      at: rules-that-must-hold/12
      words: A work item's briefing carries the item first,
      changed: 8
    - id: p8.13
      at: rules-that-must-hold/13
      words: A reference the work item's own text names
      changed: 8
    - id: p8.14
      at: rules-that-must-hold/14
      words: Where a work item's notes do not fit,
      changed: 8
    - id: p8.15
      at: rules-that-must-hold/15
      words: A reviewer's briefing reads every reference at the
      changed: 8
status: active
revision: 10
changed:
    action: amended
    by: architect
    at: 2026-12-30T10:38:24.876028Z
    reason: The change that lets a new conversation take over from the old one (yoyodyne-krmuo) is on main at 9c4c209c. Conversation.TakeOver copies the count of returned runs into the new conversation, so rule 6 no longer counts them within one conversation. This replaces document-52.1, which was 47 bytes over the size limit; the paragraph above the rules and two phrases of rule 6 are shortened to fit, with no change of meaning.
    outcomes:
        - passage: p8.1
          outcome: wording-only
        - passage: p8.7
          outcome: existing-work
          names: yoyodyne-krmuo
    impact:
        passages:
            - passage: p8.7
              answers:
                - item: yoyodyne-iwxob
                  why: it brings this part into agreement with the code on the turn limit and the count of waiting places, and nothing it asks for rests on whether returned runs are counted within one conversation or across a replaced one
                - item: yoyodyne-075y2
                  why: it concerns a pass's missing closing account, which is rule 5, and nothing in it rests on the count of returned runs
        follows:
            - a role whose conversation is replaced does not get three fresh tries at a document that automatic publication had stopped
approved:
    policy: approvals.designs
    revision: 10
    by: harness
    at: 2026-12-30T10:38:24.876028Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 65, for document-65.1 under the automatic approval policy
---
# Conversations: how a management role is spoken to, turn by turn, and what each turn is briefed with

Part of: overview

## What the part does

A conversation is how a person, or a recurring pass, talks to one management role: the Lead Product Manager, the development manager, the architect, or a program manager. It is not a run. It has no worktree, no checks and no reviewer. It shares the provider boundary, the event log and a durable record with runs, so a later process carries on where the last one stopped.

This part does eight things:

- Turns one message into one or more provider turns. Each reply is split into prose and typed blocks, each block is checked against the role's authority, what is allowed is carried out, and the results go back to the role until it asks for nothing more.
- Starts each recurring pass in a provider session of its own, from a briefing held to a bound.
- Gives a new conversation what the one it replaces left unfinished (`takeover.go`).
- Fits a briefing to what the provider serving the turn accepts, letting sections give way in a fixed order and saying what gave way.
- Assembles the briefing a developer or reviewer reads for one work item: the item, the product intent, the documents covering the code it touches, and what the item names. Under a covering document found to contradict another document, a developer's briefing quotes both passages.
- Opens every turn of every role with one line counting the documents found contradicting another document, naming those covering code, read afresh each turn from the record of document checks. While epic mode is on, the line names apart every one of them that no open epic covers, which is held until epic mode ends and which the document upkeep run does not revise until then.
- Puts the documents held for the development manager's decision in front of every ordinary turn of her conversation that carries no whole briefing, as the same list her pass is given: each held document, its revision, the writer's reason, and each returned run that stopped its publication, by name and with what it found. Where that list cannot be read, the turn says so plainly and tells her not to decide a held document until it is shown.
- Hands every governed document it carries, in a work item's briefing and in a role's, with one line under its heading: its level in the document tree, its size below the header against its level's limit, the room left, the documents above it, and, with less than a tenth of the limit left, the words split rather than add. A file with no document header, and a directory index, gets no line.

The same entry point serves the interactive console, a single message from the command line, and every recurring role pass.

## Rules that must hold

Rules 1 to 5 are as the chats folder's own map states them; the conversation code was not read for them. Rule 6's limits and count were read in `internal/runstate/conversation.go` and `takeover.go` at main 13b98f72. Rules 7 to 14 were read in the code.

1. Nothing a role's reply asks for is carried out before its block has been checked against that role's authority. A block that cannot be read is refused alone, recorded, and told to the role with the round's results.
2. A message's rounds end when a round asks for nothing more, or when the spending decision refuses the next turn. A tool that reaches its round limit allows one closing turn after it.
3. Results not yet delivered to the role are kept on the conversation's record, so a later process can deliver them. They are removed only once a turn has delivered them.
4. One process holds a conversation at a time. A recurring pass that finds it held records a miss, not a failure. A wait for a usage limit or a provider outage puts the conversation down before sleeping and takes it back afterwards, so another process can use it meanwhile.
5. A recurring pass sets the conversation's own session aside and starts a provider session of its own, and puts the conversation's session back when the pass ends. Opening the conversation puts it back for a pass whose process died. The start of a pass is held to its bound before anything is recorded. A turn that gives no closing account is asked for it once. If the last account given said there is more to do, the pass goes on; a second turn in a row without one ends it. A refused account is asked to be corrected once a pass.
6. A document a role writes is checked for where it is filed, for coined words and for broken links before it is recorded. While epic mode is on, a document inside no open epic is refused before any other check, except a revision that only adds links to children its writer has open follow-ups for; it takes a waiting place like any other. Each document keeps one waiting revision, and each role at most eight waiting documents; one written past that is kept until a place frees. A document that passed its checks and review and only waits in the merge queue takes no place; if the queue hands it back it counts again, and a role then over eight keeps what it has and is refused only a new one. A document that waits only because epic mode will not publish it takes a place from every new document except one that answers an item of an open epic. A conversation's record keeps at most sixteen waiting documents, whatever each waits on. After three returned runs for one document, counted on across a replaced conversation, its next revision is held for the development manager.
7. Before a turn is sent, it is measured against the input limit of the endpoint that will serve it. Replayed history is shortened first, then the briefing gives way. If what never gives way is still too large, the turn is refused as too large. A refusal for size from the provider is retried once.
8. Briefing sections give way in this order: shipped documentation, command help, decision records, designs, architectural invariants, directory indexes, then product intent; within one kind the longest goes first. The header and its rules, the section saying whether a brief and goals are recorded, the work items, the docket, the lists of what was left out or malformed, and any document carrying the standing goals never give way.
9. A section that gives way keeps its heading, says in place what became of it, and is listed at the end of the briefing with how to read it in full. Part of a section is kept only where at least 4 KiB of it would survive; otherwise it is left out whole.
10. A recurring pass keeps the product intent and the directory indexes whole and leaves every other document out, listed. A pass an event of a named epic started also leaves out the work items, the docket and what the product ships, and closes with a note saying how to read any of them by name.
11. A work item's briefing carries the item first, then the product intent up to its share of the budget, then the documents covering the code it touches, with part descriptions first, then guides, then every other covering document, then what the item names. What it costs to say a reference was left out is reserved before any reference is read, so the briefing is never silent about one.
12. A reference the work item's own text names never fails the briefing: one that does not resolve, or does not fit, is stated as left out. Only a reference the caller requires fails it. A reference too large to carry whole is carried as whole sections, chosen by how much of the item's vocabulary they hold, kept in the document's order, with a marker at every gap. A document with no headings is left out rather than cut mid sentence.
13. Where a work item's notes do not fit, the oldest notes are dropped and a marker says how many and how much. The description and the acceptance criteria are never cut. An item that does not fit with none of its notes is refused, and the run stops as over its context bound.
14. A reviewer's briefing reads every reference at the change's recorded base commit. Intent kept in a companion repository is read at that repository's recorded commit where one is given, never from its checkout. The line naming what an item waits on always says nothing waits when nothing does.

## What it connects to

- The provider backends, through the same boundary runs use, and the failover that moves a turn to another model or account.
- The durable conversation record and the event log, kept by the run state.
- The tracker, which it reads and writes on the role's behalf.
- The document publisher and the merge queue, which carry a confirmed document to the target branch and return a refused one to its owner.
- The scheduler, whose watching session runs a conversation's document step with no turn and no provider call, at most every five minutes, for a conversation holding a document something held back (`internal/orchestrator/documentoffers.go`, `internal/cli/documentoffers.go`). It takes the conversation's hold without waiting, and opens it with no briefing gathered.
- The spending decision, which grants each turn, and is asked again with the operator's pause read immediately before every provider attempt the turn makes: the first, a move to the fallback, a retry after a wait or for size, and the reading helper's call. A side thread's turn and the answer to another role's question ask the same way before each attempt, the fallback included. An attempt already running when the pause is placed finishes.
- The recurring triggers in the orchestrator and the command line, which open a pass, wake the role and record misses.
- The reading helper, MCP calls, run inspection and factory health observations, each carried out when a role asks for one.
- The document check, which holds every written document to the coined words and link rules.
- The documents filed under this part, which say in more detail how parts of it were decided, built and used:
  - [The architect's recurring pass over what landed](../designs/architect-loop.md)
  - [MCP tools called through the harness](../designs/mcp-tools-through-the-harness.md)
  - [The program manager and its lanes](../designs/program-manager.md)
  - [Tools: one interface for what the harness does on a role's behalf](../designs/tool-interface.md)
  - [Scheduled message intake](../designs/scheduled-message-intake.md)
  - [One tracker action the harness cannot accept is refused on its own, and the rest of the list is carried out](../designs/one-wrong-tracker-action.md)
  - [A block sent as a tool call is kept until the role writes it or drops it](../designs/block-sent-as-a-tool-call.md)
  - [Refreshing a resumed session](../designs/refreshing-a-resumed-session.md)
  - [Items a pass lists apart](../designs/waiting-apart-in-a-pass.md)
  - [The architect's conversation reads one clean checkout of main, with the reviewer's access and no more](../decisions/architect-reads-a-clean-checkout.md)
  - [A role sees a one-line summary of every memory and loads the full text of the ones it asks for](../decisions/loading-memories-on-request.md)
  - [A rebuilt conversation starts from a small briefing](../decisions/rebuilt-conversations-start-small.md)
  - [The conversation](../guides/conversation/the-conversation.md)
  - [How fresh the conversation's picture is, and how to refresh it](../guides/conversation/how-fresh-the-picture-is.md)
  - [The conversation from Slack and on a terminal](../guides/conversation/slack-and-the-terminal.md)
  - [Steering the work, and directives](../guides/conversation/steering-the-work.md)
  - [Proposals, and keeping the backlog true](../guides/conversation/proposals-and-the-backlog.md)
  - [Talking to the other agents](../guides/conversation/the-other-agents.md)
  - [Program managers](../guides/conversation/program-managers.md)
  - [Reading what the recurring tasks found with yoyo sweeps](../guides/reading-what-the-recurring-tasks-found.md)
  - [Setting up scheduled message intake](../guides/setting-up-message-intake.md)

## Where its code is

The conversation loop, authority checks, document writes, memory, compaction, recurring pass starts and every tool a role asks for are in the chats folder, `internal/chat`, which keeps its own map of where each of these lives. Assembling a briefing, fitting it to a provider and leaving documents out of a recurring pass are in the context bundle folder, `internal/contextbundle`.

This description does not yet cover, and was written without reading:

- the conversation code itself, beyond its folder's map;
- tracker actions and how their results are rendered;
- proposals, concerns, admission and the console's questions;
- the console, its commands and what a command typed during a turn does;
- development manager decisions on stopped runs and clear ups;
- asks between roles, reports and lane reports;
- usage limit and outage waits, and failover;
- how the product briefing is assembled: the intent section, the shipped documentation, the docket window and its position.

A developer changing any of those reads the code first, and adds what it does here in the same change.

## How to test it

Run the project's Go tests for the chats folder and the context bundle folder. A change to the order sections give way needs a test that a document carrying the standing goals never gives way. A change to how a pass starts needs a test that the conversation's session is put back after the pass and after a process that died. A change to how notes are cut needs a test that the marker still fits what is charged for it.

## Known traps

- **Read the folder's map first.** The conversation code's main file is about 6,900 lines and its tracker file about 2,800. The map names each function to search for.
- **The unchanging opening of a pass's briefing is cached by the provider.** It is sent after the instructions on every round of a pass so later passes read it from the provider's cache. Changing its text every pass spends that saving.
- **Notes with no heading of their own.** Some notes the briefing writes follow the shipped documentation with no heading. Splitting on headings alone would attach them to the last document above them, so fitting cuts a section short where one begins.
- **Work item notes are append only.** A note may name a path outside the repository or a document that has since grown. That must never stop a run from starting, which is why such a reference is stated as left out and never fails the briefing.
- **One endpoint takes much less than the briefing allowance.** Codex accepts at most 1,048,576 characters of input, instructions and turn included, so fitting is what keeps a turn on it from being refused.
- **A rebuilt turn starts small and is held to two limits.** A rebuild carries the picture as a recurring turn starts from it, the product intent, directory indexes, work items and docket whole and every other document left out and listed (`contextbundle.RebuildContext`), and a turn carrying a refresh as changes has the changes replaced by a short note (`withoutCarriedChanges`), since the rebuild already carries the new picture. Where even that does not fit beside the turn within the 4 MiB the conversation allows one turn, the product intent gives way before what was said, and a turn whose own message carries the whole picture has that picture shortened the way a first turn's is; and the endpoint's own smaller limit is then met by the ordinary fitting, which recognises the picture a rebuild carried and shortens it again from what a rebuild starts from, never from the whole picture, so nothing a rebuild left out comes back. A turn that still cannot fit is kept on the conversation's record, and status lists the conversation as stopped until a turn is served.
- **What a rebuild carried is what is kept as received.** After a rebuilt turn succeeds, the picture it carried is kept as the one the agent last received, marked as in the rebuilt form, and the next refresh cuts the new picture to that form before comparing (`deliveredPicture`, `refreshPrompt`). A typed turn whose refresh would be larger than a rebuild's picture is compacted for that reason (`compactionPictureMoved`). A recurring pass's picture is never kept as received, because its session is its own.
- **A conversation's picture crosses processes as text.** Fitting reads the briefing back as text for that reason, not from the structure it was built from.
