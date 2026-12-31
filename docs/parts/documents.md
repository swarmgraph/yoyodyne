---
id: documents
kind: part
title: 'Documents: how the harness keeps, checks, approves and publishes them'
supports:
    - design-document-upkeep
covers:
    - internal/artifact
checked_at: 87eb52385efed518bc7cfc4770d737be55b7b28a
built: built
parent: overview
passages:
    - id: p16.1
      at: rules-that-must-hold/1
      words: One id names one document. The file name
      changed: 16
    - id: p16.2
      at: rules-that-must-hold/2
      words: Revisions only go forward. revision counts every revision
      changed: 16
    - id: p16.3
      at: rules-that-must-hold/3
      words: Every read and write stays inside the repository.
      changed: 16
    - id: p16.4
      at: rules-that-must-hold/4
      words: A part description has six sections in a
      changed: 16
    - id: p16.5
      at: rules-that-must-hold/5
      words: Broken relationships are reported, never refused. The brief,
      changed: 16
    - id: p16.6
      at: rules-that-must-hold/6
      words: 'Limits: a file at most 512 KiB; a'
      changed: 19
evidence:
    - name: a header naming another id is not read
      passage: p16.1
      kind: check
      names: test
      test: TestAnIdThatDisagreesWithItsFileNameIsRefused
    - name: two files claiming one id are both left out
      passage: p16.1
      kind: check
      names: test
      test: TestOneIdClaimedTwiceRefusesEveryClaimant
    - name: a creation over an id that already answers is refused
      passage: p16.1
      kind: check
      names: test
      test: TestCheckWriteResolvesARevisionsOwnerBeforeAnybodyIsAskedAboutIt
    - name: each write raises the revision number
      passage: p16.2
      kind: check
      names: test
      test: TestTheOwningRoleRecordsTheWholeLifecycle
    - name: an approval names the revision it was given for
      passage: p16.2
      kind: check
      names: test
      test: TestApprovalIsRecordedAgainstTheRevisionItWasGivenFor
    - name: one revision is approved once
      passage: p16.2
      kind: check
      names: test
      test: TestAnApprovalThatWouldRecordNothingIsRefused
    - name: an approval of a revision the document lacks is a problem
      passage: p16.2
      kind: check
      names: test
      test: TestAnApprovalThatNamesNoRevisionIsRefusedWithTheDocument
    - name: earlier revisions stay in Git history and approvals go forward
      passage: p16.2
      kind: judgment
      names: 'No test reads Git history. Look at write in internal/artifact/store.go and Retire in history.go: each changes only the document''s file in the checkout, and nothing in internal/artifact rewrites a commit, so what an earlier header recorded stays in the file''s history. Look also at approvalProblems in approval.go, which refuses an approval naming a revision no later than the one approved before it; the test covers the same revision named twice, not an earlier one.'
    - name: writes stay inside the repository
      passage: p16.3
      kind: check
      names: test
      test: TestTheArtifactWriterIsConfinedToTheRepository
    - name: reads stay inside the repository
      passage: p16.3
      kind: check
      names: test
      test: TestTheArtifactReaderIsConfinedToTheRepository
    - name: a configured folder outside the repository is refused
      passage: p16.3
      kind: check
      names: test
      test: TestAHomeOutsideTheRepositoryIsRefused
    - name: every write and removal uses the confined writer
      passage: p16.3
      kind: judgment
      names: 'The writer test drives a creation only. Look at write in internal/artifact/store.go and Retire in history.go: every file written or removed goes through internal/repowrite. Look also at each os.ReadFile in internal/artifact outside its tests: the path it reads comes from the loaded set or was resolved inside the repository first.'
    - name: a part description with its six sections loads
      passage: p16.4
      kind: check
      names: test
      test: TestAPartDescriptionWithItsSixSectionsLoads
    - name: a part of the wrong shape or too large is left out
      passage: p16.4
      kind: check
      names: test
      test: TestAPartDescriptionMissingASectionOrTooLargeIsRefused
    - name: a part missing a section is refused when created or revised
      passage: p16.4
      kind: check
      names: test
      test: TestWritingAPartDescriptionHoldsItToItsSections
    - name: the size leaves the header out and the reviewer holds the rules section
      passage: p16.4
      kind: judgment
      names: 'PartProblems in internal/artifact/part.go measures the text below the header, and checkBody runs it on a creation and a revision, where no test tries a part that is too large. No code here stops a developer changing the section on rules that must hold: the reviewer''s instructions say that such a change is refused.'
    - name: a document upstream that does not exist is reported and the document loads
      passage: p16.5
      kind: check
      names: test
      test: TestAReferenceThatResolvesToNothingIsReportedWithBothEndsNamed
    - name: a document that does not reach the brief is reported and still loads
      passage: p16.5
      kind: check
      names: test
      test: TestAnArtifactNothingConnectsToTheBriefIsAnOrphan
    - name: a revision by a role that does not own the document is reported
      passage: p16.5
      kind: check
      names: test
      test: TestARevisionByARoleThatDoesNotOwnTheArtifactIsReported
    - name: a part description naming nothing upstream is not reported
      passage: p16.5
      kind: check
      names: test
      test: TestAPartDescriptionWithItsSixSectionsLoads
    - name: a written body is at most 128 KiB
      passage: p16.6
      kind: check
      names: test
      test: TestAWholeDocumentOf128KiBIsTakenFromAReply
    - name: one document per reply
      passage: p16.6
      kind: check
      names: test
      test: TestDecodeWritesRefusesWhatTheOperatorWouldNotBeApproving
    - name: a write that would make a file over 512 KiB is refused
      passage: p16.6
      kind: check
      names: test
      test: TestOutcomesCountTowardTheFileLimit
    - name: at most 50 open edits
      passage: p16.6
      kind: check
      names: test
      test: TestADocumentHoldsAtMostFiftyOpenEdits
    - name: at most a thousand outcomes in a revision and a thousand settled edits kept
      passage: p16.6
      kind: check
      names: test
      test: TestOutcomesAndSettledHoldAtMostAThousand
    - name: at most 50 answers and 50 lines on what follows in one impact
      passage: p16.6
      kind: check
      names: test
      test: TestAnUnusableImpactIsRefused
    - name: at most 100 evidence entries and 10 for one passage
      passage: p16.6
      kind: check
      names: test
      test: TestEvidenceAHeaderMayNotCarryIsRefused
    - name: a record keeps at most 16 waiting documents and 4 held
      passage: p16.6
      kind: check
      names: test
      test: TestConversationBoundsHeldDocumentsApart
    - name: which waiting documents take one of the 8 places
      passage: p16.6
      kind: check
      names: test
      test: TestCountWaitingSortsDocumentsByWhatTheyWaitOn
    - name: the limits with no entry of their own
      passage: p16.6
      kind: judgment
      names: 'Compare each with the code in internal/artifact. artifact.go: reason 1 KiB; title 200 bytes; 20 upstream; 50 covered paths of 512 bytes; in the header''s passages, 500 entries, ids like p12.3, addresses of 1 to 512 bytes, first words of 512 bytes. outcomes.go: what an outcome or settled edit names, 1 KiB. impact.go: 1,000 changed passages, each text 1 KiB, each name 512 bytes. evidence.go: each text 1 KiB. passagematch.go: 500 passages named in a write, each address 512 bytes. write.go: 10 work items answered; the numbers 8 and 4. store.go: a file over 512 KiB is not read. In internal/runstate: a new document is counted where it is added, and one the merge queue hands back counts again.'
