---
id: guarantee-migration-order
kind: design
title: 'Moving onto one owner for each guarantee: the order of migration and the items it rules'
supports:
    - v1-goals
built: partly built
parent: one-owner-for-each-guarantee
status: active
revision: 5
changed:
    action: amended
    by: architect
    at: 2026-12-31T20:21:19.286324Z
    reason: 'yoyodyne-06qzw: item 14 said the suite does not show that the operator''s pause stops every kind of paid call and that this waits on work not yet landed. That work (yoyodyne-aknuu) is on main, with three test files that show it. Item 14 now says what they show and the one part still missing, a run waiting while the pause cannot be read. Read at main aebc0c672 on December 31, 2026; no test was run. No item, order or ruling changes.'
approved:
    policy: approvals.designs
    revision: 5
    by: harness
    at: 2026-12-31T20:21:19.286324Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 456, for document-456.1 under the automatic approval policy
---
# Moving onto one owner for each guarantee: the order of migration and the items it rules

Part of: overview > checks > one-owner-for-each-guarantee

## What this is for

Serves the autonomy goal. [Guarantees the whole system relies on](one-owner-for-each-guarantee.md) names nine guarantees, the one component that owns each, and the checks in `make test` that keep code from going around them. This design is the order in which the existing code moves onto those components, one execution path at a time, and the tracked items that order rules. It was split out of that design on December 15, 2026, when the design outgrew the size its level may hold; the wording below is unchanged from it except where item 14 now names the suite's first tests. A guarantee's number here is its number in that design.

## The order of migration

Each step is an ordinary work item that leaves the factory running and moves one execution path or adds one component. The groups run in this order: storage and admission first, then checks, then one invocation policy, then bounded reads, then tests across component boundaries. Turning these into work items, and their order inside each group, is the development manager's. The Lead Product Manager sets the pull order.

The items keep the numbers they were first given, so work already citing an item stays right. The checks group was added later and is numbered 15 to 21, but it comes second.

What is built of each item was first read from the code at main 697f81f62 on November 22, 2026, in the architect's review of every design against the code, and is said after each item. Items 2, 12, 13, 14, 19, 20 and 21 were read again at main e2232e2b0 on December 30, 2026, and what item 14 says of the operator's pause was read once more at main aebc0c672 on December 31, 2026. The rest stand as first read. No test was run for any of these readings. Where an item says its status was not checked, nothing here claims it either way, and its build item reads the code first as before.

**Storage**

