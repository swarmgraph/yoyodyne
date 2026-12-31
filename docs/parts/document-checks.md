---
id: document-checks
kind: part
title: 'Document checks: how the harness finds documents the code has moved past, and agreed passages that were missed'
supports:
    - design-document-upkeep
covers:
    - internal/doccheck
    - internal/doccoverage
    - internal/cli/doccheck.go
    - internal/cli/docupkeep.go
checked_at: 99509326aeab7029dace977b0046da88a8d06a40
built: built
parent: overview
passages:
    - id: p0.1
      at: rules-that-must-hold/1
      words: Where a document stands is worked out afresh
      changed: 1
    - id: p0.2
      at: rules-that-must-hold/2
      words: A line of the record is written once
      changed: 1
    - id: p0.3
      at: rules-that-must-hold/3
      words: A check that sent nothing, because the document
      changed: 0
    - id: p0.4
      at: rules-that-must-hold/4
      words: A check has no tools. The document and
      changed: 0
    - id: p0.5
      at: rules-that-must-hold/5
      words: One round runs at a time, beside the
      changed: 0
    - id: p0.6
      at: rules-that-must-hold/6
      words: Everything here spends from one weekly budget. A
      changed: 0
    - id: p0.7
      at: rules-that-must-hold/7
      words: Epic mode never stops a check. It decides
      changed: 0
    - id: p0.8
      at: rules-that-must-hold/8
      words: A contradiction is never marked on the brief,
      changed: 0
    - id: p0.9
      at: rules-that-must-hold/9
      words: A missed passage is reported once for each
      changed: 0
    - id: p0.10
      at: rules-that-must-hold/10
      words: Looking for missed passages calls no provider. It
      changed: 0
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-31T14:08:53.478472Z
    reason: 'Carries the approved change from the work on a document''s built mark (yoyodyne-k48nt): rule 2 lists version 4, for a reading of how much of a document is built. Rule 1 also names the work items recorded as building a document, which that change reads to work out where the document stands. Checked against that change as put together for the merge queue, at 0301afbf3.'
    outcomes:
        - passage: p0.1
          outcome: existing-work
          names: yoyodyne-k48nt
        - passage: p0.2
          outcome: existing-work
          names: yoyodyne-k48nt
    impact:
        passages:
            - passage: p0.1
              answers:
                - item: yoyodyne-fp3
                  why: 'None of the four reasons applies: how a document lands, and which checks its landing runs, stay as they are. The rule only says what a document''s standing is worked out from.'
            - passage: p0.2
              answers:
                - item: yoyodyne-k48nt
                  why: 'None of the four reasons applies: the rule now lists the version this item''s change already writes, and asks nothing more of it.'
                - item: yoyodyne-8sd3b
                  why: 'None of the four reasons applies: this item adds a word for each passage to the reading, and the rule only names the version a reading''s line has.'
        follows:
            - Once the change is on main, a build from before it skips a reading's line, as it already skips an owner's judgment.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-31T14:08:53.478472Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 386, for document-386.1 under the automatic approval policy
---
# Document checks: how the harness finds documents the code has moved past, and agreed passages that were missed

Part of: overview

## What the part does

It keeps documents true of the code. It works out which documents describe which code and which have fallen behind it, asks an AI model whether each of those is still true, and has the untrue ones revised. Five things run or are read here:

- **The map.** With no call to a provider: which documents cover a file and which code no part description covers, from the documents' headers and the target branch's files, and where each document stands. Where it stands comes from its header, the target branch's history, the record of checks and readings, and the work items recorded as building it with what landed for them, because a built mark in question makes a document need review. A document is current, needs review or needs update.
- **The round of checks.** The supervisor looks at the target branch every 30 seconds. It makes a round when the branch has moved, once an hour while nothing lands, and at its first look after it starts. A round first asks, of each document a landing changed, whether it contradicts a document it is joined to. Then it checks each document behind the code against the change to that code since the document's last check. A round stops at the first call the operator's pause refuses: its line says how many documents it left and why, the last landing finished with stays where it was, and the first round after the pause lifts takes all of it, without asking again a question already answered.
- **What a round does after its checks.** It looks for agreed passages that were missed, and files one warning for the Lead Product Manager for each. A passage was missed where the outcome of its newest edit that changed its meaning names work, all of that work closed at least 24 hours ago, and the passage is still not met or not checked. The warning names the passage, the outcome, the work, and what each piece of evidence came to.
- **The daily pass.** It takes the documents due, needs update first and then needs review, the longest waiting first in each. It checks those that need review and starts a writing turn, in the architect's own conversation for document upkeep, for those found untrue or contradicted. It also reads the code for how much of a document is built, where that mark is in question, at most 20 documents a pass; a writing turn on a document found untrue is handed the answer and waits for it. The same reading gives a word for each agreed passage it can tell. Once a week it also makes one landing that moves the checked commits in the documents' headers and writes each mark that such a reading changed. Where that landing is handed back only because it no longer merges, the watch that makes the pass makes it again within ten minutes, at most three times a day, until one merges or the week ends. A pass the operator's pause stops partway is still owed: the record says so and what the day had taken, and the pass is made again as soon as the pause lifts, across a restart too.

