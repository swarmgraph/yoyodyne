---
id: mcp-tools-through-the-harness
kind: design
title: 'MCP tools through the harness: a role asks, the harness checks, calls and records, and no agent holds a server'
supports:
    - v1-goals
covers:
    - internal/mcpcall
    - internal/mcpcredential
    - internal/config/mcp.go
    - internal/chat/mcp.go
    - internal/cli/mcp.go
    - internal/cli/chatmcp.go
    - internal/cli/mcppath.go
    - internal/orchestrator/mcpask.go
    - internal/review/mcpcalls.go
    - internal/readmodel/mcpcalls.go
    - internal/backend/conformance/mcp_test.go
checked_at: 11140936a4ce784d38de7d55a7fe30a08c7628ec
status: active
revisions:
    - action: created
      by: architect
      at: 2026-11-07T01:05:29.109979Z
      reason: 'yoyodyne-ifd.435.40: Mason''s direction of November 6 that agents ask the harness to use specific configured MCP tools and never hold a server themselves. Settles the configuration, the action a conversation role writes, how a developer run asks without opening its sandbox, what is recorded and bounded, how the reviewer stays independent, and how grants and the unexpected tool use check account for these calls. The call path also takes a scheduled caller, for the later design on message intake. Names nine build pieces. Written from reads at main 88bff330.'
    - action: amended
      by: architect
      at: 2026-11-07T05:27:21.973046Z
      reason: 'Makes this design agree with the landed scheduled message intake design (yoyodyne-ifd.435.41), read at main 52f8379d: the role table gains the message reader, holding neither class; a run of an item started from a message holds no MCP tools; section 4 gains two exceptions, that an intake query''s call record keeps no result and that a link and one line of at most 300 bytes may reach the operator by direct message; section 7 points to that design. Also corrects the configuration example: the credential line on main held a masking marker in place of a value, and it now shows the value `file`, with the other choice named in the comment and the bullet below. The refused document-2397.1 wrongly said the line would show the other choice; the harness''s masking of a value that long is why it did not.'
    - action: amended
      by: architect
      at: 2026-11-10T06:56:57.220875Z
      reason: 'yoyodyne-ifd.435.59: adds section 8 on signing in to a remote server with OAuth: sign_in stated per url server, client id from configuration or self-registration only where offered, PKCE, a 127.0.0.1 listener for one answer, tokens stored only on success, where each token may go, renewal under a lock, a refused renewal told once under the credential reason, the command shown on status, doctor and the dashboard, and Slack''s case (the operator''s own internal app; the Claude Code Slack client as a stopgap declined). Section 1 names sign_in, section 5 drops the word the operating rule retires, build pieces 10 and 11 are added. Written from a read at main 78786b3a.'
    - action: amended
      by: architect
      at: 2026-11-13T09:38:35.945083Z
      reason: 'yoyodyne-ifd.435.64: Mason directed on November 9 that Slack calls post as him and that he register no Slack app. Slack gives a desktop client a user token only through a registered app, so while he has none, section 8 routes each Slack call through one Claude Code session the harness starts on his account''s approved Slack connector, for one call already checked and recorded, in an empty directory with only that tool on, posting only the harness''s own wording, with its output checked against the decided call. Declared as sign_in: connector, Slack only. Narrows the no-MCP-server invariant in that one way; the route (yoyodyne-ifd.435.60) is not integrated until the invariant''s own revision lands. Replaces the declined-alternative paragraph and line, the adapter line under what is enforced, and piece 10''s Slack check; adds piece 12. Written from a whole read at main ba7e1114.'
    - action: amended
      by: architect
      at: 2026-11-15T19:17:00.400736Z
      reason: 'yoyodyne-ifd.435.64: the Slack bullet no longer says the operator''s workplace approved the Slack connector, which the operator ruled out on November 13; it now says the session works through a Slack connection on the operator''s Claude account. The closing paragraph now says plainly that this route holds only while he has no Slack app, as the item asks. The rest of the section is unchanged. The earlier revision entry''s wording is left as recorded. Read whole at main 7639c9c2.'
    - action: amended
      by: architect
      at: 2026-11-22T22:15:50.167118Z
      reason: 'Brings the list of what is enforced into line with the code, from the second reading of the design review for tools and intake: signing in, renewal and the Slack route move to not built, as does the rule for runs started from a message; the record is two lines; and the claim that a developer cannot touch .yoyodyne is corrected, with the decision that a change may not alter mcp or mcp_tools even under a grant, as new build piece 13.'
    - action: amended
      by: architect
      at: 2026-12-03T23:03:41.163482Z
      reason: 'yoyodyne-ihd7.8: adds the list of code this design describes, read at main 11140936a4: the MCP package and credential stores, the configuration loading, the conversation and developer-run ways of asking, the reviewer''s copy of call records, the status read of them, the MCP commands, and the test that no role is launched with a server. The section''s text is unchanged.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-11-07T01:05:29.109979Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 2376, for document-2376.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-11-07T05:27:21.973046Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 2400, for document-2400.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 2
      by: harness
      at: 2026-11-10T06:56:57.220875Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 2551, for document-2551.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 3
      by: harness
      at: 2026-11-13T09:38:35.945083Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 2751, for document-2751.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 4
      by: harness
      at: 2026-11-15T19:17:00.400736Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 2832, for document-2832.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 5
      by: harness
      at: 2026-11-22T22:15:50.167118Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3597, for document-3597.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 6
      by: harness
      at: 2026-12-03T23:03:41.163482Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4986, for document-4986.1 under the automatic approval policy
