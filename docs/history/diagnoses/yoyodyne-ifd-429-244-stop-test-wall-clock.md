# yoyodyne-ifd.429.244: the stop test timed the whole run against 30 seconds, and a loaded race binary spends that before the stop is reached

`TestAStopCutsALongDeveloperAttemptShortAtItsBound` in `internal/orchestrator`
failed `make race` in the checks run on main at 12:42 PST on November 19, on
commit `0b641fc8`. The last commit those checks passed on, `e4c9aa75`, did not
contain the test.

**It failed only under load, and the change that brought it in was the test's
own.** The test landed on main at 21:01 PST on November 18, in the merge of the
change that makes a recorded stop take effect promptly
(`yoyodyne-ifd.429.156`, merge `049769b4`), and the first scheduled run on main
that contained it was the one that failed. No later change to the code it
tests is involved.

## What the test checked, and why that failed under load

As it landed, the test measured the whole of `pipeline.Run` and failed when it
took more than 30 seconds:

```go
started := time.Now()
outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
if elapsed := time.Since(started); elapsed > 30*time.Second {
	t.Fatalf("the run took %s, want the stop to have cut the attempt short", elapsed)
}
```

The developer attempt it stands in for waits up to a minute unless the stop cuts
it short, so the 30 seconds was meant to tell a cut attempt from a full one. But
the whole run also creates a worktree, runs Git, and saves the run record
several times, all under the race detector, in a package whose race binary
already runs close to its time limit when the machine is busy
(`yoyodyne-ifd.429.14`). On the scheduled run, that setup alone can spend tens
of seconds, so a run whose attempt the stop cut short in milliseconds could
still be reported as not cut short. The code under test was right; the test
measured the wrong thing.

## The fix, already on main

The change that has a decided repair, a continuation or a resumed merge take
the first free developer slot (`yoyodyne-ifd.428.185`, commit `1029312c`,
landed at 07:36 PST on November 22) replaced the 30-second check. The stand-in
developer attempt now records whether it ran its whole minute, and the test
fails only if it did:

```go
if ranOut.Load() {
	t.Fatalf("the developer attempt ran its whole minute (the run took %s), want the stop to have cut it short", time.Since(started))
}
```

So the test still checks what its name says, a stop cutting a long attempt
short, but reads it from the attempt itself rather than from the run's setup
time. If the stop did not cut the attempt short, the attempt runs its minute
and the test fails, as before.

The reports that the test fails under load, filed on November 21 and 22 by the
developer of `yoyodyne-ifd.428.188` and by the harness, came before that fix
landed.

## What was run to confirm it

On main at `a5a61bc0` (December 18), with the test binary built once with
`go test -trimpath -race -c ./internal/orchestrator`:

- the test alone, 20 times in a row (`-test.count=20`): 20 passes, each
  between 0.51 and 0.63 seconds;
- eight copies of the binary at once, each running the test 10 times, beside
  one busy loop per processor core, each ending by itself after four minutes:
  80 passes, no failures.

Nothing in the code or the test needed changing for this item.
