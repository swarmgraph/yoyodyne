---
id: every-work-item-and-its-state
kind: design
title: 'Every work item and its state: one view on the front page, and one reason for each item that has not started'
supports:
    - v1-goals
covers:
    - internal/readmodel/stall.go
    - internal/readmodel/stalllines.go
    - internal/readmodel/factorystall.go
    - internal/readmodel/notstarted.go
    - internal/readmodel/workitemplaces.go
    - internal/readmodel/workitemstates.go
    - internal/dashboard/assets/dashboard.js
    - internal/dashboard/assets/shell.html
    - internal/dashboard/assets/work-items.js
checked_at: 7596b2cf119ca05d5235736ba2b513c7a03c1f6e
built: partly built
parent: dashboard-design
status: active
revision: 7
changed:
    action: amended
    by: architect
    at: 2026-12-31T03:07:06.834355Z
    reason: 'Carries the approved change from the piece that put the view on the front page (yoyodyne-8a8zs.4, on main as d896ef1a9): the view is on the front page and the old address leads to it, Documents being published stands directly under the view and before Roles at work, and the deleted page file leaves the list of covered files. Also says what the code on main at 7596b2cf1 does and this design left out: an item whose handed back change the development manager decided to split is covered by its smaller pieces while one is open, and goes back to Handed back when the last one closes; and entries about one unfinished item are left out of Waiting on a decision and shown whole on that item''s card. The account of what is built is brought up to date. No piece that is left changes what it asks for. No test was run.'
approved:
    policy: approvals.designs
    revision: 7
    by: harness
    at: 2026-12-31T03:07:06.834355Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 321, for document-321.1 under the automatic approval policy
---
Part of: overview > dashboard > dashboard-design

## What this is for

On December 27, 2026, at about 17:27 PST, the operator looked at the dashboard and asked why it said nothing was running. Three items were under way: two at GitHub's checks and one landing. The page was then divided by stage, so an item moved from section to section as it went, and `yoyo status` called an ordinary wait a stall in the same minute.

He then asked for this, in his own words: "I think instead of the "Running now" panel (and probably some others), I'd like a view of all work items in the system, with their states. It should have a pop up filter menu which, by default, hides items in 1,2, and 6. [...] It should have a link at the top with that state diagram for users to get an explanation."

His assistant made a prototype, and that evening his answer on it was passed on: "Please send that prototype for a design. The state diagram should be updated if there are changes in available states or how they move." So the prototype is the basis of this design, and the second sentence is a standing requirement, met in the section on keeping the diagram true.

On December 29, 2026 the operator used the view and wrote of one item's card: "This is confusing -- can you say why it's stopped? It says 'needs a decision' but there's no context on what the decision is. If it's my decision, I should be able to answer it inline." The section on answering a decision on its item, and what this design says of an item marked in progress with no run, come from that.

This design answers the front page item (yoyodyne-nznjq) and the item on false stalls (yoyodyne-s1x5e) together, because both need the same states and the same reasons. It serves the goals that the harness's surfaces read clearly and that the operator can see what the system does on their behalf, and the milestone measure of useful software for each hour of the owner's attention. It sits under [the dashboard design](dashboard-design.md), whose rules hold here except where this design names one it changes. It was written from the code on main at bd36f0f4, and the states and moves were read again as it was revised, last at 7596b2cf1 on December 30, 2026.

The operator was told the main differences between this design and the prototype. He did not object to them, and he did not rule on them one by one.

**How much is built,** on December 30, 2026: the view, first on a page of its own (yoyodyne-8a8zs.1) and now on the front page (yoyodyne-8a8zs.4); its choice of order by state, priority or time in state (yoyodyne-8a8zs.16); one reason for each ready item (yoyodyne-s1x5e); what a decision is and who makes it (yoyodyne-15vri); and the times, with the list of documents being published (yoyodyne-8a8zs.3). The diagram and the moves, the two later orders, the list on the command line, the two acts on the card, and answering a decision on its item are not built. The section on build pieces names the item for each.

## The view

This is a sketch of the front page at desktop width:

```
yoyodyne        read at 17:44 PST      Waiting on you: 1     Backlog  Delivery  Design documents

Waiting on you (1)
  Approve the revision of the brief ...                     [Approve] [Decline] [Ask first]

Work items                                                  What the states mean
No developer is working right now. 2 pieces are at GitHub's checks and 1 is landing.
[Filter]  [Search        ]  Sort by: priority
Showing 10 of 4,107. The filter hides 4,097: held back, ready, merged and closed.  Show all

P1  Owner document page: talk with a role          Being worked on
    yoyodyne-vccte                                 [=][=][=][ ][ ]  Step 3 of 5
                                                   in GitHub's checks, since 17:12 PST (32 minutes)
                                                   GitHub moves it next
P1  The document header keeps the outcomes         Approved
    yoyodyne-qf41w                                 [=][=][=][=][ ]  Step 4 of 5
                                                   landing, since 17:41 PST (3 minutes)
                                                   the harness moves it next
```

The rows and counts in the sketch are examples. On a phone each item is the same lines in one column.

