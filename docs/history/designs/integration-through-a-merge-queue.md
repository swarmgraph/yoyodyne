---
id: integration-through-a-merge-queue
kind: design
title: Integration through a merge queue
supports:
    - v1-goals
    - milestone-goals
built: partly built
status: retired
revision: 22
changed:
    action: retired
    by: architect
    at: 2026-12-16T07:01:03.724874Z
    reason: 'Merging the merge queue designs into one (yoyodyne-lssw.3): every decision from this design that still applies is in merge-queue-design, which replaces it. At main 60b61ba4 no document outside the history folder links to it, and the other three old merge queue designs are already in the history folder. Code still names it: the CI workflow (.github/workflows/ci.yml), internal/config/config.go and about forty code comments in internal/orchestrator, internal/runstate, internal/publish and internal/queuemode still give this path in plain text. Pointing them at merge-queue-design is the code-comment cleanup (yoyodyne-oebdx), and this retirement does not do it.'
approved:
    policy: approvals.designs
    revision: 22
    by: harness
    at: 2026-12-16T07:01:03.724874Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6236, for document-6236.1 under the automatic approval policy
---
# Integration through a merge queue

This design has been merged, with three others, into [the merge queue design](merge-queue-design.md). Every decision from it that still applies is stated there, and that design is the one to read and the one a change to the merge queue is checked against.

This page is kept only until the design is moved into the history folder. It names no code, so the files it used to name are now described by the merge queue design alone. Its earlier text is in the file's Git history.

## Where each subject went

- Admission, who owns the work, and the switch that turns the queue on: section 1 of the merge queue design.
- The order the queue takes entries in: section 3.
- Which entries share a candidate, and what happens when a candidate fails: sections 5 and 6.
- Checking, reviewing and landing a candidate: section 7.
- Failure, withdrawal, recovery and switching the queue off: section 9.
- What a person sees: section 10.
