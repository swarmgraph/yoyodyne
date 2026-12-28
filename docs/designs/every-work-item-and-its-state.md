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
    - internal/dashboard/assets/dashboard.js
    - internal/dashboard/assets/shell.html
checked_at: 8d2ddd7c92ed8d558c85dff7382bcbaccb76026f
built: proposed
parent: dashboard-design
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-28T22:34:45.488521Z
    reason: 'yoyodyne-8a8zs.1: on December 28, 2026 the operator decided that the five small bars under each item''s state in the prototype stay and are labelled. This design did not mention them. Adds what the bars show, the words beside them, and what a stopped, held, closed or unreadable item shows. A row now gives its state by name with no number, as the Lead Product Manager decided, because Approved is state 5 and step 4 and both numbers on one row would contradict each other.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-28T22:34:45.488521Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7600, for document-7600.1 under the automatic approval policy
---
Part of: overview > dashboard > dashboard-design

## What this is for

On December 27, 2026, at about 17:27 PST, the operator looked at the dashboard and asked why it said nothing was running. Three items were under way: two at GitHub's checks and one landing. The page is divided by stage, so an item moves from section to section as it goes, and `yoyo status` called an ordinary wait a stall in the same minute.

He then asked for this, in his own words: "I think instead of the "Running now" panel (and probably some others), I'd like a view of all work items in the system, with their states. It should have a pop up filter menu which, by default, hides items in 1,2, and 6. [...] It should have a link at the top with that state diagram for users to get an explanation."

His assistant made a prototype, and that evening his answer on it was passed on: "Please send that prototype for a design. The state diagram should be updated if there are changes in available states or how they move." So the prototype is the basis of this design, and the second sentence is a standing requirement, met in the section on keeping the diagram true.

This design answers the front page item (yoyodyne-nznjq) and the item on false stalls (yoyodyne-s1x5e) together, because both need the same states and the same reasons. It serves the goals that the harness's surfaces read clearly and that the operator can see what the system does on their behalf. It sits under [the dashboard design](dashboard-design.md), whose rules hold here except where this design names one it changes. It was written from the code on main at bd36f0f4, and the states and moves were read again at 2e411c6e and 9c9dce54.

The operator was told the main differences between this design and the prototype. He did not object to them, and he did not rule on them one by one.

## The view

This is a sketch of the front page at desktop width:

