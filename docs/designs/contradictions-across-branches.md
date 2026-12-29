---
id: contradictions-across-branches
kind: design
title: 'Contradictions across branches: comparing a landed document with what it supports and links to, which of two is marked, and the conflicts list on real records'
supports:
    - v1-goals
built: built
parent: document-tree-as-the-specification
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-29T17:06:53.143895Z
    reason: 'Both build pieces are on main (yoyodyne-b4we7 and yoyodyne-ds90z), so the design no longer calls itself proposed, and what it says of the code was read again at 5ae7c0114. It settles the point sections 3 and 6 left unclear, as the Lead Product Manager decided on December 28, 2026: a contradiction between two product documents recorded before the second piece is reported once, the first time a later question finds the pair again. It also says that a report that could not be filed is not tried again while the pair stands, as the code does. No ruling on what is compared or marked changes.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-29T17:06:53.143895Z
    reason: confirmed by the harness in conversation chat-9d9484cd7aea0c4b6a0840a04d6c2330, turn 120, for document-120.1 under the automatic approval policy
---
# Contradictions across branches

Part of: overview > dashboard > document-tree-as-the-specification

This is the child design for piece 10 of [the owner document page design](document-tree-as-the-specification.md), which section 9 of that design says needs a design of its own before it is admitted. It serves the v1 goal that the approved document tree is the product's specification, in its words "a difference between the documents and the product is reported to the owner as ... a conflict between documents", and the goal of a traceable chain from the brief through goals and designs. Before this design a document was compared only with those above and directly below it in the tree, so a design was never compared with the goals it supports, because it sits under a part description and not under its goals. It is held to the standing goals of plain language and near autonomy.

Both of its build pieces are on main. It was written against main at 6441337e and revised on December 28, 2026, when the developer of the first piece (yoyodyne-b4we7) found that four ways of saying how two documents are joined cannot always be true, and that nothing said what becomes of a contradiction between two product documents. It was read again on December 29, 2026 against main at 5ae7c0114: the question asked after a landing (`internal/doccheck/contradiction.go`), how its findings stand and are cleared (`Latest` in `internal/doccheck/record.go`), which documents are compared and which of two is marked (`RelatedTo` and `Place` in `internal/doccoverage/contradiction.go`), the report to the Lead Product Manager (`internal/cli/doccheck.go`), and what the page shows (`internal/readmodel/documentconflicts.go`).

## 1. What there was before, and why widening it was small

- One question on the lightest model is asked for each document a landing changed, within twelve questions a landing and the weekly budget for document upkeep. It was handed the landed document, its chain of ancestors and its direct children, within 256 KiB, and named each contradiction with both passages.
- A finding is cleared by pair, whichever way round: when a later question compares the same two documents and finds nothing, the pair no longer stands (`Latest`). So a wider set of documents compared needed no new record and no change to how findings clear.
- An older build reads a record line with `json.Unmarshal`, which passes over a field it does not know. A new optional field on a finding is therefore safe while builds are mixed, and the line keeps its version.
- The upkeep turn on the marked document may answer that the other one is wrong, and the finding moves, except onto a product document. That step reads only the pair, so it works for any pair.
- Two product documents were a case the code got wrong. A product document was spared only against the overview, so a goals document that contradicted the brief was marked, and a turn of the architect's was then asked to revise a document the architect does not own.

## 2. Which documents a landed document is compared with

The landed document is compared, in this order, with:

1. its ancestors, nearest first;
2. its direct children;
3. each document its header names under `supports`, in the order written;
4. each active document its text links to, in the order the links are written, read with `doclink.LinkTargets` from the text the question already holds.

A document is sent once, under the first of these that names it. A link to a file that is not an active document, such as code, an index or a retired document, is passed over. An invariant linked to is compared like any document. Documents past the question's 256 KiB bound are left out and named in the line's reason, so the tree relations always come first and a long list of links cannot push out the goals a design supports.

**The decision: forward only.** A landed document is compared with what it names, never with every document that names it.

**Rejected:** comparing a landed goals document with every document that supports it. About ninety designs name the v1 goals under `supports`, which no question can hold, and the bound would leave out an arbitrary set of them while the record said the goals were compared. A change to an agreed passage already has its dependent passages listed before work starts ([impact before work](impact-before-work.md)), and each design meets the goals again the next time it lands.

**Rejected:** a separate question for each related document. It multiplies the calls a landing makes by the number of links, where one question already holds them all.

