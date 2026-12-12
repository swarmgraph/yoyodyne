---
id: documents
kind: part
title: 'Documents: how the harness keeps, checks, approves and publishes them'
supports:
    - design-document-upkeep
covers:
    - internal/artifact
    - internal/doctree
checked_at: 0d99ca86fcf05dabb2052cd7a1ddc21d16510ca2
built: built
parent: overview
status: active
revision: 7
changed:
    action: amended
    by: architect
    at: 2026-12-12T06:15:17.794754Z
    reason: 'Replaces document-5822.1, refused for being 202 bytes over the part limit. Rule 7 now says what the tree check change (yoyodyne-oxa3) does: a parent missing its link down to a child stays reported only, as do a Part of line that does not match and uncovered code; yoyo artifact check also only reports a file covered by two parts. Trims a repeated link-check sentence and the missing-built trap, corrects which command prints the tree, and places the part under the overview (yoyodyne-huoe). Read from main at 0d99ca86.'
approved:
    policy: approvals.designs
    revision: 7
    by: harness
    at: 2026-12-12T06:15:17.794754Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5832, for document-5832.1 under the automatic approval policy
---
# Documents: how the harness keeps, checks, approves and publishes them

Part of: overview

## What the part does

The product's governed documents are Markdown files in the folders the project configures: the brief, the goals and the documents saying where the goals stop, the operating rules, the designs, specifications, decision records and part descriptions, the guides in `docs/guides`, written for a person using or running the product, and the overview, the one document at docs/overview.md at the top of the document tree. A document that stopped applying is retired into docs/history, under the folder named after the home it was filed in, where it is kept and never edited. Each opens with a header in YAML naming its id, kind, title, the documents upstream of it, the code it covers, the commit it was last checked against, how much of it is built, the document it sits under, its status, and its revisions and approvals. Every write produces the short header: `revision`, the latest revision's number counting from zero; `changed`, the latest revision that said something, with who made it, when, why and, for the brief and goals, the intent (a revision that only gives goals their identifiers never replaces it, and nor does a placement); `amended`, the latest amendment, supersession or retirement where that is not the changed one; `approved`, the latest approval with the revision it names; and `since`, how many revisions after that approval changed what was approved without being delegated. The stale report reads `changed` and `amended`, and says where an older amendment's reason is; the approval state reads `approved` and `since`. A header written before the short form, listing every revision and approval, still reads, and the next write of that document shortens it. A design, specification, decision, part description or guide carries `built`, one of proposed, partly built or built, and any other value is refused; a revision that leaves it out keeps it. `parent` names the one existing document this one sits under; a revision that leaves it out keeps it, and every write puts a `Part of:` line under the title naming the chain of parent ids from the top. A revision that moves `parent` or `built`, whose text below the header is what it was apart from the `Part of:` line, and whose header differs in nothing else but its form, is recorded as a placement: it raises `revision`, leaves `changed` and `amended` as they were and does not count in `since`, so placing a document never makes what names it read as out of date. The store decides this itself, whatever the write was called. A document sent again with nothing changed, `parent` and `built` included, is an ordinary revision: it replaces `changed`, which is how an owner records reading what changed upstream and finding nothing to change, and it clears the document from the stale report. This part is the only code that reads that header and keeps it.

Writing a document under a role's authority, deciding who owns each kind, approval, replacing one section, and preparing and landing a confirmed document are described in [Writing, approving and publishing documents](writing-and-publishing-documents.md), the part description filed beside this one. That part checks each write and then records it through the store described here.

This part does four things:

- Reads every document in the configured folders, to any depth, into one set, then the overview's one file and the folders of docs/history named after those homes, so a retired document's id still resolves. Each folder's index file is skipped, and so is any folder named as excluded, such as the invariants folder, which keeps a form of its own. An overview anywhere but its file, another kind at that file, and a document in the history folder that has not stopped applying are each refused from the set.
- Records a creation, revision, supersession or retirement of a document once the write has been checked, and records approvals in the header. Retiring moves the file into the history folder, clears its covered code, checked commit and parent, and records the reason as its changed line; it is refused while any Markdown file outside docs/history links to the document, naming each.
- Reports what is wrong between documents: a document named upstream that does not exist, a document nothing connects back to the brief, and a revision recorded under a role that does not own the document.
- Checks the document tree, as [the documents pass design](../designs/documents-pass.md) sets it out in decisions 12 to 14. Every active document outside docs/history, invariants left out, is held to these rules: it names exactly one parent that exists, and the overview names none; parents never run in a loop; every document is reachable from the overview; each parent links to each of its children; the text below the header is within its level's limit; a document covers only code inside what its parent covers, unless its parent is the overview or it is a guide, whose covers choose which guides are read again after a landing rather than which part a file belongs to; no code file is covered by two part descriptions, where of the entries matching a file a file beats a pattern, a pattern beats a folder and a deeper folder beats a shallower one (`internal/artifact/covers.go`); no file in docs/history is ever edited or deleted; and the `Part of:` line matches the chain of parents. `yoyo document tree` prints the tree from the overview, or from the document named, with each document's level, size against its limit, built value and state, then the documents not placed yet and what the check found.

