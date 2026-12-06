---
id: blocked-list-groups
kind: design
title: 'The Blocked list in groups: what waits on the operator first, work outside the open epics apart and uncounted, reports listed apart'
supports:
    - v1-goals
covers:
    - internal/readmodel/blockedgroups.go
    - internal/maystart/inside.go
    - internal/readmodel/epicwake.go
checked_at: 8a37fa54fb22f9bb3d7d1965a316a4b8126e8d39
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
    - action: amended
      by: architect
      at: 2026-12-04T03:55:03.912307Z
      reason: 'yoyodyne-vq6b: the operator''s directions of Dec 3 2026 at about 18:31 and 18:36 PST. While epic mode is on, an entry is listed under a role only when the read model''s list of epic events starts a pass of that role for it, critical reports included; everything else goes under Outside the open epics, uncounted. A report not yet handled is never counted or worded as blocked, in either mode: it is listed apart under Reports not yet handled with its own count. Replaces the rule that a report naming no item is never outside the open epics. Names the build piece (yoyodyne-tg17). Checked against main 7adf819bda71.'
    - action: amended
      by: architect
      at: 2026-12-04T05:37:02.770671Z
      reason: 'yoyodyne-tg17: approves the developer''s proposal amendment-73a9e523. While epic mode is on, a program manager''s entry the Lead Product Manager will not be woken for is a harness fault only where it names a member of an open epic, and is outside the open epics otherwise. An entry naming no work item counts as outside. The list of reports has one group for the program managers, because a report records the role it is addressed to and not the instance (internal/report/report.go at 16ec925459). No other rule changes.'
    - action: amended
      by: architect
      at: 2026-12-04T16:04:07.222657Z
      reason: 'Reviewer report cfb39129 on yoyodyne-tg17: once that build lands, this design must say the December 3 rules are built and name the program managers'' report group ''For a program manager'', as the built code and docs/operations.md do (commit 83b9480e60 on the build''s branch). Held until the build closes so it never claims a build main does not have. No rule changes.'
    - action: amended
      by: architect
      at: 2026-12-04T21:24:30.358818Z
      reason: 'Reviewer report 370cecf7 on dashboard fix 3 (yoyodyne-1tdx): the page design pass moves the operator''s group to the top of the page as the section Waiting on you, open on load, removes the top band, and puts the other groups in their own section, Waiting on a decision. This revision says so in Open and closed, flips the rejected alternative, updates what a reviewer checks, says the reports list sits where the page design places it, and names fix 3 as a build piece. No grouping or counting rule changes.'
    - action: amended
      by: architect
      at: 2026-12-05T06:45:34.667247Z
      reason: 'yoyodyne-o4zx: writes the change the developer proposed (amendment-c50e161a), approved this pass: the Build pieces section names the count of the entries Waiting on a fault in the harness as broken factory problems, built by that item. Each problem shows its entry''s own sentence. The kind that names the operator with no step counts whether or not epic mode is on; the kind whose role is never woken arises only with epic mode on. No grouping or counting rule changes. Checked against main b5a7b5c1853b.'
    - action: amended
      by: architect
      at: 2026-12-06T03:15:24.131206Z
      reason: 'Document upkeep against main bfbcdca89189: the check for whether a role is woken now follows the pacing record (yoyodyne-cibd), and the developer''s proposal amendment-3bf6737b says the same. Only this section changes; no grouping rule changes.'
    - action: amended
      by: architect
      at: 2026-12-06T03:24:53.62598Z
      reason: 'Reviewer report a6103b2e on yoyodyne-cibd: since that fix, whether a role is woken also depends on the harness''s record of pacing epic events in internal/epicwake. A role whose two passes for an event ended without settling it is no longer woken; the event moves to the Lead Product Manager, then onto status where it wakes nobody. Checked against the fix''s change at 98849892df7f. Held until the fix closes.'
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
    - policy: approvals.designs
      revision: 2
      by: harness
      at: 2026-12-04T03:55:03.912307Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5063, for document-5063.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 3
      by: harness
      at: 2026-12-04T05:37:02.770671Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5073, for document-5073.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 4
      by: harness
      at: 2026-12-04T16:04:07.222657Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5085, for document-5085.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 5
      by: harness
      at: 2026-12-04T21:24:30.358818Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5156, for document-5156.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 6
      by: harness
      at: 2026-12-05T06:45:34.667247Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5169, for document-5169.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 7
      by: harness
      at: 2026-12-06T03:15:24.131206Z
      reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 16, for document-16.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 8
      by: harness
      at: 2026-12-06T03:24:53.62598Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5186, for document-5186.1 under the automatic approval policy
