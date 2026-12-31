---
id: artifact-contract
kind: specification
title: 'The artifact contract: specification shape and identity'
supports:
    - v1-harness-design
covers:
    - internal/artifact
checked_at: aebc0c6720fdfceee5e0b08d194e1128b6d84473
built: built
parent: documents
status: active
revision: 23
changed:
    action: amended
    by: architect
    at: 2026-12-31T20:28:59.081707Z
    reason: 'The contract left out header fields the code keeps and left the built mark to the owning role alone. Read against main at aebc0c672: it now says the daily reading of the code also sets built and the weekly header change writes it; describes passages, evidence, outcomes, open_edits, settled and impact; says a settle moves no line of the short header; and says which writes wait for the operator whatever their mark or setting, which are handed back, and that a replaced conversation''s count of returned runs is kept. No rule of the code changes. No test was run.'
approved:
    policy: approvals.designs
    revision: 23
    by: harness
    at: 2026-12-31T20:28:59.081707Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 459, for document-459.1 under the automatic approval policy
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
- `changed`: the latest revision that said something, with who made it under which role, when, why and, for the brief and goals, the intent it was marked with; a revision that only gives goals their identifiers, only places the document, or only settles open edits never replaces it;
- `amended`: the latest amendment, supersession or retirement, where that is not the changed one;
- `approved`: the latest approval, naming the revision it was given for;
- `since`: how many revisions after that approval changed what was approved without being delegated.

Revision numbers only rise, an approval names a revision the document has had, and one revision is approved once. The status agrees with the latest revision. A header written in the older long form, listing every revision and approval, still reads, and the next write of that document shortens it. The design and the reasons are in [the documents pass](documents-pass.md), decision 3.

A revision that only places a document in the document tree is recorded as a placement, not an amendment. The harness decides this itself from what it is about to write, whatever the writer called the write: a revision is a placement when the text below the header is exactly what it was apart from the `Part of:` line, the header differs only in `parent`, `built` and being shortened, with the kind, title, `supports`, `covers`, `checked_at` and status unchanged, at least one of `parent` or `built` differs from the header it replaces, and the write gives no outcomes, no evidence and no account of what it affects. Nothing a role says makes a revision a placement. A placement raises `revision` and moves none of `changed`, `amended` or `since`. The stale report does not count it as a change for anything downstream, and does not count it as the owner having read what changed upstream. On a document the Lead Product Manager owns, a placement carries the intent mark an amendment would, and is confirmed by the same three cases as any of her revisions (point 3 below). A document sent again with neither `parent` nor `built` changed is not a placement: it is an ordinary revision, which replaces `changed`. Why placements are kept apart from amendments is in the documents pass, decision 4.

A revision that only settles open edits changes no text. It raises `revision` and moves none of `changed`, `amended` or `since`, and it records no approval.

### Fields that name code, and how much of it is built

Three header fields say what code a document describes and how much of that code exists. What they are for is in [design document upkeep](design-document-upkeep.md) and the documents pass; this contract states what is checked of them.

- `covers`: a list of repository paths, each a file, a folder, or a pattern. A folder covers everything under it. A pattern is a folder followed by a file name holding `*`, and names the files directly in that folder that match it, not those in folders below it; only the file name may hold pattern characters, and a pattern that matches no file is refused when it is written. Where entries in two documents both match one file, the more specific entry decides: a file beats a pattern, a pattern beats a folder, and a deeper folder beats a shallower one (`internal/artifact/covers.go`; the documents pass, decision 14). It is given as a field of the document write action. A revision that leaves it out keeps the header's existing list, and a revision that gives an empty list removes it. A document that describes no code leaves it out and is not refused for that.
- `checked_at`: the full id of the commit on the target branch that the document was last checked against. The run that publishes a document that covers code sets it to the target branch commit that run started from, and the weekly header change below moves it on. No role types it.
- `built`: how much of what the document describes the code does — `proposed`, `partly built` or `built`, and no other value. It is carried by designs, specifications, decisions, part descriptions and guides, and refused on the brief, goals, non-goals and rules, which state intent rather than describe code. A revision that leaves it out keeps it. There is no value for a document that is only history: `history` is refused like any other value. Such a document is retired into the history folder instead, as the section on retiring below says.