## Rules that must hold

1. One id names one document. The file name is the id; a file whose header names another id is not read; two files claiming one id are both left out of the set; a creation over an id that already answers is refused.
2. Revisions only go forward. `revision` counts every revision from zero and each write raises it; no write removes or rewrites what an earlier revision or approval recorded, which stays in the file's Git history. An approval names the number of the revision it was given for, each approval names a later revision than the one before it, and one revision is approved once. An approval that names a revision the document does not have is a problem with the document, not an approval.
3. Every read and write stays inside the repository. Configured folders are resolved inside it, symbolic links are not followed out of it, and writes go through the confined repository writer.
4. A part description has six sections in a fixed order and at most 16 KiB below its header. It is checked when created, when revised and when loaded; one that breaks the shape is left out of the set. A developer correcting one may change every section but this one, and the reviewer, not this code, holds that line.
5. Broken relationships are reported, never refused. The brief, decision records and part descriptions need not trace to the brief.
6. Limits: a file at most 512 KiB; a written body at most 128 KiB; one document per reply; a reason at most 1 KiB; a title at most 200 bytes; at most 20 documents upstream; at most 50 covered paths of 512 bytes; at most 10 work items answered; at most 8 waiting documents and 4 held per role.
7. The tree check fails `make test` only on what is ready to hold. The history rule fails from the start. Every other tree rule is reported and fails nothing while the overview is missing or any document names no parent, and fails from the landing that places the last one. Three stay reported only even then: a parent missing its link down to a child, because a new document and that link land separately; a `Part of:` line that does not match its chain, which the harness mends itself; and the count of code files no part description covers. `yoyo artifact check`, which a document landing runs, also only reports a code file covered by two part descriptions, because a code change can break that rule.

## What it connects to

- The writing and publishing part, which checks each write, decides ownership and approval, and lands confirmed documents, recording every write through this store.
- The confined repository writer.
- The document check folder beside this part, and the status and staleness reports, which read the set.
- The invariants, written through this folder but kept in their own form in their own folder.
- The link check, `internal/doclink`, which the tree check uses to read which documents a parent links to, and which holds every link outside docs/history to resolve.
- Git, read through `internal/doccoverage`, for the files the tree check counts as code and for every change made under docs/history.
- The designs filed under this part: [the artifact contract](../designs/artifact-contract.md), the shape and identity every document carries; [design document upkeep](../designs/design-document-upkeep.md), covered code, part descriptions and the check after each landing; and [a document tree for every project](../designs/document-tree-for-every-project.md), how a project's tree is built and held.
- The decision records filed under this part: [design rulings land before closing](../decisions/design-rulings-land-before-closing.md); [directory indexes and stray identity](../decisions/index-and-stray-identity-governance.md); [Markdown as the source of truth](../decisions/markdown-source-of-truth.md); [one safe write proving containment](../decisions/safe-write-physical-containment.md); [staleness is worked out, never marked](../decisions/staleness-is-derived-not-marked.md); and [who approves a change to intent](../decisions/who-approves-a-change-to-intent.md).

## Where its code is

The store and its checks are in the documents folder, `internal/artifact`; the tree check is in `internal/doctree`. The parts described here are:

- the store: reading the set, creating, revising and ending a document, and rendering its header in the short form (`store.go`);
- the built field, what a short header keeps of the revisions and approvals and how it is worked out, the `Part of:` line under the title, and telling a placement from an amendment (`built.go`, `header.go`, `partof.go`, `placement.go`);
- the size line each editor gets with a document (`size.go`);
- the checks of what documents name upstream;
- the shape of a part description;
- the guide kind: filed in the guides folder or a folder inside it, owned by the architect, confirmed under the designs approval setting, supporting nothing, and kept out of the documents a work item's done-condition may not name for a developer run (that last part is in `internal/protectedpath`);
- the overview kind: its one file, the refusals of an overview filed elsewhere, the parent a new document names once it exists, the starting page setup writes, and where the files of the set are listed (`overview.go`); its approval is described in the writing and publishing part;
- the history folder and retiring into it, with the refusal while files link to the document (`history.go`); the files linking to a document are found by `doclink.LinkingDocuments` in `internal/doclink`, which also leaves the links inside docs/history unchecked;
- the tree check: building the tree from the set, each document's level and its limit, the rules and which of them fail (`internal/doctree/doctree.go`), and the history rule read from Git (`internal/doctree/history.go`). The commands, `yoyo document tree`, which prints the tree, and `yoyo artifact check`, which runs the check for any project, and the test over this repository are in `internal/cli` (`documenttree.go`, `artifact_check_tree.go`, `document_tree_repository_test.go`).

The write action, ownership, approval, publication and section replacement (`write.go`, `ownership.go`, `approval.go`, `publication.go`, `section.go`) are described in the writing and publishing part. The same folder also holds code neither description yet covers: revisions that only give goals identifiers, rewordings marked consistent with intent, writing an invariant, and linked revisions. A developer changing any of those reads the code first, and adds what it does to the part that covers it in the same change.

## How to test it

Run the project's Go tests for the documents folder and for `internal/doctree`. The overview's tests are in `overview_test.go` and retiring's in `history_test.go`. The tree check over this repository's own documents is `internal/cli/document_tree_repository_test.go`, which `make test` runs. A change to ownership, approval or publication is tested as the writing and publishing part says.

## Known traps

- **A part description's limit leaves the header out**, because a header in the long form grows with every amendment.
- **Revision numbers are not slice positions.** A document read from a short header carries that header as its base and holds no revisions of its own; revisions and approvals recorded on it are held after the base. Read numbers and lines through `RevisionNumber`, `RevisionAt`, `LatestRevision`, `ChangedRevision`, `AmendedRevision` and `Summary`, never `len(Revisions)`.
- **The since line, not the revisions held, decides the approval state.** A short header keeps the count of revisions since its approval that moved what was approved, worked out by the store as it records each revision, so an identity revision, a placement or a delegated rewording that only Git still holds never reads as an amendment. Work the count out in `header.go`'s fold and nowhere else.
- **A document missing built is due.** The list of documents due puts every design, specification, decision, part description and guide without `built` at needs review, saying "built not stated", until its owner writes it or the weekly header landing writes the value an upkeep turn found. It comes after every document due for another reason, oldest last change first (`DueInOrder` in `internal/doccheck/upkeep.go`).
- **A revision recorded under the wrong role keeps loading.** It is reported every time the set loads rather than refused, because refusing would drop the document and everything that names it. The report reads only what the header holds: every entry of a long header, and the changed line of a short one. So it lasts until the owner's next write, which leaves a short header with the owner on its changed line; the crossing itself stays in the file's Git history.
- **One unreadable file never hides the rest.** A file that is not a usable document is reported beside a set that still loads; a failure to read the folder at all stops the load, because an empty set would look like a repository with nothing written.
- **A guide that names something it supports is refused**, and so is a `built` value other than the three (`proposed`, `partly built`, `built`; `history` is not one), or `built` on the brief, goals, non-goals or rules. Guides are not one of the protected folders, so a developer's change may touch them, and the landing route takes a change wholly inside the guides folder as a document landing.
- **Unknown header keys are refused**, so a mistyped field fails visibly. A byte order mark before the header is allowed.
- **The history folder's name for a kind is the name of its home**, so a guide in a folder inside `docs/guides` moves to docs/history/guides and a goals document under `docs/product/goals` to docs/history/product. Only those folders are read as documents; anything else in docs/history is not.
- **A level comes from the kind first, then the depth.** The overview is level 0 with 12 KiB; a part description and the brief, goals, non-goals and rules are level 1 with 16 KiB, wherever they sit; any other document is its depth under the overview, at least 2, with 60 KiB. A header naming two parents is refused by the loader, and the tree check names that file too, so the reason is visible.
- **The history rule cannot always tell.** On a checkout made without its whole history that lacks the commit which created docs/history, the committed edits are not read, and the check says so rather than passing them as none; uncommitted edits are still read. The merge queue's checks run with the whole history, so every landing is held to it.