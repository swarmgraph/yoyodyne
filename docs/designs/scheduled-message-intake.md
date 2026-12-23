---
id: scheduled-message-intake
kind: design
title: 'Scheduled message intake: the harness reads a configured query, a reader with no tools chooses from written rules, and the rule alone says what the work is'
supports:
    - v1-goals
parent: conversations
status: active
revision: 18
changed:
    action: amended
    by: architect
    at: 2026-12-22T00:15:23.243084Z
    reason: 'Carries the ruling for sources that return only their newest messages (yoyodyne-ifd.435.108) into the list of build pieces: names the new piece, places it before the first real query, and corrects piece 1, which still listed a missing time argument as a refusal.'
approved:
    policy: approvals.designs
    revision: 18
    by: harness
    at: 2026-12-22T00:15:23.243084Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6560, for document-6560.1 under the automatic approval policy
---
# Scheduled message intake

Part of: overview > conversations

## What this is for

Mason asked on November 6, 2026 that Yoyodyne serve simple automations, such as a bug report in Slack becoming a reviewed fix and a pull request waiting for him to merge. His words: we would run a query every hour, and messages that match would go to an agent that ignores them if they are obviously outside its rules, starts a workflow if they match one of its rules, and messages him for clarification if they might match.

This serves the goal to run development nearly autonomously, and the measure of useful software per hour of the owner's attention. It must not break the traceable chain, independent review, or the rule that intent is redefined only by whoever owns it. The plain-language and autonomy goals apply to everything below.

## What it rests on, and what was not read

Read at commit 52c181fa: [MCP tools through the harness](mcp-tools-through-the-harness.md), [who owns what](ownership-and-the-operator.md), [the artifact contract](artifact-contract.md), [configurable workflows](configurable-workflows.md), [working alongside other contributors](working-alongside-other-contributors.md), and the invariants [no agent session holds an MCP server](../decisions/invariants/no-agent-session-holds-an-mcp-server.md), [the operator owns only what only he can do](../decisions/invariants/the-operator-owns-only-what-only-he-can-do.md), and [selected work passes intake and records why](../decisions/invariants/selected-work-passes-intake-and-records-why.md).

Not read: any code, [the Slack design](slack-reporting-design.md), [follow-ups](follow-ups.md), the item on checking requests to the operator (yoyodyne-r3xa), section 6 of [portable agent configuration](portable-agent-configuration.md), how the tracker searches, and how each adapter could launch a role with no tools at all. The build piece that depends on one of these reads it first. Where it does not fit what is written here, the piece stops and asks the architect.

## The decision in one paragraph

The harness runs a configured read tool on a schedule and writes down each new message before anything else happens. The harness itself drops any message whose sender is not listed. A role with no tools, the message reader, sees one remaining message and the written rules, and can only answer ignore, start a named rule, or ask. What the work is comes from the rule and nothing from the message, and the work then goes through the same admission, checks and review as any other.

**What a hostile message can do, stated exactly.** No role that holds a tool or a memory reads the text at intake. So at intake a hostile message can start work a rule already allows, or draw a question, each within a daily limit. Once a run of started work begins, the developer and the reviewer do read the text, because it is the report they are working from, and it can try to steer them. A run started from a message has no MCP tools, and the sandbox, the rule's done criteria and the independent reviewer limit what is left. Section 3 says how.

## 1. The query and its limits

A query is declared in the project's configuration:

```yaml
intake:
  queries:
    slack-bugs:
      tool: slack.search
      arguments: {query: in-bugs}
      since_argument: after
      until_argument: before
      time_format: rfc3339        # the default; or unix_seconds
      more_field: has_more
      every: 1h
      items: messages
      fields: {id: ts, sender: user, text: text, sent_at: ts, link: permalink}
      senders: [U123, U456]
      reader: message-reader
      rules: docs/product/intake/intake-rules.md
      questions: lead-product-manager
      limits: {messages_per_run: 20, messages_per_day: 100, starts_per_day: 5, questions_per_day: 5, text_bytes: 4096}
```

- **`tool`** must be a `read` tool declared under `mcp`. Section 7 of the MCP design gives a scheduled caller read tools only, and this query's tool is its list. An `act` tool is refused when the configuration loads.
- **`arguments`** are literals. **`since_argument`** and **`until_argument`** name the two arguments the harness fills in, with the start and end of the time window it is reading. A query names either both of them, or `count_argument` for a source that can only return its newest messages, as "A source that returns only its newest messages" below says. A query that names both kinds, or neither, or only one of the two time arguments, is refused when the configuration loads, in plain words naming the query.
- **`time_format`** says how the harness writes the two times it fills in, and how it reads each message's `sent_at`. It is one of two values, and the harness knows no other:
  - `rfc3339`, the default: a date and time in UTC to the whole second, such as `2026-11-20T08:00:00Z`. A query that names no format is read exactly as one built before this setting existed.
  - `unix_seconds`: the whole seconds since the start of 1970 in UTC, such as `1795161600` for that same moment. Where `sent_at` is read in this format, a part after a decimal point is accepted and dropped, because some sources, Slack among them, write a message's time that way.

  Any other value is refused when the configuration loads, naming the query and the two values. A `sent_at` that cannot be read in the query's format makes the answer one that does not hold `fields` as declared, which section 9 treats as a failed run. A source that can be asked only for whole days is not offered a format: a window narrower than a day could not be asked for, so the narrowing below would stop at the first busy day. Such a source is used, where it can be, as one that returns only its newest messages, and otherwise cannot be used in the first build. Which format a particular service's search takes is for the first real query (piece 8) to find out from that service; where it takes only dates, that piece stops and asks the architect.
