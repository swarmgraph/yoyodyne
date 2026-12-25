---
id: agent-models
kind: guide
title: Configuring each agent's model version, effort, sub-agents, and what its provider session is given
covers:
    - internal/config
    - internal/backend
    - internal/modelfailover
checked_at: cb643b7468cdcbaae60a499aa27726559b9fbd41
built: built
parent: recovery
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-19T00:54:58.081938Z
    reason: 'Brings the sub-agent paragraph into line with configuration''s rule that configuration never grants a role authority: the setting only chooses whether a run uses sub-agents and on which model and effort, as internal/config/subagents.go states. Nothing else in the section changes.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-19T00:54:58.081938Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 27, for document-27.1 under the automatic approval policy
---
# Configuring each agent's model version, effort, sub-agents, and what its provider session is given

Part of: overview > configuration > recovery

This guide is for an operator choosing, in `.yoyodyne/config.yaml`, exactly
what each agent runs on. It answers how to pin an agent to one model version,
which effort level a model is asked to think at, how a developer hands work to
sub-agents on a cheaper model, and which skills, settings, memory and
instruction files a Codex or a Claude Code role is given. [Configuring provider
waits](recovery.md) says what happens when the provider refuses, including
serving a turn from a permitted alternate model.

## Pinning an agent to a model version

A model selector is a family alias by default — `opus`, `fable` — and an alias
floats: it follows the provider's current best for that family without anybody
editing a file, and the run evidence records the exact identifier the provider
reported serving. That is the right default and it stays the default.

What an alias cannot do is hold a version still. Comparing two weeks of work,
reproducing something a particular version did, or running a persona tuned
against one release all need the selector to stop moving, and the alias's whole
virtue is that it does not. So an agent may name a version as well, in the same
block as the model, the account, the persona binding, and the failover
alternate:

```yaml
agents:
  architect:
    role: architect
    model: opus
    model_version: claude-opus-5-20260401
```

`model_version` is absent for every agent that does not write it, and an agent
without one behaves exactly as it did before this existed. Naming it is the whole
of the switch — there is no `enabled` beside it, because unlike failover there is
no judgement worth keeping while it is off. Stating it empty in a later layer
removes an inherited pin and puts the alias back to floating. A version that is
the alias itself is refused: it pins nothing, and the thing it would fall back to
is itself. So is one that is also the agent's `failover.model` — the model a turn
moves to when a family has no capacity is not the version that family was pinned
to.

**The pin is a preference, not a requirement.** Versions get retired, and an
agent whose pin the provider has stopped serving would simply stop taking turns —
the same stall failover exists to prevent, reached from the other direction. So:

- The pinned version is asked for. If the provider serves it, that is the whole
  of it: one invocation, and nothing is recorded or said.
- If the provider answers that it has not got that model, the same invocation is
  made once more under `model` — the family alias, which is by definition the
  family's latest — and the answer that comes back is the answer. There is no
  table here mapping versions to families, and nothing to keep up to date when a
  family gains one. A refusal that is *not* the provider lacking the model is
  handled where it belongs rather than here: no capacity goes to `failover.model`
  if the agent named one, and anything else fails the turn under the version that
  asked, as it would have under the alias.
- Each attempt is priced against the model that attempt actually asked for.
- The fallback is recorded in the same per-product usage-limit log a failover
  substitution is, carrying the version that was refused, the model that served,
  and `substitution: availability` — so one record answers "which model served
  this turn, and why" whichever mechanism chose it. The conversation's own record
  and `yoyo chat` say which model served.
- While that stands, the next turn goes straight to the alias rather than paying
  a refused invocation to be told the same thing again. It stands for
  `execution.usage_limit_unknown_reset_pause` and no longer: a provider that has
  not got a model quotes no deadline for getting one, so the pin is asked for
  again at the top of each interval. A version that was skipped once and then
  forever would be an alias the operator believes is a pin.
- The fallback reaches the operator's channel as a note, said once per interval
  rather than once per turn, exactly as a capacity substitution is. A pin
  silently not being honored is the one outcome that would make the evidence
  false.

