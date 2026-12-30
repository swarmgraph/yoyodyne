---
id: checking-documents-too-large-to-check
kind: design
title: A document recorded as too large to check is checked later against the whole change it was not checked against
supports:
    - v1-goals
covers:
    - internal/doccheck/round.go
    - internal/doccheck/doccheck.go
    - internal/doccheck/record.go
    - internal/doccheck/upkeep.go
    - internal/doccheck/one.go
    - internal/doccheck/roundline.go
    - internal/doccheck/latercheck.go
    - internal/doccoverage/due.go
    - internal/doccoverage/evidence.go
checked_at: 5db4aa2f398ca39d1f89c553b1fb9e36592d2b92
built: built
parent: design-document-upkeep
passages:
    - id: p1.1
      at: 1-every-check-records-where-its-change-started/1
      words: 'Every check against the code records from: the'
      changed: 1
    - id: p1.2
      at: 1-every-check-records-where-its-change-started/2
      words: A check that sent nothing never moves a
      changed: 1
    - id: p1.3
      at: 2-a-still-true-answer-clears-only-what-it-saw/1
      words: A check clears a document only where it
      changed: 1
    - id: p1.4
      at: 2-a-still-true-answer-clears-only-what-it-saw/2
      words: evidence in upkeep.go stops starting one commit before
      changed: 1
    - id: p1.5
      at: 3-rounds-take-the-documents-too-large-to-check-later-with-a-larger-allowance/1
      words: A round still checks the documents behind the
      changed: 1
    - id: p1.6
      at: 3-rounds-take-the-documents-too-large-to-check-later-with-a-larger-allowance/2
      words: With the calls the round has left out
      changed: 1
    - id: p1.7
      at: 3-rounds-take-the-documents-too-large-to-check-later-with-a-larger-allowance/3
      words: First the round tries the change from the
      changed: 1
    - id: p1.8
      at: 3-rounds-take-the-documents-too-large-to-check-later-with-a-larger-allowance/4
      words: Otherwise it hands the covered files whole, as
      changed: 1
    - id: p1.9
      at: 3-rounds-take-the-documents-too-large-to-check-later-with-a-larger-allowance/5
      words: If neither fits, the round records the document
      changed: 1
    - id: p1.10
      at: 3-rounds-take-the-documents-too-large-to-check-later-with-a-larger-allowance/6
      words: The week's budget applies to these checks as
      changed: 1
    - id: p1.11
      at: 3-rounds-take-the-documents-too-large-to-check-later-with-a-larger-allowance/7
      words: When they are checked. A round with no
      changed: 1
    - id: p1.12
      at: 4-a-persons-check/1
      words: A person's yoyo document check stays at one
      changed: 1
    - id: p1.13
      at: 5-what-status-and-the-list-of-documents-due-say/1
      words: The round's line (roundline.go) keeps its count of
      changed: 1
    - id: p1.14
      at: 6-mending-the-records-already-written/1
      words: Records written before this change carry no from.
      changed: 1
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-30T17:29:07.66615Z
    reason: 'Corrects the built mark, which still said proposed. Both build pieces (yoyodyne-pcf8k and yoyodyne-atm3v) are on main, and each of the six points was read against the code at 5da0ae07e: record.go, one.go, latercheck.go, round.go, roundline.go and upkeep.go in internal/doccheck, and due.go and evidence.go in internal/doccoverage. It adds latercheck.go, which the second piece created, to the code the design covers. No decision changes. It is one of the four corrections yoyodyne-hczrn asks for.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-30T17:29:07.66615Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 105, for document-105.1 under the automatic approval policy
---
Part of: overview > documents > design-document-upkeep

## What this is for

On December 26 at 01:53 PST, 126 documents were due, and 40 of them still had the reason that their document, or the change to their code, was too large to send. Nothing would ever check them again unless their code changed. And when it did, nobody would ever look at the large change itself. This design is the ruling that the item asking for a fix needs (a document recorded as too large to check is checked later, yoyodyne-pcf8k). It sits under [the document upkeep design](design-document-upkeep.md). It completes the point on changes too large to send in [document checks that keep up](document-checks-that-keep-up.md).

