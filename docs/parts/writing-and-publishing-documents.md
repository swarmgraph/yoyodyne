---
id: writing-and-publishing-documents
kind: part
title: Writing, approving and publishing documents
supports:
    - design-document-upkeep
covers:
    - internal/artifact/write.go
    - internal/artifact/covers.go
    - internal/artifact/ownership.go
    - internal/artifact/approval.go
    - internal/artifact/publication.go
    - internal/artifact/section.go
    - internal/orchestrator/documentpublication.go
checked_at: e69185dce540cc004e0de6c034d4d66672fefd06
built: built
parent: overview
passages:
    - id: p6.1
      at: rules-that-must-hold/1
      words: Who may write a kind is decided in
      changed: 6
    - id: p6.2
      at: rules-that-must-hold/2
      words: A document is unapproved, approved as it stands,
      changed: 6
    - id: p6.3
      at: rules-that-must-hold/3
      words: 'Three approvers exist: the operator; the harness, only'
      changed: 7
    - id: p6.4
      at: rules-that-must-hold/4
      words: A write is refused before anybody is asked
      changed: 7
    - id: p6.5
      at: rules-that-must-hold/5
      words: A confirmed document never becomes an uncommitted change
      changed: 6
    - id: p6.6
      at: rules-that-must-hold/6
      words: Every write goes through the confined repository writer,
      changed: 6
status: active
revision: 7
changed:
    action: amended
    by: architect
    at: 2026-12-29T03:00:08.463187Z
    reason: Carries the approved change from owner document page piece 7b, where a role says what a change to an agreed passage affects (yoyodyne-daaaq), and answers report 45ca5329. Rule 3 says a revision that asks the owner a question is confirmed only by the operator's answer. Rule 4 adds the refusal of a missing or incomplete account of what a change affects. Sentences rule 4 repeated from the section above are cut to keep the file inside its limit. Read from the approved change at e188402d6.
    outcomes:
        - passage: p6.3
          outcome: already-true
          names: 'Built by owner document page piece 7b, where a role says what a change affects (yoyodyne-daaaq), read at e188402d6: PrepareConfirmation in internal/artifact/publication.go does not confirm a revision that asks a question.'
        - passage: p6.4
          outcome: already-true
          names: 'Built by owner document page piece 7b (yoyodyne-daaaq), read at e188402d6: WrittenProblems and AnswerProblems in internal/artifact/impact.go, and accountForImpact in internal/chat/documentimpact.go, with their tests.'
approved:
    policy: approvals.designs
    revision: 7
    by: harness
    at: 2026-12-29T03:00:08.463187Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7645, for document-7645.1 under the automatic approval policy
---
# Writing, approving and publishing documents

Part of: overview

## What the part does

A role writes a governed document by ending its reply with a document block. This part turns that block into a checked write, decides who owns each kind of document and who may approve a write, replaces one section of a document when a write names a heading, and prepares a confirmed document as the exact file a reviewed run lands. Reading the set of documents and keeping each document's header is [the Documents part](documents.md); this part stands in front of that store for writing, and behind it for publishing.

It does four things:

- Turns the document block a role writes in a conversation into a checked write: a creation, a revision, a retire, or a settle. It refuses what the role may not write, builds the header itself, and records confirmation under the project's approval settings. The overview's first real version waits on the operator whatever the designs setting says: the write creating it, or the first revision of the starting page setup wrote, recognised by its header's changed line still being setup's creation. Its later revisions follow that setting. Once the project has an overview, a creation naming no parent is refused when it is written, the overview and invariants aside, naming the parent its kind usually takes; a revision of an older document with no parent is not. The text below the header is held to what its kind requires when it is written, for a creation and for a revision that carries text: a part description to its sections and size, and a goals document to stating no goal work could not name, which is a goal with no identity whose words run over 400 bytes. That refusal names the goal and says to give it an identity or shorten it. A creation or a revision of the text is also refused where its agreed passages cannot be matched with certainty to the ones the header records, naming each passage left, until the write's "passages" field says which continues which (`MatchPassages` in `passagematch.go`, which the store runs again on the text it records). A revision says in "outcomes" what became of each agreed passage it changes, and is refused naming each one with no entry, each entry for a passage it did not change, and each name that leads nowhere; the store checks the passages, roles and revisions (`internal/artifact/outcomes.go`), and the conversation the work items, which only the tracker knows (`internal/chat/editsettling.go`). Where a change is more than wording, `impact` must answer for all that depends on it, or it is refused naming what is missing (`internal/chat/documentimpact.go`); a question there waits for the operator, whatever the setting. An entry of `open` stays in the header until a settle, or a later change to the passage, says what became of it, and each turn names the role's own open edits. A settle changes no text and is recorded under no approval, so nobody is asked about it, and it lands through a reviewed run; one written while a revision of the document waits is joined to it. A revision or a retire may name, in "carries", the approved proposed changes it writes into the document; a creation may not. Each one has to be an approved change to that same document that has not landed, and the conversation refuses the write otherwise, before anybody is asked. Once the revision's publishing run has started, as the run store says, the revision and the run are recorded against each change in the amendment log, and when that run lands it, the commit is too (`internal/chat/amendmentcarriage.go`).
- Decides who owns each kind of document, and records approvals: the operator's approval of a document as it stands, the harness's confirmation under a named approval setting, and the Lead Product Manager's approval of her own change marked consistent with intent. A change of hers marked consistent whose reason opens with no work item, where that is all that keeps it from being hers, is refused back to her when it is written rather than left waiting for the operator (`Store.UnnamedConsistentMark`); one that is the operator's however it is marked still waits for him and she is told why (`Store.ConsistentMarkOverruled`).
- Replaces one section of a document: the new text goes under a heading the document has exactly once, subsections included, and the rest of the document is kept as the checkout holds it.
- Prepares a confirmed or approved document as the exact file a reviewed run lands, without writing into the main checkout, and lands it. A retire is prepared as the file in the history folder, bound to the file it moves from, which the run removes in the same change.

