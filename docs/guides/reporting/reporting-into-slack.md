---
id: reporting-into-slack
kind: guide
title: Reporting into Slack
covers:
    - internal/slack/sink.go
    - internal/slack/heartbeat.go
    - internal/slack/stall.go
    - internal/slack/capacity.go
    - internal/slack/provideroutage.go
    - internal/slack/failingtasks.go
    - internal/slack/claims.go
    - internal/slack/launch.go
checked_at: 84bd3f56482fa5a4947344d74b1e3a52b9e2149b
built: built
parent: slack
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-26T08:02:47.163565Z
    reason: 'The guide said the top of the channel carries only what is important or needs you. The slack part says anything about the whole product goes to the top of the channel rather than into a thread. The sentence now says both: whole-product messages go to the top, and so does an item''s message that is important or needs you. Nothing else in the section changes.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-26T08:02:47.163565Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 109, for document-109.1 under the automatic approval policy
---
# Reporting into Slack

Part of: overview > slack

For an operator who wants the account of the work in a Slack channel while
they are away from the terminal: how to start the Slack sink, what each
severity means there, and what the channel says, again and louder while it
stands, when the line has stopped choosing work, runs an old build, has started
nothing at all, is held by the brake or the provider, or has an item claimed
with nothing working on it. The messages addressed to you personally, and how
your replies are read, are in
[the Slack messages that need you](slack-messages-that-need-you.md). The other
reporting guides are listed in [what comes back to you](README.md).

## Starting the sink

