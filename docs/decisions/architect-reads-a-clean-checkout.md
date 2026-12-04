---
id: architect-reads-a-clean-checkout
kind: decision
title: The architect's conversation reads one clean checkout of main, with the reviewer's access and no more
supports:
    - design-document-upkeep
covers:
    - internal/chat/compact.go
    - internal/backend/readcheckout.go
    - internal/backend/claudecode/backend.go
    - internal/backend/codex
    - internal/chat/readcheckout.go
    - internal/gitworktree/readcheckout.go
checked_at: cdd64b82f404d278a4ed39452693cca18f5617cc
status: active
revisions:
    - action: created
      by: architect
      at: 2026-12-03T19:11:12.783994Z
      reason: 'Ruling for the architect''s access to the code (yoyodyne-vtho), asked for by the operator on December 3 at about 11:05 PST: the architect''s conversation gets the reviewer''s reading tools in one clean checkout of main at a recorded commit, with how reads are recorded, how they count toward compaction, and the build pieces that follow.'
    - action: amended
      by: architect
      at: 2026-12-03T21:26:12.699749Z
      reason: 'For the read-access piece (yoyodyne-eslc): the developer reported on December 3 that Codex''s reading profile can read the whole machine apart from the services folder. Point 6 now says the architect gets reading tools only where the sandbox keeps reads inside the checkout, so on Codex it gets none until such a profile exists, and records why relying on the October 2 acceptance was rejected. Points 1 to 5 are unchanged.'
    - action: amended
      by: architect
      at: 2026-12-03T22:34:27.992167Z
      reason: Point 5 said tool results count toward compaction through the context size the provider reports after each turn. The landed grant piece for the architect's read access (yoyodyne-eslc) counts them in bytes, added to the harness's own measure of the session against the existing session budget, which is what the point's own words about the existing rule applying unchanged meant. Read from internal/chat/compact.go at 9bda2e432b46. Point 5 now describes the code; points 1 to 4 and 6 are unchanged.
    - action: amended
      by: architect
      at: 2026-12-04T19:11:33.986317Z
      reason: 'Point 11 of the design corrections item (yoyodyne-jaxl): build piece 2 said the reviewer''s reading profile is given for every adapter that has one, which contradicts point 6 and the code at main 7398b1fe, where only an adapter whose sandbox confines reads to the checkout gives them (Claude Code yes, Codex no). The Context section also still said the code had not been read. Both now describe the code, and the build pieces say all three are built and where. Points 1 to 6 are unchanged.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-12-03T19:11:12.783994Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4785, for document-4785.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-12-03T21:26:12.699749Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4906, for document-4906.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 2
      by: harness
      at: 2026-12-03T22:34:27.992167Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4972, for document-4972.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 3
      by: harness
      at: 2026-12-04T19:11:33.986317Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5139, for document-5139.1 under the automatic approval policy
---
# The architect's conversation reads one clean checkout of main, with the reviewer's access and no more

## Context

The operator decided on December 3, 2026 at about 11:05 PST that the architect should be able to read the code. Before then every management role was refused every tool, so that text inside the evidence a role is given could not make it read unrelated local files and send them out. The architect read the repository only through the harness's repository read, at most six paths and two rounds a reply, which made a document checked against code slow and often partial. The reviewer already read one checkout with file reading, search and git commands that only read, inside the sandbox, with no network and no writes.

This record was first written from the work item and the existing designs, before the adapter's tool settings, the reviewer's sandbox profile and the code that compacts a conversation had been read. The build read them, and where they differed this record was revised to describe the code: point 5 for how tool results are counted, point 6 for Codex, and build piece 2 for which adapters give the tools.

## Decision

