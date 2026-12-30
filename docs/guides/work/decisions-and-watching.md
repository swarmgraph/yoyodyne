---
id: decisions-and-watching
kind: guide
title: Carrying out decisions and keeping a session watching
covers:
    - internal/orchestrator
    - internal/triage
    - internal/supervise
    - internal/watchdog
checked_at: d1d8d60c1373c180dd7b8ecac91ac6361eaed89e
built: built
parent: developer-runs
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-07T00:00:00Z
    reason: moved out of docs/work.md into the guides folder, the work guide split by reader so no file is over about 60 KB; the text is moved, with work item identifiers, dates and times taken out of its running text and headings added by subject
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T17:04:24.393125Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5693, for document-5693.1 under the automatic approval policy
---
# Carrying out decisions and keeping a session watching

Part of: overview > developer-runs

This guide is for an operator running `yoyo work`, and especially `yoyo work --watch`, who wants to know what a pass does besides choosing new work: how it delivers stopped runs to the development manager and carries out what she decides, when it sets a decision aside or stops a run in flight, how it gives back claims nobody is working on, and how a watching session keeps going through failed readings, stalls and new builds. [Letting the harness choose the work](choosing-the-work.md) is how a pass chooses.

## Delivering stopped work to the development manager

**A pass also delivers stopped work into the development manager's
conversation** — a run that failed independent review after every permitted
attempt, rather than that run waiting on the docket for somebody to tell the
development manager. Only the courier changes, and `yoyo work --help` has what
bounds it. It is delivered per stopped run rather than per docket entry: a run
docketed both as that stoppage and as an escalation a role raised from it is put
to her once, as the one entry her docket folds the two into.

## Carrying out her decisions

