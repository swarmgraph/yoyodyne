---
id: artifact-contract
kind: specification
title: 'The artifact contract: specification shape and identity'
supports:
    - v1-harness-design
covers:
    - internal/artifact
checked_at: 175fc56fe42f69cd84cb709e0cc170ec8a6bac5d
built: built
parent: documents
status: active
revision: 22
changed:
    action: amended
    by: architect
    at: 2026-12-26T04:45:57.335867Z
    reason: 'Document tree piece 1 (yoyodyne-0i1dw): the contract contradicted the documents part and the code at main 0e6fbb50. It said a covered entry is only a file or a folder (covers.go reads patterns too and ranks which entry decides), that there are ten kinds (artifact.go has eleven, with the overview), that the history folder is not built (history.go retires into it), and it gave no numbers for waiting documents (the part''s rule 6 gives them). Each is now said as the code does it; nothing else changes.'
approved:
    policy: approvals.designs
    revision: 22
    by: harness
    at: 2026-12-26T04:45:57.335867Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7169, for document-7169.1 under the automatic approval policy
---
# The artifact contract: specification shape and identity

Part of: overview > documents

This is the normative statement of what the harness checks of governed documents, and of how a document written from a conversation reaches the repository. It was previously taught only in a goals-directory index, which is ungoverned by design — indexes link and describe, and normative prose lives in governed artifacts. The configuration guide describes this contract for operators; this document defines it.

## Specification shape

A specification opens with an introduction saying what the thing is and why it exists, then states its goals under a heading whose **whole text** is `Goals`, at any level — a title merely opening with the word is a title. Each goal is one top-level list entry; its statement is that entry's opening paragraph rejoined onto one line, ending at a blank line, an unindented line, a nested entry, or the emphasized `*Supports: …*` trailer — recognized by the emphasis it opens with, written directly under the entry, indented with it, no blank line between. Content after the statement describes the goal; a heading below the `Goals` heading divides goals; the section ends at the next heading at the same level or above, or at **any** heading stating what the product will not do, wherever nested. A non-goals document states its content under a `Non-goals` heading and states no goals; index, non-goals and rules documents are not malformed for lacking goals.

A goals document that states no goals is refused when it is written through the harness (`CheckDocument` in `internal/goal/goal.go`, run on every write of a goals document), because once on the target branch it would be a finding every later document check meets, including the run that retires it. A retire carries no body and is not held to this. A goals document already on the target branch that is active or in draft and states no goals is still reported where the goals are read (`Collect`). A retired or superseded one is not reported for stating none: nothing may edit it again, and nothing can name a goal in it.

A goal entry may open with a stable identifier in square brackets — `- [traceable-chain] Maintain a traceable chain …` — lower-case letters, digits, and single hyphens. That identifier is the goal's identity: assigned once, never reused, and unchanged when the statement is reworded. An attribution resolves by identity where one is stated, and by the statement's words where none is. An identity carried by two active goals resolves to neither and is reported, because choosing between them would attribute work to a goal nobody picked.

## Identity

The file name is the id — lower-case letters, digits, hyphens — and a frontmatter id disagreeing with it is refused. Status: `draft`, `active`, `superseded`, `retired`. Refused, never guessed at: no usable frontmatter, an unknown field, an id claimed by two files (both refused, each naming the other). Ungoverned by design: a `README.md` in any artifact home, and everything in the invariants directory, which carries its own scheme.

### The short header

Every write produces the short header. It keeps the latest of each thing a reader needs, and the file's Git history keeps the rest:

- `revision`: the latest revision's number, counting from zero;
- `changed`: the latest revision that said something, with who made it under which role, when, why and, for the brief and goals, the intent it was marked with; a revision that only gives goals their identifiers, or only places the document, never replaces it;
- `amended`: the latest amendment, supersession or retirement, where that is not the changed one;
- `approved`: the latest approval, naming the revision it was given for;
- `since`: how many revisions after that approval changed what was approved without being delegated.

