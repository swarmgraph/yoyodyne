---
id: portable-agent-configuration
kind: design
title: 'Portable agent configuration: materialization, the baseline, and bundle boundaries'
supports:
    - v1-goals
covers:
    - internal/config/lock.go
    - internal/config/drift.go
    - internal/config/roleapply.go
    - internal/config/scaffold.go
    - internal/cli/cli.go
    - internal/cli/doctor.go
checked_at: fd6614dfb908113a9b25dcef2e889d8c7706f2f7
built: partly built
parent: configuration
status: active
revision: 14
changed:
    action: amended
    by: architect
    at: 2026-12-24T23:14:03.91417Z
    reason: 'yoyodyne-ifd.434.54.3: run 3cdfd36f found section 6 contradicting section 4 (the value and its lock entry landing together, against the rule that the baseline never records a value the project wrote) and no ruling on where a role-applied value''s applier is recorded. Rules that the landing run changes only .yoyodyne/config.yaml, and that who applied a value is read from lines in the commit that carried it. Read at main fd6614df; the rest of the section is copied as it stood, apart from the race-check grant, which no longer names a lock entry.'
approved:
    policy: approvals.designs
    revision: 14
    by: harness
    at: 2026-12-24T23:14:03.91417Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6903, for document-6903.1 under the automatic approval policy
---
# Portable agent configuration

Part of: overview > configuration

It serves the goal "Keep roles, policies, and provider selection configurable
without making safety invariants optional."

The work item asked four questions and told the developer not to start by
writing code. This answers the four, states what stays undecided, records the
architect's decisions at ratification, and, in section 6, says how a value the
harness recommends is applied by a role rather than pasted by the operator.

## What already exists, so nothing below re-derives it

