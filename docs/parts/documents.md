---
id: documents
kind: part
title: 'Documents: how the harness keeps, checks, approves and publishes them'
supports:
    - design-document-upkeep
covers:
    - internal/artifact
checked_at: 8ea62381681422bb1318184671d71fbf6b1b8829
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-07T08:14:31.988126Z
    reason: 'Short headers and the placement record (yoyodyne-ill2) are on main at 8ea62381. This trims the part from about 16 KB to about 13.5 KB below its header, so later revisions have room under the 16 KiB limit. The opening no longer restates the header fields: rule 3 now lists them, and rule 4 names placements beside identity revisions as revisions that move neither the changed line nor the count since approval. The since trap is folded into rule 4, and a new trap says an unchanged resend is recorded as a placement today (store.go), as the documents pass design''s decision 4 says until its follow-up lands. Read against internal/artifact at c21071ca.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-07T08:14:31.988126Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5306, for document-5306.1 under the automatic approval policy
---
# Documents: how the harness keeps, checks, approves and publishes them

## What the part does

The product's governed documents are Markdown files in the folders the project configures: the brief, the goals and the documents saying where the goals stop, the operating rules, the designs, specifications, decision records and part descriptions, the guides in `docs/guides`, written for a person using or running the product, and the overview, the one document at docs/overview.md at the top of the document tree. A document that stopped applying is retired into docs/history, under the folder named after the home it was filed in, where it is kept and never edited. Each opens with a header in YAML naming its id, kind, title, the documents upstream of it, the code it covers, the commit it was last checked against, how much of it is built, the document it sits under, its status, and a short account of its revisions and approvals, which rules 3 and 4 describe. A design, specification, decision, part description or guide carries `built`, one of proposed, partly built or built. `parent` names the one existing document this one sits under, and every write puts a `Part of:` line under the title naming the chain of parent ids from the top. A revision that leaves `built` or `parent` out keeps it. This part is the only code that reads that header and the only code that writes a document under a role's authority.

It does five things:

- Reads every document in the configured folders, to any depth, into one set, then the overview's one file and the folders of docs/history named after those homes, so a retired document's id still resolves. Each folder's index file is skipped, and so is any folder named as excluded, such as the invariants folder, which keeps a form of its own. An overview anywhere but its file, another kind at that file, and a document in the history folder that has not stopped applying are each refused from the set.
- Creates, revises, supersedes and retires a document for the role that owns its kind, and records the operator's approval of a document as it stands. Retiring moves the file into the history folder, clears its covered code, checked commit and parent, and records the reason as its changed line; it is refused while any Markdown file outside docs/history links to the document, naming each.
- Turns the document block a role writes in a conversation into a checked write: a creation, a revision, or a retire. It refuses what the role may not write, builds the header itself, and records confirmation under the project's approval settings. The overview's first version waits on the operator whatever the designs setting says; its later revisions follow that setting.
- Prepares a confirmed or approved document as the exact file a reviewed run lands, without writing into the main checkout. A retire is prepared as the file in the history folder, bound to the file it moves from, which the run removes in the same change.
- Reports what is wrong between documents: a document named upstream that does not exist, a document nothing connects back to the brief, and a revision recorded under a role that does not own the document.

## Rules that must hold

