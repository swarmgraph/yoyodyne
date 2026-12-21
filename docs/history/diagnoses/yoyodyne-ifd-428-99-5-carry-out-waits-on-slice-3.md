# yoyodyne-ifd.428.99.5: why slice 4 of stopped-run recovery cannot be built yet

Slice 4 of stopped-run recovery asks that every decision the development
manager records on a stop ends in exactly one of three ways: carried out and
checked, refused with the reason written on her list, or unknown with a wait
that keeps the stop listed. It is built against step 4 of
[the stopped runs design](../../designs/stopped-runs-design.md#7-step-4-carrying-out-the-decision),
read at main 752d98b2. This records what the code already does, what it does
not, and what has to land first.

## What step 4 asks for

Step 4 has one carrier. A decision on the list is carried out through the
recovery tool, `run.recover`, and nothing else: the request is written on the
run record under the run's lease before the act and its result after, a repeat
of the same request returns the recorded result, and an applied result is
checked with `run.verify`. That needs two things the code does not have yet:

- **The decision has to be on the run record.** Today a decision about a stop is
  written to the docket's decision log and the item's triage record
  (`internal/runstate/triagedecision.go`), and the carry-out reads it from there
  (`internal/orchestrator/carryout.go`, `read`). Slice 3, part 2a
  (yoyodyne-ifd.428.99.4.1.1, closed) added one recording function and one
  reading function for decisions on the run record. Nothing writes through the
  first yet, and the carry-out does not read through the second.
- **`run.recover` has to carry repair and rerun.** `internal/runrecover/recover.go`
  carries continue, finish the merge, a dependency wait, a hold and release,
  and refuses repair and rerun as not yet built. The carry-out of repairs and
  reruns runs its own path in `internal/orchestrator/carryout.go`, beside the
  recovery tool, which is the second carrier the design rejects.

## Which work moves those

All four are open or in progress at the base, and each changes the same files
this slice would:

1. Part 2b (yoyodyne-ifd.428.99.4.1.2, in progress): the carry-out, re-run
   claims, replaced reruns and repair continuation read decisions through the
   one reading function.
2. Part 2c (yoyodyne-ifd.428.99.4.1.3): holds, the read model, the backlog and
   closing list entries read through it.
3. Part 2d (yoyodyne-ifd.428.99.4.1.4): every writer records decisions through
   the recording function.
4. Part 2e (yoyodyne-ifd.428.99.4.1.5), after 2d: the recovery tool's decisions
   go through the same check and recording function.

Building slice 4 before them would either write the act's record into the old
logs, which part 2d retires, or carry repair and rerun through `run.recover`
before the decisions it answers are on the run record. Either is the second
account the design's rejected list names, and either collides with a run
already working on part 2b in `carryout.go`.

Step 4 also turns the hold into a wait that keeps the stop listed, which is
piece 4 of [fewer lifecycle states](../../designs/fewer-lifecycle-states.md).
`run.recover` still records an unresolved hold today (`recover.go`, the hold
action).

## What is already true

Several of the live cases on the item are answered by work that has landed
since they were noted. These are read from the code and its tests, not checked
against the machine's records:

- **A refusal whose cause cannot change is recorded once and not tried again.**
  `PermanentCarryOutError` in `internal/orchestrator/carryoutcause.go` covers
  a closed item, a run with no record, a decision that no longer applies, a gone
  branch or checkout, a moved head, an unmakeable publication, and the rest of
  the table in [causes and refusals](../../guides/run-stops/causes-and-refusals.md#decisions-the-harness-refuses-to-carry-out).
  `TestAPermanentRepairRefusalIsRecordedOnceAndNeverRetried` holds it. The
  repeated refusals of decisions on closed items noted on November 9 are this
  case.
- **A repair on a run whose merge the forge dropped is carried out by bringing
  the kept change up to date, or refused as `merge-dropped`.** That is the MCP
  piece 2 case of November 8.
- **A decision no pass has attempted within a poll interval is written onto the
  item as unattempted, with why** (`CarryOut.RecordUnattempted`,
  `TestADecisionNoPassAttemptedIsWrittenOntoTheItemWithWhy`).

## What is still not true

- Carrying out a decision is not recorded on the run before the act and read
  back after, under the lease, and no carry-out is checked with `run.verify`.
- No carry-out ends as unknown: a write that cannot be read back is a harness
  refusal and is tried again.
- The list does not show a decision as being carried out while it is.
- No health observation reports a decision that ended none of the three ways.
- A refusal caused only by a passing tracker failure is retried at the paced
  interval without a bound, rather than a bounded number of times and then
  refused.
- A decision the harness can tell will be refused is not refused when it is
  recorded.
- A stop decision on a run with a live worker, and a wait renewed before the
  earlier wait runs out, have no test against the three endings.

## What releases the item

Part 2e (yoyodyne-ifd.428.99.4.1.5) landing, which needs 2b, 2c and 2d first.
Once it has, the remaining work is roughly the step 4 carrier and the three
endings, and is likely past the 1,200 changed lines a work item should hold. It
would split naturally into: the record of the act before and after, with
`run.verify` and the unknown ending; refusing at the moment of recording what
is certain to be refused, and bounding retries of passing failures; and the
health observation that reports a decision with no ending, with the list
showing a decision being carried out.
