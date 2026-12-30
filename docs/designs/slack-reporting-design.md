---
id: slack-reporting-design
kind: design
title: 'Slack reporting: events out, directives in, one thread per topic'
supports:
    - v1-goals
covers:
    - internal/slack
    - internal/cli/slack.go
    - internal/doctor/slack.go
checked_at: 943128e4fbea3565b21e3edfe95fde5d3f9ce11f
built: partly built
parent: slack
status: active
revision: 15
changed:
    action: amended
    by: architect
    at: 2026-12-30T05:00:03.088762Z
    reason: 'Brings the design into line with the Slack description and the code at main 9dadde116ca1: acknowledgments name no identifier; questions are not recorded as directives and are answered by the Lead Product Manager''s conversation run inside the Slack process (the earlier rule that the process never runs a provider is replaced); a bare resolve works; tokens are kept in the services folder; the Slack token test now exists.'
approved:
    policy: approvals.designs
    revision: 15
    by: harness
    at: 2026-12-30T05:00:03.088762Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 144, for document-144.1 under the automatic approval policy
---
# Slack reporting: events out, directives in, one thread per topic

Part of: overview > slack

## Status

This design serves epic yoyodyne-ifd.68 and is the deliverable of yoyodyne-ifd.68.1. Its implementation children are yoyodyne-ifd.68.2 (notifier and voice), yoyodyne-ifd.68.3 (sink, manifest, setup), and yoyodyne-ifd.68.4 (two-way steering). Each child names below the sections it builds. Reporting out and steering in are built. One part is not: a question in a thread reaches only the Lead Product Manager, whichever role it names. *Roles answering in threads: what has to be built first* says what remains of agents speaking in Slack threads (yoyodyne-ifd.68.25).

## What this is for

Work the harness runs on its own is acceptable only while it is visible, and without this channel visibility means a terminal an operator is sitting at. This design puts the same account of the work into a Slack workspace: one message per reportable event, in the reporting persona's own voice, one thread per topic, and a thread reply reaching the persona as a durable directive. It serves the autonomy goal (visibility is what makes unattended work tolerable, and thread replies are the override clause reaching a new channel), the legibility goal (one thread per topic is boundaries between topics; one voice per speaker is boundaries between speakers), and, for the inbound half, the directives goal verbatim: durable, discoverable, and enforceable regardless of which agent received them.

How the Slack code works today is described in [the Slack part](../parts/slack.md); this design records why it was built that way.

## Design decisions

**1. The source is the durable record, never the running process.** Runs, conversations, and branch reviews already persist normalized event streams that `yoyo-status` follows, and reportable milestones are already read from durable run state by the conversation's activity lines. The notifier reads exactly those records. Rejected: in-process hooks calling Slack from orchestration code. The recorded event is the account a person reading afterwards would get, so posting from it means Slack says what the record says; and a reporting channel wired into the run's critical path is one whose outage can touch a run, which the next decision forbids. The one message not read back from a record is the answer to something a person said to the app: the sink posts what the conversation call returned (decision 5).