Revision numbers only rise, an approval names a revision the document has had, and one revision is approved once. The status agrees with the latest revision. A header written in the older long form, listing every revision and approval, still reads, and the next write of that document shortens it. The design and the reasons are in [the documents pass](documents-pass.md), decision 3.

A revision that only places a document in the document tree is recorded as a placement, not an amendment. The harness decides this itself from what it is about to write, whatever the writer called the write: a revision is a placement when the text below the header is exactly what it was apart from the `Part of:` line, the header differs only in `parent`, `built` and being shortened, with the kind, title, `supports`, `covers`, `checked_at` and status unchanged, and at least one of `parent` or `built` differs from the header it replaces. Nothing a role says makes a revision a placement, and nothing it says stops one being one. A placement raises `revision` and moves none of `changed`, `amended` or `since`. The stale report does not count it as a change for anything downstream, and does not count it as the owner having read what changed upstream. On a document the Lead Product Manager owns, a placement carries the intent mark an amendment would, and is confirmed by the same three cases as any of her revisions (point 3 below). A document sent again with neither `parent` nor `built` changed is not a placement: it is an ordinary revision, which replaces `changed`. Why placements are kept apart from amendments is in the documents pass, decision 4.

### Fields that name code, and how much of it is built

Three header fields say what code a document describes and how much of that code exists. What they are for is in [design document upkeep](design-document-upkeep.md) and the documents pass; this contract states what is checked of them.

- `covers`: a list of repository paths, each a file, a folder, or a pattern. A folder covers everything under it. A pattern is a folder followed by a file name holding `*`, and names the files directly in that folder that match it, not those in folders below it; only the file name may hold pattern characters, and a pattern that matches no file is refused when it is written. Where entries in two documents both match one file, the more specific entry decides: a file beats a pattern, a pattern beats a folder, and a deeper folder beats a shallower one (`internal/artifact/covers.go`; the documents pass, decision 14). It is given as a field of the document write action. A revision that leaves it out keeps the header's existing list, and a revision that gives an empty list removes it. A document that describes no code leaves it out and is not refused for that.
- `checked_at`: the full id of the commit on the target branch that the document was last checked against. The run that publishes the document sets it to the target branch commit that run started from. No role types it.
- `built`: how much of what the document describes the code does — `proposed`, `partly built` or `built`, and no other value. It is carried by designs, specifications, decisions, part descriptions and guides, and refused on the brief, goals, non-goals and rules, which state intent rather than describe code. A revision that leaves it out keeps it. A document without it is put on the list of documents due as needing review until its owner writes it. There is no value for a document that is only history: `history` is refused like any other value. Such a document is retired into the history folder instead, as the section on retiring below says.

A person editing a header by hand may set any of these, and is held to the same check. A header is refused when its `covers` names a path that does not exist at the commit being checked, or when its `checked_at` is not a commit on the target branch. Invariants are not given these fields: their scope is read as what they cover.

### Where a document sits

`parent` names the one existing document this one sits under in the document tree. It is given as a field of the document write action, and a revision that leaves it out keeps it. A write is refused when the parent names no document in the set, names the document itself, or sits under the document being written, which would make the tree a loop.

Every write puts a `Part of:` line directly under the title, naming the chain of parent ids from the top of the tree down to the document's own parent, joined by ` > `. The line is the harness's, not the owner's: each write drops whatever line stood there and writes it again from the parents as they stand, and a document with no parent has none. Invariants carry no such line.

### Retiring

A document that has stopped applying is retired rather than revised. The harness moves its file into `docs/history`, under the folder named after its home, so a guide in a folder inside `docs/guides` moves to `docs/history/guides` and a goals document under `docs/product/goals` to `docs/history/product`. It clears the document's `covers`, `checked_at` and `parent`, and records the reason as its changed line. A retired document is never revised again, and its id still resolves, because the history folders are read with the rest of the set. A retire is refused while any Markdown file outside `docs/history` links to the document, and the refusal names each one. This is `internal/artifact/history.go`, with the linking files found by `internal/doclink`.

## Kinds

The kind decides who owns a document. There are eleven.