---
# MCP tools through the harness

## What this is for

The Model Context Protocol, MCP, lets a program offer named tools to a client. Today no role can use one: every Claude Code role starts with MCP servers off, read-only Codex roles ignore the account's configuration, and the Codex developer gap is being closed (yoyodyne-ifd.435.39). Mason directed on November 6, 2026: the right approach is not to give agents MCP capabilities, but to let agents ask the harness to use specific configured MCP capabilities.

This design says how. It serves the goal to keep roles, policies and provider selection configurable without making safety invariants optional. It must not break independent review, isolated worktrees, the traceable chain, or running nearly autonomously.

Mason's rule, kept whole:

- no agent holds an MCP server, a connector, or its credentials;
- a project's configuration names the servers and the specific tools each agent may ask for;
- an agent asks, and the harness checks the ask, makes the call, records who asked, what, and what came back, and hands the result back as data, never as instructions;
- what an agent may use is set once in configuration, and no call is put to the operator.

Section 8 narrows the first point in one way, for Slack only, and says why.

## What it rests on, and what was not read

Read at commit 88bff330: [the tool interface](tool-interface.md), [portable agent configuration](portable-agent-configuration.md), the invariant [configuration never grants authority](../decisions/invariants/configuration-never-grants-authority.md), the guides on operators and on writing a configuration, and `go.mod`. Read as delivered in this conversation's briefing: [developer sub-agents](developer-sub-agents.md), [pinned outside files](pinned-outside-files.md), [project dependencies in runs](project-dependencies-in-runs.md), and the provider guide's section on unexpected tool calls. Read at commit 52f8379d, for the changes it asks of this design: [scheduled message intake](scheduled-message-intake.md). This design itself was read whole at commit 78786b3a before section 8 was added, and at commit ba7e1114 before section 8's route for Slack was added.

No code was read: not the conversation loop, the code that resumes a developer session, the adapters, or the secret stores. The official Go SDK for MCP was not read either. A build piece reads the code it changes first. Where that code does something this design does not account for, the piece stops and asks the architect.

Section 8's facts about Slack were not read from Slack's documentation by the architect. They come from what the Lead Product Manager reported from that documentation on November 9, 2026: Slack offers no way for an app to register itself, and gives a user token to a desktop client only through an app registered with the workspace, with PKCE turned on. Mason directed the same day that Slack calls post as him and that he register no Slack app. How a Claude Code session started from the command line reaches the Claude account's connectors, and how it can be limited to one tool, was not read either. Build piece 12 reads both first.

## The decision in one paragraph

One package, `internal/mcpcall`, is the only code that speaks MCP. Everything reaches it through one function that takes a caller, a tool, and arguments. It checks the caller's list, records the ask, makes the call in the harness's own process, scrubs and bounds the result, records the outcome, and returns the result as untrusted data. A conversation role asks with a block in its reply. A developer asks by ending its turn with the same block and is resumed in the same session. A recurring task can be a caller too. No role's provider session ever sees a server. The one exception is Slack while the operator has no Slack app: section 8 has the harness start a session of its own for one call it has already checked and recorded, limited to that one tool. Where a remote server wants a person to sign in, the operator does it once at his own terminal, and the harness keeps and renews the tokens itself.

## 1. The configuration

```yaml
mcp:
  servers:
    mail:
      command: [mail-mcp, --stdio]   # a local program the harness starts
      login: [mail-mcp, login]       # optional; yoyo mcp login runs it
      tools:
        search: read
        fetch: read
        send: act
    tickets:
      url: https://mcp.example.com/  # a remote server
      sign_in: token                 # or oauth or connector; see section 8
      credential: file               # or keychain; never a path
      tools:
        list_open: read

agents:
  product-manager:
    mcp_tools: [mail.search, mail.fetch, tickets.list_open]
```

