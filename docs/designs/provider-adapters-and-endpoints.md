---
id: provider-adapters-and-endpoints
kind: design
title: Provider adapters and execution endpoints
supports:
    - v1-goals
covers:
    - internal/backend/endpoint.go
    - internal/backend/claudecode
    - internal/backend/codex
    - internal/config/endpoints.go
    - internal/spend
    - internal/cost
checked_at: 4dd2b31eb848b69c646f37762b11463c2cf074ac
built: partly built
parent: provider-adapters
status: active
revision: 17
changed:
    action: amended
    by: architect
    at: 2027-01-01T07:11:08.426884Z
    reason: 'Brings the design into line with claude-execution-and-account-routing and the code at 4dd2b31eb848: conversation turns, exchange answers and side threads can also move to another endpoint, and the rule that an architect turn never moves to Codex is not built (added as build piece 4).'
approved:
    policy: approvals.designs
    revision: 17
    by: harness
    at: 2027-01-01T07:11:08.426884Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 183, for document-183.1 under the automatic approval policy
---
# Provider adapters and execution endpoints

Part of: overview > provider-adapters

**What this is for.** The goals require multiple providers behind one adapter contract. This design owns four things:

- what an adapter must supply;
- which roles a provider may serve;
- how pooling and failover work across providers rather than within one;
- what durable records carry, so evidence stays independent of any provider.

Claude configuration and capacity rules stay in [claude-execution-and-account-routing](claude-execution-and-account-routing.md). This design generalizes that one rather than replacing it. What is built today and what is not is listed under *Where this stands*.

## The adapter contract

An adapter supplies:

- availability;
- a declaration of its capabilities;
- start and resume;
- normalized events;
- usage and cost reporting;
- a mapping of sandbox and permissions;
- a classification of every refusal into the governed taxonomy: usage limit with reset, server overload, the recoverable classes, and the terminal refusals for signing in and for permission.

Whether the sandbox an adapter maps still holds against the provider program actually installed is checked by the harness itself, on its maintenance pass, as [the live sandbox checks](live-sandbox-checks.md) design says.

What usage and cost reporting means, the same way for every provider and every path that calls one, is [provider usage and cost](provider-usage-and-cost.md).

An adapter hands its provider's events to `internal/cost`. That package alone decodes cost events into the counters and the reported cost that design names, and alone decides whether a total is complete, as guarantee 5 of [one owner for each guarantee](one-owner-for-each-guarantee.md) rules. No adapter decodes a cost event itself.

Every call into an adapter returns the best result it has together with any error, never the error alone. That way a priced ending the provider already sent is kept when later output is malformed or the stream breaks.

Where a provider lets a developer run hand coding to sub-agents, the adapter declares that ability and the run uses it as [developer sub-agents](developer-sub-agents.md) describes. An adapter refuses a request for sub-agents it cannot honour, before it starts the provider, and never drops the request and runs without them. That covers a provider that offers no sub-agents, a role or a read-only run that may not have them, and a request that names no model for them. The run decides above the adapter whether to ask, so this refusal is the backstop and not the usual path. Both adapters refuse this way today: the Codex adapter refuses any request carrying sub-agents, and the Claude Code adapter refuses the cases above.

An adapter that cannot classify refusals cannot be admitted. The waiting machinery, the capacity-blocked state and the retry taxonomy all depend on that classification.

A provider speaking a protocol a compiled adapter already reads enters as configuration under the plugin contract. A different protocol is a harness change.

## Role eligibility

Eligibility comes from declared capabilities, never from a provider name, and an ineligible pairing is refused when the configuration loads.

- **The developer** needs write access confined to its worktree, under a sandbox.
- **The reviewer and the management roles** may only read. They may reason over the evidence they are given and inspect repository context. They cannot edit it or take any action outside the harness.

Both providers serve all six roles.

**On Claude Code:**

