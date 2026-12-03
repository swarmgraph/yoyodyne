---
id: managing-work-as-epics
kind: design
title: 'Managing work as epics: a standing epic for factory health, and the Lead Product Manager choosing the next epics when the operator has not'
supports:
    - v1-goals
covers:
    - internal/epicscope
    - internal/maystart
    - internal/backlog
checked_at: 55f85bc6d679dbc69afd4a6a8c3a073a872fb3d4
status: active
revisions:
    - action: created
      by: architect
      at: 2026-11-25T08:10:01.292139Z
      reason: 'The design for managing work as epics (yoyodyne-5x7v): a standing factory health epic, the Lead Product Manager''s proposal and choice after the 24 hour wait, kept in a record apart from the operator''s own, and the order, defaults, reading of the standing rules and build pieces. It names only its own item, which is outside the open epic''s members, so it waits until epic mode is off or the operator adds the item.'
    - action: amended
      by: architect
      at: 2026-12-03T22:10:06.91598Z
      reason: 'yoyodyne-ihd7.8: the design for managing work as epics named no code it covers. This adds the three existing packages it builds on and changes, each confirmed present at main 55f85bc6d679: the operator''s record of named epics, the decision on what may start, and the backlog ordering. The second record package it plans is left out because it is not built yet. The section text is copied unchanged, so only the header moves.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-11-25T08:10:01.292139Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4004, for document-4004.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-12-03T22:10:06.91598Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4958, for document-4958.1 under the automatic approval policy
---
# Managing work as epics

This design answers managing work as epics (yoyodyne-5x7v). It serves the autonomy goal: the operator says once how work is chosen, and the factory goes on without waiting for each choice. It adds to the epic mode designs (yoyodyne-9k1y). Those rules stand except where this document names a change.

The operator's direction of November 24, 2026 asks for two or three epics open at once, a standing epic for factory health, and the Lead Product Manager proposing the next epics and choosing among them when the operator has not answered in time. The wait is 24 hours from when the proposal reaches the operator.

## Two records

1. **The operator's record stays the operator's alone.** The record of named epics (`internal/epicscope`) keeps its rule: only a command the operator runs writes it. It alone says whether epic mode is on.
2. **A second record holds what the Lead Product Manager decided under this direction**: proposals, epics chosen, and items joined to the standing epic. It is a new package, `internal/epicchoice`, with one file in the product's state directory, one lock, a strict reader, and a test listing the files that may open it for writing. Two writers are on that list: the harness action that carries out a tracker block of the Lead Product Manager, and the operator's epic commands. No other role's block reaches it.
3. **Every entry says it was made by the Lead Product Manager under the direction of November 24, 2026**, with the conversation turn, the time and her reason. No surface shows it as the operator's naming.
4. **The one decision on what may start reads both** (`internal/maystart`). The operator's record is asked first. The second is read only while epic mode is on. No file means no choices. If the file cannot be read, an item the operator's record holds may still start, and for any other start the decision could not be made. An item is never worked out from the tracker.
5. **Two open epics never hold one item.** A choice or a join naming an item another open epic holds is refused, naming that epic. If the operator's record later holds the item, that record decides.

## 1. The standing epic

1. **The operator names it once**, with `yoyo epic start --standing <item>`. The entry carries an optional mark in the operator's record, whose schema version stays 1. A build older than the mark refuses the file and starts nothing, so the mark is used only after every service runs a build that reads it. At most one standing epic is open.
2. **It stays open until the operator ends it.** It is never delivered, gets no review of the epic as a whole, and has no budget of its own unless the operator gives it one. Each change in it is checked and reviewed like any other.
3. **Three kinds of work join it, and nothing else by default**: a priority 0 bug, a security fix, and a repair of a broken main. The operator may add any item with `yoyo epic add`.
4. **The Lead Product Manager decides that an item is one of these**, and says which kind and why. The harness checks what it can before recording it:
   - a priority 0 bug is open, of type bug and at priority 0;
   - a security fix is open and of type bug, and her reason names what could be read, changed or run that should not be. Whether that is right is her judgment;
   - a repair of a broken main is open, and the harness's record of main's checks has a failure not followed by a pass of the same check.
5. **Leaving.** She may withdraw an item she joined, with a reason. The operator may remove any item, and she may not join one the operator removed. If an item's priority or type changes after it joined, nothing changes by itself: her next pass lists it, and she withdraws it or says why it stays. A run already started on a withdrawn item waits with its work kept, as any run outside the members does.

