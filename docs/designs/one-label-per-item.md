---
id: one-label-per-item
kind: design
title: At least one label per work item, from a configured list
supports:
    - v1-goals
covers:
    - internal/chat/tracker.go
    - internal/chat/lane.go
    - internal/chat/raised.go
    - internal/domain/label.go
    - internal/config/config.go
    - internal/config/lane.go
checked_at: 981b735c0b8d1580b935e9f09a24159b985985ba
built: partly built
parent: tracker
status: active
revision: 5
changed:
    action: amended
    by: architect
    at: 2026-12-19T04:36:21.264907Z
    reason: 'Label list, piece 1 (yoyodyne-ifd.433.44.1): sends again the answer written on November 24 as document-3907.1, which was kept for want of a place and never sent. The section said two things about an older project whose program manager lane is not on the starter list: that validation refuses it, and that it keeps working. Now a project with no list uses the starter list plus the lane and slot preference names it already has, so it is never refused. A written list missing a lane is refused by validation, but services start, warn once and treat the lane as listed. A lane named after a state label is never treated as listed. Text copied word for word from the item''s notes, checked against main 981b735c. No other section changes.'
approved:
    policy: approvals.designs
    revision: 5
    by: harness
    at: 2026-12-19T04:36:21.264907Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6385, for document-6385.1 under the automatic approval policy
---
# At least one label per work item, from a configured list

Part of: overview > tracker

It serves the goal "Run development nearly autonomously": labels already decide which developer slot prefers which work, and 72 of 267 open items carried none when this was first designed, so the scheduler was choosing with missing information and somebody had to sort work by hand. It must not break three other goals: configuration stays configurable without weakening safety, a newcomer gets a working first run from the readme alone, and what a person reads is in ordinary words.

The build work is the item that builds this rule (yoyodyne-ifd.433.44). Where that item's conditions say "exactly one", this design governs and the rule is "at least one".

## What is built

Part of this design is built: the state label for an item the operator raised. The rule it exists for, at least one label from a configured list, is not. This account was checked against the code at main 9919a4d2b9.

Built:

- `raised-by-operator` is held in code beside `needs-design`, in `internal/domain/label.go`.
- The harness's tracker write refuses `raised-by-operator` from every filing and from every change to an item's labels, in `internal/chat/tracker.go`. Only the action that records an item the operator raised sets it, in `internal/chat/raised.go`.
- Configuration validation refuses a program manager lane named `raised-by-operator`, in `internal/config/lane.go`.

Not built:

- there is no configured list of labels, and the harness's tracker write refuses no filing for its labels beyond their form;
- a child item takes its parent's labels only because a role's instructions advise it, not because the harness copies them;
- a program manager's lane, or a developer slot's preference, may be named `needs-design` and still passes configuration validation.

The item that builds this rule (yoyodyne-ifd.433.44) is open. Until it lands, every section below except the `raised-by-operator` rules describes what is to be built.

## The decision: at least one listed label, and labels combine

The operator's rule, as corrected on October 18: every work item carries at least one label from the project's configured list. Any number of listed labels may be on one item; his example is `factory-flow` beside `bug` or `performance`. `bug` is a valid label. The label for unsorted work is used only when no other label fits.

An item's labels are of two kinds:

| Kind | How many | Who sets it | Where the names come from |
| --- | --- | --- | --- |
| Listed | at least one | the role filing the item; the harness also adds a program manager's lane label | the project's configured list |
| State | any | only what the state's own design names | held in code: `needs-design` and `raised-by-operator` |

A program manager's lane label, such as `factory-flow`, is an ordinary listed label. The harness adds it to every item that program manager files, as it does today, and it counts toward "at least one". The program manager's authority check against its lane label is unchanged.

State labels are a closed list in code, beside the role contracts, so configuration can never add one and a listed label can never take a state's name. A state label does not count toward "at least one". There are two:

- `needs-design` holds an item from developers until its design is readable, as the design for holding work that needs a design says.
- `raised-by-operator` marks an item the operator raised on purpose. The design for reviewing goals that are not yet met adds it, and only the one harness action that records such an item from his own words sets it (yoyodyne-ifd.433.65). No role sets it by filing, and the tracker write refuses it from every filing. This revision adds it to the closed list so the two designs agree; before it, this design's list held only `needs-design`.

The reliability operating rule holds unchanged: work that blocks reliable execution carries `reliability`, whatever else it carries.

### Alternatives rejected

- **Exactly one label from the list.** This was the first version of this design. The operator withdrew it on October 18, because one item often belongs to more than one part of the product.
- **Prefixing lane labels, as `lane:factory-flow`.** The prefix existed only so a lane label would not count as a second area. With labels combining it separates nothing, and it would rename labels on every existing item for no gain.
- **Counting only the labels the filer chose, not the lane label the harness adds.** The lane label says something true about the item, and the operator's own example treats `factory-flow` as an ordinary label. Making a program manager repeat it would be a special case with no purpose.
- **A separate area field beside the labels.** Slots already prefer by label. A second field would be a second way to say what a label says.
- **Making the mark for an item the operator raised a listed label.** A listed label is chosen by whoever files, and the Lead Product Manager may rename or remove it. This mark records who asked for the work, which no filer may claim and no list change may erase, so it is held in code like `needs-design`.