---
# The Blocked list in groups

## What this is for

On December 2, 2026, about 18:23 PST, the operator looked at the dashboard's Blocked list, then 89 entries long, and asked that it be grouped by who or what each entry waits on. He asked that work outside every open epic be kept as its own group while epic mode is on, because that work will not start until it is put into an epic. At about 18:29 PST he added that the groups should open and close and be closed by default, that the entries waiting on him about which he can do something should be at the top, and that it should be clear what he can do about each. At that moment 74 of the 89 entries were outside every open epic.

On December 3, 2026, at about 18:31 PST, he looked at `Waiting on the development manager: 22` and asked why entries that could not start anyway were listed under a role at all. 20 of those 22 were reports naming no work item, which while epic mode is on start no pass of that role. At about 18:36 PST, told that they were reports not yet handled, he answered: "They say 'blocked'". This design carries both directions.

This design serves the plain-language goal in [the v1 goals](../product/goals/v1-goals.md): the important findings stand out, and every distinction survives a terminal. It also serves the measure of useful work per hour of the owner's attention, because a list where his own steps sit among entries he cannot act on, or that nobody will act on, costs him time to read. The first version was built by the item for grouping the Blocked list (yoyodyne-vocj) and was the ruling the ruling item (yoyodyne-sg5o) asked for. The December 3 rules are the ruling the item for listing an entry under a role only when that role will be woken for it (yoyodyne-vq6b) asks for, and the build piece for them (yoyodyne-tg17) built them.

It adds to [the observability and dashboard design](observability-and-dashboard.md) and changes none of its rules. That design's read model builds every list a surface shows, and every surface only presents it. The grouping below is worked out there, once, and the dashboard and `yoyo status` show the same groups in the same order from the same answer. Where the groups sit on the main page, and the one control that folds every list, are [the page design pass](dashboard-page-design-pass.md)'s; this design keeps the groups, their order and their counting.

## What the Blocked list holds

The Blocked list is the list the dashboard and `yoyo status` show under Blocked, with its count. It holds work waiting on a decision somebody owes or on other work, and nothing else. A report not yet handled is not blocked work, in epic mode or out of it, and is not in this list: it is in the list of reports not yet handled, described below, with its own count. The one exception is an entry the ownership resolver gives to the operator with a step he can take, which stays in group 1 whatever kind of record it is, because it is a decision he owes.

Everything this design describes is built. The item for grouping the Blocked list (yoyodyne-vocj) landed on main on December 2, 2026, at 21:39 PST, in the read model's code for blocked groups. The rules added on December 3, for whether a role will be woken and for the list of reports, were built by the item for listing an entry under a role only when that role will be woken for it (yoyodyne-tg17), in the same code, the page script and `yoyo status`. Where the groups sit on the page was built by the dashboard's fix for the page order (yoyodyne-1tdx). Where a later reading of the built code finds it differs from a rule below, this design is revised to say so.

## Whether a role will be woken for an entry

While epic mode is on, a role's pass starts only for an event of an open epic. The read model already works out those events, in its code for the events of the named epics. They include each step an open epic owes the Lead Product Manager, the development manager or the architect, and each report not yet handled that names an item of an open epic. They also include each critical report: that starts a pass of the role it is addressed to, or of the Lead Product Manager where the report is hers or a program manager's. A few other events are not Blocked entries. That code decides which events are owed. The grouping calls it and keeps no second copy of the rule.

Which role an owed event wakes now is recorded by the harness's pacing of epic events (`internal/epicwake`). When two passes of the role an event is owed to end without settling it, no more passes of that role start for it. The event moves to the Lead Product Manager, and when two of her passes end without settling it too, it is shown on status as a problem and wakes nobody. The grouping reads that record and keeps no copy of the rule. An event the record does not hold yet is with the role it is owed to. Where the record cannot be read, every event is taken to be with the role it is owed to, and the epics' problems already say the record could not be read.

An entry is woken for a role when the list of events holds an event about the entry's work item, or about the entry's report, and that event is with that role now. An event put on status wakes no role. So an entry for work inside an open epic, whose named role's passes for it have run out, goes to group 7 with its sentence, as any entry its role will not be woken for does. It stays there while the Lead Product Manager holds the event, because the owner the ownership resolver names is still the role whose passes ran out. Her pass for the event starts as the list of events says. With epic mode off, every role's pass runs on its schedule, and every entry counts as woken for the role its owner names.

