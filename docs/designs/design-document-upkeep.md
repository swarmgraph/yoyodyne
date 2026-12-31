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
checked_at: 0b017fd9fead2d66f78ce2e0c5b0445949274e8e
built: partly built
parent: documents
status: active
revision: 35
changed:
    action: amended
    by: architect
    at: 2026-12-31T14:58:58.880745Z
    reason: Carries the approved change from the work that keeps a document's built mark right (yoyodyne-k48nt), checked against main at 0b017fd9f. Section 4 adds a mark in question as a reason for needs review, what a reading found false as a reason for needs update, and what the check after a landing is told of the mark. Section 5 adds the reading of the code for how much is built, its limit of 20 a pass, its place before a writing turn, and the header landing writing a changed mark. Section 9 says a document that covers no code can be due for its mark. It also says that yoyo document update is built.
approved:
    policy: approvals.designs
    revision: 35
    by: harness
    at: 2026-12-31T14:58:58.880745Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 398, for document-398.1 under the automatic approval policy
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

When a change lands on the target branch, the harness asks the lightest configured model, for each document covering a path the change touched: is this document still true, untrue, or can it not tell? It is handed the document whole and that landing's change to the covered paths only, has no tools, and answers with one of the three words and at most three sentences saying why. It is also told how much of the document is built, where that is known, and that a change taking out something the document says exists makes the document untrue. A change that has not yet built what the document only plans does not.

- A document over 64 KiB is checked section by section (yoyodyne-ejvv): cut at its headings, outside code blocks and the frontmatter, into as few parts of whole sections as fit, each at most 64 KiB, and at most four. Each part is one call, handed that part, the same change, and a line saying which part of how many it holds. One untrue part makes the document untrue, naming the part, and later parts are not asked; otherwise any part that cannot tell or was not asked makes it cannot tell, and only every part still true makes it still true. Each part counts as one check against the limits on checks and the budget, and a document is not begun unless what remains covers all its parts.
- A change to the covered paths over 64 KiB is checked in parts (yoyodyne-crni9): split at file boundaries into parts of at most 64 KiB, at most four. Each part is one call, handed with the document, or with the document's part where the document is checked section by section, and told which part of the change it holds. The answers combine as a large document's parts do. No document makes more than 8 calls, counting document parts times change parts. One file whose own change is over 64 KiB is shown whole as it stands at the commit checked, where that is at most 64 KiB; otherwise it is named as changed but too large to show, and that call's answer is recorded as at most cannot tell. The whole rule is in [the ruling on document checks that keep up, section 4](document-checks-that-keep-up.md#4-a-change-too-large-to-send-in-one-call).
- A document with one section over 64 KiB, a document that would need more than four parts, or a document that would need more than 8 calls, is not sent. It is recorded as cannot tell, with that reason, marked as too large to send, and nothing is spent. Such a check never moves the document's starting point forward (next point), so the next check that sends something is handed the large change too, not only what landed after it. How a document recorded this way is checked later is ruled in [checking documents too large to check](checking-documents-too-large-to-check.md), a design below this one.
- Every check against the code records where the change it was handed starts: the commit, or that it was handed the covered files whole. That commit is the document's starting point, and the next check is handed the change from there. A person's check (section 8) and the scheduled run (section 5) are handed the change to the covered paths from the starting point, or the covered files whole where the document was never checked. Where a check found the document untrue, the change starts one commit before the commit it was found untrue at, so the change that made it untrue is included. A person's check holds this to 32 KiB and the scheduled run to 64 KiB. Past 64 KiB the scheduled run leaves the document for the architect, as section 5 says. Past 32 KiB a person's check sends nothing and records nothing, and says that a round of checks, made when the target branch moves and at least once an hour, checks the document in parts, and roughly when, in the person's local time.
- A change that only touches documents, or that is itself the document's own revision, is not checked against that document.
- A **still true** answer is recorded against that commit, and nothing more is spent on the document. It clears the document only where its check saw everything since the starting point: its change started at that point or at an earlier commit on the target branch, or it was handed the covered files whole. Any other still true answer leaves the document at needs review, naming the starting point whose change is not checked yet.
- An **untrue** answer puts the document on the list as needs update, with the check's reason. It also puts in question how much of the document is built (below).
- A **cannot tell** answer puts it on the list as needs review, with the reason.

