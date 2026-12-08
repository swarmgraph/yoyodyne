# What comes back to you

*For an operator asking what the work cost and what came back. Part of
[yoyo's documentation](../README.md#further-reading).*

Most of this guide has moved into the guides folder, split by reader:
[what comes back to you](guides/reporting/README.md) lists
[what the work cost](guides/reporting/what-the-work-cost.md),
[how work items and wording are shown to you](guides/reporting/names-and-wording.md),
and [what agents report, and what they propose changing](guides/reporting/what-agents-report.md).
What is still here, reporting into Slack and the Slack messages that need you,
moves into the guides folder next.

## Reporting into Slack

Everything in the guides listed above needs you at the terminal, which is the
wrong requirement for work that runs while you are not. `yoyo slack` is the same account of the work in
a Slack workspace: one thread per work item, one message per milestone, and every
report an agent filed beside the item it was filed on. The backlog moving is a
milestone too — work admitted with the goal it serves, decomposed, attributed, or
reordered — so the queue changing is as visible as the runs it feeds. What the
top of the channel carries out of all that is what is important or needs you, and
nothing else; the rest is in the threads and in the durable records, and
[`docs/guides/slack/slack-channel.md`](guides/slack/slack-channel.md#what-it-posts) says which is which. Each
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
SLACK_BOT_TOKEN="$(security find-generic-password -s yoyo-slack-bot.<product id> -a yoyo -w)" \
SLACK_APP_TOKEN="$(security find-generic-password -s yoyo-slack-app.<product id> -a yoyo -w)" \
YOYO_SLACK_SECRET_NAMESPACE=<product id> \
exec yoyo slack
```

`YOYO_SLACK_SECRET_NAMESPACE` is not read as a credential and is not one: it is
how the sink records whose secrets it was launched with, so
[`yoyo doctor`](guides/setting-up.md#checking-the-installation) can tell a sink that is merely
running from one that is running for this project. Leave it out and the sink
still works; what is lost is anything being able to notice when it is wrong.

On macOS, `yoyo slack ensure` is that launcher done by the harness: it starts a
sink only if nothing is reporting for this product, reading this product's own
keychain items into that one process. It is safe to run on a schedule — an
unattended pass every few minutes meets a running sink and does nothing — and it
is safe on a machine running several harnesses, because whether a sink is
running is asked of this product's lease rather than of the process table, where
one project's `yoyo slack` answers for every project's. With the Slack service
enabled in the [`services`](guides/configuration/setup.md#services) section, the product's
supervisor makes that same start for you:
[`yoyo start`](guides/starting-and-stopping.md) starts the
sink with the rest of the product and starts it again whenever it dies, within
the supervisor's bounds, so the timer is no longer yours.
[`docs/guides/slack/slack-setup.md`](guides/slack/slack-setup.md#6-start-the-sink) has the rest of it.

**What each severity means in the channel.** `critical` is what reaches you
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
stoppage whoever decided it; on 2026-09-25 that paged the operator for an
approved change that lost its race for main twice and waited on the development
manager to re-run it.

**The top of the channel reads as a status board.** Each thread's opening message
carries one reaction saying what that item is doing now — working, with the
reviewer, blocked, or landed — replaced as the record moves and taken off when it
stops being true. So which threads need you is answerable by scanning the channel
rather than by opening them. Those four are the whole vocabulary: a status is
about the item where a severity is about one message, and the two never share a
symbol. It needs the `reactions:write` scope the checked-in manifest asks for, and
a workspace that refuses it costs the board and not one message.

One message there is a state rather than an event, and it is the one an overnight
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

A [diverged target](operations.md#unwedging-a-target-branch-that-diverged-from-the-forge)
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

Under that sentence it carries [the four lines](operations.md#where-the-harness-stands-the-four-lines)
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
stale](operations.md#where-the-harness-stands-the-four-lines) — `Program managers
stale: 1 of 2 (factory-pgm)` — where any is. That count rides on this message
and on nothing else: a stale instance is something you review when you choose,
so it never causes a message of its own.

Before this the message said that choosing had stopped and
nothing whatever about what the machine was doing instead, which is exactly what
somebody woken by it at three in the morning then had to reconstruct. A sink
assembled without a way to read them says so in the message rather than leaving
them out: a message that simply lacked the lines is indistinguishable from a
harness with nothing in any of them.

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
[the session moves onto the installed build itself](guides/work/decisions-and-watching.md#taking-up-a-build-deployed-over-the-session),
between the runs it is carrying, within 15 minutes of falling behind or past
the time limit of a merge queue check it waits out. So the sink reads the
supervisor's record beside the count, and is silent while the session runs the
installed build (the next one being made, if any), and while it moves onto a
newer installed build within that limit. It says something, every `--heartbeat` while it
stands, only where something has stopped:

- a landing that changes the build has stood unbuilt and uninstalled for twenty
  minutes, past the time a build takes: a warning that the main line's build is
  failing, or that the checkout holds uncommitted changes to what gets built,
  which the supervisor will not build over;
- the move is past its limit: a note while what holds it is named on the
  supervisor's record, or the supervisor is about to restart the session, and
  a warning once the limit is twenty minutes past with nothing named;
- no supervisor is running, so nothing builds or installs a landing: a note,
  and a warning from six landings behind.

Who moves each is [the ownership registry's](designs/ownership-and-the-operator.md)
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

**It is a self-hosting line, and it says so rather than assuming it.** The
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

The third of these states is the one the other two structurally cannot see: **the
harness having stopped doing anything at all**. Everything above is read from
something a process wrote down about itself — a hold somebody placed, a session
saying it is idle, a build a session stamped — which works exactly as long as
that process is alive to write it. On 2026-09-01 a watch session died on a
transient tracker read at 06:05 and wrote nothing further: no stop, no idle poll,
no run, no hold. For seven and a half hours every surface here was correct and
silent, and the operator found it by noticing.

So something reads the absence. When nothing has started for ten minutes, the
tracker reports work ready, and no hold, no full machine, no still-moving run and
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
seconds before the pull that refills the slots is therefore not a stall. Until
yoyodyne-ifd.428.19 the measure was the last start alone, and the watch read a
stall in exactly that gap every time a batch of long runs ended. On 2026-09-24
the last twenty alarms were all that false alarm. A line whose slots stay free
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
waiting. The stall is counted from the later of that moment and the last held
slot. Work that became ready a minute after an idle night has
waited a minute, and a scheduler that restarts just after work became ready is
not a stall at its first reading.
[The operations guide](operations.md#when-nothing-happened-at-all) has the rest.

**The sink says it and does not notice it.** What notices is the harness's own
loop — [`yoyo work --watch`](guides/work/decisions-and-watching.md#noticing-that-nothing-is-starting), on
every pull and at most once per `--stall-after` — and
[`yoyo reconcile`](operations.md#recovering-interrupted-runs), which takes the
same reading on every sweep for the case the loop cannot see: itself being dead.
The product's supervisor runs that sweep on its
[maintenance pass](guides/supervisor-passes.md#the-supervisors-maintenance-pass), every
`services.maintenance.every`; scheduling `yoyo reconcile` yourself is needed
only where that part is off or no supervisor is running.
Both take the threshold under that name. That division is `yoyodyne-ifd.295` and
it exists because everything on this page is opt-in: reporting is an observation
and never a gate, so while the sink was the only thing taking this reading, a
product that never started one recorded no stalls at all and its
[`yoyo status` history](operations.md#when-nothing-happened-at-all) was
permanently empty — the instrument that exists so silence is impossible, absent
for exactly the installations least able to notice. The sink says where the
reading is taken every time it starts, so an installation that had it cannot lose
it quietly. `yoyo slack --stall-after` is still accepted so a launcher passing it
starts a sink, and it decides nothing; the sink says that too.

**Ten minutes is a default.** It used to be half an hour, and half an hour was
not what it cost: the tracker read this turns on was taken once an hour, so the
number an operator could set was not the number that decided when they were told,
and a harness that stopped could be quiet for ninety minutes before anybody
heard. That is what happened on 2026-09-05, and what the operator said about it
is that their bar is minutes rather than an hour. A watching session holds to that
number exactly, because it takes the reading itself as it polls. Where the
session is the thing that died, what decides the latency is the number and how
often the sweep runs — a sweep every half hour makes a ten-minute threshold mean
half an hour — which is why the two want setting together. Every legitimate
reason for a quiet line is named and read first,
which is what makes a margin measured in minutes safe: the two switches, a run in
flight and still moving, a product nobody watches, and the provider's own usage
window.

**It is deliberately not a model-based watcher, and nothing on this path may
become one.** Every watcher the harness has that asks a model something — the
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

> Paused on the provider's usage limit until 2026-09-05 06:43 PDT. Nothing has been chosen on
> this product for 30 minutes; nothing has stopped and nothing is waiting on
> anybody, and the harness asks again when the window lifts.

That opening is the operator's own acceptance rather than a house style: when the
system is paused on a provider usage window, the cause is the first words of any
message that reaches them. It was bought the same way the rest of this was: on
2026-09-05 ninety minutes of a window read as a machine that had quietly stopped,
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
stands, above [the summary](operations.md#where-things-stand-in-five-answers-the-summary)
and [the four lines](operations.md#where-the-harness-stands-the-four-lines).

**It gets louder as it stands, not quieter.** It used to be said once per stall
and then nothing while the stall stood, on the reasoning that a stopped machine
is either acted on or it is not. On 2026-09-07 it was not: the alarm fired at
02:48Z, said nothing more by design, and a line fully stopped for over four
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
[`yoyo status`](operations.md#when-nothing-happened-at-all), which is the only
place it exists: a stall leaves no other trace, because the process that would
have left one is the process a stall means has died.

The brake's hold is the same shape one layer over, and is said the same way.
A hold [the brake placed](operations.md#pausing-everything-and-resuming-it) asks a
person for nothing while the development manager is deciding about it or a
probe is running under it, and the hourly line says so at note severity, naming
her move and where the summons-and-probe loop stands — which cycle it is, and
at what cycle the harness stops asking — so a note repeated through a night
says how much longer the loop goes on. Once it has left that loop — she
escalated it, the harness escalated it at that bound, or it was written before
the brake summoned anybody, which is the hold that stood for two hours on
2026-09-19 with a free slot idle — the hourly line gets louder as it stands: **a
`warning` while it is young, and `critical` once it has stood two hours**,
until intake is released. It names the owner the ownership registry gives the
hold — the Lead Product Manager for an escalated hold, the development manager
for one written before the brake kept a record of its own — and it is tagged to
the operators only where the registry names him, which for a brake hold it never
does: the brake summons the development manager to decide, never the operator,
and the operator is told of an escalation once, by the message below. The
operator's own intake hold is a state they chose to sit with and stays the
hourly note it was.

### A brake hold the harness escalates

The one message about a brake hold the operators are told of directly. On a
machine that stays broken the brake's loop goes round — each blocked probe
summons her again and restarts the cooldown — and nothing about it got louder
unless she escalated it. After
[`execution.brake_escalation_cycles`](guides/configuration/runs.md#watching-instead-of-draining)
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
> not escalating it (the last probe run, of yoyodyne-ifd.405 (Every yoyo verb
> runs from inside a harness-managed worktree), blocked: the checks failed on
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
[the trip's own message](#a-finding-that-needs-your-hand), which already names
the Lead Product Manager as the one to move.

### The provider holding every role

The window above is a session's own account of a limit it met, and it is only
written when the session choosing work is the thing refused. Between
2026-09-08 and 09-13 it was not: the session was idle over items waiting on a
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
> 2026-09-12 20:00 PDT: all 5 agents run on opus and none names an alternate,
> so nothing fails over; 134 turns refused since 2026-09-08 00:38 PDT. Nothing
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
same reading [`yoyo status`](operations.md#where-the-harness-stands-the-four-lines)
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
fail over to — is what [`yoyo doctor`](guides/setting-up.md#checking-the-installation)
names under `failover` before any window closes.

### A provider nobody can reach

The two states above have a reset. This one has none. From 2026-09-17 18:17
local the Claude Code login on the operator's machine had expired: every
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
> answers; 3 turns refused since 2026-09-17 08:17 PDT (claude-code, account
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
tasks is in [operations](operations.md#waiting-out-a-provider-nobody-can-reach).

### A recurring task failing before its first turn

A provider nobody can reach ends when it answers. This does not end by waiting.
From 06:39Z on 2026-09-26 every development manager sweep was refused before its
first turn — the harness held the message it had composed for the pass to the
bound on what a person may type — six times in a row, and every triage decision
the sweeps would have made waited a day. Nothing reached the channel; the only
account was a line per firing in the sweep log.

So a recurring task whose firings fail before their first turn twice in a row —
a message the harness refused, a conversation that would not open, a turn that
would not assemble — is said here from the same derivation `yoyo status` lists
it from, [on the attention line](operations.md#reading-what-the-recurring-tasks-found):
**once as a `warning`** when it becomes an entry, and **once more as
`critical`**, sent to the operators directly as well, once it has stood two
hours. It is not repeated beyond that, since the attention line carries it
while it stands. The first firing that takes a turn ends these pre-turn messages,
and a later run of failures is said as a new one. After three failed executions,
the [product pass finding](guides/supervisor-passes.md#the-supervisors-maintenance-pass) also
reaches the factory-flow program manager and remains until the pass next
carries out its work, finished or with more waiting.

> The recurring task development-manager-sweep has failed before its first turn
> 2 times in a row since 2026-09-26T06:39:00Z: the harness refused the message
> it composed for the pass; latest: scheduled pass's message is 47768 bytes,
> limit is 32768 … Each of those is a failed firing rather than a partial pass:
> nothing was asked of the role and nothing was spent, and the next firing meets
> the same refusal until its cause is fixed. It has stood for 1h0m.
>
> Next: the harness's — the harness refuses what it composed for the pass, which
> is a defect in the harness rather than anything waiting it out will end; every
> firing meets the same refusal until the harness is fixed, and the first firing
> that takes a turn clears this

### An item claimed with nothing working on it

The stall reading has a blind spot, and neither state above can see it either:
**an item the tracker calls in progress with nothing working on it**. A stall is
derived from ready work going unstarted, and an item the harness claimed is not
ready — so a machine whose only startable work is sitting under dead claims reads
as a drained queue, and the stall is silent about it by construction. Four
nights of throughput went that way in the week of 2026-09-01.

The audit is the watch loop's rather than the sink's, because giving a claim back
is directing work and this surface does not direct work. What arrives here is
what it did:
[the harness gives the claim back and ends the record of the run that left it](operations.md#claims-with-nothing-working-on-them),
so the developer slot is free, and the item is pullable again unless its run is
the development manager's to decide, which the message then says. The sink says
each release once — in the item's own thread, shown at the top of the channel as
well, and as a direct message to whoever the project granted `direct-work`. Once is the
log's position rather than this process's memory, so a restarted sink re-says
nothing; and it is never repeated, because what follows a release is the item
being pulled again or her decision about its run, and each says so itself.

### A finding that needs your hand

Some of what the roles find is yours alone to act on: a hook that has to go into
`.claude/settings.json`, a credential to renew, a workspace setting, a file the
harness may not write. Six developer reports of that class sat in the pile from
2026-08-17 until the sweep of 2026-09-14 reached them, and the finding that
sweep produced landed on the Lead Product Manager's own checklist, which you saw
when you asked — a month after the first was filed.

So the class is one the harness reads, and **each such finding is said to you
once, directly, tagged by member id** — the communication rule's own test for a
tag, since it is both important and yours — the pass after it is recorded.
[Operations](operations.md#where-a-finding-that-needs-your-hand-goes) says what
makes one: the Lead Product Manager handling a report, or the architect or the
development manager handling one addressed to it, with `"needs": "operator"` and
a reason from the operator's closed list, a stopped run the
development manager escalated to you with such a reason, and the
batch of recommendations an owning role argued on a recurring pass over the
changes to its documents that you decide — changes to the brief or the goals
that do not say they are consistent with their intent — one message per pass,
listing each proposal with what its owner recommends and why, for you to decide
with `yoyo amendment`. A decision the owner made itself is said afterwards, in
the work's thread, and asks nothing of you. The message says what is
needed, who found it, where it is recorded, and what ends it, so you can go and
read the whole of it:

> @operator This needs your hand: add the PreToolUse hook to
> `.claude/settings.json`; the harness may not write that file. Found by the
> Lead Product Manager, handling the report; recorded in the handling of
> report-9f2c… recorded in chat-91253e0e…, over the developer's report from
> run-4f2a…. Nothing here changes it, and this is not said again —
> `yoyo status` names it until it is done, and a later handling of the report
> records it done. Next: the operator's — only a person can act on this, for a
> file beyond every grant, which only a person may edit; a later handling of the
> report records it done.

It is said once and never again while it stands. The sink marks each finding by
name in its own durable cursors, so a second pass, a restarted sink, and every
poll afterwards send nothing more; `yoyo status` names it under `Needs a human`
until it ends, which is the record that says it is done — the report handled,
the change recorded made, the escalated run decided again or its escalation
ended, every proposal in a batch decided, or the step it asks of you failing its
check while it waits, which sends it back to the role that recorded it with the
reason ([where a finding that needs your hand goes](operations.md#where-a-finding-that-needs-your-hand-goes))
— and the mark is
dropped with it, so the same report handled as yours again later is a second
finding, said once more. An escalated stoppage is read here from the runs and
the triage record alone, without asking the tracker whether the item is still
admitted or parked, or the repository whether the run's change is still there.
So an escalation ended by one of those keeps its mark until the next `yoyo
reconcile` records the ending on the run, and the mark is dropped then. It was
said once either way, and `yoyo status` reads the queue and the repository and
drops it at once. One that ended before the channel said it is not said at all
once the sweep has recorded the ending. A
finding whose report was filed before this channel was turned on is history
like every other record from before the watermark, and is marked without being
said; its moment is the record that made it, so a handling made today of a
month-old report is today's news.

The brake's trip is sent to you the same way — directly, tagged, once, the
moment it is recorded — naming what a count did not: each run it counted, with
its item and what stopped it, and the verb that lifts it. It is not yours to
move while the development manager and the harness are working it, and its
closing clause says whose it is; it is the one hold you did not place, so you
are told it happened:

> @operator Intake is held for this product: the harness's own brake placed it
> after 3 run(s) blocked in a row with nothing landing between them, which is
> the configured brake at 3, and the development manager was summoned at … to
> decide what happens to it …; the runs it counted: run run-7c27… of
> yoyodyne-ifd.398 (A draining watch session keeps pulling and running
> recurring tasks until it restarts, …): its reviewer still required repair …;
> run run-a17c… of yoyodyne-ifd.401 (A check stage cannot take hours: …):
> check `make test` failed (exit 1) …; run run-5035… of yoyodyne-ifd.402 (A
> docket entry names the open publication and how to arm it, …): ….
> `yoyo release`, or `/release` in the conversation,
> lifts it sooner. Next: the development manager's — …

When the hold is escalated — by her, in its own account of who decided it, or
by the harness at the bound on its loop — it becomes the Lead Product Manager's
to decide, and it is said to you once more, directly and tagged, so you are
told and may release it, and only once for that hold whichever of the two
escalated it and however many times
([one message, not two](#a-brake-hold-the-harness-escalates)); `yoyo status`
names it once, under `Waiting on the Lead Product Manager`. While a hold stands the [heartbeat](#reporting-into-slack) says intake is held
every hour, runs in flight or not: a held intake is the one state said over a
run, because the runs are the ones that were already going when the line
stopped, and a free slot idle beside one is exactly the shape the 2026-09-19
trip stood in unseen. The release is said once, naming who lifted it —
`released by the operator, at a terminal (`yoyo release`)`, the conversation and
turn, or the harness and what moved it — read from the release the store
records beside the hold's absence. Your own hold is said to the channel alone,
because you placed it.

### What arrives as a direct message

Almost everything above is posted in the channel and nowhere else, because a
channel is somewhere somebody chooses to look and most of what the harness says
can wait until they do. A direct message is the exception, and it is admitted
only by naming its class — the
[slack-reporting design](designs/slack-reporting-design.md) holds the rule, and a
state fitting neither class does not get one:

- **Degraded** — the system is stopped, stale, or choosing nothing over ready
  work: something only a person fixes. The shipped states are the ones
  above — a session running a build the harness has moved well past, the
  harness having started nothing at all while work was ready, the provider
  holding every role with nothing configured to fail over to, a recurring task
  that has failed before its first turn for two hours (its critical message),
  an item that
  sat claimed with nothing working on it until the harness gave it back, the
  brake having held intake (its trip, once), the brake's hold escalated to
  the Lead Product Manager — by the development manager, or by the harness at
  the bound on its summons-and-probe loop, said to you once for the hold
  whichever it was — and
  **the line choosing
  nothing over ready work**, which is the one state that is
  asked rather than reported and is below. The released claim is a fix rather
  than a request, and it is still in this class:
  the line was quietly degraded for as long as it stood, and a second run for an
  item with nothing accounting for the first is the kind of thing a person has
  to be able to read afterwards.
- **Advisory-once** — a fact addressed to a person that speaks exactly once per
  fact, never repeated and never urgent in presentation. Two states ship in it:
  **a value the project's template has improved that this project never
  edited**, and [**a finding that needs your hand**](#a-finding-that-needs-your-hand),
  which is urgent in what it says and is still said exactly once, because
  `yoyo status` carries it from then on.

The stopped line is the hourly state above, put to you personally. At the same
moment the channel first says the line has stopped over ready work, the sink
opens a direct message with each person the project granted `direct-work` with
a bound Slack member id — the same people whose thread replies steer the work,
one conversation each — with a brief top line carrying the ask, and the context
with the answers numbered threaded under it. A line said for a promotion
waiting on the forge alone, with nothing ready to pull, is the channel's to
carry and asks nobody. **The reply in that thread
is the decision**: a number takes the option it names, anything else is recorded
in your own words, and either way it lands as one unscoped operational directive
in the record every run consults, carrying what was asked, what you chose, and
what you said. Nothing is carried out on its own — deciding to release intake
records that you decided to, and the switch stays yours. Each person is asked
once per state, because a direct message repeated hourly is what gets an app
muted, and the channel is where the repetition belongs. A reply typed in the
conversation rather than in the ask's thread — which is what tapping a phone
notification opens — records nothing and is told so, and pointed at the ask
where it is still the live one; where it has since cleared it is told that
instead, so nobody is sent to decide about a line that is already moving; and
where the sink could not read which state stands it says so rather than
claiming either. A message there that @-mentions the app is a question, and is
answered as one.
[`docs/guides/slack/slack-steering.md`](guides/slack/slack-steering.md#deciding-a-stopped-line-from-a-direct-message)
has the whole of it.

The last of those is the comparison
[`yoyo config drift`](guides/configuration/setup.md#extending-a-built-in-bundle)
prints and `doctor` and `config validate` say as an aside — every one of which is
a command somebody has to run. A harness left running for a fortnight runs none
of them, so a fix the template has since made to a persona sits unheard while the
project goes on without it. So the sink says the same thing: **one direct message
per reading that finds something new**. A reading that finds one improvement
names the setting, what this project holds, and what the template supplies now;
a reading that finds several — the first one on a project many template
revisions behind — says them together, how many and the first few by name, with
`yoyo config drift` holding what each one was and is. That is the bound on the
class: an operator joining a project a dozen revisions behind is sent one message
they can read in a sitting, not a dozen. Nothing is adopted for you and nothing
is waiting on you — the message says the move is nobody's, and it is an offer a
project is entitled to decline forever.

Once means once. Each improvement is marked in the sink's own durable cursors as
it is sent — one mark per value, whether it was said alone or among several — so
a restarted sink, a second sink, and every poll for the rest of the project's
life stay silent about it, and a later reading that finds one more says that one
alone. The mark names the value the template
supplies rather than the setting alone, so a template that improves one setting
again later is a second improvement and is said again; and a mark is dropped once
its improvement is no longer offered — adopted, edited, or superseded — which
keeps the record a statement of what stands rather than a list of everything ever
said. The comparison itself is read once per `--heartbeat` rather than once per
poll, so a sink polling every fifteen seconds reads the configuration hourly and
not four times a minute.

All of them need the `im:write` scope the checked-in manifest asks for, and the
ask needs `im:history` and the `message.im` event beside it to read the reply.
A workspace that refuses them costs the direct messages and nothing else: the
provider's hold, the provider nobody is logged into or nobody
can reach, the improvement, the released claim, each finding, and the stopped
line are in the channel either way, and the stall is in the durable
record `yoyo status` reads back.

Every message ends by saying who it waits on next. A thread is a narrative and a
narrative goes quiet — a run takes an hour, an item sits in the queue overnight,
work routed to a role waits on somebody opening a conversation — and the silence
after the last message reads the same whether somebody is working, somebody is
waiting to be asked, or nobody at all holds the ball. So each message closes on
one clause: `Next: the reviewer's — a verdict on the change.` It is the same
clause whoever is speaking, because who a promotion waits on next is a fact about
the state of the work rather than an opinion a persona has about it, and it is on
every message rather than only the ones that look final — which message turns out
to be a thread's last is not knowable when it is written.

The work that most needed it is the work no run ever touches. An item
[marked for a conversation](guides/work/choosing-the-work.md#work-a-conversation-carries) is never
selected, so no run reports anything about it, and its thread used to show the run
that could not carry it and then nothing for the rest of the item's life. Three
messages carry that journey now: the item being handed to a role's conversation,
that role's first act on it, and the close that finishes it. The handoff names
which role's conversation, taken from the marker on the item, so the wait between
being handed over and being taken up belongs to somebody by name rather than to
the anonymous role that carries it. Work marked before the marker named a role
still says only that a conversation carries it, because that is all its record
holds and a thread that guessed would name the wrong person. The close is reported
here and nowhere else, because everywhere else the run that landed the work
already says it, and this is the work with no run to say anything.

[`docs/guides/slack/slack-setup.md`](guides/slack/slack-setup.md) takes you from an empty workspace to
live reporting, and the app it asks you to create is the checked-in manifest
beside it rather than a list of checkboxes to work through by hand.

It is an observation and never a gate. Nothing waits on it: a workspace that is
down delays messages rather than losing them, because the sink reads the same
durable records the commands in the guides listed above read and catches up from its own cursors when it
returns. The moment its history starts from is written down the first time you
ever run it and never taken again, so time the sink itself spent stopped is a gap
it reads across rather than a gap in what it says. It is also half the reason no
run holds a Slack token — one separate process posts, and the harness builds
every run's environment from an allowlist rather than handing down its own, so
no agent's subprocess tree ever has a credential for your workspace in it, even
where the pair was exported in the shell that started the harness.

Replies go the other way, and what a reply is for is read before anything is
written down. An instruction in a work item's thread, from somebody this project
granted `direct-work` with a bound Slack member id, is recorded as a
[directive](guides/conversation/steering-the-work.md#directives-and-the-work-they-pause) against that item
— the same record `yoyo directive record` writes, with the same pause semantics
and the same resolution, so a run meets it whichever way it arrived. A question
in the same thread — one ending with a question mark — is recorded as nothing
and carried to the Lead Product Manager instead, in the same durable conversation
`yoyo chat` holds; the thread gets a one-line receipt saying it was heard as a
question, and then the Lead Product Manager's answer, in the Lead Product Manager's own
name. A reply that is neither outright is asked back in one line rather than
guessed at. The record used to take everything, and on 2026-08-30 it took the
operator's question about a phrase in a receipt as a standing instruction and
acknowledged it with the same phrase: a question in the directive record is a
directive nobody gave, and `yoyo directive list` marks any entry that still
applies and reads as one, so the ones recorded before this can be withdrawn. Every reply is
answered in its own thread, tagging whoever wrote it, with what was recorded or
why nothing was; the reply itself is marked with where its directive stands,
recorded and open or settled; and when the record later says the directive was
settled, that is said in the same thread, tagged the same way, and the mark on
the reply moves with it. A project that has granted nobody is steered by nobody.
What a reply may say is in
[`docs/guides/slack/slack-steering.md`](guides/slack/slack-steering.md#steering-the-work-from-a-thread).

Outside those threads the sink is silent, with two exceptions. The first is a
direct message it opened to ask you something: a reply in that thread is the
decision and is acted on and answered there, and a message typed at the top of
that conversation is answered saying nothing was recorded — see
[what arrives as a direct message](#what-arrives-as-a-direct-message) above.
The second is that **a message that @-mentions the app is always answered**,
wherever it can see one — at the top of the channel, in a thread it never
opened, or in a direct message with the app outside the thread of an ask, where
it is answered as a question rather than as a decision typed in the wrong place. A question about where things stand
is answered with the same four lines `yoyo status` prints, read from the same
place rather than assembled a second way. Everything else reaches **the Lead Product
Manager**, in the [same durable conversation](guides/conversation/the-conversation.md) `yoyo chat` holds
rather than in one this channel keeps of its own: a conversation begun at a
terminal carries on in Slack and back, because both are clients of one record.
The answer comes back in the Lead Product Manager's own name, in the thread it was
asked in, and it is held to the same `direct-work` grant a thread reply is —
talking to the Lead Product Manager admits work and spends money, while asking where
things stand tells a reader nothing the channel was not already telling them.

The wait for it is bounded and the failures are said rather than swallowed: a
turn gets ten minutes unless the Lead Product Manager's `time_limits.slack_turn`
says otherwise ([configuration](guides/configuration/agents.md#how-long-an-agents-turns-and-calls-may-take)),
and the Lead Product Manager being mid-turn with another
client, the wait running out, and a provider out of capacity are each answered
in the thread with what happened. A turn the channel stopped waiting for holds
the conversation until it lands, and the thread says so: `yoyo chat` queues
behind it and continues once it has landed, rather than showing a turn that is
still being written. No directive is recorded from a mention, because a
message at the top of the channel names no item to scope one to — what a mention
changes about the work it changes by speaking to the Lead Product Manager, which is
the Lead Product Manager's own doing and reaches this channel through the ordinary
reporting of its record. Commands are not carried out from here either: a
message that opens with a slash is refused with where to type it, so it costs no
turn. And every message addressed to the app goes into the sink's own log, with
what was asked in it and before the answer is posted, so being heard does not
depend on the workspace carrying the answer. It exists because the alternative
was silence, and a reporting process that answers nothing is indistinguishable
from one that has died.