## 2. Proposing and choosing

### The proposal

1. **The Lead Product Manager proposes at most three epics, in order.** For each: the item, its open items, the parts of the code it touches, what the operator gets, and why now. One proposal is open at a time. A new one replaces it and starts a new wait.
2. **The operator is told directly on Slack, and status and the operator's chat show it.** The message names each epic by title, gives the command that names it and the one that declines it, offers to discuss it first, and says what happens and when if there is no answer.
3. **It has reached the operator at the first of these, and that time is recorded**: Slack accepted the direct message; `yoyo status` printed it whole at a terminal; or a turn the operator opened in chat showed it. A failed message is sent again. With no such record the wait never ends and nothing is chosen.
4. **The wait is 24 hours**, held in code. A change to it is the operator's.

### The answer

1. **Naming is the operator's own act**, with `yoyo epic start`, in the operator's own record. Naming an epic while a proposal is open closes the proposal.
2. **`yoyo epic decline <proposal>`** closes it with the words the operator gives. Nothing in it may be chosen, and an epic declined is not chosen later. The operator may still name it.
3. **A question the operator asks does not stop the clock.** The operator can decline, or end a chosen epic, at any time.

### The choice

1. **After the wait with no answer**, the Lead Product Manager may choose epics from that proposal, in its order, until three ordinary epics are open, the operator's included. The standing epic is not counted.
2. **If work runs out sooner, she may choose one.** Work has run out when the proposal has reached the operator, no run of a member is in progress or waiting to land, and no member of an open epic can start. She chooses no other from that proposal until the wait ends.
3. **She cannot turn epic mode on or off, name a standing epic, add to the operator's epics except as the epic mode design allows, or end an epic the operator named.** A choice while epic mode is off is refused.
4. **A choice records** the epic, its description whole, the open items listed as members, the proposal, whether the wait ended or work ran out, and the time. The members are fixed as for an epic the operator named, and a new piece joins by the same rule.
5. **A chosen epic is ended** by the operator at any time with `yoyo epic end`, or when delivered, as a named one is. The ending says who or what ended it. She may not choose again an epic the operator ended.
6. **The operator may take a chosen epic over** with `yoyo epic start`. The operator's record is written first, then the choice is closed as taken over. If the second write fails, the operator's record decides and the next command finishes it.
7. **`yoyo epic off` stops chosen epics with the rest** and ends none. Turning epic mode on again prints every open epic, chosen ones apart.

## 3. What wakes a role, and the order of work

### Waking

1. **A standing epic with no unfinished item does not count as open** when the decision judges a role's pass, a team branch update or anything else that asks only whether some epic is open. Whether it has one is read from the progress record the epic mode design adds (yoyodyne-9k1y.9). If that record cannot be read, the decision could not be made.
2. **An ordinary epic, named or chosen, counts as it does now.**
3. **With no epic counting as open, the Lead Product Manager gets one prompted pass for each of these and no other**: the last ordinary epic ended; a proposal's wait ended, or work ran out while one waits; a critical report addressed to that role was filed, so that a broken main or a priority 0 bug can be joined. Each is counted by its identifier, so a restart gives no second pass.
4. **A pass so allowed starts nothing else by itself.** What it joins or chooses is judged like any start.

### Order

Within the members of open epics, a freed developer slot takes:

1. work a run already wrote and kept;
2. the standing epic's work;
3. the operator's epics, in the order named;
4. chosen epics, in the proposal's order.

Within one epic the order is the backlog's: priority, then placement, then oldest admitted. A slot with labels takes its labelled work first, in this order, then falls back to the rest. The rank of each item's epic is handed to the one function that orders the backlog, so every surface shows the same order. With epic mode off no rank is handed over and the order is exactly today's.

## 4. Overlap in files

1. **There is no rule that open epics touch different files.**
2. **The proposal says where they overlap.** The harness lists the paths named in the text of two or more proposed or open epics' open items, beside the proposal. A missing path proves nothing, and the list says so.
3. **Between epics worth about the same, she proposes the one that overlaps least**, and gives her reason where she does not.
4. **Nothing is refused for overlap.** The scheduler already holds back two items over the same files, and that stands.

## 5. Defaults and goal mode

1. **The shipped default for every project is goal mode**: no record means epic mode is off.
2. **In this repository, managing work as epics is the ordinary way once the operator turns epic mode on.** No setting turns it on.
3. **`yoyo epic off` returns to goal mode.** It ends nothing.
4. **The measured internal week stays in goal mode.** It asks that no hour pass with ready work waiting and a slot idle, and epic mode keeps ready work waiting on purpose. A week in which epic mode was on at any time does not count as that week, and whoever records the week says when it was on.

