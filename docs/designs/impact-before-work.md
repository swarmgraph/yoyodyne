---
id: impact-before-work
kind: design
title: 'Impact before work: what a change to an agreed passage affects, the one question it may put to the owner, and the impact panel on real records'
supports:
    - v1-goals
built: built
parent: document-tree-as-the-specification
passages:
    - id: p1.1
      at: the-ruling/1
      words: The account has two halves, and only one
      changed: 1
    - id: p1.2
      at: the-ruling/2
      words: What the harness works out. For each agreed
      changed: 4
    - id: p1.3
      at: the-ruling/3
      words: What the role writes, and where. A document
      changed: 3
    - id: p1.4
      at: the-ruling/4
      words: 'The four reasons, by their words. goals-admit: it'
      changed: 1
    - id: p1.5
      at: the-ruling/5
      words: At most one question to the owner in
      changed: 1
    - id: p1.6
      at: the-ruling/6
      words: A revision with a question waits for the
      changed: 1
    - id: p1.7
      at: the-ruling/7
      words: What the harness checks when the role writes,
      changed: 1
    - id: p1.8
      at: the-ruling/8
      words: Bounded. An account answers at most 50 dependents
      changed: 1
    - id: p1.9
      at: the-ruling/9
      words: An impact found during development. A developer who
      changed: 5
    - id: p1.10
      at: the-ruling/10
      words: Before work is admitted. Admitting work linked to
      changed: 4
    - id: p1.11
      at: the-ruling/11
      words: Records written before this lands. Revisions without an
      changed: 1
settled:
    - revision: 1
      passage: p1.2
      outcome: new-work
      names: yoyodyne-daaaq
    - revision: 1
      passage: p1.7
      outcome: new-work
      names: yoyodyne-daaaq
    - revision: 1
      passage: p1.8
      outcome: new-work
      names: yoyodyne-daaaq
evidence:
    - name: a proposal carries an account and one question
      passage: p1.9
      kind: check
      names: test
      test: TestAProposalCarriesAnAccountHeldToTheSameChecks
    - name: a proposal's account is checked against what the change affects
      passage: p1.9
      kind: check
      names: test
      test: TestAProposalsAccountAnswersForWhatItsChangeAffects
    - name: a revision starts from the proposal's account
      passage: p1.9
      kind: check
      names: test
      test: TestARevisionCarryingAProposalStartsFromItsAccount
    - name: a revision without a whole account is handed back
      passage: p1.9
      kind: check
      names: test
      test: TestARevisionIsHandedBackNamingWhatItsAccountLeavesOut
    - name: a reviewer's report is kept beside the verdict
      passage: p1.9
      kind: check
      names: test
      test: TestReviewCarriesWhatTheReviewerReportedWithoutMovingTheVerdict
    - name: a report reaches the role it is addressed to
      passage: p1.9
      kind: check
      names: test
      test: TestAReportAddressedToARoleIsPutInFrontOfThatRolesPass
    - name: a revision records the account its write gives
      passage: p1.3
      kind: check
      names: test
      test: TestARevisionRecordsTheAccountItsWriteGives
    - name: a revision's entry keeps its account through later writes
      passage: p1.3
      kind: check
      names: test
      test: TestARevisionEntryKeepsItsImpact
    - name: a proposal carries the same account
      passage: p1.3
      kind: check
      names: test
      test: TestAProposalCarriesAnAccountHeldToTheSameChecks
    - name: a revision takes up the account of a proposal it carries
      passage: p1.3
      kind: check
      names: test
      test: TestARevisionCarryingAProposalStartsFromItsAccount
    - name: an account that says too little or too much is refused
      passage: p1.7
      kind: check
      names: test
      test: TestAnAccountThatSaysTooLittleOrTooMuchIsHandedBack
    - name: an account answers once for each thing affected
      passage: p1.7
      kind: check
      names: test
      test: TestAnAccountAnswersForEverythingTheChangeAffects
    - name: a refusal names everything the account leaves out
      passage: p1.7
      kind: check
      names: test
      test: TestARevisionIsHandedBackNamingWhatItsAccountLeavesOut
    - name: the account is checked last
      passage: p1.7
      kind: judgment
      names: 'No test shows the order. Look at refuseWrites in internal/chat/document.go: CheckWrite, which matches the passages and checks their outcomes, runs before accountForImpact, which is the last check.'
    - name: fifty answers and a line for the rest
      passage: p1.8
      kind: check
      names: test
      test: TestAnAccountAnswersForEverythingTheChangeAffects
    - name: an account past its limits is refused
      passage: p1.8
      kind: check
      names: test
      test: TestAnUnusableImpactIsRefused
    - name: the list of what a change affects stops at fifty and says what it left out
      passage: p1.8
      kind: check
      names: test
      test: TestAChangeAffectsTheWorkItsWaitingRevisionOverlapsUpToTheBound
