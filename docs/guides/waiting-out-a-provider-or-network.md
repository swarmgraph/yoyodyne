---
id: waiting-out-a-provider-or-network
kind: guide
title: Waiting out a provider or a network
covers:
    - internal/usage
    - internal/runstate/usagelimit.go
    - internal/runstate/usagewindow.go
    - internal/runstate/capacityprobe.go
    - internal/runstate/capacityserved.go
    - internal/runstate/conversationwait.go
    - internal/orchestrator/usagelimit.go
    - internal/cli/resume.go
checked_at: 6a3d9c8a46bfca828993c7849b7fd82f064c6d13
built: built
parent: provider-adapters
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-11T12:00:00Z
    reason: moved out of docs/operations.md into the guides folder, the eighth piece of splitting the operations guide by reader; the sections on waiting out a provider usage limit, waiting out an overloaded provider and releasing a wait early are moved as they were, with only their relative links fixed for the new folder and this opening paragraph added
---
# Waiting out a provider or a network

Part of: provider-adapters

This guide is for the operator. It answers what the factory does when a provider refuses work or a network fails — how a run, a conversation turn and a watching session wait out a provider's usage limit or an overloaded provider, what clears such a wait early, and how the harness reads a provider that is refusing every role at once — and what you can do about it, such as releasing one run's wait with `yoyo resume`.

## Waiting out a provider usage limit

None of what follows is specific to one provider. What a provider said is read by
that provider's dialect and reduced to one of nine answers — served, retrying,
limit-reached, unavailable, interrupted, model-unavailable, unauthenticated,
unreachable, refused — and every wait below is driven
by those and by nothing provider-specific. A project that declares a provider of
its own gets exactly this behaviour, including the two reset-time rules, without
restating any of it: see [provider plugins](providers/provider-plugins.md).

When the provider reports that a usage limit is exhausted, the run pauses
instead of failing — for either provider invocation a run makes, the developer
attempt or the review. The reset time the provider named is recorded in durable
run state before any waiting starts, and nothing is cleaned up: the worktree,
the branch, the claimed Beads item, and the developer session are all kept, so
the reissued attempt continues the same change rather than starting it over. A
review that was declined is simply asked for again once the limit resets,
without redeveloping the change or spending a repair attempt.