The pacing check was built by the fix that keeps a member whose role's passes have run out out of that role's group (yoyodyne-cibd). A reviewer can check that an entry whose event has moved up, or been put on status, is not under the role it was first owed to.

## The groups, in order

The read model puts every entry in exactly one group, tested in this order, and shows the groups in this order:

1. **Waiting on you.** Entries whose owner, as [the ownership resolver](ownership-and-the-operator.md) returns it, is the operator for a reason on his closed list, and which offer him a step he can take now. Entries outside the open epics stay here too, because his answer may be what puts them inside.
2. **Waiting on the Lead Product Manager.**
3. **Waiting on the architect.**
4. **Waiting on the development manager.**
5. **Waiting on** each program manager instance, one group per instance, named in full.
6. **Waiting on other work.** Entries held by another item that is not finished, each naming that item.
7. **Waiting on a fault in the harness.** Entries whose owner is the harness; every entry that names the operator but offers him no step; and, while epic mode is on, every entry for work inside an open epic that its owner names a role for but that the role will not be woken for.
8. **Outside the open epics.** Only while epic mode is on: every other entry for work outside every open epic. An entry that names no work item is outside every open epic.

Groups 2 to 5 take an entry only when the owner the ownership resolver returns is that role and the role will be woken for it, as the section above says. While epic mode is on, an entry for work inside an open epic whose role will not be woken for it is a disagreement between the owner the resolver names and the events that start passes: nobody will move it, so it is a fault and goes to group 7 with the sentence `This waits on the <role>, but nothing will start the <role>'s pass for it; the harness has to be fixed`, and is a factory problem of kind broken. An entry outside every open epic whose role will not be woken is not a fault: it is waiting by design, and goes to group 8.

A program manager is woken for nothing while epic mode is on, because its events go to the Lead Product Manager. An entry whose owner is a program manager goes to group 2 where the Lead Product Manager is woken for it. Otherwise it goes to group 7 where it names a member of an open epic, and to group 8 where it does not.

Groups 6 and 7 take an entry by the owner the ownership resolver returns for it; an entry whose owner is the harness is in group 7 whether or not its work is inside an open epic, so a fault in the harness is never hidden under group 8. A group with no entries is not shown, except group 1, which always shows, reading `Nothing waits on you` when it is empty. Within a group, the entry that has waited longest comes first.

The Blocked count, the summary's What is blocked, and the Blocked line of `yoyo status` count the entries of groups 1 to 7 and nothing else.

## Open and closed

On the main page, group 1 is not folded with the others. The page design pass shows it as the page's first section, Waiting on you, open when the page loads, each entry with its step, and reading `Nothing waits on you` in one line when it is empty. Its heading carries its count, and the page header carries one link reading `Waiting on you: N` that moves to it. There is no band of figures at the top of the page.

Groups 2 to 8 are shown, in the order above, in the page's own section Waiting on a decision. Each can be opened and closed, and each is closed when the page loads. A closed group still shows its name and its count, for example `Waiting on the architect: 10`. The control that opens and closes a group is the one control the page design pass gives every list, and a group the operator opens stays as he left it until the page is reloaded; the page keeps no other state.

The operator asked on December 2 for every group to be closed on load, group 1 included. On December 3 he called the page a mess, and the page design pass that followed moved group 1 out of the folded list to the top of the page, because it is the one thing on the page only he can move. A closed group there would put that behind a click. Every other group still opens closed, as he asked.

## What the operator can do, on each entry

Every entry in group 1 says what the operator can do, in one of two forms:

- **A command.** The command to type, whole, set in backticks so it can be copied, and one sentence saying what it does.
- **A question.** Every answer the harness accepts, each with the command or control that gives it and one sentence saying what it causes. A yes or no question shows both answers.

Where the dashboard already offers approve, decline or ask about it first for the entry, those controls appear on it as well.

An entry leaves group 1 on the first look after the harness has recorded his answer, and goes wherever its new owner puts it, or leaves the list.

An entry that names the operator but offers no step, or offers fewer answers than its question takes, is not his to move. It is a fault in the harness, goes to group 7 with the sentence `This names you, but offers no step you can take; the harness has to be fixed`, and is a factory problem of kind broken. The entry about whether the fix for the meter readers (yoyodyne-95n3) belongs in the upkeep epic, which offered only the command for yes, is the case this rule is for.

## Outside the open epics

