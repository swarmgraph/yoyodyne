---
id: one-wrong-tracker-action
kind: design
title: One tracker action the harness cannot accept is refused on its own, and the rest of the list is carried out
supports:
    - v1-goals
covers:
    - internal/chat/tracker.go
    - internal/chat/onewrongaction_test.go
checked_at: 7297f3ecec5722a3b9e5a17ea6561903af256c86
built: built
parent: conversations
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-26T06:31:16.231431Z
    reason: 'yoyodyne-wk3ma.3: the design said nothing was built, but commit 7f2a97e3 built all of it. Marks it built, adds the test file to what it covers, corrects the event''s name to tracker.action.refused, adds a stray field beside the list to the cases that still refuse the whole block, says the conversations part already links here, and records what was checked at 41424b1d. No rule changes.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-26T06:31:16.231431Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7198, for document-7198.1 under the automatic approval policy
---
Part of: overview > conversations

This design answers one tracker action the harness cannot accept being refused on its own (yoyodyne-ifd.430.126). It serves the goal that development runs nearly autonomously: a manager's pass that fails because one of ten actions was written wrong costs a whole pass, and twice in two days it did. On December 24 a development manager's decision on a run that stopped before its first step, and on December 25 a decision naming a run but no item, each threw away every other action in the same list.

