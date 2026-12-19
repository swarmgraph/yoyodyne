# yoyodyne-ifd.429.14.5.2: the first part of the merge queue's tests moved out of internal/orchestrator

This continues
[what internal/orchestrator's test binary spends its time on](yoyodyne-ifd-429-12-orchestrator-binary-under-load.md),
which records the earlier groups of tests moved out of the package. Files in the
history folder are not edited, so this group is recorded here rather than added
to that file. It is the seventh group, and the first part of item 2 of that
file's plan, the merge queue.

## What the census found

On commit 400b1f67, `go run ./scripts/movetests` counted 2,683 tests in the
package, 1,200 of them reaching internals. The 60 test files whose names begin
with `mergequeue` held 391 tests, and 226 of them could move. Taking each file's
size in proportion to its movable tests, they come to about 527 KB of new
files, twice the 256 KB the review bound allows a change, so the merge queue's
tests cannot be moved in one change.

## What this change moved

It moved 73 of them into `internal/orchestrator/mergequeuetests`: the movable
tests of the four files item 2 of the plan names, and of
`mergequeuerelease_test.go` and `mergequeuedrafts_test.go`, which were added
because they fitted. They cover the worker verifying a candidate, the promoter
landing it, a change handed back to its run, a stage another process cut short
taken up again, a candidate's pull request kept a draft until the harness merges
it, and an entry the queue released without landing. Each keeps its name and
its assertions, and no wall-clock bound was added to any of them.

| file | tests | moved | stay |
| --- | --- | --- | --- |
| `mergequeueworker_test.go` | 21 | 19 | 2 |
| `mergequeuerecovery_test.go` | 22 | 13 | 9 |
| `mergequeuepromotion_test.go` | 19 | 17 | 2 |
| `queuedchecks_test.go` | 12 | 0 | 12 |
| `mergequeuerelease_test.go` | 13 | 13 | 0 |
| `mergequeuedrafts_test.go` | 11 | 11 | 0 |

The 25 that stay reach `keptChangeCandidate`, `updatingQueuedHead`, `stopped`,
`mergeQueueHandbackMarker`, `continuableRepair`, `redLandingMarker`,
`keptQueueChecks`, `queueCheckStages`, the queue review's findings and summary
bounds, or the repair prompt. No exchange was needed: Git draws every one of
the five files' diffs as removals alone. `mergequeuerelease_test.go` and
`mergequeuedrafts_test.go` keep only helpers other tests in the package still
use. The new tests come to 139 KB in five files, the largest 35 KB, and the
helpers they added to `testharness` to about 70 KB. Exporting the recorded
run's `latest` would have collided with the run store's `Latest`, so it is
`LatestSaved` in `testharness`. `mergequeuedriver_test.go` was left out because
its tests need the scheduler's test harness, which is for the scheduler group
to export.

## What is left

On this change applied to main at 6d12cec8, the census counts 2,616 tests,
1,204 of them reaching internals, so 1,412 can still move; none of them is in
the six files above. Of those, 153 are in 42 other `mergequeue`
files, about 350 KB by the same estimate, and need at least two more changes of
this size.

## What the move did to the binaries

Timed side by side from 04:22 PST on 2026-12-19, with
`go test -trimpath -count=1 -timeout 43m`, one pass each, at a one-minute load
between 25 and 78: the commit before the change, and this change.

| tree | `internal/orchestrator` | `internal/orchestrator/mergequeuetests` |
| --- | --- | --- |
| before, 400b1f67 | passed, 2,161s (2,057s in the binary) | |
| after, this change | passed, 2,083s (1,978s in the binary) | passed, 105s |

As with the earlier groups, one pass each at a load that moved is not evidence
of the size of the saving: the package's binary was 79 seconds shorter after,
and the load rose past 70 in the last two minutes of the before run alone. Both
passed inside the 43-minute bound, the before run's whole command at 84 percent
of it, so at this load the package is still far from the measure of half. What
the move shows is the 73 tests passing in a binary of their own in under two
minutes, beside the package rather than inside it.
