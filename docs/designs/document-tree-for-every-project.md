---
id: document-tree-for-every-project
kind: design
title: 'A document tree for every project: the architect builds it, the project''s own checks hold it, and setup starts it'
supports:
    - v1-goals
covers:
    - internal/doctree
    - internal/artifact
checked_at: 9c9dce5406a50f087bb6d28c195747980ebb8485
built: built
parent: documents
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-28T03:59:23.236234Z
    reason: 'The Build pieces section said pieces 2 and 3 were not built. Read at main c2ec8c23: both are, landed December 11, 2026 as yoyodyne-p4zy and yoyodyne-xka9. The section now names where each is in the code, says that the design''s account of the code dates from before they landed, and the header says built. No decision changes.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-28T03:59:23.236234Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7456, for document-7456.1 under the automatic approval policy
---
# A document tree for every project

Part of: overview > documents

## What this is for

This repository's documents form one tree under an overview: every document names one parent, a parent links to each child, and a check holds the rules ([the documents pass design](documents-pass.md), decisions 11 to 14). All of that works only here. The shipped architect instructions never mention the tree, the check that fails is a Go test over this repository's own files, `yoyo document tree` prints what it finds and succeeds whatever it finds, and setup writes no overview. A project in any other language gets none of it.

The operator decided on December 8, 2026 at about 16:45 PST that every project gets the tree (the feature, yoyodyne-336t). This design answers the three questions recorded there: what the shipped instructions must say, how a project in any language holds itself to the tree through its own declared checks, and what setup writes so a new project starts with an overview. It names three build pieces.

It serves the goal of a traceable chain from the brief through goals, designs and work, because the tree is how a reader walks from the overview to the document behind a change. It must not break the goal that any language is supported, so nothing here asks a project to run Go; the goal that a newcomer gets a first run from the readme alone, so setup does the starting work; or the goal that development runs nearly autonomously, so the owner approves the overview once and nothing else.

## What it rests on

Read on main at dff2bb5a on December 8, 2026: `internal/doctree/doctree.go`, `internal/cli/documenttree.go`, `internal/cli/document_tree_repository_test.go`, `internal/cli/artifact_check.go`, `internal/cli/init.go` (which `yoyo setup` runs through `initializeProject`), `internal/config/intent.go`, the `document_checks` setting in `internal/config/config.go`, `internal/artifact/overview.go`, and the shipped architect instructions at `internal/config/builtin/v1/personas/architect.md`. Not read: the approval code in `internal/artifact/publication.go`, `internal/doctor`, the scaffold in `internal/config`, and the shipped Lead Product Manager instructions. Each build piece reads the code it changes first.

What that code holds today:

- The rules live in `internal/doctree`, which reads documents, headers and Git and calls no model. `Report.Failing` decides what fails: the history rule always, the other rules once every document is placed, the `Part of` line never.
- Only `TestThisRepositoryDocumentTreeHolds` fails on them, and only for this repository.
- `yoyo artifact check` is the command an owner runs after editing: it reads every governed document and exits non-zero on any defect. It does not run the tree check. A project that keeps its documents in a companion intent repository already runs it on every landing there, because `intent.checks` defaults to `yoyo artifact check --intent .`.
- `document_checks` is the list a document landing runs in place of the ordinary checks. A project that names none runs its full checks.
- Setup writes the configuration and an index file for each document folder, and no document.

## Decisions

### 1. The shipped instructions tell both owners to keep the tree

The architect's shipped instructions gain the section below, word for word, after "Designing for health and finishing". They are the same for every project, so they say nothing about this repository.

> ## Keeping the document tree
>
> - The documents form one tree under the overview, `docs/overview.md`. Every document but the overview names exactly one parent in its header, and every parent links to each of its children with one line saying what the child covers.
> - While the overview is still the one setup wrote, and the brief and at least one goals document are approved, write its first real version: what the product is, who it serves, its main goals, and each part in a paragraph or two, each linking down. That first version waits for the owner's approval; later ones follow the approval setting for designs.
> - Name a parent on every document you create. A part description sits under the overview; a design, decision or guide sits under the part description it is about; detail split out of a document that outgrew its size sits under that document.
> - After a document lands under a parent you own, add the parent's line linking down to it in your next revision of that parent. `yoyo document tree` lists every parent missing such a line.
> - Where the tree check reports documents with no parent, place them, smallest first, and say in your reply which are left. A document over its level's size limit is split before it is placed.

