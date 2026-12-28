---
id: deciding-stopped-work
kind: guide
title: Deciding what becomes of stopped work
covers:
    - internal/triage
    - internal/chat
    - internal/orchestrator
    - internal/cli
checked_at: b0ffac9be8c6ef25d3d514e9a2a6fc421cd4133f
built: built
parent: stopped-runs
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-06T23:30:00Z
    reason: moved from docs/conversation.md into the guides folder and split by reader, so no file is over about 60 KB
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T15:25:31.915195Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5669, for document-5669.1 under the automatic approval policy
---
# Deciding what becomes of stopped work

Part of: stopped-runs

For an operator who reads the development manager's decisions about stopped
work, or carries one out by hand. It answers what each decision means, what
budget it spends, and what `yoyo triage rerun`, `repair` and `rearm` do. How an
entry reaches her is in [the triage docket](the-triage-docket.md).

An entry decides nothing, and the development manager is the role that does. It
records one decision per entry, on the work item, through a `triage` action that
names the run the entry is about: `repair` hands the item another bounded go at
the change it has, `rerun` runs it again as a fresh run, from the change the
stopped run kept where its branch is still there, `rescope` splits out
what was refused as out of scope, `rearm` repeats a merge the forge dropped —
or arms one nothing ever asked the forge for, which is also answered by
`rerun` — `wait` says nothing is to be done yet, `escalate` hands it up the
escalation ladder (to the Lead Product Manager or the architect, or to you for a
reason on your closed list), and
`retire-raise` ends a raise its owner's amendment made moot, and
`retire-kept-change` has the harness close the pull request a closed item's run
left open, keeping its branch, before the week after which the harness does
that by itself. Two more answer
the re-run claim a fresh run spent where the harness could not prove that run
bought nothing: `give-back-claim` gives it back, so her re-run decision is
carried out again, and `leave-claim-spent` leaves it spent. Each names the item
and that fresh run, and the harness carries a give-back out at its next pull
or by `yoyo triage give-back` — see [a re-run claim spent on a run that bought
nothing](../clearing-up-after-interrupted-runs.md). A stopped
document publication is decided on its run rather than its work item, so none of
those is recorded on it, though the run is recorded against a work item (the one
its revision names, or the one the harness filed for it) where its start, stops,
and end are noted: its entry names the run, the document and its pull request, and she answers it with
`retry`, which lands the same confirmed text through a fresh run and closes the
stopped run's pull request, or `retire`, which closes the pull request with her
reason, each naming the run and no `id` — see [writing a document from a
conversation](../documents/writing-a-document.md). A stopped weekly header
landing, the harness's own run that brings document headers up to date, has no
work item at all: its entry shows the run's identifier where an item's belongs,
and she answers it with `wait` or `escalate`, naming the run as both `id` and
`run` with the stop copied from the entry, or with `retire`, naming the run
alone and no stop, as for a document publication. A `wait` or an `escalate` is
kept on the run's own record in one write, which settles its entry on the list,
and nothing is looked up, noted or blocked in the tracker under the run's name;
a `wait` naming the item it waits on reads that item alone. A `retire` closes
the run's pull request with her reason, deletes the branch it carried, removes
its checkout, ends the run where it is still in flight so the document landing
it held is given back, and records the retirement on the run's own record;
every header stays as it was, and the record of document checks says the
landing was handed back. A header landing is never run again within its week,
so every other decision is refused on it saying why, before anything is
recorded or spent: there is no item to repair, run again or split, and the next
week's landing works the header moves out afresh. That landing also retires,
before it is worked out, any earlier week's header landing still stopped, so a
`wait` never leaves one open for good. Its pull request does not wait that
long: once the run has ended without landing, the next maintenance sweep closes
it with a comment saying why and records that on the run, whether or not she
has decided the stop, and a later `retire` finds it already closed (see
[clearing up after interrupted runs](../clearing-up-after-interrupted-runs.md)). A decision naming
a run the harness has no record of is refused saying the run does not exist. A clean-up
of a finished run that the maintenance pass handed her, after it failed the same
way on three passes in a row, is decided on its run too: `retry-cleanup` has the
next pass try it again rather than wait out its day, and `stop-cleanup` has the
harness never try it again and takes the run off the dashboard's leftovers of
finished work, recording and saying what it leaves in place, each naming the run the report names, with her reason, and no
`id` — see [the maintenance pass](../supervisor-passes.md#the-supervisors-maintenance-pass).
One more, `stop`, is about a run that has not stopped yet: it names a run still in flight
whose work is superseded, narrowed, or mis-launched, with the item doing the work
instead as `superseded_by` where there is one, and the harness asks that run to
stop as it is recorded — the request your `/stop` writes, made in her name. The
run ends cancelled at its next boundary with its change preserved and its slot
freed, and it is docketed already closed by her decision, so it never reaches her
as a question. The entry says the item is superseded and by what, and the item is
not pulled again while the stop is its latest decision and the stopped run's
change is preserved. A `stop` naming a run that has already ended is refused.
**A stop decides one stoppage**, the one it causes. A run that passes its last
boundary before it reads the request, and then stops for another reason — a
failed review, say — reached a stoppage the stop never reached: it is docketed as
an undecided entry naming both the stop she asked for and what actually stopped
the run, and it waits on her decision like any other. `proceed` is the other
answer about a run in flight: it lets the run finish, asks nothing of it, and
records that she looked. Both answer the one docket entry that is about a run
still going — the Lead Product Manager's decision that its item is superseded,
narrowed, or to be retired, which that role records with an `inflight` action and
the harness dockets for her at once, ahead of the stoppages, with where the run
stands; either decision closes it, and `proceed` is refused on a run that has
already ended, as a stop is. The decision
lands in the item's notes, so the next reader of a run that stopped finds the
reasoning beside the evidence rather than deciding it a second time, and it
closes the entry it settled — a repair, a re-run, or a re-scope closes the
run's own entries, whichever of the stopped run, the run that died before it
claimed, and the escalation a role raised from it the run carries, and the
unfinished publication's entry too, because a decision about a run answers the
whole run and its pull request is not put to her a second time; retiring a raise
closes the raise's; a re-arm closes the unfinished publication's entry for good; a wait
closes any of them, the run's own entries and the publication's alike, only
until the entry has been sitting there as long again, or until the work item it
names is closed; and an escalation closes
all of them, because an escalated item is waiting on the role or the person it
was handed to and none of it is hers to decide until they answer. Those are the entries a decision answers; what it
closes is the run's whole live entry, so a decision that answers any of a run's
open entries closes the rest of them with it, and a re-run decided on a stopped
run settles the stuck publication folded beneath it too. Every decision but `wait` closes its entry for good,
and what puts one of those back on the docket is the same work stopping again
rather than anything about the decision. Two entries name no run. An item the
tree is not ready for is closed by no decision of hers but by the harness: every
pull reads the item again, and takes the entry off once the item asks for nothing
the tree lacks, has left the backlog, or has been restated — in which case it is
docketed again in its new words. An attempt that never became a run is closed by
the harness too, once its item is dispatched again: the next time the docket is
built after a run of that item is recorded as starting, the attempt is closed
with a note naming that run, because what became of the item is that run's to
say, and it is docketed on its own if it stops. An attempt whose item has not
been dispatched since stays; like every entry, it also closes when its item does,
and the same refusal met again later is docketed again. Where she wants to decide
one before then, `wait`, `escalate` and `cause-cleared` may name the item and no
run — waiting is the usual answer to a refusal the next dispatch will clear but
has not yet, such as a dirty primary checkout, which is no reason on your closed
list, and escalating is held to the ladder exactly as below. Each lands on the
item as a note or a blocker and closes the item's open attempts; none spends
anything, and no other decision may leave out the run.

**A start failure whose cause has cleared.** A run that died before it took its
item, and an attempt that never became a run, kept no change and hold nothing:
the item was never taken. Where she judges the cause has gone, she records
`cause-cleared`, naming the run, or naming the item and no run for an attempt,
with her reason saying what the cause was and why she judges it cleared; the
harness does not check that judgement. It settles the entry for good: unlike a
wait it does not come back after a while, and the harness does not look at it
again. It uses up none of the item's limits, starts nothing and releases
nothing, and it is not written to the item's record of what triage spent and
decided. Its whole record is the decision on the list and a note on the item,
"Triaged: its start failure's cause has cleared; the item waits for its ordinary
turn", and the item is then picked up in its ordinary turn in the pull. It is
refused on every other kind of entry, naming the two kinds it answers, and on a
run whose record says it kept a change or that still holds the item's claim or a
developer slot, naming what it holds; she then takes the decision that deals
with that. An attempt is refused too where the item has no open attempt on the
list, as an item the target branch is not ready for has none. If the cause had
not cleared after all, the next start failure comes back to her: a later run
that dies before taking the item is a new entry, and the same attempt failing
the same way again is listed again, because it is recorded after the decision.

**A wait can name the work it depends on.** Some stoppages can only wait on
admitted work that is days away — a fix that has to merge first, or a recovery
still being built — and a wait that came back every
[`triage.stuck_merge_age`](../configuration/triage-thresholds.md#triage-thresholds) put the same
stoppages back in front of her undecided, with nothing changed, so every sweep
recorded the same decisions again. So a `wait` may carry `waits_on`, naming the
work item it depends on:

```text
{"action":"triage","id":"<item-id>","run":"run-…","decision":"wait","waits_on":"<other-item-id>","reason":"the claim died on the tracker write that work fixes; nothing to do until it lands"}
```

The harness holds twelve decisions about stopped work and the runs behind it,
named as it stores them: `repair`, `rerun`, `rescope`, `rearm`, `wait`,
`escalate`, `stop`, `proceed`, `retire-raise`, `retire-kept-change`, `start`
and `cause-cleared` (`TriageDecisionVocabulary` in
`internal/runstate/triagedecision.go`). Beside them she records `cross` on a
budget that refused one of them, described below, and `give-back-claim` or
`leave-claim-spent` on a re-run's claim, as described near the top of this
guide; those
three answer a refusal or a claim rather than a stop, so they are not among the
twelve. **A repair, a re-run,
and a re-arm each spend the item's durable budget as they are recorded**, and are
refused once it is gone — the refusal names every budget that refused, what each
has spent, and the ceiling that would permit the decision.
A repair and a re-run are each once per item, and a re-arm once per publication
— a second of any of them is an escalation rather than a larger budget — and past the
[review-round cap](../configuration/triage-thresholds.md#what-one-work-item-has-been-given) even
the first is refused.

**`cross` is what she does about that refusal without waking you.** It raises the budget the refusal named to exactly the
ceiling that refusal quoted — one more than the item has spent against it — it
takes the reason it is being crossed for, and it is bounded to five per item;
past those five, or for any ceiling beyond that, the cap is yours again and
the refusal says so. Each crossing is recorded on the item beside the cap and the
crossing number, and reported to you in the channel at `warning` severity as it
happens — a veto by reading rather than a request, because overrides were granted nearly always, and the step through you was latency rather than judgement. A crossing carrying no
justification is refused outright, which is the condition the delegation rests
on.

What is still yours is
[`yoyo triage override`](../configuration/triage-thresholds.md#crossing-a-cap-the-operator-decides-to-cross),
in your name and with your reason: any ceiling, any budget, and lifting one
entirely. **Nothing crosses a cap except a recorded crossing**, and the refusal
prints her own crossing with the budget already in it, because naming the remedy
without naming the verb sent two overrides into the item's notes instead, where
no guard reads them and where the resubmitted decision met the identical refusal.
Where both of a decision's budgets are spent it prints one crossing for each and
says both are needed, because crossing one and meeting the other is what cost two
override sittings minutes apart on each of two items. **Past her five, a raise is
the Lead Product Manager's to grant**, as the architect ruled: the refusal sends
the development manager to escalate the item to her, and she records up to five
more raises for it with the `grant` action, each the same size as one crossing
and each with her reason. One grant may state several attempts, each counted as
one of her five, and one asking for more than she has left is refused whole. An
allowance written only in a note records nothing; once a grant is recorded, the
development manager's repair or re-run starts without a crossing of hers. The
harness carries a grant out as she records it and tells you afterwards in the
channel, stating what the item has cost so far, which
the grant records beside her reason; you are never asked. No role raises an item
past ten in all, and the refusal says so: such an item is rewritten or split, or
closed. **A merge
re-arm is bounded once per publication** rather than by the rounds, because it
buys no round at all and because what it repeats is one merge request the
reviewer's verdict already authorized: an item that published three times has
three separate budgets, and a second drop of one publication is an escalation
rather than another re-arm. **An escalation names whom it goes to, and climbs
[the escalation ladder](../../designs/ownership-and-the-operator.md#the-escalation-ladder)**:
`"to": "product-manager"` hands it to the Lead Product Manager on the item's
intent, and `"to": "architect"` to the architect on its design. **It names you
only for a reason on your closed list**, given as `"operator_reason"`:
`fundamental-intent`, `credential`, `repository-setting`, `protected-file`,
`human-gate`, `own-hold`, or `diverged-history`, the seven described in
[roles asking each other things](the-other-agents.md#roles-asking-each-other-things).
Under `credential` it also says which secret or account only you hold, in
`"credential"`: `{"needs": "secret" or "account", "what": "..."}`; a step that
needs only read access to an outside system is refused as yours and goes to
the Lead Product Manager as a missing capability to admit.
One that names you without one of them — and one that leaves out `"to"`, which
names you — is refused with the rung to use instead: nothing is recorded and the
item is not blocked. A raise past the five the development manager may record
herself is not yours either: she escalates it with `"to": "product-manager"`,
and an escalation to you carrying `"hand": "cap-crossing"` is refused with that
path. One recorded that way before the Lead Product Manager could grant a raise
is listed under her as the one deciding, with nothing for you to type, and is
not among the decisions listed as needing your hand.
**An escalation is a durable blocker on the item and a
report at `warning` severity or above**, in the same reply or filed by her
earlier in the same message, addressed with `"for"` to the role it goes to,
which puts it on that role's list and in front of its next pass; one to you
reaches [the pile you
read](../reporting/what-agents-report.md#what-agents-report-and-where-it-reaches-you). Each
escalation needs a report of its own. Prose alone is not an escalation, and the
harness refuses one carrying no such report rather than blocking an item nobody
was told about. Only that escalation is refused: the rest of her reply,
the tracker block's other actions included, is carried out as usual. The
refusal says which escalation was not recorded, that its item was not blocked,
and the report to add, and it is handed back to her in the same message and
again at the start of her next turn, unless she sends the escalation again
with its report first. An escalation to you is
[a finding that needs your hand](../steps-only-you-can-take.md#where-a-finding-that-needs-your-hand-goes):
it is said to you directly once, and named under `Needs a human` on
`yoyo status` while it stands as the decision on the item's latest stopped run.
One to a role is that role's, and is never on your line. **An escalation to the
Lead Product Manager holds its item until she answers**, whether or not the
stopped run kept a branch, so no fresh run starts on it and its blocked status is
not cleared as left over. Her first note, update, release from parking, or grant
of a further raise on the item after the escalation puts the stop back on the
development manager's list for a decision, at the head of her next pass, saying
what the Lead Product Manager did and when; the stop comes back once for each
escalation, and notes the harness writes never bring it back. **A `retire-raise` lifts the raise's own parking and the blocked status it
left, and closes the raise's entry**, as it is recorded. Of the decisions about a run that stopped, `rescope` and
`wait` are the two that are a note and nothing else — a re-scope's real work is the child item it creates beside the
note, and a wait asks for nothing at all.

Recording a decision is not carrying it out, and three of the twelve have a
`yoyo triage` command that does; a fourth, `retire-raise`, needs none, because it is carried
out as it is recorded. Two are the opposite answers to a run that stopped: `yoyo
triage rerun` starts the item over in a fresh run, from the change the stopped
run kept where its branch is still there, and `yoyo triage repair` continues the
run that stopped on the change it already has. The third, `yoyo triage rearm`, is
about a publication rather than a run: it repeats the merge request the forge
dropped. A fourth action, `yoyo triage resume`, carries out no decision at all,
and [resuming an approved change](the-triage-docket.md#resuming-an-approved-change-the-environment-stopped)
says why there is none to carry out.

Neither of the first two waits on being typed. A watching `yoyo work` session
fires a recorded repair or re-run itself, oldest decision first and as many per
pull as there are developer slots for them — ahead of fresh work of any
priority where it builds on a change a run already wrote and kept, and otherwise
ahead of ready work at its item's priority or below and behind any ready work of
a higher priority than its item
([how work flows](../work/decisions-and-watching.md#carrying-out-her-decisions) says why) —
through these same two actions and under every condition
each of them asks — so
recording the decision is what causes it, and the verbs are what fires one *now*
rather than at the next pull. The pass carries each through `run.recover`: it
records the repair or re-run on the stopped run before acting and what it came
to after, leaves alone a run another process holds or one still recorded as
running, does not act again on a decision already carried out, and checks an
act that was taken with `run.verify`. One whose record on the run could not be
read back leaves a wait on the run, owned by her and keeping the stop listed,
until the run's record reads again. A re-arm is not typed either, whether of a merge
the forge dropped or of a request nothing ever asked the forge to merge — the
pass makes it itself through `yoyo triage rearm`'s own action, on every pull,
outside the developer slots since it is one merge request rather than a run, and
not while your pause or intake hold stands, which is written onto the item as
what it waits on. Every refusal is written onto the item's own triage record and shown on the
docket entry the development manager reads, naming which check refused and what
would clear it, so a decision that cannot be carried out says so where she is
already looking. A re-run of a run the docket holds no stoppage
of, such as a re-run the harness cancelled on its way out, is carried out as
well, by starting the item again from the target branch. A repair of such a run
cannot be, and its refusal is shown on the item's entries, labelled with the
run, naming the re-run that would apply instead.
A decision no pass has attempted a poll interval after it
was recorded is written there too, as unattempted with why, so none is ever
silently passed over. One whose item is parked, or is
[outside the epics you named](../epic-mode/which-epics-the-factory-works-on.md#which-epics-the-factory-works-on),
is written there at once as waiting on that instead. Before that existed, thirty-three items stood decided and
unfired, some for days, because the only executor was somebody typing one of these
two commands.

`yoyo triage rerun <run-id>` starts a fresh run of the item whose stopped run the
docket entry names — the case where the ground moved under a change that was
never wrong — or whose raise it names, once the item's owner has released it. It
also takes a run the docket never held, such as a re-run the harness cancelled before
it took its item. **Where that run's branch is still there, whatever stopped it, the
fresh run starts from the change it kept**: the worktree is cut from the target
branch as every worktree is, what the branch carries past the target is applied
to it uncommitted before the developer is invoked, and the run records the
commit it started from. So a change that was finished and stopped only on
something outside the work, such as a refused push, is carried forward rather
than written again. Where the branch is gone, the fresh run starts from the
target branch, and says so: it writes a note on the item naming the run whose
change was dropped, that its branch is no longer in the repository, and that
the run starts from the target branch as a fresh start, and if the fresh run
stops, its docket entry says the same. Where the target branch already has
everything the kept branch carries, the note says that instead, and that nothing
was dropped. Where the kept change conflicts with the target, it is merged in
anyway with its conflict markers left in the files that conflict, the run
records those files, and the developer is told to resolve them and not to
commit; a change Git cannot merge at all ends the run before the developer
starts, saying why. It takes the run and nothing else: why the run exists is read from
the recorded decision and cites it, so the account is one you can check.
**Your hold on intake applies to it**,
because the harness is the one choosing here and the exemption for an item named
by hand is yours rather than the development manager's.

**A fresh start of the item does the same without a decision.** Where the item's
last run ended without its change landing and its branch is still recorded as
kept, such as a run given back to the ready work with its change on its branch,
the next run the scheduler or `yoyo run` starts for the item starts from that
change in the same way, and says so in the same notes where the branch has gone
or the target already has it. A last run whose change landed, was retired, or
whose branch the clean-up removed leaves nothing to start from, and the run
starts from the target branch. Because nobody decided this start, its developer
is also told that the kept change was written for the item as it read when the
earlier run started, naming that run and the date and time it started, and to
check the change against the item as it reads now: keep what the item still
asks for, change what it now asks for differently, and remove what it no longer
asks for. A re-run the development manager decided is not told this, because
she has already judged the change worth carrying forward.

`yoyo triage repair <run-id>` is the other one, and it is the answer to the
opposite case: the change is nearly
right and the run ran out of attempts. It starts nothing over. The stopped run
goes on — same branch, same worktree, the developer session that already holds
the context, and the reviewer's findings handed back exactly as they were
written, with her decision and reason and what the item gained since
([what a repair is given](../work/running-an-item.md#what-a-repair-is-given)) — under the grant the development manager already recorded. Deciding
`repair` is what takes that grant and sizes it; this reads that record for what
it is worth and hands the run exactly that, so it can never give a run more
attempts than the round cap let the item have. Like a re-run it takes no
reasoning: what the run and the item record as why it is going again is the
decision itself, read from that record and citing the conversation and turn it
was recorded on, and a stoppage with no repair decision recorded about it is
refused naming the missing record. **Your hold on intake applies to
this too**, for the same reason it applies to a re-run.

`yoyo triage rearm <run-id> --reason "<what the development manager decided>"`
is the third, and it is about the other thing that stops: an approved change
published to a forge that queued its merge and then dropped it. **It repeats
exactly the request your reviewer's verdict authorized** — the same pull request,
by the method that verdict's own merge recorded, pinned to the commit that was
integrated — and it overrides nothing to do it. Administrator privileges are
never used, and repeating an identical request is not merging past a
requirement: the forge runs its whole requirement machinery again. It takes the
target branch's promotion lease before it asks the forge anything and holds it
across the check and the merge together, so it queues behind whatever is
promoting into that branch rather than racing it — and so nothing can move the
target between the check that authorizes the merge and the merge itself.

The harness carries out none of the other three: a re-scope, a wait, and an
escalation ask for no action at all. A `stop` and a `retire-raise` are each
carried out as they are recorded rather than by a pass, and neither spends
anything. The budget is spent when the decision is
recorded whether or not the harness acts on it, which is the same direction
every counter here fails in: an attempt nobody took rather than one nobody
counted. The one exception is a re-run that a later decision about the same
stopped run replaces before the harness started it: its re-run is given back to
the item, and the same re-run decided again spends nothing more. The harness
checks, as it takes the re-run, that the decision it is carrying out is still
the one standing about that run, decided at the same time, and no decision can
be recorded about the item while it checks. So a re-run replaced at the moment
it would have started starts nothing: the refusal is written against the
replaced decision as `decision-superseded`, and the item is not given a re-run
it was not allowed. A decision recorded once the re-run has been taken finds it
started, and its re-run stays spent. What triage changed is that stopped work is decided by the role that
owns it, the decision is durable on the item, and it reaches you only when the
development manager judged it had to.

## Naming the stop a decision answers

A decision that answers a stop of a run (`repair`, `rerun`, `rescope`,
`rearm`, `wait`, `escalate`, `retire-raise`, `retire-kept-change` or
`cause-cleared`) is checked before anything is recorded or spent
([the decisions design](../../designs/stopped-runs-decisions.md), sections 2,
4 and 5). So is a `run.recover` request that names the stop: a hold is
recorded as her `wait`, continuing and finishing the merge as her
`continue` and `finish-merge`, and a repair or a rerun as her `repair` or
`rerun`, spent as the triage action spends it, on the run's own record by the
same recording.
The triage action neither offers nor accepts those two, and the entry's line
below does not list them. A finish is accepted only for a change that is
approved and stopped short of its promotion, or whose merge the forge accepted
and then dropped, and takes the stop off her list as soon as it is recorded;
when the harness then resumes the merge it records its own closure after hers,
and a merge that fails again is a new stop with an entry of its own. The entry for a stop of a run whose record keeps one ends on a line
saying which decisions that stop accepts and what each names:

```text
      Decisions this stop accepts: repair, rerun, rescope, wait, escalate; each one names it as "stop": {"attempt":1,"stopped_at":"2026-12-21T18:04:11Z","status":"failed","step":"developing"}
```

A run that died before it reached any step, such as one whose worktree could
not be set up, is listed as having stopped before its first step, and its
`"stop"` names `"step":"before-first-step"` rather than a blank step; she
decides it like any other stop.

Her decision copies that `"stop"` into the action, and is refused, with nothing
recorded or spent, where:

- it names no stop, on a run whose record keeps one; the refusal quotes the
  `"stop"` to copy;
- the stop it names is not on the run's record;
- the state moved: the run stopped again since, so a later stop replaces the
  one named, or its status or step is no longer the one named. An entry about a
  replaced stop says so and offers nothing;
- the stop does not accept the decision. What the entry offers and what
  recording refuses come from one function, so an offered decision is never
  refused for its kind. A `rerun` is refused on a stop that has already been
  re-run, naming the fresh run to record it on instead. A `repair` of an
  approved change the forge did not merge, with nothing handed back to its
  developer, is that change brought up to date onto its target, so it is
  offered only where the run's record holds what that needs: an open pull
  request, the change not already promoted onto a local target, its worktree
  and branch, a standing approval, a developer session, a chance left to take
  the merge up again, and no failing forge checks kept without a failing check
  to hand back.
  Where one of those is missing the entry does not offer it, and recording it
  is refused naming which. A `rearm` is offered only on the entry for an
  unfinished publication, and only where the run's record shows the merge to
  repeat: a pull request that is not merged, a promotion recorded with the pull
  request carrying the promoted commit, a merge method where a merge was asked
  for, and no failure of the change's own forge checks. A
  `retire-kept-change` is refused while the item is still open, because the
  harness clears a kept change only once its item is closed, so an entry for a
  stop of an open item does not offer it; on a closed item it is the one
  decision not refused for the item being closed;
- anyone but the development manager records it: a program manager, the
  architect, the Lead Product Manager, or a person acting on a role's behalf.

**The same act on the same failure.** A `repair` or a `rerun` that has already
been carried out twice on the same failure of the item, counting every run of
it, is not offered on the entry and is refused if recorded, with nothing
recorded or spent. Two stops are the same failure when their stop reason, step,
failing check, tests or provider error, and item all match. The refusal names
the two earlier stops by run and stop time, in local time, and says whether each
act was hers or the harness's own; she then takes another kind of decision. A
continue through `run.recover` is held to the same rule. Only acts carried out
count: a re-run claim given back, a repair the pipeline has not yet accepted, a
continue whose write could not be read back, and a decision refused before it
was carried out do not. Each act counts against the run's latest stop recorded
at or before it (`internal/runstate/sameact.go`).

A `repair` may state its `"attempts"`; left out, it grants
`triage.repair_grant_attempts`. A grant and the attempts it buys are counted in
one unit, the attempt, and one of more attempts than the item has left is
refused naming what is left, rather than cut down to it. Re-runs are counted
apart, in the item's own re-run budget, and one stop is re-run at most once.

**A run that stopped before any check ran, with its change kept**, such as one
stopped because the machine's Xcode license was not accepted, accepts a
repair. Its attempt hands the developer the kept change in the same branch and
worktree, told the step it stopped at and the reason its record gives, and the
run goes on to its checks from there. It spends one attempt. A stall, where the
run's process vanished, is still continued at the attempt it stopped in and
spends none.

## Starting an item that has never had a run

Every decision above answers something that stopped. One does not: `start`
names an item that has never had a run, and has the harness start one developer
run on it into the next free developer slot without the scheduler's listing of
ready work. It is for when that listing is failing and nothing else can start
the fix for it. She records it naming the item as `id` and no `run`, with her
reason; it spends nothing, and the item's notes say she decided it, in which
conversation and why ([the design](../../designs/starting-an-item-directly.md)).

The item is read on its own, and the decision is refused, with the reason, where
the item does not exist, is closed, parked, carried in a role's conversation,
labelled needs-design, waiting on unfinished work it is linked to, held after a
stopped run, has a run in flight, or has a stop on her list still waiting for
her decision (she decides that stop with a rerun instead). It is also refused
once as many start decisions stand as the project has developer slots, naming
the ones that stand. A later `start` on the same item replaces the earlier one.

With no slot free the decision stands, and each pass tries it again, after work
on changes runs already kept and before the ordinary pull. When it starts, the
run records the decision it came from and a note on the item names the run. The
harness settles a standing decision without a run where the item comes to be
closed, parked, carried in a conversation or labelled needs-design, or where
another route, such as the ordinary pull, started the item first, and says so on
the item. A wait on linked work or a stopped run, or the intake hold, leaves it
standing.