While epic mode is on, group 8 holds every entry for work outside every open epic that no earlier group takes. Whether an item is inside comes from the same function that decides whether work may start while epic mode is on, called by the read model, never a second copy of that rule. An open epic and its members are inside.

The group is shown last, closed, under the heading `Outside the open epics: N` and the sentence `Nothing here starts until it is added to an open epic, or epic mode is turned off.` Its entries are not counted as blocked: not in the dashboard's Blocked count, not in the summary's What is blocked, and not in `yoyo status`. Its own count is shown beside its name and nowhere else.

With epic mode off, group 8 does not exist. Its entries go to the groups 2 to 7 their owners name, and are counted as any other entry is.

## Reports not yet handled

A report not yet handled is listed under its own heading, `Reports not yet handled: N`, in its own section of the page where the page design pass places it, never inside the Blocked list, and closed when the page loads. It is never worded as blocked. N is its own count and is added to no other count.

Its groups, in this order, each closed on load and showing its name and count while closed:

1. **For the Lead Product Manager**, which also holds every report addressed to no role.
2. **For the architect.**
3. **For the development manager.**
4. **For a program manager**, one group for every instance together.
5. **Outside the open epics.** Only while epic mode is on.

A report records the role it is addressed to and not which program manager instance, so the program managers' reports are one group, named `For a program manager` as the built page and `yoyo status` name it. Where a report's message names an instance, the entry shows that message as it shows any other.

With epic mode off, a report goes to the group of the role it is addressed to. While epic mode is on, a report goes to that group only when that role, or the Lead Product Manager for a program manager's report, will be woken for it, as the section on being woken says: in practice, a report naming an item of an open epic, or a critical report. Every other report goes to group 5, under the sentence `These start no pass while epic mode is on: each names no work in an open epic and is not critical. They are read when epic mode is turned off, or when what they name joins an open epic.` Group 5's entries are not counted in N; its count is shown beside its name and nowhere else.

Within a group, critical reports come first, each marked `critical` in words, then the rest, oldest first. Each entry shows its severity, when it was filed, and its message's first line, and opens to the whole message.

The operator's assistant suggested keeping critical reports under the role because they still start a pass. That is ruled as asked: a critical report is under the role whose pass it starts, and is counted in N, whether or not it names work in an open epic.

## Epics and the harness's own faults

- **An open epic is never an entry of its own.** It carries no work of its own; its members are its work and appear as entries. An epic listed today as a role's work in conversation leaves the list.
- **A report about the harness itself** follows the rules for reports above, like any other. While epic mode is on and it is not critical, it is under Outside the open epics in the list of reports. Factory health is still shown whatever epic mode says: the problems the harness finds are on the dashboard's list of factory problems, which this design does not change, and a critical report starts a pass and is counted.

The first version of this design said a report naming no work item, or about the harness, is never put outside the open epics. That rule is replaced: it left 20 reports under the development manager that no pass of hers would read, which is the misleading list the operator found.

## What `yoyo status` prints

A terminal cannot fold a list, so `yoyo status` prints one line for each group of the Blocked list, in the same order, with its name and count, and the line for group 8 carries its sentence. Under group 1 it prints every entry with its step, as the page does. After the Blocked lines it prints `Reports not yet handled: N`, then one line for each of its groups with its name and count, the line for its group 5 carrying its sentence. It prints the entries of other groups of either list only when asked with `yoyo status --blocked`, which prints every entry of every group of both lists. `yoyo status --json` carries the Blocked groups and the report groups as two separate lists, each group with its name, its count, whether that count is in its list's count, and its entries.

## Alternatives rejected