**Why section by section.** Without it, a large design found true could never leave the list. Recording a role's own finding that a document is still true as a check was rejected: it would add a second way to clear a document beside the one record of checks, and would not say what was compared. Four parts caps a large document at four calls; one needing more is the architect's to split.

**Why a starting point.** Before it, a check that sent nothing still moved the document past the change it never saw, and a later still true answer cleared the document against only the newer change. Recording where each check's change starts, and refusing to clear a document on a check that started later, means a large change is never skipped without anyone looking at it. Lines written before checks recorded where they started are read as they are, never rewritten; [checking documents too large to check](checking-documents-too-large-to-check.md) says how their starting point is worked out.

The check runs after the landing, never before it, and nothing waits on it. Its cost is recorded under the kind document upkeep, per document and per landing, and counts against the weekly budget (section 5). When the budget is spent, no quick check is made: covered documents are left behind, and the list says the budget is spent.

**After a restart.** The check writes down each landing it finishes with in the record of document checks, so a supervisor restarting onto a new build carries on from that landing and checks the landings since, at most five at one look (`internal/doccheck/watch.go`). Only landings older than those five, or from before anything was written down, stay behind and show as needs review. On December 25, before this, 9 of 28 landings that changed covered code went unchecked across restarts (yoyodyne-pdpre).

**The list of documents due.** There is one list, never stored apart. It is worked out from the map, the record of document checks and, for how much of a document is built, the work items recorded as building it with what landed for each. Each document on it is in one of three states, each a word:

- **needs update**: the last check found it untrue; or it was found to contradict another document; or a reading of how much of it is built (section 5) found that it says something false about that, and neither a revision nor a writing turn told of it has answered yet; or it is a part description the map says is missing for a named part.
- **needs review**: the last check could not tell, or it is behind the code with no check since, or its last still true answer did not see everything since its starting point, or its header does not say how much of it is built, or how much is built is in question or was left for its owner to say.
- **current**: neither.

**When how much is built is in question.** Pages and lists do not show the header's `built` value alone. They show a mark, worked out from the last answer and what has landed since, and [what is built and what is only wanted](what-is-built-and-what-is-wanted.md), a design below this one, rules how. In short, the mark is in question where all the work recorded as building the document is finished and some of it landed since the last answer; where a check found the document untrue; where a revision changed what an agreed passage says without setting the value, on a document partly built or built; and where a document marked proposed or partly built was never read for it. It is a reason of its own, shown apart from any result of a check against the code, so a document that covers no code can be due for it too.

Status shows how many documents are in each of the first two states and the oldest of them.

**The first list.** The findings records of the review of every design against the code (yoyodyne-ifd.437.84), under the diagnoses folder, seed it when piece 3 lands: a design a finding marks as built differently or not built as needs update, with that finding as its reason, and a design with no findings record as needs review. Those revisions are then worked from the list under the budget like any other. Consolidating overlapping designs stays the architect's judgment, listed as needs update with the consolidation as its reason, and the Lead Product Manager decides whether that item then closes as replaced.

## 5. The scheduled run within a weekly budget

**The run.** Once a day, the harness takes documents due, needs update first, then needs review, the longest waiting first in each, and works them in a conversation of the architect's own kept for document upkeep, apart from the conversation where she does her other work. Each document is one turn of that conversation, started afresh, on the model configured for document upkeep, defaulting to the standard model and never the strongest.