First read at main 6857d67e. The ruling was built by commit 7f2a97e3 on December 25, 2026, and checked against main 41424b1d; see [What was checked](#what-was-checked).

## How it worked before

`decodeTrackerActions` in `internal/chat/tracker.go` decoded the whole block into one list, ran `TrackerAction.Validate` on every action, ran `admissionsInBlockProblems` across the list, and returned an error for the whole block if any of them found a problem. `splitReply` turned that error into a `TrackerError`. No action in the block was carried out, the refusal was handed back as a further round of the same message, and a second refusal went to the operator. The development manager's stopped-run decisions (`triage`) are tracker actions in this same block, so they took the same path.

Once a list had passed those checks, `performTrackerActions` already carried out each action one at a time. When one failed, it recorded that failure on that action's own outcome and went on to the next. So only the checks made before anything ran worked on the whole list.

## The ruling

1. **An action that fails its own checks is refused on its own.** `Validate`'s problems, and anything else that can be said about one action alone, refuse that action and no other. The other actions are carried out in the order the list gives them, exactly as they would have been without it.
2. **Each action is decoded on its own too.** The block is decoded first as a list of separate JSON objects (`[]json.RawMessage` under `"actions"`). Then each object is decoded strictly, with unknown fields refused, into its `TrackerAction`. An unknown field, a wrong type or a missing action name inside one object refuses that object alone.
3. **What still refuses the whole block.** Only problems that leave the harness unable to tell what was asked for, or unable to pick which actions to keep:
   - a block that cannot be split out of the reply, that is empty, that is not valid JSON, that carries a field other than `"actions"` beside the list, or that has content after the list;
   - a block over the byte limit, `MaxTrackerBlockBytes`;
   - a list with no actions, or more actions than `MaxTrackerActionsPerTurn`. Choosing which ten of eleven to keep would be the harness deciding for the role.
   These keep the path through `TrackerError`, `recordRefusedTrackerBlock`, the hand-back within the message, and the operator after a second refusal.
4. **No kind of action makes the whole list stand or fall together.** The one action that refers to another in the same list is a report handling whose request says it is `admitted` by a creation in the same block. It needs nothing new:
   - A handling that names a title no `create` earlier in the list carries is refused on its own. `admissionsInBlockProblems` reports it against that handling's position, and that position alone is refused.
   - A handling whose `create` was itself refused, or whose `create` ran and failed, fails when it runs. `resolveRequests` in `internal/chat/reportcoverage.go` finds no identifier for the title and fails the handling before anything is written, so the report stays on the list. That is the right answer: the handling is refused because what it rests on did not happen, and nothing else is.
   I considered making every `create` and the handlings that name it stand or fall together, and decided against it. The check made when the handling runs already refuses exactly the handling that depends on the missing creation, and refusing the whole list for it brings back the loss this design ends.
5. **What a refused action looks like.** It gets an outcome at its own position in the list, with the same numbering as every other outcome (`t<turn>.<position>`), so a role reading its results sees which of its actions it was. The outcome is not applied, nothing is sent to the tracker for it, and it is recorded with its own event, `tracker.action.refused`, carrying the position, the action as far as it could be decoded, and the reason. A refused action is not recorded as asked for and then failed, because nothing was tried.
6. **What the role is told.** The results round that follows every tracker block lists the refused action in its place with one plain line: which action it was (its position, its action name where one could be read, and the run, item, report, proposed change or title it named), that it was not carried out, and the reason in the harness's words. For example: "Action 3 (triage on run-1a2b3c4d) was not carried out: a decision on a run names the item the run was for, and this one names none. Nothing about it changed; issue it again corrected if you still want it." The results round then goes on with the other actions' outcomes. The role can send the corrected action within the rounds the message has left.
7. **A pass is not failed by a refused action.** A refused action is not a `TrackerError`, so it does not fail the turn or the recurring pass, does not record a refused block on the conversation, and does not count toward the operator being told after a second refusal. A pass whose only problem was one refused action is a pass that ran.

## Why not leave it whole

Refusing the whole block made sense when the role was expected to send the block again at once. But a manager's pass sends ten actions on different items, and one wrong decision on one run says nothing about the other nine. Each of the two December fixes closed one way an action could be wrong. This ruling covers every way at once, so the next new kind of wrong action costs one action, not a pass.

The safety reason for strict checks stands: what runs against the tracker is exactly what was asked for. An action the harness cannot read is still never run. Only the actions next to it now go ahead.

## What changes elsewhere

- [The tool interface design](tool-interface.md) says a block is refused whole on a bad parameter. For the tracker block, that now means a bad parameter in one action refuses that action. That line is still to be corrected in a revision of that design.
- [The conversations part](../parts/conversations.md) links to this design.

## What is built

One piece, built by commit 7f2a97e3 under yoyodyne-ifd.430.126, about 700 changed lines including the guides it updated:

- decoding each action on its own, and sorting the checks into those made on the whole block and those made on one action, in `decodeTrackerActions` and `decodeOneTrackerAction`;
- the refused outcome (`TrackerOutcome.Refused`), its event, and its line in the results round (`refusedLine`);
- tests in `internal/chat/onewrongaction_test.go`, `internal/chat/trackerstrict_test.go` and the existing tracker tests, covering:
  - a list of one wrong action and several right ones carries out the right ones, records them, and the turn and pass are not failed;
  - an unknown field in one action refuses that action alone;
  - a handling admitted by a refused `create` fails on its own and leaves its report listed;
  - a block over either limit, or one that is not valid JSON, is still refused whole;
  - the line for the refused action names its position, its action and its reason.

A reviewer checks the implementation against points 1 to 7. In particular, nothing listed under point 3 is refused one action at a time, and nothing outside point 3 refuses the whole block.

## What was checked

At main 41424b1d:

- `decodeTrackerActions` in `internal/chat/tracker.go` refuses the whole block only when it is empty, over `MaxTrackerBlockBytes`, not valid JSON or carrying a field other than `"actions"`, followed by more content, or holding no actions or more than `MaxTrackerActionsPerTurn`. Every other problem is kept against its own action, which is set aside as refused while the rest run.
- `decodeOneTrackerAction` decodes each action strictly and, where that fails, keeps what an ordinary decode could read, so the refusal can still name the action.
- `admissionsInBlockProblems` is judged across every action in the block, refused creations included, and its problems join the problems of the handling they concern.
- The event is `EventTrackerActionRefused`, written `tracker.action.refused`, in `internal/execution/event.go`.
- `refusedLine` writes the line described in point 6.