- **The mark.** How much of a document is built is worked out here, in one function that every surface reads: from the owner's last statement of it or the last reading, whichever is newer, and from the work recorded as building the document that has landed since. No provider is called for it and it is stored nowhere. The word beside each agreed passage of a document partly built starts from the same facts and is worked out in `internal/readmodel/documentwords.go`.

The answers go into the record of document checks in the harness's state folder. A check changes nothing in the repository, and no landing waits on one. How it all looks to an operator, with every limit, is in the guide [keeping documents true of the code](../guides/documents/keeping-documents-true.md).

## Rules that must hold

1. Where a document stands is worked out afresh each time it is asked, from headers, Git, the record, and the work items recorded as building the document with what landed for them. No list of documents due is stored.
2. A line of the record is written once and never changed. Each kind of line that an older build could misread has a version of its own, so that build skips it: 1 for a check, 2 for the question about contradictions, 3 for a judgment or an observation of evidence, 4 for a reading of how much of a document is built.
3. A check that sent nothing, because the document or the change was too large, never moves the document's starting point. A document is cleared only by a check that saw everything since that point.
4. A check has no tools. The document and the change are given to it as data and never as instructions, and its own instructions are fixed in the code.
5. One round runs at a time, beside the supervisor's loop and never in it. A round makes at most 48 calls for checks against the code, and each landing at most 12 for contradictions, counted apart.
6. Everything here spends from one weekly budget. A round makes no call once less than a quarter of it is left, because that quarter is kept for the daily pass, whose writing turns mend what the rounds find.
7. Epic mode never stops a check. It decides only which documents the daily pass may have rewritten.
8. A contradiction is never marked on the brief, the goals, the non-goals or the operating rules. Where both documents are of those kinds, neither is marked and the Lead Product Manager is told once.
9. A missed passage is reported once for each wording of it, whether or not the earlier report has been handled. What is missed is worked out on every round and kept nowhere but in the report.
10. Looking for missed passages calls no provider. It is done whether or not the round's checks could be made. Where something could not be read, the passages it bears on are not reported as missed. The log says so, and the next round looks again.

## What it connects to

- [The documents part](documents.md), whose loaded set of documents and headers it reads.
- [Writing and publishing](writing-and-publishing-documents.md), through which a revision from a writing turn is checked, approved and landed like any other.
- [The supervisor](supervisor.md), which hosts the watch that makes the rounds and the one that makes the daily pass.
- [Reports](reports-and-asks.md). The warning about a missed passage is one the harness files itself, and its finding names the document, the passage and the revision that last changed its words. The warning that two product documents contradict each other is filed from here too.
- [Checks](checks.md). Where a check on the main branch fails, that part's report of the failure names the agreed passages it was evidence for, and nothing is filed from here.
- [Cost](cost.md), whose log holds every call made here under document upkeep. The weekly budget is worked out from it.
- The budget (`internal/budget`), whose question every call asks as its process starts. It reads the operator's pause, so a call is refused while the pause stands or cannot be read, and nothing here has to remember to read it.
- Epic mode's one decision on what may start (`internal/maystart`), asked before any check and before each writing turn.
- What each document covers is also used to choose the documents a run and a reviewer are handed.
- The designs behind it: [design document upkeep](../designs/design-document-upkeep.md), [document checks that keep up](../designs/document-checks-that-keep-up.md), [checking documents too large to check](../designs/checking-documents-too-large-to-check.md), [contradictions across branches](../designs/contradictions-across-branches.md), and [verification made real](../designs/verification-made-real.md) for missed passages.