1. Who may write a kind is decided in code. The brief, the goals, the documents bounding the goals and the operating rules belong to the Lead Product Manager's capability; designs, specifications, decision records, part descriptions and guides to the architect's; invariants to the capability for invariants. The owner is read from the registry of which role holds which capability, and a kind whose capability is held by no role or by more than one has no owner. Every create, revision and ending goes through the one authorization check. Recording the operator's approval does not, because the operator is not one of the roles.
2. One id names one document. The file name is the id; a file whose header names another id is not read; two files claiming one id are both left out of the set; a creation over an id that already answers is refused.
3. Revisions only go forward. Every write produces the short header: `revision`, the latest revision's number counting from zero, which each write raises; `changed`, the latest revision that said something, with who made it, when, why and, for the brief and goals, the intent; `amended`, the latest amendment, supersession or retirement where that is not the changed one; `approved`, the latest approval with the revision it names; and `since`, under rule 4. No write removes or rewrites what an earlier revision or approval recorded; earlier ones stay in the file's Git history. A header in the older long form, listing every revision and approval, still reads, and the next write of that document shortens it. An approval names the number of the revision it was given for, each approval names a later revision than the one before it, and one revision is approved once. An approval naming a revision the document does not have is a problem with the document, not an approval.
4. A document is unapproved, approved as it stands, or amended since it was approved, and this is read from `approved` and `since`: no `approved` line is unapproved, `since` at zero is approved as it stands, and anything else is amended. The store works out `since` as it records each revision, in `header.go`'s fold and nowhere else. Two kinds of revision say nothing new: one that only gives goals their identifiers, and a placement, whose text below the header is what it was apart from the `Part of:` line and whose header differs only in `parent`, `built` and its form. Neither replaces `changed` or `amended`, and neither raises `since`, so placing a document never makes what names it read as out of date. The store decides a placement itself from what it is about to write, whatever the write was called (`placement.go`). Rewordings the Lead Product Manager recorded as consistent with intent replace `changed` but do not raise `since`; for a document stating goals, a rewording is left out of the count only where the document stood approved before it. The stale report reads `changed` and `amended`, and says where an older amendment's reason is.
5. Three approvers exist: the operator; the harness, only under a named approval setting for designs, goals or the brief; and the Lead Product Manager, only for her own change marked consistent with intent whose reason opens with the work item that directed it. A document of the product's intent, meaning any of those four kinds or anything filed in the specification folder, is never confirmed by an automatic setting. Creating the goals or the brief, adding or removing a goal, and revising a goals document that was not approved as it stood are the operator's however they are marked.
6. A write is refused before anybody is asked about it wherever the answer cannot change: its shape, the role's authority, a new document filed anywhere but its own kind's folder (being inside some document folder is not enough, and a store not told where kinds are filed refuses), an id already taken, reviving a superseded or retired document, and a section heading the document lacks or has twice. The store repeats these checks when it writes.
7. A confirmed document never becomes an uncommitted change in the main checkout. It is prepared as the file a reviewed run lands, carrying a digest of the file it replaces, so a file changed underneath it is caught. The run sets the checked commit, only for a document that covers code, and the landed copy is compared with the confirmed one allowing that difference alone. Approval from the command line writes into the checkout only where no reviewed run can carry it: no reviewer configured, or intent kept in a companion repository.
8. Every read and write stays inside the repository. Configured folders are resolved inside it, symbolic links are not followed out of it, and writes go through the confined repository writer.
9. A part description has six sections in a fixed order and at most 16 KiB below its header. It is checked when created, when revised and when loaded; one that breaks the shape is left out of the set. A developer correcting one may change every section but this one, and the reviewer, not this code, holds that line.
10. Broken relationships are reported, never refused. The brief, decision records and part descriptions need not trace to the brief.
11. Limits: a file at most 512 KiB; a written body at most 128 KiB; one document per reply; a reason at most 1 KiB; a title at most 200 bytes; at most 20 documents upstream; at most 50 covered paths of 512 bytes; at most 10 work items answered; at most 8 waiting documents and 4 held per role.

## What it connects to

- Role conversations and passes, whose document block is decoded and checked here, and whose answered work items receive the document in their notes.
- The registry of which role holds which capability, which decides ownership.
- The publishing runs, the configured checks and the reviewer, which land a prepared document.
- The register of terms, whose check reads a document's body for coined words before it is recorded.
- The confined repository writer.
- The document check folder beside this part, and the status and staleness reports, which read the set.
- The invariants, written through this folder but kept in their own form in their own folder.

## Where its code is

All of it is in the documents folder, `internal/artifact`. The parts described here are:

- the store: reading the set, creating, revising and ending a document, and rendering its header in the short form (`store.go`);
- the built field, what a short header keeps of the revisions and approvals and how it is worked out, the `Part of:` line under the title, and telling a placement from an amendment (`built.go`, `header.go`, `partof.go`, `placement.go`);
- the write action a role sends from a conversation, and the checks run on it before anybody is asked;
- approval and the approval settings;
- ownership;
- publication: preparing the confirmed file, setting the checked commit, and comparing what landed;
- replacing one section of a document;
- the checks of what documents name upstream;
- the shape of a part description;
- the guide kind: filed in the guides folder or a folder inside it, owned by the architect, confirmed under the designs approval setting, supporting nothing, and kept out of the documents a work item's done-condition may not name for a developer run (that last part is in `internal/protectedpath`);
- the overview kind: its one file, the refusals of an overview filed elsewhere, and where the files of the set are listed (`overview.go`); its approval is in `publication.go`;
- the history folder and retiring into it, with the refusal while files link to the document (`history.go`); the files linking to a document are found by `doclink.LinkingDocuments` in `internal/doclink`, which also leaves the links inside docs/history unchecked;
- landing a retire, which removes the file it moves from and writes the history copy in one change: `moveDocument` and `gateDocument` in `internal/orchestrator/documentpublication.go`.