status: active
revision: 6
changed:
    action: amended
    by: architect
    at: 2026-12-31T02:06:35.573419Z
    reason: Step 4 of correcting the documents whose built marks or text are wrong (yoyodyne-hczrn) asks for evidence on rulings 3, 7 and 8, which had none. This names the tests that show each, read at main 771add42a, and says what to look at for the one point no test shows, that the account is checked last. No text changes.
approved:
    policy: approvals.designs
    revision: 6
    by: harness
    at: 2026-12-31T02:06:35.573419Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 289, for document-289.1 under the automatic approval policy
---
# Impact before work

Part of: overview > dashboard > document-tree-as-the-specification

## What this is for

This is the child design for piece 7 of [the owner document page design](document-tree-as-the-specification.md), impact before work made real. Section 3 of that design rules that a change needs the owner's answer before work starts when it does one of four things, that the Lead Product Manager asks him one question per decision, and that anything else is decided by the role that owns the document and reported afterwards. Section 9 asks for the account of a change's impact to be recorded against the passages before work is admitted, and for the impact panel to show it from real records. This design says what the account holds, who writes it and where it is kept, what the harness checks, how a question reaches the owner, and how the page reads it. It is part of the epic Owners work from the document tree as the product specification (yoyodyne-k6p43), and is the design the owner page child designs item (yoyodyne-fx0ry) owed for piece 7.

It serves the v1 goal that the approved document tree is the product's specification, in the words "a requested change shows the commitments it affects and its consequences before it is built", and the goal of a traceable chain from the brief to verification. It is held to the standing goals of plain language and near autonomy: the owner is asked only the closed list of section 3, one question at a time, and every other judgment stays with the role that owns the document.

It was written against main at 68ee9d6f on December 27, 2026. What exists today, and ruling 3, were last revised on December 28, 2026 against the change that builds piece 7b (yoyodyne-daaaq), read at e188402d6. Ruling 9 was corrected on December 30, 2026 against main at 0c01b3f23cbf: it said a reviewer proposes a change to a document, which the product does not let a reviewer do.

## What exists today

