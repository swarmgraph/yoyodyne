---
id: restarting-into-a-deployed-build
kind: guide
title: A session draining to restart into a deployed build
covers:
    - internal/orchestrator/redeploydrain.go
    - internal/orchestrator/schedule.go
    - internal/cli/schedule.go
    - internal/redeploy
checked_at: 61f186400cd67284ab485b002388fddbc39e8434
built: built
parent: starting-and-stopping
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-12T16:00:00Z
    reason: moved out of docs/operations.md into the guides folder, a piece of splitting the operations guide by reader; the section 'A session draining to restart into a deployed build' is moved as it was, with only its relative links fixed for the new folder and this opening paragraph added. It is a guide of its own beside the starting-and-stopping guide, because adding it there would take that guide over its 60 KB limit.
---
# A session draining to restart into a deployed build

Part of: overview > supervisor > starting-and-stopping

This guide is for someone deploying a new build of `yoyo` while the product is running. It answers what a watching session does between finding a newer build and restarting into it: what it goes on doing and what it stops, how long it waits and for what, what becomes of the runs, checks, merge queue passes, document landings and recurring passes it was hosting, and how `yoyo status` names the wait. [Starting the product, and stopping it](starting-and-stopping.md) says how a deploy reaches every part of the product.

A watching `yoyo work` session runs the binary it was started from, so when you
install or rebuild `yoyo` over it, the session restarts itself into the new
build — [how work flows](work/decisions-and-watching.md#taking-up-a-build-deployed-over-the-session) says why
nothing outside the process can. It begins its move as soon as a newer build is
installed, with no least time between moves, and moves onto the newest build
installed when it restarts. The session looks for a newer build at the top of every pull and
also on a timer of its own, about once a minute, so a pull held up for minutes
by a slow tracker does not hold the move back: the drain is dated from the
moment the timer found the move due, and the pull it found it in starts
nothing more. Between the move falling due and restarting, the
session is **draining**, and it is worth being exact about what that does and
does not stop, because once it stopped everything: the
session logged that it was restarting, then did nothing for over two hours
while the one run it hosted sat in `make race` under load — no pull into the
second seat, no recurring task, two hourly passes missed, and the operator
learned by looking.

**A drain stops nothing but the wait on the runs it hosts.** A draining session
still polls, still pulls ready work into any free seat, still puts stopped work
in front of the development manager, and still fires every recurring task as
its cadence comes due for as long as it hosts a run. Once it hosts none it
starts no new pass, since a pass begun then would only hold the restart; the
session that comes back takes it. Nor does it start a pass with the bound less
than one poll away, or past the bound, which is the test a pull into a free
seat meets: a pass begun then would only be cut off part-way by the restart.
A pass already taking its turns when the move falls due finishes the turn it is
in and takes no other: it ends with the account it has, recorded as partial,
and the next firing does the rest, so the restart waits for one turn rather
than for the whole pass, and the pass counts as completed rather than stopped.
The one exception is the same as for a free seat: past the bound, while the
restart waits on a promotion, a document landing run or a merge queue
candidate's check, which nothing started then can make longer, passes go on
firing. The session says once, in the watch log, that it has stopped starting
passes, and the restart's record says so too. The one thing it declines is a pull made with the bound less
than one poll away, which would start a run only to stop it — a development
manager's decision it would otherwise carry out included, which the session
that comes back carries out instead; that pull is skipped, and the skip is said in the watch log and in `yoyo status` — which
names it as the session restarting, not as an idle session over a queue with
work in it — rather than looking like a poll that found nothing.

**A drain does not wait on a start nobody is working.** A start of the
session's that has had no run in progress on record for two minutes or more —
a dispatch the tracker has kept waiting before it could reserve its run, or one
whose run has already ended while its process has not come back — holds no
run's lease and has no worker in a developer slot. Whenever the session is
draining, before the bound or after it, it stops such a start and no longer
counts it as a run it hosts, so the restart comes as soon as the rest of what
it hosts allows. The watch log says which items it stopped waiting on, and the
schedule names them as `unworked`. A start that never reserved a run has
nothing to keep, and its item is chosen again by the session that comes back;
a run already on record keeps its record, branch, worktree and change. A run
waiting on GitHub's checks or on other work is still a run in progress on
record and is handled as below.

**The drain is bounded.** It restarts the moment it hosts no run and no recurring
pass is taking its turns, and otherwise
waits at most `execution.redeploy_drain_limit` — fifteen minutes by default,
minutes rather than hours on purpose. Past that it restarts anyway, and at
once: in the same step that stops the runs it hosts, before any further pull
or recurring pass. A run it has stopped is not a run it hosts, because its
process is gone; the session waits only the seconds each stopped run takes to
record its stop, up to two minutes for one that never reports back, which is
then named in the restart's line and left to its own record. A recurring pass
still taking its turns is stopped in the same step and waited for only while it
records how it was stopped — unless one of its document landing runs is
still going, which is waited for first. Only a run at its promotion, a run with
a check running, a document landing run, or a check stage a moment from
recording its verdict is still hosted past the bound — and, while a promotion
or a document landing is still being waited out, or a merge queue candidate's
check is still running, a run at its developer attempt, the ones the session
starts meanwhile included, as the points on promotions and on running checks
below say:

- Each run it still hosts at its developer attempt, its checks, or its review is
  stopped where it is and **preserved whole** — worktree, branch, claim,
  developer session where the provider had reported one, repair attempts,
  relaunches, review rounds, every counter. The item's note says in plain words
  that the run is waiting to resume on the new build and from which step, and
  that no repair attempt or re-run is spent on it.
  The run's record carries a `redeploy_stop` naming the phase, the bound, and
  the session that stopped it; the work item gets a note saying the run was
  paused for a redeploy, not failed.
- The session that comes back **re-adopts** each of them at its first pull,
  ahead of anything new and into the seat the run already holds, and continues
  it from the recorded phase: a developer attempt resumes in the same session,
  or, where the provider had not yet reported one when the run was stopped, in a
  new developer session in the same worktree with what the attempt had written
  kept, and a run stopped at its checks or its review passes its checks and
  review again, starting from the checks — where it was stopped at its checks, keeping the checks that had
  already passed on the same change, as the next point but one says. Its selection reason says it was handed over rather than chosen. A
  re-adoption the pipeline could not take at that moment — a lease another
  process held, a tracker that did not answer — is made again at the next
  pull for as long as the run's record carries its stop, reported on one line
  of the pass with the count of tries, and counts toward nothing. A run whose
  item was made to wait on unfinished work while it was down is not tried at
  every pull: the first dispatch that finds the item waiting takes the run under
  its lease and records a dependency wait on it at the phase it was stopped at,
  so it gives back its seat and is continued, like any other dependency wait,
  at the first pull after that work closes. A run another process holds is left
  to that process. A run stopped at its promotion before its change landed is
  taken up the same way, and the promotion is made again on the approval that
  stands, with no developer attempt, review or repair charge; where the
  repository already shows its change on the target, it is left to the
  maintenance sweep, which records that landing and finishes the run. A run
  stopped after its change landed is not taken up: it is marked as stopped
  after its landing (`landed_before_restart`) and the maintenance sweep
  finishes it from the repository.
  `yoyo run <beads-id>` continues one the same way if no session does, and
  `yoyo reconcile` leaves it alone as a run its own pipeline can continue.
  The session that stopped a run never re-adopts it, and a draining session
  re-adopts nothing: while it waits out a promotion past the bound, a run it
  stopped at its checks or its review stays stopped, holding its seat, rather
  than being resumed only for the next look to stop it again.
- A run at its promotion is waited out, including one whose approved change
  is being admitted to the merge queue, which is recorded at the same step: it
  holds the target branch's lease, and a promotion cancelled part-way is the one boundary durable state
  cannot describe, so the session waits it out past the bound and restarts
  after it. The wait is the session's ordinary loop and not a silence — the
  pull is still opened every poll and every recurring task still fires on its
  cadence, because nothing started then makes the restart later. Because the restart is not coming sooner whatever else is stopped,
  the session goes on filling its free developer slots meanwhile, decided
  repairs and continuations first as ever, and leaves each run at its developer
  attempt going, the ones it starts then included; a run at its checks or its
  review is still stopped, so nothing left going reaches a promotion of its
  own. The same holds while a document landing run is waited out. Once nothing
  of the kind is left, every run at its developer attempt is stopped and
  preserved for the session that comes back, which continues it in the same
  developer session; one started moments before, with no developer session
  recorded yet, is given up to two minutes to record one rather than being
  cancelled. A forge outage can hold a promotion for hours, and those hours
  cost the scheduler the seat the promotion holds and no other — until thirty
  minutes past the session's limit for winding down, when the supervisor
  restarts it onto the new build whatever it is still waiting out (below).
- A run with a check running is left to finish that check, and only that
  check, so a check that ends within the wait is not started over on the new
  build, unless another developer slot is sitting empty meanwhile (below). The session asks the run
  to stop before its next check, and the run stops there by itself — between
  two checks, or once its last check has passed — at its checks, preserved like
  any stopped run. The wait is bounded by the running check's own configured
  limit, `execution.check_timeout`, or the shorter limit the check was given,
  plus five minutes for a check stopped at that limit to be recorded; a run
  still at that check past then is stopped. And no wait on a check running in
  a run lasts more than ten minutes past the drain bound: a check still going
  then is stopped and runs again on the new build, because a check limit of an
  hour would keep the scheduler on the old build for that hour. A merge queue's
  check is not held to those ten minutes: the move never cuts it off (below).
  While the session waits on a running check, its other runs are not stopped
  yet: the restart cannot come before the check ends, so a run stopped then
  would only sit idle in its seat. They go on working, the session's line
  says how many, and they are stopped and preserved together the first time no
  check is left to wait for, with the restart a few seconds after. So
  the scheduler is on a deployed build within `execution.redeploy_drain_limit`
  and ten minutes of its move falling due, except while a merge queue check
  running when the move fell due is waited out to its own end or limit, or a
  promotion or a document landing run is waited out, which the session's line names with since when, for at most thirty minutes past its limit before the supervisor restarts it. Load can scale a check's limit, and
  the check stage's `execution.check_stage_timeout`, to hours, and neither is
  waited for in full: a check the load has let run past its configured limit
  is stopped there and runs again in the session that comes back. A run
  waiting for a heavy check's place, or between two checks, has nothing
  running and is stopped at the bound. However many builds are deployed while
  the check runs, it runs once, unless it is still running ten minutes past
  the bound. Each check that passed before the
  stop keeps its result: the session that comes back runs only the checks that
  had not finished, and only when the change is exactly the one they passed on
  — same content, same commit, same repair attempt. A changed change runs every
  check again. The work item gets a note when the run stops and another when
  it is picked back up, naming the check the restart waited for, the checks
  that kept their results, any check cut short and started over, and the
  checks that had not started before the stop; the run's outcome notes mark
  each kept check. A check that said it could not run is not kept, and runs again.
  A check that failed is not a stop: the run goes on to the repair it is owed,
  and the next look stops it there. A stage that has already finished
  gets up to a minute's grace to record its verdict and move the run on to its
  review or a repair; the next look stops it there. This brief wait uses the
  ordinary loop too, so pulls continue; no new recurring pass starts past the
  bound while only a run's own check is waited for, because one begun then
  would be cut off when the check ends.

  While the restart waits for a merge queue candidate's check (next point),
  new work goes on starting as usual: the old build pulls ready work into its
  free seats, decided repairs and continuations first as ever, and leaves each
  run it starts working beside the others until that check ends, when they are
  stopped and preserved together and the restart follows. New starts are held
  only from then, so the time the move holds work back, which the factory
  health check shows, covers the restart and not the wait for the check.

  The wait for a check running in a run is given up as soon as another
  developer slot is sitting empty with
  work for it: a free slot while work waits for it and neither the intake hold
  nor the operator's pause stops it starting, or a slot still held by a run
  already stopped for this restart. The work a free slot counts for is ready
  work in the queue, or work on a change a run already wrote: a re-run or
  repair the development manager decided, or a run waiting on GitHub's checks
  or on other work that is now due to be continued. Past the bound, with nothing but checks
  to wait for, the old build starts nothing new, so while it waits on a check
  no other slot can be filled, and a check's limit can be most of an hour. So
  the session stops the run part-way through its check instead, preserved at
  its checks like any stopped run, and restarts at the next look; the session
  that comes back fills the empty slot and runs the stopped check again from
  its start, keeping the results of the checks the run had already passed. The
  session's line says which runs' checks were stopped and why. A free slot with
  nothing waiting for it does not count, and nothing is given up while a merge
  queue candidate's check is waited for: that check is never stopped for an
  empty slot, the restart could not follow before it ends, and the free slot
  is filled meanwhile. While the restart waits past the bound, the
  session's line names what it is waiting for: each run finishing a check, by
  run and check, and how many runs are landing on the target branch, landing a
  document, not yet at a step they can be continued from, or stopped and still
  recording how far they got. Nor is a check stopped while a promotion or a document
  landing is still going, or a hosted run is not yet at a phase it can be
  stopped at: the restart could not follow, so stopping the check would gain
  nothing, and the free slot is filled by the old build instead, as the point
  on promotions says.
- A merge queue pass whose candidate's checks are running when the move falls
  due is let finish them, each check to its own end or its configured
  `execution.check_timeout`, whichever comes first, however far past the drain
  bound that is; the move never cuts a queue check off, and the session
  restarts once they have ended. From the moment the move falls due no queue
  starts a new check stage, and nothing is checked ahead of a candidate, so the
  wait always ends; the session that comes back runs any stage that was not
  started. Each of a candidate's checks is recorded as it passes, so a stage
  stopped part-way, by a session stopped by hand or restarted by the
  supervisor, keeps the checks that had already passed: the session that
  comes back runs only the others, the one cut off included, as long as the
  candidate's commit and its list of checks are unchanged. The check cut off is
  recorded on the candidate as cut off, not as a failure, and
  nothing is charged to the change for it. Where the record of the stopped
  attempt cannot say which checks passed on that same candidate, every check
  runs again and the candidate's record says why. Before the session that
  comes back runs the checks again, it fetches the target branch: where the
  target has moved since the candidate was built, as when a merge landed on
  GitHub while the checks were stopped, it builds a new candidate on the
  target as it stands and checks that instead, rather than finishing the old
  candidate's checks only to rebuild it afterwards. The queue's pass record
  says which of the two it did, where it read the target, and why. Past the
  bound no queue pass starts, and none starts a review. A developer slot
  sitting empty with work for it does not cut the candidate's checks short:
  the old build fills it, as the point above says. Every pass not in its
  checks is left to end the step it is in — reading where
  the target stands, building a candidate, asking the forge about a merge — and
  is stopped only if it is still going thirty seconds into the restart. A pass
  its session stops part-way is recorded as waiting on the next pass, never as
  a stop of the queue: what the cut-off step failed on, such as reading where
  `main` stands, says nothing about the queue, and the next pass carries on
  from the records. The session's line names the queue, the candidate's
  generation, the check, and until when.
- A document landing run — a confirmed document a role wrote, landed through
  its reviewed run — is never stopped by the session for a restart, at any
  step: its checks, its review, or its promotion, until thirty minutes past the
  session's limit for winding down, when the supervisor restarts the session
  whatever it is still waiting out. It is short and bounded by its own checks' and
  review's limits, so the session waits for it, whether it hosts the run itself
  or one of its recurring passes, or its offer of a conversation's held-back
  documents, started it, and restarts once it has ended. A draining session
  makes no new offer; the session that comes back does.
  Past the bound no new one starts: the session's own pull starts none, and a
  recurring pass whose role confirms a document then leaves it waiting, with no
  run started, for the session that comes back, whose first pull lands it. The
  role is told once, and the document does not need writing again.
- A run that has already landed and is running its
  [landing checks](configuration/where-checks-run.md#where-the-whole-suite-runs) is stopped at
  the bound too. The run is over and its item settled, so nothing is preserved
  for re-adoption: the stopped check judged nothing, the landing is recorded as
  unverified with its reason naming the redeploy, and nothing is filed. The
  landing budget allows hours a check, which is exactly the wait the bound
  refuses.
- A recurring pass falling due during the drain is not skipped. One due while
  the session still hosts a run, with the bound more than one poll away, is
  made then, and so is one due past the bound while a promotion, a document
  landing run or a merge queue candidate's check is waited out. One due once it
  hosts none, or with the bound less than a poll away, or past the bound while
  only a run's own check is waited out, is made by the session that comes back
  at its first pull, because the cadence is claimed durably and the restart
  takes a minute. A pass already taking its turns is
  waited out like a run until the bound, and past it for as long as a
  document landing run it started is going. A pass still
  taking its turns when the session restarts past the bound is stopped rather
  than holding the restart, and is not recorded as failed: a restart is not a
  limit on the pass's work. Where an earlier turn of it gave its closing
  account, the pass keeps that account, recorded as partial; where none had,
  it is recorded as a missed pass. Either way `yoyo sweeps` says it was stopped
  part-way for a restart into a new build, the pass does not count toward the
  repeated-failure finding, a program manager's event cursor stays where it
  was, and the task is due again at once, so the session that comes back tries
  the pass again at its first pull rather than a whole interval later, ahead
  of every pass that was not cut off, its role's conversation included, telling
  it of any writes the stopped pass already saved. The pass's record says when
  the restart stopped it, how long the pass had run, and how long the session
  had waited for it, counted from the later of the pass's own start and the
  moment the session began winding down; a pass that started after the bound
  had run out says so. The restart's own line names every pass it stopped.
- A restart that comes after its bound says, on its last line and in the
  schedule's account, at what time it came, how long after the bound, and what
  it waited for: runs at their promotion, document landing runs, a merge queue
  candidate's checks, a check running in a run, passes recording that they
  were stopped, and stopped runs recording where they got to. Where none of
  those was recorded, it says the delay is not the restart's ordinary timing
  and is worth looking into, so a reader can tell a restart that waited on
  purpose from one held by a fault.
- A run the bound stops **before it recorded anything a continuation could pick
  up** — at its checks or its review with no developer session, or at a step
  nothing can re-enter (a developer attempt with no session is not one of
  these: it is kept and resumes in a new session, and neither is a run at its
  promotion, which is taken up again there or finished by the sweep as above) — is not held with a marker nothing can act
  on. It is recorded as cancelled, with its branch and worktree preserved and
  its reason naming the redeploy, exactly as a run a killed process leaves:
  `yoyo status --failed` lists it, the item's note says why, and the item stays
  claimed until `yoyo triage rerun` starts it over or somebody releases it.
  Nothing is ever silently held.

What a stopped run loses is the minutes its current phase had spent: a
developer attempt resumes in the session it was making, and a review is asked
for again. No check is started over unless it is still running ten minutes past
the bound: the running one finishes first, and only the checks that had not
run are run when the run is re-adopted. The exception is a developer slot
sitting empty with work for it, when the running check is stopped part-way and
runs again from its start on the new build, so that slot is filled within a
poll of the bound rather than after the check's own limit. The bound stops a
developer attempt and a review, except a developer attempt while a promotion or
a document landing is still going; a promotion and a document landing run are
waited out past it, and a running check is waited out unless a slot sits empty
with work for it. An already-finished check
stage gets up to a minute's grace to record its verdict and move to the next
phase, where the next look stops the run. Set the bound longer if that trade
is wrong for your project, and never to nothing — the configuration refuses
a drain with no bound.

**`yoyo status` names the drain throughout.** The session's line says it is
draining, since when, under what bound, and until when, on every transition it
writes while the drain lasts; once the bound has run out, or a pull has been
declined for being within a poll of it, the not-startable line names the
restart as its own state — whose move is nobody's, because the session comes
back on its own — rather than reporting an idle session or no session, either
of which would send you to start one that is already on its way back. While
the session is waiting past the bound for a check running in a run it hosts,
its line names each such run, the check, and the latest moment that check can
run to under its own limit or the ten minutes past the bound, whichever comes
first, every moment in the machine's local time with the zone named, and the not-startable line reads the session as
restarting until two minutes past that moment; it is said again whenever the
runs it waits on change, and every ten minutes while they do not. While it is
waiting for a document landing run, its line says how many, and is said again
the same way. The session itself never stops a run at its promotion: it holds
the target branch's lease, and the session waits it out and restarts the moment
it ends. That wait lasts at most thirty minutes past the session's limit for
winding down: past that the supervisor restarts the session onto the new build
whatever it is still waiting out, the run keeps its record, branch, worktree
and change, a promotion cut off before its change landed is made again by the
session that comes back on the approval that stands, and a run stopped after
its change landed is finished by the maintenance sweep from the repository. A
scheduler that will not stop when asked is forced to stop, and the supervisor
records the same stops on the runs it was carrying. While the session waits, its line says how many runs it
is waiting out at their promotion and since when, and the not-startable line
names the restart that way, dated from when that wait began. The session says
it again every ten minutes while the wait lasts, so a promotion still being
waited out is not reported as a problem before the supervisor restarts the
session thirty minutes past its limit; a line saying so that has gone thirty
minutes without being said again is a session that died waiting. A session
giving an already-finished check stage its brief grace to record its verdict
writes nothing while that wait is unchanged. The session's limit for winding
down is the end of its bound, or, where it said it was waiting past the bound
for checks already running, the latest moment those checks can run to. A merge
queue candidate goes on from one check to the next while the session waits on
it, so where the session said it was waiting on one, its limit is the end of
the check that candidate is running, under that check's own limit, and the
session says it again with the new moment as the candidate starts each next
check. Being
past that limit reads as the session on its way back for three minutes. A
session still winding down after that, and not saying it is waiting out a
promotion or a document landing run, has stopped restarting — stuck, or killed
while it waited — and is reported as a factory problem rather than as a session
on its way back: `yoyo status`, the dashboard's **Problems** section,
and the channel's heartbeat name the session, say since when and for how long
it has been past its limit, and say that the supervisor restarts it once it is
five minutes past that limit, whose move is the harness's. A session still
saying it is waiting out a promotion or a document landing run is not reported
this way, and the supervisor restarts it all the same once it is thirty minutes
past its limit, saying in its log what the session was still waiting out. The supervisor's
restart takes up the deployed build with the runs it stopped picked up by the
session that comes back
([moving onto a deployed build](starting-and-stopping.md)). It is
said even when every developer slot reads as taken, because the runs it
stopped keep their seats. The stop
recorded as a restart reads that way for two minutes, which is the minute the
re-execution is given plus slack: a new build that dies in its own startup
after the exec writes nothing, and past that it reads as the ending it was —
no session running, and yours to start. The pass's own report, when the
session returns, says the same: when the deploy was found, the bound, which
runs it stopped and preserved, and any landing checks it interrupted.

A watch record waiting past the bound for running checks carries `checking`,
the number of runs, `checks_until`, the latest deadline, and `check_waits`,
each run with its check and deadline; one waiting for document landing runs
carries `publishing`. The restart's report lists the runs whose check was let
finish under `checks_waited`. Older records name whole check stages waited out
the same way, with no `check_waits`, and are read the same way.