- **No tools.** The provider adapters refuse every tool to a role that only reads, and this design does not change that. The turn reads the repository the way the architect's conversation already does: it names paths, and the harness reads them at the current commit of main and hands them back. It is handed what the last check found, the change to its covered paths since it was last checked, and the document: whole where it is at most 64 KiB, and otherwise one part of it, as the next point says.
- **A document over 64 KiB is revised one section at a time (yoyodyne-iv8p).** The turn is handed the part the check found untrue, cut at its headings exactly as the check cut it (section 4), and the headings in that part it may name: those whose whole section, subsections included, lies inside the part, and which the document has only once. It writes a revision naming one of those headings, which replaces that section and leaves the rest of the document as it is. For a document found to contradict another, the part handed is the one holding the passage quoted from this document. A document has one waiting revision at a time, so a turn revises one section; once that revision lands the document is checked again, and another untrue part is found and revised then. A large document found untrue by a check that did not say which part is checked again section by section first, so that it does.
- **A large document that cannot be revised this way gets no turn.** That is one with a section alone over 64 KiB, one where the part found untrue has no heading whose whole section lies inside it, and one whose part as recorded is no longer a part of the document. It is recorded as untrue with that reason, nothing is spent, it stays at needs update for the architect, and it is not tried again until the code it covers changes. The run's log names each one.
- **The ordinary route.** It writes through the same document block the architect's conversation uses, so a revision gets the word and link checks, confirmation under the designs approval setting, and a reviewed landing, recorded under the architect with the upkeep conversation named. Or it records that the document is still true after all, on a line beginning `Still true:` with why, which clears it from the list.
- **A document found to contradict another (yoyodyne-6q9mw, yoyodyne-ms8ga).** The turn is handed both passages as what was found wrong, and is told it may answer in one of three ways. A revision ends the contradiction once it lands. A line beginning `They agree:`, with why, says the two passages do not really disagree, and settles the contradiction at once. A line beginning `The other is wrong:`, with what is wrong in it, moves the contradiction to the other document, which is marked needs update with that reason, and the first leaves the list. On such a turn a line beginning `Still true:` settles nothing: it says only that this document is right, which holds both where the two agree and where the other is wrong, so the contradiction stays on the document for the architect, with that reason recorded. Two contradictions are never moved, and stay on the document for the architect with the reason recorded: one a turn on the other document already moved here, so the two are never sent back and forth; and one whose other document is a product document (the brief, the goals, the non-goals or the operating rules), because a contradiction is never marked on a product document. Each answer is added to the record of document checks with its reason. The reply is read in `internal/cli/docupkeep.go` and the answer recorded in `internal/doccheck/upkeep.go`.
- **Its own limits.** The upkeep conversation has its own count of waiting documents, with the same limit as any conversation, and its own count of returned runs, so it never takes the places of the architect's ordinary conversation and never stops her ordinary writing. When its waiting places are full, the run stops starting writing turns but goes on checking the documents that need review and records their answers; a document then found untrue stays due as needs update for the next run. The run makes at most 40 checks, at most 20 writing turns and at most 20 readings of how much is built, each counted apart. Those rules are set in [the ruling on document checks that keep up](document-checks-that-keep-up.md#6-the-daily-pass-keeps-checking-when-its-writing-places-are-full), which this point follows; the third limit is set in [what is built and what is only wanted](what-is-built-and-what-is-wanted.md). A document it wrote that epic mode keeps waiting is shown and handled as section 7 says for any writer.
- **One document per turn.** A second document written in the same turn is refused and stays due.
- **Not asked again.** A document whose latest recorded answer is untrue, and whose covered paths have not changed since, gets no further quick check. It goes to a writing turn, once the code has been read for how much of it is built, as the next part says.

A turn stopped by a restart leaves its document due.

The run is the architect's: what it writes is recorded under the architect, and a document it cannot settle from the code is left on the list as needs update with what it found, for the architect's next pass. It never takes a developer seat.

**Reading how much is built.** Where a document's mark is in question (section 4), the run reads the code for it. The rules are in [what is built and what is only wanted](what-is-built-and-what-is-wanted.md), and the code is in `internal/doccheck/reading.go`. What they change in this run is:

- **What a reading is.** At most four calls on the model the writing turns use. It is handed the document and the work recorded as building it, may ask for files, and writes nothing to the document. Its answer is a line of its own in the record of document checks. It is not a check against the code, so it moves no starting point and clears nothing else.
- **Its place in the order.** Readings for a mark in question come first, the longest in question first. Those for documents that were only never read come after every document due for another reason.
- **Before the writing turn.** A document a check found untrue has its mark read before its writing turn, which is handed the answer. Where the run has no reading left for it, or the reading failed, the writing turn waits for a later run. A turn taken because the document contradicts another does not wait for a reading.
- **What it finds false.** A reading that finds the document says something false about what is built leaves it at needs update. Only a revision answers that, or a writing turn told of it that finds the document still true. No check does.
- **When it cannot answer.** The mark stays as it was and the document is left for its owner, with the reason, until something new puts the mark in question. A document over 64 KiB is not read, and is left the same way until it is revised.
- **While the operator has paused the harness,** or whether they have cannot be read, no reading is started.
- **After a restart.** A reading cut off by one records nothing, so its document stays due.