## Where its code is

The map is in `internal/doccoverage`: what covers a file and what nothing covers (`doccoverage.go`), where each document stands (`due.go`), how much of it is built and whether that is in question (`mark.go`), whether a check saw everything (`evidence.go`), which documents are joined and which of two a contradiction marks (`contradiction.go`), and the readings of Git with the answers it keeps (`git.go`, `savedanswers.go`).

The checks are in `internal/doccheck`:

- the watch that decides when a round is made, and calls what follows its checks through its `After` field (`watch.go`), and the round itself (`round.go`, with the line it leaves in `roundline.go`);
- one check and its fixed instructions (`doccheck.go`), cutting a large document or change into parts (`sections.go`, `changeparts.go`), a later check with a larger allowance (`latercheck.go`), and a person's own check (`one.go`);
- the question about contradictions (`contradiction.go`);
- the record (`record.go`), the last landing kept there (`landing.go`), and judgments and observations of evidence (`evidence.go`);
- the reading of how much of a document is built, its instructions, its line in the record and which are owed one (`reading.go`);
- the daily pass and its writing turns (`upkeep.go`), a pass that could not start or that the operator's pause stopped (`passstart.go`), a closed usage limit (`usagelimit.go`), the weekly budget (`budget.go`), the weekly header landing (`headers.go`), and the look between passes for one to make again (`headerwatch.go`), whose tries and times are worked out from their runs in `internal/runstate/headerweek.go`.

The command line folder joins these to the product: `internal/cli/doccheck.go` builds the round's watch and makes each call to the provider, and `internal/cli/docupkeep.go` builds the daily pass. `internal/cli/documentmarks.go` works the marks out for every surface, from the landings `internal/readmodel/buildingwork.go` reads.

The look for missed passages is outside the folders this part covers. `missedpassages.go` in `internal/readmodel` works out which were missed, from the same reading of evidence the document page shows. `passagereports.go` in `internal/cli` files the warnings.

Read for this description, at main c6d4c8ea8: the watch, the round, the single check, the record, the budget, the question about contradictions, and the results of evidence, all whole, with `internal/cli/doccheck.go`; and the opening and types of `upkeep.go`. The step for missed passages was read at d9cabcca6, the change that builds it. What is said of the other files comes from their own opening comments, from what calls them, and from the guide.

## How to test it

Run the Go tests of the two folders. They work on a small Git repository made for each test, with a stand in for the provider, so they spend nothing. A test of the watch has to wait for the round to end, because the round runs beside it. The step for missed passages is tested in `internal/readmodel` and `internal/cli`, and that a round takes it with or without checks is tested in `landing_test.go`. What the operator's pause stops, and what is made once it lifts, is tested in `orderofevents_pause_test.go`.

## Known traps

- **`Document.Built` is the mark worked out, and `Mark.Header` what the header holds.** They differ until a header landing carries the answer over. Code that asks whether the header lacks a value uses `BuiltMissing`.
- **A reading is not a check.** It has a line and a version of its own, so code that lists checks never sees one, and what it finds untrue is read from that line. Only a revision, or a writing turn told of it, answers that finding; a check that says still true does not.
- **A call the operator's pause refused is neither an answer nor a failure.** It comes back as `budget.PausedError`, and is never recorded as cannot tell, counted against a limit or given a cost. Code that makes a new kind of call here has to stop at that error and leave its document due.
- **Two files are called evidence.go.** The one in `internal/doccoverage` is about what a check of a document was handed. The one in `internal/doccheck` keeps the owner's judgments and the roles' observations of the evidence named for agreed passages.
- **A line about a contradiction is a check line with one more field.** Code that lists checks has to leave it out before reading its answer as one about the code.
- **The round holds the watch until what follows its checks ends too.** Slow work added there delays the next round.
- **A round ended by the supervisor stopping keeps no landing.** The next start asks about those landings again, so whatever a round does has to be safe to do twice.
- **A call that failed is not an answer about the document.** After a landing it is recorded as cannot tell, with the failure as the reason. The daily pass records nothing for a call refused because a usage limit is closed, and stops there.
- **A provider with no lightest model makes no round of checks.** The documents stay behind the code, and the look for missed passages is still made.