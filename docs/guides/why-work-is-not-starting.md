---
id: why-work-is-not-starting
kind: guide
title: Why work is not starting
covers:
    - internal/beads/schedulingwait.go
    - internal/readmodel/schedulingwait.go
    - internal/runstate/stall.go
    - internal/readmodel/stall.go
    - internal/readmodel/stalllines.go
    - internal/orchestrator/claims.go
    - internal/beads/claimassignee.go
    - internal/orchestrator/leftoverassignees.go
    - internal/runstate/assigneecleanup.go
    - internal/orchestrator/conversationlanding.go
checked_at: 118d98d1d863a56396162610b3e7f92594f53fca
built: built
parent: status-and-factory-health
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2027-01-01T07:29:41.968483Z
    reason: The section said the reconciling sweep settles every kept wait but four, including a run parked on an unanswered tracker read, which it leaves to a watching session (reconcile.go, parkNothingServes and the tracker case); its list of waits that keep a claim also left out several that AwaitingContinuation keeps.
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2027-01-01T07:29:41.968483Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 193, for document-193.1 under the automatic approval policy
---
# Why work is not starting

Part of: overview > status-and-factory-health

This guide is for an operator who sees ready work in `yoyo status` or on the dashboard and nothing starting it. It answers why the scheduler passed a particular item over, where that reason is kept and when it is cleared, when a reason that has stood too long is shown as a problem and whose move ends it, and, for the case where nothing started at all, how a stretch of silence is recorded as a stall, how its start is dated, what a move onto a new build accounts for, which two readings notice it, and where it is read back. It then covers the work that left the ready queue without anything working on it: a claim a dead run left behind, and how the harness gives it back; who holds an item, and the assignee a claim sets and clears; and work a role's conversation carried, which a pull closes once its revision has landed.

## Why each ready item has not started

`yoyo status`, its lists, the dashboard, the stall alarm
and the hourly Slack line all ask one question of each ready item, and give the
first of these on record:

1. Something that stops all new work: your pause, a hold on new work, a provider
   that is away or at its usage limit, a target branch that has diverged, the
   scheduler moving onto a new build, or no scheduler running.
2. The reason the scheduler kept on the item, in its own words, with its date.
3. Epic mode, where the item is outside the open epics or its epic's budget is
   spent. Work outside the open epics is listed under this even while something
   in the first line stands, because lifting that would not start it.
4. The scheduler's account of the slots its latest look left empty, where it
   names a cause, such as the limit on open pull requests with the count and the
   limit.
5. Every developer slot being taken. A document being landed and a run whose
   process is gone hold no slot, so neither counts.

The second and fourth count only while the scheduler is still looking: once its
latest look began more than ten minutes ago, it has hung, and what it said
before then is not why nothing starts now. A reason of a kind this build does
not know is passed on in the scheduler's words, with nobody named to move it.

**A stall is said only over a ready item none of these explains**, beside a free
developer slot, once both have stood ten minutes. It counts and lists those
items and no others. Before the ten minutes such an item is shown as ready, with
nothing said against it. Every item that has a reason is listed under that reason
instead, and is never called a stall.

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
wait for a slot's preference, the harness's for a decision
recorded and not yet carried out, the development manager's for a prerequisite
the tree does not have, the operator's for a directive only he can resolve —
and not an owner decided here. A wait on other work, or behind work under way
that changes the same files, is never shown as a problem for how long it has
stood: it lasts as long as the work it names, and that work is where a problem
shows. The JSON reading carries the same items as
`scheduling_waits` and the problems among them as `scheduling_wait_problems`.