- The reviewer is given reading tools over the run's worktree: tools that read and search files, and a shell limited to git commands that only read.
- The architect is given the same reading tools, over the product's one clean checkout of main rather than a worktree, as [the architect reads a clean checkout](../decisions/architect-reads-a-clean-checkout.md) decides. That decision also says how the commit is recorded, how reads are recorded, and how tool results count toward when a conversation is summarized; this design states none of those rules itself.
- Every other management role is given no tools.

**On Codex:**

- Codex runs in its native sandbox that only reads, with network access for tools and escalation both turned off.
- Settings the adapter controls turn off external integrations.
- The reviewer's reads are not confined to an evidence directory or to the repository. The operator accepted native inspection that only reads in place of the earlier requirement to confine reads to the evidence.
- The architect is given no tools on Codex. The reviewer's sandbox profile there lets a session read the whole machine apart from the harness's services folder, and the decision above gives the architect tools only where reads stay inside the checkout. A Codex profile that confines reads is later design work.

**Where configuration comes from.** The adapter keeps configuration discovery away from the repository and from the account's own provider home. Neither a file in the repository nor a setting the person keeps for their own use of the provider may change what a run may do. The adapter reapplies its restrictions on native resume.

For Codex this means the following.

- The home the harness prepares for each account's runs is `codex-homes/<alias>/` in the harness's state folder, beside the `accounts/` folder and never inside it. `<alias>` is the account's alias, and the default account uses its alias, `default`, which no other account can carry. This home is never inside `~/.codex` and never inside any account's own provider home. Every Codex invocation runs under it, for every role, fresh or resumed.
- That home holds a settings file the adapter writes itself, from the harness's own configuration of the endpoint: how to reach the provider. The model, the sandbox and the approval settings are given on each run's command line. A read-only role also tells Codex to ignore every settings file, so for it the way to reach the provider is given on the command line too.
- From the account it links only what Codex needs to sign in and its own record of past sessions. Codex keeps that record where it always does, so a session started before the run home moved still resumes, signed in to the same account.
- Nothing in the account's own settings file reaches the run.

Why `codex-homes/<alias>/`. Every account but the default one already has a provider home of its own at `accounts/<alias>/` in the state folder: that is where it signs in, and `internal/config/accounts.go` (`AccountConfigDirectory`) fixes it there for the harness, `yoyo doctor` and the account script alike. A run's home must sit outside every account's own home, so that what the harness writes and what the provider or a person writes there for the account never mix. The adapter checks this before it makes anything: it refuses to start a run whose home would hold the account's own home or sit inside it.

Two alternatives were rejected. The location this design named before, `accounts/<account>/codex-home/`, is inside the account's own home for every account but the default one, which is exactly what this rule forbids. Keeping the run's home inside the account's home under a hidden name, as the code did until the run home piece landed with `.yoyodyne-codex-home`, has the same fault. The constraint that decided it: an account's own home belongs to the provider and the person, so the harness's run home is a sibling of it, never a child.

The settings file is written rather than copied. The alternative rejected is what the code did before: copying the account's settings file into the run with a list of keys taken out. That list has to grow with every Codex release, and one missed key changes what a run may do. A declared MCP server, an approval or sandbox setting, or a profile would each do that, and the goals require safety to hold whatever the configuration says. The constraint that decided it: a list of what to allow fails closed, and a list of what to remove fails open.

The cost of that choice: a person who reaches Codex through a provider declared in their own settings file has to declare that endpoint in the harness's configuration instead.

**What else holds for every provider.**

- Prompting that asks for analysis only adds to the sandbox; it is not a claim that exec supports native Plan mode.
- Signing in to the provider and storing its sessions stay with the provider.
- Local probes of the command line and the sandbox verify the supported launch behaviour, and recorded streams verify how events are read. Neither certifies every later version of a provider.
- The management roles' structured output remains a harness property: on every provider, the harness parses the blocks it reads and refuses the ones it cannot accept.
- Conversation turns keep native resume, normalized events, accounting for each turn, and refusal classification under the shared adapter contract.