The same folder also holds code this description does not yet cover: revisions that only give goals identifiers, rewordings marked consistent with intent, writing an invariant, and linked revisions. A developer changing any of those reads the code first, and adds what it does here in the same change.

## How to test it

Run the project's Go tests for the documents folder. A change to ownership, approval or publication needs a test that a role without the capability is refused before anything is written, and that a document of the product's intent is never confirmed by an automatic setting. The overview's tests are in `overview_test.go`, retiring's in `history_test.go`, and placements' in `placement_test.go`, with `internal/staleness/placement_test.go` showing that a placed document leaves what names it current; a retire landing through a reviewed run is tested in the orchestrator folder (`TestARetireFromConversationMovesTheDocumentIntoTheHistoryFolderThroughIndependentReview`).

## Known traps

- **A creation that was already copied in by hand.** It is confirmed only where the file on disk has the same kind, title, folder, upstream documents and body, and is then recorded as a revision of that copy; anything different goes back to its owner.
- **A section revision depends on the file it was cut into.** The rest of the document is read as the checkout holds it, and the digest of that file binds the result, so a document changed underneath is caught like any other.
- **Headings inside code fences are not headings.** A section replacement may not carry a heading at its own level or above, because it would end the section partway through.
- **A part description's limit leaves the header out**, because a header in the long form grows with every amendment.
- **Revision numbers are not slice positions.** A document read from a short header carries that header as its base and holds no revisions of its own; revisions and approvals recorded on it are held after the base. Read numbers and lines through `RevisionNumber`, `RevisionAt`, `LatestRevision`, `ChangedRevision`, `AmendedRevision` and `Summary`, never `len(Revisions)`.
- **Sending a document again unchanged is recorded as a placement today.** It passes the placement test in `store.go`, so it does not replace `changed` and does not clear the document from the stale report. The documents pass design, decision 4, makes it an ordinary revision in a follow-up; until that lands, an owner who read what changed upstream and found nothing to change has no write that records it.
- **A document missing built is due.** The list of documents due puts every design, specification, decision, part description and guide without `built` at needs review, saying "built not stated", until its owner writes it.
- **A revision recorded under the wrong role keeps loading.** It is reported every time the set loads rather than refused, because refusing would drop the document and everything that names it. The report reads only what the header holds: every entry of a long header, and the changed line of a short one. So it lasts until the owner's next write; the crossing itself stays in the file's Git history.
- **One unreadable file never hides the rest.** A file that is not a usable document is reported beside a set that still loads; a failure to read the folder at all stops the load, because an empty set would look like a repository with nothing written.
- **A guide that names something it supports is refused**, and so is a `built` value other than the three (`history` is not one), or `built` on the brief, goals, non-goals or rules. Guides are not one of the protected folders, so a developer's change may touch them, and the landing route takes a change wholly inside the guides folder as a document landing.
- **Unknown header keys are refused**, so a mistyped field fails visibly. A byte order mark before the header is allowed.
- **A retire changes two files.** Its confirmed copy carries `From`, the file it moves from; `Before` is that file's digest, `Source` names it, and `Changes` lists both paths, which the protected-path grant and the publishing run's check of what changed both use. A retire is governed by the approval setting of the home it moves from, so ending a goals document is the operator's.
- **The history folder's name for a kind is the name of its home**, so a guide in a folder inside `docs/guides` moves to docs/history/guides and a goals document under `docs/product/goals` to docs/history/product. Only those folders are read as documents; anything else in docs/history is not.
- **The checked commit is the commit the publishing run started from.** A landing between that start and the merge makes the document look behind the code, which is the safe way to be wrong. Emptying the covered paths clears the checked commit too.
- **An approval written into the checkout leaves it dirty**, and every run over that checkout refuses to start until the operator commits it, which is why the harness says so when it writes one.