**A pass also carries out what she decided about it.** A repair or a re-run she
recorded is fired by the pass itself, oldest decision first, as many per pull as
there are developer slots free for them — and as a session's `--limit` leaves,
since each is a run started — against a developer slot exactly as a pulled item
is. Each is carried out through `run.recover`, the development manager's
recovery tool: the repair or re-run is written on the stopped run, while the
harness alone holds that run, before it is acted on, and what it came to is
written after. A run another process holds, or one still recorded as running,
is not acted on beside its worker: the decision waits and is tried again. The
same decision is never acted on twice, and one that was acted on is checked
with `run.verify`, a repair for "repair started" and a re-run for "rerun holds
the item". A carry-out whose record on the run could not be read back has an
unknown result: it leaves a wait on the run, a follow-up owned by the
development manager that keeps the stop on her list and whose check is the run's
record read again, and nothing acts on the run until that check passes; the next
carry-out then settles what the record holds before it does anything else. **Work on a change a run already wrote and kept goes first**, ahead of
fresh work of any priority and whatever label the slot prefers, because the
longer a repair waits for a slot the more the target moves under it and the
dearer the repair becomes (the operator's rule, in [the operating rules](../../product/operating-rules.md)). That is a repair of a
stopped run whose branch or worktree is still there, a re-run of a stopped or
raising run whose branch is still there, whatever stopped it (it starts from
that change), the harness's own continuation of a check stage or of a stalled AI session, and a
finished merge. Among several of them the Lead Product Manager's order decides,
the highest priority first, and runs paused on GitHub's checks or on other work
are ordered with them by priority and then by the longest wait
([how a run carries an approved item](running-an-item.md) says how); where the
pull could not read an item's priority from the tracker, the priority the run
recorded when it claimed the item is used instead. The run's reason, on the run and on the item,
names the ready work of higher priority it went ahead of. Whether the change is
still there is the same look in the repository the hold and the docket take; a
look that fails proves nothing and leaves the decision where the order puts it.
What stops one change holding slots for ever is the bound each of these already
has: the item's repair grant and re-run caps, which the development manager may
cross five times before only the operator can, the bound on check-stage
continuations of one candidate, the single time the harness continues a run
whose AI session went silent, and the bound on resuming one run's integration. **Every other decision is ordered by priority,
and wins only a tie.** A re-run whose stopped run's branch is gone starts the
developer over from the target, and is fresh work. Such a
decision goes ahead of the queue's own work at its item's priority and below,
because a stoppage she has already judged is work chosen once, and behind ready
work of a higher priority: a decision about a priority-3 item waits while a
priority-0 item stands ready, takes the slot the walk of the order reaches its
priority with, or takes a slot the queue left empty. A pull that gave a decision
no slot writes onto the item, where her docket shows it, and onto its own
account of the pass, which ready items of higher priority went first. No fresh
run is started on an item a decision is about, whichever goes first. None of
this changes what a decision costs or which check refuses it. A document a role wrote and the harness confirmed is outside both:
its landing run takes no developer slot. It is counted against
`execution.document_landings` instead, and one that found every document
landing taken waits in the run store and starts as soon as a landing frees,
whatever the developer slots hold, so it goes ahead of nothing in the
developer queue and nothing there waits for it. Nothing already running is
stopped for it;
[writing a document from a conversation](../documents/writing-a-document.md)
says how it comes to wait. Recording the
decision is what causes it, and `yoyo triage repair` and
`yoyo triage rerun` are what fires one now rather than at the next pull. A merge
re-arm she recorded is fired by the same pass, whether the merge it makes is one
the forge dropped or one nothing ever asked the forge for — on every pull and
outside the developer slots, because it is one merge request rather than a run —
through the action `yoyo triage rearm` takes, which is what fires one now. Its
checks are that action's own: the forge's merge state, the request's head and
checks where nothing had asked for the merge before, the pre-merge check on the
remote target, and a decision standing that nothing has carried out; your pause
and your intake hold stop it as they stop the other two, and a run of the item
in flight holds it back. A re-arm about a publication whose run never promoted
its change is attempted too. It is refused on the item, naming the re-run as the
decision that applies, rather than passed over, and a refused re-arm's entry
comes back onto her docket as a refused repair's or re-run's does. Every decision the item's record holds is read, whatever its place on the docket: the
one about a stoppage docketed as a stopped run, and the item's latest decision
where it names a run no such entry stands for. A re-run recorded again about a
stoppage whose one re-run was already claimed is attempted as well, and refused
on the record — triage re-runs one docketed stoppage once — naming the item's
latest stoppage as where the decision belongs. It runs under every check those verbs
already make: your pause, your intake hold,
[the epics you named](../epic-mode/which-epics-the-factory-works-on.md#which-epics-the-factory-works-on), the item's own triage budgets,
developer capacity, and the preserved worktree being what a continued developer
could be handed back. A refusal spends nothing and is never silent: it is
written onto the item's triage record and the docket entry she reads comes back
carrying the decision and the check that refused it, naming what would clear it. From then on the
decision is hers rather than the harness's: the entry's next mover names her, and
so does the item's held line, which says what was refused and what clears it,
because a line naming the harness over a decision the harness cannot carry out
is one nobody acts on. A decision waiting on your pause, your intake hold or the
epics you named, or one no pass has attempted yet, stays the harness's. A repair counts as carried
out once its run records being handed back since the decision, however few of
its granted rounds were judged, so a repaired run that stops again is hers to
decide about too. A refusal that holds for
one item — a directive, work it waits on, a worktree somebody has been in — is
retried at a paced interval rather than every poll, so one decision that cannot
fire does not starve the ones behind it. **A refusal whose cause will not clear
on its own is recorded once and is not retried until the development manager
changes the decision.** A retired or missing worktree, a deleted branch, a HEAD
that moved from the harness's recorded commit, a superseded or missing decision,
a missing stoppage record, a publication no re-arm can make, an item that was
already closed, and a run whose record is gone are among these causes; the list
linked below has them all. The item and her docket carry the refusal's own words and the
ways forward: a re-run or an escalation, or recording a missing decision again
with an override where the budget requires it. For three of them another re-run
could be the decision just refused, so that general advice is left out and the
refusal itself names what can be decided instead: for a closed item, the item
reopened first and a decision then recorded, or a wait or an escalation; for a
run whose record is gone, a decision about a run of the item that still has a
record, or an escalation; for a missing stoppage, the run and decision that
apply. The exact item note is saved
with the refusal; if the tracker refuses its delivery, later pulls retry the
note alone and check whether it is already there before appending it. Changing
the decision or clearing the refusal does not discard an undelivered note.
A try that was refused keeps no developer slot, whether the refusal is for good
or can clear: the same pull gives the slot to the next decision and then to
ready work, and does the same where the try has not said within two minutes
whether its run began.
The refusal is delivered to her
as a new stoppage even when the original stoppage was already delivered; later
pulls neither attempt it nor deliver the same refusal again. A new decision,
including a newly recorded decision of the same kind, is attempted at the next
eligible pull. A failed reading of a branch or worktree proves neither gone and
keeps its paced retry. [The run-stop inventory](../run-stops/causes-and-refusals.md#decisions-the-harness-refuses-to-carry-out)
names the causes. A refusal that holds for everything at once —
your pause, your intake hold, a full harness — is attempted once while it
stands and again on the first pull after it lifts. Before this, thirty-three
decided items stood unfired for days because the only executor was a person
typing one of the two verbs.

Her decision to start an item that has never had a run (`start`, in [deciding
what becomes of stopped work](../conversation/deciding-stopped-work.md#starting-an-item-that-has-never-had-a-run))
is carried out on the same pass, after the work on kept changes and before the
ordinary pull, oldest decision first, and whether or not the tracker's listing
of ready work can be read: the item is read on its own. Each pass asks again
everything the decision was refused for when recorded. With no slot free it
stands and is tried at the next pull; otherwise it is claimed on the item's
triage record just before the run starts, so two passes start one run, and
given back where the run was refused or paused before it reserved a slot.

## Decisions nobody has attempted

**A decision is never silently unattempted.** Fired or refused are the two
endings an attempt has, and both are written down; the third ending is a
decision no pass hands to an action at all — held back because another run of
the item is in flight, because the slots the pull had went to decisions ahead
of it, or because the item's own record disagrees about what is left of its
re-runs — and nothing refuses a decision nobody attempts. So a decision still
standing one poll interval after it was recorded, with nothing attempted since,
is written onto the item's triage record as *unattempted*, saying what kept it
back and what clears it, and her docket entry carries it and puts it ahead of
the walk. It paces nothing: the first pass that reaches the decision attempts
it, and what that attempt comes to replaces the record. `yoyo status` counts
these beside the refused ones on its held-work line — *decisions not carried
out: 1 refused, 1 unattempted* — because the two are fixed in different places.
A re-run held back because the item is parked is neither: it is written down at
the next pass as waiting on the unparking, in place of any earlier wait, it is
not put ahead of the walk, and `yoyo status` counts the item as parked work.
A decision last refused by your pause or your intake hold and then held back for
something else once it lifts, such as ready work that outranks its item, is
written down as unattempted with that reason in place of the wait, so her docket
stops saying it waits on a pause that has already lifted. While the pause or
hold still stands, the wait stays as it is.
A fresh run or a repair held back because its item is
[outside the epics you named](../epic-mode/which-epics-the-factory-works-on.md#which-epics-the-factory-works-on) is
neither as well: it is written down at the next pass as waiting on those epics,
in place of any earlier wait, it is not put ahead of the walk, and `yoyo status`
counts the item as waiting on them. No pass attempts it while they leave its item
out, and the first pass after the item is added or joins, or after epic mode is turned
off, can carry it out.
Two re-runs once sat in that third ending for a week with nothing anywhere saying so;
[the diagnosis](../../history/diagnoses/yoyodyne-ifd-428-39-unattempted-carry-outs.md) is how.
Her docket says when each such decision was made and how long it had waited
with no run taking it up, and a request to finish a merge that is waiting says
on the item when she asked and how long ago, so a decision standing for hours
reads as that rather than as a fresh wait.

## Recoveries set aside because the work is elsewhere

**A recovery is set aside, not carried out, once its work is elsewhere.** A
repair, a re-run, or a request to finish a merge through `run.recover`, about a
stopped run, is neither offered nor carried out, and nothing is spent, where:

- the run's item has closed since the recovery was decided, whatever closed
  it: the finding says when it closed and why; or
- another item holds the run's work as its replacement: one she named in a
  stop decision as doing the item's work instead, or an unfinished item broken
  out of the run's item after the recovery was decided whose title or
  description names the run and says it replaces, rebuilds or supersedes its
  change. Carrying the recovery out beside it would build, review and check the
  same change twice at once.

It is written onto the item's triage record as no longer applying, naming the
closed item or the replacement, with a note on the item, and her docket says
it was set aside and for which item; a request to finish a merge is written
onto the run's own request as not carried out, so it is not asked again, and
the run's entry then names nobody as its next mover, with the reason it was set
aside, rather than telling her to resume the run; the item's hold, which
`yoyo status` and the other surfaces show, says the same. A
recovery she decides after the replacement was made is her deciding past it,
and is carried out as before. A re-run or a repair she decides after the close
is not set aside: while the item stays closed it is refused once and put to her,
as above, even where the item is still parked, since closing an item leaves its
parking in place and a re-run of a closed item does not wait for an unparking, and one recorded after the item is reopened is carried out. A child item that builds on the
run's change, or only cites the run, sets nothing aside.

This holds whatever became of the docket entry for the decision's run. A
decision about a run whose entry an earlier decision closed — a re-run recorded
after a repair settled the same stoppage — is attempted at the next pull like
any other, because the entry is still there to act on. A re-run of a run the
docket holds **no** stoppage of — a re-run the harness cancelled before it took
its item, say — is carried out too. The item is started again
from the target branch, claimed under the key the docket would have given the
run, so that run is re-run once like any stoppage. Every check a re-run makes
still applies, and the run only has to have ended. It is carried out whether or
not anything else of the item is on the docket: the pass looks for decisions on
every item the harness holds a run of, which are the items whose holds it reads,
and a re-run is attempted even where a later decision about another of the
item's runs, such as a wait, came after it, because the re-run still holds the
item.
Until the pass starts it, the item's hold says it waits on the harness, or on
the epics you named while they leave the item out; a re-run
refused for a cause that will not clear, over a run that left no branch or
worktree, releases the item and says so on it, as
[a refused carry-out](../run-stops/causes-and-refusals.md#decisions-the-harness-refuses-to-carry-out) does. A run of the item started since the
decision answers it, so it is not started a second time. What such a run cannot take
is a repair, because a repair re-enters a docketed stoppage's worktree. A repair
of it, or a re-run of a run the harness holds no record of, is attempted and
refused. The refusal says how the run ended and names the decision the harness
would carry out instead: the re-run of that same run for a repair, or else the
same decision against a docketed stoppage of the item that can still take it,
or a re-run of the item's latest recorded run. That refusal is shown on one
docket entry of the item, and an unattempted record or a refusal that can clear
about such a run on every one, for as long as it is her latest decision,
labelled with the run it is about. Otherwise no entry would carry it, because each entry shows only the findings
about its own run. One re-run was refused thirty-nine times this way while every entry she read
was silent;
[its diagnosis](../../history/diagnoses/yoyodyne-ifd-428-52-decision-on-an-undocketed-run.md)
is how.
A re-run refused because its item is closed releases nothing: no pull starts a
closed item, and the refusal says the item has to be reopened first or another
decision recorded.

[Deciding what becomes of stopped
work](../conversation/deciding-stopped-work.md#deciding-what-becomes-of-stopped-work) is the decision
side of it.

## Stopping a run in flight

**A run in flight can be stopped by the development manager as well as by
you.** A run whose work she decides is superseded by another item, narrowed so
it is building more than the item now asks for, or launched on something that
should never have been dispatched is one she records a `stop` decision about, in
her sweep or her triage conversation, with her reason and the superseding item
where there is one. Recording it is what stops the run, and nothing waits for a
pass: the harness writes beside the run the same request your
[`/stop`](../conversation/steering-the-work.md#steering-the-work-from-the-conversation) writes, naming her rather than you,
and the run honors it at its next step exactly as it honors yours — before
its next developer attempt, before its checks, or before its review — ending
cancelled with its branch and worktree preserved, and its developer slot free
as its record goes terminal. A developer attempt or the checks already under
way are let finish only until ten minutes after the stop was asked for, and
are cut short then, with what the developer had written committed to the run's
branch first. A run whose checks have already passed on its change when the
stop reaches it is not cancelled: the change goes on to its review, and the run
records and says that the stop arrived late. The short local check does not count
as that: a run still waiting for GitHub's checks is stopped. A run with no process behind it —
parked on a dependency, say, with the process that parked it long gone —
reaches no step, so the next
[`yoyo reconcile`](../clearing-up-after-interrupted-runs.md) honours the stop
in its place, at once, and ends the run exactly as it would have ended itself,
except a run whose checks passed on its change: that one the sweep keeps, with
the stop recorded as late, for its own pipeline to carry on to its review.
Until the sweep honoured a dead run's stop, nothing did: once her stop of a run stood unread for most of a day over a run that had been dead since the evening
before. The run's record, its ending on the item's notes, and the triage
note her decision leaves all say who stopped it and why. What differs from your
stop is the docket: yours is docketed for the development manager to decide what
becomes of the run, while hers is docketed as the stopped run it is and closed by her decision in the same
write, so it reads as a stoppage already decided rather than one waiting on her.
The stop spends no budget and starts nothing, so none of the checks on carrying out a decision
above apply to it; what it is refused for is a run that has already ended, whose
stoppage is decided about rather than stopped. Only her conversation can make it
— the `stop` decision is a triage action, which no other role holds, and the
hand that writes the request is wired into her conversation alone. What becomes
of the item and the preserved change afterwards is a separate decision, and
retiring the item is the Lead Product Manager's. Until then the item is not
pulled again: while the stop is the latest decision on the item's triage record
and the stopped run's branch or worktree is still there, the pull holds it,
saying which run she stopped, which decision, and which item supersedes it.
Closing or retiring the item, the change going, or a later decision of hers
releases it.
Where it is the Lead Product Manager who decided the run's item is superseded,
narrowed, or to be retired, that decision reaches the development manager's
docket by itself, and `proceed` is the answer beside `stop`;
[a decision about work in flight](how-a-run-ends.md#a-decision-about-work-in-flight) is how.

A stop decides the stoppage it causes and no other. A run that passed its last
boundary before the request was read, and then stopped for another reason — a
failed review, say — reached a stoppage the stop never reached, and it is
docketed and held like any undecided one: her decision, not the harness's
carry-out, is what it waits on, and the entry names the stop she asked for
beside what actually stopped the run.

## Recurring tasks and refused tracker blocks

**A pass also fires whichever [recurring task](../configuration/recurring-tasks.md)
is due**, where a project has configured any — a role woken on a cadence to look
at its own domain, rather than because something happened. Its turns are taken
beside the pass rather than inside it, in the role's own conversation, so a long
pass holds neither the queue nor another role's firing, and every firing ends in
a durable report that
[`yoyo sweeps`](../reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found) reads. A
firing of a development manager's task carries the [triage
docket](../conversation/the-other-agents.md#roles-asking-each-other-things) as it stands, read for
that firing, in the message that wakes her. A
project that schedules nothing has none of this and its passes are unchanged.

**A pass also wakes a role whose block of tracker actions the harness refused.**
A tracker block it cannot read is refused whole, so nothing in it happens,
while the rest of the reply is carried out. One wrong action in a block it can
read is refused on its own, the rest of the block is carried out, and nothing
wakes the role for it, because its results already told the role. Most refusals
never reach a pass: the refusal is
[handed back inside the message that earned it](../conversation/the-conversation.md#the-conversation),
and the role reissues the block before its reply ends. What reaches a pass is a
refusal on a message's last round, or one whose hand-back round never came back.
That refusal opens the role's next turn in the harness's own words, but nothing
starts that turn, so the correction would wait for somebody to open the
conversation. The pass starts it: one turn per refusal, at most one per pass,
and the role re-issues the actions itself. A turn that does not put the actions
back goes to you rather than earning another wakeup — a second block refused with
the first still unanswered, whether the harness woke that turn or somebody else
did, or the woken turn answering without asking for any tracker action at all.
Both leave the actions exactly as lost, and a second copy of the same message is
not going to change that. A turn the provider never took — refused for want of
capacity, or answering nobody because it is down or the account's login has
lapsed — put nothing in front of the role, so the turn is given back and made
again a quarter of an hour later, three times in all before the harness stops;
the attempt is kept either way, which is what makes that bound reachable, and
the pass says which attempt each one was. When the last attempt is spent that
way the refusal goes to you, said the same way as the other unanswered endings,
rather than going quiet. A conversation nothing else can open — no agent fills
the role, say — keeps its turn spent, because what that waits on is somebody
changing something rather than a provider coming back. Nothing about it is
configured, and a pass with no refusal to wake for asks no provider anything.

## Giving back claims with nothing behind them

**A pass also audits the claims the tracker holds against the runs the harness
actually has**, and gives back the ones with nothing alive behind them. A run
that is killed leaves its item claimed and its record saying it is in flight, and
nothing else ever undoes either: the item has left the ready queue, so no pull
chooses it, and the record goes on filling a developer slot, so a machine stuck
behind two of them reads as a drained queue rather than as a stall. A claim with
no run alive behind it for half an hour is given back with the reason on its
notes, the run's record is ended as cancelled under its own lease — which a live
process holds and the operating system drops when it dies, so a lease the audit
can take is a process that is gone. Where neither the run's branch nor its
worktree is there, the item is pulled again on the same pass; where either is, the
run is on the development manager's list of stopped runs and the item is held
until she decides. The audit runs before the intake hold and the capacity check, because a held or
full session is exactly where a dead claim hides, and it asks no provider
anything. Each release is on the pass and
[reaches the operators once](../why-work-is-not-starting.md#claims-with-nothing-working-on-them).

A stoppage the harness tried to deliver and gave up on is not restated by every
pass after that. It is not lost either: the item stays held, undecided on the
development manager's docket, with the reason on it, wherever `yoyo status` reports what the harness is holding. The
restating was worth having until there were twelve of them, at which point what a
session start said was a paragraph per stoppage nobody was going to act on and
nothing about what the pass had just done.

## Watching instead of draining

**`--watch` keeps it open.** Instead of returning when the queue empties, it
waits `execution.work_poll` — a minute by default — and reads the queue again,
until you stop it. Nothing else about the pass changes, and nothing needed to:
the re-reading [described with choosing](choosing-the-work.md#why-each-item-was-chosen) is per pull. An idle session costs one local tracker read
per interval, and one more for each run paused on work its item waits on, and
asks no provider anything, unless it has a stopped run to put to
the development manager, a recurring task that has come due, or a refused tracker
block to wake a role for, or a triage decision of hers to carry out. Holding intake
brakes a watching session in place rather
than stopping it — it keeps polling, chooses nothing, and resumes when you
release it. It does not stop the first three, which are read before it and choose no
work: a held intake still delivers a stoppage, still fires a due task, and still
wakes a role to put its own refused block right, so
`yoyo pause` is the switch for stopping what a quiet session spends. It does stop
the fourth: carrying out a decision is the harness choosing work, so a held intake
leaves the decision standing and the docket entry says the hold is what it is
waiting on, and the first pull after you release it carries the decision out. It stops
continuing a run paused on work its item waited on for the same reason: picking
that run back up is the harness choosing what to spend a slot on, so it stays
paused under the hold and the first pull after you release it continues it.
Nor does it stop the claim audit, which is read before it for the same reason
the first three are: the brake that holds intake is placed exactly when runs are
failing one after another, which is when a claim is most likely to have just
died.

**Only one session watches a product at a time.** A second `yoyo work --watch`
is refused as it starts, in a sentence naming the session holding the watch and
the process running it. Two sessions are not two workers: each reads the whole
ready queue and chooses from it, and an item one of them chose is invisible to
the other until its run reserves — several steps later — so both can start on
it. Two of them briefly coexisted while a stuck session was being cleared,
which is what this stops. The watch is an advisory lock the operating system
drops when its holder exits, so a session that was killed leaves nothing for
anybody to clear, and a session that stops to take up a deploy lets it go before
it restarts so the build it becomes can take it up. A drain takes nothing and is
refused nothing: what this refuses is a second session that stays open.

The same lease is how the product's supervisor keeps a session watching. With
the scheduler enabled in the configuration's
[`services`](../configuration/configuration-services.md#services) section,
[`yoyo start`](../starting-and-stopping.md) starts
`yoyo work --watch` as one part of the product and starts it again if it dies,
within the supervisor's bounds; a session you started by hand before that is
found holding the watch and taken as it is, and `yoyo stop` stops the session
with the rest. Stopping it, that way or yourself, does not cancel the runs it is
hosting: each is stopped for a restart with what it wrote committed on its
branch, stays claimed, and is continued by the next session started, ahead of
new work.

Four things guard a loop that no longer ends. A session does not start the same
item twice unless the item has changed — what it says, what it is for, its
priority, its status, what it depends on, its notes — so a start the harness
cannot get past is not retried every minute forever, and a blocker you release is
picked up because releasing it changed the item. Runs blocking one after another
with nothing landing between them hold intake at
`execution.blocked_runs_before_intake_hold`, so a broken machine cannot put the
whole backlog through a failed run overnight — and the same poll summons the
development manager to decide what happens to the hold, with the blocked runs
in front of her, and probes the line by itself with one run if she has not
decided by `execution.brake_cooldown`, so a hold the brake placed
[waits on nobody unless it is escalated](../choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it)
— by her, or by the harness itself once that summons-and-probe loop has gone
round `execution.brake_escalation_cycles` times.
Stops the environment made count toward nothing. What reports that hold
names the brake rather than you, because the hold records which of the two
placed it, names the runs it counted with what stopped each, and says who is
deciding it. And it records what it is doing — watching, idle, braked, blocked, resumed,
stopped — where `yoyo status` and the Slack sink read it, because an idle
session and a dead one are otherwise the same silence. A
poll that starts nothing names the runs going and what it passed over. It records
that account in classes as well as in words — how many items were held for a
person, parked, carried in a conversation, sequenced behind a run — so that the
stall alarm below states the same cause rather than deriving a second one.

A start the environment refuses before reserving a run is eligible again after
one poll interval, without any change to the item. The interval is counted from
the refusal, so the item is tried again even in a session whose developer slots
keep finishing runs and never sit out a whole poll with nothing finishing.
Uncommitted changes in the
primary checkout, a lost race for capacity, a settings check that did not answer
before a developer was started, and failures to read repository
readiness, durable state, or architectural invariants leave no memory that the
work was tried and count nothing toward `blocked_runs_before_intake_hold`.
While it waits, the item is passed over as *already tried this session* with a
reason that says a check outside the work refused the start, nothing is held
against the item, and it is tried again once a poll interval has passed. A start
that failed on the item itself says instead that it is held until the item
changes.
The refusing step records that the cause is outside the work. A sandbox that
will not spawn a shell is covered when that step marks its refusal that way.
A readiness read also covers an unmarked failed start while the checkout is
still refusing work.

The primary checkout's readiness is read at every pull before new work is chosen.
A watching session waits and reads again; a drain stops on the refusal. The watch
log, `yoyo status`, and the Slack heartbeat carry the cause, including
`runs cannot start: uncommitted changes in the primary checkout (<file>); commit or stash to release`.
Once you commit or stash, the next poll can start the queued work without a
session restart or an edit to the item. The harness's own short-lived files in the tracker's directory, its write locks
and the tickets its tracker calls hold in the yoyodyne-writes folder under the tracker's `.beads` directory, are never counted as
uncommitted changes. Every way the harness takes a run up again asks about the
checkout before the run takes a developer slot: a run waiting for its pause to
end, such as a wait for GitHub's checks, and a stopped run the harness
continues or resumes, or puts back to bring its change up to date or to answer
feedback on its pull request. A refusal leaves the run as it was, holding no
slot, and it is tried again at the first poll or sweep after the checkout is
clean. A readiness read waits for a promotion
that is moving the primary checkout at that moment, so the files a promotion is
still writing there are never reported as somebody's uncommitted changes, and a
promotion is never failed by a readiness read holding Git's index lock beside
it. Other refusals carry the condition and
the beginning of the cause separately, so bounding a long cause does not spend
the detail limit repeating the condition.

The first of those four guards says why, against each item it holds out. An
item passed over as *already tried this session* is the one exclusion whose
cause is not somewhere you can go and look — every other class names a state of
the item, the queue, or the machine, and this one names an attempt only the
session remembers — so the poll records what became of that attempt beside the
item's name: the run it started and how it ended, the work having gone to
another process, or the dispatch having failed before any run was recorded, and
where the record of that failure now is. That last case is the one that could
leave nothing at all. A dispatch that dies before the reservation writes no run
record, so nothing built on the run store — the sweep, the docket, `yoyo status`,
the stall alarm — can ever see it; once a session tried two items four
hours into a returned capacity window, both died that way, and it then excluded
both for the rest of its life with no surface saying why, over a queue of
seventy-four. So a dispatch that fails on the work before a run is reserved is put on the
development manager's docket by the session that tried it, as an *attempt that
never became a run*, carrying the item, why it was selected, what stopped it,
and that the session will not try it again until the item changes. It is keyed
to the item and the failure, so a session meeting the same dead dispatch twice
dockets it once and a dispatch failing a new way is news. A docket that refuses
the write does not lose the account: the exclusion says the session's own log is
all there is, and the pass reports the dispatch nothing recorded.

## Noticing that nothing is starting

**A watching session also notices that the harness has stopped doing anything.**
Everything above is what the session says about itself, which works exactly as
long as it is choosing at all. So on every pull — at most once per
`--stall-after`, ten minutes by default — it reads the durable records instead:
nothing started for that long, ready work with [no reason on
record](../why-work-is-not-starting.md#why-each-ready-item-has-not-started) that the
session's own record of empty slots shows waiting for that long too, and no
hold, full
machine, still-moving run or provider usage window to account for it is
[recorded against the product as a stall](../why-work-is-not-starting.md#when-nothing-happened-at-all),
which `yoyo status` reads back and the Slack sink, where one is running, takes to
the operators once. What this loop catches is the session that is alive and has
stopped starting anything — a queue whose ready items are all claimed by runs
that died, say. It can catch that because the silence is dated from the runs
rather than from the session's own account of itself: a poll that started nothing
is not a start, so a session polling all night does not move the moment this is
measured from, and one that has never started anything is dated from the first
thing its log holds. A session that died writes no polls at all, and
[`yoyo reconcile`](../clearing-up-after-interrupted-runs.md) takes the same
reading for that case, under the same flag name. Nothing on the path asks a
provider anything, and noticing is all it does — restarting whatever died is the
session's own exit and the supervisor that starts it. It costs one tracker read
per `--stall-after`, and none while something else already accounts for the quiet.

**A reading of the harness that fails does not end the session.** The tracker is
a database a reconcile and every settling run write to, so a reading that fails
is contention far more often than it is a store that is broken. The one that
once ended a session succeeded again in 0.4s a few minutes later; what
it cost was the session, which stopped on that single reading while the queue sat
idle until an external job noticed the process was gone. So a watching session
waits and reads again — two seconds, then four, doubling to thirty — and stops
only once the readings have gone on failing for five minutes, saying how long it
tried and what the last failure was. What it rode through is on the pass it
returns and in the watch log while it happens, because a reading that succeeds on
the second attempt leaves nothing behind. A drain does none of this: it is a
command you are waiting on the return of, and one that slept
through an outage would be one that hung. A pull that is assembled and unusable —
a capacity of zero, a `--budget` with nothing to price it — is a decision about
the configuration rather than a reading that failed, and stops either kind of
pass at once.

## Taking up a build deployed over the session

**A watching session takes up a build deployed over it.** A session runs the
binary it was started from, so every fix that lands behind it is a fix the work
it dispatches is spent without — which reads as agents failing rather than as a
process nobody restarted. It had already cost three review rounds against a bug
dead before they started, and then a session was found forty-three changes old.
So when the `yoyo` it is running is written over, the session moves onto it as
soon as it is installed, together with the other parts of the product, and onto
the newest build installed when it restarts
([watching instead of draining](../configuration/watching-and-waiting.md#watching-instead-of-draining)).
When it moves, the session drains: it
restarts into what you deployed the moment it hosts no run and no recurring
pass is taking its turns, and until then it carries on — polling, pulling into
free seats, and, while it still hosts a run, firing its recurring tasks —
because the drain is about the runs it hosts and not about the scheduler's
other duties. Once it hosts no run it starts no new pass; the session that
comes back takes it. Nor does it start one with the bound less than one poll
away, or past it, the test a pull into a free seat meets, because a pass begun
then would only be cut off part-way; past the bound, passes go on firing only
while the restart waits on a promotion, a document landing run or a merge queue
candidate's check. The wait is bounded, by
[`execution.redeploy_drain_limit`](../configuration/watching-and-waiting.md#watching-instead-of-draining),
fifteen minutes by default: past it the session restarts anyway, and at once,
stopping each run it still hosts at a developer attempt, its checks, or a review
where it is and preserving it whole for the session that comes back to re-adopt,
with every counter as it was. A run it has stopped no longer counts as one it
hosts, so nothing it stopped holds the restart back, and a recurring pass still
taking its turns is stopped too, not recorded as failed, with how long it had
run and how long the session waited for it, and tried again at the first pull
of the session that comes back, ahead of every pass that was not cut off. A run with a
check running is the exception: it finishes that check, up to the check's own
configured limit or ten minutes past the bound, whichever comes first, and
stops before its next one; a check still running ten minutes past the bound is
stopped and runs again on the new build — unless a developer slot is held
by a run already stopped for this restart, when the run is stopped part-way
through its check and the restart goes ahead, so the session that comes back
continues the stopped runs. A merge queue candidate's check running when the
move fell due is never cut off, for a slot or at the ten minutes: it runs to its
own end or its own limit, whichever comes first, and from the moment the move
falls due no queue starts a new check stage, so that wait always ends. While the
restart waits for a running check, a queue candidate's or one in the session's
own runs, the session goes on starting new runs into its free slots as usual,
leaves them working, and stops and preserves them for the session that comes
back once the check has ended, so new work is held only while the restart itself
runs.
Each check that passed before
the stop keeps its result: the session that comes back runs only the checks
that had not finished, and only when the change is exactly the one they passed
on — a changed change runs every check again. A stage that has already finished gets a brief grace
to record its verdict. A run at its promotion is waited out past the bound
because it holds the target branch's lease, and a document landing run is
waited out at any step, because it is short and one stopped part-way started
over; while either is, as while a merge queue candidate's check is waited
for, the session goes on filling free developer slots and
leaves runs at their developer attempt going, stopping them once neither is
left. Past the bound no new document landing run starts, and a document a recurring pass
confirms then is left for the session that comes back to land. That stop is recorded as
a restart rather than an ending, so `yoyo status` and the Slack sink say a
session is coming back on the new build instead of telling you to start one,
and the drain and its bound are on every line the session writes while it
lasts. [A session draining to restart into a deployed build](../restarting-into-a-deployed-build.md)
says what a drain does and does not stop.

The product's supervisor holds to the same rules rather than adding its own. It
never stops a watching session to move it onto a deployed build — it waits for
the session to restart itself, and reads the moment the session lets its lease
go as that restart rather than a death — and its
[maintenance pass](../supervisor-passes.md#the-supervisors-maintenance-pass) never stops the
scheduler for any reason, a program manager's restart request included, because
stopping it puts down every run it hosts until it is started again: each is kept
and continued then, but none moves meanwhile. What the supervisor builds after a
landing is what a draining session restarts into.

A restart has to be recorded before it is known to have happened, because one
that works never comes back to record anything. So on the rare occasion it does
not — the operating system refuses the re-execution, a bound turns out to have
nothing left of it, or the restart is given up on below — the session writes a
second stop saying it ended after all, and both surfaces correct themselves. What
you never get is a stopped line that both places tell you needs nothing from you.

Nothing outside the process could do that. Killing a session cancels the run it
is carrying, so an external job may only bounce it while nothing is running; with
two developer slots and a deep queue the next run starts the moment one settles,
and a poll at any interval never lands in that window. The session is the only
thing that can put a run down without cancelling it, which is why the session
is the only thing that can close this. A run inside the bound is never
interrupted for it; one the bound stops is put down at a phase it can be picked
up from, never killed; and the queue is re-read from scratch on the way back in
exactly as it is at every poll.

**The restart is given a minute, and a session you ask to stop stops.** A
re-execution that is going to happen happens at once, so a session still waiting
on one a minute later is not restarting slowly — it is not restarting. It exits
instead, and whatever started it starts the next one from the build that was
deployed, which is where the restart was going. A stop signal that arrives while
it is waiting ends it the same way: you asked for the session to stop, so it
stops rather than finishing turning into something else first.

Every command gets the other half of that. The first stop signal cancels what
the process is doing and hands the signal back to the operating system, so a
second one ends a process that turned out not to be listening; and a process that
has not stopped two minutes after being asked to exits on its own. One once did none of this: it logged the restart, went quiet for an hour holding the
queue, ignored SIGTERM, and had to be killed. Stopping a session should take the
signal and nothing else.

## The bounds a session keeps across a restart

**The bounds you set cross the restart reduced to what is left of them.** A
session given `--budget 50` that has spent $45.01 comes back with $4.99, and one
given `--limit 10` that has started six comes back with four — because a bound
carried whole would start again at every restart, and a machine that moves
several times a day would have no bound at all. A session that has reached
either bound stops on it instead of restarting: you set that number, and taking
up a build is not you raising it. So what deploys cost the line is one restart
for each build found installed and no work, and it costs a bounded session nothing of its cap.

A drain never does this. It is a command you are waiting on the return of, and
restarting it would run the pass again from the top.

`--budget <usd>` caps what one session spends, and fails closed: a pass that
cannot price itself is refused before it starts, and a session that meets a run
whose evidence will not price stops and names it rather than counting it as free.
A session that stops that way is a stopped line like any other: with work still
ready, [the Slack sink](../reporting/reporting-into-slack.md#reporting-into-slack) says so again every
hour until somebody starts one.

The default is still the drain, and `--until-drained` says so out loud. What
changes when you watch is what bounds the spend: a drain is bounded by the queue
emptying, and a watching session is bounded by what you admit to it.
