---
id: human-merge-keeps-review
kind: decision
title: Human merge approval keeps checks, independent review and repair rounds
supports:
    - v1-goals
    - v1-harness-design
covers:
    - internal/publish
    - internal/orchestrator/delivery-human-approval.yaml
checked_at: 83d4141f3ef7b18a5134efba4ce4eaf4d8d32376
built: built
parent: independent-review
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-07T11:38:48.091314Z
    reason: 'Placing every existing document in the document tree (yoyodyne-okuj): puts this decision under the independent review part, marks it built, and adds the delivery steps file that carries it out to the code it covers. Checked at main 535b39ec. The decision is unchanged. Its last section said the correction to the v1 design''s table was still waiting to be applied, but it landed on October 30, 2026 with yoyodyne-xps, so that section now says so.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-07T11:38:48.091314Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5351, for document-5351.1 under the automatic approval policy
---
# Human merge approval keeps checks, independent review and repair rounds

Part of: overview > independent-review

## Decision

The setting `approvals.integration` decides who merges a change, and nothing else. Under `human` and under `automatic` alike, every change goes through the same configured checks, the same independent reviewer, and the same repair rounds with the same budgets. Failed checks and review findings go back to the developer in both cases.

Under `human`, the harness pushes the branch and opens the pull request only after the reviewer approves. It leaves the pull request open for a person to merge and never merges it itself. An open pull request therefore always carries a change the reviewer has approved.

## Why

The review goal says every change is reviewed against the intent it claims to serve, by a role that did not write it, before it is integrated. It does not depend on who presses the merge button. Before this decision, choosing human merging also skipped the reviewer and every repair round, so a change could reach a person's merge button unreviewed. The operator directed on October 9, 2026 that human merge approval should stop only the merge.

## Alternatives rejected

- **Leave review to the person who merges.** Rejected because it makes the review goal depend on a setting. A project that wants a person to merge has not asked to lose the independent reviewer.
- **Open the pull request early and mark it not ready until the reviewer approves.** The work item allowed this, but it was not chosen. An early pull request is visible outside the machine before anyone has judged the change, and a reader would have to check its ready state to know whether it was approved. Opening it only after approval means an open pull request always means an approved change.

## What the v1 harness design says

The passage on approvals in the section "User Interaction, Directives, and Approval" of [the v1 harness design](../designs/v1-harness-design.md) was revised to this decision and landed on October 30, 2026, as pull request #1548.

The table in its section "How the two approvals compose", and the paragraph after it, were corrected to this decision on the same day by the fix that keeps review for changes a person merges (yoyodyne-xps), at commit f194ab16. The two rows where integration is human now say that the change is checked, independently reviewed and repaired within the same budgets, and that nothing is pushed or opened until the reviewer approves. The paragraph after the table says that under either integration setting every change passes the same checks, the same independent reviewer and the same repair rounds before anything is pushed, so an open pull request carries only an approved change.

In the code, the path a run takes when a person merges is the delivery steps in `internal/orchestrator/delivery-human-approval.yaml`. They are the automatic delivery steps up to the reviewer's approval, with the same repair transitions, and then a publishing step that pushes the branch and opens or updates the pull request, which is left open for a person to merge. Nothing on that path merges it or moves the target branch.
