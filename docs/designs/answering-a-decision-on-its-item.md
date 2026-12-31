---
id: answering-a-decision-on-its-item
kind: design
title: 'Answering a decision on its item: which decisions belong to a work item, how each is answered, and what is recorded'
supports:
    - v1-goals
built: partly built
parent: every-work-item-and-its-state
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-31T18:00:10.784453Z
    reason: 'yoyodyne-8a8zs.17: answers the question the piece for steps, epics, budgets and pull requests is held on. Who took an act from the page, and where, is kept in a small file of its own that nothing deciding a start reads, and neither the record of named epics nor the record of a step gains a field, because every build reads both strictly and an older scheduler would refuse the whole record and start nothing. Answers both findings on document-407.1: it now names the passages in the dashboard design, the epic mode design and the design for every work item that still describe the earlier plan, and says this one holds until they are revised; and it says correctly that the test for the record of a step lists packages and not files. The decisions window''s design is on main, so its path becomes a link. Read on main at fac24758a. No test was run.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-31T18:00:10.784453Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 409, for document-409.1 under the automatic approval policy
---
# Answering a decision on its item

Part of: overview > dashboard > dashboard-design > every-work-item-and-its-state

## What this is for

On December 29, 2026 the operator wrote of a work item's card on the dashboard: "If it's my decision, I should be able to answer it inline." The Lead Product Manager set out what that must do (yoyodyne-x3ma4), and this design says how. Where a decision about an item is the operator's, they answer it on the item's row or its card, without going to another section or to the command line.

It serves the goal that development runs nearly autonomously, so the operator's attention goes only where it is needed, the goal that the harness's surfaces read clearly, and the milestone measure of useful software for each hour of the owner's attention.

