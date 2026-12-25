---
id: design-document-upkeep
kind: design
title: 'Design document upkeep: covered code in headers, part descriptions, a check after each landing, a weekly budget, and designs before a developer starts'
supports:
    - v1-goals
    - operations-goals
covers:
    - internal/doccoverage
    - internal/doccheck
checked_at: 536a9d0fa37885bd503d162adc3f21e8cd1e3b1c
built: partly built
parent: documents
status: active
revision: 23
changed:
    action: amended
    by: architect
    at: 2026-12-25T19:21:30.348663Z
    reason: 'Puts back the ''Not asked again'' rule that revision document-7051.1 dropped by mistake: a document whose latest recorded answer is untrue, and whose covered paths have not changed since, goes straight to a writing turn with no further quick check. The reviewer of that revision''s run noticed (report 7775e6bf), and the guide on keeping documents true and the code still rely on the rule. Nothing else in the section changes from document-7051.1, including the ruling on the stopped weekly header landing (yoyodyne-arenz).'
approved:
    policy: approvals.designs
    revision: 23
    by: harness
    at: 2026-12-25T19:21:30.348663Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7053, for document-7053.1 under the automatic approval policy
---
# Design document upkeep

Part of: overview > documents

## What this is for

The operator directed on December 2, 2026 that design documents be written before work needs them and kept true as the code changes, the same way whether the factory runs on its own, in epic mode, or by hand. On November 21 he had asked for a review of every design against the code (yoyodyne-ifd.437.84), because stale designs had misled builds twice that day. That review was one long effort by the architect and could not keep up: by the time a design was corrected, the code had moved again. This design makes upkeep a standing part of the product rather than a project.

It serves the goal of a traceable chain from the brief through goals, designs, work, code changes and verification: a design that no longer says what the code does breaks that chain silently. It is held to the goal that spend follows the work and the goal that spend is visible, because every check here costs provider calls, and to the standing goals of plain language and near autonomy: nothing here asks the operator anything in the ordinary course.

Two rules hold throughout, and every piece below is checked against them:

- **Nothing waits for a document unless it was already going to wait for a design.** No run, landing or selection is delayed by a document being behind the code.
- **Documents do not take code's turns in the merge queue.** A document landing never delays a code change's landing.

## The four assumptions

Four decisions are the operator's and were pending when this was written. This design is built on the recommended answer to each. If he answers otherwise, only the parts named change.

- **(a) A developer's change may correct a part description, but not a design decision.** Assumed. If he answers that developers may not touch part descriptions, piece 2 drops the developer's correction, and an untrue part description waits for the quick check and the scheduled run like any other document due. Nothing else changes.
- **(b) The weekly upkeep budget starts at about a tenth of the previous week's provider cost.** Assumed, as the default of one setting. If he names another figure, only the default changes.
- **(c) Part descriptions live in one folder, each header naming the code it covers.** Assumed: the folder is `docs/parts`. If he chooses descriptions filed beside their code instead, the map in piece 1 reads headers from those files too; the header and every rule about it stay the same.
- **(d) The page's Open links open a copy of main that nobody edits, never the project's own checkout, in VS Code unless the configuration names another editor.** Assumed. If he answers otherwise, only the link piece 1 builds changes.

## 1. Headers: what a document covers and when it was checked

Every design, specification, decision and part description that describes code carries two header fields beside its existing ones:

- `covers`: a list of repository entries. Each is a file, a folder, or a pattern. A folder covers everything under it. A pattern is a folder followed by a file name holding `*`, such as `internal/orchestrator/mergequeue*.go`, and covers the files directly in that folder whose names it matches, not files in folders below. A document that describes no code, such as a decision about process, leaves the field out and is never listed as behind.
- `checked_at`: the commit on the target branch the document was last checked against, as a full commit id.

Where entries in two part descriptions both take in one file, the most specific one says which part covers it: a file beats a pattern, a pattern beats a folder, and a deeper folder beats a shallower one. Two equally specific entries that take in the same file break the rule. The full rule is decision 14 of [the documents pass design](documents-pass.md), and the piece of that pass that lets a covers entry name files by a pattern (yoyodyne-0h6f) builds it; section 2 reads it the same way.

The harness writes both fields, and a role never types a commit id:

- `covers` is a field of the document write action that every role writing documents already uses, beside the title and what the document supports. A write that gives it puts it in the header. A revision that leaves it out keeps the header's existing `covers`, and a revision that gives an empty list removes it. The write refuses a pattern that cannot be read or that matches no file.
- `checked_at` is set by the run that publishes the document, when it builds the document's commit, to the target branch commit that run started from. The store that keeps a waiting document does not know the target branch and does not need to: the publishing run does. If a landing between that run's start and its merge changed a covered path, the document shows as behind, which is the safe direction to be wrong in.
- A person editing a document by hand may set both; the header check below holds them to the same rules.

Both are built in the first build piece (yoyodyne-ihd7.2), with the header fields themselves; without them every document lists as covering no code and the Design Documents page stays empty. Until the scheduled run of section 5 exists, a design gains `covers` when the architect next revises it, and part descriptions start with it. Two alternatives were rejected: having the store look up the target branch's commit when a document is written, because the store would take on a job only the publishing run needs, and leaving both fields to the scheduled run, because the map and the page would stay empty until the fourth piece.

Invariants keep their own scheme and already name the paths they constrain under scope; the map reads scope as covers and does not ask them to change.

The header check, added to the document checks, refuses a header whose `covers` names a path that does not exist at the commit being checked, or whose `checked_at` is not a commit on the target branch. A document with no `covers` is not refused, and is listed by the map as describing no code.

**A checkout without its history.** The check can tell that a commit is off the target branch only where the checkout holds that branch's history. On December 3, 2026, 31 correct headers failed GitHub's test job because that job checked out only the latest commit, so the commits their `checked_at` named were not there to find (the fix for checkouts without history, yoyodyne-wd2q). The rule is:

- **Cannot tell, not refused.** Where the commit named in `checked_at` is not in the checkout at all, the check reports that it cannot tell because the history is missing, and does not refuse the header as off the target branch. A correct header is never failed for the way a checkout was made.
- **GitHub's test job fetches the whole history,** so a `checked_at` truly off the target branch is refused there as it is in the harness's own checks. Only jobs that run the full tests pay for the fetch: a change that touches only documents passes in that job's first step, before any checkout.
- **The harness's own document checks have the history** and refuse a header truly off the target branch before the document lands. That is what keeps such a header off main. GitHub's test job checks every document header in the repository, so a wrong header that did reach main would fail the next code change's job, a change that never touched it.

Rejected: refusing a commit the check cannot find, because it fails correct headers in every checkout made without its history. Also rejected: leaving GitHub's test job without the history, which an earlier revision of this design chose to keep that job short. The cost falls only on jobs already running the full tests, and without the history that job cannot refuse a wrong header at all.

**Why still true results are not written into the header at once.** A quick check after a landing (section 4) that finds a document still true would, if it moved `checked_at` in the file, make a document landing for nearly every code landing. That breaks the second rule. So the harness records each check's result in its own record of document checks, kept in its state folder, and the header's `checked_at` moves only when the document's text changes, or in the one landing a week that section 5 describes. Wherever the harness says when a document was last checked, it reads the later of the header and that record.

## 2. The map of covered and uncovered code

The harness answers three questions from headers, its record of document checks and the target branch's history alone, with no provider call:

- **Which documents cover a file.** Every document whose `covers` names the file, holds a pattern that matches it, or holds a folder above it, most specific first: a file before a pattern, a pattern before a folder, and a deeper folder before a shallower one. The part description that covers the file is the one whose entry is most specific, read by the rule in decision 14 of [the documents pass design](documents-pass.md); the piece of that pass that lets a covers entry name files by a pattern (yoyodyne-0h6f) builds the pattern reading, and until it lands every entry is a file or a folder.
- **Which code no document covers.** Every file Git tracks under the configured code folders that no part description covers, by a file, a pattern or a folder. Only part descriptions count here, because a design covering a whole folder says how a feature was meant to be built, not how a part works now. The code folders are a project setting, defaulting to every tracked file outside the document homes.
- **Which documents are behind the code.** A document is behind when a commit after its last check changed a file it covers.

The map is worked out afresh when asked, never stored, so a restart loses nothing. It is offered as a command (section 8), to status, to the dashboard, and to the harness when it chooses what to hand a run (section 3).

## 3. Part descriptions

A part description is a short account of how one part of the product works now. Where a design says why something was built and what was rejected, a part description says what is true today, for a developer or reviewer about to change it.

**Kind.** It is a ninth kind in the artifact contract, `part`, filed in `docs/parts`, owned by the architect. The architect creates one and decides its scope. Under assumption (a), a developer whose change makes a part description untrue corrects it in the same change, and that correction is judged by the reviewer with the rest of the change. A developer may correct what the part does, its connections, where its code is, how to test it and its traps; a developer may not change the rules that must hold, which record design decisions. A correction to that section is refused by the reviewer and goes to the architect as a proposed amendment, exactly as a change to a design does today.

**Sections.** Each has these headings, in this order, and the document check refuses one missing any:

1. What the part does.
2. Rules that must hold.
3. What it connects to.
4. Where its code is.
5. How to test it.
6. Known traps.

**Size.** At most 16 KiB, refused by the document check above that. A part that cannot be described in 16 KiB is split into two parts. The limit keeps every description readable in one repository read with room to spare, and keeps what a run is handed small.

**Which parts get one.** Seventeen, named here so that the coverage map has a target:

1. The backlog order and the scheduler that picks work.
2. Developer runs: checkouts, sessions and what a run is handed.
3. Checks: which run, where, and what they record.
4. Independent review.
5. Integration: publishing, pull requests and the merge queue.
6. Stopped runs and their recovery.
7. Writing, confirming and landing documents.
8. The tracker and how the harness reads and writes it.
9. Provider adapters, accounts and models.
10. Conversations and the management roles' recurring passes.
11. Reports, asks between roles and the operator's closed list.
12. Epic mode.
13. Status and factory health.
14. The dashboard.
15. Slack.
16. Configuration and role definitions.
17. Cost recording and the weekly figures.

The first descriptions are not drafted by hand. Once piece 2 lands, each missing part description is a document due (section 4) and the scheduled run writes them within the budget, the parts most often changed in the previous month first.

**What runs and reviewers are handed.** Every run is handed the documents covering the code its item touches, and no others. Before a run starts, the code an item touches is the paths named in its description and notes and in the documents that answer it; once a run has a change, it is the paths the change touches. The reviewer is handed the part descriptions covering every path the change touches. Where the covering documents together exceed what a run is handed for documents today, the part descriptions go first, then designs nearest the paths first, and what was left out is named.

## 4. The quick check after each landing, and one list of documents due

When a change lands on the target branch, the harness takes each document covering a path it touched and asks one question of the lightest configured model: given this document and this change, is the document still true, untrue, or can it not tell? The check after a landing is handed the document whole and the change that landing made to the covered paths only. It answers with one of the three words and at most three sentences saying why. It has no tools.

