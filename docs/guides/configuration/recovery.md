---
id: recovery
kind: guide
title: 'Configuring provider waits'
covers:
    - internal/config
    - internal/backend
    - internal/modelfailover
    - internal/usage
    - internal/execution
checked_at: 351e80af94644166c482b32e0e2f06a3486ae023
built: built
parent: configuration
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-08T02:45:00Z
    reason: 'Splitting this guide by reader to bring it and every guide split from it under 60 KB (yoyodyne-96ut): the model version, effort, sub-agent, skill and settings sections move whole to agent-models.md, the triage thresholds to triage-thresholds.md, and carrying out a triage decision to triage-decisions.md, each with this guide as parent. This guide keeps waiting out a provider that refuses, a permitted alternate model, a conversation too long for its session, relaunching a run the provider killed, and waiting out a network that dropped. The header is shortened and names its parent; the opening paragraph links to each new guide.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T04:25:47.399281Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5569, for document-5569.1 under the automatic approval policy
since: 1
---
# Configuring provider waits

Part of: overview > configuration

This guide is for an operator setting up or changing, in
`.yoyodyne/config.yaml`, what the harness does when work stops for a reason
outside the change. It answers what happens when a provider refuses, when a
turn is served from another model, when a conversation runs out of room in its
provider session, when the provider kills a run, and when the network drops.

Three guides beside it hold what this one used to say as well:

- [Each agent's model version, effort, and what its provider session is
  given](agent-models.md): pinning a model version, effort levels, developer
  sub-agents on a cheaper model, and the skills, settings and instruction files
  a Codex or Claude Code role is given.
- [Triage thresholds](triage-thresholds.md): when a stalled publication is put
  to the development manager, and what one work item may spend in review
  rounds, repair grants, re-runs and re-armed merges.
- [Carrying out a triage decision](triage-decisions.md): what `yoyo triage
  rerun`, `repair` and `rearm` do, and what refuses each.

[The configuration index](../../configuration.md) lists the other configuration guides.

## Waiting out a provider that refuses

When the provider reports that a usage limit is exhausted, the run pauses rather
than failing: nothing is cleaned up, the Beads item stays claimed, the worktree
and branch survive, and the developer session is kept so the reissued attempt
continues the same change. This covers both provider invocations a run makes — a
developer attempt is reissued, and a review the provider declined is asked for
again without redeveloping the change or spending a repair attempt. Two settings
bound that wait, both written in Go's duration syntax (`6h`, `90m`, `45s`):

```yaml
execution:
  usage_limit_max_pause: 6h
  usage_limit_in_process_pause: 6h
  usage_limit_unknown_reset_pause: 30m
  server_overload_pause: 90s
```

