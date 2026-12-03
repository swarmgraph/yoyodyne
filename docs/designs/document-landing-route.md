---
id: document-landing-route
kind: design
title: A route of its own for landing confirmed documents
supports:
    - v1-goals
covers:
    - internal/chat/documentreturns.go
    - internal/chat/documentpublication.go
    - internal/orchestrator/documentpublication.go
    - internal/runstate/conversation.go
    - internal/runstate/documentreturns.go
checked_at: e53acf2d0fc59a8c795bc9573dc64237cb1c9678
status: active
revisions:
    - action: created
      by: architect
      at: 2026-10-12T18:00:26.594693Z
      reason: Records in the governed designs the October 11 ruling on the document landing route (yoyodyne-eek), which was copied only into that item's notes; resent with the two joined words the word check refuses written as ordinary words
    - action: amended
      by: architect
      at: 2026-11-22T18:16:23.513665Z
      reason: 'Point 7 said three runs without a verdict, unlike the artifact contract. It now states the stop after three returned runs and the fresh count for a newer copy on the target branch, and adds a second way to lift the stop: the development manager releases it for one document, after the writer''s next revision is held for her. Needed because a document only the stopped writer changes, such as the artifact contract stopped today, can never be sent again otherwise. The release is marked not built.'
    - action: amended
      by: architect
      at: 2026-11-23T22:38:09.152473Z
      reason: 'amendment-132b496a4dd80ace74a577b0a50a2cc5: point 7 said the development manager''s release of a document stopped after three returned runs, and the hold before it, were not built. Both are in internal/chat/documentreturns.go at e5a1c6223139. The point now says how they work, and that a release allows one run rather than a fresh count. Points 1 to 6 are unchanged.'
    - action: amended
      by: architect
      at: 2026-12-03T15:32:04.361093Z
      reason: 'amendment-3e867515f57ce462d8a4f430ad12ca60 and reviewer report 72494e3c: rule 2 names the parts folder, which the change for part descriptions landing like designs (yoyodyne-arwd) admits. Held until that item closes, because main at f2768e4fd71c still admits only the product, designs and decisions folders. Points 1 and 3 to 7 are copied unchanged from main.'
    - action: amended
      by: architect
      at: 2026-12-03T21:55:12.365768Z
      reason: 'yoyodyne-ihd7.8: the header now names the code this design covers: the hold and release of stopped documents and their record, document publishing in the chat and orchestrator packages, and the conversation state holding the waiting documents. Each file was confirmed to exist at main e53acf2d0fc5. The section text is copied unchanged from main; nothing else in the design changes.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-10-12T18:00:26.594693Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 758, for document-758.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-11-22T18:16:23.513665Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3501, for document-3501.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 2
      by: harness
      at: 2026-11-23T22:38:09.152473Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3751, for document-3751.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 3
      by: harness
      at: 2026-12-03T15:32:04.361093Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4608, for document-4608.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 4
      by: harness
      at: 2026-12-03T21:55:12.365768Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4935, for document-4935.1 under the automatic approval policy
---
# A route of its own for landing confirmed documents

## What this is for

Mason directed on October 11, as a P0 defect, that the architect's output stop being stuck behind code work. Until this design, a confirmed document landed through a run reserved from the developer pool and ran every project check, including the full test suite and the race check, about 25 to 30 minutes under load for a change to one Markdown file, and only two documents could wait at once. That stalled the architect through full developer capacity, check timeouts, and stale publishing pull requests. This design gives document landings a route of their own. It serves the autonomy goal, and it keeps the goals that every change is reviewed by a role that did not write it before it is integrated, and that the chain from brief to verification stays traceable.

The ruling was made on October 11 and recorded on yoyodyne-eek; this document is its home in the governed designs.

## The rules

