---
id: provider-adapters
kind: part
title: 'Provider adapters: how the harness asks a provider for one invocation, and what it reads back'
supports:
    - design-document-upkeep
covers:
    - internal/backend
checked_at: 7dac102dda8c5629249c64320926f1e85f5d78d4
built: partly built
parent: overview
passages:
    - id: p5.1
      at: rules-that-must-hold/1
      words: 'Capabilities are declared, never assumed. There are five:'
      changed: 5
    - id: p5.2
      at: rules-that-must-hold/2
      words: A program that was not found, or could
      changed: 5
    - id: p5.3
      at: rules-that-must-hold/3
      words: A request names no session mode. The mode
      changed: 5
    - id: p5.4
      at: rules-that-must-hold/4
      words: A request may hold a role to narrower
      changed: 5
    - id: p5.5
      at: rules-that-must-hold/5
      words: The provider account is named on each request,
      changed: 5
    - id: p5.6
      at: rules-that-must-hold/6
      words: Each invocation has two time limits, a total
      changed: 5
    - id: p5.7
      at: rules-that-must-hold/7
      words: Where the harness names a recorder, the adapter
      changed: 5
    - id: p5.8
      at: rules-that-must-hold/8
      words: Where the request carries the attempt the harness
      changed: 5
    - id: p5.9
      at: rules-that-must-hold/9
      words: A developer run's scratch folder is confirmed to
      changed: 5
    - id: p5.10
      at: rules-that-must-hold/10
      words: Text shown to somebody watching a reply form
      changed: 5
    - id: p5.11
      at: rules-that-must-hold/11
      words: Six ways an invocation can end are not
      changed: 5
    - id: p5.12
      at: rules-that-must-hold/12
      words: A transient failure is never reported together with
      changed: 5
    - id: p5.13
      at: rules-that-must-hold/13
      words: An invocation counts as served cleanly only when
      changed: 5
    - id: p5.14
      at: rules-that-must-hold/14
      words: Whether the provider reported a cost is recorded
      changed: 5
    - id: p5.15
      at: rules-that-must-hold/15
      words: Once the provider's process has run, the result
      changed: 5
    - id: p5.16
      at: rules-that-must-hold/16
      words: A failure is described as the provider's own
      changed: 5
    - id: p5.17
      at: rules-that-must-hold/17
      words: A move to another model, or a fall
      changed: 5
    - id: p5.18
      at: rules-that-must-hold/18
      words: An adapter whose provider cannot start helper agents
      changed: 5
    - id: p5.19
      at: rules-that-must-hold/19
      words: On Claude Code, a request's list of allowed
      changed: 5
    - id: p5.20
      at: rules-that-must-hold/20
      words: Which adapter runs a provider, and which environment
      changed: 5
    - id: p5.21
      at: rules-that-must-hold/21
      words: Only the architect's conversation turn may name a
      changed: 5
    - id: p5.22
      at: rules-that-must-hold/22
      words: What a tool call was handed is never
      changed: 5
status: active
revision: 5
changed:
    action: amended
    by: architect
    at: 2026-12-27T23:18:43.457946Z
    reason: 'Rule 11''s first bullet said an exhausted usage limit asks for a wait until the reset the provider names. The recorded reset is only an upper bound: the run probes again every usage_limit_unknown_reset_pause and carries on as soon as the provider serves it. The bullet now says so; nothing else changes.'
approved:
    policy: approvals.designs
    revision: 5
    by: harness
    at: 2026-12-27T23:18:43.457946Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 138, for document-138.1 under the automatic approval policy
---
# Provider adapters: how the harness asks a provider for one invocation, and what it reads back

Part of: overview

## What the part does

Every call the harness makes to an AI provider goes through one contract, whichever role made it: a developer run, a review, a conversation turn or a recurring pass. An adapter is the code that keeps that contract for one provider's program. This build ships two adapters, one for Claude Code and one for Codex.

The contract asks three things of an adapter:

