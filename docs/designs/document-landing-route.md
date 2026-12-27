---
id: document-landing-route
kind: design
title: A route of its own for landing confirmed documents
supports:
    - v1-goals
covers:
    - internal/chat/documentreturns.go
    - internal/chat/documentpublication.go
    - internal/chat/waitingdocuments.go
    - internal/chat/document.go
    - internal/chat/sendinghold.go
    - internal/orchestrator/documentpublication.go
    - internal/orchestrator/pipeline.go
    - internal/runstate/conversation.go
    - internal/runstate/documentreturns.go
    - internal/runstate/store.go
checked_at: a3d18522a7f50f9e3e8e1c5697e854411802f47e
built: built
parent: writing-and-publishing-documents
status: active
revision: 12
changed:
    action: amended
    by: architect
    at: 2026-12-27T22:27:05.176843Z
    reason: Adds the missing line linking down to the one design filed under this one, held-document-decisions-made-during-a-turn, for the work on adding the missing parent-to-child links (yoyodyne-kdknb). Read at main a3d18522. The section's two existing paragraphs are unchanged.
approved:
    policy: approvals.designs
    revision: 12
    by: harness
    at: 2026-12-27T22:27:05.176843Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7391, for document-7391.1 under the automatic approval policy
---
# A route of its own for landing confirmed documents

Part of: overview > writing-and-publishing-documents

## What this is for

Mason directed on October 11, as a P0 defect, that the architect's output stop being stuck behind code work. Until this design, a confirmed document landed through a run reserved from the developer pool and ran every project check, including the full test suite and the race check, about 25 to 30 minutes under load for a change to one Markdown file, and only two documents could wait at once. That stalled the architect through full developer capacity, check timeouts, and stale publishing pull requests. This design gives document landings a route of their own. It serves the autonomy goal, and it keeps the goals that every change is reviewed by a role that did not write it before it is integrated, and that the chain from brief to verification stays traceable.

The ruling was made on October 11 and recorded on yoyodyne-eek; this document is its home in the governed designs.

Documents under this design:

- [A decision on a held document made while its writer is in the middle of a turn](held-document-decisions-made-during-a-turn.md): how the development manager's release or decline of a held revision, under rule 7, is kept and carried out once the writer's conversation finishes its turn.

## The rules

1. **Its own count.** A document landing reserves against `execution.document_landings`, default 2, and never against `execution.max_concurrent_developers`. A landing never waits on, takes, or delays a developer slot, and no developer run waits on a landing. A heavy check inside a landing takes a machine-wide permit under the design for capacity for heavy checks (yoyodyne-ifd.429.47), like any run.
2. **Which changes qualify.** Only a candidate whose every changed path is inside `docs/product`, `docs/designs`, `docs/decisions` (including its invariants), or `docs/parts`, where part descriptions are filed, or one of their directory indexes. Part descriptions land through this route under the same approval setting as designs, without asking the operator, as built under yoyodyne-arwd. Any other candidate is refused from this route before any check runs, and goes the ordinary way.
3. **Checks.** The project declares `document_checks`. In this repository the development manager sets them under section 6 of portable agent configuration: `internal/terms`, `scripts/vocabulary`, `internal/doclink`, `internal/artifact`, `internal/conformance`, and any other test that reads a governed document. The race check is never one of them, carrying forward yoyodyne-au1. A project that declares no `document_checks` runs its full checks. Evidence is bound to the exact candidate and to the digest of the document check set, as the invariant on evidence bound to the reviewed revision requires. A test that reads documents but is missing from the list is caught by the full checks on the target branch: that is a failure on the target branch, the development manager adds the test to the list, and the landing is not reversed.
4. **Unchanged: review and the protected merge.** An independent reviewer judges every document against the intent it claims to serve. The merge goes through the pull request, and through the merge queue when it is switched on. No document lands on the say of the role that wrote it.
5. **What replaces the two-document limit.** The places below are counted for each conversation a role writes in, not for the role as a whole: each conversation's record keeps its own documents. A role that writes in more than one conversation has these places in each. The architect, for example, writes in its own conversation and in the separate conversation the document upkeep runs use.
   - One waiting revision per document in a conversation: a new revision replaces an unstarted waiting one, and otherwise waits behind the one already started.
   - At most eight waiting documents in a conversation take a place. A document that has passed its checks and its review and only waits in the merge queue takes no place. If the queue hands it back, it takes a place again; the conversation keeps every document it has, and only a further new document is refused until it is back under eight.
   - A document that waits only because epic mode will not publish it takes a place from every new document except one that answers an item of an open epic, which is never kept back behind it.
   - Whatever each one waits on, the record keeps at most sixteen waiting documents per conversation, twice the eight places.
   - Documents held for sending until a work item closes, or kept until a place frees, are counted apart from these, at most four per conversation.
   - A typed withdraw action, with which a role takes back its own unstarted waiting document.
   - Every write is answered by the end of the writing role's next pass: confirmed, refused with the reason, or waiting with the reason. A write left unanswered past that is reported as a harness defect.

   The places are counted by `CountWaiting` and `WaitingCount.HasRoom` in `internal/runstate/conversation.go`, built under yoyodyne-ifd.430.110 and read at main 7cbc6ecf. They are counted from one conversation's documents: `waitingCount` in `internal/chat/sendinghold.go` counts that conversation's own writes, and the document upkeep command reads the places of its own conversation from that conversation's record (`upkeepRoom` in `internal/cli/docupkeep.go`), read at main 84865505. Rejected: counting a document in the merge queue against the eight, because a role whose documents had all passed review would then be stopped from writing while nothing it could do would move them; dropping the bound on the record altogether, because the record has one megabyte and a role could otherwise fill it with documents the queue had not yet landed.