## Endpoints and pools

The unit is the execution endpoint: provider, adapter version, account alias and model.

Pools are pools of endpoints. Among the active endpoints in a pool, work is shared out in turn. A pool also has a reserved fallback, affinity, health, and attribution to each alias, as already contracted.

Failover only moves an invocation to an endpoint that gives the role the same tool access. That follows the fallback clause, which never weakens checks, authority or the independence of review. An architect turn therefore must never move from Claude Code to Codex while Codex gives the architect no tools. The code does not hold this yet for an architect's conversation; build piece 4 does.

The invocations that can move today, where the agent's configuration enables failover, are these:

- The developer's, the run reviewer's and the merge queue reviewer's. The details for each slot are in [claude-execution-and-account-routing](claude-execution-and-account-routing.md).
- A management role's conversation turn, recurring passes included. It moves at a turn boundary, to another model or to another provider. A crossing to another provider uses the account the alternate names. On the same provider only the model changes, and the account stays.
- A role's answer to another role's question, and a side thread. Each moves only to another model on the same provider.

Moving between providers rebuilds the work from the durable record rather than resuming a session. The cost of rebuilding the context is paid only when moving between providers. A conversation that has already crossed resumes the session the alternate provider holds for it.

## Records

Every invocation records:

- the endpoint's identity in full;
- the configuration revision;
- the version of the normalized event schema;
- the refusal classification, where a refusal occurred;
- one usage record per invocation, as [provider usage and cost](provider-usage-and-cost.md) defines it, with any cost the provider reported naming its provider.

Evidence that a review was independent is expressed as endpoint and invocation identity, never as a provider's session semantics. A review on a different provider therefore stays verifiable.

## Where this stands

As the review of designs against code found it on main at 848d86190, on November 21, 2026. The two rows on the architect's tools come from the architect read access grant piece (yoyodyne-eslc): on December 3, 2026 its approved change was waiting in the merge queue for main, and this revision was sent only once that piece closed. The two rows on the Codex run's home and settings were checked against `internal/backend/codex/context.go` and `internal/backend/codex/backend.go` on main at 7297f3ec, on December 25, 2026, after the piece that gives a Codex run a home of its own (yoyodyne-al3l) landed. The row on Claude Code's instructions was read in the change that builds it (yoyodyne-07720), at commit 18cee995c on December 29, 2026, and that revision was sent only once the piece closed. The row on an architect's turn moving to Codex was read on main at 4dd2b31eb848, on December 31, 2026.

