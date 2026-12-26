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
    - internal/doccoverage/due.go
    - internal/doccoverage/evidence.go
checked_at: 5a3c66e529c52db26ae3b9ef236a7e78641a9d65
built: proposed
parent: design-document-upkeep
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-26T10:28:30.287866Z
    reason: Rules on how a document recorded as too large to check gets checked at all (yoyodyne-pcf8k). Written again under design-document-upkeep, whose covers include both internal/doccheck and internal/doccoverage; the first writing was refused because its parent covered only internal/doccheck.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-26T10:28:30.287866Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7261, for document-7261.1 under the automatic approval policy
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

Two pieces, in this order, each checkable on its own:

1. **The starting point, and when still true clears** (points 1, 2, 4 and 6), about 450 changed lines. It covers: `from` and `too_large` written to the record, the starting point kept in `Latest` and `standOne`, the guard in point 2, `evidence` corrected, the person's check corrected, and old records mended. Tests: a document recorded as too large is not cleared by a still true check of a later, smaller change alone; a person's check that sends nothing leaves the starting point where it was; an old line of the record with no `from` takes its starting point from the earlier check.
2. **Later checks in a round** (points 3 and 5), about 500 changed lines. It covers: the second pass over documents recorded as too large, with up to 24 calls each; the check against the covered files whole; the record of a document too large even in parts, and when it is tried again; and the wording of the round's line and of status. Tests: a document whose change is over 64 KiB is checked in parts and cleared; a document whose change needs over 24 calls, but whose covered files fit within 24, is checked against the files; a document too large for both is recorded once and not tried again until its code changes.

The item's first point asks that the run say whether a later round hands over only the change since the check that sent nothing. This design confirms from the code at 5dd83a05 that it does, and the run's summary should say so.