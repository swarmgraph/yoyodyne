---
id: the-triage-docket
kind: guide
title: The triage docket
covers:
    - internal/triage
    - internal/chat
    - internal/orchestrator
checked_at: b0ffac9be8c6ef25d3d514e9a2a6fc421cd4133f
built: built
parent: stopped-runs
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-08T15:24:20.787072Z
    reason: 'Document placement (yoyodyne-fq4h): places the triage docket guide under the stopped-runs part, whose subject is the development manager''s decisions on stopped work; the conversations part says it does not cover those. The section text is from main at 21a9c9e3 with one wording change the word check required (''out of its cadence'' becomes ''ahead of its usual schedule''), and the covered code paths are restated so none drop.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T15:24:20.787072Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5668, for document-5668.1 under the automatic approval policy
---

# The triage docket

Part of: overview > stopped-runs

For an operator who wants to know how stopped work reaches the development
manager. It answers what puts an entry on her triage docket, what an entry
carries, how entries close, and three decisions she takes outside it: the
brake's hold on intake, which of two machines' versions stands, and resuming an
approved change. What she decides about each entry is in [deciding what becomes
of stopped work](deciding-stopped-work.md).

The development manager is given one more thing: the **triage docket**, the work
that has stopped moving. It reaches that conversation the way the backlog
reaches the Lead Product Manager's — carried in the context rather than by you
noticing something went quiet. What she is shown is a window onto it, described
below: the live entries, one per stop of a run, every stoppage nobody has decided
before any she has, oldest first with anything critical ahead, and a count of
what did not fit. An escalation handed back to her, by the Lead Product
Manager answering it or by one to you being found not yours, is among the
critical ones, so it is in front of her at her next pass.

**A scheduled sweep carries it too.** The context is built when her conversation
opens, and a [recurring task](../configuration/recurring-tasks.md)'s pass
resumes that conversation rather than opening it, so the docket she held was the
one from whenever the conversation began. So every firing of a development
manager's task — a summons from the intake brake included — builds the docket
again and puts it in the message that wakes her, in the same listing her
conversation carries, whether or not anything was delivered since her last turn.

Four things put an item on it. A run stops with
its change still there, an approved publication does not finish, dispatch
declines to start an item whose stated prerequisites the tree does not meet, and
a developer or a reviewer says the item cannot be met as it stands.