- **A server** has exactly one of `command` or `url`. A `url` must be https. Redirects stay on the same host, at most five, and a credential is never sent to any other host.
- **A server with a `url` states `sign_in`,** one of `token`, where the operator puts a token in the store himself, `oauth`, where the harness signs in as section 8 says, or `connector`, where calls go through the Claude account's own connector for that service, as section 8 says for Slack. `connector` is accepted only for Slack's address in the first build, and such a server names no `credential`. One that states none of these is refused when the configuration loads.
- **`tools` names every tool of that server the project will ever use, each marked `read` or `act`.** `read` means the call changes nothing outside the harness; `act` means it may. The project states this, because what a server says about its own tools is untrusted. A tool the server offers and this list does not name cannot be called by anyone.
- **`agents.<name>.mcp_tools` lists exact names, written as server and tool.** There are no wildcards, and the default is empty, so a project that says nothing has no MCP calls at all.
- **Credentials are named by store and never by path.** `credential` is `keychain`, the item `yoyo-mcp.<product id>.<server>` under the account `yoyo`, or `file`, `<server>.token` under the project's state directory in `mcp/`, readable only by the user the harness runs as. This follows `dashboard_token`. A free path was rejected because one line of configuration could then send any file on the machine to a remote server.
- **A local server keeps its own login in its own directory.** It runs with `mcp/<server>/` under the project's state directory as both its working directory and its home, so its login files are there and nowhere an agent can read them. `credential`, where set for a command, is passed in the environment variable `credential_env` names.

**Who may set it.** All of this is the operator's, as an account is. The typed write of section 6 of portable agent configuration refuses `mcp` and `mcp_tools`, and a developer's change cannot touch `.yoyodyne/`. A role may recommend a tool. The operator sets it once, and nothing is asked call by call.

**A credential that is missing** is a step only a person can take, under the reason `credential`. `yoyo doctor` reports it, one report names the server and the command to run, and calls to that server are refused with that reason meanwhile. Nothing stops. `yoyo mcp login <server>` runs the declared login at the operator's terminal, or for a server with `sign_in: oauth` signs in as section 8 describes, and is refused to an agent's shell. Each machine has its own credentials, so on a machine with no login for a server the calls to it are refused the same way.

**Why this does not break the invariant.** The invariant says configuration selects and narrows among registered actions, and research already shows the shape: configuration supplies where, never whether. Here the capabilities `mcp.read` and `mcp.act` exist only in Go, and a role whose bundle lacks one gets nothing from any list. The bundles, in Go:

| Role | Holds |
| --- | --- |
| Lead Product Manager, architect, development manager | `mcp.read`, `mcp.act` |
| program manager | `mcp.read` |
| developer | `mcp.read` |
| reviewer | neither |
| message reader | neither |

The message reader is the role with no tools of any kind that [scheduled message intake](scheduled-message-intake.md) defines.

A list naming a tool whose class the agent's role does not hold is refused when the configuration loads, naming the agent, the tool, and why. So is a list naming a server or tool the `mcp` section does not declare.

**A developer holds read tools only** in the first build. An act taken during a run happens before review, and it could not be undone if review then refuses the change. A later revision may widen this, for a reason somebody can state.

**A run of an item started from a message holds no MCP tools,** whatever the agent's `mcp_tools` says. Its evidence holds text from outside, and that text must not be able to send anything out through the arguments of a tool. Section 3 of the intake design says why.

## 2. How a conversation role asks

`mcp.read` and `mcp.act` are two tool descriptors under the tool interface, sharing one block:

```yoyodyne-mcp
{"requests":[{"tool":"mail.search","arguments":{"query":"invoice"},"id":"a1","why":"what this settles"}]}
```

`arguments` is one JSON object of at most 16 KiB. `id` is made up by the asker, is required for an `act` tool, and is never reused. `why` is optional and is recorded. The result comes back in the same message, framed as untrusted evidence, as a repository read does.

**Limits.** At most 5 calls a reply, 4 rounds a message, 32 KiB returned from one call and 64 KiB from one reply, and 60 seconds for one call. An agent's `tools:` block may tighten these and never widen them. The rounds count against the one budget for each paid message, under guarantee 4 of [one owner for each guarantee](one-owner-for-each-guarantee.md).

**Refusals** are handed back in the same message, and nothing is called. The reasons are a closed list:

- the tool is not on this agent's list;
- the arguments are malformed or over their size;
- the arguments contain a value the harness holds as a secret; such a call is refused rather than scrubbed, because silently changing what a call says changes what it does;
- a limit is spent;
- the operator's pause, set by `yoyo pause`, is on;
- the credential is missing;
- an `act` call has no `id`, or reuses one with different content.