**Who sets `built`.** Two things do. The role that owns the document gives it in a write. The daily check of documents also reads the code for a document whose mark may be wrong, and records its answer in the record of document checks. The newer of the two stands. A document without a mark is put on the list of documents due as needing review until one of them gives it. [What is built and what is only wanted](what-is-built-and-what-is-wanted.md) says when a mark is in question and what the reading is asked.

**The weekly header change.** Once a week the harness lands one change of its own through a reviewed run, which may edit three things in a document's file and nothing else:

- `checked_at`, moved to a later commit at which the document was found still true;
- `built`, written where the header has none and a check gave a value, or replaced where the daily reading answered with another value and no statement by the owner is newer. Either is written only where the document still says on the target branch what it said when it was read;
- the `Part of:` line, where it no longer matches the chain of parents.

It is no role's revision: it raises no `revision`, records no approval and moves no other line of the header (`internal/doccheck/headers.go`).

A person editing a header by hand may set any of these three fields, and is held to the same check. A header is refused when its `covers` names a path that does not exist at the commit being checked, or when its `checked_at` is not a commit on the target branch. Invariants are not given these fields: their scope is read as what they cover.

### Fields about agreed passages

A passage is a paragraph or a list entry at the top level of a document's text. Its address is the anchor of the nearest heading above it and its place under that heading, counting from 1, such as `rules-that-must-hold/3`. A passage is agreed where a heading above it, at any level and leaving out any section number, is one of these:

| Kind | Headings whose passages are agreed |
| --- | --- |
| `goals` | Goals |
| `non-goals` | Non-goals |
| `rules` | Rules |
| `part` | Rules that must hold |
| `design`, `decision` | Decision, The ruling |
| `invariant` | Must hold |

In a document of any kind but an invariant, the owning role may also mark a passage agreed where no such heading covers it. An invariant's file keeps its own form and carries none of the fields below.

- `passages`: one entry for each agreed passage, with its identity, such as `p12.3`, its address, its first words, the revision that last changed its words, and whether its owner marked it agreed. The harness alone writes it. When a revision carries text, each agreed passage is matched with the ones the header held, and keeps its identity where the match is certain. Where passages are left on both sides that cannot be matched for certain, the write is refused, naming each, until the role says which continues which. [Passage identity](passage-identity.md) gives the rule for a match.
- `evidence`: what would show an agreed passage true. Each entry has a name used once in the document, the passage, a kind, and what it names: `check`, a check the project declares for its main branch, exactly as configured, with an optional test; `judgment`, what a person or the reviewer is to look at; or `outside`, a system outside the repository, with the role that reads it. The owning role adds and removes entries, and a revision that names none keeps them. A write is refused where an entry names a passage that is not agreed, a check the project does not declare or a test in no file Git tracks; where a passage that stops being agreed still has entries; and where an entry removed is one a standing `already-true` outcome names. The header never holds an entry's result. [Verification made real](verification-made-real.md) says where results are read from.
- `outcomes`, on the `changed` line: what became of each agreed passage that revision changed, added or removed, one entry for each, in one of seven words: `already-true`, `existing-work`, `new-work`, `replaced`, `declined`, `wording-only` or `open`. A revision that leaves one out, gives two, or names something that does not exist is refused. A creation owes none.
- `open_edits`: each edit whose outcome is still `open`, with its revision, its passage, the role that moves it next and when it was opened. An entry leaves when the owning role settles it, or when a later revision changes that passage in more than wording.
- `settled`: the outcome later given to an edit that was open. [What became of each edit](edit-outcomes.md) gives the rules for these three fields.
- `impact`, on the `changed` line: the writer's account of what a change to agreed passages affects. A revision that changes one with any outcome but `wording-only` answers for everything the harness finds depends on it, and is refused naming what is missing. Where one of four reasons applies, the account asks the operator exactly one question. [Impact before work](impact-before-work.md) gives the reasons and the checks.