```
yoyodyne        read at 17:44 PST      Waiting on you: 1     Backlog  Delivery  Design documents

Waiting on you (1)
  Approve the revision of the brief ...                     [Approve] [Decline] [Ask first]

Work items                                                  What the states mean
No developer is working right now. 2 pieces are at GitHub's checks and 1 is landing.
[Filter]  [Search        ]  Order: priority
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
- **No row carries a state's number.** The numbers of the main states appear only in the filter and in the state diagram. The Lead Product Manager decided this on December 28, 2026, because Approved is state 5 and step 4, and both numbers on one row would contradict each other.
- **The Filter button opens a menu** with a checkbox and a count for each main state, each detail within a state, and each priority. On first load, states 1, 2 and 6 are hidden, as the operator asked, and so is Closed with no merge recorded, since such work is over. The browser keeps the reader's choice; one button returns to the first setting.
- **One detail of state 1 is shown on first load: cannot be read.** This is an exception to the operator's words, which hide state 1. Such an item might be in any state, being worked on included, and the harness does not know which. Hidden, it would be one of hundreds in a count, and a fault in the records would look like an item nobody is ready for. It has its own row, with the reason it could not be read.
- **A line above the rows always says how many items are hidden** and in which states, by name. A search looks at title and identifier over every item. Where it matches only hidden items it says so and offers to show them.
- **Four orders:** priority, which is the first setting; longest in its state first; the order the scheduler pulls work, from the same function the scheduler calls; and most recently changed. Within one priority, the first setting keeps the backlog's own order.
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
| stopped, with no record of the step it had reached | none | Stopped, step not known |
| its record cannot be read | none | Step not known |
| closed with no merge recorded | none | none |

- **The step a stopped run had reached** is 4 where its change stood approved when it stopped, and 3 otherwise. An item the tracker marks in progress that no run carries, and that has no run on record, has no known step.
- **An item whose change landed without finishing it,** and which is held for the rest, is at step 1. The work that is left has not started.
- **The page never guesses a step.** Where no record gives one, it says so and draws no bars.
- **The words are ordinary text** that a screen reader reads. The bars are decoration and are hidden from it, because they say nothing the words do not.
- **A step is not a share of the work done.** What the states mean names the five steps, with one sentence for each, and says this. The first build piece opens that link on the list of states, details and steps in words; the second adds the diagram and the moves.
- **The read model gives the step** with the state, in the same reading, so the page's script works out neither.

The last recorded decision left open what a held item shows when an earlier run of it had got further. Keeping the step that run reached is the architect's choice, on the Lead Product Manager's advice: one filled bar would hide that there is kept work.

Tests cover the bars and the words for an item at each of the five steps, for each of the other rows of the second table, and for a run stopped while its change stood approved. One test shows that no row carries a state's number.

## The states

The read model works out each item's state once, in one new reading, and every surface shows that answer. The page's script works out nothing. The tests below are asked in this order, and the first that holds decides.

1. Closed in the tracker: state 6, or Closed with no merge recorded.
2. Carried by a run that has not ended, or by an approved change in a merge queue: state 3 or 5.
3. Held after a run that stopped: state 4, with two exceptions. An item parked for a reason of its own is in state 1. So is an item the development manager decided to split, while any of its smaller pieces is open.
4. Held for any other reason: state 1.
5. Otherwise: state 2.

An item no test can place, because a record could not be read, is shown in state 1 as cannot be read, with the reason, and is never left out.

The second exception in test 3 is needed because a decision to split leaves the stopped run holding its item for as long as its kept change exists. Without it, a split item would read as stopped although its pieces carry the work and nobody owes a decision. An item with open pieces whose stop nobody has decided stays in state 4, because a decision is owed. When the last piece closes and the stop still holds the item, it returns to state 4.

### Which record says each state, since when, and who moves it

| State and detail | Record | Since | Who moves it next |
|---|---|---|---|
| 1 Parked | the parking on the item | when it was parked, on the item | the Lead Product Manager |
| 1 Needs a design | the needs-design label | when the harness first saw the label | the architect |
| 1 Comes after another item | the item's link, and the reason the scheduler kept | the date on that reason | the item it comes after |
| 1 Covered by its own smaller pieces | the open child items | when the split was decided, where a decision made it; otherwise not recorded, and the row gives when it was filed | the open pieces |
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
| 3 Starting, being developed, back for repair, in review | the run's phase, and its count of repair rounds | the new field below | the harness |
| 3 In checks here | the run's check stage | when the stage started | the harness |
| 3 In GitHub's checks | the run's wait on the forge, with no answer recorded | when the commit was pushed | GitHub |
| 3 GitHub's checks have answered, and nothing has taken the change up yet | the answer recorded on that wait, while the run has not taken a developer slot back | when the harness first read the answer | the harness |
| 3 Paused for something outside it | the run's own record of its wait | when that wait began, where it says | as the wait says |
| 4 Needs a decision, or failed, timed out or cancelled | the stopped run and the hold on the item | when it came to be held | the development manager |
| 4 Decided, and waiting for the harness to act | the recorded decision | when it was decided | the harness |
| 4 Waiting on other work, by decision | the decision naming that work | when it was decided | the item it waits on |
| 4 Cannot be met as written | the developer's raise | when it was raised | the development manager |
| 4 Needs a design first | the label, and the stopped run that raised the question | when that run ended | the architect |
| 5 In the merge queue | the approved change's entry | when it was admitted | the harness |
| 5 Checked and reviewed again on latest main, or landing | the queue's current step | when the step began | the harness |
| 5 Handed back | the queue's record of handing it back | when it was handed back | the development manager |
| 6 Merged | a landing on record, as below | when it landed | nobody |
| Closed with no merge recorded | the tracker | when it was closed | nobody |

Where no moment is recorded, the row says `since: not recorded`, followed by when the item was filed. It never shows the filing time as the time it entered the state.

**A change GitHub has answered about is a detail of its own** because GitHub no longer moves it. The answer may be that every check passed, that one failed, or that the wait ran past its limit, and the row says which, in the words the run record keeps. Shown as still in GitHub's checks, it would send a reader to GitHub, where everything is finished, while the change sits. It is due to be continued ahead of new work, so `yoyo status` already lists it as a problem, and that does not change. Where the scheduler recorded why it has not continued the run, the row gives that reason and since when.

A run whose process is gone stays in state 3 as paused, with the words the page already has for it. An item the tracker marks in progress that no run carries is in state 4 as needs a decision, saying that no run is carrying it. An item parked because a developer raised that it cannot be met as written is in state 4, because its run stopped and somebody owes a decision on it.

### Merged comes from records

An item is merged where it is closed and at least one of these is recorded: a landing by the merge queue on any of its runs; a run whose pull request, or whose merge by a person, is recorded as merged; a landed document that answers it; or the record that another item's landed change did its work. These are the records the reading of epics already uses to say a member is done. This view does not ask Git again whether each commit is still on the branch, because that is one question for each of thousands of commits.

The wording of a close reason is never read. A closed item with none of these records is shown as Closed with no merge recorded, which says exactly what is known. Some work from before the harness kept run records will be there although it did merge.

### What has to be recorded that is not today

One field on the run record: when the run entered its current phase, written by the save that changes the phase. A run started before the field exists says not recorded until its next phase. It is a field on an existing record with the same writer, so it needs no ruling under [the rule on new waiting records](../decisions/invariants/new-waiting-records-need-a-ruling.md). The scheduler already dates every reason it keeps on an item, its account of the slots is dated, and the run record already dates GitHub's answer. The only other thing kept is the small file of last states described under keeping the diagram true.

## How items move

The allowed moves are part of the same list as the states and their details. Each move has the state it leaves, the state it reaches, and one sentence saying what causes it. These are the moves between main states:

| From | To | What causes it |
|---|---|---|
| created | 1 or 2 | the item is filed, held or not |
| 1 | 2 | what held it ends |
| 2 | 1 | something holds it |
| 1 | 3 | a person names it for a run although it is held |
| 1 | 4 | it is unparked, or its last smaller piece closes, and its stopped run still needs an answer |
| 2 | 3 | a developer slot takes it |
| 3 | 2 | a start that did not take hold is given back, to be tried again |
| 3 | 4 | the run stops |
| 4 | 3 | the harness carries the run on, or runs the item again |
| 4 | 1 | it is parked or split, or something else holds it once the stop is settled |
| 4 | 2 | the stop is settled and nothing else holds it: its design lands, its raise is retired, or the cause of a failed start has cleared |
| 3 | 5 | the reviewer approves the change |
| 3 | 6 | the change lands in a project with no merge queue |
| 5 | 3 | the change is handed back and repaired |
| 5 | 4 | the approved change cannot land, and its run stops |
| 5 | 1 | the change lands but does not finish the item, which is parked or waits for the rest |
| 5 | 6 | the change lands and finishes the item |
| 1, 2 or 4 | 6 | another item's landed change, or a landed document, did its work |
| any but 6 | Closed with no merge recorded | it is retired, or done with no merge on record |
| 6, or Closed with no merge recorded | 1 or 2 | somebody opens it again |

Within state 3 the moves are:

- starting, to being developed, to in checks here, to in review;
- being developed or in checks here, to in GitHub's checks;
- in GitHub's checks, to answered with nothing having taken it up, and from there to in review or back for repair;
- in checks here or in review, to back for repair, and from repair to checks;
- any step to paused, and back to that step.

Within state 5 they are from the merge queue to checked and reviewed again or landing, and from there to handed back.

## The state diagram, and keeping it true

`What the states mean` opens a page of the dashboard with the diagram. Below it is the list of every state and detail with one sentence for each, and then every move with its sentence, so a reader without graphics loses nothing.

The diagram has one box for each main state, holding its details, and one for Closed with no merge recorded. In checks is one box that stands for three details: here, at GitHub, and answered by GitHub with nothing having taken the change up yet. The box names all three, and the filter offers them apart.

The usual moves are arrows. A less common move may be a line of words under the picture instead, under the heading Less common moves, where an arrow for it would make the picture hard to read. The picture the operator's assistant drew on December 27 does this for three rows of the table: 5 to 1; 1, 2 or 4 to 6; and 6 or closed back to 1 or 2. The words `Any state but 6 can end here` in the Closed box stand for every move that ends there. That picture is the starting point, with the third detail of In checks added.

It is one picture kept in the dashboard's files, with no script library. When [the drawing component](workflow-diagrams.md) is built, the picture may be drawn by it instead.

Three things keep it true:

1. **The picture against the list.** Every box in the picture is marked with the states or details it shows. Every arrow, every line under Less common moves, and the words in the Closed box are marked with the moves they show. A test compares those marks with the list both ways: a state, detail or move missing from the picture fails, and so does one the list does not have. The filter, the rows and the sentences are drawn from the list itself.
2. **The list against the code.** Beside the list is a table that gives, for each step a run can be at, each way the code can end a run, each decision on a stop, each outcome a landing can have, each way the merge queue hands a change back, and each kind of hold, the state or move it leads to. A test reads those kinds from the code's own lists of them and fails where one is missing from the table. So a change that adds a new way for an item to move cannot pass until the list has it, and then the first test asks for the picture.
3. **The list against what happens.** The supervisor's maintenance pass works out the states with the same reading, and compares each unfinished item, and each item closed or opened since, with the state it had at the pass before. Items move more than once between passes. So where run or queue records dated in between show the item passed through other states, the moves through those states are the ones checked. A move the list does not have is filed as one report addressed to the architect, naming the two states, an example item and the time. While that report is unhandled the same pair is not reported again. The item is shown in its new state as usual; nothing is held or refused.

The third needs the states from the pass before. They are kept in one small file in the harness's state folder, written only by that pass: each unfinished item's identifier, state and the time it was read. It holds no waiting work, and nothing reads it but the pass. A lost or unreadable file costs one comparison, and the pass starts again from what it reads.

**Rejected:** comparing states each time the dashboard builds its reading, because the dashboard keeps nothing on disk and files nothing, so a restart would lose what it saw. Also rejected: refusing a move that is not listed, because the list describes what the harness does, and a gap in a description must not stop work.

## One reason for each ready item not started

The scheduler already writes down why it passed over a ready item: on the item itself, and, for a reason that covers a whole look for work, in its account of the empty slots. Status, its lists, the dashboard and the stall alarm each work around those records with a list of exceptions, so every new cause has needed a new fix. One function in the read model replaces those lists. Given a ready item, it answers with the first of these that is recorded:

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

With a developer working, it says what it says today. With none, it says so and then counts what is under way elsewhere, such as `No developer is working right now; 2 pieces are at GitHub's checks and 1 is landing`. A change GitHub has answered about and nothing has taken up is counted apart from those at GitHub's checks. The line never says `no run yet` while such work exists. The page shows the same sentence above the view.

