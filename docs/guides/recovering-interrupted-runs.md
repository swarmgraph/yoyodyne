---
id: recovering-interrupted-runs
kind: guide
title: Recovering interrupted runs
covers:
    - internal/cli/reconcile.go
    - internal/cli/reconcileunread.go
    - internal/orchestrator/reconcile.go
    - internal/orchestrator/reconcilefinding.go
    - internal/orchestrator/reconcilewait.go
    - internal/orchestrator/docketredispatch.go
    - internal/orchestrator/docketsupersededruns.go
    - internal/orchestrator/docketnothingkept.go
    - internal/orchestrator/queuedchecks.go
    - internal/orchestrator/forgererun.go
    - internal/orchestrator/redtarget.go
    - internal/publish/checks.go
    - internal/publish/queuedchecks.go
    - internal/publish/queueremoval.go
    - internal/orchestrator/stuckmerge.go
    - internal/orchestrator/rearm.go
    - internal/orchestrator/carryrearm.go
    - internal/orchestrator/publication.go
checked_at: 02fe427230b9acc5bd1fce799ded243dfda546ca
built: built
parent: supervisor-passes
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-26T07:17:42.801094Z
    reason: The guide said reconcile's refresh asks the forge about every other publication. The code (unsettledPublication in internal/orchestrator/publication.go) skips a request waiting for a person to merge it, which the forge check reads instead. The sentence now says so and links the forge check, matching supervisor-passes.
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-26T07:17:42.801094Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 101, for document-101.1 under the automatic approval policy
---
# Recovering interrupted runs

Part of: overview > supervisor > supervisor-passes

This guide is for someone recovering after a process was killed in the middle of a run, or reading what `yoyo reconcile` did. It answers what `yoyo reconcile` settles and from where it can be run; which runs it leaves alone to be continued; how it records a settlement it could not make; how it retires a run whose item already merged; how a stopped run, a run that died before it started, and a dispatch that never became a run reach the development manager's list; how it finishes a run whose change reached the target branch or whose merge the forge has queued; how it reads a merge the forge still holds with its checks, and what it does about a red one; how the forge's account of a red check reaches the work item; how it withdraws a queued merge; what it does with a merge that waits past `triage.stuck_merge_age`; the three outcomes that leave a publication outstanding, and how each is settled later; how a publication nothing asked the forge to merge is decided and re-armed; and how it asks the forge again about every other publication. What it does next carries on in [clearing up after interrupted runs](clearing-up-after-interrupted-runs.md).


A process that is killed mid-run leaves durable state describing where it got
to. `yoyo reconcile` settles what it left behind, and then converges your local
state onto what the forge has:

```sh
./bin/yoyo reconcile --json
```

