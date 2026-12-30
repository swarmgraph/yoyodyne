---
id: where-checks-run
kind: guide
title: 'Where the whole suite runs: the merge candidate, heavy checks, main''s checks, and CI'
covers:
    - internal/checks
    - internal/maincheck
    - internal/orchestrator
    - internal/config
checked_at: 8452f1c5486b65689dd57c6ebf7df923eefda90f
built: built
parent: runs
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-27T23:05:20.495673Z
    reason: The section said the merge queue always runs every configured check over the candidate told the whole module. The runs guide and the queue code say that a project declaring merge_queue_checks has the queue run only that list, plus the project's narrowed race check told only the packages the change touches where the change owes it. The two places that overstated this now say so; nothing else changes.
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-27T23:05:20.495673Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 132, for document-132.1 under the automatic approval policy
---
# Where the whole suite runs: the merge candidate, heavy checks, main's checks, and CI

Part of: overview > configuration > runs

This guide is for an operator deciding where the project's expensive checks
run, so that they fit inside the time a run is given. It answers how the
suite is narrowed for each change and checked whole on the merge candidate and
after landing, how many of a heavy check may run at once on the machine and how
to set that number from what the checks cost, what the checks run on the head
of the main branch do and how to read the forge's result instead, and how most
of a run's testing moves to the forge's CI.
[Configuring checks](runs.md) says which checks a run executes and what a
whole check stage may cost.

## Where the whole suite runs