status: active
revision: 20
changed:
    action: amended
    by: architect
    at: 2026-12-30T22:48:05.15975Z
    reason: 'Names the evidence for the six rules of the Documents part (yoyodyne-tj34j asks for the limits rule; the other five are named in the same change). The same entries were approved by the reviewer in run-69189f3e3a77bec23217efaa967eda4f and handed back by the merge queue only because the weekly header update had changed this file''s header. The code they name was compared between 1ffa263dc and 87eb52385: no limit and none of the named tests changed. No text changes. No test was run.'
approved:
    policy: approvals.designs
    revision: 20
    by: harness
    at: 2026-12-30T22:48:05.15975Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 191, for document-191.1 under the automatic approval policy
---
# Documents: how the harness keeps, checks, approves and publishes them

Part of: overview

## What the part does

The product's governed documents are Markdown files in the folders the project configures: the brief, the goals and the documents saying where the goals stop, the operating rules, the designs, specifications, decision records and part descriptions, the guides in `docs/guides`, written for a person using or running the product, and the overview at docs/overview.md, the top of the document tree. A document that stopped applying is retired into docs/history, under the folder named after its home, and is never edited there. Each opens with a header in YAML naming its id, kind, title, the documents upstream of it, the code it covers, the commit it was last checked against, `built`, `parent`, the `passages` the harness alone writes, `open_edits` and `settled` (the edits to agreed passages with no outcome yet and the ones settled since; the `outcomes` on a `changed` line say what became of that revision's edits and leave with the line; `outcomes.go`; its `impact` is the writer's account of what those edits affect, required of a revision that changes an agreed passage in more than wording; `impact.go`), its status, and the short record of its revisions: `revision`, `changed`, `amended`, `approved` and `since`, whose meanings [the artifact contract](../designs/artifact-contract.md) and [document identity](../guides/documents/document-identity.md) set out. A header in the older long form still reads, and the next write shortens it. `built` is one of proposed, partly built or built, and is carried by designs, specifications, decisions, part descriptions and guides; a revision that leaves out `built` or `parent` keeps it, and every write puts a `Part of:` line under the title naming the chain of parent ids from the top. A revision that moves only `parent` or `built`, whose text below the header is unchanged apart from the `Part of:` line, is recorded as a placement: it raises `revision` but leaves `changed` and `amended` as they were and does not count in `since`, so placing a document never makes what names it read as out of date. The store decides this itself, whatever the write was called. A document sent again with nothing changed is an ordinary revision: it replaces `changed`, which is how an owner records finding nothing to change, and clears the document from the stale report. This part is the only code that reads that header and keeps it.

