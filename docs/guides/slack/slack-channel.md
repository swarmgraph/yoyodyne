---
id: slack-channel
kind: guide
title: Reading the Slack channel
covers:
    - internal/slack/sink.go
    - internal/slack/feed.go
    - internal/slack/heartbeat.go
    - internal/slack/stall.go
    - internal/slack/catchup.go
    - internal/slack/claims.go
    - internal/slack/capacity.go
    - internal/slack/provideroutage.go
    - internal/slack/improvements.go
    - internal/slack/titles.go
    - internal/slack/failingtasks.go
    - internal/slack/interventions.go
    - internal/slack/api.go
    - internal/slack/state.go
checked_at: 3d67bc6a2eaaa1e9e34afacdba35a3465db58c57
built: built
parent: slack
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-26T06:25:30.955308Z
    reason: The guide said a restart does not repeat what it already said. The code (internal/slack/sink.go header and advance) posts a message and then advances its cursor, so a process stopped between the two repeats one message; the slack document calls this chosen by design. Reworded the sentence, softened two neighbouring once-only claims, and replaced the coined words the document check refused (operator hold, usage window, wedged, cadence).
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-26T06:25:30.955308Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 93, for document-93.1 under the automatic approval policy
---
# Reading the Slack channel

Part of: overview > slack

This guide is for the person reading the channel a project reports into: what
the harness posts there, in which thread or at the top, at what severity, what
the marks on each thread's first message mean, how a sink that was off catches
up, and what the channel does not do. Setting the app up is
[setting up Slack reporting](slack-setup.md); replying to it is
[talking to the harness from Slack](slack-steering.md).

## What it posts

Each thread is headed by the item it is about — its identifier and what the item
is called, as `<item id> — Slack thread headers carry the item's title` —
so a channel scrolls as a list of subjects rather than a list of identifiers. The
title comes from the durable record whatever opened the thread was read from.
Where that record carried none — an item whose first appearance in the channel is
its priority changing, which is every item admitted before you had a channel —
the tracker is asked what the item is called, once, as the thread is opened. A
tracker that will not answer costs that header its title and nothing else: the
thread opens either way. Threads that are already open stay exactly as they are.

The header is the only place a work item's identifier appears. **Every message
inside a thread names the work in words** — `Re-arm the dropped-merge check`, not
`<item id>` — because the header above it already carries the
identifier, and an item nothing has ever recorded a name for is said as *this
item* rather than as its slug. That holds for every item a message mentions: a
decomposition lands in the thread of the item it created, and says that item was
cut out of a larger one rather than naming that larger item's slug, because the
record keeps its identifier and nothing that says what it is called. Which item
that was is in the tracker and in the durable record. **No conversation identifier is posted at all**: the
record still carries it and `yoyo status` still reads it, but it is not something
anybody reading a channel does anything with. **No directive identifier is posted
either**: what you get for a reply you typed is the reply read back to you and
what it does to the work, and a slug in an acknowledgment is the one thing in it
you would have to go and resolve. The record still carries it, and
`yoyo directive list` is where you read it. What a message does carry — in words
where the sentence needs it, and in italics under it — is what you would follow
rather than look up: the run, an exchange, the pull request. And **the reasoning
a role wrote into the
tracker is one sentence here**, with the message saying that the rest of it is in
the item's record: the argument is written for somebody weighing the decision in
the tracker, and a paragraph of it under a one-line fact is what makes a channel
go unread.

Into the work item's thread, as they happen:

- the item arriving in the backlog: **admitted, with the goal it serves**, or
  decomposed out of the item above it, said by the role that did it
- work you approved from a proposal, admitted with the goal it was proposed under
- a goal recorded on an item already in the queue, and an item's priority changed
- the run starting, **carrying the reason that work item was selected**
- the checks passing or failing — passing said with what the check stage spent
  of its bound, so a slow stage is visible before the run the bound stops
