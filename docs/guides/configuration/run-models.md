---
id: run-models
kind: guide
title: 'The models a run is given: slot endpoints, the developer''s, the reviewer''s and the conflict model, and the reading helper'
covers:
    - internal/config
    - internal/orchestrator
    - internal/developerslot
    - internal/backend
checked_at: a1689268b2dcb69be2709686a95de185418e7cf0
built: built
parent: runs
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-16T02:52:53.441831Z
    reason: 'Merging the designs into one per subject (yoyodyne-lssw.3): the guide''s one link to the old design on approved changes that no longer merge now points at section 4.5 of the merged merge queue design, which states the same rule, so the old design can be retired. Only the opening line of this section changes; the rest is copied from main at 1fbae24bb3.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-16T02:52:53.441831Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6200, for document-6200.1 under the automatic approval policy
---
# The models a run is given: slot endpoints, the developer's, the reviewer's and the conflict model, and the reading helper

Part of: overview > configuration > runs

This guide is for an operator choosing, in `.yoyodyne/config.yaml`, which
provider, account and model each run is given. It answers how a developer slot
names the provider endpoints its runs use and what a run and a review do when
one cannot serve, how an item's labels choose the developer's model, how a
developer can start on a cheaper model, which model reviews each kind of
change, which model resolves a small first merge conflict, and how the reading
helper answers a role's question about the repository. [Scheduling ready
work](scheduling.md) says how many runs start and which slot takes which item;
[configuring each agent's model version and effort](agent-models.md) says how
one agent's model is pinned and how hard it is asked to think.

## Developer slot endpoints

A developer slot may name an ordered pair of endpoints under
`execution.developer_slots[].routing`: a primary the slot's runs start on, and
one alternate they move to when the primary reaches its usage limit. Developer
runs use it, as [below](#what-a-developer-run-does-with-its-slots-pair); the
reviewer has a pair of its own, which reviews use as
[below](#what-a-review-does-with-the-reviewers-pair), and the four-slot mapping
in the design is a configuration somebody has to apply. Accepting or printing a
pair does not mean a run has used it: the run's own record says what it used.

```yaml
execution:
  max_concurrent_developers: 2
  developer_slots:
    - number: 1
      prefer: [reliability]
      routing:
        enabled: true
        primary: {provider: codex, model: gpt-6.1-sol, account: codex-account}
        alternate: {provider: claude-code, model: opus, account: default}
    - number: 2
      routing:
        enabled: true
        primary: {provider: claude-code, model: opus, account: default}
        alternate: {provider: codex, model: gpt-6.1-sol, account: codex-account}
accounts:
  default:
    provider: claude-code
  codex-account:
    provider: codex
agents:
  developer:
    instances: 2
```

The list still names slots in order. An optional `number` must equal the entry's
one-based position and fit within `max_concurrent_developers`; duplicates, zero,
negative numbers and reordered numbers are refused. Unlisted slots retain their
existing defaults. `prefer` continues to choose work and does not choose an
endpoint.

An explicit `routing` pair takes precedence over shared developer defaults and
`execution.developer_models` label rules. Without a pair, the first matching
label rule still wins, followed by the shared developer model. Both `primary`
and `alternate` blocks are required. The primary inherits omitted provider,
model, account, model version and effort from the developer agent. An explicit
model clears an inherited version pin; `model_version` may supply its own pin.
The alternate must name a model, inherits provider and account from the resolved
primary, and inherits effort from the developer agent rather than from the
primary's override. It may also name its own `model_version` or `effort`.

`enabled` controls fallback and defaults to false. A disabled pair still selects
its primary, retains its alternate, and validates both. A same-provider alternate
with a different supported model is allowed. Identical resolved endpoints,
unknown providers or accounts, incompatible authentication, unsupported roles
or access, and incompatible model versions or effort are refused. Validation
collects the invalid fields rather than reverting to shared defaults. Capacity
and credential availability are checked at launch, not by this resolver.

The reviewer uses its own `agents.<reviewer>.backend`, `model`, `account`,
`model_version` and `effort`, plus its own `failover` block for the alternate.
It never inherits the developer slot pair or label models. `failover.effort` is
accepted only for developer and reviewer run endpoint resolution. The alternate
retains the existing `enabled`, `provider`, `model` and `account` keys and also accepts
`effort`. For these run endpoint pairs, inherited effort is validated separately
on each endpoint; an explicit `effort: ""` passes no effort, so that endpoint's
provider uses its own default level (for Codex, its built-in level for the
model, since no run reads the account's Codex configuration; for Claude Code,
its own resolution).
An incompatible inherited level is refused rather than silently dropped, and a
reviewer alternate must support the reviewer's read-only access. Disabled
reviewer alternates are validated too.

`yoyo config show --effective --origins` prints the configured pairs and their
source layer. The run endpoint resolvers additionally return the selected
provider, adapter version, model, account alias, effective effort, field origins
and configuration revision for later persistence. They do not read authentication
files or include the path of any provider's home directory. The configuration reload API loads and
validates a complete replacement before accepting it; rejection returns an error
and preserves the last valid configuration and any previously resolved selection.
The caller serializes reload and records the error. A watching session reads
the configuration again at every pull, so a run it starts pins its pair from
the configuration that pull read, and nothing a later pull or reload reads
changes a pair a run has already pinned.

### What a developer run does with its slot's pair

Only a slot with a `routing` pair is affected. In a project that names one for
any slot, every run records the slot it occupies; a run in a slot without a
pair records nothing more and runs exactly as it would in a project with none.

- **The pair is pinned when the run starts.** Before the run claims its work
  item, its record takes the slot, both endpoints with the configuration key
  each field came from, whether fallback is on, and the configuration's
  revision. The run starts on the primary. A repair, a reissue after a wait, a
  restart, and a later configuration change all read the pair off that record,
  so editing the slot's pair or its label rules reaches new runs and never one
  already going. A run the scheduler pulls into the slot is refused before it
  claims anything if the primary's provider is not installed or not logged in,
  as a run with no pair is for the developer's.
- **Every invocation is an attempt under a logical operation.** The first
  attempt at the item is one operation, and each repair answering a recorded
  failure is another. A reissue after a wait, a relaunch after a dropped
  connection, and a restart stay in the same operation. Each provider launch is
  a separately recorded attempt, written into the run's record before the
  provider can begin work, so a harness that dies at any point leaves a record
  it can recover from without starting a second provider beside the first.
  After a restart the harness first settles the last attempt: one that never
  began is launched again under its own identity, one that stopped without a
  result is recorded as interrupted, and one still running is ended, with
  everything it started, and then recorded as interrupted. Such an attempt was
  launched by a process that no longer holds the run, so nothing is reading it
  and its result can never be collected; what it changed in the worktree and
  its provider session are kept, and the run's events say it was ended. One
  that still cannot be shown to have stopped, such as a process the harness
  may not signal or one on another machine, is waited for, for up to two
  minutes, after which the run stops as `earlier-attempt-running`, its work
  kept, rather than launching beside it; where the attempt left running was an
  earlier round's, the stop gives back what that round was charged, so a
  decided repair that could not start spends none of its grant. A run whose harness was
  killed partway through a launch is taken up again by `yoyo run <item>`, or
  by a watching `yoyo work` session once the development manager decides to
  continue it. Whichever takes it up does this settling before anything else,
  then carries the same operation on, on the endpoint it was on, with nothing
  spent or given back and no second switch. `yoyo reconcile` reaching such a
  run first settles it as it settles any run whose process died: it keeps the
  change and the run's files, records the stop, and lists the run for the
  development manager, launching nothing and changing no attempt, switch or
  allowance. A watch session the supervisor had to kill is different: the
  supervisor records a stop on each of its runs at a developer step, these
  included, and the session that comes back continues them.
- **One switch per operation, for a usage limit only.** When the provider
  refuses the primary for its usage limit, the operation moves to the alternate
  at once, without waiting the limit out, provided `enabled` is true. Where the
  primary is already known to have reached its limit — a refusal recorded
  against that account and model that has not reset and that no served
  invocation has lifted since — the alternate serves the operation's first
  attempt, and no attempt is recorded on the primary. A login nobody has
  renewed, a provider nobody can reach, an overloaded server, a dropped
  connection, a failing check, and a reviewer's finding are answered exactly as
  on a run with no pair, and never move an operation. A same-provider alternate
  on another model switches the same way.
- **The alternate is checked before it is used.** It must still be a provider
  allowed to serve the developer, on an account the configuration declares,
  installed, logged in, and not itself known to be limited. One that fails a
  check leaves the operation on its primary, waiting the limit out as a run
  with no pair does, with the reason recorded on the operation; the switch is
  not spent, and the alternate is checked again before the next attempt.
- **Once moved, the operation stays.** Every reissue, wait, and restart of that
  operation stays on the alternate, and an alternate that is limited too is
  waited out where it is. The next operation — the next repair — starts on the
  primary again with a switch of its own. A switch spends no repair attempt and
  no relaunch, and resets neither; the usage-limit wait budget and the
  relaunch budget cover the operation across both endpoints.
- **A new endpoint starts a new session.** An attempt on the same provider,
  account and model as the run's last one resumes its session. An attempt on
  any other endpoint — the other provider, another account, or another model of
  the same provider — is given a new session and told what the run recorded:
  the run and its branch, the files the change touched, the developer's last
  summary, and the work item's context; the failure a repair answers is in its
  prompt as always. The change itself is in the worktree, committed on the
  run's branch. No session identifier or credential passes from one endpoint
  to another.

The run's record holds the pinned pair, each operation, each attempt's
endpoint, whether its process was confirmed stopped, how it ended, and which of
the run's logged events carry the usage its provider reported; the switch records what
triggered it and the attempt it came from. The model the provider reports
actually serving is in the run's event log and spend log as before, and
[seeing which endpoint served a run](#seeing-which-endpoint-served-a-run) says
how to read all of it.

### What a review does with the reviewer's pair

When `agents.<reviewer>.failover` is enabled, reviews use the reviewer agent's
own endpoint pair: the agent's own provider, account and model first, and the
`failover` endpoint as the alternate. The developer's slot, labels and account
never choose it, and the review runs under the account of the endpoint it is
made on. A review of a run's change, and a review of a merge queue candidate,
each move to the alternate once, and only when the provider refuses the review
for a usage limit or the first endpoint is already known to be limited. The
alternate is used only if it can serve the reviewer with read-only access, is
installed and logged in, and is not itself known to be limited. Otherwise the
review waits on the first endpoint, and the reason is recorded. Once moved, the
review stays on the alternate for its retries and waits. The alternate starts a
session of its own and is never given the developer's session. A reply that is
cut off, late, or for another change is not a verdict. The run's record shows
the pair, each attempt's endpoint and how it ended; for a merge queue candidate,
the candidate's record and its review show the endpoint that served it. A
project without `failover` enabled on the reviewer is reviewed as before.

A run whose change no developer made, such as one that publishes a document,
does not use the pair: its review is made on the reviewer's own provider, on the
model [its kind of change](#the-reviewers-model-by-kind-of-change) names, and
waits out a usage limit there. The merge queue's review of the same change does
use the pair.

### Seeing which endpoint served a run

`yoyo status <item>` prints, under each of the item's runs, the lines the
dashboard's card on the item shows under its run; `--json` carries the same
facts under each run's `routing`, and `/api/items/<item>` under `run.routing`.
A listing of every run leaves them out, because it would read every run's
event log again.

```text
  routing: developer slot 2
    developer pinned to claude-code model opus on account default, alternate codex model gpt-6.1-sol on account codex-account, from configuration cfg-0123abcd
      configured now, for new runs only: codex model gpt-6.1-sol on account codex-account, alternate claude-code model opus on account default
    develop op-… on its alternate, completed at <date> 09:40 PST, $3.00 reported; …; no cost reported for 1 turn
      switched from its primary to its alternate after attempt att-… reached a usage limit: the provider reported the plan's usage limit
      attempt att-… on the primary: asked for claude-code model opus on account default; served on claude-code, the provider reporting model claude-opus-4 where opus was asked for; ended usage_limit; $3.00
      attempt att-… on the alternate: asked for codex model gpt-6.1-sol on account codex-account; served on codex, the provider named no model; ended served; token usage not reported; no cost reported for 1 turn
```

- **Pinned, and configured now.** The `pinned to` line is the pair the run
  recorded when it started, with the configuration revision it came from. The
  `configured now` line under it is what the configuration gives that slot or
  the reviewer today, resolved when the lines are read. It is a published
  setting: it changes what new runs are pinned to and says nothing about what
  any run used. Where it reads `the same pair`, nothing has changed since the
  run was pinned.
- **Asked for, and served.** Each attempt says the endpoint it was launched on
  and, where its provider reported one, the model that served it. Claude Code
  reports the model; Codex does not, so a Codex attempt says the provider named
  no model rather than repeating the one asked for. A reported name other than
  the one configured, such as a full model name for an alias, is shown beside
  it and not corrected.
- **Switches and waits.** A switch says which attempt reached the limit, or
  that the primary was skipped before any invocation because it was known to
  be limited; a skipped primary has no attempt and cost nothing. An operation
  waiting on an endpoint says which, since when, and the reset the provider
  named or the next time it is checked, in this machine's local time with the
  zone named.
- **What each attempt cost.** Each attempt is charged what its provider
  reported for the invocations it made, by the rule that prices the whole run:
  a resumed session's running total is charged by what it moved, a second
  terminal to one invocation is added to it, and a usage report recorded twice
  or arriving after the attempt ended is counted once, on the attempt that made
  it. The attempts, with any invocations no attempt names, add up to the run's
  price. A provider that reported no cost is said as such and never as $0; an
  attempt with no usage report, or whose event log is gone, is unknown; and an
  operation that includes one is shown as at least its known total.
- **Runs from before routing.** A run recorded before its routing was kept
  says its routing is unknown, and today's configuration is never used to fill
  it in. A run whose routing was recorded after it began says so, and what it
  spent before then is unknown.

None of these lines carries a session identifier, a process, a machine name,
or a credential; an account is named by its alias in the configuration.

Whether a pair has been adopted is read from these lines, not from the
configuration: a pair is in use once a run's `pinned to` line names it and an
attempt under it was served, and fallback has been seen to work once a run
shows a switch whose alternate was served. A pair accepted by
`yoyo config validate`, or printed by `yoyo config show`, has only been
published.

These new keys require a compatible build: `execution.developer_slots[].number`,
`execution.developer_slots[].routing` and its endpoint fields, and
`agents.*.failover.effort`. Restart running parts on that build before adding them
to a project's file. `yoyo config validate` and `yoyo doctor` name running parts
whose recorded schema cannot read the keys.

## A developer model chosen by the item's label

The slot preference above says which work a seat pulls first. This says what
that work costs to do. **Model spend follows the work rather than the role**: a
documentation item and a change to the scheduler are both developer runs, and
only one of them needs the developer's own model. For slots without an explicit
[endpoint pair](#developer-slot-endpoints), `execution.developer_models`
is how a project says so — the tracker's own labels, the ones
[a slot prefers](scheduling.md#a-developer-slot-that-prefers-a-label), mapped to the model a
run over such an item asks for:

```yaml
execution:
  developer_models:
    - label: docs
      model: sonnet
    - label: config
      model: sonnet
    - label: tests
      model: sonnet
```

With that block, a run over an item labelled `docs` asks for `sonnet`, and an
item carrying none of the three labels asks for the developer agent's own
`model` exactly as every run did before the mapping existed. It is the
operator's direction, taken off a seven-day reading in which
developer runs on Opus were 64% of $1,431: the largest spend line is developer
runs that do not all need the developer's model, and the label already says
which do. The block is the operator's to paste into the project's own
configuration by hand, because `.yoyodyne/` is a
[protected path](protected-paths-and-proposals.md#protected-paths-in-a-developers-change) no run may write, so
a project whose file does not yet carry it runs every item on the developer's
configured model.

**One label per entry, and the order is the answer.** An item can carry two
labels the mapping names, and what it takes is **the first entry in the
mapping's own order** — the file's order, not the item's — so moving an entry
up the list is how a project says which of two labels wins. That is why an
entry names one label rather than a list: an entry preferring several would
make "the first match" a question about which of *that entry's* labels matched
first, which the file does not answer.

**It is read once, when the run starts, and written onto the run.** The labels
it is read against are the ones the item carried when it was pulled, which the
run already records; the model it chose and **why it chose that one** are
recorded beside them. Every developer invocation the run goes on to make — the
first attempt, each repair, and anything a later process resumes — reads the
model back off that record rather than resolving the mapping again, for the
reason [the account](agents.md#pooling-work-across-several-accounts) is read back: a run
that resolved it per invocation would move mid-flight the first time the file
was edited under it. The reason is recorded for an unmapped item too, because
an item nothing mapped and a mapping nobody read are two accounts of one model
and only the record tells them apart.

`yoyo status` names the model each running run is on as it always did, and the
[cost log](agents.md#provider-accounts) records it per invocation, so what a kind of work
costs is read off the same surfaces as before — a mapped run simply says
`sonnet` where it used to say `opus`.

**The reviewer's model is not reachable from here.** There is no key in this
block that could name it, deliberately: which tools a reviewer may use is a safety
property rather than a spend decision, and a reviewer's model follows the kind
of change it reviews rather than the labels on an item. That has a setting of
its own, [`reviewer_models`](#the-reviewers-model-by-kind-of-change), which
never lets a review of code be made below the stronger model. The
[account pool and the failover rules](recovery.md#serving-a-turn-from-a-permitted-alternate-model)
apply to a mapped run unchanged, and so does everything else — a run on a
mapped model is claimed, developed, checked, reviewed, and promoted exactly as
any run is, under the same contract and the same authority table. Configuration
selects the model and never widens what a role may do.

**What the file refuses.** A label the tracker would not carry — anything but
one identifier-shaped word, the same rule a slot's preference is held to. A
`model` that cannot name a model, held to the rule every other configured
selector is. And a label mapped twice, because the first match in the order is
what an item takes, so a second entry for one label is a mapping the operator
believes is active and that nothing will ever reach. All three are refused when
the configuration loads, before anything is claimed.

## Developers that start on the cheaper model

[Reducing what the factory costs](../../designs/reducing-what-the-factory-costs.md),
sections 4 and 8. Three settings, all off or at their defaults for a project
that states nothing, and all the development manager's to set:

```yaml
execution:
  # Which of each provider's models is the stronger, the cheaper and the
  # lightest. Claude Code's are named by default (opus, sonnet, haiku); Codex
  # and any provider a project declares name none until the project does.
  model_kinds:
    codex:
      stronger: gpt-5
      cheaper: gpt-5-mini
  developer_cheaper_first:
    enabled: true          # default false
    labels: [docs, tests]  # optional: only items carrying one of these
    priorities: [2, 3, 4]  # optional, each 1 to 4; default all four
    trial_runs: 40         # optional, 40 to 1000; default 40
  # Added to the four fixed labels: security, migration, concurrency and
  # public-interface. The list adds and never removes.
  high_risk_labels: [billing]
```

**What it does.** With `developer_cheaper_first` on, a developer run over an
eligible item starts on its provider's cheaper model. At its first failed
review or failed checks it moves once to the stronger model, before the repair
attempt that answers the failure, and keeps the stronger for every attempt
after. That is so however the repair starts: in the run's own repair loop, in
a repair the development manager decides after the merge queue hands the
change back, or in a round answering changes a person asked for on its pull
request. The run records the move: when, from which model to which, why, and
what the run had spent when it moved. It also records which model each of its
developer attempts asked for. A run whose stronger model is the only one it
ever used never moves.

**Which items are eligible.** A priority 0 item never is, and neither is an
item carrying any high risk label, whatever the file says: those two rules are
held in code. Beyond them, an item is eligible when its priority is one
`priorities` names and, where `labels` names any, it carries one of them. An
item `execution.developer_models` maps to a model keeps that model, a run on a
slot with an [endpoint pair](#developer-slot-endpoints) keeps the endpoint's
model, and a run on a provider naming no cheaper model keeps its configured
model. Whether an item was eligible and why is written on the run.

**The trial.** Eligible runs alternate: the first starts cheaper, the second
stronger, and so on, so the two halves can be compared on the same kind of
work. The comparison gives, for each half, the runs, the changes merged, the
cost per merged change, how often the first review approved, the repair
rounds, how many runs moved up, and the defects found after landing. It is one
reading of the run records, and it reaches three places: every pass of the
development manager opens with it while the setting is on or any run took
part, a pass may ask the read model for it by the query `model-trial`, and a
person reads it with `yoyo model-trial`.

A defect traced to a run's change after it landed is recorded on that run. The
development manager records it from her own conversation, with a block naming
the run and what the defect is (`run.record-landed-defect`, held by her role
alone); a person records it with
`yoyo model-trial defect <run-id> --note "<what it is>"`. Both write the same
record and are refused the same way: a run outside the trial, a run whose
change never landed, and a note that says nothing. On a run that started
cheaper, the record stops the trial at once, and every eligible run after it
starts on the developer's configured model for as long as the setting stays
on. The trial counts at least `trial_runs` runs before its comparison is due;
keeping the setting on afterwards, or turning it off, is the development
manager's decision on that comparison.

**What the file refuses at load.** A provider in `model_kinds` that is neither
`claude-code`, `codex`, nor one the project declares; a model name that cannot
name a model; priority 0, a priority outside 1 to 4, or one named twice; a
`trial_runs` outside 40 to 1000; a label the tracker would not carry or one
named twice; an eligible label that is also a high risk label; and
`developer_cheaper_first` turned on while a developer agent's provider names
no cheaper model.

These are new keys: a part of the product still running a build from before
them refuses a file that carries them until it moves onto a newer build.

## The reviewer's model by kind of change

[Reducing what the factory costs](../../designs/reducing-what-the-factory-costs.md),
sections 5 and 8. The development manager's to set:

```yaml
execution:
  reviewer_models:
    documents: stronger   # stronger (the default) or cheaper
    code: stronger        # stronger only, which is the default
    compare_documents: false  # default false; see the trial below
    shadow_merge_queue: cheaper  # cheaper or lightest; default not set (off)
```

**What it does.** A run that publishes a document is reviewed on the model
kind `documents` names; every other run, which is a change to code, is
reviewed on the kind `code` names. The same applies when a change is reviewed
again in the merge queue. The stronger kind is the reviewer agent's own
configured model, so a project that states nothing reviews exactly as before.
The cheaper kind is what [`model_kinds`](#developers-that-start-on-the-cheaper-model)
names for the reviewer's provider: `sonnet` on Claude Code by default. A review
made on a reviewer [endpoint pair](#what-a-review-does-with-the-reviewers-pair) keeps the
endpoint's model. The model a review ran on is recorded on the run, as it
always was.

Only the model changes. The reviewer is still the reviewer role, under its own
contract and persona, and never the role that wrote the change.

**What the file refuses at load.** `code` set to anything but `stronger`,
because a review of code is never made below the stronger model; `documents`
set to anything but `stronger` or `cheaper`, because nothing has compared the
lightest model with the stronger reviewer; and `documents: cheaper` while a
reviewer agent's provider names no cheaper model.

**Before this repository turns it on.** The design moves document reviews to
the cheaper model only after at least 30 document publications have been
reviewed on both models and the cheaper reviewer refused what the stronger
refused. Until then this repository keeps both kinds on the stronger model,
and the comparison is made with `compare_documents`.

**The trial: `compare_documents`.** With it on, every review of a document
publication that reaches a verdict is made once more on the cheaper model
that `model_kinds` names for the reviewer's provider, over the same change and
the same evidence. The second review is the same reviewer role, under its own
contract and persona, in a session of its own; it is never the role that
wrote the document. Its verdict is recorded on the run beside the review that
decided, and nothing reads it to decide anything: whether the publication
lands is the stronger reviewer's verdict alone, and a second review that fails
is recorded as reaching no verdict without stopping the run. What it costs is
recorded in the cost log against the run and its item as a review, on a line
marked as a comparison. It is not counted as one of the run's review rounds, and
[what the spend accomplished](../reporting/what-the-work-cost.md#what-the-spend-accomplished) does not
count it as a review. It is in the run's price, which `yoyo cost` reads, as
review spend. It is not made while you have paused the harness, or once a stop
of the run was requested: it is skipped, recorded as reaching no verdict with
that reason, and the run goes on with the verdict it has. A review made on a reviewer
endpoint pair names its own model and is not compared, and a review in the
merge queue is not compared either.

`yoyo model-trial reviews` lists each publication reviewed both ways: both
verdicts, whether they agree, how many pairs agree, and how many times the
cheaper reviewer approved what the stronger refused, against the 30
publications the design asks for. Setting `documents: cheaper` on those
figures is the development manager's decision.

The file refuses `compare_documents` on while `documents` is `cheaper`, which
leaves no stronger review to compare with, and while a reviewer agent's
provider names no cheaper model.

**The trial: `shadow_merge_queue`.** With it naming a model kind, every review
of a merge queue candidate is made twice at once: the review that counts, as
always, and a second, shadow review on the model that `model_kinds` names for
that kind and the reviewer's provider, which is `sonnet` for `cheaper` on
Claude Code. The shadow is the same reviewer role, on the same provider and
account as the counting review, over the same candidate and the same evidence,
in a session of its own. Its verdict, findings and the sessions it ran in are
recorded on the candidate's record beside the counting review, and nothing
reads them to decide anything: what the queue does with the candidate, land it,
send it back or hold it, is the counting review's verdict alone, and a shadow
that fails is recorded as reaching no verdict. What it costs is recorded in the
cost log against the run and its item as a review, on a line marked as a
comparison, so it is in the reviewer's spend and the run's, and
[what the spend accomplished](../reporting/what-the-work-cost.md#what-the-spend-accomplished) does not
count it as a review. A candidate gets at most one shadow verdict; a counting
review that ends with no verdict stops its shadow, and both are asked again
together. The queue waits for the slower of the two, which is usually the
counting review. A candidate whose files are identical to the approved head is
not reviewed again, so it has no shadow either, and a counting review already
made on the kind's model is not shadowed. The developer run's own review is
never shadowed.

`yoyo model-trial merge-queue` lists each shadowed candidate: both verdicts,
whether they agree on approve, repair or escalate, how many times the shadow
sent back a candidate the counting review approved and approved one it sent
back, and what each of the two reviews cost. Moving the merge queue's review
onto the cheaper model on those figures is the development manager's decision,
and so is switching the trial on and off.

The file refuses `shadow_merge_queue` set to anything but `cheaper` or
`lightest`, and set while a reviewer agent's provider names no model of that
kind.

`reviewer_models`, `reviewer_models.compare_documents` and
`reviewer_models.shadow_merge_queue` are new keys: a part of the product still
running a build from before them refuses a file that carries them until it
moves onto a newer build.

## The model a small first conflict is resolved on

[The merge queue design](../../designs/merge-queue-design.md), section 4.5, which holds what was decision 5 of the retired design on getting an approved change that no longer merges back onto main. The development manager's to set:

```yaml
execution:
  conflict_resolution_model: cheaper   # cheaper or stronger; default not set
```

**Not set**, which is the default, every attempt to bring an approved change
level with main asks for the model the run would have asked for anyway.

**Set**, it chooses the model for one attempt only: the run's first attempt at
a conflict on its approved change, whether the conflict was found as the run
landed its change or by the merge queue. It reaches that attempt only when all
of these hold, and the run's record says why it did or did not:

- the conflicts lie in at most 3 files and 200 conflicting lines, counted on
  either side; a conflict whose lines could not be counted is not reached;
- the item is not priority 0 and carries no high risk label (the four fixed
  ones and [`high_risk_labels`](#developers-that-start-on-the-cheaper-model));
- the run has not already moved to the stronger model after a failed review or
  failed checks. A run that moved stays on the stronger model for every
  attempt after, so it is never moved back.

A second or third attempt at a conflict is never reached and asks for the
run's own model. Nor is a run whose model was chosen for it: one
`execution.developer_models` maps to a model, one on a slot with an
[endpoint pair](#developer-slot-endpoints), and one recorded on another
provider. These bounds are held in code and no file reaches them.

The model asked for holds for that attempt alone. Once the resolved change has
been checked, the run asks for its own model again. Where the resolved change
fails its checks or its review, the run moves to the stronger model, as any
failed review or failed checks moves a run that
[started on the cheaper model](#developers-that-start-on-the-cheaper-model);
every other run is already on its own model, which is the stronger one unless
the developer agent is configured otherwise.

**`stronger`** asks for the stronger model the provider names in
`model_kinds`, or the developer agent's own model where it names none.

**`cheaper`, and its trial.** Eligible attempts alternate the cheaper and the
stronger model, cheaper first, for 20 attempts, so the two sides can be
compared on the same kind of conflict; after the 20th, each eligible attempt
asks for the cheaper model. `yoyo model-trial`, the read model's `model-trial`
query and every development manager pass show, for each side, the attempts,
the changes landed, the cost per landed change (what the side's runs cost,
divided by the changes they landed), how often the resolved change failed its
checks, how often its first review refused it, and the defects found after
landing. The first review is the run's own review of the resolved change
before it rejoins the merge queue, or, where it rejoins with none, the queue's
review of its candidate.

A defect traced to a resolution after its change landed is recorded with
`yoyo model-trial defect <run-id> --resolution --note "<what it is>"`, or by
the development manager with the block that records a defect after landing,
carrying `"resolution":true`. Where that resolution was made on the cheaper
model, the trial stops at once: every eligible attempt after it asks for the
run's own model, for as long as the setting stays. Keeping the setting once
the trial has its attempts, or removing it, is the development manager's
decision on those figures.

**What the file refuses at load.** Any value but `cheaper` or `stronger`,
because the lightest model has never been compared with the stronger on any
work, and `cheaper` while a developer agent's provider names no cheaper model.

`conflict_resolution_model` is a new key: a part of the product still running
a build from before it refuses a file that carries it until it moves onto a
newer build.

## The reading helper

[Reducing what the factory costs](../../designs/reducing-what-the-factory-costs.md),
sections 7 and 8. The Lead Product Manager, the architect and the program
manager may ask the reading helper one question about the repository, with
optional path prefixes, in a `yoyodyne-reading-helper` block. The harness runs
one session on the lightest model of the provider the asking role runs on
(`execution.model_kinds`), handed only the text files Git tracks at the commit
the turn reads at, under those prefixes. The session has no tools, so it cannot
write, reach the network, call an MCP tool, or open anything it was not handed.
Its answer comes back as paths, line ranges and a little text, each place
checked against the files it was handed, and it is labelled as untrusted and as
somewhere to look rather than proof: a role that rules on a passage reads that
passage itself first. What the session cost is a line in the cost log against
the asking role and its conversation, and it counts toward the message's own
spending limit.

```yaml
execution:
  repository_ask:
    time_limit: 5m       # default 5m; between 30s and 15m
    answer_bytes: 4096   # default 4096 (4 KiB); between 1024 and 8192
```

`time_limit` is how long the helper's session may run, and `answer_bytes` is
the most of its answer, places and text together, that reaches the asking role.
The development manager may set both. Which roles hold the helper is fixed in
the harness and no setting adds it to another role. A provider that names no
lightest model has the helper off, and a role that asks is told so. One message
may ask the helper twice.

**What the file refuses at load.** A `time_limit` or an `answer_bytes` outside
its range, including a negative one.

These are new keys: a part of the product still running a build from before
them refuses a file that carries them until it moves onto a newer build.
