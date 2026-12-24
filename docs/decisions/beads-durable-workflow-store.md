---
id: beads-durable-workflow-store
kind: decision
title: Beads is the durable workflow store
covers:
    - internal/beads
    - internal/teamclaim
    - internal/teamrecords
    - internal/orchestrator/trackershare.go
checked_at: 6cfaac9c2b2459eb9d1409473d2e37765c6cf292
built: partly built
parent: tracker
status: active
revision: 5
changed:
    action: amended
    by: architect
    at: 2026-12-07T12:45:21.288645Z
    reason: 'Placement work in the documents pass design (yoyodyne-okuj): places this record under the tracker part and marks it partly built. Corrected after the reviewer refused the first sending: on main at 3331b9fa the merge of the export one item at a time, the kept versions and the holds on clashing items are all built; only the reference refs/yoyodyne/tracker is missing, and the merge still reads the export from the target branch. Adds the orchestrator''s tracker sharing file to the code covered, since it carries out the merge and the holds. The decision itself is unchanged.'
approved:
    policy: approvals.designs
    revision: 5
    by: harness
    at: 2026-12-07T12:45:21.288645Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5388, for document-5388.1 under the automatic approval policy
---
# Beads is the durable workflow store

Part of: overview > tracker

**Status:** Accepted. This decision was made and acted on during the v1 design;
it was stated in [the v1 goals](../product/goals/v1-goals.md) until it was
moved here, because it is a decision about how Yoyodyne is built rather than
an outcome the product is trying to reach. Revised on October 15, 2026, when
[working alongside other contributors](../designs/working-alongside-other-contributors.md)
landed, to say what that design keeps out of the tracker and why. Revised again
on November 7, 2026, when that design ruled how the tracker's export travels
and what its merge keeps outside Beads.

## Context

Yoyodyne needs somewhere durable to hold workflow state: what work exists, what
depends on what, what is blocked, what directives the operator has given, and
what one role has handed to another. That state has to survive process restarts
and agent turns, it has to be queryable by every role, and no agent may be the
only place it lives.

When a team runs several copies of the factory against one repository, each on
its own machine, some of that state also has to reach machines that share
nothing but the remote and the forge, and one question has to be settled
between them at once: which factory is working an item.

## Decision

Beads is that store. Workflow, dependencies, blockers, directives, approvals, and
handoff state live in Beads, with the exceptions this section names. Yoyodyne
does not implement its own tracker and does not keep authoritative workflow
state in memory, in prompts, or in repository files.

Two things a team needs between machines are deliberately not carried by the
tracker. They travel in Git references of the harness's own on the shared
remote, as [working alongside other contributors](../designs/working-alongside-other-contributors.md)
rules:

- **Who may work an item.** The tracker still records an item's holder, but
  across machines the claim reference, `refs/yoyodyne/claims/<item id>`, is what
  decides it. A push that fails if the reference already exists settles a race
  between two factories at once; the tracker reaches another machine only when
  its export is published and fetched, by which time both could have claimed
  the item.
- **Reports, their handling, directives, and the spends of each item's
  budgets.** They travel between machines in the records reference,
  `refs/yoyodyne/records`, and each machine copies what it fetches into its own
  stores. Where each machine keeps them is unchanged by this; the reference is
  how they reach the others.

The tracker's own export reaches other machines through a third reference of the
harness's own, `refs/yoyodyne/tracker`, and not through a commit on the target
branch, so a protected target cannot stop it. Beads has no merge of its own for
the export, so the harness merges it item by item and brings the result in
through `bd import`. That does not make the harness a tracker: Beads remains the
store of every item, and the merge only decides what to bring into it.

The merge keeps two things outside Beads, in the state of the machine that runs
it, and both exist only with team mode on:

- **The versions it compares.** What this machine last read from the reference,
  and the versions of each item it has published, up to a bound. These are how
  two versions are compared, not the state of any item.
- **A hold on an item whose versions clash.** This is a blocker that does not
  live in Beads: nothing the harness chooses starts a held item. It stays on the
  machine that found the conflict. Writing it on the item would edit one of the
  two versions the development manager has to choose between, and would publish
  that edit to the other machine. The report naming both versions travels like
  any other report, and the hold ends when her decision is carried out or the
  two versions agree.

None of the three references is a repository file. No branch carries them,
nothing is checked out to write them, and they never pass through review or the
promotion lease, so the rule above against keeping workflow state in repository
files still holds.

## Alternatives rejected

- **Claims in the tracker alone.** Two factories could each claim an item before
  either saw the other's claim, because the tracker's export is shared only when
  published and fetched.
- **Reports, directives and spends as tracker items or notes.** None of them is
  work, and putting them in the tracker would put them in the queue of work to
  pull.
- **A store of Yoyodyne's own to replace Beads across machines.** It would be the
  tracker this decision declines to build, and replacing Beads is a v1
  non-goal.
- **Sharing the export by committing it to the target branch.** On a protected
  target every tracker change would need a pull request, a review and a
  promotion, and the export would conflict on most merges.
- **Leaving the merge to Git and `bd import`.** Git conflicts on neighbouring
  items that do not clash at all, and `bd import` keeps the later write without
  saying so, which loses one machine's edit with nothing reported.
- **Keeping a hold on the item in Beads.** It would change one of the versions in
  conflict, and it would reach the other machine as an edit to be merged.

## Consequences

- Repository Markdown owns artifact *content*; Beads owns workflow *state*. The
  division is deliberate, and the two are not alternatives.
- Replacing Beads is a non-goal for v1. The claim, records and tracker references
  sit beside it and replace no part of it.
- Agents act on the tracker through bounded, validated operations rather than by
  editing its storage, so every change to workflow state is attributable. The
  same holds for the claim, records and tracker references: only the harness
  writes them, and no agent touches one.
- Across machines, an item's claim reference and the tracker's record of its
  holder can briefly disagree. The claim reference decides who may run the
  item, and the tracker catches up when its export is next merged.
- A held item is blocked on one machine and not on the others, and Beads does not
  show the hold. The machine that found the conflict shows it, and the report
  says what is held and why.
- Yoyodyne inherits Beads' data model. Where the product needs something Beads
  does not express, the answer is a design question, not a reason to fork the
  store.

As of December 7, 2026 (main at 3331b9fa), this decision is partly built. The
claim reference and the records reference are in the code. So is the merge of
the tracker's export one item at a time (`MergeExports` in
`internal/beads/exportmerge.go`), the versions this machine has published,
kept to compare against (`internal/beads/exportversions.go`), and the recording
and ending of a hold on an item whose versions clash
(`internal/orchestrator/trackershare.go`). What is not built yet is the
tracker's own reference, `refs/yoyodyne/tracker`: the merge still reads the
export as it is committed on the shared target branch, so a protected target
can still stop the export from reaching other machines.
