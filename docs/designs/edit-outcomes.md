---
id: edit-outcomes
kind: design
title: 'What became of each edit to an agreed passage: recording the outcome, the open edits, and the outcome panel on real records'
supports:
    - v1-goals
built: proposed
parent: document-tree-as-the-specification
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-27T15:52:35.872765Z
    reason: 'The child design piece 6 of the owner document page needs before it is admitted: where each edit''s outcome is kept, how an open edit is settled later, what the harness checks, and how the page reads it. Rejected: outcomes in the tracker, a separate substantive flag, keeping every outcome in the header, editing earlier entries, and asking the owner. Resent after the first send was refused for a stray closing brace.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-27T15:52:35.872765Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7343, for document-7343.1 under the automatic approval policy
---
Part of: overview > dashboard > document-tree-as-the-specification

## What this is for

This is the child design for piece 6 of [the owner document page design](document-tree-as-the-specification.md), outcomes made real. Section 4 of that design rules that every edit that changes the meaning of an agreed passage ends with exactly one outcome, recorded in the revision log entry of the revision that made it, by the role that wrote it, and that an edit with no outcome yet stays listed, with the role that moves it next. This design says where that outcome is kept, how a role records one later, what the harness checks, and how the page reads it. It is part of the epic Owners work from the document tree as the product specification (yoyodyne-k6p43), and is the design the owner page child designs item (yoyodyne-fx0ry) owes for piece 6.

It serves the v1 goal that the approved document tree is the product's specification, in the words "every substantive edit is tracked to a stated outcome", and the goal of a traceable chain from the brief to verification. It is held to the standing goals of plain language and near autonomy: no outcome is asked of the owner, and every outcome is said in words.

It was written against main at aa778db3, read on December 27, 2026.

## What exists today

- A document's header keeps only its latest revision that said something, its latest amendment and its latest approval (`internal/artifact/header.go`). Every earlier revision is in the file's Git history, in the header of the commit that recorded it.
- A revision entry holds what happened, under which role, when, why, and what the role says it did to intent (`Revision` in `internal/artifact/artifact.go`).
- The page's outcome panel is drawn from the invented example list in `internal/dashboard/assets/document-examples.js`, under the heading Example, not from your records, with the seven words in `document.js` (`outcomeWords`). Its button to ask for news of an open edit is kept in the browser only.
- The passage identity design (piece 5, in the merge queue when this was written) gives each agreed passage an identity in the document's header, and matches each changed passage to the one it continues, or refuses the revision back where the match is not certain.

## The ruling

1. **Every agreed passage a revision changes gets exactly one entry.** The role writing the revision names, for each agreed passage the revision changes, adds or removes, one of seven words: `already-true`, `existing-work`, `new-work`, `replaced`, `declined`, `wording-only`, or `open`. An edit is substantive exactly when its word is not `wording-only`, so the role's one answer says both whether the meaning changed and what became of it. A passage split in two gets an entry for each part, as section 4 of the parent design says.
2. **What each word names.** `already-true` names its evidence in words, until piece 9 makes evidence records real; until then the panel says the evidence is as the role wrote it and has not been checked. `existing-work` and `new-work` name a work item by its identifier. `replaced` names the passage identity or the revision of this document that replaces it. `declined` gives the reason. `wording-only` names nothing. `open` names the role that moves it next.
3. **Where it is kept.** The entries go in the new revision's own `changed` line in the header, under `outcomes`, each with the passage identity and the word, and what the word names. Edits still open are also listed in the header under `open_edits`, each with the revision number, the passage identity, the role that moves it next and when it was opened. Both are fields added to the header the harness already writes at publication, written only that way; neither is a new store.
4. **Settling an open edit later.** The role that owns the document records the outcome of an open edit with a new action in the document block, `settle`, naming the document, and for each edit the revision number, the passage identity, the word and what it names. It records a revision that changes no text, like an identity revision: it raises the revision number, moves neither the `changed` nor the amended line nor the count since approval, keeps its entries in the header under `settled`, and removes the edits it settles from `open_edits`. It is sent through the same reviewed run as any revision of the document, and a settle written while a revision of the same document is waiting joins that waiting revision rather than opening a run of its own, under the existing rule that a document keeps one waiting revision.
5. **What the harness checks when the role writes, refusing the document back with each problem named.** A changed agreed passage with no entry; an entry for a passage the revision did not change; a word that is not one of the seven; `open` with no role, or naming a role that does not exist; `existing-work` or `new-work` naming an item the tracker does not hold; `new-work` naming an item created before the edit was made; `replaced` naming a passage or revision that does not exist; a `settle` naming an edit that is not open, or written by a role that does not own the document. The passage identity design's own refusal of an uncertain match comes first, so an entry always names a passage the harness has matched.
6. **Bounded.** A document holds at most 50 open edits. A revision that would open more is refused back, telling the role to settle some first. Each entry's text is held to the existing bound on a revision's reason, 1 KiB.
7. **Records written before this lands.** Revisions recorded before piece 6a lands carry no entries. The panel lists them as made before outcomes were kept, and never counts them as open.
8. **The ruling on a new list of waiting work.** Open edits are a list on a surface that remembers what is still owed, so they need the ruling the invariant on new waiting records requires. None of the four lists fits: an open edit is not a failure of a boundary, not a reason a run stopped, not a check a follow-up waits on, and not a reason a pull passed over ready work. It is a promise in a document that its owning role has not yet answered, and it is kept in that document's own header, beside the promise. It is ended only by the owning role's settle or by a later revision that replaces the passage. No schedule checks it again: it is seen on the page, in the Changes view, and as one line per document in the owning role's own briefing.