## What becomes of each section of the front page

| Section today | What becomes of it |
|---|---|
| Waiting on you | stays first, unchanged |
| Open epics, Summary | stay, in that order, unchanged |
| Running now and Waiting | replaced by the view; a run's cost, slot, model and newest result move to the item's card |
| Role conversations, now listed in Running now | a short section, Roles at work, below the view |
| Where the work stands | replaced by the view and the counts in its filter |
| Waiting on a decision | keeps only entries about no single work item, such as a proposed change to a document; an entry about an item is that item's row |
| Problems, and every section after it | stay, in the same order |

So the order is: Waiting on you, Open epics, Summary, Work items, Roles at work, Waiting on a decision, Problems, and the rest as they are. The read model's groups of blocked work and what `yoyo status` prints of them do not change.

**Document publications** are not work items, so they are not rows. Those under way are listed under the view in a short list, Documents being published, each with its title, its step and since when. An item that was filed to publish a document is a work item and has its own row.

**The planned work queue page is not built.** This view in the scheduler's order, with state 2 shown, is that page (yoyodyne-ifd.432.56). Its two acts, starting a run on an item and releasing a hold the operator placed, move to the item's card, under the rules the dashboard design gives them: the grant to direct work, one confirmation, and the command line's own code.

## Staying quick with over 4,000 items