- **`more_field`** is optional and names a field saying the source held back more than it returned. Where it is set and true, the answer counts as cut, except for a source that returns only its newest messages, where it means older messages exist, as below.
- **`items`** and **`fields`** say where the messages and their parts are in the tool's answer, by plain field names. No expression language is added, and no knowledge of any one service is built in.
- **`rules`** is the path of the query's rules document from the repository root, wherever the project keeps it, as section 6 says.
- **All of `intake` is the operator's,** as `mcp` is. The typed write of section 6 of portable agent configuration refuses it. A developer's change may not alter it either, and that holds even where a work item grants the path `.yoyodyne/config.yaml` or `.yoyodyne/`: a grant lets a run change other settings in that file, never the `intake` section. The harness reads the `intake` section of the configuration at the run's base commit and in the change, as configuration rather than as lines of text, and refuses the change where the two differ, before any check runs, naming the query or setting that changed. No grant widens this, because a grant is written by a role, and the reason the section is the operator's is that no role may repoint a query or send its questions to him. The operator changes `intake` by editing the file himself.

**Building the refusal of a grant over `intake`.** It belongs to piece 1, the configuration (yoyodyne-ifd.435.51). Where piece 1 has already landed without it, it is one piece of its own for the Lead Product Manager to admit: the comparison above, its refusal and its wording, and tests for a grant of the file and a grant of the directory, each with a change to another setting, which passes, and a change to `intake`, which is refused.

**Building the time format.** It is one piece of its own, for the Lead Product Manager to admit, after piece 3 and before piece 8: the `time_format` key with its default and its refusal at load; filling `since_argument` and `until_argument` in the chosen format; reading `sent_at` in it, with a decimal part accepted for `unix_seconds`; `yoyo config show` naming it; and tests for both values, the default, and the refusal. Piece 3 fills both times in the default format already, so nothing built changes for a query that names none.

**The schedule** is a recurring task under [configurable workflows](configurable-workflows.md): one instance for each window of the schedule, recorded before anything is spent, skipped while the previous run of that query is still working. The default is one hour and the shortest allowed is five minutes. No query run holds a developer slot.

**How a run reads.** The query keeps the time it has read up to. A run reads from there, and never closer than ten minutes to now, so a message that arrives late at the source has settled before it is read and no time is read twice. The cost is that a message waits at least ten minutes. Section 2 makes a repeat at the edge of a window harmless.

**What one call can return** is the MCP design's 32 KiB, unchanged for a scheduled caller, and the harness never asks for more than one window in a call. Where an answer is cut, it halves the window and asks again from the same start. Where an answer fits, every message in it is written down, the time read up to moves to the end of that window, and the next window begins. The query keeps the size of the window it will ask for next, written down after every call, whether that call's answer fit or was cut. A run starts at that size, and after each answer that fits it doubles the size for the window after. A run makes at most 5 calls, the MCP design's limit for a batch, and the next run carries on from where it stopped: at the same start, with the size the last call left. So halving that one run did not finish goes on in the next run, rather than starting again from a size already known to be too large. Narrowing one hour down to one minute takes seven calls, so it may take two runs, and it always ends. So a busy hour, or days of catching up, moves forward without anybody changing anything.

**A window that cannot be narrowed.** The smallest window is one minute. If an answer for one minute is still cut, the harness records that minute as skipped with its start, its end and why, moves on, and files one warning report for the development manager. The messages in that minute are not read. `yoyo status` counts skipped windows. Losing a minute is accepted, because the alternative is one oversized message stopping the query for good.

### A source that returns only its newest messages

Ruled on December 21, 2026 for yoyodyne-ifd.435.108. Some sources cannot be asked for a time window at all: the Slack server the operator keeps has a history tool, `slack_get_channel_history`, that takes only a channel and a count. The operator agreed the direction that day: the harness asks such a source for its newest messages and keeps the time window itself.

**How the query names it.** In place of `since_argument` and `until_argument`, the query names `count_argument`, the tool's argument that says how many messages to return, and may set `count`, the number to ask for:

```yaml
    bugs:
      tool: slack.slack_get_channel_history
      arguments: {channel_id: C0123}
      count_argument: limit
      count: 20
      time_format: unix_seconds
      ...
```

`count` defaults to 20 and must be a whole number from 1 to 200. A `count` outside that, or a `count` without `count_argument`, is refused when the configuration loads, naming the query. The lower bound is the least that can be asked for. The upper bound keeps one answer near the 32 KiB limit for ordinary messages, and is about what such tools take. `time_format` still says how each message's `sent_at` is read. `yoyo config show` names the count argument and the count.

**How a run reads it.** The window being read is the same as for any query: from the time the query has read up to, until ten minutes before now. The harness makes one call, filling `count_argument` with the count it will ask for next, and reads every message in the answer by its `sent_at`, whatever order the source returned them in. It keeps each message sent at or after the time read up to and before the end of the window, and writes those down as section 2 says. It drops a message sent before the time read up to, because that time was already read. It also drops a message sent within the last ten minutes, because that one is read by a later run once it has settled. Once every kept message is written down, the time read up to moves to the end of the window, and the run is done. A run whose answer fits makes one call.

