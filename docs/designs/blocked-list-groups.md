---
id: blocked-list-groups
kind: design
title: 'The Blocked list in groups: what waits on the operator first, work outside the open epics apart and uncounted'
supports:
    - v1-goals
covers:
    - internal/readmodel/blockedgroups.go
    - internal/maystart/inside.go
checked_at: 5d6a5397936996b589c0b497f09f2d346fd005f5
status: active
revisions:
    - action: created
      by: architect
      at: 2026-12-03T02:49:10.634651Z
      reason: 'Ruling for yoyodyne-sg5o, built by yoyodyne-vocj: the operator''s Dec 2 direction to group the Blocked list. Every group closed on load; waiting on you first with each step shown; an entry naming him with no step is a harness fault; work outside open epics one uncounted group last while epic mode is on; reports and epics placed; what yoyo status prints. A design of its own so it does not collide with two revisions owed on the dashboard design.'
    - action: amended
      by: architect
      at: 2026-12-03T17:37:13.698975Z
      reason: The section said the design was written before the code that builds the list was read and that the build would read it first. The build has since landed (Dec 2, 21:39 PST), so the section now says the grouping is built and where. Adds a coverage header naming the read model's blocked groups code and the code that decides whether work is inside an open epic. No rule of the design changes.
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-12-03T02:49:10.634651Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4508, for document-4508.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-12-03T17:37:13.698975Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4696, for document-4696.1 under the automatic approval policy
---
# The Blocked list in groups

## What this is for

On December 2, 2026, about 18:23 PST, the operator looked at the dashboard's Blocked list, then 89 entries long, and asked that it be grouped by who or what each entry waits on, with work outside every open epic kept as its own group while epic mode is on, because that work will not start until it is put into an epic. At about 18:29 PST he added that the groups should open and close and be closed by default, that the entries waiting on him about which he can do something should be at the top, and that it should be clear what he can do about each. At that moment 74 of the 89 entries were outside every open epic.

This design serves the plain-language goal in [the v1 goals](../product/goals/v1-goals.md): the important findings stand out, and every distinction survives a terminal. It also serves the measure of useful work per hour of the owner's attention, because a list where his own steps sit among 88 entries he cannot act on costs him time to read. It is built by the item for grouping the Blocked list (yoyodyne-vocj), and it is the ruling the ruling item (yoyodyne-sg5o) asks for.

It adds to [the observability and dashboard design](observability-and-dashboard.md) and changes none of its rules. That design's read model builds every list a surface shows, and every surface only presents it. The grouping below is worked out there, once, and the dashboard and `yoyo status` show the same groups in the same order from the same answer.

## What the Blocked list holds

The Blocked list is the list the dashboard and `yoyo status` show under Blocked, with its count: the entries waiting on a decision somebody owes or on other work. This design changes how those entries are arranged and counted, not which entries exist. An entry is removed or moved only where a rule below says so.

The grouping is built. The item for grouping the Blocked list (yoyodyne-vocj) landed on main on December 2, 2026, at 21:39 PST. The groups are worked out in the read model, in its code for blocked groups. Whether an item is inside an open epic is answered there by the same code that decides whether work may start while epic mode is on, as the section on work outside the open epics requires. Where a later reading of the built code finds it differs from a rule below, this design is revised to say so.

## The groups, in order

The read model puts every entry in exactly one group, tested in this order, and shows the groups in this order:

1. **Waiting on you.** Entries whose owner, as [the ownership resolver](ownership-and-the-operator.md) returns it, is the operator for a reason on his closed list, and which offer him a step he can take now. Entries outside the open epics stay here too, because his answer may be what puts them inside.
2. **Waiting on the Lead Product Manager.**
3. **Waiting on the architect.**
4. **Waiting on the development manager.**
5. **Waiting on** each program manager instance, one group per instance, named in full.
6. **Waiting on other work.** Entries held by another item that is not finished, each naming that item.
7. **Waiting on a fault in the harness.** Entries whose owner is the harness, and every entry that names the operator but offers him no step.
8. **Outside the open epics.** Only while epic mode is on: every entry for work outside every open epic, except those in group 1.

Groups 2 to 7 take an entry by the owner the ownership resolver returns for it, and choose none of their own. A group with no entries is not shown, except group 1, which always shows, reading `Nothing waits on you` when it is empty. Within a group, the entry that has waited longest comes first.