The last is the only entry that is a judgement rather than an observation, and
the only one raised before anything has been spent failing. Either role can say
it in the round it reached — the developer as a landing outcome, the reviewer as
a verdict — and the run ends there with nothing integrated and the item parked
until its owner amends it and releases it, or she retires the raise. What she is
being asked for is a decision about the item rather than about a change: replan,
park, resequence, or redirect, and then what becomes of the raising run's change
once the item is amended — [deciding what becomes of stopped
work](deciding-stopped-work.md#deciding-what-becomes-of-stopped-work) says how a raise is decided.
[Saying the item cannot be met](../work/how-a-run-ends.md#saying-the-item-cannot-be-met)
says what each role writes to raise one.

A stopped run reaches the docket by either of two routes. Most of them end on a
durable blocker, which dockets itself as the run stops, or which a `yoyo
reconcile` sweep records and dockets for a run whose process died. The rest died
before anything could record one — a push the remote refused, a backend that
broke mid-attempt — and those are docketed on the reason they gave for dying,
once the run is terminal and the change it made is still on its branch or in its
worktree. The two are one class because they are one fact to whoever reads them:
the work is still there and nothing is going to pick it up on its own.

An unfinished publication is docketed too: one the harness already recorded as
outstanding — a merge the forge dropped, or one it performed that could not be
confirmed — and one that has simply been sitting unmerged past
`triage.stuck_merge_age`, unless an update of it is due and
[the epics the operator named](../epic-mode/which-epics-the-factory-works-on.md#which-epics-the-factory-works-on)
refuse that update. A merge the forge is still holding is never docketed
as only that: its entry carries the checks the last reconcile sweep read — which
failed and on what files, and how far behind its target the head is — or says
that no sweep has read them yet. A red one rarely stays queued long enough to
be docketed at all, because the sweep brings a head that fell behind its target
up to date and hands back one whose own change fails
([recovering interrupted runs](../recovering-interrupted-runs.md)). Nor does any other
merge stay queued past that age: the sweep then asks the forge why it has not
merged, withdraws it, and dockets the run as a stopped run whose line says what
the forge reports holding it and what would let it land. A repair decided on it
brings the kept change up to date with the target and queues the merge again,
where the run can be replayed; the line names the re-run where it cannot.

A run whose change the harness's merge queue landed is never docketed for its
own pull request, which is not how its change reached the target. Nor is a run
whose change still waits its turn in the queue, however long it has waited
past `triage.stuck_merge_age`: while the queue's own record shows its entry not
yet landed, handed back, released, set aside or passed over, its request is
left off the list. Once the queue hands the change back or lets it go, the
request is listed again as it would have been, with its reason. A queue whose
record cannot be read hides nothing. A request listed from the run's record
leaves the list once the landing is on that record. A line an earlier build
wrote for such a request is closed by the harness at the next build of the
docket, naming the commit and the queue entry. A wait the development manager
recorded on it gives way, so it does not come back when the wait runs out.

Each entry carries the evidence rather than a summary of it: the blocker in the
words it was recorded in — or, for a death that recorded none, the failure the
run gave, labelled as what it is so nobody goes to the item for words nobody
wrote there — the reviewer's own findings, the check that was
failing and what it printed, the branch and worktree that were preserved and
whether they still exist, the developer session the run was working in, what the
forge says about the merge, and the counters
saying how many review rounds the item has accumulated against the configured
cap and what a repair grant would be worth. A decision made without those last
ones is a decision the cap then contradicts. The session is on the entry because
a decision turns on it: a repair carries it on, and a re-run discards it along
with whatever it left uncommitted — which is most of what there is to decide
about a run [a stall stopped](deciding-stopped-work.md#deciding-what-becomes-of-stopped-work), where the
entry says outright that the session is resumable and what continuing it costs.
An entry for a re-run that was to start from a kept change and started from the
target branch without it says so under "Started without its kept change", in
the words the item's note was given: which run's change it was, why it was not
brought in, and what branch the run started from.

An entry states that something stopped; it decides nothing, and nothing decides
it for the development manager. Docketing is keyed to what stopped, so a run
that dockets its own ending and a sweep that settles it afterwards produce one
entry between them, and a run that is merely parked — waiting out a usage limit,
held by a directive, or paused by you — is never docketed at all, because it is
owed a continuation rather than a decision.

**A decision closes the entry it settled**, which is the other half of that
lifecycle: an entry is created where work stops and closed where somebody
decides. The docket is rebuilt from the durable records at every scan, so an
entry nothing closed came back on every docket after it — and four of the seven
decisions that settle a stoppage spend no budget, so nothing the harness reads could tell a stoppage
somebody had settled from one nobody had looked at. The decision is recorded
beside the entry rather than over it: the entry stays on the log, which is what
stops the same stoppage being docketed a second time from the same records, and
what a reader is shown is the join of the two. Where the harness itself
closes a stop of a run that has a run record, such as settling it, taking the
work on, or closing it with its item, the closure is kept on that run's record
rather than beside the entry in the log, and is read from there. Her own
decision about the stop of such a run is kept on that run's record too, beside
the stop it answers, and nothing of it is written to the docket's log or to the
item's list of decisions; what it spends, and what it gives back by replacing an
earlier decision, is still written to the item's triage record in the same act.
Her decision settles every entry of the run that was open when she made it, its
unfinished publication included. Closures and decisions written to the log or
the item's record before this are still read, and a decision of hers in the log
made after the harness's closure is read as the later word, as it was when both
were kept beside the entry. So the docket in that conversation is the stoppages
nobody has decided about, and a settled one is neither listed there nor
delivered again. A repair or a re-run she decided is the exception until it ends,
as below.

**An entry closes with its item.** Every entry is about a work item, and a
closed item asks nobody anything, so when the item is closed or retired the
harness closes the entries standing for it, recording the decision
`item-closed`, who closed the item and how, and when. That is every class but
one: an unfinished publication asks about a merge the forge holds rather than
about the item, which closes as its change is integrated while the merge can
still be dropped or stuck afterwards. So that entry stays until the publication
settles or the development manager decides it, `rearm` included. A run whose
change lands, and the Lead Product Manager's `close` and `retire`, close the
item's entries in the same act, and the Lead Product Manager is told how many.
Every `yoyo reconcile` sweep lists the items the tracker holds as closed and
closes any entry still standing for one. That catches an item closed by some
other hand, the merge a sweep settles among them, and the entries left standing
from before this existed. The sweep reports how many it closed
(`closed_with_item` in `--json`). Nothing did this before.

**What closing does not do is silence the same work stopping again.** A repair
continues the run that stopped, so a repaired run that dies again is a fresh
stoppage under the identifier the settled entry carries — and it is docketed,
because what the decision settled was the stoppage rather than the run. The scan
compares the two: work that stopped after the decision about it goes back on the
docket with the blocker it stopped on this time — and is delivered into her
conversation by the watching pass as the first stoppage was, since the record of
that delivery is about the stoppage it delivered and not the run — and work
nothing has happened to since stays settled. Each stop of a run is its own
entry, worked out from the run's own record of its stops: a run that stopped,
was taken up again and stopped again is two entries, and a decision or wait is
joined to the stop it was made about, so a wait on the first stop leaves the
second listed. This holds for a run that died before it took its item and for
an escalation as for a stopped run: each is worked out from the run's record,
and a stop that was escalated, or a death before the item was taken, is listed
as that even where the only line on the docket naming the run was written for
another kind. An escalation about an earlier stop stays its own entry beside a
later stop of the same run rather than being folded beneath it. A stop a line
on the docket and the run's record both hold is listed once. A stop the
development manager has to decide is marked on the run's record as it is
written, an escalation, a run that died before it took its item, a run she
stopped herself and a re-run she decided that ended with no blocker always
among them, and the index of run records names every run keeping such a stop
that is not settled for good, so it is listed even where no line on the docket names it; a stop written before
that mark existed is listed only through its line. Nothing writes a line on the
docket for a stop of a run that has a record — a stopped or cancelled run, a
re-run she decided that ended with no blocker, an escalation, or a run that
died before it took its item — as the run ends or when the docket is built,
nor for a stuck publication or a merge disagreement of a run that has a
record, when the docket is built or when a reconcile sweep writes the
disagreement on the run; the lines written for them before that are kept and
never changed, but a stop the run's record keeps is listed from the record:
its line gives only the time it was written, which an old decision is joined
by, and the item's figures as they were read then, and where the line and the
record say different things about why the run stopped, the entry says what the
record says. A decision about that stop in the old log of decisions settles it
only where the run's record carries no decision or closure of its own for the
stop. A line still finds a stop written before the mark existed, and a line
about something that is no stop on the record, or about a run with no record,
is listed as it was written. A stop the harness declines to continue itself, after a stall or at
its checks, is not closed and written again: it stays open on her list from the
run's record, which now says the harness will not continue it. A second stop of
a run whose first is still undecided, such as a round the environment refused,
is its own entry, and says what the record says of it, the refusal included. A
run that landed with environments still to be checked still gets its line. A set-aside merge queue run still gets its
line. An attempt that never became a run has no record, so
its line is still written. A stop she asked for carries
her request on the run's record, so its entry says who asked and why, and only
her decision is written beside it, closing that entry; where the list does not
show the stop, nothing is written at all. The index also names every
run whose record says its publication is unfinished or carries a merge
disagreement, and every document run handed to her or whose pull request is
still open, and stops naming either once the record says the publication is
finished or handed back, so a stuck publication, a disagreement or a stopped
document run is listed with no line too: one stuck only on its age once that
age has passed. The docket's build writes no line for a document run; one
written before that is kept and still read. Her retry or retirement of a
document run records the date of the publication it answers, and settles every
entry of the run dated no later, under whatever kind it is listed, the
escalation the reviewer raised on the same stop included, and no later
publication. A retry or retirement recorded before decisions carried that date
is bound to the run's last stop before it was made. Each says when it stopped, in your local time with the zone, and
how long it has waited since. A run whose record cannot be read is still listed
from the docket's own line, saying its record could not be read and why; one
the index names for a marked stop, an unfinished publication or a document run
with no line is listed once, saying only that its record could not be read.
The index stops naming a run for its marked stops once nothing is left for
anyone to do about any of them: each is closed by the harness in a way that ends
it, by a merge it confirmed, the item found closed, or a stop left by a stall it
continued. Such a run is not read for the list at all, so the count of decided
entries leaves it out. A wait, an escalation, a decision still being carried out,
or the harness taking the run on keeps it named, and a later stop names it again.
Listing the docket writes nothing, to the docket or to any run's record.
**A decision to `wait` is the one that lapses rather than
settling anything**: it says nothing is to be done yet — the forge still has the
merge, or the stopped run is waiting on something that moves without her — so
the entry comes back once it has been sitting there for another
[`triage.stuck_merge_age`](../configuration/triage-thresholds.md#triage-thresholds), carrying what
was decided last time so whoever gets it knows they have seen it. Until it comes
back it is still listed, last, after every entry nobody has decided, saying until
when, and the line counting what the docket could not list says how many of
those are waits; once the wait runs out it is among the undecided again, at the
age it had when it first stopped. A wait that names the work it waits on has no
such window, and comes back when that work is closed instead, as the next
section says. Neither kind comes back once the harness has taken the stopped
work on itself — resumed its integration, continued it at its checks or after a
stall, or confirmed its merge — or a later run of the item has held or landed
its approved change: the harness's own closure replaces the wait, so
a merge finished on her request does not return to her when the wait would have
run out. **A later decision of hers about the same stoppage replaces the one
standing**, so the entry shows the decision the harness acts on: a second wait
replaces the first, whatever the first waited on, and the same wait recorded
again renews it, so the time the entry shows moves to the renewal. Two things are
left in place: any other decision recorded again the same, and a wait naming
nothing recorded over a repair or a re-run still to be carried out, which stays
standing because it is what she is waiting for; she is told so as she records
the wait. A closure the harness made itself is not replaced by a
later decision. **A repair or a re-run she decided stays listed while it is
being carried out**: after every entry nobody has decided, with a line saying the
decision is being carried out by the harness and asks nothing of her. It leaves
the list once it has been carried out and checked, and comes back as a question,
as the next sentence says, if it is refused. **A repair or
a re-run the harness tried to carry out and could not comes back the same way**:
the entry is listed again carrying the decision she made and the check that
stopped it — which check, what it said, and what would clear it — so a decision
she recorded that is not happening is read as exactly that rather than as a
stoppage nobody has looked at. What it asks of her is that check; deciding the
same stoppage again is what the budgets refuse. One waiting on a check that
clears by itself — your pause, your intake hold, a full harness — is listed
worded as waiting, and it leaves the docket again the moment the decision
fires, whichever hand fires it. [Recording a decision is what causes
it](deciding-stopped-work.md#deciding-what-becomes-of-stopped-work) says what fires one.

## Deciding the brake's hold on intake

Two decisions of hers are about no run at all: this one, and which of two
machines' versions of an item stands, described next. When the failure-storm brake holds
intake — that many runs blocked in a row, with nothing landing between them —
the poll that trips it summons her sweep ahead of its usual schedule with the runs that
blocked and the reason each blocked in the message that wakes her, and what it
asks first is what happens to the hold. She records that as a `brake` action,
which names no item and takes one of three decisions: `release`, because the
stops were verdicts on three changes rather than on the machine, and the
watching session lifts the hold at its next poll; `probe`, to keep the hold and
have the session start one probe run now, which reopens intake if it lands and
keeps it held — and summons her again, with the probe's own stoppage — if it
blocks; or `escalate`, to keep the hold and hand it to the Lead Product
Manager, who decides whether intake reopens, which she makes with a report at
`warning` severity so it reaches her. You are told and may release it, and it
never waits on you: the brake summons the development manager, never you. The
other way it is escalated is the harness's: the summons names which cycle of
the loop it is and at what cycle the harness stops asking, and at
`execution.brake_escalation_cycles` blocked probes with no escalation of hers
the harness escalates the hold to the Lead Product Manager itself, after which
a `probe` decision is refused and a `release` still lifts it. The decision lands on the hold's own
record, naming her conversation and turn, and it lifts and starts nothing from
the conversation: the watching session reads it at its next poll and acts. A
`brake` decision aimed at a hold you placed is refused, because that switch is
yours. The runs themselves are triaged as above, entry by entry, and neither
kind of decision decides the other. Where she records no brake decision by
`execution.brake_cooldown`, the session probes by itself; the whole of that is
in [pausing everything, and resuming it](../choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it).

## Deciding which of two machines' versions stands

With team mode on, each forge check merges the tracker's export from the shared
branch into this machine's tracker. Where two machines changed one item in ways
that cannot be merged, the harness changes neither version, holds the item so
nothing it chooses starts it, and puts a report on the development manager's
list naming both versions ([the tracker between
machines](../supervisor-passes.md#the-tracker-between-machines)). She settles it with a
`keep_version` action naming the item and one of two decisions: `here`, to keep
this machine's version, or `shared`, to keep the version in the shared export.
The decision is recorded on the hold, naming her conversation and turn, and the
conversation changes nothing else: the next forge check carries it out and ends
the hold. Where the shared export removed the item, `shared` is refused, because
the harness cannot remove an item from the tracker, and the hold stands; she keeps
`here`, and asks the Lead Product Manager to retire the item if it should not go
on. With team mode off, `keep_version` is refused, because no check would carry it
out.

## Resuming an approved change the environment stopped

`yoyo triage resume <run-id>` is the one action here that carries out no
decision, because the stoppage it answers asks for none. A change the reviewer
approved can still stop short of the target branch for reasons that are not
about the change: the primary checkout carrying an edit you had not committed, a
tracker read that timed out under load, a forge or a network that went away.
Each of those ends the run, and each used to reach the development manager as a
stoppage to decide about — where every decision she could record spent something
for it. A repair was refused outright, because the run recorded no findings,
failing check, or refused paths to hand back; a re-run spent the item's re-run
budget and bought a fresh run and a fresh review of a change nobody disputed.

So the harness records such a stop for what it is. Where the change was approved
and nothing was promoted, it writes an *integration stop* on the run: the cause
and the step. The docket entry, the channel line for the stop, and the refusal
`yoyo triage repair` gives for such a run each say the change is approved, what
stopped it, and that `yoyo triage resume` is what it needs, while the run's
branch is there; once the branch is gone they say so and name a re-run instead.
The resume makes the run live again at exactly that step, with the approval it
already has, and the pipeline promotes it without invoking anybody: no
developer attempt, no review round, no repair grant and no re-run. It is
recorded on the run as a continuation rather than an attempt, `/status` says
**approved, resuming integration** while it promotes, and the item's notes
carry the harness's account of the stop, with any `--reason` you gave.

Asking for a resume is refused, with nothing written, where the run's record
does not show an approving verdict standing, no promotion, an integration stop,
its branch still there and fewer than sixteen resumptions; where the primary
checkout still cannot be promoted from; where the item is closed or waiting on
other work; and where the preserved worktree is not as the harness left it or
no longer holds the approved change. Your hold on intake and a full harness make
it wait rather than refuse.

Two causes are resumed by the harness itself, with nobody typing the command.
The first is the tracker, GitHub, or the network not answering — a reset
connection, a tracker call killed at its time limit, a forge that went away. A dropped
connection is waited out under the operating rules, and an approved change it
stopped is waited out the same way. At each pull the harness's own pass over
stopped work tries the same resume: it lists the target on the remote and reads
the item from the tracker before it writes anything, and while either still
does not answer it writes onto the run what it is waiting for and when it last
tried, and tries again at the next pull. Once both answer it resumes the run
exactly as the command would, charging nothing, and the change lands. The
second is an approved change the merge queue let go without landing it, for
something that says nothing about the change: the same pass resumes the run from
its kept commit in the next free developer slot, ahead of fresh work, and the
commit is admitted to the queue again. For both, `yoyo
status`, the docket entry, the hold the pull reads, the factory health check,
and the item's notes all say the harness resumes it by itself and name no
command; `yoyo status` and the health check add what the last try was waiting
for and when. A try that meets anything else — a worktree that is not as the
harness left it, an item closed meanwhile — stops the harness trying: it writes
why onto the run and the item, and the stop is then the development manager's
like any other, with `yoyo triage resume` still the way to finish it once that
is settled. A decision she records about such a stop is carried out instead of
the harness's own try. Every other cause is resumed only when asked, as above.

Everything you type as a command — `/status`, `/backlog`, `/show`, `/work`,
`/reports`, `/refresh` — means the same thing in every conversation, because
those are your authority carried out by the harness rather than anything the
agent did.
