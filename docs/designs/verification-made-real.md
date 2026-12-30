---
id: verification-made-real
kind: design
title: 'Verification and differences made real: evidence named against an agreed passage, its four states, the five kinds of difference, and the verification panel on real records'
supports:
    - v1-goals
built: partly built
parent: document-tree-as-the-specification
passages:
    - id: p1.1
      at: the-ruling/1
      words: Evidence is named in the document's header by
      changed: 1
    - id: p1.2
      at: the-ruling/2
      words: The three kinds, and what each names.check, for
      changed: 1
    - id: p1.3
      at: the-ruling/3
      words: Where each result comes from, and nothing is
      changed: 3
    - id: p1.4
      at: the-ruling/4
      words: A result older than the wording does not
      changed: 1
    - id: p1.5
      at: the-ruling/5
      words: The four states, worked out on every read.
      changed: 1
    - id: p1.6
      at: the-ruling/6
      words: The already-true outcome names its evidence. From this
      changed: 1
    - id: p1.7
      at: the-ruling/7
      words: The five kinds of difference, each from records
      changed: 1
    - id: p1.8
      at: the-ruling/8
      words: Repeats are grouped and nothing is stored to
      changed: 1
    - id: p1.9
      at: the-ruling/9
      words: What reaches the owner. A broken passage reaches
      changed: 1
    - id: p1.10
      at: the-ruling/10
      words: The ruling on new waiting records. The report
      changed: 1
    - id: p1.11
      at: the-ruling/11
      words: What the harness checks when a role writes,
      changed: 1
    - id: p1.12
      at: the-ruling/12
      words: Records written before this lands. Passages without entries
      changed: 1
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-30T02:48:20.576515Z
    reason: 'Carries the developer''s approved proposal from the change that lets roles name evidence (yoyodyne-zgev7), and answers the reviewer''s report that this design would still say no role can name evidence once it lands. Piece 9b is built, and only 9c remains. Ruling 3 is corrected in one point: the reviewer''s approval is read from the run that carries it and is not copied into the document check record, which is what the ruling''s own heading asks. It also says that only a change that landed counts, and that a result given to an entry since changed to name something else does not. Read on the change''s commit 76aa53d25; held until its item closes.'
    outcomes:
        - passage: p1.3
          outcome: existing-work
          names: yoyodyne-zgev7
    impact:
        passages:
            - passage: p1.3
              answers:
                - item: yoyodyne-zgev7
                  why: Its change already reads the approval from the run and already leaves out a result given to an entry since changed, so the ruling now says what it builds and nothing in it has to change.
                - item: yoyodyne-vxx2w
                  why: It reads each entry's state, which is worked out the same way wherever a result is kept, so nothing it depends on is weakened.
                - item: yoyodyne-k6p43
                  why: The epic asks for verification from real records with evidence for each result. The approval still counts and still names its run and commit, so nothing the epic asks for is weakened, and no limit or number changes.
                - item: yoyodyne-ynd7j
                  why: It only publishes this design. The correction changes the text it publishes and nothing about how it is published, so none of its work is weakened or changed.
        follows:
            - 'Nothing further has to be built: the change that builds piece 9b already does what the corrected ruling says.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-30T02:48:20.576515Z
    reason: confirmed by the harness in conversation chat-9d9484cd7aea0c4b6a0840a04d6c2330, turn 158, for document-158.1 under the automatic approval policy
---
Part of: overview > dashboard > document-tree-as-the-specification

## What this is for

This is the child design for piece 9 of [the owner document page design](document-tree-as-the-specification.md), verification and differences made real. Section 5 of that design says what counts as evidence for each kind of promise and names a passage's four states. Section 6 names the five kinds of difference between the documents and the product that are reported to the owner. Section 9 asks for both to come from real records, with the verification panel on real records. This design says where each piece of evidence is named, where its result comes from, how a passage's state is worked out, how each kind of difference is found and reported, and how the page reads it. It is part of the epic Owners work from the document tree as the product specification (yoyodyne-k6p43), and is the design the owner page child designs item (yoyodyne-fx0ry) owes for piece 9.