## Open and closed

Every group can be opened and closed, and every group is closed when the page loads, group 1 included, as the operator asked. A closed group still shows its name and its count, for example `Waiting on the architect: 10`.

Group 1 stays impossible to miss while closed in three ways. It is always the first group. Its heading begins with the words `Waiting on you` and the count, set apart from the other headings in words as well as in color. The same count is the attention count in the top status band and the answer to What needs you in the summary that opens the page, so the operator sees it before he reaches the list. A group the operator opens stays open until the page is reloaded; the page keeps no other state.

## What the operator can do, on each entry

Every entry in group 1 says what the operator can do, in one of two forms:

- **A command.** The command to type, whole, set in backticks so it can be copied, and one sentence saying what it does.
- **A question.** Every answer the harness accepts, each with the command or control that gives it and one sentence saying what it causes. A yes or no question shows both answers.

Where the dashboard already offers approve, decline or ask about it first for the entry, those controls appear on it as well.

An entry leaves group 1 on the first look after the harness has recorded his answer, and goes wherever its new owner puts it, or leaves the list.

An entry that names the operator but offers no step, or offers fewer answers than its question takes, is not his to move. It is a fault in the harness, goes to group 7 with the sentence `This names you, but offers no step you can take; the harness has to be fixed`, and is a factory problem of kind broken. The entry about whether the fix for the meter readers (yoyodyne-95n3) belongs in the upkeep epic, which offered only the command for yes, is the case this rule is for.

## Outside the open epics

While epic mode is on, group 8 holds every entry for work outside every open epic. Whether an item is inside comes from the same function that decides whether work may start while epic mode is on, called by the read model, never a second copy of that rule. An open epic and its members are inside.

The group is shown last, closed, under the heading `Outside the open epics: N` and the sentence `Nothing here starts until it is added to an open epic, or epic mode is turned off.` Its entries are not counted as blocked: not in the dashboard's Blocked count, not in the summary's What is blocked, and not in `yoyo status`. Its own count is shown beside its name and nowhere else.

With epic mode off, group 8 does not exist. Its entries go to the groups 2 to 7 their owners name, and are counted as any other entry is.

## Reports and epics

- **A report that names a work item** goes with that item: outside when the item is outside, otherwise in the group of the role it is addressed to, or the Lead Product Manager's where it is addressed to none.
- **A report that names no work item**, or is about the harness itself, is never put outside the open epics. Factory health is shown whatever epic mode says.
- **An open epic is never an entry of its own.** It carries no work of its own; its members are its work and appear as entries. An epic listed today as a role's work in conversation leaves the list.

## What `yoyo status` prints

A terminal cannot fold a list, so `yoyo status` prints one line for each group, in the same order, with its name and count, and the line for group 8 carries its sentence. Under group 1 it prints every entry with its step, as the page does. It prints the entries of other groups only when asked with `yoyo status --blocked`, which prints every entry of every group. `yoyo status --json` carries every group with its name, its count, whether that count is in the Blocked count, and its entries.

## Alternatives rejected

- **Group 1 open when the page loads.** The operator asked for every group closed. The status band and the summary already put its count first.
- **Leaving work outside the epics in the count.** It is not held by anybody; it is waiting by design, and counting it buried the 15 entries that were blocked.
- **Each surface grouping for itself.** The page and `yoyo status` could then disagree about the same records.
- **A second copy of the rule for inside or outside an epic.** It would drift from the rule that decides what starts.
- **Putting an entry that names the operator but offers no step in his group.** It asks him for something he cannot give, which is the fault the operator found.

## What a reviewer can check

- Every group is closed on page load and shows its name and count while closed; group 1 always shows, first.
- Every entry in group 1 shows a command or every accepted answer with what each causes, and none offers fewer answers than its question takes.
- An entry leaves group 1 once his answer is recorded.
- With epic mode on, entries outside every open epic sit in group 8, last, with its sentence, and no Blocked count includes them; with it off, group 8 is absent and those entries are counted.
- A report naming no item is never in group 8; an open epic is never an entry.
- The page, `yoyo status` and `yoyo status --json` show the same groups, order and counts for the same answer.
- The wording passes the project's word check.

## Build pieces

One piece, the item for grouping the Blocked list (yoyodyne-vocj): the grouping in the read model, the page, `yoyo status` and its new option, and the tests its done list names. It is expected within the size range the operating rules set.