The Lead Product Manager's shipped instructions gain the same rule for the documents she owns, in one paragraph: the brief names the overview as its parent, every other goals, non-goals or rules document names the brief, and the brief links down to each of them.

Rejected: leaving this to an epic or a work item, as this repository did, because a new project has neither, and the item asking for it would have to be written by somebody who already knows the tree exists.

### 2. `yoyo artifact check` runs the tree check, and setup puts it in the document checks

`yoyo artifact check` runs the tree check beside what it already reads and reports each finding with the role that owns the document to fix, as it does for every other defect. It fails on the same findings `Report.Failing` names, with the change in decision 4. While any document has no parent, or there is no overview, only the history rule fails, and the output says how many documents are still to place. From the landing that places the last one, the other rules fail. This is decision 14 of the documents pass design applied to every project unchanged.

For a new project the switch is on from the start: setup writes the overview (decision 3), nothing else exists, and every document after it is written with a parent (decision 5). For a project that already has documents and no tree, the check reports until the architect has placed them, which is the path this repository is taking.

The rule that no code file is covered by two part descriptions is reported and never failed by `yoyo artifact check`, because a code change can break it, and a document landing that fails over a code change would hold up an unrelated document. This repository's own test keeps failing on it, as decision 14 says.

Setup writes `yoyo artifact check` as the project's `document_checks` when the project names none, so every document landing runs it. It is not added to `checks`: a developer's change may not touch a governed document, and a check that failed every developer run over a document the developer cannot mend is the failure `internal/governeddoc` was built to end. Where a project already names `document_checks` without it, `yoyo doctor` says so and names the line to add; setup does not rewrite a list the project wrote.

The command runs where the harness runs it, in the candidate's checkout, with the harness's own `yoyo` reachable, exactly as `intent.checks` already does. A project needs nothing in its own language for it.

Rejected: making `yoyo document tree` exit non-zero, because every other listing command reports and exits zero, and an owner would then have two commands to learn for one question. Rejected: a Go test shipped into each project, because a project in another language cannot run it. Rejected: the harness running the tree check on every landing whatever the project declares, because a project's checks are what it declares, and the project can see and change this one in its configuration.

### 3. Setup writes a starting overview

Where setup writes into the repository, or into the companion intent repository, it writes `docs/overview.md` if no file is there, as it writes the folder indexes: never over an existing file, `--force` included. With `--external` and no intent repository nothing is written into the repository, so no overview is written either; `yoyo doctor` reports it missing, and the architect's first write creates it under the existing rule.

The starting overview is a short document of kind `overview` with the product's id as its title. It says in two sentences that the brief and goals are not written yet and that the architect replaces this page once they are approved, and it links to the product home's index. Its header records it as created by the harness at setup, with the reason `written by yoyo setup; the architect replaces it once the brief and goals are approved`, and as approved by the operator, because running setup is his own act. It names no parent and covers no code.

The brief is then created with the overview as its parent, so the product home is placed from its first write.

Rejected: writing no overview and letting the architect create it later, because every document written before it would have no parent, and the check would stay in its reporting state until someone placed them by hand. Rejected: setup asking the owner to approve a starting page, because it holds nothing to approve.

### 4. A missing link down is reported, never failed

A document landing carries one file. A new document and its parent's line linking down to it therefore land separately, and whichever lands first is wrong: the parent's link fails the link check because the child is not there, or the child fails the rule that its parent links to it. If that rule failed, no new document could land in a fully placed tree.

So the rule that a parent links to each child is reported and never failed, like the `Part of` line. `yoyo document tree` lists each parent missing a line, and the instructions in decision 1 send its owner to add it. This changes decision 14 of the documents pass design for this repository too: `Report.Failing` leaves this rule out everywhere.

Rejected: the harness writing the parent's line itself, because the line says in words what the child covers, and the parent's owner chooses those words. Rejected: letting one document landing carry two files, because one file per landing is what lets each landing be reviewed as one owner's change.

