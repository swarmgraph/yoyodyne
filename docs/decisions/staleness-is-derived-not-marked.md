---
id: staleness-is-derived-not-marked
kind: decision
title: Staleness is derived, never marked
supports:
    - v1-harness-design
covers:
    - internal/staleness/staleness.go
checked_at: 07fc28eb17eafae6d784653b77f38a4b7546e256
built: built
parent: documents
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-03T12:21:45.168234Z
    reason: Names the code this decision describes, the staleness report that compares revision logs with admission times and stores no mark (read at 6522bc940b50), so the decision is checked against that code as it changes. The section text is unchanged.
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-07T08:31:05.862628Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5312, for document-5312.1 under the automatic approval policy
---
# Staleness is derived, never marked

Part of: overview > documents

What a change upstream leaves unanswered downstream is computed, every time it
is asked for, from the artifacts' own revision logs and the tracker's admission
times, and reported by `yoyo stale`. Nothing writes a staleness flag anywhere,
and nothing may.

## Decision

There is no stored mark to set and none to clear. An artifact stops being reported when its owner records a later revision that answers the change; a work item stops when it closes. The report stops, closes, blocks and reorders nothing, and it reads a hand edit exactly as it reads an amendment made through the harness.

## Why

A stored mark is a second account of the same fact, and two accounts can
disagree. The revision logs are already the truth about what changed and when;
deriving staleness from them means the report cannot drift from the documents
it describes. The tempting conveniences — a "mark reviewed" button, a
bulk-clear after a big amendment — are exactly the operations that would let
the record say "answered" while the documents say otherwise.

This also sets the boundary with directives: a directive that changes an
upstream artifact pauses affected work, because a directive is intent arriving
with authority; an artifact edited directly pauses nothing, because a harness
that paused the queue on every wording edit would teach an operator not to
edit. The derived report is what covers that gap — quietly, and without
stopping anyone.

## What this binds

Anything that later wants to "clear" staleness must do it the only honest way:
by the owning role recording the answering revision, or by the work item
closing. A feature that clears it any other way is building the disagreement
this decision exists to prevent, and should be refused at design time.
