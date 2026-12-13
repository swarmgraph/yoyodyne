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
    - internal/orchestrator/closeditems.go
    - internal/gitworktree/preserved.go
    - internal/gitworktree/restorecheckout.go
    - internal/readmodel/stall.go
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

This guide is for someone reading what `yoyo reconcile` did after it settled the runs a killed process left behind, and it carries on from [recovering interrupted runs](recovering-interrupted-runs.md). It answers which publications a sweep asks the forge about and how long that and the tracker took; what the sweep does with a run recorded as merged whose change is not on its target branch; how it finds a promoted run whose record names no pull request; how it recovers the exchanges the roles put to each other; how it catches your local branches up onto the forge; how it closes the pull requests whose work landed by another vehicle, and names the ones it leaves open; how it decides the pull requests nothing else can reach, those of retired runs and of closed or retired items; how it retires leftover checkouts without losing the work in them, and how a repair restores one; and the last reading it takes, of whether anything is happening at all. [The rest of what the sweep does](../operations.md#recovering-interrupted-runs) is still in the operations guide.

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

Right after that step, the same sweep takes the requests it cannot reach: the
request of a run retired after its item merged, the request of a run whose item
was closed or retired in the tracker with no landing the harness recorded, and
a request whose change is already on the target branch through another pull
request (a different commit with the same content, found by merging the run's
head into the target in memory and seeing nothing change). Each open request of
an ended run is decided on three facts — whether its change is on the target and
through which pull request, whether its item is open, closed or retired, and
whether a replacement is on record — and the rules are these:

- A request whose change landed through another pull request is closed naming
  that pull request, whatever the state of its item.
- Otherwise a request whose item is open is never touched, whether it is waiting
  in a merge queue, held for the development manager, or about to be repaired.
- A closed item's request is closed where its change is on the target or a
  replacement is on record (the merge a retirement names, or a later run of the
  item that landed). Where neither holds it is **kept**, with its branch and
  checkout: an item can be closed while its work never reached the target, and
  that request is then the only copy. The reason is written on the item and the
  run is put on the development manager's list to decide.
- A retired item's request with neither is kept the same way on the first pass,
  and closed on a later pass once the development manager has been shown it, with
  a comment saying the item was retired; its branches are kept.
- A kept request on a closed item is not kept for ever. It is closed, with its
  branch and checkout still kept, at the first pass where the item's closing
  names a commit on the target branch or another item that has landed (not one
  retired without being done), where the development manager has recorded
  `retire-kept-change` on the run, or where the item has been closed more than
  a week with no run going on it. The same holds for a promoted run whose merge
  the forge dropped, or was never asked to make, once its item is closed; a
  merge the forge still holds is left to the sweeps that read its checks. The
  close comment says the branch is kept, the run records what ended the request
  and which branch keeps the change, and the item's note says so and that
  reopening the item does not reopen the pull request. A request the forge
  already closed is recorded without a second comment, and one it already
  merged is left for the sweep that records merges. The entry on the
  development manager's list clears once the request is closed. This follows
  [clearing leftovers of finished work](../designs/clearing-leftovers-of-finished-work.md).

Every close comment names the work item by its title and identifier and says
why, the close is recorded on the run's `pull_request` and as a note on the item,
and where the work landed or was replaced the run's remote branch, checkout and
local branch are let go — the checkout's uncommitted work kept on a run-scoped ref
first, each branch deleted only at the exact commit the request carried, which the
forge keeps on the closed request. A close the forge refuses is recorded on the
run and the item and put on the development manager's list; one refused because
the harness's forge account lacks the right is put to you, as a repository
setting, saying which request to close. A document run that stopped is left to
the document clean-up. A document run whose change was promoted and whose merge
the forge dropped, or was never asked to make, is cleared like any other kept
change, with two differences. Its record holds its own run identifier where a
work item belongs, so it is read as the item the run records for its
publication — the item the harness filed for it, or the one its revision names —
and as having no item where there is neither; the close comment and the note go
to that item, and a publication with no item is noted on the run alone. And a
later run of the same document, onto the same target branch, that landed a
revision written no earlier is a replacement whatever the item says, or where
there is no item: the copy on the target is the newer one, so the request is
closed naming that landing, with its branch kept. `yoyo reconcile --json`
carries each one under `convergence.closed_items`.

The same sweep retires the leftover checkouts, which is what makes the worktree
registrations a machine carries live runs, outstanding recovery, and a bounded tail rather than
something that grows with the harness's history. That growth is not cosmetic: an
agent's sandbox profile denies every registered worktree path on every command it
spawns, so a machine that keeps them all eventually cannot spawn a command in its
next worktree at all — no `make check`, no `go test`, nothing. Settled runs past
the most recent few have their checkout unregistered unless a recovery decision
still needs it. A standing repair or re-run keeps the checkout and branch,
including when a gate refused to carry the decision out; a stopped integration
keeps them too. An outstanding automatic continuation at checks or after a silent
provider stall also keeps them, including while intake or capacity delays it.
A run retired because another run confirmed its item's merge keeps its branch
and checkout too, regardless of the cleanup tail, until the step above closes
its pull request naming that merge and lets them go. A recovery record that cannot
be read keeps the artifacts rather than granting
retirement. Registrations whose
checkout is no longer on disk are pruned, whichever run or person left them
behind. A registration a killed `git worktree add` never finished filling in is
cleared on the same pass, and named — see
[a registration a run never finished writing](../operations.md#a-registration-a-run-never-finished-writing)
for what that shape is and why nothing else clears it. A run still in flight is
never a candidate — that is a live developer's checkout. Neither is a run whose
publication records a merge the forge still holds, for its checkout or for its
branch, however far past the tail it is: until the forge's merge is confirmed
or dropped, the kept branch and worktree are what a head that falls behind is
replayed from, and retiring them would turn that replay into a drop handed to
a person. They are removed by the settlement that confirms the merge, as
[above](recovering-interrupted-runs.md), and by nothing earlier —
`TestConvergeNeverRetiresTheCheckoutOrBranchOfAnUnsettledQueuedMerge` in
`internal/orchestrator` holds the sweep to that. Each retirement is taken under the run's own lease and written onto its
record, and so is a checkout the sweep finds already gone — removed by you, or by
an external `git worktree prune` — so `yoyo status` and the triage docket stop
advertising a directory that is not there rather than sending you after it.
If delivery of a preservation or finding note fails after retirement, later
passes retry the note under the run's lease even though the checkout is gone.
The item is checked for a note already delivered before appending it again,
and the finding clears once those delivery obligations are settled.
Because the sweep is part of `yoyo reconcile`, this is owned and recurring rather
than something anybody has to remember.

Nothing is lost by it, including the case that made this worth doing carefully.
Most preserved checkouts belong to runs that stopped without promoting anything,
which is the population most likely to have a half-finished change sitting in the
working tree — and that change is the one thing no branch, commit, or record
holds a copy of. So the sweep moves it rather than declining to act: the tree is
recorded on `refs/yoyodyne/preserved-work/<run-id>` and proven to be there, and
only then does the directory go.

```
/…/worktrees/yoyodyne-ifd-140-a1b2c3d4 retired: run run-4f2a…9c1b is settled
  uncommitted work preserved at refs/yoyodyne/preserved-work/run-4f2a…9c1b
```

That ref is on the run's own record too, and the sweep writes it onto the work
item as well, naming the checkout it retired and the command that opens the ref.
The item is where somebody picking the work up actually reads, and what it
already carries is that run's own failure note — written while the checkout was
still there and naming it. Without the correction, that note goes on pointing at
a directory that is gone: run-48216ea9's 23 files were reported destroyed on
exactly that gap, while the ref holding them was two commands away. A note the
tracker refuses is reported on the sweep rather than failing it, because the
work is on the ref either way.

Open it as a checkout again with `git worktree add --detach <path> <ref>`, or
read it with `git show` and `git diff`. It is deliberately not a branch: a branch
would be swept by the branch sweep above, listed by `git branch`, and answer the
containment proofs the harness makes about run branches. A capture that cannot be
written leaves the checkout exactly where it was, reported as kept with the
reason — as are the other things the sweep will not touch, a directory Git is not
managing and a registration on a branch its run never recorded. Those are
anomalies rather than a category: a `yoyo reconcile` printing one is telling you
about something that should not be there.

A recorded repair can restore a missing checkout from a surviving branch at the
exact commit the harness recorded. It continues the same run and developer
session, with consumed budgets retained and check approval cleared before the
checkout is restored. A conflicting path, a missing or changed branch, or an
unfinished developer attempt refuses restoration and leaves the decision
standing. Captured uncommitted work remains on its recorded ref; checking out
the branch does not recover it. The development manager decides what follows
such a refusal.

The restoration writer holds the directories open while creating files and
registration data; replacing a root with a symlink cannot redirect its writes.
Existing index and export files are replaced with new files, preserving the
contents of files hard-linked elsewhere.
Restoration refuses checkout filters selected by the recorded tree's attributes
because committed objects alone cannot prove those filters' output was recovered;
unused filter definitions do not refuse restoration.

The last reading the sweep takes — after every settlement above and before the
runs it continues, below — is whether anything is happening at all. When
no developer run has started or ended for `--stall-after` — ten minutes by
default — the tracker reports work ready, the scheduler's own records show it
waiting that long too, and no hold, no still-moving run, no provider usage window
and no move onto a new build within its limit accounts for it, that is recorded against the product as a stall and said here.
The stall is counted from the later of the last run start or end and when the
scheduler's records date the wait, so work that has just become ready after an
idle spell, or that a just-restarted scheduler has not yet pulled, is not a
stall
([when nothing happened at all](../operations.md#when-nothing-happened-at-all) says more):

```
nothing has started on this product for 2h14m0s, with 3 item(s) ready
  the session choosing work last recorded watching at 2026-08-31 23:05 PDT, and has said nothing since
```

The second line is the one to act on: a session whose last word was `stopped`
wants starting, and one still claiming to be `watching` wants killing first. A
machine that is behaving says nothing here at all. Where the record goes and why
this is the sweep that writes it is
[when nothing happened at all](../operations.md#when-nothing-happened-at-all); what it costs is
one tracker read per sweep, and only on a sweep where nothing else already
accounts for the quiet.

Repeating the whole thing is safe — a settled run is no longer outstanding, a
branch already level with the remote has nothing to catch up to, cleanup over
artifacts that are already gone does nothing, and a stall already standing is not
recorded twice. A run another process still holds
is left to that process, and a run `yoyo run` can continue on its own — one
inside its repair loop, one paused for a provider usage limit whose deadline
has not passed, one parked on an
[operator pause](choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it) that still stands, and,
one paused for work its item depends on, for as long as that work is open,
one a watch session
[stopped for its own redeploy](restarting-into-a-deployed-build.md),
and, for the half hour below, one whose provider the harness stopped on time,
one paused for an [unresolved
directive](conversation/steering-the-work.md#directives-and-the-work-they-pause), one parked on a
tracker that would not answer, one waiting out a provider nobody could reach,
and one parked on an operator pause since lifted — is left exactly as it is for
that command to pick up. A run paused for a usage limit whose deadline has
passed with no process serving the wait is the one the sweep
[continues itself](waiting-out-a-provider-or-network.md#waiting-out-a-provider-usage-limit), as the last thing it
does, and a run paused for work its item depends on is continued by a watching
`yoyo work` session at the first pull after that work closes
([how work flows](work/running-an-item.md)).