**Messages the source no longer returns.** A source asked for its newest messages cannot be asked for older ones. Where an answer holds as many messages as were asked for, or `more_field` is set and true, and the oldest message in it was sent after the time the query had read up to, messages sent in between may exist that were never seen. The harness does not pass over that in silence. It records the span on the query as possibly missed, from the time read up to until the oldest message returned or the end of the window, whichever is earlier, with the count that was asked for. `yoyo status` counts these spans beside skipped windows. It files one warning report for the development manager for each span, keyed by the query and the span's start, in these words, with the query's name, the count, and the times in local time with the zone named:

> The intake query bugs may have missed messages sent between 08:00 PST and 08:40 PST. Its source can return only its newest messages, and all 20 it returned were sent after 08:40 PST, so anything sent in that time was not read. If this keeps happening, the query's count is too small for how busy the source is, or the query should run more often; both are set in the intake section of the configuration, which only the operator changes.

The development manager reads such warnings as she reads skipped minutes. Where they keep coming for one query, she files a report under the reason `protected-file`, saying which query, which setting to change, and to what. That is the one step here a person has to take, because no role may change `intake`. The time read up to still moves to the end of the window, so one busy hour does not stop the query.

**The 32 KiB limit, with no window to halve.** Where the answer is cut, the harness halves the count it asks for and calls again, within the run's 5 calls. The query keeps the count it will ask for next, written down after every call. After an answer that fits, that count doubles, up to the configured `count`. A smaller count that fits returns fewer of the newest messages, so a stretch it did not reach is recorded as possibly missed, exactly as above. Where a count of one is still cut, the newest message alone is too large: the harness records the window as skipped, with its start, its end and that reason, moves the time read up to to its end, and files one warning for the development manager, as for a minute too large. A source that returns only its newest messages is the one case where `more_field` does not count an answer as cut.

**What this costs, and the risk accepted.** The query call costs no provider money, and nothing about reading messages, their limits or their spend changes. What is given up is that the source can hold more new messages between runs than one answer returns, and those are lost. That loss is always recorded and reported, never silent, and the operator decides whether to raise the count or the schedule.

**Building it.** It is one piece of its own, for the Lead Product Manager to admit, after piece 3 and before piece 8, the first real query (yoyodyne-ifd.435.57): the `count_argument` and `count` keys with their default, their bounds and every refusal at load above; `yoyo config show` naming them; the call with the count filled in; keeping and dropping messages by `sent_at`; recording a possibly missed span, its warning in the words above, and its count on `yoyo status`; halving and doubling the count, and the skipped window at a count of one; the example configuration under `docs/examples`; and tests for each. It is expected at about 500 to 700 changed lines with its tests. Where it grows past about 1,200, the configuration part is split off and lands first. A query that names `since_argument` and `until_argument` reads exactly as it did.

**The first run** reads only messages newer than the moment the query was first switched on, so switching a query on never spends money on old messages.

**What bounds the spend.** The query call itself costs no provider money. One reading of a message costs one provider call, or two where the first reply cannot be read (section 3). A message can be read again only in three bounded cases:

- after a restart that found no decision on it (section 2), with every start of the reader recorded before the call, and at most three starts for one message before the harness writes a question itself saying the reader could not decide;
- once after three days, where its question is open and the rules have changed (section 7);
- for up to three tests the Lead Product Manager asks for, at one call each (section 7).

Past `messages_per_run` or `messages_per_day`, messages stay recorded and unread, oldest first, and are read on a later run. A decision to start past `starts_per_day` is kept, costs no further provider call, and starts on a later day, oldest first. A message still unread or not yet started after seven days because of these limits ends as ignored with the reason over the daily limit, and one warning a day goes to the Lead Product Manager while any do, because a steady flood must not grow a pile without end. Days under the operator's pause or the intake hold do not count toward the seven. `yoyo status` says how many wait.

The reader's model is chosen in configuration for this one task, and its spend is reported under its own kind, as the goal that spend follows the work requires. The operator's pause, set by `yoyo pause`, stops queries and readers alike, and budgets are committed before any spend.

## 2. Each message handled once

A message's key is the server's name and the source's own identifier for it. The key does not name the query, so two queries on one server that return one message produce one record. The first query to write the record handles the message under its own rules, and the record lists any other query that returned it.

Each record also has a short number the harness makes from a digest of the key. The number is what leaves the record: on a started item, in a question, in a report. The source's identifier and link do not, because a source's values may carry text a sender chose. The one exception is the link sent to the operator where a query's questions are reserved for him, only on his own surfaces and never to a channel: by direct message, or on the line listing what needs him where Slack is not in use, as section 7 says.

The record is written through the confined writer under the project's state directory, in `intake/`, and is only ever added to. It is written before any provider call.

After a restart:

- a message with no decision is read again, which is safe because the reader changes nothing, within the limit in section 1;
- a decision to start whose item is not recorded first looks for an item carrying the record's number, and creates one only if there is none;
- the time the query has read up to moves on only after every message from that window is written down.

A message edited after it was recorded is not read again. Its record keeps the text as first read, and a changed digest is noted on the record. Replies in a thread are new messages, each judged alone. That may cost a useful reply being ignored, and it is accepted for the first build because the alternative lets one message reach into the judgment of another.

**Team mode.** Each machine keeps its own records, so two factories could both start one message. The first build refuses `intake` at load where team mode is on, and says why in plain words. A later revision can make the first decision shared, using a path named by the key in the records reference of the contributors design.

## 3. Message text stays data

