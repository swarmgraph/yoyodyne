---
id: reading-the-workflow-page
kind: guide
title: 'Reading the Workflow page: the roles, their models, and who hands work to whom'
covers:
    - internal/cli/workflow.go
    - internal/workflow/drawing
    - internal/workflow/handoffs/handoffs.go
    - internal/readmodel/workflowpicture*.go
    - internal/config/drawable.go
    - internal/config/drawablekeys.go
    - internal/dashboard/assets/workflow.js
    - internal/dashboard/assets/workflow.html
checked_at: 5f056351f225388efad12f8312b4e0a53c72fb01
built: built
parent: dashboard
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2027-01-01T20:00:07.94729Z
    reason: The change that shows every model an agent may use on the Workflow page (yoyodyne-7i1g6.2) adds two code files beside internal/readmodel/workflowpicture.go, and the guide named only that one file, so a later edit to either new file would not have prompted a check of the guide. The entry becomes a pattern that matches the one file now and takes in the new ones when they land. The text is unchanged.
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2027-01-01T20:00:07.94729Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 547, for document-547.1 under the automatic approval policy
---
# Reading the Workflow page: the roles, their models, and who hands work to whom

Part of: overview > dashboard

This guide is for anyone who wants to see which roles a project has, which models each runs on and when, what each may do, and where work goes from each. It also covers the steps one run goes through, with who does each. It covers the dashboard's Workflow page and the command `yoyo workflow draw`, which draw the same pictures. Starting the dashboard and its token are in [running the dashboard](running-the-dashboard.md).

## Where the picture comes from

Both read the project's configuration file as it is at that moment, and a list of handoffs that is part of `yoyo` itself. Nothing in the picture is drawn by hand. An agent you add, a model you change or a merge queue you turn off shows the next time the picture is drawn, and an arrow is there only where this configuration makes the handoff possible.

A running scheduler may still be working from the configuration it loaded earlier. The picture does not know which one that is, and says so at the top.

The page reads the file when you open it or reload it. It does not redraw while it is open. Neither the page nor the command changes anything or starts an AI session. Neither shows an account, a token, a channel, or the name of a person.

## What is drawn