| Rule | Built | Where |
|---|---|---|
| Eligibility decided from declared capabilities, refused when the configuration loads | Yes | `internal/backend/endpoint.go` (`Serves`, `ServesAt`); `internal/config/endpoints.go` |
| Claude Code reviewer has reading tools over the worktree | Yes | `internal/backend/claudecode/backend.go` |
| Claude Code architect has the reviewer's reading tools over the clean checkout of main; other management roles have none | Yes, by the architect read access grant piece (yoyodyne-eslc); its code was not read for this revision | `internal/backend/claudecode`, `internal/chat` |
| Claude Code is given a role's instructions in a file, never as an argument | Yes, by build piece 3 (yoyodyne-07720) | `internal/backend/claudecode/instructionsfile.go` (`writeInstructionsFile`); `internal/backend/claudecode/backend.go` (`Run`) |
| Codex gives the architect no tools | Yes, by the architect read access grant piece (yoyodyne-eslc); its code was not read for this revision | `internal/backend/codex` |
| An architect's turn never moves to a provider that gives it no reading tools | No. A conversation's alternate on another provider is checked for the role and for read-only access, not for reading tools. An architect configured with a Codex alternate would move there, and the turn would still be told it may read the checkout, because that text follows the configured provider. | `internal/config/endpoints.go` (`AgentFailoverEndpoint`); `internal/cli/chat.go` (`conversationFailover`); `internal/chat/readcheckout.go` (`renderReadCheckout`) |
| One usage record per invocation | Yes | `internal/spend/spend.go` |
| Only `internal/cost` decodes cost events | No. The Claude Code adapter reads the total cost and each model's cost from the stream, applies its own rule for a final event that arrives twice, and reads the cost of sub-agents. | `internal/backend/claudecode/parser.go`, `internal/backend/claudecode/subagents.go` |
| Nothing from the account's own settings reaches a Codex run | Yes, by the run home piece (yoyodyne-al3l). The run home's settings file is written by the harness (`runSettings`), and only the account's login file and its record of past sessions are linked from the account (`accountLinks`). | `internal/backend/codex/context.go` (`prepareRunHome`); `internal/backend/codex/runhome_test.go` |
| The Codex run's home is `codex-homes/<alias>/` in the state folder, outside every account's own home | Yes, by the same piece. Every invocation, read-only ones included, runs under it, and a home that would hold or sit inside the account's own home is refused before anything is made. | `internal/backend/codex/context.go` (`prepareRunHome`); `internal/backend/codex/backend.go` |

## Build pieces

1. **The Codex run's home and settings.** Built by yoyodyne-al3l. The adapter makes each account's run home at `codex-homes/<alias>/` in the harness's state folder, with `default` as the alias of the default account, and writes the settings file there itself, from the harness's endpoint configuration. From the account it links only what Codex needs to sign in and its own record of past sessions.

   Its tests show that an MCP server, a sandbox or approval setting, and a profile set in the account's file do not reach a run, for the developer, the reviewer and a management role, fresh and resumed. They also show that nothing is written under `~/.codex` or inside any account's own home, the default account's and one configured at `accounts/<alias>/` alike, and that a session started under the earlier home still resumes without signing in again.
2. **Cost reading leaves the Claude Code adapter.** This is the same piece as the first build piece in [provider usage and cost](provider-usage-and-cost.md), and is admitted once, not twice. Not built.
3. **Claude Code is given a role's instructions in a file.** Built by yoyodyne-07720, in `internal/backend/claudecode/instructionsfile.go`.

   **Why.** Before this piece, the Claude Code adapter passed the whole of a role's instructions as one command line argument, `--append-system-prompt`. Linux refuses to start a program given a single argument of 131,072 bytes or more, counting its closing zero byte. macOS limits only the total, at a much higher figure, so the fault did not show there. The developer who built naming evidence for agreed passages (yoyodyne-zgev7) calculated about 138,000 bytes for the Lead Product Manager's instructions with the role's real description. A recurring pass adds the product documents to the instructions (`withPassBriefing` in `internal/chat/passcontext.go`), which in this repository is about 45,000 bytes more, so other management roles' passes may have been over the limit too. The fault was calculated from these sizes; nobody saw it happen on Linux.

   **The rule.** The Claude Code adapter never passes a role's instructions as an argument.

   - It writes them, byte for byte, to a file, and names the file with `--append-system-prompt-file`. It does this for every session that has instructions, whatever their size and whatever the system. A session with no instructions is given no file.
   - The file is readable only by its owner, inside a new folder that only its owner can open, in the system's temporary folder. The Codex adapter already makes its folder for sessions that only read there.
   - It is written before the check that the reading guard will run, because that check starts Claude Code with the session's own arguments. It is removed when the call returns, however the call ended. A copy left by a harness that was killed is never read again, and is left for the system to clear.
   - A session whose file cannot be written is not started, and the error names the session, the temporary folder and the cause.
   - The record of what the invocation was sent still holds the text itself, not the file's path.

   **The check on an upgraded Claude Code.** `reliedFlags` in `internal/backend/claudecode/settingscheck.go` names the new flag in place of the old one. The recorded help for 2.1.286 names it only inside the description of `--bare`, as `--append-system-prompt[-file]`, and otherwise `helpNames` finds only a flag that opens an option line. Changing the list alone would therefore have refused every developer's start, so `helpNames` accepts that spelling for this flag.

   **What was rejected.** Shortening the instructions until they fit: they grow with each tool a role is given and with the project's own product documents, so the limit would be met again. Using a file only on Linux, or only above a size: the path would then go unused where this product is developed, and would fail first on somebody else's machine. Moving the instructions into the message on standard input: they would no longer be the session's instructions, and a provider would treat them as the message's text. The constraint that decided it: the size of a role's instructions depends on the project, so no fixed limit on one argument can hold for every project.

   **How it is shown to work.** The tests in `internal/backend/claudecode/instructionsfile_test.go` give every role the adapter serves more than 200,000 bytes of instructions, on a first turn and a resumed one, and find no argument of 131,072 bytes or more. They find that the file held exactly the instructions while Claude Code ran, that only its owner could read it, and that it is gone after a success, a failure, a cancelled call and a refused reading guard. One of them asks the installed Claude Code, against a local stand-in for the model, and finds the file's text in the instructions it sends; it is skipped where Claude Code is not installed. A test in `internal/cli/providerbinary_test.go` starts a real program through the harness's runner with instructions of that size, for four management roles, on a first turn, a resumed turn and a recurring pass with its product documents. On the forge's Linux check, that test would fail if the instructions were an argument.