**The command that writes one document.** `yoyo document update` (section 8) is one turn of the same upkeep conversation on the one document named, through the same route and the same budget, and revises a large document one section at a time the same way. It makes no reading of how much is built, and is handed the last one recorded where that still counts. It was built with the revision writing, in the second half of piece 4 (yoyodyne-ihd7.5.1), not in the epic mode piece (yoyodyne-ihd7.7).

**The budget.** The setting `documents.upkeep_weekly_budget` names the most the harness spends on document upkeep in one week, in dollars. Left unset, it is a tenth of the previous week's known provider spend, as the weekly figures record it; in a project's first week it is unlimited until one week has been recorded. The week is the one the weekly figures already use. Quick checks, scheduled runs and their readings all count, by provider reported cost, and so does the command that writes one document. The run checks the budget before each writing turn and stops starting them when what is left would not cover the larger of that document's last upkeep cost or one dollar. A reading starts only where what is left covers the larger of that document's last reading or one dollar. A check made by the run needs only that what is left covers what that document's last check cost, as the ruling on document checks that keep up says. Status shows the budget, what has been spent, and when spent, that documents due wait until the next week begins, with its start in local time.

### The weekly header landing

Once a week, the first scheduled run of the week makes one landing that brings document headers up to date: it moves `checked_at` in every document whose record says still true at a later commit, writes the `built` value where the record holds one the header does not, and rewrites a "Part of" line that no longer matches the chain of parents. At most one such landing merges each week.

- **Which `built` value it writes.** Into a header that has none, the value an upkeep turn or a reading found. In place of another value, only the answer of a reading, and only where the owner has not set the value since. Each change names, for that file, the value it replaces and the new one. It carries an answer already recorded, so it never counts as the owner saying how much is built.
- **The harness's own write, not a role's.** In each file it makes only those three edits, and each only where the landing names it for that file. It starts from no conversation and needs no confirmation. It is not a revision of any document: it does not raise `revision`, and it adds no entry to any document's revision log or approvals, so what the documents rule says each revision write raises is untouched by it. It is recorded in the harness's record of document checks with each file and the commit it moved to.
- **Still reviewed.** It goes through the route for landing documents and runs the document checks. Before any check runs, the harness refuses a change that does anything to a file beyond those edits, and its reviewer is told that only those three edits may change and refuses the landing if anything else did.
- **Handed back.** Every header stays as it was. The record of document checks still says what was checked when, so nothing is lost. Whether it is tried again this week depends on why it was handed back, as the next part says.

### A header landing that no longer merges is made again the same day

On December 29, 2026, that week's landing (run 7bf4cf71, pull request #6600, 165 files) passed its checks and its review. The merge queue handed it back at 20:51 PST only because two design revisions had landed first, and nothing would have tried again before January 4. The landing touches so many documents that one ordinary revision landing ahead of it is enough to stop it. The Lead Product Manager and the architect decided the rule below (yoyodyne-y7tue). It is built, and has been on main since December 30, 2026.

- **What does not count as the week's landing.** One handed back only because it no longer merges, since something else landed first.
- **Worked out afresh, as a run of its own.** It is made again from main as it then stands, never by patching the old change, and is checked and reviewed whole. The old run is retired first, through the steps below. A try waits while the checkout it reads does not yet hold the commit the last try failed to merge onto, because its edits would meet that commit again.
- **When.** It starts within ten minutes of being handed back, without waiting for the next daily run. At most three tries start in one day, the first included, and one is open at a time. After the third, the next starts the next day, until one merges or the week ends. Where a fresh try finds nothing left to move, that is recorded and none is made for the rest of the week.
- **What is not made again.** A landing stopped by a failed check, by its review, or by anything else waits for the next week's, which works the edits out afresh. That includes one that stops itself because a document changed between working out the edits and writing them: it is rare, and it is not the merge queue handing a change back.
- **A checked commit never moves past text nobody checked.** Where the document's text on main differs from the text the check read, that check moves neither `checked_at` nor `built`, even where the revision was written before the check and landed after it. The same holds for a reading and the `built` value it gave. Text here leaves out the three things this landing writes.
- **No new record.** Each try's run identifier follows from the week and the number of the try, and when the next one starts is worked out from those runs' own records, so a restart loses nothing.
- **What is shown.** Status says the landing was handed back, what changed first, and when it is made again. Where only the merge queue's own record says it was handed back, the harness writes that onto the run itself, so the run never goes on reading as passed and waiting.
- **No special place.** A try takes its ordinary turn in the merge queue as a document entry, and holds no files against other work.