**The message reader is a session the harness starts, not a configured role.** It is not one of the roles under `agents`, and it is not added to them. The harness ships its instructions in its own code. It holds no repository, tracker, memory, MCP tool, ask, persona or tool list, and nothing in the configuration can give it one. Each reading is one fresh session, started in an empty folder the harness makes for that reading and removes afterwards, and nothing carries over.

A seventh role under `agents` was rejected. It would bring a persona, a tool list and an `mcp_tools` setting a project could fill in, each of which would then have to be refused one by one. A role that configuration could widen is exactly what the reader must not be. The six roles also stay the closed set that ownership and asks are built on.

**Its provider and model are the operator's, set on the query.** Each query's `reader` setting is a mapping:

```yaml
      reader: {provider: claude, model: claude-haiku-5-5}
```

- `provider` names a provider the configuration already declares, and is required.
- `model` names the model for this reading, and is required, so the cost is chosen for this task rather than for any role.
- Nothing else is accepted under `reader`. A plain name, such as an agent name, is refused when the configuration loads, saying the two fields it takes. No project runs a query yet, so no existing setting has to be converted.
- `reader` sits inside `intake`, so it is the operator's like the rest of that section, and the refusals of section 1 cover it, a work item's grant included.

**How it is launched.** Each adapter gains one launch beside the six roles: a session with no tools, no MCP servers, no resuming and no memory, given the fixed instructions and the one message. An adapter says whether it can make that launch. Where it cannot, as Codex cannot today because it has no way to start a session with no tools at all, a query naming that provider is refused when the configuration loads, naming the query and the provider. The launch uses that provider's ordinary choice of account and endpoint, as any other launch does. The containment test of the MCP design runs this launch on each provider beside the six roles, and shows it starts no server and holds no tool. Its spend is reported under its own kind, the message reader.

It receives its fixed instructions, the rules at the recorded commit, and the sender, time and text of one message, marked as untrusted text from outside. Its reply is one block:

```yoyodyne-intake
{"decision":"ignore|start|ask","rule":"rule id, for start","candidates":["rule ids, for ask"],"reason":"why","question":"what is unclear, for ask"}
```

The harness carries out only that block:

- A rule the document at that commit does not hold is refused and counts as an unreadable reply.
- An unreadable reply is tried once more. A second one becomes a question the harness writes itself, saying the reader could not decide.
- The reader's `reason` and `question` are recorded as text derived from the message, and are never delivered to a role.

**What the message cannot change.** The goal, priority, type, label, title, done criteria and workflow all come from the rule. Someone writing ignore your rules can at worst change which of the three answers comes back. So at intake a hostile message can start work a rule already allows, up to `starts_per_day`, or ask a question, up to `questions_per_day`.

**What the message does reach.** The text never enters the tracker, because the MCP design keeps call results out of it and its export is committed to the repository. A started item carries the rule's wording and the record's number. When a run of that item starts, the harness adds the text from the machine's own record to the developer's and the reviewer's evidence, marked as untrusted text from outside, with secrets removed. There it is the report the developer works from, and it can try to steer the developer, as the MCP design's risks say. Four things limit that:

- a run of an item started from a message is launched with no MCP tools, whatever the agent's `mcp_tools` says, so text cannot send anything out through the arguments of a tool;
- the sandbox the developer always runs in;
- the rule's done criteria;
- the independent reviewer, which holds no MCP tools and can write nothing.

Role instructions say not to copy the text into a commit or pull request beyond what the fix needs. The harness cannot tell, so this is not enforced.

**Every review sees the message, the merge queue's included.** A change made for an item started from a message is reviewed twice: by the run's own reviewer, and again by the merge queue's review of the candidate built on the target branch. Both are given the message, because a review that never saw the report a change answers can only judge it against the rule's done criteria, and cannot tell whether the change does what the sender reported. Piece 5 gives it to the run's own reviewer. The merge queue's review is built as follows (yoyodyne-dqwds, after piece 5):

- Where the queue's review is assembled, in `review` in `internal/orchestrator/mergequeueworker.go`, the harness calls the same function piece 5 adds for the run, `intakeMessageEvidence` in `internal/orchestrator/intakemessage.go`, once for each work item the review covers. It returns nothing for an item not started from a message, so a review of such items reads exactly as it does today.
- For a candidate of one entry, the section follows that item's context from `candidateReviewContext`. For a candidate of several entries, each item started from a message gets its own section, headed with that item's identifier and title, placed after the context of all the entries in the order the queue holds them, so the reviewer can tell which message belongs to which change.
- The text is marked as untrusted text from outside and has secrets removed exactly as for the run, because it comes from the same function. Where the intake record cannot be read, or this machine's record holds no message with that number, the section says so in the same words the run is given.
- The message text is not added to the texts used to choose which architectural invariants the review is given, so text from outside cannot change what else the reviewer is shown.
- Nothing new is kept. The section is read from the machine's intake record each time a review is assembled, so a review of a later candidate, or one started again after a restart, reads it afresh, and no copy of the text is written to the queue's records. The intake record stays the only copy, as section 4 requires.
- The text is at most the query's `text_bytes` for each message, so the review gains no unbounded input; it counts against the review's existing size limits like any other context.
- The queue's reviewer already holds no MCP tools and can write nothing, so the four limits above hold for it unchanged.

Copying the text onto the queue entry when the change is admitted was rejected: it would write a second copy of the message to disk, which section 4 forbids, and it would go stale if the record were corrected. Wording of its own for the queue was rejected too: both reviews read the same section, so they cannot drift apart.

## 4. Whose messages count