- **A role writes the account, and the harness checks it.** A document write and a proposed change may each carry `impact`. Its shape and wording are checked in `internal/artifact/impact.go`. Whether a revision's account answers for everything the change affects is checked when the role writes it (`internal/chat/documentimpact.go`), and a proposal's when the run that made it is collected (`internal/orchestrator/amendments.go`). The account is kept on the waiting write or the proposal, and then on the revision's own line in the header.
- **What a change would affect is shown from real records.** The harness works the list out each time it is asked (`ReadPassageImpact` in `internal/readmodel/passageimpact.go`) and serves it at `/api/documents/<id>/impact`. The check of a role's account uses the same links and the same overlap check (`internal/readmodel/writtenimpact.go`).
- **A link to a heading counts for every passage in its section** (`addLink` in `internal/readmodel/documentlinks.go`), and the graph still draws it once.
- **A question waits for the operator.** The harness does not confirm a revision that asks one, whatever the setting for its kind (`PrepareConfirmation` in `internal/artifact/publication.go`). It is listed with what waits on him, with the question, and when he declines, his reason goes back whole to the role that wrote it.
- **The whole impact panel is drawn from real records:** the list, the accounts of changes still waiting, the question with its answer buttons, and what earlier changes said (`internal/readmodel/impactaccounts.go`). Who decides is fixed text in the page. The panel has no example data.
- The harness finds where a waiting document overlaps an admitted work item (`internal/orchestrator/documentoverlap.go`), from the waiting write and the open items, and tells the owning role.
- [Passage identity](passage-identity.md) (piece 5) names each agreed passage by an identity in its document's header. [What became of each edit](edit-outcomes.md) (piece 6) records each changed agreed passage's outcome in the revision's own entry in the header, and refuses a revision that leaves a changed agreed passage without one.

## The ruling

1. **The account has two halves, and only one is written by a role.** What a change affects is worked out by the harness from records it already keeps. Which of section 3's four reasons apply is the judgment of the role writing the change, and only that half is written.
2. **What the harness works out.** For each agreed passage a change edits, it lists the agreed passages that depend on it: those that name it as supporting them, link to it, or sit under it, read from the same links the graph is drawn from (piece 4). A link in a document's text names a heading and never one passage, so it counts for every passage in that heading's section, those under its lower headings included, and the list says "It links to the section this passage is in." A passage's link to a section it is itself in counts for nothing. A document that names another as a whole is counted in one line and not listed. The harness also lists the admitted work the waiting document overlaps, from the overlap check that exists today. Where evidence is named for the passage, the panel says how the passage stands as it reads now, worked out as [verification made real](verification-made-real.md) (piece 9) says. Where none is named, or the header that names it cannot be read, the panel says, in one line, that whether the running product already does what the new wording says is not known, and why. The harness computes this list each time it is asked and keeps it nowhere.
3. **What the role writes, and where.** A document write that changes an agreed passage with any outcome but `wording-only` carries a new field, `impact`, beside `outcomes`. For each such passage it says, for every dependent passage and overlapping item the harness listed, either that one of the four reasons applies, by its word, or that none does and why. It may add lines saying what follows once the change is built. A proposal to another role's document carries the same field, written by the proposer, and the owning role's revision that carries the proposal starts from it and may add to it. A proposal with no account is still kept, because it is free text and the harness cannot tell which passages it would edit; the owner then gives the account in the revision that writes the change. Before publication the account is kept on the waiting write or the proposal, where those are kept today. At publication the harness copies it into the revision's own entry in the header, under `impact`, as it copies the outcomes. No new store is added.
4. **The four reasons, by their words.** `goals-admit`: it would change what a goal admits or refuses. `dependent-weakened`: it weakens or removes an agreed passage that another agreed passage, or admitted work, depends on. `running-work-changed`: it changes a number, limit or exception in a way that would change work already running. `leaves-contradiction`: it leaves two agreed passages contradicting each other. They are section 3's list, unchanged, and the list stays closed.
5. **At most one question to the owner in a revision.** Where any reason applies, the account carries exactly one question: what is asked, the word for the reason that makes it his, and what answering unblocks. A change that raises two decisions is written as two revisions, one decision each. This is the operator's rule that he is asked one decision per question, held where the question is made rather than left to the asker.
6. **A revision with a question waits for the operator, and nothing else does.** It is confirmed only by his approval, whatever its kind's approval setting says, on the path the overview's first version already takes. His approval is his answer, go ahead. His decline is no, and the revision is handed back to its role with his reason. The Lead Product Manager asks him the question, offering to discuss it first, as she asks him anything now. A revision whose account names no reason follows its kind's setting, and the change is reported afterwards with its outcome. The revision waiting on him is a document waiting on the operator, which is already a list, so the invariant on new waiting records asks for no new ruling.
7. **What the harness checks when the role writes, refusing the document back with each problem named.** A changed agreed passage that needs an account and has none. A dependent passage or overlapping item the harness listed that the account does not answer; one that several changed passages share is answered once, under any of them, and that answer counts for all of them. A reason that is not one of the four words. A reason that applies with no question. A question with no reason, no wording or nothing it unblocks. More than one question. A question on a revision that also marks itself as consistent with intent, which would let it pass without the operator. The passage identity check and the outcome check come first, so an account always names passages the harness has matched.
8. **Bounded.** An account answers at most 50 dependents and items, each counted once however many changed passages share it. A change to several passages with more than 50 between them is refused back, telling the role to split it. Where one changed passage alone has more than 50, a split cannot help. The account then answers the 50 its list shows, and must carry a line on what follows that speaks for the ones left out: that none of the four reasons applies to them and why, or which one does, with its question. Each line is held to the existing bound on a revision's reason, 1 KiB. The list the harness works out is cut at 50, with the number left out said.
9. **An impact found during development.** A developer who finds that work in flight would meet one of the four reasons proposes the change to the document's owner, and the proposal carries an account and its question under the same checks. A reviewer who finds one reports it, addressed to the role that owns the document, because a reviewer cannot propose a change. The question is put to the owner on the revision that carries the proposal or acts on the report, before the change is treated as accepted, as section 3 asks. Where the proposal came with no account, or the impact came as a report, the owning role's revision must give one, so the question is not lost.
10. **Before work is admitted.** Admitting work linked to a passage whose change waits on the owner's answer is refused, naming the question, and so is linking an item already admitted to that passage. [Delivery made real](delivery-made-real.md) (piece 8) links a work item to the passage it serves, and added the refusal (`internal/chat/passageserving.go`). Work that names only its goal is not held up, because nothing says which passage it serves. For that work, what holds is this: an outcome of `new-work` must name an item created after the edit (piece 6), and the revision recording that outcome cannot be confirmed before the operator answers.
11. **Records written before this lands.** Revisions without an account are shown as made before impact was recorded, and are never treated as waiting on anyone.

