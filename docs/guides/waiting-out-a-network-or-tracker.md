---
id: waiting-out-a-network-or-tracker
kind: guide
title: Waiting out a network or a tracker
covers:
    - internal/orchestrator/recovery.go
    - internal/runstate/recovery.go
    - internal/orchestrator/mergequeuegithubwait.go
    - internal/runstate/mergequeuegithubwait.go
    - internal/chat/trackerrecovery.go
    - internal/beads/exportcleanup.go
    - internal/runstate/trackerexportcleanup.go
    - internal/runstate/trackerlisting.go
    - internal/runstate/trackerslowcall.go
    - internal/runstate/trackercalllog.go
checked_at: f59f2314954c2814eeeebdeb9b45acfd5da151d5
built: built
parent: waiting-out-a-provider-or-network
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-26T07:03:45.542144Z
    reason: The check after the landing of bc1bb9e94b3a found the guide said every queue wait is kept beside the queue; the worker's wait for pushing a candidate is kept on the candidate's own record instead.
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-26T07:03:45.542144Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 98, for document-98.1 under the automatic approval policy
---
# Waiting out a network or a tracker

Part of: overview > provider-adapters > waiting-out-a-provider-or-network

This guide is for the operator. It answers how a run, the merge queue, a dispatch and a watching session wait out a network or a tracker that dropped or did not answer, and what the harness keeps and shows while it does. It sits under [waiting out a provider or a network](waiting-out-a-provider-or-network.md), the guide for a provider that refuses work, dies mid-run or cannot be reached.

## Waiting out a network that dropped

