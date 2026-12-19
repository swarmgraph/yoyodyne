---
id: review-evidence-what-reviewers-use
kind: decision
title: 'What a reviewer is handed: stop sending the list of every file, and measure each part before cutting more'
covers:
    - internal/review/repository.go
    - internal/review/reviewer.go
checked_at: 5ab6e092e7556b4110201abcd70216c41a64e25b
built: proposed
parent: independent-review
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-19T00:29:42.89476Z
    reason: Records the ruling for the review audit (yoyodyne-ifd.429.329); resent after the first version was refused for an undefined compound word.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-19T00:29:42.89476Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6354, for document-6354.1 under the automatic approval policy
---
# What a reviewer is handed

Part of: overview > independent-review

This records the ruling on the review audit item (yoyodyne-ifd.429.329): what each review's first message carries, what reviewers actually rely on, and what is cut.

## What was found

Four recent reviews were read from their run records on December 18, 2026: two of design documents and two of code changes. Their first messages were about 420 KB, 548 KB, 519 KB and 562 KB. Each reviewer's own summary names its sources, and across all four those sources are only the patch, the work item, the check results, and files the reviewer read or searched for itself. None of them names the list of every file in the repository that each review is handed.

That list has one job: it lets the harness check a reviewer's claim that a file is missing (internal/review/repository.go, the check over findings that name an absent path). The harness does that check itself. The reviewer does not need the list to do it.

The list also crowds out evidence reviewers do want. When the first message runs out of room, the harness removes whole copies of changed and named files first, and shortens the list only after that. Two of the four reviewers said they could see only the changed parts of a file, which is that order at work.

The run records give only the first message's total size. No record says how large each part is, so no other part can yet be cut on evidence.

## The ruling

1. The reviewer's first message stops carrying the list of every file. Whoever reviews lists or searches files with its own tools when it needs to. The harness keeps the whole list for itself and checks every claim that a file is missing against that whole list, never a shortened one, so the check becomes stricter rather than weaker. A claim of a missing file that the whole list contradicts is refused as it is today.
2. The run record keeps each part of the reviewer's first message with its size in bytes, as it already does for the developer's first message: the patch, the work item, the check results, the whole files, the product intent, the designs, and the instructions.
3. Whole files, the product intent and the design sections stay as they are until the second piece has recorded at least a week of reviews. The next cut is decided from those figures.

## What was rejected

- Handing context to the reviewer only when it asks for it. A review that lacks the context it needed is worse than a review that costs more, and the four records show reviewers already fetch what they need with their own tools; nothing shows they would ask for what is missing.
- Cutting the patch or bounding it further. The patch is the one source every reviewer cited.
- Cutting whole files now. They are already the first thing removed when room runs out, and taking the list out gives them room back.

## Build pieces

- Piece 1: remove the list of every file from the reviewer's first message, for both the repository holding the change and the project's own code; keep the whole list on the harness's side and check every missing file claim against it; tests show a claim the whole list contradicts is refused, and a claim about a path that truly is missing is accepted. About 300 changed lines.
- Piece 2: record each part of the reviewer's first message with its size in the run record, shown where the developer's parts are shown. About 300 changed lines.

Piece 1 does not wait on piece 2.

## What it saves

On the four records read, the list was roughly a quarter of the first message. At the item's own estimate of about $70 a week for each tenth cut, that is about $120 a week. This is an estimate from four reviews; the second piece makes it a measurement.