## 1. Where the list lives

The list lives in `.yoyodyne/config.yaml` under `labels.area`. Each entry has a name and a meaning on a single line, and exactly one entry is marked `unsorted: true`:

```yaml
labels:
  area:
    - name: reliability
      meaning: the factory keeps running correctly
    - name: bug
      meaning: something that already exists does not work as it should
    - name: unsorted
      meaning: not yet sorted; say why when filing
      unsorted: true
```

Configuration validation refuses a written list that breaks any of these:

- a list with no entries, more than twelve, or a repeated name;
- a name that is not lowercase letters, digits and hyphens;
- a name that equals a state label held in code;
- a list with no entry, or more than one entry, marked `unsorted`;
- a configured program manager whose lane name is not on the list, so the label the harness adds is always a listed one.

The first four are faults in the list itself. No older file has a list, so none can meet them, and they are refused wherever the configuration is read, as any other malformed value is. The fifth, and a slot preference that is not on the list, depend on settings elsewhere in the file, so they follow the two rules below.

### A project with no list

A project with no `labels.area` uses a list the harness supplies: the list `yoyo init` writes (section 7), plus every name the project's own configuration already uses for a program manager's lane or a slot preference that the starter list lacks. A name added this way has the meaning "used by this project's configuration; no meaning written yet". So an older project is never refused, at validation or when a service starts, because of a lane or a preference it already had.

The limit of twelve entries, and the rule on how a name is spelled, do not apply to the names added this way; they apply once a list is written. A name that equals a state label is never added. A lane or slot preference with such a name is handled by the next two parts, as if a list had been written without it, except that a lane is not treated as listed.

The rule that validation refuses an unlisted lane therefore applies only to a project that has written a list, or to a lane named after a state label.

### A lane not on a written list

- `yoyo config validate` and `yoyo doctor` refuse a configured lane that is not on a written list, and name the list. The role's typed configuration write does the same once it is built.
- When the scheduler or any service loads such a configuration, it starts. It writes one warning in plain words naming the program manager and the lane, and treats the lane as a listed label until the file is corrected, so that program manager's filings are accepted.
- Where the lane is named after a state label, validation and `yoyo doctor` refuse it whether or not a list is written. A service still starts and warns once, but does not treat the name as listed. That program manager's filings are refused, saying that its lane has to be renamed, because the harness may not add a state label on its behalf.

### A slot preference naming a label not on the list

This is refused when the configuration is changed, never when a service starts:

- `yoyo config validate` and `yoyo doctor` refuse a slot preference naming a label that is not on the list, and name the list. The role's typed configuration write does the same once it is built.
- When the scheduler or any service loads a configuration whose slot preference names such a label, it starts. It writes one warning in plain words naming the slot and the label, drops that one preference, and keeps every other.

One stale entry must never stop every run until a person edits a file.

### Alternatives rejected for an older project

- **Refusing an older project's lane until it writes a list.** A project that worked before an upgrade would stop validating because of a setting it never had.
- **Using the starter list alone and dropping the unlisted lane.** The program manager's filings would lose the label its authority is checked against.
- **Stopping the service on an unlisted lane.** Every run would wait on one entry that somebody has to edit.

## 2. Enforcement at the one filing path

Every role files work through the harness's own tracker write; no role runs the tracker's command. That write works in this order:

1. It takes the labels the filing names, and the parent's labels where section 3 applies.
2. Where a program manager files, it adds that program manager's lane label.
3. It refuses the item unless at least one of the resulting labels is on the list. The refusal lists every label with its meaning, so the role can file again at once.
4. It refuses the item if the unsorted label is there beside any other listed label, and says that unsorted is only for an item no other label fits.
5. It refuses a state label from a role whose design does not allow it, `raised-by-operator` from every filing, and a label that is neither listed nor a state label, naming the list.

Changing an item's labels through the same write:

- refuses removing the last listed label from an item, naming the list;
- removes the unsorted label in the same act when a listed label is added to an unsorted item, so an item is never both sorted and unsorted.

Adding a listed label never removes another.

## 3. Items split off a parent

An item filed with a parent takes all of the parent's listed labels when the filing names none. A filing that names at least one listed label keeps exactly what it names. A program manager's lane label is still added by the harness from whoever files. State labels are never copied from a parent.

## 4. The label for unsorted work

- Filing with the label marked `unsorted` needs a note saying why no other label fits. Without that note the filing is refused, and the refusal names the list.
- The Lead Product Manager gives each unsorted item a real label within 3 days of its filing, in her ordinary passes.
- An open item still unsorted after 3 days shows in the dashboard's list of what is broken, stalled, blocked or degraded, with its age and the Lead Product Manager as its owner, until it is labelled.

## 5. Interactive sessions