1. The run store refuses a stale whole save, and the four paths the review traced move onto narrow updates: merge queue retirement, transfer (which stops discarding the save's error), admission, and reconciliation's cleanup progress. This is yoyodyne-ifd.428.116 as written.
   Built.
2. Each other whole save outside the run store moves onto narrow updates, one execution path an item, shrinking the check's list. The paths are the pipeline's completion, each continuation path as it moves into `internal/continuation`, the carrying out of decisions, and triage.
   Partly built: the check is in place, in `internal/runstate/runrecordwriters_audit_test.go`, and fails both on a place that is not listed and on a listed place that no longer saves. Its list, which also holds item 3's places and the places that throw away a save's error, still has 161 entries. Nearly all are in `internal/orchestrator`; the rest are in `internal/runrecover` and in the test stores of `internal/orchestrator/testharness`.
   The check counts every whole save outside the run store. It does not tell whether the code saving holds the run's lease, which guarantee 1 allows. Decided: a listed save made while holding the run's lease is not a defect by being listed. The item that moves a path decides entry by entry, and moves the entry wherever a narrow update can replace it. If the only entries left are saves made while holding the lease and the test stores that stand in for the run store, the list is not deleted: it stays as the account of those saves, each with its reason, and a new entry is still refused.
3. Run state changes go through one function, with its check. It is built with the function that chooses where a run resumes (yoyodyne-ifd.428.99.6, and yoyodyne-0rm, which asks for the same).
   Partly built: the check is in place, as part of the same check and list as item 2, and refuses a new place outside `internal/runstate` that assigns a run's saved status or step. The one function was not built when this item was read.
4. The merge queue records, the list of stopped runs and triage decisions each refuse a stale whole save, one store an item.
   Status not checked in the review.

**Admission**

5. One reservation for every start, and making a run live requires it. This is yoyodyne-ifd.428.117 as written, covering every path in one item, because a path left outside it can still overrun the slots, and that is the defect.
   Built: making a run live goes through one reservation in the run store, and a save that would make a stopped run live without it is refused.
6. Permits for heavy checks are taken through the same reservation, under the same lock, as developer slots, kept as a separate count. This is the capacity part of checks.
   Not built: permits for heavy checks are still kept in their own record for the whole machine, under a lock of their own, in `internal/runstate`, as guarantee 3 allows until this item lands.

**Checks**

15. The runner in `internal/checks` becomes the only way a configured check is launched, with guarantee 9's check and its list of places still going around it. The check stages, with their continuation and recovery, move onto it first.
   Not built.
16. Each other path that runs checks moves onto the runner, one an item, shrinking the list: heavy checks, kept checks, landing checks, path checks, queued checks on the forge, the harness's check of its own build, and the repair of a forge check.
   Not built.
17. One plan decides which checks run, whether each is whole or narrowed, and whether it runs here or on the forge, with the reason for each. The selection policy of choosing checks by change and the switch of checks on CI are both read there. This repository's race check points 1 and 3 are built on it: its declaration of what counts as Go code changing, the narrowed race before review, and the four cases for what verifies the merge candidate, with what each case has to show and the local run where it is not shown.
   Not built as one plan. What narrows today is described in [the checks design's section on narrowing](checks-design.md#what-narrows-today).
18. What a result proves: the result record with the five things that make two runs the same run, written through one narrow update. It includes the rule that a revision none of whose checks ran is not integrated, and the report for a finish record that failed to save (yoyodyne-ifd.429.77).
   Not built.
19. When a result is kept or a check runs again: kept results, the single rerun of failures in untouched tests (the pieces of yoyodyne-ifd.429.87), reruns of a check stopped by its time limit, and keeping a result across commits by the analyser's answer, in shadow first. This repository's race check point 2 is to be built here: it needs the analyser of point 1.
   Partly built. The decision to run a failure in untouched tests once more is in `internal/checks/untouchedrerun.go`. Keeping a result across commits by the analyser's answer is not built, so race check point 2 is not built either. The build items read which of the rest is.
20. Time limits in one place: from launch, scaled for load, the stage limit as a numeric limit, and the stage limit back to 60 minutes once item 17's narrowed race check has landed (yoyodyne-g9g). The measured limits for heavy checks then apply on every path (yoyodyne-ifd.429.48).
   The stage limit is still 90 minutes in `.yoyodyne/config.yaml`. The Lead Product Manager has parked the item that lowers it until the records of runs show that the longest check stage fits well under 60 minutes. The status of the rest was not checked.
21. The recurring run on main, with its single rerun of the failing tests on the same commit and its warning or critical report, as this repository's race check point 4 says, run as a plan of the same runner.
   Built, except that it does not run from a plan, because item 17's plan is not built. The supervisor starts it, and the code is in `internal/maincheck`. The narrowing of point 4 is built too: `main_checks` in `.yoyodyne/config.yaml` names only `make race-macos`, and `main_forge_checks` has the harness read GitHub's race, test and vet results for main in place of running those checks here (yoyodyne-ifd.429.256 and yoyodyne-ifd.429.279).

**One invocation policy**

7. `internal/budget` and the budget for each message, with the conversation loop and every tool on it. This is yoyodyne-ifd.428.118 as written.
   Partly built. The build item reads which tools still keep a limit of their own.
8. The recovery budget's decisions move onto `internal/budget`, with a grant and an attempt counted in one unit. This takes in yoyodyne-ifd.428.86.
   Status not checked in the review.
9. The rule for cost evidence: adapters return the best result they have with any error, and `internal/cost` alone parses cost events and decides completeness. This is yoyodyne-ifd.428.121 as written.
   Built for cost: `internal/cost` parses cost events and decides whether a total is complete.
10. Retries in place, one boundary an item, decided by `internal/budget` inside each boundary's window.
   Status not checked in the review.

**Bounded reads**

11. The index of run records, written with every narrow update and read by the scheduler, the reservation, the read model and the health observation. This is the first half of yoyodyne-ifd.428.119, and it depends on item 1.
   Built.
12. Spend added up once for each completed stream, the spend query reading only its window, and one index for each dashboard reading. This is the second half of yoyodyne-ifd.428.119. Whether that item is built as one change or two is the development manager's.
   Partly built. The spend report keeps what each finished run's and conversation's stream spent, in `internal/runstate/streamspendindex.go`, and opens a stream's own kept file only where some of its spend falls inside the window asked for. Account choice does not use a kept total yet: it still adds up the week's spend from event logs, and its own item moves it (yoyodyne-ifd.428.126.11). Whether every section of a dashboard reading uses one index was not checked.
13. The tracker client: shared listings move from the scheduler into `internal/beads`, the status reading uses them once yoyodyne-ifd.432.46 has landed, and the check that nothing else runs the tracker's command goes in.
   Partly built. The client in `internal/beads` shares its recent answers between every harness process on the machine that reaches the same store (yoyodyne-p1oks), as [guarantee 7](one-owner-for-each-guarantee.md#7-the-tracker-is-reached-through-one-client) describes. The scheduler keeps a second layer of its own for one pull, which that section rules stays.
   The check that nothing outside the client runs the tracker's command is not built. The nearest thing to it, in `internal/beads/trackertest`, refuses only a test that makes a scratch tracker for itself. One place the check will have to account for is `internal/cli/setup.go`, which runs `bd init` itself when it sets a project up. The ruling in guarantee 7 on a tracker's optional abilities is not built either: `internal/orchestrator/cyclelistings.go` still tests for a second interface. Whether the status reading makes its listings only through the client was not checked.

**Tests across component boundaries**

14. A suite drives a completion, an admission, a reconciliation, a recovery start and a reservation race against one run in fixed orders, through the components' ways in only. It shows no field lost, no slot or permit taken twice, no check launched outside the runner, and no budget passed.
   Started by the December 15 failures (yoyodyne-06qzw): each of the seven fixes [the decision on those failures](../decisions/guarantees-checked-where-the-act-happens.md) names adds its reproduction, with controlled callbacks and two stores over one temporary folder, counting outside acts and repeated after a restart. Those seven are the first tests of this suite, not a suite beside it.
   Partly built: `internal/runstate/orderofevents_test.go` (yoyodyne-ifd.428.126.9) plays the five orders named above against one run, through the run store's exported ways in only, with two stores over one state folder, each outside act counted rather than taken, and the same acts played again from two fresh stores as after a restart. It shows that the run store refuses an act whose evidence changed after the caller read it, that no field is lost, that no slot is taken twice, and that no outside act is counted twice.
   All seven fixes have landed. Which of their reproductions have joined the suite, and which are still to join, is in that decision under its second proposal, and is not repeated here.
   The suite also shows that the operator's pause on spending stops a paid call as it is about to start, and that the call is made once the pause lifts (yoyodyne-aknuu). Three files named `orderofevents_pause_test.go` show it: the one in `internal/orchestrator` for a run's developer and reviewer; the one in `internal/doccheck` for a round of document checks and the daily documents pass; and the one in `internal/cli` for a single document check, the check of a whole epic, the judgment of whether an item joins an epic, and the reader of incoming messages. The last also shows each of its calls refused while the pause cannot be read.
   The suite does not yet show that no permit is taken twice, because permits for heavy checks are not yet in the same reservation (item 6). It does not show that no check is launched outside the runner, because the runner is not yet the only way a check is launched (item 15). It does not show a run waiting while the pause cannot be read, because that is not built: the decision says a run refused for the pause waits, but a run that cannot read the pause ends as failed. Those are added as the work they depend on lands.

Guarantee 6 moves by the build pieces of [follow-ups](follow-ups.md) and [fewer lifecycle states](fewer-lifecycle-states.md), in their order.

This order differs from the outside review's in three places. Item 3 goes with the function that chooses where a run resumes rather than first, because slice 5 of stopped run recovery rewrites the same code. Checks come second, at the operator's direction, because they are the largest lever on throughput and machine load. Item 18 writes results through guarantee 5's one update before item 9 settles cost evidence, because the step half of guarantee 5 needs only guarantee 1, which storage has already built.

## The items waiting on design

| Item | Built as |
| --- | --- |
| A run's record never overwritten by an older copy (yoyodyne-ifd.428.116) | the first item of guarantee 1, migration item 1, as written |
| One atomic reservation for every start (yoyodyne-ifd.428.117) | the first item of guarantee 3, migration item 5, as written |
| One budget for each paid message (yoyodyne-ifd.428.118) | the first item of guarantee 4, migration item 7, as written; its one central decision is `internal/budget` |
| Durable indexes for routine reads (yoyodyne-ifd.428.119) | the first items of guarantee 8, migration items 11 and 12; depends on yoyodyne-ifd.428.116; not one index with the tracker |
| A priced ending kept when later output is malformed (yoyodyne-ifd.428.121) | the first item of the cost half of guarantee 5, migration item 9, as written |
| The race check policy (yoyodyne-ifd.428.126.6.1.1) | ruled under guarantee 9; built in migration items 17, 19 and 21, measured by yoyodyne-ifd.428.126.6.2 |

Each of the first five is ruled by [the guarantees design](one-owner-for-each-guarantee.md), and its label saying it waits on design is to be lifted. The architect cannot change a label from her conversation until writing an item's design field from there (yoyodyne-2kr.6) is built, so the development manager lifts them.

## Alternatives rejected

- **Keeping the migration order inside the guarantees design.** That design was refused on December 15 for holding more than its level allows, and the order is the part that grows as items land.
- **Renumbering the migration items to put checks second.** Items already admitted cite the numbers, and the order is stated by the groups.
- **Moving every path at once.** The Lead Product Manager decided against a standalone rewrite when the orchestrator was split, and the same holds here: it would conflict with every priority-0 change in these files.

## What a reviewer can check

- A migration item moves one execution path or adds one component, and leaves the factory running.
- Each item shrinks the list of places still going around its component, and never adds to it.
- Item 14's suite holds the seven reproductions from the December 15 decision rather than a second suite beside it.