1. **Its own count.** A document landing reserves against `execution.document_landings`, default 2, and never against `execution.max_concurrent_developers`. A landing never waits on, takes, or delays a developer slot, and no developer run waits on a landing. A heavy check inside a landing takes a machine-wide permit under the design for capacity for heavy checks (yoyodyne-ifd.429.47), like any run.
2. **Which changes qualify.** Only a candidate whose every changed path is inside `docs/product`, `docs/designs`, `docs/decisions` (including its invariants), or `docs/parts`, where part descriptions are filed, or one of their directory indexes. Part descriptions land through this route under the same approval setting as designs, without asking the operator, as built under yoyodyne-arwd. Any other candidate is refused from this route before any check runs, and goes the ordinary way.
3. **Checks.** The project declares `document_checks`. In this repository the development manager sets them under section 6 of portable agent configuration: `internal/terms`, `scripts/vocabulary`, `internal/doclink`, `internal/artifact`, `internal/conformance`, and any other test that reads a governed document. The race check is never one of them, carrying forward yoyodyne-au1. A project that declares no `document_checks` runs its full checks. Evidence is bound to the exact candidate and to the digest of the document check set, as the invariant on evidence bound to the reviewed revision requires. A test that reads documents but is missing from the list is caught by the full checks on the target branch: that is a failure on the target branch, the development manager adds the test to the list, and the landing is not reversed.
4. **Unchanged: review and the protected merge.** An independent reviewer judges every document against the intent it claims to serve. The merge goes through the pull request, and through the merge queue when it is switched on. No document lands on the say of the role that wrote it.
5. **What replaces the two-document limit.**
   - One waiting revision per document per role: a new revision replaces an unstarted waiting one, and otherwise waits behind the one already started.
   - At most eight waiting documents per role.
   - A typed withdraw action, with which a role takes back its own unstarted waiting document.
   - Every write is answered by the end of the writing role's next pass: confirmed, refused with the reason, or waiting with the reason. A write left unanswered past that is reported as a harness defect.
6. **Its own deadline.** A landing's time limit is set by its document check set, and is never inherited from the message that confirmed the document (built under yoyodyne-trt).
7. **The stop after three returned runs, and how it is lifted.** A run is returned to its writer when its checks fail, when its reviewer refuses it, or when it conflicts with the target branch while it is being landed, as point 5 of the [artifact contract](artifact-contract.md) says. A run stopped by something outside the work is not a return. After three returned runs for one document in one conversation, automatic publication of that document stops and the writer revises its plan. Two things let it be sent again:
   - a revision written against a newer copy of the document on the target branch than the last returned run used, which starts a fresh count, as built under yoyodyne-fp3.6;
   - the development manager's release of the stop for that one document, which allows one run, recorded on the document's write with her reason.

   The release exists because the first way cannot happen for a document that only the stopped writer changes: its copy on the target branch never moves, so without a release that document could never be published again. The artifact contract itself was stopped this way on November 22, 2026.

   After a stop, the writer's next revision of that document is held for the development manager, never sent and never refused outright. She either releases it, naming what in it answers the findings of the returned runs, or declines it with a reason the writer reads in its next turn. A release starts one run of that revision. If that run is returned, the writer's next revision is held for her again. The stop is never lifted on its own, never after a waiting time, and never by the operator: whether a document is ready to try again is a judgment about the work, and the development manager is the role that judges stopped work.

   The hold and the release are built in `internal/chat/documentreturns.go`, read at commit e5a1c6223139, and work like this:
   - The held revision keeps its waiting place. The findings of the last returned run are kept with it, and its writer is told once that it is held. A new revision of the document takes its place.
   - The development manager decides it with the typed action `held_document`, naming the conversation and the write as her list names them, `release` or `decline`, and her reason.
   - A released revision starts its run at its writer's next message, as it was written.
   - A declined revision is not sent, and its waiting place is given back. A further revision by its writer is held for her in its turn.

   Rejected: a fresh count whenever the revision's text differs from the returned runs' text, because a trivial edit would then loop without limit, which is what the stop prevents; a fresh count after a waiting time, because it retries with nobody looking at why the runs failed; handing the document to a developer, because no developer rewrites a document; asking the operator, because it is not his decision and would break the autonomy goal.

## Code this makes wrong

Named from the item's description; the architect has not read these files.

- `publishDocumentAttempt` reserving developer capacity, in `internal/orchestrator/documentpublication.go` and `pipeline.go`.
- Document runs executing the full check set.
- `MaxPendingWrites = 2` in `internal/runstate/conversation.go`.
- The missing withdraw action.

## How a reviewer checks an implementation

- With every developer slot taken, a confirmed document still starts landing.
- A candidate touching any path outside the document homes is refused from the route before any check runs.
- A document landing runs the declared document checks and not the race check; with none declared, it runs the full checks.
- The evidence names the candidate commit and the document check set's digest.
- Every landing has an independent review and merges through the pull request.
- A role can hold up to eight waiting documents, one per document, and can withdraw an unstarted one.
- A write left unanswered past the role's next pass produces a report.
