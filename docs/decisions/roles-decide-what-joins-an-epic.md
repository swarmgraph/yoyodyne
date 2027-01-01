---
id: roles-decide-what-joins-an-epic
kind: decision
title: The role that makes a piece decides whether it joins an open epic, and no reviewer does
supports:
    - v1-goals
built: partly built
parent: epic-mode-design
passages:
    - id: p0.1
      at: decision/1
      words: The role that makes a piece decides whether
      changed: 0
    - id: p0.2
      at: decision/2
      words: The act says why. The creation carries one
      changed: 0
    - id: p0.3
      at: decision/3
      words: The piece joins at once, where the harness
      changed: 0
    - id: p0.4
      at: decision/4
      words: The Lead Product Manager may stop any piece
      changed: 0
    - id: p0.5
      at: decision/5
      words: What stopping a piece does. The piece starts
      changed: 0
    - id: p0.6
      at: decision/6
      words: An edit is decided by the role that
      changed: 0
    - id: p0.7
      at: decision/7
      words: The operator is not asked about one piece.
      changed: 0
    - id: p0.8
      at: decision/8
      words: What he decided stays decided. The limit on
      changed: 0
    - id: p0.9
      at: decision/9
      words: A change request on a member's open pull
      changed: 0
    - id: p0.10
      at: decision/10
      words: This does not touch the check that a
      changed: 0
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2027-01-01T19:34:07.52144Z
    reason: 'The record said none of it was built. Its first two build pieces are on main: a role''s decision about a piece that exists (yoyodyne-ifd.428.250) and the decision made with the creation or the edit (yoyodyne-ifd.428.251). It is now marked partly built, names the work item for every piece, and says that the checks on a new piece are made once the item exists, so one that fails leaves it created and outside. None of the agreed points under Decision changes. Read on main at 5f056351f in internal/epicprogress/decide.go and internal/chat/epicwhy.go. No test was run.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2027-01-01T19:34:07.52144Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 532, for document-532.1 under the automatic approval policy
---
# The role that makes a piece decides whether it joins an open epic, and no reviewer does

Part of: overview > epic-mode > epic-mode-design

