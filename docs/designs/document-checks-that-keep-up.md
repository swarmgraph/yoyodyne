---
id: document-checks-that-keep-up
kind: design
title: 'Document checks that keep up: one round of checks at the newest commit, oldest first, within the weekly budget, and what status says about checks missed'
supports:
    - v1-goals
covers:
    - internal/doccheck
checked_at: 481793413f4751bc640082accdef8184b31a94b2
built: partly built
parent: design-document-upkeep
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-26T08:39:19.036776Z
    reason: Pieces 1 (yoyodyne-kd2h9) and 3 (yoyodyne-4lm8y) have landed on main at 48179341; piece 2 (yoyodyne-crni9) has not. The ruling still said proposed, which the reviewer of piece 2 reported as untrue. This marks it partly built and says which piece is which.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-26T08:39:19.036776Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7238, for document-7238.1 under the automatic approval policy
---
Part of: overview > documents > design-document-upkeep

## What this is for

The operator asked on December 2, 2026 that documents be kept checked against the code as it changes. On December 25, 28 landings changed code that documents cover. About 1,015 checks were owed: 94 were answered, 86 were recorded as too large to send, and about 835 were never asked. Over that week only 133 of the 225 documents that name covered code were checked at all after a landing. Only 10.80 dollars of the week's 190.76 dollar budget for document upkeep was spent, and one quick check costs under one cent. The limits that caused this were set in [the document upkeep design](design-document-upkeep.md), sections 4 and 5, so the fix is a ruling on that design. This document is that ruling (the item asking for it is yoyodyne-topm4).

It serves the goal of a traceable chain from the brief through goals, designs, work, code changes and verification. A document nobody checks after its code changes breaks that chain without anyone seeing it. It is held to the goal that the operator can see what the harness spends, and to the standing goals of plain language and near autonomy: nothing here asks the operator anything.

## What the code does today (main at c781bb79)

- `CheckLanding` in `internal/doccheck/doccheck.go` checks each landing on its own. It walks the landing's changed files in order and checks each document covering one, until `MaxChecksPerLanding`, 12 calls, is reached. The questions about contradictions between documents (`contradiction.go`) count against the same 12 calls. A merge-queue landing now carries several changes and touches code that about 30 documents cover. Because documents are taken in the order of the changed files, the same documents are checked every time and the rest never are.
- Each check is handed only the change that one landing made. A document missed at one landing is never handed that change again.
- A change over 32 KiB (`MaxChangeBytes`) is not sent, and the document is recorded as cannot tell.
- The watch (`watch.go`) checks at most 5 landings found at one look (`MaxLandingsAtOnce`). It remembers in memory only the last commit it saw, so a harness that was down checks nothing that landed meanwhile. The fix for what a restart forgets is a separate item, admitted beside this one.
- The daily pass (`UpkeepPass.Run` in `upkeep.go`) settles at most 20 documents (`MaxDocumentsPerPass`). The 20 count the checks and the writing turns together. When the architect's upkeep conversation has no place left for a waiting document, the pass stops for the day, even for documents that need only a check. On December 25 it handled 12 documents and stopped for that reason.
- Status says how many documents are due. It does not say how many checks were missed.

## The ruling

### 1. A round of checks at the newest commit, not a check for each landing

When the watch finds that the target branch has moved, it makes one round of checks at the commit the branch now stands at. It does not walk the landings one by one. In that round the harness:

- lists every document that is behind the code at that commit, from the map and the record of document checks (section 2 of the upkeep design);
- leaves out the document whose own revision landed in the change, as today;
- leaves out a document whose latest answer is untrue, because the daily pass takes it straight to a writing turn (the 'Not asked again' rule);
- hands each document it checks the change to its covered paths since its last check: from the later of its header's `checked_at` and its latest recorded check, to the commit the round is at. The scheduled run and a person's check already work this way (section 4 of the upkeep design).

So a document missed in one round is checked in a later round against everything that changed since its last check. Nothing that changed is lost because a limit was reached. Several landings close together cost one check of each document, not one for each landing. Only one round runs at a time. A landing found while a round is still running is taken by the next round, which starts at the newest commit.

`MaxLandingsAtOnce` goes away, because rounds no longer count landings. Questions about contradictions are still asked for each landing that changed a document, as `contradiction.go` asks them today, but against an allowance of their own (point 2).

### 2. How many calls a round may make, and how they are shared

