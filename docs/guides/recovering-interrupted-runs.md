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
checked_at: 7753c5961696bb2b74c8d59561a7ae705442dbee
built: built
parent: supervisor-passes
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-13T04:00:00Z
    reason: moved out of docs/operations.md into the guides folder, a piece of splitting the operations guide by reader; the opening of the section 'Recovering interrupted runs', up to the paragraph on a merge the forge still holds, is moved as it was, with only its relative links fixed for the new folder and this opening paragraph added. The rest of the section follows in later pieces.
---
# Recovering interrupted runs

Part of: overview > supervisor > supervisor-passes

This guide is for someone recovering after a process was killed in the middle of a run, or reading what `yoyo reconcile` did. It answers what `yoyo reconcile` settles and from where it can be run; which runs it leaves alone to be continued; how it records a settlement it could not make; how it retires a run whose item already merged; how a stopped run, a run that died before it started, and a dispatch that never became a run reach the development manager's list; and how it finishes a run whose change reached the target branch or whose merge the forge has queued. [The rest of what the sweep does](../operations.md#recovering-interrupted-runs) is still in the operations guide.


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
(reported twice on 2026-08-19 and fixed in `yoyodyne-ifd.335`). Now `yoyo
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