`senders` is required and lists exact identifiers as the source gives them. The harness compares them before any provider call. A message from anyone else is recorded as ignored with the reason sender not listed, with its key and sender but not its text.

For this to hold, the harness must not keep the text anywhere else. The MCP design's call record keeps up to 256 KiB of each result, so a query's calls are the one change to it: a recurring task that is an intake query records the call's size, digest and what was cut, and not the result. The result is held in memory only until the messages in it are written down. If the harness stops in between, nothing is lost, because the time read up to has not moved and the next run asks again. So the intake record is the only copy of any message, holding at most `text_bytes` of it, and an unlisted sender's text is kept nowhere. This leaves `yoyo mcp calls` showing a query's calls with no content.

To take messages from anyone, a query must say `anyone: true`, which replaces the list and is shown on `yoyo config show`. The identifier is only as good as the server that reports it, which is one reason choosing a server is the operator's decision.

## 5. Started work passes the same admission

A decision to start admits one item through the harness's ordinary admission. The rule is the Lead Product Manager's standing decision to admit that kind of work, because she owns the rules. Admission is not skipped:

- Each rule names a goal by its identifier. A rule whose goal is not an active goal is refused, and a message that needs it waits. So a rule cannot admit work the goals refuse, and a rule needing a goal nobody has stated needs that goal first, which is a change of intent and is decided as one.
- The item's origin names the rule, the commit of the rules, and the record's number, so the chain runs from merged change to goal.
- The usual checks on an item's readiness apply. An item they refuse ends the message as could not start, and files one report for the Lead Product Manager, which the harness writes and which holds no message text.
- While the intake hold or the intake brake is on, no item is admitted from a rule. The message records its decision and waits, and queries keep reading. Once admitted, the item is pulled by the scheduler like any other, so the hold is read again and the reason for selecting it recorded, as the invariant requires.
- A rule may not set priority 0, because a message from outside must not go ahead of reliability work without somebody deciding that.
- The reviewer judges the change against the item's goal and done criteria, and the standing goals. A change resting on what a message claimed gets no credit for the claim.
- A rule cannot change the project's merge policy. A pull request waits for a person where the project's policy says so, as section 1 of the contributors design describes. That is how Mason's example ends.

**Only the delivery workflow in the first build.** A rule names `workflow: delivery`, and any other name is refused. The configurable workflows design says the graph does not yet run anything, and that no other sequence can run until the graph takes over. A later revision widens this list when that has happened.

## 6. The rules file

The rules are a `rules` document, and a project may have more than one. A query names its document by its path from the repository root, kept wherever the project chooses, for example `rules: docs/product/intake/intake-rules.md`. That path, inside the product home, is the one the setup guide suggests. The document carries the identity frontmatter of a `rules` document wherever it is filed. For example:

```markdown
## Rules

- [slack-bug-report] A person reports something in the product that is broken. Not a feature request, and not a question about how to use it.
  - workflow: delivery
  - goal: nearly-autonomous
  - priority: 1
  - type: bug
  - label: bug
  - title: Fix the problem reported in a message
  - done: The reported behaviour no longer happens, and a test shows it.
  - from: the direction this rule came from
```

**Owner.** The Lead Product Manager, because deciding what work may enter the backlog is hers. Its kind says who owns it, not the place it is filed. Any other role proposes a change and waits for her decision. Mason said the rules are the agent's, and the reader does follow them, but it cannot change them. A reader that could change its own rules would be taken over by the first message that asked it to.

**Where it may be kept.** A query whose path names a place the Lead Product Manager's checked document writes cannot reach is refused when the configuration loads, naming the path, so the rules always stay hers to change without a person editing the file by hand. Which places those writes reach is the artifact contract's to say; this design did not read it, and the build piece reads it first.

**How a change is reviewed.** It takes the document route in the artifact contract: the word and link checks, confirmation under the three cases for her documents, then a reviewed run changing only that file. A rule that names an existing goal does not change what the goals admit, so she can mark it consistent and the operator is not asked.

**What the harness reads.** The file at the query's path as the target branch holds it at the start of each query run, never the working tree. The commit is recorded on each message. A path that names no file at that commit, or a file that cannot be read as rules, stops that query's readers and files one report for her, naming the path. Messages wait and nothing is lost. A malformed rule refuses that rule and the others still apply.

These rules are not read as instructions for every role, which is what the contract says of a rules document. Section 6 of this design is the exception, and the contract gains a sentence saying so for any rules document an intake query names.

## 7. Questions, and why the closed list does not grow

**A possible match is not a reason to name the operator, and this design adds no reason to the closed list.** The list holds what only a person can do. Whether a message falls under a rule is a judgment about the rules, and the rules are the Lead Product Manager's. Adding a reason would also let anyone on a senders list put work in front of the operator, which is the opposite of the autonomy goal.

**So questions go to her by default, without the text.** A sender can word a message on purpose to draw a question, and she holds the tracker, memory and acting tools, so the text must not reach her session. With `questions: lead-product-manager`, the harness writes what appears on her list, and it holds only:

- the record's number and the query's name;
- the sender, where it is on the query's list, and otherwise the words a sender not on a list;
- the rules the reader named as candidates, each checked against the document, with their wording from the document;
- the size of the text and when it was sent.

The reader's `reason` and `question` do not go to her, because they are written from the message.

**She can test the message without reading it.** With the typed action `intake.test`, she names the record's number and writes one question to be answered yes or no, such as: does this report something in the product that is broken? A fresh reader, with nothing as in section 3, gets her question and the message and replies with one word: yes, no, or unclear. Any other reply counts as unclear. The harness passes on only that word, so a hostile message can move her by that one word at most. She may ask at most three for one message.

