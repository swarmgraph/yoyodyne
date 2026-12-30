---
id: watching-and-waiting
kind: guide
title: 'Watching and waiting: why ready work has not started, watching the queue, and pull requests waiting for a person or the team'
covers:
    - internal/config
    - internal/orchestrator
checked_at: 73922587ea0e3c686c71460df6b51f7b6314b69b
built: built
parent: runs
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-08T09:00:00Z
    reason: 'Split out of docs/guides/configuration/runs.md, the second part of bringing that guide under 60 KB (yoyodyne-nsx2.1). The text is moved, with an opening paragraph added, its headings raised one level, and its links repointed; nothing else in it changes.'
---
# Watching and waiting: why ready work has not started, watching the queue, and pull requests waiting for a person or the team

Part of: overview > configuration > runs

This guide is for an operator who leaves the harness watching the queue, or
whose landed work waits on a person or on the team's branch. It answers how
long a reason for not starting an item may stand before it is shown as a
problem, how `yoyo work --watch` waits, holds intake and moves onto a new
build, how many pull requests may wait for a person to merge before new work
stops, how the harness waits for the team's branch, and how its own batch pull
request into that branch is opened and merged. [Scheduling ready
work](scheduling.md) says how ready work is chosen in the first place.

## Saying why ready work has not started

```yaml
execution:
  scheduling_wait_problem_after: 1h   # the default
```