A refusal never lists the tools the agent may not use.

**What an agent is told.** The generated contract section lists only the tools the agent holds. Each shows its name, its class, and its parameter names and types from the server's listing. The server's description follows, cut at 500 bytes and marked as untrusted text from the server. Every listing's digest is kept, and a digest that changes since the last call files one note for the development manager.

## 3. How a developer run asks

A developer's sandbox stays exactly as it is. The developer ends its turn with the same `yoyodyne-mcp` block. Before treating that reply as the attempt's answer, the harness carries out the block and resumes the same session within the same attempt, with the results as the next message.

- No repair attempt is spent, because nothing about the change was judged.
- At most 8 such rounds and 20 calls an attempt. Past that the ask is refused and the developer is told to go on without it.
- The developer keeps its slot, and the run's time limits are unchanged. Each resumed turn is an ordinary paid turn, counted to the run, and the budget decides it.
- Only the session's own final reply can ask. A sub-agent cannot, and a developer that needs a result asks for it itself.
- A reply with this block is never read as the developer's final account.
- A turn that also left background work running is handled as that rule already says, first, and the block is carried out on the reply that follows.
- A session that cannot be resumed stops as any failed resume does today.
- This works the same on Claude Code and on Codex, because both resume a session.
- The developer is told of the block only where it holds a tool, so every other run's instructions are unchanged.

## 4. Making the call, what is recorded, and what is kept out

**One way in.** `internal/mcpcall` takes a caller, a tool, arguments, and the `id`. A caller is one of:

- an agent in a conversation, with its turn or pass;
- a developer, with its run and attempt;
- a recurring task, by its name.

Each caller brings its own list. The rest of the path is the same for all three.

**The client is our own, and small, in the first build.** It speaks only what a client needing these calls speaks: the opening exchange, listing tools, and calling a tool, over standard input and output for a command, and over https for a url. It declares no client abilities, and any request a server makes back, such as asking a model or asking a person, is refused. Protocol versions it accepts are one list in code. The official Go SDK was considered and is not used yet: `go.mod` holds one dependency today, a developer run has no network to fetch a new module, and bringing one in would first need a step only a person can take. Everything sits behind the one package, so the SDK can replace the client later with nothing else changing.

**A server runs for one batch.** The harness starts a command server for the calls in one reply, in its own process group, with an environment built from a list and not inherited, under the time limit, and ends the group afterwards. A url server gets a fresh session for each batch. Nothing stays running, so there is no new part to supervise or move onto a new build. A command server runs outside every sandbox as the harness's user, with the same trust as a declared check or research source, which is why only the operator declares one.

**The record** is one entry for each call, written through the confined writer under the project's state directory, only ever added to. It is written before the call and completed after it, and holds:

- who asked: the caller, role, agent, and its turn, pass, run or attempt;
- when it started and ended;
- the server, the tool, its class, the configuration revision, and the listing's digest;
- the arguments with secrets removed, and the `why`;
- the outcome: performed, refused with its reason, failed with its reason, or unknown;
- the result as handed back, its whole size, its digest, and what was cut.

Up to 256 KiB of a result is kept in the record; 32 KiB reaches the agent. It stays on this machine and is never copied into the tracker, Slack, or the dashboard, which show names, outcomes and sizes. `yoyo mcp calls` reads it.

**Two exceptions,** both from [scheduled message intake](scheduled-message-intake.md):

- A recurring task that is an intake query records the call's size, digest and what was cut, and not the result. The result is held in memory only until the messages in it are written down, so `yoyo mcp calls` shows a query's calls with no content (section 4 of that design).
- Where a query's questions are reserved for the operator with `questions: person`, what reaches him may carry a link to the source message and one line of at most 300 bytes with secrets removed, marked as written by the AI reader from the message and not checked. It goes only by direct message, or on the line listing what needs him where Slack is not in use, never to a channel, and it is delivered to no role's briefing (section 7 of that design).

**Secrets.** Before a result is recorded or handed back, it is scrubbed of the values every path to a provider is scrubbed of, and of this project's MCP credentials. Credentials never enter a prompt, a record, or a session's environment. A server's error output is scrubbed the same way.

**Bounds on content.** Text and JSON pass through. An image or other binary content is dropped, and the result says so with its type and size.

**Failures, and never calling twice.**

- A network failure on a `read` call is tried once more. If it still fails, the result says so, and nothing stops: a flaky network ends no run.
- An `act` call is never retried. If the harness cannot tell whether it happened, including after a restart that finds an entry with no outcome, the outcome is unknown, and the agent is told it may have happened and to check before asking again.
- A repeat with the same `id` and content returns the recorded outcome and calls nothing.