The resolution machinery is built and tested. Up to three layers produce the
effective configuration, later ones winning: harness defaults, a bundle named by
`extends`, then the project file. `checks` is replaced as a whole list rather
than concatenated, a `persona` override replaces rather than merges, an agent is
removed with `disabled: true` rather than by omission, and `version` is never
inheritable. The rules are stated in
[Precedence](../guides/configuration/setup.md#precedence) and
[Merge and removal semantics](../guides/configuration/setup.md#merge-and-removal-semantics);
[What fails closed](../guides/configuration/setup.md#what-fails-closed) lists what a
configuration is refused for.

`yoyo config show --origins` records, per key, the layer that supplied it. The
effective configuration has a revision — `cfg-` and a digest derived from the
values rather than declared — which a run record names when it says which
configuration set it up.

Two things are missing rather than broken. There is no way to move a project
from an explicit configuration to an inheriting one; only
[the other direction](../guides/configuration/setup.md#converting-an-inheriting-configuration-to-an-explicit-one)
is documented, and it is a manual re-application. And a project that has
materialized its defaults has no mechanism at all by which a later bundle
improvement reaches it — the standing advice is to re-run `init` into a scratch
directory and diff, which is the gap this design is mostly about.

## The decision underneath all four answers

**Ownership is materialization, and it is not a second vocabulary.**

The tempting design adds a way for a project to declare what it owns — an `owns`
list, a per-key marker, a partial `extends`. Every version of that is a second
way to say something the file already says by having a value in it, and this
repository has already paid for one of those: a proposal in the conversation and
a proposal in `yoyo amendment` are two vocabularies for one idea, and
consolidating them is recorded as not done. So a written value is an owned
value, an absent value is an inherited one, and nothing new is added to the
schema that resolution reads.

What is added is **a record of where a materialized value came from**, kept
beside the configuration rather than inside it. That record is what turns the
two-way diff the operator does today into the three-way comparison the problem
actually needs.

## 1. What a project owns versus what it inherits

A project owns every value it states and inherits every value it does not. That
is already true; what this design fixes is that today it is an all-or-nothing
choice made once, because `yoyo init` writes a complete file with no `extends`
and the only supported way back is to regenerate.

Selective inheritance needs no new merge semantics. A project that writes
`extends` and then states forty of the eighty values it could state already owns
forty and inherits forty, per rules that are built and tested. The three things
missing are a command that produces that file from an explicit one, a command
that produces an explicit one from it, and a way to see which is which. Those
are sections 3 and 2.

**Some values a project cannot inherit however it is shaped, and the set does
not grow quietly.** They divide into three reasons, which are worth keeping
apart because they fail in different places.

- **Refused from a bundle.** `version`, because a version taken from a bundle
  lets a file written against another schema load as whatever the bundle said;
  and `product`, because a bundle that supplied product identity would name
  every project after itself. `checkBundleDocument` refuses a bundle declaring
  either, so this fails when the bundle loads rather than when a project uses
  it.
- **Never supplied by one.** `checks` describe the managed project's toolchain,
  which a bundle has no view of, so `builtin:v1` deliberately states none. A
  project's checks are its own by there being nothing to inherit.
- **Reachable only by opting in.** `approvals.work_items` and
  `approvals.publishing` are stated by the bundle at the same value the harness
  default holds, so extending inherits neither and upgrading moves neither. That
  is existing behaviour and this design keeps it: an opt-in that arrived by
  inheritance would not be one, and it is exactly the class of value a
  `materialize`/`extract` round trip must not quietly relocate.

## 2. Seeing which is which without asking

The work item asks how an operator sees what is inherited without running a
command, given that `config show --origins` answers only when asked.

**The honest answer is that the file cannot carry it.** Anything the harness
writes into `.yoyodyne/config.yaml` to mark provenance is either schema — which
means resolution reads it, which means a project can lie about its own
provenance — or a comment, which the operator edits away or leaves to go stale.
A configuration whose comments disagree with its values is worse than one that
says nothing, because it is read as an answer.

So the design does not put provenance in the file. It makes provenance arrive
**on commands the operator already runs**, which is the same shape this
repository already uses for the ignore-rule warning and for artifact staleness:
reported beside the thing you asked for, never a separate errand.

- `yoyo config validate` and `yoyo doctor` report drift against the recorded
  baseline (section 4) on every run, on standard error, without changing their
  exit codes. A project with no drift says nothing.
- `yoyo config show` gains a fourth line in its header — the bundle a project
  materialized from and whether it is current — beside the layers and the
  revision it already prints.
- The conversation surfaces it where it changes what the operator would decide,
  and nowhere else.

**Every one of those is a projection of one derivation, computed server-side
once.** Drift is a domain derivation, so the CLI, the dashboard, and Slack read
it from the shared read model rather than each computing it; a second surface
computing "is this project current" differently is a disagreement only the
operator can settle, and the invariant on operator surfaces rules it out.

## 3. Moving between explicit and inherited, in both directions

Two commands, each the inverse of the other, and one criterion that makes both
checkable.

**`yoyo config materialize`** turns an inheriting configuration into an explicit
one. It resolves the effective configuration, writes it as a complete standalone
file with no `extends`, copies the personas into `.yoyodyne/personas/`, and
records the baseline of section 4. It writes what already applies, so it
cannot lose a project value. This replaces
[the four manual steps](../guides/configuration/setup.md#converting-an-inheriting-configuration-to-an-explicit-one)
documented today, whose step 3 is "re-apply what was yours" and whose failure
mode is forgetting one.

**`yoyo config extract`** turns an explicit configuration into an inheriting
one. Against a named bundle, it removes every value byte-identical to what that
bundle supplies, writes `extends`, and keeps the rest as deviations. It reports
what it kept and why, in two classes the operator reads differently: values that
differ from the bundle, and values that are not inheritable at all (section 1).
A persona whose body differs from the bundle's is kept as a file and an
override, because a persona is replaced whole rather than merged and half of one
persona is guidance nobody wrote.

**The criterion for both: the effective configuration does not move.**
`yoyo config show --effective` before and after must be byte-identical, and the
configuration revision must be unchanged. That is a property a test asserts
rather than a claim a reviewer reads, and it is what makes the round trip
`materialize` → `extract` → `materialize` safe to offer. Where a conversion
cannot hold it, it refuses and names the value, rather than writing a file that
runs differently from the one it replaced.

Neither command is destructive without saying so: both refuse to overwrite
without `--force`, both fail before writing anything, and both go through the
shared safe-write primitive under the project root, so neither can be walked out
of the repository by a symlink in `.yoyodyne`. Both are commands the operator
runs at their own terminal, so their output is written to the operator's
working tree, where they ran it, and the operator commits it under their own
identity. Until it is committed, runs refuse to start over the uncommitted
change, the same rule the [artifact contract](artifact-contract.md) keeps for a
project that cannot land a document through a reviewed run. A value a role
applies never takes this path: it lands through the reviewed run of section 6.

**What is built.** Neither command is built. Until they are, the manual steps
in the setup guide linked above are how a project moves from an
inheriting configuration to an explicit one, and nothing moves one the other
way. `yoyo init` still writes a complete explicit file, and it writes the
baseline of section 4 beside it. The only other command that writes that
baseline is `yoyo config baseline`, described in section 4, which writes the
baseline file and nothing else. The tests in `internal/cli/drift_test.go` hold
those two writers; no test exercises `materialize` or `extract`, because
neither exists. Each is built as a piece of its own, and its tests assert the
criterion above.

## 4. How a bundle improvement reaches a project that materialized

This is the specific thing an explicit configuration trades away, and the
mechanism that buys it back is **a baseline, recorded when the project
materializes, that is never read at load time**.

### The baseline file, as built

`yoyo init` and `yoyo config baseline` write `.yoyodyne/config.lock` today.
`materialize` will write it too, once it is built (section 3). Its shape is a
ratified contract, and it is what `internal/config/lock.go` writes:

- **A version field**, checked on read. A file declaring another version is
  reported as unreadable, never compared as if it were empty. It moves apart
  from the configuration schema's version, for different reasons.
- **The template's name.**
- **A revision**: `bnd-` and a digest of every recorded value taken together.
  It is recomputed when the file is read, and a file whose revision does not
  match its values has been edited by hand; it is refused, and the refusal names
  version control as the way back, never a command that would regenerate the
  configuration.
- **Each value the template itself supplied**, keyed the way
  `yoyo config show --origins` keys them. A value the template leaves to a
  harness default is not recorded, and neither are derived values, such as an
  agent's capabilities, nor `version` and `extends`, which no project can take
  from a template. A setting is recorded as its value. A persona's text is
  recorded as a digest, and so is each persona file the template ships without
  binding it to an agent.
- **Generated and committed** beside the configuration, headed by a comment
  saying what it is for, and **nothing in the load path reads it**, held by a
  test asserting the loader never opens the file. What the configuration file
  says is still exactly what runs, which is ifd.35's guarantee and is not
  weakened here.

**Values, not digests.** An earlier revision of this section required
digests and never values. That is reversed, and what is built is ratified,
because the comparison below exists to show what each value was and what it is
now, which a digest cannot do: it could only say that something changed. The
file records only what the template inside the executable supplies, so
committing those values discloses nothing the executable does not already ship.
Persona text stays a digest, because a copy of it would be a second copy of
files already in the project, drifting from them. Rejected: digests for every
value, which leaves the drift report unable to say what a value was; and a
separate copy of the persona text. The rule a later change must keep is that
the baseline never records a value the project wrote.

### The comparison

With a baseline, `yoyo config drift` compares three sides rather than two, and
sorts every recorded value into four answers. `--all` lists every class and
`--json` gives the same answer for a program to read. The classification and
the wording of every notice live once, in `internal/config/drift.go`, and every
surface prints them rather than computing them again.

| Answer | What it means | What is offered |
| --- | --- | --- |
| unchanged | You and the template agree, whether neither moved it or both moved it to the same value. | Nothing. |
| yours | You changed it; the template did not. | Nothing. It is yours, and it is never touched. |
| available | The template improved it; you never edited it. | Adopting it. |
| conflicting | Both moved it, to different values. | Both values, named, until it is settled. |

The middle two are the entire point. The old advice, regenerate into a scratch
directory and diff, compares only two sides, so it cannot tell a value you
deliberately changed from a value the template improved, and reports both as
differences. The baseline supplies the missing third side.

Only keys the baseline recorded are compared. A key the template states now and
the baseline never saw has no third side, so it is left out rather than offered
as an improvement nobody can be sure is one. A persona file the template ships
without binding is the one exception: every baseline records every such file
the template shipped when it was taken, so a baseline without one says the
template supplied nothing there, and a project that has no such file is offered
it.

**Adopting an improvement.** `yoyo config adopt <key>`, which takes one
available value at a time and never all of them, is designed and not built.
Until it is, an available value is taken by writing the template's value into
the configuration through the reviewed change of section 6. The comparison then
reads that value as unchanged, because your value and the template's agree, so
the baseline does not need rewriting for it. A conflicting value is never
adopted; it is reported until it is settled, as the closing section says.

### A missing, unreadable or edited baseline

**It is a report, not a refusal.** The comparison answers unknown and says
which kind: no baseline at all, a file that could not be read, or a file that
was edited or declares another version. None of these breaks the command that
asked, because the file decides nothing about how the project runs.

A project with no baseline records one with `yoyo config baseline`. It records
what the template supplies now: from then on, a value that matches the template
reads as unchanged, and every value that differs is counted as yours, including
any improvement the template made earlier that the project never took, which is
never offered again. The command says that cost when it writes. It refuses to
replace an existing baseline without `--force`, and where the existing file is
unusable it points to the copy in version control first.

## 5. Where bundles come from, and where this meets the plugin contract

Today one bundle exists, `builtin:v1`, embedded in the executable and looked up
through a fixed map so an unknown name can never resolve to a path. The question
is whether a bundle may ever come from somewhere else — a plugin, a fleet
repository, an organization's house defaults — which is where this meets
yoyodyne-ifd.32.

**The position this design takes: yes, but only as a materialization source,
never as a load-time layer.**

A bundle from outside the executable is read once, by `yoyo config materialize
--from <bundle>`, at the operator's explicit instruction, and its values land in
the project's own file where the operator reads them, edits them, and commits
them. It never becomes a layer that resolution consults on a run. The
consequences are the reason for the rule:

- No third party's content is in the load path of a run. Upgrading a plugin
  cannot move a value the operator is running under, because the value is in
  their file.
- The operator sees what they adopted, as values, before anything runs on them.
  A supply chain that reaches the harness through a diff the operator reads is a
  different risk from one that reaches it at load.
- The baseline of section 4 works unchanged: it records which bundle and which
  revision supplied each value, whoever supplied it, so drift and adoption
  behave the same for a plugin bundle as for the built-in one.

**What a bundle may never do, whoever supplies it.** Authority *semantics* stay
in Go, and composition becomes protected operator-activated configuration only
after parity, per [authority-by-capability](../decisions/authority-by-capability.md)
and the invariant `configuration-never-grants-authority`. A persona specializes
how a role works and cannot widen what it is allowed to do, and the role
contract is sent ahead of it on every turn. A bundle is **ordinary**
configuration, so materialization never writes role definitions:
`materialize --from <bundle>` refuses bundle content addressed to
`.yoyodyne/roles/`, because protected role definitions have their own
operator-activation path and never arrive by materialization from anyone's
bundle. `checkBundleDocument`
already refuses a bundle that declares a `product` or extends another bundle,
and its checks apply to any bundle rather than to the embedded one. A
third-party bundle is content, and every write of it passes the shared safe-write
primitive under a declared root — an unpacked bundle that resolves outside that
root is refused, per
[repository-writes-are-physically-confined](../decisions/invariants/repository-writes-are-physically-confined.md).

That is the whole of what portability means here: **values travel; authority
does not.**

## 6. Values the harness recommends, applied by a role

The harness often knows a better value than the one a project runs under: a
landing check list, the models developers use, the slots that prefer one label,
how often a recurring task runs, a numeric limit. Until now each of those waited
for the operator to paste it into `.yoyodyne/config.yaml`, because that
directory is protected and a run may not write it. A value the harness itself
recommends that only a person can apply is a defect in the harness, so this
section gives each such value a role that decides it and a reviewed path by
which the decision reaches the committed file.

### Which values a role may apply

A value may be applied by a role when it changes how work is done and never who
may do it. These are those values, and the role that decides each:

| Values | Who decides |
| --- | --- |
| `checks`, `landing_checks` and `main_checks`, including how a check's scope is narrowed | the development manager |
| `developer_models` and `developer_slots` | the development manager |
| the schedule and model of a recurring task, where the model may name a kind of model | the development manager |
| numeric limits, such as retries before reconciliation, check time limits, and how often the harness checks GitHub and main | the development manager |
| `time_limits` on an agent: how long its turns and calls may take | the development manager, with each value held to its range |
| `model_kinds`: which of each provider's models is the stronger, the cheaper and the lightest | the development manager |
| `reviewer_models`: the kind of model that reviews documents and the kind that reviews code | the development manager |
| `developer_cheaper_first`: whether developers start on the cheaper model, and which items are eligible | the development manager |
| `high_risk_labels`: which labels mark work that never runs on the cheaper model | the development manager, who may add labels and kinds and never remove the four fixed kinds |
| `skip_when_unchanged` and `full_pass_every` on each recurring task and on each program manager instance's scheduled trigger | the development manager, with `full_pass_every` held between 1 hour and 12 hours |
| `repository_ask`: the reading helper's model kind, answer limit and time limit | the development manager, with the answer limit held between 1 KiB and 16 KiB |

The seven cost settings come from section 8 of
[reducing what the factory costs](reducing-what-the-factory-costs.md), which
gives each its default and the reason it is shaped as it is. Their bounds, and
the four high risk kinds that cannot be removed, are held in Go, so a write
outside them is refused before anything is prepared, naming the key and the
bound. Taking the reading helper away from one agent is `tools: deny` in that
agent's block, which stays the operator's, as below.

Two rows name a key under a named agent or instance: an agent's `time_limits`,
and the two pass settings on a program manager instance's scheduled trigger.
These are the only such keys a role may apply. Each changes how long or how
often work runs and never what the agent or instance may do, so the rule below
refusing values that name an agent does not reach them, and it reaches every
other key under an agent or instance.

A program manager may propose a value for its own lane, in its lane report or as
a proposal to the development manager, and never applies one. The Lead Product
Manager and the operator may each direct a value, and the development manager
applies it by the same path.

Every other key is refused before anything is prepared. The write is refused
for any value that names an agent, a role, a persona, a remit, a role
definition, an account, or an approval policy, and for `product` and `version`,
because each of those decides who may act or what the project is. It is refused
for `mcp` and `mcp_tools`, which decide what programs the harness runs on a
role's behalf and which tools each agent may ask for, as
[MCP tools through the harness](mcp-tools-through-the-harness.md) says, and for
`intake`, which decides what messages from outside can start work, as
[scheduled message intake](scheduled-message-intake.md) says. The refusal names
the key and says the value stays the operator's. The list of applicable keys is
held in Go beside the role contracts, so configuration can never widen it.

**What is built.** The list of keys a role may apply, and the refusal of every
other key with its reason, are built: `RoleMayApply` and its list in
`internal/config/roleapply.go`. Only tests call it. The list does not yet hold
the seven cost settings or the program manager trigger keys; each is added with
the build piece that adds the setting. The typed write a role makes, the
reviewed path below that carries a value to the committed file, and what drift
and doctor say about a value a role applied are not built. Until they are, the
development manager applies a value by a reviewed change to
`.yoyodyne/config.yaml`, made by a developer run admitted for it whose work
item grants that one file, and the change goes through the configured checks
and the independent reviewer like any other. A grant of that file never reaches
the `intake` section, as scheduled message intake says.

### The write a role makes

A role applies a value with one typed action that names the key, the new value,
the reason, and a digest of the value the role saw when it decided. Nothing is
written if the key is refused, if the value does not validate as configuration,
or if the effective configuration it would produce fails to load. The action is
recorded, with who made it and why, whether it lands or not, in the record the
harness already keeps of every typed write a role makes; this section adds no
store for it.

### How the value reaches the committed file

The value reaches the file the way a document of an automatically approved kind
does, as the [artifact contract](artifact-contract.md) describes, and through no
other path:

- **Prepared apart from the primary checkout.** The harness prepares the change
  in a separate copy of the repository, never in the operator's working tree.
- **Bound to what the role saw.** The change records the expected current value
  and the intended new one. When it is prepared, and again when it lands, the
  harness compares the file's current value with the expected one; if they
  differ, the change is refused and returned to the deciding role with both
  values, never merged over a newer edit.
- **Written safely.** The file is written through the shared safe-write
  primitive: written in full to a new file that refuses an occupied name,
  flushed, and renamed into place, with the directory flushed after, so no
  reader ever sees half of it.
- **Only the configuration file changes.** The run changes
  `.yoyodyne/config.yaml` and no other file. `.yoyodyne/config.lock` is never
  touched by a role's write. The baseline records what the template supplied,
  and section 4's rule is that it never records a value the project wrote; a
  value a role applied is the project's own. Left alone, the baseline still
  holds the template's value, so the comparison reads the applied value as
  yours, or as unchanged where the role adopted the template's value, which is
  what both should read as. Rejected: writing the applied value into the lock
  beside it, which an earlier revision of this section asked for, because the
  comparison would then read the role's value as the template's and report it
  unchanged, hiding the change from the drift report it exists for.
- **Reviewed like any change.** The harness opens a run that carries exactly that
  change and may change only that one file, with no developer rewriting it.
  The run is checked and independently reviewed and lands through the normal
  integration path. A run that does not land goes back to the deciding role with
  the findings, the failing check, or the conflicting paths.
- **An uncertain outcome is settled before any retry.** If the harness cannot
  tell whether a write or a landing happened, it reads the file as it now stands
  and compares it with the intended value before doing anything else. It
  retries only when the value is absent, and records success when the value is
  already there.

### What drift and doctor say about a value a role applied

A value applied by a role is the project's own, so drift reports it as yours,
and adds who applied it, when, and the change that carried it. `yoyo doctor`
lists the values roles applied in the last week with the same three facts. An
available improvement from the bundle is put to the development manager to
decide; it is not put to the operator.

**Where those facts are kept: in the commit that carries the value.** The
harness-owned commit the run makes for the write carries, below the lines every
run's commit already carries (`Run:`, `Branch:`, `Base:`), four more, one each:

- `Configuration key:` the key, written the way `yoyo config show --origins`
  writes it;
- `Applied by:` the role that decided it;
- `Write:` the identifier of the typed write;
- `Reason:` the write's reason on one line, cut at 200 bytes with the cut said.

Drift and doctor read the target branch's history of `.yoyodyne/config.yaml`,
newest first and at most the last 200 commits that changed it, and take the
newest commit carrying a `Configuration key:` line for each key. Who applied it
is that commit's `Applied by:` line; when is the date of the commit on the
target branch's first-parent line that brought it in; the change is that
commit, with its pull request where landing went through one. A value is
reported as applied by a role only while the file still holds the value that
commit wrote; once anyone has changed it since, it reads as yours with no
applier named. A key with no such commit in the window reads as yours with no
applier named, and nothing is guessed. Parsing these lines lives once, beside
the drift classification in `internal/config/drift.go`, and every surface
prints what it returns.

This is a reading of committed history, not a record of waiting work: it holds
nothing back and owes nothing, so the rule on new waiting records does not
reach it. Rejected: a record in the harness's state folder, because it lives on
one machine and tells a collaborator's checkout nothing, which is the reason
decision 2 below put the baseline in a committed file, and because it would be
one more store to keep and prune; entries in `.yoyodyne/config.lock`, for the
reason given above; and a note on the work item, because a write need not have
one and the tracker is not something drift reads.

### Narrowing the race check

A check's scope, such as the packages the race check covers through
`RACE_PACKAGES`, is a value the development manager may narrow by this path,
under these conditions and no others:

- Ordinary tests, formatting, vet, and the race check required on CI keep their
  full scope.
- A full check of the actual merge candidate runs before any narrowed check
  counts, and the coverage this repository needs on macOS is kept; tests on
  Linux and builds for macOS made on Linux do not stand in for running on macOS.
- A scope that is unset, unreadable, or ambiguous runs the full check.
- A scope set explicitly to nothing runs no race check, never tests the module
  root by accident, and is never reported as full coverage.
- The run record keeps the scope that was intended and the scope that ran apart,
  each bound to the configuration revision, so a narrowed check is never read as
  a full one.

The implementation needs a grant limited to the one scope key, and the reviewed
path above; it does not wait for the rest of this section to be built.

## What this design deliberately does not decide

- **A bundle registry, a resolver, or a fetch protocol.** Section 5 decides
  where a bundle from outside the executable may be used and what it may not
  do. How one is named, discovered, verified, or pinned belongs to the plugin
  contract, and deciding it here would be this document legislating for a
  design it is not.
- **Whether `yoyo init` should change what it writes.** It should not, on this
  design's evidence: ifd.35's trade holds, and the baseline file is additive.
- **Fleet configuration across several projects.** One repository at a time.
  Several projects sharing defaults is what a bundle is for; a fleet that also
  wants shared *state* is team mode's problem, not this one.

Projects that predate the baseline file were left open by earlier revisions of
this section, and are not open now. Such a project reports an unknown baseline
and keeps working, and it records one with `yoyo config baseline`, at the cost
section 4 states: every value that differs from the template then counts as
yours, including an improvement the project never took. Rebuilding a baseline
by matching the project's current values against a template is rejected, and no
command does it, because it would guess that a value matching the template was
never edited.

## Decided at ratification

The architect ratified this design with four decisions, recorded in
conversation (chat-11558d325e9a214ebfd00bb4a0012750, turn 24):

1. **"Ownership is materialization" is the right refusal.** An `owns` list is a
   second vocabulary for what the file already says by having a value in it,
   and this repository has paid for exactly one such duplication already. A
   written value is owned; an absent value is inherited; nothing new enters the
   schema resolution reads. Ratified as the design's spine.
2. **The committed lockfile is the right shape.** A baseline in the state
   directory is per-machine, tells a collaborator nothing, and drifts per
   checkout. The property that makes it safe is kept verbatim: **nothing in the
   load path reads it.** What the file says is what runs; the lock only makes
   the three-way comparison possible. Committed, generated, decides nothing.
3. **"Materialization source, never a load-time layer" is the right boundary,
   and the plugin contract inherits it rather than re-deciding it.**
   Third-party content reaching the harness through a diff the operator reads
   is a categorically different risk from content consulted at load, and no
   plugin design gets to reopen that; yoyodyne-ifd.32's contract cites this
   design instead of arguing with it.
4. **Drift is a read-model derivation from the start.** "Is this project
   current" is a domain derivation that at least three surfaces will show;
   `surfaces-project-one-read-model` rules out a CLI-local computation.

## How much the drift report says

This section replaces a question earlier revisions left with the operator, which
held back the conversational surfacing of drift. It is decided here, because
how loudly a report speaks is a design choice and not a change to what the goals
admit. The drift report says nothing when nothing changed, and speaks only on
commands already being run and in the development manager's conversation. An
available improvement goes to the development manager to decide under section 6;
it is never put to the operator as a question. A conflicting value is reported
to the development manager until settled. Nothing about drift waits on an
operator's answer.