- **Every work item appears once,** in exactly one state. The rule that no list shows more than 10 rows on load does not apply to this view. It shows 100 rows at a time, with a button for the next 100.
- **Each row gives** the priority, the title with the identifier after it in smaller type, the main state by name, five small bars with words saying which step the item has reached, the detail within that state, when it entered that state and how long ago, and who moves it next or which item it comes after, by title. An item the Lead Product Manager placed first says so. Choosing a row opens the item's card.
- **An item that needs a decision says which one.** Its row says who decides and the question, in one or two plain sentences, such as The development manager decides, and never a role's name alone. Its card also says what happened that raised the question, each choice with what follows from it, and since when. The words come from the kind of stop, in the read model, so the page, `yoyo status` and its lists say the same. A kind with no words written for it says what is known and that the choices are not recorded, and a test fails until somebody writes them. Where the decision is the operator's, the row says You decide, and it is answered there, as the section on answering a decision says.
- **No row carries a state's number.** The numbers of the main states appear only in the filter and in the state diagram. The Lead Product Manager decided this on December 28, 2026, because Approved is state 5 and step 4, and both numbers on one row would contradict each other.
- **The Filter button opens a menu** with a checkbox and a count for each main state, each detail within a state, and each priority. On first load, states 1, 2 and 6 are hidden, as the operator asked, and so is Closed with no merge recorded, since such work is over. The browser keeps the reader's choice; one button returns to the first setting.
- **One detail of state 1 is shown on first load: cannot be read.** This is an exception to the operator's words, which hide state 1. Such an item might be in any state, being worked on included, and the harness does not know which. Hidden, it would be one of hundreds in a count, and a fault in the records would look like an item nobody is ready for. It has its own row, with the reason it could not be read.
- **A line above the rows always says how many items are hidden** and in which states, by name. A search looks at title and identifier over every item. Where it matches only hidden items it says so and offers to show them.
- **One control chooses the order:** priority, which is the first setting; state; or time in state. The operator asked for these three on December 29, 2026. The order the scheduler pulls work, from the same function the scheduler calls, and most recently changed join the same control later. Within one priority, the first setting keeps the backlog's own order.
- **What needs the operator stays above the view,** in Waiting on you, whatever the filter hides.
- **It works at phone size and in both colour schemes,** and every difference is in words, never in colour alone.

### The five bars

The prototype has five small bars under each item's state, and nothing on the page said what they mean. Asked on December 28, 2026 whether the page should leave them out, the operator answered: "Keep and label them". The Lead Product Manager recorded what that means for the page on the item that builds it (yoyodyne-8a8zs.1), and this section takes it in.

The bars are filled up to and including the step the item has reached:

| Step | Name | An item is there when |
|---|---|---|
| 1 | held back | it is in state 1 |
| 2 | ready | it is in state 2 |
| 3 | being worked on | it is in state 3 |
| 4 | approved | it is in state 5 |
| 5 | merged | it is in state 6 |

Stopped is not a step, because a run can stop at more than one of them. The words beside or under the bars say which step it is:

| The item | Its bars | Its words |
|---|---|---|
| at one of the five steps | filled to that step | Step 3 of 5 |
| stopped (state 4) | filled to the step it had reached | Stopped at step 3 of 5 |
| held back after a run that stopped, such as one parked or split with that run's work kept | filled to the step that run had reached | Held at step 3 of 5 |
| split after the merge queue handed its approved change back | filled to step 4 | Held at step 4 of 5 |
| stopped, with no record of the step it had reached | none | Stopped, step not known |
| marked as taken by hand, with no run on record | none | Step not known |
| its record cannot be read | none | Step not known |
| closed with no merge recorded | none | none |

- **The step a stopped run had reached** is 4 where its change stood approved when it stopped, and 3 otherwise.
- **An item marked as taken by hand has no known step,** although it is in state 3. The harness has no run of it, so nothing on record says how far it has come.
- **An item whose change landed without finishing it,** and which is held for the rest, is at step 1. The work that is left has not started.
- **The page never guesses a step.** Where no record gives one, it says so and draws no bars.
- **The words are ordinary text** that a screen reader reads. The bars are decoration and are hidden from it, because they say nothing the words do not.
- **A step is not a share of the work done.** What the states mean names the five steps, with one sentence for each, and says this. The first build piece opens that link on the list of states, details and steps in words; the second adds the diagram and the moves.
- **The read model gives the step** with the state, in the same reading, so the page's script works out neither.

The recorded decision left open what a held item shows when an earlier run of it had got further. Keeping the step that run reached is the architect's choice, on the Lead Product Manager's advice: one filled bar would hide that there is kept work.

Tests cover the bars and the words for an item at each of the five steps, for each of the other rows of the second table, and for a run stopped while its change stood approved. One test shows that no row carries a state's number.

## Answering a decision on its item

Where a decision about an item is the operator's, they answer it on the item's row or its card, without going to another section or to the command line. The Lead Product Manager set out what this must do on December 29, 2026 (yoyodyne-x3ma4), and this section says how. None of it is built yet: today the page takes the operator's decisions only under Waiting on you, and a question from a role gives a command to type.

### What this changes in the dashboard design

This section changed three statements in the section Acting from the dashboard of [the dashboard design](dashboard-design.md):

1. Starting a run and releasing a hold were the only acts an item's card offers. The card also offers the answers below, and an item's row offers them too.
2. The page offered three controls on a decision: Approve, Decline and Ask about it first. A question from a role, a step only a person can take, a question of joining an epic, and an epic's budget each have controls of their own, in the table below.
3. Any act not named there is refused. The dashboard design now names each new act, the grant it needs and the record it writes.

Everything else in that section stands, its rules on who may act above all. The dashboard design has been revised to match and is on main. It also says what build piece 8 waits for before its acts about epics may be built.

### Which decisions belong to an item

The read model ties each decision to its items once, from what the decision's own record says, and sends the ties with the decision. Every surface uses them. No tie is guessed from the words of a title or a question.

| The decision | The item it belongs to |
|---|---|
| A document to approve | each item the document is recorded as the design or ruling for. An item its text only mentions is not one. |
| A proposed change to a document | the item its proposer was working on, which the proposal records |
| A question from a role | the item the role names. The record has no place for one today, so the question gains an optional field for one work item, and a question naming an item the tracker does not have is refused back to the role. A question about no item leaves it out. |
| A step only a person can take | the item that declares it |
| A pull request a person merges | the item whose run opened it |
| Whether an item belongs in an open epic, where the harness has asked | that item |
| An epic's spent budget | the epic, and each item held by it |

- A decision tied to no item is under Waiting on you alone. So is a question raised before the field existed.
- A decision tied to an item is in both places. It is one decision shown twice: Waiting on you counts it once, however many items carry it.
- **An answer clears it everywhere.** Both places are drawn from the same list in the same reading, and the page takes a decision off both as soon as its answer is recorded, before the next reading arrives.

### What the row and the card show