- A document over 64 KiB is checked section by section (yoyodyne-ejvv). It is cut at its headings, outside code blocks and the frontmatter, into as few parts as fit, each made of whole sections and at most 64 KiB, and at most four parts. Each part is one call, handed that part, the same change, and a line saying which part of how many it holds. One untrue part makes the document untrue, naming the part, and the parts after it are not asked. Otherwise, any part that cannot tell, or that was not asked, makes it cannot tell. Only every part found still true makes it still true. Each part counts as one check against the limits on checks and against the budget, and a document is not begun unless what remains can cover all of its parts.
- A document with one section over 64 KiB, a document that would need more than four parts, or a change to its covered paths over 32 KiB, is not sent. It is recorded as cannot tell, with that reason, and nothing is spent.
- A person's check (section 8) and the scheduled run (section 5) are handed what the document's last check has not seen, not one landing's change. That is the change to the covered paths since the last check, starting from the commit before it when the document is untrue or not behind, or the covered files whole when it was never checked. A person's check holds this to 32 KiB, as the check after a landing does, and the scheduled run holds it to 64 KiB. Past its limit nothing is sent and the check is recorded as cannot tell.
- A change that only touches documents, or that is itself the document's own revision, is not checked against that document.
- A **still true** answer is recorded against that commit, and nothing more is spent on the document.
- An **untrue** answer puts the document on the list as needs update, with the check's reason.
- A **cannot tell** answer puts it on the list as needs review, with the reason.

**Why section by section.** Without it, a large design found true could never leave the list: the check refused it, and nothing else could record it as checked at a commit. The other way considered was to record a role's own finding that a document is still true as a check. It was rejected because it would add a second way to clear a document, apart from the one record of checks, and its finding would not say what was compared. Four parts is the limit because it caps a large document at four calls; a document needing more is too large to keep true this way, and splitting it is the architect's to do.

The check runs after the landing, never before it, and nothing waits on it. Its cost is recorded under the kind document upkeep, per document and per landing, and counts against the weekly budget (section 5). When the budget is spent, no quick check is made: covered documents are left behind, and the list says the budget is spent.

**The list of documents due.** There is one list, worked out from the map and the record of document checks, never stored apart. Each document on it is in one of three states, each a word:

- **needs update**: the last check found it untrue, or it is a part description the map says is missing for a named part.
- **needs review**: the last check could not tell, or it is behind the code with no check since.
- **current**: neither.

Status shows how many documents are in each of the first two states and the oldest of them. If the harness was down while changes landed, those documents are simply behind and shown as needs review; nothing tries to make up the missed checks at once.

**The review of every design against the code (yoyodyne-ifd.437.84).** Its findings records under the diagnoses folder become the first list. When piece 3 lands, every design a finding marks as built differently or not built is seeded as needs update with that finding as its reason, and every design with no findings record as needs review. The revisions that review still owes are then worked from the list under the budget like any other, and consolidating overlapping designs stays the architect's judgment, recorded on the list as needs update with the consolidation as its reason. The Lead Product Manager decides whether that item then closes as replaced.

## 5. The scheduled run within a weekly budget

**The run.** Once a day, the harness takes documents due, needs update first, then needs review, the longest waiting first in each, and works them in a conversation of the architect's own kept for document upkeep, apart from the conversation where she does her other work. Each document is one turn of that conversation, started afresh, on the model configured for document upkeep, defaulting to the standard model and never the strongest.

- **No tools.** The provider adapters refuse every tool to a role that only reads, and this design does not change that. The turn reads the repository the way the architect's conversation already does: it names paths, and the harness reads them at the current commit of main and hands them back. It is handed what the last check found, the change to its covered paths since it was last checked, and the document: whole where it is at most 64 KiB, and otherwise one part of it, as the next point says.
- **A document over 64 KiB is revised one section at a time (yoyodyne-iv8p).** The turn is handed the part the check found untrue, cut at its headings exactly as the check cut it (section 4), and the headings in that part it may name: those whose whole section, subsections included, lies inside the part, and which the document has only once. It writes a revision naming one of those headings, which replaces that section and leaves the rest of the document as it is. For a document found to contradict another, the part handed is the one holding the passage quoted from this document. A document has one waiting revision at a time, so a turn revises one section; once that revision lands the document is checked again, and another untrue part is found and revised then. A large document found untrue by a check that did not say which part is checked again section by section first, so that it does.
- **A large document that cannot be revised this way gets no turn.** That is one with a section alone over 64 KiB, one where the part found untrue has no heading whose whole section lies inside it, and one whose part as recorded is no longer a part of the document. It is recorded as untrue with that reason, nothing is spent, it stays at needs update for the architect, and it is not tried again until the code it covers changes. The run's log names each one.
- **The ordinary route.** It writes through the same document block the architect's conversation uses, so a revision gets the word and link checks, confirmation under the designs approval setting, and a reviewed landing, recorded under the architect with the upkeep conversation named. Or it records that the document is still true after all, which clears it from the list.
- **Its own limits.** The upkeep conversation has its own count of waiting documents, with the same limit as any conversation, and its own count of returned runs, so it never takes the places of the architect's ordinary conversation and never stops her ordinary writing. When its waiting places are full, the documents still due stay on the list and the run stops for the day, saying so on status. A document it wrote that epic mode keeps waiting is shown and handled as section 7 says for any writer.
- **One document per turn.** A second document written in the same turn is refused and stays due.
- **Not asked again.** A document whose latest recorded answer is untrue, and whose covered paths have not changed since, is taken straight to a turn with no further quick check.

A turn stopped by a restart leaves its document due.

The run is the architect's: what it writes is recorded under the architect, and a document it cannot settle from the code is left on the list as needs update with what it found, for the architect's next pass. It never takes a developer seat.

**The command that writes one document.** `yoyo document update` (section 8) is one turn of the same upkeep conversation on the one document named, through the same route and the same budget, and revises a large document one section at a time the same way. It is built with the revision writing, in the second half of piece 4 (yoyodyne-ihd7.5.1), not in the epic mode piece (yoyodyne-ihd7.7), which lands without it; nothing waits for it. Until it is built, the command is not offered.