**2. The sink is one separate, long-running process.** A single process (`yoyo slack`, started by hand or kept running by the product's supervisor) holds the Socket Mode connection, tails the durable streams from per-stream cursors, owns the thread map, and posts. Rejected: posting from each run process. Runs are ephemeral and concurrent; N processes posting means N racing writers to one thread map and a token in every run's environment. The credential boundary is two mechanisms, and each holds a different half. The reporter is a separate process, and every agent invocation receives a named, allowlist-constructed environment with the token pair removed, so no agent process is given a Slack token, by construction. The harness's own processes are only as clean as the shell that launched them: an operator who exports the pair into that shell gives it to the harness, whose agent children still never see it. Setup therefore teaches the per-project secret store rather than shell export, and the residue is a trusted process holding a secret, not an agent holding one.

**3. Reporting only observes; no run waits on it.** Slack being down, slow, or misconfigured changes nothing about any run: no wait, no failure, no park. The sink catches up from its cursors when it returns, so messages arrive late rather than never. At-least-once delivery is accepted: a crash between a post and its cursor advance may duplicate a message, and a rare duplicate is chosen over a lost one because the durable record, not Slack, is authoritative.

A sink starting with no cursor for a stream initializes that cursor at now and reports forward: history is never replayed into Slack, because a product with hundreds of recorded runs would otherwise open hundreds of threads the moment reporting is switched on. The cutoff is when reporting was switched on, not when a message happens to be posted: a stream that begins after the sink is running is reported from its own beginning, so a run started under a live sink is reported whole even if the sink falls behind, and only the pre-Slack past stays where it already is, in the durable records `yoyo-status` reads.

**4. Socket Mode, confirmed.** The harness runs on operators' machines behind NAT; the Events API would demand a public HTTPS endpoint per operator, which fails the near-one-click setup requirement outright. And Socket Mode is bidirectional on one connection, which is what made two-way steering an addition rather than a transport redesign: the websocket that posts is the websocket replies arrive on. Rejected: incoming webhooks, which are outbound-only, so two-way would mean a second transport later, which is precisely the rework this design exists to prevent.

**5. Persona voice is deterministic; agent-authored text is verbatim.** The channel carries agent speech, and each persona appears to speak with its own display identity and avatar, the reporter posting as its proxy. Two rules make that safe: **agent prose in Slack is text that a durable record holds**, whether a verbatim kind or a recorded conversation turn, and **reporting never invokes a provider**. Harness facts remain deterministically rendered; a persona's voice is its recorded words, never a generation made for the channel. Two kinds of outbound message, and the split is load-bearing:

- **Harness facts** (a run starting, checks passing, a verdict, a promotion) are rendered from the event by per-role voice templates shipped alongside the personas (68.2's deliverable), with each persona given its own Slack display name and avatar on the message. No provider invocation per event. Rejected: voicing events through a model. It prices visibility at a model call per event, makes the channel nondeterministic, and puts a model between a fact and its reporting; a model paraphrasing "checks failed" is a model that can misstate it.
- **Agent-authored text** (a report, a proposal's summary, an ask-exchange turn, the Lead Product Manager's answer) is posted as the agent wrote it, attributed to its persona, already redacted (decision 7). This is where the genuine voice lives, at no added cost and no added risk: it is text the agent already said, in a channel that already carries agent text to operators.

**Answering a person is the one place the sink's process runs a provider.** A question, or a message addressed to the app, is carried to the Lead Product Manager's conversation by opening it exactly as `yoyo chat` does, inside the sink's process: same conversation, same lease, same checks before the role is started. The conversation is opened for one message and released when the answer is in hand, and a sink that only reports builds none of what a turn needs. An earlier form of this design said the process holding the tokens must never be the process running an agent. That rule is withdrawn. What keeps the tokens from the agent is the environment every launch is built with, which leaves them out, and a test holds that for every provider the build ships (`internal/backend/conformance/slacktokens_test.go`). Rejected: a second process that only runs turns. It would mean the agent was never a child of a process holding the tokens, at the price of another process to keep running and a second path for handing a message to a conversation. This design has not established whether a session can read its parent process's environment.

The conversation records the reply, and the sink posts the text the call returned. Where the record holds only part of a long reply, the thread still gets the reply whole.

**Roles answering in threads: what has to be built first.** A reply in a work item's thread that is a question should reach the conversation of the role it @-mentions, or the Lead Product Manager's where it names none. The path is:

1. The sink reads the reply from the thread, checks the sender against the operator list, and takes it, with the thread's topic, to the named role's conversation.
2. The turn is run through the same conversation code as a turn the operator types, which makes the harness's own checks before starting a role ([harness-is-the-only-role-invoker](../decisions/invariants/harness-is-the-only-role-invoker.md)).
3. The role's reply is recorded in that conversation, redacted like every other turn.
4. The sink posts it in the same thread under the role's display name and picture.

A role with no conversation of its own gets no voice from this: the sink answers in the thread that the role named cannot take questions. A turn that fails posts nothing in the role's name; the harness posts that the question was not answered and why.

*Built, read at main commit 9dadde116ca1:* the four steps for the Lead Product Manager only, with a message that arrives during another turn queued; attribution of a directive to the role its reply @-mentions; and the test that no agent launched through any shipped provider is given a Slack token.

*Not built:* **a question in a thread reaches the conversation of the role it names**, for every role that has a conversation. Done when a reply mentioning the architect in a work item's thread produces a turn in the architect's conversation and that turn's recorded reply is posted in the thread under the architect's name.

*Rejected.* A role posting with a token of its own, because it puts a Slack credential in an agent process. Posting a role's reply as it streams, before it is recorded, because Slack would then carry words no durable record holds.

*What a reviewer checks.* No reporting pass starts a role or calls a provider. A role is started from Slack only through the conversation code `yoyo chat` uses. A thread reply naming a role produces a turn in that role's conversation, not the Lead Product Manager's. Nothing is posted under a role's name that the role did not say. The token test covers every shipped provider and fails when a token is passed through.

**What may arrive as a direct message.** A direct message is admitted only by naming its class, and a state fitting neither class does not DM. That is the rule a developer must not widen silently, stated here rather than in `heartbeat.go`:

- **Degraded** — the system is stopped, stale, or choosing nothing over ready work: something only a human fixes. Which states ship in this class is the operator guide's to list, because the list moves with every state admitted; what does not move is the admitting rule, and a state that fits neither class does not DM.
- **Advisory-once** — a fact that asks a person to act, spoken exactly once per fact, deduplicated durably, never repeated, never urgent in presentation. A notice that asks nothing of anyone is not in this class and is not sent directly: it is posted in the channel once and kept on the record. The bundle-improvement notice and the notice that the harness gave back a claim are posted that way, once per improvement or claim, with the dedup key recorded durably so restarts cannot re-announce; either is sent directly only in the case where it asks a person to act, and the code names that case (the Slack notices fix, yoyodyne-9b2fa). The rule follows the operator's request of November 27, 2026: only something that waits on him reaches him directly.

**6. One vocabulary, two directions.** Outbound events and inbound directives are two halves of one contract, correlated by topic (section: *Addressing*). The inbound half creates **no new directive machinery**: a thread reply is a new *receiver* for the existing directive record (same kinds, same pause semantics, same resolution), so nothing about the channel can weaken directive governance, because the channel does not have its own governance to weaken.

**7. Nothing unredacted can reach Slack, by construction.** Events are redacted before persistence (the design's existing security rule), the reporting passes read only persisted records, and a conversation's answer is redacted as the provider's output is read. A message body over Slack's size limit is truncated with a marker naming the durable record that holds the whole; nothing is ever split into a flood of messages to fit.

## The outbound vocabulary

Every outbound message is one envelope:

| Field | Meaning |
| --- | --- |
| `kind` | What happened — the reportable event types below. |
| `topic` | The thread key: `work-item:<beads-id>`, `exchange:<id>`, or `product` (section: *Addressing*). |
| `speaker` | The role and configured agent whose account this is, or `harness` for what no persona did. |
| `severity` | `critical`, `warning`, `note` — the reports vocabulary, and rendered so critical cannot be mistaken for a note; the words carry the meaning, decoration only adds to it. |
| `body` | The rendered or verbatim text. |
| `refs` | Correlation ids: run, conversation or exchange, work item, directive, pull request. |

### Who speaks

Who speaks is decided here rather than per implementation child, because one voice per speaker is the epic's legibility goal, and an attribution decided three times is three chances to voice one event differently.

The rule comes first and the table applies it, so a new event kind is attributed by the rule rather than by extending the table from imagination: **a persona speaks for its own judgments and its own authored text; the harness speaks for what it performs.**

| Event | Speaker |
| --- | --- |
| run claimed and started | the recorded selector: the development manager when it chose the item, the harness when the operator named it |
| checks passed or failed | harness |
| the reviewer's verdict | reviewer |
| the developer's attempt summary | developer, verbatim |
| promotion; publication; queued merge; merge | harness |
| a run parking or continuing (usage limit, overload, operator pause, unresolved directive) | harness |
| blocker recorded | harness |
| report filed | the role that filed it, verbatim |
| proposal raised | the role that raised it, verbatim |
| ask-exchange turn | the role whose turn it is, verbatim |
| an exchange closing, including unresolved at its round cap | harness |

Run-started deserves its line of reasoning, because it is the one place the speaker varies. The event carries the recorded selection reason, so the speaker follows the recorded selector: the development manager when it chose, and the harness when the operator named the item. The operator is not a persona, and a persona must not narrate selections it never made.

The initial reportable set is deliberately the milestones the conversation's activity line already reports, plus what has no terminal surface at night: run claimed and started, **carrying the recorded selection reason**, so the fact the `selected-work-passes-intake-and-records-why` invariant makes durable is also the fact an operator sees; checks passed or failed; the reviewer's verdict; promotion; publication, queued merge, and merge; a run parking (usage limit, overload, operator pause, unresolved directive) and continuing; a blocker recorded; a report filed, at its severity; a proposal raised; an ask-exchange turn, and an exchange closing, including closing unresolved at its round cap. An exchange that closes unresolved ends with a warning report the Lead Product Manager handles. The operator sees the exchange closed, and is asked to act on it only where its reason is on the operator's closed list in [who owns what, and when it reaches the operator](ownership-and-the-operator.md); that closing is exactly the kind of message this channel exists to carry. Each transition is said once; a thread is a narrative, not an event log scrolling sideways.

The set is versioned in the envelope and extensible: a new producer adds kinds without the sink, the threading, or the inbound half changing. The **notifier interface (68.2) takes `(topic, speaker, event)` and assumes nothing about the producer**. Runs are the first producer, conversations and branch reviews are the same shape, and ifd.99's ask exchanges are a recorded second consumer arriving later with `exchange:` topics and per-exchange cost beside its rounds.

## Addressing: one thread per topic

The primary topic is the work item: the first event for `work-item:<id>` opens its thread in the configured channel with a header message naming the item, and every later event for that topic is a reply in it. An ask exchange that concerns a work item posts into that item's thread, because the epic's rule is one thread per *topic* and the item is the topic; an exchange with no item gets its own thread. Product-level events with no topic (pause placed and lifted, intake held and released) post to the channel top level, unthreaded, because they are about the whole line and burying them in any one item's thread would misfile them.

One kind of message is addressed to a person rather than to a topic: a message that *What may arrive as a direct message* admits. It goes to a direct message with each person on the operator list, never into a topic's thread or the channel, because it is about the system being stopped and waiting on a human, or a fact told to that person once, not about any one item. A reply in a direct message the sink opened is acted on only under the same operator list and the same rules as a thread reply (section: *The inbound vocabulary*), so a direct message is a second place a person can be reached and never a second set of rules.

The topic-to-`thread_ts` map is durable at the state root, per product, owned by the sink alone, so a restart posts into the same threads. **Known limit, stated rather than solved:** the map is per machine, so two collaborators' harnesses against one shared repository would open two threads per item. That is team-mode coordination and belongs to yoyodyne-ifd.82.2; this design keeps to one sink per product per workspace and says so in its setup documentation.

## The inbound vocabulary (built by 68.4; designed now)

A reply in a topic's thread is first read for what it is for. A question is carried to the Lead Product Manager's conversation and is not recorded. A reply that could be either a question or an instruction is asked back in one line, and nothing is recorded. An instruction maps onto the existing directive surface and nothing else:

- A plain instruction records an **operational directive**, scoped to the thread's work item, `received-by` the persona it @-mentions or the Lead Product Manager by default. A thread that is not about a work item records nothing.
- The pausing kinds are **stated, never inferred**, exactly as the CLI requires: a reply opening `ambiguous:` or `artifact: <name>` records that kind, and must state what is unresolved or be refused. The same rule, because a pause nobody can name a reason for is a pause nobody can lift, and a classifier guessing which sentences pause work is the failure the CLI already refused.
- `resolve <how it was settled>` settles the one directive holding the thread's item. Where nothing holds it, or several do, it is refused, and the refusal says what each is waiting on. `resolve <directive-id> <how>` names one, with the existing unique-prefix rule, for something recorded elsewhere.

A message at the top of the channel steers nothing, because there is no item to scope a directive to; one that addresses the app is still answered.

Every inbound message is answered in its own thread, and the answer is itself an outbound event:

- **recorded** — the directive as recorded;
- **resolved** — a pausing directive resolved, so the work it paused may resume;
- **carried out** — an operational directive carried out. It paused nothing, so it is never reported as resolved: that would tell the person who asked that work resumed when nothing had stopped;
- **refused** — the refusal, with its reason;
- **heard** — a question, taken to the Lead Product Manager and not recorded.

In team mode, a directive that could not yet be shared with the team's other factories is answered with a sentence saying it applies on this machine only, in place of the acknowledgment.

**No answer names an identifier.** The person typed what is being read back to them, and an identifier is the one thing in it they would have to go and look up. The record keeps it for the processes that read directives, and nothing a person has to type in the channel requires it.

A directive recorded from a thread is indistinguishable, downstream, from one recorded by `yoyo directive` (same record, same pausing of the work it names, same discoverability), which is what "enforceable regardless of which agent received it" costs and all it costs.

**Authorization is allow-listed and defaults closed.** Inbound messages act only when their Slack user id is in the configured operator list; the list lives in `.yoyodyne` because user ids are identity, not secrets. The same rule governs a reply in a direct message the sink opened. An unlisted user's reply is acknowledged as not acted on, visibly, because a channel that silently ignores some people looks broken rather than closed. The default list is empty, so a workspace is not steered until an operator names themselves. Rejected for now: operator *commands* (`/stop`, `/hold`) from Slack. Directives move intent and commands move the machine, and widening the machine's control surface to a chat workspace is a separate decision; the inbound transport already exists, so adding it later needs no redesign, which is the standard this design is held to.

## Configuration and credentials

- The two Slack tokens are files in the harness's `services` folder, which no session the harness starts can read ([harness-services-are-out-of-every-session-reach](../decisions/invariants/harness-services-are-out-of-every-session-reach.md)). `SLACK_BOT_TOKEN` and `SLACK_APP_TOKEN` are set in the sink's environment only. Never in `.yoyodyne`, never in Beads, never in any prompt or context bundle, and structurally never in a run process (decision 2).
- In `.yoyodyne`: the Slack section (enabled flag, channel, the operator allow-list), validated like everything else, with a project that enables Slack but lacks a channel refused at load, before anything runs.
- The checked-in app manifest (68.3) declares the least scopes the design needs: posting, per-message display-identity override, marking messages with emoji, Socket Mode connectivity, reading thread replies in the configured channel, and opening and reading a direct message with a person on the operator list, for the messages *What may arrive as a direct message* admits. Setup is: create the app from the manifest, install, put the two tokens in the project's secret store, start the sink. The setup document is held to the readme's newcomer standard.

## What each child builds

- **68.2** — the envelope, the notifier interface `(topic, speaker, event)`, the reportable-event selection from the durable streams, the voice templates and display identities, severity rendering. Sections: *decisions 1, 5*, *outbound vocabulary*.
- **68.3** — the sink process, Socket Mode connection, cursors and catch-up, the thread map, the manifest and setup docs. Sections: *decisions 2, 3, 4, 7*, *addressing*, *configuration*.
- **68.4** — the inbound mapping, authorization, acknowledgments, wired to the existing directive record. Section: *inbound vocabulary*. Its precondition is the epic's, not a technical one: one-way has proven itself in production threads.

## Invariants and existing constraints

`one-promotion-per-target-branch` is untouched: this design performs no Git operation and no promotion. `selected-work-passes-intake-and-records-why` binds nothing here (this design schedules nothing and claims nothing), but the run-started message deliberately surfaces the selection reason that invariant makes durable. `harness-is-the-only-role-invoker` holds for a role answering in a thread: the turn is run by the harness's own conversation code, under the conversation's lease, and no role starts another. No agent acquires a credential or a new capability anywhere in this design; every post and every directive recording is the harness's own act.

## The communication rule

Every message the harness or an agent sends to a person follows four rules, whether the text comes from a template or a model:

1. **Write for an executive.** Brief, to the point, focused on what requires action, a decision, or represents a serious and unsolvable problem. One plain sentence of what; one of why it matters.
2. **Post on importance or on an ask; otherwise do not post.** Severity is importance, not actionability: important breakage posts even without an ask. Brief periodic status is fine ("*{item title}* has merged" is ok); the prohibition is walls and useless text, not short factual posts. Routine narration goes to the durable record, with an item's milestones in its own thread.
3. **Never bare id lists.** Aggregate with meaning ("31 items wait on triage decisions; the architect holds 8 rulings; next mover: the architect"), naming an item title-first only when the reader must act on it.
4. **Every message answers "why is the reader reading this" or is not sent**, with a generous reading of why: "so the operator knows a feature merged and can test it" is a legitimate answer. The test kills pointless text, not useful awareness.