## How the page reads it

- **The outcome panel on real records.** For the selected passage, the dashboard reads the document's history from Git, newest first, and collects from each commit's header the entries naming that passage's identity, in `changed` and in `settled`. It serves them at `/api/documents/<id>/outcomes`, to the token alone, as the document's text is served. It reads at most the 100 most recent commits that touched the file; where there are more, the panel says how many were not read.
- **The open edits.** The page's line of what is unsettled in the document, the tree's counts, and the Changes view count each open edit from `open_edits`, each with the role that moves it next and how long it has been open, in local time with the zone named.
- **Asking for news of an open edit** goes through the ask act, as extended by piece 3, to the role named as moving it next, carrying the document, revision and passage. It decides nothing.
- **The example data goes.** In the same change, the outcome list and the Example heading leave the outcome panel, and the tests of section 8 of the parent design are kept passing: no real area carries the heading, and the area left on example data keeps it.

## Build pieces

Piece 6 is two pieces, because writing and reading can each be checked on their own, and together they would sit at the top of the project's range. Both follow piece 5.

- **6a. Recording outcomes.** The `outcomes`, `open_edits` and `settled` fields in the artifact header and their rendering; the outcome entries and the `settle` action in the document block; every check in ruling 5 and the bound in ruling 6, each with a test that the document is refused back naming the problem; the briefing line for a role's open edits. Follows the writer half of piece 5. About 450 changed lines.
- **6b. The outcome panel on real records.** The history read and its bound, the outcomes address, the open edit counts on the page, in the tree and in Changes, asking for news through the ask act, and removing the example outcomes and their heading. Browser tests at both screen sizes: every outcome is said in words; an open edit names who moves it next; a revision made before outcomes were kept is not counted as open; the panel carries no Example heading. Follows 6a and piece 3. About 400 changed lines.

## Restarts and ownership

Every fact here is in a document's header in Git, written once by the role that owns the document, through the reviewed run that publishes every revision. The dashboard holds nothing but what the browser keeps of the owner's last look. A restart onto a new build loses nothing, and a settle sent twice is refused the second time because the edit is no longer open.

## What was considered and not chosen

- **Keeping outcomes in the tracker, as notes on the work item.** Wording-only and declined edits have no work item, and the parent design rules that the outcome is in the revision log.
- **A separate yes or no for substantive beside the outcome.** It would ask the role the same question twice, and the two answers could disagree.
- **Keeping every outcome in the header for good.** The header would grow with every edit; the history in Git already keeps each one, and only the open edits need to be at hand.
- **Settling an open edit by editing the earlier revision's entry.** Revision entries are the record of what was said when; a later answer is a new revision, as a correction to a work item's notes is a new note.
- **Asking the owner to choose outcomes.** Every outcome is a decision of the role that owns the document; routing it to the owner would spend his attention on decisions the autonomy goal gives to roles.