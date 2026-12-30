---
id: what-the-checks-hold
kind: guide
title: What yoyo's checks hold a change to, besides its own code
covers:
    - internal/composition
    - internal/doclink
    - internal/terms
    - internal/governeddoc
    - internal/console
    - internal/authority
    - internal/rolecapability
    - CLAUDE.md
    - AGENTS.md
checked_at: 2639bbe3f810bb99ab6c78db0215b2a2fc866f23
built: built
parent: checks
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-07T01:48:12Z
    reason: Moved from docs/developing-yoyo.md when that guide was split by reader into four guides under docs/guides/developing-yoyo, each under 60 KB.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T15:13:51.594106Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5662, for document-5662.1 under the automatic approval policy
---
# What yoyo's checks hold a change to, besides its own code

Part of: overview > checks

For someone changing yoyo itself who is writing a test, adding output an
operator reads, or has a check failing on something other than the Go code. It
answers what a test may wait on, how a surface may use emphasis and where it
reads the work's state from, and what `make test` checks besides the code: the
documents, the shell, and every other kind of file the repository carries.
[Running the checks](running-the-checks.md) says how to run them.

## The files an AI session reads on its own

[`CLAUDE.md`](../../../CLAUDE.md) and [`AGENTS.md`](../../../AGENTS.md) are loaded by every
Claude Code and Codex session in this repository without being asked for,
developer runs included. They are the architect's: instructions to such a
session about how this repository is worked on — the checks, the tracker, where
scratch files go, what a background process must do. They state no product
intent. What the product is for and the standing rules every role works under
are in [the product home](../../product/README.md), which the files link, and a
change to one of those rules is proposed to the Lead Product Manager rather than
written into the session files.

The two are one file kept in two places, because each tool reads only its own
name. `make test` fails when they differ, and when either carries the section
`bd setup` writes between `BEADS INTEGRATION` or `BEADS CODEX SETUP` markers —
that section tells every session to use `bd` for all its tracking, which a
developer run cannot do, and nothing in `bd` can be told not to write it. So
running `bd setup claude` or `bd setup codex` here is followed by removing what
it wrote.

## Before you change how a run works

[What the delivery pipeline actually guarantees](../work/delivery-pipeline-baseline.md)
and [what a delivery run does outside itself, how it ends, and what no trace
holds](../work/delivery-pipeline-outcomes.md) enumerate the paths a run can take
and the boundaries it holds — the phases, the pause cases, the shared repair
budget and the counters beside it, the reconciliation actions, and the terminal
outcomes. They are the specification the
code never had, and are kept true by golden traces that record what each path
actually produced, so a change in behavior shows up as a diff rather than as a
document nobody re-read.

## A test never bounds a wait in wall-clock time

A test here waits on a signal it controls — a lock the test releases, a channel
something under test sends on, a budget or a clock the test advances itself —
and never on a length of time it hopes is long enough. No `time.After` guarding
a channel read, no deadline on a loop polling for a state, no sleep that gives a
goroutine a chance to have done something.

The reason is the machine these run on. The checks are applied to more than one
change at a time — a minute-zero probe overlaps a repair round, concurrent
seats run their race suites together — so load is the ordinary case rather than
the exception, and under the race detector at a load average past twenty a
five-second bound on a shutdown, a ten-second bound on a loop reaching a state,
and a thirty-second bound on a queued lock have each been reached with the code
working. Every one of those failed a change that never touched the package, and
each cost a repair round or a triage round on it. A bound that fails on load
rather than on the change is not a gate.

What a bound bought was a failure instead of a hang when the code is wrong, and
that is bought already: `go test` fails the whole binary at its own `-timeout`
with a dump of every goroutine, which names what was waited on and where. So a
test that would have hung waits instead, and a wait that never ends is reported
by something that reads the stack rather than a clock.