## 5. The reviewer's independence

The reviewer holds no MCP tools. A call could change something, and a second call could return something different, so a reviewer repeating one would prove little. Instead, the reviewer's evidence includes the record of every call the run made: the tool, the arguments, and the result the developer received, labelled as outside data the harness fetched and nobody verified.

- What the developer says a call returned is judged against that record.
- A change resting on a result that was cut, or that the record does not hold, may be sent back on that ground.
- These records have their own share of the fixed 768 KiB review limit, at most 64 KiB, with any cut declared. The whole record stays readable with `yoyo mcp calls`.
- A call result is never evidence that a required check passed. It is not a check result and satisfies no configured check, under [the rule on evidence bound to the reviewed revision](../decisions/invariants/integration-requires-revision-bound-evidence.md).

## 6. Grants and the unexpected tool use check

- `mcp.read` and `mcp.act` are rows in the role bundles, the authority inventory, and the tool registry. `yoyo config show` reports each agent's `mcp_tools` beside its capabilities.
- Calls the harness makes appear in no role's provider stream, so the check on unexpected tool use neither sees nor counts them. They are recorded as tools are, with `tool.requested`, then `tool.performed` or `tool.refused`, on the conversation, the pass, or the run.
- An MCP call seen in a role's own provider stream stays what it is today: access no role was launched with, filed as a critical report. That report now means the rule below was broken. The session section 8 starts for Slack is not a role's session; its one call is checked as section 8 says.
- Every adapter launches every role with no MCP server, whatever the `mcp` section says. A test launches each role on each provider with servers configured and credentials stored, and finds no server, connector or credential in its arguments, environment or home. That test depends on the Codex developer fix (yoyodyne-ifd.435.39).

**An invariant is warranted.** A correct change to an adapter could turn a server on and break this rule from outside this design. It is recorded separately, as: no agent session holds an MCP server, a connector, or its credentials, and every MCP call is made by the harness's one package, checked against the caller's configured list and recorded. Section 8's route for Slack narrows it, and the invariant's own revision says so before that route is integrated.

## 7. A call on a schedule

A recurring task can be a caller, so the harness can make a configured call with no agent asking. Its list is declared with the task, in the same exact names, under the same operator rules. A scheduled caller may hold `read` tools only, until a design says otherwise. Limits, scrubbing and the operator's pause apply unchanged, and so do records, apart from the first exception in section 4.

This design builds only that path and a test driving it. What is queried, how often, what counts as new, and who receives it are settled by [scheduled message intake](scheduled-message-intake.md).

## 8. Signing in to a remote server

Many remote servers want a person to sign in through a web page rather than be handed a token. This section says how the operator does that once, at his own terminal, and how the harness keeps the result without any agent seeing it.

**What the configuration says.** A server with `sign_in: oauth` is signed in to under the OAuth standard the MCP specification names, always with PKCE, and its tokens are kept in the store its `credential` names, as section 1 says. It may also name:

- `client_id`: the identity of an app the operator registered with the service. A client id is public, so it may be written in configuration. A client secret is never used and never written there.
- `scopes`: the permissions asked for. Where absent, the server's published default is asked for.
- `redirect_port`: a fixed port on this machine where the answer arrives, for services that check that address exactly. Where absent, the system picks a free port.

```yaml
mcp:
  servers:
    chat:
      url: https://chat-mcp.example.com/   # the service's MCP address
      sign_in: oauth
      client_id: "111.222"                 # the operator's own app; public
      redirect_port: 3118                  # where the service checks it exactly
      credential: file
      tools:
        search_messages: read
```

**Where the client id comes from.** The harness never assumes a server registers clients itself. Where `client_id` is named, it is used. Where it is not, the harness registers itself with the service only where the server's published details say the service allows that. Otherwise signing in stops: it is a step only a person can take, under the reason `credential`, and the message names the `client_id` setting and says that an app has to be registered with the service.

**Signing in.** `yoyo mcp login <server>` runs at the operator's terminal and is refused to an agent's shell, as section 1 says. For a server with `sign_in: oauth` it:

- prints the link and opens it in the browser;
- listens on 127.0.0.1 only, for one answer, and stops after 10 minutes or an interrupt;
- refuses an answer whose state value is not the one it sent;
- exchanges the code it receives for tokens, and only once that succeeds writes them, whole, to the store. Signing in that is not finished stores nothing and leaves any earlier tokens as they were.

**Where tokens go.** The access token is sent only to the server's host. The refresh token is sent only to the address that issues tokens, recorded at signing in, and that address must be https. Neither reaches a prompt, a record, a log, or a session, as section 4 says of every credential.