- The reading is built with the page's other readings, from the one tracker listing and the run records the dashboard already keeps. It makes no tracker call, Git call or forge call of its own.
- The page is sent every unfinished item, and a count for each state and detail. Finished items, which are most of them, are sent only when a filter shows them or a search starts, and then at most once every five minutes.
- Only the rows shown are drawn.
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
8. **Rows open the item's card,** which later carries the two acts.
9. **Every move is listed in words** below the diagram.

## Build pieces

The view comes first, on what the records already give, as the operator asked for the document pages and his assistant suggested here. It needs no sample data, because its rows are real from the start: anything not worked out yet says so in the row. Each piece can be used when it lands. They belong to the dashboard epic the operator asked for (yoyodyne-8a8zs).

1. **The view on a page of its own,** linked from the page header. The list of states, details and sentences; the reading, with its five tests; and the page with its rows, filter, search, priority order and count of hidden items. A ready item gives the reason the scheduler kept on it, or says `reason not worked out yet`. A run's step says `since: not recorded` where nothing dates it. The front page keeps its sections, so the operator can use the view and say what he wants changed before anything is taken away. The piece also copies the prototype's page and picture into `prototypes/work-item-view`, from the folder its work item names, with a small invented sample in place of the snapshot of the real tracker, which stays out of the repository. About 650 changed lines without the copied files, because the page cannot be checked without the reading, nor the reading seen without the page.
2. **The moves, the diagram and what keeps it true.** The moves in the list, the diagram's page, the two tests, and the comparison in the maintenance pass with its report. Follows piece 1. About 550 changed lines.
3. **One reason for each ready item, and what counts as a stall (yoyodyne-s1x5e).** The function above, used by status, its lists, the dashboard, the line about empty slots and the stall alarm; the running line; and the exceptions it replaces removed. It needs neither piece 1 nor piece 2 and may be built beside them. Whichever of this and piece 1 lands second makes the view use the function. About 600 changed lines.
4. **The times, the other orders and the command line.** The new field on the run record; the three other orders; Documents being published; and `yoyo status --items`, which prints the unfinished items by state, or every item with `--all`, and gives the reading whole with `--json`. Follows pieces 1 and 3. About 500 changed lines.
5. **The view on the front page.** It takes its place there, the replaced sections go, Roles at work is added, the run's details move to the card, and the recorded order of sections changes with it. Follows piece 4. About 500 changed lines.
6. **The two acts on the item's card.** Follows piece 5. About 400 changed lines.