Everything in the other reporting guides needs you at the terminal, which is the
wrong requirement for work that runs while you are not. `yoyo slack` is the same account of the work in
a Slack workspace: one thread per work item, one message per milestone, and every
report an agent filed beside the item it was filed on. The backlog moving is a
milestone too — work admitted with the goal it serves, decomposed, attributed, or
reordered — so the queue changing is as visible as the runs it feeds. What the
top of the channel carries out of all that is anything about the whole product,
which has no item to be threaded under, and whatever an item's thread says that
is important or needs you; the rest is in the threads and in the durable records,
and [`docs/guides/slack/slack-channel.md`](../slack/slack-channel.md#what-it-posts) says which is which. Each
role speaks under its own name and in its own voice, and what no persona did — a
promotion, a merge, your own holds — arrives from the harness itself. It is a process you
start and leave running, and it needs your project to have opted in:

```yaml
# .yoyodyne/config.yaml
slack:
  enabled: true
  channel: C0123456789
```

```sh
export SLACK_BOT_TOKEN=xoxb-...   # this process's environment, and nowhere else
export SLACK_APP_TOKEN=xapp-...
./bin/yoyo slack                  # or --once to make a single pass and exit
```

That is the shape of it, and it is not the shape to leave running. Tokens
exported into a shell are inherited by everything started from it — the agents
the harness starts excepted, since every run's environment is built from an
allowlist rather than inherited — and on a machine running more than one
harness the sink you start second reads whichever pair that shell happened to
have: it connects, authenticates, and posts this project's work into another
project's channel. So the supported arrangement is a
launcher that reads **this project's own** secrets, stored under names that carry
the product, into exactly one process:

```sh
SLACK_BOT_TOKEN="$(cat <state>/services/secrets/yoyo-slack-bot.<product id>)" \
SLACK_APP_TOKEN="$(cat <state>/services/secrets/yoyo-slack-app.<product id>)" \
YOYO_SLACK_SECRET_NAMESPACE=<product id> \
exec yoyo slack
```

`YOYO_SLACK_SECRET_NAMESPACE` is not read as a credential and is not one: it is
how the sink records whose secrets it was launched with, so
[`yoyo doctor`](../setting-up.md#checking-the-installation) can tell a sink that is merely
running from one that is running for this project. Leave it out and the sink
still works; what is lost is anything being able to notice when it is wrong.

`yoyo slack ensure` is that launcher done by the harness: it starts a sink only
if nothing is reporting for this product, reading this product's own token
files, in the services folder, into that one process. It is safe to run on a schedule — an
unattended pass every few minutes meets a running sink and does nothing — and it
is safe on a machine running several harnesses, because whether a sink is
running is asked of this product's lease rather than of the process table, where
one project's `yoyo slack` answers for every project's. With the Slack service
enabled in the [`services`](../configuration/configuration-services.md#services) section, the product's
supervisor makes that same start for you:
[`yoyo start`](../starting-and-stopping.md) starts the
sink with the rest of the product and starts it again whenever it dies, within
the supervisor's bounds, so the timer is no longer yours.
[`docs/guides/slack/slack-setup.md`](../slack/slack-setup.md#6-start-the-sink) has the rest of it.

## What each severity means in the channel

`critical` is what reaches you
wherever you are, so it is kept for what is yours to act on or already costing
somebody: a line stopped for hours, the provider holding every role, a stoppage
whose cause only a person can fix on the machine — a target branch that diverged
from the remote's, a credential the remote refused, a primary checkout carrying
state the harness does not own. `warning` is a real risk or a real decision that
belongs to one of the roles: a stoppage the work caused — findings nobody
repaired, a check that kept failing, paths the item never granted — is the
development manager's, and is said as one at the top of the channel. `note` is
the ordinary course of things: a stoppage the environment caused and a role or
the harness moves next — a lost race for the target, a replay the harness's
budget killed, a tracker read that timed out, a usage window — is said as a note
in the item's thread, because nothing was judged and nobody but that role has
anything to do. A stoppage's next mover is the read model's, the one the
docket, the pull's hold, and `yoyo status` read, and its `Next:` clause names
the same move they do. A cause only a person clears does not change that
mover — the harness's resume or the development manager's decision still
follows — and it is what makes the message `critical`, because neither can
happen until somebody has cleared it. It used to be `critical` for every
stoppage whoever decided it, which paged the operator for an
approved change that lost its race for main twice and waited on the development
manager to re-run it.

## The status board at the top of the channel

Each thread's opening message
carries one reaction saying what that item is doing now — working, with the
reviewer, blocked, or landed — replaced as the record moves and taken off when it
stops being true. So which threads need you is answerable by scanning the channel
rather than by opening them. Those four are the whole vocabulary: a status is
about the item where a severity is about one message, and the two never share a
symbol. It needs the `reactions:write` scope the checked-in manifest asks for, and
a workspace that refuses it costs the board and not one message.

## The hourly line while nothing is chosen

One message there is a state rather than an event, and it is the one a night
asked for. A line that is **choosing nothing while work is ready** — intake held,
everything held, a target branch the harness will not catch up to the remote's,
the watch session unable to start work, the watch session idle, or no session running — says so again
every `--heartbeat`, an hour by default, naming what stopped it, how long that has
been true, how much ready work is behind it, and how many promotions are waiting
on the forge to publish them. That count is what a developer
run could actually be started for rather than everything the tracker calls ready:
the tracker's readiness is about dependencies alone, so its answer includes work
marked for a conversation and work the Lead Product Manager parked, neither of which
any pull will ever take. Counting those sent an operator three times to a line
that had not stopped. Everything else is a
transition and is said once, which is right for a thread and wrong for a night:
"intake is held" posted at 00:02 is ten hours stale by the time anybody reads it,
and the silence after it is indistinguishable from a healthy queue or a dead sink.
A session unable to start work repeats the cause recorded by the watch, such as
`runs cannot start: uncommitted changes in the primary checkout (<file>); commit or stash to release`.
That names the refusing file and what clears it, rather than describing the
session as idle over an empty queue.

It stops the moment the state clears, says nothing while a run is in flight, and
stays completely silent on an idle line with nothing a run could take and nothing
waiting on the forge — silence has to keep
meaning nothing to do, which is what makes the times it does not worth reading.

A [diverged target](../git-maintenance-and-a-diverged-target.md#unwedging-a-target-branch-that-diverged-from-the-forge)
is said louder than the rest: at `warning`, tagged to the operators every time,
with the recovery steps named as the operator's move. It is the one of these
nothing but a person ends, and the only thing that said it before was the
`critical` blocker on the one item whose promotion first met it.

The provider's usage window is deliberately not one of the states it repeats. It
has its own message below, which opens with the cause rather than saying it after
the fact that choosing stopped, and two messages about one silence — one of them
wording it the way the operator asked not to be told — is worse than one.

The promotions are counted for the sake of the one message a reader cannot afford
to miss. A **merge the forge will not make** — refused while the run watched
because the remote target moved under it, or dropped after the forge had queued
it — is recorded as it happens and said as a `warning` in that item's thread, and
like every other crossing it is said once. Nothing else would ever mention it
again: the change is promoted, the item reads as landed, and the pull request
waits on somebody who does not know it is theirs. So the count of promotions the
forge has not published rides with the hourly line while any of them stands, and
it is why a line with nothing at all ready still says something.

Under that sentence it carries [the four lines](../reading-where-things-stand.md#where-the-harness-stands-the-four-lines)
— Running, Working, Not startable, Needs a human, with the fourth line's head
for each other mover under it, such as `Waiting on the development manager (30)` —
from the same derivation `yoyo status` prints them from, so the channel and the terminal answer one
question one way. It carries them counted rather than listed: nobody asked for
this message, it arrives again every hour the state stands, and an enumerated
queue under every line is a screen of detail in front of the one sentence that
says the line has stopped. The entries are what `yoyo status` prints for somebody
who typed it, and what @-mentioning the app is answered with — both of those are
asks.

Under the four lines it counts the [program managers that are
stale](../what-waits-on-you.md#what-is-printed-above-and-under-the-four-lines) — `Program managers
stale: 1 of 2 (factory-pgm)` — where any is. That count rides on this message
and on nothing else: a stale instance is something you review when you choose,
so it never causes a message of its own.

Before this the message said that choosing had stopped and
nothing whatever about what the machine was doing instead, which is exactly what
somebody woken by it at three in the morning then had to reconstruct. A sink
assembled without a way to read them says so in the message rather than leaving
them out: a message that simply lacked the lines is indistinguishable from a
harness with nothing in any of them.

## A session running an old build

Beside it is the **session's own age**, which is the same shape of message about
the opposite situation. A `yoyo work --watch` session runs whatever binary it was
started with, so a fix that lands after it started is not in it until that build
is installed over it — and nothing else says so, because the session goes on
choosing work and the runs it starts go on looking ordinary. What it actually
produces is rounds spent against defects that were fixed on the main line hours
earlier, which reads as agents failing rather than as a process running an old
build. So the session records the revision it was built from, and the sink
counts how far the main line has moved past it in **landings that change the
build**: landings on the main line, each counted once however many commits it
carries, and only those touching what the supervisor rebuilds for (`cmd`,
`internal`, `go.mod`, `go.sum`). Commits are not counted, and neither are
landings of documents, which build nothing and move no part.

Being behind is usually by design, and then nothing is said. The supervisor
builds and installs each such landing by itself, and
[the session moves onto the installed build itself](../work/decisions-and-watching.md#taking-up-a-build-deployed-over-the-session),
between the runs it is carrying, within 15 minutes of falling behind or past
the time limit of a merge queue check it waits out. So the sink reads the
supervisor's record beside the count, and is silent while the session runs the
installed build (the next one being made, if any), and while it moves onto a
newer installed build within that limit. It is silent too while the session is
winding down for the move inside the time the harness gives it to wind down —
its own limit, and the five minutes past it the supervisor waits before
restarting it — even where a session that began winding down a little late runs
past the 15 minutes. The move is said only once the supervisor's own deadline for it has
passed without the move happening. It says something, every `--heartbeat` while it
stands, only where something has stopped:

- a landing that changes the build has stood unbuilt and uninstalled for twenty
  minutes, past the time a build takes: a warning that the main line's build is
  failing, or that the checkout holds uncommitted changes to what gets built,
  which the supervisor will not build over. A landing the supervisor keeps on
  purpose, because the day's moves onto new builds have no room for the move a
  build would cause, is not said, however long it waits
  ([starting and stopping](../starting-and-stopping.md));
- the move is past its limit: a note while what holds it is named on the
  supervisor's record, or the supervisor is about to restart the session, and
  a warning once the limit is twenty minutes past with nothing named;
- no supervisor is running, so nothing builds or installs a landing: a note,
  and a warning from six landings behind.

Who moves each is [the ownership registry's](../../designs/ownership-and-the-operator.md)
answer, and the message ends on it. None of these is on the operator's closed
list, so none is sent to the operators directly or tagged to them: a stuck move
and a failing build are the development manager's, a move the supervisor is
about to make and a missing supervisor are the harness's, and uncommitted
changes in the checkout, which only whoever made them should commit or set
aside, are the Lead Product Manager's to classify. Unlike the waiting line it is
said the first time it is seen rather than armed silently — nothing else said it
as it happened. It is silent on a session running what is deployed, and on one
whose binary recorded no revision at all, which is a comparison nobody can make
rather than a session that is current.

Two records answer which build that is, and they are asked in that order. The
watch log is the direct one: that process is the resident, and it stamps what it
was started with on every transition it writes. Where no live session names one,
the **runs still in flight** do — a run's record pins the harness that reserved
it, so a resident whose own log predates the stamping is still visible through the
work it is dispatching, and so is a dispatcher that is not a watch session at all.
Neither is inferred from anything else: both are stamps the process wrote about
itself.

A live session's stamp settles it outright, and the runs are consulted only where
no live session carries one — including where a run in flight was reserved by a
different binary and started later. That is a precedence rather than a contest of
which record is newer, because a live watch session is the resident by definition
while a run reserved by some other binary is usually an operator's `yoyo run` or a
triage carry-out: a process that has already ended or is about to, whose build is
not the one that will go on choosing work. Within each source the most recent is
taken — the newest live session that recorded a build, and the latest-started run
still in flight. A run that has ended says which build made it and is no longer
evidence about what is running now.

### A self-hosting line, said rather than assumed

The
revision is the one the `yoyo` binary was built from, and the repository it is
counted against is the product's — the same one the tracker and the worktrees use.
Those are one history only where the product under management is the harness's own
source, which is how Yoyodyne develops itself and is not true of any other
product. Nothing asserts it: the sink asks the repository whether it holds that
revision before it counts anything, and where it does not there is no number to
say, so the channel hears nothing and the sink's log says why once per build. A
count taken from an unrelated history would be a number an operator would act on,
which is worse than the silence. Measuring a resident against a harness repository
that is not the product's would need that repository named in configuration, and
nothing names it today.

A sink given no way to read the supervisor's record says the state by the count
alone: a note, and a warning from six landings behind, in the channel only.

## When nothing has started at all

The third of these states is the one the other two structurally cannot see: **the
harness having stopped doing anything at all**. Everything above is read from
something a process wrote down about itself — a hold somebody placed, a session
saying it is idle, a build a session stamped — which works exactly as long as
that process is alive to write it. A watch session once died on a
transient tracker read and wrote nothing further: no stop, no idle poll,
no run, no hold. For seven and a half hours every surface here was correct and
silent, and the operator found it by noticing.

So something reads the absence. When nothing has started for ten minutes, some
ready item has [no reason on
record](../why-work-is-not-starting.md#why-each-ready-item-has-not-started) for
not having started, and no hold, no full machine, no still-moving run and
no provider usage window accounts for it, that is a stall: it is recorded durably
against the product, and each one is sent as a direct message to every person the
project granted direct-work and tagged to them by member id in the channel — and
sent again, louder, for as long as it stands. What it says is how long nothing
has happened, how much was waiting, the four lines, and — the fact that decides
what to do about it — what the thing that chooses work last said before it went
silent, because a session whose last word was `stopped` wants starting and one
still claiming to be watching wants killing first.

"Nothing has started" is measured from the last moment anything held a
developer slot: the later of the last run start and the last run end. The
message's "for one hour" counts from that moment. A batch of runs ending a few
seconds before the pull that refills the slots is therefore not a stall. The
measure was once the last start alone, and the watch read a
stall in exactly that gap every time a batch of long runs ended, until twenty
alarms in a row were all that false alarm. A line whose slots stay free
for the whole threshold is still one. An end the harness wrote while settling a
run whose process was already gone is not counted: that run held its slot only
until its record last moved.

Ready work also has to have waited that long. The tracker keeps no time for an
item becoming ready — one waiting on another becomes ready the moment that one
closes — so the wait is dated from the scheduler's own records on the watch
log: when the newest running session began its current stretch of leaving a
slot empty beside ready work, or when that session started where it has no
such stretch standing. The watching session's own reading, taken before each
pull, also dates it no earlier than its previous pull, which left nothing
waiting, and so does `yoyo reconcile`, from the start of the latest pull the
session stamps beside its watch lock. The stall is counted from the later of that moment and the last held
slot. Work that became ready a minute after an idle night has
waited a minute, and a scheduler that restarts just after work became ready is
not a stall at its first reading.
[Why work is not starting](../why-work-is-not-starting.md#when-nothing-happened-at-all) has the rest.

### What notices a stall

The sink says it and does not notice it. What notices is the harness's own
loop — [`yoyo work --watch`](../work/decisions-and-watching.md#noticing-that-nothing-is-starting), on
every pull and at most once per `--stall-after` — and
[`yoyo reconcile`](../clearing-up-after-interrupted-runs.md), which takes the
same reading on every sweep for the case the loop cannot see: itself being dead.
The product's supervisor runs that sweep on its
[maintenance pass](../supervisor-passes.md#the-supervisors-maintenance-pass), every
`services.maintenance.every`; scheduling `yoyo reconcile` yourself is needed
only where that part is off or no supervisor is running.
Both take the threshold under that name. That division
exists because everything on this page is opt-in: reporting is an observation
and nothing waits on it, so while the sink was the only thing taking this reading, a
product that never started one recorded no stalls at all and its
[`yoyo status` history](../why-work-is-not-starting.md#when-nothing-happened-at-all) was
permanently empty — the instrument that exists so silence is impossible, absent
for exactly the installations least able to notice. The sink says where the
reading is taken every time it starts, so an installation that had it cannot lose
it quietly. `yoyo slack --stall-after` is still accepted so a launcher passing it
starts a sink, and it decides nothing; the sink says that too.

### How soon a stall is said

Ten minutes is a default. It used to be half an hour, and half an hour was
not what it cost: the tracker read this turns on was taken once an hour, so the
number an operator could set was not the number that decided when they were told,
and a harness that stopped could be quiet for ninety minutes before anybody
heard. That happened, and what the operator said about it
is that their bar is minutes rather than an hour. A watching session holds to that
number exactly, because it takes the reading itself as it polls. Where the
session is the thing that died, what decides the latency is the number and how
often the sweep runs — a sweep every half hour makes a ten-minute threshold mean
half an hour — which is why the two want setting together. Every legitimate
reason for a quiet line is named and read first,
which is what makes a margin measured in minutes safe: the two switches, a run in
flight and still moving, a product nobody watches, and the provider's own usage
window.

### Why no model watches for a stall

It is deliberately not a model-based watcher, and nothing on this path may
become one. Every watcher the harness has that asks a model something — the
development manager's sweep, any role turn — pauses with the provider's usage
window, so a watchdog built on one goes to sleep at exactly the moment the thing
it watches goes quiet. Both halves are plain Go reading durable files, and
neither makes a provider call directly or transitively. The other half of that
boundary is that noticing is all either of them does: restarting whatever died
belongs to the session's own exit and to the supervisor that starts it.

A run in flight quiets it only while that run is still moving, which is what
keeps a killed one from silencing it: a run whose process is gone leaves a record
saying it is in flight until `yoyo reconcile` settles it, and that is the crash
this exists to catch. A working run stamps every provider event onto its own
record, so a record that has not moved for an hour is what separates the two.

The provider's usage window quiets it too, and says so rather than only going
quiet. A run that comes back parked on an exhausted limit hands the watch session
the time the provider named, the session records that on entering the window —
one entry, not one per poll, since a run of unchanged polls is one account — and
the sink says one note in the channel instead of the alarm, at note severity and
to nobody's phone. The note opens with the cause and nothing else:

> Paused on the provider's usage limit until <date> 06:43 PDT. Nothing has been chosen on
> this product for 30 minutes; nothing has stopped and nothing is waiting on
> anybody, and the harness asks again when the window lifts.

That opening is the operator's own acceptance rather than a house style: when the
system is paused on a provider usage window, the cause is the first words of any
message that reaches them. It was bought the same way the rest of this was:
ninety minutes of a window read as a machine that had quietly stopped,
and somebody was paged for the provider behaving normally, with the cause left to
archaeology. It quiets the alarm
only until the time the provider named, for the reason a run's record does: a
session still choosing nothing after its own window lifted is a session that has
stopped working. A window the provider named no time for — the monthly overage
allowance reports that way — is bounded by the hour a session's last word stands
as evidence instead, which is the same hour a run's own record gets and
deliberately not the alarm bar: a session that died inside an untimed wait must
not go on accounting for every hour after it. `yoyo status` opens with the same
sentence while the window
stands, above [the summary](../reading-where-things-stand.md#where-things-stand-in-five-answers-the-summary)
and [the four lines](../reading-where-things-stand.md#where-the-harness-stands-the-four-lines).

### A stall gets louder as it stands

It used to be said once per stall
and then nothing while the stall stood, on the reasoning that a stopped machine
is either acted on or it is not. Once it was not: the alarm fired in the
small hours, said nothing more by design, and a line fully stopped for over four
hours had produced one message, four hours old, by the time anybody read it. The
operator's direction inverted the design — a line that is completely stopped is
the most serious thing the harness can report — so the message is **said again
every `--heartbeat` while the stall stands**, to the operators directly and
tagged to them by member id every time; it is a **`warning` while the stall is
young and `critical` once nothing has started for two hours** — two heartbeats,
so the warning is said and said once more before it is raised — and each
repetition re-reads the cause and who it is waiting on, so a louder message is also a
more current one. Four silent hours replayed produce a rising sequence rather
than one message:

> :warning: Warning — Nothing at all has started on this product for 10 minutes …
> :warning: Warning — Nothing at all has started on this product for one hour …
> :rotating_light: Critical — Nothing at all has started on this product for 2 hours …
> :rotating_light: Critical — Nothing at all has started on this product for 3 hours …

The age is the stall's rather than the sink's, so a stall a sink first sees hours
old is critical from its first word, and a restarted sink over a standing stall
says it again rather than reading it past as history: the stall is the present
state of the line, and a sink silent over it would be silent over the one thing
it exists to say. A session and a sweep both reading the same standing stall
still open nothing, because one stall at a time is the record's rule. Each
reading checks for an open stall and records one under a single lock shared
across processes, so the two readers cannot both open a stall at the same
moment. The tracker
behind it is asked once per reading and only where nothing else already accounts
for the quiet — once per `--stall-after` in a watching session, once per sweep in
`yoyo reconcile` — so an idle product spawns no `bd` storm; the waiting line above
keeps its own hourly read and this surface spends none of its own on stalls. When
it clears the record closes, saying what accounted for it, and the channel hears
nothing — what cleared it said so itself, as the run that started. The whole history is
read back afterwards by
[`yoyo status`](../why-work-is-not-starting.md#when-nothing-happened-at-all), which is the only
place it exists: a stall leaves no other trace, because the process that would
have left one is the process a stall means has died.

## The brake's hold in the hourly line

The brake's hold is the same shape one layer over, and is said the same way.
A hold [the brake placed](../choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it) asks a
person for nothing while the development manager is deciding about it or a
probe is running under it, and the hourly line says so at note severity, naming
her move and where the summons-and-probe loop stands — which cycle it is, and
at what cycle the harness stops asking — so a note repeated through a night
says how much longer the loop goes on. Once it has left that loop — she
escalated it, the harness escalated it at that bound, or it was written before
the brake summoned anybody, like a hold that once stood for two hours
with a free slot idle — the hourly line gets louder as it stands: **a
`warning` while it is young, and `critical` once it has stood two hours**,
until intake is released. It names the owner the ownership registry gives the
hold — the Lead Product Manager for an escalated hold, the development manager
for one written before the brake kept a record of its own — and it is tagged to
the operators only where the registry names him, which for a brake hold it never
does: the brake summons the development manager to decide, never the operator,
and the operator is told of an escalation once, by the message below. The
operator's own intake hold is a state they chose to sit with and stays the
hourly note it was.

## A brake hold the harness escalates

The one message about a brake hold the operators are told of directly. On a
machine that stays broken the brake's loop goes round — each blocked probe
summons her again and restarts the cooldown — and nothing about it got louder
unless she escalated it. After
[`execution.brake_escalation_cycles`](../configuration/watching-and-waiting.md#watching-instead-of-draining)
of those cycles with no escalation of hers, the harness escalates the hold
itself. An escalated hold is the Lead Product Manager's to decide, never the
operator's — the ownership registry's rule for the hold, under the operating
rule that the brake never summons him — and the operators are told and may
release it. The harness says so **once, the moment the record shows it, sent to
them directly and tagged to them by member id**, at `warning` severity:

> :warning: Warning — The brake's hold on intake is escalated to the Lead
> Product Manager by the harness, and you are told: the harness's own brake
> placed it after 3 run(s) blocked in a row with nothing landing between them,
> which is the configured brake at 3, and the harness escalated it to the Lead
> Product Manager after 4 summons-and-probe cycles with the development manager
> not escalating it (the last probe run, of <item id> (<item title>), blocked: the checks failed on
> main), and the operator is told, so it stays held until somebody releases it.
> Next: the Lead Product Manager's — the harness has stopped probing, and she
> decides whether intake reopens; you may release it, and nothing new is chosen
> until `yoyo release` lifts it.

It is never said again on a later pass: the hourly line above carries the hold
from there, in the channel, and the release says the hold lifted. `yoyo status`
reads the same record and names the hold once, under "Waiting on the Lead
Product Manager", by the harness's escalation.

This and the development manager's escalation are one message, not two. A
brake hold is said to the operators as escalated once, whichever of the two
escalated it first: her escalating a hold the harness already escalated, the
harness reaching its bound on a hold she escalated, and her deciding to
escalate it a second time all say nothing more. Her escalation is said in the
hold's own account of who decided it rather than in the words above, and where
both stand, `yoyo status` names her escalation. A hold the channel first sees
already escalated is said once, by
[the trip's own message](slack-messages-that-need-you.md#a-finding-that-needs-your-hand), which already names
the Lead Product Manager as the one to move.

## The provider holding every role

The window above is a session's own account of a limit it met, and it is only
written when the session choosing work is the thing refused. For five days
once it was not: the session was idle over items waiting on a
decision, the role that would have decided was refused twenty times a day, all
five agents were on the one model being refused, and no agent named an
alternate. Each of the 134 refusals was said once in the channel as itself, at
warning severity, and nothing said what they added up to. The operator heard
five days later, from their assistant.

So the sink reads the refusals against the configuration and says the sum. The
refusals are in two records, and it reads both: the usage-limit log, which holds
every refusal met outside a run — a conversation turn, an exchange, a side
thread, a standalone review — and the runs' own records, where a run parked on
a limit writes its deadline and nothing in the log says so. A product with no
recurring task and no open conversation, whose developer runs are all asleep on
the reset, is held exactly as September was, and the log alone would never say
it. When the refusals the provider has not said lifts yet cover the model every
agent's turn ends on — its alternate where it names one, its own model
otherwise — and at least one of them stopped a turn or parked a run rather than
being served through, that is **the provider holding every role**, and it is
said as a state:

> Every role is paused on the provider's usage limit until
> <date> 20:00 PDT: all 5 agents run on opus and none names an alternate,
> so nothing fails over; 134 turns refused since <date> 00:38 PDT. Nothing
> has moved on this product for 26 hours: every turn every role would take asks
> a model the provider is refusing, and nothing any of them may fail over to is
> being served either. The window lifts on the provider's clock; failover on
> the agents is what would move the work before it does.
>
> Next: the harness's — the window lifts on the provider's clock, and enabling
> failover on the agents is what would move the work onto another model before
> it does.

It is shaped the opposite way from the window on purpose. The window is the
provider's ordinary behaviour, said once as a note and to nobody's phone. This
is every role stopped at once, so it **reaches the operators directly the first
time it is seen** — the first pass after the window closes, minutes rather than
days — so they are told, and may turn failover on, and is **said again in the
channel every heartbeat it stands**, at warning severity while it is young.
Once it has stood for six hours — the longest a run itself will wait out a
limit, which is where `execution.usage_limit_max_pause` ships — it is said as
**critical**, because a hold that has outlasted every timer is one getting
quieter as it stands would hide. The repetitions stay in the channel: the
ownership registry gives this hold to the harness, which resumes the roles when
the limit resets, so the sink takes a repetition to the operators directly only
where the registry names the operator as its owner, and today it never does. The stall alarm above escalates the same way on a
shorter bar; this is the capacity half, and a line stopped on a known reset is
a different message from a line stopped for reasons nobody can name.

The hold is marked by the reset the provider named, so the same window is one
thing to say and a later one is another; the sweep adding a refusal an hour, or
a parked run probing every half hour, does not restart the clock. It lifts at
the reset — or, for a refusal the provider named no reset for, after
`execution.usage_limit_unknown_reset_pause` with nothing recorded since, which
is the same reading failover takes of the same log — and nothing is said about
that: the turn that is served says it. It lifts sooner on evidence: a turn or
a run the provider served on the same account and model after a refusal was
recorded reads that refusal as lifted, whatever reset it quoted, and a
refusal of a conversation its role has since replaced holds nobody — the
same reading [`yoyo status`](../what-waits-on-you.md#what-is-printed-above-and-under-the-four-lines)
and the dashboard take, so the channel never says a hold the terminal has
cleared. A parked run is read on the same rule:
it stands until the reset it is parked on where the provider named that reset,
and for the probe interval from when it parked where the deadline it recorded
is the harness's own next probe, which is never said as a time the provider
named. The hold's age, which is what decides when it becomes critical, runs
from the earliest standing refusal — for a run, from when it parked rather
than from its latest probe, which its record keeps for exactly this reason.
The sentence counts the two records as what they are: turns the log refused,
and runs parked on the limit, a run being one refusal however many probes it
has made. A refusal that names no model, which is every one written before the
model was recorded, counts only where every agent asks for the same thing, and
then only as a refusal of the model they ask for first — never of an
alternate, which is asked only after that model has refused and which a record
naming no model cannot have asked. On a project whose agents differ it cannot
be attributed, and a hold invented over it would send somebody to look at
roles that are being served; on a project that enabled failover after such
refusals were written, the unexpired ones hold nobody while the alternate is
being served, rather than reading as the provider refusing both. A run's park
records the model it was refused on; one recorded before it did is read as a
refusal of the developer's model where the run was developing, which its record
carries already, and as unnamed otherwise. Failover working is the
opposite of a hold: a window that closed and was served through by an
alternate stopped nothing, however many times it is recorded. The condition
that makes a hold possible at all — every agent on one model with nothing to
fail over to — is what [`yoyo doctor`](../setting-up.md#checking-the-installation)
names under `failover` before any window closes.

## A provider nobody can reach

The two states above have a reset. This one has none. Once, from one evening,
the Claude Code login on the operator's machine had expired: every
dispatch was refused, every recurring pass recorded 0 turns, the runs already
going spent their relaunch budgets and blocked, and the intake brake tripped
over three of them — which was the one thing that did reach the channel, and it
prescribed `yoyo release`, which lifts nothing here. The operator learned what
had happened by asking, three days later.

So the sink reads the product's own record of the provider answering nobody —
written by whatever met it refusing, a dispatch, a run, a review, or a
conversation turn, and cleared by the first thing it serves again — and says it
**the moment it is seen, in the channel**. Whether the operators are told as
well is the ownership registry's answer for the outage, not the sink's. A
lapsed login is theirs — it is nobody else's to renew, and it stops every
role — so it is **tagged to the operators by member id and sent to each of
them as a direct message**: a channel somebody chooses to look at is not
enough, and the direct message is what reaches them within minutes rather than
after the stall alarm's hours. The message names the provider, the account,
and, for a lapsed login, the exact command that logs that account in again —
the command `yoyo doctor` prints for it, read from the same attention entry
`yoyo status` and the dashboard show first.

> @operator The provider is not authenticated; the operator must log in: every
> role is waiting on it, and the harness asks again on its own until it
> answers; 3 turns refused since <date> 08:17 PDT (claude-code, account
> default). Every run in flight is waiting on it with its claim, its branch,
> and its worktree kept, no relaunch or repair attempt is being spent, and the
> intake brake is not tripping on it. The harness asks again on its own;
> nothing to release, nothing to restart.
>
> Next: the operator's — log in to the provider by running `claude auth login`
> on the machine the harness runs on; the harness resumes on its own once it
> answers, and nothing is released or restarted.

The other cause reads *The provider cannot be reached*. It is nobody's to act
on — the network coming back ends it — so it is said once in the channel,
naming nobody as the owner, untagged and with no direct message, and the
dashboard and `yoyo status` list it under "Waiting on nobody's move" while it
stands. A lapsed login is **sent to the operators directly again at most once
an hour** while it stands, without tagging the channel a second time: often enough that an operator who missed the first is
reached before morning, and no more often, because a message repeated every
pass is a reason to mute the app. The four lines carry it as their banner in
between, and the stall alarm does not fire over it. When the provider answers
again a short note says so in the channel, and, after a lapsed login, the
operators are told **once more, directly**, because they were told the line
had stopped and are owed being told it carried on by itself:

> The provider is answering again after 3 days: a provider that is not
> authenticated; the operator must log in. Every run that was waiting has
> resumed where it stopped, and the queue is being pulled from again. Nothing
> was released and nothing was restarted.

What the wait does to the runs, the scheduler, the brake, and the recurring
tasks is in [the guide to waiting out a provider or a network](../waiting-out-a-provider-or-network.md#waiting-out-a-provider-nobody-can-reach).

## A recurring task failing before its first turn

A provider nobody can reach ends when it answers. This does not end by waiting.
Once, from one night onward, every development manager sweep was refused before its
first turn — the harness held the message it had composed for the pass to the
bound on what a person may type — six times in a row, and every triage decision
the sweeps would have made waited a day. Nothing reached the channel; the only
account was a line per firing in the sweep log.

So a recurring task whose firings fail before their first turn twice in a row —
a message the harness refused, a conversation that would not open, a turn that
would not assemble — is said here from the same derivation `yoyo status` lists
it from, [on the attention line](../reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found):
**once as a `warning`** when it becomes an entry, and **once more as
`critical`**, sent to the operators directly as well, once it has stood two
hours. It is not repeated beyond that, since the attention line carries it
while it stands. The first firing that takes a turn ends these pre-turn messages,
and a later run of failures is said as a new one. After three failed executions,
the [product pass finding](../supervisor-passes.md#the-supervisors-maintenance-pass) also
reaches the factory-flow program manager and remains until the pass next
carries out its work, finished or with more waiting.

> The recurring task development-manager-sweep has failed before its first turn
> 2 times in a row since <date> 23:39 PDT: the harness refused the message
> it composed for the pass; latest: scheduled pass's message is 47768 bytes,
> limit is 32768 … Each of those is a failed firing rather than a partial pass:
> nothing was asked of the role and nothing was spent, and the next firing meets
> the same refusal until its cause is fixed. It has stood for 1h0m.
>
> Next: the harness's — the harness refuses what it composed for the pass, which
> is a defect in the harness rather than anything waiting it out will end; every
> firing meets the same refusal until the harness is fixed, and the first firing
> that takes a turn clears this

## An item claimed with nothing working on it

The stall reading has a blind spot, and neither state above can see it either:
**an item the tracker calls in progress with nothing working on it**. A stall is
derived from ready work going unstarted, and an item the harness claimed is not
ready — so a machine whose only startable work is sitting under dead claims reads
as a drained queue, and the stall is silent about it by construction. Four
nights of throughput in one week once went that way.

The audit is the watch loop's rather than the sink's, because giving a claim back
is directing work and this surface does not direct work. What arrives here is
what it did:
[the harness gives the claim back and ends the record of the run that left it](../why-work-is-not-starting.md#claims-with-nothing-working-on-them),
so the developer slot is free, and the item is pullable again unless its run is
the development manager's to decide, which the message then says. The sink says
each release once — in the item's own thread, shown at the top of the channel as
well — and sends it to nobody directly, because nothing in it waits on a person:
the harness has already put the item back. Once is the
log's position rather than this process's memory, so a restarted sink re-says
nothing; and it is never repeated, because what follows a release is the item
being pulled again or her decision about its run, and each says so itself.

