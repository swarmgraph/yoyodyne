# yoyodyne-ifd.429.14.5.3: the first part of the scheduler's tests moved out of internal/orchestrator

This continues
[what internal/orchestrator's test binary spends its time on](yoyodyne-ifd-429-12-orchestrator-binary-under-load.md),
which records the earlier groups of tests moved out of the package, and
[the first part of the merge queue's tests moved out](yoyodyne-ifd-429-14-5-2-merge-queue-tests-moved.md),
the group before this one. Files in the history folder are not edited, so this
group is recorded here. It is the eighth group, the scheduler's tests, and only
the first part of it: the whole group does not fit in one change.

## What the census found

On commit 61b710b1, `go run ./scripts/movetests` counted 2,620 tests in the
package, 1,206 of them reaching internals. The eight test files whose names
begin with `schedule` held 165 tests, and 130 of them could move:

| file | tests | reach internals | could move |
| --- | --- | --- | --- |
| `schedule_test.go` | 133 | 23 | 110 |
| `schedulecontinue_test.go` | 6 | 5 | 1 |
| `scheduleended_test.go` | 2 | 1 | 1 |
| `schedulefeedbackrepair_test.go` | 1 | 1 | 0 |
| `scheduleleftovers_test.go` | 1 | 0 | 1 |
| `schedulepriority_test.go` | 3 | 0 | 3 |
| `scheduleslots_test.go` | 11 | 0 | 11 |
| `schedulingwait_test.go` | 8 | 5 | 3 |

Moving all 130 writes 346 KB of new files, the fake scheduling harness exported
into `testharness` among them, past the 256 KB the review bound allows a
change. So this change moves what fits, and the rest of `schedule_test.go` is
left for a second change.

## What this change moved

It moved 81 tests into `internal/orchestrator/scheduletests`: every movable
test of the seven smaller files, 20 in all, and 61 of the 110 in
`schedule_test.go`, taken from the top of the file. They cover the scheduler
running several items at once, capacity, the intake hold, directives,
conversation and parked work, epics and their children, conflicts with runs in
flight, the reasons a pull keeps on an item, developer slots that prefer a
label, priority, a watching session, readings of the harness that fail, and the
first of the redeploy tests. Each keeps its name and its assertions, and no
wall-clock bound was added to any of them.

The fake scheduling harness, `scheduleHarness`, is exported into
`testharness/schedule.go` as `ScheduleHarness`, and stays in the package's own
test files too, for the tests that still use it there. Nine of its fields,
and four fields of three other fakes, would have collided with exported
methods of the same name, so they were renamed: for example `fire` is
`FireFunc`, `held` is `IntakeHold`, and `recordedDecisions.claimed` is
`ClaimedReruns`. The new `schedule_test.go` was split into three files,
`schedule_test.go`, `schedulewatching_test.go` and `scheduleredeploy_test.go`,
at its section headings, so that no new file is past the 64 KB a reviewer is
shown of one. The test that reads the developer-slot example in the scheduling
guide moved one folder deeper, so the relative path it reads changed with it.

Three movable tests that sit among helpers and tests that stay,
`TestAConversationsItemWhoseDesignLandedIsClosedOnThePullRatherThanPassedOver`,
`…WhileEverySlotIsHeld` and `…WhileIntakeIsHeld`, were left in place so that Git
draws every changed file in the package as removals alone; two section
headings left with nothing under them were removed for the same reason.

The new tests come to about 160 KB in nine files, the largest 51 KB, and the
helpers they added to `testharness` to about 56 KB in seven files.

## What is left

With this change applied to 61b710b1, the census counts 2,539 tests, 1,206 of
them reaching internals, so 1,333 can still move. Of the scheduler's, 49 are
left in `schedule_test.go`, about 120 KB of new files by the same measure: the
three above, and 46 from the redeploying section onwards, which cover the drain
bound, redeploying, readopting runs, recurring tasks fired
while a pass is held or draining, stopped work put to the development manager,
attempts that never became a run, and items the tree is not ready for. With the
harness already exported they fit in one more change, and that change also
unblocks `mergequeuedriver_test.go`, whose tests need the scheduler's harness.

The 35 scheduler tests that reach internals stay in the package; the census
with `-v` names what each one reaches.

## What the move did to the binaries

TIMING
