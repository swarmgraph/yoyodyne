---
id: setting-up-message-intake
kind: guide
title: 'Setting up scheduled message intake'
covers:
    - internal/cli/intakecommand.go
    - internal/intake/operator.go
    - internal/slack/intakequestion.go
    - internal/readmodel/intakequeries.go
built: built
parent: conversations
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-20T12:00:00Z
    reason: 'yoyodyne-ifd.435.56: the setup guide for scheduled message intake, with its two worked examples, and how to read and answer intake messages at the terminal and on Slack.'
---
# Setting up scheduled message intake

Part of: overview > conversations

This guide is for an operator who wants a message posted somewhere, such as a
bug report in a Slack channel, to start work without anybody passing it on by
hand. It says how to declare a query and its message reader, how to write the
rules a message is judged by, what a hostile message can and cannot do, and how
you read and answer intake messages at your terminal and on Slack.

Which source you read and which rules you keep are yours to choose. Yoyodyne
ships no query and no rules, and turns none on. It ships worked examples to
copy and adapt, [`docs/examples/intake-query.yaml`](../examples/intake-query.yaml)
for a source that can be asked for a time window,
[`docs/examples/intake-query-newest.yaml`](../examples/intake-query-newest.yaml)
for one that can return only its newest messages, and
[`docs/examples/intake-rules.md`](../examples/intake-rules.md); nothing
loads any of them, and a project that copies neither runs no query at all.
Every setting is described in full in
[scheduled message intake](configuration/conversations-and-reach.md#scheduled-message-intake),
and the reasons behind them in [the design](../designs/scheduled-message-intake.md).

## How it works

A watching `yoyo work` session runs each query on its schedule, through the
harness's own MCP call path, and writes down every new message it returns
before anything else happens. A message from a sender the query does not list
is recorded as ignored with none of its text. Each remaining message is read by
the message reader: a session the harness starts with no tools, no repository,
no tracker and no memory, which is shown the rules and the one message and can
only answer ignore, start one named rule, or ask. A start admits one work item
whose every part comes from the rule; that item is built, reviewed by a role
that did not write it, and landed under your project's merge policy like any
other. An ask becomes a question, by default to the Lead Product Manager.

## 1. Declare the server and its read tool

A query calls one tool of a server declared under `mcp`, and the tool has to be
marked `read`: a query runs with nobody watching, so it must change nothing
outside the harness. [Using MCP servers](configuration/mcp-servers.md) says how to declare a
server and log it in with `yoyo mcp login`.

## 2. Declare the query

Copy the `mcp` and `intake` sections of
[the worked query](../examples/intake-query.yaml) into your
`.yoyodyne/config.yaml`, and change them to your own source:

- **`tool`** names the read tool, written as server and tool.
- **`since_argument` and `until_argument`** name the two arguments your tool
  takes for the start and end of a time window; the harness fills them in.
- **`count_argument` and `count`** take their place for a source that cannot
  be asked for a time window and can return only its newest messages, such as
  a channel history tool that takes a channel and a count. Copy
  [the second worked query](../examples/intake-query-newest.yaml) instead.
  `count_argument` names the argument that says how many messages to return,
  and `count` is the most the harness asks for: a whole number from 1 to 200,
  and 20 where it is left out. The harness keeps the time window itself, and
  keeps only the messages sent inside it. Where more messages arrive between
  two runs than one answer holds, the ones it could not reach are reported to
  the development manager as possibly missed and counted on `yoyo status`;
  raise `count`, or run the query more often with `every`. A query names
  either both time arguments or `count_argument`, never both.
- **`time_format`** says how your source writes times: `rfc3339`, the
  default, for a date and time such as `2026-11-20T08:00:00Z`, or
  `unix_seconds` for seconds since 1970, such as Slack's `ts`. It must match
  both how the source writes each message's time and how it takes
  `since_argument` and `until_argument`, where the query names them; a
  message whose time is in the other form fails the run.
- **`items` and `fields`** say, by plain field names, where the messages are
  in the tool's answer and where each one's identifier, sender, text, time and
  link are. Look at one real answer from your tool to find them.
- **`senders`** lists the exact identifiers, as your source gives them, of the
  people whose messages count. `anyone: true` takes messages from anybody
  instead; `yoyo config show` names it wherever it is set.
- **`reader`** says which provider and model read each message, and is
  required: `reader: {provider: claude-code, model: claude-haiku-5-5}`. The
  provider has to be one your configuration already declares and that can
  start a session with no tools at all; Codex cannot today, so a query naming
  it is refused when the configuration loads. The model is chosen for this one
  small task, and what it costs is in the cost log under its own kind,
  `message-reader`. A plain name such as `reader: message-reader` is refused.
- **`rules`** is the path of the rules document in the repository (step 3).
- **`questions`** is `lead-product-manager`, the default, or `person` to have
  the questions put to you instead.
- **`every`** and **`limits`** bound how often the query runs and how many
  messages it reads, starts and asks about in a run and a day.

Run `yoyo config validate`. It refuses, in plain words, a tool that is not a
declared read tool, a missing time argument, a reader that is not a provider
and a model, and the rest of the list in
[scheduled message intake](configuration/conversations-and-reach.md#scheduled-message-intake).
The whole `intake` section is yours alone: no role's change to the
configuration can alter it, whatever a work item grants.

**Intake is refused under team mode.** Each machine keeps its own record of the
messages it has read, so two factories running against one repository could
both start work from one message. While `team.enabled` is on, any `intake`
section is refused when the configuration loads.

## 3. Write the rules

The rules say which messages may start which work. They are the Lead Product
Manager's, because deciding what work may enter the backlog is hers: ask her
in `yoyo chat` to file a rules document at the path your query names, such as
docs/product/intake/intake-rules.md, using
[the worked rules](../examples/intake-rules.md) as the model. Its one rule
turns a bug report posted in Slack into ordinary delivery work, fixed and
reviewed. Each rule opens with an identifier in square brackets and the words
saying which messages it covers, and names, indented under it:

- `workflow: delivery`, the only workflow a rule may name for now;
- `goal:` the identifier of one of your active goals, which the work serves;
- `priority:` 1 to 4, never 0, so a message from outside never goes ahead of
  reliability work without somebody deciding that;
- `type:`, `title:` and `done:`, and optionally `label:` and `from:`.

A rule that breaks one of these is refused and the others still apply. The
document is read as your target branch holds it when each query run starts,
never from a working tree.

## What a hostile message can and cannot do

Anybody on the `senders` list can write a message meant to steer what happens.
What it **can** do:

- start work a rule already allows, if it is worded to look like that rule's
  kind of message, up to `starts_per_day` items a day;
- draw a question, up to `questions_per_day` a day;
- once its work starts, try to steer the developer, who is given the message's
  text as untrusted text from outside because it is the report being worked
  from. The reviewer is given the same text and judges the change against it.

What it **cannot** do:

- choose the work: the goal, priority, type, label, title, done criteria and
  workflow all come from the rule, and a message naming a rule the document
  does not hold starts nothing;
- reach any role's tools or memory at intake: the reader holds none, and the
  Lead Product Manager is never shown a question's message, its link, or the
  reader's words, only its number, query, sender, size, time and the rules
  that might apply;
- send anything out: a run of an item started from a message holds no MCP
  tools, whatever its agent's list says, and runs in the same sandbox as any
  other run;
- land on its own: the change is reviewed by a role that did not write it, and
  lands only as your merge policy allows, waiting for a person where your
  policy says so.

**The sender is not told.** Replying to a message would be an act taken on a
schedule before any person or reviewer looked, so the first build never
replies. A sender sees what becomes of a report through the fix or its pull
request, if at all.

## Reading and answering at your terminal

These read the intake record on this machine, which holds text from outside, so
each is refused to a process the harness started for a role. Every time they
show is in your local time with the zone named.

```sh
./bin/yoyo intake list                 # every message, newest first, without its text
./bin/yoyo intake list --waiting       # only those whose handling has not ended
./bin/yoyo intake show 1a2b3c4d5e      # one message whole: text, link, readings, tests, answer
./bin/yoyo intake answer 1a2b3c4d5e ignore
./bin/yoyo intake answer 1a2b3c4d5e start slack-bug-report
```

`list` gives each message's number, query, when it was sent, its sender, its
size, and where it stands: waiting to be read, a question waiting and on whom,
decided to start and waiting to be admitted, started with its item, ignored
and why, or could not start and why. `show` adds the source's link, what the
reader decided and why, its question, each test and its word, and the text,
marked as untrusted text from outside, with any control character printed as
its escape rather than passed to your terminal.

`answer` works for a question on either route, the Lead Product Manager's or
yours, and for a message that already ended as ignored, so you can still start
one. A start names a rule the rules document holds now, is checked against it,
and is admitted at the query's next reading pass, within the intake hold and
the day's limit on starts. A message from a sender the query does not list kept
no text, and cannot be answered.

## Answering from Slack

Where a query says `questions: person` and the project reports to Slack, each
of its questions is put to every operator who bound a Slack member id, once, in
a direct message and never in a channel. It carries the query, the sender, the
rules that might apply with their wording, the link to the source message on a
line of its own, and one line of at most 300 bytes written by the AI reader,
marked as written by the AI reader from the message and not checked, with
secrets removed and escaped so it cannot mention anybody. Reply in that
message's thread with `ignore` or `start <rule>`; anything else records nothing
and says so. A question you answer at the terminal is not asked again.

A question you leave unanswered ends as ignored seven days after it was asked,
and an answer after that still counts.

## What status and the dashboard show

`yoyo status` prints one line for each query, and the dashboard's Intake
messages section shows the same: how far it has read, how many messages it
recorded, how they ended (started work, ignored, of which how many because the
sender is not listed, or could not start), how many wait and for what, the
minutes it skipped as too large to read, for a source that returns only its
newest messages the stretches of time it may have missed and the windows it
skipped, how many of its last runs failed, and
its questions and whom each waits on. Neither line shows any message's text,
sender or link.

Where the project has no Slack configured (`slack.enabled` is off), a question
a query reserved for you (`questions: person`) has nowhere to be sent, so
`yoyo status` lists each open one on its `Needs a human` line, under
`Yours to decide`, counted with the rest of what is yours. Each entry carries
what the direct message would: the message's number, the query, the sender (or
the words a sender not on a list), the rules that might apply with their
wording, when it was sent and asked in your local time with the zone named, the
source's link on a line of its own exactly as the source gave it, and one line
of at most 300 bytes written by the AI reader, marked as written by the AI
reader from the message and not checked, with secrets removed. A link that is
not a plain `http` or `https` web address is left out rather than shown
changed, and the entry says `yoyo intake show` shows it. This list is printed
only at your terminal: `yoyo status --json`, the dashboard, Slack channels and
every role's briefing carry the count alone, and a process the harness started
for a role is shown none of it. Where Slack is configured, `yoyo status` shows
the question as a count only, and the direct message carries the rest.
