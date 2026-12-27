---
id: impact-before-work
kind: design
title: 'Impact before work: what a change to an agreed passage affects, the one question it may put to the owner, and the impact panel on real records'
supports:
    - v1-goals
built: proposed
parent: document-tree-as-the-specification
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-27T15:56:40.815618Z
    reason: 'The child design piece 7 of the owner document page needs before it is admitted (yoyodyne-fx0ry). The harness works out what a change affects. The role''s judgment of the four reasons is recorded on the waiting write or proposal and copied into the revision''s entry at publication. A revision carries at most one question for the owner and waits on his approval while it does. The piece is split so the version that reads the field ships before any write carries it. Rejected: roles writing the affected list, tracker notes, a new waiting list, bundled questions, and automatic approval of a question.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-27T15:56:40.815618Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7344, for document-7344.1 under the automatic approval policy
---
Part of: overview > dashboard > document-tree-as-the-specification

## What this is for

This is the child design for piece 7 of [the owner document page design](document-tree-as-the-specification.md), impact before work made real. Section 3 of that design rules that a change needs the owner's answer before work starts when it does one of four things, that the Lead Product Manager asks him one question per decision, and that anything else is decided by the role that owns the document and reported afterwards. Section 9 asks for the account of a change's impact to be recorded against the passages before work is admitted, and for the impact panel to show it from real records. This design says what the account holds, who writes it and where it is kept, what the harness checks, how a question reaches the owner, and how the page reads it. It is part of the epic Owners work from the document tree as the product specification (yoyodyne-k6p43), and is the design the owner page child designs item (yoyodyne-fx0ry) owes for piece 7.

It serves the v1 goal that the approved document tree is the product's specification, in the words "a requested change shows the commitments it affects and its consequences before it is built", and the goal of a traceable chain from the brief to verification. It is held to the standing goals of plain language and near autonomy: the owner is asked only the closed list of section 3, one question at a time, and every other judgment stays with the role that owns the document.

It was written against main at 68ee9d6f, read on December 27, 2026, with the outcomes design for piece 6 read from its pull request, #6155, which had not landed.

## What exists today

- The impact panel and the impact shown under the editor are drawn from invented example data: `impact`, `impactPanel` and `decides` in `internal/dashboard/assets/document-examples.js`, drawn by `drawImpact` in `internal/dashboard/assets/document.js`. Its two answer buttons are kept in the browser only.
- The harness already finds where a waiting document overlaps an admitted work item (`FindDocumentOverlaps` in `internal/orchestrator/documentoverlap.go`), from the waiting write and the open items, and tells the owning role.
- A proposed change to another role's document is kept as a proposal record (`Proposal` in `internal/amendment/amendment.go`), read with unknown fields refused.
- A revision says what it does to intent, and a revision marked as changing fundamental intent waits for the operator. The overview's first version waits for him whatever the approval setting for designs says, so a document waiting on him regardless of its kind's setting is already a path the harness has.
- [Passage identity](passage-identity.md) (piece 5) names each agreed passage by an identity in its document's header. The outcomes design (piece 6) records each changed agreed passage's outcome in the revision's own entry in the header, and refuses a revision that leaves a changed agreed passage without one.

## The ruling

1. **The account has two halves, and only one is written by a role.** What a change affects is worked out by the harness from records it already keeps. Which of section 3's four reasons apply is the judgment of the role writing the change, and only that half is written.
2. **What the harness works out.** For each agreed passage a change edits, it lists the agreed passages that depend on it: those that name it as supporting them, link to it, or sit under it, read from the same links the graph is drawn from (piece 4). It also lists the admitted work the waiting document overlaps, from the overlap check that exists today, and any check named against the passage. Until piece 9 records checks against passages, the panel says, in one line, that whether the running product already does what the new wording says is not known. The harness computes this list each time it is asked and keeps it nowhere.
3. **What the role writes, and where.** A document write that changes an agreed passage with any outcome but `wording-only` carries a new field, `impact`, beside `outcomes`. For each such passage it says, for every dependent passage and overlapping item the harness listed, either that one of the four reasons applies, by its word, or that none does and why. It may add lines saying what follows once the change is built. A proposal to another role's document carries the same field, written by the proposer, and the owning role's revision that carries the proposal starts from it and may add to it. Before publication the account is kept on the waiting write or the proposal, where those are kept today. At publication the harness copies it into the revision's own entry in the header, under `impact`, as it copies the outcomes. No new store is added.
4. **The four reasons, by their words.** `goals-admit`: it would change what a goal admits or refuses. `dependent-weakened`: it weakens or removes an agreed passage that another agreed passage, or admitted work, depends on. `running-work-changed`: it changes a number, limit or exception in a way that would change work already running. `leaves-contradiction`: it leaves two agreed passages contradicting each other. They are section 3's list, unchanged, and the list stays closed.
5. **At most one question to the owner in a revision.** Where any reason applies, the account carries exactly one question: what is asked, the word for the reason that makes it his, and what answering unblocks. A change that raises two decisions is written as two revisions, one decision each. This is the operator's rule that he is asked one decision per question, held where the question is made rather than left to the asker.
6. **A revision with a question waits for the operator, and nothing else does.** It is confirmed only by his approval, whatever its kind's approval setting says, on the path the overview's first version already takes. His approval is his answer, go ahead. His decline is no, and the revision is handed back to its role with his reason. The Lead Product Manager asks him the question, offering to discuss it first, as she asks him anything now. A revision whose account names no reason follows its kind's setting, and the change is reported afterwards with its outcome. The revision waiting on him is a document waiting on the operator, which is already a list, so the invariant on new waiting records asks for no new ruling.
7. **What the harness checks when the role writes, refusing the document back with each problem named.** A changed agreed passage that needs an account and has none. A dependent passage or overlapping item the harness listed that the account does not answer. A reason that is not one of the four words. A reason that applies with no question. A question with no reason, no wording or nothing it unblocks. More than one question. A question on a revision that also marks itself as consistent with intent, which would let it pass without the operator. The passage identity check and the outcome check come first, so an account always names passages the harness has matched.
8. **Bounded.** An account answers at most 50 dependents and items. A change with more is refused back, telling the role to split it. Each line is held to the existing bound on a revision's reason, 1 KiB. The list the harness works out is cut at 50, with the number left out said.
9. **An impact found during development.** A developer or reviewer who finds that work in flight would meet one of the four reasons proposes the change to the document's owner, and the proposal carries an account and its question under the same checks, so it reaches the owner before it is treated as accepted, as section 3 asks.
10. **Before work is admitted.** Until delivery is made real (piece 8), nothing links a work item to the passage it serves, so the harness cannot refuse an admission while a question waits. What holds until then: an outcome of `new-work` must name an item created after the edit (piece 6), and the revision recording that outcome cannot be confirmed before the operator answers. Piece 8's design must add the refusal: admitting work linked to a passage whose change waits on the owner's answer is refused, naming the question.
11. **Records written before this lands.** Revisions without an account are shown as made before impact was recorded, and are never treated as waiting on anyone.