## Why a heading's link counts for the whole section

A link to a section says that the writer relied on what the section says, and nothing records which rule of it. Counting it for the first passage alone makes the list say that nothing depends on the others, which nobody knows to be true, and the role would then be asked nothing about them. Counting it for all may name a dependent that relied on a different rule, and the role answers that in one line. The first mistake hides a consequence from the owner; the second costs a sentence. Answering a shared dependent once keeps that cost from growing with the number of rules a revision changes.

The graph is not changed by this. It goes on drawing such a link once, to the first passage of the section, because drawing it to every passage would fill the view with copies of one link. The list, and not the graph, is what a role answers for.

## How the page reads it

- **What a change would affect, before submitting.** The lines under the editor show the harness's list for the selected passage (ruling 2), served at `/api/documents/<id>/impact`, to the token alone, as the document's text is served. The page says that the role's judgment of which changes are the owner's comes after the edit is submitted.
- **The impact panel.** For the selected passage: the harness's list; the account of each change to it still waiting, read from the waiting write or proposal; and the accounts of earlier changes, read from the history in Git as the outcome panel reads outcomes, at most the 100 most recent commits, with how many were not read.
- **A question waiting on the owner** shows its wording, its reason in words, and what answering unblocks, with approve, decline and talking it through first on the revision it belongs to: the same decision the list of what waits on the owner already carries. Talking it through first is the ask act to the Lead Product Manager, carrying the document, revision and passage. A proposal's question is shown without the buttons, because it is asked on the revision that carries the proposal.
- **Who decides** is fixed text that states section 3 and is no example, so it is in the page and not in the example file.
- **No example data.** The impact entries have left the example file and the panel has no Example heading. The tests of section 8 of the parent design keep passing.