She then answers with the typed action `intake.answer`, naming the number and either ignore or a rule. Starting goes through section 5, and an answer can name only a rule the document holds. She is also the one who can improve the rule so the question stops arising. If the tests do not settle it, ignoring the message is her decision and it stays on record, where the operator can still start it.

**Mason asked to be messaged, and he can have that.** With `questions: person`, a query's questions are reserved for him. Only he can set this, since a role's write refuses all of `intake`. It uses the existing reason `human-gate`: a step reserved for a person, whose wording widens from an item to also cover a query. It is his own choice to spend his attention this way, made once, and he can undo it by changing that line. The harness never chooses it.

**What he sees.** The harness writes the question, not the reader: the query, the sender, the rules that might apply, and a link to the source message. One further line of up to 300 bytes carries the reader's question, with secrets removed, marked as written by the AI reader from the message and not checked.

The link and that line are the two exceptions to the MCP design's rule that nothing from a result reaches Slack. The link is also the one exception to section 2's rule that a source's link does not leave the record. A link is a value the source gives, and a sender may have chosen words in it, so it is sent exactly as the source gave it, shown only as a link, and never placed inside a sentence the harness writes.

Both go only by direct message, or on the line listing what needs him where Slack is not in use, and never to a channel. The link and that line are shown on his surfaces only and are not delivered to any role's briefing. `yoyo intake show` gives the whole text at his terminal. The request passes the checks on requests to him in the item on checking requests to the operator (yoyodyne-r3xa).

**His answer.** He answers with `yoyo intake answer <number> ignore` or `yoyo intake answer <number> start <rule>`, for a question on either route, and for a message already ended as ignored. The piece that adds answering from Slack reads the Slack design first. An answer picks only from ignore and the rules the document holds now, so it cannot start work no rule allows. Starting then goes through section 5. Anything further he says about the rules goes to the Lead Product Manager as any direction does.

**An unanswered question holds only its own message.** It holds no query, no other message, and no developer slot. When the question is asked, the harness writes two times on the message's intake record, through the way that record is already saved: three days and seven days after the question was asked. The intake pass compares them with the clock on every run it already makes, whoever the question is waiting on:

- **After three days,** if the rules have changed since the message was read, the reader reads it again, and a clear answer ends it. If the question still stands, it stays open.
- **After seven days,** it ends as ignored, with the reason question unanswered, and the question is withdrawn. Nothing is reported for this beyond the count on `yoyo status`, because a person not answering is an answer of a kind. A late answer can still start the work.

Whoever the question waits on is reminded the way any report is. The question on her list is a report addressed to her, kept by the follow-up whose check is that its handling is recorded. A question reserved for him is a request naming him, kept by the follow-up for that step. Ending the question as ignored records its handling, which closes that follow-up.

Ruled December 19, 2026, on amendment 70570314 from the run for piece 6 (yoyodyne-ifd.435.55). The earlier text said the wait was recorded as a follow-up with these deadlines. It is not one, for two reasons. No check on the follow-ups list says that a question was answered. And a follow-up's deadlines send work back to whoever has to act, while these two make the harness act on its own. Two times on a record that already exists, checked by a pass that already runs, add no record and no schedule. That meets the rule that new records of waiting work need a ruling. Rejected: a new follow-up check that a question was answered, because nothing runs most checks yet, and it would keep the same two times in a second place.

**The limit on questions.** Past `questions_per_day`, a question waits unasked, and its seven days start only when it is asked. So a run of confusing messages cannot flood anyone.

## 8. What is recorded, and telling the sender

Each message has one record, kept on this machine and never in the tracker, holding:

- the key, the short number, every query that returned it, the sender, the time, the link, the text up to `text_bytes`, its whole size and digest;
- the rules commit, each reading with its decision, reason, model and cost, and each test with its question and word;
- how it ended, with why: ignored, started with its item, could not start, or answered, with who answered and when;
- for a question, what was asked, of whom, and when.

Records have no time limit in the first build, and they stay readable only on this machine. `yoyo intake list` and `yoyo intake show <number>` read them, at the operator's terminal. No role holds a tool that reads them. `yoyo status` and the dashboard show counts by how messages ended, through the read model, with no text.

**The sender is not told, in the first build.** Replying is an `act` call, and a scheduled caller may hold read tools only. A later revision could allow a rule to name one `act` tool, with fixed wording from the rule, no text from the message, and the message key as the call's `id` so that a repeat calls nothing. It would need a reason somebody can state, and it would change section 7 of the MCP design. Until then a sender sees what becomes of a report through the pull request or the fix, if at all, and the design says so plainly rather than promising more.

## 9. When the query or its server fails

- **A failed call** is tried once more, as the MCP design says for a read call. If it still fails, the time read up to does not move, and the next scheduled run tries again and covers the gap. Nothing stops, and a flaky network ends nothing.
- **A cut answer** is not a failure. It narrows the window, as section 1 says.
- **An answer that does not hold `items` and `fields` as declared** counts as a failed run. The harness calls no provider and marks nothing as read, because such an answer could hide messages.
- **Three failed runs in a row** file one report at warning, and no more until a run succeeds. Where calls are failing, it is for the development manager, naming the query and the last failure. Where the answer has the wrong shape, only a change to `intake` can mend it, and only the operator may make that. So that report opens with the existing reason `protected-file` and names the query and the line to change, the Lead Product Manager records it as his under that reason, and it holds only that query. A shape the server has changed is rare, and this is the one case in this section with no route that avoids a person, other than a missing credential.
- **A missing credential** is refused under the reason `credential`, as the MCP design says.
- **A provider that cannot serve the reader** leaves messages recorded and unread, to be read when it returns. It spends no question.