## How the page reads it

- **What a change would affect, before submitting.** The lines under the editor show the harness's list for the selected passage (ruling 2), served with the account at `/api/documents/<id>/impact`, to the token alone, as the document's text is served. The page says that the role's judgment of which changes are the owner's comes after the edit is submitted.
- **The impact panel.** For the selected passage: the harness's list; the account of each change to it still waiting, read from the waiting write or proposal; and the accounts of earlier changes, read from the history in Git as the outcome panel reads outcomes, at most the 100 most recent commits, with how many were not read.
- **A question waiting on the owner** shows its wording, its reason in words, and what answering unblocks, with the decide act's approve, decline and ask on the revision it belongs to: the same entry the list of what waits on the owner already carries. Talking it through first is the ask act to the Lead Product Manager, carrying the document, revision and passage.
- **Who decides** is fixed text that states section 3 and is no example, so it moves from the example file into the page.
- **The example data goes.** In the same change, `impact` and `impactPanel` leave the example file and the panel loses its Example heading, and the tests of section 8 of the parent design keep passing.

## Build pieces, and the order they ship in

The header reader, the waiting write and the proposal record each refuse a field they do not know. A revision or proposal carrying `impact` would be refused by any running copy of the harness built before it, for as long as a move onto a new build is held. So the reader ships first, and the writer only once it is everywhere, as for passage identity.

- **7a. The field kept, and the affected list real.** The `impact` field read, kept and written back unchanged in the revision entry, the waiting write and the proposal; the harness's list of what a change affects, and its bound; the impact address; the editor's lines and the panel's list of what a change affects drawn from it, with that example data removed. No write carries the field yet. Browser tests at both screen sizes: every line is said in words and names passages in words, never by address; the cut at 50 is said. Follows piece 4 and piece 5a. About 450 changed lines.
- **7b. Accounts written, checked and asked.** The `impact` field on the document write and the proposal, and its description in the write instructions every role is given; every check of ruling 7 and the bound of ruling 8, each with a test that the write is refused back naming the problem; a revision with a question waiting on the operator whatever its kind's setting; the panel's waiting and earlier accounts, the question with the decide act and the ask act, who decides moved into the page, and the remaining example impact data and heading removed. Follows 7a, piece 5b and piece 6a. About 500 changed lines. It is admitted only after a health observation shows every supervised service running a build that contains 7a, which the development manager reads before admitting it.

Both are inside the project's range and each is checked by its own tests.

## What must be true when it is done

- A change to an agreed passage that depends on others cannot be written without saying, for each dependent the harness found, whether it is the owner's to answer and why.
- No revision puts more than one question to the owner, and a revision with one is confirmed only by his answer.
- A change that raises none of the four reasons is never put to the owner.
- The impact panel shows only real records, says what is not known, and carries no Example heading.

## Restarts and ownership

The list of what a change affects is worked out again on every read and kept nowhere. The account is kept on the waiting write or proposal, where those already live, and then in the revision's entry in Git, written once by the role that wrote the change. The question's answer is the operator's approval or decline, recorded as every approval is. A restart onto a new build loses none of them.

## What was considered and not chosen

- **Having the role write the whole account, affected passages included.** The harness already knows the links and the overlaps; a role copying them could leave one out, and the owner would be shown less than the records say.
- **Keeping the account as a note on the work item.** Most changes raise no work, and the account is needed before any work exists.
- **A new list of questions waiting on the owner.** The revision waiting on his approval already is one, and a second would say the same thing twice.
- **Several questions in one revision, answered together.** It bundles decisions into one approval, which the operator's rule forbids.
- **Letting a question pass under an automatic approval setting.** It would decide on the owner's behalf the four things section 3 keeps for him.