4. **An architect's conversation keeps its reading tools when it fails over.** Not built. About 200 changed lines.

   Where the configured provider gives the architect reading tools over the checkout and the alternate provider does not, the conversation has no alternate. The harness decides this where it resolves a conversation's alternate (`conversationFailover` in `internal/cli/chat.go`), from what each adapter declares (`backend.GivesCheckoutReads`), not from a provider's name. It says so in a warning that names the agent and the reason. The turn then waits for its own provider, as it does with failover off. This covers a closed capacity window and a provider program that cannot run. An alternate that is another model on the same provider is unaffected.

   Rejected: letting the turn cross and telling it that it has no tools. That weakens the role's tool access, which the fallback rule forbids. Rejected: refusing the configuration when it loads. A configuration accepted today would stop loading, and the alternate does no harm while it is never used.

   Its tests show that an architect with a Codex alternate stays on Claude Code when its window is closed and when its program cannot run, and that the warning is given. They also show that another management role with the same alternate still crosses.

## What a reviewer can check

- The adapter contract links the usage and cost design and states no counting or pricing rule of its own.
- Once build piece 2 lands, no adapter decodes a cost event; only `internal/cost` does.
- No session's instructions are passed to Claude Code as an argument; each is given them in a file. The tests in `internal/backend/claudecode/instructionsfile_test.go` show it.
- Each adapter, fed a priced ending followed by malformed output, returns the result with the cost kept beside the error.
- No adapter reads configuration from the repository or from the account's own provider home. For Codex, the tests in `internal/backend/codex/runhome_test.go` show it.
- The Claude Code reviewer's tools only read and are limited to the run's worktree, and its shell runs only git commands that read.
- The Claude Code architect holds the same reading tools, limited to the clean checkout of main; the Codex architect holds none; every other management role holds none on either provider.
- Once build piece 4 lands, no architect's turn moves from a provider that gives it reading tools to one that does not.
- No file the harness writes for a Codex run is under `~/.codex` or inside any account's own home; each sits under `codex-homes/<alias>/` in the state folder.

## Evidence

