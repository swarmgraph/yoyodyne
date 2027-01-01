---
id: working-on-one-epic
kind: guide
title: 'Working on one epic: a short guide'
covers:
    - internal/epicscope
    - internal/maystart
    - internal/epicprogress
    - internal/epiccheck
    - internal/epiccost
checked_at: 41424b1de5396ad14cfec1a19ef4f17ae858f2a0
built: built
parent: epic-mode
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-26T06:14:17.695502Z
    reason: The guide said nothing outside a named epic starts while epic mode is on. The code starts the check of a document whether or not epic mode is on (internal/maystart/maystart.go, the documentCheck case), so the opening now says so.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-26T06:14:17.695502Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 90, for document-90.1 under the automatic approval policy
---
# Working on one epic: a short guide

Part of: overview > epic-mode

An epic is a work item that holds other work items below it. Naming an epic tells
the factory to work on that epic's items and nothing else until you say otherwise.
This is epic mode. While it is on, work outside every epic you named does not start.
One thing is not held back: the check of whether a document is still true of the
code it covers runs whether or not epic mode is on, for a document inside the open
epics or outside them. It starts no work item, so it is not work outside the epics.

This page takes you from naming an epic to seeing it delivered. It says what to
type and what to expect. The full rules are in the guide to choosing what the factory works on, under
[working only on the epics you name](../choosing-what-the-factory-works-on.md#working-only-on-the-epics-you-name),
and in the guide beside this one, under [which epics the factory works on](which-epics-the-factory-works-on.md#which-epics-the-factory-works-on),
and each step below links to the part that covers it.

Every `yoyo epic` command except `list` is yours alone: no role can run one.

## 1. Get the epic ready

Two things have to be true before an epic can be named.

- **It has a description.** When every item is done, the harness checks the
  finished work against what the description asks, so `yoyo epic start` refuses
  an epic whose description is empty. Write down what the epic is meant to deliver,
  in the words you would use to judge it done.
- **Nothing open outside it could hold up one of its items.** Nothing outside the
  epic starts while epic mode is on, so an item that waits on outside work would
  wait for ever. `start` follows every dependency and every child item from the
  epic and its items, and refuses if it reaches open work outside the epic. The
  refusal names each such item, the one it could hold up, and how. It ends with
  one `yoyo epic start` command that names the epic with all of them added. Run
  that, or change the links first so the work is not needed. See
  [the refusal](../choosing-what-the-factory-works-on.md#working-only-on-the-epics-you-name).

The items the epic will work on are the open items below it, so file them under it
first.

## 2. Start it

```bash
yoyo epic start <epic-id> --words "finish this first"
```

This names the epic and turns epic mode on. It prints the items it recorded: every
open item below the epic at that moment. Those are the epic's members. The epic
itself is not one of them.

The members are recorded once. An item you file below the epic later does not join
on its own: add it, as in the next step. An item that another open epic already has
is refused, and the refusal names that epic.

## 3. Add an item

```bash
yoyo epic add <epic-id> <item-id>
```

You can add several items in one command. `add` is refused in the same way `start`
is, where an item you add waits on open work outside the epic, and its refusal gives
the one `add` that brings all of that work in too.

**Pieces filed under a member.** The development manager may split a member into
smaller pieces, or replace it. Such a piece joins the epic without you as it is made, on
one sentence of hers saying why it is inside, and so does a correction she writes. It
stays out where open work outside the epic could block it, or where you took out what it
came from, and waits where the epic has no room. The Lead Product Manager is told once of each piece
she let in. Changing the text of a piece that joined takes such a sentence too; a change
made by hand leaves the piece waiting for the Lead Product Manager to decide it. Anything else filed under a member, by you or another role,
does not join until you add it with `yoyo epic add`.

**In or out by a role's decision.** The Lead Product Manager can also decide any such
piece in or out, and the development manager can decide the ones she split or wrote as
a correction. A piece neither of them decided starts nothing, and deciding it is a step the
Lead Product Manager owes; no reviewer session is asked. A piece decided out after it
joined stops: a run of it waits with its work kept, and the epic can be delivered
without it. A piece the Lead Product Manager decided out cannot be let in by the
development manager, and one you took out can be put back only by you.

**Findings.** When the Lead Product Manager admits work from a report and names an
open epic it may belong to, it joins on the sentence given with it and may start. Where a
check kept it out, it starts nothing until the Lead Product Manager decides it. The epic
carries on meanwhile.

At most twelve pieces join one epic without you, or twice the number of members you put
in where that is more, counting split pieces, corrections and findings together. You make
room by adding members. A piece decided inside while there is no room starts nothing and
joins by itself once there is some, the one that has waited longest first. Meanwhile you
are asked one question for the epic, under "Needs your decision" and once in Slack: it
names every piece that needs room and gives the one `yoyo epic add` that puts them all in.
It ends by itself once none needs room. `yoyo status` shows each one that joined,
where it came from, the role that decided it and why, how many have joined and how many may. See
[what joins a named epic](../choosing-what-the-factory-works-on.md#what-joins-a-named-epic).

To take an item out, or to keep out one that waits for room, give your reason:

```bash
yoyo epic remove <epic-id> <item-id> --words "not needed now"
```

## 4. See where it stands

```bash
yoyo status
yoyo epic list
```

`yoyo status` shows each open epic: how many of its items are done, running, ready
and waiting, and one state for the epic as a whole, such as **Working**, **Waiting
on the operator** or **Delivered, integrated**. Where something is owed, it names
who owes it: you, a role, or something outside the factory, such as the forge. It
gives the `yoyo epic add` command for an item that was refused a start because it
is outside the epic. `yoyo epic list` shows the record of the epics you named. The
states, and what each means, are in
[where a named epic stands](which-epics-the-factory-works-on.md#where-a-named-epic-stands).

When every member is done, the epic is not yet delivered. A reviewer session that
did none of the work checks the whole of it against the description, with the
project's checks run on the result. Where a run of a member, or of an item you took
out, passed an environment's test, such as the dashboard's browser test, and nothing shows that pass still
holds for the result, the harness runs that test on the result too, after its
install steps, and charges it to the epic. A failing test is named to the
reviewer session as what the epic lacks. Where the check finds something missing, the
development manager writes one item to correct it, which joins as a piece does,
and the check is made again once it lands. Only a check that finds everything met
marks the epic delivered.

## 5. Set its budget

```bash
yoyo epic budget <epic-id> 40
```

This sets the most the epic may spend, in US dollars of the cost the provider
reports. An epic has no limit until you set one. Running the command again replaces
the limit, to raise it or lower it. Once the epic has spent its limit, nothing new
starts in it, but work already started finishes its repairs, review and landing, so
the epic can end a little above its limit. `yoyo status` shows what it has spent,
warns at four fifths of the limit, and says by how much a finished epic went over.
See [the budget](../choosing-what-the-factory-works-on.md#working-only-on-the-epics-you-name).

## 6. End it

```bash
yoyo epic end <epic-id>   # ends this epic; its record is kept
yoyo epic off                # turns epic mode off; no epic is ended
```

Ending an epic does not turn epic mode off, even when it was the last one, and
turning epic mode off ends no epic. Once epic mode is off, the factory goes back to
working on your whole backlog in its usual order. `yoyo epic start` on the same
epic later names it again, with the items below it then.

## Running by hand, with no scheduler watching

Most of epic mode is carried out by the product while it runs: by the scheduler
that watches the backlog, and by the regular check of the forge. `yoyo start` runs
both for you; `yoyo work --watch` runs the scheduler alone. If you run the project
by hand instead, here is what still happens and what does not.

What still holds:

- **The refusals.** A run you start yourself, with `/work <id>` in `yoyo chat` or
  with `yoyo run`, is refused for an item outside every open epic, and refused once
  the epic's budget is spent. Only a review you ask for with `yoyo review` starts
  whatever epic mode says.
- **The record.** What each run costs counts toward its epic, and `yoyo status`
  shows the epic's state as it would otherwise.
- **Your conversation.** Your own conversation with any role always starts.

What waits for a scheduler:

- **Letting in a piece that waited for room, and checking the whole epic.** These happen beside the
  scheduler's pulls of the backlog. `yoyo work` without `--watch` makes them while
  it runs and returns once there is nothing left to start, so after the last member
  lands, run `yoyo work` again and see in `yoyo status` whether the check is still
  owed. `/work <id>` and `yoyo run` make neither.
- **Waking the roles.** With epic mode on, the Lead Product Manager, the
  development manager and the architect do not work on a clock. The scheduler
  wakes one only when an open epic has a step waiting on that role. With no
  `yoyo work` running, nothing wakes them: a step `yoyo status` names as a role's
  waits until a scheduler runs, or until you talk to that role yourself with
  `yoyo chat` or `yoyo agent chat <name>`. A member a role's conversation
  carries is no role's step while a piece broken out of it, or an item it
  depends on, is unfinished: `yoyo status` names it as waiting on that work, and
  nothing wakes a role for it. Once that work is finished, a member with pieces
  is the Lead Product Manager's to close, and any other goes back to the role
  whose conversation carries it. A running scheduler works the steps out from a
  picture of where the work stands that it keeps for up to five minutes, and
  builds again sooner when a report is filed or handled, a run or pass it
  started ends, or you name, end, add to or take from an epic. So a step can
  show in `yoyo status` up to five minutes before the scheduler sees it, while
  a report filed or handled is seen at the next pull.
- **Comments on pull requests.** Reading what people said on a member's pull
  request, open or merged, and acting on it, is part of the regular check of the
  forge that `yoyo start` runs, so none of it happens while the product is not
  started.

Starting the product later carries on from where the record says the epic is;
nothing done by hand has to be done again.
