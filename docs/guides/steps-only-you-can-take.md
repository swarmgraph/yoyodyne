---
id: steps-only-you-can-take
kind: guide
title: Steps only you can take
covers:
    - internal/ownership
    - internal/readmodel/operatoraction.go
    - internal/execution/agentrole.go
checked_at: f284db90ca545458ac2fdef21aefa5756b0c349e
built: built
parent: ownership
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-11T12:00:00Z
    reason: moved out of docs/operations.md into the guides folder, the sixth piece of splitting the operations guide by reader; the section on where a finding that needs your hand goes is moved as it was, with only its relative links fixed for the new folder and this opening paragraph added
---
# Steps only you can take

Part of: ownership

This guide is for the operator. It answers which steps are yours, the ones only a person can take, and how you are told of each: which findings the harness names you for and for what reasons, which of them are a role's decision that only your keyboard can carry out, what is never yours however urgent it looks, where each finding reaches you and what ends it, which verbs are a person's and refused to a process an agent started, and why a hold the failure-storm brake placed never asks you for anything. Activating a role definition, recording a step only you can take, and counting your hand steps are still in [the operations guide](../operations.md#activating-a-role-definition-and-reading-its-history) until they move here.

## Where a finding that needs your hand goes

Some of what the roles find can be acted on only by a person: a hook that has to
go into `.claude/settings.json`, a credential to renew, a setting in a workspace,
a change to a file the harness may not write. Until 2026-09-19 such a finding
went where every other report went — into [the collected pile](reporting/what-agents-report.md#what-agents-report-and-where-it-reaches-you),
worked through on the Lead Product Manager's cadence, and from there onto a checklist
in her conversation that you saw when you asked. Six developer reports of that
class sat in the pile from 2026-08-17 until the sweep of 2026-09-14 reached
them, and the finding it produced reached you a month after the first of them
was filed, because you asked why.

**A finding that needs your hand is a class the harness reads, and it goes to
three places the moment it is recorded.** Three things make one. Who owns each
is the ownership registry's answer (`internal/ownership`), which names you only
for a reason on your closed list — `fundamental-intent`, `credential`,
`repository-setting`, `protected-file`, `human-gate`, `own-hold`, or
`diverged-history` — and `yoyo status` prints that reason beside each entry that
is yours. A finding recorded with no such reason is not yours: the registry
gives it back to the role that raised it, the role that handled the report for
a handling and the development manager for an escalation.

**A reason is not enough on its own: the step it asks of you is checked too.**
When the Lead Product Manager records a handling naming you, or the architect or
the development manager records one of a report addressed to it, or the
development manager records an escalation to you, the harness refuses it with the reason, and
records nothing, where:

- it is given as `protected-file` and names no file, names a file or folder the
  repository does not have, or names one a developer run may change (only
  Claude Code's two settings files and the role definitions under
  .yoyodyne/roles count as beyond every grant);
- it is given as `own-hold` and no hold or pause you placed yourself stands — your
  pause, your hold on new work, and epic mode while it is on, which is what a
  request to add work to an epic you named is recorded under; a hold the
  harness's own brake placed is not yours, and a hold, or epic mode, that cannot
  be read counts as standing, with the request saying it could not be read;
- it asks you, under any reason, to restart part of the product, which the
  product does itself under the rule that Slack, the dashboard, the scheduler,
  and maintenance are started, stopped, restarted, and moved onto a new build by
  the product and not by a person.

One already on your list is checked again while it waits: the hold and the
restart on every reading, and the files once it has waited three days. One that
fails leaves your list and goes back to the role that recorded it, with the
reason — a handling to the role that handled the report, listed under it on
`yoyo status` as `report to handle again` and in its own turns as its own to
finish, and an escalation to the development manager, as described for
escalations below. `yoyo status`, the dashboard, and the reconcile sweep apply
every check; the channel reads no repository, so it applies only the hold and
the restart checks, and a request whose files fail is dropped from it when the
next `yoyo reconcile` or status reading records that.

- **A role handling a report as yours.** The Lead Product Manager may handle any
  report; the architect and the development manager may handle only a report
  addressed to that role by name. The `handle` action takes
  `"needs": "operator"` for a report whose answer is yours for a reason on your
  closed list, named in `"operator_reason"` or by a `person_only` remedy, with
  the reason saying what you have to do. A handling that names you without one
  is refused and records nothing. Under `credential` it also says which secret
  or account only you hold, in `"credential"`; a check that needs only read
  access to an outside system is recorded as a missing capability for a role
  instead, a defect for the Lead Product Manager to admit, and never reaches
  you. Only she records one: the architect or the development manager files a
  report addressed to her about it instead, so that it reaches her. One recorded before that was refused may
  still name you with no reason: it was never yours, so it is not said to you
  in the channel, and `yoyo status` and the dashboard list it under the role
  that handled it, labelled `report to handle again`, as open for that role to
  finish; that role's turns list it as its own until a later handling records
  what became of the report. That handling does not close the
  report; it records the finding, and a later handling of the same report
  without `needs` is what records the change made. No role is handed the report again as
  unhandled, so the Lead Product Manager's turns list every finding handed to
  you, with its identifier, until it is recorded done, and the architect's and
  the development manager's turns list the ones that role recorded itself. Tell
  her, or the role that recorded it, when you have made the change.
- **A run stopping on a condition only a person can clear.** The harness does
  not judge a stoppage itself; the development manager does, on
  [her docket](conversation/deciding-stopped-work.md#deciding-what-becomes-of-stopped-work), and her
  `escalate` decision to you is the one typed record that says a stopped run
  needs a person rather than a repair, a re-run, a wait, or a role above her. It
  names you only for a reason on your closed list, and is refused otherwise; an
  escalation to the Lead Product Manager or the architect is theirs and never
  reaches this line. A publication nothing
  asked the forge to merge is not one of these: it is hers to decide, by a
  re-arm the harness carries out or a re-run
  ([below](../operations.md#recovering-interrupted-runs)). That decision is the finding, standing while it is
  the decision on the item's latest stopped run and nothing has settled what it
  handed you. A later decision on the run or a later run ends it. So does the
  item being **parked**, **retired**, or **closed** by a role, or the escalated
  run's **branch and worktree both being gone**, since then there is nothing
  left for a person to decide. So does an escalation that gives no reason from
  your closed list, which every one recorded before the list was enforced does:
  it was never yours, and it goes back to the development manager, whose
  decision about the stopped run it is. So does an escalation whose step fails
  its check while it waits ([above](#where-a-finding-that-needs-your-hand-goes)):
  it goes back to her the same way, and what ended it says which check failed.
  `yoyo status` and the dashboard drop it as
  soon as they read that. The branch and worktree are looked for in the
  repository, never read off the run's removal flags. The next
  [`yoyo reconcile`](../operations.md#recovering-interrupted-runs) writes what ended it
  on the item once — `The development manager's escalation of run … to the
  operator has ended: <item> was parked, so nothing about it waits on the
  operator: <the parking reason>` — and on the run's record as
  `escalation_ended`. The channel reads that record, and the sweep says
  what it ended under `escalations_ended` in `--json`. The development
  manager's docket already counts her escalation as settled and lists no
  escalated stoppage, so nothing about the ending returns one to her — except
  the one that went back to her for giving no closed-list reason, or for a step
  that failed its check: the sweep
  puts that stoppage back on her docket as one nobody has decided about, and
  the note on the item says it is her decision now. Her held work on `yoyo
  status` counts it under her. Until
  yoyodyne-ifd.428.54, parking the item and losing the change ended nothing:
  on 2026-09-28 the escalation of run-95b34031 still named you over
  yoyodyne-ifd.78 two days after the Lead Product Manager parked it, with
  that run's branch and worktree long gone. (Her escalation already carries
  a warning-or-above report into the pile; that report is what she may
  handle as yours, and the finding is the decision rather than the report,
  so it is named once.)
- **An owning role's batch of recommendations on the changes you decide.** A
  [recurring pass](configuration/recurring-tasks.md#working-the-amendment-queue-on-a-cadence)
  of the architect, or of the Lead Product Manager, decides the undecided
  proposals against its own documents with its `amendment` action, and you are
  told each decision afterwards. A change to the brief or the goals that does not say it is consistent with their intent is yours, and
  on one of those the pass recommends instead — approve, decline, or merge with
  another, with the reason — for you to decide with `yoyo amendment`. A
  recommendation on a proposal its owner decides is in no batch. Each pass that
  argued something of yours still undecided is one finding, keyed by the pass, whose
  message is the pass's decision list — each proposal with what its owner
  recommends, then the reasons. A proposal you decide drops out of it, and the
  finding ends when the last one in it is decided.

A finding of the first two shapes can also be a role's own decision that only
your keyboard can carry out, which is not yours to decide: a report handling
recorded with `"hand"` in place of `"needs"` — a configuration value the role
that handled the report decided, and only a person can write into
`.yoyodyne/config.yaml`. (The development manager's escalation recorded with
`"hand": "cap-crossing"`, for a raise past her own five, is no longer one: the
Lead Product Manager grants that raise herself with the `grant` action, and an
escalation recorded that way before is listed under her as the one deciding,
with nothing for you to type.) It is
sent to you the same way and stands until the same records end it, but it
stays the deciding role's: `yoyo status` lists it under **A role's decision
that needs your hand**, with what to type and the work item that ends the
need, counted as the harness's missing capability rather than in your count
([the four lines](../operations.md#where-the-harness-stands-the-four-lines)). An escalation
recorded with a hand is not sent back to the development manager for giving
no reason, since it names a capability the harness lacks rather than one of
yours.

The failure-storm brake's hold is not one of them, escalated or not. The hold
names the runs it counted — each with its item and what stopped it. The trip is
sent to you directly once, tagged, the moment it is recorded, naming those runs
and `yoyo release`. While the development manager and the harness are working
it, it is theirs to move and the message says so; once she escalates it, or the
harness does at the bound on its loop, it is the Lead Product Manager's to
decide, never yours, and you are told so directly once more — once for the hold,
whichever of the two escalated it and however many times — and may release it.
Its one line on `yoyo status` names her as the one to move.
[The configuration guide](configuration/watching-and-waiting.md#watching-instead-of-draining) says
what the brake counts, what it does not, and how it is worked.

A report is not one of these, whatever its severity. A critical report nobody
has handled is the role's it was addressed to, or the Lead Product Manager's
where it names none: it is listed under that role, reaches the channel saying
whose it is, and becomes yours only if a handling — the Lead Product
Manager's, or the architect's or the development manager's of a report addressed
to it — records that a person must act, for a reason on your closed list. See [whom a report is for](reporting/what-agents-report.md#whom-a-report-is-for).

Two stops a run makes on its own are named to you elsewhere and are not
findings of this class: a run the provider refused and the harness would not
wait for is listed among the runs blocked on provider capacity
(`standing.capacity_blocked`) with its remedy, and on the attention line as a
stopped item waiting on the development manager — the line's capacity entry
is the provider holding every role at once, which one stopped run is not — and a
promotion the forge has not published is on the line as awaiting the forge, each
with whose move it is.

Where each goes:

1. **One Slack direct message, tagged to you by member id, the moment it is
   recorded** — saying what is needed, who found it, and where it is recorded,
   so you can go and read the whole of it. It is said once and never again
   while it stands: a second pass sends nothing more, and a message repeated
   about something you have been told is the nagging that gets a channel muted.
   The brake's message names the runs it counted; the release of any intake
   hold is said once, naming who lifted it. See
   [reporting](reporting/slack-messages-that-need-you.md#a-finding-that-needs-your-hand).
2. **A named line under `Needs a human` on `yoyo status`**, printed wherever it
   falls among the operator's entries and never folded into `and N things not
   named here`:
   `report-… needs your hand: <what> (found by …; recorded in …)`,
   `yoyodyne-ifd.272 (<its title>) needs your hand: <the development manager's reason> (found
   by the development manager, escalating the stopped run to the operator;
   recorded in …)`, `the architect's batch of 3 proposed changes needs your
   hand: decide amendment-… approve; …`, and for the brake `intake is held, since <trip time>: …;
   tripped by run … of …: …`. It stays until the finding ends — the change
   recorded made, the report handled, the run decided again or its escalation
   ended, the batch's
   last proposal decided, the hold lifted.
   `--json` carries each finding as an entry of kind `operator-action`, with the
   finding whole under `operator_action`.
3. **The durable records that made it** — the report and its handling in the
   pile, read with `yoyo reports`; the triage decision on the item's record and
   the blocker on the item; the pass's account in `yoyo sweeps` and the
   amendment log `yoyo amendment` decides into; the hold in `intake-hold.json`
   under the product,
   which the status line is read from. A finding is derived from those and
   stored nowhere else, so there is nothing to clear by hand: what ends it is
   the record that says it is done.

What is deliberately not here is a list of your own. The Lead Product Manager keeps
none, and the harness keeps none apart from the records above: a checklist is
what reaches you when you ask, and this is what reaches you when it happens.

**These three verbs, `yoyo artifact approve`, `yoyo role activate`, and
`yoyo gate record` are a person's, and a process an agent started is refused
them.** Every process the harness launches for a role carries the role it was
launched for in its environment, as
`YOYODYNE_AGENT_ROLE`, on top of [the explicit environment](configuration/check-environment.md#the-environment-a-check-runs-in)
every invocation is built from; the variable is under the harness's own
prefix, so a shell the agent opens and every `yoyo` that shell runs carry it
too. `yoyo pause`, `yoyo resume` in both its forms, `yoyo release`,
`yoyo artifact approve`, `yoyo role activate`, `yoyo gate record`, and
[`yoyo epic start`, `add`, `remove`, `end` and `off`](choosing-what-the-factory-works-on.md#working-only-on-the-epics-you-name)
read it before they read anything else, and a process that carries it is told, in a
sentence rather than a permission error, whose act this is:

```text
yoyo release is refused from a process the harness launched for the developer: a person releases intake, and an agent's process is not one
```

Nothing is written by a refused verb, and `--json` carries the same sentence
under `error`. What that stops is a mistake the system could make on its own —
a developer told to unblock the queue and reaching for `yoyo release`, or
approving the goals it was about to admit work against — which until it
existed was stopped by nothing but this page saying nobody does that. The
honest boundary is that an environment variable identifies an agent that is
being one: a shell can strip its own environment, and the refusal is then
gone. What stands behind it is different for the two kinds of record. An
approval is written into the goals document, and that document is a protected
path: a run's change carrying it is refused before any check runs or any
reviewer sees it, whatever wrote it, and that is tested end to end
(`TestAChangeRewritingTheProductsGoalsIsRefusedWithTheGoalsDocumentNamed` in
`internal/orchestrator`, with the join to the path `approve` writes pinned
beside the refusal tests in `internal/cli`). The holds and gate acts live under
the state root, outside any worktree, and nothing the harness tests stands between a
stripped environment and a write there: a developer run enables Claude Code's
OS-level sandbox over its shell (`sandbox.enabled`, failing if it is
unavailable), and that sandbox's write policy is the provider's own rather
than anything the harness declares or verifies, so it is not counted on here.
A person at a shell an agent opened clears the variable and the verbs are
theirs again.

**A hold the brake placed never asks you for anything.** The development
manager decides it, and once it is escalated — by her, or by the harness at the
bound on its own loop — the Lead Product Manager does; you are told, and may
release it.
That was not always so: the brake tripped on
2026-09-02, 09-05, 09-13, 09-17, and 09-19, and each time the line sat held
until somebody noticed — on the last of them for about two hours, with a free
developer slot idle. The operator's decision that day, recorded as a directive,
was that the brake may trip so long as the development manager is always
invoked at once to sort it out and nothing waits. So the poll that trips the
brake also summons her [sweep](configuration/recurring-tasks.md) out of its
cadence, with the runs that blocked and the reason each blocked in the message
that wakes her, and she decides what happens to the hold: release it, keep it
and probe the line, or keep it and escalate it to the Lead Product Manager,
which you are told of. The watching session
acts on her decision at its next poll. Where she records none by
`execution.brake_cooldown` — thirty minutes by default — the session decides on
evidence instead: it starts one probe run under the hold, and the probe landing
reopens intake while the probe blocking keeps it held, restarts the cooldown,
and puts the question to her again with the probe's own stoppage. Where she
has decided a repair of the run the last probe ran, or a re-run of its item,
the hold's next start goes to that recovery ahead of every other decision and
every ready item, and the recovery counts as the probe: its landing reopens
intake and its blocking keeps the hold; while it waits, `yoyo status` and the
dashboard say it is the run that lifts the hold and what it waits for. Every
other decided recovery waits for the hold to lift, as fresh work does. Her summoned
turn is taken beside the poll, so the session goes on pulling while she answers,
and no probe starts on the cooldown alone until that turn has ended. A broken
machine is therefore probed once per cooldown and put to her each time, and a
machine that was fine is choosing again within a cooldown of the trip whether or
not anybody answered. That loop is bounded: after
`execution.brake_escalation_cycles` of those summons-and-probe cycles — four by
default, which is two hours at the default cooldown — with her not escalating
the hold, the harness escalates it to the Lead Product Manager itself, sends you
one direct message naming the cycles spent and what stopped the last probe, and
starts no further probe. So an escalated brake hold — one she escalated, by
recording the decision and reporting it at `warning` severity, or one the
harness escalated at that bound — is the Lead Product Manager's to decide, and
you are told of it and may release it; it never waits on you. Only verdicts and
check failures against a change that was present count toward the trip — a run
ended by something outside the work, a dirty checkout or a transport that did
not answer, is a verdict on nothing and counts toward nothing, and neither does a provider
answering nobody, nor any run whose record names a stop cause outside the work,
such as a move to a new build, a login the provider refused, or the forge's
retries running out, nor a stop you or the development manager asked for. A run
the harness's own step failed around does count, and so do a run whose process
died (the runs one claim audit finds dead together count as one), a
cancellation that records nobody as having asked for it, any other failure to
publish to the forge, and a stop cause the running build does not recognise;
the session's log names such a cause each time it meets one. A
paused run never counts, even when the note saying so
on its work item could not be written. A probe stopped from outside the work
spends no cycle and summons nobody, and the next probe still waits the
cooldown, so probes never start back to back. A
promotion refused because the target branch
[diverged from the forge](../operations.md#unwedging-a-target-branch-that-diverged-from-the-forge)
is in the same class: a catch-up the harness will not make is a stop the
harness made, every run that reaches integration meets the same one until a
person settles the branches, and the brake does not trip on any number of them.
What tells you is the run's own blocker — the item is stopped with both branch
positions and the recovery steps, said in its thread at `critical` and put on
the development manager's docket — and, since `yoyodyne-ifd.428.26`, a record of
the divergence against the product that
[holds the line by itself](../operations.md#unwedging-a-target-branch-that-diverged-from-the-forge)
until the branches converge, so the one refusal is the only run it costs. On
2026-09-21 three identical diverged-target refusals tripped the brake, which
held the line a second time over the one cause the first blocker had already
put in front of a person.

The hold's own record says where it stands, and every surface reads it from
there: `yoyo status` names the hold on its fourth line with who it is
waiting on, under the head of whoever that is — `Waiting on the development
manager` while she decides, with when the probe
starts if she has not; the harness's while a probe runs, naming the probe;
either of those with which summons-and-probe cycle it is and at what cycle the
harness stops asking; and yours only once it is escalated, saying whether she
did or the harness did, and only then under `Needs a human` — the watch log and the channel say the same,
`yoyo sweeps` shows the summoned pass as summoned, and the run the probe made
records the brake as what chose it. `yoyo release` still lifts a brake
hold sooner, and says what the harness was in the middle of when it did.