The architect revises the dashboard design's list of sections, its 10-row rule and its work queue page to point here, so that until piece 5 lands it says both what the page does now and what replaces it.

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
- An item whose run raised that it needs a design is in state 4 while it carries the label, and in state 2 once the design lands and nothing else holds it.
- A run waiting on GitHub's checks says GitHub moves it next. Once the answer is on its record and before it takes a slot, it says the harness does, with the answer and when it was read, whether the checks passed, failed or ran past the limit.
- An item whose record cannot be read has a row on first load with the reason.
- Changing the wording of a close reason changes no item's state.
- An item whose time is not recorded says so.
- With the first filter setting, an item that waits on the operator is still shown in Waiting on you.
- The page, `yoyo status` and `yoyo status --items` give the same state and reason for the same item.
- The browser tests cover the view at both window sizes: the first order, the hidden count, a search that matches only hidden items, and the filter by keyboard.

For the diagram:

- Taking an arrow or a line of Less common moves out of the picture, or adding one the list does not have, fails a test. So does the same with a state or a detail.
- Adding a new way for a run to end, or a new decision on a stop, without saying which move it makes fails a test.
- An item that changes state in a way the list does not have is reported once to the architect, and a second item making the same move adds no second report while the first is unhandled.
- An item that passes through several states between two maintenance passes, each by a listed move, is not reported.

## What was considered and not chosen

- **Adding the December 27 case to the list of stall exceptions.** That is what the last five fixes did, and each held only until the next cause.
- **Writing a reason on every ready item at every look for work.** While every slot is taken that would be hundreds of tracker writes to say one thing the account of the slots already says.
- **Working out states in the page's script.** The page and `yoyo status` would then disagree, which is the fault this ends.
- **Reading merged from the close reason for old items only.** Two rules for one word would leave nobody able to say what a count means.
- **Building the view on the front page at once.** The sections it replaces would go before the operator had used what replaces them.
- **Building the reasons and the whole reading before any page.** The operator would wait for two pieces before seeing anything.