It serves the v1 goal that the approved document tree is the product's specification, in the words "see, passage by passage, where the product agrees, disagrees or has not been checked" and "a difference between the documents and the product is reported to the owner as missed work, a stale description, an unapproved side effect or a conflict between documents, with its evidence and what is still unknown". It also serves the goal of a traceable chain from the brief to verification. It is held to the standing goals of plain language and near autonomy: every state is said in words, nothing is shown as verified without evidence, and no step here is asked of the owner except a judgment he chooses to give.

It was written against main at 6441337e, read on December 27, 2026. The design for piece 8, [delivery made real](delivery-made-real.md), was read from its pull request, #6160, before it landed. What this design says of the page as it stands was corrected twice on December 29, 2026: from main at 0665cd541, after the change that built piece 9a landed, and from the change that built piece 9b, read at its commit 76aa53d25.

## What exists today

Pieces 9a (yoyodyne-4pjvh) and 9b (yoyodyne-zgev7) are built. Piece 9c is described under [Build pieces](#build-pieces-and-the-order-they-ship-in).

- The checks on main are recorded per run: for each run, the branch, the commit it ran on, and how each declared check ended, from this machine's `main_checks` and from the forge's `main_forge_checks` (`MainCheckRun` in `internal/runstate/maincheck.go`). A failed run already files a report naming the commit, the failing tests, the last commit that passed and the commits between (`internal/maincheck`).
- The document check records, for each document after each landing and on the scheduled pass, whether the document is still true against the code at a commit, and records the contradiction question beside it (`Check` in `internal/doccheck/record.go`).
- [Passage identity](passage-identity.md) gives each agreed passage an identity in its document's header, with `changed`, the revision that last changed its words.
- The role that owns a document names evidence in the `evidence` field of a document write, and the harness keeps it in the header (`internal/artifact/evidence.go`). What an entry names is checked against the project's declared checks and the files Git tracks on main before the write is recorded (`internal/chat/documentevidence.go`).
- The verification panel is drawn from real records (`internal/readmodel/passageverification.go`), at the address given under [How the page reads it](#how-the-page-reads-it). It works out the four states on every read, from the header, the record of the checks on main, and the records of judgments, approvals and observations (`internal/readmodel/passageevidence.go`). An agreed passage with no evidence named shows as not checked, and the panel says why.
- The owner's judgments, and what a role observed of a system outside the repository, are lines of their own kind in the document check record, at schema version 3 (`internal/doccheck/evidence.go`). The reviewer's approval is read from the run that carries it.
- [What became of each edit](edit-outcomes.md) records an outcome for each changed agreed passage. Its word `already-true` names one or more evidence entries of the passage by their short names, separated by commas. An outcome recorded before piece 9b keeps its evidence in words, and the panel shows those words as evidence that nothing checked.
- [Impact before work](impact-before-work.md) says how a passage stands where evidence is named for it. Where none is, it says it is not known whether the running product already does what a new wording says.
- The delivery panel links each passage to the work serving it, flags work based on an older revision, and gives the passage's state with a link to the verification panel.
- The Conflicts view shows two kinds of conflict from real records. The first is each recorded contradiction with this document on either side, with both passages, when it was found, what is still not known, and who moves it next (`internal/readmodel/documentconflicts.go`). The second is each open work item recorded against an older revision of a passage, or naming a passage the document no longer has, read from the same address as the delivery panel.
- Conflicts also counts the agreed passages that have evidence named, each with a button to its verification panel, and those that have none. For a contradiction, it says that no test, check or review is named only of a passage that has none, and links to how the passage is checked for one that has. Until piece 9c is built, it says that agreed passages the product breaks are not listed there yet.
- No area of the page is drawn from example data. The verification panel was the last, so piece 9a removed the example file, `internal/dashboard/assets/document-examples.js`.

## The ruling

1. **Evidence is named in the document's header by the role that owns the document.** A document write takes a new optional field, `evidence`, a list of entries to add or remove. Each entry has a short name the role chooses, unique within the document, the identity of the agreed passage it is evidence for, and one of three kinds. At publication the harness copies the list into the header under `evidence`, as it copies outcomes. A passage may have at most 10 entries, and a document at most 100. Naming evidence is the owning role's, because the promise is in its document. A developer or reviewer who writes a test for a passage says so in its account, and the owning role names it.
2. **The three kinds, and what each names.**
   - `check`, for measurable behaviour. It names one check the project declares in `main_checks` or `main_forge_checks`, written exactly as configured, and may name a test inside it in the role's own words. The harness knows nothing of the project's language, so a result is always the whole check's result. Where a test is named, the write is refused unless the name appears in a file Git tracks on main, and the panel says the test was passed as part of its check.
   - `judgment`, for whether something reads or behaves well. It names what is to be looked at, in words.
   - `outside`, for an assumption about a system outside the repository. It names the system and the role that can read it.
   A description is not named: the document check already records it for the whole document.
3. **Where each result comes from, and nothing is copied.**
   - A `check` takes its result from the latest run in the main check record whose commit is at or after the commit that published the passage's current wording, from either source. The panel shows the check, the commit, when it ran in local time with the zone named, whether it ran on this machine or on the forge, and that it was a check of the main branch.
   - A `judgment` takes its result from one of two records. One is the independent reviewer's approval of a change that landed, whose work item serves the passage under piece 8, naming the run and the commit reviewed. It is read from the run that carries it and copied nowhere. The other is the owner's own judgment, a new act on the page and in `yoyo document judge`, which records that the passage holds or does not, with his words, as his own act. It is recorded as a line of a new kind in the document check record, schema version 3, and a build from before it skips the line as it skips other versions.
   - An `outside` takes its result from a new tracker action, `observed`, open to the role the entry names. It names the document, the entry, whether the assumption held, and the read it rests on: a health observation, a forge reading, or a repository read the harness recorded in that role's conversation, by its identifier. The harness refuses an `observed` whose read it did not record, and keeps it as a line in the same record.
   - A judgment or an observation given to an entry that has since been changed to name something else does not count.
   - A description's state is the document check's latest answer for the document. It is shown and never counted toward a passage's state.
4. **A result older than the wording does not count.** A result recorded before the passage's current wording was published, read from `changed` in the header, counts as not checked, and the panel says which revision changed the passage since the result.
5. **The four states, worked out on every read.** Each entry is passed, failed, or not checked, and not checked always carries its reason in words: no result yet, a result older than the wording, a check that could not run, a check that was skipped, a source that could not be read, or a read that was refused. A passage is **verified** when it has at least one entry and every entry passed. It is **not met** when no entry passed and at least one failed. It is **not checked** when it has no entries, or when none passed and none failed. Otherwise it is **partly met**. A possible contradiction found by the contradiction question is shown beside the state as a possible conflict and never changes it.
6. **The `already-true` outcome names its evidence.** From this piece, an outcome of `already-true` names one or more evidence entries of the same passage by their short names, and the write is refused unless each exists in this write or in the header. Outcomes recorded before this lands keep their evidence in words, and the panel says it was not checked.
7. **The five kinds of difference, each from records that exist.**
   - **A change that was agreed would make a document untrue.** This is piece 7's impact account, shown before work starts. Nothing new is found here. The Changes view lists the account beside the change.
   - **Agreed behaviour shipped and a description was not updated.** A document check that finds a document no longer true against the code at a landing, already recorded. The panel names the landing's commit and its work item, and the correction stays with the document's owner through the existing document upkeep.
   - **An agreed passage was missed.** A passage whose outcome named `existing-work` or `new-work`, every item of which has since closed, and whose state is not met or not checked a day after the last of them closed. The harness files one report at warning for the Lead Product Manager, naming the passage in words, its outcome, the items, and each entry's state with its reason. She admits the correction or links it.
   - **A change broke another agreed passage.** An entry of kind `check` that had passed and then fails. The main check's existing report about that failure also names, in words, each passage the check is evidence for. No second report is filed.
   - **Two documents disagree.** The contradiction question's existing record, shown with both passages and their histories. The owning roles settle it, and a change of intent goes to the owner.
8. **Repeats are grouped and nothing is stored to remember them.** The report of a missed passage is filed once for each passage and revision, using the report store's existing way of marking a report as repeating an earlier one. It is not filed again while the earlier report is unhandled, and it is filed again once the passage's wording changes.
9. **What reaches the owner.** A broken passage reaches him as the main check's report already does, at critical. A missed passage reaches him in the regular summaries, through the report addressed to the Lead Product Manager. Both stay on the document, in Conflicts, until settled. Routine results appear only on the page.
10. **The ruling on new waiting records.** The report of a missed passage is a report, and reports are already a list with its owner named. The states and the Conflicts entries are worked out on every read and kept nowhere. The invariant on new waiting records asks for nothing more.
11. **What the harness checks when a role writes, refusing the write back with each problem named.** An entry naming a passage that is not agreed or does not exist. A name used twice in one document. A kind that is not one of the three. A `check` naming a check the configuration does not declare. A named test that appears in no tracked file. An `outside` naming a role that does not exist. Removing an entry that an `already-true` outcome still names. Going over the bounds of ruling 1. An `observed` from a role the entry does not name, or resting on a read the harness did not record. Each line of text is held to the existing bound on a revision's reason, 1 KiB.
12. **Records written before this lands.** Passages without entries are not checked, which is what the page says of them today. They are listed apart in Conflicts as passages nothing checks, and they are never reported as missed unless an outcome names work for them.

## How the page reads it

- **The verification panel on real records.** Served at `/api/documents/<id>/verification`, to the token alone, as the document's text is served. For the selected passage: its state in words, and each entry with its kind, what it names, its result or the reason it is not checked, when, of which branch, and from which source. A description checked is said as checked against the code and never as verified. A possible conflict is said as possible. Built in piece 9a.
- **The delivery panel.** It gives the passage's state and a link to the verification panel. Built in piece 9a.
- **The impact panel and the lines under the editor.** Where the passage has entries, their state is given. Where it has none, the line says it is not known whether the running product already does what the new wording says. Built in piece 9a.
- **What Conflicts says of evidence.** It says that no test, check or review is named against a passage only where that is so. It counts the agreed passages with evidence named, each with a button to its verification panel, and those with none. Each side of a contradiction whose passage has entries links to how that passage is checked. Where the document's header cannot be read, it says that none of this is known. Built in piece 9b.
- **The remaining kinds in Conflicts.** The view already shows documents that disagree, from the contradiction record, and work based on an older revision or naming a removed passage, from piece 8. Two kinds are still to be added beside them, in piece 9c: agreed passages the product breaks, from ruling 7's fourth kind; and passages not checked, listed on their own with their reasons. Each entry has its evidence, what is still unknown and who moves it next, and opens its passage in place. The view stops saying that a kind is not listed once it lists that kind. Its line on a contradiction then gives, where a passage has entries, the state of each.
- **The owner's judgment.** Beside a judgment entry, the page offers the judge act: holds or does not, and his words. It is recorded as his own act, exactly as `yoyo document judge` records it, and it is refused where the passage has changed since the panel showed it. Built in piece 9b.
- **The example data is gone.** `verification` was the last area in the example file. Piece 9a took it out with its Example heading and removed the file, as section 8 of the parent design says.

## Build pieces, and the order they ship in

The header reader refuses a field it does not know, so a revision carrying `evidence` would be refused by any running copy of the harness built before it. The reader shipped first, and the writer after it, as for passage identity and impact.

- **9a. Evidence kept, and states real. Built (the verification panel on real records, yoyodyne-4pjvh).** The `evidence` field read, kept and written back unchanged in the header and the waiting write. Results read from the main check record and the document check record, the rule on results older than the wording, and the four states, each with a test over fixture records. The verification address and the panel on real records, the delivery and impact lines replaced, and the example file removed.
- **9b. Evidence named, judged and observed. Built (roles name evidence for agreed passages, yoyodyne-zgev7).** The `evidence` field on the document write and its description in the write instructions every role is given. The `already-true` rule. The `observed` tracker action and the judge act with `yoyo document judge`, both writing the new kind of line in the document check record. The reviewer's approval read from its run as a judgment. Every check of ruling 11, each refusing the write back and naming the problem. What Conflicts says of evidence, so that the page never contradicts itself between this piece and 9c. No role names evidence for a passage until every supervised service and the installed `yoyo` command run a build that contains 9a, because an older one refuses a document that carries the field.
- **9c. Differences reported, and the remaining kinds in Conflicts (yoyodyne-vxx2w).** The main check report naming the passages a failing check is evidence for. The report of a missed passage, with its grouping. In Conflicts, beside the recorded contradictions and the work based on an older revision it already shows: agreed passages the product breaks, and passages not checked. Its words saying that those are not listed there are removed, and its line on a contradiction gives each passage's state. No example data or heading is left there to remove. Browser tests at both screen sizes: each entry says its evidence, what is unknown and who moves it next; passages not checked are listed apart with their reasons; recorded contradictions and work based on an older revision are still shown as before. Follows 9b. About 400 changed lines.

Piece 9c is inside the project's range and is checked by its own tests. The parent design's first estimate of about 600 lines for piece 9 was too small, because naming evidence needs a writer and a reader shipped apart.

## What must be true when it is done

- From any agreed passage, the owner can see whether it is verified, partly met, not met or not checked, with each piece of evidence, its age, what was checked, and why anything is not checked.
- Nothing is said as verified without a passed result recorded after the passage's current wording was published.
- A check that stops passing names the agreed passages it was evidence for in the report the failure already files.
- An agreed passage whose work has all closed without evidence that it holds is reported once to the Lead Product Manager.
- The verification panel and Conflicts show only real records, and the example file is gone.

## Restarts and ownership

The evidence entries are in the document's header in Git, written by the owning role through the reviewed run that publishes every revision. Check results stay in the main check record that the supervisor already keeps, and a reviewer's approval stays in the record of its run. The owner's judgments and outside readings are lines added to the document check record, written once and never changed. States, differences and Conflicts entries are worked out on every read and kept nowhere. A restart onto a new build loses nothing. A judgment or `observed` sent twice adds a second line, and the newest result counts.

## What was considered and not chosen

- **Results per test, read from each check's output.** The harness knows nothing of a project's test framework. Reading test names out of output works only for the frameworks it guesses, and the goal of supporting any language forbids building one in.
- **The test naming its passage, in a marker in the code.** It would put a convention in every project's code that nothing but a search enforces, and the owning role would no longer decide what counts as evidence for its own promise.
- **Taking results from each run's checks on its branch.** A branch's result says the change passed before it landed, not that main still does. The checks on main are the record of what landed, and the parent design asks for the branch checked to be named.
- **Copying results into the header or the tracker.** It would store twice what the main check record already holds, and the copies would drift. The reviewer's approval is read from its run for the same reason.
- **A new report when a check breaks a passage.** The main check already reports the failure at critical. A second report would say the same thing twice, and naming the passages in the existing one is enough.
- **Counting the document check as verification.** The parent design rules that a description checked against the code is never verified.
- **Showing the running version.** No source yet records a check against a running version, so every result here is of the main branch, and the panel says so. The operations goals' running software will add that source.