Decided by the architect on December 29, 2026, for the item asking who decides whether a piece belongs in a named epic (yoyodyne-56z8w). The first two build pieces below are on main, read at commit 5f056351f on January 1, 2027. The rest are not. Until each of those lands, [section 5 of the epic mode design](../designs/epic-mode-design.md#5-what-may-join-an-epic-piece-9) says what the code does, and this record says what it changes to.

## What changed

While epic mode is on, only work inside the epics the operator named may start. A new piece of work may join one of those epics without him. From November 29, 2026 a reviewer session that did not write the piece was paid to judge whether the epic already asks for it. A piece it judged outside was put to the Lead Product Manager or to the operator.

On December 28, 2026, about 1:50 PM PST, a reviewer had judged a repair to the dashboard's readings (yoyodyne-q0u3u) to be outside the epic it was admitted for. The operator said: "Leave it in. Also-- reviewers shouldn't make calls about whether or not a task fits into the epic."

He did not say who decides instead. His assistant reads it as the Lead Product Manager and told him so. The item records no correction from him.

## Decision

1. **The role that makes a piece decides whether it joins, in the act that makes it.** The Lead Product Manager decides for a finding and for a build piece a member's design names. The development manager decides for a piece she splits from a member, or writes in its place, and for a correction owed by a check of the whole epic or by a review comment. She may let one join only where it asks for nothing beyond what it was made from.
2. **The act says why.** The creation carries one sentence, in a field of its own, saying why the piece is inside the epic. The harness records the role, the conversation and turn, the time, the sentence and the text it was said about. A creation that would join an epic and gives no sentence is refused, and nothing is created.
3. **The piece joins at once, where the harness finds nothing against it.** The harness checks what it can check without judging: the epic is open, the piece was made by one of the five acts, what it was made from is in the epic, the operator did not take it out, it reaches no open item outside the epic, and there is room. Where one of these fails, the reply to the act says which.
4. **The Lead Product Manager may stop any piece that joined.** The pieces that joined on the development manager's word are listed once at the start of the Lead Product Manager's next turn, each with what it was made from and the sentence. The listing starts no pass, and the work does not wait for it. Her decision that a piece is out stands over the development manager's.
5. **What stopping a piece does.** The piece starts no further session, a run under way waits with its work kept, and the epic may be delivered without it. It still counts toward the limit. Stopping is refused once the piece's change has landed or is in the merge queue. She may let the piece back in later.
6. **An edit is decided by the role that makes it.** Where the Lead Product Manager or the development manager changes the title, description or acceptance criteria of a piece that joined, the update carries the same sentence and is refused without it. An edit made any other way leaves the piece waiting as a step the Lead Product Manager owes, and she decides it in or out.
7. **The operator is not asked about one piece.** He is asked only when the limit is reached: one question for the epic, naming every piece that waits for room, with the one command that adds them. No second question is filed while one stands. When there is room again, the waiting pieces join oldest first on the decision already recorded.
8. **What he decided stays decided.** The limit on joining pieces is unchanged, and so is its record of how many have joined. Only he adds members, a piece he took out cannot join again, and an item that already exists does not join by a role's act unless one of the five acts made it.
9. **A change request on a member's open pull request is repaired without a judgment.** The existing repair answers it, once, as it does with epic mode off. Whether the repaired change is right is for the ordinary review.

This does not touch the check that a finished epic delivers what its description asks (section 6 of the design), or the review of any change. Both stay with a reviewer that did none of the work.

## Why the makers decide

The Lead Product Manager already decides which epic a finding is named for, so a second opinion on the same question only added a wait. The development manager splits work the operator already agreed to, and that work should not stand still for a second decision.

Three things keep a generous decision from widening an epic he did not name: the limit, which only his own acts raise; the Lead Product Manager seeing every piece the development manager lets in; and `yoyo status`, which names each piece that joined, who decided and why. He can take out any of them with `yoyo epic remove`.

## What goes away

- The paid reviewer session for each piece, each edited piece and each change request on an open pull request, with its instructions, retries and lookups.
- The answer "cannot tell". The role that decides either lets a piece in or does not.
- The report that puts a piece judged outside to the Lead Product Manager, and the operator's question about one finding or one build piece.
- The two entries for these judgments in the list of paths that start work.

## What happens to pieces and questions already there

- **A piece a reviewer judged inside** stays in the epic, and its record keeps saying a reviewer decided.
- **A piece a reviewer judged outside, or could not tell about, with no answer from the operator,** becomes a step the Lead Product Manager owes. She decides it in or out, once. The question filed about it stops being listed as the operator's, and its thread says the Lead Product Manager now decides it.
- **A piece whose judgment was asked for and never answered** becomes the same step. No further call is made for it.
- **An answer the operator already gave** stands, whether he added the piece or kept it out.
- **A piece turned away for the limit** waits for room. Where a reviewer never judged it, it is the Lead Product Manager's step first.
- **A change request judged outside** keeps the answer the Lead Product Manager gave. One she has not answered is repaired like any other at the next check.

## How it is kept

No new file is written, and [the rule on new records of waiting work](invariants/new-waiting-records-need-a-ruling.md) needs no exception. Everything goes in the epic's entry in `epic-progress.json`:

- **A decision is the piece's outcome,** with the role added to it. The answers stay `inside` and `outside`, so an older build reads a decision as it reads a judgment.
- **The field for the session** on a piece that joined holds the conversation and turn that decided. An older build refuses an entry where that field is empty, so it is never left empty.
- **A piece stopped after it joined** keeps its place among the joined pieces with the outcome `outside`. An older build starts no developer on it and does not deliver the epic without it, which is the safe side. So the record's version does not rise.
- **The Lead Product Manager's step** is worked out from the entry at each reading: a piece in the epic, or made by one of the five acts, whose present text has no decision by a role and was not judged inside. While any is owed, it starts her pass as other steps do. A write that fails leaves the piece outside and says so, and the action in build piece 1 makes the decision again.

## Build pieces

In this order, each waiting on the one before it. Sizes are changed lines, added and deleted, with tests and documents. Each changes the words that state the old rule for what it builds, in [the guide to choosing what the factory works on](../guides/choosing-what-the-factory-works-on.md), [the short guide to one epic](../guides/epic-mode/working-on-one-epic.md), the epic mode skill and the role instructions in `internal/chat/chat.go`.

1. **A decision about a piece that exists** (yoyodyne-ifd.428.250). Built, and on main since December 31, 2026. A tracker action, `epic-piece`, names a piece, `in` or `out`, and a reason. The Lead Product Manager may use it on any piece one of the five acts made; the development manager only on her own, and never to let in one the Lead Product Manager stopped. The epic's record keeps the role and the turn, a stopped piece leaves the epic as point 5 says, and status names who decided. A role's decision about a text stands over any judgment of it, so this is useful while reviewers still judge. The rules are `DecidePiece` in `internal/epicprogress/decide.go`.
2. **The decision made with the creation or the edit** (yoyodyne-ifd.428.251). Built, and on main since January 1, 2027. The field `epic_why` on `create` and `update` is required as points 2 and 6 say, and the piece joins in that act. What a piece waits on is read from the tracker, so the checks in point 3 are made once the item exists: where one fails, the item is created, stays outside the epic, and can be let in with `epic-piece` once that is cleared. The list of pieces the development manager let in opens the Lead Product Manager's next turn. The shipped instructions for both roles, in `internal/config/builtin/v1/personas`, say the new rule. The code is `internal/chat/epicwhy.go`.
3. **No reviewer judges a piece** (yoyodyne-ifd.428.252, about 400 to 500). The joining round makes no call for a piece. Pieces with no role's decision become the Lead Product Manager's step, and the earlier questions move as the section above says.
4. **The code that judged pieces is removed** (yoyodyne-ifd.428.253, about 700 to 1,000, nearly all deleted). The instructions, the second look at a piece, the retries, the entry in the list of paths, and their tests. It is over the usual range because the code and its tests refer to each other, and half of it left behind would not pass the check for unused code.
5. **One question when the limit is reached** (yoyodyne-ifd.428.254, about 300 to 400). It replaces the question about each piece, as point 7 says, and waiting pieces join without a call when there is room.
6. **Change requests on an open pull request go straight to the repair** (yoyodyne-ifd.428.255, about 300 to 400). The judgment, its question and its entry in the list of paths go.

**This project's own copy of the instructions.** The Lead Product Manager and the development manager here read `.yoyodyne/personas`, not the shipped files. An item of its own (yoyodyne-ifd.428.256) changes those two files and nothing else. It follows build piece 2.

The architect revises the epic mode design, the epic mode part description and [the decision on how many pieces may join](how-many-pieces-may-join-an-epic.md) as the pieces land.

## Rejected

- **The Lead Product Manager deciding on every split piece first.** Each split would wait for a pass of hers, over work he already named.
- **Starting a pass for her at each piece that joins.** That would spend on a role what is no longer spent on a reviewer. Her next turn is soon enough, because the limit bounds what can join meanwhile.
- **Keeping the reviewer's answer as advice.** It is still a reviewer making the call he said reviewers should not make, and it still costs a session.
- **Asking the operator about each piece in doubt.** Routine approval is what the standing goal on running nearly autonomously refuses.
- **Taking a creation's ordinary reason as the decision.** Nothing would then show that the role had considered whether the piece belongs.
- **No limit, now that a role decides.** Many small generous decisions would then widen the epic with nobody asked.

## How a reviewer checks it

- A piece made by each of the five acts joins in that act with no provider call, and its record names the role, the turn and the sentence.
- A creation or an edit that needs the sentence and lacks it is refused, and changes nothing.
- A split piece the Lead Product Manager stops starts no developer, a run of it waits with its work kept, and the epic can be delivered without it. The development manager cannot let it back in.
- A joined piece edited by a program manager, or in the tracker by hand, waits and is named as the Lead Product Manager's step.
- A piece the operator took out joins by nobody's act but his.
- At the limit, three pieces turned away make one question; when he adds a member, the oldest joins first and no call is made.
- A record holding pieces judged inside, judged outside, asked about and never answered, and turned away for the limit gives each the outcome this record names.
- A build from before this change reads an entry holding a role's decision, and starts nothing it should not.
- No code asks a reviewer session whether a piece or a change request belongs in an epic.
