---
id: when-a-provider-stalls
kind: guide
title: When a provider stalls or runs out of budget
covers:
    - internal/execution/process.go
    - internal/orchestrator/stallcontinue.go
    - internal/runstate/stallcontinue.go
    - internal/orchestrator/repaircontinue.go
    - internal/orchestrator/reconcile.go
    - internal/gitworktree/manager.go
    - internal/gitworktree/load_darwin.go
    - internal/gitworktree/load_linux.go
checked_at: 38a46fb4d533997f8e1c64d82817069d6b00d8b8
built: built
parent: waiting-out-a-provider-or-network
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-12T12:00:00Z
    reason: moved out of docs/operations.md into the guides folder, a piece of splitting the operations guide by reader; the section 'When a provider stalls or runs out of budget' is moved as it was, with only its relative links fixed for the new folder and this opening paragraph added. It is a guide of its own under the guide to waiting out a provider or a network, because that guide is already over the size limit for a guide
---
# When a provider stalls or runs out of budget

Part of: overview > provider-adapters > waiting-out-a-provider-or-network

This guide is for the operator. It answers what happens when a provider invocation goes silent or runs past its total time budget, and when a short Git command runs out of time — why the run is left in flight rather than failed, how long it stays that way before it is settled, what a stall at the developer or at the review is owed, and when the harness carries a stalled run on by itself. It sits under [waiting out a provider or a network](waiting-out-a-provider-or-network.md), the guide for a provider that refuses work or a network that fails.

A provider invocation is bounded by two separate questions, because one deadline
cannot answer both. Whether it is stuck is answered by activity: the harness
already stamps every event it parses, so a gap of five minutes with no event at
all means nothing is happening, and the invocation is stopped as stalled.
Whether it is worth continuing is answered by a total budget of four hours,
because an agent can stay live and unproductive — retrying, looping, thrashing —
and no liveness signal will ever catch that. An agent that emitted a tool result
seconds ago is demonstrably working, so elapsed time alone never stops it. Both
stops leave the run in flight rather than failing it, exactly as a usage-limit
pause does: the worktree, the branch, the claimed Beads item, and the developer
session are all preserved, and running `yoyo run` on the same item continues
that run — the developer resumes its session, and a stopped review is simply
asked for again without redeveloping the change or spending a repair attempt.
The reason is reported as what it was, a stall or an exhausted budget, and
neither is ever described as the agent having reported a failure, because it
reported nothing. Only a stop with nothing to continue from — no session, no
worktree — ends the run, and it still says the harness stopped the provider.

**The total budget and the wait after a reply hold until the process exits.**
A process that closes both its output streams is still waited for under those
bounds, and reaching either ends its process tree just as it would while the
streams were open. The limit on waiting without output stops applying once both
streams close, because there is no output left to wait for. The process result
records when the streams closed as `OutputClosedAt`, separately from when the process
finished, so a process that closed its output and kept running says so.
These clocks use Go's runtime timers: on systems whose monotonic clock pauses
during machine sleep, their budgets pause too. The recorded start and finish
times are wall time and can include that sleep; a sleeping laptop is waited out.