| Kind | Owner | What it states |
| --- | --- | --- |
| `brief` | Lead Product Manager | What the product is, who it is for, and what finished means. |
| `goals` | Lead Product Manager | Goals under a `Goals` heading, each supporting the brief. |
| `non-goals` | Lead Product Manager | What a version deliberately does not do, under a `Non-goals` heading. |
| `rules` | Lead Product Manager | Standing rules the operator gave as directives, under a `Rules` heading. |
| `overview` | architect | The top of the document tree: what the product is, who it serves, its main goals, and each part, each linking down. |
| `design` | architect | How what the goals ask for gets built. |
| `specification` | architect | A normative statement a design rests on, such as this one. |
| `decision` | architect | How something was decided, what was decided against, and what that cost. |
| `part` | architect | How one part of the product works now, for whoever is about to change it, in six fixed sections. |
| `guide` | architect | How to use or run the product, for a person; filed in the guides folder or a folder inside it. |
| `invariant` | architect | A durable constraint the whole repository is held to, kept in the invariants directory's own form. |

The Lead Product Manager's role key in configuration and revision logs is `product-manager`; the name a person reads is Lead Product Manager.

**Rules** serve the goal that user directives are durable, discoverable, and enforceable whichever agent received them. Each rule is one top-level list entry under a heading whose whole text is `Rules`, and names the directive it came from. A rules document states no goals and is not reported for it. Every role reads it as product intent and applies it to its own work. A rules document that a message intake query names by its path, wherever the project files it, is the exception: it is read by the message reader at the commit the query run records, as [scheduled message intake](scheduled-message-intake.md) says, and is not delivered to every role as product intent. This contract names no fixed place for such a document, because the project chooses one.

**The overview** is one document, filed at `docs/overview.md` with the id `overview`. An overview filed anywhere else, and a document of another kind at that file, are each refused from the set. It names no parent and covers no code. Once it exists, a new document of any other kind names a parent, and a creation that names none is refused, saying which parent its kind usually takes; the invariant aside. The overview restates the brief and the goals and adds no intent, so its revisions follow the designs approval policy, with one exception: its first real version waits for the operator's approval whatever that policy says. That first version is the write creating it, or, where the overview is still the starting page setup wrote, the first revision of that page (`internal/artifact/overview.go`; the documents pass, decision 11).

**Part descriptions and guides** describe the product as built. A part description need not trace to the brief, and is held to its six sections and a size limit below its header. A guide supports nothing and is refused if it names something it supports; it names the code it covers, and a developer whose change makes one untrue corrects it in the same change.

**Invariants** are written through the same action, confirmation and reviewed run as the architect's other documents, but keep their own directory's form: the file name is the id, and the frontmatter records no kind and no approvals. An ordinary document file claiming the kind is refused.

An earlier revision of this contract listed a `guidance` kind for advice that states nothing to check against. The code has no such kind. The goals directory's *Writing a goal* is therefore still filed as `non-goals` and reported for stating none, until a guidance kind is designed and built.

## How a document reaches the repository

1. **Written by its owner.** A role writes a document only of a kind it owns, as a typed write from its conversation: the whole document, or, when revising one, the new text of one section named by its heading, with the rest left exactly as it is. The harness generates the frontmatter and records the revision under the owning role. Any other role proposes an amendment to the owner and waits.
2. **Checked before it is recorded.** The body is checked for a coined word or joined word the register of terms does not define, and for a link to a file or heading that is not there. Either refuses the write back to the writer in the same message, naming each one and its line; nothing is recorded. A check that cannot be run at all lets the write through with a notice to the writer, and the run landing it still runs every check.

   A document held until a work item closes is the one exception for links. It may link to what that item lands, so a link that leads nowhere does not refuse it: the writer is told each such link and its line in the answer to its write, while it still holds the reasoning, and a coined word still refuses it. When the hold lifts, its links are checked again against the target branch as it stands then, not the checkout it was written from. The check reads the local target branch where it holds the commit the item's change landed on, and otherwise the last copy fetched from GitHub where that holds it. Where neither does yet, the document stays held, the writer is told why, and it is checked at a later message; it is never handed back because a branch was behind. An item closed with no recorded landing is checked against the local branch as it stands. A link that still leads nowhere hands the document back to its writer naming each one and its line, gives back its place among the held documents, and opens no run, so it is not one of the three returned runs in point 5. A check that cannot be run at that point, as in a project that keeps its documents in a repository of their own, lets the document go on with a notice to the writer. Why, and what was rejected, is rule 8 of [the route for landing documents](document-landing-route.md#the-rules).