While the harness's state is being moved to the new home, every pull starts
nothing: no run, re-run, recurring pass, merge queue pass or delivery, and no
role is woken. The pull records why its free slots are empty as a rule keeping
work out, in the words "the state is being moved to the new home", and the
harness moves it: the slots are filled at the first pull after the move ends.
Every product whose state is in the same home holds back the same way. The
banner above the four lines on `yoyo status`, the dashboard and Slack says the
move is under way, naming the supervisor that began it and when, and
everything under it goes on saying what the state holds. Meanwhile the
dashboard refuses every act taken from the page, and the command line every
command that would write state, such as `yoyo pause` or `yoyo triage`, each with
a message saying the state is being moved and to try again after. A command that
only reads still answers, but it does not first settle the runs whose process is
gone, as it would at any other time: it says in one line that they are left until
after the move.

None of this is reported as a fault. However long the move takes, it is not a
stall, and once it ends the wait for ready work is counted from its end. A
recurring pass that fell due while it stood is recorded in `yoyo sweeps` as
missed because of the move, with no report filed. The supervisor's own schedules
start nothing either: its maintenance pass leaves out `yoyo reconcile`, the live
sandbox checks and the release cut, and its forge check, checks on main, document
checks and daily document upkeep pass wait, each saying why rather than recording
a failure. What was due is done once the move has ended. `yoyo work
--watch` is the one command among these that still starts: its pulls start
nothing until the move has ended.

## When nothing happened at all

Under the four lines, `yoyo status` reads back every stretch in which this
product went quiet: nothing started at all, while the tracker reported work
ready, and no hold, no full machine, no still-moving run, no provider usage
limit still waiting to reset and no move onto a new build within its limit accounted for it.