It serves the goal of a traceable chain from the brief through goals, designs, work, code changes and verification. A document cleared without anyone reading the change that might have made it false is a break in that chain that nobody sees. It is held to the standing goals of plain language and near autonomy. Nothing here asks the operator anything.

## What the code does today (main at 5dd83a05, checked again at 5a3c66e5)

- A round (`CheckRound` in `internal/doccheck/round.go`) hands each document behind the code the change to its covered paths, from its last check to the round's commit. Sometimes the document cannot be cut into parts that fit, or the change cannot, or the two together need more than `MaxCallsPerDocument` (8) calls. Then `check` in `doccheck.go` records cannot tell at the round's commit and spends nothing.
- The list of documents due (`standOne` in `internal/doccoverage/due.go`) then treats that commit as the document's last check. The document is at needs review, and its last check is the round's commit.
- So the next round that finds the document behind hands it only the change since that commit. Nobody is ever handed the large change, and a still true answer about the later, smaller change clears the document. This confirms the point the item left unconfirmed.
- The daily pass (`settle` in `upkeep.go`) does not split a change, and it sends nothing over `MaxPassEvidenceBytes` (64 KiB). Worse, for a document at needs review that is not behind, `evidence` starts one commit before the recorded commit. So the pass can clear a document recorded as too large after seeing only the last commit's change.
- A person's check (`one.go`) sends at most 32 KiB of change. When the change is larger, it too records cannot tell at the newest commit, which moves the starting point forward in the same way.

## The ruling

### 1. Every check records where its change started

Every check against the code records `from`: the commit where the change it was handed starts, or that it was handed the covered files whole. A check that sent nothing because something was too large is marked so in the record (`too_large`, which today is kept only in memory), together with the `from` it would have been handed.

A check that sent nothing never moves a document's starting point forward. Take a document whose latest check against the code sent nothing because something was too large. The list of documents due takes that check's `from` as the document's last check, not its commit. The document stays at needs review with the check's reason, and it is behind the code from `from`. This holds whichever way the check was made: by a round, by the daily pass, or by a person.

### 2. A still true answer clears only what it saw

A check clears a document only where it saw everything since the document's starting point. That means one of two things: its `from` is that starting point or an earlier commit on the target branch, or it was handed the covered files whole. Any other check leaves the document at needs review. The finding says that it was checked against a later change only, and that the change from the starting point has not been checked yet. Because every kind of check now starts from the kept starting point, this should not happen in normal working. The rule is a guard that keeps a wrong starting point from clearing a document. `standOne` enforces it, so no kind of check has to remember to.

`evidence` in `upkeep.go` stops starting one commit before the recorded commit for a document at needs review. It starts from the document's starting point, as the list of documents due gives it.

### 3. Rounds take the documents too large to check later, with a larger allowance

A round still checks the documents behind the code first, as today, each within 8 calls. A document whose latest check sent nothing because something was too large is not among them. It waits for a later check instead, so a round never records the same answer again every hour.

With the calls the round has left out of its 48, it then takes those documents, the one waiting longest first. Each may take up to 24 calls (`MaxCallsPerLaterCheck`). As today, a check does not start unless the calls it needs fit in what the round has left.

- First the round tries the change from the starting point to its commit, cut into parts as today (`splitDocument`, `splitChange`, at most 64 KiB a part). It sends the change if the number of the document's parts times the number of the change's parts is at most 24.
- Otherwise it hands the covered files whole, as the round's commit holds them. They are cut at file boundaries into parts of at most 64 KiB, the way `splitChange` cuts a change. It sends them if the number of the document's parts times the number of file parts is at most 24. The check's instructions gain one sentence: where the message holds the covered files whole rather than a change, judge whether the document is true of that code. Such a check counts as having seen everything (point 2).
- If neither fits, the round records the document once as too large to check even in parts. The record names both sizes and says that the document should cover less code or be split. A round does not try such a document again until its covered code or its own file changes. The document stays on the list of documents due at needs review with that finding, for the architect to deal with as work on the document tree. This is a real limit on cost, not a missing tool. 24 calls on the lightest model cost under a quarter of a dollar, and a document needing more describes too much code to be checked as one.