Writing, approving and landing a document are described in [Writing, approving and publishing documents](writing-and-publishing-documents.md), the part description filed beside this one, which checks each write and then records it through the store described here.

This part does three things:

- Reads every document in the configured folders, to any depth, into one set, then the overview's one file and the folders of docs/history named after those homes, so a retired document's id still resolves. Each folder's index file is skipped, and so is any folder named as excluded, such as the invariants folder, which keeps a form of its own. An overview anywhere but its file, another kind at that file, and a document in the history folder that has not stopped applying are each refused from the set.
- Records a creation, revision, supersession or retirement of a document once the write has been checked, and records approvals in the header. Retiring moves the file into the history folder, clears its covered code, checked commit and parent, and records the reason as its changed line; it is refused while any Markdown file outside docs/history links to the document, naming each.
- Reports what is wrong between documents: a document named upstream that does not exist, a document nothing connects back to the brief, and a revision recorded under a role that does not own the document.

The tree check, which holds every document to its place under the overview, reads this set but is not part of it: it is described in [the tree check and the link check](tree-and-link-checks.md), the part description filed beside this one, and its code is in `internal/doctree`.

## Rules that must hold

1. One id names one document. The file name is the id; a file whose header names another id is not read; two files claiming one id are both left out of the set; a creation over an id that already answers is refused.
2. Revisions only go forward. `revision` counts every revision from zero and each write raises it; no write removes or rewrites what an earlier revision or approval recorded, which stays in the file's Git history. An approval names the number of the revision it was given for, each approval names a later revision than the one before it, and one revision is approved once. An approval that names a revision the document does not have is a problem with the document, not an approval.
3. Every read and write stays inside the repository. Configured folders are resolved inside it, symbolic links are not followed out of it, and writes go through the confined repository writer.
4. A part description has six sections in a fixed order and at most 16 KiB below its header. It is checked when created, when revised and when loaded; one that breaks the shape is left out of the set. A developer correcting one may change every section but this one, and the reviewer, not this code, holds that line.
5. Broken relationships are reported, never refused. The brief, decision records and part descriptions need not trace to the brief.
6. Limits: a file at most 512 KiB; a written body at most 128 KiB; one document per reply; a reason at most 1 KiB; a title at most 200 bytes; at most 20 documents upstream; at most 50 covered paths of 512 bytes; at most 500 entries in the header's `passages` field, each with an id of the form p12.3, an address of 1 to 512 bytes and first words of at most 512 bytes (`passageEntryProblems` in `passages.go`); at most 50 entries in `open_edits`, and at most 1,000 in `settled` and in the `outcomes` of one revision, where what one of those entries names is at most 1 KiB (`outcomeProblems` and `editProblems` in `outcomes.go`); in one `impact`, at most 1,000 changed passages, 50 answers in all and 50 lines on what follows, each text at most 1 KiB and each name at most 512 bytes (`Problems` in `impact.go`); at most 100 entries in `evidence`, 10 for one passage, each text at most 1 KiB (`evidenceProblems` in `evidence.go`); at most 500 passages named in a write's `passages` field, each address at most 512 bytes (`passageClaimProblems` in `passagematch.go`); at most 10 work items answered; at most 8 waiting documents and 4 held per role. A document whose run has passed its checks and the independent review and waits only in a merge queue takes no waiting place. A document that waits only because epic mode will not publish it takes a place from every new document except one that answers an item of an open epic. A conversation's record keeps at most 16 waiting documents, whatever each waits on, and a document the merge queue hands back counts again. This part holds the numbers 8 and 4; the counting is done with the conversation's record, in `internal/runstate`, where a new document is added.

