---
id: every-work-item-and-its-state
kind: design
title: 'Every work item and its state: one view on the front page, and one reason for each item that has not started'
supports:
    - v1-goals
built: proposed
parent: dashboard-design
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-28T02:38:24.827274Z
    reason: Designs the front page as one view of all work items with their states, a filter menu and the state diagram (yoyodyne-nznjq), together with the one source for why a ready item has not started and what counts as a stall (yoyodyne-s1x5e), because both need the same states and reasons. States come from records and never from wording; the view replaces four sections of the page and the planned work queue page; a stall is said only where no current reason is recorded. Read at main bd36f0f4.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-28T02:38:24.827274Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7438, for document-7438.1 under the automatic approval policy
---
# Every work item and its state

Part of: overview > dashboard > dashboard-design

## What this is for

On December 27, 2026, at about 17:27 PST, the operator looked at the dashboard and asked why it said nothing was running. Three items were under way: two at GitHub's checks and one landing. The page is divided by stage, so an item moves from section to section as it goes, and `yoyo status` called an ordinary wait a stall in the same minute.

He then asked for this, in his own words: "I think instead of the "Running now" panel (and probably some others), I'd like a view of all work items in the system, with their states. It should have a pop up filter menu which, by default, hides items in 1,2, and 6. [...] It should have a link at the top with that state diagram for users to get an explanation."

This design answers the front page item (yoyodyne-nznjq) and the item on false stalls (yoyodyne-s1x5e) together, because both need the same states and the same reasons. It serves the goals that the harness's surfaces read clearly and that the operator can see what the system does on their behalf. It sits under [the dashboard design](dashboard-design.md), whose rules hold here except where this design names one it changes. It was written from the code on main at bd36f0f4.

Only the quoted words are the operator's. The prototype his assistant made is the assistant's, and no answer from the operator on it had been received when this was written. The section on where this differs from the prototype is there so he can be shown the differences before any piece is admitted.

## The view

This is a sketch of the front page at desktop width:

```
yoyodyne        read at 17:44 PST      Waiting on you: 1     Backlog  Delivery  Design documents

Waiting on you (1)
  Approve the revision of the brief ...                     [Approve] [Decline] [Ask first]

Work items                                                  What the states mean
No developer is working right now. 2 pieces are at GitHub's checks and 1 is landing.
[Filter]  [Search        ]  Order: longest in its state first
Showing 8 of 4,107. The filter hides 4,099: 390 not started and held back, 12 ready, ...  Show all

P1  Owner document page: talk with a role          3 Being worked on
    yoyodyne-vccte                                 in GitHub's checks, since 17:12 PST (32 minutes)
                                                   GitHub moves it next
P1  The document header keeps the outcomes         5 Approved
    yoyodyne-qf41w                                 landing, since 17:41 PST (3 minutes)
                                                   the harness moves it next
```

The rows and counts in the sketch are examples. On a phone each item is the same lines in one column.

- **Every work item appears once,** in exactly one state. The rule that no list shows more than 10 rows on load does not apply to this view. It shows 100 rows at a time, with a button for the next 100.
- **Each row gives** the priority, the title with the identifier after it in smaller type, the main state by number and name, the detail within that state, when it entered that state and how long ago, and who moves it next or which item it comes after, by title. An item the Lead Product Manager placed first says so. Choosing a row opens the item's card.
- **The Filter button opens a menu** with a checkbox and a count for each main state, each detail within a state, and each priority. On first load, states 1, 2 and 6 are hidden, as the operator asked, and so is Closed with no merge recorded, since such work is over. The browser keeps the reader's choice; one button returns to the first setting.
- **A line above the rows always says how many items are hidden** and in which states. A search looks at title and identifier over every item. Where it matches only hidden items it says so and offers to show them.
- **Four orders:** longest in its state first, which is the first setting; priority; the order the scheduler pulls work, from the same function the scheduler calls; and most recently changed.
- **What needs the operator stays above the view,** in Waiting on you, whatever the filter hides.
- **It works at phone size and in both colour schemes,** and every difference is in words, never in colour alone.

## The states

The read model works out each item's state once, in one new reading, and every surface shows that answer. The page's script works out nothing. The tests below are asked in this order, and the first that holds decides.

1. Closed in the tracker: state 6, or Closed with no merge recorded.
2. Carried by a run that has not ended, or by an approved change in a merge queue: state 3 or 5.
3. Held after a run that stopped, and not parked for another reason: state 4.
4. Held for any other reason: state 1.
5. Otherwise: state 2.

An item no test can place, because a record could not be read, is shown in state 1 as cannot be read, with the reason, and is never left out.

### Which record says each state, since when, and who moves it