## 3. Which of the two is marked

For a pair from the tree, `LowerOf` decides. For any other pair:

1. **One supports the other.** The document that names the other under `supports` is marked, whichever of the two landed. A design serves the goals it names; where they disagree, the design is the one to revise. This holds too where the landed document only links to one that supports it.
2. **Joined only by a link.** The document whose kind ranks lower is marked. The ranking, highest first, is: the brief, goals, non-goals and rules; invariants; decision records; part descriptions, designs and specifications; the overview and guides. The overview ranks with guides because it restates what the documents under it decide, as the tree rule that the overview is wrong against a product document already says.
3. **The same rank.** The landed document is marked, because it is the one that relied on the other by linking to it, and its owner wrote it last. The upkeep turn on it may still answer that the other is wrong, and the finding moves.

**A product document is never marked,** whichever rule applies, the tree's included. A product document is the brief, a goals document, a non-goals document or a rules document. Where a rule would mark one and the other document is not a product document, the other is marked instead.

**Where both are product documents, neither is marked, and the Lead Product Manager is told.** She owns both, so nobody else has to be chosen between, and no upkeep turn of the architect's can revise either. The contradiction is still a finding, with both passages:

- It is kept in the question's line like any finding, with an optional field, `unmarked`, set to true. `lower` and `upper` are the two documents as the rules above would have placed them, so the pair clears as any pair does.
- It does not put either document at needs update, is not in the count of contradicting documents at the top of a turn, and starts no upkeep turn.
- The Conflicts list and the conflict panel show it on the page of both documents, and the links view draws it, as for any contradiction. In place of which one is marked, the page says that neither is, because both are product documents, and that the Lead Product Manager, who owns both, moves it next.
- The harness files one report at warning severity addressed to the Lead Product Manager, quoting both passages and naming the commit. While the pair stands, finding it again at a later landing files nothing more. A pair last recorded before this field was kept has never been reported, so it is reported the first time a later question finds it again ([section 6](#6-findings-already-recorded)).
- She corrects whichever is wrong through the ordinary path for a product document. Where the correction would change what the goals admit or refuse, that path already takes it to the operator.
- It stands until a later question compares the two and finds nothing. The page also leaves it out once either document has been revised since the finding and no longer holds the words quoted from it, because a document that is only linked to does not ask the question again when it lands.

**Rejected:** marking the lower of two product documents. The mark means that the upkeep run revises the document, and that run writes as the architect.

**Rejected:** leaving it only in the line's reason. No page shows that, so a disagreement between the goals and the brief, the most serious kind there is, would be the one kind no owner sees.

## 4. What a finding records, and where it shows

A finding has an optional field, `related`, saying how the two documents are joined. It is said of the document in `lower`, which is the marked one except where neither is marked. That document may be either end of the relation, so there are six values:

| Kept in the record | Shown to a person, with both documents named |
| --- | --- |
| `above it in the tree` | the other is above it in the tree |
| `below it in the tree` | the other is below it in the tree |
| `it names the other as supporting it` | it says in its header that it supports the other |
| `the other names it as supporting it` | the other says in its header that it supports it |
| `it links to the other` | it links to the other |
| `the other links to it` | the other links to it |

The kept words of the third and fourth can be read as saying the opposite: a design's `supports` line means that the design supports the goals, not that the goals support the design. Lines already hold those words, so they stay as they are in the record, and what a person reads is the second column, which is also how the links view says it. A finding written before this has no value and is read as a tree pair. When the upkeep turn moves a finding to the other document, the relation is turned round with it.

- The one sentence a finding is told in (`Contradiction.Says`) adds the relation after the two passages where it is not a tree relation, so whoever reads it knows why two documents in different branches were compared.
- The Conflicts list on the document page (piece 4) and the conflict panel show the relation beside both passages, in the same words, and why the marked document is the one marked.
- The prompt's instructions name the relations and label each document it is handed with its own, so the model knows a supported document is the authority the landed one serves, and a linked one may describe something else in the same words. Nothing a role wrote enters the instructions.

## 5. Cost

The number of questions a landing asks did not change: one for each document it changed, within the twelve a landing allows and the weekly budget, which keeps its reserve for the daily pass. Each question is larger. These figures are the estimate made when the design was written, and have not been measured since: a design sent with its tree alone was about 40 KiB at most, and with the goals it supports and what it links to a typical design question is between 60 and 150 KiB, never past 256 KiB. On the lightest model that is a few cents a question. Nothing new is checked by the merge queue or the main check, and no build move restarts anything this adds. A report about two product documents costs no call to a model.

## 6. Findings already recorded

Nothing already recorded is rewritten or asked again. Each document is compared with what it supports and links to the next time it lands. A finding recorded before this that marks one of two product documents is read as marking neither, from the kinds of the two documents, so it leaves the list of documents to update and shows in the Conflicts list.

No report is filed for such a finding while it only stands in the record. The first time a later question finds the same pair again, it is reported to the Lead Product Manager once, and after that finding it again files nothing more while the pair stands. The Lead Product Manager decided this on December 28, 2026, because the report comes to her, and a test covers both halves.

**Rejected:** asking every document the wider question at once. It would spend the week's budget for document upkeep in one round on bookkeeping no owner asked for, while the epic's work needs that budget for the checks against the code.

## 7. Build pieces, and the order they shipped in

**The first piece. Built** (yoyodyne-b4we7). It came to about 850 changed lines against the 400 first expected; the difference is tests and guides, and it was not split once it was written.

- `Supports` carried on `doccoverage.Document` from the header, and a `Root` on `doccheck.Checker`, set where the checker is built, so `doclink.LinkTargets` can read links as the tree check does;
- the related documents of section 2 in one function, `RelatedTo` in `internal/doccoverage/contradiction.go`, with its order, its deduplication and its passing over of files that are not active documents, and its tests;
- `askOne` and `contradictionPrompt` labelling each document with its relation, and `placeContradictions` marking by section 3 with the relation recorded, and their tests, including a design and the goals it supports contradicting each other, two designs joined by a link, and the same rank deciding for the landed one;
- `Says`, the document reading and the page's Conflicts list and conflict panel showing the relation, with a browser test that a conflict across branches shows it in words.

**The second piece. Built** (yoyodyne-ds90z). It came to about 790 changed lines against the 350 expected. It touches the same files, so it followed the first.

- The `unmarked` field, set by `placeContradictions`, with `Latest`, `Stand` and `Contradicted` keeping such a finding apart from those that mark a document, and an older finding between two product documents read the same way;
- the document reading, the Conflicts list, the conflict panel and the links view showing it on both documents, with when it is left out;
- the report to the Lead Product Manager, filed as sections 3 and 6 say;
- the shown words of section 4 in `Relation.Says` and in the sentence saying why a document is the one marked, and the two guides that quote them.

## 8. What must be true

- A design whose text is found to contradict a goal it names under `supports` is marked needs update after it lands, with both passages and words saying that the design supports those goals.
- A landed document is never compared with a document only because that document names it.
- A goals, non-goals, rules or brief document is never marked by a contradiction.
- The tree relations are always sent before supports and links, and a document left out for size is named in the line's reason.
- A goals document found to contradict the brief is listed under Conflicts on the page of each, with both passages, how the two are joined, and that the Lead Product Manager moves it next. Neither is at needs update, and no upkeep turn is started for either.
- She is sent one report for it, and none when a later landing finds the same pair again while it stands.
- Every place a person reads the relation says that a design supports its goals, and none says the goals support the design.
- A build from before either piece reads the new lines and keeps every finding standing. It marks one of two product documents, as it did before, and loses nothing.

## Restarts and ownership

The question is asked in the round after a landing, and its line is written once to the record of document checks, so a restart asks it again at most once and the pair is settled by the latest line. The report about two product documents is filed before that line is written. A restart between the two may therefore file it a second time, and never leaves it unfiled.

A report that cannot be filed does not stop the line: its reason says so, and the page still shows the finding. The report is not tried again while the pair stands, because the pair is then on the record as standing, and the two pages are what still tell her of it.

The role that owns the marked document owns revising it, and the upkeep turn on it owns moving a finding it thinks is placed wrongly. The Lead Product Manager owns one between two product documents. Nothing is kept anywhere else.

## What was considered and not chosen

- **Comparing every document with every other.** The cost grows with the square of the tree, and most pairs say nothing about each other.
- **Marking both documents of a pair outside the tree.** Two owners would each revise toward the other, and the record could not say whose turn it is.
- **Comparing with documents that only mention another document's identifier in prose.** A link is what a writer chose to make a reader follow. An identifier in prose is often a passing mention, and reading one reliably is a second parser beside `doclink`.
