---
id: document-checks-that-keep-up
kind: design
title: 'Document checks that keep up: one round of checks at the newest commit, oldest first, within the weekly budget, and what status says about checks missed'
supports:
    - v1-goals
covers:
    - internal/doccheck
checked_at: 8f2e44e62305a7dbc366fd2b8562a420b829eb99
built: built
parent: design-document-upkeep
passages:
    - id: p2.1
      at: 1-a-round-of-checks-at-the-newest-commit-not-a-check-for-each-landing/1
      words: When the watch finds that the target branch
      changed: 2
    - id: p2.2
      at: 1-a-round-of-checks-at-the-newest-commit-not-a-check-for-each-landing/2
      words: lists every document that is behind the code
      changed: 2
    - id: p2.3
      at: 1-a-round-of-checks-at-the-newest-commit-not-a-check-for-each-landing/3
      words: leaves out the document whose own revision landed
      changed: 2
    - id: p2.4
      at: 1-a-round-of-checks-at-the-newest-commit-not-a-check-for-each-landing/4
      words: leaves out a document whose latest answer is
      changed: 2
    - id: p2.5
      at: 1-a-round-of-checks-at-the-newest-commit-not-a-check-for-each-landing/5
      words: hands each document it checks the change to
      changed: 2
    - id: p2.6
      at: 1-a-round-of-checks-at-the-newest-commit-not-a-check-for-each-landing/6
      words: So a document missed in one round is
      changed: 2
    - id: p2.7
      at: 1-a-round-of-checks-at-the-newest-commit-not-a-check-for-each-landing/7
      words: MaxLandingsAtOnce goes away, because rounds no longer count
      changed: 2
    - id: p2.8
      at: 2-how-many-calls-a-round-may-make-and-how-they-are-shared/1
      words: A round may make at most 48 calls
      changed: 2
    - id: p2.9
      at: 2-how-many-calls-a-round-may-make-and-how-they-are-shared/2
      words: Questions about contradictions have their own 12 calls
      changed: 2
    - id: p2.10
      at: 2-how-many-calls-a-round-may-make-and-how-they-are-shared/3
      words: The weekly budget still decides, as section 5
      changed: 2
    - id: p2.11
      at: 2-how-many-calls-a-round-may-make-and-how-they-are-shared/4
      words: 'Why 48: at under one cent a call,'
      changed: 2
    - id: p2.12
      at: 3-which-documents-go-first/1
      words: The documents behind the code are checked in
      changed: 2
    - id: p2.13
      at: 3-which-documents-go-first/2
      words: Longest behind first, by the time of the
      changed: 2
    - id: p2.14
      at: 3-which-documents-go-first/3
      words: When two documents fell behind at the same
      changed: 2
    - id: p2.15
      at: 3-which-documents-go-first/4
      words: Then by path, so the order can be
      changed: 2
    - id: p2.16
      at: 3-which-documents-go-first/5
      words: Documents whose last answer was cannot tell, from
      changed: 2
    - id: p2.17
      at: 4-a-change-too-large-to-send-in-one-call/1
      words: The limit on a change goes up to
      changed: 2
    - id: p2.18
      at: 4-a-change-too-large-to-send-in-one-call/2
      words: A change over 64 KiB is split at
      changed: 2
    - id: p2.19
      at: 4-a-change-too-large-to-send-in-one-call/3
      words: The answers combine as the parts of a
      changed: 2
    - id: p2.20
      at: 4-a-change-too-large-to-send-in-one-call/4
      words: No document may make more than 8 calls
      changed: 2
    - id: p2.21
      at: 4-a-change-too-large-to-send-in-one-call/5
      words: One file whose own change is over 64
      changed: 2
    - id: p2.22
      at: 4-a-change-too-large-to-send-in-one-call/6
      words: 'Rejected: sending only a summary of a large'
      changed: 2
    - id: p2.23
      at: 5-checking-documents-when-nothing-lands/1
      words: A round is also made once an hour
      changed: 2
    - id: p2.24
      at: 5-checking-documents-when-nothing-lands/2
      words: The first look after the harness starts makes
      changed: 2
    - id: p2.25
      at: 6-the-daily-pass-keeps-checking-when-its-writing-places-are-full/1
      words: When the upkeep conversation has no place left
      changed: 2
    - id: p2.26
      at: 6-the-daily-pass-keeps-checking-when-its-writing-places-are-full/2
      words: Checks, writing turns and readings have separate bounds.
      changed: 2
    - id: p2.27
      at: 6-the-daily-pass-keeps-checking-when-its-writing-places-are-full/3
      words: The weekly budget and its one-dollar floor for
      changed: 2
    - id: p2.28
      at: 7-what-status-says-about-checks-missed/1
      words: At the end of every round, the harness
      changed: 2
    - id: p2.29
      at: 7-what-status-says-about-checks-missed/2
      words: yoyo status and yoyo document due then show
      changed: 2
    - id: p2.30
      at: 7-what-status-says-about-checks-missed/3
      words: Times are in the operator's local time with
      changed: 2