Every pass keeps, on each ready item it did not start, on each item the tracker
does not offer because it waits on other work, and on each decided repair
or re-run it left unstarted, the reason it gave, as one value in the item's
tracker metadata that a changed reason replaces and the run starting the item
clears. `yoyo status` and the dashboard read it back
([why work is not starting](../why-work-is-not-starting.md#reading-why-the-scheduler-has-not-started-an-item)).
`scheduling_wait_problem_after` is how long one reason may stand unchanged
before the wait is shown as a problem, with who has to act to end it; a wait on
other work, or behind work under way that changes the same files, is never shown
as a problem for its age. It must not be
negative; zero takes the default. It changes no priority, reservation, budget,
or scheduling rule: it says when a wait is reported, and nothing else.

## Watching instead of draining

`yoyo work` returns when nothing more is ready. `yoyo work --watch` does not: it
waits out an interval and reads the queue again, until you stop it.

```yaml
execution:
  work_poll: 60s                       # the default
  blocked_runs_before_intake_hold: 3   # the default
  brake_cooldown: 30m                  # the default
  brake_escalation_cycles: 4           # the default: two hours at that cooldown
  brake_probe_overdue_after: 45m       # the default
  redeploy_drain_limit: 15m            # the default
```

Nothing else about the pass changes, and nothing needed to. Every pull re-reads
the configuration and the intake hold, takes the queue in the order you set, and
records why it chose what it chose — so work you admit is picked up at the next
poll, a reprioritization at the next pull, and an item whose dependency landed
becomes pullable because the tracker says so. There is no change detection in it:
nothing between the readings is cached, and a run already in flight is never
preempted by any of it.

An idle session costs one local tracker read per `work_poll` and asks no provider
anything, so a queue that is empty overnight spends nothing — unless it has a
stopped run to [deliver](../work/decisions-and-watching.md#delivering-stopped-work-to-the-development-manager), or a
[recurring task](recurring-tasks.md) that has come due. Each of those is a turn and
is charged as one, so a project with an hourly task and an empty queue spends a
turn an hour rather than nothing.

**The intake hold is the remote brake.** It does not stop a watching session; it
brakes it in place — the session keeps polling, chooses nothing, and resumes
where it was when you release it. `yoyo pause`, the wider switch, parks the runs
too, and lifting it resumes them from their own records.

**Holding intake does not stop the spend above, and that is the distinction to
have in mind.** The hold stops the session *choosing work*, and the two things
that spend without choosing any are read before it: a stopped run reaches the
development manager and a due recurring task fires under a held intake exactly as
they do under a clear one. That is deliberate — a held queue is usually waiting on
one of those judgements, and withholding them would be the hold answering a
question nobody asked it — but it means an operator who holds intake to stop
spending is still charged a turn per cadence. `yoyo pause` is the switch that
stops those too.

**Four guards, because the loop no longer ends.**

**A watching session does not start the same item twice unless the item has
changed.** The case that forces this is a run that fails *before it starts* —
unreadable acceptance criteria, a context bundle that will not assemble. Nothing
is claimed and nothing is recorded, so the item is left exactly as ready as it
was: a drain tries it once and returns, and a watch with no memory would retry it
every interval forever. A provider that is not authenticated used to be one of
these and is not any more: that dispatch is
[a wait](../waiting-out-a-provider-or-network.md#waiting-out-a-provider-nobody-can-reach) the session
holds the item through rather than an attempt it remembers, so the item is
started when the login is renewed.

The rule covers every item the session has started, not only the ones that failed
that way, because the other cases that leave an item pullable with nothing
recorded — a run the intake hold or your `yoyo pause` stopped before it claimed
anything — would spin the same way. What lifts it is the item changing: what the
work says, what it is for, its priority, its status, what it depends on, and its
notes. The notes make the ordinary recovery work: a run that stops on a blocker
takes the item out of the ready queue and writes the blocker into its notes, so
when you release that item without editing anything else, the session sees an
item it has not tried and pulls it. Nothing the harness writes can clear the
cooldown of an item that stayed pullable, because it only appends to the notes of
an item it has claimed, blocked, or closed.

An item this session has already run and nothing has touched since is left alone
for the life of the session. Restarting the session, or touching the item, asks
for another attempt — and the restart it makes for itself when you deploy counts,
which is usually what you want, since a build you just installed is the likeliest
reason the attempt would go differently.

A start the environment refuses before reserving a run is eligible again after
one poll interval, without any change to the item. Uncommitted changes in the
primary checkout, a lost race for capacity, and failures to read repository
readiness, durable state, or architectural invariants leave no memory that the
work was tried and count nothing toward `blocked_runs_before_intake_hold`.
The refusing step records that the cause is outside the work. A sandbox that
will not spawn a shell is covered when that step marks its refusal that way.
A readiness read also covers an unmarked failed start while the checkout is
still refusing work.

The primary checkout's readiness is read at every pull before new work is chosen.
A watching session waits and reads again; a drain stops on the refusal. The watch
log, `yoyo status`, and the Slack heartbeat carry the cause, including
`runs cannot start: uncommitted changes in the primary checkout (<file>); commit or stash to release`.
Once you commit or stash, the next poll can start the queued work without a
session restart or an edit to the item. The harness's own short-lived files in the tracker's directory, its write locks
and the tickets its tracker calls hold in the `yoyodyne-writes` folder under `.beads`, are never counted as
uncommitted changes. Every way the harness takes a run up again asks about the
checkout before the run takes a developer slot: a run waiting for its pause to
end, such as a wait for GitHub's checks, and a stopped run the harness
continues or resumes, or puts back to bring its change up to date or to answer
feedback on its pull request. A refusal leaves the run as it was, holding no
slot, and it is tried again at the first poll or sweep after the checkout is
clean. Other refusals carry the condition and
the beginning of the cause separately, so bounding a long cause does not spend
the detail limit repeating the condition.

`blocked_runs_before_intake_hold` is the failure-storm brake, a different thing
from that cooldown: it is aimed at a broken machine rather than a broken item.
That many runs blocking one after another, with nothing landing between them,
holds intake — the same hold you would place — and the same poll summons the
development manager's [sweep](recurring-tasks.md) out of its cadence, with the
runs that blocked and the reason each blocked in the message that wakes her.
Any run that lands clears the count, and `0` turns the brake off, leaving you as
the only thing that holds intake. Only verdicts and check failures on a change
that was present count: a stop the environment made — a dirty checkout, a
tracker or a forge that did not answer, a sandbox that would not spawn, a
target branch that has
[diverged from the forge](../git-maintenance-and-a-diverged-target.md#unwedging-a-target-branch-that-diverged-from-the-forge)
so the harness will not catch it up — is a verdict on nothing and counts
toward nothing, and neither does a dispatch or a run the provider turned away
because nobody is logged into it or nobody can reach it, nor any run whose
record names a stop cause outside the work — a move to a new build, a login the
provider refused, the provider ending a session after its retries, the forge's
retries running out, a merge the merge queue held for a reason not about the
change, a direct merge the forge refused because the target branch's protection
requires the forge's own merge queue (recorded as `forge-queue-required`, naming
that setting), a check stopped at its time limit or the check stage stopped at
its bound once the harness's reruns are spent, a change no configured check
could run on, an approved change that lost the race to merge as many times as a
run may (`lost-races`), the reviewer's session running out of its time before a
verdict (`review-budget`), and failing tests the change did not touch that also
fail on the base commit it was built on (`base-failing`) — or a stop you or the
development manager asked for. Those are the only stops it leaves out. A replay
that stopped on the change past `execution.integration_retries_before_reconciliation`
(`integration-budget`) and the developer's session running out of its time
(`provider-budget`) still count. A run the harness's own step failed around,
such as a state it could not save, still counts; so does a run whose process died, though the
runs one claim audit finds dead together, such as every run a machine restart
ended, count as one; so do a cancellation that records nobody as having asked
for it, any other failure to publish to the forge, and a stop cause the running
build does not recognise, which the session's log also names each time it meets
one. A paused run never
counts, even when the note saying so on its work item could not be written:
the session says the note failed instead. That is
[a wait](../waiting-out-a-provider-or-network.md#waiting-out-a-provider-nobody-can-reach) no run can end,
and a brake tripped on it prescribes a decision about a change nobody judged —
which is what happened three times in five days: once over an expired login,
once when two of the three stops that tripped it came from outside the work,
and once when all three were one diverged target.

**The brake's hold does not wait on you while the harness is still working
it.** She decides what happens to it — to
release it, to keep it and probe the line, or to escalate it to the Lead
Product Manager, which you are told of — and the
watching session acts on the decision at its next poll. `brake_cooldown` is how
long the brake waits for that decision before it decides on evidence instead:
once it has passed with nothing recorded, the session starts one probe run under
the hold, and the probe landing reopens intake while the probe blocking keeps it
held, restarts the cooldown, and summons her again with the probe's own
stoppage beside the three. Where she has decided a repair of the run the last
probe ran, or a re-run of its item, the hold's next start goes to that
recovery, ahead of every other decision and every ready item, and the recovery
counts as the probe: its landing reopens intake and its blocking keeps the
hold. Every other decided recovery waits for the hold to lift, as fresh work
does. A probe stopped from outside the work is neither a
landing nor a blocking: it spends no cycle and summons nobody, and the next
probe still waits the cooldown, as it does when the session that started a
probe went away holding it — so probes never start back to back, however often
such a stop recurs. So a
broken machine is probed once per cooldown and
put to her each time, and a machine that was fine is choosing again within a
cooldown of the trip whether or not anybody answered. Thirty minutes is the
default: a summoned turn is minutes, so that is several answers' worth of
slack, and a summons the provider refused costs the line half an hour rather
than the two hours one trip once cost it. Zero waits for her summoned
turn and no longer.

**And the loop that makes has a bound.** On a machine that stays broken, each
blocked probe summons her again and restarts the cooldown, so the brake goes
round — one of her turns and one probe run per cooldown — and before the bound
nothing about it got louder unless she escalated it. `brake_escalation_cycles`
is how many of those summons-and-probe cycles the harness goes round before it
escalates the hold to the Lead Product Manager itself: the cycle that reaches
it is not put to her again, no further probe starts, and you are sent
[one direct message](../reporting/reporting-into-slack.md#a-brake-hold-the-harness-escalates), tagged
by member id, naming the cycles spent and what stopped the last probe. It is a
count of cycles rather than a length of time because the loop is what it
bounds; what it comes to in hours is the cooldown times it, and the default of
four is two hours at the default cooldown — the same bar the heartbeat raises a
stopped line to critical at. Every summons names which cycle it is and at what
cycle the harness stops asking, so she can escalate sooner herself. A hold the
harness escalated is still hers to release if the line turns out to be fine; a
probe decision on it is refused, because the bound ended the loop. Zero never
escalates on its own, which is the loop as it stood before the bound existed.

**And she is put the hold on every pass while it stands.** Every pass of the
development manager's, scheduled or summoned, carries the hold beside her
docket as a decision to make again: how long it has stood, how many developer
slots are idle under it, how long any probe run has been out, and what she
decided last, which never takes it off a later pass. She releases it or says
in her account what keeps it held. `brake_probe_overdue_after` is how long a
probe run may be out before it is put back on her list of stopped runs, naming
the run and how long it has been out, because a probe that neither lands nor
blocks leaves the line held with nobody asked about it. The default is 45
minutes; zero never puts a probe back.

So a brake hold never waits on you. Once it is escalated, by her or by the
harness at that bound, it is the Lead Product Manager's to decide — the
ownership registry's rule for the hold, under the operating rule that the brake
summons the development manager and never the operator — and you are told: the
hold is sent to you as escalated once, directly and tagged by member id, the
moment the first escalation is recorded — one message for the hold whichever of
the two escalated it, and none more if the other follows. It is not
[a finding for you](../steps-only-you-can-take.md#where-a-finding-that-needs-your-hand-goes),
and the hourly line that carries it afterwards stays in the channel.
The trip itself is sent to you directly too, once and tagged, the moment it is
recorded, naming the runs it counted and `yoyo release`: it is not yours to
move while the harness is working it, and the message says whose it is, but it
is the one hold you did not place. `yoyo release` and the conversation's
`/release` still lift any of them sooner.

The hold records which of you placed it, and everything that reports one says
so: "the harness's own brake placed it after 3 run(s) blocked in a row with
nothing landing between them, which is the configured brake at 3" rather than a
hold attributed to you — and, for the brake's, what is deciding it and when the
probe starts if nobody does. It matters because what you do about a stopped
line depends entirely on which of the two stopped it, and a brake that trips
over a hold you already placed leaves yours standing, still yours, and summons
nobody over it. The brake's hold also names the runs it counted — each with its
item and what stopped it — on the channel's message and on `yoyo status`'s
fourth line, under whoever the hold is waiting on, and a release is said once,
naming who lifted it.

And the session says what it is doing, because an idle session and a dead one are
otherwise the same silence. Each transition — watching, idle, braked, blocked, resumed,
stopped — is recorded once, where `yoyo status` prints it and the Slack sink
posts it. A session idling all night writes one line rather than one a minute. A
stop says whether it is an ending or a restart, so the one below reads as a
session coming back rather than a line waiting for you to start another.

**Beyond the three: a reading of the harness that fails does not end the
session.** The tracker is a database a reconcile and every settling run write to,
so a reading that fails is contention far more often than a store that is broken
— and a session that exited on one left the queue idle until an external job
noticed. A watching session waits and reads again, two seconds doubling to
thirty, and stops only once the readings have gone on failing for five minutes,
saying how long it tried. None of it is configured: the numbers are the harness's
and the same for every product. A drain still stops on the first one, and so does
either kind of pass on a pull that assembles and is unusable — a capacity of
zero, or a `--budget` with nothing to price it — because that is a decision about
the configuration rather than a reading that failed.

**Beyond the three: a watching session takes up a build deployed over it.** It begins its move as soon as a newer build is installed, with no least time between moves, so the scheduler moves onto a new build together with Slack, the dashboard and the supervisor. It moves onto the newest build installed at the moment it restarts, so builds that land while it winds down are never moved onto one by one. It must be running on the newest build within 15 minutes of when the supervisor first recorded it behind, or within the time limit of a merge queue check it waits out while winding down and 15 minutes past that; a newer build landing meanwhile never starts that count again. A session that has not begun its move by then is restarted by the supervisor, which pauses its runs with their work kept, as the restart below does; one still winding down past it is named on `yoyo status` and by the factory health check with what holds it, and nothing ends a run to meet the limit. A machine that slept has the 15 minutes counted again from its wake ([moving onto a deployed build](../starting-and-stopping.md)). The limit is held in code; `execution.build_move_interval`, which once set a least time between moves, is still accepted and does nothing, and `yoyo doctor` says so.
When a newer `yoyo` is installed — you rebuild it, you
install it — the session drains: it restarts into what you deployed the moment it hosts no run
and no recurring pass is taking its turns — past the bound, a run it has
stopped is not one it hosts — and until then it goes on polling, pulling into
free seats, and, while it still hosts a run, firing its recurring tasks,
because the drain is about the runs it hosts and not about the scheduler's
other duties. Once it hosts no run it starts no new pass, since a pass begun
then would only hold the restart; the session that comes back takes it at its
first pull. Nor does it start one with the bound less than one poll away, or
past it, the test a pull into a free seat meets, except while the restart
waits past the bound on a promotion, a document landing run or a merge queue
candidate's check. A pass already taking its turns is waited out like a run until the
bound below; when the session restarts past the bound, every pass still taking
its turns is stopped, recorded as stopped for a restart rather than failed,
with how long it had run and how long the session waited for it, and tried
again at the first pull of the session that comes back, ahead of every pass
that was not cut off. A deploy is the whole of
the instruction; what is configured is only how long the wait may last:

```yaml
execution:
  redeploy_drain_limit: 15m            # the default
```

Past that bound the session restarts anyway. While it waits past the bound for
a check that is still running — a run's, below, or a merge queue candidate's —
the other runs it hosts are left working rather than stopped, because the
restart cannot come before that check ends and a run stopped then would only
sit idle in its seat; they are stopped together the first time no check is left
to wait for, and the restart follows within seconds. Each run it still hosts at its
developer attempt, its checks, or its review is stopped where it is and preserved whole:
worktree, branch, claim, developer session, and every counter. The session that
comes back re-adopts each one at its first pull, ahead of anything new, and
continues it from the phase it was stopped at — the session that stopped it
never does, however long it goes on pulling. A run at its promotion is waited
out past the bound rather than interrupted, because it holds the target
branch's lease, for at most thirty minutes past the session's limit for winding
down; past that the supervisor restarts the session onto the new build whatever
it is still waiting out; a promotion cut off before its change landed is made
again by the session that comes back on the approval that stands, and a run
stopped after its change landed is finished by the maintenance sweep from the
repository. While one is, or while a document landing run is, the restart
cannot come sooner, so the session goes on filling free developer slots and
leaves each run at its developer attempt going, and stops those once nothing of
the kind is left. A document landing run is waited out at any step, and past the
bound no new one starts: a document a recurring pass confirms then waits for
the session that comes back to land it. A run with a check running is left to
finish that check — up to
[`check_timeout`](runs.md#what-a-whole-check-stage-may-cost) as configured, or the
shorter limit the check was given, however far the machine's load has scaled
it or `check_stage_timeout`, or ten minutes past the bound, whichever comes
first — and stops before its next check, so a check that ends inside that wait
is not started over on the new build; a check still running ten minutes past
the bound is stopped and runs again on the new build. While the check is
waited for, the session goes on filling free developer slots with ready work,
leaves each run it starts working beside it, and stops those runs with the
others for the restart once the check has ended, keeping their work for the
session that comes back. The exception is a slot still held by a run stopped
for the restart, which only the new build can continue, with nothing else
holding the restart back. Then the run is stopped part-way through its check,
and the session restarts at its next look, so the new build continues the
stopped runs and runs the check again. A merge queue candidate's checks are not
held to the ten minutes and are never stopped for an idle slot: a check running when the move
fell due runs to its own end or its own limit, whichever comes first, the move
never cuts it off, and from the moment the move falls due no queue starts a new
check stage, so that wait always ends; see
[a session draining to restart into a deployed build](../restarting-into-a-deployed-build.md). A run waiting for a heavy check's place or
between checks is stopped at the bound. Every check that
passed before the stop keeps its result, so the session that comes back runs
only the checks that had not finished — and only when the change is exactly the
one they passed on; a changed change runs every check again. The work item's
notes say which checks kept their results and which ran again. A stage that has already
finished gets up to a minute's grace to record its verdict and move the run
on to its review or a repair, where the next look stops it. A run that has
already landed and is running its
[landing checks](where-checks-run.md#where-the-whole-suite-runs) is stopped too: nothing about the
run is at stake by then, and the landing is recorded as unverified and files
nothing. The bound is minutes rather than hours on purpose: once a
session waited two hours on one run's race suite under load, with its second
seat empty and two recurring passes missed — a wait the restart drain limit
caps at fifteen minutes by default, independently of load, apart from the one
check a run is on, which is waited for no longer than `check_timeout` as
configured or ten minutes past the bound, whichever comes first. What a run the bound stops loses is the
minutes its current phase had spent, and a developer attempt and a review
resume where they were. Set it longer if that trade is wrong for your project, and never to
nothing — a drain with no bound is the wait this exists to end, and the
configuration refuses it. [A session draining to restart into a deployed build](../restarting-into-a-deployed-build.md)
says what a drain does and does not stop.

What deploys cost is one restart for each build found installed: every build
installed while the session winds down is taken up by the same restart, onto
the newest of them. The queue is re-read from scratch on the way back in
exactly as it is at every poll.

The bounds cross the restart reduced to what is left of them — `--budget` less
what the session has spent, `--limit` less what it has started — because a bound
carried whole would start again at every restart. A session that has reached
either one stops on the bound instead of restarting: you set that number, and
taking up a build is not you raising it. There is nothing here for a drain, which
is a command you are waiting on the return of.

**`--budget <usd>`** caps what one session spends, and everything it spends
counts against it: the runs it starts, priced from the same recorded run evidence
`yoyo cost` prices items from; the turns it takes delivering stopped work; and
the turns a [recurring task](recurring-tasks.md) takes when its cadence comes due.
The last two are turns the session takes rather than runs it started, and they
are counted for exactly that reason — a bound that quietly excluded what a quiet
session spends would be the cap disappearing on the nights it matters most. It is
checked between pulls, never part way: money already spent is spent, and what
stopping would lose is the work it bought.

A budget the harness cannot measure is no budget, so it fails closed at both
ends. A pass given `--budget` with no way to price itself is refused before
anything starts. A session that has started and then meets a run whose recorded
evidence will not price — the event log gone, or a record it cannot read — stops
there and says which run it was, rather than counting it as free and carrying on
inside a bound it can no longer hold. The stop is announced like every other
transition, so you find out while it matters rather than in the morning.

**The default is still the drain**, and `--until-drained` says so explicitly.
That is deliberate: watching is the shape this loop is meant to have, and turning
it on by default is a decision to make once stopped work reliably reaches
somebody, rather than a side effect of the flag existing.

What changes when you watch is what bounds the spend. A drain is bounded by the
queue emptying; a watching session is bounded by what you admit to the queue. The
backlog's order stops being a schedule and becomes the throttle.

## Pull requests waiting for a person to merge

Where your merge setting leaves each pull request for a person to merge, every
approved change the harness publishes waits on that person. A harness that
went on starting new work would only pile up more of them, each built on a
target that has moved further from the rest, so there is a limit:

```yaml
execution:
  max_waiting_pull_requests: 5   # the default; 0 is no limit
```

With that many pull requests waiting, no new developer work is started. What
is already under way carries on: repair rounds the development manager
decided, reviews, runs paused on other work, documents being landed, and the
bringing up to date of the waiting pull requests themselves. The status line,
the dashboard, the channel's hourly message, and the Lead Product Manager's
sweep all open with the same sentence, so the quiet never reads as a stall:

```
Not starting new work because 5 pull requests are waiting for a person to merge (the limit is 5): #41 for (P1) Retry the merge (ex-7); ... New work starts again by itself once one of them is merged or closed.
```

Nothing needs releasing. The count is read again at every pull, so once a
check of the forge finds one of them merged or closed, the next pull starts new
work. Setting the limit is the development manager's decision, like the other
numeric limits here. A drain (`yoyo work` without `--watch`) stops when it
meets the limit, and says so.

## Waiting for the team's branch

```yaml
execution:
  upstream_branch: main   # unset by default
```

`execution.upstream_branch` names the team's branch on the same remote as the
target branch. Unset, which is the default, keeps today's behavior exactly: an
item whose change lands on the target branch is closed. With it set, a landed
item stays open, "waiting for the team to merge it into main", until a fetch of
that branch finds the item's landing commit there. That closes it with the
commit recorded. The item is never pulled again while it waits, and an item
that depends on it and lands on the same target branch may start. The fetch is
made by the forge check, every `execution.forge_check_interval`, which runs
for a project that sets this key even if it publishes nothing. `yoyo status`
and the dashboard list each waiting item with the branch it landed on and the
branch it waits to be merged into. Setting it is the development manager's
decision.

An outside tool that opens its own pull request into the team's branch for a
batch of waiting items tells the harness with
`yoyo pull-request track <number> --item <id>...`, and takes it back with
`yoyo pull-request untrack <number>`. The harness reads the pull request first
and refuses, in plain words, one that goes into another branch, one closed
without being merged, an item that is not waiting for the team's merge on this
target branch, and an item whose landing commit is not among the pull request's
commits, unless `--unverified` is given for a batch built from new commits, such
as a squash. An item is carried by one pull request at a time, so tracking it on
a second moves it. Each forge check reads every tracked pull request. One merged
closes every item it carries with the merge commit recorded, so a squash merge
closes them too. One closed without merging gives each item back to the Lead
Product Manager, parked, with a note naming who closed it and when; the change
stays on the target branch. While one is open, a waiting item whose landing
commit appears among its commits is added to it, with a note. What people say
on an open tracked pull request is read the way feedback on the harness's own
pull requests is, leaving out what this product's harness wrote, but it never
starts a run by itself: a review that requests changes, or a comment on a line,
goes on the development manager's list naming the items whose landed changes
touched that file (every item, for a review that names no file); an ordinary
comment goes on her list naming no item; and an approval is noted on each item as
information only. Where the feedback calls for a change, the development
manager records a repair of one item from that entry, naming the pull request,
the feedback and the item. It is refused, with its reason, once the item has
closed, when the entry already has a decision, when the item is not waiting for
the team's merge on that pull request, and when the item has no attempts left.
Otherwise it spends one of the item's attempts, and the next forge check starts
a new run of the item from the target branch, with the feedback given to the
developer as evidence on the item's notes. The run goes through the configured
checks and an independent review and lands on the target branch; the earlier
run stays recorded as integrated, the item stays waiting for the team's merge,
and the tracked pull request picks up the new landing commit. The team's merge
of the earlier change does not close the item while the repair's landing is
still waiting. A repair of an item waiting on a pull request the harness opened
is not built yet.
`yoyo status` and the dashboard say which pull request carries each waiting
item, or that none does yet.

The target branch is also brought up to date with the team's branch. On each
forge check the harness reads the team's branch and, where the target does not
carry its tip, builds a merge of the team's branch into the target in a checkout
of its own, runs the configured checks on exactly that commit, has an
independent reviewer read it, and lands it the way the project lands any
change: it moves the local target under its promotion turn, or, where the
project publishes, opens a pull request and has the forge merge it with a merge
commit. Where integration needs a person (`approvals.integration: human`), the
pull request waits for them, and a project that does not publish leaves the
checked and reviewed merge for a person to land, since it has no pull request to
carry their approval. Immediately before it lands, under the promotion turn, it
builds the merge again and lands only a commit whose whole content is what that
merge gives, and it lands nothing while the operator's pause or a landing hold
an outside tool placed on the target stands; the merge is kept, with its checks
and review, until the hold ends. It never rebases or forces the target, because
pull requests and other contributors point at its commits. The harness
does not resolve a conflict itself: the development manager is told once which
files conflict, which items on the target touched them, and what she can
decide, work keeps landing, and the update is tried again when either branch
moves. Checks that fail, or a reviewer who does not approve, are handled the
same way. The update belongs to no work item, so no item's repair budget is
charged.

**Deciding a conflict.** The development manager can record a decision on a
waiting conflict that names one item waiting for the team's merge on the
target, with her reason (the `team_conflict` action in her conversation). The
decision is recorded on the update itself and counted as a round; the harness
starts a run of that item at the next forge check, in a worktree cut from the
target's current head with the merge of the team's tip already begun and Git's
conflict markers in the files that conflict. That run's developer settles the
conflict and the harness commits the merge, with the target as its first parent
and the team's tip as its second. The run ends there and promotes nothing: the
update takes its merge and puts it through the same configured checks, the
same independent review, the same check on protected paths and the same
compare and swap as a merge it built itself. A merge carrying a run's
resolution is not compared with the tree the harness builds again, which
could never match a conflict; the paths that differ from both the target and the
team's tip, which are the ones the run wrote, are put through the ordinary check
on protected paths under the grants of the item the run was for, and a refusal
reaches the development manager's list naming them. A file that holds what the
team's tip holds is the team's own and is not refused. The independent reviewer
and the pull request are told that a developer resolved the conflicts, by which
run and in which files, and are asked to judge those resolutions closely. The
run records the development manager as the one who chose it, with her reason, the
conversation and the round, and it starts nothing while the operator's hold on
the work the harness chooses stands, or while the item is outside
[the epics you named](../epic-mode/which-epics-the-factory-works-on.md#which-epics-the-factory-works-on); the round
is not spent in either case, and the decision stands.

**Three rounds, kept beside the update.** The runs decided on for one update are
limited to three (the update's own record counts the rounds, and `yoyo status`
says which round a decided run is). They are counted against that limit only, and are
never charged to the item's repair attempts or its other budgets, because
another contributor's work caused the conflict. A round is counted when the
decision is recorded and given back if the conflict goes away before its run
starts; a round whose run started stays spent, whether or not it made a merge.
The count starts again from none once an update has landed. A fourth round is
refused, in words that say the three are spent; the conflict then stays on the
development manager's list for a person to settle, and the target branch keeps
taking new work. A conflict is decided once, an item that is not waiting for the
team's merge on the target is refused, and a target that moves before the merge
lands drops the merge and builds it again, which meets the conflict afresh and
needs a new decision. A project with no configured checks never
lands an update, because a merge no check ran on has earned nothing. `yoyo status`
and the dashboard show when the target was last brought up to date and
any update that is waiting.

The reasoning is in
[integrating to a local branch](../../designs/integrating-to-a-local-branch.md).

## The batch pull request

```yaml
execution:
  upstream_branch: main
  batch_pull_request:
    enabled: true          # off by default; with it off, or upstream_branch unset, nothing of this runs
    min_items: 5           # 1 to 100
    max_wait: 24h          # 15m to 336h (14 days)
    review_window:         # unset means any time
      time_zone: America/Los_Angeles
      days: [mon, tue, wed, thu, fri]
      from: "09:00"
      to: "17:00"
    automated_reviewer: reviewbot[bot]
    review_request:
      command: ["/usr/local/bin/tell-reviewers", "--channel", "reviews"]
      format: json
    merge_method: merge    # merge or squash
```

A complete example to copy is [`examples/batch-pull-request.yaml`](../../examples/batch-pull-request.yaml); a test loads it through the ordinary configuration loading, so it stays valid.

This is the harness's own batch pull request: it gathers the work landed on the target branch into one pull request into the team's branch, and the batching rules are these settings. It runs only when `execution.upstream_branch` is set and `enabled` is true; with either off nothing of it runs. Turning it on is the development manager's decision. Each value is checked against its bounds when the configuration loads, and one outside them refuses the configuration, naming the setting and the bound.

| Setting | What it says | Bounds | Default |
| --- | --- | --- | --- |
| `min_items` | how many unpublished items open or grow a batch | 1 to 100 | 5 |
| `max_wait` | how long the oldest unpublished item waits before a batch opens or grows with fewer | 15 minutes to 14 days | 24 hours |
| `review_window` | the days and hours, in a named time zone, when a batch may open or grow and a review request may go out. `days` are `mon` to `sun`; `from` and `to` are 24-hour times on the same day, `from` earlier than `to` | open at least one hour a week; unset means any time | unset |
| `automated_reviewer` | the forge account of a review tool whose review is waited for, and whose findings go to the Lead Product Manager | one account, or unset for none | unset |
| `review_request` | a `command` (run without a shell) or an https `url`, not both, told when a batch is ready for a person, with a `format` of `json` or `text` (`json` if left out) | one of the two | unset: none is sent |
| `merge_method` | how the forge merges the batch | `merge` or `squash` | `merge` |

The harness keeps one record of the batch for each target branch in its state directory, written after each step. It holds the pull request, its head commit, its items, the approval seen, the automated reviewer's state, the review requests sent, and the tries at the description. Opening, growing and merging the batch are later steps of the same design.

With the route on, `yoyo status`, the dashboard and each item's notes say where an item waiting for the team's merge stands: **unpublished** (on the target branch, in no open batch), **in the open batch**, **approved** (a person has approved the batch's head commit), or **merged**. An item's notes get a new line when its state changes, and none otherwise. The status line also says what the open batch is waiting on: the review window, the threshold (`min_items` items, or the oldest having waited `max_wait`), the automated reviewer, a person's approval, or the forge reporting the pull request mergeable.

Adding this section's key to a file means every part of the product still running a build from before it goes on without it until it moves onto a newer build, so restart the product after setting it; `yoyo config validate` and `yoyo doctor` name any part that cannot read it.

The reasoning is in
[integrating to a local branch](../../designs/integrating-to-a-local-branch.md#5-the-harnesss-own-batch-pull-request).
