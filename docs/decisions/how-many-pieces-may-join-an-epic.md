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
      changed: 2
    - id: p0.6
      at: decision/6
      words: Status says how many have joined and how
      changed: 0
    - id: p0.7
      at: decision/7
      words: Every other rule on what may join is
      changed: 2
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2027-01-01T20:13:01.399525Z
    reason: The record still said a separate reviewer judges each piece, and judges one turned away for the limit again once there is room. The change that ends those judgments (yoyodyne-ifd.428.252) lets such a piece in on the judgment it already has, and leaves every undecided piece to the Lead Product Manager. The limit itself does not change. Read from that change's commit 020de8f0f; no test was run.
    outcomes:
        - passage: p0.5
          outcome: existing-work
          names: yoyodyne-ifd.428.252
        - passage: p0.7
          outcome: existing-work
          names: yoyodyne-ifd.428.252
    impact:
        passages:
            - passage: p0.5
              answers:
                - item: yoyodyne-ifd.428.252
                  why: None applies. This is the change that builds what the passage now says, so the two agree.
                - item: yoyodyne-ifd.428.254
                  why: None applies. It replaces the question about each waiting piece with one question for the epic. The passage does not say how many questions there are, and the document names that as a later build piece.
                - item: yoyodyne-8a8zs.17
                  why: None applies. The operator still adds an item to an epic or keeps it out with the same two acts, and what each does is unchanged.
                - item: yoyodyne-l9py6
                  why: None applies. It is about answering document approvals, proposed changes and a role's questions on the item, and no rule on what joins an epic bears on how those are answered.
            - passage: p0.7
        follows:
            - A piece waiting for room joins with no paid session once the operator adds members, and one that nobody decided is the Lead Product Manager's step.
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2027-01-01T20:13:01.399525Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 541, for document-541.1 under the automatic approval policy
---
# How many pieces may join an epic without the operator grows with the members he put in it

Part of: overview > epic-mode > epic-mode-design

Decided on December 27, 2026 by the architect, from a report by the developer of the change that lets split pieces join on their own (yoyodyne-xr97r). Built on December 28, 2026 by the change that makes the limit grow with the members (yoyodyne-gyhky). Revised on January 1, 2027 for the change after which no reviewer judges whether a piece belongs (yoyodyne-ifd.428.252), and read from that change's commit 020de8f0f. No test was run for this revision.

## What was wrong

A new piece that asks for nothing new may join an open epic without the operator. Until this was built, at most twelve could join one naming of an epic, whatever its size.

The epic on working from the document tree (yoyodyne-k6p43) had reached twelve. Every later piece split from its members waited for the operator to add it, though it asked for nothing new. That asked him to approve routine work, which the standing goal that development runs nearly autonomously refuses.

## Decision

1. **The limit is twelve, or twice the number of members the operator has put in, whichever is larger.** It is worked out at each reading from his record of the epic: the members in that naming now.
2. **Only his own acts raise it.** A piece that joined is not a member he put in, so joining never raises the limit. The rule is held in code and no setting changes it.
3. **What counts as joined does not change.** A piece he took out still counts, and an item he adds never does.
4. **A limit that falls takes nothing out.** Where he removes members and the limit drops below what has joined, those pieces stay and no more join until there is room.
5. **A piece turned away for the limit alone is not judged again.** One that a reviewer had already judged inside joins once there is room, oldest first, where its text is still the text that was judged. Any question filed about it is recorded as answered by that. One whose text has changed since, or that nobody decided, is the Lead Product Manager's to decide. Where a role would let a piece in and there is no room, the harness refuses and says so, and the piece starts nothing. The Lead Product Manager lets it in when there is room, or files the command with which the operator adds it. A piece he kept out does not join, and neither does one split from a member he has taken out.
6. **Status says how many have joined and how many may**, with the number worked out for that epic.

Every other rule on what may join is unchanged: the acts that may make a piece, and the refusal of anything he took out. Who decides whether a piece belongs is settled by [the decision that the role making a piece decides](roles-decide-what-joins-an-epic.md).

## Why twice the members

The limit is there so that decisions that are each a little generous cannot add up to an epic he did not name. Twelve does that for a small epic. In a large one it stops ordinary splitting instead. Twice the members lets each member be split into about three, which is what the work item size range leads to, and keeps the total tied to what he chose.

## Where it is built

- `MayJoin` in `internal/epicprogress/epicprogress.go` works out the limit.
- `DecidePiece` in `internal/epicprogress/decide.go` refuses to let in a piece there is no room for. It asks again while it holds the operator's record still, so two pieces cannot take one last place.
- `HasRoomAgain` in `internal/epicprogress/epicprogress.go` says whether a piece judged inside and turned away may join now. `JoinForRoom` in `internal/epicprogress/store.go` lets it in, and writes nothing where the last place has just been taken or its text has changed.
- `internal/epicjoin/pieces.go` puts the waiting pieces in order, oldest first. It calls no AI provider for any of them.
- Status shows both numbers under an epic once a piece has joined it. While a finding or a build piece that was judged inside waits only for room, the operator is asked about it once. That question gives both numbers too, worked out as things stand when it is shown.

One question for the whole epic, in place of one for each such piece, is a later build piece of [the decision on who decides](roles-decide-what-joins-an-epic.md).

[The epic mode design](../designs/epic-mode-design.md) states the rest of what may join.

## Rejected

- **A larger fixed number.** It is too loose for a small epic, and stops a larger one later.
- **No limit.** Nothing would then stop many generous decisions from widening the epic.
- **A setting.** Configuration could then widen what he authorized.
- **Counting joined pieces as members.** The limit would rise each time a piece joined, and so would hold nothing.
- **Asking the operator to raise it each time.** It asks him to approve work already found to be inside what he named.
- **Judging a waiting piece again once there is room.** Its text has not changed, so a second judgment could only repeat the first or contradict it, and reviewers no longer decide what belongs in an epic.

## How it is checked

The tests in `internal/epicprogress/epicprogress_test.go` and `internal/epicjoin/room_test.go` show that:

- the limit is twelve for an epic with few members, and twice the members for a larger one;
- pieces waiting for room join oldest first once he has added enough members, only as many as there is room for, and with no call to a provider;
- a piece rewritten while it waited does not join, and the Lead Product Manager decides it;
- a piece he kept out does not join;
- he is asked once about a finding there is no room for, and its joining answers that question.