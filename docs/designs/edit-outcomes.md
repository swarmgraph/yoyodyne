---
id: edit-outcomes
kind: design
title: 'What became of each edit to an agreed passage: recording the outcome, the open edits, and the outcome panel on real records'
supports:
    - v1-goals
built: built
parent: document-tree-as-the-specification
passages:
    - id: p1.1
      at: the-ruling/1
      words: Every agreed passage a revision changes gets exactly
      changed: 3
    - id: p1.2
      at: the-ruling/2
      words: 'What each word names. already-true names its evidence:'
      changed: 7
    - id: p1.3
      at: the-ruling/3
      words: Where it is kept. The entries go in
      changed: 1
    - id: p1.4
      at: the-ruling/4
      words: Settling an open edit later. The role that
      changed: 4
    - id: p1.5
      at: the-ruling/5
      words: What the harness checks when the role writes,
      changed: 7
    - id: p1.6
      at: the-ruling/6
      words: Bounded. A document holds at most 50 open
      changed: 3
    - id: p1.7
      at: the-ruling/7
      words: Records written before this lands. Revisions recorded before
      changed: 3
    - id: p1.8
      at: the-ruling/8
      words: The ruling on a new list of waiting
      changed: 3
status: active
revision: 8
changed:
    action: amended
    by: architect
    at: 2026-12-30T11:28:17.595963Z
    reason: 'Answers the reviewer''s report 755aa376: once the last verification piece (yoyodyne-vxx2w) lands, this design would still call the outcome panel''s correction unbuilt. Marks it and the whole design built, and says how the panel tells named evidence, an entry since taken out of the document, and an outcome recorded in words apart. No ruling changes. Read on the change''s commit 16e53195d; held until its item closes.'
approved:
    policy: approvals.designs
    revision: 8
    by: harness
    at: 2026-12-30T11:28:17.595963Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 48, for document-48.1 under the automatic approval policy
---
Part of: overview > dashboard > document-tree-as-the-specification

## What this is for

This is the child design for piece 6 of [the owner document page design](document-tree-as-the-specification.md), outcomes made real. Section 4 of that design rules that every edit that changes the meaning of an agreed passage ends with exactly one outcome, recorded in the revision log entry of the revision that made it, by the role that wrote it, and that an edit with no outcome yet stays listed, with the role that moves it next. This design says where that outcome is kept, how a role records one later, what the harness checks, and how the page reads it. It is part of the epic Owners work from the document tree as the product specification (yoyodyne-k6p43), and is the design the owner page child designs item (yoyodyne-fx0ry) owed for piece 6.

It serves the v1 goal that the approved document tree is the product's specification, in the words "every substantive edit is tracked to a stated outcome", and the goal of a traceable chain from the brief to verification. It is held to the standing goals of plain language and near autonomy: no outcome is asked of the owner, and every outcome is said in words.

It was written against main at aa778db3, read on December 27, 2026, and its build pieces were revised against main at 66ecdf5b the same day. What exists today and what is built were read again at 5c6ed3d9 on December 28, 2026, and the outcome panel in the change that built it (yoyodyne-47cq8) the same day. What naming evidence changes here was read on December 29, 2026 at 93672fc84, the approved commit of the change that builds it (yoyodyne-zgev7). How the panel gives an outcome of `already-true` was read on December 30, 2026 at 16e53195d, a commit of the change that builds it (yoyodyne-vxx2w).

## What exists today

- A document's header keeps only its latest revision that said something, its latest amendment and its latest approval (`internal/artifact/header.go`). Every earlier revision is in the file's Git history, in the header of the commit that recorded it.
- A revision entry holds what happened, under which role, when, why, what the role says it did to intent, and the outcomes of the agreed passages it changed (`Revision` in `internal/artifact/artifact.go`).
- A role records outcomes when it writes a revision, and settles open edits later with the `settle` action. The harness checks both and writes them into the header (`internal/artifact/outcomes.go`), and checks the work items they name against the tracker (`internal/chat/editsettling.go`). Each turn of a role that owns documents opens with the edits to them that are still open.
- A role names evidence for an agreed passage in the document's header, and an outcome of `already-true` names entries of that evidence (`internal/artifact/evidence.go`), as [verification made real](verification-made-real.md) rules.
- The header reader in `internal/artifact/store.go` refuses a field it does not know (`decoder.KnownFields(true)`), so a header carrying a new field is refused by any running copy of the harness built before that field.
- The page's outcome panel is read from the document's Git history (`ReadPassageOutcomes` in `internal/readmodel/documentoutcomes.go`) and served at `/api/documents/<id>/outcomes`. For an outcome of `already-true`, the reading gives each evidence entry the outcome names and says which of them the document no longer holds. Open edits are counted on the page, in the tree and in Changes, and asking for news of one sends a question to the role the document names as moving it next.
- [Passage identity](passage-identity.md) (piece 5) has landed: each agreed passage has an identity in the document's header, and each changed passage is matched to the one it continues, or the revision is refused back where the match is not certain.

