---
id: following-a-run
kind: guide
title: 'Following a run: what became of it, and what it was sent'
covers:
    - internal/cli/status.go
    - internal/runstate/summary.go
    - internal/runstate/stopclass.go
    - internal/cli/invocations.go
    - internal/runstate/invocations.go
    - internal/backend/invocation.go
checked_at: d622d7998ee61291df2265fdf142bbfff2eb3015
built: built
parent: developer-runs
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-13T23:40:00Z
    reason: "moved out of docs/operations.md into the guides folder, a piece of splitting the operations guide by reader; the sections 'What became of the runs, and what remains of them' and 'What each invocation of a run was sent' are moved as they were, with only their relative links fixed for the new folder, and this opening paragraph added."
---
# Following a run: what became of it, and what it was sent

Part of: developer-runs

This guide is for an operator looking back at the runs the harness made, one item's or all of them. It answers what `yoyo status` says each run came to — the word for what became of the work, the cause that stopped it, what remains of its branch and checkout, why it was chosen, what it ran under, and what it cost — what a named item has spent of its review rounds, repair grants, re-runs, and merge re-arms, and how to read back, with `yoyo invocations`, the exact text every developer and reviewer invocation of a run was sent.

## What became of the runs, and what remains of them

Under the stalls, `yoyo status` reads back what the runs themselves recorded
— newest first, the work item, the outcome and the phase the run reached, what
remains of it, what it cost, why the item was chosen, and the reasons its record
kept:

```sh
./bin/yoyo status                    # the four lines, then the twenty most recent runs
./bin/yoyo status --failed           # only the ones that did not succeed
./bin/yoyo status yoyodyne-ifd.90    # one item's runs, without the four lines
./bin/yoyo status --limit 0 --json   # every recorded run, for a script
```

A run's cost is read from its whole event log, so the listing prices only the
runs it shows: the default twenty cost twenty log reads however many runs the
product holds. `--limit 0` is the exception you ask for — it shows every run,
so it reads every event log the product has written, and its cost grows with
the product's history.

The listing below is `./bin/yoyo status --failed --limit 2`:

```text
runs that ended without succeeding, 2 of 9 shown (137 run(s) recorded):
run-19dc9dff153e1eb89a2470f78f02f240 yoyodyne-ifd.1.7 started 2026-09-26T18:02:11Z [stopped, developing, work preserved, checked] $4.62
  selected by the operator: the operator ran this item by name from the command line
  ran under default, configuration cfg-9f2c41ab7e05, harness 9870df6a1b2c
  reason: provider: the provider ended this run without judging the work after 3 of 3 permitted relaunch(es)
  branch (checked and there at 2026-09-26T19:40:02Z): yoyodyne/yoyodyne-ifd.1.7/19dc9dff
  worktree (checked and there at 2026-09-26T19:40:02Z): /Users/you/.yoyodyne/projects/yoyodyne/worktrees/yoyodyne-ifd-1-7-19dc9dff
  preserved developer session: 0f2c41ab-7e05-4c3d-9a1b-6e8f0d2a4c71
run-c81f0a4d7c2b41e6a0f9d3b5e7104c22 yoyodyne-ifd.63 started 2026-08-15T11:47:03Z [failed, no artifacts recorded] $12.80
  selected: no reason recorded
  ran under an account the record does not name, configuration a configuration the record does not name, harness a build the record does not name
  reason: create isolated worktree: primary checkout is not ready for integration
7 further run(s) are not listed here; --limit reports more, and 0 reports all of them
each reason is shown as one line; --json carries what the record holds in full
```

The word in the brackets is what became of the *work*, not of the attempt, and it
comes from a small fixed set:

| word | what it means |
| --- | --- |
| `succeeded` | the work landed |
| `stopped` | it ended on a durable blocker: the item carries it and nothing was discarded; the development manager decides what happens next, except for a first stall of a silent provider stream or of a session whose total budget ran out, including during a repair, which the harness [continues once itself](when-a-provider-stalls.md) and which becomes hers only if it stalls again |
| `cancelled` | something stopped it rather than judged it — the operator, a killed process, or retirement after another run confirmed the item's merge |
| `timed out` | the harness stopped it on time; nothing judged the change, and only checks a time limit left unfinished are acted on afterwards — [run again by the harness](checks-and-review-limits.md#what-a-check-stage-may-cost-and-where-the-whole-suite-runs), then the development manager's once those reruns are spent |
| `failed` | it ended without succeeding and without leaving anybody a blocker |
| `pending`, `running` | it has not finished |

Beside the status and blocker, `stop_class` names the one cause that ended a run
without landing. It uses the existing closed list, extended with the bounds in
[the run-stop inventory](run-stops/causes-and-refusals.md): `check-timeout`, `check-stage-bound`, `check-time-limit`,
`provider-idle`, `provider-budget`, `repair-budget`, `integration-budget`,
`relaunch-budget`, `promotion-wait`, `usage-pause`, `operator-stop`, `manager-stop`,
`redeploy-drain`, `dead-claim`, `developer-account`, `review-account`,
`work-item-escalated`, `work-item-needs-design`, `integration-policy`, `recovery-window`, `context-bound`,
`state-bound`, `event-bound`, `review-bound`, `lost-races`, `review-budget`,
`base-failing`, `forge-queue-required`, and the
inventory's causes outside the work. Other refusals retain their gate names.
The refusal record still controls refunds; a stop class changes no budget
or recovery rule. An older record with no class reads as `unknown`, without
inferring a cause from its prose or its leftover check findings. A run that
succeeded by handing its approved change to the merge queue, which has not yet
landed it or handed it back, has no stop cause at all, because it has not
stopped: Slack says it once, in the item's thread, as waiting to land, naming
the queue and the entry it waits as, and posts no line saying the run ended.
Status prints
`stop cause`, the docket names it, and the run's Slack reason carries its name.
`yoyo status --json` carries the shared read model's `throughput.windows`, whose
`stops_by_cause` counts endings today and in the last seven local days, including
successful escalations that landed nothing. These counts cover the whole run
history even when the displayed history is narrowed or limited. The dashboard's
Throughput section prints the same counts. In-flight waits, successful
landings, and approved changes waiting in the merge queue count as no stop; the
windows count the last under `queued`.

`stopped` covers every ending the harness hands to somebody: an unrepaired
review, a check that kept failing, refused protected paths, a replay the target
branch outran, a provider that would not carry the run, and a promotion the
target branch turns out not to carry. The phase beside the word says where it
stopped and the `reason` under it says what stopped it, so the one word never has
to carry all six. This used to be one word — `failed` — for all of them and for
the two below it, which is how three preserved runs came to read as three
discarded ones.

**A run that stops again after a repair has a new stop, decided afresh.** Once
the harness has carried out a repair the development manager decided, that
decision is done: the run's `repair_continuations` show it was carried out, and
it stays carried out even where the later stop was caused by something outside
the work and the round was given back to the item's budget. The later stop is
judged by the same rules as a first stop, and it looks like one of two things:

- **The harness continues it itself** where the rules say so — a check stage
  stopped at its bound or a check stopped at its own limit, with reruns left
  on this candidate, or a first silent provider session. The development
  manager's list shows the stop with its own cause, says the earlier repair was
  carried out, and names the harness as the next mover. The item's hold says the
  harness continues it, and nobody is asked to decide anything.
- **The development manager decides it** everywhere else — the reviewer still
  asking for repair, a failing check, or the check reruns on this candidate
  already spent. Her list shows it as undecided, with its own cause, and says the
  earlier repair was carried out and decides nothing about this stop. The item's
  hold names her as the one to move it.

In neither case is the earlier repair shown as still waiting for the harness to
carry it out, and it is never carried out a second time: `yoyo triage repair`
refuses to repeat it, and another repair is a new decision that spends a further
grant. A decision she records about the later stop itself still comes first,
ahead of the harness's own continuation. No counter or budget is reset by any of
this — the run's repair attempts and check reruns, the item's review rounds and
grants, and the harness's own continuation allowances all stand as they were.
Until yoyodyne-ifd.428.74, a round given back made the earlier repair read as
never carried out, so the harness carried the same decision out again each time
the checks timed out, and every surface showed it as owed.

A blocker outranks the run's own status, `succeeded` included. The last of those
endings is the one where that shows: a run promotes its work, records it, and
`yoyo reconcile` then finds the target does not carry the promotion, so the item
goes back to the development manager's docket while the run's record keeps the status it wrote
for itself before anything contradicted it. `--json` shows both — a `status` of
`succeeded` beside an `outcome` of `stopped` — and the outcome is what became of
the work.

Beside it, every run that did not succeed says what remains, and it says it
from the repository rather than from the run's removal flags: the listing looks
for the run's branch and its checkout as it is printed. `work preserved, checked`
is either of them found there, `work gone, checked` is neither, and `no
artifacts recorded` is a record that names neither. Where the repository could
not be asked, the listing says so — `work possibly preserved, not checked`, with
the reason on the artifact lines — rather than reading the flags out as though
they were a look; a flag is what a cleanup remembered to write, and on
2026-09-23 run-838ffc48's flags said removed while its branch held the approved
change. The branch, the worktree, and the developer session are then named under
the run, each with what the look found and when, so looking at the change is not
a trip through the run's JSON for a path. `--json` carries the same answer as
each run's `found`. A successful run removes what it made by design, so it says
nothing about preservation at all; a run still in flight holds everything it
has.

The third phrase states an absence rather than claiming the run made nothing —
the same discipline as the `selected: no reason recorded` and `an account the
record does not name` lines below, and for the same reason: a listing that turns
an empty field into a reassurance is the failure this one exists to remove. In
practice it is a run that broke before it got a worktree, which is also why the
second run above has no phase between the two words: the phase is only recorded
once the worktree exists, so any run carrying one has a branch and a worktree and
reports what the look found of them with the paths underneath.

The `selected` line is on every run, including — in those words — a run that
recorded no reason at all. That is deliberate: work the harness chose and cannot
account for is exactly what you most need to see, and a line left out would read
as a reason you had already looked at rather than as one nobody wrote.

The `ran under` line beneath it is the same shape of fact and is printed for the
same reason: which provider account the run spent, the revision of the
configuration that set it up, and the revision of the harness that dispatched it.
A project with one account reads `ran under
default`; a pooled one reads whichever account the pool served that run, which
is what makes a rotation something you can see rather than infer. The revision is
a digest of the effective configuration, so two
runs carrying the same one were configured identically and a run whose
configuration was edited under it is distinguishable from one that was not;
`yoyo config show` prints the active revision. A run recorded before any of the
three was carried says so, in those words, rather than showing a blank.

The `harness` on the end is a Git object name, shortened here and carried whole
by `--json`. It is there because a process runs whatever binary it was started
with while the harness moves on underneath it, so a run that behaved like a build
from before the fix is otherwise indistinguishable from a fix that does not work —
which is how a week of deployment defects came to be read as code defects. A
binary installed without the stamping records none, and the line says so rather
than inventing one: a comparison nobody can make is an answer, and a comparison
made against the wrong commit is not.

The first word of the `reason` names the recorded gate or bound from the
run-stop inventory. It is read off the record rather than worked out from the
evidence printed under it: a `failing check` is what the last repair was handed,
and can still be there when the provider later stops the run. A run recorded
before the class existed prints its reason as recorded and names its stop cause
`unknown`, as the second run above does.

The words after the class are the run's own failure where it recorded one, and
otherwise the blocker its item was handed back in: a stoppage `yoyo reconcile`
settles onto a run some killed process had already ended can carry the blocker
and no failure, and the line says the blocker rather than nothing. A run that
ended without succeeding and whose record gives neither says `the record names
no reason`, in the same words the channel's line uses for it. The reason is one
derivation in the run's record, so this line and the channel's give one reason
for one run.

Each of the other reasons is printed under the run it belongs to and named for
what it is, because the records keep them apart deliberately. Only `reason` is the
run's own account of why it ended. An `outstanding publication`, an `outstanding
cleanup`, a `failing check`, and a `completion recorded late` are recorded around the work,
and a run can carry one of them with its change already promoted. The last of
those is the class whose work-item note is itself unreliable — recording that
note is part of what was failing — so the run record this verb reads is its
authoritative home. A succeeded run that stopped short of one of the first,
second, or last of these carries it as its `reason` too, under `publish`,
`cleanup`, or `recording`, and the line it came from is not printed a second
time.

`outstanding` in the brackets marks a finished run that still owes somebody a
step, and the `outstanding:` line under it says which — cleanup that is not
recorded as finished, or a merge the forge queued and nothing has settled — so
the marker is never left for you to go and interpret out of the run's JSON.
[`yoyo reconcile`](recovering-interrupted-runs.md) is what settles either. The
marker is said only of finished runs: one still in flight owes its own remaining
steps by definition.

Naming an item reports one more thing under its runs, because it is the one
question no run can answer: what that item has cost and what it has been given.
Every budget a run spends starts again at zero in the next run, so an item handed
back, run again, and handed back again is an item nothing bounds. The per-item
counters are what bound it:

```text
triage of yoyodyne-ifd.90: triage has spent 2 passes on it
  review rounds: 3 spent across every run of this item, under the cap of 4
  repair grants: 1 of 1 permitted; re-runs: 0 of 1; each is refused by its own budget or once no round remains
  merge re-arms: 1 across every publication of this item, 1 permitted per publication
    publication:run-a#92: 1 of 1 permitted
  waiting, re-scoping, and escalating spend nothing and stay available; a re-arm spends only its own budget, whatever the rounds say
```

Every figure here is a budget, and the first line counts what has been spent
rather than how many times somebody looked. Only three of the development
manager's eight decisions spend anything — a repair grant, a re-run, a merge
re-arm — so an item it escalated or told to wait shows `triage has spent nothing
on it` and zeroes across the rest; a cap it crossed moves a ceiling rather than
a count, and is reported on the crossing lines beside these. **That is not evidence nobody looked.** The
decision itself is recorded on the work item, which is where to read whether
stopped work has been decided and what was decided; an escalated item is blocked
there as well.

A **round** is a reviewer verdict that sent a developer attempt back, counted
across every run of the item. A re-review no developer attempt produced is not
one, so a promotion that [loses its race](configuration/target-branch-races.md#losing-a-race-for-the-target-branch)
and gets a fresh verdict on the replayed change is not charged for it, whichever
way that verdict goes. Neither is a verdict that approved the change: the cap
stops an item buying the same argument another round, and an approval ends the
argument. Neither is a repair whose whole residue is one finding the reviewer
disposed of as `out_of_scope` — the reviewer said the work is right and named one
thing beside it that is not this change's to do, which is the same ending with a
note attached; the work still goes back to the developer and still spends one of
the run's own repair attempts. The disposition decides this, not the severity: a
single `minor` finding with no disposition is a round like any other. An uncharged verdict is still
recorded rather than passed over, because the exclusions are one mechanism — an
attempt already answered about is charged at most once — and a promotion only
ever follows an approval. Rounds are what runs actually spend, and every run
records them.

The lines under it are the budget for what triage can decide about work that did
not land — another go at the change, a re-run, a re-armed merge — and they move
when [the development manager decides one](conversation/deciding-stopped-work.md#deciding-what-becomes-of-stopped-work).
Each is recorded before the action it counts takes effect, so a crash cannot
double-grant, and each is refused once its budget is spent. A grant and a re-run
are each once per item and are also refused by the rounds — the grant truncated
to what the cap still has room for, the re-run refused outright once none
remain — and a merge re-arm is bounded on its own because it buys no round at
all. It is the one budget here that is not the item's: what a re-arm repeats is
one merge request the reviewer's verdict already authorized, so it is bounded
once per publication, and the line above names each publication that has spent
any of it. An item that published three times has three separate budgets, and a
second drop of one publication is an escalation rather than another re-arm. The
rounds alone would bound neither of the first two on an item whose runs
keep stopping before a reviewer ever sees them. The
numbers are the `triage` keys in [the configuration
guide](configuration/triage-thresholds.md#what-one-work-item-has-been-given). An item triage
has spent more than one pass on says so in the first line, which is the fact
worth looking for: work that keeps coming back is usually work where something
other than the change is wrong.

The listing folds each reason onto one line and bounds it at 160 bytes with
an ellipsis, never cutting mid-character, so a reviewer's whole verdict does not become the listing;
`--json` carries what the record holds in full, along with the same figures.

Cost comes from the same recorded evidence [`yoyo cost`](reporting/what-the-work-cost.md#what-the-work-cost)
prices from, so a run still going reports what it has spent so far, and one
whose event log no longer survives reads as `cost unknown` rather than as free.

Reading a run decides nothing about it, so this holds nothing and settles
nothing: a run another process is executing is listed exactly as a finished one
is. Reporting a failure is not itself a failure either — the exit status says
whether the records could be read, so a script can read this without guarding
against the answer.

## What each invocation of a run was sent

A developer's instructions are made of parts: the harness's contract, the
persona, the architectural invariants, the work item and its notes, and for a
repair the findings it was handed back. Most of them are in the repository, but
the work item, its notes and the findings are not, and they have usually changed
by the time anyone looks. So the harness keeps the whole text of every developer
and reviewer invocation, written before the provider is started, and reads it
back exactly:

```sh
./bin/yoyo invocations run-19dc9dff153e1eb89a2470f78f02f240      # each invocation, its settings, its parts and their sizes
./bin/yoyo invocations run-19dc9dff153e1eb89a2470f78f02f240 2    # the exact text of the second one
```

An invocation is one start of the provider. A repair, a continuation that starts
a new provider session, the review of a change, and a second asking of a reviewer
whose verdict could not be read are each their own, numbered in the order they
started. The text is printed message by message, each between lines that say its
size in bytes, so it can be taken out whatever it contains.

A developer's text is kept as named parts: the harness's contract, the persona,
the architectural invariants, the work item and its notes, and what that
invocation adds, such as findings a repair is handed. A reviewer's is kept as its
contract, its persona, the tools note, any skills and instruction files the
project names, and the message it was sent. Each part says where it came from:
the harness build, a repository file (with the commit where the harness knows it,
and the persona's version, which pins its content), or a tracker item and the
time it was read. The parts the invocations of a run share are stored once. When
the run inspector shows a run (`run.inspect` in a conversation), it lists each
invocation with its parts, sizes and origins, and never the text.

What it holds, and does not:

- It holds every message the harness gave the provider, in order, and the
  settings it was started with: the provider and the version of its program, the
  model, the effort, the tools allowed, the working directory and the commit it
  was at.
- It does not hold what the provider's own program adds by itself, such as its
  built-in instructions and files it loads from the checkout, like `CLAUDE.md`.
  The harness cannot see those. The version and commit it records say where to
  find them, and the command says so each time.
- It is shown exactly as sent. A secret in it is a fault in what the harness
  sent, and this makes the fault findable; nothing is removed from the copy.
- A part that is missing or no longer matches the digest recorded for it is said
  plainly, and the command exits non-zero without showing text in its place.
- The merge queue's review of a candidate is kept with the run whose change the
  candidate carries, as a reviewer invocation at the candidate's commit, so
  `yoyo invocations <run>` lists it after that run's own reviews.
- Management conversation turns are not kept this way. A branch review belongs
  to no run and is not either.

It is kept under `invocations/` in the product's state directory, on this machine
only, with the same file permissions as the run records. Each distinct part is
stored once, compressed, under the digest of its content, so the contract and
persona that many invocations share cost one copy; each invocation has one small
entry beside them. Nothing is copied into the tracker, Slack or the dashboard,
and nothing is removed: how much room it takes has not been measured yet, and no
limit is set before that.

If the record of an invocation cannot be written, the provider is not started.
The run stops, and says that what it was about to send could not be written down;
the cause is the machine's, not the work's, so no repair attempt is spent.
