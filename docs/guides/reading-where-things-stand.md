---
id: reading-where-things-stand
kind: guide
title: 'Reading where things stand: the summary and the running line'
covers:
    - internal/readmodel/ownersummary.go
    - internal/readmodel/render.go
    - internal/readmodel/standing.go
    - internal/readmodel/emptyslots.go
    - internal/readmodel/emptyslotsepics.go
    - internal/cli/statusprocessgone.go
    - internal/readmodel/waitgroups.go
    - internal/readmodel/holds.go
    - internal/readmodel/conversationpasses.go
    - internal/orchestrator/passedover.go
    - internal/orchestrator/repeatleave.go
    - internal/orchestrator/standingrulings.go
checked_at: a43d56d5c2655444dce2d6fd10a0662e2bd50b49
built: built
parent: status-and-factory-health
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-22T23:33:02.783692Z
    reason: The guide to reading every factory on this machine has landed at docs/guides/reading-every-factory.md and carries this section word for word, so the section here becomes a pointer with a real link down to it. This frees about 2 KB of a guide that sits at its size limit, so the view of every factory's document tree (yoyodyne-00q5b) has room, and it gives this parent guide its line to its new child. The earlier revision was refused because it pointed to that guide before it existed on main; it exists now. The heading is kept. The section on director waiting is cut the same way in the next revision.
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-22T23:33:02.783692Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6640, for document-6640.1 under the automatic approval policy
---
# Reading where things stand: the summary and the running line

Part of: overview > status-and-factory-health