`outcomes` and `impact` belong to the revision that carries them. They leave the header with its line when a later revision replaces it, and stay in the file's Git history. The limits on all these fields are in rule 6 of [the Documents part](../parts/documents.md#rules-that-must-hold).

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
2. **Checked before it is recorded.** The body is checked for a coined word or joined word the register of terms does not define, and for a link to a file or heading that is not there. Either refuses the write back to the writer in the same message, naming each one and its line; nothing is recorded. A check that cannot be run at all lets the write through with a notice to the writer, and the run landing it still runs every check. The checks on agreed passages, their outcomes, their evidence and the account of what a change affects, described under Identity above, refuse a write the same way.

   A document held until a work item closes is the one exception for links. It may link to what that item lands, so a link that leads nowhere does not refuse it: the writer is told each such link and its line in the answer to its write, while it still holds the reasoning, and a coined word still refuses it. When the hold lifts, its links are checked again against the target branch as it stands then, not the checkout it was written from. The check reads the local target branch where it holds the commit the item's change landed on, and otherwise the last copy fetched from GitHub where that holds it. Where neither does yet, the document stays held, the writer is told why, and it is checked at a later message; it is never handed back because a branch was behind. An item closed with no recorded landing is checked against the local branch as it stands. A link that still leads nowhere hands the document back to its writer naming each one and its line, gives back its place among the held documents, and opens no run, so it is not one of the three returned runs in point 5. A check that cannot be run at that point, as in a project that keeps its documents in a repository of their own, lets the document go on with a notice to the writer. Why, and what was rejected, is rule 8 of [the route for landing documents](document-landing-route.md#the-rules).
3. **Confirmed as its kind's approval policy says.** An approval is never recorded by editing a document by hand.
   - **The architect's documents** — overview, design, specification, decision, part description, guide and invariant. Where the designs approval policy is automatic, the harness confirms the revision without asking the operator and records, under its own name, the policy that confirmed it. Otherwise the operator approves it with the harness's approve command, recorded against that revision. The overview's first real version is the exception: it always waits for the operator's approval.
   - **The Lead Product Manager's documents** — brief, goals, non-goals and rules, whether she creates the document or revises it. Each is confirmed by one of three cases, and no approval setting confirms one on its own:
     - *Marked consistent with intent,* with its directing work item opening the reason. The harness confirms it without asking the operator, whatever the kind's approval setting, under the authority the operator gave her on September 26. The approval is recorded as hers, naming her and the directing item, never as the operator's, and it is refused where it would be attached to any revision other than the one she marked. The mark does not hold for three writes, which wait for the operator however they are marked, and she is told why: creating the brief or a goals document; adding or removing a goal; and revising the brief or a goals document that was not approved as it stood before. A write marked consistent whose reason names no directing item, where that is all that keeps it from being hers, is handed back to her to correct and never waits for him.
     - *Marked as a change of fundamental intent.* It always waits for the operator's approval, whatever the kind's approval setting.
     - *Not marked.* It waits for the operator's approval, whatever its kind and whatever its kind's approval setting. A retire carries no mark, so retiring one of these documents waits for him too.
   - **A revision that asks the operator a question,** whoever owns the document. It is confirmed only by his answer, whatever its kind's approval setting. A write that asks one and is marked consistent with intent is refused.
   - **A settle of open edits,** whoever owns the document. What became of an edit is the owning role's to say, so nobody is asked to approve it and no approval is recorded. Only where no reviewed run can carry it, the exception at the end of this section, does it wait until the operator agrees to it being written into his checkout.

   The test for which mark applies is the one in [who approves a change to intent](../decisions/who-approves-a-change-to-intent.md): a change that would make the goals admit work they refused, or refuse work they admitted, is fundamental, and any other change is consistent. A document that is not marked waits for the operator because only the Lead Product Manager can say that a change leaves intent where it was. Where she has not said so, the harness has no grounds to treat the change as consistent, and the operator decides. This adds no routine approval for him: a change that is hers to mark consistent is still confirmed without him. An earlier design let an unmarked non-goals or rules document follow its kind's approval setting; that was dropped because it let a setting stand in for her judgment.