| State and detail | Record | Since | Who moves it next |
|---|---|---|---|
| 1 Parked | the parking on the item | when it was parked, on the item | the Lead Product Manager |
| 1 Needs a design | the needs-design label | when the harness first saw the label | the architect |
| 1 Comes after another item | the item's link, and the reason the scheduler kept | the date on that reason | the item it comes after |
| 1 Covered by its own smaller pieces | the open child items | not recorded; the row gives when it was filed | the open pieces |
| 1 Done in a role's conversation | the item's marker | not recorded; the row gives when it was filed | that role |
| 1 Needs a step only the operator can take | the step declared on the item | not recorded; the row gives when it was filed | the operator |
| 1 Paused by an instruction | the unresolved directive | when the directive was given | the Lead Product Manager |
| 1 Outside the open epics, or the epic's budget is spent | the record of named epics | the date on the scheduler's reason where it kept one | the operator, by adding it or raising the budget |
| 1 Waits on another factory, or on something the repository lacks | the reason the scheduler kept | the date on that reason | as the reason says |
| 2 Comes after work that changes the same files | the reason the scheduler kept | the date on that reason | the item it comes after |
| 2 Left for another slot, tried and waiting to be tried again, or waiting on a usage limit | the reason the scheduler kept | the date on that reason | as the reason says |
| 2 No free slot | the scheduler's account that every slot is taken | the date on that account | the harness |
| 2 New work is stopped for everything | the hold, limit or outage that is stopping it | when it began | as that record says |
| 2 Nothing is starting | no current reason, as the next section says | when the wait began | the harness |
| 3 Starting, being developed, back for repair, in review | the run's phase, and its count of repair rounds | the new field below | the harness |
| 3 In checks here | the run's check stage | when the stage started | the harness |
| 3 In GitHub's checks | the run's wait on the forge | when the commit was pushed | GitHub |
| 3 Paused for something outside it | the run's own record of its wait | when that wait began, where it says | as the wait says |
| 4 Needs a decision, or failed, timed out or cancelled | the stopped run and the hold on the item | when it came to be held | the development manager |
| 4 Decided, and waiting for the harness to act | the recorded decision | when it was decided | the harness |
| 4 Waiting on other work, by decision | the decision naming that work | when it was decided | the item it waits on |
| 4 Cannot be met as written | the developer's raise | when it was raised | the development manager |
| 4 Needs a design first | the stopped run that raised the question | when that run ended | the architect |
| 5 In the merge queue | the approved change's entry | when it was admitted | the harness |
| 5 Checked and reviewed again on latest main, or landing | the queue's current step | when the step began | the harness |
| 5 Handed back | the queue's record of handing it back | when it was handed back | the development manager |
| 6 Merged | a landing on record, as below | when it landed | nobody |
| Closed with no merge recorded | the tracker | when it was closed | nobody |

Where no moment is recorded, the row says `since: not recorded`, followed by when the item was filed. It never shows the filing time as the time it entered the state.

A run whose process is gone stays in state 3 as paused, with the words the page already has for it. An item the tracker marks in progress that no run carries is in state 4 as needs a decision, saying that no run is carrying it. An item parked because a developer raised that it cannot be met as written is in state 4, because its run stopped and somebody owes a decision on it.

### Merged comes from records

An item is merged where it is closed and at least one of these is recorded: a landing by the merge queue on any of its runs; a run whose pull request, or whose merge by a person, is recorded as merged; a landed document that answers it; or the record that another item's landed change did its work. These are the records the reading of epics already uses to say a member is done. This view does not ask Git again whether each commit is still on the branch, because that is one question for each of thousands of commits.

The wording of a close reason is never read. A closed item with none of these records is shown as Closed with no merge recorded, which says exactly what is known. Some work from before the harness kept run records will be there although it did merge.

### What has to be recorded that is not today

One field on the run record: when the run entered its current phase, written by the save that changes the phase. A run started before the field exists says not recorded until its next phase. It is a field on an existing record with the same writer, so it needs no ruling under [the rule on new waiting records](../decisions/invariants/new-waiting-records-need-a-ruling.md). Nothing else is added. The scheduler already dates every reason it keeps on an item, and its account of the slots is dated as well.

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

With a developer working, it says what it says today. With none, it says so and then counts what is under way elsewhere, such as `No developer is working right now; 2 pieces are at GitHub's checks and 1 is landing`. It never says `no run yet` while such work exists. The page shows the same sentence above the view.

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

## The state diagram

`What the states mean` opens a page of the dashboard with the diagram and, below it, the list of every state and detail with one sentence for each, so a reader without graphics loses nothing.

The diagram has one box for each main state, holding its details, and one for Closed with no merge recorded. In checks is one box, although the filter offers its two details apart. The arrows are:

- created, to 1 or 2;
- 1 to 2 when what held it ends, and 2 to 1 when something holds it;
- 2 to 3 when a developer slot takes it;
- within 3: starting, being developed, in checks, in review, and from checks or review back for repair;
- 3 to 4 when the run stops, and 4 to 3 when the harness carries it on or runs it again;
- 4 to 1 when it is parked;
- 3 to 5 when the reviewer approves, and 5 to 3 when it is handed back and repaired;
- 5 to 6 when it lands;
- any state but 6 to Closed with no merge recorded.

It is one picture kept in the dashboard's files, with no script library. The states, details and sentences are one list in the read model, and the filter, the rows and the list below the diagram are all drawn from it. A test compares the names in the picture with that list, both ways, so neither can change alone. When [the drawing component](workflow-diagrams.md) is built, the picture may be drawn by it instead.

## Staying quick with over 4,000 items

- The reading is built with the page's other readings, from the one tracker listing and the run records the dashboard already keeps. It makes no tracker call, Git call or forge call of its own.
- The page is sent every unfinished item, and a count for each state and detail. Finished items, which are most of them, are sent only when a filter shows them or a search starts, and then at most once every five minutes.
- Only the rows shown are drawn.
- A test with 5,000 items, 500 of them unfinished, holds the first answer to 512 KiB and checks that building it makes one tracker listing.

The view is served at `/api/work-items` under the dashboard's existing token rules. It keeps nothing on disk, so a restart loses nothing.

## Where this differs from the prototype

1. **A stopped run that waits on other work, by the development manager's decision, is in state 4 and is shown.** The prototype puts it in state 1, which the filter hides. Its run has stopped and its change is kept, so it is under way in the sense the operator asked to see. The first view will therefore show more rows than the prototype's 8.
2. **Merged comes from records.** The prototype reads the close reason's wording, so its counts of merged and closed items will differ from these.
3. **Closed without merging reads Closed with no merge recorded,** because for old items that is all that is known.
4. **Times are filled in** for checks on this machine, approved changes, no free slot, and items that come after another. The prototype could not show them.
5. **Documents being published** have a short list of their own.
6. **Rows open the item's card,** which later carries the two acts.

## Build pieces

In this order. Each can be used when it lands.

1. **One reason for each ready item, and what counts as a stall (yoyodyne-s1x5e).** The function above, used by status, its lists, the dashboard, the line about empty slots and the stall alarm; the running line; and the exceptions it replaces removed. Its tests are in the next section. About 600 changed lines.
2. **Every item's state, on the command line.** The list of states and sentences, the reading, the new field on the run record, and `yoyo status --items`, which prints the unfinished items by state, or every item with `--all`, and gives the reading whole with `--json`. Follows piece 1. About 600 changed lines.
3. **The view and the diagram on a page of their own,** linked from the page header, with the filter, search, orders and Documents being published. The front page keeps its sections, so the operator can use the view and say what he wants changed before anything is taken away. Follows piece 2. About 600 changed lines.
4. **The view on the front page.** It takes its place there, the replaced sections go, Roles at work is added, the run's details move to the card, and the recorded order of sections changes with it. Follows piece 3. About 500 changed lines.
5. **The two acts on the item's card.** Follows piece 4. About 400 changed lines.

The architect revises the dashboard design's list of sections, its 10-row rule and its work queue page to point here, so that until piece 4 lands it says both what the page does now and what replaces it.

## What a reviewer can check

For piece 1:

- Free slots, two pieces at GitHub's checks, one landing, and three ready items that change the same files as one of them: no surface says stall or no run yet, and each names the pieces under way and what the three items come after.
- At the limit on open pull requests, every surface names the limit, the count, and that landing them is the harness's move.
- A kind of reason the reading does not know is passed on in the scheduler's words and is not called a stall.
- A free slot and an item that could start, with no recorded reason for ten minutes, is called a stall by every surface. So is the same case with a recorded reason and a scheduler whose latest look began more than ten minutes ago.
- The tests of the earlier single fixes still pass.

For the rest:

- Every item in the tracker is in exactly one state, and the counts in the filter add up to the number of items.
- Changing the wording of a close reason changes no item's state.
- An item whose time is not recorded says so.
- With the first filter setting, an item that waits on the operator is still shown in Waiting on you.
- The page, `yoyo status` and `yoyo status --items` give the same state and reason for the same item.
- The browser tests cover the view at both window sizes: the hidden count, a search that matches only hidden items, and the filter by keyboard.

## What was considered and not chosen

- **Adding the December 27 case to the list of stall exceptions.** That is what the last five fixes did, and each held only until the next cause.
- **Writing a reason on every ready item at every look for work.** While every slot is taken that would be hundreds of tracker writes to say one thing the account of the slots already says.
- **Working out states in the page's script.** The page and `yoyo status` would then disagree, which is the fault this ends.
- **Reading merged from the close reason for old items only.** Two rules for one word would leave nobody able to say what a count means.
- **Building the view on the front page at once.** The sections it replaces would go before the operator had used what replaces them.