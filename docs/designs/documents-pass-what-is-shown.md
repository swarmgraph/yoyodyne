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
checked_at: 3b633ff2038bc77ba38f941cefea6011f93269a2
built: partly built
parent: documents-pass
status: active
revision: 8
changed:
    action: amended
    by: architect
    at: 2026-12-31T19:30:03.010363Z
    reason: 'Read on main at 3b633ff20. Replaces document-438.1, which the reviewer refused in run-279cd6470d8a417f6f9eaa8dc74c00ae, and answers its three findings: the introduction no longer says decision 16 is unchanged; the reviewer''s list has the same exception as decision 16 for a document that waits only for the daily reading of the code; and what a reading finds false is described for each kind of document, because one that covers code is shown as behind the code, or as wrong with the plan. Also names the label Being built now, which stands only on the page for one document, and says that the page''s script still hangs the tree and adds up how many documents on a branch need work, so the design is marked partly built. No rule changes: the exception and the worked-out mark were already ruled in the design on what is built and what is only wanted. No test was run.'
approved:
    policy: approvals.designs
    revision: 8
    by: harness
    at: 2026-12-31T19:30:03.010363Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 440, for document-440.1 under the automatic approval policy
---
# Documents pass, what is shown: contradictions counted, documents held until epic mode ends, and the tree page

Part of: overview > documents > documents-pass

## What this is for

This design holds decisions 15, 16 and 17 of [the documents pass](documents-pass.md), moved here whole so that design stays under the 60 KB limit for its level. They keep their numbers, so an item or a note that cites decision 15, 16 or 17 of the documents pass finds it here. The documents pass keeps everything else: the document tree, its check, the size limits and the history folder. This design covers what follows from them: how a contradiction between documents is found and counted, how a document no open epic covers is labelled, and how the Design Documents page shows the tree.

It serves the plain-language goal in [the v1 goals](../product/goals/v1-goals.md) for the same reason the documents pass does: a reader finds the one document that answers their question, and sees at a glance which documents are out of date and which of those can be worked now.

Decision 15 is unchanged from the documents pass at main e2734190. Decision 16 has one exception it did not have there: a document that waits only for the daily pass to read the code is not held (yoyodyne-k48nt). Decision 17 has been revised three times since: the page for one document shows it formatted as well as as written (yoyodyne-b31m1), labels say how much of a document is built (yoyodyne-pilry), and that is now worked out rather than read from the header alone, with a filter by label (yoyodyne-k48nt and yoyodyne-g0827).

## Decisions

### 15. Contradictions are counted, never refused

After a document lands, the quick check that already runs then asks one more question on the lightest model: does this document contradict any of its ancestors, and does any direct child contradict it? It is handed the document, its chain of ancestors and its direct children. This costs a few cents for a design and about 15 to 20 cents for the overview, whose children are the 17 parts and the brief.

A contradiction marks the lower of the two documents as needs update on its existing upkeep record, with both passages and the commit they were read at. It is not a new kind of waiting record: it is a finding on the record that already says where a document stands. Nothing refuses a change or a landing for a contradiction, so code can move first and the documents follow.

A contradiction ends in one of three ways, and each is recorded on the upkeep record with its reason:

- a revision of either document lands;
- the upkeep run reads the code and answers that the marked document is still true, because the two passages do not really disagree; the mark is cleared, and the answer and its reason are kept;
- the upkeep run answers that the other document of the two is the wrong one; that document is marked needs update, with the reason, and the first leaves the list.

An upkeep answer that writes no revision and settles neither way leaves the document on the list for the next pass. Without the second and third endings, a document read against the code and found right would stay listed until somebody revised it, and the list could not reach zero.

The count is shown:

- at the top of every role's turn, naming those that cover code in the role's current item, with how many are held (decision 16);
- in a developer run that touches code a contradicted document covers, quoting the two passages;
- on `yoyo status` and the dashboard summary;
- on the Design Documents page, beside each document.

The fixes are worked by the upkeep run out of the weekly document budget and land through the document landing route, never through developer slots.

### 16. Held until epic mode ends