4. **Landed through a run of its own.** A confirmed or approved document lands through a run that changes exactly that file and nothing else; a retire's run removes the file from its old place and writes it in the history folder. The project's declared checks for documents run on it, or every configured check where it declares none, and an independent reviewer judges it before it is integrated the way any change is, through the pull request and the merge queue where those are enabled. No developer rewrites it.
5. **Returned to its writer when the document fails.** The findings go back to the conversation that wrote the document when its run's checks fail, when its reviewer refuses it, or when its change conflicts with the target branch while it is being landed onto a target branch that has moved since the run began; a conflict names the conflicting paths. A document that would change a file a document run may not write is refused and returned the same way. Revising it there opens a fresh run. After three returned runs for one document in one conversation, automatic publication of it stops and the writer revises its plan. A conversation that replaces an earlier one takes over its waiting documents and its count of returned runs, so starting afresh does not start the count again. What the writer sends next is decided one of two ways:
   - A revision written against a newer copy of the document on the target branch than the last returned run used starts a fresh count, so a document whose publication stopped can be sent again once its writer has rewritten it from the copy there now.
   - Any other revision is kept and not sent. It is held for the development manager, with what each of the returned runs said beside it, each named by its run. She releases it for exactly one reviewed run, which starts at the writer's next message, or declines it with a reason the writer is told; a declined revision gives its waiting place back. If the released run is returned, the writer's next revision is held again. A revision the writer sends while one is held takes the held one's place. Why a person is not asked, and what else was rejected, is in [the route for landing documents](document-landing-route.md#the-rules).

   A run stopped by something outside the work, such as the machine being busy, is not a return: the same text is tried again, up to three runs in all, and if the last of those stops the same way it is held for the development manager to decide.
6. **Held for the development manager when the target branch's copy changed before the run began.** When a run's checkout is cut from the target branch, the harness compares the document there with the copy its text was written against. If they differ, the run stops before anything is committed, the harness does not start it again on its own, and it is held for the development manager; its record names the document, the commit the text was written against, and the commit the target branch has now. She either retries it or retires it. A retry starts a fresh run of the same text and closes the earlier run's pull request; it is refused before any run starts when the target branch already carries a later confirmed revision of the same document, and the refusal names that revision and when it was confirmed. Retiring closes the run's pull request and lands nothing. Whatever the writer still has to say is a fresh revision written from the target branch's copy. Only this check holds a run in this way: a conflict found later, while the change is being landed, is a return under point 5.
7. **Bounded while waiting.** Each document keeps one waiting revision: a newer revision of a document whose run has not started replaces the one waiting, and the writer is told which it replaced. A settle and a waiting revision of the same document are joined into one instead, so neither loses what the other said. Each role keeps at most eight documents waiting to land. A document written past that limit is not refused. It is kept, counted together with the documents held back from sending against a second limit of four, and sent once a waiting place frees, so its writer does not write it again. Only a write past both limits is refused with the reason, and then nothing is recorded. A document whose run has passed its checks and the independent review and waits only in a merge queue takes no waiting place; if the queue hands it back, it counts again. A document that waits only because epic mode will not publish it takes a place from every new document except one that answers an item of an open epic. A conversation's record keeps at most sixteen waiting documents, whatever each waits on. The numbers eight and four are held in `internal/artifact`; the counting is done with the conversation's record in `internal/runstate`.