- **Read on main at 4dd2b31eb848, on December 31, 2026:** `internal/modelfailover/modelfailover.go` (`Serve` and what it calls to move a turn); `internal/config/failover.go`; `AgentFailoverEndpoint` in `internal/config/endpoints.go`; `Substitutable` and `EligibleFor` in `internal/backend/endpoint.go`; `conversationFailover` in `internal/cli/chat.go`, and the lines of `internal/cli/exchange.go` and `internal/cli/sidestream.go` that pick an alternate; `failoverPolicy` in `internal/chat/usagelimit.go`, `rebuildForAlternate` in `internal/chat/rebuild.go` and `renderReadCheckout` in `internal/chat/readcheckout.go`. The list of invocations that can move, the row on an architect's turn and build piece 4 rest on them. No test was run.
- **Read at commit 18cee995c, on December 29, 2026, the change that builds piece 3 (yoyodyne-07720), made from main at f4b681cf and not yet landed when this was written:** `internal/backend/claudecode/instructionsfile.go` and its test; what the change does to `internal/backend/claudecode/backend.go`, `internal/backend/claudecode/settingscheck.go` and its test; and the test it adds to `internal/cli/providerbinary_test.go`. Build piece 3 and its row in the table rest on them. The tests were read, not run, for this revision.
- **Read on main at 5da30563, on December 29, 2026, and the same on main at b297e843 later that day:** in the Claude Code adapter, the part of `internal/backend/claudecode/backend.go` that builds a session's arguments (`Run`), `reliedFlags` and `helpNames` in `internal/backend/claudecode/settingscheck.go`, and the recorded help for 2.1.286 in `internal/backend/claudecode/testdata/cli-help/claude-2.1.286.txt`; `withPassBriefing` in `internal/chat/passcontext.go`; and the part of `internal/backend/codex/backend.go` that makes the folder for sessions that only read. What build piece 3 says of the adapter before the piece rests on them. Its figure of about 138,000 bytes is the developer's calculation.
- **Read on main at 7297f3ec, on December 25, 2026:** `internal/backend/codex/context.go` (`prepareRunHome`, `runSettings`, `accountLinks`), the part of `internal/backend/codex/backend.go` that picks the home an invocation runs under, and the list of tests in `internal/backend/codex/runhome_test.go`, with the first of them read whole. The two rows on the Codex run's home and settings, and build piece 1, rest on them. The other changes to the code this design covers between its check before that one and that commit, Codex evidence the harness records itself (yoyodyne-ifd.435.30) and finding the test that reached OpenAI (yoyodyne-ifd.435.31), change no rule stated here.
- **Read on main at 20d6ba39, on December 24, 2026:** `internal/config/accounts.go` (`DefaultAccountAlias`, `AccountConfigDirectory`), which puts every account but the default one at `accounts/<alias>/` in the state folder and the default one at the machine's own provider home. The Codex run home location rests on it.
- **Read on main at 597d03516883, on December 3, 2026:** this design, and the decision that the architect reads a clean checkout of main, including its point 6 on Codex. The architect's rows on its tools in the table rest on that decision and on the architect read access grant piece (yoyodyne-eslc), whose approved change was waiting in the merge queue for main when that revision was written; it was sent only once that piece closed. The code of that piece was not read.
- **Read on main at 55b3261d24d2, on November 22, 2026:** this design, and the review's second reading for execution, providers and cost (`docs/history/diagnoses/yoyodyne-ifd-437-84-6b.md`). That reading was taken against main at 848d86190 on November 21 and outranks the first reading where the two differ. The other rows of the table rest on it.
- **Not read for this revision:** how the Claude Code adapter reads cost (`internal/backend/claudecode/parser.go` and `internal/backend/claudecode/subagents.go`), and `internal/cost`. Build piece 2 reads them first.
- **Earlier sources:**
  - The rules on cost and on returning the best result with any error come from guarantee 5 and migration item 9 of [one owner for each guarantee](one-owner-for-each-guarantee.md), read whole at dba8cf1f on October 26.
  - The two changes the operator approved on October 18 are written here as decided. The Codex home location ruled on October 17 is replaced by this design, for the reason under Role eligibility.