6. **Its own deadline.** A landing's time limit is set by its document check set, and is never inherited from the message that confirmed the document (built under yoyodyne-trt).
7. **The stop after three returned runs, and how it is lifted.** A run is returned to its writer when its checks fail, when its reviewer refuses it, or when it conflicts with the target branch while it is being landed, as point 5 of the [artifact contract](artifact-contract.md) says. A run stopped by something outside the work is not a return. After three returned runs for one document in one conversation, automatic publication of that document stops and the writer revises its plan. Two things let it be sent again:
   - a revision written against a newer copy of the document on the target branch than the last returned run used, which starts a fresh count, as built under yoyodyne-fp3.6;
   - the development manager's release of the stop for that one document, which allows one run, recorded on the document's write with her reason.

   The release exists because the first way cannot happen for a document that only the stopped writer changes: its copy on the target branch never moves, so without a release that document could never be published again. The artifact contract itself was stopped this way on November 22, 2026.

   After a stop, the writer's next revision of that document is held for the development manager, never sent and never refused outright. She either releases it, naming what in it answers the findings of the returned runs, or declines it with a reason the writer reads in its next turn. A release starts one run of that revision. If that run is returned, the writer's next revision is held for her again. The stop is never lifted on its own, never after a waiting time, and never by the operator: whether a document is ready to try again is a judgment about the work, and the development manager is the role that judges stopped work.

   The hold and the release are built in `internal/chat/documentreturns.go`, read at commit e5a1c6223139. The runs a stop counted are kept by `keepReturnedRun` and `returnedRuns` in that file and `KeepReturnedRun` in `internal/runstate/documentreturns.go`, built under yoyodyne-hryg and read at main b64ea4fc. They work like this:
   - The held revision keeps its waiting place. Each returned run the stop counted, at most three, is kept with it, naming the run and what it found, and the development manager is shown every one of them beside the revision, in her pass and in every ordinary turn of her conversation. Its writer is told once that it is held. A new revision of the document takes its place and carries those runs on.
   - The development manager decides it with the typed action `held_document`, naming the conversation and the write as her list names them, `release` or `decline`, and her reason.
   - A released revision starts its run at its writer's next message, as it was written.
   - A declined revision is not sent, and its waiting place is given back. A further revision by its writer is held for her in its turn.

   Rejected: a fresh count whenever the revision's text differs from the returned runs' text, because a trivial edit would then loop without limit, which is what the stop prevents; a fresh count after a waiting time, because it retries with nobody looking at why the runs failed; handing the document to a developer, because no developer rewrites a document; asking the operator, because it is not the operator's decision and would break the autonomy goal.
