---
id: how-many-pieces-may-join-an-epic
kind: decision
title: How many pieces may join an epic without the operator grows with the members he put in it
supports:
    - v1-goals
built: partly built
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
      changed: 3
    - id: p0.6
      at: decision/6
      words: Status says how many have joined and how
      changed: 0
    - id: p3.1
      at: decision/7
      words: A piece that depends on another piece waiting
      changed: 3
    - id: p0.7
      at: decision/8
      words: Every other rule on what may join is
      changed: 2
open_edits:
    - revision: 3
      passage: p3.1
      next: product-manager
      opened: 2027-01-01T22:47:18.695769Z
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2027-01-01T23:12:19.037922Z
    reason: Two reports on the change that asks the operator one question about room in an epic (yoyodyne-ifd.428.254). Point 5 and the section on where it is built would have been untrue once that change lands (report-5a509fadfc4dfd4e800110c8fead4d74). A piece that depends on another piece waiting for room is refused and its decision lost (report-0fe0419fc05345ace4c54201c2dcd039), so point 7 rules that it waits too and names one build piece. Read at that change's commit d70c96415; no test was run.
    outcomes:
        - passage: p0.5
          outcome: existing-work
          names: yoyodyne-ifd.428.254
        - passage: p3.1
          outcome: open
          names: product-manager
    impact:
        passages:
            - passage: p0.5
              answers:
                - item: yoyodyne-ifd.428.252
                  why: None applies. That change is on main. It made a waiting piece join on the judgment it already has, and this keeps that.
                - item: yoyodyne-ifd.428.254
                  why: None applies. This is the change that builds what the passage now says, and the text was read from its approved commit.
                - item: yoyodyne-8a8zs.17
                  why: None applies. The operator still adds an item to an epic or keeps it out with the same two acts, and what each does is unchanged.
                - item: yoyodyne-l9py6
                  why: None applies. It is about answering document approvals, proposed changes and a role's questions on the item, and no rule on what joins an epic bears on how those are answered.
            - passage: p3.1
        follows:
            - A decision to let a piece in is kept while the epic is full, so nobody makes it twice.
            - Once point 7 is built, a member split into dependent steps shows the operator every step that needs room in one question.
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2027-01-01T23:12:19.037922Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 586, for document-586.1 under the automatic approval policy
---
# How many pieces may join an epic without the operator grows with the members he put in it

Part of: overview > epic-mode > epic-mode-design

Decided on December 27, 2026 by the architect, from a report by the developer of the change that lets split pieces join on their own (yoyodyne-xr97r). Built on December 28, 2026 by the change that makes the limit grow with the members (yoyodyne-gyhky). Revised on January 1, 2027 for two changes: the one after which no reviewer judges whether a piece belongs (yoyodyne-ifd.428.252), and the one that asks the operator a single question when an epic is full (yoyodyne-ifd.428.254), read from its commit d70c96415. Point 7 was added in the same revision and is not built. No test was run for this revision.

## What was wrong

A new piece that asks for nothing new may join an open epic without the operator. Until this was built, at most twelve could join one naming of an epic, whatever its size.

The epic on working from the document tree (yoyodyne-k6p43) had reached twelve. Every later piece split from its members waited for the operator to add it, though it asked for nothing new. That asked him to approve routine work, which the standing goal that development runs nearly autonomously refuses.

## Decision

1. **The limit is twelve, or twice the number of members the operator has put in, whichever is larger.** It is worked out at each reading from his record of the epic: the members in that naming now.
2. **Only his own acts raise it.** A piece that joined is not a member he put in, so joining never raises the limit. The rule is held in code and no setting changes it.
3. **What counts as joined does not change.** A piece he took out still counts, and an item he adds never does.
4. **A limit that falls takes nothing out.** Where he removes members and the limit drops below what has joined, those pieces stay and no more join until there is room.
5. **A piece turned away for the limit alone is not judged again.** Where a role lets a piece in and there is no room, the harness records the decision, and the piece waits and starts nothing. It joins on that decision once there is room, oldest first, where its text is still the text that was decided. One that a reviewer had already judged inside, in an earlier build, joins the same way. While any piece needs room, the operator is asked one question for the epic, and the question ends when none does. One whose text has changed since, or that nobody decided, is the Lead Product Manager's to decide. A piece he kept out does not join, and neither does one split from a member he has taken out.
6. **Status says how many have joined and how many may**, with the number worked out for that epic.
7. **A piece that depends on another piece waiting for room waits with it.** Open work outside the epic still stops a piece from being let in. A piece that a role has let into the same epic, and that waits only for room, is not counted as such work. So the decision about the later piece is recorded, and the operator's question names both. The later piece joins only once every piece it depends on is in the epic or closed, even where it has waited longer. Where a piece it depends on is then decided out, or kept out by the operator, the later piece is the Lead Product Manager's to decide again.

