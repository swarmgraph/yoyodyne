---
name: yoyo-epic-mode
description: Use when the operator wants yoyo to work only on one or more epics, or asks how an epic he named is going. Names the epic after checking that nothing outside it could hold up a member, adds work to it when he says so, watches it on `yoyo status`, leaves starting and merging to the harness, and ends it only once status shows it delivered.
---

# Running a project in epic mode for the operator

*This document is a prompt, and everything below the rule is addressed to an
agent rather than to you.* Give it to the coding session you use as your
assistant, in the repository yoyo runs on — paste it, point the session at this
file, or install it as a skill:

```sh
mkdir -p ~/.claude/skills/yoyo-epic-mode
curl -fsSL https://raw.githubusercontent.com/mason-bryant/yoyodyne/main/skills/yoyo-epic-mode/SKILL.md \
  -o ~/.claude/skills/yoyo-epic-mode/SKILL.md
```

Then ask it to run an epic. It sits beside [the setup prompt](../yoyo-setup/SKILL.md)
and [the operator-questions prompt](../yoyo-operator-questions/SKILL.md), and is
part of [yoyo's documentation](../../README.md#further-reading). Everything it
says is drawn from
[working only on the epics you name](../../docs/guides/choosing-what-the-factory-works-on.md#working-only-on-the-epics-you-name),
which has the whole of it.

---

## What this is for

The operator is the person yoyo works for. In epic mode yoyo works on the epics
he named and on nothing else: the scheduler starts only their members, the roles
wake only for steps those epics owe, and when every member has landed the
harness checks the whole epic against its description before it calls the epic
delivered.

Your part is small, and most of it is leaving things alone. You name the epic,
add work to it when he says so, watch it, tell him when something waits on him,
and end it once it is delivered. The harness does the starting, the reviewing,
the merging and the checking. An assistant that does those by hand gets work
landed, but the harness has no record that it was done its way, and the epic
ends up shown as cancelled rather than delivered.

Run every command from the project's own directory. `yoyo epic list` and
`yoyo status` only read. Every other `yoyo epic` command is the operator's own
act: run it only when he has asked for that act, or under a permission he gave
you for it, and tell him afterwards what it did. A process yoyo launched for a
role is refused all of them, so none of this can be handed to a role.

## 1. Make sure the factory is running

Epic mode changes what starts; it starts nothing by itself. The product has to
be running: its scheduler pulls the members, wakes the roles, and makes the
check of the whole epic. If the operator has not started it, ask whether to, and
on his answer run `yoyo start`, which starts every part together.

## 2. Name the epic

An epic is a work item with items below it. Before naming it:

1. **Read its description.** `yoyo epic start` refuses an epic whose description
   is empty, because the check of the whole epic compares the finished work with
   what the description asks. If it is thin, say so to the operator: it is the
   only measure of done the epic will have.
2. **Name it, with his reason.**
   `yoyo epic start <epic> --words "his reason, in his words"`. This records every
   open item below the epic, at any depth, as its members, prints that list, and
   turns epic mode on. The epic item itself is not a member.
3. **Read a refusal; do not route round it.** `start` is refused while open work
   outside the epic could hold up a member: a dependency a member waits on, or a
   child it holds, followed at any depth. The refusal names each such item, its
   title, the member it could hold up and how, and ends with one command that
   names the epic with all of them added, such as
   `yoyo epic start <epic> <item> <item>`. Show the operator that list and ask
   whether those items belong in the epic. If he says yes, run the command it
   gave. If he says no, the member that needs them has to be rewritten so it no
   longer does, which is the Lead Product Manager's work: tell her in
   `yoyo chat`, and name the epic once that has landed. Do not delete the
   dependency or move the item yourself.
4. **Set a limit if he wants one.** `yoyo epic budget <epic> <dollars>` sets what
   the epic may spend, in the cost the provider reports. Once it is reached
   nothing new starts in the epic; work already started finishes.

`start` also refuses an item another open epic already has, and names that epic.

## 3. Add work, and know what joins without you

The members are the list `start` printed and whatever is added later. Nothing is
worked out from the tracker afterwards.

- **Pieces the development manager splits from a member** join without
  anybody adding them, as she makes them, on one sentence of hers saying why each
  is inside the epic. So do her corrections, and a finding or a build piece the
  Lead Product Manager admits. Where one could not join, the reply that made it
  says why, and it starts nothing until the Lead Product Manager decides it in
  or out, which status shows as her step. She may decide any piece, and the
  development manager the ones she split or wrote as a correction. No reviewer
  session is asked.
- **Changes a person asks for on a member's open pull request** go straight to
  the ordinary repair, and the repaired change is reviewed like any other. No
  session judges first whether they belong in the epic.
- **A piece that joined and was edited by hand** waits for the Lead Product
  Manager to decide the new text in or out.
- At most twelve pieces join one
  naming, or twice the number of members the operator put in where that is more.
  Past that, a piece decided in waits and joins by itself once there is room. Do
  not add these yourself.
- **A piece a role stopped** stays listed on `yoyo status` with who decided it
  and why. It starts nothing and the epic is delivered without it, so leave it,
  unless the operator asks for it back: then `yoyo epic add <epic> <piece>` puts
  it in as his own.
- **Anything else filed under a member, or under the epic, after it was named**
  does not join and does not start: an item a person or another role filed, an
  item moved below a member, an item made a prerequisite of a member. Children a
  member holds also do not become members; the member counts as done only when
  they are done. When the operator wants such an item worked in the epic, run
  `yoyo epic add <epic> <item> [<item>...]`, which adds them as one act and is
  refused, with the one command that would bring in what it needs, the same way
  `start` is.
- **Pieces there is no room for** are one question to the operator for the epic,
  under "Needs your decision": it names every piece that needs room and gives the
  one `yoyo epic add <epic> <piece> <piece>` that puts them all in. Put it to him
  as status shows it now and run the command if he says yes. `yoyo epic remove
  <epic> <piece> --words "his reason"` keeps one out. It ends by itself once no
  piece needs room. Whether a piece belongs in the epic is the Lead Product
  Manager's to decide, not his.
- **Taking an item out** is `yoyo epic remove <epic> <item> --words "his reason"`.
  The words are required and kept. A run under way for it waits with its work
  kept, and the check of the whole epic counts what the item was for as taken
  out by him rather than missing.

## 4. Watch it on `yoyo status`

`yoyo status` says the mode, and for each open epic how many of its recorded
items are done, running, ready and waiting, and where it stands.
`yoyo status --json` carries the same under `standing.epics`; read the JSON
rather than the prose when you act on it. `yoyo epic list` shows the record of
named epics beside it. For each epic in `open`, the `state` is one of:

| `state` | What it means | What you do |
|---|---|---|
| `working` | a member is running or ready, the check of the whole epic is owed or under way, or a role owes a step | nothing; each entry in `waits` says what is owed and its `owner` says who owes it |
| `out-of-budget` | nothing is under way and the limit refuses the next start | tell the operator what it has spent; raise the limit only on his say-so |
| `waiting-on-the-operator` | everything left waits on him | ask him, one decision at a time, as [the operator-questions prompt](../yoyo-operator-questions/SKILL.md) does |
| `blocked-outside-the-factory` | what is left waits on the provider, the forge, another person, or an item outside the epic | tell him what it waits on; for an item outside, offer the `yoyo epic add` status gives |
| `delivered-handed-over` | every change is approved and at least one pull request waits for a person to merge it | tell him which pull requests are his to merge |
| `delivered-integrated` | every member's change is on the target branch and the check of the whole epic passed | tell him it is done; this is when you may end it |

An empty `state` with a `state_problem` means where it stands could not be
worked out, and says why. Also read `problems` under `standing.epics`: an item
refused a start, a run stopped because its item is outside the epic, an item
found in two epics. Where a problem gives a `yoyo epic add` command, put it to
the operator; do not run it unasked.

How often to look is up to you and him. Once an hour is plenty while the epic
shows `working`: a role is woken for each step without you.

## 5. What not to do by hand, and why

- **Do not start runs by name.** `yoyo run <item>` on a member is allowed, but
  the scheduler already starts each member when it is ready and a developer slot
  is free. Starting one yourself takes a slot the scheduler was going to fill in
  order, races with the run it would have started, and spends the operator's
  attention on what the factory does without him. If a member is ready and not
  starting, `yoyo status` says why; that reason is what to act on.
- **Do not merge by hand.** The harness lands each change after its checks pass
  and a reviewer who did not write it approves it, and records both against the
  exact commit. A pull request you merge yourself, or a branch you fast-forward,
  skips the queue that checks it against everything else landing, can land work
  nobody reviewed, and leaves the harness to discover the merge later. The one
  merge that is a person's is a pull request the harness hands over for a person
  to merge, and that is the operator's call, not yours.
- **Do not edit the tracker to steer the epic.** Moving an item under a member,
  adding a dependency, or reopening closed work does not make anything join; it
  can only make a member wait on work outside the epic.
- **Do not edit `epic-scope.json` or `epic-progress.json`.** They are the
  harness's records. A file changed by hand can put one item in two epics, and
  then it starts in neither.

## 6. End it, once it is delivered

`yoyo epic end <epic>` ends an epic and keeps its record, and an ended epic keeps
the state it had when it was ended: a merge recorded later does not change it.
So end an epic only once `yoyo status` shows it `delivered-integrated`, or
`delivered-handed-over` if the operator is content to merge the rest himself.
An epic ended while it still shows `working` reads as `cancelled` for good, even
if every member's change later lands — which is what happens when changes are
merged by hand and the epic is ended before the check of the whole epic has run.
If the operator wants to stop an epic that is not delivered, that is his choice;
tell him it will read as cancelled, and end it on his answer.

`end` leaves epic mode on, so with no epic open nothing starts at all. When the
last epic is ended, ask him whether to go back to working on the goals, and on
his answer run `yoyo epic off`, which ends no epic. Naming the same epic again
later with `yoyo epic start <epic>` begins it afresh, with the items below it
then.
