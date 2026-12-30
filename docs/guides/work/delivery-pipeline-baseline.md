---
id: delivery-pipeline-baseline
kind: guide
title: 'What the delivery pipeline actually guarantees'
covers:
    - internal/orchestrator/pipeline.go
    - internal/orchestrator/reconcile.go
    - internal/orchestrator/delivery.yaml
built: built
parent: developer-runs
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-07T06:00:00Z
    reason: 'Moved from docs/delivery-pipeline-baseline.md into the guides folder for the documents pass, under the developer-runs part description, with every link to it repointed; the text is otherwise unchanged.'
---
# What the delivery pipeline actually guarantees

Part of: overview > developer-runs

*For someone changing the harness's execution path, and for whoever comes to
re-express it. Part of [yoyo's documentation](../../../README.md#further-reading).*

The pipeline in `internal/orchestrator` is the only thing that turns an approved
work item into a promoted change. What it promises has never been written down
in one place: it is spread across five thousand lines of Go, a few hundred
assertions, and [what work flows through](running-an-item.md), which describes the path an
operator sees rather than the boundaries the code actually holds.

This document and the one beside it are that enumeration — the delivery paths,
the step boundaries, the events, the durable fields, the side effects, the
policy branches, the pause cases, the retry counters, the reconciliation
behavior, and the terminal outcomes. It is worth having on its own: a specification of the hard-coded
pipeline that a reviewer can read and disagree with. It is worth more as a
baseline, because anything that re-expresses this pipeline — a configurable
executor, a second backend, a rewritten integration step — has to be measured
against what the current one does rather than against what somebody remembers it
doing, and a memory is not something you can diff.

**Nothing here is a decision.** Every line is a description of code that already
exists. Where this document and the code disagree, the code is right and this
document is a defect.

This guide covers how the description is kept true, the entry points, what
happens before anything is claimed, the steps of a run, the pause cases, and the
counters. [What a delivery run does outside itself, how it ends, and what no
trace holds](delivery-pipeline-outcomes.md) covers the rest: the side effects,
the events, the terminal outcomes, reconciliation, the recorded scenarios, and
what the baseline does not yet cover.

## How this document is kept true

Prose goes stale silently, so the guarantees below are also recorded as
executable traces in `internal/orchestrator/baseline_test.go`, one per delivery
path, under `internal/orchestrator/testdata/baseline/`.

Each trace drives one path end to end against a real Git repository and a fake
provider, and writes down everything the path produced: the outcome the caller
was handed, the durable run record left on disk, the run's event log, every
tracker call and the words the run left on the work item, and each provider
invocation said as the three things that tell one from another: which role it
was made as, what it was asked for — the assigned work item, a review, or a
repair of findings, of a failing check, or of a refused path — and whether it
continued a session an earlier attempt established. The prompt itself is
classified rather than recorded, so what a diff shows is a run asking for a
different thing or losing a session, not a wording change. Temporary directories, commit
identifiers, timestamps, the configuration digest, and elapsed times are
replaced by stable placeholders, so what a trace holds is the behavior rather
than the machine it ran on.

The traces are not assertions about the fields somebody thought to check. They
are the whole of what the path produced, which is what makes them useful to a
parity harness: a new executor is compared to the recorded document field by
field, and a field it writes at a different step or does not write at all shows
up whether or not anyone predicted it.

Changing behavior therefore changes a trace, and re-recording is deliberate:

```sh
go test ./internal/orchestrator -run TestDeliveryPipelineBaseline -update-baseline
```

The diff is the review. An intended change reads as the fields it moved; an
unintended one reads as the fields nobody meant to move.

The section naming what no trace holds, at the end of
[the second guide](delivery-pipeline-outcomes.md#what-this-baseline-does-not-yet-cover),
is held to that promise by a check rather than by a reader:
`TestBaselineDocumentDisclosesEveryFieldNoTraceHolds` reads this guide and that
one together, and fails when either states a durable field that no trace carries
and the gap list does not name, saying which field and the sentence that states it.
It is a floor rather than a fence — it recognizes field
names, so a behavior stated only in prose is still a reviewer's to catch — and
it reports rather than decides: recording a trace satisfies it, and so does
naming the field in that gap list.

## The entry points

| Entry point | What it is | Covered by a trace |
| --- | --- | --- |
| `Pipeline.Run` on an item with nothing in flight | A fresh run: claim, worktree, develop, gate, promote | yes |
| `Pipeline.Run` on an item with a run in flight | Adopting that run under the same exclusive lease and continuing it from durable state | yes, for the usage-limit pause and the provider stopped on time |
| `Reconciler.Reconcile` | Settling every run no live process owns | yes, for the completed and blocked settlements |
| `yoyo triage repair` (`repaircontinue.go`) | Re-entering a stopped run's repair loop on a granted budget | **no** |
| `yoyo triage rerun` (`rerun.go`) | Starting a fresh run of an item whose last run stopped owing a repair | **no** |
| `BranchReviewer` (`branchreview.go`) | Reviewing a branch outside a run | **no** — not a delivery path |

The three uncovered rows are named rather than omitted. The first two re-enter
the same run machinery through their own preconditions and are part of what a
later executor has to reproduce; a baseline that did not say they were missing
would read as covering them.

## What happens before anything is claimed

`Pipeline.Run` asks a fixed sequence of questions, and the order is itself a
guarantee: each one is cheaper than the one after it, and each refuses before
anything more has been spent.

1. **Wiring and configuration.** A pipeline missing a required collaborator, a
   configuration that does not validate, a developer on a backend with no
   compiled adapter, an agent whose model selector is not pinned, a project with
   no configured checks, and — where integration is automatic — a review policy
   that does not gate it, are each refused here. Nothing is claimed.
2. **The operator's hold on all harness activity.** Read first among the durable
   questions because it is the broadest answer: a held harness starts nothing,
   claims nothing, and does not ask the provider whether it is installed. A run
   already in flight is left in flight rather than resumed into a boundary that
   would park it again.
3. **Publishing.** Whether this run publishes is settled before anything is
   claimed. A project that asked for pull requests and cannot open one fails
   here; a project whose repository has no configured remote degrades to local
   behavior and says so on the outcome as `publish_skipped`.
4. **The work item**, loaded from the tracker.
5. **Unresolved directives that pause this item.** The work stops before it is
   claimed and the outcome names the directive.
6. **Unfinished work this item depends on.** Only a `blocks` dependency counts;
   a parent-child link is not a blocker. The work stops before it is claimed and
   the outcome names the blocking items.
7. **A run already in flight.** Adopting it takes the same exclusive lease a
   fresh reservation takes. It is continued only when its remaining work is
   fully described by durable state — a usage-limit or overload pause, a
   provider the harness stopped on time, a directive pause, a dependency pause,
   an operator hold, or a resumable repair loop under automatic integration —
   and is otherwise refused as `ExistingRunError`.
8. **The intake hold**, asked only here and only for work the harness chose for
   itself. What it holds is the choosing, so a run already under way carries on
   under it and an item the operator named is exempt.
9. **A fresh run substituted for a repair somebody is owed.** An item whose last
   run stopped owing a repair refuses a clean start unless triage claimed the
   re-run.
10. **Item readiness**, the context bundle, the invariants, and the repository's
    readiness for an isolated worktree — which is where a primary checkout
    somebody left uncommitted is refused, by name, file by file.
11. **Provider availability.** Not installed refuses. Not authenticated is
    [a wait rather than a refusal](../waiting-out-a-provider-or-network.md#waiting-out-a-provider-nobody-can-reach):
    it is recorded on the product so every surface names it, and reported typed
    so the scheduler counts the dispatch toward nothing — not the brake, not the
    docket, not the session's exclusion of the item — and dispatches nothing
    more until the login is renewed. It
    is asked here, after every question this repository can answer on its own,
    because it is the only refusal among them that is a fact about the machine:
    the ones ahead of it hold whether or not Claude Code is installed, so asking
    this one first would answer a newcomer's uncommitted checkout with "Claude
    Code is not installed". Nothing has been reserved, claimed, or cut by the
    time it is asked, so deferring it spends nothing. A resumed run asks the same
    two questions in the same order, and is charged for neither.
12. **The integration target.** An automatic or publishing run fixes the branch
    it will be promoted into before any work starts, and never infers it
    afterwards.
13. **The run identifier and the provider account.** A pool with nothing left to
    spend refuses here, before a work item has been taken.
14. **Reservation**, which enforces `execution.max_concurrent_developers`.
15. **The claim**, then the item is re-validated against what was claimed and the
    context bundle is re-assembled from it.
16. **The worktree**, cut from the target branch, and the run's state written as
    `running` in the `developing` phase.

**Nine of those sixteen steps have a trace; seven do not.** Traced are the
operator's hold (2), loading the item (4), the directive and dependency
questions (5, 6), continuing a run already in flight (7), the intake hold (8),
fixing the integration target (12), the claim (15), and the worktree (16) — each
by the scenario named for it, or by every scenario that reaches it.

Untraced are the refusals, and they are the half of this sequence a parity
harness is most likely to under-measure, because a refusal that never fires
looks exactly like a step that is not there. Nothing here holds: the wiring and
configuration refusals (1) — a missing collaborator, a configuration that does
not validate, a backend with no compiled adapter, an unpinned model selector, no
configured checks, or a review policy that does not gate automatic integration;
publishing settled before the claim (3), which belongs to the publishing half
listed [among what no trace holds](delivery-pipeline-outcomes.md#what-this-baseline-does-not-yet-cover); provider availability (11); the `ExistingRunError` refusal of a run
in flight whose remaining work durable state does not fully describe (7); the
refusal of a clean start where a repair is owed (9); item readiness, the
context bundle, the invariants, and the repository's readiness (10); an account
pool with nothing left to spend (13); and the `execution.max_concurrent_developers`
bound reservation enforces (14).

**The order is a guarantee no trace holds either.** Each refusal above is
asserted somewhere in `internal/orchestrator`, but that a held harness refuses
before the provider is asked, and that every refusal answerable from this
repository alone — the uncommitted checkout among them — is reported before the
provider is asked at all, is a property of the sequence rather than of any one
step — so a new executor could satisfy every individual refusal and still ask
them in an order that spends more before refusing, or answer a question about
the repository with a fact about the machine. Measuring that needs its own
harness.

## The steps of a run

Every write that changes the phase also records when the run entered it, as
`phase_since`; a write that keeps the phase keeps that time.

| Phase | What it does | What it writes |
| --- | --- | --- |
| `developing` | One developer invocation in the run's worktree, resuming the run's session on every attempt after the first, and a harness commit of whatever it left there; retains the latest completed account until a final reply replaces it, bound to the attempt and change content, and keeps the account each earlier attempt ended on | `provider_session_id`, `provider_model`, `provider_resolved_model`, `harness_commit`, `changes`, `last_sequence`, `verification`, `developer_summary`, `earlier_developer_summaries` |
| `checking` | The protected-path gate first, then the execution-evidence gate, then every configured check in order | `path_refusal`, the `verification` record's `owed`, or `check_failure` while one is outstanding, and clears the others when a gate passes; `checks_passed` when every check passes, bound to the content of the change as the worktree holds it, the attempt, and the harness commit |
| `reviewing` | One independent review invocation, its own session, able to read the worktree and to change nothing, shown the branch's whole diff against the run's recorded base and the developer's latest bounded final account, with its recorded attempt and whether the content and base still match stated; unavailable accounts are stated as missing with a reason and any cut is visible | `review_session_id`, `review_model`, `review_resolved_model`, `review_base_commit`, `review_head_commit`, `review_decision`, `review_approves`, `review_summary`, `review_findings`, `review_finding_details`, `review_rounds` |
| `integrating` | Reads the gate off the record first — `checks_passed` for exactly this attempt and commit, and for the content the worktree holds now, no `check_failure` or `path_refusal` standing, an approving verdict — and refuses without it, before the lease is taken; then, under the target branch's promotion lease: fast-forward the local target onto the branch tip the developer's attempts were committed at, and merge where the project publishes | `integration`, `pull_request`; `harness_commit` only when the promotion is replayed or a refused promotion committed something itself |
| `completing` | Record the outcome on the item, settle it — closed when the change discharges the item, back in the backlog parked or waiting on a named impediment when it does not — price it | the tracker's record and settlement |
| `cleaning_up` | Remove the worktree and the branch, each recorded separately | `worktree_removed`, `branch_removed` |
| `complete` | Nothing outstanding | `completed_at` |

A run whose integration a person still approves passes through `checking`
and `reviewing`, with the same repair rounds, and stops where `integrating`
would begin: it opens its pull request where the project publishes, records the
outcome, leaves the approved change on its branch, and closes nothing.

`harness_commit` is written by `developing`, and an ordinary promotion leaves
it where `developing` put it: the commit promoted is that commit, which is why
the traces of a promotion carry it equal to `integration`'s `source_commit`.
`integrating` rewrites it in two cases only. A replay onto a moved target names
the replayed commit, or clears it where nothing is left above the new base; and
a promotion refused after it committed what the developer left in the worktree
names that commit before it reports the refusal.

### The repair loop

Under automatic integration the whole gate is a loop, and every round asks the
directive and dependency questions again before it spends another developer
invocation. Three different failures are repair input for the same developer,
and all three draw on **one** budget, `execution.repair_attempts_before_replan`:

1. **A protected-path refusal**, decided before the checks run. Recording it
   clears any check failure and the review's verdict, because those describe a
   change the gate has already moved past. The findings of a review the refused
   change answered are kept on the refusal as `path_refusal.review_before`, with
   the commit the reviewer read, so the next attempt is shown them beside the
   refused paths and does not undo them; they stay with the run through a
   failing check after it until the checks pass.
2. **A failing check**, decided before the reviewer is asked. Recording it clears
   the review's verdict for the same reason, and keeps the findings of the
   review it came after as `check_failure.review_before`. A check that could not
   run at all — timed out, cancelled, or infrastructure that failed — is not
   repair input and ends the run.
3. **A reviewer's repair verdict**, with its findings recorded in full because
   they are the next attempt's input.

Sharing one budget is what bounds the total developer invocations a run can
make. The attempt is recorded before the developer is invoked, so an interrupted
attempt still counts and a restart cannot buy a fresh budget. A run that spends
the budget blocks the item and preserves the worktree and the branch.

Triage can grant further attempts on a stopped run; the granted attempts add to
the configured budget rather than replacing it, and `repair_attempts` goes on
meaning every attempt this run has handed back.

### What the promotion re-earns

An approval authorizes integration only when it demonstrably came from a second
invocation: missing or reused provider identity fails the run rather than
promoting it.

A promotion that loses its race for the target branch is re-prepared rather than
failed. The change is replayed onto where the target went, the published branch
is replaced from exactly the commit the harness put there, the approval is
discarded, and the whole gate runs again — the checks against the replayed
change and a fresh independent verdict on it. The replay spends an
`integration_retries` and **no repair attempt**: it is the target branch that
moved, not the change that failed. Its verdict is counted like any other, so
`review_rounds` goes up — `promotion-is-replayed-when-the-target-branch-moves`
records 2, the same as an ordinary repair round, and a reader expecting a replay
to be free of that counter should read the trace rather than this sentence.
Each lost race is also recorded in `lost_landings`, and a replay that applied
cleanly and passed its checks is counted in `clean_replays`. A replay that
conflicts is never resolved by the harness: each of the first three conflicts is
handed to a new developer session as one of the run's reconciliation attempts
(`reconciliation` is the latest), charging no repair attempt, and the fourth
leaves both sides intact and blocks the item for the development manager. Every
attempt after the first records the commit it conflicted with and why holding
the entries that change the same files did not prevent it; until the merge
queue holds such entries, the reason is always that no hold applied.

## The pause cases

A pause is not a failure. The run stays in flight with its claim, worktree,
branch, and developer session preserved, and the record on disk says what it is
waiting for so a later invocation resumes it rather than starting a second
attempt.

| Pause | Where it is read | What lifts it | On the outcome |
| --- | --- | --- | --- |
| Exhausted provider usage limit | Every developer and reviewer invocation | The deadline the provider named, or `yoyo resume` | `paused`, `pause_cause: usage_limit`, `usage_limit_resets_at`, `usage_limit_kind` |
| Transient provider server overload | The same boundaries | The configured overload interval | `paused`, `pause_cause: server_overload` |
| A provider invocation the harness stopped on time | After an invocation that stalled or exhausted its budget | Nothing; it is runnable immediately | `paused`, `provider_stop` |
| An unresolved user directive | Before the claim, before a resume, and at every round of the gate including the promotion | Somebody settling the directive | `paused`, `paused_by_directive` |
| Unfinished work the item depends on | The same boundaries | That work closing, or the link being removed | `paused`, `paused_by_dependency` |
| The operator's hold on harness activity | Every provider-call boundary | The operator lifting it | `paused`, `paused_by_operator`, `pause_cause: operator_hold` |
| The operator's hold on intake | Only where a run would be started for a reason other than the operator naming the item | The operator lifting it | `paused`, `paused_by_intake`, and **no run at all** |

The directive, the dependency, and both holds can also stop work before there is
a run: nothing is claimed and no worktree exists, so the outcome names the work
item and what stopped it and nothing else.

Two bounds govern waiting. `execution.usage_limit_in_process_pause` is how much
of a wait this process will hold open — a longer one exits with the run still in
flight, to be picked up later — and `execution.usage_limit_max_pause` bounds the
waiting one run may commit to across every pause it takes, recorded in
`usage_limit_paused_seconds` so a restart part-way through cannot buy a fresh
budget. Time an operator hold accounts for is kept apart in
`operator_held_seconds` and is bounded by nothing: a maximum pause that stopped
a held run would be the harness overriding the operator.

Beside the deadline, the run's record keeps three things the deadline alone
cannot say, because a park is read back as a refusal wherever the refusals
outside a run are read — the [hold over every role](../reporting/reporting-into-slack.md#the-provider-holding-every-role)
first among them. `usage_limit_paused_since` is when the pause began, which
every probe after that leaves alone; `usage_limit_reset_unknown` says the
deadline is the harness's own next probe rather than a reset the provider named,
which is every overload and outage wait and a limit the provider gave no reset
for; and `usage_limit_model` is the model selector the refused invocation asked
for, kept because the reviewer's is otherwise recorded only once a review has
answered. The first two are cleared with the deadline; the model outlives it as
the kind does.

## The counters, and what each one bounds

| Counter | Configured by | What it bounds | What it is evidence about |
| --- | --- | --- | --- |
| `repair_attempts` | `execution.repair_attempts_before_replan` | Developer invocations spent on failures of the change | The change |
| `integration_retries` | nothing — it is the record of the races | Less `clean_replays`, the races counted toward the fixed five at which a run gives back its developer slot | The target branch moving |
| `clean_replays` | nothing | Nothing: the lost races whose replay applied cleanly and passed its checks, which are not counted | The target branch moving |
| `reconciliation` | nothing — once per run | The one attempt a run has to bring a change that conflicted at landing level with the target; it charges no repair attempt | The change and the target together |
| `charged_replays` | `execution.integration_retries_before_reconciliation` | Replays that stopped on the change — conflicted, or handed back for a failing check, a refused path, missing verification, or a repair verdict; the one that takes the count past the budget stops the run there. A replay that passed is charged nothing | The replayed change |
| `transient_relaunches` | `execution.transient_relaunches_before_blocking` | Provider invocations reissued after one died without judging the work; the developer and the reviewer share it | The provider |
| `usage_limit_paused_seconds` | `execution.usage_limit_max_pause` | Total waiting committed across every pause | The provider's capacity |
| `retries` | nothing in the configuration | Per boundary: a two-hour window of Fibonacci waits capped at half an hour, except provider invocation, whose window is thirty minutes on the clock from its first wait, the last wait cut to end at the window's edge | The network under one boundary |
| `review_rounds` | nothing in the run | Nothing the run stops on — it counts every verdict **this run** obtained, approvals included | What this run has cost |

The first four are per run and go with it, and each is what stops the run when it
is spent. `review_rounds` stops nothing: it is this run's own tally, incremented
on every verdict whichever way it went, and it is never cleared — what a repair
discards is the judgement, not the fact that the work has been round once more.

`retries` is a list rather than a count, and it bounds per boundary rather than
per run: each entry names where the failure happened, which attempt at that
boundary it was, the interval that was waited, and the failure itself, and a
boundary's window is what its own entries have already committed. The boundaries
are every place a run reaches something outside itself — the branch push, opening
the pull request, republishing a replayed branch, reading and confirming the
remote target, the merge, the merge confirmation, deleting the merged branch,
catching the local target up, provider invocation, and the writes a finishing run
makes to the tracker. Only failures whose class is clearly recoverable — a
connection reset, a network drop, a transport-level refusal, a subprocess that
produced no verdict at all — are waited on; everything else is reported exactly
as promptly as it was before, which is what keeps this a wait around the existing
behavior rather than a second opinion about it.

Provider invocation is the one boundary measured differently. Its window is
thirty minutes, counted on the clock from the first wait rather than as the sum
of the waits, because every ask there is a full paid invocation and the
invocations between the waits take time too. The last wait is cut to end at the
edge of the window, so the provider is asked once more when the thirty minutes
are up; a drop met more than thirty minutes after the last wait ended begins a
window of its own. Every other boundary keeps its two hours.

The provider's boundary is the one that interacts with a counter above it.
`transient_relaunches` is spent first and bounds every death; past it, a death
whose class is clearly recoverable goes on being waited out against `retries`,
and only a spent window blocks. That is why the two are separate: the budget
bounds provider weather nobody has classified, and the window bounds a network
that is down.

**It is not the counter `triage.review_rounds_cap` measures, and a repair grant
is not checked against it.** That one is the work item's durable counter, which a
repair grant is checked against, and a grant of more attempts than the item has
left is refused, naming what is left, rather than cut down (a grant recorded
before that rule keeps the cut it was given). It spans every run of the item and
takes only the verdicts that sent something back:
an approving verdict records an approved attempt instead. So the two disagree by
design, and reading the run's field as the item's cap would over-count every
approval — including the second verdict a replayed promotion buys.

Each counter is recorded **before** the thing it bounds happens, so a process
that dies mid-attempt resumes against the budget it had.