- **A round may make at most 48 calls** for checks against the code (`MaxChecksPerRound`, replacing `MaxChecksPerLanding`). A document checked in parts counts one call for each part, as today. A document is not started unless the calls it needs fit in what the round has left.
- **Questions about contradictions have their own 12 calls for each landing** (`MaxContradictionsPerLanding`). They no longer take calls from the checks against the code, and those checks no longer take calls from them.
- **The weekly budget still decides,** as section 5 of the upkeep design says. A round also keeps a quarter of the week's limit for the daily pass. It makes no call once what is left of the week's budget is below a quarter of its limit, because the daily pass's writing turns are what fix a document found untrue. This does not apply to an unlimited week.

Why 48: at under one cent a call, 48 calls cost under 50 cents a round. With rounds made only when the branch moves, and one at a time, a day like December 25 costs at most about 14 dollars a day, inside a weekly budget of about 190 dollars. And 48 covers the roughly 30 documents a merge-queue landing touches, with room for documents left over from earlier rounds.

### 3. Which documents go first

The documents behind the code are checked in this order:

1. **Longest behind first,** by the time of the first commit since its last check that changed a covered path. A document passed over in one round is therefore nearer the front in the next. This is what stops the same documents being checked every time.
2. When two documents fell behind at the same commit: part descriptions first, because every run and every reviewer is handed them. Then designs and specifications, then decisions and guides.
3. Then by path, so the order can be repeated in a test.

Documents whose last answer was cannot tell, and whose covered paths changed since, are behind like any other and are ordered the same way. A document whose last answer was cannot tell, and whose covered paths have not changed since, is not checked again in a round. It is left to the daily pass, as today.

### 4. A change too large to send in one call

- **The limit on a change goes up to 64 KiB,** the same as the scheduled run's limit. The lightest model's window holds a 64 KiB document part and a 64 KiB change with room to spare.
- **A change over 64 KiB is split at file boundaries** into parts of at most 64 KiB, at most four. Each part is one call, handed with the document, or with the document's part where the document is checked in parts. Each call is told which part of the change it holds, and that the other parts are checked on their own.
- **The answers combine** as the parts of a large document do today. One untrue makes the document untrue and the calls after it are not made. Any cannot tell makes it cannot tell. Only every call found still true makes it still true.
- **No document may make more than 8 calls,** counting document parts times change parts. A document needing more is not sent. It is recorded as cannot tell, with that reason, and nothing is spent. The daily pass takes it as needs review.
- **One file whose own change is over 64 KiB** is shown whole as it stands at the round's commit, where that is at most 64 KiB. Otherwise it is named as changed but too large to show, and the answer for that call can be at most cannot tell. The harness records such an answer as cannot tell even if the call said still true.

Rejected: sending only a summary of a large change, such as the list of changed files with their line counts, because the check could not tell what changed in them.

### 5. Checking documents when nothing lands

A round is also made once an hour when documents are behind the code with no check since they fell behind, and no round has run in that hour. It has the same limits and the same order. So the documents left over by busy hours are checked during quiet ones, and do not wait for the next day's pass.

The first look after the harness starts makes a round whenever documents are behind the code. A round works from the map and the record of document checks alone, so a restart loses nothing a round needs. The separate fix for what a restart forgets still matters, for the questions about contradictions that are asked for each landing.

### 6. The daily pass keeps checking when its writing places are full

- When the upkeep conversation has no place left for a waiting document, the pass stops starting writing turns. It goes on checking the documents that need review, and records their answers, up to its bound on checks. A document then found untrue stays as needs update for the next pass.
- **Checks and writing turns have separate bounds.** The pass makes at most 40 calls for checks (`MaxChecksPerPass`) and at most 20 writing turns (`MaxDocumentsPerPass`, now counting writing turns alone). The checks are on the lightest model and cost little. The writing turns are on the standard model and cost more.
- The weekly budget and its one-dollar floor for each document still apply to writing turns. A check by the pass needs only that what is left covers what that document's last check cost.

### 7. What status says about checks missed

At the end of every round, the harness adds one line to its record of document checks. The line gives the round's commit and time, how many documents were behind, how many were checked, and how many were left over, with the reason for each: the round's limit, the reserve kept for the daily pass, the week's budget, or too large to send. This line records what happened. Nothing waits on it, so it is not a new list of waiting things under the rule on new waiting records.

