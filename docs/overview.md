---
id: overview
kind: overview
title: 'Yoyodyne: what it is, who it serves, and its parts'
passages:
    - id: p6.1
      at: who-does-what/7
      words: To own a document is to decide what
      changed: 6
      marked: true
status: active
revision: 6
changed:
    action: amended
    by: architect
    at: 2026-12-28T21:05:09.450768Z
    reason: 'yoyodyne-w1tcv: answers the operator''s question of December 28, 2026, asked on the passage who-does-what/2 of this page: what it means for a role to own a document. Adds the definition in the words he approved, and one sentence telling it apart from the part called Ownership. Takes out the sentence saying that a role that does not own a document proposes a change to it, because the definition says the same and names the exception. Nothing else on the page changes.'
    outcomes:
        - passage: p6.1
          outcome: already-true
          names: 'Read on main at 71cb650a: Authorize in internal/artifact/ownership.go refuses every role but the owner; docs/guides/README.md lets a developer correct any section of a guide in the same change; rule 4 of docs/parts/documents.md lets a developer correct every section of a part description but its rules; and docs/decisions/who-approves-a-change-to-intent.md keeps a change of intent with the operator.'
approved:
    policy: approvals.designs
    revision: 6
    by: harness
    at: 2026-12-28T21:05:09.450768Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7582, for document-7582.1 under the automatic approval policy
---
# Yoyodyne

Yoyodyne, Yoyo for short, turns what a person wants from their software into merged code. They say what they want in conversation. Yoyo carries it through goals, designs and work items to changes written by an AI developer, judged by a reviewer that did not write them, and landed on the project's branch. It is for anyone with a repository and an idea, in any language: a weekend project, a professional one, or a team sharing one repository.

This page is the top of Yoyodyne's documents. Every other document sits under one parent, so the document for any subject is found by walking down from here. [The product brief](product/brief.md) says what the product is for and is the authority on it: where this page and the brief disagree, the brief is right.

## Who does what

A person states what they want, approves the brief and the goals, and answers what is put to them. Everything between that and merged code is done by roles the harness runs, each with its own authority:

- The Lead Product Manager owns the brief and the goals, admits work to the backlog and decides its order.
- The architect owns the designs, the decision records, the part descriptions, the guides and this page.
- The development manager turns designs into work items and acts on runs that stopped.
- A developer writes one change in a working copy of its own; a reviewer that did not write it judges it; the harness lands it.
- Program managers each watch one area of the work.

To own a document is to decide what it says and to answer for keeping it true. The owner writes it. Any other role proposes a change, and the owner accepts it or declines it with a reason. There is one exception: a developer may correct a guide, or any section of a part description except its rules, in the same change as the code it describes. Owning a document does not give the last word on what the product is for: a change to what the goals admit or refuse is always the operator's to approve.

This is different from the part called [Ownership](parts/ownership.md), which is about who has to act next on something that is waiting.

No agent pushes or merges: the harness does both on the roles' behalf. The standing rules the operator gave are in [the operating rules](product/operating-rules.md), and the rules that bind all the code are [the architectural invariants](decisions/invariants/README.md).

How these roles, the records they keep and the boundaries between them were designed as a whole for the first version is in [the v1 harness design](designs/v1-harness-design.md). Where it and a part description below disagree, the part description says how the code works now.

## The goals

[The v1 goals](product/goals/v1-goals.md) are what the first version is built to reach: every change traces back to intent somebody approved; only the owner of a document changes what it intends; nothing lands without review by someone other than its author; development runs nearly unattended; the harness reads in plain words; the operator sees what it spends; it works in any language; a newcomer can start from the readme alone; and a team can share one repository. Two of them, plain words and running nearly unattended, apply to everything every role writes and decides.

[The milestone goals](product/milestone-goals.md) measure the product by useful software delivered per hour of the owner's attention. [The operations goals](product/goals/operations-goals.md), [the project groups goals](product/project-groups-goals.md) and [the director goals](product/director-goals.md) say where it goes after the first version, the last of them for one person running several separate factories on one machine as a set, and [the v1 non-goals](product/goals/v1-non-goals.md) say where the first version stops.

## The parts

Each part below has a description saying how that part of the code works now, and the designs, decisions and guides about it sit under that description.

### Work and its order