## The ruling

1. **Every agreed passage a revision changes gets exactly one entry.** The role writing the revision names, for each agreed passage the revision changes, adds or removes, one of seven words: `already-true`, `existing-work`, `new-work`, `replaced`, `declined`, `wording-only`, or `open`. An edit is substantive exactly when its word is not `wording-only`, so the role's one answer says both whether the meaning changed and what became of it. A passage split in two gets an entry for each part, as section 4 of the parent design says. A new document needs no entries, because creating it edits nothing that was agreed before; an entry it does give is checked and kept like any other.
2. **What each word names.** `already-true` names its evidence: one or more evidence entries of the same passage, by their short names, separated by commas. The entries may be added in the same revision; a `settle` sent alone carries no evidence, so it names entries the header already holds. An outcome recorded before evidence had entries keeps its evidence in words, and the panel says it is as the role wrote it and has not been checked. `existing-work` and `new-work` name a work item by its identifier. An item that already exists when the revision is written is `existing-work`. Work for an edit is usually admitted after the edit is written, so the role writes `open` and settles it later with `new-work`. `replaced` names the passage identity or the revision of this document that replaces it. `declined` gives the reason. `wording-only` names nothing. `open` names the role that moves it next.
3. **Where it is kept.** The entries go in the new revision's own `changed` line in the header, under `outcomes`, each with the passage identity and the word, and what the word names. Edits still open are also listed in the header under `open_edits`, each with the revision number, the passage identity, the role that moves it next and when it was opened. Both are fields added to the header the harness already writes at publication, written only that way; neither is a new store.
4. **Settling an open edit later.** The role that owns the document records the outcome of an open edit with a new action in the document block, `settle`, naming the document, and for each edit the revision number, the passage identity, the word and what it names. It records a revision that changes no text, like an identity revision: it raises the revision number, moves neither the `changed` nor the amended line nor the count since approval, keeps its entries in the header under `settled`, and removes the edits it settles from `open_edits`. It is sent through the same reviewed run as any revision of the document. It carries no approval, and no approval setting puts it to the operator: what became of an edit is the owning role's to say, and an approval recorded there would read as one of the text. There is one exception. Where no reviewed run can carry a document, as in a project with no independent reviewer configured, a settle waits until the operator agrees to it being written, because it is then written straight into his checkout; it still records no approval in the document. A document keeps one waiting revision, so a settle and a waiting revision of the same document are joined into one, whichever was written first, and neither loses what the other said. Once the waiting revision's run has started, the later one waits behind that run as any other does.
5. **What the harness checks when the role writes, refusing the document back with each problem named.** A changed agreed passage with no entry; an entry for a passage the revision did not change; a word that is not one of the seven; `open` with no role, or naming a role that does not exist; `already-true` naming anything that is not an evidence entry of the same passage, in this write or in the header; `existing-work` or `new-work` naming an item the tracker does not hold; `new-work` naming an item created before the edit was made; `replaced` naming a passage or revision that does not exist; a `settle` naming an edit that is not open, or written by a role that does not own the document. The passage identity design's own refusal of an uncertain match comes first, so an entry always names a passage the harness has matched.
6. **Bounded.** A document holds at most 50 open edits. A revision that would open more is refused back, telling the role to settle some first. Each entry's text is held to the existing bound on a revision's reason, 1 KiB. The header keeps the latest 1,000 settled edits. Past that the oldest leave the header, so a document can always be settled, and each stays in the file's Git history, in the header of the revision that settled it.
7. **Records written before this lands.** Revisions recorded before piece 6a-2 lands carry no entries. The panel lists them as made before outcomes were kept, and never counts them as open. A revision written before then and still waiting to be confirmed is not excused: if it changes an agreed passage, it goes back to the role that wrote it, naming each passage that needs an entry, and no run is opened for it. Letting it through would leave an edit with no outcome that nothing lists as open.
8. **The ruling on a new list of waiting work.** Open edits are a list on a surface that remembers what is still owed, so they need the ruling the invariant on new waiting records requires. None of the four lists fits: an open edit is not a failure of a boundary, not a reason a run stopped, not a check a follow-up waits on, and not a reason a pull passed over ready work. It is a promise in a document that its owning role has not yet answered, and it is kept in that document's own header, beside the promise. It is ended only by the owning role's settle or by a later revision that changes the meaning of the passage or removes it, which records it as replaced by that revision; a later edit that is `wording-only` leaves it open. No schedule checks it again: it is seen on the page, in the Changes view, and as one line per document in the owning role's own briefing.