This guide is for an operator opening `yoyo status` or the dashboard to see where things stand. It answers what the summary at the top says in its five answers — what landed, what is in progress, what is blocked and on whom, what ended without landing, and what needs your decision — and what the first of the four lines under it, Running, says about each developer run in flight, each developer slot left empty while ready work waits, and each run with no process behind it; what the second, Working, says about the role conversations with a turn in flight; and what the third, Not startable, says about each admitted item that cannot be started now, the developer slots all being taken, the groups the refused work is counted in, and the items held after a stopped run. It then answers what the lines for the recurring passes over conversation work say about what each pass was handed and left, and what `--json` carries beside the four lines for the dashboard. The fourth line, Needs a human, is described in [what waits on you, and who owns it](what-waits-on-you.md#the-fourth-line-needs-a-human).

## Where things stand, in five answers: the summary

`yoyo status` opens with a summary, and the dashboard opens with the same one
at the top of its page. While the harness is paused on the provider's usage
limit, the sentence saying so comes first, above the summary, so the cause is
still the first thing you read. It answers five questions in ordinary words, so you can
see where things stand without reading run records.

While something refuses every new run start, the summary's first line says so,
ahead of its heading on `yoyo status` and at the top of the summary on the
dashboard: what is refusing, since when, what happens next, and who can clear
it. Four things refuse every start, including a run you name: your hold on all
harness activity, the provider answering nobody, the provider holding every
role on its usage limit, and the machine refusing runs, such as a primary
checkout with uncommitted changes in it:

```text
No new run can start: uncommitted changes in the primary checkout (.yoyodyne/config.yaml); commit or stash to release (since 12:13 PST) — next: runs are retried at the next poll once the refusing condition clears; waiting on the harness
```

Who it waits on is [the ownership registry's](what-waits-on-you.md#who-owns-each-kind-of-entry)
answer. Where that is you, the same line is also listed under **Needs your
decision**, unless that answer already carries it as your hold or the provider
login. The line is gone at the first reading after the condition clears. An
intake hold, a full machine, or a watch session that is idle or not running
stops only the choosing of the next item, and is said where the four lines
below say why nothing is being chosen.

With nothing refusing, the summary reads:

```text
Summary, today, since 00:00 PDT on Sunday October 25 (read at 20:00 PDT):
  Landed: 2 code changes
    - (P1) Fix the tile (ex-7) (19:00 PDT)
    - (P2) Name the slot (ex-8) (17:00 PDT)
  Documents published: 1 document
    - V1 goals (18:00 PDT)
  In progress: 2 runs
    - (P1) Retry the merge (ex-1) — in review; latest: the checks passed (19:00 PDT)
    - (P2) Name the stop (ex-2) — being developed; latest: the review returned 2 findings, and the developer is answering them
  Blocked: 2 things waiting on somebody other than you
    - Run not finished, 3 times, on (P1) Keep the branch (ex-4) (latest 18:00 PDT) — next: settle the run; waiting on the harness
    - 2 wait on the development manager's decision about a stopped run — next: she decides what becomes of each stopped run; waiting on the development manager
  Ended without landing: 4 runs
    - 3 runs: the checks kept failing or could not run (latest 19:00 PDT)
    - 1 run: a check ran past its time limit (15:00 PDT)
  Needs your decision: 1 thing only you can do
    - Provider unavailable (18:00 PDT) — next: log in to the provider again; waiting on you, because it is a credential or account only a person holds
  Cost: $12.30 across 40 provider calls
```

- **Landed** and **Documents published** are what reached the target branch
  in the period, code changes apart from the confirmed documents a role wrote,
  each with the time it landed.
- **In progress** is each run with the newest result about its change: the
  checks passing or failing, a protected file refused, or the review's
  verdict, and "no check or review result yet" before any of them. After the
  runs come the approved changes waiting to land in a merge queue, each with
  its place, such as "waiting to land: number 2 of 13 in the merge queue for
  main", and where the queue is in the middle of verifying or landing it, that
  too. A change the queue handed back is not listed: the run or role it went
  back to has it.
- **Blocked** is everything waiting on somebody other than you, each with who
  it waits on and what happens next, as [the ownership
  registry](what-waits-on-you.md#who-owns-each-kind-of-entry) answers for it. While epic mode is
  on, an entry for work outside every open epic is left out: that work waits
  by design until it is added to an epic, and
  [the Blocked list](blocked-list-and-problems.md#the-blocked-list-in-groups) shows it in a group of its
  own. **Ended without
  landing** is the runs that stopped in the period, one line per cause, each
  cause in the same words the rest of the harness uses for it. A run whose
  approved change is waiting in the merge queue has not stopped and is never
  counted here; if the queue loses the change, the run fails and is counted
  then.
- **Needs your decision** is only what is yours: an entry the registry gives
  you for a reason on its closed list, and a decision a role made that needs
  your hand to carry out. Nothing else is put to you here. A document waiting
  for your approval, a proposed change to a document, and a question a role
  stopped to ask you are each a line of their own, never a count, with
  [what you decide from](what-waits-on-you.md#what-each-decision-says) printed under it. A step
  only you can take is a line of its own too, naming the item it is about (or
  the report that records it, where it names no item), what its record asks
  you to do, command included, as its next step, and the reason recorded for
  that step: an epic add you owe under your own hold and a credential step on
  another item are two lines, each in its own reason. Two such steps are one
  line, with a count, only where they ask the same thing about the same item.
- **Cost** is what the period cost, as `yoyo status --spend` and the
  dashboard's spend box price it. Where some records could not be read it says
  "at least" and how many event logs or exchange records, still counting the
  calls in them that could be read; the detail names each one.

The same thing seen several times — the same kind of thing, waiting on the
same role or part, ended by the same step, and for a step only you can take
also about the same item for the same reason — is one line with its count and its
latest time, and so is every run that stopped for the same cause. Every time is
in this machine's local zone, with the zone named.

The summary names no run, no stop cause by its code, and no configuration key.
Those are kept behind each line: `yoyo status --detail` prints them under it,
and on the dashboard each line's **Detail** button opens them. An answer whose
records could not be read says "could not be read just now", and the detail
says why.

The period is today, from local midnight, by default. `yoyo status --since
week` counts what landed and what it cost over the last 7 local days instead,
and the dashboard's **Last 7 days** button does the same. What is in progress,
blocked, and waiting on you is always as it stands now. `yoyo status --json`
carries the summary under `summary`, and the dashboard reads it from
`/api/summary?since=today` or `?since=week`.

## Where the harness stands: the four lines

Under the summary, `yoyo status` prints four lines, all four every time:

```text
Running (2 of 2 developer slots taken: 1 developing, 1 in review):
  (P1) The four-line status: running, working, not-startable-with-reasons, needs-a-human (<item-id>) — developing, on claude-opus-5 at medium effort, 12m elapsed, $3.41 so far
  (P2, reliability) The invariant loader skips the directory README, as everything else already documents (<item-id>) — reviewing, 3m elapsed, cost unknown (its event log is gone)
Working (1 conversation):
  product-manager — product-manager, on claude-opus-5 at medium effort, a turn in flight for 40s after 270 recorded turns
Not startable (4 of 7 admitted items; 1 awaits the development manager's decision, 1 awaits the harness carrying out a decision already recorded):
  - 1 ready, waiting for a developer slot; 2 slots, all taken — not counted as not startable: the harness starts the next one as a run in flight finishes, and nothing is asked of anybody
  - 1 waits on the development manager's decision about a stopped run — next: she decides what becomes of each stopped run: a repair, a re-run, a wait, a re-scope, or an escalation; whose: the development manager's
  - 1 waits on the harness carrying out a decision already recorded — next: the harness acts on the recorded decision — a repair, a re-run, or a re-armed merge — at its next pull; whose: the harness's
  - 1 waits on other items — next: the harness pulls each once the work it waits on lands; whose: the harness's
  - 1 is parked by the Lead Product Manager — next: she releases each once what it was parked for is settled; whose: the Lead Product Manager's
  - nothing here is the operator's: only a change to the fundamental goals or an act only a person can perform is, and nothing here waits on one
  (P1) The status probe observes leases without acquiring them (<item-id>) — waiting on <item-id> (P1: Harness-invoked sessions carry no plan-mode workflow: session mode is set per role)
  (P2) The architect rules whether bin/yoyo-status is bound by the one-read-model invariant (<item-id>) — parked, so no pull selects it however far the queue drains: the design is being reworked
  (P1, reliability) Interactive sessions get the notes-writer guard: the uncovered loss population (<item-id>) — held since 2026-09-12 09:40 PDT, 3 days ago; run <run-id> stopped on it and its change is preserved (branch and worktree checked and there), so a fresh run would start over on top of work that is still there; the development manager decides what happens to it, and nothing pulls it until she has
  (P1) The release check commits the tracker's derived exports instead of refusing on them (<item-id>) — held since 2026-09-15 07:05 PDT, 5 hours ago; run <run-id> stopped on it and its change is preserved (branch checked and there), so a fresh run would start over on top of work that is still there; the development manager has already decided what happens to it, so what is outstanding is the harness carrying that decision out rather than a decision
Needs a human: nothing
Waiting on the Lead Product Manager (1):
  directive directive-4f2c… is unresolved: which branch does this land on? — the Lead Product Manager's — the work it affects waits until `yoyo directive resolve` settles it
Waiting on the development manager (1):
  1 admitted item awaits the development manager's decision — the development manager's — nothing pulls a stopped item until she decides what happens to it
Waiting on the harness (1):
  1 admitted item awaits carry-out of a decision already recorded — the harness's — the decision is made, and what is outstanding is the harness acting on it
```

Every work item the lines name is shown with its priority, labels, and title
as the tracker holds them when the lines are read: an item a line lists is named
`(P1, reliability) Title (id)`, and an id inside a reason or a directive is
followed by the item's state. One the tracker does not hold says so, and when
the tracker cannot be read each is marked as unreadable.
[Reporting](reporting/names-and-wording.md#every-work-item-with-its-priority-labels-and-title)
has the rule.

- **Running** is the developer runs a process works on, each with its
  item, the phase it reached, how long it has been going, and what it has spent so far. A run whose
  evidence cannot be priced says so; it is never reported as free. Its head
  counts the developers out of the configured developer slots — `2 of 3
  developer slots taken` — and so never counts more developers than there are
  slots, then what those developers are doing: developing, in their checks, in
  review, landing, or starting, which is a run with no phase recorded yet and
  never said as developing. A run in its checks says `in its checks` in place of
  the bare phase. A developer run in flight beyond the configured slots is
  counted apart from them. A document publication is not a developer run: it
  holds no developer slot and no developer works on it, so the head counts it
  on its own, `; 1 document publication`, and it is listed under the runs on a
  line of its own, `Publishing documents (1 document publication, holding no
  developer slot):`, by the document it publishes. A run nothing works on is on
  the waiting line instead; the head still counts its slot. An approved change waiting in the merge
  queue holds no slot either, because its run ended when the queue took it;
  the head says how many there are apart from the slots, `; 3 approved
  changes waiting in the merge queue, holding no developer slot`, and says so
  after `Running: nothing` too. `--json` carries the head's figure as
  `standing.running_says`, and marks a publication with `document_publication`
  and what it publishes as `publishes`. Where any
  [developer slot prefers a label](configuration/scheduling.md#a-developer-slot-that-prefers-a-label),
  each run also says which slot it is in and what that slot prefers — `, in
  developer slot 1 (prefers the dashboard label)` — and each free slot is named
  under the runs with its preference, `developer slot 3 is free and prefers no
  label`, so the next pull's first choice is readable before it is made. Which
  slot a run is in is the slot its record names where it names one, and is
  otherwise read off the labels the run recorded at its claim, by the same
  derivation the scheduler fills the free slots from, so the slot this line
  calls free is the slot the scheduler will fill. Where no slot prefers a
  label the line reads exactly as above.

  **Waiting, not being worked on** lists every other run in flight with what
  it waits on and since when: GitHub's checks, other work, an epic, a provider
  hold, GitHub, the shared remote, an install step or room to run a check; or
  that no process works on it, or that its record does not say. The
  dashboard's Waiting section matches.

  **A developer slot the scheduler left empty while ready work waits is said
  as a problem.** Each time a watching scheduler leaves a slot empty while
  open, ready work no run carries is waiting, it records why on the watch log —
  a pull that fills some free slots says why about the ones it left, not
  counting the item it has just started as ready work still waiting —
  and records it again only when the reason changes. The reason is one of five:
  a hold on new work, naming who placed it; a rule keeping work out, naming the
  item it kept out — work overlapping a run in flight, an item already tried,
  the provider's limit, a restart onto a new build, or the limit on pull
  requests waiting for a person; a slot still counted as taken, naming what it
  is counted for and said as held rather than left empty, since a start whose
  run is still on its way to the record holds its slot rightly; no eligible
  item, with why the first ready items were passed over; or not known, which is
  never left blank. A pull that started work but filled fewer slots than it
  counted free never records that it filled every one: slots it kept back for a
  change the merge queue handed back are said as that rule, and any other it
  left as not known. The line names it in its head
  and under the runs, opening on `problem:`, with since when and whose move it
  is, and lists each ready item passed over with why. It is said only once
  ready work has waited beside an empty slot for the stall alarm's bound, ten
  minutes, counted from the first account of the stretch after the scheduler
  last found no slot empty, so a slot the next polls fill is not a problem.
  An account written before a restart is not said while the restarted
  session has not made its first pull, and no account is said while the
  scheduler is moving onto a new build within that move's limit, which the
  stall reading below takes from the same watch log lines. It is dropped once the
  scheduler finds every slot filled or no ready work left, once its session
  stops, or once this reading finds every slot taken. The health check the
  development manager's passes carry lists it as a condition, with the same
  reason.

  When the scheduler finds no slot empty it says which of three things it
  found, on the same log line: every developer slot counted taken, naming the
  first five runs it counted and calling a start of its own with no run on
  record yet just that, and a run being taken up again into its own slot as
  one whose slot is kept for it; every free slot filled; or no ready work a
  slot could take. A line that only said no slot stood empty could not tell a full
  machine from an empty queue. It says it again whenever what it found
  changes, including the runs it counted.

  A run waiting on GitHub's checks holds no developer slot, and neither does a
  decided recovery the scheduler fires with no slot free. It fires one so the
  recovery's own capacity check records that the slots are full, and that start
  is never counted against a slot until its run is on record. It was once
  counted at the next pull while the tracker kept it
  waiting, so that pull read full too and fired the next decision the same way,
  and ready work did not start for hours while both slots stood empty on record.

  The scheduler counts a slot taken only for a run working in it. A start of
  its own is not counted once its run is recorded waiting on GitHub's checks or
  on other work, or once that run has ended — its approved change admitted to
  the merge queue, or stopped with its change kept on its branch — even while
  the run's process is still finishing, such as writing to a slow tracker. A
  run recorded waiting is not counted either once its process has finished and
  is waiting for the scheduler to take its ending back. The scheduler takes back
  every ending handed to it at the start of each pull, all at once, and one at a
  time while it waits between pulls. So a run that finishes part-way through a
  long pull is taken back at the start of the next one, and its slot is counted
  free meanwhile, as the health check counts it. A run whose change the merge queue has taken
  is recorded as ended before its note goes to the tracker rather than after,
  so it holds no slot while the tracker keeps it waiting. Each such item still has its run standing over it,
  so it is never started a second time.

  When the scheduler's last word is that no slot stands empty, yet this reading
  finds a slot free and ready work startable, and that has stood for five
  minutes, the reading says it itself, naming the cause the scheduler's own
  records show, first that applies:

  - a hold on new work, naming who placed it, who then moves it;
  - a pull still running: the scheduler stamps beside its watch lock when each
    pull begins, and where its latest pull began five minutes ago or more, and
    more than two of `execution.work_poll` ago, the reading says when it began
    and how long it has run, since nothing is started into a slot until it
    ends;
  - a slot still counted as taken, where the scheduler last counted every slot
    taken and some of the runs it counted have since gone to wait on GitHub's
    checks, naming those runs and when it counted them;
  - otherwise a free slot the scheduler has not reported, saying what it last
    said, when, and when its latest pull began.

  A run that only waits on GitHub's checks holds no slot and is never given as
  the reason one stands idle; it is named only where the scheduler counted it.
  Without a pull running, the reading needs a run that went to wait on GitHub's
  checks after the scheduler's last word as its sign that a slot came free, and
  the five minutes, and the moment it gives, are counted from when the first of
  those runs began waiting, not from the word itself. The scheduler only writes
  again when what it says changes, so its word that every slot was taken can be
  half an hour old while the runs it counted were developing the whole time. A
  pull still running is dated from when it began. The development manager moves
  every cause but the hold, because the scheduler and the reading disagree
  about the slots.

  ```text
  Running (2 of 3 developer slots taken: 2 developing, and developer slot 3 empty while ready work waits):
    …
    problem: developer slot 3 left empty with 2 ready items waiting, because of a rule keeping work out: a rule keeps <item-id> out: sequenced behind work in flight: … This has stood since 2026-11-09 18:17 PST (1 hour ago), and it is the harness's to move: nothing: the slot is filled at the first poll after what keeps the work out ends
      passed over (P0, reliability) Provider search path (<item-id>): sequenced behind work in flight: …
  ```

  While epic mode is on, ready work outside the epics the operator named is not
  work a slot could take, so a slot left empty over only that work is not said
  as a problem and the health check does not report it. That holds for both
  accounts: the scheduler's, and the one this reading makes itself while runs
  wait on GitHub's checks. Where no member of an open epic is ready, neither is
  said, and the line under the running line says the slots are free because
  nothing in the epics is ready to start, and lists what each epic's members
  wait on, as the epic's own lines in `yoyo status` say it; a member whose run
  waits on GitHub's checks is named as that. The dashboard says the same under
  its free slots. A member that is ready while a slot stands empty is still
  said as the problem above, counting only the ready members of the open
  epics, never the ready work outside them.

  A member that is ready and refused by a limit you set is not one a slot
  could take either: one whose epic's budget refuses its start, and, while your
  pause on all harness activity stands, any ready member. Where every ready
  member is held that way, the line says the slots are free because every
  member of the epics you named that is ready is held by a limit you set, says
  this is not a stall, and names each held member with its limit and the
  command that lifts it: `yoyo epic budget <epic> <dollars>` for a budget,
  `yoyo resume` for the pause. A parked member is not ready, so it is named
  among what the members wait on, as the epic's own lines name it. Only a
  member that is ready and refused by none of these makes the line a problem,
  and the problem counts only those members.

  Every list that could call that quiet a stall asks the same question of the
  named epics: the not-startable line and its groups below, the needs line, the
  problems on the dashboard, the Blocked list, and the summary. Where no member
  may start, none of them names the idle watch session as a stall: a member its
  epic's budget refuses is said as held by the budget you set on that epic,
  with why and the command that raises it, and the ready work outside the
  epics is said as held by epic mode, in the words this line uses. Your pause
  is already said on each of them as your hold, never as the harness's. Where
  a member nothing refuses is ready and the session chooses nothing, every one
  of them still says it is a stall, counting that member alone.

  Ready work outside every open epic is never counted on a stall's line, while
  epic mode is on, whatever stopped the choosing: it never starts until you add
  it or turn epic mode off, so it is said as held by epic mode, as one group of
  nobody's, beside whatever stall the members meet. That needs only the record
  of the epics you named and the members they hold, so a run going, or a part
  of the reading that could not be read, such as one record, does not put that
  work back on the stall's line.

  A member waiting on a step of a role that was woken for it until its passes
  ran out, so that no pass starts for it again, waits on nobody who will move
  it. Then the line says the free slots are a problem, not that they are
  expected, and the step's own line under it names the member, the role, the
  step owed, since when it has waited on that role, how many of its passes
  ended without taking it, and since when no pass has started for it. The same
  step is listed under its role on the needs line of `yoyo status` and among
  the stalled problems on the dashboard, as an `epic-step-not-taken` entry,
  with `yoyo epic send-back` named where the work moved up from another role.

  Where every unfinished member of an open epic is parked, or waits through
  blocking links only on parked items, and every other open epic is held the
  same way or waits only on you, the epics' work moves only when the Lead
  Product Manager releases one. Once developer slots have had nothing to start
  for `execution.goal_review_idle_after` (30 minutes unless set), the factory
  has stalled: the line says so in place of "not a problem", naming each
  parked item by title and identifier with its parking reason, when it was
  parked, how many members wait on it, and any item the reason names that has
  closed since. The same stall is a `factory stalled on parked work` entry for
  the Lead Product Manager on the needs line and among the stalled problems on
  the dashboard, and her pass is woken for it. It clears at the first reading
  after a developer run starts or the parked items are released. Parked work
  that also waits on a step only a person can take is no stall; the line says
  that step is the person's to take first.

  ```text
  Running (1 of 3 developer slots taken: 1 developing):
    …
    2 developer slots are free because nothing in the epics you named is ready to start, and while epic mode is on nothing outside them starts. This is not a problem; the members wait on:
      in (P1) Batched landings (<item-id>), waiting on the forge: (P1) Piece 2 (<item-id>): its pull request waits for GitHub's checks
  ```

  ```text
  Running (nothing):
    2 developer slots are free because nothing in the epics you named is ready to start, and while epic mode is on nothing outside them starts. This is a problem: 1 step a member waits on was not taken by the role woken for it, and no pass starts for it again; the members wait on:
      in (P0) Factory health (<item-id>), waiting on the Lead Product Manager: (P0) Count the stops (<item-id>): closed without its change having landed. It has waited on the Lead Product Manager since 2026-12-04 10:15 PST, 2 passes of the Lead Product Manager ended without taking it, and no pass has started for it since 2026-12-04 12:20 PST, so this is a problem
  ```

  **A run with no process behind it is named as one rather than as running.**
  Its record says `running` until something writes its ending, and a process
  that dies writes nothing, so the head still counts it, but it is listed on
  the waiting line, saying no process works on it and what ends it.
  A run parked on a wait that holds no developer slot — GitHub's checks, work
  its item depends on, a hold on its review, or GitHub being unreachable at
  its merge step — has no process behind it by design, so it is never said to
  have none: `--json` carries no `no_process` for it, and the dashboard draws
  it as the wait it is. The finding is kept for a run parked on nothing.

  Whether it still holds its developer slot depends on what became of its
  worker. Where the worker's process is shown to be gone — it exited, its
  process number now belongs to another program, or the program it ran was
  replaced by a restart — the run holds no slot: the scheduler and the
  reservation count that slot free and fill it, and the line says so, in its
  head and against the run. Two such runs still hold their slot: one its
  session stopped for a restart, whose slot is kept for the session that comes
  back and picks it up, unless the run had blocked its own item just before the
  restart stopped it, in which case its slot is freed like any run whose worker
  is gone and it takes one again when it is picked up; and one whose worker cannot be shown gone or present, so
  the configured number of developers is never exceeded, until nothing has
  held or written the run for thirty minutes. A run whose program is still
  running with nothing holding the run's lease keeps its slot only for the gap
  between one step of a run and the next: once nothing has written the run for
  ten minutes, the slot is given back even though the program is alive, and
  the same is done at once when the last thing written on the run is a
  refusal, such as the main checkout carrying files the harness does not own.
  A run that holds its lease keeps its slot however long it works.

  At every pull, and so as a scheduler starts, the harness frees the slot of a
  run whose worker is shown gone, cannot be shown either way and has gone
  that quiet, holds no lease while its program lives and has gone ten minutes
  without a write, or was refused as its last write. Under the run's lease it ends each provider attempt whose process
  has stopped as interrupted, leaves open and names one it cannot show
  stopped, and writes on the run what it freed and why, and adds a note to the work item with the run, the time in local time with its zone, and the reason; a refusal is said as a refusal, not as a vanished process. The run then holds no
  slot, by number or in the count, until a repair or a continuation takes it up
  with a new worker. If another run has claimed its slot number by then, it goes
  on in the lowest free slot and records that slot, the one it moved from, and
  why, which its history and its status line say too;
  a run that keeps its slot's endpoint pair moves too and is switched to the
  new slot's own endpoints, with both recorded, so no slot runs another slot's
  pair. The pass's summary names each release, and the health
  check the development manager's passes carry lists the run as a condition of
  hers, beside the list of what holds each developer slot, since when, and why.

  ```text
  Running (1 of 2 developer slots taken: 1 developing, 1 with no process behind it, 1 holding no developer slot):
  Waiting, not being worked on (1 run):
    <item-id> (…) — no process is working on it: no process holds it, and nothing has been written to it since 2026-09-26 18:05 PDT; recorded as checking; it holds no developer slot; `yoyo reconcile` settles it — a parked run once its record has not moved for 30m0s — and `yoyo run <item-id>` continues it before then
  ```

  What ends it depends on what it was parked on, because the
  [sweep](clearing-up-after-interrupted-runs.md) does not settle every park. A run
  parked on your pause says the sweep leaves it alone while the pause stands,
  that `yoyo run` continues it, and that the sweep settles it once the pause is
  lifted. A run waiting out a usage limit or an overloaded provider says the
  sweep continues it once its deadline passes, and names the deadline. A run
  paused on work its item depends on names that work and says a watching
  `yoyo work` session continues it at the first pull after it closes. A run
  waiting on GitHub's checks says the watching session continues it once
  GitHub has answered; one that GitHub had already answered and that was taken
  up again and let go of says the sweep settles it once its record has not
  moved for the grace, as it does every other park. A run that blocked its own
  item just before a restart stopped it says the next watching session takes
  it up and claims the item again, and that `yoyo run` does the same sooner.
  Every other run says the sweep settles it. Where the last sweep tried to
  settle the run and could not, the line adds why, in the sweep's own words.

  None of these names a step the harness would refuse. A run is taken up again
  only while its item reads open or in progress, or blocked by the run's own
  blocker from before a restart, so where the tracker says its item is closed,
  or reads blocked or anything else for a reason that is not the run's own, the
  line names neither a watching session nor `yoyo run` as what continues it. It
  says what the item reads, that it goes on once whoever set that status clears
  it, and that what becomes of the run meanwhile is the development manager's to
  decide. The health observation her passes carry says the same, from the same
  reading. Where the tracker could not be read, the line says what it would
  without it.

  Whether a process is behind a run is observed rather than taken, the way the
  Working line below observes a conversation: a process that takes a run's
  lease writes down which process it is beside it — its number and the start
  time the operating system reports for it — and a reading checks that process
  is still there and is still the one that started then, so a number the
  operating system has handed to another process does not read as the holder.
  A holder killed outright leaves that stamp behind,
  and the run reads as having no process at once. A run with no stamp at all —
  a park whose process let go of it and exited — reads so once neither its
  record nor its event log has been written to for half an hour, which is also
  what keeps a run from a build older than the stamp, still working, from being
  called dead. `--json` carries the first sentence as the run's `no_process` and what ends it
  as `no_process_remedy`, which the dashboard's card prints.
- **Working** is the persona conversations with a turn in flight, which nothing
  counted before this: a conversation is not a run, so a machine spending money
  on six persona turns used to report nothing running at all. The advisory hold
  is what decides, because it is the only thing that actually knows. It is
  observed rather than taken: the process holding a conversation writes down
  which process it is, and a reading checks that the process is still there. A
  status that took the hold to find out — which is how this was first built —
  would refuse a chat that asked for its own conversation in the same instant.
  A turn waiting out a provider usage window or an unreachable provider releases
  that hold. Working lists it as waiting, naming the conversation, process, and
  cause, separately from turns the provider is answering. The turn takes the
  hold back and reloads the conversation before asking again.
- **Not startable** is each admitted item that cannot be started now, with the
  refusal that stops it — the queue's own account where the queue has one, the children
  where an item's unfinished children already carry its execution, the directive
  where a directive pauses the work, and otherwise what has stopped the harness
  choosing at all. The coverage is the scheduling pass's own derivation rather
  than a second reading of it, so a decomposed epic is refused here in the same
  words the pass passes it over in, with the covering children named: the
  tracker reports an epic and the child doing its work as equally pullable, and
  a status that only asked the tracker showed the epic as work about to be
  started and merely stalled, which sent whoever read it after a stall that was
  not one. That last one comes from a closed set of named reasons, each
  of which says who it is waiting on: the operator's hold, a held intake, a
  target branch the harness will not catch up to the remote's, a provider
  nobody can reach, a session waiting out the provider's usage limit, a live
  watch session retrying a failed read of the harness's store, one that has
  found nothing it can start, one clearing items' old reasons that no longer
  hold, saying how many are left, a session
  [restarting into a build deployed over it](restarting-into-a-deployed-build.md),
  no watch session running now, and a product no session has ever watched.
  A retried read is the harness's move and is never said as idle: the queue was
  not read, and the session line above the runs
  says `retrying a failed read of the harness's store` rather than `idle` while
  the read keeps failing. An idle session, a restarting one, and no
  session are named apart on purpose — telling you to start a session you are
  already running, or one that is on its way back, sends you wrong.
  Which sessions are running is read from the product's watch lock, not from
  the watch log alone: a session that died without writing its stop, killed
  with the machine for instance, would otherwise read as running for ever. Only
  the session holding the lock is running; any other session that never
  recorded stopping is read as stopped at its last line. So a session that died
  winding down for a move onto a new build is never reported as stuck past its
  limit once its process is gone, and is never reported over the session that
  replaced it, while a session still running past that limit is reported,
  named. With no session holding the lock the reason is no watch session
  running, naming the last one and saying it never recorded stopping. Where the
  lock cannot say which session holds it, or the session holding it has not
  written its first line yet, as in the moment a session restarting onto a new
  build hands the watch to the one replacing it, a session that never recorded
  stopping and that a later session followed is still read as stopped: only one
  session can hold the watch, so only the latest is spoken of. Then the reason
  is the restart, and the ready work it holds is said as `held while the watch
  session restarts onto a new build`, never as work nothing is choosing. The
  session line above the runs reads the same way: it names the running
  session, `the session choosing work, watch-…, is idle as of …`, or says
  `no watch session is running; the last one, watch-…, stopped as of …` when
  none is. An idle session is named in the reason too.
  A provider window is named apart from all of them for the same reason and says
  `Paused on the provider's usage limit until 2026-09-05 06:43 PDT`: nobody has a move, the
  window lifts on the provider's clock, and
  reporting it as a session finding nothing to start sends you to look at a queue
  that is fine.
  It never comes from a watch session's memory of what it has already tried,
  which is a fact about one process rather than about the product. Work that is
  admitted and would be started next is not listed here at all; the count of
  admitted items beside the heading is where it shows.

  **Every developer slot being taken refuses nothing.** It is the harness
  working, and an item ready behind it is the next one started as a run
  finishes — so it is never counted in the heading's figure. It has a line of
  its own under the heading, the first of the lines opened by `-`:
  `45 ready, waiting for a developer slot; 3 slots, all taken`, saying nothing
  is asked of anybody. Forty-five such items were once counted among
  "140 admitted items nothing will pull", filed under the same kind as a
  session choosing nothing, and the operator asked what they were meant to do
  about a line that said nothing will pull work that was next in line.

  **Under it, the refused work is counted by what it waits on**, one `-` line
  per group, each saying how many, what they wait on, the next step, and whose
  move that is: the development manager's decision about a stopped run (hers);
  the harness carrying out a decision already recorded (the harness's);
  admitted work the development manager decided to wait for, where her `wait`
  [named the item it waits on](conversation/deciding-stopped-work.md#deciding-what-becomes-of-stopped-work)
  and that item is unfinished (the harness's: once the work is closed the
  stoppage is counted as awaiting her decision again, and her docket and the
  item's hold say which item closed and when, without waiting for a sweep to
  record it) — counted in the heading as well, apart
  from the stoppages awaiting her decision; an
  unresolved directive (the Lead Product Manager's: she ends it, or carries it
  into a document or an item and
  [resolves it into that](conversation/steering-the-work.md#directives-and-the-work-they-pause)
  from her conversation, which ends it and lifts the pause, and `yoyo directive
  resolve` settles it too); a step
  only a person can take (the operator's, by `yoyo gate record`); ready work
  a switch or a missing session stops (whoever the ownership registry names for
  the reason — the operator for his own hold or a target branch that diverged,
  the harness for a session that is not running, the development manager or the
  harness for a hold the brake placed and the Lead Product Manager once it is
  escalated, nobody for a usage window; a session restarting onto a new build
  is said as `held while the watch session restarts onto a new build`). While
  epic mode is on, that group counts members of the named epics only: the work
  outside the epics is counted last, as held by epic mode and nobody's, saying
  `nothing outside the epics you named starts while epic mode is on`. Where,
  besides, nothing in the epics you named may start, a watch session idle then
  has nothing it may start, so the group is not said at all. A member its
  epic's budget refuses is counted as held by the budget you set on it, naming
  `yoyo epic budget`; the work outside the epics says `nothing in the epics
  you named is ready to start, and while epic mode is on nothing outside them
  starts`, or, where a ready member is held by a limit you set, `every member
  of the epics you named that is ready is held by a limit you set`; and the
  session is named as a stall on no list; other items
  (the harness's, as they land); an item above them in the tracker's tree that
  waits on other work, one group per waiting item, naming it and what it waits
  on (the harness's, as that work lands); a role's conversation, one group per
  role (that role's); parked by the Lead Product Manager (hers); covered by
  other work, its own unfinished children (the harness's); and not offered by
  the tracker for a reason nothing here can read. **The last `-` line says in one sentence whether
  anything on the line is the operator's** — only a change to the fundamental
  goals or an act only a person can perform is, each a reason on his closed list
  — naming what is where something is, and
  saying `nothing here is the operator's` where nothing is. The items themselves
  follow, as before. The brief rendering the channel's hourly message carries
  keeps every `-` line with the heading, because who moves the work is what an
  unasked-for message has to say. `--json` carries the groups under
  `standing.not_startable_groups` — each with its `kind` (the queue's pile),
  `awaiting` for the two held waits, `count`, `waits_on`, `next`, `mover`, the
  ownership registry's whole answer as `ownership`, and its `items` — the sentence as `standing.not_startable_for_operator`, and the
  slot wait as `standing.waiting_for_slot`, with `ready`, `slots`, `in_flight`,
  its `items`, and the line it `says`.

  One of the queue's own accounts is an item **held**, which is the third and
  fourth not-startable lines in the example above: a run stopped on it and its
  change is still on a branch or in a checkout, its stoppage is in front of the
  development manager and nobody has decided about it, a decision about its
  stoppage is recorded and not yet carried out, an approved change the
  environment stopped short of its promotion is waiting on `yoyo triage resume`
  (or, where the tracker, GitHub, or the network did not answer, on the harness
  resuming it by itself once they answer; or, where the merge queue let the
  change go for something that says nothing about it, on the harness resuming it
  from its kept commit in the next free developer slot),
  or a run promoted its change and could not finish publishing it. A run that
  ended `failed` holding its change is the first of those exactly as a run that
  ended `stopped` is: a run that fails inside its own process hands nobody a
  blocker, so its record ends `failed` while its branch sits there — which is
  what once left an item reading as one with nothing holding it while
  its approved change waited on a branch. The first is stated from the repository rather
  than from the run's record — the parenthesis says what was found, `branch and
  worktree checked and there` or only one of them — because the record's removal
  flags are what a sweep remembered to write, and once a hold read off
  them released an item as no longer preserved. A look that could not
  be made holds the item as preserved and says why. The last of those five
  accounts is not a stoppage at all and is held for the opposite reason: the
  change is on the target branch already, so there is nothing left to implement
  and a run started against it can only find that out again — which is what
  one item once cost, three developer runs and three reviews deep. It says
  whether the forge merged the publication or not, and never guesses: the two
  are different things to settle. Every one of the five names the run and what
  has to be decided rather than leaving the item to its `blocked` status, because
  a status says the same word about a stoppage nobody has answered and about work
  whose every blocker closed months ago — and reading that word as a refusal is
  what once hid two-thirds of the backlog.

  **Each held item says since when it has been held, and the held items are
  listed oldest hold first.** The entry opens with the moment, in this
  machine's local zone with the zone named, and how long before the reading
  that was in words — `held since 2026-09-12 09:40 PDT, 3 days ago;` — read
  from the record that holds it: the run's stop, the moment its stoppage was
  put on the development manager's docket, or her decision that stopped it.
  The held items take the places in the list they already had, reordered among
  themselves so the one that has waited longest comes first; every other entry
  keeps its place in the Lead Product Manager's order. The
  list once said nothing of when, and a stoppage from yesterday read exactly like
  one from three weeks ago. `--json` carries the moment on each held entry as
  `held_since`, and an entry whose record names no moment carries none and says
  none.

  A held item says which of two waits it is in, because they are two different
  people to go to. **Awaiting a decision** is a stoppage the development manager
  has still to settle. **Awaiting carry-out** is one she has settled into
  something the harness then has to do — a repair handed back, a re-run, a merge
  re-armed — and has not yet acted on. While epic mode is on, one whose item is
  [outside the epics you named](epic-mode/which-epics-the-factory-works-on.md#which-epics-the-factory-works-on) is counted
  apart from both, as waiting on those epics. The other three decisions she can make
  settle the stoppage and leave the harness nothing: an item told to wait, to be
  re-scoped, or escalated is held by what she decided rather than by anything
  outstanding, so it is not in the carry-out wait and nobody is watching for a
  run that is not coming. An approved change the environment stopped is in the
  carry-out wait with her having decided nothing, because the wait is named for
  whose move it is rather than for what was decided: the reviewer decided, and
  what is outstanding is the harness resuming the promotion. One rule answers that for every surface — the status
  head, the attention line, the alarm, and the next mover on the development
  manager's own docket — so one piece of work cannot be given two next movers.
  The counts are in
  the head of the line as well as against each item, so the hourly channel
  message, which prints the heads and drops the entries, still says which of the
  two the queue is full of. They count every held item, each once, whatever
  its tracker status, so they include one marked in progress or deferred and
  one listed below as parked or waiting on a design. Reporting both as one thing is what once went wrong:
  thirty-three items read as a decision backlog for days while the development
  manager had decided every one of them and the gap was the carry-out.

The fourth line, **Needs a human**, and the heads under it are described in
[what waits on you, and who owns it](what-waits-on-you.md#the-fourth-line-needs-a-human).

### Recurring passes over conversation work

**Under the program managers, one line per recurring task whose passes are
handed the work waiting in a role's conversation**, where any pass has recorded
what it was handed:

```text
Recurring passes over conversation work (1):
  architect-pass (architect) — its last answered pass, at 2026-10-06 09:25 PDT, was handed 4 items; first in its order: <item-id> (P0), NOT TAKEN — no reason given; it took 1 of the 4; its latest firing, at 2026-10-06 10:10 PDT, was missed
```

A pass is handed that work in the Lead Product Manager's order, highest
priority first, then the items she placed first among their priority, and then
oldest admitted, so the first item is the one the role
was asked to reach first. The line names it, says whether the last pass that
answered with its account took it, and gives the role's reason where it did
not, or `no reason given`. Where a later firing of the task gave no account —
missed, failed before its first turn, or failed after it — the line says so, so
a role whose passes stopped running reads differently from one whose passes ran
and took something else. A pass took an item where one of its tracker actions
changed the item, or where its account names the item in a finding it did
something about; reading an item takes nothing. An item whose design or ruling
the role finished, in a document its conversation keeps held for sending
([a hold on sending](documents/writing-a-document.md)), was
taken too, and is said apart from items ruled: `taken, finished and HELD FOR
SENDING as document-7.1, not yet ruled`, and `it took 2 of the 4, 1 of them
HELD FOR SENDING rather than ruled`. An item the account lists as held with no
such document behind it was not taken, and its reason says so. `--json` carries the lines
under `standing.conversation_passes`, each with its `task`, `role`, `at`,
`handed`, the `first` item with its `id`, `priority`, `taken`, `reason` and
`held_for_sending`, `took`, `held`, `since`, and `left_again` where the
first item's note was repeated (its `noted_at`, `times` and `latest`); a pass log that could not be read to the end is said
under the line and in `conversation_passes_problem`.

The architect's pass is not handed an item whose ruling stands: its newest note
is the note her document left on it, and nothing about it has changed since the
pass that dealt with it — no new note, edit, priority, label or status change, no
change to a document it cites by file (under `docs` or the directories the
project files its documents in, in its companion intent repository too where it
has one), every one of those documents can be read, and no report naming it. Her own notes
from earlier passes do not count as new. A changed item is handed to every pass
until one deals with it: a pass that only leaves it, and a change that arrives
while a pass runs, never make the ruling stand again. The pass's message tells her which
items were left out and what puts one back, and `yoyo sweeps` says it under the
pass: `left out 1 item waiting in the architect's conversation because the
architect's ruling on each stands and nothing about it had changed since it
was dealt with: <item-id>`.

**The item first in a pass's order that the pass did not take says so on
itself.** The harness appends a note to the item naming the pass, its time, the
item's place in what the pass was handed, and the role's reason or `no reason
given`. Only a pass that answered with its account writes one: a pass handed
nothing, one that took no turn, and one that failed before giving its account
leave no note on any item, and their own records in
[`yoyo sweeps`](reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found) say what happened.
`yoyo status <item>` ends with the last pass that was handed the item — which
task, when, its place in the order, and whether that pass took it — and the
dashboard's item card says the same under **Last pass**.

The note is written once per reason. Where the task's latest pass that answered
also left the same item first in its order, for the same reason, the item
already carries the note this pass would write, so the pass writes none, because
every note is kept forever in the tracker's store
([keeping the tracker store small](../designs/tracker-store-size.md)). The pass's
record marks it as a repeat instead, and the status line, `yoyo status <item>`
and the item card add how many passes have left the item again since the note,
with the latest in local time: `(the note written on the item at 2026-10-31
09:00 PDT gives this reason; left again 3 times since, most recently at
2026-10-31 12:00 PDT)`. Before writing, the pass also reads the item: where the
last note that task wrote there gives the same reason, at the same stage, it
writes none either, even if a pass in between took the item or put another
first, or the records of earlier passes were kept on another machine. A changed
reason writes a new note. A pass that reaches a new stage of leaving it in a row — the second
in a row, after which the next pass is told to decide it or ask, and the first
to leave it after being told — writes its note too, since that note says
something the earlier one did not. A note the tracker refused is not counted as
written, so the next pass writes it. Notes already on an item are never removed
or merged.

**An item a role's passes keep leaving is decided or asked about.** Every pass
that leaves the item first in its order records how many of the task's passes
in a row have left it, this one included, and the reason each gave is on its
record and, once per reason, in a note on the item. Only an item nothing outside the role holds is counted: one
the tracker says depends on an unfinished item, or records as blocked, carries
what holds it on the pass's record instead, may be left for as long as it is
held, and its passes are never told to decide it or ask about it; a parked item is never handed to a pass at all. The
count is of passes, not of identical reasons, so a role that rewords its reason
has still left the same item. Once two passes in a row have left it, the next
pass is told so at its start, with their reasons, and asked to do one of two
things: decide the item, writing down at least one assumption its decision makes, or
put one question about it to whoever can answer — another role, or the operator
only where the decision is his. Its account says which under `settled`, and the
harness writes on the item what was decided with its assumptions, or the
question and who it was put to. A pass that ends having left the item anyway is
sent back once, in one more turn of the same pass even where that is past the
task's turn bound, with everything else it did kept. A pass that still leaves
it is not failed: its record says it left the item again, the note on the item
says so, and the development manager's passes are told of the item until a
later pass takes it. A decision or a question ends the count as taking the
item does; passes that go on leaving it afterwards are counted again from one,
so two more leaves after a question bring the same demand again. The status line says `DECIDED` or
`ASKED` beside an item taken that way, and the count beside an item left more
than once in a row, in capitals from the third.

**Some items are listed apart from the work to take.** Two kinds of item have
nothing for a pass to decide while they wait, so a pass is shown them under a
heading of their own, `Waiting on their own child items or on the harness`,
after its work to take, each with what it waits on in plain words
([the design](../designs/waiting-apart-in-a-pass.md)). The first is an item
whose role said, in its account's `left` entry, `"waits_on":"children"`: it
waits only on its own open child items. The word is kept only for an item with
at least one open child item, on the pass's record with the children open then;
said of an item with none, it is dropped, the entry counts as an ordinary leave,
and the role is told so in the pass's next turn, or in the next pass where the
pass took no further turn. The next pass lists the item apart, naming its
open children, for as long as any of them is open, and once the last one
closes the item is back in the work to take with a line naming the children
that closed. The second is an item the harness filed to publish a document
(its notes carry `Document publication:`) while the harness itself holds the
document: a run is publishing it, it waits in the merge queue, it waits for its
publishing run to start, its role holds it from sending until a named item
closes, or the harness keeps it until a place frees among the conversation's
waiting documents. It is back in the work to take once its run hands the
document back and nothing else holds it. Where what holds the document cannot be read, the item is
listed as work, with that said beside it. An item listed apart needs no `left`
entry, counts as held from outside the role, so it is never counted as left,
never noted as passed over, and never brings the instruction to decide it or
ask about it; and `yoyo status` counts only the work to take as what a pass was
handed. An item the Lead Product Manager named first for a pass is always in
its work to take, and an item with open children that no role has said waits
on them is listed as work, as before.

### What the JSON carries beside the four lines

Naming an item leaves the four lines out. They are about the product, and a
question about one piece of work is a different question. `--json` carries the
same derivation under `standing`, so a second surface reads the answer rather
than parsing the rendering. Two things it carries are not printed, because the
lines say them by omission: `standing.startable` is how many admitted items
nothing refuses — the work the harness pulls next, counted over the same
entries as the refusals, and zero whenever the pass-level stall stands, except
a full machine, whose ready items are counted here because they are next — and
each running run's `stage` is its phase folded onto `starting` (no phase
recorded yet), `developing`, `checking`, `reviewing`, or `integrating`. Both are there for the dashboard's pipeline, so it reads the
model's count and the model's fold rather than making its own. Beside the
counts, `standing.admitted_items` and `standing.startable_items` name the
items each count counts, by id and title, in the Lead Product Manager's order — so
the page's pop-up on a grouping lists what the figure counted rather than a
list assembled from the other lines — and both are absent, like the refusals,
where the queue could not be read.

`standing_brief`, beside `standing`, is the four lines in brief, as a message
nobody asked for carries them: each line's head and counts, without the
entries under it. It is rendered by the build that answered, so a reader
running another build — `yoyo director status`, which reads every factory on
the machine — shows a factory's lines exactly as that factory prints them
rather than rendering its fields with code of its own. It is absent where
`standing` is.

## Every factory on this machine: `yoyo director status`

Where one machine runs several factories, `yoyo director status` shows the state of each one, and `yoyo director start` and `yoyo director stop` run the watch that tells you when one stops and when it is working again. They are described in full, with `yoyo director waiting`, which lists the decisions waiting on you across every factory, in [reading every factory on this machine](reading-every-factory.md).

## Every decision waiting on you: `yoyo director waiting`

`yoyo director waiting` lists, factory by factory, the decisions waiting on
you, and counts each factory's other entries in one line; `--all` lists those
too. It is described in full in
[reading every factory on this machine](reading-every-factory.md#every-decision-waiting-on-you-yoyo-director-waiting).