- Say whether the provider's program is installed and logged in, and which version answered.
- Declare what it can do, rather than have the harness assume it.
- Run one invocation and hand back what the provider reported: its reply, its cost, its usage, the model that actually served it, and how it ended.

One function builds the adapter for a provider description, and every caller asks it. A run and a conversation use it to invoke the provider, and a diagnosis uses it to ask whether the provider is installed. A project may declare a provider of its own that runs on one of the shipped adapters, with its own program and its own way of reading the provider's output. The invocation is then recorded under the provider the project declared, not under the shipped adapter that started it.

## Rules that must hold

1. Capabilities are declared, never assumed. There are five: a stream of structured events, resuming a session, structured output, control over which tools a session has, and authentication kept on this machine. A provider declared in configuration states its own. A combination the harness cannot support is refused when the configuration is checked, before any work is assigned. The code that refuses it is outside this folder.
2. A program that was not found, or could not be executed, is reported as not installed. A program that started and did not answer, because it timed out, was cancelled or exited with an error, is an error saying which, and never reported as not installed. A program found nowhere it was looked for makes a dispatch wait for the program rather than fail.
3. A request names no session mode. The mode follows the role, and the adapter that knows the provider's own spelling for it decides. A planning mode once reached a reviewer and told it to plan, on August 30, 2026, which is why no caller is allowed to name one.
4. A request may hold a role to narrower tool access than its own, from writing in the worktree down to reading only, and never to wider access. Every adapter refuses a request for wider access, and refuses a role nobody has decided tool access for.
5. The provider account is named on each request, not on the adapter, because one process serves runs made under different accounts. An empty account folder is the machine's own provider home. The harness never reads what the provider keeps in that folder.
6. Each invocation has two time limits, a total and a limit on time without any event, and an adapter applies both. A process still running after the provider wrote its final reply is waited for up to its own limit and then ended. It is never read as a provider gone silent.
7. Where the harness names a recorder, the adapter records what the invocation is sent before the provider starts, and starts the provider only if that record was written.
8. Where the request carries the attempt the harness reserved for it, the provider is started only once that attempt is registered. A version check is never started that way.
9. A developer run's scratch folder is confirmed to be that run's own folder before the run starts, and the run is refused where it is not. A developer with no folder for local services is not started.
10. Text shown to somebody watching a reply form has already been masked and recorded. A watched invocation and an unwatched one record the same thing.
11. Six ways an invocation can end are not failures of the work, and each asks for something different:
    - An exhausted usage limit asks for a wait no longer than the reset the provider names, probing at an interval. With none named, none is guessed.
    - An overloaded provider server asks for a short wait and another attempt. It never names a reset time.
    - A transient failure, such as a connection that closed during the reply, asks for another attempt against a budget the harness keeps.
    - A model the provider has not got asks for a different model. A pinned model version falls back to its family on this answer and on nothing else.
    - A provider nobody is logged into, or nobody can reach, asks for a wait that spends nothing: no relaunch is counted, no repair attempt is charged, and no blocker is recorded.
    - A usage limit reached only on the model the developer's helper agents run on asks the run to go on without those helpers. The run neither waits nor moves to another provider endpoint.