**Run it from wherever you are standing, the preserved worktree included.**
Recovery and inspection happen inside the worktree a failed run left behind,
and a project whose `.yoyodyne` is checked in gives that worktree a copy of the
configuration — so every verb here, run from inside it, used to resolve the
repository to the worktree itself, a directory under `execution.worktree_root`,
and refuse with `repository and worktree roots must not contain one another`
(reported twice before it was fixed). Now `yoyo
reconcile`, `yoyo cost`, `yoyo directive`, `yoyo pause`, `yoyo resume`, `yoyo
run`, `yoyo review`, and `yoyo chat` run from inside a worktree the harness
manages address the checkout that worktree was added from — the primary
checkout, which is what every one of them means by "the repository" — exactly
as they do run from that checkout; `yoyo status` and `yoyo reports` never
built the manager that refused and were never caught by it. The one thing
still refused is a repository that sits under the worktree root and is not a
worktree of a checkout outside it, and that refusal says what to do: run
`yoyo` from the checkout the worktrees were added from, or point
`execution.worktree_root` outside the repository.
`TestVerbsRunFromInsideAManagedWorktree` in `internal/cli` drives the verbs
from a worktree it creates, and [the configuration
guide](configuration/finding-the-configuration.md#discovery) says how the resolution is made.

It compares the recorded run against the repository and Beads, and then finishes
the run's own remaining step or records what still needs doing on that item.
A run in flight that the development manager has answered through
[`run.recover`](conversation/program-managers.md#carrying-out-a-recovery-decision-on-one-run) —
one carrying her unresolved hold, or her request to continue it that no session
has taken up yet — is left alone as resumable however long it has sat still,
and the claim audit leaves its claim alone too: the hold names who moves next,
and the request is taken up by a watching session's next pull. A run parked
because the tracker did not answer a read is left alone in the same way: a
watching session takes it up again at its next pull, reading the tracker first,
so it is continued once the tracker answers rather than ended for having sat
still.
A settlement refused for one item, including a remote branch deletion or an
unreadable forge answer, leaves a finding on that item's run record and notes.
The finding names the refusal, the remedy, and who moves it: the harness retries
the settlement, and the development manager decides what to preserve when a
moved remote branch carries work outside its target. Reconcile finishes the rest
of the pass and reports each item's settlement or remaining finding; these
findings alone do not make the command or the supervisor's maintenance pass
fail. A failure to discover the pass's state still fails the command. Repeating
the same refusal retries the settlement without adding another finding note;
an undelivered note is retried too. Every pass revisits saved findings under
their run's lease, including publications and checkouts whose settlement has
finished and that no operation sweep selects any more. A completed settlement
whose finding note or clearing save is refused remains recorded for retry;
attention names that delivery or clearing obligation rather than a settlement
still refused. The item is checked for a note already delivered before another
is appended. If a branch was removed elsewhere, the next sweep confirms its
absence and clears the saved refusal under the run's lease.

**A run whose item already merged is retired before it is continued.** When
the item is closed and another run has a later, settled publication with its
merge confirmed into the same target, reconcile records that merge and the run
it supersedes on the old run and on the item. Publication order comes from the
forge's pull request numbers, and the confirming request must have a higher
number than the old run's own request. Progress recorded afterwards on an older
run does not make its request newer or hide the confirmed merge. For a run
without a request, the confirming run must have completed after it began;
completion before or at its start does not authorize retirement. The old run ends cancelled,
releasing its developer slot, integration reservation, and the files it held
for scheduling. Its branch,
worktree, developer session, publication record, and execution history are kept;
retirement does not reopen the item or replay its change. This check also runs
before withdrawing a queued merge to update its head, before selecting an
already waiting update, and again when the pipeline takes up the selected run,
so a merge confirmed between selection and execution ends the old work too.
Later passes announce nothing more. A retirement note that could not be
delivered, or whose delivery marker could not be saved, is retried from the run
record without appending the same note twice.

Closed status alone proves no merge. A closed item with no confirmed later
publication keeps its run and leaves a finding for the development manager; a
later publication still being settled keeps the run for the harness to retry.
An explicitly reopened item follows the existing continuation rules. Update
and expired provider-wait refusals, like other settlement findings, name their
next mover and do not fail the reconcile command or the maintenance pass or
stop other items being settled. Retirement ends any recorded wait, keeping its
account in the retirement history rather than promising another continuation.

A run it settled into an ending that is not success is reported twice over: what the sweep did with it,
and — in the same words `yoyo status` uses — what became of the run and what
remains of its change. Those are different facts, and only the second answers
whether your work is still there. A run whose work landed says only what the
sweep did, because a successful run removes its branch and worktree on purpose
and there is nothing preserved to report. It also builds the triage
docket on the way past, so a run it stopped and a publication the forge quietly
never merged reach the development manager rather than waiting for somebody to
go looking. A run that died holding its change — a push the remote refused, a
backend that broke mid-attempt — is docketed too, but by the run itself as it
ends rather than by this sweep: the sweep re-derives blockers from the whole
recorded history, and every terminal failed run with a surviving branch has the
shape of a death, so re-deriving those would put months of settled work on the
docket at once. A death from before this existed is therefore not on the docket
and will not appear on one. **A run that died before it claimed its item** — a
dispatch the tracker refused, anything that failed before the first thing a run
changes outside itself — is docketed the same way and for the same reason, as a
*run that died before it started*. It is the one failure that leaves nothing at
all: no blocker on the item, because the item was never taken, and no branch,
because no worktree was cut. Every other rule here reads that as nothing having
happened, which is exactly how one item was dispatched twenty-nine times in
twenty hours with no surface saying a word. Its entry names the run and the item
it tried to claim, says the item is untouched, and carries the failure. Like the
death above it is recorded where it happens and never re-derived by the sweep,
so a pre-claim death from before this existed is not on the docket either.
**A dispatch that failed before any run was reserved** is one layer earlier
still, and is docketed as an *attempt that never became a run* by the
[watching session](work/decisions-and-watching.md#watching-instead-of-draining) that made it. There is no run
to name — nothing wrote a record, which is why nothing else could ever find it —
so the entry carries what the record would have: the item, why the scheduler
selected it, what stopped the dispatch, and that the session will not try it
again until the item changes. It is keyed to the item and the failure rather
than to a run, so the same dead dispatch is one entry however many sessions meet
it. Once its item is dispatched again and a run is recorded for it, the next
build of the docket — the sweep's or a conversation's — closes the attempt with a
note naming that run, so it is not put to the development manager again; an
attempt whose item has not been dispatched since stays. **A stopped run whose
record carries no reason for stopping** — no blocker on its item, no failure the
harness classified, no check time limit, and, for a document publication, no
account of why its document stopped — is still put on the development
manager's list, with its entry saying in plain words that no reason was
recorded and what the run's record does say about how it ended; the sweep names
each one (`unrecorded` in `--json`). A run whose entry cannot be written at
all is named with why (`not_docketed` in `--json`) and the sweep carries on:
like a run it could not settle, it is about that one run, so it does not fail
the command or the maintenance pass. **The sweep also closes the entries of closed items**: every entry still
standing for an item the tracker holds as closed or retired is closed with it,
with the reason, and the sweep says how many (`closed_with_item` in `--json`).
It also puts back on the development manager's list every stopped run whose
standing wait names its own item's parent or an item above it, which cannot
close while that item is open, so the wait could never end, and every one whose
wait names any other item that still has open child items, which closes only
once that whole area of work is done; the entry carries her earlier reasoning
and why the wait does not end on the work it meant, and the sweep says how many
(`never_ending_waits` in `--json`). A new wait of either shape is refused when
she records it. Where bd will not lift its default limit on the listing of closed work, the
items the listing does show closed are closed as usual, the standing entries'
items it left out are read one at a time, and the sweep says the listing was
cut (`listing_cut` in `--json`) rather than failing; the development manager's
list reads which entries are on closed work the same way, and an item that
could not be read either is listed with that said rather than taken for open
or closed.
It also tells the item of each escalation to you that has ended — the item
parked, retired, or closed, the escalated run's branch and worktree both
gone, or the escalation giving no reason from your closed list, which puts the
stoppage back on the development manager's docket — once, and records the
ending on the run (`escalations_ended` in
`--json`; see [where a finding that needs your hand
goes](steps-only-you-can-take.md#where-a-finding-that-needs-your-hand-goes)).
An unfinished publication's entry is the exception and stays, because an item
closes on integration while its merge can still be dropped or stuck at the
forge.
The places that close an item close its entries as they do; this is what
catches the rest ([an entry closes with its
item](conversation/deciding-stopped-work.md#deciding-what-becomes-of-stopped-work)). A run
whose work reached
the target branch is completed — its item closed where the run's landing
discharged it, put back in the backlog parked or waiting where it did not — and
its worktree and branch removed, including when
the run died before it could record the promotion. A run stopped anywhere
earlier becomes a durable blocker naming the branch and worktree that were
preserved. A run that finished with its merge queued at the forge is settled
here too: reconcile asks the forge and, once the merge has landed, finishes the
publication — merge commit recorded and your local target branch caught up onto
the remote target, which carries the forge's merge and whatever landed after it
— and settles the work item, which the run
deliberately left open because a queued merge is a
publication nothing has confirmed. On a target the forge protects, the run
moved nothing locally, so it also left its branch and worktree exactly where
they were: nothing proves the change is on the target until the forge's merge
is confirmed, and the kept branch is what a head that falls behind is brought
up to date from, below. They are removed by the settlement that confirms the
merge and by nothing earlier, and a blocker written while they stand names them
as preserved. The run's notes on such a target say the change is to land on the
target by the forge's merge and that the local target is not moved until then —
never that it is integrated into the local branch. Where it goes is what the run's own landing
says: closed where the landing discharged the item, back in the backlog parked
or waiting where it did not. Settling a merge
is complete on its own that way rather than leaning on the sweep below, so a
checkout is never left behind by which command somebody happened to run.
The branch the merge consumed is deleted **after** the item is settled, and its
removal cannot hold the settlement up: it is hygiene on the forge rather than
part of the publication, so a connection that drops at that last step leaves a
dead branch and a settled item rather than an item that reads as unfinished
work. It
is asked again on the recoverable-failure backoff before it gives up, and what
it leaves if it does is recorded below.

**A merge the forge still holds is read with its checks.** "Queued" says the
forge will merge the request once the base branch's requirements are met, and
nothing about whether they ever will be: pull request 609 sat queued for 33
hours against a red build, and 713 sat 31 commits behind main failing two tests
its change never touched while the development manager waited on it because the
record said the merge was queued. So every sweep that finds a merge still queued
also asks the forge for the head's checks — which failed, the files each failing
check's annotations name, and how many commits the target has that the head
does not — writes that onto the run's publication record, and decides on it.
A request the forge's merge queue has taken counts as a merge the forge still
holds: the queue consumes the request's auto-merge as it takes it, and the
request stays open until the queue lands it, so the harness asks the forge
whether the request is in the queue before it reads an open request with no
auto-merge as dropped, and a forge that does not answer that leaves the merge
queued for the next sweep. The morning after main gained a merge
queue, pull requests 832 and 834 were each handed to a person as dropped while
the queue was landing them.

- **Checks passing, or still running.** The merge stays queued, and the reading
  goes with it everywhere the merge is named: the sweep's line, the
  publication's entry on `yoyo status`'s fourth line — under `Waiting on the
  forge`, since a queued merge is the forge's to land — and the docket entry once the request has
  sat past `triage.stuck_merge_age`.
- **A head behind its target whose failing checks name no file the change
  touches.** The failure is one the change met on a target that has moved on,
  not one it brought, so the harness does what a promotion that lost its race
  does. The sweep withdraws the queued merge first — a merge left armed would
  land the rewritten head the moment its checks passed, before any reviewer
  saw it — tells the item, and puts the run back at its promotion (an
  integration resumption of cause `queued-head-behind`). The sweep's last step
  hosts it, beside the usage-limit continuations: the promotion finds the target
  moved, replays the change onto it, runs the checks again, gets a fresh
  independent review, and queues the merge again. That is a lost race, and like
  every lost race it is never handed back for being one: the replay's own checks
  charge `execution.integration_retries_before_reconciliation` if the replayed
  change stops on the change. Only a run that cannot be replayed at all is
  handed back. `yoyo reconcile
  --json` carries what each came to under `updates`. Where the moment is wrong
  rather than the run — intake held, every developer slot taken, or a pass that
  hosts no runs, such as the settle a conversation makes — the merge is left
  queued with the checks beside it and the reason, for the next `yoyo reconcile`,
  until it has waited past `triage.stuck_merge_age` (below).
- **A job the forge ended itself.** A check the forge reports as cancelled,
  timed out, or never started (`startup_failure`), whose only annotation is the
  forge's own on `.github` or that has none, was ended before any step decided
  anything, so before anything is decided on it the sweep asks the forge to run
  that job again on the same head
  (`POST /repos/{owner}/{repo}/actions/jobs/{id}/rerun`) and leaves the merge
  queued. A re-run that passes is the forge landing the merge. Each head gets at
  most two re-runs, counted on the publication's check reading with the check
  runs sent back; the forge gives a re-run a check run of its own, so a sweep
  that reads the old one again before the re-run has started spends nothing. A
  job ended again after both re-runs, or one the forge will not run again (a
  check no Actions job ran, or a `gh` token without the right to re-run jobs),
  is handed back as below, saying the forge ended it. A job waiting on a
  person's approval is not re-run. Neither is a step that failed: GitHub files
  "Process completed with exit code 2" on `.github` too, and that is what a
  genuine red test looks like, so a failed step annotated only there is not
  re-run. It names no file the change touches, so on a head level with its
  target it is confirmed as the target's failure or found to be the change's,
  and filed and waited on or handed back, as the next bullet says, with the forge's account of the job carried on the filed item; on a
  head behind its target it is brought up to date as the bullet above says.
- **A head level with its target whose failing checks name no file the change
  touches.** Nothing but the change differs from the target, so bringing the
  head up to date would change nothing, and the failure is the target's own — a
  required check red on main itself, or flaky there, which every merge queued
  behind this one meets too. **It is filed as the target's only once the harness
  has confirmed it is.** A check that names no file can still be the change's:
  a test runner that reports failures per package annotates nothing, and once
  pull request 907 failed the build on a test in a package its own
  change added, was filed as main's failure, and had its approved merge
  withdrawn while `make test` passed on main. So before filing,
  the harness asks the forge how the same check ended on the commit the target
  branch points at. Red there too, it is the target's. Passing there, it is the
  change's. Where the forge cannot say — the read fails, or the check has not
  run or not finished on the target's head — the harness reads the check's
  annotations and the last 400 lines of its job's log, and counts any file the
  change adds or modifies, or the directory one sits in, named there as the
  change's; a directory at the top of the repository counts only where it is
  named as part of a path. A failure that is the change's is handed back to be
  repaired exactly as the **Anything else red** bullet below says, with the
  reason naming what made it the change's, and nothing is filed against the
  target. The filed item says in its notes how the check was confirmed: red on
  the target's own head, or not confirmed there with nothing of the change in
  its log. Once confirmed, it is filed as the target's, exactly as a
  [red landing](checks-and-review-limits.md#what-a-check-stage-may-cost-and-where-the-whole-suite-runs) is:
  one bug at priority 0 per target branch and failing check, naming the branch,
  the head, the check, and the run and item that met it, under the goal the item
  served, with the forge's account of the check (below) in the item's notes.
  A later request meeting the same check while that item is open finds it by
  the `Red forge check: <check> on <branch>` line in its notes and is noted on
  it rather than filing again. The queued merge is withdrawn, the
  work item is told and made to wait on the filed item in the tracker, and the
  publication is recorded as waiting on it (`target_red` on the pull request)
  with **the harness as the one to move**. Nothing is handed to a person: no
  blocker, no dropped merge, and no decision on the development manager's
  docket. The docket entry says `Waiting on the target` with the check and the
  item and names the harness as next mover; `yoyo status` carries it under
  `Waiting on the harness`, saying the request waits on the target's red check
  and naming the item; and the channel is told once, as a warning, naming both.
  A filing the tracker refuses leaves the merge queued, writes nothing, and the
  next sweep tries again. **What ends the wait is the harness's too.** Once
  every item it waits on is closed, `yoyo reconcile` reads the head's checks
  again: a head the fix left behind the target is brought up to date from the
  kept branch, checked, reviewed, and queued again, exactly as a queued head
  behind its target is; a head still level and failing the same way is filed
  again, since the items closed with the check still red; and a head still level
  whose checks now pass is armed again by a watching `yoyo work` session's
  re-arm carry-out at its next pull, with nobody deciding anything and no re-arm
  spent. `yoyo reconcile` says what each waiting publication came to on every
  pass, and `--json` carries it under `red_targets`. Until that arming, `yoyo triage rearm` refuses the publication while an
  item it waits on is open, naming the item. A head still level whose only
  failures are jobs the forge ended itself is neither of those: the jobs are
  run again on the same head, at most twice, with the wait standing meanwhile,
  and a job ended again past that, or one the forge will not run again, is
  handed back as below, saying the forge ended it. Until a red forge
  check could be filed as the target's own failure, this case was handed back
  like the one below, and once a red adoption check on main made pull
  request 863 a hand step.
- **Anything else red** — a failing check whose annotations name a file the
  change touches, or a check on a level head found to be the change's as the
  bullet above says — is handed back for repair. The harness withdraws the
  queued merge and records a failing check on the run, naming the forge check,
  the checked commit, its conclusion, annotations, and the captured job log
  where available. It keeps the branch, worktree and developer session, but
  clears the promotion and review credit. The docket says a repair is the way
  on and offers no re-arm of the unchanged red revision. A repair the
  development manager grants is carried out by `yoyo triage repair` on that
  same change and session, under the existing repair budget; fresh configured
  checks and independent review must pass before it is published again.
  This failure is recorded even if the forge already dropped the merge and
  the run cannot replay its head. On a level head, a check passing on the target
  or a job log naming changed files or their directories attributes the failure
  before replay eligibility is considered, even without annotations naming
  those files: replay limits or missing artifacts never
  authorize re-arming the red revision. If the developer session or preserved
  change cannot be recovered, the repair refusal and docket name a re-run
  decided by the development manager, through `yoyo triage rerun`, as the
  supported alternative. A change already promoted locally keeps that
  promotion as cleanup history with the failing check, without current
  promotion or review credit. When a repair continues its preserved change,
  the old promotion and failing check stay in the continuation's history;
  the repaired change must earn its own checks, review and cleanup evidence.
  An older stopped run that kept its failing forge checks only on the
  publication cannot supply this repair input: the repair refusal names a
  development-manager-decided re-run, carried out by `yoyo triage rerun`, as
  the supported alternative.
  Other red merges keep the dropped-merge recovery below: a head level with
  its target where nothing is wired to file the target's failure, or a head
  that fell behind and cannot be replayed because it was promoted onto the
  local target first or its worktree or branch is gone.

**The forge's account of a red check is carried onto the item.** Whenever the
sweep withdraws a queued merge over a failing check, or hands one back — to
bring its head up to date, to wait on the target's red check, or to a person —
the note it writes on the work item carries, for each failing check, what the
forge says of it, read under the harness's own forge access: the check's name
and how the forge ended it, the commit it ran on, the forge's own annotations
(file, line, level, and message), the name of the job and of the step in it
that failed, the end of that step's output — the lines the forge stamped
between the step's start and end, with the stamps taken off, ending at the last
error the log marks rather than at the clean-up steps after it, and at most six
kilobytes, saying so where earlier lines were left out — and a link to the
job's log. The bound is on bytes rather than lines because a test runner can
print its failure well above the line the step failed on, with a line per
passing package below it. Where the forge cannot say which step failed, the
item says why and carries the end of the whole job's log instead. The item filed for a
check red on the target carries the same account, and a change the forge's
checks fail is handed to the development manager with it, as the failing
check's output on the stopped run. A developer run does not
reach the forge at all — its sandbox refuses `github.com` and `api.github.com` —
so this record is what a run given the item works from, and nothing on the item
asks it to fetch anything; the hand-back once said the
forge's log would say why, and then the two logs behind pull requests
863 and 866 had to be read by a person. Where the forge will not let the
harness's token read a job's log, or run a job again, the item says so in the
forge's words and names granting that access as the operator's: reading a log
needs the token to read the repository's Actions, and a re-run needs it to
write them. A log the forge no longer holds, or a check no Actions job ran, is
said as that instead. The link and the annotations are kept on the run's record
beside the reading, as `url` and `annotations` on each failing check.

**Withdrawing a queued merge takes the request out of the merge queue too.**
Turning the request's auto-merge off is not enough on a target with a merge
queue: the queue consumes the auto-merge as it takes the request, so a request
already in the queue stays there with nothing armed, and the queue could land
the head the harness withdrew it to rewrite — the queue usually drops a request
whose checks go red itself, and "usually" is the hole. So the withdrawal turns
the auto-merge off first, so that nothing can put the request back, and then
asks the forge whether the queue holds it and, where it does, takes it out
(`dequeuePullRequest`). A forge with no merge queue answers that nothing is
queued, and there is nothing more to do. A withdrawal whose dequeue the forge
refuses, or that cannot learn whether the queue holds the request, is refused
rather than reported done: nothing is written, the merge stays recorded as
queued, and the next sweep asks again, so the harness never rewrites or hands
back a head the queue may still land.

A merge the forge has stopped holding is read the same way before it is handed
to anybody. Where the change landed through its pull request, the request is
still open, and its head is behind the target with no failing check naming a
file the change touches, the drop is the race a replay answers: the sweep puts
the run back at its promotion exactly as above — with nothing to withdraw — and
the change is brought up to date from the kept branch, checked, reviewed, and
queued again. Where its head is level with the target and failing only checks
that name no file the change touches, the drop is the target's red check once
the harness has confirmed it as above, and is filed and waited on exactly as
above, with nothing to withdraw; one found to be the change's is handed back. A drop is
handed back, to the development manager's docket, only when the change cannot
be replayed: a local promotion, a run whose branch, worktree, approval, or
sessions are gone, a request the forge closed, a head level with its target
failing some other way, or checks failing on the change itself. A reading of
the checks the forge could not give records the unread state and its error on
the publication and leaves the merge's disposition as it stands for the next
sweep.

A check that annotates no file says nothing by its annotations about whose
failure it is: a head behind its target failing only such checks is brought up
to date, and if it still fails once level with its target it is confirmed as
above — against the target's own head, or its log — and filed as the target's
failure and waited on, or handed back as the change's. A reading the forge could not give leaves the merge queued and records its
check state as unread, with the error and when the reading was attempted, on
the publication (`read_error` under `checks` in the run record). A check state
nobody read is not a red one, and an earlier reading is not reported as the
current state. The publication appears under `Waiting on the harness` on
`yoyo status`, saying `checks unread` with the error and naming the next
`yoyo reconcile` sweep as what reads the checks again. Nothing about a failed
read asks the operator to decide anything. A later successful reading replaces
the unread state; a merge nobody has attempted to read the checks of yet is
docketed saying exactly that rather than as approved and queued with nothing
beside it.

**A merge that waits past `triage.stuck_merge_age` is handed on.** However it
is waiting — held by the forge with checks that are not red, or dropped behind
its target with the update waiting for a free slot, held intake, or a sweep that
hosts runs — a merge that has not landed `triage.stuck_merge_age` (`2h` unless
configured) after it was queued is not left saying "queued". The wait is
measured from when the merge was last queued (`queued_at` under `pull_request`
in the run record): the run queuing it, a re-arm, or a sweep finding it queued;
a record from before that field existed is measured from the run's end. The
exception is a change kept from being brought up to date because its item is
outside [the epics you named](epic-mode/which-epics-the-factory-works-on.md#which-epics-the-factory-works-on), which stays as
it is however long it waits. The
sweep asks the forge for the request's merge state and the queue events on its
timeline, withdraws a merge the forge still holds so nothing lands meanwhile,
and settles the run as a dropped merge: recorded as not merged, its branch and
worktree kept, and the item blocked with a line that says how long it waited,
what the forge's merge state means in words — a conflict with the target, a
target that moved ahead, a check that has not passed, an unmet protection rule,
a draft, or nothing reported — what would let it land, and the forge's own
account. The run goes on the development manager's docket of stopped runs.
A repair she decides there brings the kept change up to date: the run is put
back at its merge, the change is brought up to date with the target from its
kept branch, checked and reviewed again, and its merge queued again, with a
conflict handed to the developer under the repair's grant and no attempt
counted otherwise. A re-arm repeats the same merge, which helps only where the
forge's reason has passed, and a re-run builds the change again from the
target. Where what holds it is something
only somebody with access to the repository on GitHub can clear — an approving
review a protection rule requires, or a draft to mark ready — the line names
that step exactly, so she can pass it on as it stands. Where the change cannot
be brought up to date from the run — a local promotion, a closed pull request,
or a branch, worktree, approval or developer session gone — the line says so
and names the re-run, and a repair decided on it is refused once, on the item,
with cause `merge-dropped` ([run stops](run-stops/causes-and-refusals.md)). A sweep that cannot read the forge's state for the request at all
decides nothing: the merge stays queued and the failed read is reported for the
run. A merge that lands before the limit is settled exactly as before.

Three settle-path outcomes leave a publication outstanding, each
with its own line on the work item. A merge the forge **dropped**, where the
change cannot be replayed onto its target, is the
first: something the base branch required went unmet, the harness does not
merge past a requirement, and nothing about that publication is confirmed — so
the item is handed back to you with a blocker rather than closed as integrated,
which is also what puts it where a bounded re-arm of the dropped merge can be
decided, unless the harness withdrew it over the change's own failing check:
that is the repair handback above. A re-arm is once per publication, carried
out by `yoyo triage rearm`, after which a
further drop of the same publication is recorded as an escalation rather than
re-armed again. A run whose merge was dropped is not recorded as merged: the
pull request, the method it is merged by and its target branch stay on the run
as an unfinished merge, which the development manager's docket lists, a re-arm
she decides repeats, and finishing the merge through `run.recover` names as
unfinished rather than refusing as already promoted. A re-arm decided and then
set aside before the harness made it — by a wait, say — can be decided again
without counting as a second re-arm, because no second request is made. The
drop is written onto the run before the tracker is asked anything, so a sweep
whose tracker reads time out leaves the unfinished merge on file and on the
docket, and the next sweep tells the item from the run's record without asking
the forge again. The moment the drop is found out is recorded on the run as well,
so it is announced in the item's thread as a `warning` rather than waiting for
the next person who runs a status command — and until the publication is
settled, it is counted in the [heartbeat](reporting/README.md) as a promotion awaiting
the forge. Where the forge removed the request from its merge queue, the drop
also names the checks GitHub's merge queue ran. The queue does not check the
pull request's own head: it merges the head onto the target, as a commit of
its own on a `gh-readonly-queue/` branch, and runs the checks there, so a head
whose own checks all pass can still be removed for failed checks. The sweep
finds that commit from the newest of the queue's last 100 workflow runs made
for the request, and reads every check on it. Each check that failed is
named, with how the forge ended it, on the blocker and so on the development
manager's docket. The forge's account of each failing check — the job and step
that failed, and the end of that step's output with secrets removed — goes in
the item's notes and on the run's record (`queued_checks` under `merge_drop`).
In that case the drop does not repeat the head's own passing checks. Where the
queue's checks cannot be read, or no merge the queue built is found, the drop
says so and says that the checks it does show are the pull request's own. A
merge that **landed but could not be confirmed** is the second: the forge
performed it, and the steps that confirm it — verifying the remote carries the
promotion and recording the merge commit — failed,
so the record honestly says the publication is not settled even though the
merge is real. That is a local promotion, whose change is already on your
local target. A landing through the pull request on a protected target is not
settled that way: until the remote target is read and found to carry the
reviewed commit the run is not recorded as merged, so it stays at its merge
with the forge's state on its record, and the next sweep asks and reads again.
In those two, your local branch is deliberately left where it is
rather than moved on a publication nothing verified. A **merged branch that
could not be deleted** is the third, and is the mildest: the item is already
settled — closed, or back in the backlog, as its landing said — and your local
branch already caught up, and what is left is a branch on the forge. It says so
in a second line on the item naming the branch, followed by a settlement finding
with the remedy and who moves it. A remote branch at the recorded
published commit is removed as before. If the branch has moved, reconcile reads
the remote target and checks whether it contains the moved tip. A tip already
in that target is left alone and the publication settles with nothing
outstanding. A tip outside the target keeps the deletion refusal as a finding
on that item: preserve the extra work before removing the leftover branch, then
reconcile clears the outstanding publication. Neither case fails the rest of
the maintenance pass.

All three are on that docket, and all three hold their item out of the pull for
as long as they stand — which is the point: the change is already reviewed and
either on your local target branch (a target the forge does not protect, where
the local branch is the authoritative one) or on its kept branch and pull
request (a protected target, whose local branch was never moved), so an item
whose only outstanding state is a publication is not implementable work and a
run started against one can only rediscover that. What holds it says which of
the three it is, because they are not the same thing to act on: a confirmed
merge means nothing at all is left to do about the work, and a merge the forge
never made means the merge itself is still to be decided. Neither ever claims
the other, and where a run also left a branch behind, an unconfirmed merge reads
as that branch — the thing somebody can still act on — rather than as its
publication. A catch-up the
settle could not make is none of these: it is ordinary, the run settles, and the
convergence sweep below finishes it on the next pass. Other reports on this page
still reach you when the evidence demands it — a preserved blocker, a diverged
remote, a catch-up that could not finish — but none of them asks reconcile to
exercise judgement: it reports and leaves the decision where it belongs.
Settling never invokes a provider either: a lost process handle is not a
reason to start a second developer for an item. The provider invocations the
sweep makes are the last thing it does, and none of them starts a second
developer: a run
[paused on a usage limit](waiting-out-a-provider-or-network.md#waiting-out-a-provider-usage-limit) whose process
exited on the in-process bound is continued by the sweep itself once its
deadline has passed, in the run's own worktree and developer session, which is
the same run's own attempt reissued rather than a new one; and a queued merge
the settlement put back at its promotion to bring its head up to date is
carried through its replay, its checks, and its review by the same run.

**A publication nothing asked the forge to merge is decided, not merged by
hand.** A promoted, approved run whose record holds its pull request with no
merge queued, none dropped, and no account of anything going wrong is a merge
nobody made — every merge a run asks for leaves one of those marks, whichever
way the forge answers. That state was once named as the
operator's, and its only exit was a person merging the request on the forge.
Now it is put on the development manager's docket the moment it is recorded,
rather than after `triage.stuck_merge_age`, since nothing is waiting on the
forge and no amount of time changes it, and she decides it one of two ways:

- **A re-arm**, which the harness carries out as the merge request the run's
  own merge would have made — the same method, pinned to the promoted commit,
  after the same pre-merge check on the remote target, under the target
  branch's promotion lease — and records as a queued merge, which the next
  sweep settles like any other. It spends the publication's one re-arm, so a
  later drop of the same request is an escalation. It is refused, naming the
  check that refused it and spending nothing, where the request's head is behind its target, a
  check on its head is failing, the forge's merge state names something only a
  person can supply, or the checks could not be read.
- **A re-run**, which hands the change back for a fresh run, started from the
  change on its branch where that branch is still there. Once it is carried out, the prior run's record marks its publication
  handed back (`handed_back` on the pull request), and from then on nothing
  names it: it is not docketed again, on its age or otherwise, `yoyo status`'s
  fourth line drops it from under `Waiting on the development manager`, and the heartbeat stops counting it as awaiting the
  forge. The old request stays open on the forge until the fresh run lands,
  and nothing reads it as work meanwhile; once the fresh run has integrated,
  the re-run closes it with a comment naming the vehicle, as the convergence
  sweep below does for every superseded publication.

A request the forge has closed unmerged is docketed the same way, with nothing
left to arm: a re-run is the one decision offered for it, and the watch never
arms it.

Neither waits on anybody typing a verb. A watching `yoyo work` session carries
the re-arm out itself on its next pull — outside the developer slots, since it
is one merge request rather than a run, and not while the operator's pause or
the intake hold stands — and fires the re-run as it fires any other. A refused
arming is written onto the item's triage record naming what refused it, and the
publication's docket entry comes back onto the development manager's docket
carrying it, ahead of the rest, even though her re-arm decision had settled that
entry. A temporary refusal is attempted again only once it has cooled, and a
later arming that goes through takes it back off. A permanent refusal is delivered
once as a new stoppage and is not retried until she changes the decision. `yoyo triage rearm <run-id>` makes
the request now rather than at the next pull, for a merge the forge dropped as
for one nothing ever asked for.

**A re-arm the harness cannot make is refused, not skipped.** A re-arm
decided about a run whose record cannot describe the merge — most often a run
that stopped before it promoted, such as one refused at a
[diverged target](git-maintenance-and-a-diverged-target.md#unwedging-a-target-branch-that-diverged-from-the-forge) —
is attempted at the next pull like any other. It is refused with the reason,
which names the re-run or an escalation as the decision that applies. This is
a permanent refusal: no later pull retries it until she records a new decision.
A re-arm never brings a
head up to date: it makes the merge request the reviewer's verdict authorized,
on the head that verdict saw. A head behind its target, or in conflict with it,
is refused, and the fallback is a re-run. The watch once passed
this case over without a word, and it hid every re-arm refusal from the
docket. That is how two re-arm decisions sat unexplained for a
day. [The account](../history/diagnoses/yoyodyne-edi-rearms-never-carried-out.md) covers
both.

**None of the three stands forever.** Every sweep asks the remote again about
each publication the record says is merged and unfinished, and finishes the ones
the remote now confirms — the promoted commit on the remote target, unrewritten.
The merge commit recorded is the one the forge names for the request where it is
the merge of that promotion, or otherwise the one the sweep finds in the remote
history with the promoted commit as a parent; the forge's record never decides
the confirmation. Finishing is
the settle path's own work in the settle path's order: the merge commit recorded,
your local branch caught up, the item settled by its own landing where the drop
had handed it back, the consumed branch deleted, and the docket entry closed as
`settled` by the harness — so the hold, the heartbeat's count, and the
`Publication outstanding` line on the item all clear together, and the item gets
one note saying what was settled and which line it replaces. That is the lever
behind the sentence in [how work flows](work/choosing-the-work.md#what-holds-an-item-whose-run-stopped)
that a hold lifts by the publication being settled, which once
had nothing behind it. A publication the remote still refuses stays exactly
where it was — the publication record keeps the account the run wrote, which
is the line on the item. Its settlement finding records what the remote refuses
now and the next move; the same finding is delivered to the item once, rather
than announced as new on every pass. The sweep still reports what remains on
each pass, and continues settling the other items. Once publication settlement
succeeds, its saved finding is revisited independently of publication selection:
failed finding delivery or a failed clearing save is retried under the run's
lease, without keeping the publication outstanding or delivering the note twice.
The eight held requests PR
497 merged are
the case this was built on: confirmation then required the remote tip to carry
exactly the promotion's content, which only the last merge of a batch does, so
all eight settled as unconfirmed and stayed that way until this could re-ask.

Every other publication is re-asked about on the same sweep, before that. A run
that ended without its publication settled — one that failed before it
integrated anything, or one whose request the forge merged after the harness had
stopped watching — used to keep whatever the forge last said at the moment the
run ended, for good: a pull request somebody merged days later stayed recorded
open and unmerged, and the triage docket and the status surfaces read that rather
than the truth. Reconcile asks the forge about each of those, except a request
waiting for a person to merge it, which [the forge check](supervisor-passes.md#the-supervisors-forge-check)
reads instead because what it finds settles the item as well as the record, and
records the answer — merged, closed, or still open. The refresh updates the publication
record and records a refused answer as a finding on that run and its work item.
What the sweep does close, one step later, is decided on the
harness's own promotion record and described below; the refresh is what makes
that record true first. A request that turns out to have merged outside the harness — a
dropped merge you made by hand on the forge — is recorded as merged here, and the
finishing above then confirms it on the remote and settles the item, so a hand
merge is settled by the sweep that finds it rather than staying handed back for
good. A record the forge agrees with is left exactly as it is, and a merged one
is never asked about again by this half — merged is the one answer a forge does
not take back. A record left alone for a reason, such as a branch the forge
answers about with some other request, is reported and is not a failure. An
unreachable forge or an unreadable answer leaves a finding on the affected item,
naming the refusal, the remedy, and who moves it. Reconcile continues settling
the other items, and that finding alone does not fail the maintenance pass. The
next sweep retries the unanswered request without adding another note for the
same refusal; undelivered finding notes are retried too. Once the answer is
recorded, the saved finding is delivered and cleared under the run's lease even
if the publication no longer needs refreshing.

What the sweep does after that — the publications it asks about, runs recorded as merged that are not on their target branch, the exchanges the roles put to each other, catching up local state, closing superseded pull requests and the requests nothing else can reach, retiring leftover checkouts, the last reading of whether anything is happening, a run whose process vanished, a stop asked for on a run with no process behind it, re-run claims, and a run record that will not read — carries on in [clearing up after interrupted runs](clearing-up-after-interrupted-runs.md).
