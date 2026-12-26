---
id: how-often-the-factory-moves-onto-a-new-build
kind: decision
title: 'How often the factory moves onto a new build: a landing is built when a move would stop no run, and at most one move a day stops one'
covers:
    - internal/supervise/rebuild.go
    - internal/runstate/buildmoves.go
    - internal/runstate/supervision.go
    - internal/readmodel/services.go
    - internal/health/observe.go
checked_at: 41424b1de5396ad14cfec1a19ef4f17ae858f2a0
built: built
parent: supervisor
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-26T06:20:39.110525Z
    reason: 'Document tree piece 10 (yoyodyne-wk3ma.3''s list): at main 960ac65b both build pieces have landed, the rebuilder waiting (yoyodyne-mxrmd) and the line saying why (yoyodyne-u5k51), but the decision still said proposed. Marks it built, adds the fourth reason the code keeps a landing unbuilt (the day could not be read), adds the files that show the line to what it covers, and records what was checked. No rule changes.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-26T06:20:39.110525Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7195, for document-7195.1 under the automatic approval policy
---
Part of: overview > supervisor

## The question

By 07:07 PST on December 25, 2026, twelve moves onto a new build had held new work back for 117 minutes, against the 30 minutes a day the factory health check allows (`runstate.BuildMoveBudget`). It was 56 minutes on December 19 and 69 on December 24. The fixes from the earlier ruling in [management and supervision](../designs/management-and-supervision.md#process-residency-and-the-service-shape) made each move cheaper. None of them touched how often moves happen, and that design said moves were no longer limited in number. This record answers yoyodyne-hax4r: why moves happen so often, and what keeps the day within 30 minutes.

## Why moves happen so often

At commit c6ffe54d, the supervisor's rebuilder (`internal/supervise/rebuild.go`) checks every 30 seconds where the checkout's branch stands. It builds the binary again whenever a landing touched `cmd`, `internal`, `go.mod` or `go.sum`. Each build is a move of every part. On December 25 the merge queue landed eleven such changes between 00:26 and 06:49 PST, one every 30 to 60 minutes. The move at 00:05 PST took up a landing from the evening before. So there is **one move for every landing that touches the code**, and a productive day has more moves.

The cost of a move depends on whether it stops a developer run:

- six moves stopped a run for the restart (03:17, 04:18, 04:54, 05:54, 06:26 and 06:50 PST). They held 14 to 18 minutes each except the one at 04:18, which held 5, and 82 minutes together;
- six moves stopped no run, and held 35 minutes together. Five of them held 1 to 9 minutes each. The one at 00:05 PST held 15 minutes, and its record does not say what began the hold.

## The decision

A landing is no longer built the moment it lands. The rebuilder still checks every 30 seconds, and the parts still all move onto one build together, as the operating rule requires. What changes is when the rebuilder builds.

1. **Built at once when the move would stop no run.** Where a landing touching the code waits to be built, the rebuilder builds it at the first check at which no developer run is counted against a developer slot. A run waiting for the forge's checks, or waiting in the merge queue, is not counted, as the factory health check already reads it. At that check, the day's held time so far plus 5 minutes must also be no more than 30 minutes. Most moves of this kind held a few minutes on December 25.
2. **A move that would stop a run is allowed at most about once a day.** Where runs are counted against slots, the rebuilder builds only while the day's held time so far plus 20 minutes is no more than 30 minutes. That is the 15-minute limit on winding down plus the restart. In practice it allows one such move, early in the day, and none after the day passes 10 minutes.
3. **Otherwise the landing waits.** It is built at the first check at which point 1 or point 2 allows it. A new day starts at midnight in the operator's local time, so the factory runs at most about a day behind the target branch, and usually much less, because moments when no run is counted come often. Newer landings join the one waiting; the build is always of the branch as it stands when it is built. Where the runs counted or the day's held time cannot be read, the rebuilder does not build either, and says that this is why: building without knowing could spend the day twice.
4. **The wait is visible.** While a landing waits to be built, `yoyo status` and the factory health check say so in one line: the newest landing waiting, since when, and why, such as "it waits for a moment when no developer run is going, because 1 developer run is going and a move that stops one is allowed 20 minutes; today's moves onto a new build have held work back for 22 of 30 minutes". The rebuilder's own standing, which the maintenance pass record shows, says the same line without how long ago.
5. **Nothing else changes.** Parts 1 to 8 of the earlier ruling stand: every part moves onto the newest build together, a due move waits out a running queue check, a move never ends a run, and each move's held time is counted as part 7 says. A build installed by other means than the rebuilder, such as `make build` run by a person, is taken up as before; this decision limits only what the product builds by itself.

This replaces the sentence in management and supervision that moves are no longer limited in number. That design has been revised to point here.

## Rejected

- **Another fix to the cost of each move.** Parts 7 and 8 already took that route, and the held time rose anyway, because the number of moves grows with the number of landings.
- **A least time between moves for every part.** It was rejected before because the scheduler was left on an old build while other parts moved. Limiting the build instead keeps every part on one build, since nothing new is installed to move onto.
- **Building after a fixed number of landings.** A quiet day would leave the factory on an old build for hours, and a busy day would still move often.
- **Building at once for urgent fixes.** The rebuilder cannot tell reliably from a commit whether it is urgent. Moments when no run is counted come often enough that a fix rarely waits long.
- **Raising the 30 minutes a day.** It would hide the cost rather than reduce it. Every minute held with ready work and a free slot counts against the internal week's bar that no hour passes with ready work waiting and a developer slot idle.

## What kind of constraint each limit is

The 30 minutes, the 5 and the 20 are held in code beside `runstate.BuildMoveBudget`, as `BuildMoveStoppingNoRun` and `BuildMoveStoppingARun`, not project settings. They are engineering limits on throughput, not safety boundaries.

## Build pieces

1. **The rebuilder waits as points 1 to 3 say** (about 400 to 550 changed lines). In `internal/supervise/rebuild.go`, before building, the rebuilder reads the runs counted against developer slots and the day's held time from `internal/runstate/buildmoves.go`. It builds only where point 1 or 2 allows. Tests: a landing with no run counted is built at the next check; a landing while a run is counted is built at the next check once the day's total is 0, and not while it is 12; a landing waiting at 23:50 is built after midnight; newer landings join one build.
2. **The wait is said** (about 200 to 300 changed lines). The rebuilder's standing and the line on `yoyo status` and the factory health check, as point 4 says, with tests of each of the reasons a landing waits.

## What is built

Checked against main at commit 960ac65b on December 25, 2026. Both pieces are built.

- Piece 1 landed as part 9 of the build moves work (yoyodyne-mxrmd). `BuildMoveDay.Wait` in `internal/runstate/buildmoves.go` answers points 1 to 3 from the runs counted and the day's held time, and the rebuilder in `internal/supervise/rebuild.go` builds only where it answers that a build may happen now. Where reading the day fails, the rebuilder keeps the landing with the reason that the day could not be read.
- Piece 2 landed as part 10 (yoyodyne-u5k51). The rebuilder records the newest landing kept, since when and why as `runstate.KeptLanding`. The supervisor carries it on its record in `internal/runstate/supervision.go`, and `yoyo status` (through `internal/readmodel/services.go`) and the factory health check (`internal/health/observe.go`) say it in one line. A newer landing joins the one kept without starting the wait again.

## A reviewer can check

- a landing touching the code while no developer run is counted is built within one check, and every part moves onto it together;
- a landing while runs are counted is built only while the day's held time is at most 10 minutes, and otherwise waits for a moment when no run is counted or for the next day;
- a landing is not built while the runs counted or the day's held time cannot be read, and the line says so;
- a day with twenty landings touching the code holds new work back for moves no more than about 30 minutes;
- while a landing waits, status and the health check name the newest landing waiting, since when, and why.