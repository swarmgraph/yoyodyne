---
id: how-many-pieces-may-join-an-epic
kind: decision
title: How many pieces may join an epic without the operator grows with the members he put in it
supports:
    - v1-goals
built: built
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
      changed: 1
    - id: p0.6
      at: decision/6
      words: Status says how many have joined and how
      changed: 0
    - id: p0.7
      at: decision/7
      words: Every other rule on what may join is
      changed: 0
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-28T20:50:54.341938Z
    reason: 'yoyodyne-gyhky landed on December 28, 2026, so the limit this record decides is built. The header says built, the section on what holds until it is built becomes where it is built, and the build section becomes how it is checked. Rule 5 now settles what the record left open: a question about a split piece already handled does not stand, and a piece split from a member the operator took out is not judged. Carries the change the developer of that work proposed.'
    outcomes:
        - passage: p0.5
          outcome: already-true
          names: On main since aaccaa7d (yoyodyne-gyhky). standingQuestion in internal/epicjoin/epicjoin.go passes over a question already handled, so an answer other than inside files a new one; HasRoomAgain in internal/epicprogress/epicprogress.go leaves out a piece made from something no longer in the epic. TestTheQuestionAboutASplitTurnedAwayIsAnsweredStandsOrIsFiled and TestAPieceTurnedAwayWhoseMemberWasTakenOutIsNotJudgedAgain in internal/epicjoin/room_test.go show both.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-28T20:50:54.341938Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7576, for document-7576.1 under the automatic approval policy
---
# How many pieces may join an epic without the operator grows with the members he put in it

Part of: overview > epic-mode > epic-mode-design

Decided on December 27, 2026 by the architect, from a report by the developer of the change that lets split pieces join on their own (yoyodyne-xr97r). Built on December 28, 2026 by the change that makes the limit grow with the members (yoyodyne-gyhky), and read again from main at commit 3e6b0226.

## What was wrong

A piece that a reviewer finds asks for nothing new may join an open epic without the operator. Until this was built, at most twelve could join one naming of an epic, whatever its size.

The epic on working from the document tree (yoyodyne-k6p43) had reached twelve. Every later piece split from its members waited for the operator to add it, though a reviewer would have found it asks for nothing new. That asked him to approve routine work, which the standing goal that development runs nearly autonomously refuses.

## Decision

1. **The limit is twelve, or twice the number of members the operator has put in, whichever is larger.** It is worked out at each reading from his record of the epic: the members in that naming now.
2. **Only his own acts raise it.** A piece that joined is not a member he put in, so joining never raises the limit. The rule is held in code and no setting changes it.
3. **What counts as joined does not change.** A piece he took out still counts, and an item he adds never does.
4. **A limit that falls takes nothing out.** Where he removes members and the limit drops below what has joined, those pieces stay and no more join until there is room.
5. **A piece turned away for the limit alone is judged once there is room**, oldest first, under a new reservation. Judged inside, it joins, and any question filed about it is recorded as answered by that. Judged otherwise, that question stands with the new reason, or one is filed where none was. A question about a split piece that the Lead Product Manager had already handled was answered before this judgment, so it does not stand, and a new one is filed. A piece he kept out is not judged, and neither is one split from a member he has taken out.
6. **Status says how many have joined and how many may**, with the number worked out for that epic.

Every other rule on what may join is unchanged: the acts that may make a piece, the separate reviewer who judges it, and the refusal of anything he took out.

## Why twice the members

The limit is there so that judgments that are each a little generous cannot add up to an epic he did not name. Twelve does that for a small epic. In a large one it stops ordinary splitting instead. Twice the members lets each member be split into about three, which is what the work item size range leads to, and keeps the total tied to what he chose.

## Where it is built

- `MayJoin` in `internal/epicprogress/epicprogress.go` works out the limit. The store reads it again under its lock when a piece is about to join.
- `HasRoomAgain` in the same file says whether a piece turned away may be judged now. `JudgeForRoom` in `internal/epicprogress/store.go` begins that judgment, and writes nothing where the last place has just been taken, so no call is paid for a piece with no place.
- `internal/epicjoin/epicjoin.go` puts the waiting pieces in order, oldest first, and finds the question that still stands about each.
- Status shows both numbers under an epic once a piece has joined it. The question to the operator about a finding or a build piece turned away for the limit gives both too, worked out as things stand when it is shown.

One limit of the order is accepted. Where the provider refuses the judgment of the oldest piece, that piece waits thirty minutes before the next try, and a newer one may take the place meanwhile. Holding the place would leave every waiting piece behind one failed call. The older piece still joins when there is room again.

[Section 5 of the epic mode design](../designs/epic-mode-design.md#5-what-may-join-an-epic-piece-9) states the rest of what may join. Where that design still gives the limit as twelve, this record decides, until the architect's revision of it lands.

## Rejected

- **A larger fixed number.** It is too loose for a small epic, and stops a larger one later.
- **No limit.** Nothing would then stop many generous judgments from widening the epic.
- **A setting.** Configuration could then widen what he authorized.
- **Counting joined pieces as members.** The limit would rise each time a piece joined, and so would hold nothing.
- **Asking the operator to raise it.** It asks him to approve work already found to be inside what he named.
- **Letting a question already handled stand after a new judgment.** Its answer was given before that judgment was made, so nobody would have answered the new reason.

## How it is checked

The tests in `internal/epicprogress/epicprogress_test.go` and `internal/epicjoin/room_test.go` show that:

- an epic of two members stops at twelve, and one of twenty stops at forty;
- a piece that joins leaves the limit as it was;
- removing members takes no joined piece out;
- a piece turned away for the limit is judged after he adds a member, oldest first, and joins where it is judged inside;
- a piece he kept out is not judged again, and neither is one whose member he took out;
- a question about such a piece is answered by its joining, or stands, or is filed anew where the earlier one had been handled.
