---
id: what-a-provider-session-is-held-to
kind: guide
title: 'What a provider session is held to: tool access, personal settings, and tool calls'
covers:
    - internal/backend/claudecode
    - internal/backend/codex
    - internal/backend/toolcalls.go
checked_at: 02fe427230b9acc5bd1fce799ded243dfda546ca
built: built
parent: provider-plugins
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-26T07:20:37.440854Z
    reason: 'The guide said arguments are never kept and that the Claude Code adapter keeps no input but a block call''s. The code and provider-adapters keep a second thing: in a session reading a checkout, what each call read (the path opened, the search and where it looked, or the command) is kept so a ruling can cite it. Both sentences now say so.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-26T07:20:37.440854Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 102, for document-102.1 under the automatic approval policy
---
# What a provider session is held to

Part of: overview > provider-adapters > provider-plugins

For someone deciding which provider runs a role, or checking what a provider
session can reach. It answers which roles a provider may serve and what tool
access each is held to, what effort a Codex agent runs at, which of the
account's own skills, settings, memory, and instruction files a session is
given, how the harness checks that a developer's Claude Code settings took
effect before starting it, and what is reported when a session uses a tool its
role was not given. [Provider plugins](provider-plugins.md) says where yoyo
finds a provider's program, what it needs to read from a provider, and how to
declare one of your own.

## Capability validation

A declared provider states which roles it serves and which kinds of tool access
it can hold them to. Both are checked when configuration loads, before any work
is assigned. The same check applies to built-in providers.

The two kinds of tool access are:

- `read-only` — the agent may reason over supplied evidence and inspect the local
  repository without changing it. Every role but the developer needs this.
  Claude Code gives the management roles no tools, except the architect's
  conversation reading its clean checkout of the target branch, which is given
  the reviewer's reading tools over that checkout. The reviewer gets only file
  read and search inside its worktree and read-only Git commands in a sandbox
  that refuses writes to the worktree and has no network; Codex permits native
  read-only inspection and disables tool network access and external integrations.
  A Claude Code session with no tools also runs with attachments off
  (`CLAUDE_CODE_DISABLE_ATTACHMENTS=1`, whatever the harness's own environment
  says), because the CLI otherwise reads any file its prompt names with an `@`
  in front and sends it to the model, tools or none, and such a prompt carries
  text the harness did not write.
  Both refuse every role the harness's own `services/` folder
  ([the environment a check runs in](../configuration/check-environment.md#the-environment-a-check-runs-in)).
- `worktree-write` — the agent's work is editing a worktree, and the provider
  must be able to scope writes to it. The developer needs this.

A provider that declares only `read-only` is refused for a developer agent, and
one that declares only `worktree-write` is refused for a reviewer. A declaration
cannot change the launch policy enforced by its compiled adapter.

No role, the developer included, is given the MCP servers the account's own
configuration lists, on either provider. Claude Code starts none from anywhere
([below](#claude-code-settings-memory-skills-connectors-and-instruction-files)).
No Codex role reads the account's own `config.toml`: every invocation runs
under a Codex home the harness makes for the account, whose settings file the
harness writes itself
([below](#codex-skills-plugins-and-instruction-files)). A read-only role also
ignores that file and launches from an empty directory, so it reads no server
list at all. A Codex developer reads the harness's settings file, and Codex
starts every server a file it reads lists as the session opens. So before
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
its environment, its prompt, its instructions file, the directory it starts in,
and the provider home it reads. None of them may carry a server the project declares, a stored
credential, or the project's MCP folder. A server the provider's own files list
may be named only where the adapter turns it off. The test also checks that the
check itself fails on each way a server could get in.

A second test holds the same launches, and the message reader where the
provider can start one, to the rule that only the Slack sink holds a Slack
token (`internal/backend/conformance/slacktokens_test.go`). The two tokens are
in the harness's own environment, under their own names and under another, and
in the two files in the services folder the sink reads them from,
`services/secrets/yoyo-slack-bot.<product id>` and
`services/secrets/yoyo-slack-app.<product id>`. The test reads every command the adapter
makes: its environment may carry no `SLACK_` variable, and neither the
environment, the arguments, the prompt, nor any file in the folders the
command starts in, names, or the harness keeps for the session may carry
either token or anything shaped like a Slack token. Those two files,
which the harness writes itself, are the only ones left out, because every
session is refused the services folder; nothing else under the home is left
out. A provider this build ships that the test cannot launch fails a
check naming that provider. The test also checks that the check itself fails
on each way a token could get in.

An agent filling a [role definition](../configuration/configuration-roles.md#protected-role-definitions)
is checked against the access its definition holds it to. That is its shipped
role's, except that a developer whose definition removed `worktree.mutate` is
held `read-only` — so a provider declaring only `worktree-write` is refused for
it — and both adapters run it as they run a read-only role. No definition makes
a read-only role a writer, and an invocation asking for wider access than its
role has is refused before the provider starts.

Both built-ins declare both kinds of access. For read-only roles, the Codex
adapter fixes its read-only permission profile, which writes nothing and has
the network off, and `approval_policy="never"` on fresh and resumed invocations
([what each Codex profile permits](../configuration/check-environment.md#the-environment-a-check-runs-in)). It ignores user configuration and execution-policy rules,
launches from an empty temporary directory outside the repository, and supplies
the repository's absolute path in the prompt. Project configuration cannot add
MCP servers through the inspected repository. The adapter disables apps, plugins,
hooks, browser and computer use, image generation, automatic skill dependencies,
subagents, and other external integrations. Authentication remains the
account's own: the home a run is given links the account's `auth.json`, and the
harness does not copy credentials. A model service declared only in the
account's `config.toml` is not used by any role; a project declares one in its
`codex.model_provider` setting instead
([the configuration guide](../configuration/agent-models.md#skills-and-instruction-files-a-codex-role-is-given)),
which a read-only role is given on its command line. Native session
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
[configuration](../configuration/recovery.md#serving-a-turn-from-a-permitted-alternate-model).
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
An omitted or empty effort passes no effort override at all. No role reads the
account's Codex configuration, as described above, so an agent with no effort
runs at Codex's built-in level for its model, not the level in the account's
`~/.codex/config.toml`. To run such an
agent higher, set `effort` on it in the project configuration. Explicit effort
overrides Codex settings.

The accepted levels are model-specific. In codex-cli **0.159.2**, the bundled
catalog advertises `low`, `medium`, `high`, `xhigh`, `max`, and `ultra` for Astra,
Sol 6.1, Sol 6, Sol 5.6, Terra 5.6, and both Daybreak selectors. Luna 6, Luna 5.6,
and `codex-auto-review` stop at `max`; `gpt-5.5` stops at `xhigh`. Defaults are
`low` for Astra, Sol 6.1, Sol 5.6, and Daybreak Blue, and `medium` for the rest.
The [configuration guide](../configuration/agent-models.md#an-agents-effort-level) lists exact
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
[the configuration guide](../configuration/agent-models.md#skills-and-instruction-files-a-codex-role-is-given).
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
  Nothing turns off everything else the account's `config.toml` can say either:
  MCP servers, approval and sandbox settings, profiles, trusted projects,
  instruction settings, and whatever a later Codex release adds. So no
  invocation runs under the account's own home. Every one, whatever its role,
  runs under a home the harness makes for the account in its state directory,
  `codex-homes/<alias>/`, with `codex-homes/default/` for the default account.
  It sits beside the `accounts/` folder and never inside it, because
  `accounts/<alias>/` is where every account but the default one signs in, and
  that folder is the account's own. It holds:
  - a `config.toml` the harness writes itself. It says how runs reach their
    model, from the project's `codex.model_provider` setting where there is one,
    and nothing else: the model, the permission profile and the approval
    setting are on each invocation's command line;
  - a link to the account's `auth.json`, so a login Codex refreshes during a
    run is written to the account's own file;
  - a link to the account's `sessions` folder, where Codex keeps the record of
    each session and finds it again to resume one.

  Nothing else of the account's home is linked, and nothing is written there or
  under `~/.codex`: an entry the account does not have is not linked, and an
  account with no `sessions` folder leaves the made home to keep its own. The
  made home has the same path for every invocation under that account and is
  never removed, because Codex records where each session is kept by its path
  under the home it ran in, and a resume looks it up there: a home with a new
  path each time leaves the next turn failing with "no rollout found". What
  Codex creates in it beside the links, such as the databases in which it
  indexes its sessions, stays there for the next turn. A session an earlier
  build started was kept in the account's `sessions` folder, whether that build
  ran under the account's own home or under the `.yoyodyne-codex-home` it made
  inside it, so it still resumes from the new home through the link, with the
  login the account already holds. That earlier made home is left where it is. A login Codex keeps
  somewhere other than `auth.json`, such as the system keychain because the
  account's `config.toml` asked for it, is not reached; sign the account in so
  its login is kept in `auth.json`.
- `--config developer_instructions=""` empties that setting on every turn, for
  a value given any other way.

The repository's own `AGENTS.md` in a developer's worktree is not personal and
is still read. Hooks, browser and computer use, and the other integrations the
read-only roles disable are unchanged by this; so is the effort rule above. A
developer's turn reads the settings file the harness wrote, and any MCP server
a file it reads lists is still turned off by name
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
an invocation under the made home is written to the account's own file. That
Codex signs in and resumes a session under a home holding only the harness's
settings file and those two links has not been seen against an installed CLI:
the adapter's tests use a stand-in for Codex, and the tests that ask the
installed CLI skip where Codex is not installed. The
recorded help in `internal/backend/codex/testdata/cli-help` was taken from
0.159.2 and is the same, byte for byte, as 0.160.0's; it lists `--config` and
`--disable` on `exec`, and every invocation is checked against it.

## Claude Code settings, memory, skills, connectors, and instruction files

A harness Claude Code invocation loads none of the settings, memory, skills,
plugins, MCP servers, claude.ai connectors, or instruction files of the account
it runs under unless the project names them. That holds for every role, on
fresh and resumed invocations, for runs, conversations, and recurring passes. A
project names skills and instruction files in its `claude_code` section; see
[the configuration guide](../configuration/agent-models.md#settings-memory-skills-connectors-and-instruction-files-a-claude-code-role-is-given).
The harness reads each named file and adds it to the role's standing
instructions itself. Plugins, MCP servers, and connectors cannot be named.

The CLI finds these on its own, so every invocation carries, whatever its role:

- `--setting-sources` naming which settings files are read: `project` for a
  developer, which is its worktree's checked-in `.claude/settings.json` and
  `CLAUDE.md`, and nothing for every other role. The user source is never
  named, and it is also what gates the account home's `CLAUDE.md` and rules,
  its skills and agents, the plugins its settings enable, and skill and plugin
  sync from claude.ai. The local source, `settings.local.json` in `.claude` and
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
  `CLAUDE.md` and `CLAUDE.local.md`, and the `CLAUDE.md` and `rules` in `.claude`, of
  every directory above the worktree. The CLI reads `CLAUDE.md` from the working
  directory and every directory above it, so without this a file left in the
  operator's home directory would be read as the project's.

A session's instructions are given to the CLI in a file, named with
`--append-system-prompt-file`, and never as an argument, whatever their size:
Linux refuses to start a program given one argument of 131,072 bytes or more,
and a management role's instructions can be longer than that. The file is
readable only by its owner, in a new folder only its owner can open, in the
system's temporary folder. It is removed when the session ends, however it
ends; a copy left by a harness that was killed is never read again and is left
for the system to clear. A session whose file cannot be written, such as when
the temporary folder is missing or full, is not started, and the error names
the folder and the cause. The record of what a session was sent holds the
instructions themselves, not the file's path.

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
`--settings`. The hook runs the guard in the harness's own executable, named by
its full path, so it does not depend on a `yoyo` being on the run's PATH, which
a scheduler started at login may not have. Where that executable cannot be run
at all, for instance because it was removed after the run started, the hook
refuses every shell command with exit status 2 and says, in the session, that
the notes guard could not run; it never lets a command through unguarded. Claude Code's help says settings that fail validation are silently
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
  running the notes guard, or lists it as disabled, or policy disables every
  hook;
- **the sandbox not running**: `get_sandbox_dialog` says it is unsupported on
  the machine, not enabled, missing something it depends on, or would fall back
  to running a command unconfined;
- **a flag gone**: when the installed version differs from the recorded
  2.1.286, any flag the adapter passes that the installed CLI's own `--help` no
  longer names (the flag for the instructions file is accepted as
  `--append-system-prompt[-file]` too, which is how that help spells it);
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
([the environment a check runs in](../configuration/check-environment.md#the-environment-a-check-runs-in)),
an installation that rejects the required flags fails the invocation
([capability validation](#capability-validation)), and a test asks the
installed CLI how it resolves each profile. Whether a later
Codex would notice a `--config` key it no longer reads is not established, and
nothing checks it yet. What the CLI answered is recorded in
`internal/backend/claudecode/testdata/settings-check`.

## Tool calls yoyo did not expect

Every adapter reads the tool calls in its provider's stream into one shape —
which tool, what kind of thing it does (reads files, runs commands, changes
files, reaches the network, is served from outside the provider, hands work to
another agent, keeps notes inside the session, or reaches outside the invocation
such as scheduling a job or switching worktrees), the call it was made inside if
any, and whether it ran, failed,
was refused, or was started with no result seen. A call reported twice, as a
start and a completion or as a replay, is one call. What a call was handed is
never kept, with two exceptions: what a call named after one of the harness's
blocks carried (below), and, in a session reading a checkout, what each call
read (the file opened, the search and where it looked, or the command line), so
that a ruling can cite what it rests on. Everywhere else arguments are not kept,
because what a call is handed can carry anything the agent read.

Each adapter also says what tool access it launched the session under:

| Who | Claude Code | Codex |
|---|---|---|
| Developer | its tools: reading, commands, and edits in the worktree | the same, under the developer's sandbox |
| Reviewer | read-only inspection: reads and the read-only Git commands | read-only inspection under the read-only sandbox |
| Architect | when it reads its clean checkout of the target branch, the reviewer's reading tools over that checkout (file read and search, and the read-only Git commands); otherwise no tools at all, and no file read for an `@` in the prompt | read-only inspection under the read-only sandbox, as for every architect turn on Codex; no reads of the clean checkout are given, because no Codex profile keeps reads inside one folder, so the turn runs against the repository |
| Product manager, development manager, program manager | no tools at all, and no file read for an `@` in the prompt | read-only inspection under the read-only sandbox, which is all Codex can be narrowed to |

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

A model can also ask for an MCP tool by a name it made up, which no server
serves. Claude Code lists the tools a session starts with, MCP servers' tools
included, and the adapter keeps that list on the result. A call to an MCP tool
that was not on the list, and that Claude Code refused as a tool that does not
exist, is reported instead as a warning beginning
`Unexpected tool use, of a tool the session was never given.`: it names the
tools the session was given and says no server reached it. That is what the
architect's calls to `mcp__yoyodyne__noop` on December 5 and 22, 2026 were
([the diagnosis](../../history/diagnoses/yoyodyne-n94q-unserved-mcp-tool.md)).
A call to an MCP tool the session did list, or one the provider ran, or one from
a provider that lists nothing, such as Codex, is still the critical report. A
test (`internal/backend/conformance/mcp_offered_test.go`) starts each
conversation role and the reviewer with a server registered in the account's
home and in the repository, and checks that the session lists none of its tools.

A call to a tool named after one of the harness's own blocks — any name opening
with `yoyodyne-`, such as `yoyodyne-artifact` or `yoyodyne-memory`, with hyphens
or underscores — is not a tool at all: it is a role that meant to write that
block as text in its reply. So is a call named after a grant a role's
instructions list, such as `artifact.design.mutate` or `work-item.read`: it is
read exactly as a call to that grant's block, comparing the name in lower case
with underscores or hyphens also matching the dots. The table from each grant to
its block is `backend.GrantBlocks` in `internal/backend/toolcalls.go`, and a
test in `internal/toolcatalog` holds every grant the catalog lists to it. Each
role's instructions list these under the heading `Blocks this role may write`,
which opens by saying none of them is a tool to call, and each entry's heading
names what it does and its block before the grant. The Claude Code adapter keeps what such a call was
handed, redacted and cut at 64 KiB; the only other thing it keeps of a call's
arguments is what a call read in a session reading a checkout. The harness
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
report on the call is filed only then: a warning beginning
`Unexpected tool use, corrected by the role.` where it was resent, and, in a
review, an error saying the block was not resent or why it could not be handed
back.

In a conversation, a call whose block did not arrive as text — the reply after
the hand-back left it out, the turn that made the call failed, or the message
ended or ran out of budget before it could be handed back — is kept on the
conversation's record instead: what the call carried, its block, the turn it
was made in, the time, and a short identifier such as `unsent-12.1`. Its report
is a warning beginning `Unexpected tool use, kept until the role writes it.`,
saying nothing is lost yet. Every later turn of the conversation, typed or
recurring, opens with a section showing each kept call whole, outside the
picture, so fitting the turn to its size never shortens it. A kept call is
settled when a later reply writes its block as text and the harness reads it —
for a document block, a document with the id the kept call names — or when the
role drops it with `{"action":"drop-unsent","unsent":"unsent-12.1","reason":"why"}`
in a tracker block; the reason is required, and dropping applies nothing.
Neither files a new report. At most four calls are kept: a fifth replaces the
oldest, which is lost and reported as critical, naming its block, its turn and
its first line, as is a call the harness could not save to the record. The
conversation's log records each as `block_call.kept`, `block_call.written`,
`block_call.dropped` with the reason, and `block_call.replaced`, naming the
block and the turn and saying what happened in plain words. Anywhere else,
such as a developer run, the call is reported at once as any other unexpected
call is, described as a block rather than a tool.

Codex calls are read from both of its output formats. In the format current
versions write, a call is an item — `command_execution`, `file_change`,
`mcp_tool_call`, `web_search`, `todo_list`, or `collab_tool_call` — started,
possibly updated, and completed under one item id; the names, fields, and
statuses are the ones the codex-cli 0.164.0 executable declares. One recorded
stream confirms the shape of a `command_execution` item, from codex-cli
0.180.0-alpha.5.1 against a stand-in model
(`internal/backend/codex/testdata/streams/README.md`); no recording yet carries
any other tool item. A `declined` item is a refusal,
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
