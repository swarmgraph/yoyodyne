---
id: documents-pass-what-is-shown
kind: design
title: 'Documents pass, what is shown: contradictions counted, documents held until epic mode ends, and the tree page'
supports:
    - v1-goals
covers:
    - internal/doccheck
    - internal/doccoverage
    - internal/staleness
    - internal/readmodel
    - internal/dashboard
    - internal/cli/document.go
checked_at: e273419069bbe743dbfc3e1e33f4239a752a3aad
built: partly built
parent: documents-pass
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-08T22:19:24.413671Z
    reason: 'yoyodyne-ny8m, reviewer finding 1: the documents pass design is about 30 bytes under its 60 KB limit and has to be split before it is revised again. This moves its decisions 15 to 17 (contradictions counted, held until epic mode ends, the tree page) into a child design, word for word and keeping their numbers, and adds what is built of pieces 8 to 10 as read at main e2734190. Decisions 11 to 14 stay in the parent because the documents part description cites decisions 12 to 14 there. The parent''s revision removing the three decisions and linking this design follows in the next write.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-08T22:19:24.413671Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5747, for document-5747.1 under the automatic approval policy
---
# Documents pass, what is shown: contradictions counted, documents held until epic mode ends, and the tree page

Part of: documents > documents-pass

## What this is for

This design holds decisions 15, 16 and 17 of [the documents pass](documents-pass.md), moved here whole so that design stays under the 60 KB limit for its level. They keep their numbers, so an item or a note that cites decision 15, 16 or 17 of the documents pass finds it here. The documents pass keeps everything else: the document tree, its check, the size limits and the history folder. This design covers what follows from them: how a contradiction between documents is found and counted, how a document no open epic covers is labelled, and how the Design Documents page shows the tree.

It serves the plain-language goal in [the v1 goals](../product/goals/v1-goals.md) for the same reason the documents pass does: a reader finds the one document that answers their question, and sees at a glance which documents are out of date and which of those can be worked now.

The text of each decision below is unchanged from the documents pass at main e2734190. Only this introduction, the section on what is built, and the reviewer's checks are new.

## Decisions

### 15. Contradictions are counted, never refused

After a document lands, the quick check that already runs then asks one more question on the lightest model: does this document contradict any of its ancestors, and does any direct child contradict it? It is handed the document, its chain of ancestors and its direct children. This costs a few cents for a design and about 15 to 20 cents for the overview, whose children are the 17 parts and the brief.

A contradiction marks the lower of the two documents as needs update on its existing upkeep record, with both passages and the commit they were read at. It is not a new kind of waiting record: it is a finding on the record that already says where a document stands. Nothing refuses a change or a landing for a contradiction, so code can move first and the documents follow.

The count is shown:

- at the top of every role's turn, naming those that cover code in the role's current item, with how many are held (decision 16);
- in a developer run that touches code a contradicted document covers, quoting the two passages;
- on `yoyo status` and the dashboard summary;
- on the Design Documents page, beside each document.

The fixes are worked by the upkeep run out of the weekly document budget and land through the document landing route, never through developer slots.

### 16. Held until epic mode ends