## Build pieces, and the order they shipped in

The header reader, the waiting write and the proposal record each refuse a field they do not know. A revision or proposal carrying `impact` would be refused by any running copy of the harness built before it, for as long as a move onto a new build is held. So the reader shipped first, and the writer followed only once it was everywhere, as for passage identity.

- **7a. The field kept, and the affected list real. Built** (yoyodyne-pa4ws). The `impact` field read, kept and written back unchanged in the revision entry, the waiting write and the proposal; the harness's list of what a change affects, and its bound; the impact address; the editor's lines and the panel's list drawn from it, with that example data removed.
- **7b. Accounts written, checked and asked. Built** (yoyodyne-daaaq). A heading's link counted for every passage in its section (ruling 2); the `impact` field on the document write and the proposal, and its description in the write instructions every role is given; the checks of ruling 7 and the bound of ruling 8; a revision with a question waiting on the operator whatever its kind's setting; the panel's waiting and earlier accounts, the question with the decide act and the ask act, and the remaining example impact data and heading removed. The text on who decides was already in the page, put there by the asking and editing piece (yoyodyne-5hiji.3). Piece 7b came to about 2,700 changed lines, far over the 560 expected here and over the project's split point. The Lead Product Manager accepted the size because the code was already written as one change.

7b's tests for the list and its bound show that:

- a passage linking to a section is listed for its first rule, its last, and one under a lower heading, and not for a passage of the section after it;
- a passage linking to its own section is not listed as depending on it;
- the graph still draws that link once;
- a dependent shared by three changed passages needs one answer;
- one passage with 51 dependents is accepted with 50 answers and a line for the rest, and refused without that line, while several passages with 51 between them are refused with the instruction to split.

## What must be true when it is done

- A change to an agreed passage that depends on others cannot be written without saying, for each dependent the harness found, whether it is the owner's to answer and why.
- The list never says that nothing depends on a passage while an agreed passage outside its section links to that section.
- No revision puts more than one question to the owner, and a revision with one is confirmed only by his answer.
- A change that raises none of the four reasons is never put to the owner.
- The impact panel shows only real records, says what is not known, and carries no Example heading.

## Restarts and ownership

The list of what a change affects is worked out again on every read and kept nowhere. The account is kept on the waiting write or proposal, where those already live, and then in the revision's entry in Git, written once by the role that wrote the change. The question's answer is the operator's approval or decline, recorded as every approval is. A restart onto a new build loses none of them.

## What was considered and not chosen

- **Having the role write the whole account, affected passages included.** The harness already knows the links and the overlaps; a role copying them could leave one out, and the owner would be shown less than the records say.
- **Refusing a proposal that gives no account.** The harness cannot tell from free text which passages a proposal would edit, so it could not say what was missing, and a useful proposal would be lost. The owning role's revision is refused until its account is whole, so nothing gets past.
- **Letting a reviewer propose a change.** A report addressed to the owning role already reaches that role's next pass and stays on its list until the role says what became of it. A second way to say the same thing would need its own right, its own reading of the reviewer's reply and its own checks, and the owning role would still have to write the revision.
- **Keeping the account as a note on the work item.** Most changes raise no work, and the account is needed before any work exists.
- **A new list of questions waiting on the owner.** The revision waiting on his approval already is one, and a second would say the same thing twice.
- **Several questions in one revision, answered together.** It bundles decisions into one approval, which the operator's rule forbids.
- **Letting a question pass under an automatic approval setting.** It would decide on the owner's behalf the four things section 3 keeps for him.
- **Counting a link to a heading for its first passage only, with a note that others may depend on the section.** A note asks nobody for an answer, so a role could weaken the third rule of a section and never be asked about the passages that rely on it.
- **Listing every document that names a whole document as depending on each of its passages.** Most documents name their parent or a goal that way, so every list would reach its bound with names that say nothing about the passage.
