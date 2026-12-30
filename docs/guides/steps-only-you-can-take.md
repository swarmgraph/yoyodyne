---
id: steps-only-you-can-take
kind: guide
title: Steps only you can take
covers:
    - internal/ownership
    - internal/readmodel/operatoraction.go
    - internal/execution/agentrole.go
    - internal/cli/role.go
    - internal/runstate/roleactivation.go
    - internal/cli/gate.go
    - internal/humangate
    - internal/cli/intervention.go
    - internal/cli/interventionbackfill.go
    - internal/intervention
    - internal/runstate/intervention.go
    - internal/readmodel/interventions.go
    - internal/readmodel/ownerinterventions.go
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

Part of: overview > ownership

This guide is for the operator. It answers which steps are yours, the ones only a person can take, and how you are told of each: which findings the harness names you for and for what reasons, which of them are a role's decision that only your keyboard can carry out, what is never yours however urgent it looks, where each finding reaches you and what ends it, which verbs are a person's and refused to a process an agent started, and why a hold the failure-storm brake placed never asks you for anything. It also says how you activate a role definition and read its history, how you record a step only you can take so the work that waits on it can start, and how every step you take by hand is counted.

## Where a finding that needs your hand goes

Some of what the roles find can be acted on only by a person: a hook that has to
go into `.claude/settings.json`, a credential to renew, a setting in a workspace,
a change to a file the harness may not write. Such a finding once
went where every other report went — into [the collected pile](reporting/what-agents-report.md#what-agents-report-and-where-it-reaches-you),
worked through on the Lead Product Manager's cadence, and from there onto a checklist
in her conversation that you saw when you asked. Six developer reports of that
class sat in the pile for nearly a month until a sweep reached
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
development manager records an escalation to you, or any role asks you a
question, the harness refuses it with the reason, and
records nothing, where:

- it is given as `protected-file` and names no file, names a file or folder the
  repository does not have, or names one a developer run may change (only
  Claude Code's two settings files, the role definitions under
  .yoyodyne/roles, and the `intake` section of the project's configuration
  count as beyond every grant). A step naming the configuration file passes
  only where it names a section of it, written as a key such as
  `intake.queries.slack-bugs.fields` or as "the intake section", and every
  section it names is `intake`; one naming another section, such as
  `execution.merge_queue`, or the file with no section, is refused, because
  a work item may grant a run the rest of that file;
- it is given as `own-hold` and no hold or pause you placed yourself stands — your
  pause, your hold on new work, and epic mode while it is on, which is what a
  request to add work to an epic you named is recorded under; a hold the
  harness's own brake placed is not yours, and a hold, or epic mode, that cannot
  be read counts as standing, with the request saying it could not be read;
- it is given as `repository-setting` and only asks you to confirm a setting
  rather than to change one, such as "confirm that main requires the merge
  queue". The harness reads the repository's settings on the forge itself —
  the default branch's protection and the checks it requires, every ruleset
  that applies to it by name with its rules, whether the forge's merge queue
  is required, and which ways of merging the repository allows — and the
  refusal hands that reading back to the role, so nothing waits on you. A
  request that asks for a change is recorded with that reading appended under
  "What the harness read of the repository's settings", so you see the
  setting's current value beside the change you are asked for. Where the forge
  could not be read, a confirm-only request stands and the appended line says
  the settings could not be read and why. The management roles can read the
  same settings for themselves before they ask, with a `yoyodyne-forge` block;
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
  report; the architect, the development manager, and the program manager may
  handle only a report addressed to that role by name. The `handle` action takes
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
  ([recovering interrupted runs](recovering-interrupted-runs.md)). That decision is the finding, standing while it is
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
  [`yoyo reconcile`](recovering-interrupted-runs.md) writes what ended it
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
  status` counts it under her. Before that,
  parking the item and losing the change ended nothing:
  one run's escalation still named you over
  its item two days after the Lead Product Manager parked it, with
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
([the Needs a human line](what-waits-on-you.md#the-fourth-line-needs-a-human)). An escalation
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
   `<item-id> (<its title>) needs your hand: <the development manager's reason> (found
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
beside the refusal tests in `internal/cli`). The holds and the recorded steps live under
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
That was not always so: the brake tripped five times in under three
weeks, and each time the line sat held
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
[diverged from the forge](git-maintenance-and-a-diverged-target.md#unwedging-a-target-branch-that-diverged-from-the-forge)
is in the same class: a catch-up the harness will not make is a stop the
harness made, every run that reaches integration meets the same one until a
person settles the branches, and the brake does not trip on any number of them.
What tells you is the run's own blocker — the item is stopped with both branch
positions and the recovery steps, said in its thread at `critical` and put on
the development manager's docket — and a record of
the divergence against the product that
[holds the line by itself](git-maintenance-and-a-diverged-target.md#unwedging-a-target-branch-that-diverged-from-the-forge)
until the branches converge, so the one refusal is the only run it costs. Once,
three identical diverged-target refusals tripped the brake, which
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

## Activating a role definition, and reading its history

A role definition is a file a person writes beside the configuration, under
`roles/`; [the configuration guide](configuration/configuration-roles.md#protected-role-definitions)
states its format and the tools it may compose. Loading validates the file.
Activation records a person's decision about its exact content:

```sh
yoyo role activate specialist           # records USER as the person
yoyo role activate specialist --by Ada  # names the person explicitly
yoyo role list                          # each definition and its activation
yoyo role history                       # every activation, newest first
```

All three verbs accept `--config <path>` and `--json`. Activation refuses a
missing or invalid definition and records nothing. It records the name, source
path, SHA-256 content digest, person, and time in a separate immutable record
under `<state root>/projects/<product>/state/role-activations/`. Repeating activation
adds a record and retains every earlier one; the latest activation for a name
is what listing compares with its file.

`list` says **not activated**, **activated**, **amended since activation**, or
**moved since activation**. An amended file's current digest differs from the
latest activated digest, even when the edit only changed a comment; a moved
file has the activated content at a path other than the one activated. Its listing names both digests, who last
activated it, and when. Read the edited definition and activate it again to
record a decision about that content. An older matching activation does not
stand in for the latest one. `history` keeps the records when a definition is
removed or malformed. Neither inspection changes activation records. Both
agree the state root with the configured repository's Git marker before opening
the records; if that marker is absent, they create `.git/yoyodyne/state-root`
and its `.git/yoyodyne/state-root.writer` record. A root that disagrees with an
existing marker is refused.

**Activation is what lets an agent fill a definition.** An agent names a
definition as its `role:`, and until the definition is activated as it stands
every other command that reads or runs agents refuses the configuration, naming
the agent, the definition, and the `yoyo role activate` that would make it
effective; [the configuration guide](configuration/configuration-roles.md#protected-role-definitions)
says what the agent then holds. Activating again after an edit or a move is how a
person makes the file as it now stands effective. The `yoyo role` commands
themselves still load, so they are always there to do it.

**Activation is a person's verb.** A process the harness launched for a role
is refused before the configuration or state is read, with the same sentence
as `yoyo release`:

```text
yoyo role activate is refused from a process the harness launched for the developer: a person activates a role definition, and an agent's process is not one
```

`--json` carries that sentence under `error`. The refusal uses
`YOYODYNE_AGENT_ROLE`, with the same environment boundary described
[in the guide to steps only you can take](#where-a-finding-that-needs-your-hand-goes): stripping that variable
removes this check. The activation records live outside the worktree, under the
state root, like the holds. A definition remains a protected path whatever
its activation says.

Activation records the decision. The verbs themselves change no agent's
capabilities or contract: an agent takes a definition's tool set by naming it
as its `role:`, and only while the definition is activated as it stands.

## Recording a step only you can take

Some work must not start until you have actually done something — read a soak,
signed a release off, checked a migration against production. Work that reserves
such a step declares it by naming it after `human-gate:` on a line of
its own, and a workflow definition declares one on a state as `gate:`. Until the
act is on the record, the item is never pulled and the executor performs nothing
at that state.

What the reserved step holds is every route by which the harness chooses the work: the
pull `yoyo work` makes, and a re-run the development manager decides, which
`yoyo triage rerun` refuses before it claims anything, saying the stoppage keeps
its re-run for after the act is recorded. What it does not hold is you naming the
item: `yoyo run <id>` starts it as it starts a parked item, because the reserved
step is yours and naming the item is you deciding to take it or to waive
it. Naming it waives the step for that run, and the waiver leaves no trace: the
step is listed only while its item is admitted, so it leaves `yoyo gate list` and
the needs-a-human line the moment the run claims the item, and a run that lands
closes the item with no act ever recorded and nothing afterwards saying the step
was passed without one. If the step matters enough to be on the record, record
the act first and then name the item — a reserved step you run past by hand is one only
you remember.

The two are not equally visible yet, and it is worth knowing which you are
looking at. A work item holding such a step says it is waiting on a person wherever the queue
is shown and on the needs-a-human line of `yoyo status`, with the step named. A
workflow instance standing at a state that declares one says so only in the refusal raised
when something tries to step it — no status surface lists it — so a definition
declaring one is something to watch for rather than something the four lines will
tell you about. Nor does it hold a run today: under the delivery trial the
definition observes the pipeline rather than performing it, so a `gate:` on a
delivery state stops the observation at that state and records a
`workflow_divergence`, while the run itself delivers. A step declared on a state holds
what the executor performs, and until the executor is what delivers, that is not
the run. Nothing shipped declares one today.

```sh
./bin/yoyo gate list
./bin/yoyo gate record soak-reviewed --for <item-id> --by mason --did "read a week of soak runs; they diverge nowhere"
```

`yoyo gate record` is the only thing that passes a reserved step. No run passes one, no
check passes one, and closing a work item does not pass one — which is the whole
reason reserved steps exist. Before them, the only way to write down "a person has to sign
this off first" was an item somebody closes, and once machinery closed
exactly such an item and the work behind it became pullable with the reserved
step untaken.

A process the harness launched for a role is refused `yoyo gate record` before
the configuration or state is opened. Naming a person with `--by`, or accepting
the default from `$USER`, does not lift that refusal:

```text
yoyo gate record is refused from a process the harness launched for the developer: a person records the steps only a person can take, and an agent's process is not one
```

`--json` carries the same sentence under `error`, and no act is recorded. This
uses `YOYODYNE_AGENT_ROLE` and has the same environment boundary described
[in the guide to steps only you can take](#where-a-finding-that-needs-your-hand-goes): stripping the variable
removes the check.

The record names who took the step and what they say they did, because a step
passed by nobody in particular and described by nothing is the flag that failed.
A step already passed on that subject is refused rather than overwritten, so the
record keeps saying whose act it was. A step whose record cannot be read is never
treated as open.

`--for` is required, and names the work item or workflow instance that declared
the step. The act passes it there and nowhere else, which is what makes a name
reusable: `release-signed` is a step taken once per release, not once ever, so
declaring it on the next release holds that release until you sign that one off,
whatever you signed before. Were the name alone the identity, your first
signature would pass every later declaration of the word, and you could not
record the new act at all, because the step would already read as passed. For a
workflow the reason is sharper still — every instance of one definition reaches
the same state declaring it, so an act against the name would approve one run's step and
every run made after it.

In a factory whose [`release`](configuration/publishing.md#telling-that-a-landed-change-is-live-release)
is `person`, or that names no `release` at all, a landed change counts as live
only once you record it with the step name `live`, naming the item:
`yoyo gate record live --for <item> --did "saw the new build serving"`. No item
has to declare that step; `yoyo item live <item>` reads your record, and
answers landed and not live until it is there.

## Counting your hand steps

Every step you take by hand to keep the work moving is recorded as one event,
so how many each merged change cost you can be counted. The harness records the
ones it carries out for you as it does them:

- running a work item by name — `yoyo run <id>`, or `/work <id>` in a
  conversation;
- starting a re-run, a repair, a resume, or a re-arm by hand with `yoyo triage`,
  giving a spent re-run claim back with `yoyo triage give-back`, and crossing a
  cap with `yoyo triage override`;
- stopping a run — `/stop`, `/stop-everything`, or `/redirect` on a running item;
- settling or reconciling by hand — `yoyo reconcile` typed at a terminal;
- approving or declining a proposal or a document in a conversation, and a
  proposed change with `yoyo amendment approve` or `decline`;
- recording a directive — `yoyo directive record`, or `/directive` in a
  conversation;
- sending a role a message — typed at a conversation's console, sent with
  `yoyo chat --message` or `yoyo agent chat --message` at a terminal, or
  written in Slack. Each is recorded as a step of kind `message`, saying where
  it came in and the start of what it said. A message the harness sends a role
  itself — a recurring pass, a wakeup, an escalation — is not.

Each event says when, which kind of step it was, the work items and run it
touched, anything else it touched (a directive, a proposal, a document), and
where it came in: the command line, or the conversation it was typed into.
Nothing is recorded for what the system does on its own account. A `yoyo` an
agent's process runs carries `YOYODYNE_AGENT_ROLE` and records nothing, and the
`yoyo reconcile` the [maintenance pass](supervisor-passes.md#the-supervisors-maintenance-pass) runs
every few minutes is marked with `YOYODYNE_STARTED_BY` so it is not counted as
you settling runs. A `yoyo` that launchd started for one of the product's own
jobs is not counted either: launchd names the job in `XPC_SERVICE_NAME`, and a
label beginning `com.yoyodyne.` — the launch agent that starts the supervisor,
or the old `com.yoyodyne.maintenance` job until the supervisor
[retires it](starting-and-stopping.md) — is read as the same mark. A terminal's
own launchd name is not one of those, so what you type is still counted.

**A step you take outside the harness is counted only if somebody writes it
down.** Restarting the scheduler, resetting the target branch, editing a
tracker status by hand: none of those passes through anything that could
record it.

**When to record one.** Record a step whenever you, or somebody acting for
you, did by hand something that kept the work moving and that no `yoyo` verb
recorded: a part of the product restarted or stopped by hand, a branch reset or
pushed by hand, a tracker item edited, a file or setting changed on the
machine (a licence accepted, a credential renewed, a configuration value
written), a run killed by ending its process, or a fix merged by hand rather
than by a run. Record it as soon as it is done, or afterwards with `--at` for
when it happened. Do not record what a `yoyo` verb already recorded, a message
you sent a role, or anything the harness or an agent did on its own: those are
counted already, or are not yours.

Record one with `yoyo intervention record`, saying who took it, what it
unblocked, whether only a person could have taken it, and how long it took.
Name the item or run
it was for wherever there was one, because that is what counts it against that
change:

```sh
./bin/yoyo intervention record --kind restart --by mason --subject "the scheduler" \
  --unblocked part:scheduler --person-only no --took 15m \
  --at 2026-10-05T09:30:00-07:00 "restarted the scheduler after it stopped pulling work"
./bin/yoyo intervention record --kind reset --by mason --item <item-id> \
  --unblocked item:<item-id> --person-only no --took 40m \
  "reset main by hand to drop a commit that broke the build"
./bin/yoyo intervention record --kind other --by mason --subject "the Xcode licence" \
  --unblocked none --person-only yes --took 5m \
  "accepted the Xcode licence with sudo, which only somebody with the password can do"
```

`--by`, `--unblocked`, `--person-only`, and `--took` are all required. `--unblocked` is
`item:<id>`, `run:<id>`, `part:<name>`, `conversation:<id>`, or `none`.
`--person-only yes` is a step only a person could take: a password, a
credential, a setting the harness's token cannot change. `--person-only no` is
a step the harness should have taken itself, such as restarting a part it
supervises; those are the ones that say what the harness is missing. `--took`
is how long the step took whoever took it, as `20m`, `1h30m`, or `45s`, from one
second up to a day; it is what the weekly figures add up as your time.

The kinds that only happen outside the harness are `restart`, `reset`,
`tracker`, and `other`; any kind the harness records can be written down
too, such as a run stopped by killing its process. The event is marked as
observed, with who took the step and who recorded it (`--recorded-by`, by
default whoever took it). A process an agent's run started is refused, as the
other verbs that record a person's act are. A program manager that notices a
step can record it from its own conversation with a `yoyodyne-intervention`
block, under its own name, saying what it unblocked, whether only a person
could have taken it, and how long it took (`"took":"10m"`) where it knows; no
other role can. A program manager reads
the record back with its `log.read` tool, as the `intervention` record.

**Each step is said once in the channel**, in the thread of what it unblocked:
the item's thread for an item, the run's item's thread for a run, and the
product line for a part, a conversation, or nothing in particular. A step that
does not say what it unblocked is said in the thread of the first item it
touched. A message you sent a role is not said again: it is in that role's
conversation already.

The events are kept in `interventions.jsonl` in the product's state directory
(`projects/<product>/state/` under the state root). The file is only ever
appended to, so a step once recorded is never rewritten, and it is read afresh
by every process, so a restart loses nothing. `yoyo intervention list` shows
every step in the order they were taken, in your local time, with the count
beside them:

```text
2026-10-05 09:30 PDT  mason restarted a part of the product by hand (observed, recorded by mason)
  touched: the scheduler
  unblocked: the scheduler part of the product
  took: 15m
  the harness should have taken it itself
  restarted the scheduler after it stopped pulling work
6 hand step(s) named 4 merged change(s): 1.50 per change, and 2 named no merged change; the count is a floor: a hand step taken outside the harness is counted only if somebody recorded it afterwards, so the true number can be higher and never lower
```

A merged change is a work item the harness promoted. A step counts toward it
when it names the item or any run made for it, and once however many of them
it names; a step that names no merged change — a reconcile, a restart, a
decision on a document — is counted apart rather than spread across changes.
A message is not a step on any change, so it is left out of this count.
`--json` carries the events and the count, and the count is the read model's
(`readmodel.CountInterventions`), so a surface that shows it per day or per
week reads the same number. Steps taken before this record existed are not in
it.

**Your interventions over the last day and week.** Beside the count per
change, the read model counts how often you were asked or stepped in, in three
kinds: an *ask* is a report handling that names you (a reason from your closed
list, or a role's decision that needs your hand); a *message* is one you, or
somebody typing for you, sent a role; a *hand step* is every other recorded
step. Each is split by whether only a person could have taken it: an ask is
when it names a reason from your closed list, a hand step is when its record
says so, and a message says neither. The weeks are seven days back from the
moment of the reading, so the latest is always the last seven days. `yoyo
status` prints the count under the four lines once anything in the last four
weeks is recorded, the dashboard shows the same lines under the provider usage
at the top of the page, and `yoyo intervention list` ends with them:

```text
The operator's interventions and the time they took (asks put to him, his messages to the roles, and hand steps; the count is a floor, and estimated time is worked out from words read and written, not measured):
  last 24 hours: 3 — 0 asks, 2 messages, 1 hand step; 0 only a person could take, 1 the harness should have taken, 2 not said; recorded time 15m, estimated time 6m, total time 21m
  last 7 days: 14 — 1 ask, 11 messages, 2 hand steps; 2 only a person could take, 1 the harness should have taken, 11 not said; recorded time 20m, estimated time 48m, total time 1h 8m, with no time for 1 of 14
  week from 2026-10-10 13:05 PDT: none
  ...
```

Each stretch gives three times, worked out as
[the decision on timing the owner's attention](../decisions/timing-the-owners-attention.md)
rules:

- **Recorded time** is what the records say: a step written down with `yoyo
  intervention record`, or by a program manager that knew how long it took.
- **Estimated time** is worked out for the rest, because the harness sees only
  the moment each arrives. An ask is the time to read it, at 200 words a
  minute. A message is the time to read the role's reply to your message before
  it, at the same rate, and to write yours, at 40 words a minute. A step the
  harness carried out on your word is one minute. No estimate is under a
  minute.
- **Total time** is the two together.

Interventions less than 10 minutes apart are counted as one sitting, so a burst
of quick replies is not added up as many separate minutes: a sitting takes the
time from its first to its last plus the last one's own time, or all their
times added up, whichever is larger. A recorded time in a sitting stays as
recorded, and only what is left of the sitting is estimated.

An ask not yet answered is counted with no time, since nothing says you have
read it, and so is a step a program manager wrote down without saying how long
it took. The line says how many had none. An ask counts as answered once a later
handling of the same report records what became of it. Where a message cannot
be found in its conversation's log, its estimate comes from the words its own
record repeats, which is at most the first 300 bytes of it.

`yoyo status --json` carries it as `standing.owner_interventions`, with each
stretch's counts, its times in seconds (`took_seconds` for recorded time,
`estimated_seconds`, and `total_seconds`), how many interventions carried a
recorded time (`timed`), an estimate (`estimated`), or neither (`untimed`),
label, and words, and the last seven days' entries — when, which kind, what it
was about, the record it came from, whether only a person could have taken it,
and its own recorded time or estimate. The entries' estimates are each one's
own, so where some shared a sitting they do not add up to the stretch's
estimated time. It is information and waits on nobody.

**Messages sent before they were recorded** are in the conversations' logs
and nowhere else, so the harness reads them back itself, once. The first `yoyo
reconcile` that finds no record of having done it — the
[maintenance pass's](supervisor-passes.md#the-supervisors-maintenance-pass), or one typed at a
terminal — reads every conversation's log from 2026-10-17 00:00 PDT, the start
of the week the count was asked to cover, and records each message a person
sent as a `message` step at the moment it was sent. It then writes
`interventions-messages-caught-up.json` beside the record of hand steps, saying
where it read from, when it finished, how many it recorded, and any log it
could not read, so no later sweep reads the logs again. The sweep says one
line about it, and `--json` carries it as `messages`; a failure is said and
fails nothing else. Nobody has to run anything.

A log does not say who sent a message, so it is decided from what the log does
say: a message typed at a console says so, a recurring pass's first message
follows the pass's start, every other message the harness sends opens with
words of its own, and an escalation of a stopped run opens `Run <run> of
<item> stopped:`. What is left is counted as a person's. A message already
recorded is never recorded twice.

`yoyo intervention backfill --since <time>` is the same reading by hand, for
inspecting or recovering the record — after a log the harness could not read
has been repaired, say:

```sh
./bin/yoyo intervention backfill --since 2026-10-17T00:00:00-07:00
```

A process an agent's run started is refused it, as `record` is.
