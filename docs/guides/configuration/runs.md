---
id: runs
kind: guide
title: Configuring the checks a change has to pass
covers:
    - internal/config
    - internal/checks
    - internal/orchestrator
    - internal/developerslot
    - internal/execution
    - internal/backend
checked_at: 9ffc0d6d6f91ce9aea34c089a1b8bc5405e73f25
built: built
parent: configuration
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-28T03:46:23.439832Z
    reason: 'Report report-26d7e7f2ba1eeed210983596328f99a1: the guide called the dashboard''s count of tests that failed and then passed, and the same rule for checks on GitHub, later work. Read at main c2ec8c23: the count is built (internal/readmodel/rerunpassedtests.go), and the single rerun on GitHub is built at the merge step (internal/orchestrator/forgererun.go), but not for a check that fails there before review. The guide now says each. No other wording changes.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-28T03:46:23.439832Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7455, for document-7455.1 under the automatic approval policy
---
# Configuring the checks a change has to pass

Part of: overview > configuration

This guide is for an operator setting up or changing, in
`.yoyodyne/config.yaml`, what every change has to pass. It answers which checks
a run executes and how long they may take, what a whole check stage may cost,
which checks a change runs only when it touches certain paths, and what happens
to a check that could not run.

Three guides beside it hold what this one used to say about how work is run:

- [Scheduling ready work](scheduling.md): how many runs start at once, which
  items a pass passes over, developer slots that prefer a label, and when a
  change to the configuration takes effect.
- [The models a run is given](run-models.md): the provider endpoints a
  developer slot names, and the developer's, the reviewer's and the conflict
  model, and the reading helper.
- [Watching and waiting](watching-and-waiting.md): why ready work has not
  started, watching the queue, and pull requests waiting for a person or for
  the team's branch.

Two more hold what it used to say about where checks run:

- [The environment a check runs in](check-environment.md): what a check may
  leave running, what it sees and reaches, installing a project's
  dependencies, and the environments a work item asks for.
- [Where the whole suite runs](where-checks-run.md): the merge candidate's
  checks, heavy checks, the checks run on main, and checks on CI.

[The configuration index](../../configuration.md) lists the other configuration guides.

## Checks

