---
id: contradictions-across-branches
kind: design
title: 'Contradictions across branches: comparing a landed document with what it supports and links to, which of two is marked, and the conflicts list on real records'
supports:
    - v1-goals
built: proposed
parent: document-tree-as-the-specification
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-28T16:06:38.051487Z
    reason: Carries the approved change from the developer building the first piece (yoyodyne-b4we7). Six relations rather than four, because the marked document may be either end of one. A contradiction between two product documents marks neither, shows on both documents' Conflicts lists, and is reported once to the Lead Product Manager; today it marks one and asks the architect to revise a document they do not own. The words shown for a supports relation are corrected, because they read as the goals supporting the design. A second piece of about 350 lines builds these, so the change in flight needs nothing more. Sent again with one word changed after the word check refused it.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-28T16:06:38.051487Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7531, for document-7531.1 under the automatic approval policy
---
# Contradictions across branches

Part of: overview > dashboard > document-tree-as-the-specification

This is the child design for piece 10 of [the owner document page design](document-tree-as-the-specification.md), which section 9 of that design says needs a design of its own before it is admitted. It serves the v1 goal that the approved document tree is the product's specification, in its words "a difference between the documents and the product is reported to the owner as ... a conflict between documents", and the goal of a traceable chain from the brief through goals and designs. Before this design a document was compared only with those above and directly below it in the tree, so a design was never compared with the goals it supports, because it sits under a part description and not under its goals. It is held to the standing goals of plain language and near autonomy.

Read at main 6441337e: the question asked after a landing (`askContradictions`, `askOne`, `placeContradictions` and `contradictionPrompt` in `internal/doccheck/contradiction.go`), how its findings stand and are cleared (`Latest` in `internal/doccheck/record.go`), which of two is marked (`LowerOf`, `Ancestors` and `Children` in `internal/doccoverage/contradiction.go`), the document list (`Documents` in `internal/doccoverage/doccoverage.go`), the upkeep turn that can move a finding onto the other document (`internal/doccheck/upkeep.go`), and the reading of a document's links (`LinkTargets` in `internal/doclink/doclink.go`).

Revised on December 28, 2026, against main at ae2d7446 and the change being built for the first piece (yoyodyne-b4we7). Its developer found that four ways of saying how two documents are joined cannot always be true, and that nothing said what becomes of a contradiction between two product documents. Sections 3, 4, 7 and 8 now settle both.

## 1. What exists, and why widening it is small

- One question on the lightest model is asked for each document a landing changed, within twelve questions a landing and the weekly budget for document upkeep. It is handed the landed document, its chain of ancestors and its direct children, within 256 KiB, and names each contradiction with both passages.
- A finding is cleared by pair, whichever way round: when a later question compares the same two documents and finds nothing, the pair no longer stands (`Latest`). So a wider set of documents compared needs no new record and no change to how findings clear.
- An older build reads a record line with `json.Unmarshal`, which passes over a field it does not know. A new optional field on a finding is therefore safe while builds are mixed, and the line keeps its version.
- The upkeep turn on the marked document may answer that the other one is wrong, and the finding moves, except onto a product document. That step reads only the pair, so it works for any pair.
- Two product documents are a case today's code gets wrong. `LowerOf` spares a product document only against the overview, so a goals document that contradicts the brief is marked, and a turn of the architect's is then asked to revise a document the architect does not own.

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

For a pair from the tree, `LowerOf` decides. For any other pair:

1. **One supports the other.** The document that names the other under `supports` is marked, whichever of the two landed. A design serves the goals it names; where they disagree, the design is the one to revise. This holds too where the landed document only links to one that supports it.
2. **Joined only by a link.** The document whose kind ranks lower is marked. The ranking, highest first, is: the brief, goals, non-goals and rules; invariants; decision records; part descriptions, designs and specifications; the overview and guides. The overview ranks with guides because it restates what the documents under it decide, as the tree rule that the overview is wrong against a product document already says.
3. **The same rank.** The landed document is marked, because it is the one that relied on the other by linking to it, and its owner wrote it last. The upkeep turn on it may still answer that the other is wrong, and the finding moves, as it does today.

