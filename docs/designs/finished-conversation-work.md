---
id: finished-conversation-work
kind: design
title: Work a role finishes in its own conversation reaches the Lead Product Manager to close, as a follow-up
supports:
    - v1-goals
built: built
parent: follow-ups
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-30T19:19:52.991699Z
    reason: 'yoyodyne-hczrn: corrects the mark, which still said proposed. The work (yoyodyne-ifd.430.57) landed on December 28, 2026 and was read against main at d08a969a6. Adds how much is built, where the code is and three things it does that the design did not say. Drops one step that was never built, the carrying role withdrawing a finish it recorded: the Lead Product Manager''s send-back already gives the same result, so the role reports it to her instead.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-30T19:19:52.991699Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 139, for document-139.1 under the automatic approval policy
---
Part of: overview > stopped-runs > follow-ups

## What this is for

Serves the autonomy goal: the roles run the work between the operator's intent and merged code without somebody remembering what is left. Some work items are carried in a role's own conversation rather than by a developer run; the item says so in its executor, such as `conversation:development-manager`. Only the Lead Product Manager closes work. Before this design, nothing told her when the carrying role had finished. Recovering the stopped run of yoyodyne-9j7 was settled by the development manager at about 01:50 PDT on October 13, 2026. It then stayed open for about 17 hours while 22 of the role's passes each wrote a note saying the pass had left the item untaken (yoyodyne-ifd.430.57).

The developer of that item asked whether to build a new mark meaning "finished, waiting to be closed" with a list of its own, or to let the carrying role close the item. This design answers that.

## How much is built

All of it, by yoyodyne-ifd.430.57, on main since December 28, 2026. It was read against main at d08a969a6 on December 30, 2026.

- `internal/finishedwork/finishedwork.go` is the one function that records a finish, its refusals, the send-back and the Lead Product Manager's heading.
- `internal/chat/finished.go` is the `finished` tracker action and `send-back` on such an item.
- `internal/orchestrator/finishedwork.go` carries out the entry in a pass's account.
- `internal/cli/finishedwork.go` joins them to the follow-up store and the tracker, and says what the carrying role's next pass is shown.
- `internal/followup/checkrun/itemclosed.go` is the check that the item is closed.

Three things the code does that the first version of this design did not say:

- An item newly recorded finished starts the Lead Product Manager's next scheduled pass, which is otherwise skipped when nothing has changed.
- Where only some follow-up records can be read, her heading, the role's own list and the answer to a send-back each say so, rather than looking complete.
- The note is written before the follow-up. A process that dies between the two leaves a note and no wait, and the role can record the finish again.

The first version also let the carrying role withdraw a finish it had recorded. No action for that was built, and on December 30, 2026 it was dropped: see the end of the decision.

## What it rests on

Read at commit 300b3b1c, before it was built:

- the follow-up record and its store: `internal/followup/followup.go`, `internal/runstate/followup.go`, whose store adds, lists and closes follow-ups with a reason;
- the closed list of checks: `internal/followup/check.go`, which already held the check that an item is closed;
- the tracker actions in `internal/chat/tracker.go`, where `close` needs the right to admit work to the backlog, held by the Lead Product Manager alone, and `send-back` already gave epic work back to the role that carried it;
- the record of what a recurring pass was handed and left, and the note written on an item a pass left, in `internal/orchestrator/passedover.go`;
- the rule that new records of waiting work need a ruling.

## The decision

**Finished work is a follow-up, not a new mark.** The carrying role records that it has finished an item, with its reason. In the same act the harness:

1. writes a note on the item saying which role finished it, when, and why;
2. writes one follow-up through the existing store. Its subject is the item. Whoever waits is the carrying role. Its owner is the Lead Product Manager. Its check is that the item is closed. Its origin is the carrying role. It blocks nothing, so its deadlines are those of the item's priority under the follow-ups design.

The act is refused, and nothing is written, when the item's executor is not the acting role's own conversation, when the item is already closed, or when an open follow-up of this kind already exists for the item.

This meets the rule on new records of waiting work through the follow-ups, one of the four lists that rule names. It adds no record, no store, no check and no second writer to any record: the follow-up store is already written by the harness alone, and this is the harness writing it for one more act.

**How the role records it.** Two ways, both carried out by one function:

- in any turn, the tracker action `{"action":"finished","id":"beads-id","reason":"why"}`, offered only to a role that carries items in its own conversation;
- in a recurring pass's account, an entry in `left` carrying `"waits_on":"close"` and the reason, beside the existing `"waits_on":"children"`.

**What the carrying role's passes do.** While the follow-up is open, the item is listed apart from the role's work to take, as an item waiting on its children already is. It is not counted as left untaken, and no note saying a pass left it is written on it.

**What the Lead Product Manager sees.** Her sweep briefing gets a heading of its own, "Finished by the role that carried it, waiting for you to close". Under it, each open follow-up of this kind is listed oldest first, naming the item, the role, when it finished, and its reason. The heading is built from the follow-up store, as every surface is built from the registry; it keeps nothing of its own.

**How it ends.**

- She closes the item. The follow-up's check passes when the check runner next runs, and the carrying role is told, as for any follow-up.
- She judges it unfinished and sends it back with `send-back` and her reason. That closes the follow-up as its owner, with her reason. The item returns to the carrying role's work to take, and the role's next pass is told her reason.

A role that finds it recorded a finish too soon tells the Lead Product Manager in a report, and she sends the item back. It has no action of its own for that. The result is the same, and she would have to be told in any case, because she may be about to close the item.

## Alternatives rejected

- **The carrying role closes the item itself.** Closing decides that work is done, and that is the Lead Product Manager's decision, held through the right to admit work. An architect's item closes when her design lands, but that is the harness closing it on evidence it checks, not on a role's word. There is no such evidence for conversation work.
- **A label or field meaning finished, with a list of its own.** That is a second record of the same wait the follow-up already holds, and a list beside the registry, which the follow-ups design refuses.
- **The harness closes the item after a time.** No check in the follow-ups is only a time, and closing without her would remove her decision.
- **An action for the carrying role to withdraw a finish.** Sending the item back already does this, so a second way would be more to build and explain for a case nobody has reported.

## Build

Both pieces were built together by yoyodyne-ifd.430.57.

1. **Recording finished work**: the `finished` tracker action and the `waits_on: close` entry, carried out by one function that writes the note and the follow-up, with the three refusals. The item is listed apart from the role's work while the follow-up is open, and no note saying a pass left it is written on it.
2. **Her heading and sending back**: the heading in the Lead Product Manager's sweep briefing, built from the follow-up store, and `send-back` on such an item.

The tests are in `internal/finishedwork/finishedwork_test.go`, `internal/chat/finished_test.go`, `internal/orchestrator/finishedwork_test.go`, `internal/cli/finishedwork_test.go` and `internal/followup/checkrun/itemclosed_test.go`. They show that each refusal writes nothing; that a recorded finish writes one note and one follow-up; that the next pass lists the item apart and writes no note saying it was left; that the item appears under her heading with the role's reason; that closing the item ends the follow-up and tells the role; and that a send-back closes the follow-up and gives the role's next pass her reason.

## What a reviewer can check

- No new store, file or list of waiting work: finished work is a follow-up in the existing store.
- The follow-up's owner is the Lead Product Manager, never the operator.
- No role but the Lead Product Manager can close the item.
- A role cannot record another role's item as finished.