Per-run checks that run the whole suite on every attempt spend the suite's
cost several times per change and pays it in wall clock under contention, which
is what the [stage bound](runs.md#what-a-whole-check-stage-may-cost) then stops. The arrangement that fits inside the
bound is three parts: the per-run checks run the expensive suite **narrowed to
what the change touches** on every attempt before review, the approved change
is checked **whole as the merge candidate** once before it is promoted, and
the whole suite can also run **once per landing** over what actually landed.

**Narrowing.** Every check is given `YOYODYNE_CHANGED_GO_PACKAGES` in its
environment: the Go packages the change touches, as the `./dir` patterns the Go
command takes, sorted and without repeats. A changed file belongs to the nearest
directory above it that holds Go source — a package's test data and embedded
files are the package's, as the Go command itself files them — and a file above
every package, a document or the Makefile, belongs to none. The variable is
`./...` where the harness cannot narrow: a change to `go.mod` or `go.sum` or the
vendor tree reaches every package, and a repository that is no Go module has
nothing to narrow within. It is empty where the change touches no Go package at
all. Beside the packages the change touches, the variable names every package
in the module that imports one of them, directly or through other packages, so
a change to a shared package meets the tests of the code that uses it before
review rather than first at the merge candidate's check. The harness reads that
from the import lines of the module's Go files, every file whatever its build
constraints; a package whose tests alone import a changed one is named, and
does not carry the change on to the packages importing it. Where those imports
cannot be read, the variable is `./...` and the record says why. A check that
never mentions the variable runs exactly as it always has; a check written to
read it runs over that and nothing else. The run's record says what the checks were
narrowed to, naming which packages the change touches and which are there
because they import one, and so do the item's notes; each check's start in the run's event
log says whether it was told the whole module and why, which is what
`yoyo status --checks` and the delivery page count
([how long the heavy checks took](#how-long-the-heavy-checks-took-week-by-week)).

**The merge candidate is checked whole.** Checks that were told less than the
whole module never promote a change. Once the reviewer approves a change whose
checks were narrowed, the harness runs the same checks once more over it, in
its worktree on the machine the run is on, told
`YOYODYNE_CHANGED_GO_PACKAGES=./...`: the change as it would be promoted, which
is the merge candidate. Only that pass is evidence the promotion takes, and the
promotion refuses evidence from narrowed checks however it is reached. A
failure there is the change's, found in a package that depends on what it
touched, and is handed back to the developer as repair input exactly as a
failing check before review is, spending a repair attempt; the approval is
cleared with it, so the repaired change is checked, reviewed, and checked whole
again. A run whose integration a person approves is checked whole the same
way, once its change is approved and before its pull request is opened or its
branch handed over. Checks already told the whole module — a change to
`go.mod`, a repository that is no Go module — runs nothing more. Two kinds of
run have their checks told the whole module from the start, because nothing
later checks them whole: a confirmed document's landing, which runs the project's
[document checks](runs.md#the-document-checks) where it declares them and otherwise
the configured checks over the whole module; and a run of the harness's own
that brings in a [pinned outside file](conversations-and-reach.md#pinned-outside-files). Its heavy checks are let start ahead of every run's own checks, as a
landing's are. The stage's record says `the whole module (the merge candidate
is checked whole before it is promoted); before review: ` and what the checks were
narrowed to, so the two passes are never read as one. Every configured check
runs again, not only the ones that read the variable, because the harness
cannot tell which checks read it.

With [integration through a merge queue](merge-queue-integration.md#integrating-through-a-merge-queue)
switched on (`execution.merge_queue: true`), the run leaves that whole pass to
the queue where its change goes to the harness's own queue. The queue builds
the merge candidate from the target as it then stands, runs the checks over it
told the whole module, and lands exactly that candidate. Those checks are every
configured check, or, where the project declares
[`merge_queue_checks`](runs.md#the-checks-the-merge-queue-runs), exactly that
list, with the project's narrowed race check added where the change owes one;
that check is told only the packages the change touches, so no change lands
without a race check on its own code. A pass here would repeat the queue's over
a candidate that is not the one that lands. So
a run with the switch on marks its narrowed evidence as leaving the whole pass
to the queue (`checks_passed.whole_left_to_queue` on the run's record), and
that evidence admits the change to the harness's own queue and promotes
nothing. Nothing about it can stop the queue:

- **The queue runs every check the run left to it.** It checks the candidate
  with the configured checks, or the declared `merge_queue_checks` list where the
  project declares one, and, where those no longer name one of the checks
  the run narrowed, because they changed after the change was admitted, with
  that check too, told the whole module like the rest. The candidate lands
  only once every one of them ran on that exact candidate and passed, rather
  than failing or saying it could not run; a candidate that fails one is
  handed back to its run like any failing candidate. A
  [path check](runs.md#checks-a-change-runs-only-when-it-touches-what-they-vouch-for)
  is the exception, because it joins the run's checks for what the change
  touches, is told nothing narrower than it always runs over, and the queue
  does not run it. The item's admission note says the whole pass was left to
  the queue, and once the change lands the run's record names the queue's
  check that stood in, in `checks_passed.whole_by`: the queue entry, the
  generation, and the commit that landed. A change wholly inside the artifact
  homes or the parts folder, in a project that declares `document_checks`, is
  the other exception: the queue checks its candidate with the document checks
  alone, as it checks any document, and those passing on it stand in for the
  whole pass, because they are what the project declares a document change
  needs and the checks the run narrowed cover code it does not touch. A run
  cannot tell beforehand which of the two its candidate will be, so it leaves
  the whole pass to the queue either way, and the queue never stops such a
  change for want of checks it does not run on a document.
- **Such a change goes to the harness's queue or is checked here first.**
  Where admission would choose the forge's own merge queue, which lands a
  commit this harness never checks, nothing is admitted: the run checks the
  change whole here, as with the switch off, and is then admitted in whichever
  queue admission chooses. The stage's record says why: `checked here rather
  than left to the merge queue, because` and the reason. An explicit transfer
  of such a change to the forge's queue (`yoyo queue transfer`) is refused for
  the same reason.
- **A hold checks nothing.** A change the queue would hold, or whose target's
  protection cannot be read to say, is not admitted, so nothing checks it
  whole while it waits.

A change left to the queue that is promoted the old way because the switch was
turned off since, a held one among them, is checked whole on this machine
first, as above, and its stage's record says so. A run whose integration a
person approves is checked whole here whatever the switch says, because its
change does not go through the queue.

**Landing checks.** `landing_checks` is a second list beside `checks`, run
once per landing on the target branch — after a run has integrated, closed its
item, and removed its worktree — in a detached checkout of the integrated commit
cut under the worktree root for the purpose and removed afterwards, and told
`YOYODYNE_CHANGED_GO_PACKAGES=./...` because a landing is where the whole
suite runs. It runs under a budget of its own:

```yaml
execution:
  landing_check_timeout: 2h   # per landing check; the list has no stage bound
```

The budget is the landing's rather than the per-run checks' on purpose. What is moved
to the landing is exactly the suite the per-run checks' stage bound cannot hold, so a
landing held to `check_stage_timeout` would be stopped on every landing of the
repository that needed it; each landing check gets `landing_check_timeout`
whole, and the list may take the sum. The default is two hours, which is what
the whole race suite once took under heavy load, with room to spare.

**What waits on a landing, and what does not.** The landing checks are run by
the process that made the landing, after the run is terminal, its item
settled, and its worktree removed — so the run's developer seat is free and
`yoyo work` can start the next run beside them, and the run reads as succeeded
everywhere while they run. What does wait is whatever waits on that process
returning from the run: `yoyo run` prints its result only once the landing has
ended, a `yoyo work` drain or a `--limit` returns only once every run it
started has landed, and the restart a deployed build causes waits out every run
the session started, landing included — up to
[`redeploy_drain_limit`](watching-and-waiting.md#watching-instead-of-draining), past which the
landing checks are stopped and the landing is recorded as unverified. So a
landing holds `yoyo run` and a drain or a `--limit` for up to
`landing_check_timeout` times the number of landing checks — two hours a check
by default — plus any time it spends waiting its turn behind another landing
(below), and a project that cannot afford that on a drain lowers the budget or
shortens the list; it does not hold a seat, a claim, or the queue.

**One landing at a time, per target branch.** Landings on one target branch
queue on a lease of their own, so at most one landing suite runs at a time
however many runs land back to back: with two developer seats, the most the
checks put on the machine is one landing suite beside two runs' narrowed checks, not
two whole suites beside them. The lease is an advisory file lock beside the
branch's promotion lease in the run state directory, dropped by the operating
system when its holder dies, and it is not the promotion lease — a landing
holds nobody out of integration. A landing that finds another running records
when it began waiting before it waits, and `yoyo status` says so under the run
until it is let in. The wait is bounded by what the landing ahead may take —
`landing_check_timeout` times the number of landing checks, and a
fifteen-minute margin for its checkout — and a landing that waits that out
runs nothing and is unverified. The bound covers one landing ahead, so a third
landing queued behind two full-budget suites waits it out unverified. The landing checkout runs its checks against
the shared build cache in the harness's state directory, the one every run's
worktree compiles against, rather than a cold one of its own.

A landing whose checks all pass on their own exit is **green**; one where a
check fails on its own exit is **red**; one whose checks did not run to a
verdict — no checkout could be cut, a check was stopped at its budget, the
landing waited out its turn behind another, the process running them died — is
**unverified**. A stopped check judged nothing,
which is the rule the per-run checks already apply to a check it stops on
time, so a landing it happened in files nothing and says why instead. All
three are recorded on the run, said on the item's notes, and said in the run's
Slack thread, and a red or unverified landing reaches the channel because it is
the one fact about a landed change that the run's own ending does not carry.

**A red landing files its own item and blocks nothing.** The run that landed
the change passed the checks it was given and was approved; a red landing
is news about the target branch, not a verdict on that run, so nothing is
reopened, failed, or blocked. What happens instead is that the harness admits a
bug at priority 0 — the front of the queue, where this project puts an
operator's order — naming the target branch, the commit, the check that failed,
and the run and item that landed it, under the goal the landed item served,
because every run after it is cut from that commit and a red target branch is
the thing to fix first. What the check printed goes in that item's notes and
nowhere else: the title and the description are fields the
[check on protected paths](protected-paths-and-proposals.md#protected-paths-in-a-developers-change) reads grants
from, and check output is text a change can shape, so the harness keeps those
two to its own words. In the notes it is quoted, a `> ` on every line, because
the notes are read line by line for the item's `Goal served:` and for the
marker below, and a check that printed either must not be taken for it. The
item is named on the run (`filed as
<item-id>`) and on the landed item's notes. A target branch that stays
red is one item rather than one per landing: a later red landing of the same
check on the same branch finds the item still open — by the
`Red-landing check:` line its notes carry — notes the later commit on it, and
files nothing (`red again on <item-id>, filed by an earlier landing`).
A red landing the tracker would not take an item for is still recorded and
said as red, with the refusal beside it. This is the operator's standing order, and it
is the one place the harness admits work on its own account: it goes straight
to the tracker under either `approvals.work_items` value, which
[what reaches the queue](goals.md#what-reaches-the-queue) states as the exception it
is.

For this repository the narrowed checks are written as, with the Makefile's `test`
and `race` targets taking the packages as `CHANGED_GO_PACKAGES`:

```yaml
checks:
  - make fmtcheck
  - make test CHANGED_GO_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"
  - make race CHANGED_GO_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"
  - make vet
```

The variable says only where the changed Go files are, and this repository's
tests also read its documents, scripts, Makefile, and configuration, so
[`scripts/check-scope.sh`](../../../scripts/check-scope.sh) reads the change from Git.
A named list runs those packages and only those: a package the change touches
that the variable leaves out is added to them, and a file outside every
package -- the Makefile, a script, the configuration, a document -- does not
widen either target. It cannot change what the race detector finds in the
listed packages. `make test` runs the tests that read this checkout, which the
Makefile's `DOCUMENT_TESTS` names, beside the packages for every change, one
made only of Go files included, because a change in one package can fail such a
test in a package that does not import the changed one. Only a change Git cannot
read runs the whole module. An empty variable over a change made only of
Markdown outside every package runs the race check over nothing and `make test`
over those tests alone, each saying so; an empty variable over any other file outside every package runs the whole module, because there are
no packages to stand in for it. The packages that import a changed one are
already in the variable. A test that reads files outside its package and is
missing from that list is still run by the whole check of the merge candidate
before anything is promoted. This project names no `landing_checks`: the whole
check of the merge candidate is the whole suite on this machine, and CI runs
the same four checks on every pull request as separate jobs: `test`, `race` and
`vet`, which `execution.ci_checks.required` names, and formatting in the `build`
job. The exception is a pull request made only of Markdown under `docs/product`,
`docs/designs`, `docs/decisions` and `docs/parts`: [its jobs pass without running the
checks](../developing-yoyo/running-the-checks.md#what-github-skips-for-a-documents-only-change).

**Read the variable with the shell's unset-only default, `${…-./...}`.** The
variable is set only by the harness's check runner, and the declared checks
are run in other places too: a developer executes them in its worktree for its
minute-zero probe and its submission evidence, and a person runs them by hand.
A line that read an unset variable as "nothing to test" would print that and
pass, which is a green race check nobody ran. With the unset-only default those
runs test the whole module, while inside the harness the variable is always
set — to the packages, to `./...`, or to nothing at all for a change touching
no Go package, which the Makefile's `race` target says and passes on. A check
written directly against the Go command wants the same shape:
`set -- ${YOYODYNE_CHANGED_GO_PACKAGES-./...}; [ $# -eq 0 ] || go test -race "$@"`.

A project that names no landing checks lands exactly as it did before they
existed, and a check list that never reads the variable is a set of checks that runs
whole on every attempt, bounded by the stage. Each entry is a shell line like
the [checks](runs.md#checks), non-interactive and non-zero on failure, and an empty one is
refused when the configuration loads. The landing checks are run by the process
that made the landing, once its run is over: a run whose process died and whose
integration `yoyo reconcile` settled afterwards lands without them, and its
record carries no landing rather than a green one. So does a run whose merge the
forge queued rather than performed: its change is on no target branch when the
run ends, and the sweep that settles the merge later runs no landing checks. On a
[protected target](publishing.md#a-protected-target-lands-through-its-pull-request) whose
merge the forge performs at once, the checkout is of the promoted commit the
pull request carried, which is the tree the merge put on the target. A process that dies inside
the landing checks leaves a run that is over with a landing the record says is
running; `yoyo reconcile` settles that landing as unverified, saying the process
died, and removes the checkout it was running in — a live process running them
holds the run's lease and is left alone.

## What meets a condition that asks for a whole suite to pass

A work item's done-conditions sometimes say that a whole test suite, or a whole
check, passes. Every change is held to that already, so the result that meets
such a condition is the one the harness has for the commit it makes of the
change: the forge's, where the project's checks run there
([checks on CI](#checks-on-ci-executionci_checks)), or the harness's own run,
outside the developer's sandbox. The item needs no edit. The developer and the
independent reviewer are both told how to read the condition, beside the item,
with what runs on that commit listed from the project's own settings: the
forge's `required` checks, the declared checks the harness runs itself, each
[path check](runs.md#checks-a-change-runs-only-when-it-touches-what-they-vouch-for)
with the file listing its paths, and the name of each declared environment whose
test the harness runs.

- **The developer runs the tests the change adds or touches**, by name or by
  package, and records those. It does not run a whole suite to meet the
  condition.
- **Where nothing runs the suite on that commit**, the developer runs it once,
  when the change is otherwise finished, and says so in its summary. That is a
  suite the settings name nowhere, a path check the change does not touch, or,
  with checks on CI and the merge queue both on, a declared check that `local`
  leaves out and that is no forge check under any name. A check is taken to be a
  forge check where the forge's name for it is a word of the command, as `test`
  is of `npm test`; any other is listed to the developer as one to judge.
- **Where the item needs a whole suite run for a measurement**, it says so in
  plain words, and the developer runs it.
- **The reviewer never makes a finding of a suite listed there that the developer
  did not run.** A result not in yet is said to be not in yet, and counts neither
  as a pass nor against the change. Nothing lands without it.

This drops no check. The roles that write work items are told to name the
behaviour and the tests that show it instead of asking for a whole suite.

## How many of a heavy check may run at once

Some checks are heavy enough that two of them at once slow every run on the
machine: a race detector over the whole module, a full test run. Name those
under `execution.heavy_checks`, each with how many may run at once, and every
run of every project under the same [state root](finding-the-configuration.md#where-the-harness-keeps-its-state-state_root) counts
against the same places:

```yaml
execution:
  heavy_checks:
    make race: 1   # one race suite at a time on this machine
    make test: 2
```

A check is named the way the check lists write it. A configured command counts
under a name when it is the name, or begins with the name and then a space, so
`make race RACE_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"` counts under
`make race`, and `make racecar` does not; where two names match, the longer
one wins. A name given no number gets one place. A name that matches nothing in
`checks`, `landing_checks`, `document_checks`, `path_checks`, or the `run` of
an `install` step is refused when the configuration loads, and so is a number below one. Name none, which is the
default, and every check starts as soon as its stage reaches it, as it always
did.

**`execution.heavy_checks_total` caps the heavy checks of every kind
together.** A heavy check starts only when its own check has a free place and
fewer heavy checks than the total are running in all, so two race places, two
test places and a total of three let either check run two at once while the
machine never runs four:

```yaml
execution:
  heavy_checks:
    make race: 2
    make test: 2
  heavy_checks_total: 3
```

Leave it out and the total is the sum of the counts, which limits nothing the
counts did not already. A total below one, or above the sum of the counts, is
refused when the configuration loads, naming the setting, and so is a total set
while no heavy check is named. When a place in the total is given back, it goes
to the first waiting check, in the order below, whose own check still has a free
place; a check waiting only for a place of its own kind holds up no check of
another kind.

A run whose heavy check has no free place **waits for one, keeping its
developer slot**, and the wait is on its record from the moment it begins:
`yoyo status` and the dashboard say `checks: 3m of 30m, waiting 4m for a free
place to run make race` rather than naming a check that is not running. **A
check's time starts when it launches.** Neither its own `check_timeout` nor the
stage's `check_stage_timeout` is spent while it waits, and the stage's bound is
scaled for the machine's load as the check launches rather than as it began
waiting. A check re-run after its limit stopped it asks for a place again.

Waiting checks are let start in three orders: checks for a landing or a
promotion first — the [landing checks](#where-the-whole-suite-runs), a merge
queue candidate checked locally, and a replay onto a target branch that moved;
then a run continuing work an earlier attempt preserved, a decided repair or a
re-run started from a preserved branch; then everything else. Within each, the
one that asked first starts first. A landing takes its turn on its target
branch first and its place second, never the other way round. A confirmed
document's landing takes a place only for a document check named here.

**A release the harness cuts waits in the same line.** Each check it runs here
takes a place under that check's own name where it is named here, and everything
else it runs takes a place under `release`, which has one place for the whole
machine; both count in the total. It asks in the last of the three orders. Once
it has waited half an hour over all its places, it waits with the landing checks
instead, so it is given the next place that falls free, and never one beyond the
limits.

**A place is kept free for landing checks.** The order above cannot help a
landing check that arrives when every place is already running ordinary checks:
it would wait for a whole check to finish, and every approved change behind it
in the merge queue with it. So while the harness's merge queue holds an entry
that still has a heavy check to pass on its candidate, every check that is not
for a landing — ordinary checks and work continuing preserved changes — is let
start only while those checks number at most one fewer than the check's places.
The landing check always finds a place free, and nothing running is stopped to
make one. When no entry in the queue needs the check, ordinary checks use every
place. A check named with one place keeps nothing, because keeping its only
place would stop every ordinary copy of it whenever the queue held an entry; its
landing checks are still first in the line. The total is kept the same way: while the queue
holds such an entry, checks that are not for a landing number at most one fewer
than `heavy_checks_total`, and a total of one keeps nothing. A candidate stopped and run again
keeps the claim until it has passed the check or leaves the queue. It is read
from the queue's own record each time a place is asked for, so nothing is stored
and nothing has to be cleared when the entry lands, is handed back, or is
withdrawn. The number of places is unchanged.

The places are kept in one record under the state root, `heavy-checks/`,
changed only under a file lock beside it. A place moves through four states,
each recorded before the step it names: waiting, running (given the place and
started in a process group of its own), exited (its main process ended and its
result is recorded), and released. **A place is given back only once every
process the check started is gone**, read the way a provider's processes are
read: a file the check's processes inherit, whose lock goes only with the last
of them, and a process group with no members left. A check that leaves a
process behind keeps its place, and the record says why on that permit, until
the process goes. Every other run's check of the same name on the machine waits
behind it meanwhile, so it is an entry on the attention line in `yoyo status`
and on the dashboard, labelled *check place kept* and the development manager's
to settle, naming the check, the run and its item, and why the place is kept.
`yoyo heavy-checks` lists every place running, waiting, or kept on the machine,
and `yoyo heavy-checks release <permit> --by <name> --reason <why>` gives a kept
place back once she, or a person, has decided the leftover process is a hang;
the release is written onto the permit with who gave it back and why. A process
the harness launched for any other role is refused it.

If the record of places cannot be opened, a heavy check is not started without
its limit: it is refused, naming why, and the run stops at its checks the way it
stops for any other failure of the harness rather than of the change.

A harness that restarts reads the record before it gives out anything. A
running check whose processes are still alive keeps its place; one whose
processes are gone is released. A run that comes back and asks for a check it
was already running waits for that launch to end rather than starting a second
beside it, and a run that died while waiting keeps its place in the order — it
holds nobody up meanwhile — and takes it up again when it comes back. Nothing
resets the count.

[What limiting heavy checks costs, and what it saves](../../history/experiments/heavy-check-permits.md)
records what a place costs — about a sixth of a second per heavy check — and
what a limit of one did to wall time, CPU time, and waiting on a busy machine.

### Setting a heavy check's number from what it cost

**Every launch of a heavy check is measured**, beside the record of places, in
`heavy-checks/measurements.json`: how long it waited for its place, how long it
ran against the time limit it launched with, and how it ended — passed, failed,
stopped by its time limit, stopped for going silent, or stopped by its run. As
it launches the harness also reads the machine: the one-minute load, the memory
the operating system reports free, how many of each heavy check hold places, and
every process whose command is one of the heavy checks but holds no place —
which is a developer running `make test` inside its own session, where no place
is asked for. Only the last 512 launches are kept. A measurement that cannot be
written never stops a check and never keeps its place: the write is tried three
times, and if it still fails the run's own record says so in plain words. A
launch whose end could not be written down carries the reason instead, and a
launch whose harness stopped before its end was written down is kept with no
end; neither is read as a pass.

`yoyo heavy-checks measurements` reads them. For each heavy check it gives how
its launches ended, how long they waited, the load they started under, how many
started beside a suite run outside every place, and, for each number of it
running at once, how long the launches ran against their time limits. For the
machine it gives the load and free memory against how many heavy checks of
every name were running. And it proposes a number for each check:

- A number of the check running at once **holds** where at least five launches
  finished at it and none was stopped by its time limit, and the longest took
  no more than three quarters of its limit, which leaves room for a slower day.
  One launch stopped by its time limit is enough to say a number does not hold.
- The number proposed is the one below the lowest number that does not hold. A
  check that does not hold even alone is told that fewer at once cannot help:
  its time limit, or the suite, is what has to change.
- Where everything measured holds, the number proposed is the one it ran under,
  and **never more**: a check limited to two has never been seen running three
  at once, so nothing measured says three would hold.
- Too few launches at the configured number propose nothing, and say so.
- A launch whose end could not be written down is listed on its own, with the
  run it belonged to and the reason the harness stored, and is left out of
  every number proposed: how long it ran is not known.

The command proposes and changes nothing. The development manager applies a
proposed number through the reviewed path a configuration change takes. Until
then the numbers above stand.

### How long the heavy checks took, week by week

The measurements keep only the last 512 launches, which is a few days on a busy
machine, so the figures that show the effect of a change to the checks over
weeks are read from every run's event log instead, which go back as far as the
runs do. `yoyo status --checks` prints them week by week, Monday to Sunday in
the machine's time zone, which it names, and the dashboard's
[delivery page](../running-the-dashboard.md#the-delivery-page) shows them day by day and week
by week. For each heavy check and each period it gives:

- how many times the check ran, and how many of those passed;
- the median time of the runs that passed;
- the median wait for a free place to run it, from the check asking for its
  place to it launching;
- how many runs were told to run the whole module, with each reason the harness
  gave and how many runs gave it, and how many were told only the packages the
  change touches.

A run counts in the period it launched in; one stopped before it launched ran
no time and is not counted. A check's start event has said what it was told
since this reading was added. For an older event the run's record of its last
check stage says it where the check ran inside that stage, which covers the
merge candidate's checks, and any other older run is counted as not recorded
rather than guessed. What is counted is what the harness told the check: a
project's own check may still run the whole module for a reason of its own —
this repository's `scripts/check-scope.sh` does for a change to the Makefile
that touches no Go package — and only the check's output says so. `--json` carries the same figures.

What the measurements do not see: a suite run under a name `heavy_checks` does
not give — `make check`, which runs the race suite among the others — is not in
the count of suites outside every place, and shows only in the load. Where the
machine's processes cannot be listed, the count is left unknown for that launch
rather than counted as none, and the command says for how many. Inside a sandbox
that refuses the reading, as a developer's own session on macOS does, free
memory is left out; the harness reading it is not in one.

What the places do not cover: a suite a developer runs inside its own session is
its own, and takes no place, though the measurements count it; and a
[suite the forge runs](#where-the-whole-suite-runs) takes none either, while a
fallback to running it here does. The places count one machine's state root: two
state roots on one machine count separately.

## The checks run on main

`main_checks` is a list the supervisor runs whole on the head of the branch
runs land on, on a schedule of its own: every `execution.main_check_interval`,
four hours unless you say otherwise, and only when the branch has moved since
the last run. It is for a check you have taken off each change and want run on
what has landed instead, such as a race detector over the whole module.

```yaml
main_checks:
  - make race
execution:
  main_check_interval: 4h   # the default; at least 30m
```

Each run reads where the remote has the branch, fetches it, and checks that
commit out in a worktree of its own under the product's state directory. It
never touches your checkout and never moves a branch. Where the remote cannot
be reached it checks the local branch and says so in the run's record. Every
check runs whole there with `execution.landing_check_timeout` as its budget and
no bound on the list, and waits for a place like any other check where
`execution.heavy_checks` names it. The worktree is removed afterwards.

These checks run at a lower priority than the harness's own work, so a suite
that fills the machine does not slow the tracker and the roles while it runs:
on macOS under `taskpolicy -c utility -d throttle`, elsewhere under
`nice -n 10`, and at ordinary priority where neither program is installed. A
run on main therefore takes longer when the machine is busy. The checks of a
developer's change run at ordinary priority.

Every run is recorded with the commit, when it started and ended, and how each
check ended, and `yoyo status` says when the branch last passed and what the
latest run came to where it did not pass. A check that fails is run once more on
the same commit, in the same worktree, with the tests and packages its output
named failing given to it in `YOYODYNE_FAILING_TESTS`, one to a line. A check
that reads the variable runs only those; one that does not runs whole again.
This repository's `make race` and `make race-macos` read it
(`scripts/rerun-failing.sh`). Where that
second run passes, the tests fail under load rather than on the commit: the run
is recorded as passed, `yoyo status` names them, and a warning names them with
both runs' results. Where the same test did that in another run on this machine
within the seven days before, the report is critical instead, naming both
commits and when each run started, the last commit the checks passed on at the
first try, and the commits that landed between them. Such a run is not a clean run: the last clean commit that
`yoyo status` and a later failure's report name stays the last commit whose run
passed on its first try. Where it fails again, where the failure named no test and
so is not run again, or where the second run could not be made, the run files a
critical report saying which of these happened and naming the commit, both
runs' failing tests, the last commit the checks passed on at the first try, and the commits that
landed between them. Where a check that failed is [the evidence for an agreed
passage](../documents/writing-a-document.md#naming-the-evidence-for-an-agreed-passage),
that report, or the one for a failure on the forge, also names each such passage
in words, and no second report is filed. It calls the failure reliability work and leaves its
priority to the Lead Product Manager. Either way the next run waits for the branch to move. A check that could not run is recorded as
such, files a warning naming the commit and the reason (once for a stretch of
tries on one commit), and is tried again ten minutes later rather than at the
next interval; the regular schedule is unchanged. Before each run, anything an
earlier run left at its own checkout path, including a half-written one that
Git no longer lists, is removed, and the checkout itself is given ten minutes.

Because the worktree is removed, a run in which a check failed keeps the output
of each failing test, from the first run and from the run of only those tests
once more, in one file under the product's state directory, in
`main-check-output`, with secrets masked. One test keeps at most 16 KiB and one
check at most 64 KiB across both its runs; a check whose output named no
failing test keeps the end of its output instead. The run's record names the
file, and so do the critical report and the warning the run files, near their
start, so work admitted from the report carries the path to whoever fixes it.
Only the latest 20 runs' files are kept; older ones are removed as each new one
is written. The check of a whole epic keeps the output of the checks it runs
itself in the same way, in `epic-check-output` beside it.

The schedule is kept in that record, so the supervisor restarting does not
start a run early: the next run is due an interval after the latest one
started. While a run is under way the supervisor waits for it to finish before
it moves onto a new build. A project that lists no `main_checks` runs nothing
on its branch. Both keys may be changed by the development manager.

### Reading the forge's result instead

Where the forge already runs checks on every push to the branch, as GitHub
Actions does, you can have the supervisor read the forge's result for the
branch's head instead of running anything here for those checks. Name them in
`main_forge_checks` as the forge shows them on the branch's commits; on GitHub
that is the job name. No workflow file or build system is known to the
harness, and nothing is read from the forge while the list is empty, which is
the default.

```yaml
main_forge_checks: [race, test, vet]
main_checks:
  - make test-macos          # a check the forge cannot run stays here
execution:
  main_forge_wait_limit: 2h  # the default; at least 30m
```

Nothing pairs a forge check with a command in `main_checks`. Where the forge's
check stands for one of yours, take that command off `main_checks` yourself;
whatever stays there still runs here on `execution.main_check_interval`, such
as tests only macOS can run. The list is refused when the configuration loads
where it names a check twice or with no name, or where the project's forge
adapter cannot read check results for a named commit.

Every ten minutes the supervisor reads the head of the branch, as above, and,
unless that commit already has a result from the forge, asks the forge once for
the named checks on that exact commit:

- When every named check has passed or failed, the commit is recorded, marked
  as from the forge, with each check's link and how long it ran. A failure has
  its output read from the forge, the failing tests it names recorded, and the
  end of it kept in `main-check-output` as above; it files the same critical
  report a failure here files, naming the commit, each failing check with its
  link, the failing tests, the last commit on which the forge's checks all
  passed and the commits between. It is not run a second time, because the
  forge runs each check on a machine of its own.
- While a check is queued or running, nothing is recorded, and the next look
  tries again, until `execution.main_forge_wait_limit` has passed since the
  head's commit time.
- A check the forge cancelled, skipped or reported in any other state that
  judges nothing is asked once to run again. One the forge has not started at
  all is asked only once thirty minutes have passed since the commit, because
  the forge often has not created its checks right after a push.
- Once the wait limit has passed without every check passing or failing, the
  commit is recorded as could not run, naming each check and why, and files a
  warning. It is never taken as a pass.
- Where the forge cannot be read, the look is recorded as could not run with
  the forge's answer and files a warning, once for a stretch on one commit, and
  the next look tries again.

A head that moves on before its checks finish is passed over: the newer head
carries everything it did. The waiting is never written down, since the wait
limit is counted from the commit's own time; after a restart, a check may be
asked to run again once more. Reading the forge runs nothing here, so it never
holds back the supervisor's move onto a new build.

The forge's results and the runs here go into the same record, each marked
with where it came from, and the branch's standing is worked out for each
separately: a failure from one stays the latest result until a later commit
passes that same source's checks, whatever the other says, and a later run that
could not run does not hide it. `yoyo status` shows a line for each source in
use, such as `Checks on main, from the forge: last passed on main at
1a2b3c4d5e6f` and `Checks on main, on this machine: ...`. Both keys may be
changed by the development manager.

## Checks on CI (`execution.ci_checks`)

`execution.ci_checks` is the switch for moving most of a run's testing to the
forge, described in [the checks design's section on checks on CI](../../designs/checks-design.md#1-where-checks-run-the-switch-for-checks-on-ci). It is off by default, and
off (or absent) a run's checks, timing and records are exactly what they were.
This setting is the switch and its validation. The GitHub adapter can push a
run's branch, open or update its draft pull request, and read each required
check's result and a failing check's output for a named commit.

With the switch on, a developer run's checks before review are only the ones
named in `local`. When they pass, the harness pushes the candidate commit,
opens or updates its draft pull request, and records the wait on the run: the
commit, the push time and the required checks. The run then holds no developer
slot. `yoyo status` and the dashboard list it as waiting on GitHub's checks,
with no developer working, the time waited and the commit, and never as a run
with no process behind it however long it waits; a wait whose commit GitHub has
already decided, and that nothing has taken up yet, is said as a problem. A watching `yoyo work` session reads the forge for that exact commit
about once a minute and continues the run when every required check has passed,
when one has ended any other way, when the forge has stayed unreadable for about
five minutes, or when `wait_limit` has passed since the push. Review starts only after every required check passed on that commit. Until the forge's results are themselves integration evidence (a later build), the full checks also run on this machine over the approved candidate before it is promoted, as they do for any change checked in part. A
restart during the wait pushes nothing and carries on with the same wait.

Each look also asks GitHub whether the pull request conflicts with its target,
because GitHub starts no checks on one that does. A conflict ends the wait at
that look, whatever the checks say; an answer GitHub has not worked out yet, or
could not give, is not a conflict. The run takes a developer slot like any
continuation, brings the local target level with the remote's, and replays its
change onto it. Where nothing conflicts, the short local check runs, the new head
is pushed, and the wait starts again on it; a short check that fails there goes
back to the developer as any failing check does, and the repaired head is the one
that replaces the old head. Where something does, the change goes
back to the same run's developer as one of the run's three attempts to bring its
change up to date, the attempts a conflict in the merge queue gets, but made in
the session that wrote the change, because no review has approved it yet; a run
that has already used all three stops for the development manager. Neither spends a repair attempt or a
review round, and neither the full local checks nor a review runs on the
conflicting head. Where GitHub cannot be reached while the target is being read,
the run gives its slot back and tries again five minutes later. The run's record,
`yoyo status` and what `yoyo run` prints say that the pull request conflicted and
what was done.

A required check that failed on the forge goes back to the developer as a
failed check. The harness reads the forge's log, because a developer's sandbox
has no network, and records on the run the failing checks, the failing tests
the log names, those tests' own lines from anywhere in the log (each `--- FAIL`
line with what the test printed under it, each failing package's `FAIL` line,
and a test binary's panic, such as one that ran out of time), and the end of
each failing check's output, with terminal colour codes and secrets removed, in
the shape a local failed check is recorded in (so each check keeps a share of
the same 8 KiB a local check's output is held to, the failing tests' lines
taking at most half of it, ahead of the end). The end of a whole suite's log is
mostly the packages that passed, so without those lines a developer would be
handed the failing test's name and not what it said.
It spends one repair round. After the repair the short local check runs again,
the new commit is pushed, and it needs a result of its own: a result for an
earlier commit is never carried forward. If a failed check's log cannot be read,
the failure still goes back to the developer, naming the check, why its log
could not be read, and a link to it; the full checks do not run on this machine
instead, because the forge has already said the check failed. The harness also
files one warning report for the development manager for that commit, naming
each check whose log it could not read and why.

When the wait ends any other way, the run runs the full declared checks on this
machine over the same commit and goes on from their result, and the reason is
recorded on the run. That happens when a required check has not finished, or
never started, within `wait_limit`; ends cancelled, skipped, or in any state
other than passed or failed; when the forge cannot be read for about five
minutes running (a single failed read is waited out); and when the switch is
turned off during the wait. None of these spends a repair round, because the
cause is outside the change; only a check that fails does.

After that fallback the harness reads the forge once more for the same commit,
when the local checks have passed and again before the approved change is
promoted. An answer it finds is recorded on the run too, and a failure from
either the forge or this machine counts as a failure: a required check that
failed on the forge goes back to the developer as a failing check and spends a
repair round, even though the local checks passed. That failure carries the
failing tests, their own lines and the end of each failing check's log, read
the same way as above, and not only a link to the forge's page. The other stages of the flow
arrive in later builds.

A push the forge refuses for something the change contains, such as a secret
GitHub's push protection found or a file over GitHub's size limit, goes back to
the developer as a failing check with the forge's own words and spends a repair
round. The repaired change is pushed as one new commit, made onto the last
commit the forge accepted from the run, so the commit it refused is never sent
again. Any other refused push, or a draft pull request the forge will not open,
blocks the item for the development manager with the forge's own words, because
merging the change would need the same forge. The branch and worktree are kept,
and no repair round is spent.

With `execution.merge_queue` on as well, and the project publishing, the merge
queue checks each change's candidate the same way rather than running its full
checks on this machine too. The candidate runs only the checks `local` names,
in the order `checks` lists them, and, while no name in `required` is a word of
`merge_queue_race_check` (as `race` is of `make race`), that race check told only
the packages the change touches, where the change owes it. Once those pass, the
harness pushes the candidate to its candidate branch and opens the pull request
that carries it, as a draft nobody can merge until the harness marks it ready
in the step that merges it, so GitHub runs the required checks on that exact
commit. The
independent review runs while GitHub's checks do; the harness reads them every
30 seconds meanwhile, and a required check that fails on the candidate stops the
review. The candidate lands only once its review approved it and every required
check passed on its own commit, read by the harness with the workflow files'
digest and with the target still at the candidate's base. A required check
still running is waited for on the queue's next pass, holding no developer slot.
A failure is the change's, and goes back to its run for a repair, only where the
same check passed at the candidate's base on GitHub; where it failed there too,
the entry waits for the target to move. When a required check fails, the
harness reads the failed job's log on GitHub, with secrets removed, and the
hand-back names each failing Go test the log names, with its package and
whether the change touches it, and keeps those tests' own lines from the whole
log ahead of the end of the log, read as for a run's own wait on GitHub (see
`failing_tests`). A test whose package line is not in the
end of the log that was read is named without one, and a log that cannot be
read is said as such, with why. A required check GitHub has not
started 20 minutes after the push (or half of `wait_limit`, if that is
shorter), or that ends skipped or cancelled, is asked of GitHub once more: the
request is written down beside the queue with why, and the entry stays at the
head of the queue meanwhile. A check that still ends skipped or cancelled 20
minutes after that request, one that ends any other way but passed or failed,
or one not finished within `wait_limit` of the push or of the request, has the
entry's next candidate run the full checks on this machine instead, with the
reason recorded and no repair spent. A confirmed document's
candidate still runs `document_checks`.

```yaml
execution:
  ci_checks:
    enabled: false
    local: [make fmtcheck, make vet]   # declared checks still run on this machine
    required: [test, race]             # forge checks that must pass on the change
    wait_limit: 1h                     # how long to wait for them after the push
```

- `local` must name checks the project declares in `checks`, written exactly as
  `checks` writes them; a name that is not one is refused when the file is read,
  whether or not the switch is on.
- `required` must not be empty while `enabled` is true.
- `enabled: true` is refused when the project's forge adapter cannot push a
  branch, open a draft pull request, and read check results and output for a
  named commit. The refusal names what is missing. The GitHub adapter, the only
  one shipped, does all four.
- `wait_limit` is 1h when not set.

`yoyo config show --origins` says which file each value came from.