### A stopped header landing's run is never run again

A landing made again is always a new run. At about 07:00 PST on December 25, 2026, the development manager re-ran the stopped header landing for the week of December 21 (run c010fbcf, pull request #5711). The part that recorded the decision was still on a build from before the change that refuses such a decision (yoyodyne-ud9aa, landed 06:49 PST). The re-run was counted against the run, and writing the decision onto a work item named after the run then failed, because the tracker holds no such item. This settles what such a stop is offered (yoyodyne-arenz).

- **Nothing is written to the tracker.** The run is recorded under its own run identifier in place of a work item, so a decision on it is kept on the run's own record alone, as `internal/chat/ownitemdecision.go` already does.
- **Its answers are wait, escalate and retire.** A `retire` ends the run at once, through the same steps as a document publication's `retire` (`runstate.DocumentDecisionRetire`, carried out in `internal/orchestrator/documentdecision.go`). Its open pull request is closed, its branch and checkout are removed, and its document landing place is given back. The record of document checks gets the line saying the landing was handed back, so every header stays as it was. A re-run, a repair and a re-scope stay refused (`ownItemRefusal` in `internal/runstate/stopdecision.go`). Retiring a run handed back only because it no longer merges ends that run, not the week's tries, and such a run needs no decision from anybody.
- **The next landing ends what was left.** When the next landing is worked out, in the same week or the next, the harness first retires, through the same steps, any earlier header landing that is still stopped. So a `wait` is never left with nobody to end it, and the development manager never has to come back to it.
- **A decision that is not recorded spends nothing.** What a decision spends on the run's record changes only in the write that records the decision. A decision refused before that write, or a write that fails, leaves every count on the record as it was.
- **The re-run spent on December 25 is not given back.** A re-run no longer answers that stop. Run c010fbcf is retired, either by the development manager or by the landing for the week of December 28, and that landing carries whatever header moves are still due.

Rejected: running the stopped run again, because its edits were worked out from a commit main has moved past. Also rejected: leaving `wait` as the only way to end such a stop. That keeps a pull request open and a stop on the development manager's list until a person or a pass remembers it. An earlier revision of this section also rejected a second landing within the week, on the ground that headers that wait a few days cost nothing. December 29 showed otherwise: any one design landing first cost a whole week, and could do so every week. Rejected with it: making again a landing that failed a check or its review, because the same edits would most likely fail the same way, and each try costs a review; and holding every document in the landing against other work until it merges, because that would make ordinary revisions wait for a header.

**Build piece (yoyodyne-arenz), about 350 to 500 changed lines.** It covers four things. `retire` is offered for a header landing in `runstate.DecisionsAccepted` and carried out through the publication's retire steps. The next week's landing retires an earlier week's stopped header landing before it starts. A decision is recorded and its spend counted in one write on the run's record. Tests show a refused re-run that writes nothing to the tracker and spends nothing, a failed recording that leaves every count as it was, a `retire` that closes the pull request and gives back the landing place, and the next week's landing retiring the earlier stopped one.

### What was rejected, and the order against code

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

What happens to documents while epic mode is on is stated in [documents in epic mode](documents-in-epic-mode.md), a design below this one. It holds what this section used to say, corrected by the operator's ruling of December 25, 2026: every document is checked after a landing and on the daily pass, inside or outside the open epics, and only writing a document is held to documents inside them. Where anything else in this design reads differently on epic mode, that design is the one that holds.

It covers which documents are inside an open epic; checking every document, the daily pass running in epic mode, and separate entries for a check and a writing turn in the decision on what may start; documents that name no code, asked once which code they describe; refusing a write outside the epics, and letting one in with `yoyo epic allow`; the sentence in the architect's instructions; documents already confirmed and kept waiting, the operator's answer about them, and `tie`. Its build pieces are the five this section named (yoyodyne-72un, yoyodyne-xi5w, yoyodyne-vlzr, yoyodyne-p2cp, yoyodyne-qt3ml) and two the ruling added.

Rejected: keeping the corrected text here, because it took this design past the size its level allows, and section 5 needs that room.

## 8. Commands, for a project run by hand

A person running a project by hand, with no scheduler, uses three commands. Each does the one thing it names and nothing else:

- `yoyo document due` lists the documents due with their state, what the last check found, and the budget left. It spends nothing.
- `yoyo document check` followed by a document's id makes the quick check of section 4 on that one document against the target branch now, records the result, and spends against the budget.
- `yoyo document update` followed by a document's id makes the scheduled run of section 5 on that one document and sends what it writes down the ordinary route.

If the harness already has a command group for documents, these join it under its existing name.

## 9. The Design Documents page

The dashboard's main page carries one link, Design Documents, with the number of documents due beside it, and how many of those contradict another document where any do. The page shows the whole document tree. How the tree is drawn, its labels, its filters, its counts and where a document's name leads are decision 17 of [documents pass, what is shown](documents-pass-what-is-shown.md#17-the-tree-page), and what a document's own page shows is section 7 of [the owner document page design](document-tree-as-the-specification.md#7-the-document-page). This section keeps what upkeep itself needs from the page:

- **A document's state is the one on the list of documents due.** The coloured words on a line are the document's labels. A document on the list of section 4 says needs update, needs review or current in a sentence under them; a planned document says only that it needs an update or a review, and says nothing where it needs neither. Every document that covers code is on that list. A document that covers no code is on it only where something put it there: a check, the review of every design, a contradiction with another document, a header that does not say whether the document is built, or how much of it is built being in question, left for its owner, or found by a reading to be told falsely. Such a document says why it is there. A contradiction has a label of its own and quotes both passages, and a document with no code to check says that it covers none. So does a document that is not on the list, unless its header could not be read, which it then says.
- **What is shown for a document on the list.** What the last check found; why how much of it is built is in question, in a sentence apart from any check's result; each contradiction, with both passages; how late it is (days since the first commit it is behind) and how many commits to its covered paths have landed since it was last checked, where there are any; a link comparing those commits, where the remote is on GitHub; and an Open link. In place of the last check's finding, how late it is and the count of commits, a planned document shows what was found wrong with the plan, or that the plan has not been reviewed, and whether the code it plans to change has moved since it was written.
- **What epic mode adds.** A document due that no open epic covers is labelled held until epic mode ends, with how it is released. One that waits only for a reading of how much of it is built is not, because epic mode does not hold readings back. Documents already written and kept waiting for the epics are listed above the tree, each with who has to act next.

The Open link opens the document in a copy of main the harness keeps for reading in its state folder, refreshed when main moves, never the project's own checkout, in the editor kind the configuration names, VS Code by default. Where that copy cannot be refreshed, the page leaves out the Open links and says why.

The page is worked out from what the harness already holds: the documents' headers and text, the record of document checks, main's history, the work items recorded as building each document and what landed for them, the revisions the roles' conversations keep waiting, the documents kept waiting for the epics, and, while epic mode is on, the open epics and their members. Where the work items could not be read, the page says so and shows how much of each document is built as it was last said. It makes no provider call, and it changes no document and no work. `internal/readmodel/designdocuments.go` takes the reading, `internal/doccoverage/due.go` decides each state, `internal/doccoverage/mark.go` works out how much of each document is built, `internal/doccoverage/labels.go` gives the labels, and `internal/dashboard/assets/documents.js` draws the page.

The tree replaced an earlier list of only the documents that cover code (yoyodyne-e749), because a list by state does not show where a document sits or which have no place yet.

## Who owns it, restarts, and records already in place

- The map and the list are worked out afresh each time from records that already persist, so a restart loses nothing.
- The record of document checks is only ever added to, one line per check and one per reading.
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

The readings of how much is built, and the mark they settle, are pieces of [what is built and what is only wanted](what-is-built-and-what-is-wanted.md), not of this design.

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
- The weekly header landing replaces a `built` value only with the answer of a reading of the text that is still on main, and is refused where it changes one in any other way.
- The Design Documents page shows every state as a word, and its Open link names the reading copy of main, never the project's checkout.