## How the page reads it

- **The outcome panel on real records.** For the selected passage, the dashboard reads the document's history from Git, newest first, and collects from each commit's header the entries naming that passage's identity, in `changed` and in `settled`. It serves them at `/api/documents/<id>/outcomes`, to the token alone, as the document's text is served. It reads at most the 100 most recent commits that touched the file; where there are more, the panel says how many were not read.
- **An outcome of `already-true`.** The reading compares what the outcome names with the evidence entries of the same passage in the header the outcome was read from. Where any of the names is an entry, the outcome names evidence: the panel lists each name and offers the verification panel, which gives the results; it gives no result of its own. An entry the document no longer holds for the passage is said to have since been taken out of the document. Where none of the names is an entry, the outcome was recorded before evidence had them, and the panel gives the words and says they are as the role wrote them and have not been checked. Reading any one match as enough is safe, because a write that names evidence is refused unless every name is an entry.
- **An edit with no recorded outcome.** The history can show that the passage's words changed where no entry says what became of the edit. An edit made before outcomes were kept in that document says so. One made since, such as an edit made by hand, or one whose settling change could not be read, is listed as not recorded. Neither is counted as open: only the header's `open_edits` says an edit is open and who moves it next, and the page guesses neither.
- **The open edits.** The page's line of what is unsettled in the document, the tree's counts, and the Changes view count each open edit from `open_edits`, each with the role that moves it next and how long it has been open, in local time with the zone named.
- **Asking for news of an open edit** goes through the ask act, as extended by piece 3, to the role named as moving it next, carrying the document, revision and passage. The server words the question and takes the role from the document's own record, and refuses where the edit is no longer open. Where that role has no conversation to reach, the Lead Product Manager is asked instead and the panel says why. It decides nothing.
- **No example data.** The outcome panel is drawn only from real records and has no Example heading. No other area of the page is on example data either. A test fails if an example file is served, or if the page or its script names one or carries that heading (`internal/dashboard/documents_test.go`).

## Build pieces

Piece 6 is three parts and one later correction to the outcome panel, all built. Writing and reading can each be checked on their own, and the writing is itself split in two because of the header reader. That reader refuses a field it does not know, so a document whose header carries `outcomes`, `open_edits` or `settled` would be refused by any running copy of the harness built before those fields. An older build can do without the fields: ignoring them lets it do nothing its own rules forbid. So the part that reads and keeps the fields shipped first, and the part that writes them followed, as for passage identity.

