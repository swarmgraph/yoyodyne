---
id: team-mode-scope
kind: guide
title: Team mode scope
built: partly built
parent: merge-queue
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-07T13:29:14.477624Z
    reason: 'The reviewer found the guide read as though none of team mode was built. This revision says what is built and the one part that is not. It keeps the two headings other pages link to: ''A recorded gap: per-item budgets are per machine'' (linked from docs/configuration.md and docs/guides/configuration/recovery.md) and ''What v1 supports meanwhile'' (linked from the readme and the setup guide). The previous attempt dropped the first heading and failed the link check.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-07T13:29:14.477624Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5402, for document-5402.1 under the automatic approval policy
---
# Team mode scope

Part of: overview > merge-queue

Drafted by the Lead Product Manager and approved by the operator. It is filed
with the guides, under the merge queue's part description, because no document
kind exists for a scoping statement. The goal it serves is stated in the
product's goals, and this page describes what the product promises a team and
how much of that is built.

This bounds the team-mode epic: what Yoyodyne promises a team, who counts as an
operator when several humans hold intent, and what is supported until every part
of it is built. It serves the goal "A team can run Yoyodyne against one shared
repository: collaborators each run their own harness without losing work,
splitting the tracker, or weakening any safety invariant."

The cross-machine work this document left open is designed in
[working alongside other contributors](../../designs/working-alongside-other-contributors.md).
That design covers claiming work across machines, merges by other
contributors, the team pause, what travels between machines, and each item's
budgets. It replaces an early draft of how several machines would share one
repository, which was never adopted and is no longer filed; its text is still
in the repository's history for anyone who needs to see what it said. Where
anything still repeats the old draft, the design is the one that applies.

## How much of it is built

With team mode switched on, most of that design is built:

- claims on the shared remote, so only one machine works an item at a time;
- [the team pause](../../designs/working-alongside-other-contributors.md#the-team-pause),
  which pauses every machine rather than only the one it is set on;
- reports and directives shared between machines;
- each item's budgets counted across every machine, described below;
- checks read from the forge rather than from one machine;
- merging the tracker item by item, so a change one machine made to an item is
  kept when another machine changed a different item.

One part is not built: each machine publishing its own copy of the tracker for
the others to read, through a reference of its own on the shared remote. That
merge reads the copy on the target branch instead, and nothing writes a shared
copy yet. Until that part is built the tracker is not yet one tracker across
machines, so running two harnesses against one repository stays unsupported, as
the last section says.

## What team mode promises

- A collaborator with repository access and the readme can run their own yoyo
  against the shared repository with the same guarantees one operator gets
  today: no lost work, no two machines paying for the same item, no safety
  invariant narrowing to one machine.
- One tracker. Every machine sees the same backlog, attributions, and reports;
  findings and control travel.
- The forge stays the place where changes are integrated. No agent pushes or
  merges, whoever's machine it runs on.

## What team mode does not promise

- No hosted control plane (non-goal, amended 2026-08-18).
- No permissions between users unless the identity design requires them.
  Collaborators are trusted peers: protecting work from races is in scope,
  protecting teammates from each other is not.
- No team chat. The Slack epic is the shared channel; this epic moves the state
  that coordinates work, not conversation.
- One product, one repository per harness, unchanged.

## Who counts as an operator

Intent has one owner. The brief, goals, non-goals, and their approvals belong to
one named human, the product owner, not to every collaborator. Every
collaborator is an operator of their own machine: they start, pause, release,
and stop their own runs. The distinction exists because the coordination design
assumes intent that cannot conflict with itself. Several humans amending goals
at once would need conflict handling nobody has designed, and approval by any
peer would widen the recorded gap in proving who approved something rather than
close it.

Operator identity is designed once, for this epic and for the approval
precondition recorded on the goal-level-approval work together: the identity
design decides how a human is proven; this document decides what a proven human
may do, which is own intent (one person) or run work (everyone).

With team mode off, the pause switch pauses only the machine it is on. With team
mode on, [the team pause](../../designs/working-alongside-other-contributors.md#the-team-pause)
pauses every machine.

## A recorded gap: per-item budgets are per machine

With team mode on this gap is closed: every spend of an item's budgets is a
record in the shared records reference, the count a spend is held to is the
count across every machine, only the machine holding the item's claim spends,
and a spend that cannot be pushed is not made. The design is
[each item's budgets across machines](../../designs/working-alongside-other-contributors.md#8-each-items-budgets-across-machines).

With team mode off, which is the default, the gap still holds. What triage has
spent on one work item (the repair attempts it has been given, the re-runs it
has caused, the merge retries it has made, and the review rounds it has cost
across every run of it) is counted only on the machine that counted it. So two
collaborators running their own harnesses against one repository with team mode
off each hold a full set of budgets for the same item: a cap of one is a cap of
two across the pair. Nothing is lost and nothing races, but the limit an
operator configured is not the limit the item actually gets.

## What v1 supports meanwhile

One harness plus ordinary committers is the supported team setup today, and
stays so until every part of team mode is built: one person runs Yoyodyne,
teammates contribute through the forge, and Git already copes with many
committers. Two harnesses against one repository stays unsupported until each
machine publishes its copy of the tracker for the others, the one part described
above as not built, and the readme states that limit.