- A row with a decision of the operator's tied to it says You decide and the question, with one button that opens the answer there. The card has the same. Only one answer is open on the page at a time, and opening another keeps the words typed in the first.
- **A waiting decision never changes an item's state.** Where the item's work goes on meanwhile, such as a run going while a change its developer proposed waits, the row still says who moves the work next. Where the item can go no further without the answer, You decide takes that place. That is so for a step, a pull request, a budget and a question of joining an epic. It is also so for a document that is the item's design or ruling, while the item waits for a design or is done in a role's conversation.
- **An item outside the open epics does not say You decide by that alone.** Hundreds of items may be outside, by the operator's own choice, and nothing asks about each. Its card offers adding it to an open epic. The row says You decide only where the harness has asked whether the item belongs.
- The filter still hides what the operator chose to hide. A hidden item's decision is under Waiting on you, whose entry names the item and opens its card.
- **A role's decision offers no act.** It is described, with who decides and the choices.

### How each is answered

| The decision | What is offered | What carries it out | The grant it needs |
|---|---|---|---|
| A document | Approve, Decline, Ask first | as today | `own-intent` |
| A proposed change | Approve, Decline, Ask first | as today | `decide-amendments`, with `own-intent` beside it where the document is the Lead Product Manager's |
| A question | each answer it offers, as a choice; a box for the operator's own words; Ask first | the conversation's own answer, as `yoyo chat --message "answer c5.1 ..."` gives it, or `yoyo agent chat` for another role's | `own-intent` |
| A step only a person can take | a box for what they did, and Record it as done | the code of `yoyo gate record` | `direct-work` |
| Adding an item to an open epic | the open epics by title, and Add it; where the harness has asked, also Keep it out, with their words | the code of `yoyo epic add` and `yoyo epic remove` | `own-intent` |
| An epic's budget | what it has spent, its limit, and a box for the new limit | the code of `yoyo epic budget` | `own-intent` |
| A pull request to merge | a link that opens it on GitHub | the operator, on GitHub | none |

- **The two acts about epics need `own-intent`,** because they decide what the factory works on and what it may spend. `direct-work` is held by everyone who runs a harness of their own on a shared repository, and at most one person holds `own-intent`.
- **Merging a pull request stays on GitHub.** The command line has no act that merges one, and the page offers nothing the command line does not. Where a project has a person merge its changes, the harness never merges one itself, as [human merge approval](../decisions/human-merge-keeps-review.md) decided. A merge button here would merge with the harness's account, and the record would show the harness where a person was required. The row says You decide, names the request by its number, and links to it. The harness sees the merge at its next check of the forge, and the row then moves. This is the only act of the later group that stays off the page.
- **One confirmation where there is one today, and for the later acts.** Approve is one press, and Decline and a question's answer are one press after the reason, the words or the choice. Recording a step asks once more, because that record cannot be replaced. Adding to an epic, keeping out of one and changing a budget each ask once more, because they change what may start or what may be spent. The confirmation names the item or the epic by its title.
- **A question's choices send the number of the choice,** as the command line does, so the record keeps the answer in the words it was offered in. Words typed in the box that are only the number of a choice choose it, as at the command line, and the page shows which one before sending.
- **An answer starts no turn.** As at the command line, the role is told the answer at its next turn, and the page says so.
- **An item that open work outside the epic could block** is refused by the command, which names that work and the one act that brings it all in. The page shows that refusal whole and offers that one act, with a confirmation of its own naming every item.

### What is shown is what is decided

- Every answer names the decision by its identifier and, where it is kept in a conversation, by that conversation, because a document's or a question's identifier is counted within its conversation. It also carries a digest of the text shown, worked out by the read model, as a document's approval does today. For an epic's budget the text shown is the spending limit, and for a step it is the declaration.
- The harness reads the decision fresh before it does anything. Where it is no longer waiting, or its text differs from what was shown, nothing is done, and the page says which of the two it was.
- **Answered elsewhere while it is open.** The answer stays open with its buttons off. It says the decision was already made and, where the record tells, what was decided. The words typed stay until the reader closes it.
- **Changed while it is open.** The new text takes the place of the old one, a line says it changed, and the words typed are kept beside it. Nothing is sent until the operator presses again.
- **A new reading of the page** never closes an open answer, clears its words, moves the reader's place or takes the keyboard's focus.

### Sending, failing and finishing

