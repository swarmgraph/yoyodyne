---
id: why-work-is-not-starting
kind: guide
title: 'Why work is not starting'
covers:
    - internal/beads/schedulingwait.go
    - internal/readmodel/schedulingwait.go
    - internal/runstate/stall.go
    - internal/readmodel/stall.go
    - internal/readmodel/stalllines.go
checked_at: e3ab752f0038cb66bd284d3462c44e74e8fced1e
built: built
parent: status-and-factory-health
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-13T23:00:00Z
    reason: "moved out of docs/operations.md into the guides folder, a piece of splitting the operations guide by reader; the sections 'Reading why the scheduler has not started an item' and 'When nothing happened at all' are moved as they were, with only their relative links fixed for the new folder, and this opening paragraph added."
---
# Why work is not starting

Part of: overview > status-and-factory-health

This guide is for an operator who sees ready work in `yoyo status` or on the dashboard and nothing starting it. It answers why the scheduler passed a particular item over, where that reason is kept and when it is cleared, when a reason that has stood too long is shown as a problem and whose move ends it, and, for the case where nothing started at all, how a stretch of silence is recorded as a stall, how its start is dated, what a move onto a new build accounts for, which two readings notice it, and where it is read back. What becomes of a claim a dead run left behind is in [claims with nothing working on them](../operations.md#claims-with-nothing-working-on-them).

## Reading why the scheduler has not started an item

When a scheduling pass leaves a ready item unstarted — it would race a run in
flight, every free developer slot went to its preferred label's work, it is
covered by its children, a directive pauses it, it asks for something the tree
does not have — or leaves a decided repair or
re-run unstarted, it keeps that item's current reason. Read it in `yoyo status`,
under the not-startable line, or in the dashboard's admitted, startable, and
held-back lists. Each reason names what is in its way by what it is, with its
identifier after it, and says when the item was first passed over and since when
the current reason has stood.

Two more reasons are kept for an item the pass took lower work ahead of. An
item this session already tried — its run ended without finishing it, or a
check before the run refused the start — keeps what became of that attempt,
and says it is not started again until the item changes or the session
restarts; one whose start a check outside the work refused says instead that it
is tried again once a poll interval has passed. An item outside the epics the operator named keeps the refusal, with
the command that lets it start, wherever the pass then started work lower in
the order; one the pass passed over without starting anything lower keeps
nothing, so a queue mostly outside an epic is not written over at every pass.
Both are cleared by the first pass that finds the cause gone, whether or not a
slot reaches the item: a new session holds none of the last one's attempts, and
an item added to a named epic, or with epic mode turned off, is refused no
longer. An item the Lead Product Manager placed first says its kept reason on
the same line as its placement, so the reason is shown whether or not a
developer slot stands empty.

An item the tracker does not offer as ready at all keeps a reason too, where
all that holds it is other work: an unfinished item it depends on, its
parent's change that has not landed, or a parent it was broken out of that
waits on unfinished work, in which case the reason names that parent and what
it waits on, each by title with its identifier after it. The parent is named
even while somebody is working it and it has left the backlog, and so is an
item it depends on itself that somebody is working: the reason names that item
with its state, such as in progress, where the tracker's link to it carries
none. An open epic's standing in `yoyo status` says the same of a member,
naming each unfinished item it waits on and its state, and asks somebody to find
out why the tracker does not offer it only where it waits on nothing
unfinished. Every pass that
reads the queue writes this reason for the whole queue, not only for the items
a free developer slot reached, and the first such pass that finds the item no
longer held that way clears it; until then `yoyo status` stops saying it as soon as the item reads
as ready. Work a conversation carries, work somebody parked or is holding, and
a step only a person can take keep no such reason, because the item already
says what holds it.

The reason is one value per item in the tracker's metadata,
`yoyodyne_scheduling_wait`, beside the item's notes and never in them: a pass
whose reason is unchanged writes nothing, a changed reason replaces the value
and keeps the time the item was first passed over, and the run that starts the
item clears it before its developer is invoked. A dispatch refused before the
run starts leaves it as it was. A failed clearing write does not stop the run:
the run records that it is owed, `yoyo status` names it on the run and under
"Needs a human" as a step the harness still owes, and `yoyo reconcile` retries
it once the run's lease is free, leaving alone any reason a later pass recorded
in the meantime. While the clearing is owed, the run in flight hides the old
reason from every list.

The value is what the last pass that passed the item over said. Every pass still
asks every question afresh, and nothing the scheduler decides reads this value,
so it changes no scheduling rule, reservation, priority, or budget.

A reason that has stood unchanged for longer than
`execution.scheduling_wait_problem_after` (default `1h`) is shown as a problem,
first in the list, with whose move ends it. That owner is the one the idle line
and the stall alarm already give for the same kind of wait — "nobody's" for a
wait behind a run in flight or a slot's preference, the harness's for a decision
recorded and not yet carried out, the development manager's for a prerequisite
the tree does not have, the operator's for a directive only he can resolve —
and not an owner decided here. A wait on other work is never shown as a
problem for how long it has stood: it lasts as long as the work it names, and
that work is where a problem shows. The JSON reading carries the same items as
`scheduling_waits` and the problems among them as `scheduling_wait_problems`.

## When nothing happened at all

Under the four lines, `yoyo status` reads back every stretch in which this
product went quiet: nothing started at all, while the tracker reported work
ready, and no hold, no full machine, no still-moving run, no provider usage
window and no move onto a new build within its limit accounted for it.

Work the tracker reports ready counts only where a developer run could be
started for it: not work a conversation carries, not parked work, and, while
epic mode is on, not work outside the epics the operator named. So a quiet line
whose only ready work is outside the named epics opens no stall; one with a
member of a named epic ready still does.

```text
nothing started on this product for 7h30m0s from 2026-08-31 23:05 PDT, with 3 items ready; it cleared at 2026-09-01 06:35 PDT
  the session choosing work last recorded watching at 2026-08-31 23:05 PDT, and has said nothing since
  cleared by: 1 developer run(s) are in flight and still moving
```

The second line is the one to act on. A stall cannot say why it happened —
it is precisely the absence of anything having been written down — so what is
recorded beside it is the last thing the watch log holds, and that is what tells a
scheduler that died from one that is wedged: a session whose last word was
`stopped` wants starting, and one still claiming to be `watching` wants killing
first.

**The silence is measured from the last moment anything held a developer
slot**: the later of the last run start and the last run end. That is the
`from` in the first line. A slot is held for the whole of a run, so a run
ending moves this moment on just as a run starting does. Until
yoyodyne-ifd.428.19 it was measured from the last start alone, and that was
wrong in one repeating way. The watch fills every free slot in one pull, and
runs take more than an hour. So when a batch ended there was an instant with
nothing in flight and a last start over an hour old. The watch read a stall at
exactly that instant, a second before the pull that refilled the slots. On
2026-09-24 the last twenty alarms were all that shape. A slot free for seconds
before a pull is not a stall now. Slots free for the whole threshold still are.
One kind of end does not count. A run whose process was already gone is ended
by the harness: `yoyo reconcile` settles it, or the claim audit cancels its
claim. That end is when the harness noticed, not when the run let its slot go.
So such a run counts as holding its slot only until its record last moved,
which the settlement keeps on the run as `settled_quiet_since`. A sweep
therefore still opens the stall right after it settles a dead line, dated from
when the line went quiet rather than from the settlement.

**Ready work has to have waited as long.** The tracker keeps no time for an
item becoming ready: one waiting on another becomes ready the moment that one
closes, and nothing on it changes. So the wait is dated from the scheduler's
own records on the watch log, and nothing new is written for it. Where the
newest running session has an account of empty slots standing, the wait began
when that stretch of leaving a slot empty beside ready work began. Where it has
none standing, the wait began no earlier than that session started. Where no
session runs, the wait is dated from the last held slot alone. The `from` is
the later of that moment and the last held slot. A watching session takes
its own reading at the top of each poll, before that poll's pull, so it also
dates the wait no earlier than its previous pull where no stretch stands: that
pull left nothing waiting, and work that became ready while the session slept
has not been pulled yet. Work that became ready a minute after an idle night
has waited a minute, not the night, and a scheduler that restarts onto a new
build just after work became ready is not a stall at its first reading. The
sweep is told of no pull, so where its reading falls between work becoming
ready and the session's next pull, after a session has stood idle with no
stretch of empty slots for longer than the threshold, it can still date the
wait from the session's start; that window is at most one poll.

**A move onto a new build accounts for the quiet, up to the move's limit.**
While the scheduler [winds down to restart onto a newly installed
build](restarting-into-a-deployed-build.md) it starts nothing
new on purpose, and every line it writes meanwhile says it is winding down and
the bound on that. So a reading taken while those lines stand, or after the
scheduler's last line said it was stopping to restart and before the session
on the new build has written its first, records no stall and clears one that
stood; from that first line the wait is dated from the new session's start, as
above, which covers its first pulls. The move's limit is the bound on winding down,
or the latest check it says it waits out past the bound, and then five minutes
for the session on the new build to come up; for a scheduler already stopped
to restart, it is five minutes after the stop. Past that limit the move
accounts for nothing, and the stall it opens says so beside the scheduler's
last word: when it began winding down or stopped, when it was to be on the new
build, and that it is still winding down or that nothing on the new build has
written since. A watching session looks for a newly installed build before it
takes its own reading, so the reading made at the moment a move falls due
already sees it winding down.

What the message that wakes somebody says beside that is the last poll's own
account of the queue — "33 of the 47 admitted items are awaiting carry-out of
decisions already recorded", and the next mover with it — which it reads from the
watch log rather than from the stall, and only where that poll was made after the
silence began.

What that bound refuses is an account a start overtook: something ran after the
poll and the line then went quiet, so the queue has not been read since it moved.
A session that died carrying a run is the usual way that happens, and there the
message names no cause and points at the chooser. It does not refuse the account
of a session that died while idle, which polled after the last start — that
message names the cause, because the items really are held, and a named cause is
therefore no evidence that the session is alive. The chooser's last word is what
says that, in the message exactly as in this listing: a session that last recorded
something and has said nothing since wants looking at whatever the queue is
holding. This listing keeps that last word and no cause, because the stall record
is the absence and the account of what was in the way of the queue belongs to the
session that read it.

This is the one history in the harness that nothing else keeps, and the reason it
exists is that the process which would have recorded a stall is the process a
stall means has died. A session that crashes writes no stop, so every other
surface reads a dead machine as a quiet one — which is exactly what happened on
2026-09-01, for seven and a half hours, until a person noticed.

**Two things notice, and between them they cover the two ways it happens.**
[`yoyo work --watch`](work/decisions-and-watching.md#noticing-that-nothing-is-starting) takes the
reading as it polls, at most once per `--stall-after`: that is the harness's own
loop, and it catches the session that is alive and has stopped starting anything —
a queue whose ready items are all claimed by runs that died, say. A session that
died itself writes nothing at all, so [`yoyo reconcile`](clearing-up-after-interrupted-runs.md)
takes the same reading as the last reading of the sweep that settles what a dead
process left behind — after every settlement, and before the two steps that
follow it and host runs: [continuing a usage-limit wait](waiting-out-a-provider-or-network.md#waiting-out-a-provider-usage-limit)
whose deadline has passed, and carrying a queued merge the settlement
[put back at its promotion](recovering-interrupted-runs.md) through its update.
That ordering is why it is that sweep and not another: a
killed run goes on saying it is in flight until the settling, and a phantom run
counted as activity would silence this for exactly the crash it exists to catch.
The two readings can land at the same moment. Each one reads the stall log and
appends to it under one lock shared across processes, so a stall is opened by
exactly one of them. The log then holds one line when a stall opens and one
more when it closes, with the same event id. `yoyo status` and the channel read
that pair as one stall.

Reporting has nothing to do with either. A product that never turned Slack on
records its stalls and reads them back here, and a product that did gets the same
record [taken to the operators](reporting/reporting-into-slack.md#reporting-into-slack) — again every
heartbeat and louder as it stands — by a sink that reads it rather than produces
it. That was the other way round until
`yoyodyne-ifd.295`, and it meant the products least able to notice a stopped
harness were the ones with no stall history at all.

How promptly a stall is noticed is `--stall-after` — ten minutes by default, and
the same flag on both commands — and, for the sweep, the cadence of whatever runs
it. The product's supervisor runs it on its
[maintenance pass](supervisor-passes.md#the-supervisors-maintenance-pass), every
`services.maintenance.every`; a product with that part off, or with no
supervisor running, schedules `yoyo reconcile` itself. A machine
running neither a watch session nor a sweep records no stalls, so this listing is
empty on one; the sink says so when it starts, because that is the state nobody
would think to check for.

A product that has never gone quiet says nothing here at all. The five most
recent stalls are printed, newest first, and `--json` carries every one of them
under `stalls`; naming an item leaves them out, because a stall is about the
product rather than about any piece of work.