**Staying signed in.** The harness renews an access token that has expired or is about to, under a lock so that two calls never renew at once, and writes the new tokens whole.

- A service that issues a new refresh token on each renewal, each usable only once, is handled by writing the new one before the old one is let go.
- A token that never expires is used until the service refuses it.
- A renewal the service refuses means the operator is no longer signed in. Calls to that server are refused under the reason `credential`, the operator is told once, with the command to run, and nothing else stops.
- A renewal that fails because the network failed names nobody. It is tried again at the next call, as section 4 treats a flaky network.

**Telling the operator.** `yoyo status`, `yoyo doctor` and the dashboard show a server that needs signing in, with the one command to run. The dashboard offers it as a button that starts the same signing in on this machine. Slack never carries a link for signing in, because a link there can be followed from another machine, or by another person.

**Slack.** Slack offers no way for an app to register itself, and gives a user token to a desktop client only through an app registered with the workspace, with PKCE turned on. Mason directed on November 9, 2026 that calls to Slack post as him and that he register no Slack app. With no app there is no token the harness can hold for him, so the harness cannot call Slack as section 4 calls every other server. For as long as he has no app, Slack takes one route of its own, declared with `sign_in: connector`:

- The harness starts one Claude Code session for each Slack call, through a Slack connection on the operator's Claude account. No role asks for this session, and it is no role's session.
- The call has already passed every check in sections 1 to 4 and been recorded, as any call is, before the session starts. The session makes the call `internal/mcpcall` decided, and nothing else.
- The session runs in an empty directory, with no repository and no files, and with every tool and connector off but the one Slack tool the call names.
- Its instructions are fixed in code. The call's arguments are passed to it as data, never as instructions.
- A call that posts carries only wording the harness wrote, with links. No model writes what is posted.
- The harness reads the session's output. Unless it shows exactly the decided call, with the decided arguments and no other call, the call is recorded as failed and a critical report is filed naming it.
- Where the harness cannot tell whether a posting call happened, the outcome is unknown and the call is never made again, as section 4 says of every `act` call.
- Each call costs one provider call, counted to the caller like any other.

This narrows the first point of Mason's rule of November 6, and the invariant that keeps it, [no agent session holds an MCP server](../decisions/invariants/no-agent-session-holds-an-mcp-server.md), in this one way only: a session the harness starts, for one call it has already decided and recorded, limited to that one tool. It is narrowed because his direction of November 9 leaves no other way to post as him. The invariant's own revision says so, and the route (yoyodyne-ifd.435.60) is not integrated until that revision has landed.

This route is not meant to last. It holds only while Mason has no Slack app. If he later registers one, Slack is signed in to with `sign_in: oauth` as above, the app's client id goes in the configuration, and this route is removed.

## Risks accepted, stated plainly

- **The list is the whole guard on what leaves.** An agent can put what it has read, repository content included, into the arguments of a tool it may call. Only known secret values are refused. Choosing tools is therefore a real decision about reach, which is why it is the operator's.
- **A result goes to the AI provider** serving that role, and is kept in that conversation's or run's records.
- **Text in a result can try to steer an agent.** Framing it as data lowers this and cannot remove it. Read tools alone for developers and scheduled callers are what limit the harm.
- **A role could copy a private result into the tracker,** whose export is in the repository. Role instructions say never to. The harness cannot tell, so this is left to instruction and is not enforced.
- **The claude.ai account's connectors are not reused,** except Slack's, through section 8's route. Each other service needs its own server and login, set up once.
- **A stored refresh token is a lasting key to the service.** It sits in the keychain or a file only the harness's user can read, as every credential here does. Anyone who can act as that user can use it.
- **A model stands between the decided Slack call and the call made.** Section 8 limits the session to one tool and checks its output against the decided call, so a different call is caught and recorded as failed; it is not prevented before it happens.

## Alternatives rejected

- **Giving agents servers with narrow permissions.** It is what Mason ruled out: the session would hold the connection and the credentials.
- **A proxy the session reaches through a socket or a file.** It opens a hole in the sandbox, or makes a session poll, to save a resumed turn.
- **A server kept running under the supervisor.** It adds a part to move and restart for a start time nobody has measured. It can be revisited with a measurement.
- **One list for a role, shared by all its agents.** The conversation belongs to the agent, and agents are what configuration already names. The Go bundle is what holds for the whole role.
- **Trusting a server's own marks for which tools are read tools.** A server could say anything, and the harness relies on the mark.
- **Letting the reviewer call tools.** See section 5.
- **Asking the operator before each `act` call.** Mason ruled it out, and the autonomy goal does too.
- **Assuming every service lets a client register itself.** Slack does not, and a design that assumed it would leave the operator with an error and no setting to fix it.
- **Sending a link for signing in by Slack.** It could be followed from another machine, where nothing is listening, or by somebody else.
- **A Slack app registered for the harness, so it holds a token itself.** Mason ruled it out on November 9. It stays the route to return to if he registers one, as section 8 says.
- **A role's own session using its Slack connector.** The model would choose what is called and what is posted. Section 8's route keeps both with the harness and checks that the session made exactly that call.