- While an answer is sent its buttons are off, and it says so. A second press sends nothing.
- Where it fails, the harness's own reason stands beside the buttons and the words are kept. A role's conversation that is taking a turn refuses an answer, as it does today; the page says so and to send it again once the turn has ended.
- Where the harness stopped before it answered, the page says it is not known whether the answer was taken, and reads the list again, as [the guide on deciding from the page](../guides/deciding-from-the-dashboard-page.md#when-the-answer-is-lost) says.
- Words typed are kept in the browser under the decision's own name, one draft for both places, so they survive a reload. They go once the answer is recorded.
- After an answer the row stays where it is until the reader changes the filter, the order or the search, or reloads. It says what was decided and what happens next.
- A person whose token may not take the act sees the question and the choices, and what they would need, and is not shown a button that would be refused.

### What is recorded

Each act is carried out by the code the command line runs, and its record equals the command's own except for who took it and where. Some records have no field for that: the epic record keeps neither for a member added or a limit set, and the record of a step keeps the person and not the place. The piece that builds those acts adds one optional field to each, which an older build can do without, under [the decision on records shared across builds](../decisions/records-shared-across-builds.md). It moves the record onto the shared reader first where it is not there yet, so an older build still running is not stopped by the new field.

**What the commands refuse today, and on the page.** The two kinds of command do not refuse the same things:

- `yoyo gate record`, which records a step, refuses only a process the harness launched for a role.
- `yoyo epic add`, `yoyo epic remove` and `yoyo epic budget` refuse that, and also a process the harness started itself, which includes everything under the product's launch agent. A dashboard the supervisor runs can be such a process.

Neither refusal changes. On the page, the person's own token is what shows that a person is acting. So an act about an epic is taken below the command's refusal, by the function that both the command and the page call, and only for a request carrying such a token with the grant. Recording a step is taken the same way, so that who acts is decided in one place.

## The states

The read model works out each item's state once, in one new reading, and every surface shows that answer. The page's script works out nothing. The tests below are asked in this order, and the first that holds decides.

1. Closed in the tracker: state 6, or Closed with no merge recorded.
2. Carried by a run that has not ended, or by an approved change in a merge queue or handed back by one: state 3 or 5, with one exception. An item whose change was handed back, and which the development manager decided to split, is in state 1 while any of its smaller pieces is open.
3. Held after a run that stopped, or marked in progress by a run that ended with nobody having decided what follows: state 4, with two exceptions. An item parked for a reason of its own is in state 1. So is an item the development manager decided to split, while any of its smaller pieces is open.
4. Parked, done in a role's conversation, in need of a design, or in need of a step only the operator can take: state 1, whether or not the item is also marked in progress.
5. Marked in progress in the tracker, with no run ever recorded: state 1, covered by its smaller pieces, while any item under it is open, at any depth; otherwise state 3, marked as taken by hand.
6. Held for any other reason: state 1.
7. Otherwise: state 2.

An item no test can place, because a record could not be read, is shown in state 1 as cannot be read, with the reason, and is never left out.

The exception in test 2 and the second one in test 3 are needed because a decision to split leaves the run holding its item for as long as its kept change exists. Without them, a split item would read as stopped, or as an approved change somebody has to deal with, although its pieces carry the work and nobody owes a decision. An item with open pieces whose stop nobody has decided stays in state 4, and one whose handed back change nobody has decided about stays in state 5, because a decision is owed. When the last piece closes and the run still holds the item, it returns to the state it came from: state 4 after a stop, and state 5, Handed back, after the queue handed the change back.

Test 4 comes before test 5 by the Lead Product Manager's decision of December 29, 2026 (yoyodyne-15vri). What holds such an item is said, with who moves it, and the mark in progress is not. Otherwise an item a role is working on in its conversation would say that nobody the harness knows of moves it.

**An item marked in progress that never had a run has not stopped, and nobody owes a decision on it.** This design first put it in state 4 as needing a decision. On December 29, 2026 the operator met that on the item the project's work was filed under in August, which had 10 open pieces, had been marked in progress on August 17 and never had a run, and could not tell what had stopped. Tests 4 and 5 replace it (yoyodyne-15vri). The row of an item marked as taken by hand says whose name the mark is under, since when where that is recorded, that the harness has no run of it, and what clears the mark. The harness writes its own claims under a person's name too, so the row says the mark is under that name, and never that the person is working on it. `yoyo status` counts no such item as stopped, or as waiting on the development manager.

### Which record says each state, since when, and who moves it

| State and detail | Record | Since | Who moves it next |
|---|---|---|---|
| 1 Parked | the parking on the item | when it was parked, on the item | the Lead Product Manager |
| 1 Needs a design | the needs-design label | when the harness first saw the label | the architect |
| 1 Comes after another item | the item's link, and the reason the scheduler kept | the date on that reason | the item it comes after |
| 1 Covered by its own smaller pieces | the open child items, with their number and the first by title | when the split was decided, where a decision made it; otherwise not recorded, and the row gives when it was filed | the open pieces |
| 1 Done in a role's conversation | the item's marker | not recorded; the row gives when it was filed | that role |
| 1 Needs a step only the operator can take | the step declared on the item | not recorded; the row gives when it was filed | the operator |
| 1 Paused by an instruction | the unresolved directive | when the directive was given | the Lead Product Manager |
| 1 Outside the open epics, or the epic's budget is spent | the record of named epics | the date on the scheduler's reason where it kept one | the operator, by adding it or raising the budget |
| 1 Waits on another factory, or on something the repository lacks | the reason the scheduler kept | the date on that reason | as the reason says |
| 1 Cannot be read | the record that failed to read, named with its error | not recorded; the row gives when the page read it | the harness |
| 2 Comes after work that changes the same files | the reason the scheduler kept | the date on that reason | the item it comes after |
| 2 Left for another slot, tried and waiting to be tried again, or waiting on a usage limit | the reason the scheduler kept | the date on that reason | as the reason says |
| 2 No free slot | the scheduler's account that every slot is taken | the date on that account | the harness |
| 2 New work is stopped for everything | the hold, limit or outage that is stopping it | when it began | as that record says |
| 2 Nothing is starting | no current reason, as the section on reasons says | when the wait began | the harness |
| 3 Starting, being developed, back for repair, in review | the run's phase, and its count of repair rounds | the field for this on the run record, described below | the harness |
| 3 In checks here | the run's check stage | when the stage started | the harness |
| 3 In GitHub's checks | the run's wait on the forge, with no answer recorded | when the commit was pushed | GitHub |
| 3 GitHub's checks have answered, and nothing has taken the change up yet | the answer recorded on that wait, while the run has not taken a developer slot back | when the harness first read the answer | the harness |
| 3 Paused for something outside it | the run's own record of its wait | when that wait began, where it says | as the wait says |
| 3 Marked as taken by hand | the tracker's mark and the name on it, with no run ever recorded and no open piece | when it was marked, where that is recorded | nobody the harness knows of; the row says what clears the mark |
| 4 Needs a decision, or failed, timed out or cancelled | the stopped run, and the hold on the item where there is one | when it came to be held, or when the run ended | the development manager |
| 4 Decided, and waiting for the harness to act | the recorded decision | when it was decided | the harness |
| 4 Waiting, by decision | the decision, naming the item it waits for or the time it waits until | when it was decided | the item it waits on; for a set time, the harness, which asks the question again once that time comes |
| 4 Cannot be met as written | the developer's raise | when it was raised | the development manager |
| 4 Needs a design first | the label, and the stopped run that raised the question | when that run ended | the architect |
| 5 In the merge queue | the approved change's entry | when it was admitted | the harness |
| 5 Checked and reviewed again on latest main, or landing | the queue's current step | when the step began | the harness, or the operator where the change waits for them to merge it |
| 5 Handed back | the queue's record of handing it back | when it was handed back | the development manager until they decide; after that, whoever the decision leaves it with |
| 6 Merged | a landing on record, as below | when it landed | nobody |
| Closed with no merge recorded | the tracker | when it was closed | nobody |

Where no moment is recorded, the row says `since: not recorded`, followed by when the item was filed. It never shows the filing time as the time it entered the state.

**A decision to wait covers two kinds of wait, under one detail.** The development manager may decide that a stopped run waits for another item, or that it waits until a set time. Both are Waiting, by decision, and neither asks a question while the wait stands, because the decision has been made. The row says which kind it is:

- For another item, it names that item by title. When that item closes, the wait is over.
- For a set time, it says when the decision was made and until when it holds. When the time comes, the wait is over.

Once the wait is over and the stop still holds the item, it is back at Needs a decision, with the question and the choices, and it is on the development manager's list again. A change the merge queue handed back follows the same rule and stays in state 5 as Handed back: while the wait stands its row says what it waits for, and afterwards it asks the question. A decision to wait that has neither an item nor a time on record still asks the question, because nothing would ever end that wait. `yoyo status` counts an item waiting until a set time apart from those that need a decision.

The table first had a name for the first kind only, Waiting on other work, by decision. An item left until a set time was then shown as needing a decision the development manager had already made (yoyodyne-15vri).

**A change GitHub has answered about is a detail of its own** because GitHub no longer moves it. The answer may be that every check passed, that one failed, or that the wait ran past its limit, and the row says which, in the words the run record keeps. Shown as still in GitHub's checks, it would send a reader to GitHub, where everything is finished, while the change sits. It is due to be continued ahead of new work, so `yoyo status` already lists it as a problem, and that does not change. Where the scheduler recorded why it has not continued the run, the row gives that reason and since when.

A run whose process is gone stays in state 3 as paused, with the words the page already has for it. An item parked because a developer raised that it cannot be met as written is in state 4, because its run stopped and somebody owes a decision on it.

### Merged comes from records

An item is merged where it is closed and at least one of these is recorded: a landing by the merge queue on any of its runs; a run whose pull request, or whose merge by a person, is recorded as merged; a landed document that answers it; or the record that another item's landed change did its work. These are the records the reading of epics already uses to say a member is done. This view does not ask Git again whether each commit is still on the branch, because that is one question for each of thousands of commits.

The wording of a close reason is never read. A closed item with none of these records is shown as Closed with no merge recorded, which says exactly what is known. Some work from before the harness kept run records will be there although it did merge.

### What has to be recorded that was not before

One field on the run record, now built: when the run entered its current phase, written by the save that changes the phase. A run started before the field existed says not recorded until its next phase. It is a field on an existing record with the same writer, so it needed no ruling under [the rule on new waiting records](../decisions/invariants/new-waiting-records-need-a-ruling.md). The scheduler already dates every reason it keeps on an item, its account of the slots is dated, and the run record already dates GitHub's answer.

Answering decisions adds the item a role's question is about, and who took the later acts and where, as that section says. They too are fields on existing records. The only other thing kept is the small file of last states described under keeping the diagram true.

## How items move

The allowed moves are part of the same list as the states and their details. Each move has the state it leaves, the state it reaches, and one sentence saying what causes it. These are the moves between main states:

| From | To | What causes it |
|---|---|---|
| created | 1 or 2 | the item is filed, held or not |
| 1 | 2 | what held it ends |
| 2 | 1 | something holds it |
| 1 | 3 | a person names it for a run although it is held |
| 1 | 4 | it is unparked, or its last smaller piece closes, and its stopped run still needs an answer |
| 1 | 5 | its last smaller piece closes, and the change the merge queue handed back still holds it |
| 2 | 3 | a developer slot takes it |
| 1 or 2 | 3 | somebody marks it as taken by hand; or, for an item so marked, its last open piece closes, or the last of the four reasons of test 4 that held it ends |
| 3 | 1 or 2 | the mark that it is taken by hand is cleared, or an item so marked gains an open piece or comes to be held for one of the four reasons of test 4 |
| 3 | 2 | a start that did not take hold is given back, to be tried again |
| 3 | 4 | the run stops |
| 4 | 3 | the harness carries the run on, or runs the item again |
| 4 | 1 | it is parked or split, or something else holds it once the stop is settled |
| 4 | 2 | the stop is settled and nothing else holds it: its design lands, its raise is retired, or the cause of a failed start has cleared |
| 4 | 5 | an approved change that was set aside is put back in the merge queue |
| 3 | 5 | the reviewer approves the change |
| 3 | 6 | the change lands in a project with no merge queue |
| 5 | 3 | the change is handed back and repaired |
| 5 | 4 | the approved change cannot land, and its run stops |
| 5 | 1 | the change lands but does not finish the item, which is parked or waits for the rest; or the change was handed back and the development manager decides to split the item |
| 5 | 6 | the change lands and finishes the item |
| 1, 2 or 4 | 6 | another item's landed change, or a landed document, did its work |
| any but 6 | Closed with no merge recorded | it is retired, or done with no merge on record |
| 6, or Closed with no merge recorded | 1 or 2 | somebody opens it again |
| any | 1, as cannot be read | a record the item's state rests on can no longer be read |
| 1, as cannot be read | any | the record can be read again, and the item is shown where it is |

**The mark that an item is taken by hand moves it only where nothing else decides first.** The four reasons of test 4 are that the item is parked, is done in a role's conversation, needs a design, or needs a step only the operator can take. While one of them holds, or the item has an open piece, putting the mark on or taking it off leaves the item in state 1. When the last of the four reasons ends, a marked item that never had a run goes to state 3, or stays in state 1 as covered by its smaller pieces where one is open.

Within state 3 the moves are:

- starting, to being developed, to in checks here, to in review;
- being developed or in checks here, to in GitHub's checks;
- in GitHub's checks, to answered with nothing having taken it up, and from there to in review or back for repair;
- in checks here or in review, to back for repair, and from repair to checks;
- marked as taken by hand, to starting, where a run then takes the item;
- any step to paused, and back to that step.

Within state 5 they are from the merge queue to checked and reviewed again or landing, and from there to handed back.

## The state diagram, and keeping it true

`What the states mean` opens a page of the dashboard with the diagram. Below it is the list of every state and detail with one sentence for each, and then every move with its sentence, so a reader without graphics loses nothing.

The diagram has one box for each main state, holding its details, and one for Closed with no merge recorded. In checks is one box that stands for three details: here, at GitHub, and answered by GitHub with nothing having taken the change up yet. The box names all three, and the filter offers them apart.

The usual moves are arrows. A less common move may be a line of words under the picture instead, under the heading Less common moves, where an arrow for it would make the picture hard to read. The picture the operator's assistant drew on December 27 does this for three rows of the table: 5 to 1; 1, 2 or 4 to 6; and 6 or closed back to 1 or 2. The moves of an item marked as taken by hand, 1 to 5, 4 to 5, and the two into and out of cannot be read belong there too. The words `Any state but 6 can end here` in the Closed box stand for every move that ends there. That picture is the starting point, with the third detail of In checks added.

It is one picture kept in the dashboard's files, with no script library. When [the drawing component](workflow-diagrams.md) is built, the picture may be drawn by it instead.

Three things keep it true:

1. **The picture against the list.** Every box in the picture is marked with the states or details it shows. Every arrow, every line under Less common moves, and the words in the Closed box are marked with the moves they show. A test compares those marks with the list both ways: a state, detail or move missing from the picture fails, and so does one the list does not have. The filter, the rows and the sentences are drawn from the list itself.
2. **The list against the code.** Beside the list is a table that gives, for each step a run can be at, each way the code can end a run, each decision on a stop, each outcome a landing can have, each way the merge queue hands a change back, and each kind of hold, the state or move it leads to. A test reads those kinds from the code's own lists of them and fails where one is missing from the table. So a change that adds a new way for an item to move cannot pass until the list has it, and then the first test asks for the picture.
3. **The list against what happens.** The supervisor's maintenance pass works out the states with the same reading, and compares each unfinished item, and each item closed or opened since, with the state it had at the pass before. Items move more than once between passes. So where run or queue records dated in between show the item passed through other states, the moves through those states are the ones checked. A move the list does not have is filed as one report addressed to the architect, naming the two states, an example item and the time. While that report is unhandled the same pair is not reported again. The item is shown in its new state as usual; nothing is held or refused.

The third needs the states from the pass before. They are kept in one small file in the harness's state folder, written only by that pass: each unfinished item's identifier, state and the time it was read. It holds no waiting work, and nothing reads it but the pass. A lost or unreadable file costs one comparison, and the pass starts again from what it reads.

**Rejected:** comparing states each time the dashboard builds its reading, because the dashboard keeps nothing on disk and files nothing, so a restart would lose what it saw. Also rejected: refusing a move that is not listed, because the list describes what the harness does, and a gap in a description must not stop work.

## One reason for each ready item not started

The scheduler already writes down why it passed over a ready item: on the item itself, and, for a reason that covers a whole look for work, in its account of the empty slots. Before this was built, status, its lists, the dashboard and the stall alarm each worked around those records with a list of exceptions, so every new cause needed a new fix. One function in the read model replaced those lists. Given a ready item, it answers with the first of these that is recorded:

1. **Something that stops all new work:** the operator's pause, a hold on new work, the AI provider away or at its usage limit, a target branch that has diverged, the scheduler moving onto a new build, or no scheduler running. These keep the words and owners they have today.
2. **The reason the scheduler kept on the item,** in the scheduler's own words, with its date.
3. **Epic mode,** where the one decision on what may start refuses the item.
4. **The scheduler's account of its latest look for work,** where it names a cause for every free slot, such as the limit on open pull requests, which is said with the count and the limit. An account whose cause is not known is not a reason.
5. **No free slot.**

Where none is recorded, the answer is that there is no reason.

**A reason counts only while the scheduler is looking for work.** Reasons 2 and 4 count while the running scheduler began its latest look within the last ten minutes, which is the limit the stall alarm already uses. After that they are no longer current. Without this, a scheduler that hung would hide behind the last reasons it wrote.

**A reason nobody has seen before needs no change anywhere.** The function passes on the scheduler's words, and says who moves it only where the kind of reason is known. It is never called a stall.

### What counts as a stall

A stall is said only where all of these hold: at least one ready item has no current reason, a developer slot is free, and both have stood for ten minutes. It names those items and no others. Before ten minutes the item is shown as ready, with nothing said against it.

- **The lists of stuck work and of work that cannot start** put each ready item under its own reason. An item is in the stall's group only where it has none.
- **The stall alarm** counts only ready items with no current reason, by the same function, in place of every item the tracker calls ready.
- **The line about empty slots** is a problem only where some ready item has no current reason, or a slot is still counted as taken for a run that is gone. Otherwise it says the slot is free and what each ready item comes after.
- **A reason that stands for more than an hour** is still shown as a problem of whoever moves it, as today. A wait behind work under way is the exception: it lasts as long as that work, and the work shows any problem itself.

### What the running line says

With a developer working, it says what it says today. With none, it says so and then counts what is under way elsewhere, such as `No developer is working right now; 2 pieces are at GitHub's checks and 1 is landing`. A change GitHub has answered about and nothing has taken up is counted apart from those at GitHub's checks. An item marked as taken by hand is not counted, because the harness has no run of it. The line never says `no run yet` while work is under way elsewhere. The page shows the same sentence above the view.

## What becomes of each section of the front page

The view took its place on the front page on December 30, 2026 (yoyodyne-8a8zs.4). The address of the page it had before, `/work-items`, now leads to it there. This is what became of each section:

| Section before | What became of it |
|---|---|
| Waiting on you | stays first; once answering on the item is built, a decision about an item is also on that item's row and card |
| Open epics, Summary | stay, in that order, unchanged |
| Running now and Waiting | replaced by the view; a run's cost, slot, model and newest result moved to the item's card |
| Role conversations, once listed in Running now | a short section, Roles at work, below the view and the documents being published |
| Where the work stands | replaced by the view and the counts in its filter |
| Waiting on a decision | keeps only entries about no single unfinished work item, such as a proposed change to a document; an entry about one is on that item's row and card |
| Problems, and every section after it | stay, in the same order |

So the order is: Waiting on you, Open epics, Summary, Work items, Documents being published, Roles at work, Waiting on a decision, Problems, and the rest as they are. The read model's groups of blocked work and what `yoyo status` prints of them did not change, and their counts still hold every entry. The read model marks each entry that is about one unfinished item in the view. The page leaves the marked ones out of Waiting on a decision, and the item's card shows each of them whole, because a row has room for one sentence. Where the view could not be read nothing is marked, so no entry is left out for a row nobody can see. An entry about a finished item stays in the section, and so does one that only names an item, such as a report.

**Document publications** are not work items, so they are not rows. Those under way are listed directly under the view in a short list, Documents being published, each with its title, its step and since when. An item that was filed to publish a document is a work item and has its own row.

**The planned work queue page is not built.** This view in the scheduler's order, with state 2 shown, is that page (yoyodyne-ifd.432.56). Its two acts, starting a run on an item and releasing a hold the operator placed, move to the item's card, under the rules the dashboard design gives them: the grant to direct work, one confirmation, and the command line's own code. They are beside the answers to the operator's decisions there, and are not the only acts the card offers.

## Staying quick with over 4,000 items

- The reading is built with the page's other readings, from the one tracker listing and the run records the dashboard already keeps. It makes no tracker call, Git call or forge call of its own.
- The page is sent every unfinished item, and a count for each state and detail. Finished items, which are most of them, are sent only when a filter shows them or a search starts, and then at most once every five minutes.
- Only the rows shown are drawn.
- A row carries only the identifiers of its decisions and one sentence for each. The whole text of a decision is sent once, with the list of what waits on the operator.
- A test with 5,000 items, 500 of them unfinished, holds the first answer to 512 KiB and checks that building it makes one tracker listing.

The view is served at `/api/work-items` under the dashboard's existing token rules. The dashboard keeps nothing of it on disk, so a restart loses nothing.

## Where this differs from the prototype

1. **A stopped run that waits on other work, by the development manager's decision, is in state 4 and is shown.** The prototype first put it in state 1, which the filter hides. Its run has stopped and its change is kept, so it is under way in the sense the operator asked to see. With this, the first view at 17:44 PST on December 27 holds 10 items rather than 8.
2. **An item that cannot be read has a row on first load,** although it is in state 1.
3. **A change GitHub's checks have answered about is told apart** from one still at GitHub's checks.
4. **Merged comes from records.** The prototype reads the close reason's wording, so its counts of merged and closed items will differ from these.
5. **Closed without merging reads Closed with no merge recorded,** because for old items that is all that is known.
6. **Times are filled in** for checks on this machine, approved changes, no free slot, and items that come after another. The prototype could not show them.
7. **Documents being published** have a short list of their own.
8. **Rows open the item's card,** which later carries the two acts, and rows and cards take the operator's own decisions.
9. **Every move is listed in words** below the diagram.

## Build pieces

The view came first, on what the records already gave, as the operator asked for the document pages and his assistant suggested here. It needed no sample data, because its rows were real from the start: anything not worked out yet says so in the row. Each piece can be used when it lands. They belong to the dashboard epic the operator asked for (yoyodyne-8a8zs). The numbers are names and not an order: what is left is built as 7a, 7b, 6 and 8, with 2 whenever it is reached.

1. **The view on a page of its own. Built** (yoyodyne-8a8zs.1). The list of states, details and sentences; the reading, with its tests; and the page with its rows, filter, search, priority order and count of hidden items. The choice of order by state, priority or time in state followed it (yoyodyne-8a8zs.16). So did the correction of what needs a decision, which also wrote the question and the choices for each kind of stop (yoyodyne-15vri). Both are built.
2. **The moves, the diagram and what keeps it true** (yoyodyne-8a8zs.2). The moves in the list, the diagram's page, the two tests, and the comparison in the maintenance pass with its report. Follows piece 1. About 550 changed lines.
3. **One reason for each ready item, and what counts as a stall. Built** (yoyodyne-s1x5e).
4. **The times. Built** (yoyodyne-8a8zs.3). The run record says when the run entered its current phase, and a run started before the field existed says not recorded until its phase next changes. Documents being published are listed below the view, each with its title, its step and since when. The two other orders and `yoyo status --items`, which prints the unfinished items by state, or every item with `--all`, and gives the reading whole with `--json`, are an item of their own that follows piece 5 (yoyodyne-8a8zs.15), and are not built.
5. **The view on the front page. Built** (yoyodyne-8a8zs.4). It took its place there, the replaced sections went, Roles at work was added, the run's details moved to the card, and the recorded order of sections changed with it.
6. **The two acts on the item's card** (yoyodyne-8a8zs.5). Follows piece 5. About 400 changed lines.
7. **The operator's decisions answered in place, the first group.** It is built as two items, because the first half waits for neither the front page nor the view, and gives the operator something at once:
   - **7a, a question answered under Waiting on you** (yoyodyne-hc6st). The item a role's question names, in the block a role writes, in the conversation's record and in the read model; the ties and the digests; the answer act; and the sending, failing and keeping of typed words, for all three kinds, under Waiting on you. About 400 changed lines, in `internal/chat`, `internal/runstate`, `internal/cli/dashboardacts.go`, `internal/readmodel`, `internal/dashboard` and the guide on deciding from the page.
   - **7b, the same answers on the row and the card** (yoyodyne-l9py6). You decide and the question on the row, the answer opened there and on the card, both places cleared together, and the row that stays and says what follows. Follows 7a and piece 5. About 400 changed lines.
8. **The later group** (yoyodyne-8a8zs.17). Recording a step as done, adding an item to an open epic or keeping it out, an epic's budget, and the link to a pull request that waits for the operator to merge it; with who took each act and where in the two records. Follows 7b, and may be built beside piece 6, whichever of them lands second bringing the other's acts into line on the card. About 600 changed lines.

## What a reviewer can check

For the reasons and the stall, piece 3:

- Free slots, two pieces at GitHub's checks, one landing, and three ready items that change the same files as one of them: no surface says stall or no run yet, and each names the pieces under way and what the three items come after.
- At the limit on open pull requests, every surface names the limit, the count, and that landing them is the harness's move.
- A kind of reason the reading does not know is passed on in the scheduler's words and is not called a stall.
- A free slot and an item that could start, with no recorded reason for ten minutes, is called a stall by every surface. So is the same case with a recorded reason and a scheduler whose latest look began more than ten minutes ago.
- The tests of the earlier single fixes still pass.

For the states and the view:

- Every item in the tracker is in exactly one state, and the counts in the filter add up to the number of items.
- An item whose stopped run the development manager decided to split is in state 1 while a piece is open, and in state 4 once the last piece closes with the stop still holding it. The same item with no decision on its stop is in state 4 throughout.
- An item whose change the merge queue handed back, and which the development manager decided to split, is in state 1 at Held at step 4 of 5 while a piece is open, and in state 5 as Handed back once the last piece closes with that change still holding it. With no decision it is in state 5 throughout.
- An item marked in progress that never had a run, and that is parked, done in a role's conversation, in need of a design, or in need of a step only the operator can take, is in state 1. Its row gives that reason and who moves it, and does not give the mark, whether or not the item has an open piece. Each of the four is checked by itself.
- An item marked in progress that never had a run, and that none of those four reasons holds, is in state 1, covered by its pieces, where it has an open piece, and in state 3, marked as taken by hand, where it has none. When one of the four reasons starts on such an item it takes the item to state 1 under that reason, and when the last of them ends the item is where this check says.
- An item marked in progress whose run ended with nobody having decided what follows, and which is not parked for a reason of its own, is in state 4. While a run of an item is going, the item is where its run is, whatever else holds it.
- The page and `yoyo status` agree on each of the three checks above.
- Every kind of stop that needs a decision has a question, who decides, and at least two choices with what follows from each.
- A stopped run the development manager decided to leave until a set time is at Waiting, by decision. Its row says when that was decided and until when it holds, and that the harness moves it next, and it asks nothing. Once the time has come it is at Needs a decision, with its question and choices.
- A stopped run the development manager decided should wait for another item is at Waiting, by decision, and names that item, until the item closes. Then it is at Needs a decision, where the stop still holds it.
- A decision to wait with neither an item nor a time on record asks the question from the start.
- A change the merge queue handed back does the same in each of those three cases, and stays in state 5 as Handed back throughout.
- An item whose run raised that it needs a design is in state 4 while it carries the label, and in state 2 once the design lands and nothing else holds it.
- A run waiting on GitHub's checks says GitHub moves it next. Once the answer is on its record and before it takes a slot, it says the harness does, with the answer and when it was read, whether the checks passed, failed or ran past the limit.
- An item whose record cannot be read has a row on first load with the reason.
- Changing the wording of a close reason changes no item's state.
- An item whose time is not recorded says so.
- With the first filter setting, an item that waits on the operator is still shown in Waiting on you.
- An entry about one unfinished item is not under Waiting on a decision, and is whole on that item's card. `yoyo status` still counts it.
- The page, `yoyo status` and `yoyo status --items` give the same state and reason for the same item.
- The browser tests cover the view at both window sizes: the first order, the hidden count, a search that matches only hidden items, and the filter by keyboard.

For answering decisions:

- A document that answers two items is on both rows and counted once under Waiting on you, and one answer clears all three. An item the document's text only mentions carries nothing.
- A question naming an item is on that item's row. One naming none, and one raised before the field existed, are under Waiting on you alone, whatever items their words mention. One naming an item the tracker does not have is refused back to the role.
- Each act's record equals the record its command writes, except for who took it and where.
- An answer to a decision made elsewhere, and one to a text that changed, each do nothing and say which it was. The words typed are still there after either, after a failed send, after a reload and after a new reading of the page.
- Each act is refused to the shared token and to a person without its grant, and the page says beforehand what they would need. The command that records a step still refuses a process launched for a role, and the epic commands still refuse that and a process the harness started itself.
- A running item with a proposed change waiting stays in state 3, and its row says both that the operator decides the change and who moves the work.
- An item outside every open epic says You decide only where the harness has asked whether it belongs.
- No surface merges a pull request, and the row of one that waits for the operator links to it.
- A row or card whose decision is a role's shows no button that decides it.
- Every answer can be given by keyboard and at phone size.

For the diagram:

- Taking an arrow or a line of Less common moves out of the picture, or adding one the list does not have, fails a test. So does the same with a state or a detail.
- Adding a new way for a run to end, or a new decision on a stop, without saying which move it makes fails a test.
- An item that changes state in a way the list does not have is reported once to the architect, and a second item making the same move adds no second report while the first is unhandled.
- An item that passes through several states between two maintenance passes, each by a listed move, is not reported.
- An item marked as taken by hand that is parked, and then released, makes two listed moves and is not reported.

## What was considered and not chosen

- **Adding the December 27 case to the list of stall exceptions.** That is what the last five fixes did, and each held only until the next cause.
- **Writing a reason on every ready item at every look for work.** While every slot is taken that would be hundreds of tracker writes to say one thing the account of the slots already says.
- **Working out states in the page's script.** The page and `yoyo status` would then disagree, which is the fault this ends.
- **Reading merged from the close reason for old items only.** Two rules for one word would leave nobody able to say what a count means.
- **Building the view on the front page at once.** The sections it replaces would have gone before the operator had used what replaces them.
- **Building the reasons and the whole reading before any page.** The operator would have waited for two pieces before seeing anything.
- **Finding a question's item from the identifiers in its words.** A question may name an item only to compare with it, and the operator would then be asked on the wrong item.
- **A state of its own for an item that waits on the operator.** An item with a run going would leave Being worked on because of a proposed change that stops nothing. The decision is said beside the state instead.
- **Taking decisions away from Waiting on you once they are on the rows.** The filter hides most items, so a decision on a hidden one would be lost, and some decisions are about no item.
- **Marking every item outside the open epics as the operator's to decide.** It would put hundreds of rows to the operator that they chose to leave out.
- **Starting the role's turn as soon as its question is answered.** The command line does not, and a turn costs money; whether it should is a change to both.