**The budget.** The setting `documents.upkeep_weekly_budget` names the most the harness spends on document upkeep in one week, in dollars. Left unset, it is a tenth of the previous week's known provider spend, as the weekly figures record it; in a project's first week it is unlimited until one week has been recorded. The week is the one the weekly figures already use. Both quick checks and scheduled runs count, by provider reported cost, and so does the command that writes one document. The run checks the budget before each document and stops when what is left would not cover the larger of that document's last upkeep cost or one dollar. Status shows the budget, what has been spent, and when spent, that documents due wait until the next week begins, with its start in local time.

**The weekly header landing.** Once a week, the first scheduled run of the week makes one landing that brings document headers up to date: it moves `checked_at` in every document whose record says still true at a later commit, writes a `built` value into a header that has none where an upkeep turn found the value, and rewrites a "Part of" line that no longer matches the chain of parents. It is one document landing for the whole week.

- **The harness's own write, not a role's.** In each file it makes only those three edits, and each only where the landing names it for that file. It starts from no conversation and needs no confirmation. It is not a revision of any document: it does not raise `revision`, and it adds no entry to any document's revision log or approvals, so what the documents rule says each revision write raises is untouched by it. It is recorded in the harness's record of document checks with each file and the commit it moved to.
- **Still reviewed.** It goes through the route for landing documents and runs the document checks. Before any check runs, the harness refuses a change that does anything to a file beyond those edits, and its reviewer is told that only those three edits may change and refuses the landing if anything else did.
- **Handed back.** Every header stays as it was. The record of document checks still says what was checked when, so nothing is lost, and the next week's landing tries again.