## Documents this changes

- [The tool interface](tool-interface.md): its deferred line on operator tools gains this design as the answer for MCP, with the command coming from the operator's own file, as research's does.
- [Portable agent configuration](portable-agent-configuration.md): section 6's refused list names `mcp` and `mcp_tools`.
- The invariant [no agent session holds an MCP server](../decisions/invariants/no-agent-session-holds-an-mcp-server.md): narrowed for section 8's Slack route, in its own revision, before piece 12 is integrated.
- The operator's guides gain the setup, under build piece 7, and signing in, under build piece 11.

## Build pieces, for the Lead Product Manager to admit

1. **The configuration.** The `mcp` key and `mcp_tools`, every refusal at load, the refusal in the section 6 write, `yoyo config show`, `yoyo doctor`, and `yoyo mcp login`.
2. **The client.** `internal/mcpcall`'s speaking of the protocol over both transports, one batch at a time, the environment built from a list, credentials from the stores, refusing what a server asks back, tested against a small fake server in the repository.
3. **The call path.** The one way in with its three kinds of caller, the checks, the record, scrubbing, bounds, the outcomes and repeats, the operator's pause, a test driving a scheduled caller, and a check in `make test` that no other package speaks MCP. Needs 1 and 2.
4. **Conversation roles.** The two descriptors, the bundle and inventory rows, the block, the generated contract section, and refusals handed back. Needs 3.
5. **Developer runs.** Carrying out the block at the end of a turn and resuming the same session, with its bounds, on both providers. Needs 3.
6. **The reviewer's evidence.** The call records in the review, within their share. Needs 5.
7. **Surfaces and guides.** `yoyo mcp calls`, counts through the read model on `yoyo status` and the dashboard with no content, the note on a changed listing, and the setup guide. Needs 3.
8. **Containment.** The test across every role and provider in section 6. Needs yoyodyne-ifd.435.39.
9. **The first real server.** The development manager tries one read tool end to end from a conversation and from a developer run, and records what happened. The operator's only part is the login, once. It may use Slack's search through section 8's route once piece 12 has landed.
10. **Signing in and keeping the tokens.** `sign_in` and its refusal at load, `client_id`, `scopes` and `redirect_port`, registering with the service only where its published details allow it, the 127.0.0.1 listener with its one answer and ten minutes, the state check, writing tokens only on success, and where each token may be sent, tested against a fake service in the repository that issues tokens. Needs 1 and 2.
11. **Renewal and what the surfaces show.** Renewal under a lock, refresh tokens issued anew on each renewal, tokens that never expire, a refused renewal told once under the reason `credential`, a network failure naming nobody, the command on `yoyo status`, `yoyo doctor` and the dashboard with the dashboard's button, and the guide on signing in. Needs 10 and 7.
12. **The Slack route.** `sign_in: connector`, accepted only for Slack's address; one Claude Code session on the operator's account for each checked and recorded call, in an empty directory, with only the named Slack tool on, fixed instructions and the arguments as data; posting only the harness's own wording and links; reading the session's output, and recording a failure and filing a critical report where it shows anything but the decided call; never repeating a call whose outcome is unknown; counting the provider call. It first reads how a Claude Code session started from the command line reaches the account's connectors and how it is limited to one tool; where it cannot be limited as section 8 says, it stops and asks the architect. Built under yoyodyne-ifd.435.60. Needs 3, and is not integrated until the invariant's revision has landed.

Pieces 1 and 2 can start at once and side by side. Pieces 4, 5 and 7 can go side by side after 3, and 10 and 12 can go beside them. The two exceptions in section 4, the message reader's row, and launching a run started from a message with no MCP tools are built under the intake design's own pieces.

## What is enforced in code

Checked against the code by the second reading of the review of every design, for tools and message intake (`docs/diagnoses/yoyodyne-ifd-437-84-9b.md`), taken on November 21, 2026 at main 848d86190 and read for this revision at main f50f9e66. Sections 1 to 7 are built, as build pieces 1 to 9, the containment test and the first real server included. Section 8 and build pieces 10 to 12 are a plan and are not built; the item building the Slack route (yoyodyne-ifd.435.60) is blocked.

