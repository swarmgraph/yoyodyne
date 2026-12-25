---
id: one-wrong-tracker-action
kind: design
title: One tracker action the harness cannot accept is refused on its own, and the rest of the list is carried out
supports:
    - v1-goals
covers:
    - internal/chat/tracker.go
checked_at: 6857d67e90cf624cc4e80b124e0a52778b6432d7
built: proposed
parent: conversations
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-25T21:08:56.641575Z
    reason: 'yoyodyne-ifd.430.126: rules that one tracker action the harness cannot accept is refused on its own and the rest of the list is carried out. Only a block the harness cannot read, or one over its byte or count limit, is still refused whole. No kind of action makes the whole list stand or fall together, because a handling that rests on a creation in the same block already fails on its own when that creation did not happen. This answers the developer''s report b07e503a. Sent again after the first send was refused for one compound word.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-25T21:08:56.641575Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7087, for document-7087.1 under the automatic approval policy
---
Part of: overview > conversations

This design answers one tracker action the harness cannot accept being refused on its own (yoyodyne-ifd.430.126). It serves the goal that development runs nearly autonomously: a manager's pass that fails because one of ten actions was written wrong costs a whole pass, and twice in two days it did. On December 24 a development manager's decision on a run that stopped before its first step, and on December 25 a decision naming a run but no item, each threw away every other action in the same list.

Read at main 6857d67e.

## How it works today

`decodeTrackerActions` in `internal/chat/tracker.go` decodes the whole block into one list, runs `TrackerAction.Validate` on every action, runs `admissionsInBlockProblems` across the list, and returns an error for the whole block if any of them found a problem. `splitReply` turns that error into a `TrackerError`. No action in the block is carried out, the refusal is handed back as a further round of the same message, and a second refusal goes to the operator. The development manager's stopped-run decisions (`triage`) are tracker actions in this same block, so they take the same path.

Once a list has passed those checks, `performTrackerActions` already carries out each action one at a time. When one fails, it records that failure on that action's own outcome and goes on to the next. So in the code as it stands, only the checks made before anything runs work on the whole list.

## The ruling

1. **An action that fails its own checks is refused on its own.** `Validate`'s problems, and anything else that can be said about one action alone, refuse that action and no other. The other actions are carried out in the order the list gives them, exactly as they would have been without it.
2. **Each action is decoded on its own too.** The block is decoded first as a list of separate JSON objects (`[]json.RawMessage` under `"actions"`). Then each object is decoded strictly, with unknown fields refused, into its `TrackerAction`. An unknown field, a wrong type or a missing action name inside one object refuses that object alone. Today any of these fails the decode of the whole list.
3. **What still refuses the whole block.** Only problems that leave the harness unable to tell what was asked for, or unable to pick which actions to keep:
   - a block that cannot be split out of the reply, that is not valid JSON, or that has content after the list;
   - a block over the byte limit, `MaxTrackerBlockBytes`;
   - a list with no actions, or more actions than `MaxTrackerActionsPerTurn`. Choosing which ten of eleven to keep would be the harness deciding for the role.
   These keep today's path through `TrackerError`, `recordRefusedTrackerBlock`, the hand-back within the message, and the operator after a second refusal.
4. **No kind of action makes the whole list stand or fall together.** The one action that refers to another in the same list is a report handling whose request says it is `admitted` by a creation in the same block. It needs nothing new:
   - A handling that names a title no earlier `create` in the list carries is refused on its own. `admissionsInBlockProblems` reports it against that handling's position, and that position alone is refused.
   - A handling whose `create` was itself refused, or whose `create` ran and failed, already fails when it runs. `resolveRequests` in `internal/chat/reportcoverage.go` finds no identifier for the title and fails the handling before anything is written, so the report stays on the list. That is the right answer: the handling is refused because what it rests on did not happen, and nothing else is.
   I considered making every `create` and the handlings that name it stand or fall together, and decided against it. The run-time check already refuses exactly the handling that depends on the missing creation, and refusing the whole list for it brings back the loss this design ends.
5. **What a refused action looks like.** It gets an outcome at its own position in the list, with the same numbering as every other outcome (`t<turn>.<position>`), so a role reading its results sees which of its actions it was. The outcome is not applied, nothing is sent to the tracker for it, and it is recorded with a new event, `tracker action refused`, carrying the position, the action as far as it could be decoded, and the reason. A refused action is not recorded as asked for and then failed, because nothing was tried.
6. **What the role is told.** The results round that follows every tracker block lists the refused action in its place with one plain line: which action it was (its position, its action name where one could be read, and the item or report it named), that it was not carried out, and the reason in the harness's words. For example: "Action 3 (triage on run-1a2b3c4d) was not carried out: a decision on a run names the item the run was for, and this one names none. Nothing about it changed; issue it again corrected if you still want it." The results round then goes on with the other actions' outcomes as today. The role can send the corrected action within the rounds the message has left.
7. **A pass is not failed by a refused action.** A refused action is not a `TrackerError`, so it does not fail the turn or the recurring pass, does not record a refused block on the conversation, and does not count toward the operator being told after a second refusal. A pass whose only problem was one refused action is a pass that ran.

## Why not leave it whole

Refusing the whole block made sense when the role was expected to send the block again at once. But a manager's pass sends ten actions on different items, and one wrong decision on one run says nothing about the other nine. Each of the two December fixes closed one way an action could be wrong. This ruling covers every way at once, so the next new kind of wrong action costs one action, not a pass.

The safety reason for strict checks stands: what runs against the tracker is exactly what was asked for. An action the harness cannot read is still never run. Only the actions next to it now go ahead.

## What changes elsewhere

- [The tool interface design](tool-interface.md) says a block is refused whole on a bad parameter. For the tracker block, that now means a bad parameter in one action refuses that action. That line is corrected in a revision of that design.
- [The conversations part](../parts/conversations.md) gains one line linking to this design, in its next revision.

## What is built

One piece, about 400 changed lines:

- decoding each action on its own, and sorting the checks into those made on the whole block and those made on one action, in `decodeTrackerActions` and `extractTrackerActions`, about 80 lines;
- the refused outcome, its event and its line in the results round, in `performTrackerActions`, `TrackerOutcome` and `renderTrackerResults`, about 70 lines;
- tests, about 250 lines:
  - a list of one wrong action and several right ones carries out the right ones, records them, and the turn and pass are not failed;
  - an unknown field in one action refuses that action alone;
  - a handling admitted by a refused `create` fails on its own and leaves its report listed;
  - a block over either limit, or one that is not valid JSON, is still refused whole;
  - the line for the refused action names its position, its action and its reason.

A reviewer checks the implementation against points 1 to 7. In particular, nothing listed under point 3 is refused one action at a time, and nothing outside point 3 refuses the whole block.