12. A transient failure is never reported together with an overload. An outage is never reported together with an overload or a transient failure, because the outage is the one wait that spends nothing.
13. An invocation counts as served cleanly only when it ended without error, its process succeeded, and it carries no usage limit, overload or outage. Only that is evidence that the model asked for has capacity.
14. Whether the provider reported a cost is recorded apart from the amount. A cost of zero and no cost reported are different facts. Usage the provider did not report is kept as nothing reported, never as zero. The adapter hands usage over in one shared shape, and the code that meters spend, not the adapter, works out what the invocation itself used.
15. Once the provider's process has run, the result keeps whatever it reported even when a later step failed, so what it spent is recorded at its cost.
16. A failure is described as the provider's own reason and its own message, folded to one line of at most 512 bytes.
17. A move to another model, or a fall back from a pinned version, keeps the effort level the agent asked for. The exception is a move onto a provider that accepts no level, which is asked with none.
18. An adapter whose provider cannot start helper agents refuses a request for them rather than dropping it.
19. On Claude Code, a request's list of allowed tools is used only by a session that writes its worktree, and a role held to reading only is refused if the request gives it any tool. A request that leaves the list out gets its role's own: the developer's tools for a session that writes, none for one that reads. A session that reads a directory, which is the reviewer's and the architect's reading her checkout, is given the reviewer's reading tools whatever the list says: Read, Glob, Grep, and a shell its settings hold to Git commands that only read. Every other session with an empty list is launched with no tools. Codex holds a session to the sandbox for its role instead, and refuses a list that names tools; an empty list runs under that sandbox.
20. Which adapter runs a provider, and which environment variable names a provider's home, are each answered in one place and nowhere else. The variable is read from the adapter's own constant, so the variable a login command names and the variable an invocation sets cannot differ.
21. Only the architect's conversation turn may name a clean checkout to read, only while held to reading only, and only by an absolute path. Every adapter refuses any other request that names one, so no caller and no configuration can hand reading tools to another management role. Claude Code runs the turn in that checkout with the reviewer's reading tools and the hook that guards them. Codex gives the turn no reads, because no Codex profile keeps reads inside one folder, and the turn runs as an architect turn on Codex always has. Whether an adapter gives those reads is something the adapter states, and the architect is offered only the tools her turn has.
22. What a tool call was handed is never kept, with two exceptions. In a session reading a checkout, what each call read (the file, the search and where it looked, or the command) is kept so that a ruling can cite what it rests on. A call named after one of the harness's blocks is that block sent the wrong way, not a tool: a name opening with `yoyodyne-`, or a catalog tool's name, such as `artifact.design.mutate`, read as that tool's block (`backend.GrantBlocks`). Case is ignored, and dots, hyphens and underscores a provider swapped are read alike. It is classed as a block, never allowed by any role's tool access, and kept with what it carried, masked and cut at 64 KiB, so that a caller able to resume the session can hand it back for the role to write as a block. The event log keeps which block it was and how many bytes it carried, never the content, and a helper agent's call of this kind is not the role's and is not handed back.

## What it connects to

- Developer runs, reviews, conversations and recurring passes, which build an adapter and make invocations through it.
- The diagnosis command, which asks an adapter whether its provider is installed and logged in.
- Configuration, where a project declares providers and accounts and where an unsupported combination of capabilities is refused.
- The event log of each run, which receives every event an invocation produces.
- Spend and usage metering, which settle what each invocation used and cost.
- The waits a run takes on a usage limit, an overload or an outage, and the budget for asking again after a transient failure. Those are decided by the callers, not by the adapters.
- Moving to another model or provider endpoint, decided in the model failover folder.
- The architect's conversation, which names the checkout it reads, and the code that watches which tools a session calls, which hands back and reports calls named after blocks (`internal/tooluse`).
- The documents filed under this part:
    - [Provider adapters and execution endpoints](../designs/provider-adapters-and-endpoints.md): the design for the contract every adapter keeps and for the provider endpoints a run is sent to.
    - [Developer runs that hand coding to sub-agents on a cheaper model](../designs/developer-sub-agents.md): the design for helper agents a developer run starts, and what an adapter does when its provider cannot start them.
    - [Claude Code is the default backend; Codex is an optional alternative](../decisions/claude-code-default-backend.md): the decision on which provider a project runs on unless it says otherwise.
    - [Provider plugins](../guides/providers/provider-plugins.md): the guide to running a provider and declaring a variant of one.
    - [Waiting out a provider or a network](../guides/waiting-out-a-provider-or-network.md): the guide for the operator to what the factory does when a provider refuses work or a network fails, and what the operator can do about it.

## Where its code is

The contract, its request, its result and the answers above are in the backend folder, `internal/backend`. The one function that builds an adapter, and the one that names a provider's home variable, are in that folder's adapters subfolder. The checkout an architect reads is decided in `internal/backend/readcheckout.go`, and the record of tool calls, including calls named after blocks, is `internal/backend/toolcalls.go`. Which tools a Claude Code session is launched with is decided in `internal/backend/claudecode/backend.go`.