- **Group 1 closed when the page loads, as first asked.** The page design pass made it the page's first section, and with the band at the top gone, nothing else on the page shows its entries; closed, the steps only he can take would sit behind a click. Its count is also in the header link.
- **Leaving work outside the epics in the count.** It is not held by anybody; it is waiting by design, and counting it buried the 15 entries that were blocked.
- **Each surface grouping for itself.** The page and `yoyo status` could then disagree about the same records.
- **A second copy of the rule for inside or outside an epic, or for whether a role will be woken.** Either would drift from the rule that decides what starts. The grouping calls the code that decides whether work may start and the code that lists the epic events.
- **Putting an entry that names the operator but offers no step in his group.** It asks him for something he cannot give, which is the fault the operator found.
- **Keeping reports in the Blocked list, under Outside the open epics where they wake nobody.** The operator's second direction rules it out: a report is not blocked work in either mode, and counting it as blocked is what he objected to.
- **Counting critical reports as blocked.** They start a pass and are urgent, but they are still reports; they are first within their group of the list of reports, marked critical, and counted there.
- **Hiding reports that wake nobody.** They are still owed a reading when epic mode ends, and a hidden record is one the operator cannot check; they are listed, uncounted, with the sentence saying why.
- **Putting an entry inside an open epic whose role will not be woken under that role anyway.** It would say a role owes work that nothing will start, which is the misleading list again; it is a harness fault and is shown as one.
- **Every program manager entry the Lead Product Manager will not be woken for counted as a harness fault.** The second revision of this design said so. An entry naming nothing in an open epic starts no pass by design, as any other work outside the epics does, so counting it as a fault overstated the faults and the Blocked count; the developer building the December 3 rules proposed the change, and it is approved.
- **One group of reports for each program manager instance.** A report records only the role it is addressed to, so the grouping could not be built from the record. Adding the instance to reports is a change to the report record that nothing here needs; it can be admitted on its own if one group proves too coarse.
- **Renaming the built group to `For the program managers`.** An earlier revision of this design used that name. The build chose `For a program manager`, which says the same thing in plain words, and changing the page, `yoyo status` and the operations guide back would be churn for no reader; the design follows the build.

## What a reviewer can check

- On the main page, group 1 of the Blocked list is the first section, Waiting on you, open on load, and shows even when empty; the header links to it with its count.
- Every other group of both lists is closed on page load and shows its name and count while closed; groups 2 to 8 of the Blocked list are in the section Waiting on a decision, in order.
- Every entry in group 1 shows a command or every accepted answer with what each causes, and none offers fewer answers than its question takes.
- An entry leaves group 1 once his answer is recorded.
- No report not yet handled is in the Blocked list or its count, except one the ownership resolver gives to the operator with a step; the page and `yoyo status` never call a report blocked.
- With epic mode on, an entry is under a role in either list only when the read model's list of epic events holds an event for that role about it; a critical report is under the role whose pass it starts; work outside every open epic, and every entry naming no work item, is in group 8 of the Blocked list unless groups 1, 6 or 7 take it by its owner; a report that starts no pass is in group 5 of the list of reports; neither of those two groups is in any count.
- With epic mode on, an entry for work inside an open epic whose named role will not be woken for it is in group 7 with its sentence; a program manager's entry the Lead Product Manager will not be woken for is in group 7 only where it names a member of an open epic, and in group 8 otherwise.
- The list of reports has one group for the program managers, named `For a program manager`.
- With epic mode off, group 8 and the reports' group 5 are absent, and every entry is under the role its owner names and counted.
- An open epic is never an entry.
- The grouping calls the code listing epic events and the code deciding whether work may start, and holds no copy of either rule.
- The page, `yoyo status` and `yoyo status --json` show the same groups, order and counts for the same answer.
- The wording passes the project's word check.

## Build pieces

- Built: the grouping of the Blocked list, by the item for grouping the Blocked list (yoyodyne-vocj).
- Built: the December 3 rules, by the item for listing an entry under a role only when that role will be woken for it and listing reports apart (yoyodyne-tg17). It changed the read model's blocked groups to call the list of epic events, moved reports into their own list with its groups and count, added the fault sentence to group 7, sent a program manager's entry outside the open epics to group 8, and changed the page, `yoyo status`, `yoyo status --blocked`, `yoyo status --json` and the operations guide to match.
- Built: where the groups sit on the page, by the dashboard's fix for the page order and one home for each figure (yoyodyne-1tdx): group 1 as the first section, open on load; the other groups in their own section, Waiting on a decision; the top band removed.
- Built: the count of the entries Waiting on a fault in the harness as broken factory problems, by the item for counting those entries (yoyodyne-o4zx). Each entry of the two kinds this design sends there by rule, an entry whose role will not be woken for it and an entry that names the operator but offers him no step, is one factory problem of kind broken on the dashboard's list of what is broken and in `yoyo status`. The problem shows the same sentence its Blocked entry shows, never a name the code uses for the kind. It leaves that list on the first look after its entry leaves the group. An entry that names the operator with no step counts whether or not epic mode is on; an entry whose role will not be woken arises only while epic mode is on, and work outside the open epics is never counted as one. One problem for each entry, not one for each cause: each entry is a separate item somebody has to check, and the sentences already name the role, so twenty entries for one role read as one cause at a glance.

No build piece is outstanding.
