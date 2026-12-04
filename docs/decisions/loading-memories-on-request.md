---
id: loading-memories-on-request
kind: decision
title: A role sees a one-line summary of every memory and loads the full text of the ones it asks for
covers:
    - internal/runstate/memory.go
    - internal/chat/memory.go
    - internal/cli/agentmemory.go
checked_at: fdaf084e3a95de765f96693e78db274d6c68af41
status: active
revisions:
    - action: created
      by: architect
      at: 2026-12-03T19:14:15.125511Z
      reason: 'Records the ruling yoyodyne-108g asks for, on the operator''s direction of Dec 3 about 11:05 PST: every memory gets a one-line summary, a turn starts from a bounded list plus memories marked or matched to the message, the rest load by name, and the budget rises to 128 KiB. Names three build pieces. Resent with one compound word reworded.'
    - action: amended
      by: architect
      at: 2026-12-04T02:10:08.107472Z
      reason: 'yoyodyne-ihd7.8: names the code this decision describes, as built on main at 16d93ff4: the memory store with its summary, mark and budget, what a turn starts from and loading by name, and the command that shows memories. The section''s text is unchanged.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-12-03T19:14:15.125511Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4788, for document-4788.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-12-04T02:10:08.107472Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5035, for document-5035.1 under the automatic approval policy
---
# A role sees a one-line summary of every memory and loads the full text of the ones it asks for

This records the architect's ruling on handing a role its notes by subject first (yoyodyne-108g). The operator decided on December 3, 2026 at about 11:05 PST: give a role the subject of every note, and let it decide which ones to load in full.

## What happens today

A role keeps memories of its own across conversations, at most 32 KiB together and at most 8 KiB each. Each turn starts with the most recently recorded memories in full, up to about half of that budget. The rest are only counted, and the role has no way to load one. So a role that keeps a memory it needs only now and then must either keep it short and recent or lose sight of it, and the budget cannot grow without making every turn cost more.

The code that stores memories and builds what a turn starts from was not read for this ruling. The first build piece reads it first, and where the code differs from what this record says of today, the code is right and the piece says so.

## The decision

1. **Every memory carries a one-line summary.** A new field, at most 160 bytes, required on every new memory and every new revision. This is the subject the operator asked for. The existing field that names the work item, document or path a memory is about keeps that job and is called its about field here. A memory recorded before this change has no summary; until the role next writes it, its summary is its first sentence cut to 160 bytes, shown as cut.
2. **A turn starts from a list of every memory.** Each memory is one line: its name, its about field, its summary, its size and the date of its latest revision. The list is held to 12 KiB. A write that would take the list past that is refused with the reason, as a write past the total budget is today, and the role compacts or retires something.
3. **Two kinds of memory are given in full without asking.** First, memories the role marked to load every turn, with a new field set on a write, up to 4 KiB together; a mark that would pass that is refused. Second, memories whose about field names a work item, document or path that the turn's message names, newest first, up to 8 KiB together; past that they are listed only.
4. **Anything else is loaded by name.** A new action in the memory block names up to ten memories. The harness returns their full text in the same reply, as it returns a repository read. A message allows at most two rounds of loading and 32 KiB a round. Text loaded in one turn is not carried into the next; a role that needs it again loads it again or marks it to load every turn.
5. **The budget rises from 32 KiB to 128 KiB.** Each memory stays at most 8 KiB. What a turn starts from is the list plus the two kinds given in full, at most 24 KiB, against about 16 KiB today. Spend grows beyond that only when a role chooses to load.
6. **The turn record says what memory cost.** It names the memories given in full, which rule gave each, and the memories loaded with their sizes, so the operator can see it beside the turn's cost.

This applies to every role that keeps memories, through the one mechanism they share.

## Alternatives rejected

- **Raise the budget and keep giving memories in full.** Every turn would pay for every memory, which is what the goal that spend follows the work forbids.
- **Search memories by words.** The harness has no such search, and a summary list answers the operator's request without one.
- **Let a cheaper model pick which memories to give.** That is an extra provider call on every turn, to save a load the role can ask for itself.

## What decided it

The operator's direction settles that the role chooses. The goal that spend follows the work settles that the list stays bounded and loading is paid only when asked. The rule that every change traces to intent settles that the turn record names what was loaded.

## Restarts and records already written

Loading changes nothing that is stored, so a restart mid-turn loses only that turn's loads. The two new fields live on each memory's record. Records written before them are read with no mark and a summary taken from their text, and are mended when the role next writes them; nothing rewrites them in bulk.

## Build pieces

Each is sized to the rule of about 300 to 600 changed lines.

1. **Record fields and budget.** Read the memory store first. Add the summary and the mark to load every turn to the record, with checks on writes. Derive the summary for older records. Hold the list to 12 KiB and the marked memories to 4 KiB, and raise the total to 128 KiB. Tests cover each refusal and the derived summary.
2. **What a turn starts from.** Replace the newest first cut with the list and the two kinds given in full, matching the about field against the work items, documents and paths the turn's message names. Record on the turn which memories were given and why. Tests cover each bound and the matching.
3. **Loading on request.** The load action in the memory block, with its rounds and bounds, results returned in the same reply, and each load recorded on the turn with its size. Update the memory section of every role's instructions to describe the summary, the mark and loading. Tests cover a load past each bound and an unknown name.

## What a reviewer can check

A turn's record names every memory given in full with its reason, and every memory loaded. No turn starts with more than 24 KiB of memory. A memory written without a summary is refused.