evidence:
    - name: a round passes over a document found untrue
      passage: p2.4
      kind: check
      names: test
      test: TestADocumentFoundUntrueIsNotCheckedAgainByARound
    - name: a round passes over what a reading found untrue
      passage: p2.4
      kind: judgment
      names: behindAt in internal/doccheck/round.go leaves out a document whose FoundUntrue gives a finding from the daily reading. Look for a path that still sends it.
    - name: a check that sent nothing does not move the starting point
      passage: p2.5
      kind: check
      names: test
      test: TestADocumentRecordedAsTooLargeIsNotClearedByAStillTrueCheckOfALaterChangeAlone
    - name: what a round leaves to the daily pass
      passage: p2.16
      kind: judgment
      names: 'behindAt in internal/doccheck/round.go: a document whose last check was too large to send is returned for a later check, one too large even in parts only once its covered code or its own file changes, and one a sent check could not tell of only where its covered code changed since.'
    - name: a document needing nine calls is not sent
      passage: p2.20
      kind: check
      names: test
      test: TestADocumentNeedingNineCallsIsCannotTellWithNothingSpent
    - name: a later round checks it with a larger allowance
      passage: p2.20
      kind: check
      names: test
      test: TestADocumentWhoseChangeIsOver64KiBIsCheckedInPartsByALaterCheckAndCleared
    - name: the pass holds its checks to their own limit
      passage: p2.26
      kind: check
      names: test
      test: TestThePassHoldsItsChecksToTheirOwnBound
    - name: the pass holds its writing turns to their own limit
      passage: p2.26
      kind: check
      names: test
      test: TestThePassHoldsItsWritingTurnsToTheirOwnBound
    - name: one pass makes at most twenty readings
      passage: p2.26
      kind: check
      names: test
      test: TestOnePassReadsTwentyAndTheNextTheOneLeft
    - name: the pass runs on the standard model
      passage: p2.26
      kind: judgment
      names: 'documentUpkeepPass in internal/cli/docupkeep.go gives the pass one model for its checks and readings and for its writing turns: the one execution.model_kinds names cheaper.'
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-31T18:25:30.115785Z
    reason: Brings the design into line with main at 8f2e44e62. All three build pieces are on main, so it is marked built, and the piece on large changes (yoyodyne-crni9) no longer reads as not built. The daily pass has a third limit, 20 readings of how much is built, from the work that keeps a document's built mark right (yoyodyne-k48nt), and its checks run on the standard model. A document needing more than 8 calls is taken by a later round with up to 24, and a round also passes over a document the daily reading found untrue. After the review of the earlier version, it also says that a check that sent nothing does not move the point the next check starts from, and that only a cannot tell from a check that sent something is left to the daily pass.
    outcomes:
        - passage: p2.4
          outcome: already-true
          names: a round passes over a document found untrue, a round passes over what a reading found untrue
        - passage: p2.5
          outcome: already-true
          names: a check that sent nothing does not move the starting point
        - passage: p2.16
          outcome: already-true
          names: what a round leaves to the daily pass
        - passage: p2.20
          outcome: already-true
          names: a document needing nine calls is not sent, a later round checks it with a larger allowance
        - passage: p2.26
          outcome: already-true
          names: the pass holds its checks to their own limit, the pass holds its writing turns to their own limit, one pass makes at most twenty readings, the pass runs on the standard model
    impact:
        passages:
            - passage: p2.4
            - passage: p2.5
              answers:
                - item: yoyodyne-960bm
                  why: 'None of the four reasons applies: it is the work of publishing this same document, and this revision is the corrected text it exists to publish.'
            - passage: p2.16
            - passage: p2.20
              answers:
                - item: yoyodyne-l6y23
                  why: 'None of the four reasons applies: its notes ask for the large change limits here to be corrected to what the code does, and this does that. The documents it still has to revise keep every rule they rest on.'
            - passage: p2.26
              answers:
                - item: yoyodyne-0i1dw
                  why: 'None of the four reasons applies: it corrects ten other documents that contradict each other, and the pass''s limits do not change what any of them has to say or how it is written.'
                - item: yoyodyne-wk3ma.3
                  why: 'None of the four reasons applies: it brings the listed documents up to date. The passage now states the limits and the model the pass on main already uses, so nothing about how those documents are checked or written changes.'
                - item: yoyodyne-k6p43
                  why: 'None of the four reasons applies: its criteria are about what an owner sees and does on the document page. The readings this passage now counts already run on main, and no criterion rests on the limits or the model.'
        follows:
            - 'Nothing further has to be built: the code on main at 8f2e44e62 already does what the changed passages say.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-31T18:25:30.115785Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 417, for document-417.1 under the automatic approval policy
