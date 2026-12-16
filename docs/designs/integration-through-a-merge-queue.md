---
id: integration-through-a-merge-queue
kind: design
title: Integration through a merge queue
supports:
    - v1-goals
    - milestone-goals
built: partly built
parent: merge-queue
status: active
revision: 21
changed:
    action: amended
    by: architect
    at: 2026-12-16T04:09:17.118756Z
    reason: Merging the merge queue designs into one (yoyodyne-lssw.3). The four old designs link to each other in a loop, so the harness refuses to retire any of them first. This revision replaces the old text with a short pointer to the merged design. It drops every link to the other three, so they can be retired, and it lists no code, so the merged design alone describes the merge queue files. The full earlier text stays in Git history.
approved:
    policy: approvals.designs
    revision: 21
    by: harness
    at: 2026-12-16T04:09:17.118756Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6222, for document-6222.1 under the automatic approval policy
---
# Integration through a merge queue

Part of: overview > merge-queue

This design has been merged, with three others, into [the merge queue design](merge-queue-design.md). Every decision from it that still applies is stated there, and that design is the one to read and the one a change to the merge queue is checked against.

This page is kept only until the design is moved into the history folder. It names no code, so the files it used to name are now described by the merge queue design alone. Its earlier text is in the file's Git history.

## Where each subject went

- Admission, who owns the work, and the switch that turns the queue on: section 1 of the merge queue design.
- The order the queue takes entries in: section 3.
- Which entries share a candidate, and what happens when a candidate fails: sections 5 and 6.
- Checking, reviewing and landing a candidate: section 7.
- Failure, withdrawal, recovery and switching the queue off: section 9.
- What a person sees: section 10.
