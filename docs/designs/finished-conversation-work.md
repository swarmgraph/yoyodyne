---
id: finished-conversation-work
kind: design
title: Work a role finishes in its own conversation reaches the Lead Product Manager to close, as a follow-up
supports:
    - v1-goals
built: proposed
parent: follow-ups
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-25T18:39:37.293525Z
    reason: 'yoyodyne-ifd.430.57: the developer''s run stopped asking whether finished conversation work needs a new mark and list or the carrying role should close it. Decided: it is a follow-up owned by the Lead Product Manager with the existing item-closed check, so no new waiting record is added, and her existing send-back action returns an unfinished item.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-25T18:39:37.293525Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7070, for document-7070.1 under the automatic approval policy
---
Part of: overview > stopped-runs > follow-ups

## What this is for

Serves the autonomy goal: the roles run the work between the operator's intent and merged code without somebody remembering what is left. Some work items are carried in a role's own conversation rather than by a developer run; the item says so in its executor, such as `conversation:development-manager`. Only the Lead Product Manager closes work. Nothing tells her when the carrying role has finished. Recovering the stopped run of yoyodyne-9j7 was settled by the development manager at about 01:50 PDT on October 13, 2026. It then stayed open for about 17 hours while 22 of the role's passes each wrote a note saying the pass had left the item untaken (yoyodyne-ifd.430.57).

The developer of that item asked whether to build a new mark meaning "finished, waiting to be closed" with a list of its own, or to let the carrying role close the item. This design answers that.

## What it rests on

Read at commit 300b3b1c:

- the follow-up record and its store: `internal/followup/followup.go`, `internal/runstate/followup.go`, whose store adds, lists and closes follow-ups with a reason;
- the closed list of checks: `internal/followup/check.go`, which already holds the check that an item is closed;
- the tracker actions in `internal/chat/tracker.go`, where `close` needs the right to admit work to the backlog, held by the Lead Product Manager alone, and `send-back` already gives epic work back to the role that carried it;
- the record of what a recurring pass was handed and left, and the note written on an item a pass left, in `internal/orchestrator/passedover.go`;
- the rule that new records of waiting work need a ruling.

Not read: the code that builds the Lead Product Manager's sweep briefing, and the code that lists an item apart from a role's work while its children are open. A piece that finds either does something this design does not account for stops and asks the architect.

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

- She closes the item. The follow-up's check passes when the check runner next runs. The carrying role's next pass is told, as for any follow-up.
- She judges it unfinished and sends it back with `send-back` and her reason. That closes the follow-up as its owner, with her reason. The item returns to the carrying role's work to take, and the role's next pass is told her reason. The send-back action is widened from epic work to this case and needs nothing new from her.
- The carrying role withdraws it, with a reason, as whoever waits on any follow-up may.

## Alternatives rejected

- **The carrying role closes the item itself.** Closing decides that work is done, and that is the Lead Product Manager's decision, held through the right to admit work. An architect's item closes when her design lands, but that is the harness closing it on evidence it checks, not on a role's word. There is no such evidence for conversation work.
- **A label or field meaning finished, with a list of its own.** That is a second record of the same wait the follow-up already holds, and a list beside the registry, which the follow-ups design refuses.
- **The harness closes the item after a time.** No check in the follow-ups is only a time, and closing without her would remove her decision.

## Build

This project's work item size is 300 to 600 changed lines.

1. **Recording finished work** (about 400 to 550 lines): the `finished` tracker action and the `waits_on: close` entry, carried out by one function that writes the note and the follow-up, with the three refusals. The item is listed apart from the role's work while the follow-up is open, and no note saying a pass left it is written on it. Tests: each refusal writes nothing; a recorded finish writes one note and one follow-up with the owner, waiter, check and origin above; the next pass lists the item apart and writes no such note.
2. **Her heading and sending back** (about 300 to 450 lines): the heading in the Lead Product Manager's sweep briefing, built from the follow-up store, and `send-back` on such an item. Tests: an open follow-up appears under the heading with the role's reason; closing the item passes the check; a send-back closes the follow-up with her reason and returns the item to the carrying role's work, whose next pass is given her reason.

Piece 2 builds on piece 1.

## What a reviewer can check

- No new store, file or list of waiting work: finished work is a follow-up in the existing store.
- The follow-up's owner is the Lead Product Manager, never the operator.
- No role but the Lead Product Manager can close the item.
- A role cannot record another role's item as finished.