# Provider plugins

Yoyo runs agents through a provider — a coding CLI or a harness that speaks to a
model API. Two are in the vocabulary and this build ships an adapter for both:
Claude Code and Codex, which can serve every role. Developers use a worktree-write
sandbox. Reviewers and management roles use read-only access. Claude Code gives
the management roles no tools and the reviewer reads of the worktree under
review: file read and search, and a shell that runs only read-only Git commands
in its sandbox, with the worktree refused for writing and no network. Codex
permits inspection under a read-only Codex permission profile with network access,
escalation, and external integrations disabled
([capability validation](#capability-validation)).

The supported Codex CLI is 0.160.0. The stream recordings below were made with
codex-cli 0.159.2 and have not been re-recorded on 0.160.0, so they show what
0.159.2 wrote rather than naming a second supported version. They cover
session startup, reconnect notices, a provider reply, token usage, and a
completed turn. Failed turns and shell,
patch, and tool items still lack recorded live streams; see
`internal/backend/codex/testdata/streams/README.md`. Separate bounded local probes
of that CLI version verify read-only launch settings and native resume against a
mock provider, configuration isolation against a fake MCP server, and native
sandbox refusal of a file write and a localhost network connection. A mock
provider also issued a real Code Mode call: a nested shell read succeeded and
a nested file write was denied before the CLI completed its reply. Those probes
do not certify every future CLI version or constitute a live model review.

For a Codex turn, yoyo records the input, cached input, and output tokens from
`turn.completed.usage` on the invocation's event and spend records. Codex's
input count includes cached input; the shared totals keep fresh input and cached
input separately, so their sum is the reported input count. Run, work-item,
role, and overall totals carry those counts. A missing usage object means
“token usage not reported”; a reported count of zero remains a measurement.

Codex reports no dollar price in this stream. `yoyo status`, `yoyo cost`,
`yoyo exchange`, and the dashboard show its tokens with “no cost reported”, and
totals that include priced turns state how many turns have no reported cost. An
exchange round records the same usage and whether a cost was reported. Yoyo does not estimate a price from tokens.
Existing records are read as recorded; this does not recover token counts from
an invocation whose stream did not preserve them.

The recorded `exec --json` stream has no plan usage-window reading. Yoyo does
not inspect the operator's Codex home to find one. Recording the weekly reading needs
a person-supplied redacted record of that reading, with its exact source file
name and line number. The sample must preserve the event type, field names,
percent used, window length, reset time and its format, and observation time;
conversation text, credentials, and account identifiers should be removed.
No such sample was supplied for this change, so where Codex's own session log keeps it and its
field shape remain unverified and the weekly reading is not displayed. No
weekly reading is inferred from token counts.

A project can declare a provider of its own in its configuration, without forking
this repository or rebuilding the binary. **What a declaration supplies is the
dialect and the executable, not a new way of launching a process.** Your provider
runs on a compiled adapter — Claude Code's or Codex's — which starts it and reads
its stream, and your declaration says which executable that adapter runs and how to
read what it says about rate limits, retries, and reset times. So a fork of a
provider yoyo already speaks, a proxy in front of one, or anything that talks the
same protocol and reports its limits differently is reachable from configuration
alone. Something that speaks a different protocol needs an adapter, which is a
change to yoyo.

A custom provider declaration that names no adapter, or one this build does not
ship, is refused when the configuration loads. Built-in executable overrides are
the exception: specify only `binary` under `providers.codex` or
`providers.claude-code`; their compiled adapter and capabilities remain in force.

This document is what a provider plugin is, what it may and may not decide, and
how one is written.

## Request size

The compiled adapter also exposes `backend.RequestSizer`: it measures the input
it will send and states the endpoint's known limit, including adapter-added
instructions or text encoding. A zero limit means no known bound. The shipped
Codex adapter measures its composed prompt in UTF-8 bytes against the observed
1,048,576-character input bound; the Claude Code adapter measures supplied text
with JSON escaping against the API's 32 MiB ceiling. These measurements do not
include hidden native session history, reasoning or tool results.

Conversations use this adapter contract after choosing the endpoint. They leave
five percent below the bound and shorten old replayed messages through the
existing reconstruction, then let the briefing's documents give way, preserving
the current turn, the instructions and the standing goals. A size
refusal gets one shorter attempt; both attempts have their own spend records.
The adapters also refuse oversized supplied input before launching the CLI for
callers that cannot reconstruct a conversation. A provider declaration uses its
compiled adapter's bound; it cannot change the bound or grant authority through
configuration.

## Context window and compactions

A compiled adapter may also expose `backend.ContextWindow`, stating how many
tokens of context the model a request names holds. A recurring turn starts from
at most a third of it, at about four bytes a token; see
[what a recurring turn starts from](guides/conversation/how-fresh-the-picture-is.md#how-fresh-the-conversations-picture-is-and-how-to-refresh-it).
The Claude Code adapter states 1,000,000 tokens for the opus and sonnet
families and 200,000 for any other model. The Codex adapter states the 258,000
tokens Codex compacts against. An adapter that states none is taken to hold
200,000.

An adapter reports each compaction the provider makes during an invocation on
the result, as `RunResult.Compactions`, with the provider's sizes where it gave
them. The Claude Code adapter reads `compact_boundary` and its size before
compacting. The Codex adapter reads `context_compacted`, and an item whose type
names a compaction, with no sizes.

## Executable setup and precedence

Interactive role chats, scheduled turns, developer and reviewer runs, and
cross-provider fallback use the same executable selection. Configure every
provider that can serve a turn, including an agent's fallback provider.

1. `providers.<backend>.binary`, when set, selects that executable. An absolute
   path works independently of the terminal or scheduler's PATH. A bare name is
   looked up on the harness process's PATH; a relative path is resolved from the
   harness's current directory. Use absolute paths for scheduled execution.
2. Without an override, the compiled adapter looks for `codex` or `claude` on
   that process's PATH. The child's account environment does not change lookup.
3. Without an override, and only when the program is not on that PATH, the
   adapter looks in a short fixed list of usual install folders, in this order:
   `~/.local/bin`, `/opt/homebrew/bin`, and `/usr/local/bin`. Nothing outside
   the list is searched. A service started with a fixed PATH does not see a
   program its installer moved to `~/.local/bin`; this is what finds it there.
   What is found gets the same version check as any other installation.

An override that is missing or not executable fails with a setup remedy; yoyo
does not silently select a different installation of the same provider, and a
configured binary is never looked for in the usual install folders. An agent
whose failover names another provider is served there instead, and the record
says why ([an executable that cannot run](guides/configuration/recovery.md#serving-a-turn-from-a-permitted-alternate-model)). The adapter retains the
absolute path it resolved for availability, authentication, launch and resume,
and checks that the file is still there before each use: a program that moved
or was removed is looked for again rather than launched from where it was.
The path used is said by `yoyo doctor` (with a note when it is in a usual
install folder outside the search path) and recorded on each invocation's
`run.started` event as `executable`. Restart the conversation or service after
changing configuration. Discovery does not establish authentication: the CLI's
own login check still runs in the configured account's provider home.

A program found nowhere — not where the configuration names it, not on PATH,
and not in the usual install folders — is a wait rather than a failure, like a
login that expired ([waiting out a provider nobody can reach](operations.md#waiting-out-a-provider-nobody-can-reach)):
nothing new is started on that provider, a run already going waits where it is
with nothing spent, one critical report is filed, `yoyo status` names the
missing program and the fix, and work carries on by itself once the program is
found again. A program that is there and cannot be run (not executable, or a
directory) is a setup fault and is reported as it always was, and a version
check that times out is reported as that, never as a missing program.

For the built-in providers, only `binary` may be specified under `providers`.
Their adapter, capabilities, dialect and sandbox restrictions remain compiled in:

```yaml
providers:
  codex:
    binary: "/absolute/path/to/Desktop App.app/Contents/Resources/codex-cli/bin/codex"
  claude-code:
    binary: "/absolute/path/to/claude"
```

The desktop path above illustrates an installation you locate yourself. Yoyo
does not scan application bundles or assume an application name or install
directory. Put the actual executable path in `.yoyodyne/config.yaml`, omit any
provider already installed on the harness's PATH, and keep machine-specific
paths out of shared configuration unless collaborators use that location too.
For a ChatGPT desktop installation, use the bundled `codex` executable's full
path. Quote paths with spaces in YAML and when running shell commands; neither
shell expansion nor arguments are accepted in `binary`.

Run `"/absolute/path/to/codex" --version` and
`"/absolute/path/to/codex" login` (or the login command `yoyo doctor` names
for the account's provider home), then run `yoyo doctor` from the terminal that
starts yoyo.
`yoyo agent chat architect` and configured fallback turns now use that same
installation without a per-command PATH prefix. Restart a running product with
`yoyo stop` followed by `yoyo start` to load the configuration for scheduled
turns. A normal PATH installation also works; ensure the service's launch
environment includes its directory.

## What yoyo needs from a provider

Not very much, and deliberately so. A provider says a great many things while a
run is going; almost all of it is prose, tool calls, and accounting, and yoyo
acts on none of it. Tool calls are read and reported (see
[Tool calls yoyo did not expect](#tool-calls-yoyo-did-not-expect)), and reporting
them changes nothing about the run. What yoyo has to know is which of nine
things just happened.

| Answer | What it means |
|---|---|
| `served` | The attempt was served, or a limit that was refusing is refusing no longer |
| `retrying` | The provider hit something transient and is retrying by itself |
| `limit-reached` | A usage limit is refusing work and will lift — with, if the provider said so, when |
| `unavailable` | The provider's own servers could not serve the attempt, transiently |
| `interrupted` | The attempt died of something that judged nothing about the work |
| `model-unavailable` | The provider has not got the model this attempt asked for |
| `unauthenticated` | The provider will not accept the account the attempt was made under; a person has to log in |
| `unreachable` | Nothing answers at the provider's API; the network has to come back |
| `refused` | A refusal that stands; the same request earns the same answer |

Those nine are the contract. Everything yoyo does about a provider refusing work
— parking a run, recording the deadline, probing, blocking when the wait no
longer fits — is driven by them and by nothing provider-specific.

The distinctions are narrower than they look, and each one was learned from a
run that went wrong without it:

- `retrying` is not `unavailable`. A provider retrying by itself has not ended
  the attempt and nothing about the account is exhausted. By the time it reports
  an overload it has usually already spent its own retries.
- `unavailable` is not `limit-reached`. Nothing about the account is exhausted
  and no reset time is ever quoted, so it cannot be folded into the case below:
  an exhausted limit polls on an interval measured in tens of minutes, and an
  overloaded server lifts in seconds.
- `interrupted` is not `refused`. A connection that went away mid-reply says
  nothing about the request. Reading it as a judgement of the work fails a whole
  run on weather.
- `model-unavailable` is not `refused`, though it is a refusal that stands.
  What separates it is that the caller has an answer to it: a different selector
  is not the same request. It is what makes an optional pinned model version safe
  to name — a pin the provider has retired falls back to the family alias the
  agent already names rather than stopping the agent — and folding it into the
  answer above would throw away the one thing that makes it actionable. Nothing
  about the account is exhausted and no reset time is ever quoted, so it is not a
  limit either.
- `unauthenticated` and `unreachable` are not `refused`, and not `interrupted`
  either. A login that expired earns the identical answer on the next attempt,
  so relaunching into it spends a run's whole relaunch budget on nothing; but
  failing the run over it costs a finished change for a login the operator
  renews in a minute. So both are [a wait that spends nothing](operations.md#waiting-out-a-provider-nobody-can-reach):
  no relaunch, no repair attempt, no blocker, ended by the provider answering
  again. They are two answers rather than one because the operator is told two
  different things — log in, or wait for the network — and nothing else about
  them differs. A dialect that cannot tell them from a mid-reply drop should
  leave the drop as `interrupted`: that one reached the provider, and a relaunch
  is right for it.

## Reset times: the two cases the contract owns

A plugin reports the reset time its provider named, and nothing more. What that
time is *worth* is yoyo's answer, not the plugin's, and it is the same answer for
every provider:

- **No reset time is unknown, not fatal.** A provider can refuse work without
  saying when it will stop — the monthly overage allowance does exactly this,
  while the ordinary rolling window keeps resetting on its usual schedule. Yoyo
  waits `execution.usage_limit_unknown_reset_pause` (thirty minutes by default)
  and asks again, under the same budget as any other wait.
- **A reset time that is not in the future is malformed and is not trusted.** A
  limit still refusing work while naming a reset that has already passed is not
  describing a wait; honoring it would reissue straight back into the same
  refusal with nothing bounding the attempts. Yoyo stops the run and records a
  blocker, because a clock skew or a window the provider has not rolled yet is a
  fact for a person.

A reset time your plugin cannot read is the first of these, not an error: the
limit still reaches yoyo as a limit. What yoyo refuses is guessing the wait, not
noticing the refusal.

See [waiting out a provider usage limit](operations.md#waiting-out-a-provider-usage-limit)
for what the waiting itself looks like.

## A plugin describes; it never decides

There is nowhere in a plugin to write a duration, a retry count, a budget, or a
condition on any of them. This is not a convention — the format has no such
field, and a configuration that tries to state one fails to load.

The reason is that whether to wait, how long, and against which budget are what
your `execution.usage_limit_*` settings mean and what a run's safety properties
rest on. A plugin that could decide to keep waiting could spend an account.

## How a plugin is delivered, and what that costs

A plugin is **data in your project's configuration**, and its dialect is a list
of ordered rules. Three deliveries were possible and this is the one chosen, so
here is the trade rather than the assertion.

**Declarative rules in configuration — what ships.** No fork, no vendoring, no
rebuild, and nothing on the other side of the boundary that runs, so there is no
new trust boundary to defend and the "describes but never decides" property is
structural rather than asked for. What it costs is reach: it covers a provider
whose reports differ from a built-in's in spelling — field names, event names,
the unit a reset time arrives in, a limit announced in a sentence — and it rides
on an existing adapter, so it covers nothing about how the process is started.

**Compile-time registration — what the built-ins use, and the only way to add an
adapter.** A dialect written in Go can read a shape no rule can describe. The
built-in Claude Code dialect uses it for exactly that: telling a subagent's
completion apart from the invocation's own terminal, and telling a transient 529
apart from a 4xx that describes the request. Launching a provider is the same
kind of thing — a command line, a permission model, a stream format — and stays
compiled in for the same reason. What it costs is that a user has to fork or
vendor yoyo, which is why the dialect and the executable were pulled out in front
of that boundary.

**A subprocess speaking a documented protocol — considered, not built.** It keeps
users independent the way declarative rules do *and* lets them run arbitrary
code. What it costs is a boundary to defend, and the thing on the other side is
untrusted: a protocol, a timeout, a crash policy, and a resource bound, all
guarding a component that gets a say in whether a run waits. That is a real piece
of engineering and it is not worth it until a plugin exists that declarative
rules cannot express. If you have one, that is the case for building it.

**What a plugin does not do:** it does not launch the provider. Starting the
process, sending the prompt, scoping the tools, and reading the stream are the
compiled adapter's, and a declaration names which one does that for it. So a
declaration reaches a provider that speaks a protocol yoyo already speaks; a
provider that speaks a different one needs an adapter written in Go, which is a
change to yoyo rather than to your configuration.

`yoyo doctor` diagnoses a declared provider as what it actually runs on: it looks
for the executable the declaration named, and asks that provider's own adapter
whether it is installed, missing, or unauthenticated, the same way it reports a
built-in. A backend nothing in this build can launch — a declaration that would
not load, or a name nothing describes — is reported as one this build has no
adapter for, with the configuration as the remedy, because nothing you could
install would give this build one.

## Capability validation

A declared provider states which roles it serves and which kinds of tool access
it can hold them to. Both are checked when configuration loads, before any work
is assigned. The same check applies to built-in providers.

The two kinds of tool access are:

- `read-only` — the agent may reason over supplied evidence and inspect the local
  repository without changing it. Every role but the developer needs this.
  Claude Code gives the management roles no tools, and the reviewer only file
  read and search inside its worktree and read-only Git commands in a sandbox
  that refuses writes to the worktree and has no network; Codex permits native
  read-only inspection and disables tool network access and external integrations.
  A Claude Code session with no tools also runs with attachments off
  (`CLAUDE_CODE_DISABLE_ATTACHMENTS=1`, whatever the harness's own environment
  says), because the CLI otherwise reads any file its prompt names with an `@`
  in front and sends it to the model, tools or none, and such a prompt carries
  text the harness did not write.
  Both refuse every role the harness's own `services/` folder
  ([runs](guides/configuration/runs.md)).
- `worktree-write` — the agent's work is editing a worktree, and the provider
  must be able to scope writes to it. The developer needs this.

A provider that declares only `read-only` is refused for a developer agent, and
one that declares only `worktree-write` is refused for a reviewer. A declaration
cannot change the launch policy enforced by its compiled adapter.

No role, the developer included, is given the MCP servers the account's own
configuration lists, on either provider. Claude Code starts none from anywhere
([below](#claude-code-settings-memory-skills-connectors-and-instruction-files)).
A Codex read-only role ignores the account's `config.toml` and launches from an
empty directory, so it reads no server list. A Codex developer does read the
account's `config.toml`, and a trusted worktree's `.codex/config.toml` too, and
Codex starts every server those files list as the session opens. So before
every developer turn, fresh and resumed, the adapter asks the installed CLI
which servers it would start, with `codex mcp list --json` under the same
provider home, directory, and settings as the turn, and turns each one off by
name in a single `--config mcp_servers={…={enabled=false}}` table on `exec`.
Nothing shorter works on the CLI: an empty `mcp_servers` table is merged with
the files rather than replacing them, and a name no file defines is a server
with no transport, which the CLI refuses the whole configuration for. A turn
whose servers cannot be listed is not made. The developer's permission profile,
cache, and scratch grants are unchanged. Plugins, apps, and
servers a skill would install are kept out separately
([below](#codex-skills-plugins-and-instruction-files)). This was established
against codex-cli 0.166.0-alpha.5.1 without a provider call: under the
adapter's developer arguments, `codex debug prompt-input` started a server the
account's file listed and one a trusted worktree's file listed, and with the
table it started neither. A test asks the installed CLI the same thing, fresh
and resumed, and skips where Codex is not installed.

One test holds this for every role on every provider at once
(`internal/backend/conformance/mcp_test.go`). It launches each role, fresh and
resumed, plus a developer held read-only and a developer given sub-agents where
the provider offers them. Each launch is made on a machine where the project's
configuration declares MCP servers with their credentials stored, the harness's
own environment carries a server's credential and asks for the claude.ai
connectors, and the account's home and the repository each list a server of
their own. The test then reads every command the adapter makes: its arguments,
its environment, its prompt, the directory it starts in, and the provider home
it reads. None of them may carry a server the project declares, a stored
credential, or the project's MCP folder. A server the provider's own files list
may be named only where the adapter turns it off. The test also checks that the
check itself fails on each way a server could get in.

An agent filling a [role definition](guides/configuration/setup.md#protected-role-definitions)
is checked against the access its definition holds it to. That is its shipped
role's, except that a developer whose definition removed `worktree.mutate` is
held `read-only` — so a provider declaring only `worktree-write` is refused for
it — and both adapters run it as they run a read-only role. No definition makes
a read-only role a writer, and an invocation asking for wider access than its
role has is refused before the provider starts.

Both built-ins declare both kinds of access. For read-only roles, the Codex
adapter fixes its read-only permission profile, which writes nothing and has
the network off, and `approval_policy="never"` on fresh and resumed invocations
([what each Codex profile permits](guides/configuration/runs.md#the-environment-a-check-runs-in)). It ignores user configuration and execution-policy rules,
launches from an empty temporary directory outside the repository, and supplies
the repository's absolute path in the prompt. Project configuration cannot add
MCP servers through the inspected repository. The adapter disables apps, plugins,
hooks, browser and computer use, image generation, automatic skill dependencies,
subagents, and other external integrations. Authentication remains in the
provider's own `CODEX_HOME`; the harness does not copy credentials. Read-only
invocations ignore that account's `config.toml`, so custom model endpoints defined
only in that file are unavailable even though native authentication files remain
in use. Native session
IDs and resume remain in use, with the launch policy reapplied each turn.

This is a write and network boundary, not confinement of reads to an evidence
bundle or to the repository. Codex may inspect other locally readable files.
Its model-visible Code Mode tools may remain available. The CLI may write its own
session and authentication state; the read-only policy applies to agent execution.
Managed organizational configuration remains an installation authority and must
be compatible with the adapter's restrictions. The supported 0.160.0 exec command
has no supported Plan-mode switch, so the harness supplies an analysis-only
instruction rather than claiming native Plan mode. An installation that rejects
the required flags or settings fails the invocation; the adapter does not retry
with weaker permissions.

The same check stands behind a substitution. When a turn is moved off the model
it asked for — because that model's capacity window closed — the endpoint it
would be moved onto is checked against the tool access the role requires, and a move
onto a provider that cannot hold it is refused with the tool access named. The turn
then takes the refusal it would have taken anyway rather than being served
somewhere the configuration would never have permitted. Configuration validation
answers for the configuration as written; this answers for the endpoint an
invocation is actually about to be made on.

A provider you declare can be the alternate as well as the agent's own, which is
what an agent's `failover.provider` names — see
[configuration](guides/configuration/recovery.md#serving-a-turn-from-a-permitted-alternate-model).
That is worth knowing because a crossing costs something a substitution within one
provider does not: your provider holds no session for the conversation, so it is
handed the conversation rebuilt from the harness's durable record rather than a
session identifier to resume. Nothing about your declaration has to say so and
nothing about your adapter has to do anything differently — the harness sends no
session and assembles the context — but the first turn your provider takes for a
conversation somebody else was holding is a long one, and it is a first turn
rather than a resumption.

An endpoint is the provider, the version of the adapter that reaches it, the
account alias, and the model, and every cost line records all four. A declared
provider's records therefore name your provider *and* the adapter version this
build read its stream with, which is what lets a later reader tell two harness
builds reading one provider differently apart. You do not write the adapter
version: it follows from the adapter your declaration names.

The tool access is also what decides the session mode an invocation is made in, and
the invocation the harness asks for carries none: nothing above the adapter names
a mode, so which one a role gets follows from which role it is. That matters most
for what an adapter must *not* choose. A provider with an interactive planning
mode puts that mode's own workflow into the session — do not execute yet, write a
plan, hand the plan back — and a harness-invoked role receives it on top of a role
contract that says the opposite: a reviewer told to plan when its contract wants
one verdict, or a developer told not to edit when the whole run is an edit. An
adapter picks the mode that grants what the tool access needs and nothing else, never
the one that instructs.

## Codex effort

A Codex agent that sets an effort passes it explicitly with
`--config 'model_reasoning_effort="high"'` for `effort: high`. The override is
applied before `resume`, on initial and resumed invocations of every role.
An omitted or empty effort passes no effort override at all, so the Codex CLI
resolves the level from its own configuration. Yoyo does not read the account's
Codex home to discover that level. Read-only roles — reviewers and the
management roles — still ignore the account's Codex configuration for isolation,
as described above, so one with no effort runs at Codex's built-in level for its
model, not the level in the account's `~/.codex/config.toml`. To run such an
agent higher, set `effort` on it in the project configuration. Explicit effort
overrides Codex settings.

The accepted levels are model-specific. In codex-cli **0.159.2**, the bundled
catalog advertises `low`, `medium`, `high`, `xhigh`, `max`, and `ultra` for Astra,
Sol 6.1, Sol 6, Sol 5.6, Terra 5.6, and both Daybreak selectors. Luna 6, Luna 5.6,
and `codex-auto-review` stop at `max`; `gpt-5.5` stops at `xhigh`. Defaults are
`low` for Astra, Sol 6.1, Sol 5.6, and Daybreak Blue, and `medium` for the rest.
The [configuration guide](guides/configuration/recovery.md#an-agents-effort-level) lists exact
selectors. Unlisted selectors and unsupported levels are refused at load;
refusals name accepted levels where the model is established.

These values were established locally from `codex debug models --bundled`;
`codex exec --help` and `codex exec resume --help` establish the config flag.
Local configuration validation confirms a string value is required, but accepts
unadvertised strings too, so Yoyo checks the model catalog rather than relying
on the CLI parser to refuse them. The recorded catalog is
`internal/backend/testdata/codex-cli-0.159.2-effort.json`. No provider call or
operator Codex home was needed to establish it. These are Codex's own values,
not a translation of Claude Code levels, and a declared Codex provider inherits
the same policy.

Requested effort is recorded beside the requested model, and stays empty when
no override was passed. Codex records also carry `effort_description`, with
`provider_*` and `review_*` names on run records: `high, from the agent`,
`high, from the Codex configuration` when the stream reports an unrequested
level, or `not reported, from the Codex configuration` when it does not.
Run notes, status, and dashboard cards use that description. Reported effort is
separate: `effort_reported: false` says the served effort was not reported.
The current `exec --json` stream normally omits it; a `session_configured` event
with `reasoning_effort` supplies it. For a live check, run one harness invocation
at `codex/gpt-6-astra/high` and inspect its Codex session JSONL `turn_context`
line: `payload.effort` and
`payload.collaboration_mode.settings.reasoning_effort` should both be `high`.
Deploy this support before activating live configuration that requires it.

## Codex skills, plugins, and instruction files

A harness Codex invocation loads none of the skills, plugins, or instruction
files in the Codex home of the account it runs under unless the project names
them. That holds for every role, on fresh and resumed invocations, for runs,
conversations, and recurring passes. A project names what its roles are given
in its `codex` section; see
[the configuration guide](guides/configuration/recovery.md#skills-and-instruction-files-a-codex-role-is-given).
The harness reads each named file and puts it in the prompt itself, so what a
role was given is what the configuration says. Plugins cannot be named.

The CLI finds these on its own, so each is turned off on the command line, on
`exec` ahead of `resume`:

- `--config skills.include_instructions=false` removes the skill list from the
  session, whichever directory a skill was found in — the Codex home's
  `skills`, `~/.agents/skills`, the repository's `.agents/skills`, the bundled
  system skills, or a path the home's `config.toml` adds.
- `--disable skill_search` and `--disable skill_mcp_dependency_install` keep the
  model from finding or installing a skill another way.
- `--disable plugins`, `--disable remote_plugin`, and `--disable apps` keep
  plugins and their skills out.
- Nothing turns off the Codex home's own `AGENTS.md` or `AGENTS.override.md`:
  no setting or flag names them, and `--ignore-user-config` does not reach them.
  Where the account's home holds either, the invocation runs under a home the
  harness keeps for it inside the account's home, `.yoyodyne-codex-home`,
  linking every other entry of the account's home — authentication, sessions,
  configuration — and leaving those two out. It has the same path for every
  invocation under that account and is never removed, because Codex records
  where each session is kept by its path under the home it ran in, and a resume
  looks it up there: a home with a new path each time leaves the next turn
  failing with "no rollout found". Each invocation brings it up to date instead:
  an entry the account's home has gained is linked in, and the filtered copy of
  `config.toml` (below) is rewritten, or put back to a link once the account's
  file needs no filtering. Before linking, the harness makes a `sessions`
  directory in the account's home if it has none, so every session is written
  into the account's own. What Codex writes through a link lands in the
  account's home; what it creates in the kept home, such as the databases in
  which it records its sessions where the account's home has none, stays there
  for the next turn. A home that holds neither is used as it is.
- The account's `config.toml` can carry instruction text as well.
  `--config developer_instructions=""` empties that setting on every turn.
  `model_instructions_file`, which replaces Codex's own base instructions, and
  the compaction prompt keys `experimental_compact_prompt_file` and
  `compact_prompt` cannot be reset on the command line — an empty file path is
  refused — so where the file sets one at its top level, the home the harness
  makes carries a copy of `config.toml` without those lines, and everything
  else in it unchanged. Only read-only roles ignore the file altogether.

The repository's own `AGENTS.md` in a developer's worktree is not personal and
is still read. Hooks, browser and computer use, and the other integrations the
read-only roles disable are unchanged by this; so is the effort rule above, and
a developer's turn still reads the account's `config.toml` apart from the
instruction settings above and the MCP servers it lists, which are turned off
([capability validation](#capability-validation)).

A relative path a project names is read from the harness's own checkout, for
every role. A reviewer is never given a named file from the worktree it is
reviewing, so the change under review cannot write its reviewer's
instructions; where no checkout is known, a relative path is refused for a
role that inspects a repository.

What was loaded is recorded on the run and the conversation turn, by name and
source, and on every Codex invocation's `run.started` event, with `none` for
each kind that was empty.

These were established against **codex-cli 0.160.0** without a provider call.
`codex debug prompt-input` renders the input a model would be given; a provider
home holding a marked skill and a marked `AGENTS.md` showed both in it, and with
the settings above neither appeared, nor did any skill list or plugin text.
A marked `developer_instructions` in the home's `config.toml` showed in the same
rendering and was gone with the empty override; a marked
`model_instructions_file` showed as the session's base instructions in the
session record Codex writes before it reaches the provider. The
setting names were read from the CLI's own help and its list of configuration
keys, and `codex features list` lists the features. Codex was also seen to save
`auth.json` through a link rather than replace it, so a login refreshed during
an invocation under the kept home is written to the account's own file. The
recorded help in `internal/backend/codex/testdata/cli-help` was taken from
0.159.2 and is the same, byte for byte, as 0.160.0's; it lists `--config` and
`--disable` on `exec`, and every invocation is checked against it.

## Claude Code settings, memory, skills, connectors, and instruction files

A harness Claude Code invocation loads none of the settings, memory, skills,
plugins, MCP servers, claude.ai connectors, or instruction files of the account
it runs under unless the project names them. That holds for every role, on
fresh and resumed invocations, for runs, conversations, and recurring passes. A
project names skills and instruction files in its `claude_code` section; see
[the configuration guide](guides/configuration/recovery.md#settings-memory-skills-connectors-and-instruction-files-a-claude-code-role-is-given).
The harness reads each named file and adds it to the role's standing
instructions itself. Plugins, MCP servers, and connectors cannot be named.

The CLI finds these on its own, so every invocation carries, whatever its role:

- `--setting-sources` naming which settings files are read: `project` for a
  developer, which is its worktree's checked-in `.claude/settings.json` and
  `CLAUDE.md`, and nothing for every other role. The user source is never
  named, and it is also what gates the account home's `CLAUDE.md` and rules,
  its skills and agents, the plugins its settings enable, and skill and plugin
  sync from claude.ai. The local source, `.claude/settings.local.json` and
  `CLAUDE.local.md`, is never named either.
- `--strict-mcp-config` with no `--mcp-config`, so no MCP server is started
  from the account's own configuration or from anywhere else.
- `--disable-slash-commands`, which disables every skill wherever it was found.
- In the settings passed with `--settings`, `autoMemoryEnabled: false` and
  `disableClaudeAiConnectors: true`, and in the environment
  `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1` and `ENABLE_CLAUDEAI_MCP_SERVERS=false`,
  replacing whatever the harness's own environment says for either. Each pair
  is two separate switches for the same thing: the auto-memory directory is not
  read or written, and the account's claude.ai connectors are not fetched or
  connected.
- For a developer, `claudeMdExcludes` in the same settings, naming the
  `CLAUDE.md`, `CLAUDE.local.md`, `.claude/CLAUDE.md`, and `.claude/rules` of
  every directory above the worktree. The CLI reads `CLAUDE.md` from the working
  directory and every directory above it, so without this a file left in the
  operator's home directory would be read as the project's.

Settings passed with `--settings` and admin-managed policy settings are read
whatever `--setting-sources` says, so the developer's sandbox and its
`yoyo goals guard` hook are unchanged. The read-only roles with no tools keep
`--safe-mode` and their empty tool list as before. A reviewer, and an architect
reading its clean checkout, run without `--safe-mode`, because it also turns off
hooks and their tools are guarded by one: `yoyo reads guard` runs before every
Read, Glob, Grep and Bash call and refuses every program but Git's read-only
commands and every path outside the checkout, however it is written. Their empty
`--setting-sources` is what keeps the checkout's `CLAUDE.md` files and rules out
of them, which a test asks the installed CLI. What was loaded is recorded the way a Codex
invocation's is, with two kinds Claude Code has and Codex does not: settings
sources and connectors.

These were established against **Claude Code 2.1.286** without a provider call:
the flags from its `--help`, recorded in
`internal/backend/claudecode/testdata/cli-help`, and what each one gates from
the settings handling in the shipped executable, which reads an empty
`--setting-sources` as no settings files and always adds the `--settings`
source and policy to whatever it names. Every flag the adapter passes is
checked against the recorded help, and on any other installed version the
harness asks that CLI's own help before a developer is started; see
[checking that a developer's settings took effect](#checking-that-a-developers-settings-took-effect).

## Checking that a developer's settings took effect

A developer's sandbox, its `yoyo goals guard` hook, and the settings above that
keep personal configuration out all travel in the one JSON payload passed with
`--settings`. Claude Code's help says settings that fail validation are silently
ignored in print mode, and 2.1.286 does exactly that: one key of the wrong type
and it drops the whole payload and starts anyway, unconfined and unguarded. So
before a developer is started, on a fresh dispatch and on a resumed run, the
harness checks that what it passes took effect, and refuses to start the
developer where it did not.

The check launches the installed CLI the way a developer is launched — the same
settings, flags, directory (the primary checkout), and environment — with
`--input-format stream-json` and `--no-session-persistence`, asks it three
questions over its control protocol, and closes its input. No prompt is sent,
so no provider call is made; it takes under a second. The check is over once
all three answers are in: a CLI still running three seconds after its last
answer, or one that has left a process holding its output open, is ended and
judged on what it said, so only a CLI that has not answered can time the check
out. A timeout names the question it was waiting on, how many of the three
answers had come back, and the last thing the CLI wrote. It refuses on any of:

- **a rejected setting**: `get_settings` lists a settings file the CLI failed to
  validate, which is the sign the whole payload was dropped;
- **a setting not applied as passed**: the merged settings lack the sandbox
  block, `autoMemoryEnabled: false`, `disableClaudeAiConnectors: true`, or any
  of the `claudeMdExcludes` patterns passed;
- **the guard missing**: `get_hooks_listing` has no `PreToolUse` hook on `Bash`
  running `yoyo goals guard`, or lists it as disabled, or policy disables every
  hook;
- **the sandbox not running**: `get_sandbox_dialog` says it is unsupported on
  the machine, not enabled, missing something it depends on, or would fall back
  to running a command unconfined;
- **a flag gone**: when the installed version differs from the recorded
  2.1.286, any flag the adapter passes that the installed CLI's own `--help` no
  longer names;
- **no answer**: a CLI that answered none of the questions;
- **the sandbox not shown working**: the probe below did not see a write
  outside the checkout refused by the sandbox.

The CLI's own account of its sandbox is not taken as proof that it works: a
CLI whose sandbox could not start still answers that it is enabled. So once the
questions are answered, the check launches the CLI a second time, again exactly
as a developer is launched, pointed at a stand-in for the model that the
harness serves itself on a local port, with every variable that names a
provider or a credential left out of its environment. The stand-in asks the
CLI's Bash tool to run one command, which tries to create a file beside the
checkout, in the folder the checkout sits in, and then ends the turn. The check
passes only where that command ran and was refused the way the sandbox refuses
a write ("Operation not permitted" on macOS, "Read-only file system" on Linux).
A write that went through (the command removes the file again, and the check
looks for it too), a command the CLI did not run, a CLI that never asked the
stand-in for a turn, and a write refused for another reason, such as the
folder's own permissions, all fail the check. No provider is called and nothing
is spent; the probe takes under a second and is held to the same time limit as
the questions. The settings keys cannot be
confirmed against the help, which names none, and the CLI keeps a key it does
not recognize without complaint; what the check holds them to is their effect,
read back, rather than their spelling.

A refusal happens before anything is claimed or relaunched, and names the CLI's
version and each setting or flag that did not take. It spends no repair
attempt, dockets nothing, and does not count toward the intake brake. The first
refusal records a hold on that provider and files one critical report; a
watching session reads the hold at every pull and fills no developer slot that
would start on that provider while it stands, so the rest of the ready queue is
not refused one item at a time. A slot that starts its developer on another
provider (its own endpoint pair names one) is still filled; only when every
slot is on the held provider does the session stop choosing altogether. A resumed run turned back this way records
`developer-settings-not-applied` as a cause outside the work and stays resumable.
The hold lifts by itself: after `execution.usage_limit_unknown_reset_pause` the
next pull lets one dispatch check again, which lifts the hold if the settings
are in force (after a person repairs the installation or its policy, for
instance) and confirms it without a second report if not; and a pull on a
different harness build lifts it at once, since a landed change to the adapter
is the other thing that ends it. A dispatch the operator names with `yoyo run`
is checked the same way, and lifts the hold when it passes.

A check that could not be made at all — the CLI did not start, or did not
answer within thirty seconds — refuses that one dispatch as the machine's and
holds nothing, because it says nothing about the settings.

The check is the Claude Code adapter's alone. A Codex developer's limits are
the permission profile the adapter defines in `--config` settings on every
invocation
([the environment a check runs in](guides/configuration/runs.md#the-environment-a-check-runs-in)),
an installation that rejects the required flags fails the invocation
([capability validation](#capability-validation)), and a test asks the
installed CLI how it resolves each profile. Whether a later
Codex would notice a `--config` key it no longer reads is not established, and
nothing checks it yet. What the CLI answered is recorded in
`internal/backend/claudecode/testdata/settings-check`.

## Writing one

Custom providers go under a top-level `providers:` key in your configuration,
keyed by the backend identifier your agents will name. See
[the configuration guide](configuration.md) for where that file lives.

```yaml
providers:
  my-harness:
    # Which compiled adapter launches it and reads its stream. Required; this
    # build ships the `claude-code` and `codex` adapters.
    adapter: claude-code
    # The executable that adapter runs. Omit it for the adapter's own.
    binary: my-harness
    roles:
      - developer
      - reviewer
    postures:
      - read-only
      - worktree-write
    capabilities:
      structured_events: true
      session_resumption: true
      structured_output: true
      tool_control: true
      local_auth: true
    dialect:
      rules:
        # Rules are tried in order and the first match wins, so a narrower
        # reading goes in front of a broader one.
        - answer: retrying
          type: retry

        # A limit an overage allowance is already serving is still serving.
        - answer: served
          type: quota
          fields:
            using_overage: "true"

        - answer: limit-reached
          type: quota
          fields:
            state: exceeded
          kind_field: window          # the provider's own name for the limit
          reset_field: resets_at
          reset_format: unix-seconds

        # Any other quota report is capacity.
        - answer: served
          type: quota

        - answer: unavailable
          terminal: true
          failed: true
          match: '(?i)\b503\b'

        - answer: interrupted
          terminal: true
          failed: true
          match: '(?i)connection reset'

        # A model this provider has not got. Narrower than the refusal below,
        # so it goes in front of it.
        - answer: model-unavailable
          terminal: true
          failed: true
          match: '(?i)unknown model'

        # Anything else that ended badly is a refusal that stands.
        - answer: refused
          terminal: true
          failed: true

agents:
  developers:
    role: developer
    backend: my-harness
    model: my-model
```

### Provider fields

These fields describe custom providers. Built-in executable overrides accept
only `binary`, as described in [executable setup and precedence](#executable-setup-and-precedence).

| Field | Meaning |
|---|---|
| `adapter` | Required. The backend whose compiled adapter launches this provider. `claude-code` and `codex` are the ones this build ships; naming anything else is refused at load. |
| `binary` | The executable that adapter runs. Omit it for the adapter's own. |
| `roles` | Which of the harness's roles this provider serves. |
| `postures` | The tool access it can hold its roles to: `read-only`, `worktree-write`, or both. |
| `capabilities` | What the provider can do, stated rather than assumed. |
| `dialect.rules` | How to read what it says, below. |

### Rule fields

| Field | Meaning |
|---|---|
| `answer` | Required. One of the nine answers above. |
| `type`, `subtype` | The provider's own names for the event, matched exactly. |
| `terminal`, `failed` | Whether the event ends the invocation, and whether it ended badly. |
| `match` | A regular expression the event's prose must contain. |
| `channel` | Where the event was said: `envelope` for the provider's stream, `stderr` for what its process wrote to stderr, `stdout` for plain text it wrote to stdout before any envelope. Omitted is `envelope`, so a rule that says nothing reads the stream and never a process's prose. |
| `fields` | Dotted paths into the event payload that must equal the given value. |
| `kind`, `kind_field` | The provider's own name for the limit, stated or read from the payload. `limit-reached` only. |
| `reset_field`, `reset_match` | Where the reset time is: a payload path, or a regular expression over the prose with exactly one capturing group. `limit-reached` only. |
| `reset_format` | `unix-seconds`, `unix-millis`, or `rfc3339`. Required whenever a reset time is read. |

A rule that states no condition at all is refused, because it would answer for
every event the provider emits. So is a rule that reads a reset time without
saying how to read it: a number with no unit is not a time, and guessing the unit
is how a five-hour wait becomes five days. And so is a `stderr` or `stdout`
rule with no `match`: prose carries no type, no subtype, and no payload, so the
expression is the only condition it can have, and without one the rule answers
for whatever the process happened to say.

Each plain channel is handed to a dialect as one event, and only when the
process ended without a terminal of its own: stderr first, and the plain text
the process wrote to stdout before any envelope only when stderr answered
nothing. They exist for the refusal a CLI makes before it writes anything
structured — a login it will not accept, an API nothing reaches — which both
built-in dialects, Claude Code and Codex, read as `unauthenticated` and
`unreachable` and nothing else. A declared dialect reads either only through a
rule that names the channel:

```yaml
        - answer: unauthenticated
          channel: stderr
          match: '(?i)not signed in'
        - answer: unauthenticated
          channel: stdout
          match: '(?i)not signed in'
```

A terminal the provider did write is never second-guessed by what it said as
prose, so a rule on either plain channel cannot change the answer to any
invocation that ended the way the provider ends one. Which channel an
`unauthenticated` or `unreachable` answer came on is recorded beside the wait it
earned — on the run and on the product's outage record — as evidence rather
than as anything the harness acts on. A refusal read off `stdout` is the
provider having written prose where its stream should have been, which on the
Claude Code adapter is also a stream that would otherwise have failed to
decode: the decode error is not the invocation's failure when the lines that
failed to decode were the refusal.

A field the provider omits is *absent* rather than false, and a rule matching
something absent matches nothing. That is the safe direction — what it costs is a
refusal yoyo keeps failing on, and what the other direction costs is a wait
nobody can justify.

### What is not expressible

A reset time quoted in human local time — `resets 8:30pm (America/Los_Angeles)` —
cannot be read by a declarative rule today, because none of the three formats
covers a wall-clock time plus a zone plus an implied date. A limit announced that
way is still reported as a limit; its reset time is simply unknown, so yoyo polls
on the interval rather than waiting to a deadline. If your provider only ever
states reset times that way, say so — it is the clearest case for a fourth
format.

## Tool calls yoyo did not expect

Every adapter reads the tool calls in its provider's stream into one shape —
which tool, what kind of thing it does (reads files, runs commands, changes
files, reaches the network, is served from outside the provider, hands work to
another agent, keeps notes inside the session, or reaches outside the invocation
such as scheduling a job or switching worktrees), the call it was made inside if
any, and whether it ran, failed,
was refused, or was started with no result seen. A call reported twice, as a
start and a completion or as a replay, is one call. Arguments are never kept.

Each adapter also says what tool access it launched the session under:

| Who | Claude Code | Codex |
|---|---|---|
| Developer | its tools: reading, commands, and edits in the worktree | the same, under the developer's sandbox |
| Reviewer | read-only inspection: reads and the read-only Git commands | read-only inspection under the read-only sandbox |
| Product manager, architect, development manager, program manager | no tools at all, and no file read for an `@` in the prompt | read-only inspection under the read-only sandbox, which is all Codex can be narrowed to |

Read-only inspection also allows keeping a plan or a list of tasks inside the
session, which touches nothing outside it. A developer's tools include Claude
Code's task list, reading and stopping its own background commands, and loading
a skill; the network, other agents unless the run was given sub-agents, and
anything that reaches outside the invocation are no role's. Each tool name
Claude Code offers a recorded developer session has a deliberate kind, and a
test fails on one that has none, so a renamed tool is a failing test rather
than a false ERROR.

Every invocation — developer runs, per-item and branch reviews, conversation
turns, scheduled turns, exchanges between roles, and side threads, fresh or
resumed — has its calls compared with that access. A call the access does not
permit is filed as a critical report from the harness that begins
`ERROR: unexpected tool use.` and names the role, the provider, the run,
conversation, side thread, exchange, or branch review it belongs to, the
invocation and its session, where in that record's event log the turn began, and
the tool and its call. A refused call is said as refused, never as one that ran.
Like every critical report it appears in `yoyo status`, on the dashboard, and in
the Slack channel, and it is also printed, as soon as it is filed, on the
standard error of the command that made the invocation — `yoyo chat`, a run in
the foreground, or `yoyo review` — so a person watching sees it there. An
exchange's report names its round and the role that asked; a side thread's names
its turn and the conversation it is held beside. One call is one report however
often it is seen again.

A call to an MCP server or a connector is never expected. Every role is launched
with none ([above](#capability-validation)), and the calls the harness makes for
a role run in its own process and never appear in a provider's stream. So the
report for one also says that a server reached the session and that somebody
has to find out how it got there. A test sends such a call through each adapter
for every role and checks that the report is filed.

A call to a tool named after one of the harness's own blocks — any name opening
with `yoyodyne-`, such as `yoyodyne-artifact` or `yoyodyne-memory`, with hyphens
or underscores — is not a tool at all: it is a role that meant to write that
block as text in its reply. The Claude Code adapter keeps what such a call was
handed, redacted and cut at 64 KiB, and keeps no other call's input. The harness
applies nothing from the call; a write reaches it only as a block in the reply.
In a conversation turn and in a review, the call's content is handed back to the
role in a further turn of the same message, or a resumed turn of the reviewer's
own session, telling it to send the block as text. A reply that already carries
the block beside the call is not handed back, and neither is a reviewer's call
in a review whose reviewer may be started only once, such as a reviewer
fallback or a merge queue comparison review. A turn the call was handed back in that fails never reached the role, so
the call is recorded as not handed back, with the failure as the reason. The
event log records the hand-back
as `block_call.handed_back` and what came of it as `block_call.settled`, and the
report on the call is filed only then: an error saying the block was not resent,
or why it could not be handed back, or a warning beginning
`Unexpected tool use, corrected by the role.` where it was resent. Anywhere else,
such as a developer run, the call is reported at once as any other unexpected
call is, described as a block rather than a tool.

Codex calls are read from both of its output formats. In the format current
versions write, a call is an item — `command_execution`, `file_change`,
`mcp_tool_call`, `web_search`, `todo_list`, or `collab_tool_call` — started,
possibly updated, and completed under one item id; the names, fields, and
statuses are the ones the codex-cli 0.164.0 executable declares, because no
recorded stream here carries a tool item yet. A `declined` item is a refusal,
and so is a failed command whose output is the sandbox's refusal ("Operation
not permitted", "Read-only file system", and the like); any other failure is a
failure. Codex numbers its items afresh in every invocation, so its calls are
told apart by invocation as well as by id. A call Code Mode makes from the code
it runs arrives as an item of its own and is checked like any other, but Codex's
output does not say which block of code made it, so that is not recorded.

Claude Code also writes a `tool_progress` event while a call is running: a long
command's elapsed time, a heartbeat, or a sub-agent's retry. Each names the call
it reports on, in the fields the Claude Code 2.1.321 executable declares for the
event. Progress on a call the stream already showed is that same call and adds
nothing. Progress naming a call the stream has not shown is recorded as that
call, once however often it arrives, and checked like any other. A call a
script tool makes from inside its run, which the event carries as `inner_call`,
is recorded inside the script's call.

What an adapter could not read is said rather than read as no tool use. A stream
event or content block the adapter does not recognise, a result for a call whose
start never arrived, or an adapter that does not read tool calls at all, becomes
one warning for the invocation beginning `Tool use not fully observed.`, naming
what could not be seen. On Codex that is any item type outside the list above;
on Claude Code it includes a `tool_progress` event that names no call or whose
fields cannot be read.

This is reporting only. It blocks nothing, cancels nothing, retries nothing, and
changes no permission; the invocation ends exactly as it would have, with the
same verdict and the same eligibility to be integrated. The sandboxes and tool
lists above are what stop a tool, and they are unchanged. The comparison lives in
`internal/tooluse`, and the shared shape in `internal/backend/toolcalls.go`.

## What a new adapter owes

An adapter is Go code and a change to yoyo rather than to a configuration, and
what it owes before it can be called complete is one suite: every adapter
classifies the same provider conditions the same way.

The conditions are named once, in terms no provider owns — capacity exhausted, a
model the provider has not got, an account it will not accept, a network
failure, and a refusal that judged the work rather than the environment — and
each adapter supplies its own provider's words for each of them. What the suite
asserts is not that the words match, which they never will, but that the harness
is left holding the same answer whichever adapter met the condition: a window to
wait for, another model to ask for, another attempt to make, or a refusal that
stands.

Two things make it a gate rather than a checklist. It puts the samples through
the adapter rather than the dialect, so an adapter that reads a condition
correctly and loses it on the way to the result fails just as one that misreads
it does. And an adapter this build ships with no cases beside it fails by being
absent, so a new adapter arrives as a failing test naming what it owes rather
than as a provider nobody ever asked how it reads a refusal.

The same suite fails an adapter that does not report the tool calls its stream
showed and the tool access it launched the session under, whichever way the
invocation ended, so an adapter cannot leave unexpected tool use unwatched.

A declared provider is not a new adapter and owes nothing here: it rides on the
adapter it named, and its rules are checked where your configuration loads. What
the suite protects for you is the adapter underneath it — a dialect this build
ships and yours reads a condition differently is exactly the divergence it
exists to catch, and the case sets are where a provider's real words are written
down.

## Where the contract lives in the code

`internal/backend/contract.go` is the contract itself: the answers, the
observation a dialect returns, and `ReadReset`, which is the single place the
unknown and past-reset cases are decided. `internal/backend/declarative.go` is
the rule format on this page. `internal/backend/registry.go` holds the built-in
descriptions and turns a declaration into one. `internal/backend/claudecode/dialect.go`
and `internal/backend/codex/dialect.go` are the two built-in dialects, each one
implementation of the same contract and neither given special treatment above it
— the adapter beside each takes whichever dialect it is handed, which is how a
declared one comes to read a real stream.
`internal/backend/conformance` is the suite above: the conditions, the answer
each one must leave the harness holding, and every shipped adapter's own words
for them.
`internal/cli/provider.go` is where the backend an agent named is resolved into
the adapter that runs it.
