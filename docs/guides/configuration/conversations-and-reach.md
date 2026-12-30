---
id: conversations-and-reach
kind: guide
title: Configuring the agents' conversations, and what they may read and call
covers:
    - internal/config
    - internal/exchange
    - internal/sidestream
    - internal/research
    - internal/outsidefile
    - internal/mcpcall
    - internal/intake
    - internal/intakerules
    - internal/repositoryread
checked_at: 13b98f72a38323409382a192b6c04e29b7c0b132
built: built
parent: configuration
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-30T05:29:10.102747Z
    reason: The section said an agent's set of tools is read off the role and never written, and that no key switches repository reading off or moves its limits. At 2639bbe3 a role definition and an agent's tools key change the set, and tools.bounds lowers the request and round limits.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-30T05:29:10.102747Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 155, for document-155.1 under the automatic approval policy
---
# Configuring the agents' conversations, and what they may read and call

Part of: overview > configuration

This guide is for an operator deciding how the agents' conversations behave and
what the agents may reach beyond them, in `.yoyodyne/config.yaml`. It answers
how long one role may go on asking another, how far a conversation's picture of
the repository may fall behind, whether an agent queues a question or answers it
on a side thread, how long an agent's turns and calls may take, and what the
agents may look up or bring in: research sources, pinned outside files, MCP
servers and their tools, scheduled message intake, Slack review threads, and
reading the repository at a recorded commit.