## Rules that must hold

1. Who may write a kind is decided in code. The brief, the goals, the documents bounding the goals and the operating rules belong to the Lead Product Manager's capability; designs, specifications, decision records, part descriptions and guides to the architect's; invariants to the capability for invariants. The owner is read from the registry of which role holds which capability, and a kind whose capability is held by no role or by more than one has no owner. Every create, revision and ending goes through the one authorization check. Recording the operator's approval does not, because the operator is not one of the roles.
2. A document is unapproved, approved as it stands, or amended since it was approved, and this is read from `approved` and `since`: no `approved` line is unapproved, `since` at zero is approved as it stands, and anything else is amended. The store works out `since` as it records each revision, in one place. Revisions that only gave goals identifiers, and rewordings the Lead Product Manager recorded as consistent with intent, do not raise it; for a document stating goals, a rewording is left out of the count only where the document stood approved before it.
3. Three approvers exist: the operator; the harness, only under a named approval setting for designs, goals or the brief; and the Lead Product Manager, only for her own change marked consistent with intent whose reason opens with the work item that directed it. A document of the product's intent, meaning any of those four kinds or anything filed in the specification folder, is never confirmed by an automatic setting. Creating the goals or the brief, adding or removing a goal, and revising a goals document that was not approved as it stood are the operator's however they are marked. A revision that asks the owner a question is confirmed only by the operator's answer, whatever its kind's setting says. A settle changes no text, so it records no approval in the document, whatever the setting, and nobody is asked about it where a reviewed run can carry it. Where none can, it waits for the operator, because it is then written into the main checkout.
4. A write is refused before anybody is asked about it wherever the answer cannot change: its shape, the role's authority, a new document filed anywhere but its own kind's folder (being inside some document folder is not enough, and a store not told where kinds are filed refuses), a new document naming no parent once the project has an overview (the overview and invariants aside), an id already taken, reviving a superseded or retired document, a section heading the document lacks or has twice, a covers pattern that cannot be read, holds pattern characters in its folder, or matches no file directly in its folder, text below the header that its kind refuses, agreed passages that cannot be matched for certain, a changed agreed passage without its outcome, a missing or incomplete account of what a change affects, a settle that names no open edit, and a file over its size limit. The text check is the one in `bodycheck.go`: a part description whose sections or size are wrong, and a goals document stating a goal with no identity whose words run over 400 bytes. It runs on a creation and on a revision that carries text; for a revision of one section it judges the whole document that section would leave. The passage check is `MatchPassages` in `passagematch.go`: it refuses a revision whose agreed passages cannot be matched for certain with those the header recorded before, and a "passages" field that names a passage or identity that does not exist or contradicts a certain match. The outcomes check is in `outcomes.go`: a revision gives exactly one outcome for each agreed passage it changes, adds or removes, and is refused for one with none or two, for an entry on a passage it did not change, for a role, passage, revision or work item named that does not exist, for new work created before the edit was made, and where it would leave more than 50 edits open. The account check is in `impact.go` and `internal/chat/documentimpact.go`: a revision that changes agreed passages in more than wording has an entry for each, and answers once for everything the harness finds depends on them, up to 50. Where one of the four reasons applies, it asks exactly one question, saying what answering unblocks, and is not marked consistent with intent. A settle is refused for an edit that is not open and from a role that does not own the document. A creation has no earlier passages, so it owes no outcomes and no account, and an invariant carries no passage identities, so none of these checks applies to it and one giving either is refused. A covers entry that is a plain file or folder naming nothing is not refused here; the header check run by the tests refuses it. The store repeats these checks when it writes, and the match and outcomes checks run again on the text actually recorded; the conversation alone checks the work items an outcome names and whether an account answers for everything.
5. A confirmed document never becomes an uncommitted change in the main checkout. It is prepared as the file a reviewed run lands, carrying a digest of the file it replaces, so a file changed underneath it is caught. The run sets the checked commit, only for a document that covers code, and the landed copy is compared with the confirmed one allowing that difference alone. Approval from the command line writes into the checkout only where no reviewed run can carry it: no reviewer configured, or intent kept in a companion repository.
6. Every write goes through the confined repository writer, and the limits on a write are the ones the Documents part states.

