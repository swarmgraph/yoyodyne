---
id: how-many-pieces-may-join-an-epic
kind: decision
title: How many pieces may join an epic without the operator grows with the members he put in it
supports:
    - v1-goals
built: proposed
parent: epic-mode-design
passages:
    - id: p0.1
      at: decision/1
      words: The limit is twelve, or twice the number
      changed: 0
    - id: p0.2
      at: decision/2
      words: Only his own acts raise it. A piece
      changed: 0
    - id: p0.3
      at: decision/3
      words: What counts as joined does not change. A
      changed: 0
    - id: p0.4
      at: decision/4
      words: A limit that falls takes nothing out. Where
      changed: 0
    - id: p0.5
      at: decision/5
      words: A piece turned away for the limit alone
      changed: 0
    - id: p0.6
      at: decision/6
      words: Status says how many have joined and how
      changed: 0
    - id: p0.7
      at: decision/7
      words: Every other rule on what may join is
      changed: 0
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-28T05:13:02.141069Z
    reason: 'Report 9e42db97 from the developer of the change that lets split pieces join on their own (yoyodyne-xr97r): twelve pieces have joined the epic on working from the document tree (yoyodyne-k6p43), so every later piece needs the operator''s own add. The ruling was first written into section 5 of the epic mode design, and the review refused that document because its closing checklist and lists of unbuilt work were not brought into line. The ruling itself was found sound. As a decision record it can be built from now, and the design goes on describing the code until the build lands.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-28T05:13:02.141069Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7472, for document-7472.1 under the automatic approval policy
---
# How many pieces may join an epic without the operator grows with the members he put in it

Part of: overview > epic-mode > epic-mode-design

Decided on December 27, 2026 by the architect, from a report by the developer of the change that lets split pieces join on their own (yoyodyne-xr97r). Read from main at commit cdc49c5b.

## What was wrong

A piece that a reviewer finds asks for nothing new may join an open epic without the operator, up to twelve pieces for one naming of the epic. The code holds twelve for every epic (`MaxJoined` in `internal/epicprogress/epicprogress.go`).

The epic on working from the document tree (yoyodyne-k6p43) has reached twelve. Every later piece split from its members now waits for the operator to add it, though a reviewer would find it asks for nothing new. That asks him to approve routine work, which the standing goal that development runs nearly autonomously refuses.

## Decision

1. **The limit is twelve, or twice the number of members the operator has put in, whichever is larger.** It is worked out at each reading from his record of the epic: the members in that naming now.
2. **Only his own acts raise it.** A piece that joined is not a member he put in, so joining never raises the limit. The rule is held in code and no setting changes it.
3. **What counts as joined does not change.** A piece he took out still counts, and an item he adds never does.
4. **A limit that falls takes nothing out.** Where he removes members and the limit drops below what has joined, those pieces stay and no more join until there is room.
5. **A piece turned away for the limit alone is judged once there is room**, oldest first, under a new reservation. Judged inside, it joins, and any question filed about it is recorded as answered by that. Judged otherwise, that question stands with the new reason, or one is filed where none was. A piece he kept out is not judged.
6. **Status says how many have joined and how many may**, with the number worked out for that epic.

Every other rule on what may join is unchanged: the acts that may make a piece, the separate reviewer who judges it, and the refusal of anything he took out.

## Why twice the members

The limit is there so that judgments that are each a little generous cannot add up to an epic he did not name. Twelve does that for a small epic. In a large one it stops ordinary splitting instead. Twice the members lets each member be split into about three, which is what the work item size range leads to, and keeps the total tied to what he chose.

## Until it is built

The code holds twelve, and [section 5 of the epic mode design](../designs/epic-mode-design.md#5-what-may-join-an-epic-piece-9) describes the code as it is, there and wherever else it says twelve. Its words that nothing raises the limit are what this record changes. The architect revises that design to state this rule when the build lands, so that it goes on describing what the code does. Until then the operator can still put a piece in himself with `yoyo epic add`.

## Rejected

- **A larger fixed number.** It is too loose for a small epic, and stops a larger one later.
- **No limit.** Nothing would then stop many generous judgments from widening the epic.
- **A setting.** Configuration could then widen what he authorized.
- **Counting joined pieces as members.** The limit would rise each time a piece joined, and so would hold nothing.
- **Asking the operator to raise it.** It asks him to approve work already found to be inside what he named.

## Build

One piece, about 300 changed lines with its tests: the limit worked out from his record, the number on status and in the question he is asked, and the judging of pieces turned away earlier.

Its tests show that:

- an epic of two members stops at twelve, and one of twenty stops at forty;
- a piece that joins leaves the limit as it was;
- removing members takes no joined piece out;
- a piece turned away for the limit is judged after he adds a member, and joins where it is judged inside;
- a piece he kept out is not judged again.