---
id: reading-the-workflow-page
kind: guide
title: 'Reading the Workflow page: the roles, their models, and who hands work to whom'
covers:
    - internal/cli/workflow.go
    - internal/workflow/drawing
    - internal/workflow/handoffs/handoffs.go
    - internal/readmodel/workflowpicture.go
    - internal/config/drawable.go
    - internal/config/drawablekeys.go
    - internal/dashboard/assets/workflow.js
    - internal/dashboard/assets/workflow.html
checked_at: 9a6f521d297712c82d117cc2a5862715bf0b47f4
built: built
parent: dashboard
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2027-01-01T17:58:12.26927Z
    reason: The guide describes what the page's own script and markup do, how an entry that cannot be read is handled, and the names of the paths, but did not list the files that hold them as code it covers, so a change to one of those files would not have prompted a check of the guide. This adds the five files. The text is unchanged.
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2027-01-01T17:58:12.26927Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 515, for document-515.1 under the automatic approval policy
---
# Reading the Workflow page: the roles, their models, and who hands work to whom

Part of: overview > dashboard

This guide is for anyone who wants to see which roles a project has, what model each runs on, and where work goes from each. It covers the dashboard's Workflow page and the command `yoyo workflow draw`, which draw the same picture. Starting the dashboard and its token are in [running the dashboard](running-the-dashboard.md).

## Where the picture comes from

Both read the project's configuration file as it is at that moment, and a list of handoffs that is part of `yoyo` itself. Nothing in the picture is drawn by hand. An agent you add, a model you change or a merge queue you turn off shows the next time the picture is drawn, and an arrow is there only where this configuration makes the handoff possible.

A running scheduler may still be working from the configuration it loaded earlier. The picture does not know which one that is, and says so at the top.

The page reads the file when you open it or reload it. It does not redraw while it is open. Neither the page nor the command changes anything or starts an AI session. Neither shows an account, a token, a channel, or the name of a person.

## What is drawn

- **A box for the operator**, who is you.
- **A box for each configured agent**, with its name, its model and the provider that serves it. A program manager's box also says its lane and when it is set to run. A box that says "and others, not shown yet" is an agent with another model set for some of its work, and `yoyo config show --effective` lists them.
- **A box for how a change lands**, always there. It mentions a merge queue only where the configuration lands changes through one.
- **A box for the reader of outside messages**, only where the configuration has a query for them.
- **An arrow** from whoever hands work over to whoever takes it, with words for what is handed over. Several handoffs between the same two boxes share one arrow. Its label may give the first ones and a count, and the outline gives them all.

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
- **Requests between the roles**: work a role carries out in its own conversation, and that work finished; requests for a program manager's pass; and the requests and summary each pass sends.
- **What reaches the operator**: everything that ends with you.
- **All handoffs**: every arrow.

A path with nothing on it in your configuration is not offered. The browser remembers the path you chose when you reload the page or come back to it.

### Following a path one arrow at a time

Press an arrow or its words in the picture, or the same arrow in the list under it. The bar above the picture says in words who hands what to whom. The chosen arrow has a thicker line, and its words are boxed and underlined.

- **Next** goes on from the box the arrow reached. Where several arrows leave that box, the bar lists them and you choose one. With nothing chosen, Next starts at the first box that hands anything on.
- **Back** goes back one arrow.
- **Reset** clears the choice, and so does Escape.

The bar says when an arrow comes back to a box you have already been to, and when no further arrow on this path leaves a box. Choosing an arrow that does not leave the box you reached starts again from that arrow. Choosing another path clears the arrow.

By keyboard, Tab goes through each box and then the arrows that leave it, and Enter or Space chooses an arrow.

### Everything in words

The foot of the page has the whole outline, every box and every arrow whichever path is shown. It is exactly what `yoyo workflow draw` prints.

## The command

```sh
yoyo workflow draw                                     # the outline, in words
yoyo workflow draw --path "Stopped work"               # only the arrows of one path
yoyo workflow draw --format svg > workflow.svg         # the picture, to open in a browser
yoyo workflow draw --format svg --narrow > column.svg  # the picture in one column
```

`--path` takes the names above in any case, and a name this configuration has nothing on is refused with the names it does have. Without it every arrow is drawn, where the page opens on Delivery. `--config` names another configuration file.

## When something cannot be read

Where anything in one agent's entry is wrong, such as a number written as a word, an interval that is not one, a persona with only a version, or a misspelled key, its box says that something set for it could not be read, and the rest of the picture is drawn. The same goes for the settings for how a change lands (`approvals.integration`, `approvals.publishing`, `execution.merge_queue` and `execution.upstream_branch`) and for outside messages (`intake`). Arrows to and from that box may be missing. `yoyo config validate` says what is wrong.

Where the file is wrong anywhere else, or is not YAML at all, nothing is drawn. The page gives the reason and asks again every ten seconds, and the command prints the reason and exits with an error.
