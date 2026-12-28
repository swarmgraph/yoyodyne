---
id: provider-plugins
kind: guide
title: 'Provider plugins: running a provider and declaring a variant of one'
covers:
    - internal/backend
checked_at: 56cdf07802d8c630af06b09e0b3227525e6460a1
built: built
parent: provider-adapters
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-26T05:08:50.391558Z
    reason: The guide said an override that is missing fails with a setup remedy. The code treats a configured binary that is not found as the same missing-program wait as any other missing program, and fails with a setup remedy only for one that is there but cannot be run. Only that sentence changes.
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-26T05:08:50.391558Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 74, for document-74.1 under the automatic approval policy
---
# Provider plugins

Part of: overview > provider-adapters

For someone running yoyo on Claude Code or Codex, or on a fork, proxy, or
variant of either. It answers what has been checked of each provider, where
yoyo finds a provider's program, what yoyo needs to read from a provider, and
how to declare a provider of your own in configuration. [What a provider
session is held to](what-a-provider-session-is-held-to.md) covers the tool
access, settings, and instruction files each role's session is given, and what
is reported when a session uses a tool it was not given.

Yoyo runs agents through a provider — a coding CLI or a harness that speaks to a
model API. Two are in the vocabulary and this build ships an adapter for both:
Claude Code and Codex, which can serve every role. Developers use a worktree-write
sandbox. Reviewers and management roles use read-only access. Claude Code gives
the management roles no tools, with one exception: the architect's conversation
reads a clean checkout of the target branch. A session that reads a directory,
which is the reviewer reading the worktree under review and the architect
reading that checkout, is given the reviewer's reading tools: file read and
search, and a shell that runs only read-only Git commands in its sandbox, with
the directory refused for writing and no network. Codex permits inspection under
a read-only Codex permission profile with network access, escalation, and
external integrations disabled
([capability validation](what-a-provider-session-is-held-to.md#capability-validation)).

The supported Codex CLI is 0.160.0. The stream recordings below were made with
codex-cli 0.159.2 and 0.180.0-alpha.5.1, and none with 0.160.0, so they show
what those versions wrote rather than naming another supported version. They
cover session startup, reconnect notices, a provider reply, token usage, a
completed turn, a turn that ran one shell command, and that session resumed for
a second turn; the turns that ran a command were made against a stand-in model on
the machine rather than the provider. Failed turns and patch and other tool
items still lack recorded streams; see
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
input separately, so their sum is the reported input count. A resumed turn's
`turn.completed` reports the session's running total rather than that turn's
own amount, so the turn's own amount is the difference from the session's last
reading; samples of the harness's own resumed sessions show it
(`internal/backend/codex/testdata/sessions/README.md`). Run, work-item,
role, and overall totals carry those counts. A missing usage object means
“token usage not reported”; a reported count of zero remains a measurement.

Codex reports no dollar price in this stream. `yoyo status`, `yoyo cost`,
`yoyo exchange`, and the dashboard show its tokens with “no cost reported”, and
totals that include priced turns state how many turns have no reported cost. An
exchange round records the same usage and whether a cost was reported. Yoyo does not estimate a price from tokens.
Existing records are read as recorded; this does not recover token counts from
an invocation whose stream did not preserve them.

The `exec --json` stream has no reading of how much of the plan's usage limit
is used. Codex's own session record keeps one beside every usage count, in the
`rate_limits` of each `token_count` line: the limit's name, a `primary` window
with `used_percent`, `window_minutes` (10080 for the weekly window) and
`resets_at` in Unix seconds, and a `secondary` window where there is one. A
redacted sample from one of the harness's own sessions is in
`internal/backend/codex/testdata/sessions/README.md`. When a Codex process ends,
yoyo reads the last such line that turn wrote, in the
`sessions/<year>/<month>/<day>/rollout-<time>-<session id>.jsonl` file under the
home the turn ran in, whose `sessions` folder is the account's own. The percent
used and the reset time go on the turn's or run's event log and into the
product's usage record, and `yoyo status` and the dashboard
[show them](../what-waits-on-you.md#what-is-printed-above-and-under-the-four-lines)
beside Claude Code's. Only the account's own limits (`limit_id` `codex`) are
read. A turn whose session record carries no reading records none, and none is
inferred from token counts. Codex compresses older session records
(`.jsonl.zst`), and yoyo does not read a compressed one: if a turn's record is
already compressed when the turn ends, its event log says the limits could not
be read.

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
`providers.claude-code`; their compiled adapter and capabilities remain active.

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
[what a recurring turn starts from](../conversation/how-fresh-the-picture-is.md#how-fresh-the-conversations-picture-is-and-how-to-refresh-it).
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

An override that names a program that is not there is a wait, as described
below, and one that is there but cannot be run (not executable, or a directory)
fails with a setup remedy; yoyo does not silently select a different
installation of the same provider, and a configured binary is never looked for
in the usual install folders. An agent whose failover names another provider is
served there instead, and the record says why ([an executable that cannot
run](../configuration/recovery.md#serving-a-turn-from-a-permitted-alternate-model)). The adapter retains the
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
login that expired ([waiting out a provider nobody can reach](../waiting-out-a-provider-or-network.md#waiting-out-a-provider-nobody-can-reach)):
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

You sign a Codex account in where you always have: the default account in the
machine's own `~/.codex`, and any other account in `accounts/<alias>/` in the
harness's state folder. Codex runs do not run there.
Each account's runs use a home yoyo makes for it at `codex-homes/<alias>/` in
the state folder, beside `accounts/` and never inside it, with
`codex-homes/default/` for the default account. That home holds a `config.toml`
yoyo writes itself and links to the account's `auth.json` and `sessions`
folder, so a login you already have keeps working and a session started earlier
still resumes. Nothing else in the account's own `config.toml` reaches a run: an
MCP server, an approval or sandbox setting, or a profile set there for your own
use of Codex does nothing to what a run may do. A service other than Codex's
own that runs should reach is declared under `codex.model_provider` in the
project's configuration instead
([what each agent's provider session is given](../configuration/agent-models.md)).

## What yoyo needs from a provider

Not very much, and deliberately so. A provider says a great many things while a
run is going; almost all of it is prose, tool calls, and accounting, and yoyo
acts on none of it. Tool calls are read and reported (see
[Tool calls yoyo did not expect](what-a-provider-session-is-held-to.md#tool-calls-yoyo-did-not-expect)), and reporting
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
  renews in a minute. So both are [a wait that spends nothing](../waiting-out-a-provider-or-network.md#waiting-out-a-provider-nobody-can-reach):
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

See [waiting out a provider usage limit](../waiting-out-a-provider-or-network.md#waiting-out-a-provider-usage-limit)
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

## Writing one

Custom providers go under a top-level `providers:` key in your configuration,
keyed by the backend identifier your agents will name. See
[where the harness looks for the configuration](../configuration/finding-the-configuration.md#discovery)
for where that file lives.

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
| the list after `roles` in the example | The tool access it can hold its roles to: `read-only`, `worktree-write`, or both. |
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

Two things make it a required check rather than a checklist. It puts the samples through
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