The backend folder also holds code this description does not yet cover:

- the rest of the Claude Code adapter and its reading of the provider's output;
- the rest of the Codex adapter and its reading of the provider's output;
- the record of which adapter a provider names, and providers a project declares itself;
- the identity of a provider endpoint a record keeps;
- effort levels;
- helper agents, the kinds of tool call the stream shows, and compaction of a session;
- the size of a request, the services folder, launch settings, and files loaded beside a prompt;
- tracking of usage limits;
- finding the provider's program;
- recording what an invocation is sent;
- the shared tests every adapter must pass.

The model failover folder, `internal/modelfailover`, is not yet covered either. A developer changing any of those reads the code first, and adds what it does here in the same change. The provider adapters design lists three rules it says are not yet built. This description has not checked them against the adapters' code.

## How to test it

Run the project's Go tests for the backend folder and every folder under it. A change to the answers an invocation can end in needs a test that the answers which must never be set together are not. A change to an adapter must still pass the shared tests every adapter is held to. A change to the tools a session is launched with needs the tests that ask which tools the reviewer, and an architect reading her checkout, hold (`reviewerreads_test.go`, `checkoutreads_test.go`).

## Known traps

- **The result that is the invocation's own cannot be told by its type or by its order.** A provider whose agents start other agents writes their results as well. A nested agent may finish before the session that started it, and one that finishes after is not a duplicate. Each adapter has to say which result is the invocation's.
- **One category of error covers opposite answers.** Claude Code's `api_error` covers an overloaded server, a connection that closed mid reply, and a refused request alike. Keep the provider's own message beside the category, because a record holding only the category cannot say which happened.
- **A cost of zero is not a missing cost.** Adding up costs without the flag saying whether the provider named one counts every unpriced invocation as free.
- **An overload is not a usage limit with no reset.** A limit with no reset is checked again on the interval an exhausted limit deserves. An overload wants a wait about a hundred times shorter.
- **An outage must spend nothing.** On September 17, 2026 an expired login made every run fail on an unreachable server. The runs spent their relaunch budgets and were recorded as blocked, the brake on new work tripped, and the maintenance job restarted the watch 158 times. Nobody was told until the operator asked three days later. That is why an outage is a wait that charges no budget.
- **An empty list of allowed tools is not a portable request for a session with no tools.** On Claude Code it means no tools only for a session that reads no folder: the reviewer, and the architect reading her checkout, get their reading tools whatever the list says. A list left out is not the same as an empty one either: left out, it gives the role its own tools. On Codex an empty list is accepted and the role's sandbox decides.
- **Claude Code's allow rules are not the whole of what its shell runs, and `--safe-mode` turns off hooks.** The CLI runs commands it counts as read-only, such as `ls`, `grep`, `head` and `sed`, with no allow rule, and checks their paths by rules of its own. A reviewer's shell was seen running them beside Git on December 3, 2026. So the reviewer and the architect reading its checkout carry a hook that runs `yoyo reads guard` before every tool call (`internal/backend/claudecode/readguard.go`), and they run without `--safe-mode`, which would silently switch that hook off. `TestTheInstalledCLIRunsOnlyGitAndReadsNothingOutsideTheCheckout` asks the installed CLI that the hook is still active and that no instruction file from the checkout reaches the model. Before every such session starts, the adapter also asks the installed CLI, with the session's own launch, which hooks it will run, and refuses to start the session, naming the CLI's version, unless the guard is listed and not turned off (`internal/backend/claudecode/readingcheck.go`), so a CLI upgrade that ignored the hook stops reviews rather than letting them run unguarded. The refusal is recognised without importing the adapter (`backend.ReadingGuardRefused`), and a run's review, the merge queue and the architect's conversation put one hold on that provider for reading sessions and file one critical report rather than failing each review (`internal/orchestrator/readingguard.go`, `internal/chat/readingguard.go`, `runstate.NewReadingGuardHoldStore`). A check that could not be made at all names nothing and holds nothing.