- **A box for the operator**, who is you.
- **A box for each configured agent**, with its name and every model it may run on, as [below](#the-models-in-a-box). A program manager's box also says its lane and when it is set to run, and an agent that a recurring task wakes says which task and how often.
- **A box for how a change lands**, always there. It mentions a merge queue only where the configuration lands changes through one.
- **A box for the reader of outside messages**, only where the configuration has a query for them.
- **An arrow** from whoever hands work over to whoever takes it, with words for what is handed over. Several handoffs between the same two boxes share one arrow. Its label may give the first ones and a count, and the outline gives them all.

### The models in a box

Each line gives a model, the provider that serves it, and the work it is used for. An agent with one model has one line, "for all its work". Where a setting gives it another for some of its work, that model has a line of its own, and the first line says "for all work not named below".

| The line says it is used | It is set by |
| --- | --- |
| when its own model has no capacity | `agents.<name>.failover`, where that is on. A developer's is used in conversations only, because its runs fall back only in a slot with a pair of models. A reviewer's is not used when a run reviews a change no developer made, such as a document: that review waits for its model |
| on its own passes | `agents.<name>.triggers.model`, for a program manager |
| on the recurring task *name* | `recurring_tasks.<name>.model` |
| in developer slot 2, and when the slot's first model has no capacity | `routing` of that entry of `execution.developer_slots` |
| on work labeled *label* | `execution.developer_models` |
| on the first attempt of every second run that may start on a cheaper model, and on the other such runs | `execution.developer_cheaper_first` |
| on a first attempt at a small conflict | `execution.conflict_resolution_model` |
| in the smaller sessions it hands coding to | `subagents` of the agent or of a slot, where on. A provider that does not offer such sessions, such as Codex, has no line, because it serves its runs without them |
| on reviews of documents | `execution.reviewer_models.documents`. Where the reviewer has a fallback and changes land through the merge queue, the line says "before they join the merge queue", because the queue's own review is then made on the reviewer's model or its fallback |
| on a second review, which decides nothing | `execution.reviewer_models.compare_documents`, and `shadow_merge_queue` where changes land through the queue. A reviewer whose fallback is on another provider may have two lines for the queue, because the second review is made on the provider of the one that counts |

A setting that is off, or that nothing would follow, has no line. A setting that names a kind of model, such as `cheaper`, is shown as the model that kind means for that provider. A line that leaves some developer slots out says which, because a slot with its own pair of models uses that pair whatever the work is.

The lines say what is set. They do not say what a run that has started uses, or that a trial of a cheaper model was stopped by a defect; the run's own record does.

## The page

Open it from **Workflow** in the header of the main page, or at `/workflow`. It uses the main page's token.

In a window at least 640 pixels wide the boxes stand in rows with the arrows between them, and the picture scrolls sideways in its own box where it is wider than the page. In a narrower window the boxes stand in one column, and the arrows that leave a box are the lines under it, each saying who takes the work.

### Choosing a path

**Show** chooses which arrows are drawn. Every box stays, and a line under the control says how many arrows are left out. The choices are:

- **Delivery**, which the page opens on: from what you want to a landed change.
- **Design**: work that waits for a design, and what comes back from it.
- **Repair**: a change sent back to be fixed.
- **Stopped work**: what happens to work that stopped.
- **Documents**: a document written, judged and sent back.
- **What reaches the operator**: everything that ends with you.
- **All handoffs**: every arrow.

A path with nothing on it in your configuration is not offered. The browser remembers the path you chose when you reload the page or come back to it.

### Drawing only some roles' arrows

Where a path still has too many arrows, **Arrows to and from** beside it has a checkbox for every box in the picture, each program manager by its own name. With none checked, as the page first opens, every arrow of the path is drawn. Check one or more, and the page draws only the arrows of the path that leave or reach a checked one. It does not follow the work any further than that.

- Every box stays where it was, and so does each arrow still drawn. A checked box has a tick in its corner. The list under the picture is filtered the same way, and the outline at the foot is always whole.
- The line under the checkboxes says how many arrows are drawn, and how many more the checked roles have on other paths. **Show all handoffs for the same roles** draws those too. Where nothing on the path leaves or reaches a checked role, the line says so.
- **Clear** unchecks every role.

The path and the checked roles are chosen apart: changing one keeps the other, and the browser remembers both. If a role you checked is no longer in the configuration, the page says so and unchecks it.

### Opening a box

Press a box, or reach it with Tab and press Enter, to open what it says. The panel stands beside the picture, or under the box in the one column. It has:

- what the role is responsible for
- how it is set up, such as when it runs and who may ask it a question
- every model it uses, and when
- what it may do, one plain sentence for each permission it holds. A permission this project gives nothing to reach, such as asking research sources where none are set, is left out. So is one the harness refuses this agent: only the program manager for the `factory-flow` lane may read runs
- everything it hands on and takes, on every path, whichever path is drawn and whichever roles are checked
- the settings all of that came from, by their keys

A part with nothing to say is left out. The boxes that are not agents, such as your own, have no permissions.

Choosing another box replaces what is open. Escape, **Close**, or choosing the same box again closes the panel and returns you to the box. Nothing in the panel changes anything.

### Following a path one arrow at a time

Press an arrow or its words in the picture, or the same arrow in the list under it. The bar above the picture says in words who hands what to whom. The chosen arrow has a thicker line, and its words are boxed and underlined.

- **Next** goes on from the box the arrow reached. Where several arrows leave that box, the bar lists them and you choose one. With nothing chosen, Next starts at the first box that hands anything on.
- **Back** goes back one arrow.
- **Reset** clears the choice, and so does Escape where no box is open.

The bar says when an arrow comes back to a box you have already been to, and when no further arrow on this path leaves a box. Choosing an arrow that does not leave the box you reached starts again from that arrow. Choosing another path clears the arrow.

While roles are checked, Next offers only arrows that are drawn, and the bar says how many others leave the box and are left out. If you change which roles are checked and the chosen arrow is no longer drawn, following ends and the bar says so. Back goes no further than the last arrow that is no longer drawn. Reset leaves the roles checked.

By keyboard, Tab goes through each box and then the arrows that leave it, and Enter or Space opens a box or chooses an arrow.

### Everything in words

Under the list is the whole outline, every box and every arrow whichever path is shown. It is exactly what `yoyo workflow draw` prints.

## The steps of a run

Below the roles, under a heading you can link to as `/workflow#steps`, the page draws the steps one run goes through, the ways it can end, and where each outcome of a step leads. `yoyo workflow draw run` prints the same in words.

Each step says what it does and who does it: the harness, or the agent this project configures for it, with the models it may run on and when. A step that no configured agent can do says so. The step that runs the checks gives the names of the checks on GitHub that a run waits for, where `execution.ci_checks` is on. A run waits for them even where the project opens no pull request for an approved change, and the step then says that a draft pull request is opened only for these checks. The checks in `checks` have no names apart from their commands, so they are counted, and no command is shown. The step that lands or publishes a change says how a change lands in the words of the box above.

- **Runs follow the steps built into `yoyo`**, and the harness compares each run with the steps drawn. Where the project keeps its own copy under `.yoyodyne/workflows/`, the copy is drawn, and each difference from the built steps is listed. Where `execution.declarative_delivery` is off, no run is compared, and the page says so.
- **The steps drawn are the ones this project's runs are given.** Where a person merges, they end with a change ready for that person. Where the project opens no pull requests, the publishing step says that the change stays on its branch.
- **Where the merge queue lands changes, a run ends when its change joins the queue.** The landing step says so and shows no outcomes, and the steps and ends that a run there does not reach are named above the picture.
- **A stopped run** ends as `blocked` or `abandoned`. The lines under the ends say how the harness settles who hears of it, and that a run can also end in ways the steps do not name.

These steps are read and not followed: nothing in them is pressed. By keyboard, Tab goes through each step and then where each of its outcomes leads.

## The command

```sh
yoyo workflow draw                                     # the outline, in words
yoyo workflow draw --path "Stopped work"               # only the arrows of one path
yoyo workflow draw --format svg > workflow.svg         # the picture, to open in a browser
yoyo workflow draw --format svg --narrow > column.svg  # the picture in one column
yoyo workflow draw run                                 # the steps of a run, in words
yoyo workflow draw run --format svg > run.svg          # the steps as a picture
```

`--path` takes the names above in any case, and a name this configuration has nothing on is refused with the names it does have. Without it every arrow is drawn, where the page opens on Delivery. `--path` does not go with `run`. `--config` names another configuration file.

## When something cannot be read

Where anything in one agent's entry is wrong, such as a number written as a word, an interval that is not one, a persona with only a version, or a misspelled key, its box says that something set for it could not be read, and the rest of the picture is drawn. The same goes for the settings for how a change lands (`approvals.integration`, `approvals.publishing`, `execution.merge_queue` and `execution.upstream_branch`) and for outside messages (`intake`). Arrows to and from that box may be missing. `yoyo config validate` says what is wrong.

The steps of a run are not drawn where a setting for how a change lands could not be read, or where the project's own copy of the steps cannot be used. The page and the command say which it is, and for a copy what is wrong with it. The roles are still drawn.

Where the file is wrong anywhere else, or is not YAML at all, nothing is drawn. The page gives the reason and asks again every ten seconds, and the command prints the reason and exits with an error.