Each entry runs through `/bin/sh -c` in the run's worktree, so shell syntax is
available. A check must be non-interactive and must exit non-zero on failure: a
failing check ends the run before any reviewer is asked and before anything can
be integrated. A check that could not run at all says so instead, and is not
counted as a failure; see [A check that could not run](#a-check-that-could-not-run).
Checks are the project's own — the bundle supplies none — and the
list is replaced wholesale rather than merged.

```yaml
# Go
checks:
  - go test ./...
  - go vet ./...
  - gofmt -l . | (! grep .)

# TypeScript / Node
checks:
  - npm ci
  - npx tsc --noEmit
  - npm test -- --run
  - npx eslint .

# Python
checks:
  - python -m pytest -q
  - python -m ruff check .
  - python -m mypy .

# Java (Maven)
checks:
  - mvn --batch-mode --quiet verify

# Java (Gradle)
checks:
  - ./gradlew --no-daemon check
```

Note the shape of the Go formatting check. `gofmt -l` exits 0 even when it
lists unformatted files, so `gofmt -l .` on its own is not a check that can fail: it reports a
problem and then passes. A check has to turn that output into a non-zero exit,
as above or in a Makefile target. This repository learned it the ordinary way,
by integrating an unformatted file through a green check run.

Prefer the non-interactive, non-daemon, pinned-install form of each tool. A
check that prompts, starts a watcher, or resolves dependencies differently
between runs makes the checks a change must pass before it is integrated
nondeterministic.

### What a run keeps of a check's output

Every line a check prints goes to the run's event log,
`runs/<run>.events.jsonl` under the product's folder in the harness's state
directory, whatever the check's result. The run's record keeps less. A check
that failed keeps the output around its first failure, and its closing lines,
in `check_failure.output`.
Once every check has passed, the record's evidence names them in
`checks_passed.commands`. `checks_passed.ran` holds every check of that stage
in the order they ran, the ones that could not run included: how each ended,
when it started and finished, and the last 2 KiB of each output stream, cut at
a line. Those closing lines are where a test runner says what it ran and how
that ended, so a pass that ran nothing can be told from one that ran everything
without opening the event log. A review made by a later process than the one
that ran the checks, such as after the run waited for the forge's checks, is
shown those closing lines from the record. Why a check could not run is in
`checks_passed.could_not_run` under the same command.

### What a developer has to have run

The checks above are what the harness runs. What a developer has to have run
itself is decided from them, and it is asked for rather than assumed: every
developer's reply records the commands it executed, and the harness refuses a
change that records none before it spends a suite on it.

Two things are asked, and only the first is universal.

- **The probe.** One execution of a declared check, or of the build step
  underneath it, made in the worktree before anything is changed. Every run is
  asked for it whatever the work turns out to be, and what it answers is whether
  commands run here rather than whether they pass. A probe the developer records
  as `refused` — the command never started — ends the run naming what refused,
  because nothing a developer does to its change fixes an environment that
  cannot spawn a process. A probe recorded as `failed` is the opposite finding:
  the environment works and something else is red, usually the commit the run
  was cut from, so the run carries on and the configured checks report the
  failure with the repair loop behind them.
- **The check run.** The developer's own record of running a check against the
  change it is handing over. This is asked only of a change the declared checks
  would actually read: a change to content nothing here checks submits on the
  probe alone. Demanding a suite run for a change the suite never reads teaches
  padding rather than verification, which is why the line is drawn rather than
  the bar raised.

What belongs in the `detail` of anything but a pass is the message the command
itself printed, rather than a paraphrase of it, because a tool that refuses
often says how to stop refusing and that sentence is the whole value of the
record. The Go build cache defaults under the user's home, which a run's sandbox
does not grant. The harness points `GOCACHE` at the `cache/go-build/` folder in
its state directory and explicitly admits that path for every developer, on
Codex and on Claude Code — the developer's own probe included, as
[the environment a check runs in](check-environment.md#the-environment-a-check-runs-in) describes.
An environment the harness did not make is the project's own to warn about, and
this repository's `make` targets refuse with the redirect named; a developer
copying that refusal into the `detail` puts the fix in the run's record rather
than leaving the next reader to rediscover it.

Which files the checks read is a mechanical question rather than a developer's
judgement, and the answer comes from the checks themselves. This repository
keeps a ledger of what it is made of — every content class, and for each one
either the declared checks that exercise it or why nothing does — and the bar is
read off that, so a class that gains or loses coverage moves what is asked of a
developer without anything else being edited. The ledger is consulted only for a
project that declares the checks it was written against; a project with checks
of its own is asked for the record on every change, which is the stricter of the
two answers and the one that costs nothing to be wrong about.

### How large a change the reviewer is shown

The reviewer is shown a copy of the change held to three limits, and the size
check in front of the checks measures the change against the same three, so a
change the check lets through is the change the reviewer is shown whole. A merge
queue candidate's own review is rendered under them too
([work](../work/what-the-reviewer-is-shown.md) says what each does). The developer is told the same three
numbers when its run starts. A project sets them under
`review_limits`; each one left out keeps its default:

```yaml
review_limits:
  diff_kib: 192   # the whole patch, in KiB
  file_kib: 96    # one uncommitted new file, in KiB
  files: 300      # how many new files are rendered one by one
```

| Key | Default | Lowest | Highest |
| --- | --- | --- | --- |
| `review_limits.diff_kib` | 256 | 64 | 512, and 256 for now (see below) |
| `review_limits.file_kib` | 64 | 16 | 128 |
| `review_limits.files` | 200 | 50 | 400 |

The bounds are held in the harness's code, beside the limits
(`internal/gitworktree/reviewlimits.go`), and no configuration moves them. A
value outside its bound, or written as zero, is refused as the configuration
loads, naming the limit and the bound, so a change to the file carrying one
fails `yoyo config validate` and is never run under.

Everything one review is shown together is held to 768 KiB, and that limit is
fixed. The diff limit and the work item context limit may come to at most 512
KiB together, which leaves 256 KiB for everything else the reviewer is shown. A
pair that comes to more is refused as the configuration loads, naming both
values and the 512 KiB. The work item context limit is fixed at 256 KiB, so for
now the most a project may set for the diff is 256 KiB, its default. A value
from 257 to 512 is inside the diff limit's own bound and is refused for the pair.

The two limits fitting together does not promise that every review fits 768 KiB:
a change of a great many small files also carries long lists of its files, and
an item can carry a great deal of text. So before any check runs, the size check
builds the reviewer's whole copy with the code that builds it for the review and
compares it with 768 KiB less 64 KiB kept for the check results, which are held
to those 64 KiB once they exist. The repository listing and the copies of
project files are not counted; they take whatever room is left. The status
listing, the diff stat and the list of new files are held to 32 KiB together. A
copy too large because of the change goes back to the developer once; one too
large because of what is not the change stops the run for the development
manager at once, spending no repair attempt. [The whole copy is measured before
the checks](../checks-and-review-limits.md#the-whole-copy-is-measured-before-the-checks)
says all of it. A test in `internal/review` rebuilds the largest review this
repository would send, for a change of one file at the full diff limit and for
one of about 1,100 small files, and fails if the size check would let either
through only for it to be stopped after its checks.

The limits are the project's, never one run's. Nothing gives a single run
larger limits, and a change to them applies to runs that start after it lands;
a run the size check stopped can then be run again under the new limits. They
are among the values the development manager may apply under
[section 6 of the portable agent configuration design](../../designs/portable-agent-configuration.md#6-values-the-harness-recommends-applied-by-a-role),
by the same reviewed change to this file.

### How large a work item should be

The management roles plan work to a range of changed lines: lines added plus
lines deleted, as Git counts them against the change's base, across every file
the change touches, code, tests, configuration and documents together. The range
is planning advice. No check refuses, returns or charges a repair for a finished
change of any size; the limits on what the reviewer is shown, above, still hold
whatever range a project sets. [The decision on work item
size](../../decisions/work-item-size.md) says why. A project sets the range under
`work_items.size`; each point left out keeps its default:

```yaml
work_items:
  size:
    combine_below: 100   # a piece expected under this is combined with a neighbour
    target_low: 250      # the range a planner aims for starts here
    target_high: 500     # and ends here
    split_above: 1000    # a piece expected over this is split
```

| Key | Default | Lowest | Highest |
| --- | --- | --- | --- |
| `work_items.size.combine_below` | 150 | 50 | 300 |
| `work_items.size.target_low` | 300 | 100 | 1000 |
| `work_items.size.target_high` | 600 | 200 | 2000 |
| `work_items.size.split_above` | 1200 | 400 | 4000 |

The bounds are held in the harness's code (`internal/config/workitemsize.go`),
and no configuration moves them. The four must also stand in the order the table
lists them, each smaller than the next, counting a point left out at its default:
`target_low: 700` alone is refused, because the default `target_high` is 600. A
value outside its bounds, written as zero, or out of order is refused as the
configuration loads, and so when the development manager's write of it is
checked, naming the setting, the value and the bound.

Every turn of the Lead Product Manager, the development manager and the
architect carries one line stating the range in force, beginning "This
project's work item size", rendered from these settings
(`internal/chat/workitemsize.go`). Their instructions under
`.yoyodyne/personas` say how to use it and write none of its numbers, so a
project that changes its range edits no instructions. A conversation already
open keeps the range it opened with until it is opened again.

The four are among the values the development manager may apply under
[section 6 of the portable agent configuration design](../../designs/portable-agent-configuration.md#6-values-the-harness-recommends-applied-by-a-role),
by the same reviewed change to this file.

### Which provider authentication is supported

**A provider authenticates by its own login, held in its provider home, and by
nothing else.** That is what the accounts machinery names an account by, and it
is the only authentication an invocation the harness makes receives.

A key exported in a shell — `ANTHROPIC_API_KEY`, `CLAUDE_CODE_OAUTH_TOKEN`,
`OPENAI_API_KEY` — reaches none of them. It reads as a credential, so the
allowlist drops it from every process the harness launches, exactly as it drops
the Slack tokens. An installation that had been authenticating that way does not
degrade: the provider refuses its next run.

Three things say so before that run happens, and none of them stops a run.
[`yoyo doctor`](../setting-up.md#which-provider-authentication-is-supported) reports
it under `provider-authentication`, as a warning, with the login for this
project's own provider as the remedy; `yoyo config validate` says it beside the
validity answer, on standard error, and carries the variable names under
`provider_keys` in its `--json`; and `yoyo slack` says it once when the sink
starts, because the shell that starts a sink is usually the shell the harness
was started from. All three name the variables and never their values.

### What `init` proposes for `checks`

A project does not start from the empty list unless it has to. `yoyo init` reads
what the repository already announces about its own toolchain and writes the
commands that follow into `checks`, each under a comment naming the artifact it
was derived from:

| What is there | What is proposed |
| --- | --- |
| a Makefile with a `check` target, or with `test` and no `check` | `make check` / `make test` |
| `go.mod` | `go test ./...`, `go vet ./...` |
| `package.json` with a test script and exactly one lockfile | the lockfile's install, `npm`/`yarn`/`pnpm test`, and `tsc --noEmit` where there is a `tsconfig.json` |
| `pyproject.toml`, `pytest.ini`, `setup.cfg`, or `tox.ini` naming pytest | `python3 -m pytest -q` |
| `pom.xml` | `mvn --batch-mode --quiet verify` |
| a `gradlew` wrapper | `./gradlew --no-daemon check` |

**Nothing is executed.** Detection is by artifact presence and by reading those
artifacts, because running a stranger's build to discover what it is is not a
first impression worth making, and because a command that has to run to be
proposed is one that runs before anybody has reviewed it. This is a convenience
default derived from the project's own files rather than an understanding of
toolchains in the harness: what runs is still only the shell commands this list
declares, judged by their exit codes.

**Whatever is not written into `checks` is written beside it, commented out,
under a heading that says what it wants from you.** There are three, and only the
first asks for anything:

| Heading | What it means | What you owe |
| --- | --- | --- |
| `YOU MUST CHOOSE` | detection could not tell which command is the project's check, and `checks` is empty | a choice: a run is refused until there is one |
| `ALSO FOUND, AND NOT DECIDED` | the same, except `checks` was written from something else and works | nothing; the question is open, not blocking |
| `ALSO FOUND, AND NOT NEEDED` | commands detection read and decided against, because what it wrote covers them | nothing |

The distinction is the point. A demand to choose is worth reading only where a
run cannot happen until somebody does; putting it over an already-runnable file
teaches an operator to scroll past it.

Taking any of them is the same gesture: delete the leading `#` and nothing else,
and open the list above with `checks:` if it is still `checks: []`. Each carries
the reason it is where it is.

**A Makefile supersedes the language-native commands**, which is the ordinary way
into the third heading. A project with a `check` target and a `go.mod` gets
`make check`, and `go test ./...` and `go vet ./...` appear under
`ALSO FOUND, AND NOT NEEDED` rather than being added, because two checks running
the same suite is the suite run twice. Nothing about that is undecided, so
nothing about it demands a decision.

**What cannot be settled is not settled**, which is the first two headings. The
cases that reach them today are:

- Python tests with no runner named anywhere. unittest discovery over
  pytest-style tests collects nothing and exits 0, which is a check that passes
  everything, so neither runner is written.
- A `package.json` with no lockfile beside it, or with more than one, which
  leaves how the project installs unsettled.
- A `package.json` that declares no `test` script at all, or whose only one is
  npm's `exit 1` placeholder: nothing there says how the project is tested.
- A Gradle build script with no `gradlew` wrapper to pin the version a check
  would run under.

Which of the two headings they land under depends only on whether anything else
in the project produced a `checks` list to stand on.

A repository that announces none of this keeps `checks: []` and the commented
per-language examples above, which is what it always did.

### How long a check may take

Each check gets a time limit, and a check that reaches it is stopped:

```yaml
execution:
  check_timeout: 30m   # the default; per check, not for the list
```

It is the *total* time a check may run rather than the time it may stay quiet: a
suite printing a result every second is spending it just as fast as one that has
gone silent. The `30m` default is deliberately generous, because a check stopped
at this bound is not a check that judged the change — the work may have been
passing the whole way, and killing it costs a run that had nothing wrong with it.

**Concurrency multiplies what a suite takes, so this has to scale with it.**
`max_concurrent_developers: 2` does not give each run its own machine: two suites
contend for the same cores, and each one's wall clock grows accordingly — about
twofold for this repository's own suite, and further under whatever else the
machine is doing, including the provider processes the runs themselves keep busy.
The budget is spent in wall clock, so N concurrent runs need a budget set against
what the suite takes with N of them running, not against what it takes alone.
Either raise `check_timeout` to match, or lower `max_concurrent_developers` so
the suites serialize; leaving both at values chosen independently is how a
passing suite gets killed. This is the failure that produced the setting: a flat
ten minutes, a suite past forty packages with real Git integration tests, and two
concurrent runs — the tests were passing package by package when the bound
stopped them.

Every check reports what it spent against what it was allowed, whether it passed
or not. The completion event carries `elapsed` and `timeout`, and the run's notes
on the work item carry the same pair per check, so a suite growing toward its
ceiling is visible run after run rather than only in the run the ceiling finally
stops. When one does time out, the failure names both numbers and the two
settings that move them.

A budget of `0` is refused rather than read as "unbounded": nothing else bounds a
check, so one that never returns would hold a worktree, a claim, and a run open
indefinitely.

**The limit scales with the machine's load by the rule the stage's bound
uses** ([below](#what-a-whole-check-stage-may-cost)): `check_timeout` is the
figure for an idle machine, multiplied by how far the one-minute load average
is above the number of cores, up to ten times, and never above the stage's own
scaled bound. A check's limit is worked out as the check begins, and the run's
record and notes carry the configured figure, the limit in force, and the load
that scaled it.

**A check that runs out of time says how long it ran and which limit stopped it.**
Three limits can stop a check: its own, what the stage's bound had left when
it started, and the deadline of the work that started the run. Whichever
stopped it, the message gives the time the check ran, measured from when it
started, and names that limit, such as `make race ran for 2m20s from when it
started` beside `the check stage reached its 30m0s
execution.check_stage_timeout bound`. A limit is named only where the time
measured against it reached it, so a check the stage stopped after two minutes
is never said to have reached its own thirty-minute limit. This holds for every
check the harness runs: a developer run's or a document run's checks, a
landing's, and the merge queue's.

**A check stopped at its own limit is unfinished, not failed.** It neither
passed nor failed, so it earns the change nothing toward its checks and hands the
developer nothing to repair; the run stops for a cause outside the work,
`check-time-limit`, keeping its branch, worktree, and developer session. The
harness then runs the unfinished check again from its start on the same change,
with any check that had not run yet; checks that already passed on that same
change, attempt and commit keep their results and are not run again. Load
cannot prove the change did not make the check hang, so the reruns are bounded:
on one candidate (one attempt at one commit), at most two reruns, within three
times the check's limit as it stood when it first stopped. Both bounds are
shared with the stage's own continuations and with a repair the development
manager decides, are written on the run before each rerun, and survive a
restart. A longer limit under load adds no reruns. Once either bound is spent
the run stays stopped with everything kept, the record says the check did not
finish and why is unresolved, and the stoppage is the development manager's. A
check that exits with a failure is never run again by any of this.

### What a whole check stage may cost

The budget above bounds one check and says nothing about the list. Four checks
each inside a thirty-minute budget are a check stage that may run for two hours,
and one did: a run on this repository sat in its checks for over
two hours under load, with `make race` alone past ninety minutes, holding its
developer seat and the watch session's drain for the whole of it. So the stage
has a bound of its own, beside the per-check one. A session
[draining to restart into a deployed build](watching-and-waiting.md#watching-instead-of-draining)
lets the check a run is on finish, up to `check_timeout` as configured, and
stops the run before its next check, independently of the stage's bound:

```yaml
execution:
  check_timeout: 30m         # per check
  check_stage_timeout: 30m   # the whole list, from the first check starting to the last ending
```

**The bound in force scales with the machine's load**, exactly as a local Git
command's budget does: `check_stage_timeout` is the figure for an idle machine,
and where the one-minute load average is above the number of cores it is
multiplied by how far above — twice the cores is twice the bound — up to ten
times the configured figure. It is the same reading and the same cap the Git
budget uses (one function, `gitworktree.ScaleForLoad`), because the two were
stopping working commands under the same load: a stage with the
checks already narrowed to three packages was stopped in `make race` at a load
average of 40 to 55 on 16 cores. The load is read as each check begins rather
than once, because the load a stage starts under is not the load three suites
beside each other build up, and the bound only ever grows: a check already
given what the stage had left keeps it. A platform that cannot report its load
holds the stage to the configured figure.

Each check is given the smaller of its own budget and what the stage has left,
and a check the stage has nothing left for is not started. A stage that reaches
its bound **ends the run as a stoppage** — `timed_out`, no repair attempt spent,
the change preserved — and what it names is the bound, the configured figure
and the load that scaled it, the check it stopped and how long that check had
run, what the stage had spent across how many checks, and the two things that
move it: narrow the checks each run must pass to what the change touches, or raise the
bound. That is a different failure from a check reaching its own budget, and it
is reported as one, because raising `check_timeout` does nothing for a check the
stage stopped.

**A stage the scaled bound still stops is a stop from outside the work.** It is
recorded on the run as one, of cause `check-stage-bound`, naming the bound, the
load, and the check; the run keeps its branch, its worktree, and its developer
session; and it counts toward nothing — not the
[failure-storm brake](watching-and-waiting.md#watching-instead-of-draining), and not the item's review
rounds, repair grant, or re-run. Because a stage the bound stopped judged
nothing, the harness [continues it at its checks by
itself](../checks-and-review-limits.md#what-a-check-stage-may-cost-and-where-the-whole-suite-runs)
— on the change the run already has, at a pull with a slot free, ahead of
fresh work of any priority, spending nothing, within the bounds
[a check stopped at its own limit](#how-long-a-check-may-take) shares with it —
rather than leaving it to a re-run that redoes the development.

**The bound is visible while the checks run, not only when it stops them.**
The run's record carries the stage — when it began, the bound in force, the
configured figure and the load reading that scaled it, and which check it is
on — so `yoyo status` says where a run in its checks stands in place of the
bare phase, with the configured figure beside a bound the load raised:

```text
Running (2 developer runs: 2 in their checks):
  <item-id> (Timing-bound tests do not fail the checks under machine load) — checks: 14m of 30m, on make race, 1h02m elapsed, $4.10 so far
  <item-id> (…) — checks: 41m of 90m (30m configured, scaled for a one-minute load average of 48.0 on 16 cores), on make race, 1h20m elapsed, $6.75 so far
```

The same figures reach the item: the run's notes carry `Check stage: 14m0s of
the 30m0s execution.check_stage_timeout bound` above the per-check lines — with
`(the configured 30m0s scaled for a one-minute load average of …)` after the
bound where the load raised it — and what the checks were narrowed to beside it, and a stage the bound stopped says so
there in the same words `yoyo status` uses for the run. The Slack thread's
"checks passed" line says what the stage spent of its bound, for the same
reason the per-check pair is recorded on every run: a stage walking toward its
bound is visible run after run, before the run the bound stops.

The default is thirty minutes on purpose, and in minutes on purpose. It is the
per-check default rather than something above it, because the bound is what
makes the per-run checks worth narrowing: with the race suite narrowed to the
packages a change touches — [where the whole suite runs](where-checks-run.md#where-the-whole-suite-runs) — this
repository's whole stage fits it with two runs contending, and the load scaling
is what keeps it fitting when a third suite beside them loads the machine past
its cores. A project whose
stage does not fit it is told, on the first run that reaches it, which check
the bound stopped and what moves it. Like the per-check budget it must be
positive; a stage with no bound would be every check's budget added up again.

### Checks a change runs only when it touches what they vouch for

Some checks vouch for one part of the repository and cost something whatever
they are given: a walkthrough of the documented install, say, which a change to
the documentation or to the program it documents can break, and a change to a
design note cannot. `path_checks` is a list of those, each a command and the
file in the repository listing the paths it vouches for:

```yaml
path_checks:
  - command: make getting-started
    paths: scripts/walk-adoption.paths
```

The per-run checks stage runs every entry in `checks` and then each path check whose
list covers a path the change touches, in the order written, under the same
stage bound, in the same environment, and to the same effect: a path check that
fails is a failing check, handed to the developer to repair like any other, and
one that passes is a check result the review is shown beside the rest. A change
that touches nothing on a path check's list does not run it. The run's record
and the item's notes say which path check the stage added and which changed
path added it, and name each one it did not run as touching nothing its list
covers, where they say what the checks were narrowed to.

The list lives beside the thing it describes rather than in this file, and a
change that edits it runs the check whatever the edited list says. Otherwise
the author of a change could narrow or empty the list and switch off the check
meant to hold that change; so a change to the list costs that change one run
of the check, and for every other change the list reads as the target branch
holds it. It takes the part of a `.gitignore`'s syntax everybody already
reads: one pattern a line, blank lines and `#` comments ignored; a pattern with
no `/` matches any component of a path, so `*_test.go` is every Go test file; a
`/` anchors a pattern at the repository root; a trailing `/` means a directory
and everything under it; and a leading `!` takes back what an earlier line
covered, the last matching line deciding. A list that cannot be read — missing,
or carrying a line that is not a pattern — runs its check rather than passing it
over, because the checks stage has no declaration to skip it on, and the record says so.

A path check runs with the provider CLIs hidden from its search path, like
every other check, unless it sets `needs_provider_clis: true`. That is for a
check whose whole point is how the harness drives a real provider CLI, such as
`make codex-resume`, the Codex native-resume test and the other Codex tests
that start the real CLI
([where it runs](check-environment.md#the-environment-a-check-runs-in)); it lifts the hiding for that check
alone, and gives no agent anything.

```yaml
path_checks:
  - command: make codex-resume
    paths: scripts/codex-resume.paths
    needs_provider_clis: true
```

Path checks are not landing checks and are not narrowed: a landing runs
`landing_checks` alone. An entry with no command, or with a `paths` that is
absolute or leaves the repository, is refused when the configuration loads.

### The document checks

A design, a decision record, a part description, or the goals a role writes
and the harness confirms lands through a reviewed run of its own, a document landing, with no
developer in it ([documents written in conversation](../documents/writing-a-document.md)). Those runs
are counted apart from the developer slots: at most
`execution.document_landings` of them go at once, two unless you say otherwise,
and none of them takes or waits for a developer slot, so a document is never
stuck behind development work and no development run waits on a document.
Their checks still run through the same check runner as every other run's, so
whatever bounds the machine's checks bounds theirs.

```yaml
execution:
  document_landings: 2
document_checks:
  - go test ./internal/terms ./internal/doclink ./internal/artifact
```

`document_checks` is the list a document landing runs in place of `checks` and
`path_checks`: the tests that read the governed documents, rather than the
whole suite and never a race check. A project that declares none has its
document landings run `checks` and the path checks the change adds, exactly as
every other run does. `yoyo init` writes `document_checks` as
`yoyo artifact check` for a project that names none: it reads every governed
document and the document tree under the overview and exits non-zero on a
defect, in a project in any language, because the harness runs it with its own
`yoyo` in the candidate's checkout. Run inside a worktree of the repository the
configuration names, it reads that worktree, whether the configuration names
the repository by a relative or a full path, so a run is judged on its own
change. What the shared checkout, the target branch as this machine holds it,
already fails is listed apart, as defects the change did not add, and fails
nothing; only what the change adds fails it. It is not added to `checks`, because a
developer's change may not touch these documents. `yoyo doctor` reports, under
`document-checks`, a project whose `document_checks` does not run it, naming the
line to add; a project that keeps its documents in a companion intent
repository lands them there under that repository's own checks and is not
asked. A test that reads the documents and is missing from the
list is caught by `landing_checks` on the target branch, if you run the whole
suite there; add it to the list then. The record of the checks a landing
passed names the digest of the list it ran, and its promotion refuses that
record if the list in force has changed since.

Only a change whose every path lies inside the artifact homes — `product.specifications`
with its goals, `product.designs`, `product.decisions`, and
`product.invariants`, each home's `README.md` included — or inside
`docs/parts`, where part descriptions are filed, takes this route.
Anything else is refused from it before any check runs. Independent review and
the promotion through the pull request, and the merge queue where it is on,
are the same as for any run. With `execution.merge_queue` on, the document's
run admits it to the queue and ends, and the queue checks its candidate with
`document_checks` where you declare any, and with `checks` whole where you
declare none; a candidate the queue refuses ends the run with nothing handed
to a developer, and the document goes back to its owner as any document that
did not land does. An entry with no command is refused when the
configuration loads, and `document_landings` may not be negative.

### The checks the merge queue runs

With `execution.merge_queue` on, the harness's merge queue runs checks on the
candidate it lands. A project that says nothing has every configured check in
`checks` run whole on exactly the candidate commit. `merge_queue_checks` names
the ones the queue runs instead: each must be a command written exactly as
`checks` writes it, and each is run whole on exactly the candidate commit.
The list and its digest are recorded with the candidate's evidence, and a
candidate lands only on the list in force when it lands.

```yaml
checks:
  - make test
  - make race CHANGED_GO_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"
main_checks:
  - make race
merge_queue_checks:
  - make test
merge_queue_race_check: make race CHANGED_GO_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"
```

`merge_queue_race_check` is the one check the queue adds to the list for a
candidate that needs it. It must be a configured check and must be left off
`merge_queue_checks`, which it needs. The queue adds it when the change's
approved head has no passing result of it and the change touches Go packages.
It is run after the declared list passed and is told only the packages the
change touches, through `YOYODYNE_CHANGED_GO_PACKAGES`, so no change lands
without a race check on its own code. A change whose run recorded a passing
result over the approved head, or whose record says it touches no Go package,
is not checked by it again. Where the record cannot say, the check is added.

A change whose own run narrowed its checks leaves the whole pass to the queue,
as before. It lands only where the queue ran the declared list whole on the
landing commit, every check on it passed, and the approved head carries a
passing race result or the queue ran the narrowed race check; anything less is
refused at the landing. Leave the race check off `merge_queue_checks` only once
`main_checks` runs it on the branch, as [the checks run on main](where-checks-run.md#the-checks-run-on-main) says. The queue's checks of a confirmed document
are `document_checks`, not these.

With checks on CI on (`execution.ci_checks`, [checks on CI](where-checks-run.md#checks-on-ci-executionci_checks)) and the project publishing,
the queue runs neither list on a change's candidate: it runs the quick checks
`execution.ci_checks.local` names, and GitHub's required checks on the
candidate's own commit stand in for the rest, as the next section says.

### The companion intent repository's checks

A confirmed document whose home is a companion intent repository
(`intent.repository`) is landed by a run cut from that repository's target
branch, not from the project's code. That run runs `intent.checks` and never
`checks`, `document_checks`, `landing_checks`, `path_checks`, or `install`,
because those are the code repository's commands, and a repository that holds
only documents has nothing for them to build or test.

Where the intent repository is not at the path `intent.repository` names, the
harness has nowhere to cut that run. The confirmed document stays saved in the
conversation that wrote it, and `yoyo status` lists it on the needs-a-human
line as a decision a role made that needs your hand: it names the document,
the work item it answers, the repository and file it goes to, and how long it
has waited, and that work item is not listed as waiting on the architect
meanwhile. Commit the document there yourself, or put the repository where the
configuration says and the harness lands it once it next starts; the entry
clears once the conversation finds the document in place.

When you name no list, the run uses two commands:

```yaml
intent:
  checks:
    - yoyo artifact check --intent .
    - yoyo goals check --intent .
```

`yoyo artifact check` reads every governed document, its index, the links
written in them, and the document tree under the overview, and exits non-zero
on a document that is malformed or a tree rule that is ready to hold
([the document tree check](../documents/keeping-documents-true.md#the-document-tree-check)).
`yoyo goals check` reads the goals the same way `yoyo goals list` does and exits
non-zero when a goals document could not be read, a goal is not linked to the
brief, or a goal is not written on one line.

Each command runs in the run's own checkout of the intent repository, with
`YOYODYNE_CONFIG` naming the project's configuration, which the harness sets.
`--intent .` points the command at that checkout, so it reads the candidate
document rather than the checkout the configuration names.

To use a list of your own, write it in the configuration kept in the project's
directory in the machine home, under `intent:` beside `repository:`:

```yaml
intent:
  repository: intent
  checks:
    - yoyo artifact check --intent .
    - yoyo goals check --intent .
    - ./scripts/spell-check.sh
```

A list you write replaces the default whole, so keep the two commands above if
you still want them. An entry with no command is refused when the configuration
loads, and so is `intent.checks` in a configuration with no `intent.repository`:
the list is what a landing into the companion intent repository runs, so it means
nothing without one. An entry may be named in `execution.heavy_checks` like any
other configured check.

### A check that could not run

A check can end a third way besides passing and failing: it could not run at
all. The tool it drives is not installed where the harness runs its checks, or
the service it talks to cannot be reached from there. Such a check has judged
nothing about the change, and a developer cannot repair a missing tool, so
treating it as a failure would spend repair attempts on a cause no change can
fix.

A check says it could not run by printing a line that begins
`yoyo check could not run:`, followed by the reason, on either stream, and
exiting non-zero:

```sh
command -v codex >/dev/null || {
  echo "yoyo check could not run: codex is not installed on this machine" >&2
  exit 1
}
```

It is a line rather than a reserved exit status because a check is usually a
make target, and `make` replaces whatever status its recipe exited with by its
own; the line reaches the harness through any wrapper. A check that exits zero
passed whatever it printed, a check stopped at its time budget was stopped on
time, and the prefix with no reason after it is not recognized, so each of
those is judged as it always was.

A check the machine refused to start could not run either, without printing
anything itself. On macOS, while the Xcode licence is unaccepted or Apple's
developer tools are missing, `make` and the tools beside it exit
before doing anything (`make` with status 69) and print the same line for every
target. A check that exits non-zero with one of those lines is recorded as could
not run, with the reason `the machine refused to start it:` followed by the
line. Only those few known lines count; any other message is judged as the
failure it looks like.

A check that could not run:

- spends no repair attempt and does not stop the change: the checks after it
  still run, and if they pass the change goes on to review and can land;
- is said on the run as could not run, naming why: in the reviewer's evidence,
  in the run's notes on the work item, under the run in the list of recent runs
  `yoyo status` prints, and in the run's record as `check_stage.could_not_run` and
  `checks_passed.could_not_run`;
- makes no landing red: a landing check that could not run is named in the
  landing's line and the rest decide whether it is green.

A check whose output says a program could not be started for want of processes
or memory is judged by [the rule below](#a-check-the-machine-failed) instead.

A check that could not run lets a change go on only beside a check that ran
and passed. When every configured check could not run, nothing verified the
change, so it is not reviewed or integrated. Instead the run stops with the
cause `no-check-ran`: the item is blocked with a note saying no check verified
the change and naming each check and why it could not run, the branch and
worktree are kept, and the stopped run is put on the development manager's list.
No repair attempt and no review round is spent on it, and it counts toward no
hold on new work. A project with a single check meets this whenever that check
cannot run.

What stops every check is usually the machine, so every other ready item would
stop the same way. The session that started the run therefore says so once and
starts no new work.

Where the harness recognises the cause, the hold waits on a follow-up
(see [the follow-ups design](../../designs/follow-ups.md)). The causes it recognises
are an Xcode license nobody has accepted and a tool missing from the search
path. The follow-up carries a check the harness runs itself:
`xcodebuild -license check` passing, or the tool being found on the search path.
The watch session runs open follow-ups' checks at the top of its polls: an
environment check every 10 minutes, any other check every 5 minutes, one at a
time. Each check's result is recorded on its follow-up only when it changes, and
a check that cannot be run counts as not passed and says why. Once the check
passes, the harness closes the follow-up with the time, releases the hold,
starts work again, and says so. The message goes on the watch log `yoyo status`
prints and in the channel. The development manager, who waits on the follow-up,
is told by a report addressed to her, which is put in front of her next pass.
Nothing else re-checks the cause: no run is started to find out. The two
intervals are fixed for now. The settings the design names for them,
`follow_ups.check_interval` and `follow_ups.command_check_interval`, do not
exist yet; they come with the follow-ups' deadlines.

A provider whose login has lapsed is handled the same way. The outage waits on
a follow-up whose check asks the provider whether it is logged in, and is
cleared when that check passes. If the follow-up cannot be written, the outage
stands and the session says why; it does not ask the provider itself.

A cause the harness does not recognise gets no follow-up. For that cause the
session keeps the old behaviour: it starts no new work for the interval
`execution.usage_limit_unknown_reset_pause` gives (30 minutes by default). After
that it starts one run, however many developer places are free, to find out
whether the checks can run again, and starts nothing else until that run ends.
If the checks ran, work goes on as normal; if not, it holds again for the same
interval. The operator's own pause is never released by a follow-up.

A disk running out of space holds new work the same way. At every pull the
scheduler reads free space on the disks holding the state directory, the
repository and the temporary folder. When the one with least free space has
less than `execution.disk_hold_free_gib` (20 GiB by default), it places a hold
on new work and, in the same step, writes the hold's follow-up. It says so once
in the channel and on `yoyo status`, naming the disk and its free space. The
follow-up is the development manager's, because freeing space is hers to see
to, and it counts as priority 0 for its deadlines: back to her after an hour,
to the Lead Product Manager after four. While the hold stands, no developer
run, repair, continuation or document run starts, and no heavy check is given
a place, whether for a run's checks or the merge queue's. A run waiting for a
place keeps its developer slot and keeps waiting, and `yoyo status` says it is
held by the hold for low disk space. Runs already going carry on, the merge
queue goes on landing, and an item carried in a conversation whose document has
landed is still closed. A free slot meanwhile is recorded as left empty for a
hold on new work, which is not a fault.

The follow-up's check passes only once the disk has
`execution.disk_low_free_gib` free (40 GiB by default), the warning level and
not the hold level, so the hold does not lift and fall again around one
figure. The check runs every 10 minutes; when it passes the harness releases
the hold, says why, and starts work again. The development manager may also
close the follow-up with a reason, which releases the hold at the next pull,
with her reason said. The hold is kept only as its open follow-up, so a
scheduler that restarts finds it standing.

A real failure is still a failure: a check that ran and exited non-zero without
that line is handed back to the developer exactly as before, whatever another
check said. So is a check that printed the line and whose output also names a
failing test or package (a `--- FAIL:` line, a `FAIL` package line, and the
like): one step of it could not run and another ran and failed, or the code
under test printed the line itself, and a failure wins over the line.

Every change that goes on without a check is a change nothing checked that
way, and each run says so only on itself. So once the same check has been
unable to run on several changes in a row, `yoyo status` says so on its fourth
line, under the development manager, naming the check, how many changes, and
since when. A change the check runs on clears it, and so does changing the
check's command or taking it out of `checks` and `path_checks`, because a check
is known by its command:

```yaml
execution:
  could_not_run_before_status: 3   # the default
```

A run whose checks stopped before reaching the check neither counts toward the
number nor clears it.

Claude Code reports how much of each account's usage limits is used on nearly
every invocation, and Codex keeps the same figures in its session record. The
harness records the latest reading of each limit from both;
the Spend section of the dashboard and `yoyo status` show it as information. A limit
past this share used is also shown as degraded capacity among the dashboard's
factory problems, until a reading below it arrives or the limit resets. It
changes what is shown and nothing the harness does — the provider's own refusal
is still what stops work:

```yaml
execution:
  usage_window_degraded_percent: 90   # the default
```

### A check the machine failed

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

There is one exception. When the machine is short of processes and more than half
of them belonged to the check itself, the change filled the machine. The check is
an ordinary failure, handed back to the developer with the number of processes it
held and the machine's limit.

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

The merge queue follows the same rule, and its entries keep their places while it
waits. Past the 15 minutes, the development manager is told once and the queue
starts no candidate until the machine has room. After three reruns, the entry
leaves the queue with its change kept, nothing charged, and a report naming the
check. Neither hands the change back to its developer.

The rule covers a run's checks before review and before landing, and the merge
queue's. The tests of the environments a work item names, the checks run after a
change lands, and the regular run on the main branch are judged as before.

### Naming a failed check's failing tests

When a check fails, the harness can record which tests failed and which file
each one is in. It does not know any language's test output, so it learns this
from you: `failing_tests` says how a check's output names its failing tests.
A check you declare nothing for is recorded exactly as before.

```yaml
failing_tests:
  - checks: [make test, make race]
    test: '^\s*--- FAIL: (?P<test>[^\s/]+)'
    file: '^\s+(?P<file>[^\s/:]+_test\.go):[0-9]+: '
    group: '^FAIL\s+(?P<directory>\S+)'
    strip_prefix: example.com/shop
```

Each entry is a reading, and these are its keys:

- **`checks`** names the checks it applies to, the way
  `execution.heavy_checks` names them: `make test` is every configured command
  that is `make test` or begins with `make test` and a space. Where two
  readings name the same command, the longer name wins. A name that matches no
  configured check is refused when the configuration loads.
- **`test`** is a regular expression for a line that names a failing test. Its
  `(?P<test>...)` group is the test's name. If the same line also names the
  file, a `(?P<file>...)` group says so and `file` can be left out.
- **`file`** is an expression for a line that names the file the failing test
  above it is in, by its `(?P<file>...)` group. A line it matches when no test
  is waiting for a file is ignored.
- **`group`** is an expression for a line that ends a set of failing tests and
  says which directory their files are in, by its `(?P<directory>...)` group.
  Leave it out if the file names are already complete paths.
- **`strip_prefix`** is taken off the start of each directory `group` names, so
  a name the test runner prints, such as a Go import path, becomes a directory
  in the repository. A directory equal to it is the top of the repository.

Each expression is matched against one line of the output at a time, and uses
Go's regular expression syntax. An expression that does not compile, or lacks
the group it needs, is refused when the configuration loads.

The example above is the reading for `go test`. It prints `--- FAIL: TestName`
for each failing test, with a subtest counted under its test. It then prints
lines such as `    cart_test.go:12: ...` naming the file the test failed in,
and then `FAIL<tab>example.com/shop/internal/cart` for the package. Taking the
module path off the package gives internal/cart/cart_test.go. A runner that
prints the test and its file on one line needs only `test`. For pytest:

```yaml
failing_tests:
  - checks: [pytest]
    test: '^FAILED (?P<file>[^:\s]+)::(?P<test>\S+)'
```

**What is recorded.** After a check that ran and exited non-zero, the run's
record lists each failing test with its file, under
`check_failure.failing_tests`. The check's failure output, which goes to the
developer, the work item's notes and the development manager's list, says the
same in one line. A merge queue candidate that is handed back over a failed
check names the failing tests in the reason it is handed back with: each test,
the directory its file is in (for Go, its package), and whether the change
touches that directory, judged as described below against the paths the
candidate changes. The hand-back also keeps those tests whole and the last
4 KiB of what the check printed, with secrets removed, and gives both to the
run's record under `check_failure`, and the last 2 KiB of the output to the work
item's note and the development manager's list. The output is kept for every
check that failed, including one no reading applies to, such as `make vet`.
A required check GitHub runs is named from the failed job's log instead, each
test with its package, as [checks on CI](where-checks-run.md#checks-on-ci-executionci_checks) says. At most twenty tests are
listed, and the line says how many more there were.

**When the output cannot be read that way.** The reading is all or nothing. If
any failure in the output cannot be named as a test with its file, the record
says so and why, and lists no tests. Examples are a package that did not build,
a test binary that ran out of time, a test whose failure line points at a file
that is not a test file, or output that stops before the line saying where the
tests were. The check is then handled exactly as it would have been without a
reading.

**Whether the change touched them.** Where the tests were named, the run's
record also judges each one against the paths the change touched, under
`check_failure.touched_tests`. A test is touched when its own file changed, or
when any changed path is in the same directory as its file; a deleted file
counts, and so do both the old and the new path of a renamed file. The record
says whether the failure is confined to tests the change does not touch, and
why: that needs every failing test named with its file, none of them touched,
and at most five of them. Anything else is an ordinary failed check. The design
also lets a project's change-aware analyser add tests to the touched set, but
no setting declares one yet, so the path rule decides alone.

**Running those tests once more.** Where a run's check fails only in tests the
change does not touch, the harness runs those tests once more, on the same
commit, before any repair attempt is spent. It runs the check's own command
again under the check's own time limit, with the tests named in
`YOYODYNE_FAILING_TESTS`, one to a line: each test's name, then the directory
of each test's file as `./dir` (`.` for the top of the repository). It knows
nothing of your test runner, so a check narrows itself by reading the variable;
one that does not read it runs whole again. This repository's `make test`,
`make race` and `make test-macos` read it (`scripts/rerun-failing.sh`).

- The rerun is written on the run's record, under `untouched_reruns`, before it
  starts. Each check stage gets one per candidate commit: the checks before
  review, and the checks over the merge candidate before it is promoted. A
  restart of the harness finds the rerun it already spent and never grants a
  second for the same stage and commit. A new candidate commit starts again.
- If every rerun test passes, the check counts as passed, the checks after it
  run, and no repair attempt or review round is spent. The record keeps the
  first failure with its output beside the passing rerun, and the reviewer is
  shown every test that failed and then passed, with the first failure's
  output.
- If a test fails again, the tests that failed again are run once on the base
  commit the change was built on, in a checkout of that commit beside the run's
  worktree, made for it and removed afterwards whatever happened there. The
  project's install steps run in it first, and the check's own command is told
  the tests in `YOYODYNE_FAILING_TESTS` as for the rerun. It is written on the
  rerun's record, under `base`, before it starts.
  - If they pass on the base, the failure is the change's: the developer is
    handed an ordinary failed check whose output carries the first failure and
    the rerun's, and one repair attempt is spent as for any failed check.
  - If they fail on the base too, the target branch itself is failing: the
    change is not integrated, its branch and worktree are kept, no repair
    attempt is spent, and the run stops as `base-failing`, a cause outside the
    work that the hold on new work leaves out, with the item blocked naming the
    base commit and each test so the stop reaches the development manager's
    list. The harness files one warning report for her for each test that fails
    on the base, naming the test, its file and the base commit. Each says only
    that, so a later run that meets the same test is counted on the report
    already standing rather than filing another; because that matching ignores
    commit identifiers and numbers, a later base commit failing the same test is
    counted on the same report.
  - If the run on the base is stopped by its time limit, or cannot start — its
    checkout or install steps fail, or the run has no base commit recorded — the
    first failure is handled as an ordinary failed check.
- If the rerun is stopped by its time limit or cannot be started, the first
  failure is handled as an ordinary failed check, exactly as it would have been
  without the rerun.
- It is separate from the two runs again of a check stopped by its time limit:
  neither counts toward the other.
- The merge candidate is still checked whole before it is promoted, even where
  the checks before review already ran whole, so a test that passed only when
  run once more runs again before the change lands.

**Tests that keep doing it.** The harness counts, from the runs' own records,
how often each test failed and then passed when run once more on this machine.
A test that does so three times within seven days is shown on the dashboard as
needing the development manager's attention, until seven days pass without it
happening again. [The blocked list and the factory's problems](../blocked-list-and-problems.md)
says how the entry reads.

**When the check that failed ran on GitHub.** At the merge step, where GitHub
holds the merge for its required checks and they fail only in tests the change
does not touch, the harness asks GitHub once to run the failing jobs again on
the same commit, and leaves the merge waiting. It reads the tests from the
failing job's log, and only in the form `go test` prints them, so
`failing_tests` plays no part there and a check that prints anything else is
an ordinary failure. A check that fails on GitHub before review is not yet run
again this way. [The design for failures in tests a change does not
touch](../../designs/waiting-out-failures.md#2-a-check-that-fails-only-in-tests-the-change-does-not-touch)
holds the whole rule and what is still to be built.

A reading by itself only describes a failure: a check no reading names, or one
whose failing tests could not be named, fails or passes exactly as before.

`failing_tests` is a configuration key. A running part of the product on a
build from before it refuses a file that carries it, so restart the product
after upgrading and before adding it.