---
Part of: overview > documents > design-document-upkeep

## What this is for

The operator asked on December 2, 2026 that documents be kept checked against the code as it changes. On December 25, 28 landings changed code that documents cover. About 1,015 checks were owed: 94 were answered, 86 were recorded as too large to send, and about 835 were never asked. Over that week only 133 of the 225 documents that name covered code were checked at all after a landing. Only 10.80 dollars of the week's 190.76 dollar budget for document upkeep was spent, and one quick check costs under one cent. The limits that caused this were set in [the document upkeep design](design-document-upkeep.md), sections 4 and 5, so the fix is a ruling on that design. This document is that ruling (the item asking for it is yoyodyne-topm4).

It serves the goal of a traceable chain from the brief through goals, designs, work, code changes and verification. A document nobody checks after its code changes breaks that chain without anyone seeing it. It is held to the goal that the operator can see what the harness spends, and to the standing goals of plain language and near autonomy: nothing here asks the operator anything.

All three of its build pieces are on main. The ruling was read against the code at d2312867d on December 31, 2026, and points 1 and 3 again at 8f2e44e62 the same day.

## What the code did before this ruling (main at c781bb79)

- `CheckLanding` in `internal/doccheck/doccheck.go` checked each landing on its own. It walked the landing's changed files in order and checked each document covering one, until `MaxChecksPerLanding`, 12 calls, was reached. The questions about contradictions between documents (`contradiction.go`) counted against the same 12 calls. A merge-queue landing carried several changes and touched code that about 30 documents cover. Because documents were taken in the order of the changed files, the same documents were checked every time and the rest never were.
- Each check was handed only the change that one landing made. A document missed at one landing was never handed that change again.
- A change over 32 KiB (`MaxChangeBytes`) was not sent, and the document was recorded as cannot tell.
- The watch (`watch.go`) checked at most 5 landings found at one look (`MaxLandingsAtOnce`). It remembered in memory only the last commit it saw, so a harness that was down checked nothing that landed meanwhile. The fix for what a restart forgets was a separate item.
- The daily pass (`UpkeepPass.Run` in `upkeep.go`) settled at most 20 documents (`MaxDocumentsPerPass`). The 20 counted the checks and the writing turns together. When the architect's upkeep conversation had no place left for a waiting document, the pass stopped for the day, even for documents that needed only a check. On December 25 it handled 12 documents and stopped for that reason.
- Status said how many documents were due. It did not say how many checks were missed.

## The ruling

### 1. A round of checks at the newest commit, not a check for each landing

When the watch finds that the target branch has moved, it makes one round of checks at the commit the branch now stands at. It does not walk the landings one by one. In that round the harness:

- lists every document that is behind the code at that commit, from the map and the record of document checks (section 2 of the upkeep design);
- leaves out the document whose own revision landed in the change, as today;
- leaves out a document whose latest answer is untrue, or that the daily reading of how much is built found untrue, because the daily pass takes it straight to a writing turn (the 'Not asked again' rule);
- hands each document it checks the change to its covered paths since its last check: from the later of its header's `checked_at` and its latest recorded check that sent something, to the commit the round is at. A check that sent nothing does not move that starting point forward. The scheduled run and a person's check already work this way (section 4 of the upkeep design).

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

Documents whose last answer was cannot tell, from a check that sent something, and whose covered paths changed since, are behind like any other and are ordered the same way. One whose covered paths have not changed since is not checked again in a round. It is left to the daily pass, as today. A document too large to send is taken by a later round, after the others, as point 4 says. One too large even in parts waits until the code it covers, or its own file, changes.

### 4. A change too large to send in one call

- **The limit on a change goes up to 64 KiB,** the same as the scheduled run's limit. The lightest model's window holds a 64 KiB document part and a 64 KiB change with room to spare.
- **A change over 64 KiB is split at file boundaries** into parts of at most 64 KiB, at most four. Each part is one call, handed with the document, or with the document's part where the document is checked in parts. Each call is told which part of the change it holds, and that the other parts are checked on their own.
- **The answers combine** as the parts of a large document do today. One untrue makes the document untrue and the calls after it are not made. Any cannot tell makes it cannot tell. Only every call found still true makes it still true.
- **No document may make more than 8 calls** in an ordinary check, counting document parts times change parts. A document needing more is not sent. It is recorded as cannot tell, with that reason, and nothing is spent. A later round takes it with an allowance of up to 24 calls, as [checking documents too large to check](checking-documents-too-large-to-check.md) says. The daily pass does not split a change, so it leaves such a document to the rounds.
- **One file whose own change is over 64 KiB** is shown whole as it stands at the round's commit, where that is at most 64 KiB. Otherwise it is named as changed but too large to show, and the answer for that call can be at most cannot tell. The harness records such an answer as cannot tell even if the call said still true.

Rejected: sending only a summary of a large change, such as the list of changed files with their line counts, because the check could not tell what changed in them.

### 5. Checking documents when nothing lands

A round is also made once an hour when documents are behind the code with no check since they fell behind, and no round has run in that hour. It has the same limits and the same order. So the documents left over by busy hours are checked during quiet ones, and do not wait for the next day's pass.

The first look after the harness starts makes a round whenever documents are behind the code. A round works from the map and the record of document checks alone, so a restart loses nothing a round needs. The separate fix for what a restart forgets still matters, for the questions about contradictions that are asked for each landing.

### 6. The daily pass keeps checking when its writing places are full

- When the upkeep conversation has no place left for a waiting document, the pass stops starting writing turns. It goes on checking the documents that need review, and records their answers, up to its bound on checks. A document then found untrue stays as needs update for the next pass.
- **Checks, writing turns and readings have separate bounds.** The pass makes at most 40 calls for checks (`MaxChecksPerPass`), at most 20 writing turns (`MaxDocumentsPerPass`, now counting writing turns alone), and at most 20 readings of how much of a document is built (`MaxReadingsPerPass`), which [what is built and what is only wanted](what-is-built-and-what-is-wanted.md) rules on. All three are on the standard model. The checks in a round are on the lightest model, and the pass takes what those left unsettled. A check costs less than a writing turn, which writes a revision.
- The weekly budget and its one-dollar floor for each document still apply to writing turns. A check by the pass needs only that what is left covers what that document's last check cost.

### 7. What status says about checks missed

At the end of every round, the harness adds one line to its record of document checks. The line gives the round's commit and time, how many documents were behind, how many were checked, and how many were left over, with the reason for each: the round's limit, the reserve kept for the daily pass, the week's budget, or too large to send. This line records what happened. Nothing waits on it, so it is not a new list of waiting things under the rule on new waiting records.

`yoyo status` and `yoyo document due` then show one more line beside the counts they show today:

> document checks: 41 documents are behind the code with no check since their code changed, the oldest since Dec 24 09:12 PST; in the last 24 hours, 612 checks were made in 29 rounds, 37 documents were left for a later round because a round reached its limit, and 3 were too large to send