- [The tracker](parts/tracker.md) keeps the work items in Beads, a tracker stored inside the repository. The harness is the only thing that runs its command: it reads and writes items for every role.
- [The backlog order and scheduler](parts/backlog-order-and-scheduler.md) puts the open work in one order, by priority, then by what was placed first, then by age, and fills free developer seats from that order, asking each time whether the work may start.
- [Epic mode](parts/epic-mode.md) keeps the work to the epics the operator names: only their members start, and the roles are woken by what happens in them rather than by the clock.

### Runs

- [Developer runs](parts/developer-runs.md) take one work item from claim to close in its own working copy: the developer writes the change, the checks run, the reviewer judges it, and the run carries out what follows.
- [Checks](parts/checks.md) runs the lines of shell a project declares, in order and under time limits, for a run, for a landing, and regularly on the head of the target branch. Yoyo knows nothing about the project's own tools.
- [Independent review](parts/independent-review.md) judges every change before it lands, by a reviewer started with tools that only read and none that write, against the intent the change serves and the goals that apply to everything.
- [Stopped runs](parts/stopped-runs.md) records why a run stopped at the moment it stops, waits out a dropped connection or a sleeping laptop instead of stopping, and gives the development manager what it needs to act.
- [Provider adapters](parts/provider-adapters.md) put every call to an AI provider through one contract, whichever role makes it. This build ships adapters for Claude Code and for Codex.

### Landing and releasing

- [The merge queue](parts/merge-queue.md) takes approved changes, builds and checks each against the current target branch, lands them one at a time, and hands a change that fails back to its run.
- [Releases](parts/releases.md) turn work that has landed into a published version: notes drafted from the tracker's closed items, a tag on the commit the release checks passed on, and a release page with its archives.

### Documents

- [Documents](parts/documents.md) says how the governed documents are kept: their kinds and homes, the header each carries, the tree under this page, and the history folder where a document that stopped applying is kept and never edited.
- [The tree check and the link check](parts/tree-and-link-checks.md) hold every document to its place in the tree under this page and to the size limit for its level, and make sure every link in the documents leads to a file and heading that are there.
- [Writing, approving and publishing documents](parts/writing-and-publishing-documents.md) says how a role's document is checked, approved under the project's settings, and landed through a reviewed run of its own.

### Talking to the roles, and seeing what they do

- [Conversations](parts/conversations.md) are how a person, or a recurring pass, speaks to a management role, turn by turn, and what each turn is told.
- [Reports and asks](parts/reports-and-asks.md) are how a role says what it noticed, and how one role asks another for its judgment.
- [Status and factory health](parts/status-and-factory-health.md) says what the harness is doing now and what is wrong with it.
- [Ownership](parts/ownership.md) decides, in one place, who moves each waiting thing next, and names the operator only for a reason on a short fixed list of steps only a person can take.
- [The dashboard](parts/dashboard.md) is a web page served only to this machine that shows the same picture, and lets the operator take the decisions that are his.
- [Slack](parts/slack.md) posts the work into one channel, a thread for each work item, and turns replies into standing directions.
- [Cost](parts/cost.md) records what every provider call cost, by run, by work item and in total, and counts how often the operator had to step in.

### Keeping the product running

- [The supervisor](parts/supervisor.md) is the one process that starts Slack, the dashboard and the scheduler, keeps them running, moves them onto a new build together, and takes the regular maintenance pass. `yoyo doctor`, which says whether work can run on this machine, belongs to it too.
- [Configuration](parts/configuration.md) loads, checks and fills in a project's settings. Roles, policies and providers are the operator's to change; the limits that keep agents inside the harness are not.

### Running several factories on one machine

- [The director](parts/director-and-watch.md) reads every factory on the machine, each a Yoyodyne harness working on its own product, through that factory's own commands. It shows how each stands and which decisions wait on the operator in each, tells him when one stops, asks them all to move onto a new build, and coordinates a change that spans several products. Each factory keeps its own intent, roles, tracker and approvals.

## Getting started

The [readme](../README.md) takes a newcomer from installing Yoyo to a first run on their own repository. To run several factories on one Mac as a set, [setting up the director](guides/setting-up-the-director.md) goes from a Mac with nothing installed to every factory on one page. The guides for using and running it are in `docs/guides`.