A person may still run the tracker's own command at their terminal. The notes guard the harness installs for interactive sessions warns, in plain words, when `bd create` makes an item with no label from the list, and names the list. It never refuses: the person's own tracker use is theirs.

An item filed that way with no listed label is counted on the dashboard, as in section 6, so it is found either way.

## 6. Labelling existing items

**Existing labels stay.** No label is renamed or removed. `bug`, `factory-flow` and `technical-health` stay as they are on every item.

**Open items are the Lead Product Manager's to label**, in her passes. She gives each open item with no listed label at least one. The open items with no listed label are counted on the dashboard until none remain.

**Closed items** are labelled once, in one batch, by a run on the cheapest configured model, so the history charts fill in. It adds labels only to closed items with no listed label, and each label it writes is marked on the item as written after closing. Getting one wrong costs only a chart, so it is not reviewed item by item. The development manager admits and schedules that run.

## 7. New projects and changing the list

`yoyo init` writes a small general list:

| Label | Meaning |
| --- | --- |
| `product` | new capabilities |
| `bug` | something that already exists does not work as it should |
| `reliability` | the product keeps working correctly |
| `performance` | speed and cost |
| `usability` | what a person sees and does |
| `technical-health` | code quality and how accurate the documents are |
| `unsorted` | not yet sorted; say why when filing |

The newcomer goal holds, because this list works unchanged and the readme need say nothing about it.

**The list is the Lead Product Manager's to decide.** In her first pass on a project, she fits the list to the brief. Choosing names for labels changes what work is called, not what the goals admit, so no operator approval is asked for; the change is reported to the operator afterwards.

How her choice reaches the configuration file depends on what is built:

- **Once the typed configuration write is built**, she applies it through that write, under [section 6 of the configuration design](portable-agent-configuration.md#6-values-the-harness-recommends-applied-by-a-role). That write adds `labels.area` to its keys and names her as the one who decides it, and the change lands through the reviewed run that changes only the configuration file.
- **Until then**, she admits a work item whose grant names `.yoyodyne/config.yaml` and nothing else, stating the list she chose. A developer run writes it, and it is reviewed and lands like any change. The dedicated developer slots decision applies slot settings the same way for the same reason.

She revises the list later when unsorted items are more than a fifth of what was filed over two weeks, or when a label has had no item filed with it in 30 days. A change that removes a label is refused while any open item, slot preference or configured lane carries it, naming the count, so items are relabelled before their label goes. The typed write enforces this once it is built; until then the reviewer of the configuration change checks it.

The operator's own starting list for this repository is the one in the design item for labels (yoyodyne-ifd.433.43): the init list above plus `factory-flow`, `team-development`, and `security` where wanted. The Lead Product Manager applies it the same way.

## 8. How role instructions show the list

The harness renders the configured list, each label with its meaning, into the briefing of every role that files work, at the place filing is described. It also states the rule in two sentences: at least one listed label, labels combine, and unsorted only when nothing else fits, with a note saying why. The list is never copied into a persona or a role contract, so a change to it reaches every role at its next turn with nothing else edited. The developer slots' preferences are shown beside it, so a role can see which labels a seat prefers.

## Not an invariant

This is a rule for one filing path that the harness enforces in code, and no change whose own work is correct could break it from outside that path. So it is recorded as a design and not as an invariant.

## What a reviewer checks

1. Filing with no listed label, or only labels not on the list, is refused, and the refusal lists every label with its meaning.
2. Filing with two or more listed labels, such as `factory-flow` and `bug`, is accepted with every label kept.
3. A program manager filing with `reliability` gets its lane label added and passes its authority check. A program manager filing with no label of its own is accepted, because its lane label is listed.
4. A child item filed with no listed label takes all its parent's listed labels and none of its state labels. One naming a label keeps exactly what it names.
5. Filing as unsorted without a reason is refused. Filing unsorted beside another listed label is refused, including a program manager's filing. Adding a listed label to an unsorted item removes the unsorted label. An unsorted item 3 days old shows in the dashboard's list of problems with the Lead Product Manager as owner.
6. Removing the last listed label from an item is refused. Adding a listed label removes no other.
7. `yoyo config validate` accepts a slot preference naming `bug` when `bug` is listed, and refuses one naming a label not on the list. A scheduler started on a file holding such a preference starts, warns once naming the slot and label, and still applies every other preference.
8. A list with no unsorted entry, two of them, or the name `needs-design` or `raised-by-operator` is refused by validation, and so is a configured lane whose name is not on the list.
9. Filing with `raised-by-operator` is refused from every role; only the harness action that records an item the operator raised sets it.
10. Once the typed configuration write is built, it accepts `labels.area` only from the Lead Product Manager and refuses removing a label that an open item, slot preference or configured lane carries, naming the count.
11. No existing label is renamed or removed by the change.
12. A role's briefing shows the list from the configuration that applies at that turn. Changing the list changes the next briefing with no persona edited.
13. `bd create` with no listed label in an interactive session warns and creates the item.
