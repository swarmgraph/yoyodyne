# yoyodyne-ifd.429.14.5.5: the second part of the merge queue's tests moved out of internal/orchestrator

This continues
[the first part of the merge queue's tests moved out](yoyodyne-ifd-429-14-5-2-merge-queue-tests-moved.md)
and [the first part of the scheduler's tests moved out](yoyodyne-ifd-429-14-5-3-scheduler-tests-moved.md),
which exported the scheduler's test harness that the merge queue's driver tests
need. Files in the history folder are not edited, so this group is recorded
here.

## What the census found

On commit d1731869, `go run ./scripts/movetests` counted 2,674 tests in the
package, 1,290 of them reaching internals. Forty-six files whose names begin
with `mergequeue` held tests that could move, 161 of them. The first half of
those files by name, 23 files from `mergequeueadmission_test.go` to
`mergequeuehandoff_test.go`, held 90. Moving all 90 would have written about
226 KB of new files, past the 200 KB this piece was to stop at, so it stops at
a file boundary three files short: `mergequeuegithubwait_test.go`,
`mergequeuehandbyhand_test.go` and `mergequeuehandoff_test.go`, with 16 movable
tests between them, are left for the third part. Six other files in the same
range of names hold no test that can move:
`mergequeuecandidatereview_test.go`, `mergequeuecatchupstatus_test.go`,
`mergequeueconflictturn_test.go`, `mergequeuedocumentturn_test.go`,
`mergequeuefailedcheck_test.go` and `mergequeueforgechecks_test.go`.

## What this change moved

It moved 74 tests from 20 files into `internal/orchestrator/mergequeuetests`.
Each keeps its name and its assertions, and no wall-clock bound was added to
any of them.

| file | tests | moved | stay |
| --- | --- | --- | --- |
| `mergequeueadmission_test.go` | 7 | 6 | 1 |
| `mergequeueahead_test.go` | 8 | 7 | 1 |
| `mergequeueblocked_test.go` | 2 | 1 | 1 |
| `mergequeuecatchup_test.go` | 8 | 5 | 3 |
| `mergequeuecheckout_test.go` | 1 | 1 | 0 |
| `mergequeuecheckrerun_test.go` | 5 | 5 | 0 |
| `mergequeuecheckstart_test.go` | 7 | 3 | 4 |
| `mergequeuecodebatch_test.go` | 3 | 1 | 2 |
| `mergequeueconfirm_test.go` | 4 | 2 | 2 |
| `mergequeueconfirmfetch_test.go` | 1 | 1 | 0 |
| `mergequeueconflicts_test.go` | 4 | 2 | 2 |
| `mergequeueconflictwait_test.go` | 6 | 1 | 5 |
| `mergequeuedeclared_test.go` | 5 | 3 | 2 |
| `mergequeuedirectmerge_test.go` | 10 | 8 | 2 |
| `mergequeuedocumentbatch_test.go` | 12 | 2 | 10 |
| `mergequeuedriver_test.go` | 15 | 15 | 0 |
| `mergequeueforgefailure_test.go` | 2 | 1 | 1 |
| `mergequeueforgeredbase_test.go` | 2 | 1 | 1 |
| `mergequeueforgererun_test.go` | 5 | 5 | 0 |
| `mergequeueforgewait_test.go` | 5 | 4 | 1 |

The 38 that stay reach something unexported: the queue's order and its
`next`, `choose` and `heldFor`, `handBackConflicts`, the catch-up's
`catchUpNotTakenUp`, `owedUpdateContinuation` and `catchUpRefusal`, the
outside-failure wording, `landedWithSentence`, `confirmMergeCommit`,
`pullRequestNumber`, `raceOwed`, `mergeQueueStandsIn`, `judgeForgeLog`,
`requiredFailure`, `environmentalStop`, the document candidate's pull request
title and split, or the reviewer for a change. `go run ./scripts/movetests -v`
names each.

The scheduler's harness was already exported, so the move was given the same
names the scheduler group chose for its renamed fields (`FireFunc`,
`IntakeHold`, `AuditFunc` and the rest), and one field of a merge-queue clock,
`gitHubWaitClock.now`, became `At`. Three things the tool did not do were done
by hand: a test type embedding a harness type kept the old lower-case field
name in two places, a driver test called the recorded run's `latest`, which is
`LatestSaved` in the harness, and the harness's reader of recorded GitHub
replies now climbs two folders rather than one, because its callers run one
folder deeper. Git draws every changed file in the package as removals alone,
and every changed harness file as additions alone. The new tests come to
159 KB in 20 files, the largest 29 KB, and the helpers they added to
`testharness` to about 35 KB.

## What is left

With this change applied to d1731869, the census counts 2,600 tests, 1,290 of
them reaching internals. Of the merge queue's, 87 movable tests are left in 26
files, from `mergequeuegithubwait_test.go` to `mergequeuezerobudget_test.go`,
for the third part.

## What the move did to the binaries

Timed one after the other from 23:20 PST on 2026-12-24, with
`go test -trimpath -count=1`, one pass each, at a one-minute load between 15
and 36. The whole `internal/orchestrator` package was not timed: one pass of it
takes over half an hour, longer than one command may run in a developer run, so
what was timed is the 74 moved tests themselves, before in the package and
after in their new one, and the new package whole.

| tree | the 74 tests in `internal/orchestrator` | `internal/orchestrator/mergequeuetests` |
| --- | --- | --- |
| before, d1731869 | passed, 39.2s in the binary (48s with the build) | passed, 29.0s, 73 tests |
| after, this change | none left to run | passed, 63.6s, 147 tests |

One pass each at a load that moved is not evidence of the size of the saving.
What it shows is that the 74 tests take about 35 to 40 seconds of the
package's binary, and that they pass in a binary of their own, beside the
package rather than inside it. The new package also passed under the race
detector, in 208 seconds.