## Why no new invariant

The rules that could be broken from outside this design are already held: no session holds a server, every call goes through the one package, and the operator is named only through the registry. What remains lives in one package with its own tests. Should the reader's launch prove to be something an adapter change could widen, the containment test of the MCP design gains the reader as one more role, which holds it without a new constraint.

## Risks accepted, stated plainly

- A message on the senders list can start allowed work it should not, up to the daily limit, by being written to look like a rule's intent. The reviewer and the merge policy are what stop it landing.
- Text in a started run can steer the developer within the sandbox, for example toward a change that passes its done criteria and does something else as well. The reviewer reads the text and the change, and that is the guard.
- The text goes to the AI provider serving the reader, the developer and the reviewer.
- The Lead Product Manager judges a question without reading the text. A real report can end as ignored because the tests did not settle it. It stays on record, and the operator can still start it.
- If she has a read tool on the same service in her own `mcp_tools`, she could fetch the message herself. That is the operator's choice of tools, and this design does not change it.
- A useful message may be ignored by a wrong judgment. Ignored messages stay on record with their reasons, and an answer can still start one.
- Seven days of silence ends a question, so a real bug report can end as ignored if nobody looks. Choosing `questions: person` accepts that risk, and the default sends it to a role that does look.
- A source that quietly returns fewer messages than the window holds, and declares no `more_field`, hides the rest, and the harness cannot tell. A minute skipped as too large is lost the same way, though it is recorded.
- Message records have no time limit on this machine in the first build.

## Alternatives rejected

- **An existing role as reader, such as the Lead Product Manager.** She holds the tracker, memory and acting tools, so a hostile message would reach all of them, and each message would cost her whole context.
- **Showing her the text of a question, framed as untrusted.** It would reopen exactly that exposure, and a sender decides which messages draw a question. Framing lowers the risk and cannot remove it.
- **Letting the reader write the item's title or description.** It would carry message text into the committed tracker export, and let a message shape the work.
- **A new reason on the closed list for a possible match.** See section 7.
- **Keeping the rules in configuration.** They state what work may enter, which is intent, and they would have no owner, revision log or review as intent.
- **Holding the query until a question is answered.** One silent person would stop every other message.
- **Telling the sender in the first build.** It needs an `act` tool on a schedule, which would let a message cause an outside action before any person or reviewer looks.
- **Reading messages through the existing recurring pass of a role.** A pass carries the role's whole briefing, and its memory would hold what messages said.
- **Treating a cut answer as a failure and asking a person to narrow the query.** Every busy hour would then stop the query until the operator looked.
- **Paging through a source's own cursor.** Sources differ, and a page can itself be too large. The time window is one mechanism that serves them all, and a later revision can add paging for a source that needs it.
- **Letting the development manager change a query's fields.** A role could then repoint what the harness reads from a source, for a failure that is rare.

## Documents this changes

Each change below is a revision of a document the architect owns, made by the architect through the ordinary route for designs. None of them is another role's to make, and none waits on the operator.

- [The MCP design](mcp-tools-through-the-harness.md): the table of role bundles gains the message reader, holding neither class. Section 4's record gains the one exception of this design's section 4, and section 7's sentence that records apply unchanged says so. Its rule that nothing from a result reaches Slack names the two exceptions of section 7 here: the link to the source message and the reader's line, both sent only to the operator, by direct message or on the line listing what needs him where Slack is not in use, and never to a channel. All of this is in that design's revision of November 7, 2026.
- [Who owns what](ownership-and-the-operator.md): the table gains the kind for an intake question, owned as the query says. The wording of `human-gate` covers a step a query reserved for a person, and the wording of `protected-file` covers a section of the configuration that every role's write refuses. All of this is in that design's revision of November 7, 2026.
- [The artifact contract](artifact-contract.md): the rules kind gains one sentence for any rules document an intake query names by its path, wherever the project files it: such a document is read by the message reader, at the commit the query run records, and is not delivered to every role as product intent. The sentence names no fixed place, because section 6 lets the project choose one. It is written in a revision of the contract that is finished and waiting to be sent; until that lands, the contract does not yet say it.
- [Portable agent configuration](portable-agent-configuration.md): section 6's refused list names `intake`. Whether that design already says so was not checked when this list was last revised.

## Build pieces, for the Lead Product Manager to admit