3. **Confirmed as its kind's approval policy says.** An approval is never recorded by editing a document by hand.
   - **The architect's documents** — overview, design, specification, decision, part description, guide and invariant. Where the designs approval policy is automatic, the harness confirms the revision without asking the operator and records, under its own name, the policy that confirmed it. Otherwise the operator approves it with the harness's approve command, recorded against that revision. The overview's first real version is the exception: it always waits for the operator's approval.
   - **The Lead Product Manager's documents** — brief, goals, non-goals and rules, whether she creates the document or revises it. Each is confirmed by one of three cases, and no approval setting confirms one on its own:
     - *Marked consistent with intent,* with its directing work item opening the reason. The harness confirms it without asking the operator, whatever the kind's approval setting, under the authority the operator gave her on September 26. The approval is recorded as hers, naming her and the directing item, never as the operator's, and it is refused where it would be attached to any revision other than the one she marked.
     - *Marked as a change of fundamental intent.* It always waits for the operator's approval, whatever the kind's approval setting.
     - *Not marked.* It waits for the operator's approval, whatever its kind and whatever its kind's approval setting.

   The test for which mark applies is the one in [who approves a change to intent](../decisions/who-approves-a-change-to-intent.md): a change that would make the goals admit work they refused, or refuse work they admitted, is fundamental, and any other change is consistent. A document that is not marked waits for the operator because only the Lead Product Manager can say that a change leaves intent where it was. Where she has not said so, the harness has no grounds to treat the change as consistent, and the operator decides. This adds no routine approval for him: any change she marks consistent is still confirmed without him. An earlier design let an unmarked non-goals or rules document follow its kind's approval setting; that was dropped because it let a setting stand in for her judgment.
4. **Landed through a run of its own.** A confirmed or approved document lands through a run that changes exactly that file and nothing else. The project's declared checks for documents run on it, or every configured check where it declares none, and an independent reviewer judges it before it is integrated the way any change is, through the pull request and the merge queue where those are enabled. No developer rewrites it.
5. **Returned to its writer when the document fails.** The findings go back to the conversation that wrote the document when its run's checks fail, when its reviewer refuses it, or when its change conflicts with the target branch while it is being landed onto a target branch that has moved since the run began; a conflict names the conflicting paths. A document that would change a file a document run may not write is refused and returned the same way. Revising it there opens a fresh run. After three returned runs for one document in one conversation, automatic publication of it stops and the writer revises its plan. What the writer sends next is decided one of two ways:
   - A revision written against a newer copy of the document on the target branch than the last returned run used starts a fresh count, so a document whose publication stopped can be sent again once its writer has rewritten it from the copy there now.
   - Any other revision is kept and not sent. It is held for the development manager, with what each of the returned runs said beside it, each named by its run. She releases it for exactly one reviewed run, which starts at the writer's next message, or declines it with a reason the writer is told; a declined revision gives its waiting place back. If the released run is returned, the writer's next revision is held again. A revision the writer sends while one is held takes the held one's place. Why a person is not asked, and what else was rejected, is in [the route for landing documents](document-landing-route.md#the-rules).

   A run stopped by something outside the work, such as the machine being busy, is not a return: the same text is tried again, up to three runs in all, and if the last of those stops the same way it is held for the development manager to decide.