- a change refused before its checks for touching a
  [protected path](../configuration/protected-paths-and-proposals.md#protected-paths-in-a-developers-change)
  the item does not grant, said by the developer as a `warning` for the reason a
  failing check is one — a repair round is being spent. It names the refused
  paths, what the item grants, and the `protected-path grant:` line that would
  admit them, so a reader watching a repair round happen sees why without
  opening the item's notes. It is said once per refusal, as the round it bought:
  the same paths refused again on the next attempt are a second round spent, and
  are said again; a refusal that finds the budget already spent buys no round,
  and it is the blocker line below that names its paths
- the reviewer's verdict, approved or sent back for repairs
- the promotion onto the target branch
- the pull request, a merge the forge queued, and the merge itself
- a merge that is not going to happen — the forge refused it, usually because
  the remote target moved under the run, or gave up on one it had queued — said
  as a `warning`, because nobody chose it and nothing else in the record says it:
  the change is promoted, the thread reads as landed, and what is left is a
  publication waiting on a person
- what the landing checks made of the commit the run landed, once the run is
  over: a green landing is an ordinary fact in the thread; a red one is a
  `warning` naming the check that failed and the item the harness filed for it,
  because it is the target branch broken by a change that passed every check, which
  nobody finds out about on their own; and one the checks could not run over
  is a `warning` too, because a landing nobody verified reads as green to
  anybody who was not told. See
  [where the whole suite runs](../configuration/where-checks-run.md#where-the-whole-suite-runs)
- the run waiting — an exhausted usage limit, an overloaded provider, the
  operator's pause (`yoyo pause`), an unresolved directive — and the run carrying
  on afterwards. A run waiting out an exhausted usage limit is said as a
  `warning`, because it means hours in which nothing will happen for a reason
  nobody chose; the other three are ordinary facts, since an overload lifts in
  seconds and a pause or a directive is waiting on the person reading the channel
- a turn served by a model other than the one it asked for, said as a `note`:
  nothing stopped, which is the point of it, and it is said because an agent
  answering on a different model is a change to what the work was produced by. It
  names the model that would not serve, the one serving instead, and — in the
  cause — which of the two reasons it was: the configured model's capacity being
  used up until a reset time, or a pinned version this provider has not got. It is
  said once per period rather than again while one stands, where a period is the
  provider's own reset time or, for a refusal the provider never dated and for
  every missing version, `execution.usage_limit_unknown_reset_pause`. See
  [serving a turn from a permitted alternate model](../configuration/recovery.md#serving-a-turn-from-a-permitted-alternate-model)
  and [pinning an agent to a model version](../configuration/agent-models.md#pinning-an-agent-to-a-model-version)
- the blocker that stopped a run, if one did, said at the severity whoever moves
  next and whatever stopped it warrant — `critical` only where that is you: a
  cause somebody has to fix on the machine, such as a target branch that
  diverged from the remote's, a credential the remote refused, or a primary
  checkout holding uncommitted state. A stoppage the environment caused that a
  role or the harness moves next — a lost race for the target, a replay the
  harness killed, a tracker or forge that did not answer, a provider usage limit —
  is a `note`, and stays in the item's thread. One the work caused — findings
  nobody repaired, a check that kept failing, paths the item never granted, a
  replay that conflicted — is a `warning`, at the channel level, because it is the
  development manager's real decision
- the run ending any other way — failed, cancelled, timed out — said in that word
  rather than in one word for all of them. A run the harness could not carry and
  one it stopped on time are `warning`s, because nobody chose either; a
  cancellation is an ordinary fact, since somebody did. Every one of these lines
  and the blocker line above also say what remains of the change — work
  preserved, work removed, or no artifacts recorded — because the attempt being
  over says nothing about whether the work is
- every report an agent filed against that item, as the agent wrote it
- a question the harness filed about whether that item belongs in an epic, or
  about it holding up a member of one from outside, being answered: the answer,
  any words given with it, who gave it and when, as a note, so the thread no
  longer reads as though the question waits
- every change an agent proposed to a document it does not own, with the
  argument it made for it
- the item having sat claimed with nothing working on it until the harness gave
  it back — a run killed with its claim still standing — said once as a
  `warning`, shown at the top of the channel as well as in the thread, because
  the item had left the ready queue and nothing else in the record says the
  line was idle behind it. It is not sent to anybody directly: the harness has
  already put it right and nothing waits on you. What follows it is the run
  that starts again, which says so itself. See
  [claims with nothing working on them](../why-work-is-not-starting.md#claims-with-nothing-working-on-them)

At the top level of the channel, unthreaded, goes what is about the whole line
rather than any one item: intake being held and released by the operator, the
operator pausing and resuming all harness activity, and a block of tracker actions
the harness refused whole, said as a `warning` with the role that asked, how many
actions it asked for, and the refusal itself, because none of them happened and
the role that asked for them believed they had. That one is a `warning` rather
than a `critical` because the harness is about to try to repair it: it hands the
refusal back within the same message, or wakes that role's own conversation once
where the message had no round left, and the role re-issues the actions itself.
The second line is what you get when that did not work — a second block refused
with the first still unanswered, or the round it was handed back in or the woken
turn answering without asking for any tracker action at all — and the message
says which of those it was. It is a
`critical`, because the actions are still lost, the harness has stopped trying,
and nothing further is scheduled.
A line of one of the harness's own logs that the sink cannot read goes here as
well — a write a crash tore, or a record written by a build newer than the
sink's — said once, as a `warning` naming the log and the line, with the
decoder's own words. The sink keeps that line's place and carries on to the
records after it, so one torn write costs one message rather than every message
behind it for as long as the line stands; what the line held is not said, and
the file is yours to look at.
Burying those in one item's thread would misfile them. A channel catching up on a backlog too deep to replay posts
its digest here too, for the same reason: it stands for messages that were going
to appear at this level, and one line saying how many is what both you and the
workspace want out of four hundred.

A report the harness sends you directly that names no work item, such as the
question whether a document epic mode keeps waiting should land now, opens a
thread of its own, headed *A question for the operator* and what it is about.
It is shown at the top of the channel as well, because it waits on you, and the
direct message goes with that post, once: a restart does not normally say either
again. Once you answer it the answer, and who gave it, is said in that thread as a
note.

Two things look like they belong in that list and do not, and both are the same
case: no item, so no thread, so saying them at all would mean saying them at the
top of the channel — which puts the messages with the least attached to them in
the loudest place there is.

**Proposed work you turned down** is the first. Nothing was created, so there is
no item and there never will be one, and what a message would tell you is what
you have just decided. It is in the durable record and `yoyo` reads it back.

**A report an agent filed against no work item** is the second. It is kept in the
report store, which is where every report is kept, and reaches you the way the
rest of them do: in the pile the Lead Product Manager is handed each turn, worst
first, until somebody records what became of it. A `critical` one is the
exception and is posted, because something already wrong is what you asked to be
told wherever it is.

That list is what is *addressed* to the channel rather than everything that
appears in it: a thread reply is shown there as well when what it says is
important or needs you, which is what the rule below does.

A provider refusing the harness for want of capacity goes there too, wherever it
happened. The harness asks a provider for work in three places, and each one
accounts for a refusal:

- **inside a run**, for the developer attempt or the review — the run parks, and
  the park is what is posted, in that item's thread
- **a conversation turn** with any role, which has no run to park
- **an independent `yoyo review`**, which uses the same reviewer with no run
  around it

The last two record the refusal themselves, and it is posted here as a `warning`
naming what was stopped and, when the provider quotes one, when the limit lifts.
Without it an exhausted limit reaches only whoever typed the command, and hours
of silence with a known cause look exactly like a quiet queue.

A watching `yoyo work` session is not a fourth place. It reads the tracker and
starts runs, and makes no provider call of its own, so a limit it meets is met by
a run it started and said by that run parking. That the list above is the whole
list is checked rather than asserted:
`TestEveryProviderInvocationAccountsForAnExhaustedLimit` sweeps the tree for
every provider invocation and fails on one that has no account of what an
exhausted limit does to it — so teaching selection, or anything else, to ask a
provider something arrives with a failing test rather than with a process that
goes quiet and says nothing.

What a watching `yoyo work` session is doing goes to its durable log rather than
to the channel, with one exception. Opening, a poll that started nothing,
resuming, ending, and stopping to be restarted onto a newer build are the poll-by-
poll narration of a process that spends most of its life saying nothing, and they
were 473 of the 2,250 posts an operator survey counted. `yoyo status` reads them
back, and nothing posts them. The exception is **a held intake braking the
session**, which is a `warning` at the channel level because it needs somebody:
the line has stopped and stays stopped until intake is released.

What that leaves is a session that quietly went away, and two messages below
cover it from the same log: the hourly line names a session that has stopped as
soon as there is work it would have started, and the stall alarm covers the case
where it died having recorded nothing at all. Over an empty queue neither says
anything, which is the healthy quiet this is deliberately silent through.

**And one thing is a state rather than an event.** Everything above is said once,
when it happens, which is right for a narrative and wrong for a night: intake
held at 00:02 and a session that stopped at its budget both said so, correctly,
and then nothing said anything for ten hours that could be told from a healthy
quiet queue or a dead sink. So a line that is **choosing nothing while work is
ready** says so again while it stands — every `--heartbeat`, an hour by default —
naming what stopped it, how long that has been true, how much ready work a
run could have been started for behind it, and how many promotions are waiting on
the forge to publish them:

> Nothing is being chosen on this product: intake is held — the harness held
> intake after runs kept blocking, for 10 hours now, with 4 items ready to pull
> and one promotion awaiting the forge.

For an idle watch session only the ready items with [no reason on
record](../why-work-is-not-starting.md#why-each-ready-item-has-not-started) count,
so a session whose every ready item waits for something says nothing here.

Five states count: the operator pausing all harness activity, a held intake
(whoever held it), a watch session that has found nothing it can start, a watch
session whose last read of the harness's store failed and is being retried, and
no watch session running at all. A retried read is never said as a session that
found nothing: the queue was not read, and the move is the harness's, which reads
it again until the store answers or the session gives up and stops. Each
closes on who it is waiting on, in the words `yoyo status` puts on its
attention line — for a held intake, the hold's own:
yours for one you placed, the development manager's or the harness's for one
the brake is working — naming which summons-and-probe cycle it is on and at
what cycle the harness stops asking — and the Lead Product Manager's once it is
escalated, by her or by the harness at that bound, with you told once,
directly, when that happens. That last one is the one state here that gets
louder as it stands: a `warning` while it is young and `critical` once it has
stood two hours, until intake is released — in the channel only, tagged to
nobody, because the brake never summons you. It stops the
moment the state clears, and says nothing about the clearing — the release, the
session opening, or the run it starts says that itself.

The count of promotions is the second thing that makes it speak, and it is there
because a **dropped merge** is said once, as it happens. A reader who was away
for that message has nothing else that would ever tell them: the change is
promoted, the thread reads as landed, and the pull request sits on the forge. So
the count comes back with the line while the publication stands, and a line with
nothing ready at all says so as long as there is one. It is the same derivation
the attention line of `yoyo status` names each of them on, so what the count says
is waiting is what the terminal lists, with who it is waiting on against each; and
it stops counting a publication the moment the forge records the merge, which
[`yoyo reconcile`](../recovering-interrupted-runs.md) writes onto the
record whether the harness made the merge or somebody made it by hand.

It is otherwise deliberately narrow about when it speaks. A run in flight is not
a stalled line, so nothing is said while work is visibly moving. A product nobody
has ever watched is not one either: running items by name is a queue you are
choosing to keep, not a harness waiting on you. And **an idle line with nothing
ready and nothing waiting on the forge stays completely silent**, which is the
whole point — silence has to keep meaning nothing to do, so that the times it
does not are worth reading. Turning it off is not offered, because what that buys
is silence that means waiting on you; how often is `--heartbeat`.

**And one thing is the absence of a state.** All five of those are read from
something a process wrote down, which works only while that process is alive to
write it: a watch session that crashes writes no stop, and one that gets stuck
goes on recording that it is watching. So the harness watches for nothing having
happened at all — no run started for ten minutes, work a run could be started
for, and no hold, full machine, run in flight or provider usage limit to account
for it. That is recorded against the product by the two commands that take the
reading — [`yoyo work --watch`](../work/decisions-and-watching.md#noticing-that-nothing-is-starting) as
it polls, and [`yoyo reconcile`](../clearing-up-after-interrupted-runs.md) on
every sweep — rather than by this process, and the sink sends the record to
whoever you grant `direct-work` as a direct message, tagged to them by member id
in the channel — and again every `--heartbeat` while the stall stands, never
once per check, as a warning while it is young and critical once nothing has
started for two hours. The sweep is run for you by the product's supervisor, on
its [maintenance pass](../supervisor-passes.md#the-supervisors-maintenance-pass) every
`services.maintenance.every`; you schedule `yoyo reconcile` yourself only where
that part is off or no supervisor is running:

> Nothing at all has started on this product for 1 hour, with 3 items ready to
> pull: 33 of the 47 admitted items are awaiting carry-out of decisions already
> recorded. The session choosing work last recorded idle at
> <date> 19:05 PDT, and has said nothing since. Next: the harness's — the
> decisions are recorded, and what is outstanding is the harness acting on them.

The two counts are two readings. The first is the ready items with [no reason on
record](../why-work-is-not-starting.md#why-each-ready-item-has-not-started) for
not having started, which are what makes this a stall. The second is the last
poll's own account of every admitted item it looked at, most of which wait on
somebody. Seeing both is what tells a queue nothing will pull from a queue
nothing is pulling.

**The cause is the last poll's own, rather than this message's.** A session that
starts nothing records what it passed over and why — awaiting a decision,
awaiting carry-out of one already recorded, waiting on work or until a time the
development manager decided to wait for, parked, carried in a conversation,
sequenced behind a run, waiting out the provider's usage limit — and this reads
that account rather than working out a second one from the silence. The first two
are named apart because they are two different people to go to, and the message
above is the case that says why: the development manager had decided all
thirty-three of those stoppages, and a sentence that sent the operator to her
cost days. The two used to be derived separately and disagreed: once the
alarm said nothing accounted for an hour of quiet while the session's own idle
line, in the same log, held the whole accounting.

**An account a start overtook names nothing.** Where no poll left an account — a
session that stopped cleanly, or one that never idled — the message says the
cause is something the record does not name, and the move is the operator's. The
same is true where something started after the last poll and the line then went
quiet: the queue has not been read since it moved, so that account is not stated
as the present cause and the message points at the chooser instead.

**A named cause is not evidence that the chooser is alive.** A session that
died while idle polled after the last thing that started, so its account survives that
bound and is named — and it is the right answer about the queue, because those
items really are held. What says whether the process is still there is the
chooser's last word in the same message: "last recorded idle at
<date> 19:05 PDT, and has said nothing since" is a session to look at
whatever the queue is holding.

The chooser's last word is the other thing to act on: a session whose last word
was `stopped` wants starting, and one still claiming to be watching wants killing
first. When it clears the record closes and the channel hears nothing — the run
that started says that itself — and
[`yoyo status`](../why-work-is-not-starting.md#when-nothing-happened-at-all) reads the whole
history back afterwards, which is the only place it exists.

**Ten minutes is a default, and `--stall-after` on either of those commands is
where it is changed.** The threshold is on them rather than on this process
because everything on this page is optional: while the sink was the only thing
taking this reading, a product that never turned Slack on recorded no stalls at
all, and those are the installations least able to notice a harness that has
stopped. So the harness's own loop takes the reading as it polls, the sweep takes
it for the case that loop cannot see — itself being dead — and this reports what
they recorded. `yoyo slack --stall-after` is still accepted so a launcher passing
it starts a sink; it decides nothing, and the sink says so when it is given one.

**The sink says where the reading is taken, every time it starts.** Two lines, on
stdout, whatever the flags were: that stalls are noticed by those two commands and
not here, and that a machine running neither records none. It is unconditional
because losing the watchdog looks like nothing at all from a channel — a product
with no stalls and a product nobody is checking read the same — and an
installation that had one before this changed must not lose it quietly.

A watching session holds to the threshold exactly, since it takes the reading
itself. Where the session is the thing that died, how long a stopped harness can
be quiet is the threshold *and* how often the sweep runs, so set those two
together — a sweep every half hour makes a ten-minute threshold mean half an hour.
Set the threshold wider on a machine whose gaps between runs are legitimately
long; there is no way to set it to nothing, because what that buys is silence that
means the harness is dead.

**Nothing on this path may ask a model anything.** Every watcher the harness has
that does — the development manager's sweep, any role turn — pauses when the
provider's usage limit is reached, so a watchdog built on one sleeps through exactly the
silence it is there to notice. Both halves are plain Go reading durable files,
which is what keeps them working through a usage limit; and noticing is all either
does. Restarting whatever died is the session's own bounded exit and the
supervisor that starts it, not this.

**The provider's usage limit is not a stall, and says so instead.** When a run
comes back parked on an exhausted usage limit, the watch session records entering
that limit and the time the provider said it lifts, and every surface reads that
as the accounting it is. The channel gets one note per limit rather than the
alarm above, and nobody is messaged directly:

> Paused on the provider's usage limit until <date> 06:43 PDT. Nothing has been chosen on
> this product for 30 minutes; nothing has stopped and nothing is waiting on
> anybody, and the harness asks again when the limit lifts.

**The cause is the first words.** That is the acceptance the operator wrote for
this rather than a house style, and the page before it failed exactly it: the alarm led
and the cause was left to archaeology. It holds for every message this state
produces — the note above, the refusal `yoyo status` prints against work it is
holding back, and the banner `yoyo status` opens with while the limit stands.

That distinction was bought: a session once waited out a limit of an hour and
a half, the alarm fired at half an hour saying nothing accounted for it, and
somebody was paged for a machine doing exactly what the provider had
told it to. The limit accounts for the quiet only until the time the provider
named — a session still choosing nothing after that is a stall again, which is
what keeps this from being a way to switch the watchdog off. It is also why the
limit is not one of the five heartbeat states above: it has this message, and a
second one saying the same silence with the cause second would be the thing the
acceptance rules out.

A run in flight quiets it as well, and only while that run is
still moving. That distinction is the difference between this working and not:
a killed run leaves a record saying it is in flight until
[`yoyo reconcile`](../recovering-interrupted-runs.md) settles it, so
reading "in flight" as "working" would silence the watchdog for exactly the
crash it is watching for. What separates the two is the run's own record — a
working run stamps every provider event onto it as it goes — so a run whose
record has not moved for an hour stops accounting for the quiet. The hour is
well clear of anything a live run does: an invocation that emits nothing for
five minutes is stopped as stalled, and the slowest legitimate wait, a provider
usage limit, probes every half hour.

Reading what is ready costs one local tracker (`bd`) read, and never on the path
of any run. One thing here wants that number now — the waiting line above, which
asks at most once a `--heartbeat` — because the watchdog's own read went with the
watchdog: a watching session takes it at most once per `--stall-after`, the sweep
takes it at most once per sweep, and both only where nothing else already accounts
for the quiet. A held line, a full machine, a run still moving and a standing
provider usage limit each answer without it and cost nothing. A drained queue
does not: nothing but the tracker can say the queue is drained, so a perfectly
healthy idle product pays that one read per reading, and what bounds the cost is
the threshold and how often the sweep runs rather than anything inside the reading. A
tracker the sink cannot read — no `bd` on the machine it runs on, say — costs that
one message: the sink says so in its own log and asks again at the next interval,
rather than guessing a number in either direction, and the sweep reports the same
refusal the same way.

What checking less often costs is promptness rather than the stall: a stall is noticed at
the first reading after the threshold has passed — the next poll of a watching
session, or the next sweep where the session is what died — and it closes at the
first reading after it clears. The moment recorded against it is when the harness
last started something rather than when anybody noticed, so the event says how
long nothing happened whatever the noticing cost.

**And one thing is not about the work at all.** A project generated from a
built-in template records what that template supplied, and
[`yoyo config drift`](../configuration/setup.md#extending-a-built-in-bundle) reports
every value the template has improved since that this project never edited.
`doctor` and `config validate` say the same thing as an aside — but all three are
commands somebody runs, and a harness left running for a fortnight runs none of
them, so a fix the template has since made to a persona sits unheard. So the sink
says it: one message per reading that finds something new, in the channel only,
since nothing in it waits on anybody and a direct message is kept for a step
that waits on you. A reading that finds one
improvement says it with both its values:

> builtin:v1 has improved agents.developer.model, a value this project has not
> edited: it was "sonnet" and is "opus" now. Nothing has changed and nothing is
> waiting on anybody: `yoyo config drift` shows agents.developer.model beside
> everything else the template moved, and it is adopted by hand or not at all.

A reading that finds several — the first one on a project many template
revisions behind — says them together, counted and the first few named, rather
than sending one message each:

> builtin:v1 has improved 12 values this project has not edited:
> agents.developer.model, agents.reviewer.model, checks, execution.poll,
> execution.heartbeat, and 7 more. Nothing has changed and nothing is waiting on
> anybody: `yoyo config drift` shows what each one was and is, and each is
> adopted by hand or not at all.

Each improvement is said **once** — marked in the sink's own durable state as it
is sent, one mark per value whether it was said alone or among several, so a
restart does not normally say one again (the delivery rule below is the one
exception) and a later reading that finds one more says that one alone. A
template that improves the same setting again later is a second improvement and
is said again; nothing is ever adopted for you, and the message says outright
that the next move is nobody's. The comparison costs one reading of your
configuration per `--heartbeat` rather than one per poll.

The queue changing comes from the conversations you hold with the Lead Product
Manager and the development manager, read from the same durable records `yoyo
status` reads. A conversation's log is mostly the turn itself, and none of that
is posted: what reaches the channel is the few points where the backlog actually
moved. A conversation you replace with a new one stops being read from, so a sink
that was down while you replaced one may miss the tail of what the old one did —
the durable records still have it.

Severity is said in words rather than only in colour: a `critical` says
"Critical" and a `warning` says "Warning", so a client that renders no emoji
still shows them for what they are. An ordinary fact carries no marker, because a
label on everything is a label that means nothing.

**Where a message is seen is decided by what it is, not by how loud it is.**
Slack's main channel view hides thread replies, and what is shown there anyway is
what is **important** — something that matters is broken or has materially
changed — or what **needs your action or decision**. Everything else stays in its
item's thread, where the narrative is, and some of it is not posted at all: it
lands in the durable record and reaches you in the regular summaries built from
there. A message that is neither important nor asking for anything does not go to
the top of the channel, whatever severity it was filed at.

Concretely: a held intake, a braked line, a parked run, a provider that ran out of
capacity, a merge the forge will not make, a directive that paused work, a stall,
a stale session, a claim the harness gave back, a refused block of tracker
actions, a line of a harness log the sink could not read, a change an agent
proposed to a document it does not own, a cap the
development manager crossed on his own authority, and every turn of an ask
exchange are all at the channel level — the released claim because the line was
idle behind it for as long as it stood; the crossing because it is a veto by
reading, applying as it is recorded and yours to undo only if you see it; the
last because an exchange is a
question waiting on you, and a
question shown only inside a thread while its answer is shown at the top would be
the two ends of one ask surfaced opposite ways round. A run starting, checks
passing, a review approving, a promotion, a publication, a merge completing, the
backlog moving and a filed report are in the item's thread. What a watch session does poll by poll — started, idle, resumed,
stopped, redeploying — is not posted anywhere: the watch log holds every one of
them, `yoyo status` reads it back, and the two states you have to act on are said
by the braked line and the hourly waiting line instead. The braked line is said
once for each hold, however many sessions start under it and however often their
count of runs in flight changes; the hold being placed and lifted are said once
each by the hold's own messages.

There is one promotion over all of that, and it is severity doing the job it is
for: a `critical` — something already wrong that will cost somebody — is shown at
the channel level whatever its kind. Severity is importance rather than
actionability, so if something important is broken you are told; what it no
longer does is push every `warning` to the top, which is what a survey of 2,250
posts found had drowned the forty that actually needed somebody under some 1,700
that did not.

Each transition is said once, with one exception. A thread is a narrative rather
than an event log scrolling sideways, so a message is posted first and the
position of the record it came from is written down after it. A process stopped
between those two steps says that one message again when it comes back, so a
restart can repeat a message. This is chosen on purpose: a repeat costs a
repetition, while recording the position first would lose a message and leave
the channel wrong about the work. Apart from that, how far each record has been
read survives the process, so a restart does not replay what was already said.
What can honestly happen twice is said twice: a check that fails again,
differently, after a repair attempt is its own message, and so is a run that
waits out a second usage limit. The heartbeat above is the one thing here that is
not a transition, and it repeats on purpose: what somebody coming back in the
morning needs is not that the line stopped, which was said at midnight, but that
it is still stopped now.

One thing to expect is not a thread at all. **Ask exchanges are designed and not
built.** Every persona has words ready for a turn of one and for one closing,
including one closing unresolved at its round cap, but nothing produces them yet,
so no `exchange:` thread is ever opened. When that work lands it adds messages to
this channel and changes nothing about your setup.

## The channel as a status board

Messages say what happened; they cannot say what is happening. Each transition is
said once — correctly, because a thread is a narrative — so the state an item is
in right now is somewhere inside a thread rather than on it, and finding which of
twelve threads needs you means opening twelve threads.

So the message each thread hangs from carries one reaction, and it is the item's
current status. There are four, and they are the whole vocabulary:

| Mark | Status | What it means |
| --- | --- | --- |
| :hammer_and_wrench: | working | A run is in flight on the item — developing, at the checks, repairing, being integrated. |
| :eyes: | in review | The change is with the reviewer. |
| :octagonal_sign: | blocked | The run stopped: failed, cancelled, timed out, or waiting on a provider, on your hold, or on a directive nobody has resolved. |
| :white_check_mark: | completed | The run finished and succeeded. |

The mark is replaced as the record moves and the one that has stopped being true
comes off, so a scan of the channel's top level answers what is working, what is
blocked, and what landed without a thread being opened. Nothing else is ever
added to an opener: **a status is about the item and a severity is about one
message**, and they never share a symbol, so a reader never has to work out which
of the two a mark is talking about. Anyone reacting to a thread themselves is
untouched — the sink only ever adds and removes those four.

Three things are worth knowing about it:

- **It is read from the item's latest run.** An item whose second attempt is in
  flight reads as working, whatever the first attempt did; what the first one did
  is in the thread. An item with no run yet — a thread opened by the backlog
  moving, or by a report — carries no mark at all.
- **It is reconciled rather than posted.** The status is worked out afresh from
  the durable records on every pass, so a run that finished with nothing left to
  say still stops reading as working. A change takes the other three marks off
  before putting the true one on — the opener wears at most one of them, so the
  rest of those calls hit nothing — which is what makes a sink killed mid-change
  settle instead of leaving a mark behind: whatever the opener is wearing when
  the next change comes, it is one of the four and it is not the one being set,
  so it comes off.
- **It never holds anything up, and is not even a message.** A workspace that
  refuses the reaction costs the channel its status board and not one message:
  the sink says so in its own log, once for each distinct refusal, and keeps
  posting. It tries the mark again on every later pass until the workspace
  accepts it, so the board comes back by itself once whatever the workspace
  objected to is put right.

That last one is the case to expect if you installed the app before this existed:
the marks need the `reactions:write` scope, which the checked-in manifest asks
for. **An app installed from an older manifest keeps reporting and marks
nothing** until you reinstall it from *OAuth & Permissions*; the log line is the
only place it says so.

## Coming back from a long gap

A sink that was off overnight comes back to everything the harness recorded while
it was down. Two things shape how that reaches the channel.

**It is posted at the rate Slack sustains** — roughly one message a second. Slack
does not delay an application that posts faster than it tolerates: it suppresses
the overflow, tells the application `due to a high volume of activity, we are not
displaying some messages sent by this application`, and those messages are hidden
for good rather than late. Pacing is what keeps a catch-up late instead of
invisible, and it is why a twelve-hour gap takes a few minutes to appear rather
than arriving at once.

**A deep backlog is digested per thread.** When one pass has more than about a
minute of messages in it, everything older than the last half hour is collapsed
into a single line in each item's thread — how many events accumulated, over what
span, and the reminder that the durable record holds every one of them. Four
things are never collapsed: anything in a backlog shallow enough to post in full,
anything from the last half hour, anything **critical**, which is always said
in its own words, and anything sent to a person directly, which is said once
and marked as said — so a finding that needs your hand reaches you after an
outage exactly as it would have without one. `yoyo status` and `yoyo reports`
read the full record from the command line whenever the digest is not enough.

## Limits worth knowing

- **The thread map is per machine.** Two people running their own harnesses
  against one shared repository would each open their own threads for the same
  work item, because neither can see the other's map. That is team coordination
  and it is not solved here: one sink per product per workspace is the supported
  shape.
- **A message that is too long is truncated**, with a marker naming the durable
  record that holds the whole of it. Nothing is ever split across a flood of
  messages to fit.
- **A deep backlog is summarized rather than replayed**, so the individual
  messages behind a digest line are in the durable records and not in the
  channel. What is recent, and anything critical, is always said in full.
- **A log line the sink cannot read is read past, not repaired.** The reports,
  proposals, watch, usage-limit, released-claim, and conversation logs are read
  by position, and a line in one of them that will not decode keeps its
  position: it is said once and the records after it are delivered as they
  would have been. Whatever that line recorded is not said, and nothing here
  rewrites the file — `yoyo status` and `yoyo reports` still refuse a log with
  such a line rather than reading it as complete, and name the line.
- **Reporting is not an audit trail.** The durable records under the state root
  are; this is a view of them. `yoyo status`, `yoyo reports`, and `yoyo cost`
  read the same records from the command line.
- **A reply is acted on by the sink that is running.** One killed between reading
  a reply and recording it leaves nothing behind — Slack considers the message
  delivered — so a directive you sent and saw no answer to was not recorded.
  `yoyo directive list` is the check, and the reply can simply be sent again.
- **Who may steer is read when the sink starts.** Granting somebody
  `direct-work` reaches the channel when the sink is next restarted, not while it
  is running. The same holds for who is asked to decide a stopped line.
- **An ask is remembered by the machine that made it.** The decision map is
  beside the thread map and has the same shape of limit: a sink started fresh
  against a state root that has none asks about a state that is still standing
  once more. What that costs is a repeated question rather than a lost one.
- **Old asks are eventually forgotten.** The map keeps the state you are being
  asked about now and the most recent few dozen behind it, so it cannot grow
  until it stops loading. An ask stays answerable well after its state clears — a
  decision made late is still a decision — but a thread from months ago
  eventually stops being read, and a reply into one gets no answer.
- **Nothing is carried out from a direct message.** A decision is recorded as a
  directive and read by the runs that follow; the harness does not lift its own
  holds or start a watch session because somebody answered. `yoyo directive list`
  shows what was recorded.
