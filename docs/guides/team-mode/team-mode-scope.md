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
    at: 2026-12-07T13:26:55.986167Z
    reason: Rechecked against main at 4e4b1cad after the reviewer found the placing pass misstated what team mode has built. The guide read as though none of the design was built. It now names what is built (claims, team pause, shared records, budgets across machines, forge checks, the item-by-item merge of the tracker export) and the one part that is not (publishing the export through its own reference, so the merge still reads the target branch), and keeps the readme's anchor on what v1 supports meanwhile.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-07T13:26:55.986167Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5400, for document-5400.1 under the automatic approval policy
---
# Team mode scope

Part of: merge-queue

Drafted by the Lead Product Manager and approved by the operator. It is filed
with the guides, under the merge queue's part description, because no document
kind exists for a scoping statement; the goal it serves is stated in the
product's goals, and this page describes what the product promises a team as
built.

This bounds the team-mode epic: what Yoyodyne promises a team, who counts as an
operator when several humans hold intent, and what is supported before the
whole design is built. It serves the goal "A team can run Yoyodyne against one
shared repository: collaborators each run their own harness without losing work,
splitting the tracker, or weakening any safety invariant."

The work across machines this document left open is designed in
[working alongside other contributors](../../designs/working-alongside-other-contributors.md),
which replaces the earlier draft in `docs/team-mode-coordination.md`. It answers
the question below on a team-wide pause and the gap below on each item's
budgets. Most of it is built, and one part is not: see
[what is built](#what-is-built) below.

## What team mode promises

- A collaborator with repository access and the readme can run their own yoyo
  against the shared repository with the same guarantees one operator gets
  today: no lost work, no two machines paying for the same item, no safety
  invariant narrowing to one machine.
- One tracker. Every machine sees the same backlog, attributions, and reports;
  findings and control travel.
- The forge stays the authority on what is integrated. No agent pushes or
  merges, whoever's machine it runs on.

## What team mode does not promise

- No hosted control plane (non-goal, amended 2026-08-18).
- No permissions between users unless the identity design requires them.
  Collaborators are trusted peers: protecting work from races is in scope,
  protecting teammates from each other is not.
- No team chat. The Slack epic is the shared channel; this epic moves the
  records machines share, not conversation.
- One product, one repository per harness instance, unchanged.

## Who counts as an operator

Intent has one owner. The brief, goals, non-goals, and their approvals belong to
one designated human, the product owner, not to every collaborator. Every
collaborator is an operator of their own machine: they start, pause, release,
and stop their own runs. The distinction exists because the design for working
across machines assumes intent that cannot conflict with itself; several humans
amending goals at once would need a way of settling their conflicts that nobody
has designed, and approval by any peer would widen the recorded gap in proving
who approved rather than close it.

Operator identity is designed once, jointly for this epic and for the approval
rule recorded on the goal-level approval work: the identity design decides how a
human is proven; this document decides what a proven human may do: own intent
(one) or run work (all).

A team-wide pause is answered by the design with
[the team pause](../../designs/working-alongside-other-contributors.md#the-team-pause).
The ordinary pause switch still pauses only the machine it is on.

## A recorded gap: each item's budgets are per machine

With team mode on this gap is closed: every spend of an item's budgets is a
record in the shared records reference, the count a spend is held to is the
count across every factory, only the factory holding the item's claim spends,
and a spend that cannot be pushed is not made. With team mode off, which is the
default, what follows still holds.

What triage has spent on one work item (the repair grants it has been given, the
re-runs it has caused, the merge re-arms it has made, bounded once per
publication rather than per item but counted in the same record, and the review
rounds it has cost across every run of it) is counted in durable state on the
machine that counted it. There is one such home per harness, and nothing moves it.

So two collaborators running their own harnesses against one repository with
team mode off each hold a full set of budgets for the same item: an item that
has spent its grants on one machine has spent none of them on the other, and a
cap of one is a cap of two across the pair. Nothing is lost and nothing races,
because each machine's record is correct about its own machine, but the bound an
operator configured is not the bound the item actually gets. The design answers
it in
[each item's budgets across machines](../../designs/working-alongside-other-contributors.md#8-each-items-budgets-across-machines).

## What is built

Team mode is the setting `team.enabled` in the committed configuration, off by
default. As of December 7, 2026, with it on, these are built:

- claims on the shared remote, so two factories never start the same item;
- the team pause, set with `yoyo pause --team`;
- reports, their handling, and directives shared between machines through the
  records reference;
- each item's budgets counted across machines;
- a forge check on its own schedule, which notices a person's merge, feedback on
  a pull request, and the target branch moving;
- the merge of the tracker's export, item by item, holding for the development
  manager an item whose two versions cannot be merged.

One part is not built: publishing each machine's tracker export through the
tracker's own reference on the shared remote (build item 15 of the design). The
merge today reads the export from the target branch, and nothing writes it
there for another machine, so one machine's edits to the backlog do not yet
reach another. Until that is built, the promise of one tracker is not kept.

## What v1 supports meanwhile

One harness plus ordinary committers is the supported team answer today: one
person runs Yoyodyne, teammates contribute through the forge, and Yoyodyne
notices their merges and their feedback on its pull requests. Two harnesses
against one repository stay unsupported until the tracker's export is published
between machines, because without it the machines' backlogs drift apart. The
readme states that boundary.