The week's budget applies to these checks as to any other. None is made once less than the quarter kept for the daily pass is left, and a document left for that reason is counted as left for the budget.

**When they are checked.** A round with no ordinary documents behind has 48 calls, so it can always take at least two of these documents. Rounds run when the target branch moves, and at least once an hour. So a document recorded as too large is checked within 24 hours of being recorded, with two exceptions: the week's budget holds the checks back, or the document is recorded as too large even in parts. At about six calls each, the 40 documents waiting on December 26 should be cleared within about six hourly rounds.

### 4. A person's check

A person's `yoyo document check` stays at one call per part of the document, with at most 32 KiB of change. When the change is larger, it records nothing new. Instead it says that the document waits for a round to check it in parts, and roughly when. It no longer records a cannot tell that would move the starting point.

### 5. What status and the list of documents due say

The round's line (`roundline.go`) keeps its count of documents too large to send. It adds two counts: how many documents recorded earlier as too large the round checked, and how many it recorded as too large even in parts. `yoyo status` and `yoyo document due` add one clause: how many documents wait for a later check because their change was too large, and which one has waited longest, with the time given in local time and the zone named.

### 6. Mending the records already written

Records written before this change carry no `from`. Take each cannot tell recorded because something was too large that carries no `from`. Its starting point is the commit of the latest earlier check of the same document that did send something. Where the record holds no such check, it is the document's header `checked_at`. Where neither exists, the document is checked against the covered files whole. This is worked out when the record is read (`Latest` in `record.go`), so nothing is rewritten, and the record stays one that is only ever added to.

## Restarts, ownership, and what can be seen afterwards

Nothing waits in memory. The starting point, the mark that something was too large, and the record that a document is too large even in parts are all lines in the record of document checks. So when a harness restarts onto a new build in the middle of a round, it loses at most that round's checks. The next round takes the same documents from the same starting points. The watch owns the rounds, as today. Each later check is a line in the record, under document upkeep, with its `from`, its calls and its cost.

## What was considered and not chosen

- **Having the daily pass split the change as a round does.** The pass runs once a day on the standard model, which costs more for a question that the lightest model answers in rounds, and rounds already split changes. Only one way of splitting is kept.
- **Raising the 8 call limit for every document.** That would make every ordinary check dearer just to fix a few dozen documents. The larger allowance is used only for documents already found too large.
- **Trying these documents again in every round.** Each one would record the same answer every hour and spend nothing, making the record longer and saying nothing new.
- **Always checking against the covered files whole.** Some documents cover whole folders of several hundred KiB, where the change is much smaller. So the change is tried first.

## Build pieces

Both pieces are on main. The six points of the ruling were read against the code at 5da0ae07e on December 30, 2026. The section above on what the code does today describes the code as it was before these pieces.

1. **The starting point, and when still true clears** (points 1, 2, 4 and 6), built by yoyodyne-pcf8k. It covers: `from` and `too_large` written to the record, the starting point kept in `Latest` and `standOne`, the guard in point 2, `evidence` corrected, the person's check corrected, and old records mended. Tests: a document recorded as too large is not cleared by a still true check of a later, smaller change alone; a person's check that sends nothing leaves the starting point where it was; an old line of the record with no `from` takes its starting point from the earlier check.
2. **Later checks in a round** (points 3 and 5), built by yoyodyne-atm3v in `internal/doccheck/latercheck.go`, `round.go` and `roundline.go`. It covers: the second pass over documents recorded as too large, with up to 24 calls each; the check against the covered files whole; the record of a document too large even in parts, and when it is tried again; and the wording of the round's line and of status. Tests: a document whose change is over 64 KiB is checked in parts and cleared; a document whose change needs over 24 calls, but whose covered files fit within 24, is checked against the files; a document too large for both is recorded once and not tried again until its code changes.