`usage_limit_unknown_reset_pause` is the interval between probes: how long a run
sleeps before reissuing the attempt and finding out whether the provider will
serve it now. It applies whether or not a reset time was named, which is the
whole of the polling discipline. A limit reported *without* one is not the same
as having no capacity — an exhausted overage allowance reports this way while
the ordinary rolling window keeps resetting on its usual schedule — so the work
is waitable and simply carries no deadline. A limit reported *with* one is
waitable and carries a deadline that is an upper bound rather than a time to wait for: a
reset time is a claim about the provider, and claims go stale in both directions,
because capacity gets bought mid-wait and a rolling window can free room before
the quoted edge. So a run sleeps this interval or the time left to the deadline,
whichever is shorter, and then asks again; a probe into a window that is still
closed costs one refused request and re-parks on whatever the provider now
reports. Every probe spends the same budget as any other wait, so a provider
that keeps refusing reaches the maximum rather than polling forever. The same
interval paces what is sent fresh into a limit with no reset named: a watching
session sends no new developer run, and fires no scheduled role turn, on the
refused model until one interval after the later of the refusal and the last
probe of it, and then sends one as the probe (see
[a limit with no reset is probed on a paced interval](../waiting-out-a-provider-or-network.md#a-watch-session-inside-a-recorded-window)).

The same interval is how often a run asks again when the provider is
[not authenticated or cannot be reached](../waiting-out-a-provider-or-network.md#waiting-out-a-provider-nobody-can-reach),
and how long a watching `yoyo work` leaves a provider nobody can reach before
pulling into it again to find out. That wait spends none of the budget below and
has no maximum: nothing but a person logging in or the network returning ends
it, so there is no bound a run could sensibly stop on.

`usage_limit_max_pause` is the longest a single run will spend waiting **in
total**, across every pause it takes. The budget is per run, not per pause,
because a provider that keeps refusing would otherwise walk a run far past the
configured maximum one individually-acceptable wait at a time. A reset time that
does not fit in what the run has left is treated as no usable reset time: the run
stops and records a blocker naming what it already spent, instead of sleeping on
it. The `6h` default covers the provider's five-hour limit with slack and
deliberately stops short of its seven-day one, because a capacity problem that
would cost days needs a person rather than a timer. Setting it to `0` disables
waiting entirely, so every exhausted limit blocks immediately.

`usage_limit_in_process_pause` is how much of that bound a run will spend
sleeping inside the `yoyodyne` process. It defaults to the same `6h`, so by
default every probe the harness will take is taken here and the run continues on
its own once the limit resets. Lowering it — say to `1h` — makes the process
sleep probes until it has spent that hour on the run and then exit, with the run
still in flight and its deadline recorded. Two things continue that same run,
and either process gets the whole bound again: running `yoyo run` on the same
item, or [`yoyo reconcile`](../waiting-out-a-provider-or-network.md#waiting-out-a-provider-usage-limit),
which continues it itself once the recorded deadline has passed and no process
is serving the wait, so a run left this way does not hold a developer slot
until somebody types the verb.

It is also what bounds a run parked on an operator pause — `yoyo pause`, which
holds everything the harness would spend at every provider-call boundary. That
pause has no configuration of its own and no maximum: what lifts it is the
operator rather than a clock, and time spent held is accounted separately from
`usage_limit_max_pause`, because the provider never refused the run. What it
shares is this bound on how long a single process will stay open waiting, and
the durable park behind it: a run held past the bound exits with the park
recorded, and `yoyo run` on the same item continues it once `yoyo resume` has
lifted the pause. See the README for the whole of that behavior.

The bound is on how long one process stays open for a run, so it counts every
probe that process has already slept rather than each probe separately. Applying
it per probe would bound nothing: a probe interval of `30m` fits under a `1h`
bound however many times it is taken, so a six-hour deadline would hold the
process open for the whole six hours in half-hour slices. It spans phases for
the same reason — a process that waited half an hour for the developer and half
an hour for the review has been open for an hour.

Both paths record the deadline in durable run state *before* any waiting begins,
so a process that dies mid-wait loses nothing and a restart serves the same
deadline rather than retrying straight back into the limit. What each probe will
spend is committed before it is spent, for the same reason, and the unspent
remainder of a probe cut short is given back — so the recorded total is what was
actually waited. `yoyo reconcile` leaves a paused run whose deadline has not
passed alone for the same reason it leaves a repair loop alone: it is not an
interrupted run, it is a run that is owed the attempt it was refused. Once the
deadline has passed with no process serving the wait — the process that was
asleep on it exited on `usage_limit_in_process_pause` — the sweep continues the
run itself, in its own worktree and developer session, and the run's record
says the sweep did. A continuation that comes back without taking the run up,
such as one turned away because the item now waits on unfinished work, is
counted on the run, and the third in a row stops the run for the development
manager with its branch and worktree kept, as on every path the sweep continues
a run by; see
[Waiting out a provider usage limit](../waiting-out-a-provider-or-network.md#waiting-out-a-provider-usage-limit).

A reset time that is unreadable or already in the past stops the run with a
blocker naming what refused it. A reset that is not in the future is refused
deliberately: a limit still declining work while claiming it has already reset
is not describing a wait, and honoring it would mean reissuing straight back
into the same refusal.

A reset beyond what the run has left of `usage_limit_max_pause` — including the
probe a limit with no reset time would wait for — is a wait the harness will not
take, so it records no blocker. The run
ends cancelled, recorded as ended by something outside the work (cause
`usage-window`) with the reset it would not wait for; it gives its claim back, keeps its branch
and worktree, and goes on the development manager's list of stopped runs, which
holds the item until she decides. That holds only while the branch or the
worktree is still in the repository: once both are gone, the run leaves her list
and holds nothing, and the item is pulled again in its ordinary priority order
with nobody deciding anything. It counts toward nothing: not the failure-storm brake, not the
item's review rounds, repair grant, or re-run, and not a watching session's
memory of what it has tried. Where the provider named the
reset, the ended run's record holds more than its own item: a watching session,
including one restarted after the run ended, starts no other work whose run
would ask for the refused model until the reset, and that work keeps its place
in the order. Work on a model the provider still serves goes on being pulled.
Where the provider named no reset, the ended run's record holds the same work
until the next paced probe rather than until a reset, and where it named a limit
over the whole account, every model on that account is held with it.
The item's notes, the run's
ending in `yoyo status` (and its `capacity_blocked` entry), and the channel all
name the window and its reset.

These three settings are not only a run's. A conversation turn you typed —
`yoyo chat`, interactive or `--message` — waits out a refusing provider under
exactly the same bounds and the same polling discipline, because an operator who
has said how long the harness may wait out a limit has said it about every
invocation they pay for. Two things differ. The budget covers the message you
are waiting for rather than one run, across however many rounds that message
takes. And a wait this configuration will not take fails the turn instead of
parking it: a run leaves its deadline in durable state for a later invocation to
continue, and a turn has no such record, so it says what refused it and when the
provider claimed it lifts, and saying the same thing again takes the turn. What
the turn had already done is unaffected either way — tracker actions applied by
a round that finished stay applied, and only the invocation the provider declined
is reissued. The turns the harness takes for itself — a stopped run delivered to
the development manager, a recurring firing, a correction, the Slack sink's —
read none of this and fail on the refusal as they always did, because each of
them already paces itself on it and a `yoyo work` session that slept through a
window inside one turn would be a session choosing nothing for hours.
[A provider refusal outside a run](../waiting-out-a-provider-or-network.md#a-provider-refusal-outside-a-run)
covers what an operator sees while it happens.

`server_overload_pause` is the same discipline on a different clock, for the
other way a provider refuses without judging the work: its own servers are
transiently unable to serve the attempt. That names no reset time at all and
lifts in seconds rather than hours, so a run waits this interval — `90s` by
default — and reissues, rather than parking for the half-hour probe interval a
usage limit uses. Everything else is shared with the paragraphs above: the
deadline is durable before the wait begins, the reissue continues the same
worktree and developer session, and each wait spends `usage_limit_max_pause`, so
an overload that never lifts walks into that maximum and stops with a blocker
instead of reissuing forever. `yoyo resume` releases one of these waits exactly
as it releases a usage-limit wait.

Ordinary transient throttling still never reaches any of this: the provider CLI
retries that itself, and the harness does not duplicate the wait. What the
harness acts on is the terminal result that CLI ends on once its own retries are
spent — an `api_error` reporting HTTP 529 — because the provider has stopped
retrying by then and something has to. An overload is the only terminal
`api_error` that becomes a wait *of this kind* — one on a deadline the provider
named, spending `usage_limit_max_pause`. The rest are covered by
[the relaunch budget](#relaunching-a-run-the-provider-killed) below, and one of
them becomes a wait of the other kind once that budget is spent: a terminal
`api_error` whose detail is plainly a dropped connection —
`API Error: Connection closed mid-response` is the specimen — is then
[waited out on the recovery window](#waiting-out-a-network-that-dropped) rather
than blocking the item.

`yoyo resume <beads-id>` is the one thing that overrides a recorded deadline,
and it overrides nothing else. It moves the next probe to now, for when the
reset has stopped being true — you raised the account's capacity, say — because
the deadline is a claim about the provider and you are the one who can change
what it is a claim about. It never stops the run: a process asleep on the wait
acts on the release within seconds, and the run keeps its claim, its branch, its
worktree, and its developer session. If the provider still refuses, the run
records the new report and waits again, so a premature release costs one refused
request. See the README for the whole of that behavior.

### Serving a turn from a permitted alternate model

Waiting is the right answer for a run and the wrong one for a decision. Once
the model the management roles were configured for closed its
capacity window while the model the developers and reviewers run on still had
one: the deciders stopped, the doers did not, and every item held for a
development manager decision sat behind a role that could not take a turn until
somebody hand-edited three agents onto the other model.

An agent may therefore name one alternate model and be served by it while its own
model has no capacity. It is stated in the agent's own block, beside the model
and the account, and it is off unless the agent says otherwise:

```yaml
agents:
  development-manager:
    role: development-manager
    model: fable
    failover:
      enabled: true
      model: opus
```

`enabled` is `false` for every agent that does not write it, so nothing acquires
this by inheriting a bundle or by upgrading the executable — which agents are
worth serving from a second model is a judgement about the work, and a management
role that has to keep deciding and a developer whose work can wait out a window
are different answers to the same question. Setting `enabled: false` while
leaving `model` in place switches the behaviour off without losing the choice, so
turning it back on is one word. The two keys are read together: a layer that
supplies a `failover` block replaces whatever it inherited whole, rather than
switching failover on over an alternate some other layer named.

Off by default has a price, and it was paid once: for five days
every agent of this project ran on one model, that model's seven-day window
closed with a reset five days off, no agent had turned this on, and nothing
moved for five days. So a project whose every agent runs on one model with no
alternate named is a [`yoyo doctor`](../setting-up.md#checking-the-installation)
warning under `failover`, before any window closes; and while a window is
holding every role, the channel and `yoyo status`
[say so](../reporting/reporting-into-slack.md#the-provider-holding-every-role), naming the reset and
this block as the remedy.

There is exactly one alternate. A list would be a routing policy; this is a
fallback, so the second endpoint either has capacity or the turn waits as it did
before. An agent that enables failover and names no alternate is refused, as is
one that names its own endpoint — a failover to the endpoint whose window just
closed is a second refusal rather than an alternate.

The alternate may name a provider and an account as well as a model, and both
default to the ones the agent already runs on:

```yaml
agents:
  development-manager:
    role: development-manager
    backend: claude-code
    model: fable
    failover:
      enabled: true
      model: second-model
      provider: second-provider
      account: second-account
```

That is there because the window that closes is not always the model's. A whole
provider can decline — an account suspended, a subscription exhausted, the
provider down — and an alternate that could only ever name another model on the
same provider is no answer to that. An agent that names only a model fails over
within its own provider, exactly as it did before these two keys existed.

`provider` and `account` say where an alternate is served, so a block that names
either and no `model` is refused: it says where and never what, which would read
as a configured crossing that can never happen. That holds with `enabled: false`
too — switching failover off keeps a choice already made, and there is none to
keep in a block nobody finished.

A crossing is refused where the file is read if the alternate names a provider
this project does not name, one that cannot be held to the tool access the
agent's role requires, or an account that could not sign that provider in. The
account is the one the agent would actually be served under — the account it
names, or the pool's first that can sign its own provider in — rather than only
the alias the `failover` block wrote down, so an agent that named no account of
its own is refused here too. The same three are asked again at the moment of the
substitution, because which tools a role can use is not something to take on trust from a check
that ran earlier.

A crossing that cannot be resolved when a conversation opens — an account edited
away under a running harness, say — leaves that conversation with no failover at
all, and `yoyo chat` says so on stderr. It is not degraded to a substitution
within the provider: the alternate's model belongs to the other provider, so
asking this conversation's own provider for it would meet an unknown selector at
exactly the moment the fallback existed to save the turn.

**A crossing covers conversation turns and exchange rounds.** An alternate on
the agent's own provider serves its side threads as well; one that leaves the
provider does not, because a side turn is answered on the endpoint the agent is
configured for and there is no crossing for it to take. An exchange round crosses
because its prompt already carries every earlier round, so the other provider is
sent the whole thread and no session; the exchange records the provider and
account that answered. An agent whose alternate names a provider therefore has
its conversation and the questions other roles ask it carried through a window,
and its side turns waiting the window out, alongside the run invocations.
`yoyo agent` says which of the two an agent has.

**An alternate on another provider also stands in for an executable that cannot
run.** Where the agent's own provider's executable cannot be found or started in
the environment the turn is made in — the CLI is not on the PATH this process
was given, or the path `providers.<backend>.binary` names is missing or not
executable — the turn, the scheduled pass, or the exchange round is made on that
alternate instead, and a conversation still opens, saying on stderr which
installation is missing and which alternate is serving it. The substitution is
recorded with that reason and the executable's own account of what was missing,
reaches the channel as a note like any other, and stands for
`execution.usage_limit_unknown_reset_pause` before the agent's own provider is
looked for again. An alternate on the same provider is no answer to this, since
the same executable would start it, so an agent with no alternate on another
provider is never moved: its turn fails with the missing executable and the
[setup that fixes it](../providers/provider-plugins.md#executable-setup-and-precedence).
A provider that starts and reports that it is not logged in is not moved by
this: authentication is checked separately, and is handled as
[a provider that refuses](#waiting-out-a-provider-that-refuses) as before.

What happens on a refused turn:

- The configured model is asked first. If the provider declines the turn for
  want of capacity, the same invocation is made once more on the alternate
  endpoint, and the answer that comes back is the answer.
- Each attempt is priced against the endpoint that attempt actually asked, so
  the cost log says what was spent where rather than billing the alternate's turn
  to the model that refused it. A crossing is charged to the alternate's own
  account and provider, which is the subscription the money actually left.
- The endpoint the turn would move onto is checked against the tool access the
  role requires before it is moved. A substitution can never put a role on a
  provider whose sandbox cannot hold that tool access — a reviewer needs a provider
  that enforces read-only access, and a developer one that can scope writes to a
  worktree — and a substitution that would is refused with the tool access named,
  leaving the turn to take the refusal it would have taken anyway.
- **A crossing rebuilds rather than resumes.** Every turn but the first resumes a
  provider session, which is why a later turn's prompt carries so little: the
  session already holds the picture, the operator's earlier messages, and what
  the role has said. A session belongs to the provider that issued it, so a turn
  served on another provider has nothing to resume. What it is handed instead is
  assembled from the conversation's own durable record — the picture it is working
  from, and the exchange its event log holds — with no session identifier anywhere.
  The log carries both sides: each of the operator's messages is recorded by the
  harness before the role is asked to answer it, redacted and bounded exactly as
  the reply is, so the reconstruction replays the exchange in order with each side
  named. A conversation begun before the operator's side was kept has replies with
  no message before them, and the reconstruction says so and tells the role to say
  when that leaves it unsure rather than to fill the gap in. A crossing that could
  not be rebuilt is refused before it is attempted, and the turn takes the refusal
  it already met.
  The turn after a crossing crosses back the same way: the session on the record
  belongs to the provider that served the crossing, so it is not sent, and the
  context is rebuilt again for the provider the agent is configured for.
- The substitution is recorded in the same per-product usage-limit log every
  refusal outside a run is recorded in, carrying the endpoint that was refused and
  the one that served — both providers where the turn crossed, because two
  providers can spell one model name. The conversation's own record keeps the
  whole endpoint that served each turn, and `yoyo chat` says so at the prompt.
- While that refusal stands, the next turn goes straight to the alternate rather
  than paying a refused invocation to rediscover a window the harness has already
  watched close. Affinity is the configured model's: the first turn after it
  stops standing asks it again, so a substitution lasts a window rather than
  becoming a quiet permanent move.
- How long it stands is the provider's reset time where the provider named a
  usable one. Where it named none — or named one already in the past, which
  describes no wait at all — what stands in for it is
  `execution.usage_limit_unknown_reset_pause`, the same interval a run waits
  before probing an undated limit. So an undated outage is a sequence of windows
  one probe interval long rather than one window of unknown length, and the
  configured model is asked again at the top of each.
- The substitution reaches the operator's channel as a note. Nothing stopped —
  that is the whole point of it — but an agent answering on an endpoint the
  operator did not configure it for is a change to what the work was produced by.
  A crossing says which provider produced it and that the context was rebuilt. It
  is said once per window rather than again while one stands, which for an undated
  refusal means once per probe interval: a six-hour outage the provider never
  dated is said around twelve times at the `30m` default, not once per turn.

An agent that has not enabled failover behaves exactly as it did before: one
invocation, under the model it named, and a refused turn recorded as the stoppage
it is — which a turn you typed at `yoyo chat` then
[waits out on that model](#waiting-out-a-provider-that-refuses) under the
settings above, and a turn the harness took for itself fails on. So does an
agent whose alternate is refused too. A run's developer and reviewer invocations
are not covered by this and still wait their window out on the settings above;
what this covers is the turns an agent takes — the conversations, where a
decision nobody can make stops everything downstream of it.
### A conversation too long for its provider session

A conversation's provider session grows with every turn, and a long-held one can
outgrow what the provider will take: it refuses the turn as too long (Claude
Code's `Prompt is too long`, its API's `request_too_large`, Codex's
`context_length_exceeded`), or the compaction that would have shrunk the session
fails. That turn is not failed and the conversation is not replaced. The session
is set aside and the same turn is asked once more in a fresh provider session,
under the same conversation identifier, with its recent context rebuilt from the
record exactly as [a crossing](#serving-a-turn-from-a-permitted-alternate-model)
rebuilds it: the picture the conversation is working from, and the most recent
80 messages of the exchange. The reconstruction tells the role why it has no
session, so it knows the earliest of what it said is gone. Nothing else about the
conversation changes — its agent's memory, its report position, and its picture
carry over as they are.

The conversation's event log records a `session.replaced` event naming the
session set aside, the endpoint that refused it — the alternate's, where failover
had moved the turn — and what the provider said. A reply the provider did not flag
as a failure is read as this refusal only when the provider's notice is the whole
of it, so a role that merely mentions one of these errors is never mistaken for
one. The session is cleared on the record before the fresh attempt, so a fresh attempt that is refused too fails
that turn only, and the next turn rebuilds again rather than resuming the session
that was refused. A turn is given one fresh session, not a loop of them.

A rebuilt conversation is also checked against the selected adapter's input
limit before it is sent, with five percent left for framing. Oldest replayed
messages are dropped first and their omission is named to the role; current
instructions and evidence, memory, decisions and docket records are preserved.
Codex's 1,048,576-character bound includes the role contract and inspection
instructions its adapter adds. If the endpoint nevertheless refuses for request
size (`input_too_large` or `request_too_large`), the turn gets one shorter
reconstruction before it can fail. This also applies to the memory-save turn
before compaction and to the receiving endpoint on failover. A save refused on
the old session retries from the durable record; its writes are recorded before
the waiting message continues. A capacity wait retains the shortened request
and its spent size retry; an intervening turn rebuilds from the latest record
with the reduced history allowance. If that reconstruction fails, the error is
returned and the recorded replacement's event position is kept. Once no old
messages are left to drop, the briefing's documents give way, shipped
documentation first and specifications last, and the role is told which and how
to read them; the role's instructions, the standing goals, the current work and
the turn's own evidence never do. These bounds belong to the adapters and add
no configuration key.
See [request size protection](../conversation/how-fresh-the-picture-is.md#how-fresh-the-conversations-picture-is-and-how-to-refresh-it) for the
compaction and refusal behavior.
## Relaunching a run the provider killed

Not every way a provider ends an invocation is a refusal it names in advance.
Sometimes it dies: the API answers with an error its own retry ladder did not
outlast, or the connection carrying the response goes away before the reply is
finished — `API Error: Connection closed mid-response`, which quotes no HTTP
status because nothing answered. The work was never judged and nothing is wrong
with the change. Rather than failing, the run relaunches itself:

```yaml
execution:
  transient_relaunches_before_blocking: 2
```

The dead invocation is reissued in the same worktree and the same developer
session, so an attempt that died mid-response continues the change it had already
started rather than deriving it again. No wait is attached, because there is no
condition to wait out: a dropped connection is already gone, and the provider's
own retries are spent before the harness sees the terminal.

A stream that ends one invocation twice spends the same budget only where its
first ending cannot be trusted. An invocation's answer is its first terminal
when that terminal reported no failure, named how the invocation ended, and
carried the text it ended with: a later terminal is then recorded in the run's
event log as an anomaly and asks for nothing. Where the first terminal was not
that, neither ending can be told apart from the other — a subagent's completion
carrying a terminal's marks is read as the invocation's, so the run's own ending
arrives looking like the duplicate — and the invocation is asked again rather
than published. Both endings stay in the run's event log either way. A stream
the harness genuinely cannot read still fails the run.

One budget covers both provider invocations a run makes. A review the provider
killed is asked for again on the same count, without redeveloping the change,
because what the budget bounds is how much of the provider's weather a single run
absorbs rather than how often either role is asked. Nothing is handed back to the
developer, so a relaunch spends no repair attempt.

Relaunches are counted in durable run state before each one begins, so a process
that dies mid-relaunch resumes against the budget it had rather than a fresh one.

Setting the bound to `0` buys no relaunches at all: the first provider death is
the last, and the run stops there. It is **not** an opt-out of
[waiting a dropped connection out](#waiting-out-a-network-that-dropped), which
is a different rule and is not configured — a death that is plainly a reset
connection is waited out on the recovery window at `0` exactly as it is at `2`,
because what the operator ruled is that the harness never fails outright on
anything that can recover. What `0` decides is how much of the provider's
unclassifiable weather one run absorbs before it stops.

What happens once the budget is spent depends on what killed the invocation. A
death nothing can classify stops the run and records a blocker on the work item
naming the provider's own last message. A death that is plainly a dropped
connection does not: it is
[waited out and asked again](#waiting-out-a-network-that-dropped) past the
budget, on the backoff every other transport failure gets, and only a run that
spends the provider's thirty-minute window as well stops. This budget is the right bound for provider
weather nobody has classified; a reset connection is not that, and stopping on
one is what once cost four runs their finished work in one day.

What else that blocker says depends on what the run was carrying, because a
provider dies during a repair attempt as readily as during the first one. A run
nothing had judged yet says plainly that no check failed and no reviewer asked
for repair. A run killed inside its repair loop names the repair attempts it had
spent, the failing check, and the findings it was answering, and says the
provider stopped it rather than that verdict — the evidence is unresolved rather
than dismissed.

A refusal that would stand is never relaunched. A terminal `api_error` quoting a
4xx status — a malformed request, a key that is not permitted, a limit the
provider is enforcing — earns the identical answer on the next attempt, so it
fails the run as it always did; so does a 529, which is a wait rather than a
relaunch, and so does any terminal the API did not report at all. An invocation
ended twice whose first ending cannot be trusted is the one thing outside the
API's own errors that still relaunches, because it is not a verdict on anything;
one whose first ending can be trusted is answered by it, as
[when the provider dies mid-run](../waiting-out-a-provider-or-network.md#when-the-provider-dies-mid-run) says.
## Waiting out a network that dropped

A run touches somebody else's network at its most expensive moments: it pushes
the run branch, opens and updates the pull request, reads where the remote target
branch stands, asks the forge to merge, confirms the merge, deletes the merged
branch, catches the local branch up, and makes every provider invocation over
it. It ends by writing to the tracker, which is not a network but is a store
other processes are writing to, and a `bd` too busy to run judges the work no
more than a reset connection does.
**A failure at one of those whose class says the next attempt may well succeed —
a connection reset, a network drop, a transport-level refusal — is waited out and
asked again rather than recorded as terminal.**

The rule is the operator's, and what produced it is four runs killed in one day,
each at its final publish or integrate step, each by one
connection reset, each with the work already completed and some of it already
reviewed. The
[intake hold](watching-and-waiting.md#watching-instead-of-draining) then held the whole line three
times, because the blocked runs came one after another.

**There is nothing to configure.** Each wait is the sum of the two before it —
1s, 1s, 2s, 3s, 5s, 8s, 13s — capped at half an hour and reaching that cap after
about seventy minutes, and each boundary gets a two-hour window of its own, which
is about twenty attempts. The numbers are the harness's and the same for every
product, exactly as the [watching session's](watching-and-waiting.md#watching-instead-of-draining)
retry of a tracker it could not read is: what they measure is how long a
connection that comes back takes rather than anything about a project. Each
boundary has its own window because a network that dropped a push says nothing
about a merge. The AI provider's window is shorter: thirty minutes on the clock from the first wait, because every ask there is a full paid invocation. The last wait is cut to end when the thirty minutes are up, so the provider is asked once more then. A run still dropping after that stops outside the work, with its change kept and nothing charged, and its blocker names the AI provider, how many times it was asked, and the thirty-minute window. A drop met more than thirty minutes after the last wait ended begins a window of its own.

**Nothing that is an answer is waited on.** An authentication failure, a merge
the forge refused, a protected branch whose requirements are unmet, a conflict,
and any 4xx all earn the identical answer next time, so they are reported as
promptly as they always were. So is a failure whose class the harness does not
recognize: the set is deliberately small, and anything outside it keeps exactly
the behavior it had. The full list of which failures are tried again and which
are final is the architect's, and this does not wait on it.

**Every wait is recorded before it is taken**, on the run itself, with the
boundary, which attempt it was, the interval, and the failure it waited out. So a
process that dies mid-wait comes back to the window it had already spent rather
than to a fresh one, and a run that waited a network out and finished says so on
the work item rather than merely looking slow. A window that runs out escalates
rather than going quiet: what the boundary would have produced is produced — an
outstanding publication, a blocker on the item — with the attempts and the time
in front of it.

A role's conversation reaches the same store, and its calls are under the same
rule with the same numbers: a triage decision, an admission, a note, a closure,
and the reads they depend on are waited out and asked again, with one window per
operator message shared by every call in it, each wait recorded on the
conversation as a `tracker.retried` event, and only a call that spent the
window reported the way it always was. Nothing about that is configured either.

[Waiting out a network that dropped](../waiting-out-a-network-or-tracker.md#waiting-out-a-network-that-dropped)
in the guide to waiting out a network or a tracker is the same thing said for
an operator reading a run, and says what the conversation shows on screen while
it waits.