## What it connects to

- Role conversations and passes, whose document block is decoded and checked here, and whose answered work items receive the document in their notes.
- The registry of which role holds which capability, which decides ownership.
- The project's approval settings, which say for designs, goals and the brief whether the harness confirms a write or the operator is asked.
- The register of terms, whose check reads a document's body for coined words before it is recorded.
- The store described in [the Documents part](documents.md), which records each write, keeps the header, and reports a revision recorded under a role that does not own the document.
- The publishing runs, the configured checks and the reviewer, which land a prepared document.
- The confined repository writer.
- The documents filed under this part, which say in more detail how parts of it were decided and built:
  - [A route of its own for landing confirmed documents](../designs/document-landing-route.md)
  - [A design not yet published is checked against the admitted work it touches](../designs/unpublished-designs-and-admitted-work.md)

## Where its code is

In the documents folder, `internal/artifact`, and one file of the orchestrator:

- the write action a role sends from a conversation, decoding the document block, and the checks run on it before anybody is asked (`write.go`: `DecodeDocumentBlock`, `Write.Authorize`, `Store.CheckWrite`), including the refusal of a covers pattern that cannot be read or that matches no file directly in its folder (`covers.go`), and the check of the text below the header against its kind (`bodycheck.go`: `checkBody`, described in the Documents part);
- ownership: which capability each kind needs, and its owner (`ownership.go`);
- approval, the approval state, and the approval settings (`approval.go`: `Policy`, `Store.Approve`, `Store.PrepareStandingApproval`);
- publication: preparing the confirmed file, setting the checked commit, comparing what landed, and the overview's approval (`publication.go`: `Store.PrepareConfirmation`, `Store.PrepareApproval`, `ConfirmedDocument.CheckedAgainst`, `LandedAsConfirmed`); which overview writes wait on the operator, how setup's starting page is recognised, and the refusal of a creation naming no parent are in the Documents part's `overview.go` (`Store.OverviewWaitsForOwner`, `Artifact.IsSetupOverview`, `SetupOverviewReason`, `requireParent`, `UsualParent`), called from `Store.CheckWrite` and the store's creation;
- replacing one section of a document (`section.go`: `ReplaceSection`, `Store.SectionDocument`);
- the changes a write carries: the shape of "carries" in `write.go` (`Write.Validate`), and, in the conversations folder, the check against the amendment log, and the entries recorded for each publishing run once it has started and for each landing (`internal/chat/amendmentcarriage.go`: `refuseCarries`, `recordStartedRun`, `recordCarriage`, `recordLandings`), with the landed commit read off the run (`documentDelivery` in `internal/orchestrator/documentpublication.go`);
- landing a prepared document through a reviewed run, and landing a retire, which removes the file it moves from and writes the history copy in one change: `moveDocument`, and the check of what a publishing run changed beside it, in `internal/orchestrator/documentpublication.go`.

The same folder holds code this description does not cover, which the Documents part describes or names as not yet covered: revisions that only give goals identifiers, rewordings marked consistent with intent, writing an invariant, and linked revisions. A developer changing any of those reads the code first, and adds what it does to the part that covers it in the same change.

## How to test it

Run the project's Go tests for the documents folder, and for the orchestrator folder where a change touches landing. A change to ownership, approval or publication needs a test that a role without the capability is refused before anything is written, and that a document of the product's intent is never confirmed by an automatic setting. A retire landing through a reviewed run is tested in the orchestrator folder (`TestARetireFromConversationMovesTheDocumentIntoTheHistoryFolderThroughIndependentReview`).

## Known traps

- **A creation that was already copied in by hand.** It is confirmed only where the file on disk has the same kind, title, folder, upstream documents and body, and is then recorded as a revision of that copy; anything different goes back to its owner.
- **A section revision depends on the file it was cut into.** The rest of the document is read as the checkout holds it, and the digest of that file binds the result, so a document changed underneath is caught like any other.
- **Headings inside code fences are not headings.** A section replacement may not carry a heading at its own level or above, because it would end the section partway through.
- **A retire changes two files.** Its confirmed copy carries `From`, the file it moves from; `Before` is that file's digest, `Source` names it, and `Changes` lists both paths, which the protected-path grant and the publishing run's check of what changed both use. A retire follows the approval setting of the home it moves from, so ending a goals document is the operator's.
- **The checked commit is the commit the publishing run started from.** A landing between that start and the merge makes the document look behind the code, which is the safe way to be wrong. Emptying the covered paths clears the checked commit too.
- **An approval written into the checkout leaves it dirty**, and every run over that checkout refuses to start until the operator commits it, which is why the harness says so when it writes one.
