# yoyodyne-ifd.428.99.6.1: the harness's own acts on a stop wait on the test of when the development manager is unavailable

The harness's own bounded acts on a stopped run (yoyodyne-ifd.428.99.6.1) are
piece 5 of [the stopped runs design](../../designs/stopped-runs-design.md) and
piece 7 of [forward progress](../../designs/forward-progress.md). Every one of
them is allowed only "while the development manager is unavailable by forward
progress's test", and the item's fourth done-condition is that the harness takes
none of them while she is available. That test is piece 6 of forward progress,
and it is not built.

## What was read, on December 23, 2026

Main at 26e8f856d, read at 06:24 PST.

- **The test of unavailability does not exist.** Forward progress, point 4,
  says she is unavailable while her scheduled pass has not completed for twice
  its interval and at least one hour, or every provider endpoint her
  conversation may use is unusable, or her last three scheduled passes each
  ended without completing; available again when a pass completes; and that
  whether, since when and why is shown on `yoyo status` and the dashboard for
  each management role. Nothing in `internal/` works out any of this for a
  management role. The nearest code is the program managers' staleness
  (`readCompletedPasses` in `internal/readmodel/programmanagers.go`), which
  covers only the first of the three conditions, for program manager instances,
  and the trigger's last completed pass (`lastCompletedPass` in
  `internal/orchestrator/passskip.go`). Forward progress's own build list says
  piece 7 depends on piece 6 and that piece 6 is not built.
- **No work item covers piece 6.** The tracker export carries no item, open or
  closed, for working out when a management role is unavailable. This item names
  slice 4 (yoyodyne-ifd.428.99.5) and the four-part comparison of failures
  (yoyodyne-ifd.428.99.5.1) as what must land first; both are closed and on
  main. It does not name piece 6.
- **What is on main that this item would use.** The recovery tool refuses every
  caller but the development manager (`Recoverer.RecoverFor`,
  `internal/runrecover/recover.go`, the `RefusedNoGrant` refusal), so it needs to
  accept the harness as the one acting. Two stops are compared by their four
  parts (`runstate.SameFailure`, `internal/runstate/runstop.go`), but nothing
  yet finds the same failure on two or more items. The one resume function is
  `resumable` in `internal/orchestrator/resumable.go`.
  `execution.harness_recovery_per_hour` is not in the configuration schema.
- **Releasing what a finished run holds.** The item's first done-condition lists
  it as one of the harness's acts. Forward progress, under "Where the code and
  the points above differ", says a finished run holds no developer slot and no
  file reservation, that the claim left is the item itself, and that piece 7
  therefore builds no release act; the recovery tool part's rule 11 refuses
  release for the same reason. The item and the design disagree here, and the
  run that builds this should follow the design or ask the architect.

## Why it was not built here

Building the acts without the test would either let the harness act while she
is available, which the item's fourth done-condition forbids, or put a test of
its own inside this change. Piece 6 is a part of its own: three conditions read
from pass records and provider endpoint state, for every management role, shown
on status and the dashboard. With it, this change would be well past the 1,200
changed lines at which the operating rules split work, and the item's own
estimate of 500 to 800 lines is for piece 7 alone.

This item can be built once piece 6 of forward progress, when a management role
counts as unavailable, is on main.
