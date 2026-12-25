---
id: slack
kind: part
title: 'Slack: the channel that reports the work and carries replies and questions back to it'
supports:
    - design-document-upkeep
covers:
    - internal/slack
    - internal/cli/slack.go
    - internal/doctor/slack.go
checked_at: d23ba4959cc87ee93eaff5513eec2d5375456cd5
parent: overview
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-09T01:50:54.514869Z
    reason: The Slack part description linked to none of the seven documents that name it as their parent. This adds one point linking all seven. The nine existing points are unchanged, and so is the list of code it covers, checked against main at commit 23d2f27e47.
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-12T08:19:56.247826Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5855, for document-5855.1 under the automatic approval policy
---
# Slack

Part of: overview

## What the part does

Slack is one of the ways a person sees and steers the harness. For each product, one process runs until it is stopped. It reads the harness's durable records and posts what has happened into one Slack channel, one thread per work item. Anything about the whole product goes to the top of the channel rather than into a thread.

It also reads what people write back.

- A reply in one of its threads becomes a directive. It is the same record `yoyo directive record` writes, and the run pipeline consults it in the same way.
- A question in a thread, or a message addressed to the app, is carried to the Lead Product Manager's conversation. Her answer comes back in the same thread.

That conversation is the same durable conversation `yoyo chat` holds, not a second one. A question asked at a terminal can be answered from a phone, and the other way round.

The channel is a view of the records, never the record itself. Everything it says can be found in the records it was read from.

## Rules that must hold

**One process per product.** It takes the product's lease before it starts, and refuses to start without it. Two would each keep their own map of threads and post everything twice.

**Post first, then move the reading position.** A message is posted, and only then is its reading position saved. A process killed between the two repeats one message when it comes back; it never loses one. Losing a message would be a false account of the work, while repeating one is only a repetition.

**The starting point is set once.** The time this product's reporting starts from is taken on its first pass ever, and written before anything is read. Taking it again on every start would skip whatever was recorded while the process was down.

**Pacing.** Every message goes through one pacer shared by everything that posts. That includes the message that opens a thread and the emoji marks.

**Length.** One message is held under about 3,800 bytes. A longer one is cut, with a marker naming the record that holds the whole text. It is never split into many messages.

**Refusals a person must clear.** Examples are an app nobody invited to the channel, a revoked token, or a missing permission. These are logged once, then tried again quietly every five minutes. Any other failure of a pass is tried again after thirty seconds. Either way, the reading positions are unchanged.

**Status marks.** Each thread's first message wears one status mark, so the top of the channel reads as a board of what each item is doing. A change takes every other status mark off before putting the new one on, and records the change last. If the record and the message disagree after a crash, the next change still settles it.

**Who may steer.** Authority is closed by default. A reply records a directive, or reaches the Lead Product Manager, only if it comes from a Slack member the project bound to a person granted the right to direct work. The configuration derives that list.

- A person the project knows but has not granted that right is told which grant they are missing.
- Somebody the project does not know at all is refused once in that thread, and what they wrote is not read.
- If the project lists nobody it knows, everybody counts as known.

**What a reply becomes.** Only an instruction reaches the directive record.

- A question goes to the Lead Product Manager instead.
- A reply that could be either is asked back in one line, and nothing is recorded.
- A directive that pauses work is recorded only when the reply opens with the stated word for it: ambiguous, or artifact, each followed by a colon. Nothing guesses which sentences should stop work.

**Where a directive applies.** A directive from a thread is scoped to that thread's work item. A thread that is not about a work item records nothing.

**Every message is answered.** Every message read is answered in its own thread, with the person who wrote it named. The answer contains no identifiers.

**One conversation turn at a time.** Messages that arrive while a turn is running wait in a queue, are told so, and are passed on in the order they arrived.

**A bounded wait.** The wait for one turn is bounded by this channel itself. The bound is the Lead Product Manager's Slack turn time limit, or the shipped default when she sets none. The call runs beside the wait rather than inside it, so the thread is answered when the bound passes even if the code underneath never stops.

**Whose voice an answer is in.** An answer the Lead Product Manager gave is posted under her name. An answer the harness gave, such as a decision it carried out, is posted under the harness's name. A failure is never attributed to a role that did not speak.

## What it connects to

**The notifier.** It decides what each message says and in whose voice. This part only carries the message into the workspace.

**The durable records.** A feed reads them: run logs, reports, directives, and the conversation's own log. Anything a conversation turn did beyond its words reaches the channel through that feed, not through the answer.

**The read model.** It supplies where the harness stands, when somebody asks. It also says which directives are holding a thread's item when a reply settles one without naming it, and how each work item a message names is shown: with its priority, labels and title, once per message.

**The directive record.** The incoming side may record a directive, load one, and settle one; it can do nothing more to the record. In team mode a directive is recorded through the shared team records instead. If it has not yet reached the other machines, the thread is told it applies on this machine only.

**The tracker.** It is asked for a work item's title only when a thread must be opened for an item whose record carried none.