This was a section of [the design for every work item and its state](every-work-item-and-its-state.md). It moved here on December 30, 2026, because that document had reached its size limit. That design still says what the rows, the states and the front page are. Until its next revision it also still holds the old section, which says that none of this is built. Where the two differ, this one is right. Which acts the dashboard may take at all, and the grant each needs, is set by [the dashboard design](dashboard-design.md#acting-from-the-dashboard). Where who took an act is kept is set here, under [What is recorded](#what-is-recorded).

How an open decision is laid out, and what is said when it was settled somewhere else, are ruled in [the decisions window](the-decisions-window.md). This design uses what that one rules and does not repeat it.

## What is built

The code was read on main at d9142b5f0 on December 30, 2026, and again for piece 8 at fac24758a on December 31, 2026.

| Piece | What it does | State |
|---|---|---|
| 7a (yoyodyne-hc6st) | a role's question answered under Waiting on you; the item a question names; the items and the digest carried by all three kinds; words kept while typing, after a failure and after a reload | built |
| The layout of an open decision in the decisions window (yoyodyne-8a8zs.18) | ruled in the design of the decisions window | not built |
| What the decisions window says of a decision settled somewhere else (yoyodyne-8a8zs.19) | ruled in the design of the decisions window | not built |
| 7b (yoyodyne-l9py6) | the same answers on an item's row and card, and no button for a session that may not use it | not built |
| 8 (yoyodyne-8a8zs.17) | recording a step, the acts about epics and budgets, and the link to a pull request to merge | not built |

The three kinds are a document to approve, a proposed change to a document, and a question from a role. They are answered today in the window that Waiting on you opens, called the decisions window below. [The guide on deciding from the page](../guides/deciding-from-the-dashboard-page.md) says how to use it.

**What 7a left, and who builds it:**

1. Approve, Decline and Ask first are still shown to a session that may not use them, and are refused when pressed. A question already does the right thing: it shows its choices and what is needed, and no button. 7b makes the other two kinds do the same, in the decisions window as well as on the row and the card.
2. A decision made somewhere else while it is open says only that it was already decided or answered elsewhere, or withdrawn. The second of the two decisions window pieces (yoyodyne-8a8zs.19) makes that window say what was decided. 7b says the same on the row and the card, from the same reading, and builds none of it again.

## Which decisions belong to an item

The read model ties each decision to its items once, from what the decision's own record says, and sends the ties with the decision. Every surface uses them. No tie is guessed from the words of a title or a question.

| The decision | The item it belongs to | Tie built |
|---|---|---|
| A document to approve | each item the document is recorded as the design or ruling for. An item its text only mentions is not one. | yes |
| A proposed change to a document | the item its proposer was working on, which the proposal records | yes |
| A question from a role | the item the role names in the question. A question naming an item the tracker does not have is refused back to the role. A question about no item leaves it out. | yes |
| A step only a person can take | the item that declares it | piece 8 |
| A pull request a person merges | the item whose run opened it | piece 8 |
| Whether an item belongs in an open epic, where the harness has asked | that item | piece 8 |
| An epic's spent budget | the epic, and each item held by it | piece 8 |

- A decision tied to no item is under Waiting on you alone. So is a question raised before it could name one.
- A decision tied to an item is in both places. It is one decision shown twice: Waiting on you counts it once, however many items carry it.
- **An answer clears it everywhere.** Both places are drawn from the same list in the same reading, and the page takes a decision off both as soon as its answer is recorded, before the next reading arrives.

## What the row and the card show

- A row with a decision of the operator's tied to it says You decide and the question, with one button that opens the answer there. The card has the same. Only one answer is open on the page at a time, and opening another keeps the words typed in the first.
- **The open answer has the layout of the decisions window,** drawn by the same code, with its parts in the same order. Two parts differ, because the answer already stands on an item. There is no Previous, Next or count: an item with more than one decision says You decide once for each, and each opens by its own button. And the item it stands on is not named again; any other item the decision is tied to is.
- **A waiting decision never changes an item's state.** Where the item's work goes on meanwhile, such as a run going while a change its developer proposed waits, the row still says who moves the work next. Where the item can go no further without the answer, You decide takes that place. That is so for a step, a pull request, a budget and a question of joining an epic. It is also so for a document that is the item's design or ruling, while the item waits for a design or is done in a role's conversation.
- **An item outside the open epics does not say You decide by that alone.** Hundreds of items may be outside, by the operator's own choice, and nothing asks about each. Its card offers adding it to an open epic. The row says You decide only where the harness has asked whether the item belongs.
- The filter still hides what the operator chose to hide. A hidden item's decision is under Waiting on you, whose entry names the item and opens its card.
- **A decision that is a role's to make offers no act.** It is described, with who decides and the choices.

## How each is answered

| The decision | What is offered | What carries it out | The grant it needs |
|---|---|---|---|
| A document | Approve, Decline, Ask first | the conversation's own approve and decline | `own-intent` |
| A proposed change | Approve, Decline, Ask first | the code of `yoyo amendment approve` and `yoyo amendment decline` | `decide-amendments`, with `own-intent` beside it where the document is the Lead Product Manager's |
| A question | each answer it offers, as a choice; a box for the operator's own words; Ask first | the conversation's own answer, as `yoyo chat --message "answer c5.1 ..."` gives it, or `yoyo agent chat` for another role's | `own-intent` |
| A step only a person can take | a box for what they did, and Record it as done | the code of `yoyo gate record` | `direct-work` |
| Adding an item to an open epic | the open epics by title, and Add it; where the harness has asked, also Keep it out, with their words | the code of `yoyo epic add` and `yoyo epic remove` | `own-intent` |
| An epic's budget | what it has spent, its limit, and a box for the new limit | the code of `yoyo epic budget` | `own-intent` |
| A pull request to merge | a link that opens it on GitHub | the operator, on GitHub | none |

- **The two acts about epics need `own-intent`,** because they decide what the factory works on and what it may spend. `direct-work` is held by everyone who runs a harness of their own on a shared repository, and at most one person holds `own-intent`.
- **Merging a pull request stays on GitHub.** The command line has no act that merges one, and the page offers nothing the command line does not. Where a project has a person merge its changes, the harness never merges one itself, as [human merge approval](../decisions/human-merge-keeps-review.md) decided. A merge button here would merge with the harness's account, and the record would show the harness where a person was required. The row says You decide, names the request by its number, and links to it. The harness sees the merge at its next check of the forge, and the row then moves. This is the only act of the later group that stays off the page.
- **One press for the first three kinds, and one more for the later acts.** Approve is one press, and Decline and a question's answer are one press after the reason, the words or the choice. Recording a step asks once more, because that record cannot be replaced. Adding to an epic, keeping out of one and changing a budget each ask once more, because they change what may start or what may be spent. The confirmation names the item or the epic by its title.
- **A question's choices send the number of the choice,** as the command line does, so the record keeps the answer in the words it was offered in. Words typed in the box that are only the number of a choice choose it, as at the command line, and the page shows which one before sending.
- **An answer starts no turn.** As at the command line, the role is told the answer at its next turn, and the page says so.
- **An item that open work outside the epic could block** is refused by the command, which names that work and the one act that brings it all in. The page shows that refusal whole and offers that one act, with a confirmation of its own naming every item.

## What is shown is what is decided

- Every answer names the decision by its identifier and, where it is kept in a conversation, by that conversation, because a document's or a question's identifier is counted within its conversation. It also carries a digest of the text shown, worked out by the read model. For an epic's budget the text shown is the spending limit, and for a step it is the declaration.
- The harness reads the decision fresh before it does anything. Where it is no longer waiting, or its text differs from what was shown, nothing is done, and the page says which of the two it was.
- **Settled somewhere else while it is open.** The answer stays open with its buttons off and sends nothing. The row and the card say what the decisions window says of it, from the same reading, as the design of that window rules.
- **Changed while it is open.** The new text takes the place of the old one, a line says it changed, and the words typed are kept beside it. Nothing is sent until the operator presses again.
- **A new reading of the page** never closes an open answer, clears its words, moves the reader's place or takes the keyboard's focus.

## Sending, failing and finishing

- While an answer is sent its buttons are off, and it says so. A second press sends nothing.
- Where it fails, the harness's own reason stands beside the buttons and the words are kept. A role's conversation that is taking a turn refuses an answer; the page says so and to send it again once the turn has ended.
- Where the harness stopped before it answered, the page says it is not known whether the answer was taken, and reads the list again, as [the guide on deciding from the page](../guides/deciding-from-the-dashboard-page.md#when-the-answer-is-lost) says.
- Words typed are kept in the browser under the decision's own name, one draft for every place it is shown, so they survive a reload. They go once the answer is recorded. Where the decision was settled somewhere else, they can still be read and copied, and go once the reader closes the answer.
- After an answer the row stays where it is until the reader changes the filter, the order or the search, or reloads. It says what was decided and what happens next.
- A person whose token may not take the act sees the question and the choices, and what they would need, and is not shown a button that would be refused. This holds for every kind, and in the decisions window as well as on the row and the card.

## What is recorded

Each act is carried out by the code the command line runs, and writes the record the command writes. A document, a proposed change and a question already have a place in their records for who decided and where, and that stays as it is.

**The record of named epics and the record of a step gain no field.** Every build reads both strictly: a build that meets a field it does not know refuses the whole record of named epics and starts nothing, and refuses every recorded step. The dashboard may move onto a new build hours before the scheduler does. One act from the page in that time would then have stopped the factory. So after an act from the page each of these two records holds exactly what the command would have written at the same moment, and every build in service goes on reading it.

**Who acted, and where, is kept beside them,** in a file of its own in the product's state folder, `dashboard-acts.jsonl`. It has one line for each act about an epic or a step taken from the page:

| Field | What it holds |
|---|---|
| the act | adding, keeping out, a budget, or a step |
| what it was about | the epic and the items; the epic and the limit; or the item and the name of the step |
| when | the same moment, to the last digit, that the act's own record is given |
| who | the person's name, the `dashboard` namespace and the start of a digest of their token |
| where | the dashboard, or the one dashboard where the act came through that |

- **The line is written first, and then the act is taken with the same moment.** If the line cannot be written, the act is refused and nothing is done. If the act is then refused, or the harness stops between the two, the line matches nothing and no surface shows it. So an act from the page never stands without who took it.
- **A line is matched by what it is about and its moment,** both of which the act's own record already holds: when a member was added, when an item was kept out, when a budget was set, and when a step was recorded. An entry with no line was not taken from the page, and is shown as it is today.
- **Nothing that decides anything reads this file.** Only a surface that shows who acted does: the item's card, `yoyo epic list` and `yoyo gate list`, through one function of the read model. It steps over a field it does not know and a line it cannot read. Where the file or a line cannot be read, the surface says that who took the act could not be read, and everything else goes on.
- It is added to and never rewritten, under a lock of its own, by the confined writer that the answers about held documents use. Only the dashboard's own acts write it. It holds one short line for each press, so it needs no clearing out.
- It holds nothing back and says nothing is owed, so [the rule on new records of waiting work](../decisions/invariants/new-waiting-records-need-a-ruling.md) does not refuse it.

This is the way the operator's answers about documents held by epic mode are already kept, in a file beside the record of named epics, and for the same reason.

**Other designs described an earlier plan, and this one holds over them.** Until each has its next revision:

- [the dashboard design](dashboard-design.md#what-an-act-records) may still say, under What an act records, that piece 8 adds one optional field to each of the two records, and, under the operator's decisions on a work item, that these acts wait for a rule of epic mode to change;
- section 1 of [the epic mode design](epic-mode-design.md#1-the-record-of-named-epics-pieces-1-and-8) may still say that the record of named epics itself says who took the act and where;
- [the design for every work item and its state](every-work-item-and-its-state.md) may still name the same field, in its old section and in its list of build pieces.

Neither record gains a field, whatever those passages say.

**What the commands refuse today, and on the page.** The two kinds of command in piece 8 do not refuse the same things:

- `yoyo gate record`, which records a step, refuses only a process the harness launched for a role.
- `yoyo epic add`, `yoyo epic remove` and `yoyo epic budget` refuse that, and also a process the harness started itself, which includes everything under the product's launch agent. A dashboard the supervisor runs can be such a process.

Neither refusal changes. On the page, the person's own token is what shows that a person is acting. So an act about an epic is taken below the command's refusal, by the function that both the command and the page call, and only for a request carrying such a token with the grant. Recording a step is taken the same way, so that who acts is decided in one place.

[Rule 2 of the epic mode part](../parts/epic-mode.md#rules-that-must-hold) allows the three acts about epics from the page and nothing else. The test that holds the record of named epics to its list of writing files gains the one file that carries out these acts. The test for the record of a step lists packages and not files, and already allows `internal/cli`, where that file belongs, so it does not change.

## Build pieces

The two pieces of the decisions window come first, the layout (yoyodyne-8a8zs.18) and then what was decided somewhere else (yoyodyne-8a8zs.19). Their design gives their contents, sizes and tests. The two pieces below are this design's own.

1. **7b, the same answers on the row and the card** (yoyodyne-l9py6). You decide and the question on the row; the answer opened there and on the card, by the code the decisions window uses, with the layout and the words the two earlier pieces gave it; every place cleared together; the row that stays and says what follows; and no Approve, Decline or Ask first for a session that may not use them, in the decisions window too. In `internal/dashboard`, `internal/readmodel` and the guide on deciding from the page. It follows both pieces of the decisions window, because it reuses what they build.

   The development manager expects 900 to 1,200 changed lines, which is over the usual 600. It is kept as one piece because its main check is that one answer clears the row, the card and the decisions window together, and that needs all three. Where its developer expects more than 1,200, they build the card first and say so, and the row becomes a piece of its own, which then carries that check.
2. **8, the later group** (yoyodyne-8a8zs.17). Recording a step as done, adding an item to an open epic or keeping it out, an epic's budget, and the link to a pull request that waits for the operator to merge it; with the file that keeps who took each act and where. Follows 7b. The change to a rule of epic mode that it once waited for is on main. It needs no other piece to be in service first, because no record an older build reads changes. It may be built beside the two acts on an item's card (yoyodyne-8a8zs.5), and whichever lands second brings the other's acts into line on the card. About 600 changed lines.

## What a reviewer can check

- A document that answers two items is on both rows and counted once under Waiting on you, and one answer clears all three. An item the document's text only mentions carries nothing.
- A question naming an item is on that item's row. One naming none, and one raised before it could name one, are under Waiting on you alone, whatever items their words mention. One naming an item the tracker does not have is refused back to the role.
- An open answer on a row and on a card has the parts of the decisions window in the same order, without Previous, Next and the count. An item with two decisions shows both, each with its own button.
- After adding, keeping out, setting a budget and recording a step from the page, the record is byte for byte what the command writes at the same moment, and the strict reading that main had before this piece accepts it. For a document, a proposed change and a question, the record equals the command's except for who took it and where.
- The card, `yoyo epic list` and `yoyo gate list` name who took an act from the page and where. An act whose line could not be written is refused with nothing done. A line whose act was refused is shown nowhere.
- With `dashboard-acts.jsonl` unreadable, work still starts, both lists still print, and each says that who took the act could not be read.
- An answer to a decision settled somewhere else, and one to a text that changed, each do nothing and say which it was. For the first, the row and the card say what the decisions window says. The words typed are still there after either, after a failed send, after a reload and after a new reading of the page.
- Each act is refused to the shared token and to a person without its grant. For every kind, such a session sees what it would need and no button that would be refused, in the decisions window as on the row and the card.
- The command that records a step still refuses a process launched for a role, and the epic commands still refuse that and a process the harness started itself.
- A running item with a proposed change waiting stays being worked on, and its row says both that the operator decides the change and who moves the work.
- An item outside every open epic says You decide only where the harness has asked whether it belongs.
- No surface merges a pull request, and the row of one that waits for the operator links to it.
- A row or card whose decision is a role's shows no button that decides it.
- Every answer can be given by keyboard and at phone size.

## What was considered and not chosen

- **Finding a question's item from the identifiers in its words.** A question may name an item only to compare with it, and the operator would then be asked on the wrong item.
- **A state of its own for an item that waits on the operator.** An item with a run going would leave Being worked on because of a proposed change that stops nothing. The decision is said beside the state instead.
- **Taking decisions away from Waiting on you once they are on the rows.** The filter hides most items, so a decision on a hidden one would be lost, and some decisions are about no item.
- **Marking every item outside the open epics as the operator's to decide.** It would put hundreds of rows to the operator that they chose to leave out.
- **Starting the role's turn as soon as its question is answered.** The command line does not, and a turn costs money; whether it should is a change to both.
- **A layout of its own for the row and the card.** The same decision would then read differently in each place, and each change to one would have to be made again in the other.
- **Cutting words from the parent design to make room.** It would be full again at the next piece that lands.
- **A new field on the record of named epics and on the record of a step.** An older build refuses either record whole. Moving both onto the reader that steps over unknown fields first would work only once no build from before that move was still running, so this piece would wait on a second piece landing and on every part of the product moving after it, to keep something no start depends on.
- **Keeping who and where in the log of the operator's hand steps.** Its kinds are a closed list with none for these acts. A line with a new kind makes an older build refuse to list the whole log.
- **Putting who and where into the operator's words on the record.** A member added and a budget set have no words, and those of an item kept out are the operator's own.