6. **Held for the development manager when the target branch's copy changed before the run began.** When a run's checkout is cut from the target branch, the harness compares the document there with the copy its text was written against. If they differ, the run stops before anything is committed, the harness does not start it again on its own, and it is held for the development manager; its record names the document, the commit the text was written against, and the commit the target branch has now. She either retries it or retires it. A retry starts a fresh run of the same text and closes the earlier run's pull request; it is refused before any run starts when the target branch already carries a later confirmed revision of the same document, and the refusal names that revision and when it was confirmed. Retiring closes the run's pull request and lands nothing. Whatever the writer still has to say is a fresh revision written from the target branch's copy. Only this check holds a run in this way: a conflict found later, while the change is being landed, is a return under point 5.
7. **Bounded while waiting.** Each document keeps one waiting revision: a newer revision of a document whose run has not started replaces the one waiting, and the writer is told which it replaced. Each role keeps at most eight documents waiting to land. A document written past that limit is not refused. It is kept, counted together with the documents held back from sending against a second limit of four, and sent once a waiting place frees, so its writer does not write it again. Only a write past both limits is refused with the reason, and then nothing is recorded. A document whose run has passed its checks and the independent review and waits only in a merge queue takes no waiting place; if the queue hands it back, it counts again. A document that waits only because epic mode will not publish it takes a place from every new document except one that answers an item of an open epic. A conversation's record keeps at most sixteen waiting documents, whatever each waits on. The numbers eight and four are held in `internal/artifact`; the counting is done with the conversation's record in `internal/runstate`.

This route leaves no uncommitted document in the primary checkout.

One exception remains. A project that keeps its product documents in a repository the harness does not integrate into, or that has no reviewer configured, cannot land a document through a reviewed run. There the write stops at the operator's working tree, the approval is recorded in the document's frontmatter against the revision it produced, and publication is the operator's own commit under their own identity. Until they commit, runs refuse to start over the uncommitted document, because the artifact homes are what runs read as context and a run based on intent that has not landed is worse than a run that waits. The surface that performed the write says so when it writes. In such a project today, a document the Lead Product Manager marked consistent is still put to the operator for approval. That is a known gap against point 3, not the design: point 3 applies there too, and only the publishing step is the operator's.

## What the harness enforces

Enforced in code, whatever a configuration or a role's instructions say:

- the kind list above, and the owner of each kind; a write of a kind the writer does not own is refused;
- the short header on every write, with revision numbers that only rise and approvals that name a revision the document has had;
- the three `built` values, and `built` only on the kinds that carry it;
- a `covers` pattern that only the file name holds and that matches a file, and the ranking of which entry decides for a file;
- a `parent` that names an existing document, not the document itself, and no loop; and the `Part of:` line written by the harness from the parents as they stand;
- the one overview at its own file, a parent on every other new document once it exists, and its first real version waiting for the operator;
- retiring into the history folder, refused while any file outside it links to the document;
- the word and link checks, before anything is recorded, except that a link leading nowhere does not refuse a document held until a work item closes;
- for such a held document, its links checked again against the target branch when its hold lifts, keeping it held while no copy of the branch holds the item's landing, and handing it back with no run where a link still leads nowhere;
- for the architect's documents, confirmation by the designs approval policy, recorded under the harness with the policy that confirmed it;
- for every document the Lead Product Manager owns, created or revised, the three cases in point 3: confirmed without the operator only when she marked it consistent with intent with its directing item opening the reason, that approval recorded as hers naming her and the item and refused on any other revision; and held for the operator, whatever the kind's approval setting, when it is marked fundamental or not marked;
- that a landing run changes only the one document;
- that a failing check, a refusing reviewer, a conflict found while landing, and a file a document run may not write each return the document to its writer, a conflict naming its paths;
- the bound on documents waiting to land;
- the stop after three returned runs, with a fresh count for a revision written against a newer copy of the document on the target branch than the last returned run used, and any other revision held until the development manager releases it for one run or declines it;
- that a run stopped by something outside the work is tried again with the same text at most three times in all before it is held for the development manager;
- that a run whose document's copy on the target branch changed before its checkout was cut stops before anything is committed and is not started again by the harness, and that a retry of it is refused when the target branch already carries a later confirmed revision of the same document;
- that runs refuse to start over an uncommitted document in an artifact home.

Left to the roles: what a document says, which `built` value is true of it and where it sits in the tree, whether a stopped document is ready to try again, which the development manager decides and records, and whether a revision is consistent with intent, which the Lead Product Manager decides and records.