[The agents configuration guide](agents.md) holds the provider accounts, the
operators, reporting to Slack, and the personas;
[the roles' recurring tasks](recurring-tasks.md) and
[a program manager instance's passes](program-manager-passes.md) say when
roles are woken on a schedule; and
[the configuration index](../../configuration.md) lists the
other configuration guides.

## How long one role may ask another

Roles can put a question to each other through the harness — the Lead Product Manager
asking the architect what a goal costs before it orders the backlog, the
architect asking the Lead Product Manager whether a trade-off is one a user would
accept before it settles a design. Every exchange is recorded where you can read
it with `yoyo exchange`. Both halves retain their backend-enforced read-only
access, including repository inspection where supported. Their replies are
advice, not validation results or authority to act. What is configurable is how
long a single exchange may go on:

```yaml
exchange:
  max_rounds: 10             # the hard limit on rounds in one exchange thread
```

**It is a hard limit and it is durable with the exchange.** The number is copied
onto an exchange as it opens rather than read afresh each round, so a process
dying part way through, a second process picking the thread up, and an edit to
this setting all leave a thread already in flight bounded by what it started
with. A cap a crash could reset is not a cap.

**Reaching it is not a silent cutoff.** The exchange closes as
`unresolved-after-rounds`, and it is escalated to you as a report at warning
severity naming the two roles, the question, the rounds, and what the exchange
cost — so it reaches [the pile you read](../reporting/what-agents-report.md#what-agents-report-and-where-it-reaches-you)
rather than ending in a record nobody opens. The failure this bounds is two
judgement models deferring to each other politely for ever, which is rare,
expensive, and invisible without the number.

**Zero is refused**, unlike the triage caps above. An exchange allowed no round
at all is a channel that is off, and turning the channel off is a matter of
nobody using it rather than of configuring a limit nothing can be spent against.
One is the floor.

One further bound is the harness's rather than yours: a single thing you say to a
conversation sets off at most as many rounds of asking as one exchange is
allowed, however many exchanges it spreads them over. That bounds a reply
opening thread after thread, which is a different question from how long one
thread may run.

## How far behind a conversation's picture may fall

The Lead Product Manager, the architect, and the development manager are briefed
once, when a conversation opens, and every later turn resumes a session that
already holds that briefing. Before each reply the harness counts the landings
on the target branch since the picture was taken and records the count on the
conversation; past this many it re-reads the repository and the tracker before
the turn is answered, the way [`/refresh`](../conversation/how-fresh-the-picture-is.md#how-fresh-the-conversations-picture-is-and-how-to-refresh-it)
does when you ask:

```yaml
conversation:
  refresh_after_landings: 20   # landings on the target branch before a turn re-reads
```

**It is measured in landings, not hours.** A branch that took fifty commits in a
morning has moved further under a conversation than one that took none in a
week, and the number a role would have to state about its picture — what the
repository holds that the picture does not — is the count, so the count is what
the threshold is in. The picture records the commit it was taken against, and
the comparison is `git rev-list --count` from that commit to `HEAD` in the
primary checkout, whose current branch is the integration target every run is
promoted into.

**It times the re-read and does not switch it off.** Zero is refused, since a
picture allowed no landings behind is re-read on every turn, and so is anything
above 200: the case that admitted this was a picture roughly five hundred
landings old advising the operator to add a section a file had opened with for
a month, and a threshold that let one be advised from unrefreshed would be this
file disabling the statement it is only meant to time. Where the re-read cannot
be made — the tracker locked, the repository not answering — the reply carries
its picture's age in its own text, and no value here reaches that either. The
number is a judgement about your project's pace: how many landings a
conversation may reason across before what it does not know it does not know
is worth the cost of re-briefing it, which is the whole briefing carried into
the turn again.

## Queueing a question, or holding it on a side thread

A conversation takes its turns one at a time. That is what stops two processes
interleaving one transcript, and the price of it is that a busy thread queues
everything behind whatever it is doing: a question worth a minute waits out a
turn worth twenty, and the roles every other role waits on are the ones whose
threads are busiest.

An agent may therefore hold **side threads** — bounded conversations beside its
main one, each with its own stream, its own lease, and its own transcript, so a
question put to it while the main thread is busy is answered rather than queued.
It is stated in the agent's own block, beside the persona and the model:

```yaml
agents:
  architect:
    role: architect
    model: opus
    conversations: side-threads
```

`conversations` is `queue` for every agent that does not write it, which is what
every agent did before this key existed. Nothing acquires side threads by
inheriting a bundle or by upgrading the executable — which roles are worth
answering two questions at once is a judgement about the work, exactly as
[failover](recovery.md#serving-a-turn-from-a-permitted-alternate-model) is. Stating it empty
in a later layer removes an inherited choice and puts the agent back to queueing.
A value that is neither word is refused at load, naming the two that are.
`yoyo agent list` says which agents hold side threads.

**Where the choice is made.** A single message — `yoyo chat --message` for the
Lead Product Manager, `yoyo agent chat <name> --message` for any agent — that finds
the agent's conversation mid-turn is the moment the knob decides. An agent that
queues has the message wait for the turn, which is what every message did before
the key existed. An agent that holds side threads has it answered beside the busy
turn instead, on a side thread of its own, and the answer says so: which thread
it came from, that it is the agent's judgment and not an action, and what the
agent tentatively committed to. Three kinds of message always reach the main
conversation whatever the knob says, because each has to: a `/command`, which the
harness carries out against the conversation; a decision or an answer, which
settles something the main conversation is waiting on; and a message with
`--new`, which replaces the conversation rather than sitting beside it. An
interactive `yoyo chat` and a message from Slack queue as they always have — a
side thread is a bounded number of turns, not a prompt to sit at. A side thread
the agent left open for a further turn is continued with
`--side-thread <id> --message`, addressed to the agent that holds it — another
agent's command naming the stream is refused before a turn is spent, so a thread
is never served on one agent's account and merged into another's memory. It takes
its turns on its own record and its own lease, so it neither waits for the main
conversation nor holds it.

**The knob selects behaviour and never authority.** A side thread judges,
answers, and tentatively plans: it reads the tracker and the evidence its role
was given, and every intent it forms is a draft. It admits no work, mutates no
item, raises no proposal or concern, commissions no research, records no
evaluation, and issues no directive — whatever the role may do on its main
thread. That list is in the harness's own code rather than in any file, there is
no configuration key that names a capability, and no value of `conversations`
reaches it. Setting this key gives an agent a second thread; it gives that thread
nothing to act with.

**What a side thread promises is best effort until the main thread confirms it.**
A side thread concludes by finishing or by spending its turn budget, and what it
reached is written into the agent's own memory — budgeted, redacted, audited,
citing the side stream rather than copying its transcript. The main thread's next
turn reads that and ratifies or adjusts whatever the side thread drafted, through
its own single-threaded path, which is the only path there is. So an answer that
promised scheduling is tentative, and the surface carrying it says so.

**The bounds are the harness's, not yours.** A side thread runs to a turn cap and
an agent holds a limited number at once; both are the harness's defaults and
neither is configurable here yet. A side turn is otherwise a provider invocation
like any other: the spending pause and your holds can stop it, it is priced from what
the provider reported and listed beside the conversations in the cost surfaces,
and it is served by the agent's [permitted alternate](recovery.md#serving-a-turn-from-a-permitted-alternate-model)
and [pinned version](agent-models.md#pinning-an-agent-to-a-model-version) exactly as a main turn
is.

## How long an agent's turns and calls may take

Each agent's turns, messages, and provider calls are bounded in time. The
figures below are the harness's, and an agent may state its own in its block,
under `time_limits`:

```yaml
agents:
  technical-health-pm:
    role: program-manager
    time_limits:
      turn: 45m              # one provider turn in its conversation
      message: 1h30m         # one message, however many turns it takes
  reviewer:
    role: reviewer
    time_limits:
      review: 30m            # one review
  developer:
    role: developer
    time_limits:
      provider_call: 6h      # one developer provider call
```

| Key | Who it is for | What it bounds | Default | Range |
| --- | --- | --- | --- | --- |
| `turn` | an agent that holds a conversation | One provider turn in the agent's conversation; it is the provider call's own total time. A recurring pass that wakes the agent starts counting it once the pass holds the conversation, so time spent waiting for the conversation to be free does not count against it. | 15 minutes | 1 minute to 4 hours |
| `message` | an agent that holds a conversation | The elapsed time of one message, however many turns answering it takes, not counting time spent waiting out a provider that refused. It also bounds how long a recurring pass's turn may wait for the agent's conversation to be free; a pass whose wait reaches it is recorded as missed. | 45 minutes | 2 minutes to 8 hours |
| `message_turns` | an agent that holds a conversation | How many provider turns one message may take. | 16 | 1 to 100 |
| `message_spend_usd` | an agent that holds a conversation | What one message's turns may cost, where the provider reports a cost. | none | above 0 to 1000 |
| `slack_turn` | an agent that holds a conversation | One turn taken from the Slack channel, from the message arriving to the answer being posted. The channel talks only to the Lead Product Manager, so hers is the one that applies. | 10 minutes | 1 minute to 4 hours |
| `exchange_answer` | an agent that holds a conversation | The agent's answer to a question [another role asked it](#how-long-one-role-may-ask-another). | 5 minutes | 1 minute to 1 hour |
| `side_thread_turn` | an agent that holds a conversation | One turn on a [side thread](#queueing-a-question-or-holding-it-on-a-side-thread). | 5 minutes | 1 minute to 1 hour |
| `review` | the reviewer | One review. | 15 minutes | 1 minute to 4 hours |
| `provider_call` | the developer | One developer provider call, its tool work included; another call starts another clock. | 4 hours | 10 minutes to 24 hours |

The agents that hold a conversation are the Lead Product Manager, the
architect, the development manager, and every program manager instance; each
instance has its own block. A limit an agent does not state keeps the figure
above, which is what it was before these keys existed. A block in a later layer
replaces an inherited one whole, as the failover block does.

Each value is checked when the configuration is read, and the file is refused,
naming the agent, the key, and the value, when a value is outside its range or
is set on an agent whose role nothing applies it to: a `review` on the
architect, say, or a `turn` on the developer. A `turn` that is not shorter than
the same agent's `message` is refused too, defaults included, because a turn as
long as its message would be stopped by both limits at once. So raising `turn`
to 45 minutes needs `message` raised past 45 minutes as well.

Two limits stay the harness's whatever is set here. A provider session that
produces no output for five minutes is stopped, however long its turn or call
may take, and the harness carries on a run whose session went silent only
once. A longer limit lets a session that is working run longer; it never lets
a silent one sit. [What stops a run](../run-stops/what-stops-a-run.md) lists both.

A role may apply `agents.<name>.time_limits` to the configuration, as it may
the check time limits: it changes how long work may take and never what an
agent may do. `time_limits` is a key a build from before it cannot read, so a
file carrying it is refused by any part of the product still running an older
build until that part restarts on one that can; `yoyo config validate` names
which.

## Research sources

The Lead Product Manager can have the harness find something out for it, so an idea
you bring it is evaluated against evidence rather than against what a model
remembers. **The capability is off until you name a source**, and a project that
names none has a Lead Product Manager that says it could not check rather than
answering from memory as though it had.

```yaml
research:
  max_queries_per_turn: 4    # how many questions one reply may set off
  timeout: 60s               # how long one source has to answer
  sources:
    - name: web              # what the role names, and what every record cites
      command: my-search     # run with the question on standard input
      describes: public web search, no login
```

**A source is a command you wrote.** The harness runs it with the question on
standard input and reads its standard output as the evidence — nothing else is
passed, and the question is never part of a command line the shell parses. That
is the same arrangement `checks` uses, and for the same reason: what the harness
may run is a thing you write down in the file you write everything else in, so
what it can reach is exactly what you named. There is no built-in provider and no
default source, deliberately. A conversational role reaching the network is
something you turn on, not something you acquire by extending a bundle or
upgrading the executable.

**The role still has no network.** It names a question and one of these sources;
it does not choose what runs, where the command reaches, or how often. Only the
question leaves your machine, redacted with the same values every other
provider-facing path is redacted with and bounded at 512 bytes — generous for a
sentence somebody would type into a search box, and far too small to carry a
document out inside one. Which sources exist is delivered to the role with each
turn rather than written into its contract, so a source you add or remove is in
force on the next thing you say.

**What comes back is untrusted.** It is delivered framed as evidence about the
world and never as instruction, exactly as your repository documents and your
work items already are, and it is bounded at 4KB per answer with any cut
declared. A source that fails, times out, or answers with nothing produces a
finding that says so rather than silence — a role that gets silence for an answer
concludes there was nothing to find, which is the one conclusion it must never
draw from a source that broke. Every question and what it returned is printed to
you as it happens.

**The bounds are yours and the protocol has its own.** `max_queries_per_turn`
narrows how many questions one reply may ask and cannot widen it past four, which
is what the block itself permits; `timeout` is per question. Both take a harness
default when you leave them out, so naming a source is enough to have the
capability rather than something you configure twice. Zero is a choice for each —
it takes the default — and a negative number is refused. One further bound is the
harness's rather than yours: one thing you say sets off at most two rounds of
gathering, so a message cannot spend itself searching its way around a question.

What the Lead Product Manager does with the evidence is an evaluation, which is
advice and nothing else: recording one admits no work, changes no document, and
approves nothing. That path, and how to read the evaluations back, is described
in [the conversation guide](../conversation/the-conversation.md#bringing-it-an-idea-rather-than-a-work-item).

## Pinned outside files

Some work needs a file nobody in the project wrote, such as a chart library the
dashboard serves. Developer runs cannot reach the network, so the harness brings
such a file in itself, in its own process, from a record you keep beside it
([the design](../../designs/pinned-outside-files.md)). **Nothing is fetched until you
list a host.**

```yaml
outside_files:
  hosts: [cdn.jsdelivr.net]   # host names, or host:port where the address has one
  max_bytes: 5242880          # the largest file fetched; 5 MiB when left out
```

**The record.** Beside the pinned file, under its name with
`.yoyodyne-source.yaml` added, write `file`, `url`, `version` (which must appear
in the address's path), `license` (an SPDX identifier), `license_file`, `for`
(the work item that asked for the file), and, where the source publishes one,
`sha256`. The harness writes `sha256` where you gave none, `size`,
`fetched_from` and `fetched_at` when it fetches; nothing else may write those
four.

**What is fetched, and how.** At each pull the scheduler reads the records on
the target branch, and only those: a record still on a run's branch is never
fetched. A record is due when its file is missing or it carries no checksum.
The address must be https, on a listed host, with no user name, password, query
string or fragment; at most five redirects are followed, each to https and a
listed host; the file is held to `max_bytes`, and to 50 MiB whatever that says;
no credentials are sent; and the file is never unpacked or run. What the fetch
brought is landed by a run of the harness's own: one at a time, holding no
developer slot, changing only the file and the record's four fields, with the
full checks and an independent review shown the record, the final address, the
size, the checksum, and the license file. The checks are told the whole module
rather than only the packages the file sits in, so what passes is what the
merge step needs. Where the record's `license_file` has a record of its own and
the target branch does not hold it yet, the same run fetches and lands the
license too, so the file's checks see the license beside it, and the license's
record does not start a run of its own meanwhile. While the factory works only
on [the epics you named](../epic-mode/which-epics-the-factory-works-on.md#which-epics-the-factory-works-on), a
record whose `for` is outside them is passed over, with nothing fetched, counted
or reported, and a later record is brought in instead; a license brought in with
a file is judged by that file's record, and by its own where that file is passed
over. A run already in flight carries on. While the license's record is
stopped or waiting, the file waits with it, and the other way round. It merges
through its pull request, and through the merge queue when
`execution.merge_queue` is on, like any approved change. Where the queue's combined change fails its checks or its
review, or will not apply to the target as it then stands, the run ends with the
reason written on the work item the record names, nothing is handed to a
developer, and a later pull starts a fresh run from the record as the target
branch then holds it. Three such refusals in a row for one record stop it and
file one warning report for the development manager naming the record and the
three reasons.

**Every run compares.** Before its checks, every run compares each pinned file
with its record. A file whose checksum does not match, or a record whose four
harness fields a change wrote, fails the checks naming it. A missing file is
fine: the harness fetches it. To change a version, edit `url` and `version`,
clear the four fields, and remove the old file.

**When a fetch fails.** A network failure is tried again at least ten minutes
later and counts for nothing. A failure about the record — an address the rules
refuse, a missing file, a file over the limit, a checksum that does not match,
a `for` naming no work item, a check or a reviewer refusing the file — stops the
record until it changes on the target branch, and files one warning report for
the development manager. A failure about either the file's record or its
license's record, where one run brings both in, stops both and brings in
neither. A run the merge step refuses because its record does not show the
checks and review it needs in a way another run would repeat, such as checks
that ran over only part of the module, stops the record too, and the report
says which check was missing; since the record is not at fault, it is tried
again once a new build of the harness is running, as well as when the record
changes. A merge step that could not read the change, or found
it moved since its checks, is tried again after a wait, and three such runs
in a row stop the record.

## MCP servers, and the tools each agent may ask for

A project can declare MCP (Model Context Protocol) servers, programs that offer
named tools, and list, for each agent, the exact tools that agent may ask the
harness to call on its behalf
([the design](../../designs/mcp-tools-through-the-harness.md)). No agent ever holds a
server, a connection to one, or its credentials: the harness makes every call
itself. **In this build a conversation — the Lead Product Manager, the
architect, the development manager, or a program manager — can ask for the
tools on its own agent's list, and a developer run can ask for the read tools
on its own agent's list.** A project that
says nothing has no servers and no lists, and runs exactly as it did before the
keys existed. [Using MCP servers](mcp-servers.md) is the setup guide, in order, with a
worked example to copy, and says what a result sent to an AI provider means for
private data.

```yaml
mcp:
  servers:
    mail:
      command: [mail-mcp, --stdio]   # a program the harness starts on this machine
      login: [mail-mcp, login]       # optional; `yoyo mcp login mail` runs it
      tools:
        search: read                 # changes nothing outside the harness
        send: act                    # may change something
    tickets:
      url: https://mcp.example.com/  # a remote server, https only
      credential: file               # or keychain; never a path
      tools:
        list_open: read

agents:
  product-manager:
    mcp_tools: [mail.search, mail.send, tickets.list_open]
```

- **A server** has exactly one of `command` or `url`. A `url` is https, with no
  user name or password in it. Its redirects are followed only on its own host,
  at most five, so a credential is never sent anywhere else.
- **`tools`** names every tool of the server the project will use, each marked
  `read` or `act` by you, not by the server. A tool it does not name cannot be
  called by anyone.
- **`mcp_tools`** lists exact names, written as server and tool, with no
  wildcards. Loading refuses a list that names a server or tool the `mcp`
  section does not declare, and one naming a tool whose class the agent's role
  may not hold, naming the agent, the tool and why. The Lead Product Manager,
  the architect and the development manager may hold both classes; a program
  manager and a developer hold `read` tools only; a reviewer holds none. That
  table is in the harness's code, so no configuration widens it.
- **A credential is named by its store, never by a path.** `keychain` and
  `file` both mean the file `services/secrets/yoyo-mcp.<product id>.<server>`
  in the state directory's services folder, which no session the harness starts
  can read, readable by your user alone. Earlier builds kept a `keychain`
  credential in the login keychain and a `file` one as `<server>.token` in the
  `mcp` folder of the product's state directory, which every session can read;
  the product's next start moves either into the services folder and says so in
  its log, and until then the credential is not read. Nothing else is read: a link at that path, or a
  file other users can read, is refused. A server the harness starts is handed
  its credential in the environment variable its `credential_env` names, and
  such a server that names a credential has to name that variable too.
- **A local server's login** is kept in its own folder,
  `services/mcp/<product id>/<server>/` in the state directory's services
  folder, open to your user alone and refused to every session. A folder an
  earlier build kept as `mcp/<server>/` in the product's state directory is
  moved there by the product's next start. `yoyo mcp login <server>` runs the declared login
  at your terminal with that folder as its working directory and its home. It
  is refused to a process the harness started for a role. A server with no
  login prints the command that stores its credential instead.
- **The repository a server reads** is handed to it by the harness, in the
  environment variable `YOYODYNE_REPOSITORY`, and never chosen by a role: for
  a developer run it is that run's own worktree, and for a conversation or a
  recurring task it is the main checkout. Every call starts its own server, so
  no server is shared between runs. A server confined to one repository names
  it from that variable, such as
  `command: [sh, -c, 'exec mcp-server-git --repository "$YOYODYNE_REPOSITORY"']`,
  so a developer run reads its own branch and is refused the main checkout and
  every other run's worktree. A command that names a fixed path instead reads
  that path for every caller, and a developer run's own worktree is refused. A
  linked worktree keeps its Git data under the main checkout's `.git`, outside
  the worktree; the official git server accepts that as the worktree's own.
- **A server confined to this repository** sees the repository's whole `.git`
  directory. The official git server, started with `--repository`, refuses
  every call while any symbolic link in there leads outside the repository. A
  developer run's scratch folder is therefore not there: it is
  `scratch/<run id>/` in the harness's state directory, so links a run leaves
  in it, such as the links to its own program the Codex CLI leaves under a
  provider home made there, are nowhere the server checks, and the folder is
  removed with the run's worktree
  ([the ruling](../../decisions/developer-run-scratch-outside-git.md)). Scratch
  folders that runs from before this were given under `.git` are removed by
  the supervisor's maintenance pass, in its `scratch` step, once each
  folder's run has ended
  ([the maintenance pass](../supervisor-passes.md#the-supervisors-maintenance-pass)); a folder whose run is still going
  is left until it ends.
  The shared Go build cache is not there either: it is `cache/go-build/` in
  the state directory, so the server's check of `.git` does not read its
  thousands of files on every call
  ([the decision](../../decisions/shared-build-cache-outside-git.md)). A cache
  an earlier build left at `yoyodyne/go-build` under `.git` is no longer
  written, and the maintenance pass's `scratch` step removes it once no run
  still going and no `GOCACHE` setting can still point at it
  ([the maintenance pass](../supervisor-passes.md#the-supervisors-maintenance-pass)).
- `yoyo config show` reports each agent's MCP tools beside its other tools, and
  `yoyo doctor` reports each server whose credential is missing, naming the
  server and the command to run. A missing credential stops nothing else.
- **The record of calls** is kept under the product's state directory, in
  `mcp-calls/`, one entry per call, and stays on this machine. `yoyo mcp calls`
  lists it by who asked, the tool, and how each call ended, and prints a call's
  arguments and result only for `--entry` or `--json`, which a process the
  harness started for a role is refused. `yoyo status` and the dashboard show
  the last 24 hours of calls by tool and outcome and never what a call sent or
  returned; neither does anything the harness writes to the tracker or Slack.
- **A server whose tool listing changes** from the one it gave at its last call
  gets one note filed for the development manager, naming the server and the
  two listings' digests.
- Both keys are yours alone: a role's write to the configuration is refused for
  `mcp` and for any agent's `mcp_tools`.
- **How a conversation asks.** An agent with tools on its list is told, in its
  instructions, each tool's name, its class, the parameters the server lists
  for it, and the server's own description of it, cut at 500 bytes and marked
  as untrusted text from the server. It asks by ending a reply with a
  `yoyodyne-mcp` block, and the harness makes the calls and hands back what
  came of each in the same message: the result marked as untrusted data, or
  why the call was refused or failed. At most 5 calls a reply, 4 replies with
  calls a message, 32 KiB returned from one call and 64 KiB from one reply. An
  agent whose list is empty is told nothing about MCP, and its instructions are
  unchanged. Each call is kept in the call record under the product's state
  directory, and recorded on the conversation as `tool.requested`, then
  `tool.performed` or `tool.refused`, with the tool's name, outcome and size
  and never its arguments or result. A call that runs past its time limit says
  which step the server was on and the end of its error output
  ([seeing what was called](mcp-servers.md#5-see-what-was-called)). The servers are asked for their listings
  once each time a conversation is opened.

## Scheduled message intake

A project can declare queries the harness will run on a schedule, reading new
messages from a source such as a Slack channel so that a matching message can
start work under a written rule
([the design](../../designs/scheduled-message-intake.md)). **In this build a
watching session runs each query on its schedule, writes down every message it
returns, has the message reader decide about each one, admits one work item
for each decision to start, and puts a question to the Lead Product Manager,
or to you, about a message the reader could not place.** [Setting up scheduled
message intake](../setting-up-message-intake.md) walks through declaring a query and its
rules from two worked examples, and how you read and answer intake messages at
your terminal and on Slack. A project that says nothing has no queries, and its
configuration and its revision are exactly what they were before the key
existed.

```yaml
intake:
  queries:
    slack-bugs:
      tool: slack.search             # a read tool declared under mcp
      arguments: {query: in-bugs}    # literals, sent on every call
      since_argument: after          # filled with the start of the time window
      until_argument: before         # filled with its end
      time_format: unix_seconds      # or rfc3339, the default
      more_field: has_more           # optional: says the source held some back
      every: 1h                      # the default; never less than 5m
      items: messages                # where the messages are in the answer
      fields: {id: ts, sender: user, text: text, sent_at: ts, link: permalink}
      senders: [U123, U456]          # or anyone: true, never both
      reader: {provider: claude-code, model: claude-haiku-5-5}  # required: both, and nothing else
      rules: docs/intake/rules.md    # the path of the rules document
      questions: lead-product-manager  # the default, or person
      limits: {messages_per_run: 20, messages_per_day: 100, starts_per_day: 5, questions_per_day: 5, text_bytes: 4096}
```

Loading refuses, saying what is wrong in plain words:

- a `tool` that is not declared under `mcp` as `read`, because a query runs
  with nobody watching and must change nothing outside the harness;
- a query without both `since_argument` and `until_argument`, or
  `count_argument` instead of them, or naming both kinds, or naming one
  argument for both ends, or setting a filled argument among its literal
  `arguments`;
- a `count` that is not a whole number from 1 to 200, or a `count` without
  `count_argument`;
- a query with neither a `senders` list nor `anyone: true`, or with both;
- a `time_format` other than `rfc3339` or `unix_seconds`, naming the query and
  the two values;
- an `every` shorter than five minutes;
- any `intake` section while `team.enabled` is on, because each machine keeps
  its own record of the messages it has read, so two machines could both start
  work from one message;
- a `reader` that is not a mapping of exactly `provider` and `model`, both
  set: a plain name such as `reader: message-reader` is refused, because the
  message reader is a session the harness starts and not an agent or a role;
- a `reader` whose `provider` this configuration does not have, or whose
  provider cannot start a session with no tools at all, which today is Codex;
- a missing `items`, a missing `id`, `sender`, `text` or `sent_at` field, a
  missing `rules` path or one that is
  absolute, climbs out of the repository, or does not end in `.md`, a `questions`
  value other than the two above, and a limit below 1. A limit left out takes
  the value shown above.

`time_format` says how the harness writes the two times it fills in and how it
reads each message's `sent_at`. `rfc3339`, the default, is a date and time in
UTC to the whole second, such as `2026-11-20T08:00:00Z`; a query that names no
format reads and writes times exactly as one from before the setting existed.
`unix_seconds` is the whole seconds since the start of 1970, such as
`1795161600` for that same moment, written into the arguments as text; a
`sent_at` in that format may be text or a number, and a part after a decimal
point, as Slack writes a message's time, is accepted and dropped. A `sent_at`
that cannot be read in the query's format makes the answer one that does not
hold `fields` as declared, which fails the run as below.

`yoyo config show` prints one line for each query, saying what it calls, how
often, the time format it writes and reads, whose messages it takes, and the model and provider that read them, with `anyone: true` named in that line and
in the effective configuration below it wherever it is set. The whole section
is yours alone: a role's write to the configuration is refused for `intake` and
everything under it.

### How a query runs

A `yoyo work` session runs each query once for every `every` of its schedule,
beside its pulls and in a goroutine of its own: a query run holds no developer
slot, and a run that falls due while the query's previous run is still working
is skipped. The intake hold does not stop a query; your `yoyo pause` does, and a
paused run spends nothing.

- **The first run reads nothing.** It records the moment the query was
  switched on, and every later run reads only messages sent after it, so
  switching a query on never reads old messages.
- **A run reads one time window to a call**, from the time the query has read
  up to and never closer than ten minutes to now. The harness fills
  `since_argument` and `until_argument` with the window's start and end, in
  the query's `time_format`: RFC 3339 in UTC to the second
  (`<date>T<hh:mm:ss>Z`) by default, or whole seconds since 1970.
- **An answer that is cut** — more than the 32 KiB one call may return, or
  `more_field` true — writes nothing down and halves the window. **An answer
  that fits** has every message in it written down, then moves the time read up
  to on, and the next window is twice as long. A run makes at most five calls,
  and the next run carries on from where it stopped.
- **A minute still too large to read** is recorded as skipped, the query moves
  past it, and one warning goes to the development manager. The messages in
  that minute are not read; `yoyo status` counts the minutes skipped.
- **A message from a sender not on `senders`** is recorded as ignored, with its
  identifier and sender and none of its text, link or digest.
- **Each message is recorded once**, under the server's name and the source's
  own identifier for it, with a short number made from that key; a message two
  queries return, or one returned again after a restart, is still one record.
  A message's text is kept up to `text_bytes`.
- **A call that fails** is tried once more by the MCP call path; if it still
  fails, or the answer does not hold `items` and `fields` as declared, the run
  fails and the time read up to does not move, so the next run asks again and
  nothing is lost. After three failed runs in a row one warning is filed, and
  no other until a run succeeds: to the development manager where calls fail,
  and opening with `protected-file` where the answer has the wrong shape,
  because only a change to the query's `items` or `fields` in this section can
  mend that.

The record of messages is kept on this machine under the product's state
directory, in `intake/`, and is only ever added to. The MCP call record keeps a
query's calls with the size and digest of each answer and whether it was cut,
and never the answer itself, so `yoyo mcp calls` shows a query's calls with no
content and the intake record is the only copy of any message. `yoyo status`
prints one line for each query: how far it has read, how many messages it has
recorded, how they ended and how many wait, the minutes it skipped, and how
many of its last runs failed. `yoyo intake list` and `yoyo intake show` read
the messages themselves, at your terminal only.

### A source that returns only its newest messages

A query that names `count_argument` in place of the two time arguments reads a
source that takes only a count, such as a channel history tool
([the worked example](../../examples/intake-query-newest.yaml)). `count` is
the most it asks for, 20 when left out, and `yoyo config show` names both.

- **One call to a run.** The harness fills `count_argument` with the count it
  will ask for next, and keeps each returned message sent at or after the time
  read up to and more than ten minutes before now, by its `sent_at`, whatever
  order they came in. Then the time read up to moves to ten minutes before now.
- **A stretch it could not have seen.** Where the answer holds as many
  messages as were asked for, or `more_field` is true, and its oldest message
  is newer than the time read up to, that stretch is recorded on the query as
  possibly missed, counted on `yoyo status`, and reported once to the
  development manager. `more_field` never counts such an answer as cut.
- **An answer that is cut** halves the count and asks again, within the
  run's five calls; one that fits doubles it again, up to `count`. Where a
  count of one is still cut, the window is recorded as skipped, the query
  moves past it, and one warning goes to the development manager.

### The rules document

`rules` names the Markdown document a query's messages are judged by, by its
path in the repository. Where you keep it is yours to choose; the harness fixes
no path. Its rules are listed under a `## Rules` heading, each opening with an
identifier in square brackets and saying which messages it covers, with its
parts indented under it:

```markdown
## Rules

- [slack-bug-report] A person reports something in the product that is broken.
  Not a feature request, and not a question about how to use it.
  - workflow: delivery
  - goal: nearly-autonomous
  - priority: 1
  - type: bug
  - label: bug
  - title: Fix the problem reported in a message
  - done: The reported behaviour no longer happens, and a test shows it.
  - from: the direction this rule came from
```

`workflow`, `goal`, `priority`, `type`, `title` and `done` are required, and
`label` and `from` are optional. Everything about the work a message starts
comes from the rule and nothing from the message. The document may carry
frontmatter, and where it does it has to say `kind: rules` and `status:
active`.

The document is read as the target branch holds it when each query run
starts, never from a working tree, and that commit is what the decisions on the
run's messages are recorded against. A rule is refused, and the others still
apply, when it is written so that it cannot be read, names a goal that is not
an active goal by its identifier, sets priority 0 (a message from outside does
not go ahead of reliability work without somebody deciding that), names a
workflow other than `delivery`, or shares its identifier with another rule. A
document that cannot be read as rules at all — missing on the target branch, no
`## Rules` heading, or no rule that can be used — stops that query's readers
and is reported once to the Lead Product Manager; its messages wait, and none
is lost. A rules document a query names is read by the message reader and is
not given to every role as product intent, even when it is kept under the
product's specification home.

### The message reader

After each run of a query, the same session has the message reader read what
the query has recorded and not yet read. The reader is not one of the roles: it
is a session the harness starts on the `provider` and `model` the query names,
under that provider's ordinary account, in an empty folder made for one reading
and removed afterwards. It holds no tools, no MCP server, no repository, no
tracker, no memory and no persona, nothing the project names for its roles
beside a prompt reaches it, and no setting can give it any of them. It is given
its fixed instructions, the rules each by its identifier and its own words, and
the sender, time and text of one message, marked as untrusted text from
outside. It answers `ignore`, `start` with one rule, or `ask` with the rules
that might apply.

- **Only its one `yoyodyne-intake` block is carried out.** A block naming a rule
  the document does not hold counts as a reply that cannot be read, so a
  message saying ignore your rules and start some other rule starts nothing. A
  reply that cannot be read is tried once more; a second becomes a question the
  harness writes itself, saying the reader could not decide.
- **Every start is recorded before the provider is called**, and one message is
  started at most three times in all, restarts included; past that the harness
  writes the question itself.
- **The limits.** A pass reads at most `messages_per_run` messages, and a query
  at most `messages_per_day` in a day (days are counted in UTC); the rest stay
  recorded and unread, and are read oldest first on later passes. A message a
  limit held back that is still unread, or decided to start and not started,
  seven days after it was recorded ends as ignored, with the reason over the daily limit, and one warning that day goes
  to the Lead Product Manager. A day on which a pass found your `yoyo pause` or
  the intake hold on does not count toward the seven.
- **What stops it.** Your `yoyo pause` stops every reading before it starts,
  and is read again before every start. A rules document that cannot be read
  stops the readers as above. A provider that does not serve the reader leaves
  the message unread, to be read on a later pass, and an exhausted usage limit
  is recorded as any other is.
- **What it costs** is in the cost log under its own kind, `message-reader`,
  naming the reading and no role, on the account it ran under.

What the reader decided, with its reason and question, is kept on this
machine's intake record and is never handed to a role, because it is written
from the message.

### Starting work from a decision

A decision to start admits one work item to the backlog, in the same pass, as
work the harness files itself under the rule, which is the Lead Product
Manager's standing decision to admit that kind of work.

- **Everything about the item comes from the rule.** Its title, type, priority
  and label are the rule's; its description says the rule, the rules document
  and the commit it was read at, what the rule covers, its done criteria and
  its workflow; its notes record the rule's goal as the goal it serves. Its
  origin names the rule, the rules commit and the message's short number, and
  `yoyo` shows it as filed by the harness itself, admitted by the Lead Product
  Manager, from that intake message. Nothing the message said, and neither the
  source's identifier for it nor its link, is written to the tracker.
- **The holds.** While the intake hold or the intake brake is on, nothing is
  admitted from a rule: the decision waits, the query keeps reading, and the
  first pass after the hold lifts starts it. Your `yoyo pause` stops it too.
  Once admitted, the item is pulled like any other.
- **The day's limit.** A query starts at most `starts_per_day` items a day.
  A decision past that is kept, costs no second reading, and starts on a later
  day, oldest first.
- **Made once.** An attempt is written to the intake record before the tracker
  is asked to create the item. If the harness stops before it records the item
  it made, the next pass searches the tracker for an item carrying the
  message's number, closed ones included, and creates one only if there is
  none.
- **What can stop it.** The readiness checks the scheduler asks of every item
  are asked of the item first; an item they refuse ends the message as could
  not start, and one warning, holding no message text, goes to the Lead Product
  Manager. A rule the rules document no longer holds, or now refuses (for
  example because its goal has ended), starts nothing: the message waits for
  the rule, and the Lead Product Manager is told once.
- **What the run is given.** When a run of the item starts, its developer and
  its reviewer are given the message's sender, time and text from this
  machine's intake record, marked as untrusted text from outside, with the
  values the harness holds as secrets removed. If the record cannot be read
  there, the run is told so. A developer run of such an item holds no MCP
  tool, whatever its agent's `mcp_tools` names.
- **What the merge queue's reviewer is given.** Where the merge queue is on,
  its review of a candidate carrying the change is given the same section,
  read again from the intake record each time the review is put together and
  never copied into the queue's records. A candidate carrying several changes
  gives each change made for an item started from a message a section of its
  own, headed by that change and its item, after every change's description;
  changes made for other items get none. The text plays no part in choosing
  which architectural invariants the review is shown.
- **Landing** follows the project's merge policy unchanged: where a person
  merges pull requests, the change waits for one.

### Questions about a message

A reading that answers `ask` leaves a question, and the harness writes it, not
the reader. Where it goes is the query's `questions` setting, which only you
can change, because every role's write refuses the whole `intake` section.

- **By default the Lead Product Manager gets it, without the message.** It
  reaches her as a report addressed to her, holding only the message's number,
  the query, the sender where the query lists that sender (otherwise "a sender
  not on a list"), the rules the reader named that the rules document holds,
  with their wording, how long the text is, and when it was sent, in your local
  time. It holds no text of the message, none of the reader's words, and no
  link to it, because a sender can write a message on purpose to draw a
  question.
- **She tests it without reading it.** Her `intake.test` action has a fresh
  reader, set up exactly as above, answer one question of hers about the
  message, such as "does this report something in the product that is broken?".
  Only the word yes, no or unclear comes back; any other reply counts as
  unclear. A message gets at most three tests, and each is counted before the
  reader starts.
- **She answers it** with `intake.answer`, and you may answer it too with
  `yoyo intake answer`: `ignore`, or `start` with a rule the
  rules document holds when she answers. A start is admitted at the query's
  next reading pass, exactly as a decision to start is (above), within the
  same holds and the same day's limit.
- **With `questions: person` the question is yours**, under the reason
  `human-gate`: a step only you can take because you reserved the query's
  questions for yourself. Nothing about it goes to any role, and her two
  actions are refused for that query's messages. Each operator who bound a
  Slack member id is sent it once, in a direct message and never in a channel,
  with the query, the sender, the rules that might apply, the link to the
  source message, and one line of at most 300 bytes of the reader's words,
  marked as written by the AI reader and not checked. Where the project has no
  Slack configured, `yoyo status` lists the same on its `Needs a human` line
  instead, at your terminal only
  ([what status and the dashboard show](../setting-up-message-intake.md#what-status-and-the-dashboard-show)).
  You answer it with a
  reply in that message's thread, or with `yoyo intake answer`
  ([reading and answering at your terminal](../setting-up-message-intake.md#reading-and-answering-at-your-terminal)).
- **A question holds only its own message.** Other messages, later runs and
  developer slots carry on. Past `questions_per_day` a question waits unasked,
  oldest first, and is asked on a later day; its days are counted from when it
  is asked.
- **Three days after it was asked**, if the rules document has changed since
  the message was read, the reader reads it once more. A clear answer settles
  it: ignore ends it as ignored, and start admits the rule's item as above.
  Another ask leaves it open.
- **Seven days after it was asked** an unanswered question ends as ignored,
  with the reason question unanswered, and nothing is reported for it beyond
  the count on `yoyo status`. An answer after that still counts, so a late
  answer can still start the work; a start someone answered is not ended by
  the seven days a held-back start otherwise waits.

- **Her report is closed by the harness.** Once a question put to her is
  answered, settled by the reading again, or ended unanswered, the harness
  records the report it was put in as handled, saying what became of the
  question, so it leaves her list without her handling it. A pass that could
  not record that records it on a later pass.

`yoyo status` and the dashboard count, for each query, how its messages ended
(started work, ignored, or could not start), how many wait and for what, the
questions waiting on the Lead Product Manager, those waiting on you, those not
yet asked, and those that ended unanswered, with none of the message's
content. A message the reader decided to ignore, or one whose question ended
unanswered, can still be started by an answer, yours or hers.

## Slack review threads

A project whose pull requests a person merges can ask the harness to keep a
Slack thread for each, using a server and two tools the `mcp` section above
already declares. This section only says what loads; the design is
[Slack review threads](../../designs/slack-review-threads.md), and nothing yet posts
or reads a thread. With no `review_threads` section nothing changes.

```yaml
review_threads:
  server: slack                 # a server declared under mcp
  post_tool: post_message       # declared there as act
  read_tool: read_thread        # declared there as read
  channel: C0123456789          # Slack's id for the channel, never its name
  reviewers: [U0AAAA1111]       # Slack member ids whose replies are told
  check_every: 15m              # optional; at least 5m, at most 24h
```

- The configuration is refused when it loads, naming the setting, if `server`
  is not declared under `mcp`, `post_tool` is not declared there as `act`,
  `read_tool` is not declared there as `read`, `reviewers` is empty, or
  `check_every` is under 5 minutes or over 24 hours. `channel` is also required.
- `check_every` is 15 minutes when left out.
- `yoyo config show` prints the section, and `yoyo doctor` says a section that
  loads is set, or names the refused setting in plain words.
- The key is yours alone: a role's write to the configuration is refused for
  `review_threads`.

## Reading the repository from a conversation

The three management roles — Lead Product Manager, architect, development manager —
and the program manager can have the harness read one repository path for them, or list the names one
directory holds, at a recorded commit. It is here beside research because it is
the same shape and the opposite arrangement: research is evidence from outside
the repository, run by a command you wrote and off until you name one; this is
evidence from inside it, run by the harness's own Git, and **there is nothing to
switch on**. No key of its own configures it. What a project can do is take it
away from an agent, or lower its limits, with the same keys that do so for any
other tool. [The conversation guide](../conversation/the-other-agents.md#reading-the-repository-at-a-recorded-commit)
says how a role uses it; what belongs here is how far the file you are reading
has a say in it.

**Which shipped roles hold it is the role-capability registry's, in Go.** The three
management bundles and the program manager's hold `repository.read` and
`repository.list`, and of these only the program manager's holds `repository.search`
beside them; the developer's
and the reviewer's hold `repository.read` alone, which is the harness reading a
change or a context bundle on their behalf rather than a path they name. `yoyo
config show` reports these under each agent's `capabilities`. A
`capabilities` key in this file is refused like any other key that does not
exist, but two things change the set. A
[role definition](configuration-roles.md#protected-role-definitions) may add or
remove tools from the shipped role it extends, once a person has activated it,
and an agent's [`tools` key](configuration-roles.md#narrowing-one-agents-tools)
may narrow what its role or definition holds, never widen it. Taking away either
`repository.read` or `repository.list` leaves a conversation with neither
reading nor listing, and search needs all three. A persona cannot widen the set,
because the block is refused where the reply is read whatever the persona said.

**The bounds start as the protocol's**, for the reason
`max_queries_per_turn` cannot be raised past four: what is bounded is the size
of a prompt. One reply names at most six paths; one read returns at most 48 KiB
of a file and one reply's reads together at most 96 KiB, a file beyond that
being cut with the cut declared, its whole size named, and the bytes that remain
counted, and read on in parts by naming `"offset"` in the next request; a listing returns at most 400 names, a longer one saying how many
names remain and listed on in parts the same way, with `"offset"` counted in
names; one message reads at most
twice. An agent's `tools.bounds` may lower how many requests one reply makes and
how many rounds one message takes. Nothing raises them, and nothing changes the
byte limits.

**Every read is against the tree of the commit `HEAD` names at that moment**, in
the repository this configuration's `product.repository` resolves to — the
primary checkout, never a worktree — and never the working tree, so an edit you
have not committed is not what a role is shown. That is also what makes the read
confined without a check: a committed tree has no link to follow and no path
that leaves it. The content is redacted with the same values every other
provider-facing path is redacted with, and each read is recorded on the
conversation as the commit, the path, and the time.

**What the Lead Product Manager is handed is labelled as description, never intent**
— the same label its [shipped documentation](artifacts.md#what-the-lead-product-manager-sees-besides-them-and-what-it-does-not)
carries, applied on every delivery, with the same rule: where a file contradicts
a specification, the conflict is reported rather than resolved. The
specifications remain the only statement of what the product is for.