**A product document is never marked,** whichever rule applies, the tree's included. A product document is the brief, a goals document, a non-goals document or a rules document. Where a rule would mark one and the other document is not a product document, the other is marked instead.

**Where both are product documents, neither is marked, and the Lead Product Manager is told.** She owns both, so nobody else has to be chosen between, and no upkeep turn of the architect's can revise either. The contradiction is still a finding, with both passages:

- It is kept in the question's line like any finding, with a new optional field, `unmarked`, set to true. `lower` and `upper` are the two documents as the rules above would have placed them, so the pair clears as any pair does.
- It does not put either document at needs update, is not in the count of contradicting documents at the top of a turn, and starts no upkeep turn.
- The Conflicts list and the conflict panel show it on the page of both documents, and the links view draws it, as for any contradiction. In place of which one is marked, the page says that neither is, because both are product documents, and that the Lead Product Manager, who owns both, moves it next.
- The harness files one report at warning severity addressed to the Lead Product Manager, quoting both passages and naming the commit. It is filed only where the pair was not already standing, so a contradiction found again at the next landing is not reported twice.
- She corrects whichever is wrong through the ordinary path for a product document. Where the correction would change what the goals admit or refuse, that path already takes it to the operator.
- It stands until a later question compares the two and finds nothing. The page also leaves it out once either document has been revised since the finding and no longer holds the words quoted from it, because a document that is only linked to does not ask the question again when it lands.

**Rejected:** marking the lower of two product documents. The mark means that the upkeep run revises the document, and that run writes as the architect.

**Rejected:** leaving it only in the line's reason. No page shows that, so a disagreement between the goals and the brief, the most serious kind there is, would be the one kind no owner sees.

## 4. What a finding records, and where it shows

A finding gains one optional field, `related`, saying how the two documents are joined. It is said of the document in `lower`, which is the marked one except where neither is marked. That document may be either end of the relation, so there are six values:

| Kept in the record | Shown to a person, with both documents named |
| --- | --- |
| `above it in the tree` | the other is above it in the tree |
| `below it in the tree` | the other is below it in the tree |
| `it names the other as supporting it` | it says in its header that it supports the other |
| `the other names it as supporting it` | the other says in its header that it supports it |
| `it links to the other` | it links to the other |
| `the other links to it` | the other links to it |

The kept words of the third and fourth can be read as saying the opposite: a design's `supports` line means that the design supports the goals, not that the goals support the design. Lines may already hold those words, so they stay as they are in the record, and what a person reads is the second column, which is also how the links view already says it. A finding written before this has no value and is read as a tree pair. When the upkeep turn moves a finding to the other document, the relation is turned round with it.

- The one sentence a finding is told in (`Contradiction.Says`) adds the relation after the two passages where it is not a tree relation, so whoever reads it knows why two documents in different branches were compared.
- The Conflicts list on the document page (piece 4) and the conflict panel show the relation beside both passages, in the same words, and why the marked document is the one marked.
- The prompt's instructions name the relations and label each document it is handed with its own, so the model knows a supported document is the authority the landed one serves, and a linked one may describe something else in the same words. Nothing a role wrote enters the instructions, as today.

## 5. Cost

The number of questions a landing asks does not change: one for each document it changed, within the twelve a landing allows and the weekly budget, which keeps its reserve for the daily pass. Each question is larger. A design is sent with its tree, now about 40 KiB at most, and with the goals it supports and what it links to, so a typical design question grows to between 60 and 150 KiB, never past 256 KiB. On the lightest model that is a few cents a question. Nothing new is checked by the merge queue or the main check, and no build move restarts anything this adds. A report about two product documents costs no call to a model.

## 6. Findings already recorded