## What it connects to

- The writing and publishing part, which records every write through this store.
- The confined repository writer.
- The document check folder beside this part, the tree check in `internal/doctree`, and the status and staleness reports, which read the set.
- The invariants, written through this folder but kept in their own form in their own folder.
- The link check, `internal/doclink`, which finds the files linking to a document before it is retired.
- The designs filed under this part: [the artifact contract](../designs/artifact-contract.md), the shape and identity every document carries; [design document upkeep](../designs/design-document-upkeep.md), covered code, part descriptions and the check after each landing; [a document tree for every project](../designs/document-tree-for-every-project.md), how a project's tree is built and held; [sending a waiting document without waiting for its writer's next turn](../designs/confirming-waiting-documents.md), how a confirmed document is sent as soon as a waiting place frees; and [one pass over the whole document set](../designs/documents-pass.md), guides under the check, short headers, the built field and one design per subject.
- The decision records filed under this part: [design rulings land before closing](../decisions/design-rulings-land-before-closing.md); [directory indexes and stray identity](../decisions/index-and-stray-identity-governance.md); [Markdown as the source of truth](../decisions/markdown-source-of-truth.md); [one safe write proving containment](../decisions/safe-write-physical-containment.md); [staleness is worked out, never marked](../decisions/staleness-is-derived-not-marked.md); and [who approves a change to intent](../decisions/who-approves-a-change-to-intent.md).
- The guides filed under this part, for an operator: [keeping documents true of the code](../guides/documents/keeping-documents-true.md), what a document covers, how one the code has moved past is noticed, retiring, and the tree check; [document identity](../guides/documents/document-identity.md); [writing a document](../guides/documents/writing-a-document.md); and [goals and staleness](../guides/documents/goals-and-staleness.md).

## Where its code is

The store and its checks are in the documents folder, `internal/artifact`. The parts described here are:

- the store: reading the set, creating, revising and ending a document, and rendering its header in the short form (`store.go`);
- the built field, what a short header keeps of the revisions and approvals and how it is worked out, the `Part of:` line under the title, and telling a placement from an amendment (`built.go`, `header.go`, `partof.go`, `placement.go`);
- the size line each editor gets with a document (`size.go`);
- the evidence named for agreed passages, and changes to it (`evidence.go`);
- a document's passages, the paragraphs and list entries the dashboard's page draws, each addressed by its heading and place and said to be agreed or not, read by block rules that follow the page's Markdown library (`passages.go`, `markdown.go`); and the identity each agreed passage keeps in the header's `passages` field, matched when a revision of the text is recorded and kept as read on a revision carrying no text, a retire and the folding of the header (`passagematch.go`: `MatchPassages`, `WithIdentities`);
- which of a part description's covered entries decides for a file: a file beats a pattern, a pattern beats a folder, and a deeper folder beats a shallower one (`covers.go`);
- the checks of what documents name upstream;
- the shape of a part description;
- the check of the text below a document's header against its kind (`bodycheck.go`): `checkBody` runs the part description's shape check and whatever check the package that reads a kind registered with `RegisterBodyCheck`, and it runs on a creation, a revision, a revision that only gives goals identifiers (`identity.go`), and the checks in `Store.CheckWrite` before anybody is asked. The goal package, `internal/goal`, registers `CheckDocument` for the goals kind, which refuses a goal with no identity whose words run over 400 bytes, because work could not name it. It is registered from there because the goal package reads goals documents and imports this folder, so this folder cannot call it directly; a program that writes goals documents without including the goal package skips the check, and the goal package's test of a refused write is what notices;
- the guide kind: filed in the guides folder or a folder inside it, owned by the architect, confirmed under the designs approval setting, supporting nothing, and kept out of the documents a work item's done-condition may not name for a developer run (that last part is in `internal/protectedpath`);
- the overview kind: its one file, the refusals of an overview filed elsewhere, the parent a new document names once it exists, the starting page setup writes, and where the files of the set are listed (`overview.go`); its approval is described in the writing and publishing part;
- the history folder and retiring into it, with the refusal while files link to the document (`history.go`); the files linking to a document are found by `doclink.LinkingDocuments` in `internal/doclink`, which also leaves the links inside docs/history unchecked.

The write action, ownership, approval, publication and section replacement (`write.go`, `ownership.go`, `approval.go`, `publication.go`, `section.go`) are described in the writing and publishing part. The same folder also holds code neither description yet covers: revisions that only give goals identifiers, rewordings marked consistent with intent, writing an invariant, and linked revisions. A developer changing any of those reads the code first, and adds what it does to the part that covers it in the same change.

## How to test it

Run the project's Go tests for the documents folder. The overview's tests are in `overview_test.go` and retiring's in `history_test.go`. The passages' tests are in `passages_test.go`, and a browser test of the document page (`internal/dashboard/browser/tests/document-page.spec.js`) fails where the page's passages differ from these. A change to ownership, approval or publication is tested as the writing and publishing part says.

## Known traps

- **A part description's limit leaves the header out**, because a header in the long form grows with every amendment.
- **Revision numbers are not slice positions.** A document read from a short header carries that header as its base and holds no revisions of its own; revisions and approvals recorded on it are held after the base. Read numbers and lines through `RevisionNumber`, `RevisionAt`, `LatestRevision`, `ChangedRevision`, `AmendedRevision` and `Summary`, never `len(Revisions)`.
- **The since line, not the revisions held, decides the approval state.** A short header keeps the count of revisions since its approval that moved what was approved, worked out by the store as it records each revision, so an identity revision, a placement or a delegated rewording that only Git still holds never reads as an amendment. Work the count out in `header.go`'s fold and nowhere else.
- **A document missing built is due.** The list of documents due puts every design, specification, decision, part description and guide without `built` at needs review, after every document due for another reason but a mark nobody has read the code for, until its owner or the weekly header landing writes it (`DueInOrder` in `internal/doccheck/upkeep.go`).
- **A revision recorded under the wrong role keeps loading.** It is reported every time the set loads rather than refused, because refusing would drop the document and everything that names it. The report reads only what the header holds: every entry of a long header, and the changed line of a short one. So it lasts until the owner's next write, which leaves a short header with the owner on its changed line; the crossing itself stays in the file's Git history.
- **One unreadable file never hides the rest.** A file that is not a usable document is reported beside a set that still loads; a failure to read the folder at all stops the load, because an empty set would look like a repository with nothing written.
- **A guide that names something it supports is refused**, and so is a `built` value other than the three (`proposed`, `partly built`, `built`; `history` is not one), or `built` on the brief, goals, non-goals or rules. Guides are not one of the protected folders, so a developer's change may touch them, and the landing route takes a change wholly inside the guides folder as a document landing.
- **Unknown header keys are refused**, so a mistyped field fails visibly. A byte order mark before the header is allowed.
- **The history folder's name for a kind is the name of its home**, so a guide in a folder inside `docs/guides` moves to docs/history/guides and a goals document under `docs/product/goals` to docs/history/product. Only those folders are read as documents; anything else in docs/history is not.