While epic mode is on, a document that needs review or needs update and that no open epic covers, by the same inside test the upkeep pass applies (it neither answers an epic's work nor covers code an epic member touches), is labelled `held until epic mode ends` beside its state, everywhere it is shown: the tree page, `yoyo document due`, status and the count of contradictions in each turn. The label says how it is released: the operator runs `yoyo document update <name>`, or an epic covering its code is named or extended. `yoyo document due` uses the same words instead of its present ones.

Held documents are counted apart: the page summary says how many need work, how many of those can be worked now and how many are held, with their sizes; each branch's count says how many of its documents are held.

### 17. The tree page

The Design Documents page shows the tree. Every branch opens and closes with a caret, closed below level 1 at first. A summary at the top says at a glance how much needs work, split as in decision 16. Filters show only documents needing review, only those needing update, or either, and a switch beside them shows only what can be worked now. Each line shows the document's built value first, then its state, its size against its limit and its contradictions. The page reads the open epics' scope for the inside test of decision 16 from the same read model status uses.

**Where the tree's shape and counts are worked out.** The read model works out the tree, and the page only shows it. That covers which documents are children of which, the branch of documents not placed yet, and every count shown on a branch: how many need work, how many contradict another document, and how many are held until epic mode ends. It reads parents the same way the tree check does, through `internal/doctree`. The Design Documents page, `yoyo status` and `yoyo document tree` all show what the read model hands them, so the three can never disagree about a count. On main at 55470d45 the page still built the tree and its counts in its own script (`internal/dashboard/assets/documents.js`), from the flat list of documents. Each piece that touches these counts moves its part into the read model: piece 9 moves the tree's shape and the branch not placed yet, piece 8 the count of contradictions, and piece 10 the held counts. None of them adds counting to the script. Rejected: leaving the counting in the script, because then `yoyo status` and `yoyo document tree` would each need a second copy of the same rules, and the copies would drift apart.

**Where a line's name leads (yoyodyne-e749).** A document's name on a tree line is a link that opens, in a tab of its own, the dashboard's own page for that one document: `/documents/<id>`, where the id is the document's file name without its extension. That page shows the document as the target branch holds it, at the same commit the tree page's reading was taken at and names, so the two never disagree. It reads the file through the same Git read the tree page's reading already uses, never from the project's checkout. It shows the header fields, the whole text as it is written, and that commit; it does not turn the Markdown into formatted text. The page itself is served without the token, as `/documents` is today, and its content is read from `/api/documents/<id>`, which the token guards like every other reading. Because the token is kept in the browser's local storage, a new tab already has it. An id that names no active document gets the same answer the dashboard gives for any path it does not serve. The editor link (Open) and the comparison link (Compare) the line has today stay beside the name, unchanged.

Rejected: linking the name to GitHub's view of the file, because a project with no GitHub remote, or one that lands work on a local branch, would get a dead link, and it needs the network. Rejected: leaving the editor link as the only way in, because it depends on an editor being set up on the machine reading the page. Rejected: showing the Markdown formatted, because that needs either a pinned outside library or a renderer of our own to keep up, and the text as written is readable; that can be decided later without changing the address.

## What is built

Read at main e2734190:

- **Piece 8, contradictions counted (yoyodyne-pk98), is on main.** The question after a landing is in `internal/doccheck/contradiction.go`, the finding on the upkeep record in `internal/doccoverage/contradiction.go`, and the count in `internal/staleness`, the read model and each role's turn.
- **Piece 9, the tree page (yoyodyne-e749), is on main**, with the page for one document at `/documents/<id>` and its reading at `/api/documents/<id>`.
- **Piece 10, held until epic mode ends, is partly built.** The Design Documents page shows the label on a tree line and the split in its summary. `internal/cli/document.go` does not use the words, so `yoyo document due` does not yet show the label; status and each turn's count were not checked for it. What remains of piece 10 is the label and the held counts in `yoyo document due`, status and each turn's count, worked out in the read model rather than the page's script.

The piece numbers are the documents pass's own, and that design's list of build pieces stays the one list.

## What a reviewer can check

- A document contradicting its parent is marked needs update with both passages, and nothing is refused.
- A document needing work outside every open epic shows `held until epic mode ends` on the page, in `yoyo document due` and in status.
- The name on every tree line links to `/documents/<id>` in a new tab; the document page and the tree page name the same commit; nothing on the document page reads the project's checkout; `/api/documents/<id>` refuses a request without the token; an unknown id gets the answer for a path the dashboard does not serve; and the Open and Compare links are unchanged.
- No change adds counting of children, contradictions or held documents to `documents.js`, and status and the page show the same figures for the same commit.
