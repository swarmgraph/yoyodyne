---
id: checks-and-review-limits
kind: guide
title: Checks and review limits
covers:
    - internal/execution/process.go
    - internal/orchestrator/reviewbound.go
    - internal/orchestrator/checkstagecontinue.go
    - internal/orchestrator/pipeline.go
checked_at: 4dd2b31eb848b69c646f37762b11463c2cf074ac
built: built
parent: developer-runs
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2027-01-01T06:49:50.668988Z
    reason: 'Brings the guide into line with the code and with the runs and where-checks-run guides: time waiting for a heavy check''s place is not counted against the stage''s bound, and a check stopped at its own limit clears only the record that the whole set passed, while checks already passed on the same candidate keep their results.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2027-01-01T06:49:50.668988Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 181, for document-181.1 under the automatic approval policy
---
# Checks and review limits

Part of: overview > developer-runs

This guide is for the operator. It answers what the harness does when a run's output is larger than it keeps, when a change is too large for the reviewer to be shown whole, and when a run's checks take longer than they may — how each limit is measured, what a run that meets one comes to, what the harness carries on by itself and what goes to the development manager — and where the whole test suite runs: once on the merge candidate, and once per landing. It also says how a check that failed because the machine could not start a program is told from one the change failed, and how many processes one run may hold before the harness stops its largest command. The first section's "those two" bounds are the stall and total-time bounds in [when a provider stalls or runs out of budget](when-a-provider-stalls.md).

## When a run says more than the harness keeps

There is a third bound beside those two, and it is not a deadline: how much of a
process's output the harness holds in memory. It is 8 MiB, and what it bounds is
the copy — never the process, and never the run. A run that bursts its output
diagnosing something is a run doing its work, and a parity harness that diffs
execution traces is exactly that workload.

Output past the bound is truncated with a marker, and the process carries on to
its own end:

```text
[output truncated at 8388608 bytes; the whole of it is in the event log of <run-id>…]
```

The marker follows the rule a cut Slack message already follows: it names the
durable record holding the whole, so nobody reads a cut copy as everything the
process said. For a check and for a provider invocation that record is the run's
own event log, because every line goes into it on the way past — the retained
copy is the diagnostic beside it rather than the original. A command that keeps
no such record says the rest was not retained instead, in those words, rather
than sending you after a file nobody wrote.

The truncation is said out loud in the same event stream `yoyo status --follow`
follows, and it is on the result the record keeps, so it is visible both to
somebody watching and to somebody reading back months later.

This used to end the run. The output bound was a read error, so a verbose run
failed with its provider's own result event never parsed — no cost recorded, no
verdict, and a claimed work item left sitting behind a process that was not
coming back. One run died that way, with zero dollars
recorded and six hours of silence after it. Keeping traces in files was the
workaround; nothing needs it now.

### One line that is too long

There is a second bound underneath that one: how much of a single line the
harness holds, which is 1 MiB. It exists because output is read a line at a time
and a line has to be complete before anything can be done with it, and it is hit
by different output than the 8 MiB total — a provider stream puts one tool result
on one line, so a single large file read can reach it while the invocation as a
whole is nowhere near verbose.

It follows the same rule. The line is cut and the rest is drained so the
process is never blocked writing it. Of standard error, the last 2560 bytes
are also kept, redacted, in the process result, so a failed session's finding
can say how its error ended. The cut line ends with a marker:

```text
…[line truncated at 1048576 bytes; 3407872 further bytes omitted from this line]
```

The marker names no record holding the whole line. Unlike the 8 MiB bound,
which cuts a copy while every line still reaches the event log, this one drops
what it cuts, apart from that kept ending of standard error. What follows the long line
is read normally.

For a provider stream a cut line is no longer an envelope, so nothing is read off
it: it is recorded as a `truncated_stream_line` anomaly in the run's event log
and the stream carries on to its own result. A stream the harness genuinely
cannot read still fails the run with a decode error, which is why the runner
marks the line rather than leaving that to be guessed from the failure. If the
line that was cut happened to be the invocation's terminal, the invocation ends
without one and is answered the way any other lost terminal is — the anomaly in
the log is what says why it is missing.

