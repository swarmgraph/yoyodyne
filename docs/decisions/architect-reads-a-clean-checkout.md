---
id: architect-reads-a-clean-checkout
kind: decision
title: The architect's conversation reads one clean checkout of main, with the reviewer's access and no more
supports:
    - design-document-upkeep
status: active
revisions:
    - action: created
      by: architect
      at: 2026-12-03T19:11:12.783994Z
      reason: 'Ruling for the architect''s access to the code (yoyodyne-vtho), asked for by the operator on December 3 at about 11:05 PST: the architect''s conversation gets the reviewer''s reading tools in one clean checkout of main at a recorded commit, with how reads are recorded, how they count toward compaction, and the build pieces that follow.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-12-03T19:11:12.783994Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4785, for document-4785.1 under the automatic approval policy
---
# The architect's conversation reads one clean checkout of main, with the reviewer's access and no more

## Context

The operator decided on December 3, 2026 at about 11:05 PST that the architect should be able to read the code. Today every management role is refused every tool, so that text inside the evidence a role is given cannot make it read unrelated local files and send them out. The architect reads the repository only through the harness's repository read, at most six paths and two rounds a reply, which makes a document checked against code slow and often partial. The reviewer already reads one checkout with file reading, search and git commands that only read, inside the sandbox, with no network and no writes.

This record was written from the work item and the existing designs. The adapter's tool settings, the reviewer's sandbox profile and the code that compacts a conversation were not read for it; the first build piece reads them first, and where they differ from what is said here, the code is described and this record is revised.

## Decision

1. **The same access as the reviewer, and nothing new.** Each turn of the architect's conversation, whether the operator's turn or a recurring pass, is given exactly the reading tools the reviewer is given: reading a file, searching, and git commands that only read. They run inside the same sandbox, with no network from any command, no writes anywhere, and reads confined to the checkout below. No tool that writes, runs a project command, or reaches the network is given. The grant is held in code for the architect role; configuration cannot give it to another role, because configuration never grants authority.
2. **One clean checkout of main per product.** The harness keeps one checkout of the target branch, separate from the operator's own checkout and from every run's checkout, holding only what Git tracks. It is never the operator's checkout, because that may hold changes nobody has committed and files Git does not track. The harness's own state folder, the machine home and credentials are outside it and outside what the sandbox lets the session read.
3. **Moved forward only between turns.** Before a turn starts, the harness moves the checkout to the target branch's head if no other architect turn is using it; a turn that starts while another holds it reads at the same commit. The checkout never moves during a turn. Each turn records the commit it read at, and the turn's account names it, so a ruling can cite a path at that commit.
4. **What was read is recorded.** Where the provider reports its tool calls, the harness records on the turn each path read and each search made, with the commit. Where an adapter does not report them, the commit alone is recorded and the turn says so. The repository read block stays: it is the way to put a file's exact content on the record as evidence, and it is still used where a ruling rests on exact wording.
5. **Tool results count toward compaction.** What the session reads through its tools grows its context. The harness counts it the same way it counts delivered evidence, from the size of the context the provider reports after each turn, and the existing rule for when a conversation is summarized applies unchanged. No separate limit is added.
6. **Where a provider cannot do it.** An adapter that has no reading profile for the reviewer gives the architect none either, and the architect keeps only the repository read block there. This is a real safety boundary, not a missing feature: the grant exists only where the sandbox that confines it exists.

## Alternatives rejected

- **The operator's own checkout.** It may hold uncommitted changes and untracked files, including secrets, and moves while the architect reads it.
- **A fresh checkout per turn.** Correct, but it costs a checkout on every pass for no gain; one checkout moved between turns gives the same guarantee.
- **Raising the repository read limits instead.** Every read would still be one round trip, and searching across the code would still be impossible.
- **The same access for every management role at once.** Not asked for. Each further role is its own ruling, because each reads different evidence.

## Build pieces

Each is sized to the work item size rule, about 300 to 600 changed lines.

1. **The checkout keeper.** Create the product's clean checkout of main, move it between turns as decision 3 says, record the commit on each architect turn and in its account, and repair or recreate it when it is missing or dirty. It starts by reading how the reviewer's checkout is made and confined.
2. **The grant through each adapter.** Give the architect's turns the reviewer's reading profile pointed at that checkout, for every adapter that has one, record the paths and searches the provider reports, and count tool results toward compaction as decision 5 says. Tests show a write, a network call and a read outside the checkout each refused.
3. **The architect's briefing.** Tell the architect the checkout exists, at which commit, and that the repository read block remains the way to record exact evidence; drop from the briefing anything it now repeats.

## What a reviewer can check

An architect turn's record names one commit; the files its tools read were at that commit; no tool it was given can write or reach the network; and no other management role was given the same tools.