- **6a-1. The header keeps the three fields. Built.** It landed on main on December 27, 2026 (yoyodyne-qf41w). The `outcomes` entries on a revision's `changed` line, and the `open_edits` and `settled` fields, are read by the header reader, kept on `Artifact`, and written back unchanged (`internal/artifact/outcomes.go`, `store.go`).
- **6a-2. Recording outcomes. Built.** It landed on main at 19adc8da6 on December 28, 2026 (yoyodyne-5hiji.6). The outcome entries and the `settle` action in the document block, and their description in the write instructions every role is given; writing the three fields at publication; every check in ruling 5 and the limits below, each refusing the document back and naming the problem; and the briefing line for a role's open edits, which names at most 100 of them in one turn and counts the rest. The rule that `already-true` names evidence entries was added later, by the change that lets roles name evidence (yoyodyne-zgev7).
- **6b. The outcome panel on real records. Built** (yoyodyne-47cq8). The history read and its bound, the outcomes address, the open edit counts on the page, in the tree and in Changes, asking for news through the ask act, and removing the example outcomes and their heading. Browser tests at both screen sizes: every outcome is said in words; an open edit names who moves it next; a revision made before outcomes were kept is not counted as open; the panel carries no Example heading.
- **The correction to an outcome of `already-true`. Built** with the last piece on verification (yoyodyne-vxx2w), which changes the same page. Until then the panel gave one line for every such outcome, whether it named entries or was recorded in words. It now does what [How the page reads it](#how-the-page-reads-it) says. Its browser tests, at both screen sizes, show an outcome naming two entries, one naming an entry since removed, and one recorded in words (`internal/dashboard/browser/tests/document-conflicts-and-edits.spec.js`).

Where another design says a piece follows 6a, as [impact before work](impact-before-work.md) says of 7b, it follows both parts, and so follows 6a-2.

### The limits on the three fields

Confirmed on December 27, 2026, as 6a-1 holds them in code. They add to ruling 6 and are not settings:

- `open_edits` holds at most 50 entries;
- `outcomes` on one revision, and `settled`, each hold at most 1,000 entries. A header holds at most 500 passages, and one revision can remove every one and add as many new ones, each with its own entry, so 1,000 is the most one revision can need;
- what one entry names is at most 1 KiB.

The existing limit of 512 KiB on a document's whole file still applies. A revision whose entries would take the file past it is refused back to its writer, as one too long is today.

### What 6a-2 waited for

This wait is over, since 6a-2 has landed. It is kept because piece 7b waited for the same two conditions, and because the last point below still holds.

Ruled on December 27, 2026, on the development manager's question, put by the Lead Product Manager, whether a copy of the harness other than a running service could meet the new fields on an older build. The code was read at main 2e411c6e. An older build that meets a header it cannot read leaves that document out of what it loads, names it among its problems, and goes on with the others (`Store.Load` in `internal/artifact/store.go`). It changes nothing in the file. So an older copy is harmful only where work would go on without the document and nobody would know.

**6a-2 was to be admitted once both of these were true, read by the development manager:**

1. A health observation shows every supervised service running a build that contains 6a-1.
2. No run in flight has a worker, as its run record names it, on a build from before 6a-1. The scheduler hosts the runs it starts, so its own move settles those. A run a person started from a terminal has a process of its own, and this is what finds one.

**These did not hold it back:**

- **The installed `yoyo` command.** The services run the installed command, so once they are on a build with 6a-1 the command is as well.
- **A chat session left open on an older build.** It leaves the document out, says which one and why, and writes nothing to it. Closing the session and opening it again ends that. Waiting for every open terminal would let one forgotten window hold the work with nobody able to see it.
- **A service put back on an older build.** Nothing found in the supervisor's code does this by itself; it always moves services forward. Once the first document carries one of the fields, a build from before 6a-1 must not be installed again. If a person does it anyway, the documents carrying the fields are left out and named, no document is lost, and installing a later build ends it.

**Rejected:** raising a version number in every document's header, so an older build refuses by version. The reader already refuses the field and names it, so a version would add a second way of saying the same thing. Also rejected: waiting a fixed number of days, which proves nothing about what is still running.

### Why these parts

Part 6a-1 was not combined with impact piece 7a, though both change the header reader and combining them would have meant one wait for every service rather than two. 7a could not start before owner page piece 4, while 6a-1 could start at once, so combining would have held the outcomes reader behind piece 4. The combined piece would also have been about 650 changed lines, over the top of the project's range, with no reason it could not be checked on its own. Piece 7a is a new header field too, so the piece that first writes it, 7b, waited for the same two conditions, read for a build containing 7a.

The three parts were estimated at about 900 changed lines, against 850 before the split, because the reader's tests stand on their own. Each is checked by its own tests. The correction was estimated at about 80 changed lines, too small to be a piece alone.

## Restarts and ownership

Every fact here is in a document's header in Git, written once by the role that owns the document, through the reviewed run that publishes every revision, or straight into the checkout where no run can carry a document (ruling 4). The dashboard holds nothing but what the browser keeps of the owner's last look. A restart onto a new build loses nothing, and a settle sent twice is refused the second time because the edit is no longer open.

## What was considered and not chosen

- **Keeping outcomes in the tracker, as notes on the work item.** Wording-only and declined edits have no work item, and the parent design rules that the outcome is in the revision log.
- **A separate yes or no for substantive beside the outcome.** It would ask the role the same question twice, and the two answers could disagree.
- **Keeping every outcome in the header for good.** The header would grow with every edit; the history in Git already keeps each one, and only the open edits need to be at hand.
- **Settling an open edit by editing the earlier revision's entry.** Revision entries are the record of what was said when; a later answer is a new revision, as a correction to a work item's notes is a new note.
- **Counting an edit with no recorded outcome as open.** An open edit names the role that moves it next, and nothing recorded names one for it, so the page would have to guess.
- **Giving an entry's result in the outcome panel.** The verification panel already gives it, and a second reading of the same result could disagree with the first.
- **Asking the owner to choose outcomes.** Every outcome is a decision of the role that owns the document; routing it to the owner would spend his attention on decisions the autonomy goal gives to roles.
- **Writing the fields in one piece with the reader.** Any running copy of the harness on an older build would refuse every document whose header carried them, for as long as a move onto a new build is held.
- **Combining the reader part with impact piece 7a.** See Build pieces: it would hold the outcomes reader behind owner page piece 4 and make a piece over the project's range.
