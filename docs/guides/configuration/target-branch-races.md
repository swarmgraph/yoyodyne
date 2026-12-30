---
id: target-branch-races
kind: guide
title: Losing a race for the target branch
covers:
    - internal/config
    - internal/orchestrator
    - internal/runstate
    - internal/publish
checked_at: 48e797b13c72bf0e1aca06b9fb536b27cf602369
built: built
parent: configuration
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-08T02:30:00Z
    reason: 'Split out of docs/guides/configuration/publishing.md so each guide is under the 60 KB guide limit (yoyodyne-kye9). The section "Losing a race for the target branch" moved here unchanged; an opening paragraph was added and its link to the publishing guide points at that file.'
---
# Losing a race for the target branch

Part of: overview > configuration

This guide is for an operator setting up or changing, in
`.yoyodyne/config.yaml`, what a run does when another change lands on its
target branch before its own does. It was split out of
[configuring publishing, branches, and promotion](publishing.md), which says how
a finished change leaves this machine; how a merge queue lands approved changes
one at a time instead is in [integrating through a merge queue](merge-queue-integration.md).

[The configuration index](../../configuration.md) lists the other configuration guides.

## Losing a race for the target branch

A run promotes its change by fast-forwarding the branch it was written against,
which requires that branch to still be where the run started from. On a target
the forge protects the local branch is not fast-forwarded — the change lands
through its pull request ([a protected target lands through its pull request](publishing.md#a-protected-target-lands-through-its-pull-request))
— but the same requirement holds, and a remote target that moves between the
landing being prepared and the forge being asked to merge is a lost race too,
answered by the same replay and the same budget. It may not
be: another run can promote into the same branch first, and an operator who
commits to it while a run is working moves it just as effectively. The
promotion fails closed in both cases — nothing is force-merged and nothing is
reset — and the run then re-prepares rather than dying on it:

```yaml
execution:
  integration_retries_before_reconciliation: 2
```

Each lost race replays the change onto wherever the target went, runs the
configured checks again, and obtains a **fresh independent review**. The earlier
approval is discarded rather than carried over: it described a diff on the base
the change no longer sits on, and an approval that survived a replay would be
authorizing a promotion nobody judged. Nothing is handed back to the developer,
so a replay spends no repair attempt — the change is not what went wrong.

**Losing the race spends no budget.** The change standing at a refused
promotion passed its checks and was approved, so a lost race replays, and a
replay that passes its checks and is approved is charged nothing, whatever the
budget says. Every lost race is recorded on the run before its replay begins and
is said in the item's thread at note severity.

Each replay is made onto the target as it stands when the race is lost, never
onto the base the change was last checked on. A lost race whose replay applies
cleanly onto the newer target and passes its checks is **not counted as lost**:
the change was sound and level with the target, and only other work landing
first beat it. Every lost race is recorded on the run (`lost_landings`, with
`clean_replays` counting the clean ones): the base the change was moved from,
the commit it was moved onto, and whether the replay applied cleanly, conflicted,
or was stopped on the change. The run's summary says each of them in plain
words, and so does the stop reason of a run that stops at landing.

What a counted lost race does cost is the developer slot the run holds while it
replays, so a run gives the slot back at its **fifth counted lost race** — a
race whose replay conflicted or was stopped on the change. That race is not
replayed: the run stops with its branch and worktree kept, and the item is
blocked with a note saying how many races the change lost, how many of them
were counted, and that its work is kept, which puts it on the development
manager's list to decide when it is replayed again. The number is fixed in the
harness (`lostRacesBeforeGivingBackTheSlot` in
`internal/orchestrator/pipeline.go`) and is not a configuration key. The races
are counted from the last time the run started again: a repair the development
manager decides starts the count from zero, whatever the run stopped on, because
the slot the earlier races were spending was given back when it stopped. A run
whose replays keep applying cleanly is not stopped by this limit at all; it
keeps replaying, and holding its slot, until it lands.

The budget bounds replays that stop on the change instead: one that conflicts,
and one whose replayed change is handed back for a failing check, a refused
path, missing verification, or a repair verdict. Each replay is charged at most
once, at the first such stop after it, and the charge is enforced right there.
While the count is within the budget the replayed change is handed back to the
developer like any repair; the replay that takes it past the budget stops the
run at that point, on the change, with a blocker saying what stopped the replay,
how many replays stopped on the change, and how many races were lost.
`integration_retries` counts the races and `charged_replays` the replays that
were charged, both saved before what they count takes effect, so a process that
dies mid-replay comes back to both. At `0` no replay may stop on the change:
the first replay that does ends the run there, and a lost race whose replay
passes still lands.

Whether a replay whose diff is byte-identical to the one approved may promote
without a fresh review is a question about what a change must pass before it
lands, and the architect's to rule on. Until the architect rules, every replay is reviewed afresh as above.

A merge the forge queued can lose the same race after the run is over: the
target moves on, the queued head falls behind it, and its checks fail on files
the change does not touch. `yoyo reconcile` reads a queued merge's checks on
every sweep and, finding that, withdraws the queued merge and replays the change
onto the target through the same run — checks again, a fresh review, and the
merge queued again. The update is a lost race and is never handed back for
being one; the checks and review the replay must
pass charge the budget if the replayed change
stops on the change, as above. A run that cannot be replayed at all is handed
back instead
([recovering interrupted runs](../recovering-interrupted-runs.md)).

Before any of that, a queued merge whose checks on GitHub fail only in tests
the change does not touch is given one more run of the failing job. The sweep
reads GitHub's log of each failing job for the Go tests it names, and judges
each test touched where the change changed a file in the test's own directory
(or a Go file, `go.mod` or `go.sum` at the top of the repository). Where every
failure is a named test, there are at most five, and none is touched, the sweep
writes the request on the run and then asks GitHub to run the failing job once
more on the same commit, leaving the merge queued: a pass lets GitHub make the
merge with no repair attempt spent, and the run keeps the first failure beside
the passing result. A commit is given one such run however often the harness
restarts. A second failure, a failure that is not confined to untouched tests,
or a job GitHub will not run again is settled as it would have been without the
extra run, and the stop names the failing tests and says whether the change
touched them.

Where the repository uses GitHub's own merge queue, GitHub can drop a queued
pull request because its checks failed on the merge commit the queue built,
while the pull request's own head passes. Running the failed job again on that
merge commit would not put the request back in the queue, so where those
failing tests are all ones the change does not touch, the sweep queues the
merge once more instead, writing that on the run first: GitHub builds a new
merge commit and runs its checks again. A head is given one such second run;
a second drop is settled as a dropped merge is, naming the failing tests and
saying the change did not touch them.

A replay that **conflicts** is never retried and never resolved automatically
— which side of a conflict is right is a decision about the product, not a Git
operation — and it goes back to a developer before it goes to anybody else. The
change is moved onto where the target went, with whatever would not merge left in the worktree between Git's own conflict
markers, and a developer session is handed the conflict to settle: the
branch it could not be replayed onto, the commit that branch is at, and the
paths the replay stopped on. Each of the first three conflicts a run meets is
handed back as one of the run's three **reconciliation attempts**, whatever
repair attempts remain: each is numbered and recorded on the run
(`reconciliation`) before the developer is invoked, and none spends a repair
attempt or the integration budget, because a run whose review rounds used up its
repair attempts would otherwise stop with approved work it never got to bring
level with the target. Each attempt after the first also records the commit it
conflicted with and why holding the entries that change the same files did not
prevent it. Each attempt is made in a new developer session rather than the one
that wrote the change. It is given the
work item with its goals and invariants, the approved change as a diff with the
reviewer's approval, the conflicts as Git left them in the worktree, and the
target's commits since the change's base that touch the conflicting files, and is
told to keep what the target and the change each do and change nothing else
unless the resolved code would not otherwise build or pass its tests. An
interrupted attempt resumes the new session once it has reported itself. The
session that wrote the change and each one that resolved a conflict are all
recorded as its authors (`author_sessions`), and neither the run nor the merge
queue lands it on the review of any of them. What the developer produces goes through every check again
— the protected-path refusal, the checks, and a fresh independent review — before
it is promoted by the same fast-forward. A replay conflict on an approved change
therefore costs a developer attempt on the same run rather than a fresh run. The target
keeps every commit it has; what the move drops is only the run's own commits,
whose content is what the developer is handed back as uncommitted work.

A fourth conflict is never handed back to a developer. It is charged to the
integration budget above as a replay that stopped on the change, and the run
stops for the development manager whatever repair attempts remain, with a stop
reason saying the three reconciliation attempts were already used and listing
each with the commit it conflicted with:
the replay is abandoned, the branch and worktree are left exactly as they were,
both sides survive, and the blocker on the item names the paths and the target
commit. The conflict stays on the run's record, so a repair the development
manager grants in triage continues the run's current session with the same conflict,
moved onto the target first; a re-run starts the change over instead.

A replay the harness itself ended — its local Git budget ran out, its context
was cancelled, or it went silent past its liveness bound — is **not** a
conflict, although it leaves the same half-applied state behind. It is told
apart by how the rebase stopped, abandoned the same way so the worktree is back
on its branch before anything is recorded. The replay's `git rebase` is given
a time limit worked out from what it does: the local Git budget, plus that budget's idle
thirty seconds again for each commit it replays and fifty milliseconds for each
file it writes, all scaled for load. A replay stopped on time is asked again by
the harness on its own, up to three times, after waits of one, two, and four
minutes and with its budget doubled each time, spending no repair attempt and
counting no lost race; each wait is on the run's record. Only a replay still
stopped after the third retry ends the run, reported as an integration stop by
something outside the work, of cause `replay-killed`, whose reason names the
retries, that `yoyo triage resume` picks up, rather than as a conflict for a
person to settle.

Two more stops of an approved change before its promotion are integration stops
of the same kind, although a person clears them: a target branch the harness
will not catch up to the remote's (`diverged-target`), and a remote that refused
the harness's SSH key or forge login on a push or a fetch
(`remote-auth-refused` — "Permission denied (publickey)" is the usual one). What
the person settles is the branches or the credential, never the change, so
`yoyo triage resume <run-id>` carries the approved change on afterwards at no
cost to the item. Asked before then it refuses, writes nothing, and says what
clears the cause: the diverged-target recovery in
[the guide on a diverged target branch](../git-maintenance-and-a-diverged-target.md#unwedging-a-target-branch-that-diverged-from-the-forge), or
loading the key (`ssh-add`) or renewing the login (`gh auth login`). A refused
credential is never retried against a clock, because asking again earns the
same answer; the harness instead asks GitHub with the same identity at its
regular look at held work, about every five minutes, and resumes the run itself
at its promotion the first time GitHub answers, so the person only has to
restore the identity. A machine that cannot name its user ("No user exists for
uid 501") and a GitHub command line tool that is not logged in are read the same
way. A run that stopped earlier, while pushing its branch for its pull request
before its checks, for one of these causes only, is taken up the same way at its
checks, on the same branch and in the same worktree, with no repair attempt or
re-run spent; it pushes its branch once the checks pass and before its review.
Either kind is taken up only while its branch and its checkout are both still
there: a run whose branch or checkout is gone is left for the development
manager, with the reason said, and the harness does not put the checkout back to
take it up.

A published run's pull request follows the replay: the run branch is replaced on
the remote from exactly the commit the harness published there, so the request
carries the change that would actually be promoted. A change handed back to
reconcile a conflict is replaced the same way, once the developer's attempt is
committed — never with the target alone in between, since a request whose head
is already in its base reads as merged. That is the same
compare-and-swap every other write makes — a remote branch carrying anything
else is refused rather than overwritten — and the refusal stops the run, because
nothing has been promoted yet and there is nothing outstanding to report.