8. **A document held until a work item closes has its links checked when it is sent.** A role may finish a document and hold its sending until a named work item closes, so that the document can describe what that item lands: a design pointed at a guide that a pending move creates, for example. The link check made when a document is written refuses such a document for the very links the hold is waiting for, and its writer then has to remember it and write it again by hand once the item lands. So, for a held document only:
   - **At writing.** A link to a file or heading that is not there does not refuse it. The writer is told in the same message each such link and its line, and that the links are checked again when the document is sent, so a mistyped link is still caught while the writer holds the reasoning. A word the register of terms does not define still refuses it, as before.
   - **When the hold lifts.** Once the named item has closed, and before the document is confirmed or any run is opened, the harness checks its links again against the target branch as it stands at that moment: the commit the item's change landed on or a later one, never a working tree that may lag behind it. Where every link resolves, the document goes on as any other document does, without being written again.
   - **When the local branch has not caught up.** Just after a change lands through GitHub, the local target branch, which a publishing run is cut from, can still be behind it. So the check reads the local target branch where it holds the commit the item's change landed on, and otherwise the last copy of the target branch fetched from GitHub, where that holds it. Where neither holds it yet, the document stays held, keeping its place, and is checked again at a later message once one of them does. It is never checked against a commit older than the item's landing, and never handed back because a branch was behind. Where the harness records no landing commit for the item, as for an item closed without a change, the check reads the local target branch as it stands.
   - **Links that still fail.** Where any link still does not resolve, the document is not sent. It is handed back to its writer naming each broken link and its line, and saying that the item it was held for has closed. Its place among the held documents is given back, and the writer writes it again, mended, as a new revision. No run was opened, so this counts as none of the three returns in rule 7, as with a document handed back because a document it links to was revised after it was confirmed.
   - **A check that cannot be run.** Where the check at sending cannot be run at all, the document goes on with a notice, as at writing: the run that lands it still runs every check. A project that keeps its documents in a companion intent repository is one such case, because the harness does not read links from that repository's target branch.
   - **Documents that are not held** are checked exactly as before: a broken link refuses one at writing.

   Built under yoyodyne-175t, read at its branch commit 82f0dd7a9a:
   - At writing, `checkDocument` in `internal/chat/document.go` splits a held document's findings with `Split` in `internal/documentcheck/documentcheck.go`. Broken links are kept aside rather than refusing it, and `heldLinksSaid` tells the writer each one and its line in the answer to the write. A coined word still refuses it. `checkBeforeConfirming` leaves a held document's links out of the check repeated before it is confirmed, because they were already checked against the target branch when the hold lifted.
   - When the hold lifts, `liftedHold` in `internal/chat/sendinghold.go` no longer lets the document go straight on. `checkHeldLinks` asks for the commit to check against with `DocumentTargetCommit` in `internal/orchestrator/documentpublication.go`. That function finds the item's landing commit among its runs and asks `TargetHolding` in `internal/gitworktree/targetholding.go` which copy of the target branch holds it, or says none does yet. `checkHeldLinks` then checks the links at that commit with `CheckLinksAtCommit` in `internal/documentcheck`.
   - `returnHeldLinks` in the same file hands back a document whose links still fail, keeps its draft in the conversation's record, and gives its place back.

   Decided on December 7, 2026, for yoyodyne-175t; the rule for a branch that has not caught up was added the same day, from the developer's report while building it. Rejected: allowing at writing only the links into what the held item will create, because nothing records which files or headings an item will create, so the harness could only guess, and a guess wide enough for the real case lets mistyped links through too; checking only at sending, because a mistyped link found days later costs a rewrite by a writer who no longer holds the reasoning; sending a held document with a broken link and letting its run's checks return it, because that spends a run and one of the three returns on something known before the run starts; handing a document back when the local branch is behind, because its writer would rewrite a correct document. Words are not held over in the same way, because no case has been seen of a held document waiting on a term another item registers; if one is, this rule is extended to it.

   A reviewer checks that:
   - a held document with a link to a file not yet on the target branch is accepted when written, and its writer is told of the link and its line;
   - once the item closes and the file is on the target branch, the document is sent without being written again;
   - where the item has closed but the local target branch does not yet hold its landing commit, the check reads the last fetched copy from GitHub if that holds it, and otherwise the document stays held and is not handed back;
   - where the link still fails when the hold lifts, no run is opened, the writer is told each broken link, and the count of returns in rule 7 is unchanged;
   - a document that is not held and has a broken link is refused when written, as before;
   - tests cover these cases, and make test passes.

## Code this makes wrong

When this design was written, the item's description named four things in the code that it made wrong. The architect read the code at main 1bc80bed07b2 on December 7, 2026, and each of them has since been mended:

- A document landing no longer reserves developer capacity. `internal/orchestrator/pipeline.go` reserves it with `ReserveDocumentLanding` in `internal/runstate/store.go`, against `execution.document_landings` (`DocumentLandingLimit` in `internal/config/config.go`), as rule 1 says.
- Document runs no longer run the full check set. The project declares `document_checks`; in this repository that list is the single command `make doccheck`, and the Makefile's doccheck target names the tests that read the governed documents, so there is one list rather than two that could disagree. Rule 3's list of packages describes what that target holds, not a second list.
- `MaxPendingWrites` in `internal/runstate/conversation.go` is now `artifact.MaxWaitingDocuments`, which is 8, as rule 5 says.
- The withdraw action exists: the artifact block's `withdraw` list in `internal/artifact/write.go`, and the role's list of its waiting documents in `internal/chat/waitingdocuments.go`.

## How a reviewer checks an implementation

- With every developer slot taken, a confirmed document still starts landing.
- A candidate touching any path outside the document homes is refused from the route before any check runs.
- A document landing runs the declared document checks and not the race check; with none declared, it runs the full checks.
- The evidence names the candidate commit and the document check set's digest.
- Every landing has an independent review and merges through the pull request.
- A role can hold up to eight waiting documents that take a place, one per document, and can withdraw an unstarted one. A document waiting only in the merge queue takes no place, one waiting only on epic mode takes none from a document answering an open epic, and the record keeps at most sixteen.
- A write left unanswered past the role's next pass produces a report.
