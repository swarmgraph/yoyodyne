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
    - internal/orchestrator/provideroutage.go
    - internal/runstate/provideroutage.go
    - internal/orchestrator/pipeline.go
    - internal/execution/event.go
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

This guide is for the operator. It answers what the factory does when a provider refuses work or a network fails — how a run, a conversation turn and a watching session wait out a provider's usage limit or an overloaded provider, what clears such a wait early, what a run does when its provider dies mid-run, how everything waits on a provider that is not logged in, cannot be reached or cannot be found, how a run, the merge queue, a dispatch and a watching session wait out a network or a tracker that dropped or did not answer, and how the harness reads a provider that is refusing every role at once — and what you can do about it, such as releasing one run's wait with `yoyo resume`.

What happens when a provider goes silent or runs past its time budget, rather than refusing, is in [when a provider stalls or runs out of budget](when-a-provider-stalls.md), a guide of its own under this one.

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
[a stopped provider nothing continued](when-a-provider-stalls.md):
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
[the rest of them](#when-the-provider-dies-mid-run) become a relaunch.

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

## When the provider dies mid-run

Not every way a provider ends an invocation is a refusal it names in advance.
Sometimes it simply dies: the API answers with an error its own retry ladder did
not outlast, or the connection carrying the response goes away before the reply
is finished — `API Error: Connection closed mid-response`, which quotes no HTTP
status because nothing answered. Nothing was judged and nothing is wrong with the
change; the run just stops existing. That used to fail the run outright and leave
a person to reconcile it, reopen the item, and launch it again — twice in the
week before this was built.

The run relaunches itself now. The dead invocation is reissued in the same
worktree and the same developer session, up to
`execution.transient_relaunches_before_blocking` times — two by default — and
then the run carries on as if nothing had happened. Continuing the session is
what makes this cheap rather than merely automatic: an attempt that died
mid-response had already made part of the change, and the relaunch picks that up
instead of asking a developer to derive it a second time. There is no wait
attached, because there is no condition to wait out: a dropped connection is
already gone, and the provider's own retries are spent before the harness sees
the terminal.

The provider contradicting itself — a stream that ends one invocation twice, two
terminal results where there was only ever one ending — judges nothing either,
and whether it is asked again is decided by reading the first ending:

- **The first ending is the answer when it can be trusted.** It can be when the
  provider reported no failure, named how the invocation ended, and carried the
  text it ended with — the shape every genuine terminal has. A later terminal is
  then the provider saying something after it had already said what it came to
  say, as when work the session left running in the background wakes it after
  its terminal and it answers a second time. The invocation is taken as answered
  by its first terminal, nothing is relaunched, and the later terminal is
  recorded in the run's event log as a `duplicate_terminal_result` anomaly. What
  the provider charged for the later turn is still added to what the
  invocation cost.
- **Otherwise neither ending can be trusted, and the invocation is asked
  again.** Where the first ending reported a failure, named no ending, or
  carried no text, it cannot be told apart from the second, and the second is
  quite often the real one: a subagent's completion carrying a terminal's marks
  is read as the invocation's, so the run's own ending arrives looking like the
  duplicate. The invocation is not trusted to have produced an answer at all,
  and it is asked again in the same session rather than published, against the
  relaunch budget below.

Both endings stay in the run's event log either way, and the anomaly says which
of the two readings it got (`answered_by_first_terminal`), so what the
provider's dialect drifted into is diagnosable afterwards. Ending one invocation
twice used to fail the run outright as a malformed stream, and then for a time
relaunched every such invocation, including developers that had finished and
could only repeat the account they had already given. A stream the harness
genuinely cannot read still fails the run.

One budget covers both provider invocations a run makes. A review the provider
killed is asked for again on the same count, without redeveloping the change,
because what the budget bounds is how much of the provider's weather one run
absorbs rather than how often either role is asked. Nothing is handed back to the
developer either way, so a relaunch spends no repair attempt — the change is not
what went wrong.

Relaunches are counted in durable run state before each one begins, so a process
that dies mid-relaunch resumes against the budget it had rather than a fresh one.
Setting the bound to `0` buys no relaunches at all: the first provider death is
the last. It does not turn off
[waiting a dropped connection out](#waiting-out-a-network-that-dropped) — that
is a different rule, it is not configured, and it applies at `0` exactly as it
applies at `2`.

**What happens once the budget is spent depends on what killed the invocation.**
A death nothing can classify stops the run there and records a blocker on the
work item naming the provider's own last message. A death that is plainly a
dropped connection does not: it is
[waited out and asked again](#waiting-out-a-network-that-dropped) past the
budget, on the same backoff every other transport failure gets, and only a run
that spends that whole window stops. The budget is the right bound for weather
nobody has classified; a reset connection is not that, and stopping on one is
what cost four runs their finished work.

What else that blocker says depends on what the run was carrying, because a
provider dies during a repair attempt as readily as during the first one. A run
nothing had judged yet says so plainly — no check failed, no reviewer asked for
repair, nothing here says the change is wrong — which is what tells you to pick
the work up rather than replan it. A run killed inside its repair loop names the
repair attempts it had spent, the check that was failing, and the findings it was
answering, and says the provider is what stopped it rather than that verdict:
the evidence is unresolved rather than dismissed.

A refusal that *would* stand is not relaunched. A terminal `api_error` quoting a
4xx status — a malformed request, a key that is not permitted, a limit the
provider is enforcing — would earn the identical answer on the next attempt, so
it fails the run exactly as it always did. So does a 529, which is
[a wait](#waiting-out-an-overloaded-provider) rather than a relaunch, and so does
any terminal the API did not report at all. Two of the API's own errors are
neither: a login the provider will not accept (`Not logged in`, a 401) and an
API nothing reaches (`Can't reach the API server`, a name that does not resolve)
are [a wait that spends nothing](#waiting-out-a-provider-nobody-can-reach)
rather than a relaunch or a refusal. An invocation ended twice whose first
ending cannot be trusted is the one thing outside the API's own errors that
still relaunches, because it is not a verdict on anything — it is the provider
failing to say what its verdict was. One whose first ending can be trusted is
answered by it and relaunches nothing.

## Waiting out a provider nobody can reach

The operator's directive of 2026-09-18, verbatim: *"I don't want a run killed
just because the network is flaky, the laptop is asleep, or I need to re-auth a
session."* Until then a run whose provider invocation failed on an expired login
or an unreachable API was read as a transient death: it spent its two relaunches
on an answer no relaunch could change, was recorded as blocked with its work
preserved, and went on the development manager's docket. A dispatch refused at
the availability check failed outright and counted toward the intake brake.
From 2026-09-17 18:17 local the Claude Code login on the operator's machine had
expired; three runs blocked in a row, the brake tripped, every recurring pass
recorded 0 turns, and the maintenance job restarted the watch 158 times. Nothing
told them. They learned by asking, three days later.

**A provider that is not authenticated, cannot be reached, or whose program
cannot be found is a named wait that spends nothing.** Three conditions earn
it, and they are told apart only by what you do about them:

- **Not authenticated** — the provider will not accept the account the harness
  asks under. `claude auth status` says so before a dispatch; inside a run the
  terminal says `Not logged in`, `Login expired`, `OAuth token revoked`,
  `Failed to authenticate`, `OAuth session expired`, or `Please run /login`, or
  quotes a 401. The remedy is you logging in.
- **Unreachable** — nothing answers at the provider's API: the machine is
  offline or asleep, or a name does not resolve. The terminal says `Can't reach
  the API server` or carries the transport's own error. The remedy is the
  network coming back, which the harness finds by asking again.
- **Program missing** — the provider's program is found nowhere: not where
  `providers.<name>.binary` names it, not on the harness's search path, and not
  in the usual install folders (`~/.local/bin`, `/opt/homebrew/bin`,
  `/usr/local/bin`; see [executable setup](providers/provider-plugins.md#executable-setup-and-precedence)).
  Nothing was started, so it is never recorded as a sandbox that could not be
  entered. The remedy is installing the program again, or setting
  `providers.<name>.binary` to its full path. The harness looks for it again at
  every pull of the watch (where it is the developer's provider; another
  provider's is looked for again on the probe interval, and by the next attempt
  that needs it) and before each reissued attempt, and carries on by itself once
  it is found; the watch records "runs are being started again" with where it
  found it. Whatever first meets it — a dispatch, a run, or a conversation
  turn — files one critical report for the outage, not one per attempt, and an
  attempt another provider served does not end it. Only work that would start
  on that provider is held back: a developer slot whose run starts on another
  provider is still filled, as with [the hold on a provider whose developer settings did not take effect](providers/what-a-provider-session-is-held-to.md#checking-that-a-developers-settings-took-effect).

The first two are read off the terminal the provider ends its stream with, and off the
process's prose when there is no terminal — its stderr, or plain text on stdout
where the stream should have been: a CLI that refuses an expired login before
writing any envelope says so there, and an attempt that died so used to end as
a process failure nobody classified — relaunched, spending the budget, and
blocked, the 2026-09-17 stall replayed. Prose is read by both adapters, only
for those two refusals, and only when the stream ended without a terminal,
stderr first; a terminal the provider did write is never second-guessed by its
diagnostics, and a process that died any other way stays the failure it was.
The channel the refusal came on is recorded on the run
(`provider_outage_channel`: `envelope`, `stderr`, or `stdout`, kept as evidence
after the wait, like the limit's kind) and on the product's outage record
(`channel`), so a run that waited says whether its provider wrote an ending or
died first.

What the wait costs is nothing, and that is the whole of the rule:

- **A run keeps everything and waits.** Its claim, its branch, its worktree, and
  its developer session are all kept. No relaunch is counted, no repair attempt
  is charged, the usage-limit pause budget is untouched, and nothing is docketed
  or blocked. The run asks again every `execution.usage_limit_unknown_reset_pause`
  — the one interval the configuration already states for "ask again rather
  than being told when" — and carries on from exactly where it stopped when the
  provider answers, with its relaunch and repair counters exactly as they were.
  There is no in-process bound and no maximum: a login you renew in an hour is a
  run that waited an hour. The next probe is durable on the run, so a process
  that dies mid-wait leaves a run `yoyo run <beads-id>` resumes rather than one
  that failed, and `yoyo resume <beads-id>` asks again now rather than at the
  next probe, exactly as it does for a limit.

  All of that is the wait a live process is serving, and it costs nothing
  however long it lasts. A wait whose process died is different, because
  nothing but `yoyo run` ever continues it: once half an hour has passed since
  its recorded probe with no process holding it, the next
  [`yoyo reconcile`](../operations.md#recovering-interrupted-runs) settles it as a run with no
  process behind it. The item is blocked with that account, the branch,
  worktree, and developer session are kept, and the stoppage is docketed for
  the development manager, whose repair-continue picks it up in its own
  worktree and session. Until then `yoyo run <beads-id>` resumes it as above.
  Before the sweep settled every park nothing continues (yoyodyne-ifd.428.49), such a run held its developer slot until somebody
  typed the command.
- **The scheduler dispatches nothing into it.** A dispatch the provider turned
  away counts toward nothing — not the brake, not the docket, not the session's
  exclusion of the item — and `yoyo work --watch` chooses nothing while the wait
  stands, saying why. It asks the provider at every poll whether the login has
  been renewed, and the poll that finds it renewed resumes the line by itself:
  **nothing is released and nothing is restarted.** A provider nobody can reach
  is asked about by pulling into it again once the probe interval has passed,
  because nothing cheaper says whether the network is back. A draining pass
  (`yoyo work` without `--watch` — the pass that returns when the queue empties,
  not the [redeploy drain](../operations.md#a-session-draining-to-restart-into-a-deployed-build)
  below) stops on the wait instead, since it is a command you are waiting on
  the return of.
- **A recurring task records the wait rather than a failed turn.** A firing due
  while it stands moves its cadence, asks the role nothing, and its sweep record
  says the provider is not authenticated (or cannot be reached) — so `yoyo
  sweeps` over the outage reads as the outage rather than as a column of zero
  turns. Once the probe interval has passed since the provider was last met
  refusing, a due firing is made into it anyway: the firing is the one probe
  this path has, so a machine with nothing in its backlog and no watch running
  still finds the network back on its own. A served turn ends the wait; a
  refused one re-records it, and the next firing waits the interval again.
- **A conversation you start waits within its message's budget.** It probes on
  `execution.usage_limit_unknown_reset_pause`, sharing the same total waiting
  budget as a usage window. It releases its conversation for each wait, records
  the cause for `yoyo status`, and takes the hold back and reloads the record
  before asking again. A cancelled wait writes no stale conversation state.
- **The brake does not trip.** The failure-storm brake counts runs that blocked
  with nothing landing between them, and a dispatch or a run the provider turned
  away is neither. A brake tripped on this would summon the development manager
  over a change nobody judged, and prescribe a probe into a provider that is
  still away, which is why tripping it on this turned one hand step into two.

Where it stands is one record under the product, `provider-outage.json`,
written by whatever meets the provider refusing everybody — a dispatch, a run,
a conversation turn — and cleared by the first thing the provider serves again:
a developer attempt, a review, a conversation turn, or the watch's own login
check finding the machine signed in.
It is what `yoyo status` and the dashboard name the wait from: the banner above
the four lines, and the first entry on the attention line, which says who it is
waiting on and, for a lapsed login, the exact command that logs the refused
account in again — the one `yoyo doctor` prints for that account.

```text
The provider is not authenticated; the operator must log in: every role is waiting on it, and the harness asks again on its own until it answers; 3 turns refused since 2026-09-17 08:17 PDT (claude-code, account default)
Running: nothing
...
Needs a human (1):
  Yours to decide (1):
    The provider is not authenticated; the operator must log in: … — the operator's — log in to the provider by running `claude auth login` on the machine the harness runs on; the harness resumes on its own once it answers, and nothing is released or restarted (the operator's because it is a credential or account only a person holds)
```

A provider that cannot be reached at all is nobody's to act on rather than the
operator's: it is listed under "Waiting on nobody's move", and the network
coming back ends it.

Slack says a lapsed login on its first pass after the record is written — it reads the records every fifteen seconds by default —
in the channel, tagged to the operators by member id, and to each operator as a
direct message, naming the provider, the account, and the same command. While
it stands it is sent to them directly again at most once an hour, and when the
provider answers again a short message says so, directly as well. A provider
that cannot be reached is said once in the channel, untagged and sent to nobody
directly, and its end is said there too: see
[reporting](reporting/reporting-into-slack.md#a-provider-nobody-can-reach). The stall alarm does not
fire over it — a line of runs each waiting on the same login is not a machine
that died.

## Waiting out a network that dropped

A run touches somebody else's network at its most expensive moments: it pushes
the run branch, opens and updates the pull request, reads where the remote target
branch stands, asks the forge to merge, confirms the merge, deletes the merged
branch, catches the local branch up, and makes every provider invocation over
it. It ends by writing to the tracker, which is not a network but is a store
other processes are writing to, and a `bd` too busy to run judges the work no
more than a reset connection does. **A run in flight reads that same store at
each of its gate boundaries**, to find out what its work item waits on: at the
start of every repair round, and once more before the promotion. A `bd show`
killed under load there is the same non-answer as the write, and it reaches the
run at the moments it has most to lose — yoyodyne-ifd.436.4's change was already
approved and yoyodyne-ifd.117.1's files already lifted when the read that ended
each of them timed out. One read sits before all of those and is
[a different thing](#the-read-a-dispatch-makes-before-there-is-a-run): the one a
dispatch makes to load the item at all, before it claims anything or adopts a
run in flight.
On 2026-09-03 four runs died at those boundaries in one day, each on a single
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

**The gate-boundary dependency read is the one that parks instead.** What the
other boundaries would have produced is a blocker, because a push that never
landed or a merge the forge never made is a step somebody has to decide about; a
store that was busy for two hours is not, and the run has nothing wrong with it.
So a read that spends its whole window leaves the run in flight, parked, keeping
its claim, its branch, its worktree, and its developer session — exactly as a
run waiting on an unresolved directive or on work its item depends on does. It
says so on the item, naming the read, the attempts, the time, and the last thing
the store said; `yoyo status` reads it as a parked run, `yoyo reconcile` leaves
it resumable for half an hour and then, with nothing having continued it,
[settles it](../operations.md#recovering-interrupted-runs) as a run with no process behind it,
the claim audit leaves its claim alone, and
the channel says it as a `warning`, since nobody chose it. The store answering is
what lifts it: `yoyo run <beads-id>` continues the same run from the boundary it
stopped at, and the window goes with the park, so the re-entered gate asks again
rather than finding its window already spent. Before yoyodyne-ifd.428.6 this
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
since when, and when it next tries, in local time with the zone named. The
wait is kept beside the queue, so a watch session that restarts mid-wait takes
it up at the try it had reached rather than starting again. A refusal about
the change — a failing check, a conflict, a push refused for its content, a
merge GitHub will not make — is an answer and is handled as it always was.

A Git remote refusing the harness's key or login in words the harness
recognizes, such as `Permission denied (publickey)`, is an answer too: it stops
the pass rather than being waited out, and
[three such stops in a row are yours](work/landing-a-change.md#merge-queues-on-yoyo-status-and-the-dashboard).
GitHub refusing the login can also look like no answer at all, so a wait that has failed fifteen tries in a row, about half an hour, files one warning
for the development manager and says on status that something other than the
network may be wrong. It goes on waiting all the same.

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
  record for up to the whole window, and until yoyodyne-ifd.428.14 every surface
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
[docket entry](../operations.md#recovering-interrupted-runs) for an attempt that never became a
run where the scheduler made it.

**A conversation's tracker calls are under the same rule.** Every decision a
role makes in conversation — a triage decision, an admission, a note, a closure
— is a write to the same store, and the reads that gate those writes go to it
too; until yoyodyne-ifd.366 not one of them was retried, which is how a triage
re-run of yoyodyne-ifd.142 came to be reported as unrecorded on a single `bd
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
twice: on 2026-09-24 a `bd create` killed at its timeout had already made
yoyodyne-ifd.428.21, and the retry made 428.22, and an append killed the same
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

**One consequence is worth knowing before you raise
`execution.max_concurrent_developers`, and it is not free.** Five of these
boundaries run under the target branch's promotion lease, which is what keeps
promotions serial: re-reading the remote target, the merge, confirming it,
deleting the merged remote branch, and catching the local branch up. A run
waiting a forge out holds that lease while it waits, and each of those boundaries
has a two-hour window of its own — so the worst case is not two hours but the sum
of them, and a forge that is down for a day holds the lease for as long as the
windows last rather than for an hour.

**Other runs promoting into that branch do not wait it out.** The promotion queue
is bounded at fifteen minutes, so a run that reaches integration while the lease
is held waits that long and then stops, saying that another promotion held the
lease for the whole wait. Before these waits existed the holder failed fast and
the queue drained behind it; now a forge outage longer than fifteen minutes can
stop the runs queued behind the one that is waiting. The trade is deliberate at
one developer, where there is no queue at all — waiting is what stops reviewed
work being recorded as failed — but above one it converts a long outage into
stopped runs on the branch rather than one slow one, and the fix while it lasts
is `yoyo pause` rather than waiting for the windows to run out.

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
`lsof` is unavailable, times out, or cannot give a complete answer, nothing is
removed and the pass reports why. bd creates a new temporary exclusively for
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
yoyodyne-7my for the development manager's recurring pass
development-manager-sweep#804 was stopped after 2m0s, at the 2m0s limit each
tracker call is given; when it was stopped, the tracker's store was held open
by process 4242 (bd export -o .beads/issues.jsonl), running since 2026-10-16
05:41:25 PDT; the tracker's store was 885 MB on disk`; that is the store being
slow, and the process named is what it was waiting on. The holder is read from
`lsof` and its start from `ps` at the moment the call is stopped; where neither
can say, the account says so and why (`which process held the tracker's store
could not be told: lsof could not be run: …`, or `since when could not be read:
ps did not answer: …`), and where nothing had the store open it says that. The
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

**The harness's tracker calls take turns, in the order they asked.** bd lets
one process into the store at a time, and a bd that finds it taken sleeps and
tries again rather than waiting in line, so with a few calls waiting the one
that has waited longest can lose to newcomers until its limit stops it
([the diagnosis](../history/diagnoses/yoyodyne-ifd-428-126-4-24-slow-listings.md)). So
every harness process takes a ticket under the store's `yoyodyne-writes/turns/`
before it starts bd, and starts it only when no earlier ticket is still held;
at most one of the harness's bd processes is then waiting on bd at a time. A
ticket left by a process that died is removed by the next caller. A call whose
turn does not come within its two minutes is not made, says that the harness's
calls ahead of it did not finish and what held the turn ahead, and is logged
as stopped at its limit. A `bd` someone runs at a terminal, or another program
reading the store, takes no ticket and still meets bd's own lock. The maintenance pass reads it to
count the harness's own calls over an hour by caller, on each measurement of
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
[with the session line saying so](../operations.md#where-the-harness-stands-the-four-lines) —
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

**What this does not cover** is a machine that sleeps. The twelve-hour stall
from 21:53 PDT on 2026-09-29 was the laptop's lid being closed on battery, not
the tracker: a recurring pass that was in flight when the machine went to sleep
held the watching session's poll until it ended three and a half hours later,
and the passes behind it ran only in the minute-long maintenance wakes the
machine took overnight. A machine that runs the product unattended has to be
kept awake — on power, with system sleep disabled; on a Mac laptop whose lid is
closed that takes `sudo pmset -a disablesleep 1`, which `caffeinate` does not
do — and nothing the harness does replaces that.

**The watch log says which pass the session is in.** A watching session used
to fire its recurring passes inside its poll, one at a time, so while a pass ran
the session pulled nothing. Until yoyodyne-ifd.433.20 it also wrote nothing: the
log went from its last line before that pass to 09:48 PDT the next morning with
not a word. Now each pass the session begins is a line in `watch.jsonl` as it
starts. Since the fix for one role's pass holding another's (yoyodyne-ifd.428.56)
a session takes its passes beside its poll, so the line says the poll goes on
pulling:

```text
taking the recurring pass of development-manager-sweep since 2026-09-30T04:52:08Z, fired by its schedule; it is taken beside the session's poll, which goes on pulling while it runs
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