That `-timeout` is the one wall-clock bound the rule cannot remove, because it
is what replaces every bound it does remove — so it is sized for the loaded
machine rather than left at Go's ten minutes, which is a figure this repository
reaches without hanging. `TEST_TIMEOUT` in the `Makefile` is the whole of it, at
forty-three minutes. `internal/orchestrator` is what needs it: with a second
check stage running beside it, the package took 1,439 seconds under `make race`
and up to 1,170 seconds under `make test`
([the record](../../history/diagnoses/yoyodyne-ifd-429-69-orchestrator-test-limit.md)), and
on a busier machine `make race` has needed about 26.5 minutes, and later 40 to
46 minutes at load averages of 25 to 45, past the limit. So `make race` splits
that package's tests into `RACE_PARTS` parts, three by default, each its own
`go test -race` under the limit, run side by side with one `go test` for every
other package ([`scripts/race-run.sh`](../../../scripts/race-run.sh)). Each part but
the last runs the test names dealt to it, and the last runs everything the
others do not name, so every test still runs exactly once with the race
detector on; `scripts/race-run-test.sh` holds the script to that. Measured
side by side, the package as one binary took 1,395 seconds at one-minute load
averages of 10 to 50, and split in three its parts took 839, 940 and 963
seconds at load averages of 10 to 319. `RACE_PARTS=1` is the single run. The
figure stays under
[`execution.check_timeout`](../configuration/runs.md#how-long-a-check-may-take), which
load only ever lengthens, so a hang is still reported by `go test` with its dump
of every goroutine before the harness ends the check. This project's
configuration raises that limit from its thirty-minute default to forty-five
minutes as a stopgap, and forty-three is a minute of compiling and a margin
under it. The figure goes back to twenty-eight minutes when the work to split
that package lands or the check limit returns to thirty minutes, and a
package that grows until it needs more than the check limit allows is a
package to split, not a figure to raise again. GitHub's `test` and `race` jobs
are held above it the other way: each job's `timeout-minutes` in
`.github/workflows/ci.yml`, and in the jobs of the same names that
`.github/workflows/release.yml` runs before it publishes a tag, is at least the figure plus five minutes to check
out and set up Go, because a job cancelled while a package is inside its own
limit leaves a log naming no failing test.
`internal/cli/ci_job_limits_repository_test.go` fails when either job falls
below.

The shape that replaces a bound is one of three. Where the code under test
already says when it has got somewhere, wait on that: a claim returns its hold, a
process returns its result, and the test reads `<-done` with nothing beside it.
Where it does not say, give it a way to — a seam the harness never sets, that a
test fills with a channel or a step: the Slack sink's wait between passes, the
conversation store's word that a claim has queued, and the process runner's
total budget and its limit on how long a process may go without output are
each one of those, and each is a test driving
the thing it is about rather than polling at a millisecond and giving up at ten
seconds. And
where the claim is about promptness, read it off what happened rather than off
how long it took: a sink that was stopped before it started asked the workspace
nothing, and a descendant the group kill reached never wrote the marker it
would have written after its sleep. What remains wall-clock in those tests is
the code's own timer where it is the thing under test, which is not a bound the
test set and not one load can turn into a failure.

The same rule covers a test that launches a process and reads what it wrote,
and a suite in shell run from Go: the wait is for the process, and the working
directory is one the suite owns rather than a package directory beside a census
that will list what the shell leaves there.

One bound the rule does not reach is the harness's own on a local Git command.
It was a flat thirty seconds, and at a load average near forty that flat figure
killed `git worktree list` and `git status` in the middle of a suite that was
passing. So the figure is the idle machine's, and the manager scales it by how
far the one-minute load average exceeds the cores, per command and capped at
ten times (`internal/gitworktree`). That is the right figure for a run, and the
tests whose subject is it hold it there.

It is not a figure the other tests can run under. Under a full suite the scaled
budget has been reached by Git that was working — a replay killed at 66.8
seconds with the load at 36, a one-file checkout at 31 seconds near 50, and a
replay at the idle thirty seconds with the load at 11 to 13 on sixteen cores,
which the scaling reads as an idle machine — each in a test that passed in
seconds on its own. A lagging one-minute average does not measure what a
suite's own race binaries do to a Git command started beside them. And those
tests are about what Git and the harness do, never about how long Git took, so
the tests in `internal/gitworktree` and `internal/orchestrator` give every
manager they build a budget of their own, `testGitBudget`, ten minutes, and so
does a Git command a test runs beside one. So does the Git manager
`internal/review` builds, in a `testGitBudget` of its own. The tracker's
conformance checks in `internal/beads`, and its client tests that run a stub
`bd`, bound each command the same way, in `conformanceTimeout`, and the tests in
`internal/execution` that run a real process for what it saw or printed give
it `testProcessBudget`. Ten minutes catches a command that has hung, which any
figure does, and it sits under `TEST_TIMEOUT`, so the hang is reported as the
command it was. [The record](../../history/diagnoses/yoyodyne-ifd-429-11-git-budget-under-load.md)
has the reports this came from and the suite passing with the load between 34
and 54 on sixteen cores. What a suite is held to in total is still
[`execution.check_timeout`](../configuration/runs.md#how-long-a-check-may-take), which
is the operator's to set against the concurrency they run.

The rule was checked the way the failures arrived: `make race` ten times in a
row with a second `make race` looping beside it on the same tree, at one-minute
load averages from 13 to 59 on sixteen cores, twenty-one runs and no failure.
[The record](../../history/diagnoses/yoyodyne-ifd-389-race-beside-race.md) has the numbers,
and one thing worth knowing before repeating it: `make race` on an unchanged
tree is served from Go's test cache, so a repetition that is meant to execute
anything runs under `GOFLAGS=-count=1`.

The repetition was then run over `make check` itself — the whole gate rather
than its race half — and
[that record](../../history/diagnoses/yoyodyne-ifd-270-ten-checks-under-load.md) has those
numbers. `GOFLAGS=-count=1` covers it for the same reason: `make test` is
served from the cache exactly as `make race` is, so any repetition of the gate
that is meant to execute anything says so on the command line.

## A test never measures a fixed date against the real clock

A test that sets a fixed date and lets it meet `time.Now()` passes on the day it
was written and fails on some later day, on every machine at once, with nothing
changed to blame. Give the code under test a clock the test sets, and measure
against that.

`make test` finds the plainest form of it in this repository's own tests
(`internal/composition`, `fixeddates_test.go`): `time.Since` or `time.Until` of
a fixed date, or `Before`, `After`, `Equal`, `Compare` or `Sub` between a fixed
date and `time.Now()`, where a fixed date is `time.Date` or `time.Unix` with a
number written in the source, or a name in the same function or file given only
such a value. It cannot see a fixed date reached through a struct field, or the
real clock read inside the code under test, which is how most of these arise.
The reviewer is asked about those, and about each new or changed test's place:
whether it runs to completion in the developer's sandbox, on GitHub's Linux
checks, or in the daily macOS check of main, and whether it passes only within a
short time limit an idle machine meets and a busy one does not.

## What a surface may do with emphasis

This is the contract for anything that writes output an operator reads — a
command, a listing, the conversation, a run's closing lines, a message posted to
Slack, and whatever surface comes after them. It is recorded once, here, because
it was argued separately for the conversation, for the goals listing, and for the
reports listing, and three surfaces that agree by coincidence are not a
discipline. A new surface cites this section rather than deriving the rules
again.

The goal it serves is stated in [the v1 goals](../../product/goals/v1-goals.md#goals):
*the harness's surfaces read clearly: boundaries between topics and speakers are
visible, important findings stand out, and every distinction survives a terminal
that cannot render emphasis.* Every rule below is that sentence made checkable.

**A surface asks for a theme; it does not write an escape.**
`console.ThemeFor(out, os.Getenv)` is the whole of the question for a command,
and a conversation asks the console it opened. Both answer with a
`console.Theme` whose zero value dresses nothing, so a surface calls
`theme.Entry`, `theme.Detail`, `theme.State`, `theme.Severity`, `theme.Card`, or
`theme.Rule` unconditionally and the theme decides whether that is anything at
all. That is where a surface inherits the rest of this: no package outside
`internal/console` writes an escape into its output, and a surface reaching for
one has found something the theme should be taught rather than a licence to dress
itself.

**The words carry the meaning; the dressing only makes it findable.** Every
distinction the dressing draws is one the text already makes — a question ends in
a question mark, a group says `blocked (2)` in words, a goal that may no longer
be named is marked `[no longer active]`, a proposal says what it is proposing.
The test is mechanical rather than a matter of taste: strip every escape from the
output and it must say everything it said dressed. If stripping loses a
distinction, the distinction was never in the text and the layout is what has to
change.

**Where the words will not carry it, put a mark in them.** A report's severity is
`!!` for critical and `!` for warning, in the column before the identifier, so a
pile can be scanned down its margin and a critical report does not read like a
note on a terminal that may not be dressed at all. Reaching for a louder colour
instead is how a distinction ends up living only in the decoration.

**Emphasis is spent, not spread.** A note is dressed as nothing on purpose: a
listing where every line is coloured has no emphasis left for the line that
matters. The same reasoning is why structure is weighted rather than recoloured —
a heading, a bold run, and a listing's entries are the text's own emphasis, not a
kind of thing the harness is telling apart, so they leave the colours to mean
what they mean.

**The vocabulary is named, and the theme decides what it looks like.** A surface
names `console.StateBlocked` or `console.SeverityCritical`; it does not choose an
orange. That is what keeps blocked work the same colour in `/status`, in a run's
closing lines, and in a listing, and it is why the set is fixed rather than free
text.

**Permission is all or nothing, and it is asked rather than assumed.**
`NO_COLOR`, a `TERM` that says `dumb` or says nothing, and a stream that is not a
terminal each suppress every escape there is — the colour, the rules, the cards,
the bell, the window title — and with them anything that depends on there being a
moment at which something unprompted can be written. Somebody who asked for an
undecorated conversation asked for all of it, which is why `Theme.Permitted` is
one question rather than several.

**Machine-readable output carries none of it.** `--json` states a severity as a
field, and dressing it would be corrupting the field. The same goes for anything
else written for a program to read.

**A surface that is not a terminal holds the same contract in its own
materials.** Slack has no ANSI, so severity is said in words there — a `critical`
says "Critical" — and an ordinary fact carries no marker at all, which is the
words carrying the meaning and emphasis being spent rather than spread, in a
medium that renders emoji instead of escapes. A future dashboard inherits the
reasoning, not the escape codes.

What an operator is told they will see is written where they read it — [the
conversation on a terminal](../conversation/slack-and-the-terminal.md#what-the-conversation-looks-like-on-a-terminal),
[the goals listing](../documents/goals-and-staleness.md#goals-and-what-work-serves-them), [what a
report looks like](../reporting/what-agents-report.md#what-agents-report-and-where-it-reaches-you), and
[severity in Slack](../slack/slack-channel.md#what-it-posts). Those describe what
one surface does; this section is the rule they are each an instance of, and it
is the one a new surface has to satisfy.

## Where a surface reads the work's own state from

A surface that answers a question about the work reads the answer from the shared
read model in [`internal/readmodel`](../../../internal/readmodel/standing.go), and never
from a second reading of its own. That is the architect's standing ruling rather than a
per-surface preference, and it has two halves worth naming where somebody will
meet them:

- **Decision 5 of the Slack reporting design.** A question asked in a thread is
  answered by the harness from the read model, under the exception that design
  states; anything that needs a role's judgement instead routes as a turn into
  that role's durable conversation once the conversational client lands. So a
  surface may read to answer, and may not decide.
- **The `surfaces-project-one-read-model` invariant.** Every operator surface
  projects the one derivation, reimplements none of it, and keeps no state of its
  own. Two surfaces computing one answer differently is a disagreement only the
  operator can settle.

What that decided most recently: a Slack reply settling the pause on its own item
without naming it has to know which directives are holding that item, and it asks
`readmodel.Pausing` — the same reading the run pipeline enforces on. The sink's
own `Directives` interface stays the two write methods it was drawn as, because
widening the half that records directives into one that also reads them would put
a second authority over the record in the reporting process.

A surface acting on a reading says how far the thing it acted on reaches. A
directive recorded against no work item holds every item in the product, so a
thread that settles one has lifted a pause on far more than the item it is about,
and the acknowledgment says so — a reader has nothing else to tell them, because
the thread they are in is about one item.

## What `test` checks besides the code

Some of what `make test` runs is not about the Go code at all: it reads this
repository's own documents, it executes the part of the build that is shell, and
it holds every other kind of file the repository carries to something, so a
mechanical defect in any of them fails a check instead of costing a reviewer a
paragraph or waiting for the day it matters. Each one exists because a reviewer
wrote that paragraph, more than once, and because the thing being checked is one
nobody can verify by eye — a relative path resolves only against the directory
layout, a `#fragment` names a heading through a slug nothing writes down, and no
Go check has ever run a line of bash.

| What fails | Where it lives | What it means |
| --- | --- | --- |
| A link in any Markdown file here resolving to nothing — a path that is not in the repository, or a fragment naming a heading the target does not carry — or a fragment cited from Go, YAML, or shell source naming a heading the document it names does not carry | `internal/doclink` | Fix the link, or the heading it points at. Links are read a paragraph at a time, outside code blocks, so one whose text wraps onto the next line is checked, and reported at the line its address starts on. A link written in a file under docs/history is not checked, because a file there is never edited and rightly points at what was there when it was written. Absolute URLs are not resolved: they are somebody else's to keep working, and reaching for one would put the network in a deterministic check. The exception is a URL naming this repository's own forge home, derived from go.mod's module path — the repository root carrying a fragment, which is a link into the README because that is where the forge renders it, and a file in the blob view. That spelling is not somebody else's and it is the one a document has to use when it is read outside a checkout: `.github/release-notes-preamble.md` points at `README.md#getting-started` that way, and it is appended to the notes of every release already published, which no change here can correct. Anything else under that home — a release, a pull request, an issue — is the forge's own furniture and stays unresolved. Source is read for citations because prose is not the only thing that names a heading: `docs/configuration.md#checks` is written into every `.yoyodyne/config.yaml` `yoyo init` has ever generated, on disks this repository cannot reach. A cited path is resolved in the three spellings one is written in — from the repository root, from the citing file's own directory, and inside a forge blob URL — so `../README.md#further-reading` in a script counts like `README.md#further-reading` in a Go string. A citation naming a document this repository does not have in any of the three is passed over rather than reported — a fixture written to be broken is a path too, and guessing would be worse than saying nothing — so a fixture in a test must name a document this repository has not got, which is the convention the fixtures in `internal/doclink` keep. A link naming a file or folder the change moved or deleted — one there at the commit the change starts from, its merge base with `origin/main` — fails wherever it is written outside docs/history, a file no developer's change may touch included, because a document written through a role's conversation has its links checked before it is filed, so such a link was broken by that move or deletion: put the file back, and move it once the document's owner has pointed the link at the new place. A link written in a file no developer's change may touch — under an artifact home or `.yoyodyne` — whose fragment names a heading its file does not carry, or that names a file an earlier change moved, is escalated rather than failed; see [what these checks report and do not fail](#what-these-checks-report-and-do-not-fail). Where the check cannot read the project's configuration, as can happen in the forge's fresh clone, it takes the artifact homes at their defaults rather than none, so the same link is escalated in every checkout of a commit and not failed only in some. |
| A report about this repository's own goals that names no place to open — a goals document that could not be read with no path beside it, a goal whose link upstream does not hold and that does not name the document it is written in, a wrapped goal with no file and line, an identity two active goals carry that does not say which documents state it, or a recorded brief the collected goals do not say where to find | `internal/goal` (`goal_test.go`) and `internal/cli` (`goals_repository_test.go`) | Carry the path, the artifact, or the line into the report. Nothing about what the documents themselves say fails here, which is [the decision below](#why-nothing-a-goals-document-says-reddens-this-build): a goal written across more than one physical line, a goal that has not said yet what it supports, a goal naming a brief claim the brief does not state, a goals document stating no goals, a repository with no active goal, a brief stating none, and a configured artifact home nobody has created are all reported by `yoyo goals list` and carried into `yoyo release`'s goals check instead. The artifacts `goal_test.go` loads to read the goals from are held the same way: a `supports` entry naming nothing, an artifact nothing connects to the brief, and a revision under a role that does not own the document are escalated rather than failed — see [what these checks report and do not fail](#what-these-checks-report-and-do-not-fail) — and only a document the loader cannot read fails there. |
| A document under `docs/product`, `docs/designs`, or `docs/decisions`, or an invariant under `docs/decisions/invariants`, that the harness's own loader refuses to read — or a load of those homes, as the configuration names them, that reads no artifact of some kind this repository ships, or no active invariant | `internal/cli` (`governed_documents_repository_test.go`) | The loader and the documents it governs disagree, and the failure names the file. If a change to the loader or to what `Validate` accepts caused it, that change is what broke: every other artifact and invariant test reads a synthetic store, so this is the only check that sees the documents this repository actually ships. If an edit to the document caused it, fix the document. What the documents say about each other — a `supports` link that does not hold, a revision recorded under a role that does not own the document — is logged here and not failed, for [the same reason](#why-nothing-a-goals-document-says-reddens-this-build) as the goals rows, and `yoyo artifact list` reports it. |
| A coined term in a document under `docs/product`, `docs/designs`, or `docs/decisions`, or in a string literal of `internal/cli`, `internal/chat`, `internal/notify`, `internal/slack`, `internal/readmodel`, `internal/dashboard`, `internal/directive`, `internal/goal`, `internal/backend`, `internal/config`, `internal/orchestrator`, `internal/runstate`, or `internal/triage`, or in the dashboard's assets, or in a persona — the templates under `internal/config/builtin` and the copies a project binds under `.yoyodyne/personas` — that [the register](../../terms.md) does not define — or a compound word nothing accounts for anywhere a person or a role reads the harness's words — or a register entry with no definition, no place of use, or a second row for a term already listed — or a term the register lists as replaced written anywhere in a shipped persona, a role contract, or a pass prompt, outside the quoted example of what not to write | `internal/terms` | Write the ordinary word, or add the entry. The register decides and the check only reports: adding a row permits a term and removing it refuses the term again, neither of which is a change to any code; a replaced term's row may name the governed documents that still carry it while their owner amends them, and those are excused for that term and nothing else is. A row still naming a document that no longer carries its term does not fail: the test logs it as ready for the document to come off the row, because the change that rewords the document may be one that may write only that document. Frontmatter, fenced blocks, struct tags, string literals with no space in them, and a document's code spans with no space in them are not read — a revision's recorded reason is what somebody decided in their own words, a fenced block is code, and a struct tag, a one-word literal or a code span such as `usage-window` is a key, a file name, or a cause a record is filed under. The phrase written as words, in prose or in a code span with a space in it, is still read. A few names written with a replaced term keep their names, because a person or a role types them or the harness stores and checks them — the reason `human-gate`, the `yoyo gate` command, a file path such as `docs/designs/needs-design-gate.md` — and `terms.KeptNames` lists them; the term is refused everywhere else. A wording a durable record already carries, which a newer build has to go on reading, is excused as that exact literal in the one file `terms.RecordedValues` names for it, and the excuse is reported once the file no longer carries it. A replaced term's row may excuse a bound persona copy as it excuses a governed document, because the copy is the project's to change; a template under `internal/config/builtin` is never excused. A term of more than one word is looked for however its parts are spaced, so a hyphen, a doubled space, or a line wrap between them does not get one past the check, and a row permits every spelling of its term rather than the one the row happens to write. A new compound is refused by [the rule below](#what-the-terms-check-counts-as-a-new-term); an ordinary word given a new sense has no shape a check can see, which is why the reviewer persona carries the same rule as a finding class. |
| The documents this repository carries to its own Lead Product Manager as [what the product ships](../configuration/artifacts.md#what-the-lead-product-manager-sees-besides-them-and-what-it-does-not) adding up to the ceiling on that set, one of them no longer being where the set names it, or the set no longer fitting the briefing beside the specifications and the bounded sections | `internal/contextbundle` (`product_test.go`) | Reaching the ceiling is a product decision rather than a documentation edit: the set is carried in full by the Lead Product Manager's decision, and the constant's comment says what carrying it costs at the ceiling and names the work that reduces it. It is the one row here that warns before it fails — `make test` prints the set's size after the suite, and a `WARNING:` line for the length of the margin under the ceiling, because `go test ./...` discards what a passing test says. A path that stops resolving is a document the Lead Product Manager silently stops being given, and a set that passes its ceiling and still does not fit the briefing is the specifications having outgrown the reserve, which the failure says. |
| A place the harness enforces role authority that [the authority inventory](authority-inventory.md) does not list, or a listed check whose declaration has moved or been renamed | `internal/authority` | Add the row, or correct the one that moved. The inventory is the statement of what the harness authorizes today and the ground truth the capability registry re-expresses, so an authorization site nothing lists is authority nobody wrote down. The document decides and the check only reports: adding a row lists a check and moving one to [not an authority check](not-authority-checks.md) excuses it, neither of which is a change to any code. What the sweep can recognize is a floor — a function that names a role and refuses, a name carrying `authoriz` or `authorit`, and the `protect`, `independen`, and `lease` boundaries — so a check outside all of those is still a reviewer's to catch. |
| A place that ends a developer run, a typed cause outside the work or stop class, or a bound's source value that [the run-stop inventory](../run-stops/run-ending-sites.md) does not account for — or a listed site that moved, changed count, or disappeared | `internal/orchestrator` (`run_stops_inventory_test.go`) | Account for the new stop, its budget cost, and what remains of the change, or correct the stale row. The sweep counts ending calls and status writes per declaration, so another stop inside an already-listed function also fails; recognized syntax that does not end a run is listed separately with its reason. |
| A row of [the authority inventory](authority-inventory.md) that the role-capability registry neither expresses as a capability question nor names as a gap | `internal/rolecapability` | Answer the row: write the question a call site would ask instead of the role's name, or the reason there is not one yet. The registry is the inventory said once more in capabilities, so a check nobody re-expressed is one the conversion would silently drop — and a gap written down is the honest half of the claim, which is why an unanswered row fails and a gap does not. |
| A place in the Go sources that reads what became of a directive — `Resolved()`, or the `ResolvedAt` behind it — that the audit in `internal/directive` (`disposition_audit_test.go`) does not list, or a listed reader that has moved, gone, or changed how many times it reads | `internal/directive` | Add the row, or correct the one that moved, saying what the read means where it sits. `Resolved` is has-a-disposition and `InForce` is still-applies: a standing instruction carries an outcome the moment somebody records what came of it and goes on applying until the operator withdraws it, so a filter that asked `Resolved` to find out what still constrains work would retire that instruction as soon as its first item was admitted, silently. The audit is the list of every reader and what each one meant by reading it; the sweep is a floor rather than a fence, because it recognizes the call and the field by name, and a reader that reaches the same question another way is still a reviewer's to catch. |
| A place in the Go sources that refuses a record for carrying a field it does not know — a call to `DisallowUnknownFields`, or to the run store's `decodeStrictly` — that the audit in `internal/runstate` (`strictdecode_audit_test.go`) does not list, or a listed site that no longer refuses anything | `internal/runstate` | Decide which the new site is. A read that only says what a record holds — a listing, a dashboard panel, the Slack sink, a command that shows one record — goes through the tolerant door (`decodeTolerating`, or a store's `Read`) instead, because a strict one there stops reporting for as long as a record a newer build wrote stands. A read that precedes a write, or one whose refusal is a visible failure somebody is owed — an agent's reply held to its block, a gate that declines to proceed on a record it can only read part of — is listed with which it is and why. The sweep is a floor: strictness reached another way, such as a `Validate` refusing a value it has no word for, is still a reviewer's to catch. |
| A durable field that [the delivery-pipeline baseline](../work/delivery-pipeline-baseline.md) or [its second half](../work/delivery-pipeline-outcomes.md) states, that no recorded trace carries, and that [the not-covered section](../work/delivery-pipeline-outcomes.md#what-this-baseline-does-not-yet-cover) does not name | `internal/orchestrator` (`baseline_test.go`) | Record a trace that carries the field, or name it in the gap list. The document promises a parity harness that what it does not measure is written down, and that promise was broken three times running while every check was green, because nothing but a reader was holding it. The sweep is a floor: it recognizes field names, so an ordering or a refusal the document states in prose alone is still a reviewer's to catch. |
| A recorded delivery trace that no parity scenario walks, or a scenario whose transcript the trace does not evidence | `internal/orchestrator` (`parity_test.go`) | Write the transcript the trace evidences, name why no built-in definition can express that path, or fix the definition. The built-in workflow definitions are the delivery loop as data, and the only thing that makes them the pipeline rather than a plausible state machine is that every frozen path walks through them. A trace nothing walks is measured by nothing and looks exactly like one that passed. |
| This repository's own copy of the delivery definition, `.yoyodyne/workflows/delivery.yaml`, differing from the built-in it was copied from anywhere but a transition the built-in routes and the copy does not route at all | `internal/orchestrator` (`definition_repository_test.go`) | Carry the change into both files, or, if the divergence is meant, change the test that holds them together. This project keeps its own definition like any other project does, so its runs execute the copy while the parity harness measures the built-in; editing one alone would leave the two measuring different sequences with nothing saying so. The one difference allowed is a transition added to the built-in and not yet adopted by the copy, which is a protected path: the test names each one in its log, and `yoyo config drift` reports it as available. Comments are not compared — the decoded definition is what the digest an instance pins is taken over, and the copy carries a header of its own. |
| Once every document in the tree names a parent: a parent that is not a document in the tree, a loop, a document the overview does not reach, a document over its level's size limit, a part description, or a document split out of another, covering code outside its parent's covers, or a code file covered by two part descriptions by equally specific entries — and from the start, a file under docs/history that no longer holds what the landing that added it put there — its adding commit with the commits straight after it that carry the same `Run:` line, judged at the last of them — or that an uncommitted change edited or deleted | `internal/cli` (`document_tree_repository_test.go`), with the rules in `internal/doctree` | Place, link, split or narrow the document it names; for the history folder, put the file back as it was and add a new file naming the one it corrects. While a document is unplaced the tree rules are logged and fail nothing, and three stay logged only for good: code no part description covers, a `Part of` line that no longer matches, which the harness mends, and a parent that does not link to its child, because the two land separately. An edit later put back exactly passes, and a file the change in hand adds may be finished over several of its own commits. A checkout without the commit that added a file says it could not tell for that file rather than passing it. `yoyo document tree` prints the same findings; [the document tree check](../documents/keeping-documents-true.md#the-document-tree-check) has the rules. |
| No artifact recorded at all in this repository, or a kind this repository files that no role owns | `internal/cli` (`artifact_repository_test.go`) | That is the reader looking in the wrong place, or the ownership table in `internal/artifact` disagreeing with itself, which is code. What the same test reads about a document that loaded — a `supports` entry naming nothing, an artifact reaching no brief, a revision recorded by a role that does not own the document — is escalated rather than failed; see [what these checks report and do not fail](#what-these-checks-report-and-do-not-fail). |
| A claim in the release verb's own suite, [`scripts/cut-release-test.sh`](../../../scripts/cut-release-test.sh), that no longer holds | `internal/cli` (`release_repository_test.go`) | Read the claim it named and fix `scripts/cut-release.sh`. The verb is shell, so no other check here executes it, and its value is entirely in cuts it refuses — a refusal first exercised on the day it was needed is one nobody had. |
| A claim in the notes writer's own suite, [`scripts/release-notes-test.sh`](../../../scripts/release-notes-test.sh), that no longer holds | `internal/cli` (`release_repository_test.go`) | Read the claim it named and fix `scripts/release-notes.sh` or `scripts/release-body.sh`. The same argument as the row above, for the other half of the release path: what a release page publishes would otherwise first execute during a publication. |
| The release verb excusing from its clean-tree check a derived export that a run does not declare as churn the primary checkout may acquire | `internal/cli` (`release_repository_test.go`) | Either declare the path in `AllowedPrimaryChanges` as well, or take it back out of `derived_exports`. The containment is one-way on purpose: a run may come to tolerate a path the cut has no business leaving dirty under a tag, so widening the run's list alone is fine and widening the cut's alone is not. |
| A shell file a shell will not parse — every `.sh` here, the tools in `bin`, and the hooks the tracker installs | `internal/composition` | Fix the syntax. Parsing is `bash -n`, which reads a script and runs none of it, so it is safe to point at the release verb and the getting-started walkthrough. It is the floor rather than the gate: shell with a suite gets executed as well. |
| A claim in the install script's own suite, [`scripts/install-test.sh`](../../../scripts/install-test.sh), that no longer holds — including the `dist` target and [`scripts/install.sh`](../../../scripts/install.sh) disagreeing about the platforms a release covers, the archive's name, what it holds, or how `checksums.txt` is written | `internal/composition` | Read the claim it named and fix `scripts/install.sh`, or the Makefile line it drifted from. The script is the README's first line and the one part of the install path that is not the binary, because it is the part that fetches the binary; the suite runs it against a fabricated release and a fabricated machine — `curl` and `uname` are stubs on `PATH`, the releases are files under a temporary root — so a platform with no release binary, a download that does not match the published checksums, a `PATH` the binary is not on, and a missing prerequisite are executed rather than asserted, with no network and no published release. The fixtures are packaged the way the installer unpacks, so they cannot disagree with it; the Makefile is the one place the two can drift, and the last block of the suite compares them directly. |
| A YAML or JSON file that does not decode | `internal/composition` | Fix the file. What each one means belongs to whatever reads it — Claude Code, Codex, the tracker, the harness — but one that nothing can parse is this repository's defect whoever owns the schema, and it is not a defect a reviewer reading a diff reliably sees. |
| A workflow that is not shaped like one — no trigger, no jobs, or a job with no runner or no steps | `internal/composition` | Fix the workflow. Decoding is not enough for these: the release workflow is triggered by a tag push, so what is wrong with it would otherwise first misbehave during a real publication. |
| A page the dashboard's script draws from the fixtures under `internal/dashboard/testdata/fixtures` differing from the render recorded under `internal/dashboard/testdata/renders`, a section of the page that reaches none of its four states in any scenario, or a fixture that is not the read model's own shape | `internal/dashboard` (`page_test.go`) | Look at the diff, and if the change to the page was meant, rerun with `-update-renders` and commit the renders with the change. The renders are the evidence a reviewer is handed for each section in each state, so they change when the page does and not otherwise. The script is run by `node`, which this check looks for on the `PATH` and fails without, naming it: a machine without Node compares no renders at all, so passing there would say nothing about the page. The one environment that skips instead is one declaring its own absence of Node in `YOYODYNE_NODE_UNAVAILABLE`, which nothing here sets — see [what a checkout needs besides Go](running-the-checks.md#what-a-checkout-needs-besides-go). Either way the fixtures' shape and the routes are held. The fixtures are decoded refusing unknown fields, so a field the read model stops carrying fails here rather than leaving the renders showing a page nothing can produce. |
| `CLAUDE.md` and `AGENTS.md` differing by a byte, either one carrying the section `bd setup` writes, or `CLAUDE.md`'s opening no longer saying it is the architect's instructions and linking the product home | `internal/composition` (`sessionfiles_test.go`) | Make the change in both files, or remove what `bd setup` wrote. See [the files an AI session reads on its own](#the-files-an-ai-session-reads-on-its-own). |
| A file no content class recognizes, a class that recognizes nothing, or a class crediting its coverage to a check the project no longer declares | `internal/composition` | Write the class, retire it, or say what covers it now. This is the audit rather than a gate: it holds what this repository is made of against what its declared checks actually exercise, so a new kind of content cannot arrive covered by nothing and unnoticed — which is how shell got here. |

Fixtures written to be malformed on purpose are not walked: anything under a
`testdata` directory is skipped, along with `.git`, `.dolt`, `dist`, and
`node_modules`. A path written in code formatting under one of those last four,
such as `.git/index.lock`, is not checked either. Git tracks nothing there, and
`.git` is a file in a worktree but a folder in a fresh clone, so the same guide
gets the same answer in every checkout. A path under `testdata` is still
checked, because Git tracks it.

A path written in code formatting counts as there only when Git carries it:
tracked, or new and not ignored, as a change's own files are before the harness
commits them, and still on disk. A file that is on disk but ignored, such as
the yoyo binary `make build` writes into the bin folder, is reported as not in
the repository, the
same on a machine that built it as on GitHub, where nobody did; so is a
committed file since deleted. A root that is not in a Git checkout has no commit
to answer for, so there the disk decides.

### What these checks report and do not fail

Some of the checks above read this repository's governed documents — the brief,
the goals, the designs, the decision records, the invariants, and the index at
the door of each of their homes — and some of what they find there is escalated
rather than failed: a `supports` entry naming a document nobody wrote, an
artifact reaching no brief, a revision recorded by a role that does not own the
file, a home whose index is missing or has stopped answering, and a link in a
file no developer's change may touch whose fragment names a heading its file
does not carry, or naming a file an earlier change moved or deleted. A link
there naming a file the change in hand moved or deleted is failed, not
escalated, because only that change can stop the move landing with the link
left behind. Each is written to standard error,
opening with `defect in a governed document (escalated;` and naming the role
that owns the home the file is in and the command that reaches that role, and
`make test` stays green.

`go test ./...` discards everything a passing package printed, standard error
included, so the suite's own output never shows them. `make test` therefore runs
the tests that escalate once more with `-v` after the suite — the Makefile names
them in `GOVERNED_DOCUMENT_TESTS` and their packages in
`GOVERNED_DOCUMENT_GATES` — and prints each escalation once, with its route
under it, however many of those tests found it, or
`no defect in a governed document was escalated`. That last step keeps the
tests' own result, so it fails only if one of them fails.
`internal/governeddoc` (`repository_test.go`) fails if a test that escalates is
missing from that list, if the list names a test that does not escalate, or if
the prefix the step looks for no longer opens what `governeddoc.Escalate`
writes, so the step cannot go on saying there was nothing while defects go
unprinted. The same file fails if any test reading this repository's own
documents fails on a `supports` entry naming nothing, an artifact nothing
connects to the brief, or a revision under a role that does not own the file,
so a new test cannot bring back the red build this section describes. Running
`go test` yourself without `-v` shows none of this.

That is not the check going soft. Those files live in directories every
developer's change is refused in
([`internal/protectedpath`](../../../internal/protectedpath/protectedpath.go)), so a
red build over one stopped every run in the project on a defect no developer
could fix, with the only way out an amendment proposal made while every run
stayed red. The rule is in
[`internal/governeddoc`](../../../internal/governeddoc/governeddoc.go), and it is drawn
by whether the change in hand may edit the file: a defect in a protected path is
its owner's, and one anywhere else is still the change's and still fails. There
are two exceptions, and both fail wherever the file is. One is a document the
loader refuses to read at all, which fails as the row above says, because a
loader that stopped accepting what this repository ships is code. The other is
a link naming a file or folder the change in hand moved or deleted: one that is
not in the checkout and was there at the commit the change starts from, its
merge base with `origin/main` (or `main`), which is the base `make test` reads
the change from. A document written through a role's conversation has its links
checked before it is filed, so such a link was broken afterwards by the move or
deletion, and failing that change is the only point at which the move can be
stopped from landing with the link left behind: it puts the file back, and the
move lands once the document's owner has pointed the link at the new place. A
link to a file an earlier change already moved stays its owner's, because
failing it would stop every change until the owner repointed it. Where no merge
base can be found, every link to a missing file fails, which is the stricter
answer. That exception is decided in `reportLinkProblems`, in
[`internal/doclink`](../../../internal/doclink/repository_links_test.go)'s
repository link test, before the rest of the link defects go to
`internal/governeddoc`; a link in a protected file whose fragment names a heading
its file does not carry is still its owner's.

Where the escalated ones do fail is `yoyo artifact check`, which reads the
artifacts, the goals stated in them, the invariants, the index at the door of
each home, every Markdown link written in a protected file, and the document
tree, and exits non-zero on any defect in them. Of the tree's rules it fails
what `TestThisRepositoryDocumentTreeHolds` fails, except that no code file is
covered by two part descriptions, which it reports only, because a code change
can break it. It decides which links are its own by asking
`governeddoc.Protected`, the same question the escalation is decided by, so a
defect escalated here is never one it passes over. It is the command the index
at the door of each home tells an owner to run after editing there — the index
the generator writes does; the committed indexes in this repository do not say
so yet, because an index that already answers its three questions is left as it
is and these are in paths no developer's change may write.

### Why nothing a goals document says reddens this build

Two of the rows above used to fail on the contents of `docs/product`: a goal
written across more than one physical line, and a goal whose `*Supports: ...*`
trailer named a claim the brief does not state. Both are worth fixing and
neither is a defect in any code here. They are how somebody typed a document
they own, and either one can appear from an ordinary edit — rewording a claim in
the brief breaks every trailer that named the old wording, and a hard wrap is
what most editors do to a long sentence.

A build that goes red on that makes the harness the editor of the documents it
exists to serve, and it makes rewriting the document to suit the checker the
cheapest way to get back to green. That is the pressure the states beside them
were already tolerated to avoid, and holding the line halfway was the
inconsistency: the same finding was a note on a release assessment and a red
suite in every developer's `make test`.

So the checks moved to the surfaces that can afford to be right about them,
which are the ones that read a document in front of the person who owns it:

- `yoyo goals list` names each of them on stderr and carries them in `--json` —
  `goals not read`, `goal not linked to the brief`, `goal not written on one
  line`, and `goal identity stated twice`.
- `internal/conformance`'s goals check carries the same set into a release
  assessment, and grades them. A goals document nobody can read, and a
  repository with nothing to check an attribution against, are mismatches and
  refuse the cut. A broken link upstream, a wrapped goal, and an identity two
  active goals carry are notes beside it, because each goal is still stated and
  the work already naming one still resolves.
- `yoyo goals attribution` exits non-zero for a work item naming a goal no goals
  document states, and for one whose recorded goal was written over. That is the
  harm a wrapped or reworded goal actually causes, and it is judged against the
  tracker's own record rather than against anybody's prose.

What the two rows kept is the half that was never about the documents: a report
naming no file, no artifact, or no line is unusable, and that is this
repository's defect rather than the Lead Product Manager's.

### What the terms check counts as a new term

The register lists the terms somebody has already found. To refuse the next one
before it reaches a person, `internal/terms` also reads the harness's own words
wherever a person or a role reads them — every string literal holding a space in
the Go source under `cmd` and `internal`, outside tests and test data; the
personas under `internal/config/builtin` and `.yoyodyne/personas`; the guides;
and the governed documents — and picks out one shape of word mechanically: a
compound, two or more runs of letters joined by hyphens. Nothing else has a
shape a check can tell from ordinary English.

A compound is not read where it is not prose: inside a code span, a link's
target, an HTML tag or comment, a fenced block, or frontmatter; touching a
character that makes it part of a flag, a path, a file name, an address, or a
key (`--stall-after`, `run-ending-sites.md`, `docs/guides/run-stops/run-ending-sites.md`); between a pair of quotes,
where it is a value being named; in a string with no space in it, which is a
key or an identifier; or as the identifier a Markdown list entry opens with,
such as a goal's `- [visible-spend] The operator can see...`. That identifier
is letters, digits, and single hyphens in square brackets straight after the
list marker, at most 64 bytes, the same form the goals reader takes an
identifier in. The same word anywhere else on the line, or in running prose, is
still read.

What is left is ordinary English, and passes, when:

- its first part is a prefix English builds words with — `re`, `non`, `self`,
  `pre`, `co`, `un`, `mid`, `per`, `in`, and the rest listed in
  `internal/terms/compounds.go`: `re-run`, `non-zero`, `mid-turn`;
- its last part is one English builds adjectives with — `only`, `wide`,
  `facing`, `based`, `local`, `relative`, `time`, and the rest listed there — or
  ends in *-ed*: `read-only`, `operator-facing`, `hand-edited`;
- a part is a number word, or the first part is a single letter: `two-hour`,
  `e-mail` — a single letter further in is an article in a phrase, as in
  `needs-a-human`, and does not count;
- every part is capitalised, which is a name;
- it starts with the harness's own name or a tool's: `yoyodyne-report`,
  `claude-code`;
- it is the name of a Markdown document under `docs/`, which is how a design or
  a decision is cited;
- it is listed under [ordinary compounds](../../terms.md#ordinary-compounds) in the
  register.

Otherwise it is a term of art, and passes only where the register accounts for
it: a row in either of its tables, whose pattern matches anywhere in the
compound; a term in the vocabulary inventory, whatever its proposed decision,
while that decision is pending; or one of the compounds listed as still to be decided
in `internal/terms/inventory`, which are the ones already written the day this
half of the check began, allowed by name until somebody decides each. A
compound that passes none of these fails `make test`, naming the file and line
and the three answers: the ordinary words, a row in the register, or a place
on the ordinary list for a word nobody would have to look up. A word on the
list of compounds still to be decided that nothing writes any more does not
fail: the test logs it as ready to be taken off the list. Taking a coined word
out of a document is what the list is waiting for, and the run doing it may be
one that may write only documents and cannot edit the list.

The inventory's list of terms is read from `internal/terms/inventory`, the same
package `go run ./scripts/vocabulary` writes
[the inventory document](../../vocabulary-inventory.md) from, so the check never
depends on that document having been regenerated. Regenerating it after a
decision changes the list is still what keeps the document true.

## What the checks cover, and what they own up to not covering

The declared checks are Go commands, so on their own they read none of the
shell, Markdown, workflow YAML, or Makefile this repository is also made of. A
change made entirely of those passed every gate a run applied with nothing having
exercised it, which is not a gate that was weak — it is a gate that never ran.

`internal/composition` is where that is written down. Every file the repository
carries belongs to a content class there, and every class records either the
declared checks that exercise it and what those checks do with it, or why
nothing does. "Nothing exercises this, and here is why" is a legitimate answer —
a `.png` avatar's defect is how it looks, and the tracker's `.jsonl` exports are
rewritten wholesale from a store that is authoritative elsewhere. What is not
legitimate is the class going unwritten, and that is what the audit holds: a
file no class recognizes fails, so the question gets asked rather than skipped.
So does a class crediting its coverage to a check the configuration no longer
declares, which is the same loss arriving from the other direction.

The census is git's own list — what the repository tracks, plus what it carries
untracked and is not ignoring. Both halves matter. A directory walk would find
build output and scratch files, and a gate failing on those is one people learn
to run with a flag; tracked files alone would miss a run's own new files, which
are untracked at the moment its checks run, and a run introducing a new kind of
content is the case the audit is for.