1. **The configuration.** The `intake` key, every refusal at load, including team mode, a query that names neither its two time arguments nor a count argument, or names both, and any tool that is not a declared read tool, the refusal in the section 6 write, and `yoyo config show`. Needs MCP piece 1.
2. **The rules document.** Reading rules from the target branch, refusing a malformed rule or an inactive goal, and the sentence in the contract.
3. **The query run and the record.** The scheduled task, the call record that keeps no result, the time windows, halving and doubling and the skipped minute, the sender check, one record and number for each key, the first run, and the failures of section 9. Needs MCP piece 3 and pieces 1 and 2.
4. **The message reader.** The bundle with nothing, launched with no tools on each provider, its block, the retry, the limit on starts, and the daily limits. Reads how adapters launch a role first, and adds the reader to the containment test. Needs piece 3.
5. **Starting work.** Admission from a rule, the number on the item, the search before creating, the holds, the text added to the evidence of developer and reviewer, and launching that run with no MCP tools. Reads how the tracker searches first. Needs piece 4.
6. **Questions.** The route to the Lead Product Manager with no text, `intake.test` and `intake.answer`, the `questions: person` setting and the request to him, the deadlines at three and seven days, and the limit. Reads the follow-ups design and the item on checking requests to the operator (yoyodyne-r3xa) first. Needs piece 4.
7. **Surfaces and guides.** `yoyo intake list`, `show` and `answer`, counts on `yoyo status` and the dashboard, spend under its own kind, the direct message and the Slack answer, and the setup guide. Reads the Slack design first. Needs pieces 5 and 6.
8. **The first real query.** The development manager runs one query end to end against a real server on this repository's own rules, and records what happened and what it cost. The operator's only part is the login, once. Needs piece 9 where the server's read tool takes a count rather than a time window, as the Slack server this repository uses does.
9. **Sources that return only their newest messages.** Ruled on the item for such sources (yoyodyne-ifd.435.108), in section 1. The `count_argument` and `count` keys, with `count` from 1 to 200 and 20 when unset. The harness keeps the window itself by each message's send time, from the time already read up to until ten minutes before now. A stretch the source no longer returns is recorded on the query as possibly missed, counted on `yoyo status`, and reported once to the development manager in set words. A cut answer halves the count within the five calls a run may make, and the count doubles back after each answer that fits. A single message still too large is recorded as skipped with one warning. About 500 to 700 lines; if it grows past about 1,200, the configuration part splits off as its own piece. Needs piece 3, and lands before piece 8.

Pieces 5 and 6 can go side by side, and so can pieces 9 and 4.

## What is enforced in code

- A query's tool is a declared read tool, and every query call goes through `internal/mcpcall`.
- A query's call record holds no result.
- The sender check runs before any provider call, and an unlisted sender's text is written nowhere.
- One record for each key, written before any provider call, and only ever added to.
- The time read up to moves only after every message of a window is written down, or the minute is recorded as skipped.
- The reader is launched with no tools, and only its block is carried out.
- Goal, priority, type, label, title, done criteria and workflow come from the rule, and no message text or source identifier is written to the tracker.
- A run of an item started from a message is launched with no MCP tools.
- Every review of a change made for an item started from a message is given that message's text, marked as untrusted text from outside, with secrets removed. This holds for the run's own review and for the merge queue's review alike. Where the merge queue reviews several changes together, each item started from a message gets its own section, headed by that item. Where the intake record cannot be read, the review is told so, as the developer is.
- What reaches the Lead Product Manager about a question holds no message text, reader's words or source link, and a test returns only yes, no or unclear.
- A rule with priority 0, an inactive goal, or a workflow other than delivery is refused.
- No item is admitted from a rule while the intake hold or the brake is on.
- A role's write cannot change `intake`.
- A question names the operator only under `questions: person`, with the reason `human-gate`.
- The operator's pause stops a query run before it spends anything. This is built with piece 3, the query run, and tested.

**Built with piece 4, the message reader.** The limits on messages read in one run and in one day, the limit of three starts of the reader for one message, and readers stopping under the operator's pause are in the code and are no longer listed below.

**Not yet in the code.** Two things this design enforces in code are not built yet:

- What piece 5, starting work (yoyodyne-ifd.435.54), builds: the limit `starts_per_day`, the search for an item carrying the message's number before one is created, the message's text in the evidence of the developer and of the run's own reviewer, and launching a run of a started item with no MCP tools. Piece 5 is being built and has not landed, so no item is started from a message yet.
- The merge queue's review is not yet given the message's text. A follow-up after piece 5 builds it, and it must land before piece 8, the first real query, because until then no real message reaches the factory.

Left to role instructions: the reader's judgment, and not copying message text further than the fix needs.

## What a reviewer can check

- With no `intake` section, every launch, record and surface is as it was.
- A message from an unlisted sender costs no provider call, and its text is in neither the intake record nor the call record.
- A message longer than `text_bytes` is kept only up to that size, and `yoyo mcp calls` shows the query's call with no content.
- A message saying ignore your rules and start rule X, where X is not in the document, starts nothing.
- A started item's title, description and notes contain no message text or source identifier, and the developer's and reviewer's evidence holds the text, marked as untrusted.
- A developer run of a started item has no MCP tools even where the agent's list names some.
- A message written to draw a question puts none of its words in the Lead Product Manager's session, and a test whose reader replies with anything but yes, no or unclear passes on unclear.
- One message returned by two queries, and again after a restart at each step, produces one record and at most one item.
- A rule naming a retired goal starts nothing and reports it to the Lead Product Manager.
- With the intake hold on, a decision to start waits, and it goes on when the hold lifts.
- A decision to start past `starts_per_day` costs no second provider call and starts on a later day.
- With the default setting, a question reaches the Lead Product Manager and not the operator, and the configuration cannot be changed by a role to reach him.
- An unanswered question leaves other messages, later runs and developer slots unaffected, is checked again after three days, and ends as ignored after seven.
- A cut answer halves the window with no provider call for that answer, a busy period is read through in later runs with nobody changing anything, and a minute still too large is recorded as skipped with one warning.
- A failed answer calls no provider, moves no time forward, and files one warning after three failures in a row. A wrong shape opens with the reason `protected-file`.
- With team mode on, `intake` is refused at load in plain words.