**A session that has written its final reply has ended its turn, and is never
stopped as stalled.** Both adapters read the provider's own result — Claude
Code's `result`, Codex's terminal — as the end of the turn, and from that line
on the five-minute silence bound no longer applies. A process still running
after it is being kept alive by work the agent started in the background, a
`make test` or `make race` left running, and not by a provider gone quiet. The
harness waits that work out for up to five minutes, with anything it prints
still going into the run's event log, and then ends it. The run's record
(`after_reply`) and the log say which of the two happened: the work finished on
its own, or it was still running at the bound and was ended. Work that takes the
run past [the most processes one run may
hold](checks-and-review-limits.md#how-many-processes-one-run-may-hold) is not waited
for: it is stopped at once, and the log says that instead. While the wait
lasts, `yoyo status` and the dashboard show the run as `reply written, waiting
for background processes: 2m of 5m` instead of `developing`. A developer turn
that ended this way is then sent back once rather than taken as a finished
attempt, without spending a repair attempt; [a turn left running background
work](work/how-a-run-ends.md#a-turn-left-running-background-work) says why and what follows.
Nothing is recorded as a stall, so
the harness does not spend its one resumption of a stalled run on it, and no
decision is asked of the development manager. That state was once read as silence:
one run wrote its final reply at 11:58:33 PDT and was stopped as
a stall five minutes later, over the `make test` and `make race` it had
backgrounded.

Short Git commands keep a deadline of their own rather than a liveness signal,
which is the right bound for a command whose duration is known — known on an
idle machine, that is. A local Git command is given thirty seconds, scaled by
how far the machine's one-minute load average exceeds its cores, read for each
command and capped at ten times: at a load average near forty, a flat thirty
seconds was killing `git worktree list` under two race suites and the provider
processes beside them, and the run that asked failed on the machine rather than
on its work.

Two local Git commands are budgeted to the work rather than to the command,
because they are the ones that write a tree out: `git worktree add`, and the
`git reset --hard` that puts a change onto its target when it is brought level
with it. Each is given the figure above plus fifty milliseconds for every file
in the commit it writes out, load-scaled like the rest. A Git step that still
fails says its exit code, what Git wrote to its error output or that it wrote
nothing, and what ended it where Git did not, rather than only an exit code of
-1. A checkout bounded by the
command's own figure is what once killed three runs of one item in three
hours, each of them with no Git error at all — the runner's exit
code, and a stderr holding nothing but the checkout's progress meter, one
stopped at 87% of 1099 files — each leaving a half-written registration, holding
a developer slot until the claim audit gave the item back half an hour later,
and one of them spending a recorded re-run on a run no developer ever saw. A
creation that is ended anyway is [a round refused from outside the work](work/running-an-item.md#when-the-reviewer-asks-for-repair): the run's
record says so in one sentence naming the tree and the budget rather than
reprinting the progress, the item is charged neither a round nor the re-run that
started it, and the stoppage is docketed like any other.

Sizing that budget costs one `git ls-tree` the creation did not used to run, and
it cannot become a new way for a creation to die. A count that fails for its own
reasons never stops the creation: the add is budgeted for a stand-in tree of two
thousand files instead, and the run says on standard error that its checkout was
bounded as an uncounted tree — so an operator reading a creation that dies later
knows the bound was a stand-in rather than the tree's own size. A count the
harness itself ended is the one that does stop it, and it stops it in exactly the
class above: a count killed by the load is the same machine-too-busy death as an
add killed by it, refused as a cause outside the work and charged nothing.

**The run is left in flight for half an hour, and then it is settled.** Before
automatic continuation, the scheduler chose only what the tracker called ready,
and a claimed item was not. A stop nobody typed `yoyo run` for therefore left a
run that read as running for good, with no live process behind it and no ending
ever recorded. Each one held a developer slot,
the in-flight guard refused every item beside it as a race, the claim audit left
it alone as a wait, `yoyo reconcile` reported it resumable on every pass, and the
development manager's repair-continue about it was refused for want of a
docketed stoppage, because the run never recorded one. Two runs once stood that way
until somebody asked, a day and a half later. So a sweep
that finds a stopped run nothing has continued for thirty minutes — measured
from the stop, which is the last thing the record wrote — settles it as
[a run whose process vanished](clearing-up-after-interrupted-runs.md): the item is
blocked with what the sweep observed, the stoppage is docketed, and the slot is
free. Inside the half hour the sweep still reports the run resumable and says
when the grace ends.

**What the settled stoppage is owed is the attempt it was stopped in, and the
docket entry says so.** A silent session itself judges nothing. When a first
developer attempt goes silent before any check or review, nothing has been
returned to the developer, so the entry the development manager reads carries
the fact that decides between her two verbs.
It names the developer session the run stalled in, says the session is preserved
with whatever that attempt had written still in the worktree, and prints
`yoyo triage repair <run-id>` as what continues it. `yoyo triage repair` then
does exactly that: the same run goes on, in the same worktree, branch, and
session, resuming at the point the provider was stopped. It counts no review
round and no repair attempt, because a stall returned no failure for an attempt
to answer — what the item's budget records is the grant the decision spent, and
what the run records is a continuation with no attempt against it, marked as the
stall it carried on. The one condition a repair of a change is held to and this
is not is that the worktree hold a change already: a first attempt stopped early
may never have written anything, and an empty worktree is exactly what the
attempt it is owed starts from.

**A stall at the review is owed the review, not another attempt.** A run whose
developer attempt finished and whose reviewer the harness then stopped — or
whose process went at its checks — with nothing yet handed back to its
developer is settled and docketed the same way, and its entry says the repair
continues it at that step rather than in the developer session. `yoyo triage repair` then puts the run back at the step it
stalled in: the review is asked again (or the checks re-run) on the change the
attempt left, on the same branch and in the same worktree, with no developer
invoked. That continuation counts no repair attempt either, and it is held to
the checks a repair is — the worktree has to be as the harness left it and has
to still hold the change, because that change is what the step judges. Once,
only a stall in the developing phase was continuable, so a stalled
review left a re-run as the only decision, and a re-run discards the branch the
finished attempt produced.
A run already in its repair loop that stalls at its review or checks is not
this: a failure was returned to it, so it is re-entered as a repair.

The repair was once refused for a stoppage like that, for want of a
repair input, which left a re-run as the only decision that could be carried
out — and a re-run then started the item over from the target branch, discarding the
session and whatever the stalled attempt had left uncommitted in the preserved
worktree. `yoyo triage rerun` is still the right verb where the ground has moved
and the work is to be done again; it is no longer the only one available.

**The harness continues a first silent-stream stall itself, once.** A run whose
provider stream went silent during development or review does not wait on her
decision after its first silent session, including when it was already repairing
a failing check or reviewer findings. The interrupted repair keeps its original
input and the attempt already counted; continuing it adds no attempt or grant.
Once the sweep has settled it, its docket entry says the harness stopped the provider and nothing was judged, names the
harness as the next mover, and a watching `yoyo work` session's next pull with
a developer slot free continues it itself — in the same worktree and developer
session, at the phase it stalled in, with no decision recorded and no review round, repair attempt, repair grant, or
re-run spent. The continuation is recorded on the run (a repair continuation
marked `by_harness`, granting nothing) and noted on the item, the entry is
closed in the harness's name, and while it stands `yoyo status` holds the item
as the harness's move rather than as a decision waiting on anybody. The
operator's pause and the intake hold stop it exactly as they stop a recorded
decision's carry-out; a decision she records about the current stoppage first is
carried out instead, and where that decision is to wait, the harness does not
continue the run and `yoyo status` says what the wait is on. A decision already carried out for an earlier stoppage of
the same run does not prevent this continuation. If the watching session restarts
between the silence and the continuation, its replacement reads the run and
docket records and carries on the same run under the same bounds. Maintenance
keeps its checkout and branch while the automatic continuation is outstanding, including when intake or capacity delays
it beyond the retained tail. An interrupted developer's uncommitted work stays
in that checkout; recreating committed files from a branch cannot recover it.
It is held to what her repair of a stall is held to: the
worktree has to be as the harness left it, and a stall at the checks, review,
or a repair already underway must still hold the change. One that fails either is written onto the run
(`stall_continuation_refused`), the item is told, and the stoppage stays open on
her list, listed from the run's record, now as hers to decide. **The harness
does this at most once for one run.** A run that
stalls again after the harness carried it on is settled and docketed as before,
and its entry says the harness's continuation is spent and what happens next is
her decision. A provider the harness stopped because it was still working when
its total budget ran out is continued exactly the same way, under the same
bound of one, and the entry and the item's note say it was the budget rather
than a silent session; both are the harness's own stop and judge nothing. A
stop whose cause is inside the work — reviewer findings, a failing check — is
never continued this way. Where the run had been stopped
for a [redeploy](restarting-into-a-deployed-build.md) and
re-adopted before it stalled, the entry and the item's note say so. Where it
stalled at the phase it was re-adopted at, they say the stall began in the
session that re-adoption resumed; where it stalled later, they say only that
the re-adoption came first. That was the case for the second of the two stalls
this was built on:
[the account of it](../history/diagnoses/yoyodyne-a0s-stall-after-readoption.md)
shows it stalled in the session its re-adoption resumed, after that session had
already written its final reply and was kept alive by background checks it had
started. Until the harness continued first stalls itself,
every such stall waited on her decision after the half hour — two runs in two
days, on the unmeetable-item-returns item and the program
manager pass-and-query item, each for a continuation
its own docket entry said cost nothing.
