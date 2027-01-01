---
id: landing-a-change
kind: guide
title: Landing an approved change
covers:
    - internal/orchestrator
    - internal/publish
    - internal/queuemode
    - internal/runstate
checked_at: 927afc2e7181145cc59b7fcf634558be3097ed61
built: built
parent: merge-queue
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-16T02:45:58.927738Z
    reason: 'yoyodyne-lssw.3: the merged merge queue design replaces integration-through-a-merge-queue; this section''s one link to it now points at the matching section of the merged design, so the old design can be retired. No other line changes.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-16T02:45:58.927738Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6198, for document-6198.1 under the automatic approval policy
---
# Landing an approved change

Part of: overview > merge-queue

This guide is for an operator whose change has been approved and who wants to know how it reaches the target branch: how a run integrates and promotes it one at a time, what a stop the environment caused costs and how the run is resumed, how pull requests are opened and merged when publishing is on, and how a merge queue lands changes and shows where each one stands.

## Integrating an approved change

What happens on approval depends on `approvals.integration`. This repository
sets it to `automatic`, so a run that passes its checks and is approved by the
reviewer is committed, fast-forwarded into the target branch, settled in Beads,
and its worktree and branch removed — the JSON reports the integrated commit and
what was cleaned up. Settled is closed for nearly every run, and the exception is
a change that discharges nothing: a landing the developer claimed does not
discharge the item, or an approval the reviewer gave to evidence rather than to
the work. An honest "not doable yet" lands its evidence like any other change and
puts the item back in the backlog parked, with the account recorded on it, rather
than closing an item against the evidence that says the work was not done.
[What a landing claims](how-a-run-ends.md#what-a-landing-claims) and
[what an approval approves](how-a-run-ends.md#what-an-approval-approves) are the whole of that.
A run that never gets that far because either role found the item unmeetable is
[an escalation](how-a-run-ends.md#saying-the-item-cannot-be-met), which integrates nothing. A
freshly generated configuration says `human` instead, so a new project preserves
the worktree for external integration until it opts in.
Either way the harness refuses `automatic` unless deterministic checks and a
reviewer agent both exist.

Development is parallel and integration is serial. Two runs may develop, check,
and review at the same time, but a run reaching its promotion phase waits its
turn: the harness takes a lease on the target branch out of the run state store
before it promotes and releases it once the promotion has settled, so at most
one promotion per target branch is ever in flight. The lease is an advisory file
lock, so it dies with the process holding it — a promotion whose process was
killed leaves no stale lock, and `yoyo reconcile` settles what it left behind.
No agent takes the lease or performs a promotion; the harness does both.

A fast-forward needs the target branch to still be where the run started from,
and it may not be: the run ahead of it in the queue can have promoted into it,
and committing to it yourself while a run is working moves it just as
effectively. The promotion fails closed either way, and the run then replays its
change onto where the target went, re-runs the checks, and gets a fresh
independent review before trying again. Each replay is onto the target as it
stands then. Losing the race spends no budget: each lost race is said in the
item's thread as a note, and a lost race whose replay applies cleanly and passes
its checks is not counted as lost, so a run whose replays keep passing keeps
replaying until it lands. A race whose replay conflicts or is stopped on the
change is counted, and at the fifth counted race the run stops replaying and
gives back its developer slot, with its branch and worktree kept and the item
blocked for the development manager, saying how many races it lost and what
each replay made of the change.
`execution.integration_retries_before_reconciliation` bounds only the replays
that stop on the change — one that conflicts, or is handed back for a failing
check or a repair verdict — and the replay that takes the count past it stops
the run there, on the change; at `0` no replay may stop on the change. The earlier
approval never carries over, because the diff it approved is not the one that
would now be promoted. A replay that conflicts is never
resolved automatically, and it goes back to a developer first: the change is
moved onto where the target went with the conflict left in the worktree as Git's
markers, and a developer session settles it. Each of the first three conflicts a
run meets is one of its reconciliation attempts, which spend no repair attempt
and are each made in a new developer session, given the approved change and its
approval, the conflicts, and the target's commits to the conflicting files; the
fourth stops the run for the development manager. Either way the result is checked
and reviewed again before it is promoted. The
[delivery definition](../configuration/publishing.md#running-a-work-item-against-the-workflow-definition)
names that hand-back as the `integrate` state's `reconciling` outcome and routes
it back to `develop`, so a run observed through the built-in definition records
no divergence for it; a project's own copy made before the transition existed is
offered it by `yoyo config drift`, and until it adopts it such a run records a
divergence there. A
conflict is a replay that stopped on the change, so it is charged to the
integration budget as well as spending a repair attempt. Only a run with either
budget spent stops, both sides untouched, with a blocker on the item naming the
conflicting paths — and a repair granted in triage hands that same conflict to
the run's current session. The conflict is also written on the run's own record, before
the blocker is attempted on the tracker, so the run says what stopped it even
when that write fails — and the docket entry, the item's notes, and the refusal
of `yoyo triage resume` all name the conflict and `yoyo triage repair` from that
record rather than from the error's prose. A replay the harness itself killed —
timed out, cancelled, or stalled — is not a conflict, although it leaves the same
half-applied state: it is abandoned so the worktree is back on its branch, and
recorded as a stop outside the work, below, rather than handed to a person.

**A stop outside the work after approval costs nothing.** Not everything that
stops an approved change short of the target branch is a verdict on it, and
the ones that are not spend nothing. A promotion refused because the primary
checkout carried somebody's uncommitted edit, a tracker read that timed out
under load on the way to it, a forge or a network that went away — each ends
the run, and each is recorded on the run as an *integration stop*: which
cause outside the work it was, and which step the run was in. The cause is read
from the error that ended the run rather than from the run's prose afterwards,
in five ways: a dirty checkout by the sentinel the worktree manager declares,
a replay onto the moved target that the harness killed before it finished
(`replay-killed`) by the one it declares for that, a target branch the harness
would not catch up to the remote's before promoting (`diverged-target`) by the
sentinel the run's stop carries, a remote that refused the harness's SSH key or
forge login on the push or the fetch around it (`remote-auth-refused`, the
"Permission denied (publickey)" three approved changes each spent a re-run on)
by the one the worktree manager declares for that, and a tracker, forge, or network that did not answer by the [recovery
rule](../waiting-out-a-network-or-tracker.md#waiting-out-a-network-that-dropped)'s closed reading of the
error — the same reading that decides what the harness waits out at the
boundaries that have a window, applied to a step that has none. What is read
is the step's own failure, and not the failure of any write the run then
attempted about it: a run that stops and then cannot record the stop — a
blocker the tracker did not take in time, a replayed base the store would not
save — ends on both, and the write's failure is transport-shaped whatever the
stop was. Read from its tail, a replay conflict whose blocker write timed out
would look like a transport failure, and the docket would send the
development manager to a resume that would meet the conflict again. A
replay conflict is refused by its own sentinel besides, so it is never an
integration stop whatever wrapped it. A refused
credential is never waited out, even where SSH's closing "Connection closed"
would read as a dropped network on its own. Nothing about
the change is in question, so nothing about it is anybody's to decide. A
diverged target and a refused credential do need a person — to settle the
branches, or to load the key or renew the login — but what they settle is the
environment and not the change, so the approval stands through it. A tracker,
GitHub, or network that did not answer needs nobody: the harness tries the
resume itself at each pull and resumes the run once they answer, as it does an
approved change the merge queue let go for something that says nothing about the
change, once a developer slot is free
([the conversation guide](../conversation/the-triage-docket.md#resuming-an-approved-change-the-environment-stopped)
says how). A refused credential needs nobody to say it is settled either: the
harness asks GitHub with the same identity on its regular look at held work,
never on a clock, and resumes the run itself at its promotion the first time
GitHub answers (and takes up a run that stopped while pushing its branch,
before its checks, at its checks instead). It takes a run up this way only
while its branch and checkout are both still there; one whose branch or
checkout is gone is left for the development manager, with the reason said.
`yoyo triage resume
<run-id>` resumes the run at the promotion it stopped short of — replay onto
where the target now stands, push, merge request — with its approval standing,
and it charges the item nothing: no review round, no repair grant, no re-run.
The resumption is recorded on the run as a continuation rather than an
attempt, so the repair count and the review evidence are exactly what the
reviewer left, and every counter on the item's triage record stands where the
review left it. While the promotion is going, `yoyo status` says
**approved, resuming integration** of the run rather than the bare phase. A
run can be resumed each time the environment stops it, up to sixteen times —
a bound on the run's record rather than a cap on the item, refused before
anything is written, because an environment that has refused one promotion
that often is a machine somebody has to look at rather than a run to resume
again. The one thing that leaves the path before that is a replay that
conflicts, which re-enters the conflict
path above — handed back to the change's developer while the run has a repair
attempt, and stopped for a person with both sides intact where it has none — and
is never recorded as a stop the harness can resume past.

The resume asks everything that can refuse before it writes anything: the
run's own record has to say it is one of these, the primary checkout has to
be one a promotion can be made from again, the cause of a `diverged-target`
stop has to be gone — the local target fast-forwards onto the remote's again —
and so does the cause of a `remote-auth-refused` one — both remotes list the
target branch with the harness's credential — each refused in words that say
what clears it while it still stands, the preserved worktree has to be
as the harness left it and still hold the approved change, the item must not
be closed or waiting on other work, and the harness has to have a free slot —
a full one waits rather than refusing, and so does a held intake. A refused
resume leaves the run exactly as it stopped, and asking again once the cause
has cleared resumes the same run. A worktree the [convergence
sweep](../clearing-up-after-interrupted-runs.md) retired while the run stood
stopped is not a refusal either:
the branch still holds the reviewed commit, so the resume puts the checkout
back from the branch at exactly that commit before it asks the two worktree
questions, and records on the run that the checkout is back as it does so.
What it will not do is restore past a branch that has moved or a sweep that
captured uncommitted work off the directory, because what a restored
checkout would then promote is not what was reviewed; both refuse to a
person, and only a deleted branch ends the change for good. The docket entry for such a stop says all of
this itself: it names the harness as the next mover and the verb that resumes
it, so the development manager is not asked to choose among decisions that
each spend something for a stop that was never hers to decide. That holds while
the branch is there, and the docket asks the repository for it each time it is
built for her, by the same look and the same rule the pull's hold and `yoyo
status` ask. A stop whose branch is gone names no resume, because the resume
would refuse: the entry says what was found — the branch checked and not there,
and the worktree whichever way it was found — and that a re-run is the way on,
and names her as the next mover, or the harness where a decision of hers about
the stoppage is already recorded and not yet carried out — or, where the
worktree is gone too and nothing is decided, the next pull, since nothing then
holds the item. `yoyo status` says the same on the run's integration-stop line,
`yoyo triage repair` refuses such a run in the same words, and the channel line
the stop is said in ends on them, asking the repository the same way as it is
said.

## Publishing, and the merge that follows it

Runs are local until a project sets `approvals.publishing` to `automatic`. With
publishing on, the developer phase is what pushes: when a developer attempt
finishes, the harness commits it, pushes the run branch to `execution.remote`,
and opens a pull request against the target branch — and each repair attempt
updates that same request. The approving reviewer verdict is what merges it: the
harness asks the forge to merge the pull request, subject to exactly the checks,
independence evidence, and fast-forward rule that integration must pass, plus a fresh
check that the remote target has not moved. The harness makes every push and
every merge request itself and routes neither through an agent: no role is given
a credential, a tool, or a request for either, and the reviewer — the role whose
verdict authorizes the merge — can only read, so it cannot perform one. A developer does have a shell in its worktree and runs under your account,
so "no agent pushes" describes what the harness does rather than a boundary it
enforces; the [design document](../../designs/v1-harness-design.md#what-is-enforced-and-what-is-not)
says which half is which. The local target branch stays authoritative: the
harness fast-forwards it as it always has, and the forge merges the pull request
carrying exactly that commit under a merge commit — the one method that puts the
reviewed commit itself on the base, where a squash or a rebase would substitute
a rewritten copy. So the merge leaves the remote target at your local branch
plus one forge merge commit, identical in content, and the harness checks that
relationship on both sides of the merge — with one deliberate asymmetry. Before
the merge, the remote must carry exactly what the promotion was written against,
because anything else is work the forge would reconcile that nobody here saw.
After it, the remote must *contain* the promoted commit, unrewritten; it need
not carry exactly its content, because a merge that lands among others — ten
held requests merged in one sitting — leaves every promotion but
the last under a merge commit later merges have built on, and demanding equality
there confirmed the last one and reported the other nine as unconfirmable for
good. What the harness records as the merge commit is the one the forge names for
the pull request, where that commit is on the remote target with the promoted
commit as a parent, or otherwise the one it finds in the remote history with the
promoted commit as a parent; the forge's record never decides the confirmation,
only what is recorded. The last step of the promotion is to
catch your local branch up onto the remote: a fast-forward onto a commit
that already contains the promotion, so nothing
is rewritten, nothing is merged, and nothing is decided. That is the `git pull`
you used to have to remember after every merge, and it is why your checkout
stays level with the forge on its own. A fast-forward blocked by uncommitted
work in your checkout is held rather than forced, and says which file held it —
except for the control-plane exports the harness declares (Beads' passive JSONL
dumps), whose churn is discarded, because they are derived from a store that is
authoritative elsewhere. A merge that landed after its run was over, and any
catch-up that was held, are swept by
[`yoyo reconcile`](../clearing-up-after-interrupted-runs.md).
Your target branch itself is never pushed, so a branch protected against
direct pushes is merged into normally; a forge that refuses reports which
requirement was unmet, and a merge that did not carry the promotion is reported
rather than reconciled. The merge is asked for as of when your branch protection
is satisfied rather than as of now, so required checks that are still running
are waited for by the forge rather than refused seconds after the reviewer
approved. Waiting that way needs "Allow auto-merge" enabled on the repository;
when it is off and nothing is holding the pull request back the harness just
merges, so only a repository that has something to wait for and no way to wait
for it is reported as unpublishable, naming the setting. Administrator override
is never used to get past a protection rule. A run whose merge is queued that
way reports the pull request as queued and finishes, leaving the work item open
because nothing has yet merged the change anywhere but locally;
[`yoyo reconcile`](../recovering-interrupted-runs.md) settles it once the
forge has merged — settling the item then, closed or put back as its own landing
says — or, if the forge dropped the queued
merge, records an outstanding publication carrying the forge's own account of
the drop and puts the item on the development manager's docket with a blocker.
A repository with no configured remote publishes nothing and behaves
exactly as a purely local project does.

**A target branch the forge protects is the exception to "local first."** Before
it promotes, a publishing run asks the forge whether the target is protected,
both ways GitHub protects a branch (per-branch protection, and a ruleset with a
pull-request, status-check, or update rule), which is the question `make release`
asks before a cut. On a protected target the run never moves your local target
branch ahead of the forge. It commits the change, checks the target still stands
where the change was written against, and asks the forge to merge with the local
branch untouched. The reviewed commit reaches the remote only by the forge's
merge, and the local branch then follows it by the same fast-forward catch-up,
under the branch's promotion lease. A merge the forge queued moves nothing
locally until `yoyo reconcile` finds it merged. A merge the forge refused or
dropped leaves the change on its pull request and on no target branch, so the
item is not closed: the run stops and hands it back with the forge's answer as
the blocker, and a re-arm the development manager records repeats the merge — at
the next pull, or at once by `yoyo triage rearm` — once the requirement is
met. A remote target that moved in the meantime is replayed onto, like any lost
race. A process killed mid-landing is settled by `yoyo reconcile` on the forge's
answer about the pull request, never on the local target, which the landing did
not move. A forge that cannot be asked is treated as protecting the branch, and the
run says so on the item's `Target branch:` line, which every publishing run
writes to name the path it took. An unprotected target keeps the local-first
order above. The reason is the stall this prevents: a local promotion onto a
protected target the forge would not merge left the local branch ahead of the
remote, and every later run collided with it until the checkout was reset by
hand.
[The configuration guide](../configuration/publishing.md#a-protected-target-lands-through-its-pull-request)
has the whole of it.

Merging belongs to `approvals.integration`, so the two settings compose rather
than imply one another. Publishing with `integration: human` reviews the change
exactly as automatic integration does, opens the pull request once the reviewer
approves, and stops: nothing is merged, the run branch survives on the remote, and
the worktree is preserved for you — which is what a `human` integration policy
means. The run gives up its developer slot once it has published, and its item
says it is waiting for a person to merge the pull request until a check of the
forge (every `execution.forge_check_interval`, five minutes by default) finds
the request merged (the item closes, naming the merge commit)
or closed unmerged (the item goes back to the Lead Product Manager with the
work kept). While it waits, a target that other people's work moved past the
request is caught up with: the change is replayed onto it, checked and
reviewed again, and pushed to the same request, never over a merge a person
has already started. See the
[configuration guide](../configuration/publishing.md#publishing-through-pull-requests).

## Merge queues on `yoyo status` and the dashboard

Where a product has a merge queue record, `yoyo status` prints each queue under
the four lines, and the dashboard shows it in a **Merge queues** panel: the
target branch, headed with how many changes wait to land and how many left the
queue ("3 waiting to land; 12 left the queue"), what the queue's worker last
found, why the queue last refused a change where it did, and one line per
change naming the work item by identifier and title, the queue mode it was
admitted in, where it stands, and why. The changes waiting to land come first,
in the order the queue works them; after them come at most the three that most
recently left the queue, newest first, each saying how it left: landed,
released, set aside, or handed back. A change the queue sent back has left the
queue: it is counted with those that left, never among those waiting, and its
line names who the queue gave it to and when. That is one of six things: the
developer, to bring it up to date with the target; the development manager, for
a decision; the role that owns a document that was refused; the queue again,
where the change merges as it is; the harness, which takes the change up or
makes it again by itself; or nobody, because its work item was already closed.
Until the queue has finished giving the change to somebody, the line says it has
not been given to anybody yet, and why. An entry from before the queue recorded
this names the development manager where the change was put on her list, and
otherwise says that who was given it is not recorded. `yoyo status` puts a `most recently left the queue:` line above them. A
change the queue's worker keeps stopping on stays listed, with its problem,
however long ago it left. A change reads as
landed only once the queue confirmed the landing on the target; one that is
approved or verified says so and says it has not landed. From the moment the
harness asks GitHub to merge its pull request, a change reads as merging, not
landed yet, including while GitHub holds the merge; it reads as landed once
GitHub reports the pull request merged and the target holds it. A merge GitHub
refuses is said as not made. Any other step whose outcome nothing has confirmed
yet, such as moving the local target, reads as uncertain. A queue
record that cannot be read is said, never left out. A product with no queue
record prints nothing and the dashboard shows no panel, so both read as they
did before queues existed.

Under each change the queue has not finished with, a `now:` line says what the
queue is doing with it and the time that step began, in your zone: waiting for
its candidate to be built, starting its checks, running a named check (check 2
of 4, say), waiting for or under its independent review, waiting to begin
landing, landing, waiting for GitHub to be ready to merge its pull request (with what
GitHub last said it waits on), waiting for GitHub to merge one whose merge it
holds, recording its landing, handed back, or passed over and the rule that chose another entry
first. A step tried again says which try it is on and why the last one was set
aside. The time is read off the queue's own records; where none records when a
step began, the line says so rather than guessing. The head of the queue,
waiting for its candidate, has waited since the change ahead of it left the
queue.

Where GitHub's required checks stand in for a candidate's full check, a
`GitHub's checks:` line under it keeps two waits apart: how long GitHub took,
from the candidate's push, to start the first of its required checks, and how
long they have run since, as of the queue's latest reading of them, with the
checks still running and those not started yet named. Once the candidate's own
checks and review are done, its `now:` line says it is waiting for GitHub to
start its required checks, since the push, or waiting for them to finish, since
the first began. The start time is the one GitHub gives a check once it is
running; a check still waiting in GitHub's queue for a machine counts as not
started.

A change whose step has run longer than `execution.merge_queue_step_overdue_after`
(two hours by default) is marked as a problem for the development manager to
move, under the step, naming what it waits on; so is a merge GitHub holds, or a candidate it is not ready to merge, whose
required checks have all ended with one not passing, failed or cancelled, which
GitHub will not make by itself however long the queue waits. The same problem
is on the attention line, in the problems list, and in the factory health check
the managers read, as a `merge-queue-overdue` entry. A change waiting behind the
head or passed over is not marked: the head is what holds it. A change handed
back has left the queue and is not marked either.

So is a change the queue's worker has stopped on the same way on three passes in
a row or more — the same change, the same reason, and no other pass between —
however long its step has run. Every pass already tries again, so the same stop
three times over is trying again having changed nothing. The line names the
change, its work item by title, the reason in the worker's words, and since when,
in your local time with the zone named; it is the development manager's to move,
by finding and clearing what stops it or handing the change back with
`yoyo queue hand-back`. It is yours instead only where the stop was the Git
remote refusing the harness's SSH key or login, or the forge refusing its token,
a credential only a person can give, and the line says so. An outage, a rate
limit, or a push refused for anything else is never yours this way. The first pass that ends any other way clears it.

## Landing through a merge queue

With `execution.merge_queue` on, an approved change does not land at the end of
its own run. The run passes its checks as it always does — the check on protected paths,
the configured checks, and an independent review — and then admits the change to
the merge queue of its target branch and ends. The run is recorded succeeded,
the item stays claimed, and the item's notes name the queue and the entry the
change waits in; the run holds no developer slot meanwhile, so the next item
starts beside it.

The queue then lands the change on its own, one entry at a time, in the
backlog's order: priority first, then placement, then approval time. It chooses
the next entry each time, by these rules, the first that applies deciding: an
entry already being checked or reviewed; then code brought up to date after a
conflict; then priority 0 code; then documents, each only once no
code approved before it is still waiting, so a document never takes the turn of
code already waiting; then other code by priority; then code whose priority
could not be read, oldest first. Within
priority 0 code, and within each other priority, an item the Lead Product
Manager placed first goes ahead, and the rest follow in the order they were
approved. How long a change has waited never puts it ahead of another. When the
last change the queue landed was a document and ordinary code is waiting,
documents are passed over for that one choice, so two documents never land in a
row while code waits. `yoyo status` and the dashboard show the waiting entries
in this order, each with its place, the rule that puts it there, its priority,
whether a placement put it ahead, and how long it has waited. Once a change has
waited 24 hours, the harness tells the Lead Product Manager once, naming the
change, its work item, its priority and its wait, so she can raise its priority,
place it first, or leave it. The full rules are in
[the merge queue design](../../designs/merge-queue-design.md#3-the-order-the-queue-takes-entries-in).

**A change that met a conflict goes first, and holds its files.** A conflict
counts the same whether the queue found it or the change's own run found it
before the change joined the queue. Either way:

- The change goes ahead of every other waiting change once it is up to date and
  in the queue. Where several have met one, the change whose latest conflict came
  first goes first.
- From the conflict until it lands, it holds the files it changed when it met the
  conflict: no other waiting change that touches one of them is taken. A hold
  lasts at most two hours for each conflict, counted through a restart. One
  change at a time holds a file, so a second one that shares it waits to hold.
- Once in the queue it is never itself held for another change.

Priority 0 code is never held. Neither is a change already being checked or
reviewed, one that the holding change's work item depends on, or one whose files
cannot be read. A document that met a conflict takes no such turn and holds
nothing. While an approved change is held, the queue's line in `yoyo status` and
on the dashboard names it by title and number, with the change it is held for,
the files they share, and the latest time the hold can end.

The queue builds a candidate — the target as it stands with the
change merged onto it — and lands that candidate only once the candidate itself
has passed the check on protected paths, the configured checks, and an independent
review: the run's own approval admitted the change and authorizes no landing.
The one exception is a candidate whose files are identical to the approved
head's, as happens when the target has not moved since the change was cut. That
review already read exactly those files, so the queue runs no new review session
and records the run's approval as the candidate's review, naming the run, the
head and the reviewer session; `yoyo status` and the dashboard say "no new
review was run, because the candidate's files are identical to …" beside the
entry. The candidate's configured checks still run. Just before it lands, the
queue reads both sets of files from Git again; if they differ then, the
candidate does not land on that approval, and it is built again and reviewed
itself, with nothing charged to the change. Any difference in the files, one
brought in from the target included, gets a full review, and so does a
resolution confined to the conflicting files, which no reviewer has seen, and a
candidate that carries several changes at once.
When it lands, the landing is recorded on the run and the item is settled exactly
as a run's own landing settles it — closed where the run's landing claim and its
approval discharge the item, put back otherwise — and the run's own pull request
is closed and its branch and the queue's candidate branch are deleted from the
remote.

**The next change is checked while the current one is.** Where a candidate lands
as exactly its own commit — a project that does not publish, whose target the
harness moves itself — the queue builds the next waiting change's candidate on
top of the current candidate, as if it lands, and runs its protected-path check,
checks and independent review beside the current one's. It checks at most one
change ahead. That candidate is a commit of its own with its own base and its
own evidence, and it lands only if, when the promotion takes its turn, the
target is exactly the commit it was built on. Where the change before it fails,
is withdrawn or handed back, or lands as any other commit, what was checked
ahead is thrown away and the change is built again on the target as it stands,
and nobody is charged for it. A project that publishes lands every candidate
through a pull request, which the forge lands as a merge commit of its own
rather than as the candidate, so nothing is checked ahead there and the queue
works one change at a time.

What can happen to a queued change instead:

- **The target moves under its candidate.** The candidate is built again on the
  moved target and verified from nothing. Nobody is charged for it. A
  candidate already pushed to GitHub is looked for on every pass and whenever
  the queue sees the target move: whether a person's merge or the harness's
  own moved the target, its pull request is returned to draft and any merging
  when ready is turned off before it is built again, and the record names the
  commit the target moved to. GitHub reading the pull request as conflicting
  because the target moved counts the same, rather than stopping the queue.
- **A check fails on the candidate and passes on the target.** The failure is
  the change's together with what the target did since it was written, so the
  first time this happens to a run the change is handed back to its own run for
  one attempt to catch up, as a change that no longer merges is: the run is put
  back to work by itself, the change is moved onto the target, the developer
  session that wrote it is given the failing check, its failing tests and the
  end of its output, and the change is checked and reviewed again and rejoins
  the queue by itself. The item is told, naming the failing check and tests,
  not blocked, and no repair attempt or fresh run is spent. A later failing
  check or review goes round the repair loop as any run's does, and a run with
  no repair attempts left stops for the development manager. The second time,
  or where the run cannot take the attempt, the change is handed back as
  before: the run records the failing check and blocks the item, saying why it
  got no attempt, and goes on the development manager's docket for the repair
  continuation, under the run's own repair budget.
- **A check fails on the candidate and on the target too.** The failure is the
  target's: the item a red landing files for that check is found or filed, the
  change is charged nothing, and it waits for the target to move while the
  changes behind it — the fix among them — go ahead. A required check GitHub
  runs counts as failing on the target too only where none of its failing
  tests is in a directory the change touches; one that is makes the failure the
  change's, and it is handed back in that pass.
- **The change will not merge onto the target.** Each time the target moves, the
  queue tries merging every waiting change onto it, without running any check,
  so this is found as soon as the queue sees the target move rather than when
  the change's turn comes; while a candidate is being checked it looks once a
  minute. A change that still merges keeps its place, untouched. For one that
  does not, the hand-back names the conflicting files. The first time
  this happens the change is handed back to its own run for the run's one
  attempt to catch up: the run is put back to work by itself, a new developer session reconciles the
  conflict on top of the target, and the
  change is checked again and rejoins the queue. A resolution that changes
  nothing outside the conflicting files, compared with Git's own merge of the
  approved head, rejoins with no review of its own: the queue's review of its
  candidate is its one review, and that reviewer is shown each conflict and how
  it was resolved. Any other resolution is reviewed before it rejoins. The item
  is told, not blocked, and no repair attempt or fresh run is spent.

  That attempt starts once the change holds its files, as described above. Until
  then it waits for the change that holds them, for a candidate on those files
  already being built, checked or reviewed, or for a waiting change on them that
  its work item depends on. The wait ends once its two hours of holding are used,
  holds no developer slot and no candidate, and spends nothing. `yoyo status`
  names the files, the changes waited for, and when its hold ends at the latest,
  read from
  `conflict_wait` on the run's record, which a restart goes on from; a wait that
  cannot be read ends and the attempt starts. When it ends, the change is
  first merged onto the target as it then stands: where it merges again, it goes
  back into the queue with the same approved head, no developer session starts,
  and the attempt is not used. Otherwise the attempt starts from that target, and
  if every developer slot is taken the next one to free is left for it ahead of
  fresh work.

  If the run already
  used that attempt, it is handed back as a replay conflict is, with the item
  saying why, so a repair moves it onto the target and asks its developer to
  reconcile it.
- **The candidate's reviewer asks for a repair.** The change is handed back to
  its run with every finding the reviewer wrote, which its repair is given
  whole. The run's record keeps the reviewer's summary and each finding whole:
  `yoyo status <item>` prints each one on lines of its own, and
  `yoyo status <item> --json` carries them under
  `failing_check.queue_review`. The item's note carries each finding whole, and
  where they do not all fit it says how many it left out and names that
  command; the reason the queue records for the hand-back is cut between
  words, never inside one, and ends saying where the whole review is. The
  development manager's list shows the queue reviewer's findings, not those of
  the review that approved the change before it was queued, and shortens a
  finding too long for it in the same way.
- **The candidate touches a protected path its item does not grant.** It is
  handed back before any check runs on it.
- **A person merges the candidate's pull request on GitHub.** The pull request
  is a draft until the harness marks it ready, in the same step as it asks for
  the merge, so this needs someone to mark it ready first or to merge it once
  the harness has. Either way the landing is confirmed as the harness's own is
  and recorded as merged by that person; where the harness had not marked it
  ready, a critical report also goes to the development manager naming the
  merge and who made it.
  [The configuration guide](../configuration/merge-queue-integration.md#integrating-through-a-merge-queue)
  says how the draft is kept.
- **GitHub is not ready to merge the candidate, or the forge drops or holds its
  merge, longer than `triage.stuck_merge_age` allows.** The harness asks GitHub
  to merge a candidate directly and only once GitHub is ready to, so the
  ordinary wait is for that, and the limit counts from when the candidate's
  pull request was opened. For a merge the forge holds it counts from when the
  harness asked for the merge. Either counts again from a request for a check
  GitHub had not started, and either happens only once the entry reaches the
  head of the queue, so waiting behind other entries never counts toward it. A
  merge the forge dropped is withdrawn without waiting for the limit. Where a
  merge is held it is withdrawn, and once the forge confirms that, or at once
  where none was asked for, the change is handed back to its run, kept. Where a
  check failed on the candidate, including on the merge commit GitHub's own merge
  queue dropped it for, the development manager decides what follows. Where no
  check was found failed, nothing about the change is in question, so the run
  keeps the item and is stopped at its promotion with its approval, its
  passed checks and its approved commit standing, and the harness takes it up
  again from that commit by itself in the next free developer slot, ahead of
  fresh work: the kept commit is admitted to the queue again, and its new
  candidate is checked and reviewed on the target as it then stands. No repair
  attempt and no fresh run is spent, and the scheduler starts no fresh run of
  the item meanwhile unless the development manager decides a re-run or the
  branch holding the change is gone, which leaves nothing to resume. The
  withdrawal says how long GitHub held the merge or would not make it, and how long the entry was
  in the queue before that.
- **The candidate's reviewer answers with no verdict that can be read.** The
  reply is read as a run's review reply is (see above), so a verdict with words
  around it is read. A reply with no readable verdict is recorded as one, and
  the reviewer is asked once more straight away, in its own session, told what
  was wrong with the reply; the queue does not stop for it. After two such
  replies on the same candidate the queue stops asking: the change is handed
  back to its run with that reason and the last reply's problem, kept for the
  development manager to decide on, no repair attempt is charged, and the
  entries behind it go on. The pass's account says it handed the entry back.
- **Something no single run can take up** — a run that no longer has the branch
  or the session a repair continues from — goes on the development manager's
  docket by itself.

**A target that requires the forge's own merge queue holds the change.** With
the switch on and a target branch whose protection lands changes only through
GitHub's merge queue — or whose protection cannot be read — nothing is admitted
and nothing is merged the old way. The run stops at its promotion with its
approval standing, the item is blocked naming the branch setting that holds it,
and one report is filed for the queue however many changes it holds. A change
already admitted waits with its candidate's checks and review kept. The harness takes the
held changes up by itself, in the order they were approved, at the first
reading that finds the requirement gone; it never changes the setting itself.

Turning the switch off admits nothing new and lets what is queued finish in the
queue it was admitted to; a change the queue was holding is then integrated the
way it is with the switch off. Moving a queued change between the harness's
queue and the forge's is `yoyo queue transfer`, which withdraws first and moves
nothing while that withdrawal is unconfirmed. A push of a candidate that ends
before the remote answers is looked at and asked for again by the next pass,
and one the remote refuses hands back only its own entry. A change whose run
will not take the hand-back is set aside with the reason, kept for the
development manager, and the entries behind it go on. An entry the queue
stopped on is taken up again with `yoyo queue retry` or handed back to its run
with `yoyo queue hand-back`, each with a reason; a hand-back of a change the
target already carries, merged by hand, ends the entry as landed and settles its
item instead. The development manager can also release the entry at the head of
a queue from her own conversation, handing it back, setting it aside without
writing to its run's record where it cannot be handed back, or, where its
approved commit is already on the target branch, recording it as landed outside
the queue; a change she set aside goes back in the queue, at the same approved
commit, with her `readmit` answer. An entry whose landing the queue recorded but
cannot finish can stop every pass without being the head; she sets it aside, or
records it as landed at a commit the target branch contains, wherever it stands,
and the next pass goes on.
`yoyo status` and the dashboard
show every queue and where each change in it stands.
[The configuration guide](../configuration/merge-queue-integration.md#integrating-through-a-merge-queue)
has the whole of it.
