---
id: clearing-up-after-interrupted-runs
kind: guide
title: Clearing up after interrupted runs
covers:
    - internal/cli/reconcile.go
    - internal/orchestrator/reconcile.go
    - internal/orchestrator/forgequestions.go
    - internal/orchestrator/itembatch.go
    - internal/orchestrator/closedlisting.go
    - internal/orchestrator/mergedisagreement.go
    - internal/orchestrator/publication.go
    - internal/orchestrator/supervision.go
    - internal/runstate/supervision.go
    - internal/exchange/survey.go
    - internal/orchestrator/converge.go
    - internal/orchestrator/docketsupersededruns.go
checked_at: 90d0fc815c3a035cba4d9a96c3a66c545928b415
built: built
parent: supervisor-passes
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-13T12:00:00Z
    reason: moved out of docs/operations.md into the guides folder, a piece of splitting the operations guide by reader; the part of 'Recovering interrupted runs' from the paragraph on which publications a pass asks about up to the paragraph on the requests the sweep cannot reach is moved as it was, with only its relative links fixed for the new folder and this opening paragraph added. It starts a second guide because the recovering guide would otherwise pass the size limit for a guide; the rest of the section follows in later pieces.
---
# Clearing up after interrupted runs

Part of: overview > supervisor > supervisor-passes