This route leaves no uncommitted document in the primary checkout.

One exception remains. A project that keeps its product documents in a repository the harness does not integrate into, or that has no reviewer configured, cannot land a document through a reviewed run. There the write stops at the operator's working tree, the approval is recorded in the document's frontmatter against the revision it produced, and publication is the operator's own commit under their own identity. Until they commit, runs refuse to start over the uncommitted document, because the artifact homes are what runs read as context and a run based on intent that has not landed is worse than a run that waits. The surface that performed the write says so when it writes. In such a project today, a document the Lead Product Manager marked consistent is still put to the operator for approval. That is a known gap against point 3, not the design: point 3 applies there too, and only the publishing step is the operator's.

## What the harness enforces

Enforced in code, whatever a configuration or a role's instructions say:

- the kind list above, and the owner of each kind; a write of a kind the writer does not own is refused;
- the short header on every write, with revision numbers that only rise and approvals that name a revision the document has had;
- the three `built` values, and `built` only on the kinds that carry it;
- that the weekly header change edits only `checked_at`, `built` and the `Part of:` line, and replaces a `built` value only where it names the value it replaces;
- a `covers` pattern that only the file name holds and that matches a file, and the ranking of which entry decides for a file;
- the identity of each agreed passage, written by the harness alone, and the refusal of a revision whose agreed passages cannot be matched for certain;
- exactly one outcome for each agreed passage a revision changes, and an account of what a change in more than wording affects, with at most one question;
- evidence only for an agreed passage, naming a check the project declares where it names one;
- a `parent` that names an existing document, not the document itself, and no loop; and the `Part of:` line written by the harness from the parents as they stand;
- the one overview at its own file, a parent on every other new document once it exists, and its first real version waiting for the operator;
- retiring into the history folder, refused while any file outside it links to the document;
- the word and link checks, before anything is recorded, except that a link leading nowhere does not refuse a document held until a work item closes;
- for such a held document, its links checked again against the target branch when its hold lifts, keeping it held while no copy of the branch holds the item's landing, and handing it back with no run where a link still leads nowhere;
- for the architect's documents, confirmation by the designs approval policy, recorded under the harness with the policy that confirmed it;
- for every document the Lead Product Manager owns, created or revised, the three cases in point 3: confirmed without the operator only when she marked it consistent with intent with its directing item opening the reason and it is not one of the three writes no mark can make hers, that approval recorded as hers naming her and the item and refused on any other revision; and held for the operator, whatever the kind's approval setting, when it is marked fundamental or not marked;
- that a revision asking the operator a question is confirmed only by his answer, and that a settle records no approval;
- that a landing run changes only the one document;
- that a failing check, a refusing reviewer, a conflict found while landing, and a file a document run may not write each return the document to its writer, a conflict naming its paths;
- the bound on documents waiting to land;
- the stop after three returned runs, counted across a conversation and the ones it replaced, with a fresh count for a revision written against a newer copy of the document on the target branch than the last returned run used, and any other revision held until the development manager releases it for one run or declines it;
- that a run stopped by something outside the work is tried again with the same text at most three times in all before it is held for the development manager;
- that a run whose document's copy on the target branch changed before its checkout was cut stops before anything is committed and is not started again by the harness, and that a retry of it is refused when the target branch already carries a later confirmed revision of the same document;
- that runs refuse to start over an uncommitted document in an artifact home.

Left to judgment:

- the owning role decides what a document says, where it sits in the tree, what became of each edit, which evidence shows a passage true, and which of the four reasons applies to what a change affects;
- the owning role and the daily reading of the code each say which `built` value is true, as [Fields that name code](#fields-that-name-code-and-how-much-of-it-is-built) sets out;
- the development manager decides and records whether a stopped document is ready to try again;
- the Lead Product Manager decides and records whether a revision of her documents is consistent with intent.