Nothing already recorded is rewritten or asked again. Each document is compared with what it supports and links to the next time it lands, as any document's check follows its landing today. A finding recorded before this that marks one of two product documents is read as marking neither, from the kinds of the two documents, so it leaves the list of documents to update and shows in the Conflicts list. No report is filed for it until a question finds it again.

**Rejected:** asking every document the wider question at once. It would spend the week's budget for document upkeep in one round on bookkeeping no owner asked for, while the epic's work needs that budget for the checks against the code.

## 7. Build pieces

**The first piece (yoyodyne-b4we7), about 700 changed lines as it is being built.** It was expected at 400; the difference is tests and guides, and it is not split now that it is written.

- `Supports` carried on `doccoverage.Document` from the header, and a `Root` on `doccheck.Checker`, set where the checker is built, so `doclink.LinkTargets` can read links as the tree check does;
- the related documents of section 2 in one function in `internal/doccoverage/contradiction.go`, with its order, its deduplication and its passing over of files that are not active documents, and its tests;
- `askOne` and `contradictionPrompt` labelling each document with its relation, and `placeContradictions` marking by section 3 with the relation recorded, and their tests, including a design and the goals it supports contradicting each other, two designs joined by a link, and the same rank deciding for the landed one;
- `Says`, the document reading and the page's Conflicts list and conflict panel showing the relation, with a browser test that a conflict across branches shows it in words.

In this piece a contradiction between two product documents marks neither and is said in the line's reason. That is enough for it to land.

**The second piece, about 350 changed lines, after the first.** It touches the same files, so the two are not built side by side.

- The `unmarked` field, set by `placeContradictions`, with `Latest`, `Stand` and `Contradicted` keeping such a finding apart from those that mark a document, and an older finding between two product documents read the same way (about 120 lines with tests);
- the document reading, the Conflicts list, the conflict panel and the links view showing it on both documents, with when it is left out (about 100 lines with tests);
- the report to the Lead Product Manager, filed as section 3 says (about 70 lines with tests);
- the shown words of section 4 in `Relation.Says` and in the sentence saying why a document is the one marked, and the two guides that quote them (about 60 lines).

## 8. What must be true when it is done

After the first piece:

- A design whose text contradicts a goal it names under `supports` is marked needs update after it lands, with both passages and words saying that the goals are what it names under `supports`.
- A landed document is never compared with a document only because that document names it.
- A goals, non-goals, rules or brief document is never marked by a contradiction found after this lands.
- The tree relations are always sent before supports and links, and a document left out for size is named in the line's reason.
- An older build still running reads the new lines and keeps every finding standing as before.

After the second:

- A goals document that contradicts the brief is listed under Conflicts on the page of each, with both passages, how the two are joined, and that the Lead Product Manager moves it next. Neither is at needs update, and no upkeep turn is started for either.
- She is sent one report for it, and none when the next landing finds the same pair again.
- Every place a person reads the relation says that a design supports its goals, and none says the goals support the design.
- An older build that reads an `unmarked` finding marks one of the two as it does today, and loses nothing.

## Restarts and ownership

The question is asked in the round after a landing, as today, and its line is written once to the record of document checks, so a restart asks it again at most once and the pair is settled by the latest line. The report about two product documents is filed before that line is written. A restart between the two may therefore file it a second time, and never leaves it unfiled. A report that cannot be filed does not stop the line: its reason says so, and the page still shows the finding.

The role that owns the marked document owns revising it, and the upkeep turn on it owns moving a finding it thinks is placed wrongly. The Lead Product Manager owns one between two product documents. Nothing is kept anywhere else.

## What was considered and not chosen

- **Comparing every document with every other.** The cost grows with the square of the tree, and most pairs say nothing about each other.
- **Marking both documents of a pair outside the tree.** Two owners would each revise toward the other, and the record could not say whose turn it is.
- **Comparing with documents that only mention another document's identifier in prose.** A link is what a writer chose to make a reader follow. An identifier in prose is often a passing mention, and reading one reliably is a second parser beside `doclink`.