Times are in the operator's local time with the zone named. Where nothing was left over, the line says so in those words. Where a round's checks stopped for the budget or the reserve, the line says that and when the next week begins, as the budget's line already does.

## What this changes in the document upkeep design

This ruling replaces three things in [the document upkeep design](design-document-upkeep.md). It replaces 'handed the change that landing made to the covered paths only' in section 4. It replaces 'nothing tries to make up the missed checks at once' in section 4. And it replaces, in section 5's 'Its own limits', the rule that the pass stops for the day when its places are full.

## Who owns it, restarts, and records already in place

The rounds are the supervisor's document check resident, and they take no developer seat. A round that a restart stops leaves its documents behind the code, and the next round takes them, oldest first. Checks already recorded stay as they are. Documents left behind before this landed were behind the code, so the rounds after it took them, oldest first, within the limits and the budget. Nothing needed mending by hand.

## What is enforced in code

The round's limit, the separate allowance for contradiction questions, the reserve, the order, the limits of 8 and 24 calls for a document, and the pass's three bounds are all held in `internal/doccheck`. None of them is a project setting. They are bounds on spending, and the weekly budget is the setting the operator has.

## Alternatives rejected

- **Raising the limit for each landing and nothing else.** Documents would still be taken in the order of the changed files, and a document missed once would still never be handed the change it missed.
- **Checking every covered document at every landing.** Several landings close together would each pay for the same document, which this design pays for once.
- **Rounds on a timer alone.** That would delay every check by up to the timer's interval. Starting a round when the branch moves keeps checks quick when few documents are behind.
- **Leaving catching up to the daily pass.** It runs on the standard model and once a day, and it was built for writing turns. On December 25 it handled 12 documents.

## Build pieces

All three are on main.

1. **Rounds at the newest commit.** Built by yoyodyne-kd2h9 (`internal/doccheck/round.go`, `MaxChecksPerRound` 48, `MaxContradictionsPerLanding` 12). Covers points 1, 2, 3 and 5: one round at the branch's newest commit in place of one check for each landing, the change since each document's last check, the order, `MaxChecksPerRound` of 48, the separate 12 calls for contradiction questions, the quarter of the week's limit kept for the pass, the hourly round, and the round at start. Tests show that a document passed over by a full round is checked by the next one, against the change from both landings; that three landings found at one look cost one check for each document; that a contradiction question never takes a check's call; and that a round stops at the reserve.
2. **Large changes in parts.** Built by yoyodyne-crni9 (`internal/doccheck/changeparts.go`, `MaxChangeBytes` 64 KiB, `MaxChangeParts` 4, `MaxCallsPerDocument` 8). Covers point 4: the 64 KiB limit, splitting at file boundaries, the limit of 8 calls, the rule for one file too large, and how the answers combine. Tests show a change over 64 KiB checked in parts, one part untrue making the document untrue without the next call, a document needing nine calls recorded as cannot tell with nothing spent, and an answer of still true recorded as cannot tell where a file was too large to show.
3. **The daily pass and status.** Built by yoyodyne-4lm8y (`MaxChecksPerPass` 40 in `internal/doccheck/upkeep.go`, the round line in `internal/doccheck/roundline.go`). Covers points 6 and 7: the pass goes on checking when its writing places are full, its bounds on checks and writing turns, the round line in the record of document checks, and the line on `yoyo status` and `yoyo document due`. Tests show a pass with no place left that still checks the documents that need review and records their answers, and the status line's counts and local times worked out from a record of rounds.

The pass's third bound, on readings, is not a piece of this design. It came with the work that keeps a document's built mark right (yoyodyne-k48nt), in `internal/doccheck/reading.go`.

## What a reviewer can check

- No document behind the code is skipped by two rounds in a row while the round's limit, the reserve and the budget allow more calls.
- Each check is handed the change since that document's last check that sent something, never only the latest landing's change.
- Contradiction questions and checks against the code are counted against separate limits.
- The pass records checks after its writing places are full.
- The pass's checks, writing turns and readings are each counted against a limit of their own.
- Status names documents behind the code with no check since, the oldest of them in local time, and what was left over in the last 24 hours and why.