**Enforced in code today:**

- Only `internal/mcpcall` speaks MCP.
- No adapter gives a role's session a server, a connector, or a credential. The containment test launches every role on every built-in adapter with servers configured and credentials stored, and finds none in its arguments, environment, directory or home.
- Every call passes the caller's list, and no list names a tool whose class the caller may not hold.
- The class of a tool comes from the project's declaration, never from the server.
- A role's typed write cannot change `mcp` or `mcp_tools`.
- A record is written before each call and completed after it, and only ever added to. In the code this is two lines, one when the call is asked and one when it settles, kept in daily files for each process in a folder under the project's state directory; the two together are the one entry section 4 describes.
- An `act` call is never retried, and a repeat with the same `id` calls nothing.
- Results are scrubbed, bounded, and framed as untrusted before they reach a prompt.
- The reviewer's evidence holds the run's call records within their 64 KiB share of the 768 KiB review limit, and any cut is declared.
- A listing whose digest changed since the server's last recorded call files one note for the development manager.

**Not built, though earlier revisions of this design listed them here:**

- Refusing at load a server with a `url` that states no `sign_in`, and refusing `sign_in: connector` for any address but Slack's. No code reads `sign_in`, `client_id`, `scopes` or `redirect_port`. Build piece 10.
- Signing in on 127.0.0.1 with one answer whose state value matches, writing tokens only once the exchange succeeds, and sending each token only where section 8 says. Build piece 10.
- Renewal under a lock, and never sending a link for signing in to Slack. Build piece 11.
- Checking a Slack session's output against the decided call. Build piece 12.
- Launching a run of an item started from a message with no MCP tools. No run starts from a message yet; this is built under the intake design's piece for starting work.

**Where earlier sections are ahead of the code, or wrong:**

- Section 1 says a developer's change cannot touch `.yoyodyne/`. That is wrong: a work item may grant `.yoyodyne/`, and only `.yoyodyne/roles/` is beyond every grant. The decision: even under a grant, a developer's change may not alter the `mcp` section or any agent's `mcp_tools`. The harness compares both at the change's base and in the change, and refuses a difference, naming the key. This is the comparison the intake design asks for its own section, made the way the comparison for role definitions is already made. Not built; build piece 13.
- Section 2 says an agent's `tools:` block may tighten the limits on calls. No such key exists, and the field the tighter limits would arrive through is set only by tests. Until a design adds a key, the limits in section 2 hold the same for every agent; that sentence of section 2 describes nothing built.
- Section 4 says `yoyo mcp calls` reads the record. An agent may run it plainly; only its `--entry` and `--json` forms are refused to an agent.

**Build piece 13, for the Lead Product Manager to admit.** The comparison above: `mcp` and every agent's `mcp_tools` read at the change's base and in the change, and a difference refused before review, naming the key, whatever the work item grants. Done when a test shows a granted change that edits `mcp` refused, and a change that leaves both alone accepted.

Left to role instructions: what to ask for, and not copying a private result into the tracker.

## What a reviewer can check

- With no `mcp` section, every launch, instruction and record is exactly today's.
- A tool the server offers and the list omits is refused, and the refusal names no other tool.
- A credential appears in no prompt, record, log, or session environment.
- A configuration giving a developer or a reviewer an `act` tool is refused at load, naming both.
- A credential stored as `file` cannot be read from any path but the one derived from the server's name.
- A developer's ask spends no repair attempt, resumes the same session, and stops at its bounds.
- A developer run of an item started from a message has no MCP tools, even where the agent's list names some.
- A killed process leaves an `act` entry that reads as unknown, and calling again with that `id` calls nothing.
- An MCP call in a role's own provider stream files the critical report.
- The reviewer's evidence holds the record of each call, and its cuts are declared.
- A scheduled caller makes a read call and is refused an `act` call.
- An intake query's call appears on `yoyo mcp calls` with its size and digest and no content.
- A server with a `url` and no `sign_in` is refused at load, and so is `sign_in: connector` for an address that is not Slack's.
- With no `client_id` and no self-registration offered, signing in stops under the reason `credential`, naming the setting.
- Signing in that is interrupted, times out, or receives a wrong state value stores nothing and leaves earlier tokens untouched.
- Two calls that find an expired token at once renew it once.
- A refused renewal refuses calls to that server under the reason `credential`, tells the operator once, and stops nothing else.
- No Slack message the harness sends carries a link for signing in.
- A Slack call is made only after its record is written, through a session started in an empty directory with only the named Slack tool on; it posts only the harness's own wording and links; and a session whose output shows another call, or other arguments, records a failure and files the critical report.