The recorded reset is an upper bound on the wait rather than a gate on it. A run
sleeps `execution.usage_limit_unknown_reset_pause` — thirty minutes by default —
or the time left to the deadline, whichever is shorter, and then reissues the
attempt: the reissue *is* the probe. A reset time is a claim about the provider,
and claims go stale in both directions — capacity gets bought mid-wait, and a
rolling window can free room before the quoted edge — so a probe into a window
that is still closed costs one refused request and re-parks on whatever the
provider now reports. A run sleeps probes inside this process until it has spent
`execution.usage_limit_in_process_pause` on this run, and then exits with the
run still in flight instead of sleeping the next one. Two things continue it,
each with the whole bound available to its process again: running `yoyo run`
on the same item, and [`yoyo reconcile`](../operations.md#recovering-interrupted-runs), which
continues such a run itself once its recorded deadline has passed and no
process holds its lease — in the same worktree and developer session, through
the same continuation `yoyo run` makes, with the run's record saying the sweep
did it. Until yoyodyne-ifd.428.5 the verb was the only continuation, and a run
nobody typed it for had exactly the shape of
[a stopped provider nothing continued](../operations.md#when-a-provider-stalls-or-runs-out-of-budget):
no live process, no ending, a developer slot held and the in-flight guard
refusing every item beside it — indefinitely, because neither that settlement
nor the claim audit touches a run that is only waiting. A run whose deadline
has not passed is left as the wait it is, whether a process is asleep on it or
not, and one a live process holds is left to that process whatever the clock
says. The sweep hosts the continued run to its end exactly as `yoyo run` would,
so `yoyo reconcile` typed by hand with such a run waiting stays open for the
length of a developer attempt, saying which run it is continuing and why on
standard error before it does; `--json` writes its one document once the
continued runs have finished, with what each came to under `continuations`.
That bound counts every probe this process has already slept rather than each
one on its own, because a bound applied per probe would stop bounding how long
the process stays open at all.
`execution.usage_limit_max_pause` bounds what one run may spend waiting in total
rather than each wait separately, so a provider that keeps refusing cannot walk
a run past it, and what it records is what was actually waited rather than the
span to a deadline the run never reached. A limit reported without a reset time
polls under exactly the same rule, because it is unknown rather than
unwaitable: the monthly overage allowance reports this way while the ordinary
rolling window keeps resetting on its usual schedule, so it waits the same
interval and asks again. Unifying the two was the point — one polling
discipline, whether or not a deadline was quoted. A reset that is not in the
future is one the harness genuinely cannot wait for, so it stops the run and
records a blocker rather than guessing a wait. A reset that no longer fits the
run's remaining budget is different: the wait is well defined, only longer than
the harness will take, so no blocker is recorded. The run ends cancelled,
recorded as ended by something outside the work (cause `usage-window`) and
naming the reset; it gives its
claim back, keeps its branch and worktree, and goes on the development manager's
list of stopped runs, which holds the item until she decides. It spends nothing — no brake
count, no review round, repair grant, or re-run. An exhausted limit is not the only thing a run waits out:
[an overloaded provider](#waiting-out-an-overloaded-provider) below takes the
same machinery on a much shorter clock.

### A provider refusal outside a run

An exhausted limit is not only a run's problem, either. The harness asks a
provider for work in three places: inside a run, which parks as above; a
conversation turn; and an independent `yoyo review`, which uses the same reviewer
with no run around it. All three record the refusal — what was stopped, the limit
the provider named, when it lifts, and the model the turn was refused on, which
is the alternate where failover had already moved the turn there — and the last
two have no run to park in. What the record buys is that
[reporting into Slack](reporting/reporting-into-slack.md#reporting-into-slack) says it as a `warning`
without you there, and a run that parks on the same limit is said at that weight
too. Hours in which nothing will happen is the one message a channel nobody is
watching most needs to carry, and it must not weigh the same as checks passing.

**A turn you typed waits anyway**, under the bounds above and on the same polling
discipline: it sleeps the probe interval or the time left to the quoted reset,
whichever is shorter, and asks the refused invocation again. It releases the
conversation while it waits, then takes it back and reloads its record before
asking again, using the latest session if another turn has been taken. Nothing
the turn had already done is done twice — tracker actions
applied by a round that finished stay applied, because what is reissued is the
single invocation the provider declined, with its results carried into the
conversation as it now stands.
In an interactive conversation the wait is on the activity line, saying what is
being waited out and when the turn will ask again — the end of this probe, which
is the quoted reset only where that comes sooner; `yoyo chat --message` waits the
same way, because an unattended caller is exactly the one who cannot retry by
hand. The budget covers the message you are waiting for rather than each wait
inside it, so a provider that keeps refusing reaches the configured maximum
instead of walking one message past it a wait at a time. The refusal is written
down once for as long as one message is waiting it out, so a wait is one warning
in the channel rather than one per probe — a limit whose quoted reset moves is
written down again, because that is the provider saying something new about it.
A `yoyo pause` placed while the turn is waiting is read before it asks again, so
the wait ends on your hold rather than spending through it.

What a conversation cannot do is what a run does when the wait is one the harness
will not take — a reset already behind us, or a wait past
`execution.usage_limit_max_pause` or `execution.usage_limit_in_process_pause`. A
run leaves its deadline in durable state and a later invocation continues it; a
turn has no such record to be continued from, so it fails at your terminal with
the limit and its reset time stated, the conversation stays open, and saying the
same thing again takes the turn that was refused. Setting
`execution.usage_limit_max_pause` to `0` turns the waiting off for conversations
exactly as it does for runs.

The turns the harness takes for itself do not wait: a stopped run delivered to
the development manager, a recurring task's firing, a correction, and the Slack
sink's turn each fail on the refusal exactly as before, because every one of
those already paces itself on it — the next pull, the next cadence, the thread
told what happened — and a turn that slept through the window would hold the
`yoyo work` session that took it for hours. An independent `yoyo review` still
fails on a refusal exactly as it did before too.

What those refusals add up to is read as well as each one on its own, and the
runs parked on a limit are read with them — a run's park is in its own record
rather than in the log above, and a product whose only refusals are runs
parking is held all the same. When the refusals standing cover the model every
agent's turn ends on, and at least one of them stopped a turn or parked a run
rather than being served through by an alternate, **the provider is holding
every role**, and that is said as a state rather than as one more refusal: it
heads [the four lines](../operations.md#where-the-harness-stands-the-four-lines)
with the reset the provider named, it is on the attention line as your move,
and the channel [says it again while it stands](reporting/reporting-into-slack.md#the-provider-holding-every-role).
It is the message that was missing between 2026-09-08 and 09-13, when 134
refusals were each said once and nothing said that all five agents were on the
one model being refused, with nothing to fail over to, for five days. A
refusal a later served turn on the same account and model has disproved is not
standing, and neither is one of a conversation its role has replaced; the next
section says what clears a refusal early.

### A watch session inside a recorded window

The same two records hold intake by themselves, with a third beside them: the
runs the window ended rather than parked, because the reset lay past what a run
may wait (see
[waiting out a provider that refuses](configuration/recovery.md#waiting-out-a-provider-that-refuses)).
Such a run is finished and its claim given back, so its own record is the only
durable account of the window. At every pull a watching
`yoyo work` session reads the usage-limit log, the runs parked on a limit, and
the runs a limit ended, and while a refusal the provider named a future reset for covers the model
every developer's turn ends on — the developer's alternate where failover names
one, and each model `execution.developer_models` maps a label to as well — it
chooses nothing: no item is pulled and no recorded triage decision is carried
out. It reads the record rather than remembering it, so a session started inside
a window honours it from its first poll. That is what was missing on
2026-09-23, when the maintenance pass restarted the watch repeatedly inside a
`seven_day` window and each fresh session pulled new items into the same
refusal: one limit, twelve failed runs.

The session records the poll as one made inside the provider's window, so
`yoyo status` opens with `Paused on the provider's usage limit until …`, the
channel says the same, and the watch log's idle line carries the window and its
reset — which is what a maintenance script reads to stand its idle check down.
It is never reported as a hold: nothing needs releasing, and the first poll past
the reset pulls again. A limit with no reset named does not stop the whole
pull this way; it holds item by item, as below, until its next probe. A
developer model the record does not refuse — a label mapped to a model the
provider still serves — holds nothing for the whole pull, because work can run
on it. What the window does hold then is each item whose run would ask for a
closed model — the developer's own model for an item no
`execution.developer_models` label names, and the mapped model otherwise —
unless the developer's alternate is still served. Such an item is passed over
by itself, keeps its priority and its place in the order, and is named as
waiting for provider capacity with the time it is next tried — the provider's
reset, or the next probe where it named none, said in the operator's local time
with the zone named, such as 2026-10-11 03:30 PDT — while work on a served model
is pulled past it; the first poll past that time pulls it again. A
developer slot that routes to an endpoint pair of its own is read per slot: an
item the slot reaches is held where the pair's primary and alternate are both
closed on the accounts the pair names, and a refusal of the same model on
another account holds nothing there. A pass that is not watching stops on the
window instead of waiting it out.

**A limit with no reset is probed on a paced interval.** Where the provider
refused without saying when it lifts, the refused model is closed until one
`execution.usage_limit_unknown_reset_pause` (thirty minutes by default) after
the later of the refusal and the last probe of it. When that time comes, the
first item that would ask for the model is sent as the probe, and nothing else
is sent into the same window until the interval has passed again: one
invocation per interval, never one per poll. The probe is written to
`projects/<product>/state/capacity-probes.json` under the state root, so a
session restarted a minute after it waits out the rest of the interval rather
than probing at once. A probe the provider serves lifts the refusal (below) and
the waiting work is pulled at once; one it refuses records a fresh refusal,
from which the next probe is paced. While a run is parked on such a refusal it
asks the provider again itself on the same interval, so nothing else is sent to
probe beside it. The pass's `capacity_probes` names each run it sent as a
probe.

**A limit over the whole account closes every model on it.** Where the provider
names the limit as one over the account rather than one model family —
`five_hour`, `seven_day`, and the two limits on paid usage beyond the plan — a
refusal met on one model closes every developer model of that provider: the
developer's own, its alternate, each model a label maps to, and each slot's
pair. A limit named for one family, such as `seven_day_opus`, closes that model
alone. A turn served on any model under an account-wide limit after the refusal
lifts it for all of them.

**Scheduled role turns wait the same way.** A recurring pass of the architect,
the development manager, the Lead Product Manager, or a program manager is not
attempted while the model its role asks for — and its alternate, where it names
one — is closed: not before the reset the provider named, and where it named
none, not before the next paced probe, when one turn is sent as that probe.
Nothing is claimed while it waits, so the firing stays due and is made at the
first pull past that time; the watch shows it waiting for provider capacity
with when it is next tried.

**A served turn clears the window before its reset.** A quoted reset is a claim
about the provider, and capacity bought mid-window makes it stale: on 2026-09-24
the operator added capacity a day into a `seven_day` window, every turn after
that was served, and the record went on quoting 09-27. So every invocation the
provider serves — a developer attempt, a review with a verdict, a conversation
turn — writes the account and model it was served on to
`projects/<product>/state/capacity-served.json` under the state root, and every
reading of the refusals treats each one recorded before that moment, on that
account and model, as lifted. Only an invocation that genuinely served counts:
it ended without error, its process succeeded, and nothing on it reported a
refusal. One that ended in error — a provider death, a malformed stream, an
`api_error` the dialect could not classify, which may be a limit being
enforced — writes nothing, and neither does an answer with a limit, an
overload, or an outage reported beside it. The model recorded is the one the
invocation asked for, and for a conversation turn failover moved, the
alternate that answered. The first poll after such a turn pulls again, with
nothing released. A refusal written before refusals carried the account is
lifted by its model being served on any account, and one written before they
carried the model by anything served at all, because neither can be told apart
any more finely. A refusal of a conversation its role has since replaced holds
nothing either: nothing will be asked in that conversation again. Where either
record cannot be read — the served record or the conversation records —
nothing is cleared early by either of them, the one that could be read
included: every refusal stands until its quoted reset, which costs time and
never a refused run, since clearing on half the evidence would be guessing
about the other half.

Selection is not a fourth place. A watching `yoyo work` session reads the tracker
and starts runs, so a limit it meets is met by a run it started, bar the turn it
takes delivering a stopped run to the development manager. That the three above
are all of them is checked rather than asserted —
`TestEveryProviderInvocationAccountsForAnExhaustedLimit` sweeps the tree and
fails on a provider invocation with no account of what an exhausted limit does to
it.

## Waiting out an overloaded provider

A provider whose own servers are transiently overloaded refuses the same way an
exhausted limit does — the work is never judged, only declined — so it takes the
same machinery rather than a second one of its own. The difference is the clock.
An overload quotes no reset time and lifts in seconds rather than hours, so a run
waits `execution.server_overload_pause` — ninety seconds by default — and
reissues, instead of parking for the half-hour probe interval a usage limit uses.
Everything else is shared: the deadline is durable before the wait starts, the
wait spends the same `execution.usage_limit_max_pause` budget, and an overload
that never lifts therefore walks into that maximum and stops with a blocker
rather than reissuing forever. [Releasing a wait early](#releasing-a-wait-early)
below covers one of these exactly as it covers a usage-limit wait.

Ordinary transient throttling still never reaches any of this: the provider CLI
retries that on its own, and the harness does not duplicate the wait. What it
does act on is the terminal result the CLI ends on once its own retries are
spent — an `api_error` reporting HTTP 529 — because at that point the provider
has stopped retrying and somebody has to. An overload is the only terminal
`api_error` that becomes a wait;
[the rest of them](../operations.md#when-the-provider-dies-mid-run) become a relaunch.

## Releasing a wait early

Everything above honors the recorded deadline as an upper bound, and a restart
mid-wait serves the rest of it rather than asking again, which is what keeps a
crash from retrying straight back into a window that is still closed.
`yoyo resume` with a work item named is the one thing that overrides that
deadline, and it overrides nothing else:

```sh
./bin/yoyo resume yoyodyne-ifd.53
```

(With no work item named it is the other half of
[`yoyo pause`](choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it) and lifts the operator's
hold over everything instead. Both are the same act — stop waiting and carry on
— and what the argument says is whose decision is being withdrawn: the
provider's refusal of one run, or your own hold over all of them.)

It exists because the deadline is a claim about the provider and you are the one
who can change what it is a claim about. Raise the account's capacity while runs
are asleep against an 18:50 reset and that reset has stopped being true; a run
waiting out a limit its owner has already lifted is autonomy working against
them. The command moves the next probe to now and does nothing else. In
particular it does not stop anything: killing a waiting run leaves a cancelled
run whose item stays claimed, and recovering from that means reconciling,
reopening the item, and developing it again from scratch. Released, the run
keeps its claim, its branch, its worktree, and its developer session, and a
process already asleep on the wait acts on the release within seconds. If the
provider still refuses, the run records the new report and waits again, so the
worst a premature release costs is one refused request. It is refused when the
named item has no run in flight, or has one that is not waiting on the provider
at all, because a release recorded against a run that is not waiting would be
acted on by whatever pause that run took next.