1. **The same access as the reviewer, and nothing new.** Each turn of the architect's conversation, whether the operator's turn or a recurring pass, is given exactly the reading tools the reviewer is given: reading a file, searching, and git commands that only read. They run inside the same sandbox, with no network from any command, no writes anywhere, and reads confined to the checkout below. No tool that writes, runs a project command, or reaches the network is given. The grant is held in code for the architect role; configuration cannot give it to another role, because configuration never grants authority.
2. **One clean checkout of main per product.** The harness keeps one checkout of the target branch, separate from the operator's own checkout and from every run's checkout, holding only what Git tracks. It is never the operator's checkout, because that may hold changes nobody has committed and files Git does not track. The harness's own state folder, the machine home and credentials are outside it and outside what the sandbox lets the session read.
3. **Moved forward only between turns.** Before a turn starts, the harness moves the checkout to the target branch's head if no other architect turn is using it; a turn that starts while another holds it reads at the same commit. The checkout never moves during a turn. Each turn records the commit it read at, and the turn's account names it, so a ruling can cite a path at that commit.
4. **What was read is recorded.** Where the provider reports its tool calls, the harness records on the turn each path read and each search made, with the commit. Where an adapter does not report them, the commit alone is recorded and the turn says so. The repository read block stays: it is the way to put a file's exact content on the record as evidence, and it is still used where a ruling rests on exact wording.
5. **Tool results count toward compaction.** What the session reads through its tools grows its context, so it counts toward the size at which the conversation is summarized, the same way delivered evidence does. The harness keeps its own measure of each provider session in bytes: every prompt it sent, every reply it got back, and the size of every result the session's tool calls returned, as the provider's stream reports it. When the next turn would take that measure past the session budget, a quarter of the 32 MiB the provider accepts in one request, the session is compacted before the turn is sent. No separate limit is added for what the tools read. The measure is an estimate: a tool call's own arguments are not counted, nor a result whose size the stream left out, which is why the budget is a quarter of the request ceiling rather than most of it.

   Revised December 3, 2026: this point first said tool results were counted from the size of the context the provider reports after each turn. That was wrong. The build counts bytes as described above, which is the existing rule this point said would apply unchanged.
6. **Only where reads are confined.** An adapter gives the architect these tools only where its sandbox keeps reads inside the checkout. Where it cannot, the architect keeps only the repository read block on that adapter. This is a real safety boundary, not a missing feature: management roles were refused tools so that text inside the evidence they read could not make them read unrelated local files, and a sandbox that lets a session read the whole machine does not hold that line even with writes and the network off.

   On Codex today the reviewer's reading profile lets a session read the whole machine apart from the harness's services folder, as the developer building piece 2 reported on December 3, 2026. So on Codex the architect is given no tools until a profile that confines reads to the checkout exists. Claude Code confines them, and the grant holds there.

   Rejected: relying on the operator's acceptance of October 2 of unconfined reads on Codex. That was given when management roles read only what they were handed; a standing tool that can read anything is a wider grant, and what the architect writes is published, so a file read by mistake could reach a published document. A Codex profile that confines reads, and what it must still let a session read so Git can run, is later design work; nothing here waits on it, and the reviewer's own Codex access is unchanged by this record.

## Alternatives rejected

- **The operator's own checkout.** It may hold uncommitted changes and untracked files, including secrets, and moves while the architect reads it.
- **A fresh checkout per turn.** Correct, but it costs a checkout on every pass for no gain; one checkout moved between turns gives the same guarantee.
- **Raising the repository read limits instead.** Every read would still be one round trip, and searching across the code would still be impossible.
- **The same access for every management role at once.** Not asked for. Each further role is its own ruling, because each reads different evidence.

## Build pieces

Each was sized to the work item size rule, about 300 to 600 changed lines. All three are built, as main read at commit 7398b1fe on December 4, 2026.

1. **The checkout keeper.** Create the product's clean checkout of main, move it between turns as decision 3 says, record the commit on each architect turn and in its account, and repair or recreate it when it is missing or dirty. Built in `internal/gitworktree/readcheckout.go`.
2. **The grant through each adapter that confines reads.** Give the architect's turns the reviewer's reading tools pointed at that checkout, only through an adapter whose sandbox keeps reads inside the checkout, as decision 6 says; every other adapter gives none and the architect keeps the repository read block. Record the paths and searches the provider reports, and count tool results toward compaction as decision 5 says. Tests show a write, a network call and a read outside the checkout each refused. Built: an adapter says it confines reads by implementing `CheckoutReadsGiver` in `internal/backend/readcheckout.go`, and one that does not implement it gives no tools. Claude Code implements it in `internal/backend/claudecode/backend.go`, and its tests in `internal/backend/claudecode/checkoutreads_test.go` show the three refusals. Codex does not implement it, and `internal/backend/codex/checkoutreads_test.go` shows it gives none.
3. **The architect's briefing.** Tell the architect the checkout exists, at which commit, and that the repository read block remains the way to record exact evidence; drop from the briefing anything it now repeats. Built in `internal/chat/readcheckout.go`, which offers the tools only when the adapter gives them, so the briefing never offers tools the turn will not hold.

## What a reviewer can check

An architect turn's record names one commit; the files its tools read were at that commit; no tool it was given can write or reach the network; no other management role was given the same tools; and an adapter that does not confine reads to the checkout gives the architect no tools at all.