This guide is for someone reading what `yoyo reconcile` did after it settled the runs a killed process left behind, and it carries on from [recovering interrupted runs](recovering-interrupted-runs.md). It answers which publications a sweep asks the forge about and how long that and the tracker took; what the sweep does with a run recorded as merged whose change is not on its target branch; how it finds a promoted run whose record names no pull request; how it recovers the exchanges the roles put to each other; how it catches your local branches up onto the forge; and how it closes the pull requests whose work landed by another vehicle, and names the ones it leaves open. [The rest of what the sweep does](../operations.md#recovering-interrupted-runs) is still in the operations guide.

**Which publications a pass asks about.** Only the unsettled ones. A request
the record already holds as merged, as closed, as superseded by the
convergence sweep below, or as handed back for a fresh run by the development
manager's re-run is never asked about again: none of those answers can change
what the harness does with it. That leaves the requests still recorded open
with nothing settled about them, the merged publications still unfinished, the
promotions whose record names no request, and the queued merges and
interrupted landings the run settlement owes an answer. The first three are
asked in batches — one forge query covers up to 50 branches, each read exactly
as asking about that branch alone would read it, merge queue included — and a
batch the forge does not answer leaves every record in it as it stands for the
next sweep. The runs whose settlement asks the forge nothing — a run whose
process died, one a redeploy drain preserved, one stopped on time — are settled
before any queued merge or interrupted landing is asked about, so a slow forge
never holds the developer slots those runs keep. The pass's last line says how
many publications it asked about, in how many requests, and how long the forge
took — `asked the forge about 12 unsettled publication(s) in 3 request(s),
which took 4.2s` — and `--json` carries the same under `forge`, with the time
in nanoseconds as `took_ns`; the
[maintenance pass](supervisor-passes.md#the-supervisors-maintenance-pass) records the end of what
the sweep prints, so its record carries the line too. Just before it, the pass
says how many times it asked the tracker, how long that took in all, and the
three longest calls — `asked the tracker 61 time(s), which took 3m12s in all;
the longest: reading work item yoyodyne-ifd.429.96 (1m47s), …` — and `--json`
carries the same line under `tracker`. Any tracker call that took 30 seconds or
more, or was stopped at its limit, is also said on standard error the moment it
ends: `the tracker took 47s to answer reading work item …`, or `the tracker did
not answer listing the work items with status closed: it was stopped after
2m0s, at its limit of 2m0s`. The maintenance pass bounds the sweep at fifteen
minutes and records the end of what a sweep stopped at that bound wrote to
standard error, so a timed-out reconcile's record names each read that took 30
seconds or more rather than only that it timed out.
bd lets one command into its store at a time, so every tracker call waits its
turn behind every other process using the store, and the sweep takes as few
turns as it can: before it settles any run it reads the work items of every
outstanding run in one call — `reading 11 work items in one call, … first` where a
read that slow is said — and each run's first read of its own item is answered
from that. A later read of the same item, a read a write makes, and a read after
anything in the pass wrote to the item still ask the tracker; nothing read
ahead is given out more than five minutes after it was read; and a batch the
tracker does not answer is not asked again, so each item is then read on its
own as before.
[The diagnosis](../history/diagnoses/yoyodyne-ifd-428-126-4-14-1-reconcile-tracker-waits.md)
says why those reads are slow. Until yoyodyne-ifd.429.38
every recorded request that was not merged was asked about on every pass, one
listing and one merge-queue question at a time: on 2026-09-29, over 798
recorded publications, one pass ran past an hour while the two runs a redeploy
drain had preserved held both developer slots with 49 items ready.

**Runs recorded as merged that are not on their target branch.** After those,
and before the docket is built, the sweep reads the remote target branch for
every run recorded as merged — ended succeeded, its promotion recorded, nothing
retiring it, no merge still queued, and no merge the forge dropped on a landing
through the pull request — whose work item is still open, where the
change could only be on the remote: a landing through the pull request, or a
request the record says the forge merged. Which items are still open is read
with one listing of the tracker's closed work per sweep, not one read per run,
and the step that closes the docket entries of closed items reads the same
listing rather than asking again.
A run whose commit, or its pull
request's merge commit, is there is left alone. One whose change is not there
has the disagreement written on its record and is put once on the development
manager's docket as an unfinished publication, naming the item, the run, the
pull request and what the forge says of it now, with the cause given as
uncertain: the change may have merged and nothing confirmed it. A later sweep
finds the same run again and adds nothing: the entry keeps the time the
disagreement was found, so a wait or other decision the development manager
records on it stands on every later sweep until it lapses or the run's record
changes. Once a listed run's change does reach the target branch, the next
sweep takes its entry off the list. The sweep only records and lists —
it merges nothing, re-runs nothing, closes no pull request and spends no budget
— and `--json` carries what it found under `merge_disagreements`. A watch
session (`yoyo work --watch`) makes the same read once as it starts, and says on
standard error what it found.

Before either of those, the sweep looks for the one publication neither can see:
**a promoted run whose record names no pull request at all.** Everything above
starts from the request on the record — the docket keys a publication entry to
it, the heartbeat counts what awaits the forge from it, the re-arm repeats it —
so a publishing run that promoted a change and recorded no request would be a
change the forge holds that no surface reports. Three things close that. The run
itself refuses to be that record: a publishing run that reaches its promotion
with no request on its record writes a `Publication outstanding` line naming the
branch and saying nothing was asked of the forge, rather than finishing quietly,
and a run whose summary names a request its durable record does not hold — or
holds in a different arming state — is refused completion outright and recorded
as failed. That line is what the docket and the status line then read, before
any sweep has asked the forge: the promotion is docketed as a publication keyed
to the run alone, since there is no number, naming the branch and carrying the
account, and it is counted as awaiting the forge with the harness named as the
mover — so a forge that turns out to hold no request for the branch leaves a
promotion every surface still names, not one only a sweep's stderr does. And the
sweep asks the forge by the run's branch, which is the one durable handle it has
left, writes the request the forge holds onto the record — number, state, and
whether a merge is queued for it — and then makes the merge request the run
itself never made. That is the run's own merge made late, on the run's own
evidence and through the run's own gate: the record has to carry the promotion
and the approving verdict, and the verdict is read off the record by the sweep
before it asks rather than inferred from the promotion beside it; the request's
head has to be the promoted commit; the remote target has to pass the same
pre-merge check the run's merge makes; and the request is pinned to that commit,
made by the same method, under the target branch's promotion lease.
The forge's answer is recorded as a queued merge on either answer, exactly as a
re-arm records one — and the record is written only with that answer, so a
sweep interrupted between finding the request and arming it leaves the record
as the run wrote it for the next sweep to ask again, rather than a request
beside a line saying none is held — and the next sweep settles the run on what
the forge does with it — confirms the merge, records the merge commit, catches your local
branch up, deletes the consumed branch, and closes the docket entry the
promotion had open. A request the forge has already merged, or already holds a
merge for, needs no arming: something has asked the forge, so the account of
the loss is replaced in the same write that records the request — with nothing,
for a merge the forge holds, since settling it writes what became of it; and for
a merge the forge has performed, with the line every unconfirmed merge carries,
so the finishing above confirms it on the remote and records the merge commit
exactly as it finishes a merge the run itself could not confirm; a request
whose head has moved, a remote target that no longer passes the check, or a
merge the forge refuses is recorded as the dropped merge it is, which puts it on
the docket for triage and holds the item exactly as a drop the run itself met.
The sweep never repeats a merge the forge dropped: that is still `yoyo triage
rearm`, a decision, once. A forge that holds no request for the branch leaves the
record as the run wrote it, and the sweep says so on every pass it stands. What
the sweep, the docket, and the status line select on is that account and only
that account — a promoted run that recorded it, with the approving verdict
beside it — and not the bare shape of a promotion with no request on its
record: the record carries nothing else that tells a local promotion from a
publishing one, and every promotion of that bare shape the store held when this
was built was a local one from before publishing existed. A record that lost its
request by some path that wrote neither the account nor went through the run's
own completion is therefore not recovered by this, and is not claimed to be.
docs/history/diagnoses/yoyodyne-ifd-402-publication-record-not-lost.md is the account
of the two runs this was built on, neither of which turned out to have lost
anything.

The same sweep recovers the [exchanges the roles have put to each
other](conversation/the-other-agents.md#roles-asking-each-other-things), for the reason it settles
the runs: a process died holding something, and this is what finds out. Each
exchange is taken under its own lease, so one a live process is carrying is left
to that process — the lease is also what says the carrier is gone, since the
operating system drops it when a process exits. A round a dead process asked and
never got an answer to is closed saying which process was carrying it, with the
round still spent and the thread still open; a thread that spent every round it
was given and was never asked again is closed as unresolved and reported to you
at warning severity, which is the ending the round cap would otherwise never
reach on a thread nobody came back to; and a thread every work item of which
the tracker now holds as closed is closed as settled, recording that the harness
closed it because those items are closed, since what it was asked about is
finished and nobody is left who has to close it. The work items a thread names
are the tracker ids in any of its questions and any work item a round rested
on, read in one call to the tracker; a thread naming none is left alone, as is
every thread when that call fails, which the sweep says. Nothing is put in front of a role by this:
recovering from a lost process is never a reason to start a round nobody asked
for, so a sweep that finds a thread simply waiting its turn leaves it waiting.

Those three endings are the whole of what it prints, because they are the whole of
what it changed. Everything else it comes back with is a description of what it
found rather than something it did — a thread another process is carrying, one
waiting its turn, one the [in-flight bound](conversation/the-other-agents.md#roles-asking-each-other-things)
would hold back, one whose references have moved — and those are in `--json`
under `supervision`, as the branches and publications it leaves unprinted are.
That division is worth knowing before you go looking: a product with several open
threads has a line about each of them on every sweep, and printing those would
bury the one or two that say a record was changed.

Once the runs are settled it converges local state, which is the rest of the
post-merge hygiene you would otherwise do by hand. Every target branch the
harness knows about is caught up onto its remote counterpart — the same
fast-forward the settle paths make, for a target left behind by something no run
is going to finish, or a catch-up that was held at the time — and every settled
run's leftover branch whose work the target already carries is deleted. Both
refuse on evidence rather than on a record: a remote that has diverged from
your local branch is reported for you to decide rather than reconciled — the
steps for deciding it are
[here](../operations.md#unwedging-a-target-branch-that-diverged-from-the-forge) — a
branch carrying work nothing promoted is
kept, and a branch a checkout still holds is left alone. Catching a branch up
takes that branch's promotion lease, so it never races a run promoting into it.
A deletion is written onto the run it belonged to, under that run's own lease, as
a retired checkout is: `yoyo status` and the triage docket read the run's record
for whether its change survived, so a branch deleted with nothing written down
leaves the run advertising one that is not there.

Between the catch-up and the checkouts it closes the pull requests whose work
landed by another vehicle. A run branch carries the run that published it, so an
item attempted again — after a killed process, as the loser of a duplicate
selection, or as a re-run triage decided — publishes a new branch and opens a new
request, and nothing revisited the first one: it sat open with a green build and
no queued merge, indistinguishable from pending work until somebody asked why.
Thirty of them had accumulated on this project's forge by 2026-09-07. The sweep
pairs each run that ended without integrating, or whose merge was dropped,
with the latest run of the same
item that did integrate, and where that landing came after the dead run began,
closes the dead run's pull request with a comment naming the vehicle — the
superseding pull request where the forge merged one, otherwise the commit that
reached the target branch — deletes the remote branch it published, and records
the supersession on the run's own `pull_request` so no later sweep asks the forge
about it again:

```
pull request #109 of yoyodyne-ifd.113 closed: pull request #111, which the forge merged for run run-813384f1… superseded it
```

It refuses on evidence here too. A run that integrated something of its own is
left alone, because its publication is outstanding rather than superseded and
the [triage docket](configuration/triage-thresholds.md#triage-thresholds) is where that goes —
except one whose publication the development manager handed back for a fresh
run, which is superseded once that fresh run lands and is closed in its name,
while its own promotion is never counted as a landing of the item; and except
one whose merge the forge dropped, or that waited too long and was withdrawn,
which stays on the docket until a later run of the same item lands and is then
closed in that run's name, its own pull request promotion likewise never
counted as a landing; a request the forge
reports merged is never touched; a request opened after the landing is pending
work rather than an orphan; and a request somebody already closed collects no
second comment — and settles all the same, its remote branch read as already
deleted where a hand-closer took it too. What it never does is guess: a request
whose item no run of this harness ever landed is not closed on the strength of a
merge it cannot see. Those are what is left open, and they are named rather than
left in silence, on one line:

```
3 open pull request(s) belong to runs that ended without landing, and no later run of their item has landed to supersede them; each is a person's to merge or close: #125 (yoyodyne-ifd.121), #244 (yoyodyne-ifd.158), #342 (yoyodyne-ifd.241)
```

Each of those is one of two things, and the two call for opposite actions:
work still pending on the preserved branch, waiting on a repair or a re-run, or
work that landed by a vehicle the harness did not record — a hand merge, or
another item's change that made this one moot. `yoyo reconcile --json` carries
the reason for each under `convergence.unsuperseded`. Once you have decided one,
closing or merging it at the forge is all it takes: the next sweep's refresh
records the answer and the request leaves the list. A request a run left open
because your integration policy has a person approve the merge is not on it —
that is the run's deliverable, open because you said so, and a project under
`integration: human` would otherwise be shown every pull request it has.

What the dead run kept locally is not this step's. Its checkout is retired by the
checkout sweep below on the same terms as every other settled run's, and its
local branch is judged by the branch sweep above — **a branch carrying work
nothing promoted is still kept**, and once the published copy has gone it is the
only copy of that work left, so deleting one is your decision rather than the
sweep's. A re-run closes the same request itself at the moment its fresh run
integrates, so the forge's open list stays honest between sweeps.