## 6. How each standing rule reads in epic mode

| Rule | In epic mode |
| --- | --- |
| Work already written and kept goes first | It goes first among members of open epics. Kept work outside them waits, with nothing lost. |
| A dedicated slot falls back | It falls back to members of open epics, and stays idle when none is ready. |
| A slot with labels takes its labelled work first, with no exception | Unchanged, among members. The standing epic's work without those labels waits for a slot with none of its own ready. |
| The Lead Product Manager says when a priority 0 item is not moving | Unchanged, and it covers priority 0 items outside every open epic. |
| A defect that blocks reliable execution goes ahead of features | By priority within one epic. A priority 1 defect outside the open epics waits; a priority 0 bug joins the standing epic. |
| What makes a bug priority 0, and that other work is priority 0 only on the operator's word | Unchanged. Joining the standing epic raises no priority. |
| An item placed first | First among its priority within its epic. |
| The hold on new work summons the development manager | As the epic mode rulings say. |
| Work item size | Unchanged. |

The Lead Product Manager records in the operating rules any of these she takes up there. This document changes none of them.

## 7. Build pieces

Each is about 300 to 600 changed lines, tests included. Every piece keeps goal mode unchanged.

1. **The second record, and the decision reads it.** The package, strict reader, writer test, and membership from both records. After epic mode piece 7 (yoyodyne-9k1y.9).
2. **The standing epic.** The mark, the command, joining and withdrawing with the three checks. After 1.
3. **The proposal.** The Lead Product Manager's action, the overlap list, the message, the recorded time it reached the operator, and `yoyo epic decline`. After 1.
4. **The choice.** Both grounds, the limits, ending and taking over. After 3.
5. **The order.** The rank, in the one ordering function and the slot choice. After 2 and 4.
6. **Waking.** The standing epic's count and the three prompted passes. After 2 and 4.
7. **What people see.** Status and the guide: the standing epic with its items by kind, the proposal with its deadline, chosen epics apart from named ones, and the commands. After 4 and epic mode piece 8 (yoyodyne-9k1y.10).

## What a reviewer can check

- No role's block, the scheduler included, writes the operator's record; only the Lead Product Manager's action and the operator's commands write the second.
- With the second record damaged, a member of an epic the operator named starts and nothing else does.
- A join of a priority 1 bug, of a feature as a security fix, or of a main repair while main's checks pass is refused and writes nothing; one the operator removed is refused.
- A choice is refused at 23 hours 59 minutes with work still able to start, with no recorded time the proposal reached the operator, with epic mode off, for an epic declined or ended by the operator, and beyond three ordinary epics. At 24 hours it is accepted and recorded as hers.
- With work run out, one choice is accepted and a second refused until the wait ends.
- Ending and taking over a chosen epic each work at any time, and a failure between the two writes of taking over leaves the operator's record deciding.
- A standing epic with no unfinished item allows no pass. Each of the three events allows one, and one only across a restart. With an unfinished item, passes are allowed.
- The order is the one above with slots with and without labels. With epic mode off, the order is identical to before.

## Alternatives rejected

- **Her choices in the operator's record.** It would end the rule that only the operator's command writes it, and make the two hard to tell apart.
- **Membership of the standing epic worked out from the tracker.** Anyone able to change a priority or a label could then authorize work.
- **A rule that open epics touch different files.** The operator said it will be hard to avoid sharing files in all cases.
- **Choosing without a recorded time of reaching the operator.** The wait would be no wait if the message was never delivered.
- **Letting a passing clock choose.** A role chooses, gives a reason, and answers for it.
- **Ordering by priority across all epics.** The order the operator named them in would mean nothing.

## What this rests on

Read at main fa5c8849edee: `internal/maystart/maystart.go`; `internal/epicscope/epicscope.go`; the code asking the decision for each path in the scheduler; the code that fills developer slots; the first 49152 bytes of `internal/backlog/backlog.go`, which hold its order; the first 46490 of 490932 bytes of `internal/orchestrator/schedule.go`; and the epic mode rulings on naming an epic again.

Not read for this version: the rest of the scheduler, the operator's acts on the record, the Slack sending code, the record of main's checks, and the second part of the epic mode design, which had not landed. Where any of them differs from a ruling here, the builder stops and says so for the architect.