`yoyo status` and `yoyo document due` then show one more line beside the counts they show today:

> document checks: 41 documents are behind the code with no check since their code changed, the oldest since Dec 24 09:12 PST; in the last 24 hours, 612 checks were made in 29 rounds, 37 documents were left for a later round because a round reached its limit, and 3 were too large to send

Times are in the operator's local time with the zone named. Where nothing was left over, the line says so in those words. Where a round's checks stopped for the budget or the reserve, the line says that and when the next week begins, as the budget's line already does.

## What this changes in the document upkeep design

This ruling replaces three things in [the document upkeep design](design-document-upkeep.md). It replaces 'handed the change that landing made to the covered paths only' in section 4. It replaces 'nothing tries to make up the missed checks at once' in section 4. And it replaces, in section 5's 'Its own limits', the rule that the pass stops for the day when its places are full. The architect revises those two sections to point here once this design lands.

## Who owns it, restarts, and records already in place

The rounds are the supervisor's document check resident, as the quick check is today, and they take no developer seat. A round that a restart stops leaves its documents behind the code, and the next round takes them, oldest first. Checks already recorded stay as they are. Documents left behind before this lands are behind the code today, so the first rounds after it lands take them, oldest first, within the limits and the budget. Nothing needs mending by hand.

## What is enforced in code

The round's limit, the separate allowance for contradiction questions, the reserve, the order, the 8-call limit for a document, and the pass's two bounds are all held in `internal/doccheck`. None of them is a project setting. They are bounds on spending, and the weekly budget is the setting the operator has.

## Alternatives rejected

- **Raising the limit for each landing and nothing else.** Documents would still be taken in the order of the changed files, and a document missed once would still never be handed the change it missed.
- **Checking every covered document at every landing.** Several landings close together would each pay for the same document, which this design pays for once.
- **Rounds on a timer alone.** That would delay every check by up to the timer's interval. Starting a round when the branch moves keeps checks quick when few documents are behind.
- **Leaving catching up to the daily pass.** It runs on the standard model and once a day, and it was built for writing turns. On December 25 it handled 12 documents.

## Build pieces, in order, with expected sizes

1. **Rounds at the newest commit (about 500 changed lines).** Built: landed with yoyodyne-kd2h9 (`internal/doccheck/round.go`, `MaxChecksPerRound` 48, `MaxContradictionsPerLanding` 12). Covers points 1, 2, 3 and 5: one round at the branch's newest commit in place of one check for each landing, the change since each document's last check, the order, `MaxChecksPerRound` of 48, the separate 12 calls for contradiction questions, the quarter of the week's limit kept for the pass, the hourly round, and the round at start. Tests show that a document passed over by a full round is checked by the next one, against the change from both landings; that three landings found at one look cost one check for each document; that a contradiction question never takes a check's call; and that a round stops at the reserve.
2. **Large changes in parts (about 350 changed lines).** Not yet built: on main at 48179341 `MaxChangeBytes` in `internal/doccheck/doccheck.go` is still 32 KiB, and the work is yoyodyne-crni9. Covers point 4: the 64 KiB limit, splitting at file boundaries, the 8-call limit, the rule for one file too large, and how the answers combine. Tests show a 100 KiB change checked in two parts, one part untrue making the document untrue without the next call, a document needing nine calls recorded as cannot tell with nothing spent, and an answer of still true recorded as cannot tell where a file was too large to show.
3. **The daily pass and status (about 400 changed lines).** Built: landed with yoyodyne-4lm8y (`MaxChecksPerPass` 40 in `internal/doccheck/upkeep.go`, the round line in `internal/doccheck/roundline.go`). Covers points 6 and 7: the pass goes on checking when its writing places are full, its two bounds, the round line in the record of document checks, and the line on `yoyo status` and `yoyo document due`. Tests show a pass with no place left that still checks the documents that need review and records their answers, and the status line's counts and local times worked out from a record of rounds.

Piece 1 goes first. Pieces 2 and 3 each build on it and do not depend on each other.

## What a reviewer can check

- No document behind the code is skipped by two rounds in a row while the round's limit, the reserve and the budget allow more calls.
- Each check is handed the change since that document's last check, never only the latest landing's change.
- Contradiction questions and checks against the code are counted against separate limits.
- The pass records checks after its writing places are full.
- Status names documents behind the code with no check since, the oldest of them in local time, and what was left over in the last 24 hours and why.