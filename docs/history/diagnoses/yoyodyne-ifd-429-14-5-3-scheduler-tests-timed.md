# yoyodyne-ifd.429.14.5.3: what moving the scheduler's tests did to the binaries

This completes
[the first part of the scheduler's tests moved out of internal/orchestrator](yoyodyne-ifd-429-14-5-3-scheduler-tests-moved.md),
whose last section, "What the move did to the binaries", holds only the word
TIMING. That file was committed while the timings were still being taken, and a
file in the history folder is never edited, so the timings are recorded here.

## What the move did to the binaries

Timed side by side from 07:40 PST on 2026-12-19, with
`go test -trimpath -count=1 -timeout 43m`, one pass each, at a one-minute load
between 44 and 64: the commit before the change, and the change as it then
stood.

| tree | `internal/orchestrator` | `internal/orchestrator/scheduletests` |
| --- | --- | --- |
| before, 61b710b1 | passed, 1,490s (1,483s in the binary) | |
| after, this change | 1,487s (1,478s in the binary) | passed, 25s |

The after run failed two of the package's tests that read the tree rather than
the scheduler: the code map named the new helper file by a path its check could
not resolve, and the check that every place a run can end is listed found the
fake scheduling harness's `Complete` in `testharness`. Both were corrected in
the same change and pass on their own; neither failure is about time.

As with the earlier groups, one pass each at a load that moved is not evidence
of the size of the saving: the package's binary was 5 seconds shorter, well
inside what the load moves it by. What the move shows is the 81 tests passing
in a binary of their own in 25 seconds, beside the package rather than inside
it. An earlier pair of runs started at 07:29 PST was stopped at about eleven
minutes by a restart of the session hosting this run, and gave no timings.