Work the tracker reports ready counts only where a developer run could be
started for it: not work a conversation carries, not parked work, and, while
epic mode is on, not work outside the epics the operator named. So a quiet line
whose only ready work is outside the named epics opens no stall. Neither does one
whose every ready item has [a reason on record](#why-each-ready-item-has-not-started):
the alarm counts only the items that have none.

```text
nothing started on this product for 7h30m0s from 2026-08-31 23:05 PDT, with 3 items ready; it cleared at 2026-09-01 06:35 PDT
  the session choosing work last recorded watching at 2026-08-31 23:05 PDT, and has said nothing since
  cleared by: 1 developer run(s) are in flight and still moving
```

The second line is the one to act on. A stall cannot say why it happened —
it is precisely the absence of anything having been written down — so what is
recorded beside it is the last thing the watch log holds, and that is what tells a
scheduler that died from one that is stuck: a session whose last word was
`stopped` wants starting, and one still claiming to be `watching` wants killing
first. The stall check `yoyo reconcile` takes, and the one a watching session
takes of itself, read which session is still running from the product's watch
lock, as `yoyo status` does: a session that died without writing its stop is
recorded as `no watch session is running, so nothing pulls the queue; the last
one, watch-…, last wrote at … and never recorded stopping, and no process holds
the product's watch now`, or, where another session replaced it, the
session holding the lock is the one named. The diagnosis of a missed recurring
pass reads the lock the same way, so a pass the dead session took and never
finished is not named as one that may have held the missed pass.

**The silence is measured from the last moment anything held a developer
slot**: the later of the last run start and the last run end. That is the
`from` in the first line. A slot is held for the whole of a run, so a run
ending moves this moment on just as a run starting does. It was once
measured from the last start alone, and that was
wrong in one repeating way. The watch fills every free slot in one pull, and
runs take more than an hour. So when a batch ended there was an instant with
nothing in flight and a last start over an hour old. The watch read a stall at
exactly that instant, a second before the pull that refilled the slots. On
one day the last twenty alarms were all that shape. A slot free for seconds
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
sweep, `yoyo reconcile`, takes its reading from outside the scheduler, so it
reads when the scheduler's latest pull began from the stamp the scheduler
keeps beside its watch lock: the session holding the lock rewrites the
stamp's `pulled_at` at the start of every pull. Where the lock is held, the
stamp names the newest running session on the watch log, and `pulled_at` is
set, the sweep dates the wait no earlier than that pull, as the session does
of itself. So the next piece of a chain, made ready seconds before a sweep by
the piece before it landing, is not read as having waited since the session
started. A scheduler whose loop has stopped stops stamping, so its `pulled_at`
grows old and the wait is still dated from it. Where the lock is not held, the
stamp names another session, or it has no `pulled_at` (one written by a build
from before the field), the sweep dates the wait from the session's start as
it did before.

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
surface reads a dead machine as a quiet one — which is exactly what once happened,
for seven and a half hours, until a person noticed.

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
it. That was once the other way round, and it meant the products least able to notice a stopped
harness were the ones with no stall history at all.

How promptly a stall is noticed is `--stall-after` — ten minutes by default, and
the same flag on both commands — and, for the sweep, how often whatever runs
it repeats. The product's supervisor runs it on its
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

## Claims with nothing working on them

[The stall reading](#when-nothing-happened-at-all) catches a line that has stopped over a queue with work in it,
and it is blind by construction to the case beside it. The harness claims a work
item at the start of every run, and nothing gives the claim back when the process
holding it dies — so what a killed run leaves is an item the tracker calls in
progress, a run record nobody is writing to, and a scheduler that will never
choose the item again, because it chooses from what the tracker calls ready and a
claimed item is not ready. An item under a dead claim has left the ready queue,
so a machine whose only startable work is sitting under one reads from every
surface here as a drained queue: nothing held, nothing running, nothing ready,
nothing wrong.

That once cost four nights of throughput in one week, twice inside an
hour on the last of them, and each time the line was idle until somebody looked
in the morning.

A watching session now audits the claims against the runs on every pull, before
it consults the intake hold or its own capacity, and before it sits out
[a provider nobody can reach](waiting-out-a-provider-or-network.md#waiting-out-a-provider-nobody-can-reach) — which
is the placement that matters, because a held queue is often the session's own
brake, placed exactly when runs are failing one after another, a machine whose
every slot is held by a run that died never gets as far as reading the queue at
all, and a run killed before a login expired is exactly as dead through the wait.
A claim with no run alive behind it for half an hour is given back:

```text
<item-id> was claimed with nothing working on it and was given back to the queue: its run <run-id> ended failed at 2026-09-03 15:14 PDT and the claim outlived it
```

Giving the claim back is only half of it, and the other half is what makes the
item actually startable. A killed process leaves a run record that still says it
is in flight, so it goes on filling a developer slot and the scheduler goes on
passing the item over as already running however open the tracker says it is. So
the audit ends that record too, under the run's own lease — which is also the
only test of liveness that is not a guess, because a lease belongs to a live
process and the operating system drops it when that process dies, so a lease the
audit can take is a process that is gone. The ending is recorded as **cancelled**:
nothing here judged the change, and the branch and worktree the killed run left
are untouched, exactly where they were. Where neither is there, the item is pulled
again on the same pass, with nobody having typed anything. Where either is, the
run is on the development manager's list of stopped runs, and the item is held
until she decides what happens to what it left. Every run that ends cancelled
while it holds its item is on that list, with how it ended and who or what
cancelled it, unless she stopped it herself, until she decides or a later run of
the item starts; the health check names the same runs.

This settles a much narrower set than [`yoyo reconcile`](recovering-interrupted-runs.md)
does and never overlaps it: it moves no refs, removes nothing, closes nothing,
and touches only runs that have gone quiet past the threshold with no wait
recorded on them.

A tracker that will not answer costs the audit and nothing else. It is the one
reading in the pass that is reported rather than retried by the session — the
listing itself is asked again, twice, when its bound kills it, as
[every listing is](waiting-out-a-network-or-tracker.md#a-tracker-that-does-not-answer-a-listing) — because the pass has
answers that need no tracker at all — a held intake is read from a switch — and
an operator running `yoyo work` on a machine whose tracker is down should still
be told what is holding it.

Alive means the run's own record still moving, not the status field saying it is
in flight: a killed process leaves a record that goes on claiming to be running,
so the test is whether anything has been written to it within the hour — and then
whether its lease can be taken, which is the answer the timestamps were standing
in for.

Four kinds of claim are never given back. A run that stopped short and is owed a
continuation keeps its claim however quiet it has gone. That covers a run in any
of these states:

- waiting out a [usage limit](waiting-out-a-provider-or-network.md#waiting-out-a-provider-usage-limit), an
  [overloaded provider](waiting-out-a-provider-or-network.md#waiting-out-an-overloaded-provider) or
  [a provider nobody can reach](waiting-out-a-provider-or-network.md#waiting-out-a-provider-nobody-can-reach);
- parked by [`yoyo pause`](choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it);
- held up by an unresolved directive, or by work its item depends on;
- parked because
  [the tracker would not answer](waiting-out-a-network-or-tracker.md#waiting-out-a-network-that-dropped) the read made
  where a run decides whether to go on;
- [put back at its promotion](recovering-interrupted-runs.md), or handed back by
  the merge queue, to be brought up to date with its target;
- stopped because [the harness stopped its provider on time](when-a-provider-stalls.md);
- waiting for the forge's checks, for the hold on reviewers to lift, or for its
  epic;
- held by the development manager, or one they have asked to have continued;
- stopped for a restart because its process was asked to stop.

The audit leaves each of those as a wait. What ends the wait differs:

- [`yoyo reconcile`](clearing-up-after-interrupted-runs.md) continues a usage
  limit or overload wait once its deadline has passed with no process serving it,
  and carries an update onto the target through as its last step.
- A watching session continues a run once the work its item depends on closes,
  once the tracker answers, once the forge has answered, once the hold on
  reviewers lifts, or once its epic lets it go on.
- A pause that still stands is the operator's to lift.
- The reconciling sweep, not the audit, settles a run once nothing has continued
  it for half an hour, where it was waiting on a provider nobody could reach and
  its next probe has passed, on a pause since lifted, on an unresolved directive,
  or on a provider the harness stopped on time. It does the same where the forge
  answered a wait for checks and the process that took the run up let go of it.

A run waiting like this has usually let its process exit, so its record goes as
still as a killed one's, and its item is claimed on purpose with the worktree
and developer session that continuation needs. Every one of those is a wait that
is still pending, which is the whole rule: how many repair rounds a run has
already been through is history rather than a wait, so it says nothing about
whether the run is coming back and a run killed after one is a dead claim like
any other. The question is asked again under the run's lease before anything is
written, so a run that parks between the two keeps its claim.

And a claim with no recorded run behind it at all is left alone: the harness
reserves a run before it claims anything, so such a claim is somebody's own and
not the harness's to take back.

An item whose latest run already promoted its change is left alone too, and that
one is left for `yoyo reconcile` rather than for a person: the change is on the
target branch and the item wants closing rather than developing a second time,
which is what the sweep does from the promotion the record holds.

**And an item whose latest run ended holding its change is left alone, whatever
the claim says.** A claim there is not a claim nothing is working on: it is the
one thing saying an item whose change is sitting on a branch is spoken for, and
giving it back buys a fresh run started over the top of that change. Five
endings are in the class, and they are the same five the pull's own
[hold](work/choosing-the-work.md#what-holds-an-item-whose-run-stopped) reads, so the two cannot
disagree about one run:

- **An approved change the environment stopped** short of its promotion, which
  `yoyo triage resume` finishes. The audit leaves it for that verb, as it leaves
  a wait for the sweep.
- **A run that left somebody a blocker** with its change still on its branch — a
  replay that conflicted against a target that moved, first among them.
- **A run that died inside its own process** with its change still on its
  branch. This one is the ending nothing announced: such a run deliberately
  hands nobody a blocker, so its record ends `failed` rather than `stopped` and
  every rule that looked for a blocker read it as an item with nothing holding
  it.
- **A run whose check stage its bound stopped**, which ends `timed out` with
  its finished change on the branch. The harness
  [continues it at its checks](checks-and-review-limits.md#what-a-check-stage-may-cost-and-where-the-whole-suite-runs)
  once the load allows, and the audit leaves it for that.
- **A run that ended cancelled while it held its item**, with its branch or
  worktree still there, which is on the development manager's list of stopped
  runs. One that kept neither, whatever stopped it — the operator, a move to a
  new build, the AI provider's usage limit, or a process that went away — holds
  nothing: it is not on her list, its claim is given back, and the item is pulled
  again in its ordinary priority order, neither ahead of fresh work nor behind
  it. A run already on her list leaves it at the next build of the list once its
  branch and worktree are both gone, closed by the harness as `nothing kept`.

The death inside a run's own process is what this rule was written for. Once a run's
change was approved and then stopped at the promotion by a
tracker read that timed out; the run ended `failed` with its branch
preserved and its pull request open, and the docket named the harness and `yoyo
triage resume`. Within the hour the audit read the item as a claim with nothing
working on it and gave it back, the next pull started a run from scratch, and
that run spent a developer and a reviewer re-deriving the change that was
already on the branch and integrated it a second time.

A run whose process was killed has no ending on its record, so the audit ends it
and gives its claim back however much of its half-finished change is on disk.
What is on disk decides what comes next: where the branch or worktree is there,
the run is on the development manager's list and the item is held until she
decides; where neither is, the item is pulled again.

Whether the change is still there is asked of the repository as the audit reads
the claim — the run's branch and its checkout, looked for — and never of the
run's removal flags, which are what a cleanup remembered to write. A look that
could not be made keeps the claim. And every release says on the item what the
look found, because "nothing was working on it" is a sentence about processes
and was read as one about the change: once the development manager
crossed an item's re-run cap reasoning that its run had left no
preserved change, from a release that said nothing either way, while the run's
branch held the approved change. A release whose item is held for the
development manager reads:

```text
The harness released the claim on this item at 2026-09-22 18:43 PDT: its run <run-id> was recorded as still in flight and last wrote to its own record at 2026-09-22 18:01 PDT, so the process holding it is gone. Nothing was working on it. Its run ended cancelled while it held the item, so what happens to it is the development manager's to decide, and nothing pulls the item until she has.
What the run left: branch <branch> (checked and there at 2026-09-22 18:43 PDT); worktree …/<worktree> (checked and NOT there at 2026-09-22 18:43 PDT). That change is still there; a run started for this item should pick it up rather than derive it again.
```

Any other release says instead that nothing was working on the item, "so it was
released to be pulled again".

A release written before the audit looked says none of that, so
[the convergence sweep](clearing-up-after-interrupted-runs.md) corrects it: where a
released claim's run still has its branch standing and the release did not say
so, the sweep appends a correction to the item naming the branch, the commit it
is at, and why it is kept, and records on the run that it did, so the item is
told once. `yoyo reconcile` prints the branch as kept with its item corrected.

Each release is
[sent to the operators once](reporting/reporting-into-slack.md#reporting-into-slack), in the item's
own thread, as the degraded harness it is. It is said once and never repeated:
what follows is the item being pulled again, or the development manager deciding
about a run the release says is hers, and each says so itself.

The two deaths are worded apart because they are two different histories and a
reader acts on the difference: a run that ended left the claim behind by
finishing without giving it back, which is a hole in the pipeline, and a run
still recorded as in flight is a process something killed. What is done about
them is the same either way, so neither line hands you a chore.

### Who holds an item, and the assignee a claim sets

A claim also sets the item's assignee, to this machine's Git name, because that
is what `bd update --claim` does. The claim records in the item's metadata
(`yoyodyne_claim_assignee`) that it set that name, and every write that gives
the item back afterwards — closing it, blocking it, releasing it, reopening it
after an evidence landing, returning it labelled for the architect's design,
clearing a stale block — clears an assignee so
marked. An assignee a person set by hand is never marked, so nothing the harness
does clears it. If the clear after a give-back fails, the give-back still
stands, and the name stays marked as the claim's, so every surface below says
it was left by an ended run's claim rather than set by a person. The next run
on the item keeps the mark, and its own give-back clears the name.

Nobody reads the assignee to decide anything; it is there for people reading
the tracker. The dashboard's card on an item and `yoyo status <item>` say who
holds the item in so many words: a running run; a person, where the name is not
marked as a claim's, no run has ever claimed the item and it is not marked in
progress; or nobody. An item marked in progress that no run has ever claimed is
held by nobody, and the line then says what its row on the dashboard says:
that it is done in a role's conversation, parked, needs a design, needs a step
only a person can take, or is covered by its open pieces, and who or what moves
it. Only where none of those holds it is the mark itself said, with the name it
is under and what clears it. For any other item nobody holds, the line says so
where the name was left by an ended run's claim, or most likely was, because a
run has claimed the item before and nothing marks the name. The tracker view the
roles read does not read the run records, so a name nothing marks is said there
only to be the assignee and not recorded as set by a run's claim.

Claims made before they recorded their name left it on every item they
touched. The scheduler clears those names by itself, on its first pass after
this change: it clears the assignee on every unfinished item a recorded run
claimed and no run is working on now, appending a note to each, and leaves the
name where no run ever claimed the item, because a person set it. It does not
clear a name from under a run that holds the item; where a recorded run's
claim set that name, it marks it as the claim's instead, so the give-back that
ends the hold clears it like any other. That pass prints one line saying how
many it cleared and left, and the whole list is kept in `assignee-cleanup.json`
in the product's state directory, beside the run records; that file is also
what stops the clean-up running again. A pass that cannot read the tracker,
that the tracker refuses a clear or a mark in, or that cannot write the file
writes no record and says so, and the next pass runs the clean-up again, so
nothing here waits on a person. `yoyo tracker unassign` runs the same clean-up
by hand whenever you want it again, and `--dry-run` lists what it would do and
changes nothing.

## Conversation-carried work that has landed

The other thing a pull closes for you is work no run ever carried. An item
admitted for a role's conversation — `executor: conversation:architect` — lands
as a revision in a document that role owns, and once nothing read
that revision back to the tracker: the Lead Product Manager closed such items on
evidence some turns later, and one of them had a developer run spent on it
first. Now every pull reads the documents each marked role owns, along with
each item's title, description, design and acceptance criteria. A revision by
that role whose reason opens with the item's identifier counts toward closing
it. An item whose text names documents the role owns, by path
(`docs/designs/artifact-contract.md`), by file name (`artifact-contract.md`),
or by an identifier of three or more words or with a digit
(`v1-harness-design`), is closed at the pull that finds every one of those documents carrying such a
revision. An item that names none is closed at the pull that finds the first
one, in any document the role owns:

```text
<item-id> was closed: its architect landed as the 2026-09-06 22:30 PDT revision of docs/designs/management-and-supervision.md
```

The close reason on the item names the document, the revision, the convention
it was read by, and the revision's own words, so a close you disagree with is
one you can read and reopen with a note — and the reopen holds, because the
revision is recorded on the item ahead of the close and a pull that finds the
item open and still carrying it leaves it alone until a later revision lands.
The close reason also says which kind of close it was: for an item that names
documents it lists the revision of each, and for one that names none it says
no named document was checked. A revision opening with the item's identifier in
a document the item's text does not name closes nothing: it is written onto the
item's notes once, as related, with the named documents that still have no such
revision, and the item stays open. A revision that mentions an item further
into its reason closes nothing either. A parked item is never closed this way,
whatever has landed: the pull names it, saying what it is parked for, and it
stays open until the Lead Product Manager closes or retires it, or releases it,
when the next pull closes it. A landing the tracker will not close is
reported on the pass and left for you, and so is the one case a person has to clear by hand — a close the tracker
refused after the revision was recorded and the record could not be taken back
off, which the pass names with the metadata key to clear. [How work
flows](work/choosing-the-work.md#work-a-conversation-carries) says what is read and why,
and [what identifies a document](documents/document-identity.md#artifact-identity) says how to write
the revision so it is read.