A line that arrived whole and still cannot be decoded is kept in the event log
too, as an `undecodable_stream_line` anomaly giving its position in the stream
and the reason. If the harness's own secret masking had changed that line, the
log says so, and a Claude Code run that stops on it is recorded as stopped by
the harness rather than by the provider. A call that fails this way still
records its cost: the provider's price where it gave one, and otherwise an
estimate from the usage it reported before it failed, marked as a failed call.

This used to end the run too, in the harder way: the process was killed on the
spot with `token too long`, so the work in the worktree and the invocation's cost
went with it.

## A change too large for the reviewer to be shown

The reviewer is shown a copy of the change with three limits, which the project
sets under `review_limits`: by default 256 KiB of diff for the whole change, 64
KiB for one new file, and 200 new files
([configuration](configuration/runs.md#how-large-a-change-the-reviewer-is-shown)
says how, and within what bounds). Every source and test file has to fit in that
copy whole, because a review cannot approve a file it was not shown; test data
and generated files are not held to the limits. The developer is told the
project's limits when its run starts, beside the execution record it must hand
over, and they are the same numbers the size check and the reviewer's copy use.
A run never has limits of its own: a change to them applies to runs that start
after it lands, and a run the size check stopped can then be run again under
the new limits.

Before any check runs, the harness measures the change the way the reviewer's
copy is rendered (`internal/orchestrator/reviewbound.go`). The first time a
run's change would keep a source or test file out, the change goes back to its
developer with each file kept out, its size, and the limit it was compared
against. That spends one repair attempt, as a failed check does, and nothing is
checked or reviewed first. A change can often be made to fit — a generated or
vendored file left out, a large fixture recorded as test data, a smaller edit —
and the developer may also say that it cannot be made smaller.

A second refusal on the same run stops it for the development manager: nothing
is checked, no review round is spent, the branch and worktree are kept, and the
item is blocked with each file, its size, and the limit, which her list of
stopped runs carries too. Most often she splits the item. A first refusal that
finds the run's repair attempts already spent stops the run the same way.
`yoyo status` reads a run that was handed the refusal as one whose developer is
making the change fit, and the run's record keeps the refusal under
`review_bound_refusal` while it is outstanding, and `review_bound_returned`
once it has been handed back. [The ruling on the reviewer's size
limits](../decisions/review-size-limits.md) says why.

### The whole copy is measured before the checks

Everything one review is shown together is held to 768 KiB, which no project
sets. The size check measures that too, before any check runs, so that no run
passes its size check and its checks and is then stopped before review for the
size of its copy. It builds the copy with the same code that builds it for the
reviewer — the reviewer's instructions and persona, the work item context with
its intent, the invariants, the developer's claim, record and summaries, the
records of its tool calls, the standing reports, and the change — and compares
it with 768 KiB less 64 KiB kept for what exists only once the checks have run.
The listing of the repository and the copies of project files are not counted:
they take whatever room is left, as they always have, and are cut to it.

The 64 KiB kept back is for the check results: the forge's checks, this
machine's checks, the checks the run's record shows passed, the tests that
failed and then passed, and the environments' results. Once the checks have
run those are held to the 64 KiB together. Past it, the output quoted under
each check is left out first, oldest check first, and each check that lost it
says how many bytes were left out and that the whole is in the run's event log.
Every check's command and result is always shown. Only once no check's output is
left are the tests that failed and then passed, the environments' results and
the forge's results cut, in that order, each saying how much it left out and
that the whole is on the run's record.

Where the copy is too large, who is handed the refusal depends on what makes it
so:

- If the parts that do not come from the change, with the 64 KiB kept back,
  leave less than the project's diff limit of the 768 KiB, no smaller change
  would fit. The run stops for the development manager at once, nothing checked
  or reviewed and no repair attempt spent, and the item and her list of stopped
  runs name the largest of those parts with their sizes — the work item
  context, the reviewer's instructions and persona, the developer's summaries,
  and so on. Most often the item, or what it names, has to be made smaller.
- Otherwise the change is the cause, and it is handled as a change over the
  limits above: the first refusal goes back to the developer, naming the size of
  the copy, how much smaller the change has to be, and the largest files in the
  change, and spends one repair attempt; the second stops the run.

A run that publishes a document is not held to the three limits on files, but
its copy is measured the same way, and a copy too large fails the run before any
check, so the document goes back to its owner as any document run that did not
land does. A candidate in the merge queue that is to be reviewed again is
measured by the same code before its checks run, and one that is too large is
handed back, charged no repair, with the sizes on its entry; a candidate whose
review stands on the approval of an identical head is not reviewed and not
measured.

### The lists that describe a change

Above the patch the reviewer is shown three lists: the status listing, the diff
stat and the list of new files. They are held to 32 KiB together, which no
project sets. Past it the list of new files is cut first, then the diff stat,
whose closing line with its totals is kept, then the status listing, each from
its end, and each list that was cut ends with a line saying how many entries it
left out. These lists only help a reviewer see the shape of the change: the
patch, which is whole, and the files kept out of it are never cut by this, and a
cut list says nothing about a path it does not show. The list of every file in
the change keeps its own limit of 1,000 paths.

## What a check stage may cost, and where the whole suite runs

A run's checks are bounded twice, and the two bounds answer different
questions. `execution.check_timeout` is what one check may spend, thirty
minutes by default. `execution.check_stage_timeout` is what the whole list may
spend, from the first check starting to the last one ending — thirty minutes
by default, and in minutes on purpose. Time a check spends waiting for a free
place to run a heavy check is
[spent against neither bound](configuration/where-checks-run.md). The stage's
figure is for an idle machine: the
bound the stage is held to is that figure scaled for the machine's one-minute
load average exactly
as a local Git command's budget is, multiplied by how far the load is above the
number of cores and capped at ten times, read again as each check begins and
never lowered. [What a whole check stage may
cost](configuration/runs.md#what-a-whole-check-stage-may-cost) says why. The second exists because the first says
nothing about the list: once a run on this repository sat in its
checks for over two hours under load, every check inside its own budget and
`make race` alone past ninety minutes, holding a developer seat and the watch
session's drain for the whole of it. Twenty-one timing-flake reports in the
same fortnight were the same suite failing under the load it was creating.

**A stage that reaches its bound ends the run as a stoppage**, `timed_out`,
with the change preserved and no repair attempt spent — a stage the bound
stopped never judged the change, so there is nothing to hand a developer. It is
recorded on the run as a stop from outside the work, of cause
`check-stage-bound`, and counts toward nothing: not the intake brake, and not
the item's review rounds, repair grant, or re-run. The reason names the bound,
the configured figure and the load that scaled it, the check the bound stopped
and how long it had run, what the stage had spent across how many checks, and
what moves it — here on a machine at three times its cores:

```text
the check stage reached its 1h30m0s execution.check_stage_timeout bound (the configured 30m0s scaled for a one-minute load average of 48.0 on 16 cores) during make race, which had run for 1h12m0s from when it started; the stage had spent 1h30m0s across 3 check(s) (checks narrowed to: the whole module (the repository root is not a Go module)); narrow the checks each run must pass to what the change touches with $YOYODYNE_CHANGED_GO_PACKAGES, move the whole suite to landing_checks, or raise the bound
```

It is a different stoppage from a check reaching its own limit, and it is
worded as one, because raising `check_timeout` does nothing for a check the
stage stopped. Both leave the branch and the worktree where they were.

**A check's own limit scales by the same rule.** `check_timeout` is scaled for
the same load reading, with the same ten-times ceiling, and is never above the
stage's scaled bound. A check that reaches it is unfinished — neither passed
nor failed — and the run stops as one stopped from outside the work, of cause
`check-time-limit`, with the change preserved and nothing handed to the
developer. The run's record that its whole set of checks passed is cleared, so
an unfinished check can never let the change through. Checks that had already
passed on that same change, attempt and commit keep their own results for the
rerun. The reason names the check, its
configured and scaled limits and the load, the attempt and commit it was
judging, and what it has spent of its allowance.

**The harness continues a stage the bound stopped, at its checks, by itself.**
What stops a stage at its bound is nearly always the machine — three runs' race
suites beside each other — rather than the change, and once
the only thing that fired for one was a re-run from the
target branch: repair was refused because nothing was handed back, resumption
covers only approved changes, and the claim audit gave the item back half an
hour later to a fresh run that redid the development while the finished change
sat on its branch. Now the stopped run is docketed as it ends, and the watching
session's pull continues it itself — no development manager decision — on the
first pull where a developer slot is free, ahead of fresh work of any priority
and whatever label the slot prefers, as work on a change a run already wrote
and kept. Machine load does not hold back a continuation, just as it does
not hold back fresh work. The run is made live again at its checks, on the same
branch and in the same worktree, on the change it already has: the check the
bound stopped runs again from its start, and so does every check that had not
run yet, while each check that already passed on that same change, attempt
and commit keeps its result and is not run again. No developer is invoked, and no review round,
repair grant, or re-run is spent. It is held to the conditions a repair is: the
worktree has to be as the harness left it and still hold the change, and the
item has to be one a run may continue on. The operator's pause and the intake
hold stop it exactly as they stop a recorded decision's carry-out. The claim
audit leaves such an item's claim alone. After 30 minutes from the durable
record of the run ending, anything still holding it and what clears it are noted on
the item. Restarting the watcher does not reset that wait or repeat the same
note. Intake holds, the spending pause, capacity, item eligibility, and the
worktree checks still apply; elapsed waiting never counts a check as passed.

The checkout and branch are kept for that outstanding continuation, even after
the run falls outside the maintenance sweep's retained tail. If the checkout
is already missing, continuation can restore it from the surviving recorded
branch at the completed commit the harness recorded. Ownership and the recovered
revision are verified; verification credit is cleared durably before writing.
The same run, developer session, and consumed budgets continue at the checks.
A restart verifies an unfinished restoration before continuing it. Conflicting
paths, missing or changed branches, unverifiable state, and separately captured
uncommitted work refuse restoration and return the stoppage to the development
manager without spending a continuation. Missing uncommitted work is never
claimed recovered.

The docket entry and the run's line in the channel say it in one sentence:

```text
the check stage was stopped by load at its execution.check_stage_timeout bound, not by the change: nothing was judged and nothing was handed back to the developer; the harness continues it itself on the change the run already has, running again the check that did not finish and any not yet run while checks that already passed on that change keep their results, on the same branch and worktree, at the next pull with a developer slot free, ahead of fresh work of any priority, without waiting on machine load; after 30 minutes waiting, the item names anything it still waits on and what clears it — no developer is invoked and no review round, repair grant, or re-run is spent (rerun 1 of 2 on this candidate)
```

and the entry's next mover is the harness. The continuation is recorded on the
run (`check_stage_continuations`) and noted on the item, and the entry is closed
in the harness's name. A check stopped at its own limit is run again the same
way. **The reruns are bounded, because load cannot prove the change did not make
the check hang.** On one candidate — one attempt at one commit — the checks are
run again at most twice, and a check may spend at most three times its limit, as
it stood when it first stopped, across its first run and its reruns; a rerun is
given no more of its limit than that allowance has left. Both bounds are shared
by every path: the stage's bound and the check's own limit, the harness's own
continuation and a repair the development manager decides. Each rerun is written
on the run (`check_stage_continuations`, with its candidate, limit, time spent,
and allowance) before it starts, so neither a restart nor a redeploy nor a
change of path resets them, and a longer limit under load adds no reruns. Once
either bound is spent the entry says the check did not finish and what kept it
from finishing is unresolved, the change, branch, worktree, and developer
session are kept, and the stoppage is the development manager's; a decided
repair that would run the check again on that candidate is refused as
`check-reruns-spent`, leaving a re-run of the item, which starts a new
candidate, or parking it. A new candidate starts the bounds again. A check that
exits with a failure is never run again by any of this. So is one whose
worktree somebody has been in, or whose change is gone: the refusal is written
onto the run (`check_stage_continuation_refused`), the item is told, the
stoppage stays open on her list, listed from the run's record, now as hers to
decide, and the harness does not ask again.

**While the checks run, the bound is what `yoyo status` shows.** A run in its
checks says where the stage stands in place of the bare phase — how much of the
bound it has spent, with the configured figure and the load beside a bound the
load raised, and which check it is on:

```text
Running (2 developer runs: 2 in their checks):
  <item-id> (Timing-bound tests do not fail the checks under machine load) — checks: 14m of 30m, on make race, 1h02m elapsed, $4.10 so far
  <item-id> (…) — checks: 41m of 90m (30m configured, scaled for a one-minute load average of 48.0 on 16 cores), on make race, 1h20m elapsed, $6.75 so far
```

`yoyo status <beads-id>` prints the same line under a run that is in its checks
or that the bound stopped, and the item's notes carry `Check stage: 14m0s of
the 30m0s execution.check_stage_timeout bound` above the per-check lines, with
what the checks were narrowed to. The run's Slack thread says what the stage spent
of its bound when the checks pass, so the thread reads "checks passed in 14m0s
of the 30m0s bound" rather than only "passed".

**Where the whole suite runs is once per merge candidate, and can be once per
landing.** The stage fits its bound by running the expensive suite narrowed
per attempt and whole once the change is approved. Every check is handed
`YOYODYNE_CHANGED_GO_PACKAGES`, the Go packages the change touches, and a check
written to read it — `make race
CHANGED_GO_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"` here, with the
shell's unset-only default so the same line tests the whole module wherever the
harness did not set the variable — runs over those alone before review. Once
the reviewer approves, the same checks run again over the merge candidate told
`./...`, and a change is promoted only on that whole pass; the item's notes say
`the whole module (the merge candidate is checked whole before it is promoted);
before review:` and what the checks were narrowed to.
`landing_checks`, where a project names them, run whole once per landing on
the target branch: after a run has integrated, closed its item, and removed its worktree,
the harness cuts a detached checkout of the integrated commit under the
worktree root, runs the list there, and removes the checkout. The landing has
a budget of its own, `execution.landing_check_timeout` (two hours by default,
per check, with no stage bound over the list), because what is moved there is
the suite the check stage's bound cannot hold. The run is over before they
start, so they hold no seat, no claim, and no place in the run queue, and the
next developer run starts beside them; what they do hold is the process that
ran the landing — `yoyo run` reports only once they end, a `yoyo work` drain or
`--limit` returns only once every run it started has landed, and a deploy's
restart waits them out with the runs — for up to the budget times the number
of landing checks, plus any wait for its turn. The landing checkout compiles
against the shared build cache in the harness's state directory, the one every
run's worktree uses, rather than a cold cache of its own.

**Landings on one target branch run one at a time.** A second landing does not
start beside the first: landings queue on a lease per target branch — an
advisory file lock beside the branch's promotion lease, dropped by the
operating system when its holder dies, and separate from it, so a landing
holds nobody out of integration. Without it, two runs landing back to back
would run two whole race suites at once beside the next runs' checks, which is
the load the suite was moved to the landing to escape. A landing that
finds another running records when it began waiting before it waits, and its
checkout is not cut until the first landing's is removed. While it waits,
`yoyo status` says so under the run, where it would otherwise say the checks
are running:

```text
  landing checks waiting over 3d3d367a1b2c behind another landing on main, since 2026-09-19 07:02 PDT
```

The wait is bounded by what the landing ahead may take — the budget times the
number of landing checks, and a fifteen-minute margin for its checkout —
and a landing that waits it out runs nothing and is unverified, saying which
queue it waited on. The bound covers one landing ahead: a third landing queued
behind two that each run their whole budget waits it out and is unverified,
which is the case to look for when several land back to back. A landing that did wait says how long beside its result.
What the landing made of the commit is recorded on the run and said on the
item and in the thread:

```text
green landing: 1 landing check passed over 3d3d367a1b2c in 18m
green landing: 1 landing check passed over 3d3d367a1b2c in 18m, after waiting 12m behind another landing on main
red landing: make race exited 1 over 3d3d367a1b2c; filed as <item-id>
unverified landing: the landing checks did not run to the end over 3d3d367a1b2c (make race ran for 2h0m0s from when it started and was stopped at its own 2h0m0s execution.landing_check_timeout limit, and judged nothing)
unverified landing: the landing checks did not run to the end over 3d3d367a1b2c (the landing checks never started: wait to land on main: another landing held the lease for the whole 2h15m0s wait)
```

A landing check stopped at its budget judged nothing, exactly as a run's check
the harness stops on time judged nothing, so the landing is unverified rather
than red and files nothing: the record and the channel say which check was
stopped and at what budget, and raising `landing_check_timeout` is the remedy.

**A red landing files its own item and blocks nothing.** The run that landed
the change passed its checks and was approved, so the run stays succeeded and its
item stays closed. What the harness does is admit a bug at priority 0 — the
front of the queue — naming the target branch, the commit, the failing check,
and the run and the item that landed it, with the check's bounded output in
the item's notes, under the goal the landed item served, because every run
after it is cut from that commit. A branch that stays red is one such item:
a later red landing of the same check finds it open, notes the later commit on
it, and files nothing. The red landing reaches the channel as a warning naming
the item it filed; a green one stays in the thread; an unverified one reaches
the channel too, because a landing nobody verified reads as green to anybody
who was not told.

**A process that dies inside the landing checks is settled by the sweep.** It
leaves a run that is over with a landing the record says is still running, and
the checkout the checks ran in — `landing-<run>` under the worktree root —
still registered. Such a run owes a step, so `yoyo reconcile` takes it up:
where the process is really gone (a live one still holds the run's lease and is
left alone) the landing is settled as unverified, saying the process died —
and, for one that was still waiting its turn behind another landing, that it
died waiting before its checks started — and the checkout is removed. A checkout the sweep could not remove is named on the
run for somebody to remove by hand. A run killed inside its per-run checks is
settled the same way: the sweep closes the stage as interrupted, naming the
check it was on, so `yoyo status` stops saying the checks are running under a
run that has ended.

[What a whole check stage may cost](configuration/runs.md#what-a-whole-check-stage-may-cost)
and [where the whole suite runs](configuration/where-checks-run.md#where-the-whole-suite-runs)
in the configuration guide are the settings and the arithmetic.

## A check the machine failed

A busy machine can run out of processes, and then a test that starts `git`
fails although nothing is wrong with the change. The harness tells such a
failure from the change's own by two signs, and needs both:

- **What the check printed.** One line holds the word `fork` and either
  `resource temporarily unavailable` or `cannot allocate memory`, in any
  letter case.
- **How the machine stood.** The harness reads the machine itself when the first
  such line arrives and again when the check ends, and either reading is enough.
  The machine is short of processes when your user has four fifths or more of
  the processes the machine allows one user. It is short of memory when macOS
  reports critical memory pressure, or when less than a twentieth of memory is
  available on Linux. Both come from the operating system's own records, and no
  program is started to read them. A reading that cannot be made is not a sign
  of shortage.

The words on a machine with room are judged as an ordinary failure. With both
signs the failure is the machine's, even when the output names failing tests.

There are two exceptions, and in both the failure is the change's. When the
machine is short of processes and more than half of them belonged to the check
itself, the change filled the machine. The check is an ordinary failure, handed
back to the developer with the number of processes it held and the machine's
limit. And a check the harness stopped itself, because its run held more
processes than [one run may](#how-many-processes-one-run-may-hold),
is an ordinary failure whatever its output says, however short the machine was,
and however few of the processes were its own. The harness knows why that check
failed, so it is not waited out or run again.

A failure that is the machine's asks nothing of the developer and spends no
repair attempt or review round. The run's card and `yoyo status` say "the machine
could not start programs, so this check will run again". The harness waits 5, 8,
13, 21, 34 and 55 seconds, then a minute each time. After each wait it reads the
machine again, and once there is room and a small program starts, it runs the same
check again on the same commit. A pass is a pass. Any other failure is judged by
its own rules. The run keeps its developer slot while it waits, gives up its place
among the heavy checks, and the wait counts against no time limit.

One check on one commit is waited for at most 15 minutes in all and run again at
most three times, and a restart of the harness carries on from what was already
spent. Past either limit the run stops with the cause
`machine-could-not-start-programs`: the change is kept, nothing is charged, and
the stopped run is put on the development manager's list. It never goes on to
review, even when the other checks passed.

The merge queue follows the same rule, and its entries keep their places while
it waits. That includes the check it runs on the target branch itself, to find
out whether a failure is the change's or the branch's: a machine that could not
start a program there says nothing about the branch, so no work item is filed
saying the branch is broken. Past the 15 minutes, the development manager is
told once and the queue starts no candidate until the machine has room, whichever
entry is first by then and even if the target branch has moved. The next entry's
candidate is not checked ahead while the first one waits for the machine. After
three reruns, the entry leaves the queue with its change kept, nothing charged,
and a report naming the check. Neither hands the change back to its developer.

The rule covers a run's checks before review and before landing, and the merge
queue's. The tests of the environments a work item names, the checks run after a
change lands, the checks on a merge that brings a team's branch into the target
branch, and the regular run on the main branch do not wait for the machine and
are judged on their exit and output alone. One the machine could not start at all
counts as not having run.

## How many processes one run may hold

A machine allows one user only so many processes, and a command that keeps
starting copies of itself can use them all up, which stops every other run as
well. So the harness counts what each run holds while one of its developer or
reviewer sessions or checks is going, and stops a command that takes its run
past a limit:

```yaml
execution:
  run_process_limit: 1300   # at least 200; left out, an eighth of the machine's limit
```

The limit is for one run, all its sessions and checks together. Left out, it is
an eighth of the most processes the machine allows one user, which is 1,333
where that is 10,666. It is never more than a quarter of the machine's number: a
larger setting is held to the quarter, and `yoyo doctor` says so. Where the
machine sets no limit, or it cannot be read, the default is 2,000 and the setting
is used as written. A setting below 200 is refused when the configuration loads.
On Linux threads are counted, because the limit there counts them.

What happens to a run over its limit:

- **In a session, the command goes and the session stays.** The command holding
  the most processes is stopped, with everything it started, then the next, until
  the run holds no more than half its limit. The session's own programs are never
  stopped as a command.
- **A check is stopped whole**, and has failed because of the change.
- **After a session's last reply**, everything it left running is stopped at once
  instead of being given [the usual five minutes](when-a-provider-stalls.md).
- **A session is ended** when its run is still over the limit after that, or the
  third time it takes its run past the limit. A Codex developer's session is
  ended the first time, because there is no way to tell it anything while it goes
  on.

A stop is immediate: the processes are paused, so that none can start another,
and then killed. A stopped check and an ended developer session both go back to
the developer as a failing check does, which spends one repair attempt. They are
told what was stopped and how many processes it held. A reviewer's session
that was ended counts as a review that gave no verdict, and is asked for once
more.

A developer whose Claude Code session goes on sees that the command was killed,
and is told why at their next shell command. The harness's check before a shell
command (`yoyo goals guard`) refuses that one command, says what was stopped and
how many processes it held, and asks for the command to be run again if it is
still needed. The one after it runs. If the session ends first, the next prompt
of the run opens with the same words, once, and a restart of the harness in
between changes neither. If the harness cannot record that the developer was
told, every later command would be refused too, so it ends the session and hands
it back as above. A record the check cannot read refuses nothing.

`yoyo status` and the run's card on the dashboard show the latest stop in one
line: the command, when, how many processes it held, the limit, and whether the
developer has been told.

Each stop is a line in the run's event log and an entry in `process_stops` on the
run's record, which keeps the last ten: the command, how many processes it held,
the limit, how many the user had, its most common programs, and, for a
developer's session, whether they have still to be told (`to_tell`) or when they
were (`told_at`). When the user's
processes reach four fifths of the machine's limit while no run is over its own,
nothing is stopped, and the log of each run that is going says so.

A process that carries no sign of its run is counted for nobody: one that cleared
its environment and left its process group, and whose parents have all ended. The
merge queue's checks belong to no run and are not counted.
