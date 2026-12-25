# yoyodyne-aj78c: why the supervisor's forced-stop test failed on Linux

The supervisor's test that a forced stop also ends what the stopped process
started, `TestAStopThatForcesKillsAProcessIgnoringTheStopAndWhatItStarted` in
`internal/supervise`, was reported failing on GitHub's Linux test job "since
about November 22". This item (yoyodyne-aj78c) asked why it failed there and
passed on macOS, and for the cause to be fixed. All times are PST.

## The failing output

The one GitHub log of the failure that the harness kept is from the merge
queue's direct merge run (yoyodyne-ifd.429.242), at 13:33 on November 22:

```
--- FAIL: TestAStopThatForcesKillsAProcessIgnoringTheStopAndWhatItStarted (0.54s)
    forcedstop_unix_test.go:81: pid 138906 is still in the process table after the forced stop: {Exists:true Exited:true StartedAt:2026-11-22 21:31:16.74 +0000 UTC}
```

The process the test had forced to stop was dead (`Exited:true`) but had not
been collected by its parent, the test binary, so it was still in the process
table.

## Why Linux and not macOS

The process the test stops is the test binary started again, a Go program, so
it has several threads. When Linux kills such a process, the main thread can
become a zombie (state `Z` in `/proc/<pid>/stat`) while the other threads are
still ending. Until they have, the kernel will not hand the process to its
parent: `wait4` with `WNOHANG` answers 0, as if it were still running. macOS
marks a process exited only once all of it has gone, so there the first
`wait4` always collects it.

At the time, the forced stop's check that a process had gone
(`gone` in `internal/supervise/stop.go`) asked `wait4` once on seeing the
process exited, and reported it gone whatever the answer. On Linux that one
call could fall in the moment above. The process was then left as a zombie
that nothing would collect, and the test's check that it had left the process
table failed. So the fault was in the supervisor's forced stop, not in the
test: a real scheduler forced to stop would have been left the same way.

## The fixes, and that the failure stopped with them

Two changes on November 22 fixed it, both written by runs that met this
failure on GitHub while doing other work:

- The health-check change (yoyodyne-g2b3, commit 2dbc5313, on main by 17:33)
  made `gone` count a process as gone only once it has been collected
  (`collectExited` in `internal/supervise/reap_unix.go`), so a process the
  kernel will not hand over yet is asked about again at the next look.
- The log-read change (yoyodyne-ifd.428.134, commit c0d4b8cf, landed at 23:29)
  made `reap` keep asking for two seconds, and made the test wait until the
  process it started had moved into a group of its own before checking that.

Every recorded failure of this test ran on a commit from before both fixes:
the GitHub log above, and the one failure on the harness's own checks of main,
a first attempt of `make race` on this Mac at 16:55 on November 22 against
commit 0f300ccb, which passed when run again. The harness checked main 128
times from November 19 to December 24 and recorded no other failure of it, and
no later run record holds a GitHub log of it failing. The development manager's
report of December 19 repeated the November 22 reports rather than a new
failure.

## What this item changed

Nothing in the supervisor needed changing. The item asks for the test to pass
20 runs in a row on GitHub's Linux machines. A developer's sandbox has no
network and no Linux, so GitHub's race job now runs the test twenty times after
`make race`, which shows it on every change and keeps it shown. On this Mac,
`go test -trimpath -race -run
'^TestAStopThatForcesKillsAProcessIgnoringTheStopAndWhatItStarted$' -count=20
./internal/supervise` passed all twenty runs.