Reporting alone did not get the lines written, so [a parent's missing child links reach its owner](missing-child-links-reach-their-owner.md) adds how the owner is told: the children a parent does not link to are named when the parent is written, and a missing link becomes a follow-up owned by the parent's owner a day after the child lands, which starts that owner's pass. The rule here is unchanged: a missing link still fails nothing.

### 5. Once an overview exists, a new document names a parent

Where the project has an overview, a write creating any document but the overview or an invariant that names no parent is refused when it is written, with the reason and the parent its kind usually takes. This catches the mistake while the writer still holds the reasoning, rather than at a landing. A revision of an existing document with no parent is not refused, so a project placing its old documents can do it one at a time.

### 6. The owner approves the real overview once

Today a write creating the overview waits for the owner's approval, and every later revision follows the setting for designs. With setup writing the starting page, the architect's first real version is a revision, so the rule becomes: a write to the overview waits for the owner's approval when no overview exists or when the one that exists is still the page setup wrote, recognised by its header's last change being setup's. Every revision after that follows the setting for designs. This repository is unaffected, because its overview is being created rather than revised.

## Which constraints are safety boundaries

None of these rules is a safety boundary. They keep the documents readable and traceable, and an owner who breaks one is told and mends it. The two boundaries the design keeps are existing ones: a developer's change never touches a governed document, which is why the tree check stays out of `checks`, and only the owner decides the overview's first real shape, which is why that one revision waits for him.

## Who owns it, restarts, and what anyone can see

The check calls no model and keeps no record, so a restart changes nothing: the next landing runs it again. Each finding names the owning role. The architect sees the unplaced count and missing links down at the start of her passes through `yoyo document tree`, and the owner sees a failed document landing on its run like any failed check. A project whose documents were written before this has no records to mend: it reports until placed.

## Build pieces

All three pieces are built, read at main c2ec8c23 on December 27, 2026. Where the opening of this design and the section on what it rests on say what is missing or what the code holds today, they describe the code as it was on December 8, 2026, before any piece landed.

- **Piece 1** landed on December 11, 2026 (yoyodyne-oxa3).
- **Piece 2** landed on December 11, 2026 (yoyodyne-p4zy). The approval rule and the refusal of a creation with no parent are in `internal/artifact/overview.go`, and `internal/artifact/publication.go` applies the first.
- **Piece 3** landed on December 11, 2026 (yoyodyne-xka9). The starting overview is written by `internal/cli/startingoverview.go`, the document check is named in `internal/config/scaffold.go`, the two reports are in `internal/doctor/doctor.go`, and both shipped instructions carry their text.

They were built in this order, because piece 3's starting overview needed piece 2's approval rule, or the architect's first real overview would have landed without the owner seeing it. What each one was to do:

1. **The tree check in `yoyo artifact check`.** `internal/cli/artifact_check.go` runs `checkDocumentTree` and reports each finding with its owner. `internal/doctree` leaves the rule that a parent links to each child out of `Failing` everywhere, and gives `yoyo artifact check` a way to leave out the rule that no file is covered by two part descriptions as well, while this repository's test keeps failing on that one. A test shows a new project with only an overview passing, a design with no parent failing once the overview is the only other document, and a project with unplaced documents failing only on the history rule.
2. **The overview's approval and the parent required at creation.** In `internal/artifact`: a write to an overview still recorded as setup's waits for the owner's approval; a creation naming no parent is refused where an overview exists, invariants and the overview left out.
3. **Setup, the doctor report and the shipped instructions.** Setup writes the starting overview where it writes the folder indexes, and the scaffold names `yoyo artifact check` in `document_checks` when the project names none; `internal/doctor` reports a missing overview and a `document_checks` list without the command; the architect's and the Lead Product Manager's shipped instructions gain the text in decision 1. A test runs setup in an empty repository in a language other than Go and then `yoyo artifact check`, which passes (`internal/cli/startingoverview_test.go`).

## What a reviewer can check

- In a new repository after `yoyo setup`, `docs/overview.md` exists, names no parent, and `yoyo artifact check` exits zero.
- Setup over a repository that already has `docs/overview.md` leaves it byte for byte as it was, with `--force` too.
- A new project's `document_checks` is `yoyo artifact check`, and its `checks` are unchanged by this design.
- Creating a design with no parent in a project with an overview is refused when written; revising an old unplaced one is not.
- A design that names a parent the parent does not link to lands, and `yoyo document tree` lists the missing line.
- With documents still unplaced, `yoyo artifact check` fails only on an edited history file.
- The architect's first revision of setup's overview waits for the owner; her second follows the setting for designs.
- The shipped architect instructions contain the section in decision 1 word for word.