While epic mode is on, a document that needs review or needs update and that no open epic covers, by the same inside test the upkeep pass applies (it neither answers an epic's work nor covers code an epic member touches), is labelled `held until epic mode ends` beside its state, everywhere it is shown: the tree page, `yoyo document due`, status and the count of contradictions in each turn. There is one exception.

**The exception: a document that waits only for the code to be read.** A document due only because how much of it is built is in question, and that waits only for the daily pass to read the code, is never labelled as held, inside the open epics or outside them. It counts among those that can be worked now, because epic mode holds back writing a document and not reading the code for one. Where the same document is also due for another reason, or the pass could not answer and left the question to its owner, it is held like any other. [What is built and what is only wanted](what-is-built-and-what-is-wanted.md) rules when that question is asked and how it is answered.

The label says how it is released, and the words depend on whether the document's header names code it covers:

- **It covers code.** The operator runs `yoyo document update <name>`, or an epic covering its code is named or extended.
- **It covers no code.** No epic can touch code it does not cover, so naming or extending an epic never releases it. It is released when the operator runs `yoyo document update <name>`, or when its owner's conversation writes it naming an open epic, or a work item in one, among the document's answers.

`yoyo document due` and the per-document label on the dashboard use the same words.

Held documents are counted apart: the page summary says how many need work, how many of those can be worked now and how many are held, with their sizes; each branch's count says how many of its documents are held.

### 17. The tree page

The Design Documents page shows the tree. Every branch opens and closes with a caret, closed below level 1 at first. A summary at the top says at a glance how much needs work, split as in decision 16. Filters show only documents needing review, only those needing update, or either, and a switch beside them shows only what can be worked now. A second filter shows documents by their labels (yoyodyne-g0827), and the tree beside the text on the page for one document has the same one. Each line shows the document's labels first, as the next paragraphs say, then in words where it stands against the code, its size against its limit and its contradictions. The page reads the open epics' scope for the inside test of decision 16 from the same read model status uses.

**The label for how much is built (yoyodyne-pilry).** It comes first: Planned, not built yet; Partly built; Built; Not stated; or How much is built could not be read. It is worked out from the last answer and the work that has landed since, by ruling 3 of [what is built and what is only wanted](what-is-built-and-what-is-wanted.md#the-ruling), and is not the `built` value in the header alone. The two can differ until the weekly header landing writes the newer answer. The brief, goals, non-goals and rules do not have this label or the two in the next paragraph, because they say what is wanted rather than describe what is built.

**The labels beside it.** Each stands only where it is true:

- Disagrees with another document.
- Behind the code. A document that only needs review gets no label for it; the words on its line say so. A planned document is never said to be checked against the code or behind it, because it does not describe the code yet. Where the code it plans to change has changed since its latest revision, it says that instead.
- A new version on its way, for any kind of document with a revision that has not landed. It says which step the revision is at, or that it is for the operator to approve.
- Being built now, on the page for one document only. A tree line does not show it. Ruling 12 of the same design says when it is true.

The words of every label come from `internal/doccoverage/labels.go` through the read model, so a label both pages show says the same on each.

**What a question or a reading adds to a line.** Where how much of a document is built is in question, or was left for its owner to say, the line says why in a sentence of its own, apart from what any check against the code found. Where the daily reading finds that a document says something false about what is built, the document needs update, and how that is shown depends on the document:

- one that covers code and is not planned has the label Behind the code, with what was found, as after a check that found it untrue;
- a planned one that covers code has no such label, and its line says it was found wrong with the plan, and why;
- one that covers no code has no such label either, and its line gives what was found in a sentence of its own.

Where a check has found the same document untrue as well, the line gives what the check found.

**Where the tree's shape and counts are worked out.** The read model works out the tree, and the page only shows it. That covers which documents are children of which, the branch of documents not placed yet, and every count shown on a branch: how many need work, how many contradict another document, and how many are held until epic mode ends. It reads parents the same way the tree check does, through `internal/doctree`. The Design Documents page, `yoyo status` and `yoyo document tree` all show what the read model hands them, so the three can never disagree about a count. On main at 55470d45 the page still built the tree and its counts in its own script (`internal/dashboard/assets/documents.js`), from the flat list of documents. Each piece that touches these counts moves its part into the read model: piece 9 moves the tree's shape and the branch not placed yet, piece 8 the count of contradictions, and piece 10 the held counts. None of them adds counting to the script. What the script still works out is said under What is built. Rejected: leaving the counting in the script, because then `yoyo status` and `yoyo document tree` would each need a second copy of the same rules, and the copies would drift apart.

**Where a line's name leads (yoyodyne-e749).** A document's name on a tree line is a link that opens, in a tab of its own, the dashboard's own page for that one document: `/documents/<id>`, where the id is the document's file name without its extension. That page shows the document as the target branch holds it, at the same commit the tree page's reading was taken at and names, so the two never disagree. It reads the file through the same Git read the tree page's reading already uses, never from the project's checkout. What stands between its title and its text, the labels included, and what is folded away there, is set in section 7 of [the owner document page design](document-tree-as-the-specification.md#7-the-document-page). The text follows in one of the two views below. The page itself is served without the token, as `/documents` is today, and its content is read from `/api/documents/<id>`, which the token guards like every other reading. Because the token is kept in the browser's local storage, a new tab already has it. An id that names no active document gets the same answer the dashboard gives for any path it does not serve. The editor link (Open) and the comparison link (Compare) the line has today stay on the line, unchanged.

Rejected: linking the name to GitHub's view of the file, because a project with no GitHub remote, or one that lands work on a local branch, would get a dead link, and it needs the network. Rejected: leaving the editor link as the only way in, because it depends on an editor being set up on the machine reading the page.

**Formatted and Raw (yoyodyne-b31m1).** The page for one document opens in the Formatted view: the Markdown shown as headings, lists, tables, code blocks and links. A switch above the text changes to the Raw view, which is the text exactly as written, as the page showed it before this revision. The view chosen is kept in the page's address as `?view=raw`; an address with no view opens Formatted, so a reload or a copied link opens the view it was copied from.

The formatting is done in the browser by an outside Markdown library, pinned and checked in exactly as the chart library `chart.umd.js` is under [pinned outside files](pinned-outside-files.md): one file under `internal/dashboard/assets`, with its source record beside it naming the library, its version and the address it was fetched from, and its license beside that, fetched by a run and never edited by hand. The build piece chooses the library; it must let HTML in the text be turned off, and must refuse `javascript:` links by default, as the widely used ones do. It is served from the dashboard's own assets, so the security policy the dashboard sends with every page (its Content-Security-Policy header) is unchanged and nothing is loaded from the network. Where the library is not present, the page shows Raw only and says the Formatted view is not available, in the way the delivery page leaves out its charts when the chart library is missing.

What the Formatted view may do is fixed:

- The library runs with HTML turned off, so any HTML written in a document, a `<script>` element included, is shown as text and never run.
- The library's own link check is left as it comes, so a `javascript:` link, and the other kinds it refuses, is shown as text rather than as a link.
- A relative link to a `.md` file that resolves, from the document's own folder, to an active document leads to that document's page, `/documents/<id>`, keeping any `#heading` it names. It is an ordinary link: a click opens it in the same tab, and a click with Command or Control held, or a middle click, opens it in a new one, as the browser does for any link.
- A relative link to any other path in the repository, including a `.md` file that is not an active document, is shown as its text with no link, because the dashboard serves no other file.
- An `http` or `https` link opens in a new tab and carries `rel="noopener"`.

Which paths are active documents is worked out on the server, not in the page: the answer from `/api/documents/<id>` carries, beside the text, the repository path and id of every active document at the same commit, worked out by the read model. The page's script only looks a link up in that list, so the rule above that the page counts nothing of its own holds here too.

Rejected: formatting on the server in Go, because the project has no Go Markdown library, so it would add a module dependency and a second way of pinning outside code beside the one the chart library already uses. Rejected: a Markdown formatter of our own, because it would have to keep up with what documents are written in, which a maintained library already does. Rejected: turning HTML on for documents that use it, because a document is written by an agent and the dashboard holds the token; showing it as text costs nothing a reader needs. Rejected: opening every link in a new tab, because it takes away the reader's choice that an ordinary link leaves them.

## What is built

The first four entries were read at main 84a8baf3, and the last two at main 3b633ff20:

- **Piece 8, contradictions counted (yoyodyne-pk98), is on main.** The question after a landing is in `internal/doccheck/contradiction.go`, the finding on the upkeep record in `internal/doccoverage/contradiction.go`, and the count in `internal/staleness`, the read model and each role's turn.
- **Piece 9, the tree page (yoyodyne-e749), is on main**, with the page for one document at `/documents/<id>` and its reading at `/api/documents/<id>`.
- **Piece 10, held until epic mode ends, is on main.** The Design Documents page shows the label on a tree line and the split in its summary, with the held count on each branch worked out in the read model (`internal/readmodel/treeheld.go`, `internal/readmodel/designdocuments.go`). `yoyo document due` (`internal/cli/document.go`) marks each held document with the same label and says why it is held, using `doccoverage.HeldSays` and `doccoverage.HeldReason` in `internal/doccoverage/held.go`. The read model's list of held documents is the one status shows, and each role's turn counts the held documents (`internal/chat/contradictions.go`).
- **The Formatted and Raw views (yoyodyne-b31m1) are on main.** The page for one document (`internal/dashboard/assets/document.js`) has the switch and keeps the view in its address; `/api/documents/<id>` carries the path and page address of every document in the tree at the same commit, worked out in the read model (`internal/readmodel/documenttree.go`); the page follows the link rules above; and the browser test (`internal/dashboard/browser/tests/documents.spec.js`) covers both views and the switch. The Markdown library, `internal/dashboard/assets/markdown-it.min.js`, and its license are on main, each with its source record beside it. Where the file does not match its record, the page shows Raw and says the Formatted view is not available, as `internal/dashboard/markdownlib.go` decides.
- **The labels, the filter by label and the exception in decision 16 are on main** (yoyodyne-pilry, yoyodyne-g0827, yoyodyne-k48nt). The labels are put on each tree line in `internal/readmodel/designdocuments.go`, the filter's script is `internal/dashboard/assets/document-filter.js`, how much is built is worked out in `internal/doccoverage/mark.go`, and the exception is `WaitsOnlyForReading` there, which the page and `yoyo document due` both ask.
- **One part of decision 17 is not built.** `documents.js` still hangs each document under its parent itself, from the parent the read model names, and still adds up how many documents on each branch need work. The read model hangs the tree by the same rules for its own counts (`internal/readmodel/treeheld.go`), but does not send that one. The held count and the count of documents directly under each one do come from it.

The piece numbers are the documents pass's own, and that design's list of build pieces stays the one list.

## What a reviewer can check

- A document contradicting its parent is marked needs update with both passages, and nothing is refused.
- A document needing work outside every open epic shows `held until epic mode ends` on the page, in `yoyo document due` and in status, unless it waits only for the daily pass to read the code. That one is not shown as held anywhere, and is counted among those that can be worked now.
- A document whose question about how much is built was left to its owner, and that no open epic covers, does show as held.
- A line whose document has such a question gives the reason apart from the result of any check against the code, and a planned document is nowhere said to be behind the code.
- The name on every tree line links to `/documents/<id>` in a new tab; the document page and the tree page name the same commit; nothing on the document page reads the project's checkout; `/api/documents/<id>` refuses a request without the token; an unknown id gets the answer for a path the dashboard does not serve; and the Open and Compare links are unchanged.
- No change adds counting of children, contradictions or held documents to `documents.js`, and status and the page show the same figures for the same commit.
- The page for one document opens Formatted, the switch changes to Raw and back, and `?view=raw` opens Raw on a reload. A browser test covers both views and the switch.
- The Markdown library is one checked-in file under `internal/dashboard/assets` with its source record and license beside it, and the Content-Security-Policy header is unchanged.
- In a browser test, a document holding a `<script>` element shows it as text and nothing runs; a `javascript:` link is not a link; a relative link to another active document leads to its `/documents/<id>` page with its heading kept; a relative link to any other repository path is plain text; an `https` link opens in a new tab with `rel="noopener"`; and the page records no security policy violation.
- The list of active document paths comes from `/api/documents/<id>`, not from anything the page's script works out.
- With the library file removed, the page shows Raw and says the Formatted view is not available.