Every other rule on what may join is unchanged: the acts that may make a piece, and the refusal of anything he took out. Who decides whether a piece belongs is settled by [the decision that the role making a piece decides](roles-decide-what-joins-an-epic.md).

## Why twice the members

The limit is there so that decisions that are each a little generous cannot add up to an epic he did not name. Twelve does that for a small epic. In a large one it stops ordinary splitting instead. Twice the members lets each member be split into about three, which is what the work item size range leads to, and keeps the total tied to what he chose.

## Why a dependent piece waits rather than being refused

One member is often split into steps that depend on one another. Refusing the later steps would show the operator only the first, so he would make room for one piece when four need it. The Lead Product Manager would also have to decide each later step again after the one before it joined. Waiting widens nothing, because every one of the pieces has been decided and each still takes a place under the limit.

## Where it is built

Points 1 to 6 are built:

- `MayJoin` in `internal/epicprogress/epicprogress.go` works out the limit.
- `DecidePiece` in `internal/epicprogress/decide.go` records a role's decision, and says that the piece waits where there is no room. It works that out again while it holds the operator's record still, so two pieces cannot take one last place.
- `HasRoomAgain` in `internal/epicprogress/epicprogress.go` says whether a waiting piece may join now. `JoinForRoom` in `internal/epicprogress/store.go` lets it in, and writes nothing where the last place has just been taken or its text has changed.
- `internal/epicjoin/pieces.go` puts the waiting pieces in order, oldest first. It calls no AI provider for any of them.
- `internal/epicprogress/room.go` works out which pieces need room, at each reading, and keeps the identifier of the question that stands. `internal/epicjoin/room.go` files the question, with one command that adds every piece it names. A piece turned away later is shown in the question that stands, and no second one is sent.
- Status shows both numbers under an epic once a piece has joined it.

Point 7 is not built. Until it is, a piece that depends on one waiting for room is refused as blocked by open work outside the epic, and its decision is not recorded.

### The build piece for point 7

One piece, about 200 to 350 changed lines with its tests, after the change that asks the one question:

- The check of outside work in `internal/epicprogress/decide.go` leaves out a blocking item that is itself decided in and waiting for room in the same epic. It looks past such an item to what that one depends on, as it does for a piece in the epic.
- A piece is not let in for room while anything it depends on is open and outside the epic. The next one that may join is taken instead.
- A waiting piece that depends on one decided out, kept out, or no longer waiting for room is a step the Lead Product Manager owes, and the operator's question leaves it out.
- Nothing new is kept in the record. All of this is worked out at each reading from the decisions and from the links in the tracker.

[The epic mode design](../designs/epic-mode-design.md) states the rest of what may join.

## Rejected

- **A larger fixed number.** It is too loose for a small epic, and stops a larger one later.
- **No limit.** Nothing would then stop many generous decisions from widening the epic.
- **A setting.** Configuration could then widen what he authorized.
- **Counting joined pieces as members.** The limit would rise each time a piece joined, and so would hold nothing.
- **Asking the operator to raise it each time.** It asks him to approve work already found to be inside what he named.
- **Judging a waiting piece again once there is room.** Its text has not changed, so a second judgment could only repeat the first or contradict it, and reviewers no longer decide what belongs in an epic.
- **Letting a dependent piece join before the one it depends on.** It would hold a place in a full epic while able to start nothing.

## How it is checked

The tests in `internal/epicprogress/epicprogress_test.go`, `internal/epicprogress/decide_test.go` and `internal/epicjoin/room_test.go` show that:

- the limit is twelve for an epic with few members, and twice the members for a larger one;
- a decision to let a piece in while there is no room is recorded, and the piece waits;
- pieces waiting for room join oldest first once he has added enough members, only as many as there is room for, and with no call to a provider;
- a piece rewritten while it waited does not join, and the Lead Product Manager decides it;
- a piece he kept out does not join;
- three pieces turned away make one question naming all three, a fourth is shown in it with no second question sent, and it ends when none needs room.

The build piece for point 7 adds tests that show:

- of two pieces where the second depends on the first, both decisions are recorded in a full epic, and one question names both;
- with room for one, the first joins, even where the second was decided earlier;
- where the first is decided out, the second leaves the question and is the Lead Product Manager's step;
- a piece that depends on open work nobody let in is still refused.