**The operators directly.** Messages about the harness itself being degraded also go to the operators as direct messages. Messages that are theirs to act on name them in the channel, so the workspace notifies them. Of the questions the harness files about an epic's scope, only one a step waits on the operator's answer to goes to them directly; one that starts nothing and holds nothing up stays in its item's thread. Every report the harness marks to be sent to them directly is posted in the channel, and the direct message goes with that post: in its item's thread, or, where it names no work item, such as the question about a document epic mode keeps waiting, at the top of the channel in a thread of its own rather than kept to the record. One decision says both where it is posted and that it goes to them directly (`sentDirectly`), and a restart says neither again. Once any of them is answered its thread says so, with the answer and who gave it (`epicanswers.go`). A reply in a direct message is the answer to a decision the sink asked for there.

**The intake record.** Where a scheduled intake query reserves its questions for the operator (`questions: person`), each open question is sent once to every operator as a direct message, never to a channel, holding the query, the sender, the rules that might apply, the source's link and one line of the AI reader's words marked as not checked. The ask is remembered in the same map as the asks about a stopped line, and a reply of `ignore` or `start <rule>` in its thread is recorded through the intake package, as `yoyo intake answer` records it (`intakequestion.go`).

**The doctor check.** The process writes down what it is running as (its process number, channel, workspace and start time), so `yoyo doctor` can see it. It removes that note when it stops.

**The processor-time record.** While it runs, the process reads its own processor time once a minute and keeps the readings under the product's state, so `yoyo status` can say its share of one core over the last ten minutes. The scheduler and the dashboard do the same.

**The supervisor.** It restarts this process between passes. Each pass holds a short lease that tells the supervisor not to restart in the middle of one. How the supervisor and the launch code do this is in files this description has not read.

**The documents filed under this part.** These designs and guides name this part as their parent:

- [Slack reporting: events out, directives in, one thread per topic](../designs/slack-reporting-design.md), the design for the channel as a whole.
- [Slack review threads for pull requests a person merges](../designs/slack-review-threads.md), the design for asking a person to review and merge in a thread.
- [Reporting into Slack: setting it up](../guides/slack/slack-setup.md).
- [Reading the Slack channel](../guides/slack/slack-channel.md).
- [Talking to the harness from Slack](../guides/slack/slack-steering.md).
- [Reporting into Slack](../guides/reporting/reporting-into-slack.md).
- [The Slack messages that need you](../guides/reporting/slack-messages-that-need-you.md).

## Where its code is

This part covers the whole Slack folder, the command that starts and stops the Slack process, and the doctor check that reports on it. The description above was written from three files in the folder, read at main commit 5c2ddeaf1baf:

- **The sending code:** the process, its passes, the status marks and the pacing. Read in part.
- **The conversation code:** carrying a message to the Lead Product Manager and bounding the wait. Read whole.
- **The incoming message code:** turning replies into directives or questions, and who may steer. Read in part.

The rest of the folder is covered but not yet described here. Going by the file names at main commit 73922587ea0e, it holds:

- the live connection to Slack and the calls made to it;
- supervision and launch, including the platform-specific launch code;
- the queue of waiting messages and the shared pacing;
- catching up after a long outage, and the feed that reads the durable records;
- decisions asked in direct messages, questions about intake messages asked there, messages addressed to the app, and strangers;
- the process's saved state, its heartbeat and its presence;
- the notices for stalls, provider outages, failing tasks, operator interventions and suggested improvements;
- the cache of work item titles.

What those files do is not described until someone reads them, and nothing in the sections above is claimed for them.

## How to test it

The tests beside each file in the folder were not read for this description. What the code read shows is how it is built to be tested:

- The sink accepts a clock, a way to wait between passes, a way to open the connection, and a handler for incoming messages. A test can therefore drive passes one at a time and feed messages without a network or a workspace.
- A single pass can be run on its own. It takes the same lease a running sink does.
- The conversation is an interface with one method, so a test can stand in for the Lead Product Manager, including one that never answers.

## Known traps

- **A restart can repeat a message.** This is by design: a repeat is chosen over a loss.
- **An abandoned turn keeps running.** When the wait for a turn runs out, the call underneath is still going and still holds the conversation. Until it lands, `yoyo chat` waits behind it, and new Slack messages are queued behind it. The thread is told so.
- **Duplicate deliveries are caught only in memory.** The memory of replies already acted on is kept in the process and holds the last 256. A reply Slack delivers again after a restart is not caught by it.
- **Pausing directives depend on the opening word.** A reply meant to pause work that does not open with ambiguous or artifact followed by a colon is recorded as an ordinary directive and stops nothing.
- **Status changes cost several calls.** Each change removes every other status mark first, so most of those calls find nothing to remove. This happens only when a status actually moves.
- **An idle pass reads only what changed, so the first pass costs the most.** A pass runs every fifteen seconds. The feed keeps how far it has read each conversation's log and what it worked out from the log of recurring passes, and on the next pass reads again only a file that changed. It keeps a whole run record only while the run is unfinished, still has messages to send, or is waiting on the forge to merge its change. For every other finished run it keeps only the file's size and change time, to notice a change, and the few fields its thread's status mark is read from. A finished run that triage later escalates to the operator is read back from its record. So what it holds between passes grows with the work in flight, not with run history. The first pass after a start still reads every record, which takes a few seconds on a product with eight thousand runs. A record changed in place without its size or time moving would not be read again; the harness never writes one that way. The code is `keptreadings.go` in this folder and `keptreading.go` in the run state folder.
- **Steering is off until somebody is named.** If no operator is bound to a Slack member, replies are acknowledged and steer nothing. The process says so in its log at startup.