A run touches somebody else's network at its most expensive moments: it pushes
the run branch, opens and updates the pull request, reads where the remote target
branch stands, asks the forge to merge, confirms the merge, deletes the merged
branch, catches the local branch up, and makes every provider invocation over
it. It ends by writing to the tracker, which is not a network but is a store
other processes are writing to, and a `bd` too busy to run judges the work no
more than a reset connection does. **A run in flight reads that same store at
each point where it decides whether to go on**, to find out what its work item waits on: at the
start of every repair round, and once more before the promotion. A `bd show`
killed under load there is the same non-answer as the write, and it reaches the
run at the moments it has most to lose — one run's change was already
approved and another's files already lifted when the read that ended
each of them timed out. One read sits before all of those and is
[a different thing](#the-read-a-dispatch-makes-before-there-is-a-run): the one a
dispatch makes to load the item at all, before it claims anything or adopts a
run in flight.
Once, four runs died at those points in one day, each on a single
connection reset the next attempt would have survived — completed and sometimes
already reviewed work recorded as failed — and the intake brake then held the
whole line three times because the blocked runs came one after another.

**The harness no longer fails outright on anything that can recover.** A failure
whose class says the next attempt may well succeed — a connection reset, a
network drop, a transport-level refusal — is waited out and asked again, at every
one of the boundaries above.

- **The waits are Fibonacci seconds, capped at half an hour**: 1s, 1s, 2s, 3s,
  5s, 8s, 13s and so on, reaching the cap after about seventy minutes. Cheap
  while a reset connection is still the likeliest explanation, and a probe every
  half hour after that.
- **Each boundary gets its own two-hour window**, because a network that dropped
  a push says nothing about a merge. Roughly twenty attempts fit in one.
- **The AI provider gets thirty minutes instead**, on the clock from the first
  wait, because every ask there is a full paid invocation. The last wait is cut
  to end when the thirty minutes are up, so the provider is asked once more
  then; a run still dropping after that stops outside the work, with its change
  kept and nothing charged, and its blocker names the AI provider, how many
  times it was asked, and the thirty-minute window. A drop met more than thirty
  minutes after the last wait ended begins a window of its own. A usage limit,
  an overloaded provider, and a provider nobody can reach or that is not
  logged in keep their own waits.
- **None of it is configured.** The intervals are the harness's and the same for
  every product, exactly as the watching session's retry of an unreadable tracker
  is: what they measure is how long a connection that comes back takes, rather
  than anything about a project.
- **Nothing that is an answer is waited on.** An authentication failure, a merge
  the forge refused, a protected branch, a conflict, and any 4xx earn the
  identical answer on the next attempt, so they are reported as promptly as they
  always were. So is a failure whose class the harness does not recognize: the
  set is deliberately small, and anything outside it keeps the behavior it had.
  The full recoverable-versus-terminal taxonomy is the architect's, and this does
  not wait on it.
- **A tracker write is never made twice.** A `bd` killed at its two-minute bound
  may have written before it was killed, so a write that was killed is asked for
  again only after the item has been read back and found not to carry it — the
  note at the end of its notes, the claim, the close, the price. One that did
  land is taken as the answer. The tracker client does this itself, twice, after
  waits of two and eight seconds, for every write it makes; a `bd show` killed at
  its bound is asked again after the same waits. A run's claim and the writes it
  finishes with — the outcome note, the close, or the reopening of an item its
  change did not discharge — then go on waiting in the two-hour window, reading
  the item back before every attempt, so a stalled tracker holds the run rather
  than ending it. A write still unanswered once the window is spent parks the
  run on the tracker — the park, the write it waits on, and the tracker's last
  words are on the run's record, and a survey of the runs in flight shows it
  parked waiting on the tracker — and the run goes on asking every thirty minutes, from the same
  process, until the tracker answers and the run carries on from that step, or
  a person stops it. A process that dies while parked leaves an interrupted run
  that reconciliation settles, as a run that died at its claim or its finishing
  writes always has. The sweep that settles an item once the forge has merged
  its change waits out a stalled closure or reopening the same way, reading the
  item first on every attempt.
- **A tracker export that stalls while a worktree is prepared is asked again.**
  A new run's worktree is given a fresh copy of the tracker's export before its
  developer starts. An export killed at its bound, or one queued behind another
  export past that bound, is waited out in its own two-hour window, recorded on
  the run as "exporting the tracker for the run's worktree" before each wait, and
  asked again over the worktree already made. Asking again is safe because
  `bd export` changes nothing in the tracker and its copy is published only once
  it answered whole. No developer starts until an export has answered, and
  repeating it spends no repair or re-run. An export still unanswered once the
  window is spent stops the run, saying it stopped while preparing its worktree,
  that the worktree holds nothing of the work and any preserved change was not
  lifted, and what gives the item back; nothing is charged for that round. This
  covers the worktree a run is given and nothing else: the checkout a document
  is published from and the checkout the landing checks run in still fail at
  once on an export that does not answer, and are asked again the way they
  always were.

**Every wait a run takes is recorded before it is taken**, on the run itself,
with the boundary, which attempt it was, the interval, and the failure it waited
out. Two things follow. A process that dies mid-wait comes back to the window it had
already spent rather than to a fresh one. And a run that waited a network out and
finished says so on the work item — `Waited out a recoverable failure while
merging the pull request: 3 retr(ies) over 4s, waiting 1s, 1s, 2s` — which is the
only sign that anything happened at all, and the thing to read when a machine's
network is degrading before it starts costing runs.

**A window that runs out escalates rather than going quiet.** What the boundary
would have produced is produced — an outstanding publication, a blocker on the
item — with the attempts and the time in front of it, so a run handed to a person
says the network was retried and for how long instead of reporting the last reset
as though it were the first.

**The dependency read at those points is the one that parks instead.** What the
other boundaries would have produced is a blocker, because a push that never
landed or a merge the forge never made is a step somebody has to decide about; a
store that was busy for two hours is not, and the run has nothing wrong with it.
So a read that spends its whole window leaves the run in flight, parked, keeping
its claim, its branch, its worktree, and its developer session — exactly as a
run waiting on an unresolved directive or on work its item depends on does. It
says so on the item, naming the read, the attempts, the time, and the last thing
the store said; `yoyo status` reads it as a parked run, `yoyo reconcile` leaves
it resumable for half an hour and then, with nothing having continued it,
[settles it](clearing-up-after-interrupted-runs.md) as a run with no process behind it,
the claim audit leaves its claim alone, and
the channel says it as a `warning`, since nobody chose it. The store answering is
what lifts it: `yoyo run <beads-id>` continues the same run from the boundary it
stopped at, and the window goes with the park, so the read asks again on re-entry
rather than finding its window already spent. Before this, the
boundary ran under a flat deadline and ended the run on the first timeout, which
in two days killed three runs — two of them holding an approved change and a
lifted worktree.

### The merge queue's own passes

With `execution.merge_queue` on, a run does not land its own change; the
queue's passes do, and they meet GitHub at the same steps: pushing the
candidate and reading its branch, opening its pull request, checking where the
remote target stands before the merge, asking for the merge and asking
afterwards whether it was made, confirming the target carries it, bringing the
local target onto it, and withdrawing a merge. **A step that cannot reach GitHub
is waited out, not charged.** The entry is neither handed back nor recorded as
refused, and the queue is not stopped: the pass ends waiting, and the next tries
the same step again on the same Fibonacci intervals a run's merge step uses,
then carries on from it once GitHub answers. A push or merge that went
unanswered is looked at first and asked for again only where GitHub shows it
was not made, so nothing is pushed or merged twice.

`yoyo status` and the dashboard label such a pass `waiting for GitHub to be
reachable again` and say what the queue was doing, how many tries have failed
since when, and when it next tries, in local time with the zone named. Where the
wait is kept depends on who was waiting. The landing steps (the remote target
check, the merge, confirming it and bringing the local target onto it) keep
their wait beside the queue. The worker's push of a candidate for GitHub's
checks while it verifies the entry — reading the candidate branch, returning its
pull request to draft, the push, and opening the pull request — keeps its wait
on the candidate's own record instead, saved with the candidate as the worker
saves everything else about it. A try that is not yet due asks GitHub nothing,
and the pass sleeps until it is due. A try GitHub answers, whatever the answer,
takes the wait off the candidate. Either way a watch session that restarts
mid-wait takes the wait up at the try it had reached rather than starting
again. A refusal about the change — a failing check, a conflict, a push refused
for its content, a merge GitHub will not make — is an answer and is handled as
it always was.

A Git remote refusing the harness's key or login in words the harness
recognizes, such as `Permission denied (publickey)`, is an answer too: it stops
the pass rather than being waited out, and
[three such stops in a row are yours](work/landing-a-change.md#merge-queues-on-yoyo-status-and-the-dashboard).
GitHub refusing the login can also look like no answer at all, so a wait that has failed fifteen tries in a row, about half an hour, files one warning
for the development manager and says on status that something other than the
network may be wrong. The landing's wait and the worker's wait for its push file
the same warning. It goes on waiting all the same.

### The read a dispatch makes before there is a run

Both of the reads above are a run's own, and everything this section says about
recording and parking follows from there being a run to record on. **The read a
dispatch makes before either — `yoyo run` and `yoyo triage`'s continuation
loading the work item, before anything is claimed and before a run in flight is
adopted — has neither.** It is waited out on the same series and the same
two-hour window, because it is the same store contended by the same processes
and a `bd` killed there turned away a dispatch that had nothing wrong with it.
What it does not do is the other two halves:

- **Nothing is recorded on a run**, because there is no run to record it on. No
  run has been reserved, and the run a resume is about belongs to whichever
  process holds its lease rather than to the one asking. So a dispatch that dies
  mid-window comes back to a whole window rather than to the one it had spent —
  the opposite of the rule a run's own boundaries follow, and it costs nothing,
  because a dispatch that died claimed nothing and left nothing behind.
- **The wait is recorded on the watch log instead**, where a watch session
  started the dispatch — an item it pulled, or a triage decision it carried out.
  Each wait is written as it is taken, naming the item, the boundary (`reading
  what this item waits on`), which retry it is, when it asks again, and the
  failure it is waiting out. Such a dispatch holds a developer slot with no run
  record for up to the whole window, and every surface once
  read that as a hung process. Now `yoyo status`'s running line says it —
  `Running: no run yet, and 1 dispatch waiting out a tracker failure before
  claiming anything:`, with the wait under it — and so does the brief form the
  channel carries. The line the channel repeats while nothing is chosen names the
  wait rather than an idle session, as nobody's move, and the stall alarm reads it
  as an account of the quiet rather than paging. A wait accounts for the quiet
  until a minute past its own end, time enough for the retry it precedes, so a
  dispatch that died mid-wait stops accounting for it within minutes and the
  alarm is free to fire. These entries are notes about a dispatch rather than
  changes of the session's state, so `yoyo status`'s session line still names
  what the session itself last did. A dispatch started by `yoyo run` or `yoyo
  triage` at a terminal records nothing; whoever typed the command is watching it.
- **Nothing is parked**, for the same reason. A window that runs out there
  refuses the dispatch with `load work item: the tracker kept failing on
  something a later attempt could have survived`, naming the attempts and the
  time, and writes nothing on the work item. Where the dispatch was a resume, the
  run in flight is left exactly as it was — still claimed, still preserved, still
  resumable — rather than given a park of its own.

The practical difference is what you go and look at. A run parked on this says so
on its item and on every surface; a dispatch refused by it says so to whoever
typed the command, and to the
[docket entry](recovering-interrupted-runs.md) for an attempt that never became a
run where the scheduler made it.

**A conversation's tracker calls are under the same rule.** Every decision a
role makes in conversation — a triage decision, an admission, a note, a closure
— is a write to the same store, and the reads those writes wait on go to it
too; once not one of them was retried, which is how a triage
re-run came to be reported as unrecorded on a single `bd
update` that timed out. Now a call that fails the way a killed or contended
`bd` does is waited out on the same series and asked again, and only a call
that has spent the window is reported the way it always was, with the attempts
and the time in front of it and then the account of what a timed-out write left
behind. The window is per operator message rather than per boundary, and every
call in the message shares it — forty calls each waiting a whole window is a
message nobody gets an answer from. Each wait is recorded on the conversation
before it is taken, as a `tracker.retried` event, and an interactive turn shows
it on screen — `waiting out a tracker failure a later attempt may survive; asking
again at 3:04PM (attempt 3, after 2s)` — so a turn waiting out a contended store
is distinguishable from one that has hung. Stopping the turn ends the waiting,
all of it: the call is left as it failed, the window is closed for every later
call in the message — including the read that settles what a timed-out write
left behind, which runs under a context nothing can cancel — and what is
reported says the turn was stopped rather than that the window ran out. An
action that landed after waiting says so on its own line. One guard changed
with it: the duplicate check an admission makes used to let the admission
through when its listing failed, on the argument that the tracker was briefly
unavailable. Now that the listing is retried, a listing that still fails refuses
the creation with the reason, and puts a proposal the goals would have admitted
unasked to the operator instead, rather than admitting work on the strength of a
guard that never ran. A write that is not safe to repeat is not asked again
blindly, because repeating it is a second thing rather than the same write
twice: once a `bd create` killed at its timeout had already made
its item, and the retry made a second one, and an append killed the same
way was appended twice. Reads, and linking or unlinking a dependency, are asked
again as they stand, as is an update that appends no note, since it only sets
values. Everything else is checked for having landed first. Before a creation is
asked for again, the tracker is listed for an item carrying the creation's
title, parent, and notes — which name the conversation and the turn. Before an
update, a block, or the clearing of a blocked status is asked for again, the
item is read for the note it was appending at the end of its notes. Before a
close, the item is read for being closed. What the check finds is the write's
answer, reported as applied. A check that cannot be read leaves the write
failed rather than asked again.

**Waits taken holding the promotion lease stop at fifteen minutes.** Five of
these boundaries run under the target branch's promotion lease, which is what
keeps promotions serial: re-reading the remote target, the merge, confirming it,
deleting the merged remote branch, and catching the local branch up. The same
holds where `yoyo reconcile` finishes a merge the forge made after its run
ended: confirming it on the target branch, catching the local branch up,
settling the item and deleting the merged remote branch are all done under the
lease. Each boundary still has its two-hour window, but the waits one promotion,
or one finished merge, takes while holding the lease are counted together across
every boundary, and none takes that count past fifteen minutes. A wait that would
is taken with the lease given back, so another run can promote into the branch
meanwhile; it is recorded on the run's retry as `lease_given_back` before it is
slept, and the lease is taken again, in the same turn every promotion waits for,
before the boundary is asked again. Every later wait of the same promotion gives
the lease back too. A GitHub that cannot be reached at all gives the lease back
for every wait, as it always did, so it does not count toward the fifteen
minutes.

**Other runs promoting into that branch are not held up past their own
patience.** The promotion queue is bounded at fifteen minutes, the same as the
waits a holder may take, so a run that reaches integration while another run
waits out a slow forge gets its turn once the holder's waits under the lease
are spent, rather than stopping because another promotion held the lease for
the whole wait.

### Tracker export snapshots and abandoned temporary files

No tracker write rewrites the full `.beads/issues.jsonl` under its store lock.
The harness sets `BD_EXPORT_AUTO=false` on its bd calls, even where the project
file enables automatic exports, and this repository's `.beads/config.yaml` sets
`export.auto: false`, so bd run by hand does not export on each write either.
The export is taken by the harness's tracker client instead, at three points:

- **Before a worktree is prepared**, always.
- **When it is due**: admission-trigger readers and `yoyo reconcile` refresh the
  primary snapshot at most once every five minutes, and then only when a file
  of the tracker's database has changed since the published snapshot's export
  began. A store nobody wrote to is not exported again. Where nothing records
  which export the snapshot came from, or no database is found to compare, the
  export is taken.
- **Before a commit that carries it**, always. The repository's pre-commit hook,
  `.beads/hooks/pre-commit`, runs `yoyo tracker export` whenever
  `.beads/issues.jsonl` is staged and stages the fresh copy, so what is
  committed is never older than the tracker. A commit carrying the export is
  refused, with the reason, where there is no `yoyo` on `PATH` or the export
  fails; `git restore --staged .beads/issues.jsonl` leaves the export out of it.
  The harness's own commits never carry the export.

The tracker still has to read the whole store for an export; it does so at these
points rather than on every write. A failed or incomplete export leaves the
previous snapshot intact and is reported by the reader.

`yoyo reconcile`, including the supervisor's maintenance pass, removes bd export
temporaries named `.beads/.~issues.jsonl.<digits>` or
`.beads/.~interactions.jsonl.<digits>` only after their modification time is more
than 24 hours old. The confined snapshot writer's `.beads/.yoyo-write-*.tmp`
temporaries are cleaned by the same rules. It checks open files with `lsof`,
matching device and inode
so a holder using another path or a hard link is still recognized. Open files,
symlinks, unrelated names, and files changed during inspection are kept. If
`lsof` is unavailable, times out, or cannot look at every file it was asked
about, nothing is removed and the pass reports why. A network drive `lsof` cannot
read, such as one mounted for a Time Machine backup, does not hold the clean-up
back. bd creates a new temporary exclusively for
each export; it never reopens an abandoned one.

Each pass that removes files records their paths, sizes, and modification times
under `projects/<product-id>/state/tracker-export-cleanups/` in the product's state
directory. The command also names each removal, and `--json` carries it under
`tracker_exports`. The same pass refreshes the export, and an export that runs
out of time fails the pass with its cause first:
`refresh the tracker export: exporting every work item ran 2m0s without
finishing, on a store of 885 MB on disk, while no other process had the store
open, so the tracker itself was too slow: …`, or `… while 2 other processes
had the store open, so it was most likely waiting behind them: …`, followed by
the whole account of the call ([below](#a-tracker-that-does-not-answer-a-listing)).
Nothing about it is retried or counted as done. The developer's sandbox cannot clean the primary checkout;
the harness performs this on its next maintenance pass after moving to the new
build. Calls to bd outside the harness follow the project's tracker file, which here
turns automatic exports off.

### A tracker that does not answer a listing

A listing — `bd list`, which the development manager's docket, the forge
reading on her pass, the claim audit, the admission guard, and `yoyo status`
all make — is bounded at two minutes like every tracker call. bd takes an
exclusive lock on its store for every command, reads included. Writes do not
rewrite the export: the harness sets `BD_EXPORT_AUTO=false`, and this
repository's tracker file sets `export.auto: false`. The harness's own exports
still read the whole store under that lock; it publishes the snapshot beside the
store after bd exits. Calls outside the harness in a project whose tracker file
enables automatic exports can still rewrite the whole export while holding the
lock. A listing
queued behind these commands can be killed at its bound seconds before it would
have answered.
[The diagnosis](../history/diagnoses/yoyodyne-ifd-433-20-tracker-listing-timeouts.md)
records the earlier behavior, when every harness write also exported; the
[snapshot section](#tracker-export-snapshots-and-abandoned-temporary-files)
describes the current behavior.

**A listing its bound killed is asked again, twice**, two seconds and then
eight seconds later. Only a timeout is asked again: bd refusing, or answering
something that does not decode, would say the same thing the next time. A
listing that still fails is refused with how many attempts it made and over how
long — `bd list did not answer within its 2m0s bound on any of 3 attempts over
6m10s: …` — so what reads it says the tracker did not answer rather than that
one listing timed out.

**A tracker call that runs out of time says what it was doing, for whom, and
which limit stopped it.** A call stopped at its own limit reads
`bd show failed with status timed_out and exit code -1: reading work item
<item-id> for the development manager's recurring pass
development-manager-sweep#804 was stopped after 2m0s, at the 2m0s limit each
tracker call is given; when it was stopped, the tracker's store was held open
by process 4242 (bd export -o .beads/issues.jsonl), running since 2026-10-16
05:41:25 PDT; the tracker's store was 885 MB on disk`; that is the store being
slow, and the process named is what it was waiting on. The holder is read from
`lsof` and its start from `ps` at the moment the call is stopped. Each of the
two is given five seconds on an idle machine, grown with the machine's load as
a local Git command's limit is, up to ten times. Where neither can say, the
account says so and why (`which process held the tracker's store could not be
told: which process holds it is not known: lsof could not be run: …`, or
`since when could not be read: ps did not answer: …`), and an `lsof` stopped at
its limit names the limit it had; where nothing had the store open it says
that. The
store's size is the size of its database directory on disk at the same moment,
or why it could not be measured.

**Every call that runs out of time is also kept.** The harness's own tracker
client — the one maintenance, the role passes, a conversation's briefing, and
`yoyo status` use — writes
each such call as a file of its own under
`projects/<product-id>/state/tracker-slow-calls/` in the product's state
directory: what it was asked and for whom, when it started, how long it ran,
the limit and any shorter deadline of its caller's, the store's path and size,
and the processes that had the store open, or why either could not be read.
The newest thousand are kept. Read together, they say whether calls run out
of time behind one another or with nothing else holding the store, which is
the tracker itself being slow, and how big the store was each time.
`yoyo tracker slow-calls` reads them together for you: how many there are and
over what time, how many waited behind another process and how many found
none, which callers appear most often and how long their calls ran, and which
kinds of process (`bd list`, `bd export`, `yoyo watch`) held the store while
they waited. It asks the tracker nothing.

**Every tracker call is also logged, for two days.** Each `yoyo` process,
from the moment it loads the product's configuration, appends every tracker
call it makes to a file of its own for each hour under
`projects/<product-id>/state/tracker-calls/`: when it started, whom it was
for, what it asked, how long it waited for its turn and then took, and whether
it was stopped at its limit, with the command the process was started as.

**The harness's tracker calls take turns, in the order they asked, and a
reading someone waits for goes ahead of a page's.** bd lets
one process into the store at a time, and a bd that finds it taken sleeps and
tries again rather than waiting in line, so with a few calls waiting the one
that has waited longest can lose to newcomers until its limit stops it
([the diagnosis](../history/diagnoses/yoyodyne-ifd-428-126-4-24-slow-listings.md)). So
every harness process takes a ticket under the store's `yoyodyne-writes/turns/`
before it starts bd, and starts it only when no earlier ticket is still held,
with one exception: a reading made to answer a message you sent, from `yoyo
chat`, Slack or the dashboard, goes ahead of the readings that only refresh the
dashboard or a status picture. It never goes ahead of a write, and once the
readings of one picture have been passed over for 30 seconds between them, they
keep their places from then on. At most one of the harness's bd processes is
then waiting on bd at a time. A
ticket left by a process that died is removed by the next caller. A call whose
turn does not come within its two minutes is not made, says that the harness's
calls ahead of it did not finish and what held the turn ahead, and is logged
as stopped at its limit.

**The harness's processes share the tracker's recent answers.** The list of
unfinished items, the list of ready items, and a read of several items in one
call are each kept for 30 seconds, so the scheduler and the dashboard asking for
the same thing pay for it once. A write by any harness process ends the use of
every answer kept before it, and a call that has waited in line looks again
before it starts bd. A call answered that way is logged with `shared` set, the
time it waited, and no time taken. A claim, and any other write, still reads its
item from the tracker first. The answers are in the store's
`yoyodyne-writes/shared-answers/`, readable only by the user the harness runs
as and never committed; deleting that folder is safe. A change made by a `bd`
someone runs at a terminal can take up to 30 seconds to show.

A `bd` someone runs at a terminal, or another program
reading the store, takes no ticket and still meets bd's own lock. The maintenance pass reads the
log of calls to count the harness's own calls over an hour by caller, on each measurement of
the store, and to check how long the listings took, on every pass. Calls on a
measurement's copy of the store are not logged, and nor is the export the
pre-commit hook takes, which loads no configuration. A record
that cannot be written is said at the end of the call's own failure, which is
otherwise unchanged. A write that waited out another
write to the same item names what held that item's write lock the same way. A
call its caller gave
less time says `… was stopped after 5s, when its caller's own deadline of 5s ran
out before the 2m0s limit each tracker call is given`; that is the caller not
waiting for the store, and is a defect in the caller rather than a sign of a
slow tracker. Calls are named for a role's recurring pass, a developer run, a
role's conversation, or `yoyo reconcile`. The notes, blockers, and findings the
harness writes on items itself are given the tracker's own limits rather than
five or ten seconds; [the diagnosis](../history/diagnoses/yoyodyne-6u7-tracker-timeouts.md)
found those shorter deadlines behind most of the timeouts reported in October.

**A pass carries on with what it could read and names what it could not.** The
development manager's docket still lists every stoppage; it says that whether
each entry's item is still open could not be read, that this is the harness's
to retry rather than hers to wait on, and that an entry on closed work is closed
by the next `yoyo reconcile`. The forge reading on her pass still compares every
open pull request with its target and reports the ones whose branches are
carried, and its problem on the pass says that none was judged on its item being
closed and that the tracker is read again on the next pass. Nothing about a
listing that did not answer fails a pass. The watching session's own reads of
the queue keep the retry they already had — read again for up to five minutes,
[with the session line saying so](reading-where-things-stand.md#where-the-harness-stands-the-four-lines) —
and a conversation's calls keep
[theirs](#the-read-a-dispatch-makes-before-there-is-a-run).

**The clean-up is the exception, and says so the first time.** `yoyo reconcile`,
which every maintenance pass runs, needs to know which work items are closed
for two of its steps: checking runs recorded as merged against their target
branch, and closing the docket entries of closed items. It reads the tracker's
closed work once for the sweep and both steps use that reading; a reading that
failed is not kept, so the second step asks again, unless the tracker did not
answer it at all. That listing has already been tried three times, up to two
minutes each, so the second step is told the same failure rather than spending
as long again waiting on the same busy store. A step that still cannot
read it does nothing of what it needed it for, and the sweep ends failed, so
the maintenance pass's record says `read which work items are closed to …`
with the tracker's own words. The pass is raised as a finding only after three
such failures in a row, so the sweep also files a report for the development
manager on the first one, naming what the tracker said, including which
commands held the store. While that report is unhandled, later failures file
nothing more; once she has handled it, the next failure files a new one.
[The diagnosis](../history/diagnoses/yoyodyne-ifd-428-99-11-clean-up-closed-items-read.md)
records the two failures this was written for.

**`yoyo status` says since when.** Every listing the harness's own tracker
client makes writes how it ended to `tracker-listings.json` under the product's
state: the moment the first listing failed after the last one that answered,
how many have failed since, and what the latest said. While listings are
failing, the fourth line carries it under `Waiting on the harness`:

```text
Waiting on the harness (1):
  the tracker has not answered a listing since 2026-09-30 11:13 PDT: 2 listing(s) failed after their retries, the latest at 2026-09-30 11:23 PDT: bd list did not answer within its 2m0s bound on any of 3 attempts over 6m10s: … — the harness's — each listing its time limit killed is asked again, twice, before it is given up on, a pass carries on with what it could read and names what it could not, and the first listing that answers clears this
```

`--json` carries it as an entry of kind `tracker-unanswered`, with the record
under `tracker_listings`. The first listing that answers clears it and records
when, as `answered_at`. It is not the operator's: nothing about a contended
store is a person's to settle while it lasts. A store that goes on refusing for
hours is a different thing, and the item-level remedies above are still where it
shows first.

A supervisor whose forge checks (its GitHub checks) all fail on the system
certificate store, because it was started from a shell that cannot read it, is
said once, as an entry of kind `forge-certificate` (record under
`forge_certificate`) on the attention line and among the dashboard's factory
problems, with the cause and the fix: run `yoyo stop` and `yoyo start` from an
ordinary terminal. It is shown only while the supervisor that failed is the one
running, and the first forge check that finishes cleanly clears it.

**What this does not cover** is a machine that sleeps. One twelve-hour stall
from 21:53 PDT was the laptop's lid being closed on battery, not
the tracker: a recurring pass that was in flight when the machine went to sleep
held the watching session's poll until it ended three and a half hours later,
and the passes behind it ran only in the minute-long maintenance wakes the
machine took overnight. A machine that runs the product unattended has to be
kept awake — on power, with system sleep disabled; on a Mac laptop whose lid is
closed that takes `sudo pmset -a disablesleep 1`, which `caffeinate` does not
do — and nothing the harness does replaces that.

**The watch log says which pass the session is in.** A watching session used
to fire its recurring passes inside its poll, one at a time, so while a pass ran
the session pulled nothing. It once also wrote nothing: the
log went from its last line before that pass to 09:48 PDT the next morning with
not a word. Now each pass the session begins is a line in `watch.jsonl` as it
starts. Since the fix for one role's pass holding another's,
a session takes its passes beside its poll, so the line says the poll goes on
pulling:

```text
taking the recurring pass of development-manager-sweep since 2026-09-29 21:52 PDT, fired by its schedule; it is taken beside the session's poll, which goes on pulling while it runs
```

A schedule that can only fire inside the poll still does, and its line still
ends "the session fires its passes inside its poll, so it pulls nothing more
until this pass ends".

carried as `recurring_pass` — the task or instance, its role, what fired it,
and when it began. It is a note about what the session is doing inside its
poll rather than a change of the session's state, like a dispatch's wait: the
session line on `yoyo status` and the stall reading still name the session's
own last word, so a session idle over an empty queue that begins a pass is not
read as one choosing work. The session's next line after the pass is the
account of the poll that pass was part of. A pass that runs for hours is
therefore said as the pass, with its start, rather than left as silence; and
since it runs beside the poll it holds only its own role's conversation, so the
session goes on pulling and firing other roles' passes meanwhile.