**A stopped header landing is never run again within its week (yoyodyne-arenz).** At about 07:00 PST on December 25, 2026, the development manager re-ran the stopped header landing for the week of December 21 (run c010fbcf, pull request #5711). The part that recorded the decision was still on a build from before the change that refuses such a decision (yoyodyne-ud9aa, landed 06:49 PST). The re-run was counted against the run, and writing the decision onto a work item named after the run then failed, because the tracker holds no such item. This settles what such a stop is offered.

- **Nothing is written to the tracker.** The run is recorded under its own run identifier in place of a work item, so a decision on it is kept on the run's own record alone, as `internal/chat/ownitemdecision.go` already does.
- **Its answers are wait, escalate and retire.** A `retire` ends the run at once, through the same steps as a document publication's `retire` (`runstate.DocumentDecisionRetire`, carried out in `internal/orchestrator/documentdecision.go`). Its open pull request is closed, its branch and checkout are removed, and its document landing place is given back. The record of document checks gets the line saying the landing was handed back, so every header stays as it was. A re-run, a repair and a re-scope stay refused (`ownItemRefusal` in `internal/runstate/stopdecision.go`).
- **The next week ends what was left.** When the next week's landing is worked out, the harness first retires, through the same steps, any earlier week's header landing that is still stopped. So a `wait` is never left with nobody to end it, and the development manager never has to come back to it.
- **A decision that is not recorded spends nothing.** What a decision spends on the run's record changes only in the write that records the decision. A decision refused before that write, or a write that fails, leaves every count on the record as it was.
- **The re-run spent on December 25 is not given back.** A re-run no longer answers that stop. Run c010fbcf is retired, either by the development manager or by the landing for the week of December 28, and that landing carries whatever header moves are still due.

Rejected: a re-run of the header landing within its week. It would need a second run identifier for the week, and its moves would have to be worked out from a later commit of the target branch. That makes it a new landing rather than this one again. The next week's landing already works the moves out afresh from the commit it starts at, and headers that wait a few days cost nothing: the record of document checks keeps what was checked when. Also rejected: leaving `wait` as the only way to end such a stop. That keeps a pull request open and a stop on the development manager's list until a person or a pass remembers it.

**Build piece (yoyodyne-arenz), about 350 to 500 changed lines.** It covers four things. `retire` is offered for a header landing in `runstate.DecisionsAccepted` and carried out through the publication's retire steps. The next week's landing retires an earlier week's stopped header landing before it starts. A decision is recorded and its spend counted in one write on the run's record. Tests show a refused re-run that writes nothing to the tracker and spends nothing, a failed recording that leaves every count as it was, a `retire` that closes the pull request and gives back the landing place, and the next week's landing retiring the earlier stopped one.

**Rejected.** A fresh architect conversation for each document, because it would escape the limit on waiting documents that every conversation is held to. Giving the upkeep turn tools that read the repository, because roles that only read are refused tools, and reads through the harness already serve. Recording the header landing as an architect revision of each document, because it changes no text a role decided, and would fill every revision log with entries saying nothing. For large documents: raising the 64 KiB a turn is handed, because the limit is what keeps a turn on the standard model within its window, and the largest designs would outgrow any fixed figure; and revising every untrue part in one turn, because a document has one waiting revision at a time, and one section per landing keeps each revision small enough to review against the part the check named.

**Documents do not take code's turns.** A document landing runs the project's document checks only, on its own count of landings, never on a developer seat, as the route for landing documents already says. Where the merge queue is on, a document entry never starts ahead of a code entry that was already waiting when the document joined the queue, and priority 0 code goes ahead of a document whenever it joined; code of any other priority that joins after a document does not hold the document back. The whole order is stated in one place, [the merge queue design's section on the order the queue takes entries in](merge-queue-design.md#3-the-order-the-queue-takes-entries-in), and the decision record on documents and code in one merge queue points to it rather than restating it. This was checked on December 4, 2026, against main at commit 7398b1fe: the queue's order code (`internal/orchestrator/mergequeueorder.go`) already keeps this rule, and its tests show it (`TestADocumentNeverStartsAheadOfCodeAlreadyWaiting` in `internal/orchestrator/mergequeueorder_test.go`), so piece 4 changes nothing in the order.

## 6. Designs before a developer starts

The hold already exists: an item carrying the `needs-design` label, or depending on an open design item, is not started (the needs-design design). Whoever admits or breaks down the work sets that hold under the instruction clause item (yoyodyne-2kr.5); this design does not repeat that clause or add a second way to wait.

What changes is when the architect is told. Today the architect is woken when the label is set, and takes labelled items in the order she reaches them. With this piece:

- The wake names every held item in backlog order, with how many ready items stand ahead of it.
- An item held for a design that comes within twice the number of developer seats of the head of the backlog is put to the architect again at once, marked as next to be picked, even if it was put to her before.
- The architect's pass takes held items nearest the head first.

So an item that is going to wait waits less. No item without a hold is delayed: the piece adds no hold, and a test shows that an item with no label and no design dependency starts exactly as before.

## 7. Epic mode

While epic mode is on, one test decides everything in this section: whether a document is inside an open epic. A document is inside when it answers an open epic or a member of one, or when it covers code a member of an open epic touches. The code a member touches is found as in section 3: its description, notes and answering documents before it has a run, and the paths its runs changed after. A document answers an item through the `answers` field of the document write action, or through the first word of its latest revision's reason, as before; both still count, and the instructions name only the field. A document kept waiting that the operator has let land (below) counts as inside for this test alone.

This section was revised on December 2, 2026 for the operator's four additions of that afternoon (yoyodyne-icea). In another project run in epic mode, three architect revisions were written, confirmed and then kept waiting without anyone being shown, because none named the epic item it served; at least two did serve members. Before this revision, a document written outside the epic waited as such documents had always waited, with no line on status and nobody woken. That no longer holds. It was revised again the same evening, after the reviewer of the second build piece found that nothing carried out the operator's answer to the question below; the fourth build piece now does. It was revised a third time later that evening, after the reviewer found that the answer was to be kept on the waiting record, which drops a document as soon as it may start; the answer now has a record of its own.

### Writing a document while epic mode is on

- **Refused when written, not kept waiting.** A document write from any role, of any kind, that is not inside is refused when the harness receives the block, before anything is recorded or confirmed and before any check is run. The refusal comes back in the same message, as a word check refusal does, so the text is still in the writer's reply and is written again there with a member named. Nothing is kept for a refused write.
- **What the refusal lists.** The open epics, each by title and identifier, and up to 20 of their open members, each by title and identifier: first the members waiting on the writer's role (for the architect, items carrying the needs-design label; for any role, items whose executor is that role's conversation), then the rest in backlog order. It says how many members were left out, and that `answers` may name an epic itself. It ends with one line: where the operator asked for this document himself, he can let it in with `yoyo epic allow`, naming the document and the role (below), and the role then writes it again.
- **`answers` is not made a required field.** A write whose `covers` reaches code a member touches is inside without it, and the write's result names the member the covered code matched, so the link from the document to the member is still recorded.
- **Which covers are tested.** A revision that gives `covers` is tested against what it gives. A revision that leaves `covers` out is tested against the covers the document's header already names, because section 1 keeps those, and they are what the document will cover once it lands. A model never has to type a document's covers again for its revision to pass.
- **Told before drafting.** While epic mode is on, every turn of a role that writes documents opens with one line naming the open epics and how many open members each has, so a role does not spend drafting on a document it cannot land.
- **Never refused.** A person's own command (section 8) or edit by hand. A write that `yoyo document update` makes for a person is that person's command. A write the operator let in with `yoyo epic allow` (below) is treated the same way.
- **The scheduled run** decides which documents are inside before it starts any turn, by the same test the refusal uses, and starts no turn for a document outside, so nothing is spent on one; that document stays on the list as due and is not drafted. Each turn it starts is handed the member that made its document inside, and its write names that member in `answers` unless the document's covers already reach that member's code. If such a write is still refused, the document stays due with the refusal recorded as what was found, gets no second turn that day, and the refusal is reported to the architect as a fault in this choosing, not left to wait until the code changes. A test shows a document outside gets no turn and no spend, and a revision of a document inside that leaves `covers` out is accepted. The scheduled run never reads what the operator let in: its choosing and its refusals are exactly as above.

#### Letting in a document the operator asked for

Added on December 24, 2026 (yoyodyne-qt3ml). On December 21 the operator asked the Lead Product Manager to draft the goals document for the director goal. Her write was refused because it served none of the open epics, and he had no way to let it in: `yoyo epic land` takes only a confirmed write already kept waiting, and a refused write is never kept, so there was nothing for it to name. The only exception, a person's own `yoyo document update`, runs through the architect's document upkeep conversation and cannot carry a new document from another role.

- **The act.** `yoyo epic allow <document-id> --role <role> --words "why"`. It is a person's act, refused to every process the harness launched for a role or started itself, by the same check `yoyo epic add` and `yoyo epic land` use. The operator may run it himself or have his own assistant run it for him, as for the other epic commands. It is refused while epic mode is off, for a role that owns no kind of document, and with `--words` empty. The document identifier may name a document that does not exist yet, because the refusal names the write by the identifier the role gave it, which is how a new document is let in.
- **What it lets in.** Every write of that one document by that one role, in any conversation of that role except the scheduled document run, is not refused for being outside the open epics, and its waiting record is marked as a person's write, using the mark `yoyo document update` already sets (`runstate.DocumentPublication.ForPerson`), so the decision on what may start does not hold its publishing run for the epics either. Nothing else about the write changes. It is still checked for who owns the kind, where it is filed, its shape, its words and its links; it is still confirmed under its kind's approval setting, so a goals document that adds a goal still waits for the operator's approval; and it lands through its own reviewed run. It lets in no other document, no other role's write of the same document, and no work item.
- **How long it stands.** Until a publishing run of a write it let in lands on the target branch, or until epic mode ends, whichever is first; a revision written after a run was handed back is still let in, because the document has not landed. A second `yoyo epic allow` for the same document and role while one stands is refused, naming the first. After it has ended, the next write is judged as any role's is.
- **Where it is kept.** In a record of its own in the harness's state folder, `epic-scope-document-allowances.jsonl`, beside the record of named epics and the record of the operator's answers about kept documents. One line per act, naming the document, the role, who gave it, from where, when, and his words; only ever added to, by the same code that writes the record of answers, published as a new file holding the old bytes and one more line. It is not added to the record of answers or to the record of named epics, because older builds read both strictly and would refuse a line they do not know, which would stop every start while epic mode is on; an older build never reads this new record, so at worst it refuses a write the operator let in, which is the safe direction and lasts only until every part moves to the new build together. Its reader ignores a field it does not know and refuses only a schema version above its own, so a later field does not repeat that failure. Whether the allowance has ended is worked out from the run records' publications of that document, never written back onto the record.
- **What anyone can see.** `yoyo epic list` names each allowance that stands, with the document, the role, when it was given and his words. The write's result in the role's conversation says it was let in by the operator's `yoyo epic allow`, and the operator is told afterwards as for any write.
- **Restarts.** The record is read fresh on every write, so a restart changes nothing; a write the role sent before the act and was refused is not recovered, and the role writes it again, as the refusal line says.
- **Rejected.** Letting `yoyo epic land` take a refused write, because nothing is kept for a refused write and keeping one would bring back the silent waiting this section ended. Letting in any write made in a turn the operator typed, because a role writes in those turns too and could write anything there. Letting a role record that the operator asked, because then a role's own words would open the way, which is what this section refuses. Putting the allowance on the record of answers, because older builds read that record strictly.

**Build piece 5 (yoyodyne-qt3ml).** The `yoyo epic allow` command and its refusals, the new record with its tolerant reader and its one writer (the test that only one package writes the epic records names it too), the refusal reading it in a role's conversation and not in the scheduled document run, the person's mark on the waiting record, the line it adds to the refusal, and `yoyo epic list` naming standing ones. About 350 lines with tests. It needs nothing else first.

**What a reviewer can check for piece 5.** With epic mode on and an allowance for document D and the Lead Product Manager: her write of D answering nothing is recorded and confirmed under its kind's approval setting, and its publishing run is not held for the epics; the same write without the allowance is refused exactly as before; her write of another document, the architect's write of D, and a write of D in the scheduled document run are each refused; after a run of D lands, her next write of D is refused; `yoyo epic allow` run from a process the harness launched for a role is refused; and the record of named epics and the record of answers are exactly the same, every byte, before and after the act.

### What the architect's instructions say

The shipped architect persona, in its How to work list, gains this sentence, exactly:

> While epic mode is on, every document you write names what it serves: put the open epic, or the member of one that it serves, in "answers", or list in "covers" code such a member changes. A document that does neither is refused when you write it, with the members you can name, so write it again in the same reply naming one of them. A document written before epic mode began and kept waiting since is tied to the member it serves with "tie", and then lands as written.

The harness's own instructions for writing a document gain the same rule and the `tie` action in the same words.

This repository's own architect persona, the persona file its configuration names for the architect, gains the same sentence in the same place, in the same run. That file is not one of the role definitions no run may write: a work item may grant it. So the item for this piece (yoyodyne-vlzr) carries a grant for that one file, naming this design, and the run changes both copies. No person is asked to copy the sentence by hand. Changing only the shipped template would leave this repository's architect without the rule, because a running role reads the repository's copy, not the template.

### A document already confirmed and kept waiting

Documents confirmed before epic mode began, or before this was built, that are not inside, are still kept waiting until epic mode ends. Each one is now:

- **Shown.** Status carries a line, Documents kept waiting for the epics, listing up to ten, each with its title, the role that wrote it, the day it was confirmed, and who has to act next; past ten it gives the count. Who has to act next is the role that wrote it, such as the architect, until that role's first pass after the wake below ends, and after that it reads waiting on you. Once the operator has answered keep it, the line reads kept until epic mode ends, by your answer, and names nobody to act. The Design Documents page shows the same list as its own group above needs update, every state a word. To do so the page reads the harness's record of waiting documents and its record of the operator's answers (below) beside the headers and main's history; it still changes nothing and spends nothing.
- **Its writer woken once.** The first time the harness finds a document kept waiting, it wakes the role that wrote it, naming the document by identifier and title and listing the members as the refusal does. The wake is recorded on the document's waiting record, so a restart never repeats it. The role then ties it, withdraws it, or leaves it.
- **Put to the operator once.** If the writer's first pass after the wake ends with the document still waiting, the operator is asked one question, put the way the epic mode design puts its question about an item that did not join: the title, who wrote it and when, that it serves none of the open epics, and whether to let it land now or keep it until epic mode ends. Epic mode is a hold he placed, so lifting it for one document is his; nothing else about the document is put to him.
- **Where the question appears.** The question waits on him and holds a document back, so it is never left in the durable record alone. In Slack it is posted to the channel as a message of its own, in a thread of its own for that document, because it names no work item, and it is sent to the operators directly once, as the other questions epic mode puts to him are. The same holds for every report the harness marks to be sent to the operators directly: being so marked means it is posted in the channel whether or not it names a work item, and the direct message goes with that post. A report that names no work item is never kept to the record for that reason alone. When he answers, the answer is said in the same thread. Rejected: leaving the question to status alone, which he reads only when he chooses to look; and putting it in the Lead Product Manager's thread, which would have her pass on a decision that is his.

Because writes outside the epics are now refused, this list only ever holds documents written before, and it empties as they land or are withdrawn.

### Carrying out the operator's answer

He answers the way he answers the epic mode design's question about an item that did not join, through the same command and the same dashboard decision. This design has not been checked against that path; the build piece reads it in the epic mode design and its code first and reuses it, adding no second way to answer.

- **Recorded once, in a record of its own.** Each answer is kept in a record of the operator's answers about kept documents, in the harness's state folder beside its other records. That record is only ever added to, one line per answer, naming the document's write identifier, the answer, who gave it and when; for let it land, a later line says when its publishing run was started. It is never kept on the document's waiting record, which drops the document as soon as it may start, and never in the record of named epics, which parts of the product still on an older build read strictly and would refuse whole. Neither of those records changes when an answer is given. A restart reads this record, so it neither asks again nor acts twice, and a second answer to the same question is refused, naming the first.
- **Let it land.** The document counts as inside for the test above, for this document alone, because that test reads the record of answers; epic mode stays on for everything else. Its publishing run starts as after `tie`: the confirmed text exactly as written, no new revision, no new confirmation, no second word check, and nothing counted against the three returned runs. The start is recorded in the record of answers before the run is handed the document, so a restart between the two finds it already started. The writer's conversation is told, and the document leaves the list when its run starts.
- **Keep it.** Recorded, and he is asked no more about it. The document stays listed as above until epic mode ends, when it is sent as every waiting document then is. Its writer may still tie it or withdraw it.
- **No answer.** The document keeps waiting, and he is asked no more about it.

### Tying a waiting document to what it serves

The document block gains a `tie` entry beside `list` and `withdraw`, for example `{"tie":[{"write":"document-12.1","answers":["item-id"],"reason":"why"}]}`.

- It takes only the writer's own documents that are confirmed and kept waiting because they are not inside.
- Each item it names must be an open epic or an open member of one; any other is refused by name, and nothing in that entry is carried out.
- It adds the items to the document's `answers`, at most 10 together, writes the document into each item's notes as `answers` does today, and tests the document again. Once inside, its publishing run starts with the confirmed text exactly as written: no new revision, no new confirmation, no second word check, and nothing counted against the three returned runs.
- It is recorded on the waiting record and in the conversation, and the operator is told afterwards as for any write.

### The quick check after a landing

It is made only for documents inside. Which change landed does not matter: work already in flight when epic mode began that changes code a member touches is checked against the documents covering that code. A document outside is not checked; if the landing changed code it covers, it is behind and shows as needs review. When epic mode ends, the checks it skipped are not made up all at once, as after a restart (section 4).

### Asked like any other start

The harness asks the same epic mode decision for each quick check that it asks for everything else it starts, so the tests that hold every wired way of starting work to the named epics hold here too. That decision judges work items today; the epic mode piece (yoyodyne-ihd7.7) teaches it one rule for a document check: the check may start when the document is inside. A person's own command (section 8) is not something the harness starts, and epic mode never refuses it.

### Until the epic mode piece lands

The quick check piece (yoyodyne-ihd7.4) refuses every quick check while epic mode is on, and documents behind the code show as needs review. That is the safe direction: a skipped check never shows a document as current.

### Build pieces for this section

1. **Refusing a write outside the epics, and tying a waiting document (yoyodyne-72un).** The test for inside, the refusal and its list, the line that opens a writing role's turn, the `tie` action, and the rule in the harness's own instructions for writing a document. About 450 lines. It builds the test for inside; the epic mode piece (yoyodyne-ihd7.7) uses that test rather than building its own.
2. **Showing a waiting document, one wake, one question (yoyodyne-xi5w).** The status line, the page's group, the recorded wake, and the operator's question. About 400 lines. Needs piece 1, because who has to act next depends on `tie` existing.
3. **The sentence in the shipped architect persona and in this repository's own (yoyodyne-vlzr).** Under 50 lines, below the 150 line floor of the work item size rule; the development manager may combine it with piece 1, which writes the same rule into the harness's instructions. The item carries a grant for this repository's architect persona file, naming this design.
4. **Carrying out the operator's answer (yoyodyne-p2cp).** The record of answers in the state folder, the test for inside reading it, starting the publishing run for let it land through the same start `tie` uses and recording that start, the status wording for keep it, and refusing a second answer. About 250 lines. Needs piece 2, which asks the question. It was named after piece 2 was already in the merge queue, so it stands as its own item rather than widening that one.

### What a reviewer can check here

- With epic mode on, a write answering no epic or member and covering no member's code is refused in the same message, nothing is recorded, and the refusal lists epics and at most 20 members, the writer's own first.
- A write naming a member in `answers`, or naming an epic, is accepted; so is one whose `covers` reaches a member's code, and its result names that member.
- A person's command is never refused.
- A document kept waiting appears on status and on the Design Documents page with who has to act next, its writer is woken exactly once across a restart, and the operator is asked once only after that role's next pass leaves it waiting.
- An answer to let a kept document land starts its publishing run exactly once, across a restart, with no new revision and no new confirmation, and leaves epic mode on for everything else; an answer to keep it is recorded, asks nothing more, and status says it is kept by his answer; a second answer is refused.
- Each answer is found in the record of answers in the state folder; a test shows the record of named epics is exactly the same, every byte, before and after each answer, and that nothing about the answer is written on the waiting record.
- `tie` on a kept document naming a member starts its publishing run with no new revision and no new confirmation; naming an item outside the epics is refused.
- The shipped persona and this repository's own architect persona both carry the sentence above word for word.

### Rejected

- **Refusing every quick check in epic mode for good,** because the documents covering a member's code are the ones the epic is changing and most need checking.
- **Deciding by which change landed rather than by the document,** because writing already decides by the document, and one test keeps this section and the epic mode piece saying the same thing.
- **Treating a quick check as something other than a start,** because the epic mode design has one meaning of what may start and this would add a second.
- **Keeping documents outside the epics waiting silently,** which is the failure the operator's additions fix.
- **Making `answers` required,** because a correction found through covered code would have to name an item that does not describe it.
- **Applying the refusal only to the architect's kinds,** because any role's document can wait unseen the same way.
- **Tying through a tracker action,** because the tracker does not know the record of waiting documents.
- **Letting the harness guess the member from the text,** because a wrong guess would publish a document silently.
- **Leaving this repository's own persona to a person,** because a work item may grant that file, and sending a routine edit to the operator breaks the near autonomy standing goal.
- **Asking the operator and leaving his answer to a person to carry out,** because a question whose answer changes nothing spends his attention for nothing.
- **Widening the second piece to carry out the answer,** because it was already in the merge queue, and work in flight is not regrown.
- **Keeping the answer on the document's waiting record,** because that record drops the document as soon as it may start, so a let it land answer would be lost at the moment it took effect and a restart could act on it twice.
- **Keeping the answer in the record of named epics,** because parts of the product still on an older build read that record strictly and refuse it whole, so one answer would let nothing start while epic mode is on.

## 8. Commands, for a project run by hand

A person running a project by hand, with no scheduler, uses three commands. Each does the one thing it names and nothing else:

- `yoyo document due` lists the documents due with their state, what the last check found, and the budget left. It spends nothing.
- `yoyo document check` followed by a document's id makes the quick check of section 4 on that one document against the target branch now, records the result, and spends against the budget.
- `yoyo document update` followed by a document's id makes the scheduled run of section 5 on that one document and sends what it writes down the ordinary route.

If the harness already has a command group for documents, these join it under its existing name.

## 9. The Design Documents page

The dashboard's main page carries one link, Design Documents, with the number of documents due beside it. The page lists every document that covers code:

- grouped as needs update, then needs review, then current, with current hidden until asked for;
- each with its title, its state as a word as well as a colour, how late it is (days since the first commit it is behind), what the last check found, the number of commits to its covered paths since it was last checked, a link to the forge's comparison of those commits, and an Open link.

The Open link opens the document in a copy of main the harness keeps for reading in its state folder, refreshed when main moves, never the project's own checkout, in the editor kind the configuration names, VS Code by default. The page reads only headers, the record of document checks and main's history; it changes nothing and spends nothing.

## Who owns it, restarts, and records already in place

- The map and the list are worked out afresh each time from records that already persist, so a restart loses nothing.
- The record of document checks is only ever added to, one line per check.
- A quick check stopped by a restart leaves its document behind, shown as needs review.
- A scheduled run stopped partway leaves each document it had not landed on the list, and its spend recorded.
- Documents already in the repository have no header fields on the first day. The map lists each as covering no code, and the scheduled run adds `covers` and `checked_at` to designs as it works them, oldest first. Part descriptions start with both.
- The list belongs to the architect: it appears in the architect's pass as hers to move, never in the operator's.

## What is enforced in code, and what is left to roles

Enforced in code: the header fields and their check; the part description's six sections and 16 KiB limit; the budget, stopping quick checks and the scheduled run when spent; that a document landing runs only document checks and never delays a code entry; that a run is handed only the documents covering its code; and the epic-mode rule. Left to roles: what a document says, the scope of each part, whether a correction touches a rule that must hold (the reviewer's judgment), and whether designs are consolidated (the architect's).

No new invariant is proposed. The rule that documents never delay code is a property of one route, owned by this design and the route for landing documents.

## Alternatives rejected

- **Moving `checked_at` in the file after every still true check.** It doubles landings and breaks the rule that documents do not take code's turns.
- **Checking documents before a change lands.** It puts a provider call ahead of every landing, which breaks the rule that nothing waits for a document.
- **Holding a run until its covering documents are current.** Same reason.
- **One design per part instead of part descriptions.** A design records decisions and rejected options; a developer correcting it would be changing decisions, which assumption (a) forbids.
- **The strongest model for quick checks.** It answers a three-way question; spend follows the work.
- **Asking the operator when the budget is spent.** It is a setting he has already chosen; the list says what waits.

## Build pieces, in order, with expected sizes

Sizes are changed lines of code and tests together.

1. **Headers, the coverage map and the Design Documents page (yoyodyne-ihd7.2).** About 950 lines: the header fields and check and the map are about 450, the page about 500. **Split it** into two: headers and map first, then the page, which needs the map.
2. **Part descriptions (yoyodyne-ihd7.3).** The kind, its sections and limit, the developer's correction and the reviewer's view, and what runs are handed. About 500 lines. Needs piece 1.
3. **The quick check and the list of documents due (yoyodyne-ihd7.4).** Including the cost kind, status, and seeding the list from the design review's findings. About 500 lines. Needs piece 1.
4. **The scheduled run and the weekly budget (yoyodyne-ihd7.5).** Including the weekly header landing and the merge queue reading and test of section 5. About 550 lines. Needs piece 3.
5. **Designs before a developer starts (yoyodyne-ihd7.6).** About 250 lines; it changes the wake's order and message and adds one test. It stands apart from the other pieces, so it is not combined with one.
6. **The epic-mode rule and the commands (yoyodyne-ihd7.7).** About 400 lines. Needs pieces 1 and 3, and piece 4 for the update command.

## What a reviewer can check

- A document with a `covers` path that does not exist is refused by the document checks.
- The map names the documents covering a file and the files no part description covers, with no provider call.
- A change landing in covered code produces one quick check per covering document, recorded with its answer and cost, and a still true answer moves nothing in the repository.
- A part description missing a section, or over 16 KiB, is refused.
- A reviewer of a change touching covered code is shown the covering part descriptions.
- With the budget spent, no quick check or scheduled run spends, and status says documents due wait and until when.
- An item with no design hold starts exactly as before this design.
- A document landing with code entries waiting does not start ahead of them.
- In epic mode, a document covering code no member touches is listed and not drafted.
- The Design Documents page shows every state as a word, and its Open link names the reading copy of main, never the project's checkout.