**Pinning an agent never costs it failover.** The pinned version is asked for
through the same path the family alias would have been, so which mechanism
answers a refusal is decided by the refusal rather than by an order fixed in
advance:

- The provider having no capacity for the pinned version is failover's, and
  `failover.model` answers it — exactly as it would have had nothing been pinned.
  Falling back to `model` there would buy nothing, because the alias floats over
  the same family and is therefore inside the same window. The closed window is
  recorded against the pinned selector, so the next turn inside it goes straight
  to the alternate.
- The provider not having the pinned version is the fallback's, and `model`
  answers it. That attempt is then subject to failover in its turn, so a version
  the provider has retired during a capacity outage still reaches the alternate.

Each hop records itself, because one entry naming both would name a model that
refused a turn nobody asked it.

A pin covers the same invocations failover does: the turns an agent takes as
itself, its conversation and the rounds where another role asks it something. A
run's invocations are not among them, and neither of them asks for the pin: the
reviewer's asks for the reviewer agent's `model`, and the developer's asks for
whichever selector the item's own labels chose under
[`execution.developer_models`](run-models.md#a-developer-model-chosen-by-the-items-label) —
which is the developer agent's `model` for an item that mapping names no label
of, and the mapped one otherwise. `yoyo agent list` says so for every pinned
agent rather than leaving it to be assumed. A recurring task's pass is the
agent's own turn and carries the pin, unless the task
[names another model](recurring-tasks.md#a-tasks-own-model), which carries none.
## An agent's effort level

`effort` sits beside `model` in an agent's block and says how hard the agent's
provider is asked to think on every invocation of that agent: its developer or
reviewer invocations in a run, its conversation turns, the rounds where another
role asks it something, its side threads, and its recurring and program manager
passes. Claude Code accepts `low`, `medium`, `high`, `xhigh`, and `max` — its own
`--effort` flag, which the harness passes — and anything else is refused when the
file loads, naming those five.

The template `yoyo init` writes states `effort: medium` for every agent. That is
not a preference: it is Claude Code's own default for the model `opus` serves
today, Opus 5.5, which its model configuration documentation gives as `medium`
(every other model that takes an effort level defaults to `high`). Writing it
down pins the level where it was, so it does not move when the alias does, and
makes it something a record can say. A later change of level is an edit to this
key.

The key is optional. A Claude Code agent without one passes no level, and Claude Code
resolves its own from the environment, the machine's settings, or the model's
default — which is how every agent ran before the key existed and how a project
whose file predates it still runs. Stating it empty in a later layer removes an
inherited level. A project generated before the template carried it hears of
it from [`yoyo config drift`](setup.md#extending-a-built-in-bundle) as an available
value.

**The level belongs to the agent, not the model.** A model
[`execution.developer_models`](run-models.md#a-developer-model-chosen-by-the-items-label)
maps an item to, a model a [recurring task](recurring-tasks.md#a-tasks-own-model) names, a pinned
version's fallback to its alias, and a
[failover alternate](recovery.md#serving-a-turn-from-a-permitted-alternate-model) all serve
the turn at the agent's level. The [run endpoint pair resolver](run-models.md#developer-slot-endpoints)
also accepts an explicit alternate effort and refuses incompatible inherited
levels. For existing conversation failover, the one exception is a failover that crosses onto
a provider that does not accept the agent's level: that turn is asked with none, and its record
says none was asked rather than the level configured, so the failover still
saves the turn.

**Codex receives a level only when the agent sets one.** On fresh and resumed
invocations, including developer, reviewer, conversation, and recurring turns, the adapter
passes `--config 'model_reasoning_effort="high"'` for `effort: high`, before
`resume` when resuming. Omitting `effort` or setting it empty passes no effort
override. No Codex role reads the account's own Codex configuration (see
[skills and instruction files a Codex role is given](#skills-and-instruction-files-a-codex-role-is-given)),
so an agent with no `effort` runs at Codex's built-in level for its model, not
the level in the account's `~/.codex/config.toml`. To run such an agent higher, set
`effort` on it in the project configuration.
The catalog below lists model defaults as reference values, not overrides Yoyo
passes when effort is omitted:

| Codex model | Accepted levels | Default |
| --- | --- | --- |
| `gpt-6-astra`, `gpt-6.1-sol`, `gpt-5.6-sol`, `gpt-daybreak-blue-latest` | `low`, `medium`, `high`, `xhigh`, `max`, `ultra` | `low` |
| `gpt-6-sol`, `gpt-5.6-terra`, `gpt-daybreak-red-latest` | `low`, `medium`, `high`, `xhigh`, `max`, `ultra` | `medium` |
| `gpt-6-luna`, `gpt-5.6-luna`, `codex-auto-review` | `low`, `medium`, `high`, `xhigh`, `max` | `medium` |
| `gpt-5.5` | `low`, `medium`, `high`, `xhigh` | `medium` |

Established against **codex-cli 0.159.2**: `codex exec --help` and
`codex exec resume --help` establish the config override and its placement;
`codex debug models --bundled` supplies these levels and defaults without a
provider call. Local validation in an isolated `CODEX_HOME` shows that
`model_reasoning_effort` takes a string (an integer is refused). That CLI accepts
unadvertised strings locally too, so parsing alone cannot establish model
support. Yoyo validates against the recorded bundled catalog in
`internal/backend/testdata/codex-cli-0.159.2-effort.json`: an unsupported level is
refused at configuration load with accepted values named. An unlisted selector,
including an unverified exact model version, is refused because this build has
no established levels or default for it. The same check covers Codex models in
failover, developer mappings, and recurring tasks. A provider a project
[declares](../providers/provider-plugins.md) inherits its adapter's effort policy.

For the technical-health program manager, configure `backend: codex`,
`model: gpt-6-astra`, `effort: high`, with failover disabled and no model-version
fallback. Deploy a build carrying this support before activating that live
configuration; activation and the first-pass proof belong to delivering the
technical-health program manager. This change adds no
configuration key: it extends the existing `agents.*.effort` key.

**Every record says what was asked.** A run records the developer's level at
reservation — read back by every attempt, as its account and model are, so an
edit to the key reaches the next run and never one already in flight — and
the reviewer's with its verdict; both appear in the item's notes beside the
models. A conversation records the level of its last turn, an exchange round and
a side thread record theirs, a recurring or program manager pass records its
pass's, and a branch review records its reviewer's. Every line in the cost log
carries the level its invocation asked for, so each turn is pinned to one even
where the conversation's own record has moved on. An absent requested level
means no override was asked for. Codex records carry
`effort_description`, with `provider_*` and `review_*` names on run records,
to distinguish `high, from the agent` from `high, from the Codex configuration`
when the stream reports the latter level, or `not reported, from the Codex
configuration` when it does not. `yoyo config show` prints the key beside the
model, `yoyo agent list`
says `model opus at medium effort`, `yoyo status` says it beside the model on
the line of each running run and each conversation in flight — `developing, on
claude-opus-5 at medium effort` — and carries it under `--json`, and the
dashboard shows it beside the model on a run's card. Records keep the
provider-reported level separately as `resolved_effort` and `effort_reported`,
with corresponding `provider_*` and `review_*` fields on run records. A stream
that reports no effort records `effort_reported: false`: the served effort was
not reported, and the requested level is never copied into it. The current
Codex `exec --json` stream normally omits effort; a `session_configured` event
that includes `reasoning_effort` records that value. Every invocation's cost
line preserves both facts, even when a later turn replaces the conversation's
record. Sweep evidence uses the effort actually requested by the serving turn,
rather than re-reading the configuration after a provider substitution. Run
notes, status lines, and dashboard cards use the Codex effort description,
including its source and an unreported level. Claude Code lines whose record
names no level read as they did before the key existed.
## Developer sub-agents on a cheaper model

A developer run can plan on its own model and hand bounded pieces of coding to
sub-agents on a cheaper one, through the provider's own sub-agent tool. The
developer session stays the one invocation the harness launched and stays
accountable for the change: it reads what its sub-agents did and verifies it
before handing the change over. The design is
[developer sub-agents](../../designs/developer-sub-agents.md).

**A run with sub-agents on is told how to use them.** Every developer
invocation given sub-agents is also given a built-in instruction, after the
developer persona. The harness chooses it from the models the invocation runs
on, reading each model by the family its name carries, so `opus` and
`claude-opus-4-7` are the same:

- **An Opus developer with Sonnet or Haiku sub-agents** is given
  `internal/orchestrator/developer-sub-agents-opus-main.md`. Nearly all of such
  a run's cost is the developer reading its own context again on every turn,
  so it keeps that context small: a sub-agent explores and returns a summary
  of at most twenty lines; another writes each bounded piece, runs the
  checks and fixes what fails, briefed with the files, the intended change, when it is
  done and the repository's own conventions, and answers in a fixed three-line
  report; the developer reviews each piece by its diff, and before submitting
  reviews the whole change as one diff and runs the checks itself, reading
  only how they ended.
- **A Sonnet developer with Opus sub-agents** is given
  `internal/orchestrator/developer-sub-agents-sonnet-main.md`. The sub-agent is
  the expensive side here, so the developer consults it to review its plan and
  for hard calls, giving it what it needs in the brief, and never hands it the
  writing, the checks, or the reading of files.
- **Any other arrangement** is given
  `internal/orchestrator/developer-sub-agents.md`: plan the change itself, hand
  the writing of code to sub-agents one bounded piece at a time, saying which
  files to change, what the change must do, and how to check it, read what
  each one changed before handing out the next, and verify the whole change
  itself before submitting. It writes code itself only where handing it over
  would cost more, such as a change of a few lines.

In every arrangement a sub-agent's word that checks passed is not the
developer's verification, and how the change is divided into pieces is still
the developer's decision; the harness does not split the work. The
instructions are built into the program, so every project receives the same
text and nothing in a project's own files, its persona included, changes them.
An invocation that goes without sub-agents — the setting off, a provider that
does not offer them, a check that did not confirm them, or a usage limit on
their model — is given none, and receives exactly what it received before the
instructions existed. The run's record notes the instruction under its
sub-agent setting, as `instruction`, with the file and the harness build it
came from, and its line in `yoyo status` says so, for example `given the
built-in sub-agent instruction developer-sub-agents-opus-main.md from build
0123456789ab`. A run that later goes without sub-agents, whether for one of
those reasons or because it was moved to a developer slot that does not turn
them on, keeps the note, and its line then reads `an earlier attempt was given
the built-in sub-agent instruction ...`, so a trial can still tell which runs
received which.

Sub-agents are off unless the configuration chooses to use them. The setting
grants nothing: configuration never grants a role authority, and which tools a
sub-agent holds, where it runs, and whether a provider can give one at all are
the provider adapter's to decide. The configuration chooses only whether a run
uses sub-agents and which model and effort they run on. Off is a developer
invoked exactly as before the setting existed: the same tools, the same
command line, and nothing about sub-agents on the run's record.

```yaml
agents:
  developer:
    subagents:
      enabled: true      # off when absent
      model: sonnet      # the default when enabled and no model is named
      effort: medium     # optional; absent leaves the provider's own default

execution:
  max_concurrent_developers: 2
  developer_slots:
    - subagents: {enabled: false}   # slot 1 runs without them
    - subagents: {model: haiku}     # slot 2 uses the agent's setting on haiku
```

- **Where it belongs.** `subagents` sits in the developer agent's block. Any
  other role naming it is refused when the file loads: reviewers do not use
  sub-agents. A layer that states the block replaces an inherited one whole, as
  `failover` does.
- **Slots.** An entry of `execution.developer_slots` may carry its own
  `subagents` with `enabled` and `model`. The slot's value wins where it states
  one, then the agent's, then off. The effort is always the agent's.
- **The model** is asked of the same provider and account as the endpoint
  serving the run, and defaults to `sonnet`.
- **The effort** is checked against the levels the provider can apply to a
  sub-agent — for Claude Code, the same five as `effort` — and one it cannot
  apply is refused when the file loads, never dropped.
- **Providers.** Claude Code offers sub-agents and Codex does not. Whether a
  provider offers them is its adapter's to say, and no configuration key can
  change it; a provider a project declares on an adapter inherits that
  adapter's answer. Sub-agents turned on where no provider the agent or slot
  could run on offers them are refused when the file loads, because the
  setting could never take effect. Where some do and some do not — a slot pair
  with a Claude Code primary and a Codex alternate — the file loads, `yoyo
  config validate` says once which provider will serve runs without them, and
  a run on that provider goes without them and its record says so, for example
  `sub-agents off for this run: Codex does not offer them`. Falling back to an
  alternate never depends on sub-agents.
- **When a change takes effect.** The setting a run uses is written on its
  record before its first launch and read back by every attempt after,
  repairs included, so an edit reaches runs that start after it. A run that
  started with nothing configured keeps running without sub-agents.

**What holds a sub-agent in.** On Claude Code the harness defines the only
sub-agent a run may start, on the command line and named for the run, so no
definition in the repository, the account's home, or the provider's own
configuration is used. Its tools are the run's own allowed tools without the
sub-agent tool, so it cannot start a sub-agent of its own. It runs inside the
developer's process, in the worktree, under the developer's settings: the same
sandbox and the same write rules. A hook refuses any other sub-agent type and
any sub-agent asked to run in the background, and background work is switched
off in a session with sub-agents — for its shell commands too — so nothing a
sub-agent starts outlives the run. Stopping, timing out, or interrupting the
invocation ends its sub-agents with it, and a restarted run never resumes one.

**Checked before every invocation that would have them.** What a provider
says it offers is not relied on alone, because the installed CLI can be
upgraded under a running harness. Before each developer invocation that would
be given sub-agents, the harness launches the installed Claude Code the way
that invocation is launched, asks it questions over its control channel, and
sends no prompt, so no model is called and nothing is spent. It confirms that
the CLI names `--agents` and `--forward-subagent-text` (on any version other
than 2.1.286, which they were read from), that it loaded the run's own
sub-agent on the configured model, that it rejected none of the settings, and
that it will run the hook that refuses every other sub-agent. Where any of that
does not hold, or the check cannot be made, that invocation runs without
sub-agents and the run's record says why in the check's own words — for
example `sub-agents off for this run: the installed claude-code (2.2.0) did not
confirm what sub-agents are launched with: the flag --forward-subagent-text is
not in its help`. Nothing else about the run changes. Two things cannot be
confirmed without running a sub-agent, and so rest on what was read from Claude
Code 2.1.286: that a sub-agent runs inside the developer's own process, and that
the provider reports usage for each model. A provider that stops reporting
usage per model leaves the split unknown on the record rather than guessed.

**A usage limit on the sub-agents' model alone.** Claude Code names some
usage limits for one model family, such as its weekly Sonnet limit. Where the
limit it reports is on a family the sub-agents run on and the developer does
not — a weekly Sonnet limit on a run whose developer is on Opus — the run does
not wait and does not move to its alternate endpoint: the developer carries on
the work itself, and the run's later attempts go without sub-agents until the
limit resets. Its record and status say so, for example `sub-agents off for
this run: the sub-agents' model has reached the provider's Sonnet weekly limit,
so the developer works without them until it resets at <date> 09:00 PST`; a
limit that names no reset time keeps them off for the rest of the run. A limit
the harness does not recognize is called an unrecognized usage limit, with the
provider's own name for it after those words. A limit on the whole account, or on the developer's own model, is the
run's, and is waited out or answered by the endpoint fallback as described
under [waiting out a provider that refuses](recovery.md#waiting-out-a-provider-that-refuses).

**What it costs, and what is recorded.** A sub-agent's spend is the run's: it
is inside the cost the provider reports for the invocation, so it counts in the
run's and the work item's cost, the account's usage limits, and every spend
limit, exactly as the developer's own use does. Each cost line also carries
`models`, what the provider reported each model doing, and the run's record
carries the last session's split as `provider_model_usage`; where the provider
reports a total only, the split is left unknown rather than estimated. Each
call to a sub-agent is in the run's event log on the events that start and end it: when,
the model, the task as the developer described it, how many tools it used, and
its usage where reported. A run's line in `yoyo status` and its dashboard card
say whether sub-agents are on, which models did its work and what each cost,
and how many sub-agent calls it has made, with any interrupted ones counted.
Every event a sub-agent produces counts as output for the limit that ends a
run after five minutes without any, and that limit is not lengthened for
sub-agents; time a sub-agent spends counts in the run's own time limits.

Turning sub-agents on by default, or changing the default model, is the
development manager's decision about developer models, made after a trial
comparing a slot with sub-agents against the others on cost per merged change
and first-review approval.

## Skills and instruction files a Codex role is given

A Codex role is given the skills and instruction files the project names in a
top-level `codex` section, and nothing else. Skills, plugins, and instruction
files in the Codex home of the account a turn runs under — `~/.codex/skills`,
`~/.codex/AGENTS.md`, the plugins its `config.toml` enables, and the like — are
not loaded, whether the role is a developer, a reviewer, a conversation, or a
recurring pass, and whether the turn starts a session or resumes one. Neither
are skills under `~/.agents/skills` or the repository's own `.agents/skills`. To
give a role one of them, name it:

```yaml
codex:
  skills:
    # A directory holding SKILL.md, or the SKILL.md itself.
    - path: .yoyodyne/skills/code-review
      roles: [reviewer]
  instructions:
    - path: docs/agent-notes.md
    # A personal file is given only when the project names it.
    - path: ~/.codex/AGENTS.md
      roles: [developer]
```

A relative path is read from the harness's own checkout of the repository,
for every role — never from a run's worktree, so a change under review cannot
rewrite the instructions its reviewer is given — and `~/` is the home
directory of whoever runs the harness. A file named for a reviewer therefore
takes effect once the change that edits it has landed. `roles` narrows an entry to those roles; without it every role gets
it. The harness reads each file and puts it in the prompt between the role's
contract and its task, with a skill's own directory named so the role can read
the files the skill refers to. A named file that cannot be read stops the turn
before the provider is asked, with the path in the error, rather than running
the role without it. An entry with no path, or a role that does not exist, is
refused when the file loads. Plugins cannot be named: none is loaded.

A developer's turn still reads the repository's own `AGENTS.md` (or
`AGENTS.override.md`) from its worktree, as Codex always has: it is the
repository's, not anybody's personal file. Nothing in the account's own
`config.toml` reaches any role. Every Codex turn runs under a home the harness
keeps for the account in its state directory, `codex-homes/<alias>/` beside
`accounts/` and never inside it (`codex-homes/default/` for the default account),
holding a settings file the harness writes and links to the account's login
and its sessions, and nothing else
([what a provider session is held to](../providers/what-a-provider-session-is-held-to.md#codex-skills-plugins-and-instruction-files)).
So an MCP server, an approval or sandbox setting, a profile, or a model service
the account's file declares does nothing for a run, and any MCP server a file
the developer's turn does read lists is still turned off by name on every turn
([capability validation](../providers/what-a-provider-session-is-held-to.md#capability-validation)).

A project whose Codex runs reach their model through a service other than
Codex's own, such as a proxy, declares it in the same section:

```yaml
codex:
  model_provider:
    name: Team proxy                    # what Codex shows for it
    base_url: https://proxy.example/v1  # http or https
    wire_api: responses                 # optional: responses or chat
    requires_openai_auth: true          # optional: send the account's Codex login
```

The harness writes it into the settings file of every Codex run's home under
its own key, `yoyodyne`, and gives it on the command line of a read-only role,
which reads no settings file. It carries no credential and names no variable
holding one, because a run's environment never carries a credential: a
service is reached with the account's own login or with none. A section
without `name` or with an address that is not `http` or `https`, or with a
`wire_api` that is neither `responses` nor `chat`, is refused when the file
loads. Leaving it out sends runs to Codex's own service.

Every record says what was loaded, by name and source, and says `none` for
each kind where that was nothing: a run keeps the developer's as
`provider_loaded` and the review's as `review_loaded`, a conversation keeps its
last turn's as `provider_loaded`, and every Codex turn's `run.started` event
carries the same one-line account, for example
`skills: none; plugins: none; instruction files: AGENTS.md (repository, /path/to/worktree/AGENTS.md)`.
A Claude Code turn's record also names its settings sources and connectors; see
[the next section](#settings-memory-skills-connectors-and-instruction-files-a-claude-code-role-is-given).

This adds the `codex` configuration key, and `codex.model_provider` within it. A
part of the product still running a build from before either refuses a file
that carries it; `yoyo config validate` and
`yoyo doctor` name any such part, and the product restarts it on this build
when it moves its parts onto the build. How the CLI is
kept from loading the rest is in
[what a provider session is held to](../providers/what-a-provider-session-is-held-to.md#codex-skills-plugins-and-instruction-files).
## Settings, memory, skills, connectors, and instruction files a Claude Code role is given

A Claude Code role is given the skills and instruction files the project names
in a top-level `claude_code` section, and nothing personal. From the Claude
Code home of the account a turn runs under it reads no settings file
(`~/.claude/settings.json`, with the hooks, permissions, and plugins it
enables), no memory (the auto-memory index and its notes), no skill, agent, or
plugin, no MCP server, no claude.ai connector — Gmail, Calendar, and the rest
attached to the account on claude.ai — and no instruction file
(`~/.claude/CLAUDE.md` and its rules). That holds whether the role is a
developer, a reviewer, a conversation, or a recurring pass, and whether the turn
starts a session or resumes one. Neither are skills in the `skills` folder of the
repository's own `.claude`, or the CLI's built-in ones. The section has the shape of the
[Codex one](#skills-and-instruction-files-a-codex-role-is-given), and its
entries are read the same way:

```yaml
claude_code:
  skills:
    - path: .yoyodyne/skills/code-review
      roles: [reviewer]
  instructions:
    - path: docs/agent-notes.md
    # A personal file is given only when the project names it.
    - path: ~/.claude/CLAUDE.md
      roles: [developer]
```

A relative path is read from the harness's own checkout, `~/` is the home
directory of whoever runs the harness, and `roles` narrows an entry. The harness
reads each file and adds it to the role's standing instructions after its
contract. A named file that cannot be read stops the turn before the provider
is asked. Plugins, MCP servers, and connectors cannot be named: none is loaded.
The `codex` and `claude_code` sections are separate, so a file named in one is
not given to the other provider's roles.

What a developer reads from its own worktree is the repository's and stays: its
checked-in `.claude/settings.json`, which is where its project hooks come from,
and the `CLAUDE.md` files in the worktree. A `CLAUDE.md` in a directory above
the worktree is not the repository's and is not read. Every other role reads no
settings file and no `CLAUDE.md` at all, so the repository it inspects cannot
configure it. Admin-managed policy settings installed on the machine still
apply, as they do to every Claude Code session.

Every record says what was loaded, by name and source, with `none` for each
kind that was empty, in the same places as a Codex turn's — `provider_loaded`,
`review_loaded`, and the `run.started` event — for example
`settings sources: .claude/settings.json (repository, /path/to/worktree/.claude/settings.json); skills: none; plugins: none; connectors: none; instruction files: CLAUDE.md (repository, /path/to/worktree/CLAUDE.md)`.

This adds the `claude_code` configuration key. A part of the product still
running a build from before it refuses a file that carries it; `yoyo config
validate` and `yoyo doctor` name any such part, and the product restarts it on
this build when it moves its parts onto the build. How the CLI is kept from
loading the rest is in
[what a provider session is held to](../providers/what-a-provider-session-is-held-to.md#claude-code-settings-memory-skills-connectors-and-instruction-files).
