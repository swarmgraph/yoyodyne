---
id: contradictions-across-branches
kind: design
title: 'Contradictions across branches: comparing a landed document with what it supports and links to, which of two is marked, and the conflicts list on real records'
supports:
    - v1-goals
built: proposed
parent: document-tree-as-the-specification
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-27T16:10:41.959943Z
    reason: 'Section 9 of the owner document page design says pieces 5 to 10 each need a child design before they are admitted (yoyodyne-fx0ry). This is piece 10''s, the last. A landed document is also compared with the documents it names as supporting it and the ones it links to, after its tree and within the question''s existing size bound. It is never compared with the documents that point at it, because about ninety designs name the v1 goals as supporting. For a pair outside the tree: the document that names the other as supporting it is marked; otherwise a ranking of document kinds decides, and on a tie the landed document is marked. A finding records in words how the two documents are joined. One piece of about 400 lines. Rejected: comparing in the reverse direction, a question for each related document, and asking every document again at once. Resent with ''in force'' reworded as ''active'' after the word check refused it.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-27T16:10:41.959943Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7349, for document-7349.1 under the automatic approval policy
---
# Contradictions across branches

Part of: overview > dashboard > document-tree-as-the-specification

This is the child design for piece 10 of [the owner document page design](document-tree-as-the-specification.md), which section 9 of that design says needs a design of its own before it is admitted. It serves the v1 goal that the approved document tree is the product's specification, in its words "a difference between the documents and the product is reported to the owner as ... a conflict between documents", and the goal of a traceable chain from the brief through goals and designs. Today a design is never compared with the goals it supports, because the check compares a landed document only with the documents above and directly below it in the tree, and a design sits under a part description, not under its goals. It is held to the standing goals of plain language and near autonomy.

Read at main 6441337e: the question asked after a landing (`askContradictions`, `askOne`, `placeContradictions` and `contradictionPrompt` in `internal/doccheck/contradiction.go`), how its findings stand and are cleared (`Latest` in `internal/doccheck/record.go`), which of two is marked (`LowerOf`, `Ancestors` and `Children` in `internal/doccoverage/contradiction.go`), the document list (`Documents` in `internal/doccoverage/doccoverage.go`), the upkeep turn that can move a finding onto the other document (`internal/doccheck/upkeep.go`), and the reading of a document's links (`LinkTargets` in `internal/doclink/doclink.go`).

## 1. What exists, and why widening it is small

- One question on the lightest model is asked for each document a landing changed, within twelve questions a landing and the weekly budget for document upkeep. It is handed the landed document, its chain of ancestors and its direct children, within 256 KiB, and names each contradiction with both passages.
- A finding is cleared by pair, whichever way round: when a later question compares the same two documents and finds nothing, the pair no longer stands (`Latest`). So a wider set of documents compared needs no new record and no change to how findings clear.
- An older build reads a record line with `json.Unmarshal`, which passes over a field it does not know. A new optional field on a finding is therefore safe while builds are mixed, and the line keeps its version.
- The upkeep turn on the marked document may answer that the other one is wrong, and the finding moves, except onto a product document. That step reads only the pair, so it works for any pair.

## 2. Which documents a landed document is compared with

The landed document is compared, in this order, with:

1. its ancestors, nearest first, as today;
2. its direct children, as today;
3. each document its header names under `supports`, in the order written;
4. each active document its text links to, in the order the links are written, read with `doclink.LinkTargets` from the text the question already holds.

A document is sent once, under the first of these that names it. A link to a file that is not an active document, such as code, an index or a retired document, is passed over. An invariant linked to is compared like any document. Documents past the question's existing 256 KiB bound are left out and named in the line's reason, as today, so the tree relations always come first and a long list of links cannot push out the goals a design supports.

**The decision: forward only.** A landed document is compared with what it names, never with every document that names it.

**Rejected:** comparing a landed goals document with every document that supports it. About ninety designs name the v1 goals under `supports`, which no question can hold, and the bound would leave out an arbitrary set of them while the record said the goals were compared. A change to an agreed passage already has its dependent passages listed before work starts ([impact before work](impact-before-work.md)), and each design meets the goals again the next time it lands.

**Rejected:** a separate question for each related document. It multiplies the calls a landing makes by the number of links, where one question already holds them all.

## 3. Which of the two is marked

For a pair from the tree, `LowerOf` decides, unchanged. For any other pair:

1. **One supports the other.** The document that names the other under `supports` is marked. A design serves the goals it names; where they disagree, the design is the one to revise.
2. **Joined only by a link.** The document whose kind ranks lower is marked. The ranking, highest first, is: the brief, goals, non-goals and rules; invariants; decision records; part descriptions, designs and specifications; the overview and guides. The overview ranks with guides because it restates what the documents under it decide, as the tree rule that the overview is wrong against a product document already says.
3. **The same rank.** The landed document is marked, because it is the one that relied on the other by linking to it, and its owner wrote it last. The upkeep turn on it may still answer that the other is wrong, and the finding moves, as it does today.

A product document is never marked, whichever rule applies, as today.

## 4. What a finding records, and where it shows

A finding gains one optional field, `related`, saying in words how the two documents are joined: `above it in the tree`, `below it in the tree`, `it names the other as supporting it`, or `it links to the other`, said from the marked document's side. A finding written before this has none and is read as a tree pair.

- The one sentence a finding is told in (`Contradiction.Says`) adds the relation after the two passages where it is not a tree relation, so the line at the top of every role's turn says why two documents in different branches were compared.
- The Conflicts list on the document page (piece 4) and the conflict panel show the relation beside both passages, in the same words.
- The prompt's instructions name the four relations and label each document it is handed with its relation, so the model knows a supported document is the authority the landed one serves, and a linked one may describe something else in the same words. Nothing a role wrote enters the instructions, as today.

## 5. Cost

The number of questions a landing asks does not change: one for each document it changed, within the twelve a landing allows and the weekly budget, which keeps its reserve for the daily pass. Each question is larger. A design is sent with its tree, now about 40 KiB at most, and with the goals it supports and what it links to, so a typical design question grows to between 60 and 150 KiB, never past 256 KiB. On the lightest model that is a few cents a question. Nothing new is checked by the merge queue or the main check, and no build move restarts anything this adds.

## 6. Findings already recorded

Nothing already recorded is rewritten or asked again. Each document is compared with what it supports and links to the next time it lands, as any document's check follows its landing today.

**Rejected:** asking every document the wider question at once. It would spend the week's budget for document upkeep in one round on bookkeeping no owner asked for, while the epic's work needs that budget for the checks against the code.

## 7. Build piece

One piece, about 400 changed lines, inside the project's range:

- `Supports` carried on `doccoverage.Document` from the header, and a `Root` on `doccheck.Checker`, set where the checker is built, so `doclink.LinkTargets` can read links as the tree check does (about 30 lines);
- the related documents of section 2 in one function in `internal/doccoverage/contradiction.go`, with its order, its deduplication and its passing over of files that are not active documents, and its tests (about 130 lines);
- `askOne` and `contradictionPrompt` labelling each document with its relation, and `placeContradictions` marking by section 3 with the relation recorded, and their tests, including a design and the goals it supports contradicting each other, two designs joined by a link, and the same rank deciding for the landed one (about 170 lines);
- `Says`, the document reading and the page's Conflicts list and conflict panel showing the relation, with a browser test that a conflict across branches shows it in words (about 70 lines).

It waits on no other piece of the owner document page except piece 4 for the Conflicts list it adds the relation to. If piece 4 has not landed, the page part waits for it and the rest ships first.

## 8. What must be true when it is done

- A design whose text contradicts a goal it names under `supports` is marked needs update after it lands, with both passages and the words saying it names the goal as supporting it.
- A landed document is never compared with a document only because that document names it.
- A goals, non-goals, rules or brief document is never marked by a contradiction.
- The tree relations are always sent before supports and links, and a document left out for size is named in the line's reason.
- An older build still running reads the new lines and keeps every finding standing as before.

## Restarts and ownership

The question is asked in the round after a landing, as today, and its line is written once to the record of document checks, so a restart asks it again at most once and the pair is settled by the latest line. The role that owns the marked document owns revising it, and the upkeep turn on it owns moving a finding it thinks is placed wrongly. Nothing is kept anywhere else.

## What was considered and not chosen

- **Comparing every document with every other.** The cost grows with the square of the tree, and most pairs say nothing about each other.
- **Marking both documents of a pair outside the tree.** Two owners would each revise toward the other, and the record could not say whose turn it is.
- **Comparing with documents that only mention another document's identifier in prose.** A link is what a writer chose to make a reader follow. An identifier in prose is often a passing mention, and reading one reliably is a second parser beside `doclink`.